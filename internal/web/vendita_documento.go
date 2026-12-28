package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/stampe"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Il documento di cortesia scaricato dalla scheda della vendita (slice 157, VEN-19), come SaleDocumentController.create/2,
// la rotta post "/sales/:id/document.pdf" (log: false) e il modulo #sale-pdf-form di SalesLive dello standalone a
// go-baseline:
//   - sulla scheda di una vendita non in bozza, per tutto il personale, il modulo #sale-pdf-form (POST, target _blank)
//     «Documento PDF con QR»: «Revisione da stampare» (revision_id, «Revisione N» per ogni revisione, scelta la più
//     recente), «Token originale della revisione» (public_token, password, obbligatorio, autocomplete off), la nota
//     «Per ristampare, …» e «Scarica PDF». Il token è precompilato **solo** sulla scheda subito dopo l'emissione o la
//     correzione, dal deposito linkVendite della 152 (consumato alla prima GET): mai dopo un ricaricamento;
//   - POST /sales/{id}/document.pdf (personale, :browser con il CSRF): revision_id e public_token si leggono **solo dal
//     corpo** (lo standalone li prende anche dalla query: qui la query si ignora); id e revisione come
//     Integer.parse/1 (strconv.ParseInt, positivi), il token di 43 byte. vendite.DocumentoCortesia controlla revisione,
//     sigillo, revoca, scadenza e impronta, fa il PDF con stampe.DocumentoCortesia (QR verso <indirizzo pubblico>/w/<token>:
//     lo stesso f.pubblico e lo stesso percorso del link mostrato), ricontrolla e scrive sale.pdf_generated;
//   - riuscito: 200 con application/pdf; charset=utf-8 (put_resp_content_type/2), «attachment» o, con inline nel corpo o
//     nella query come testo, «inline», e filename="cortesia-V-AAAA-NNNN.pdf";
//   - ogni rifiuto: 404 «Documento non disponibile: verifica revisione e token originale.» senza Content-Type (send_resp/3);
//   - senza indirizzo_pubblico (D-145 estesa al documento di cortesia): dopo il controllo del token, 404 «Documento non
//     generato: manca «indirizzo_pubblico = …» in <file>, poi riavvia … .» (il PDF non esce: il QR sarebbe sbagliato);
//   - una foto sigillata che manca, è guasta o non si legge (D-154): dopo il controllo del token, 404 «Documento non
//     generato: una foto della revisione non si legge.», con la causa nel registro dell'applicazione (mai il token);
//   - ogni altro guasto: il 404 di sempre, con la causa nel registro dell'applicazione;
//   - ogni risposta ha Cache-Control: no-store e Referrer-Policy: no-referrer (headers/1 del controller).
// Il token non va mai in un indirizzo, nel registro dell'applicazione (anche quello delle richieste, che scrive solo il
// pattern della rotta), nell'audit, in una pagina ridisegnata o in un messaggio d'errore.

const (
	azioneDocumentoVendita      = "/document.pdf"
	rottaDocumentoVendita       = "POST /sales/{id}" + azioneDocumentoVendita
	msgDocumentoNonDisponibile  = "Documento non disponibile: verifica revisione e token originale."
	prefissoDocumentoNonEsce    = "Documento non generato: "
	msgDocumentoFotoIllegibile  = prefissoDocumentoNonEsce + "una foto della revisione non si legge."
	campoRevisioneDocumento     = "revision_id"
	campoTokenDocumento         = "public_token"
	campoInlineDocumento        = "inline"
	tipoDocumentoCortesia       = "application/pdf; charset=utf-8"
	cacheDocumentoCortesia      = "no-store"
	referrerDocumentoCortesia   = "no-referrer"
	etichettaRevisioneDocumento = "Revisione "
)

// pdfVenditaVista è il modulo #sale-pdf-form.
type pdfVenditaVista struct {
	Azione    string
	Revisioni []opzione // «Revisione N» con l'id, scelta la più recente
	Token     string    // precompilato solo subito dopo l'emissione o la correzione
}

