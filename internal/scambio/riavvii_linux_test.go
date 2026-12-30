package scambio

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// La versione nuova che esce subito con errore (slice 258, D-254): con Restart=on-failure il servizio resta
// «activating» fra un riavvio e l'altro, mai «failed», e NRestarts sale. Dopo RiavviiMassimi riavvii l'attesa della
// NUOVA finisce e parte il ritorno di sempre; ogni altra attesa (la vecchia nel ritorno, la versione di prima nel
// torna-indietro, l'attuale nel rientro) resta com'era, fino al tempo massimo.

// fraDueAvvii è il servizio fra un'uscita con errore e il riavvio dopo, con n riavvii contati da systemd.
func fraDueAvvii(n int) StatoServizio {
	return StatoServizio{Attivo: "activating", Sotto: "auto-restart", Riavvii: n, RiavviiNoti: true}
}

// riavvioInCoda è l'istante in cui systemd ha già contato il riavvio n e il suo processo deve ancora partire.
func riavvioInCoda(n int) StatoServizio {
	return StatoServizio{Attivo: "activating", Sotto: "auto-restart-queued", Riavvii: n, RiavviiNoti: true}
}

// inFunzione è il servizio attivo con il suo processo e n riavvii contati.
func inFunzione(n int) StatoServizio {
	return StatoServizio{Attivo: "active", PID: 4242, Riavvii: n, RiavviiNoti: true}
}

const (
	testoCiclo      = "la versione nuova non resta in funzione: "
	testoAncoraInAv = "la versione nuova era ancora in avvio dopo il tempo massimo"
)

// lettureDellaNuova conta le letture dello stato fatte prima della seconda fermata, cioè nell'attesa della nuova.
func (p *prova) lettureDellaNuova() int {
	n, fermate := 0, 0
	for _, c := range p.chiamate {
		switch c {
		case "ferma":
			if fermate++; fermate == 2 {
				return n
			}
		case "stato":
			n++
		}
	}
	return n
}

// La nuova in un ciclo di riavvii: si torna indietro alla lettura in cui i riavvii contati DURANTE questa attesa sono
// RiavviiMassimi, non prima e non al tempo massimo, e il ritorno è quello di sempre.
func TestNuovaInCicloDiRiavvii(t *testing.T) {
	casi := []struct {
		nome string
		// stati fino alla lettura che decide, compresa; poi la vecchia, attiva.
		stati   []StatoServizio
		riavvii int
		cause   string
	}{
		{"da zero", []StatoServizio{fraDueAvvii(0), fraDueAvvii(1), fraDueAvvii(2), fraDueAvvii(3)}, 3, "da 0 a 3"},
		// Uno stop durante l'attesa del riavvio non azzera NRestarts: si parte già da 3.
		{"base sporca", []StatoServizio{fraDueAvvii(3), fraDueAvvii(4), fraDueAvvii(5), fraDueAvvii(6)}, 3, "da 3 a 6"},
		// Il conto di prima visto un attimo prima dell'azzeramento: vale il minimo, non la prima lettura.
		{"contatore che scende", []StatoServizio{fraDueAvvii(7), fraDueAvvii(0), fraDueAvvii(2), fraDueAvvii(3)}, 3, "da 0 a 3"},
		// Il terzo riavvio contato ma non ancora partito non decide: decide quando è fallito anche quello.
		{"riavvio in coda", []StatoServizio{fraDueAvvii(0), riavvioInCoda(3), fraDueAvvii(3)}, 3, "da 0 a 3"},
		{"salto oltre la soglia", []StatoServizio{fraDueAvvii(1), fraDueAvvii(6)}, 5, "da 1 a 6"},
		// Il minimo si prende da ogni lettura buona, anche con un processo vivo.
		{"minimo con il processo vivo", []StatoServizio{{Attivo: "active", PID: 0, RiavviiNoti: true},
			{Attivo: "activating", PID: 4242, Riavvii: 1, RiavviiNoti: true}, fraDueAvvii(3)}, 3, "da 0 a 3"},
		// Una lettura senza il conto non decide e non sporca il minimo.
		{"una lettura non nota in mezzo", []StatoServizio{fraDueAvvii(2), {Attivo: "activating"}, fraDueAvvii(4), fraDueAvvii(5)},
			3, "da 2 a 5"},
		// Con il processo vivo si aspetta anche oltre la soglia; decide la prima lettura senza processo.
		{"oltre la soglia ma vivo, poi caduto", []StatoServizio{fraDueAvvii(0), {Attivo: "activating", PID: 4242, Riavvii: 3, RiavviiNoti: true},
			fraDueAvvii(3)}, 3, "da 0 a 3"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.a.tempoAvvio = 5 * time.Second // la soglia deve arrivare molto prima
			p.stati = append(slices.Clone(c.stati), inFunzione(0))
			esiti := p.registraEsiti()
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoRitornato, esito, err, fmt.Sprintf("%s%d riavvii in ", testoCiclo, c.riavvii))
			if !strings.Contains(err.Error(), " secondi: ritorno alla versione 1.0.0 con il database di prima") {
				t.Errorf("messaggio %v", err)
			}
			if n := p.lettureDellaNuova(); n != len(c.stati) {
				t.Errorf("deciso dopo %d letture, volute %d", n, len(c.stati))
			}
			if strings.Contains(err.Error(), "tempo massimo") || !strings.Contains(err.Error(), "NRestarts "+c.cause) {
				t.Errorf("causa per il giornale: %v", err)
			}
			// Il ritorno di sempre: stesse chiamate, stessi esiti, database e current di prima.
			if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, append(slices.Clone(giroCompleto[:10:10]), "ferma", "esito", "ferma", "scambia",
				"esito", "avvia", "stato", "salute", "binario", "esito")) {
				t.Errorf("chiamate %v", got)
			}
			if !slices.Equal(*esiti, []string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso, aggiorna.EsitoDatiInMovimento,
				aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato}) {
				t.Errorf("esiti %v", *esiti)
			}
			if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima || p.leggi(t, dopoAtteso) != contenutoNuovo ||
				p.leggi(t, dopoAtteso+"-wal") != walNuovo {
				t.Error("stato dopo il ritorno")
			}
		})
	}
}

