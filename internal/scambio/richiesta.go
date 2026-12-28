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

// TipoTornaIndietro è il tipo della richiesta di gestrip torna-indietro (slice 214, D-224). Una richiesta senza tipo
// è un aggiornamento, come nella 211b.
const TipoTornaIndietro = "torna-indietro"

// TipoRiprendi è il tipo della richiesta di serve quando trova un'operazione interrotta (slice 269, D-264, D-266):
// l'aiutante controlla se il database non è mai stato toccato. Porta solo l'id: tutto il resto l'aiutante lo legge da sé.
const TipoRiprendi = "riprendi"

// ErrRichiestaIlleggibile: la richiesta c'è ma non è valida (contenuto, tipo di file, proprietario, permessi,
// dimensione). L'aiutante la toglie e non fa niente.
var ErrRichiestaIlleggibile = errors.New("richiesta di scambio illeggibile")

// Richiesta è il file di richiesta che scrive l'utente del servizio (211c, 214) e legge l'aiutante root. Tre forme:
//
//	{"formato":1,"id":"<32 cifre esadecimali minuscole>","versione":"1.3.0","sorgente":"/cartella/assoluta"}
//	{"formato":1,"tipo":"torna-indietro","id":"<id>","versione":"1.2.0","riferimento":"<id dell'aggiornamento>"}
//	{"formato":1,"tipo":"riprendi","id":"<id dell'operazione interrotta>"}
//
// La prima (senza «tipo») è l'aggiornamento, identica byte per byte a quella della 211b; la seconda è gestrip
// torna-indietro (slice 214, D-224): versione è quella a cui tornare (il «da» dell'aggiornamento di riferimento),
// niente sorgente. Tutti i campi della forma sono obbligatori e non null, nessun campo dell'altra forma, niente campi
// sconosciuti, ripetuti o con maiuscole diverse, niente dopo.
type Richiesta struct {
	// Tipo è "" (aggiornamento), TipoTornaIndietro o TipoRiprendi.
	Tipo string
	// Id è casuale (aggiorna.IdValido): torna nell'esito, così chi ha scritto la richiesta riconosce la sua risposta.
	Id string
	// Versione è la versione del pacchetto, scritta come versione.Analizza; deve coincidere con quella del manifest.
	Versione string
	// Sorgente è la cartella del pacchetto, assoluta e già pulita (filepath.Clean non la cambia); "" nel
	// torna-indietro.
	Sorgente string
	// Riferimento è l'id dell'aggiornamento da disfare (solo nel torna-indietro, "" nell'aggiornamento).
	Riferimento string
}

type richiestaSuDisco struct {
	Formato  int    `json:"formato"`
	Id       string `json:"id"`
	Versione string `json:"versione"`
	Sorgente string `json:"sorgente"`
}

// tornaSuDisco è la forma del torna-indietro (slice 214).
type tornaSuDisco struct {
	Formato     int    `json:"formato"`
	Tipo        string `json:"tipo"`
	Id          string `json:"id"`
	Versione    string `json:"versione"`
	Riferimento string `json:"riferimento"`
}

// riprendiSuDisco è la forma di «riprendi» (slice 269).
type riprendiSuDisco struct {
	Formato int    `json:"formato"`
	Tipo    string `json:"tipo"`
	Id      string `json:"id"`
}

type richiestaGrezza struct {
	Formato     *int    `json:"formato"`
	Tipo        *string `json:"tipo"`
	Id          *string `json:"id"`
	Versione    *string `json:"versione"`
	Sorgente    *string `json:"sorgente"`
	Riferimento *string `json:"riferimento"`
}

func illeggibile(motivo string) error { return fmt.Errorf("%w: %s", ErrRichiestaIlleggibile, motivo) }

// problema dice cosa non va nei valori della richiesta ("" se vanno bene).
func (r Richiesta) problema() string {
	if !aggiorna.IdValido(r.Id) {
		return "id non valido"
	}
	if r.Tipo == TipoRiprendi {
		if r.Versione != "" || r.Sorgente != "" || r.Riferimento != "" {
			return "campi in più in una richiesta di ripresa"
		}
		return ""
	}
	if v, err := versione.Analizza(r.Versione); err != nil || v.String() != r.Versione {
		return "versione non valida"
	}
	switch r.Tipo {
	case "":
		if r.Riferimento != "" {
			return "riferimento in una richiesta di aggiornamento"
		}
	case TipoTornaIndietro:
		switch {
		case r.Sorgente != "":
			return "sorgente in una richiesta di torna-indietro"
		case !aggiorna.IdValido(r.Riferimento) || r.Riferimento == r.Id:
			return "id dell'aggiornamento di riferimento non valido"
		}
		return ""
	default:
		return "tipo sconosciuto"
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
	var v any = richiestaSuDisco{Formato: FormatoRichiesta, Id: r.Id, Versione: r.Versione, Sorgente: r.Sorgente}
	if r.Tipo == TipoRiprendi {
		v = riprendiSuDisco{Formato: FormatoRichiesta, Tipo: r.Tipo, Id: r.Id}
	}
	if r.Tipo == TipoTornaIndietro {
		v = tornaSuDisco{Formato: FormatoRichiesta, Tipo: r.Tipo, Id: r.Id, Versione: r.Versione, Riferimento: r.Riferimento}
	}
	b, err := jsonv2.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("scambio: %w", err)
	}
	return append(b, '\n'), nil
}

// DecodificaRichiesta legge la richiesta in JSON stretto (come lo stato e il manifest): un solo oggetto, nessun campo
// sconosciuto, ripetuto o con maiuscole diverse, tutti quelli della sua forma presenti e non null, nessuno dell'altra, UTF-8 valido, solo spazi dopo, al più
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
	riprendi := g.Tipo != nil && *g.Tipo == TipoRiprendi
	if g.Formato == nil || g.Id == nil || (g.Versione == nil) != riprendi {
		return Richiesta{}, illeggibile("manca un campo")
	}
	if *g.Formato != FormatoRichiesta {
		return Richiesta{}, illeggibile(fmt.Sprintf("formato %d sconosciuto (atteso %d)", *g.Formato, FormatoRichiesta))
	}
	r := Richiesta{Id: *g.Id}
	if g.Versione != nil {
		r.Versione = *g.Versione
	}
	switch {
	case riprendi:
		// Si contano i campi: un null non si distingue da un campo assente.
		var campi map[string]any
		if err := jsonv2.Unmarshal(b, &campi); err != nil || len(campi) != 3 {
			return Richiesta{}, illeggibile("c'è un campo in più nella ripresa")
		}
		r.Tipo = TipoRiprendi
	case g.Tipo == nil: // l'aggiornamento della 211b
		if g.Sorgente == nil || g.Riferimento != nil {
			return Richiesta{}, illeggibile("manca un campo o ce n'è uno del torna-indietro")
		}
		r.Sorgente = *g.Sorgente
	case *g.Tipo == TipoTornaIndietro:
		if g.Riferimento == nil || g.Sorgente != nil {
			return Richiesta{}, illeggibile("manca il riferimento o c'è una sorgente nel torna-indietro")
		}
		r.Tipo, r.Riferimento = *g.Tipo, *g.Riferimento
	default:
		return Richiesta{}, illeggibile("tipo sconosciuto")
	}
	if p := r.problema(); p != "" {
		return Richiesta{}, illeggibile(p)
	}
	return r, nil
}
