package buste

import (
	"context"
	"database/sql"
	"math/big"
	"strconv"
	"strings"
	"unicode"

	"github.com/L0cutus/gestrip/internal/audit"
)

// La conservazione delle foto, l'impostazione (slice 141, T4.11; RIP-S-56, ADM-15), come PhotoRetention.Config dello
// standalone a go-baseline. Qui ci sono solo la lettura e il salvataggio; la compressione e la cancellazione vere sono
// della 142 e della 143, che leggono le soglie con LeggiConservazioneFoto.
//   - get/0 (LeggiConservazioneFoto): ogni chiave assente, non un intero (Integer.parse preso per intero) o fuori da
//     1–120 vale la sua base (12 per la compressione, 24 per la cancellazione); se poi la cancellazione non è maggiore
//     della compressione valgono TUTTE E DUE le basi, 12 e 24 (valid_pair?/2);
//   - put/2 (SalvaConservazioneFoto): nella stessa transazione legge le soglie di adesso, fa il cast dei campi mandati
//     sopra di loro (un campo non mandato resta com'è), poi validate_required, validate_number (1–120) e il confronto
//     «la cancellazione deve essere maggiore della compressione», con i testi dello standalone. Un rifiuto non scrive
//     niente;
//   - write/3: scrive SEMPRE le due chiavi (Integer.to_string: «+018» diventa «18»), anche senza cambi, e SEMPRE
//     photo_retention.configured (risorsa «photo_retention», id «config») con «changed» (i campi cambiati, nell'ordine
//     compressione, cancellazione), «previous» e «accepted». Un audit rifiutato, un attore vuoto o un guasto prima del
//     commit non lasciano niente. Un valore salvato rovinato si legge con la base, e il primo salvataggio accettato lo
//     sostituisce (le chiavi si scrivono sempre).

// Le chiavi e i campi dello standalone (@compress_key, @delete_key; i campi di embedded_schema).
const (
	ChiaveMesiComprimiFoto = "photo_retention.compress_after_months"
	ChiaveMesiEliminaFoto  = "photo_retention.delete_after_months"
	CampoMesiComprimiFoto  = "compress_after_months"
	CampoMesiEliminaFoto   = "delete_after_months"
)

// Le basi e i limiti in mesi (@default_compress, @default_delete, @min_months, @max_months).
const (
	MesiComprimiFotoBase = 12
	MesiEliminaFotoBase  = 24
	MesiFotoMin          = 1
	MesiFotoMax          = 120
)

// I messaggi dei rifiuti: validate_number dal catalogo it dello standalone (errors.po) e il confronto delle soglie.
const (
	MsgMesiFotoAlmeno      = "Almeno 1."       // must be greater than or equal to %{number}
	MsgMesiFotoAlMassimo   = "Al massimo 120." // must be less than or equal to %{number}
	MsgEliminaNonMaggiore  = "deve essere maggiore della soglia di compressione"
	azioneConservazioneSet = "photo_retention.configured"
)

// ConservazioneFoto sono le due soglie in mesi, dalla chiusura della busta.
type ConservazioneFoto struct {
	ComprimiDopo, EliminaDopo int64
}

// ValoreMesiFoto è un campo come arriva dal modulo: Mandato dice se c'è; Testo se è un testo (non una lista o una
// mappa, che il cast di :integer rifiuta).
type ValoreMesiFoto struct {
	Mandato, Testo bool
	Valore         string
}

// ModuloConservazioneFoto sono i due campi di photo_retention[…].
type ModuloConservazioneFoto struct {
	Comprimi, Elimina ValoreMesiFoto
}

// ErroriConservazioneFoto sono gli errori sotto ciascun campo, nell'ordine in cui il modulo dello standalone li mostra
// (l'ultimo aggiunto per primo: per la cancellazione il confronto viene prima di validate_number).
type ErroriConservazioneFoto struct {
	Comprimi, Elimina []string
}

// Nessuno dice se il salvataggio è stato accettato.
func (e ErroriConservazioneFoto) Nessuno() bool { return len(e.Comprimi) == 0 && len(e.Elimina) == 0 }

// LeggiConservazioneFoto è PhotoRetention.Config.get/0 su q (il database di lettura, o la transazione di chi scrive):
// per la pagina, per il salvataggio e per i giri della conservazione (142, 143).
func LeggiConservazioneFoto(ctx context.Context, q lettore) (ConservazioneFoto, error) {
	c, err := mesiFotoDa(ctx, q, ChiaveMesiComprimiFoto, MesiComprimiFotoBase)
	if err != nil {
		return ConservazioneFoto{}, err
	}
	e, err := mesiFotoDa(ctx, q, ChiaveMesiEliminaFoto, MesiEliminaFotoBase)
	if err != nil {
		return ConservazioneFoto{}, err
	}
	if e <= c {
		return ConservazioneFoto{ComprimiDopo: MesiComprimiFotoBase, EliminaDopo: MesiEliminaFotoBase}, nil
	}
	return ConservazioneFoto{ComprimiDopo: c, EliminaDopo: e}, nil
}

