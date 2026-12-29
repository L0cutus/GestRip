package pacchetto

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"aead.dev/minisign"
)

// chiaveFinta è la chiave FINTA solo per i test: si genera in memoria a ogni corsa (Ed25519, come vuole D-209) e
// non finisce mai su disco. GenerateKey di minisign v0.4.0 fa chiavi SLH-DSA: per Ed25519 serve GenerateEdDSAKey.
type chiaveFinta struct {
	pub  minisign.PublicKey
	priv minisign.PrivateKey
}

func nuovaChiaveFinta(t *testing.T) chiaveFinta {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return chiaveFinta{pub, priv}
}

// firmaPrehashed è la firma di default di minisign (HashEdDSA, BLAKE2b-512 del messaggio).
func (k chiaveFinta) firmaPrehashed(t *testing.T, messaggio []byte, commento string) []byte {
	t.Helper()
	r := minisign.NewReader(bytes.NewReader(messaggio))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	return r.SignWithComments(k.priv, commento, "firma di prova")
}

// fileDiProva è un file del pacchetto di prova.
type fileDiProva struct {
	percorso   string
	contenuto  string
	eseguibile bool
}

var fileDiBase = []fileDiProva{
	{"bin/gestrip", "programma finto", true},
	{"bin/llama-server", "altro programma finto", true},
	{"LEGGIMI.txt", "testo", false},
	{"lib/a/b/vuoto.dat", "", false},
}

// manifestDi costruisce il manifest dei file dati.
func manifestDi(versione, canale string, file []fileDiProva) Manifest {
	m := Manifest{Formato: 1, Versione: versione, Canale: canale, Creato: "2026-12-17T10:00:00Z"}
	for _, f := range file {
		s := sha256.Sum256([]byte(f.contenuto))
		m.File = append(m.File, VoceFile{Percorso: f.percorso, Dimensione: int64(len(f.contenuto)),
			SHA256: hex.EncodeToString(s[:]), Eseguibile: f.eseguibile})
	}
	return m
}

// pacchettoDiProva scrive i file e il manifest dato, firmato con la chiave e il commento dati.
type pacchettoDiProva struct {
	cartella string
	byteMan  []byte
}

func scriviPacchetto(t *testing.T, k chiaveFinta, file []fileDiProva, m Manifest, commento string) pacchettoDiProva {
	t.Helper()
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	return scriviPacchettoByte(t, k, file, b, commento)
}

func scriviPacchettoByte(t *testing.T, k chiaveFinta, file []fileDiProva, byteMan []byte, commento string) pacchettoDiProva {
	t.Helper()
	dir := t.TempDir()
	for _, f := range file {
		p := filepath.Join(dir, filepath.FromSlash(f.percorso))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f.contenuto), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	scrivi(t, filepath.Join(dir, NomeManifest), byteMan)
	scrivi(t, filepath.Join(dir, NomeFirma), k.firmaPrehashed(t, byteMan, commento))
	return pacchettoDiProva{dir, byteMan}
}

