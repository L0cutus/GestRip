package buste

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/firmephoenix"
)

// Il link e la pagina pubblica dell'artigiano (ART-23…26, RIP-S-25; slice 084), come ArtisanLink,
// PublicArtisanController e Outgoing.resolve_artisan_link/2 dello standalone (go-baseline):
//   - il link è /artigiano/<id>?t=<gettone>: 90 giorni, uno nuovo a ogni lettura (i vecchi valgono fino
//     alla scadenza). Il Go firma i suoi gettoni con una sua sottochiave (db.SottoChiave(chiave,
//     "artigiano")): «g1.<firmato_ms>.<HMAC-SHA256 in base64url>» sull'id e sull'istante, con un prefisso
//     di dominio, così nessun altro gettone del Go (galleria, email) si scambia con questo;
//   - solo Go (slice 198, D-190): la busta ha una versione dei link (versione_link_artigiano), che sale
//     quando la busta rientra, passa a un altro artigiano (un trigger, migrazione 0031) o il titolare tocca
//     «Revoca il link» (RevocaLinkArtigiano). Un link vale solo con la versione di adesso. Con la versione 0
//     il gettone resta «g1.…» com'era, e valgono anche i Phoenix.Token dello standalone e i vecchi link del
//     Flask, che di versioni non sanno niente: sono tutti della versione 0. Dalla versione 1 il gettone è
//     «g2.<versione>.<firmato_ms>.<HMAC>», con la versione dentro la firma, e i link di prima (g1, Phoenix,
//     Flask) non valgono più;
//   - D-87 (Stefano 14/11/2026): la pagina accetta anche i Phoenix.Token già mandati dallo standalone,
//     verificati con il suo secret_key_base (internal/firmephoenix, sale «artisan bag projection»);
//   - il gettone nomina la busta e la rotta pure: devono coincidere (un gettone di un'altra busta è un
//     rifiuto, non un rinvio a quella busta);
//   - la proiezione legge solo id, numero, QR (per il numero visibile della D-64), descrizione, stato e
//     oreficeria_id: niente del cliente esce dal database;
//   - ogni rifiuto (gettone assente, malformato, scaduto, di un'altra busta o di un altro tipo, busta
//     che non c'è o nel cestino) è lo stesso ErrBustaNonTrovata con la riga repair.public_artisan_denied
//     senza busta (id «unknown»); l'apertura scrive repair.public_artisan_viewed. Una riga che non si
//     scrive è il rifiuto. Il cestino è una scelta del Go, come per /r/ e /stato: lo standalone non lo
//     guarda;
//   - i vecchi link del Flask /artigiano/<busta>/<anno>?t=<exp>.<16hex> (ART-26) con il segreto Flask
//     della 064, sul numero scritto nell'indirizzo (la busta trovata anche senza gli zeri, D-77), con
//     repair.legacy_artisan_viewed e repair.legacy_artisan_denied; le foto per nome file;
//   - le foto: solo quelle visibili al pubblico «artisan», nominato dalla rotta (Visibile).

// SaleArtigiano è @salt di ArtisanLink, il sale dei Phoenix.Token dello standalone.
const SaleArtigiano = "artisan bag projection"

// DurataLinkArtigiano è @max_age di ArtisanLink: 90 giorni.
const DurataLinkArtigiano = 90 * 24 * time.Hour

// prefissoGettoneArtigiano è il formato del gettone del Go per la versione 0 dei link della busta;
// prefissoGettoneVersionato quello delle versioni dopo (D-190), con la versione nel gettone.
const (
	prefissoGettoneArtigiano  = "g1."
	prefissoGettoneVersionato = "g2."
)

// dominioGettoneArtigiano separa l'HMAC di questo gettone da ogni altro firmato con chiavi vicine.
const dominioGettoneArtigiano = "gestrip link artigiano\x00"

// ConLinkArtigiano dà alle buste la sottochiave dei link dell'artigiano e il secret_key_base dello
// standalone (D-87). Una chiave vuota: niente gettoni del Go (né firmati né accettati); un segreto
// assente: nessun Phoenix.Token accettato.
func (b *Buste) ConLinkArtigiano(chiave []byte, standalone firmephoenix.Segreto) *Buste {
	b.chiaveArtigiano, b.segretoStandalone = chiave, standalone
	return b
}

