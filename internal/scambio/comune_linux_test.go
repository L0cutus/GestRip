package scambio

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"aead.dev/minisign"
	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// I test usano radice, stato e cartella della richiesta in cartelle temporanee, root simulato (èRoot), servizio,
// salute e controllo della versione finti, e un pacchetto vero firmato con una chiave FINTA generata a ogni corsa (come
// i test della 208 e della 211a), verificato con pacchetto.Verifica e quella chiave.

const idDiProva = "00112233445566778899aabbccddeeff"

type fileDiProva struct {
	percorso, contenuto string
	eseguibile          bool
}

var fileDelPacchetto = []fileDiProva{
	{"bin/gestrip", "programma finto della versione nuova", true},
	{"LEGGIMI.txt", "testo inventato", false},
}

// firmaManifest scrive manifest e firma nella cartella con la chiave data, per i file dati (letti dal disco).
func firmaManifest(t *testing.T, dir, ver string, file []fileDiProva, priv minisign.PrivateKey) {
	t.Helper()
	canale := "stabile"
	if strings.Contains(ver, "-beta.") {
		canale = "beta"
	}
	m := pacchetto.Manifest{Formato: 1, Versione: ver, Canale: canale, Creato: "2026-12-19T10:00:00Z"}
	for _, f := range file {
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.percorso)))
		if err != nil {
			t.Fatal(err)
		}
		s := sha256.Sum256(b)
		m.File = append(m.File, pacchetto.VoceFile{Percorso: f.percorso, Dimensione: int64(len(b)),
			SHA256: hex.EncodeToString(s[:]), Eseguibile: f.eseguibile})
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	r := minisign.NewReader(bytes.NewReader(b))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	firma := r.SignWithComments(priv, "gestrip "+ver+" "+canale, "firma di prova")
	// Riscrittura sullo stesso inode (niente remove+create: un inode liberato torna subito su ext4).
	if err := os.WriteFile(filepath.Join(dir, pacchetto.NomeManifest), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pacchetto.NomeFirma), firma, 0o644); err != nil {
		t.Fatal(err)
	}
}

// pacchettoFirmato scrive un pacchetto della versione ver e dà la cartella, la chiave pubblica e la privata.
func pacchettoFirmato(t *testing.T, ver string) (string, minisign.PublicKey, minisign.PrivateKey) {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, f := range fileDelPacchetto {
		p := filepath.Join(dir, filepath.FromSlash(f.percorso))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f.contenuto), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	firmaManifest(t, dir, ver, fileDelPacchetto, priv)
	return dir, pub, priv
}

// prova è un ambiente di prova con il registro delle chiamate.
type prova struct {
	// motivo: la frase che un rifiuto deve dire ("" qualunque).
	motivo    string
	a         *ambiente
	chiamate  []string
	sorgente  string
	pub       minisign.PublicKey
	priv      minisign.PrivateKey
	utente    Utente
	id        string   // l'id della prossima richiesta (idDiProva, poi idNuovo a ogni riprova)
	versioneV []string // binari e versioni passati al controllo della versione
	// errori finti per passo; erroriUnaVolta: solo alla prima chiamata del passo (poi tolti); panico: il passo in
	// cui simulare un blackout.
	errori         map[string]error
	erroriUnaVolta map[string]error
	panico         string
	uccidi         func() // al posto del panico: il processo si uccide davvero
	// stati: quello che dice il servizio finto, uno per chiamata (l'ultimo resta); di base attivo con un processo.
	stati []StatoServizio
	// saluteKo: quante prove della salute falliscono prima di riuscire.
	saluteKo int
	// segnaleIn: il passo in cui l'aiutante riceve un SIGTERM (il finto aspetta poi la fine del contesto).
	segnaleIn string
	// copiaFatta, se c'è, scrive la copia al posto del finto (per i collegamenti simbolici e simili).
	copiaFatta func(percorso string) error
	// libero: i byte liberi che dice lo spazio finto.
	libero uint64
}

