package stampe

import (
	"strconv"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf"
)

// Il riepilogo (cumulativo) dell'evento del registro di emergenza (slice 187, EME-16), da
// EmergencyDocuments.summary_html/3 e render_pdf/1 dello standalone a go-baseline (templates/emergenza/cumulativo_pdf.html
// della sorgente). A4 con @page { margin: 14mm }: il corpo largo 182 mm, da 14 a 283 mm. Le misure del CSS:
//   - body 10 pt, #111;
//   - .hdr: il titolo «<negozio> — Riepilogo evento emergenza» (h1 14 pt grassetto, 2 mm sotto), poi solo «P.IVA …»
//     (p.hdr-sub senza stile: i margini del p, 1 em sopra e sotto, quello sopra fuso con i 2 mm dell'h1), 4 mm di
//     padding, il filetto di 2 px nero e 6 mm sotto;
//   - table.meta: larghezza automatica, border-spacing di 2 px, celle con 1 mm sopra e sotto, l'etichetta #555 larga
//     32 mm: Evento «#id — motivo», Inizio, Fine (o «(aperto)»), «Matricola RT» solo se c'è, Righe registrate;
//   - table.det: 4 mm sopra, larga quanto il corpo, border-collapse, 9 pt, celle con padding 2 × 1,5 mm e il filetto di
//     1 px #ccc in basso, in alto in verticale; le intestazioni in grassetto su #f4f4f4; gli importi a destra; gli
//     storni in #b91c1c con «↶» dopo il numero;
//   - tfoot: «TOTALI» (colspan 6, a destra), il totale dell'IVA e del lordo, in grassetto; il padding-top: 4mm e il
//     border-bottom: none di .tot td perdono contro table.det td, più specifico (come il TOTALE della ricevuta, 186):
//     restano i 2 mm e il filetto;
//   - .foot: 10 mm sopra, 8 pt #555.
// Le colonne: ognuna larga quanto il suo testo più largo più il padding, lo spazio in più diviso in proporzione (il
// layout automatico delle tabelle); se il testo non ci sta, Descrizione e Cliente si dividono quello che resta e vanno
// a capo. Su più pagine, come Chromium (misurato sulla fixture): l'intestazione (thead) in cima a ogni pagina e i TOTALI
// (tfoot, quelli di tutto l'evento) in fondo alle righe di ogni pagina.
// Il testo si disegna nell'ordine del DOM, come Chromium (il testo estratto è quello del confronto, D-24).

const (
	cimaRiepilogo   = 14.0
	fondoRiepilogo  = altezzaA4Emergenza - 14
	xRiepilogo      = 14.0
	corpoRiepilogo  = larghezzaA4Emergenza - 2*14
	padVRiepilogo   = 2.0
	padORiepilogo   = 1.5
	corpoTabellaRie = 9.0
	// altoRigaRiepilogo e altoMetaRiepilogo sono misurati sulla fixture di Chromium (chromium-riepilogo-emergenza-120.pdf).
	altoRigaRiepilogo = 30 * px
	altoMetaRiepilogo = 24.5*px - 2*px
)

var (
	rossoStorno     = pdf.Colore{R: 0xb9, G: 0x1c, B: 0x1c}
	sfondoTestataRe = pdf.Colore{R: 0xf4, G: 0xf4, B: 0xf4}
)

// RiepilogoEmergenza è il PDF del riepilogo dell'evento, già passato da pdf.Controlla.
func RiepilogoEmergenza(r emergenza.RiepilogoLetto) ([]byte, error) {
	d, err := pdf.Nuovo(larghezzaA4Emergenza, altezzaA4Emergenza)
	if err != nil {
		return nil, err
	}
	// Il <title> di summary_html/3, che Chromium copia nei metadati.
	d.Titolo("Riepilogo evento emergenza #" + strconv.FormatInt(r.Evento.ID, 10))
	f := &flussoScheda{d: d, y: cimaRiepilogo, cima: cimaRiepilogo, fondo: fondoRiepilogo}
	for _, passo := range []func(*flussoScheda, emergenza.RiepilogoLetto) error{
		testaRiepilogo, datiRiepilogo, tabellaRiepilogo, piedeRiepilogo,
	} {
		if err := passo(f, r); err != nil {
			return nil, err
		}
	}
	if err := f.fine(); err != nil {
		return nil, err
	}
	return d.Byte()
}

