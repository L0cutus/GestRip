package buste

// Le immagini del negozio in lettura (slice 170, ADM-05): il logo e le due icone dell'app, come
// Branding.read/1, Branding.verify/1 e Branding.logo_version/0 dello standalone (go-baseline). La riga di
// immagini_negozio (dall'import, o dal caricamento della 171) dice la chiave, il tipo, la dimensione e lo
// SHA-256; i byte stanno nell'archivio dei media sotto la chiave. A ogni lettura i byte si rileggono e si
// confrontano con la riga: un file cambiato o che manca è un'immagine guasta, mai byte serviti.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
)

// I tre tipi di immagini_negozio (branding_assets.kind).
const (
	TipoLogo     = "logo"
	TipoIcona192 = "icon_192"
	TipoIcona512 = "icon_512"
)

// ErrImmagineGuasta è {:error, :corrupt_asset}: la riga c'è ma i byte non si leggono o non sono quelli
// salvati (o le buste non hanno l'archivio dei media).
var ErrImmagineGuasta = errors.New("buste: immagine del negozio guasta")

// ImmagineNegozio è un'immagine letta e controllata.
type ImmagineNegozio struct {
	Byte     []byte
	TipoMime string // image/jpeg o image/png (CHECK della tabella)
	Chiave   string
}

// LeggiImmagineNegozio legge l'immagine tipo: ok falso se il negozio non ce l'ha (o il tipo non è dei tre:
// read(_kind) è :not_found); ErrImmagineGuasta se la riga c'è ma i byte no. I byte si cercano solo per
// chiave nell'archivio (media.Archivio.Leggi: forma della chiave, file regolare senza seguire link,
// dimensione, SHA-256 uguale alla chiave), poi si confrontano anche con la dimensione e lo SHA-256 della riga.
func (b *Buste) LeggiImmagineNegozio(ctx context.Context, tipo string) (ImmagineNegozio, bool, error) {
	if tipo != TipoLogo && tipo != TipoIcona192 && tipo != TipoIcona512 {
		return ImmagineNegozio{}, false, nil
	}
	var (
		chiave, mime string
		dimensione   int64
		impronta     []byte
	)
	err := b.d.Lettura.QueryRowContext(ctx, `SELECT chiave, tipo_mime, byte, sha256 FROM immagini_negozio WHERE tipo = ?`, tipo).
		Scan(&chiave, &mime, &dimensione, &impronta)
	if errors.Is(err, sql.ErrNoRows) {
		return ImmagineNegozio{}, false, nil
	}
	if err != nil {
		return ImmagineNegozio{}, false, err
	}
	if b.archivio == nil {
		return ImmagineNegozio{}, false, ErrImmagineGuasta
	}
	dati, err := b.archivio.Leggi(chiave)
	if err != nil {
		return ImmagineNegozio{}, false, ErrImmagineGuasta
	}
	h := sha256.Sum256(dati)
	if int64(len(dati)) != dimensione || !bytes.Equal(h[:], impronta) || hex.EncodeToString(h[:]) != chiave {
		return ImmagineNegozio{}, false, ErrImmagineGuasta
	}
	return ImmagineNegozio{Byte: dati, TipoMime: mime, Chiave: chiave}, true, nil
}

// VersioneLogo è Branding.logo_version/0: i primi 12 caratteri della chiave del logo, "" senza logo. Va
// nell'indirizzo del logo come ?v= dove la pagina deve mostrare subito quello nuovo (la sezione del logo
// nelle impostazioni, slice 171): la cache del browser è di 5 minuti.
func (b *Buste) VersioneLogo(ctx context.Context) (string, error) {
	var chiave string
	err := b.d.Lettura.QueryRowContext(ctx, `SELECT chiave FROM immagini_negozio WHERE tipo = ?`, TipoLogo).Scan(&chiave)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return chiave[:12], nil
}
