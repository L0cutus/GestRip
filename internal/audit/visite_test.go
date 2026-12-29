package audit

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il tetto alle visite della demo (slice 270, D-267): oltre, le visite non si scrivono e non sono un errore, le modifiche sì,
// comunque sia piena la quota; un riavvio conta le visite che ci sono già; senza tetto si scrive tutto.
func TestTettoDelleVisite(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "g.db")
	apri := func() *db.DB {
		d, err := db.Apri(p)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = d.Chiudi() })
		if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := apri()
	scrivi := func(azione string) {
		t.Helper()
		// Un registro nuovo ogni volta: il conto è del database, non del registro.
		if err := Nuovo(d, clock.Sistema{}).Registra(ctx, Contesto{Attore: "demo"}, azione, "repair", 1, "ok", nil); err != nil {
			t.Fatal(err)
		}
	}
	conta := func(cosa, azione string, volute int) {
		t.Helper()
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit WHERE azione = ?`, azione).Scan(&n); err != nil || n != volute {
			t.Errorf("%s: %s %d righe, volute %d (%v)", cosa, azione, n, volute, err)
		}
	}
	scrivi("repair.viewed")
	scrivi("repair.updated")
	if err := LimitaVisite(ctx, d, 3); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		scrivi("repair.viewed")
		scrivi("repair.updated")
	}
	conta("col tetto", "repair.viewed", 3)
	conta("col tetto", "repair.updated", 6)
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	d = apri()
	if err := LimitaVisite(ctx, d, 3); err != nil {
		t.Fatal(err)
	}
	scrivi("sale.public_viewed")
	conta("dopo un riavvio", "sale.public_viewed", 0)
	d.Visite = nil
	scrivi("sale.public_viewed")
	conta("senza tetto", "sale.public_viewed", 1)
}
