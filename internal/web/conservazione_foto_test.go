package web

import (
	"bytes"
	"database/sql"
	"net/url"
	"strings"
	"testing"
)

// Impostazioni › «Foto» (conservazione_foto.go, slice 141, RIP-S-56, ADM-15), come PhotoRetentionLive dello standalone a
// go-baseline (photo_retention_live_test.exs) senza LiveView. Database vero, nomi inventati.

const rottaRitenzione = "/settings/retention-foto"

// campiRitenzione sono i due campi del modulo come sono disegnati, con i valori e gli errori dati.
func campiRitenzione(comprimi, elimina string, errC, errE []string) string {
	errori := func(ee []string) string {
		var s string
		for _, e := range ee {
			s += `<p class="field-error">` + e + "</p>\n"
		}
		return s
	}
	return `<div class="fieldset">` + "\n" +
		`<label for="photo_retention_compress_after_months"><span class="label">Comprimi dopo (mesi)</span>` + "\n" +
		`<input type="number" id="photo_retention_compress_after_months" name="photo_retention[compress_after_months]" value="` + comprimi + `" min="1" max="120"></label>` + "\n" +
		errori(errC) + `</div>` + "\n" + `<div class="fieldset">` + "\n" +
		`<label for="photo_retention_delete_after_months"><span class="label">Elimina dopo (mesi)</span>` + "\n" +
		`<input type="number" id="photo_retention_delete_after_months" name="photo_retention[delete_after_months]" value="` + elimina + `" min="1" max="120"></label>` + "\n" +
		errori(errE) + `</div>` + "\n" + `<button type="submit">Salva</button>`
}

const testaRitenzione = `<h1>Ritenzione foto</h1>` + "\n" + `<p class="sotto">Le foto delle riparazioni concluse vengono compresse alla prima soglia e rimosse alla seconda, soltanto dopo un backup verificato. Riparazioni attive o riaperte, firme, documenti e foto delle vendite non fanno parte di questa politica.</p>`

func postRitenzione(b *browser, kv ...string) risposta {
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return b.vai("POST", rottaRitenzione, v, nil)
}

// statoFotoWeb sono le due chiavi («valore», «assente» senza riga) e quante righe photo_retention.configured ci sono.
func statoFotoWeb(t *testing.T, p provaRaccolta) (string, int) {
	t.Helper()
	var righe []string
	for _, k := range []string{"photo_retention.compress_after_months", "photo_retention.delete_after_months"} {
		var v string
		switch err := p.d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = ?`, k).Scan(&v); err {
		case nil:
			righe = append(righe, v)
		case sql.ErrNoRows:
			righe = append(righe, "assente")
		default:
			t.Fatal(err)
		}
	}
	return strings.Join(righe, "/"), contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'photo_retention.configured'`)
}