// testaRiepilogo è .hdr: il titolo, la P.IVA se c'è, il filetto.
func testaRiepilogo(f *flussoScheda, r emergenza.RiepilogoLetto) error {
	titolo := pdf.Casella{X: xRiepilogo, Larghezza: corpoRiepilogo, Testo: emergenza.TitoloRiepilogo(r.Negozio), Corpo: 14,
		Grassetto: true, Colore: nero111, SpezzaParole: true}
	if err := f.testo(titolo); err != nil {
		return err
	}
	const em = 10 * 25.4 / 72 // il margine del p: 1 em a 10 pt
	if piva := emergenza.RigaPartitaIVARiepilogo(r.Negozio); piva != "" {
		f.spazio(max(2, em))
		if err := f.testo(pdf.Casella{X: xRiepilogo, Larghezza: corpoRiepilogo, Testo: piva, Corpo: 10, Colore: nero111,
			SpezzaParole: true}); err != nil {
			return err
		}
		f.spazio(em)
	} else {
		f.spazio(2)
	}
	f.spazio(4)
	f.metti(2 * px)
	f.pieno(xRiepilogo, f.y, corpoRiepilogo, 2*px, pdf.Nero)
	f.y += 2 * px
	f.spazio(6)
	return nil
}

// datiRiepilogo è table.meta: le righe etichetta / valore.
func datiRiepilogo(f *flussoScheda, r emergenza.RiepilogoLetto) error {
	const corpo, spazio, etichetta = 10.0, 2 * px, 32.0
	e := r.Evento
	righe := [][2]string{
		{"Evento", "#" + strconv.FormatInt(e.ID, 10) + " — " + e.Motivo},
		{"Inizio", emergenza.Timbro(e.Inizio)},
		{"Fine", emergenza.FineRiepilogo(e)},
	}
	if e.Matricola != nil {
		righe = append(righe, [2]string{"Matricola RT", *e.Matricola})
	}
	righe = append(righe, [2]string{"Righe registrate", strconv.Itoa(len(r.Righe))})
	xv := xRiepilogo + 2*spazio + etichetta
	lv := corpoRiepilogo - 3*spazio - etichetta
	f.spazio(spazio)
	for _, riga := range righe {
		lbl := pdf.Casella{X: xRiepilogo + spazio, Larghezza: etichetta, Testo: riga[0], Corpo: corpo, Colore: grigio555}
		val := pdf.Casella{X: xv, Larghezza: lv, Testo: riga[1], Corpo: corpo, Colore: nero111, SpezzaParole: true}
		rl, _, err := f.d.Righe(lbl)
		if err != nil {
			return err
		}
		rv, _, err := f.d.Righe(val)
		if err != nil {
			return err
		}
		h := pdf.AltezzaRiga(val)
		// Misurato sulla fixture di Chromium: una riga di table.meta col suo border-spacing occupa 24,5 px in media (24 e
		// 25 alternati), meno di padding + interlinea di DejaVu: la riga in più dopo la prima conta l'interlinea del Go.
		alto := altoMetaRiepilogo + float64(max(len(rl), len(rv))-1)*h
		f.metti(alto)
		top := f.y + 1
		for _, c := range []cellaEmergenza{{lbl, rl}, {val, rv}} {
			for i, testo := range c.righe {
				c, testo, y := c.c, testo, top+float64(i)*h
				f.disegna(1, func() error { return f.d.Riga(c, testo, y) })
			}
		}
		f.y += alto
		f.spazio(spazio)
	}
	return nil
}

// cellaRiepilogo è il testo di una cella di table.det con il suo stile.
type cellaRiepilogo struct {
	testo     string
	grassetto bool
	destra    bool
	colonne   int // colspan; 0 vale 1
}

