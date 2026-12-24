package vendite

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// La pagina pubblica della garanzia /w/<token> (slice 161, VEN-21, VEN-23, VEN-27 per /w/; piano T4.13 risposte B, C, E, G;
// D-138, D-160), come OnlineSales.get_public_revision/2, public_revision/1, current_revision/2, public_projection/3 e
// warranty_status/2 dello standalone a go-baseline:
//   - il token arriva solo dal percorso, in chiaro; nel database c'è solo la sua impronta (hash_token/1, ImprontaToken). Un
//     token che non ha la forma di quelli emessi (43 caratteri base64url, FormaToken) si rifiuta senza cercarlo (scelta
//     tecnica 9): lo standalone lo cerca e non lo trova, quindi da fuori è lo stesso rifiuto con la stessa riga;
//   - una sola SELECT cerca la revisione per impronta con il sigillo, senza revoca, con token_pubblico_scade_il > adesso
//     (l'istante UTC com'è, scelta tecnica 11) e **la vendita fuori dal cestino nello stesso pezzo SQL** (D-138: senza la
//     JOIN una vendita nel cestino continuerebbe a rispondere, come dice il commento di public_revision/1). Nello stesso
//     pezzo il numero della revisione corrente (current_revision/2: la sigillata più alta), per Sostituita;
//   - la proiezione pubblica (risposta B, come lo standalone) ha solo i campi che la pagina può stampare: mai prezzo,
//     indirizzo, email, telefono o codice fiscale dell'acquirente, note interne, canale, token o impronta;
//   - lo stato della garanzia (risposta C) è quello **attuale** della vendita: emessa con la fine della garanzia oggi o
//     dopo (giorno di Roma, Clock.today/0) valida, prima terminata; chiusa (o uno stato che la pagina non conosce) non
//     attiva. Chiusura e riapertura si vedono subito anche dai QR vecchi;
//   - nella stessa transazione di scrittura la riga sale.public_viewed (sale_revision, id della revisione, {"revision": N},
//     attore «public» e indirizzo) o sale.public_access_denied (sale_revision, «unknown», nessun dato): se la riga non si
//     scrive, la pagina non esce (audit_or_rollback/5). **D-160** (risposta G): la riga della pagina vista si scrive una
//     volta per revisione, indirizzo e FinestraRigaGaranzia; ogni rifiuto scrive sempre la sua;
//   - ogni rifiuto è ErrGaranziaNonDisponibile; un guasto è il suo errore. Nessun errore porta il token (nelle query va
//     solo l'impronta) e l'audit non porta né il token né l'impronta.
// La versione aggiornata /w/<token>/current (slice 162, VEN-22; VersioneCorrente) parte dalla revisione del token, con la
// stessa riga d'audit e la stessa finestra, e mostra la corrente della vendita solo se è sigillata, non revocata e non
// scaduta (queryCorrente): revocata o scaduta la corrente, le /current di tutti i QR della vendita sono chiuse e la pagina
// di ogni QR resta, senza la corrente aperta (VEN-26, effetto pubblico della revoca). Le foto (slice 163, VEN-24) stanno in
// garanzia_foto.go.

// ErrGaranziaNonDisponibile: token di forma sbagliata o che non c'è, revisione non sigillata, revocata o scaduta, vendita
// nel cestino o eliminata (:error di get_public_revision/2).
var ErrGaranziaNonDisponibile = errors.New("vendite: garanzia non disponibile")

// Gli stati della garanzia (warranty_status/2), scritti come lo standalone.
const (
	GaranziaValida    = "valid"
	GaranziaTerminata = "expired"
	GaranziaNonAttiva = "inactive"
)

