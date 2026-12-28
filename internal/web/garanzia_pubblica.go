package web

import (
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/clientip"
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
//     originali.» se la revisione è sostituita, con il link «Consulta la versione corrente» se la corrente è aperta, l'oggetto
//     (descrizione, «Riferimento» se c'è, acquirente, mesi), le condizioni, i contatti del venditore (le righe vuote non si
//     scrivono, il telefono come tel: senza spazi, l'email delle vendite se non è vuota) e il piè; dalla 163 la griglia
//     delle foto, e le foto stesse su /photos/{posizione} (immagineGaranzia);
//   - ogni rifiuto, per qualunque motivo (anche un guasto: lo standalone, con la transazione annullata, risponde lo stesso
//     404), è il 404 «Documento non disponibile» di RifiutoPubblico (risposta E del piano T4.13), identico al byte; il limite
//     ai tentativi lo conta nella famiglia /w (limiti.go). Un guasto lascia anche una riga fissa nel registro
//     dell'applicazione, senza la causa (che non porta mai il token, ma nemmeno serve).

const (
	// patternGaranzia è la rotta della pagina: lo stesso percorso del QR e del link mostrato una volta.
	patternGaranzia = "GET " + percorsoPubblicoGaranzia + "{token}"
	// patternCorrente è la rotta della versione aggiornata (slice 162): la pagina più «/current».
	patternCorrente = patternGaranzia + "/current"
	// patternFotoGaranzia e patternFotoCorrente sono le foto della pagina e della versione aggiornata (slice 163), come
	// /w/:token/photos/:position e /w/:token/current/photos/:position dello standalone.
	patternFotoGaranzia = patternGaranzia + "/photos/{posizione}"
	patternFotoCorrente = patternCorrente + "/photos/{posizione}"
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
	LinkCorrente string // current_href: /w/<token della pagina>/current, "" senza (slice 162)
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
	Email        string            // seller_email/1, "" senza
	Foto         []fotoDellaPagina // token_photos/3 (slice 163): niente riquadro se è vuota
}

// fotoDellaPagina è una foto della griglia: la posizione e il link (href e src), con il token della pagina.
type fotoDellaPagina struct {
	Posizione int64
	Link      string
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

// datiDellaGaranzia scrive la pagina dalla proiezione pubblica; token è quello del percorso, corrente dice se è la
// versione aggiornata. Il link «Consulta la versione corrente» c'è solo sulla pagina di una revisione sostituita con la
// corrente aperta (current_href con :if={@sale.replaced}): l'href ha il token della pagina, mai quello della corrente. Le
// foto (token_photos/3, slice 163) hanno il token del percorso, con /current/photos/ sulla versione aggiornata.
func (f *facciaWeb) datiDellaGaranzia(g vendite.PaginaGaranzia, token string, corrente bool) datiGaranzia {
	d := f.datiProiezioneGaranzia(g)
	if g.Sostituita && g.CorrenteAperta && !corrente {
		d.LinkCorrente = percorsoPubblicoGaranzia + token + "/current"
	}
	foto := percorsoPubblicoGaranzia + token + "/photos/"
	if corrente {
		foto = percorsoPubblicoGaranzia + token + "/current/photos/"
	}
	for _, p := range g.PosizioniFoto {
		d.Foto = append(d.Foto, fotoDellaPagina{Posizione: p, Link: foto + strconv.FormatInt(p, 10)})
	}
	return d
}

// datiProiezioneGaranzia è la parte della pagina che viene dalla sola proiezione pubblica (la stessa per /w/ e per i
// vecchi QR /g/ della 164): testi, striscia, «sostituita» e contatti; senza link alla corrente e senza foto.
func (f *facciaWeb) datiProiezioneGaranzia(g vendite.PaginaGaranzia) datiGaranzia {
	d := datiGaranzia{Negozio: g.VenditoreNome, Documento: "Documento " + g.Codice + " · acquisto del " + giornoOVuoto(&g.DataVendita),
		Sostituita: g.Sostituita, Descrizione: g.Descrizione, Riferimento: presenteGaranzia(g.NumeroSerie), Acquirente: g.AcquirenteNome,
		Mesi: strconv.FormatInt(g.MesiGaranzia, 10) + " mesi", Condizioni: g.Condizioni,
		RagioneSoc: presenteGaranzia(g.VenditoreRagioneSociale), PartitaIVA: presenteGaranzia(g.VenditorePartitaIVA),
		Indirizzo: presenteGaranzia(g.VenditoreIndirizzo), Telefono: presenteGaranzia(g.VenditoreTelefono), Email: g.EmailVenditore()}
	d.Striscia, d.ClasseStato = strisciaGaranzia(g)
	if d.Telefono != "" {
		// telephone/1: «tel:» e il numero senza spazi. html/template non lascia passare lo schema tel: in un href.
		d.HrefTelefono = f.attributoTel(strings.ReplaceAll(d.Telefono, " ", ""))
	}
	return d
}

// paginaGaranzia è GET /w/{token} (show/2).
func (f *facciaWeb) paginaGaranzia(w http.ResponseWriter, r *http.Request) {
	f.documentoGaranzia(w, r, false)
}

// versioneCorrente è GET /w/{token}/current (current/2, slice 162, VEN-22): la revisione corrente della vendita dal token
// di una sua revisione, con le stesse intestazioni, la stessa pagina (senza il riquadro «sostituita»: la corrente è la più
// recente) e lo stesso rifiuto unico, anche quando il token è buono ma la corrente è revocata o scaduta.
func (f *facciaWeb) versioneCorrente(w http.ResponseWriter, r *http.Request) {
	f.documentoGaranzia(w, r, true)
}

// documentoGaranzia è document/3: la pagina del token (corrente false) o la sua versione aggiornata (corrente true).
func (f *facciaWeb) documentoGaranzia(w http.ResponseWriter, r *http.Request, corrente bool) {
	intestazioniPubbliche(w)
	w.Header().Set("X-Robots-Tag", robotsGaranzia)
	if f.vendite == nil {
		f.registro.Error("pagina della garanzia: vendite assenti")
		RifiutoPubblico(w, r, rifiutoDocumento, true)
		return
	}
	token := r.PathValue("token")
	leggi := f.vendite.PaginaGaranzia
	if corrente {
		leggi = f.vendite.VersioneCorrente
	}
	g, err := leggi(r.Context(), token, contestoCliente(r))
	switch {
	case errors.Is(err, vendite.ErrGaranziaNonDisponibile):
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	case err != nil:
		f.letturaNonRiuscita(r, "pagina della garanzia non letta", "tipo", err)
		RifiutoPubblico(w, r, rifiutoDocumento, true)
	default:
		f.mostraPubblica(w, r, "garanzia", http.StatusOK, f.datiDellaGaranzia(g, token, corrente))
	}
}

// fotoGaranzia è GET /w/{token}/photos/{posizione} (photo/2, slice 163, VEN-24): la foto della revisione del token.
func (f *facciaWeb) fotoGaranzia(w http.ResponseWriter, r *http.Request) {
	f.immagineGaranzia(w, r, false)
}

// fotoCorrente è GET /w/{token}/current/photos/{posizione} (current_photo/2): la foto della revisione corrente.
func (f *facciaWeb) fotoCorrente(w http.ResponseWriter, r *http.Request) {
	f.immagineGaranzia(w, r, true)
}

// immagineGaranzia è image/3 con media_headers/1: no-store e no-referrer (niente X-Robots-Tag, come lo standalone), il
// limite delle foto pubbliche (D-122) prima di guardare token o database, poi la foto con il tipo dei byte (send_photo/2).
// Ogni rifiuto (token, revisione, posizione, file, limite) è il 404 «Documento non disponibile» di RifiutoPubblico,
// identico al byte; il limite ai tentativi non lo conta (famigliaDiSegmenti esclude le foto). Un errore vuol dire niente
// byte: la pagina 500 (D-100), con una riga fissa nel registro e il tipo dell'errore, mai il suo testo né il token; nessuna
// riga ERROR se è il browser ad aver annullato la richiesta (letturaNonRiuscita, D-245).
func (f *facciaWeb) immagineGaranzia(w http.ResponseWriter, r *http.Request, corrente bool) {
	intestazioniPubbliche(w)
	if !f.fotoGaranziaConcessa(w, r) {
		return
	}
	if f.vendite == nil {
		f.registro.Error("foto della garanzia: vendite assenti")
		Errore(w, r)
		return
	}
	m, err := f.vendite.FotoGaranzia(r.Context(), r.PathValue("token"), r.PathValue("posizione"), corrente, clientip.Di(r))
	if err != nil {
		f.letturaNonRiuscita(r, "foto della garanzia non letta", "tipo", err)
	}
	rispostaFotoGaranzia(w, r, m, err)
}

// rispostaFotoGaranzia è la risposta di una foto della garanzia (/w/ e, dalla 165, i vecchi QR /g/): il 500 senza byte con
// un errore (D-100), il 404 «Documento non disponibile» per un rifiuto, altrimenti i byte con il loro tipo (tipoServito).
func rispostaFotoGaranzia(w http.ResponseWriter, r *http.Request, m *vendite.FotoLetta, err error) {
	switch {
	case err != nil:
		Errore(w, r)
	case m == nil:
		RifiutoPubblico(w, r, rifiutoDocumento, false)
	default:
		w.Header().Set("Content-Type", tipoServito(m.Tipo))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(m.Byte)
	}
}

// registraGaranzie registra le pagine pubbliche delle vendite e le loro foto sulla faccia pubblica.
func (f *facciaWeb) registraGaranzie(mux *http.ServeMux) {
	f.rottaPubblica(mux, patternGaranzia, f.paginaGaranzia)
	f.rottaPubblica(mux, patternCorrente, f.versioneCorrente)
	f.rottaPubblica(mux, patternFotoGaranzia, f.fotoGaranzia)
	f.rottaPubblica(mux, patternFotoCorrente, f.fotoCorrente)
	f.rottaPubblica(mux, patternGaranziaFlask, f.paginaGaranziaFlask)
	f.rottaPubblica(mux, patternFotoGaranziaFlask, f.fotoGaranziaFlask)
}
