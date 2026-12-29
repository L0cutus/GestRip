// Package web contiene le due facce HTTP di GestRip: interna (Tailscale) e pubblica (Funnel).
// Ognuna ha il suo elenco di rotte (PIANO §1.5).
package web

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/printing"
	"github.com/L0cutus/gestrip/internal/ratelimit"
)

// Sonda dice se l'app è pronta a servire (il database risponde).
type Sonda interface {
	Pronto(ctx context.Context) bool
}

// Salute è `GET /healthz` (ADM-20): 200 «ok» o 503 «unavailable», sempre no-store, nessuna
// sessione, nessun log.
func Salute(s Sonda) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Cache-Control", "no-store")
		if s.Pronto(r.Context()) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok")) // se il client se n'è andato non c'è niente da fare
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("unavailable"))
	})
}

// Dipendenze sono quello che le facce ricevono da chi le avvia. Le chiavi sono sottochiavi
// della chiave del server (db.SottoChiave), mai la chiave stessa.
type Dipendenze struct {
	Sonda          Sonda
	Registro       *slog.Logger
	Utenti         Utenti
	ChiaveSessione []byte                // db.SottoChiave(chiave, "sessione")
	ChiaveCSRF     []byte                // db.SottoChiave(chiave, "csrf")
	ChiaveGalleria []byte                // db.SottoChiave(chiave, "galleria"), gettoni delle miniature (faccia interna)
	Orologio       clock.Orologio        // scadenza delle sessioni (D-31)
	Limiti         *ratelimit.Limitatore // tentativi falliti (login e rotte pubbliche), uno per processo
	Audit          Registro              // righe d'audit fuori da una transazione (inizio di un blocco)
	Recupero       RecuperoPassword      // password dimenticata del titolare (faccia interna)
	Inviti         Inviti                // inviti degli account (faccia interna)
	PrimoTitolare  PrimoTitolare         // il primo titolare su un database vuoto (faccia interna)
	Consultazione  Consultazione         // pagina del registro (faccia interna)
	Buste          Buste                 // le buste (faccia interna) e la pagina del cliente (faccia pubblica)
	// Vendite sono le vendite della faccia interna (slice 148, internal/vendite); nil: il registro risponde con l'errore.
	Vendite Vendite
	// Emergenza è il registro di emergenza della faccia interna (slice 180, internal/emergenza): pagine e banner; nil: le
	// pagine rispondono con l'errore e il banner non si legge (solo i test che non lo guardano).
	Emergenza Emergenza
	// IndirizzoInterno è l'indirizzo della faccia interna dal file dell'apparecchio (011b), su cui
	// si costruiscono i link d'invito; vuoto se non è configurato.
	IndirizzoInterno string
	// IndirizzoPubblico è l'indirizzo della faccia pubblica dallo stesso file (slice 031), su cui si
	// costruisce il link cliente /r/<token> di una busta nuova; vuoto se non è configurato.
	IndirizzoPubblico string
	// Configurazione è il percorso di quel file, citato dalle pagine quando l'indirizzo manca.
	Configurazione string
	// Caricamenti è la cartella privata dei file delle foto in arrivo dalla scheda (slice 038),
	// accanto al database (sul volume cifrato); vuota: le foto non si caricano dalla scheda.
	Caricamenti string
	// Stampanti è la stampa diretta (slice 046): CUPS in serve, la finta nei test; nil: niente
	// stampa diretta (le pagine non mostrano i pulsanti, le impostazioni lo dicono).
	Stampanti printing.Printer
	// Uscita è la coda in uscita della pagina «Provider di invio» (slice 069b): la configurazione
	// SMTP, il messaggio di prova, l'accensione dell'email (D-03) e le email rimaste in coda (D-27);
	// nil: la pagina risponde con l'errore.
	Uscita ProviderInvio
	// Sottofondo fa partire un lavoro dopo la risposta: l'invio della pagina di ripiego della D-02
	// (email_cliente.go), che risponde sempre allo stesso modo e nello stesso tempo. In serve lo lega
	// ai lavori che aspetta all'arresto; nil: una goroutine; i test lo fanno girare quando vogliono.
	Sottofondo func(lavoro func())
	// Lavori è il pianificatore dei lavori automatici della pagina «Promemoria e job» (slice 098): impostazioni,
	// «▶ Esegui adesso» e storico. In serve c'è sempre, anche con -senza-lavori-automatici (allora solo il giro al
	// minuto non parte); nil: la pagina risponde con l'errore.
	Lavori LavoriAutomatici
	// Backup è il backup di serve: «Esegui adesso» del titolare (slice 124), la pagina Impostazioni → Backup e il
	// banner rosso del titolare (slice 126); nil: niente banner, pagina e azione rispondono con l'errore.
	Backup BackupDelNegozio
	// Aggiornamento è il controllo degli aggiornamenti da internet di serve (slice 213): la versione scaricata e
	// verificata per il banner «c'è un aggiornamento» del titolare; nil: niente banner.
	Aggiornamento AggiornamentoPronto
	// MessiDaParte sono i dati messi da parte dagli aggiornamenti vicini alla cancellazione dei 90 giorni (slice 216a,
	// D-226), per il banner del titolare; nil: niente banner.
	MessiDaParte MessiDaParteInScadenza
	// TornaIndietro è l'anteprima della pagina «Torna alla versione di prima» (slice 215a, D-228), calcolata solo
	// quando il titolare apre la pagina; nil (copia isolata): la pagina dice che qui non è disponibile.
	TornaIndietro TornaIndietro
	// Aggiornamenti è lo stato della pagina «Aggiornamenti» (slice 216b, D-226), calcolato solo quando il titolare apre
	// la pagina; nil: la pagina dice che qui non è disponibile.
	Aggiornamenti PaginaAggiornamenti
	// Prenotazione è «Aggiorna stanotte» della pagina «Aggiornamenti» (slice 213b, D-229): prenotare la versione pronta
	// per la notte e annullare; nil (copia isolata, controllo spento): né pulsante né annullamento.
	Prenotazione PrenotazioneNotte
	// RitornoNotte è «Torna indietro stanotte» della pagina «Torna alla versione di prima» (slice 215b, D-231):
	// prenotare il ritorno per la notte e annullarlo; nil: la pagina mostra solo il comando per il tecnico.
	RitornoNotte RitornoNotte
	// CopiaRemota è la configurazione della copia remota dei backup nella pagina Impostazioni → Backup (slice
	// 129); nil: la pagina non ha la sezione e le sue azioni rispondono con l'errore.
	CopiaRemota CopiaRemotaDelNegozio
	// Assistente è la pagina «Assistente e dettatura» (slice 107): configurazione dell'estrazione e della
	// trascrizione e prova del modello; nil: la pagina risponde con l'errore.
	Assistente Assistente
	// EstrazioneLocale c'è solo se serve è partito senza il programma dell'estrazione dai dettati (slice 260, D-255), per
	// il banner del titolare; nil: niente banner.
	EstrazioneLocale EstrazioneLocale
	// CopiaIsolata dice che serve è partito su una copia ripristinata non ancora confermata (slice 130 e 131): il
	// banner «Questa è una copia isolata» per tutto il personale finché serve non riparte, anche dopo la conferma.
	CopiaIsolata bool
	// Ripristino è la conferma «questa è ora la macchina vera» della pagina Impostazioni → Backup → ripristino
	// (slice 131); nil: la pagina risponde con l'errore.
	Ripristino RipristinoDelNegozio
	// Demo è il modo demo (slice 268, D-263, demo.go): la fascia su ogni pagina, le sole scritture di scrittureInDemo, i
	// link WhatsApp senza numero, nessun link tel:, il freno degli accessi che non chiude fuori il dipendente comune.
	Demo bool
	// DemoRicambio è ogni quanto la demo si azzera, per i suoi testi (slice 270); obbligatoria con Demo.
	DemoRicambio time.Duration
}

