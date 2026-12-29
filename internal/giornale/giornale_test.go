package giornale

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Voce OPS-22, in parte: niente segno «inventario:» (la voce chiude quando un comando vero, gestrip aggiorna della
// 211, scrive il giornale e prende il lucchetto).

var oraProva = time.Date(2026, 12, 17, 20, 30, 0, 0, time.UTC)

// scriviGrezzo mette nella cartella dati un giornale.json con il contenuto dato, così com'è.
func scriviGrezzo(t *testing.T, dati string, contenuto string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dati, NomeGiornale), []byte(contenuto), 0o600); err != nil {
		t.Fatal(err)
	}
}

// registrazioneJSON è il JSON di una registrazione valida con le modifiche di cambia.
func registrazioneJSON(t *testing.T, cambia func(*Registrazione)) string {
	t.Helper()
	inizio, fine := oraProva, oraProva.Add(10*time.Minute)
	r := Registrazione{Formato: 1, Operazione: "aggiornamento", Da: "1.4.0", A: "1.5.0",
		Passi: []string{"backup", "cambio di versione", "riavvio"}, Iniziata: &inizio, Passo: 3,
		Esito: EsitoRiuscita, Finita: &fine}
	if cambia != nil {
		cambia(&r)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func inCorso(r *Registrazione) { r.Passo, r.Esito, r.Finita = 2, "", nil }

// Ogni stato del giornale, e se ferma: fermano solo interrotta (e in corso), illeggibile e fallita senza ritorno
// pulito. Riuscita e fallita con ritorno pulito non fermano.
func TestLeggiStati(t *testing.T) {
	valido := registrazioneJSON(t, nil)
	casi := []struct {
		nome      string
		contenuto *string // nil: giornale assente
		stato     Stato
		fermo     bool
	}{
		{"assente", nil, Nessuna, false},
		{"riuscita", &valido, Riuscita, false},
		{"fallita con ritorno pulito", ptr(registrazioneJSON(t, func(r *Registrazione) {
			r.Esito, r.Errore = EsitoFallitaConRitorno, "il controllo d'avvio non ha risposto"
		})), FallitaConRitorno, false},
		{"fallita senza ritorno pulito", ptr(registrazioneJSON(t, func(r *Registrazione) {
			r.Esito, r.Errore = EsitoFallitaSenzaRitorno, "ritorno indietro non riuscito"
		})), FallitaSenzaRitorno, true},
		{"interrotta (intenzione senza esito)", ptr(registrazioneJSON(t, inCorso)), Interrotta, true},
		{"interrotta prima del primo passo", ptr(registrazioneJSON(t, func(r *Registrazione) {
			r.Passo, r.Esito, r.Finita = 0, "", nil
		})), Interrotta, true},
		{"risolta a mano", ptr(`{"formato":1,"passo":0,"risolta_a_mano":{"quando":"2026-12-17T21:00:00Z",` +
			`"storico":"giornale-storico-20261217-220000.json","stato_prima":"interrotta"}}`), RisoltaAMano, false},
		{"troncato", ptr(valido[:len(valido)/2]), Illeggibile, true},
		{"vuoto", ptr(""), Illeggibile, true},
		{"JSON non valido", ptr("{formato: 1}"), Illeggibile, true},
		{"dati in coda", ptr(valido + "{}"), Illeggibile, true},
		{"campo sconosciuto", ptr(strings.Replace(valido, `{"formato":1`, `{"formato":1,"forse":true`, 1)), Illeggibile, true},
		{"formato sconosciuto", ptr(strings.Replace(valido, `"formato":1`, `"formato":2`, 1)), Illeggibile, true},
		{"esito sconosciuto", ptr(strings.Replace(valido, `"riuscita"`, `"boh"`, 1)), Illeggibile, true},
		{"passo oltre l'elenco", ptr(registrazioneJSON(t, func(r *Registrazione) { r.Passo = 4 })), Illeggibile, true},
		{"passo negativo", ptr(registrazioneJSON(t, func(r *Registrazione) { r.Passo = -1 })), Illeggibile, true},
		{"senza passi", ptr(registrazioneJSON(t, func(r *Registrazione) { r.Passi, r.Passo = nil, 0 })), Illeggibile, true},
		{"senza operazione", ptr(registrazioneJSON(t, func(r *Registrazione) { r.Operazione = "" })), Illeggibile, true},
		{"esito senza fine", ptr(registrazioneJSON(t, func(r *Registrazione) { r.Finita = nil })), Illeggibile, true},
		{"fine senza esito", ptr(registrazioneJSON(t, func(r *Registrazione) { r.Esito = "" })), Illeggibile, true},
		{"risolta e operazione insieme", ptr(strings.Replace(valido, `{"formato":1`,
			`{"formato":1,"risolta_a_mano":{"quando":"2026-12-17T21:00:00Z","storico":"x","stato_prima":"y"}`, 1)), Illeggibile, true},
		{"null", ptr("null"), Illeggibile, true},
		{"risolta senza data", ptr(`{"formato":1,"passo":0,"risolta_a_mano":{` +
			`"storico":"giornale-storico-20261217-220000.json","stato_prima":"interrotta"}}`), Illeggibile, true},
		{"risolta con data zero", ptr(`{"formato":1,"passo":0,"risolta_a_mano":{"quando":"0001-01-01T00:00:00Z",` +
			`"storico":"giornale-storico-20261217-220000.json","stato_prima":"interrotta"}}`), Illeggibile, true},
		{"risolta senza storico", ptr(`{"formato":1,"passo":0,"risolta_a_mano":{"quando":"2026-12-17T21:00:00Z",` +
			`"stato_prima":"interrotta"}}`), Illeggibile, true},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dati := t.TempDir()
			if c.contenuto != nil {
				scriviGrezzo(t, dati, *c.contenuto)
			}
			l := Leggi(dati)
			if l.Stato != c.stato {
				t.Fatalf("stato %v (%s), atteso %v", l.Stato, l.Problema, c.stato)
			}
			if l.Stato.Fermo() != c.fermo {
				t.Errorf("Fermo() = %v, atteso %v", l.Stato.Fermo(), c.fermo)
			}
			if c.stato == Illeggibile && l.Problema == "" {
				t.Error("illeggibile senza dire perché")
			}
			if c.stato == Nessuna && l.Reg != nil {
				t.Error("nessuna operazione con una registrazione")
			}
			if l.Percorso != filepath.Join(dati, NomeGiornale) {
				t.Errorf("percorso %q", l.Percorso)
			}
		})
	}
}

