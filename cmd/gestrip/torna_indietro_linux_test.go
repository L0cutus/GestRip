package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// gestrip torna-indietro (slice 214, D-224), il lato della console: dopo un aggiornamento riuscito 1.4.0 → 1.5.0
// (idAggiorna, fatto davvero con gestrip aggiorna e un aiutante finto), si torna a 1.4.0 con la copia
// scambio-prima/<idAggiorna>/gestrip.db.

const idTorna = "abcdefabcdefabcdefabcdefabcdef01"

// datiMessiDiProva è la cartella dei dati messi da parte che l'aiutante finto dice di aver fatto.
const datiMessiDiProva = "/var/lib/gestrip/messi-da-parte/20261215-210000-" + idTorna

// nuovaProvaTorna: aggiornamento riuscito (giornale «riuscita», stato «riuscito» per idAggiorna, current su 1.5.0),
// la copia di prima, il programma 1.5.0 e l'id della richiesta nuova.
func nuovaProvaTorna(t *testing.T) *provaAggiorna {
	t.Helper()
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiesta(t)
		p.scambia(t, "1.5.0")
		registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	if out, err := p.esegui(); err != nil {
		t.Fatalf("aggiornamento di partenza: %v\n%s", err, out)
	}
	copia := filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna)
	if err := os.MkdirAll(copia, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(copia, scambio.NomeDatabase), []byte("copia di prima"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.dati, giornale.NomeLucchettoServe)); err != nil { // se manca lo rimette il torna-indietro (slice 285)
		t.Fatal(err)
	}
	p.a.programma = "1.5.0"
	p.a.nuovoId = func() (string, error) { return idTorna, nil }
	p.aiutante, p.aiutanteFatto, p.eventi, p.trascorso = nil, false, nil, 0
	return p
}

func (p *provaAggiorna) torna(conferma string, data bool) (string, error) {
	var out bytes.Buffer
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	err := p.a.tornaIndietro(ctx, conferma, data, &out)
	return out.String(), err
}

// leggiRichiestaTorna: la richiesta del torna-indietro, giusta, letta e tolta come fa l'aiutante.
func (p *provaAggiorna) leggiRichiestaTorna(t *testing.T) {
	t.Helper()
	r := p.leggiRichiesta(t)
	if r != (scambio.Richiesta{Tipo: scambio.TipoTornaIndietro, Id: idTorna, Versione: "1.4.0", Riferimento: idAggiorna}) {
		t.Errorf("richiesta %+v", r)
	}
}

func esitoTorna(t *testing.T, file, esito, dati string) {
	t.Helper()
	if err := aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: esito, Id: idTorna, Da: "1.5.0", A: "1.4.0",
		Quando: oraChiusa, Messaggio: "prova", DatiNuovi: dati}); err != nil {
		t.Fatal(err)
	}
}

// giornaleDellAggiornamento: il giornale è ancora quello dell'aggiornamento riuscito (niente toccato).
func giornaleDellAggiornamento(t *testing.T, p *provaAggiorna) {
	t.Helper()
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.Riuscita || let.Reg.Operazione != operazioneAggiornamento || let.Reg.Id != idAggiorna {
		t.Fatalf("giornale cambiato: %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("richiesta scritta")
	}
}

// Senza -conferma mostra cosa farebbe e basta: uscita 0, niente backup, niente giornale, niente richiesta.
func TestTornaIndietroAnteprima(t *testing.T) {
	p := nuovaProvaTorna(t)
	out, err := p.torna("", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"dalla versione 1.5.0 alla 1.4.0", "15/12/2026 alle 22:00",
		filepath.Join(p.dati, scambio.CartellaMessiDaParte) + "/…", "rifare il login",
		"I link dati a clienti e artigiani dopo il 15/12/2026 alle 22:00 non funzioneranno più", "ripristino o un import",
		"-conferma TORNA-INDIETRO", "Non ho toccato niente"} {
		if !strings.Contains(out, c) {
			t.Errorf("manca %q:\n%s", c, out)
		}
	}
	if len(p.eventi) != 0 {
		t.Errorf("eventi %v", p.eventi)
	}
	giornaleDellAggiornamento(t, p)
	// Anche a negozio aperto l'anteprima si vede (l'orario conta solo per farlo).
	p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
	if _, err := p.torna("", false); err != nil {
		t.Fatalf("anteprima a negozio aperto: %v", err)
	}
}

// Una parola diversa da TORNA-INDIETRO (anche vuota o minuscola): niente, uscita 1.
func TestTornaIndietroParolaSbagliata(t *testing.T) {
	for _, parola := range []string{"", "torna-indietro", "SI", "TORNA-INDIETRO "} {
		p := nuovaProvaTorna(t)
		_, err := p.torna(parola, true)
		if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "non ho fatto niente") {
			t.Fatalf("%q: %v", parola, err)
		}
		if len(p.eventi) != 0 {
			t.Errorf("eventi %v", p.eventi)
		}
		giornaleDellAggiornamento(t, p)
	}
}

