package stampe

import (
	"strconv"

	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/pdf"
)

// La ricevuta della riga del registro di emergenza (slice 186, EME-15), da EmergencyDocuments.receipt_html/3 e
// render_pdf/1 dello standalone a go-baseline (templates/emergenza/ricevuta_pdf.html della sorgente). A4 (paperWidth
// 8,2677", paperHeight 11,6929", preferCSSPageSize) con @page { margin: 18mm 16mm }: il corpo largo 178 mm, da 18 a
// 279 mm. Le misure del CSS:
//   - body 11 pt, #111;
//   - .hdr: il nome del negozio (h1 15 pt grassetto, 2 mm sotto), poi «via - città» e la riga fiscale (p 10 pt #444,
//     1 mm sopra e sotto, i margini fusi), 6 mm di padding, il filetto di 2 px nero e 8 mm sotto (fusi con i 5 mm del
//     riquadro);
//   - .ribbon: sfondo #fff7ed, bordo sinistro di 4 px #d97706, padding 4 × 6 mm, 10 pt, 8 mm sotto: l'intestazione in
//     grassetto (emergenza.TitoloRicevuta, senza l'emoji dello standalone: D-174) e l'avviso;
//   - table.meta: larga quanto il corpo, 10 pt, border-spacing di 2 px, celle con 1 mm sopra e sotto, l'etichetta #555
//     larga 35 mm; «N. progressivo» in grassetto, «Cliente» solo se c'è; 6 mm sotto (fusi con i 4 mm della tabella);
//   - table.det: border-collapse, celle con padding 3 × 2 mm e il filetto di 1 px #ccc in basso, le intestazioni in
//     grassetto, gli importi a destra; la descrizione al centro della riga in verticale con gli importi (vertical-align
//     middle delle celle); «TOTALE» 13 pt grassetto con 3 mm sopra (il padding-top: 4mm di .tot
//     perde contro table.det td, più specifico: misurato sulla fixture); «Pagamento» con il valore grezzo;
//   - .foot: 14 mm sopra, 9 pt #555.
// Le colonne della tabella: ognuna delle tre degli importi larga quanto il suo testo più largo, la descrizione il resto
// (Chromium distribuisce lo spazio in più fra tutte le colonne: cambia dove stanno gli importi, non il testo, D-24).
// Il testo si disegna nell'ordine del DOM, come Chromium (il testo estratto è quello del confronto).
// Un carattere che DejaVu non ha esce «�» (D-57), come negli altri documenti.

const (
	larghezzaA4Emergenza = 210.0
	altezzaA4Emergenza   = 297.0
	cimaEmergenza        = 18.0
	fondoEmergenza       = altezzaA4Emergenza - 18
	xEmergenza           = 16.0
	corpoEmergenza       = larghezzaA4Emergenza - 2*16
)

var (
	sfondoAvviso = pdf.Colore{R: 0xff, G: 0xf7, B: 0xed}
	bordoAvviso  = pdf.Colore{R: 0xd9, G: 0x77, B: 0x06}
)

