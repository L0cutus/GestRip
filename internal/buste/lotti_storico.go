package buste

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// Lo storico dei lotti inviati, il dettaglio e il reinvio (slice 093, ORE-11, ORE-12, ORE-13), come
// ReadyLots.list_sent_lots/0, fetch_sent_lot/1, resend_message/1 e record_resend/4 dello standalone (ready_lots.ex,
// go-baseline). Nessun controllo di ruolo (titolare e dipendente).
//
// Un lotto entra nello storico quando parte e non ne esce: nessuna eliminazione (lo standalone non ha la
// /storico/<id>/elimina del Flask, scelta voluta). Il reinvio è dello standalone (slice 104, il Flask non lo aveva):
// testo nuovo e, solo nel Go (slice 198, D-189), anche un link nuovo: lo standalone rimanda lo stesso. Prepararlo non
// scrive niente; la registrazione (il tocco su «Apri WhatsApp» o «👥 Scegli contatto») mette l'impronta del codice
// nuovo al posto di quella di prima, con l'istante del reinvio da cui contano i 90 giorni, e scrive una riga WhatsApp
// «accepted» all'oreficeria, senza busta, e ready_lot.resent, in una transazione che rilegge il lotto; non tocca gli
// avvisi delle buste né la data del primo invio. Il «una volta per messaggio preparato» è della pagina (web/lotti_storico.go), come nello standalone è del socket.

// I rifiuti dello storico e del reinvio, con i testi di ReadyHistoryLive e ReadyLots.refusal_message/1
// (:lot_completed, :no_members_left). Il lotto non reinviabile è ErrLottoNonDisponibile (:lot_unavailable).
const (
	ErrLottoNonNelloStorico Rifiuto = "Lotto non trovato nello storico."
	ErrLottoCompletato      Rifiuto = "Tutte le buste del lotto sono state ritirate."
	ErrNienteDaReinviare    Rifiuto = "Nessuna busta del lotto è ancora di questa oreficeria: niente da reinviare."
)

// maxStoricoLotti è il limit: 100 di list_sent_lots/0.
const maxStoricoLotti = 100

// LottoStorico è una riga dello storico: Buste sono le buste fuori dal cestino, DaRitirare quelle non consegnate.
type LottoStorico struct {
	LottoAvviso
	Buste      int
	DaRitirare int
}

// ReinvioLotto è resend_message/1: il testo del lotto composto di nuovo con un link nuovo (D-189), il numero WhatsApp
// dell'oreficeria ("": il contatto si sceglie sul telefono) e le buste che il link mostra. codice è il codice del link
// nuovo, che vale solo quando il reinvio si registra (RegistraReinvio): fino ad allora vale ancora quello di prima.
type ReinvioLotto struct {
	Lotto     LottoAvviso
	Messaggio string
	Numero    string
	Buste     int
	codice    string
}

// Reinviabile è resendable?/1 della pagina: inviato, non completato e con il link non spento, né dall'import né dal
// titolare (D-189). Un link solo scaduto si reinvia: il reinvio ne manda uno nuovo, che vale altri 90 giorni.
func (l LottoAvviso) Reinviabile() bool {
	return l.Inviato != nil && l.Chiuso == nil && !l.AccessoSpento && l.LinkSpento == nil
}

// colonneLotto sono le colonne di LottoAvviso, sul lotto l con la sua oreficeria o: mai il codice, che il lotto non ha
// (D-189). L'ultimo invio del codice è il reinvio, o il primo invio se non c'è.
const colonneLotto = `l.id, l.oreficeria_id, o.nome, coalesce(o.telefono, ''), l.creato_il, l.inviato_il, l.chiuso_il,
	l.accesso_pubblico_spento_il IS NOT NULL, coalesce(l.link_inviato_il, l.inviato_il), l.link_spento_il`