func scrivi(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// buono è un pacchetto 1.3.0 stabile ben firmato.
func buono(t *testing.T, k chiaveFinta) pacchettoDiProva {
	t.Helper()
	return scriviPacchetto(t, k, fileDiBase, manifestDi("1.3.0", "stabile", fileDiBase), "gestrip 1.3.0 stabile")
}

// rifiuto verifica che err sia un rifiuto con esattamente quel messaggio.
func rifiuto(t *testing.T, err error, atteso string) {
	t.Helper()
	var r *Rifiuto
	if !errors.As(err, &r) {
		t.Fatalf("errore %v (%T), atteso il rifiuto %q", err, err, atteso)
	}
	if err.Error() != atteso {
		t.Fatalf("messaggio\n  %q\natteso\n  %q", err.Error(), atteso)
	}
}

// inventario: OPS-23
// Il pacchetto buono passa e la verifica restituisce le impronte firmate per la 211.
func TestVerificaBuono(t *testing.T) {
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	r, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	if r.Versione.String() != "1.3.0" || r.Manifest.Canale != "stabile" || len(r.Manifest.File) != len(fileDiBase) {
		t.Fatalf("risultato %+v", r)
	}
	// I byte verificati di manifest e firma, per chi li conserva con la versione (slice 261).
	if !bytes.Equal(r.ByteManifest, p.byteMan) || !bytes.Equal(r.ByteFirma, leggi(t, p.cartella, NomeFirma)) {
		t.Errorf("byte consegnati diversi da quelli del pacchetto: %q %q", r.ByteManifest, r.ByteFirma)
	}
	atteso := manifestDi("1.3.0", "stabile", fileDiBase)
	for i, f := range r.Manifest.File {
		if f != atteso.File[i] {
			t.Errorf("file %d: %+v, atteso %+v", i, f, atteso.File[i])
		}
	}
	// Una seconda chiave fidata, che non c'entra, non disturba.
	altra := nuovaChiaveFinta(t)
	if _, err := verificaT(t, p.cartella, []minisign.PublicKey{altra.pub, k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
}

// Le chiavi del programma oggi sono vuote: ogni pacchetto si rifiuta con il messaggio fisso.
func TestChiaviVuote(t *testing.T) {
	if len(chiaviFidate) != 0 {
		t.Fatal("chiaviFidate non è vuota: la chiave vera entra con una slice futura (D-201)")
	}
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	for _, chiavi := range [][]minisign.PublicKey{nil, {}, chiaviFidate} {
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "nessuna chiave di firma nel programma: aggiornamenti disattivati")
	}
	_, err := VerificaConChiaviDelProgramma(p.cartella, "1.2.0")
	rifiuto(t, err, "nessuna chiave di firma nel programma: aggiornamenti disattivati")
	// Viene prima di tutto: anche su una cartella che non c'è.
	_, err = verificaT(t, filepath.Join(t.TempDir(), "non-cè"), nil, "sviluppo")
	rifiuto(t, err, "nessuna chiave di firma nel programma: aggiornamenti disattivati")
}

// Versione del programma: sviluppo, stessa, più vecchia, non valida; beta e stabile della stessa versione.
func TestVersioneCorrente(t *testing.T) {
	k := nuovaChiaveFinta(t)
	chiavi := []minisign.PublicKey{k.pub}
	stabile := buono(t, k)
	beta := scriviPacchetto(t, k, fileDiBase, manifestDi("1.3.0-beta.2", "beta", fileDiBase), "gestrip 1.3.0-beta.2 beta")
	casi := []struct {
		pacchetto pacchettoDiProva
		corrente  string
		atteso    string // vuoto: buono
	}{
		{stabile, "sviluppo", "programma di sviluppo: niente aggiornamenti"},
		{stabile, "1.3.0", "il programma è già questa versione (1.3.0)"},
		{stabile, "1.4.0", "il pacchetto 1.3.0 è più vecchio del programma 1.4.0: non si torna indietro"},
		{stabile, "1.3.1-beta.1", "il pacchetto 1.3.0 è più vecchio del programma 1.3.1-beta.1: non si torna indietro"},
		{stabile, "v1.2.0", "la versione del programma «v1.2.0» non è valida: niente aggiornamenti"},
		{stabile, "", "la versione del programma «» non è valida: niente aggiornamenti"},
		{stabile, "1.3.0-beta.2", ""}, // beta → stabile della stessa versione: avanti
		{stabile, "1.2.9", ""},
		{beta, "1.3.0", "il pacchetto 1.3.0-beta.2 è più vecchio del programma 1.3.0: non si torna indietro"}, // stabile → beta
		{beta, "1.3.0-beta.2", "il programma è già questa versione (1.3.0-beta.2)"},
		{beta, "1.3.0-beta.10", "il pacchetto 1.3.0-beta.2 è più vecchio del programma 1.3.0-beta.10: non si torna indietro"},
		{beta, "1.3.0-beta.1", ""},
		{beta, "1.2.0", ""},
	}
	// Programma di sviluppo e versione del programma non valida si rifiutano subito dopo le chiavi, prima di guardare
	// la cartella: anche se non c'è.
	nonCè := filepath.Join(t.TempDir(), "non-cè")
	_, err := verificaT(t, nonCè, chiavi, "sviluppo")
	rifiuto(t, err, "programma di sviluppo: niente aggiornamenti")
	_, err = verificaT(t, nonCè, chiavi, "1.2")
	rifiuto(t, err, "la versione del programma «1.2» non è valida: niente aggiornamenti")
	_, err = verificaT(t, nonCè, chiavi, "1.2.0\x1b[2J")
	rifiuto(t, err, `la versione del programma «1.2.0\x1b[2J» non è valida: niente aggiornamenti`)
	for _, c := range casi {
		_, err := verificaT(t, c.pacchetto.cartella, chiavi, c.corrente)
		if c.atteso == "" {
			if err != nil {
				t.Errorf("programma %q: %v", c.corrente, err)
			}
			continue
		}
		t.Run(c.corrente, func(t *testing.T) { rifiuto(t, err, c.atteso) })
	}
}

// inventario: OPS-23
// Firma: valida con un'altra chiave, legacy, altro algoritmo, key id falsificato, forma non canonica, byte cambiato,
// firme scambiate fra due manifest firmati, manifest e firma mancanti o sbagliati.
func TestFirma(t *testing.T) {
	k := nuovaChiaveFinta(t)
	chiavi := []minisign.PublicKey{k.pub}
	const nonValida = "firma non valida: manifest.json o la sua firma sono stati cambiati"

	t.Run("chiave sconosciuta", func(t *testing.T) {
		altra := nuovaChiaveFinta(t)
		p := buono(t, altra)
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, fmt.Sprintf("firma fatta con una chiave che il programma non conosce (key id %016X)", altra.pub.ID()))
	})
	t.Run("key id falsificato", func(t *testing.T) {
		altra := nuovaChiaveFinta(t)
		p := buono(t, altra)
		var s minisign.Signature
		if err := s.UnmarshalText(leggi(t, p.cartella, NomeFirma)); err != nil {
			t.Fatal(err)
		}
		s.KeyID = k.pub.ID()
		scriviFirma(t, p.cartella, s)
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, nonValida)
	})
	t.Run("legacy", func(t *testing.T) {
		p := buono(t, k)
		scrivi(t, filepath.Join(p.cartella, NomeFirma), minisign.SignWithComments(k.priv, p.byteMan, "gestrip 1.3.0 stabile", "x"))
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "firma nel formato vecchio di minisign (non prehashed): non si accetta")
	})
	t.Run("altro algoritmo", func(t *testing.T) {
		p := buono(t, k)
		// Una firma SLH-DSA (minisign 2.0) con byte qualsiasi: si rifiuta per l'algoritmo, prima di verificarla.
		s := minisign.Signature{Algorithm: minisign.SLHDSA, KeyID: k.pub.ID(), TrustedComment: "gestrip 1.3.0 stabile",
			UntrustedComment: "x", Signature: make([]byte, 7856)}
		scriviFirma(t, p.cartella, s)
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "firma con un algoritmo diverso da Ed25519 prehashed: non si accetta")
	})
	t.Run("forma non canonica", func(t *testing.T) {
		for nome, cambia := range map[string]func([]byte) []byte{
			"CRLF":          func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n")) },
			"riga in più":   func(b []byte) []byte { return append(b, "altro\n"...) },
			"senza a capo":  func(b []byte) []byte { return bytes.TrimSuffix(b, []byte("\n")) },
			"vuota":         func([]byte) []byte { return nil },
			"non una firma": func([]byte) []byte { return []byte("ciao\n") },
			"base64 a pezzi": func(b []byte) []byte {
				r := bytes.SplitN(b, []byte("\n"), 3)
				return bytes.Join([][]byte{r[0], r[1][:20], r[1][20:], r[2]}, []byte("\n"))
			},
		} {
			t.Run(nome, func(t *testing.T) {
				p := buono(t, k)
				f := filepath.Join(p.cartella, NomeFirma)
				scrivi(t, f, cambia(leggi(t, p.cartella, NomeFirma)))
				_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
				rifiuto(t, err, "manifest.json.minisig non è una firma minisign nella forma attesa")
			})
		}
	})
	t.Run("un byte cambiato", func(t *testing.T) {
		p := buono(t, k)
		b := bytes.Replace(p.byteMan, []byte(`"1.3.0"`), []byte(`"1.4.0"`), 1)
		scrivi(t, filepath.Join(p.cartella, NomeManifest), b)
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, nonValida)
		// Anche uno spazio in più alla fine.
		p = buono(t, k)
		scrivi(t, filepath.Join(p.cartella, NomeManifest), append(p.byteMan, ' '))
		_, err = verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, nonValida)
	})
	t.Run("commento fidato cambiato", func(t *testing.T) {
		p := buono(t, k)
		var s minisign.Signature
		if err := s.UnmarshalText(leggi(t, p.cartella, NomeFirma)); err != nil {
			t.Fatal(err)
		}
		s.TrustedComment = "gestrip 1.4.0 stabile"
		scriviFirma(t, p.cartella, s)
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, nonValida)
	})
	t.Run("firme scambiate", func(t *testing.T) {
		a := buono(t, k)
		b := scriviPacchetto(t, k, fileDiBase, manifestDi("1.4.0", "stabile", fileDiBase), "gestrip 1.4.0 stabile")
		scrivi(t, filepath.Join(a.cartella, NomeFirma), leggi(t, b.cartella, NomeFirma))
		_, err := verificaT(t, a.cartella, chiavi, "1.2.0")
		rifiuto(t, err, nonValida)
	})
	t.Run("mancanti", func(t *testing.T) {
		p := buono(t, k)
		toglie(t, filepath.Join(p.cartella, NomeFirma))
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "manca manifest.json.minisig nella cartella del pacchetto")
		toglie(t, filepath.Join(p.cartella, NomeManifest))
		_, err = verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "manca manifest.json nella cartella del pacchetto")
	})
	t.Run("collegamento o cartella", func(t *testing.T) {
		p := buono(t, k)
		vero := filepath.Join(t.TempDir(), "vero")
		scrivi(t, vero, p.byteMan)
		toglie(t, filepath.Join(p.cartella, NomeManifest))
		if err := os.Symlink(vero, filepath.Join(p.cartella, NomeManifest)); err != nil {
			t.Fatal(err)
		}
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "manifest.json non è un file normale (collegamento, cartella o altro)")
		p = buono(t, k)
		toglie(t, filepath.Join(p.cartella, NomeFirma))
		if err := os.Mkdir(filepath.Join(p.cartella, NomeFirma), 0o755); err != nil {
			t.Fatal(err)
		}
		_, err = verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "manifest.json.minisig non è un file normale (collegamento, cartella o altro)")
	})
	t.Run("troppo grandi", func(t *testing.T) {
		p := buono(t, k)
		grande := append(bytes.Clone(p.byteMan), bytes.Repeat([]byte(" "), LimiteManifest-len(p.byteMan)+1)...)
		scrivi(t, filepath.Join(p.cartella, NomeManifest), grande)
		_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "manifest.json è più grande di 1048576 byte")
		// Al limite esatto si legge (e la firma, fatta sui byte originali, non torna).
		scrivi(t, filepath.Join(p.cartella, NomeManifest), grande[:LimiteManifest])
		_, err = verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, nonValida)
		p = buono(t, k)
		scrivi(t, filepath.Join(p.cartella, NomeFirma), bytes.Repeat([]byte("a"), LimiteFirma+1))
		_, err = verificaT(t, p.cartella, chiavi, "1.2.0")
		rifiuto(t, err, "manifest.json.minisig è più grande di 16384 byte")
	})
	t.Run("cartella", func(t *testing.T) {
		_, err := verificaT(t, filepath.Join(t.TempDir(), "non-cè"), chiavi, "1.2.0")
		rifiuto(t, err, "la cartella del pacchetto non c'è o non si legge")
		p := buono(t, k)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(p.cartella, link); err != nil {
			t.Fatal(err)
		}
		_, err = verificaT(t, link, chiavi, "1.2.0")
		rifiuto(t, err, "la cartella del pacchetto è un collegamento simbolico: indica la cartella vera")
		_, err = verificaT(t, filepath.Join(p.cartella, "LEGGIMI.txt"), chiavi, "1.2.0")
		rifiuto(t, err, "la cartella del pacchetto non è una cartella")
	})
}

