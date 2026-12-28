package apparecchio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// datiModello sono i byte del modello inventato dei test.
var datiModello = []byte("pesi inventati del modello di prova della slice 203\n")

// catalogoProva ha una voce sola, «prova-0.8b», per datiModello.
func catalogoProva() modelli.Catalogo {
	s := sha256.Sum256(datiModello)
	return modelli.Catalogo{Versione: modelli.VersioneCatalogo, Modelli: []modelli.Voce{{Nome: "prova-0.8b",
		File: "prova-0.8b.gguf", URL: "https://esempio.invalid/prova-0.8b.gguf", Dimensione: int64(len(datiModello)),
		SHA256: hex.EncodeToString(s[:]), Licenza: "Apache-2.0"}}}
}

// regoleProva: il catalogo di prova e l'intervallo effimero di Linux di default, mai quello della macchina.
func regoleProva() Regole {
	c := catalogoProva()
	return Regole{Catalogo: &c, Effimere: &Intervallo{Primo: 32768, Ultimo: 60999}}
}

// eseguibile scrive un programma finto (mai avviato qui) con i permessi dati e ne dà il percorso.
func eseguibile(t *testing.T, perm os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "llama-server")
	if err := os.WriteFile(p, []byte("#!/bin/sh\nexit 0\n"), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, perm); err != nil {
		t.Fatal(err)
	}
	return p
}

// cartellaModelli è una cartella dei modelli come la vuole serve (0700: t.TempDir segue la umask).
func cartellaModelli(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0o700); err != nil {
		t.Fatal(err)
	}
	return d
}

func ricetta(programma, cartella string) string {
	r := "sidecar_estrazione_modello = prova-0.8b\nsidecar_estrazione_programma = " + programma +
		"\nsidecar_estrazione_porta = 27301\n"
	if cartella != "" {
		r += "modelli_cartella = " + cartella + "\n"
	}
	return r
}

