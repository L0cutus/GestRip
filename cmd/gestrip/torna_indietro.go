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
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/segreti"
)

// Il giornale del torna-indietro: nome dell'operazione e passi. Il passo «ritorno e controllo» si scrive PRIMA della
// richiesta: l'eccezione di serve per la versione di prima (eccezioneDelTornaIndietro) vuole proprio questo passo.
const (
	operazioneTornaIndietro = "torna-indietro"
	passoRitorno            = "ritorno e controllo"
	// parolaTornaIndietro è la parola di -conferma.
	parolaTornaIndietro = "TORNA-INDIETRO"
)

var passiTornaIndietro = []string{passoBackup, passoRitorno}

// errUsoTornaIndietro: argomenti sbagliati, main esce con 2.
var errUsoTornaIndietro = errors.New("uso: gestrip torna-indietro [-conferma " + parolaTornaIndietro + "]   (senza " +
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
//     backup, database, copia isolata, orario (D-215), richiesta già presente;
//  2. lucchetti del giornale, dell'aggiornamento e dei backup (occupati → rifiuto), poi di nuovo l'aggiornamento da
//     disfare sotto lucchetto;
//  3. giornale «torna-indietro» (da = questo programma, a = la versione di prima, id = quello della richiesta); passo
//     1, backup a caldo verificato;
//  4. di nuovo l'orario;
//  5. passo 2, «ritorno e controllo»; SIGHUP e SIGINT ignorati; la richiesta per l'aiutante;
//  6. attesa dell'esito: «ritornato» → riuscita (0); niente cambiato o «rientrato» (slice 214b) → fallita con
//     ritorno pulito (1); il resto → fallita senza ritorno per prima cosa (3).
func (a *ambienteAggiorna) tornaIndietro(ctx context.Context, conferma string, data bool, out io.Writer) (err error) {
	if a.uid() == 0 {
		return errRoot
	}
	if data && conferma != parolaTornaIndietro {
		return fmt.Errorf("per tornare indietro la conferma è -conferma %s (in maiuscolo): non ho fatto niente", parolaTornaIndietro)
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
	corrente, err := aggiorna.Corrente(a.radice)
	if err != nil {
		return fmt.Errorf("non riesco a leggere la versione corrente in %s: %w. Non ho toccato niente", a.radice, err)
	}
	if corrente.String() != a.programma {
		return fmt.Errorf("questo programma è la versione %s, ma la versione corrente è %s: lancia il gestrip di %s "+
			"(%s/bin/gestrip torna-indietro …). Non ho toccato niente", a.programma, corrente,
			filepath.Join(a.radice, aggiorna.NomeCorrente), filepath.Join(a.radice, aggiorna.NomeCorrente))
	}
	rif, err := a.aggiornamentoDaDisfare()
	if err != nil {
		return err
	}
	dati := filepath.Dir(a.db)
	if !data {
		_, err := io.WriteString(out, anteprimaTornaIndietro(a.programma, rif, dati))
		return err
	}

	conf, err := apparecchio.Leggi(a.config)
	if err != nil {
		return fmt.Errorf("configurazione del PC: %w", err)
	}
	if strings.TrimSpace(conf.ChiavettaBackup) == "" {
		return errors.New("la chiavetta dei backup non è configurata (backup_chiavetta nel file di configurazione del " +
			"PC): prima di tornare indietro serve un backup verificato sulla chiavetta. Non ho toccato niente")
	}
	if err := a.controllaChiavetta(conf.ChiavettaBackup, dati); err != nil {
		return fmt.Errorf("la chiavetta dei backup non si può usare: %w. Non ho toccato niente", err)
	}
	if err := databaseEsistente(a.db); err != nil {
		return err
	}
	d, err := db.Apri(a.db)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }() // idempotente: si chiude anche prima della richiesta
	if err := rifiutaCopiaIsolata(ctx, d); err != nil {
		return err
	}
	regola, err := regolaDellOrario(ctx, d)
	if err != nil {
		return err
	}
	if f := aggiorna.FinestraDiScambio(a.orologio.Adesso(), regola, aggiorna.MargineApertura); !f.Si {
		return fmt.Errorf("adesso non si torna indietro: %s. Non ho toccato niente", fuoriOrarioTorna(f))
	}
	fileRichiesta := filepath.Join(a.cartellaRichiesta, scambio.NomeRichiesta)
	if _, err := os.Lstat(fileRichiesta); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("c'è già una richiesta di scambio in %s (un'altra operazione la sta aspettando, o è rimasta): "+
			"controlla con gestrip giornale stato prima di toglierla. Non ho toccato niente", fileRichiesta)
	}

	lg, err := giornale.Prendi(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lg.Rilascia()) }() // dopo Fine: il lucchetto tiene tutto il giro
	la, err := giornale.PrendiAggiornamento(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, la.Rilascia()) }()
	lb, err := backup.PrendiLucchetto(dati)
	if err != nil {
		return err
	}
	defer func() { _ = lb.Rilascia() }() // già rilasciato dopo il backup; la seconda volta non fa niente
	// Sotto lucchetto l'aggiornamento da disfare deve essere ancora lo stesso (un'altra operazione nel frattempo).
	if ora, err := a.aggiornamentoDaDisfare(); err != nil {
		return err
	} else if ora.id != rif.id {
		return errors.New("l'ultima operazione del giornale è cambiata mentre controllavo: riprova. Non ho toccato niente")
	}
	id, err := a.nuovoId()
	if err != nil {
		return fmt.Errorf("id della richiesta: %w", err)
	}
	op, err := giornale.IniziaConId(lg, a.orologio, operazioneTornaIndietro, a.programma, rif.da, id, passiTornaIndietro)
	if err != nil {
		return err
	}
	_, _ = fmt.Fprintf(out, "Torna indietro dalla versione %s alla %s: comincio dal backup sulla chiavetta.\n", a.programma, rif.da)

	if err := op.Passo(1); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "giornale non scritto al passo del backup", err)
	}
	errB := a.backup(ctx, lb, d, conf.ChiavettaBackup, out)
	errB = errors.Join(errB, lb.Rilascia())
	if errC := d.Chiudi(); errC != nil && errB == nil {
		errB = fmt.Errorf("chiusura del database dopo il backup: %w", errC)
	}
	if errB != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "backup non riuscito, niente cambiato", errB)
	}
	_, _ = fmt.Fprintln(out, "Backup verificato.")
	if f := aggiorna.FinestraDiScambio(a.orologio.Adesso(), regola, aggiorna.MargineApertura); !f.Si {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, rimandato(f), errors.New(fuoriOrarioTorna(f)))
	}
	if err := ctx.Err(); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "interrotto prima della richiesta di scambio", err)
	}

	// Passo 2: da qui l'aiutante può fermare GestRip e rimettere la versione di prima in ogni momento.
	if err := op.Passo(2); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "giornale non scritto al passo del ritorno, niente richiesta", err)
	}
	a.ignoraSegnali()
	if err := ctx.Err(); err != nil {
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
		if err := op.Fine(giornale.EsitoRiuscita, ""); err != nil {
			return fermo("l'aiutante dice «ritornato», ma il giornale non si scrive: %w", err)
		}
		_, _ = fmt.Fprintf(out, "Torna indietro riuscito: GestRip ora è alla versione %s, con il database com'era prima "+
			"dell'aggiornamento del %s, e risponde.\nTutti devono rifare il login.%s\n", rif.da, quando(rif.quando),
			datiTornaIndietro(sc))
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
			"torna-indietro: nessun login da rifare. Il torna-indietro non si riprova: serve il tecnico. Il database "+
			"provato dalla versione di prima è in %s e i collegamenti dei media in %s: non cancellarli (%s)", rif.da,
			a.programma, visibile(filepath.Join(sc.DatiNuovi, scambio.CartellaPrimaProvata)), visibile(sc.DatiNuovi),
			visibile(motivo))}
	}
	if errC != nil || c != a.programma || sc.DatiNuovi != "" {
		if err := op.Fine(giornale.EsitoFallitaSenzaRitorno, motivo); err != nil {
			return fermo("%s; e il giornale non si scrive (%v): fermare GestRip a mano e chiamare chi segue lo sviluppo", motivo, err)
		}
		return fermo("torna-indietro non riuscito a metà: %s.%s GestRip resta fermo con «fallita senza ritorno» finché il "+
			"tecnico non controlla (gestrip giornale stato)", visibile(motivo), datiTornaIndietro(sc))
	}
	if err := op.Fine(giornale.EsitoFallitaConRitorno, motivo); err != nil {
		return fermo("%s; e il giornale non si scrive: %w", motivo, err)
	}
	riavvia := "Se GestRip non risponde, riavvialo (sudo systemctl restart " + scambio.NomeServizio + ")"
	if sc.Esito == aggiorna.EsitoFallitoPrima {
		// L'aiutante ha riavviato lui la versione attuale, che passa l'eccezione del giornale con «fallito-prima».
		riavvia = "L'aiutante l'ha già riavviato: se GestRip non risponde, riavvialo (sudo systemctl restart " +
			scambio.NomeServizio + ")"
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("torna-indietro non fatto, GestRip è rimasto alla "+
		"versione %s con i suoi dati: %s. %s. Si può riprovare il torna-indietro", a.programma, visibile(motivo), riavvia)}
}