func ptr(s string) *string { return &s }

// Fermo vale solo per in corso, interrotta, fallita senza ritorno pulito e illeggibile; anche lo zero (uno stato
// mai assegnato) ferma, e ogni stato ha un nome.
func TestFermoSoloNeiCasiGravi(t *testing.T) {
	fermi := map[Stato]bool{InCorso: true, Interrotta: true, FallitaSenzaRitorno: true, Illeggibile: true}
	for s := Nessuna; s <= Illeggibile; s++ {
		if s.Fermo() != fermi[s] {
			t.Errorf("%v: Fermo() = %v", s, s.Fermo())
		}
		if s.String() == "" || strings.HasPrefix(s.String(), "Stato(") {
			t.Errorf("stato %d senza nome", int(s))
		}
	}
	if !Stato(0).Fermo() || !Stato(99).Fermo() {
		t.Error("uno stato sconosciuto deve fermare")
	}
}

// Un giornale che è un collegamento o una cartella non si segue e non si usa: illeggibile.
func TestGiornaleNonFileNormale(t *testing.T) {
	dati := t.TempDir()
	vero := filepath.Join(t.TempDir(), "altrove.json")
	if err := os.WriteFile(vero, []byte(registrazioneJSON(t, nil)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(vero, filepath.Join(dati, NomeGiornale)); err != nil {
		t.Fatal(err)
	}
	if l := Leggi(dati); l.Stato != Illeggibile {
		t.Errorf("collegamento: %v", l.Stato)
	}
	dati2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(dati2, NomeGiornale), 0o700); err != nil {
		t.Fatal(err)
	}
	if l := Leggi(dati2); l.Stato != Illeggibile {
		t.Errorf("cartella: %v", l.Stato)
	}
}

// Il ciclo intero: lucchetto, intenzione, passi, esito; mentre l'operazione lavora (lucchetto preso) chi legge
// vede «in corso», non «interrotta». Ogni scrittura lascia solo giornale.json (nessun temporaneo).
func TestCicloCompleto(t *testing.T) {
	dati := t.TempDir()
	orologio := clock.NuovoFinto(oraProva)
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	op, err := Inizia(l, orologio, "aggiornamento", "1.4.0", "1.5.0", []string{"backup", "cambio", "riavvio"})
	if err != nil {
		t.Fatal(err)
	}
	let := Leggi(dati)
	if let.Stato != InCorso || let.Reg == nil || let.Reg.Passo != 0 || let.Reg.Da != "1.4.0" || let.Reg.A != "1.5.0" {
		t.Fatalf("dopo Inizia: %+v", let)
	}
	for n := 1; n <= 3; n++ {
		if err := op.Passo(n); err != nil {
			t.Fatal(err)
		}
		if let := Leggi(dati); let.Reg == nil || let.Reg.Passo != n {
			t.Fatalf("dopo il passo %d: %+v", n, let)
		}
	}
	orologio.Sposta(5 * time.Minute)
	if err := op.Fine(EsitoRiuscita, ""); err != nil {
		t.Fatal(err)
	}
	let = Leggi(dati)
	if let.Stato != Riuscita || let.Reg.Finita == nil || !let.Reg.Finita.Equal(oraProva.Add(5*time.Minute)) ||
		!let.Reg.Iniziata.Equal(oraProva) {
		t.Fatalf("dopo Fine: %+v", let)
	}
	if err := op.Passo(3); err == nil {
		t.Error("un passo dopo la fine è stato accettato")
	}
	if err := op.Fine(EsitoRiuscita, ""); err == nil {
		t.Error("una seconda fine è stata accettata")
	}
	voci, _ := os.ReadDir(dati)
	for _, v := range voci {
		if v.Name() != NomeGiornale && v.Name() != NomeLucchetto {
			t.Errorf("file in più nella cartella dei dati: %s", v.Name())
		}
	}
	fi, err := os.Stat(filepath.Join(dati, NomeGiornale))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("permessi del giornale: %v %v", fi, err)
	}
	// Un'operazione nuova dopo una riuscita parte e riscrive il giornale.
	op2, err := Inizia(l, orologio, "aggiornamento", "1.5.0", "1.6.0", []string{"uno"})
	if err != nil {
		t.Fatal(err)
	}
	if err := op2.Fine(EsitoFallitaConRitorno, "non risponde"); err != nil {
		t.Fatal(err)
	}
	if let := Leggi(dati); let.Stato != FallitaConRitorno || let.Reg.Errore != "non risponde" || let.Reg.Passo != 0 {
		t.Errorf("fallita con ritorno: %+v", let)
	}
}

