package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"aead.dev/minisign"
	"golang.org/x/crypto/blake2b"
	"golang.org/x/crypto/scrypt"
	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Le chiavi dei test sono FINTE: si generano a ogni corsa e stanno solo in cartelle di t.TempDir().

const passwordFinta = "cavallo giusto batteria graffetta"

// cifraLeggera cifra la privata nel formato di minisign (scrypt, BLAKE2b, lo stesso file che scrive EncryptKey) ma con
// i parametri di scrypt più bassi che minisign accetta, così i test non usano 1 GiB di memoria a ogni chiave.
// DecryptKey la legge come una chiave vera.
func cifraLeggera(password string, k minisign.PrivateKey) ([]byte, error) {
	testo, err := k.MarshalText()
	if err != nil {
		return nil, err
	}
	righe := strings.Split(strings.TrimSpace(string(testo)), "\n")
	blob, err := base64.StdEncoding.DecodeString(righe[len(righe)-1])
	if err != nil {
		return nil, err
	}
	alg := binary.LittleEndian.Uint16(blob)
	chiaro := blob[54:126]            // key id e chiave
	const ops, mem = 1 << 15, 1 << 20 // scrypt N=1024, r=8, p=1
	var sale [32]byte
	if _, err := rand.Read(sale[:]); err != nil {
		return nil, err
	}
	flusso, err := scrypt.Key([]byte(password), sale[:], 1024, 8, 1, 104)
	if err != nil {
		return nil, err
	}
	msg := binary.LittleEndian.AppendUint16(nil, alg)
	msg = append(msg, chiaro...)
	etichetta := blake2b.Sum256(msg)
	cifrato := append(bytes.Clone(chiaro), etichetta[:]...)
	for i := range cifrato {
		cifrato[i] ^= flusso[i]
	}
	out := make([]byte, 54, 158)
	binary.LittleEndian.PutUint16(out[0:], alg)
	binary.LittleEndian.PutUint16(out[2:], 0x6353) // «Sc», scrypt
	binary.LittleEndian.PutUint16(out[4:], 0x3242) // «B2», BLAKE2b
	copy(out[6:38], sale[:])
	binary.LittleEndian.PutUint64(out[38:], ops)
	binary.LittleEndian.PutUint64(out[46:], mem)
	out = append(out, cifrato...)
	commento := "untrusted comment: minisign encrypted secret key\n"
	if alg == minisign.SLHDSA {
		commento = "untrusted comment: minisign2 encrypted secret key\n"
	}
	return []byte(commento + base64.StdEncoding.EncodeToString(out) + "\n"), nil
}

// agganci mette gli agganci dei test: password date in coda, controllo «rimovibile» che passa, cifratura leggera, ora
// fissa. Rimette gli originali alla fine.
func agganci(t *testing.T, password ...string) {
	t.Helper()
	origPw, origRim, origCifra, origAdesso, origDopo := leggiPassword, controllaRimovibile, cifraChiave, adesso, dopoScrittura
	origPrima, origStdout := primaDellaCopia, stdoutÈUnTerminale
	t.Cleanup(func() {
		leggiPassword, controllaRimovibile, cifraChiave, adesso, dopoScrittura = origPw, origRim, origCifra, origAdesso, origDopo
		primaDellaCopia, stdoutÈUnTerminale = origPrima, origStdout
	})
	stdoutÈUnTerminale = func() bool { return true }
	coda := password
	leggiPassword = func(string, io.Writer) ([]byte, error) {
		if len(coda) == 0 {
			return nil, errNienteTerminale
		}
		p := coda[0]
		coda = coda[1:]
		return []byte(p), nil
	}
	controllaRimovibile = func(string) error { return nil }
	cifraChiave = cifraLeggera
	adesso = func() time.Time { return time.Date(2026, 12, 18, 10, 30, 0, 123, time.FixedZone("CET", 3600)) }
}

// lancia esegue il comando con gli argomenti e dà uscita, stdout e stderr.
func lancia(argomenti ...string) (int, string, string) {
	var out, e bytes.Buffer
	codice := esegui(argomenti, &out, &e)
	return codice, out.String(), e.String()
}

// chiaveSuDisco crea con chiave-nuova una chiave finta in una cartella temporanea e dà i due file.
func chiaveSuDisco(t *testing.T) (privata, pubblica string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "chiavetta")
	agganci(t, passwordFinta, passwordFinta)
	if c, _, e := lancia("chiave-nuova", "-out", dir); c != 0 {
		t.Fatalf("chiave-nuova: uscita %d, %s", c, e)
	}
	return filepath.Join(dir, NomePrivata), filepath.Join(dir, NomePubblica)
}

func scrivi(t *testing.T, nome, testo string, permessi os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(nome), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nome, []byte(testo), permessi); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(nome, permessi); err != nil {
		t.Fatal(err)
	}
}

// preparata è una cartella preparata finta: un eseguibile e due file normali, uno in una sottocartella.
func preparata(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "preparata")
	scrivi(t, filepath.Join(dir, "bin", "gestrip"), "binario finto\n", 0o755)
	scrivi(t, filepath.Join(dir, "LEGGIMI.txt"), "ciao\n", 0o644)
	scrivi(t, filepath.Join(dir, "doc", "manuale.pdf"), "pdf finto", 0o600)
	return dir
}