// facciaWeb tiene quello che serve alle rotte di una faccia.
type facciaWeb struct {
	utenti        Utenti
	sessioni      *sessioni
	csrf          *CSRF
	orologio      clock.Orologio
	limiti        *ratelimit.Limitatore
	audit         Registro
	recupero      RecuperoPassword
	inviti        Inviti
	primo         PrimoTitolare
	interno       string // indirizzo della faccia interna per i link, "" se non configurato
	config        string // percorso del file dell'apparecchio, citato quando interno manca
	consultazione Consultazione
	buste         Buste
	vendite       Vendite            // le vendite, nil se non ci sono (vendite.go)
	emergenza     Emergenza          // il registro di emergenza, nil se non c'è (emergenza.go)
	pubblico      string             // indirizzo della faccia pubblica per il link cliente, "" se non configurato
	tempoPezzo    time.Duration      // il tempo di ogni pezzo di un caricamento (foto_scheda.go)
	clip          *clipInCorso       // le clip del dettato che si stanno ricevendo o trascrivendo (trascrizione.go)
	tempoCoda     time.Duration      // il tempo di ogni pezzo di una foto della coda (coda_foto.go)
	caricamenti   string             // cartella dei file delle foto in arrivo, "" se non configurata (foto_scheda.go)
	esiti         *depositoEsiti     // esiti e link delle buste appena create, e invii già fatti (esiti.go)
	linkVendite   *depositoEsiti     // i link delle vendite appena emesse, una volta (vendita_emissione.go): a parte dalle buste
	catture       *depositoCatture   // le catture del «Dettato AI» per la raccolta dei dettati (raccolta.go, slice 113)
	segni         *depositoSegni     // i segni della scheda mostrata senza un'apertura (segni.go)
	notifiche     *depositoNotifiche // gli avvisi Telegram in attesa della risposta del popup (telegram_avvisi.go)
	reinvii       *depositoReinvii   // i messaggi preparati del reinvio dei lotti (lotti_storico.go)
	galleria      gettoneGalleria    // i gettoni delle miniature della galleria (foto.go)
	legame        legameBusta        // il legame firmato della busta nel modulo della riga d'emergenza (emergenza_busta.go)
	registro      *slog.Logger
	rotte         []rottaDichiarata      // le rotte registrate con il loro permesso (ruoli.go)
	menu          []voceMenu             // le voci del menu che hanno la loro rotta (guscio.go)
	schede        []schedaImpostazioni   // le schede delle impostazioni che hanno la loro rotta
	stampanti     printing.Printer       // la stampa diretta, nil se non c'è (stampanti.go)
	inCorso       *stampeInCorso         // i lavori di stampa che non hanno ancora risposto
	uscita        ProviderInvio          // la coda in uscita della pagina dei provider, nil se non c'è (provider.go)
	assistente    Assistente             // la pagina dell'assistente, nil se non c'è (assistente.go)
	estrazione    EstrazioneLocale       // l'estrazione senza il suo programma, nil se non c'è (assistente.go)
	sottofondo    func(func())           // i lavori dopo la risposta (email_cliente.go)
	postiRipiego  chan struct{}          // i lavori del ripiego in corso o in attesa, al più postiLavoriRipiego
	lavori        LavoriAutomatici       // il pianificatore della pagina dei promemoria, nil se non c'è (promemoria.go)
	backup        BackupDelNegozio       // il backup di serve, nil se non c'è (backup.go)
	aggiornamento AggiornamentoPronto    // la versione pronta degli aggiornamenti, nil se non c'è (aggiornamento.go)
	messiDaParte  MessiDaParteInScadenza // i dati messi da parte in scadenza, nil se non c'è (aggiornamento.go)
	tornaIndietro TornaIndietro          // l'anteprima del torna-indietro, nil se non c'è (torna_indietro.go)
	aggiornamenti PaginaAggiornamenti    // lo stato della pagina «Aggiornamenti», nil se non c'è (aggiornamenti_pagina.go)
	prenotazione  PrenotazioneNotte      // «Aggiorna stanotte», nil se non c'è (notte.go)
	ritorno       RitornoNotte           // «Torna indietro stanotte», nil se non c'è (ritorno_notte.go)
	allarme       *cacheAllarme          // il banner del titolare dell'ultima lettura dello stato dei backup (backup.go)
	remoto        CopiaRemotaDelNegozio  // la configurazione della copia remota, nil se non c'è (backup_remoto.go)
	copiaIsolata  bool                   // serve partito su una copia isolata (ripristino.go)
	ripristino    RipristinoDelNegozio   // la conferma del ripristino, nil se non c'è (ripristino.go)
	demo          bool                   // il modo demo (demo.go)
	demoRicambio  time.Duration          // ogni quanto la demo si azzera, per i testi (demo_testi.go)
	interna       bool                   // la faccia interna: la pagina del rifiuto della demo ha il link alla lista
	sottoIlFreno  *codaVerifiche         // le password verificate insieme nella demo, sotto il freno (demo.go)
	oltreIlFreno  *codaVerifiche         // e oltre il freno (passaIlFreno)
}

