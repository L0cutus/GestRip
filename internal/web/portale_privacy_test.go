package web

import (
	"encoding/base64"
	"html"
	"image/color"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/boombuler/barcode/qr"

	"github.com/L0cutus/gestrip/internal/buste"
)

// Il portale ritirato delle oreficerie /m/ (CLI-53) e l'informativa /privacy (CLI-54) sulla faccia
// pubblica, come retired_portal_controller_test.exs e privacy_controller_test.exs dello standalone
// (go-baseline).

// profiloCompleto riscrive il profilo del negozio di prova con tutti i campi dell'intestazione.
func profiloCompleto(t *testing.T, p *provaAnteprima) {
	t.Helper()
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET nome = 'Bottega di Prova', ragione_sociale = 'Bottega Inventata S.r.l.',
		partita_iva = '01234567890', indirizzo = 'Via Finta 1', citta = 'Paese Finto', telefono = '0423 000111',
		email = 'info@bottega.example'`)
}

// inventario: CLI-53
// Ogni indirizzo /m/<codice>/… è il 410 «Portale non più attivo» con il nome e il telefono del
// negozio, le intestazioni delle pagine e nient'altro; il codice non si legge e non va nel registro.
func TestPortaleRitirato(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	profiloCompleto(t, p)
	b := nuovoBrowser(t, p.pubblica)
	for _, q := range []string{"/m/abc123", "/m/abc123/r/12", "/m/abc123/pair", "/m/abc123/r/12/foto/x.jpg", "/m/codice%2Fstrano/x"} {
		r := b.vai("GET", q, nil, nil)
		if r.codice != http.StatusGone {
			t.Fatalf("%s: %d", q, r.codice)
		}
		contiene(t, q, r.corpo, `<article id="retired-portal" class="ritirato-scheda">`, "<h1>Bottega di Prova</h1>",
			"<p>Il portale non è più attivo.</p>",
			"Per sapere a che punto sono le vostre buste chiedete al negozio: vi manderà il link\naggiornato quando sono pronte.",
			`<p id="retired-portal-phone">`, `Telefono: <a href="tel:0423 000111">0423 000111</a>`,
			"<title>Portale non più attivo · Laboratorio</title>")
		nonContiene(t, q, r.corpo, "abc123", "info@bottega.example", "Via Finta", `rel="manifest"`)
		for k, v := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Cache-Control": cacheBase,
			"Content-Security-Policy": cspPagine, "Referrer-Policy": "strict-origin-when-cross-origin",
			"X-Content-Type-Options": "nosniff"} {
			if g := r.h.Get(k); g != v {
				t.Errorf("%s: %s = %q", q, k, g)
			}
		}
	}
	// La faccia interna non ha il portale.
	if r := nuovoBrowser(t, p.interna).vai("GET", "/m/abc123", nil, nil); r.codice != http.StatusNotFound {
		t.Errorf("interna: %d", r.codice)
	}
}

// inventario: CLI-53
// Il telefono si mostra se il profilo ne ha uno scritto, anche vuoto: profile && profile.phone dello
// standalone, dove una stringa vuota è vera.
func TestPortaleRitiratoTelefonoVuoto(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET telefono = ''`)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/m/abc123", nil, nil)
	contiene(t, "telefono vuoto", r.corpo, `<p id="retired-portal-phone">`, `Telefono: <a href="tel:"></a>`)
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET telefono = NULL`)
	r = nuovoBrowser(t, p.pubblica).vai("GET", "/m/abc123", nil, nil)
	nonContiene(t, "telefono NULL", r.corpo, "retired-portal-phone")
}

// inventario: CLI-53
// Senza profilo del negozio la pagina c'è lo stesso, con «Negozio» e senza telefono.
func TestPortaleRitiratoSenzaProfilo(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	eseguiSQL(t, p.d, `DELETE FROM profilo_negozio`)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/m/abc123", nil, nil)
	if r.codice != http.StatusGone {
		t.Fatalf("%d", r.codice)
	}
	contiene(t, "senza profilo", r.corpo, "<h1>Negozio</h1>", "Il portale non è più attivo.")
	nonContiene(t, "senza profilo", r.corpo, "retired-portal-phone", "Telefono:")
}

// swPortale è @service_worker di RetiredPortalController, byte per byte.
const swPortale = `self.addEventListener("install", () => self.skipWaiting());
self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((key) => key.startsWith("portale-")).map((key) => caches.delete(key))))
      .then(() => self.registration.unregister())
  );
});
`

// inventario: CLI-53
// Il worker del portale installato: svuota le cache portale-* e si toglie; fuori dal pipeline delle
// pagine (niente sessione, niente intestazioni delle pagine), text/javascript e no-cache. Il codice
// del percorso non va nel registro.
func TestPortaleRitiratoServiceWorker(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/m/abc123/sw.js", nil, nil)
	if r.codice != 200 || r.corpo != swPortale {
		t.Fatalf("%d %q", r.codice, r.corpo)
	}
	if r.h.Get("Content-Type") != "text/javascript; charset=utf-8" || r.h.Get("Cache-Control") != "no-cache" {
		t.Errorf("tipo %q, cache %q", r.h.Get("Content-Type"), r.h.Get("Cache-Control"))
	}
	for _, k := range []string{"Set-Cookie", "Content-Security-Policy", "Referrer-Policy"} {
		if g := r.h.Values(k); len(g) != 0 {
			t.Errorf("%s: %q", k, g)
		}
	}
	if g := r.h.Values("X-Content-Type-Options"); len(g) != 1 || g[0] != "nosniff" { // su ogni risposta dalla slice 200
		t.Errorf("nosniff: %q", g)
	}
}

// inventario: CLI-53
// Il codice nel percorso non finisce nel registro, e le pagine /m/ non contano nel limite ai
// tentativi (PublicAttempts.family/1 non le ha): dopo 40 visite il link buono si apre.
func TestPortaleRitiratoRegistroELimite(t *testing.T) {
	p := paginaClienteProva(t)
	c := p.busta(t, nil)
	b := nuovoBrowser(t, p.h)
	b.ip = "203.0.113.50"
	for i := range 40 {
		r := b.vai("GET", "/m/codicesegretoportale"+strconv.Itoa(i)+"/r/1", nil, nil)
		if r.codice != http.StatusGone {
			t.Fatalf("%d", r.codice)
		}
	}
	if r := b.vai("GET", "/m/codicesegretoportale/sw.js", nil, nil); r.codice != 200 {
		t.Fatalf("sw.js %d", r.codice)
	}
	if r := b.vai("GET", "/r/"+c.Token, nil, nil); r.codice != 200 {
		t.Errorf("link buono dopo /m/: %d", r.codice)
	}
	if strings.Contains(p.reg.String(), "codicesegretoportale") {
		t.Error("il codice del portale nel registro")
	}
	contiene(t, "registro", p.reg.String(), `rotta="GET /m/{codice}/{resto...}"`, `rotta="GET /m/{codice}/sw.js"`)
}

// profiloEImpostazioni è il profilo pieno con giorni del cestino e mesi delle foto diversi dalle basi (30, 12, 24),
// così il test vede che i numeri vengono dalle impostazioni.
func profiloEImpostazioni(t *testing.T, p *provaAnteprima) {
	t.Helper()
	profiloCompleto(t, p)
	eseguiSQL(t, p.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('trash.retention_days', '45', ?),
		('photo_retention.compress_after_months', '6', ?), ('photo_retention.delete_after_months', '18', ?)`,
		istanteHome, istanteHome, istanteHome)
}

