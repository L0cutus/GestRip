package emergenza

import (
	"errors"
	"math"
	"testing"
	"time"
)

// Il riepilogo dell'evento come dati (slice 187, EME-16), come EmergencyDocuments.load/1, summary_filename/1,
// vat_line/1, closing/1, total/2 e amount/1 dello standalone a go-baseline. Tutti i dati sono inventati.

// inventario: EME-16, EME-19
// load/1 per il riepilogo: una sola lettura dà l'evento, le sue righe per numero (gli storni compresi, solo quelle
// dell'evento) e il profilo del negozio (nil senza profilo); un evento che non c'è è ErrEventoNonTrovato, anche a evento
// aperto il riepilogo c'è.
func TestRiepilogoLetto(t *testing.T) {
	r, d := registroProva(t)
	fine := base.Add(time.Hour)
	ev := mettiEvento(t, d, base, &fine, "Prova", ptr("RT-PROVA-1"))
	aperto := mettiEvento(t, d, base.Add(48*time.Hour), nil, "Aperto", nil)
	due := mettiRiga(t, d, ev, 2, 900, 10, "pos", nil, 0, base.Add(20*time.Minute))
	uno := mettiRiga(t, d, ev, 1, 3550, 22, "contanti", ptr("Cliente Prova"), 0, base.Add(10*time.Minute))
	storno := mettiRiga(t, d, ev, 3, -3550, 22, "contanti", nil, uno, base.Add(30*time.Minute))
	mettiRiga(t, d, aperto, 4, 500, 22, "contanti", nil, 0, base.Add(49*time.Hour))

	x, err := r.Riepilogo(ctx, ev)
	if err != nil {
		t.Fatal(err)
	}
	if x.Evento.ID != ev || x.Evento.Fine == nil || x.Evento.Matricola == nil || *x.Evento.Matricola != "RT-PROVA-1" ||
		x.Negozio != nil || len(x.Righe) != 3 || x.Righe[0].ID != uno || x.Righe[1].ID != due || x.Righe[2].ID != storno ||
		x.Righe[2].StornoDi == nil || x.Righe[0].Imponibile != 2910 {
		t.Errorf("riepilogo: %+v", x)
	}
	mettiProfilo(t, r, "Bottega Sintetica", nil, nil, ptr("00000000000"), ptr("SNTBTG00A01H501X"))
	if x, err = r.Riepilogo(ctx, aperto); err != nil || x.Evento.Fine != nil || len(x.Righe) != 1 || x.Negozio == nil ||
		x.Negozio.Nome != "Bottega Sintetica" {
		t.Errorf("evento aperto con il profilo: %+v %v", x, err)
	}
	for _, id := range []int64{ev + 100, 0, -1} {
		if _, err := r.Riepilogo(ctx, id); !errors.Is(err, ErrEventoNonTrovato) {
			t.Errorf("evento %d: %v", id, err)
		}
	}
}

// inventario: EME-16
// I testi del riepilogo: il nome del file (summary_filename/1), la riga sotto il titolo solo con la P.IVA, mai il C.F.
// (vat_line/1), la fine o «(aperto)» (closing/1) e i totali con il punto, sommati con gli storni negativi anche oltre
// int64 (total/2 in Elixir non ha limite: scelta tecnica 6).
func TestTestiRiepilogo(t *testing.T) {
	if n := NomeRiepilogo(5); n != "riepilogo-evento-5.pdf" {
		t.Errorf("nome: %q", n)
	}
	if n := NomeRiepilogo(1234567); n != "riepilogo-evento-1234567.pdf" {
		t.Errorf("nome: %q", n)
	}
	cf := ptr("SNTBTG00A01H501X")
	for _, c := range []struct {
		n    *NegozioDocumenti
		riga string
	}{
		{nil, ""},
		{&NegozioDocumenti{Nome: "B"}, ""},
		{&NegozioDocumenti{Nome: "B", PartitaIVA: ptr(""), CodiceFiscale: cf}, ""},
		{&NegozioDocumenti{Nome: "B", PartitaIVA: ptr("00000000000"), CodiceFiscale: cf}, "P.IVA 00000000000"},
		{&NegozioDocumenti{Nome: "B", PartitaIVA: ptr("00000000000")}, "P.IVA 00000000000"},
	} {
		if got := RigaPartitaIVARiepilogo(c.n); got != c.riga {
			t.Errorf("%+v: %q, atteso %q", c.n, got, c.riga)
		}
	}
	if got := TitoloRiepilogo(nil); got != "Negozio — Riepilogo evento emergenza" {
		t.Errorf("titolo: %q", got)
	}
	if got := TitoloRiepilogo(&NegozioDocumenti{Nome: "Bottega & <Sintetica>"}); got != "Bottega & <Sintetica> — Riepilogo evento emergenza" {
		t.Errorf("titolo: %q", got)
	}
	fine := time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC)
	if got := FineRiepilogo(EventoSalvato{Fine: &fine}); got != "02/07/2026 00:30" {
		t.Errorf("fine: %q", got)
	}
	if got := FineRiepilogo(EventoSalvato{}); got != "(aperto)" {
		t.Errorf("aperto: %q", got)
	}
	for _, c := range []struct {
		valori []int64
		atteso string
	}{
		{nil, "0.00"},
		{[]int64{3550, 900, -3550}, "9.00"},
		{[]int64{-5, -500}, "-5.05"},
		{[]int64{math.MaxInt64, math.MaxInt64}, "184467440737095516.14"},
		{[]int64{math.MinInt64, -1}, "-92233720368547758.09"},
	} {
		if got := TotaleImporto(c.valori); got != c.atteso {
			t.Errorf("%v: %q, atteso %q", c.valori, got, c.atteso)
		}
	}
	if got := TotaleEuro([]int64{3550, -5}); got != "35,45" {
		t.Errorf("TotaleEuro: %q", got)
	}
	if PiedeRiepilogo != "Documento riepilogativo dei corrispettivi registrati durante il fermo del registratore telematico. "+
		"Da trasmettere all'AdE alla riapertura del RT (Procedure di emergenza — Fatture e Corrispettivi)." {
		t.Errorf("piè: %q", PiedeRiepilogo)
	}
}

// inventario: EME-16
// Il titolo del riepilogo con il profilo senza nome è «Negozio — …» come senza profilo (shop_name/1).
func TestTitoloRiepilogoNomeVuoto(t *testing.T) {
	for _, n := range []*NegozioDocumenti{nil, {}, {Nome: ""}} {
		if got := TitoloRiepilogo(n); got != "Negozio — Riepilogo evento emergenza" {
			t.Errorf("%+v: %q", n, got)
		}
	}
	if got := TitoloRiepilogo(&NegozioDocumenti{Nome: "Bottega Sintetica"}); got != "Bottega Sintetica — Riepilogo evento emergenza" {
		t.Errorf("%q", got)
	}
}
