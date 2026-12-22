package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Gli stati del capitolo 15 sul Go dei backup (slice 218b): una prenotazione valida dell'aggiornamento (che gestrip notte
// farà decadere), il giornale risolto a mano con l'aggiornamento interrotto nello storico e lo stato dell'aiutante con il
// ritorno automatico. Tutto con le date fisse delle figure.
func TestSeminaAggiornamentiGoBackup(t *testing.T) {
	dati, stato := t.TempDir(), t.TempDir()
	if err := seminaAggiornamentiGoBackup(dati, stato); err != nil {
		t.Fatal(err)
	}
	p, presente, err := prenotazione.Leggi(prenotazione.Percorso(dati))
	if err != nil || !presente {
		t.Fatalf("prenotazione %v %v", presente, err)
	}
	if p.Operazione != prenotazione.OperazioneAggiorna || p.Versione != versionePrenotataManuale || !p.Attiva() ||
		!p.Quando.Equal(prenotazioneManuale) || p.UltimoTentativo != nil {
		t.Errorf("prenotazione %+v", p)
	}
	let := giornale.Leggi(dati)
	if let.Stato != giornale.RisoltaAMano || let.Reg == nil || let.Reg.Risolta == nil ||
		!let.Reg.Risolta.Quando.Equal(risoluzioneManuale) || let.Reg.Risolta.Nota != notaRisoluzioneManuale {
		t.Fatalf("giornale %+v %+v", let.Stato, let.Reg)
	}
	prima, err := giornale.LeggiStorico(dati, let.Reg.Risolta.Storico)
	if err != nil {
		t.Fatal(err)
	}
	if prima.Operazione != "aggiornamento" || prima.Da != versioneDiPrimaManuale || prima.A != versioneNuovaManuale ||
		prima.Id != idAggiornamentoManuale || prima.Passo != 2 || prima.Esito != "" || prima.Iniziata == nil ||
		!prima.Iniziata.Equal(inizioAggiornamentoManuale) {
		t.Errorf("giornale di prima %+v", prima)
	}
	if let.Reg.Risolta.StatoPrima != giornale.Interrotta.String() {
		t.Errorf("stato di prima %q", let.Reg.Risolta.StatoPrima)
	}
	s, presente, err := aggiorna.LeggiStato(filepath.Join(stato, filepath.Base(scambio.FileStato)))
	if err != nil || !presente {
		t.Fatalf("stato dell'aiutante %v %v", presente, err)
	}
	u := s.UltimoScambio
	if u.Esito != aggiorna.EsitoRitornato || u.Id != idAggiornamentoManuale || u.Da != versioneDiPrimaManuale ||
		u.A != versioneNuovaManuale || !u.Quando.Equal(ritornoAggiornamentoManuale) || u.Riferimento != "" ||
		s.Massimo != versioneNuovaManuale || u.Messaggio != messaggioRitornoManuale {
		t.Errorf("stato dell'aiutante %+v", s)
	}
	// Le date delle figure: la prenotazione e la risoluzione il giorno fisso, l'aggiornamento la sera prima.
	for _, x := range []struct {
		t      time.Time
		atteso string
	}{{prenotazioneManuale, "15/03/2026 18:20"}, {risoluzioneManuale, "15/03/2026 09:10"},
		{inizioAggiornamentoManuale, "14/03/2026 23:00"}, {ritornoAggiornamentoManuale, "14/03/2026 23:06"}} {
		if g := x.t.Format("02/01/2006 15:04"); g != x.atteso {
			t.Errorf("data %s, attesa %s", g, x.atteso)
		}
	}
}

// Con la cartella dei download nella copia dei dati gestrip notte non farebbe decadere la prenotazione con il motivo della
// figura: la preparazione si ferma senza scrivere niente.
func TestSeminaAggiornamentiGoBackupConDownload(t *testing.T) {
	dati, stato := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(dati, cartellaDownloadAggiornamenti), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := seminaAggiornamentiGoBackup(dati, stato); err == nil || !strings.Contains(err.Error(), "download") {
		t.Fatalf("errore %v", err)
	}
	if _, presente, _ := prenotazione.Leggi(prenotazione.Percorso(dati)); presente {
		t.Error("prenotazione scritta lo stesso")
	}
}

