package main

// gestrip torna-indietro (slice 214, D-224): rimette la versione di prima dell'ULTIMO aggiornamento riuscito, con il
// database com'era prima di quell'aggiornamento (la copia scambio-prima/<id>/gestrip.db che l'aiutante fa in ogni
// giro, con la chiave del server già rinnovata: D-171, tutti rifanno il login, i link di clienti e artigiani dati
// prima dell'aggiornamento restano validi). Quello scritto dopo (database e collegamenti dei media) va da parte in
// /var/lib/gestrip/messi-da-parte/, mai cancellato. Un passo solo indietro. Lo lancia il tecnico dalla console come
// utente del servizio, con gli stessi percorsi fissi, lucchetti, backup e orario di gestrip aggiorna; il lavoro da
// root lo fa l'aiutante dello scambio (internal/scambio, richiesta con «tipo»: «torna-indietro»). Regole in
// docs/SVILUPPO.md, «Torna indietro dalla console (slice 214, D-224)».

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/segreti"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// Il giornale del torna-indietro: nome dell'operazione e passi. Il passo «ritorno e controllo» si scrive PRIMA della
// richiesta: l'eccezione di serve per la versione di prima (eccezioneDelTornaIndietro) vuole proprio questo passo.
const (
	operazioneTornaIndietro = giornale.OperazioneTornaIndietro
	passoRitorno            = giornale.PassoRitorno
)

var passiTornaIndietro = []string{passoBackup, passoRitorno}

// errUsoTornaIndietro: argomenti sbagliati, main esce con 2.
var errUsoTornaIndietro = errors.New("uso: gestrip torna-indietro [-conferma " + tornaindietro.Parola + "]   (senza " +
	"-conferma mostra soltanto cosa farebbe)")