// La ricetta fissa dell'estrazione (slice 203, D-206): il nome di una voce del catalogo, il programma e la porta; gli
// argomenti li compone GestRip, sempre gli stessi (quelli della corsa vera della 112), con l'ambiente che ha solo
// CUDA_VISIBLE_DEVICES vuoto.
func TestRicettaEstrazione(t *testing.T) {
	prog := eseguibile(t, 0o755)
	cartella := t.TempDir()
	c, err := LeggiCon(scrivi(t, ricetta(prog, cartella)+"sidecar_estrazione_salute = /v1/models\n"), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Sidecar) != 1 || c.CartellaModelli != cartella {
		t.Fatalf("configurazione: %+v", c)
	}
	// Il nome del modello per l'assistente (slice 201e-1) è quello della voce del catalogo, senza righe in più.
	if c.ModelloEstrazione != "prova-0.8b" || c.Sidecar[0].Nome != SidecarEstrazione {
		t.Errorf("modello dell'estrazione %q, nome %q", c.ModelloEstrazione, c.Sidecar[0].Nome)
	}
	e := c.Sidecar[0]
	want := []string{"-m", filepath.Join(cartella, "prova-0.8b.gguf"), "--host", "127.0.0.1", "--port", "{porta}",
		"--device", "none", "-ngl", "0", "-t", "4", "-c", "2048", "-np", "1", "--jinja", "--reasoning", "off",
		"-n", "256", "--cache-ram", "0"}
	if e.Nome != "estrazione" || e.Programma != prog || e.Porta != 27301 || e.Salute != "/v1/models" ||
		strings.Join(e.Argomenti, "|") != strings.Join(want, "|") ||
		strings.Join(e.Ambiente, "|") != "CUDA_VISIBLE_DEVICES=" || e.PrimaDiAvviare == nil {
		t.Errorf("estrazione: %+v", e)
	}
	if ThreadEstrazione != 4 {
		t.Errorf("ThreadEstrazione %d", ThreadEstrazione)
	}
	if err := e.Controlla(); err != nil {
		t.Errorf("il comando composto non passa il controllo del supervisore: %v", err)
	}
	// Senza modelli_cartella: la cartella di «gestrip modelli».
	c, err = LeggiCon(scrivi(t, ricetta(prog, "")), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	if c.Sidecar[0].Argomenti[1] != "/var/lib/gestrip-models/prova-0.8b.gguf" || c.CartellaModelli != "" ||
		c.Sidecar[0].Salute != "" {
		t.Errorf("cartella di default: %+v", c.Sidecar[0])
	}
}

func TestRicettaEstrazioneRifiuti(t *testing.T) {
	prog := eseguibile(t, 0o755)
	errore := func(testo string, regole Regole, vuole ...string) {
		t.Helper()
		c, err := LeggiCon(scrivi(t, testo), regole)
		if err == nil {
			t.Errorf("%q accettato: %+v", testo, c.Sidecar)
			return
		}
		for _, v := range vuole {
			if !strings.Contains(err.Error(), v) {
				t.Errorf("%q: %v; voglio %q", testo, err, v)
			}
		}
	}
	r := regoleProva()
	// Le tre righe vanno insieme; il messaggio dice quale manca.
	modello := "sidecar_estrazione_modello = prova-0.8b\n"
	programma := "sidecar_estrazione_programma = " + prog + "\n"
	porta := "sidecar_estrazione_porta = 27301\n"
	errore(programma+porta, r, "manca «sidecar_estrazione_modello»")
	errore(modello+porta, r, "manca «sidecar_estrazione_programma»")
	errore(modello+programma, r, "manca «sidecar_estrazione_porta»")
	errore("sidecar_estrazione_salute = /health\n", r, "manca «sidecar_estrazione_modello»")
	errore(modello, r, "sidecar_estrazione_programma", "sidecar_estrazione_porta")
	// La vecchia riga libera della 111 si rifiuta e dice cosa scrivere.
	errore("sidecar_estrazione = /opt/llama-server -m /opt/m.gguf --port {porta}\nsidecar_estrazione_porta = 27301\n", r,
		"sidecar_estrazione_modello", "sidecar_estrazione_programma")
	errore(ricetta(prog, "")+"sidecar_estrazione = /opt/llama-server --port {porta}\n", r, "sidecar_estrazione_modello")
	// Righe che la ricetta non ha.
	errore(ricetta(prog, "")+"sidecar_estrazione_argomenti = -t 8\n", r, "chiave sconosciuta")
	errore(ricetta(prog, "")+"sidecar_trascrizione_modello = prova-0.8b\n", r, "chiave sconosciuta")
	errore(ricetta(prog, "")+"sidecar_estrazione_modello = prova-0.8b\n", r, "una volta per chiave")
	// Un nome che il catalogo incorporato non ha.
	errore(strings.Replace(ricetta(prog, ""), "prova-0.8b", "altro-9b", 1), r, "«altro-9b»", "catalogo")
	errore(strings.Replace(ricetta(prog, ""), "prova-0.8b", "", 1), r, "sidecar_estrazione_modello")
	vuoto := Regole{Catalogo: &modelli.Catalogo{Versione: 1}, Effimere: r.Effimere}
	errore(ricetta(prog, ""), vuoto, "«prova-0.8b»", "il catalogo di questo GestRip è vuoto")
	// La cartella dei modelli: assoluta e pulita.
	errore(ricetta(prog, "modelli"), r, "modelli_cartella")
	errore(ricetta(prog, "/var/lib/gestrip-models/"), r, "modelli_cartella")
	errore(ricetta(prog, "/var/lib/../gestrip-models"), r, "modelli_cartella")
	errore(ricetta(prog, "/"), r, "modelli_cartella")
}

// Il programma dell'estrazione: assoluto, un file regolare ed eseguibile, controllato alla lettura del file
// dell'apparecchio. Un collegamento si segue: va bene se porta a un file regolare eseguibile (/opt/gestrip/current/
// sarà probabilmente un collegamento alla versione installata).
func TestProgrammaEstrazione(t *testing.T) {
	r := regoleProva()
	buono := eseguibile(t, 0o755)
	for _, perm := range []os.FileMode{0o755, 0o700, 0o500, 0o711, 0o744} {
		if _, err := LeggiCon(scrivi(t, ricetta(eseguibile(t, perm), "")), r); err != nil {
			t.Errorf("%04o: %v", perm, err)
		}
	}
	collegamento := filepath.Join(t.TempDir(), "current-llama-server")
	if err := os.Symlink(buono, collegamento); err != nil {
		t.Fatal(err)
	}
	c, err := LeggiCon(scrivi(t, ricetta(collegamento, "")), r)
	if err != nil {
		t.Errorf("collegamento a un eseguibile: %v", err)
	} else if c.Sidecar[0].Programma != collegamento {
		t.Errorf("programma %q: deve restare il collegamento scritto", c.Sidecar[0].Programma)
	}
	nonEseguibile := eseguibile(t, 0o644)
	collegamentoNo := filepath.Join(t.TempDir(), "llama-server")
	if err := os.Symlink(nonEseguibile, collegamentoNo); err != nil {
		t.Fatal(err)
	}
	// Il programma che manca non è più un rifiuto: TestProgrammaEstrazioneAssente.
	for _, caso := range []struct{ programma, vuole string }{
		{"llama-server", "percorso assoluto"},
		{"./bin/llama-server", "percorso assoluto"},
		{filepath.Join(buono, "llama-server"), "il programma non si legge"}, // un file al posto di una cartella
		{t.TempDir(), "non è un file regolare"},
		{nonEseguibile, "non è eseguibile"},
		{collegamentoNo, "non è eseguibile"},
	} {
		_, err := LeggiCon(scrivi(t, ricetta(caso.programma, "")), r)
		if err == nil || !strings.Contains(err.Error(), caso.vuole) || !strings.Contains(err.Error(), "sidecar_estrazione_programma") {
			t.Errorf("%q: %v; voglio %q", caso.programma, err, caso.vuole)
		}
	}
}

// Una cartella che non si può attraversare: il programma non si legge, non è «assente» (slice 260).
func TestProgrammaEstrazioneCartellaChiusa(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	chiusa := t.TempDir()
	if err := os.Chmod(chiusa, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(chiusa, 0o700) })
	_, err := LeggiCon(scrivi(t, ricetta(filepath.Join(chiusa, "llama-server"), "")), regoleProva())
	if err == nil || !strings.Contains(err.Error(), "il programma non si legge") {
		t.Errorf("cartella chiusa: %v", err)
	}
}

