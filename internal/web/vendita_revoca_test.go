package web

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La revoca del link di una revisione dalla scheda (slice 155, VEN-26 parte interna), come l'evento revoke di SalesLive e
// i test di sales_live_test.exs dello standalone a go-baseline («the owner revokes one revision with a reason and only that
// link stops», «a reason is required and is at most 2000 characters», «staff sees no button and a forged event is
// refused», «a second revocation from another open page is refused without a crash», «a sale moved to the trash meanwhile
// is not revoked»), senza LiveView. Tutti i dati sono inventati.

// avvisoRevocaCorrente è il testo del Go della D-159 (riga dell'inventario, parola per parola): lo standalone cita i
// percorsi tecnici «(/w/…/current)» e «i vecchi QR /g/» (slice 167).
const avvisoRevocaCorrente = "Questa è la versione più recente del documento. Se revochi il suo link, smettono di funzionare anche il collegamento \"versione aggiornata\" che l'acquirente vede aprendo i QR delle versioni precedenti, e il QR del vecchio programma delle garanzie, se la vendita viene da lì. Tornano a funzionare quando emetti una correzione."

// moduloRevocaAtteso è #revoke-form-<rev> della revisione numero n della vendita id, byte per byte, con la query, il token
// della pagina, l'avviso della corrente e il motivo nel campo, fino alla fine della riga dell'elenco.
func moduloRevocaAtteso(id, rev, n int64, query, token string, corrente bool, motivo string) string {
	avviso := ""
	if corrente {
		avviso = `<p id="revoke-current-` + sid(rev) + `" class="vendita-revoca-avviso">` + avvisoRevocaCorrente + "</p>\n"
	}
	return `<form id="revoke-form-` + sid(rev) + `" action="/sales/` + sid(id) + `/revoca` + query + `" method="post" class="vendita-revoca-modulo" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + token + `">
<input type="hidden" name="revoke[revision_id]" value="` + sid(rev) + `">
` + avviso + `<div class="fieldset">
<label for="revoke-reason-` + sid(rev) + `"><span class="label">Motivo della revoca</span>
<textarea id="revoke-reason-` + sid(rev) + `" name="revoke[reason]" maxlength="2000" required>
` + motivo + `</textarea></label></div>
<button type="submit" data-confirm="Revocare il link della revisione ` + sid(n) + `? L'azione non si annulla: il QR già stampato smetterà di aprire il documento.">Revoca link</button>
</form>
</li>`
}

// revocaDalla manda il modulo della revoca della vendita id con la query e i campi revoke[…] dati a coppie, più il token.
func revocaDalla(b *browser, id int64, query string, kv ...string) risposta {
	b.t.Helper()
	v := url.Values{"_csrf_token": {b.token}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Set("revoke["+kv[i]+"]", kv[i+1])
	}
	return b.vai("POST", "/sales/"+sid(id)+"/revoca"+query, v, nil)
}

// inventario: VEN-26
// I moduli: sotto ogni revisione con il link non revocato, solo per il titolare, #revoke-form-<id> verso /revoca con i
// filtri, con l'id nascosto, il campo e la domanda col numero della revisione; l'avviso solo sulla corrente (il numero più
// alto, anche se l'elenco è in un altro ordine di id); nessun modulo sotto una revisione revocata. Anche su una vendita
// chiusa. Il dipendente non ne ha nessuno.
func TestRevocaModuli(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	terza := p.revisioneVendita(t, id, 3, "2026-10-15", "Anello ricorretto")
	prima := p.revisioneVendita(t, id, 1, "2026-10-15", "Anello inventato")
	seconda := p.revisioneVendita(t, id, 2, "2026-10-15", "Anello corretto")
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'QR sbagliato', '2026-11-02T09:05:00.000000Z')`, prima)
	chiusa := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "refunded", 2026, 5, nil, false)
	unica := p.revisioneVendita(t, chiusa, 1, "2026-10-16", "Spilla inventata")
	tit := titolareDentro(t, p.h)
	r := tit.vai("GET", "/sales/"+sid(id)+"?cerca=anello", nil, nil)
	contiene(t, "titolare", r.corpo,
		`<li id="revision-`+sid(prima)+`">Revisione 1 · 2026-10-15 · Anello inventato<p class="vendita-revoca">Link revocato il 02/11/2026 10:05 · QR sbagliato</p></li>`+"\n"+
			`<li id="revision-`+sid(seconda)+`">Revisione 2 · 2026-10-15 · Anello corretto`+moduloRevocaAtteso(id, seconda, 2, "?cerca=anello", tit.token, false, "")+"\n"+
			`<li id="revision-`+sid(terza)+`">Revisione 3 · 2026-10-15 · Anello ricorretto`+moduloRevocaAtteso(id, terza, 3, "?cerca=anello", tit.token, true, "")+"\n</ol>")
	nonContiene(t, "titolare", r.corpo, `id="revoke-form-`+sid(prima)+`"`, `id="revoke-current-`+sid(seconda)+`"`)
	c := tit.vai("GET", "/sales/"+sid(chiusa), nil, nil)
	contiene(t, "chiusa", c.corpo, moduloRevocaAtteso(chiusa, unica, 1, "", tit.token, true, ""))
	dip := dipendenteDentro(t, p.h)
	for _, x := range []int64{id, chiusa} {
		d := dip.vai("GET", "/sales/"+sid(x), nil, nil)
		contiene(t, "dipendente", d.corpo, `<ol id="sale-revisions"`)
		nonContiene(t, "dipendente", d.corpo, "revoke-form-", "revoke-current-", "Revoca link", "/revoca")
	}
}

