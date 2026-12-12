package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/pdf/lettura"
)

// Il CSV dentro il PDF (slice 188, EME-17), come test/gestrip_standalone/pdf_attachment_test.exs dello standalone a
// go-baseline: il documento che esce comincia con il documento che è entrato, byte per byte.

const csvDiProva = "numero;anno\r\n1;2026\r\n"

// pdfClassico è PdfFixture.classic/1 dello standalone: PDF 1.4, tre oggetti, xref classica, trailer con /Info 9 0 R;
// extra va dentro il catalogo. Dà anche l'offset della xref.
func pdfClassico(extra string) ([]byte, int) {
	testa := "%PDF-1.4\n%\xC3\xA0\xC3\xA9\n"
	oggetti := []string{
		"1 0 obj\n<< /Type /Catalog /Pages 2 0 R" + extra + " >>\nendobj\n",
		"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
		"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] >>\nendobj\n",
	}
	var b bytes.Buffer
	b.WriteString(testa)
	off := make([]int, len(oggetti))
	for i, o := range oggetti {
		off[i] = b.Len()
		b.WriteString(o)
	}
	x := b.Len()
	b.WriteString("xref\n0 4\n0000000000 65535 f \n")
	for _, o := range off {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 4 /Root 1 0 R /Info 9 0 R >>\nstartxref\n%d\n%%%%EOF\n", x)
	return b.Bytes(), x
}

// pdfXrefStream è PdfFixture.xref_stream/0: la xref è uno stream.
func pdfXrefStream() []byte {
	testa := "%PDF-1.5\n"
	cat := "1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n"
	pagine := "2 0 obj\n<< /Type /Pages /Kids [] /Count 0 >>\nendobj\n"
	off := len(testa) + len(cat) + len(pagine)
	return []byte(testa + cat + pagine + "3 0 obj\n<< /Type /XRef /Size 4 /Root 1 0 R /W [1 2 1] /Length 12 >>\n" +
		"stream\n............\nendstream\nendobj\n" + "startxref\n" + strconv.Itoa(off) + "\n%%EOF\n")
}

func allega(t *testing.T, doc []byte, contenuto string) []byte {
	t.Helper()
	out, err := AllegaCSV(doc, "evento-7.csv", []byte(contenuto), "Corrispettivi emergenza CSV")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func ultimoStartxref(b []byte) int {
	mm := regexp.MustCompile(`startxref\s+(\d+)`).FindAllSubmatch(b, -1)
	n, _ := strconv.Atoi(string(mm[len(mm)-1][1]))
	return n
}

// inventario: EME-17
// L'aggiornamento incrementale sul documento dello standalone, byte per byte come PdfAttachment.embed/4: l'EmbeddedFile
// text/csv con /Length e /Params /Size, la specifica con /F, /UF, /Desc e /EF, il catalogo riscritto con l'albero dei
// nomi, una sottosezione xref per oggetto in ordine di numero, il trailer con /Size, /Root, /Info portato e /Prev.
func TestAllegaCSVComeLoStandalone(t *testing.T) {
	doc, x := pdfClassico("")
	out := allega(t, doc, csvDiProva)
	if !bytes.HasPrefix(out, doc) {
		t.Fatal("il documento non è il prefisso del pacchetto")
	}
	base := len(doc)
	stream := "4 0 obj\n<< /Type /EmbeddedFile /Subtype /text#2Fcsv /Length 21 /Params << /Size 21 >> >>\nstream\n" + csvDiProva +
		"\nendstream\nendobj\n"
	spec := "5 0 obj\n<< /Type /Filespec /F (evento-7.csv) /UF (evento-7.csv) /Desc (Corrispettivi emergenza CSV) /EF << /F 4 0 R >> >>\nendobj\n"
	cat := "1 0 obj\n<< /Type /Catalog /Pages 2 0 R /Names << /EmbeddedFiles << /Names [(evento-7.csv) 5 0 R] >> >> >>\nendobj\n"
	corpo := stream + spec + cat
	voluto := corpo + fmt.Sprintf("xref\n1 1\n%010d 00000 n \n4 1\n%010d 00000 n \n5 1\n%010d 00000 n \n", base+len(stream)+len(spec), base, base+len(stream)) +
		fmt.Sprintf("trailer\n<< /Size 6 /Root 1 0 R /Info 9 0 R /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", x, base+len(corpo))
	if got := string(out[base:]); got != voluto {
		t.Errorf("aggiornamento\n%q\nvoluto\n%q", got, voluto)
	}
}

// inventario: EME-17
// I dati una volta sola, byte per byte, anche se dentro c'è «endstream»: /Length è l'unica cosa che dice dove finiscono.
func TestAllegaCSVDatiUnaVolta(t *testing.T) {
	doc, _ := pdfClassico("")
	contenuto := "numero;descrizione\r\n1;fine\nendstream\n\r\n"
	out := allega(t, doc, contenuto)
	if n := strings.Count(string(out), contenuto); n != 1 {
		t.Errorf("i dati compaiono %d volte", n)
	}
	if !bytes.Contains(out, []byte("/Length "+strconv.Itoa(len(contenuto)))) {
		t.Error("/Length sbagliato")
	}
	aa, err := lettura.Allegati(out)
	if err != nil || len(aa) != 1 || string(aa[0].Dati) != contenuto {
		t.Fatalf("allegati riletti: %+v, %v", aa, err)
	}
}

// inventario: EME-17
// Gli offset della xref nuova cadono sugli oggetti scritti, la xref nuova è dove dice startxref e il documento di prima
// si ritrova intero (lettura.Precedente).
func TestAllegaCSVOffsetEPrecedente(t *testing.T) {
	doc, _ := pdfClassico("")
	out := allega(t, doc, csvDiProva)
	x := ultimoStartxref(out)
	if x <= len(doc) || !bytes.HasPrefix(out[x:], []byte("xref")) {
		t.Fatalf("startxref %d", x)
	}
	righe := strings.Split(strings.TrimSpace(string(out[x+len("xref\n"):bytes.Index(out[x:], []byte("trailer"))+x])), "\n")
	if len(righe) != 6 {
		t.Fatalf("xref nuova: %q", righe)
	}
	for i := 0; i < len(righe); i += 2 {
		n := strings.Fields(righe[i])[0]
		o, _ := strconv.Atoi(strings.Fields(righe[i+1])[0])
		if !bytes.HasPrefix(out[o:], []byte(n+" 0 obj")) {
			t.Errorf("l'offset dell'oggetto %s non cade sull'oggetto", n)
		}
	}
	p, err := lettura.Precedente(out)
	if err != nil || !bytes.Equal(p, doc) {
		t.Errorf("precedente: %v", err)
	}
}

// inventario: EME-17
// Il caso vero: il riepilogo del motore (gopdf, /Info scritto dentro il trailer) e quello di Chromium (la fixture della
// 187, /Info come oggetto) diventano pacchetti che si rileggono: stesse pagine e stesso testo, il titolo ancora
// nell'ultimo trailer, un allegato solo con nome, descrizione, tipo, grandezza e byte giusti.
func TestAllegaCSVSulRiepilogo(t *testing.T) {
	d, err := Nuovo(210, 297)
	if err != nil {
		t.Fatal(err)
	}
	d.Titolo("Riepilogo evento emergenza #5")
	if _, _, err := d.Testo(Casella{X: 14, Y: 14, Larghezza: 180, Corpo: 10, Testo: "Bottega — Riepilogo evento emergenza"}); err != nil {
		t.Fatal(err)
	}
	motore, err := d.Byte()
	if err != nil {
		t.Fatal(err)
	}
	chromium, err := os.ReadFile("lettura/testdata/chromium-riepilogo-emergenza-aperto.pdf")
	if err != nil {
		t.Fatal(err)
	}
	for nome, c := range map[string]struct {
		doc          []byte
		titolo, info string
	}{
		"motore":   {motore, "Riepilogo evento emergenza #5", "/Info <<\n/Title <FEFF"},
		"chromium": {chromium, "Riepilogo evento emergenza #6", "/Info 1 0 R"},
	} {
		out, err := AllegaCSV(c.doc, "evento-5.csv", []byte(csvDiProva), "Corrispettivi emergenza CSV (trasmissione AdE)")
		if err != nil {
			t.Fatalf("%s: %v", nome, err)
		}
		if !bytes.HasPrefix(out, c.doc) {
			t.Fatalf("%s: il riepilogo non è il prefisso", nome)
		}
		if !bytes.Contains(out[len(c.doc):], []byte(c.info)) {
			t.Errorf("%s: /Info non portato nel trailer nuovo", nome)
		}
		if tt, err := lettura.Titolo(out); err != nil || tt != c.titolo {
			t.Errorf("%s: titolo %q, %v", nome, tt, err)
		}
		prima, err := lettura.Leggi(c.doc)
		if err != nil {
			t.Fatal(err)
		}
		dopo, err := lettura.Leggi(out)
		if err != nil {
			t.Fatalf("%s: il pacchetto non si rilegge: %v", nome, err)
		}
		if lettura.Formato(dopo) != lettura.Formato(prima) || lettura.TestoNormalizzato(dopo) != lettura.TestoNormalizzato(prima) {
			t.Errorf("%s: pagine cambiate", nome)
		}
		aa, err := lettura.Allegati(out)
		voluto := lettura.Allegato{Nome: "evento-5.csv", NomeUnicode: "evento-5.csv", Descrizione: "Corrispettivi emergenza CSV (trasmissione AdE)",
			Tipo: "text/csv", Dimensione: int64(len(csvDiProva)), Dati: []byte(csvDiProva)}
		if err != nil || len(aa) != 1 || aa[0].Nome != voluto.Nome || aa[0].NomeUnicode != voluto.NomeUnicode ||
			aa[0].Descrizione != voluto.Descrizione || aa[0].Tipo != voluto.Tipo || aa[0].Dimensione != voluto.Dimensione ||
			!bytes.Equal(aa[0].Dati, voluto.Dati) {
			t.Errorf("%s: allegati %+v, %v", nome, aa, err)
		}
	}
}

// inventario: EME-17
// /ID del trailer si porta nel trailer nuovo, come /Info.
func TestAllegaCSVPortaID(t *testing.T) {
	doc, _ := pdfClassico("")
	doc = bytes.Replace(doc, []byte("/Info 9 0 R >>"), []byte("/Info 9 0 R /ID [<0A1B> <0A1B>] >>"), 1)
	out := allega(t, doc, csvDiProva)
	if !bytes.Contains(out[len(doc):], []byte(" /Info 9 0 R /ID [<0A1B> <0A1B>] /Prev ")) {
		t.Errorf("trailer nuovo: %q", out[ultimoStartxref(out)-200:])
	}
}

// inventario: EME-17
// Rifiuto chiuso, come lo standalone: xref a flusso, nessuna xref, startxref che non porta a «xref», documento cifrato,
// catalogo con /Names già presente; in più del Go (B1, slice 189) una xref con numeri di oggetto >= /Size, che gli
// oggetti nuovi (da /Size in su) sovrascriverebbero. Mai un pacchetto senza i dati.
func TestAllegaCSVRifiuti(t *testing.T) {
	doc, x := pdfClassico("")
	conNames, _ := pdfClassico(" /Names << /Dests 4 0 R >>")
	// L'offset dell'oggetto 1 (il catalogo) nella xref sostituito da quello dell'oggetto 2.
	off1 := bytes.Index(doc, []byte("1 0 obj"))
	off2 := bytes.Index(doc, []byte("2 0 obj"))
	altroOggetto := bytes.Replace(doc, []byte(fmt.Sprintf("%010d 00000 n", off1)), []byte(fmt.Sprintf("%010d 00000 n", off2)), 1)
	nonDizionario := bytes.Replace(doc, []byte("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>"), []byte("1 0 obj\n[  /Type /Catalog /Pages 2 0 R  ]"), 1)
	casi := map[string][]byte{
		"trailer senza /Size":        bytes.Replace(doc, []byte("/Size 4"), []byte("/Xize 4"), 1),
		"trailer senza /Root":        bytes.Replace(doc, []byte("/Root 1 0 R"), []byte("/Raat 1 0 R"), 1),
		"/Size oltre 1<<31":          bytes.Replace(doc, []byte("/Size 4"), []byte("/Size 2147483649"), 1),
		"/Size oltre int64":          bytes.Replace(doc, []byte("/Size 4"), []byte("/Size 99999999999999999999"), 1),
		"sottosezione illeggibile":   bytes.Replace(doc, []byte("xref\n0 4\n"), []byte("xref\n0 x\n"), 1),
		"riga xref in più":           bytes.Replace(doc, []byte("\ntrailer"), []byte("\nspazzatura\ntrailer"), 1),
		"catalogo su un altro":       altroOggetto,
		"catalogo senza endobj":      bytes.ReplaceAll(doc, []byte("endobj"), []byte("endobx")),
		"catalogo non un dizionario": nonDizionario,
		"xref a flusso":              pdfXrefStream(),
		"nessuna xref":               []byte("%PDF-1.4\nnot a document\n"),
		"startxref spostato":         bytes.Replace(doc, []byte("startxref\n"+strconv.Itoa(x)), []byte("startxref\n"+strconv.Itoa(x+3)), 1),
		"startxref fuori":            bytes.Replace(doc, []byte("startxref\n"+strconv.Itoa(x)), []byte("startxref\n999999"), 1),
		"startxref oltre int64":      bytes.Replace(doc, []byte("startxref\n"+strconv.Itoa(x)), []byte("startxref\n99999999999999999999"), 1),
		"cifrato":                    bytes.Replace(doc, []byte("/Root 1 0 R"), []byte("/Encrypt 8 0 R /Root 1 0 R"), 1),
		"catalogo con /Names":        conNames,
		"vuoto":                      nil,
		// B1 della revisione della 188 (slice 189): voci della xref con numeri >= /Size.
		"xref oltre /Size": bytes.Replace(doc, []byte("/Size 4"), []byte("/Size 3"), 1),
		"sottosezione oltre /Size": bytes.Replace(doc, []byte("\ntrailer"),
			[]byte(fmt.Sprintf("\n7 1\n%010d 00000 n \ntrailer", off2)), 1),
		"voce libera oltre /Size": bytes.Replace(doc, []byte("\ntrailer"), []byte("\n4 1\n0000000000 00001 f \ntrailer"), 1),
		// Una sottosezione (di voci libere, che la rilettura non rifiuta da sé) oltre /Size prima di quella buona: conta
		// la più alta, non l'ultima.
		"sottosezione oltre /Size in testa": bytes.Replace(doc, []byte("xref\n0 4\n"), []byte("xref\n7 1\n0000000000 00001 f \n0 4\n"), 1),
		// Un primo numero vicino al massimo di int64: primo+n traboccherebbe sotto zero e passerebbe il confronto.
		"sottosezione oltre int64": bytes.Replace(doc, []byte("\ntrailer"), []byte("\n9223372036854775807 1\n0000000000 00001 f \ntrailer"), 1),
	}
	for nome, b := range casi {
		if out, err := AllegaCSV(b, "a.csv", []byte("x"), "d"); err == nil || !errors.Is(err, ErrNonEstendibile) || out != nil {
			t.Errorf("%s: %v (%d byte)", nome, err, len(out))
		}
	}
	// Un /Size più grande delle voci scritte resta buono (oggetti liberi in fondo non scritti).
	if _, err := AllegaCSV(bytes.Replace(doc, []byte("/Size 4"), []byte("/Size 6"), 1), "a.csv", []byte("x"), "d"); err != nil {
		t.Errorf("/Size oltre le voci: %v", err)
	}
	// Una sottosezione vuota oltre /Size non scrive nessuna voce: niente da sovrascrivere, resta buona.
	if _, err := AllegaCSV(bytes.Replace(doc, []byte("\ntrailer"), []byte("\n9 0\ntrailer"), 1), "a.csv", []byte("x"), "d"); err != nil {
		t.Errorf("sottosezione vuota oltre /Size: %v", err)
	}
}

// inventario: EME-17
// fineDizionario trova la fine di un dizionario diretto saltando le stringhe letterali (anche con «\)», «\\» e
// parentesi annidate) e quelle esadecimali; un dizionario che non si chiude dà 0, e portato allora non porta niente (si
// perde solo il titolo, non i dati: D-187).
func TestFineDizionario(t *testing.T) {
	for b, voluto := range map[string]int{
		`<< /Title (a \) >> b) >> dopo`:  len(`<< /Title (a \) >> b) >>`),
		`<< /T (x\\) >>dopo`:             len(`<< /T (x\\) >>`),
		`<< /T (a (b) >> c) /U <0A> >>x`: len(`<< /T (a (b) >> c) /U <0A> >>`),
		`<< /T <0A>>>x`:                  len(`<< /T <0A>>>`),
		`<< /A << /B 1 >> >>`:            len(`<< /A << /B 1 >> >>`),
		`<< /A << /B 1 >>`:               0,
		`<< /T (non chiusa >>`:           0,
		`<< /T <0A`:                      0,
	} {
		if got := fineDizionario([]byte(b)); got != voluto {
			t.Errorf("fineDizionario(%q) = %d, voluto %d", b, got, voluto)
		}
	}
	if got := portato([]byte(" /Size 4 /Root 1 0 R /Info << /Title (senza fine "), "Info"); got != "" {
		t.Errorf("portato di un /Info che non si chiude: %q", got)
	}
	if got := portato([]byte(` /Info << /Title (a \) >> ) >> /Root 1 0 R`), "Info"); got != ` /Info << /Title (a \) >> ) >>` {
		t.Errorf("portato: %q", got)
	}
}

// inventario: EME-17
// Nome e descrizione sono stringhe letterali: «\», «(» e «)» si scappano, e si rileggono uguali.
func TestAllegaCSVScappaLeStringhe(t *testing.T) {
	doc, _ := pdfClassico("")
	out, err := AllegaCSV(doc, `a(b)\c.csv`, []byte(csvDiProva), "Corrispettivi (AdE) \\ prova")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`/F (a\(b\)\\c.csv)`)) {
		t.Error("nome non scappato")
	}
	aa, err := lettura.Allegati(out)
	if err != nil || len(aa) != 1 || aa[0].Nome != `a(b)\c.csv` || aa[0].Descrizione != "Corrispettivi (AdE) \\ prova" {
		t.Errorf("riletti: %+v, %v", aa, err)
	}
}

