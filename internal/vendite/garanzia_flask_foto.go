package vendite

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
)

// Le foto dei vecchi QR della garanzia del Flask, /g/<id>/foto/<nome file> (slice 165, VEN-29; piano T4.13 risposta F:
// D-100 e D-122 estese anche a queste), come OnlineSales.read_legacy_public_photo_filename/5 e read_legacy_public_photo/5
// con SalePhotos.read_public_filename/5 e read_public_file/5, e la griglia della pagina /g/ come legacy_photos/2 e
// legacy_public_photos/1 dello standalone a go-baseline:
//   - due forme sulla stessa rotta. Se sig c'è come testo (param/2, anche vuoto) conta **solo** sig: la firma sul testo
//     «vendite/<id>:<nome file>:<exp>» (firmeflask.VerificaFotoVendita, 32 esadecimali minuscoli, exp ≥ adesso) e la foto
//     si cerca per **nome del file** originale (la prima nell'ordine delle posizioni, Enum.find/2). Altrimenti la forma
//     vecchia ?t=&exp=: la firma della garanzia (VerificaGaranzia) e il nome letto come **posizione**, scritta come la scrive
//     to_string/1 (allaPosizione, come le /w/). In tutte e due l'id del percorso si legge come Id.positive/1 (IdFlask) e
//     nessuna query parte prima che la firma sia buona;
//   - ogni lettura ricontrolla le condizioni della pagina /g/ (queryFlask: vendita per id_flask, fuori dal cestino, accesso
//     storico acceso, revisione corrente sigillata e non revocata, senza ripiego): solo le foto di quella revisione
//     (foto_revisioni_vendite), mai la bozza né una revisione vecchia;
//   - i byte, le righe e le finestre sono quelli delle foto /w/ (serviFotoGaranzia): sale.public_photo_viewed con la
//     posizione o sale.public_photo_denied su «unknown», attore «public» senza indirizzo, prima dei byte; il tipo dai byte
//     con il ripiego sul tipo della riga (image_type/2). Né sig né t né exp finiscono in un errore, in una query o
//     nell'audit.

// DurataFotoFlask è la validità delle firme che la pagina /g/ mette sulle sue foto (legacy_photos/2: adesso + 3600).
const DurataFotoFlask = 3600

// FotoFlask è una foto della griglia della pagina /g/: la posizione, il nome del file e la firma sig sul nome; con
// PerPosizione (D-162: il nome si ripete fra le foto della revisione) la firma è invece la t della garanzia e il link va
// alla posizione.
type FotoFlask struct {
	Posizione    int64
	NomeFile     string
	Firma        string
	PerPosizione bool
}

// CredenzialeFotoFlask sono i parametri della query di una foto /g/ come arrivano (param/2: "" se mancano). ConSig dice se
// sig c'è come testo: allora si guarda solo sig.
type CredenzialeFotoFlask struct {
	Sig    string
	ConSig bool
	T, Exp string
}