// Le porte dei sidecar (estrazione e trascrizione) nell'intervallo effimero del sistema si rifiutano: una connessione
// in uscita può prenderle prima del figlio. L'intervallo è iniettato, mai quello della macchina.
func TestPorteEffimere(t *testing.T) {
	prog := eseguibile(t, 0o755)
	r := regoleProva()
	r.Effimere = &Intervallo{Primo: 20000, Ultimo: 30000}
	for _, testo := range []string{
		ricetta(prog, ""),
		"sidecar_trascrizione = /opt/stt {porta}\nsidecar_trascrizione_porta = 20000\n",
		"sidecar_trascrizione = /opt/stt {porta}\nsidecar_trascrizione_porta = 30000\n",
	} {
		_, err := LeggiCon(scrivi(t, testo), r)
		if err == nil || !strings.Contains(err.Error(), "porte effimere") || !strings.Contains(err.Error(), "20000-30000") {
			t.Errorf("%q: %v", testo, err)
		}
	}
	// Il messaggio dice gli spazi liberi, solo quelli che non sono vuoti (revisione B1).
	for _, caso := range []struct {
		intervallo Intervallo
		vuole      []string
		non        []string
	}{
		{Intervallo{20000, 30000}, []string{"scegline una fra 1024 e 19999 o fra 30001 e 65535"}, nil},
		{Intervallo{1024, 60999}, []string{"scegline una fra 61000 e 65535"}, []string{"1024 e"}},
		{Intervallo{1025, 65535}, []string{"scegline una fra 1024 e 1024"}, []string{"65535 e"}},
		{Intervallo{1024, 65534}, []string{"scegline una fra 65535 e 65535"}, []string{"1024 e"}},
		{Intervallo{1024, 65535}, []string{"nessuna porta possibile", "ip_local_port_range"}, []string{"scegline"}},
		{Intervallo{1, 65535}, []string{"nessuna porta possibile", "ip_local_port_range"}, []string{"scegline"}},
	} {
		r.Effimere = &caso.intervallo
		_, err := LeggiCon(scrivi(t, ricetta(prog, "")), r)
		if err == nil {
			t.Errorf("%+v: porta accettata", caso.intervallo)
			continue
		}
		for _, v := range caso.vuole {
			if !strings.Contains(err.Error(), v) {
				t.Errorf("%+v: %v; voglio %q", caso.intervallo, err, v)
			}
		}
		for _, v := range caso.non {
			if strings.Contains(err.Error(), v) {
				t.Errorf("%+v: %v; non voglio %q", caso.intervallo, err, v)
			}
		}
	}
	r.Effimere = &Intervallo{Primo: 20000, Ultimo: 30000}
	for _, testo := range []string{
		strings.Replace(ricetta(prog, ""), "27301", "19999", 1),
		"sidecar_trascrizione = /opt/stt {porta}\nsidecar_trascrizione_porta = 30001\n",
	} {
		if _, err := LeggiCon(scrivi(t, testo), r); err != nil {
			t.Errorf("%q: %v", testo, err)
		}
	}
}

