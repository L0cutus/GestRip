package lettura

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// Gli allegati, il titolo e il documento prima dell'ultimo aggiornamento incrementale (slice 188, EME-17): ciò che i
// test del pacchetto e il banco leggono di un PDF con dentro il CSV.

// conAllegati è un PDF di una pagina con il catalogo che dà il nome dato all'albero /EmbeddedFiles (oggetto 4) e gli
// oggetti in più dati dopo (dal 5).
func conAllegati(albero string, altri ...string) []byte {
	oo := append([]string{
		"<< /Type /Catalog /Pages 2 0 R /Names << /EmbeddedFiles 4 0 R >> >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 100 100] >>",
		"<< /Type /Page /Parent 2 0 R >>",
		albero,
	}, altri...)
	return pdfAMano(oo...)
}

// inventario: EME-17
// Un allegato si legge dall'albero dei nomi: nome (/F e /UF), descrizione, tipo (/Subtype con «#2F» sciolto), la
// grandezza dichiarata in /Params e i byte dello stream, anche compressi; l'albero può avere dei figli (/Kids).
func TestAllegati(t *testing.T) {
	csv := "numero;anno\r\n1;2026\r\n"
	b := conAllegati("<< /Names [(evento-7.csv) 5 0 R] >>",
		"<< /Type /Filespec /F (evento-7.csv) /UF <FEFF006500760065006E0074006F002D0037002E006300730076> /Desc (Corrispettivi \\(prova\\)) /EF << /F 6 0 R >> >>",
		fmt.Sprintf("<< /Type /EmbeddedFile /Subtype /text#2Fcsv /Length %d /Params << /Size %d >> >>\nstream\n%s\nendstream", len(csv), len(csv), csv))
	aa, err := Allegati(b)
	if err != nil {
		t.Fatal(err)
	}
	voluto := Allegato{Nome: "evento-7.csv", NomeUnicode: "evento-7.csv", Descrizione: "Corrispettivi (prova)", Tipo: "text/csv", Dimensione: int64(len(csv)), Dati: []byte(csv)}
	if len(aa) != 1 || !ugualeAllegato(aa[0], voluto) {
		t.Fatalf("allegati %+v, voluto %+v", aa, voluto)
	}

	z := zlibDi(t, []byte("compresso"))
	b = conAllegati("<< /Kids [5 0 R 6 0 R] >>",
		"<< /Names [(a.txt) 7 0 R] >>",
		"<< /Kids [9 0 R] >>",
		"<< /Type /Filespec /F (a.txt) /EF << /F 8 0 R >> >>",
		fmt.Sprintf("<< /Type /EmbeddedFile /Filter /FlateDecode /Length %d >>\nstream\n%s\nendstream", len(z), z),
		"<< /Names [(b.txt) 10 0 R] >>",
		"<< /Type /Filespec /F (b.txt) /EF << /F 11 0 R >> >>",
		"<< /Length 1 >>\nstream\nB\nendstream")
	aa, err = Allegati(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(aa) != 2 || aa[0].Nome != "a.txt" || string(aa[0].Dati) != "compresso" || aa[0].Dimensione != -1 || aa[0].Tipo != "" ||
		aa[1].Nome != "b.txt" || string(aa[1].Dati) != "B" {
		t.Fatalf("allegati con i figli: %+v", aa)
	}

	// Senza /Names, o con /Names senza /EmbeddedFiles, nessun allegato e nessun errore.
	for _, b := range [][]byte{unaPagina(streamDi("")), pdfAMano("<< /Type /Catalog /Pages 2 0 R /Names << /Dests 4 0 R >> >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 100 100] >>", "<< /Type /Page /Parent 2 0 R >>", "<< >>")} {
		if aa, err := Allegati(b); err != nil || len(aa) != 0 {
			t.Errorf("senza allegati: %v, %v", aa, err)
		}
	}
}

func ugualeAllegato(a, b Allegato) bool {
	return a.Nome == b.Nome && a.NomeUnicode == b.NomeUnicode && a.Descrizione == b.Descrizione && a.Tipo == b.Tipo &&
		a.Dimensione == b.Dimensione && bytes.Equal(a.Dati, b.Dati)
}

// inventario: EME-17
// Un albero dei nomi o una specifica che non si capiscono sono un errore, mai un allegato indovinato o perso in
// silenzio; un albero che gira in tondo finisce.
func TestAllegatiRovinati(t *testing.T) {
	casi := map[string][]byte{
		"specifica senza /EF": conAllegati("<< /Names [(a.csv) 5 0 R] >>", "<< /Type /Filespec /F (a.csv) >>"),
		"/EF senza lo stream": conAllegati("<< /Names [(a.csv) 5 0 R] >>", "<< /Type /Filespec /F (a.csv) /EF << /F 6 0 R >> >>", "<< /Type /EmbeddedFile >>"),
		"nome senza valore":   conAllegati("<< /Names [(a.csv)] >>"),
		"/Names non un array": conAllegati("<< /Names (a.csv) >>"),
		"albero in tondo":     conAllegati("<< /Kids [4 0 R] >>"),
		"albero non un diz":   conAllegati("(niente)"),
		"/Params /Size testo": conAllegati("<< /Names [(a.csv) 5 0 R] >>", "<< /Type /Filespec /F (a.csv) /EF << /F 6 0 R >> >>",
			"<< /Type /EmbeddedFile /Length 1 /Params << /Size (1) >> >>\nstream\nA\nendstream"),
		"filtro sconosciuto": conAllegati("<< /Names [(a.csv) 5 0 R] >>", "<< /Type /Filespec /F (a.csv) /EF << /F 6 0 R >> >>",
			"<< /Type /EmbeddedFile /Length 1 /Filter /LZWDecode >>\nstream\nA\nendstream"),
	}
	for nome, b := range casi {
		if aa, err := Allegati(b); err == nil || !errors.Is(err, ErrNonPDF) {
			t.Errorf("%s: %v, %v", nome, aa, err)
		}
	}
	if _, err := Allegati([]byte("non un PDF")); err == nil {
		t.Error("un non PDF ha allegati")
	}
}

// aggiorna aggiunge a b un aggiornamento incrementale che riscrive l'oggetto 1 (il catalogo) con il testo dato e mette
// nel trailer il resto dato.
func aggiorna(b []byte, catalogo, trailer string) []byte {
	prima := bytes.LastIndex(b, []byte("startxref"))
	prev, _ := strconv.Atoi(strings.Fields(string(b[prima+len("startxref"):]))[0])
	var out bytes.Buffer
	out.Write(b)
	off := out.Len()
	fmt.Fprintf(&out, "1 0 obj\n%s\nendobj\n", catalogo)
	x := out.Len()
	fmt.Fprintf(&out, "xref\n1 1\n%010d 00000 n \ntrailer\n<< /Size 9 /Root 1 0 R%s /Prev %d >>\nstartxref\n%d\n%%%%EOF\n", off, trailer, prev, x)
	return out.Bytes()
}

// inventario: EME-17
// Precedente dà i byte del documento prima dell'ultimo aggiornamento incrementale, fino al suo %%EOF e al fine riga:
// il pacchetto deve cominciare con il riepilogo intero. Un documento scritto una volta sola non ha un precedente.
func TestPrecedente(t *testing.T) {
	base := unaPagina(streamDi(""))
	if p, err := Precedente(base); err != nil || p != nil {
		t.Fatalf("documento scritto una volta: %q, %v", p, err)
	}
	nuovo := aggiorna(base, "<< /Type /Catalog /Pages 2 0 R >>", "")
	p, err := Precedente(nuovo)
	if err != nil || !bytes.Equal(p, base) {
		t.Fatalf("precedente %q, %v", p, err)
	}
	// Senza il fine riga dopo %%EOF il precedente finisce lì.
	corto := bytes.TrimRight(base, "\n")
	if p, err := Precedente(aggiorna(corto, "<< /Type /Catalog /Pages 2 0 R >>", "")); err != nil || !bytes.Equal(p, corto) {
		t.Fatalf("senza fine riga: %q, %v", p, err)
	}
	// Un /Prev che non porta a una sezione chiusa da %%EOF è un errore.
	rotto := bytes.Replace(nuovo, []byte("%%EOF\n1 0 obj"), []byte("%%EOX\n1 0 obj"), 1)
	if _, err := Precedente(rotto); err == nil {
		t.Error("un precedente senza la fine del documento")
	}
}

// inventario: EME-17
// Titolo legge /Title dal dizionario /Info dell'ultimo trailer, scritto dentro il trailer (gopdf) o come oggetto
// (Chromium), in UTF-16BE con il BOM o in byte semplici; senza /Info o senza /Title è vuoto.
func TestTitolo(t *testing.T) {
	base := unaPagina(streamDi(""))
	casi := map[string]struct {
		b      []byte
		voluto string
	}{
		"nel trailer":  {aggiorna(base, "<< /Type /Catalog /Pages 2 0 R >>", " /Info <<\n/Title <FEFF0052006900650070>\n >>"), "Riep"},
		"come oggetto": {aggiorna(base, "<< /Type /Catalog /Pages 2 0 R >>", " /Info 3 0 R"), ""},
		"senza /Info":  {base, ""},
	}
	conOggetto := pdfAMano("<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 /MediaBox [0 0 100 100] >>",
		"<< /Type /Page /Parent 2 0 R >>", "<< /Title (Riepilogo evento emergenza #5) >>")
	conOggetto = bytes.Replace(conOggetto, []byte("/Root 1 0 R"), []byte("/Root 1 0 R /Info 4 0 R"), 1)
	casi["oggetto con il titolo"] = struct {
		b      []byte
		voluto string
	}{conOggetto, "Riepilogo evento emergenza #5"}
	for nome, c := range casi {
		got, err := Titolo(c.b)
		if err != nil || got != c.voluto {
			t.Errorf("%s: %q, %v (voluto %q)", nome, got, err, c.voluto)
		}
	}
}

// inventario: EME-17
// Il riepilogo di Chromium (la fixture della 187) ha il titolo nell'oggetto /Info e nessun allegato.
func TestAllegatiETitoloDiChromium(t *testing.T) {
	b, err := os.ReadFile("testdata/chromium-riepilogo-emergenza-aperto.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if aa, err := Allegati(b); err != nil || len(aa) != 0 {
		t.Errorf("allegati %v, %v", aa, err)
	}
	if got, err := Titolo(b); err != nil || got != "Riepilogo evento emergenza #6" {
		t.Errorf("titolo %q, %v", got, err)
	}
}

// inventario: EME-17
// Il tetto dell'albero dei nomi (mutazioni della 188): maxAllegati voci si leggono, una in più è un errore.
func TestAllegatiTetto(t *testing.T) {
	coppie := func(n int) string {
		return "<< /Names [" + strings.Repeat("(a.csv) 5 0 R ", n) + "] >>"
	}
	for _, n := range []int{maxAllegati, maxAllegati + 1} {
		b := conAllegati(coppie(n), "<< /Type /Filespec /F (a.csv) /EF << /F 6 0 R >> >>", streamDi("A"))
		aa, err := Allegati(b)
		if n == maxAllegati && (err != nil || len(aa) != n) {
			t.Errorf("%d voci: %d, %v", n, len(aa), err)
		}
		if n > maxAllegati && err == nil {
			t.Errorf("%d voci lette", len(aa))
		}
	}
}

// inventario: EME-17
// Precedente vuole che /Prev cada proprio su «xref» (mutazioni della 188): un /Prev sul fine riga prima, che il lettore
// della xref accetterebbe saltando gli spazi, è un errore, anche se lo startxref di quella sezione dice lo stesso.
func TestPrecedenteSuXref(t *testing.T) {
	base := unaPagina(streamDi(""))
	x := bytes.LastIndex(base, []byte("\nxref")) + 1
	if len(strconv.Itoa(x)) != len(strconv.Itoa(x-1)) {
		t.Fatal("documento di prova inatteso")
	}
	// startxref sul fine riga prima di «xref»: stessa lunghezza, gli offset restano giusti.
	base = bytes.Replace(base, []byte(fmt.Sprintf("startxref\n%d\n", x)), []byte(fmt.Sprintf("startxref\n%d\n", x-1)), 1)
	spostato := aggiorna(base, "<< /Type /Catalog /Pages 2 0 R >>", "")
	if !bytes.Contains(spostato, []byte(fmt.Sprintf("/Prev %d ", x-1))) {
		t.Fatal("documento di prova inatteso")
	}
	if _, err := Allegati(spostato); err != nil {
		t.Fatalf("il lettore non accetta il /Prev sul fine riga: %v", err)
	}
	if p, err := Precedente(spostato); err == nil {
		t.Errorf("precedente con /Prev fuori da «xref»: %d byte", len(p))
	}
}