var errFinto = errors.New("guasto finto")

type blackout struct{}

func (p *prova) passo(nome string) error {
	p.chiamate = append(p.chiamate, nome)
	if p.panico == nome {
		if p.uccidi != nil {
			p.uccidi()
		}
		panic(blackout{})
	}
	if err := p.erroriUnaVolta[nome]; err != nil {
		delete(p.erroriUnaVolta, nome)
		return err
	}
	return p.errori[nome]
}

// passoCtx è passo per i finti che ricevono il contesto: nel passo segnaleIn manda a sé stesso un SIGTERM (una volta
// sola) e aspetta che l'aiutante annulli il contesto.
func (p *prova) passoCtx(ctx context.Context, nome string) error {
	if p.segnaleIn == nome {
		p.segnaleIn = ""
		p.chiamate = append(p.chiamate, nome)
		if err := unix.Kill(os.Getpid(), unix.SIGTERM); err != nil {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Second):
			return errors.New("il segnale non è arrivato")
		}
	}
	return p.passo(nome)
}

type servizioFinto struct{ p *prova }

func (s servizioFinto) Ferma(ctx context.Context) error { return s.p.passoCtx(ctx, "ferma") }
func (s servizioFinto) Avvia(ctx context.Context) error {
	// Il serve vero si fermerebbe se l'aiutante tenesse ancora il suo lucchetto (slice 285).
	l, err := giornale.TieniServe(s.p.a.cartellaDati)
	if err := errors.Join(err, l.Rilascia()); err != nil {
		s.p.versioneV = append(s.p.versioneV, "avvio con il lucchetto di serve ancora tenuto")
		return fmt.Errorf("avvio con il lucchetto di serve tenuto: %w", err)
	}
	if s.p.dopoFallito() {
		return s.p.passoCtx(ctx, "riaccendi")
	}
	return s.p.passoCtx(ctx, "avvia")
}

// dopoFallito: l'ultima cosa fatta è scrivere «fallito». Un avvio da qui è la riaccensione della 278, che nelle chiamate si
// chiama «riaccendi»: serve trova il giornale fermo e mostra la pagina di blocco, e non lavora sui dati.
func (p *prova) dopoFallito() bool {
	s, presente, err := aggiorna.LeggiStato(p.a.fileStato)
	return err == nil && presente && s.UltimoScambio.Id == p.id && s.UltimoScambio.Esito == aggiorna.EsitoFallito &&
		len(p.chiamate) > 0 && p.chiamate[len(p.chiamate)-1] == "esito"
}
func (s servizioFinto) Stato(ctx context.Context) (StatoServizio, error) {
	if err := s.p.passoCtx(ctx, "stato"); err != nil {
		return StatoServizio{}, err
	}
	st := StatoServizio{Attivo: "active", PID: 4242}
	if len(s.p.stati) > 0 {
		st = s.p.stati[0]
		if len(s.p.stati) > 1 {
			s.p.stati = s.p.stati[1:]
		}
	}
	return st, nil
}

// copiaFinta fa la copia del database di prima come la farebbe `gestrip copia-per-il-ritorno`: la cartella
// scambio-prima/<id> 0700 e dentro gestrip.db 0600 con il contenuto di prima (il test gira come «utente del servizio»).
type copiaFinta struct{ p *prova }

