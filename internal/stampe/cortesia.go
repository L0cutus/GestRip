package stampe

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode"

	xdraw "golang.org/x/image/draw"
	xwebp "golang.org/x/image/webp"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/pdf"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Il documento di cortesia di una vendita (VEN-20, slice 156): solo l'impaginazione, da
// SaleDocument.render_html/4 e render_pdf/1 dello standalone a go-baseline (il canone è
// templates/vendite/cortesia_pdf.html della sorgente). Chi legge la revisione, controlla il token e
// scrive l'audit è la 157.
//
// La pagina è A4 con 12 mm di margine sopra e sotto e 14 mm ai lati (@page { size: A4; margin: 12mm
// 14mm }), il corpo largo 182 mm, 9,5 pt, colore #222. Nell'ordine:
//   - l'intestazione in due colonne: a sinistra l'insegna (20 pt grassetto, la prima parola nera e il
//     resto in oro #a17b32, come mark/1: si divide al primo spazio, 1,5 mm sotto) e le righe del
//     venditore (8,5 pt #555, 0,5 mm sopra e sotto): ragione sociale, «via - città» (solo con la via:
//     address_line/2), «P.IVA …», l'email (vendite se non vuota, altrimenti quella del negozio:
//     SaleRevision.seller_email/1), «Tel. …»; a destra «DOCUMENTO DI CORTESIA / GARANZIA» (13 pt, oro,
//     0,5 pt fra le lettere, a destra, 2,5 mm sotto) e la tabella a destra con «N. documento», «Data
//     vendita» e «Canale» se c'è (8,5 pt; etichetta #555 a destra con 3 mm prima e 0,8 mm sopra; valore
//     grassetto su #eee, largo almeno 38 mm, 1 mm × 2 mm di padding);
//   - il filetto di 2,2 pt #111, 3 mm sopra e 4 mm sotto;
//   - i riquadri VENDITORE e ACQUIRENTE affiancati con 4 mm in mezzo, alti uguali (sfondo #f7f4ee,
//     bordo di 1 px #e2d9c8, padding 3 mm × 4 mm): l'etichetta 7,5 pt grassetto oro con 1 pt fra le
//     lettere e 1,5 mm sotto; la prima riga 9,5 pt grassetto, le altre 9 pt, 0,6 mm sopra e sotto, con
//     le parole spezzabili. Venditore: «ragione sociale - insegna», via, «città - Italia», «P.IVA …»,
//     l'email come sopra. Acquirente: nome, via, «CAP città (provincia)» (city/3: la riga c'è con uno
//     dei tre), «CF/P.IVA …», email, telefono;
//   - la tabella DESCRIZIONE / PREZZO, 4 mm sopra: intestazione 7,5 pt grassetto #333 con 0,8 pt fra
//     le lettere e il filetto di 1,4 pt #111; la riga 10 pt con 2,5 mm × 1 mm di padding, gli spazi
//     conservati e le parole spezzabili, «Rif. …» sotto (8,5 pt #666, 0,8 mm sopra), il prezzo a destra
//     in grassetto (OnlineSales.price_display/2); il filetto di 0,5 pt #ccc. Senza prezzo niente colonna;
//   - le foto, 2,5 mm sopra: al più 6, 24 × 24 mm ritagliate al centro (object-fit: cover), bordo di
//     1 px #d8cfc0, 2 mm fra l'una e l'altra; niente riga senza foto;
//   - GARANZIA, 4 mm sopra: l'etichetta 7,5 pt grassetto #333 con il filetto oro di 2,5 pt a sinistra e
//     2,5 mm prima del testo; «N mesi — valida fino al GG/MM/AAAA» 9 pt grassetto, 3,2 mm dentro, 1 mm
//     sotto (mai lo stato della vendita né quello della garanzia); le condizioni 8,5 pt #444 con gli a
//     capo (white-space: pre-line) e le parole spezzabili;
//   - il QR, 4 mm sopra: 30 mm verso <indirizzo pubblico>/w/<token>, 6 mm, poi il suggerimento
//     (8,5 pt #444, largo al più 110 mm, «Inquadra il QR» in grassetto), tutti e due centrati in
//     verticale. Senza indirizzo pubblico il documento non esce (D-145 estesa, decisione A del
//     04/12/2026);
//   - la nota 4 mm sopra (sfondo #f0f0f0, bordo 1 px #ddd, padding 2,5 mm × 4 mm, 8 pt #444) con «NON
//     valido ai fini fiscali» in grassetto;
//   - «Versione sostituita: …» solo su una revisione non corrente, 3 mm sopra (bordo 1 px oro);
//   - il piede, 4 mm sopra, con il filetto di 0,7 pt #999 e 2 mm: «insegna — città» (8,5 pt #555) e
//     «Grazie per l'acquisto» (10,5 pt oro, a destra).
// Differenze volute: un solo carattere (DejaVu Sans, D-24), quindi niente Georgia né corsivo; le
// colonne delle tabelle hanno la larghezza del contenuto a destra e il resto a sinistra; testo più
// lungo della pagina continua sulle pagine dopo, senza ripetere l'intestazione della tabella.

