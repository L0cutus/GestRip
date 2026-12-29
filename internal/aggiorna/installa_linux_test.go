package aggiorna

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// I test di Installa usano un pacchetto vero, firmato con una chiave FINTA generata in memoria a ogni corsa (come i
// test della 208) e verificato con pacchetto.Verifica: così Installa riceve un Risultato come quello del programma.

type fileDiProva struct {
	percorso   string
	contenuto  string
	eseguibile bool
}

var fileDiBase = []fileDiProva{
	{"bin/gestrip", "programma finto, abbastanza lungo da stare in più blocchi", true},
	{"bin/llama-server", "altro programma finto", true},
	{"LEGGIMI.txt", "testo", false},
	{"lib/a/b/vuoto.dat", "", false},
}

// pacchettoVerificato scrive i file in una cartella temporanea, il manifest firmato e lo verifica.
func pacchettoVerificato(t *testing.T, ver string, file []fileDiProva) (string, pacchetto.Risultato) {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	canale := "stabile"
	if strings.Contains(ver, "-beta.") {
		canale = "beta"
	}
	m := pacchetto.Manifest{Formato: 1, Versione: ver, Canale: canale, Creato: "2026-12-18T10:00:00Z"}
	for _, f := range file {
		p := filepath.Join(dir, filepath.FromSlash(f.percorso))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f.contenuto), 0o644); err != nil {
			t.Fatal(err)
		}
		s := sha256.Sum256([]byte(f.contenuto))
		m.File = append(m.File, pacchetto.VoceFile{Percorso: f.percorso, Dimensione: int64(len(f.contenuto)),
			SHA256: hex.EncodeToString(s[:]), Eseguibile: f.eseguibile})
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pacchetto.NomeManifest), b, 0o644); err != nil {
		t.Fatal(err)
	}
	r := minisign.NewReader(bytes.NewReader(b))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	firma := r.SignWithComments(priv, "gestrip "+ver+" "+canale, "firma di prova")
	if err := os.WriteFile(filepath.Join(dir, pacchetto.NomeFirma), firma, 0o644); err != nil {
		t.Fatal(err)
	}
	ris, err := pacchetto.Verifica(dir, []minisign.PublicKey{pub}, "1.0.0")
	if err != nil {
		t.Fatalf("il pacchetto di prova non passa la verifica: %v", err)
	}
	return dir, ris
}

// installa chiama Installa con il programma 1.0.0 e il file di stato accanto a releases (assente se il test non lo
// scrive).
func installa(t *testing.T, radice, sorgente string, r pacchetto.Risultato) error {
	t.Helper()
	return Installa(radice, sorgente, r, "1.0.0", "stabile", filepath.Join(radice, "stato.json"))
}

// radiceDiProva fa le veci di /opt/gestrip.
func radiceDiProva(t *testing.T) string {
	t.Helper()
	r := t.TempDir()
	if err := os.Mkdir(filepath.Join(r, CartellaReleases), 0o755); err != nil {
		t.Fatal(err)
	}
	return r
}

// releasesVuota controlla che in releases non sia rimasto niente (né la versione né la temporanea).
func releasesVuota(t *testing.T, radice string) {
	t.Helper()
	voci, err := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if err != nil {
		t.Fatal(err)
	}
	if len(voci) != 0 {
		var nomi []string
		for _, v := range voci {
			nomi = append(nomi, v.Name())
		}
		t.Fatalf("releases doveva restare vuota, contiene %v", nomi)
	}
}

