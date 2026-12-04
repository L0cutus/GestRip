package stampe

import (
	"bytes"
	"compress/zlib"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/gen2brain/webp"

	"github.com/L0cutus/gestrip/internal/pdf"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Dati tutti inventati: nessun negozio, persona o indirizzo veri.
const (
	tokenSintetico    = "AbCdEfGhIjKlMnOpQrStUvWxYz0123456789-_AbCdE"
	pubblicoSintetico = "https://negozio.esempio.ts.net"
)

func ptr[T any](v T) *T { return &v }

func cortesiaBase() Cortesia {
	return Cortesia{
		Anno: 2026, Numero: 7, DataVendita: "2026-03-15", Canale: "Vinted", Descrizione: "Anello in argento con pietra blu",
		NumeroSerie: ptr("SN-PROVA-1"), PrezzoCentesimi: ptr(int64(12345)), MesiGaranzia: 24, GaranziaAl: "2028-03-15",
		Condizioni: "  Garanzia  di prova\tsui difetti.  \r\nNon copre l'usura.",

		AcquirenteNome: "Acquirente Inventato", AcquirenteIndirizzo: ptr("Via delle Prove 3"), AcquirenteCAP: ptr("00000"),
		AcquirenteCitta: ptr("Paese Finto"), AcquirenteProvincia: ptr("ZZ"), AcquirenteEmail: ptr("acquirente@esempio.test"),
		AcquirenteTelefono: ptr("000 0000000"), AcquirenteCF: ptr("CFFINTO00A00Z000X"),

		VenditoreNome: "Bottega Sintetica Preziosi", VenditoreRagioneSociale: ptr("Prova S.r.l."),
		VenditoreIndirizzo: ptr("Piazza Esempio 1"), VenditoreCitta: ptr("Borgo Finto"), VenditoreEmail: ptr("negozio@esempio.test"),
		VenditoreEmailVendite: ptr("vendite@esempio.test"), VenditoreTelefono: ptr("000 1111111"), VenditorePartitaIVA: ptr("IT00000000000"),
	}
}

func qrBase() QRCortesia { return NuovoQRCortesia(pubblicoSintetico, tokenSintetico) }

func cortesia(t *testing.T, c Cortesia, q QRCortesia) (*lettura.Documento, []lettura.Riga) {
	t.Helper()
	b, err := DocumentoCortesia(c, q)
	if err != nil {
		t.Fatal(err)
	}
	if err := pdf.Controlla(b); err != nil {
		t.Fatal(err)
	}
	l, err := lettura.Leggi(b)
	if err != nil {
		t.Fatal(err)
	}
	var righe []lettura.Riga
	for _, p := range l.Pagine {
		righe = append(righe, p.Righe...)
	}
	return l, righe
}

func testi(rr []lettura.Riga) []string {
	var s []string
	for _, r := range rr {
		s = append(s, r.Testo)
	}
	return s
}

// tutto è il testo estratto, una riga per blocco.
func tutto(rr []lettura.Riga) string { return strings.Join(testi(rr), "\n") }

// tuttoUnito è il testo con gli a capo come spazi, per cercare frasi che vanno a capo.
func tuttoUnito(rr []lettura.Riga) string {
	return strings.Join(strings.Fields(strings.Join(testi(rr), " ")), " ")
}

func fotoSintetica(t *testing.T, formato string, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: c.R, G: uint8(int(c.G) * y / h), B: uint8(int(c.B) * x / w), A: 0xff})
		}
	}
	var b bytes.Buffer
	var err error
	switch formato {
	case "png":
		err = png.Encode(&b, img)
	case "webp":
		err = webp.Encode(&b, img, webp.Options{Quality: 80})
	default:
		err = jpeg.Encode(&b, img, &jpeg.Options{Quality: 85})
	}
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// indice è la posizione della prima riga uguale a s, a meno degli spazi ai bordi (lo spazio prima di un
// pezzo in grassetto o in oro è del pezzo).
func indice(t *testing.T, rr []string, s string) int {
	t.Helper()
	for i, r := range rr {
		if strings.TrimSpace(r) == strings.TrimSpace(s) {
			return i
		}
	}
	t.Fatalf("manca %q in %q", s, rr)
	return -1
}

