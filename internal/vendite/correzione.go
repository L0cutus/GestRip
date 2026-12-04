package vendite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
)

// La correzione di una vendita emessa (slice 153, VEN-14, VEN-15), come OnlineSales.revise_sale/3, current_revision/2,
// corrected_sale/2, maybe_clear_imported_price_text/3, copy_revision_photos/4 e Sale.project_revision_changeset/2 dello
// standalone a go-baseline. Una correzione AGGIUNGE una revisione e non riscrive niente di quello che c'è: la revisione
// corrente, le sue foto, il suo sigillo e il suo token restano come sono (i QR già nei pacchi continuano ad aprire la
// loro revisione, che diventa «sostituita»). Tutto in una transazione di scrittura (BEGIN IMMEDIATE, una sola
// connessione: due correzioni insieme si mettono in fila, e la seconda parte dalla revisione scritta dalla prima):
//   - la vendita fuori dal cestino (fetch_sale/2) ed emessa (require_status/2 con "issued"): ErrVenditaNonTrovata o
//     ErrNonEmessa;
//   - la revisione corrente (current_revision/2): la più alta con il sigillo; senza, ErrSenzaRevisioneCorrente;
//   - il profilo del negozio (fetch_profile/1): ErrSenzaProfilo;
//   - i dati corretti (corrected_sale/2): Sale.draft_changeset/2 (changeset della bozza, slice 150) sui campi della
//     revisione corrente (snapshot_fields/0, NON la riga della vendita, e senza le note interne, che il modulo non porta in
//     una correzione), con i soli campi del modulo che la revisione fotografa più price_euros. Un rifiuto è *BozzaRifiutata
//     come per la bozza; la data deve restare nell'anno del documento («Deve restare nell'anno del documento.», controllato
//     solo con il resto valido, come apply_action/2 prima del controllo dell'anno). Se il modulo porta price_cents e i
//     centesimi cambiano (o restano vuoti con un testo importato), il testo importato si perde
//     (maybe_clear_imported_price_text/3); con price_euros lo toglie già il changeset (cast_price_euros);
//   - la vendita prende i dati corretti (project_revision_changeset/2: tutti i campi della revisione, il testo del prezzo
//     compreso; le note interne restano), con aggiornato_il solo se qualcosa cambia (Repo.update/1 senza cambi non scrive);
//   - la revisione N+1 (revision_attrs/8) con la precedente, lo stesso documento della vendita, il profilo com'è adesso, un
//     token nuovo; i controlli di SaleRevision.create_changeset/2 (ErrRevisioneNonValida) e la catena (controllaCatena,
//     D-146: numero N+1 dopo la N sigillata della stessa vendita, campi uguali alla vendita e al profilo);
//   - le foto della revisione corrente copiate nella nuova (copy_revision_photos/4), il sigillo, sale.revised con
//     {"document": "V-AAAA-NNNN", "revision": N+1}.
// Un errore in qualunque passo annulla tutto: nessuna revisione, foto, sigillo o riga d'audit, la vendita com'era.

// Gli errori della correzione che non sono del modulo.
var (
	// ErrNonEmessa: la vendita non è (più) emessa (require_status/2, «must be issued»): una bozza o una vendita chiusa.
	ErrNonEmessa = errors.New("vendite: la vendita non è emessa")
	// ErrSenzaRevisioneCorrente: la vendita emessa non ha una revisione sigillata («has an invalid current revision»).
	ErrSenzaRevisioneCorrente = errors.New("vendite: la vendita non ha una revisione sigillata")
)

// MsgAnnoDocumento è «must stay in document year» del catalogo it dello standalone.
const MsgAnnoDocumento = "Deve restare nell'anno del documento."

// chiaviIstantanea sono i campi che una revisione fotografa (SaleRevision.snapshot_fields/0) come chiavi del modulo, con
// il testo del prezzo: quelli che una correzione può cambiare e che la vendita prende (project_revision_changeset/2).
var chiaviIstantanea = []string{"sale_on", "channel", "item_description", "serial_number", chiaveCentesimi, chiaveTesto,
	"warranty_months", "buyer_display_name", "buyer_address", "buyer_postal_code", "buyer_city", "buyer_province",
	"buyer_email", "buyer_phone", "buyer_fiscal_id"}