// opzioniTornaIndietro legge -conferma (l'unica opzione, nessun argomento): dà la parola e se l'opzione c'era.
func opzioniTornaIndietro(args []string) (string, bool, error) {
	fs := flag.NewFlagSet("torna-indietro", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	conferma := fs.String("conferma", "", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 0 {
		return "", false, errUsoTornaIndietro
	}
	data := false
	fs.Visit(func(f *flag.Flag) { data = data || f.Name == "conferma" })
	return *conferma, data, nil
}

// aggiornamentoFatto è l'aggiornamento che il torna-indietro disfa: l'ultima operazione del giornale.
type aggiornamentoFatto struct {
	id, da, a string
	quando    time.Time
}

// tornaIndietro è gestrip torna-indietro. Senza conferma (data falso) fa i controlli che dicono cosa si disferebbe e
// lo mostra, senza toccare niente (uscita 0). Con una parola diversa da TORNA-INDIETRO non fa niente (uscita 1). Con
// la parola giusta, l'ordine di gestrip aggiorna:
//
//  1. rifiuti che non toccano niente: root, segreti nell'ambiente, cartella dello scambio e cartella dei dati,
//     current diversa dal binario lanciato, l'aggiornamento da disfare (aggiornamentoDaDisfare), chiavetta dei
//     backup. Il database non si apre;
//  2. lucchetti del giornale, dell'aggiornamento e dei backup (occupati → rifiuto), poi di nuovo l'aggiornamento da
//     disfare e current sotto lucchetto; solo allora si apre il database (slice 274): copia isolata, orario (D-215),
//     richiesta già presente. Ancora rifiuti;
//  3. giornale «torna-indietro» (da = questo programma, a = la versione di prima, id = quello della richiesta); passo
//     1, backup a caldo verificato;
//  4. di nuovo l'orario;
//  5. passo 2, «ritorno e controllo»; SIGHUP e SIGINT ignorati; la richiesta per l'aiutante;
//  6. attesa dell'esito: «ritornato» → riuscita (0); niente cambiato o «rientrato» (slice 214b) → fallita con
//     ritorno pulito (1); il resto → fallita senza ritorno per prima cosa (3).
//
// Per gestrip notte (slice 215b, D-231) valgono gli stessi agganci di esegui (tettoPrimaDellaRichiesta, dopoInizia)
// più controlloDelRitorno e finestra; dalla console sono vuoti e non cambiano niente. Un rifiuto di
// aggiornamentoDaDisfare è una *decadenza (con il testo di sempre): per la notte la prenotazione decade.
func (a *ambienteAggiorna) tornaIndietro(ctx context.Context, conferma string, data bool, out io.Writer) (err error) {
	if a.uid() == 0 {
		return errRoot
	}
	if data && conferma != tornaindietro.Parola {
		return fmt.Errorf("per tornare indietro la conferma è -conferma %s (in maiuscolo): non ho fatto niente", tornaindietro.Parola)
	}
	// ctxPrima vale fino alla richiesta di scambio, come in esegui: con gestrip notte ha il tetto.
	ctxPrima := ctx
	if a.tettoPrimaDellaRichiesta > 0 {
		var ferma context.CancelFunc
		ctxPrima, ferma = context.WithTimeoutCause(ctx, a.tettoPrimaDellaRichiesta, errTettoPrimaDellaRichiesta)
		defer ferma()
	}
	if err := segreti.ControllaAmbiente(os.LookupEnv); err != nil {
		return err
	}
	if err := a.controllaCartellaRichiesta(); err != nil {
		return err
	}
	if err := a.controllaCartellaDati(); err != nil {
		return err
	}
	if err := a.controllaCorrente("torna-indietro"); err != nil {
		return err
	}
	rif, err := a.aggiornamentoDaDisfare()
	if err != nil {
		return err // già una *decadenza se il rifiuto è strutturale
	}
	dati := filepath.Dir(a.db)
	if !data {
		_, err := io.WriteString(out, anteprimaTornaIndietro(a.programma, rif, dati))
		return err
	}

	conf, err := apparecchio.LeggiCon(a.config, a.regole)
	if err != nil {
		return fmt.Errorf("configurazione del PC: %w", err)
	}
	if conf.Assente {
		return fmt.Errorf("non torno indietro: %w. Non ho toccato niente", apparecchio.Mancante(a.config))
	}
	if strings.TrimSpace(conf.ChiavettaBackup) == "" {
		return errors.New("la chiavetta dei backup non è configurata (backup_chiavetta nel file di configurazione del " +
			"PC): prima di tornare indietro serve un backup verificato sulla chiavetta. Non ho toccato niente")
	}
	if err := a.controllaChiavetta(conf.ChiavettaBackup, dati); err != nil {
		return chiavettaInutilizzabile(err)
	}
	lg, err := giornale.Prendi(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lg.Rilascia()) }() // dopo Fine: il lucchetto tiene tutto il giro
	if err := giornale.NonFermo(lg); err != nil {
		return err // prima del lucchetto dell'aggiornamento (vedi NonFermo)
	}
	la, err := giornale.PrendiAggiornamento(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, la.Rilascia()) }()
	// Prima del lucchetto dei backup e di aprire (databaseNonVuoto).
	if err := errors.Join(databaseEsistente(a.db), databaseNonVuoto(a.db, false)); err != nil {
		return err
	}
	lb, err := backup.PrendiLucchetto(dati)
	if err != nil {
		return err
	}
	defer func() { _ = lb.Rilascia() }() // già rilasciato dopo il backup; la seconda volta non fa niente
	// Sotto lucchetto l'aggiornamento da disfare deve essere ancora lo stesso (un'altra operazione nel frattempo).
	if ora, err := a.aggiornamentoDaDisfare(); err != nil {
		return err
	} else if ora.id != rif.id {
		return giornaleCambiato()
	}
	if err := a.controllaCorrente("torna-indietro"); err != nil {
		return err
	}
	// Solo adesso si apre il database, come in esegui (slice 274).
	d, err := apriDatabase(a.db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }() // idempotente: si chiude anche prima della richiesta
	if err := rifiutaCopiaIsolata(ctxPrima, d); err != nil {
		return err
	}
	regola, err := regolaDellOrario(ctxPrima, d)
	if err != nil {
		return err
	}
	if f := a.finestraDelRitorno(regola); !f.Si {
		return fmt.Errorf("adesso non si torna indietro: %s. Non ho toccato niente", fuoriOrarioTorna(f))
	}
	fileRichiesta := filepath.Join(a.cartellaRichiesta, scambio.NomeRichiesta)
	if _, err := os.Lstat(fileRichiesta); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("c'è già una richiesta di scambio in %s (un'altra operazione la sta aspettando, o è rimasta): "+
			"controlla con gestrip giornale stato prima di toglierla. Non ho toccato niente", fileRichiesta)
	}
	// Per gestrip notte: il ritorno è ancora quello prenotato e la versione di prima dichiara il marcatore.
	if a.controlloDelRitorno != nil {
		if err := a.controlloDelRitorno(ctxPrima, rif); err != nil {
			return err
		}
	}
	if err := giornale.PreparaLucchettoServe(filepath.Dir(a.db)); err != nil {
		return fmt.Errorf("%w. Non ho toccato niente", err) // senza, l'aiutante non sa se un altro serve usa i dati (slice 285)
	}
	id, err := a.nuovoId()
	if err != nil {
		return fmt.Errorf("id della richiesta: %w", err)
	}
	op, err := giornale.IniziaConId(lg, a.orologio, operazioneTornaIndietro, a.programma, rif.da, id, passiTornaIndietro)
	if err != nil {
		return err
	}
	if a.dopoInizia != nil {
		if err := a.dopoInizia(); err != nil {
			return a.chiudi(op, giornale.EsitoFallitaConRitorno, "prenotazione notturna non tolta, niente cambiato", err)
		}
	}
	_, _ = fmt.Fprintf(out, "Torna indietro dalla versione %s alla %s: comincio dal backup sulla chiavetta.\n", a.programma, rif.da)

	if err := op.Passo(1); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "giornale non scritto al passo del backup", err)
	}
	errB := a.backup(ctxPrima, lb, d, conf.ChiavettaBackup, out)
	if errC := d.Chiudi(); errC != nil && errB == nil { // prima dei lucchetti
		errB = fmt.Errorf("chiusura del database dopo il backup: %w", errC)
	}
	errB = errors.Join(errB, lb.Rilascia())
	if errB != nil {
		// Un backup fermato dal tetto di gestrip notte dice il tetto, non «context deadline exceeded».
		if e := interrottoPrima(ctxPrima); errors.Is(e, errTettoPrimaDellaRichiesta) {
			errB = e
		}
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "backup non riuscito, niente cambiato", errB)
	}
	_, _ = fmt.Fprintln(out, "Backup verificato.")
	if f := a.finestraDelRitorno(regola); !f.Si {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, rimandato(f), errors.New(fuoriOrarioTorna(f)))
	}
	if err := interrottoPrima(ctxPrima); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "interrotto prima della richiesta di scambio", err)
	}

	// Passo 2: da qui l'aiutante può fermare GestRip e rimettere la versione di prima in ogni momento.
	if err := op.Passo(2); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "giornale non scritto al passo del ritorno, niente richiesta", err)
	}
	a.ignoraSegnali()
	if err := interrottoPrima(ctxPrima); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "interrotto prima della richiesta di scambio", err)
	}
	ric := scambio.Richiesta{Tipo: scambio.TipoTornaIndietro, Id: id, Versione: rif.da, Riferimento: rif.id}
	scritta, errR := scriviRichiesta(a.cartellaRichiesta, ric)
	if !scritta {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "richiesta di scambio non scritta, niente cambiato", errR)
	}
	if errR != nil {
		_, _ = fmt.Fprintf(out, "ATTENZIONE: la richiesta è scritta ma non resa durevole (%v): aspetto lo stesso.\n", errR)
	}
	_, _ = fmt.Fprintf(out, "Richiesta scritta: l'aiutante ferma GestRip, mette da parte il database e i media di adesso, "+
		"rimette il database di prima dell'aggiornamento e la versione %s e controlla che risponda.\n"+
		"Aspetto il suo esito, al più %s. Non spegnere il computer: Ctrl-C e la chiusura del terminale adesso sono ignorati.\n",
		rif.da, durata(a.attesa))
	return a.aspettaEsitoTornaIndietro(ctx, op, id, fileRichiesta, rif, out)
}