func TestOpzioniTornaIndietro(t *testing.T) {
	if c, d, err := opzioniTornaIndietro(nil); err != nil || d || c != "" {
		t.Fatalf("%q %v %v", c, d, err)
	}
	if c, d, err := opzioniTornaIndietro([]string{"-conferma", "TORNA-INDIETRO"}); err != nil || !d || c != "TORNA-INDIETRO" {
		t.Fatalf("%q %v %v", c, d, err)
	}
	if _, d, err := opzioniTornaIndietro([]string{"-conferma="}); err != nil || !d {
		t.Fatalf("conferma vuota: %v %v", d, err)
	}
	for _, args := range [][]string{{"-db", "x"}, {"altro"}, {"-conferma"}, {"-conferma", "TORNA-INDIETRO", "x"}} {
		if _, _, err := opzioniTornaIndietro(args); !errors.Is(err, errUsoTornaIndietro) {
			t.Errorf("%q: %v", args, err)
		}
	}
}

// inventario: OPS-21
// Il giro buono: backup, segnali ignorati, passo «ritorno e controllo» scritto prima della richiesta, richiesta del
// torna-indietro giusta; durante l'attesa l'attuale non parte mai, la versione di prima solo con «ritorno-in-corso» o
// «ritornato» per l'id; poi «riuscita» nel giornale (torna-indietro da 1.5.0 a 1.4.0), uscita 0, lucchetti liberi.
func TestTornaIndietroRiuscito(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		let := giornale.Leggi(p.dati)
		if let.Stato != giornale.InCorso || let.Reg.Operazione != operazioneTornaIndietro || let.Reg.Passo != 2 ||
			let.Reg.Id != idTorna || let.Reg.Da != "1.5.0" || let.Reg.A != "1.4.0" || !slices.Equal(let.Reg.Passi, passiTornaIndietro) {
			t.Errorf("giornale alla richiesta: %v %+v", let.Stato, let.Reg)
		}
		p.leggiRichiestaTorna(t)
		vale := func(v string) bool { return controllaGiornaleCon(p.db, io.Discard, v, p.fileStato) == nil }
		if vale("1.5.0") || vale("1.4.0") {
			t.Error("una versione parte prima dell'esito")
		}
		p.scambia(t, "1.4.0")
		esitoTorna(t, p.fileStato, aggiorna.EsitoRitornoInCorso, datiMessiDiProva)
		if vale("1.5.0") || !vale("1.4.0") {
			t.Error("con «ritorno-in-corso»: deve partire solo la versione di prima")
		}
		esitoTorna(t, p.fileStato, aggiorna.EsitoRitornato, datiMessiDiProva)
		if vale("1.5.0") || !vale("1.4.0") {
			t.Error("con «ritornato»: deve partire solo la versione di prima")
		}
	}
	out, err := p.torna("TORNA-INDIETRO", true)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, c := range []string{"Torna indietro riuscito", "versione 1.4.0", "rifare il login", datiMessiDiProva, "Ctrl-C"} {
		if !strings.Contains(out, c) {
			t.Errorf("manca %q:\n%s", c, out)
		}
	}
	if want := []string{"backup /mnt/chiavetta-inventata", "ignora", "aspetta"}; !slices.Equal(p.eventi[:3], want) ||
		p.eventi[len(p.eventi)-1] != "corrente" {
		t.Errorf("eventi %v", p.eventi)
	}
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.Riuscita || let.Reg.Operazione != operazioneTornaIndietro || let.Reg.Id != idTorna {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	l, err := giornale.Prendi(p.dati)
	if err != nil {
		t.Fatalf("lucchetto non rilasciato: %v", err)
	}
	_ = l.Rilascia()
	if giornale.AggiornamentoInCorso(p.dati) {
		t.Error("lucchetto dell'aggiornamento non rilasciato")
	}
	// Un passo solo: un secondo torna-indietro si rifiuta (l'ultima operazione non è un aggiornamento).
	p.a.programma = "1.4.0"
	if _, err := p.torna("", false); err == nil || !strings.Contains(err.Error(), "un passo solo") {
		t.Errorf("secondo torna-indietro: %v", err)
	}
}

