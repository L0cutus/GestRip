package vendite

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// AbbreviaNome è il nome dell'acquirente come lo mostra la pagina pubblica della garanzia (/w/{token}, /w/{token}/current e
// i vecchi QR /g/): la prima parola intera, così com'è scritta, e di ogni parola che segue la prima lettera in maiuscolo con
// il punto («Maria Grazia De Luca» → «Maria G. D. L.»). È la D-168 attuata dalla D-234 (slice 224): il nome intero resta
// nella scheda interna, nell'elenco, nel PDF e nelle stampe, mai sulla faccia pubblica.
//
// Il nome si normalizza prima in NFC (un accento scritto staccato resta sulla sua lettera). Le parole sono separate da
// qualsiasi spazio (unicode.IsSpace), anche ripetuto, da «,», «;», «/» e dai caratteri invisibili (separatoreNome: un nome
// copiato con uno spazio di larghezza zero non resta intero); il trattino e l'apostrofo fanno parte
// della parola («Anna-Maria» resta intera, «D'Angelo» dopo la prima dà «D.»). Della parola che segue si prende la prima
// lettera (unicode.IsLetter, ma non le lettere modificatrici Lm come l'apostrofo U+02BC: inizialeNome) anche se davanti ha altri segni («(Rossi)» → «R.»); una parola senza lettere si salta. Vuoto
// o soli spazi → "".
func AbbreviaNome(nome string) string {
	parole := strings.FieldsFunc(norm.NFC.String(nome), separatoreNome)
	if len(parole) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(parole[0])
	for _, p := range parole[1:] {
		i := strings.IndexFunc(p, inizialeNome)
		if i < 0 {
			continue
		}
		for _, r := range p[i:] {
			b.WriteByte(' ')
			b.WriteRune(unicode.ToUpper(r))
			b.WriteByte('.')
			break
		}
	}
	return b.String()
}

// separatoreNome dice se r divide due parole del nome: gli spazi unicode, «,», «;», «/» e i caratteri invisibili che un
// copia e incolla può lasciare al posto dello spazio (U+180E, U+200B-U+200D, U+2060, U+FEFF).
func separatoreNome(r rune) bool {
	switch r {
	case ',', ';', '/', '\u180e', '\u200b', '\u200c', '\u200d', '\u2060', '\ufeff':
		return true
	}
	return unicode.IsSpace(r)
}

// inizialeNome dice se r può fare da iniziale: una lettera che non sia modificatrice (Lm, come l'apostrofo U+02BC).
func inizialeNome(r rune) bool {
	return unicode.IsLetter(r) && !unicode.Is(unicode.Lm, r)
}
