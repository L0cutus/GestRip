package buste

import (
	"context"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode"

	"github.com/L0cutus/gestrip/internal/audit"
)

// La durata del cestino (slice 138, T4.11; RIP-S-54, ADM-14), come Trash.Config.put/2 dello standalone a go-baseline:
//   - la lettura resta una sola, GiorniCestino (la 136): assente, vuota, non un intero o fuori da 1–365 vale 30. La
//     leggono la conferma dello spostamento (scheda), la pagina /cestino e questo salvataggio, a ogni richiesta, quindi
//     il valore nuovo vale dalla pagina dopo;
//   - SalvaGiorniCestino è put/2: il cast del campo mandato sopra il valore di adesso (un campo non mandato resta
//     com'è), poi validate_required e validate_number con i testi dello standalone. Un rifiuto non scrive niente;
//   - write/2: la chiave si scrive solo se il valore cambia (Integer.to_string: «+7» e «007» diventano «7»), e
//     trash.configured (risorsa «trash», id «config») si scrive SEMPRE, anche senza cambi, con {"changed": [...]}: i
//     soli nomi dei campi cambiati («retention_days») o nessuno. Tutto nella stessa transazione: un audit rifiutato
//     non lascia il valore nuovo. Come lo standalone, un valore salvato rovinato si legge 30, e salvare 30 sopra di
//     lui non lo riscrive (30 = 30, nessun cambio): resta rovinato e si legge ancora 30.

// CampoGiorniCestino è il nome del campo (trash[retention_days]) e quello scritto nell'audit fra i cambiati.
const CampoGiorniCestino = "retention_days"

// MsgGiorniCestinoFuori è il messaggio di validate_number di Trash.Config.changeset/2.
const MsgGiorniCestinoFuori = "deve essere fra 1 e 365 giorni"

// azioneCestinoConfigurato è la riga d'audit di ogni salvataggio accettato.
const azioneCestinoConfigurato = "trash.configured"

// ValoreGiorniCestino è il campo come arriva dal modulo: Mandato dice se c'è; Testo se è un testo (non una lista o
// una mappa, che il cast di :integer rifiuta).
type ValoreGiorniCestino struct {
	Mandato, Testo bool
	Valore         string
}

// reInteroCestino è il cast di :integer di Ecto (Integer.parse/1 preso per intero): un segno facoltativo e solo cifre.
var reInteroCestino = regexp.MustCompile(`\A[+-]?[0-9]+\z`)

// giorniDalModulo è cast/3 più le validazioni: i giorni o il messaggio del rifiuto.
func giorniDalModulo(v ValoreGiorniCestino) (int64, string) {
	if !v.Testo {
		return 0, MsgNonValido
	}
	// Ecto.Type.empty_trimmed_string?/1: vuoto o di soli spazi è nil, e validate_required lo rifiuta.
	if strings.TrimFunc(v.Valore, unicode.IsSpace) == "" {
		return 0, MsgObbligatorio
	}
	if !reInteroCestino.MatchString(v.Valore) {
		return 0, MsgNonValido
	}
	n, _ := new(big.Int).SetString(v.Valore, 10) // la regex garantisce un intero, anche oltre i 64 bit
	if n.Cmp(big.NewInt(GiorniCestinoMin)) < 0 || n.Cmp(big.NewInt(GiorniCestinoMax)) > 0 {
		return 0, MsgGiorniCestinoFuori
	}
	return n.Int64(), ""
}

// SalvaGiorniCestino è Trash.Config.put/2. Il rifiuto è il messaggio da mettere sotto il campo ("" se accettato);
// un guasto è un errore. Né il rifiuto né il guasto scrivono qualcosa.
func (b *Buste) SalvaGiorniCestino(ctx context.Context, v ValoreGiorniCestino, c audit.Contesto) (string, error) {
	attuali, err := b.GiorniCestino(ctx)
	if err != nil {
		return "", err
	}
	nuovi := attuali
	if v.Mandato {
		n, rifiuto := giorniDalModulo(v)
		if rifiuto != "" {
			return rifiuto, nil
		}
		nuovi = n
	}
	cambiati := []string{}
	if nuovi != attuali {
		cambiati = append(cambiati, CampoGiorniCestino)
	}
	tx, err := b.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	if len(cambiati) > 0 {
		_, ora := b.adesso()
		if _, err := tx.ExecContext(ctx, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)
			ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore, aggiornata_il = excluded.aggiornata_il`,
			ChiaveGiorniCestino, fmt.Sprint(nuovi), ora); err != nil {
			return "", err
		}
	}
	if err := b.reg.Scrivi(ctx, tx, c, azioneCestinoConfigurato, "trash", "config", "ok", map[string]any{"changed": cambiati}); err != nil {
		return "", err
	}
	if err := b.provaPrimaDelCommit(tx); err != nil {
		return "", err
	}
	return "", tx.Commit()
}
