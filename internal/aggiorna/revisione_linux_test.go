package aggiorna

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Test aggiunti dopo la revisione indipendente della 211a.

// Il giro naturale della 211b: legge lo stato, installa, alza il massimo, scambia, registra l'esito. Il massimo non
// torna mai a quello letto all'inizio.
func TestGiroNaturaleNonAbbassaIlMassimo(t *testing.T) {
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	stato := filepath.Join(radice, "stato.json")
	if err := AggiornaMassimo(stato, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(radice, CartellaReleases, "1.2.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := Scambia(radice, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	letto, _, err := LeggiStato(stato)
	if err != nil {
		t.Fatal(err)
	}
	if err := Installa(radice, src, ris, "1.2.0", "stabile", stato); err != nil {
		t.Fatal(err)
	}
	if err := AggiornaMassimo(stato, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if err := Scambia(radice, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	letto.UltimoScambio = Scambio{Esito: EsitoRiuscito, Id: idDiProva, Da: "1.2.0", A: "1.3.0", Quando: time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC)}
	if err := RegistraScambio(stato, letto.UltimoScambio); err != nil {
		t.Fatal(err)
	}
	s, _, err := LeggiStato(stato)
	if err != nil || s.Massimo != "1.3.0" || s.UltimoScambio.A != "1.3.0" {
		t.Fatalf("%+v %v", s, err)
	}
	// Anche la scrittura interna con uno stato vecchio non abbassa il massimo.
	if err := scriviStato(stato, letto); err != nil {
		t.Fatal(err)
	}
	if s, _, _ := LeggiStato(stato); s.Massimo != "1.3.0" {
		t.Fatalf("massimo sceso a %q", s.Massimo)
	}
}

func TestRegistraScambio(t *testing.T) {
	p := filepath.Join(t.TempDir(), "stato.json")
	sc := Scambio{Esito: EsitoFallito, Id: idDiProva, Da: "1.2.0", A: "1.3.0", Quando: time.Date(2026, 12, 18, 2, 0, 0, 0, time.UTC), Messaggio: "non risponde"}
	if err := RegistraScambio(p, sc); err != nil {
		t.Fatal(err)
	}
	s, presente, err := LeggiStato(p)
	if err != nil || !presente || s.Massimo != "" || s.UltimoScambio.Messaggio != "non risponde" {
		t.Fatalf("%+v %v", s, err)
	}
	if err := RegistraScambio(p, Scambio{Esito: EsitoRiuscito, Id: idDiProva, A: "x", Quando: sc.Quando}); err == nil {
		t.Fatal("registrato uno scambio non valido")
	}
	senzaId := sc
	senzaId.Id = ""
	if err := RegistraScambio(p, senzaId); err == nil {
		t.Fatal("registrato uno scambio senza l'id della richiesta")
	}
	brutto := fileStato(t, "null")
	if err := RegistraScambio(brutto, sc); !errors.Is(err, ErrStatoIlleggibile) {
		t.Fatal(err)
	}
}

// Installa rifà da sé l'ammissione con il massimo letto dallo stato e dalle versioni in releases.
func TestInstallaControllaAmmissione(t *testing.T) {
	casi := []struct {
		nome, programma, atteso string
		prepara                 func(t *testing.T, radice, stato string)
	}{
		{"stessa versione del programma", "1.3.0", "il programma è già questa versione", nil},
		{"più vecchia del programma", "1.4.0", "più vecchio del programma", nil},
		{"sotto il massimo dello stato", "1.0.0", "versione più alta già installata (1.4.0)", func(t *testing.T, _, stato string) {
			if err := AggiornaMassimo(stato, "1.4.0"); err != nil {
				t.Fatal(err)
			}
		}},
		{"sotto una versione in releases, stato assente", "1.0.0", "versione più alta già installata (1.5.0)", func(t *testing.T, radice, _ string) {
			if err := os.Mkdir(filepath.Join(radice, CartellaReleases, "1.5.0"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{"programma di sviluppo", "sviluppo", "programma di sviluppo", nil},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			radice := radiceDiProva(t)
			stato := filepath.Join(radice, "stato.json")
			if c.prepara != nil {
				c.prepara(t, radice, stato)
			}
			rifiutoCon(t, Installa(radice, src, ris, c.programma, "stabile", stato), c.atteso)
			if _, err := os.Lstat(filepath.Join(radice, CartellaReleases, "1.3.0")); err == nil {
				t.Fatal("installata lo stesso")
			}
		})
	}
	t.Run("stato illeggibile", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		radice := radiceDiProva(t)
		stato := filepath.Join(radice, "stato.json")
		if err := os.WriteFile(stato, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Installa(radice, src, ris, "1.0.0", "stabile", stato); !errors.Is(err, ErrStatoIlleggibile) {
			t.Fatal(err)
		}
		releasesVuota(t, radice)
	})
	// Il canale della macchina (slice 213): una beta su una macchina stabile no, su una beta sì.
	t.Run("canale della macchina", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0-beta.1", fileDiBase)
		radice := radiceDiProva(t)
		stato := filepath.Join(radice, "stato.json")
		rifiutoCon(t, Installa(radice, src, ris, "1.2.0", "stabile", stato), "la macchina è sul canale stabile")
		releasesVuota(t, radice)
		if err := Installa(radice, src, ris, "1.2.0", "beta", stato); err != nil {
			t.Fatal(err)
		}
	})
}

// Un Risultato costruito a mano fuori dai tetti della 208 non si installa.
func TestInstallaRisultatoFuoriDaiTetti(t *testing.T) {
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	molti := func(n int, dim int64) []pacchetto.VoceFile {
		v := make([]pacchetto.VoceFile, n)
		for i := range v {
			v[i] = pacchetto.VoceFile{Percorso: "bin/gestrip", Dimensione: dim, Eseguibile: true}
		}
		return v
	}
	casi := map[string][]pacchetto.VoceFile{
		"nessun file":          nil,
		"troppi file":          molti(pacchetto.MassimoFile+1, 1),
		"dimensione negativa":  molti(1, -1),
		"file troppo grande":   molti(1, pacchetto.MassimoPerFile+1),
		"totale troppo grande": molti(5, pacchetto.MassimoPerFile),
		"totale che trabocca":  molti(3, 1<<62),
	}
	for nome, file := range casi {
		t.Run(nome, func(t *testing.T) {
			r := ris
			r.Manifest.File = file
			radice := radiceDiProva(t)
			err := installa(t, radice, src, r)
			if err == nil || !strings.Contains(err.Error(), "risultato della verifica") {
				t.Fatalf("atteso un errore sul risultato, avuto %v", err)
			}
			releasesVuota(t, radice)
		})
	}
}

func TestMassimoInstallato(t *testing.T) {
	radice := radiceDiProva(t)
	stato := filepath.Join(radice, "stato.json")
	if m, err := MassimoInstallato(radice, stato); err != nil || m != "" {
		t.Fatal(m, err)
	}
	for _, n := range []string{"1.2.0", "1.10.0-beta.1", "9.9.9.tmp-123", "boh", "01.0.0", ".current.tmp-x"} {
		if err := os.Mkdir(filepath.Join(radice, CartellaReleases, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := MassimoInstallato(radice, stato); err != nil || m != "1.10.0-beta.1" {
		t.Fatal(m, err)
	}
	if err := AggiornaMassimo(stato, "1.11.0"); err != nil {
		t.Fatal(err)
	}
	if m, err := MassimoInstallato(radice, stato); err != nil || m != "1.11.0" {
		t.Fatal(m, err)
	}
}

// fsync di releases fallito dopo la rinomina: errore riconoscibile e versione installata per intero.
func TestInstallaSenzaFsyncDiReleases(t *testing.T) {
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	releases := filepath.Join(radice, CartellaReleases)
	conAggancio(t, &sincronizza, func(f *os.File) error {
		if f.Name() == releases {
			return syscall.EIO
		}
		return f.Sync()
	})
	err := installa(t, radice, src, ris)
	if !errors.Is(err, ErrInstallataSenzaFsync) || !errors.Is(err, syscall.EIO) {
		t.Fatalf("atteso ErrInstallataSenzaFsync, avuto %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(releases, "1.3.0", "bin", "gestrip")); err != nil || string(b) != fileDiBase[0].contenuto {
		t.Fatal("versione non installata per intero")
	}
}

func TestInstallaInodeInsufficienti(t *testing.T) {
	conAggancio(t, &spazioLibero, func(string) (uint64, uint64, error) {
		return 1 << 40, uint64(len(fileDiBase)) + 4 + 2 + MargineInode, nil // uno in meno del necessario
	})
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	rifiutoCon(t, installa(t, radice, src, ris), "inode liberi insufficienti")
	releasesVuota(t, radice)
}

// releases collegamento simbolico a una cartella: né Installa né Scambia la usano.
func TestReleasesCollegamento(t *testing.T) {
	radice := t.TempDir()
	vera := filepath.Join(t.TempDir(), "vera")
	if err := os.MkdirAll(filepath.Join(vera, "1.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(vera, filepath.Join(radice, CartellaReleases)); err != nil {
		t.Fatal(err)
	}
	src, ris := pacchettoVerificato(t, "1.4.0", fileDiBase)
	if err := installa(t, radice, src, ris); err == nil {
		t.Fatal("Installa ha usato releases collegamento")
	}
	rifiutoCon(t, Scambia(radice, "1.3.0"), "releases non è una cartella")
	if _, err := os.Lstat(filepath.Join(radice, NomeCorrente)); err == nil {
		t.Fatal("current creato")
	}
}

// La cartella sorgente scambiata fra Lstat e apertura si rifiuta con il suo messaggio.
func TestInstallaSorgenteScambiata(t *testing.T) {
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	conAggancio(t, &dopoLstatCartella, func(c string) {
		if err := os.Rename(c, c+".via"); err != nil {
			t.Error(err)
		}
		if err := os.Mkdir(c, 0o755); err != nil {
			t.Error(err)
		}
	})
	radice := radiceDiProva(t)
	rifiutoCon(t, installa(t, radice, src, ris), "la cartella del pacchetto è cambiata dopo la verifica")
	releasesVuota(t, radice)
}

// Copia a più blocchi e scritture corte: il risultato è lo stesso.
func TestInstallaPiùBlocchiEScrittureCorte(t *testing.T) {
	conAggancio(t, &dimensioneBlocco, 7)
	conAggancio(t, &scriviBlocco, func(f *os.File, b []byte) (int, error) {
		return f.Write(b[:min(len(b), 3)])
	})
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	if err := installa(t, radice, src, ris); err != nil {
		t.Fatal(err)
	}
	for _, f := range fileDiBase {
		b, err := os.ReadFile(filepath.Join(radice, CartellaReleases, "1.3.0", filepath.FromSlash(f.percorso)))
		if err != nil || string(b) != f.contenuto {
			t.Fatalf("%s: %q %v", f.percorso, b, err)
		}
	}
	// Un file che cresce si vede anche a blocchi piccoli.
	t.Run("cresce", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		conAggancio(t, &dopoApertura, func(nome string) {
			if nome == "bin/gestrip" {
				f, _ := os.OpenFile(filepath.Join(src, "bin", "gestrip"), os.O_WRONLY|os.O_APPEND, 0)
				_, _ = f.WriteString("x")
				_ = f.Close()
			}
		})
		radice := radiceDiProva(t)
		rifiutoCon(t, installa(t, radice, src, ris), "è più grande di quanto firmato")
	})
}

// Una scrittura che non scrive niente e non dà errore non fa girare la copia all'infinito.
func TestInstallaScritturaVuota(t *testing.T) {
	conAggancio(t, &scriviBlocco, func(*os.File, []byte) (int, error) { return 0, nil })
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	fatto := make(chan error, 1)
	go func() { fatto <- installa(t, radice, src, ris) }()
	select {
	case err := <-fatto:
		if !errors.Is(err, io.ErrShortWrite) {
			t.Fatalf("atteso ErrShortWrite, avuto %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("copia bloccata su una scrittura vuota")
	}
	releasesVuota(t, radice)
}

func TestPulisciTemporanee(t *testing.T) {
	radice := radiceDiProva(t)
	rel := filepath.Join(radice, CartellaReleases)
	for _, n := range []string{"1.3.0", "1.3.0.tmp-123", "1.3.0-beta.2.tmp-9", "1.3.0.tmp-", "boh.tmp-123", "1.3.0.tmp-12a", "01.3.0.tmp-1"} {
		if err := os.MkdirAll(filepath.Join(rel, n, "bin"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("releases/1.3.0", filepath.Join(radice, ".current.tmp-0123456789abcdef")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("releases/1.3.0", filepath.Join(radice, ".current.tmp-xyz")); err != nil {
		t.Fatal(err)
	}
	// Una temporanea che è un collegamento: si toglie il collegamento, mai quello a cui punta.
	fuori := t.TempDir()
	if err := os.Symlink(fuori, filepath.Join(rel, "1.4.0.tmp-55")); err != nil {
		t.Fatal(err)
	}
	tolti, err := PulisciTemporanee(radice)
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(tolti)
	atteso := []string{".current.tmp-0123456789abcdef", "releases/1.3.0-beta.2.tmp-9", "releases/1.3.0.tmp-123", "releases/1.4.0.tmp-55"}
	if !slices.Equal(tolti, atteso) {
		t.Fatalf("tolti %v, attesi %v", tolti, atteso)
	}
	voci, _ := os.ReadDir(rel)
	var nomi []string
	for _, v := range voci {
		nomi = append(nomi, v.Name())
	}
	if !slices.Equal(nomi, []string{"01.3.0.tmp-1", "1.3.0", "1.3.0.tmp-", "1.3.0.tmp-12a", "boh.tmp-123"}) {
		t.Fatalf("restano %v", nomi)
	}
	if _, err := os.Lstat(filepath.Join(radice, ".current.tmp-xyz")); err != nil {
		t.Fatal("tolto un nome che non è una temporanea")
	}
	if _, err := os.Stat(fuori); err != nil {
		t.Fatal("tolta la cartella puntata dal collegamento")
	}
}

// current che cambia fra il controllo e la rinomina: non si sostituisce mai un current che non è un collegamento.
func TestScambiaCurrentCheCambiaAllUltimo(t *testing.T) {
	t.Run("diventa un file", func(t *testing.T) {
		r := conVersioni(t, "1.2.0", "1.3.0")
		if err := Scambia(r, "1.2.0"); err != nil {
			t.Fatal(err)
		}
		cur := filepath.Join(r, NomeCorrente)
		conAggancio(t, &dopoControlloCorrente, func() {
			_ = os.Remove(cur)
			_ = os.WriteFile(cur, []byte("di qualcuno"), 0o644)
		})
		rifiutoCon(t, Scambia(r, "1.3.0"), "current è diventato qualcos'altro durante lo scambio")
		if b, err := os.ReadFile(cur); err != nil || string(b) != "di qualcuno" {
			t.Fatal("il file al posto di current è stato toccato")
		}
		soloAttesi(t, r)
	})
	t.Run("compare un file", func(t *testing.T) {
		r := conVersioni(t, "1.3.0")
		cur := filepath.Join(r, NomeCorrente)
		conAggancio(t, &dopoControlloCorrente, func() { _ = os.WriteFile(cur, []byte("di qualcuno"), 0o644) })
		rifiutoCon(t, Scambia(r, "1.3.0"), "current è comparso durante lo scambio")
		if b, err := os.ReadFile(cur); err != nil || string(b) != "di qualcuno" {
			t.Fatal("il file comparso è stato toccato")
		}
		soloAttesi(t, r)
	})
}

// Rinomina dello scambio fallita: nessun collegamento temporaneo resta nella radice.
func TestScambiaRinominaFallita(t *testing.T) {
	t.Run("current assente", func(t *testing.T) {
		r := conVersioni(t, "1.3.0")
		conAggancio(t, &rinominaSenzaSostituire, func(string, string) error { return syscall.EIO })
		if err := Scambia(r, "1.3.0"); !errors.Is(err, syscall.EIO) {
			t.Fatal(err)
		}
		soloAttesi(t, r)
	})
	t.Run("current presente", func(t *testing.T) {
		r := conVersioni(t, "1.2.0", "1.3.0")
		if err := Scambia(r, "1.2.0"); err != nil {
			t.Fatal(err)
		}
		conAggancio(t, &scambiaNomi, func(string, string) error { return syscall.EIO })
		if err := Scambia(r, "1.3.0"); !errors.Is(err, syscall.EIO) {
			t.Fatal(err)
		}
		if v := corrente(t, r); v != "1.2.0" {
			t.Fatal(v)
		}
		soloAttesi(t, r)
	})
}

// fsync della radice dopo lo scambio, come ultima cosa.
func TestScambiaFsyncDellaRadice(t *testing.T) {
	r := conVersioni(t, "1.3.0")
	var eventi []string
	conAggancio(t, &sincronizza, func(f *os.File) error {
		eventi = append(eventi, f.Name())
		return f.Sync()
	})
	if err := Scambia(r, "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if len(eventi) == 0 || eventi[len(eventi)-1] != r {
		t.Fatalf("fsync della radice mancante: %v", eventi)
	}
}

// Un file di stato che non si può aprire per i permessi non è «cambiato durante la lettura».
func TestStatoSenzaPermessi(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	p := fileStato(t, statoBuono)
	if err := os.Chmod(p, 0); err != nil {
		t.Fatal(err)
	}
	_, _, err := LeggiStato(p)
	if err == nil || errors.Is(err, ErrStatoIlleggibile) || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("atteso un errore di permessi, avuto %v", err)
	}
}

func TestFasciaInMinutiInteri(t *testing.T) {
	r := tuttiIGiorni(Fascia{Da: ore(9, 0) + 30*time.Second, A: ore(13, 0)})
	if err := r.Valida(); err == nil || !strings.Contains(err.Error(), "minuti interi") {
		t.Fatal(err)
	}
	if fuori, _ := FuoriOrario(roma(2026, 12, 14, 20, 0, 0), r); fuori {
		t.Fatal("regola non valida usata")
	}
}

// SincronizzaReleases (slice 211b) rifà l'fsync proprio di releases, e un errore si vede.
func TestSincronizzaReleases(t *testing.T) {
	radice := radiceDiProva(t)
	var visti []string
	conAggancio(t, &sincronizza, func(f *os.File) error {
		visti = append(visti, f.Name())
		return errors.New("disco stanco")
	})
	if err := SincronizzaReleases(radice); err == nil || !strings.Contains(err.Error(), "disco stanco") {
		t.Fatalf("errore dell'fsync perso: %v", err)
	}
	if len(visti) != 1 || visti[0] != filepath.Join(radice, CartellaReleases) {
		t.Fatalf("fsync su %v", visti)
	}
	conAggancio(t, &sincronizza, func(f *os.File) error { return f.Sync() })
	if err := SincronizzaReleases(radice); err != nil {
		t.Fatal(err)
	}
	if err := SincronizzaReleases(t.TempDir()); err == nil {
		t.Fatal("fsync di un releases che non c'è riuscito")
	}
}

// current che non si rilegge dopo lo scambio e non si riesce a rimettere: è cambiato, e chi chiama deve saperlo.
func TestScambiaCheNonSiRimette(t *testing.T) {
	r := conVersioni(t, "1.2.0", "1.3.0")
	if err := Scambia(r, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	cur := filepath.Join(r, NomeCorrente)
	conAggancio(t, &dopoControlloCorrente, func() {
		_ = os.Remove(cur)
		_ = os.WriteFile(cur, []byte("di qualcuno"), 0o644)
	})
	vera, volte := scambiaNomi, 0
	conAggancio(t, &scambiaNomi, func(a, b string) error {
		if volte++; volte == 2 {
			return syscall.EIO
		}
		return vera(a, b)
	})
	if err := Scambia(r, "1.3.0"); !errors.Is(err, ErrScambioNonDurevole) || corrente(t, r) != "1.3.0" {
		t.Fatalf("%v, current %s", err, corrente(t, r))
	}
}

// I guasti dopo lo scambio (slice 269): l'fsync della radice si fa anche se il collegamento vecchio non si toglie, e solo il
// suo guasto è ErrScambioNonDurevole.
func TestScambiaGuastiDopoLoScambio(t *testing.T) {
	for _, c := range []struct {
		nome           string
		vecchio, fsync bool
	}{{"collegamento vecchio", true, false}, {"fsync", false, true}, {"tutti e due", true, true}} {
		t.Run(c.nome, func(t *testing.T) {
			r := conVersioni(t, "1.2.0", "1.3.0")
			if err := Scambia(r, "1.2.0"); err != nil {
				t.Fatal(err)
			}
			if c.vecchio {
				conAggancio(t, &togliCollegamento, func(string) error { return syscall.EPERM })
			}
			fsync := 0
			conAggancio(t, &sincronizza, func(f *os.File) error {
				if f.Name() == r {
					fsync++
					if c.fsync {
						return syscall.EIO
					}
				}
				return f.Sync()
			})
			err := Scambia(r, "1.3.0")
			if fsync != 1 || corrente(t, r) != "1.3.0" || errors.Is(err, ErrScambioNonDurevole) != c.fsync ||
				errors.Is(err, syscall.EIO) != c.fsync || errors.Is(err, syscall.EPERM) != c.vecchio ||
				errors.Is(err, ErrCollegamentoVecchio) != c.vecchio {
				t.Fatalf("fsync %d, current %s, errore %v", fsync, corrente(t, r), err)
			}
		})
	}
}