// aspettaEsitoTornaIndietro aspetta l'esito (attendiEsito) e lo scrive nel giornale. «ritornato» con current sulla
// versione di prima → riuscita. Niente cambiato (current ancora su questo programma e nessun dato messo da parte:
// rifiuto dell'aiutante, «fallito-prima») → fallita con ritorno pulito, uscita 1. «rientrato» con current su questo
// programma (slice 214b, D-225: la versione di prima non rispondeva, l'aiutante ha rimesso questa versione con i suoi
// dati) → fallita con ritorno pulito, uscita 1, senza riprova. Tutto il resto (current sulla versione di prima senza
// «ritornato», current illeggibile, database già rimesso, rientro non riuscito) → «fallita senza ritorno» per prima
// cosa, uscita 3: GestRip resta fermo finché il tecnico non controlla.
func (a *ambienteAggiorna) aspettaEsitoTornaIndietro(ctx context.Context, op *giornale.Operazione, id, fileRichiesta string,
	rif aggiornamentoFatto, out io.Writer) error {
	sc, err := a.attendiEsito(ctx, op, id, fileRichiesta, "i dati scritti dopo l'aggiornamento (database e media) sono in ")
	if err != nil {
		return err
	}
	c, errC := a.correnteDopoLoScambio(a.radice)
	if sc.Esito == aggiorna.EsitoRitornato && errC == nil && c == rif.da {
		nota, avviso := "", ""
		if strings.Contains(sc.Messaggio, aggiorna.NotaDisco) { // slice 272: resta scritto anche con un ritorno riuscito
			nota, avviso = "ATTENZIONE: "+aggiorna.NotaDisco, "ATTENZIONE: "+aggiorna.NotaDisco+".\n"
		}
		if err := op.Fine(giornale.EsitoRiuscita, nota); err != nil {
			return fermo("l'aiutante dice «ritornato», ma il giornale non si scrive: %w", err)
		}
		_, _ = fmt.Fprintf(out, "Torna indietro riuscito: GestRip ora è alla versione %s, con il database com'era prima "+
			"dell'aggiornamento del %s, e risponde.\nTutti devono rifare il login.%s\n%s", rif.da, quando(rif.quando),
			datiTornaIndietro(sc), avviso)
		return nil
	}
	motivo := "l'aiutante dello scambio dice «" + sc.Esito + "»: " + sc.Messaggio
	if sc.Esito == aggiorna.EsitoRientrato && errC == nil && c == a.programma {
		// Slice 214b (D-225): la versione di prima non rispondeva, l'aiutante ha rimesso questa versione con i suoi dati.
		if err := op.Fine(giornale.EsitoFallitaConRitorno, motivo); err != nil {
			return fermo("%s; e il giornale non si scrive: %w", motivo, err)
		}
		return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("torna-indietro non riuscito: la versione "+
			"di prima %s non risponde. GestRip è di nuovo sulla versione %s con i suoi dati, come prima del "+
			"torna-indietro: nessun login da rifare. Il torna-indietro non si riprova: serve chi ti aiuta con GestRip. Il database "+
			"provato dalla versione di prima è in %s e i collegamenti dei media in %s: non cancellarli (%s)", rif.da,
			a.programma, visibile(filepath.Join(sc.DatiNuovi, scambio.CartellaPrimaProvata)), visibile(sc.DatiNuovi),
			visibile(motivo))}
	}
	if errC != nil || c != a.programma || sc.DatiNuovi != "" {
		if err := op.Fine(giornale.EsitoFallitaSenzaRitorno, motivo); err != nil {
			return fermo("%s; e il giornale non si scrive (%v): fermare GestRip a mano e chiamare chi segue lo sviluppo", motivo, err)
		}
		return fermo("torna-indietro non riuscito a metà: %s.%s GestRip resta fermo con «fallita senza ritorno» finché "+
			"non controlla chi ti aiuta (gestrip giornale stato)", visibile(motivo), datiTornaIndietro(sc))
	}
	if err := op.Fine(giornale.EsitoFallitaConRitorno, motivo); err != nil {
		return fermo("%s; e il giornale non si scrive: %w", motivo, err)
	}
	if err := rifiutoAltroServe("torna-indietro non fatto", a.programma, sc); err != nil {
		return err
	}
	riavvia := "Se GestRip non risponde, riavvialo (sudo systemctl restart " + scambio.NomeServizio + ")"
	if sc.Esito == aggiorna.EsitoFallitoPrima {
		// L'aiutante ha riavviato lui la versione attuale, che passa l'eccezione del giornale con «fallito-prima».
		riavvia = "L'aiutante lo sta riavviando: se GestRip non risponde, riavvialo (sudo systemctl restart " +
			scambio.NomeServizio + ")"
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("torna-indietro non fatto, GestRip è rimasto alla "+
		"versione %s con i suoi dati: %s. %s. Si può riprovare il torna-indietro", a.programma, visibile(motivo), riavvia)}
}

