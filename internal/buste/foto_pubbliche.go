package buste

import (
	"context"
	"errors"

	"github.com/L0cutus/gestrip/internal/audit"
)

// Le foto della pagina del cliente (CLI-04), come photo/2 di PublicRepairController e
// read_public_media/5 di RepairPhotos dello standalone (go-baseline): il link apre la busta come
// la pagina (bustaDelToken), il pubblico è chi ha il link («orefice» su una busta B2B, «customer»
// altrimenti), la visibilità si chiede una volta con Visibile prima di guardare la variante. Ogni
// lettura di una busta trovata scrive la riga repair.public_photo_viewed («ok» o «denied»); un link
// che non apre niente non scrive niente, come lo standalone (Workshop.get_public_repair/1 è nil e
// read_public_media non parte).

// pubblico è audience/1 del controller.
func (t bustaDelToken) pubblico() Pubblico {
	if Classificazione(t.oreficeriaID) == ClasseEsterna {
		return PubblicoOreficeria
	}
	return PubblicoCliente
}

// LeggiFotoCliente dà la foto foto (l'id come arriva dall'indirizzo) nella variante v per il link
// token; nil se il link non apre niente, la foto non c'è, è di un'altra busta, non è visibile a chi
// ha il link o ha il file guasto. Un errore vuol dire che la riga d'audit non si è scritta: niente
// byte.
func (b *Buste) LeggiFotoCliente(ctx context.Context, token, foto string, v Variante, c audit.Contesto) (*MediaFoto, error) {
	if b.archivio == nil {
		return nil, ErrSenzaArchivio
	}
	t, err := b.bustaDelToken(ctx, token)
	if errors.Is(err, ErrBustaNonTrovata) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// I byte prima dell'audit, come lo standalone: la riga è una INSERT da sola, dopo (o già scritta nella
	// sua finestra, D-122).
	var f Foto
	trovata := false
	if fid, ok := idPositivo(foto); ok {
		if f, trovata, err = fotoDi(ctx, b.d.Lettura, t.id, fid); err != nil {
			return nil, err
		}
	}
	return b.fotoPubblicaLetta(ctx, t.id, t.oreficeriaID, f, trovata, idRipulito(foto), t.pubblico(), v, c)
}