// testoLetto è il testo dell'elemento con quell'id come lo legge chi guarda la pagina: tag di blocco come spazio, tag
// in linea (b, i, a, span) come niente, entità decodificate, spazi compattati.
func testoLetto(corpo, id string) string {
	s := reTagInLinea.ReplaceAllString(sezione(corpo, id), "")
	return strings.Join(strings.Fields(html.UnescapeString(reTag.ReplaceAllString(s, " "))), " ")
}

var reTagInLinea = regexp.MustCompile(`</?(?:b|i|a|span)\b[^>]*>`)

// testoPrivacyPieno sono le sezioni 1-8 della bozza approvata (sha256 776f1058af94…, slice 176, D-235) con le quattro
// frasi della C-94 e le due della C-133 (D-273), senza i riquadri di OTTO, WhatsApp Cloud API, la nota sul nome intero e «Come leggerla»; le
// graffe riempite da profiloEImpostazioni. Gli apostrofi persi nella bozza («l indirizzo») sono rimessi.
const testoPrivacyPieno = "1. " +
	"Chi tratta i tuoi dati Il titolare del trattamento è Bottega Inventata S.r.l., Via Finta 1, Paese Finto, P.IVA 01234567890. " +
	"Per qualunque domanda sui tuoi dati puoi scriverci a info@bottega.example o chiamarci al 0423 000111. " +
	"2. Dove stanno i dati Il programma che usiamo per riparazioni e vendite (GestRip) " +
	"funziona su un computer che sta nel nostro negozio, con il disco cifrato. " +
	"Non usiamo un servizio esterno che conservi i tuoi dati al posto nostro. " +
	"Le pagine che apri dal link o dal QR della ricevuta arrivano su internet attraverso Tailscale, un servizio di collegamento sicuro. " +
	"Le pagine viaggiano cifrate fino al computer del negozio e Tailscale non può leggerne il contenuto; " +
	"vede solo dati tecnici di collegamento, come l'indirizzo IP. " +
	"Tailscale (società nordamericana, con rappresentante nell'Unione europea) " +
	"agisce come nostro responsabile del trattamento in base a un accordo che prevede le clausole contrattuali standard approvate dalla Commissione europea per i trasferimenti fuori dall'Unione. " +
	"Ogni notte facciamo una copia di sicurezza cifrata su una chiavetta che resta in negozio, e una copia dello stesso file, già cifrato prima di partire, su uno spazio di archiviazione in Germania (Hetzner Online GmbH). " +
	"Chi custodisce la copia non può leggerla. Teniamo 7 copie giornaliere e 4 settimanali: " +
	"un dato cancellato sparisce anche dalle copie in circa 5 settimane." +
	" Se torniamo a una versione precedente del programma, alcune copie possono restare più a lungo, di solito 3 o 4 mesi. 3. " +
	"Quali dati trattiamo e perché Riparazioni e acquisto di oro usato. Nome e telefono; " +
	"descrizione dell'oggetto; note per te, note interne e note per l'artigiano; preventivo e prezzo; " +
	"date e stato del lavoro; l'eventuale motivo per cui rifiuti il preventivo; " +
	"le foto dell'oggetto (al salvataggio togliamo la posizione e i dati della fotocamera); " +
	"la firma alla consegna, con la data e, se ritira un'altra persona, il suo nome; " +
	"i messaggi che ci scambiamo sulla tua pagina, su Telegram o su WhatsApp. " +
	"Servono a fare il lavoro, a tenerti informato e a provare che l'oggetto ti è stato riconsegnato. " +
	"Vendite con garanzia. Nome, indirizzo, email, telefono e codice fiscale dell'acquirente; " +
	"canale di vendita; numero di serie e foto dell'oggetto. " +
	"Servono a emettere il certificato di garanzia (non è un documento fiscale) " +
	"e a gestire eventuali interventi in garanzia. La tua pagina. " +
	"Dal link o dal QR della ricevuta vedi lo stato del lavoro, le date, la descrizione, le note per te, il preventivo, il prezzo, le foto che abbiamo scelto di mostrarti e i messaggi. " +
	"La pagina non mostra mai il tuo nome né il tuo telefono. " +
	"Da lì puoi accettare o rifiutare il preventivo, scriverci e attivare o disattivare gli avvisi. " +
	"La pagina della garanzia. " +
	"Chi ha il QR del certificato vede l'oggetto, il numero di serie, le foto e il nome dell'acquirente in forma abbreviata (nome e iniziale del cognome). " +
	"Non vede prezzo, indirizzo, email né telefono. Artigiani e laboratori esterni. " +
	"Se il lavoro va a un artigiano, gli mandiamo un link con le foto che servono e la descrizione del lavoro, con le note scritte per te. " +
	"Non riceve il tuo nome, il telefono, l'email né la firma. Promemoria interni. " +
	"Alcuni promemoria per il personale (lavori in ritardo, riepilogo del mattino) " +
	"contengono il tuo nome e la descrizione del lavoro e arrivano solo alla chat o alla casella email del negozio. " +
	"Dettatura delle schede. A volte compiliamo la scheda a voce. " +
	"Il riconoscimento della voce avviene sul computer del negozio, senza servizi esterni, e l'audio non viene conservato. " +
	"Se scegliamo di raccogliere i testi dettati per migliorare il riconoscimento, li teniamo al massimo 12 mesi e, quando li esportiamo, nome, cognome e telefono vengono sostituiti da nomi di fantasia. " +
	"Puoi chiederci di escludere i tuoi: li cancelliamo. Registro di emergenza. " +
	"Se la cassa non funziona, annotiamo gli incassi su un registro di emergenza che può contenere il tuo nome. " +
	"Lo teniamo per gli obblighi fiscali, anche se la scheda della riparazione viene cancellata. " +
	"Registro delle attività. Il programma annota chi ha fatto cosa e quando. " +
	"Per le azioni che fai dalle pagine pubbliche (risposta al preventivo, messaggi, attivazione degli avvisi, foto e garanzie viste, tentativi bloccati) " +
	"annota anche l'indirizzo IP. Aprire la tua pagina senza foto non lascia traccia; " +
	"quando si vedono le foto o la pagina della garanzia annotiamo che sono state viste e da quale indirizzo IP. " +
	"Serve alla sicurezza e a ricostruire cosa è successo in caso di contestazione. 4. " +
	"Come ti avvisiamo WhatsApp. " +
	"Per avvisarti, il personale apre WhatsApp sul telefono del negozio con il tuo numero e il messaggio già scritto, e lo invia. " +
	"I messaggi passano da WhatsApp, del gruppo Meta, secondo la sua informativa. Email. " +
	"Solo se la chiedi dalla tua pagina e la confermi con il link che ti mandiamo (valido 48 ore). " +
	"Ricevi un solo avviso, quando il lavoro è pronto, con il link per disattivarla. Telegram. " +
	"Solo se ti iscrivi dalla tua pagina e confermi nel nostro bot. " +
	"Ricevi i cambi di stato e i nostri messaggi e puoi rispondere. " +
	"Con /stop smetti, con /privacy ricevi il link a questa informativa. " +
	"I messaggi passano da Telegram Messenger Inc., che li tratta come titolare autonomo secondo la propria informativa: " +
	"per chi si è iscritto a Telegram dall'Unione europea i dati stanno in data center nei Paesi Bassi, e il rappresentante nell'Unione è EDPO (Bruxelles). " +
	"Noi trattiamo solo quello che il bot riceve per avvisarti sulla riparazione. " +
	"Non mandiamo SMS e non usiamo questi canali per pubblicità. " +
	"Le email partono dalla casella di posta del negozio, attraverso il suo fornitore di posta. 5. " +
	"Su quale base Contratto (art. 6.1.b): " +
	"riparazione, vendita, preventivo, avvisi sul lavoro via WhatsApp dal telefono del negozio, pagina del cliente, link all'artigiano. " +
	"Consenso (art. 6.1.a): avvisi via email e Telegram, raccolta dei testi dettati. " +
	"Puoi ritirarlo quando vuoi, senza conseguenze sul lavoro. Legittimo interesse (art. 6.1.f): " +
	"firma alla consegna, foto dell'oggetto, registro delle attività, cioè poter provare cosa abbiamo ricevuto e riconsegnato e tenere sicuro il sistema. " +
	"Obbligo di legge (art. 6.1.c): registro di emergenza e documenti fiscali. 6. " +
	"Per quanto tempo Schede delle riparazioni, clienti, messaggi e vendite: finché non le eliminiamo. " +
	"Le eliminazioni restano recuperabili per 45 giorni; " +
	"dopo, il negozio le elimina definitivamente e i dati spariscono anche dalle copie di sicurezza di solito in circa 5 settimane. " +
	"Foto dei lavori chiusi: ridotte dopo 6 mesi, cancellate dopo 18 mesi. " +
	"Firme di consegna, documenti e foto delle vendite: conservati come prova, finché la scheda esiste. " +
	"Link della tua pagina: 90 giorni; " +
	"se ti mandiamo un avviso dopo la scadenza, ricevi un link nuovo, valido altri 90 giorni. " +
	"Link per l'artigiano: 90 giorni. Pagina della garanzia: fino a 24 mesi dopo la fine della garanzia. " +
	"Iscrizioni a Telegram disattivate: cancellate dopo 90 giorni. Testi dettati raccolti: " +
	"al massimo 12 mesi, o subito dopo l'esportazione. Registro delle attività: 5 anni. " +
	"Se disattivi l'email, l'indirizzo sparisce dalla scheda ma resta nelle righe degli avvisi già inviati finché la scheda esiste. " +
	"7. " +
	"Cookie Le pagine del cliente usano solo cookie tecnici, nessuna statistica, nessuna profilazione, nessun contenuto caricato da altri siti. " +
	"Un cookie di sicurezza per i moduli dura 30 giorni. " +
	"Se la conversazione è aperta, la pagina può chiederti il permesso di mostrare notifiche del browser: " +
	"sono generate dal tuo browser, senza servizi esterni. 8. " +
	"I tuoi diritti Puoi chiederci accesso ai tuoi dati e una copia, correzione, cancellazione, limitazione; " +
	"nei casi previsti puoi opporti al trattamento e chiedere la portabilità. " +
	"Puoi ritirare i consensi in qualsiasi momento. Scrivici a info@bottega.example: " +
	"ti rispondiamo entro un mese e potremmo chiederti solo quanto serve a verificare che sei tu. " +
	"Se dobbiamo conservare qualche dato (per esempio per obblighi fiscali), ti diciamo quale e perché. " +
	"Puoi anche presentare reclamo al Garante per la protezione dei dati personali (www.garanteprivacy.it)."

