//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// La prova vera della procedura «Dati in movimento e ripristino da un backup» di deploy/README.md (slice 289b, D-291, voce 73): i
// comandi si leggono dal README e si danno a bash da root, su un GestRip messo da deploy/posa.sh. Gira in CI (passo a sé): scrive in
// /opt, /etc e /var/lib e crea l'utente gestrip, quindi vuole una macchina usa e getta.

const accensioneProvaProcedura = "GESTRIP_PROVA_PROCEDURA"

// I segnaposto del README: la prova cambia solo questi, e ognuno ci deve essere.
const (
	segnaArchivio = "/percorso/gestrip-backup-….tar.age"
	segnaId       = `"ID"`
	segnaStorico  = "giornale-storico-AAAAMMGG-hhmmss.json"
)

// puntoProcedura è un punto numerato: il testo senza i blocchi, e i blocchi di comandi nell'ordine.
type puntoProcedura struct {
	testo   string
	blocchi []string
}

const (
	sezioneRipristino = "Dati in movimento e ripristino da un backup"
	sezioneStato      = "Se il file di stato degli aggiornamenti è rovinato"
)

// leggiProcedura dà i punti di una sezione; in [0] c'è quello che viene prima: nel ripristino, i due comandi che decidono se saltare 5 e 6.
func leggiProcedura(t *testing.T, titolo string) []puntoProcedura {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "README.md"))
	must(t, err)
	_, sezione, ok := strings.Cut(string(b), "\n## "+titolo)
	if !ok {
		t.Fatal("deploy/README.md: manca la sezione della procedura")
	}
	sezione, _, _ = strings.Cut(sezione, "\n## ")
	punti := []puntoProcedura{{}}
	numero := regexp.MustCompile(`^(\d+)\. `)
	var blocco []string
	dentro, finita := false, false
	for _, r := range strings.Split(sezione, "\n") {
		margine := ""
		if len(punti) > 1 {
			margine = "   "
		}
		switch m := numero.FindStringSubmatch(r); {
		case r == margine+"```" && dentro:
			p := &punti[len(punti)-1]
			p.blocchi = append(p.blocchi, strings.Join(blocco, "\n"))
			dentro, blocco = false, nil
		case dentro:
			blocco = append(blocco, strings.TrimPrefix(r, margine))
		case finita:
		case r == margine+"```":
			dentro = true
		case m != nil:
			if m[1] != strconv.Itoa(len(punti)) {
				t.Fatalf("dopo il punto %d c'è il %s", len(punti)-1, m[1])
			}
			punti = append(punti, puntoProcedura{testo: r + "\n"})
		case margine != "" && r != "" && r[0] != ' ': // il testo dopo l'ultimo punto
			finita = true
		default:
			punti[len(punti)-1].testo += r + "\n"
		}
	}
	if dentro {
		t.Fatal("un blocco di comandi non si chiude")
	}
	return punti
}

// bashValido: il testo è bash completo (bash -n non esegue niente).
func bashValido(testo string) error {
	cmd := exec.Command("bash", "-n")
	cmd.Stdin = strings.NewReader(testo + "\n")
	b, err := cmd.CombinedOutput()
	if err != nil || len(b) != 0 {
		return fmt.Errorf("bash -n: %w: %s", err, b)
	}
	return nil
}

// comandi divide un blocco nei suoi comandi: una riga ciascuno, salvo quelli che continuano sulle righe dopo.
func comandi(t *testing.T, blocco string) []string {
	t.Helper()
	var tutti []string
	c := ""
	for _, r := range strings.Split(blocco, "\n") {
		if c += r; bashValido(c) == nil {
			tutti = append(tutti, c)
			c = ""
		} else {
			c += "\n"
		}
	}
	if c != "" {
		t.Fatalf("comando incompleto:\n%s", c)
	}
	return tutti
}

// metti cambia un segnaposto, che ci deve essere una volta sola.
func metti(t *testing.T, testo, segnaposto, vero string) string {
	t.Helper()
	if n := strings.Count(testo, segnaposto); n != 1 {
		t.Fatalf("il segnaposto %s c'è %d volte, voluta una:\n%s", segnaposto, n, testo)
	}
	return strings.Replace(testo, segnaposto, vero, 1)
}

// nelTesto dà il solo comando scritto fra apici inversi nel testo del punto che comincia così.
func (p puntoProcedura) nelTesto(t *testing.T, inizio string) string {
	t.Helper()
	var trovati []string
	for _, m := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(p.testo, -1) {
		if strings.HasPrefix(m[1], inizio) {
			trovati = append(trovati, m[1])
		}
	}
	if len(trovati) != 1 {
		t.Fatalf("comandi «%s…» nel testo: %q, voluto uno", inizio, trovati)
	}
	return trovati[0]
}

// I comandi scritti nel testo di un punto, fuori dai blocchi.
const (
	guardaCartelle   = "ls -ld /"
	mettiDaParte     = "test ! -e "
	cercaStorico     = `grep '"storico"'`
	confrontaCopia   = "cmp /"
	spostaCopiaRotta = "runuser -u gestrip -- mv -n "
	guardaPrima      = "ls -ld /"
	copiaFinita      = "sync -f "
)

// quadroNonPrevisto è la riga per i quadri in cui il README dice di fermarsi.
const quadroNonPrevisto = -1

// ripartenze sono i quadri del punto 4 dopo uno spegnimento, con le parole del README, e la riga da cui si riparte; 0: si rifà il punto 3.
var ripartenze = []struct {
	frase                               string
	gestrip, prima, dati, databaseNuovo bool
	riga                                int
}{
	{"c'è `gestrip`, e non ci sono né `gestrip-prima` né `gestrip-ripristino/dati/gestrip.db`: il ripristino non è finito", true, false, false, false, 0},
	{"`dati` senza quel file è un ripristino non finito", true, false, true, false, 0},
	{"c'è `gestrip`, non c'è `gestrip-prima` e c'è `gestrip-ripristino/dati/gestrip.db`: lo scambio non è cominciato, si riparte dalla prima riga", true, false, true, true, 1},
	{"c'è `gestrip-prima`, non c'è `gestrip` e c'è `gestrip-ripristino/dati/gestrip.db`: si riparte dalla **seconda** riga", false, true, true, true, 2},
	{"ci sono `gestrip-prima` e `gestrip`, e non c'è `gestrip-ripristino/dati`: si riparte dalla **terza** riga", true, true, false, false, 3},
}