// revisioneCorrente è la revisione sigillata più alta di una vendita, con i suoi campi fotografati.
type revisioneCorrente struct {
	id, numero, anno int64
	s                Scheda // i campi della revisione; NoteInterne sempre nil
}

// leggiRevisioneCorrente è current_revision/2 nella transazione: la revisione con il sigillo e il numero più alto.
func leggiRevisioneCorrente(ctx context.Context, tx *sql.Tx, vendita int64) (revisioneCorrente, error) {
	var c revisioneCorrente
	s := &c.s
	err := tx.QueryRowContext(ctx, `SELECT r.id, r.numero_revisione, r.anno_documento, r.data_vendita, r.canale, r.descrizione,
		r.numero_serie, r.prezzo_centesimi, r.prezzo_testo, r.mesi_garanzia, r.acquirente_nome, r.acquirente_indirizzo,
		r.acquirente_cap, r.acquirente_citta, r.acquirente_provincia, r.acquirente_email, r.acquirente_telefono,
		r.acquirente_id_fiscale
		FROM revisioni_vendite r JOIN sigilli_revisioni_vendite g ON g.revisione_vendita_id = r.id
		WHERE r.vendita_id = ? ORDER BY r.numero_revisione DESC LIMIT 1`, vendita).Scan(&c.id, &c.numero, &c.anno,
		&s.DataVendita, &s.Canale, &s.Descrizione, &s.NumeroSerie, &s.PrezzoCentesimi, &s.PrezzoTesto, &s.MesiGaranzia,
		&s.Acquirente, &s.Indirizzo, &s.CAP, &s.Citta, &s.Provincia, &s.Email, &s.Telefono, &s.IDFiscale)
	if errors.Is(err, sql.ErrNoRows) {
		return revisioneCorrente{}, ErrSenzaRevisioneCorrente
	}
	return c, err
}

// datiCorretti è corrected_sale/2: i campi della revisione corrente con il modulo m applicato, o il rifiuto.
func datiCorretti(m ModuloBozza, c revisioneCorrente) (Scheda, error) {
	// take_known(attrs, [:price_euros | snapshot_fields]): le note interne non entrano (price_text non è nel cast).
	modulo := ModuloBozza{}
	for k, x := range m {
		if k != "internal_notes" {
			modulo[k] = x
		}
	}
	base := datiDellaScheda(c.s)
	cambi, rif := changeset(modulo, base)
	if rif != nil {
		return Scheda{}, rif
	}
	valore := func(k string) *string {
		if x, cambiato := cambi[k]; cambiato {
			return x
		}
		return base[k]
	}
	data := valore("sale_on") // obbligatoria: il changeset valido la ha
	if anno, err := annoDellaData(*data); err != nil || anno != c.anno {
		return Scheda{}, rifiuto(modulo, base, cambi, map[string][]string{"sale_on": {MsgAnnoDocumento}})
	}
	testo := valore(chiaveTesto)
	// maybe_clear_imported_price_text/3: Map.has_key? sul modulo com'è arrivato.
	if _, portato := m[chiaveCentesimi]; portato {
		cent := valore(chiaveCentesimi)
		if !stessoValore(cent, base[chiaveCentesimi]) || (cent == nil && c.s.PrezzoTesto != nil) {
			testo = nil
		}
	}
	n := Scheda{NumeroSerie: valore("serial_number"), PrezzoTesto: testo, Indirizzo: valore("buyer_address"),
		CAP: valore("buyer_postal_code"), Citta: valore("buyer_city"), Provincia: valore("buyer_province"),
		Email: valore("buyer_email"), Telefono: valore("buyer_phone"), IDFiscale: valore("buyer_fiscal_id")}
	n.DataVendita, n.Canale = *data, *valore("channel")
	n.Descrizione, n.Acquirente = *valore("item_description"), *valore("buyer_display_name")
	mesi, err := strconv.ParseInt(*valore("warranty_months"), 10, 64)
	if err != nil {
		return Scheda{}, err
	}
	n.MesiGaranzia = mesi
	if x := valore(chiaveCentesimi); x != nil {
		centesimi, err := strconv.ParseInt(*x, 10, 64)
		if err != nil {
			return Scheda{}, err
		}
		n.PrezzoCentesimi = &centesimi
	}
	return n, nil
}

