package accounts

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"strconv"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il recupero della password del titolare (ACC-13, ACC-14), come PasswordRecovery dello
// standalone (slice 188 e 208).
//
// Di chi: il titolare è l'account attivo più vecchio con ruolo titolare e una password; un
// dipendente che dimentica la password si fa aiutare dal titolare. Il link non va mai dove dice
// chi lo chiede: alla pagina non si scrive niente. Limiti della pagina: 3 richieste l'ora per
// indirizzo e 5 al giorno in tutto, contate sulle righe (anche quelle che non hanno raggiunto
// nessuno). Il link vale 30 minuti, una volta; uno nuovo annulla quelli aperti, tranne che dalla
// pagina quando il link aperto è di meno di 15 minuti fa (D-192, slice 199): allora la richiesta
// non fa niente, così chi è nella rete non toglie al titolare il link appena arrivato a forza di
// richieste. Il comando locale annulla sempre.
//
// Canali (slice 174): dalla pagina il link va al negozio su Telegram e, se non va, per email
// (deliver/3), subito e mai in coda, con ConsegnaSubito; un canale spento (D-03) è come non
// configurato (D-166); senza indirizzo_interno (D-28) non parte niente (D-167). Nessun canale: il
// link si annulla. Il comando locale (D-04) lo stampa sul terminale: non conta nei limiti della
// pagina. Il token sta solo nel testo dato all'invio: mai nel registro delle azioni, nel database
// (solo il suo SHA-256), nel registro del processo, negli errori.

const (
	// DurataReset è la validità di un link (RESET_TOKEN_TTL_MIN).
	DurataReset       = 30 * time.Minute
	resetPerIndirizzo = 3 // l'ora
	resetAlGiorno     = 5
	// resetRecente: un link aperto più giovane di così non lo annulla una richiesta dalla pagina (D-192).
	resetRecente = 15 * time.Minute
	byteToken    = 32
	tokenMassimo = 64 // un token è di 43 caratteri: uno molto più lungo non si calcola nemmeno
)

var (
	ErrNessunTitolare  = errors.New("accounts: nessun titolare attivo con una password")
	ErrPasswordDiverse = errors.New("accounts: le due password non coincidono")
	ErrPasswordCorta   = errors.New("accounts: password troppo corta")
	ErrLinkNonValido   = errors.New("accounts: link non valido")
)

// ConsegnaSubito è destination_for_shop/1 con deliver_now/2 di Outgoing: manda adesso un messaggio al
// negozio sul canale («telegram»: la chat del bot del negozio; «email»: il mittente dell'SMTP del
// negozio), mai attraverso la coda, così il link non resta salvato in chiaro. oggetto è "" per Telegram.
// Dà "" se il provider l'ha preso, altrimenti l'esito di send_on/2: «not_configured» (canale senza
// configurazione o spento, D-166) o «refused». È uscita.Coda.MandaSubitoAlNegozio: accounts non
// importa uscita (scelta tecnica 1 del piano T4.15).
type ConsegnaSubito interface {
	MandaSubitoAlNegozio(ctx context.Context, canale, oggetto, testo string) string
}

// Recupero gestisce i link di reimpostazione.
type Recupero struct {
	d   *db.DB
	o   clock.Orologio
	reg *audit.Registro
	// invio e interno sono i canali del negozio e indirizzo_interno, la base del link (ConInvio).
	invio   ConsegnaSubito
	interno string
	log     *slog.Logger
	// disparte fa girare l'avviso «password cambiata» dopo la risposta (run/1 dello standalone); i
	// test lo fanno girare subito.
	disparte func(func())
	// errori conta i login sbagliati per account, per l'avviso dei molti errori (slice 200, errori_password.go).
	errori contaErrori
}

// NuovoRecupero dà il recupero del database d, senza canali e senza indirizzo interno.
func NuovoRecupero(d *db.DB, o clock.Orologio) *Recupero {
	return &Recupero{d: d, o: o, reg: audit.Nuovo(d, o), log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		disparte: func(f func()) { go f() }}
}