func nuovaFaccia(d Dipendenze, nome string) (*facciaWeb, error) {
	if len(d.ChiaveSessione) < 32 {
		return nil, errors.New("web: chiave di sessione più corta di 32 byte")
	}
	if d.Orologio == nil {
		return nil, errors.New("web: manca l'orologio")
	}
	if d.Limiti == nil {
		return nil, errors.New("web: manca il limitatore dei tentativi")
	}
	if d.Audit == nil {
		return nil, errors.New("web: manca il registro delle azioni")
	}
	if d.Demo && d.DemoRicambio <= 0 {
		return nil, errors.New("web: modo demo senza la durata fra un azzeramento e l'altro")
	}
	registro := d.Registro
	if registro == nil {
		registro = slog.New(slog.DiscardHandler)
	}
	c, err := NuovoCSRF(d.ChiaveCSRF, nome)
	if err != nil {
		return nil, err
	}
	if d.Demo {
		c.limite = limiteModuloDemo
	}
	sottofondo := d.Sottofondo
	if sottofondo == nil {
		sottofondo = func(lavoro func()) { go lavoro() }
	}
	return &facciaWeb{utenti: d.Utenti, sessioni: sessioniPer(d.ChiaveSessione, nome), csrf: c, orologio: d.Orologio, limiti: d.Limiti,
		audit: d.Audit, recupero: d.Recupero, inviti: d.Inviti, primo: d.PrimoTitolare, interno: d.IndirizzoInterno, config: d.Configurazione, consultazione: d.Consultazione, buste: d.Buste, vendite: d.Vendite, emergenza: d.Emergenza, pubblico: d.IndirizzoPubblico, caricamenti: d.Caricamenti, tempoPezzo: tempoPezzo, clip: &clipInCorso{}, tempoCoda: tempoPezzoCoda, esiti: nuovoDepositoEsiti(d.Orologio), linkVendite: nuovoDepositoEsiti(d.Orologio), catture: nuovoDepositoCatture(d.Orologio), segni: nuovoDepositoSegni(d.Orologio), notifiche: nuovoDepositoNotifiche(d.Orologio), reinvii: nuovoDepositoReinvii(d.Orologio), galleria: gettoneGalleria{chiave: d.ChiaveGalleria}, legame: legameBusta{chiave: db.SottoChiave(d.ChiaveCSRF, "legame-busta-emergenza")}, registro: registro, aggiornamento: d.Aggiornamento, messiDaParte: d.MessiDaParte, tornaIndietro: d.TornaIndietro, aggiornamenti: d.Aggiornamenti, prenotazione: d.Prenotazione, ritorno: d.RitornoNotte,
		stampanti: d.Stampanti, inCorso: nuoveStampeInCorso(), uscita: d.Uscita, assistente: d.Assistente, estrazione: d.EstrazioneLocale, sottofondo: sottofondo, lavori: d.Lavori, backup: d.Backup, allarme: &cacheAllarme{}, remoto: d.CopiaRemota,
		copiaIsolata: d.CopiaIsolata, ripristino: d.Ripristino, postiRipiego: make(chan struct{}, postiLavoriRipiego),
		demo: d.Demo, demoRicambio: d.DemoRicambio, interna: nome == "interna",
		sottoIlFreno: nuovaCodaVerifiche(postiSottoIlFreno), oltreIlFreno: nuovaCodaVerifiche(postiOltreIlFreno)}, nil
}