func TestIntervalloEffimero(t *testing.T) {
	dir := t.TempDir()
	for _, caso := range []struct {
		testo string
		want  Intervallo
	}{
		{"32768\t60999\n", Intervallo{32768, 60999}},
		{"1024 65000", Intervallo{1024, 65000}},
		{"10000\t20000\n", Intervallo{10000, 20000}},
		{"", IntervalloEffimeroDiDefault},
		{"60999\t32768\n", IntervalloEffimeroDiDefault},
		{"abc def\n", IntervalloEffimeroDiDefault},
		{"0 70000\n", IntervalloEffimeroDiDefault},
		{"32768\n", IntervalloEffimeroDiDefault},
	} {
		p := filepath.Join(dir, "ip_local_port_range")
		if err := os.WriteFile(p, []byte(caso.testo), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := leggiIntervallo(p); got != caso.want {
			t.Errorf("%q: %+v; voglio %+v", caso.testo, got, caso.want)
		}
	}
	if got := leggiIntervallo(filepath.Join(dir, "manca")); got != IntervalloEffimeroDiDefault {
		t.Errorf("file che manca: %+v", got)
	}
	if IntervalloEffimeroDiDefault != (Intervallo{32768, 60999}) {
		t.Errorf("default %+v", IntervalloEffimeroDiDefault)
	}
}

// Prima di ogni avvio il modello si verifica contro il catalogo: assente o diverso → motivo fisso, senza percorsi né
// impronte; buono → nil.
func TestVerificaPrimaDellAvvio(t *testing.T) {
	cartella := cartellaModelli(t)
	c, err := LeggiCon(scrivi(t, ricetta(eseguibile(t, 0o755), cartella)), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	controllo := c.Sidecar[0].PrimaDiAvviare
	ctx := context.Background()
	modello := filepath.Join(cartella, "prova-0.8b.gguf")
	motivo := func(want string) {
		t.Helper()
		err := controllo(ctx)
		var m sidecar.Motivo
		if !errors.As(err, &m) || string(m) != want {
			t.Errorf("controllo: %v; voglio %q", err, want)
		}
	}
	motivo("modello non verificato: non scaricato")
	// La cartella dei modelli si controlla in sola lettura come nella 202 (revisione M2): scrivibile dal gruppo o dagli
	// altri, un collegamento o assente → motivo fisso, mai il percorso.
	if err := os.Chmod(cartella, 0o770); err != nil {
		t.Fatal(err)
	}
	motivo("modello non verificato: cartella dei modelli non sicura")
	if err := os.Chmod(cartella, 0o700); err != nil {
		t.Fatal(err)
	}
	collegata := filepath.Join(t.TempDir(), "modelli")
	if err := os.Symlink(cartella, collegata); err != nil {
		t.Fatal(err)
	}
	cl, err := LeggiCon(scrivi(t, ricetta(eseguibile(t, 0o755), collegata)), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	if err := cl.Sidecar[0].PrimaDiAvviare(ctx); err == nil || err.Error() != "modello non verificato: cartella dei modelli non sicura" {
		t.Errorf("cartella collegamento: %v", err)
	}
	ca, err := LeggiCon(scrivi(t, ricetta(eseguibile(t, 0o755), filepath.Join(t.TempDir(), "manca"))), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	if err := ca.Sidecar[0].PrimaDiAvviare(ctx); err == nil || err.Error() != "modello non verificato: cartella dei modelli assente" {
		t.Errorf("cartella assente: %v", err)
	}
	if err := os.WriteFile(modello, []byte("corto"), 0o600); err != nil {
		t.Fatal(err)
	}
	motivo("modello non verificato: dimensione sbagliata")
	diverso := bytes.ToUpper(datiModello)
	if err := os.WriteFile(modello, diverso, 0o600); err != nil {
		t.Fatal(err)
	}
	motivo("modello non verificato: impronta SHA-256 sbagliata")
	if err := os.WriteFile(modello, datiModello, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := controllo(ctx); err != nil {
		t.Errorf("modello buono: %v", err)
	}
	// Un modello che non si legge: motivo fisso, mai l'errore con il percorso.
	if os.Geteuid() != 0 {
		if err := os.Chmod(modello, 0o000); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(modello, time.Now(), time.Now()); err != nil {
			t.Fatal(err)
		}
		motivo("modello non verificato: file illeggibile")
	}
	finito, annulla := context.WithCancel(ctx)
	annulla()
	if err := os.Chmod(modello, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modello, datiModello, 0o600); err != nil { // file cambiato: si rifà lo SHA-256
		t.Fatal(err)
	}
	if err := controllo(finito); !errors.Is(err, context.Canceled) {
		t.Errorf("contesto finito: %v", err)
	}
}

// registroBuffer è un registro slog in memoria, sicuro con più goroutine.
type registroBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (r *registroBuffer) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.Write(p)
}

func (r *registroBuffer) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.b.String()
}

// Con il modello diverso il figlio non parte mai, si riprova con le attese crescenti e il registro scrive la riga
// fissa senza percorsi, nomi di file né impronte.
func TestModelloNonVerificatoNelRegistro(t *testing.T) {
	cartella := cartellaModelli(t)
	prog := eseguibile(t, 0o755)
	if err := os.WriteFile(filepath.Join(cartella, "prova-0.8b.gguf"), bytes.ToUpper(datiModello), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LeggiCon(scrivi(t, ricetta(prog, cartella)), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	reg := &registroBuffer{}
	s, err := sidecar.Nuovo(c.Sidecar[0], sidecar.Tempi{AttesaMinima: 5 * time.Millisecond, AttesaMassima: 20 * time.Millisecond},
		slog.New(slog.NewTextHandler(reg, nil)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, annulla := context.WithCancel(context.Background())
	fatto := make(chan struct{})
	go func() { defer close(fatto); s.Lavoro(ctx) }()
	fine := time.Now().Add(20 * time.Second)
	for len(s.Stato().Attese) < 3 {
		if time.Now().After(fine) {
			annulla()
			t.Fatalf("nessun nuovo tentativo: %+v", s.Stato())
		}
		time.Sleep(5 * time.Millisecond)
	}
	annulla()
	<-fatto
	if st := s.Stato(); st.Avvii != 0 {
		t.Errorf("il figlio è partito: %+v", st)
	}
	testo := reg.String()
	if !strings.Contains(testo, `motivo="modello non verificato: impronta SHA-256 sbagliata"`) {
		t.Errorf("registro senza la riga fissa:\n%s", testo)
	}
	cat := catalogoProva()
	for _, vietato := range []string{cartella, prog, "prova-0.8b.gguf", cat.Modelli[0].SHA256, cat.Modelli[0].SHA256[:16]} {
		if strings.Contains(testo, vietato) {
			t.Errorf("il registro contiene %q:\n%s", vietato, testo)
		}
	}
}

// I comandi che non avviano i sidecar (i link della console, «gestrip modelli») leggono il file con SoloForma: niente
// controlli contro la macchina (programma, /proc) né contro il catalogo, e nessun sidecar composto (revisione B2).
func TestSoloForma(t *testing.T) {
	testo := "indirizzo_interno = https://negozio.esempio.ts.net\n" +
		"sidecar_estrazione_modello = non-nel-catalogo\nsidecar_estrazione_programma = /non/c/e/llama-server\n" +
		"sidecar_estrazione_porta = 47301\nmodelli_cartella = /srv/modelli\n"
	p := scrivi(t, testo)
	if ind, err := IndirizzoInterno(p); err != nil || ind != "https://negozio.esempio.ts.net" {
		t.Errorf("IndirizzoInterno: %q %v", ind, err)
	}
	if c, err := LeggiCon(p, Regole{SoloForma: true}); err != nil || len(c.Sidecar) != 0 || c.CartellaModelli != "/srv/modelli" ||
		c.ModelloEstrazione != "" {
		t.Errorf("SoloForma: %+v %v", c, err)
	}
	if cartella, err := CartellaModelli(p); err != nil || cartella != "/srv/modelli" {
		t.Errorf("CartellaModelli: %q %v", cartella, err)
	}
	// La forma resta: una riga sbagliata ferma anche qui.
	for _, rotto := range []string{
		testo + "sidecar_estrazione = /opt/x {porta}\n",
		"sidecar_estrazione_modello = x\n",
		"sidecar_estrazione_modello = x\nsidecar_estrazione_programma = relativo\nsidecar_estrazione_porta = 27301\n",
		"sidecar_trascrizione = /opt/x\nsidecar_trascrizione_porta = 27302\n",
	} {
		if _, err := IndirizzoInterno(scrivi(t, rotto)); err == nil || errors.Is(err, ErrNonConfigurato) {
			t.Errorf("%q: %v", rotto, err)
		}
	}
	// Senza la riga, la cartella di default; senza il file, anche.
	if cartella, err := CartellaModelli(scrivi(t, "indirizzo_interno = https://negozio.esempio.ts.net\n")); err != nil ||
		cartella != modelli.CartellaDiDefault {
		t.Errorf("senza riga: %q %v", cartella, err)
	}
	if cartella, err := CartellaModelli(filepath.Join(t.TempDir(), "manca.conf")); err != nil || cartella != modelli.CartellaDiDefault {
		t.Errorf("senza file: %q %v", cartella, err)
	}
}

// Eseguibile vuol dire almeno un bit x, anche solo del gruppo o degli altri (mutazioni della 203: un controllo sul solo
// bit del proprietario sopravviveva). Se l'utente del servizio non può eseguirlo lo dice il supervisore a ogni avvio.
func TestProgrammaEseguibileSoloDaGruppoOAltri(t *testing.T) {
	r := regoleProva()
	for _, perm := range []os.FileMode{0o654, 0o645, 0o610, 0o601} {
		if _, err := LeggiCon(scrivi(t, ricetta(eseguibile(t, perm), "")), r); err != nil {
			t.Errorf("%04o: %v", perm, err)
		}
	}
}