// Chi cambia la procedura lo scopre qui, senza root: punti, comandi, segnaposto e frasi su cui si appoggia la prova vera.
func TestProceduraDelREADME(t *testing.T) {
	punti := leggiProcedura(t, sezioneRipristino)
	// Quanti comandi in ogni blocco di ogni punto; il primo è quello prima della procedura.
	voluti := [][]int{{2}, {2, 4}, {2}, {3}, {6}, {2, 5}, {1}, {1}, {3}, {3}}
	if len(punti) != len(voluti) {
		t.Fatalf("%d punti, voluti %d", len(punti)-1, len(voluti)-1)
	}
	for i, p := range punti {
		var quanti []int
		for _, b := range p.blocchi {
			if strings.TrimSpace(b) == "" {
				t.Errorf("punto %d: blocco vuoto", i)
			}
			if err := bashValido(b); err != nil {
				t.Errorf("punto %d: %v\n%s", i, err, b)
				continue
			}
			c := comandi(t, b)
			if strings.Join(c, "\n") != b {
				t.Errorf("punto %d: i comandi non rifanno il blocco: %q", i, c)
			}
			quanti = append(quanti, len(c))
		}
		if !slices.Equal(quanti, voluti[i]) {
			t.Errorf("punto %d: comandi nei blocchi %v, voluti %v", i, quanti, voluti[i])
		}
	}
	if t.Failed() {
		return
	}
	punti[3].blocchi[0] = metti(t, punti[3].blocchi[0], segnaArchivio, "/x")
	punti[5].blocchi[1] = metti(t, metti(t, punti[5].blocchi[1], segnaId, `"x"`), segnaStorico, "x")
	metti(t, punti[6].blocchi[0], segnaStorico+" ", "") // il comando rilanciato con il solo giornale.json
	punti[6].blocchi[0] = metti(t, punti[6].blocchi[0], segnaStorico, "x")
	for i, p := range punti {
		for _, b := range p.blocchi {
			if m := regexp.MustCompile(`…|AAAAMMGG|\bID\b|/percorso/`).FindString(b); m != "" {
				t.Errorf("punto %d: resta un segnaposto: %q", i, m)
			}
		}
	}
	for punto, inizi := range map[int][]string{2: {guardaPrima}, 4: {guardaCartelle, mettiDaParte}, 5: {cercaStorico}, 6: {confrontaCopia, spostaCopiaRotta, copiaFinita}} {
		for _, inizio := range inizi {
			if err := bashValido(punti[punto].nelTesto(t, inizio)); err != nil {
				t.Errorf("punto %d: %v", punto, err)
			}
		}
	}
	for punto, frase := range map[int]string{1: "Se il PC si spegne qui o al punto 2, si ricomincia da questo punto.",
		7: "Se il PC si spegne qui, si rilancia.", 9: "Se il PC si spegne al punto 8 o qui, si rifà il punto 8 e poi questo."} {
		if !strings.Contains(punti[punto].testo, frase) {
			t.Errorf("punto %d: manca «%s»", punto, frase)
		}
	}
	for _, r := range ripartenze {
		if !strings.Contains(punti[4].testo, r.frase) {
			t.Errorf("punto 4: manca «%s»", r.frase)
		}
	}
}

// rispostaRoot è quello che si vede dopo un comando: uscita ed errori insieme, e il codice.
type rispostaRoot struct {
	uscita string
	codice int
}

// provaProcedura è la macchina della prova.
type provaProcedura struct {
	punti, stato     []puntoProcedura
	segno            string // divide le uscite dei comandi
	chiave, archivio string
	posa             string // il comando che ripete la posa
}

const (
	cartellaPrima      = scambio.CartellaDati + "-prima"
	cartellaRipristino = scambio.CartellaDati + "-ripristino"
	cartellaAMetà      = cartellaRipristino + "-a-meta"
	cartellaArchivi    = scambio.CartellaDati + "-prova-archivi"
	databaseMacchina   = scambio.CartellaDati + "/" + scambio.NomeDatabase
	clientePrima       = "Cliente Prima Del Backup"
	clienteDopo        = "Cliente Dopo Il Backup"
)

// esegui dà i comandi, così come sono, a un solo bash di root in /root, con dentro sullo standard input. La lingua è fissa: i messaggi
// di cmp e ls cambiano con lei.
func (p *provaProcedura) esegui(t *testing.T, dentro string, comandi ...string) []rispostaRoot {
	t.Helper()
	var s strings.Builder
	s.WriteString("cd /root || exit 1\n")
	for _, c := range comandi {
		s.WriteString(c + "\nprintf '\\n%s %d\\n' " + p.segno + " \"$?\"\n")
	}
	f := filepath.Join(t.TempDir(), "comandi")
	must(t, os.WriteFile(f, []byte(s.String()), 0o600))
	ctx, annulla := context.WithTimeout(context.Background(), 150*time.Second)
	defer annulla()
	// Il tempo massimo lo tiene timeout, da root, come in lanciaDaRoot.
	cmd := exec.CommandContext(ctx, "sudo", "-n", "--", "env", "LC_ALL=C.UTF-8", "timeout", "-k", "5", "120", "bash", f)
	cmd.WaitDelay = 5 * time.Second
	cmd.Stdin = strings.NewReader(dentro)
	var tutto bytes.Buffer
	cmd.Stdout, cmd.Stderr = &tutto, &tutto
	err := cmd.Run()
	var r []rispostaRoot
	resto := tutto.String()
	for range comandi {
		uscita, dopo, ok := strings.Cut(resto, "\n"+p.segno+" ")
		if !ok {
			t.Fatalf("i comandi si sono fermati (%v):\n%s\nuscita:\n%s", err, strings.Join(comandi, "\n"), tutto.String())
		}
		codice, dopo, _ := strings.Cut(dopo, "\n")
		n, err := strconv.Atoi(codice)
		must(t, err)
		r = append(r, rispostaRoot{strings.TrimSpace(uscita), n})
		resto = dopo
	}
	if err != nil { // l'ultima riga è la nostra printf
		t.Fatalf("bash di root: %v\n%s", err, tutto.String())
	}
	return r
}

// riesce è esegui per comandi che devono uscire tutti con 0.
func (p *provaProcedura) riesce(t *testing.T, dentro string, comandi ...string) []rispostaRoot {
	t.Helper()
	r := p.esegui(t, dentro, comandi...)
	for i, x := range r {
		if x.codice != 0 {
			t.Fatalf("%s\nesce con %d:\n%s", comandi[i], x.codice, x.uscita)
		}
	}
	return r
}

func contieneTutto(t *testing.T, cosa, testo string, voluti ...string) {
	t.Helper()
	for _, v := range voluti {
		if !strings.Contains(testo, v) {
			t.Fatalf("%s: manca «%s»:\n%s", cosa, v, testo)
		}
	}
}

func aspettaChe(t *testing.T, cosa string, tetto time.Duration, ok func() bool) {
	t.Helper()
	for fine := time.Now().Add(tetto); !ok(); time.Sleep(200 * time.Millisecond) {
		if time.Now().After(fine) {
			t.Fatalf("dopo %v: %s", tetto, cosa)
		}
	}
}

// paginaDiBlocco: GestRip risponde con la pagina di blocco, e la pagina contiene motivo.
func paginaDiBlocco(motivo string) bool {
	b, err := exec.Command("curl", "-s", "--max-time", "2", "-w", "%{http_code}", "http://"+scambio.IndirizzoSalute+"/").Output()
	return err == nil && strings.Contains(string(b), "GestRip è fermo") && strings.Contains(string(b), motivo) && strings.HasSuffix(string(b), "503")
}

func daGestrip(t *testing.T, arg ...string) string {
	t.Helper()
	return comandoDaRoot(t, append([]string{"runuser", "-u", utenteDelServizio, "--"}, arg...)...)
}

// mettiFile copia un file preparato dalla prova nella cartella dei dati, dell'utente del servizio.
func mettiFile(t *testing.T, da, a string) {
	t.Helper()
	comandoDaRoot(t, "install", "-o", utenteDelServizio, "-g", utenteDelServizio, "-m", "0600", da, a)
}

func mettiDatabase(t *testing.T, da string) {
	t.Helper()
	comandoDaRoot(t, "rm", "-f", "--", databaseMacchina+"-wal", databaseMacchina+"-shm")
	mettiFile(t, da, databaseMacchina)
}

func copiaDi(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	must(t, err)
	c := filepath.Join(t.TempDir(), filepath.Base(p))
	must(t, os.WriteFile(c, b, 0o600))
	return c
}

// databaseConClienti è un database vero con quei clienti, chiuso.
func databaseConClienti(t *testing.T, nomi ...string) string {
	t.Helper()
	p := databaseVuoto(t)
	conDatabase(t, p, func(d *db.DB) {
		for _, n := range nomi {
			_, err := d.Scrittura.Exec(`INSERT INTO clienti (nome, telefono, creato_il, aggiornato_il) VALUES (?1, '3330000000', ?2, ?2)`,
				n, "2026-01-01T09:00:00.000000Z")
			must(t, err)
		}
	})
	return p
}

