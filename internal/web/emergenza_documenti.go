package web

import (
	"bytes"
	"errors"
	"net/http"
	"strconv"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf"
	"github.com/L0cutus/gestrip/internal/stampe"
)

// I documenti del registro di emergenza (slice 185, EME-18, EME-19), come EmergencyDocumentController dello standalone
// a go-baseline (le rotte nello scope con :browser e :require_authenticated_user, fuori da :emergency_banner):
//   - GET /emergenza/{evento}/export.csv (csv/2), per tutto il personale: i byte di emergenza.CSV dalla lettura di
//     Evento (load/1), 200 con text/csv; charset=utf-8 (put_resp_content_type/2), **sempre** «attachment» con
//     filename="evento-<id>.csv" (il CSV non guarda ?download=), anche a evento aperto;
//   - le regole comuni che useranno anche ricevuta, riepilogo e pacchetto (186–188): ogni risposta con Cache-Control:
//     no-store e Referrer-Policy: no-referrer (headers/1); ogni rifiuto (evento che non c'è, id che non è un intero
//     positivo come Id.positive/1, e dalle slice dopo riga di un altro evento, generatore guasto, pacchetto
//     impossibile, PDF che non inizia con «%PDF-») è lo **stesso** 404 «Documento non disponibile.» senza Content-Type
//     (send_resp/3); i PDF «inline» salvo ?download= non vuoto (disposition/1, disposizioneEmergenza);
//   - un guasto del database è il 500, come lo standalone, dove load/1 solleva (Repo.get/2) e non dà :error;
//   - niente banner (nessuna lettura dell'evento corrente: la rotta non ha il guscio) e nessuna riga d'audit.
//
// La ricevuta della riga (slice 186, EME-15), receipt/2: GET /emergenza/{evento}/riga/{id}/ricevuta.pdf, per tutto il
// personale, anche a evento chiuso (D-176) e per uno storno. Evento e riga come Id.positive/1; la riga si cerca con
// l'evento (Registro.Ricevuta, load_entry/2), quindi la riga di un altro evento è il 404 comune, come il generatore che
// fallisce o che non dà un PDF (print/2: «%PDF-» in testa). 200 con application/pdf; charset=utf-8
// (put_resp_content_type/2, come il documento di cortesia), «inline» salvo ?download= non vuoto,
// filename="ricevuta-em-AAAA-NNNN.pdf" (receipt_filename/1).
//
// Il riepilogo dell'evento (slice 187, EME-16), summary/2: GET /emergenza/{evento}/cumulativo.pdf, per tutto il
// personale, anche a evento aperto. Evento, righe e profilo da una lettura (Registro.Riepilogo, load/1); evento che non
// c'è, id non valido, generatore guasto o che non dà «%PDF-» sono il 404 comune. 200 con application/pdf;
// charset=utf-8, «inline» salvo ?download= non vuoto, filename="riepilogo-evento-<id>.pdf" (summary_filename/1).
//
// Il pacchetto dell'evento (slice 188, EME-17), package/2: GET /emergenza/{evento}/pacchetto.pdf, per tutto il
// personale, anche a evento aperto. Una lettura sola (Registro.Riepilogo, load/1) per la pagina e per il CSV: il
// riepilogo stampato come per cumulativo.pdf (print/2, «%PDF-» in testa), poi pdf.AllegaCSV (PdfAttachment.embed/4)
// aggiunge in coda i byte di emergenza.CSV delle **stesse** righe, come «evento-<id>.csv» con la descrizione
// @csv_description, senza toccare i byte del riepilogo. Il pacchetto impossibile (xref a flusso, cifrato, /Names già
// nel catalogo, allegato che non si rilegge) è il 404 comune, come il generatore guasto. 200 con application/pdf;
// charset=utf-8, «inline» salvo ?download= non vuoto (la pagina manda sempre ?download=1),
// filename="pacchetto-evento-<id>.pdf" (package_filename/1).

const (
	// msgDocumentoEmergenza è @denial: il testo di ogni rifiuto dei documenti.
	msgDocumentoEmergenza = "Documento non disponibile."
	tipoCSVEmergenza      = "text/csv; charset=utf-8"
	tipoPDFEmergenza      = "application/pdf; charset=utf-8"
	allegatoEmergenza     = "attachment"
	inlineEmergenza       = "inline"
	campoScaricaEmergenza = "download"
)

