package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Le letture rimaste fuori dalla 257 (slice 263, D-258): documento di cortesia, le cinque che non lasciavano nessuna riga,
// conferma dell'email dal link, etichette prima della stampa, reinvio del lotto, le due riletture dopo un cambio di stato,
// dettato e trascrizione. Le prove sono quelle di pagine_annullate_test.go. Dati inventati.

// bustePunti sono le bustePagine con il bersaglio davanti anche a queste letture.
type bustePunti struct {
	bustePagine
	cambiata *atomic.Bool // AvanzaDaQR ha rifiutato: la prossima RigaPerQR è la rilettura
}

func (b bustePunti) Scelte(ctx context.Context) (buste.Scelte, error) {
	if err := b.b.tocca("Scelte"); err != nil {
		return buste.Scelte{}, err
	}
	return b.bustePagine.Scelte(ctx)
}

func (b bustePunti) ClientiNoti(ctx context.Context) ([]buste.ClienteNoto, error) {
	if err := b.b.tocca("ClientiNoti"); err != nil {
		return nil, err
	}
	return b.bustePagine.ClientiNoti(ctx)
}

func (b bustePunti) EtichettaDaStampare(ctx context.Context, id string, fai func(buste.DatiEtichetta) ([]byte, error)) ([]byte, buste.DatiEtichetta, error) {
	if err := b.b.tocca("EtichettaDaStampare"); err != nil {
		return nil, buste.DatiEtichetta{}, err
	}
	return b.bustePagine.EtichettaDaStampare(ctx, id, fai)
}

func (b bustePunti) EtichetteDaStampare(ctx context.Context, consegna int64, fai func([]buste.DatiEtichetta) ([]byte, error)) ([]byte, []int64, error) {
	if err := b.b.tocca("EtichetteDaStampare"); err != nil {
		return nil, nil, err
	}
	return b.bustePagine.EtichetteDaStampare(ctx, consegna, fai)
}

func (b bustePunti) PreparaReinvio(ctx context.Context, id int64, base string) (buste.ReinvioLotto, error) {
	if err := b.b.tocca("PreparaReinvio"); err != nil {
		return buste.ReinvioLotto{}, err
	}
	return b.bustePagine.PreparaReinvio(ctx, id, base)
}

func (b bustePunti) AvanzaDaQR(ctx context.Context, id int64, visto string, c audit.Contesto) (buste.Cambio, error) {
	x, err := b.bustePagine.AvanzaDaQR(ctx, id, visto, c)
	b.cambiata.Store(errors.As(err, new(buste.ErrStatoCambiato)))
	return x, err
}

func (b bustePunti) RigaPerQR(ctx context.Context, id int64) (buste.RigaQR, error) {
	if b.cambiata.Swap(false) {
		if err := b.b.tocca("RigaPerQR, riletta"); err != nil {
			return buste.RigaQR{}, err
		}
	}
	return b.bustePagine.RigaPerQR(ctx, id)
}

// CambiaStato cambia davvero lo stato; il colpo cade dopo il commit, dove il metodo vero rilegge la busta per l'avviso
// Telegram e mette l'errore della lettura, com'è, in TelegramNonPreparata.
func (b bustePunti) CambiaStato(ctx context.Context, id int64, stato string, c audit.Contesto) (buste.Cambio, error) {
	x, err := b.bustePagine.CambiaStato(ctx, id, stato, c)
	if err == nil {
		if x.TelegramNonPreparata = b.b.tocca("rilettura per Telegram"); x.TelegramNonPreparata == nil {
			_, x.TelegramNonPreparata = b.Scheda(ctx, id)
		}
	}
	return x, err
}

// utentiPunti, venditePunti e assistentePunti sono quelli veri con il bersaglio davanti.
type utentiPunti struct {
	Utenti
	b *bersaglio
}

func (u utentiPunti) DiSessione(ctx context.Context, id, versione int64, sessione string) (accounts.Utente, bool, error) {
	if err := u.b.tocca("DiSessione"); err != nil {
		return accounts.Utente{}, false, err
	}
	return u.Utenti.DiSessione(ctx, id, versione, sessione)
}

