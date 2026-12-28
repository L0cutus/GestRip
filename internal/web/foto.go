package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"modernc.org/sqlite"

	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clientip"
)

// La rotta delle foto del personale (RIP-S-33), come RepairPhotoController.show/2, PhotoMedia e
// GalleryToken dello standalone a go-baseline:
//   - GET /repairs/{id}/photos/{foto}, lo stesso percorso, per titolare e dipendente, nella catena
//     delle pagine (pipeline :browser e :require_authenticated_user) ma senza guscio: sono byte;
//   - ogni risposta ha no-store e no-referrer; la foto intera ha il tipo dei suoi byte, o quello
//     della riga solo se è image/… (D-47, tipoServito), e x-photo-variant full; con esattamente size=thumb una miniatura WebP con x-photo-variant thumb,
//     che il browser del negozio tiene un giorno (private, max-age=86400); se la miniatura non si
//     fa, la foto intera, no-store, e l'intestazione lo dice;
//   - ogni rifiuto è il 404 «Foto non disponibile» (busta o foto che non c'è, malformata, di
//     un'altra busta, nel cestino, file guasto), con la riga d'audit «denied»;
//   - ogni lettura scrive la sua riga (buste.LeggiFotoPersonale), tranne la miniatura coperta dal
//     gettone della galleria (parametro g): la galleria ha scritto una riga per tutte.
// La miniatura si fa nel processo figlio (media.Miniature con imaging.Lavoratore), mai qui.

// rottaFoto è il pattern della rotta delle foto del personale.
const rottaFoto = "GET /repairs/{id}/photos/{foto}"

// msgFotoNonDisponibile è il corpo del rifiuto (send_resp(conn, :not_found, …)).
const msgFotoNonDisponibile = "Foto non disponibile"

// paginaFoto è GET /repairs/{id}/photos/{foto}.
func (f *facciaWeb) paginaFoto(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	busta, foto := r.PathValue("id"), r.PathValue("foto")
	c := contestoFoto(r)
	var m *buste.MediaFoto
	var err error
	switch {
	case variante(r) != buste.VarianteMiniatura:
		m, err = f.buste.LeggiFotoPersonale(r.Context(), busta, foto, buste.VarianteIntera, c)
	case f.coperta(r, busta, foto):
		m, err = f.buste.LeggiMiniaturaCoperta(r.Context(), busta, foto, c)
	default:
		m, err = f.buste.LeggiFotoPersonale(r.Context(), busta, foto, buste.VarianteMiniatura, c)
	}
	if err != nil {
		f.letturaNonRiuscita(r, "foto non letta", "tipo", err)
		Errore(w, r)
		return
	}
	if m == nil {
		fotoNonDisponibile(w)
		return
	}
	if m.Variante == buste.VarianteMiniatura {
		h.Set("Cache-Control", "private, max-age=86400")
	}
	h.Set("X-Photo-Variant", string(m.Variante))
	h.Set("Content-Type", tipoServito(m.Tipo))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(m.Byte) // come sopra
}

// letturaNonRiuscita scrive nel registro l'errore err di una lettura chiesta dal browser: le foto (slice 245, D-245), le
// immagini del negozio e la firma (slice 248, D-246), le pagine e i PDF (slice 257, D-253; slice 263, D-258); la risposta non la decide lei.
// Un guasto è la riga ERROR con il messaggio dato, gli attributi in più, il tipo dell'errore nel campo campoTipo e i suoi
// codici (codiciErrore); mai il suo testo, che può avere un percorso. Se il browser ha annullato la richiesta (ha cambiato
// pagina) e l'errore viene solo da lì (soloAnnullamento) non è un guasto: resta una riga di debug. Servono tutte e due le
// cose: un guasto diverso su una richiesta annullata, anche unito all'annullamento, una scadenza e un annullamento che non
// è della richiesta restano ERROR. Le scritture dei moduli non passano di qui; la riga d'audit di una lettura e la
// chiusura del lotto (lotto_pubblico.go) sì. Che le letture ci passino lo controlla TestLettureSenzaRigaErroreDiretta.
func (f *facciaWeb) letturaNonRiuscita(r *http.Request, messaggio, campoTipo string, err error, attributi ...any) {
	if errors.Is(r.Context().Err(), context.Canceled) && soloAnnullamento(err) {
		f.registro.Debug("lettura annullata dal browser")
		return
	}
	f.registro.With(attributi...).Error(messaggio, append([]any{campoTipo, tipoErrore(err)}, codiciErrore(err)...)...)
}