const (
	larghezzaA4Cortesia = 210.0
	altezzaA4Cortesia   = 297.0
	margineAltoCortesia = 12.0
	margineLatoCortesia = 14.0
	corpoCortesia       = larghezzaA4Cortesia - 2*margineLatoCortesia
	fondoCortesia       = altezzaA4Cortesia - margineAltoCortesia

	// MaxFotoCortesia sono le foto stampate al più (@max_photos dello standalone): le altre restano
	// sulla pagina della garanzia.
	MaxFotoCortesia = 6
	latoFoto        = 24.0 // mm
	// pixelFoto è il lato in pixel della foto ritagliata: 24 mm a 300 dpi.
	pixelFoto      = 283
	latoQRCortesia = 30.0 // mm
	// latoMassimoFoto è il lato più lungo di una foto da decodificare: quello del normalizzatore
	// (imaging.LatoMassimo, 4096 px), così ogni foto salvata dal Go passa (correzione A1 della revisione).
	latoMassimoFoto = imaging.LatoMassimo

	// TitoloCortesia è il titolo del documento.
	TitoloCortesia = "DOCUMENTO DI CORTESIA / GARANZIA"
	// NotaCortesiaFiscale è il pezzo in grassetto della nota.
	NotaCortesiaFiscale = "NON valido ai fini fiscali"
	// VersioneSostituita è il riquadro di una revisione non corrente.
	VersioneSostituita = "Versione sostituita: il QR conserva questa versione originale."

	suggerimentoQR1 = "Inquadra il QR"
	suggerimentoQR2 = " per consultare in qualsiasi momento la scheda della tua garanzia: oggetto, data di acquisto, validità e contatti del venditore. Conserva questo documento insieme al prodotto."
	notaCortesia1   = "Documento di cortesia — "
	notaCortesia2   = ". Accompagna la merce come promemoria d'acquisto e riferimento per la garanzia. Su richiesta è possibile emettere fattura (comunicare i dati fiscali al venditore)."
	grazie          = "Grazie per l'acquisto"
	// PercorsoQR è il percorso della pagina pubblica della garanzia: il QR porta a
	// <indirizzo pubblico>/w/<token>, come il link mostrato una volta (percorsoPubblicoGaranzia della
	// faccia web: la 157 li deve tenere uguali).
	PercorsoQR     = "/w/"
	lunghezzaToken = 43
)

var (
	testoCortesia = pdf.Colore{R: 0x22, G: 0x22, B: 0x22}
	oroCortesia   = pdf.Colore{R: 0xa1, G: 0x7b, B: 0x32}
	nero111       = pdf.Colore{R: 0x11, G: 0x11, B: 0x11}
	grigio444     = pdf.Colore{R: 0x44, G: 0x44, B: 0x44}
	grigioCCC     = pdf.Colore{R: 0xcc, G: 0xcc, B: 0xcc}
	grigioEEE     = pdf.Colore{R: 0xee, G: 0xee, B: 0xee}
	grigioF0      = pdf.Colore{R: 0xf0, G: 0xf0, B: 0xf0}
	sfondoParti   = pdf.Colore{R: 0xf7, G: 0xf4, B: 0xee}
	bordoParti    = pdf.Colore{R: 0xe2, G: 0xd9, B: 0xc8}
	bordoFoto     = pdf.Colore{R: 0xd8, G: 0xcf, B: 0xc0}
	errTokenQR    = errors.New("stampe: token del documento di cortesia non valido")
	errQR         = errors.New("stampe: QR del documento di cortesia non disegnato")
	// ErrCortesiaSenzaIndirizzo: manca indirizzo_pubblico (D-145 estesa al documento di cortesia, decisione A
	// di Stefano del 04/12/2026): il documento non esce; il messaggio per il personale è della 157.
	ErrCortesiaSenzaIndirizzo = errors.New("stampe: documento di cortesia senza indirizzo pubblico")
	// ErrCortesiaIndirizzo: l'indirizzo pubblico non è nella forma https://host[:porta] di
	// apparecchio.ControllaIndirizzo (niente barra finale né percorso).
	ErrCortesiaIndirizzo = errors.New("stampe: indirizzo pubblico del documento di cortesia non valido")
	// ErrFotoCortesia: una foto sigillata non si legge (D-154). L'errore porta il numero della foto e la causa
	// del decoder, mai il token: la 157 lo scrive nel registro dell'applicazione.
	ErrFotoCortesia = errors.New("stampe: foto del documento di cortesia non leggibile")
	errDataGuasta   = errors.New("stampe: data del documento di cortesia non valida")
	errRiquadroAlt  = errors.New("stampe: riquadri del documento di cortesia più alti della pagina")
)

