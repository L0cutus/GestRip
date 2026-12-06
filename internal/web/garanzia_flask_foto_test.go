package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Le foto dei vecchi QR del Flask sulla faccia pubblica, GET /g/{id}/foto/{nome} con ?sig=&exp= o ?t=&exp=, e la griglia
// della pagina /g/ (slice 165, VEN-29; D-100 e D-122 estese), come PublicSaleController.legacy_photo/2, legacy_photos/2 e
// public_sale_legacy_test.exs dello standalone a go-baseline. Segreto, dati, immagini e id inventati.

// firmaFotoGaranziaFlask è la firma sig di una foto scritta a mano (come sign_photo/3 del test dello standalone).
func firmaFotoGaranziaFlask(id, nome, exp string) string {
	m := hmac.New(sha256.New, []byte(segretoFlaskGaranzia))
	m.Write([]byte("vendite/" + id + ":" + nome + ":" + exp))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// nomeFotoAccentato è il nome della foto 2: con lo spazio, una lettera accentata e il «+», che il link scrive in %XX
// (encode_segment: anche il «+», che url.PathEscape lascerebbe).
const nomeFotoAccentato = "anello è+1.png"

// facceFlaskFoto sono le facce della garanzia con il segreto Flask sintetico e una vendita con due foto («photo.jpg» e
// nomeFotoAccentato), emessa e corretta (la revisione 2 è la corrente), con l'id del Flask 4711; nella bozza, dopo, una
// terza foto «bozza.jpg» che nessuna revisione ha. Dà l'id e le due emissioni.
func facceFlaskFoto(t *testing.T) (provaGaranzia, int64, vendite.Emissione, vendite.Emissione) {
	t.Helper()
	p := facceGaranzia(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskGaranzia))
	m := vendite.ModuloBozza{}
	for k, v := range map[string]string{"sale_on": "2026-09-05", "channel": "Vinted", "item_description": "Anello inventato",
		"buyer_display_name": "Acquirente Inventato"} {
		m[k] = &v
	}
	id, err := p.v.CreaBozza(context.Background(), m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		f := filepath.Join(t.TempDir(), "caricamento.png")
		if err := os.WriteFile(f, sintetiche.PNG(40, 30, uint32(i+1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := p.v.FotoAllegata(context.Background(), id, f, chiGaranzia); err != nil {
			t.Fatal(err)
		}
	}
	eseguiSQL(t, p.d, `UPDATE foto_vendite SET nome_file = ? WHERE vendita_id = ? AND posizione = 2`, nomeFotoAccentato, id)
	e1, err := p.v.Emetti(context.Background(), id, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	e2 := p.correggiGaranzia(t, id, "Anello corretto")
	eseguiSQL(t, p.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		SELECT vendita_id, 3, chiave, 'bozza.jpg', tipo_mime, byte, sha256, creato_il FROM foto_vendite WHERE vendita_id = ? AND posizione = 1`, id)
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4711 WHERE id = ?`, id)
	return p, id, e1, e2
}

// linkFotoFlask è il link di una foto come lo scrive la pagina /g/ (nel corpo html, con &amp;), per il percorso id e la
// scadenza exp, firmato sull'id 4711.
func linkFotoFlask(id, segmento, nome, exp string) string {
	return "/g/" + id + "/foto/" + segmento + "?sig=" + firmaFotoGaranziaFlask("4711", nome, exp) + "&amp;exp=" + exp
}

// inventario: VEN-29
// La pagina del vecchio QR di una vendita con due foto ha la griglia «Foto» della revisione corrente (mai la foto della
// bozza) con i link /g/<id>/foto/<nome>?sig=…&exp=… (href e src, il nome in %XX come encode_segment, l'id del percorso
// com'è e la firma sull'id senza zeri), con la scadenza adesso + 3600 secondi. Ogni link è la foto: 200 con il tipo dei
// byte, no-store, no-referrer, senza X-Robots-Tag; la forma vecchia ?t= con la posizione pure; la HEAD senza corpo. Il
// registro delle richieste ha il pattern, mai le firme; le firme mai nell'audit; una riga viewed per foto e indirizzo.
func TestFotoGaranziaFlaskPubblica(t *testing.T) {
	p, _, e1, e2 := facceFlaskFoto(t)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.81"
	exp := strconv.FormatInt(p.o.Adesso().Unix()+3600, 10)
	accentato := "anello%20%C3%A8%2B1.png"
	r := b.vai("GET", qrFlask("4711"), nil, nil)
	l1, l2 := linkFotoFlask("4711", "photo.jpg", "photo.jpg", exp), linkFotoFlask("4711", accentato, nomeFotoAccentato, exp)
	contiene(t, "pagina", r.corpo, grigliaFoto(l1, l2))
	nonContiene(t, "pagina", r.corpo, "bozza.jpg", "/w/", "/photos/", e1.Token, e2.Token)
	// Il percorso con gli zeri: l'id del link resta com'è, la firma è sull'id letto.
	q := "/g/04711?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	contiene(t, "pagina con 04711", b.vai("GET", q, nil, nil).corpo, grigliaFoto(linkFotoFlask("04711", "photo.jpg", "photo.jpg", exp),
		linkFotoFlask("04711", accentato, nomeFotoAccentato, exp)))
	// Il percorso con il segno: la pagina si apre (Id.positive/1) ma legacy_photos/2 non firma (positive_decimal/1 vuole
	// solo cifre): i link hanno l'id scritto da encode_segment («%2B4711») e «sig=» vuoto, e la foto è il rifiuto.
	q = "/g/+4711?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	senzaFirma := "/g/%2B4711/foto/photo.jpg?sig=&amp;exp=" + exp
	contiene(t, "pagina con +4711", b.vai("GET", q, nil, nil).corpo, grigliaFoto(senzaFirma,
		"/g/%2B4711/foto/"+accentato+"?sig=&amp;exp="+exp))
	if r := b.vai("GET", strings.ReplaceAll(senzaFirma, "&amp;", "&"), nil, nil); r.codice != 404 || r.corpo != "Documento non disponibile" {
		t.Errorf("foto senza firma: %d", r.codice)
	}
	t2 := "?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	for _, c := range []struct {
		nome, percorso string
		pos            int
	}{{"sig 1", strings.ReplaceAll(l1, "&amp;", "&"), 1}, {"sig 2", strings.ReplaceAll(l2, "&amp;", "&"), 2},
		{"sig 1 con 04711", strings.ReplaceAll(linkFotoFlask("04711", "photo.jpg", "photo.jpg", exp), "&amp;", "&"), 1},
		{"t 1", "/g/4711/foto/1" + t2, 1}, {"t 2", "/g/4711/foto/2" + t2, 2},
		// param/2: vince l'ultima t, quindi una t sbagliata seguita dalla buona apre.
		{"t sbagliata poi buona", "/g/4711/foto/1?t=" + strings.Repeat("0", 32) + "&" + t2[1:], 1}} {
		r := b.vai("GET", c.percorso, nil, nil)
		if r.codice != 200 || r.h.Get("Content-Type") != "image/jpeg" || r.h.Get("Cache-Control") != "no-store" ||
			r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("X-Robots-Tag") != "" || r.corpo != string(p.byteFoto(t, e2.Revisione, c.pos)) {
			t.Errorf("%s: %d %v", c.nome, r.codice, r.h)
		}
	}
	if r := b.vai("HEAD", strings.ReplaceAll(l1, "&amp;", "&"), nil, nil); r.codice != 200 || r.corpo != "" || r.h.Get("Content-Type") != "image/jpeg" {
		t.Errorf("HEAD:\n%s", senzaVariabili(r))
	}
	if !strings.Contains(p.reg.String(), `rotta="GET /g/{id}/foto/{nome}"`) {
		t.Errorf("la riga della richiesta senza il pattern:\n%s", p.reg.String())
	}
	firmaMaiVista(t, p, firmaGaranziaFlask("4711", scadFlask2100), firmaFotoGaranziaFlask("4711", "photo.jpg", exp),
		firmaFotoGaranziaFlask("4711", nomeFotoAccentato, exp))
	tokenGaranziaMaiVisto(t, p, e1.Token, e2.Token)
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_photo_viewed' AND esito = 'ok'
		AND risorsa = 'sale_revision' AND id_risorsa = '`+strconv.FormatInt(e2.Revisione, 10)+`' AND attore = 'public' AND ip IS NULL`); n != 2 {
		t.Errorf("righe viewed: %d", n) // una per foto: le altre letture dallo stesso indirizzo sono nella finestra (D-122)
	}
}

// inventario: VEN-29, VEN-30, VEN-26
// Il rifiuto unico delle foto /g/: lo stesso 404 «Documento non disponibile» delle foto /w/ (no-store, no-referrer, senza
// Content-Type né X-Robots-Tag) per la rotta nuda, la firma maiuscola, di zeri, di un'altra foto o di un'altra vendita, la
// firma t messa in sig e viceversa, il nome con t e la posizione con sig, sig vuoto con un t buono, sig come lista, una
// seconda exp che vince, la scadenza passata, la foto della bozza, l'id non numerico, zero o che nessuna vendita ha; la
// vendita nel cestino, l'accesso storico spento, la corrente revocata. La HEAD lo stesso senza corpo. I rifiuti delle foto
// non contano per i tentativi (la pagina si apre ancora). Il guasto (la riga che non si scrive, D-100) è il 500 senza byte
// con una riga fissa nel registro, mai la firma; oltre il limite delle foto (D-122) il 404 anche per una foto buona.
func TestFotoGaranziaFlaskRifiutoUnico(t *testing.T) {
	p, id, _, e2 := facceFlaskFoto(t)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.82"
	sig := func(id, nome, exp string) string {
		return "sig=" + firmaFotoGaranziaFlask(id, nome, exp) + "&exp=" + exp
	}
	tt := "t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	buona := "/g/4711/foto/photo.jpg?" + sig("4711", "photo.jpg", scadFlask2100)
	atteso := senzaVariabili(b.vai("GET", "/g/4711/foto/nessuna.jpg?"+sig("4711", "nessuna.jpg", scadFlask2100), nil, nil))
	if !strings.HasPrefix(atteso, "404\n") || !strings.HasSuffix(atteso, "\nDocumento non disponibile") ||
		strings.Contains(atteso, "\nContent-Type:") || strings.Contains(atteso, "X-Robots-Tag") ||
		!strings.Contains(atteso, "Cache-Control: no-store") || !strings.Contains(atteso, "Referrer-Policy: no-referrer") {
		t.Fatalf("rifiuto:\n%s", atteso)
	}
	if w := senzaVariabili(b.vai("GET", "/w/"+e2.Token+"/photos/9", nil, nil)); w != atteso {
		t.Errorf("non è il rifiuto delle foto /w/:\n%s", w)
	}
	passata := "1700000000"
	percorsi := []string{
		"/g/4711/foto/photo.jpg",
		"/g/4711/foto/photo.jpg?sig=" + strings.ToUpper(firmaFotoGaranziaFlask("4711", "photo.jpg", scadFlask2100)) + "&exp=" + scadFlask2100,
		"/g/4711/foto/photo.jpg?sig=" + strings.Repeat("0", 32) + "&exp=" + scadFlask2100,
		"/g/4711/foto/photo.jpg?" + sig("4711", "other.png", scadFlask2100),
		"/g/4711/foto/photo.jpg?" + sig("4712", "photo.jpg", scadFlask2100),
		"/g/4711/foto/photo.jpg?sig=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100,
		"/g/4711/foto/1?t=" + firmaFotoGaranziaFlask("4711", "1", scadFlask2100) + "&exp=" + scadFlask2100,
		"/g/4711/foto/photo.jpg?" + tt,
		"/g/4711/foto/1?" + sig("4711", "1", scadFlask2100),
		"/g/4711/foto/1?sig=&" + tt,
		"/g/4711/foto/photo.jpg?sig=&" + tt,
		"/g/4711/foto/photo.jpg?sig=" + firmaFotoGaranziaFlask("4711", "photo.jpg", scadFlask2100),
		"/g/4711/foto/1?t=" + firmaGaranziaFlask("4711", scadFlask2100),
		"/g/4711/foto/1?t[]=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100,
		"/g/4711/foto/1?" + tt + "&t=" + strings.Repeat("0", 32),
		"/g/4711/foto/photo.jpg?sig[]=" + firmaFotoGaranziaFlask("4711", "photo.jpg", scadFlask2100) + "&exp=" + scadFlask2100,
		buona + "&exp=4102444801",
		"/g/4711/foto/photo.jpg?" + sig("4711", "photo.jpg", passata),
		"/g/4711/foto/1?t=" + firmaGaranziaFlask("4711", passata) + "&exp=" + passata,
		"/g/4711/foto/bozza.jpg?" + sig("4711", "bozza.jpg", scadFlask2100),
		"/g/4711/foto/3?" + tt,
		"/g/4711/foto/01?" + tt,
		"/g/abc/foto/photo.jpg?" + sig("4711", "photo.jpg", scadFlask2100),
		"/g/0/foto/photo.jpg?" + sig("0", "photo.jpg", scadFlask2100),
		"/g/4712/foto/photo.jpg?" + sig("4712", "photo.jpg", scadFlask2100),
	}
	for _, x := range percorsi {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("%s:\n%s", x, got)
		}
	}
	// sig c'è e non è buono: si guarda solo sig, anche con il t buono; sig assente e t buono apre.
	if r := b.vai("GET", "/g/4711/foto/1?sig[]=x&"+tt, nil, nil); r.codice != 200 {
		t.Errorf("sig come lista e t buono: %d", r.codice)
	}
	if r := b.vai("HEAD", "/g/4711/foto/photo.jpg?sig=0&exp=1", nil, nil); r.codice != 404 || r.corpo != "" || r.h.Get("X-Robots-Tag") != "" {
		t.Errorf("HEAD rifiutata:\n%s", senzaVariabili(r))
	}
	// I rifiuti delle foto non contano per i tentativi.
	if r := b.vai("GET", qrFlask("4711"), nil, nil); r.codice != 200 {
		t.Errorf("pagina dopo i rifiuti delle foto: %d", r.codice)
	}
	// Cestino, accesso spento, revoca della corrente: chiuse tutte e due le forme.
	for _, c := range []struct{ chiudi, apri string }{
		{`UPDATE vendite SET cancellata_il = '2026-11-21T09:00:00.000000Z' WHERE id = ?`, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`},
		{`UPDATE vendite SET accesso_flask_spento_il = '2026-11-21T09:00:00.000000Z' WHERE id = ?`,
			`UPDATE vendite SET accesso_flask_spento_il = NULL WHERE id = ?`},
	} {
		eseguiSQL(t, p.d, c.chiudi, id)
		for _, x := range []string{buona, "/g/4711/foto/1?" + tt} {
			if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
				t.Errorf("%s %s:\n%s", c.chiudi[:40], x, got)
			}
		}
		eseguiSQL(t, p.d, c.apri, id)
	}
	// Il guasto: la riga d'audit che non si scrive (un indirizzo nuovo, nessuna finestra aperta).
	g := nuovoBrowser(t, p.pubblica)
	g.ip = "203.0.113.83"
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, x := range []string{buona, "/g/4711/foto/9?" + tt, "/g/4711/foto/photo.jpg?sig=0&exp=1"} {
		r := g.vai("GET", x, nil, nil)
		if r.codice != 500 || r.corpo != "Internal Server Error" || strings.HasPrefix(r.h.Get("Content-Type"), "image/") {
			t.Errorf("guasto %s: %d", x, r.codice)
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if n := strings.Count(p.reg.String(), "foto del vecchio QR non letta"); n != 3 {
		t.Errorf("righe del guasto nel registro: %d", n)
	}
	// Il limite delle foto (D-122), comune con le /w/: il minuto pieno di richieste, poi la foto buona è il rifiuto, senza riga.
	a := nuovoBrowser(t, p.pubblica)
	a.ip = "203.0.113.84"
	for i := range ratelimit.RichiesteFoto - 1 {
		if x := a.vai("GET", "/w/corto/photos/1", nil, nil); x.codice != 404 {
			t.Fatalf("richiesta %d: %d", i, x.codice)
		}
	}
	if r := a.vai("GET", buona, nil, nil); r.codice != 200 {
		t.Fatalf("ultima richiesta nel limite: %d", r.codice)
	}
	prima := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public_photo%'`)
	if r := a.vai("GET", buona, nil, nil); senzaVariabili(r) != atteso {
		t.Errorf("oltre il limite: %d, %d byte", r.codice, len(r.corpo))
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public_photo%'`); n != prima {
		t.Errorf("righe oltre il limite: %d", n-prima)
	}
	// La revoca della corrente chiude, senza ripiego sulla revisione 1.
	p.revocaGaranzia(t, id, e2)
	for _, x := range []string{buona, "/g/4711/foto/1?" + tt} {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("revocata %s:\n%s", x, got)
		}
	}
	firmaMaiVista(t, p, firmaGaranziaFlask("4711", scadFlask2100), firmaFotoGaranziaFlask("4711", "photo.jpg", scadFlask2100))
}