// inventario: EME-17
// Un catalogo con generazione diversa da 0 (mutazioni della 188): il catalogo riscritto, la sua voce della xref e /Root
// del trailer nuovo hanno la sua generazione.
func TestAllegaCSVGenerazioneDelCatalogo(t *testing.T) {
	doc, _ := pdfClassico("")
	o := bytes.Index(doc, []byte("1 0 obj"))
	doc = bytes.Replace(doc, []byte("1 0 obj"), []byte("1 2 obj"), 1)
	doc = bytes.Replace(doc, []byte(fmt.Sprintf("%010d 00000 n", o)), []byte(fmt.Sprintf("%010d 00002 n", o)), 1)
	doc = bytes.Replace(doc, []byte("/Root 1 0 R"), []byte("/Root 1 2 R"), 1)
	out := allega(t, doc, csvDiProva)
	nuovo := string(out[len(doc):])
	c := strings.Index(nuovo, "1 2 obj\n<< /Type /Catalog")
	if c < 0 || !strings.Contains(nuovo, fmt.Sprintf("xref\n1 1\n%010d 00002 n \n", len(doc)+c)) ||
		!strings.Contains(nuovo, "trailer\n<< /Size 6 /Root 1 2 R ") {
		t.Errorf("aggiornamento %q", nuovo)
	}
}