// tabellaRiepilogo è table.det: thead (ripetuto in cima a ogni pagina), una riga per riga, tfoot con i TOTALI.
func tabellaRiepilogo(f *flussoScheda, r emergenza.RiepilogoLetto) error {
	testata := []cellaRiepilogo{{"#", true, false, 0}, {"Data/Ora", true, false, 0}, {"Descrizione", true, false, 0},
		{"Cliente", true, false, 0}, {"Imp.", true, true, 0}, {"IVA%", true, true, 0}, {"IVA", true, true, 0},
		{"Lordo", true, true, 0}, {"Pag.", true, false, 0}}
	var corpo [][]cellaRiepilogo
	var iva, lordi []int64
	for _, x := range r.Righe {
		numero := strconv.FormatInt(x.Numero, 10)
		if x.StornoDi != nil {
			numero += " ↶"
		}
		cliente := "—"
		if x.Cliente != nil {
			cliente = *x.Cliente
		}
		corpo = append(corpo, []cellaRiepilogo{{numero, false, false, 0}, {emergenza.Timbro(x.Il), false, false, 0},
			{x.Descrizione, false, false, 0}, {cliente, false, false, 0}, {emergenza.Importo(x.Imponibile), false, true, 0},
			{strconv.Itoa(x.Aliquota), false, true, 0}, {emergenza.Importo(x.IVA), false, true, 0},
			{emergenza.Importo(x.Lordo), false, true, 0}, {x.Pagamento, false, false, 0}})
		iva, lordi = append(iva, x.IVA), append(lordi, x.Lordo)
	}
	piede := []cellaRiepilogo{{"TOTALI", true, true, 6}, {emergenza.TotaleImporto(iva) + " €", true, true, 0},
		{emergenza.TotaleImporto(lordi) + " €", true, true, 0}, {"", true, false, 0}}

	xs, ls, err := colonneRiepilogo(f.d, testata, corpo, piede)
	if err != nil {
		return err
	}
	riga := func(celle []cellaRiepilogo, colore pdf.Colore, sfondo *pdf.Colore) (float64, func(y float64), error) {
		type disegno struct {
			c     pdf.Casella
			righe []string
		}
		var dd []disegno
		contenuto := 0.0
		col := 0
		for _, c := range celle {
			n := max(c.colonne, 1)
			x, l := xs[col], xs[col+n-1]+ls[col+n-1]-xs[col]
			col += n
			if c.testo == "" {
				continue
			}
			allinea := pdf.Sinistra
			if c.destra {
				allinea = pdf.Destra
			}
			cc := pdf.Casella{X: x + padORiepilogo, Larghezza: l - 2*padORiepilogo, Testo: c.testo, Corpo: corpoTabellaRie,
				Grassetto: c.grassetto, Colore: colore, Allinea: allinea, SpezzaParole: true}
			rr, _, err := f.d.Righe(cc)
			if err != nil {
				return 0, nil, err
			}
			dd = append(dd, disegno{cc, rr})
			contenuto = max(contenuto, float64(len(rr))*pdf.AltezzaRiga(cc))
		}
		// Misurato sulla fixture di Chromium: una riga di table.det su una riga di testo è alta 30 px (padding, riga e
		// filetto); ogni riga di testo in più conta l'interlinea del Go.
		alto := altoRigaRiepilogo + contenuto - pdf.AltezzaRiga(pdf.Casella{Corpo: corpoTabellaRie})
		return alto, func(y float64) {
			if sfondo != nil {
				f.pieno(xRiepilogo, y, corpoRiepilogo, alto, *sfondo)
			}
			for _, d := range dd {
				h := pdf.AltezzaRiga(d.c)
				for i, testo := range d.righe {
					c, testo, yy := d.c, testo, y+padVRiepilogo+float64(i)*h
					f.disegna(1, func() error { return f.d.Riga(c, testo, yy) })
				}
			}
			f.pieno(xRiepilogo, y+alto-px, corpoRiepilogo, px, grigioCCC)
		}, nil
	}
	sfondo := sfondoTestataRe
	altoTestata, disegnaTestata, err := riga(testata, nero111, &sfondo)
	if err != nil {
		return err
	}
	type pronta struct {
		alto float64
		fai  func(float64)
	}
	var righe []pronta
	for i, celle := range corpo {
		colore := nero111
		if r.Righe[i].StornoDi != nil {
			colore = rossoStorno
		}
		alto, fai, err := riga(celle, colore, nil)
		if err != nil {
			return err
		}
		righe = append(righe, pronta{alto, fai})
	}
	altoPiede, disegnaPiede, err := riga(piede, nero111, nil)
	if err != nil {
		return err
	}
	f.spazio(4)
	// Misurato sulla fixture di Chromium (120 righe, 5 pagine): su ogni pagina thead in cima e tfoot (i TOTALI di tutto
	// l'evento) subito dopo l'ultima riga della pagina; una riga va alla pagina dopo se con i TOTALI non ci sta. La
	// testata non resta da sola in fondo alla pagina.
	primo := altoPiede
	if len(righe) > 0 {
		primo += righe[0].alto
	}
	f.metti(altoTestata + primo)
	disegnaTestata(f.y)
	f.y += altoTestata
	for _, x := range righe {
		if f.y+x.alto+altoPiede > f.fondo+1e-9 {
			disegnaPiede(f.y)
			f.salta()
			disegnaTestata(f.y)
			f.y += altoTestata
		}
		x.fai(f.y)
		f.y += x.alto
	}
	disegnaPiede(f.y)
	f.y += altoPiede
	return nil
}