// inventario: RIP-S-56, ADM-15
// La pagina del titolare: scheda «Foto» aperta (dopo «Cestino», prima delle schede del Go), titolo «Ritenzione foto ·
// Laboratorio», titolo e frase dello standalone, i due campi con 12 e 24 di base (min 1, max 120), «Salva». Valori
// salvati validi si mostrano; rovinati, o con la cancellazione non maggiore, si leggono 12 e 24.
func TestPaginaConservazioneFoto(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	r := b.vai("GET", rottaRitenzione, nil, nil)
	if r.codice != 200 {
		t.Fatalf("codice %d", r.codice)
	}
	contiene(t, "pagina", r.corpo, "<title>Ritenzione foto · Laboratorio</title>", testaRitenzione, campiRitenzione("12", "24", nil, nil),
		`<form id="photo-retention-form" action="/settings/retention-foto" method="post" class="conservazione-foto" data-invio-unico>`,
		`<input name="_csrf_token" type="hidden" value="`+b.token+`">`,
		`<a id="settings-tab-retention-foto" href="/settings/retention-foto" aria-current="page" class="settings-tab">Foto</a>`)
	nonContiene(t, "pagina", r.corpo, `class="field-error"`, "flash-errore", "Politica salvata.")
	if strings.Count(r.corpo, `aria-current="page"`) != 1 {
		t.Error("aria-current non su una sola scheda")
	}
	eseguiSQL(t, p.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('photo_retention.compress_after_months', '6', '2026-11-20T09:00:00.000000Z'),
		('photo_retention.delete_after_months', '36', '2026-11-20T09:00:00.000000Z')`)
	contiene(t, "6 e 36", b.vai("GET", rottaRitenzione, nil, nil).corpo, campiRitenzione("6", "36", nil, nil))
	for _, c := range []struct{ comprimi, elimina, vc, ve string }{
		{"abc", "36", "12", "36"}, {"6", "121", "6", "24"}, {"40", "36", "12", "24"}, {"36", "36", "12", "24"}, {" 6", "0", "12", "24"},
	} {
		eseguiSQL(t, p.d, `UPDATE impostazioni SET valore = ? WHERE chiave = 'photo_retention.compress_after_months'`, c.comprimi)
		eseguiSQL(t, p.d, `UPDATE impostazioni SET valore = ? WHERE chiave = 'photo_retention.delete_after_months'`, c.elimina)
		contiene(t, "rovinati "+c.comprimi+" "+c.elimina, b.vai("GET", rottaRitenzione, nil, nil).corpo, campiRitenzione(c.vc, c.ve, nil, nil))
	}
}

// inventario: RIP-S-56, ADM-15
// Salvare: il ritorno alla pagina con «Politica salvata.» e i valori nuovi; una riga photo_retention.configured
// dell'utente con «changed», «previous» e «accepted». Gli stessi valori di nuovo: stesso messaggio, una riga con
// «changed» vuoto. Un campo solo cambia solo lui; un modulo photo_retention senza campi salva senza cambi. Vale l'ultimo
// valore di un campo mandato due volte.
func TestSalvaConservazioneFotoWeb(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	r := postRitenzione(b, "photo_retention[compress_after_months]", "18", "photo_retention[delete_after_months]", "30")
	if !redirectA(r, rottaRitenzione) {
		t.Fatalf("salva: %d %q", r.codice, r.location)
	}
	r = b.vai("GET", rottaRitenzione, nil, nil)
	contiene(t, "dopo", r.corpo, `<div role="status" class="flash flash-info">Politica salvata.</div>`, campiRitenzione("18", "30", nil, nil))
	if riga, n := statoFotoWeb(t, p); riga != "18/30" || n != 1 {
		t.Errorf("dopo il salvataggio: %q %d", riga, n)
	}
	if v := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'photo_retention.configured' AND risorsa = 'photo_retention'
		AND id_risorsa = 'config' AND attore = 'titolare@esempio.it' AND dati = '{"accepted":{"compress_after_months":18,"delete_after_months":30},"changed":["compress_after_months","delete_after_months"],"previous":{"compress_after_months":12,"delete_after_months":24}}'`); v != 1 {
		t.Errorf("riga d'audit: %d", v)
	}
	if r := postRitenzione(b, "photo_retention[compress_after_months]", "18", "photo_retention[delete_after_months]", "30"); !redirectA(r, rottaRitenzione) {
		t.Fatalf("di nuovo: %d", r.codice)
	}
	contiene(t, "di nuovo", b.vai("GET", rottaRitenzione, nil, nil).corpo, "Politica salvata.", campiRitenzione("18", "30", nil, nil))
	if n := contaRighe(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'photo_retention.configured' AND dati LIKE '%"changed":[]%'`); n != 1 {
		t.Errorf("audit senza cambi: %d", n)
	}
	// Un campo solo; poi un modulo photo_retention senza i campi (niente cambia, ma è un salvataggio).
	postRitenzione(b, "photo_retention[delete_after_months]", "48")
	postRitenzione(b, "photo_retention[altro]", "1")
	if riga, n := statoFotoWeb(t, p); riga != "18/48" || n != 4 {
		t.Errorf("un campo e nessun campo: %q %d", riga, n)
	}
	// Il campo mandato due volte: vale l'ultimo, come Plug.
	if r := b.vai("POST", rottaRitenzione, url.Values{"_csrf_token": {b.token}, "photo_retention[compress_after_months]": {"6", "9"}}, nil); !redirectA(r, rottaRitenzione) {
		t.Fatalf("due valori: %d", r.codice)
	}
	if riga, _ := statoFotoWeb(t, p); riga != "9/48" {
		t.Errorf("due valori: %q, atteso l'ultimo", riga)
	}
	for _, c := range [][2]string{{"1", "2"}, {"119", "120"}, {"12", "24"}} {
		if r := postRitenzione(b, "photo_retention[compress_after_months]", c[0], "photo_retention[delete_after_months]", c[1]); !redirectA(r, rottaRitenzione) {
			t.Errorf("%v: %d", c, r.codice)
		}
		contiene(t, c[0], b.vai("GET", rottaRitenzione, nil, nil).corpo, campiRitenzione(c[0], c[1], nil, nil))
	}
}

// inventario: RIP-S-56
// I rifiuti ridisegnano la pagina (200) con i valori mandati (un campo non mandato con il valore di adesso, una lista
// vuota) e gli errori sotto i campi giusti, senza scrivere niente.
func TestSalvaConservazioneFotoRifiutiWeb(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	const magg = "deve essere maggiore della soglia di compressione"
	for _, c := range []struct {
		kv         []string
		vc, ve     string
		errC, errE []string
	}{
		{[]string{"photo_retention[compress_after_months]", "24", "photo_retention[delete_after_months]", "12"}, "24", "12", nil, []string{magg}},
		{[]string{"photo_retention[compress_after_months]", "24", "photo_retention[delete_after_months]", "24"}, "24", "24", nil, []string{magg}},
		{[]string{"photo_retention[compress_after_months]", "0", "photo_retention[delete_after_months]", "24"}, "0", "24", []string{"Almeno 1."}, nil},
		{[]string{"photo_retention[compress_after_months]", "130", "photo_retention[delete_after_months]", "125"}, "130", "125", []string{"Al massimo 120."}, []string{magg, "Al massimo 120."}},
		{[]string{"photo_retention[compress_after_months]", "", "photo_retention[delete_after_months]", "  "}, "", "  ", []string{"Campo obbligatorio."}, []string{"Campo obbligatorio."}},
		{[]string{"photo_retention[compress_after_months]", "dodici", "photo_retention[delete_after_months]", "4.5"}, "dodici", "4.5", []string{"Valore non valido."}, []string{"Valore non valido."}},
		{[]string{"photo_retention[delete_after_months]", "6"}, "12", "6", nil, []string{magg}},
		{[]string{"photo_retention[compress_after_months][]", "6", "photo_retention[delete_after_months]", "10"}, "", "10", []string{"Valore non valido."}, []string{magg}},
	} {
		r := postRitenzione(b, c.kv...)
		if r.codice != 200 {
			t.Errorf("%v: codice %d", c.kv, r.codice)
			continue
		}
		contiene(t, strings.Join(c.kv, " "), r.corpo, testaRitenzione, campiRitenzione(c.vc, c.ve, c.errC, c.errE))
		nonContiene(t, strings.Join(c.kv, " "), r.corpo, "Politica salvata.", "flash-errore")
		if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
			t.Errorf("%v: scritto %q %d", c.kv, riga, n)
		}
	}
	// La forma lista di un campo vince sempre sul testo: mai salvata.
	r := b.vai("POST", rottaRitenzione, url.Values{"_csrf_token": {b.token}, "photo_retention[compress_after_months]": {"6"},
		"photo_retention[compress_after_months][x]": {"6"}, "photo_retention[delete_after_months]": {"36"}}, nil)
	contiene(t, "mappa e testo", r.corpo, campiRitenzione("", "36", []string{"Valore non valido."}, nil))
	if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
		t.Errorf("mappa e testo: scritto %q %d", riga, n)
	}
	contiene(t, "ricaricata", b.vai("GET", rottaRitenzione, nil, nil).corpo, campiRitenzione("12", "24", nil, nil))
}

// inventario: RIP-S-56
// DIFFERENZA NOTA dallo standalone (decisione del coordinatore, 02/12/2026, BASSA 3 della revisione della 141): un POST
// con il solo photo_retention[compress_after_months]=30, con 12 e 24 salvati, è rifiutato in tutte e due le app (30 non è
// minore di 24), ma il Go mostra «deve essere maggiore della soglia di compressione» sotto «Elimina dopo (mesi)», il campo
// non mandato (con il suo valore di adesso, 24), mentre lo standalone non mostra errori sotto un campo che il modulo non
// ha usato (used_input?/1 di Phoenix). Dal browser non capita mai: il modulo manda sempre i due campi. Si tiene il Go.
func TestConservazioneFotoErroreSottoCampoNonMandato(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	r := postRitenzione(b, "photo_retention[compress_after_months]", "30")
	if r.codice != 200 {
		t.Fatalf("codice %d", r.codice)
	}
	contiene(t, "solo la compressione", r.corpo, campiRitenzione("30", "24", nil, []string{"deve essere maggiore della soglia di compressione"}))
	if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
		t.Errorf("scritto %q %d", riga, n)
	}
}

// inventario: RIP-S-56, ADM-15
// Moduli falsi e permessi: senza CSRF o con un token falso il 403; un modulo senza la mappa photo_retention (o con
// photo_retention testo o lista, anche insieme ai campi) torna alla pagina con «Richiesta non valida.», niente scritto.
// Il dipendente, anche con un modulo vero col suo token, va a / con «Operazione riservata al titolare.»; un titolare
// retrocesso non salva più.
func TestConservazioneFotoFalsiEPermessi(t *testing.T) {
	p := facciaConRaccolta(t, nil, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	vero := url.Values{"photo_retention[compress_after_months]": {"18"}, "photo_retention[delete_after_months]": {"30"}}
	if r := b.vai("POST", rottaRitenzione, vero, nil); r.codice != 403 {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	falso := url.Values{"_csrf_token": {"falso"}}
	for k, v := range vero {
		falso[k] = v
	}
	if r := b.vai("POST", rottaRitenzione, falso, nil); r.codice != 403 {
		t.Errorf("CSRF falso: %d", r.codice)
	}
	for _, v := range []url.Values{
		{"compress_after_months": {"18"}}, {"photo_retention": {"non-una-mappa"}}, {"photo_retention[]": {"18"}}, {"inventato": {"1"}}, {},
		{"photo_retention": {"x"}, "photo_retention[compress_after_months]": {"18"}, "photo_retention[delete_after_months]": {"30"}},
		{"photo_retention[]": {"x"}, "photo_retention[compress_after_months]": {"18"}, "photo_retention[delete_after_months]": {"30"}},
	} {
		v.Set("_csrf_token", b.token)
		if r := b.vai("POST", rottaRitenzione, v, nil); !redirectA(r, rottaRitenzione) {
			t.Errorf("%v: %d %q", v, r.codice, r.location)
		}
		pg := b.vai("GET", rottaRitenzione, nil, nil).corpo
		contiene(t, "falso", pg, `<div role="alert" class="flash flash-errore">Richiesta non valida.</div>`, campiRitenzione("12", "24", nil, nil))
		nonContiene(t, "falso", pg, "Politica salvata.", `class="field-error"`)
		if strings.Count(pg, "Richiesta non valida.") != 1 {
			t.Errorf("%v: il messaggio non è uno solo", v)
		}
		// Il messaggio si consuma: la pagina dopo non lo ha più.
		nonContiene(t, "dopo il falso", b.vai("GET", rottaRitenzione, nil, nil).corpo, "Richiesta non valida.")
	}
	if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
		t.Errorf("moduli falsi: scritto %q %d", riga, n)
	}
	dip := dipendenteDentro(t, p.h)
	dip.vai("GET", "/", nil, nil)
	if r := dip.vai("GET", rottaRitenzione, nil, nil); !redirectA(r, "/") {
		t.Errorf("GET del dipendente: %d %q", r.codice, r.location)
	}
	if r := postRitenzione(dip, "photo_retention[compress_after_months]", "18", "photo_retention[delete_after_months]", "30"); !redirectA(r, "/") {
		t.Errorf("POST del dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", "/", nil, nil).corpo, msgSoloTitolareAtteso)
	nonContiene(t, "menu del dipendente", dip.vai("GET", "/cestino", nil, nil).corpo, `href="/settings/retention-foto"`)
	if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
		t.Errorf("dipendente: scritto %q %d", riga, n)
	}
	// Il titolare retrocesso non salva dal modulo che aveva aperto.
	eseguiSQL(t, p.d, `UPDATE utenti SET ruolo = 'dipendente' WHERE email = 'titolare@esempio.it'`)
	if r := postRitenzione(b, "photo_retention[compress_after_months]", "18", "photo_retention[delete_after_months]", "30"); !redirectA(r, "/") {
		t.Errorf("retrocesso: %d %q", r.codice, r.location)
	}
	if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
		t.Errorf("retrocesso: scritto %q %d", riga, n)
	}
}

// inventario: RIP-S-56
// Un guasto del database: la pagina con «Impostazioni non salvate: riprova.» e le soglie salvate, niente scritto, nel
// registro solo il genere dell'errore.
func TestSalvaConservazioneFotoGuasto(t *testing.T) {
	var reg bytes.Buffer
	p := facciaConRaccolta(t, &reg, nil)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/", nil, nil) // il token della sessione
	eseguiSQL(t, p.d, `CREATE TRIGGER niente_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'photo_retention.configured' BEGIN SELECT RAISE(ABORT, 'guasto-prova-141'); END`)
	r := postRitenzione(b, "photo_retention[compress_after_months]", "18", "photo_retention[delete_after_months]", "30")
	if r.codice != 200 {
		t.Fatalf("codice %d", r.codice)
	}
	blocco := `<div role="alert" class="flash flash-errore">Impostazioni non salvate: riprova.</div>`
	contiene(t, "guasto", r.corpo, blocco, campiRitenzione("12", "24", nil, nil))
	if strings.Count(r.corpo, "Impostazioni non salvate: riprova.") != 1 || strings.Index(r.corpo, blocco) > strings.Index(r.corpo, `<p id="settings-title">`) {
		t.Error("il messaggio del guasto non è uno solo, nel suo blocco, prima delle impostazioni")
	}
	nonContiene(t, "guasto", r.corpo, "Politica salvata.")
	if riga, n := statoFotoWeb(t, p); riga != "assente/assente" || n != 0 {
		t.Errorf("guasto: scritto %q %d", riga, n)
	}
	var errori []string
	for _, l := range strings.Split(reg.String(), "\n") {
		if strings.Contains(l, "level=ERROR") {
			errori = append(errori, l[strings.Index(l, "level=ERROR"):])
		}
	}
	if len(errori) != 1 || errori[0] != `level=ERROR msg="conservazione delle foto non salvata" tipo=*fmt.wrapError` || strings.Contains(reg.String(), "guasto-prova-141") {
		t.Errorf("registro: %q", errori)
	}
}