// PaginaGaranzia è la proiezione pubblica di una revisione (public_projection/3, con le posizioni delle foto dalla 163): i
// dati fotografati nella revisione, lo stato attuale della vendita e se la revisione è sostituita. Ha solo
// i campi che la pagina può stampare (TestPaginaGaranziaSoloCampiPubblici).
type PaginaGaranzia struct {
	Codice          string // V-AAAA-NNNN della revisione
	NumeroRevisione int64
	Sostituita      bool // c'è una revisione sigillata più recente
	DataVendita     string
	Descrizione     string
	NumeroSerie     *string
	AcquirenteNome  string
	MesiGaranzia    int64
	GaranziaDal     string
	GaranziaAl      string
	StatoGaranzia   string  // GaranziaValida, GaranziaTerminata, GaranziaNonAttiva
	StatoVendita    string  // lo stato di adesso della vendita
	DataChiusura    *string // closed_on: la data della chiusura, nil se non è chiusa
	// CorrenteAperta: la revisione corrente della vendita (la sigillata più alta) non è revocata né scaduta, quindi la
	// versione aggiornata /current si apre (current non nil di get_public_revision/2; slice 162). Un sì o no, mai il
	// token della corrente.
	CorrenteAperta bool
	// PosizioniFoto sono le posizioni delle foto della revisione mostrata, nell'ordine (public_photo_positions/1, slice 163):
	// la griglia della pagina viene dalla stessa risposta che dà i byte (FotoGaranzia). Solo i numeri, mai chiavi o nomi.
	PosizioniFoto []int64
	// FotoFlask sono le foto della pagina dei vecchi QR /g/ (legacy_photos/2 con legacy_public_photos/1, slice 165): quelle
	// della revisione corrente, nell'ordine, con il nome del file e la firma sig sul nome per la scadenza ScadenzaFotoFlask
	// (adesso + DurataFotoFlask, in secondi Unix). Vuote sulle pagine /w/.
	FotoFlask         []FotoFlask
	ScadenzaFotoFlask string

	VenditoreNome                                             string
	VenditoreRagioneSociale, VenditoreIndirizzo, VenditoreCAP *string
	VenditoreCitta, VenditoreProvincia                        *string
	VenditoreEmail, VenditoreEmailVendite                     *string
	VenditoreTelefono, VenditorePartitaIVA                    *string
	Condizioni                                                string
}

// EmailVenditore è SaleRevision.seller_email/1: l'email delle vendite se non è vuota, altrimenti quella del negozio ("" se
// non c'è).
func (g PaginaGaranzia) EmailVenditore() string {
	if g.VenditoreEmailVendite != nil && *g.VenditoreEmailVendite != "" {
		return *g.VenditoreEmailVendite
	}
	if g.VenditoreEmail == nil {
		return ""
	}
	return *g.VenditoreEmail
}

// ParolaStatoVendita è status_word/1 di PublicSaleHTML: la parola della striscia rossa («❌ Vendita <parola> — garanzia non
// attiva»).
func ParolaStatoVendita(stato string) string {
	switch stato {
	case StatoReso:
		return "resa"
	case StatoRimborsata:
		return "rimborsata"
	case StatoAnnullata:
		return "annullata"
	case StatoEmessa:
		return "emessa"
	}
	return "non emessa"
}

// statoGaranziaDi è warranty_status/2: chiusa → non attiva; emessa → terminata se la fine è prima di oggi, altrimenti
// valida; ogni altro stato → non attiva. fine e oggi sono date AAAA-MM-GG (si confrontano come testo).
func statoGaranziaDi(stato, fine, oggi string) string {
	switch stato {
	case StatoEmessa:
		if fine < oggi {
			return GaranziaTerminata
		}
		return GaranziaValida
	}
	return GaranziaNonAttiva
}

