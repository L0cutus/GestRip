package vendite

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/rivo/uniseg"
)

// L'emissione di una bozza (slice 152, VEN-11, VEN-12, VEN-13), come OnlineSales.issue_sale/3, next_document_number/2,
// revision_attrs/8, copy_draft_photos/4, add_months/2, generate_token/0 e hash_token/1 dello standalone a go-baseline, e il
// trigger sale_revisions_validate_chain (migrazione 20260918150000, con price_text) portato nel codice (scelta tecnica 2
// del piano T4.12). Tutto in una transazione di scrittura (BEGIN IMMEDIATE, una sola connessione: due emissioni non si
// sovrappongono mai):
//   - la vendita fuori dal cestino (fetch_sale/2 con il filtro di prepare_query/3) e in bozza (require_status/2);
//   - il profilo del negozio (fetch_profile/1): senza, ErrSenzaProfilo prima di toccare il contatore;
//   - il numero (next_document_number/2): INSERT … ON CONFLICT(anno) DO UPDATE SET ultimo_numero = ultimo_numero + 1
//     RETURNING, per l'anno della **data di vendita** (non quello di oggi). Il contatore sta nella stessa transazione:
//     un'emissione che fallisce dopo (audit, catena, revisione, foto, sigillo) lo rimette com'era, quindi il numero non si
//     consuma;
//   - la vendita «issued» con anno, numero e ora di emissione (issue_changeset/2), solo se è ancora una bozza fuori dal
//     cestino (la riga presa deve essere una);
//   - la revisione 1 (revision_attrs/8): i campi della vendita come sono nella transazione, inizio garanzia = data di
//     vendita, fine = data + mesi (add_months/2: il giorno che non c'è diventa l'ultimo del mese), i dati del venditore dal
//     profilo com'è adesso, l'impronta SHA-256 del token (mai il token), la scadenza del link = fine garanzia + 24 mesi alle
//     23:59:59.999999 UTC;
//   - il controllo della catena (controllaCatena): la revisione scritta deve coincidere campo per campo con la vendita
//     emessa e con il profilo, e seguire la precedente sigillata (per la 1: nessuna precedente), come il trigger dello
//     standalone. Nel Go non è un trigger: l'import scrive revisioni storiche con un profilo vecchio, di vendite poi chiuse
//     o corrette, e i sigilli dopo le revisioni (tabella per tabella), quindi il trigger rifiuterebbe l'import;
//   - le foto della bozza copiate nella revisione (copy_draft_photos/4: stesse posizioni, chiavi, nomi, tipi, byte e
//     impronte; le righe della bozza restano), poi il sigillo, poi sale.issued con {"document": "V-AAAA-NNNN",
//     "revision": 1}.
// Il token in chiaro (32 byte casuali in base64url senza riempimento: 43 caratteri) esce solo nel risultato: mai nel
// database, nel registro dell'applicazione, nell'audit o in un errore.

// Gli errori dell'emissione che non sono del database.
var (
	// ErrSenzaProfilo: il profilo del negozio non c'è (:shop_profile_missing).
	ErrSenzaProfilo = errors.New("vendite: profilo del negozio mancante")
	// ErrCatenaNonValida: la revisione scritta non coincide con la vendita, con il profilo o con la precedente (il RAISE del
	// trigger sale_revisions_validate_chain).
	ErrCatenaNonValida = errors.New("vendite: catena delle revisioni non valida")
	// ErrRevisioneNonValida: i dati della revisione non passano SaleRevision.create_changeset/2 (lunghezze e condizioni di
	// garanzia): possibile solo con dati importati o un profilo scritto fuori dalla pagina.
	ErrRevisioneNonValida = errors.New("vendite: dati della revisione non validi")
)

const (
	// byteToken sono i byte casuali del token (@token_bytes).
	byteToken = 32
	// mesiConservazioneToken sono i mesi dopo la fine della garanzia in cui il link vale ancora (revision_attrs/8).
	mesiConservazioneToken = 24
	// oraScadenzaToken è l'ora del giorno di scadenza del link (~T[23:59:59.999999], in UTC).
	oraScadenzaToken = "T23:59:59.999999Z"
)

// Emissione è il risultato di una bozza emessa.
type Emissione struct {
	Codice    string // V-AAAA-NNNN
	Revisione int64  // l'id della revisione 1
	// Token è il token in chiaro del link pubblico: si mostra una volta e non si conserva.
	Token string
}

