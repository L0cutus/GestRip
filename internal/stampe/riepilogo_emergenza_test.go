package stampe

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf"
	"github.com/L0cutus/gestrip/internal/pdf/lettura"
)

// Il riepilogo (cumulativo) dell'evento del registro di emergenza (slice 187, EME-16), come
// EmergencyDocuments.summary_html/3 e render_pdf/1 dello standalone a go-baseline. Tutti i dati sono inventati.

// rigaRiepilogoFixture è la riga i (1..n) dei dati delle fixture: lo stesso calcolo di gen.exs (sezione della 187 di
// docs/SVILUPPO.md): ogni decima riga è lo storno della riga prima.
func rigaRiepilogoFixture(i int) emergenza.RigaSalvata {
	il := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC).Add(time.Duration(i*7) * time.Minute)
	if i%10 == 0 {
		p := rigaRiepilogoFixture(i - 1)
		di := p.ID
		p.ID, p.Numero, p.Il, p.StornoDi = int64(100+i), int64(i), il, &di
		p.Descrizione = "STORNO " + strconv.Itoa(i-1)
		p.Imponibile, p.IVA, p.Lordo = -p.Imponibile, -p.IVA, -p.Lordo
		return p
	}
	lordo := int64(100 + i*13)
	aliquota := []int{22, 10, 4, 5}[i%4]
	iva := lordo * int64(aliquota) / int64(100+aliquota)
	x := emergenza.RigaSalvata{ID: int64(100 + i), Numero: int64(i), Anno: 2026, Il: il, Descrizione: "Rip. " + strconv.Itoa(i),
		Imponibile: lordo - iva, IVA: iva, Lordo: lordo, Aliquota: aliquota,
		Pagamento: []string{"contanti", "pos", "bonifico", "non_riscosso"}[i%4]}
	if i == 1 {
		x.Descrizione = "Rip. & <1>"
	}
	if i%3 != 0 {
		x.Cliente = testo("Cl. " + strconv.Itoa(i))
	}
	return x
}

// riepilogoFixture sono i dati con cui il motore dello standalone ha fatto chromium-riepilogo-emergenza-120.pdf
// (evento chiuso con la matricola, 120 righe, profilo con P.IVA e C.F.) e -aperto.pdf (evento aperto senza matricola né
// profilo, la riga 9 e il suo storno).
func riepilogoFixture(aperto bool) emergenza.RiepilogoLetto {
	if aperto {
		return emergenza.RiepilogoLetto{Evento: emergenza.EventoSalvato{ID: 6, Inizio: time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC),
			Motivo: "Guasto sintetico"}, Righe: []emergenza.RigaSalvata{rigaRiepilogoFixture(9), rigaRiepilogoFixture(10)}}
	}
	fine := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	r := emergenza.RiepilogoLetto{Evento: emergenza.EventoSalvato{ID: 5, Inizio: time.Date(2026, 11, 20, 7, 55, 0, 0, time.UTC),
		Fine: &fine, Motivo: "Blackout sintetico & <prova>", Matricola: testo("RT-SINT-0001")},
		Negozio: &emergenza.NegozioDocumenti{Nome: "Bottega Sintetica", Indirizzo: testo("Via Inventata 1"), Citta: testo("Cittàfinta"),
			PartitaIVA: testo("00000000000"), CodiceFiscale: testo("SNTBTG00A01H501X")}}
	for i := 1; i <= 120; i++ {
		r.Righe = append(r.Righe, rigaRiepilogoFixture(i))
	}
	return r
}

func leggiRiepilogoEmergenza(t *testing.T, r emergenza.RiepilogoLetto) ([]byte, *lettura.Documento) {
	t.Helper()
	b, err := RiepilogoEmergenza(r)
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
	return b, l
}

const testataRiepilogo = "# Data/Ora Descrizione Cliente Imp. IVA% IVA Lordo Pag."