// inventario: CLI-54, ADM-23
// Il testo completo con il profilo pieno, parola per parola, dal titolo alla didascalia del QR; il titolo della
// finestra con il nome del negozio; nessuna riga d'audit.
func TestPrivacyTestoCompleto(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	profiloEImpostazioni(t, p)
	audit0 := contaSQL(t, p.d, `SELECT count(*) FROM eventi_audit`)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil)
	if r.codice != 200 {
		t.Fatalf("%d", r.codice)
	}
	atteso := "Informativa sul trattamento dei dati personali dei clienti 🖨 Stampa per esporre in negozio " +
		"Ai sensi degli articoli 13 e 14 del Regolamento (UE) 2016/679 (GDPR). " + testoPrivacyPieno +
		" Ultimo aggiornamento: 2026-12-29 Inquadra per l'informativa completa online"
	if g := testoLetto(r.corpo, "informativa-print"); g != atteso {
		t.Errorf("testo diverso:\n%s\natteso:\n%s", g, atteso)
	}
	contiene(t, "privacy", r.corpo, "<title>Privacy — Bottega di Prova · Laboratorio</title>",
		"<h1>Informativa sul trattamento dei dati personali dei clienti</h1>", "<h2>1. Chi tratta i tuoi dati</h2>",
		"<h2>8. I tuoi diritti</h2>",
		`(<a href="https://www.garanteprivacy.it" target="_blank" rel="noopener">www.garanteprivacy.it</a>)`)
	if g := testoLetto(r.corpo, "privacy-titolare"); g != "Il titolare del trattamento è Bottega Inventata S.r.l., Via Finta 1, "+
		"Paese Finto, P.IVA 01234567890. Per qualunque domanda sui tuoi dati puoi scriverci a info@bottega.example o chiamarci al 0423 000111." {
		t.Errorf("titolare: %q", g)
	}
	if n := contaSQL(t, p.d, `SELECT count(*) FROM eventi_audit`); n != audit0 {
		t.Errorf("righe d'audit: %d", n-audit0)
	}
	for k, v := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Cache-Control": cacheBase,
		"Content-Security-Policy": cspPagine, "Referrer-Policy": "strict-origin-when-cross-origin"} {
		if g := r.h.Get(k); g != v {
			t.Errorf("%s = %q", k, g)
		}
	}
}

