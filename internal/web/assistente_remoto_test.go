package web

import (
	"html/template"
	"net/url"
	"regexp"
	"testing"

	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/db"
)

// La seconda serratura e la conferma degli indirizzi remoti nella pagina Assistente (slice 201e-2, D-221). Indirizzi
// .invalid scritti a mano nel database, come li porterebbe l'import: nessuna richiesta parte.

// remotoAMano scrive una famiglia nel database senza la pagina (com'è dopo un import).
func remotoAMano(t *testing.T, d *db.DB, famiglia, indirizzo, chiave string) {
	t.Helper()
	ora := "2026-11-20T09:00:00.000000Z"
	righe := [][2]string{{"assist." + famiglia + ".endpoint", indirizzo}}
	if famiglia == assist.FamigliaEstrazione {
		righe = append(righe, [2]string{"assist.ai.model", "gestrip-prova"})
	}
	for _, r := range righe {
		if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)
			ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore`, r[0], r[1], ora); err != nil {
			t.Fatal(err)
		}
	}
	if chiave != "" {
		if _, err := d.Scrittura.Exec(`INSERT INTO segreti_provider (nome, valore, aggiornato_il) VALUES (?, ?, ?)`, "assist."+famiglia+".api_key", chiave, ora); err != nil {
			t.Fatal(err)
		}
	}
}

// Un indirizzo remoto importato, https: la spia «Non configurato», il testo fisso e il pulsante «Conferma l'indirizzo»
// (con il CSRF, la famiglia e l'indirizzo salvato); nella busta nuova né il riquadro del dettato né il microfono. Il
// dipendente non conferma (torna alla home), senza CSRF niente; il titolare sì: «Impostazione salvata.», la spia
// «Configurato», il testo sparisce, l'audit senza l'indirizzo, e nella busta nuova tornano riquadro e microfono.
func TestAssistenteConfermaRemoto(t *testing.T) {
	h, d := facciaConAssistente(t, nil)
	const ai, stt = "https://modello.example.invalid", "https://stt.example.invalid"
	remotoAMano(t, d, assist.FamigliaEstrazione, ai, chiaveAssistenteProva)
	remotoAMano(t, d, assist.FamigliaTrascrizione, stt, "")
	b := titolareDentro(t, h)
	c := b.vai("GET", paginaAssistentePercorso, nil, nil).corpo
	contiene(t, "da confermare", c,
		`<span id="ai-state" class="badge">Non configurato</span></div>`+"\n"+`<div id="ai-remote" class="assistente-remoto"><span id="ai-remote-text">`+
			template.HTMLEscapeString(msgRemotoDaConfermare)+`</span>`,
		`<span id="stt-state" class="badge">Non configurato</span></div>`+"\n"+`<div id="stt-remote" class="assistente-remoto"><span id="stt-remote-text">`,
		`<input name="famiglia" type="hidden" value="ai"><input name="endpoint" type="hidden" value="`+ai+`"><button id="ai-confirm" type="submit" class="pulsante-contorno">Conferma l'indirizzo</button>`,
		`<input name="famiglia" type="hidden" value="stt"><input name="endpoint" type="hidden" value="`+stt+`"><button id="stt-confirm"`,
		`name="ai[endpoint]" value="`+ai+`"`)
	nonContiene(t, "da confermare", c, chiaveAssistenteProva, "assist-mic")
	for _, id := range []string{"ai-confirm-form", "stt-confirm-form"} {
		if !regexp.MustCompile(`(?s)<form id="` + id + `" action="/settings/assistente/conferma" method="post" data-invio-unico>\s*<input name="_csrf_token" type="hidden" value="[^"]+">`).MatchString(c) {
			t.Errorf("%s senza _csrf_token", id)
		}
	}
	nuova := b.vai("GET", "/nuova", nil, nil).corpo
	contiene(t, "nuova prima", nuova, `id="assist-disabled"`)
	nonContiene(t, "nuova prima", nuova, `id="assist-form"`, `id="assist-mic"`)

	conferme := `SELECT count(*) FROM impostazioni WHERE chiave LIKE 'assist.%.remoto_confermato'`
	// Il dipendente: la home con «Operazione riservata al titolare.», niente scritto.
	dip := dipendenteDentro(t, h)
	dip.vai("GET", "/", nil, nil)
	if r := dip.vai("POST", "/settings/assistente/conferma", url.Values{"_csrf_token": {dip.token}, "famiglia": {"ai"}, "endpoint": {ai}}, nil); !redirectA(r, "/") {
		t.Errorf("dipendente %d %q", r.codice, r.location)
	}
	// Senza CSRF: 403.
	if r := b.vai("POST", "/settings/assistente/conferma", url.Values{"famiglia": {"ai"}, "endpoint": {ai}}, nil); r.codice != 403 {
		t.Errorf("senza CSRF %d", r.codice)
	}
	// Un indirizzo diverso da quello salvato (una pagina vecchia): niente scritto, di nuovo la pagina.
	if r := b.vai("POST", "/settings/assistente/conferma", url.Values{"_csrf_token": {b.token}, "famiglia": {"ai"}, "endpoint": {"https://altro.example.invalid"}}, nil); !redirectA(r, paginaAssistentePercorso) {
		t.Errorf("altro indirizzo %d %q", r.codice, r.location)
	}
	if n := contaRighe(t, d, conferme) + contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'assist.remote_confirmed'`); n != 0 {
		t.Fatalf("%d righe scritte senza conferma del titolare", n)
	}
	b.vai("GET", paginaAssistentePercorso, nil, nil)
	if r := b.vai("POST", "/settings/assistente/conferma", url.Values{"_csrf_token": {b.token}, "famiglia": {"ai"}, "endpoint": {ai}}, nil); !redirectA(r, paginaAssistentePercorso) {
		t.Fatalf("conferma %d %q", r.codice, r.location)
	}
	c = b.vai("GET", paginaAssistentePercorso, nil, nil).corpo
	contiene(t, "confermato", c, `<div role="status" class="flash flash-info">Indirizzo confermato.</div>`,
		`<span id="ai-state" class="badge badge-ok">Configurato</span></div>`+"\n"+`<p class="sotto">`, `id="stt-remote"`)
	nonContiene(t, "confermato", c, `id="ai-remote"`, `id="ai-confirm"`, "Impostazione salvata.")
	if n := contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'assist.remote_confirmed' AND attore = 'titolare@esempio.it' AND id_risorsa = 'ai' AND dati = '{"family":"ai"}'`); n != 1 {
		t.Errorf("%d righe assist.remote_confirmed", n)
	}
	if n := contaRighe(t, d, `SELECT count(*) FROM eventi_audit WHERE dati LIKE '%example.invalid%'`); n != 0 {
		t.Error("l'audit porta l'indirizzo")
	}
	nuova = b.vai("GET", "/nuova", nil, nil).corpo
	contiene(t, "nuova con l'estrazione", nuova, `id="assist-form"`)
	nonContiene(t, "nuova con l'estrazione", nuova, `id="assist-mic"`)
	b.vai("GET", paginaAssistentePercorso, nil, nil)
	if r := b.vai("POST", "/settings/assistente/conferma", url.Values{"_csrf_token": {b.token}, "famiglia": {"stt"}, "endpoint": {stt}}, nil); !redirectA(r, paginaAssistentePercorso) {
		t.Fatalf("conferma stt %d", r.codice)
	}
	contiene(t, "nuova con il microfono", b.vai("GET", "/nuova", nil, nil).corpo, `id="assist-form"`, `id="assist-mic"`)
	if n := contaRighe(t, d, conferme); n != 2 {
		t.Errorf("%d conferme", n)
	}
}