// Il commento fidato deve essere esattamente «gestrip <versione> <canale>» del manifest.
func TestCommentoFidato(t *testing.T) {
	k := nuovaChiaveFinta(t)
	m := manifestDi("1.3.0", "stabile", fileDiBase)
	for _, commento := range []string{
		"gestrip 1.4.0 stabile", "gestrip 1.3.0 beta", "gestrip 1.3.0", "gestrip 1.3.0 stabile ", " gestrip 1.3.0 stabile",
		"timestamp:1765965600", "gestrip 1.3.0 stabile timestamp:1", "Gestrip 1.3.0 stabile", "gestrip  1.3.0 stabile", "",
	} {
		p := scriviPacchetto(t, k, fileDiBase, m, commento)
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, "il commento fidato della firma non corrisponde al manifest: deve essere «gestrip 1.3.0 stabile»")
	}
}

// JSON stretto: un solo oggetto, nessun campo sconosciuto, ripetuto o con le maiuscole diverse, niente dopo.
func TestManifestJSON(t *testing.T) {
	k := nuovaChiaveFinta(t)
	const nonValido = "manifest.json non è nel formato atteso (un solo oggetto JSON, nessun campo sconosciuto o ripetuto, niente dopo)"
	buono, err := json.Marshal(manifestDi("1.3.0", "stabile", fileDiBase))
	if err != nil {
		t.Fatal(err)
	}
	casi := map[string]string{
		"campo sconosciuto":       strings.Replace(string(buono), `{"formato":1`, `{"formato":1,"extra":true`, 1),
		"campo sconosciuto file":  strings.Replace(string(buono), `"eseguibile":true`, `"eseguibile":true,"modo":493`, 1),
		"dati dopo":               string(buono) + `{}`,
		"testo dopo":              string(buono) + "x",
		"due oggetti":             string(buono) + "\n" + string(buono),
		"campo ripetuto":          strings.Replace(string(buono), `{"formato":1`, `{"formato":1,"formato":1`, 1),
		"maiuscole":               strings.Replace(string(buono), `"versione"`, `"Versione"`, 1),
		"null":                    "null",
		"array":                   "[" + string(buono) + "]",
		"vuoto":                   "",
		"troncato":                string(buono[:len(buono)-1]),
		"dimensione con decimali": strings.Replace(string(buono), `"dimensione":15`, `"dimensione":15.0`, 1),
		"dimensione come testo":   strings.Replace(string(buono), `"dimensione":15`, `"dimensione":"15"`, 1),
		"UTF-8 non valido":        strings.Replace(string(buono), `"stabile"`, "\"st\xffabile\"", 1),
	}
	for nome, testo := range casi {
		t.Run(nome, func(t *testing.T) {
			if testo == string(buono) {
				t.Fatal("il caso non cambia il manifest")
			}
			p := scriviPacchettoByte(t, k, fileDiBase, []byte(testo), "gestrip 1.3.0 stabile")
			_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
			rifiuto(t, err, nonValido)
		})
	}
	// Spazi e a capo intorno all'oggetto vanno bene.
	p := scriviPacchettoByte(t, k, fileDiBase, append(append([]byte("\n "), buono...), "\n"...), "gestrip 1.3.0 stabile")
	if _, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
}

// I campi del manifest: formato, versione, canale, data, elenco vuoto.
func TestManifestCampi(t *testing.T) {
	k := nuovaChiaveFinta(t)
	casi := []struct {
		nome     string
		cambia   func(*Manifest)
		commento string
		atteso   string
	}{
		{"formato 2", func(m *Manifest) { m.Formato = 2 }, "", "formato del manifest 2 sconosciuto: questo programma conosce solo il formato 1"},
		{"formato 0", func(m *Manifest) { m.Formato = 0 }, "", "formato del manifest 0 sconosciuto: questo programma conosce solo il formato 1"},
		{"creato vuoto", func(m *Manifest) { m.Creato = "" }, "", "la data di creazione del manifest non è nel formato RFC 3339"},
		{"creato sbagliato", func(m *Manifest) { m.Creato = "17/12/2026" }, "", "la data di creazione del manifest non è nel formato RFC 3339"},
		{"versione cattiva", func(m *Manifest) { m.Versione = "v1.3.0" }, "gestrip v1.3.0 stabile", "la versione del pacchetto «v1.3.0» non è valida"},
		{"canale strano", func(m *Manifest) { m.Canale = "notturno" }, "gestrip 1.3.0 notturno", "il canale «notturno» non esiste: stabile o beta"},
		{"beta su stabile", func(m *Manifest) { m.Versione = "1.3.0-beta.1" }, "gestrip 1.3.0-beta.1 stabile", "la versione 1.3.0-beta.1 sta sul canale «beta», il manifest dice «stabile»"},
		{"stabile su beta", func(m *Manifest) { m.Canale = "beta" }, "gestrip 1.3.0 beta", "la versione 1.3.0 sta sul canale «stabile», il manifest dice «beta»"},
		{"nessun file", func(m *Manifest) { m.File = []VoceFile{} }, "", "il manifest non elenca nessun file"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			m := manifestDi("1.3.0", "stabile", fileDiBase)
			c.cambia(&m)
			commento := c.commento
			if commento == "" {
				commento = "gestrip 1.3.0 stabile"
			}
			p := scriviPacchetto(t, k, fileDiBase, m, commento)
			_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
			rifiuto(t, err, c.atteso)
		})
	}
	// Una data con fuso diverso da Z va bene.
	m := manifestDi("1.3.0", "stabile", fileDiBase)
	m.Creato = "2026-12-17T11:00:00+01:00"
	p := scriviPacchetto(t, k, fileDiBase, m, "gestrip 1.3.0 stabile")
	if _, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
}