// Cortesia è una revisione sigillata già letta, con i dati della vendita e del profilo del negozio
// fotografati all'emissione (le colonne di revisioni_vendite) e i byte delle sue foto sigillate. Il
// token non c'è: arriva a DocumentoCortesia con il QR.
type Cortesia struct {
	Anno, Numero    int64  // anno_documento, numero_documento: «V-AAAA-NNNN»
	DataVendita     string // AAAA-MM-GG
	Canale          string
	Descrizione     string
	NumeroSerie     *string
	PrezzoTesto     *string
	PrezzoCentesimi *int64
	MesiGaranzia    int64
	GaranziaAl      string // AAAA-MM-GG
	Condizioni      string

	AcquirenteNome                                    string
	AcquirenteIndirizzo, AcquirenteCAP                *string
	AcquirenteCitta, AcquirenteProvincia              *string
	AcquirenteEmail, AcquirenteTelefono, AcquirenteCF *string

	VenditoreNome                                                 string // l'insegna
	VenditoreRagioneSociale, VenditoreIndirizzo                   *string
	VenditoreCitta, VenditoreEmail                                *string
	VenditoreEmailVendite, VenditoreTelefono, VenditorePartitaIVA *string

	// Foto sono i byte delle foto sigillate della revisione, nell'ordine della posizione (JPEG, PNG o
	// WebP): se ne stampano al più MaxFotoCortesia.
	Foto [][]byte
	// Sostituita: la revisione non è la corrente della vendita.
	Sostituita bool
}

// QRCortesia dice dove porta il QR: <Pubblico>/w/<token>. Il token sta in un campo non esportato dietro
// un puntatore (correzione M1 della revisione): fmt con qualunque verbo, anche dentro un'altra struttura,
// stampa al più l'indirizzo del puntatore; json non lo vede; slog usa LogValue. Non finisce mai in un
// errore.
type QRCortesia struct {
	Pubblico string
	tok      *string
}

// NuovoQRCortesia è il QR verso <pubblico>/w/<token>.
func NuovoQRCortesia(pubblico, token string) QRCortesia {
	return QRCortesia{Pubblico: pubblico, tok: &token}
}

func (q QRCortesia) token() string {
	if q.tok == nil {
		return ""
	}
	return *q.tok
}

// String e GoString non stampano il token.
func (q QRCortesia) String() string { return "QRCortesia{" + q.Pubblico + "}" }

// GoString è String.
func (q QRCortesia) GoString() string { return q.String() }

// Format è String per ogni verbo di fmt (anche %d e %x, che altrimenti scenderebbero nei campi).
func (q QRCortesia) Format(s fmt.State, _ rune) { _, _ = io.WriteString(s, q.String()) }

// LogValue è il QR per slog: solo l'indirizzo pubblico.
func (q QRCortesia) LogValue() slog.Value {
	return slog.GroupValue(slog.String("pubblico", q.Pubblico))
}

// presente è present?/1: né nil né vuoto.
func presente(p *string) bool { return p != nil && *p != "" }

func valore(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// prefisso è prefixed/2: "" senza il valore.
func prefisso(pre string, p *string) string {
	if !presente(p) {
		return ""
	}
	return pre + *p
}

// unisci è join/2: i valori non vuoti con il separatore.
func unisci(sep string, vv ...string) string {
	var tenuti []string
	for _, v := range vv {
		if v != "" {
			tenuti = append(tenuti, v)
		}
	}
	return strings.Join(tenuti, sep)
}

// giorno è day/1: AAAA-MM-GG come GG/MM/AAAA.
func giorno(s string) (string, error) {
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return "", errDataGuasta
	}
	return s[8:10] + "/" + s[5:7] + "/" + s[0:4], nil
}

// EmailVenditore è SaleRevision.seller_email/1: l'email delle vendite se non è vuota, altrimenti quella
// del negozio.
func EmailVenditore(c Cortesia) string {
	if presente(c.VenditoreEmailVendite) {
		return *c.VenditoreEmailVendite
	}
	return valore(c.VenditoreEmail)
}

// cittaAcquirente è city/3: la riga c'è se c'è uno fra CAP, città e provincia.
func cittaAcquirente(c Cortesia) string {
	if !presente(c.AcquirenteCAP) && !presente(c.AcquirenteCitta) && !presente(c.AcquirenteProvincia) {
		return ""
	}
	paese := unisci(" ", valore(c.AcquirenteCAP), valore(c.AcquirenteCitta))
	if presente(c.AcquirenteProvincia) {
		return strings.TrimSpace(paese + " (" + *c.AcquirenteProvincia + ")")
	}
	return paese
}

// preLine è white-space: pre-line: gli a capo restano, gli spazi di ogni riga si collassano e
// spariscono ai bordi della riga.
func preLine(s string) string {
	s = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s)
	righe := strings.Split(s, "\n")
	for i, r := range righe {
		righe[i] = strings.Join(strings.FieldsFunc(r, func(c rune) bool { return c != '\n' && unicode.IsSpace(c) }), " ")
	}
	return strings.Join(righe, "\n")
}

