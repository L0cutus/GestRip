package ratelimit

import (
	"sync"
	"testing"
	"time"
)

// Il limite delle foto delle pagine pubbliche (D-122, slice 145): tutte le richieste per indirizzo,
// RichiesteFoto in FinestraFoto, senza blocco.

// inventario: CLI-21
// Passano esattamente RichiesteFoto richieste nella finestra; la successiva no, e solo il primo
// rifiuto lo dice; un altro indirizzo non si tocca; appena la più vecchia esce dalla finestra ne
// passa una, e le rifiutate non hanno contato.
func TestFotoLimitePerIndirizzo(t *testing.T) {
	l, o := nuovo()
	for i := 1; i <= RichiesteFoto; i++ {
		if i == 2 {
			o.Sposta(time.Second) // la prima resta più vecchia delle altre
		}
		if passa, _ := l.Foto("203.0.113.1"); !passa {
			t.Fatalf("richiesta %d rifiutata", i)
		}
	}
	if passa, primo := l.Foto("203.0.113.1"); passa || !primo {
		t.Fatalf("oltre il limite: passa %v primo %v", passa, primo)
	}
	for range 50 {
		if passa, primo := l.Foto("203.0.113.1"); passa || primo {
			t.Fatalf("rifiuti dopo il primo: passa %v primo %v", passa, primo)
		}
	}
	if passa, _ := l.Foto("203.0.113.2"); !passa {
		t.Error("un altro indirizzo rifiutato")
	}
	// La prima esce: ne passa una sola (le 51 rifiutate non contano).
	o.Sposta(FinestraFoto - time.Second)
	if passa, _ := l.Foto("203.0.113.1"); !passa {
		t.Fatal("la finestra liberata non lascia passare")
	}
	if passa, primo := l.Foto("203.0.113.1"); passa || !primo {
		t.Errorf("di nuovo pieno: passa %v primo %v", passa, primo)
	}
	// Tutta la finestra dopo: si riparte da zero.
	o.Sposta(FinestraFoto)
	for i := 1; i <= RichiesteFoto; i++ {
		if passa, _ := l.Foto("203.0.113.1"); !passa {
			t.Fatalf("dopo la finestra, richiesta %d rifiutata", i)
		}
	}
}

// inventario: CLI-21
// Una giornata realistica dietro un solo indirizzo resta sotto il limite: tre clienti (lo stesso
// indirizzo dell'operatore mobile) aprono ognuno una pagina con 40 foto (40 miniature e 40 foto
// grandi) e la ricaricano una volta nello stesso minuto, e un'oreficeria apre il lotto da 100 buste.
func TestFotoGalleriaRealisticaSottoIlLimite(t *testing.T) {
	l, o := nuovo()
	richieste := 3*2*(40+40) + 100
	if richieste >= RichiesteFoto {
		t.Fatalf("la galleria di prova (%d) non sta sotto il limite (%d)", richieste, RichiesteFoto)
	}
	for i := range richieste {
		if i%10 == 0 {
			o.Sposta(time.Second) // tutto dentro lo stesso minuto
		}
		if passa, _ := l.Foto("198.51.100.4"); !passa {
			t.Fatalf("richiesta %d di %d rifiutata", i+1, richieste)
		}
	}
}

// inventario: CLI-21
// Insieme: da 2·RichiesteFoto richieste contemporanee passano esattamente RichiesteFoto (per -race).
func TestFotoRichiesteInsieme(t *testing.T) {
	l, _ := nuovo()
	var wg sync.WaitGroup
	var mu sync.Mutex
	passate, primi := 0, 0
	for range 2 * RichiesteFoto {
		wg.Go(func() {
			passa, primo := l.Foto("ip")
			mu.Lock()
			defer mu.Unlock()
			if passa {
				passate++
			}
			if primo {
				primi++
			}
		})
	}
	wg.Wait()
	if passate != RichiesteFoto || primi != 1 {
		t.Errorf("passate %d, primi rifiuti %d", passate, primi)
	}
}

// La pulizia toglie gli indirizzi senza richieste nella finestra; l'orologio tornato indietro non
// lascia richieste «nel futuro» a tenere pieno il limite.
func TestFotoPuliziaEOrologioIndietro(t *testing.T) {
	l, o := nuovo()
	for range RichiesteFoto {
		l.Foto("a")
	}
	l.Foto("b")
	if n := l.quanteFoto(); n != 2 {
		t.Fatalf("indirizzi tenuti: %d", n)
	}
	o.Sposta(FinestraFoto + time.Second)
	l.Foto("c")
	if n := l.quanteFoto(); n != 1 {
		t.Errorf("dopo la pulizia: %d indirizzi", n)
	}
	for range RichiesteFoto {
		l.Foto("d")
	}
	o.Sposta(-time.Hour)
	if passa, _ := l.Foto("d"); !passa {
		t.Error("con l'orologio indietro le richieste «future» tengono pieno il limite")
	}
}