// inventario: VEN-26
// La revoca del titolare su una vendita emessa davvero (con il token): 302 alla scheda con i filtri e «Link revocato.»; la
// riga «Link revocato il … · motivo» (con «\r\n» diventato «\n» e ripulito), nessun modulo sotto la revisione revocata; la
// revoca e una riga sale.public_access_revoked senza dati. Il token non è nella pagina, nell'indirizzo, nel registro
// dell'applicazione né nell'audit (neanche la sua impronta). Una seconda revoca dalla pagina vecchia: «Link già revocato.»
// sulla scheda di adesso (200), e niente cambia.
func TestRevocaDallaScheda(t *testing.T) {
	p := facciaEmissione(t, pubblicoVendite)
	p.profilo(t)
	id := p.vendita(t, "2026-11-03", "Vinted", "Bracciale inventato", "Acquirente Due", "", 0, 0, nil, false)
	e := p.emessaDalDominio(t, id)
	b := titolareDentro(t, p.h)
	vecchia := b.vai("GET", "/sales/"+sid(id), nil, nil)
	contiene(t, "prima", vecchia.corpo, moduloRevocaAtteso(id, e.Revisione, 1, "", b.token, true, ""))
	r := revocaDalla(b, id, "?cerca=x", "revision_id", sid(e.Revisione), "reason", " QR sbagliato\r\nnel pacco ")
	if !redirectA(r, "/sales/"+sid(id)+"?cerca=x") {
		t.Fatalf("%d %q %s", r.codice, r.location, r.corpo)
	}
	g := b.vai("GET", r.location, nil, nil)
	contiene(t, "revocata", g.corpo, `<div role="status" class="flash flash-info">Link revocato.</div>`,
		`<p class="vendita-revoca">Link revocato il 22/11/2026 10:00 · QR sbagliato`+"\n"+`nel pacco</p></li>`)
	nonContiene(t, "revocata", g.corpo, "revoke-form-", "revoke-current-")
	if p.conta(t, `SELECT count(*) FROM revoche_revisioni_vendite WHERE revisione_vendita_id = ? AND motivo = ? AND revocata_il = '2026-11-22T09:00:00.000000Z'`,
		e.Revisione, "QR sbagliato\nnel pacco") != 1 {
		t.Error("revoca non scritta come attesa")
	}
	if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_access_revoked' AND risorsa = 'sale_revision' AND id_risorsa = ?
		AND esito = 'ok' AND dati = '{}' AND attore = 'titolare@esempio.it'`, sid(e.Revisione)) != 1 {
		t.Error("audit")
	}
	impronta := hex.EncodeToString(vendite.ImprontaToken(e.Token))
	for nome, testo := range map[string]string{"pagina": g.corpo, "indirizzo": r.location, "registro": p.reg.String()} {
		if strings.Contains(testo, e.Token) || strings.Contains(strings.ToLower(testo), impronta) {
			t.Errorf("token o impronta nel %s", nome)
		}
	}
	if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE instr(dati, ?) > 0 OR instr(lower(dati), ?) > 0 OR instr(id_risorsa, ?) > 0`,
		e.Token, impronta, e.Token) != 0 {
		t.Error("token o impronta nell'audit")
	}
	// La seconda revoca, dalla pagina aperta prima (il modulo c'era ancora).
	s := revocaDalla(b, id, "", "revision_id", sid(e.Revisione), "reason", "Seconda scheda")
	if s.codice != 200 {
		t.Fatalf("seconda: %d %q", s.codice, s.location)
	}
	contiene(t, "seconda", s.corpo, `<div role="alert" class="flash flash-errore">Link già revocato.</div>`, "Link revocato il 22/11/2026 10:00 · QR sbagliato")
	nonContiene(t, "seconda", s.corpo, "revoke-form-", "Seconda scheda")
	if p.conta(t, `SELECT count(*) FROM revoche_revisioni_vendite`) != 1 || p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_access_revoked'`) != 1 {
		t.Error("la seconda revoca ha scritto")
	}
}