// Percorsi cattivi, uno per tipo, e impronte scritte male.
func TestPercorsi(t *testing.T) {
	k := nuovaChiaveFinta(t)
	casi := []struct {
		percorsi []string
		atteso   string
	}{
		{[]string{""}, `percorso non accettato nel manifest: "": è vuoto`},
		{[]string{"/bin/gestrip"}, `percorso non accettato nel manifest: "/bin/gestrip": è assoluto`},
		{[]string{"../fuori"}, `percorso non accettato nel manifest: "../fuori": contiene «..»`},
		{[]string{"bin/../x"}, `percorso non accettato nel manifest: "bin/../x": contiene «..»`},
		{[]string{"bin//x"}, `percorso non accettato nel manifest: "bin//x": non è in forma pulita`},
		{[]string{"./x"}, `percorso non accettato nel manifest: "./x": non è in forma pulita`},
		{[]string{"bin/"}, `percorso non accettato nel manifest: "bin/": non è in forma pulita`},
		{[]string{"bin/."}, `percorso non accettato nel manifest: "bin/.": non è in forma pulita`},
		{[]string{"a b"}, `percorso non accettato nel manifest: "a b": caratteri non ammessi (solo lettere e cifre ASCII, punto, trattino, trattino basso e / fra i nomi)`},
		{[]string{`bin\x`}, `percorso non accettato nel manifest: "bin\\x": caratteri non ammessi (solo lettere e cifre ASCII, punto, trattino, trattino basso e / fra i nomi)`},
		{[]string{"città"}, `percorso non accettato nel manifest: "città": caratteri non ammessi (solo lettere e cifre ASCII, punto, trattino, trattino basso e / fra i nomi)`},
		{[]string{"a\nb"}, `percorso non accettato nel manifest: "a\nb": caratteri non ammessi (solo lettere e cifre ASCII, punto, trattino, trattino basso e / fra i nomi)`},
		{[]string{".nascosto"}, `percorso non accettato nel manifest: ".nascosto": un nome non può cominciare con un punto o un trattino`},
		{[]string{"bin/-x"}, `percorso non accettato nel manifest: "bin/-x": un nome non può cominciare con un punto o un trattino`},
		{[]string{strings.Repeat("a", 256)}, fmt.Sprintf(`percorso non accettato nel manifest: %q: un nome è più lungo di 255 byte`, strings.Repeat("a", 256))},
		{[]string{strings.Repeat("a/", 512) + "b"}, fmt.Sprintf(`percorso non accettato nel manifest: %q: è più lungo di 1024 byte`, strings.Repeat("a/", 512)+"…")},
		{[]string{"manifest.json"}, `percorso non accettato nel manifest: "manifest.json": è il nome del manifest o della firma`},
		{[]string{"manifest.json.minisig"}, `percorso non accettato nel manifest: "manifest.json.minisig": è il nome del manifest o della firma`},
		{[]string{"Manifest.JSON.minisig"}, `percorso non accettato nel manifest: "Manifest.JSON.minisig": è il nome del manifest o della firma`},
		{[]string{"bin/x", "bin/x"}, `percorso non accettato nel manifest: "bin/x": compare due volte`},
		{[]string{"bin/x", "BIN/x"}, `percorso non accettato nel manifest: "BIN/x": differisce solo per maiuscole e minuscole da "bin/x"`},
		{[]string{"bin", "bin/x"}, `percorso non accettato nel manifest: "bin/x": sta dentro o sopra "bin"`},
		{[]string{"bin/x", "BIN/y"}, `percorso non accettato nel manifest: "BIN/y": differisce solo per maiuscole e minuscole da "bin/x"`},
		{[]string{"MANIFEST.JSON/x"}, `percorso non accettato nel manifest: "MANIFEST.JSON/x": sta dentro o sopra "manifest.json"`},
		{[]string{"manifest.json/x"}, `percorso non accettato nel manifest: "manifest.json/x": sta dentro o sopra "manifest.json"`},
		{[]string{"Manifest.Json.Minisig/a"}, `percorso non accettato nel manifest: "Manifest.Json.Minisig/a": sta dentro o sopra "manifest.json.minisig"`},
		{[]string{strings.Repeat("é", 1000)}, fmt.Sprintf(`percorso non accettato nel manifest: %q: è più lungo di 1024 byte`, strings.Repeat("é", 512)+"…")},
		{[]string{"Bin/x", "bin"}, `percorso non accettato nel manifest: "bin": sta dentro o sopra "Bin/x"`},
	}
	for _, c := range casi {
		t.Run(c.atteso, func(t *testing.T) {
			var file []fileDiProva
			for _, p := range c.percorsi {
				file = append(file, fileDiProva{percorso: p, contenuto: "x"})
			}
			m := manifestDi("1.3.0", "stabile", file)
			p := scriviPacchetto(t, k, nil, m, "gestrip 1.3.0 stabile")
			_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
			rifiuto(t, err, c.atteso)
		})
	}
	// Il nome lungo esattamente 255 e il percorso di 1024 vanno bene (poi mancano nella cartella).
	lungo := strings.Repeat("a", 255)
	for _, perc := range []string{lungo, strings.Repeat("a/", 511) + "bc"} {
		m := manifestDi("1.3.0", "stabile", []fileDiProva{{percorso: perc, contenuto: "x"}})
		p := scriviPacchetto(t, k, nil, m, "gestrip 1.3.0 stabile")
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, fmt.Sprintf("manca nella cartella del pacchetto: %q", perc))
	}
	for _, sha := range []string{"", strings.Repeat("A", 64), strings.Repeat("a", 63), strings.Repeat("a", 65), strings.Repeat("g", 64)} {
		m := manifestDi("1.3.0", "stabile", fileDiBase)
		m.File[1].SHA256 = sha
		p := scriviPacchetto(t, k, fileDiBase, m, "gestrip 1.3.0 stabile")
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, `impronta SHA-256 di "bin/llama-server" scritta male nel manifest (servono 64 cifre esadecimali minuscole)`)
	}
}

// I tetti ai bordi: si controllano prima di guardare la cartella. Al bordo esatto si passa e il primo errore è il
// file che manca nella cartella (vuota).
func TestTetti(t *testing.T) {
	k := nuovaChiaveFinta(t)
	prova := func(t *testing.T, m Manifest) error {
		t.Helper()
		p := scriviPacchetto(t, k, nil, m, "gestrip 1.3.0 stabile")
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		return err
	}
	tanti := func(n int) Manifest {
		m := manifestDi("1.3.0", "stabile", nil)
		zero := sha256.Sum256(nil)
		for i := range n {
			m.File = append(m.File, VoceFile{Percorso: fmt.Sprintf("f/%05d", i), SHA256: hex.EncodeToString(zero[:])})
		}
		return m
	}
	rifiuto(t, prova(t, tanti(MassimoFile)), `manca nella cartella del pacchetto: "f/00000"`)
	rifiuto(t, prova(t, tanti(MassimoFile+1)), "il manifest elenca 5001 file, il massimo è 5000")

	grandi := func(dimensioni ...int64) Manifest {
		m := tanti(len(dimensioni))
		for i, d := range dimensioni {
			m.File[i].Dimensione = d
		}
		return m
	}
	rifiuto(t, prova(t, grandi(MassimoPerFile)), `manca nella cartella del pacchetto: "f/00000"`)
	rifiuto(t, prova(t, grandi(1, MassimoPerFile+1)), `"f/00001" dichiara 4294967297 byte, il massimo per un file è 4294967296`)
	rifiuto(t, prova(t, grandi(-1)), `"f/00000" dichiara una dimensione negativa`)
	rifiuto(t, prova(t, grandi(MassimoPerFile, MassimoPerFile, MassimoPerFile, MassimoPerFile)), `manca nella cartella del pacchetto: "f/00000"`)
	rifiuto(t, prova(t, grandi(MassimoPerFile, MassimoPerFile, MassimoPerFile, MassimoPerFile, 1)),
		"i file del manifest fanno 17179869185 byte in tutto, il massimo è 17179869184")
}