// datiTornaIndietro è la frase sui dati messi da parte dal torna-indietro ("" se non ce ne sono).
func datiTornaIndietro(sc aggiorna.Scambio) string {
	if strings.Contains(sc.Messaggio, aggiorna.NotaDatiIncerti) {
		return datiIncerti
	}
	if sc.DatiNuovi == "" {
		return ""
	}
	if strings.Contains(sc.Messaggio, aggiorna.NotaAttualeAlSuoPosto) {
		// Slice 274: il rientro si è fermato dopo aver rimesso il database.
		return " Il database com'era prima del torna-indietro è di nuovo al suo posto nella cartella dei dati. In " +
			visibile(sc.DatiNuovi) + " ci sono solo i collegamenti dei media e, in " + scambio.CartellaPrimaProvata +
			", il database provato dalla versione di prima: non cancellarli."
	}
	return " Il database e i media com'erano prima del torna-indietro non sono persi: sono in " + visibile(sc.DatiNuovi) +
		", non cancellarli."
}

// giornaleCambiato è il rifiuto con l'ultima operazione del giornale cambiata sotto i lucchetti. Dalla console si può
// rilanciare («riprova», il testo della 214); di notte è strutturale, la prenotazione decade e il motivo non lo dice.
func giornaleCambiato() *decadenza {
	return &decadenza{err: errors.New("l'ultima operazione del giornale è cambiata mentre controllavo: riprova. Non ho " +
		"toccato niente"), notte: "l'ultima operazione del giornale è cambiata mentre controllavo (un'altra operazione " +
		"nel frattempo): l'aggiornamento da disfare non è più lo stesso"}
}

