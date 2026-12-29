package aggiorna

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Slice 261 (D-256): manifest.json e la sua firma restano nella radice della versione installata, dai byte verificati.

// manifestInstallati controlla che nella versione i due file siano quelli di ris, al byte, 0644.
func manifestInstallati(t *testing.T, radice, v string, ris pacchetto.Risultato) {
	t.Helper()
	for nome, atteso := range map[string][]byte{pacchetto.NomeManifest: ris.ByteManifest, pacchetto.NomeFirma: ris.ByteFirma} {
		p := filepath.Join(radice, CartellaReleases, v, nome)
		b, err := os.ReadFile(p)
		if err != nil || len(b) == 0 || string(b) != string(atteso) {
			t.Fatalf("%s: %q, %v; atteso %q", nome, b, err, atteso)
		}
		if st, err := os.Lstat(p); err != nil || st.Mode() != 0o644 {
			t.Errorf("%s: %v, %v; atteso un file 0644", nome, st, err)
		}
	}
}

// I due file ci sono, 0644 anche con una umask stretta, con l'fsync prima della rinomina.
func TestInstallaConservaManifestEFirma(t *testing.T) {
	vecchia := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(vecchia) })
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	attesi := ris
	attesi.ByteManifest, attesi.ByteFirma = slices.Clone(ris.ByteManifest), slices.Clone(ris.ByteFirma)
	var sincronizzati []string
	conAggancio(t, &sincronizza, func(f *os.File) error {
		// Al momento dell'fsync il contenuto c'è già tutto.
		if a, ok := map[string][]byte{pacchetto.NomeManifest: attesi.ByteManifest, pacchetto.NomeFirma: attesi.ByteFirma}[filepath.Base(f.Name())]; ok {
			if st, err := f.Stat(); err != nil || st.Size() != int64(len(a)) {
				t.Errorf("fsync di %s prima della scrittura: %v %v", f.Name(), st, err)
			}
		}
		sincronizzati = append(sincronizzati, filepath.Base(f.Name()))
		return f.Sync()
	})
	reale := rinominaSenzaSostituire
	conAggancio(t, &rinominaSenzaSostituire, func(da, a string) error {
		for _, n := range []string{pacchetto.NomeManifest, pacchetto.NomeFirma} {
			if !slices.Contains(sincronizzati, n) {
				t.Errorf("fsync di %s mancante prima della rinomina: %v", n, sincronizzati)
			}
		}
		if !strings.Contains(sincronizzati[len(sincronizzati)-1], suffissoTemporanea) {
			t.Errorf("l'ultimo fsync doveva essere la temporanea: %v", sincronizzati)
		}
		return reale(da, a)
	})
	radice := radiceDiProva(t)
	if err := installa(t, radice, src, ris); err != nil {
		t.Fatal(err)
	}
	manifestInstallati(t, radice, "1.3.0", attesi)
}

// Dopo la verifica i due file della sorgente cambiano, spariscono o diventano altro: restano quelli verificati.
func TestInstallaNonRileggeManifestEFirma(t *testing.T) {
	for nome, cambia := range map[string]func(p string) error{
		"cambiati": func(p string) error { return os.WriteFile(p, []byte("altro"), 0o644) },
		"spariti":  os.Remove,
		"FIFO":     func(p string) error { return errors.Join(os.Remove(p), syscall.Mkfifo(p, 0o644)) },
	} {
		t.Run(nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			for _, n := range []string{pacchetto.NomeManifest, pacchetto.NomeFirma} {
				if err := cambia(filepath.Join(src, n)); err != nil {
					t.Fatal(err)
				}
			}
			radice := radiceDiProva(t)
			if err := installa(t, radice, src, ris); err != nil {
				t.Fatal(err)
			}
			manifestInstallati(t, radice, "1.3.0", ris)
		})
	}
}