func (u utentiPunti) ElencoUtenti(ctx context.Context) ([]accounts.VoceUtente, error) {
	if err := u.b.tocca("ElencoUtenti"); err != nil {
		return nil, err
	}
	return u.Utenti.ElencoUtenti(ctx)
}

type venditePunti struct {
	Vendite
	b *bersaglio
}

func (v venditePunti) DocumentoCortesia(ctx context.Context, vendita, revisione int64, token string, c audit.Contesto, fai func(vendite.RevisioneDocumento) ([]byte, error)) (vendite.Documento, error) {
	if err := v.b.tocca("DocumentoCortesia"); err != nil {
		return vendite.Documento{}, err
	}
	return v.Vendite.DocumentoCortesia(ctx, vendita, revisione, token, c, fai)
}

type assistentePunti struct {
	Assistente
	b *bersaglio
}

func (a assistentePunti) EstraiDettato(ctx context.Context, testo string, negozio func(context.Context) (assist.Negozio, error), c audit.Contesto) (assist.Estrazione, error) {
	if err := a.b.tocca("EstraiDettato"); err != nil {
		return assist.Estrazione{}, err
	}
	return a.Assistente.EstraiDettato(ctx, testo, negozio, c)
}

func (a assistentePunti) Trascrivi(ctx context.Context, audio []byte, tipo string, c audit.Contesto) (assist.Trascrizione, error) {
	if err := a.b.tocca("Trascrivi"); err != nil {
		return assist.Trascrizione{}, err
	}
	return a.Assistente.Trascrivi(ctx, audio, tipo, c)
}

// dettatoRiservato è il testo dettato delle prove: nel registro non deve arrivare.
const dettatoRiservato = "Cliente Zelinda Quarta, spilla da riparare"