// Le regole dell'API: lucchetto preso, operazione e passi non vuoti, passi in avanti dentro l'elenco, esiti noti.
func TestRegoleDellOperazione(t *testing.T) {
	dati := t.TempDir()
	orologio := clock.NuovoFinto(oraProva)
	if _, err := Inizia(nil, orologio, "aggiornamento", "1", "2", []string{"a"}); err == nil {
		t.Error("Inizia senza lucchetto")
	}
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		op    string
		passi []string
	}{{"", []string{"a"}}, {"aggiornamento", nil}, {"aggiornamento", []string{"a", " "}}} {
		if _, err := Inizia(l, orologio, c.op, "1", "2", c.passi); err == nil {
			t.Errorf("Inizia con %q %q accettato", c.op, c.passi)
		}
	}
	if _, err := os.Lstat(filepath.Join(dati, NomeGiornale)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("un Inizia rifiutato ha scritto il giornale")
	}
	op, err := Inizia(l, orologio, "aggiornamento", "1", "2", []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{0, 3, -1} {
		if err := op.Passo(n); err == nil {
			t.Errorf("passo %d accettato", n)
		}
	}
	if err := op.Passo(2); err != nil {
		t.Fatal(err)
	}
	if err := op.Passo(1); err == nil {
		t.Error("passo all'indietro accettato")
	}
	if err := op.Fine("boh", ""); err == nil {
		t.Error("esito sconosciuto accettato")
	}
	if err := l.Rilascia(); err != nil {
		t.Fatal(err)
	}
	if err := op.Passo(2); err == nil {
		t.Error("passo con il lucchetto rilasciato")
	}
	if err := l.Rilascia(); err != nil {
		t.Error("seconda Rilascia:", err)
	}
	if let := Leggi(dati); let.Stato != Interrotta || let.Reg.Passo != 2 {
		t.Errorf("rilasciato senza esito: %+v", let)
	}
}