// ConInvio dà al recupero l'invio subito sui canali del negozio (nil: nessun canale), indirizzo_interno
// (la faccia interna, D-28: "" e la pagina non manda niente, D-167) e il registro del processo (nil:
// nessuno), dove va solo un audit non scritto dell'avviso, senza valori.
func (r *Recupero) ConInvio(c ConsegnaSubito, interno string, log *slog.Logger) *Recupero {
	r.invio, r.interno = c, interno
	if log != nil {
		r.log = log
	}
	return r
}

func (r *Recupero) adesso() (time.Time, string) {
	t := r.o.Adesso().UTC()
	return t, t.Format(db.FormatoIstante)
}

// RichiestaDallaPagina è perform_request/2: crea un link per il titolare se i limiti lo permettono
// e lo consegna (deliver/3). Dà quello che è successo, per il registro e i test: il canale
// («telegram» o «email»), «no_channel», «no_address» (D-167), «rate_limited», «no_account» o
// «recent_link» (D-192: c'è già un link aperto di meno di 15 minuti fa, che resta). Chi chiede non
// lo vede mai: la pagina risponde uguale e prima.
func (r *Recupero) RichiestaDallaPagina(ctx context.Context, ip string) (string, error) {
	token, limite, utente, riga, _, err := r.crea(ctx, "pagina", ip)
	switch {
	case err != nil:
		return "", err
	case limite == limiteRecente:
		return "recent_link", r.unaVoltaLOra(ctx, ip, "skipped", map[string]any{"reason": "recent_link"})
	case limite != "":
		return "rate_limited", r.limitato(ctx, ip, limite)
	case utente == 0:
		return "no_account", r.reg.Registra(ctx, audit.Contesto{Attore: "public", IP: ip}, "password_reset.requested",
			"installation", "password", "no_account", nil)
	}
	canale, esiti, err := r.consegna(ctx, token)
	if err != nil {
		// Il link non è partito: si annulla, altrimenti per 15 minuti sembrerebbe «recente» (D-192) e ogni nuova
		// richiesta del titolare non farebbe niente (review della 199). Se anche questo fallisce, l'errore utile resta
		// quello della consegna.
		_, ora := r.adesso()
		_, _ = r.d.Scrittura.ExecContext(ctx, `UPDATE reset_password SET revocato_il = ?, aggiornato_il = ? WHERE id = ?`, ora, ora, riga)
		return "", err
	}
	_, ora := r.adesso()
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	a := audit.Contesto{Attore: "public", IP: ip}
	if canale != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE reset_password SET canale = ?, aggiornato_il = ? WHERE id = ?`, canale, ora, riga); err != nil {
			return "", err
		}
		if err := r.reg.Scrivi(ctx, tx, a, "password_reset.requested", "user", utente, "ok", map[string]any{"channel": canale}); err != nil {
			return "", err
		}
		return canale, tx.Commit()
	}
	// Nessun canale (o nessun indirizzo): il link si annulla e il registro dice perché.
	if _, err := tx.ExecContext(ctx, `UPDATE reset_password SET revocato_il = ?, aggiornato_il = ? WHERE id = ?`, ora, ora, riga); err != nil {
		return "", err
	}
	if err := r.reg.Scrivi(ctx, tx, a, "password_reset.requested", "user", utente, "failed", esiti); err != nil {
		return "", err
	}
	if _, ok := esiti["address"]; ok {
		return "no_address", tx.Commit()
	}
	return "no_channel", tx.Commit()
}

// consegna è deliver/3: il link su indirizzo_interno, Telegram poi email. Dà il canale che l'ha preso,
// oppure "" con gli esiti per la riga «failed». Senza indirizzo_interno non manda niente (D-167).
func (r *Recupero) consegna(ctx context.Context, token string) (string, map[string]any, error) {
	if r.interno == "" {
		return "", map[string]any{"address": "not_configured", "channel": "none"}, nil
	}
	nome, err := r.nomeNegozio(ctx)
	if err != nil {
		return "", nil, err
	}
	url := r.interno + "/reset/" + token
	minuti := strconv.Itoa(int(DurataReset.Minutes()))
	telegram := r.manda(ctx, "telegram", "", "🔐 Reset password del titolare\n"+
		"Negozio: "+nome+"\n\n"+
		"Link valido "+minuti+" min, monouso:\n"+url+"\n\n"+
		"Se non hai richiesto il reset, ignora questo messaggio.")
	if telegram == "" {
		return "telegram", nil, nil
	}
	email := r.manda(ctx, "email", "["+nome+"] Reset password del titolare",
		"Reset della password del titolare per "+nome+".\n\n"+
			"Link valido "+minuti+" minuti, monouso:\n"+url+"\n\n"+
			"Se non hai richiesto il reset, ignora questa email.")
	if email == "" {
		return "email", nil, nil
	}
	return "", map[string]any{"telegram": telegram, "email": email, "channel": "none"}, nil
}

// manda è send_on/2: "" se preso, altrimenti «not_configured» o «refused».
func (r *Recupero) manda(ctx context.Context, canale, oggetto, testo string) string {
	if r.invio == nil {
		return "not_configured"
	}
	return r.invio.MandaSubitoAlNegozio(ctx, canale, oggetto, testo)
}

// nomeNegozio è OnlineSales.shop_name/0: il nome del profilo, «Negozio» senza profilo o con il nome vuoto.
func (r *Recupero) nomeNegozio(ctx context.Context) (string, error) {
	var nome sql.NullString
	err := r.d.Lettura.QueryRowContext(ctx, `SELECT nome FROM profilo_negozio WHERE ambito = 'default'`).Scan(&nome)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if nome.String == "" {
		return "Negozio", nil
	}
	return nome.String, nil
}

// LinkDallaConsole è il comando locale (D-04): un link per il titolare, da stampare sul terminale
// e mai nel registro del processo, con l'email del titolare letta nella stessa transazione. Riga
// nel registro delle azioni, senza il token.
func (r *Recupero) LinkDallaConsole(ctx context.Context) (token, email string, scade time.Time, err error) {
	t, _ := r.adesso()
	var utente int64
	token, _, utente, _, email, err = r.crea(ctx, "console", "")
	if err != nil {
		return "", "", time.Time{}, err
	}
	if utente == 0 {
		return "", "", time.Time{}, ErrNessunTitolare
	}
	return token, email, t.Add(DurataReset), nil
}

// limiteRecente è il «limite» che crea dà quando dalla pagina c'è già un link aperto di meno di
// resetRecente fa (D-192): non si annulla e non se ne crea un altro.
const limiteRecente = "recent"

// crea è mint/2: in una transazione di scrittura (immediata) conta i limiti della pagina, trova il
// titolare, annulla i link aperti e scrive il nuovo. Dà il limite superato («ip», «global» o
// limiteRecente), o
// l'utente 0 se non c'è un titolare; riga è l'id del link nuovo, email quella del titolare.
// Prima del lucchetto di scrittura i limiti si contano con letture semplici (precheck/1): un'ondata
// di richieste già oltre il limite non si mette in coda dietro le scritture; nella transazione si
// contano di nuovo, così due richieste insieme non passano.
func (r *Recupero) crea(ctx context.Context, origine, ip string) (token, limite string, utente, riga int64, email string, err error) {
	if origine == "pagina" {
		if limite, err := r.limiteSuperato(ctx, r.d.Lettura, ip); err != nil || limite != "" {
			return "", limite, 0, 0, "", err
		}
	}
	t, ora := r.adesso()
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return "", "", 0, 0, "", err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	if origine == "pagina" {
		if limite, err := r.limiteSuperato(ctx, tx, ip); err != nil || limite != "" {
			return "", limite, 0, 0, "", err
		}
	}
	err = tx.QueryRowContext(ctx, `SELECT id, email FROM utenti WHERE attivo = 1 AND ruolo = 'titolare' AND hash_password IS NOT NULL ORDER BY id LIMIT 1`).Scan(&utente, &email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", 0, 0, "", nil
	}
	if err != nil {
		return "", "", 0, 0, "", err
	}
	if origine == "pagina" {
		var recente bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM reset_password WHERE usato_il IS NULL AND revocato_il IS NULL
			AND scade_il > ? AND creato_il > ?)`, ora, t.Add(-resetRecente).Format(db.FormatoIstante)).Scan(&recente); err != nil {
			return "", "", 0, 0, "", err
		}
		if recente {
			return "", limiteRecente, 0, 0, "", nil
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reset_password SET revocato_il = ?, aggiornato_il = ? WHERE usato_il IS NULL AND revocato_il IS NULL`, ora, ora); err != nil {
		return "", "", 0, 0, "", err
	}
	b := make([]byte, byteToken)
	_, _ = rand.Read(b) // crypto/rand.Read non fallisce
	token = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(token))
	var canale, indirizzo any
	if origine == "console" {
		canale = "console"
	} else {
		indirizzo = ip
	}
	ins, err := tx.ExecContext(ctx, `INSERT INTO reset_password (utente_id, hash_token, scade_il, ip, canale, origine, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		utente, h[:], t.Add(DurataReset).Format(db.FormatoIstante), indirizzo, canale, origine, ora, ora)
	if err != nil {
		return "", "", 0, 0, "", err
	}
	if riga, err = ins.LastInsertId(); err != nil {
		return "", "", 0, 0, "", err
	}
	if origine == "console" {
		if err := r.reg.Scrivi(ctx, tx, audit.Contesto{Attore: "console"}, "password_reset.requested", "user", utente, "ok",
			map[string]any{"channel": "console"}); err != nil {
			return "", "", 0, 0, "", err
		}
	}
	return token, "", utente, riga, email, tx.Commit()
}

