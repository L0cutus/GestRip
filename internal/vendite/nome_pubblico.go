package vendite

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// La pagina pubblica della garanzia (/w/{token}, /w/{token}/current e i vecchi QR /g/) non mostra mai il nome intero
// dell'acquirente (D-168): AbbreviaNome per le vendite nate in GestRip o nello standalone (D-234, slice 224), InizialiNome
// per quelle importate dal vecchio programma delle garanzie (D-237, slice 235). Il nome intero resta nella scheda interna,
// nell'elenco, nel PDF e nelle stampe.
//
// Le parole e le iniziali sono le stesse per tutte e due (paroleNome, inizialiDi). Il nome si normalizza prima in NFC (un
// accento scritto staccato resta sulla sua lettera). Le parole sono separate da qualsiasi spazio (unicode.IsSpace), anche
// ripetuto, da «,», «;», «/» e dai caratteri invisibili (separatoreNome: un nome copiato con uno spazio di larghezza zero
// non resta intero); il trattino e l'apostrofo fanno parte della parola («Anna-Maria», «D'Angelo»). L'iniziale è la prima
// lettera della parola (unicode.IsLetter, ma non le lettere modificatrici Lm come l'apostrofo U+02BC: inizialeNome) in
// maiuscolo con il punto, anche se davanti ha altri segni («(Rossi)» → «R.»); una parola senza lettere si salta.

// AbbreviaNome è la prima parola intera, così com'è scritta, e di ogni parola che segue l'iniziale: «Maria Grazia De Luca»
// → «Maria G. D. L.». Vuoto o soli separatori → "".
func AbbreviaNome(nome string) string {
	parole := paroleNome(nome)
	if len(parole) == 0 {
		return ""
	}
	return strings.Join(append(parole[:1:1], inizialiDi(parole[1:])...), " ")
}

// InizialiNome è l'iniziale di ogni parola, anche della prima: «Mario Rossi» → «M. R.», «Mario» → «M.». Nel vecchio
// programma il cognome poteva essere scritto per primo, e la prima parola intera lo mostrerebbe. Nessuna lettera → "".
func InizialiNome(nome string) string {
	return strings.Join(inizialiDi(paroleNome(nome)), " ")
}

// paroleNome divide in parole il nome normalizzato in NFC.
func paroleNome(nome string) []string {
	return strings.FieldsFunc(norm.NFC.String(nome), separatoreNome)
}

// inizialiDi sono le iniziali delle parole, in maiuscolo con il punto; le parole senza lettere si saltano.
func inizialiDi(parole []string) []string {
	var v []string
	for _, p := range parole {
		for _, r := range p {
			if inizialeNome(r) {
				v = append(v, string(unicode.ToUpper(r))+".")
				break
			}
		}
	}
	return v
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