// inventario: EME-16
// D-24 senza banco: il riepilogo del Go per le 120 righe (più pagine) e per l'evento aperto ha lo stesso formato (A4,
// lo stesso numero di pagine) e lo stesso testo normalizzato dei PDF che il motore dello standalone ha fatto con gli
// stessi dati, intestazione della tabella ripetuta compresa.
func TestRiepilogoEmergenzaComeQuelloDiChromium(t *testing.T) {
	for nome, aperto := range map[string]bool{"120": false, "aperto": true} {
		b, err := os.ReadFile("../pdf/lettura/testdata/chromium-riepilogo-emergenza-" + nome + ".pdf")
		if err != nil {
			t.Fatal(err)
		}
		chromium, err := lettura.Leggi(b)
		if err != nil {
			t.Fatal(err)
		}
		_, l := leggiRiepilogoEmergenza(t, riepilogoFixture(aperto))
		if lettura.Formato(l) != lettura.Formato(chromium) {
			t.Errorf("%s: formato %q, Chromium %q", nome, lettura.Formato(l), lettura.Formato(chromium))
		}
		if got, atteso := lettura.TestoNormalizzato(l), lettura.TestoNormalizzato(chromium); got != atteso {
			t.Errorf("%s: testo:\n%q\nChromium:\n%q", nome, got, atteso)
		}
	}
}

// inventario: EME-16
// Le 120 righe su più pagine: ogni pagina A4 comincia con l'intestazione della tabella (la prima dopo testa e dati),
// ogni riga c'è una volta sola e nell'ordine del numero, nessuna riga persa fra le pagine; gli storni con «↶» dopo il
// numero (il carattere c'è in DejaVu: niente «�»); i TOTALI di tutto l'evento, IVA e Lordo con gli storni sottratti, in
// fondo alle righe di ogni pagina (tfoot, come Chromium), poi il piè.
func TestRiepilogoEmergenzaSuPiuPagine(t *testing.T) {
	r := riepilogoFixture(false)
	_, l := leggiRiepilogoEmergenza(t, r)
	if len(l.Pagine) < 3 {
		t.Fatalf("120 righe in %d pagine", len(l.Pagine))
	}
	t.Logf("120 righe in %d pagine", len(l.Pagine))
	if f := lettura.Formato(l); f != strings.TrimSuffix(strings.Repeat("210x297,", len(l.Pagine)), ",") {
		t.Errorf("formato %q", f)
	}
	tutto := lettura.TestoNormalizzato(l)
	if strings.Contains(tutto, "�") || strings.Contains(tutto, "&amp;") {
		t.Errorf("caratteri sbagliati: %q", tutto)
	}
	if n := strings.Count(tutto, testataRiepilogo); n != len(l.Pagine) {
		t.Errorf("intestazione %d volte su %d pagine", n, len(l.Pagine))
	}
	for i, p := range l.Pagine {
		var testi []string
		for _, x := range p.Righe {
			testi = append(testi, x.Testo)
		}
		pagina := lettura.Normalizza(strings.Join(testi, "\n"))
		if i == 0 {
			if !strings.HasPrefix(pagina, "Bottega Sintetica — Riepilogo evento emergenza P.IVA 00000000000 Evento #5 — "+
				"Blackout sintetico & <prova> Inizio 20/11/2026 08:55 Fine 21/11/2026 19:00 Matricola RT RT-SINT-0001 "+
				"Righe registrate 120 "+testataRiepilogo+" 1 20/11/2026 09:07 Rip. & <1> Cl. 1 ") {
				t.Errorf("prima pagina: %q", pagina[:min(len(pagina), 400)])
			}
		} else if !strings.HasPrefix(pagina, testataRiepilogo+" ") {
			t.Errorf("pagina %d senza l'intestazione in cima: %q", i+1, pagina[:min(len(pagina), 120)])
		}
	}
	if strings.Contains(tutto, "SNTBTG00A01H501X") || strings.Contains(tutto, "Via Inventata") {
		t.Errorf("il riepilogo stampa solo la P.IVA: %q", tutto[:300])
	}
	pos := 0
	for _, x := range r.Righe {
		numero := strconv.FormatInt(x.Numero, 10)
		cliente := "—"
		if x.Cliente != nil {
			cliente = *x.Cliente
		}
		if x.StornoDi != nil {
			numero += " ↶"
		}
		a := numero + " " + emergenza.Timbro(x.Il) + " " + x.Descrizione + " " + cliente + " " + emergenza.Importo(x.Imponibile) + " " +
			strconv.Itoa(x.Aliquota) + " " + emergenza.Importo(x.IVA) + " " + emergenza.Importo(x.Lordo) + " " + x.Pagamento
		if strings.Count(tutto, " "+a+" ") != 1 {
			t.Errorf("la riga %d non c'è una volta: %q", x.Numero, a)
			continue
		}
		i := strings.Index(tutto[pos:], " "+a+" ")
		if i < 0 {
			t.Errorf("riga %d fuori ordine", x.Numero)
			continue
		}
		pos += i + len(a)
	}
	if n := strings.Count(tutto, "↶"); n != 12 {
		t.Errorf("%d storni con ↶, attesi 12", n)
	}
	if !strings.HasSuffix(tutto, " TOTALI 74.50 € 838.56 € "+emergenza.PiedeRiepilogo) ||
		strings.Count(tutto, " TOTALI 74.50 € 838.56 € ") != len(l.Pagine) {
		t.Errorf("totali e piè: %q", tutto[max(0, len(tutto)-300):])
	}
}

