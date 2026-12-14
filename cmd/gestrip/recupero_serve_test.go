package main

import (
	"bytes"
	"context"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/uscita"
)

// providerRegistra è un provider finto che tiene i messaggi presi.
type providerRegistra struct {
	mu    sync.Mutex
	visti []uscita.Messaggio
}

func (p *providerRegistra) Consegna(_ context.Context, m uscita.Messaggio) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.visti = append(p.visti, m)
	return "finto", nil
}

// inventario: ACC-13
// La password dimenticata di serve (slice 174): il link parte subito dalla coda in uscita alla chat del negozio, su
// indirizzo_interno, senza righe in coda né nel registro del processo; nella copia isolata (nessun provider) nessun
// invio e il link annullato.
func TestRecuperoDiServe(t *testing.T) {
	ctx := context.Background()
	d, err := db.Apri(filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO utenti (email, ruolo, hash_password, creato_il, aggiornato_il) VALUES ('titolare@esempio.it', 'titolare', '` +
			accounts.Hash("password-sintetica-di-prova") + `', '2026-10-30T09:00:00.000000Z', '2026-10-30T09:00:00.000000Z')`,
		`INSERT INTO segreti_provider (nome, valore, aggiornato_il) VALUES ('outgoing.telegram.bot_token', '4242:finto-di-prova', '2026-10-30T09:00:00.000000Z')`,
		`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('outgoing.telegram.chat_id', '-4242', '2026-10-30T09:00:00.000000Z'),
			('` + uscita.ChiaveTelegramAcceso + `', '1', '2026-10-30T09:00:00.000000Z')`,
	} {
		if _, err := d.Scrittura.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	p := &providerRegistra{}
	var reg bytes.Buffer
	registro := slog.New(slog.NewTextHandler(&reg, nil))
	coda := uscita.Nuova(d, clock.Sistema{}, map[string]uscita.Provider{uscita.CanaleTelegram: p})
	r := recuperoDiServe(d, coda, "https://negozio.esempio.ts.net:8443", registro)
	if e, err := r.RichiestaDallaPagina(ctx, "203.0.113.5"); err != nil || e != "telegram" {
		t.Fatalf("esito %q %v", e, err)
	}
	if len(p.visti) != 1 || p.visti[0].Indirizzo != "-4242" || p.visti[0].Destinatario != "shop" ||
		!strings.Contains(p.visti[0].Testo, "\nhttps://negozio.esempio.ts.net:8443/reset/") {
		t.Fatalf("messaggi %+v", p.visti)
	}
	var coda0 int
	_ = d.Lettura.QueryRow(`SELECT count(*) FROM messaggi_in_uscita`).Scan(&coda0)
	if coda0 != 0 || reg.Len() != 0 {
		t.Errorf("righe in coda %d, registro %q", coda0, reg.String())
	}
	// Il link appena mandato ha più di 15 minuti (D-192, slice 199): una richiesta più vicina non farebbe niente.
	if _, err := d.Scrittura.Exec(`UPDATE reset_password SET creato_il = ?`, time.Now().Add(-16*time.Minute).UTC().Format(db.FormatoIstante)); err != nil {
		t.Fatal(err)
	}
	isolata := recuperoDiServe(d, uscita.Nuova(d, clock.Sistema{}, map[string]uscita.Provider{}), "https://negozio.esempio.ts.net:8443", registro)
	if e, err := isolata.RichiestaDallaPagina(ctx, "203.0.113.6"); err != nil || e != "no_channel" || len(p.visti) != 1 {
		t.Errorf("copia isolata: %q %v, messaggi %d", e, err, len(p.visti))
	}
}
