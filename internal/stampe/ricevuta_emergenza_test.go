package stampe

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
)

// La ricevuta della riga del registro di emergenza (slice 186, EME-15), come EmergencyDocuments.receipt_html/3 e
// render_pdf/1 dello standalone a go-baseline. Tutti i dati sono inventati.

// ricevutaFixture sono i dati con cui il motore dello standalone (immagine fab-225 = go-baseline, ChromicPDF) ha fatto
// le due fixture chromium-ricevuta-emergenza-riga.pdf e -storno.pdf: lo script è nella sezione della 186 di
// docs/SVILUPPO.md.
func ricevutaFixture(storno bool) emergenza.RicevutaLetta {
	ev := emergenza.EventoSalvato{ID: 3, Inizio: time.Date(2026, 11, 20, 14, 5, 0, 0, time.UTC)}
	if storno {
		di := int64(7)
		return emergenza.RicevutaLetta{Evento: ev, Riga: emergenza.RigaSalvata{ID: 8, Numero: 13, Anno: 2026,
			Il: time.Date(2026, 11, 20, 15, 20, 0, 0, time.UTC), Descrizione: "STORNO Batteria sintetica", Imponibile: -455, IVA: -45,
			Lordo: -500, Aliquota: 10, Pagamento: "contanti", StornoDi: &di}}
	}
	return emergenza.RicevutaLetta{Evento: ev,
		Riga: emergenza.RigaSalvata{ID: 7, Numero: 12, Anno: 2026, Il: time.Date(2026, 11, 20, 15, 10, 0, 0, time.UTC),
			Cliente: testo("Cliente <Sintetico> & 7"), Descrizione: `Riparazione sintetica "anello" & <catenina>`, Imponibile: 2910,
			IVA: 640, Lordo: 3550, Aliquota: 22, Pagamento: "non_riscosso"},
		Negozio: &emergenza.NegozioDocumenti{Nome: "Bottega Sintetica", Indirizzo: testo("Via Inventata 1"), Citta: testo("Cittàfinta"),
			PartitaIVA: testo("00000000000"), CodiceFiscale: testo("SNTBTG00A01H501X")}}
}

func leggiRicevutaEmergenza(t *testing.T, r emergenza.RicevutaLetta) (*lettura.Documento, []string) {
	t.Helper()
	b, err := RicevutaEmergenza(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("non un PDF: %q", b[:min(len(b), 8)])
	}
	l, err := lettura.Leggi(b)
	if err != nil {
		t.Fatal(err)
	}
	var righe []string
	for _, p := range l.Pagine {
		for _, x := range p.Righe {
			righe = append(righe, x.Testo)
		}
	}
	return l, righe
}

// inventario: EME-15
// D-24 senza banco: la ricevuta del Go per la riga e per lo storno ha lo stesso formato (A4, una pagina) e lo stesso
// testo normalizzato dei due PDF che il motore dello standalone ha fatto con gli stessi dati, salvo l'emoji «📋» davanti
// all'intestazione del riquadro, che il Go non scrive (D-174).
func TestRicevutaEmergenzaComeQuellaDiChromium(t *testing.T) {
	for nome, storno := range map[string]bool{"riga": false, "storno": true} {
		b, err := os.ReadFile("../pdf/lettura/testdata/chromium-ricevuta-emergenza-" + nome + ".pdf")
		if err != nil {
			t.Fatal(err)
		}
		chromium, err := lettura.Leggi(b)
		if err != nil {
			t.Fatal(err)
		}
		l, _ := leggiRicevutaEmergenza(t, ricevutaFixture(storno))
		if lettura.Formato(l) != lettura.Formato(chromium) || lettura.Formato(l) != "210x297" {
			t.Errorf("%s: formato %q, Chromium %q", nome, lettura.Formato(l), lettura.Formato(chromium))
		}
		atteso := lettura.TestoNormalizzato(chromium)
		if strings.Count(atteso, "📋 ") != 1 {
			t.Fatalf("%s: la fixture non ha l'emoji una volta: %q", nome, atteso)
		}
		atteso = strings.Replace(atteso, "📋 ", "", 1) // D-174
		if got := lettura.TestoNormalizzato(l); got != atteso {
			t.Errorf("%s: testo:\n%q\nChromium con la D-174:\n%q", nome, got, atteso)
		}
	}
}

