package buste

import (
	"errors"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/firmeflask"
)

// Il freno dei codici ?pw= dei vecchi link della app Flask (slice 200, D-195, solo Go): il codice breve si può
// provare a tentativi, così per ogni busta bastano FrenoCodiciTentativi codici sbagliati in un'ora (finestra che
// scorre) per fermare i codici di quella busta per FrenoCodiciBlocco. Fermata, anche il codice giusto ha la stessa
// risposta di uno sbagliato (ErrBustaNonTrovata, la riga repair.legacy_public_denied senza busta); i link firmati
// (?t=&exp=) non si possono indovinare e restano aperti. All'inizio del blocco una riga
// security.legacy_code_blocked con la busta.

// inventario: CLI-16
func TestFrenoCodiciStorici(t *testing.T) {
	b, d, o := prova(t)
	c := storica(t, b, "46/26", "0046/26", nil)
	altra := storica(t, b, "47/26", "0047/26", nil)
	if FrenoCodiciTentativi != 5 || FrenoCodiciBlocco != time.Hour {
		t.Fatalf("freno: %d %v", FrenoCodiciTentativi, FrenoCodiciBlocco)
	}
	for i := 1; i <= 4; i++ {
		if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO"), chi); !errors.Is(err, ErrBustaNonTrovata) {
			t.Fatalf("sbagliato %d: %v", i, err)
		}
		o.Sposta(10 * time.Minute)
	}
	// Quattro sbagliati: il giusto apre ancora.
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); err != nil {
		t.Fatalf("giusto dopo quattro sbagliati: %v", err)
	}
	if n := contaAzione(t, b, "security.legacy_code_blocked"); n != 0 {
		t.Fatalf("blocco prima del quinto: %d", n)
	}
	// Il quinto nell'ora blocca: il giusto ha la risposta dello sbagliato, anche sulla conversazione e sui messaggi.
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO2"), chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Fatalf("quinto: %v", err)
	}
	if g := ultimoAudit(t, d, "security.legacy_code_blocked"); g != "security.legacy_code_blocked|repair|"+itoa(c.ID)+"|ok|{\"minutes\":60}" {
		t.Errorf("riga del blocco: %q", g)
	}
	negati := contaAzione(t, b, "repair.legacy_public_denied")
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("giusto da bloccata: %v", err)
	}
	if contaAzione(t, b, "repair.legacy_public_denied") != negati+1 {
		t.Error("il giusto da bloccata non scrive il rifiuto come uno sbagliato")
	}
	if _, err := b.ConversazioneStorica(ctx, "0046/26", credCodice("CODICE"), chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("conversazione da bloccata: %v", err)
	}
	// Gli sbagliati durante il blocco non lo allungano e non scrivono un altro inizio.
	for range 10 {
		_, _ = b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO"), chi)
	}
	if n := contaAzione(t, b, "security.legacy_code_blocked"); n != 1 {
		t.Errorf("righe di inizio blocco: %d", n)
	}
	// L'altra busta e il link firmato della stessa non sono toccati.
	if _, err := b.PaginaStorica(ctx, "0047/26", credCodice("CODICE"), chi); err != nil {
		t.Errorf("altra busta %d: %v", altra.ID, err)
	}
	b.ConSegretoFlask(firmeflask.Nuovo(segretoProva))
	exp := o.Adesso().Unix() + 600
	if _, err := b.PaginaStorica(ctx, "46/26", credFirma(firmaStatoProva("46/26", exp), exp), chi); err != nil {
		t.Errorf("link firmato da bloccata: %v", err)
	}
	// Un'ora dopo il quinto il giusto apre di nuovo, e il conteggio riparte da zero.
	o.Sposta(time.Hour - time.Second)
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("un secondo prima della fine: %v", err)
	}
	o.Sposta(time.Second)
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); err != nil {
		t.Errorf("a fine blocco: %v", err)
	}
	for i := 1; i <= 4; i++ {
		_, _ = b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO"), chi)
	}
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); err != nil {
		t.Errorf("dopo il blocco, quattro sbagliati nuovi: %v", err)
	}
}

// inventario: CLI-16
// La finestra scorre: cinque sbagliati in più di un'ora non bloccano; una busta che non c'è e un link senza ?pw= non
// contano.
func TestFrenoCodiciStoriciFinestra(t *testing.T) {
	b, _, o := prova(t)
	storica(t, b, "46/26", "0046/26", nil)
	for range 4 {
		_, _ = b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO"), chi)
	}
	o.Sposta(time.Hour + time.Second)
	_, _ = b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO"), chi)
	for range 10 {
		_, _ = b.PaginaStorica(ctx, "0046/26", CredenzialeStorica{}, chi)
		_, _ = b.PaginaStorica(ctx, "0099/26", credCodice("ALTRO"), chi)
	}
	if n := b.frenoCodici.tenute(); n != 1 {
		t.Errorf("buste tenute in memoria: %d", n)
	}
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); err != nil {
		t.Errorf("giusto: %v", err)
	}
	if n := contaAzione(t, b, "security.legacy_code_blocked"); n != 0 {
		t.Errorf("blocchi: %d", n)
	}
}

