package web

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Le foto pubbliche della garanzia sulla faccia pubblica, GET /w/{token}/photos/{posizione} e
// /w/{token}/current/photos/{posizione}, e la griglia delle foto della pagina (slice 163, VEN-24, VEN-25; D-100 e D-122
// estese), come PublicSaleController.photo/2, current_photo/2, token_photos/3 e show.html.heex dello standalone a
// go-baseline. Tutti i dati, le immagini e i token sono inventati.

// emessaConFoto crea una vendita con n foto (PNG sintetici, normalizzati in JPEG) e la emette: dà l'id e l'emissione.
func (p provaGaranzia) emessaConFoto(t *testing.T, n int) (int64, vendite.Emissione) {
	t.Helper()
	m := vendite.ModuloBozza{}
	for k, v := range map[string]string{"sale_on": "2026-09-05", "channel": "Vinted", "item_description": "Anello inventato",
		"buyer_display_name": "Acquirente Inventato"} {
		m[k] = &v
	}
	id, err := p.v.CreaBozza(context.Background(), m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	for i := range n {
		f := filepath.Join(t.TempDir(), "caricamento.png")
		if err := os.WriteFile(f, sintetiche.PNG(40, 30, uint32(i+1)), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := p.v.FotoAllegata(context.Background(), id, f, chiGaranzia); err != nil {
			t.Fatal(err)
		}
	}
	e, err := p.v.Emetti(context.Background(), id, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	return id, e
}

// byteFoto sono i byte della foto alla posizione pos della revisione rev.
func (p provaGaranzia) byteFoto(t *testing.T, rev int64, pos int) []byte {
	t.Helper()
	var k string
	if err := p.d.Lettura.QueryRow(`SELECT chiave FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? AND posizione = ?`,
		rev, pos).Scan(&k); err != nil {
		t.Fatal(err)
	}
	b, err := p.archivio.Leggi(k)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// impronta256 è lo SHA-256 dei byte (la colonna sha256 delle foto).
func impronta256(b []byte) []byte {
	h := sha256.Sum256(b)
	return h[:]
}

// grigliaFoto è il riquadro «Foto» di show.html.heex con i link dati, fra l'oggetto e le condizioni.
func grigliaFoto(link ...string) string {
	s := `</section>
<section class="garanzia-riquadro">
<h2>Foto</h2>
<div id="public-photos" class="garanzia-foto">
`
	for i, l := range link {
		n := string(rune('1' + i))
		s += `<a href="` + l + `" rel="noopener" target="_blank"><img src="` + l + `" alt="Foto ` + n + `" loading="lazy"></a>
`
	}
	return s + `</div>
</section>
<section class="garanzia-riquadro">
<h2>Condizioni di garanzia</h2>`
}

// inventario: VEN-24, VEN-27
// La pagina di una vendita con due foto ha la griglia «Foto» con i link /w/<token>/photos/<posizione> (href e src, alt
// «Foto N», loading lazy, target _blank con rel noopener); la versione aggiornata li ha con /current/photos/ e il token
// della pagina, mai quello della corrente. Ogni foto è un 200 con il tipo dei byte, no-store, no-referrer, senza
// X-Robots-Tag, con i byte della revisione; la HEAD come la GET senza corpo. Il registro delle richieste ha il pattern,
// mai il token; né il token né l'impronta nell'audit.
func TestFotoGaranziaPubblica(t *testing.T) {
	p := facceGaranzia(t)
	id, e1 := p.emessaConFoto(t, 2)
	e2 := p.correggiGaranzia(t, id, "Anello corretto")
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.163"
	w1 := "/w/" + e1.Token
	contiene(t, "pagina", b.vai("GET", w1, nil, nil).corpo, grigliaFoto(w1+"/photos/1", w1+"/photos/2"))
	r := b.vai("GET", w1+"/current", nil, nil)
	contiene(t, "corrente", r.corpo, grigliaFoto(w1+"/current/photos/1", w1+"/current/photos/2"))
	nonContiene(t, "corrente", r.corpo, e2.Token)
	for _, c := range []struct {
		percorso string
		rev      int64
		pos      int
	}{{w1 + "/photos/1", e1.Revisione, 1}, {w1 + "/photos/2", e1.Revisione, 2}, {w1 + "/current/photos/2", e2.Revisione, 2},
		{"/w/" + e2.Token + "/photos/1", e2.Revisione, 1}} {
		r := b.vai("GET", c.percorso, nil, nil)
		if r.codice != 200 || r.h.Get("Content-Type") != "image/jpeg" || r.h.Get("Cache-Control") != "no-store" ||
			r.h.Get("Referrer-Policy") != "no-referrer" || r.h.Get("X-Robots-Tag") != "" || r.corpo != string(p.byteFoto(t, c.rev, c.pos)) {
			t.Errorf("foto %d della revisione %d: %d %v", c.pos, c.rev, r.codice, r.h)
		}
	}
	if r := b.vai("HEAD", w1+"/photos/1", nil, nil); r.codice != 200 || r.corpo != "" || r.h.Get("Content-Type") != "image/jpeg" {
		t.Errorf("HEAD:\n%s", senzaVariabili(r))
	}
	// Un altro indirizzo sulla stessa foto: la sua riga (la finestra della D-122 è per indirizzo del cliente).
	altro := nuovoBrowser(t, p.pubblica)
	altro.ip = "203.0.113.167"
	if r := altro.vai("GET", w1+"/photos/1", nil, nil); r.codice != 200 {
		t.Errorf("altro indirizzo: %d", r.codice)
	}
	for _, rotta := range []string{`rotta="GET /w/{token}/photos/{posizione}"`, `rotta="GET /w/{token}/current/photos/{posizione}"`} {
		if !strings.Contains(p.reg.String(), rotta) {
			t.Errorf("manca %s nel registro delle richieste", rotta)
		}
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_photo_viewed' AND esito = 'ok'
		AND risorsa = 'sale_revision' AND attore = 'public' AND ip IS NULL`); n != 5 {
		t.Errorf("righe viewed: %d", n) // la HEAD della foto 1 è nella finestra della GET; l'altro indirizzo ha la sua
	}
	tokenGaranziaMaiVisto(t, p, e1.Token, e2.Token)
	// Una foto vecchia salvata PNG (prima della normalizzazione in JPEG): servita come image/png, il tipo dei suoi byte.
	png := sintetiche.PNG(20, 20, 9)
	k, err := p.archivio.Salva(png)
	if err != nil {
		t.Fatal(err)
	}
	m := vendite.ModuloBozza{}
	for kk, v := range map[string]string{"sale_on": "2026-09-07", "channel": "Vinted", "item_description": "Spilla inventata",
		"buyer_display_name": "Acquirente Inventato"} {
		m[kk] = &v
	}
	idp, err := p.v.CreaBozza(context.Background(), m, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	eseguiSQL(t, p.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		VALUES (?, 1, ?, 'photo.png', 'image/png', ?, ?, '2026-11-22T09:00:00.000000Z')`, idp, k, len(png), impronta256(png))
	ep, err := p.v.Emetti(context.Background(), idp, chiGaranzia)
	if err != nil {
		t.Fatal(err)
	}
	if r := b.vai("GET", "/w/"+ep.Token+"/photos/1", nil, nil); r.codice != 200 || r.h.Get("Content-Type") != "image/png" || r.corpo != string(png) {
		t.Errorf("foto PNG: %d %q", r.codice, r.h.Get("Content-Type"))
	}
	tokenGaranziaMaiVisto(t, p, ep.Token)
	// Una vendita senza foto non ha il riquadro.
	_, e3 := p.emessa(t, "sale_on", "2026-09-08")
	nonContiene(t, "senza foto", b.vai("GET", "/w/"+e3.Token, nil, nil).corpo, "public-photos", "<h2>Foto</h2>", "/photos/")
}

// inventario: VEN-24, VEN-25, VEN-27
// Il rifiuto unico delle foto (risposta E): una posizione che la revisione non ha o scritta in un altro modo, la foto
// della bozza, un token che non c'è o di forma sbagliata, revocato, scaduto, della vendita nel cestino, la corrente
// revocata danno lo stesso 404 «Documento non disponibile», identico al byte con le intestazioni delle foto (no-store,
// no-referrer, senza Content-Type e senza X-Robots-Tag); la HEAD lo stesso senza corpo. I 404 delle foto non contano per il
// limite ai tentativi (la pagina si apre ancora). Oltre il limite delle foto (D-122) lo stesso 404 anche per una foto buona,
// senza riga; una riga nel registro del processo senza l'indirizzo. Il guasto (la riga che non si scrive, D-100) è la
// pagina 500 senza byte, con una riga fissa nel registro, mai il token.
func TestFotoGaranziaRifiutoUnico(t *testing.T) {
	p := facceGaranzia(t)
	id, e := p.emessaConFoto(t, 1)
	_, revocata := p.emessaConFoto(t, 1)
	_, nelCestino := p.emessaConFoto(t, 1)
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = '2026-11-21T09:00:00.000000Z' WHERE numero_documento = 3`)
	var venditaRev int64
	if err := p.d.Lettura.QueryRow(`SELECT vendita_id FROM revisioni_vendite WHERE id = ?`, revocata.Revisione).Scan(&venditaRev); err != nil {
		t.Fatal(err)
	}
	p.revocaGaranzia(t, venditaRev, revocata)
	// La foto 2 nella bozza (dopo l'emissione la bozza non si tocca più dalla pagina: la si scrive a mano).
	eseguiSQL(t, p.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		SELECT vendita_id, 2, chiave, nome_file, tipo_mime, byte, sha256, creato_il FROM foto_vendite WHERE vendita_id = ? AND posizione = 1`, id)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.164"
	w := "/w/" + e.Token
	atteso := senzaVariabili(b.vai("GET", w+"/photos/9", nil, nil))
	if !strings.HasPrefix(atteso, "404\n") || !strings.HasSuffix(atteso, "\nDocumento non disponibile") ||
		strings.Contains(atteso, "\nContent-Type:") || strings.Contains(atteso, "X-Robots-Tag") ||
		!strings.Contains(atteso, "Cache-Control: no-store") || !strings.Contains(atteso, "Referrer-Policy: no-referrer") {
		t.Fatalf("rifiuto:\n%s", atteso)
	}
	percorsi := []string{w + "/photos/2", w + "/photos/01", w + "/photos/0", w + "/photos/%2B1", w + "/photos/1.0", w + "/photos/-1",
		w + "/current/photos/2", w + "/current/photos/9", "/w/" + strings.Repeat("A", 43) + "/photos/1", "/w/corto/photos/1",
		"/w/" + e.Token[:42] + "=/photos/1", "/w/" + e.Token + "A/current/photos/1", "/w/" + revocata.Token + "/photos/1",
		"/w/" + revocata.Token + "/current/photos/1", "/w/" + nelCestino.Token + "/photos/1", "/w/" + nelCestino.Token + "/current/photos/1"}
	for _, x := range percorsi {
		if got := senzaVariabili(b.vai("GET", x, nil, nil)); got != atteso {
			t.Errorf("%s:\n%s", strings.ReplaceAll(x, e.Token, "<token>"), got)
		}
	}
	if r := b.vai("HEAD", w+"/photos/9", nil, nil); r.codice != 404 || r.corpo != "" || r.h.Get("X-Robots-Tag") != "" {
		t.Errorf("HEAD rifiutata:\n%s", senzaVariabili(r))
	}
	// Venti e più 404 di foto da questo indirizzo: la pagina si apre ancora (le foto non contano per i tentativi).
	if r := b.vai("GET", w, nil, nil); r.codice != 200 {
		t.Errorf("pagina dopo i rifiuti delle foto: %d", r.codice)
	}
	// Revocata la corrente, la foto del QR resta solo dalla sua revisione (che qui è la corrente: chiusa).
	e2 := p.correggiGaranzia(t, id, "Anello corretto")
	p.revocaGaranzia(t, id, e2)
	if r := b.vai("GET", w+"/photos/1", nil, nil); r.codice != 200 {
		t.Errorf("foto del QR vecchio con la corrente revocata: %d", r.codice)
	}
	if got := senzaVariabili(b.vai("GET", w+"/current/photos/1", nil, nil)); got != atteso {
		t.Errorf("corrente revocata:\n%s", got)
	}
	// Scaduta: il giorno dopo la scadenza del link (fine garanzia + 24 mesi alle 23:59:59.999999Z).
	p.o.Imposta(time.Date(2030, 9, 6, 0, 0, 0, 0, time.UTC))
	if got := senzaVariabili(b.vai("GET", w+"/photos/1", nil, nil)); got != atteso {
		t.Errorf("scaduta:\n%s", got)
	}
	p.o.Imposta(time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC))
	// Il guasto: la riga d'audit che non si scrive (un indirizzo nuovo, nessuna finestra aperta).
	g := nuovoBrowser(t, p.pubblica)
	g.ip = "203.0.113.165"
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, x := range []string{w + "/photos/1", w + "/photos/9", "/w/corto/photos/1"} {
		r := g.vai("GET", x, nil, nil)
		if r.codice != 500 || r.corpo != "Internal Server Error" || strings.HasPrefix(r.h.Get("Content-Type"), "image/") {
			t.Errorf("guasto %s: %d", strings.ReplaceAll(x, e.Token, "<token>"), r.codice)
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if n := strings.Count(p.reg.String(), "foto della garanzia non letta"); n != 3 {
		t.Errorf("righe del guasto nel registro: %d", n)
	}
	// Il limite delle foto (D-122): il minuto pieno di richieste da un indirizzo, poi la foto buona è il rifiuto, senza riga.
	a := nuovoBrowser(t, p.pubblica)
	a.ip = "203.0.113.166"
	for i := range ratelimit.RichiesteFoto {
		if x := a.vai("GET", "/w/corto/photos/1", nil, nil); x.codice != 404 {
			t.Fatalf("richiesta %d: %d", i, x.codice)
		}
	}
	prima := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public_photo%'`)
	for _, x := range []string{w + "/photos/1", "/w/" + e2.Token + "/photos/1"} {
		if r := a.vai("GET", x, nil, nil); senzaVariabili(r) != atteso {
			t.Errorf("oltre il limite: %d, %d byte", r.codice, len(r.corpo)) // mai i byte di una foto nel resoconto
		}
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public_photo%'`); n != prima {
		t.Errorf("righe oltre il limite: %d", n-prima)
	}
	if n := strings.Count(p.reg.String(), "limite delle foto pubbliche raggiunto"); n != 1 || strings.Contains(p.reg.String(), a.ip) {
		t.Errorf("registro del processo: %d righe, o l'indirizzo", n)
	}
	if r := b.vai("GET", w+"/photos/1", nil, nil); r.codice != 200 {
		t.Errorf("un altro indirizzo: %d", r.codice)
	}
	tokenGaranziaMaiVisto(t, p, e.Token, revocata.Token, nelCestino.Token, e2.Token)
}

// inventario: VEN-24
// Sulla faccia interna le foto della garanzia non ci sono (scelta tecnica 10): il 404 di sempre, nessuna riga.
func TestFotoGaranziaNonSullaInterna(t *testing.T) {
	p := facceGaranzia(t)
	_, e := p.emessaConFoto(t, 1)
	nessuno := senzaVariabili(nuovoBrowser(t, p.interna).vai("GET", "/nessuna-rotta-"+strings.Repeat("x", 10), nil, nil))
	for _, x := range []string{"/w/" + e.Token + "/photos/1", "/w/" + e.Token + "/current/photos/1"} {
		r := nuovoBrowser(t, p.interna).vai("GET", x, nil, nil)
		if r.codice != 404 || r.corpo == "Documento non disponibile" || senzaVariabili(r) != nessuno {
			t.Errorf("faccia interna:\n%s", senzaVariabili(r))
		}
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione LIKE 'sale.public%'`); n != 0 {
		t.Errorf("righe pubbliche dalla faccia interna: %d", n)
	}
}

// inventario: VEN-24
// Le rotte delle foto sono quelle dello standalone (router.ex: /w/:token/photos/:position e
// /w/:token/current/photos/:position), sotto il percorso del QR, registrate una volta sulla faccia pubblica e mai sulla
// interna; la finestra delle righe delle foto della garanzia è quella delle foto delle buste (D-122, 15 minuti).
func TestRotteFotoGaranzia(t *testing.T) {
	if patternFotoGaranzia != "GET /w/{token}/photos/{posizione}" || patternFotoCorrente != "GET /w/{token}/current/photos/{posizione}" ||
		!strings.HasPrefix(patternFotoGaranzia, patternGaranzia+"/") || !strings.HasPrefix(patternFotoCorrente, patternCorrente+"/") {
		t.Fatalf("rotte: %q %q", patternFotoGaranzia, patternFotoCorrente)
	}
	_, f, err := costruisciPubblica(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, r := range f.rotte {
		if r.pattern == patternFotoGaranzia || r.pattern == patternFotoCorrente {
			n[r.pattern]++
			if r.chi != aperta || r.guscio {
				t.Errorf("%s: %+v", r.pattern, r)
			}
		}
	}
	if n[patternFotoGaranzia] != 1 || n[patternFotoCorrente] != 1 {
		t.Errorf("rotte registrate: %v", n)
	}
	if vendite.FinestraRigaFotoGaranzia != buste.FinestraRigaFoto {
		t.Errorf("finestra delle foto della garanzia %v, delle buste %v", vendite.FinestraRigaFotoGaranzia, buste.FinestraRigaFoto)
	}
}
