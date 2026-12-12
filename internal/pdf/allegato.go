package pdf

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/pdf/lettura"
)

// Un file CSV dentro un PDF (slice 188, EME-17), come GestripStandalone.PdfAttachment.embed/4 dello standalone a
// go-baseline: il pacchetto del registro di emergenza è il riepilogo con dentro il CSV, da firmare una volta sola.
//
// I byte del documento **non si toccano**: sono i primi byte del risultato, e dopo si aggiunge un aggiornamento
// incrementale (ISO 32000-1, §7.5.6): lo stream EmbeddedFile, la sua specifica, il catalogo riscritto con l'albero dei
// nomi /EmbeddedFiles e una sezione xref nuova con /Prev verso quella di prima. Così si prova che la pagina firmata è
// quella stampata: bytes.HasPrefix(pacchetto, riepilogo).
//
// Rifiuto chiuso (ErrNonEstendibile), come lo standalone: xref a flusso (o nessuna xref dove dice startxref), documento
// cifrato, catalogo che ha già /Names (andrebbe fuso). Un pacchetto che perde i dati in silenzio è peggio di nessun
// pacchetto: il negozio lo firma e non trasmette niente.
//
// Differenze dallo standalone, entrambe dalla parte della sicurezza:
//   - /Info e /ID si portano nel trailer nuovo anche quando sono scritti dentro il trailer: gopdf scrive /Info come
//     dizionario diretto («/Info << /Title <FEFF…> >>»), che la regex dello standalone (un riferimento o un array) non
//     prenderebbe, e il titolo sparirebbe per chi legge solo l'ultimo trailer (nota della 186);
//   - prima di consegnarlo, il pacchetto si rilegge (lettura.Allegati): un solo allegato, con il nome, la descrizione,
//     il tipo e i byte dati. Se non torna è ErrNonEstendibile, cioè il 404 comune dei documenti.

// ErrNonEstendibile è il rifiuto di AllegaCSV: il documento non si può estendere in sicurezza.
var ErrNonEstendibile = errors.New("pdf: il documento non si può estendere in sicurezza")

var (
	reStartxref = regexp.MustCompile(`startxref\s+(\d+)`)
	reTrailer   = regexp.MustCompile(`(?s)trailer\s*<<(.*?)>>\s*startxref`)
	reSize      = regexp.MustCompile(`/Size\s+(\d+)`)
	reRoot      = regexp.MustCompile(`/Root\s+(\d+)\s+(\d+)\s+R`)
	reXref      = regexp.MustCompile(`(?s)\Axref\s*(.*?)\s*trailer`)
	reSotto     = regexp.MustCompile(`\A\s*(\d+)\s+(\d+)\s*\z`)
	reVoceXref  = regexp.MustCompile(`\A(\d{10})\s+(\d{5})\s+([nf])`)
	reOggetto   = regexp.MustCompile(`(?s)\A.*?endobj`)
	reCatalogo  = regexp.MustCompile(`(?s)\A\d+\s+\d+\s+obj\s*(<<.*)>>\s*endobj\z`)
	reRiferim   = regexp.MustCompile(`\A\d+\s+\d+\s+R`)
)

// pianoAllegato è ciò che serve per scrivere l'aggiornamento, letto dal documento.
type pianoAllegato struct {
	startxref, size, root, generazione int64
	trailer                            []byte // il contenuto del dizionario del trailer, senza « << » e « >> »
	catalogo                           string // il dizionario del catalogo senza il suo « >> » finale
}

// AllegaCSV dà doc con contenuto allegato come file text/csv di nome nome e descrizione descrizione, oppure
// ErrNonEstendibile.
func AllegaCSV(doc []byte, nome string, contenuto []byte, descrizione string) ([]byte, error) {
	p, err := leggiPianoAllegato(doc)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNonEstendibile, err)
	}
	out := scriviAllegato(doc, p, nome, contenuto, descrizione)
	// La rilettura (D-187) è una rete: finché scriviAllegato è giusto le sue condizioni sul nome, la descrizione, il
	// tipo, /Size e i byte non cadono mai, quindi toglierne una è un mutante equivalente (provato nella 188). Lo stesso
	// per alcuni controlli di leggiPianoAllegato (sottosezione xref illeggibile, testa dell'oggetto del catalogo,
	// catalogo senza endobj, /Size oltre int64): senza di loro il documento è rifiutato lo stesso, dal controllo dopo
	// o da questa rilettura. Restano perché dicono il perché del rifiuto e non dipendono dal lettore.
	aa, err := lettura.Allegati(out)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%w: il pacchetto non si rilegge: %v", ErrNonEstendibile, err)
	case len(aa) != 1 || aa[0].Nome != nome || aa[0].NomeUnicode != nome || aa[0].Descrizione != descrizione ||
		aa[0].Tipo != "text/csv" || aa[0].Dimensione != int64(len(contenuto)) || !bytes.Equal(aa[0].Dati, contenuto):
		return nil, fmt.Errorf("%w: l'allegato riletto non è quello scritto", ErrNonEstendibile)
	}
	return out, nil
}