func TestInstallaBuona(t *testing.T) {
	vecchia := syscall.Umask(0o077)
	t.Cleanup(func() { syscall.Umask(vecchia) })

	var eventi []string
	conAggancio(t, &sincronizza, func(f *os.File) error {
		eventi = append(eventi, "sync "+f.Name())
		return f.Sync()
	})
	reale := rinominaSenzaSostituire
	conAggancio(t, &rinominaSenzaSostituire, func(da, a string) error {
		eventi = append(eventi, "rinomina "+a)
		return reale(da, a)
	})

	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	if err := installa(t, radice, src, ris); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(radice, CartellaReleases, "1.3.0")
	for _, f := range fileDiBase {
		p := filepath.Join(dest, filepath.FromSlash(f.percorso))
		b, err := os.ReadFile(p)
		if err != nil || string(b) != f.contenuto {
			t.Fatalf("%s: %q, %v", f.percorso, b, err)
		}
		st, _ := os.Lstat(p)
		atteso := fs.FileMode(0o644)
		if f.eseguibile {
			atteso = 0o755
		}
		if st.Mode() != atteso {
			t.Errorf("%s: permessi %v, attesi %v", f.percorso, st.Mode(), atteso)
		}
	}
	for _, d := range []string{"", "bin", "lib", "lib/a", "lib/a/b"} {
		st, err := os.Lstat(filepath.Join(dest, d))
		if err != nil || st.Mode() != fs.ModeDir|0o755 {
			t.Errorf("cartella %q: %v %v", d, st.Mode(), err)
		}
	}
	// Niente temporanee rimaste.
	voci, _ := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if len(voci) != 1 || voci[0].Name() != "1.3.0" {
		t.Fatalf("releases: %v", voci)
	}

	// Ordine: ogni file e ogni cartella della temporanea sincronizzati prima della rinomina; dopo, releases.
	i := slices.IndexFunc(eventi, func(e string) bool { return strings.HasPrefix(e, "rinomina ") })
	if i < 0 || eventi[i] != "rinomina "+dest {
		t.Fatalf("rinomina mancante o sbagliata: %v", eventi)
	}
	prima := eventi[:i]
	for _, f := range fileDiBase {
		if !slices.ContainsFunc(prima, func(e string) bool { return strings.HasSuffix(e, "/"+f.percorso) }) {
			t.Errorf("fsync di %s mancante prima della rinomina: %v", f.percorso, eventi)
		}
	}
	for _, d := range []string{"bin", "lib", "lib/a", "lib/a/b"} {
		if !slices.ContainsFunc(prima, func(e string) bool { return strings.Contains(e, ".tmp-") && strings.HasSuffix(e, "/"+d) }) {
			t.Errorf("fsync della cartella %s mancante prima della rinomina: %v", d, eventi)
		}
	}
	// La radice della temporanea dopo i suoi file e le sue cartelle, appena prima della rinomina.
	if !strings.Contains(eventi[i-1], ".tmp-") || strings.Count(filepath.Base(eventi[i-1]), ".tmp-") != 1 {
		t.Errorf("l'ultimo fsync prima della rinomina doveva essere la temporanea: %v", eventi)
	}
	if eventi[len(eventi)-1] != "sync "+filepath.Join(radice, CartellaReleases) {
		t.Errorf("l'ultimo fsync doveva essere releases: %v", eventi)
	}
}

// Un file che cambia dopo la verifica e durante la copia si rifiuta, e la temporanea si toglie.
func TestInstallaFileCheCambia(t *testing.T) {
	casi := []struct {
		nome, atteso string
		cambia       func(p string) error
	}{
		{"cresce", `"bin/gestrip" è più grande di quanto firmato`, func(p string) error {
			f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
			if err != nil {
				return err
			}
			_, err = f.WriteString("in più")
			return errors.Join(err, f.Close())
		}},
		{"si accorcia", `dimensione sbagliata per "bin/gestrip" nella copia: 5 byte invece di`, func(p string) error {
			return os.Truncate(p, 5)
		}},
		{"contenuto diverso", `impronta SHA-256 sbagliata per "bin/gestrip" nella copia`, func(p string) error {
			f, err := os.OpenFile(p, os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			_, err = f.WriteAt([]byte("X"), 3)
			return errors.Join(err, f.Close())
		}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			conAggancio(t, &dopoApertura, func(nome string) {
				if nome == "bin/gestrip" {
					if err := c.cambia(filepath.Join(src, "bin", "gestrip")); err != nil {
						t.Error(err)
					}
				}
			})
			radice := radiceDiProva(t)
			rifiutoCon(t, installa(t, radice, src, ris), c.atteso)
			releasesVuota(t, radice)
		})
	}
}

// Un file sostituito dopo la verifica da una FIFO o da un collegamento simbolico si rifiuta.
func TestInstallaFIFOECollegamento(t *testing.T) {
	casi := map[string]func(p string) error{
		"FIFO": func(p string) error { return syscall.Mkfifo(p, 0o644) },
		"collegamento simbolico": func(p string) error {
			return os.Symlink(filepath.Join(filepath.Dir(p), "llama-server"), p)
		},
	}
	for nome, metti := range casi {
		t.Run(nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			p := filepath.Join(src, "bin", "gestrip")
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := metti(p); err != nil {
				t.Fatal(err)
			}
			radice := radiceDiProva(t)
			rifiutoCon(t, installa(t, radice, src, ris), `"bin/gestrip" è cambiato dopo la verifica (non è più un file normale)`)
			releasesVuota(t, radice)
		})
	}
}

