package vendite

import (
	"bytes"
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"

	"github.com/L0cutus/gestrip/internal/audit"
)

// Il documento di cortesia di una revisione, scaricato dalla scheda della vendita (slice 157, VEN-19), come
// SaleDocument.generate/5, authorized/3 e photo_data/1 dello standalone a go-baseline:
//   - il token arriva in chiaro solo dalla pagina (il campo «Token originale della revisione») e deve essere di 43 byte
//     (byte_size(token) == 43); nel database c'è solo la sua impronta (hash_token/1, ImprontaToken);
//   - la revisione si dà solo se è della vendita, la vendita è fuori dal cestino (Repo.get(Sale, id) sotto il filtro di
//     prepare_query/3), è sigillata (join :seal), il link non è revocato (left_join :revocation, is_nil) e non è scaduto
//     (public_token_expires_at > adesso), e l'impronta del token coincide. Lo standalone confronta l'impronta nella WHERE;
//     qui la riga si legge per id e l'impronta si confronta a tempo costante (crypto/subtle), così il tempo della risposta
//     non dipende da quanti byte dell'impronta sono giusti;
//   - le foto sono quelle sigillate della revisione (visible(revision, :buyer)), lette dall'archivio fuori da ogni
//     transazione: una che manca o è guasta ferma il documento (photo_data/1: {:error, :photo_unavailable});
//   - il PDF lo fa chi chiama (fai: la pagina con stampe.DocumentoCortesia e l'indirizzo pubblico) e deve cominciare con
//     «%PDF-»; poi, in una transazione di scrittura, si **ricontrolla** tutto (la revisione ancora autorizzata e la vendita
//     ancora fuori dal cestino e nello stesso stato: una revoca, una chiusura o un cestino arrivati mentre il PDF si faceva
//     lo fermano) e si scrive sale.pdf_generated sulla risorsa sale_revision con l'id della revisione e nessun dato (Audit.insert/5
//     senza metadata): mai il token né la sua impronta. Se la riga non si scrive, niente PDF;
//   - ogni rifiuto è ErrDocumentoNonDisponibile (la pagina dà un 404 unico); un guasto è il suo errore, che non porta mai
//     il token (nelle query va solo l'impronta, e il token non entra in nessun messaggio).
// Il token non si conserva, non si registra e non torna in nessun valore di ritorno.

// Gli errori del documento di cortesia.
var (
	// ErrDocumentoNonDisponibile: token di lunghezza sbagliata o non suo, revisione d'altri, non sigillata, revocata o
	// scaduta, vendita assente o nel cestino, o cambiata mentre il PDF si faceva ({:error, :document_unavailable}).
	ErrDocumentoNonDisponibile = errors.New("vendite: documento non disponibile")
	// ErrFotoDocumento: una foto sigillata della revisione manca nell'archivio o è guasta (:photo_unavailable). L'errore
	// porta la posizione e la causa dell'archivio, mai la chiave né il token.
	ErrFotoDocumento = errors.New("vendite: foto del documento non disponibile")
	// errNonPDF: il documento fatto non comincia con «%PDF-» (true <- String.starts_with?(pdf, "%PDF-")).
	errNonPDF = errors.New("vendite: il documento fatto non è un PDF")
)

// LunghezzaToken è la lunghezza in byte del token del link pubblico (32 byte casuali in base64url senza riempimento).
const LunghezzaToken = 43

// RevisioneDocumento è una revisione sigillata già autorizzata, con i dati che il documento di cortesia stampa (le colonne
// di revisioni_vendite), i byte delle sue foto sigillate nell'ordine della posizione e se è sostituita (non è la corrente
// della vendita: get_current_revision(sale).id != r.id). Il token non c'è.
type RevisioneDocumento struct {
	Anno, Numero    int64
	DataVendita     string
	Canale          string
	Descrizione     string
	NumeroSerie     *string
	PrezzoTesto     *string
	PrezzoCentesimi *int64
	MesiGaranzia    int64
	GaranziaAl      string
	Condizioni      string

	AcquirenteNome                                    string
	AcquirenteIndirizzo, AcquirenteCAP                *string
	AcquirenteCitta, AcquirenteProvincia              *string
	AcquirenteEmail, AcquirenteTelefono, AcquirenteCF *string

	VenditoreNome                                                 string
	VenditoreRagioneSociale, VenditoreIndirizzo                   *string
	VenditoreCitta, VenditoreEmail                                *string
	VenditoreEmailVendite, VenditoreTelefono, VenditorePartitaIVA *string

	Foto       [][]byte
	Sostituita bool
}

