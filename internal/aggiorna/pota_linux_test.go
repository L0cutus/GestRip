package aggiorna

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// versioniIn sono i nomi in releases, in ordine.
func versioniIn(t *testing.T, radice string) []string {
	t.Helper()
	voci, err := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for _, v := range voci {
		nomi = append(nomi, v.Name())
	}
	slices.Sort(nomi)
	return nomi
}

// statoCon scrive uno stato con l'ultimo scambio da → a ed esito dati.
func statoCon(t *testing.T, esito, da, a string) string {
	t.Helper()
	f := filepath.Join(t.TempDir(), "stato.json")
	if err := RegistraScambio(f, Scambio{Esito: esito, Id: "0123456789abcdef0123456789abcdef", Da: da, A: a,
		Quando: time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC), Messaggio: "prova"}); err != nil {
		t.Fatal(err)
	}
	return f
}

// Slice 216a (D-226): si tengono la corrente, il Da dell'ultimo scambio e le più recenti, fino a 3 in tutto; le altre
// più vecchie della corrente si tolgono, una alla volta.
func TestPotaVersioniTieneTre(t *testing.T) {
	r := conVersioni(t, "1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0")
	if err := Scambia(r, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	tolte, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.3.0", "1.4.0"))
	if err != nil {
		t.Fatal(err)
	}
	if got := versioniIn(t, r); !slices.Equal(got, []string{"1.2.0", "1.3.0", "1.4.0"}) {
		t.Fatalf("restano %v", got)
	}
	if !slices.Equal(tolte, []string{"1.1.0", "1.0.0"}) {
		t.Fatalf("tolte %v", tolte)
	}
	// Un secondo giro non toglie niente.
	if tolte, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.3.0", "1.4.0")); err != nil || len(tolte) != 0 {
		t.Fatalf("secondo giro: %v %v", tolte, err)
	}
}