// Qualche inciampo e poi la nuova risponde: riuscito. La base sporca da sola non conta mai.
func TestNuovaCheSiRiprende(t *testing.T) {
	for nome, stati := range map[string][]StatoServizio{
		"due riavvii":              {fraDueAvvii(0), fraDueAvvii(1), fraDueAvvii(2), inFunzione(2)},
		"base sporca e subito su":  {fraDueAvvii(3), inFunzione(3)},
		"base sporca, due riavvii": {fraDueAvvii(3), fraDueAvvii(4), fraDueAvvii(5), inFunzione(5)},
		// Un processo vivo, anche in avvio, non si interrompe mai: potrebbe migrare il database.
		"tre riavvii, processo vivo in avvio": {fraDueAvvii(0), {Attivo: "activating", Sotto: "auto-restart", PID: 4242, Riavvii: 3, RiavviiNoti: true},
			{Attivo: "activating", PID: 4242, Riavvii: 9, RiavviiNoti: true}, inFunzione(9)},
		// Solo «activating» è l'attesa di un riavvio.
		"tre riavvii, altri stati": {fraDueAvvii(0), {Attivo: "active", Sotto: "auto-restart", Riavvii: 3, RiavviiNoti: true},
			{Attivo: "inactive", Riavvii: 4, RiavviiNoti: true}, {Attivo: "deactivating", Riavvii: 5, RiavviiNoti: true}, inFunzione(5)},
		"terzo riavvio in coda, poi sana": {fraDueAvvii(0), fraDueAvvii(2), riavvioInCoda(3), riavvioInCoda(3), inFunzione(3)},
		"SubState non noto o sconosciuto": {fraDueAvvii(0), {Attivo: "activating", Riavvii: 3, RiavviiNoti: true},
			{Attivo: "activating", Sotto: "altro", Riavvii: 4, RiavviiNoti: true}, inFunzione(4)},
		// Il conto e lo stato devono venire dalla stessa risposta.
		"tre riavvii, conto non noto": {fraDueAvvii(0), {Attivo: "activating", Sotto: "auto-restart", Riavvii: 9}, {Attivo: "activating", Sotto: "auto-restart"}, inFunzione(9)},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.a.tempoAvvio = 5 * time.Second
			p.stati = stati
			if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
				t.Fatalf("%q %v", esito, err)
			}
			if got := senzaRipetizioni(p.chiamate); !slices.Equal(got, giroCompleto) {
				t.Fatalf("chiamate %v", got)
			}
		})
	}
}