// scandisciLotto legge le colonneLotto (più le altre in dopo).
func scandisciLotto(s interface{ Scan(...any) error }, dopo ...any) (LottoAvviso, error) {
	var l LottoAvviso
	var aperto string
	var inviato, chiuso, link, spento *string
	err := s.Scan(append([]any{&l.ID, &l.OreficeriaID, &l.Oreficeria, &l.Telefono, &aperto, &inviato, &chiuso, &l.AccessoSpento,
		&link, &spento}, dopo...)...)
	if err != nil {
		return l, err
	}
	if l.Aperto, err = time.Parse(db.FormatoIstante, aperto); err != nil {
		return l, err
	}
	for _, x := range []struct {
		da *string
		a  **time.Time
	}{{inviato, &l.Inviato}, {chiuso, &l.Chiuso}, {link, &l.LinkInviato}, {spento, &l.LinkSpento}} {
		if x.da == nil {
			continue
		}
		t, err := time.Parse(db.FormatoIstante, *x.da)
		if err != nil {
			return l, err
		}
		*x.a = &t
	}
	return l, nil
}

// StoricoLotti è list_sent_lots/0: gli ultimi 100 lotti inviati (anche chiusi; mai un aperto), dal più recente per
// id, con l'oreficeria, le buste fuori dal cestino e quelle non consegnate.
func (b *Buste) StoricoLotti(ctx context.Context) ([]LottoStorico, error) {
	rr, err := b.d.Lettura.QueryContext(ctx, `SELECT `+colonneLotto+`,
		(SELECT count(*) FROM buste x WHERE x.lotto_avviso_id = l.id AND x.cancellata_il IS NULL),
		(SELECT count(*) FROM buste x WHERE x.lotto_avviso_id = l.id AND x.cancellata_il IS NULL AND x.stato != 'consegnata')
		FROM lotti_avviso l JOIN oreficerie o ON o.id = l.oreficeria_id
		WHERE l.inviato_il IS NOT NULL ORDER BY l.id DESC LIMIT `+strconv.Itoa(maxStoricoLotti))
	if err != nil {
		return nil, err
	}
	defer rr.Close()
	var out []LottoStorico
	for rr.Next() {
		var x LottoStorico
		if x.LottoAvviso, err = scandisciLotto(rr, &x.Buste, &x.DaRitirare); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rr.Err()
}

// LottoDelloStorico è fetch_sent_lot/1: il lotto inviato (anche chiuso o con il link spento all'importazione);
// ErrLottoNonNelloStorico per un lotto aperto o che non c'è.
func (b *Buste) LottoDelloStorico(ctx context.Context, id int64) (LottoAvviso, error) {
	l, err := scandisciLotto(b.d.Lettura.QueryRowContext(ctx, `SELECT `+colonneLotto+`
		FROM lotti_avviso l JOIN oreficerie o ON o.id = l.oreficeria_id WHERE l.id = ? AND l.inviato_il IS NOT NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return LottoAvviso{}, ErrLottoNonNelloStorico
	}
	return l, err
}

// lottoReinviabile è resendable_lot/2: il lotto inviato, non chiuso e con il link non spento (dall'import o dal
// titolare, D-189; scaduto sì); ErrLottoNonDisponibile altrimenti (anche per un id non positivo, Id.positive/1).
func lottoReinviabile(ctx context.Context, q interroga, id int64) (LottoAvviso, error) {
	if id <= 0 {
		return LottoAvviso{}, ErrLottoNonDisponibile
	}
	l, err := scandisciLotto(q.QueryRowContext(ctx, `SELECT `+colonneLotto+`
		FROM lotti_avviso l JOIN oreficerie o ON o.id = l.oreficeria_id
		WHERE l.id = ? AND l.inviato_il IS NOT NULL AND l.chiuso_il IS NULL AND l.accesso_pubblico_spento_il IS NULL
		AND l.link_spento_il IS NULL`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return LottoAvviso{}, ErrLottoNonDisponibile
	}
	return l, err
}

// busteDaReinviare è resend_members/1: se nessuna busta del lotto fuori dal cestino è ancora da consegnare (comprese
// quelle passate a un'altra oreficeria, la prova di close_if_complete/1; anche nessuna busta) ErrLottoCompletato; poi
// le buste che il link mostra (public_members/1: dell'oreficeria del lotto, fuori dal cestino), nessuna
// ErrNienteDaReinviare. Dà quante.
func busteDaReinviare(ctx context.Context, q interroga, l LottoAvviso) (int, error) {
	var daRitirare, pubbliche int
	err := q.QueryRowContext(ctx, `SELECT
		(SELECT count(*) FROM buste WHERE lotto_avviso_id = ?1 AND cancellata_il IS NULL AND stato != 'consegnata'),
		(SELECT count(*) FROM buste WHERE lotto_avviso_id = ?1 AND oreficeria_id = ?2 AND cancellata_il IS NULL)`, l.ID, l.OreficeriaID).
		Scan(&daRitirare, &pubbliche)
	switch {
	case err != nil:
		return 0, err
	case daRitirare == 0:
		return 0, ErrLottoCompletato
	case pubbliche == 0:
		return 0, ErrNienteDaReinviare
	}
	return pubbliche, nil
}

// testoDelLotto è batch_message/2: il testo wa_oreficeria_lotto del lotto con n buste e il link indirizzo pubblico +
// /lotto/<codice>. Senza indirizzo pubblico ({link} come segnaposto) un testo con il link è ErrSenzaIndirizzoPubblico
// (D-46 estesa), un testo non valido ErrModelloLotto (nessun ripiego sul predefinito). Dà anche il link e se è il
// solo segnaposto.
func (b *Buste) testoDelLotto(ctx context.Context, l LottoAvviso, codice string, n int, base string) (testo, link string, segnaposto bool, err error) {
	link, segnaposto = base+"/lotto/"+codice, base == ""
	valoreLink := link
	if segnaposto {
		valoreLink = segnapostoLink
	}
	p, err := b.leggiProfiloAvviso(ctx)
	if err != nil {
		return "", "", false, err
	}
	testo, modello, err := b.componiFamiglia(ctx, FamOreficeriaLotto, map[string]string{"oref_nome": l.Oreficeria,
		"n_buste": strconv.Itoa(n), "link": valoreLink, "negozio": p.negozio()})
	switch {
	case err != nil:
		return "", "", false, err
	case modello != nil:
		return "", "", false, ErrModelloLotto{*modello}
	case segnaposto && strings.Contains(testo, segnapostoLink):
		return "", "", false, ErrSenzaIndirizzoPubblico
	}
	return testo, link, segnaposto, nil
}

// PreparaReinvio è resend_message/1 («Prepara di nuovo il messaggio»): base è indirizzo_pubblico. Non scrive niente:
// il testo porta il link con un codice nuovo (D-189), che vale solo quando il reinvio si registra. Rifiuti, in
// quest'ordine: ErrLottoNonDisponibile, ErrLottoCompletato, ErrNienteDaReinviare, ErrModelloLotto,
// ErrSenzaIndirizzoPubblico.
func (b *Buste) PreparaReinvio(ctx context.Context, id int64, base string) (ReinvioLotto, error) {
	l, err := lottoReinviabile(ctx, b.d.Lettura, id)
	if err != nil {
		return ReinvioLotto{}, err
	}
	n, err := busteDaReinviare(ctx, b.d.Lettura, l)
	if err != nil {
		return ReinvioLotto{}, err
	}
	codice, _ := b.codiceLotto()
	testo, _, _, err := b.testoDelLotto(ctx, l, codice, n, base)
	if err != nil {
		return ReinvioLotto{}, err
	}
	return ReinvioLotto{Lotto: l, Messaggio: testo, Numero: NumeroWhatsApp(l.Telefono), Buste: n, codice: codice}, nil
}

// errReinvioSenzaCodice è un reinvio che non viene da PreparaReinvio: niente si scrive.
var errReinvioSenzaCodice = errors.New("buste: reinvio del lotto senza il codice preparato")

// RegistraReinvio è record_resend/4 (il tocco): in una transazione di scrittura rilegge il lotto (gli stessi rifiuti
// di PreparaReinvio prima del testo), mette il codice nuovo preparato al posto di quello di prima (D-189: il link
// mandato prima smette di valere e quello nuovo vale 90 giorni da adesso), scrive la riga WhatsApp «accepted»
// all'oreficeria senza busta con il testo preparato e il suo numero, o «contatto scelto» con scelto (il tocco su «👥
// Scegli contatto») o senza un numero, outgoing.handed_off e ready_lot.resent con le buste e la riga. Dà l'id della
// riga. x è quello che PreparaReinvio ha dato per questo lotto.
func (b *Buste) RegistraReinvio(ctx context.Context, id int64, x ReinvioLotto, scelto bool, c audit.Contesto) (int64, error) {
	if x.codice == "" {
		return 0, errReinvioSenzaCodice
	}
	var mid int64
	err := b.inTx(ctx, func(tx *sql.Tx, ora string) error {
		l, err := lottoReinviabile(ctx, tx, id)
		if err != nil {
			return err
		}
		n, err := busteDaReinviare(ctx, tx, l)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE lotti_avviso SET hash_token = ?1, link_inviato_il = ?2, aggiornato_il = ?2 WHERE id = ?3`,
			db.ImprontaEsadecimale(x.codice), ora, l.ID); err != nil {
			return err
		}
		indirizzo := NumeroWhatsApp(l.Telefono)
		if scelto || indirizzo == "" {
			indirizzo = indirizzoContattoScelto
		}
		if mid, err = b.registraConsegna(ctx, tx, consegnaAMano{parte: ParteOreficeria, indirizzo: indirizzo, testo: x.Messaggio}, ora, c); err != nil {
			return err
		}
		return b.reg.Scrivi(ctx, tx, c, "ready_lot.resent", "ready_lot", l.ID, "ok", map[string]any{"bags": n, "message_id": mid})
	})
	if err != nil {
		return 0, err
	}
	return mid, nil
}