// datiTornaIndietro è la frase sui dati messi da parte dal torna-indietro ("" se non ce ne sono).
func datiTornaIndietro(sc aggiorna.Scambio) string {
	if sc.DatiNuovi == "" {
		return ""
	}
	return " Il database e i media com'erano prima del torna-indietro non sono persi: sono in " + visibile(sc.DatiNuovi) +
		", non cancellarli."
}

// aggiornamentoDaDisfare controlla, senza toccare niente, che si possa tornare indietro: l'ultima operazione del
// giornale è un «aggiornamento» riuscito verso questo programma con un id, oppure (revisione della 214, riprova) uno o
// più «torna-indietro» chiusi «fallita con ritorno pulito» da questo programma alla stessa versione di prima, dietro i
// quali lo storico del giornale ha proprio quell'aggiornamento; il file di stato dell'aiutante dice «riuscito» per
// quell'id, dalla stessa versione di prima a questa, oppure «fallito»/«fallito-prima» di un torna-indietro con quel
// riferimento, da questa alla versione di prima, senza dati messi da parte; releases/<di prima> c'è; la copia del
// database di prima scambio-prima/<id>/gestrip.db c'è con i controlli dell'aiutante (file normale di chi lancia,
// nessun permesso per gruppo e altri, non vuota, niente -wal o -journal accanto, nessun collegamento simbolico).
// L'aiutante li rifà da root (il giornale no: è dell'utente del servizio).
func (a *ambienteAggiorna) aggiornamentoDaDisfare() (aggiornamentoFatto, error) {
	dati := filepath.Dir(a.db)
	let := giornale.Leggi(dati)
	if let.Stato.Fermo() {
		return aggiornamentoFatto{}, fmt.Errorf("il giornale delle operazioni ferma GestRip (%s): prima il tecnico lo "+
			"controlla (gestrip giornale stato). Non ho toccato niente", let.Stato)
	}
	r, err := a.aggiornamentoNelGiornale(dati, let)
	if err != nil {
		return aggiornamentoFatto{}, err
	}
	if r.A != a.programma || !aggiorna.IdValido(r.Id) || r.Iniziata == nil {
		return aggiornamentoFatto{}, fmt.Errorf("l'ultimo aggiornamento del giornale (%s) non ha portato a questa versione "+
			"(%s) o non ha un id. Non ho toccato niente", cosaEra(r), a.programma)
	}
	s, presente, err := aggiorna.LeggiStato(a.fileStato)
	if err != nil {
		return aggiornamentoFatto{}, fmt.Errorf("non riesco a leggere il file di stato dell'aiutante: %w. Non ho toccato niente", err)
	}
	u := s.UltimoScambio
	if presente && u.Riferimento == r.Id && (u.Esito == aggiorna.EsitoRientrato || u.Esito == aggiorna.EsitoRientroInCorso) {
		// Slice 214b (D-225): dopo il rientro la copia non c'è più e la versione di prima non ha risposto.
		return aggiornamentoFatto{}, fmt.Errorf("il torna-indietro di prima da %s è già tornato alla versione attuale "+
			"(«%s»: la versione %s non rispondeva; il database provato da lei è in %s): il torna-indietro non si riprova, "+
			"serve il tecnico. Non ho toccato niente", cosaEra(r), visibile(u.Esito), visibile(r.Da),
			visibile(filepath.Join(u.DatiNuovi, scambio.CartellaPrimaProvata)))
	}
	riuscito := u.Id == r.Id && u.Esito == aggiorna.EsitoRiuscito && u.A == r.A && u.Da == r.Da
	riprova := u.Riferimento == r.Id && (u.Esito == aggiorna.EsitoFallito || u.Esito == aggiorna.EsitoFallitoPrima) &&
		u.DatiNuovi == "" && u.Da == r.A && u.A == r.Da
	if !presente || (!riuscito && !riprova) {
		return aggiornamentoFatto{}, fmt.Errorf("il file di stato dell'aiutante non conferma l'aggiornamento riuscito %s "+
			"(dice: «%s» per %s, da %s a %s%s). Non ho toccato niente", cosaEra(r), visibile(u.Esito), visibile(u.Id),
			visibile(u.Da), visibile(u.A), datiTornaIndietro(u))
	}
	rel := filepath.Join(a.radice, aggiorna.CartellaReleases, r.Da)
	if fi, err := os.Lstat(rel); err != nil || !fi.IsDir() {
		return aggiornamentoFatto{}, fmt.Errorf("la versione di prima non è più installata (%s non c'è o non è una cartella "+
			"vera): il ritorno si fa a mano con il tecnico. Non ho toccato niente", rel)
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
		return fmt.Errorf("si torna indietro solo dall'ultimo aggiornamento riuscito, un passo solo: l'ultima operazione "+
			"del giornale non lo è (%s). Non ho toccato niente", cosa)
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
		return nil, fmt.Errorf("lo storico del giornale non si legge (%w): il torna-indietro di prima non si può "+
			"collegare al suo aggiornamento. Non ho toccato niente", err)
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
	for _, c := range []string{filepath.Dir(cartella), cartella} {
		if fi, err := os.Lstat(c); err != nil || !fi.IsDir() {
			return fmt.Errorf("la copia del database di prima dell'aggiornamento non c'è (%s non c'è o non è una cartella "+
				"vera): il ritorno si fa a mano con il tecnico. Non ho toccato niente", c)
		}
	}
	f := filepath.Join(cartella, scambio.NomeDatabase)
	fi, err := os.Lstat(f)
	if err != nil {
		return fmt.Errorf("la copia del database di prima dell'aggiornamento non c'è (%s): il ritorno si fa a mano con il "+
			"tecnico. Non ho toccato niente", f)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.Mode().IsRegular() || !ok || int64(st.Uid) != int64(a.uid()) || fi.Mode().Perm()&0o077 != 0 || fi.Size() == 0 {
		return fmt.Errorf("la copia del database di prima %s non va (deve essere un file normale dell'utente del servizio, "+
			"non vuoto, senza permessi per gruppo e altri; un collegamento simbolico non va). Non ho toccato niente", f)
	}
	for _, v := range []string{"-wal", "-journal"} {
		if _, err := os.Lstat(f + v); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("accanto alla copia del database di prima c'è %s: la copia deve essere un file solo. Non ho "+
				"toccato niente", f+v)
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
		return fmt.Errorf("la copia del database di prima %s non si legge: %w. Non ho toccato niente", f, err)
	}
	defer func() { _ = h.Close() }() // solo lettura
	if st, err := h.Stat(); err != nil || !st.Mode().IsRegular() || !os.SameFile(st, fi) {
		return fmt.Errorf("la copia del database di prima %s è cambiata durante il controllo. Non ho toccato niente", f)
	}
	b := make([]byte, scambio.LunghezzaIntestazione)
	n, err := io.ReadFull(h, b)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("la copia del database di prima %s non si legge: %w. Non ho toccato niente", f, err)
	}
	if scambio.IntestazioneInWAL(b[:n]) {
		return fmt.Errorf("la copia del database di prima %s è in modalità WAL: è stata aperta da un programma dopo la "+
			"copia e non è più la copia di prima; il ritorno si fa a mano con il tecnico. Non ho toccato niente", f)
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
	fmt.Fprintf(&b, "Per farlo davvero: gestrip torna-indietro -conferma %s\nNon ho toccato niente.\n", parolaTornaIndietro)
	return b.String()
}

// fuoriOrarioTorna è il rifiuto per il negozio aperto o che apre fra poco (slice 215a, T2: con il margine).
func fuoriOrarioTorna(f aggiorna.Finestra) string { return testoFinestra(f, "torna indietro") }
