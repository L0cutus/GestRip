package vendite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// Le foto pubbliche della garanzia /w/<token>/photos/<posizione> e /w/<token>/current/photos/<posizione> (slice 163,
// VEN-24, VEN-25 per le foto; piano T4.13 risposta F: D-100 e D-122 estese), come OnlineSales.read_public_photo/4 e
// SalePhotos.read_public/5 dello standalone a go-baseline:
//   - ogni lettura ricontrolla token e revisione con le stesse query della pagina e della versione aggiornata
//     (queryGaranzia e queryCorrente: sigillo, nessuna revoca, token_pubblico_scade_il > adesso, la vendita fuori dal
//     cestino nello stesso pezzo SQL, D-138); con /current la revisione è la corrente della vendita, solo se è aperta.
//     Un token di forma sbagliata non si cerca (scelta tecnica 9);
//   - la foto è fra quelle della **revisione** (visible/2 con :buyer: foto_revisioni_vendite, mai la tabella della bozza),
//     alla posizione scritta come la scrive to_string/1 di un intero (allaPosizione: «01» non è la 1); i byte si leggono
//     fuori da ogni transazione (read_public/5) e un file guasto è un rifiuto; il tipo è quello dei byte (image_type/1);
//   - la riga sale.public_photo_viewed (sale_revision, id della revisione servita, {"position": N}) o
//     sale.public_photo_denied (sale_revision, «unknown», nessun dato), attore «public» **senza indirizzo** come lo
//     standalone (che per le foto passa %{actor: "public"}), si scrive **prima** di dare i byte; se non si scrive, un
//     errore e niente byte (D-100: la pagina dà il 500 invece del 404 dello standalone);
//   - D-122 (estesa alle foto della garanzia): una riga «viewed» per revisione servita, posizione e indirizzo ogni
//     FinestraRigaFotoGaranzia; una riga «denied» per indirizzo ogni FinestraRigaFotoGaranzia, qualunque token o posizione
//     (la riga non dice altro che «unknown»: così chi prova token o posizioni a caso non riempie il registro). La finestra
//     si apre solo dopo una riga scritta davvero; sta in memoria (un riavvio la azzera: al più una riga in più).
// Nessun errore porta il token (nelle query va solo l'impronta) e l'audit non porta né il token né l'impronta.

// FinestraRigaFotoGaranzia è la finestra della D-122 per le foto della garanzia: la stessa delle foto delle buste
// (buste.FinestraRigaFoto, 15 minuti; TestRotteFotoGaranzia le tiene uguali).
const FinestraRigaFotoGaranzia = 15 * time.Minute

// chiaveRigaFotoGaranzia distingue le righe delle foto: per una foto servita la revisione servita e la posizione; per un
// rifiuto (esito «denied») revisione e posizione zero, cioè una riga per indirizzo.
type chiaveRigaFotoGaranzia struct {
	ip        string
	esito     string
	revisione int64
	posizione int64
}

// FotoGaranzia è read_public_photo/4 con SalePhotos.read_public/5 per il token e la posizione come arrivano dal percorso,
// dalla pagina del token (corrente false) o dalla sua versione aggiornata (corrente true); ip è l'indirizzo del cliente,
// solo per le finestre della D-122 (la riga non lo scrive). Dà la foto, oppure nil (rifiuto, con la sua riga); un errore
// (ErrSenzaArchivio, il database, la riga d'audit che non si scrive) vuol dire niente byte.
func (v *Vendite) FotoGaranzia(ctx context.Context, token, posizione string, corrente bool, ip string) (*FotoLetta, error) {
	if v.archivio == nil {
		return nil, ErrSenzaArchivio
	}
	f, rev, err := v.fotoDellaGaranzia(ctx, token, posizione, corrente)
	if err != nil {
		return nil, err
	}
	return v.serviFotoGaranzia(ctx, f, rev, ip, false)
}