// La chiave in chiaro verso un altro computer (serratura A): il testo fisso, in rosso, senza pulsante; «Non
// configurato»; il pulsante mandato a mano non conferma.
func TestAssistenteChiaveInChiaro(t *testing.T) {
	h, d := facciaConAssistente(t, nil)
	const ai = "http://modello.example.invalid"
	remotoAMano(t, d, assist.FamigliaEstrazione, ai, chiaveAssistenteProva)
	b := titolareDentro(t, h)
	c := b.vai("GET", paginaAssistentePercorso, nil, nil).corpo
	contiene(t, "in chiaro", c, `<span id="ai-state" class="badge">Non configurato</span></div>`+"\n"+
		`<div id="ai-remote" class="assistente-remoto text-error"><span id="ai-remote-text">`+template.HTMLEscapeString(msgRemotoInChiaro)+`</span></div>`)
	nonContiene(t, "in chiaro", c, `id="ai-confirm"`, `id="stt-remote"`, chiaveAssistenteProva)
	if r := b.vai("POST", "/settings/assistente/conferma", url.Values{"_csrf_token": {b.token}, "famiglia": {"ai"}, "endpoint": {ai}}, nil); !redirectA(r, paginaAssistentePercorso) {
		t.Errorf("conferma %d", r.codice)
	}
	if n := contaRighe(t, d, `SELECT count(*) FROM impostazioni WHERE chiave LIKE 'assist.%.remoto_confermato'`); n != 0 {
		t.Error("confermato un indirizzo in chiaro")
	}
	contiene(t, "nuova", b.vai("GET", "/nuova", nil, nil).corpo, `id="assist-disabled"`)
}

// La serratura A sulla trascrizione: il testo in rosso sotto la spia di «Trascrizione del parlato», senza pulsante.
func TestAssistenteChiaveInChiaroTrascrizione(t *testing.T) {
	h, d := facciaConAssistente(t, nil)
	remotoAMano(t, d, assist.FamigliaTrascrizione, "http://stt.invalid", chiaveAssistenteProva)
	b := titolareDentro(t, h)
	c := b.vai("GET", paginaAssistentePercorso, nil, nil).corpo
	contiene(t, "in chiaro stt", c, `<span id="stt-state" class="badge">Non configurato</span></div>`+"\n"+
		`<div id="stt-remote" class="assistente-remoto text-error"><span id="stt-remote-text">`+template.HTMLEscapeString(msgRemotoInChiaro)+`</span></div>`)
	nonContiene(t, "in chiaro stt", c, `id="stt-confirm"`, `id="ai-remote"`, chiaveAssistenteProva)
}

// I testi fissi della D-221, parola per parola.
func TestAssistenteTestiRemoto(t *testing.T) {
	if msgRemotoDaConfermare != "Indirizzo remoto importato: non viene usato finché non lo confermi." ||
		msgRemotoInChiaro != "La chiave verrebbe inviata in chiaro (http) a un altro computer: questo servizio resta spento finché non usi https o un indirizzo di questo computer." {
		t.Error("testi cambiati")
	}
}