// inventario: CLI-54, ADM-23
// Senza impostazioni i numeri sono le basi del programma: 30 giorni di cestino, foto ridotte a 12 mesi e cancellate
// a 24 (buste.GiorniCestinoBase, MesiComprimiFotoBase, MesiEliminaFotoBase).
func TestPrivacyNumeriDiBase(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil)
	tempi := testoLetto(r.corpo, "privacy-tempi")
	for _, f := range []string{"Le eliminazioni restano recuperabili per 30 giorni; dopo,",
		"Foto dei lavori chiusi: ridotte dopo 12 mesi, cancellate dopo 24 mesi."} {
		if !strings.Contains(tempi, f) {
			t.Errorf("manca %q in %q", f, tempi)
		}
	}
}

// inventario: CLI-54, ADM-23
// P1 (slice 176): un campo vuoto o assente accorcia la frase, senza «P.IVA » vuota, virgole doppie o «o» spaiate;
// senza email né telefono la frase dei contatti non c'è e la sezione 8 comincia da «Ti rispondiamo»; senza profilo il
// titolare è «il negozio» (D-235) e il titolo «Privacy — Negozio».
func TestPrivacyCampiAssenti(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	leggi := func() (titolare, diritti, corpo string) {
		t.Helper()
		r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil)
		if r.codice != 200 {
			t.Fatalf("%d", r.codice)
		}
		return testoLetto(r.corpo, "privacy-titolare"), testoLetto(r.corpo, "privacy-diritti"), r.corpo
	}
	const rispondiamo = "Puoi ritirare i consensi in qualsiasi momento. Ti rispondiamo entro un mese e potremmo chiederti solo"
	const scrivici = "Puoi ritirare i consensi in qualsiasi momento. Scrivici a info@bottega.example: ti rispondiamo entro un mese"
	casi := []struct {
		nome, sql, titolare, diritti string
	}{
		{"solo il nome", `UPDATE profilo_negozio SET ragione_sociale = '', partita_iva = '', indirizzo = NULL, citta = '', telefono = '', email = NULL`,
			"Il titolare del trattamento è Bottega di Prova.", rispondiamo},
		{"senza P.IVA", `UPDATE profilo_negozio SET ragione_sociale = 'Bottega Inventata', indirizzo = 'Via Finta 1', citta = 'Paese Finto'`,
			"Il titolare del trattamento è Bottega Inventata, Via Finta 1, Paese Finto.", rispondiamo},
		{"senza indirizzo", `UPDATE profilo_negozio SET indirizzo = NULL, citta = NULL, partita_iva = '01234567890'`,
			"Il titolare del trattamento è Bottega Inventata, P.IVA 01234567890.", rispondiamo},
		{"solo la città", `UPDATE profilo_negozio SET citta = 'Paese Finto'`,
			"Il titolare del trattamento è Bottega Inventata, Paese Finto, P.IVA 01234567890.", rispondiamo},
		{"solo l'email", `UPDATE profilo_negozio SET email = 'info@bottega.example'`,
			"Il titolare del trattamento è Bottega Inventata, Paese Finto, P.IVA 01234567890. Per qualunque domanda sui tuoi dati puoi scriverci a info@bottega.example.",
			scrivici},
		{"solo il telefono", `UPDATE profilo_negozio SET email = '', telefono = '0423 000111'`,
			"Il titolare del trattamento è Bottega Inventata, Paese Finto, P.IVA 01234567890. Per qualunque domanda sui tuoi dati puoi chiamarci al 0423 000111.",
			rispondiamo},
		{"ragione sociale col punto", `UPDATE profilo_negozio SET ragione_sociale = 'Bottega Inventata S.r.l.', citta = NULL, partita_iva = NULL, telefono = NULL`,
			"Il titolare del trattamento è Bottega Inventata S.r.l.", rispondiamo},
		{"nome vuoto", `UPDATE profilo_negozio SET ragione_sociale = NULL, nome = ''`,
			"Il titolare del trattamento è il negozio.", rispondiamo},
	}
	for _, c := range casi {
		eseguiSQL(t, p.d, c.sql)
		titolare, diritti, corpo := leggi()
		if titolare != c.titolare {
			t.Errorf("%s: titolare %q, atteso %q", c.nome, titolare, c.titolare)
		}
		if !strings.Contains(diritti, c.diritti) {
			t.Errorf("%s: diritti %q", c.nome, diritti)
		}
		for _, x := range []string{"P.IVA .", "P.IVA ,", ", ,", ",,", " ,", "a .", "al .", "puoi o chiamarci", " o .", "..", "Scrivici a :", "{", "}"} {
			if strings.Contains(titolare, x) || strings.Contains(diritti, x) {
				t.Errorf("%s: c'è %q", c.nome, x)
			}
		}
		nonContiene(t, c.nome, corpo, "Identificativo fiscale", "Sede:", "Contatti per l")
	}
	eseguiSQL(t, p.d, `DELETE FROM profilo_negozio`)
	titolare, diritti, corpo := leggi()
	if titolare != "Il titolare del trattamento è il negozio." || !strings.Contains(diritti, rispondiamo) {
		t.Errorf("senza profilo: %q / %q", titolare, diritti)
	}
	contiene(t, "senza profilo", corpo, "<title>Privacy — Negozio · Laboratorio</title>")
}