// inventario: VEN-26
// I rifiuti. Il motivo vuoto, di soli spazi, oltre i 2000 caratteri o non un testo: «Scrivi il motivo della revoca (al
// massimo 2000 caratteri).» sulla scheda (200) con quanto scritto nel campo di quella revisione. Un id di revisione non
// scritto come la pagina lo scrive, non un testo, di un'altra vendita: «Revoca non consentita.» sulla scheda. Una vendita
// nel cestino, che non c'è o un id illeggibile: il registro con lo stesso messaggio. Un modulo senza revoke, senza
// revision_id o senza reason torna alla scheda senza messaggio. Niente cambia.
func TestRevocaRifiuti(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	rev := p.revisioneVendita(t, id, 1, "2026-10-15", "Anello inventato")
	altra := p.vendita(t, "2026-10-16", "Etsy", "Spilla inventata", "Acquirente Due", "", 2026, 5, nil, false)
	revAltra := p.revisioneVendita(t, altra, 1, "2026-10-16", "Spilla inventata")
	cestino := p.vendita(t, "2026-10-16", "Etsy", "Spilla buttata", "Acquirente Due", "", 2026, 6, nil, true)
	revCestino := p.revisioneVendita(t, cestino, 1, "2026-10-16", "Spilla buttata")
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	const motivo = `<div role="alert" class="flash flash-errore">Scrivi il motivo della revoca (al massimo 2000 caratteri).</div>`
	const nonConsentita = `<div role="alert" class="flash flash-errore">Revoca non consentita.</div>`
	lungo := strings.Repeat("a", 2001)
	for nome, m := range map[string]string{"vuoto": "", "spazi": " \r\n ", "lungo": lungo} {
		r := revocaDalla(b, id, "?cerca=x", "revision_id", sid(rev), "reason", m)
		if r.codice != 200 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, r.corpo, motivo, moduloRevocaAtteso(id, rev, 1, "?cerca=x", b.token, true, strings.ReplaceAll(m, "\r\n", "\n")))
	}
	lista := url.Values{"_csrf_token": {b.token}, "revoke[revision_id]": {sid(rev)}, "revoke[reason][]": {"QR"}}
	if r := b.vai("POST", "/sales/"+sid(id)+"/revoca", lista, nil); r.codice != 200 || !strings.Contains(r.corpo, motivo) {
		t.Errorf("motivo come lista: %d", r.codice)
	}
	for nome, x := range map[string]string{"più": "+" + sid(rev), "zero davanti": "0" + sid(rev), "spazio": " " + sid(rev), "testo": "abc",
		"zero": "0", "d'altri": sid(revAltra), "assente": "999"} {
		r := revocaDalla(b, id, "?cerca=x", "revision_id", x, "reason", "QR sbagliato")
		if r.codice != 200 {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, r.corpo, nonConsentita, moduloRevocaAtteso(id, rev, 1, "?cerca=x", b.token, true, ""))
	}
	idLista := url.Values{"_csrf_token": {b.token}, "revoke[revision_id][]": {sid(rev)}, "revoke[reason]": {"QR"}}
	if r := b.vai("POST", "/sales/"+sid(id)+"/revoca", idLista, nil); r.codice != 200 || !strings.Contains(r.corpo, nonConsentita) {
		t.Errorf("id come lista: %d", r.codice)
	}
	for nome, x := range map[string][2]string{"cestino": {sid(cestino), sid(revCestino)}, "assente": {"999", sid(rev)},
		"zero": {"0", sid(rev)}, "testo": {"abc", sid(rev)}} {
		r := b.vai("POST", "/sales/"+x[0]+"/revoca?stato=issued", url.Values{"_csrf_token": {b.token}, "revoke[revision_id]": {x[1]},
			"revoke[reason]": {"Troppo tardi"}}, nil)
		if !redirectA(r, "/sales?stato=issued") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		contiene(t, nome, b.vai("GET", r.location, nil, nil).corpo, nonConsentita)
	}
	for nome, v := range map[string]url.Values{
		"senza revoke":     {"_csrf_token": {b.token}},
		"senza id":         {"_csrf_token": {b.token}, "revoke[reason]": {"QR"}},
		"senza motivo":     {"_csrf_token": {b.token}, "revoke[revision_id]": {sid(rev)}},
		"revoke non mappa": {"_csrf_token": {b.token}, "revoke": {"x"}, "revoke[revision_id]": {sid(rev)}, "revoke[reason]": {"QR"}},
	} {
		r := b.vai("POST", "/sales/"+sid(id)+"/revoca?p=2", v, nil)
		if !redirectA(r, "/sales/"+sid(id)+"?p=2") {
			t.Fatalf("%s: %d %q", nome, r.codice, r.location)
		}
		if g := b.vai("GET", r.location, nil, nil); strings.Contains(g.corpo, "flash-errore") || strings.Contains(g.corpo, "flash-info") {
			t.Errorf("%s: con un messaggio", nome)
		}
	}
	if p.conta(t, `SELECT count(*) FROM revoche_revisioni_vendite`) != 0 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Error("è cambiato qualcosa")
	}
}

