package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/L0cutus/gestrip/internal/clientip"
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
//     corrente: mai «Versione sostituita», mai il link alla versione corrente (current_href: nil). Dalla slice 165 la
//     griglia delle foto della corrente, con i link firmati /g/{id}/foto/<nome>?sig=…&exp=… (fotoDellaPaginaFlask);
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
		f.letturaNonRiuscita(r, "pagina del vecchio QR non letta", "tipo", err)
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	default:
		d := f.datiProiezioneGaranzia(g)
		d.Sostituita = false // sempre la corrente (la proiezione lo dice già: qui per costruzione)
		d.Foto = fotoDellaPaginaFlask(r.PathValue("id"), g)
		f.mostraPubblica(w, r, "garanzia", http.StatusOK, d)
	}
}

// fotoDellaPaginaFlask è legacy_photos/2: per ogni foto della corrente il link /g/<id>/foto/<nome>?sig=…&exp=…, con l'id
// del percorso com'è e il nome scritti come ~p scrive un segmento (segmentoPhoenix) e la query come Plug, nell'ordine.
// D-162 (slice 167): una foto il cui nome si ripete nella revisione ha invece /g/<id>/foto/<posizione>?t=…&exp=….
func fotoDellaPaginaFlask(id string, g vendite.PaginaGaranzia) []fotoDellaPagina {
	var v []fotoDellaPagina
	base := "/g/" + segmentoPhoenix(id) + "/foto/"
	for _, x := range g.FotoFlask {
		segmento, firma := segmentoPhoenix(x.NomeFile), "sig"
		if x.PerPosizione {
			segmento, firma = strconv.FormatInt(x.Posizione, 10), "t"
		}
		v = append(v, fotoDellaPagina{Posizione: x.Posizione, Link: base + segmento + "?" +
			queryPlug([]campoNascosto{{firma, x.Firma}, {"exp", g.ScadenzaFotoFlask}})})
	}
	return v
}

// patternFotoGaranziaFlask è la rotta delle foto dei vecchi QR (slice 165, /g/:id/foto/:filename dello standalone).
const patternFotoGaranziaFlask = patternGaranziaFlask + "/foto/{nome}"

// fotoGaranziaFlask è GET /g/{id}/foto/{nome} (legacy_photo/2, slice 165, VEN-29) con media_headers/1: no-store e
// no-referrer (niente X-Robots-Tag), il limite delle foto pubbliche (D-122) prima di guardare firme o database. sig, t ed
// exp si leggono come param/2 (parametroQuery); se sig c'è come testo conta solo sig (la firma sul nome del file),
// altrimenti t (la firma della garanzia, il nome letto come posizione). Le regole stanno in
// internal/vendite/garanzia_flask_foto.go; la risposta è quella delle foto /w/ (rispostaFotoGaranzia): il 404 unico per
// ogni rifiuto, il 500 senza byte se la riga d'audit non si scrive (D-100), con una riga fissa nel registro e il tipo
// dell'errore, senza firme (nessuna riga ERROR se il browser ha annullato la richiesta: letturaNonRiuscita, D-245).
func (f *facciaWeb) fotoGaranziaFlask(w http.ResponseWriter, r *http.Request) {
	intestazioniPubbliche(w)
	if !f.fotoGaranziaConcessa(w, r) {
		return
	}
	if f.vendite == nil {
		f.registro.Error("foto del vecchio QR: vendite assenti")
		Errore(w, r)
		return
	}
	var c vendite.CredenzialeFotoFlask
	c.Sig, c.ConSig = parametroQuery(r.URL.RawQuery, "sig")
	c.T, _ = parametroQuery(r.URL.RawQuery, "t")
	c.Exp, _ = parametroQuery(r.URL.RawQuery, "exp")
	m, err := f.vendite.FotoGaranziaFlask(r.Context(), r.PathValue("id"), r.PathValue("nome"), c, clientip.Di(r))
	if err != nil {
		f.letturaNonRiuscita(r, "foto del vecchio QR non letta", "tipo", err)
	}
	rispostaFotoGaranzia(w, r, m, err)
}