// passeggero dice se una lettura non riuscita può andare a posto da sola (permessi, errore di I/O): di notte il
// ritorno prenotato si rimanda. Il resto (file che manca, forma sbagliata, contenuto diverso) è strutturale.
func passeggero(err error) bool {
	return errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EIO) || errors.Is(err, aggiorna.ErrStatoCambiato)
}

// rifiutoDi è il rifiuto r per la causa (nil se non c'è una lettura non riuscita dietro): una *decadenza, salvo che la
// causa sia passeggera.
func rifiutoDi(causa, r error) error {
	if causa != nil && passeggero(causa) {
		return r
	}
	return &decadenza{err: r}
}

// aggiornamentoDaDisfare controlla, senza toccare niente, che si possa tornare indietro: l'ultima operazione del
// giornale è un «aggiornamento» riuscito verso questo programma con un id, oppure (revisione della 214, riprova) uno o
// più «torna-indietro» chiusi «fallita con ritorno pulito» da questo programma alla stessa versione di prima, dietro i
// quali lo storico del giornale ha proprio quell'aggiornamento; il file di stato dell'aiutante dice «riuscito» per
// quell'id, dalla stessa versione di prima a questa, oppure «fallito»/«fallito-prima» di un torna-indietro con quel
// riferimento, da questa alla versione di prima, senza dati messi da parte; releases/<di prima> c'è; la copia del
// database di prima scambio-prima/<id>/gestrip.db c'è con i controlli dell'aiutante (file normale di chi lancia,
// nessun permesso per gruppo e altri, non vuota, niente -wal o -journal accanto, nessun collegamento simbolico).
// L'aiutante li rifà da root (il giornale no: è dell'utente del servizio). Dalla 215b i rifiuti strutturali sono una
// *decadenza (rifiutoDi), quelli per una lettura non riuscita per permessi o I/O no: di notte il primo fa decadere il
// ritorno prenotato, il secondo lo rimanda. Il testo è lo stesso per la console.
func (a *ambienteAggiorna) aggiornamentoDaDisfare() (aggiornamentoFatto, error) {
	dati := filepath.Dir(a.db)
	let := giornale.Leggi(dati)
	if let.Stato.Fermo() {
		r := fmt.Errorf("il giornale delle operazioni ferma GestRip (%s): prima lo controlla chi ti aiuta con GestRip (gestrip "+
			"giornale stato). Non ho toccato niente", let.Stato)
		if let.Stato == giornale.InCorso {
			return aggiornamentoFatto{}, r // un'altra operazione adesso: passeggero (terzo giro della 215b)
		}
		return aggiornamentoFatto{}, &decadenza{err: r}
	}
	r, err := a.aggiornamentoNelGiornale(dati, let)
	if err != nil {
		return aggiornamentoFatto{}, err
	}
	if r.A != a.programma || !aggiorna.IdValido(r.Id) || r.Iniziata == nil {
		return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("l'ultimo aggiornamento del giornale (%s) non ha portato a "+
			"questa versione (%s) o non ha un id. Non ho toccato niente", cosaEra(r), a.programma)}
	}
	s, presente, err := aggiorna.LeggiStato(a.fileStato)
	if err != nil {
		return aggiornamentoFatto{}, rifiutoDi(err, fmt.Errorf("niente torna-indietro: %w. Non ho toccato niente",
			scambio.StatoNonLetto(a.fileStato, err)))
	}
	u := s.UltimoScambio
	if presente && u.Riferimento == r.Id && u.Esito == aggiorna.EsitoDatiInMovimento {
		// Slice 274: vale anche se il tecnico ha già risolto l'operazione a mano, come nell'aiutante.
		return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("il torna-indietro di prima da %s si è fermato mentre spostava i dati "+
			"(«%s»): non si sa quale database è al suo posto. I dati possono anche non essere stati ancora spostati; quelli "+
			"messi da parte sono, in tutto o in parte, in %s. Il torna-indietro non si riprova, serve chi ti aiuta con GestRip. Non ho toccato niente", cosaEra(r), visibile(u.Esito), visibile(u.DatiNuovi))}
	}
	if err := scambio.DatiInMovimento(dati, u); err != nil {
		return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("niente torna-indietro: %w. Non ho toccato niente", err)}
	}
	if presente && u.Riferimento == r.Id && (u.Esito == aggiorna.EsitoRientrato || u.Esito == aggiorna.EsitoRientroInCorso) {
		// Slice 214b (D-225): dopo il rientro la copia non c'è più e la versione di prima non ha risposto.
		if u.Esito == aggiorna.EsitoRientroInCorso {
			// Una versione di prima della 274 lo scriveva prima di rimettere i dati: fermo lì, non si sa quale database è al suo
			// posto (slice 254).
			return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("il torna-indietro di prima da %s si è fermato mentre rimetteva la "+
				"versione attuale («%s»: la versione %s non rispondeva): non si sa quale database è al suo posto, i dati messi da "+
				"parte erano in %s. Il torna-indietro non si riprova, serve chi ti aiuta con GestRip. Non ho toccato niente", cosaEra(r),
				visibile(u.Esito), visibile(r.Da), visibile(u.DatiNuovi))}
		}
		return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("il torna-indietro di prima da %s è già tornato alla versione attuale "+
			"(«%s»: la versione %s non rispondeva; il database provato da lei è in %s): il torna-indietro non si riprova, "+
			"serve chi ti aiuta con GestRip. Non ho toccato niente", cosaEra(r), visibile(u.Esito), visibile(r.Da),
			visibile(filepath.Join(u.DatiNuovi, scambio.CartellaPrimaProvata)))}
	}
	riuscito := u.Id == r.Id && u.Esito == aggiorna.EsitoRiuscito && u.A == r.A && u.Da == r.Da
	riprova := u.Riferimento == r.Id && (u.Esito == aggiorna.EsitoFallito || u.Esito == aggiorna.EsitoFallitoPrima) &&
		u.DatiNuovi == "" && u.Da == r.A && u.A == r.Da
	if !presente || (!riuscito && !riprova) {
		return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("il file di stato dell'aiutante non conferma l'aggiornamento "+
			"riuscito %s (dice: «%s» per %s, da %s a %s%s). Non ho toccato niente", cosaEra(r), visibile(u.Esito),
			visibile(u.Id), visibile(u.Da), visibile(u.A), datiTornaIndietro(u))}
	}
	rel := filepath.Join(a.radice, aggiorna.CartellaReleases, r.Da)
	if fi, err := os.Lstat(rel); err != nil && passeggero(err) {
		return aggiornamentoFatto{}, fmt.Errorf("la cartella della versione di prima %s adesso non si legge: %w. Non ho "+
			"toccato niente", rel, err)
	} else if err != nil || !fi.IsDir() {
		return aggiornamentoFatto{}, &decadenza{err: fmt.Errorf("la versione di prima non è più installata (%s non c'è o non "+
			"è una cartella vera): il ritorno si fa a mano, insieme a chi ti aiuta con GestRip. Non ho toccato niente", rel)}
	}
	if err := a.controllaCopiaDiPrima(dati, r.Id); err != nil {
		return aggiornamentoFatto{}, err
	}
	return aggiornamentoFatto{id: r.Id, da: r.Da, a: r.A, quando: *r.Iniziata}, nil
}