// inventario: CLI-54
// Le quattro frasi della C-94 ci sono, quelle della bozza che sostituiscono no; la frase della dettatura resta com'è;
// niente WhatsApp Cloud API né riquadri di OTTO, niente nota sul nome intero né «Come leggerla»; la data è quella
// della pubblicazione; nessun pezzo del testo dello standalone.
func TestPrivacyFrasiC94(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil)
	testo := testoLetto(r.corpo, "informativa-print")
	for _, f := range []string{
		"Link della tua pagina: 90 giorni; se ti mandiamo un avviso dopo la scadenza, ricevi un link nuovo, valido altri 90 giorni.",
		"Le eliminazioni restano recuperabili per 30 giorni; dopo, il negozio le elimina definitivamente e i dati spariscono anche dalle copie di sicurezza di solito in circa 5 settimane.",
		"Aprire la tua pagina senza foto non lascia traccia; quando si vedono le foto o la pagina della garanzia annotiamo che sono state viste e da quale indirizzo IP.",
		"gli mandiamo un link con le foto che servono e la descrizione del lavoro, con le note scritte per te. Non riceve",
		"Se scegliamo di raccogliere i testi dettati per migliorare il riconoscimento, li teniamo al massimo 12 mesi e, quando li esportiamo, nome, cognome e telefono vengono sostituiti da nomi di fantasia.",
		"un dato cancellato sparisce anche dalle copie in circa 5 settimane. Se torniamo a una versione precedente del programma, alcune copie possono restare più a lungo, di solito 3 o 4 mesi. 3. Quali dati",
		"Ultimo aggiornamento: 2026-12-29",
	} {
		if !strings.Contains(testo, f) {
			t.Errorf("manca %q", f)
		}
	}
	for _, x := range []string{
		"copie di sicurezza in circa", "che ripartono a ogni nostro avviso", "poi i dati spariscono", "Aprire la pagina e basta", "le sole foto e note",
		"Cloud API", "WhatsApp Business", "WhatsApp Ireland", "Solo sul sito di OTTO", "Le nostre caselle email", "Cookie e navigazione del sito",
		"Collegamento da inserire", "oggi il programma mostra il nome intero", "Come leggerla", "Bozza", "{", "}", "2026-10-27",
		"Informativa Privacy", "Titolare del trattamento:", "Dati raccolti per la riparazione", "Whisper",
	} {
		if strings.Contains(testo, x) {
			t.Errorf("c'è %q", x)
		}
	}
	nonContiene(t, "privacy", r.corpo, `class="otto"`, `class="nota"`, "onclick", "window.print")
	contiene(t, "privacy", r.corpo, `<p id="privacy-updated">`+"\nUltimo aggiornamento: 2026-12-29\n</p>")
}