// Documento è il PDF fatto, con il codice del documento della vendita per il nome del file.
type Documento struct {
	Byte   []byte
	Codice string // V-AAAA-NNNN
}

// NomeFileCortesia è SaleDocument.filename/1: «cortesia-V-AAAA-NNNN.pdf».
func NomeFileCortesia(codice string) string { return "cortesia-" + codice + ".pdf" }

// autorizzata è authorized/3 dentro la transazione tx: la revisione revisione della vendita vendita, fuori dal cestino,
// sigillata, non revocata e non scaduta ad adesso, con l'impronta del token uguale (a tempo costante). Dà lo stato della
// vendita, il codice del suo documento e i dati della revisione (senza foto); ErrDocumentoNonDisponibile se non si dà.
func autorizzata(ctx context.Context, q interrogatore, vendita, revisione int64, token, adesso string) (string, string, RevisioneDocumento, error) {
	var r RevisioneDocumento
	var stato string
	var annoV, numeroV *int64
	var impronta []byte
	err := q.QueryRowContext(ctx, `SELECT v.stato, v.anno_documento, v.numero_documento, r.hash_token_pubblico,
		r.anno_documento, r.numero_documento, r.data_vendita, r.canale, r.descrizione, r.numero_serie, r.prezzo_testo,
		r.prezzo_centesimi, r.mesi_garanzia, r.garanzia_al, r.condizioni_garanzia, r.acquirente_nome, r.acquirente_indirizzo,
		r.acquirente_cap, r.acquirente_citta, r.acquirente_provincia, r.acquirente_email, r.acquirente_telefono,
		r.acquirente_id_fiscale, r.venditore_nome, r.venditore_ragione_sociale, r.venditore_indirizzo, r.venditore_citta,
		r.venditore_email, r.venditore_email_vendite, r.venditore_telefono, r.venditore_partita_iva
		FROM revisioni_vendite r
		JOIN vendite v ON v.id = r.vendita_id
		JOIN sigilli_revisioni_vendite s ON s.revisione_vendita_id = r.id
		WHERE r.id = ? AND r.vendita_id = ? AND v.cancellata_il IS NULL AND r.token_pubblico_scade_il > ?
		AND NOT EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.revisione_vendita_id = r.id)`,
		revisione, vendita, adesso).Scan(&stato, &annoV, &numeroV, &impronta, &r.Anno, &r.Numero, &r.DataVendita, &r.Canale,
		&r.Descrizione, &r.NumeroSerie, &r.PrezzoTesto, &r.PrezzoCentesimi, &r.MesiGaranzia, &r.GaranziaAl, &r.Condizioni,
		&r.AcquirenteNome, &r.AcquirenteIndirizzo, &r.AcquirenteCAP, &r.AcquirenteCitta, &r.AcquirenteProvincia,
		&r.AcquirenteEmail, &r.AcquirenteTelefono, &r.AcquirenteCF, &r.VenditoreNome, &r.VenditoreRagioneSociale,
		&r.VenditoreIndirizzo, &r.VenditoreCitta, &r.VenditoreEmail, &r.VenditoreEmailVendite, &r.VenditoreTelefono,
		&r.VenditorePartitaIVA)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", RevisioneDocumento{}, ErrDocumentoNonDisponibile
	}
	if err != nil {
		return "", "", RevisioneDocumento{}, err
	}
	if subtle.ConstantTimeCompare(impronta, ImprontaToken(token)) != 1 {
		return "", "", RevisioneDocumento{}, ErrDocumentoNonDisponibile
	}
	return stato, CodiceDocumento(annoV, numeroV), r, nil
}