// inventario: EME-15
// Le righe una per una, nell'ordine di receipt_html/3: il nome del negozio, «via - città», la riga fiscale, il riquadro
// con l'intestazione presa da emergenza.TitoloRicevuta (una riga sola per lei, senza emoji né «�»), i dati (Cliente solo
// se c'è), la tabella e il piè. Importi col punto, il pagamento grezzo, la data e l'ora a Roma (anche con l'ora legale).
func TestRicevutaEmergenzaRighe(t *testing.T) {
	r := ricevutaFixture(false)
	r.Evento.Inizio = time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC) // 2 luglio a Roma
	_, righe := leggiRicevutaEmergenza(t, r)
	tutto := strings.Join(righe, "\n")
	for _, vietato := range []string{"📋", "�", "&amp;", "&lt;"} {
		if strings.Contains(tutto, vietato) {
			t.Errorf("%q nella ricevuta:\n%s", vietato, tutto)
		}
	}
	titoli := 0
	for _, x := range righe {
		if strings.TrimSpace(x) == emergenza.TitoloRicevuta {
			titoli++
		}
	}
	if titoli != 1 {
		t.Errorf("l'intestazione %q in %d righe:\n%s", emergenza.TitoloRicevuta, titoli, tutto)
	}
	got := lettura.Normalizza(strings.Join(righe, " "))
	pos := 0
	for _, a := range []string{"Bottega Sintetica Via Inventata 1 - Cittàfinta P.IVA 00000000000 · C.F. SNTBTG00A01H501X Documento",
		"N. progressivo 12 / 2026 Data / Ora 20/11/2026 16:10 Cliente Cliente <Sintetico> & 7 Evento emergenza #3 — inizio 02/07/2026 00:30",
		"Descrizione Imponibile IVA 22% Totale Riparazione sintetica \"anello\" & <catenina> 29.10 € 6.40 € 35.50 € TOTALE 35.50 € Pagamento non_riscosso",
		emergenza.PiedeRicevuta} {
		i := strings.Index(got[pos:], a)
		if i < 0 {
			t.Fatalf("manca, o fuori ordine, %q in\n%s", a, got)
		}
		pos += i + len(a)
	}
	if !strings.HasSuffix(got, emergenza.PiedeRicevuta) {
		t.Errorf("il piè non è l'ultimo: %q", got)
	}
}

// inventario: EME-15
// Le parti facoltative della testa e dei dati: senza profilo «Negozio» e nessun'altra riga; la città senza la via non si
// stampa; le tre varianti della riga fiscale (P.IVA e C.F., P.IVA al posto del C.F. mancante o vuoto, nessuna riga senza
// P.IVA); senza cliente nessuna riga «Cliente».
func TestRicevutaEmergenzaFacoltativi(t *testing.T) {
	vuoto := ""
	for _, c := range []struct {
		nome  string
		n     *emergenza.NegozioDocumenti
		testa string // il testo prima dell'intestazione del riquadro
	}{
		{"senza profilo", nil, "Negozio"},
		{"città sola", &emergenza.NegozioDocumenti{Nome: "B", Citta: testo("Cittàfinta")}, "B"},
		{"p.iva senza c.f.", &emergenza.NegozioDocumenti{Nome: "B", PartitaIVA: testo("01234567890")}, "B P.IVA 01234567890 · C.F. 01234567890"},
		{"c.f. vuoto", &emergenza.NegozioDocumenti{Nome: "B", PartitaIVA: testo("01234567890"), CodiceFiscale: &vuoto},
			"B P.IVA 01234567890 · C.F. 01234567890"},
		{"p.iva e c.f.", &emergenza.NegozioDocumenti{Nome: "B", Indirizzo: testo("Via Uno"), PartitaIVA: testo("01234567890"),
			CodiceFiscale: testo("SNTBTG00A01H501X")}, "B Via Uno P.IVA 01234567890 · C.F. SNTBTG00A01H501X"},
		{"c.f. senza p.iva", &emergenza.NegozioDocumenti{Nome: "B", CodiceFiscale: testo("SNTBTG00A01H501X")}, "B"},
	} {
		r := ricevutaFixture(true)
		r.Negozio = c.n
		_, righe := leggiRicevutaEmergenza(t, r)
		got := lettura.Normalizza(strings.Join(righe, " "))
		if !strings.HasPrefix(got, c.testa+" "+emergenza.TitoloRicevuta+" ") {
			t.Errorf("%s: %q", c.nome, got)
		}
		if strings.Contains(got, "Cliente") {
			t.Errorf("%s: «Cliente» senza cliente: %q", c.nome, got)
		}
	}
}

