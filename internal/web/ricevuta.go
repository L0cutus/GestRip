package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/stampe"
)

// La ricevuta PDF della busta (RIP-S-42), come ReceiptController.show/2 dello standalone a
// go-baseline:
//   - GET /repairs/{id}/receipt.pdf, per titolare e dipendente, nella catena delle pagine
//     (:browser, :require_authenticated_user) senza guscio: sono byte;
//   - la busta come get_repair!/1 (buste.Ricevuta): 400 «Bad Request» per un id che non è un
//     intero, 404 «Not Found» se non c'è o è nel cestino, e anche oltre i 64 bit (lo standalone lì
//     risponde 500, misurato; il Go no: D-56, Stefano 03/11/2026);
//   - il PDF si fa con stampe.Ricevuta e passa da pdf.Controlla; poi repair.receipt_generated;
//     se il PDF o la riga non riescono, 503 «PDF non disponibile» senza tipo (send_resp);
//   - la risposta: private, no-store, application/pdf, allegato «ricevuta-<numero>.pdf» con il nome
//     codificato come send_download/3 di Phoenix.
// La ricevuta scrive solo la sua riga: non è un'apertura della scheda (niente repair.viewed né segni).

const msgPDFNonDisponibile = "PDF non disponibile"

// ricevuta è GET /repairs/{id}/receipt.pdf.
func (f *facciaWeb) ricevuta(w http.ResponseWriter, r *http.Request) {
	pdf, dati, err := f.buste.Ricevuta(r.Context(), r.PathValue("id"), contestoFoto(r), stampe.Ricevuta)
	f.inviaPDF(w, r, pdf, err, "ricevuta", disposizioneAllegato(buste.NomeFileRicevuta(dati.Numero)), false)
}

// inviaPDF è la risposta dei controller dei PDF: gli errori di get_repair!/1, il 503 «PDF non
// disponibile» senza tipo (send_resp) se il PDF o la sua riga non riescono, altrimenti i byte con
// private, no-store, application/pdf e il Content-Disposition dato. cosa nomina il documento nel
// registro. scrive dice che il PDF viene con una scrittura (/labels.pdf salva il contatore): allora un errore è sempre la
// riga ERROR, anche se il browser ha annullato la richiesta; gli altri PDF sono letture (letturaNonRiuscita, D-253).
func (f *facciaWeb) inviaPDF(w http.ResponseWriter, r *http.Request, pdf []byte, err error, cosa, disp string, scrive bool) {
	h := w.Header()
	nonRiuscito := func(messaggio string) {
		if scrive {
			f.registro.Error(messaggio, "errore", err.Error())
			return
		}
		f.letturaNonRiuscita(r, messaggio, "tipo", err)
	}
	switch {
	case errors.Is(err, buste.ErrIdNonValido):
		paginaErrore(w, r, http.StatusBadRequest, "Bad Request")
		return
	case errors.Is(err, buste.ErrBustaNonTrovata):
		NonTrovata(w, r)
		return
	case errors.Is(err, buste.ErrRicevutaNonFatta), errors.Is(err, buste.ErrPDFNonFatto):
		nonRiuscito(cosa + " non fatta")
		rispostaSenzaTipo(w, http.StatusServiceUnavailable, msgPDFNonDisponibile)
		return
	case err != nil:
		nonRiuscito(cosa + " non letta")
		Errore(w, r)
		return
	}
	h.Set("Cache-Control", "private, no-store")
	h.Set("Content-Type", "application/pdf")
	h.Set("Content-Disposition", disp)
	h.Set("Content-Length", strconv.Itoa(len(pdf)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf) // come sopra
}

// rispostaSenzaTipo è send_resp/3 dello standalone (il 503 «PDF non disponibile» dei PDF, il 404 delle etichette della
// consegna): il codice e il testo, con Cache-Control di base e **senza** Content-Type. La voce nil ferma lo
// sniffing di net/http; le intestazioni partono prima del corpo (Flush, quindi senza Content-Length), come la
// risposta dello standalone: un proxy davanti che riceve tutto insieme (il Caddy del banco, s078p e 046)
// sceglierebbe da sé text/plain.
func rispostaSenzaTipo(w http.ResponseWriter, codice int, testo string) {
	h := w.Header()
	h.Set("Cache-Control", cacheBase)
	h["Content-Type"] = nil
	w.WriteHeader(codice)
	_ = http.NewResponseController(w).Flush() // senza Flush il corpo parte con le intestazioni: niente di peggio
	_, _ = w.Write([]byte(testo))             // se il client se n'è andato non c'è niente da fare
}

// codificaURI è URI.encode/2 con char_unreserved?/1: tutto tranne lettere e cifre ASCII e «-._~» in
// %XX maiuscolo, byte per byte. È anche come ~p scrive un segmento del percorso (encode_segment).
func codificaURI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
			b.WriteByte(c)
			continue
		}
		b.WriteByte('%')
		b.WriteByte("0123456789ABCDEF"[c>>4])
		b.WriteByte("0123456789ABCDEF"[c&15])
	}
	return b.String()
}

// disposizioneAllegato è disposizione per un allegato.
func disposizioneAllegato(nome string) string { return disposizione("attachment", nome) }

// disposizione è il Content-Disposition di send_download/3 (Phoenix 1.8.13, misurato nell'immagine
// fab-220) con la disposition data («attachment» o «inline»): il nome con URI.encode/2 e
// char_unreserved?/1, cioè tutto tranne lettere e cifre ASCII e «-._~» in %XX maiuscolo; se il nome
// cambia, anche filename* in UTF-8.
func disposizione(tipo, nome string) string {
	cod := codificaURI(nome)
	d := tipo + `; filename="` + cod + `"`
	if cod != nome {
		d += "; filename*=utf-8''" + cod
	}
	return d
}