// involucriDiLettura sono gli errori del programma che una lettura unisce alla causa per dire quale passo non è riuscito:
// da soli non sono un guasto in più. Uno nuovo che manca qui lascia una riga ERROR di troppo, mai una di meno.
var involucriDiLettura = []error{buste.ErrAperturaNonRiuscita, buste.ErrAnteprimaNonRegistrata, buste.ErrPDFNonFatto, buste.ErrRicevutaNonFatta, assist.ErrNegozio}

// soloAnnullamento dice se err è un annullamento e nient'altro: fra le cause in fondo ai suoi involucri c'è
// context.Canceled e le altre, se ci sono, sono involucriDiLettura. errors.Is non basta: di un annullamento unito a un
// guasto vede solo il primo. Il driver di SQLite, l'attesa di una connessione e le miniature danno proprio l'errore del
// contesto (misurato nella 245 e nella 257), da solo o avvolto; un Rollback dopo l'annullamento dà sql.ErrTxDone, ma
// nessuna lettura lo unisce alla causa.
func soloAnnullamento(err error) bool {
	annullato := false
	for _, causa := range causeErrore(err) {
		switch {
		case causa == context.Canceled: // l'errore nudo: un tipo che dice di essere anche altro resta un guasto
			annullato = true
		case !slices.Contains(involucriDiLettura, causa):
			return false
		}
	}
	return annullato
}

// causeErrore sono gli errori in fondo a err, che non ne avvolgono altri.
func causeErrore(err error) []error {
	var dentro []error
	switch x := err.(type) {
	case interface{ Unwrap() error }:
		if e := x.Unwrap(); e != nil {
			dentro = []error{e}
		}
	case interface{ Unwrap() []error }:
		dentro = x.Unwrap()
	}
	if len(dentro) == 0 {
		return []error{err}
	}
	var cause []error
	for _, e := range dentro {
		cause = append(cause, causeErrore(e)...)
	}
	return cause
}

// codiciErrore sono i campi che dicono la causa di err senza il suo testo, quando ci sono, anche dentro altri errori: il
// codice di SQLite (il driver dà quello esteso) e il numero dell'errore di sistema con il suo nome.
func codiciErrore(err error) []any {
	var campi []any
	var sq *sqlite.Error
	if errors.As(err, &sq) {
		campi = append(campi, "codice_sqlite", sq.Code())
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		campi = append(campi, "errno", int(errno))
		if nome := unix.ErrnoName(errno); nome != "" {
			campi = append(campi, "errno_nome", nome)
		}
	}
	return campi
}

// tipoErrore è il tipo di err per il registro, senza gli involucri di fmt.Errorf («*fmt.wrapError» non dice niente).
func tipoErrore(err error) string {
	for {
		t := fmt.Sprintf("%T", err)
		dentro := errors.Unwrap(err)
		if t != "*fmt.wrapError" || dentro == nil {
			return t
		}
		err = dentro
	}
}

// fotoNonDisponibile è send_resp(conn, :not_found, "Foto non disponibile") senza tipo: nessun Content-Type, e niente
// sniffing di net/http. Le intestazioni partono prima del corpo, senza lunghezza, come la risposta dello standalone
// (misurato sul banco): così nemmeno il proxy davanti (Caddy) ne indovina uno. La usano le foto del personale delle buste
// e delle vendite (slice 151).
func fotoNonDisponibile(w http.ResponseWriter) {
	w.Header()["Content-Type"] = nil
	w.WriteHeader(http.StatusNotFound)
	_ = http.NewResponseController(w).Flush()     // senza Flush il corpo parte lo stesso, con la lunghezza
	_, _ = w.Write([]byte(msgFotoNonDisponibile)) // se il client se n'è andato non c'è niente da fare
}

// tipoServito è il tipo della risposta (D-47, Stefano 01/11/2026). Il dominio dà il tipo dei byte
// (image/jpeg, image/png, image/webp) o, se i byte non hanno una firma nota, il tipo_mime della riga,
// che può venire da un import strano o da un database manomesso: si serve solo se è un tipo
// image/… e allora com'è dopo mime.ParseMediaType (minuscolo, senza spazi né parametri); se non si
// legge come un tipo, non è image/…, o è image/svg+xml (un SVG aperto da solo è un documento che
// esegue script), application/octet-stream. Lo standalone serve la riga com'è.
func tipoServito(tipo string) string {
	t, _, err := mime.ParseMediaType(tipo)
	if err != nil || !strings.HasPrefix(t, "image/") || t == "image/svg+xml" {
		return "application/octet-stream"
	}
	return t
}

// contestoFoto è audit_context/1 del controller: email, indirizzo del client e il primo user agent.
func contestoFoto(r *http.Request) audit.Contesto {
	c := audit.Contesto{Attore: statoDi(r).utente.Email, IP: clientip.Di(r)}
	if ua := r.Header.Values("User-Agent"); len(ua) > 0 {
		c.UserAgent = ua[0]
	}
	return c
}

