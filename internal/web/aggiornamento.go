package web

import (
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// AggiornamentoPronto è il controllo degli aggiornamenti da internet di serve (slice 213, D-223): la versione già
// scaricata e verificata, con il suo canale, se c'è. Pronto non legge il disco né la rete: si chiama a ogni pagina.
type AggiornamentoPronto interface {
	Pronto() (versione, canale string, ok bool)
}

// aggiornamentoVista è il banner «c'è un aggiornamento» del titolare.
type aggiornamentoVista struct {
	Versione, Canale string
}

// bannerAggiornamento è il banner per questa richiesta del titolare (il chiamante guarda il ruolo); nil senza una
// versione pronta o senza il controllo.
func (f *facciaWeb) bannerAggiornamento() *aggiornamentoVista {
	if f.aggiornamento == nil {
		return nil
	}
	v, c, ok := f.aggiornamento.Pronto()
	if !ok {
		return nil
	}
	return &aggiornamentoVista{Versione: v, Canale: c}
}

// MessiDaParteInScadenza sono i dati messi da parte dagli aggiornamenti (ritorno automatico e torna-indietro) che
// adesso sono nei 14 giorni prima della cancellazione dei 90 giorni (slice 216a, D-226). InScadenza non legge il disco.
type MessiDaParteInScadenza interface {
	InScadenza(adesso time.Time) []MessaDaParte
}

// MessaDaParte è una voce del banner: Cosa è la cartella o il file (relativo alla cartella dei dati), Versione la
// versione di cui sono i dati ("" se non si sa), Cancellazione il giorno in cui si cancella. NonPrima (solo per la
// pagina «Aggiornamenti», slice 216b) è il giorno prima del quale non si cancella anche senza avviso (zero se non si sa).
type MessaDaParte struct {
	Cosa, Versione string
	Cancellazione  time.Time
	NonPrima       time.Time
}

// messaDaParteVista è una riga del banner, con la data già scritta (ora di Roma).
type messaDaParteVista struct {
	Cosa, Versione, Data string
}

// bannerMessiDaParte è il banner «dati messi da parte in scadenza» per questa richiesta del titolare (il chiamante
// guarda il ruolo); nil senza voci o senza la pulizia. Nessun pulsante «tieni ancora» (D-226): si chiama il tecnico.
func (f *facciaWeb) bannerMessiDaParte() []messaDaParteVista {
	if f.messiDaParte == nil {
		return nil
	}
	var r []messaDaParteVista
	for _, v := range f.messiDaParte.InScadenza(f.orologio.Adesso()) {
		r = append(r, messaDaParteVista{Cosa: v.Cosa, Versione: v.Versione, Data: clock.Locale(v.Cancellazione).Format("02/01/2006")})
	}
	return r
}