func leggiPianoAllegato(doc []byte) (pianoAllegato, error) {
	var p pianoAllegato
	// last_startxref/1: l'ultimo startxref, che deve portare a una tabella «xref».
	mm := reStartxref.FindAllSubmatch(doc, -1)
	if len(mm) == 0 {
		return p, errors.New("manca startxref")
	}
	off, err := strconv.ParseInt(string(mm[len(mm)-1][1]), 10, 64)
	if err != nil || off <= 0 || off >= int64(len(doc)) || !bytes.HasPrefix(doc[off:], []byte("xref")) {
		return p, errors.New("startxref non porta a una tabella xref classica")
	}
	p.startxref = off
	sezione := doc[off:]
	// trailer_dict/2: il trailer della sezione di startxref, non l'ultimo del file.
	t := reTrailer.FindSubmatch(sezione)
	if t == nil {
		return p, errors.New("manca il trailer")
	}
	p.trailer = t[1]
	if bytes.Contains(p.trailer, []byte("/Encrypt")) {
		return p, errors.New("documento cifrato")
	}
	s := reSize.FindSubmatch(p.trailer)
	r := reRoot.FindSubmatch(p.trailer)
	if s == nil || r == nil {
		return p, errors.New("trailer senza /Size o /Root")
	}
	var e1, e2, e3 error
	p.size, e1 = strconv.ParseInt(string(s[1]), 10, 64)
	p.root, e2 = strconv.ParseInt(string(r[1]), 10, 64)
	p.generazione, e3 = strconv.ParseInt(string(r[2]), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || p.size > 1<<31 {
		return p, errors.New("/Size o /Root fuori misura")
	}
	offsets, fine, err := offsetXref(sezione)
	if err != nil {
		return p, err
	}
	// B1 della revisione della 188 (slice 189): una voce della xref con un numero >= /Size si scontrerebbe con gli oggetti
	// nuovi, che partono da /Size. Lo standalone non lo controlla (stesso buco); gopdf scrive giusto, quindi è un rifiuto
	// che non scatta mai sui nostri riepiloghi.
	if fine > p.size {
		return p, errors.New("la xref ha oggetti oltre /Size")
	}
	oc, ok := offsets[p.root]
	if !ok || oc <= 0 || oc >= int64(len(doc)) {
		return p, errors.New("il catalogo non è nella xref")
	}
	// object_at/4 e catalog_without_names/1.
	resto := doc[oc:]
	if !bytes.HasPrefix(resto, []byte(strconv.FormatInt(p.root, 10)+" "+strconv.FormatInt(p.generazione, 10)+" obj")) {
		return p, errors.New("all'offset del catalogo non c'è il catalogo")
	}
	ogg := reOggetto.Find(resto)
	if ogg == nil {
		return p, errors.New("catalogo senza endobj")
	}
	if bytes.Contains(ogg, []byte("/Names")) {
		return p, errors.New("il catalogo ha già /Names")
	}
	c := reCatalogo.FindSubmatch(ogg)
	if c == nil {
		return p, errors.New("il catalogo non è un dizionario")
	}
	p.catalogo = strings.TrimRight(string(c[1]), " \t\n\r\f\x00")
	return p, nil
}

// offsetXref è xref_offsets/2: le voci «n» della tabella classica in cima alla sezione, numero → offset. fine è il primo
// numero dopo l'ultima voce scritta (di qualunque tipo), da confrontare con /Size.
func offsetXref(sezione []byte) (offsets map[int64]int64, fine int64, err error) {
	m := reXref.FindSubmatch(sezione)
	if m == nil {
		return nil, 0, errors.New("tabella xref illeggibile")
	}
	offsets = map[int64]int64{}
	righe := strings.Split(string(m[1]), "\n")
	for len(righe) > 0 {
		riga := righe[0]
		righe = righe[1:]
		s := reSotto.FindStringSubmatch(riga)
		if s == nil {
			if strings.TrimSpace(riga) == "" {
				continue
			}
			return nil, 0, errors.New("sottosezione xref illeggibile")
		}
		primo, e1 := strconv.ParseInt(s[1], 10, 64)
		quanti, e2 := strconv.ParseInt(s[2], 10, 64)
		if e1 != nil || e2 != nil || primo > 1<<31 {
			return nil, 0, errors.New("sottosezione xref fuori misura")
		}
		n := int(min(quanti, int64(len(righe))))
		if n > 0 {
			fine = max(fine, primo+int64(n))
		}
		for i, v := range righe[:n] {
			if x := reVoceXref.FindStringSubmatch(strings.TrimLeft(v, " \t\r\n\f\x00")); x != nil && x[3] == "n" {
				o, _ := strconv.ParseInt(x[1], 10, 64) // dieci cifre: sempre un int64
				offsets[primo+int64(i)] = o
			}
		}
		righe = righe[n:]
	}
	return offsets, fine, nil
}

// scriviAllegato è append/2: lo stream, la specifica, il catalogo riscritto, la xref con una sottosezione per oggetto e
// il trailer con /Info e /ID portati e /Prev.
func scriviAllegato(doc []byte, p pianoAllegato, nome string, contenuto []byte, descrizione string) []byte {
	numStream, numSpec := p.size, p.size+1
	n := strconv.Itoa(len(contenuto))
	stream := oggettoPDF(numStream, 0, "<< /Type /EmbeddedFile /Subtype /text#2Fcsv /Length "+n+" /Params << /Size "+n+
		" >> >>\nstream\n"+string(contenuto)+"\nendstream\n")
	spec := oggettoPDF(numSpec, 0, "<< /Type /Filespec /F ("+letterale(nome)+") /UF ("+letterale(nome)+") /Desc ("+
		letterale(descrizione)+") /EF << /F "+strconv.FormatInt(numStream, 10)+" 0 R >> >>\n")
	cat := oggettoPDF(p.root, p.generazione, p.catalogo+" /Names << /EmbeddedFiles << /Names [("+letterale(nome)+") "+
		strconv.FormatInt(numSpec, 10)+" 0 R] >> >> >>\n")
	base := int64(len(doc))
	voci := [][3]int64{
		{p.root, base + int64(len(stream)+len(spec)), p.generazione},
		{numStream, base, 0},
		{numSpec, base + int64(len(stream)), 0},
	}
	slices.SortFunc(voci, func(a, b [3]int64) int { return cmp.Compare(a[0], b[0]) }) // numeri tutti diversi
	var out bytes.Buffer
	out.Grow(len(doc) + len(stream) + len(spec) + len(cat) + 256)
	out.Write(doc)
	out.WriteString(stream)
	out.WriteString(spec)
	out.WriteString(cat)
	xref := out.Len()
	out.WriteString("xref\n")
	for _, v := range voci {
		fmt.Fprintf(&out, "%d 1\n%010d %05d n \n", v[0], v[1], v[2])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d %d R%s%s /Prev %d >>\nstartxref\n%d\n%%%%EOF\n",
		p.size+2, p.root, p.generazione, portato(p.trailer, "Info"), portato(p.trailer, "ID"), p.startxref, xref)
	return out.Bytes()
}

func oggettoPDF(numero, generazione int64, corpo string) string {
	return strconv.FormatInt(numero, 10) + " " + strconv.FormatInt(generazione, 10) + " obj\n" + corpo + "endobj\n"
}

// letterale è literal/1: una stringa letterale finisce alla «)» non bilanciata, quindi «\», «(» e «)» si scappano.
func letterale(s string) string {
	return strings.NewReplacer(`\`, `\\`, `(`, `\(`, `)`, `\)`).Replace(s)
}

// portato è carried/2 dello standalone: « /<chiave> <valore> » se il trailer ha la chiave con un riferimento o un
// array, e in più (il motore Go, D-187) con un dizionario diretto; "" altrimenti, anche per un dizionario diretto che
// non si chiude (fineDizionario dà 0): allora il trailer nuovo non porta /Info e si perde solo il titolo, mai i dati,
// che sono nell'allegato e nella pagina.
func portato(trailer []byte, chiave string) string {
	re := regexp.MustCompile(`/` + chiave + `\b\s*`)
	i := re.FindIndex(trailer)
	if i == nil {
		return ""
	}
	resto := trailer[i[1]:]
	switch {
	case reRiferim.Match(resto):
		return " /" + chiave + " " + string(reRiferim.Find(resto))
	case bytes.HasPrefix(resto, []byte("[")):
		if j := bytes.IndexByte(resto, ']'); j >= 0 {
			return " /" + chiave + " " + string(resto[:j+1])
		}
	case bytes.HasPrefix(resto, []byte("<<")):
		if j := fineDizionario(resto); j > 0 {
			return " /" + chiave + " " + string(resto[:j])
		}
	}
	return ""
}

// fineDizionario dà la fine del dizionario diretto in cima a b (dopo il suo «>>»), saltando le stringhe letterali ed
// esadecimali; 0 se non si chiude.
func fineDizionario(b []byte) int {
	livello := 0
	for i := 0; i < len(b); i++ {
		switch {
		case b[i] == '<' && i+1 < len(b) && b[i+1] == '<':
			livello++
			i++
		case b[i] == '>' && i+1 < len(b) && b[i+1] == '>':
			livello--
			i++
			if livello == 0 {
				return i + 1
			}
		case b[i] == '<':
			j := bytes.IndexByte(b[i:], '>')
			if j < 0 {
				return 0
			}
			i += j
		case b[i] == '(':
			aperte := 1
			for i++; i < len(b) && aperte > 0; i++ {
				switch b[i] {
				case '\\':
					i++
				case '(':
					aperte++
				case ')':
					aperte--
				}
			}
			i--
		}
	}
	return 0
}
