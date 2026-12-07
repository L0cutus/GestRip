package buste

// Il caricamento del logo del negozio (slice 171, ADM-05): Branding.replace/3 e Branding.preferences/0 dello standalone
// (go-baseline, lib/gestrip_standalone/branding.ex) per BrandingController.update/2.
//   - La scelta non si rifiuta mai: modalità sconosciuta, colore che non è «#rrggbb» (con le maiuscole com'erano) e
//     margine illeggibile valgono i predefiniti; il margine è Float.parse/1 per intero, troncato e portato in 0-30.
//   - Il disegno (logo JPEG e icone PNG) è del figlio delle immagini (imaging.Lavoratore.Marchio, con i limiti dello
//     script), fuori dal lucchetto, come render/2 prima di store/3. Qualunque cosa il figlio non dia, rifiuto o limiti,
//     è ErrLogoNonImmagine: lo script esce con 1 anche quando lo fermano i limiti (la D-48 vale per le foto). Solo un
//     figlio che non parte (eseguibile mancante, System.cmd con :enoent) è ErrLogoFiglioNonPartito, il 500.
//   - Tutto o niente sotto il lucchetto dei media (MediaStore.with_lock): i tre file nell'archivio, poi in una
//     transazione le tre righe di immagini_negozio (una per tipo, sostituita), le tre impostazioni logo_*, la riga
//     «branding.updated» e in coda di cancellazione le chiavi vecchie che il nuovo logo non usa. Se qualcosa non riesce
//     la transazione si annulla e le chiavi appena scritte vanno in coda (queue_deletions(keys)): la pulizia toglie
//     quelle che nessuna riga usa. ErrLogoNonSalvato.

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"strconv"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
)

// Le impostazioni della scelta del logo (le chiavi di settings dello standalone).
const (
	ChiaveLogoModalita = "logo_modalita"
	ChiaveLogoSfondo   = "logo_sfondo"
	ChiaveLogoMargine  = "logo_margine"
)

// I predefiniti di Branding (@default_mode, @default_background).
const (
	logoModalitaPredefinita = imaging.ModalitaCentratoSfondo
	logoSfondoPredefinito   = "#FFFFFF"
)

// Gli errori del caricamento, con i nomi dello standalone.
var (
	// ErrLogoNonImmagine è {:error, :invalid_image}: il disegno non ha dato le tre immagini.
	ErrLogoNonImmagine = errors.New("buste: il logo non è un'immagine ammessa")
	// ErrLogoNonSalvato è {:error, :storage_failed}: l'archivio o il database non hanno salvato il logo (anche
	// senza archivio o senza disegnatore).
	ErrLogoNonSalvato = errors.New("buste: logo non salvato")
	// ErrLogoFiglioNonPartito è il figlio delle immagini che non parte (System.cmd che solleva con :enoent nello
	// standalone): non è un rifiuto dell'immagine, è il 500. inventario: ADM-05
	ErrLogoFiglioNonPartito = errors.New("buste: il disegno del logo non è partito")
)

// DisegnatoreMarchio disegna il logo e le icone (imaging.Lavoratore, o il disegno nel processo nei test).
type DisegnatoreMarchio interface {
	Marchio(ctx context.Context, in []byte, s imaging.SceltaMarchio) (imaging.Marchio, error)
}

// ConMarchio dà alle buste il disegnatore del logo (l'archivio è quello di ConFoto).
func (b *Buste) ConMarchio(d DisegnatoreMarchio) *Buste {
	b.marchio = d
	return b
}

// ModuloLogo sono i campi modalita, sfondo e margine del modulo: nil è un campo che manca o che non è un testo.
type ModuloLogo struct {
	Modalita, Sfondo, Margine *string
}

// SceltaLogo è la scelta applicata (o ricordata): modalità, sfondo e margine riportati.
type SceltaLogo struct {
	Modalita string
	Sfondo   string
	Margine  int
}