// inventario: VEN-29
// Sulla faccia interna le foto /g/ non ci sono (scelta tecnica 10): il 404 di sempre, nessuna riga. Sulla pubblica la rotta
// è /g/{id}/foto/{nome} (router.ex: /g/:id/foto/:filename), sotto quella della pagina, registrata una volta, aperta e
// senza guscio. Senza le vendite la foto è il 500 con una riga fissa nel registro, come le /w/.
func TestFotoGaranziaFlaskRotta(t *testing.T) {
	p, _, _, _ := facceFlaskFoto(t)
	nessuno := senzaVariabili(nuovoBrowser(t, p.interna).vai("GET", "/nessuna-rotta-"+strings.Repeat("x", 10), nil, nil))
	x := "/g/4711/foto/photo.jpg?sig=" + firmaFotoGaranziaFlask("4711", "photo.jpg", scadFlask2100) + "&exp=" + scadFlask2100
	if r := nuovoBrowser(t, p.interna).vai("GET", x, nil, nil); senzaVariabili(r) != nessuno {
		t.Errorf("faccia interna:\n%s", senzaVariabili(r))
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public%'`); n != 0 {
		t.Errorf("righe dalla faccia interna: %d", n)
	}
	if patternFotoGaranziaFlask != "GET /g/{id}/foto/{nome}" || !strings.HasPrefix(patternFotoGaranziaFlask, patternGaranziaFlask+"/") {
		t.Fatalf("rotta: %q", patternFotoGaranziaFlask)
	}
	_, f, err := costruisciPubblica(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range f.rotte {
		if r.pattern == patternFotoGaranziaFlask {
			n++
			if r.chi != aperta || r.guscio {
				t.Errorf("%+v", r)
			}
		}
	}
	if n != 1 {
		t.Errorf("rotta registrata %d volte", n)
	}
	reg := &registroSicuro{}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), &utentiFinti{attivo: true})
	dd.Vendite = nil
	h, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	if r := nuovoBrowser(t, h).vai("GET", x, nil, nil); r.codice != 500 {
		t.Errorf("senza vendite: %d", r.codice)
	}
	if !strings.Contains(reg.String(), "foto del vecchio QR: vendite assenti") {
		t.Errorf("registro:\n%s", reg.String())
	}
}