// inventario: VEN-20
// Il documento di cortesia è una pagina A4 con, nell'ordine dello standalone: l'insegna con la prima
// parola e il resto in due pezzi sulla stessa riga (nero e oro), le righe del venditore (ragione
// sociale, «via - città», «P.IVA …», email delle vendite, «Tel. …»), il titolo, «N. documento»
// V-AAAA-NNNN, «Data vendita» GG/MM/AAAA, «Canale», i riquadri VENDITORE e ACQUIRENTE con i loro campi,
// DESCRIZIONE e PREZZO con la descrizione, «Rif. …» e il prezzo, GARANZIA con «N mesi — valida fino al
// GG/MM/AAAA» e le condizioni con i loro a capo, il suggerimento del QR, la nota «NON valido ai fini
// fiscali» e il piede. Mai lo stato della vendita né della garanzia, mai «Fattura».
func TestCortesiaContenutiEOrdine(t *testing.T) {
	l, rr := cortesia(t, cortesiaBase(), qrBase())
	if len(l.Pagine) != 1 {
		t.Fatalf("%d pagine", len(l.Pagine))
	}
	p := l.Pagine[0]
	if math.Abs(p.Larghezza-210) > 0.01 || math.Abs(p.Altezza-297) > 0.01 {
		t.Fatalf("pagina %v×%v", p.Larghezza, p.Altezza)
	}
	tt := testi(rr)
	ordine := []string{
		"Bottega", "Sintetica", "Preziosi", "Prova S.r.l.", "Piazza Esempio 1 - Borgo Finto", "P.IVA IT00000000000",
		"vendite@esempio.test", "Tel. 000 1111111",
		"VENDITORE", "Prova S.r.l. - Bottega Sintetica Preziosi", "Piazza Esempio 1", "Borgo Finto - Italia",
		"ACQUIRENTE", "Acquirente Inventato", "Via delle Prove 3", "00000 Paese Finto (ZZ)", "CF/P.IVA CFFINTO00A00Z000X",
		"acquirente@esempio.test", "000 0000000",
		"DESCRIZIONE", "PREZZO", "Anello in argento con pietra blu", "Rif. SN-PROVA-1", "123,45 €",
		"GARANZIA", "24 mesi — valida fino al 15/03/2028", "Garanzia di prova sui difetti.", "Non copre l'usura.",
		"Inquadra il QR", "Documento di cortesia — ", NotaCortesiaFiscale, "Bottega Sintetica Preziosi — Borgo Finto",
		"Grazie per l'acquisto",
	}
	prima := -1
	for _, s := range ordine {
		i := indice(t, tt[max(prima, 0):], s) + max(prima, 0)
		if i <= prima {
			t.Fatalf("%q fuori ordine in %q", s, tt)
		}
		prima = i
	}
	// La testata a destra, dopo la colonna di sinistra nel contenuto (ordine di Chromium, 157): qui solo che ci sia.
	for _, s := range []string{"N. documento", "V-2026-0007", "Data vendita", "15/03/2026", "Canale", "Vinted"} {
		indice(t, tt, s)
	}
	if !strings.Contains(tuttoUnito(rr), TitoloCortesia) {
		t.Fatal("manca il titolo")
	}
	// L'insegna: la prima parola e il resto in due pezzi sulla stessa linea di base, il primo sul margine
	// sinistro; il resto va a capo nella sua colonna (DejaVu Sans è più largo di Georgia).
	a, b := rr[indice(t, tt, "Bottega")], rr[indice(t, tt, "Sintetica")]
	if a.Y != b.Y || !(b.X > a.X) || a.Corpo != 20 || b.Corpo != 20 || math.Abs(a.X-14) > 0.01 || !strings.HasPrefix(b.Testo, " ") {
		t.Fatalf("insegna %+v %+v", a, b)
	}
	// Titolo e tabella a destra, che finiscono sul margine destro: il titolo comincia dopo l'insegna.
	if ti := rr[indice(t, tt, "DOCUMENTO DI CORTESIA /")]; ti.X < 100 || ti.Corpo != 13 {
		t.Fatalf("titolo %+v", ti)
	}
	unito := tuttoUnito(rr)
	for _, s := range []string{
		"Inquadra il QR per consultare in qualsiasi momento la scheda della tua garanzia: oggetto, data di acquisto, validità e contatti del venditore. Conserva questo documento insieme al prodotto.",
		"Documento di cortesia — NON valido ai fini fiscali . Accompagna la merce come promemoria d'acquisto e riferimento per la garanzia. Su richiesta è possibile emettere fattura (comunicare i dati fiscali al venditore).",
	} {
		if !strings.Contains(unito, s) {
			t.Errorf("manca %q in %q", s, unito)
		}
	}
	// Una sola volta l'email delle vendite nell'intestazione e una nel riquadro.
	if n := strings.Count(tutto(rr), "vendite@esempio.test"); n != 2 {
		t.Errorf("email delle vendite %d volte", n)
	}
	for _, no := range []string{"negozio@esempio.test", "Versione sostituita", "Fattura", "Emessa", "Reso", "Rimborsata", "Annullata",
		"Garanzia valida", "scaduta", "disattivata", "Bozza", tokenSintetico, "QR non stampato"} {
		if strings.Contains(tutto(rr), no) {
			t.Errorf("c'è %q", no)
		}
	}
}

// inventario: VEN-20
// Il QR porta a <indirizzo pubblico>/w/<token>, è uno solo, di 30 mm, e si legge diritto.
func TestCortesiaQR(t *testing.T) {
	l, _ := cortesia(t, cortesiaBase(), qrBase())
	qq, err := lettura.CodiciQR(l.Pagine[0])
	if err != nil || len(qq) != 1 {
		t.Fatalf("QR %v %+v", err, qq)
	}
	q := qq[0]
	if q.Testo != pubblicoSintetico+"/w/"+tokenSintetico || q.Specchiato {
		t.Fatalf("QR %+v", q)
	}
	if q.X < 14-0.01 || q.X+q.L > 14+30+0.01 || q.L < 20 {
		t.Fatalf("QR fuori dal suo posto: %+v", q)
	}
}

