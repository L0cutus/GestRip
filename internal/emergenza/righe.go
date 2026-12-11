package emergenza

import (
	"context"
	"database/sql"
	"errors"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// La riga libera e la numerazione (slice 182, EME-05, EME-07, EME-11, EME-22 in parte), come create_entry/5 e
// @insert_entry dello standalone a go-baseline:
//   - una sola istruzione INSERT … SELECT: il numero è il massimo dell'anno più uno, calcolato dentro la scrittura;
//     l'anno è quello di Roma al momento della scrittura (AnnoDocumento, come Clock.today(now).year); HAVING EXISTS
//     scrive solo se l'evento è ancora aperto (HAVING e non WHERE: l'aggregato dà sempre la sua riga). La transazione è
//     IMMEDIATE (la connessione di scrittura), quindi nessun altro scrittore sta fra il MAX e l'INSERT;
//   - il giro di addebito lo conta la stessa INSERT come lo standalone (gli addebiti stornati della busta, attraverso il
//     collegamento storno → riga); una riga libera non ha busta e il conto è 0. La busta arriva con la 183 (busta.go);
//   - se non scrive niente, il perché si legge dopo la transazione: ErrNonAperto se l'evento c'è, ErrEventoNonTrovato se
//     no (lo standalone dà :not_open per tutti e due; la sua pagina di un evento che non c'è dice «non trovato»). Un
//     rifiuto non consuma numeri; un errore dell'istruzione è ErrRigaNonRegistrata (write_refused), dalla 183
//     ErrGiaInRegistro se è il doppione dell'addebito vivo della busta (insert_failure/1, busta.go);
//   - emergency.entry_create nella stessa transazione, con evento, anno, numero, lordo, aliquota, pagamento e busta:
//     mai il cliente né la descrizione. Se la riga d'audit non si scrive, niente (lo standalone solleva: un errore).

// AzioneRiga è l'azione del registro delle azioni di una riga scritta.
const (
	AzioneRiga  = "emergency.entry_create"
	risorsaRiga = "emergency_entry"
)

var (
	// ErrNonAperto è {:error, :not_open} di un evento che c'è ma è chiuso: niente scritto.
	ErrNonAperto = errors.New("emergenza: l'evento è chiuso")
	// ErrRigaNonRegistrata è {:error, :write_refused}: l'istruzione di scrittura ha dato un errore, niente scritto.
	ErrRigaNonRegistrata = errors.New("emergenza: riga non registrata")
)

// RigaScritta è una riga appena scritta: l'id, l'anno e il numero che le ha dato l'istruzione.
type RigaScritta struct {
	ID, Numero int64
	Anno       int
}

// istruzioneRiga è @insert_entry con i nomi del Go.
const istruzioneRiga = `INSERT INTO righe_emergenza
  (evento_emergenza_id, anno_documento, numero, descrizione, lordo_centesimi,
   aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, nome_cliente,
   busta_id, attore, creato_il, giro_addebito)
SELECT ?, ?, COALESCE(MAX(numero), 0) + 1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
       (SELECT COUNT(*) FROM righe_emergenza AS fatto
        JOIN righe_emergenza AS annullo ON annullo.storno_di_id = fatto.id
        WHERE fatto.busta_id = ? AND fatto.storno_di_id IS NULL)
FROM righe_emergenza
WHERE anno_documento = ?
HAVING EXISTS (SELECT 1 FROM eventi_emergenza WHERE id = ? AND chiuso_il IS NULL)
RETURNING id, numero`

// Registra è create_entry/5 di una riga libera (nessuna busta) su una riga già letta dal modulo (LeggiRiga): busta,
// numero, anno, evento, autore, imponibile e IVA non vengono mai dal modulo.
func (r *Registro) Registra(ctx context.Context, evento int64, riga Riga, c audit.Contesto) (RigaScritta, error) {
	return r.registraCon(ctx, evento, riga, nil, c)
}

// registraCon è Registra con la busta legata (nil: riga libera); dalla 183 anche RegistraBusta (busta.go).
func (r *Registro) registraCon(ctx context.Context, evento int64, riga Riga, busta *int64, c audit.Contesto) (RigaScritta, error) {
	s, scritta, err := r.registra(ctx, evento, riga, busta, c)
	if err != nil || scritta {
		return s, err
	}
	var x int64
	switch err := r.d.Lettura.QueryRowContext(ctx, `SELECT id FROM eventi_emergenza WHERE id = ?`, evento).Scan(&x); {
	case errors.Is(err, sql.ErrNoRows):
		return RigaScritta{}, ErrEventoNonTrovato
	case err != nil:
		return RigaScritta{}, err
	}
	return RigaScritta{}, ErrNonAperto
}

// registra fa la transazione; il falso senza errore è l'evento non aperto (niente scritto).
func (r *Registro) registra(ctx context.Context, evento int64, riga Riga, busta *int64, c audit.Contesto) (RigaScritta, bool, error) {
	adesso := r.o.Adesso()
	anno := AnnoDocumento(adesso)
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return RigaScritta{}, false, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	s := RigaScritta{Anno: anno}
	err = tx.QueryRowContext(ctx, istruzioneRiga, evento, anno, riga.Descrizione, riga.Lordo, riga.Aliquota, riga.Imponibile,
		riga.IVA, riga.Pagamento, riga.Cliente, busta, attore(c), adesso.UTC().Format(db.FormatoIstante), busta, anno,
		evento).Scan(&s.ID, &s.Numero)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return RigaScritta{}, false, nil
	case err != nil:
		return RigaScritta{}, false, erroreRiga(err) // il doppione della busta (ErrGiaInRegistro) o write_refused
	}
	if err := r.reg.Scrivi(ctx, tx, c, AzioneRiga, risorsaRiga, s.ID, "ok", map[string]any{
		"emergency_event_id": evento, "document_year": anno, "number": s.Numero, "gross_cents": riga.Lordo,
		"vat_rate_percent": riga.Aliquota, "payment_method": riga.Pagamento, "repair_id": busta,
	}); err != nil {
		return RigaScritta{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return RigaScritta{}, false, err
	}
	return s, true, nil
}