// fotoDellaPaginaFlask mette nella pagina /g/ di g le foto della revisione rev con le firme sul nome per la vendita del
// Flask n, che scadono adesso + DurataFotoFlask. Come legacy_photos/2, che firma con l'id del percorso com'è
// (sign_sale_photo/4 con positive_decimal/1: solo cifre ASCII), un id scritto con il segno («+4711») apre la pagina
// (Id.positive/1) ma non dà firme: i link escono con «sig=» vuoto e le foto sono il rifiuto.
//
// D-162 (Stefano, 06/12/2026, voce 30; slice 167): lo standalone chiama «photo.jpg» ogni foto caricata col programma
// nuovo e cerca la foto per nome (la prima), quindi due foto con lo stesso nome mostrerebbero la stessa. Quando il nome
// si ripete fra le foto della revisione, il Go firma quella foto con la forma vecchia ?t=…&exp=… (la firma della
// garanzia, con la stessa scadenza) e il link va alla posizione, che la rotta delle foto accetta già. Le foto con un nome
// unico (quelle importate dal Flask) restano col sig sul nome. Con il segno nel percorso nessuna firma, neanche t.
func (v *Vendite) fotoDellaPaginaFlask(ctx context.Context, q interrogatore, g *PaginaGaranzia, id string, n, rev, adesso int64) error {
	ff, err := elencoFoto(ctx, q, queryFotoRev, rev)
	if err != nil {
		return err
	}
	scad := adesso + DurataFotoFlask
	g.ScadenzaFotoFlask = strconv.FormatInt(scad, 10)
	firmabile := soloCifre(id)
	quanti := map[string]int{}
	for _, f := range ff {
		quanti[f.NomeFile]++
	}
	for _, f := range ff {
		x := FotoFlask{Posizione: f.Posizione, NomeFile: f.NomeFile, PerPosizione: quanti[f.NomeFile] > 1}
		switch {
		case !firmabile:
		case x.PerPosizione:
			x.Firma = v.segretoFlask.FirmaGaranzia(n, scad)
		default:
			x.Firma = v.segretoFlask.FirmaFotoVendita(n, f.NomeFile, scad)
		}
		g.FotoFlask = append(g.FotoFlask, x)
	}
	return nil
}

// soloCifre è decimal/1 di LegacyPublicLinks: almeno una cifra ASCII e nient'altro (\A[0-9]+\z).
func soloCifre(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// FotoGaranziaFlask è legacy_photo/2 per l'id e il nome del file come arrivano dal percorso, con la credenziale della
// query; ip è l'indirizzo del cliente, solo per le finestre della D-122 (la riga non lo scrive). Dà la foto, oppure nil
// (rifiuto, con la sua riga); un errore (ErrSenzaArchivio, il database, la riga d'audit che non si scrive) vuol dire niente
// byte.
func (v *Vendite) FotoGaranziaFlask(ctx context.Context, id, nome string, c CredenzialeFotoFlask, ip string) (*FotoLetta, error) {
	if v.archivio == nil {
		return nil, ErrSenzaArchivio
	}
	f, rev, err := v.fotoDelVecchioQR(ctx, id, nome, c)
	if err != nil {
		return nil, err
	}
	return v.serviFotoGaranzia(ctx, f, rev, ip, true)
}

// fotoDelVecchioQR verifica la firma della forma usata e cerca, in una transazione di sola lettura, la revisione corrente
// della vendita del Flask e la foto per nome (sig) o per posizione (t): nil se la firma non è buona, la revisione non si dà
// o la foto non c'è; dà anche l'id della revisione.
func (v *Vendite) fotoDelVecchioQR(ctx context.Context, id, nome string, c CredenzialeFotoFlask) (*Foto, int64, error) {
	n, ok := IdFlask(id)
	if !ok {
		return nil, 0, nil
	}
	adesso := v.o.Adesso().Unix()
	if c.ConSig {
		ok = v.segretoFlask.VerificaFotoVendita(n, nome, c.Sig, c.Exp, adesso)
	} else {
		ok = v.segretoFlask.VerificaGaranzia(n, c.T, c.Exp, adesso)
	}
	if !ok {
		return nil, 0, nil
	}
	tx, err := v.d.Lettura.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback() }() // sola lettura: niente da confermare
	_, rev, _, err := leggiProiezione(tx.QueryRowContext(ctx, queryFlask, n), "")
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
	var f Foto
	if c.ConSig {
		f, ok = colNome(ff, nome)
	} else {
		f, ok = allaPosizione(ff, posizioneDi(nome))
	}
	if !ok {
		return nil, 0, nil
	}
	return &f, rev, nil
}

// colNome è Enum.find(photos, &(&1.original_filename == filename)): la prima foto con quel nome, nell'ordine delle
// posizioni.
func colNome(ff []Foto, nome string) (Foto, bool) {
	for _, f := range ff {
		if f.NomeFile == nome {
			return f, true
		}
	}
	return Foto{}, false
}

// posizioneDi è il nome del file letto come posizione: to_string/1 di una stringa è la stringa stessa.
func posizioneDi(nome string) string { return nome }
