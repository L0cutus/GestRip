package web

import (
	"errors"
	"net/http"

	"github.com/L0cutus/gestrip/internal/vendite"
)

// La pagina dei vecchi QR della garanzia del Flask, GET /g/{id}?t=…&exp=… (slice 164, VEN-28, VEN-30 per /g/), come
// PublicSaleController.legacy/2 dello standalone a go-baseline, sulla faccia pubblica dietro Funnel (scelta tecnica 10:
// sulla interna /g/ non c'è e risponde il 404 di sempre). Le regole (id, firma, scadenza, vendita per id_flask, cestino,
// accesso storico, revisione corrente, riga d'audit con la D-160) stanno in internal/vendite/garanzia_flask.go; qui:
//   - t ed exp si leggono come param/2 (parametroQuery: l'ultima assegnazione vince, «t[]=…» non è un testo e vale
//     come assente); la firma si cerca **solo** in t (un sig= non apre la pagina). Come lo standalone (log: false) il
//     registro delle richieste scrive solo il pattern, mai la query. HEAD come GET, senza corpo;
//   - le intestazioni e la pagina sono quelle di /w/ (page_headers/1, show.html.heex) con la proiezione della revisione
//     corrente: mai «Versione sostituita», mai il link alla versione corrente (current_href: nil). La griglia delle foto
//     (link firmati /g/{id}/foto/…) è della slice 165: fino ad allora la pagina /g/ non ha il riquadro delle foto;
//   - ogni rifiuto, anche un guasto, è il 404 «Documento non disponibile» di RifiutoPubblico, identico al byte; il limite
//     ai tentativi lo conta nella famiglia /g (limiti.go).

// patternGaranziaFlask è la rotta dei vecchi QR del Flask: l'indirizzo è quello stampato nei pacchi, non si cambia.
const patternGaranziaFlask = "GET /g/{id}"

// paginaGaranziaFlask è GET /g/{id} (legacy/2).
func (f *facciaWeb) paginaGaranziaFlask(w http.ResponseWriter, r *http.Request) {
	intestazioniPubbliche(w)
	w.Header().Set("X-Robots-Tag", robotsGaranzia)
	if f.vendite == nil {
		f.registro.Error("pagina del vecchio QR: vendite assenti")
		RifiutoPubblico(w, r, rifiutoDocumento, true)
		return
	}
	firma, _ := parametroQuery(r.URL.RawQuery, "t")
	scad, _ := parametroQuery(r.URL.RawQuery, "exp")
	g, err := f.vendite.PaginaGaranziaFlask(r.Context(), r.PathValue("id"), firma, scad, contestoCliente(r))
	switch {
	case errors.Is(err, vendite.ErrGaranziaNonDisponibile):
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	case err != nil:
		f.registro.Error("pagina del vecchio QR non letta")
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	default:
		d := datiProiezioneGaranzia(g)
		d.Sostituita = false // sempre la corrente (la proiezione lo dice già: qui per costruzione)
		f.mostraPubblica(w, r, "garanzia", http.StatusOK, d)
	}
}