// String non mostra mai il token.
func (e Emissione) String() string {
	return "emissione " + e.Codice + " revisione " + strconv.FormatInt(e.Revisione, 10)
}

// GoString non mostra mai il token (%#v).
func (e Emissione) GoString() string { return e.String() }

// nuovoToken è generate_token/0: 32 byte casuali in base64url senza riempimento.
func nuovoToken() (string, error) {
	b := make([]byte, byteToken)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// ImprontaToken è hash_token/1: lo SHA-256 del testo del token (non dei byte casuali).
func ImprontaToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// giorniNelMese sono i giorni del mese (1–12) dell'anno, nel calendario gregoriano prolettico (Calendar.ISO).
func giorniNelMese(anno, mese int) int {
	return time.Date(anno, time.Month(mese)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// AggiungiMesi è add_months/2 su una data AAAA-MM-GG: il mese di arrivo con lo stesso giorno, o l'ultimo del mese se quel
// giorno non c'è (31/01 + 1 mese = 28 o 29/02). Mesi negativi o una data che non si legge sono un errore.
func AggiungiMesi(data string, mesi int) (string, error) {
	t, err := time.Parse(time.DateOnly, data)
	if err != nil || mesi < 0 {
		return "", fmt.Errorf("vendite: data %q o mesi %d non validi", data, mesi)
	}
	indice := t.Year()*12 + int(t.Month()) - 1 + mesi
	anno, mese := indice/12, indice%12+1
	giorno := min(t.Day(), giorniNelMese(anno, mese))
	return fmt.Sprintf("%04d-%02d-%02d", anno, mese, giorno), nil
}

// annoDellaData è sale_on.year: l'anno di una data AAAA-MM-GG (lo schema la vuole fra 0001-01-01 e 9987-12-31).
func annoDellaData(data string) (int64, error) {
	t, err := time.Parse(time.DateOnly, data)
	if err != nil {
		return 0, fmt.Errorf("vendite: data di vendita %q non valida", data)
	}
	return int64(t.Year()), nil
}

// profilo sono i campi del profilo del negozio che la revisione fotografa (revision_attrs/8).
type profilo struct {
	nome                                        string
	ragioneSociale, indirizzo, cap, citta, prov *string
	email, emailVendite, telefono, partitaIVA   *string
	condizioni                                  string
}

// leggiProfilo è fetch_profile/1 nella transazione: ErrSenzaProfilo senza la riga.
func leggiProfilo(ctx context.Context, tx *sql.Tx) (profilo, error) {
	var p profilo
	err := tx.QueryRowContext(ctx, `SELECT nome, ragione_sociale, indirizzo, cap, citta, provincia, email, email_vendite, telefono,
		partita_iva, condizioni_garanzia FROM profilo_negozio WHERE ambito = 'default'`).Scan(&p.nome, &p.ragioneSociale,
		&p.indirizzo, &p.cap, &p.citta, &p.prov, &p.email, &p.emailVendite, &p.telefono, &p.partitaIVA, &p.condizioni)
	if errors.Is(err, sql.ErrNoRows) {
		return profilo{}, ErrSenzaProfilo
	}
	return p, err
}

// prossimoNumero è next_document_number/2: il numero dopo l'ultimo dell'anno (1 per un anno nuovo), nella transazione.
func prossimoNumero(ctx context.Context, tx *sql.Tx, anno int64) (int64, error) {
	var n int64
	err := tx.QueryRowContext(ctx, `INSERT INTO sequenze_documenti_cortesia (anno, ultimo_numero) VALUES (?, 1)
		ON CONFLICT (anno) DO UPDATE SET ultimo_numero = ultimo_numero + 1 RETURNING ultimo_numero`, anno).Scan(&n)
	return n, err
}

// revisioneValida sono le regole di SaleRevision.create_changeset/2 che lo schema non ha già: validate_required su
// articolo, acquirente, nome del negozio e condizioni di garanzia (Ecto fa nil un testo vuoto o di soli spazi, quindi
// «non vuoto dopo il trim»), le lunghezze in grafemi e le condizioni di almeno un carattere; le altre (canale, mesi,
// numeri, date) sono CHECK della 0009.
func revisioneValida(s Scheda, p profilo) bool {
	for _, x := range []string{s.Descrizione, s.Acquirente, p.nome, p.condizioni} {
		if strings.TrimSpace(x) == "" {
			return false
		}
	}
	return uniseg.GraphemeClusterCount(s.Descrizione) <= 2000 && uniseg.GraphemeClusterCount(s.Acquirente) <= 255 &&
		uniseg.GraphemeClusterCount(p.nome) <= 255
}

// Emetti è issue_sale/2 per la bozza id: la emette con il suo numero, la revisione 1 sigillata e il token del link.
// ErrVenditaNonTrovata (non c'è o è nel cestino), ErrNonInBozza, ErrSenzaProfilo, ErrRevisioneNonValida,
// ErrCatenaNonValida o l'errore del database (anche la riga d'audit che non si scrive): in tutti i casi niente cambia e il
// numero non si consuma.
func (v *Vendite) Emetti(ctx context.Context, id int64, c audit.Contesto) (Emissione, error) {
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
	if stato != StatoBozza {
		return Emissione{}, ErrNonInBozza
	}
	p, err := leggiProfilo(ctx, tx)
	if err != nil {
		return Emissione{}, err
	}
	if !revisioneValida(s, p) {
		return Emissione{}, ErrRevisioneNonValida
	}
	anno, err := annoDellaData(s.DataVendita)
	if err != nil {
		return Emissione{}, err
	}
	fine, err := AggiungiMesi(s.DataVendita, int(s.MesiGaranzia))
	if err != nil {
		return Emissione{}, err
	}
	scade, err := AggiungiMesi(fine, mesiConservazioneToken)
	if err != nil {
		return Emissione{}, err
	}
	numero, err := prossimoNumero(ctx, tx, anno)
	if err != nil {
		return Emissione{}, err
	}
	r, err := tx.ExecContext(ctx, `UPDATE vendite SET stato = ?, anno_documento = ?, numero_documento = ?, emessa_il = ?,
		aggiornato_il = ? WHERE id = ? AND stato = ? AND cancellata_il IS NULL`, StatoEmessa, anno, numero, adesso, adesso, id,
		StatoBozza)
	if err != nil {
		return Emissione{}, err
	}
	if n, err := r.RowsAffected(); err != nil || n != 1 {
		return Emissione{}, errors.Join(ErrNonInBozza, err)
	}
	rev, err := scriviRevisione(ctx, tx, id, nil, 1, anno, numero, s, fine, scade, p, token, adesso)
	if err != nil {
		return Emissione{}, err
	}
	if err := controllaCatena(ctx, tx, rev); err != nil {
		return Emissione{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file,
		tipo_mime, byte, sha256, creato_il) SELECT ?, posizione, chiave, nome_file, tipo_mime, byte, sha256, ?
		FROM foto_vendite WHERE vendita_id = ? ORDER BY posizione`, rev, adesso, id); err != nil {
		return Emissione{}, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, ?)`,
		rev, adesso); err != nil {
		return Emissione{}, err
	}
	codice := CodiceDocumento(&anno, &numero)
	if err := v.reg.Scrivi(ctx, tx, c, "sale.issued", "sale", id, "ok", map[string]any{"document": codice, "revision": 1}); err != nil {
		return Emissione{}, err
	}
	if err := tx.Commit(); err != nil {
		return Emissione{}, err
	}
	return Emissione{Codice: codice, Revisione: rev, Token: token}, nil
}

// scriviRevisione è l'INSERT di revision_attrs/8: la revisione numeroRev della vendita id (dopo la revisione precedente, nil
// per la 1) con il documento anno/numero, i campi della vendita s (snapshot_fields/0), la garanzia dalla data di vendita a
// fine, il venditore dal profilo p, l'impronta del token, la scadenza del link scade alle 23:59:59.999999Z e le ore
// adesso; dà l'id della revisione. La usano l'emissione (152) e la correzione (153).
func scriviRevisione(ctx context.Context, tx *sql.Tx, id int64, precedente *int64, numeroRev, anno, numero int64, s Scheda,
	fine, scade string, p profilo, token, adesso string) (int64, error) {
	r, err := tx.ExecContext(ctx, `INSERT INTO revisioni_vendite (vendita_id, revisione_precedente_id, numero_revisione,
		anno_documento, numero_documento, data_vendita, canale, descrizione, numero_serie, prezzo_centesimi, prezzo_testo,
		mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, acquirente_indirizzo, acquirente_cap, acquirente_citta,
		acquirente_provincia, acquirente_email, acquirente_telefono, acquirente_id_fiscale, venditore_nome,
		venditore_ragione_sociale, venditore_indirizzo, venditore_cap, venditore_citta, venditore_provincia, venditore_email,
		venditore_email_vendite, venditore_telefono, venditore_partita_iva, condizioni_garanzia, hash_token_pubblico,
		token_pubblico_scade_il, emessa_il, creato_il)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, precedente, numeroRev, anno, numero, s.DataVendita, s.Canale, s.Descrizione, s.NumeroSerie, s.PrezzoCentesimi,
		s.PrezzoTesto, s.MesiGaranzia, s.DataVendita, fine, s.Acquirente, s.Indirizzo, s.CAP, s.Citta, s.Provincia, s.Email,
		s.Telefono, s.IDFiscale, p.nome, p.ragioneSociale, p.indirizzo, p.cap, p.citta, p.prov, p.email, p.emailVendite,
		p.telefono, p.partitaIVA, p.condizioni, ImprontaToken(token), scade+oraScadenzaToken, adesso, adesso)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// queryCatena è il WHEN del trigger sale_revisions_validate_chain dello standalone (migrazione 20260918150000, con
// price_text), girato: vale 1 se la revisione rev va bene. NEW è la riga già scritta nella transazione; il profilo è
// quello di adesso e la vendita quella della stessa transazione (fuori dal cestino, come fetch_sale/2 prima di lei).
const queryCatena = `SELECT
	((r.numero_revisione = 1 AND r.revisione_precedente_id IS NULL)
	 OR (r.numero_revisione > 1 AND r.revisione_precedente_id IS NOT NULL AND EXISTS (
		SELECT 1 FROM revisioni_vendite precedente
		JOIN sigilli_revisioni_vendite sigillo ON sigillo.revisione_vendita_id = precedente.id
		WHERE precedente.id = r.revisione_precedente_id
		  AND precedente.vendita_id = r.vendita_id
		  AND precedente.numero_revisione = r.numero_revisione - 1)))
	AND r.garanzia_dal = r.data_vendita
	AND EXISTS (
		SELECT 1 FROM vendite v
		WHERE v.id = r.vendita_id
		  AND v.cancellata_il IS NULL
		  AND v.stato = 'issued'
		  AND v.anno_documento = r.anno_documento
		  AND v.numero_documento = r.numero_documento
		  AND v.data_vendita = r.data_vendita
		  AND v.canale = r.canale
		  AND v.descrizione = r.descrizione
		  AND v.numero_serie IS r.numero_serie
		  AND v.prezzo_centesimi IS r.prezzo_centesimi
		  AND v.prezzo_testo IS r.prezzo_testo
		  AND v.mesi_garanzia = r.mesi_garanzia
		  AND v.acquirente_nome = r.acquirente_nome
		  AND v.acquirente_indirizzo IS r.acquirente_indirizzo
		  AND v.acquirente_cap IS r.acquirente_cap
		  AND v.acquirente_citta IS r.acquirente_citta
		  AND v.acquirente_provincia IS r.acquirente_provincia
		  AND v.acquirente_email IS r.acquirente_email
		  AND v.acquirente_telefono IS r.acquirente_telefono
		  AND v.acquirente_id_fiscale IS r.acquirente_id_fiscale)
	AND EXISTS (
		SELECT 1 FROM profilo_negozio p
		WHERE p.ambito = 'default'
		  AND p.nome = r.venditore_nome
		  AND p.ragione_sociale IS r.venditore_ragione_sociale
		  AND p.indirizzo IS r.venditore_indirizzo
		  AND p.cap IS r.venditore_cap
		  AND p.citta IS r.venditore_citta
		  AND p.provincia IS r.venditore_provincia
		  AND p.email IS r.venditore_email
		  AND p.email_vendite IS r.venditore_email_vendite
		  AND p.telefono IS r.venditore_telefono
		  AND p.partita_iva IS r.venditore_partita_iva
		  AND p.condizioni_garanzia = r.condizioni_garanzia)
	FROM revisioni_vendite r WHERE r.id = ?`

// controllaCatena è il trigger sale_revisions_validate_chain sulla revisione rev appena scritta nella transazione:
// ErrCatenaNonValida se non coincide con la vendita, con il profilo o con la precedente. La userà anche la correzione
// (slice 153).
func controllaCatena(ctx context.Context, tx *sql.Tx, rev int64) error {
	var ok bool
	if err := tx.QueryRowContext(ctx, queryCatena, rev).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrCatenaNonValida
	}
	return nil
}