func tokenValido(t string) bool {
	if len(t) != lunghezzaToken {
		return false
	}
	for _, c := range t {
		if !(c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// DocumentoCortesia è il PDF del documento di cortesia della revisione c, già passato da pdf.Controlla.
func DocumentoCortesia(c Cortesia, q QRCortesia) ([]byte, error) {
	if q.Pubblico == "" {
		return nil, ErrCortesiaSenzaIndirizzo
	}
	if p, err := apparecchio.ControllaIndirizzo(q.Pubblico); err != nil || p != q.Pubblico {
		return nil, ErrCortesiaIndirizzo
	}
	if !tokenValido(q.token()) {
		return nil, errTokenQR
	}
	dataVendita, err := giorno(c.DataVendita)
	if err != nil {
		return nil, err
	}
	fine, err := giorno(c.GaranziaAl)
	if err != nil {
		return nil, err
	}
	foto, err := fotoCortesia(c.Foto)
	if err != nil {
		return nil, err
	}
	d, err := pdf.Nuovo(larghezzaA4Cortesia, altezzaA4Cortesia)
	if err != nil {
		return nil, err
	}
	f := &flussoScheda{d: d, y: margineAltoCortesia, cima: margineAltoCortesia, fondo: fondoCortesia}
	if err := testataCortesia(f, c, dataVendita); err != nil {
		return nil, err
	}
	if err := partiCortesia(f, c); err != nil {
		return nil, err
	}
	if err := dettaglioCortesia(f, c); err != nil {
		return nil, err
	}
	fotoInRiga(f, foto)
	if err := garanziaCortesia(f, c, fine); err != nil {
		return nil, err
	}
	if err := qrCortesia(f, q); err != nil {
		return nil, err
	}
	if err := notaCortesia(f, c); err != nil {
		return nil, err
	}
	if err := piedeCortesia(f, c); err != nil {
		return nil, err
	}
	if err := f.fine(); err != nil {
		return nil, err
	}
	return d.Byte()
}

// fotoCortesia legge al più MaxFotoCortesia foto con il decoder del loro formato (mai image.Decode),
// con i lati entro latoMassimoFoto, e le ritaglia al centro in un quadrato di pixelFoto (object-fit:
// cover). Una foto che non si legge è un errore con la causa (D-154): il documento non esce.
func fotoCortesia(foto [][]byte) ([]*pdf.PNG, error) {
	if len(foto) > MaxFotoCortesia {
		foto = foto[:MaxFotoCortesia]
	}
	var out []*pdf.PNG
	for i, b := range foto {
		m, err := decodificaFoto(b)
		if err != nil {
			return nil, fmt.Errorf("%w: foto %d: %w", ErrFotoCortesia, i+1, err)
		}
		out = append(out, pdf.DaImmagine(quadrato(m)))
	}
	return out, nil
}

func decodificaFoto(b []byte) (image.Image, error) {
	var conf func([]byte) (image.Config, error)
	var dec func([]byte) (image.Image, error)
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		conf = func(b []byte) (image.Config, error) { return jpeg.DecodeConfig(bytes.NewReader(b)) }
		dec = func(b []byte) (image.Image, error) { return jpeg.Decode(bytes.NewReader(b)) }
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		conf = func(b []byte) (image.Config, error) { return png.DecodeConfig(bytes.NewReader(b)) }
		dec = func(b []byte) (image.Image, error) { return png.Decode(bytes.NewReader(b)) }
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		conf = func(b []byte) (image.Config, error) { return xwebp.DecodeConfig(bytes.NewReader(b)) }
		dec = func(b []byte) (image.Image, error) { return xwebp.Decode(bytes.NewReader(b)) }
	default:
		return nil, errors.New("formato sconosciuto")
	}
	cfg, err := conf(b)
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > latoMassimoFoto || cfg.Height > latoMassimoFoto {
		return nil, fmt.Errorf("%d×%d pixel, oltre %d per lato", cfg.Width, cfg.Height, latoMassimoFoto)
	}
	return dec(b)
}

// quadrato ritaglia m al centro nel quadrato più grande e lo porta a pixelFoto di lato (CatmullRom).
func quadrato(m image.Image) image.Image {
	b := m.Bounds()
	lato := min(b.Dx(), b.Dy())
	x0 := b.Min.X + (b.Dx()-lato)/2
	y0 := b.Min.Y + (b.Dy()-lato)/2
	dst := image.NewNRGBA(image.Rect(0, 0, pixelFoto, pixelFoto))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), m, image.Rect(x0, y0, x0+lato, y0+lato), xdraw.Src, nil)
	return dst
}

// bordo disegna il contorno di spessore s del riquadro come quattro rettangoli pieni (strato 0).
func (f *flussoScheda) bordo(x, y, l, a, s float64, c pdf.Colore) {
	f.disegna(0, func() error {
		f.d.Rettangolo(x, y, l, s, c)
		f.d.Rettangolo(x, y+a-s, l, s, c)
		f.d.Rettangolo(x, y, s, a, c)
		f.d.Rettangolo(x+l-s, y, s, a, c)
		return nil
	})
}

func (f *flussoScheda) pieno(x, y, l, a float64, c pdf.Colore) {
	f.disegna(0, func() error { f.d.Rettangolo(x, y, l, a, c); return nil })
}