// L'inventario della cartella deve essere esattamente quello del manifest.
func TestInventario(t *testing.T) {
	k := nuovaChiaveFinta(t)
	chiavi := []minisign.PublicKey{k.pub}
	casi := []struct {
		nome   string
		cambia func(t *testing.T, dir string)
		atteso string
	}{
		{"file in più", func(t *testing.T, dir string) { scrivi(t, filepath.Join(dir, "bin", "estraneo"), nil) },
			`file in più nella cartella del pacchetto: "bin/estraneo"`},
		{"file in più in alto", func(t *testing.T, dir string) { scrivi(t, filepath.Join(dir, "manifest.json.bak"), nil) },
			`file in più nella cartella del pacchetto: "manifest.json.bak"`},
		{"file in meno", func(t *testing.T, dir string) { toglie(t, filepath.Join(dir, "bin", "llama-server")) },
			`manca nella cartella del pacchetto: "bin/llama-server"`},
		{"cartella vuota in più", func(t *testing.T, dir string) { cartella(t, filepath.Join(dir, "lib", "vuota")) },
			`cartella in più nel pacchetto: "lib/vuota"`},
		{"collegamento al posto di un file", func(t *testing.T, dir string) {
			toglie(t, filepath.Join(dir, "LEGGIMI.txt"))
			collega(t, "bin/gestrip", filepath.Join(dir, "LEGGIMI.txt"))
		}, `collegamento simbolico nel pacchetto: "LEGGIMI.txt"`},
		{"collegamento in più", func(t *testing.T, dir string) { collega(t, "/etc/passwd", filepath.Join(dir, "bin", "x")) },
			`collegamento simbolico nel pacchetto: "bin/x"`},
		{"cartella collegata", func(t *testing.T, dir string) {
			altrove := t.TempDir()
			scrivi(t, filepath.Join(altrove, "vuoto.dat"), nil)
			if err := os.RemoveAll(filepath.Join(dir, "lib", "a", "b")); err != nil {
				t.Fatal(err)
			}
			collega(t, altrove, filepath.Join(dir, "lib", "a", "b"))
		}, `collegamento simbolico nel pacchetto: "lib/a/b"`},
		{"FIFO al posto di un file", func(t *testing.T, dir string) {
			toglie(t, filepath.Join(dir, "LEGGIMI.txt"))
			fifo(t, filepath.Join(dir, "LEGGIMI.txt"))
		}, `file non regolare (dispositivo, FIFO o socket) nel pacchetto: "LEGGIMI.txt"`},
		{"cartella al posto di un file", func(t *testing.T, dir string) {
			toglie(t, filepath.Join(dir, "LEGGIMI.txt"))
			cartella(t, filepath.Join(dir, "LEGGIMI.txt"))
		}, `cartella in più nel pacchetto: "LEGGIMI.txt"`},
		{"dimensione sbagliata", func(t *testing.T, dir string) { scrivi(t, filepath.Join(dir, "LEGGIMI.txt"), []byte("testo!")) },
			`dimensione sbagliata per "LEGGIMI.txt": 6 byte invece di 5`},
		{"impronta sbagliata", func(t *testing.T, dir string) { scrivi(t, filepath.Join(dir, "LEGGIMI.txt"), []byte("tasto")) },
			`impronta SHA-256 sbagliata per "LEGGIMI.txt"`},
		{"file vuoto non più vuoto", func(t *testing.T, dir string) {
			scrivi(t, filepath.Join(dir, "lib", "a", "b", "vuoto.dat"), []byte("x"))
		},
			`dimensione sbagliata per "lib/a/b/vuoto.dat": 1 byte invece di 0`},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := buono(t, k)
			c.cambia(t, p.cartella)
			_, err := verificaT(t, p.cartella, chiavi, "1.2.0")
			rifiuto(t, err, c.atteso)
		})
	}
}

// registro avvolge la cartella vera e annota ogni accesso: prova che nessun file del pacchetto, a parte manifest e
// firma, si apre o si elenca prima che firma, manifest, versione, tetti e percorsi siano buoni.
type registro struct {
	vera    cartellaPacchetto
	accessi []string
}

func (r *registro) leggiPiccolo(nome string, limite int64) ([]byte, error) {
	r.accessi = append(r.accessi, "leggi "+nome)
	return r.vera.leggiPiccolo(nome, limite)
}

func (r *registro) scorri(f func(string, os.FileMode) error) error {
	r.accessi = append(r.accessi, "scorri")
	return r.vera.scorri(f)
}

func (r *registro) apri(nome string) (fileAperto, error) {
	r.accessi = append(r.accessi, "apri "+nome)
	return r.vera.apri(nome)
}