// Con un giornale che ferma, Inizia rifiuta con ErrFermo e non tocca il file.
func TestIniziaRifiutaSeFermo(t *testing.T) {
	for _, contenuto := range []string{registrazioneJSON(t, inCorso), "{rotto", registrazioneJSON(t, func(r *Registrazione) {
		r.Esito = EsitoFallitaSenzaRitorno
	})} {
		dati := t.TempDir()
		scriviGrezzo(t, dati, contenuto)
		l, err := Prendi(dati)
		if err != nil {
			t.Fatal(err)
		}
		_, err = Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", []string{"a"})
		var ef *ErrFermo
		if !errors.As(err, &ef) || !ef.Lettura.Stato.Fermo() {
			t.Errorf("Inizia su un giornale fermo: %v", err)
		}
		if b, _ := os.ReadFile(filepath.Join(dati, NomeGiornale)); string(b) != contenuto {
			t.Error("Inizia rifiutato ha cambiato il giornale")
		}
		_ = l.Rilascia()
	}
}

// Il lucchetto: un secondo Prendi, anche nello stesso processo, esce subito con ErrOccupato; dopo Rilascia si
// riprende.
func TestLucchettoStessoProcesso(t *testing.T) {
	dati := t.TempDir()
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	inizio := time.Now()
	if _, err := Prendi(dati); !errors.Is(err, ErrOccupato) {
		t.Errorf("secondo Prendi: %v", err)
	}
	if time.Since(inizio) > time.Second {
		t.Error("il secondo Prendi ha aspettato")
	}
	if err := l.Rilascia(); err != nil {
		t.Fatal(err)
	}
	l2, err := Prendi(dati)
	if err != nil {
		t.Fatal("dopo Rilascia:", err)
	}
	_ = l2.Rilascia()
	if fi, err := os.Lstat(filepath.Join(dati, NomeLucchetto)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("file del lucchetto: %v %v", fi, err)
	}
}

// Leggere non crea niente: né il giornale né il file del lucchetto (giornale assente = nessun file nuovo).
func TestLeggiNonCreaNiente(t *testing.T) {
	dati := t.TempDir()
	scriviGrezzo(t, dati, registrazioneJSON(t, inCorso))
	_ = Leggi(dati)
	vuota := t.TempDir()
	_ = Leggi(vuota)
	if _, err := os.Lstat(filepath.Join(dati, NomeLucchetto)); !errors.Is(err, os.ErrNotExist) {
		t.Error("Leggi ha creato il file del lucchetto")
	}
	if voci, _ := os.ReadDir(vuota); len(voci) != 0 {
		t.Errorf("Leggi su una cartella vuota ha creato %v", voci)
	}
	if l := Leggi(filepath.Join(vuota, "non-esiste")); l.Stato != Nessuna {
		t.Errorf("cartella dei dati assente: %v", l.Stato)
	}
}