// nuoviPunti sono le provePagine con tutte queste letture sotto il bersaglio: stampante finta, vendite e assistente veri,
// con un modello e un trascrittore configurati a un indirizzo di questa macchina dove non risponde nessuno.
func nuoviPunti(t *testing.T) *provePagine {
	t.Helper()
	p := nuoveProvePagine(t, func(p *provePagine, dd *Dipendenze) {
		dd.Buste = bustePunti{dd.Buste.(bustePagine), &atomic.Bool{}}
		dd.Utenti = utentiPunti{dd.Utenti, p.b}
		dd.Vendite = venditePunti{vendite.Nuove(p.c.d, p.c.o), p.b}
		dd.Assistente = assistentePunti{assist.NuoveImpostazioni(p.c.d, p.c.o), p.b}
		dd.Stampanti = fintaProva()
		dd.IndirizzoPubblico, dd.Configurazione = indirizzoPubblicoProva, configProva
	})
	scegliStampanti(t, p.c.d, "", "", "Buste-76x127", "")
	eseguiSQL(t, p.c.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('assist.ai.endpoint', 'http://127.0.0.1:9', 'x'),
		('assist.ai.model', 'prova', 'x'), ('assist.stt.endpoint', 'http://127.0.0.1:9', 'x')`)
	p.interna.vai("GET", "/", nil, nil)
	p.pubblica.vai("GET", "/r/"+p.busta.Token, nil, nil)
	return p
}

// rigaGuscio è la riga del guscio, che legge il profilo del negozio dopo la lettura provata, a richiesta scaduta.
const rigaGuscio = `level=ERROR msg="profilo del negozio non letto per il guscio" tipo=`

// controllaRiga vuole le righe esatte della lettura finita come dice c, senza testi di errori né dettati: annullata, una di
// debug e nessuna ERROR; altrimenti una ERROR con il messaggio e il tipo, e con il numero per il guasto del disco. Se dopo
// la lettura si disegna il guscio, a richiesta finita c'è anche la sua: di debug se è annullata, ERROR se è scaduta.
func controllaRiga(t *testing.T, cosa, reg, messaggio string, guscio, annullata bool, fine, err error) {
	t.Helper()
	for _, mai := range []string{"riservat", "permission denied", "context canceled", "deadline exceeded", "Zelinda", "errore="} {
		if strings.Contains(reg, mai) {
			t.Errorf("%s: nel registro c'è %q:\n%s", cosa, mai, reg)
		}
	}
	debug, lettura, delGuscio := 0, 1, 0
	if annullata {
		debug, lettura = 1, 0
	}
	switch {
	case guscio && fine == context.Canceled:
		debug++
	case guscio && fine == context.DeadlineExceeded:
		delGuscio = 1
	}
	if n := len(rigaAnnullata.FindAllString(reg, -1)); n != debug {
		t.Errorf("%s: %d righe di debug, attese %d:\n%s", cosa, n, debug, reg)
	}
	if strings.Count(reg, `level=ERROR msg="`+messaggio+`" tipo=`) != lettura || strings.Count(reg, rigaGuscio) != delGuscio ||
		strings.Count(reg, "level=ERROR") != lettura+delGuscio {
		t.Errorf("%s: attese %d righe ERROR «%s», %d del guscio e nessun'altra:\n%s", cosa, lettura, messaggio, delGuscio, reg)
	}
	if disco := err != nil && err != context.Canceled; disco != strings.Contains(reg, " errno=13 errno_nome=EACCES\n") {
		t.Errorf("%s: il numero dell'errore di sistema:\n%s", cosa, reg)
	}
}

// inventario: VEN-19, ACC-04, RIP-H-32, RIP-S-08, ACC-06, CLI-15, RIP-S-43, ART-12, ORE-13, RIP-H-23, RIP-S-13, RIP-H-45, RIP-H-47
// Per ogni lettura, i cinque modi di non riuscire: la riga del registro è quella giusta e la risposta è la stessa di prima
// della 263 (viva: la richiesta non è finita; finita: anche quello che la pagina legge dopo trova la richiesta finita).
func TestLettureRimasteAnnullate(t *testing.T) {
	p := nuoviPunti(t)
	d := p.c.d
	scheda := "/repairs/" + itoa(p.busta.ID)
	stato := func(s string) func() {
		return func() { eseguiSQL(t, d, `UPDATE buste SET stato = ? WHERE id = ?`, s, p.busta.ID) }
	}
	pv := provaVendite{d: d}
	vendita := pv.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 3, nil, false)
	revisione := pv.revisioneConToken(t, vendita, 1, tokenProva1)
	eseguiSQL(t, d, `INSERT INTO artigiani (id, nome) VALUES (1, 'Alfa Orafi')`)
	consegna := consegnaProva(t, d, 1, "2026-10-31T07:05:00.000000Z", "")
	fuori := p.c.busta(t, func(a *buste.Accettazione) { a.CodiceQR = "RIP-2026-0046" })
	eseguiSQL(t, d, `UPDATE buste SET consegna_artigiano_id = ? WHERE id = ?`, consegna, fuori.ID)
	lotto := lottoProva(t, d, 2, "2026-10-31T08:05:00.000000Z")
	eseguiSQL(t, d, `UPDATE lotti_avviso SET inviato_il = '2026-10-31T08:30:00.000000Z' WHERE id = ?`, lotto)
	nelLotto := p.c.busta(t, func(a *buste.Accettazione) { a.OreficeriaID, a.CodiceQR = "2", "RIP-2026-0047" })
	eseguiSQL(t, d, `UPDATE buste SET stato = 'pronta', lotto_avviso_id = ? WHERE id = ?`, lotto, nelLotto.ID)
	const errore = "Internal Server Error"
	clip := func() risposta { return mandaClip(p.interna, clipWeb(3000), "audio/webm") }
	for _, x := range []struct {
		nome, metodoHTTP, percorso, metodo, messaggio string
		form                                          url.Values
		prepara                                       func()
		manda                                         func() risposta // al posto di metodoHTTP e percorso
		viva, finita                                  int
		location                                      string
		frase                                         string // nel corpo a richiesta viva, o nella pagina dopo il redirect
		guscio                                        bool   // dopo la lettura si disegna il guscio, che legge anche lui
	}{
		{nome: "documento di cortesia", metodoHTTP: "POST", percorso: "/sales/" + sid(vendita) + "/document.pdf", metodo: "DocumentoCortesia", messaggio: "documento di cortesia non fatto",
			form: url.Values{"revision_id": {sid(revisione)}, "public_token": {tokenProva1}}, viva: 404, finita: 404, frase: msgDocumentoNonDisponibile},
		{nome: "sessione", metodoHTTP: "GET", percorso: "/", metodo: "DiSessione", messaggio: "sessione non letta", viva: 500, finita: 500, frase: errore},
		{nome: "nuova", metodoHTTP: "GET", percorso: "/nuova", metodo: "Scelte", messaggio: "modulo della nuova busta non letto", viva: 500, finita: 500, frase: errore},
		{nome: "scheda con il modulo", metodoHTTP: "GET", percorso: scheda + "?modifica=1", metodo: "Scelte", messaggio: "modulo della busta non letto", viva: 500, finita: 500, frase: errore},
		{nome: "modifica rifiutata", metodoHTTP: "POST", percorso: scheda + "/modifica", metodo: "Scelte", messaggio: "modulo della busta non letto",
			form: url.Values{"repair[description]": {""}}, viva: 500, finita: 500, frase: errore},
		{nome: "utenti", metodoHTTP: "GET", percorso: "/settings/utenti", metodo: "ElencoUtenti", messaggio: "account non letti", viva: 500, finita: 500, frase: errore},
		{nome: "etichetta della busta", metodoHTTP: "POST", percorso: scheda + "/stampa-etichetta", metodo: "EtichettaDaStampare", messaggio: "PDF dell'etichetta da stampare non fatto",
			viva: 302, finita: 302, location: scheda, frase: msgEtichettaPDF},
		{nome: "etichette della consegna", metodoHTTP: "POST", percorso: percorsoConsegna(consegna) + "/stampa-conferma", metodo: "EtichetteDaStampare", messaggio: "PDF delle etichette della consegna da stampare non fatto",
			form: url.Values{"modo": {"stampante"}}, viva: 302, finita: 302, location: percorsoConsegna(consegna), frase: msgEtichetteConsegnaPDF},
		{nome: "reinvio del lotto", metodoHTTP: "POST", percorso: percorsoStoricoLotto(lotto) + "/prepara", metodo: "PreparaReinvio", messaggio: "reinvio non preparato", viva: 500, finita: 500, frase: errore},
		{nome: "pannello QR, riletta", metodoHTTP: "POST", percorso: scheda + "/qr-avanza", metodo: "RigaPerQR, riletta", messaggio: "busta del pannello QR non riletta",
			form: url.Values{"stato_visto": {"preventivo"}}, prepara: stato("pronta"), viva: 200, finita: 500, frase: msgQRNonConsentita, guscio: true},
		{nome: "Telegram dopo il cambio", metodoHTTP: "POST", percorso: scheda + "/stato", metodo: "rilettura per Telegram", messaggio: "notifica Telegram non preparata",
			form: url.Values{"transition[status]": {"pronta"}}, prepara: stato("in_lavorazione"), viva: 302, finita: 302, location: scheda, frase: "Notifica Telegram non preparata: non è stato possibile accodarla."},
		{nome: "dettato", metodoHTTP: "POST", percorso: "/nuova/estrai", metodo: "EstraiDettato", messaggio: "dettato: estrazione non riuscita",
			form: url.Values{"assist[text]": {dettatoRiservato}}, viva: 500, finita: 500, frase: errore},
		{nome: "dettato, clienti", metodoHTTP: "POST", percorso: "/nuova/estrai", metodo: "ClientiNoti", messaggio: "dettato: clienti e oreficerie non letti",
			form: url.Values{"assist[text]": {dettatoRiservato}}, viva: 500, finita: 500, frase: errore},
		{nome: "trascrizione", manda: clip, metodo: "Trascrivi", messaggio: "dettatura: trascrizione non riuscita", viva: 500, finita: 500, frase: errore},
	} {
		for _, c := range fineDellaRichiesta {
			cosa := x.nome + ", " + c.nome
			if x.prepara != nil {
				x.prepara()
			}
			var r risposta
			var reg string
			if k := (colpo{x.metodo, c.fine, c.err}); x.manda != nil {
				r, reg = p.colpisci(t, cosa, k, x.manda)
			} else {
				r, reg = p.chiedi(t, p.interna, x.metodoHTTP, x.percorso, x.form, k)
			}
			codice := x.viva
			if c.fine != nil {
				codice = x.finita
			}
			if r.codice != codice || !strings.HasPrefix(r.location, x.location) || x.location == "" && r.location != "" {
				t.Errorf("%s: %d a %q", cosa, r.codice, r.location)
			}
			corpo := r.corpo
			if x.location != "" {
				corpo = p.interna.vai("GET", r.location, nil, nil).corpo
			}
			frase := x.frase
			if codice == 500 {
				frase = errore
			}
			if !strings.Contains(corpo, frase) {
				t.Errorf("%s: manca %q in\n%s", cosa, frase, corpo)
			}
			controllaRiga(t, cosa, reg, x.messaggio, x.guscio, c.annullata, c.fine, c.err)
		}
	}
	for _, a := range []string{"sale.pdf_generated", "repair.label_printed", "handover.confirmed", "ready_lot.resent"} {
		if n := righeAudit(t, d, a); n != 0 {
			t.Errorf("%d righe %s", n, a)
		}
	}
}

// inventario: CLI-15
// La conferma dell'email dal link: il GET che controlla legge soltanto e segue la regola delle letture; il POST che
// conferma scrive, e la sua riga ERROR resta quella di prima anche a richiesta annullata.
func TestConfermaEmailAnnullata(t *testing.T) {
	p := nuoviPunti(t)
	const messaggio = "conferma dell'email non letta"
	for _, c := range fineDellaRichiesta {
		r, reg := p.chiedi(t, p.pubblica, "GET", "/stato/email-conferma?t=x", nil, colpo{"ControllaConferma", c.fine, erroreOFine(c.err, c.fine)})
		if r.codice != 500 || r.corpo != "Internal Server Error" {
			t.Errorf("GET, %s: %d %q", c.nome, r.codice, r.corpo)
		}
		controllaRegistro(t, "GET, "+c.nome, reg, messaggio, c.annullata, c.err != nil && c.err != context.Canceled)
		r, reg = p.chiedi(t, p.pubblica, "POST", "/stato/email-conferma", nil, colpo{"ConfermaEmail", c.fine, erroreOFine(c.err, c.fine)})
		if r.codice != 500 || r.corpo != "Internal Server Error" || strings.Count(reg, "level=ERROR") != 1 || !strings.Contains(reg, `level=ERROR msg="`+messaggio+"\"\n") {
			t.Errorf("POST, %s: %d %q, registro\n%s", c.nome, r.codice, r.corpo, reg)
		}
	}
	// Un link non valido non è un guasto: il 410 di sempre, senza righe.
	prima := len(p.reg.String())
	if r := p.pubblica.vai("GET", "/stato/email-conferma?t=x", nil, nil); r.codice != http.StatusGone || !strings.Contains(r.corpo, "Link non valido o scaduto") {
		t.Errorf("link non valido: %d", r.codice)
	}
	if reg := p.reg.String()[prima:]; strings.Contains(reg, "level=ERROR") || rigaAnnullata.MatchString(reg) {
		t.Errorf("link non valido, registro:\n%s", reg)
	}
}