func sha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func leggiPub(t *testing.T, nome string) minisign.PublicKey {
	t.Helper()
	p, err := minisign.PublicKeyFromFile(nome)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// --- chiave-nuova ---

func TestChiaveNuovaScriveFileMinisignCifrati(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gestrip-firma")
	agganci(t, passwordFinta, passwordFinta)
	c, out, e := lancia("chiave-nuova", "-out", dir)
	if c != 0 {
		t.Fatalf("uscita %d, stderr %q", c, e)
	}
	testoPriv, err := os.ReadFile(filepath.Join(dir, NomePrivata))
	if err != nil {
		t.Fatal(err)
	}
	if !minisign.IsEncrypted(testoPriv) || !strings.HasPrefix(string(testoPriv), "untrusted comment: minisign encrypted secret key\n") {
		t.Fatalf("la privata non è una chiave minisign cifrata: %q", testoPriv)
	}
	if _, err := minisign.DecryptKey("altra", testoPriv); err == nil {
		t.Fatal("la privata si apre con un'altra password")
	}
	priv, err := minisign.DecryptKey(passwordFinta, testoPriv)
	if err != nil {
		t.Fatal(err)
	}
	pub := leggiPub(t, filepath.Join(dir, NomePubblica))
	if priv.Algorithm() != minisign.EdDSA || pub.Algorithm() != minisign.EdDSA || !priv.Public().(minisign.PublicKey).Equal(pub) {
		t.Fatal("coppia non Ed25519 o non corrispondente")
	}
	for _, f := range []struct {
		nome     string
		permessi os.FileMode
	}{{NomePrivata, 0o600}, {NomePubblica, 0o644}} {
		fi, err := os.Stat(filepath.Join(dir, f.nome))
		if err != nil || fi.Mode().Perm() != f.permessi {
			t.Errorf("%s: permessi %v, attesi %v", f.nome, fi.Mode().Perm(), f.permessi)
		}
	}
	// Stampa per la copia su carta: key id, chiave pubblica e privata cifrata, uguali ai file scritti.
	for _, atteso := range []string{fmt.Sprintf("Key id: %016X", pub.ID()), string(testoPriv)} {
		if !strings.Contains(out, atteso) {
			t.Errorf("stdout senza %q:\n%s", atteso, out)
		}
	}
	testoPub, _ := os.ReadFile(filepath.Join(dir, NomePubblica))
	righePub := strings.Split(strings.TrimSpace(string(testoPub)), "\n")
	_, dopo, _ := strings.Cut(out, "Chiave pubblica (andrà nel programma con una slice futura):\n")
	if stampata, _, _ := strings.Cut(dopo, "\n"); len(righePub) != 2 || stampata != righePub[1] ||
		righePub[0] != fmt.Sprintf("untrusted comment: minisign public key %016X", pub.ID()) {
		t.Errorf("chiave pubblica stampata %q, nel file %q", stampata, testoPub)
	}
	// Solo i due file, nessun temporaneo.
	if voci, _ := os.ReadDir(dir); len(voci) != 2 {
		t.Errorf("nella cartella: %v", voci)
	}
}

func TestChiaveNuovaRifiuti(t *testing.T) {
	t.Run("password diverse", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "k")
		agganci(t, passwordFinta, passwordFinta+"x")
		c, _, e := lancia("chiave-nuova", "-out", dir)
		if c != 1 || !strings.Contains(e, "le due password sono diverse") {
			t.Fatalf("uscita %d, %q", c, e)
		}
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("con le password diverse ha creato la cartella")
		}
	})
	for _, pw := range []string{"", "undici-cara", "àèìòùàèìòù€"} { // 0, 11 e 11 caratteri (più di 12 byte)
		t.Run("password corta "+pw, func(t *testing.T) {
			agganci(t, pw, pw)
			dir := filepath.Join(t.TempDir(), "k")
			c, _, e := lancia("chiave-nuova", "-out", dir)
			if c != 1 || !strings.Contains(e, "la password è troppo corta") || !strings.Contains(e, "almeno 12") {
				t.Fatalf("uscita %d, %q", c, e)
			}
			if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("con la password corta ha creato la cartella")
			}
		})
	}
	t.Run("password di 12 caratteri", func(t *testing.T) {
		agganci(t, "dodici-caràt", "dodici-caràt")
		if c, _, e := lancia("chiave-nuova", "-out", filepath.Join(t.TempDir(), "k")); c != 0 {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("uscita non su un terminale", func(t *testing.T) {
		agganci(t, passwordFinta, passwordFinta)
		stdoutÈUnTerminale = func() bool { return false }
		dir := filepath.Join(t.TempDir(), "k")
		c, out, e := lancia("chiave-nuova", "-out", dir)
		if c != 1 || !strings.Contains(e, "l'uscita non è un terminale") || out != "" {
			t.Fatalf("uscita %d, %q %q", c, out, e)
		}
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("ha creato la cartella")
		}
	})
	t.Run("cifratura che fallisce: niente resta", func(t *testing.T) {
		agganci(t, passwordFinta, passwordFinta)
		cifraChiave = func(string, minisign.PrivateKey) ([]byte, error) { return nil, errors.New("finto") }
		base := t.TempDir()
		if c, _, _ := lancia("chiave-nuova", "-out", filepath.Join(base, "k")); c != 1 {
			t.Fatal("doveva fallire")
		}
		if voci, _ := os.ReadDir(base); len(voci) != 0 {
			t.Fatalf("è rimasto: %v", voci)
		}
	})
	t.Run("niente terminale", func(t *testing.T) {
		agganci(t) // nessuna password: l'aggancio risponde come il programma senza terminale
		c, _, e := lancia("chiave-nuova", "-out", filepath.Join(t.TempDir(), "k"))
		if c != 1 || !strings.Contains(e, "la password si scrive solo dal terminale") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	for _, nome := range []string{NomePrivata, NomePubblica} {
		t.Run(nome+" esiste già", func(t *testing.T) {
			dir := t.TempDir()
			scrivi(t, filepath.Join(dir, nome), "vecchia", 0o600)
			agganci(t, passwordFinta, passwordFinta)
			c, _, e := lancia("chiave-nuova", "-out", dir)
			if c != 1 || !strings.Contains(e, "esiste già: non sovrascrivo mai una chiave") {
				t.Fatalf("uscita %d, %q", c, e)
			}
			if b, _ := os.ReadFile(filepath.Join(dir, nome)); string(b) != "vecchia" {
				t.Fatal("ha toccato il file che c'era")
			}
			voci, _ := os.ReadDir(dir)
			if len(voci) != 1 {
				t.Fatalf("ha scritto altri file: %v", voci)
			}
		})
	}
	t.Run("dentro un repo git", func(t *testing.T) {
		repo := t.TempDir()
		if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		sotto := filepath.Join(repo, "a", "b")
		if err := os.MkdirAll(sotto, 0o755); err != nil {
			t.Fatal(err)
		}
		agganci(t, passwordFinta, passwordFinta)
		c, _, e := lancia("chiave-nuova", "-out", filepath.Join(sotto, "k"))
		if c != 1 || !strings.Contains(e, "sta dentro il repo git "+repo) {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("dentro un repo git con .git file (worktree)", func(t *testing.T) {
		repo := t.TempDir()
		scrivi(t, filepath.Join(repo, ".git"), "gitdir: /altrove\n", 0o644)
		agganci(t, passwordFinta, passwordFinta)
		if c, _, e := lancia("chiave-nuova", "-out", repo); c != 1 || !strings.Contains(e, "repo git") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("non rimovibile", func(t *testing.T) {
		agganci(t, passwordFinta, passwordFinta)
		controllaRimovibile = func(string) error { return errors.New("la cartella sta sul disco nvme0n1, che non è rimovibile") }
		dir := filepath.Join(t.TempDir(), "k")
		c, _, e := lancia("chiave-nuova", "-out", dir)
		if c != 1 || !strings.Contains(e, "non è rimovibile") {
			t.Fatalf("uscita %d, %q", c, e)
		}
		if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("ha creato la cartella")
		}
	})
	t.Run("cartella genitore che non c'è", func(t *testing.T) {
		agganci(t, passwordFinta, passwordFinta)
		c, _, e := lancia("chiave-nuova", "-out", filepath.Join(t.TempDir(), "non", "c'è"))
		if c != 1 || !strings.Contains(e, "la chiavetta è inserita e montata?") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("uso", func(t *testing.T) {
		agganci(t)
		for _, args := range [][]string{{"chiave-nuova"}, {"chiave-nuova", "-out", "x", "y"}, {"chiave-nuova", "-z"}, {}, {"boh"}} {
			if c, _, _ := lancia(args...); c != 2 {
				t.Errorf("%q: uscita %d", args, c)
			}
		}
	})
}

// Il controllo «rimovibile» vero su un sysfs finto: partizione, disco, LUKS sopra una partizione, disco fisso, RAID,
// removable mancante, file system senza disco.
func TestRimovibileSuSysfsFinto(t *testing.T) {
	sys := t.TempDir()
	disp := filepath.Join(sys, "devices")
	crea := func(percorso string, file map[string]string) {
		t.Helper()
		for n, v := range file {
			scrivi(t, filepath.Join(percorso, n), v, 0o644)
		}
		if err := os.MkdirAll(percorso, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	collega := func(majmin, verso string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(sys, "dev", "block"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(verso, filepath.Join(sys, "dev", "block", majmin)); err != nil {
			t.Fatal(err)
		}
	}
	sdb := filepath.Join(disp, "usb1", "block", "sdb")
	crea(sdb, map[string]string{"removable": "1\n"})
	crea(filepath.Join(sdb, "sdb1"), map[string]string{"partition": "1\n"})
	collega("8:16", sdb)
	collega("8:17", filepath.Join(sdb, "sdb1"))
	nvme := filepath.Join(disp, "pci", "block", "nvme0n1")
	crea(nvme, map[string]string{"removable": "0\n"})
	crea(filepath.Join(nvme, "nvme0n1p2"), map[string]string{"partition": "2\n"})
	collega("259:2", filepath.Join(nvme, "nvme0n1p2"))
	dm := filepath.Join(disp, "virtual", "block", "dm-0")
	crea(filepath.Join(dm, "slaves"), nil)
	if err := os.Symlink(filepath.Join(sdb, "sdb1"), filepath.Join(dm, "slaves", "sdb1")); err != nil {
		t.Fatal(err)
	}
	collega("253:0", dm)
	md := filepath.Join(disp, "virtual", "block", "md0")
	crea(filepath.Join(md, "slaves"), nil)
	for _, s := range []string{"sdb1", "nvme0n1p2"} {
		_ = os.Symlink(filepath.Join(sdb, s), filepath.Join(md, "slaves", s))
	}
	crea(filepath.Join(md, "slaves", "x"), nil)
	collega("9:0", md)
	strano := filepath.Join(disp, "x", "block", "zz0")
	crea(strano, nil)
	collega("7:0", strano)

	casi := []struct {
		maj, min uint32
		errore   string
	}{
		{8, 17, ""},  // partizione di una chiavetta
		{8, 16, ""},  // chiavetta senza partizioni
		{253, 0, ""}, // LUKS sopra la partizione della chiavetta
		{259, 2, "sta sul disco nvme0n1, che non è rimovibile"},
		{9, 0, "md0 sta su più dispositivi"},
		{7, 0, "zz0 non dice se è rimovibile"},
		{0, 45, "non sta direttamente su un disco"},
		{8, 99, "dispositivo 8:99 sconosciuto"},
	}
	for _, c := range casi {
		err := rimovibileDispositivo(sys, c.maj, c.min)
		switch {
		case c.errore == "" && err != nil:
			t.Errorf("%d:%d: %v", c.maj, c.min, err)
		case c.errore != "" && (err == nil || !strings.Contains(err.Error(), c.errore)):
			t.Errorf("%d:%d: errore %v, atteso %q", c.maj, c.min, err, c.errore)
		}
	}
	// Sul sistema vero una cartella dei test non sta su una chiavetta: il controllo vero la rifiuta.
	if err := rimovibile("/sys", t.TempDir()); err == nil {
		t.Error("una cartella temporanea dei test risulta su un dispositivo rimovibile")
	}
}

// --- crea ---

func TestCreaManifestByteperByte(t *testing.T) {
	privata, pubblica := chiaveSuDisco(t)
	agganci(t, passwordFinta)
	da := preparata(t)
	out := filepath.Join(t.TempDir(), "pacchetto-1.3.0")
	c, stdout, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", privata, "-out", out)
	if c != 0 {
		t.Fatalf("uscita %d, %q", c, e)
	}
	atteso := `{
  "formato": 1,
  "versione": "1.3.0",
  "canale": "stabile",
  "creato": "2026-12-18T09:30:00Z",
  "file": [
    {
      "percorso": "LEGGIMI.txt",
      "dimensione": 5,
      "sha256": "` + sha("ciao\n") + `",
      "eseguibile": false
    },
    {
      "percorso": "bin/gestrip",
      "dimensione": 14,
      "sha256": "` + sha("binario finto\n") + `",
      "eseguibile": true
    },
    {
      "percorso": "doc/manuale.pdf",
      "dimensione": 9,
      "sha256": "` + sha("pdf finto") + `",
      "eseguibile": false
    }
  ]
}
`
	man, err := os.ReadFile(filepath.Join(out, pacchetto.NomeManifest))
	if err != nil {
		t.Fatal(err)
	}
	if string(man) != atteso {
		t.Fatalf("manifest:\n%s\natteso:\n%s", man, atteso)
	}
	// Firma Ed25519 prehashed con il commento fidato esatto.
	s, err := minisign.SignatureFromFile(filepath.Join(out, pacchetto.NomeFirma))
	if err != nil {
		t.Fatal(err)
	}
	pub := leggiPub(t, pubblica)
	if s.Algorithm != minisign.HashEdDSA || s.TrustedComment != "gestrip 1.3.0 stabile" || s.KeyID != pub.ID() {
		t.Fatalf("firma: algoritmo %X, commento %q, key id %X", s.Algorithm, s.TrustedComment, s.KeyID)
	}
	// La verifica della 208 accetta, con un'altra chiave rifiuta.
	if _, err := pacchetto.Verifica(out, []minisign.PublicKey{pub}, "1.2.0"); err != nil {
		t.Fatalf("verifica 208: %v", err)
	}
	altra, _, _ := minisign.GenerateEdDSAKey(rand.Reader)
	if _, err := pacchetto.Verifica(out, []minisign.PublicKey{altra}, "1.2.0"); err == nil || !strings.Contains(err.Error(), "chiave che il programma non conosce") {
		t.Fatalf("con un'altra chiave: %v", err)
	}
	// Permessi nel pacchetto e niente temporanei rimasti.
	for p, perm := range map[string]os.FileMode{"bin/gestrip": 0o755, "LEGGIMI.txt": 0o644, "doc/manuale.pdf": 0o644} {
		fi, err := os.Stat(filepath.Join(out, p))
		if err != nil || fi.Mode().Perm() != perm {
			t.Errorf("%s: permessi %v, attesi %v", p, fi.Mode().Perm(), perm)
		}
	}
	voci, _ := os.ReadDir(filepath.Dir(out))
	if len(voci) != 1 {
		t.Errorf("accanto al pacchetto: %v", voci)
	}
	if !strings.Contains(stdout, "Pacchetto 1.3.0 (canale stabile)") || !strings.Contains(stdout, "3 file") {
		t.Errorf("stdout %q", stdout)
	}
	// E il comando verifica.
	if c, o, e := lancia("verifica", "-chiave-pubblica", pubblica, "-versione-programma", "1.2.0", out); c != 0 || !strings.Contains(o, "Pacchetto 1.3.0, canale stabile, 3 file") {
		t.Fatalf("verifica: %d %q %q", c, o, e)
	}
}

func TestCreaBetaEStabile(t *testing.T) {
	privata, pubblica := chiaveSuDisco(t)
	for _, c := range []struct{ versione, canale, programma string }{
		{"1.3.0-beta.2", "beta", "1.3.0-beta.1"},
		{"1.3.0", "stabile", "1.3.0-beta.2"},
		{"0.0.0", "stabile", "0.0.0-beta.9"},
	} {
		agganci(t, passwordFinta)
		out := filepath.Join(t.TempDir(), "p")
		if code, _, e := lancia("crea", "-versione", c.versione, "-da", preparata(t), "-chiave", privata, "-out", out); code != 0 {
			t.Fatalf("%s: uscita %d, %q", c.versione, code, e)
		}
		s, err := minisign.SignatureFromFile(filepath.Join(out, pacchetto.NomeFirma))
		if err != nil || s.TrustedComment != "gestrip "+c.versione+" "+c.canale {
			t.Fatalf("%s: commento %q, %v", c.versione, s.TrustedComment, err)
		}
		r, err := pacchetto.Verifica(out, []minisign.PublicKey{leggiPub(t, pubblica)}, c.programma)
		if err != nil || r.Manifest.Canale != c.canale {
			t.Fatalf("%s: %v %+v", c.versione, err, r.Manifest)
		}
		// La stessa versione del programma si rifiuta (la verifica è quella della 208).
		if code, _, e := lancia("verifica", "-chiave-pubblica", pubblica, "-versione-programma", c.versione, out); code != 1 ||
			!strings.Contains(e, "pacchetto: pacchetto rifiutato: il programma è già questa versione") {
			t.Fatalf("stessa versione: %d %q", code, e)
		}
	}
}

func TestCreaRifiuti(t *testing.T) {
	privata, _ := chiaveSuDisco(t)
	prova := func(t *testing.T, da string, password, versione, atteso string, preparaOut func(string)) {
		t.Helper()
		if password == "" {
			agganci(t) // il rifiuto arriva prima di chiedere la password
		} else {
			agganci(t, password)
		}
		base := t.TempDir()
		out := filepath.Join(base, "p")
		if preparaOut != nil {
			preparaOut(out)
		}
		prima, _ := os.ReadDir(base)
		c, _, e := lancia("crea", "-versione", versione, "-da", da, "-chiave", privata, "-out", out)
		if c != 1 || !strings.Contains(e, atteso) || !strings.HasPrefix(e, "pacchetto: ") {
			t.Fatalf("uscita %d, stderr %q, atteso %q", c, e, atteso)
		}
		dopo, _ := os.ReadDir(base)
		if len(dopo) != len(prima) {
			t.Fatalf("sono rimasti temporanei: %v", dopo)
		}
	}
	t.Run("collegamento simbolico", func(t *testing.T) {
		da := preparata(t)
		if err := os.Symlink("LEGGIMI.txt", filepath.Join(da, "doc", "link")); err != nil {
			t.Fatal(err)
		}
		prova(t, da, "", "1.3.0", `collegamento simbolico nella cartella preparata: "doc/link"`, nil)
	})
	t.Run("FIFO", func(t *testing.T) {
		da := preparata(t)
		if err := syscall.Mkfifo(filepath.Join(da, "tubo"), 0o644); err != nil {
			t.Fatal(err)
		}
		prova(t, da, "", "1.3.0", `file speciale (dispositivo, FIFO o socket) nella cartella preparata: "tubo"`, nil)
	})
	t.Run("cartella vuota", func(t *testing.T) {
		da := preparata(t)
		if err := os.MkdirAll(filepath.Join(da, "vuota", "anche"), 0o755); err != nil {
			t.Fatal(err)
		}
		prova(t, da, "", "1.3.0", `cartella vuota nella cartella preparata: "vuota`, nil)
	})
	t.Run("nessun file", func(t *testing.T) {
		prova(t, t.TempDir(), "", "1.3.0", "la cartella preparata non contiene nessun file", nil)
	})
	for _, n := range []string{"manifest.json", "Manifest.JSON.minisig"} {
		t.Run("nome riservato "+n, func(t *testing.T) {
			da := preparata(t)
			scrivi(t, filepath.Join(da, n), "{}", 0o644)
			prova(t, da, "", "1.3.0", "è il nome del manifest o della firma", nil)
		})
	}
	// I nomi che la 208 non accetta li rifiuta la riverifica, con il messaggio della 208.
	for nome, motivo := range map[string]string{
		"con spazio.txt":  "caratteri non ammessi",
		".nascosto":       "un nome non può cominciare con un punto o un trattino",
		"doc/-trattino":   "un nome non può cominciare con un punto o un trattino",
		"accentè.txt":     "caratteri non ammessi",
		"a\nb":            "caratteri non ammessi",
		"LEGGIMI.TXT":     "differisce solo per maiuscole e minuscole",
		"bin/manifest.ok": "", // accettato: controllo che il caso buono passi davvero
	} {
		t.Run("nome "+nome, func(t *testing.T) {
			da := preparata(t)
			scrivi(t, filepath.Join(da, filepath.FromSlash(nome)), "x", 0o644)
			if motivo == "" {
				agganci(t, passwordFinta)
				if c, _, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", privata, "-out", filepath.Join(t.TempDir(), "p")); c != 0 {
					t.Fatalf("uscita %d, %q", c, e)
				}
				return
			}
			prova(t, da, passwordFinta, "1.3.0", "il pacchetto creato non passa la verifica, non l'ho tenuto: percorso non accettato nel manifest", nil)
			prova(t, da, passwordFinta, "1.3.0", motivo, nil)
		})
	}
	t.Run("out esistente", func(t *testing.T) {
		prova(t, preparata(t), "", "1.3.0", "esiste già: il pacchetto si scrive in una cartella nuova",
			func(out string) { _ = os.Mkdir(out, 0o755) })
	})
	t.Run("out è un collegamento rotto", func(t *testing.T) {
		prova(t, preparata(t), "", "1.3.0", "esiste già", func(out string) { _ = os.Symlink("/non/c'è", out) })
	})
	t.Run("password sbagliata", func(t *testing.T) {
		prova(t, preparata(t), "sbagliata", "1.3.0", "password sbagliata o file rovinato", nil)
	})
	t.Run("niente terminale", func(t *testing.T) {
		agganci(t)
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", privata, "-out", filepath.Join(t.TempDir(), "p"))
		if c != 1 || !strings.Contains(e, "la password si scrive solo dal terminale") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("versione non valida", func(t *testing.T) {
		for _, v := range []string{"v1.3.0", "1.3", "1.3.0-rc.1", "sviluppo"} {
			prova(t, preparata(t), "", v, "non è valida", nil)
		}
	})
	t.Run("versione più piccola", func(t *testing.T) {
		prova(t, preparata(t), "", "0.0.0-beta.1", "è la più piccola possibile", nil)
	})
	t.Run("chiave dentro la cartella preparata", func(t *testing.T) {
		da := preparata(t)
		k, _ := os.ReadFile(privata)
		scrivi(t, filepath.Join(da, "minisign.key"), string(k), 0o600)
		agganci(t, passwordFinta)
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", filepath.Join(da, "minisign.key"), "-out", filepath.Join(t.TempDir(), "p"))
		if c != 1 || !strings.Contains(e, "sta dentro la cartella preparata") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("chiave collegata fisicamente nella cartella preparata", func(t *testing.T) {
		da := preparata(t)
		if err := os.Link(privata, filepath.Join(da, "copia")); err != nil {
			t.Skip("collegamenti fisici non disponibili:", err)
		}
		prova(t, da, "", "1.3.0", `"copia" è la chiave privata`, nil)
	})
	t.Run("out dentro la cartella preparata attraverso un collegamento", func(t *testing.T) {
		da := preparata(t)
		via := filepath.Join(t.TempDir(), "via")
		if err := os.Symlink(da, via); err != nil {
			t.Fatal(err)
		}
		agganci(t)
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", privata, "-out", filepath.Join(via, "p"))
		if c != 1 || !strings.Contains(e, "non può stare dentro la cartella preparata") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("cartella di out che non c'è", func(t *testing.T) {
		agganci(t)
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", privata, "-out", filepath.Join(t.TempDir(), "no", "p"))
		if c != 1 || !strings.Contains(e, "non c'è") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("chiave dentro un repo git", func(t *testing.T) {
		repo := t.TempDir()
		if err := os.Mkdir(filepath.Join(repo, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		k, _ := os.ReadFile(privata)
		scrivi(t, filepath.Join(repo, "chiavi", "minisign.key"), string(k), 0o600)
		agganci(t)
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", filepath.Join(repo, "chiavi", "minisign.key"), "-out", filepath.Join(t.TempDir(), "p"))
		if c != 1 || !strings.Contains(e, "sta dentro il repo git "+repo) {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("file scambiato fra l'elenco e la copia", func(t *testing.T) {
		agganci(t)
		primaDellaCopia = func(sorgente string) {
			nuovo := filepath.Join(sorgente, "LEGGIMI.nuovo")
			scrivi(t, nuovo, "ciao\n", 0o644)
			if err := os.Rename(nuovo, filepath.Join(sorgente, "LEGGIMI.txt")); err != nil {
				t.Fatal(err)
			}
		}
		base := t.TempDir()
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", privata, "-out", filepath.Join(base, "p"))
		if c != 1 || !strings.Contains(e, `"LEGGIMI.txt" è cambiato mentre creavo il pacchetto`) {
			t.Fatalf("uscita %d, %q", c, e)
		}
		if voci, _ := os.ReadDir(base); len(voci) != 0 {
			t.Fatalf("è rimasto: %v", voci)
		}
	})
	t.Run("out comparsa vuota durante la scrittura", func(t *testing.T) {
		agganci(t, passwordFinta)
		base := t.TempDir()
		out := filepath.Join(base, "p")
		dopoScrittura = func(string) {
			if err := os.Mkdir(out, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", privata, "-out", out)
		if c != 1 || !strings.Contains(e, "è comparsa mentre creavo il pacchetto: non la sostituisco") {
			t.Fatalf("uscita %d, %q", c, e)
		}
		if voci, err := os.ReadDir(out); err != nil || len(voci) != 0 {
			t.Fatalf("la cartella comparsa è stata toccata: %v %v", voci, err)
		}
		if voci, _ := os.ReadDir(base); len(voci) != 1 {
			t.Fatalf("accanto: %v", voci)
		}
	})
	t.Run("out dentro la cartella preparata", func(t *testing.T) {
		da := preparata(t)
		agganci(t, passwordFinta)
		c, _, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", privata, "-out", filepath.Join(da, "p"))
		if c != 1 || !strings.Contains(e, "non può stare dentro la cartella preparata") {
			t.Fatalf("uscita %d, %q", c, e)
		}
	})
	t.Run("uso", func(t *testing.T) {
		agganci(t)
		for _, args := range [][]string{
			{"crea"},
			{"crea", "-versione", "1.3.0", "-da", "d", "-chiave", "k"},
			{"crea", "-versione", "1.3.0", "-da", "d", "-chiave", "k", "-out", "o", "extra"},
		} {
			if c, _, _ := lancia(args...); c != 2 {
				t.Errorf("%q: uscita %d", args, c)
			}
		}
	})
}

// Il programma e llama-server devono essere eseguibili (slice 266, D-262): il rifiuto arriva prima della password e non lascia niente.
// Gli altri file non si guardano, e llama-server può non esserci.
func TestCreaProgrammiEseguibili(t *testing.T) {
	privata, pubblica := chiaveSuDisco(t)
	permessi := func(t *testing.T, nome string, p os.FileMode) {
		t.Helper()
		if err := os.Chmod(nome, p); err != nil {
			t.Fatal(err)
		}
	}
	for nome, c := range map[string]struct {
		prepara, durante func(t *testing.T, da string)
		rifiuto          string // %s è la cartella preparata; vuoto: il pacchetto si crea
	}{
		"senza bin/gestrip": {prepara: func(t *testing.T, da string) {
			if err := os.Rename(filepath.Join(da, "bin"), filepath.Join(da, "programmi")); err != nil {
				t.Fatal(err)
			}
		}, rifiuto: `manca "bin/gestrip" nella cartella preparata: è il programma, mettilo in "%s/bin/gestrip"`},
		"bin/gestrip senza x": {prepara: func(t *testing.T, da string) { permessi(t, filepath.Join(da, "bin", "gestrip"), 0o644) },
			rifiuto: `"bin/gestrip" non è eseguibile: rendilo tale con chmod +x "%s/bin/gestrip"`},
		"llama-server senza x": {prepara: func(t *testing.T, da string) { scrivi(t, filepath.Join(da, "llama-server"), "x", 0o644) },
			rifiuto: `"llama-server" non è eseguibile: rendilo tale con chmod +x "%s/llama-server"`},
		"llama-server senza x in una sottocartella": {prepara: func(t *testing.T, da string) {
			scrivi(t, filepath.Join(da, "ai", "bin", "llama-server"), "x", 0o600)
		}, rifiuto: `"ai/bin/llama-server" non è eseguibile: rendilo tale con chmod +x "%s/ai/bin/llama-server"`},
		"x tolto fra l'elenco e la copia": {durante: func(t *testing.T, da string) { permessi(t, filepath.Join(da, "bin", "gestrip"), 0o600) },
			rifiuto: `"bin/gestrip" non è eseguibile: rendilo tale con chmod +x "%s/bin/gestrip"`},
		"x messo fra l'elenco e la copia": {prepara: func(t *testing.T, da string) { permessi(t, filepath.Join(da, "bin", "gestrip"), 0o644) },
			durante: func(t *testing.T, da string) { permessi(t, filepath.Join(da, "bin", "gestrip"), 0o755) }},
		"senza llama-server":      {},
		"x solo per il gruppo":    {prepara: func(t *testing.T, da string) { permessi(t, filepath.Join(da, "bin", "gestrip"), 0o654) }},
		"llama-server eseguibile": {prepara: func(t *testing.T, da string) { scrivi(t, filepath.Join(da, "ai", "llama-server"), "x", 0o755) }},
		"librerie e altri senza x": {prepara: func(t *testing.T, da string) {
			for _, n := range []string{"ai/libggml.so", "ai/llama-server.txt", "ai/Llama-Server", "llama-server-note", "altro/gestrip"} {
				scrivi(t, filepath.Join(da, filepath.FromSlash(n)), "x", 0o644)
			}
		}},
	} {
		t.Run(nome, func(t *testing.T) {
			da := preparata(t)
			if c.prepara != nil {
				c.prepara(t, da)
			}
			agganci(t, passwordFinta)
			chiesta, risposta := 0, leggiPassword
			leggiPassword = func(d string, w io.Writer) ([]byte, error) { chiesta++; return risposta(d, w) }
			if c.durante != nil {
				primaDellaCopia = func(string) { c.durante(t, da) }
			}
			base := t.TempDir()
			out := filepath.Join(base, "p")
			codice, _, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", privata, "-out", out)
			if c.rifiuto == "" {
				if codice != 0 || chiesta != 1 {
					t.Fatalf("uscita %d, password chiesta %d volte, %q", codice, chiesta, e)
				}
				if _, err := pacchetto.Verifica(out, []minisign.PublicKey{leggiPub(t, pubblica)}, "1.2.0"); err != nil {
					t.Fatal(err)
				}
				return
			}
			if atteso := "pacchetto: " + fmt.Sprintf(c.rifiuto, da) + "\n"; codice != 1 || e != atteso {
				t.Errorf("uscita %d, %q, atteso %q", codice, e, atteso)
			}
			if chiesta != 0 {
				t.Error("password chiesta")
			}
			if voci, err := os.ReadDir(base); err != nil || len(voci) != 0 {
				t.Errorf("è rimasto: %v %v", voci, err)
			}
		})
	}
}

// Chiavi che non vanno: non cifrata, SLH-DSA (di minisign 2.0, anche con la password giusta), file che non è una chiave.
func TestCreaChiaviNonAccettate(t *testing.T) {
	dir := t.TempDir()
	_, edPriv, _ := minisign.GenerateEdDSAKey(rand.Reader)
	chiara, _ := edPriv.MarshalText()
	_, slhPriv, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	slh, err := cifraLeggera(passwordFinta, slhPriv)
	if err != nil {
		t.Fatal(err)
	}
	for nome, c := range map[string]struct{ testo, atteso string }{
		"chiara":  {string(chiara), "non è una chiave privata minisign cifrata"},
		"slhdsa":  {string(slh), "non è una chiave Ed25519"},
		"spazzat": {"ciao\n", "non è una chiave privata minisign cifrata"},
		"grande":  {strings.Repeat("A", LimiteFileChiave+1), "troppo grande"},
	} {
		f := filepath.Join(dir, nome)
		scrivi(t, f, c.testo, 0o600)
		agganci(t, passwordFinta)
		code, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", f, "-out", filepath.Join(t.TempDir(), "p"))
		if code != 1 || !strings.Contains(e, c.atteso) {
			t.Errorf("%s: uscita %d, %q", nome, code, e)
		}
	}
	// Verifica con una chiave pubblica SLH-DSA: rifiutata prima di guardare il pacchetto.
	slhPub := slhPriv.Public().(minisign.PublicKey)
	testo, _ := slhPub.MarshalText()
	scrivi(t, filepath.Join(dir, "slh.pub"), string(testo), 0o644)
	if c, _, e := lancia("verifica", "-chiave-pubblica", filepath.Join(dir, "slh.pub"), "-versione-programma", "1.0.0", dir); c != 1 || !strings.Contains(e, "non è una chiave Ed25519") {
		t.Errorf("verifica con SLH-DSA: %d %q", c, e)
	}
}

// La chiave privata (in chiaro e cifrata) non compare in nessun file del pacchetto, né nella cartella temporanea
// mentre si scrive, né in altri file accanto.
func TestCreaLaPrivataNonFiniscePerNiente(t *testing.T) {
	privata, _ := chiaveSuDisco(t)
	testoCifrato, err := os.ReadFile(privata)
	if err != nil {
		t.Fatal(err)
	}
	priv, err := minisign.DecryptKey(passwordFinta, testoCifrato)
	if err != nil {
		t.Fatal(err)
	}
	chiaro, _ := priv.MarshalText()
	blob, _ := base64.StdEncoding.DecodeString(strings.Split(strings.TrimSpace(string(chiaro)), "\n")[1])
	cifratoBlob, _ := base64.StdEncoding.DecodeString(strings.Split(strings.TrimSpace(string(testoCifrato)), "\n")[1])
	segreti := map[string][]byte{
		"chiave Ed25519 (64 byte)":   blob[62:126],
		"seme Ed25519 (32 byte)":     blob[62:94],
		"privata cifrata (testo)":    bytes.TrimSpace(testoCifrato[bytes.IndexByte(testoCifrato, '\n')+1:]),
		"privata cifrata (byte)":     cifratoBlob[54:],
		"privata in chiaro (base64)": []byte(base64.StdEncoding.EncodeToString(blob)[60:]),
		"password":                   []byte(passwordFinta),
	}
	cerca := func(t *testing.T, radice string) int {
		t.Helper()
		n := 0
		err := filepath.WalkDir(radice, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			n++
			for nome, s := range segreti {
				if bytes.Contains(b, s) {
					t.Errorf("%s contiene %s", p, nome)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	agganci(t, passwordFinta)
	spia := t.TempDir() // la cartella dei temporanei del sistema: nemmeno lì
	t.Setenv("TMPDIR", spia)
	base := t.TempDir()
	out := filepath.Join(base, "p")
	guardata := false
	dopoScrittura = func(tmp string) {
		guardata = true
		if filepath.Dir(tmp) != base || !strings.HasPrefix(filepath.Base(tmp), ".p.tmp-") {
			t.Errorf("temporanea fuori posto: %s", tmp)
		}
		if n := cerca(t, tmp); n != 5 { // 3 file, manifest e firma
			t.Errorf("nella temporanea %d file", n)
		}
	}
	if c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", privata, "-out", out); c != 0 {
		t.Fatalf("uscita %d, %q", c, e)
	}
	if !guardata {
		t.Fatal("aggancio dopoScrittura non chiamato")
	}
	cerca(t, base)
	if n := cerca(t, spia); n != 0 {
		t.Errorf("%d file nella cartella dei temporanei del sistema", n)
	}
}

// Compatibilità con il minisign classico, sui vettori di prova di aead.dev/minisign (fatti con il programma C
// minisign 2.0, letti dalla cache dei moduli: nessuna chiave, nemmeno di prova, nel repo): la chiave cifrata di
// minisign si apre, e la firma prehashed fatta qui è byte per byte quella di «minisign -S» sullo stesso messaggio con
// lo stesso commento fidato. La chiave SLH-DSA di minisign 2.0 si rifiuta.
func TestCompatibileConMinisignClassico(t *testing.T) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", "aead.dev/minisign").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	dati := filepath.Join(strings.TrimSpace(string(out)), "internal", "testdata")
	const pw = "correct horse battery staple"
	priv, err := leggiPrivata(filepath.Join(dati, "minisign.key"), []byte(pw), io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	pub := leggiPub(t, filepath.Join(dati, "minisign.pub"))
	if !priv.Public().(minisign.PublicKey).Equal(pub) {
		t.Fatal("la chiave di minisign non corrisponde alla sua pubblica")
	}
	msg, err := os.ReadFile(filepath.Join(dati, "message.txt"))
	if err != nil {
		t.Fatal(err)
	}
	attesa, err := os.ReadFile(filepath.Join(dati, "message.txt.upstream-ed.minisig"))
	if err != nil {
		t.Fatal(err)
	}
	// Ed25519 di minisign 2.0 (Zig) firma con un rumore casuale: i byte della firma cambiano a ogni firma. Si
	// confrontano quindi algoritmo, key id e commenti, e le due firme si verificano con la stessa chiave.
	firma := firmaPrehashed(priv, msg, "timestamp:1614549543\tfile:message.txt", "signature from minisign secret key")
	var nostra, loro minisign.Signature
	if err := nostra.UnmarshalText(firma); err != nil {
		t.Fatal(err)
	}
	if err := loro.UnmarshalText(attesa); err != nil {
		t.Fatal(err)
	}
	if loro.Algorithm != minisign.HashEdDSA || nostra.Algorithm != loro.Algorithm || nostra.KeyID != loro.KeyID ||
		nostra.TrustedComment != loro.TrustedComment || nostra.UntrustedComment != loro.UntrustedComment {
		t.Fatalf("firma diversa nella forma da quella di minisign:\n%s\nattesa:\n%s", firma, attesa)
	}
	if !minisign.Verify(pub, msg, firma) || !minisign.Verify(pub, msg, attesa) {
		t.Fatal("le firme non si verificano con la chiave pubblica di minisign")
	}
	if ricodificata, _ := nostra.MarshalText(); !bytes.Equal(ricodificata, firma) {
		t.Fatal("la firma non è nella forma canonica che la 208 vuole")
	}
	if righe := func(b []byte) []int {
		var n []int
		for _, r := range bytes.Split(b, []byte("\n")) {
			n = append(n, len(r))
		}
		return n
	}; fmt.Sprint(righe(firma)) != fmt.Sprint(righe(attesa)) {
		t.Fatalf("righe di lunghezza diversa: %v contro %v", righe(firma), righe(attesa))
	}
	if _, err := leggiPrivata(filepath.Join(dati, "minisign2.key"), []byte(pw), io.Discard); err == nil || !strings.Contains(err.Error(), "non è una chiave Ed25519") {
		t.Fatalf("chiave SLH-DSA di minisign 2.0: %v", err)
	}
	if _, err := leggiPrivata(filepath.Join(dati, "minisign.key"), []byte("sbagliata"), io.Discard); err == nil || !strings.Contains(err.Error(), "password sbagliata") {
		t.Fatalf("password sbagliata: %v", err)
	}
}

func TestVerificaUso(t *testing.T) {
	for _, args := range [][]string{
		{"verifica"},
		{"verifica", "-chiave-pubblica", "k", "-versione-programma", "1.0.0"},
		{"verifica", "-chiave-pubblica", "k", "-versione-programma", "1.0.0", "a", "b"},
		{"verifica", "-versione-programma", "1.0.0", "a"},
		{"verifica", "a", "-chiave-pubblica", "k", "-versione-programma", "1.0.0"},
	} {
		if c, _, _ := lancia(args...); c != 2 {
			t.Errorf("%q: uscita %d", args, c)
		}
	}
	if c, _, e := lancia("verifica", "-chiave-pubblica", filepath.Join(t.TempDir(), "no"), "-versione-programma", "1.0.0", "x"); c != 1 || !strings.Contains(e, "non riesco ad aprire la chiave pubblica") {
		t.Errorf("chiave che non c'è: %d %q", c, e)
	}
}

// Con umask 077 le cartelle del pacchetto restano 0755 e i file 0644/0755.
func TestCreaPermessiConUmaskStretta(t *testing.T) {
	privata, _ := chiaveSuDisco(t)
	vecchia := unix.Umask(0o077)
	t.Cleanup(func() { unix.Umask(vecchia) })
	agganci(t, passwordFinta)
	da := preparata(t)
	scrivi(t, filepath.Join(da, "a", "b", "c.txt"), "x", 0o644)
	out := filepath.Join(t.TempDir(), "p")
	if c, _, e := lancia("crea", "-versione", "1.3.0", "-da", da, "-chiave", privata, "-out", out); c != 0 {
		t.Fatalf("uscita %d, %q", c, e)
	}
	attesi := map[string]os.FileMode{".": 0o755, "a": 0o755, "a/b": 0o755, "bin": 0o755, "doc": 0o755,
		"a/b/c.txt": 0o644, "bin/gestrip": 0o755, "LEGGIMI.txt": 0o644, "doc/manuale.pdf": 0o644,
		pacchetto.NomeManifest: 0o644, pacchetto.NomeFirma: 0o644}
	for p, perm := range attesi {
		fi, err := os.Stat(filepath.Join(out, p))
		if err != nil || fi.Mode().Perm() != perm {
			t.Errorf("%s: %v, attesi %v (%v)", p, fi.Mode().Perm(), perm, err)
		}
	}
}

// La chiave fuori da una chiavetta: avviso chiaro, non rifiuto, prima della password.
func TestCreaChiaveNonSuChiavetta(t *testing.T) {
	privata, _ := chiaveSuDisco(t)
	agganci(t, passwordFinta)
	var chiesto string
	controllaRimovibile = func(d string) error { chiesto = d; return errors.New("disco nvme0n1, che non è rimovibile") }
	c, _, e := lancia("crea", "-versione", "1.3.0", "-da", preparata(t), "-chiave", privata, "-out", filepath.Join(t.TempDir(), "p"))
	if c != 0 || !strings.Contains(e, "ATTENZIONE: la chiave privata non sembra su una chiavetta (disco nvme0n1") {
		t.Fatalf("uscita %d, %q", c, e)
	}
	if chiesto != filepath.Dir(privata) {
		t.Errorf("controllo fatto su %q, atteso %q", chiesto, filepath.Dir(privata))
	}
}

// Guardia del build tag (D-213): nei sorgenti del binario normale nessuno assegna controllaRimovibile (a parte la
// sua dichiarazione) e nessuno legge variabili d'ambiente; il file del tag non c'è.
func TestBinarioNormaleSenzaModiDiSpegnereIlControllo(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", `{{.Dir}}{{range .GoFiles}} {{.}}{{end}}`, ".").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	campi := strings.Fields(string(out))
	dir, file := campi[0], campi[1:]
	if len(file) < 5 || slices.Contains(file, "prova_pacchettotest.go") {
		t.Fatalf("file del binario normale: %v", file)
	}
	insieme := token.NewFileSet()
	for _, f := range file {
		af, err := parser.ParseFile(insieme, filepath.Join(dir, f), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(af, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == "controllaRimovibile" {
						t.Errorf("%s: assegna controllaRimovibile", insieme.Position(x.Pos()))
					}
				}
			case *ast.SelectorExpr:
				if pk, ok := x.X.(*ast.Ident); ok && (pk.Name == "os" || pk.Name == "syscall" || pk.Name == "unix") &&
					slices.Contains([]string{"Getenv", "LookupEnv", "Environ", "ExpandEnv", "Expand"}, x.Sel.Name) {
					t.Errorf("%s: legge l'ambiente (%s.%s)", insieme.Position(x.Pos()), pk.Name, x.Sel.Name)
				}
			}
			return true
		})
	}
	tag, err := os.ReadFile(filepath.Join(dir, "prova_pacchettotest.go"))
	if err != nil || !strings.HasPrefix(string(tag), "//go:build pacchettotest\n") {
		t.Fatalf("prova_pacchettotest.go deve cominciare con il build tag: %v", err)
	}
}