func (c copiaFinta) Copia(ctx context.Context, binario, id string, u Utente) error {
	if u != c.p.utente || binario != binarioDi(c.p.a.radice, "1.0.0") || id != c.p.id {
		c.p.versioneV = append(c.p.versioneV, "copia con utente o binario sbagliati")
	}
	if err := c.p.passoCtx(ctx, "copiadb"); err != nil {
		return err
	}
	dir := filepath.Join(c.p.a.cartellaDati, CartellaCopie, id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if c.p.copiaFatta != nil {
		return c.p.copiaFatta(filepath.Join(dir, NomeDatabase))
	}
	return os.WriteFile(filepath.Join(dir, NomeDatabase), []byte(contenutoDiPrima), 0o600)
}

const (
	contenutoDiPrima = "database di prima"
	contenutoNuovo   = "database della nuova"
	walNuovo         = "wal della nuova"
)

type saluteFinta struct{ p *prova }

func (s saluteFinta) Prova(ctx context.Context) error {
	if err := s.p.passoCtx(ctx, "salute"); err != nil {
		return err
	}
	if s.p.saluteKo > 0 {
		s.p.saluteKo--
		return errors.New("503 finto")
	}
	return nil
}

type versioneFinta struct{ p *prova }

func (v versioneFinta) Controlla(_ context.Context, binario, attesa, capacita string, u Utente) error {
	if u != v.p.utente {
		v.p.versioneV = append(v.p.versioneV, "utente sbagliato")
	}
	if capacita == "" {
		v.p.versioneV = append(v.p.versioneV, binario+" "+attesa)
		return v.p.passo("versione")
	}
	v.p.versioneV = append(v.p.versioneV, binario+" "+attesa+" "+capacita)
	return v.p.passo("versione " + capacita)
}

// nuovaProva prepara radice (releases/1.0.0 corrente), cartella di stato, cartella della richiesta e un pacchetto
// 1.3.0 firmato; il programma è 1.0.0.
func nuovaProva(t *testing.T) *prova {
	t.Helper()
	nonDaRoot(t)
	base := t.TempDir()
	radice := filepath.Join(base, "opt")
	for _, d := range []string{radice, filepath.Join(radice, "releases"), filepath.Join(radice, "releases", "1.0.0"),
		filepath.Join(base, "stato"), filepath.Join(base, "richiesta")} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	scriviFile(t, binarioDi(radice, "1.0.0"), "programma finto della versione di prima")
	// La cartella dei dati dell'utente del servizio, con il database della versione di prima e il suo -wal.
	dati := filepath.Join(base, "dati")
	if err := os.Mkdir(dati, 0o700); err != nil {
		t.Fatal(err)
	}
	for nome, c := range map[string]string{NomeDatabase: contenutoNuovo, NomeDatabase + "-wal": walNuovo} {
		if err := os.WriteFile(filepath.Join(dati, nome), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := giornale.PreparaLucchettoServe(dati); err != nil { // lo fa il comando prima della richiesta
		t.Fatal(err)
	}
	if err := os.Symlink("releases/1.0.0", filepath.Join(radice, "current")); err != nil {
		t.Fatal(err)
	}
	// Gruppo diverso dall'uid e dal gruppo della cartella: deve venire dal database degli utenti (qui finto).
	p := &prova{id: idDiProva, errori: map[string]error{}, erroriUnaVolta: map[string]error{}, libero: 1 << 40, utente: Utente{Uid: uint32(os.Getuid()), Gid: uint32(os.Getgid()) + 7000}}
	p.sorgente, p.pub, p.priv = pacchettoFirmato(t, "1.3.0")
	p.a = &ambiente{
		radice:            radice,
		fileStato:         filepath.Join(base, "stato", "stato.json"),
		cartellaStato:     filepath.Join(base, "stato"),
		cartellaRichiesta: filepath.Join(base, "richiesta"),
		cartellaDati:      dati,
		programma:         "1.0.0",
		èRoot:             func() bool { return true },
		verifica: func(c, corrente string) (pacchetto.Risultato, error) {
			if err := p.passo("verifica"); err != nil {
				return pacchetto.Risultato{}, err
			}
			return pacchetto.Verifica(c, []minisign.PublicKey{p.pub}, corrente)
		},
		canale: func() (string, error) { return "beta", nil },
		installa: func(radice, sorgente string, r pacchetto.Risultato, programma, canale, fileStato string) error {
			if err := p.passo("copia"); err != nil {
				return err
			}
			return aggiorna.Installa(radice, sorgente, r, programma, canale, fileStato)
		},
		registro: io.Discard,
		sincronizzaReleases: func(radice string) error {
			if err := p.passo("fsync releases"); err != nil {
				return err
			}
			return aggiorna.SincronizzaReleases(radice)
		},
		scambia: func(radice, v string) error {
			if err := p.passo("scambia"); err != nil {
				return err
			}
			return aggiorna.Scambia(radice, v)
		},
		aggiornaMassimo: func(file, v string) error {
			if err := p.passo("massimo"); err != nil {
				return err
			}
			return aggiorna.AggiornaMassimo(file, v)
		},
		registra: func(file string, s aggiorna.Scambio) error {
			passo := map[string]string{aggiorna.EsitoCambioInCorso: "cambio", aggiorna.EsitoProvaInCorso: "prova"}[s.Esito]
			if passo == "" {
				passo = "esito"
			}
			if err := p.passo(passo); err != nil {
				return err
			}
			return aggiorna.RegistraScambio(file, s)
		},
		togliVersione: func(radice, v string) error {
			if err := p.passo("togli"); err != nil {
				return err
			}
			return aggiorna.TogliVersione(radice, v)
		},
		// La potatura vera, fuori dal registro delle chiamate (i giri dei test hanno al più tre versioni).
		potaVersioni: aggiorna.PotaVersioni,
		stessoBinario: func(pid int, binario string) error {
			if pid != 4242 || (binario != binarioDi(radice, "1.3.0") && binario != binarioDi(radice, "1.0.0")) {
				return errors.New("processo o binario inattesi")
			}
			// Il binario giusto per la versione a cui punta current: la nuova nel giro, la vecchia dopo il ritorno.
			if c, err := aggiorna.Corrente(radice); err != nil || binario != binarioDi(radice, c.String()) {
				return errors.New("binario che non è quello di current")
			}
			return p.passo("binario")
		},
		spazioLibero: func(dir string) (uint64, error) {
			if dir != dati {
				return 0, errors.New("spazio chiesto per un'altra cartella")
			}
			return p.libero, p.errori["spazio"]
		},
		// Il comando che ha scritto la richiesta aspetta (slice 269); i test della ripresa lo cambiano.
		comandoAspetta:  func(string) (bool, error) { return true, nil },
		accensione:      func() (string, error) { return "accensione-1", nil },
		siSpegne:        func() bool { return false },
		rinominaIn:      rinominaSenzaSovrascrivereIn,
		fsyncCartella:   fsyncDescrittore,
		tempoAvvio:      300 * time.Millisecond,
		intervalloAvvio: time.Millisecond,
		adesso:          func() time.Time { return time.Date(2026, 12, 19, 2, 30, 0, 0, time.UTC) },
		fstat:           unix.Fstat,
		gidDi: func(uid uint32) (uint32, error) {
			if uid != p.utente.Uid {
				return 0, errors.New("uid inatteso")
			}
			if err := p.errori["gid"]; err != nil {
				return 0, err
			}
			return p.utente.Gid, nil
		},
	}
	p.a.versione = versioneFinta{p}
	p.a.servizio = servizioFinto{p}
	p.a.salute = saluteFinta{p}
	p.a.copiaDB = copiaFinta{p}
	return p
}

// nonDaRoot: i test usano permessi e proprietari che root scavalca, e una cartella di root si rifiuta.
func nonDaRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("i test di internal/scambio non girano da root")
	}
}

// senzaRipetizioni riduce i giri dell'attesa: in un tratto fatto solo di «stato» e «salute» resta la prima volta di
// ciascuno («stato salute stato salute» → «stato salute»).
func senzaRipetizioni(c []string) []string {
	var r []string
	visti := map[string]bool{}
	for _, x := range c {
		if x != "stato" && x != "salute" {
			visti = map[string]bool{}
			r = append(r, x)
			continue
		}
		if !visti[x] {
			visti[x] = true
			r = append(r, x)
		}
	}
	return r
}

// richiedi scrive la richiesta valida per la versione data (0600, come con UMask=0077).
func (p *prova) richiedi(t *testing.T, ver string) {
	t.Helper()
	b, err := CodificaRichiesta(Richiesta{Id: p.id, Versione: ver, Sorgente: p.sorgente})
	if err != nil {
		t.Fatal(err)
	}
	p.scriviRichiesta(t, b)
}

// idNuovo cambia l'id della prossima richiesta, come fa il comando vero a ogni riprova (slice 255, D-249: con l'id
// dell'ultimo scambio la richiesta non si esegue).
func (p *prova) idNuovo(t *testing.T) {
	t.Helper()
	var b [aggiorna.LunghezzaId / 2]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	p.id = hex.EncodeToString(b[:])
}

func (p *prova) scriviRichiesta(t *testing.T, b []byte) {
	t.Helper()
	if err := os.WriteFile(p.fileRichiesta(), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (p *prova) fileRichiesta() string { return filepath.Join(p.a.cartellaRichiesta, NomeRichiesta) }

// richiestaTolta controlla che la richiesta non ci sia più.
func (p *prova) richiestaTolta(t *testing.T) {
	t.Helper()
	if _, err := os.Lstat(p.fileRichiesta()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("la richiesta doveva essere tolta: %v", err)
	}
}

// corrente dà la versione di current.
func (p *prova) corrente(t *testing.T) string {
	t.Helper()
	v, err := aggiorna.Corrente(p.a.radice)
	if err != nil {
		t.Fatal(err)
	}
	return v.String()
}

// versioniInstallate dà i nomi in releases.
func (p *prova) versioniInstallate(t *testing.T) []string {
	t.Helper()
	voci, err := os.ReadDir(filepath.Join(p.a.radice, "releases"))
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for _, v := range voci {
		nomi = append(nomi, v.Name())
	}
	return nomi
}

// stato legge il file di stato.
func (p *prova) stato(t *testing.T) (aggiorna.Stato, bool) {
	t.Helper()
	s, presente, err := aggiorna.LeggiStato(p.a.fileStato)
	if err != nil {
		t.Fatal(err)
	}
	return s, presente
}

// fallitoCon controlla un esito «fallito» con l'id della richiesta e il messaggio (nello stato e nell'errore) che
// contiene atteso.
func (p *prova) fallitoCon(t *testing.T, esito string, err error, atteso string) {
	t.Helper()
	p.esitoCon(t, aggiorna.EsitoFallito, esito, err, atteso)
}

// esitoCon è fallitoCon per un esito qualsiasi (con errore).
func (p *prova) esitoCon(t *testing.T, voluto, esito string, err error, atteso string) {
	t.Helper()
	if esito != voluto || err == nil {
		t.Fatalf("atteso «%s» con errore, avuto %q %v", voluto, esito, err)
	}
	s, presente := p.stato(t)
	u := s.UltimoScambio
	if !presente || u.Esito != voluto || u.Id != p.id || u.A == "" ||
		!strings.Contains(u.Messaggio, atteso) || u.Quando.IsZero() {
		t.Fatalf("esito registrato %+v, atteso %s con %q", u, voluto, atteso)
	}
	if !strings.Contains(err.Error(), atteso) {
		t.Fatalf("errore %v, atteso che contenga %q", err, atteso)
	}
}

func (p *prova) chiamateUguali(t *testing.T, attese ...string) {
	t.Helper()
	if !slices.Equal(p.chiamate, attese) {
		t.Fatalf("chiamate %v, attese %v", p.chiamate, attese)
	}
}

func (p *prova) nessunServizio(t *testing.T) {
	t.Helper()
	for _, c := range p.chiamate {
		if c == "ferma" || c == "avvia" || c == "salute" || c == "scambia" {
			t.Fatalf("il servizio non doveva essere toccato: %v", p.chiamate)
		}
	}
}