// testo1 scrive una riga sola della casella con il bordo alto a y, senza muovere il flusso.
func (f *flussoScheda) testo1(c pdf.Casella, y float64) {
	f.disegna(1, func() error { return f.d.Riga(c, c.Testo, y) })
}

func testataCortesia(f *flussoScheda, c Cortesia, dataVendita string) error {
	d, x0, top := f.d, margineLatoCortesia, f.y
	// Colonna di destra: titolo e tabella.
	titolo := pdf.Casella{Testo: TitoloCortesia, Corpo: 13, Spaziatura: 0.5, Colore: oroCortesia, Allinea: pdf.Destra}
	wTitolo, err := d.LarghezzaCasella(titolo)
	if err != nil {
		return err
	}
	meta := [][2]string{{"N. documento", vendite.CodiceDocumento(&c.Anno, &c.Numero)}, {"Data vendita", dataVendita}}
	if c.Canale != "" {
		meta = append(meta, [2]string{"Canale", c.Canale})
	}
	lbl := pdf.Casella{Corpo: 8.5, Colore: grigio555, Allinea: pdf.Destra}
	val := pdf.Casella{Corpo: 8.5, Grassetto: true, Colore: testoCortesia}
	wLbl, wVal := 0.0, 38.0
	for _, m := range meta {
		l, v := lbl, val
		l.Testo, v.Testo = m[0], m[1]
		wl, err := d.LarghezzaCasella(l)
		if err != nil {
			return err
		}
		wv, err := d.LarghezzaCasella(v)
		if err != nil {
			return err
		}
		wLbl, wVal = max(wLbl, wl), max(wVal, wv)
	}
	wMeta := 3 + wLbl + 2 + wVal + 2

	// La colonna di sinistra: l'insegna e le righe del venditore.
	primo, resto, due := strings.Cut(c.VenditoreNome, " ")
	pezzi := []pezzoDiTesto{{testo: primo, grassetto: true}}
	if due {
		pezzi = append(pezzi, pezzoDiTesto{testo: " " + resto, grassetto: true, colorato: true, colore: oroCortesia})
	}
	insegna := pdf.Casella{Testo: c.VenditoreNome, Corpo: 20, Grassetto: true}
	var indirizzo string
	if presente(c.VenditoreIndirizzo) {
		indirizzo = unisci(" - ", *c.VenditoreIndirizzo, valore(c.VenditoreCitta))
	}
	var sotto []pdf.Casella
	for _, s := range []string{valore(c.VenditoreRagioneSociale), indirizzo, prefisso("P.IVA ", c.VenditorePartitaIVA),
		EmailVenditore(c), prefisso("Tel. ", c.VenditoreTelefono)} {
		if s != "" {
			sotto = append(sotto, pdf.Casella{X: x0, Testo: s, Corpo: 8.5, Colore: grigio555})
		}
	}

	// Le larghezze delle due colonne come la tabella automatica di Chromium: ognuna il suo contenuto se ci
	// sta; altrimenti la più stretta possibile (la parola più larga) più una parte dello spazio che
	// resta, in proporzione a quanto le manca per stare su una riga.
	minS, maxS, err := estremi(d, insegna)
	if err != nil {
		return err
	}
	for _, s := range sotto {
		a, b, err := estremi(d, s)
		if err != nil {
			return err
		}
		minS, maxS = max(minS, a), max(maxS, b)
	}
	minD, _, err := estremi(d, titolo)
	if err != nil {
		return err
	}
	minD, maxD := max(minD, wMeta), max(wTitolo, wMeta)
	destra := maxD
	if maxS+maxD > corpoCortesia+1e-9 {
		destra = minD
		if minS+minD < corpoCortesia {
			destra += (maxD - minD) * (corpoCortesia - minS - minD) / (maxS + maxD - minS - minD)
		}
	}
	sinistra := corpoCortesia - destra

	// L'ordine di disegno è quello di Chromium (D-24, testo estratto uguale; banco s157b): prima la colonna di
	// sinistra (l'insegna e le righe del venditore), poi la destra; le posizioni non cambiano.
	f.y = top
	if err := f.paragrafo(pezzi, x0, sinistra, 20, 0, testoCortesia); err != nil {
		return err
	}
	f.y += 1.5
	for _, s := range sotto {
		s.Larghezza = sinistra
		if err := f.testo(s); err != nil {
			return err
		}
		f.y += 0.5
	}
	fondoSinistra := f.y

	// La colonna di destra: titolo e tabella.
	xd := x0 + corpoCortesia - destra
	titolo.X, titolo.Larghezza = xd, destra
	f.y = top
	if err := f.testo(titolo); err != nil {
		return err
	}
	f.y += 2.5
	hv := 1 + pdf.AltezzaRiga(val) + 1
	xm := x0 + corpoCortesia - wMeta
	for _, m := range meta {
		y := f.y
		l, v := lbl, val
		l.X, l.Larghezza, l.Testo = xm+3, wLbl, m[0]
		v.X, v.Larghezza, v.Testo = xm+3+wLbl+2, wVal, m[1]
		f.pieno(xm+3+wLbl, y, wVal+4, hv, grigioEEE)
		f.testo1(l, y+0.8)
		f.testo1(v, y+1)
		f.y += hv
	}
	fondoDestra := f.y
	f.y = max(fondoSinistra, fondoDestra)
	// Il filetto.
	f.y += 3
	f.metti(2.2*mmPerPt + 4)
	f.pieno(x0, f.y, corpoCortesia, 2.2*mmPerPt, nero111)
	f.y += 2.2*mmPerPt + 4
	return nil
}

