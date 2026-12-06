package vendite

import (
	"context"
	"errors"
	"strconv"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/firmeflask"
)

// La pagina dei vecchi QR della garanzia del Flask, /g/<id>?t=…&exp=… (slice 164, VEN-28, VEN-30 per /g/; piano T4.13
// scelte tecniche 2 e 10; D-138, D-160), come OnlineSales.get_legacy_public_sale/4, legacy_revision/3 e
// legacy_current_revision/1 dello standalone a go-baseline:
//   - l'id del percorso si legge come Id.positive/1 (IdFlask: un intero positivo che sta in 64 bit, con il «+» e gli zeri
//     davanti ammessi); la firma t si verifica con il segreto Flask sul testo «garanzia:<id>:<exp>» (firmeflask,
//     verify_warranty/5: 32 esadecimali minuscoli, confronto a tempo costante, exp solo cifre e valido finché exp ≥
//     adesso in secondi Unix). Senza segreto ogni /g/ è rifiutato. Nessuna query prima che la firma sia buona;
//   - la vendita si cerca **solo** per vendite.id_flask (sales.legacy_id), mai per la tabella delle corrispondenze
//     dell'import (scelta tecnica 2, TestRottePubblicheSenzaCorrispondenze): dopo un'eliminazione definitiva la riga resta
//     con l'id di una vendita che non c'è più, e il QR dà il rifiuto. Fuori dal cestino (D-138), con l'accesso storico
//     acceso (accesso_flask_spento_il vuoto, legacy_access_disabled_at), e la sua revisione corrente (la sigillata più
//     alta, current_revision/2) non revocata. La scadenza del token /w/ non conta: conta l'exp del QR;
//   - mostra sempre la revisione corrente e lo stato attuale della vendita: mai Sostituita, mai CorrenteAperta (la pagina
//     /g/ non ha il link alla versione corrente). Le foto della griglia sono quelle della revisione
//     corrente con la firma sul nome del file (FotoFlask, slice 165, garanzia_flask_foto.go);
//   - nella stessa transazione la riga sale.legacy_public_viewed (sale_revision, id della revisione mostrata, nessun dato,
//     attore «public» e indirizzo) o sale.legacy_public_denied (sale_revision, «unknown», nessun dato), come
//     audit_or_rollback/5: se la riga non si scrive, la pagina non esce. **D-160**: la riga della pagina vista si scrive una
//     volta per vendita (la chiave è l'id_flask, uno per vendita: indice unico vendite_id_flask), indirizzo e
//     FinestraRigaGaranzia; ogni rifiuto scrive sempre la sua;
//   - ogni rifiuto è ErrGaranziaNonDisponibile; un guasto è il suo errore. Né la firma né la scadenza finiscono in un
//     errore, in una query o nell'audit.

// ConSegretoFlask dà alle vendite il segreto Flask (firmeflask.Leggi) per i vecchi QR /g/; senza, ogni /g/ è rifiutato,
// come lo standalone senza LEGACY_WARRANTY_SECRET_FILE (VEN-30).
func (v *Vendite) ConSegretoFlask(s firmeflask.Segreto) *Vendite {
	v.segretoFlask = s
	return v
}