// negozio mette al suo posto un database con un cliente, e la chiave dei backup. La chiave si crea qui e non con il programma posato:
// chiave-backup la mostra solo su un terminale.
func (p *provaProcedura) negozio(t *testing.T) {
	t.Helper()
	d := databaseConClienti(t, clientePrima)
	var detto bytes.Buffer
	must(t, chiaveBackup(opzioniChiave{DB: d}, &detto, clock.Sistema{}))
	if p.chiave = regexp.MustCompile(`AGE-SECRET-KEY-\S+`).FindString(detto.String()); p.chiave == "" {
		t.Fatal("chiave-backup non dà la chiave")
	}
	mettiDatabase(t, d)
	comandoDaRoot(t, "install", "-d", "-o", utenteDelServizio, "-g", utenteDelServizio, "-m", "0700", scambio.CartellaDati+"/"+backup.CartellaSegreti)
	mettiFile(t, backup.FileChiave(filepath.Dir(d)), backup.FileChiave(scambio.CartellaDati))
}

// giornaleDiProva scrive in una cartella della prova il giornale dell'aggiornamento id, interrotto o riuscito.
func giornaleDiProva(t *testing.T, da, a, id string, riuscito bool) string {
	t.Helper()
	dir := t.TempDir()
	l, err := giornale.Prendi(dir)
	must(t, err)
	op, err := giornale.IniziaConId(l, clock.Sistema{}, operazioneAggiornamento, da, a, id, passiAggiornamento)
	must(t, err)
	must(t, op.Passo(2))
	if riuscito {
		must(t, op.Fine(giornale.EsitoRiuscita, ""))
	}
	must(t, l.Rilascia())
	return filepath.Join(dir, giornale.NomeGiornale)
}

// statoDiProva scrive in una cartella della prova lo stato dell'aiutante.
func statoDiProva(t *testing.T, sc aggiorna.Scambio) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "stato.json")
	sc.Quando, sc.Messaggio = time.Now().UTC().Truncate(time.Second), "prova"
	must(t, aggiorna.RegistraScambio(f, sc))
	return f
}

func mettiStato(t *testing.T, da string) {
	t.Helper()
	comandoDaRoot(t, "install", "-m", "0644", da, scambio.FileStato)
}

// impronte dà lo SHA-256 di ogni file di una cartella.
func (p *provaProcedura) impronte(t *testing.T, cartella string) map[string]string {
	t.Helper()
	r := p.riesce(t, "", "cd "+cartella+" && find . -type f -exec sha256sum {} +")
	m := map[string]string{}
	for _, riga := range strings.Split(r[0].uscita, "\n") {
		impronta, nome, ok := strings.Cut(riga, "  ./")
		if !ok {
			t.Fatalf("riga di sha256sum inattesa: %q", riga)
		}
		m[nome] = impronta
	}
	return m
}

// datiInMovimento è il controllo che fanno aggiorna e l'aiutante, su una copia dei giornali di cartella.
func (p *provaProcedura) datiInMovimento(t *testing.T, cartella string) error {
	t.Helper()
	copia := t.TempDir()
	r := p.riesce(t, "", "cd "+cartella+" && find . -maxdepth 1 -name 'giornale*.json' -printf '%f\\n'")
	for _, n := range strings.Fields(r[0].uscita) {
		must(t, os.WriteFile(filepath.Join(copia, n), []byte(comandoDaRoot(t, "cat", filepath.Join(cartella, n))), 0o600))
	}
	s, presente, err := aggiorna.LeggiStato(scambio.FileStato)
	must(t, err)
	if !presente {
		t.Fatal("manca lo stato dell'aiutante")
	}
	return scambio.DatiInMovimento(copia, s.UltimoScambio)
}

func righeTutte(uscita string, quante int, ammesse ...string) bool {
	r := strings.Fields(uscita)
	return len(r) == quante && !slices.ContainsFunc(r, func(s string) bool { return !slices.Contains(ammesse, s) })
}

// fermaTutto è il punto 1.
func (p *provaProcedura) fermaTutto(t *testing.T) {
	t.Helper()
	guardaProcessi := comandi(t, p.punti[1].blocchi[1])[3]
	contieneTutto(t, "punto 1, con GestRip acceso", p.riesce(t, "", guardaProcessi)[0].uscita, "gestrip serve")
	c := comandi(t, p.punti[1].blocchi[0])
	p.riesce(t, "", c[0])
	aspettaChe(t, "aiutante e notte non finiscono", time.Minute, func() bool {
		return righeTutte(p.esegui(t, "", c[1])[0].uscita, 2, "inactive", "failed")
	})
	c = comandi(t, p.punti[1].blocchi[1])
	r := p.esegui(t, "", c...)
	if r[0].codice != 0 || !righeTutte(r[1].uscita, 5, "inactive", "failed") || !righeTutte(r[2].uscita, 3, "disabled") || r[3].codice != 1 || r[3].uscita != "" {
		t.Fatalf("punto 1: non è tutto fermo: %+v", r)
	}
	// Spento al punto 1 o 2: si ricomincia dal punto 1, e non cambia niente.
	p.riesce(t, "", comandi(t, p.punti[1].blocchi[0])[0], c[0])
	if r := p.esegui(t, "", c[1:]...); !righeTutte(r[0].uscita, 5, "inactive", "failed") || !righeTutte(r[1].uscita, 3, "disabled") || r[2].codice != 1 {
		t.Fatalf("punto 1 rifatto: %+v", r)
	}
	if b, err := exec.Command("curl", "-sS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").CombinedOutput(); err == nil {
		t.Fatalf("punto 1: qualcuno risponde ancora: %s", b)
	}
}

// siSaltano è la regola del README per i punti 5 e 6, con le risposte dei due comandi che decidono.
func (p *provaProcedura) siSaltano(t *testing.T) bool {
	t.Helper()
	r := p.esegui(t, "", comandi(t, p.punti[0].blocchi[0])...)
	t.Logf("si saltano i punti 5 e 6? %+v", r)
	if r[0].codice != 0 || r[0].uscita == "" || r[1].uscita == "" {
		t.Fatalf("i comandi che decidono non rispondono: %+v", r)
	}
	if r[1].codice != 0 && !strings.Contains(r[1].uscita, "No such file") {
		t.Fatalf("lo stato non si legge, il README dice di fermarsi: %+v", r[1])
	}
	giornaleLibero := strings.Contains(r[0].uscita, "non blocca l'avvio di GestRip") ||
		strings.Contains(r[0].uscita, "nessuna operazione (il giornale non c'è)")
	statoLibero := r[1].codice != 0 && strings.Contains(r[1].uscita, "No such file") ||
		r[1].codice == 0 && r[1].uscita != aggiorna.EsitoDatiInMovimento
	return giornaleLibero && statoLibero
}

