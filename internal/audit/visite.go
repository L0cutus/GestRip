package audit

import (
	"context"
	"fmt"
	"strings"

	"github.com/L0cutus/gestrip/internal/db"
)

// Il tetto alle visite del modo demo (slice 270, D-267). Nella demo chiunque può aprire pagine senza fine, e quasi ogni
// pagina aggiunge una riga al registro delle azioni: oltre il tetto le righe di visita non si scrivono più, quelle delle
// modifiche sempre. Fuori dalla demo nessuno chiama LimitaVisite e il registro è quello di sempre.

// visite sono le azioni che non cambiano niente nel negozio: pagine, foto e documenti guardati, ricerche, link rifiutati,
// indirizzi bloccati. Un'azione che non c'è è una modifica e si scrive sempre: una lettura nuova va aggiunta qui, e
// TestDemoTettoDelleVisite (internal/web) cade finché manca.
var visite = map[string]bool{
	"audit.viewed":                   true,
	"handover.history_detail_viewed": true,
	"handover.history_viewed":        true,
	"handover.labels_generated":      true,
	"handover.reminders_viewed":      true,
	"repair.customer_preview_viewed": true,
	"repair.index_viewed":            true,
	"repair.label_generated":         true,
	"repair.legacy_artisan_denied":   true,
	"repair.legacy_artisan_viewed":   true,
	"repair.legacy_public_denied":    true,
	"repair.legacy_public_viewed":    true,
	"repair.public_artisan_denied":   true,
	"repair.public_artisan_viewed":   true,
	"repair.public_photo_viewed":     true,
	"repair.qr_lookup":               true,
	"repair.receipt_generated":       true,
	"repair.report_generated":        true,
	"repair.sheet_generated":         true,
	"repair.signature_viewed":        true,
	"repair.staff_gallery_viewed":    true,
	"repair.staff_photo_viewed":      true,
	"repair.viewed":                  true,
	"sale.legacy_public_denied":      true,
	"sale.legacy_public_viewed":      true,
	"sale.pdf_generated":             true,
	"sale.public_access_denied":      true,
	"sale.public_photo_denied":       true,
	"sale.public_photo_viewed":       true,
	"sale.public_viewed":             true,
	"sale.staff_photo_viewed":        true,
	"security.attempts_blocked":      true,
	"security.legacy_code_blocked":   true,
}

// LimitaVisite mette su d il tetto di massimo righe di visita, contando quelle che il database ha già: un riavvio non
// ricomincia da capo. Va chiamata prima di aprire le facce.
func LimitaVisite(ctx context.Context, d *db.DB, massimo int64) error {
	segni, azioni := make([]string, 0, len(visite)), make([]any, 0, len(visite))
	for a := range visite {
		segni, azioni = append(segni, "?"), append(azioni, a)
	}
	var già int64
	if err := d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM eventi_audit WHERE azione IN (`+strings.Join(segni, ",")+`)`,
		azioni...).Scan(&già); err != nil {
		return fmt.Errorf("audit: conto delle visite: %w", err)
	}
	d.Visite = db.NuovoTettoVisite(massimo, già)
	return nil
}
