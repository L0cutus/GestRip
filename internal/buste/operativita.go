package buste

import (
	"context"
	"strconv"

	"github.com/L0cutus/gestrip/internal/audit"
)

// Le impostazioni della home scritte dalla sezione «Operatività» della pagina del negozio (slice 169, ADM-03):
// Settings.Operator.put/2 dello standalone (go-baseline, settings/operator.ex) e l'evento save_operator di ShopLive. Le
// quattro chiavi e le regole sono quelle che la home legge (indice.go, LeggiImpostazioniHome): una sola funzione per la
// lettura e la scrittura, come due_days/1 dello standalone.
//   - I giorni non si rifiutano: un intero letto per intero (giorniScadenza) portato fra 1 e 365, altrimenti 7; anche un
//     campo che manca o che non è un testo vale 7 (Map.get/2 dà nil): non si tiene il valore salvato.
//   - Un interruttore è acceso solo con «true», «1» o «on» (checked/1): una casella che manca è spenta.
//   - La galleria «S», «M» o «L» esatti, altrimenti «M» (galleriaDim).
//   - Un solo audit, «settings.operator_updated» su «settings/operator», con i nomi delle chiavi il cui testo salvato è
//     diverso (changed_keys/1: una riga che non c'è è cambiata), nessun valore, nella stessa transazione delle chiavi.

// I campi del modulo operator[<campo>] dello standalone.
const (
	campoOperativitaGiorni     = "due_days"
	campoOperativitaPronte     = "show_ready"
	campoOperativitaConsegnate = "show_delivered"
	campoOperativitaGalleria   = "gallery_size"
)

// ModuloOperativita è il modulo operator[<campo>]: il testo di ogni campo arrivato (l'ultimo, come Plug); nil è un campo
// arrivato che non è un testo (una lista o una mappa); un campo che non c'è non è nella mappa.
type ModuloOperativita map[string]*string

// testo è il valore del campo e se è un testo arrivato.
func (m ModuloOperativita) testo(campo string) (string, bool) {
	if v := m[campo]; v != nil {
		return *v, true
	}
	return "", false
}

// SalvaOperativita è Settings.Operator.put/2: scrive le quattro chiavi e l'audit in una transazione. Non rifiuta mai un
// valore. Un guasto del database dà l'errore del database e non lascia niente.
func (b *Buste) SalvaOperativita(ctx context.Context, m ModuloOperativita, c audit.Contesto) error {
	giorni := giorniScadenza(m.testo(campoOperativitaGiorni))
	acceso := func(campo string) string {
		if v, ok := m.testo(campo); ok && (v == "true" || v == "1" || v == "on") {
			return "1"
		}
		return "0"
	}
	righe := []struct{ chiave, valore string }{
		{ChiaveGiorniScadenza, strconv.Itoa(giorni)},
		{ChiaveMostraPronte, acceso(campoOperativitaPronte)},
		{ChiaveMostraConsegnate, acceso(campoOperativitaConsegnate)},
		{ChiaveGalleriaDim, galleriaDim(m.testo(campoOperativitaGalleria))},
	}
	return b.inTransazione(ctx, func(tx esecutoreLettore, ora string) error {
		// Le chiavi cambiate: quelle il cui testo salvato è diverso (una riga che non c'è è cambiata). Mai i valori.
		cambiate := make([]string, 0, len(righe))
		for _, r := range righe {
			v, esiste, err := b.impostazione(ctx, tx, r.chiave)
			if err != nil {
				return err
			}
			if !esiste || v != r.valore {
				cambiate = append(cambiate, r.chiave)
			}
		}
		for _, r := range righe {
			if err := b.salvaImpostazione(ctx, tx, r.chiave, r.valore, ora); err != nil {
				return err
			}
		}
		return b.reg.Scrivi(ctx, tx, c, "settings.operator_updated", "settings", "operator", "ok", map[string]any{"changed": cambiate})
	})
}