// interrogabile: la transazione o il collegamento di lettura.
type interrogabile interface {
	QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row
}

// limiteSuperato conta le righe della pagina: «ip» oltre 3 nell'ora per l'indirizzo, «global»
// oltre 5 nelle 24 ore, "" se si può.
func (r *Recupero) limiteSuperato(ctx context.Context, q interrogabile, ip string) (string, error) {
	t, _ := r.adesso()
	var n int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM reset_password WHERE origine = 'pagina' AND creato_il > ? AND ip = ?`,
		t.Add(-time.Hour).Format(db.FormatoIstante), ip).Scan(&n); err != nil {
		return "", err
	}
	if n >= resetPerIndirizzo {
		return "ip", nil
	}
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM reset_password WHERE origine = 'pagina' AND creato_il > ?`,
		t.Add(-24*time.Hour).Format(db.FormatoIstante)).Scan(&n); err != nil {
		return "", err
	}
	if n >= resetAlGiorno {
		return "global", nil
	}
	return "", nil
}

// limitato scrive il rifiuto per limite una volta l'ora per indirizzo (limited/2).
func (r *Recupero) limitato(ctx context.Context, ip, quale string) error {
	return r.unaVoltaLOra(ctx, ip, "rate_limited", map[string]any{"limit": quale})
}