// inventario: EME-16
// Evento aperto senza matricola né profilo: «Negozio», nessuna riga della P.IVA, «Fine (aperto)», niente «Matricola RT»,
// il cliente che manca è «—», lo storno sottratto nei totali (0.00).
func TestRiepilogoEmergenzaAperto(t *testing.T) {
	_, l := leggiRiepilogoEmergenza(t, riepilogoFixture(true))
	got := lettura.TestoNormalizzato(l)
	atteso := "Negozio — Riepilogo evento emergenza Evento #6 — Guasto sintetico Inizio 02/07/2026 00:30 Fine (aperto) " +
		"Righe registrate 2 " + testataRiepilogo + " 9 20/11/2026 10:03 Rip. 9 — 1.98 10 0.19 2.17 pos " +
		"10 ↶ 20/11/2026 10:10 STORNO 9 — -1.98 10 -0.19 -2.17 pos TOTALI 0.00 € 0.00 € " +
		emergenza.PiedeRiepilogo
	if got != atteso || len(l.Pagine) != 1 {
		t.Errorf("%d pagine, testo:\n%q\natteso:\n%q", len(l.Pagine), got, atteso)
	}
}

// inventario: EME-16
// Il titolo del PDF è quello del <title> di summary_html/3, «Riepilogo evento emergenza #<id>», che Chromium copia nei
// metadati (UTF-16BE con il BOM).
func TestRiepilogoEmergenzaTitolo(t *testing.T) {
	b, _ := leggiRiepilogoEmergenza(t, riepilogoFixture(false))
	var h strings.Builder
	for _, r := range "Riepilogo evento emergenza #5" {
		fmt.Fprintf(&h, "%04X", r)
	}
	if !bytes.Contains(b, []byte("/Title <FEFF"+h.String()+">")) {
		t.Error("manca il titolo")
	}
}

// inventario: EME-16
// Dentro i margini di 14 mm su ogni pagina, anche con descrizioni e clienti lunghi che vanno a capo (le colonne non ci
// stanno: Descrizione e Cliente si dividono il resto) e con un nome del negozio lunghissimo; nessun testo perso.
func TestRiepilogoEmergenzaDentroIMargini(t *testing.T) {
	r := riepilogoFixture(false)
	r.Negozio.Nome = strings.Repeat("Bottega lunghissima ", 12)
	for i := range r.Righe {
		if i%5 == 0 {
			r.Righe[i].Descrizione = strings.Repeat("descrizione lunga ", 6) + strconv.Itoa(i)
			r.Righe[i].Cliente = testo(strings.Repeat("ClienteSenzaSpazi", 4))
		}
	}
	_, l := leggiRiepilogoEmergenza(t, r)
	for n, p := range l.Pagine {
		for _, x := range p.Righe {
			if x.X < 14-0.01 || x.Y < 14-0.01 || x.Y > 283+0.01 {
				t.Errorf("pagina %d: %q fuori dai margini (%.2f, %.2f)", n+1, x.Testo, x.X, x.Y)
			}
		}
		for _, q := range p.Rettangoli {
			if q.X < 14-0.01 || q.X+q.L > 196+0.01 || q.Y < 14-0.01 || q.Y+q.A > 283+0.01 {
				t.Errorf("pagina %d: rettangolo fuori dai margini %+v", n+1, q)
			}
		}
	}
	tutto := strings.ReplaceAll(lettura.TestoNormalizzato(l), " ", "")
	for i, x := range r.Righe {
		if !strings.Contains(tutto, strings.ReplaceAll(x.Descrizione, " ", "")) {
			t.Errorf("riga %d: descrizione persa", i)
		}
	}
	if strings.Count(tutto, strings.ReplaceAll(testataRiepilogo, " ", "")) != len(l.Pagine) {
		t.Errorf("intestazione non ripetuta su %d pagine", len(l.Pagine))
	}
}