// rigaParte è un paragrafo di un riquadro, già diviso in righe.
type rigaParte struct {
	c     pdf.Casella
	testi []string
}

// estremi sono la larghezza della parola più larga del testo della casella e quella del testo su una
// riga sola (min-content e max-content del CSS), con gli spazi collassati.
func estremi(d *pdf.Documento, c pdf.Casella) (float64, float64, error) {
	parole := strings.Fields(c.Testo)
	c.Testo = strings.Join(parole, " ")
	tutto, err := d.LarghezzaCasella(c)
	if err != nil {
		return 0, 0, err
	}
	minimo := 0.0
	for _, p := range parole {
		c.Testo = p
		w, err := d.LarghezzaCasella(c)
		if err != nil {
			return 0, 0, err
		}
		minimo = max(minimo, w)
	}
	return minimo, tutto, nil
}

// colonnaParte è il contenuto di un riquadro: l'etichetta, i paragrafi e l'altezza del contenuto.
type colonnaParte struct {
	lbl   pdf.Casella
	righe []rigaParte
	alto  float64
}

func preparaParte(d *pdf.Documento, x, l float64, etichetta string, prima string, altre []string) (colonnaParte, error) {
	p := colonnaParte{lbl: pdf.Casella{X: x, Larghezza: l, Testo: etichetta, Corpo: 7.5, Grassetto: true, Spaziatura: 1, Colore: oroCortesia}}
	p.alto = pdf.AltezzaRiga(p.lbl) + 1.5
	aggiungi := func(c pdf.Casella) error {
		rr, _, err := d.Righe(c)
		if err != nil {
			return err
		}
		p.righe = append(p.righe, rigaParte{c, rr})
		p.alto += float64(len(rr))*pdf.AltezzaRiga(c) + 0.6
		return nil
	}
	if err := aggiungi(pdf.Casella{X: x, Larghezza: l, Testo: prima, Corpo: 9.5, Grassetto: true, SpezzaParole: true, Colore: testoCortesia}); err != nil {
		return p, err
	}
	for _, s := range altre {
		if s == "" {
			continue
		}
		if err := aggiungi(pdf.Casella{X: x, Larghezza: l, Testo: s, Corpo: 9, SpezzaParole: true, Colore: testoCortesia}); err != nil {
			return p, err
		}
	}
	return p, nil
}

func partiCortesia(f *flussoScheda, c Cortesia) error {
	x0, spazio := margineLatoCortesia, 4.0
	largo := (corpoCortesia - spazio) / 2
	dentro := largo - 2*px - 8
	vend, err := preparaParte(f.d, x0+px+4, dentro, "VENDITORE",
		unisci(" - ", valore(c.VenditoreRagioneSociale), c.VenditoreNome),
		[]string{valore(c.VenditoreIndirizzo), func() string {
			if presente(c.VenditoreCitta) {
				return *c.VenditoreCitta + " - Italia"
			}
			return ""
		}(), prefisso("P.IVA ", c.VenditorePartitaIVA), EmailVenditore(c)})
	if err != nil {
		return err
	}
	acq, err := preparaParte(f.d, x0+largo+spazio+px+4, dentro, "ACQUIRENTE", c.AcquirenteNome,
		[]string{valore(c.AcquirenteIndirizzo), cittaAcquirente(c), prefisso("CF/P.IVA ", c.AcquirenteCF),
			valore(c.AcquirenteEmail), valore(c.AcquirenteTelefono)})
	if err != nil {
		return err
	}
	alto := px + 3 + max(vend.alto, acq.alto) + 3 + px
	if alto > fondoCortesia-margineAltoCortesia {
		return errRiquadroAlt
	}
	f.metti(alto)
	top := f.y
	for i, p := range []colonnaParte{vend, acq} {
		x := x0 + float64(i)*(largo+spazio)
		f.pieno(x, top, largo, alto, sfondoParti)
		f.bordo(x, top, largo, alto, px, bordoParti)
		f.y = top + px + 3
		f.riga(p.lbl, p.lbl.Testo)
		f.y += 1.5
		for _, r := range p.righe {
			for _, t := range r.testi {
				f.riga(r.c, t)
			}
			f.y += 0.6
		}
	}
	f.y = top + alto
	return nil
}

