package web

import (
	"bytes"
	"database/sql"
	"net/url"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/buste"
)

// Impostazioni › «Cestino» (cestino_durata.go, slice 138, RIP-S-54, ADM-14), come TrashConfigLive dello standalone a
// go-baseline (trash_live_test.exs, describe «the window over it is the owner's») senza LiveView. Database vero, nomi
// inventati. L'orologio della prova è fermo al 22/11/2026 09:00 UTC.

const rottaDurata = "/settings/cestino"

// campoDurata è il campo del modulo com'è disegnato, con il valore dato.
func campoDurata(valore string) string {
	return `<label for="trash_retention_days"><span class="label">Giorni di recupero</span>` + "\n" +
		`<input type="number" id="trash_retention_days" name="trash[retention_days]" value="` + valore + `" min="1" max="365"></label>`
}

const testaDurata = `<h1>Cestino</h1>` + "\n" + `<p class="sotto">Per quanti giorni un elemento cestinato resta contrassegnato come recuperabile. Scaduta la finestra non viene cancellato da solo: resta nel cestino, intero, e diventa soltanto candidato a una cancellazione definitiva, che è un atto del titolare.</p>`

func postDurata(b *browser, kv ...string) risposta {
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return b.vai("POST", rottaDurata, v, nil)
}

// statoDurataWeb è la riga dell'impostazione («assente» senza) e quante righe trash.configured ci sono.
func statoDurataWeb(t *testing.T, p provaRaccolta) (string, int) {
	t.Helper()
	riga := "assente"
	var v string
	switch err := p.d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = 'trash.retention_days'`).Scan(&v); err {
	case nil:
		riga = v
	case sql.ErrNoRows:
	default:
		t.Fatal(err)
	}
	return riga, contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'trash.configured'`)
}

