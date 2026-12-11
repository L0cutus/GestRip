package lettura

import (
	"bytes"
	"regexp"
	"strconv"
)

// Gli allegati di un PDF (slice 188, EME-17): i file incorporati dell'albero dei nomi /EmbeddedFiles del catalogo
// (ISO 32000-1, §7.7.4 e §7.11), il titolo del dizionario /Info e il documento prima dell'ultimo aggiornamento
// incrementale. Li leggono i test del pacchetto del registro di emergenza (il riepilogo con dentro il CSV), il controllo
// del pacchetto prima di consegnarlo (pdf.Allega) e il banco (pdf:allegati). Come il resto del lettore: ciò che non si
// capisce è un errore, mai un allegato indovinato o perso in silenzio.

// Allegato è un file incorporato: il nome (/F e /UF della specifica), la descrizione (/Desc), il tipo (/Subtype dello
// stream, con «#2F» sciolto: «text/csv»), la grandezza dichiarata (/Params /Size, -1 se manca) e i byte, dopo i filtri.
type Allegato struct {
	Nome, NomeUnicode, Descrizione, Tipo string
	Dimensione                           int64
	Dati                                 []byte
}

// maxAllegati è il tetto delle voci dell'albero dei nomi, contro un PDF ostile.
const maxAllegati = 1000

// Allegati legge gli allegati di b nell'ordine dell'albero dei nomi; un PDF senza /Names o senza /EmbeddedFiles non ne
// ha. Un errore vuol dire che b non si legge, o che l'albero o una specifica non sono come li vuole lo standard.
func Allegati(b []byte) ([]Allegato, error) {
	f, err := apri(b)
	if err != nil {
		return nil, err
	}
	cat, err := f.diz(f.trailer["Root"])
	if err != nil {
		return nil, err
	}
	if cat == nil || cat["Type"] != nome("Catalog") {
		return nil, guasto("manca il catalogo (/Root)")
	}
	nomi, err := f.diz(cat["Names"])
	if err != nil || nomi == nil {
		return nil, err
	}
	radice, ok := nomi["EmbeddedFiles"]
	if !ok {
		return nil, nil
	}
	var out []Allegato
	if err := f.alberoAllegati(radice, &out, 0, map[int64]bool{}); err != nil {
		return nil, err
	}
	return out, nil
}

// alberoAllegati legge un nodo dell'albero dei nomi (§7.9.6): le coppie di /Names, poi i figli di /Kids.
func (f *file) alberoAllegati(v any, out *[]Allegato, livello int, visti map[int64]bool) error {
	if livello > profonditaPagine {
		return guasto("albero degli allegati oltre %d livelli", profonditaPagine)
	}
	if r, ok := v.(riferimento); ok {
		if visti[r.n] {
			return guasto("albero degli allegati circolare")
		}
		visti[r.n] = true
	}
	nodo, err := f.risolvi(v)
	if err != nil {
		return err
	}
	d, ok := nodo.(dizionario)
	if !ok {
		return guasto("nodo dell'albero degli allegati che non è un dizionario")
	}
	if nn, c := d["Names"]; c {
		coppie, err := f.risolvi(nn)
		if err != nil {
			return err
		}
		vv, ok := coppie.([]any)
		if !ok || len(vv)%2 != 0 {
			return guasto("/Names degli allegati non è un array di coppie")
		}
		for i := 0; i < len(vv); i += 2 {
			if len(*out) >= maxAllegati {
				return guasto("oltre %d allegati", maxAllegati)
			}
			a, err := f.allegato(vv[i+1])
			if err != nil {
				return err
			}
			*out = append(*out, a)
		}
	}
	if kk, c := d["Kids"]; c {
		figli, err := f.risolvi(kk)
		if err != nil {
			return err
		}
		vv, ok := figli.([]any)
		if !ok {
			return guasto("/Kids degli allegati non è un array")
		}
		for _, k := range vv {
			if err := f.alberoAllegati(k, out, livello+1, visti); err != nil {
				return err
			}
		}
	}
	return nil
}

// allegato legge una specifica di file (§7.11.3) con il suo stream /EF /F (§7.11.4).
func (f *file) allegato(v any) (Allegato, error) {
	spec, err := f.diz(v)
	if err != nil {
		return Allegato{}, err
	}
	if spec == nil {
		return Allegato{}, guasto("specifica dell'allegato che non è un dizionario")
	}
	var a Allegato
	for k, dove := range map[nome]*string{"F": &a.Nome, "UF": &a.NomeUnicode, "Desc": &a.Descrizione} {
		s, err := f.testoDi(spec[k])
		if err != nil {
			return Allegato{}, err
		}
		*dove = s
	}
	ef, err := f.diz(spec["EF"])
	if err != nil {
		return Allegato{}, err
	}
	if ef == nil {
		return Allegato{}, guasto("allegato %q senza /EF", a.Nome)
	}
	sv, err := f.risolvi(ef["F"])
	if err != nil {
		return Allegato{}, err
	}
	s, ok := sv.(*flusso)
	if !ok {
		return Allegato{}, guasto("allegato %q senza lo stream", a.Nome)
	}
	if t, ok := s.diz["Subtype"].(nome); ok {
		a.Tipo = string(t)
	}
	a.Dimensione = -1
	if p, err := f.diz(s.diz["Params"]); err != nil {
		return Allegato{}, err
	} else if p != nil {
		if sz, c := p["Size"]; c {
			n, ok := sz.(int64)
			if !ok {
				return Allegato{}, guasto("allegato %q con /Params /Size non intero", a.Nome)
			}
			a.Dimensione = n
		}
	}
	if a.Dati, err = f.decodifica(s); err != nil {
		return Allegato{}, err
	}
	return a, nil
}

// testoDi è una stringa di testo (§7.9.2.2): UTF-16BE con il BOM, altrimenti un byte per carattere (PDFDocEncoding,
// che per i caratteri ASCII è ASCII); "" se manca.
func (f *file) testoDi(v any) (string, error) {
	v, err := f.risolvi(v)
	if err != nil || v == nil {
		return "", err
	}
	b, ok := v.([]byte)
	if !ok {
		return "", guasto("stringa di testo attesa")
	}
	if len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF {
		return string(utf16be(b[2:])), nil
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r), nil
}

// Titolo è /Title del dizionario /Info dell'ultimo trailer, scritto dentro il trailer (gopdf) o come oggetto
// (Chromium); "" senza /Info o senza /Title.
func Titolo(b []byte) (string, error) {
	f, err := apri(b)
	if err != nil {
		return "", err
	}
	info, err := f.diz(f.trailer["Info"])
	if err != nil || info == nil {
		return "", err
	}
	return f.testoDi(info["Title"])
}

// Precedente dà i byte di b prima del suo ultimo aggiornamento incrementale (§7.5.6): dall'inizio fino al %%EOF della
// sezione a cui punta /Prev dell'ultimo trailer, con il suo fine riga se c'è. nil se b è scritto una volta sola.
func Precedente(b []byte) ([]byte, error) {
	f, err := apri(b)
	if err != nil {
		return nil, err
	}
	prev, ok := f.trailer["Prev"].(int64)
	if !ok {
		return nil, nil
	}
	re := regexp.MustCompile(`startxref\s+` + strconv.FormatInt(prev, 10) + `\s+%%EOF(?:\r\n|\r|\n)?`)
	sezione := b[prev:]
	i := re.FindIndex(sezione)
	if i == nil || !bytes.HasPrefix(sezione, []byte("xref")) {
		return nil, guasto("la sezione di /Prev non finisce con %%%%EOF")
	}
	return b[:int(prev)+i[1]], nil
}
