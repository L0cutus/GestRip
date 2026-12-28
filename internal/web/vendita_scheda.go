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
//   - una bozza ha sotto il riquadro il suo modulo e, per il titolare, «Elimina bozza» (slice 150, vendita_bozza.go);
//   - la griglia delle foto e, per una bozza, il caricamento (slice 151, vendita_foto.go);
//   - una bozza ha «Emetti dati salvati» per tutto il personale, e la scheda dopo l'emissione mostra una volta il
//     riquadro «Link mostrato una volta:» (slice 152, vendita_emissione.go);
//   - un'emessa ha, per il titolare, il modulo della correzione con «Emetti correzione» (slice 153, vendita_correzione.go);
//   - un'emessa ha, per tutto il personale, il modulo della chiusura; una chiusa, per il titolare, quello della riapertura
//     (slice 154, vendita_chiusura.go);
//   - sotto ogni revisione con il link non revocato, per il titolare, il modulo della revoca (slice 155, vendita_revoca.go);
//   - una vendita non in bozza ha, per tutto il personale, il modulo #sale-pdf-form del documento di cortesia (slice 157,
//     vendita_documento.go);
//   - una vendita non in bozza ha, per il titolare, «🗑 Sposta nel cestino» (slice 158, vendita_cestino.go); una vendita
//     nel cestino non si apre (Dettaglio ha il filtro): «Vendita non trovata.».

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
	Testo    string              // «Revisione 1 · 2026-10-15 · Orologio»
	Revocato string              // «Link revocato il 02/11/2026 10:00 · motivo», "" senza revoca
	Revoca   *revocaVenditaVista // #revoke-form-<id> (155): solo per il titolare, senza revoca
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
		f.letturaNonRiuscita(r, "vendita non letta", "tipo", err)
		Errore(w, r)
		return
	}
	// Con il link della vendita appena emessa, una volta (slice 152, vendita_emissione.go).
	f.disegnaSchedaVendita(w, r, s, "", true, nil, nil, nil)
}

// mostraScheda disegna la scheda della vendita s sotto il registro dei filtri dell'indirizzo: per una bozza con il modulo
// (i valori dati, nil: quelli salvati, e gli errori sotto i campi) e, per il titolare, «Elimina bozza» (slice 150).
func (f *facciaWeb) mostraScheda(w http.ResponseWriter, r *http.Request, s vendite.Scheda, errore string, valori map[string]string, errori map[string][]string) {
	f.disegnaSchedaVendita(w, r, s, errore, false, valori, errori, nil)
}

// disegnaSchedaVendita è mostraScheda; conLink prende dal deposito il link mostrato una volta e il suo messaggio (slice 152),
// solo dopo che il registro è letto: un guasto prima non lo consuma, e la pagina ricaricata lo mostra ancora. ritocca, se
// c'è, cambia i dati della pagina prima di disegnarla (i valori scritti nei moduli della chiusura e della riapertura).
func (f *facciaWeb) disegnaSchedaVendita(w http.ResponseWriter, r *http.Request, s vendite.Scheda, errore string, conLink bool, valori map[string]string, errori map[string][]string, ritocca func(*datiVendite)) {
	d, err := f.datiRegistroVendite(r.Context(), filtriDellIndirizzo(r))
	if err != nil {
		f.letturaNonRiuscita(r, "registro delle vendite non letto", "tipo", err)
		Errore(w, r)
		return
	}
	// La barra porta al registro che la pagina mostra: i filtri, alla pagina portata dentro i limiti.
	d.Indietro = conQuery(rottaRegistroVendite, d.selezione)
	d.Scheda = vistaSchedaVendita(s)
	d.Sezione = d.Scheda.Titolo
	var esito string
	if conLink {
		esito, d.LinkEmesso = f.linkEmessoDaMostrare(w, r, s.ID)
	}
	conFotoDellaScheda(r, &d, s)
	if s.Stato == vendite.StatoBozza {
		if valori == nil {
			valori = vendite.ValoriBozza(s)
		}
		d.Modulo = vistaModuloVendita(indirizzoVendita(s.ID, "/modifica", d.selezione), valori, errori)
		// «Emetti dati salvati» per tutto il personale (slice 152), «Elimina bozza» solo per il titolare (150).
		d.Emetti = indirizzoVendita(s.ID, "/emetti", d.selezione)
		if titolareDi(r) {
			d.Elimina = indirizzoVendita(s.ID, "/elimina", d.selezione)
		}
	}
	// La correzione (slice 153): il modulo su un'emessa, solo per il titolare (il :if del modulo di render/1).
	if s.Stato == vendite.StatoEmessa && titolareDi(r) {
		if valori == nil {
			valori = vendite.ValoriBozza(s)
		}
		d.Modulo = vistaModuloVendita(indirizzoVendita(s.ID, azioneCorrezione, d.selezione), valori, errori)
		d.Modulo.Correzione, d.Modulo.Pulsante, d.Modulo.Conferma = true, pulsanteCorrezione, confermaCorrezione
	}
	// La chiusura e la riapertura (slice 154, vendita_chiusura.go).
	f.conChiusuraERiapertura(r, &d, s)
	// La revoca del link delle revisioni (slice 155, vendita_revoca.go).
	conRevoche(r, &d, s)
	// Il modulo del PDF (slice 157, vendita_documento.go), con il token del link appena mostrato.
	conModuloPDF(&d, s)
	// «🗑 Sposta nel cestino» (slice 158, vendita_cestino.go).
	conCestinoVendita(r, &d, s)
	if ritocca != nil {
		ritocca(&d)
	}
	f.mostraConInfo(w, r, "vendite", http.StatusOK, errore, esito, d)
}