// inventario: EME-16
// Stili letti dal flusso grezzo sull'evento aperto (una pagina): le righe dello storno (numero con «↶» compreso) in
// #b91c1c, le altre #111; le intestazioni e i TOTALI in grassetto; c'è lo sfondo #f4f4f4 della testata (pagina per
// pagina lo conta TestRiepilogoEmergenzaRettangoliPerPagina).
func TestRiepilogoEmergenzaStili(t *testing.T) {
	r := riepilogoFixture(true)
	b, l := leggiRiepilogoEmergenza(t, r)
	rr := l.Pagine[0].Righe
	st := stiliTesto(t, b)
	if len(st) != len(rr) {
		t.Fatalf("%d blocchi, %d righe", len(st), len(rr))
	}
	rosso, nero := "0.725 0.110 0.110", "0.067 0.067 0.067"
	storno := false
	for i, x := range rr {
		switch x.Testo {
		case "10 ↶":
			storno = true
		case "TOTALI":
			storno = false
		}
		if storno && st[i].colore != rosso {
			t.Errorf("%q dello storno: %q", x.Testo, st[i].colore)
		}
		if x.Testo == "9" && st[i].colore != nero {
			t.Errorf("riga normale: %q", st[i].colore)
		}
		if (x.Testo == "Descrizione" || x.Testo == "TOTALI" || x.Testo == "0.00 €") && !st[i].grassetto {
			t.Errorf("%q non in grassetto", x.Testo)
		}
		if x.Testo == "Rip. 9" && st[i].grassetto {
			t.Errorf("%q in grassetto", x.Testo)
		}
	}
	if !strings.Contains(strings.Join(coloriRettangoli(b), "|"), "0.957 0.957 0.957") {
		t.Errorf("manca lo sfondo della testata: %v", coloriRettangoli(b))
	}
}

// inventario: EME-16
// Le 120 righe, pagina per pagina (23, 31, 31, 31 e 4 righe, come Chromium): uno sfondo #f4f4f4 della testata in cima a
// ogni pagina e un filetto #ccc per ogni riga della tabella della pagina (testata, righe, TOTALI); il filetto nero di 2 px
// della testa solo sulla prima.
func TestRiepilogoEmergenzaRettangoliPerPagina(t *testing.T) {
	b, l := leggiRiepilogoEmergenza(t, riepilogoFixture(false))
	colori := coloriRettangoli(b)
	n := 0
	for _, p := range l.Pagine {
		n += len(p.Rettangoli)
	}
	if n != len(colori) {
		t.Fatalf("%d rettangoli letti, %d colori", n, len(colori))
	}
	righe := []int{23, 31, 31, 31, 4}
	if len(l.Pagine) != len(righe) {
		t.Fatalf("%d pagine", len(l.Pagine))
	}
	const grigioF4, grigioCC, nero = "0.957 0.957 0.957", "0.800 0.800 0.800", "0.000 0.000 0.000"
	i := 0
	for k, p := range l.Pagine {
		conta := map[string]int{}
		for range p.Rettangoli {
			conta[colori[i]]++
			i++
		}
		neri := 0
		if k == 0 {
			neri = 1
		}
		if conta[grigioF4] != 1 || conta[grigioCC] != righe[k]+2 || conta[nero] != neri || len(conta) != 2+neri {
			t.Errorf("pagina %d: %v, attesi 1 sfondo, %d filetti, %d neri", k+1, conta, righe[k]+2, neri)
		}
	}
}