// Blackout prima della rinomina: resta un temporaneo accanto al giornale. Il giornale valido resta il vecchio; il
// temporaneo si segnala (Temporanei) e non si usa mai, nemmeno se il giornale manca.
func TestTemporaneoRimasto(t *testing.T) {
	dati := t.TempDir()
	scriviGrezzo(t, dati, registrazioneJSON(t, nil))
	tmp := ".giornale-123456.tmp"
	if err := os.WriteFile(filepath.Join(dati, tmp), []byte(registrazioneJSON(t, inCorso)), 0o600); err != nil {
		t.Fatal(err)
	}
	let := Leggi(dati)
	if let.Stato != Riuscita || len(let.Temporanei) != 1 || let.Temporanei[0] != tmp {
		t.Errorf("con il temporaneo: %+v", let)
	}
	// Temporaneo troncato e nessun giornale: nessuna operazione (l'intenzione non è mai stata scritta).
	dati2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dati2, tmp), []byte(`{"formato":1,"oper`), 0o600); err != nil {
		t.Fatal(err)
	}
	if let := Leggi(dati2); let.Stato != Nessuna || len(let.Temporanei) != 1 {
		t.Errorf("solo il temporaneo: %+v", let)
	}
	if _, err := os.Stat(filepath.Join(dati2, tmp)); err != nil {
		t.Error("Leggi ha tolto il temporaneo")
	}
}

// Rinomina mancata (errore della rinomina, come un blackout fra fsync e rename): il passo dà errore, il giornale
// resta quello di prima (passo 1) e il temporaneo si toglie; senza lucchetto si legge «interrotta» al passo 1.
func TestRinominaMancata(t *testing.T) {
	dati := t.TempDir()
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	if err := op.Passo(1); err != nil {
		t.Fatal(err)
	}
	prima, _ := os.ReadFile(filepath.Join(dati, NomeGiornale))
	ripristina := sostituisci(t, &rinomina, func(string, string) error { return syscall.EIO })
	err = op.Passo(2)
	ripristina()
	if err == nil {
		t.Fatal("passo con la rinomina mancata senza errore")
	}
	dopo, _ := os.ReadFile(filepath.Join(dati, NomeGiornale))
	if !bytes.Equal(prima, dopo) {
		t.Error("il giornale è cambiato senza rinomina")
	}
	_ = l.Rilascia()
	let := Leggi(dati)
	if let.Stato != Interrotta || let.Reg.Passo != 1 || len(let.Temporanei) != 0 {
		t.Errorf("dopo la rinomina mancata: %+v", let)
	}
}

// Disco pieno (ENOSPC simulato sulla scrittura del temporaneo: un tmpfs pieno vero vorrebbe root): Fine dà errore,
// il giornale resta senza esito e quindi, a lucchetto libero, «interrotta», che ferma.
func TestDiscoPieno(t *testing.T) {
	dati := t.TempDir()
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", []string{"a"})
	if err != nil {
		t.Fatal(err)
	}
	if err := op.Passo(1); err != nil {
		t.Fatal(err)
	}
	ripristina := sostituisci(t, &scriviDati, func(*os.File, []byte) error { return syscall.ENOSPC })
	err = op.Fine(EsitoRiuscita, "")
	ripristina()
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("Fine con il disco pieno: %v", err)
	}
	_ = l.Rilascia()
	let := Leggi(dati)
	if let.Stato != Interrotta || !let.Stato.Fermo() || len(let.Temporanei) != 0 {
		t.Errorf("dopo il disco pieno: %+v", let)
	}
	// Disco pieno già all'intenzione: Inizia dà errore e il giornale non c'è (l'operazione non deve partire).
	dati2 := t.TempDir()
	l2, err := Prendi(dati2)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l2.Rilascia() }()
	ripristina = sostituisci(t, &scriviDati, func(*os.File, []byte) error { return syscall.ENOSPC })
	_, err = Inizia(l2, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", []string{"a"})
	ripristina()
	if !errors.Is(err, syscall.ENOSPC) {
		t.Errorf("Inizia con il disco pieno: %v", err)
	}
	if let := Leggi(dati2); let.Stato != Nessuna || len(let.Temporanei) != 0 {
		t.Errorf("dopo Inizia sul disco pieno: %+v", let)
	}
}