// Dall'esito al giornale e al codice d'uscita.
func TestTornaIndietroEsiti(t *testing.T) {
	casi := []struct {
		nome     string
		aiutante func(t *testing.T, p *provaAggiorna)
		codice   int
		stato    giornale.Stato
		dice     string
		attuale  bool // dopo, l'attuale (1.5.0) riparte
	}{
		{"rifiuto dell'aiutante", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			esitoTorna(t, p.fileStato, aggiorna.EsitoFallito, "")
		}, 1, giornale.FallitaConRitorno, "Se GestRip non risponde", true},
		{"fallito-prima", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			// L'attuale riavviata dall'aiutante passa l'eccezione solo con «fallito-prima» per quell'id (D-224
			// corretta): niente toccato, i suoi dati sono al loro posto.
			esitoTorna(t, p.fileStato, aggiorna.EsitoFallitoPrima, "")
			if err := controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato); err != nil {
				t.Errorf("l'attuale non riparte con fallito-prima: %v", err)
			}
			if controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato) == nil {
				t.Error("la versione di prima parte con fallito-prima")
			}
		}, 1, giornale.FallitaConRitorno, "lo sta riavviando", true},
		{"la vecchia non risponde", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			p.scambia(t, "1.4.0")
			esitoTorna(t, p.fileStato, aggiorna.EsitoFallito, datiMessiDiProva)
		}, 3, giornale.FallitaSenzaRitorno, datiMessiDiProva, false},
		{"database rimesso ma current non cambiato", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			esitoTorna(t, p.fileStato, aggiorna.EsitoFallito, datiMessiDiProva)
		}, 3, giornale.FallitaSenzaRitorno, datiMessiDiProva, false},
		{"ritornato ma current non sulla versione di prima", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			esitoTorna(t, p.fileStato, aggiorna.EsitoRitornato, datiMessiDiProva)
		}, 3, giornale.FallitaSenzaRitorno, "fallita senza ritorno", false},
		{"current illeggibile", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			if err := os.Remove(filepath.Join(p.radice, aggiorna.NomeCorrente)); err != nil {
				t.Fatal(err)
			}
			esitoTorna(t, p.fileStato, aggiorna.EsitoFallito, "")
		}, 3, giornale.FallitaSenzaRitorno, "fallita senza ritorno", false},
		{"attesa scaduta", nil, 3, giornale.FallitaSenzaRitorno, "nessun esito", false},
		{"ritorno-in-corso rimasto", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			p.scambia(t, "1.4.0")
			esitoTorna(t, p.fileStato, aggiorna.EsitoRitornoInCorso, datiMessiDiProva)
		}, 3, giornale.FallitaSenzaRitorno, "i dati scritti dopo l'aggiornamento (database e media) sono in " + datiMessiDiProva, false},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			p.aiutante = c.aiutante
			_, err := p.torna("TORNA-INDIETRO", true)
			if err == nil || codiceAggiorna(err) != c.codice || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			let := giornale.Leggi(p.dati)
			if let.Stato != c.stato || let.Reg.Operazione != operazioneTornaIndietro {
				t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
			}
			if c.nome == "attesa scaduta" {
				controllaFineAttesa(t, p)
			}
			errAttuale := controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato)
			errPrima := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato)
			if c.attuale != (errAttuale == nil) || (!c.attuale && errPrima == nil) {
				t.Errorf("dopo: attuale %v, di prima %v", errAttuale, errPrima)
			}
		})
	}
}