// variante è PhotoMedia.variant/1: la miniatura solo per esattamente size=thumb.
func variante(r *http.Request) buste.Variante {
	if v, testo := parametroQuery(r.URL.RawQuery, "size"); testo && v == "thumb" {
		return buste.VarianteMiniatura
	}
	return buste.VarianteIntera
}

// coperta è covered?/4: la richiesta porta un gettone g (testo) valido per chi chiede, la busta e
// la foto, tutti e due interi positivi.
func (f *facciaWeb) coperta(r *http.Request, busta, foto string) bool {
	g, testo := parametroQuery(r.URL.RawQuery, "g")
	if !testo {
		return false
	}
	bid, ok1 := idPositivo(busta)
	fid, ok2 := idPositivo(foto)
	return ok1 && ok2 && f.galleria.valido(g, statoDi(r).utente.ID, bid, fid, f.orologio.Adesso())
}

// parametroQuery dà il valore di nome nella query come i parametri di Plug (Plug.Conn.Query):
// coppie separate da «&», chiave e valore decodificati («+» è uno spazio, «%XX» un byte); vale
// l'ultima assegnazione. testo è falso se nome non c'è o se l'ultima assegnazione ha le parentesi
// («size[]=…», «size[x]=…»): allora per Plug non è un testo.
func parametroQuery(grezza, nome string) (valore string, testo bool) {
	for _, coppia := range strings.Split(grezza, "&") {
		if coppia == "" {
			continue
		}
		k, v, _ := strings.Cut(coppia, "=")
		k = decodificaForm(strings.ReplaceAll(k, "+", " "))
		radice, _, conParentesi := strings.Cut(k, "[")
		if radice != nome {
			continue
		}
		valore, testo = decodificaForm(strings.ReplaceAll(v, "+", " ")), !conParentesi
		if conParentesi {
			valore = ""
		}
	}
	return valore, testo
}

// gettoneGalleria è la firma della galleria su ogni miniatura che mostra (GalleryToken, slice 205
// dello standalone): nomina l'utente, la busta e la foto, quindi non apre altro (un altro utente,
// un'altra foto, la foto intera o un gettone scaduto si registrano come prima). Si firma
// all'inizio del giorno UTC, così l'indirizzo della miniatura resta lo stesso tutto il giorno e il
// browser la trova nella sua cache; vale due giorni, la giornata e quella della cache.
//
// Lo standalone usa Phoenix.Token; qui un HMAC-SHA256 con una sottochiave della chiave del server
// («galleria»). La forma del gettone è del Go: lo firma solo la galleria del Go (T4.2).
type gettoneGalleria struct{ chiave []byte }

// durataGettone è @max_age del gettone.
const durataGettone = 2 * 24 * time.Hour

// firma dà il gettone di utente, busta e foto firmato al momento firmatoIl.
func (g gettoneGalleria) firma(utente, busta, foto int64, firmatoIl time.Time) string {
	dati := fmt.Sprintf("%d.%d.%d.%d", utente, busta, foto, firmatoIl.UnixMilli())
	return base64.RawURLEncoding.EncodeToString([]byte(dati)) + "." + base64.RawURLEncoding.EncodeToString(g.mac(dati))
}

func (g gettoneGalleria) mac(dati string) []byte {
	h := hmac.New(sha256.New, g.chiave)
	h.Write([]byte("gallery-thumb\x00" + dati)) // hash.Hash.Write non fallisce
	return h.Sum(nil)
}

// valido dice se tok è il gettone di utente, busta e foto, firmato con questa chiave e non
// scaduto adesso (Phoenix.Token.verify con max_age: scaduto solo dopo la firma più la durata).
func (g gettoneGalleria) valido(tok string, utente, busta, foto int64, adesso time.Time) bool {
	if len(g.chiave) == 0 {
		return false
	}
	d64, m64, ok := strings.Cut(tok, ".")
	if !ok {
		return false
	}
	dati, err1 := base64.RawURLEncoding.DecodeString(d64)
	mac, err2 := base64.RawURLEncoding.DecodeString(m64)
	if err1 != nil || err2 != nil || !hmac.Equal(mac, g.mac(string(dati))) {
		return false
	}
	parti := strings.Split(string(dati), ".")
	if len(parti) != 4 {
		return false
	}
	var n [4]int64
	for i, p := range parti {
		v, err := strconv.ParseInt(p, 10, 64)
		if err != nil {
			return false
		}
		n[i] = v
	}
	if n[0] != utente || n[1] != busta || n[2] != foto {
		return false
	}
	return adesso.UnixMilli() <= n[3]+durataGettone.Milliseconds()
}

// inizioGiorno è l'inizio del giorno UTC di t (day_start/0).
func inizioGiorno(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}
