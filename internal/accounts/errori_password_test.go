package accounts

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// L'avviso dei molti errori di password su un account (slice 200, solo Go): chi prova le password di un account da
// tanti indirizzi non tocca il blocco per indirizzo e account (cinque per coppia), così al titolare arriva un avviso
// sul canale del negozio (Telegram, poi l'email: come l'avviso «password cambiata» della slice 174) al ventesimo
// errore in un'ora sullo stesso account, al più uno all'ora per account. Non blocca niente.

func testoErroriPassword(email string, indirizzi int) string {
	return "⚠️ Molti errori di password\nNegozio: Negozio\nAccount: " + email + "\n" +
		fmt.Sprintf("Errori nell'ultima ora: 20, da %d indirizzi diversi\n", indirizzi) +
		"Quando: 30/10/2026 10:15\n\n" +
		"Nessun account è bloccato. Se non sono tentativi di qualcuno del negozio, cambia la password di quell'account."
}

func sbaglia(r *Recupero, email string, n, primoIP int) {
	for i := range n {
		r.PasswordSbagliata(ctx, email, fmt.Sprintf("203.0.113.%d", primoIP+i%7))
	}
}

// inventario: ACC-20
// Diciannove errori non avvisano, il ventesimo sì (Telegram, la riga security.login_failures_notice dell'attore
// «system» con il numero e gli indirizzi diversi, mai gli indirizzi); il ventunesimo nell'ora non avvisa di nuovo;
// dopo un'ora dall'avviso, venti errori nuovi avvisano ancora. L'email si normalizza come al login.
func TestAvvisoErroriPassword(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{})
	o := r.o.(*clock.Finto)
	sbaglia(r, " TITOLARE@esempio.it ", 19, 1)
	if m := f.tutti(); len(m) != 0 {
		t.Fatalf("avviso a 19 errori: %+v", m)
	}
	sbaglia(r, "titolare@esempio.it", 1, 1)
	m := f.tutti()
	if len(m) != 1 || m[0].Canale != "telegram" || m[0].Oggetto != "" || m[0].Testo != testoErroriPassword("titolare@esempio.it", 7) {
		t.Fatalf("avviso al ventesimo: %+v", m)
	}
	if got := ultimoEvento(t, d); got != `system|-|security.login_failures_notice|user|1|ok|{"addresses":7,"channel":"telegram","failures":20}` {
		t.Errorf("registro: %q", got)
	}
	sbaglia(r, "titolare@esempio.it", 30, 1)
	if n := len(f.tutti()); n != 1 {
		t.Errorf("secondo avviso nella stessa ora: %d", n)
	}
	o.Sposta(time.Hour)
	sbaglia(r, "titolare@esempio.it", 19, 1)
	if n := len(f.tutti()); n != 1 {
		t.Errorf("dopo un'ora, 19 errori nuovi: %d avvisi", n)
	}
	sbaglia(r, "titolare@esempio.it", 1, 1)
	if n := len(f.tutti()); n != 2 {
		t.Errorf("dopo un'ora, il ventesimo errore nuovo: %d avvisi", n)
	}
}

// inventario: ACC-20
// Gli errori più vecchi di un'ora non contano (finestra che scorre); ogni account conta per sé; un account che non
// c'è, disattivato o senza password non avvisa e non resta in memoria; con Telegram che rifiuta va per email, con
// l'oggetto; senza canali la riga dice «failed».
func TestAvvisoErroriPasswordCasi(t *testing.T) {
	r, _, d, f, _ := recuperoConInvio(t, map[string]string{"telegram": "refused"})
	o := r.o.(*clock.Finto)
	sbaglia(r, "titolare@esempio.it", 10, 1)
	o.Sposta(time.Hour + time.Second)
	sbaglia(r, "titolare@esempio.it", 19, 1)
	sbaglia(r, "rotto@esempio.it", 19, 1)
	for _, e := range []string{"nessuno@esempio.it", "uscito@esempio.it", "invitato@esempio.it", ""} {
		sbaglia(r, e, 40, 1)
	}
	if m := f.tutti(); len(m) != 0 {
		t.Fatalf("avvisi senza venti errori in un'ora sullo stesso account: %+v", m)
	}
	if n := r.erroriTenuti(); n != 2 {
		t.Errorf("account tenuti in memoria: %d", n)
	}
	sbaglia(r, "titolare@esempio.it", 1, 3)
	m := f.tutti()
	if len(m) != 2 || m[0].Canale != "telegram" || m[1].Canale != "email" || m[1].Oggetto != "[Negozio] Molti errori di password" ||
		!strings.HasPrefix(m[1].Testo, "⚠️ Molti errori di password\n") {
		t.Fatalf("avviso: %+v", m)
	}
	if got := ultimoEvento(t, d); !strings.Contains(got, `|ok|{"addresses":7,"channel":"email","failures":20}`) {
		t.Errorf("registro: %q", got)
	}
	f.esiti = map[string]string{"telegram": "refused", "email": "not_configured"}
	sbaglia(r, "rotto@esempio.it", 1, 1)
	if got := ultimoEvento(t, d); !strings.HasSuffix(got, `|failed|{"addresses":7,"channel":"email","failures":20}`) {
		t.Errorf("registro senza canali: %q", got)
	}
}

// Il conto degli errori regge i login che arrivano insieme (prove di mutazione della slice 200): tanti account
// contati in parallelo non rompono la mappa, e venti errori dello stesso account mandati insieme danno un solo avviso,
// con tutti e venti gli errori tenuti.
func TestContaErroriInsieme(t *testing.T) {
	var c contaErrori
	adesso := time.Date(2026, 10, 30, 10, 15, 0, 0, time.UTC)
	var wg sync.WaitGroup
	var mu sync.Mutex
	avvisi := 0
	for g := range 32 {
		wg.Go(func() {
			for i := range 300 {
				c.aggiungi(int64(1000+g*1000+i), "203.0.113.1", adesso)
			}
		})
	}
	for i := range SogliaErroriPassword {
		wg.Go(func() {
			if _, avvisa := c.aggiungi(1, fmt.Sprintf("203.0.113.%d", i), adesso); avvisa {
				mu.Lock()
				avvisi++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if avvisi != 1 {
		t.Errorf("avvisi per venti errori insieme: %d", avvisi)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := len(c.per); n != 32*300+1 {
		t.Errorf("account contati: %d", n)
	}
	if e := c.per[1]; e == nil || len(e.istanti) != SogliaErroriPassword || len(e.indirizzi) != SogliaErroriPassword {
		t.Errorf("errori tenuti dell'account: %+v", e)
	}
}