// proietta è project_revision_changeset/2 e Repo.update/1: la vendita id prende i campi corretti n dove sono diversi da
// quelli salvati s, con aggiornato_il; senza differenze non scrive niente. La riga presa deve essere una vendita emessa
// fuori dal cestino.
func proietta(ctx context.Context, tx *sql.Tx, id int64, s, n Scheda, adesso string) error {
	prima, dopo := datiDellaScheda(s), datiDellaScheda(n)
	var sets []string
	var args []any
	for _, k := range chiaviIstantanea {
		if !stessoValore(prima[k], dopo[k]) {
			sets, args = append(sets, colonnaDi(k)+" = ?"), append(args, valoreSQL(dopo[k]))
		}
	}
	if len(sets) == 0 {
		return nil
	}
	sets, args = append(sets, "aggiornato_il = ?"), append(args, adesso, id, StatoEmessa)
	r, err := tx.ExecContext(ctx, `UPDATE vendite SET `+strings.Join(sets, ", ")+
		` WHERE id = ? AND stato = ? AND cancellata_il IS NULL`, args...)
	if err != nil {
		return err
	}
	if k, err := r.RowsAffected(); err != nil || k != 1 {
		return errors.Join(ErrNonEmessa, err)
	}
	return nil
}

// Correggi è revise_sale/3 per la vendita emessa id con il modulo m: la revisione N+1 sigillata con un token nuovo, che
// esce solo nel risultato. ErrVenditaNonTrovata, ErrNonEmessa, ErrSenzaRevisioneCorrente, ErrSenzaProfilo,
// *BozzaRifiutata, ErrRevisioneNonValida, ErrCatenaNonValida o l'errore del database (anche la riga d'audit che non si
// scrive): in tutti i casi niente cambia.
func (v *Vendite) Correggi(ctx context.Context, id int64, m ModuloBozza, c audit.Contesto) (Emissione, error) {
	token, err := nuovoToken()
	if err != nil {
		return Emissione{}, err
	}
	adesso := v.adesso()
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return Emissione{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	stato, s, err := leggiPerScrivere(ctx, tx, id)
	if err != nil {
		return Emissione{}, err
	}
	if stato != StatoEmessa {
		return Emissione{}, ErrNonEmessa
	}
	corrente, err := leggiRevisioneCorrente(ctx, tx, id)
	if err != nil {
		return Emissione{}, err
	}
	p, err := leggiProfilo(ctx, tx)
	if err != nil {
		return Emissione{}, err
	}
	n, err := datiCorretti(m, corrente)
	if err != nil {
		return Emissione{}, err
	}
	if !revisioneValida(n, p) {
		return Emissione{}, ErrRevisioneNonValida
	}
	fine, err := AggiungiMesi(n.DataVendita, int(n.MesiGaranzia))
	if err != nil {
		return Emissione{}, err
	}
	scade, err := AggiungiMesi(fine, mesiConservazioneToken)
	if err != nil {
		return Emissione{}, err
	}
	if err := proietta(ctx, tx, id, s, n, adesso); err != nil {
		return Emissione{}, err
	}
	// Lo stato emesso ha sempre anno e numero (CHECK della 0009): il documento resta quello della vendita.
	numeroRev := corrente.numero + 1
	rev, err := scriviRevisione(ctx, tx, id, &corrente.id, numeroRev, *s.Anno, *s.Numero, n, fine, scade, p, token, adesso)
	if err != nil {
		return Emissione{}, err
	}
	if err := controllaCatena(ctx, tx, rev); err != nil {
		return Emissione{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file,
		tipo_mime, byte, sha256, creato_il) SELECT ?, posizione, chiave, nome_file, tipo_mime, byte, sha256, ?
		FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? ORDER BY posizione`, rev, adesso, corrente.id); err != nil {
		return Emissione{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, ?)`,
		rev, adesso); err != nil {
		return Emissione{}, err
	}
	codice := CodiceDocumento(s.Anno, s.Numero)
	if err := v.reg.Scrivi(ctx, tx, c, "sale.revised", "sale", id, "ok", map[string]any{"document": codice, "revision": numeroRev}); err != nil {
		return Emissione{}, err
	}
	if err := tx.Commit(); err != nil {
		return Emissione{}, err
	}
	return Emissione{Codice: codice, Revisione: rev, Token: token}, nil
}
