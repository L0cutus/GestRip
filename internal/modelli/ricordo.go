package modelli

import (
	"context"
	"sync"
)

// Ricordo tiene in memoria, nel processo e mai su file, l'ultima verifica completa di un modello (slice 203, D-206):
// il sidecar dell'estrazione verifica il modello prima di ogni avvio, e rifare lo SHA-256 di qualche GB a ogni
// tentativo costerebbe minuti di CPU e disco. Alla prima chiamata (cioè a ogni partenza di GestRip) la verifica è
// sempre completa; dopo, lo SHA-256 si rifà solo se cambia uno fra dispositivo, inode, dimensione, ora di modifica e
// ora di cambio (ctime) del file, presi con f.Stat() del file aperto, o se si chiede un'altra voce o un'altra
// cartella. Si ricordano Buono e ImprontaDiversa (revisione M1: un file rovinato e fermo non si ricalcola a ogni
// tentativo); gli altri stati costano solo uno stat e si guardano ogni volta. Un errore o un file cambiato durante il
// calcolo (chiave diversa fra prima e dopo, sullo stesso descrittore) non si ricordano. Fuori da Linux non ricorda
// niente.
//
// Il valore zero è pronto; si usa da una goroutine alla volta (il supervisore).
type Ricordo struct {
	mu       sync.Mutex
	pieno    bool
	stato    Stato
	chiave   chiaveFile
	cartella string
	voce     Voce
	// calcoli conta gli SHA-256 calcolati (per i test).
	calcoli int
	// dopoIlCalcolo, se c'è, gira fra il calcolo e lo stat «dopo» (per i test).
	dopoIlCalcolo func()
}

// Verifica è Verifica con il ricordo.
func (r *Ricordo) Verifica(ctx context.Context, cartella string, v Voce) (Stato, error) {
	ricordato := func(k chiaveFile) (Stato, bool) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.pieno && r.chiave == k && r.cartella == cartella && r.voce == v {
			return r.stato, true
		}
		r.pieno = false
		r.calcoli++
		return 0, false
	}
	st, k, vale, err := verifica(ctx, cartella, v, ricordato, r.dopoIlCalcolo)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err == nil && vale && (st == Buono || st == ImprontaDiversa) {
		r.pieno, r.stato, r.chiave, r.cartella, r.voce = true, st, k, cartella, v
	}
	return st, err
}