// colonneRiepilogo dà l'inizio e la larghezza (padding compreso) delle nove colonne di table.det: ognuna larga quanto il
// suo testo più largo; lo spazio in più va diviso in proporzione; se non c'è, Descrizione e Cliente si dividono il resto
// in proporzione al loro testo (almeno 15 mm l'una) e vanno a capo.
func colonneRiepilogo(d *pdf.Documento, testata []cellaRiepilogo, corpo [][]cellaRiepilogo, piede []cellaRiepilogo) ([]float64, []float64, error) {
	const n = 9
	ls := make([]float64, n)
	misura := func(celle []cellaRiepilogo) error {
		col := 0
		for _, c := range celle {
			k := max(c.colonne, 1)
			if k == 1 && c.testo != "" {
				w, err := d.LarghezzaCasella(pdf.Casella{Testo: c.testo, Corpo: corpoTabellaRie, Grassetto: c.grassetto})
				if err != nil {
					return err
				}
				ls[col] = max(ls[col], w+2*padORiepilogo)
			}
			col += k
		}
		return nil
	}
	for _, celle := range append(append([][]cellaRiepilogo{testata}, corpo...), piede) {
		if err := misura(celle); err != nil {
			return nil, nil, err
		}
	}
	somma := 0.0
	for _, l := range ls {
		somma += l
	}
	if extra := corpoRiepilogo - somma; extra >= 0 {
		for i := range ls {
			ls[i] += extra * ls[i] / somma
		}
	} else {
		resto := corpoRiepilogo - (somma - ls[2] - ls[3])
		desc, cli := ls[2], ls[3]
		ls[2] = max(15, resto*desc/(desc+cli))
		ls[3] = max(15, resto-ls[2])
	}
	xs := make([]float64, n)
	x := xRiepilogo
	for i, l := range ls {
		xs[i] = x
		x += l
	}
	return xs, ls, nil
}

// piedeRiepilogo è .foot: 10 mm sotto la tabella, 8 pt #555.
func piedeRiepilogo(f *flussoScheda, _ emergenza.RiepilogoLetto) error {
	f.spazio(10)
	return f.testo(pdf.Casella{X: xRiepilogo, Larghezza: corpoRiepilogo, Testo: emergenza.PiedeRiepilogo, Corpo: 8, Colore: grigio555})
}