// inventario: CLI-54
// I campi del profilo sono testo: html/template li scappa, niente markup dal profilo nella pagina pubblica.
func TestPrivacyProfiloEscapato(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	eseguiSQL(t, p.d, `UPDATE profilo_negozio SET ragione_sociale = 'Bottega <b>&</b>', telefono = '<i>1</i>', email = 'a<u>@b.example'`)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil)
	contiene(t, "escaping", r.corpo, "Il titolare del trattamento è Bottega &lt;b&gt;&amp;&lt;/b&gt;.", "chiamarci al &lt;i&gt;1&lt;/i&gt;.",
		"scriverci a a&lt;u&gt;@b.example o", "Scrivici a a&lt;u&gt;@b.example:")
	nonContiene(t, "escaping", r.corpo, "<b>&</b>", "<i>1</i>", "a<u>@")
}

// inventario: CLI-54
// Le frasi della sezione 1 composte senza la pagina: ogni combinazione dei campi del profilo.
func TestFrasiTitolareEContatti(t *testing.T) {
	s := func(v string) *string { return &v }
	vuoto := s("")
	casi := []struct {
		p                  buste.ProfiloNegozio
		titolare, contatti string
	}{
		{buste.ProfiloNegozio{}, "Il titolare del trattamento è il negozio.", ""},
		{buste.ProfiloNegozio{Presente: true, Nome: "  ", RagioneSociale: s(" "), PartitaIVA: s("\t"), Indirizzo: s("  "), Citta: s(" "),
			Telefono: s(" "), Email: s("  ")}, "Il titolare del trattamento è il negozio.", ""},
		{buste.ProfiloNegozio{Presente: true, Nome: " Bottega ", Telefono: s("0423 000111 ")},
			"Il titolare del trattamento è Bottega.", "Per qualunque domanda sui tuoi dati puoi chiamarci al 0423 000111."},
		{buste.ProfiloNegozio{Presente: true, Nome: "Bottega", RagioneSociale: vuoto, PartitaIVA: vuoto, Indirizzo: vuoto, Citta: vuoto,
			Telefono: vuoto, Email: vuoto}, "Il titolare del trattamento è Bottega.", ""},
		{buste.ProfiloNegozio{Presente: true, Nome: "Bottega", RagioneSociale: s("Ditta"), PartitaIVA: s("01234567890"),
			Indirizzo: s("Via Finta 1"), Citta: s("Paese Finto"), Telefono: s("0423 000111"), Email: s("a@b.example")},
			"Il titolare del trattamento è Ditta, Via Finta 1, Paese Finto, P.IVA 01234567890.",
			"Per qualunque domanda sui tuoi dati puoi scriverci a a@b.example o chiamarci al 0423 000111."},
		{buste.ProfiloNegozio{Presente: true, Nome: "Bottega", Indirizzo: s("Via Finta 1"), Email: s("a@b.example")},
			"Il titolare del trattamento è Bottega, Via Finta 1.", "Per qualunque domanda sui tuoi dati puoi scriverci a a@b.example."},
		{buste.ProfiloNegozio{Presente: true, RagioneSociale: s("Ditta S.p.A."), Telefono: s("0423 000111")},
			"Il titolare del trattamento è Ditta S.p.A.", "Per qualunque domanda sui tuoi dati puoi chiamarci al 0423 000111."},
	}
	for i, c := range casi {
		if g := fraseTitolare(c.p); g != c.titolare {
			t.Errorf("%d: titolare %q", i, g)
		}
		if g := fraseContatti(c.p); g != c.contatti {
			t.Errorf("%d: contatti %q", i, g)
		}
	}
}