// unaVoltaLOra scrive la riga «password_reset.requested» con l'esito dato, ma solo se per l'indirizzo non ce n'è già
// una con lo stesso esito nell'ultima ora: una raffica di richieste non riempie il registro.
func (r *Recupero) unaVoltaLOra(ctx context.Context, ip, esito string, dati map[string]any) error {
	t, _ := r.adesso()
	var gia bool
	if err := r.d.Lettura.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM eventi_audit WHERE azione = 'password_reset.requested'
		AND esito = ? AND ip = ? AND creato_il > ?)`, esito, ip, t.Add(-time.Hour).Format(db.FormatoIstante)).Scan(&gia); err != nil {
		return err
	}
	if gia {
		return nil
	}
	return r.reg.Registra(ctx, audit.Contesto{Attore: "public", IP: ip}, "password_reset.requested", "installation", "password",
		esito, dati)
}

func hashToken(token string) ([]byte, bool) {
	if len(token) < 1 || len(token) > tokenMassimo {
		return nil, false
	}
	h := sha256.Sum256([]byte(token))
	return h[:], true
}

// apertoTitolare: un link aperto (non usato, non revocato, non scaduto) di un titolare attivo.
const apertoTitolare = `FROM reset_password AS r JOIN utenti AS u ON u.id = r.utente_id
	WHERE r.hash_token = ? AND r.usato_il IS NULL AND r.revocato_il IS NULL AND r.scade_il > ?
	AND u.attivo = 1 AND u.ruolo = 'titolare'`

// AccountDel è account_for/1: l'email dell'account di un link aperto, per dire nella pagina di
// chi è la password. Non spende niente; ok falso per ogni link che non va, qualunque il motivo.
func (r *Recupero) AccountDel(ctx context.Context, token string) (string, bool, error) {
	h, ok := hashToken(token)
	if !ok {
		return "", false, nil
	}
	_, ora := r.adesso()
	var email string
	err := r.d.Lettura.QueryRowContext(ctx, `SELECT u.email `+apertoTitolare, h, ora).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return email, err == nil, err
}

// Reimposta è reset/4: prima le due password (un errore costa solo un altro tentativo), poi il
// link; in una transazione si spende il link, si scrive la password sull'account solo se è ancora
// titolare attivo, si chiudono tutte le sue sessioni, si annullano i suoi altri link, e si scrive
// la riga password_reset.completed. Dopo il commit, in disparte, l'avviso «password cambiata» sul canale
// da cui è partito il link (notify_changed/2): nessuno per un link della console.
func (r *Recupero) Reimposta(ctx context.Context, token, password, conferma, ip string) (err error) {
	switch {
	case password != conferma:
		return ErrPasswordDiverse
	case !PasswordAbbastanzaLunga(password):
		return ErrPasswordCorta
	}
	// Un link morto si rifiuta prima della derivazione: non costa niente.
	if _, ok, err := r.AccountDel(ctx, token); err != nil || !ok {
		if err != nil {
			return err
		}
		return ErrLinkNonValido
	}
	h, _ := hashToken(token)
	hash := Hash(password)
	_, ora := r.adesso()
	tx, err := r.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	var id, utente int64
	var email string
	var canale sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT r.id, u.id, u.email, r.canale `+apertoTitolare, h, ora).Scan(&id, &utente, &email, &canale)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrLinkNonValido
	}
	if err != nil {
		return err
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`UPDATE reset_password SET usato_il = ?, aggiornato_il = ? WHERE id = ?`, []any{ora, ora, id}},
		{`UPDATE utenti SET hash_password = ?, aggiornato_il = ?, versione_sessione = versione_sessione + 1 WHERE id = ?`, []any{hash, ora, utente}},
		{`UPDATE reset_password SET revocato_il = ?, aggiornato_il = ? WHERE utente_id = ? AND id <> ? AND usato_il IS NULL AND revocato_il IS NULL`, []any{ora, ora, utente, id}},
	} {
		if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	if err := r.reg.Scrivi(ctx, tx, audit.Contesto{Attore: email, IP: ip}, "password_reset.completed", "user", utente, "ok", nil); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if c, ok := canaleDellAvviso(canale.String); ok {
		dopo := context.WithoutCancel(ctx)
		r.disparte(func() { r.avvisa(dopo, c, ip) })
	}
	return nil
}