// Tre riavvii già contati ma con la nuova viva che non risponde ancora: si aspetta, la salute decide.
func TestNuovaVivaDopoTreRiavvii(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.tempoAvvio = 5 * time.Second
	p.stati = []StatoServizio{fraDueAvvii(0), inFunzione(3)}
	p.saluteKo = 5
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
}

// Senza il conto dei riavvii (systemd non lo dice, o lo dice male) o con systemctl che non risponde, si aspetta il tempo
// massimo come prima della 258, con il motivo di prima.
func TestRiavviiNonNotiFinoAlTempoMassimo(t *testing.T) {
	for _, c := range []struct {
		nome, motivo string
		stato        StatoServizio
		errore       error
	}{
		{"non noti", testoAncoraInAv, StatoServizio{Attivo: "activating"}, nil},
		{"non noti con un numero", testoAncoraInAv, StatoServizio{Attivo: "activating", Riavvii: 50}, nil},
		{"systemctl non risponde", "la versione nuova non risponde", StatoServizio{}, errFinto},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProva(t)
			p.richiedi(t, "1.3.0")
			p.a.servizio = &servizioInCiclo{Servizio: p.a.servizio, p: p, cadute: map[string]int{"1.3.0": sempre},
				comeInCiclo: func(int) (StatoServizio, error) { return c.stato, c.errore }}
			inizio := time.Now()
			esito, err := p.a.esegui(context.Background())
			p.esitoCon(t, aggiorna.EsitoRitornato, esito, err, c.motivo)
			if time.Since(inizio) < p.a.tempoAvvio {
				t.Error("finita prima del tempo massimo")
			}
			if !strings.Contains(err.Error(), "tempo massimo di") {
				t.Errorf("causa %v", err)
			}
		})
	}
}

// sempre: la versione non smette mai di cadere.
const sempre = -1

// servizioInCiclo è un servizio che, con current sulle versioni di cadute, cade e si riavvia: per tante letture dello stato
// dice «activating» senza processo con un riavvio in più ogni volta, poi (se non è sempre) parte davvero. Il conto non
// si azzera fra una versione e l'altra, come in systemd dopo uno stop durante l'attesa del riavvio.
type servizioInCiclo struct {
	Servizio
	p       *prova
	cadute  map[string]int
	riavvii int
	// letture fatte in ciclo, per versione.
	letture map[string]int
	// comeInCiclo, se c'è, dà la risposta al posto di fraDueAvvii.
	comeInCiclo func(n int) (StatoServizio, error)
}

func (s *servizioInCiclo) Stato(ctx context.Context) (StatoServizio, error) {
	st, err := s.Servizio.Stato(ctx)
	if err != nil {
		return st, err
	}
	c, err := aggiorna.Corrente(s.p.a.radice)
	if err != nil {
		return st, err
	}
	v := c.String()
	if n := s.cadute[v]; n == sempre || s.letture[v] < n {
		if s.letture == nil {
			s.letture = map[string]int{}
		}
		s.letture[v]++
		s.riavvii++
		if s.comeInCiclo != nil {
			return s.comeInCiclo(s.riavvii)
		}
		return fraDueAvvii(s.riavvii), nil
	}
	return inFunzione(s.riavvii), nil
}

// cadutePrimaDiPartire è ben oltre la soglia: dove è spenta non deve cambiare niente.
const cadutePrimaDiPartire = 4 * RiavviiMassimi

// Nel ritorno la vecchia è l'ultima rete: anche se cade molte volte la si aspetta, e se poi risponde è «ritornato».
func TestRitornoSenzaSogliaDeiRiavvii(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.tempoAvvio = 5 * time.Second
	s := &servizioInCiclo{Servizio: p.a.servizio, p: p, cadute: map[string]int{"1.3.0": sempre, "1.0.0": cadutePrimaDiPartire}}
	p.a.servizio = s
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRitornato, esito, err, testoCiclo+"3 riavvii")
	if s.letture["1.3.0"] != RiavviiMassimi+1 || s.letture["1.0.0"] != cadutePrimaDiPartire {
		t.Fatalf("letture in ciclo %v", s.letture)
	}
}