func dettaglioCortesia(f *flussoScheda, c Cortesia) error {
	d, x0 := f.d, margineLatoCortesia
	f.spazio(4)
	th := pdf.Casella{X: x0 + 1, Corpo: 7.5, Grassetto: true, Spaziatura: 0.8, Colore: grigio333}
	prezzo := vendite.PrezzoDaMostrare(c.PrezzoTesto, c.PrezzoCentesimi)
	amt := pdf.Casella{Testo: prezzo, Corpo: 10, Grassetto: true, Colore: testoCortesia, Allinea: pdf.Destra}
	colPrezzo := 0.0
	if prezzo != "" {
		t := th
		t.Testo = "PREZZO"
		w1, err := d.LarghezzaCasella(t)
		if err != nil {
			return err
		}
		w2, err := d.LarghezzaCasella(amt)
		if err != nil {
			return err
		}
		// Un prezzo importato lungo non esce dal foglio: la colonna è al più metà del corpo e il prezzo va
		// a capo (correzione B2 della revisione; lo standalone ha white-space: nowrap).
		colPrezzo = min(max(w1, w2)+2, corpoCortesia/2)
	}
	colDesc := corpoCortesia - colPrezzo
	// Intestazione.
	hth := 1.5 + pdf.AltezzaRiga(th) + 1.5 + 1.4*mmPerPt
	f.metti(hth)
	y := f.y
	t := th
	t.Larghezza, t.Testo = colDesc-2, "DESCRIZIONE"
	f.testo1(t, y+1.5)
	if prezzo != "" {
		t := th
		t.X, t.Larghezza, t.Testo, t.Allinea = x0+colDesc+1, colPrezzo-2, "PREZZO", pdf.Destra
		f.testo1(t, y+1.5)
	}
	f.pieno(x0, y+hth-1.4*mmPerPt, corpoCortesia, 1.4*mmPerPt, nero111)
	f.y += hth
	// La riga: descrizione e prezzo in alto.
	desc := pdf.Casella{X: x0 + 1, Larghezza: colDesc - 2, Testo: c.Descrizione, Corpo: 10, Spazi: pdf.Conservati,
		SpezzaParole: true, Colore: testoCortesia}
	var righePrezzo []string
	if prezzo != "" {
		amt.X, amt.Larghezza, amt.SpezzaParole = x0+colDesc+1, colPrezzo-2, true
		var err error
		if righePrezzo, _, err = d.Righe(amt); err != nil {
			return err
		}
	}
	hp := float64(len(righePrezzo)) * pdf.AltezzaRiga(amt)
	f.metti(2.5 + max(pdf.AltezzaRiga(desc), hp))
	pagina, yPrezzo := f.pagina, f.y+2.5
	fondoPrezzo := yPrezzo + hp
	f.y += 2.5
	if err := f.testo(desc); err != nil {
		return err
	}
	if presente(c.NumeroSerie) {
		f.spazio(0.8)
		rif := pdf.Casella{X: x0 + 1, Larghezza: colDesc - 2, Testo: "Rif. " + *c.NumeroSerie, Corpo: 8.5, Spazi: pdf.Conservati,
			SpezzaParole: true, Colore: grigio}
		if err := f.testo(rif); err != nil {
			return err
		}
	}
	// Il prezzo dopo la descrizione e il riferimento, come l'ordine di Chromium (D-24, banco s157b), sulla pagina e
	// alla y dell'inizio della riga anche se la descrizione è andata avanti.
	corrente := f.pagina
	f.pagina = pagina
	for i, r := range righePrezzo {
		a := amt
		a.Testo = r
		f.testo1(a, yPrezzo+float64(i)*pdf.AltezzaRiga(amt))
	}
	f.pagina = corrente
	if f.pagina == pagina {
		f.y = max(f.y, fondoPrezzo)
	}
	f.spazio(2.5)
	f.metti(0.5 * mmPerPt)
	f.pieno(x0, f.y, corpoCortesia, 0.5*mmPerPt, grigioCCC)
	f.y += 0.5 * mmPerPt
	return nil
}

// fotoInRiga è .fotorow: le foto in linea (24 mm più il bordo, 2 mm fra l'una e l'altra), sulla linea di
// base del corpo a 9,5 pt; una foto che non sta nella riga va a capo.
func fotoInRiga(f *flussoScheda, foto []*pdf.PNG) {
	if len(foto) == 0 {
		return
	}
	x0 := margineLatoCortesia
	f.spazio(2.5)
	lato := latoFoto + 2*px
	alto := lato + pdf.Discesa*9.5*mmPerPt
	x := x0
	f.metti(alto)
	for _, p := range foto {
		if x > x0 && x+lato > x0+corpoCortesia+1e-9 {
			f.y += alto
			f.metti(alto)
			x = x0
		}
		y, xi, img := f.y, x, p
		f.bordo(xi, y, lato, lato, px, bordoFoto)
		f.disegna(1, func() error { return f.d.ImmaginePNG(xi+px, y+px, latoFoto, latoFoto, img) })
		x += lato + 2
	}
	f.y += alto
}

