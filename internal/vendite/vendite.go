// Package vendite è il dominio delle vendite online con il certificato di garanzia (T4.12, scelta tecnica 5 del piano):
// OnlineSales, OnlineSales.Sale e OnlineSales.SaleIndex dello standalone a go-baseline. Il cestino delle vendite resta in
// internal/buste (famiglia «sale», slice 158), che non importa questo pacchetto e da cui questo pacchetto non dipende.
//
// Ogni query sulla tabella vendite scrive a mano `cancellata_il IS NULL` (il filtro globale di Repo.prepare_query/3
// dello standalone, che vale anche per Sale): lo controlla il test statico TestFiltroDelCestinoInOgniQuery di
// internal/db, esteso alle vendite dalla slice 148.
package vendite

import (
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/media"
)

// Vendite lavora sulle vendite del database.
type Vendite struct {
	d   *db.DB
	o   clock.Orologio
	reg *audit.Registro
	// Le foto (slice 151, foto.go): l'archivio dei media e il normalizzatore, nil senza i media.
	archivio       *media.Archivio
	normalizzatore Normalizzatore
	// Le finestre delle righe delle pagine della garanzia viste (D-160, slice 161, garanzia_pubblica.go).
	righeGaranzia *finestreRighe[chiaveRigaGaranzia]
	// Le finestre delle righe delle foto della garanzia (D-122 estesa, slice 163, garanzia_foto.go).
	righeFotoGaranzia *finestreRighe[chiaveRigaFotoGaranzia]
	// Le finestre delle righe dei vecchi QR /g/ visti (D-160 per vendita, slice 164, garanzia_flask.go).
	righeFlask *finestreRighe[chiaveRigaFlask]
	// Il segreto Flask dei vecchi QR /g/ (slice 164, VEN-30): il valore zero rifiuta ogni firma.
	segretoFlask firmeflask.Segreto
}

// Nuove dà le vendite del database d, con l'orologio del negozio (le ore delle righe scritte e del registro).
func Nuove(d *db.DB, o clock.Orologio) *Vendite {
	return &Vendite{d: d, o: o, reg: audit.Nuovo(d, o), righeGaranzia: nuoveFinestreRighe[chiaveRigaGaranzia](FinestraRigaGaranzia),
		righeFotoGaranzia: nuoveFinestreRighe[chiaveRigaFotoGaranzia](FinestraRigaFotoGaranzia),
		righeFlask:        nuoveFinestreRighe[chiaveRigaFlask](FinestraRigaGaranzia)}
}

// Gli stati di una vendita (Sale.statuses/0), nel loro ordine.
const (
	StatoBozza      = "draft"
	StatoEmessa     = "issued"
	StatoReso       = "returned"
	StatoRimborsata = "refunded"
	StatoAnnullata  = "annulled"
)

var stati = []string{StatoBozza, StatoEmessa, StatoReso, StatoRimborsata, StatoAnnullata}

// canali sono i canali di vendita (Sale.channels/0), nel loro ordine e scritti come li salva lo standalone.
var canali = []string{"eBay", "Vinted", "Etsy", "Subito", "Sito", "Altro"}

// Stati sono gli stati nell'ordine di Sale.statuses/0 (una copia).
func Stati() []string { return append([]string(nil), stati...) }

// Canali sono i canali nell'ordine di Sale.channels/0 (una copia).
func Canali() []string { return append([]string(nil), canali...) }

// EtichettaStato è status_label/1 di SalesLive: la parola della pagina. Lo schema non ammette altri stati (CHECK della
// 0009); uno sconosciuto resta com'è (lo standalone non ha una clausola per lui).
func EtichettaStato(stato string) string {
	switch stato {
	case StatoBozza:
		return "Bozza"
	case StatoEmessa:
		return "Emessa"
	case StatoReso:
		return "Reso"
	case StatoRimborsata:
		return "Rimborsata"
	case StatoAnnullata:
		return "Annullata"
	}
	return stato
}

// CodiceDocumento è OnlineSales.document_code/1: «V-AAAA-NNNN» con il numero di almeno quattro cifre; "" senza anno o
// numero (una bozza).
func CodiceDocumento(anno, numero *int64) string {
	if anno == nil || numero == nil {
		return ""
	}
	n := strconv.FormatInt(*numero, 10)
	if len(n) < 4 {
		n = strings.Repeat("0", 4-len(n)) + n
	}
	return "V-" + strconv.FormatInt(*anno, 10) + "-" + n
}

// PrezzoDaMostrare è OnlineSales.price_display/2: il testo storico importato, se c'è e non è vuoto, com'è; altrimenti i
// centesimi come «120,50»; sempre seguito da « €». "" senza prezzo (nil dello standalone).
func PrezzoDaMostrare(testo *string, centesimi *int64) string {
	switch {
	case testo != nil && *testo != "":
		return *testo + " €"
	case centesimi != nil && *centesimi >= 0:
		c := *centesimi
		return strconv.FormatInt(c/100, 10) + "," + strconv.FormatInt(c%100/10, 10) + strconv.FormatInt(c%10, 10) + " €"
	}
	return ""
}