// erroreOFine è err, o quello del contesto finito: un link inventato si rifiuta prima di leggere il database, che quindi non può
// accorgersi della richiesta finita.
func erroreOFine(err, fine error) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("lettura: %w", fine)
}

// inventario: VEN-19
// Il documento di cortesia annullato mentre si scrive la sua riga d'audit: il 404 di sempre, nessuna riga ERROR e niente
// nel database; la richiesta dopo dà il PDF.
func TestDocumentoCortesiaAnnullatoNellaScrittura(t *testing.T) {
	p := nuoviPunti(t)
	pv := provaVendite{d: p.c.d}
	id := pv.vendita(t, "2026-10-15", "eBay", "Anello inventato", "Acquirente Uno", "", 2026, 3, nil, false)
	rev := pv.revisioneConToken(t, id, 1, tokenProva1)
	chiedi := func() risposta {
		return p.interna.vai("POST", "/sales/"+sid(id)+"/document.pdf", url.Values{"_csrf_token": {p.interna.token}, "revision_id": {sid(rev)}, "public_token": {tokenProva1}}, nil)
	}
	r, reg := p.annullaDentro(t, `AFTER INSERT ON eventi_audit WHEN NEW.azione = 'sale.pdf_generated'`, chiedi)
	negato(t, "annullato", r, msgDocumentoNonDisponibile)
	if strings.Contains(reg, "level=ERROR") || !rigaAnnullata.MatchString(reg) || righeAudit(t, p.c.d, "sale.pdf_generated") != 0 {
		t.Errorf("annullato: %d righe d'audit, registro\n%s", righeAudit(t, p.c.d, "sale.pdf_generated"), reg)
	}
	if r := chiedi(); r.codice != http.StatusOK || !strings.HasPrefix(r.corpo, "%PDF-") || righeAudit(t, p.c.d, "sale.pdf_generated") != 1 {
		t.Errorf("dopo: %d", r.codice)
	}
}