func TestNienteLettureSenzaFirmaBuona(t *testing.T) {
	k := nuovaChiaveFinta(t)
	altra := nuovaChiaveFinta(t)
	solo := []string{"apri la cartella", "leggi manifest.json", "leggi manifest.json.minisig"}
	casi := []struct {
		nome     string
		corrente string
		attesi   []string
		prepara  func(t *testing.T) string
	}{
		{"programma di sviluppo", "sviluppo", nil, func(t *testing.T) string { return buono(t, k).cartella }},
		{"versione del programma non valida", "v1.2.0", nil, func(t *testing.T) string { return buono(t, k).cartella }},
		{"firma di un'altra chiave", "1.2.0", solo, func(t *testing.T) string { return buono(t, altra).cartella }},
		{"manifest cambiato", "1.2.0", solo, func(t *testing.T) string {
			p := buono(t, k)
			scrivi(t, filepath.Join(p.cartella, NomeManifest), bytes.Replace(p.byteMan, []byte("1.3.0"), []byte("1.3.1"), 1))
			return p.cartella
		}},
		{"commento sbagliato", "1.2.0", solo, func(t *testing.T) string {
			return scriviPacchetto(t, k, fileDiBase, manifestDi("1.3.0", "stabile", fileDiBase), "gestrip 1.4.0 stabile").cartella
		}},
		{"versione vecchia", "1.2.0", solo, func(t *testing.T) string {
			return scriviPacchetto(t, k, fileDiBase, manifestDi("1.1.0", "stabile", fileDiBase), "gestrip 1.1.0 stabile").cartella
		}},
		{"percorso cattivo", "1.2.0", solo, func(t *testing.T) string {
			f := append([]fileDiProva{{percorso: "../x", contenuto: "x"}}, fileDiBase...)
			return scriviPacchetto(t, k, fileDiBase, manifestDi("1.3.0", "stabile", f), "gestrip 1.3.0 stabile").cartella
		}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dir := c.prepara(t)
			// Un file elencato che si bloccherebbe se qualcuno lo aprisse: al suo posto una FIFO senza scrittore. Cattura
			// un'apertura bloccante fatta fuori dall'interfaccia; la prova vera è il registro degli accessi.
			toglie(t, filepath.Join(dir, "bin", "gestrip"))
			fifo(t, filepath.Join(dir, "bin", "gestrip"))
			r := &registro{}
			fatto := make(chan error, 1)
			go func() {
				_, err := verificaDa(r.apriCartella(t, dir), []minisign.PublicKey{k.pub}, c.corrente)
				fatto <- err
			}()
			select {
			case err := <-fatto:
				var rif *Rifiuto
				if !errors.As(err, &rif) {
					t.Fatalf("errore %v, atteso un rifiuto", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("la verifica si è bloccata: ha aperto la FIFO")
			}
			if fmt.Sprint(r.accessi) != fmt.Sprint(c.attesi) {
				t.Fatalf("accessi %q, attesi solo %q", r.accessi, c.attesi)
			}
		})
	}
	// Con tutto buono l'ordine è: cartella, manifest, firma, inventario, poi i file uno per uno.
	p := buono(t, k)
	r := &registro{}
	if _, err := verificaDa(r.apriCartella(t, p.cartella), []minisign.PublicKey{k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
	attesi := append(append([]string{}, solo...), "scorri", "apri bin/gestrip", "apri bin/llama-server", "apri LEGGIMI.txt", "apri lib/a/b/vuoto.dat")
	if fmt.Sprint(r.accessi) != fmt.Sprint(attesi) {
		t.Fatalf("accessi %q, attesi %q", r.accessi, attesi)
	}
}

// apriCartella è l'apertura della cartella vera, annotata nel registro, per verificaDa.
func (r *registro) apriCartella(t *testing.T, dir string) func() (cartellaPacchetto, func(), error) {
	return func() (cartellaPacchetto, func(), error) {
		r.accessi = append(r.accessi, "apri la cartella")
		vera, chiudi, err := apriCartella(dir)
		if err != nil {
			return nil, nil, err
		}
		r.vera = vera
		t.Cleanup(chiudi)
		return r, func() {}, nil
	}
}

// Un file elencato che non si può leggere non si tocca finché la firma non è buona: con la firma sbagliata il
// rifiuto è per la firma, non per i permessi.
func TestFileIlleggibileNonToccato(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	k := nuovaChiaveFinta(t)
	p := buono(t, nuovaChiaveFinta(t))
	f := filepath.Join(p.cartella, "bin", "gestrip")
	if err := os.Chmod(f, 0); err != nil {
		t.Fatal(err)
	}
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	var r *Rifiuto
	if !errors.As(err, &r) || !strings.HasPrefix(err.Error(), "firma fatta con una chiave") {
		t.Fatalf("errore %v", err)
	}
	// Con la firma buona si arriva al file e il rifiuto lo nomina.
	p = buono(t, k)
	f = filepath.Join(p.cartella, "bin", "gestrip")
	if err := os.Chmod(f, 0); err != nil {
		t.Fatal(err)
	}
	_, err = verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `non riesco a leggere "bin/gestrip" nella cartella del pacchetto`)
}

func leggi(t *testing.T, dir, nome string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, nome))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func scriviFirma(t *testing.T, dir string, s minisign.Signature) {
	t.Helper()
	b, err := s.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	scrivi(t, filepath.Join(dir, NomeFirma), b)
}

func toglie(t *testing.T, p string) {
	t.Helper()
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
}

func cartella(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
}

func collega(t *testing.T, verso, p string) {
	t.Helper()
	if err := os.Symlink(verso, p); err != nil {
		t.Fatal(err)
	}
}

func fifo(t *testing.T, p string) {
	t.Helper()
	if err := syscall.Mkfifo(p, 0o644); err != nil {
		t.Fatal(err)
	}
}

// cresce fa finta che il file, alla sua apertura, avesse la dimensione firmata: è un file che cresce fra il controllo
// della dimensione e la lettura. La lettura si ferma un byte dopo il dovuto e il file si rifiuta.
type cresce struct {
	cartellaPacchetto
	dimensione int64
}

func (c cresce) apri(nome string) (fileAperto, error) {
	a, err := c.cartellaPacchetto.apri(nome)
	a.dimensione = c.dimensione
	return a, err
}

func TestFileCheCresceDuranteLaLettura(t *testing.T) {
	k := nuovaChiaveFinta(t)
	file := []fileDiProva{{percorso: "LEGGIMI.txt", contenuto: "testo"}}
	p := scriviPacchetto(t, k, file, manifestDi("1.3.0", "stabile", file), "gestrip 1.3.0 stabile")
	scrivi(t, filepath.Join(p.cartella, "LEGGIMI.txt"), bytes.Repeat([]byte("x"), 1<<20))
	vera, chiudi, err := apriCartella(p.cartella)
	if err != nil {
		t.Fatal(err)
	}
	defer chiudi()
	_, err = verificaDa(func() (cartellaPacchetto, func(), error) { return cresce{vera, 5}, func() {}, nil },
		[]minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `dimensione sbagliata per "LEGGIMI.txt": 6 byte invece di 5`)
}

// Una cartella-collegamento scritta con la barra finale («/link/») si rifiuta come il collegamento senza barra.
func TestCartellaCollegamentoConBarra(t *testing.T) {
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	link := filepath.Join(t.TempDir(), "link")
	collega(t, p.cartella, link)
	for _, nome := range []string{link + "/", link + "/.", link + "//"} {
		_, err := verificaT(t, nome, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, "la cartella del pacchetto è un collegamento simbolico: indica la cartella vera")
	}
	// La cartella vera con la barra finale va bene.
	if _, err := verificaT(t, p.cartella+"/", []minisign.PublicKey{k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
}

// Le difese fra Lstat e apertura: il file elencato cambia proprio fra i due (aggancio dei test di cartellaOS).
func TestScambioFraLstatEApertura(t *testing.T) {
	k := nuovaChiaveFinta(t)
	prova := func(t *testing.T, scambia func(t *testing.T, p string)) error {
		t.Helper()
		pk := buono(t, k)
		c, chiudi, err := apriCartella(pk.cartella)
		if err != nil {
			t.Fatal(err)
		}
		defer chiudi()
		c.(*cartellaOS).dopoLstat = func(nome string) {
			if nome == "bin/gestrip" {
				scambia(t, filepath.Join(pk.cartella, "bin", "gestrip"))
			}
		}
		fatto := make(chan error, 1)
		go func() {
			_, err := verificaDa(func() (cartellaPacchetto, func(), error) { return c, func() {}, nil },
				[]minisign.PublicKey{k.pub}, "1.2.0")
			fatto <- err
		}()
		select {
		case err := <-fatto:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("la verifica si è bloccata aprendo la FIFO")
		}
		return nil
	}
	t.Run("FIFO senza scrittore", func(t *testing.T) {
		err := prova(t, func(t *testing.T, p string) { toglie(t, p); fifo(t, p) })
		rifiuto(t, err, `"bin/gestrip" è cambiato durante la verifica (non è più un file normale)`)
	})
	t.Run("un altro file normale con lo stesso contenuto", func(t *testing.T) {
		err := prova(t, func(t *testing.T, p string) {
			nuovo := p + ".nuovo"
			scrivi(t, nuovo, []byte("programma finto"))
			if err := os.Rename(nuovo, p); err != nil {
				t.Fatal(err)
			}
		})
		rifiuto(t, err, `"bin/gestrip" è cambiato durante la verifica (non è più un file normale)`)
	})
}

// Il commento fidato si confronta sui byte veri, ma nel messaggio versione e canale escono resi visibili.
func TestCommentoFidatoConCaratteriDiControllo(t *testing.T) {
	k := nuovaChiaveFinta(t)
	m := manifestDi("1.3.0\x1b[31m", "stabile", fileDiBase)
	p := scriviPacchetto(t, k, fileDiBase, m, "gestrip 1.3.0 stabile")
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `il commento fidato della firma non corrisponde al manifest: deve essere «gestrip 1.3.0\x1b[31m stabile»`)
	// Con il commento firmato uguale ai byte veri si passa al controllo della versione.
	p = scriviPacchetto(t, k, fileDiBase, m, "gestrip 1.3.0\x1b[31m stabile")
	_, err = verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `la versione del pacchetto «1.3.0\x1b[31m» non è valida`)
}

// Un file che si accorcia fra l'apertura e la lettura: si legge meno del dovuto e si rifiuta per la dimensione.
func TestFileCheSiAccorciaDuranteLaLettura(t *testing.T) {
	k := nuovaChiaveFinta(t)
	file := []fileDiProva{{percorso: "LEGGIMI.txt", contenuto: "testo"}}
	p := scriviPacchetto(t, k, file, manifestDi("1.3.0", "stabile", file), "gestrip 1.3.0 stabile")
	scrivi(t, filepath.Join(p.cartella, "LEGGIMI.txt"), []byte("test"))
	vera, chiudi, err := apriCartella(p.cartella)
	if err != nil {
		t.Fatal(err)
	}
	defer chiudi()
	_, err = verificaDa(func() (cartellaPacchetto, func(), error) { return cresce{vera, 5}, func() {}, nil },
		[]minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `dimensione sbagliata per "LEGGIMI.txt": 4 byte invece di 5`)
}

// Ogni campo del manifest e delle voci è obbligatorio: assente o null si rifiuta.
func TestCampiObbligatori(t *testing.T) {
	k := nuovaChiaveFinta(t)
	voce := `{"percorso":"LEGGIMI.txt","dimensione":5,"sha256":"%s","eseguibile":false}`
	s := sha256.Sum256([]byte("testo"))
	voce = fmt.Sprintf(voce, hex.EncodeToString(s[:]))
	file := []fileDiProva{{percorso: "LEGGIMI.txt", contenuto: "testo"}}
	senza := func(json, campo string) string {
		i := strings.Index(json, `"`+campo+`":`)
		j := i + len(campo) + 3
		for j < len(json) && json[j] != ',' && json[j] != '}' {
			if json[j] == '[' {
				j = strings.LastIndex(json, "]") + 1
				break
			}
			j++
		}
		if j < len(json) && json[j] == ',' {
			j++
		}
		return strings.Replace(json[:i]+json[j:], ",}", "}", 1)
	}
	man := `{"formato":1,"versione":"1.3.0","canale":"stabile","creato":"2026-12-17T10:00:00Z","file":[` + voce + `]}`
	for _, campo := range []string{"formato", "versione", "canale", "creato", "file"} {
		t.Run(campo, func(t *testing.T) {
			testo := senza(man, campo)
			if strings.Contains(testo, `"`+campo+`"`) {
				t.Fatalf("il campo è rimasto: %s", testo)
			}
			p := scriviPacchettoByte(t, k, file, []byte(testo), "gestrip 1.3.0 stabile")
			_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
			rifiuto(t, err, "nel manifest manca il campo «"+campo+"»")
		})
	}
	for _, campo := range []string{"percorso", "dimensione", "sha256", "eseguibile"} {
		t.Run("voce senza "+campo, func(t *testing.T) {
			testo := strings.Replace(man, voce, senza(voce, campo), 1)
			if strings.Contains(testo, `"`+campo+`"`) {
				t.Fatalf("il campo è rimasto: %s", testo)
			}
			p := scriviPacchettoByte(t, k, file, []byte(testo), "gestrip 1.3.0 stabile")
			_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
			rifiuto(t, err, "nella voce 1 del manifest manca il campo «"+campo+"»")
		})
	}
	t.Run("null", func(t *testing.T) {
		testo := strings.Replace(man, `"eseguibile":false`, `"eseguibile":null`, 1)
		p := scriviPacchettoByte(t, k, file, []byte(testo), "gestrip 1.3.0 stabile")
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, "nella voce 1 del manifest manca il campo «eseguibile»")
		testo = strings.Replace(man, `"formato":1`, `"formato":null`, 1)
		p = scriviPacchettoByte(t, k, file, []byte(testo), "gestrip 1.3.0 stabile")
		_, err = verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, "nel manifest manca il campo «formato»")
	})
	// Il manifest completo passa.
	p := scriviPacchettoByte(t, k, file, []byte(man), "gestrip 1.3.0 stabile")
	if _, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
}