// aggiornamentoNelGiornale trova l'aggiornamento da disfare: l'ultima operazione del giornale se è un aggiornamento
// riuscito; se è un torna-indietro «fallita con ritorno pulito» da questo programma, lo storico (dal più recente)
// può avere solo altri torna-indietro uguali (stesse versioni, stesso esito) e poi l'aggiornamento riuscito. Qualsiasi
// altra cosa (un'altra operazione, un esito diverso, uno storico illeggibile) è un rifiuto: un passo solo indietro.
func (a *ambienteAggiorna) aggiornamentoNelGiornale(dati string, let giornale.Lettura) (*giornale.Registrazione, error) {
	r := let.Reg
	rifiuto := func(cosa string) error {
		return &decadenza{err: fmt.Errorf("si torna indietro solo dall'ultimo aggiornamento riuscito, un passo solo: l'ultima "+
			"operazione del giornale non lo è (%s). Non ho toccato niente", cosa)}
	}
	tentativo := func(x *giornale.Registrazione, ritorno string) bool {
		return x.Operazione == operazioneTornaIndietro && x.Esito == giornale.EsitoFallitaConRitorno && x.Risolta == nil &&
			x.Da == a.programma && x.A != "" && (ritorno == "" || x.A == ritorno)
	}
	switch {
	case let.Stato == giornale.Riuscita && r != nil && r.Operazione == operazioneAggiornamento:
		return r, nil
	case let.Stato == giornale.FallitaConRitorno && r != nil && tentativo(r, ""):
	default:
		cosa := "nessuna"
		if r != nil && r.Operazione != "" {
			cosa = cosaEra(r) + ", " + let.Stato.String()
		} else if r != nil {
			cosa = let.Stato.String()
		}
		return nil, rifiuto(cosa)
	}
	storico, err := giornale.Storico(dati)
	if err != nil {
		return nil, rifiutoDi(err, fmt.Errorf("lo storico del giornale non si legge (%w): il torna-indietro di prima non "+
			"si può collegare al suo aggiornamento. Non ho toccato niente", err))
	}
	for i := range storico {
		x := &storico[i]
		switch {
		case tentativo(x, r.A):
			continue
		case x.Operazione == operazioneAggiornamento && x.Esito == giornale.EsitoRiuscita && x.Risolta == nil && x.Da == r.A:
			return x, nil
		}
		return nil, rifiuto(cosaEra(r) + ", fallita con ritorno pulito, dopo " + cosaEra(x) + " nello storico")
	}
	return nil, rifiuto(cosaEra(r) + ", fallita con ritorno pulito, senza l'aggiornamento nello storico")
}