var (
	reSfondoLogo = regexp.MustCompile(`\A#[0-9A-Fa-f]{6}\z`)
	// reFloat è quello che Float.parse/1 legge per intero: segno, cifre, decimali dopo il punto, esponente.
	reFloat = regexp.MustCompile(`\A[+-]?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?\z`)
)

// modalitaLogo è mode/1.
func modalitaLogo(v *string) string {
	if v != nil && slices.Contains(imaging.ModalitaMarchio, *v) {
		return *v
	}
	return logoModalitaPredefinita
}

// sfondoLogo è background/1.
func sfondoLogo(v *string) string {
	if v != nil && reSfondoLogo.MatchString(*v) {
		return *v
	}
	return logoSfondoPredefinito
}

// margineLogo è margin/1: Float.parse/1 senza resto, troncato, portato in 0…30; altrimenti 0. Un numero oltre il
// massimo dei float (ErrRange: «1e400», «2e308») è 0 come il :error di Float.parse/1; anche uno di 309 cifre senza
// esponente, che nello standalone solleva ArgumentError (il 500): qui non si copia il crash. inventario: ADM-05
func margineLogo(v *string) int {
	if v == nil || !reFloat.MatchString(*v) {
		return 0
	}
	f, err := strconv.ParseFloat(*v, 64)
	if err != nil {
		return 0
	}
	switch {
	case f >= imaging.MargineMassimoMarchio:
		return imaging.MargineMassimoMarchio
	case f <= 0:
		return 0
	}
	return int(f)
}

func sceltaDi(m ModuloLogo) SceltaLogo {
	return SceltaLogo{Modalita: modalitaLogo(m.Modalita), Sfondo: sfondoLogo(m.Sfondo), Margine: margineLogo(m.Margine)}
}

// PreferenzeLogo è Branding.preferences/0: la scelta ricordata, con i predefiniti e le stesse regole per i valori
// salvati.
func (b *Buste) PreferenzeLogo(ctx context.Context) (SceltaLogo, error) {
	var m ModuloLogo
	for _, c := range []struct {
		chiave string
		campo  **string
	}{{ChiaveLogoModalita, &m.Modalita}, {ChiaveLogoSfondo, &m.Sfondo}, {ChiaveLogoMargine, &m.Margine}} {
		v, ok, err := b.impostazione(ctx, b.d.Lettura, c.chiave)
		if err != nil {
			return SceltaLogo{}, err
		}
		if ok {
			*c.campo = &v
		}
	}
	return sceltaDi(m), nil
}

// immagineLogo è un'immagine del logo da salvare: tipo, nome del file e tipo MIME di Branding.decode/1.
type immagineLogo struct {
	tipo, nome, mime string
	byte             []byte
}