// inventario: EME-15
// Una pagina A4 con i margini 18×16 mm (@page): con i testi più lunghi che i campi accettano (255 caratteri di
// descrizione e di cliente, anche una parola sola, un nome del negozio lungo) ogni riga resta fra 16 e 194 mm in
// larghezza (la fine misurata con il font e il peso della riga) e fra 18 e 279 mm in altezza (dalla cima alla discesa
// del carattere), e il testo resta tutto.
func TestRicevutaEmergenzaDentroIMargini(t *testing.T) {
	misura, err := pdf.Nuovo(210, 297)
	if err != nil {
		t.Fatal(err)
	}
	lunga := strings.Repeat("Anello in oro giallo con incisione ", 8)[:255]
	parola := strings.Repeat("Ò", 255)
	for _, descr := range []string{lunga, parola} {
		r := ricevutaFixture(false)
		r.Riga.Descrizione, r.Riga.Cliente = descr, &descr
		r.Negozio.Nome = strings.Repeat("Bottega Sintetica ", 6)
		r.Riga.Lordo, r.Riga.Imponibile, r.Riga.IVA = 99999999999, 81967213114, 18032786885
		b, err := RicevutaEmergenza(r)
		if err != nil {
			t.Fatal(err)
		}
		l, righe := leggiRicevutaEmergenza(t, r)
		if len(l.Pagine) != 1 || lettura.Formato(l) != "210x297" {
			t.Errorf("pagine %q", lettura.Formato(l))
		}
		stili := stiliTesto(t, b)
		for i, x := range l.Pagine[0].Righe {
			w, err := misura.LarghezzaCasella(pdf.Casella{Testo: x.Testo, Corpo: x.Corpo, Grassetto: stili[i].grassetto})
			if err != nil {
				t.Fatal(err)
			}
			alto := x.Y - pdf.Ascesa*x.Corpo*mmPerPt
			basso := x.Y + pdf.Discesa*x.Corpo*mmPerPt
			if x.X < 16-0.01 || x.X+w > 194+0.01 || alto < 18-0.01 || basso > 279+0.01 {
				t.Errorf("riga fuori dai margini (%.2f–%.2f × %.2f–%.2f): %+v", x.X, x.X+w, alto, basso, x)
			}
		}
		got := strings.ReplaceAll(lettura.Normalizza(strings.Join(righe, "")), " ", "")
		if strings.Count(got, strings.ReplaceAll(descr, " ", "")) != 2 || !strings.Contains(got, "999999999.99€") {
			t.Errorf("testo perso: %q", got)
		}
	}
}

// inventario: EME-15
// Il titolo del PDF è quello del <title> di receipt_html/3, «Ricevuta emergenza #N/AAAA», che Chromium copia nei
// metadati e il visualizzatore mostra nella scheda (UTF-16BE con il BOM, come lo scrive il motore).
func TestRicevutaEmergenzaTitolo(t *testing.T) {
	for storno, titolo := range map[bool]string{false: "Ricevuta emergenza #12/2026", true: "Ricevuta emergenza #13/2026"} {
		b, err := RicevutaEmergenza(ricevutaFixture(storno))
		if err != nil {
			t.Fatal(err)
		}
		var h strings.Builder
		for _, r := range titolo {
			fmt.Fprintf(&h, "%04X", r)
		}
		if !bytes.Contains(b, []byte("/Title <FEFF"+h.String()+">")) {
			t.Errorf("manca il titolo %q", titolo)
		}
	}
}