// spentoNelRipristino: il PC si è spento durante il punto 3, che ha lasciato la cartella di appoggio con dentro qualcosa.
func (p *provaProcedura) spentoNelRipristino(t *testing.T) {
	t.Helper()
	comandoDaRoot(t, "install", "-d", "-o", utenteDelServizio, "-g", utenteDelServizio, "-m", "0700", cartellaRipristino, cartellaRipristino+"/resto")
	if n := p.rigaDaCuiRipartire(t); n != 0 {
		t.Fatalf("spento nel punto 3: si riparte dalla riga %d, voluto il punto 3", n)
	}
	// restore crea dati vuota e poi ci rinomina sopra la cartella piena: spento fra le due, dati c'è ma senza database.
	comandoDaRoot(t, "install", "-d", "-o", utenteDelServizio, "-g", utenteDelServizio, "-m", "0700", cartellaRipristino+"/dati")
	if n := p.rigaDaCuiRipartire(t); n != 0 {
		t.Fatalf("spento con dati vuota: si riparte dalla riga %d, voluto il punto 3", n)
	}
	// Lo stesso con la cartella di prima già spostata: il README dice di fermarsi.
	comandoDaRoot(t, "mv", "-T", scambio.CartellaDati, cartellaPrima)
	if n := p.rigaDaCuiRipartire(t); n != quadroNonPrevisto {
		t.Fatalf("dati vuota e scambio cominciato: si riparte dalla riga %d, voluto fermarsi", n)
	}
	comandoDaRoot(t, "mv", "-T", cartellaPrima, scambio.CartellaDati)
	p.riesce(t, "", p.punti[4].nelTesto(t, mettiDaParte))
	comandoDaRoot(t, "test", "-d", cartellaAMetà+"/resto")
	if n := p.rigaDaCuiRipartire(t); n != 0 {
		t.Fatalf("messa da parte la cartella: si riparte dalla riga %d, voluto il punto 3", n)
	}
}

// nienteDiPrima è il controllo alla fine del punto 2.
func (p *provaProcedura) nienteDiPrima(t *testing.T) {
	t.Helper()
	if r := p.esegui(t, "", p.punti[2].nelTesto(t, guardaPrima))[0]; r.codice == 0 || strings.Count(r.uscita, "No such file or directory") != 2 {
		t.Fatalf("punto 2: c'è qualcosa di un ripristino di prima: %+v", r)
	}
}

// ripristina sono i punti 2 e 3.
func (p *provaProcedura) ripristina(t *testing.T) string {
	t.Helper()
	r := p.riesce(t, "", comandi(t, p.punti[2].blocchi[0])...)
	if r[0].uscita != "releases/1.4.0" || strings.Split(r[1].uscita, "\n")[0] != "1.4.0" {
		t.Fatalf("punto 2: %+v", r)
	}
	r = p.riesce(t, p.chiave+"\n", comandi(t, metti(t, p.punti[3].blocchi[0], segnaArchivio, p.archivio))...)
	if n := strings.Fields(r[1].uscita); len(n) != 2 || n[0] != n[1] {
		t.Fatalf("punto 3: i due stat danno %q", r[1].uscita)
	}
	contieneTutto(t, "punto 3", r[2].uscita, "Incolla la chiave dei backup", "ripristinato in "+cartellaRipristino+"/dati", "COPIA ISOLATA")
	return r[2].uscita
}

// rigaDaCuiRipartire guarda le cartelle con il comando del punto 4 e dà la riga che dice il README.
func (p *provaProcedura) rigaDaCuiRipartire(t *testing.T) int {
	t.Helper()
	r := p.esegui(t, "", p.punti[4].nelTesto(t, guardaCartelle))
	c := map[string]bool{}
	for _, riga := range strings.Split(r[0].uscita, "\n") {
		if campi := strings.Fields(riga); strings.HasPrefix(riga, "d") || strings.HasPrefix(riga, "-") {
			c[campi[len(campi)-1]] = true
		}
	}
	for _, q := range ripartenze {
		if c[scambio.CartellaDati] == q.gestrip && c[cartellaPrima] == q.prima && c[cartellaRipristino+"/dati"] == q.dati &&
			c[cartellaRipristino+"/dati/"+scambio.NomeDatabase] == q.databaseNuovo {
			return q.riga
		}
	}
	t.Logf("punto 4: quadro non previsto dal README:\n%s", r[0].uscita)
	return quadroNonPrevisto
}

// scambia è il punto 4, una riga alla volta. Con interrotto, dopo ogni riga si fa finta che il PC si sia spento: si guardano le
// cartelle e si riparte dalla riga che dice il README.
func (p *provaProcedura) scambia(t *testing.T, interrotto bool) {
	t.Helper()
	righe := comandi(t, p.punti[4].blocchi[0])
	if !interrotto {
		for _, c := range righe {
			p.riesce(t, "", c)
		}
		return
	}
	if n := p.rigaDaCuiRipartire(t); n != 1 {
		t.Fatalf("punto 4, prima di cominciare: si riparte dalla riga %d", n)
	}
	for i, c := range righe {
		p.riesce(t, "", c)
		if i == 0 { // i controlli del punto 1 che il README fa rifare
			var controlli []string
			for _, c := range comandi(t, p.punti[1].blocchi[1]) {
				if strings.HasPrefix(c, "systemctl is-") {
					controlli = append(controlli, c)
				}
			}
			r := p.esegui(t, "", controlli...)
			if len(r) != 2 || !righeTutte(r[0].uscita, 5, "inactive", "failed") || !righeTutte(r[1].uscita, 3, "disabled") {
				t.Fatalf("punto 4: qualcosa si è riacceso: %+v", r)
			}
		}
		da := p.rigaDaCuiRipartire(t)
		if voluta := min(i+2, 3); da != voluta {
			t.Fatalf("punto 4, spento dopo la riga %d: si riparte dalla %d, voluta la %d", i+1, da, voluta)
		}
		for n := da; n <= i+1; n++ {
			r := p.esegui(t, "", righe[n-1])[0]
			giàTolta := n == len(righe) && strings.Contains(r.uscita, "No such file or directory") // l'eccezione scritta nel README
			if r.codice != 0 && !giàTolta {
				t.Fatalf("punto 4, spento dopo la riga %d: la riga %d rifatta esce con %d: %s", i+1, n, r.codice, r.uscita)
			}
		}
	}
}

// risolvi è il punto 5. Dà il nome dello storico, trovato con i comandi del README.
func (p *provaProcedura) risolvi(t *testing.T, id string) string {
	t.Helper()
	// Il PC si è spento durante un primo risolvi: lo storico c'è già, la risoluzione no.
	const doppione = "giornale-storico-20261229-210000.json"
	comandoDaRoot(t, "ln", cartellaPrima+"/"+giornale.NomeGiornale, cartellaPrima+"/"+doppione)
	r := p.riesce(t, "", comandi(t, p.punti[5].blocchi[0])...)
	contieneTutto(t, "punto 5, stato", r[0].uscita, "Stato: interrotta")
	m := regexp.MustCompile(`conservato così com'era in ` + cartellaPrima + `/(giornale-storico-\d{8}-\d{6}(?:-\d+)?\.json)\.`).FindStringSubmatch(r[1].uscita)
	if m == nil {
		t.Fatalf("punto 5: risolvi non dice lo storico:\n%s", r[1].uscita)
	}
	cerca := comandi(t, metti(t, metti(t, p.punti[5].blocchi[1], segnaId, `"`+id+`"`), segnaStorico, m[1]))
	r = p.riesce(t, "", cerca...)
	contieneTutto(t, "punto 5, stato.json", r[0].uscita, id, aggiorna.EsitoDatiInMovimento)
	trovati, attesi := strings.Fields(r[2].uscita), []string{doppione, m[1]}
	slices.Sort(trovati)
	slices.Sort(attesi)
	if !slices.Equal(trovati, attesi) || r[3].uscita != giornale.NomeGiornale {
		t.Fatalf("punto 5: i grep danno %q e %q, voluti %q con %q, e %q", r[2].uscita, r[3].uscita, doppione, m[1], giornale.NomeGiornale)
	}
	comandoDaRoot(t, "cmp", cartellaPrima+"/"+doppione, cartellaPrima+"/"+m[1])
	contieneTutto(t, "punto 5, l'altro storico", p.riesce(t, "", p.punti[5].nelTesto(t, cercaStorico))[0].uscita, m[1])
	return m[1]
}

