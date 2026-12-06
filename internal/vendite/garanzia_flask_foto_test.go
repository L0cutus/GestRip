package vendite

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/media"
)

// Le foto dei vecchi QR della garanzia del Flask, /g/<id>/foto/<nome file> (slice 165, VEN-29; D-100 e D-122 estese dalla
// risposta F del piano T4.13), come OnlineSales.read_legacy_public_photo_filename/5 e read_legacy_public_photo/5 con
// SalePhotos.read_public_filename/5 e read_public_file/5 dello standalone a go-baseline. Segreto, dati, immagini e token
// inventati.

// firmaFotoFlask è la firma del link di una foto della pagina /g/ scritta qui a mano (come sign_photo/3 del test dello
// standalone): HMAC-SHA256 di «vendite/<id>:<nome>:<exp>», primi 32 esadecimali minuscoli.
func firmaFotoFlask(id, nome, exp string) string {
	m := hmac.New(sha256.New, []byte(segretoFlaskProva))
	m.Write([]byte("vendite/" + id + ":" + nome + ":" + exp))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// conSig e conT sono le due forme del link: ?sig=&exp= (il nome del file) e ?t=&exp= (la firma della garanzia, il nome
// letto come posizione).
func conSig(sig, exp string) CredenzialeFotoFlask {
	return CredenzialeFotoFlask{Sig: sig, ConSig: true, Exp: exp}
}

func conT(t, exp string) CredenzialeFotoFlask { return CredenzialeFotoFlask{T: t, Exp: exp} }

// mettiFotoRevisioneNome è mettiFotoRevisione con il nome del file della riga.
func (p provaFoto) mettiFotoRevisioneNome(t *testing.T, rev, pos int64, b []byte, tipo, nome string) {
	t.Helper()
	k, err := p.archivio.Salva(b)
	if err != nil {
		t.Fatal(err)
	}
	var trigger string
	if err := p.d.Lettura.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'trigger' AND name = 'foto_revisioni_vendite_solo_aperte'`).
		Scan(&trigger); err != nil {
		t.Fatal(err)
	}
	eseguiSQL(t, p.d, `DROP TRIGGER foto_revisioni_vendite_solo_aperte`)
	h := sha256.Sum256(b)
	eseguiSQL(t, p.d, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte,
		sha256, creato_il) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, rev, pos, k, nome, tipo, len(b), h[:], istanteProva)
	eseguiSQL(t, p.d, trigger)
}

// fotoFlaskProva è garanziaConFoto con il segreto Flask sintetico e l'id del Flask 4711: la revisione 2 (corrente) ha
// «photo.jpg» alla 1 (JPEG) e «photo.png» alla 2 (PNG); la revisione 1 ha in più «vecchia.png» alla 4, che la corrente non
// ha; la bozza ha «solo-bozza.jpg» alla 3. Dà l'id, le due emissioni e i byte delle foto 1 e 2.
func fotoFlaskProva(t *testing.T) (provaFoto, int64, Emissione, Emissione, []byte, []byte) {
	t.Helper()
	p := provaConFoto(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskProva))
	id, e1, e2, foto1, foto2 := garanziaConFoto(t, p)
	collegaFlask(t, p, id, 4711)
	p.mettiFotoRevisioneNome(t, e1.Revisione, 4, pngProva(t, 11), "image/png", "vecchia.png")
	eseguiSQL(t, p.d, `UPDATE foto_vendite SET nome_file = 'solo-bozza.jpg' WHERE vendita_id = ? AND posizione = 3`, id)
	var nomi string
	if err := p.d.Lettura.QueryRow(`SELECT group_concat(posizione || nome_file, ' ') FROM foto_revisioni_vendite
		WHERE revisione_vendita_id = ? ORDER BY posizione`, e2.Revisione).Scan(&nomi); err != nil || nomi != "1photo.jpg 2photo.png" {
		t.Fatalf("foto della corrente: %q %v", nomi, err)
	}
	return p, id, e1, e2, foto1, foto2
}

// leggiFotoFlask legge la foto del vecchio QR e vuole che non ci siano errori.
func leggiFotoFlask(t *testing.T, p provaFoto, id, nome string, c CredenzialeFotoFlask, ip string) *FotoLetta {
	t.Helper()
	m, err := p.v.FotoGaranziaFlask(ctx, id, nome, c, ip)
	if err != nil {
		t.Fatalf("foto %q di %q: %v", nome, id, err)
	}
	return m
}

// inventario: VEN-29
// Le foto della revisione corrente con le due forme del link. ?sig=&exp=: la firma sul nome del file (cercato per nome,
// il primo nell'ordine delle posizioni se due hanno lo stesso), con l'id letto come Id.positive/1 (firmato senza zeri né
// segno) e la scadenza con gli zeri davanti. ?t=&exp=: la firma della garanzia e il nome letto come posizione (come
// to_string/1). Il tipo dai byte, e se i byte non hanno una firma nota quello della riga (image_type/2). Una riga
// sale.public_photo_viewed per foto servita, come le /w/. Ogni scambio fra le due forme è il rifiuto con la riga
// sale.public_photo_denied: la firma t messa in sig e viceversa, il nome dove serve la posizione e viceversa, la firma di
// un'altra foto o di un'altra vendita, la maiuscola, sig vuoto (sig c'è: si guarda solo sig, anche con un t buono), le
// posizioni scritte in un altro modo, le foto della bozza o della revisione vecchia, gli id che non lo sono.
func TestFotoGaranziaFlask(t *testing.T) {
	p, _, e1, e2, foto1, foto2 := fotoFlaskProva(t)
	ignoto := []byte("byte inventati senza una firma di immagine")
	p.mettiFotoRevisioneNome(t, e2.Revisione, 5, ignoto, "image/webp", "ignoto.webp")
	p.mettiFotoRevisioneNome(t, e2.Revisione, 6, pngProva(t, 13), "image/png", "photo.jpg") // lo stesso nome della 1
	sig := func(nome string) CredenzialeFotoFlask {
		return conSig(firmaFotoFlask("4711", nome, scad2100), scad2100)
	}
	garanzia := firmaFlask("4711", scad2100)
	n := 0
	ip := func() string { n++; return fmt.Sprintf("192.0.2.%d", n) } // un indirizzo a lettura: nessuna finestra copre
	var attese []string
	for _, c := range []struct {
		nome, id, file string
		cred           CredenzialeFotoFlask
		byte           []byte
		tipo           string
		pos            int64
	}{
		{"sig sul nome", "4711", "photo.jpg", sig("photo.jpg"), foto1, media.TipoJPEG, 1},
		{"sig sul nome PNG", "4711", "photo.png", sig("photo.png"), foto2, media.TipoPNG, 2},
		{"sig con l'id 04711", "04711", "photo.jpg", sig("photo.jpg"), foto1, media.TipoJPEG, 1},
		{"sig con l'id +4711", "+4711", "photo.jpg", sig("photo.jpg"), foto1, media.TipoJPEG, 1},
		{"sig con gli zeri nella scadenza", "4711", "photo.jpg", conSig(firmaFotoFlask("4711", "photo.jpg", scad2100), "00"+scad2100),
			foto1, media.TipoJPEG, 1},
		{"sig buono e t sbagliato", "4711", "photo.jpg", CredenzialeFotoFlask{Sig: sig("photo.jpg").Sig, ConSig: true, T: "x", Exp: scad2100},
			foto1, media.TipoJPEG, 1},
		{"t sulla posizione 1", "4711", "1", conT(garanzia, scad2100), foto1, media.TipoJPEG, 1},
		{"t sulla posizione 2", "4711", "2", conT(garanzia, scad2100), foto2, media.TipoPNG, 2},
		{"t con l'id 04711", "04711", "2", conT(garanzia, scad2100), foto2, media.TipoPNG, 2},
		{"sig, tipo della riga", "4711", "ignoto.webp", sig("ignoto.webp"), ignoto, "image/webp", 5},
		{"t, tipo della riga", "4711", "5", conT(garanzia, scad2100), ignoto, "image/webp", 5},
	} {
		m := leggiFotoFlask(t, p, c.id, c.file, c.cred, ip())
		if m == nil || !slices.Equal(m.Byte, c.byte) || m.Tipo != c.tipo {
			t.Errorf("%s: %v", c.nome, m)
		}
		attese = append(attese, fotoVista(e2.Revisione, c.pos))
	}
	for _, c := range []struct {
		nome, id, file string
		cred           CredenzialeFotoFlask
	}{
		{"t messo in sig", "4711", "photo.jpg", conSig(garanzia, scad2100)},
		{"sig messo in t", "4711", "photo.jpg", conT(sig("photo.jpg").Sig, scad2100)},
		{"sig sulla posizione", "4711", "1", sig("1")},
		{"t sul nome", "4711", "photo.jpg", conT(garanzia, scad2100)},
		{"sig di un'altra foto", "4711", "photo.jpg", sig("photo.png")},
		{"sig di un'altra vendita", "4711", "photo.jpg", conSig(firmaFotoFlask("4712", "photo.jpg", scad2100), scad2100)},
		{"sig maiuscolo", "4711", "photo.jpg", conSig(strings.ToUpper(sig("photo.jpg").Sig), scad2100)},
		{"sig di zeri", "4711", "photo.jpg", conSig(strings.Repeat("0", 32), scad2100)},
		{"nome maiuscolo", "4711", "Photo.jpg", sig("Photo.jpg")},
		{"sig vuoto con t buono", "4711", "1", CredenzialeFotoFlask{ConSig: true, T: garanzia, Exp: scad2100}},
		{"sig vuoto con t buono, sul nome", "4711", "photo.jpg", CredenzialeFotoFlask{ConSig: true, T: garanzia, Exp: scad2100}},
		{"sig senza exp", "4711", "photo.jpg", conSig(sig("photo.jpg").Sig, "")},
		{"t senza exp", "4711", "1", conT(garanzia, "")},
		{"senza firme", "4711", "1", CredenzialeFotoFlask{Exp: scad2100}},
		{"t di un'altra vendita", "4711", "1", conT(firmaFlask("4712", scad2100), scad2100)},
		{"posizione 01", "4711", "01", conT(garanzia, scad2100)},
		{"posizione +1", "4711", "+1", conT(garanzia, scad2100)},
		{"posizione 0", "4711", "0", conT(garanzia, scad2100)},
		{"posizione vuota", "4711", "", conT(garanzia, scad2100)},
		{"bozza per nome", "4711", "solo-bozza.jpg", sig("solo-bozza.jpg")},
		{"bozza per posizione", "4711", "3", conT(garanzia, scad2100)},
		{"revisione vecchia per nome", "4711", "vecchia.png", sig("vecchia.png")},
		{"revisione vecchia per posizione", "4711", "4", conT(garanzia, scad2100)},
		{"id zero", "0", "photo.jpg", conSig(firmaFotoFlask("0", "photo.jpg", scad2100), scad2100)},
		{"id negativo", "-4711", "photo.jpg", sig("photo.jpg")},
		{"id con lo spazio", " 4711", "photo.jpg", sig("photo.jpg")},
		{"id a parole", "abc", "1", conT(garanzia, scad2100)},
		{"id che nessuna vendita ha", "4712", "photo.jpg", conSig(firmaFotoFlask("4712", "photo.jpg", scad2100), scad2100)},
		{"id che nessuna vendita ha, t", "4712", "1", conT(firmaFlask("4712", scad2100), scad2100)},
	} {
		if m := leggiFotoFlask(t, p, c.id, c.file, c.cred, ip()); m != nil {
			t.Errorf("%s: servita", c.nome)
		}
		attese = append(attese, fotoNegata)
	}
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token)
	firmaMaiNelDatabase(t, p, garanzia, sig("photo.jpg").Sig, sig("photo.png").Sig)
}

// inventario: VEN-29, VEN-30, VEN-26
// Ogni lettura ricontrolla le condizioni della pagina /g/ (queryFlask): la vendita nel cestino, l'accesso storico spento,
// la revisione corrente revocata (senza ripiego sulla revisione 1, che non lo è), il file guasto, il segreto assente o un
// altro: il rifiuto, con le due forme, e la riga «denied». Rimessa a posto ogni cosa, la foto torna. La scadenza del token
// /w/ non conta: conta l'exp del link.
func TestFotoGaranziaFlaskRifiuti(t *testing.T) {
	p, id, _, e2, foto1, _ := fotoFlaskProva(t)
	n := 0
	ip := func() string { n++; return fmt.Sprintf("198.51.100.%d", n) }
	sig := conSig(firmaFotoFlask("4711", "photo.jpg", scad2100), scad2100)
	tt := conT(firmaFlask("4711", scad2100), scad2100)
	var attese []string
	nega := func(nome string) {
		t.Helper()
		for _, c := range []struct {
			file string
			cred CredenzialeFotoFlask
		}{{"photo.jpg", sig}, {"1", tt}} {
			if m := leggiFotoFlask(t, p, "4711", c.file, c.cred, ip()); m != nil {
				t.Errorf("%s (%s): servita", nome, c.file)
			}
			attese = append(attese, fotoNegata)
		}
	}
	vede := func(nome string, rev int64) {
		t.Helper()
		for _, c := range []struct {
			file string
			cred CredenzialeFotoFlask
		}{{"photo.jpg", sig}, {"1", tt}} {
			if m := leggiFotoFlask(t, p, "4711", c.file, c.cred, ip()); m == nil || !slices.Equal(m.Byte, foto1) {
				t.Errorf("%s (%s): non servita", nome, c.file)
			}
			attese = append(attese, fotoVista(rev, 1))
		}
	}
	vede("di partenza", e2.Revisione)
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id)
	nega("nel cestino")
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id)
	vede("ripristinata", e2.Revisione)
	eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = ? WHERE id = ?`, istanteProva, id)
	nega("accesso storico spento")
	eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = NULL WHERE id = ?`, id)
	vede("accesso riacceso", e2.Revisione)
	p.v.ConSegretoFlask(firmeflask.Segreto{})
	nega("senza segreto")
	p.v.ConSegretoFlask(firmeflask.Nuovo("un-altro-segreto-inventato"))
	nega("con un altro segreto")
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskProva))
	// Il token /w/ scaduto non conta.
	p.o.Imposta(time.Date(2030, 9, 6, 0, 0, 0, 0, time.UTC))
	vede("token /w/ scaduto", e2.Revisione)
	// Il file guasto.
	var k string
	if err := p.d.Lettura.QueryRow(`SELECT chiave FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? AND posizione = 2`,
		e2.Revisione).Scan(&k); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(p.archivio.Cartella(), k)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		file string
		cred CredenzialeFotoFlask
	}{{"photo.png", conSig(firmaFotoFlask("4711", "photo.png", scad2100), scad2100)}, {"2", tt}} {
		if m := leggiFotoFlask(t, p, "4711", c.file, c.cred, ip()); m != nil {
			t.Errorf("file che manca (%s): servito", c.file)
		}
		attese = append(attese, fotoNegata)
	}
	// Revocata la corrente: chiuso, senza ripiego sulla revisione 1.
	if err := p.v.Revoca(ctx, id, e2.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	nega("corrente revocata")
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
}

// inventario: VEN-29
// La scadenza al secondo, con le due forme: all'ultimo istante del secondo exp la foto esce, al primo istante del secondo
// dopo no.
func TestFotoGaranziaFlaskScadenzaAlSecondo(t *testing.T) {
	p, _, _, _, _, _ := fotoFlaskProva(t)
	const exp = int64(1_796_000_000)
	e := strconv.FormatInt(exp, 10)
	for _, c := range []struct {
		file string
		cred CredenzialeFotoFlask
	}{{"photo.jpg", conSig(firmaFotoFlask("4711", "photo.jpg", e), e)}, {"1", conT(firmaFlask("4711", e), e)}} {
		p.o.Imposta(time.Unix(exp, 999_999_999))
		if m := leggiFotoFlask(t, p, "4711", c.file, c.cred, "192.0.2.70"); m == nil {
			t.Errorf("%s all'ultimo istante del secondo: rifiutata", c.file)
		}
		p.o.Imposta(time.Unix(exp+1, 0))
		if m := leggiFotoFlask(t, p, "4711", c.file, c.cred, "192.0.2.70"); m != nil {
			t.Errorf("%s al secondo dopo: servita", c.file)
		}
	}
}

// inventario: VEN-29
// D-100 e D-122 come le /w/: con la riga d'audit che non si scrive, l'errore e niente byte, anche per un rifiuto, e la
// firma mai nell'errore; la finestra è quella delle foto della garanzia (la stessa foto della stessa revisione dallo
// stesso indirizzo, da /g/ con le due forme e da /w/, è una riga ogni 15 minuti).
func TestFotoGaranziaFlaskRigaEFinestra(t *testing.T) {
	p, _, _, e2, foto1, _ := fotoFlaskProva(t)
	firma := firmaFotoFlask("4711", "photo.jpg", scad2100)
	sig := conSig(firma, scad2100)
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, c := range []struct {
		file string
		cred CredenzialeFotoFlask
	}{{"photo.jpg", sig}, {"nessuna.jpg", sig}, {"1", conT(firmaFlask("4711", scad2100), scad2100)}} {
		m, err := p.v.FotoGaranziaFlask(ctx, "4711", c.file, c.cred, "192.0.2.90")
		if err == nil || m != nil {
			t.Errorf("%s col guasto: %v %v", c.file, err, m)
		}
		if err != nil && (strings.Contains(err.Error(), firma) || strings.Contains(err.Error(), c.cred.T) && c.cred.T != "") {
			t.Error("la firma nell'errore")
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if got := righeFotoGaranzia(t, p); len(got) != 0 {
		t.Fatalf("righe scritte col guasto: %q", got)
	}
	for range 3 {
		if m := leggiFotoFlask(t, p, "4711", "photo.jpg", sig, "192.0.2.91"); m == nil || !slices.Equal(m.Byte, foto1) {
			t.Fatal("non servita")
		}
	}
	leggiFotoFlask(t, p, "4711", "1", conT(firmaFlask("4711", scad2100), scad2100), "192.0.2.91")
	leggiFoto(t, p, e2.Token, "1", false, "192.0.2.91")
	leggiFotoFlask(t, p, "4711", "nessuna.jpg", sig, "192.0.2.91")
	leggiFoto(t, p, e2.Token, "9", false, "192.0.2.91")
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, []string{fotoVista(e2.Revisione, 1), fotoNegata}) {
		t.Errorf("righe: %q", got)
	}
	p.o.Sposta(FinestraRigaFotoGaranzia)
	leggiFotoFlask(t, p, "4711", "photo.jpg", sig, "192.0.2.91")
	if got := righeFotoGaranzia(t, p); len(got) != 3 {
		t.Errorf("alla fine della finestra: %q", got)
	}
	v := Nuove(p.d, p.o).ConSegretoFlask(firmeflask.Nuovo(segretoFlaskProva))
	if m, err := v.FotoGaranziaFlask(ctx, "4711", "photo.jpg", sig, "192.0.2.92"); !errors.Is(err, ErrSenzaArchivio) || m != nil {
		t.Errorf("senza archivio: %v %v", err, m)
	}
}

// inventario: VEN-29
// La griglia della pagina /g/ (legacy_photos/2): le foto della revisione corrente nell'ordine, con il nome del file e la
// firma sig sul nome per la scadenza adesso + 3600 secondi (mai le foto della bozza o della revisione vecchia), con l'id
// firmato senza zeri se il percorso li ha; con il segno («+4711») nessuna firma, come lo standalone; un altro id del Flask
// firma il suo id. Il link apre la foto fino al secondo della scadenza, non dopo.
func TestPaginaGaranziaFlaskFoto(t *testing.T) {
	p, _, _, e2, foto1, foto2 := fotoFlaskProva(t)
	scad := p.o.Adesso().Unix() + 3600
	exp := strconv.FormatInt(scad, 10)
	atteso := []FotoFlask{{Posizione: 1, NomeFile: "photo.jpg", Firma: firmaFotoFlask("4711", "photo.jpg", exp)},
		{Posizione: 2, NomeFile: "photo.png", Firma: firmaFotoFlask("4711", "photo.png", exp)}}
	senza := []FotoFlask{{Posizione: 1, NomeFile: "photo.jpg"}, {Posizione: 2, NomeFile: "photo.png"}}
	for _, c := range []struct {
		id    string
		firme []FotoFlask
	}{{"4711", atteso}, {"04711", atteso}, {"+4711", senza}, {"+004711", senza}} {
		// Con il segno la pagina si apre (Id.positive/1) ma la griglia non ha firme (positive_decimal/1 di sign_sale_photo/4).
		g, err := apriFlask(p, c.id, firmaFlask("4711", scad2100), scad2100, "192.0.2.110")
		if err != nil || !slices.Equal(g.FotoFlask, c.firme) || g.ScadenzaFotoFlask != exp {
			t.Fatalf("%s: %v %+v %q", c.id, err, g.FotoFlask, g.ScadenzaFotoFlask)
		}
	}
	// Un'altra vendita del Flask: la firma è sul suo id, non su 4711.
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4799 WHERE id_flask = 4711`)
	g, err := apriFlask(p, "4799", firmaFlask("4799", scad2100), scad2100, "192.0.2.110")
	if err != nil || len(g.FotoFlask) != 2 || g.FotoFlask[0].Firma != firmaFotoFlask("4799", "photo.jpg", exp) {
		t.Fatalf("id 4799: %v %+v", err, g.FotoFlask)
	}
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4711 WHERE id_flask = 4799`)
	p.o.Imposta(time.Unix(scad, 999_999_999))
	for i, f := range atteso {
		m := leggiFotoFlask(t, p, "04711", f.NomeFile, conSig(f.Firma, exp), "192.0.2.111")
		if m == nil || !slices.Equal(m.Byte, [][]byte{foto1, foto2}[i]) {
			t.Errorf("%s all'ultimo secondo: %v", f.NomeFile, m)
		}
	}
	p.o.Imposta(time.Unix(scad+1, 0))
	if m := leggiFotoFlask(t, p, "4711", "photo.jpg", conSig(atteso[0].Firma, exp), "192.0.2.111"); m != nil {
		t.Error("dopo la scadenza: servita")
	}
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, []string{fotoVista(e2.Revisione, 1), fotoVista(e2.Revisione, 2), fotoNegata}) {
		t.Errorf("righe: %q", got)
	}
	firmaMaiNelDatabase(t, p, atteso[0].Firma, atteso[1].Firma)
}
