package web

import (
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/vendite"
)

// La pagina della garanzia che apre il QR del pacco, GET /w/{token} (slice 161, VEN-21, VEN-23, VEN-27 per /w/), come
// PublicSaleController.show/2 (document/3 con :original), PublicSaleHTML e public_sale_html/show.html.heex dello
// standalone a go-baseline, sulla faccia pubblica dietro Funnel (scelta tecnica 10: sulla interna /w/ non c'è e risponde
// il 404 di sempre). Le regole (token, sigillo, revoca, scadenza, cestino, proiezione pubblica, stato della garanzia, riga
// d'audit con la D-160) stanno in internal/vendite/garanzia_pubblica.go; qui l'indirizzo, le risposte e i testi:
//   - la rotta è il percorso del QR e del link mostrato (percorsoPubblicoGaranzia = stampe.PercorsoQR, fissati da
//     TestRottaGaranziaUgualeAlQR) più il token; come lo standalone (log: false) il registro delle richieste scrive solo il
//     pattern, mai il token. HEAD come GET, senza corpo (Plug.Head);
//   - ogni risposta ha no-store, no-referrer e X-Robots-Tag «noindex, nofollow» (page_headers/1);
//   - la pagina: il nome del negozio, «Certificato di garanzia», «Documento V-AAAA-NNNN · acquisto del GG/MM/AAAA», la
//     striscia dello stato (verde, gialla, rossa: warranty_banner/1), «Versione sostituita — Questo documento conserva i dati
//     originali.» se la revisione è sostituita (il link «Consulta la versione corrente» è della 162), l'oggetto
//     (descrizione, «Riferimento» se c'è, acquirente, mesi), le condizioni, i contatti del venditore (le righe vuote non si
//     scrivono, il telefono come tel: senza spazi, l'email delle vendite se non è vuota) e il piè. Le foto sono della 163;
//   - ogni rifiuto, per qualunque motivo (anche un guasto: lo standalone, con la transazione annullata, risponde lo stesso
//     404), è il 404 «Documento non disponibile» di RifiutoPubblico (risposta E del piano T4.13), identico al byte; il limite
//     ai tentativi lo conta nella famiglia /w (limiti.go). Un guasto lascia anche una riga fissa nel registro
//     dell'applicazione, senza la causa (che non porta mai il token, ma nemmeno serve).

const (
	// patternGaranzia è la rotta della pagina: lo stesso percorso del QR e del link mostrato una volta.
	patternGaranzia = "GET " + percorsoPubblicoGaranzia + "{token}"
	// robotsGaranzia è x-robots-tag di page_headers/1.
	robotsGaranzia = "noindex, nofollow"
)

// datiGaranzia è quello che garanzia.html riceve.
type datiGaranzia struct {
	Negozio      string
	Documento    string // «Documento V-AAAA-NNNN · acquisto del GG/MM/AAAA»
	Striscia     string // warranty_banner/1
	ClasseStato  string // banner_class/1: garanzia-valida, garanzia-terminata, garanzia-non-attiva
	Sostituita   bool
	Descrizione  string
	Riferimento  string // "" senza
	Acquirente   string
	Mesi         string // «24 mesi»
	Condizioni   string
	RagioneSoc   string // "" senza
	PartitaIVA   string // "" senza
	Indirizzo    string // "" senza
	Telefono     string // "" senza
	HrefTelefono template.HTMLAttr
	Email        string // seller_email/1, "" senza
}

// presenteGaranzia è present?/1 di PublicSaleHTML: il valore c'è e non è vuoto ("" altrimenti).
func presenteGaranzia(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// strisciaGaranzia è warranty_banner/1 e banner_class/1.
func strisciaGaranzia(g vendite.PaginaGaranzia) (string, string) {
	switch g.StatoGaranzia {
	case vendite.GaranziaValida:
		return "✅ Garanzia valida fino al " + giornoOVuoto(&g.GaranziaAl), "garanzia-valida"
	case vendite.GaranziaTerminata:
		return "⏳ Garanzia terminata il " + giornoOVuoto(&g.GaranziaAl), "garanzia-terminata"
	}
	return "❌ Vendita " + vendite.ParolaStatoVendita(g.StatoVendita) + " — garanzia non attiva", "garanzia-non-attiva"
}

// datiDellaGaranzia scrive la pagina dalla proiezione pubblica.
func datiDellaGaranzia(g vendite.PaginaGaranzia) datiGaranzia {
	d := datiGaranzia{Negozio: g.VenditoreNome, Documento: "Documento " + g.Codice + " · acquisto del " + giornoOVuoto(&g.DataVendita),
		Sostituita: g.Sostituita, Descrizione: g.Descrizione, Riferimento: presenteGaranzia(g.NumeroSerie), Acquirente: g.AcquirenteNome,
		Mesi: strconv.FormatInt(g.MesiGaranzia, 10) + " mesi", Condizioni: g.Condizioni,
		RagioneSoc: presenteGaranzia(g.VenditoreRagioneSociale), PartitaIVA: presenteGaranzia(g.VenditorePartitaIVA),
		Indirizzo: presenteGaranzia(g.VenditoreIndirizzo), Telefono: presenteGaranzia(g.VenditoreTelefono), Email: g.EmailVenditore()}
	d.Striscia, d.ClasseStato = strisciaGaranzia(g)
	if d.Telefono != "" {
		// telephone/1: «tel:» e il numero senza spazi. html/template non lascia passare lo schema tel: in un href.
		d.HrefTelefono = attributoTel(strings.ReplaceAll(d.Telefono, " ", ""))
	}
	return d
}

// paginaGaranzia è GET /w/{token} (show/2).
func (f *facciaWeb) paginaGaranzia(w http.ResponseWriter, r *http.Request) {
	intestazioniPubbliche(w)
	w.Header().Set("X-Robots-Tag", robotsGaranzia)
	if f.vendite == nil {
		f.registro.Error("pagina della garanzia: vendite assenti")
		RifiutoPubblico(w, r, rifiutoDocumento, true)
		return
	}
	g, err := f.vendite.PaginaGaranzia(r.Context(), r.PathValue("token"), contestoCliente(r))
	switch {
	case errors.Is(err, vendite.ErrGaranziaNonDisponibile):
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	case err != nil:
		f.registro.Error("pagina della garanzia non letta")
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	default:
		f.mostraPubblica(w, r, "garanzia", http.StatusOK, datiDellaGaranzia(g))
	}
}

// registraGaranzie registra le pagine pubbliche delle vendite sulla faccia pubblica.
func (f *facciaWeb) registraGaranzie(mux *http.ServeMux) {
	f.rottaPubblica(mux, patternGaranzia, f.paginaGaranzia)
}