// ReinvioInVigore dice se il codice del messaggio x, già registrato, è ancora quello del lotto id, con il link acceso
// (non spento dal titolare): solo allora un secondo tocco su quel messaggio riapre WhatsApp (D-189, solo Go).
func (b *Buste) ReinvioInVigore(ctx context.Context, id int64, x ReinvioLotto) (bool, error) {
	if x.codice == "" {
		return false, nil
	}
	var n int
	err := b.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM lotti_avviso WHERE id = ? AND hash_token = ? AND link_spento_il IS NULL`,
		id, db.ImprontaEsadecimale(x.codice)).Scan(&n)
	return n == 1, err
}

// SpegniLinkLotto è «Spegni il link» del titolare (slice 198, D-189, solo Go): il link del lotto inviato, non chiuso e
// non già spento smette di valere subito e per sempre (il lotto non si reinvia più), con ready_lot.link_disabled.
// ErrLottoNonDisponibile per un lotto che non c'è, non inviato, chiuso o già spento. Il ruolo lo controlla la pagina.
func (b *Buste) SpegniLinkLotto(ctx context.Context, id int64, c audit.Contesto) error {
	return b.inTx(ctx, func(tx *sql.Tx, ora string) error {
		l, err := lottoReinviabile(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE lotti_avviso SET link_spento_il = ?1, aggiornato_il = ?1 WHERE id = ?2`, ora, l.ID); err != nil {
			return err
		}
		return b.reg.Scrivi(ctx, tx, c, "ready_lot.link_disabled", "ready_lot", l.ID, "ok", nil)
	})
}