// Risolvi: solo con un giornale che ferma; il giornale vecchio resta identico byte per byte nello storico (nome con
// la data, mai sovrascritto), il corrente dice «risolta a mano» con data, nota e stato di prima, e non ferma più.
func TestRisolvi(t *testing.T) {
	dati := t.TempDir()
	vecchio := registrazioneJSON(t, inCorso)
	scriviGrezzo(t, dati, vecchio)
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	orologio := clock.NuovoFinto(oraProva.Add(time.Hour))
	// Uno storico con lo stesso nome c'è già: non si tocca, il nuovo prende un altro nome.
	occupato := "giornale-storico-20261217-223000.json"
	if err := os.WriteFile(filepath.Join(dati, occupato), []byte("già qui"), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := Risolvi(l, orologio, "rimesso a posto a mano da chi ti aiuta con GestRip")
	if err != nil {
		t.Fatal(err)
	}
	if r.Storico == occupato || !strings.HasPrefix(r.Storico, "giornale-storico-20261217-223000") ||
		r.Nota != "rimesso a posto a mano da chi ti aiuta con GestRip" || !r.Quando.Equal(oraProva.Add(time.Hour)) || r.StatoPrima == "" {
		t.Errorf("risoluzione: %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(dati, occupato)); string(b) != "già qui" {
		t.Error("uno storico esistente è stato sovrascritto")
	}
	if b, _ := os.ReadFile(filepath.Join(dati, r.Storico)); string(b) != vecchio {
		t.Error("lo storico non è il giornale di prima byte per byte")
	}
	let := Leggi(dati)
	if let.Stato != RisoltaAMano || let.Stato.Fermo() || let.Reg.Risolta == nil || let.Reg.Risolta.Storico != r.Storico {
		t.Errorf("dopo Risolvi: %+v", let)
	}
	// Niente più da risolvere: rifiuta e non cambia niente.
	prima, _ := os.ReadFile(filepath.Join(dati, NomeGiornale))
	if _, err := Risolvi(l, orologio, ""); !errors.Is(err, ErrNienteDaRisolvere) {
		t.Errorf("seconda Risolvi: %v", err)
	}
	if dopo, _ := os.ReadFile(filepath.Join(dati, NomeGiornale)); !bytes.Equal(prima, dopo) {
		t.Error("una Risolvi rifiutata ha cambiato il giornale")
	}
}

// Risolvi su un giornale rovinato lo conserva così com'è; su riuscita, fallita con ritorno pulito o assente non c'è
// niente da risolvere; senza lucchetto non si fa.
func TestRisolviCasi(t *testing.T) {
	dati := t.TempDir()
	scriviGrezzo(t, dati, "{\"formato\":1,\"opera")
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Risolvi(l, clock.NuovoFinto(oraProva), "")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dati, r.Storico)); string(b) != "{\"formato\":1,\"opera" {
		t.Error("storico del giornale rovinato non identico")
	}
	if r.StatoPrima != Illeggibile.String() {
		t.Errorf("stato di prima %q", r.StatoPrima)
	}
	_ = l.Rilascia()
	if _, err := Risolvi(l, clock.NuovoFinto(oraProva), ""); err == nil {
		t.Error("Risolvi con il lucchetto rilasciato")
	}
	for _, contenuto := range []*string{nil, ptr(registrazioneJSON(t, nil)), ptr(registrazioneJSON(t, func(r *Registrazione) {
		r.Esito = EsitoFallitaConRitorno
	}))} {
		d := t.TempDir()
		if contenuto != nil {
			scriviGrezzo(t, d, *contenuto)
		}
		l, err := Prendi(d)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Risolvi(l, clock.NuovoFinto(oraProva), ""); !errors.Is(err, ErrNienteDaRisolvere) {
			t.Errorf("Risolvi senza niente da risolvere: %v", err)
		}
		_ = l.Rilascia()
		voci, _ := os.ReadDir(d)
		for _, v := range voci {
			if strings.HasPrefix(v.Name(), "giornale-storico-") {
				t.Error("storico creato senza niente da risolvere")
			}
		}
	}
}