// Il Da dell'ultimo aggiornamento resta anche se è la più vecchia (dopo un aggiornamento che ne ha saltate).
func TestPotaVersioniTieneIlDa(t *testing.T) {
	r := conVersioni(t, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	if err := Scambia(r, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.0.0", "1.3.0")); err != nil {
		t.Fatal(err)
	}
	if got := versioniIn(t, r); !slices.Equal(got, []string{"1.0.0", "1.2.0", "1.3.0"}) {
		t.Fatalf("restano %v", got)
	}
}

// Mai una versione più nuova della corrente (dopo un torna-indietro o un ritorno): abbasserebbe il pavimento di
// MassimoInstallato. Nemmeno se sono tante.
func TestPotaVersioniMaiPiuNuove(t *testing.T) {
	r := conVersioni(t, "1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0")
	if err := Scambia(r, "1.1.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := PotaVersioni(r, statoCon(t, EsitoRitornato, "1.2.0", "1.1.0")); err != nil {
		t.Fatal(err)
	}
	if got := versioniIn(t, r); !slices.Equal(got, []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0"}) {
		t.Fatalf("restano %v", got)
	}
	if m, err := MassimoInstallato(r, filepath.Join(t.TempDir(), "assente.json")); err != nil || m != "1.5.0" {
		t.Fatalf("massimo %q %v", m, err)
	}
}

// Dopo un torna-indietro fallito pulito (Da = attuale, A = di prima) la riprova vuole ancora releases/<A>.
func TestPotaVersioniTieneLAdellaRiprova(t *testing.T) {
	r := conVersioni(t, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	if err := Scambia(r, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := PotaVersioni(r, statoCon(t, EsitoFallitoPrima, "1.3.0", "1.0.0")); err != nil {
		t.Fatal(err)
	}
	if got := versioniIn(t, r); !slices.Equal(got, []string{"1.0.0", "1.2.0", "1.3.0"}) {
		t.Fatalf("restano %v", got)
	}
}

// Stato illeggibile o assente, current che manca o illeggibile: niente potatura.
func TestPotaVersioniSenzaCertezze(t *testing.T) {
	tutte := []string{"1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0"}
	r := conVersioni(t, tutte...)
	rotto := filepath.Join(t.TempDir(), "stato.json")
	if err := os.WriteFile(rotto, []byte(`{"formato":1`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.3.0", "1.4.0")); err == nil {
		t.Fatal("senza current: atteso un errore")
	}
	if err := Scambia(r, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := PotaVersioni(r, rotto); !errors.Is(err, ErrStatoIlleggibile) {
		t.Fatalf("stato illeggibile: %v", err)
	}
	if tolte, err := PotaVersioni(r, filepath.Join(t.TempDir(), "assente.json")); err != nil || len(tolte) != 0 {
		t.Fatalf("stato assente: %v %v", tolte, err)
	}
	if got := versioniIn(t, r); !slices.Equal(got, tutte) {
		t.Fatalf("restano %v", got)
	}
}

// Un collegamento simbolico con il nome di una versione non conta e non si tocca (né lui né quello a cui punta); i nomi
// che non sono esattamente una versione restano.
func TestPotaVersioniCollegamentiENomiStrani(t *testing.T) {
	r := conVersioni(t, "1.2.0", "1.3.0", "1.4.0")
	fuori := t.TempDir()
	if err := os.Symlink(fuori, filepath.Join(r, CartellaReleases, "1.0.0")); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1.1", "v1.1.0", "1.1.0.vecchia"} {
		if err := os.Mkdir(filepath.Join(r, CartellaReleases, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(r, CartellaReleases, "1.1.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Scambia(r, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	if _, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.3.0", "1.4.0")); err != nil {
		t.Fatal(err)
	}
	want := []string{"1.0.0", "1.1", "1.1.0.vecchia", "1.2.0", "1.3.0", "1.4.0", "v1.1.0"}
	if got := versioniIn(t, r); !slices.Equal(got, want) {
		t.Fatalf("restano %v", got)
	}
	if _, err := os.Stat(fuori); err != nil {
		t.Fatal("la cartella puntata dal collegamento è sparita")
	}
}

// Una rinomina che fallisce: errore, ma le altre versioni si potano lo stesso; uno stop dopo la rinomina lascia una
// temporanea che PulisciTemporanee toglie al giro dopo.
func TestPotaVersioniErroreNonFerma(t *testing.T) {
	r := conVersioni(t, "1.0.0", "1.1.0", "1.2.0", "1.3.0", "1.4.0")
	if err := Scambia(r, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	conAggancio(t, &rinominaVersioneDaTogliere, func(da, a string) error {
		if filepath.Base(da) == "1.1.0" {
			return errors.New("disco rotto")
		}
		return rinominaSenzaSostituire(da, a)
	})
	tolte, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.3.0", "1.4.0"))
	if err == nil {
		t.Fatal("atteso l'errore della rinomina")
	}
	if !slices.Equal(tolte, []string{"1.0.0"}) {
		t.Fatalf("tolte %v", tolte)
	}
	// Stop a metà: la temporanea resta e non conta come versione.
	tmp := filepath.Join(r, CartellaReleases, "1.1.0"+suffissoTemporanea+"42")
	if err := os.Rename(filepath.Join(r, CartellaReleases, "1.1.0"), tmp); err != nil {
		t.Fatal(err)
	}
	if got, err := PulisciTemporanee(r); err != nil || !slices.Equal(got, []string{"releases/1.1.0.tmp-42"}) {
		t.Fatalf("pulizia %v %v", got, err)
	}
	if got := versioniIn(t, r); !slices.Equal(got, []string{"1.2.0", "1.3.0", "1.4.0"}) {
		t.Fatalf("restano %v", got)
	}
}

// releases che non si legge: errore, niente tolto.
func TestPotaVersioniReleasesIlleggibile(t *testing.T) {
	r := conVersioni(t, "1.0.0", "1.1.0", "1.2.0", "1.3.0")
	if err := Scambia(r, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(r, CartellaReleases)
	if err := os.Chmod(rel, 0o100); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(rel, 0o755) })
	if _, err := os.ReadDir(rel); err == nil {
		t.Skip("releases si legge lo stesso (root?)")
	}
	if tolte, err := PotaVersioni(r, statoCon(t, EsitoRiuscito, "1.2.0", "1.3.0")); err == nil || len(tolte) != 0 {
		t.Fatalf("tolte %v, errore %v", tolte, err)
	}
}

// Slice 216b: le versioni tenute in releases per la pagina «Aggiornamenti», dalla più vecchia, con il riconoscimento
// della potatura (solo cartelle vere con il nome esatto di una versione: né collegamenti né altri nomi). Senza
// releases: errore.
func TestVersioniInstallate(t *testing.T) {
	r := conVersioni(t, "1.10.0", "1.2.0", "1.4.0-beta.1")
	if err := os.Symlink(t.TempDir(), filepath.Join(r, CartellaReleases, "1.0.0")); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1.1", "v1.1.0", "1.1.0.tmp-123"} {
		if err := os.Mkdir(filepath.Join(r, CartellaReleases, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(r, CartellaReleases, "1.3.0"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := VersioniInstallate(r)
	if err != nil || !slices.Equal(v, []string{"1.2.0", "1.4.0-beta.1", "1.10.0"}) {
		t.Fatalf("%v %v", v, err)
	}
	if _, err := VersioniInstallate(t.TempDir()); err == nil {
		t.Fatal("senza releases nessun errore")
	}
}
