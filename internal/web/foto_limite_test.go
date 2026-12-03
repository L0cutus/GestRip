package web

import (
	"strconv"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// Il limite delle foto delle pagine pubbliche (D-122, slice 145). Dati e segreti inventati.

// inventario: CLI-21, CLI-04, CLI-20, ART-25, ART-26, ORE-16
// Oltre ratelimit.RichiesteFoto richieste in un minuto dallo stesso indirizzo, su qualunque rotta di
// una foto pubblica (/r, /foto, /thumb, /artigiano per id e per numero, /lotto), anche con credenziali
// giuste: il 404 «Foto non disponibile» identico a quello di una foto che non c'è, senza byte e senza
// righe d'audit; una riga sola nel registro del processo, senza l'indirizzo. Un altro indirizzo passa;
// passato il minuto, anche il primo.
func TestFotoPubblicheOltreIlLimite(t *testing.T) {
	p := paginaClienteProva(t)
	const segreto = "segreto-flask-SINTETICO-della-145"
	s := firmeflask.Nuovo(segreto)
	p.b.ConSegretoFlask(s).ConLinkArtigiano([]byte("sottochiave-artigiano-SINTETICA-145-di-32b"), standaloneArtigiano)
	c := p.busta(t, nil)
	f := p.allega(t, c.ID, "uno.png", sintetiche.PNG(300, 300, 1))
	eseguiSQL(t, p.d, `UPDATE foto_buste SET visibile_cliente = 1, visibile_artigiano = 1 WHERE id = ?`, f.ID)
	eseguiSQL(t, p.d, `UPDATE buste SET numero = '45/26', codice_flask_revocato_il = NULL WHERE id = ?`, c.ID)
	// Una busta dell'oreficeria 2 in un lotto inviato, per /lotto.
	o := p.busta(t, func(a *buste.Accettazione) { a.OreficeriaID, a.CodiceQR = "2", "RIP-2026-0046" })
	fo := p.allega(t, o.ID, "oro.png", sintetiche.PNG(300, 300, 2))
	eseguiSQL(t, p.d, `UPDATE foto_buste SET visibile_oreficeria = 1 WHERE id = ?`, fo.ID)
	eseguiSQL(t, p.d, `UPDATE buste SET stato = 'pronta', data_pronta = '2026-10-15' WHERE id = ?`, o.ID)
	lottoPubblico092(t, &provaAnteprima{d: p.d}, gettoneFlask092, o.ID)
	id := strconv.FormatInt(c.ID, 10)
	fid := strconv.FormatInt(f.ID, 10)
	adesso := p.o.Adesso().Unix()
	scad := strconv.FormatInt(adesso+3600, 10)
	sig := s.FirmaFotoBusta("45_26", f.NomeFile, adesso+3600)
	rotte := []string{
		"/r/" + c.Token + "/foto/" + fid,
		"/r/" + c.Token + "/foto/" + fid + "?size=thumb",
		"/foto/45_26/" + f.NomeFile + "?sig=" + sig + "&exp=" + scad,
		"/thumb/45_26/" + f.NomeFile + "?sig=" + sig + "&exp=" + scad,
		"/artigiano/" + id + "/foto/" + fid + "?t=" + p.b.GettoneArtigiano(c.ID),
		"/artigiano/45/26/foto/" + f.NomeFile + "?t=" + s.FirmaArtigiano("45/26", adesso+3600),
		"/lotto/" + gettoneFlask092 + "/buste/" + strconv.FormatInt(o.ID, 10) + "/foto/" + strconv.FormatInt(fo.ID, 10),
	}
	righe := func() int {
		return contaSQL(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.public_photo_viewed'`)
	}
	// Le rotte servono le foto (da un indirizzo che non conta per il limite di questa prova), e il 404
	// di una foto che non c'è.
	altro := nuovoBrowser(t, p.h)
	altro.ip = "198.51.100.145"
	for _, r := range rotte {
		if x := altro.vai("GET", r, nil, nil); x.codice != 200 {
			t.Fatalf("%s: %d %q", r, x.codice, x.corpo)
		}
	}
	manca := altro.vai("GET", "/r/"+c.Token+"/foto/999999", nil, nil)
	if manca.codice != 404 || manca.corpo != "Foto non disponibile" {
		t.Fatalf("foto che non c'è: %d %q", manca.codice, manca.corpo)
	}
	// Il minuto pieno con richieste che non toccano il database (firma che manca).
	a := nuovoBrowser(t, p.h)
	a.ip = "203.0.113.145"
	for i := range ratelimit.RichiesteFoto {
		if x := a.vai("GET", "/thumb/45_26/x.jpg", nil, nil); x.codice != 404 {
			t.Fatalf("richiesta %d: %d", i, x.codice)
		}
	}
	// Ogni foto, mai letta da questo indirizzo: senza il limite scriverebbe la sua riga.
	prima := righe()
	for _, r := range rotte {
		x := a.vai("GET", r, nil, nil)
		if g, w := senzaVariabili(x), senzaVariabili(manca); g != w {
			t.Errorf("%s oltre il limite:\n%s\natteso\n%s", r, g, w)
		}
	}
	if n := righe(); n != prima {
		t.Errorf("righe d'audit oltre il limite: %d", n-prima)
	}
	if n := strings.Count(p.reg.String(), "limite delle foto pubbliche raggiunto"); n != 1 {
		t.Errorf("righe nel registro del processo: %d\n%s", n, p.reg.String())
	}
	if strings.Contains(p.reg.String(), a.ip) {
		t.Error("l'indirizzo nel registro del processo")
	}
	if x := altro.vai("GET", rotte[0], nil, nil); x.codice != 200 {
		t.Errorf("un altro indirizzo: %d", x.codice)
	}
	// Lo stesso indirizzo da un'altra connessione (revisione della 145): il conto è per indirizzo del
	// cliente (clientip, X-Forwarded-For dietro il proxy), non per connessione.
	stesso := nuovoBrowser(t, p.h)
	stesso.ip = a.ip
	if x := stesso.vai("GET", rotte[0], nil, nil); x.codice != 404 {
		t.Errorf("lo stesso indirizzo da un'altra connessione: %d", x.codice)
	}
	p.o.Sposta(ratelimit.FinestraFoto)
	prima = righe()
	for _, r := range rotte {
		if x := a.vai("GET", r, nil, nil); x.codice != 200 {
			t.Errorf("%s dopo il minuto: %d", r, x.codice)
		}
	}
	if n := righe(); n == prima {
		t.Error("dopo il minuto le foto servite senza righe")
	}
}
