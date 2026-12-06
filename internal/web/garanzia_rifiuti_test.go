package web

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// La chiusura del lato tecnico della T4.13 (slice 167, riga del piano): una prova sola dei rifiuti di tutte le rotte
// pubbliche delle vendite (VEN-27) e una prova che ogni lettura pubblica scriva la sua riga d'audit (le azioni pubbliche
// di VEN-32). Le prove di ogni rotta stanno nei test delle 161-166; qui sono tutte insieme. Dati, segreto e immagini
// inventati.

// inventario: VEN-27
// Ogni modo di fallire di tutte le rotte /w/…, /w/…/current, foto /w/ (della pagina e della corrente), /g/ e foto /g/
// dà lo stesso rifiuto, identico al byte: il 404 «Documento non disponibile» senza Content-Type, con no-store e
// no-referrer; le pagine anche con X-Robots-Tag, le foto senza (media_headers/1). Poi la vendita nel cestino: tutte le
// richieste che prima aprivano danno lo stesso rifiuto. Il registro delle richieste non ha mai token né firme.
func TestRifiutoUnicoDiTutteLeRotte(t *testing.T) {
	p, id, e1, e2 := facceFlaskFoto(t)
	b := nuovoBrowser(t, p.pubblica)
	n := 0
	chiedi := func(percorso string) risposta {
		n++
		b.ip = fmt.Sprintf("198.51.100.%d", n) // un indirizzo a richiesta: il limite ai tentativi non entra
		return b.vai("GET", percorso, nil, nil)
	}
	falso := strings.Repeat("A", 43)
	tg := "?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	sig := func(nome string) string {
		return "?sig=" + firmaFotoGaranziaFlask("4711", nome, scadFlask2100) + "&exp=" + scadFlask2100
	}
	pagine := []string{
		"/w/" + falso, "/w/corto", "/w/" + falso + "/current", "/w/corto/current",
		"/g/4711?t=" + strings.Repeat("0", 32) + "&exp=" + scadFlask2100, "/g/4711?exp=" + scadFlask2100,
		"/g/4711?t=" + strings.ToUpper(firmaGaranziaFlask("4711", scadFlask2100)) + "&exp=" + scadFlask2100,
		"/g/4711?t=" + firmaGaranziaFlask("4711", "1000000000") + "&exp=1000000000", "/g/abc" + tg, "/g/4799?t=" +
			firmaGaranziaFlask("4799", scadFlask2100) + "&exp=" + scadFlask2100, "/g/0?t=" + firmaGaranziaFlask("0", scadFlask2100) +
			"&exp=" + scadFlask2100,
	}
	foto := []string{
		"/w/" + falso + "/photos/1", "/w/" + e2.Token + "/photos/9", "/w/" + e2.Token + "/photos/01", "/w/" + e2.Token + "/photos/+1",
		"/w/" + e1.Token + "/current/photos/9", "/w/" + falso + "/current/photos/1",
		"/g/4711/foto/photo.jpg?sig=" + strings.Repeat("0", 32) + "&exp=" + scadFlask2100, "/g/4711/foto/nessuna.jpg" + sig("nessuna.jpg"),
		"/g/4711/foto/photo.jpg" + tg, "/g/4711/foto/9" + tg, "/g/4711/foto/1" + sig("1"), "/g/4711/foto/bozza.jpg" + sig("bozza.jpg"),
		"/g/abc/foto/photo.jpg" + sig("photo.jpg"),
	}
	rifiutoPagina := senzaVariabili(chiedi("/w/" + falso))
	rifiutoFoto := senzaVariabili(chiedi("/w/" + falso + "/photos/1"))
	if !strings.HasPrefix(rifiutoPagina, "404\n") || !strings.HasSuffix(rifiutoPagina, "\nDocumento non disponibile") ||
		strings.Contains(rifiutoPagina, "Content-Type:") || !strings.Contains(rifiutoPagina, "X-Robots-Tag: noindex, nofollow") ||
		!strings.Contains(rifiutoPagina, "Cache-Control: no-store") || !strings.Contains(rifiutoPagina, "Referrer-Policy: no-referrer") {
		t.Fatalf("rifiuto della pagina:\n%s", rifiutoPagina)
	}
	if strings.Replace(rifiutoPagina, "X-Robots-Tag: noindex, nofollow\r\n", "", 1) != rifiutoFoto {
		t.Fatalf("rifiuto della foto:\n%s", rifiutoFoto)
	}
	for _, x := range pagine {
		if got := senzaVariabili(chiedi(x)); got != rifiutoPagina {
			t.Errorf("pagina %s:\n%s", x, got)
		}
	}
	for _, x := range foto {
		if got := senzaVariabili(chiedi(x)); got != rifiutoFoto {
			t.Errorf("foto %s:\n%s", x, got)
		}
	}
	// La vendita nel cestino: quello che apriva è il rifiuto.
	buone := map[string]bool{"/w/" + e1.Token: true, "/w/" + e2.Token: true, "/w/" + e1.Token + "/current": true, "/g/4711" + tg: true,
		"/w/" + e2.Token + "/photos/1": false, "/w/" + e1.Token + "/current/photos/2": false, "/g/4711/foto/photo.jpg" + sig("photo.jpg"): false,
		"/g/4711/foto/2" + tg: false}
	for x := range buone {
		if r := chiedi(x); r.codice != 200 {
			t.Fatalf("prima del cestino %s: %d", x, r.codice)
		}
	}
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = '2026-11-21T09:00:00.000000Z' WHERE id = ?`, id)
	for x, pagina := range buone {
		atteso := rifiutoFoto
		if pagina {
			atteso = rifiutoPagina
		}
		if got := senzaVariabili(chiedi(x)); got != atteso {
			t.Errorf("nel cestino %s:\n%s", x, got)
		}
	}
	tokenGaranziaMaiVisto(t, p, e1.Token, e2.Token)
	firmaMaiVista(t, p, firmaGaranziaFlask("4711", scadFlask2100), firmaFotoGaranziaFlask("4711", "photo.jpg", scadFlask2100))
}

// inventario: VEN-32
// Ogni lettura pubblica scrive la sua riga d'audit, attore «public»: sale.public_viewed e sale.public_access_denied
// (pagina e corrente /w/, con l'indirizzo), sale.public_photo_viewed e sale.public_photo_denied (foto /w/ e /g/, senza
// indirizzo), sale.legacy_public_viewed e sale.legacy_public_denied (vecchio QR /g/, con l'indirizzo). Un indirizzo
// nuovo a lettura, così nessuna finestra (D-160, D-122) copre la riga.
func TestOgniLetturaPubblicaScriveLaSuaRiga(t *testing.T) {
	p, _, e1, e2 := facceFlaskFoto(t)
	b := nuovoBrowser(t, p.pubblica)
	tg := "?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	for i, c := range []struct {
		percorso, azione, esito string
		conIP                   bool
	}{
		{"/w/" + e2.Token, "sale.public_viewed", "ok", true},
		{"/w/" + e1.Token + "/current", "sale.public_viewed", "ok", true},
		{"/w/" + strings.Repeat("A", 43), "sale.public_access_denied", "denied", true},
		{"/w/" + strings.Repeat("A", 43) + "/current", "sale.public_access_denied", "denied", true},
		{"/w/" + e2.Token + "/photos/1", "sale.public_photo_viewed", "ok", false},
		{"/w/" + e1.Token + "/current/photos/2", "sale.public_photo_viewed", "ok", false},
		{"/w/" + e2.Token + "/photos/9", "sale.public_photo_denied", "denied", false},
		{"/g/4711" + tg, "sale.legacy_public_viewed", "ok", true},
		{"/g/4711?t=" + strings.Repeat("0", 32) + "&exp=" + scadFlask2100, "sale.legacy_public_denied", "denied", true},
		{"/g/4711/foto/1" + tg, "sale.public_photo_viewed", "ok", false},
		{"/g/4711/foto/9" + tg, "sale.public_photo_denied", "denied", false},
	} {
		ip := "198.51.100." + strconv.Itoa(i+1)
		b.ip = ip
		conta := func() int {
			q := `SELECT count(*) FROM eventi_audit WHERE azione = '` + c.azione + `' AND esito = '` + c.esito + `' AND attore = 'public'`
			if c.conIP {
				q += ` AND ip = '` + ip + `'`
			} else {
				q += ` AND ip IS NULL`
			}
			return contaRighe(t, p.d, q)
		}
		prima := conta()
		b.vai("GET", c.percorso, nil, nil)
		if dopo := conta(); dopo != prima+1 {
			t.Errorf("%s: %s %s, righe %d → %d", c.percorso, c.azione, c.esito, prima, dopo)
		}
	}
}