// inventario: OPS-21, OPS-22
// I rifiuti prima del giornale: niente backup, niente giornale nuovo, niente richiesta, uscita 1.
func TestTornaIndietroRifiuti(t *testing.T) {
	copia := func(p *provaAggiorna) string {
		return filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)
	}
	// giornaleCon sostituisce il giornale con un'operazione chiusa con l'esito dato.
	giornaleCon := func(t *testing.T, p *provaAggiorna, op, da, a string, e giornale.Esito) {
		l, err := giornale.Prendi(p.dati)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = l.Rilascia() }()
		o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), op, da, a, idAggiorna, passiAggiornamento)
		if err != nil {
			t.Fatal(err)
		}
		if e != "" {
			if err := o.Fine(e, "prova"); err != nil {
				t.Fatal(err)
			}
		}
	}
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaAggiorna) func()
		dice    string
		// giornaleCambiato: il caso stesso ha sostituito il giornale (non si controlla che sia quello di partenza).
		giornaleCambiato bool
	}{
		{nome: "root", prepara: func(t *testing.T, p *provaAggiorna) func() { p.a.uid = func() int { return 0 }; return nil }, dice: "root"},
		{nome: "segreti nell'ambiente", prepara: func(t *testing.T, p *provaAggiorna) func() {
			t.Setenv("SECRET_KEY_BASE", "x")
			return nil
		}, dice: "SECRET_KEY_BASE"},
		{nome: "cartella dello scambio di un altro", prepara: func(t *testing.T, p *provaAggiorna) func() {
			p.a.uid = func() int { return os.Geteuid() + 1 }
			return nil
		}, dice: "utente del servizio"},
		{nome: "cartella dei dati scrivibile dal gruppo", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Chmod(p.dati, 0o770); err != nil {
				t.Fatal(err)
			}
			return func() { _ = os.Chmod(p.dati, 0o700) }
		}, dice: "cartella dei dati"},
		{nome: "current diversa dal programma", prepara: func(t *testing.T, p *provaAggiorna) func() {
			p.scambia(t, "1.4.0")
			return nil
		}, dice: "/current"},
		{nome: "ultima operazione già un torna-indietro", giornaleCambiato: true, prepara: func(t *testing.T, p *provaAggiorna) func() {
			giornaleCon(t, p, operazioneTornaIndietro, "1.6.0", "1.5.0", giornale.EsitoRiuscita)
			return nil
		}, dice: "un passo solo"},
		{nome: "aggiornamento fallito con ritorno pulito", giornaleCambiato: true, prepara: func(t *testing.T, p *provaAggiorna) func() {
			giornaleCon(t, p, operazioneAggiornamento, "1.5.0", "1.6.0", giornale.EsitoFallitaConRitorno)
			return nil
		}, dice: "un passo solo"},
		{nome: "giornale fermo", giornaleCambiato: true, prepara: func(t *testing.T, p *provaAggiorna) func() {
			giornaleCon(t, p, operazioneAggiornamento, "1.4.0", "1.5.0", giornale.EsitoFallitaSenzaRitorno)
			return nil
		}, dice: "ferma GestRip"},
		{nome: "giornale interrotto", giornaleCambiato: true, prepara: func(t *testing.T, p *provaAggiorna) func() {
			giornaleCon(t, p, operazioneAggiornamento, "1.4.0", "1.5.0", "")
			return nil
		}, dice: "ferma GestRip"},
		{nome: "aggiornamento verso un'altra versione", prepara: func(t *testing.T, p *provaAggiorna) func() {
			p.scambia(t, "1.6.0")
			p.a.programma = "1.6.0"
			return nil
		}, dice: "non ha portato a questa versione"},
		{nome: "stato con un altro id", prepara: func(t *testing.T, p *provaAggiorna) func() {
			registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, strings.Repeat("e", 32), "altro")
			return nil
		}, dice: "non conferma"},
		{nome: "stato fallito per quell'id", prepara: func(t *testing.T, p *provaAggiorna) func() {
			registraEsito(t, p.fileStato, aggiorna.EsitoFallito, idAggiorna, "x")
			return nil
		}, dice: "non conferma"},
		{nome: "stato illeggibile", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(p.fileStato, []byte("{"), 0o644); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "file di stato"},
		{nome: "versione di prima non più installata", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.RemoveAll(filepath.Join(p.radice, aggiorna.CartellaReleases, "1.4.0")); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "non è più installata"},
		{nome: "versione di prima collegamento", prepara: func(t *testing.T, p *provaAggiorna) func() {
			r := filepath.Join(p.radice, aggiorna.CartellaReleases)
			if err := os.Rename(filepath.Join(r, "1.4.0"), filepath.Join(r, "vera")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("vera", filepath.Join(r, "1.4.0")); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "non è più installata"},
		{nome: "copia assente", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Remove(copia(p)); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "a mano, insieme a chi ti aiuta con GestRip"},
		{nome: "copia vuota", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(copia(p), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "non vuoto"},
		{nome: "copia leggibile dal gruppo", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Chmod(copia(p), 0o640); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "senza permessi per gruppo"},
		{nome: "copia collegamento simbolico", prepara: func(t *testing.T, p *provaAggiorna) func() {
			altro := filepath.Join(t.TempDir(), "db")
			if err := os.WriteFile(altro, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(copia(p)); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(altro, copia(p)); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "collegamento simbolico"},
		{nome: "cartella della copia collegamento", prepara: func(t *testing.T, p *provaAggiorna) func() {
			dir := filepath.Dir(copia(p))
			if err := os.Rename(dir, dir+"-vera"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Base(dir)+"-vera", dir); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "cartella vera"},
		{nome: "-wal accanto alla copia", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(copia(p)+"-wal", []byte("w"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "-wal"},
		{nome: "-journal collegamento accanto alla copia", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Symlink("/etc/passwd", copia(p)+"-journal"); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "-journal"},
		{nome: "file di configurazione che manca", prepara: func(t *testing.T, p *provaAggiorna) func() {
			must(t, os.Remove(p.config))
			return nil
		}, dice: "non torno indietro: il file con le impostazioni di questo computer non è al suo posto"},
		{nome: "chiavetta non configurata", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(p.config, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "chiavetta dei backup non è configurata"},
		{nome: "chiavetta non montata", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(p.config, []byte("backup_chiavetta = "+t.TempDir()+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			p.a.controllaChiavetta = backup.ControllaChiavetta
			return nil
		}, dice: "punto di montaggio"},
		{nome: "database assente", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Rename(p.db, p.db+".altrove"); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "database"},
		{nome: "negozio aperto", prepara: func(t *testing.T, p *provaAggiorna) func() {
			p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
			return nil
		}, dice: "si torna indietro dalle 21:00"},
		{nome: "richiesta già presente", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(filepath.Join(p.cartella, scambio.NomeRichiesta), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "già una richiesta"},
		{nome: "lucchetto del giornale occupato", prepara: func(t *testing.T, p *provaAggiorna) func() {
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, dice: "un'altra operazione"},
		{nome: "lucchetto dei backup occupato", prepara: func(t *testing.T, p *provaAggiorna) func() {
			l, err := backup.PrendiLucchetto(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, dice: "un altro backup"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			if libera := c.prepara(t, p); libera != nil {
				defer libera()
			}
			_, err := p.torna("TORNA-INDIETRO", true)
			if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("errore %v (%q), codice %d", err, c.dice, codiceAggiorna(err))
			}
			if len(p.eventi) != 0 {
				t.Errorf("eventi %v", p.eventi)
			}
			if !c.giornaleCambiato {
				if c.nome != "richiesta già presente" {
					giornaleDellAggiornamento(t, p)
				} else if let := giornale.Leggi(p.dati); let.Reg.Operazione != operazioneAggiornamento {
					t.Fatal("giornale cambiato")
				}
			} else if let := giornale.Leggi(p.dati); let.Reg.Operazione == operazioneTornaIndietro && let.Reg.Id == idTorna {
				t.Fatal("giornale del torna-indietro scritto")
			}
		})
	}
}

// Il negozio apre durante il backup: «fallita con ritorno pulito», «rimandato», niente richiesta.
func TestTornaIndietroFinestraChiusaDopoIlBackup(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.dopoBackup = func() { p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)) }
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != 1 || !strings.HasPrefix(err.Error(), "rimandato: negozio aperto, nulla cambiato") {
		t.Fatalf("%v", err)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Operazione != operazioneTornaIndietro {
		t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("richiesta scritta")
	}
}

// L'eccezione di serve per il torna-indietro (slice 214): tutte le combinazioni. Giornale «torna-indietro» da 1.5.0 a
// 1.4.0, id idTorna; al passo «ritorno e controllo», con quell'id e il lucchetto dell'aggiornamento tenuto, vale per la
// versione di prima (1.4.0) con «ritorno-in-corso» o «ritornato» e per l'attuale (1.5.0) solo con «fallito-prima»
// (niente toccato); con ogni altro stato (anche assente, illeggibile o di un altro id) nessuna delle due.
func TestEccezioneDelTornaIndietro(t *testing.T) {
	const altroId = "ffffffffffffffffffffffffffffffff"
	tutti := []string{"", aggiorna.EsitoRiuscito, aggiorna.EsitoFallito, aggiorna.EsitoFallitoPrima,
		aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato}
	type caso struct {
		programma, esito, id string
		passo                int
		rilascia, senzaId    bool
		illeggibile          bool
	}
	var casi []caso
	for _, programma := range []string{"1.4.0", "1.5.0", "1.3.0"} {
		for _, esito := range tutti {
			for _, id := range []string{idTorna, altroId} {
				for _, passo := range []int{1, 2} {
					casi = append(casi, caso{programma: programma, esito: esito, id: id, passo: passo})
				}
			}
		}
	}
	for _, esito := range []string{aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato} {
		casi = append(casi, caso{programma: "1.4.0", esito: esito, id: idTorna, passo: 2, rilascia: true},
			caso{programma: "1.4.0", esito: esito, id: idTorna, passo: 2, senzaId: true})
	}
	casi = append(casi, caso{programma: "1.4.0", id: idTorna, passo: 2, illeggibile: true},
		caso{programma: "1.5.0", esito: aggiorna.EsitoFallitoPrima, id: idTorna, passo: 2, rilascia: true},
		caso{programma: "1.5.0", esito: aggiorna.EsitoFallitoPrima, id: idTorna, passo: 2, senzaId: true},
		caso{programma: "1.5.0", id: idTorna, passo: 2, illeggibile: true})
	for _, c := range casi {
		ok := c.id == idTorna && c.passo == 2 && !c.rilascia && !c.senzaId && !c.illeggibile
		// La versione di prima con «ritorno-in-corso» o «ritornato»; l'attuale (Da) solo con «fallito-prima».
		diPrima := c.programma == "1.4.0" && (c.esito == aggiorna.EsitoRitornoInCorso || c.esito == aggiorna.EsitoRitornato)
		attuale := c.programma == "1.5.0" && c.esito == aggiorna.EsitoFallitoPrima
		vale := ok && (diPrima || attuale)
		dati := t.TempDir()
		fileStato := filepath.Join(t.TempDir(), "stato.json")
		if c.esito != "" {
			if err := aggiorna.RegistraScambio(fileStato, aggiorna.Scambio{Esito: c.esito, Id: c.id, Da: "1.5.0", A: "1.4.0",
				Quando: oraChiusa}); err != nil {
				t.Fatal(err)
			}
		}
		if c.illeggibile {
			if err := os.WriteFile(fileStato, []byte("{"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		id := idTorna
		if c.senzaId {
			id = ""
		}
		func() {
			l, err := giornale.Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneTornaIndietro, "1.5.0", "1.4.0", id, passiTornaIndietro)
			if err != nil {
				t.Fatal(err)
			}
			if err := o.Passo(c.passo); err != nil {
				t.Fatal(err)
			}
			la, err := giornale.PrendiAggiornamento(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = la.Rilascia() }()
			if c.rilascia {
				_ = la.Rilascia()
			}
			var avvisi bytes.Buffer
			err = controllaGiornaleCon(filepath.Join(dati, "gestrip.db"), &avvisi, c.programma, fileStato)
			if (err == nil) != vale {
				t.Errorf("%+v: vale %v, errore %v", c, vale, err)
			}
			chi := "parto, sono la versione di prima"
			if attuale {
				chi = "parto, sono la versione attuale"
			}
			if vale && !strings.Contains(avvisi.String(), chi) {
				t.Errorf("avvisi %q", avvisi.String())
			}
			if v, _ := eccezioneDellAggiornamento(giornale.Leggi(dati), c.programma, fileStato); v != vale {
				t.Errorf("%+v: eccezioneDellAggiornamento %v", c, v)
			}
		}()
	}
	// Il passo «ritorno e controllo» non vale per un aggiornamento, e «avvio e controllo» non vale per il
	// torna-indietro.
	dati := t.TempDir()
	fileStato := filepath.Join(t.TempDir(), "stato.json")
	if err := aggiorna.RegistraScambio(fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRitornato, Id: idTorna, Da: "1.5.0",
		A: "1.4.0", Quando: oraChiusa}); err != nil {
		t.Fatal(err)
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna,
		[]string{passoBackup, passoAvvio})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Passo(2); err != nil {
		t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = la.Rilascia() }()
	if v, _ := eccezioneDellAggiornamento(giornale.Leggi(dati), "1.4.0", fileStato); v {
		t.Error("torna-indietro al passo «avvio e controllo» fatto passare")
	}
}

// serve vero: la versione di prima parte durante il torna-indietro con «ritorno-in-corso»; l'attuale no.
func TestServeEccezioneDelTornaIndietro(t *testing.T) {
	for _, programma := range []string{"1.4.0", "1.5.0"} {
		t.Run(programma, func(t *testing.T) {
			dati := t.TempDir()
			fileStato := filepath.Join(t.TempDir(), "stato.json")
			esitoTorna(t, fileStato, aggiorna.EsitoRitornoInCorso, datiMessiDiProva)
			l, err := giornale.Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna,
				passiTornaIndietro)
			if err != nil {
				t.Fatal(err)
			}
			if err := o.Passo(2); err != nil {
				t.Fatal(err)
			}
			la, err := giornale.PrendiAggiornamento(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = la.Rilascia() }()
			var avvisi bytes.Buffer
			err = avviaServe(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), SenzaVolumeCifrato: true, avvisi: &avvisi,
				versione: programma, fileStatoScambio: fileStato})
			if (err == nil) != (programma == "1.4.0") {
				t.Fatalf("errore %v\n%s", err, avvisi.String())
			}
		})
	}
}

// L'archivio media del torna-indietro (scambio.CartellaMedia) è quello di serve (media.Cartella).
func TestCartellaMediaDelTornaIndietro(t *testing.T) {
	if scambio.CartellaMedia != media.Cartella {
		t.Fatalf("scambio.CartellaMedia %q, media.Cartella %q", scambio.CartellaMedia, media.Cartella)
	}
}

// riprovaTorna: un aiutante finto che legge la richiesta (id qualunque) e scrive l'esito di un torna-indietro con il
// riferimento, come l'aiutante vero dopo averlo controllato; con dopo, fa altro (per esempio scambia current).
func riprovaTorna(esito, dati string, dopo func(t *testing.T, p *provaAggiorna)) func(t *testing.T, p *provaAggiorna) {
	return func(t *testing.T, p *provaAggiorna) {
		r := p.leggiRichiesta(t)
		if r.Tipo != scambio.TipoTornaIndietro || r.Riferimento != idAggiorna || r.Versione != "1.4.0" {
			t.Errorf("richiesta %+v", r)
		}
		if dopo != nil {
			dopo(t, p)
		}
		if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: esito, Id: r.Id, Da: "1.5.0", A: "1.4.0",
			Quando: oraChiusa, Messaggio: "prova", DatiNuovi: dati, Riferimento: idAggiorna}); err != nil {
			t.Fatal(err)
		}
	}
}

// ritornatoFinto: l'aiutante finto che riesce (current sulla versione di prima, «ritornato»).
func ritornatoFinto(t *testing.T, p *provaAggiorna) {
	riprovaTorna(aggiorna.EsitoRitornato, datiMessiDiProva, func(t *testing.T, p *provaAggiorna) { p.scambia(t, "1.4.0") })(t, p)
}

// idsDiversi: ogni torna-indietro con il suo id, come il programma vero.
func idsDiversi(p *provaAggiorna) {
	n := 0
	p.a.nuovoId = func() (string, error) {
		n++
		return fmt.Sprintf("%030x%02x", 0xabc, n), nil
	}
}

// tentativoPulito fa un torna-indietro che finisce «fallita con ritorno pulito» (uscita 1) nel modo detto.
func tentativoPulito(t *testing.T, p *provaAggiorna, come string) {
	t.Helper()
	p.aiutante, p.aiutanteFatto, p.erroreBackup, p.dopoBackup = nil, false, nil, nil
	switch come {
	case "orario":
		p.dopoBackup = func() { p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)) }
	case "backup":
		p.erroreBackup = errors.New("chiavetta piena inventata")
	case "rifiuto":
		p.aiutante = riprovaTorna(aggiorna.EsitoFallito, "", nil)
	case "fallito-prima":
		p.aiutante = riprovaTorna(aggiorna.EsitoFallitoPrima, "", nil)
	default:
		t.Fatalf("tentativo %q", come)
	}
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != 1 {
		t.Fatalf("%s: %v (codice %d)", come, err, codiceAggiorna(err))
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Operazione != operazioneTornaIndietro {
		t.Fatalf("%s: giornale %v %+v", come, let.Stato, let.Reg)
	}
	p.orologio.Imposta(oraChiusa)
	p.erroreBackup, p.dopoBackup = nil, nil
}

// Riprovare dopo un tentativo fallito pulito (D-224, revisione MEDIA 1): l'ultimo aggiornamento da disfare si trova
// anche dietro uno o più torna-indietro chiusi «fallita con ritorno pulito» (storico del giornale), con il file di
// stato che dice ancora «riuscito» per l'aggiornamento o «fallito»/«fallito-prima» di un torna-indietro con quel
// riferimento e senza dati messi da parte.
func TestTornaIndietroRiprova(t *testing.T) {
	for _, catena := range [][]string{{"orario"}, {"backup"}, {"rifiuto"}, {"fallito-prima"}, {"rifiuto", "fallito-prima"},
		{"fallito-prima", "orario", "rifiuto"}} {
		t.Run(strings.Join(catena, "+"), func(t *testing.T) {
			p := nuovaProvaTorna(t)
			idsDiversi(p)
			for _, come := range catena {
				tentativoPulito(t, p, come)
			}
			out, err := p.torna("", false)
			if err != nil || !strings.Contains(out, "1.4.0") {
				t.Fatalf("anteprima della riprova: %v\n%s", err, out)
			}
			p.aiutante, p.aiutanteFatto = ritornatoFinto, false
			out, err = p.torna("TORNA-INDIETRO", true)
			if err != nil || !strings.Contains(out, "Torna indietro riuscito") {
				t.Fatalf("riprova: %v\n%s", err, out)
			}
			if let := giornale.Leggi(p.dati); let.Stato != giornale.Riuscita || let.Reg.Operazione != operazioneTornaIndietro {
				t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
			}
		})
	}
}

// La riprova si rifiuta senza toccare niente quando il tentativo di prima ha messo da parte dei dati, quando current
// non è più sull'attuale, quando il riferimento nel file di stato è un altro o manca, o quando nella catena c'è
// altro (un'operazione diversa, un torna-indietro riuscito, uno fra versioni diverse).
func TestTornaIndietroRiprovaRifiutata(t *testing.T) {
	casi := map[string]struct {
		prepara func(t *testing.T, p *provaAggiorna)
		dice    string
	}{
		"dati_nuovi": {func(t *testing.T, p *provaAggiorna) {
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idTorna,
				Da: "1.5.0", A: "1.4.0", Quando: oraChiusa, DatiNuovi: datiMessiDiProva, Riferimento: idAggiorna}); err != nil {
				t.Fatal(err)
			}
		}, "non conferma"},
		"current spostato": {func(t *testing.T, p *provaAggiorna) { p.scambia(t, "1.4.0") }, "current"},
		"altro riferimento": {func(t *testing.T, p *provaAggiorna) {
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idTorna,
				Da: "1.5.0", A: "1.4.0", Quando: oraChiusa, Riferimento: strings.Repeat("e", 32)}); err != nil {
				t.Fatal(err)
			}
		}, "non conferma"},
		"senza riferimento": {func(t *testing.T, p *provaAggiorna) {
			esitoTorna(t, p.fileStato, aggiorna.EsitoFallitoPrima, "")
		}, "non conferma"},
		"storico con un'altra operazione": {func(t *testing.T, p *provaAggiorna) {
			// Un'operazione qualunque riuscita fra l'aggiornamento e il torna-indietro fallito.
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			for _, op := range []struct{ nome, da, a string }{{"ripristino", "1.5.0", "1.5.0"}, {operazioneTornaIndietro, "1.5.0", "1.4.0"}} {
				o, err := giornale.Inizia(l, p.orologio, op.nome, op.da, op.a, []string{"p"})
				if err != nil {
					t.Fatal(err)
				}
				if err := o.Fine(giornale.EsitoFallitaConRitorno, "prova"); err != nil {
					t.Fatal(err)
				}
			}
		}, "l'ultima operazione"},
		"torna-indietro fra altre versioni": {func(t *testing.T, p *provaAggiorna) {
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			// Nella catena un torna-indietro verso un'altra versione, poi uno giusto in cima.
			for _, verso := range []string{"1.3.0", "1.4.0"} {
				o, err := giornale.Inizia(l, p.orologio, operazioneTornaIndietro, "1.5.0", verso, []string{"p"})
				if err != nil {
					t.Fatal(err)
				}
				if err := o.Fine(giornale.EsitoFallitaConRitorno, "prova"); err != nil {
					t.Fatal(err)
				}
			}
		}, "l'ultima operazione"},
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			idsDiversi(p)
			tentativoPulito(t, p, "fallito-prima")
			c.prepara(t, p)
			prima := giornale.Leggi(p.dati)
			p.aiutante, p.aiutanteFatto = ritornatoFinto, false
			_, err := p.torna("TORNA-INDIETRO", true)
			if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			if p.aiutanteFatto {
				t.Fatal("richiesta scritta")
			}
			if dopo := giornale.Leggi(p.dati); dopo.Stato != prima.Stato || *dopo.Reg.Iniziata != *prima.Reg.Iniziata ||
				dopo.Reg.Operazione != prima.Reg.Operazione {
				t.Fatalf("giornale cambiato: %+v", dopo.Reg)
			}
		})
	}
}