// inventario: RIP-H-45, RIP-H-47
// Il servizio AI che non risponde in tempo è una riga ERROR con il tipo, senza il motivo né il dettato; la pagina dice la
// frase di sempre. Gli altri rifiuti (il servizio che risponde male, il browser andato via) non lasciano righe ERROR.
func TestServizioAIScaduto(t *testing.T) {
	p := nuoviPunti(t)
	dettato := func() risposta {
		return p.interna.vai("POST", "/nuova/estrai", url.Values{"_csrf_token": {p.interna.token}, "assist[text]": {dettatoRiservato}}, nil)
	}
	clip := func() risposta { return mandaClip(p.interna, clipWeb(3000), "audio/webm") }
	const fraseAI, fraseSTT = "AI temporaneamente non disponibile", "Trascrizione non disponibile, scrivi a mano e premi Estrai."
	for _, x := range []struct {
		nome, metodo string
		manda        func() risposta
		err          error
		frase, coda  string // coda: la riga ERROR attesa, vuota se non c'è
	}{
		{"dettato scaduto", "EstraiDettato", dettato, assist.ErrModello{Motivo: "ai:transport::timeout"}, fraseAI, `msg="dettato: il servizio AI non ha risposto in tempo" tipo=assist.ErrModello` + "\n"},
		{"dettato, 500", "EstraiDettato", dettato, assist.ErrModello{Motivo: "ai:http:500"}, fraseAI, ""},
		{"dettato, chiuso", "EstraiDettato", dettato, assist.ErrModello{Motivo: "ai:transport::closed"}, fraseAI, ""},
		{"clip scaduta", "Trascrivi", clip, assist.ErrTrascrittore{Motivo: "stt:transport::timeout"}, fraseSTT, `msg="dettatura: il servizio AI non ha risposto in tempo" tipo=assist.ErrTrascrittore` + "\n"},
		{"clip, 500", "Trascrivi", clip, assist.ErrTrascrittore{Motivo: "stt:http:500"}, fraseSTT, ""},
		{"clip, chiusa", "Trascrivi", clip, assist.ErrTrascrittore{Motivo: "stt:transport::closed"}, fraseSTT, ""},
	} {
		r, reg := p.colpisci(t, x.nome, colpo{x.metodo, nil, x.err}, x.manda)
		if r.codice != http.StatusOK || !strings.Contains(r.corpo, x.frase) {
			t.Errorf("%s: %d %q", x.nome, r.codice, r.corpo)
		}
		if strings.Contains(reg, "Zelinda") || strings.Contains(reg, "transport") {
			t.Errorf("%s: testo nel registro:\n%s", x.nome, reg)
		}
		if x.coda == "" && strings.Contains(reg, "level=ERROR") || x.coda != "" && (strings.Count(reg, "level=ERROR") != 1 || !strings.Contains(reg, "level=ERROR "+x.coda)) {
			t.Errorf("%s: attesa %q:\n%s", x.nome, x.coda, reg)
		}
	}
}
