package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// comandoVerifica è la verifica della slice 208 con una chiave pubblica data e una versione del programma data. Il
// programma gestrip non usa mai questa strada: verifica solo con le sue chiavi incorporate.
func comandoVerifica(argomenti []string, stdout, _ io.Writer) error {
	opz := flag.NewFlagSet("verifica", flag.ContinueOnError)
	chiave := opz.String("chiave-pubblica", "", "file della chiave pubblica (minisign.pub)")
	programma := opz.String("versione-programma", "", "versione del programma che installerebbe il pacchetto")
	resto, err := leggiOpzioni(opz, argomenti, "chiave-pubblica", "versione-programma")
	if err != nil {
		return err
	}
	if len(resto) != 1 {
		return usoSbagliato("verifica: serve una sola CARTELLA del pacchetto, dopo le opzioni")
	}
	pub, err := leggiPubblica(*chiave)
	if err != nil {
		return err
	}
	r, err := pacchetto.Verifica(resto[0], []minisign.PublicKey{pub}, *programma)
	if err != nil {
		var rif *pacchetto.Rifiuto
		if errors.As(err, &rif) {
			return fmt.Errorf("pacchetto rifiutato: %s", rif.Messaggio)
		}
		return err
	}
	_, err = fmt.Fprintf(stdout, "Pacchetto %s, canale %s, %d file: firma e contenuto validi per il programma %s con la chiave %016X.\n",
		r.Versione, r.Manifest.Canale, len(r.Manifest.File), *programma, pub.ID())
	return err
}

// leggiPubblica legge un file minisign.pub e accetta solo una chiave Ed25519.
func leggiPubblica(nome string) (minisign.PublicKey, error) {
	f, err := os.Open(nome)
	if err != nil {
		return minisign.PublicKey{}, fmt.Errorf("non riesco ad aprire la chiave pubblica %s: %v", nome, err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	b, err := io.ReadAll(io.LimitReader(f, LimiteFileChiave+1))
	if err != nil {
		return minisign.PublicKey{}, fmt.Errorf("non riesco a leggere la chiave pubblica %s: %v", nome, err)
	}
	var pub minisign.PublicKey
	if len(b) > LimiteFileChiave || pub.UnmarshalText(b) != nil {
		return minisign.PublicKey{}, fmt.Errorf("%s non è una chiave pubblica minisign", nome)
	}
	if pub.Algorithm() != minisign.EdDSA {
		return minisign.PublicKey{}, fmt.Errorf("%s non è una chiave Ed25519 (per esempio una SLH-DSA di minisign 2.0): "+
			"i pacchetti si firmano solo con Ed25519 prehashed (D-209)", nome)
	}
	return pub, nil
}
