package emergenza

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"modernc.org/sqlite"
)

// La scansione, la ricerca e la riga legata a una busta (slice 183, EME-08, EME-09, EME-10; D-172, D-173, D-186), come scan/4,
// prefill/1, available_repairs/0, insert_failure/1 e create_entry/5 con la busta dello standalone a go-baseline:
//   - Scansiona: il codice letto come la ricerca della home (buste.NormalizzaCodice: spazi ai bordi, «rip-» minuscolo;
//     scelta tecnica 4 del piano), poi una sola UPDATE come @scan_repair: la busta più recente con quel codice_qr esatto,
//     fuori dal cestino, senza addebito vivo, con l'evento aperto; consegnata (chiusa per il compro oro) qualunque sia lo
//     stato di partenza (domanda E: come lo standalone), data di consegna di oggi a Roma solo se vuota, conservazione
//     tenuta se la busta era già consegnata, annullata o chiusa (adesso se vuota), altrimenti adesso. Nella stessa
//     transazione la chiusura del lotto d'avviso (buste.ChiudiLottoCompleto, close_after_delivery) ed emergency.qr_scan
//     con il numero interno della busta (come le altre righe d'audit del Go), mai il cliente. La scansione non scrive la
//     riga: dà la precompilazione;
//   - D-173: se nessuna busta fuori dal cestino ha esattamente quel codice, il testo è il numero dell'etichetta scritto a
//     mano, con la regola della D-89 (buste.BustaDelNumeroScritto) fra le buste non addebitate; più buste → il rifiuto
//     della D-89 senza toccare niente, anche se una sola è dell'anno in corso (D-186, come la D-109);
//   - i rifiuti si leggono dopo il rollback, nell'ordine dello standalone: evento non aperto (ErrNonAperto; un evento che
//     non c'è è ErrEventoNonTrovato, come la 182), più buste (D-173), nessuna busta, altrimenti già in registro. Un errore
//     della UPDATE è un rifiuto letto dopo, come lo standalone (rollback(:refused)); un errore dell'audit no (lo
//     standalone solleva);
//   - Disponibili: le buste pronte o consegnate senza addebito vivo, fuori dal cestino (mai il compro oro: i suoi stati
//     sono altri), dalla più recente per id, al massimo 50. Nessuna riga d'audit;
//   - RegistraBusta: la riga della 182 con la busta; il doppione dell'addebito vivo lo rifiuta l'indice
//     righe_emergenza_un_addebito e si riconosce dalla colonna nel messaggio di SQLite (ErrGiaInRegistro).
// Il numero mostrato (descrizione «Rip. …», «🏷️ Busta», voce della ricerca) è quello dell'etichetta (D-172,
// buste.NumeroNeiTesti: «0045/26», senza etichetta il numero interno).

// AzioneScansione è l'azione del registro delle azioni di una scansione.
const AzioneScansione = "emergency.qr_scan"

// MassimoDisponibili è @available_limit: le buste che la ricerca propone.
const MassimoDisponibili = 50

var (
	// ErrQRVuoto è {:error, :blank}: il codice vuoto o di soli spazi, niente letto né scritto.
	ErrQRVuoto = errors.New("emergenza: QR non fornito")
	// ErrBustaNonTrovata è {:error, :not_found}: nessuna busta fuori dal cestino con quel codice (né quel numero).
	ErrBustaNonTrovata = errors.New("emergenza: nessuna busta per questo QR")
	// ErrGiaInRegistro è {:error, :already_registered}: la busta ha già un addebito vivo, niente scritto.
	ErrGiaInRegistro = errors.New("emergenza: busta già in registro")
)

// Precompilata è prefill/1: quello che una busta scansionata o scelta mette nel modulo della riga.
type Precompilata struct {
	Busta       int64
	Numero      string  // il numero della D-172
	Descrizione string  // «Rip. <numero> — <descrizione>», ripulita ai bordi
	Importo     *string // il prezzo finale scritto dal negozio, o i centesimi in euro; nil senza prezzo
	Cliente     string
}

// Voce è la riga della tendina della ricerca: «numero — cliente (prezzo €)», «?» senza prezzo.
func (p Precompilata) Voce() string {
	prezzo := "?"
	if p.Importo != nil {
		prezzo = *p.Importo
	}
	return p.Numero + " — " + p.Cliente + " (" + prezzo + " €)"
}

// colonneBusta sono le colonne che la precompilazione legge (alias b).
const colonneBusta = `b.id, b.numero, b.codice_qr, b.descrizione, b.nome_cliente, b.prezzo_testo, b.prezzo_centesimi`

