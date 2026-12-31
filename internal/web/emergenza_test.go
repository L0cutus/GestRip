package web

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// Le pagine del registro di emergenza in sola lettura e il banner (slice 180, EME-01, EME-03, EME-04, EME-21), come
// EmergencyLive :index e :show, Layouts.emergency_banner/1 e il pipeline :emergency_banner dello standalone a
// go-baseline, senza LiveView e senza moduli (apertura e chiusura nella 181, righe nella 182). Tutti i dati sono
// inventati.

// emergenzaFinta è il registro vuoto delle prove che non guardano il registro.
type emergenzaFinta struct{}

func (emergenzaFinta) EventoCorrente(context.Context) (*emergenza.EventoSalvato, error) {
	return nil, nil
}
func (emergenzaFinta) Storico(context.Context) ([]emergenza.EventoSalvato, error) { return nil, nil }
func (emergenzaFinta) Evento(context.Context, int64) (emergenza.EventoSalvato, []emergenza.RigaSalvata, error) {
	return emergenza.EventoSalvato{}, nil, emergenza.ErrEventoNonTrovato
}
func (emergenzaFinta) Apri(context.Context, emergenza.Evento, audit.Contesto, bool) (emergenza.Aperto, error) {
	return emergenza.Aperto{}, errors.New("registro finto: niente aperture")
}
func (emergenzaFinta) Chiudi(context.Context, int64, audit.Contesto) error {
	return emergenza.ErrEventoNonTrovato
}
func (emergenzaFinta) Registra(context.Context, int64, emergenza.Riga, audit.Contesto) (emergenza.RigaScritta, error) {
	return emergenza.RigaScritta{}, emergenza.ErrEventoNonTrovato
}
func (emergenzaFinta) Scansiona(context.Context, int64, string, audit.Contesto) (emergenza.Precompilata, error) {
	return emergenza.Precompilata{}, emergenza.ErrEventoNonTrovato
}
func (emergenzaFinta) Disponibili(context.Context) ([]emergenza.Precompilata, error) { return nil, nil }
func (emergenzaFinta) RegistraBusta(context.Context, int64, emergenza.Riga, int64, audit.Contesto) (emergenza.RigaScritta, error) {
	return emergenza.RigaScritta{}, emergenza.ErrEventoNonTrovato
}

func (emergenzaFinta) Ricevuta(context.Context, int64, int64) (emergenza.RicevutaLetta, error) {
	return emergenza.RicevutaLetta{}, emergenza.ErrRigaNonTrovata
}
func (emergenzaFinta) Riepilogo(context.Context, int64) (emergenza.RiepilogoLetto, error) {
	return emergenza.RiepilogoLetto{}, emergenza.ErrEventoNonTrovato
}

// emergenzaContata è il registro vero che conta le letture dell'evento corrente (quelle del banner) e può guastarsi.
type emergenzaContata struct {
	*emergenza.Registro
	letture int
	guasto  bool
}

func (e *emergenzaContata) EventoCorrente(ctx context.Context) (*emergenza.EventoSalvato, error) {
	e.letture++
	if e.guasto {
		return nil, errors.New("database guasto")
	}
	return e.Registro.EventoCorrente(ctx)
}

func (e *emergenzaContata) Storico(ctx context.Context) ([]emergenza.EventoSalvato, error) {
	if e.guasto {
		return nil, errors.New("database guasto")
	}
	return e.Registro.Storico(ctx)
}

type provaEmergenza struct {
	h   http.Handler
	pub http.Handler
	d   *db.DB
	o   *clock.Finto
	b   *buste.Buste
	dir string
	reg *emergenzaContata
}

// facciaConEmergenza è la faccia interna (e quella pubblica) con un database vero, gli account di contiBase, il profilo
// del negozio, le buste vere con l'archivio delle foto e il registro vero contato; extra aggiunge rotte alla faccia
// interna.
func facciaConEmergenza(t *testing.T, extra func(*facciaWeb, *http.ServeMux)) provaEmergenza {
	t.Helper()
	return facciaConEmergenzaE(t, extra, false)
}