// Interna è la faccia interna (gestione), solo nella tailnet: /login e il reset stanno solo qui
// (D-28). Ogni rotta si registra con chi la può usare (ruoli.go).
func Interna(d Dipendenze) (http.Handler, error) {
	h, _, err := costruisciInterna(d, nil)
	return h, err
}

// costruisciInterna fa la faccia interna; extra aggiunge rotte (solo i test, per provare i
// permessi su rotte che il Go non ha ancora).
func costruisciInterna(d Dipendenze, extra func(*facciaWeb, *http.ServeMux)) (http.Handler, *facciaWeb, error) {
	f, err := nuovaFaccia(d, "interna")
	if err != nil {
		return nil, nil, err
	}
	if d.Recupero == nil {
		return nil, nil, errors.New("web: manca il recupero della password")
	}
	if d.Inviti == nil {
		return nil, nil, errors.New("web: mancano gli inviti")
	}
	if d.PrimoTitolare == nil {
		return nil, nil, errors.New("web: manca il primo titolare")
	}
	if d.Buste == nil {
		return nil, nil, errors.New("web: mancano le buste")
	}
	if len(d.ChiaveGalleria) < 32 {
		return nil, nil, errors.New("web: chiave della galleria più corta di 32 byte")
	}
	mux := http.NewServeMux()
	f.speciale(mux, rottaSalute, aperta, Salute(d.Sonda))
	f.rotta(mux, "GET /login", aperta, func(w http.ResponseWriter, r *http.Request) {
		f.seFuori(http.HandlerFunc(f.paginaLogin)).ServeHTTP(w, r)
	})
	// Chi ha già una sessione valida va a / prima del controllo CSRF, come lo standalone (dove il
	// token non cambia al login): una seconda scheda con il modulo di prima non dà 403. È solo un
	// redirect, nessuna azione.
	f.speciale(mux, "POST /login", aperta, f.conSessione(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if statoDi(r).utente != nil {
			Pagina(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.vaiA(w, r, "/") })).ServeHTTP(w, r)
			return
		}
		f.csrf.Modulo(Pagina(http.HandlerFunc(f.entra))).ServeHTTP(w, r)
	})))
	f.rotta(mux, "POST /logout", aperta, f.esci)
	f.rottaConGuscio(mux, "GET /{$}", personale, f.home)
	f.rottaConGuscio(mux, "GET /nuova", personale, f.paginaNuova)
	f.rotta(mux, "GET /cerca", personale, f.cerca)
	f.rottaConGuscio(mux, "POST /cerca-qr", personale, f.cercaQR)
	f.rottaConGuscio(mux, "POST /repairs/{id}/qr-avanza", personale, f.qrAvanza)
	f.rottaConGuscio(mux, "POST /repairs/{id}/qr-preventivo", personale, f.qrPreventivo)
	f.rottaConGuscio(mux, "POST /repairs/{id}/rapido", personale, f.statoRapido) // la conferma senza JavaScript (slice 060)
	f.rotta(mux, "POST /repairs/{id}/stato-lista", personale, f.statoDallaLista)
	f.rotta(mux, "POST /repairs/{id}/pin", personale, f.cambiaPin)
	f.rottaConGuscio(mux, "POST /nuova", personale, f.generaBusta)
	f.rottaConGuscio(mux, "POST /nuova/estrai", personale, f.estraiDettato)              // «✦ Estrai con AI» (slice 108)
	f.rottaConFile(mux, "POST /nuova/trascrivi", personale, limiteClip, f.trascriviClip) // la clip del «🎤 Detta a voce» (slice 109)
	f.rottaConGuscio(mux, "GET /repairs/{id}", personale, f.paginaScheda)
	f.rottaConGuscio(mux, "POST /repairs/{id}/modifica", personale, f.salvaModifica)
	f.rotta(mux, "POST /repairs/{id}/togli-data", personale, f.togliData)
	f.rotta(mux, "POST /repairs/{id}/stato", personale, f.cambiaStato)
	f.rotta(mux, "POST /repairs/{id}/notifica-telegram", personale, f.notificaTelegram)
	f.rottaConGuscio(mux, "POST /repairs/{id}/riapri", personale, f.riapriBusta)
	f.rotta(mux, "POST /repairs/{id}/attesa", personale, f.attesaBusta)
	f.rotta(mux, "POST /repairs/{id}/rientro", personale, f.rientraBusta)
	f.rotta(mux, "POST /repairs/{id}/preventivo/revoca", personale, f.revocaRisposta)
	f.rotta(mux, "POST /repairs/{id}/risposta", personale, f.rispondiAlCliente)
	f.rottaConGuscio(mux, "GET /repairs/{id}/avviso", personale, f.paginaAvviso)
	f.rottaConGuscio(mux, "POST /repairs/{id}/avviso", personale, f.inviaAvviso) // ridisegna il popup dopo un testo vuoto
	f.rotta(mux, "POST /repairs/{id}/azzera-avviso", personale, f.azzeraAvviso)
	f.rotta(mux, "POST /repairs/{id}/togli-invio", personale, f.togliInvio)
	f.rottaConGuscio(mux, "GET /settings/templates", soloTitolare, f.paginaTesti)
	f.rottaConGuscio(mux, "POST /settings/templates", soloTitolare, f.salvaTesti)                 // ridisegna dopo un rifiuto
	f.rottaConGuscio(mux, "POST /settings/templates/ripristina", soloTitolare, f.ripristinaTesti) // ridisegna dopo un guasto
	f.rotta(mux, rottaFoto, personale, f.paginaFoto)
	f.rotta(mux, rottaAnteprima, personale, f.anteprimaCliente) // pagina del cliente: niente guscio
	f.rottaConFile(mux, "POST /repairs/{id}/foto", personale, limiteCaricamento, f.caricaFoto)
	f.rotta(mux, "POST /repairs/{id}/foto/{foto}/visibilita", personale, f.visibilitaFoto)
	f.rotta(mux, "POST /repairs/{id}/foto/{foto}/elimina", personale, f.eliminaFoto)
	f.rotta(mux, "POST /repairs/{id}/photos", personale, f.caricaFotoCoda)
	f.rotta(mux, "GET /repairs/{id}/receipt.pdf", personale, f.ricevuta)
	f.rotta(mux, "GET /repairs/{id}/label.pdf", personale, f.etichetta)
	f.rotta(mux, "GET /repairs/{id}/scheda.pdf", personale, f.schedaPDF)
	f.rotta(mux, "GET /repairs/report.pdf", personale, f.report)
	f.rottaConGuscio(mux, "GET /repairs/{id}/firma", personale, f.paginaFirma)
	f.rotta(mux, "POST /repairs/{id}/firma", personale, f.salvaFirma)
	f.rotta(mux, rottaFirmaPNG, personale, f.immagineFirma)
	f.rotta(mux, "POST /repairs/{id}/firma/reset", soloTitolare, f.azzeraFirma)
	f.azioneDelTitolare(mux, "POST /repairs/{id}/revoca-link", msgSoloTitolareRevo, f.tornaAllaScheda, f.revocaLink)
	f.azioneDelTitolare(mux, "POST /repairs/{id}/nuovo-link", msgSoloTitolareNuov, f.tornaAllaScheda, f.nuovoLink)
	f.azioneDelTitolare(mux, "POST /repairs/{id}/revoca-link-artigiano", msgSoloTitolareRevoArtigiano, f.tornaAllaScheda, f.revocaLinkArtigiano) // D-190
	f.rotta(mux, "POST /repairs/{id}/cestino", personale, f.spostaNelCestino)
	f.azioneDelTitolare(mux, "POST /repairs/{id}/escludi-raccolta", msgSoloTitolareRaccolta, f.tornaAllaScheda, f.escludiClienteDallaScheda)
	f.rotta(mux, "GET /reset-request", aperta, f.paginaRichiestaReset)
	f.rotta(mux, "POST /reset-request", aperta, f.richiediReset)
	f.rotta(mux, "GET /reset/{token}", aperta, f.paginaNuovaPassword)
	f.rotta(mux, "POST /reset/{token}", aperta, f.reimposta)
	f.rottaConGuscio(mux, "GET /audit", soloTitolare, f.paginaRegistro)
	f.rottaConGuscio(mux, "GET /settings/utenti", soloTitolare, f.paginaUtenti)
	f.rotta(mux, "POST /settings/utenti/{id}/disattiva", soloTitolare, f.disattivaUtente)
	f.rotta(mux, "POST /settings/utenti/{id}/ruolo", soloTitolare, f.ruoloUtente)
	f.rottaConGuscio(mux, "POST /settings/utenti/invita", soloTitolare, f.invitaUtente)
	f.rottaConGuscio(mux, "POST /settings/utenti/{id}/nuovo-link", soloTitolare, f.nuovoLinkUtente)
	f.rotta(mux, "GET /invito/{token}", aperta, f.paginaInvito)
	f.rotta(mux, "POST /invito/{token}", aperta, f.accettaInvito)
	f.rotta(mux, "GET /configura/{codice}", aperta, f.paginaConfigura)
	f.rotta(mux, "POST /configura/{codice}", aperta, f.configura)
	f.registraEtichette(mux)
	f.registraStampanti(mux)
	f.registraAnagrafiche(mux)
	f.registraNegozio(mux)
	f.registraConsegne(mux)
	f.registraLotti(mux)
	f.registraProvider(mux)
	f.registraAssistente(mux)
	f.registraPromemoria(mux)
	f.registraBackup(mux)
	f.registraAggiornamenti(mux)
	f.registraTornaIndietro(mux)
	f.registraVendite(mux)
	f.registraEmergenza(mux)
	f.registraCestino(mux)
	f.registraCestinoDurata(mux)
	f.registraConservazioneFoto(mux)
	f.registraGuscio(mux)
	if extra != nil {
		extra(f, mux)
	}
	f.preparaGuscio()
	return faccia(mux, d.Registro), f, nil
}