// IdFlask legge l'id del percorso /g/<id> come Id.positive/1 (Integer.parse/1 per intero, poi 0 < id ≤ 2⁶³−1): cifre
// decimali con il segno «+» facoltativo e gli zeri davanti ammessi; niente spazi, punti, «_», «-», né numeri oltre int64.
// strconv.ParseInt in base 10 legge le stesse stringhe (misurato nell'immagine Elixir dello standalone, ricevuta 164).
func IdFlask(s string) (int64, bool) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// queryFlask è legacy_current_revision/1 in un solo pezzo SQL: la vendita con quell'id_flask, fuori dal cestino, con
// l'accesso storico acceso, e la sua revisione sigillata più alta, se non è revocata (nessun ripiego su una più vecchia).
// Nessun filtro sulla scadenza del token /w/.
const queryFlask = `SELECT ` + colonneGaranzia + `
	(SELECT max(x.numero_revisione) FROM revisioni_vendite x JOIN sigilli_revisioni_vendite y ON y.revisione_vendita_id = x.id
		WHERE x.vendita_id = r.vendita_id), r.vendita_id
	FROM vendite v
	JOIN revisioni_vendite r ON r.vendita_id = v.id
	JOIN sigilli_revisioni_vendite s ON s.revisione_vendita_id = r.id
	WHERE v.id_flask = ? AND v.cancellata_il IS NULL AND v.accesso_flask_spento_il IS NULL
	AND r.numero_revisione = (SELECT max(x.numero_revisione) FROM revisioni_vendite x
		JOIN sigilli_revisioni_vendite y ON y.revisione_vendita_id = x.id WHERE x.vendita_id = r.vendita_id)
	AND NOT EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.revisione_vendita_id = r.id)`

// chiaveRigaFlask distingue le finestre dei vecchi QR (D-160): l'id_flask (una vendita) e l'indirizzo.
type chiaveRigaFlask struct {
	id int64
	ip string
}

// PaginaGaranziaFlask è get_legacy_public_sale/4 con legacy/2: id, firma (t) e scadenza (exp) come arrivano (""
// se mancano), con il contesto della richiesta (attore «public» e indirizzo). Dà la proiezione pubblica della revisione
// corrente della vendita, oppure ErrGaranziaNonDisponibile, o l'errore del database (anche la riga d'audit che non si
// scrive). Niente esce senza la riga dovuta.
func (v *Vendite) PaginaGaranziaFlask(ctx context.Context, id, firma, scad string, c audit.Contesto) (PaginaGaranzia, error) {
	n, ok := IdFlask(id)
	valida := ok && v.segretoFlask.VerificaGaranzia(n, firma, scad, v.o.Adesso().Unix())
	var fin *finestraRiga
	if valida {
		// Come garanzia/4: la finestra si prende prima della transazione e tiene insieme controllo e scrittura. Solo con
		// la firma buona, così chi prova a caso non riempie la memoria.
		fin = v.righeFlask.prendi(chiaveRigaFlask{id: n, ip: c.IP}, v.o.Adesso())
		defer v.righeFlask.lascia(fin)
		fin.mu.Lock()
		defer fin.mu.Unlock()
	}
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return PaginaGaranzia{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	adesso := v.o.Adesso()
	g, rev := PaginaGaranzia{}, int64(0)
	err = ErrGaranziaNonDisponibile
	if valida {
		g, rev, _, err = leggiProiezione(tx.QueryRowContext(ctx, queryFlask, n), clock.DataDi(adesso).String())
		if err == nil {
			err = v.fotoDellaPaginaFlask(ctx, tx, &g, id, n, rev, adesso.Unix())
		}
	}
	switch {
	case errors.Is(err, ErrGaranziaNonDisponibile):
		if err := v.reg.Scrivi(ctx, tx, c, "sale.legacy_public_denied", "sale_revision", "unknown", "denied", nil); err != nil {
			return PaginaGaranzia{}, err
		}
		if err := tx.Commit(); err != nil {
			return PaginaGaranzia{}, err
		}
		return PaginaGaranzia{}, ErrGaranziaNonDisponibile
	case err != nil:
		return PaginaGaranzia{}, err
	}
	// Sempre la corrente: queryFlask dà solo la sigillata più alta, quindi Sostituita è già falso; il link alla corrente no.
	g.Sostituita, g.CorrenteAperta = false, false
	if nellaFinestraGaranzia(fin.scritta, adesso) {
		return g, nil // la riga di questa vendita e di questo indirizzo c'è già (D-160)
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.legacy_public_viewed", "sale_revision", rev, "ok", nil); err != nil {
		return PaginaGaranzia{}, err
	}
	if err := tx.Commit(); err != nil {
		return PaginaGaranzia{}, err
	}
	fin.scritta = adesso
	return g, nil
}