// macArtigiano è la firma del gettone: sull'id e sull'istante per la versione 0 (com'era prima della
// slice 198, così i «g1.» già mandati restano validi), con la versione in più dopo (D-190).
func (b *Buste) macArtigiano(id, firmato, versione int64) []byte {
	m := hmac.New(sha256.New, b.chiaveArtigiano)
	testo := dominioGettoneArtigiano + strconv.FormatInt(id, 10) + "\x00" + strconv.FormatInt(firmato, 10)
	if versione > 0 {
		testo += "\x00" + strconv.FormatInt(versione, 10)
	}
	m.Write([]byte(testo))
	return m.Sum(nil)
}

// GettoneArtigiano è il gettone della versione 0 dei link della busta id («g1.…», firmato adesso):
// quello di una busta mai rientrata, mai passata a un altro artigiano e mai revocata. I link veri li
// fa LinkArtigiano, che legge la versione della busta.
func (b *Buste) GettoneArtigiano(id int64) string { return b.GettoneArtigianoVersione(id, 0) }

// GettoneArtigianoVersione è ArtisanLink.sign/2 nel Go: un gettone nuovo per la busta id e la versione
// dei suoi link, firmato adesso; "" senza la sottochiave.
func (b *Buste) GettoneArtigianoVersione(id, versione int64) string {
	if len(b.chiaveArtigiano) == 0 || id <= 0 || versione < 0 {
		return ""
	}
	firmato := b.o.Adesso().UnixMilli()
	prefisso := prefissoGettoneArtigiano
	if versione > 0 {
		prefisso = prefissoGettoneVersionato + strconv.FormatInt(versione, 10) + "."
	}
	return prefisso + strconv.FormatInt(firmato, 10) + "." +
		base64.RawURLEncoding.EncodeToString(b.macArtigiano(id, firmato, versione))
}

