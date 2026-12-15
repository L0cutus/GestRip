package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
)

// L'avviso dei molti errori di password su un account (slice 200, solo Go: lo standalone non ce l'ha). Il blocco del
// login (ACC-20) conta per indirizzo e per coppia indirizzo-account: chi prova le password di un account da tanti
// indirizzi diversi non lo tocca mai. Qui gli errori si contano per account, da qualunque indirizzo: al ventesimo in
// un'ora (finestra che scorre) parte un avviso al negozio sul canale del negozio, Telegram e se non va l'email (come
// l'avviso «password cambiata», slice 174), al più uno all'ora per account. Non blocca niente: l'avviso serve al
// titolare per cambiare la password, un blocco per account lo darebbe in mano a chiunque conosca l'email.
//
// I conti stanno in memoria (come il limitatore): un riavvio li azzera, e contano solo gli account attivi con una
// password, così un'ondata di email inventate non fa crescere niente.

const (
	// SogliaErroriPassword è il numero di errori in FinestraErroriPassword che fa partire l'avviso.
	SogliaErroriPassword = 20
	// FinestraErroriPassword è sia la finestra degli errori sia il tempo minimo fra due avvisi dello stesso account.
	FinestraErroriPassword = time.Hour
)

// erroriAccount sono gli errori recenti di un account: gli istanti (al più SogliaErroriPassword, i più recenti), gli
// indirizzi di ognuno e l'ultimo avviso.
type erroriAccount struct {
	istanti   []time.Time
	indirizzi []string
	avvisato  time.Time
}

type contaErrori struct {
	mu  sync.Mutex
	per map[int64]*erroriAccount
}

// PasswordSbagliata conta un login con la password sbagliata per l'account email (normalizzata come al login) dall'indirizzo
// ip, e manda l'avviso quando serve. Il lavoro (lettura dell'account e invio) gira in disparte: la risposta del login
// non cambia né aspetta. Un account che non c'è, disattivato o senza password non conta.
func (r *Recupero) PasswordSbagliata(ctx context.Context, email, ip string) {
	dopo := context.WithoutCancel(ctx)
	r.disparte(func() { r.contaErrore(dopo, email, ip) })
}

func (r *Recupero) contaErrore(ctx context.Context, email, ip string) {
	var id int64
	var indirizzo string
	err := r.d.Lettura.QueryRowContext(ctx, `SELECT id, email FROM utenti WHERE email = ? AND attivo = 1 AND hash_password IS NOT NULL`,
		NormalizzaEmail(email)).Scan(&id, &indirizzo)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		r.log.Error("errori di password: account non letto")
		return
	}
	adesso := r.o.Adesso()
	diversi, avvisa := r.errori.aggiungi(id, ip, adesso)
	if avvisa {
		r.avvisaErrori(ctx, id, indirizzo, diversi)
	}
}

// aggiungi segna l'errore e dice se l'account va avvisato adesso, con il numero di indirizzi diversi negli errori della
// finestra.
func (c *contaErrori) aggiungi(id int64, ip string, adesso time.Time) (int, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.per == nil {
		c.per = map[int64]*erroriAccount{}
	}
	e := c.per[id]
	if e == nil {
		e = &erroriAccount{}
		c.per[id] = e
	}
	inizio := 0
	for inizio < len(e.istanti) && !e.istanti[inizio].After(adesso.Add(-FinestraErroriPassword)) {
		inizio++
	}
	e.istanti, e.indirizzi = append(e.istanti[inizio:], adesso), append(e.indirizzi[inizio:], ip)
	if n := len(e.istanti) - SogliaErroriPassword; n > 0 {
		e.istanti, e.indirizzi = e.istanti[n:], e.indirizzi[n:]
	}
	if len(e.istanti) < SogliaErroriPassword || (!e.avvisato.IsZero() && adesso.Sub(e.avvisato) < FinestraErroriPassword) {
		return 0, false
	}
	e.avvisato = adesso
	visti := map[string]bool{}
	for _, x := range e.indirizzi {
		visti[x] = true
	}
	return len(visti), true
}

// erroriTenuti conta gli account in memoria (per i test).
func (r *Recupero) erroriTenuti() int {
	r.errori.mu.Lock()
	defer r.errori.mu.Unlock()
	return len(r.errori.per)
}

// avvisaErrori manda l'avviso (Telegram, poi email) e scrive la riga security.login_failures_notice dell'attore
// «system», con il canale dell'ultimo tentativo, il numero di errori e di indirizzi diversi: mai gli indirizzi.
func (r *Recupero) avvisaErrori(ctx context.Context, id int64, email string, diversi int) {
	nome, err := r.nomeNegozio(ctx)
	if err != nil {
		nome = "Negozio"
	}
	t, _ := r.adesso()
	testo := "⚠️ Molti errori di password\n" +
		"Negozio: " + nome + "\n" +
		"Account: " + email + "\n" +
		fmt.Sprintf("Errori nell'ultima ora: %d, da %d indirizzi diversi\n", SogliaErroriPassword, diversi) +
		"Quando: " + clock.Timbro(t) + "\n\n" +
		"Nessun account è bloccato. Se non sono tentativi di qualcuno del negozio, cambia la password di quell'account."
	esito, canale := "failed", "telegram"
	if r.manda(ctx, canale, "", testo) == "" {
		esito = "ok"
	} else {
		canale = "email"
		if r.manda(ctx, canale, "["+nome+"] Molti errori di password", testo) == "" {
			esito = "ok"
		}
	}
	if err := r.reg.Registra(ctx, audit.Contesto{Attore: "system"}, "security.login_failures_notice", "user", id, esito,
		map[string]any{"channel": canale, "failures": SogliaErroriPassword, "addresses": diversi}); err != nil {
		r.log.Error("errori di password: riga dell'avviso non scritta")
	}
}