// RicevutaEmergenza è il PDF della ricevuta di una riga (anche di uno storno), già passato da pdf.Controlla.
func RicevutaEmergenza(r emergenza.RicevutaLetta) ([]byte, error) {
	d, err := pdf.Nuovo(larghezzaA4Emergenza, altezzaA4Emergenza)
	if err != nil {
		return nil, err
	}
	// Il <title> di receipt_html/3, che Chromium copia nei metadati.
	d.Titolo("Ricevuta emergenza #" + strconv.FormatInt(r.Riga.Numero, 10) + "/" + strconv.Itoa(r.Riga.Anno))
	f := &flussoScheda{d: d, y: cimaEmergenza, cima: cimaEmergenza, fondo: fondoEmergenza}
	for _, passo := range []func(*flussoScheda, emergenza.RicevutaLetta) error{
		testaRicevutaEmergenza, avvisoRicevutaEmergenza, datiRicevutaEmergenza, tabellaRicevutaEmergenza, piedeRicevutaEmergenza,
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

// testaRicevutaEmergenza è .hdr: il nome, le righe facoltative, il filetto.
func testaRicevutaEmergenza(f *flussoScheda, r emergenza.RicevutaLetta) error {
	nome := pdf.Casella{X: xEmergenza, Larghezza: corpoEmergenza, Testo: emergenza.NomeNegozioDocumenti(r.Negozio), Corpo: 15,
		Grassetto: true, Colore: nero111, SpezzaParole: true}
	if err := f.testo(nome); err != nil {
		return err
	}
	f.spazio(2)
	sotto := 0
	for _, s := range []string{emergenza.RigaIndirizzoDocumenti(r.Negozio), emergenza.RigaFiscaleRicevuta(r.Negozio)} {
		if s == "" {
			continue
		}
		if sotto > 0 {
			f.spazio(1)
		}
		if err := f.testo(pdf.Casella{X: xEmergenza, Larghezza: corpoEmergenza, Testo: s, Corpo: 10, Colore: grigio444, SpezzaParole: true}); err != nil {
			return err
		}
		sotto++
	}
	if sotto > 0 {
		f.spazio(1)
	}
	f.spazio(6)
	f.metti(2 * px)
	f.pieno(xEmergenza, f.y, corpoEmergenza, 2*px, pdf.Nero)
	f.y += 2 * px
	f.spazio(8)
	return nil
}

// avvisoRicevutaEmergenza è .ribbon: l'intestazione in grassetto e l'avviso, sullo sfondo con il bordo a sinistra.
func avvisoRicevutaEmergenza(f *flussoScheda, _ emergenza.RicevutaLetta) error {
	const corpo, padV, padO = 10.0, 4.0, 6.0
	x := xEmergenza + 4*px + padO
	l := corpoEmergenza - 4*px - 2*padO
	righe, err := dividi(f.d, []pezzoDiTesto{{testo: emergenza.TitoloRicevuta, grassetto: true}, {testo: emergenza.AvvisoRicevuta}},
		x, l, corpo, nero111)
	if err != nil {
		return err
	}
	base := pdf.Casella{Corpo: corpo}
	h := pdf.AltezzaRiga(base)
	alto := 2*padV + float64(len(righe))*h
	f.metti(alto)
	top := f.y
	f.pieno(xEmergenza, top, corpoEmergenza, alto, sfondoAvviso)
	f.pieno(xEmergenza, top, 4*px, alto, bordoAvviso)
	for i, riga := range righe {
		f.tratti(base, riga, l, top+padV+float64(i)*h)
	}
	f.y = top + alto
	f.spazio(8)
	return nil
}

// datiRicevutaEmergenza è table.meta: le righe etichetta / valore.
func datiRicevutaEmergenza(f *flussoScheda, r emergenza.RicevutaLetta) error {
	const corpo, spazio, etichetta = 10.0, 2 * px, 35.0
	x := r.Riga
	righe := []struct {
		etichetta, valore string
		grassetto         bool
	}{
		{"N. progressivo", strconv.FormatInt(x.Numero, 10) + " / " + strconv.Itoa(x.Anno), true},
		{"Data / Ora", emergenza.Timbro(x.Il), false},
	}
	if x.Cliente != nil {
		righe = append(righe, struct {
			etichetta, valore string
			grassetto         bool
		}{"Cliente", *x.Cliente, false})
	}
	righe = append(righe, struct {
		etichetta, valore string
		grassetto         bool
	}{"Evento emergenza", "#" + strconv.FormatInt(r.Evento.ID, 10) + " — inizio " + emergenza.Timbro(r.Evento.Inizio), false})
	xv := xEmergenza + 2*spazio + etichetta
	lv := corpoEmergenza - 3*spazio - etichetta
	f.spazio(spazio)
	for _, riga := range righe {
		lbl := pdf.Casella{X: xEmergenza + spazio, Larghezza: etichetta, Testo: riga.etichetta, Corpo: corpo, Colore: grigio555}
		val := pdf.Casella{X: xv, Larghezza: lv, Testo: riga.valore, Corpo: corpo, Grassetto: riga.grassetto,
			Colore: nero111, SpezzaParole: true}
		rl, _, err := f.d.Righe(lbl)
		if err != nil {
			return err
		}
		rv, _, err := f.d.Righe(val)
		if err != nil {
			return err
		}
		h := pdf.AltezzaRiga(val)
		alto := 2 + float64(max(len(rl), len(rv)))*h
		f.metti(alto)
		top := f.y + 1
		for _, c := range []struct {
			c     pdf.Casella
			righe []string
		}{{lbl, rl}, {val, rv}} {
			for i, testo := range c.righe {
				c, testo, y := c.c, testo, top+float64(i)*h
				f.disegna(1, func() error { return f.d.Riga(c, testo, y) })
			}
		}
		f.y += alto
		f.spazio(spazio)
	}
	f.spazio(6)
	return nil
}

// cellaEmergenza è una cella di table.det: la casella già larga quanto la colonna, senza il padding.
type cellaEmergenza struct {
	c     pdf.Casella
	righe []string
}

// rigaTabella scrive una riga di table.det: padding sopra (alto) e 3 mm sotto, le celle al centro in verticale, poi
// il filetto di 1 px su tutta la larghezza.
func (f *flussoScheda) rigaTabella(sopra float64, celle []pdf.Casella) error {
	var cc []cellaEmergenza
	contenuto := 0.0
	for _, c := range celle {
		rr, _, err := f.d.Righe(c)
		if err != nil {
			return err
		}
		cc = append(cc, cellaEmergenza{c, rr})
		contenuto = max(contenuto, float64(len(rr))*pdf.AltezzaRiga(c))
	}
	alto := sopra + contenuto + 3 + px
	f.metti(alto)
	top := f.y + sopra
	for _, c := range cc {
		h := pdf.AltezzaRiga(c.c)
		y0 := top + (contenuto-float64(len(c.righe))*h)/2
		for i, testo := range c.righe {
			c, testo, y := c.c, testo, y0+float64(i)*h
			f.disegna(1, func() error { return f.d.Riga(c, testo, y) })
		}
	}
	f.pieno(xEmergenza, f.y+alto-px, corpoEmergenza, px, grigioCCC)
	f.y += alto
	return nil
}

// tabellaRicevutaEmergenza è table.det: intestazioni, la riga, TOTALE e Pagamento.
func tabellaRicevutaEmergenza(f *flussoScheda, r emergenza.RicevutaLetta) error {
	const corpo, totale, pad = 11.0, 13.0, 2.0
	x := r.Riga
	lordo := emergenza.Importo(x.Lordo) + " €"
	testi := [3][]struct {
		testo     string
		corpo     float64
		grassetto bool
	}{
		{{"Imponibile", corpo, true}, {emergenza.Importo(x.Imponibile) + " €", corpo, false}},
		{{"IVA " + strconv.Itoa(x.Aliquota) + "%", corpo, true}, {emergenza.Importo(x.IVA) + " €", corpo, false}},
		{{"Totale", corpo, true}, {lordo, corpo, false}, {lordo, totale, true}, {x.Pagamento, corpo, false}},
	}
	var larghe [3]float64
	for i, tt := range testi {
		for _, t := range tt {
			w, err := f.d.LarghezzaCasella(pdf.Casella{Testo: t.testo, Corpo: t.corpo, Grassetto: t.grassetto})
			if err != nil {
				return err
			}
			larghe[i] = max(larghe[i], w)
		}
	}
	// Le colonne degli importi, da destra; la descrizione prende il resto, almeno 30 mm (con importi assurdi, oltre i
	// mille miliardi, le colonne si sovrappongono invece di negare la ricevuta).
	var xs [3]float64
	destra := xEmergenza + corpoEmergenza
	for i := 2; i >= 0; i-- {
		destra -= larghe[i] + 2*pad
		xs[i] = destra + pad
	}
	ld := max(destra-xEmergenza-2*pad, 30)
	cella := func(x, l float64, testo string, corpo float64, grassetto bool, allinea pdf.Allineamento) pdf.Casella {
		return pdf.Casella{X: x, Larghezza: l, Testo: testo, Corpo: corpo, Grassetto: grassetto, Colore: nero111,
			Allinea: allinea, SpezzaParole: true}
	}
	importo := func(i int, testo string, corpo float64, grassetto bool) pdf.Casella {
		return cella(xs[i], larghe[i], testo, corpo, grassetto, pdf.Destra)
	}
	// Le colonne unite dalle prime tre (colspan="3"): «TOTALE» e «Pagamento» a destra, prima dell'ultima colonna.
	unite := xs[2] - 2*pad - xEmergenza - pad
	for _, riga := range []struct {
		sopra float64
		celle []pdf.Casella
	}{
		{3, []pdf.Casella{cella(xEmergenza+pad, ld, "Descrizione", corpo, true, pdf.Sinistra),
			importo(0, testi[0][0].testo, corpo, true), importo(1, testi[1][0].testo, corpo, true), importo(2, "Totale", corpo, true)}},
		{3, []pdf.Casella{cella(xEmergenza+pad, ld, x.Descrizione, corpo, false, pdf.Sinistra),
			importo(0, testi[0][1].testo, corpo, false), importo(1, testi[1][1].testo, corpo, false), importo(2, lordo, corpo, false)}},
		{3, []pdf.Casella{cella(xEmergenza+pad, unite, "TOTALE", totale, true, pdf.Destra), importo(2, lordo, totale, true)}},
		{3, []pdf.Casella{cella(xEmergenza+pad, unite, "Pagamento", corpo, false, pdf.Destra), importo(2, x.Pagamento, corpo, false)}},
	} {
		if err := f.rigaTabella(riga.sopra, riga.celle); err != nil {
			return err
		}
	}
	return nil
}

// piedeRicevutaEmergenza è .foot: 14 mm sotto la tabella, 9 pt #555.
func piedeRicevutaEmergenza(f *flussoScheda, _ emergenza.RicevutaLetta) error {
	f.spazio(14)
	return f.testo(pdf.Casella{X: xEmergenza, Larghezza: corpoEmergenza, Testo: emergenza.PiedeRicevuta, Corpo: 9, Colore: grigio555})
}