// La vecchia che cade sempre: si aspetta tutto il tempo massimo, poi «fallito» come prima della 258. Il motivo resta
// quello della nuova.
func TestRitornoVecchiaInCicloFinoAlTempoMassimo(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	p.a.tempoAvvio = time.Second
	p.a.servizio = &servizioInCiclo{Servizio: p.a.servizio, p: p, cadute: map[string]int{"1.3.0": sempre, "1.0.0": sempre}}
	inizio := time.Now()
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, "ma la versione di prima non risponde: servizio fermato")
	if time.Since(inizio) < p.a.tempoAvvio {
		t.Fatal("la vecchia non è stata aspettata fino al tempo massimo")
	}
	if s, _ := p.stato(t); !strings.HasPrefix(s.UltimoScambio.Messaggio, testoCiclo) {
		t.Fatalf("messaggio %q", s.UltimoScambio.Messaggio)
	}
}

// Nel torna-indietro la versione di prima si aspetta come sempre: se dopo molte cadute risponde è «ritornato», senza
// rientro (un torna-indietro non si riprova).
func TestTornaIndietroSenzaSogliaDeiRiavvii(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.tempoAvvio = 5 * time.Second
	esiti := p.registraEsiti()
	s := &servizioInCiclo{Servizio: p.a.servizio, p: p.prova, cadute: map[string]int{"1.0.0": cadutePrimaDiPartire}}
	p.a.servizio = s
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
	if s.letture["1.0.0"] != cadutePrimaDiPartire ||
		!slices.Equal(*esiti, []string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato}) {
		t.Fatalf("letture %v, esiti %v", s.letture, *esiti)
	}
}

// Nel rientro l'attuale è l'ultima rete. La versione di prima cade sempre: rientro solo dopo il tempo massimo; poi
// l'attuale cade molte volte e risponde: «rientrato».
func TestRientroSenzaSogliaDeiRiavvii(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.tempoAvvio = time.Second // comprende le cadute dell'attuale, una ogni millisecondo circa
	esiti := p.registraEsiti()
	s := &servizioInCiclo{Servizio: p.a.servizio, p: p.prova, cadute: map[string]int{"1.0.0": sempre, "1.3.0": cadutePrimaDiPartire}}
	p.a.servizio = s
	inizio := time.Now()
	esito, err := p.a.esegui(context.Background())
	p.esitoCon(t, aggiorna.EsitoRientrato, esito, err, "GestRip è di nuovo sulla versione 1.3.0")
	if time.Since(inizio) < p.a.tempoAvvio {
		t.Error("la versione di prima non è stata aspettata fino al tempo massimo")
	}
	if s.letture["1.3.0"] != cadutePrimaDiPartire || !slices.Equal(*esiti,
		[]string{aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoDatiInMovimento, aggiorna.EsitoRientroInCorso, aggiorna.EsitoRientrato}) {
		t.Fatalf("letture %v, esiti %v", s.letture, *esiti)
	}
	if strings.Contains(err.Error(), "NRestarts") {
		t.Fatalf("soglia accesa: %v", err)
	}
}

// L'errore del ciclo: riconoscibile, con il motivo per lo stato e il titolare e i numeri per il giornale di systemd.
func TestErroreDelCiclo(t *testing.T) {
	err := error(&erroreCiclo{da: 2, a: 5, dopo: 92*time.Second + 400*time.Millisecond})
	var e *erroreCiclo
	if !errors.As(fmt.Errorf("fuori: %w", err), &e) {
		t.Fatal("non riconosciuto")
	}
	if m := e.motivo(); m != "la versione nuova non resta in funzione: 3 riavvii in 92 secondi" {
		t.Errorf("motivo %q", m)
	}
	if s := e.Error(); s != "ciclo di riavvii: NRestarts da 2 a 5, servizio «activating» senza processo" {
		t.Errorf("errore %q", s)
	}
}
