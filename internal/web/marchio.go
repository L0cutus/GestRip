package web

// Il logo e le icone del negozio in lettura (slice 170, ADM-05 e ADM-07): BrandingController.logo/2,
// icon_192/2 e icon_512/2 dello standalone (go-baseline, router.ex:69-71), fuori da ogni pipeline e senza
// sessione. Le tre rotte stanno su tutte e due le facce (scelta tecnica 10 del piano T4.15): il logo è nella
// barra delle pagine interne e nella conversazione della pagina del cliente, le icone nel manifest e nella
// testa di ogni pagina.
//
//   - I byte vengono dalla riga di immagini_negozio e dall'archivio dei media, cercati solo per chiave e
//     ricontrollati a ogni lettura (buste.LeggiImmagineNegozio): nessun percorso dal client, nessun file fuori
//     dall'archivio. La query (?v=) non conta.
//   - Rovinati o mancanti: 503 senza corpo né tipo (send_resp(conn, 503, "")), con la cache di Plug.
//   - Senza riga: le immagini di ripiego del binario. Per il logo l'icona di GestRip da 192 (D-165): lo
//     standalone serve images/logo.svg, il marchio di Phoenix rimasto dal modello di partenza.
//   - Il tipo è quello salvato con il charset (put_resp_content_type lo aggiunge anche a un'immagine) e la
//     cache «public, max-age=300, must-revalidate»: un logo nuovo si vede al più dopo 5 minuti, subito con un
//     indirizzo con la versione (buste.VersioneLogo, la sezione del logo della 171). Come lo standalone,
//     niente intestazioni delle pagine (nosniff compreso): la rotta è fuori da :browser.

import (
	"errors"
	"net/http"

	"github.com/L0cutus/gestrip/internal/buste"
)

// indirizzoLogo è l'indirizzo del logo nella barra e nella conversazione, senza versione come nello standalone.
const indirizzoLogo = "/branding/logo.jpg"

// cacheImmagineNegozio è la cache di BrandingController.bytes/3.
const cacheImmagineNegozio = "public, max-age=300, must-revalidate"

// serviImmagineNegozio è BrandingController.serve/4 per l'immagine tipo, con il file di ripiego del binario.
func (f *facciaWeb) serviImmagineNegozio(tipo, ripiego string) http.HandlerFunc {
	corpoRipiego := leggiStatico(ripiego)
	return func(w http.ResponseWriter, r *http.Request) {
		im, ok, err := f.buste.LeggiImmagineNegozio(r.Context(), tipo)
		switch {
		case errors.Is(err, buste.ErrImmagineGuasta):
			f.registro.Warn("immagine del negozio guasta", "tipo", tipo)
			h := w.Header()
			h["Content-Type"] = nil // send_resp senza tipo, e niente sniffing di net/http
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		case err != nil:
			// «tipo» è quale immagine, come nella riga di sopra: il tipo dell'errore ha un altro nome.
			f.letturaNonRiuscita(r, "immagine del negozio non letta", "errore_tipo", err, "tipo", tipo)
			Errore(w, r)
			return
		case !ok:
			serviByteImmagine(w, "image/png", corpoRipiego)
			return
		}
		serviByteImmagine(w, im.TipoMime, im.Byte)
	}
}

// serviByteImmagine è BrandingController.bytes/3.
func serviByteImmagine(w http.ResponseWriter, tipo string, corpo []byte) {
	h := w.Header()
	h.Set("Content-Type", tipo+"; charset=utf-8")
	h.Set("Cache-Control", cacheImmagineNegozio)
	_, _ = w.Write(corpo) // un client andato via: niente da fare
}

// registraMarchio registra le tre immagini del negozio su una faccia: aperte, senza sessione.
func (f *facciaWeb) registraMarchio(mux *http.ServeMux) {
	f.speciale(mux, "GET "+indirizzoLogo, aperta, f.serviImmagineNegozio(buste.TipoLogo, "icon-192.png"))
	f.speciale(mux, "GET "+indirizzoIcona192, aperta, f.serviImmagineNegozio(buste.TipoIcona192, "icon-192.png"))
	f.speciale(mux, "GET "+indirizzoIcona512, aperta, f.serviImmagineNegozio(buste.TipoIcona512, "icon-512.png"))
}
