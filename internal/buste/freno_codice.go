package buste

import (
	"context"
	"sync"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
)

// Il freno dei codici ?pw= dei vecchi link della app Flask (slice 200, D-195, solo Go). I vecchi link restano validi,
// ma il loro codice breve si può indovinare a tentativi: per ogni busta, FrenoCodiciTentativi codici sbagliati in
// FrenoCodiciFinestra (che scorre) fermano i codici di quella busta per FrenoCodiciBlocco. Fermata, il codice giusto
// ha la stessa risposta di uno sbagliato: chi prova non sa se ha indovinato, né che c'è un blocco. I link firmati
// (?t=&exp=, con il segreto Flask) non si indovinano e restano aperti. I conti stanno in memoria come quelli del
// limitatore: un riavvio li azzera. Contano solo le buste trovate, così un'ondata di numeri inventati non fa crescere
// niente.
//
// Dal giro 200a ogni verifica è un posto prenotato, come ratelimit.Prenota: posti = errori della finestra + verifiche in
// corso, al più FrenoCodiciTentativi, così richieste mandate insieme non verificano più di cinque codici per blocco.
// Il posto torna libero se il codice è giusto (restituisci) e diventa un errore se è sbagliato (fallito). Senza posto
// la richiesta ha la risposta dello sbagliato senza verifica e senza contare. Le buste finite si tolgono al più una
// volta al minuto (pulisci, come Limitatore.pulisci).
const (
	FrenoCodiciTentativi = 5
	FrenoCodiciFinestra  = time.Hour
	FrenoCodiciBlocco    = time.Hour
)

type tentativiCodice struct {
	sbagliati []time.Time
	inCorso   int       // verifiche con un posto prenotato e non ancora finite
	fino      time.Time // fine del blocco; zero: nessun blocco
}

type frenoCodici struct {
	mu     sync.Mutex
	per    map[int64]*tentativiCodice
	pulito time.Time // ultima pulizia
}

// prenota dà un posto per verificare un codice della busta: no se la busta è fermata o se errori e verifiche in corso
// hanno già preso tutti i posti.
func (f *frenoCodici) prenota(id int64, adesso time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.per == nil {
		f.per = map[int64]*tentativiCodice{}
	}
	f.pulisci(adesso)
	t := f.per[id]
	if t == nil {
		t = &tentativiCodice{}
		f.per[id] = t
	}
	if adesso.Before(t.fino) {
		return false
	}
	inizio := adesso.Add(-FrenoCodiciFinestra)
	i := 0
	for i < len(t.sbagliati) && !t.sbagliati[i].After(inizio) {
		i++
	}
	t.sbagliati = t.sbagliati[i:]
	if len(t.sbagliati)+t.inCorso >= FrenoCodiciTentativi {
		return false
	}
	t.inCorso++
	return true
}

// restituisci libera il posto di un codice giusto (o di una richiesta aperta da una firma).
func (f *frenoCodici) restituisci(id int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if t := f.per[id]; t != nil && t.inCorso > 0 {
		t.inCorso--
	}
}

// fallito trasforma il posto in un errore e dice se adesso parte il blocco.
func (f *frenoCodici) fallito(id int64, adesso time.Time) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	t := f.per[id]
	if t == nil {
		return false
	}
	if t.inCorso > 0 {
		t.inCorso--
	}
	if adesso.Before(t.fino) {
		return false
	}
	t.sbagliati = append(t.sbagliati, adesso)
	if len(t.sbagliati) < FrenoCodiciTentativi {
		return false
	}
	t.sbagliati, t.fino = nil, adesso.Add(FrenoCodiciBlocco)
	return true
}

// pulisci toglie, al più una volta al minuto, le buste senza blocco, senza errori nella finestra e senza verifiche in
// corso. Con l'orologio tornato indietro pulisce subito. Va chiamata con il lucchetto.
func (f *frenoCodici) pulisci(adesso time.Time) {
	if d := adesso.Sub(f.pulito); !f.pulito.IsZero() && d >= 0 && d < time.Minute {
		return
	}
	f.pulito = adesso
	inizio := adesso.Add(-FrenoCodiciFinestra)
	for k, t := range f.per {
		if t.inCorso == 0 && !adesso.Before(t.fino) && (len(t.sbagliati) == 0 || !t.sbagliati[len(t.sbagliati)-1].After(inizio)) {
			delete(f.per, k)
		}
	}
}

// tenute conta le buste in memoria (per i test).
func (f *frenoCodici) tenute() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.per)
}

// codiceSbagliato trasforma il posto del codice in un errore e, all'inizio di un blocco, scrive in disparte la riga
// security.legacy_code_blocked con la busta e i minuti (giro 200a: il quinto errore non aspetta la scrittura); una riga
// che non si scrive non cambia niente.
func (b *Buste) codiceSbagliato(ctx context.Context, s bustaStorica, c audit.Contesto) {
	if !b.frenoCodici.fallito(s.id, b.o.Adesso()) {
		return
	}
	dopo := context.WithoutCancel(ctx)
	b.disparte(func() {
		_ = b.reg.Registra(dopo, c, "security.legacy_code_blocked", "repair", s.id, "ok",
			map[string]any{"minutes": int(FrenoCodiciBlocco / time.Minute)})
	})
}