// copia è il punto 6: prima i due modi in cui si può fermare, poi il giro intero.
func (p *provaProcedura) copia(t *testing.T, storico string) {
	t.Helper()
	const nuovo = scambio.CartellaDati + "/" + giornale.NomeGiornale
	intero := metti(t, p.punti[6].blocchi[0], segnaStorico, storico)
	soloGiornale := metti(t, p.punti[6].blocchi[0], segnaStorico+" ", "")
	confronta := p.punti[6].nelTesto(t, confrontaCopia)
	fermati := func(comando string) {
		t.Helper()
		r := p.esegui(t, "", comando)[0]
		if r.codice == 0 || !strings.Contains(r.uscita, "FERMATI: "+nuovo+" non copiato") || strings.Contains(r.uscita, "COPIATI") {
			t.Fatalf("punto 6: con un file già presente esce %d:\n%s", r.codice, r.uscita)
		}
	}
	// Un file diverso: ci si ferma e resta com'è. Lo storico intanto è copiato, e cmp lo dice uguale.
	altro := filepath.Join(t.TempDir(), "altro")
	must(t, os.WriteFile(altro, []byte("di qualcun altro\n"), 0o600))
	mettiFile(t, altro, nuovo)
	fermati(intero)
	if r := p.esegui(t, "", confronta)[0]; r.codice != 1 || !strings.Contains(r.uscita, "differ") || strings.Contains(r.uscita, "EOF") {
		t.Fatalf("punto 6: cmp su un file diverso: %+v", r)
	}
	if s := comandoDaRoot(t, "cat", nuovo); s != "di qualcun altro\n" {
		t.Fatalf("punto 6: il file di un altro è cambiato: %q", s)
	}
	p.riesce(t, "", strings.ReplaceAll(confronta, giornale.NomeGiornale, storico))
	comandoDaRoot(t, "rm", "--", nuovo)
	// Una copia a metà: si sposta e si rilancia con il solo nome che manca.
	metà := filepath.Join(t.TempDir(), "metà")
	must(t, os.WriteFile(metà, []byte(comandoDaRoot(t, "head", "-c", "40", cartellaPrima+"/"+giornale.NomeGiornale)), 0o600))
	mettiFile(t, metà, nuovo)
	fermati(soloGiornale)
	if r := p.esegui(t, "", confronta)[0]; r.codice != 1 || !strings.Contains(r.uscita, "EOF on ") || !strings.Contains(r.uscita, nuovo) {
		t.Fatalf("punto 6: cmp su una copia a metà: %+v", r)
	}
	p.riesce(t, "", p.punti[6].nelTesto(t, spostaCopiaRotta))
	contieneTutto(t, "punto 6, rilanciato", p.riesce(t, "", soloGiornale)[0].uscita, "COPIATI")
	uguali := func() {
		t.Helper()
		p.riesce(t, "", confronta, strings.ReplaceAll(confronta, giornale.NomeGiornale, storico))
	}
	uguali()
	fermati(soloGiornale) // spento dopo l'ultima copia: rilanciare non serve, sono già tutti uguali
	uguali()
	p.riesce(t, "", p.punti[6].nelTesto(t, copiaFinita))
	comandoDaRoot(t, "test", "-s", nuovo+".a-meta")
	// Il giro senza intoppi.
	comandoDaRoot(t, "rm", "--", nuovo, nuovo+".a-meta", scambio.CartellaDati+"/"+storico)
	contieneTutto(t, "punto 6", p.riesce(t, "", intero)[0].uscita, "COPIATI")
	uguali()
}

// riparte sono i punti 7, 8 e 9, e i controlli alla fine. storico è vuoto se i punti 5 e 6 sono stati saltati.
func (p *provaProcedura) riparte(t *testing.T, storico string) {
	t.Helper()
	r := p.riesce(t, backup.ParolaDiConferma+"\n", p.punti[7].blocchi[0])
	contieneTutto(t, "punto 7", r[0].uscita, "RIPRISTINO CONFERMATO")
	// Rilanciata dopo uno spegnimento: dice quello che c'è scritto nel README.
	const giàFatta = "questa non è una copia ripristinata da confermare"
	contieneTutto(t, "README, punto 7", p.punti[7].testo, giàFatta)
	if x := p.esegui(t, backup.ParolaDiConferma+"\n", p.punti[7].blocchi[0])[0]; x.codice == 0 || !strings.Contains(x.uscita, giàFatta) {
		t.Fatalf("punto 7 rifatto: %+v", x)
	}

	r = p.esegui(t, "", comandi(t, p.punti[8].blocchi[0])...)
	if r[0].codice != 0 || r[0].uscita != "database c'è" || r[2].codice != 0 {
		t.Fatalf("punto 8: %+v", r)
	}
	file := []string{databaseMacchina}
	if storico == "" {
		if r[1].codice == 0 || !strings.Contains(r[1].uscita, "giornale*.json") {
			t.Fatalf("punto 8: ls non dice che il giornale manca: %+v", r[1])
		}
		contieneTutto(t, "punto 8", r[2].uscita, "nessuna operazione (il giornale non c'è): niente in sospeso")
	} else {
		if r[1].codice != 0 {
			t.Fatalf("punto 8: %+v", r[1])
		}
		file = append(file, scambio.CartellaDati+"/"+storico, scambio.CartellaDati+"/"+giornale.NomeGiornale)
		contieneTutto(t, "punto 8", r[2].uscita, "risolta a mano", storico)
	}
	var elencati []string
	for _, riga := range strings.Split(r[1].uscita, "\n") {
		if campi := strings.Fields(riga); strings.HasPrefix(riga, "-") {
			elencati = append(elencati, campi[len(campi)-1])
			if campi[2] != utenteDelServizio || campi[3] != utenteDelServizio {
				t.Errorf("punto 8: non è di gestrip: %s", riga)
			}
		}
	}
	slices.Sort(file)
	if slices.Sort(elencati); !slices.Equal(elencati, file) {
		t.Errorf("punto 8: ls elenca %q, voluti %q", elencati, file)
	}

	if s := comandoDaRoot(t, "find", scambio.CartellaDati, "(", "!", "-user", utenteDelServizio, "-o", "!", "-group", utenteDelServizio, ")"); s != "" {
		t.Errorf("non sono di gestrip:\n%s", s)
	}

	c := comandi(t, p.punti[9].blocchi[0])
	comandoDaRoot(t, "systemctl", "enable", "--now", "gestrip-notte.timer") // spento a metà del punto 9: si rifà tutto
	if r := p.esegui(t, "", c...); r[0].codice != 0 {
		t.Fatalf("punto 9: %+v", r[0])
	}
	aspettaChe(t, "punto 9: GestRip non risponde «ok»", time.Minute, func() bool {
		r := p.esegui(t, "", c[2])[0]
		return r.codice == 0 && r.uscita == "ok"
	})
	if r := p.riesce(t, "", c[1])[0]; r.uscita != "active" {
		t.Errorf("punto 9: gestrip.service è %q", r.uscita)
	}

	// Alla fine: di nuovo tutto abilitato, i dati sono quelli del backup, e per posa.sh è già tutto com'è giusto.
	if r := p.riesce(t, "", comandi(t, p.punti[1].blocchi[1])[2])[0]; !righeTutte(r.uscita, 3, "enabled") {
		t.Errorf("unità non abilitate: %q", r.uscita)
	}
	clienti := daGestrip(t, "python3", "-I", "-c", `import sqlite3
for r in sqlite3.connect("file:`+databaseMacchina+`?mode=ro", uri=True).execute("SELECT nome FROM clienti"): print(r[0])`)
	if clienti != clientePrima+"\n" {
		t.Errorf("clienti dopo il ripristino: %q", clienti)
	}
	contieneTutto(t, "posa rifatta", p.riesce(t, "", p.posa)[0].uscita, "niente da fare, era già tutto a posto", "GestRip lavora")
}