// Un errore su uno dei due file: niente versione e niente temporanea.
func TestInstallaManifestNonScritto(t *testing.T) {
	for _, n := range []string{pacchetto.NomeManifest, pacchetto.NomeFirma} {
		t.Run("scrittura di "+n, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			conAggancio(t, &scriviBlocco, func(f *os.File, b []byte) (int, error) {
				if filepath.Base(f.Name()) == n {
					return 0, syscall.ENOSPC
				}
				return f.Write(b)
			})
			radice := radiceDiProva(t)
			if err := installa(t, radice, src, ris); !errors.Is(err, syscall.ENOSPC) {
				t.Fatalf("atteso ENOSPC, avuto %v", err)
			}
			releasesVuota(t, radice)
		})
		t.Run("fsync di "+n, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			conAggancio(t, &sincronizza, func(f *os.File) error {
				if filepath.Base(f.Name()) == n {
					return syscall.EIO
				}
				return f.Sync()
			})
			radice := radiceDiProva(t)
			if err := installa(t, radice, src, ris); !errors.Is(err, syscall.EIO) {
				t.Fatalf("atteso EIO, avuto %v", err)
			}
			releasesVuota(t, radice)
		})
		// La verifica lo rifiuta già: qui un risultato fatto male che elenca uno dei due nomi. Non si sovrascrive.
		t.Run("nome già preso "+n, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			ris.Manifest.File = slices.Clone(ris.Manifest.File)
			i := slices.IndexFunc(ris.Manifest.File, func(f pacchetto.VoceFile) bool { return f.Percorso == "LEGGIMI.txt" })
			ris.Manifest.File[i].Percorso = n
			if err := os.Rename(filepath.Join(src, "LEGGIMI.txt"), filepath.Join(src, n)); err != nil {
				t.Fatal(err)
			}
			radice := radiceDiProva(t)
			if err := installa(t, radice, src, ris); !errors.Is(err, fs.ErrExist) {
				t.Fatalf("atteso «c'è già», avuto %v", err)
			}
			releasesVuota(t, radice)
		})
	}
}

// Un risultato senza i byte del manifest o della firma non viene dalla verifica: errore, niente installato.
func TestInstallaRisultatoSenzaByte(t *testing.T) {
	for nome, togli := range map[string]func(r *pacchetto.Risultato){
		"manifest": func(r *pacchetto.Risultato) { r.ByteManifest = nil },
		"firma":    func(r *pacchetto.Risultato) { r.ByteFirma = []byte{} },
	} {
		t.Run(nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			togli(&ris)
			radice := radiceDiProva(t)
			if err := installa(t, radice, src, ris); err == nil || !strings.Contains(err.Error(), "senza i byte del manifest o della firma") {
				t.Fatalf("atteso un errore di risultato incoerente, avuto %v", err)
			}
			releasesVuota(t, radice)
		})
	}
}

// Le versioni con i due file si scambiano, si torna indietro, si potano e si tolgono come le altre.
func TestVersioniConIlManifest(t *testing.T) {
	radice := radiceDiProva(t)
	versioni := []string{"1.1.0", "1.2.0", "1.3.0", "1.4.0", "1.5.0"}
	for _, v := range versioni {
		src, ris := pacchettoVerificato(t, v, fileDiBase)
		if err := installa(t, radice, src, ris); err != nil {
			t.Fatal(err)
		}
		if err := Scambia(radice, v); err != nil {
			t.Fatal(err)
		}
		manifestInstallati(t, radice, v, ris)
	}
	if err := Scambia(radice, "1.4.0"); err != nil { // il ritorno
		t.Fatal(err)
	}
	if c, err := Corrente(radice); err != nil || c.String() != "1.4.0" {
		t.Fatalf("corrente %v, %v", c, err)
	}
	if err := TogliVersione(radice, "1.5.0"); err != nil {
		t.Fatal(err)
	}
	tolte, err := PotaVersioni(radice, statoCon(t, EsitoRiuscito, "1.3.0", "1.4.0"))
	if err != nil || !slices.Equal(tolte, []string{"1.1.0"}) {
		t.Fatalf("potate %v, %v", tolte, err)
	}
	if v := versioniIn(t, radice); !slices.Equal(v, []string{"1.2.0", "1.3.0", "1.4.0"}) {
		t.Fatalf("restano %v", v)
	}
}