// FormaToken dice se il token ha la forma di quelli emessi (generate_token/0): 43 caratteri dell'alfabeto base64url, senza
// riempimento.
func FormaToken(token string) bool {
	if len(token) != LunghezzaToken {
		return false
	}
	for i := 0; i < len(token); i++ {
		c := token[i]
		if !('A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// colonneGaranzia sono le colonne della proiezione pubblica (public_projection/3), della revisione r e della vendita v, con
// il numero della revisione sigillata più alta (current_revision/2, per Sostituita) e l'id della vendita. v.id_flask dice se
// la vendita è importata dal vecchio programma delle garanzie (D-237), anche con l'accesso storico spento. Sta in
// queryGaranzia e queryCorrente così com'è, senza le tabelle: ogni pezzo SQL ha la sua vendita filtrata (D-138).
const colonneGaranzia = `r.id, r.numero_revisione, r.anno_documento, r.numero_documento, r.data_vendita, r.descrizione,
	r.numero_serie, r.acquirente_nome, r.mesi_garanzia, r.garanzia_dal, r.garanzia_al, r.venditore_nome,
	r.venditore_ragione_sociale, r.venditore_indirizzo, r.venditore_cap, r.venditore_citta, r.venditore_provincia,
	r.venditore_email, r.venditore_email_vendite, r.venditore_telefono, r.venditore_partita_iva, r.condizioni_garanzia,
	v.stato, v.data_chiusura, v.id_flask IS NOT NULL, `

// queryGaranzia è public_revision/1 con current_revision/2 in un solo pezzo SQL: la revisione dell'impronta, sigillata,
// non revocata, non scaduta, della vendita fuori dal cestino, con lo stato e la data di chiusura di adesso della vendita e
// il numero della revisione sigillata più alta.
const queryGaranzia = `SELECT ` + colonneGaranzia + `
	(SELECT max(x.numero_revisione) FROM revisioni_vendite x JOIN sigilli_revisioni_vendite y ON y.revisione_vendita_id = x.id
		WHERE x.vendita_id = r.vendita_id), r.vendita_id
	FROM revisioni_vendite r
	JOIN vendite v ON v.id = r.vendita_id
	JOIN sigilli_revisioni_vendite s ON s.revisione_vendita_id = r.id
	WHERE r.hash_token_pubblico = ? AND v.cancellata_il IS NULL AND r.token_pubblico_scade_il > ?
	AND NOT EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.revisione_vendita_id = r.id)`

// queryCorrente è current_revision/2 con current_public_revision/2 (slice 162): la revisione sigillata più alta della
// vendita, solo se non è revocata e non è scaduta (nessun ripiego su una revisione più vecchia: revocata o scaduta la
// corrente, la versione aggiornata è chiusa per tutti i QR della vendita, VEN-26), della vendita fuori dal cestino.
const queryCorrente = `SELECT ` + colonneGaranzia + `
	(SELECT max(x.numero_revisione) FROM revisioni_vendite x JOIN sigilli_revisioni_vendite y ON y.revisione_vendita_id = x.id
		WHERE x.vendita_id = r.vendita_id), r.vendita_id
	FROM revisioni_vendite r
	JOIN vendite v ON v.id = r.vendita_id
	JOIN sigilli_revisioni_vendite s ON s.revisione_vendita_id = r.id
	WHERE r.vendita_id = ? AND v.cancellata_il IS NULL AND r.token_pubblico_scade_il > ?
	AND r.numero_revisione = (SELECT max(x.numero_revisione) FROM revisioni_vendite x
		JOIN sigilli_revisioni_vendite y ON y.revisione_vendita_id = x.id WHERE x.vendita_id = r.vendita_id)
	AND NOT EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.revisione_vendita_id = r.id)`

// leggiProiezione legge una riga di queryGaranzia o queryCorrente: la proiezione con lo stato della garanzia sul giorno
// oggi, l'id della revisione e quello della vendita. ErrGaranziaNonDisponibile se la riga non c'è.
func leggiProiezione(riga *sql.Row, oggi string) (PaginaGaranzia, int64, int64, error) {
	var g PaginaGaranzia
	var rev, anno, numero, ultima, vendita int64
	var importata bool // resta qui: la proiezione ha solo i campi che la pagina può stampare
	err := riga.Scan(&rev, &g.NumeroRevisione, &anno, &numero, &g.DataVendita,
		&g.Descrizione, &g.NumeroSerie, &g.AcquirenteNome, &g.MesiGaranzia, &g.GaranziaDal, &g.GaranziaAl, &g.VenditoreNome,
		&g.VenditoreRagioneSociale, &g.VenditoreIndirizzo, &g.VenditoreCAP, &g.VenditoreCitta, &g.VenditoreProvincia,
		&g.VenditoreEmail, &g.VenditoreEmailVendite, &g.VenditoreTelefono, &g.VenditorePartitaIVA, &g.Condizioni,
		&g.StatoVendita, &g.DataChiusura, &importata, &ultima, &vendita)
	if errors.Is(err, sql.ErrNoRows) {
		return PaginaGaranzia{}, 0, 0, ErrGaranziaNonDisponibile
	}
	if err != nil {
		return PaginaGaranzia{}, 0, 0, err
	}
	g.Codice = CodiceDocumento(&anno, &numero)
	// D-168: mai il nome intero sulla faccia pubblica. Solo le iniziali per le vendite importate (D-237), altrimenti la prima
	// parola e le iniziali delle altre (D-234).
	if importata {
		g.AcquirenteNome = InizialiNome(g.AcquirenteNome)
	} else {
		g.AcquirenteNome = AbbreviaNome(g.AcquirenteNome)
	}
	g.Sostituita = g.NumeroRevisione < ultima
	g.StatoGaranzia = statoGaranziaDi(g.StatoVendita, g.GaranziaAl, oggi)
	return g, rev, vendita, nil
}

// leggiGaranzia legge ad adesso la proiezione della revisione dell'impronta e, nella stessa transazione, quella della
// corrente della sua vendita (nil se la corrente è revocata o scaduta), con lo stato della garanzia sul giorno oggi e
// CorrenteAperta; dà anche l'id della revisione dell'impronta. ErrGaranziaNonDisponibile se la revisione del token non si
// dà.
func leggiGaranzia(ctx context.Context, q interrogatore, impronta []byte, adesso, oggi string) (PaginaGaranzia, *PaginaGaranzia, int64, error) {
	g, rev, vendita, err := leggiProiezione(q.QueryRowContext(ctx, queryGaranzia, impronta, adesso), oggi)
	if err != nil {
		return PaginaGaranzia{}, nil, 0, err
	}
	if g.PosizioniFoto, err = posizioniFoto(ctx, q, rev); err != nil {
		return PaginaGaranzia{}, nil, 0, err
	}
	c, crev, _, err := leggiProiezione(q.QueryRowContext(ctx, queryCorrente, vendita, adesso), oggi)
	switch {
	case errors.Is(err, ErrGaranziaNonDisponibile):
		return g, nil, rev, nil
	case err != nil:
		return PaginaGaranzia{}, nil, 0, err
	}
	if c.PosizioniFoto, err = posizioniFoto(ctx, q, crev); err != nil {
		return PaginaGaranzia{}, nil, 0, err
	}
	g.CorrenteAperta, c.CorrenteAperta = true, true
	return g, &c, rev, nil
}

// posizioniFoto sono le posizioni delle foto della revisione rev, nell'ordine (public_photo_positions/1 con
// SalePhotos.visible/2 :buyer: la tabella delle foto delle revisioni, mai quella della bozza).
func posizioniFoto(ctx context.Context, q interrogatore, rev int64) ([]int64, error) {
	ff, err := elencoFoto(ctx, q, queryFotoRev, rev)
	if err != nil {
		return nil, err
	}
	var v []int64
	for _, f := range ff {
		v = append(v, f.Posizione)
	}
	return v, nil
}

// PaginaGaranzia è get_public_revision/2 con document/3 :original per il token del percorso, con il contesto della
// richiesta (attore «public» e indirizzo): la proiezione pubblica della revisione del token, oppure
// ErrGaranziaNonDisponibile, o l'errore del database (anche la riga d'audit che non si scrive). In ogni caso nessun errore
// porta il token, e niente esce senza la riga dovuta.
func (v *Vendite) PaginaGaranzia(ctx context.Context, token string, c audit.Contesto) (PaginaGaranzia, error) {
	return v.garanzia(ctx, token, c, false)
}

// VersioneCorrente è get_public_revision/2 con document/3 :current (slice 162, VEN-22): dal token del percorso, la
// proiezione della revisione corrente della vendita (la sigillata più alta, non revocata, non scaduta). La riga d'audit è
// quella della pagina del token, con la stessa finestra della D-160, come lo standalone: get_public_revision/2 scrive
// sale.public_viewed della revisione del token prima che document/3 scelga. Se il token è buono ma la corrente è chiusa,
// la riga «vista» resta e la risposta è ErrGaranziaNonDisponibile. Il token della corrente non esce mai: la proiezione non
// lo ha.
func (v *Vendite) VersioneCorrente(ctx context.Context, token string, c audit.Contesto) (PaginaGaranzia, error) {
	return v.garanzia(ctx, token, c, true)
}

// garanzia legge la pagina del token (corrente false) o la sua versione aggiornata (corrente true), con la riga d'audit
// della pagina del token nella stessa transazione.
func (v *Vendite) garanzia(ctx context.Context, token string, c audit.Contesto, corrente bool) (PaginaGaranzia, error) {
	forma := FormaToken(token)
	var impronta []byte
	var fin *finestraRiga
	if forma {
		impronta = ImprontaToken(token)
		// La finestra della D-160 si prende prima della transazione (lo stesso ordine per tutti: niente stalli con la
		// connessione di scrittura) e tiene insieme controllo e scrittura: due aperture insieme scrivono una riga sola.
		// La chiave è l'impronta, che vale una revisione (hash_token_pubblico è UNIQUE): pagina e versione aggiornata
		// dello stesso token scrivono la stessa riga e dividono la finestra.
		fin = v.righeGaranzia.prendi(chiaveRigaGaranzia{impronta: string(impronta), ip: c.IP}, v.o.Adesso())
		defer v.righeGaranzia.lascia(fin)
		fin.mu.Lock()
		defer fin.mu.Unlock()
	}
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return PaginaGaranzia{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	adesso := v.o.Adesso()
	g, cor, rev := PaginaGaranzia{}, (*PaginaGaranzia)(nil), int64(0)
	err = ErrGaranziaNonDisponibile
	if forma {
		g, cor, rev, err = leggiGaranzia(ctx, tx, impronta, adesso.UTC().Format(db.FormatoIstante), clock.DataDi(adesso).String())
	}
	switch {
	case errors.Is(err, ErrGaranziaNonDisponibile):
		if err := v.reg.Scrivi(ctx, tx, c, "sale.public_access_denied", "sale_revision", "unknown", "denied", nil); err != nil {
			return PaginaGaranzia{}, err
		}
		if err := tx.Commit(); err != nil {
			return PaginaGaranzia{}, err
		}
		return PaginaGaranzia{}, ErrGaranziaNonDisponibile
	case err != nil:
		return PaginaGaranzia{}, err
	}
	// La risposta: la pagina del token, o la corrente (document/3: {:ok, original, current} con current nil è il rifiuto).
	esito := func() (PaginaGaranzia, error) {
		switch {
		case !corrente:
			return g, nil
		case cor == nil:
			return PaginaGaranzia{}, ErrGaranziaNonDisponibile
		}
		return *cor, nil
	}
	if nellaFinestraGaranzia(fin.scritta, adesso) {
		return esito() // la riga di questa revisione e di questo indirizzo c'è già (D-160); la transazione non ha scritto
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.public_viewed", "sale_revision", rev, "ok",
		map[string]any{"revision": g.NumeroRevisione}); err != nil {
		return PaginaGaranzia{}, err
	}
	if err := tx.Commit(); err != nil {
		return PaginaGaranzia{}, err
	}
	fin.scritta = adesso
	return esito()
}

// FinestraRigaGaranzia è la finestra della D-160: una riga sale.public_viewed per revisione e indirizzo ogni 15 minuti,
// come le foto pubbliche della D-122 (buste.FinestraRigaFoto). La finestra parte dalla riga scritta.
const FinestraRigaGaranzia = 15 * time.Minute

// nellaFinestraGaranzia: la riga scritta a «scritta» copre adesso. Con l'orologio tornato indietro no (una riga in più).
func nellaFinestraGaranzia(scritta, adesso time.Time) bool {
	return nellaFinestra(scritta, adesso, FinestraRigaGaranzia)
}

// nellaFinestra: la riga scritta a «scritta» copre adesso in una finestra lunga durata. Con l'orologio tornato indietro no.
func nellaFinestra(scritta, adesso time.Time, durata time.Duration) bool {
	return !scritta.IsZero() && !adesso.Before(scritta) && adesso.Sub(scritta) < durata
}

// chiaveRigaGaranzia distingue le finestre: l'impronta del token (una revisione) e l'indirizzo.
type chiaveRigaGaranzia struct {
	impronta string
	ip       string
}

// finestraRiga è la finestra di una chiave: l'istante della riga scritta (zero: nessuna ancora). mu tiene insieme
// controllo e scrittura; inUso (sotto il lucchetto di finestreRighe) impedisce alla pulizia di toglierla mentre qualcuno
// la usa. Le finestre stanno in memoria: un riavvio le azzera (al più una riga in più, mai una in meno).
type finestraRiga struct {
	mu      sync.Mutex
	scritta time.Time
	inUso   int
}

// finestreRighe tiene le finestre aperte, lunghe durata, con le chiavi di tipo K (le pagine della D-160, le foto della
// D-122); si usa da più goroutine.
type finestreRighe[K comparable] struct {
	mu     sync.Mutex
	durata time.Duration
	voci   map[K]*finestraRiga
	pulito time.Time
}

func nuoveFinestreRighe[K comparable](durata time.Duration) *finestreRighe[K] {
	return &finestreRighe[K]{durata: durata, voci: map[K]*finestraRiga{}}
}

// prendi dà la finestra di k (nuova se non c'è) segnandola in uso, e al più una volta al minuto toglie quelle finite e non
// in uso (anche quelle dei token inventati, che non si aprono mai).
func (r *finestreRighe[K]) prendi(k K, adesso time.Time) *finestraRiga {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := adesso.Sub(r.pulito); d < 0 || d >= time.Minute {
		r.pulito = adesso
		for x, v := range r.voci {
			if v.inUso == 0 && !nellaFinestra(v.scritta, adesso, r.durata) {
				delete(r.voci, x)
			}
		}
	}
	v := r.voci[k]
	if v == nil {
		v = &finestraRiga{}
		r.voci[k] = v
	}
	v.inUso++
	return v
}

func (r *finestreRighe[K]) lascia(v *finestraRiga) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v.inUso--
}

// quante conta le finestre tenute (per i test della pulizia).
func (r *finestreRighe[K]) quante() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.voci)
}