// serviFotoGaranzia è la coda di read_public/5 (e di read_public_file/5 e read_public_filename/5 per i vecchi QR /g/,
// slice 165): la foto f della revisione rev (nil se la lettura è un rifiuto) si legge dall'archivio fuori da ogni
// transazione, un file guasto è un rifiuto, e la riga «viewed» o «denied» si scrive (con le finestre della D-122) prima di
// dare i byte. Il tipo è quello dei byte (image_type/1); con ripiego, se i byte non hanno una firma nota, quello della riga
// (image_type/2, come public_file_result/2 dello standalone per i vecchi QR).
func (v *Vendite) serviFotoGaranzia(ctx context.Context, f *Foto, rev int64, ip string, ripiego bool) (*FotoLetta, error) {
	var m *FotoLetta
	if f != nil {
		if b, err := v.archivio.Leggi(f.Chiave); err == nil {
			m = &FotoLetta{Byte: b, Tipo: media.TipoImmagine(b)}
			if ripiego {
				m.Tipo = media.TipoImmagineORegistrato(b, f.TipoMime)
			}
		}
	}
	c := audit.Contesto{Attore: "public"}
	if m == nil {
		return nil, v.rigaFotoGaranzia(ctx, c, chiaveRigaFotoGaranzia{ip: ip, esito: "denied"}, "sale.public_photo_denied", "unknown", nil)
	}
	k := chiaveRigaFotoGaranzia{ip: ip, esito: "ok", revisione: rev, posizione: f.Posizione}
	if err := v.rigaFotoGaranzia(ctx, c, k, "sale.public_photo_viewed", rev, map[string]any{"position": f.Posizione}); err != nil {
		return nil, err
	}
	return m, nil
}

// fotoDellaGaranzia cerca, in una transazione di sola lettura, la revisione del token (o la corrente della sua vendita) e
// la foto alla posizione: nil se il token o la revisione non si danno o la foto non c'è; dà anche l'id della revisione.
func (v *Vendite) fotoDellaGaranzia(ctx context.Context, token, posizione string, corrente bool) (*Foto, int64, error) {
	if !FormaToken(token) {
		return nil, 0, nil
	}
	tx, err := v.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	adesso := v.o.Adesso().UTC().Format(db.FormatoIstante)
	// Lo stato della garanzia non serve: il giorno «oggi» vuoto non cambia quale revisione si dà.
	_, rev, vendita, err := leggiProiezione(tx.QueryRowContext(ctx, queryGaranzia, ImprontaToken(token), adesso), "")
	if err == nil && corrente {
		_, rev, _, err = leggiProiezione(tx.QueryRowContext(ctx, queryCorrente, vendita, adesso), "")
	}
	if errors.Is(err, ErrGaranziaNonDisponibile) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	ff, err := elencoFoto(ctx, tx, queryFotoRev, rev)
	if err != nil {
		return nil, 0, err
	}
	f, ok := allaPosizione(ff, posizione)
	if !ok {
		return nil, 0, nil
	}
	return &f, rev, nil
}

// rigaFotoGaranzia scrive la riga della lettura, se la sua finestra non ne ha già una scritta da questo processo; nil vuol
// dire che la riga c'è. Il lucchetto della finestra tiene insieme controllo e scrittura (letture insieme: una riga); un
// errore lascia la finestra chiusa, così la lettura dopo riprova.
func (v *Vendite) rigaFotoGaranzia(ctx context.Context, c audit.Contesto, k chiaveRigaFotoGaranzia, azione string, id any,
	dati map[string]any) error {
	f := v.righeFotoGaranzia.prendi(k, v.o.Adesso())
	defer v.righeFotoGaranzia.lascia(f)
	f.mu.Lock()
	defer f.mu.Unlock()
	adesso := v.o.Adesso()
	if nellaFinestra(f.scritta, adesso, FinestraRigaFotoGaranzia) {
		return nil
	}
	if err := v.reg.Registra(ctx, c, azione, "sale_revision", id, k.esito, dati); err != nil {
		return err
	}
	f.scritta = adesso
	return nil
}