// prenotazioneDecaduta vuole la prenotazione che gestrip notte ha fatto decadere.
func TestPrenotazioneDecaduta(t *testing.T) {
	dati := t.TempDir()
	if err := prenotazioneDecaduta(dati); err == nil {
		t.Error("senza prenotazione accettata")
	}
	if err := seminaAggiornamentiGoBackup(dati, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := prenotazioneDecaduta(dati); err == nil || !strings.Contains(err.Error(), "decadut") {
		t.Errorf("prenotazione valida accettata: %v", err)
	}
	faiDecadereCon(t, dati, "il pacchetto della versione 1.4.1 scaricato adesso è diverso da quello prenotato")
	if err := prenotazioneDecaduta(dati); err == nil || !strings.Contains(err.Error(), "altro motivo") {
		t.Errorf("decaduta per un altro motivo accettata: %v", err)
	}
	faiDecadere(t, dati)
	if err := prenotazioneDecaduta(dati); err != nil {
		t.Error(err)
	}
}

// faiDecadere fa quello che fa gestrip notte senza la cartella dei download: la prenotazione resta, decaduta.
func faiDecadere(t *testing.T, dati string) {
	t.Helper()
	faiDecadereCon(t, dati, motivoDecadutaManuale+": il pacchetto della versione "+versionePrenotataManuale+
		" non c'è più (installato, ritirato o tolto)")
}

// faiDecadereCon fa decadere la prenotazione con il motivo dato (la riscrive anche se è già decaduta).
func faiDecadereCon(t *testing.T, dati, motivo string) {
	t.Helper()
	file := prenotazione.Percorso(dati)
	p, _, err := prenotazione.Leggi(file)
	if err != nil {
		t.Fatal(err)
	}
	p.Decaduta = &prenotazione.Tentativo{Quando: time.Now(), Motivo: motivo}
	if err := prenotazione.Scrivi(file, p); err != nil {
		t.Fatal(err)
	}
}

// gestrip notte gira senza rete sui dati del Go dei backup, montati dove li cerca (percorsi fissi), come utente 1000.
func TestComandoNotteManuale(t *testing.T) {
	t.Setenv("GESTRIP_BANCO_RUN", t.TempDir())
	n, _ := nomiPer("t9")
	dati := filepath.Join(n.dir, cartellaGoBackup)
	c := comandoNotteManuale(n, "/g/gestrip", dati)
	s := strings.Join(c, " ")
	for _, x := range []string{"run --rm --name grgo-t9-notteman", "--network none", "--user 1000:1000", "--cap-drop ALL",
		"--security-opt no-new-privileges:true", "--tmpfs /tmp:", "--log-opt max-size=", "--read-only", "src=/g/gestrip,dst=/gestrip,readonly", "src=" + dati + ",dst=" + scambio.CartellaDati + " ",
		immagineBase + " /gestrip notte"} {
		if !strings.Contains(s, x) {
			t.Errorf("gestrip notte senza %q: %s", x, s)
		}
	}
	if !strings.HasSuffix(s, " /gestrip notte") || pubblicaPorte(c) {
		t.Errorf("gestrip notte: %s", s)
	}
	if !slices.Contains(suffissiContainer(), "-"+passoNotteManuale) {
		t.Error("giu non toglie il passo di gestrip notte")
	}
}

// Il passo di gestrip notte: esce con 1 quando fa decadere la prenotazione (rifiuto atteso), e la preparazione controlla
// il file; se la prenotazione non è decaduta, si ferma.
func TestNotteGoBackup(t *testing.T) {
	t.Setenv("GESTRIP_BANCO_RUN", t.TempDir())
	n, _ := nomiPer("t9")
	dati := filepath.Join(n.dir, cartellaGoBackup)
	if err := os.MkdirAll(dati, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := seminaAggiornamentiGoBackup(dati, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	fa := dockerFa
	t.Cleanup(func() { dockerFa = fa })
	dockerFa = func(...string) error { return errors.New("exit status 1") }
	if err := notteGoBackup(n, "/g/gestrip", dati); err == nil || !strings.Contains(err.Error(), "gestrip notte") {
		t.Errorf("prenotazione non decaduta accettata: %v", err)
	}
	// Decaduta per un altro motivo: gestrip notte ha preso un'altra strada.
	dockerFa = func(...string) error {
		faiDecadereCon(t, dati, "il pacchetto della versione 1.4.1 nella cartella dei download non si legge più")
		return errors.New("exit status 1")
	}
	if err := notteGoBackup(n, "/g/gestrip", dati); err == nil || !strings.Contains(err.Error(), "altro motivo") {
		t.Errorf("altro motivo accettato: %v", err)
	}
	// Decaduta con il motivo giusto ma uscita 0: non è quello che fa gestrip notte.
	dockerFa = func(...string) error { faiDecadere(t, dati); return nil }
	if err := notteGoBackup(n, "/g/gestrip", dati); err == nil || !strings.Contains(err.Error(), "uscito con 0") {
		t.Errorf("uscita 0 accettata: %v", err)
	}
	dockerFa = func(...string) error { faiDecadere(t, dati); return errors.New("exit status 1") }
	if err := notteGoBackup(n, "/g/gestrip", dati); err != nil {
		t.Error(err)
	}
}