// SostituisciLogo è Branding.replace/3: dall'immagine in, con la scelta del modulo riportata, il logo e le due icone,
// salvati tutti o nessuno. Dà la scelta applicata; ErrLogoNonImmagine, ErrLogoNonSalvato o l'errore del contesto.
func (b *Buste) SostituisciLogo(ctx context.Context, in []byte, m ModuloLogo, c audit.Contesto) (SceltaLogo, error) {
	s := sceltaDi(m)
	if b.archivio == nil || b.marchio == nil {
		return SceltaLogo{}, ErrLogoNonSalvato
	}
	disegno, err := b.marchio.Marchio(ctx, in, imaging.SceltaMarchio{Modalita: s.Modalita, Sfondo: s.Sfondo, Margine: s.Margine})
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return SceltaLogo{}, ctx.Err()
	case imaging.NonPartito(err):
		// inventario: ADM-05
		return SceltaLogo{}, errors.Join(ErrLogoFiglioNonPartito, err)
	default:
		return SceltaLogo{}, errors.Join(ErrLogoNonImmagine, err)
	}
	immagini := []immagineLogo{
		{TipoLogo, "logo.jpg", "image/jpeg", disegno.Logo},
		{TipoIcona192, "icon-192.png", "image/png", disegno.Icona192},
		{TipoIcona512, "icon-512.png", "image/png", disegno.Icona512},
	}
	chiavi := make([]string, len(immagini))
	for i, im := range immagini {
		h := sha256.Sum256(im.byte)
		chiavi[i] = hex.EncodeToString(h[:])
	}
	err = b.archivio.ConLucchetto(func() error {
		for _, im := range immagini {
			if _, err := b.archivio.SalvaConLucchetto(im.byte); err != nil {
				return err
			}
		}
		return b.scriviLogo(ctx, immagini, chiavi, s, c)
	})
	if err != nil {
		// Le chiavi scritte prima del guasto non sono di nessuna riga: in coda, la pulizia tiene quelle che il logo in uso
		// usa ancora. Se nemmeno la coda si scrive, restano file senza riga, che la raccolta degli orfani trova.
		t, _ := b.adesso()
		if errCoda := media.Accoda(context.WithoutCancel(ctx), b.d.Scrittura, chiavi, t); errCoda != nil {
			err = errors.Join(err, errCoda)
		}
		return SceltaLogo{}, errors.Join(ErrLogoNonSalvato, err)
	}
	return s, nil
}

// scriviLogo è put_set!/3 nella transazione: le tre righe (sostituite per tipo), le tre impostazioni, l'audit e le chiavi
// vecchie che il nuovo logo non usa in coda di cancellazione.
func (b *Buste) scriviLogo(ctx context.Context, immagini []immagineLogo, chiavi []string, s SceltaLogo, c audit.Contesto) error {
	return b.inTransazioneTx(ctx, func(tx *sql.Tx, ora string) error {
		vecchie, err := chiaviImmaginiNegozio(ctx, tx)
		if err != nil {
			return err
		}
		for i, im := range immagini {
			h := sha256.Sum256(im.byte)
			if _, err := tx.ExecContext(ctx, `INSERT INTO immagini_negozio (tipo, chiave, nome_file, tipo_mime, byte, sha256, importata_il)
				VALUES (?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT (tipo) DO UPDATE SET chiave = excluded.chiave, nome_file = excluded.nome_file,
					tipo_mime = excluded.tipo_mime, byte = excluded.byte, sha256 = excluded.sha256, importata_il = excluded.importata_il`,
				im.tipo, chiavi[i], im.nome, im.mime, len(im.byte), h[:], ora); err != nil {
				return err
			}
		}
		for _, r := range [][2]string{{ChiaveLogoModalita, s.Modalita}, {ChiaveLogoSfondo, s.Sfondo}, {ChiaveLogoMargine, strconv.Itoa(s.Margine)}} {
			if err := b.salvaImpostazione(ctx, tx, r[0], r[1], ora); err != nil {
				return err
			}
		}
		if err := b.reg.Scrivi(ctx, tx, c, "branding.updated", "branding", "logo", "ok",
			map[string]any{"modalita": s.Modalita, "sfondo": s.Sfondo, "margine": s.Margine}); err != nil {
			return err
		}
		var via []string
		for _, k := range vecchie {
			if !slices.Contains(chiavi, k) {
				via = append(via, k)
			}
		}
		t, _ := b.adesso()
		return media.Accoda(ctx, tx, via, t)
	})
}

// chiaviImmaginiNegozio sono le chiavi delle righe di immagini_negozio (le vecchie, prima della sostituzione).
func chiaviImmaginiNegozio(ctx context.Context, tx *sql.Tx) ([]string, error) {
	r, err := tx.QueryContext(ctx, `SELECT chiave FROM immagini_negozio`)
	if err != nil {
		return nil, err
	}
	var v []string
	for r.Next() {
		var k string
		if err := r.Scan(&k); err != nil {
			_ = r.Close()
			return nil, err
		}
		v = append(v, k)
	}
	return v, errors.Join(r.Err(), r.Close())
}
