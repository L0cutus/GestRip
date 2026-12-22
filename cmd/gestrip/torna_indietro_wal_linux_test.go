package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// Slice 223, secondo giro (D-230): la copia di prima con l'intestazione in WAL si rifiuta anche in
// controllaCopiaDiPrima, cioè nell'anteprima e nel comando torna-indietro della console e nella pagina della 215a,
// come la rifiuta l'aiutante: anteprima ed esecuzione dicono la stessa cosa.

// copiaInWAL mette al posto della copia di nuovaProvaTorna una copia vera aperta come serve (WAL), scritta e chiusa in
// modo ordinato: resta solo gestrip.db, con l'intestazione in WAL.
func copiaInWAL(t *testing.T, p *provaAggiorna) *db.DB {
	t.Helper()
	d := copiaVeraDiPrima(t, p)
	copia := filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)
	c, err := db.Apri(copia)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Scrittura.Exec(`CREATE TABLE prova_serve (x INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if err := c.Chiudi(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(copia)
	if err != nil || !scambio.IntestazioneInWAL(b) {
		t.Fatalf("copia non in WAL: %v", err)
	}
	for _, s := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(copia + s); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("accanto alla copia c'è %s", s)
		}
	}
	return d
}

func TestTornaIndietroCopiaInWAL(t *testing.T) {
	t.Run("pagina", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		d := copiaInWAL(t, p)
		ap := anteprimaDi(p, d).Anteprima(context.Background())
		if !strings.Contains(ap.Niente, "WAL") || ap.Comando != "" || ap.Perdite.Voci != nil {
			t.Fatalf("%+v", ap)
		}
		giornaleDellAggiornamento(t, p)
	})
	for _, c := range []struct {
		nome     string
		conferma string
	}{{"anteprima della console", ""}, {"comando", tornaindietro.Parola}} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			copiaInWAL(t, p)
			out, err := p.torna(c.conferma, false)
			if err == nil || !strings.Contains(err.Error(), "WAL") || !strings.Contains(err.Error(), "Non ho toccato niente") {
				t.Fatalf("%v\n%s", err, out)
			}
			if len(p.eventi) != 0 {
				t.Errorf("eventi %v", p.eventi)
			}
			giornaleDellAggiornamento(t, p)
		})
	}
	// Una copia vera in journal DELETE (come la fa copia-per-il-ritorno) passa nella pagina.
	t.Run("copia in DELETE", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		d := copiaVeraDiPrima(t, p)
		copia := filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase)
		if b, err := os.ReadFile(copia); err != nil || scambio.IntestazioneInWAL(b) {
			t.Skipf("VACUUM INTO dà una copia in WAL: %v", err)
		}
		if ap := anteprimaDi(p, d).Anteprima(context.Background()); ap.Niente != "" {
			t.Fatalf("%+v", ap)
		}
	})
}

// Il collegamento fra ErrCopiaCambiata e il messaggio della pagina (slice 223, voce 52): con i conteggi che dicono
// «copia cambiata» la pagina dice ConteggiCopiaCambiata, non «non riusciti».
func TestAnteprimaTornaIndietroCopiaCambiata(t *testing.T) {
	p := nuovaProvaTorna(t)
	d := copiaVeraDiPrima(t, p)
	vecchio := contaPerdite
	contaPerdite = func(ctx context.Context, adesso *sql.DB, copia string) (tornaindietro.Perdite, error) {
		if _, err := vecchio(ctx, adesso, copia); err != nil {
			t.Errorf("conteggi veri: %v", err)
		}
		return tornaindietro.Perdite{}, fmt.Errorf("prova: %w", tornaindietro.ErrCopiaCambiata)
	}
	t.Cleanup(func() { contaPerdite = vecchio })
	ap := anteprimaDi(p, d).Anteprima(context.Background())
	if ap.Conteggi != tornaindietro.ConteggiCopiaCambiata || ap.Niente != "" || ap.Perdite.Voci != nil {
		t.Fatalf("%+v", ap)
	}
}