// sostituisci mette v al posto della variabile dei test *p e la rimette com'era con la funzione data o, comunque,
// alla fine del test (t.Cleanup), anche se il test cade prima.
func sostituisci[T any](t *testing.T, p *T, v T) func() {
	t.Helper()
	vero := *p
	*p = v
	ripristina := func() { *p = vero }
	t.Cleanup(ripristina)
	return ripristina
}

// storici dà i nomi degli storici nella cartella, in ordine.
func storici(t *testing.T, dati string) []string {
	t.Helper()
	voci, err := os.ReadDir(dati)
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for _, v := range voci {
		if strings.HasPrefix(v.Name(), "giornale-storico-") {
			nomi = append(nomi, v.Name())
		}
	}
	return nomi
}

// Inizia archivia sempre il giornale chiuso (riuscita, fallita con ritorno pulito, risolta a mano) nello storico,
// byte per byte, prima di sostituirlo; due archiviazioni nello stesso secondo danno il nome con «-2». Senza giornale
// non archivia niente.
func TestIniziaArchiviaIlGiornaleChiuso(t *testing.T) {
	risolta := `{"formato":1,"passo":0,"risolta_a_mano":{"quando":"2026-12-17T21:00:00Z","storico":"x.json","stato_prima":"interrotta"}}`
	for _, contenuto := range []string{registrazioneJSON(t, nil), registrazioneJSON(t, func(r *Registrazione) {
		r.Esito = EsitoFallitaConRitorno
	}), risolta} {
		dati := t.TempDir()
		scriviGrezzo(t, dati, contenuto)
		l, err := Prendi(dati)
		if err != nil {
			t.Fatal(err)
		}
		orologio := clock.NuovoFinto(oraProva)
		op, err := Inizia(l, orologio, "aggiornamento", "1", "2", []string{"a"})
		if err != nil {
			t.Fatal(err)
		}
		s := storici(t, dati)
		if len(s) != 1 || s[0] != "giornale-storico-20261217-213000.json" {
			t.Fatalf("storici dopo Inizia: %v", s)
		}
		if b, _ := os.ReadFile(filepath.Join(dati, s[0])); string(b) != contenuto {
			t.Error("lo storico non è il giornale di prima byte per byte")
		}
		if err := op.Fine(EsitoRiuscita, ""); err != nil {
			t.Fatal(err)
		}
		chiuso, _ := os.ReadFile(filepath.Join(dati, NomeGiornale))
		if _, err := Inizia(l, orologio, "aggiornamento", "2", "3", []string{"a"}); err != nil {
			t.Fatal(err)
		}
		s = storici(t, dati)
		if len(s) != 2 || !slices.Contains(s, "giornale-storico-20261217-213000-2.json") {
			t.Fatalf("seconda archiviazione nello stesso secondo: %v", s)
		}
		if b, _ := os.ReadFile(filepath.Join(dati, "giornale-storico-20261217-213000-2.json")); !bytes.Equal(b, chiuso) {
			t.Error("il secondo storico non è il giornale chiuso di prima")
		}
		if b, _ := os.ReadFile(filepath.Join(dati, "giornale-storico-20261217-213000.json")); string(b) != contenuto {
			t.Error("il primo storico è cambiato")
		}
		_ = l.Rilascia()
	}
	dati := t.TempDir()
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	if _, err := Inizia(l, clock.NuovoFinto(oraProva), "aggiornamento", "1", "2", []string{"a"}); err != nil {
		t.Fatal(err)
	}
	if s := storici(t, dati); len(s) != 0 {
		t.Errorf("storico senza giornale di prima: %v", s)
	}
}