// conModuloPDF mette il modulo del PDF sotto una vendita non in bozza (:if={@sale.id && @sale.status != "draft"}), con il
// token del link appena mostrato, se c'è.
func conModuloPDF(d *datiVendite, s vendite.Scheda) {
	if s.Stato == vendite.StatoBozza {
		return
	}
	m := &pdfVenditaVista{Azione: indirizzoVendita(s.ID, azioneDocumentoVendita, nil)}
	var ultima int64
	var scelta string
	for _, x := range s.Revisioni {
		id := strconv.FormatInt(x.ID, 10)
		m.Revisioni = append(m.Revisioni, opzione{Valore: id, Etichetta: etichettaRevisioneDocumento + strconv.FormatInt(x.Numero, 10)})
		if x.Numero > ultima || scelta == "" {
			ultima, scelta = x.Numero, id
		}
	}
	for i := range m.Revisioni {
		m.Revisioni[i].Scelta = m.Revisioni[i].Valore == scelta
	}
	if d.LinkEmesso != nil {
		m.Token = d.LinkEmesso.Token
	}
	d.PDF = m
}

// testoDelCorpo è il valore del campo nome del corpo se è un testo (l'ultimo, come Plug): no se manca o se arriva come
// lista o mappa (nome[] o nome[…]), che Plug non fa testo.
func testoDelCorpo(r *http.Request, nome string) (string, bool) {
	for k := range r.PostForm {
		if strings.HasPrefix(k, nome+"[") {
			return "", false
		}
	}
	return ultimo(r, nome)
}

// presenteNelCorpo dice se il corpo ha il campo nome, in qualunque forma.
func presenteNelCorpo(r *http.Request, nome string) bool {
	for k := range r.PostForm {
		if k == nome || strings.HasPrefix(k, nome+"[") {
			return true
		}
	}
	return false
}

// disposizioneDocumento è disposition/1 del controller: «inline» se inline è un testo nei parametri (il corpo vince sulla
// query, come Plug), altrimenti «attachment».
func disposizioneDocumento(r *http.Request) string {
	if presenteNelCorpo(r, campoInlineDocumento) {
		if _, testo := testoDelCorpo(r, campoInlineDocumento); testo {
			return "inline"
		}
		return "attachment"
	}
	if _, testo := testoPlug(r.URL.RawQuery, campoInlineDocumento); testo {
		return "inline"
	}
	return "attachment"
}

// cortesiaDi è la revisione autorizzata nella forma di stampe.
func cortesiaDi(x vendite.RevisioneDocumento) stampe.Cortesia {
	return stampe.Cortesia{Anno: x.Anno, Numero: x.Numero, DataVendita: x.DataVendita, Canale: x.Canale,
		Descrizione: x.Descrizione, NumeroSerie: x.NumeroSerie, PrezzoTesto: x.PrezzoTesto, PrezzoCentesimi: x.PrezzoCentesimi,
		MesiGaranzia: x.MesiGaranzia, GaranziaAl: x.GaranziaAl, Condizioni: x.Condizioni,
		AcquirenteNome: x.AcquirenteNome, AcquirenteIndirizzo: x.AcquirenteIndirizzo, AcquirenteCAP: x.AcquirenteCAP,
		AcquirenteCitta: x.AcquirenteCitta, AcquirenteProvincia: x.AcquirenteProvincia, AcquirenteEmail: x.AcquirenteEmail,
		AcquirenteTelefono: x.AcquirenteTelefono, AcquirenteCF: x.AcquirenteCF,
		VenditoreNome: x.VenditoreNome, VenditoreRagioneSociale: x.VenditoreRagioneSociale,
		VenditoreIndirizzo: x.VenditoreIndirizzo, VenditoreCitta: x.VenditoreCitta, VenditoreEmail: x.VenditoreEmail,
		VenditoreEmailVendite: x.VenditoreEmailVendite, VenditoreTelefono: x.VenditoreTelefono,
		VenditorePartitaIVA: x.VenditorePartitaIVA, Foto: x.Foto, Sostituita: x.Sostituita}
}