// inventario: VEN-20
// Senza indirizzo pubblico il documento non esce (D-145 estesa, decisione A del 04/12/2026); un indirizzo
// che non è https://host[:porta] nella forma di apparecchio.ControllaIndirizzo (barra finale, percorso,
// http, porta 443 scritta) nemmeno, così il QR non diverge dal link mostrato (correzione B1).
func TestCortesiaIndirizzoPubblico(t *testing.T) {
	if _, err := DocumentoCortesia(cortesiaBase(), NuovoQRCortesia("", tokenSintetico)); !errors.Is(err, ErrCortesiaSenzaIndirizzo) {
		t.Fatalf("senza indirizzo: %v", err)
	}
	for _, p := range []string{pubblicoSintetico + "/", pubblicoSintetico + "/w", "http://negozio.esempio.ts.net",
		"https://negozio.esempio.ts.net:443", "https://Negozio.esempio.ts.net/", "negozio.esempio.ts.net", "https://"} {
		_, err := DocumentoCortesia(cortesiaBase(), NuovoQRCortesia(p, tokenSintetico))
		if !errors.Is(err, ErrCortesiaIndirizzo) || strings.Contains(err.Error(), tokenSintetico) {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{"https://negozio.esempio.ts.net:8443", "https://192.0.2.1"} {
		if _, err := DocumentoCortesia(cortesiaBase(), NuovoQRCortesia(p, tokenSintetico)); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
	// Il QR vuoto (senza costruttore) è senza indirizzo.
	if _, err := DocumentoCortesia(cortesiaBase(), QRCortesia{}); !errors.Is(err, ErrCortesiaSenzaIndirizzo) {
		t.Fatal(err)
	}
	if _, err := DocumentoCortesia(cortesiaBase(), QRCortesia{Pubblico: pubblicoSintetico}); !errors.Is(err, errTokenQR) {
		t.Fatal(err)
	}
}

// inventario: VEN-20
// Un QR che non si disegna (contenuto oltre la capacità del codice) dà errQR, mai l'errore del codice
// con il contenuto (correzione B7).
func TestCortesiaQRNonDisegnato(t *testing.T) {
	p := "https://" + strings.Repeat("a", 60) + strings.Repeat("."+strings.Repeat("b", 60), 50) + ".test"
	_, err := DocumentoCortesia(cortesiaBase(), NuovoQRCortesia(p, tokenSintetico))
	if !errors.Is(err, errQR) || err != errQR {
		t.Fatalf("%v", err)
	}
}

// inventario: VEN-20
// Un token che non è di 43 caratteri base64url non fa un QR, e l'errore non lo cita; anche gli altri
// errori (foto, date) non lo citano. Il token non c'è nemmeno in String e GoString del QR.
func TestCortesiaTokenMaiNegliErrori(t *testing.T) {
	for _, tok := range []string{"", tokenSintetico[:42], tokenSintetico + "A", tokenSintetico[:42] + "=", tokenSintetico[:42] + "/",
		tokenSintetico[:42] + "+", tokenSintetico[:42] + ".", tokenSintetico[:41] + "è"} {
		_, err := DocumentoCortesia(cortesiaBase(), NuovoQRCortesia(pubblicoSintetico, tok))
		if !errors.Is(err, errTokenQR) {
			t.Fatalf("%q: %v", tok, err)
		}
		if tok != "" && strings.Contains(err.Error(), tok) {
			t.Fatalf("token nell'errore: %v", err)
		}
	}
	c := cortesiaBase()
	c.Foto = [][]byte{[]byte("non è una foto")}
	_, err := DocumentoCortesia(c, qrBase())
	if !errors.Is(err, ErrFotoCortesia) || strings.Contains(err.Error(), tokenSintetico) {
		t.Fatalf("foto guasta: %v", err)
	}
	q := qrBase()
	annidato := struct {
		Q   QRCortesia
		q   QRCortesia
		Ptr *QRCortesia
	}{q, q, &q}
	var fuori []string
	for _, v := range []string{"%v", "%+v", "%#v", "%s", "%d", "%x", "%q"} {
		fuori = append(fuori, fmt.Sprintf(v, q), fmt.Sprintf(v, annidato), fmt.Sprintf(v, &q))
	}
	j, err := json.Marshal(annidato)
	if err != nil {
		t.Fatal(err)
	}
	fuori = append(fuori, string(j))
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("pdf", "qr", q, "annidato", annidato)
	slog.New(slog.NewTextHandler(&log, nil)).Info("pdf", "qr", q, "annidato", annidato)
	fuori = append(fuori, log.String())
	for _, s := range fuori {
		if strings.Contains(s, tokenSintetico) || strings.Contains(s, hex.EncodeToString([]byte(tokenSintetico))) ||
			strings.Contains(s, hex.EncodeToString([]byte(tokenSintetico[:8]))) {
			t.Fatalf("token in %q", s)
		}
	}
	var solo bytes.Buffer
	slog.New(slog.NewJSONHandler(&solo, nil)).Info("pdf", "qr", q)
	if !strings.Contains(solo.String(), `"qr":{"pubblico":"`+pubblicoSintetico+`"}`) {
		t.Fatalf("slog: %q", solo.String())
	}
	if !strings.Contains(log.String(), pubblicoSintetico) || !strings.Contains(q.String(), pubblicoSintetico) {
		t.Fatalf("manca l'indirizzo: %q %q", log.String(), q.String())
	}
}

// inventario: VEN-20
// «Versione sostituita: il QR conserva questa versione originale.» solo su una revisione non
// corrente, dopo la nota e prima del piede.
func TestCortesiaVersioneSostituita(t *testing.T) {
	c := cortesiaBase()
	c.Sostituita = true
	_, rr := cortesia(t, c, qrBase())
	tt := testi(rr)
	i := indice(t, tt, VersioneSostituita)
	if i < indice(t, tt, NotaCortesiaFiscale) || i > indice(t, tt, "Grazie per l'acquisto") {
		t.Fatalf("ordine %q", tt)
	}
	if strings.Count(tutto(rr), "Versione sostituita") != 1 {
		t.Fatal("più di una volta")
	}
}

// inventario: VEN-20
// Al più sei foto di 24 × 24 mm sulla stessa riga, fra la descrizione e la garanzia, qualunque sia il
// numero che arriva (JPEG, PNG e WebP); senza foto niente riga, e la garanzia sale.
func TestCortesiaFoto(t *testing.T) {
	c := cortesiaBase()
	colori := []color.NRGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}, {200, 200, 30, 255}, {30, 200, 200, 255},
		{200, 30, 200, 255}, {90, 90, 90, 255}}
	formati := []string{"jpeg", "png", "webp", "jpeg", "jpeg", "jpeg", "jpeg"}
	for i := range 7 {
		w, h := 64+i*16, 96-i*8 // orizzontali e verticali: il ritaglio al centro
		c.Foto = append(c.Foto, fotoSintetica(t, formati[i], w, h, colori[i]))
	}
	for n := 0; n <= 7; n++ {
		d := c
		d.Foto = c.Foto[:n]
		l, rr := cortesia(t, d, qrBase())
		if len(l.Pagine) != 1 {
			t.Fatalf("%d foto: %d pagine", n, len(l.Pagine))
		}
		imm := l.Pagine[0].Immagini
		if len(imm) != min(n, MaxFotoCortesia) {
			t.Fatalf("%d foto: %d immagini", n, len(imm))
		}
		tt := testi(rr)
		desc := rr[indice(t, tt, "Rif. SN-PROVA-1")]
		gar := rr[indice(t, tt[indice(t, tt, "Rif. SN-PROVA-1"):], "GARANZIA")+indice(t, tt, "Rif. SN-PROVA-1")]
		for i, r := range imm {
			if math.Abs(r.L-24) > 0.01 || math.Abs(r.A-24) > 0.01 || math.Abs(r.Y-imm[0].Y) > 0.01 ||
				!(r.Y > desc.Y && r.Y+r.A < gar.Y) {
				t.Fatalf("%d foto, %d: %+v (riferimento %+v, garanzia %+v)", n, i, r, desc, gar)
			}
			if i > 0 && math.Abs(r.X-imm[i-1].X-(24+2*px+2)) > 0.01 {
				t.Fatalf("%d foto, %d: passo %v", n, i, r.X-imm[i-1].X)
			}
		}
		if n == 0 && gar.Y-desc.Y > 15 {
			t.Fatalf("senza foto la garanzia è a %v mm dal riferimento", gar.Y-desc.Y)
		}
		if n > 0 && math.Abs(imm[0].X-(14+px)) > 0.01 {
			t.Fatalf("prima foto a %v", imm[0].X)
		}
	}
}

func pngGrigio(t *testing.T, w, h int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, w, h))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// inventario: VEN-20
// D-154: una foto davvero illeggibile ferma il documento (non si stampa un documento con un buco al posto
// di una foto sigillata), e l'errore dice quale foto e perché, senza il token; una foto più grande del
// normalizzatore (oltre 4096 px per lato) è illeggibile, una di 4096 × 4096 o 4096 × 3907 no
// (correzione A1).
func TestCortesiaFotoGuasta(t *testing.T) {
	buona := fotoSintetica(t, "jpeg", 40, 40, color.NRGBA{100, 100, 100, 255})
	for nome, f := range map[string]struct {
		b     []byte
		causa string
	}{
		"vuota": {nil, "formato sconosciuto"}, "testo": {[]byte("ciao"), "formato sconosciuto"},
		"jpeg troncato": {buona[:len(buona)/2], "unexpected EOF"}, "png troncato": {[]byte("\x89PNG\r\n\x1a\nxx"), "EOF"},
		"webp finto":   {[]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), "short chunk data"},
		"troppo larga": {pngGrigio(t, 4097, 1), "4097×1 pixel, oltre 4096 per lato"},
		"troppo alta":  {pngGrigio(t, 1, 4097), "1×4097 pixel, oltre 4096 per lato"},
	} {
		c := cortesiaBase()
		c.Foto = [][]byte{buona, f.b}
		_, err := DocumentoCortesia(c, qrBase())
		if !errors.Is(err, ErrFotoCortesia) || !strings.Contains(err.Error(), "foto 2: ") || !strings.Contains(err.Error(), f.causa) ||
			strings.Contains(err.Error(), tokenSintetico) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	for _, d := range [][2]int{{4096, 4096}, {4096, 3907}, {3907, 4096}} {
		c := cortesiaBase()
		c.Foto = [][]byte{pngGrigio(t, d[0], d[1])}
		if _, err := DocumentoCortesia(c, qrBase()); err != nil {
			t.Errorf("%v: %v", d, err)
		}
	}
	// La settima, anche guasta, non si guarda nemmeno: si stampano le prime sei.
	c := cortesiaBase()
	for range 6 {
		c.Foto = append(c.Foto, buona)
	}
	c.Foto = append(c.Foto, []byte("guasta"))
	if _, err := DocumentoCortesia(c, qrBase()); err != nil {
		t.Fatal(err)
	}
}