// stileTesto è il font e il colore di un blocco di testo del flusso grezzo: il lettore dei PDF non li legge.
type stileTesto struct {
	grassetto bool
	colore    string
}

var reTf = regexp.MustCompile(`/F([0-9]+) [0-9.]+ Tf`)

// flussiDiContenuto sono i flussi di contenuto della pagina (quelli con del testo), decompressi.
func flussiDiContenuto(b []byte) [][]byte {
	var out [][]byte
	for _, m := range regexp.MustCompile(`(?s)stream\r?\n(.*?)endstream`).FindAllSubmatch(b, -1) {
		z, err := zlib.NewReader(bytes.NewReader(m[1]))
		if err != nil {
			continue
		}
		d, err := io.ReadAll(z)
		if err == nil && bytes.Contains(d, []byte(" Tf ")) {
			out = append(out, d)
		}
	}
	return out
}

// stiliTesto dà font e colore di ogni blocco BT…ET, nell'ordine delle righe lette (gopdf scrive un blocco per riga;
// /F1 è DejaVu Sans, /F2 il grassetto, nell'ordine in cui pdf.Nuovo li aggiunge). Solo PDF di una pagina.
func stiliTesto(t *testing.T, b []byte) []stileTesto {
	t.Helper()
	var out []stileTesto
	for _, d := range flussiDiContenuto(b) {
		for _, bl := range reBlocco.FindAllSubmatch(d, -1) {
			f, c := reTf.FindSubmatch(bl[1]), reRG.FindSubmatch(bl[1])
			if f == nil || c == nil {
				t.Fatalf("blocco senza font o colore: %q", bl[1])
			}
			out = append(out, stileTesto{grassetto: string(f[1]) == "2", colore: string(c[1]) + " " + string(c[2]) + " " + string(c[3])})
		}
	}
	return out
}

var reRettangolo = regexp.MustCompile(`([0-9.]+) ([0-9.]+) ([0-9.]+) rg\nq\n[-0-9. ]+ re f`)

// coloriRettangoli sono i colori dei rettangoli pieni, nell'ordine dei Rettangoli letti.
func coloriRettangoli(b []byte) []string {
	var out []string
	for _, d := range flussiDiContenuto(b) {
		for _, m := range reRettangolo.FindAllSubmatch(d, -1) {
			out = append(out, string(m[1])+" "+string(m[2])+" "+string(m[3]))
		}
	}
	return out
}