// controllaCopiaDiPrima: scambio-prima e scambio-prima/<id> cartelle vere (non collegamenti), gestrip.db file normale
// di chi lancia senza permessi per gruppo e altri e non vuoto, nessun -wal o -journal accanto (nemmeno un
// collegamento) e l'intestazione non in WAL (copiaDiPrimaNonInWAL, slice 223).
func (a *ambienteAggiorna) controllaCopiaDiPrima(dati, id string) error {
	cartella := filepath.Join(dati, scambio.CartellaCopie, id)
	nonSiLegge := func(x string, err error) error {
		return fmt.Errorf("la copia del database di prima dell'aggiornamento (%s) adesso non si legge: %w. Non ho "+
			"toccato niente", x, err)
	}
	for _, c := range []string{filepath.Dir(cartella), cartella} {
		if fi, err := os.Lstat(c); err != nil && passeggero(err) {
			return nonSiLegge(c, err)
		} else if err != nil || !fi.IsDir() {
			return &decadenza{err: fmt.Errorf("la copia del database di prima dell'aggiornamento non c'è (%s non c'è o non è "+
				"una cartella vera): il ritorno si fa a mano, insieme a chi ti aiuta con GestRip. Non ho toccato niente", c)}
		}
	}
	f := filepath.Join(cartella, scambio.NomeDatabase)
	fi, err := os.Lstat(f)
	if err != nil && passeggero(err) {
		return nonSiLegge(f, err)
	} else if err != nil {
		return &decadenza{err: fmt.Errorf("la copia del database di prima dell'aggiornamento non c'è (%s): il ritorno si fa a "+
			"mano, insieme a chi ti aiuta con GestRip. Non ho toccato niente", f)}
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.Mode().IsRegular() || !ok || int64(st.Uid) != int64(a.uid()) || fi.Mode().Perm()&0o077 != 0 || fi.Size() == 0 {
		return &decadenza{err: fmt.Errorf("la copia del database di prima %s non va (deve essere un file normale dell'utente del "+
			"servizio, non vuoto, senza permessi per gruppo e altri; un collegamento simbolico non va). Non ho toccato "+
			"niente", f)}
	}
	for _, v := range []string{"-wal", "-journal"} {
		if _, err := os.Lstat(f + v); err != nil && passeggero(err) {
			return nonSiLegge(f+v, err)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return &decadenza{err: fmt.Errorf("accanto alla copia del database di prima c'è %s: la copia deve essere un file "+
				"solo. Non ho toccato niente", f+v)}
		}
	}
	return copiaDiPrimaNonInWAL(f, fi)
}

// copiaDiPrimaNonInWAL rifiuta la copia di prima con l'intestazione in WAL (scambio.IntestazioneInWAL, lo stesso
// controllo dell'aiutante: slice 223, D-230). Legge solo i primi byte, senza seguire collegamenti e senza bloccarsi,
// dallo stesso file visto da Lstat (fi); non apre SQLite.
func copiaDiPrimaNonInWAL(f string, fi fs.FileInfo) error {
	h, err := os.OpenFile(f, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return rifiutoDi(err, fmt.Errorf("la copia del database di prima %s adesso non si legge: %w. Non ho toccato "+
			"niente", f, err))
	}
	defer func() { _ = h.Close() }() // solo lettura
	if st, err := h.Stat(); err != nil && passeggero(err) {
		return fmt.Errorf("la copia del database di prima %s adesso non si legge: %w. Non ho toccato niente", f, err)
	} else if err != nil || !st.Mode().IsRegular() || !os.SameFile(st, fi) {
		return &decadenza{err: fmt.Errorf("la copia del database di prima %s è cambiata durante il controllo (non è più il "+
			"file controllato). Non ho toccato niente", f)}
	}
	b := make([]byte, scambio.LunghezzaIntestazione)
	n, err := io.ReadFull(h, b)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return rifiutoDi(err, fmt.Errorf("la copia del database di prima %s adesso non si legge: %w. Non ho toccato "+
			"niente", f, err))
	}
	if scambio.IntestazioneInWAL(b[:n]) {
		return &decadenza{err: fmt.Errorf("la copia del database di prima %s è in modalità WAL: è stata aperta da un programma "+
			"dopo la copia e non è più la copia di prima; il ritorno si fa a mano, insieme a chi ti aiuta con GestRip. Non ho toccato niente", f)}
	}
	return nil
}