// inventario: VEN-20
// I campi facoltativi: senza canale niente riga «Canale», senza prezzo niente colonna PREZZO, senza
// numero di serie niente «Rif.», il testo importato del prezzo com'è; la via del negozio senza città
// nell'intestazione da sola, la città senza via né nell'intestazione né «via - città» (address_line/2),
// ma «città - Italia» nel riquadro; i campi vuoti come assenti.
func TestCortesiaCampiFacoltativi(t *testing.T) {
	c := cortesiaBase()
	c.Canale, c.PrezzoCentesimi, c.NumeroSerie = "", nil, ptr("")
	c.VenditoreIndirizzo, c.VenditoreRagioneSociale, c.VenditoreTelefono, c.VenditorePartitaIVA = nil, ptr(""), ptr(""), ptr("")
	c.AcquirenteIndirizzo, c.AcquirenteEmail, c.AcquirenteTelefono, c.AcquirenteCF = nil, ptr(""), nil, ptr("")
	_, rr := cortesia(t, c, qrBase())
	tt := tutto(rr)
	for _, no := range []string{"Canale", "PREZZO", "€", "Rif.", "P.IVA", "Tel.", "CF/P.IVA", "Prova S.r.l.", " - Borgo Finto"} {
		if strings.Contains(tt, no) {
			t.Errorf("c'è %q in %q", no, tt)
		}
	}
	for _, s := range []string{"Bottega Sintetica Preziosi", "Borgo Finto - Italia", "DESCRIZIONE"} {
		indice(t, testi(rr), s)
	}

	c = cortesiaBase()
	c.VenditoreCitta = nil
	c.PrezzoTesto = ptr("199,900")
	_, rr = cortesia(t, c, qrBase())
	for _, s := range []string{"Piazza Esempio 1", "199,900 €", "Bottega Sintetica Preziosi"} {
		indice(t, testi(rr), s)
	}
	if strings.Contains(tutto(rr), "123,45") || strings.Contains(tutto(rr), "Italia") {
		t.Fatalf("testo %q", tutto(rr))
	}
	// Un'insegna di una parola sola è un pezzo solo.
	c.VenditoreNome = "Bottega"
	_, rr = cortesia(t, c, qrBase())
	if tt := testi(rr); tt[indice(t, tt, "Bottega")+1] != "Prova S.r.l." {
		t.Fatalf("insegna %q", tt)
	}
}