// Risolvi con lo storico fatto e la scrittura dopo fallita: resta uno storico in più, il giornale resta fermo e
// l'errore lo dice; una seconda Risolvi funziona e fa un altro storico.
func TestRisolviScritturaFallita(t *testing.T) {
	dati := t.TempDir()
	vecchio := registrazioneJSON(t, inCorso)
	scriviGrezzo(t, dati, vecchio)
	l, err := Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	orologio := clock.NuovoFinto(oraProva)
	ripristina := sostituisci(t, &rinomina, func(string, string) error { return syscall.EIO })
	_, err = Risolvi(l, orologio, "")
	ripristina()
	if err == nil || !strings.Contains(err.Error(), "giornale-storico-20261217-213000.json") ||
		!strings.Contains(err.Error(), "ancora") {
		t.Fatalf("Risolvi con la scrittura fallita: %v", err)
	}
	if let := leggi(dati, false); let.Stato != Interrotta { // il lucchetto lo teniamo noi: senza sonda
		t.Errorf("dopo la scrittura fallita: %v", let.Stato)
	}
	r, err := Risolvi(l, orologio, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Storico != "giornale-storico-20261217-213000-2.json" {
		t.Errorf("secondo storico %q", r.Storico)
	}
	for _, n := range storici(t, dati) {
		if b, _ := os.ReadFile(filepath.Join(dati, n)); string(b) != vecchio {
			t.Errorf("%s non è il giornale di prima", n)
		}
	}
	if let := Leggi(dati); let.Stato != RisoltaAMano {
		t.Errorf("dopo la seconda Risolvi: %v", let.Stato)
	}
}

// Con giornale.json che non è un file normale (una cartella, un collegamento) Risolvi non fa niente e dice al
// tecnico di spostarlo a mano.
func TestRisolviNonFileNormale(t *testing.T) {
	casi := []struct {
		nome     string
		prepara  func(t *testing.T, p string)
		esatto   string // "" per la cartella: si controllano i pezzi
		contiene []string
		vietati  []string
	}{
		{nome: "cartella", prepara: func(t *testing.T, p string) {
			if err := os.Mkdir(p, 0o700); err != nil {
				t.Fatal(err)
			}
		}, contiene: []string{"è una cartella", "Spostalo a mano"}},
		{nome: "collegamento", prepara: func(t *testing.T, p string) {
			if err := os.Symlink("/dev/null", p); err != nil {
				t.Fatal(err)
			}
		}, esatto: `giornale.json è un collegamento (punta a "/dev/null"): non lo tocco. Guarda prima cosa contiene e dove punta; ` +
			`se non sai cosa sia, non spostarlo e chiama chi ti aiuta con GestRip.`},
		{nome: "collegamento con caratteri bidi", prepara: func(t *testing.T, p string) {
			if err := os.Symlink("/tmp/a\u202eb\nc", p); err != nil {
				t.Fatal(err)
			}
		}, contiene: []string{`punta a "/tmp/a\u202eb\nc"`, "non spostarlo e chiama chi ti aiuta con GestRip"},
			vietati: []string{"\u202e", "\n", "Spostalo", "riparte"}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dati := t.TempDir()
			c.prepara(t, filepath.Join(dati, NomeGiornale))
			l, err := Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Risolvi(l, clock.NuovoFinto(oraProva), "")
			_ = l.Rilascia()
			if !errors.Is(err, ErrNonFileNormale) {
				t.Fatalf("Risolvi su un giornale non normale: %v", err)
			}
			if c.esatto != "" && err.Error() != c.esatto {
				t.Errorf("messaggio:\n%s\natteso:\n%s", err, c.esatto)
			}
			for _, x := range c.contiene {
				if !strings.Contains(err.Error(), x) {
					t.Errorf("manca %q in %q", x, err)
				}
			}
			for _, x := range c.vietati {
				if strings.Contains(err.Error(), x) {
					t.Errorf("c'è %q in %q", x, err)
				}
			}
			if s := storici(t, dati); len(s) != 0 {
				t.Errorf("storico creato: %v", s)
			}
		})
	}
}

// Un giornale che non si può leggere per i permessi è illeggibile (ferma).
func TestGiornaleSenzaPermessi(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi 0000 non impediscono la lettura")
	}
	dati := t.TempDir()
	scriviGrezzo(t, dati, registrazioneJSON(t, nil))
	if err := os.Chmod(filepath.Join(dati, NomeGiornale), 0); err != nil {
		t.Fatal(err)
	}
	let := Leggi(dati)
	if let.Stato != Illeggibile || !let.Stato.Fermo() || !strings.Contains(let.Problema, "permission denied") {
		t.Errorf("giornale 0000: %+v", let)
	}
}
