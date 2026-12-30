package aggiorna

import (
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
)

// InizioStatoRicostruito apre il messaggio dello scambio scritto da gestrip ricostruisci-stato (slice 289a, D-292): non è l'esito di
// un'operazione. L'esito è «fallito», così il torna-indietro resta rifiutato fino al prossimo aggiornamento riuscito e nessun formato
// cambia. La pagina degli aggiornamenti lo riconosce da qui.
const InizioStatoRicostruito = "stato ricostruito a mano: "

// ScriviRicostruito scrive in una volta sola uno stato nuovo dove il file non c'è: quello rovinato è già stato messo da parte. Uno
// stato che c'è, buono o no, non si tocca.
func ScriviRicostruito(file, massimo string, sc Scambio) error {
	if _, err := os.Lstat(file); err == nil {
		return fmt.Errorf("aggiorna: %s c'è ancora: non lo sovrascrivo", file)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("aggiorna: stato: %w", err)
	}
	return scriviStato(file, Stato{Massimo: massimo, UltimoScambio: sc})
}

// StatoDiAltraVersione dice se b, che questo programma non accetta, sembra scritto bene da una versione che ne sa di più: un oggetto JSON
// intero con tutti i campi di oggi, e in più un altro formato, un esito o un campo sconosciuto.
func StatoDiAltraVersione(b []byte) bool {
	var g map[string]any
	if jsonv2.Unmarshal(b, &g) != nil {
		return false
	}
	formato, okF := g["formato"].(float64)
	_, okM := g["massimo"].(string)
	u, okU := g["ultimo_scambio"].(map[string]any)
	if !okF || !okM || !okU {
		return false
	}
	for _, c := range []string{"esito", "id", "da", "a", "quando", "messaggio"} {
		if _, ok := u[c].(string); !ok {
			return false
		}
	}
	esito, _ := u["esito"].(string)
	if formato != FormatoStato || (esito != "" && !slices.Contains(esitiConosciuti, esito)) {
		return true
	}
	for c := range g {
		if !slices.Contains([]string{"formato", "massimo", "ultimo_scambio"}, c) {
			return true
		}
	}
	for c := range u {
		if !slices.Contains([]string{"esito", "id", "da", "a", "quando", "messaggio", "dati_nuovi", "riferimento"}, c) {
			return true
		}
	}
	return false
}

var massimoNelTesto = regexp.MustCompile(`"massimo"\s*:\s*"([^"]{1,64})"`)

// MassimoNelRovinato cerca nei byte di uno stato rovinato il massimo mai installato; "" se non c'è una versione valida.
func MassimoNelRovinato(b []byte) string {
	if m := massimoNelTesto.FindSubmatch(b); m != nil {
		if _, ok := analizzaNome(string(m[1])); ok {
			return string(m[1])
		}
	}
	return ""
}

// PiùAlta dà la più alta fra le versioni date. Quelle vuote o non valide non contano; "" se non ne resta nessuna.
func PiùAlta(versioni ...string) string {
	alta := ""
	for _, v := range versioni {
		n, ok := analizzaNome(v)
		if !ok {
			continue
		}
		if a, _ := analizzaNome(alta); alta == "" || n.Confronta(a) > 0 {
			alta = v
		}
	}
	return alta
}

// VersioneScritta dice se v è una versione scritta come i nomi in releases.
func VersioneScritta(v string) bool {
	_, ok := analizzaNome(v)
	return ok
}