// inventario: VEN-20
// L'email del venditore è quella delle vendite se non è vuota, altrimenti quella del negozio
// (SaleRevision.seller_email/1).
func TestCortesiaEmailVenditore(t *testing.T) {
	for _, c := range []struct {
		negozio, vendite *string
		vuole            string
	}{
		{ptr("negozio@esempio.test"), ptr("vendite@esempio.test"), "vendite@esempio.test"},
		{ptr("negozio@esempio.test"), ptr(""), "negozio@esempio.test"},
		{ptr("negozio@esempio.test"), nil, "negozio@esempio.test"},
		{nil, ptr("vendite@esempio.test"), "vendite@esempio.test"},
		{nil, nil, ""},
	} {
		d := cortesiaBase()
		d.VenditoreEmail, d.VenditoreEmailVendite = c.negozio, c.vendite
		if got := EmailVenditore(d); got != c.vuole {
			t.Fatalf("%v %v: %q", c.negozio, c.vendite, got)
		}
		_, rr := cortesia(t, d, qrBase())
		n := 2
		if c.vuole == "" {
			n = 0
		}
		if got := strings.Count(tutto(rr), "@esempio.test") - 1; got != n { // -1: l'email dell'acquirente
			t.Fatalf("%q: %d email del venditore", c.vuole, got)
		}
	}
}

// cittaAcquirente è city/3: la riga c'è con uno solo dei tre, la provincia fra parentesi.
func TestCittaAcquirente(t *testing.T) {
	for _, c := range []struct {
		cap, citta, prov *string
		vuole            string
	}{
		{ptr("00000"), ptr("Paese"), ptr("ZZ"), "00000 Paese (ZZ)"},
		{nil, nil, ptr("ZZ"), "(ZZ)"},
		{ptr(""), ptr("Paese"), nil, "Paese"},
		{ptr("00000"), nil, ptr(""), "00000"},
		{nil, ptr(""), nil, ""},
		{nil, nil, nil, ""},
	} {
		d := Cortesia{AcquirenteCAP: c.cap, AcquirenteCitta: c.citta, AcquirenteProvincia: c.prov}
		if got := cittaAcquirente(d); got != c.vuole {
			t.Errorf("%v %v %v: %q", c.cap, c.citta, c.prov, got)
		}
	}
}