// chiaveConID è una chiave Ed25519 FINTA con il key id dato (il key id è solo un'etichetta nel testo della chiave).
func chiaveConID(t *testing.T, id uint64) minisign.PublicKey {
	t.Helper()
	altra := nuovaChiaveFinta(t)
	testo, err := altra.pub.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	righe := strings.Split(strings.TrimSpace(string(testo)), "\n")
	b, err := base64.StdEncoding.DecodeString(righe[1])
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint64(b[2:10], id)
	var pub minisign.PublicKey
	if err := pub.UnmarshalText([]byte(base64.StdEncoding.EncodeToString(b))); err != nil {
		t.Fatal(err)
	}
	if pub.ID() != id || pub.Equal(altra.pub) {
		t.Fatal("chiave con l'id cambiato non costruita")
	}
	return pub
}

// Due chiavi fidate con lo stesso key id: si provano tutte prima di rifiutare.
func TestChiaviConLoStessoID(t *testing.T) {
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	gemella := chiaveConID(t, k.pub.ID())
	for _, chiavi := range [][]minisign.PublicKey{{gemella, k.pub}, {k.pub, gemella}} {
		if _, err := verificaT(t, p.cartella, chiavi, "1.2.0"); err != nil {
			t.Fatal(err)
		}
	}
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{gemella}, "1.2.0")
	rifiuto(t, err, "firma non valida: manifest.json o la sua firma sono stati cambiati")
}

// Le chiavi del programma non hanno key id ripetuti e VerificaConChiaviDelProgramma ne passa una copia.
func TestChiaviDelProgramma(t *testing.T) {
	visti := map[uint64]bool{}
	for _, k := range chiaviFidate {
		if visti[k.ID()] {
			t.Fatalf("key id %016X ripetuto nelle chiavi del programma", k.ID())
		}
		visti[k.ID()] = true
		if k.Algorithm() != minisign.EdDSA {
			t.Fatalf("la chiave %016X non è Ed25519", k.ID())
		}
	}
	c := copiaChiaviDelProgramma()
	if len(c) != len(chiaviFidate) || (len(c) > 0 && &c[0] == &chiaviFidate[0]) {
		t.Fatal("la copia delle chiavi non è una copia")
	}
}

// verificaT è Verifica con un tempo massimo: se la verifica si blocca (per esempio aprendo una FIFO senza scrittore) il
// test cade in fretta con un messaggio chiaro invece di aspettare il timeout di go test.
func verificaT(t *testing.T, cartella string, chiavi []minisign.PublicKey, corrente string) (Risultato, error) {
	t.Helper()
	type esito struct {
		r   Risultato
		err error
	}
	fatto := make(chan esito, 1)
	go func() {
		r, err := Verifica(cartella, chiavi, corrente)
		fatto <- esito{r, err}
	}()
	select {
	case e := <-fatto:
		return e.r, e.err
	case <-time.After(20 * time.Second):
		t.Fatalf("la verifica di %s non è finita entro 20 s: si è bloccata (una FIFO aperta?)", cartella)
	}
	return Risultato{}, nil
}

// Un manifest che non è JSON con una firma sbagliata si rifiuta per la firma: il JSON si guarda solo dopo.
func TestFirmaPrimaDelJSON(t *testing.T) {
	k := nuovaChiaveFinta(t)
	altra := nuovaChiaveFinta(t)
	nonJSON := []byte("questo non è JSON")
	p := scriviPacchettoByte(t, altra, fileDiBase, nonJSON, "gestrip 1.3.0 stabile")
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, fmt.Sprintf("firma fatta con una chiave che il programma non conosce (key id %016X)", altra.pub.ID()))
	p = scriviPacchettoByte(t, k, fileDiBase, nonJSON, "gestrip 1.3.0 stabile")
	scrivi(t, filepath.Join(p.cartella, NomeManifest), []byte("questo non è JSON!"))
	_, err = verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, "firma non valida: manifest.json o la sua firma sono stati cambiati")
}

// La dimensione si controlla prima di leggere: un file di 1000 byte dichiarato di 3 dice 1000, non i byte letti.
func TestDimensionePrimaDellImpronta(t *testing.T) {
	k := nuovaChiaveFinta(t)
	file := []fileDiProva{{percorso: "LEGGIMI.txt", contenuto: "abc"}}
	p := scriviPacchetto(t, k, file, manifestDi("1.3.0", "stabile", file), "gestrip 1.3.0 stabile")
	scrivi(t, filepath.Join(p.cartella, "LEGGIMI.txt"), bytes.Repeat([]byte("x"), 1000))
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `dimensione sbagliata per "LEGGIMI.txt": 1000 byte invece di 3`)
}

// Il formato si controlla prima della data: con tutti e due sbagliati il messaggio è quello del formato.
func TestFormatoPrimaDellaData(t *testing.T) {
	k := nuovaChiaveFinta(t)
	m := manifestDi("1.3.0", "stabile", fileDiBase)
	m.Formato, m.Creato = 2, "ieri"
	p := scriviPacchetto(t, k, fileDiBase, m, "gestrip 1.3.0 stabile")
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, "formato del manifest 2 sconosciuto: questo programma conosce solo il formato 1")
}