// DocumentoCortesia è SaleDocument.generate/5 per la revisione revisione della vendita vendita con il token scritto nel
// modulo: fai fa il PDF dalla revisione autorizzata. Dà il PDF e il codice del documento, oppure
// ErrDocumentoNonDisponibile, ErrFotoDocumento (con la posizione e la causa), l'errore di fai o del database (anche la
// riga d'audit che non si scrive): in tutti i casi niente è scritto. Il token non finisce in nessun errore.
func (v *Vendite) DocumentoCortesia(ctx context.Context, vendita, revisione int64, token string, c audit.Contesto,
	fai func(RevisioneDocumento) ([]byte, error)) (Documento, error) {
	if len(token) != LunghezzaToken {
		return Documento{}, ErrDocumentoNonDisponibile
	}
	stato, chiavi, r, err := v.leggiDocumento(ctx, vendita, revisione, token)
	if err != nil {
		return Documento{}, err
	}
	// Le foto fuori da ogni transazione (read_object/1, come la pagina pubblica dello standalone).
	for i, k := range chiavi {
		if v.archivio == nil {
			return Documento{}, fmt.Errorf("%w: foto %d: %w", ErrFotoDocumento, i+1, ErrSenzaArchivio)
		}
		b, err := v.archivio.Leggi(k)
		if err != nil {
			return Documento{}, fmt.Errorf("%w: foto %d: %w", ErrFotoDocumento, i+1, err)
		}
		r.Foto = append(r.Foto, b)
	}
	pdf, err := fai(r)
	if err != nil {
		return Documento{}, err
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		return Documento{}, errNonPDF
	}
	codice, err := v.registraDocumento(ctx, vendita, revisione, token, stato, c)
	if err != nil {
		return Documento{}, err
	}
	return Documento{Byte: pdf, Codice: codice}, nil
}

// leggiDocumento legge in una transazione di sola lettura la revisione autorizzata, se è sostituita e le chiavi delle sue
// foto sigillate nell'ordine della posizione; dà anche lo stato della vendita, per il ricontrollo.
func (v *Vendite) leggiDocumento(ctx context.Context, vendita, revisione int64, token string) (string, []string, RevisioneDocumento, error) {
	tx, err := v.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return "", nil, RevisioneDocumento{}, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	stato, _, r, err := autorizzata(ctx, tx, vendita, revisione, token, v.adesso())
	if err != nil {
		return "", nil, RevisioneDocumento{}, err
	}
	// current_revision/2: la più alta con il sigillo (ce n'è almeno una: questa).
	var corrente int64
	if err := tx.QueryRowContext(ctx, `SELECT r.id FROM revisioni_vendite r JOIN sigilli_revisioni_vendite s
		ON s.revisione_vendita_id = r.id WHERE r.vendita_id = ? ORDER BY r.numero_revisione DESC LIMIT 1`, vendita).Scan(&corrente); err != nil {
		return "", nil, RevisioneDocumento{}, err
	}
	r.Sostituita = corrente != revisione
	ff, err := elencoFoto(ctx, tx, queryFotoRev, revisione)
	if err != nil {
		return "", nil, RevisioneDocumento{}, err
	}
	chiavi := make([]string, len(ff))
	for i, f := range ff {
		chiavi[i] = f.Chiave
	}
	return stato, chiavi, r, nil
}

// registraDocumento è la transazione di generate/5 dopo il PDF: ricontrolla la revisione (ancora autorizzata) e la vendita
// (ancora fuori dal cestino e nello stato letto prima), poi scrive sale.pdf_generated. Dà il codice del documento.
func (v *Vendite) registraDocumento(ctx context.Context, vendita, revisione int64, token, stato string, c audit.Contesto) (string, error) {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	ora, codice, _, err := autorizzata(ctx, tx, vendita, revisione, token, v.adesso())
	if err != nil {
		return "", err
	}
	if ora != stato {
		return "", ErrDocumentoNonDisponibile
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.pdf_generated", "sale_revision", revisione, "ok", nil); err != nil {
		return "", err
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return codice, nil
}
