package main

import (
	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// motoreDelSidecar è l'AI del negozio per l'assistente (slice 201e-1, D-217): il supervisore del sidecar
// dell'estrazione con il nome della voce del catalogo della ricetta fissa (apparecchio.Configurazione.ModelloEstrazione).
// Niente di llama-server qui: lo stato, l'indirizzo e il nome valgono per un modello qualsiasi (D-198).
type motoreDelSidecar struct {
	s       *sidecar.Supervisore
	modello string
}

func (m motoreDelSidecar) Stato() assist.StatoLocale {
	st := m.s.Stato()
	return assist.StatoLocale{Fase: faseLocale(st.Fase), Motivo: st.UltimoMotivo}
}

func (m motoreDelSidecar) Indirizzo() string { return m.s.Indirizzo() }

func (m motoreDelSidecar) Modello() string { return m.modello }

// estrazioneSenzaProgramma è il banner del titolare (web.EstrazioneLocale) quando serve è partito senza il programma
// dell'estrazione sul disco (slice 260, D-255). Guarda solo la fase di adesso: c'è finché il sidecar non è pronto, anche se
// il programma rimesso parte e muore, e torna se poi cade. Il file rimesso al suo posto lo trova il supervisore al
// tentativo dopo, senza controlli in più e senza riavviare serve.
type estrazioneSenzaProgramma struct{ s *sidecar.Supervisore }

func (e estrazioneSenzaProgramma) NonDisponibile() bool {
	return e.s.Stato().Fase != sidecar.FasePronto
}

// faseLocale: pronto è «pronta»; il controllo del modello, l'avvio e lo spento sono «in avvio»; l'attesa dopo una
// caduta, l'arresto e una fase nuova sono «giù». Lo spento in serve c'è solo fra l'apertura delle facce e la partenza
// del supervisore (pochi istanti all'accensione) o alla chiusura di GestRip: non è un guasto da far chiamare il
// tecnico. L'attesa invece segue sempre un avvio fallito o una caduta (con il motivo nella pagina): «giù», anche se il
// supervisore riproverà da solo; la frase del dettato dice prima di riprovare fra qualche minuto.
func faseLocale(f sidecar.Fase) assist.FaseLocale {
	switch f {
	case sidecar.FasePronto:
		return assist.LocalePronta
	case sidecar.FaseControllo, sidecar.FaseAvvio, sidecar.FaseSpento:
		return assist.LocaleInAvvio
	}
	return assist.LocaleGiu
}
