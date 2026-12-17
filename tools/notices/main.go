// Comando notices genera THIRD_PARTY_NOTICES (slice 206): l'elenco dei componenti di terzi che
// stanno nel programma gestrip o accanto a lui, con le loro licenze. Si lancia dalla radice del
// repo con `go run ./tools/notices`; con -verifica non scrive e esce con 1 se il file non è
// aggiornato. Il test del pacchetto fa lo stesso controllo dentro scripts/check e la CI.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	verifica := flag.Bool("verifica", false, "non scrive: esce con 1 se "+NomeFile+" non è aggiornato")
	flag.Parse()
	if err := esegue(*verifica); err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}

func esegue(verifica bool) error {
	out, err := esegui(".", nil, comandoGo(), "env", "GOMOD")
	if err != nil {
		return err
	}
	gomod := strings.TrimSpace(string(out))
	if gomod == "" || gomod == os.DevNull {
		return fmt.Errorf("lancialo dalla radice del repo (go env GOMOD è vuoto)")
	}
	radice := filepath.Dir(gomod)
	d, err := Raccogli(radice)
	if err != nil {
		return err
	}
	nuovo, err := Genera(d, elencoDelRepo())
	if err != nil {
		return err
	}
	dest := filepath.Join(radice, NomeFile)
	if verifica {
		vecchio, err := os.ReadFile(dest)
		if err != nil {
			return err
		}
		if !bytes.Equal(vecchio, nuovo) {
			return fmt.Errorf("%s non è aggiornato (%s): rigenera con `go run ./tools/notices`", NomeFile, primaDifferenza(vecchio, nuovo))
		}
		fmt.Println(NomeFile, "aggiornato")
		return nil
	}
	if err := os.WriteFile(dest, nuovo, 0o644); err != nil {
		return err
	}
	fmt.Printf("scritto %s (%d righe)\n", dest, bytes.Count(nuovo, []byte("\n")))
	return nil
}