// precompila è prefill/1 sulle colonne lette.
func precompila(id int64, numero string, qr *string, descrizione, cliente string, testo *string, centesimi *int64) Precompilata {
	codice := ""
	if qr != nil {
		codice = *qr
	}
	p := Precompilata{Busta: id, Numero: buste.NumeroNeiTesti(codice, numero), Cliente: cliente}
	p.Descrizione = ripulisci("Rip. " + p.Numero + " — " + descrizione)
	switch { // Repair.price_source/2: il testo vince, poi i centesimi (Money.euros/1 con il punto)
	case testo != nil && *testo != "":
		p.Importo = testo
	case centesimi != nil:
		e := buste.Euro(*centesimi)
		p.Importo = &e
	}
	return p
}

// addebitoVivo è la condizione «la busta alias ha un addebito non stornato» (slice 218: un addebito stornato non conta).
func addebitoVivo(alias string) string {
	return `EXISTS (SELECT 1 FROM righe_emergenza AS addebito WHERE addebito.busta_id = ` + alias + `.id AND addebito.storno_di_id IS NULL
	AND NOT EXISTS (SELECT 1 FROM righe_emergenza AS annullo WHERE annullo.storno_di_id = addebito.id))`
}

// istruzioneScansione è @scan_repair con i nomi del Go; la busta è quella trovata dal numero scritto (D-173) o, se non
// c'è, la più recente con quel codice. Le espressioni di SET leggono la riga com'era prima.
var istruzioneScansione = `UPDATE buste
SET stato = CASE WHEN compro_oro THEN 'chiusa' ELSE 'consegnata' END,
    data_consegna = COALESCE(data_consegna, ?),
    conservazione_iniziata_il = CASE
      WHEN stato IN ('consegnata', 'annullata', 'chiusa') THEN COALESCE(conservazione_iniziata_il, ?)
      ELSE ?
    END,
    aggiornato_il = ?
WHERE id = COALESCE(?, (SELECT id FROM buste WHERE codice_qr = ? AND cancellata_il IS NULL ORDER BY id DESC LIMIT 1))
  AND cancellata_il IS NULL
  AND NOT ` + addebitoVivo("buste") + `
  AND EXISTS (SELECT 1 FROM eventi_emergenza WHERE id = ? AND chiuso_il IS NULL)
RETURNING id, numero, codice_qr, descrizione, nome_cliente, prezzo_testo, prezzo_centesimi, stato, lotto_avviso_id`

// Scansiona è scan/4: la busta del codice (o del numero scritto, D-173) segnata consegnata e la sua precompilazione.
func (r *Registro) Scansiona(ctx context.Context, evento int64, codice string, c audit.Contesto) (Precompilata, error) {
	letto := buste.CodiceLetto(codice)
	codice = buste.NormalizzaCodice(codice)
	if codice == "" {
		return Precompilata{}, ErrQRVuoto
	}
	var perNumero *int64
	piu := false
	qr, err := r.haCodice(ctx, codice)
	if err != nil {
		return Precompilata{}, err
	}
	if !qr {
		id, err := buste.BustaDelNumeroScritto(ctx, r.d.Lettura, r.o, codice, r.nonAddebitata)
		switch {
		case errors.Is(err, buste.ErrPiuBuste):
			piu = true
		case err != nil:
			return Precompilata{}, err
		case id != 0:
			// Senza buste buone la D-89 dà la più recente, per il suo rifiuto; un compro oro col numero scritto non si
			// trova (D-173 (b)): si raggiunge solo dal QR.
			oro, err := r.comproOro(ctx, id)
			if err != nil {
				return Precompilata{}, err
			}
			if !oro {
				perNumero = &id
			}
		}
	}
	if !piu {
		p, ok, err := r.scansiona(ctx, evento, codice, perNumero, c)
		if err != nil || ok {
			return p, err
		}
	}
	// I rifiuti, letti a transazione finita (scan_failure/2).
	if err := r.aperto(ctx, evento); err != nil {
		return Precompilata{}, err
	}
	switch {
	case piu:
		return Precompilata{}, &buste.RifiutoPiuBuste{Codice: letto}
	case perNumero == nil && !qr:
		return Precompilata{}, ErrBustaNonTrovata
	}
	if qr { // repair_by_code/1 riletto dopo: la busta può essere finita nel cestino nel frattempo
		if qr, err = r.haCodice(ctx, codice); err != nil {
			return Precompilata{}, err
		} else if !qr {
			return Precompilata{}, ErrBustaNonTrovata
		}
	}
	return Precompilata{}, ErrGiaInRegistro
}

// comproOro dice se la busta è una scheda compro oro.
func (r *Registro) comproOro(ctx context.Context, id int64) (bool, error) {
	var n int
	err := r.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM buste WHERE id = ? AND cancellata_il IS NULL AND compro_oro`, id).Scan(&n)
	return n > 0, err
}

// haCodice dice se una busta fuori dal cestino ha esattamente quel codice (repair_by_code/1).
func (r *Registro) haCodice(ctx context.Context, codice string) (bool, error) {
	var n int
	err := r.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM buste WHERE codice_qr = ? AND cancellata_il IS NULL`, codice).Scan(&n)
	return n > 0, err
}