// Fra Lstat e apertura il file diventa una FIFO senza scrittore (l'apertura non deve bloccarsi) o un altro file
// normale con lo stesso contenuto (os.SameFile lo vede).
func TestInstallaScambioFraLstatEApertura(t *testing.T) {
	casi := map[string]func(p string) error{
		"FIFO": func(p string) error { return syscall.Mkfifo(p, 0o644) },
		"altro file uguale": func(p string) error {
			return os.WriteFile(p, []byte(fileDiBase[0].contenuto), 0o644)
		},
	}
	for nome, metti := range casi {
		t.Run(nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			conAggancio(t, &dopoLstat, func(n string) {
				if n != "bin/gestrip" {
					return
				}
				p := filepath.Join(src, "bin", "gestrip")
				// Spostato fuori, non tolto: il file vecchio resta vivo e il suo numero d'inode non si può
				// riusare per quello nuovo (su ext4 un inode appena liberato torna subito, e os.SameFile
				// direbbe «stesso file»; su btrfs no, per questo su pc-fisso passava comunque).
				if err := os.Rename(p, filepath.Join(t.TempDir(), "vecchio")); err != nil {
					t.Error(err)
				}
				if err := metti(p); err != nil {
					t.Error(err)
				}
			})
			radice := radiceDiProva(t)
			fatto := make(chan error, 1)
			go func() { fatto <- installa(t, radice, src, ris) }()
			select {
			case err := <-fatto:
				rifiutoCon(t, err, `"bin/gestrip" è cambiato dopo la verifica (non è più un file normale)`)
			case <-time.After(10 * time.Second):
				t.Fatal("Installa si è bloccata sulla FIFO")
			}
			releasesVuota(t, radice)
		})
	}
}

// Un file del pacchetto che è un collegamento fisico verso un file fuori: se il file fuori cambia dopo la verifica
// si rifiuta; se cambia dopo l'installazione, la copia installata non cambia.
func TestInstallaCollegamentoFisico(t *testing.T) {
	fuori := filepath.Join(t.TempDir(), "fuori")
	preparaLink := func(t *testing.T) (string, pacchetto.Risultato) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		p := filepath.Join(src, "bin", "gestrip")
		_ = os.Remove(fuori)
		if err := os.Rename(p, fuori); err != nil {
			t.Fatal(err)
		}
		if err := os.Link(fuori, p); err != nil {
			t.Fatal(err)
		}
		return src, ris
	}
	cambiaFuori := func(t *testing.T) {
		f, err := os.OpenFile(fuori, os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteAt([]byte("Z"), 0); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}

	t.Run("cambia prima", func(t *testing.T) {
		src, ris := preparaLink(t)
		cambiaFuori(t)
		radice := radiceDiProva(t)
		rifiutoCon(t, installa(t, radice, src, ris), `impronta SHA-256 sbagliata per "bin/gestrip" nella copia`)
		releasesVuota(t, radice)
	})
	t.Run("cambia dopo", func(t *testing.T) {
		src, ris := preparaLink(t)
		radice := radiceDiProva(t)
		if err := installa(t, radice, src, ris); err != nil {
			t.Fatal(err)
		}
		cambiaFuori(t)
		b, err := os.ReadFile(filepath.Join(radice, CartellaReleases, "1.3.0", "bin", "gestrip"))
		if err != nil || string(b) != fileDiBase[0].contenuto {
			t.Fatalf("la copia installata è cambiata: %q %v", b, err)
		}
	})
}

