package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La scheda di una vendita in sola lettura (slice 149, VEN-03), come SalesLive :show (show_sale/2) e il riquadro della
// vendita di render/1 dello standalone a go-baseline, senza LiveView:
//   - GET /sales/{id} (titolare e dipendente, live_session :authenticated): «← Indietro» (#sale-back) verso il registro
//     con i suoi filtri e la sua pagina, il registro come su /sales con i filtri dell'indirizzo, e sotto la vendita: il
//     titolo con lo stato, il riquadro #sale-detail (codice o «Bozza non emessa», stato · data · canale, articolo,
//     «Matricola: …», «Prezzo: …», «Garanzia: N mesi», acquirente, la riga dell'indirizzo, email, telefono,
//     identificativo fiscale, «Note interne: …», «data: motivo» della chiusura) e l'elenco #sale-revisions
//     («Revisione N · data · articolo», con «Link revocato il gg/mm/aaaa hh:mm · motivo» sotto una revisione revocata);
//   - un id che non è un intero positivo, una vendita che non c'è o nel cestino: il registro con «Vendita non trovata.»,
//     con i filtri dell'indirizzo (lo standalone torna a /sales senza filtri: D-141);
//   - niente righe d'audit, come lo standalone;
//   - le foto (151), i moduli della bozza e della correzione (150, 153), l'emissione (152), la chiusura e la riapertura
//     (154), la revoca (155), il PDF (157) e il cestino (158) arrivano con le loro slice: qui la scheda è in sola lettura.

const msgVenditaNonTrovata = "Vendita non trovata."

// schedaVenditaVista è la vendita aperta sotto il registro, già scritta come la mostra lo standalone. I puntatori nil sono le
// righe che lo standalone non disegna (il suo :if guarda nil: un testo vuoto la disegna).
type schedaVenditaVista struct {
	Titolo     string // status_label/1
	Codice     string // document_code/1 o «Bozza non emessa»
	Stato      string // «Emessa · 2026-10-15 · eBay»
	Articolo   string
	Matricola  *string
	Prezzo     string // "" senza prezzo
	Mesi       int64
	Acquirente string
	Indirizzo  *string // buyer_address/1, nil senza via e città
	Email      *string
	Telefono   *string
	IDFiscale  *string
	Note       *string
	Chiusura   *string // «2026-11-02: motivo», nil senza data di chiusura
	Revisioni  []revisioneVenditaVista
}

// revisioneVenditaVista è una riga di #sale-revisions.
type revisioneVenditaVista struct {
	ID       int64
	Testo    string // «Revisione 1 · 2026-10-15 · Orologio»
	Revocato string // «Link revocato il 02/11/2026 10:00 · motivo», "" senza revoca
}

// vistaSchedaVendita scrive la vendita s come il riquadro di render/1.
func vistaSchedaVendita(s vendite.Scheda) *schedaVenditaVista {
	v := &schedaVenditaVista{Titolo: vendite.EtichettaStato(s.Stato), Codice: s.Codice(), Articolo: s.Descrizione,
		Matricola: s.NumeroSerie, Prezzo: s.Prezzo(), Mesi: s.MesiGaranzia, Acquirente: s.Acquirente, Email: s.Email,
		Telefono: s.Telefono, IDFiscale: s.IDFiscale, Note: s.NoteInterne}
	if v.Codice == "" {
		v.Codice = "Bozza non emessa"
	}
	v.Stato = v.Titolo + " · " + s.DataVendita + " · " + s.Canale
	if riga, c := s.RigaIndirizzo(); c {
		v.Indirizzo = &riga
	}
	if s.DataChiusura != nil {
		c := *s.DataChiusura + ": " + valoreDi(s.MotivoChiusura)
		v.Chiusura = &c
	}
	for _, r := range s.Revisioni {
		x := revisioneVenditaVista{ID: r.ID, Testo: "Revisione " + strconv.FormatInt(r.Numero, 10) + " · " + r.DataVendita + " · " + r.Descrizione}
		if r.Revoca != nil {
			x.Revocato = "Link revocato il " + clock.Timbro(r.Revoca.Il) + " · " + r.Revoca.Motivo
		}
		v.Revisioni = append(v.Revisioni, x)
	}
	return v
}

// schedaVendita è GET /sales/{id} (handle_params :show).
func (f *facciaWeb) schedaVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("scheda della vendita senza le vendite")
		Errore(w, r)
		return
	}
	filtri := filtriDellIndirizzo(r)
	id, ok := idPositivo(r.PathValue("id"))
	var s vendite.Scheda
	err := vendite.ErrVenditaNonTrovata
	if ok {
		s, err = f.vendite.Dettaglio(r.Context(), id)
	}
	switch {
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, conQuery(rottaRegistroVendite, parametriRegistro(filtri, filtri.Pagina)), msgVenditaNonTrovata)
		return
	case err != nil:
		f.registro.Error("vendita non letta")
		Errore(w, r)
		return
	}
	d, err := f.datiRegistroVendite(r.Context(), filtri)
	if err != nil {
		f.registro.Error("registro delle vendite non letto")
		Errore(w, r)
		return
	}
	// La barra porta al registro che la pagina mostra: i filtri, alla pagina portata dentro i limiti.
	d.Indietro = conQuery(rottaRegistroVendite, d.selezione)
	d.Scheda = vistaSchedaVendita(s)
	f.mostraCon(w, r, "vendite", http.StatusOK, "", d)
}
