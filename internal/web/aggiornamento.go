package web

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
