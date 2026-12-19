package main

import (
	"testing"

	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// Le fasi del supervisore come le vede il negozio (slice 201e-1, D-217): il controllo del modello prima dell'avvio (lo
// SHA-256 di qualche GB) è già «in avvio», e così lo spento (il supervisore non ancora partito); l'attesa dopo una
// caduta e l'arresto sono «giù», come una fase che non c'è.
func TestFaseLocale(t *testing.T) {
	for f, want := range map[sidecar.Fase]assist.FaseLocale{
		sidecar.FasePronto: assist.LocalePronta, sidecar.FaseControllo: assist.LocaleInAvvio, sidecar.FaseAvvio: assist.LocaleInAvvio,
		sidecar.FaseAttesa: assist.LocaleGiu, sidecar.FaseSpento: assist.LocaleInAvvio, sidecar.FaseArresto: assist.LocaleGiu,
		sidecar.Fase("nuova"): assist.LocaleGiu,
	} {
		if got := faseLocale(f); got != want {
			t.Errorf("%q: %q, voglio %q", f, got, want)
		}
	}
}

// L'adattatore dà l'indirizzo del supervisore, il nome del modello del catalogo e lo stato con il motivo del
// supervisore; un supervisore non ancora partito (serve fra l'apertura delle facce e i lavori) è «in avvio».
func TestMotoreDelSupervisore(t *testing.T) {
	sup, err := sidecar.Nuovo(sidecar.Comando{Nome: "estrazione", Programma: "/opt/prova/llama-server",
		Argomenti: []string{"--port", sidecar.SegnapostoPorta}, Porta: 27311}, sidecar.Tempi{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var m assist.MotoreLocale = motoreDelSidecar{s: sup, modello: "prova-0.8b"}
	if m.Indirizzo() != "http://127.0.0.1:27311" || m.Modello() != "prova-0.8b" {
		t.Errorf("motore %q %q", m.Indirizzo(), m.Modello())
	}
	if st := m.Stato(); st != (assist.StatoLocale{Fase: assist.LocaleInAvvio}) {
		t.Errorf("stato %+v", st)
	}
}
