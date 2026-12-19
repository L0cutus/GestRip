package scambio

import (
	"bytes"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/versione"
)

// FormatoRichiesta è il solo formato della richiesta che questo programma conosce.
const FormatoRichiesta = 1

// DimensioneMassimaRichiesta è il tetto di lettura della richiesta.
const DimensioneMassimaRichiesta = 4 << 10

// MassimoSorgente è la lunghezza massima in byte della cartella sorgente.
const MassimoSorgente = 1024

// ErrRichiestaIlleggibile: la richiesta c'è ma non è valida (contenuto, tipo di file, proprietario, permessi,
// dimensione). L'aiutante la toglie e non fa niente.
var ErrRichiestaIlleggibile = errors.New("richiesta di scambio illeggibile")

// Richiesta è il file di richiesta che scrive l'utente del servizio (211c) e legge l'aiutante root:
//
//	{"formato":1,"id":"<32 cifre esadecimali minuscole>","versione":"1.3.0","sorgente":"/cartella/assoluta"}
//
// Tutti i campi sono obbligatori e non null, niente campi sconosciuti, ripetuti o con maiuscole diverse, niente dopo.
type Richiesta struct {
	// Id è casuale (aggiorna.IdValido): torna nell'esito, così chi ha scritto la richiesta riconosce la sua risposta.
	Id string
	// Versione è la versione del pacchetto, scritta come versione.Analizza; deve coincidere con quella del manifest.
	Versione string
	// Sorgente è la cartella del pacchetto, assoluta e già pulita (filepath.Clean non la cambia).
	Sorgente string
}

type richiestaSuDisco struct {
	Formato  int    `json:"formato"`
	Id       string `json:"id"`
	Versione string `json:"versione"`
	Sorgente string `json:"sorgente"`
}

type richiestaGrezza struct {
	Formato  *int    `json:"formato"`
	Id       *string `json:"id"`
	Versione *string `json:"versione"`
	Sorgente *string `json:"sorgente"`
}

func illeggibile(motivo string) error { return fmt.Errorf("%w: %s", ErrRichiestaIlleggibile, motivo) }

// problema dice cosa non va nei valori della richiesta ("" se vanno bene).
func (r Richiesta) problema() string {
	if !aggiorna.IdValido(r.Id) {
		return "id non valido"
	}
	if v, err := versione.Analizza(r.Versione); err != nil || v.String() != r.Versione {
		return "versione non valida"
	}
	s := r.Sorgente
	switch {
	case s == "" || len(s) > MassimoSorgente || !utf8.ValidString(s) || strings.ContainsRune(s, 0):
		return "cartella sorgente vuota, troppo lunga o con caratteri non validi"
	case !filepath.IsAbs(s) || filepath.Clean(s) != s || s == "/":
		return "cartella sorgente non assoluta o non pulita"
	}
	return ""
}

// CodificaRichiesta scrive la richiesta nel formato 1 (per chi la scrive, la 211c, e per i test).
func CodificaRichiesta(r Richiesta) ([]byte, error) {
	if p := r.problema(); p != "" {
		return nil, fmt.Errorf("scambio: richiesta da scrivere non valida: %s", p)
	}
	b, err := jsonv2.Marshal(richiestaSuDisco{Formato: FormatoRichiesta, Id: r.Id, Versione: r.Versione, Sorgente: r.Sorgente})
	if err != nil {
		return nil, fmt.Errorf("scambio: %w", err)
	}
	return append(b, '\n'), nil
}

// DecodificaRichiesta legge la richiesta in JSON stretto (come lo stato e il manifest): un solo oggetto, nessun campo
// sconosciuto, ripetuto o con maiuscole diverse, tutti presenti e non null, UTF-8 valido, solo spazi dopo, al più
// DimensioneMassimaRichiesta byte; poi i valori. Ogni errore avvolge ErrRichiestaIlleggibile.
func DecodificaRichiesta(b []byte) (Richiesta, error) {
	if len(b) > DimensioneMassimaRichiesta {
		return Richiesta{}, illeggibile("troppo grande")
	}
	if !bytes.HasPrefix(bytes.TrimLeft(b, " \t\r\n"), []byte("{")) {
		return Richiesta{}, illeggibile("non è un oggetto JSON")
	}
	var g richiestaGrezza
	if err := jsonv2.Unmarshal(b, &g, jsonv2.RejectUnknownMembers(true)); err != nil {
		return Richiesta{}, illeggibile("JSON non valido, troncato, con campi sconosciuti o ripetuti o con dati dopo")
	}
	if g.Formato == nil || g.Id == nil || g.Versione == nil || g.Sorgente == nil {
		return Richiesta{}, illeggibile("manca un campo")
	}
	if *g.Formato != FormatoRichiesta {
		return Richiesta{}, illeggibile(fmt.Sprintf("formato %d sconosciuto (atteso %d)", *g.Formato, FormatoRichiesta))
	}
	r := Richiesta{Id: *g.Id, Versione: *g.Versione, Sorgente: *g.Sorgente}
	if p := r.problema(); p != "" {
		return Richiesta{}, illeggibile(p)
	}
	return r, nil
}