// rifiutaDocumento è send_resp(conn, 404, testo) dopo headers/1: senza Content-Type, no-store e no-referrer.
func rifiutaDocumento(w http.ResponseWriter, testo string) {
	h := w.Header()
	h["Content-Type"] = nil
	h.Set("Cache-Control", cacheDocumentoCortesia)
	h.Set("Referrer-Policy", referrerDocumentoCortesia)
	w.WriteHeader(http.StatusNotFound)
	_ = http.NewResponseController(w).Flush() // come rispostaSenzaTipo: le intestazioni partono senza Content-Length
	_, _ = w.Write([]byte(testo))             // se il client se n'è andato non c'è niente da fare
}

// documentoVendita è POST /sales/{id}/document.pdf (SaleDocumentController.create/2).
func (f *facciaWeb) documentoVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("documento di cortesia senza le vendite")
		rifiutaDocumento(w, msgDocumentoNonDisponibile)
		return
	}
	id, ok1 := idPositivo(r.PathValue("id"))
	testoRev, ok2 := testoDelCorpo(r, campoRevisioneDocumento)
	revisione, ok3 := idPositivo(testoRev)
	token, ok4 := testoDelCorpo(r, campoTokenDocumento)
	if !ok1 || !ok2 || !ok3 || !ok4 {
		rifiutaDocumento(w, msgDocumentoNonDisponibile)
		return
	}
	pubblico := f.pubblico
	doc, err := f.vendite.DocumentoCortesia(r.Context(), id, revisione, token, contestoDi(r),
		func(x vendite.RevisioneDocumento) ([]byte, error) {
			// Lo stesso indirizzo e lo stesso percorso del link mostrato (linkVendita, TestQRDelDocumentoComeIlLink).
			return stampe.DocumentoCortesia(cortesiaDi(x), stampe.NuovoQRCortesia(pubblico, token))
		})
	switch {
	case err == nil:
	case errors.Is(err, vendite.ErrDocumentoNonDisponibile):
		rifiutaDocumento(w, msgDocumentoNonDisponibile)
		return
	case errors.Is(err, stampe.ErrCortesiaSenzaIndirizzo):
		// D-145 estesa: il token era giusto, ma senza indirizzo pubblico il QR sarebbe sbagliato.
		rifiutaDocumento(w, prefissoDocumentoNonEsce+f.comeConfigurare()+".")
		return
	case errors.Is(err, stampe.ErrFotoCortesia) || errors.Is(err, vendite.ErrFotoDocumento) && !errors.Is(err, vendite.ErrSenzaArchivio):
		// D-154: una foto sigillata illeggibile (stampe) o che manca o non si legge dall'archivio (vendite), dopo il controllo del token (niente oracoli): il messaggio
		// chiaro, il tipo e i codici della causa nel registro dell'applicazione.
		f.letturaNonRiuscita(r, "documento di cortesia non fatto", "tipo", err)
		rifiutaDocumento(w, msgDocumentoFotoIllegibile)
		return
	default:
		// Guasto del database, dell'audit, del motore o vendite senza archivio: il tipo e i codici nel registro
		// dell'applicazione (niente ERROR se è il browser ad aver annullato: legge e scrive solo la sua riga d'audit), per
		// il personale il 404 di sempre.
		f.letturaNonRiuscita(r, "documento di cortesia non fatto", "tipo", err)
		rifiutaDocumento(w, msgDocumentoNonDisponibile)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", cacheDocumentoCortesia)
	h.Set("Referrer-Policy", referrerDocumentoCortesia)
	h.Set("Content-Type", tipoDocumentoCortesia)
	h.Set("Content-Disposition", disposizione(disposizioneDocumento(r), vendite.NomeFileCortesia(doc.Codice)))
	h.Set("Content-Length", strconv.Itoa(len(doc.Byte)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc.Byte) // se il client se n'è andato non c'è niente da fare
}