// Pubblica è la faccia pubblica (clienti, artigiani, acquirenti), dietro Tailscale Funnel. Ogni
// richiesta passa dal limite ai tentativi falliti (limiti.go).
func Pubblica(d Dipendenze) (http.Handler, error) {
	h, _, err := costruisciPubblica(d, nil)
	return h, err
}

// costruisciPubblica fa la faccia pubblica; extra aggiunge rotte (solo i test, per le rotte
// pubbliche che il Go non ha ancora). Ogni rotta si registra con f.rottaPubblica, o f.speciale per quelle
// fuori dal pipeline :browser (/healthz), così sta nell'elenco f.rotte.
func costruisciPubblica(d Dipendenze, extra func(*facciaWeb, *http.ServeMux)) (http.Handler, *facciaWeb, error) {
	f, err := nuovaFaccia(d, "pubblica")
	if err != nil {
		return nil, nil, err
	}
	if d.Buste == nil {
		return nil, nil, errors.New("web: mancano le buste")
	}
	mux := http.NewServeMux()
	f.speciale(mux, rottaSalute, aperta, Salute(d.Sonda)) // nessuna sessione né intestazioni di pagina
	if extra != nil {
		// I test del limite e della sicurezza mettono le loro rotte /r/ di prova al posto della
		// pagina del cliente.
		extra(f, mux)
	} else {
		f.registraCliente(mux)
	}
	limite := limitePubblico(d.Limiti, f.registraBlocco)
	if f.demo {
		limite = primaIlRifiutoDemo(mux, limite)
	}
	return facciaConFiltro(mux, d.Registro, conNoindex(limite)), f, nil
}