// inventario: VEN-26
// Con due revisioni il motivo rifiutato torna solo nel modulo della revisione mandata: la casella dell'altra resta vuota.
func TestRevocaMotivoSoloNelSuoModulo(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	prima := p.revisioneVendita(t, id, 1, "2026-10-15", "Anello inventato")
	seconda := p.revisioneVendita(t, id, 2, "2026-10-15", "Anello corretto")
	b := titolareDentro(t, p.h)
	b.vai("GET", "/sales/"+sid(id), nil, nil)
	for _, x := range []struct {
		rev, altra int64
		n, nAltra  int64
	}{{prima, seconda, 1, 2}, {seconda, prima, 2, 1}} {
		r := revocaDalla(b, id, "", "revision_id", sid(x.rev), "reason", "   ")
		if r.codice != 200 {
			t.Fatalf("%d: %d %q", x.rev, r.codice, r.location)
		}
		contiene(t, "rifiutata", r.corpo, moduloRevocaAtteso(id, x.rev, x.n, "", b.token, x.n == 2, "   "),
			moduloRevocaAtteso(id, x.altra, x.nAltra, "", b.token, x.nAltra == 2, ""))
	}
}

// inventario: VEN-26, ACC-05
// Solo il titolare revoca: il dipendente non vede moduli e una revoca forgiata torna alla scheda con «Operazione riservata
// al titolare.» senza toccare niente; poi il titolare revoca con lo stesso modulo.
func TestRevocaSoloTitolare(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	rev := p.revisioneVendita(t, id, 1, "2026-10-15", "Anello inventato")
	dip := dipendenteDentro(t, p.h)
	nonContiene(t, "dipendente", dip.vai("GET", "/sales/"+sid(id), nil, nil).corpo, "revoke-form-")
	r := revocaDalla(dip, id, "?p=2", "revision_id", sid(rev), "reason", "Revoca forgiata")
	if !redirectA(r, "/sales/"+sid(id)+"?p=2") {
		t.Fatalf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", r.location, nil, nil).corpo, `<div role="alert" class="flash flash-errore">Operazione riservata al titolare.</div>`)
	if p.conta(t, `SELECT count(*) FROM revoche_revisioni_vendite`) != 0 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Fatal("il dipendente ha revocato")
	}
	tit := titolareDentro(t, p.h)
	tit.vai("GET", "/sales/"+sid(id), nil, nil)
	if r := revocaDalla(tit, id, "", "revision_id", sid(rev), "reason", "QR sbagliato"); !redirectA(r, "/sales/"+sid(id)) {
		t.Fatalf("titolare: %d %q", r.codice, r.location)
	}
	if p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_access_revoked' AND attore = 'titolare@esempio.it'`) != 1 {
		t.Error("revoca del titolare")
	}
}