// inventario: RIP-S-54, ADM-14
// La pagina del titolare: scheda «Cestino» aperta (fra «Utenti» e le schede del Go), titolo «Cestino · Laboratorio»,
// titolo e frase dello standalone, il campo con 30 di base (min 1, max 365), «Salva», il rimando a «🗑 Cestino».
func TestPaginaDurataCestino(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	r := b.vai("GET", rottaDurata, nil, nil)
	if r.codice != 200 {
		t.Fatalf("codice %d", r.codice)
	}
	contiene(t, "pagina", r.corpo, "<title>Cestino · Laboratorio</title>", testaDurata, campoDurata("30"),
		`<form id="trash-form" action="/settings/cestino" method="post" class="cestino-durata" data-invio-unico>`,
		`<input name="_csrf_token" type="hidden" value="`+b.token+`">`, `<button type="submit">Salva</button>`,
		`<p class="sotto cestino-durata-rimando">Il cestino è in <a href="/cestino">🗑 Cestino</a>.</p>`,
		`<a id="settings-tab-cestino" href="/settings/cestino" aria-current="page" class="settings-tab">Cestino</a>`)
	nonContiene(t, "pagina", r.corpo, `class="field-error"`)
	if strings.Count(r.corpo, `aria-current="page"`) != 1 {
		t.Error("aria-current non su una sola scheda")
	}
	eseguiSQL(t, p.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('trash.retention_days', '12', '2026-11-20T09:00:00.000000Z')`)
	contiene(t, "dodici", b.vai("GET", rottaDurata, nil, nil).corpo, campoDurata("12"))
	// Un valore salvato rovinato si legge 30, come nella scheda e nel cestino.
	for _, v := range []string{"abc", "0", "366", " 12"} {
		eseguiSQL(t, p.d, `UPDATE impostazioni SET valore = ? WHERE chiave = 'trash.retention_days'`, v)
		contiene(t, "rovinato "+v, b.vai("GET", rottaDurata, nil, nil).corpo, campoDurata("30"))
	}
}

// inventario: RIP-S-54, ADM-14, RIP-S-49, RIP-S-51
// Salvare: il ritorno alla pagina con «Impostazioni salvate.» e il valore nuovo; la pagina /cestino e la conferma
// della scheda lo usano subito (anche per il dipendente). Una riga trash.configured dell'utente con «changed»; lo
// stesso valore di nuovo: nessuna scrittura, ma una riga con «changed» vuoto. I bordi 1 e 365 passano.
func TestSalvaDurataCestino(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	c := p.busta(t, "Ofelia Pagina", "QR-138-A", false)
	p.buttaVia(t, p.busta(t, "Altro Pagina", "QR-138-B", false).ID)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	r := postDurata(b, "trash[retention_days]", "45")
	if !redirectA(r, rottaDurata) {
		t.Fatalf("salva: %d %q", r.codice, r.location)
	}
	r = b.vai("GET", rottaDurata, nil, nil)
	contiene(t, "dopo", r.corpo, `<div role="status" class="flash flash-info">Impostazioni salvate.</div>`, campoDurata("45"))
	if riga, n := statoDurataWeb(t, p); riga != "45" || n != 1 {
		t.Errorf("dopo il salvataggio: %q %d", riga, n)
	}
	if v := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'trash.configured' AND risorsa = 'trash' AND id_risorsa = 'config'
		AND dati = '{"changed":["retention_days"]}' AND attore = 'titolare@esempio.it'`); v != 1 {
		t.Errorf("riga d'audit: %d", v)
	}
	dip := dipendenteDentro(t, p.h)
	contiene(t, "cestino", dip.vai("GET", "/cestino", nil, nil).corpo, frase(45), `cestino-numero">45</div>`)
	contiene(t, "scheda", dip.vai("GET", percorsoScheda(c.ID), nil, nil).corpo, "Resta recuperabile per 45 giorni.")
	// Lo stesso valore: niente scritto, audit con «changed» vuoto e lo stesso messaggio.
	eseguiSQL(t, p.d, `UPDATE impostazioni SET aggiornata_il = '2026-01-01T00:00:00.000000Z' WHERE chiave = 'trash.retention_days'`)
	if r := postDurata(b, "trash[retention_days]", "45"); !redirectA(r, rottaDurata) {
		t.Fatalf("di nuovo: %d", r.codice)
	}
	contiene(t, "di nuovo", b.vai("GET", rottaDurata, nil, nil).corpo, "Impostazioni salvate.")
	if n := contaRighe(t, p.d, `SELECT count(*) FROM impostazioni WHERE chiave = 'trash.retention_days' AND aggiornata_il = '2026-01-01T00:00:00.000000Z'`); n != 1 {
		t.Error("lo stesso valore ha riscritto la chiave")
	}
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'trash.configured' AND dati = '{"changed":[]}'`); n != 1 {
		t.Errorf("audit senza cambi: %d", n)
	}
	// Un modulo trash senza il campo: niente cambia, ma è un salvataggio (audit con «changed» vuoto).
	postDurata(b, "trash[altro]", "1")
	if riga, n := statoDurataWeb(t, p); riga != "45" || n != 3 {
		t.Errorf("senza il campo: %q %d", riga, n)
	}
	// Il campo mandato due volte: vale l'ultimo, come Plug.
	if r := b.vai("POST", rottaDurata, url.Values{"_csrf_token": {b.token}, "trash[retention_days]": {"12", "45"}}, nil); !redirectA(r, rottaDurata) {
		t.Fatalf("due valori: %d", r.codice)
	}
	if riga, _ := statoDurataWeb(t, p); riga != "45" {
		t.Errorf("due valori: %q, atteso l'ultimo", riga)
	}
	eseguiSQL(t, p.d, `UPDATE impostazioni SET valore = '12' WHERE chiave = 'trash.retention_days'`)
	if r := b.vai("POST", rottaDurata, url.Values{"_csrf_token": {b.token}, "trash[retention_days]": {"45", "12"}}, nil); !redirectA(r, rottaDurata) {
		t.Fatalf("due valori al contrario: %d", r.codice)
	}
	if riga, _ := statoDurataWeb(t, p); riga != "12" {
		t.Errorf("due valori al contrario: %q, atteso l'ultimo", riga)
	}
	for _, v := range []string{"1", "365", "30"} {
		if r := postDurata(b, "trash[retention_days]", v); !redirectA(r, rottaDurata) {
			t.Errorf("%s: %d", v, r.codice)
		}
		contiene(t, v, b.vai("GET", rottaDurata, nil, nil).corpo, campoDurata(v))
	}
	contiene(t, "rimessa", dip.vai("GET", "/cestino", nil, nil).corpo, frase(30))
}

// inventario: RIP-S-54
// I rifiuti ridisegnano la pagina (200) con il valore mandato e l'errore sotto il campo, senza scrivere niente: i bordi
// 0 e 366 e i negativi «deve essere fra 1 e 365 giorni» (il testo di Trash.Config.changeset/2), vuoto e soli spazi
// «Campo obbligatorio.», un testo che non è un intero (anche con spazi ai bordi) o una lista «Valore non valido.».
func TestSalvaDurataCestinoRifiuti(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	for _, c := range []struct{ chiave, v, mostrato, errore string }{
		{"trash[retention_days]", "0", "0", buste.MsgGiorniCestinoFuori},
		{"trash[retention_days]", "366", "366", buste.MsgGiorniCestinoFuori},
		{"trash[retention_days]", "-3", "-3", buste.MsgGiorniCestinoFuori},
		{"trash[retention_days]", "", "", "Campo obbligatorio."},
		{"trash[retention_days]", "   ", "   ", "Campo obbligatorio."},
		{"trash[retention_days]", "dieci", "dieci", "Valore non valido."},
		{"trash[retention_days]", " 12 ", " 12 ", "Valore non valido."},
		{"trash[retention_days]", "4.5", "4.5", "Valore non valido."},
		{"trash[retention_days][]", "12", "", "Valore non valido."},
	} {
		r := postDurata(b, c.chiave, c.v)
		if r.codice != 200 {
			t.Errorf("%q: codice %d", c.v, r.codice)
			continue
		}
		contiene(t, c.v, r.corpo, testaDurata, campoDurata(c.mostrato)+"\n"+`<p class="field-error">`+c.errore+`</p>`)
		nonContiene(t, c.v, r.corpo, "Impostazioni salvate.")
		if riga, n := statoDurataWeb(t, p); riga != "assente" || n != 0 {
			t.Errorf("%q: scritto %q %d", c.v, riga, n)
		}
	}
	if MsgFuori := "deve essere fra 1 e 365 giorni"; buste.MsgGiorniCestinoFuori != MsgFuori {
		t.Errorf("testo: %q", buste.MsgGiorniCestinoFuori)
	}
	// La forma lista dello stesso campo vince sempre sul testo (Plug darebbe l'ultima, una o l'altra a seconda
	// dell'ordine): mai salvata. La lettura del modulo è deterministica, quindi basta un invio.
	r := b.vai("POST", rottaDurata, url.Values{"_csrf_token": {b.token}, "trash[retention_days]": {"12"}, "trash[retention_days][]": {"12"}}, nil)
	contiene(t, "lista e testo", r.corpo, campoDurata("")+"\n"+`<p class="field-error">Valore non valido.</p>`)
	if riga, n := statoDurataWeb(t, p); riga != "assente" || n != 0 {
		t.Errorf("lista e testo: scritto %q %d", riga, n)
	}
	// Dopo un rifiuto la pagina ricaricata ha di nuovo il valore salvato.
	contiene(t, "ricaricata", b.vai("GET", rottaDurata, nil, nil).corpo, campoDurata("30"))
}

// inventario: RIP-S-54, ADM-14
// Moduli falsi e permessi: senza CSRF o con un token falso il 403, niente scritto; un modulo senza la mappa trash (o con
// trash testo o lista) torna alla pagina senza messaggi né scritture (il catch-all di TrashConfigLive). Il dipendente,
// anche con un modulo vero col suo token, va a / con «Operazione riservata al titolare.», per la pagina e per il POST;
// un titolare retrocesso non salva più.
func TestDurataCestinoFalsiEPermessi(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	if r := b.vai("POST", rottaDurata, url.Values{"trash[retention_days]": {"12"}}, nil); r.codice != 403 {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	if r := b.vai("POST", rottaDurata, url.Values{"_csrf_token": {"falso"}, "trash[retention_days]": {"12"}}, nil); r.codice != 403 {
		t.Errorf("CSRF falso: %d", r.codice)
	}
	for _, kv := range [][]string{{"retention_days", "12"}, {"trash", "12"}, {"trash[]", "12"}, {"inventato", "1"}} {
		r := postDurata(b, kv...)
		if !redirectA(r, rottaDurata) {
			t.Errorf("%v: %d %q", kv, r.codice, r.location)
		}
		nonContiene(t, kv[0], b.vai("GET", rottaDurata, nil, nil).corpo, "Impostazioni salvate.", `class="field-error"`, "flash-errore")
	}
	// «trash[]» (una lista) insieme al campo: non è la mappa, niente salvato.
	if r := b.vai("POST", rottaDurata, url.Values{"_csrf_token": {b.token}, "trash[]": {"1"}, "trash[retention_days]": {"12"}}, nil); !redirectA(r, rottaDurata) {
		t.Errorf("trash[] e campo: %d %q", r.codice, r.location)
	}
	// «trash» come testo insieme al campo: non è la mappa, niente salvato (come i promemoria, 098).
	if r := b.vai("POST", rottaDurata, url.Values{"_csrf_token": {b.token}, "trash": {"x"}, "trash[retention_days]": {"12"}}, nil); !redirectA(r, rottaDurata) {
		t.Errorf("trash testo e campo: %d %q", r.codice, r.location)
	}
	if riga, n := statoDurataWeb(t, p); riga != "assente" || n != 0 {
		t.Errorf("moduli falsi: scritto %q %d", riga, n)
	}
	dip := dipendenteDentro(t, p.h)
	dip.vai("GET", "/", nil, nil)
	if r := dip.vai("GET", rottaDurata, nil, nil); !redirectA(r, "/") {
		t.Errorf("GET del dipendente: %d %q", r.codice, r.location)
	}
	if r := postDurata(dip, "trash[retention_days]", "12"); !redirectA(r, "/") {
		t.Errorf("POST del dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", "/", nil, nil).corpo, msgSoloTitolareAtteso)
	nonContiene(t, "menu del dipendente", dip.vai("GET", "/cestino", nil, nil).corpo, `href="/settings/cestino"`)
	if riga, n := statoDurataWeb(t, p); riga != "assente" || n != 0 {
		t.Errorf("dipendente: scritto %q %d", riga, n)
	}
	// Il titolare retrocesso non salva dal modulo che aveva aperto.
	eseguiSQL(t, p.d, `UPDATE utenti SET ruolo = 'dipendente' WHERE email = 'titolare@esempio.it'`)
	if r := postDurata(b, "trash[retention_days]", "12"); !redirectA(r, "/") {
		t.Errorf("retrocesso: %d %q", r.codice, r.location)
	}
	if riga, n := statoDurataWeb(t, p); riga != "assente" || n != 0 {
		t.Errorf("retrocesso: scritto %q %d", riga, n)
	}
}

// inventario: RIP-S-54
// Un guasto del database: la pagina con «Impostazioni non salvate: riprova.», niente scritto, nel registro solo il
// genere dell'errore (né il valore né l'errore).
func TestSalvaDurataCestinoGuasto(t *testing.T) {
	var reg bytes.Buffer
	p := facciaConRaccolta(t, &reg, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	eseguiSQL(t, p.d, `CREATE TRIGGER niente_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'trash.configured' BEGIN SELECT RAISE(ABORT, 'guasto-prova-138'); END`)
	r := postDurata(b, "trash[retention_days]", "77")
	if r.codice != 200 {
		t.Fatalf("codice %d", r.codice)
	}
	// Il messaggio nel blocco degli errori del guscio, prima della pagina; il campo con il valore salvato.
	blocco := `<div role="alert" class="flash flash-errore">Impostazioni non salvate: riprova.</div>`
	contiene(t, "guasto", r.corpo, blocco, campoDurata("30"))
	if strings.Count(r.corpo, "Impostazioni non salvate: riprova.") != 1 || strings.Index(r.corpo, blocco) > strings.Index(r.corpo, `<p id="settings-title">`) {
		t.Error("il messaggio del guasto non è uno solo, nel suo blocco, prima delle impostazioni")
	}
	nonContiene(t, "guasto", r.corpo, "Impostazioni salvate.")
	if riga, n := statoDurataWeb(t, p); riga != "assente" || n != 0 {
		t.Errorf("guasto: scritto %q %d", riga, n)
	}
	// La riga d'errore (gli id casuali delle richieste possono contenere qualunque cifra: si guarda solo lei).
	var errori []string
	for _, l := range strings.Split(reg.String(), "\n") {
		if strings.Contains(l, "level=ERROR") {
			errori = append(errori, l[strings.Index(l, "level=ERROR"):])
		}
	}
	if len(errori) != 1 || errori[0] != `level=ERROR msg="durata del cestino non salvata" tipo=*fmt.wrapError` || strings.Contains(reg.String(), "guasto-prova-138") {
		t.Errorf("registro: %q", errori)
	}
}
