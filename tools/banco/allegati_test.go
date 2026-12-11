package main

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/L0cutus/gestrip/internal/pdf"
)

// «pdf:allegati» e «pdf:allegato:<nome>» (slice 188, EME-17): il pacchetto del registro di emergenza è il riepilogo con
// dentro il CSV. pdf:allegati dice se il PDF è un aggiornamento incrementale sopra un PDF valido con le stesse pagine e
// descrive ogni allegato (nome, /UF, tipo, descrizione, /Params /Size); pdf:allegato:<nome> sono i byte dell'allegato,
// da confrontare fra le due app.
func TestValoriAllegati(t *testing.T) {
	for _, c := range []string{"pdf:allegati", "pdf:allegato:evento-1.csv", "pdf:allegato:a_b.CSV"} {
		if !campoValido(c) {
			t.Errorf("%s non valido", c)
		}
	}
	for _, c := range []string{"pdf:allegato:", "pdf:allegato:../x", "pdf:allegato:a b", "pdf:allegato:-x", "pdf:allegatix"} {
		if campoValido(c) {
			t.Errorf("%s valido", c)
		}
	}
	riepilogo, err := os.ReadFile("../../internal/pdf/lettura/testdata/chromium-riepilogo-emergenza-aperto.pdf")
	if err != nil {
		t.Fatal(err)
	}
	csv := "numero;anno\r\n9;2026\r\n"
	pacchetto, err := pdf.AllegaCSV(riepilogo, "evento-6.csv", []byte(csv), "Corrispettivi emergenza CSV (trasmissione AdE)")
	if err != nil {
		t.Fatal(err)
	}
	r := risposta{Corpo: string(pacchetto)}
	if got := r.valore("pdf:allegati"); got != "aggiornamento di un PDF valido con le stesse pagine | evento-6.csv (UF evento-6.csv) text/csv «Corrispettivi emergenza CSV (trasmissione AdE)» /Size giusto" {
		t.Errorf("pdf:allegati %q", got)
	}
	if got := r.valore("pdf:allegato:evento-6.csv"); got != csv {
		t.Errorf("pdf:allegato %q", got)
	}
	if got := r.valore("pdf:allegato:evento-7.csv"); got != "(allegato assente)" {
		t.Errorf("allegato che non c'è: %q", got)
	}
	// Il riepilogo da solo: scritto una volta, nessun allegato.
	if got := (risposta{Corpo: string(riepilogo)}).valore("pdf:allegati"); got != "scritto una volta | (nessun allegato)" {
		t.Errorf("riepilogo: %q", got)
	}
	n := risposta{Corpo: "Documento non disponibile."}
	if n.valore("pdf:allegati") != nonUnPDF || n.valore("pdf:allegato:evento-6.csv") != nonUnPDF {
		t.Errorf("%q %q", n.valore("pdf:allegati"), n.valore("pdf:allegato:evento-6.csv"))
	}
	// /Size sbagliato o assente.
	sbagliato := bytes.Replace(pacchetto, []byte("/Params << /Size 21 >>"), []byte("/Params << /Size 22 >>"), 1)
	if got := (risposta{Corpo: string(sbagliato)}).valore("pdf:allegati"); got != "aggiornamento di un PDF valido con le stesse pagine | evento-6.csv (UF evento-6.csv) text/csv «Corrispettivi emergenza CSV (trasmissione AdE)» /Size sbagliato" {
		t.Errorf("/Size sbagliato: %q", got)
	}
}

// «pdf:allegati» e «pdf:allegato:<nome>» ai bordi (mutazioni della 188): /Size 0 di un allegato vuoto è giusto e non
// assente, /Params senza /Size è assente; l'allegato si cerca per /F anche se /UF dice altro; un aggiornamento che cambia
// il testo delle pagine (stesso formato) è «con pagine diverse».
func TestValoriAllegatiAiBordi(t *testing.T) {
	riepilogo, err := os.ReadFile("../../internal/pdf/lettura/testdata/chromium-riepilogo-emergenza-aperto.pdf")
	if err != nil {
		t.Fatal(err)
	}
	const desc = "Corrispettivi emergenza CSV (trasmissione AdE)"
	const stesse = "aggiornamento di un PDF valido con le stesse pagine | "
	vuoto, err := pdf.AllegaCSV(riepilogo, "vuoto.csv", []byte{}, desc)
	if err != nil {
		t.Fatal(err)
	}
	if got := (risposta{Corpo: string(vuoto)}).valore("pdf:allegati"); got != stesse+"vuoto.csv (UF vuoto.csv) text/csv «"+desc+"» /Size giusto" {
		t.Errorf("allegato vuoto: %q", got)
	}
	csv := "numero;anno\r\n9;2026\r\n"
	pacchetto, err := pdf.AllegaCSV(riepilogo, "evento-6.csv", []byte(csv), desc)
	if err != nil {
		t.Fatal(err)
	}
	// Stessa lunghezza, così gli offset della xref restano giusti.
	senzaSize := bytes.Replace(pacchetto, []byte("/Params << /Size 21 >>"), []byte("/Params <<          >>"), 1)
	if got := (risposta{Corpo: string(senzaSize)}).valore("pdf:allegati"); got != stesse+"evento-6.csv (UF evento-6.csv) text/csv «"+desc+"» /Size assente" {
		t.Errorf("/Size assente: %q", got)
	}
	altroUF := bytes.Replace(pacchetto, []byte("/UF (evento-6.csv)"), []byte("/UF (evento-X.csv)"), 1)
	if got := (risposta{Corpo: string(altroUF)}).valore("pdf:allegato:evento-6.csv"); got != csv {
		t.Errorf("allegato per /F: %q", got)
	}
	// Un aggiornamento che mette al posto della pagina una pagina vuota dello stesso formato.
	size, _ := strconv.Atoi(string(regexp.MustCompile(`/Size (\d+)`).FindSubmatch(riepilogo)[1]))
	root := string(regexp.MustCompile(`/Root (\d+) 0 R`).FindSubmatch(riepilogo)[1])
	mm := regexp.MustCompile(`startxref\s+(\d+)`).FindAllSubmatch(riepilogo, -1)
	prev := string(mm[len(mm)-1][1])
	var b bytes.Buffer
	b.Write(riepilogo)
	oggetti := []string{
		fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", size),
		fmt.Sprintf("<< /Type /Pages /Kids [%d 0 R] /Count 1 >>", size+1),
		fmt.Sprintf("<< /Type /Page /Parent %d 0 R /MediaBox [0 0 594.95996 841.91998] /Contents %d 0 R /Resources << >> >>", size, size+2),
		"<< /Length 0 >>\nstream\n\nendstream",
	}
	numeri := []string{root, strconv.Itoa(size), strconv.Itoa(size + 1), strconv.Itoa(size + 2)}
	off := make([]int, len(oggetti))
	for i, o := range oggetti {
		off[i] = b.Len()
		fmt.Fprintf(&b, "%s 0 obj\n%s\nendobj\n", numeri[i], o)
	}
	x := b.Len()
	fmt.Fprintf(&b, "xref\n%s 1\n%010d 00000 n \n%d 3\n", root, off[0], size)
	for _, o := range off[1:] {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root %s 0 R /Prev %s >>\nstartxref\n%d\n%%%%EOF\n", size+3, root, prev, x)
	if got := (risposta{Corpo: b.String()}).valore("pdf:allegati"); got != "aggiornamento di un PDF con pagine diverse | (nessun allegato)" {
		t.Errorf("pagine diverse: %q", got)
	}
}
