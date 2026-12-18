package sidecar

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// ErrPortaOccupata: sulla porta del comando ascolta già qualcuno, il figlio non parte.
var ErrPortaOccupata = errors.New("porta già occupata su 127.0.0.1")

// Processo è un figlio partito una volta sola, senza supervisore e senza nuovi avvii (slice 205: il candidato del
// modello, che `gestrip verifica-modello -candidato` accende per una corsa e poi spegne). Come per il supervisore:
// ambiente solo quello del comando, cartella «/», niente standard input né output, gruppo di processi suo e, su
// Linux, SIGKILL se GestRip muore (Pdeathsig).
type Processo struct {
	f       *figlio
	arresto time.Duration
	fermo   sync.Once
}

// AvviaUnaVolta fa partire c e aspetta che sia pronto: la salute dà 200 e sulla porta ascolta solo il gruppo del
// figlio, su 127.0.0.1, entro t.Avvio (controlli ogni t.PassoAvvio). nice > 0 abbassa la priorità del figlio; se non
// si può, il figlio parte lo stesso e il secondo valore dice l'errore. Una porta già occupata dà ErrPortaOccupata
// senza avviare niente. Un figlio che esce, che non risponde in tempo o un ctx finito danno un errore a figlio
// fermato e raccolto (gruppo compreso): con l'errore non resta mai un processo. L'errore è un Motivo fisso, mai il
// testo di exec (contiene il percorso), tranne ctx.Err().
func AvviaUnaVolta(ctx context.Context, c Comando, t Tempi, nice int) (*Processo, error, error) {
	if err := c.Controlla(); err != nil {
		return nil, nil, err
	}
	if c.Salute == "" {
		c.Salute = SaluteDiDefault
	}
	c.Ambiente = append([]string{}, c.Ambiente...)
	t = t.conDefault()
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if portaLibera(c.Porta) != nil {
		return nil, nil, ErrPortaOccupata
	}
	f, errNice, err := avviaCon(c, nice)
	if err != nil {
		return nil, errNice, Motivo("il programma non parte (" + genereAvvio(err) + ")")
	}
	p := &Processo{f: f, arresto: t.Arresto}
	s := &Supervisore{c: c, t: t, ascolto: ascoltoDelGruppo, salute: &http.Client{
		Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Timeout:       t.Risposta,
	}}
	ctxF, annulla := context.WithCancel(ctx)
	defer annulla()
	go func() {
		select {
		case <-f.uscito:
			annulla()
		case <-ctxF.Done():
		}
	}()
	inizio := clock.Parti()
	for {
		if s.sano(ctxF) {
			if ok, _ := s.ascolto(c.Porta, f.pid); ok {
				return p, errNice, nil
			}
		}
		var motivo error
		switch {
		case ctx.Err() != nil:
			motivo = ctx.Err()
		case p.finito():
			motivo = Motivo("il server è uscito durante l'avvio (" + f.esito() + ")")
		case inizio.Trascorso() >= t.Avvio:
			motivo = Motivo("il server non è pronto entro " + t.Avvio.String())
		case !clock.Aspetta(ctxF, t.PassoAvvio):
			continue // ctx finito o figlio uscito: lo dice il giro dopo
		default:
			continue
		}
		p.Ferma()
		return nil, errNice, motivo
	}
}

// Pid è il pid del figlio.
func (p *Processo) Pid() int { return p.f.pid }

// Uscito si chiude quando il figlio è uscito ed è stato raccolto.
func (p *Processo) Uscito() <-chan struct{} { return p.f.uscito }

func (p *Processo) finito() bool { return p.f.finito() }

// Vivo dice se il figlio non è uscito: né raccolto né morto in attesa di essere raccolto (zombie, su Linux).
func (p *Processo) Vivo() bool { return !p.f.finito() && !morto(p.f.pid) }

// Ferma chiude il figlio come il supervisore (SIGTERM al gruppo, SIGKILL dopo Tempi.Arresto, poi SIGKILL al gruppo
// per i nipoti) e torna a figlio raccolto. Dice solo se il figlio era vivo (Vivo) all'inizio dell'arresto, non se
// l'uscita è quella del nostro arresto: per quello c'è FermaNostra (D-211). Si può chiamare più volte: ferma solo la
// prima, le altre danno falso.
func (p *Processo) Ferma() bool {
	vivo := false
	p.fermo.Do(func() {
		vivo = p.Vivo()
		p.f.ferma(p.arresto)
	})
	return vivo
}

// FermaNostra è Ferma (stesso arresto, una volta sola) che dice se l'uscita del figlio è quella del nostro arresto
// secondo D-211, dallo stato della wait e non da Vivo: è nostra solo se il figlio non stava già uscendo quando
// l'arresto è cominciato (né raccolto, né zombie, né con PF_EXITING) e poi è morto per il SIGTERM o il SIGKILL che
// gli abbiamo mandato, o è uscito con codice 0 dopo il nostro SIGTERM. Tutto il resto (un altro codice, un altro
// segnale, un'uscita cominciata prima del nostro segnale, un figlio non raccolto) è un figlio caduto da solo.
// Limite: un figlio che comincia a uscire da solo con codice 0 fra il controllo e il nostro kill (microsecondi)
// passa per nostro; con un codice diverso da 0 resta caduto da solo. Le chiamate dopo la prima danno falso.
func (p *Processo) FermaNostra() bool {
	nostra := false
	p.fermo.Do(func() {
		prima := p.f.finito() || inUscitaDi(p.f.pid)
		p.f.ferma(p.arresto)
		nostra = p.f.nostra(prima)
	})
	return nostra
}

// inUscitaDi è inUscita (variabile solo perché i test la sostituiscono, slice 205b).
var inUscitaDi = inUscita

// Esito è il codice d'uscita o il segnale del figlio raccolto.
func (p *Processo) Esito() string { return p.f.esito() }