// macchinaPosata controlla che la macchina sia usa e getta e senza GestRip, ci mette GestRip con posa.sh (gestrip.service non avviato) e
// alla fine toglie tutto: le unità della posa e altreUnità, le sue cartelle e altriLuoghi. La usa anche la prova della chiavetta (230).
func (p *provaProcedura) macchinaPosata(t *testing.T, altreUnità, altriLuoghi []string) {
	t.Helper()
	// Da qui in poi niente salti: quello che manca è un errore.
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Fatal("la prova crea e cancella in /opt, /etc e /var/lib: gira solo sulla macchina usa e getta di GitHub")
	}
	io, err := user.Current()
	must(t, err)
	if io.Uid == "0" {
		t.Fatal("la prova va lanciata da un utente normale: a root ci pensa sudo")
	}
	for _, c := range []string{"sudo", "systemctl", "curl", "python3", "pgrep"} {
		_, err := exec.LookPath(c)
		must(t, err)
	}
	binario := filepath.Join(t.TempDir(), "gestrip")
	build := exec.Command("go", "build", "-tags", "nodynamic", "-o", binario,
		"-ldflags=-X github.com/L0cutus/gestrip/internal/versione.Versione=1.4.0", ".")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	comandoDaRoot(t, "true")
	const (
		cartellaUnità    = "/etc/systemd/system/"
		aggiunta         = cartellaUnità + "gestrip.service.d"
		cartellaLogind   = "/etc/systemd/logind.conf.d"
		cartellaMacchina = "/etc/gestrip"
	)
	unità := append([]string{"gestrip-scambio.path", "gestrip-notte.timer", "gestrip.service", "gestrip-scambio.service", "gestrip-notte.service"}, altreUnità...)
	luoghi := append([]string{scambio.Radice, scambio.CartellaDati, scambio.CartellaStato, cartellaMacchina, aggiunta, cartellaLogind + "/gestrip.conf"}, altriLuoghi...)
	for _, u := range unità {
		luoghi = append(luoghi, cartellaUnità+u)
		if s := mostra(t, u, "LoadState"); s != "not-found" {
			t.Fatalf("%s: LoadState %q: forse è un GestRip vero, la prova non tocca niente", u, s)
		}
	}
	for _, l := range slices.Clone(luoghi) { // posa.sh prepara accanto e poi rinomina
		luoghi = append(luoghi, l+".posa-tmp")
	}
	for _, l := range luoghi {
		if _, err := os.Lstat(l); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s c'è già (o non si guarda: %v): la prova non tocca niente", l, err)
		}
	}
	// posa.sh toglie anche i resti di pose interrotte, di chiunque siano: se ce ne sono ci si ferma, e non si puliscono.
	resti, err := filepath.Glob(cartellaUnità + "*.posa-tmp")
	must(t, err)
	if _, err := os.Lstat(cartellaLogind + ".posa-tmp"); !errors.Is(err, fs.ErrNotExist) {
		resti = append(resti, cartellaLogind+".posa-tmp")
	}
	if len(resti) != 0 {
		t.Fatalf("resti di un'altra posa: %q: la prova non tocca niente", resti)
	}
	senza := func(archivio string) bool { // getent esce con 2 se il nome non c'è
		var uscita *exec.ExitError
		return errors.As(exec.Command("getent", archivio, utenteDelServizio).Run(), &uscita) && uscita.ExitCode() == 2
	}
	if !senza("passwd") || !senza("group") {
		t.Fatalf("l'utente o il gruppo %s c'è già: la prova non tocca niente", utenteDelServizio)
	}
	var spazio unix.Statfs_t
	must(t, unix.Statfs(filepath.Dir(scambio.CartellaDati), &spazio))
	if libero := spazio.Bavail * uint64(spazio.Bsize); libero < backup.MargineSpazio+1<<30 {
		t.Fatalf("in /var/lib ci sono %d byte liberi: backup e restore ne vogliono almeno 10 GiB", libero)
	}
	abilitato := func(u string) string {
		b, _ := exec.Command("systemctl", "is-enabled", u).Output() // esce con un errore anche per «static»
		return strings.TrimSpace(string(b))
	}
	sonnoPrima := map[string]string{}
	var daRiaccendere []string // i target del sonno che maschera la posa
	for _, s := range []string{"sleep.target", "suspend.target", "hibernate.target", "hybrid-sleep.target"} {
		switch prima := abilitato(s); prima { // la stessa domanda di posa.sh
		case "":
			t.Fatalf("%s: systemctl is-enabled non risponde", s)
		case "masked":
		default:
			daRiaccendere = append(daRiaccendere, s)
			sonnoPrima[s] = prima
		}
	}
	_, errLogind := os.Lstat(cartellaLogind)

	// Fino a qui non c'era niente di tutto questo: quello che c'è dopo è della prova.
	t.Cleanup(func() {
		if t.Failed() {
			s, _ := lanciaDaRoot("journalctl", "--no-pager", "-n", "120", "-u", "gestrip.service", "-u", "gestrip-scambio.service")
			t.Log(s)
		}
		// Un comando può fallire se la prova si è fermata presto; conta com'è la macchina alla fine.
		for _, u := range unità {
			_, _ = lanciaDaRoot("systemctl", "disable", "--now", u)
			_, _ = lanciaDaRoot("systemctl", "reset-failed", u)
		}
		_, _ = lanciaDaRoot(append([]string{"rm", "-rf", "--one-file-system", "--"}, luoghi...)...)
		if errors.Is(errLogind, fs.ErrNotExist) {
			_, _ = lanciaDaRoot("rmdir", "--", cartellaLogind)
		}
		_, _ = lanciaDaRoot(append([]string{"systemctl", "unmask"}, daRiaccendere...)...)
		_, _ = lanciaDaRoot("userdel", utenteDelServizio)
		_, _ = lanciaDaRoot("systemctl", "daemon-reload")
		for _, l := range luoghi {
			if _, err := os.Lstat(l); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("pulizia: resta %s (%v)", l, err)
			}
		}
		for _, u := range unità {
			if s, err := lanciaDaRoot("systemctl", "show", "-p", "LoadState,ActiveState", u); err != nil ||
				!strings.Contains(s, "LoadState=not-found") || !strings.Contains(s, "ActiveState=inactive") {
				t.Errorf("pulizia: %s è %q %v", u, s, err)
			}
		}
		for u, prima := range sonnoPrima {
			if s := abilitato(u); s != prima {
				t.Errorf("pulizia: %s era %q, adesso è %q", u, prima, s)
			}
		}
		if !senza("passwd") || !senza("group") {
			t.Errorf("pulizia: l'utente o il gruppo %s c'è ancora", utenteDelServizio)
		}
	})

	// La posa vera. Sola differenza: niente volume cifrato, che qui non c'è.
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "gestrip.service"))
	must(t, err)
	avvio := regexp.MustCompile(`(?m)^ExecStart=.*$`).FindAllString(string(b), -1)
	if len(avvio) != 1 {
		t.Fatalf("gestrip.service: righe ExecStart %q", avvio)
	}
	f := filepath.Join(t.TempDir(), "prova.conf")
	must(t, os.WriteFile(f, []byte("[Service]\nExecStart=\n"+avvio[0]+" -senza-volume-cifrato\n"), 0o600))
	comandoDaRoot(t, "install", "-D", "-m", "0644", f, aggiunta+"/prova.conf")
	posa, err := filepath.Abs(filepath.Join("..", "..", "deploy", "posa.sh"))
	must(t, err)
	p.posa = "bash '" + posa + "' '" + binario + "'"
	contieneTutto(t, "posa", p.riesce(t, "", p.posa)[0].uscita, "gestrip.service abilitato, non avviato")
}

func TestProceduraConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaProcedura) != "1" {
		t.Skipf("prova vera con sudo e systemd, solo in CI; si accende con %s=1", accensioneProvaProcedura)
	}
	p := &provaProcedura{punti: leggiProcedura(t, sezioneRipristino), stato: leggiProcedura(t, sezioneStato), segno: rand.Text()}
	if len(p.punti) != 10 || len(p.stato) != 6 {
		t.Fatalf("README: %d e %d punti", len(p.punti)-1, len(p.stato)-1)
	}
	p.macchinaPosata(t, nil, []string{cartellaPrima, cartellaRipristino, cartellaAMetà, cartellaArchivi})

	// Un negozio con un cliente, il suo backup vero, e un cliente arrivato dopo.
	const programma = scambio.Radice + "/current/bin/gestrip"
	p.negozio(t)
	comandoDaRoot(t, "install", "-d", "-o", utenteDelServizio, "-g", utenteDelServizio, "-m", "0700", cartellaArchivi)
	fatto := daGestrip(t, programma, "backup", "-cartella", cartellaArchivi)
	contieneTutto(t, "backup", fatto, "backup riuscito")
	if p.archivio = regexp.MustCompile(cartellaArchivi + `/gestrip-backup-\S+\.tar\.age`).FindString(fatto); p.archivio == "" {
		t.Fatalf("backup: non dice l'archivio:\n%s", fatto)
	}
	vivo := databaseConClienti(t, clientePrima, clienteDopo)

	if !t.Run("database rovinato, nessuna operazione in sospeso", func(t *testing.T) { p.databaseRovinato(t, vivo) }) {
		return
	}
	comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
	comandoDaRoot(t, "rm", "-rf", "--one-file-system", "--", cartellaPrima)
	if !t.Run("dati in movimento", func(t *testing.T) { p.datiSpostatiAMetà(t, vivo) }) {
		return
	}
	t.Run("stato rovinato", p.statoRovinato)
}

// databaseRovinato è il giro senza i punti 5 e 6.
func (p *provaProcedura) databaseRovinato(t *testing.T, vivo string) {
	rotto := copiaDi(t, vivo)
	rovina(t, rotto, "in mezzo")
	mettiDatabase(t, rotto)
	comandoDaRoot(t, "systemctl", "start", "gestrip.service")
	aspettaChe(t, "la pagina di blocco non dice che il database è rovinato", time.Minute, func() bool { return paginaDiBlocco("risulta rovinato") })
	aspettaChe(t, "in journalctl -u gestrip non c'è il motivo", 10*time.Second, func() bool {
		return strings.Contains(comandoDaRoot(t, "journalctl", "--no-pager", "-u", "gestrip"), "rovinato")
	})

	p.fermaTutto(t)
	if !p.siSaltano(t) {
		t.Fatal("senza giornale e senza stato i punti 5 e 6 si saltano")
	}
	// Lo stesso con un aggiornamento già finito bene.
	id := strings.Repeat("a", 32)
	mettiFile(t, giornaleDiProva(t, "1.3.0", "1.4.0", id, true), scambio.CartellaDati+"/"+giornale.NomeGiornale)
	mettiStato(t, statoDiProva(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id, Da: "1.3.0", A: "1.4.0"}))
	if !p.siSaltano(t) {
		t.Fatal("con un aggiornamento riuscito i punti 5 e 6 si saltano")
	}
	prima := p.impronte(t, scambio.CartellaDati)
	p.nienteDiPrima(t)
	p.ripristina(t)
	if r := p.esegui(t, "", p.punti[2].nelTesto(t, guardaPrima))[0]; strings.Count(r.uscita, "No such file or directory") != 1 {
		t.Fatalf("punto 2: una cartella rimasta non si vede: %+v", r)
	}
	p.scambia(t, false)
	p.riparte(t, "")
	dopo := p.impronte(t, cartellaPrima)
	for nome, impronta := range prima {
		if dopo[nome] != impronta {
			t.Errorf("nella cartella di prima è cambiato %s", nome)
		}
	}
}

// datiSpostatiAMetà è il giro intero, dopo un aggiornamento morto mentre l'aiutante spostava i dati.
func (p *provaProcedura) datiSpostatiAMetà(t *testing.T, vivo string) {
	id := strings.Repeat("b", 32)
	posto := databaseMacchina + ".dopo-" + id + "-20261229T210000Z"
	mettiDatabase(t, vivo)
	mettiFile(t, vivo, posto)
	mettiFile(t, giornaleDiProva(t, "1.4.0", "1.5.0", id, false), scambio.CartellaDati+"/"+giornale.NomeGiornale)
	mettiStato(t, statoDiProva(t, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: id, Da: "1.4.0", A: "1.5.0", DatiNuovi: posto}))
	comandoDaRoot(t, "systemctl", "start", "gestrip.service")
	aspettaChe(t, "la pagina di blocco non si vede", time.Minute, func() bool { return paginaDiBlocco("") })
	acc, err := scambio.Accensione()
	must(t, err)
	aspettaChe(t, "l'aiutante non ha guardato", time.Minute, func() bool { // e rifiuta: qui non c'è niente da finire
		già, err := scambio.GiàTentata(scambio.FileRipresa, id, acc)
		return err == nil && già
	})

	p.fermaTutto(t)
	if p.siSaltano(t) {
		t.Fatal("con «dati-in-movimento» i punti 5 e 6 non si saltano")
	}
	prima := p.impronte(t, scambio.CartellaDati)
	if err := p.datiInMovimento(t, scambio.CartellaDati); err == nil {
		t.Fatal("prima della procedura gli aggiornamenti devono essere rifiutati")
	}
	p.nienteDiPrima(t)
	p.spentoNelRipristino(t)
	contieneTutto(t, "punto 3, avviso", p.ripristina(t), "dati-in-movimento", "Il ripristino va avanti lo stesso")
	p.scambia(t, true)
	storico := p.risolvi(t, id)
	if err := p.datiInMovimento(t, scambio.CartellaDati); err == nil {
		t.Fatal("senza la copia del punto 6 gli aggiornamenti devono restare rifiutati")
	}
	p.copia(t, storico)
	p.riparte(t, storico)
	if err := p.datiInMovimento(t, scambio.CartellaDati); err != nil {
		t.Errorf("alla fine gli aggiornamenti sono ancora rifiutati: %v", err)
	}
	dopo := p.impronte(t, cartellaPrima)
	dopo[giornale.NomeGiornale] = dopo[storico] // la risoluzione sposta il giornale nello storico, senza cambiarlo
	for nome, impronta := range prima {
		if dopo[nome] != impronta {
			t.Errorf("nella cartella di prima è cambiato %s", nome)
		}
	}
}

// La sezione dello stato rovinato: un comando a punto, e nessun segnaposto.
func TestProceduraDelloStatoNelREADME(t *testing.T) {
	var comandiDati []string
	for i, p := range leggiProcedura(t, sezioneStato) {
		for _, b := range p.blocchi {
			if err := bashValido(b); err != nil || len(comandi(t, b)) != 1 {
				t.Errorf("punto %d: %v\n%s", i, err, b)
			}
			comandiDati = append(comandiDati, fmt.Sprintf("%d %s", i, b))
		}
	}
	const programma = scambio.Radice + "/current/bin/gestrip "
	voluti := []string{
		"2 runuser -u gestrip -- " + programma + "giornale stato -db " + databaseMacchina,
		"3 " + programma + scambio.ComandoRicostruisci,
		"4 " + programma + scambio.ComandoRicostruisci + " -conferma " + scambio.ParolaRicostruisci,
	}
	if !slices.Equal(comandiDati, voluti) {
		t.Errorf("comandi: %q", comandiDati)
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "README.md"))
	must(t, err)
	contieneTutto(t, "README", strings.Join(strings.Fields(string(b)), " "), scambio.NonSiSaDeiDati, scambio.ErrNienteDaRicostruire.Error())
}