func TestInstallaGiaPresente(t *testing.T) {
	casi := map[string]func(p string) error{
		"cartella":               func(p string) error { return os.Mkdir(p, 0o755) },
		"file":                   func(p string) error { return os.WriteFile(p, nil, 0o644) },
		"collegamento simbolico": func(p string) error { return os.Symlink("/inesistente", p) },
	}
	for nome, metti := range casi {
		t.Run(nome, func(t *testing.T) {
			src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
			radice := radiceDiProva(t)
			p := filepath.Join(radice, CartellaReleases, "1.3.0")
			if err := metti(p); err != nil {
				t.Fatal(err)
			}
			rifiutoCon(t, installa(t, radice, src, ris), "non è più nuovo della versione più alta già installata (1.3.0)")
			voci, _ := os.ReadDir(filepath.Join(radice, CartellaReleases))
			if len(voci) != 1 {
				t.Fatalf("releases: %v", voci)
			}
		})
	}
	// Compare durante la copia: la rinomina non la sostituisce e la temporanea si toglie.
	t.Run("compare durante la copia", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		radice := radiceDiProva(t)
		reale := rinominaSenzaSostituire
		conAggancio(t, &rinominaSenzaSostituire, func(da, a string) error {
			if err := os.Mkdir(a, 0o755); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(filepath.Join(a, "segno"), []byte("di prima"), 0o644); err != nil {
				t.Error(err)
			}
			return reale(da, a)
		})
		rifiutoCon(t, installa(t, radice, src, ris), "la versione 1.3.0 è già installata")
		voci, _ := os.ReadDir(filepath.Join(radice, CartellaReleases))
		if len(voci) != 1 || voci[0].Name() != "1.3.0" {
			t.Fatalf("releases: %v", voci)
		}
		if b, _ := os.ReadFile(filepath.Join(radice, CartellaReleases, "1.3.0", "segno")); string(b) != "di prima" {
			t.Fatal("la cartella comparsa è stata toccata")
		}
	})
}

func TestInstallaSpazio(t *testing.T) {
	// I file, più manifest e firma che restano con la versione (slice 261).
	totaleDi := func(ris pacchetto.Risultato) uint64 {
		totale := uint64(len(ris.ByteManifest) + len(ris.ByteFirma))
		for _, f := range fileDiBase {
			totale += uint64(len(f.contenuto))
		}
		return totale
	}
	t.Run("insufficiente", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		conAggancio(t, &spazioLibero, func(string) (uint64, uint64, error) { return totaleDi(ris) + MargineSpazio - 1, 1 << 30, nil })
		radice := radiceDiProva(t)
		rifiutoCon(t, installa(t, radice, src, ris), "spazio libero insufficiente")
		releasesVuota(t, radice)
	})
	t.Run("al bordo", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		conAggancio(t, &spazioLibero, func(string) (uint64, uint64, error) {
			return totaleDi(ris) + MargineSpazio, uint64(len(fileDiBase)) + 4 + 1 + 2 + MargineInode, nil
		})
		if err := installa(t, radiceDiProva(t), src, ris); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("non si misura", func(t *testing.T) {
		conAggancio(t, &spazioLibero, func(string) (uint64, uint64, error) { return 0, 0, syscall.EIO })
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		radice := radiceDiProva(t)
		if err := installa(t, radice, src, ris); err == nil {
			t.Fatal("atteso un errore")
		}
		releasesVuota(t, radice)
	})
}

func TestInstallaDiscoPienoAMeta(t *testing.T) {
	chiamate := 0
	conAggancio(t, &scriviBlocco, func(f *os.File, b []byte) (int, error) {
		chiamate++
		if chiamate == 2 {
			return 0, syscall.ENOSPC
		}
		return f.Write(b)
	})
	src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
	radice := radiceDiProva(t)
	err := installa(t, radice, src, ris)
	if !errors.Is(err, syscall.ENOSPC) {
		t.Fatalf("atteso ENOSPC, avuto %v", err)
	}
	releasesVuota(t, radice)
}

func TestInstallaSorgenteERisultato(t *testing.T) {
	t.Run("sorgente collegamento simbolico", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(src, link); err != nil {
			t.Fatal(err)
		}
		radice := radiceDiProva(t)
		rifiutoCon(t, installa(t, radice, link+"/", ris), "collegamento simbolico")
		releasesVuota(t, radice)
	})
	t.Run("risultato incoerente", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		ris.Manifest.Versione = "1.4.0"
		radice := radiceDiProva(t)
		if err := installa(t, radice, src, ris); err == nil {
			t.Fatal("atteso un errore")
		}
		releasesVuota(t, radice)
	})
	t.Run("releases manca", func(t *testing.T) {
		src, ris := pacchettoVerificato(t, "1.3.0", fileDiBase)
		radice := t.TempDir()
		if err := installa(t, radice, src, ris); err == nil {
			t.Fatal("atteso un errore: releases la crea l'installazione del sistema")
		}
	})
}