// canaleDellAvviso dice dove va l'avviso «password cambiata»: sullo stesso canale da cui è partito il link, come lo
// standalone. Un link della console (`gestrip reset-link`, D-04) non ha canale e non manda l'avviso: decisione del
// coordinatore dell'08/12/2026 (slice 174), confermata da Stefano come D-169; per cambiarla basta questa funzione e
// TestAvvisoPasswordCambiata.
func canaleDellAvviso(origine string) (string, bool) {
	if origine == "telegram" || origine == "email" {
		return origine, true
	}
	return "", false
}

// avvisa è notify_changed/2: l'avviso sul canale del link e la riga password_reset.notice («ok» o
// «failed») dell'attore «system». Un audit non scritto va nel registro del processo, senza valori.
func (r *Recupero) avvisa(ctx context.Context, canale, ip string) {
	nome, err := r.nomeNegozio(ctx)
	if err != nil {
		nome = "Negozio"
	}
	t, _ := r.adesso()
	mostraIP := ip
	if mostraIP == "" {
		mostraIP = "?"
	}
	testo := "✅ Password del titolare cambiata\n" +
		"Negozio: " + nome + "\n" +
		"Quando: " + clock.Timbro(t) + "\n" +
		"IP: " + mostraIP + "\n\n" +
		"Se non sei stato tu, intervieni subito: chi l'ha cambiata ha avuto accesso a questo canale."
	oggetto := ""
	if canale == "email" {
		oggetto = "[" + nome + "] Password del titolare cambiata"
	}
	esito := "failed"
	if r.manda(ctx, canale, oggetto, testo) == "" {
		esito = "ok"
	}
	if err := r.reg.Registra(ctx, audit.Contesto{Attore: "system", IP: ip}, "password_reset.notice", "installation", "password",
		esito, map[string]any{"channel": canale}); err != nil {
		r.log.Error("recupero della password: riga dell'avviso non scritta")
	}
}