// statoRovinato è la seconda procedura, dopo la prima: stato e registro dell'aiutante che non si leggono, e una richiesta rimasta lì. Alla
// fine la stessa richiesta torna, con tutto acceso: l'aiutante vero la toglie e non fa niente.
func (p *provaProcedura) statoRovinato(t *testing.T) {
	id := strings.Repeat("b", 32) // quella risolta a mano nel ramo di prima: il giornale la conosce
	rotto := filepath.Join(t.TempDir(), "rotto")
	must(t, os.WriteFile(rotto, []byte(`{"formato":1,"mass`), 0o600))
	mettiStato(t, rotto)
	registroRotto := filepath.Join(t.TempDir(), "registro")
	must(t, os.WriteFile(registroRotto, []byte(`{"id":"b`), 0o600))
	comandoDaRoot(t, "install", "-m", "0644", registroRotto, scambio.FileRegistro)
	b, err := scambio.CodificaRichiesta(scambio.Richiesta{Id: id, Versione: "1.5.0", Sorgente: "/var/lib/gestrip/pacchetto"})
	must(t, err)
	richiesta := filepath.Join(t.TempDir(), "richiesta")
	must(t, os.WriteFile(richiesta, b, 0o600))
	const postoRichiesta = scambio.CartellaRichiesta + "/" + scambio.NomeRichiesta
	guarda, conferma := p.stato[3].blocchi[0], p.stato[4].blocchi[0]
	rifiuta := func(dice string) string {
		t.Helper()
		r := p.esegui(t, "", conferma)[0]
		if r.codice != 1 || !strings.Contains(r.uscita, dice) {
			t.Fatalf("voluto un rifiuto con «%s»: %+v", dice, r)
		}
		return r.uscita
	}

	rifiuta(scambio.NomeServizio) // tutto acceso
	p.fermaTutto(t)
	contieneTutto(t, "punto 2", p.riesce(t, "", p.stato[2].blocchi[0])[0].uscita, "risolta a mano")
	mettiFile(t, richiesta, postoRichiesta)
	sposta := regexp.MustCompile(`(?m)^\s*(mv -nT \S+ \S+)$`).FindStringSubmatch(rifiuta("richiesta di scambio"))
	if sposta == nil {
		t.Fatal("il rifiuto non dice come spostare la richiesta")
	}
	p.riesce(t, "", sposta[1])

	// Un programma che può lanciare solo root non è quello che dovrà partire.
	const programma = scambio.Radice + "/current/bin/gestrip"
	comandoDaRoot(t, "chmod", "0700", programma)
	rifiuta("non porta a una versione che funziona")
	comandoDaRoot(t, "chmod", "0755", programma)

	prima := p.impronte(t, scambio.CartellaStato)
	testo := p.riesce(t, "", guarda)[0].uscita
	contieneTutto(t, "punto 3", testo, "Versione in uso: 1.4.0", id, "risolta a mano", "-conferma "+scambio.ParolaRicostruisci)
	if strings.Contains(testo, scambio.NonSiSaDeiDati) {
		t.Errorf("il giornale dice com'è finita:\n%s", testo)
	}
	if dopo := p.impronte(t, scambio.CartellaStato); !maps.Equal(prima, dopo) {
		t.Errorf("senza conferma è cambiato qualcosa: %v, era %v", dopo, prima)
	}
	contieneTutto(t, "punto 4", p.riesce(t, "", conferma)[0].uscita, "Fatto")
	contieneTutto(t, "README, punto 4", p.stato[4].testo, scambio.ErrGiàRicostruito.Error()[:len("lo stato è già stato ricostruito")])
	rifiuta(scambio.ErrGiàRicostruito.Error()) // rilanciato
	dopo := p.impronte(t, scambio.CartellaStato)
	for _, originale := range []string{filepath.Base(scambio.FileStato), scambio.NomeRegistro} {
		copie := 0
		for nome, impronta := range dopo {
			if strings.HasPrefix(nome, originale+".rovinato-") && impronta == prima[originale] {
				copie++
			}
		}
		if copie != 1 {
			t.Errorf("%s rovinato: %d copie conservate", originale, copie)
		}
	}

	c := comandi(t, p.punti[9].blocchi[0])
	p.riesce(t, "", c[0])
	sano := func() bool { r := p.esegui(t, "", c[2])[0]; return r.codice == 0 && r.uscita == "ok" }
	aspettaChe(t, "GestRip non risponde «ok»", time.Minute, sano)

	// La richiesta vecchia, con la path accesa e l'aiutante vero.
	leggi := func() string {
		return comandoDaRoot(t, "cat", scambio.FileStato) + comandoDaRoot(t, "readlink", scambio.Radice+"/current") +
			mostra(t, scambio.NomeServizio, "MainPID") + mostra(t, scambio.NomeServizio, "NRestarts")
	}
	comEra := leggi()
	for _, x := range []struct{ id, dice string }{{id, "richiesta già eseguita, non la ripeto"}, {strings.Repeat("c", 32), "non la riprendo da solo"}} {
		b, err := scambio.CodificaRichiesta(scambio.Richiesta{Id: x.id, Versione: "1.5.0", Sorgente: "/var/lib/gestrip/pacchetto"})
		must(t, err)
		must(t, os.WriteFile(richiesta, b, 0o600))
		p.richiestaVecchia(t, richiesta, postoRichiesta, x.dice)
		if s := leggi(); s != comEra || !sano() {
			t.Errorf("con la richiesta vecchia %s è cambiato qualcosa:\n%s\nera:\n%s", x.id, s, comEra)
		}
	}
}

// richiestaVecchia rimette una richiesta che nessuno aspetta e guarda perché l'aiutante la rifiuta.
func (p *provaProcedura) richiestaVecchia(t *testing.T, richiesta, postoRichiesta, dice string) {
	t.Helper()
	giri := mostra(t, scambio.NomeAiutante, "InvocationID")
	mettiFile(t, richiesta, postoRichiesta+".prova") // il nome giusto arriva tutto insieme, come fa il comando
	comandoDaRoot(t, "mv", "-nT", postoRichiesta+".prova", postoRichiesta)
	aspettaChe(t, "l'aiutante non ha tolto la richiesta vecchia", time.Minute, func() bool {
		return p.esegui(t, "", "test ! -e "+postoRichiesta)[0].codice == 0 && mostra(t, scambio.NomeAiutante, "InvocationID") != giri &&
			mostra(t, scambio.NomeAiutante, "ActiveState") == "failed"
	})
	giro := mostra(t, scambio.NomeAiutante, "InvocationID")
	aspettaChe(t, "nel journal di quel giro non c'è «"+dice+"»", 10*time.Second, func() bool { // la riga può arrivare dopo la fine
		return strings.Contains(comandoDaRoot(t, "journalctl", "--no-pager", "_SYSTEMD_INVOCATION_ID="+giro), dice)
	})
}

// Il passo della CI c'è, accende la prova e pretende la riga del suo PASS.
func TestPassoDellaProceduraInCI(t *testing.T) {
	controllaPassoInCI(t, "procedura di ripristino del README con systemd vero", accensioneProvaProcedura, "TestProceduraConSystemdVero", "procedura.txt")
}
