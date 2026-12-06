package web

import (
	"strings"
	"testing"
)

// La barra finale sulle rotte pubbliche delle vendite (slice 167, nota della 161): lo standalone a go-baseline le serve
// tutte anche con la «/» in fondo, perché il router di Phoenix confronta path_info, che non ha segmenti vuoti
// (router.ex: get "/w/:token", "/w/:token/current", "/w/:token/photos/:position", "/w/:token/current/photos/:position",
// "/g/:id", "/g/:id/foto/:filename"). Il Go lo fa già per tutte le rotte con percorsoPhoenix (faccia.go), che toglie i
// segmenti vuoti prima del mux: questo test lo tiene fermo per le sei rotte della garanzia. Dati, segreto e immagini
// inventati.

// inventario: VEN-21, VEN-22, VEN-24, VEN-28, VEN-29
// Ognuna delle sei rotte con la barra finale (e con le barre doppie) risponde come senza, al byte (codice, intestazioni,
// corpo, salvo il token CSRF mascherato della pagina), sia con le credenziali buone sia con quelle cattive (il rifiuto
// unico); il registro delle richieste ha il pattern della rotta, mai il token né la firma. La HEAD lo stesso.
func TestGaranziaBarraFinale(t *testing.T) {
	p, _, e1, e2 := facceFlaskFoto(t)
	b := nuovoBrowser(t, p.pubblica)
	b.ip = "203.0.113.93"
	tg := "?t=" + firmaGaranziaFlask("4711", scadFlask2100) + "&exp=" + scadFlask2100
	falso := strings.Repeat("A", 43)
	b.vai("GET", "/w/"+e2.Token, nil, nil) // la prima pagina dà il cookie CSRF: le risposte dopo non lo rimandano
	uguale := func(r risposta) string {
		return reMetaCSRF.ReplaceAllString(senzaVariabili(r), `<meta name="csrf-token">`)
	}
	for _, c := range []struct {
		nome, percorso, query string
		codice                int
	}{
		{"pagina", "/w/" + e2.Token, "", 200},
		{"corrente", "/w/" + e1.Token + "/current", "", 200},
		{"foto", "/w/" + e2.Token + "/photos/1", "", 200},
		{"foto della corrente", "/w/" + e1.Token + "/current/photos/2", "", 200},
		{"vecchio QR", "/g/4711", tg, 200},
		{"foto del vecchio QR", "/g/4711/foto/1", tg, 200},
		{"pagina rifiutata", "/w/" + falso, "", 404},
		{"corrente rifiutata", "/w/" + falso + "/current", "", 404},
		{"foto rifiutata", "/w/" + e2.Token + "/photos/9", "", 404},
		{"foto della corrente rifiutata", "/w/" + falso + "/current/photos/1", "", 404},
		{"vecchio QR rifiutato", "/g/4711", "?t=" + strings.Repeat("0", 32) + "&exp=" + scadFlask2100, 404},
		{"foto del vecchio QR rifiutata", "/g/4711/foto/9", tg, 404},
	} {
		for _, metodo := range []string{"GET", "HEAD"} {
			senza := b.vai(metodo, c.percorso+c.query, nil, nil)
			if senza.codice != c.codice {
				t.Errorf("%s %s: %d", metodo, c.nome, senza.codice)
			}
			for _, altro := range []string{c.percorso + "/", "/" + strings.ReplaceAll(c.percorso, "/", "//") + "//"} {
				if con := b.vai(metodo, altro+c.query, nil, nil); uguale(con) != uguale(senza) {
					t.Errorf("%s %s con le barre in più:\n%s", metodo, c.nome, uguale(con))
				}
			}
		}
	}
	for _, rotta := range []string{patternGaranzia, patternCorrente, patternFotoGaranzia, patternFotoCorrente, patternGaranziaFlask,
		patternFotoGaranziaFlask} {
		if !strings.Contains(p.reg.String(), `rotta="`+rotta+`"`) {
			t.Errorf("%s senza il pattern nel registro", rotta)
		}
	}
	tokenGaranziaMaiVisto(t, p, e1.Token, e2.Token)
	firmaMaiVista(t, p, firmaGaranziaFlask("4711", scadFlask2100))
}
