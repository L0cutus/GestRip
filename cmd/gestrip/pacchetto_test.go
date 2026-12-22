package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// pacchettoFinto scrive in una cartella nuova un pacchetto con un file, firmato con una chiave FINTA solo per i test,
// generata in memoria a ogni corsa (Ed25519, firma prehashed). Restituisce la cartella e la chiave pubblica.
func pacchettoFinto(t *testing.T, v, canale string) (string, minisign.PublicKey) {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	contenuto := []byte("programma finto")
	if err := os.MkdirAll(filepath.Join(dir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "gestrip"), contenuto, 0o755); err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(contenuto)
	m := pacchetto.Manifest{Formato: 1, Versione: v, Canale: canale, Creato: "2026-12-17T10:00:00Z",
		File: []pacchetto.VoceFile{{Percorso: "bin/gestrip", Dimensione: int64(len(contenuto)), SHA256: hex.EncodeToString(s[:]), Eseguibile: true}}}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	r := minisign.NewReader(bytes.NewReader(b))
	if _, err := io.Copy(io.Discard, r); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, pacchetto.NomeManifest), b, 0o644); err != nil {
		t.Fatal(err)
	}
	firma := r.SignWithComments(priv, "gestrip "+v+" "+canale, "firma di prova")
	if err := os.WriteFile(filepath.Join(dir, pacchetto.NomeFirma), firma, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, pub
}

// inventario: OPS-23
// gestrip verifica-pacchetto dentro il processo: buono (con chiave e versione passate come parametro), rifiutato,
// argomenti sbagliati; gestrip versione.
func TestComandoVerificaPacchetto(t *testing.T) {
	dir, pub := pacchettoFinto(t, "1.3.0", "stabile")
	var out bytes.Buffer
	con := func(chiavi []minisign.PublicKey, corrente string) func(string) (pacchetto.Risultato, error) {
		return func(c string) (pacchetto.Risultato, error) { return pacchetto.Verifica(c, chiavi, corrente) }
	}
	if err := comandoVerificaPacchetto(dir, &out, con([]minisign.PublicKey{pub}, "1.2.0")); err != nil {
		t.Fatal(err)
	}
	atteso := "versione: 1.3.0\ncanale: stabile\nfile: 1\nesito: pacchetto buono (firma, versione, inventario e impronte " +
		"verificati; non ho installato né scritto niente)\n"
	if out.String() != atteso {
		t.Fatalf("uscita\n%s\nattesa\n%s", out.String(), atteso)
	}
	out.Reset()
	err := comandoVerificaPacchetto(dir, &out, con([]minisign.PublicKey{pub}, "1.3.0"))
	var r *pacchetto.Rifiuto
	if !errors.As(err, &r) || err.Error() != "il programma è già questa versione (1.3.0)" || out.Len() != 0 {
		t.Fatalf("stessa versione: %v, uscita %q", err, out.String())
	}
	// Con le chiavi del programma (oggi vuote): sempre rifiutato.
	err = comandoVerificaPacchetto(dir, &out, verificaDelProgramma("1.2.0"))
	if !errors.As(err, &r) || err.Error() != "nessuna chiave di firma nel programma: aggiornamenti disattivati" {
		t.Fatalf("chiavi del programma: %v", err)
	}
	if m := messaggioVerificaPacchetto(err); m != "gestrip: pacchetto rifiutato: nessuna chiave di firma nel programma: aggiornamenti disattivati" {
		t.Fatalf("messaggio del rifiuto: %q", m)
	}
	// Una scrittura fallita su stdout non è un rifiuto del pacchetto: ha il suo messaggio (uscita 1 lo stesso).
	err = comandoVerificaPacchetto(dir, scritturaRotta{}, con([]minisign.PublicKey{pub}, "1.2.0"))
	if err == nil || errors.As(err, &r) {
		t.Fatalf("scrittura fallita: %v", err)
	}
	if m := messaggioVerificaPacchetto(err); m != "gestrip: verifica-pacchetto: pacchetto buono ma non riesco a scrivere l'esito: disco pieno" {
		t.Fatalf("messaggio della scrittura fallita: %q", m)
	}
	for _, args := range [][]string{nil, {}, {""}, {" "}, {"-h"}, {"-cartella", dir}, {dir, dir}} {
		if _, err := cartellaDaVerificare(args); !errors.Is(err, errUsoVerificaPacchetto) {
			t.Errorf("argomenti %q: %v", args, err)
		}
	}
	if c, err := cartellaDaVerificare([]string{"./-x"}); err != nil || c != "./-x" {
		t.Errorf("./-x: %q %v", c, err)
	}
	out.Reset()
	if err := comandoVersione(nil, &out, "1.3.0-beta.2"); err != nil || out.String() != "1.3.0-beta.2\nsa: torna-indietro-1\nsa: torna-indietro-2\n" {
		t.Fatalf("versione: %v %q", err, out.String())
	}
	if err := comandoVersione([]string{"x"}, &out, "1.3.0"); !errors.Is(err, errUsoVersione) {
		t.Fatalf("versione con argomenti: %v", err)
	}
}

// scritturaRotta è uno stdout che non accetta niente.
type scritturaRotta struct{}

func (scritturaRotta) Write([]byte) (int, error) { return 0, errors.New("disco pieno") }