// inventario: VEN-26, ACC-17
// Il CSRF: la revoca senza il token (o con un token sbagliato) è rifiutata con 403, per il titolare e per il dipendente, e
// niente cambia; senza accesso nessuna riuscita.
func TestRevocaCSRF(t *testing.T) {
	p := facciaConVendite(t, nil)
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 4, nil, false)
	rev := p.revisioneVendita(t, id, 1, "2026-10-15", "Anello inventato")
	v := url.Values{"revoke[revision_id]": {sid(rev)}, "revoke[reason]": {"QR sbagliato"}}
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		b.vai("GET", "/sales/"+sid(id), nil, nil)
		for _, token := range []string{"", "sbagliato"} {
			f := cloneValues(v)
			if token != "" {
				f.Set("_csrf_token", token)
			}
			if r := b.vai("POST", "/sales/"+sid(id)+"/revoca", f, nil); r.codice != 403 {
				t.Errorf("%s token %q: %d %q", nome, token, r.codice, r.location)
			}
		}
	}
	fuori := nuovoBrowser(t, p.h)
	if r := fuori.vai("POST", "/sales/"+sid(id)+"/revoca", v, nil); r.codice == 200 || r.codice == 302 && r.location != "/login" {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	if p.conta(t, `SELECT count(*) FROM revoche_revisioni_vendite`) != 0 || p.conta(t, `SELECT count(*) FROM eventi_audit`) != 0 {
		t.Error("senza CSRF è cambiato qualcosa")
	}
}

// venditeRevocaGuasta hanno una vendita emessa con una revisione e rispondono alla revoca con l'errore dato.
type venditeRevocaGuasta struct {
	venditeFinte
	err error
}

func (v venditeRevocaGuasta) Dettaglio(_ context.Context, id int64) (vendite.Scheda, error) {
	a, n := int64(2026), int64(1)
	return vendite.Scheda{Riga: vendite.Riga{ID: id, Anno: &a, Numero: &n, DataVendita: "2026-11-03", Canale: "Etsy",
		Descrizione: "Anello inventato", Acquirente: "Acquirente Prova", Stato: vendite.StatoEmessa}, MesiGaranzia: 24,
		Revisioni: []vendite.Revisione{{ID: 11, Numero: 1, DataVendita: "2026-11-03", Descrizione: "Anello inventato"}}}, nil
}

func (v venditeRevocaGuasta) Revoca(context.Context, int64, int64, *string, audit.Contesto) error {
	return v.err
}

// inventario: VEN-26
// Un guasto del database: la scheda ridisegnata con «Revoca non consentita.» e una riga nel registro dell'applicazione;
// un motivo rifiutato dal dominio torna nel campo. Senza le vendite la pagina d'errore.
func TestRevocaGuasti(t *testing.T) {
	p := facciaConVendite(t, nil)
	for _, c := range []struct {
		err             error
		messaggio, nota string
	}{
		{errors.New("database guasto"), msgRevocaNonConsentita, "revoca del link non riuscita"},
		{vendite.ErrMotivoRevoca, msgMotivoRevoca, ""},
		{vendite.ErrGiaRevocata, msgLinkGiaRevocato, ""},
	} {
		reg := &bytes.Buffer{}
		o := clock.NuovoFinto(time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
		dd := dipendenzeProva(&sondaFinta{pronto: true}, slog.New(slog.NewTextHandler(reg, nil)), accounts.NuoviUtenti(p.d, o))
		dd.Orologio, dd.Limiti, dd.Vendite = o, ratelimit.Nuovo(o), venditeRevocaGuasta{err: c.err}
		h, _, e := costruisciInterna(dd, nil)
		if e != nil {
			t.Fatal(e)
		}
		b := titolareDentro(t, h)
		b.vai("GET", "/sales", nil, nil)
		r := revocaDalla(b, 7, "", "revision_id", "11", "reason", "Scritto a mano")
		if r.codice != 200 {
			t.Fatalf("%v: %d", c.err, r.codice)
		}
		contiene(t, c.messaggio, r.corpo, `<div role="alert" class="flash flash-errore">`+c.messaggio+`</div>`)
		atteso := ""
		if c.err == vendite.ErrMotivoRevoca {
			atteso = "Scritto a mano"
		}
		contiene(t, c.messaggio, r.corpo, moduloRevocaAtteso(7, 11, 1, "", b.token, true, atteso))
		if c.nota != "" && (!strings.Contains(reg.String(), c.nota) || !strings.Contains(reg.String(), "database guasto")) {
			t.Errorf("registro %q", reg.String())
		}
		if c.nota == "" && strings.Contains(reg.String(), "level=ERROR") {
			t.Errorf("%v: riga d'errore nel registro %q", c.err, reg.String())
		}
	}
	senza := facciaConAltreVendite(t, p, nil)
	b := titolareDentro(t, senza)
	b.vai("GET", "/", nil, nil)
	if r := revocaDalla(b, 7, "", "revision_id", "11", "reason", "x"); r.codice != 500 {
		t.Errorf("revoca senza vendite: %d", r.codice)
	}
}