// mesiFotoDa è integer_setting/3: strconv.ParseInt in base 10 è Integer.parse/1 preso per intero (un segno facoltativo
// e solo cifre, niente spazi né «_»); fuori formato o fuori da 1–120 vale la base.
func mesiFotoDa(ctx context.Context, q lettore, chiave string, base int64) (int64, error) {
	v, ok, err := leggiImpostazione(ctx, q, chiave)
	if err != nil || !ok {
		return base, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < MesiFotoMin || n > MesiFotoMax {
		return base, nil
	}
	return n, nil
}

// ConservazioneFoto sono le soglie di adesso.
func (b *Buste) ConservazioneFoto(ctx context.Context) (ConservazioneFoto, error) {
	return LeggiConservazioneFoto(ctx, b.d.Lettura)
}

// castMesiFoto è cast/3 di un campo più validate_required e validate_number: il valore per il confronto delle soglie
// (nil se il campo è vuoto: get_field dà nil) e gli errori. Un campo non mandato o con un cast fallito tiene il valore
// di adesso per il confronto (get_field legge il dato), come Ecto.
func castMesiFoto(v ValoreMesiFoto, attuale int64) (*big.Int, []string) {
	if !v.Mandato {
		return big.NewInt(attuale), nil
	}
	if !v.Testo {
		return big.NewInt(attuale), []string{MsgNonValido}
	}
	// Ecto.Type.empty_trimmed_string?/1: vuoto o di soli spazi è nil, e validate_required lo rifiuta.
	if strings.TrimFunc(v.Valore, unicode.IsSpace) == "" {
		return nil, []string{MsgObbligatorio}
	}
	if !reInteroCestino.MatchString(v.Valore) {
		return big.NewInt(attuale), []string{MsgNonValido}
	}
	n, _ := new(big.Int).SetString(v.Valore, 10) // la regex garantisce un intero, anche oltre i 64 bit
	switch {
	case n.Cmp(big.NewInt(MesiFotoMin)) < 0:
		return n, []string{MsgMesiFotoAlmeno}
	case n.Cmp(big.NewInt(MesiFotoMax)) > 0:
		return n, []string{MsgMesiFotoAlMassimo}
	}
	return n, nil
}

// SalvaConservazioneFoto è PhotoRetention.Config.put/2. Gli errori sono quelli da mettere sotto i campi (Nessuno se
// accettato); un guasto è un errore. Né un rifiuto né un guasto scrivono qualcosa.
func (b *Buste) SalvaConservazioneFoto(ctx context.Context, m ModuloConservazioneFoto, c audit.Contesto) (ErroriConservazioneFoto, error) {
	tx, err := b.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return ErroriConservazioneFoto{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	attuali, err := LeggiConservazioneFoto(ctx, tx)
	if err != nil {
		return ErroriConservazioneFoto{}, err
	}
	comprimi, ec := castMesiFoto(m.Comprimi, attuali.ComprimiDopo)
	elimina, ee := castMesiFoto(m.Elimina, attuali.EliminaDopo)
	// validate_delete_after_compression/1: aggiunto dopo validate_number, quindi mostrato prima di lui.
	if comprimi != nil && elimina != nil && elimina.Cmp(comprimi) <= 0 {
		ee = append([]string{MsgEliminaNonMaggiore}, ee...)
	}
	if errori := (ErroriConservazioneFoto{Comprimi: ec, Elimina: ee}); !errori.Nessuno() {
		return errori, nil
	}
	nuovi := ConservazioneFoto{ComprimiDopo: comprimi.Int64(), EliminaDopo: elimina.Int64()}
	cambiati := []string{}
	if nuovi.ComprimiDopo != attuali.ComprimiDopo {
		cambiati = append(cambiati, CampoMesiComprimiFoto)
	}
	if nuovi.EliminaDopo != attuali.EliminaDopo {
		cambiati = append(cambiati, CampoMesiEliminaFoto)
	}
	_, ora := b.adesso()
	for _, kv := range []struct {
		chiave string
		mesi   int64
	}{{ChiaveMesiComprimiFoto, nuovi.ComprimiDopo}, {ChiaveMesiEliminaFoto, nuovi.EliminaDopo}} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)
			ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore, aggiornata_il = excluded.aggiornata_il`,
			kv.chiave, strconv.FormatInt(kv.mesi, 10), ora); err != nil {
			return ErroriConservazioneFoto{}, err
		}
	}
	dati := map[string]any{"changed": cambiati, "previous": valoriConservazione(attuali), "accepted": valoriConservazione(nuovi)}
	if err := b.reg.Scrivi(ctx, tx, c, azioneConservazioneSet, "photo_retention", "config", "ok", dati); err != nil {
		return ErroriConservazioneFoto{}, err
	}
	if err := b.provaPrimaDelCommit(tx); err != nil {
		return ErroriConservazioneFoto{}, err
	}
	return ErroriConservazioneFoto{}, tx.Commit()
}

// valoriConservazione è values/1 dello standalone.
func valoriConservazione(p ConservazioneFoto) map[string]int64 {
	return map[string]int64{CampoMesiComprimiFoto: p.ComprimiDopo, CampoMesiEliminaFoto: p.EliminaDopo}
}

// Il tipo della transazione deve poter leggere come il database: LeggiConservazioneFoto la usa dentro il salvataggio.
var _ lettore = (*sql.Tx)(nil)