// nonAddebitata dice se la busta conta per il numero scritto (D-173): fuori dal cestino, non compro oro (le «aggiungibili»
// della D-89: il compro oro si raggiunge solo dal suo QR, D-173 (b) della revisione della 183) e senza un addebito vivo.
func (r *Registro) nonAddebitata(ctx context.Context, id int64) (bool, error) {
	var n int
	err := r.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM buste AS b WHERE b.id = ? AND b.cancellata_il IS NULL
		AND NOT b.compro_oro AND NOT `+addebitoVivo("b"), id).Scan(&n)
	return n > 0, err
}

// aperto è nil con l'evento aperto, ErrNonAperto se è chiuso, ErrEventoNonTrovato se non c'è.
func (r *Registro) aperto(ctx context.Context, evento int64) error {
	var chiuso *string
	switch err := r.d.Lettura.QueryRowContext(ctx, `SELECT chiuso_il FROM eventi_emergenza WHERE id = ?`, evento).Scan(&chiuso); {
	case errors.Is(err, sql.ErrNoRows):
		return ErrEventoNonTrovato
	case err != nil:
		return err
	case chiuso != nil:
		return ErrNonAperto
	}
	return nil
}

// scansiona fa la transazione; il falso senza errore è la UPDATE che non ha toccato niente (o che ha dato errore).
func (r *Registro) scansiona(ctx context.Context, evento int64, codice string, perNumero *int64, c audit.Contesto) (Precompilata, bool, error) {
	adesso := r.o.Adesso()
	ora, oggi := adesso.UTC().Format(db.FormatoIstante), clock.DataDi(adesso).String()
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return Precompilata{}, false, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	var (
		id, centesimi *int64
		numero        string
		qr, testo     *string
		descrizione   string
		cliente       string
		stato         string
		lotto         sql.NullInt64
	)
	err = tx.QueryRowContext(ctx, istruzioneScansione, oggi, ora, ora, ora, perNumero, codice, evento).
		Scan(&id, &numero, &qr, &descrizione, &cliente, &testo, &centesimi, &stato, &lotto)
	if err != nil { // nessuna riga o un errore: rollback(:refused), il perché si legge dopo
		return Precompilata{}, false, nil
	}
	// Slice 212 dello standalone: la scansione consegna, quindi può chiudere il lotto della busta come ogni consegna.
	if stato == "consegnata" && lotto.Valid {
		if err := buste.ChiudiLottoCompleto(ctx, tx, lotto.Int64, ora); err != nil {
			return Precompilata{}, false, err
		}
	}
	if err := r.reg.Scrivi(ctx, tx, c, AzioneScansione, "repair", *id, "ok", map[string]any{"bag_number": numero}); err != nil {
		return Precompilata{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Precompilata{}, false, err
	}
	return precompila(*id, numero, qr, descrizione, cliente, testo, centesimi), true, nil
}

// Disponibili è available_repairs/0: le buste che la ricerca propone, con la loro precompilazione.
func (r *Registro) Disponibili(ctx context.Context) ([]Precompilata, error) {
	rr, err := r.d.Lettura.QueryContext(ctx, `SELECT `+colonneBusta+` FROM buste AS b
		WHERE b.cancellata_il IS NULL AND b.stato IN ('pronta', 'consegnata') AND NOT `+addebitoVivo("b")+`
		ORDER BY b.id DESC LIMIT ?`, MassimoDisponibili)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	var out []Precompilata
	for rr.Next() {
		var (
			id                  int64
			numero, descr, nome string
			qr, testo           *string
			centesimi           *int64
		)
		if err := rr.Scan(&id, &numero, &qr, &descr, &nome, &testo, &centesimi); err != nil {
			return nil, err
		}
		out = append(out, precompila(id, numero, qr, descr, nome, testo, centesimi))
	}
	return out, rr.Err()
}

// RegistraBusta è create_entry/5 con la busta che il server ha già provato (una scansione o una scelta dall'elenco, nel
// Go il legame firmato della pagina): mai dal modulo. Il secondo addebito vivo è ErrGiaInRegistro, niente scritto.
func (r *Registro) RegistraBusta(ctx context.Context, evento int64, riga Riga, busta int64, c audit.Contesto) (RigaScritta, error) {
	return r.registraCon(ctx, evento, riga, &busta, c)
}

// giaInRegistro è insert_failure/1: SQLite nomina le colonne dell'indice unico rotto, mai l'indice; la colonna della
// busta è il doppione dell'addebito vivo.
func giaInRegistro(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code() == sqliteUnico && strings.Contains(se.Error(), "righe_emergenza.busta_id")
}

// erroreRiga è l'errore di un'istruzione della riga che ha dato errore: il doppione della busta o write_refused.
func erroreRiga(err error) error {
	if giaInRegistro(err) {
		return fmt.Errorf("%w: %w", ErrGiaInRegistro, err)
	}
	return fmt.Errorf("%w: %w", ErrRigaNonRegistrata, err)
}