// Una chiave fidata SLH-DSA con lo stesso key id della firma Ed25519 non conta: la chiave è sconosciuta.
func TestChiaveDiAltroAlgoritmoConLoStessoID(t *testing.T) {
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	b := make([]byte, 2+8+32)
	binary.LittleEndian.PutUint16(b[:2], minisign.SLHDSA)
	binary.LittleEndian.PutUint64(b[2:10], k.pub.ID())
	if _, err := rand.Read(b[10:]); err != nil {
		t.Fatal(err)
	}
	var slh minisign.PublicKey
	if err := slh.UnmarshalText([]byte(base64.StdEncoding.EncodeToString(b))); err != nil {
		t.Fatal(err)
	}
	if slh.Algorithm() != minisign.SLHDSA || slh.ID() != k.pub.ID() {
		t.Fatal("chiave SLH-DSA finta non costruita")
	}
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{slh}, "1.2.0")
	rifiuto(t, err, fmt.Sprintf("firma fatta con una chiave che il programma non conosce (key id %016X)", k.pub.ID()))
}

// Due file nella stessa cartella (o nella radice) che differiscono solo per maiuscole e minuscole.
func TestMaiuscoleNellaStessaCartella(t *testing.T) {
	k := nuovaChiaveFinta(t)
	for _, c := range [][2]string{{"bin/a", "bin/A"}, {"a", "A"}} {
		file := []fileDiProva{{percorso: c[0], contenuto: "x"}, {percorso: c[1], contenuto: "y"}}
		p := scriviPacchetto(t, k, nil, manifestDi("1.3.0", "stabile", file), "gestrip 1.3.0 stabile")
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, fmt.Sprintf("percorso non accettato nel manifest: %q: differisce solo per maiuscole e minuscole da %q", c[1], c[0]))
	}
}

// Un file che si chiama manifest.json in una sottocartella non è il manifest: in più si rifiuta, elencato è un file
// come gli altri (i nomi riservati valgono solo nella radice).
func TestManifestInUnaSottocartella(t *testing.T) {
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	scrivi(t, filepath.Join(p.cartella, "bin", NomeManifest), []byte("{}"))
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `file in più nella cartella del pacchetto: "bin/manifest.json"`)
	file := append([]fileDiProva{{percorso: "bin/manifest.json", contenuto: "{}"}, {percorso: "bin/manifest.json.minisig", contenuto: "x"}}, fileDiBase...)
	p = scriviPacchetto(t, k, file, manifestDi("1.3.0", "stabile", file), "gestrip 1.3.0 stabile")
	if _, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0"); err != nil {
		t.Fatal(err)
	}
}

// Una sottocartella che non si legge: l'inventario non è completo e si rifiuta.
func TestSottocartellaIlleggibile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	sotto := filepath.Join(p.cartella, "lib", "a")
	if err := os.Chmod(sotto, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(sotto, 0o755) }) // per la pulizia di TempDir
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, "non riesco a leggere la cartella del pacchetto per intero")
}

// La cartella scambiata fra Lstat e apertura (aggancio dopoLstatCartella): si rifiuta.
func TestCartellaScambiataFraLstatEApertura(t *testing.T) {
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	copia := buono(t, k) // un pacchetto buono identico, in un'altra cartella
	dopoLstatCartella = func(c string) {
		if err := os.Rename(c, c+".vecchia"); err != nil {
			t.Error(err)
		}
		if err := os.Rename(copia.cartella, c); err != nil {
			t.Error(err)
		}
	}
	defer func() { dopoLstatCartella = nil }()
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, "la cartella del pacchetto è cambiata durante la verifica")
}

// Il manifest cresce oltre il limite dopo l'apertura (aggancio dopoApertura): la lettura si ferma al limite più uno e
// si rifiuta.
func TestManifestCheCresceDopoLApertura(t *testing.T) {
	const crescita = 64 << 20
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	c, chiudi, err := apriCartella(p.cartella)
	if err != nil {
		t.Fatal(err)
	}
	defer chiudi()
	c.(*cartellaOS).dopoApertura = func(nome string) {
		if nome != NomeManifest {
			return
		}
		// 64 MiB di zeri in più, senza occupare disco (file sparso).
		if err := os.Truncate(filepath.Join(p.cartella, NomeManifest), int64(len(p.byteMan))+crescita); err != nil {
			t.Error(err)
		}
	}
	var prima, dopo runtime.MemStats
	runtime.ReadMemStats(&prima)
	_, err = verificaDa(func() (cartellaPacchetto, func(), error) { return c, func() {}, nil }, []minisign.PublicKey{k.pub}, "1.2.0")
	runtime.ReadMemStats(&dopo)
	rifiuto(t, err, "manifest.json è più grande di 1048576 byte")
	// La lettura si è fermata al limite più uno: non ha caricato in memoria i 64 MiB in più.
	if letti := dopo.TotalAlloc - prima.TotalAlloc; letti > crescita/4 {
		t.Fatalf("la lettura del manifest ha allocato %d byte: non si è fermata al limite", letti)
	}
}

// Un'impronta che differisce solo nell'ultima cifra si rifiuta: si confronta per intero.
func TestImprontaDiversaNellUltimaCifra(t *testing.T) {
	k := nuovaChiaveFinta(t)
	m := manifestDi("1.3.0", "stabile", fileDiBase)
	h := []byte(m.File[2].SHA256)
	if h[63] == '0' {
		h[63] = '1'
	} else {
		h[63] = '0'
	}
	m.File[2].SHA256 = string(h)
	p := scriviPacchetto(t, k, fileDiBase, m, "gestrip 1.3.0 stabile")
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, `impronta SHA-256 sbagliata per "LEGGIMI.txt"`)
}

// Versione e canale letti dal manifest escono nei messaggi con i caratteri resi visibili (anche le lettere non ASCII)
// e accorciati a 80 caratteri.
func TestTestiDelManifestVisibili(t *testing.T) {
	k := nuovaChiaveFinta(t)
	prova := func(versione, canale, atteso string) {
		t.Helper()
		m := manifestDi(versione, canale, fileDiBase)
		p := scriviPacchetto(t, k, fileDiBase, m, "gestrip "+versione+" "+canale)
		_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
		rifiuto(t, err, atteso)
	}
	prova("1.3.0é", "stabile", `la versione del pacchetto «1.3.0\u00e9» non è valida`)
	lunga := strings.Repeat("1", 200)
	prova(lunga, "stabile", "la versione del pacchetto «"+strings.Repeat("1", 80)+"…» non è valida")
	// Un a capo non può stare nel commento fidato (spezzerebbe la firma): la tabulazione sì.
	prova("1.3.0", "sta\tbile", `il canale «sta\tbile» non esiste: stabile o beta`)
}

// Un manifest che non si legge (permessi) è un *Rifiuto con il suo messaggio.
func TestManifestIlleggibile(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano la lettura")
	}
	k := nuovaChiaveFinta(t)
	p := buono(t, k)
	if err := os.Chmod(filepath.Join(p.cartella, NomeManifest), 0); err != nil {
		t.Fatal(err)
	}
	_, err := verificaT(t, p.cartella, []minisign.PublicKey{k.pub}, "1.2.0")
	rifiuto(t, err, "non riesco a leggere manifest.json nella cartella del pacchetto")
}

// copiaChiavi fa un array suo: provata con un elenco di una chiave finta, senza toccare le chiavi del programma.
func TestCopiaChiavi(t *testing.T) {
	k := nuovaChiaveFinta(t)
	originali := make([]minisign.PublicKey, 1, 4) // con posto libero: una vista sulle originali lo condividerebbe
	originali[0] = k.pub
	c := copiaChiavi(originali)
	if len(c) != 1 || !c[0].Equal(k.pub) || &c[0] == &originali[0] {
		t.Fatal("la copia non è una copia")
	}
}
