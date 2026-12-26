//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Installare da una versione scaricata (slice 213, D-223 B3): aggiorna tiene il lucchetto della cartella dei download
// per tutto il giro, attesa dell'esito compresa, così il lavoro dei download non la pulisce intanto; con il lucchetto
// occupato rifiuta senza toccare niente. Da una cartella fuori dai download non lo prende.
func TestAggiornaDallaCartellaDeiDownload(t *testing.T) {
	sposta := func(t *testing.T, p *provaAggiorna) string {
		cart := cartellaDownload(p.dati)
		if err := os.Mkdir(cart, 0o700); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(cart, "1.5.0")
		if err := os.Rename(p.pacchetto, dest); err != nil {
			t.Fatal(err)
		}
		p.pacchetto = dest
		return cart
	}
	t.Run("lucchetto tenuto", func(t *testing.T) {
		p := nuovaProvaAggiorna(t)
		cart := sposta(t, p)
		tenuto := 0
		prova := func(quando string) {
			l, err := aggiornamenti.BloccaCartella(cart)
			if err == nil {
				_ = l.Close()
				t.Errorf("%s: lucchetto dei download libero", quando)
				return
			}
			if errors.Is(err, aggiornamenti.ErrOccupata) {
				tenuto++
			}
		}
		p.dopoBackup = func() { prova("dopo il backup") }
		p.aiutante = func(t *testing.T, p *provaAggiorna) {
			prova("durante l'attesa")
			p.scambia(t, "1.5.0")
			registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
		}
		if out, err := p.esegui(); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if tenuto != 2 {
			t.Fatalf("lucchetto tenuto %d volte su 2", tenuto)
		}
		l, err := aggiornamenti.BloccaCartella(cart)
		if err != nil {
			t.Fatalf("lucchetto non rilasciato: %v", err)
		}
		_ = l.Close()
	})
	t.Run("lucchetto occupato", func(t *testing.T) {
		p := nuovaProvaAggiorna(t)
		cart := sposta(t, p)
		l, err := aggiornamenti.BloccaCartella(cart)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = l.Close() }()
		out, err := p.esegui()
		if err == nil || !strings.Contains(err.Error(), "download") {
			t.Fatalf("%v\n%s", err, out)
		}
		if len(p.eventi) != 0 {
			t.Fatalf("toccato qualcosa: %v", p.eventi)
		}
	})
	// Una versione ritirata (slice 243, D-243): la sua cartella si chiama .ritirata-<versione> e poi resta vuota.
	for _, caso := range []struct {
		nome          string
		vuota, dalSuo bool // dalSuo: si dà ad aggiorna il segno, non il percorso della versione
	}{
		{"ritirata, cartella ancora piena", false, false},
		{"ritirata, resta il segno vuoto", true, false},
		{"ritirata, dal segno vuoto", true, true},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			sposta(t, p)
			segno := ritirata(t, p.pacchetto, caso.vuota)
			if caso.dalSuo {
				p.pacchetto = segno
			}
			prima := giornale.Leggi(p.dati)
			out, err := p.esegui()
			if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
				t.Fatalf("%v\n%s", err, out)
			}
			if dopo := giornale.Leggi(p.dati); len(p.eventi) != 0 || dopo.Stato != prima.Stato {
				t.Fatalf("toccato qualcosa: %v, giornale %v → %v", p.eventi, prima.Stato, dopo.Stato)
			}
			if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !os.IsNotExist(err) {
				t.Fatalf("richiesta all'aiutante: %v", err)
			}
		})
	}
}

// ritirata dà alla cartella di una versione scaricata il nome che prende quando l'indice la ritira (internal/aggiornamenti),
// vuota se il ritiro è andato avanti, e ne dà il percorso.
func ritirata(t *testing.T, cartella string, vuota bool) string {
	t.Helper()
	segno := filepath.Join(filepath.Dir(cartella), ".ritirata-"+filepath.Base(cartella))
	if err := os.Rename(cartella, segno); err != nil {
		t.Fatal(err)
	}
	if vuota {
		if err := os.RemoveAll(segno); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(segno, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return segno
}