// errDocumentoEmergenza è un rifiuto dei documenti che non è l'evento mancante (dalle slice 186–188: la riga di un altro
// evento, il generatore guasto, il pacchetto impossibile): lo stesso 404.
var errDocumentoEmergenza = errors.New("documento d'emergenza non disponibile")

// errSenzaRegistroEmergenza: la faccia è costruita senza il registro, un guasto (500) come per le pagine.
var errSenzaRegistroEmergenza = errors.New("documento d'emergenza senza il registro")

// documentoEmergenza è un documento pronto: il nome del file, il tipo con il charset e i byte.
type documentoEmergenza struct {
	nome, tipo string
	dati       []byte
}

// registraDocumentiEmergenza registra i documenti con i pattern di emergenza.go (le pagine ne mostrano i link con
// haRotta), senza guscio: rispondono con dei byte, non con una pagina.
func (f *facciaWeb) registraDocumentiEmergenza(mux *http.ServeMux) {
	f.rotta(mux, patternRicevutaEmergenza, personale, f.ricevutaEmergenza)
	f.rotta(mux, patternRiepilogoEmergenza, personale, f.riepilogoEmergenza)
	f.rotta(mux, patternPacchettoEmergenza, personale, f.pacchettoEmergenza)
	f.rotta(mux, patternCSVEmergenza, personale, f.csvEmergenza)
}

// pdfRicevutaEmergenza fa il PDF della ricevuta (il renderer dello standalone); i test lo sostituiscono per provare il
// generatore guasto.
var pdfRicevutaEmergenza = stampe.RicevutaEmergenza

// ricevutaEmergenza è GET /emergenza/{evento}/riga/{id}/ricevuta.pdf (receipt/2).
func (f *facciaWeb) ricevutaEmergenza(w http.ResponseWriter, r *http.Request) {
	disposizione := disposizioneEmergenza(r)
	evento, err := f.idDocumentoEmergenza(r)
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	riga, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, errDocumentoEmergenza)
		return
	}
	x, err := f.emergenza.Ricevuta(r.Context(), evento, riga)
	if errors.Is(err, emergenza.ErrRigaNonTrovata) {
		err = errDocumentoEmergenza
	}
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	pdf, err := f.stampaEmergenza("ricevuta", func() ([]byte, error) { return pdfRicevutaEmergenza(x) })
	f.mandaDocumentoEmergenza(w, r, disposizione,
		documentoEmergenza{nome: emergenza.NomeRicevuta(x.Riga.Anno, x.Riga.Numero), tipo: tipoPDFEmergenza, dati: pdf}, err)
}

// pdfRiepilogoEmergenza fa il PDF del riepilogo; i test lo sostituiscono per provare il generatore guasto.
var pdfRiepilogoEmergenza = stampe.RiepilogoEmergenza

// riepilogoEmergenza è GET /emergenza/{evento}/cumulativo.pdf (summary/2).
func (f *facciaWeb) riepilogoEmergenza(w http.ResponseWriter, r *http.Request) {
	disposizione := disposizioneEmergenza(r)
	id, err := f.idDocumentoEmergenza(r)
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	x, err := f.emergenza.Riepilogo(r.Context(), id)
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	pdf, err := f.stampaEmergenza("riepilogo", func() ([]byte, error) { return pdfRiepilogoEmergenza(x) })
	f.mandaDocumentoEmergenza(w, r, disposizione,
		documentoEmergenza{nome: emergenza.NomeRiepilogo(id), tipo: tipoPDFEmergenza, dati: pdf}, err)
}