// Il freno è un'unica operazione per richiesta, come ratelimit.Prenota (giro 200a): ogni verifica del codice prenota un
// posto (errori della finestra più verifiche in corso, al più FrenoCodiciTentativi), restituito se il codice è giusto e
// trasformato in errore se è sbagliato. Con cinquanta richieste insieme sulla stessa busta passano a verificare
// esattamente cinque codici; le altre hanno la risposta dello sbagliato senza verifica, e il blocco parte una volta.
func TestFrenoCodiciInParallelo(t *testing.T) {
	f := &frenoCodici{}
	adesso := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		passati int
	)
	via := make(chan struct{})
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-via
			if f.prenota(7, adesso) {
				mu.Lock()
				passati++
				mu.Unlock()
			}
		}()
	}
	close(via)
	wg.Wait()
	if passati != FrenoCodiciTentativi {
		t.Fatalf("verifiche insieme: %d", passati)
	}
	blocchi := 0
	for range passati {
		if f.fallito(7, adesso) {
			blocchi++
		}
	}
	if blocchi != 1 || f.prenota(7, adesso) {
		t.Errorf("blocchi %d, ancora prenotabile da bloccata", blocchi)
	}
	// Un posto restituito (codice giusto) non conta: quattro errori e un giusto lasciano un posto libero.
	g := &frenoCodici{}
	for range 4 {
		g.prenota(8, adesso)
		g.fallito(8, adesso)
	}
	if !g.prenota(8, adesso) {
		t.Fatal("quinto posto")
	}
	g.restituisci(8)
	if !g.prenota(8, adesso) || g.prenota(8, adesso) {
		t.Error("posti dopo una restituzione")
	}
}

// Le richieste vere in parallelo: dieci codici sbagliati insieme sulla stessa busta scrivono un solo inizio di blocco,
// e il codice giusto dopo ha la risposta dello sbagliato.
func TestFrenoCodiciStoriciInParallelo(t *testing.T) {
	b, _, _ := prova(t)
	storica(t, b, "46/26", "0046/26", nil)
	var wg sync.WaitGroup
	for i := range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = b.PaginaStorica(ctx, "0046/26", credCodice("ALTRO"+strconv.Itoa(i)), chi)
		}()
	}
	wg.Wait()
	if n := contaAzione(t, b, "security.legacy_code_blocked"); n != 1 {
		t.Errorf("inizi di blocco: %d", n)
	}
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("giusto dopo il blocco: %v", err)
	}
}

// La pulizia delle buste finite gira al più una volta al minuto, come Limitatore.pulisci: toglie le buste senza blocco,
// senza errori nella finestra e senza verifiche in corso.
func TestFrenoCodiciPulizia(t *testing.T) {
	f := &frenoCodici{}
	t0 := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	f.prenota(1, t0)
	f.fallito(1, t0)
	t1 := t0.Add(FrenoCodiciFinestra + time.Second)
	f.prenota(2, t1) // pulisce: la 1 non ha più errori nella finestra
	f.restituisci(2)
	if n := f.tenute(); n != 1 {
		t.Fatalf("dopo la prima pulizia: %d", n)
	}
	f.prenota(3, t1.Add(30*time.Second)) // meno di un minuto: la 2, finita, resta
	if n := f.tenute(); n != 2 {
		t.Fatalf("prima del minuto: %d", n)
	}
	f.prenota(4, t1.Add(61*time.Second)) // un minuto dopo: via la 2; la 3 ha una verifica in corso e resta
	if n := f.tenute(); n != 2 {
		t.Errorf("dopo il minuto: %d", n)
	}
}

// Il confine della finestra (prove di mutazione della slice 200): un errore di un'ora esatta fa è già fuori, uno di un
// nanosecondo meno conta ancora.
func TestFrenoCodiciConfineDellaFinestra(t *testing.T) {
	t0 := time.Date(2026, 10, 30, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		dopo   time.Duration
		blocca bool
	}{{time.Hour, false}, {time.Hour - time.Nanosecond, true}} {
		var f frenoCodici
		for range FrenoCodiciTentativi - 1 {
			if !f.prenota(1, t0) || f.fallito(1, t0) {
				t.Fatal("blocco prima del quinto")
			}
		}
		adesso := t0.Add(c.dopo)
		// Una pulizia di mezzo minuto prima (un'altra busta) lascia la busta 1, che ha errori nella finestra, e fa
		// saltare quella del passo dopo: il confine lo decide prenota, non pulisci.
		if !f.prenota(2, adesso.Add(-30*time.Second)) {
			t.Fatal("altra busta")
		}
		f.restituisci(2)
		if !f.prenota(1, adesso) {
			t.Fatalf("%v: posto negato", c.dopo)
		}
		if got := f.fallito(1, adesso); got != c.blocca {
			t.Errorf("%v dopo quattro errori, il quinto blocca: %v", c.dopo, got)
		}
	}
}

// Un ?pw= sbagliato con una firma giusta apre la pagina e restituisce il posto del codice (prove di mutazione della
// slice 200): dopo più di FrenoCodiciTentativi aperture così, il codice giusto da solo apre ancora e non c'è blocco.
func TestFrenoCodiciFirmaGiustaRestituisceIlPosto(t *testing.T) {
	b, _, o := prova(t)
	storica(t, b, "46/26", "0046/26", nil)
	b.ConSegretoFlask(firmeflask.Nuovo(segretoProva))
	exp := o.Adesso().Unix() + 600
	cred := credFirma(firmaStatoProva("46/26", exp), exp)
	cred.Codice, cred.ConCodice = "ALTRO", true
	for i := range FrenoCodiciTentativi + 2 {
		if _, err := b.PaginaStorica(ctx, "46/26", cred, chi); err != nil {
			t.Fatalf("firma giusta con codice sbagliato %d: %v", i, err)
		}
	}
	if _, err := b.PaginaStorica(ctx, "0046/26", credCodice("CODICE"), chi); err != nil {
		t.Errorf("codice giusto dopo le aperture con la firma: %v", err)
	}
	if n := contaAzione(t, b, "security.legacy_code_blocked"); n != 0 {
		t.Errorf("blocchi: %d", n)
	}
}