// inventario: CLI-54, ADM-23
// Pagina pubblica senza busta: niente manifest, worker, tavolozze o menu; nessun dato di una busta;
// solo sulla faccia pubblica.
func TestPrivacyPubblicaSenzaBuste(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	c := p.busta(t, nil)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil)
	nonContiene(t, "privacy", r.corpo, `rel="manifest"`, "/sw.js", "app-tema", "data-theme-picker", "navbar", "gs-fab",
		"Ada Inventata", "333 987 6543", "1/26", "0045/26", "Ridurre anello", c.Token)
	if r := nuovoBrowser(t, p.interna).vai("GET", "/privacy", nil, nil); r.codice != http.StatusNotFound {
		t.Errorf("faccia interna: %d", r.codice)
	}
}

// sezione è l'elemento con quell'id fino alla chiusura del suo tag (stesso nome, contati i livelli).
func sezione(corpo, id string) string {
	i := strings.Index(corpo, `id="`+id+`"`)
	if i < 0 {
		return ""
	}
	inizio := strings.LastIndex(corpo[:i], "<")
	nome := regexp.MustCompile(`^<([a-z0-9]+)`).FindStringSubmatch(corpo[inizio:])[1]
	re := regexp.MustCompile(`<(/?)` + nome + `\b[^>]*>`)
	livello := 0
	for _, m := range re.FindAllStringSubmatchIndex(corpo[inizio:], -1) {
		if m[3] > m[2] {
			livello--
		} else {
			livello++
		}
		if livello == 0 {
			return corpo[inizio : inizio+m[1]]
		}
	}
	return corpo[inizio:]
}