// inventario: EME-15
// Pesi, corpi e colori di receipt_html/3, letti dal flusso grezzo: il nome 15 pt grassetto; le righe della testa 10 pt
// #444; il titolo del riquadro in grassetto e l'avviso no, 10 pt; le etichette dei dati #555 e normali, «N. progressivo»
// in grassetto; le intestazioni della tabella in grassetto, i valori no; «TOTALE» e il suo importo 13 pt grassetto,
// «Pagamento» 11 pt normale; il piè 9 pt #555. I rettangoli: il filetto nero della testa, lo sfondo #fff7ed del riquadro
// largo quanto il corpo e il bordo #d97706 di 4 px alto quanto lui, i filetti #ccc delle righe della tabella.
func TestRicevutaEmergenzaStili(t *testing.T) {
	b, err := RicevutaEmergenza(ricevutaFixture(false))
	if err != nil {
		t.Fatal(err)
	}
	l, err := lettura.Leggi(b)
	if err != nil {
		t.Fatal(err)
	}
	rr := l.Pagine[0].Righe
	st := stiliTesto(t, b)
	if len(st) != len(rr) {
		t.Fatalf("%d stili per %d righe", len(st), len(rr))
	}
	tt := testi(rr)
	for _, c := range []struct {
		testo     string
		corpo     float64
		grassetto bool
		colore    pdf.Colore
	}{
		{"Bottega Sintetica", 15, true, nero111}, {"Via Inventata 1 - Cittàfinta", 10, false, grigio444},
		{emergenza.TitoloRicevuta, 10, true, nero111}, {"N. progressivo", 10, false, grigio555}, {"12 / 2026", 10, true, nero111},
		{"Data / Ora", 10, false, grigio555}, {"20/11/2026 16:10", 10, false, nero111}, {"Descrizione", 11, true, nero111},
		{"IVA 22%", 11, true, nero111}, {"29.10 €", 11, false, nero111}, {"TOTALE", 13, true, nero111},
		{"Pagamento", 11, false, nero111}, {"non_riscosso", 11, false, nero111},
	} {
		i := indice(t, tt, c.testo)
		if rr[i].Corpo != c.corpo || st[i].grassetto != c.grassetto || st[i].colore != rgb(c.colore) {
			t.Errorf("%q: %v pt grassetto %v %s, attesi %v %v %s", c.testo, rr[i].Corpo, st[i].grassetto, st[i].colore, c.corpo,
				c.grassetto, rgb(c.colore))
		}
	}
	// L'avviso dopo il titolo è normale; l'importo di TOTALE è 13 pt grassetto (l'ultimo «35.50 €»).
	avviso := indice(t, tt, emergenza.TitoloRicevuta) + 1
	if st[avviso].grassetto || !strings.HasPrefix(tt[avviso], " — emesso") {
		t.Errorf("avviso %q grassetto %v", tt[avviso], st[avviso].grassetto)
	}
	tot := indice(t, tt, "TOTALE") + 1
	if tt[tot] != "35.50 €" || rr[tot].Corpo != 13 || !st[tot].grassetto {
		t.Errorf("importo di TOTALE %q %v pt grassetto %v", tt[tot], rr[tot].Corpo, st[tot].grassetto)
	}
	if piè := len(rr) - 1; rr[piè].Corpo != 9 || st[piè].colore != rgb(grigio555) {
		t.Errorf("piè %+v %+v", rr[piè], st[piè])
	}
	rect, col := l.Pagine[0].Rettangoli, coloriRettangoli(b)
	if len(rect) != 7 || len(col) != 7 {
		t.Fatalf("%d rettangoli, %d colori: %+v", len(rect), len(col), rect)
	}
	vicino := func(a, b float64) bool { return math.Abs(a-b) < 0.01 }
	for i, c := range []struct {
		l, a   float64
		colore pdf.Colore
	}{{178, 2 * px, pdf.Nero}, {178, -1, pdf.Colore{R: 0xff, G: 0xf7, B: 0xed}}, {4 * px, -1, pdf.Colore{R: 0xd9, G: 0x77, B: 0x06}}, {178, px, grigioCCC}, {178, px, grigioCCC},
		{178, px, grigioCCC}, {178, px, grigioCCC}} {
		if !vicino(rect[i].X, 16) || !vicino(rect[i].L, c.l) || c.a > 0 && !vicino(rect[i].A, c.a) || col[i] != rgb(c.colore) {
			t.Errorf("rettangolo %d: %+v %s", i, rect[i], col[i])
		}
	}
	if !vicino(rect[1].Y, rect[2].Y) || !vicino(rect[1].A, rect[2].A) || rect[1].A < 8 {
		t.Errorf("riquadro e bordo: %+v %+v", rect[1], rect[2])
	}
}

// inventario: EME-15
// La riga TOTALE ha 3 mm sopra come le altre celle: .tot { padding-top: 4mm } perde contro table.det td { padding: 3mm
// 2mm }, che è più specifico (nella fixture di Chromium la linea di base di TOTALE sta 11,38 mm sotto quella della
// riga, cioè 3 mm di padding e non 4). Qui: dal filetto sotto la riga alla cima di «TOTALE» 3 mm.
func TestRicevutaEmergenzaPaddingDelTotale(t *testing.T) {
	l, _ := leggiRicevutaEmergenza(t, ricevutaFixture(false))
	rr, rect := l.Pagine[0].Righe, l.Pagine[0].Rettangoli
	tot := rr[indice(t, testi(rr), "TOTALE")]
	filetto := rect[4] // testa, riquadro, bordo, intestazioni, riga
	if d := tot.Y - pdf.Ascesa*13*mmPerPt - (filetto.Y + filetto.A); math.Abs(d-3) > 0.01 {
		t.Errorf("TOTALE %.2f mm sotto il filetto della riga, attesi 3", d)
	}
}