func garanziaCortesia(f *flussoScheda, c Cortesia, fine string) error {
	x0 := margineLatoCortesia
	f.spazio(4)
	lbl := pdf.Casella{X: x0 + 2.5*mmPerPt + 2.5, Larghezza: corpoCortesia, Testo: "GARANZIA", Corpo: 7.5, Grassetto: true, Spaziatura: 1,
		Colore: grigio333}
	h := pdf.AltezzaRiga(lbl)
	f.metti(h)
	f.pieno(x0, f.y, 2.5*mmPerPt, h, oroCortesia)
	f.riga(lbl, lbl.Testo)
	f.y += 1.5
	scad := pdf.Casella{X: x0 + 3.2, Larghezza: corpoCortesia - 3.2, Corpo: 9, Grassetto: true, Colore: testoCortesia,
		Testo: strconv.FormatInt(c.MesiGaranzia, 10) + " mesi — valida fino al " + fine}
	if err := f.testo(scad); err != nil {
		return err
	}
	f.spazio(1)
	testo := pdf.Casella{X: x0 + 3.2, Larghezza: corpoCortesia - 3.2, Corpo: 8.5, Colore: grigio444, Spazi: pdf.Conservati,
		SpezzaParole: true, Testo: preLine(c.Condizioni)}
	return f.testo(testo)
}

func qrCortesia(f *flussoScheda, q QRCortesia) error {
	x0 := margineLatoCortesia
	f.spazio(4)
	xh := x0 + latoQRCortesia + 6
	lh := min(110, corpoCortesia-latoQRCortesia-6-6)
	righe, err := dividi(f.d, []pezzoDiTesto{{testo: suggerimentoQR1, grassetto: true}, {testo: suggerimentoQR2}}, xh, lh, 8.5, grigio444)
	if err != nil {
		return err
	}
	base := pdf.Casella{Corpo: 8.5}
	hr := pdf.AltezzaRiga(base)
	hq := latoQRCortesia + pdf.Discesa*9.5*mmPerPt // l'immagine in linea nella cella: sotto c'è la discesa
	hs := float64(len(righe)) * hr
	alto := max(hq, hs)
	f.metti(alto)
	top := f.y
	yq := top + (alto-hq)/2
	contenuto := q.Pubblico + PercorsoQR + q.token()
	f.disegna(1, func() error {
		if err := f.d.QR(x0, yq, latoQRCortesia, contenuto); err != nil {
			return errQR // mai l'errore del QR, che potrebbe citare il contenuto
		}
		return nil
	})
	ys := top + (alto-hs)/2
	for i, r := range righe {
		f.tratti(base, r, lh, ys+float64(i)*hr)
	}
	f.y = top + alto
	return nil
}

func notaCortesia(f *flussoScheda, c Cortesia) error {
	x0 := margineLatoCortesia
	riquadro := func(sopra float64, sfondo *pdf.Colore, bordo pdf.Colore, pezzi []pezzoDiTesto) error {
		f.spazio(sopra)
		sc := f.apri(&scatola{x: x0, l: corpoCortesia, sfondo: sfondo, bordo: &bordo})
		f.spazio(px + 2.5)
		if err := f.paragrafo(pezzi, x0+px+4, corpoCortesia-2*px-8, 8, 0, grigio444); err != nil {
			return err
		}
		f.spazio(2.5 + px)
		f.chiudi(sc)
		return nil
	}
	sfondo, bordo := grigioF0, grigioDDD
	if err := riquadro(4, &sfondo, bordo, []pezzoDiTesto{{testo: notaCortesia1}, {testo: NotaCortesiaFiscale, grassetto: true},
		{testo: notaCortesia2}}); err != nil {
		return err
	}
	if c.Sostituita {
		return riquadro(3, nil, oroCortesia, []pezzoDiTesto{{testo: VersioneSostituita}})
	}
	return nil
}

func piedeCortesia(f *flussoScheda, c Cortesia) error {
	d, x0 := f.d, margineLatoCortesia
	f.spazio(4)
	g := pdf.Casella{Testo: grazie, Corpo: 10.5, Colore: oroCortesia, Allinea: pdf.Destra}
	wg, err := d.LarghezzaCasella(g)
	if err != nil {
		return err
	}
	sx := pdf.Casella{X: x0, Larghezza: corpoCortesia - wg, Testo: unisci(" — ", c.VenditoreNome, valore(c.VenditoreCitta)), Corpo: 8.5,
		Colore: grigio555}
	righe, _, err := d.Righe(sx)
	if err != nil {
		return err
	}
	hs, hg := float64(len(righe))*pdf.AltezzaRiga(sx), pdf.AltezzaRiga(g)
	alto := max(hs, hg)
	filetto := 0.7 * mmPerPt
	f.metti(filetto + 2 + alto)
	f.pieno(x0, f.y, corpoCortesia, filetto, grigio999)
	top := f.y + filetto + 2
	for i, r := range righe {
		c := sx
		c.Testo = r
		f.testo1(c, top+(alto-hs)/2+float64(i)*pdf.AltezzaRiga(sx))
	}
	g.X, g.Larghezza = x0+corpoCortesia-wg, wg
	f.testo1(g, top+(alto-hg)/2)
	f.y = top + alto
	return nil
}