var (
	reQRPrivacy  = regexp.MustCompile(`<img src="([^"]+)" alt="QR informativa privacy" width="120" height="120">`)
	reRettangolo = regexp.MustCompile(`<rect x="(\d+)" y="(\d+)" width="(\d+)" height="1"/>`)
)

// moduliQR legge i moduli scuri dall'SVG del QR (un rettangolo per tratto di riga, margine di
// MargineQR moduli) e li confronta con il QR di contenuto: stessa matrice, stessa correzione M.
func moduliQR(t *testing.T, svg, contenuto string) bool {
	t.Helper()
	codice, err := qr.Encode(contenuto, qr.M, qr.Unicode)
	if err != nil {
		t.Fatal(err)
	}
	n := codice.Bounds().Dx()
	scuri := map[[2]int]bool{}
	for _, m := range reRettangolo.FindAllStringSubmatch(svg, -1) {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		l, _ := strconv.Atoi(m[3])
		for i := range l {
			scuri[[2]int{x + i - 4, y - 4}] = true
		}
	}
	for r := range n {
		for c := range n {
			if (codice.At(c, r) == color.Black) != scuri[[2]int{c, r}] {
				return false
			}
		}
	}
	return len(scuri) > 0 && strings.Contains(svg, `viewBox="0 0 `+strconv.Itoa(n+8)+" "+strconv.Itoa(n+8)+`"`)
}

// inventario: CLI-54, ADM-23
// Il QR è quello dell'indirizzo pubblico configurato più /privacy, mai dell'Host della richiesta, con
// la sua didascalia; senza indirizzo configurato niente QR. La pagina si stampa su un A4: @page,
// il blocco isolato, il QR fuori dal flusso e il pulsante che non si stampa, con un ascoltatore
// delegato in app.js e non in linea.
func TestPrivacyQREStampa(t *testing.T) {
	p := facceAnteprima(t, indirizzoPubblicoProva)
	r := nuovoBrowser(t, p.pubblica).vai("GET", "/privacy", nil, nil) // l'Host è 127.0.0.1:<porta>, non l'indirizzo configurato
	m := reQRPrivacy.FindStringSubmatch(r.corpo)
	if m == nil {
		t.Fatal("niente QR")
	}
	dati, ok := strings.CutPrefix(html.UnescapeString(m[1]), "data:image/svg+xml;base64,")
	if !ok {
		t.Fatalf("src %q", m[1])
	}
	svg, err := base64.StdEncoding.DecodeString(dati)
	if err != nil {
		t.Fatal(err)
	}
	if !moduliQR(t, string(svg), indirizzoPubblicoProva+"/privacy") {
		t.Errorf("il QR non è quello di %s/privacy", indirizzoPubblicoProva)
	}
	contiene(t, "privacy", r.corpo, `<div id="privacy-qr" class="solo-print">`, "<small>Inquadra per l'informativa completa online</small>",
		`<div id="informativa-print">`,
		`<button type="button" data-print-page class="no-print">`+"\n🖨 Stampa per esporre in negozio\n</button>",
		`<p id="privacy-norma"><i>Ai sensi degli articoli 13 e 14 del Regolamento (UE) 2016/679 (GDPR).</i></p>`)
	// Il foglio della stampa è un file dalla slice 200 (la CSP non lascia applicare un <style> nella pagina).
	fp := regexp.MustCompile(`<link rel="stylesheet" href="(/assets/privacy-[0-9a-f]{12}\.css)">`).FindStringSubmatch(r.corpo)
	if fp == nil {
		t.Fatal("privacy senza privacy.css")
	}
	foglio := nuovoBrowser(t, p.pubblica).vai("GET", fp[1], nil, nil)
	if foglio.codice != 200 || foglio.h.Get("Content-Type") != "text/css; charset=utf-8" {
		t.Errorf("privacy.css: %d %q", foglio.codice, foglio.h.Get("Content-Type"))
	}
	contiene(t, "privacy.css", foglio.corpo, "@page { size: A4; margin: 10mm; }", "@media print", ".solo-print { display: none; }")
	if strings.Count(r.corpo, `id="informativa-print"`) != 1 {
		t.Error("blocco della stampa")
	}
	q := facceAnteprima(t, "")
	r = nuovoBrowser(t, q.pubblica).vai("GET", "/privacy", nil, nil)
	nonContiene(t, "senza indirizzo", r.corpo, "privacy-qr", "data:image/svg")
	contiene(t, "senza indirizzo", r.corpo, "<h1>Informativa sul trattamento dei dati personali dei clienti</h1>")
	b := nuovoBrowser(t, q.pubblica)
	js := assetDellaPagina(t, b, r.corpo, "js", "text/javascript; charset=utf-8")
	contiene(t, "app.js", js, `closest("[data-print-page]")`, "window.print()")
}