// preLine tiene gli a capo e collassa gli spazi di ogni riga.
func TestPreLine(t *testing.T) {
	for in, vuole := range map[string]string{
		"  a   b \n\n c\t d  ": "a b\n\nc d",
		"a\r\nb\rc":            "a\nb\nc",
		"":                     "",
	} {
		if got := preLine(in); got != vuole {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// inventario: VEN-20
// Testo lungo (descrizione di 2000 caratteri con i suoi a capo, condizioni lunghe): il documento
// continua su altre pagine A4, con tutto il testo e un solo QR; le date non valide non fanno un
// documento.
func TestCortesiaLunga(t *testing.T) {
	c := cortesiaBase()
	c.Descrizione = strings.Repeat("Riga di descrizione inventata numero uno.\n", 48)[:2000]
	c.Condizioni = strings.Repeat("Condizione di prova che va a capo più volte nella pagina. ", 120) + "\nULTIMA"
	l, rr := cortesia(t, c, qrBase())
	if len(l.Pagine) < 2 {
		t.Fatalf("%d pagine", len(l.Pagine))
	}
	n := 0
	for _, p := range l.Pagine {
		if math.Abs(p.Larghezza-210) > 0.01 || math.Abs(p.Altezza-297) > 0.01 {
			t.Fatalf("pagina %v×%v", p.Larghezza, p.Altezza)
		}
		for _, r := range p.Righe {
			if r.Y < 12 || r.Y > 297-12 {
				t.Fatalf("riga fuori dai margini: %+v", r)
			}
		}
		qq, err := lettura.CodiciQR(p)
		if err != nil {
			t.Fatal(err)
		}
		n += len(qq)
	}
	if n != 1 {
		t.Fatalf("%d QR", n)
	}
	tt := testi(rr)
	if strings.Count(tutto(rr), "Riga di descrizione inventata numero uno.") != 47 {
		t.Fatalf("descrizione: %d righe", strings.Count(tutto(rr), "Riga di descrizione inventata numero uno."))
	}
	indice(t, tt, "ULTIMA")
	indice(t, tt, "Grazie per l'acquisto")

	for _, d := range []struct{ vendita, fine string }{{"2026-02-30", "2028-01-01"}, {"2026-03-15", "15/03/2028"}, {"", "2028-03-15"}} {
		c := cortesiaBase()
		c.DataVendita, c.GaranziaAl = d.vendita, d.fine
		if _, err := DocumentoCortesia(c, qrBase()); !errors.Is(err, errDataGuasta) {
			t.Errorf("%+v: %v", d, err)
		}
	}
}

// inventario: VEN-20
// I due riquadri sono affiancati, larghi uguali con 4 mm in mezzo e alti uguali (quello del più
// lungo), e contengono tutto il loro testo; un riquadro più alto della pagina non fa il documento.
func TestCortesiaRiquadriParti(t *testing.T) {
	c := cortesiaBase()
	c.AcquirenteIndirizzo = ptr(strings.Repeat("Via lunghissima inventata ", 10))
	l, rr := cortesia(t, c, qrBase())
	p := l.Pagine[0]
	var box []lettura.Rettangolo
	for _, r := range p.Rettangoli {
		if math.Abs(r.L-89) < 0.01 && r.A > 20 {
			box = append(box, r)
		}
	}
	if len(box) != 2 || math.Abs(box[0].Y-box[1].Y) > 0.01 || math.Abs(box[0].A-box[1].A) > 0.01 ||
		math.Abs(box[0].X-14) > 0.01 || math.Abs(box[1].X-(14+89+4)) > 0.01 {
		t.Fatalf("riquadri %+v", box)
	}
	tt := testi(rr)
	da, a := indice(t, tt, "VENDITORE"), indice(t, tt, "DESCRIZIONE")
	ultima := 0.0
	for _, r := range rr[da:a] {
		b := box[0]
		if r.X > box[1].X {
			b = box[1]
		}
		if !(r.Y > b.Y+3 && r.Y < b.Y+b.A-3) || r.X < b.X+4 {
			t.Fatalf("%+v fuori dal riquadro %+v", r, b)
		}
		ultima = max(ultima, r.Y)
	}
	// Il più lungo è l'acquirente: il riquadro finisce dopo la sua ultima riga, con il padding.
	if math.Abs(box[0].Y+box[0].A-(ultima+pdf.Discesa*9*mmPerPt+0.6+3+px)) > 0.01 {
		t.Fatalf("riquadri alti %v, ultima riga a %v", box[0].A, ultima)
	}
	// Con il venditore più lungo la tabella comincia sotto i riquadri, non sotto l'ultima riga
	// dell'acquirente.
	c = cortesiaBase()
	c.VenditoreIndirizzo = ptr(strings.Repeat("Piazza lunghissima inventata ", 10))
	l, rr = cortesia(t, c, qrBase())
	for _, r := range l.Pagine[0].Rettangoli {
		if math.Abs(r.L-89) < 0.01 && r.A > 20 {
			if d := rr[indice(t, testi(rr), "DESCRIZIONE")]; d.Y < r.Y+r.A+4 {
				t.Fatalf("DESCRIZIONE a %v, riquadri fino a %v", d.Y, r.Y+r.A)
			}
		}
	}
	c.AcquirenteIndirizzo = ptr(strings.Repeat("Via ", 5000))
	if _, err := DocumentoCortesia(c, qrBase()); !errors.Is(err, errRiquadroAlt) {
		t.Fatal(err)
	}
}

// quadrato tiene il centro della foto (object-fit: cover): da una foto con i bordi rossi e il quadrato
// centrale verde, orizzontale o verticale, esce un quadrato tutto verde del lato voluto.
func TestQuadratoRitagliaAlCentro(t *testing.T) {
	for _, d := range [][2]int{{300, 100}, {100, 300}, {100, 100}} {
		w, h := d[0], d[1]
		img := image.NewNRGBA(image.Rect(10, 20, 10+w, 20+h))
		lato := min(w, h)
		for y := range h {
			for x := range w {
				c := color.NRGBA{255, 0, 0, 255}
				if x >= (w-lato)/2 && x < (w-lato)/2+lato && y >= (h-lato)/2 && y < (h-lato)/2+lato {
					c = color.NRGBA{0, 255, 0, 255}
				}
				img.Set(10+x, 20+y, c)
			}
		}
		q := quadrato(img)
		if q.Bounds().Dx() != pixelFoto || q.Bounds().Dy() != pixelFoto {
			t.Fatalf("%v: %v", d, q.Bounds())
		}
		for _, pt := range [][2]int{{0, 0}, {pixelFoto - 1, 0}, {0, pixelFoto - 1}, {pixelFoto - 1, pixelFoto - 1}, {pixelFoto / 2, pixelFoto / 2}} {
			r, g, _, _ := q.At(pt[0], pt[1]).RGBA()
			if r > 0x1000 || g < 0xf000 {
				t.Fatalf("%v: pixel %v = %v", d, pt, q.At(pt[0], pt[1]))
			}
		}
	}
}

// estremi collassa gli spazi come il CSS: «a  b» è largo come «a b».
func TestEstremiSpaziCollassati(t *testing.T) {
	d, err := pdf.Nuovo(100, 100)
	if err != nil {
		t.Fatal(err)
	}
	c := pdf.Casella{Testo: "Bottega  Sintetica ", Corpo: 20, Grassetto: true}
	min1, max1, err := estremi(d, c)
	if err != nil {
		t.Fatal(err)
	}
	c.Testo = "Bottega Sintetica"
	min2, max2, _ := estremi(d, c)
	c.Testo = "Sintetica"
	w, _ := d.LarghezzaCasella(c)
	if min1 != min2 || max1 != max2 || min1 != w || !(max1 > w) {
		t.Fatalf("%v %v %v %v %v", min1, max1, min2, max2, w)
	}
}

// inventario: VEN-20
// Qualunque sia la lunghezza delle condizioni, testo, filetti e riquadri restano dentro i margini di
// ogni pagina, anche quando la nota o la versione sostituita cadono a cavallo di due pagine.
func TestCortesiaDentroIMargini(t *testing.T) {
	c := cortesiaBase()
	c.Sostituita = true
	for n := 20; n < 90; n++ {
		c.Condizioni = strings.Repeat("Condizione di prova lunga una riga intera o quasi, inventata per il test. ", n)
		l, _ := cortesia(t, c, qrBase())
		for i, p := range l.Pagine {
			for _, r := range p.Righe {
				if r.Y < 12 || r.Y > 285 {
					t.Fatalf("%d, pagina %d: riga %+v", n, i, r)
				}
			}
			for _, r := range p.Rettangoli {
				if r.Y < 12-0.01 || r.Y+r.A > 285+0.01 {
					t.Fatalf("%d, pagina %d: rettangolo %+v", n, i, r)
				}
			}
		}
	}
}

var (
	reBlocco = regexp.MustCompile(`(?s)BT\n(.*?)\nET`)
	reRG     = regexp.MustCompile(`([0-9.]+) ([0-9.]+) ([0-9.]+) rg`)
)

// coloriTesto sono i colori (operatore rg) dei blocchi di testo del PDF, nell'ordine del contenuto: il
// lettore dei PDF non legge i colori, qui si leggono dal flusso grezzo (gopdf scrive un blocco BT…ET per
// riga, quindi il k-esimo colore è quello della k-esima riga letta). Solo per i PDF di una pagina.
func coloriTesto(t *testing.T, b []byte) []string {
	t.Helper()
	var out []string
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(b, -1) {
		z, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		d, err := io.ReadAll(z)
		if err != nil || !bytes.Contains(d, []byte(" Tf ")) {
			continue
		}
		for _, bl := range reBlocco.FindAllSubmatch(d, -1) {
			c := reRG.FindSubmatch(bl[1])
			if c == nil {
				t.Fatalf("blocco senza colore: %q", bl[1])
			}
			out = append(out, string(c[1])+" "+string(c[2])+" "+string(c[3]))
		}
	}
	return out
}

// rgb è il colore come lo scrive gopdf.
func rgb(c pdf.Colore) string {
	return fmt.Sprintf("%.3f %.3f %.3f", float64(c.R)/255, float64(c.G)/255, float64(c.B)/255)
}

// inventario: VEN-20
// I colori del testo, letti dal flusso grezzo: l'insegna con la prima parola nera (#222) e il resto in oro,
// il titolo, le etichette dei riquadri e «Grazie» in oro, le righe del venditore #555, la nota #444 anche
// nel pezzo in grassetto, «GARANZIA» #333, il suggerimento #444.
func TestCortesiaColori(t *testing.T) {
	b, err := DocumentoCortesia(cortesiaBase(), qrBase())
	if err != nil {
		t.Fatal(err)
	}
	l, err := lettura.Leggi(b)
	if err != nil {
		t.Fatal(err)
	}
	rr := l.Pagine[0].Righe
	col := coloriTesto(t, b)
	if len(col) != len(rr) {
		t.Fatalf("%d colori per %d righe", len(col), len(rr))
	}
	tt := testi(rr)
	for s, c := range map[string]pdf.Colore{
		"Bottega": testoCortesia, "Sintetica": oroCortesia, "Preziosi": oroCortesia, "DOCUMENTO DI CORTESIA /": oroCortesia,
		"VENDITORE": oroCortesia, "ACQUIRENTE": oroCortesia, "Grazie per l'acquisto": oroCortesia, "Prova S.r.l.": grigio555,
		NotaCortesiaFiscale: grigio444, "Documento di cortesia —": grigio444, "Inquadra il QR": grigio444, "GARANZIA": grigio333,
		"Rif. SN-PROVA-1": grigio, "N. documento": grigio555, "V-2026-0007": testoCortesia,
	} {
		i := indice(t, tt, s)
		if s == "GARANZIA" {
			i = indice(t, tt[i+1:], s) + i + 1 // la prima è la seconda riga del titolo
		}
		if col[i] != rgb(c) {
			t.Errorf("%q: %s, atteso %s", s, col[i], rgb(c))
		}
	}
}

// inventario: VEN-20
// Con la sola insegna (nessuna riga del venditore) la colonna di destra è la più alta: il filetto va sotto
// «Canale», non sotto l'insegna.
func TestCortesiaFilettoSottoLaColonnaPiuAlta(t *testing.T) {
	c := cortesiaBase()
	c.VenditoreRagioneSociale, c.VenditoreIndirizzo, c.VenditorePartitaIVA = nil, nil, nil
	c.VenditoreEmail, c.VenditoreEmailVendite, c.VenditoreTelefono = nil, nil, nil
	l, rr := cortesia(t, c, qrBase())
	canale := rr[indice(t, testi(rr), "Vinted")]
	var filetto *lettura.Rettangolo
	for _, r := range l.Pagine[0].Rettangoli {
		if math.Abs(r.L-182) < 0.01 && math.Abs(r.A-2.2*mmPerPt) < 0.01 {
			filetto = &r
			break
		}
	}
	if filetto == nil || filetto.Y < canale.Y+1+3 {
		t.Fatalf("filetto %+v, «Canale» a %v", filetto, canale.Y)
	}
}

// inventario: VEN-20
// Il prezzo sta sulla linea di base della prima riga della descrizione; un prezzo importato lungo (120
// caratteri) non esce dal foglio: la colonna è al più metà del corpo e il prezzo va a capo, la
// descrizione resta a sinistra e il filetto della riga va sotto il prezzo (correzione B2).
func TestCortesiaPrezzo(t *testing.T) {
	_, rr := cortesia(t, cortesiaBase(), qrBase())
	tt := testi(rr)
	if p, d := rr[indice(t, tt, "123,45 €")], rr[indice(t, tt, "Anello in argento con pietra blu")]; math.Abs(p.Y-d.Y) > 0.01 {
		t.Fatalf("prezzo a %v, descrizione a %v", p.Y, d.Y)
	}
	c := cortesiaBase()
	c.PrezzoTesto = ptr(strings.Repeat("1234567890", 12))
	l, rr := cortesia(t, c, qrBase())
	tt = testi(rr)
	da := indice(t, tt, "PREZZO")
	var prezzo []lettura.Riga
	for _, r := range rr[da+1:] {
		if r.Corpo == 10 && r.X > 14+91 {
			prezzo = append(prezzo, r)
		}
	}
	if len(prezzo) < 2 || !strings.HasSuffix(prezzo[len(prezzo)-1].Testo, "€") {
		t.Fatalf("prezzo %+v", prezzo)
	}
	for i, r := range prezzo {
		if i > 0 && math.Abs(r.Y-prezzo[i-1].Y-pdf.AltezzaRiga(pdf.Casella{Corpo: 10})) > 0.01 {
			t.Fatalf("righe del prezzo a %v e %v", prezzo[i-1].Y, r.Y)
		}
		if r.X < 14+91 || r.X > 196 {
			t.Fatalf("prezzo fuori dalla sua colonna: %+v", r)
		}
	}
	if d := rr[indice(t, tt, "Anello in argento con pietra blu")]; math.Abs(d.X-15) > 0.01 {
		t.Fatalf("descrizione %+v", d)
	}
	ultima := prezzo[len(prezzo)-1].Y
	for _, r := range l.Pagine[0].Rettangoli {
		if math.Abs(r.L-182) < 0.01 && math.Abs(r.A-0.5*mmPerPt) < 0.01 && r.Y < ultima+2.5 {
			t.Fatalf("filetto della riga a %v, ultima riga del prezzo a %v", r.Y, ultima)
		}
	}
}

// inventario: VEN-20
// La nota e «Versione sostituita» hanno il loro riquadro (i bordi a sinistra e a destra accanto a ogni
// riga), anche quando cadono a cavallo di due pagine: ogni pezzo ha i suoi bordi sulla sua pagina.
func TestCortesiaRiquadriDellaNota(t *testing.T) {
	c := cortesiaBase()
	c.Sostituita = true
	divisa := false
	for n := 20; n < 90; n++ {
		c.Condizioni = strings.Repeat("Condizione di prova lunga una riga intera o quasi, inventata per il test. ", n)
		l, _ := cortesia(t, c, qrBase())
		pagine := map[int]bool{}
		for i, p := range l.Pagine {
			for _, r := range p.Righe {
				if r.Corpo != 8 {
					continue
				}
				pagine[i] = true
				sx, dx := false, false
				for _, b := range p.Rettangoli {
					if math.Abs(b.L-px) < 0.01 && b.Y <= r.Y && b.Y+b.A >= r.Y {
						sx = sx || math.Abs(b.X-14) < 0.01
						dx = dx || math.Abs(b.X+b.L-196) < 0.01
					}
				}
				if !sx || !dx {
					t.Fatalf("%d, pagina %d: %q senza i bordi del riquadro", n, i, r.Testo)
				}
			}
		}
		divisa = divisa || len(pagine) > 1
	}
	if !divisa {
		t.Fatal("nessuna lunghezza divide la nota fra due pagine: la prova non prova niente")
	}
}

// inventario: VEN-20
// L'ordine del testo estratto è quello di Chromium (D-24, banco s157b): l'insegna prima di «DOCUMENTO DI CORTESIA /
// GARANZIA» (prima la colonna di sinistra dell'intestazione, con le righe del venditore, poi la destra) e il prezzo dopo la
// descrizione e il «Rif.» (prima la cella della descrizione, poi quella del prezzo). Anche con un prezzo importato lungo,
// che va a capo, e con una descrizione lunga.
func TestCortesiaOrdineDelTesto(t *testing.T) {
	for nome, c := range map[string]Cortesia{
		"base": cortesiaBase(),
		"prezzo importato lungo e descrizione lunga": func() Cortesia {
			c := cortesiaBase()
			c.PrezzoCentesimi, c.PrezzoTesto = nil, ptr("Prezzo importato inventato molto lungo che va a capo nella sua colonna")
			c.Descrizione = strings.Repeat("Descrizione inventata lunga. ", 20)
			return c
		}(),
	} {
		l, _ := cortesia(t, c, qrBase())
		testo := lettura.TestoNormalizzato(l)
		pos := func(s string) int {
			t.Helper()
			i := strings.Index(testo, s)
			if i < 0 {
				t.Fatalf("%s: manca %q in %q", nome, s, testo)
			}
			return i
		}
		insegna, titolo := pos("Bottega Sintetica Preziosi"), pos(TitoloCortesia)
		ragione, tabella := pos("Prova S.r.l."), pos("N. documento")
		if !(insegna < ragione && ragione < titolo && titolo < tabella) {
			t.Errorf("%s: intestazione fuori ordine: insegna %d, ragione sociale %d, titolo %d, tabella %d", nome, insegna, ragione, titolo, tabella)
		}
		prezzo := pos(strings.Fields(vendite.PrezzoDaMostrare(c.PrezzoTesto, c.PrezzoCentesimi))[0])
		desc, rif := pos(strings.Join(strings.Fields(c.Descrizione)[:2], " ")), pos("Rif. SN-PROVA-1")
		if !(pos("DESCRIZIONE") < pos("PREZZO") && pos("PREZZO") < desc && desc < rif && rif < prezzo && prezzo < pos("mesi — valida")) {
			t.Errorf("%s: riga del prezzo fuori ordine: descrizione %d, rif %d, prezzo %d", nome, desc, rif, prezzo)
		}
	}
}

// inventario: VEN-20
// Il prezzo si disegna dopo la descrizione (ordine di Chromium, 157) ma resta sulla prima pagina, alla linea della prima
// riga della descrizione, anche quando la descrizione (con i suoi a capo) continua sulla pagina dopo; il resto segue la
// descrizione sulla pagina dopo.
func TestCortesiaPrezzoConDescrizioneSuDuePagine(t *testing.T) {
	c := cortesiaBase()
	c.Descrizione = "Prima riga inventata" + strings.Repeat("\nriga", 90)
	l, _ := cortesia(t, c, qrBase())
	if len(l.Pagine) < 2 {
		t.Fatalf("%d pagine: la descrizione non va sulla pagina dopo", len(l.Pagine))
	}
	var prezzo, prima *lettura.Riga
	for i, p := range l.Pagine {
		for j, r := range p.Righe {
			switch {
			case r.Testo == "123,45 €":
				if i != 0 {
					t.Errorf("prezzo sulla pagina %d", i+1)
				}
				prezzo = &l.Pagine[i].Righe[j]
			case r.Testo == "Prima riga inventata" && i == 0:
				prima = &l.Pagine[i].Righe[j]
			}
		}
	}
	if prezzo == nil || prima == nil || math.Abs(prezzo.Y-prima.Y) > 0.01 {
		t.Fatalf("prezzo %+v, prima riga %+v", prezzo, prima)
	}
	// Dopo il prezzo il flusso torna sulla pagina dove è arrivata la descrizione: il resto (Rif., garanzia, piede) non
	// finisce sulla prima pagina.
	for _, r := range l.Pagine[0].Righe {
		if r.Testo == "Rif. SN-PROVA-1" || r.Testo == "24 mesi — valida fino al 15/03/2028" || r.Testo == "Grazie per l'acquisto" {
			t.Errorf("%q sulla prima pagina", r.Testo)
		}
	}
}