// numeroCanonico legge un numero non negativo scritto solo con cifre, senza zeri davanti (un gettone
// ha un solo modo di essere scritto).
func numeroCanonico(t string) (int64, bool) {
	if t == "" || len(t) > 19 {
		return 0, false
	}
	for i := 0; i < len(t); i++ {
		if t[i] < '0' || t[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != t {
		return 0, false
	}
	return n, true
}

// gettoneDelGoValido dice se g è un gettone del Go per la busta id, non firmato dopo adesso e non
// scaduto (fino a 90 giorni compresi), e per quale versione dei link. L'istante e la versione sono solo
// cifre, senza zeri davanti; la firma è confrontata a tempo costante. Un «g2.» con la versione 0 non c'è.
func (b *Buste) gettoneDelGoValido(id int64, g string, adesso time.Time) (int64, bool) {
	if len(b.chiaveArtigiano) == 0 {
		return 0, false
	}
	var versione int64
	resto, ok := strings.CutPrefix(g, prefissoGettoneArtigiano)
	if !ok {
		if resto, ok = strings.CutPrefix(g, prefissoGettoneVersionato); !ok {
			return 0, false
		}
		v, dopo, ok := strings.Cut(resto, ".")
		if !ok {
			return 0, false
		}
		if versione, ok = numeroCanonico(v); !ok || versione == 0 {
			return 0, false
		}
		resto = dopo
	}
	istante, firma64, ok := strings.Cut(resto, ".")
	if !ok {
		return 0, false
	}
	firmato, ok := numeroCanonico(istante)
	if !ok {
		return 0, false
	}
	firma, err := base64.RawURLEncoding.Strict().DecodeString(firma64)
	if err != nil || !hmac.Equal(firma, b.macArtigiano(id, firmato, versione)) {
		return 0, false
	}
	ora := adesso.UnixMilli()
	return versione, firmato <= ora && ora-firmato <= DurataLinkArtigiano.Milliseconds()
}

// gettoneArtigianoValido è verify/2 di ArtisanLink: il gettone del Go o (D-87) il Phoenix.Token dello
// standalone, per la busta id, con la versione dei link per cui vale (0 per il Phoenix.Token). La
// versione si confronta con quella della busta (proiezioneArtigiano) dopo la firma.
func (b *Buste) gettoneArtigianoValido(id int64, g string) (int64, bool) {
	adesso := b.o.Adesso()
	if strings.HasPrefix(g, prefissoGettoneArtigiano) || strings.HasPrefix(g, prefissoGettoneVersionato) {
		return b.gettoneDelGoValido(id, g, adesso)
	}
	dato, ok := b.segretoStandalone.VerificaIntero(SaleArtigiano, g, DurataLinkArtigiano, adesso)
	return 0, ok && dato == id
}

// versioneLinkArtigiano è la versione dei link dell'artigiano della busta id (0 se la busta non c'è o è nel cestino:
// il link non apre comunque niente).
func (b *Buste) versioneLinkArtigiano(ctx context.Context, id int64) (int64, error) {
	var v int64
	err := b.d.Lettura.QueryRowContext(ctx, `SELECT versione_link_artigiano FROM buste WHERE id = ? AND cancellata_il IS NULL`, id).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}

// LinkArtigiano è ArtisanLink.public_link/1: indirizzo_pubblico + /artigiano/<id>?t=<gettone>, con la
// versione dei link di adesso della busta (D-190); "" senza indirizzo pubblico o senza la sottochiave.
// La sottochiave c'è sempre in gestrip serve (cmd/gestrip la deriva dalla chiave del database): senza,
// RisolviLinkArtigiano direbbe ErrSenzaIndirizzoPubblico per una causa diversa, cosa che succede solo nei
// test.
func (b *Buste) LinkArtigiano(ctx context.Context, id int64) (string, error) {
	v, err := b.versioneLinkArtigiano(ctx, id)
	if err != nil {
		return "", err
	}
	g := b.GettoneArtigianoVersione(id, v)
	if b.pubblico == "" || g == "" {
		return "", nil
	}
	return strings.TrimRight(b.pubblico, "/") + "/artigiano/" + strconv.FormatInt(id, 10) + "?t=" + g, nil
}

// RisolviLinkArtigiano è Outgoing.resolve_artisan_link/2: {link} del testo wa_artigiano diventa il link
// dell'artigiano della busta id (uno nuovo, niente si scrive); un testo senza {link} torna com'è. Senza
// indirizzo pubblico il testo con {link} non parte (ErrSenzaIndirizzoPubblico, D-46 estesa).
func (b *Buste) RisolviLinkArtigiano(ctx context.Context, id int64, testo string) (string, error) {
	if !strings.Contains(testo, segnapostoLink) {
		return testo, nil
	}
	l, err := b.LinkArtigiano(ctx, id)
	if err != nil {
		return "", err
	}
	if l == "" {
		return "", ErrSenzaIndirizzoPubblico
	}
	return strings.ReplaceAll(testo, segnapostoLink, l), nil
}

// RevocaLinkArtigiano è «Revoca il link» dell'artigiano (slice 198, D-190, solo Go, del titolare): alza
// la versione dei link della busta, così ogni link mandato prima (del Go, dello standalone o del Flask)
// smette di valere; il prossimo sollecito ne porta uno nuovo. Scrive repair.artisan_link_revoked con la
// versione nuova. ErrBustaNonTrovata per una busta che non c'è o nel cestino. Il ruolo lo controlla la
// pagina.
func (b *Buste) RevocaLinkArtigiano(ctx context.Context, id int64, c audit.Contesto) error {
	return b.inTx(ctx, func(tx *sql.Tx, ora string) error {
		var v int64
		err := tx.QueryRowContext(ctx, `UPDATE buste SET versione_link_artigiano = versione_link_artigiano + 1, aggiornato_il = ?1
			WHERE id = ?2 AND cancellata_il IS NULL RETURNING versione_link_artigiano`, ora, id).Scan(&v)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrBustaNonTrovata
		}
		if err != nil {
			return err
		}
		return b.reg.Scrivi(ctx, tx, c, "repair.artisan_link_revoked", "repair", id, "ok", map[string]any{"version": v})
	})
}

// PaginaArtigiano è quello che la pagina dell'artigiano mostra (show.html.heex): il numero visibile
// senza «N.» (D-64 e D-82, NumeroNeiTesti), lo stato con le parole della pagina del cliente, la lavorazione e le foto per l'artigiano.
// Niente del cliente.
type PaginaArtigiano struct {
	ID          int64
	Numero      string
	Stato       string
	Descrizione string
	Foto        []Foto
	// numeroInterno è il numero salvato, per gli indirizzi delle foto della pagina storica.
	numeroInterno string
}

// proiezioneArtigiano è la SELECT difensiva di ArtisanLink: la busta id fuori dal cestino, solo se la
// versione dei suoi link è versione (D-190: un link di prima della revoca, del rientro o del cambio di
// artigiano è come una busta che non c'è).
func (b *Buste) proiezioneArtigiano(ctx context.Context, id, versione int64) (PaginaArtigiano, *int64, bool, error) {
	var p PaginaArtigiano
	var qr sql.NullString
	var oref sql.NullInt64
	var stato string
	err := b.d.Lettura.QueryRowContext(ctx, `SELECT id, numero, codice_qr, descrizione, stato, oreficeria_id
		FROM buste WHERE id = ? AND cancellata_il IS NULL AND versione_link_artigiano = ?`, id, versione).
		Scan(&p.ID, &p.numeroInterno, &qr, &p.Descrizione, &stato, &oref)
	if errors.Is(err, sql.ErrNoRows) {
		return PaginaArtigiano{}, nil, false, nil
	}
	if err != nil {
		return PaginaArtigiano{}, nil, false, err
	}
	// D-82 estesa alla pagina dell'artigiano (Stefano, 15/11/2026, slice 085): il numero dei testi, senza «N.».
	p.Numero = NumeroNeiTesti(qr.String, p.numeroInterno)
	p.Stato = etichetteStatoCliente[stato]
	return p, nullaIntero(oref), true, nil
}

// conFotoArtigiano mette nella pagina le foto visibili all'artigiano.
func (b *Buste) conFotoArtigiano(ctx context.Context, p *PaginaArtigiano, oref *int64) error {
	var err error
	p.Foto, err = b.VisibiliPer(ctx, BustaDellaFoto{ID: p.ID, OreficeriaID: oref}, PubblicoArtigiano)
	return err
}

// apriArtigiano è projection/2: la busta della rotta con il gettone, o niente.
func (b *Buste) apriArtigiano(ctx context.Context, idTesto, gettone string) (PaginaArtigiano, *int64, bool, error) {
	id, ok := idPositivo(idTesto)
	if !ok {
		return PaginaArtigiano{}, nil, false, nil
	}
	versione, ok := b.gettoneArtigianoValido(id, gettone)
	if !ok {
		return PaginaArtigiano{}, nil, false, nil
	}
	return b.proiezioneArtigiano(ctx, id, versione)
}

// PaginaArtigiano è show/2: la pagina di /artigiano/<id>?t=. ErrBustaNonTrovata per ogni rifiuto, con la
// riga repair.public_artisan_denied senza busta; riuscita, repair.public_artisan_viewed.
func (b *Buste) PaginaArtigiano(ctx context.Context, idTesto, gettone string, c audit.Contesto) (PaginaArtigiano, error) {
	p, oref, ok, err := b.apriArtigiano(ctx, idTesto, gettone)
	if err != nil {
		return PaginaArtigiano{}, err
	}
	return b.paginaArtigianoAperta(ctx, p, oref, ok, "repair.public_artisan_viewed", "repair.public_artisan_denied", c)
}

func (b *Buste) paginaArtigianoAperta(ctx context.Context, p PaginaArtigiano, oref *int64, ok bool, vista, rifiuto string, c audit.Contesto) (PaginaArtigiano, error) {
	if ok {
		// Una riga che non si scrive è il rifiuto (il ramo _error di show/2).
		if err := b.reg.Registra(ctx, c, vista, "repair", p.ID, "ok", nil); err == nil {
			if err := b.conFotoArtigiano(ctx, &p, oref); err != nil {
				return PaginaArtigiano{}, err
			}
			return p, nil
		}
	}
	_ = b.reg.Registra(ctx, c, rifiuto, "repair", "unknown", "ok", nil)
	return PaginaArtigiano{}, ErrBustaNonTrovata
}

// apriArtigianoStorica è legacy_projection/1 più verify_artisan/4: la busta del numero scritto (prima
// com'è, poi senza gli zeri davanti, fuori dal cestino: D-77, la busta «0046/26» importata «46/26») con
// la firma Flask sul numero scritto, quello che il Flask ha firmato. Solo su quello, come lo standalone
// (che cerca il numero esatto): a differenza di /stato, «/artigiano/046/26» con la firma di «46/26» è un
// rifiuto. E solo se il numero scritto è della busta (il salvato o esattamente il numero_import, slice
// 135): il gettone di una «0046/26» eliminata non apre la «46/26» di un altro cliente. La firma è sul numero
// scritto, quindi si controlla prima di cercare la busta: un gettone sbagliato non tocca il database (esame di
// sicurezza del 30/11/2026, slice 145).
func (b *Buste) apriArtigianoStorica(ctx context.Context, scritto, gettone string) (PaginaArtigiano, *int64, bool, error) {
	if !b.segretoFlask.VerificaArtigiano(scritto, gettone, b.o.Adesso().Unix()) {
		return PaginaArtigiano{}, nil, false, nil
	}
	s, ok, err := b.cercaStorica(ctx, scritto)
	if err != nil || !ok || !s.numeroDellaBusta(scritto) {
		return PaginaArtigiano{}, nil, false, err
	}
	// I link del Flask non sanno delle versioni: valgono solo per la versione 0 (D-190).
	return b.proiezioneArtigiano(ctx, s.id, 0)
}

// PaginaArtigianoStorica è legacy/2: la pagina di /artigiano/<busta>/<anno>?t= (scritto è
// «<busta>/<anno>» come arriva). ErrBustaNonTrovata per ogni rifiuto, con repair.legacy_artisan_denied
// senza busta; riuscita, repair.legacy_artisan_viewed.
func (b *Buste) PaginaArtigianoStorica(ctx context.Context, scritto, gettone string, c audit.Contesto) (PaginaArtigiano, error) {
	p, oref, ok, err := b.apriArtigianoStorica(ctx, scritto, gettone)
	if err != nil {
		return PaginaArtigiano{}, err
	}
	return b.paginaArtigianoAperta(ctx, p, oref, ok, "repair.legacy_artisan_viewed", "repair.legacy_artisan_denied", c)
}

// LeggiFotoArtigiano è photo/2: la foto foto (l'id come arriva) della busta della rotta, con il
// gettone della pagina, nella variante v. nil senza righe se il gettone non apre la busta; nil con la
// riga denied se la foto non c'è, è di un'altra busta o non è visibile all'artigiano.
func (b *Buste) LeggiFotoArtigiano(ctx context.Context, idTesto, gettone, foto string, v Variante, c audit.Contesto) (*MediaFoto, error) {
	if b.archivio == nil {
		return nil, ErrSenzaArchivio
	}
	p, oref, ok, err := b.apriArtigiano(ctx, idTesto, gettone)
	if err != nil || !ok {
		return nil, err
	}
	var f Foto
	trovata := false
	if fid, ok := idPositivo(foto); ok {
		if f, trovata, err = fotoDi(ctx, b.d.Lettura, p.ID, fid); err != nil {
			return nil, err
		}
	}
	return b.fotoPubblicaLetta(ctx, p.ID, oref, f, trovata, idRipulito(foto), PubblicoArtigiano, v, c)
}

// LeggiFotoArtigianoStorica è legacy_photo/2: la foto della busta del vecchio link per nome file
// (read_public_filename/5, photo_id «filename»).
func (b *Buste) LeggiFotoArtigianoStorica(ctx context.Context, scritto, gettone, file string, v Variante, c audit.Contesto) (*MediaFoto, error) {
	if b.archivio == nil {
		return nil, ErrSenzaArchivio
	}
	p, oref, ok, err := b.apriArtigianoStorica(ctx, scritto, gettone)
	if err != nil || !ok {
		return nil, err
	}
	f, trovata, err := fotoPerNome(ctx, b.d.Lettura, p.ID, file)
	if err != nil {
		return nil, err
	}
	return b.fotoPubblicaLetta(ctx, p.ID, oref, f, trovata, "filename", PubblicoArtigiano, v, c)
}

// fotoPubblicaLetta dà i byte della foto se è visibile al pubblico p (il cliente, l'artigiano, o l'oreficeria del
// lotto dalla 092), con la riga repair.public_photo_viewed (audit_public_read/6) scritta prima, o già scritta nella
// sua finestra (D-122, rigaFotoPubblica); una riga che non si scrive è un errore: niente byte (D-100).
func (b *Buste) fotoPubblicaLetta(ctx context.Context, busta int64, oref *int64, f Foto, trovata bool, fotoID any, p Pubblico, v Variante, c audit.Contesto) (*MediaFoto, error) {
	var m *MediaFoto
	if trovata && Visibile(BustaDellaFoto{ID: busta, OreficeriaID: oref}, f, p) {
		m = b.mediaDi(ctx, f, v)
	}
	k := chiaveRigaFoto{ip: c.IP, busta: busta, pubblico: p, esito: "denied"}
	dati := map[string]any{"photo_id": fotoID, "audience": string(p)}
	if v == VarianteMiniatura {
		dati["variant"] = string(VarianteMiniatura)
		if m != nil {
			dati["variant"] = string(m.Variante)
		}
	}
	if m != nil {
		k.esito, k.foto = "ok", f.ID
		k.variante, _ = dati["variant"].(string)
	}
	if err := b.rigaFotoPubblica(ctx, c, k, dati); err != nil {
		return nil, err
	}
	return m, nil
}