// inventario: EME-16
// La testata della tabella non resta mai da sola in fondo a una pagina: con un nome del negozio sempre più lungo la
// tabella comincia sempre più in basso, e su ogni pagina dopo l'intestazione viene una riga, mai i TOTALI. Almeno uno dei
// casi porta la tabella alla seconda pagina perché la testata ci starebbe ma non con la prima riga.
func TestRiepilogoEmergenzaTestataNonDaSola(t *testing.T) {
	spostate := 0
	for n := 1; n <= 45; n++ {
		r := riepilogoFixture(true)
		r.Negozio = &emergenza.NegozioDocumenti{Nome: strings.Repeat("Bottega ", n*6)}
		_, l := leggiRiepilogoEmergenza(t, r)
		for k, p := range l.Pagine {
			for j, x := range p.Righe {
				if x.Testo != "Pag." {
					continue
				}
				if j+1 >= len(p.Righe) || p.Righe[j+1].Testo == "TOTALI" {
					t.Errorf("nome lungo %d: pagina %d con la testata senza righe", n, k+1)
				}
			}
		}
		var testi []string
		for _, x := range l.Pagine[0].Righe {
			testi = append(testi, x.Testo)
		}
		if len(l.Pagine) > 1 && !strings.Contains(strings.Join(testi, " "), "Data/Ora") {
			// La testata da sola ci sarebbe stata? Allora il caso prova la regola.
			ultimo := l.Pagine[0].Righe[len(l.Pagine[0].Righe)-1]
			if ultimo.Y+altoRigaRiepilogo+5 < fondoRiepilogo {
				spostate++
			}
		}
	}
	if spostate == 0 {
		t.Error("nessun caso con la testata spostata alla pagina dopo: il test non prova niente")
	}
}

// inventario: EME-16
// D-185: con descrizione e cliente lunghi (255 caratteri, una parola senza spazi) il Go tiene la sua impaginazione: vanno
// a capo solo Descrizione e Cliente, la parola lunga si spezza, niente esce dai margini (anche a destra); ogni riga c'è
// una volta, con importi e totali giusti. Pagine, intestazioni e TOTALI ripetuti possono non essere quelli di Chromium.
func TestRiepilogoEmergenzaTestiLunghiD185(t *testing.T) {
	r := riepilogoFixture(false)
	lunga := func(seme string) string {
		s := strings.Repeat(seme+" ", 20)
		s += strings.Repeat("X", 255-len([]rune(s))-len(seme)) + seme
		return s
	}
	for _, i := range []int{0, 4, 9, 60, 119} {
		r.Righe[i].Descrizione = lunga("descr" + strconv.Itoa(i))
		r.Righe[i].Cliente = testo(lunga("cli" + strconv.Itoa(i)))
		if n := len([]rune(r.Righe[i].Descrizione)); n != 255 || len([]rune(*r.Righe[i].Cliente)) != 255 {
			t.Fatalf("lunghezze %d %d", n, len([]rune(*r.Righe[i].Cliente)))
		}
	}
	b, l := leggiRiepilogoEmergenza(t, r)
	d, err := pdf.Nuovo(210, 297)
	if err != nil {
		t.Fatal(err)
	}
	st := stiliTesto(t, b)
	var tutte []lettura.Riga
	for _, p := range l.Pagine {
		tutte = append(tutte, p.Righe...)
	}
	if len(st) != len(tutte) {
		t.Fatalf("%d blocchi, %d righe", len(st), len(tutte))
	}
	for i, x := range tutte {
		w, err := d.LarghezzaCasella(pdf.Casella{Testo: x.Testo, Corpo: x.Corpo, Grassetto: st[i].grassetto})
		if err != nil {
			t.Fatal(err)
		}
		if x.X < 14-0.01 || x.X+w > 196+0.01 || x.Y < 14-0.01 || x.Y > 283+0.01 || math.IsNaN(x.X) {
			t.Errorf("%q fuori dai margini (%.2f+%.2f, %.2f)", x.Testo, x.X, w, x.Y)
		}
	}
	for n, p := range l.Pagine {
		for _, q := range p.Rettangoli {
			if q.X < 14-0.01 || q.X+q.L > 196+0.01 || q.Y < 14-0.01 || q.Y+q.A > 283+0.01 {
				t.Errorf("pagina %d: rettangolo fuori dai margini %+v", n+1, q)
			}
		}
	}
	senza := strings.ReplaceAll(lettura.TestoNormalizzato(l), " ", "")
	for _, x := range r.Righe {
		cliente := "—"
		if x.Cliente != nil {
			cliente = *x.Cliente
		}
		numero := strconv.FormatInt(x.Numero, 10)
		if x.StornoDi != nil {
			numero += "↶"
		}
		a := strings.ReplaceAll(numero+emergenza.Timbro(x.Il)+x.Descrizione+cliente+emergenza.Importo(x.Imponibile)+
			strconv.Itoa(x.Aliquota)+emergenza.Importo(x.IVA)+emergenza.Importo(x.Lordo)+x.Pagamento, " ", "")
		if c := strings.Count(senza, a); c != 1 {
			t.Errorf("riga %d presente %d volte", x.Numero, c)
		}
	}
	if !strings.HasSuffix(senza, strings.ReplaceAll("TOTALI 74.50 € 838.56 € "+emergenza.PiedeRiepilogo, " ", "")) {
		t.Errorf("totali in fondo: %q", senza[max(0, len(senza)-200):])
	}
	if c, p := strings.Count(senza, "TOTALI74.50€838.56€"), len(l.Pagine); c != p {
		t.Errorf("TOTALI %d volte su %d pagine", c, p)
	}
}