// pacchettoEmergenza è GET /emergenza/{evento}/pacchetto.pdf (package/2).
func (f *facciaWeb) pacchettoEmergenza(w http.ResponseWriter, r *http.Request) {
	disposizione := disposizioneEmergenza(r)
	id, err := f.idDocumentoEmergenza(r)
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	x, err := f.emergenza.Riepilogo(r.Context(), id)
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	riepilogo, err := f.stampaEmergenza("pacchetto", func() ([]byte, error) { return pdfRiepilogoEmergenza(x) })
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, disposizione, documentoEmergenza{}, err)
		return
	}
	// Le righe di x, le stesse del riepilogo appena stampato: mai una seconda lettura fra pagina e CSV.
	pacchetto, err := pdf.AllegaCSV(riepilogo, emergenza.NomeCSV(id), emergenza.CSV(x.Righe), emergenza.DescrizioneCSV)
	if err != nil {
		f.registro.Error("pacchetto d'emergenza impossibile", "errore", err.Error())
		err = errDocumentoEmergenza
	}
	f.mandaDocumentoEmergenza(w, r, disposizione,
		documentoEmergenza{nome: emergenza.NomePacchetto(id), tipo: tipoPDFEmergenza, dati: pacchetto}, err)
}

// stampaEmergenza è print/2 dello standalone: il generatore guasto o un'uscita che non inizia con «%PDF-» sono il 404
// comune (errDocumentoEmergenza); la causa resta nel registro dell'applicazione.
func (f *facciaWeb) stampaEmergenza(cosa string, genera func() ([]byte, error)) ([]byte, error) {
	pdf, err := genera()
	if err == nil && !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		err = errors.New("il generatore non ha dato un PDF")
	}
	if err != nil {
		f.registro.Error("documento d'emergenza non generato", "documento", cosa, "errore", err.Error())
		return nil, errDocumentoEmergenza
	}
	return pdf, nil
}

// csvEmergenza è GET /emergenza/{evento}/export.csv (csv/2).
func (f *facciaWeb) csvEmergenza(w http.ResponseWriter, r *http.Request) {
	id, err := f.idDocumentoEmergenza(r)
	if err != nil {
		f.mandaDocumentoEmergenza(w, r, allegatoEmergenza, documentoEmergenza{}, err)
		return
	}
	_, righe, err := f.emergenza.Evento(r.Context(), id)
	f.mandaDocumentoEmergenza(w, r, allegatoEmergenza,
		documentoEmergenza{nome: emergenza.NomeCSV(id), tipo: tipoCSVEmergenza, dati: emergenza.CSV(righe)}, err)
}

// idDocumentoEmergenza è l'evento del percorso come Id.positive/1: un id che non lo è è un rifiuto; senza il registro
// un guasto.
func (f *facciaWeb) idDocumentoEmergenza(r *http.Request) (int64, error) {
	if f.emergenza == nil {
		return 0, errSenzaRegistroEmergenza
	}
	id, ok := idPositivo(r.PathValue("evento"))
	if !ok {
		return 0, errDocumentoEmergenza
	}
	return id, nil
}

// disposizioneEmergenza è disposition/1: «attachment» se ?download= c'è e non è vuoto, altrimenti «inline». Con la
// chiave ripetuta vale l'ultima, come i parametri di Plug.
func disposizioneEmergenza(r *http.Request) string {
	if v := r.URL.Query()[campoScaricaEmergenza]; len(v) > 0 && v[len(v)-1] != "" {
		return allegatoEmergenza
	}
	return inlineEmergenza
}

// mandaDocumentoEmergenza è la risposta comune dei documenti (send_document/3 e csv/2 dopo headers/1): il documento con
// la disposizione data, il 404 unico per un rifiuto (evento che non c'è o errDocumentoEmergenza), il 500 per un altro
// errore, con la causa nel registro dell'applicazione.
func (f *facciaWeb) mandaDocumentoEmergenza(w http.ResponseWriter, r *http.Request, disposizione string, doc documentoEmergenza, err error) {
	switch {
	case err == nil:
	case errors.Is(err, emergenza.ErrEventoNonTrovato) || errors.Is(err, errDocumentoEmergenza):
		rifiutaDocumento(w, msgDocumentoEmergenza)
		return
	default:
		f.registro.Error("documento d'emergenza non letto", "errore", err.Error())
		Errore(w, r)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", cacheDocumentoCortesia)
	h.Set("Referrer-Policy", referrerDocumentoCortesia)
	h.Set("Content-Type", doc.tipo)
	// Come lo standalone, senza codifica del nome: i nomi dei documenti del registro sono lettere, cifre, «-» e «.».
	h.Set("Content-Disposition", disposizione+`; filename="`+doc.nome+`"`)
	h.Set("Content-Length", strconv.Itoa(len(doc.dati)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(doc.dati) // se il client se n'è andato non c'è niente da fare
}