// anteprimaTornaIndietro è quello che gestrip torna-indietro mostra senza -conferma.
func anteprimaTornaIndietro(programma string, rif aggiornamentoFatto, dati string) string {
	q := quando(rif.quando)
	var b strings.Builder
	fmt.Fprintf(&b, "Torna indietro: GestRip passerebbe dalla versione %s alla %s, quella di prima dell'aggiornamento "+
		"del %s.\n", programma, rif.da, q)
	fmt.Fprintf(&b, "- Il database torna com'era prima di quell'aggiornamento. Quello scritto dopo il %s va da parte in "+
		"%s/… insieme ai collegamenti dei media: non si cancella niente. Anche un ripristino o un import fatti dopo "+
		"l'aggiornamento finiscono da parte.\n", q, filepath.Join(dati, scambio.CartellaMessiDaParte))
	b.WriteString("- Tutti devono rifare il login.\n")
	fmt.Fprintf(&b, "- I link dati a clienti e artigiani dopo il %s non funzioneranno più (quelli di prima sì).\n", q)
	b.WriteString("- Si fa solo a negozio chiuso, dopo un backup verificato sulla chiavetta; GestRip resta fermo per " +
		"qualche minuto.\n")
	fmt.Fprintf(&b, "Per farlo davvero: gestrip torna-indietro -conferma %s\nNon ho toccato niente.\n", tornaindietro.Parola)
	return b.String()
}

// decadenza è un rifiuto che dice che il ritorno non c'è più da fare così (aggiornamentoDaDisfare, il ritorno non più
// quello prenotato, la versione di prima senza il marcatore): per gestrip notte la prenotazione del ritorno decade
// invece di restare per la notte dopo. Dalla console è un rifiuto come gli altri, con lo stesso testo.
// notte, se c'è, è il motivo per la prenotazione decaduta quando il testo della console non va bene di notte (per
// esempio «riprova»: dalla console ha senso, di notte la prenotazione non si riprova).
type decadenza struct {
	err   error
	notte string
}

func (e *decadenza) Error() string { return e.err.Error() }
func (e *decadenza) Unwrap() error { return e.err }

// motivo è il motivo della prenotazione decaduta, senza «Non ho toccato niente» in coda.
func (e *decadenza) motivo() string {
	m := e.err.Error()
	if e.notte != "" {
		m = e.notte
	}
	return strings.TrimSuffix(m, nonHoToccatoNiente)
}

// finestraDelRitorno è la finestra oraria del torna-indietro: quella della D-215 con il margine prima dell'apertura,
// oppure, con gestrip notte, la regola del ritorno prenotato (a.finestra, finestraDelRitornoPrenotato).
func (a *ambienteAggiorna) finestraDelRitorno(r aggiorna.Regola) aggiorna.Finestra {
	if a.finestra != nil {
		return a.finestra(a.orologio.Adesso(), r)
	}
	return aggiorna.FinestraDiScambio(a.orologio.Adesso(), r, aggiorna.MargineApertura)
}

// fuoriOrarioTorna è il rifiuto per il negozio aperto o che apre fra poco (slice 215a, T2: con il margine).
func fuoriOrarioTorna(f aggiorna.Finestra) string { return testoFinestra(f, "torna indietro") }