// inventario: VEN-29
// D-162 (slice 167, voce 30): una vendita con il vecchio QR e tre foto caricate col programma nuovo, due con lo stesso nome
// («photo.jpg», come le chiama lo standalone) e una con un nome suo. Nella griglia della pagina /g/ le due doppie hanno la
// forma ?t=…&exp=… con la loro posizione (la firma della garanzia sull'id letto, con la scadenza delle altre: adesso + 3600
// secondi), e ognuna dà la sua foto (byte diversi); quella col nome suo resta ?sig=…&exp=… sul nome, come prima. Con il
// segno nel percorso («+4711») nessuna firma, né sig né t, come per le altre foto. Le firme mai nel registro.
func TestFotoGaranziaFlaskNomiDoppi(t *testing.T) {
	p := facceGaranzia(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskGaranzia))
	m := vendite.ModuloBozza{}
	for k, v := range map[string]string{"sale_on": "2026-09-05", "channel": "Vinted", "item_description": "Anello inventato",
		"buyer_display_name": "Acquirente Inventato"} {
		m[k] = &v
	}
	ctx := context.Background()
	id, err := p.v.CreaBozza(ctx, m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		f := filepath.Join(t.TempDir(), "caricamento.png")
		if err := os.WriteFile(f, sintetiche.PNG(40+i, 30, uint32(i+7)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := p.v.FotoAllegata(ctx, id, f, chiGaranzia); err != nil {
			t.Fatal(err)
		}
	}
	eseguiSQL(t, p.d, `UPDATE foto_vendite SET nome_file = 'anello-proprio.jpg' WHERE vendita_id = ? AND posizione = 3`, id)
	e, err := p.v.Emetti(ctx, id, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = 4711 WHERE id = ?`, id)
	if n := contaRighe(t, p.d, `SELECT count(*) FROM foto_revisioni_vendite WHERE revisione_vendita_id = `+strconv.FormatInt(e.Revisione, 10)+
		` AND nome_file = 'photo.jpg'`); n != 2 {
		t.Fatalf("foto con lo stesso nome nella revisione: %d", n)
	}
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.91"
	exp := strconv.FormatInt(p.o.Adesso().Unix()+3600, 10)
	t1 := "/g/4711/foto/1?t=" + firmaGaranziaFlask("4711", exp) + "&amp;exp=" + exp
	t2 := "/g/4711/foto/2?t=" + firmaGaranziaFlask("4711", exp) + "&amp;exp=" + exp
	sig3 := linkFotoFlask("4711", "anello-proprio.jpg", "anello-proprio.jpg", exp)
	contiene(t, "pagina", b.vai("GET", qrFlask("4711"), nil, nil).corpo, grigliaFoto(t1, t2, sig3))
	visti := map[string]bool{}
	for i, l := range []string{t1, t2, sig3} {
		r := b.vai("GET", strings.ReplaceAll(l, "&amp;", "&"), nil, nil)
		if r.codice != 200 || r.corpo != string(p.byteFoto(t, e.Revisione, i+1)) {
			t.Errorf("foto %d: %d", i+1, r.codice)
		}
		visti[r.corpo] = true
	}
	if len(visti) != 3 {
		t.Errorf("le tre foto non sono diverse: %d", len(visti))
	}
	// Con il segno la pagina si apre ma nessuna firma: né t né sig, e la foto è il rifiuto.
	q := "/g/+4711?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	vuota := "/g/%2B4711/foto/1?t=&amp;exp=" + exp
	contiene(t, "pagina con +4711", b.vai("GET", q, nil, nil).corpo, grigliaFoto(vuota, "/g/%2B4711/foto/2?t=&amp;exp="+exp,
		"/g/%2B4711/foto/anello-proprio.jpg?sig=&amp;exp="+exp))
	if r := b.vai("GET", strings.ReplaceAll(vuota, "&amp;", "&"), nil, nil); r.codice != 404 || r.corpo != "Documento non disponibile" {
		t.Errorf("foto doppia senza firma: %d", r.codice)
	}
	firmaMaiVista(t, p, firmaGaranziaFlask("4711", exp), firmaFotoGaranziaFlask("4711", "anello-proprio.jpg", exp))
}