// inventario: EME-16
// Zero righe, la matricola vuota e il profilo con il nome e la P.IVA vuoti (summary_html/3 con entries = [],
// serial_row/1 con recorder_serial: "", shop_name/1 e vat_line/1 con le stringhe vuote): «Negozio», niente riga della
// P.IVA, «Matricola RT» c'è (solo nil la toglie), «Righe registrate 0», intestazione e TOTALI a zero.
func TestRiepilogoEmergenzaSenzaRighe(t *testing.T) {
	fine := time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC)
	r := emergenza.RiepilogoLetto{Evento: emergenza.EventoSalvato{ID: 7, Inizio: time.Date(2026, 11, 20, 7, 55, 0, 0, time.UTC),
		Fine: &fine, Motivo: "Vuoto sintetico", Matricola: testo("")},
		Negozio: &emergenza.NegozioDocumenti{Nome: "", PartitaIVA: testo(""), CodiceFiscale: testo("SNTBTG00A01H501X")}}
	_, l := leggiRiepilogoEmergenza(t, r)
	atteso := "Negozio — Riepilogo evento emergenza Evento #7 — Vuoto sintetico Inizio 20/11/2026 08:55 " +
		"Fine 21/11/2026 19:00 Matricola RT Righe registrate 0 " + testataRiepilogo + " TOTALI 0.00 € 0.00 € " +
		emergenza.PiedeRiepilogo
	if got := lettura.TestoNormalizzato(l); got != atteso || len(l.Pagine) != 1 {
		t.Errorf("%d pagine, testo:\n%q\natteso:\n%q", len(l.Pagine), got, atteso)
	}
}

// inventario: EME-16
// L'altezza tarata delle righe di table.meta (altoMetaRiepilogo): l'intestazione della tabella sulla prima pagina sta
// dove la mette Chromium, entro 1 mm (le cinque righe dei dati, con la matricola, prima di lei).
func TestRiepilogoEmergenzaPosizioneDellaTabella(t *testing.T) {
	b, err := os.ReadFile("../pdf/lettura/testdata/chromium-riepilogo-emergenza-120.pdf")
	if err != nil {
		t.Fatal(err)
	}
	chromium, err := lettura.Leggi(b)
	if err != nil {
		t.Fatal(err)
	}
	_, l := leggiRiepilogoEmergenza(t, riepilogoFixture(false))
	y := func(d *lettura.Documento) float64 {
		for _, x := range d.Pagine[0].Righe {
			if x.Testo == "Data/Ora" {
				return x.Y
			}
		}
		t.Fatal("manca «Data/Ora»")
		return 0
	}
	if g, c := y(l), y(chromium); g < c-1 || g > c+1 {
		t.Errorf("intestazione a %.2f mm, Chromium a %.2f mm", g, c)
	}
}