// facciaConEmergenzaE è facciaConEmergenza; conBackup accende anche le due pagine del backup (Backup finto e conferma
// del ripristino), per la voce 41.
func facciaConEmergenzaE(t *testing.T, extra func(*facciaWeb, *http.ServeMux), conBackup bool) provaEmergenza {
	t.Helper()
	dir := t.TempDir()
	d, err := db.Apri(conModello(t, filepath.Join(dir, "gestrip.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(context.Background(), o); err != nil {
		t.Fatal(err)
	}
	inserisciConti(t, d, contiBase)
	eseguiSQL(t, d, `INSERT INTO profilo_negozio (nome, condizioni_garanzia, creato_il, aggiornato_il) VALUES ('Bottega di Prova', '', ?, ?)`,
		istanteHome, istanteHome)
	archivio := media.Nuovo(media.CartellaDi(filepath.Join(dir, "gestrip.db")))
	b := buste.Nuove(d, o).ConFoto(archivio, normalizzaQui{}).
		ConMiniature(media.NuoveMiniature(archivio, media.MiniatureDi(filepath.Join(dir, "gestrip.db")), miniaturaQui{}))
	reg := &emergenzaContata{Registro: emergenza.NuovoRegistro(d, o)}
	dd := dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, accounts.NuoviUtenti(d, o))
	dd.Orologio, dd.Limiti, dd.Buste, dd.Audit, dd.Emergenza = o, ratelimit.Nuovo(o), b, audit.Nuovo(d, o), reg
	if conBackup {
		dd.Backup, dd.Ripristino = &backupFinto{stato: statoSano()}, backup.NuovaConferma(d, o)
	}
	h, _, err := costruisciInterna(dd, extra)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := Pubblica(dd)
	if err != nil {
		t.Fatal(err)
	}
	return provaEmergenza{h: h, pub: pub, d: d, o: o, b: b, dir: dir, reg: reg}
}

// bustaFirmata è una busta pronta con una foto e la firma di consegna: dà l'id della busta e quello della foto.
func (p provaEmergenza) bustaFirmata(t *testing.T) (int64, int64) {
	t.Helper()
	id := bustaScheda(t, p.d, p.o, nil)
	c := audit.Contesto{Attore: "titolare@esempio.it"}
	if _, err := p.b.CambiaStato(context.Background(), id, "pronta", c); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(p.dir, "in-foto.png")
	if err := os.WriteFile(in, []byte(pngPixel), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := p.b.AllegaFoto(context.Background(), id, []buste.Caricamento{{Percorso: in, NomeOriginale: "foto.png"}}, nil, c)
	if err != nil || len(f) != 1 {
		t.Fatalf("AllegaFoto: %v", err)
	}
	if err := p.b.CatturaFirma(context.Background(), strconv.FormatInt(id, 10), "data:image/png;base64,"+firmaPNG, "", c); err != nil {
		t.Fatal(err)
	}
	return id, f[0].ID
}

func (p provaEmergenza) evento(t *testing.T, inizio string, fine any, motivo string, matricola any) int64 {
	t.Helper()
	r, err := p.d.Scrittura.Exec(`INSERT INTO eventi_emergenza (iniziato_il, chiuso_il, motivo, matricola_registratore, creato_il,
		aggiornato_il) VALUES (?, ?, ?, ?, ?, ?)`, inizio, fine, motivo, matricola, inizio, inizio)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

func (p provaEmergenza) riga(t *testing.T, evento, numero int64, descrizione string, lordo int64, aliquota int, pagamento string,
	cliente, stornoDi any, il string) int64 {
	t.Helper()
	imp, iva := emergenza.Scorpora(lordo, aliquota)
	r, err := p.d.Scrittura.Exec(`INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione,
		lordo_centesimi, aliquota_iva, imponibile_centesimi, iva_centesimi, pagamento, nome_cliente, storno_di_id, creato_il)
		VALUES (?, 2026, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, evento, numero, descrizione, lordo, aliquota, imp, iva, pagamento,
		cliente, stornoDi, il)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

// sezioneDocumentiVeri è «📦 Documenti dell'evento» con i documenti registrati davvero: il pacchetto con la sua frase
// (dalla 188), il riepilogo (dalla 187) e il CSV (dalla 185).
func sezioneDocumentiVeri(e string) string {
	return `<section id="emergency-documents" class="riquadro">
<h2>📦 Documenti dell'evento</h2>
<div class="emergenza-documenti">` + linkPacchetto("/emergenza/"+e) + linkRiepilogo("/emergenza/"+e) + `<a id="emergency-csv" href="/emergenza/` + e + `/export.csv" class="pulsante-contorno">⬇ Solo CSV</a></div>
<p class="sotto">Il pacchetto è un PDF con il CSV allegato: scaricalo, firmalo (firma digitale + marca temporale) e trasmettilo. Il CSV da solo serve per caricare i corrispettivi sul portale AdE.</p>
</section>
`
}

// linkPacchetto sono «📦 Pacchetto completo (firma)» e «📲 Pacchetto: Condividi / Stampa» dell'evento e (slice 188), con
// lo spazio dopo.
func linkPacchetto(e string) string {
	return `<a id="emergency-package" href="` + e + `/pacchetto.pdf?download=1" class="pulsante emergenza-pulsante">📦 Pacchetto completo (firma)</a> <a id="emergency-package-share" href="` +
		e + `/pacchetto.pdf?download=1" data-share-pdf="` + e + `/pacchetto.pdf" class="pulsante-contorno">📲 Pacchetto: Condividi / Stampa</a> `
}

// linkRiepilogo sono «📋 Riepilogo» e «📲 Riepilogo: Condividi / Stampa» dell'evento e (slice 187), con lo spazio dopo.
func linkRiepilogo(e string) string {
	return `<a id="emergency-summary" href="` + e + `/cumulativo.pdf" target="_blank" class="pulsante-contorno">📋 Riepilogo</a> <a id="emergency-summary-share" href="` +
		e + `/cumulativo.pdf?download=1" data-share-pdf="` + e + `/cumulativo.pdf" class="pulsante-contorno">📲 Riepilogo: Condividi / Stampa</a> `
}

// azioniRicevuta sono «📄 Ricevuta» e «📲 Condividi / Stampa» di una riga (slice 186, rotta vera), con l'a capo dopo.
func azioniRicevuta(evento, riga int64) string {
	pdf := "/emergenza/" + sid(evento) + "/riga/" + sid(riga) + "/ricevuta.pdf"
	return `<div class="emergenza-riga-azioni"><a id="emergency-entry-` + sid(riga) + `-receipt" href="` + pdf +
		`" target="_blank" class="pulsante-contorno">📄 Ricevuta</a> <a id="emergency-entry-` + sid(riga) + `-share" href="` + pdf +
		`?download=1" data-share-pdf="` + pdf + `" class="pulsante-contorno">📲 Condividi / Stampa</a></div>` + "\n"
}

// Le rotte dei documenti (185–188) come rotte di prova: le pagine mostrano i loro link solo quando ci sono. Quelle già
// registrate davvero (il CSV dalla 185) restano le vere.
func rotteDocumentiEmergenza(f *facciaWeb, mux *http.ServeMux) {
	for _, p := range []string{patternRicevutaEmergenza, patternRiepilogoEmergenza, patternPacchettoEmergenza, patternCSVEmergenza} {
		if !f.haRotta(p) {
			f.rotta(mux, p, personale, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
		}
	}
}

const bannerAtteso = `<div id="emergency-banner" role="status" class="banner-emergenza">
🚨 <strong>Registro d'Emergenza ATTIVO</strong>
— il registratore telematico non è disponibile. Tutti gli incassi vanno registrati in
emergenza.
<a href="/emergenza/`

const guidaEmergenza = `<details id="emergency-howto" class="emergenza-guida">
<summary>❓ Come funziona</summary>
<ol class="riquadro">
<li><strong>Apri evento</strong> quando il registratore va in fermo (guasto, blackout, manutenzione…).</li>
<li>Per ogni incasso scegli la modalità: <em>📷 QR busta</em>, <em>🔎 ricerca riparazione</em> oppure <em>✏ vendita libera</em>.</li>
<li>Stampa la ricevuta A4 al cliente (📄 Ricevuta su ogni riga).</li>
<li>A fine evento <strong>chiudi</strong>: scarica il <strong>pacchetto completo</strong> (PDF con il CSV allegato) da firmare e <strong>trasmetti i corrispettivi</strong> dal portale AdE → <em>Fatture e Corrispettivi → Corrispettivi → Procedure di emergenza</em>.</li>
</ol>
</details>`

// moduloAperturaAtteso è il modulo «Apri nuovo evento» con i valori e gli errori (già scappati) dati.
func moduloAperturaAtteso(token, motivo, matricola, erroreMotivo, erroreMatricola string) string {
	errore := func(e string) string {
		if e == "" {
			return ""
		}
		return `<p class="field-error">` + e + "</p>\n"
	}
	return `<form id="emergency-open-form" action="/emergenza/apri" method="post" class="riquadro emergenza-apri" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + token + `">
<h2>Apri nuovo evento</h2>
<div class="fieldset">
<label for="event_reason"><span class="label">Motivo</span>
<input type="text" id="event_reason" name="event[reason]" value="` + motivo + `"></label>
` + errore(erroreMotivo) + `</div>
<div class="fieldset">
<label for="event_recorder_serial"><span class="label">Matricola registratore (opzionale)</span>
<input type="text" id="event_recorder_serial" name="event[recorder_serial]" value="` + matricola + `"></label>
` + errore(erroreMatricola) + `</div>
<button type="submit" data-confirm="Aprire un nuovo evento d&#39;emergenza? Usalo solo se il registratore telematico non è davvero disponibile." class="emergenza-pulsante emergenza-apri-pulsante">🚨 Apri evento</button>
</form>
`
}

// inventario: EME-01, EME-02, EME-03
// L'indice senza eventi, per titolare e dipendente: titolo, frase, la guida, il modulo «Apri nuovo evento» (il motivo
// della D-178 già scritto, la matricola vuota, la conferma dello standalone), lo storico vuoto; niente riquadro
// dell'evento aperto, niente «🔒 Chiudi evento», niente banner; la voce «🚨 Registro Emergenza» nel menu.
func TestEmergenzaIndiceVuoto(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/emergenza", nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		contiene(t, nome, r.corpo, "<title>Registro d&#39;Emergenza · Laboratorio</title>",
			`<a href="/emergenza">🚨 Registro Emergenza</a>`,
			`<main class="gs-page">`+"\n"+`<h1>🚨 Registro d'Emergenza</h1>`+"\n"+
				`<p class="sotto">Da usare <strong>solo</strong> quando il registratore telematico non è disponibile. Registra qui i corrispettivi e ricordati di trasmetterli a fine evento.</p>`+"\n"+guidaEmergenza+"\n"+
				moduloAperturaAtteso(b.token, "Registratore telematico non disponibile", "", "", "")+
				`<h2>Storico eventi chiusi</h2>`+"\n"+`<p id="emergency-history-empty" class="sotto">Nessun evento d'emergenza registrato.</p>`+"\n"+`</main>`)
		nonContiene(t, nome, r.corpo, `id="emergency-open"`, `id="emergency-history"`, `id="emergency-banner"`, "Chiudi evento",
			"/chiudi")
	}
}

// confermaChiusuraAttesa è la conferma della D-177 come la scrive l'attributo.
const confermaChiusuraAttesa = "Chiudere l&#39;evento d&#39;emergenza? Dopo la chiusura non potrai aggiungere altre righe. Poi scarica il pacchetto completo (PDF&#43;CSV) dallo storico, firmalo e trasmetti i corrispettivi sul portale AdE."

// inventario: EME-01, EME-03, EME-14, EME-21
// L'indice con un evento aperto e tre chiusi: il riquadro «⚠ Evento aperto» (inizio a Roma, motivo e matricola
// scappati, «📜 Vedi righe»), «🔒 Chiudi evento» con la conferma della D-177 solo per il titolare, niente modulo di
// apertura; lo storico dal più
// recente per inizio, con «inizio → fine» che porta al dettaglio e il motivo, «Pacchetto» (?download=1) e «CSV» (rotte
// della 188 e della 185). Il banner c'è e l'evento corrente si legge una volta sola per la pagina.
func TestEmergenzaIndiceConEventi(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	vecchio := p.evento(t, "2026-10-01T08:00:00.000000Z", "2026-10-01T10:15:00.000000Z", "Guasto <inventato>", nil)
	recente := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", "M-9")
	aperto := p.evento(t, "2026-12-02T08:30:00.000000Z", nil, "Registratore & stampante fermi", "MATR <1>")
	titolare, dipendente := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	chiudi := map[string]func() string{"dipendente": func() string { return "" }, "titolare": func() string {
		return `<form id="emergency-close-form" action="/emergenza/` + sid(aperto) + `/chiudi" method="post" class="emergenza-chiudi" data-invio-unico>
<input name="_csrf_token" type="hidden" value="` + titolare.token + `"><button type="submit" data-confirm="` + confermaChiusuraAttesa +
			`" class="emergenza-chiudi-pulsante">🔒 Chiudi evento</button>
</form>
`
	}}
	for nome, b := range map[string]*browser{"titolare": titolare, "dipendente": dipendente} {
		p.reg.letture = 0
		r := b.vai("GET", "/emergenza", nil, nil)
		if r.codice != 200 || p.reg.letture != 1 {
			t.Fatalf("%s: %d, %d letture dell'evento corrente", nome, r.codice, p.reg.letture)
		}
		contiene(t, nome, r.corpo, bannerAtteso+sid(aperto)+`" class="banner-emergenza-link">Apri registro →</a>`+"\n</div>",
			guidaEmergenza+"\n"+`<section id="emergency-open" class="riquadro emergenza-aperto">
<h2>⚠ Evento aperto</h2>
<p><strong>Inizio:</strong> 02/12/2026 09:30<br><strong>Motivo:</strong> Registratore &amp; stampante fermi<span><br><strong>Matricola registratore:</strong> MATR &lt;1&gt;</span></p>
<a href="/emergenza/`+sid(aperto)+`" class="pulsante emergenza-pulsante">📜 Vedi righe</a>
`+chiudi[nome]()+`</section>
<h2>Storico eventi chiusi</h2>
<ul id="emergency-history" class="emergenza-storico">
<li id="emergency-event-`+sid(recente)+`" class="riquadro"><a href="/emergenza/`+sid(recente)+`" class="forte">20/11/2026 16:00 → 21/11/2026 08:30</a>
<p class="sotto">Blackout di prova</p>
<p class="emergenza-link"><a href="/emergenza/`+sid(recente)+`/pacchetto.pdf?download=1">Pacchetto</a> · <a href="/emergenza/`+sid(recente)+`/export.csv">CSV</a></p>
</li>
<li id="emergency-event-`+sid(vecchio)+`" class="riquadro"><a href="/emergenza/`+sid(vecchio)+`" class="forte">01/10/2026 10:00 → 01/10/2026 12:15</a>
<p class="sotto">Guasto &lt;inventato&gt;</p>
<p class="emergenza-link"><a href="/emergenza/`+sid(vecchio)+`/pacchetto.pdf?download=1">Pacchetto</a> · <a href="/emergenza/`+sid(vecchio)+`/export.csv">CSV</a></p>
</li>
</ul>
</main>`)
		nonContiene(t, nome, r.corpo, `id="emergency-history-empty"`, `id="emergency-open-form"`)
		if nome == "dipendente" {
			nonContiene(t, nome, r.corpo, "Chiudi evento", "/chiudi")
		}
	}
}

// inventario: EME-04, EME-23
// Il dettaglio di un evento chiuso: «🚨 Evento #N», inizio e «Fine: …» a Roma, motivo, matricola; le righe per numero
// con «#N», «STORNO» sugli storni, l'ora HH:MM di Roma, l'importo con la virgola, la descrizione scappata, «👤 cliente»
// solo se c'è, il pagamento con le parole del modulo (D-175), «IVA X% · importo»; il conteggio e il totale dei lordi
// con gli storni; «📦 Documenti dell'evento» con pacchetto (188), riepilogo (187) e CSV (185); i pulsanti della ricevuta
// su ogni riga, anche a evento chiuso (D-176, 186); niente moduli (storno ed eliminazione nella 184).
// Uguale per titolare e dipendente.
func TestEmergenzaDettaglio(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", "M-9")
	altro := p.evento(t, "2026-10-01T08:00:00.000000Z", "2026-10-01T10:15:00.000000Z", "Altro", nil)
	p.riga(t, altro, 1, "Riga di un altro evento", 100, 22, "pos", nil, nil, "2026-10-01T08:10:00.000000Z")
	seconda := p.riga(t, ev, 3, "Cinturino <pelle> & fibbia", 1220, 22, "pos", "Cliente Inventato", nil, "2026-11-20T16:05:00.000000Z")
	prima := p.riga(t, ev, 2, "Batteria inventata", 3550, 10, "non_riscosso", nil, nil, "2026-11-20T15:10:00.000000Z")
	storno := p.riga(t, ev, 4, "STORNO Batteria inventata", -3550, 10, "non_riscosso", nil, prima, "2026-11-20T17:00:00.000000Z")
	righe := `<ul id="emergency-entries" class="emergenza-righe">
<li id="emergency-entry-` + sid(prima) + `" class="riquadro emergenza-riga">
<div class="emergenza-riga-testa"><span id="emergency-entry-` + sid(prima) + `-number" class="forte">#2</span> <span id="emergency-entry-` + sid(prima) + `-time" class="sotto-in-linea">16:10</span> <span id="emergency-entry-` + sid(prima) + `-amount" class="emergenza-importo">35,50 €</span></div>
<p id="emergency-entry-` + sid(prima) + `-description">Batteria inventata</p>
<div class="emergenza-riga-dati"><span id="emergency-entry-` + sid(prima) + `-payment">💶 Non riscosso</span> <span id="emergency-entry-` + sid(prima) + `-vat">IVA 10% · 3,23 €</span></div>
` + azioniRicevuta(ev, prima) + `</li>
<li id="emergency-entry-` + sid(seconda) + `" class="riquadro emergenza-riga">
<div class="emergenza-riga-testa"><span id="emergency-entry-` + sid(seconda) + `-number" class="forte">#3</span> <span id="emergency-entry-` + sid(seconda) + `-time" class="sotto-in-linea">17:05</span> <span id="emergency-entry-` + sid(seconda) + `-amount" class="emergenza-importo">12,20 €</span></div>
<p id="emergency-entry-` + sid(seconda) + `-description">Cinturino &lt;pelle&gt; &amp; fibbia</p>
<div class="emergenza-riga-dati"><span id="emergency-entry-` + sid(seconda) + `-customer">👤 Cliente Inventato</span> <span id="emergency-entry-` + sid(seconda) + `-payment">💶 POS</span> <span id="emergency-entry-` + sid(seconda) + `-vat">IVA 22% · 2,20 €</span></div>
` + azioniRicevuta(ev, seconda) + `</li>
<li id="emergency-entry-` + sid(storno) + `" class="riquadro emergenza-riga emergency-reversal">
<div class="emergenza-riga-testa"><span id="emergency-entry-` + sid(storno) + `-number" class="forte">#4</span> <span class="emergency-reversal-tag">STORNO</span> <span id="emergency-entry-` + sid(storno) + `-time" class="sotto-in-linea">18:00</span> <span id="emergency-entry-` + sid(storno) + `-amount" class="emergenza-importo">-35,50 €</span></div>
<p id="emergency-entry-` + sid(storno) + `-description">STORNO Batteria inventata</p>
<div class="emergenza-riga-dati"><span id="emergency-entry-` + sid(storno) + `-payment">💶 Non riscosso</span> <span id="emergency-entry-` + sid(storno) + `-vat">IVA 10% · -3,23 €</span></div>
` + azioniRicevuta(ev, storno) + `</li>
</ul>
<div class="emergenza-totali"><strong id="emergency-count">3 righe</strong> <strong id="emergency-total">Totale: 12,20 €</strong></div>
` + sezioneDocumentiVeri(sid(ev)) + `</main>`
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		r := b.vai("GET", "/emergenza/"+sid(ev), nil, nil)
		if r.codice != 200 {
			t.Fatalf("%s: %d", nome, r.codice)
		}
		contiene(t, nome, r.corpo, "<title>Registro d&#39;Emergenza · Laboratorio</title>",
			`<main class="gs-page">
<nav class="gs-back-bar" aria-label="Ritorno"><a id="emergency-back" href="/emergenza" class="gs-back-btn">← Indietro</a></nav>
<header id="emergency-event-header">
<h1>🚨 Evento #`+sid(ev)+`</h1>
<p class="sotto"><strong>Inizio:</strong> 20/11/2026 16:00 · <span id="emergency-event-state">Fine: 21/11/2026 08:30</span><br><strong>Motivo:</strong> Blackout di prova<span> · <strong>Matricola:</strong> M-9</span></p>
</header>
<h2>Righe registrate</h2>
`+righe)
		nonContiene(t, nome, r.corpo, "Riga di un altro evento", "<form id=\"emergency",
			"Storna", `id="emergency-banner"`, "Aggiungi riga")
	}
	// Con le rotte dei documenti: i pulsanti della ricevuta su ogni riga (anche a evento chiuso, D-176) e la sezione.
	p = facciaConEmergenza(t, rotteDocumentiEmergenza)
	ev = p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Blackout di prova", nil)
	x := p.riga(t, ev, 1, "Batteria", 500, 22, "contanti", nil, nil, "2026-11-20T15:10:00.000000Z")
	e, rr := sid(ev), sid(x)
	r := titolareDentro(t, p.h).vai("GET", "/emergenza/"+e, nil, nil)
	contiene(t, "con i documenti", r.corpo, `<div class="emergenza-riga-azioni"><a id="emergency-entry-`+rr+`-receipt" href="/emergenza/`+e+`/riga/`+rr+`/ricevuta.pdf" target="_blank" class="pulsante-contorno">📄 Ricevuta</a> <a id="emergency-entry-`+rr+`-share" href="/emergenza/`+e+`/riga/`+rr+`/ricevuta.pdf?download=1" data-share-pdf="/emergenza/`+e+`/riga/`+rr+`/ricevuta.pdf" class="pulsante-contorno">📲 Condividi / Stampa</a></div>`,
		`<div class="emergenza-totali"><strong id="emergency-count">1 righe</strong> <strong id="emergency-total">Totale: 5,00 €</strong></div>
<section id="emergency-documents" class="riquadro">
<h2>📦 Documenti dell'evento</h2>
<div class="emergenza-documenti"><a id="emergency-package" href="/emergenza/`+e+`/pacchetto.pdf?download=1" class="pulsante emergenza-pulsante">📦 Pacchetto completo (firma)</a> <a id="emergency-package-share" href="/emergenza/`+e+`/pacchetto.pdf?download=1" data-share-pdf="/emergenza/`+e+`/pacchetto.pdf" class="pulsante-contorno">📲 Pacchetto: Condividi / Stampa</a> <a id="emergency-summary" href="/emergenza/`+e+`/cumulativo.pdf" target="_blank" class="pulsante-contorno">📋 Riepilogo</a> <a id="emergency-summary-share" href="/emergenza/`+e+`/cumulativo.pdf?download=1" data-share-pdf="/emergenza/`+e+`/cumulativo.pdf" class="pulsante-contorno">📲 Riepilogo: Condividi / Stampa</a> <a id="emergency-csv" href="/emergenza/`+e+`/export.csv" class="pulsante-contorno">⬇ Solo CSV</a></div>
<p class="sotto">Il pacchetto è un PDF con il CSV allegato: scaricalo, firmalo (firma digitale + marca temporale) e trasmettilo. Il CSV da solo serve per caricare i corrispettivi sul portale AdE.</p>
</section>
</main>`)
}

// inventario: EME-04
// Un evento aperto senza righe: «APERTO», niente matricola, «📭 Nessuna riga registrata.» con le tre modalità e poi la
// sezione «➕ Aggiungi riga» (slice 182); niente conteggio né totale; il banner porta proprio a questo evento.
func TestEmergenzaDettaglioSenzaRighe(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-12-02T08:30:00.000000Z", nil, "Billy non disponibile", nil)
	r := dipendenteDentro(t, p.h).vai("GET", "/emergenza/"+sid(ev), nil, nil)
	contiene(t, "vuoto", r.corpo, bannerAtteso+sid(ev)+`"`,
		`<p class="sotto"><strong>Inizio:</strong> 02/12/2026 09:30 · <span id="emergency-event-state">APERTO</span><br><strong>Motivo:</strong> Billy non disponibile</p>
</header>
<h2>Righe registrate</h2>
<div id="emergency-entries-empty" class="riquadro emergenza-vuoto">
<p class="emergenza-vuoto-icona">📭</p>
<p><strong>Nessuna riga registrata.</strong></p>
<p class="sotto">Quando arriva un cliente, registra qui l'incasso scegliendo una delle tre modalità: <em>📷 QR busta</em> se è una riparazione già nel sistema · <em>🔎 Ricerca</em> se non hai il QR a portata · <em>✏ Vendita libera</em> per cinturini, batterie e altro.</p>
</div>
`+sezioneDocumentiVeri(sid(ev))+sezioneRigaAttesa(sid(ev)))
	nonContiene(t, "vuoto", r.corpo, "Matricola", `id="emergency-count"`, `id="emergency-total"`, `id="emergency-entries"`)
}

// inventario: EME-04
// Un id che non è un intero positivo (Id.positive/1: zero, negativi, decimali, testo) o oltre i 64 bit (D-56), o un
// evento che non c'è: «Evento d'emergenza non trovato.» una volta sull'indice; «+N» e «007» sono id (scelta tecnica 12).
func TestEmergenzaEventoNonTrovato(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	if ev != 1 {
		t.Fatalf("primo evento %d", ev)
	}
	for nome, b := range map[string]*browser{"titolare": titolareDentro(t, p.h), "dipendente": dipendenteDentro(t, p.h)} {
		for _, id := range []string{"999", "abc", "0", "-1", "1.5", "%201", "99999999999999999999", "9223372036854775808"} {
			r := b.vai("GET", "/emergenza/"+id, nil, nil)
			if !redirectA(r, "/emergenza") {
				t.Errorf("%s %s: %d %q", nome, id, r.codice, r.location)
				continue
			}
			r = b.vai("GET", "/emergenza", nil, nil)
			contiene(t, nome+" "+id, r.corpo, `<div role="alert" class="flash flash-errore">Evento d&#39;emergenza non trovato.</div>`)
			r = b.vai("GET", "/emergenza", nil, nil)
			nonContiene(t, nome+" "+id+" dopo", r.corpo, "non trovato")
		}
		for _, id := range []string{"%2B1", "001"} {
			r := b.vai("GET", "/emergenza/"+id, nil, nil)
			contiene(t, nome+" "+id, r.corpo, "<h1>🚨 Evento #1</h1>")
		}
	}
}

// inventario: EME-21
// Il banner su ogni pagina interna con un evento aperto, per titolare e dipendente, con il link all'evento corrente
// (l'aperto con l'id più alto); una lettura dell'evento corrente per pagina; senza un evento aperto (anche con eventi
// chiusi) nessun banner. Il banner sta sopra la barra, come nel layout radice dello standalone.
func TestBannerEmergenzaSullePagineInterne(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	p.evento(t, "2026-10-01T08:00:00.000000Z", "2026-10-01T10:15:00.000000Z", "Chiuso", nil)
	busta := bustaScheda(t, p.d, p.o, nil)
	if _, err := p.b.CambiaStato(context.Background(), busta, "pronta", audit.Contesto{Attore: "titolare@esempio.it"}); err != nil {
		t.Fatal(err)
	}
	titolare, dipendente := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	// La pagina della firma non ha il banner (D-183, slice 189; lo standalone sì): la prova è sotto, con le stesse
	// condizioni.
	pagine := map[*browser][]string{
		titolare: {"/", "/nuova", "/sales", "/handovers", "/handovers/history", "/emergenza", "/emergenza/1", "/settings/utenti", "/audit",
			"/labels", "/cestino", "/repairs/" + sid(busta)},
		dipendente: {"/", "/sales", "/ready-lots", "/settings/anagrafiche", "/emergenza/1"},
	}
	firma := "/repairs/" + sid(busta) + "/firma"
	senzaBanner := func() {
		t.Helper()
		for _, b := range []*browser{titolare, dipendente} {
			p.reg.letture = 0
			r := b.vai("GET", firma, nil, nil)
			if r.codice != 200 || p.reg.letture != 0 {
				t.Errorf("firma: %d, %d letture dell'evento corrente", r.codice, p.reg.letture)
			}
			nonContiene(t, "firma (D-183)", r.corpo, `id="emergency-banner"`, "Registro d'Emergenza ATTIVO")
			contiene(t, "firma (D-183)", r.corpo, `id="signature-pad"`)
		}
	}
	controlla := func(conBanner bool, id int64) {
		t.Helper()
		for b, pp := range pagine {
			for _, percorso := range pp {
				p.reg.letture = 0
				r := b.vai("GET", percorso, nil, nil)
				if r.codice != 200 {
					t.Errorf("%s: %d", percorso, r.codice)
					continue
				}
				if p.reg.letture != 1 {
					t.Errorf("%s: %d letture dell'evento corrente", percorso, p.reg.letture)
				}
				if !conBanner {
					nonContiene(t, percorso, r.corpo, `id="emergency-banner"`, "Registro d'Emergenza ATTIVO")
					continue
				}
				contiene(t, percorso, r.corpo, "<body>\n"+bannerAtteso+sid(id)+`" class="banner-emergenza-link">Apri registro →</a>`+"\n</div>\n<header class=\"navbar")
				if n := strings.Count(r.corpo, `id="emergency-banner"`); n != 1 {
					t.Errorf("%s: %d banner", percorso, n)
				}
			}
		}
	}
	controlla(false, 0)
	senzaBanner()
	aperto := p.evento(t, "2026-12-02T08:30:00.000000Z", nil, "Aperto", nil)
	controlla(true, aperto)
	senzaBanner()
	eseguiSQL(t, p.d, `UPDATE eventi_emergenza SET chiuso_il = '2026-12-02T09:30:00.000000Z' WHERE id = ?`, aperto)
	controlla(false, 0)
}

// inventario: EME-21
// Mai il banner (e mai la lettura) fuori dalle pagine interne con il guscio: login, reset, invito, configurazione,
// l'anteprima del cliente, PDF, CSV, foto, JSON, manifest, worker, asset, salute; e nessuna pagina della faccia
// pubblica (/r/, /w/, /g/, /stato/, /lotto/, /artigiano/, /m/, /privacy), anche con un evento aperto.
func TestBannerEmergenzaMaiFuoriDalleaPagineInterne(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	p.evento(t, "2026-12-02T08:30:00.000000Z", nil, "Aperto", nil)
	fuori := nuovoBrowser(t, p.h)
	for _, percorso := range []string{"/login", "/reset-request", "/reset/token-inventato", "/invito/token-inventato",
		"/configura/codice-inventato", "/healthz", "/manifest.webmanifest", "/sw.js", "/branding/icon-192.png"} {
		p.reg.letture = 0
		r := fuori.vai("GET", percorso, nil, nil)
		if p.reg.letture != 0 || strings.Contains(r.corpo, "emergency-banner") {
			t.Errorf("fuori %s: %d letture, banner %v", percorso, p.reg.letture, strings.Contains(r.corpo, "emergency-banner"))
		}
	}
	// PDF, foto, firma e anteprima di una busta vera: rispondono 200, senza banner e senza lettura.
	busta, foto := p.bustaFirmata(t)
	id := sid(busta)
	dentro := titolareDentro(t, p.h)
	for _, percorso := range []string{"/repairs/" + id + "/anteprima-cliente", "/repairs/" + id + "/receipt.pdf", "/repairs/" + id + "/label.pdf",
		"/repairs/" + id + "/scheda.pdf", "/repairs/report.pdf?ids=" + id, "/repairs/" + id + "/firma.png",
		"/repairs/" + id + "/photos/" + sid(foto)} {
		p.reg.letture = 0
		r := dentro.vai("GET", percorso, nil, nil)
		if r.codice != 200 || p.reg.letture != 0 || strings.Contains(r.corpo, "emergency-banner") {
			t.Errorf("dentro %s (%d %s): %d letture, banner %v", percorso, r.codice, r.h.Get("Content-Type"), p.reg.letture,
				strings.Contains(r.corpo, "emergency-banner"))
		}
	}
	// Le altre risposte senza pagina (JSON, rifiuti, una vendita che non c'è, il CSV del registro che il Go non ha
	// ancora): nessuna lettura.
	for _, percorso := range []string{"/audit/export.csv", "/cerca?q=1", "/sales/1/photos/1", "/handovers/1/labels.pdf", "/export.zip", "/labels.pdf"} {
		p.reg.letture = 0
		r := dentro.vai("GET", percorso, nil, nil)
		if strings.Contains(r.h.Get("Content-Type"), "text/html") && r.codice == 200 {
			continue // una pagina ridisegnata con il guscio (/labels.pdf senza fogli): lì il banner è giusto
		}
		if p.reg.letture != 0 || strings.Contains(r.corpo, "emergency-banner") {
			t.Errorf("dentro %s (%d): %d letture, banner %v", percorso, r.codice, p.reg.letture, strings.Contains(r.corpo, "emergency-banner"))
		}
	}
	pubblico := nuovoBrowser(t, p.pub)
	for _, percorso := range []string{"/r/token-inventato", "/w/token-inventato", "/g/1?t=x&exp=1", "/stato/1/26", "/lotto/token-inventato",
		"/artigiano/1", "/m/codice", "/privacy", "/healthz"} {
		p.reg.letture = 0
		r := pubblico.vai("GET", percorso, nil, nil)
		if p.reg.letture != 0 || strings.Contains(r.corpo, "emergency-banner") {
			t.Errorf("pubblica %s (%d): %d letture, banner %v", percorso, r.codice, p.reg.letture, strings.Contains(r.corpo, "emergency-banner"))
		}
	}
}

// inventario: EME-21, EME-01
// Un registro che non si legge: le pagine interne rispondono con l'errore (current_event/0 solleva nel pipeline dello
// standalone), mai una pagina senza banner che direbbe «registro chiuso» per sbaglio. Le due pagine del backup no
// (voce 41 di domande-aperte, slice 189): servono proprio a rimettere a posto i dati.
func TestEmergenzaRegistroGuasto(t *testing.T) {
	p := facciaConEmergenzaE(t, nil, true)
	p.evento(t, "2026-12-02T08:30:00.000000Z", nil, "Aperto", nil)
	b := titolareDentro(t, p.h)
	p.reg.guasto = true
	for _, percorso := range []string{"/", "/sales", "/emergenza", "/emergenza/1"} {
		if r := b.vai("GET", percorso, nil, nil); r.codice != 500 {
			t.Errorf("%s: %d", percorso, r.codice)
		}
	}
	// Voce 41 (slice 189): le pagine del backup restano aperte, senza il banner, per rimettere a posto i dati.
	for _, percorso := range []string{"/settings/backup", "/settings/backup/ripristino"} {
		r := b.vai("GET", percorso, nil, nil)
		if r.codice != 200 {
			t.Errorf("%s con il registro guasto: %d", percorso, r.codice)
		}
		nonContiene(t, percorso, r.corpo, `id="emergency-banner"`)
	}
	// Con il registro leggibile il banner c'è anche lì.
	p.reg.guasto = false
	for _, percorso := range []string{"/settings/backup", "/settings/backup/ripristino"} {
		if r := b.vai("GET", percorso, nil, nil); r.codice != 200 || !strings.Contains(r.corpo, `id="emergency-banner"`) {
			t.Errorf("%s con il registro leggibile: %d, banner %v", percorso, r.codice, strings.Contains(r.corpo, `id="emergency-banner"`))
		}
	}
}

// inventario: EME-03, EME-04
// I link dei documenti: dalla 188 le quattro rotte sono registrate davvero e ogni link va al suo documento (Pacchetto,
// CSV, Riepilogo e Ricevuta non si scambiano); lo storico ha «Pacchetto · CSV», la sezione dei documenti la frase del
// pacchetto.
func TestEmergenzaLinkDeiDocumenti(t *testing.T) {
	p := facciaConEmergenza(t, nil)
	ev := p.evento(t, "2026-11-20T15:00:00.000000Z", "2026-11-21T07:30:00.000000Z", "Prova", nil)
	riga := p.riga(t, ev, 1, "Batteria", 500, 22, "contanti", nil, nil, "2026-11-20T15:10:00.000000Z")
	e, r := "/emergenza/"+sid(ev), sid(riga)
	b := dipendenteDentro(t, p.h)
	contiene(t, "storico", b.vai("GET", "/emergenza", nil, nil).corpo,
		`<p class="emergenza-link"><a href="`+e+`/pacchetto.pdf?download=1">Pacchetto</a> · <a href="`+e+`/export.csv">CSV</a></p>`)
	contiene(t, "dettaglio", b.vai("GET", e, nil, nil).corpo,
		`<a id="emergency-entry-`+r+`-receipt" href="`+e+`/riga/`+r+`/ricevuta.pdf" target="_blank"`,
		`<a id="emergency-entry-`+r+`-share" href="`+e+`/riga/`+r+`/ricevuta.pdf?download=1" data-share-pdf="`+e+`/riga/`+r+`/ricevuta.pdf"`,
		sezioneDocumentiVeri(sid(ev)))
}

// documentiEmergenzaFuoriPattern sono le rotte GET /emergenza/… di un PDF o di un CSV che non sono uno dei quattro
// pattern dei documenti: le pagine non le vedrebbero (haRotta) e i link non comparirebbero.
func documentiEmergenzaFuoriPattern(rotte []rottaDichiarata) []string {
	noti := []string{patternRicevutaEmergenza, patternRiepilogoEmergenza, patternPacchettoEmergenza, patternCSVEmergenza}
	var fuori []string
	for _, r := range rotte {
		if strings.HasPrefix(r.pattern, "GET /emergenza/") && (strings.HasSuffix(r.pattern, ".pdf") || strings.HasSuffix(r.pattern, ".csv")) &&
			!slices.Contains(noti, r.pattern) {
			fuori = append(fuori, r.pattern)
		}
	}
	return fuori
}

// inventario: EME-03, EME-04
// Guardia per le slice 185–188: ogni documento del registro si registra con il suo pattern di emergenza.go, altrimenti
// le pagine non ne mostrano il link. Un pattern con un altro nome del segnaposto è un errore.
func TestEmergenzaDocumentiConIPatternDellePagine(t *testing.T) {
	_, f, err := costruisciInterna(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if fuori := documentiEmergenzaFuoriPattern(f.rotte); len(fuori) > 0 {
		t.Errorf("documenti del registro registrati con un pattern che le pagine non conoscono: %v", fuori)
	}
	_, f, err = costruisciInterna(dipendenzeProva(&sondaFinta{pronto: true}, nessunRegistro, &utentiFinti{attivo: true}),
		func(f *facciaWeb, mux *http.ServeMux) {
			f.rotta(mux, "GET /emergenza/{event_id}/registro.pdf", personale, func(http.ResponseWriter, *http.Request) {})
		})
	if err != nil {
		t.Fatal(err)
	}
	if fuori := documentiEmergenzaFuoriPattern(f.rotte); !slices.Equal(fuori, []string{"GET /emergenza/{event_id}/registro.pdf"}) {
		t.Errorf("la guardia non vede un pattern diverso: %v", fuori)
	}
}

// inventario: EME-04
// Il controllo della 189 (piano T4.14): ogni riga EME- della tabella dei permessi ha la sua rotta, tranne storno ed
// eliminazione, che arrivano con la slice 184 (rinviata dal coordinatore l'11/12/2026). Chi porta la 184 toglie le due
// voci da qui; chi aggiunge una riga EME- senza rotta fa cadere il test.
func TestEmergenzaPermessiConLaRotta(t *testing.T) {
	var senza []string
	for _, r := range tabellaPermessi {
		if strings.HasPrefix(r.voce, "EME-") && r.goRotta == "" {
			senza = append(senza, r.voce)
		}
	}
	if !slices.Equal(senza, []string{"EME-12", "EME-13"}) {
		t.Errorf("righe EME- senza rotta: %v (attese solo EME-12 ed EME-13 della 184)", senza)
	}
}
