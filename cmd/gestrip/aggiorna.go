package main

// gestrip aggiorna (slice 211c, D-220; T5.3, voce OPS-22): l'aggiornamento lanciato dal tecnico dalla console, come
// utente del servizio (mai root, D-214). Controlla il pacchetto, l'orario (D-215), fa un backup a caldo verificato
// sulla chiavetta, scrive la richiesta per l'aiutante root della 211b (gestrip scambio) e ne aspetta l'esito, tenendo
// il giornale delle operazioni (210) dall'inizio alla fine. Regole e ordine dei passi in docs/SVILUPPO.md,
// «gestrip aggiorna (slice 211c, D-220)».

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/jobs"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/segreti"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// Il giornale di un aggiornamento: nome dell'operazione e passi. Il passo «avvio e controllo» si scrive PRIMA della
// richiesta: da lì in poi l'aiutante può fermare la versione vecchia e avviare la nuova in ogni momento, e la nuova
// parte solo grazie all'eccezione della D-207 (giornale.go, eccezioneDellAggiornamento), che vuole proprio questo passo.
const (
	operazioneAggiornamento = giornale.OperazioneAggiornamento
	passoBackup             = "backup a caldo verificato"
	passoAvvio              = giornale.PassoAvvio
)

var passiAggiornamento = []string{passoBackup, passoAvvio}

// fasceDiApertura è l'orario di apertura del negozio per gestrip aggiorna (D-215, Stefano 18/12): 06:30–21:00, uguale
// per tutti i giorni aperti. Si installa fuori da queste fasce: dalle 21:00 alle 06:30 nei giorni aperti, a qualsiasi
// ora nei giorni chiusi. Fisso nel codice, nessuna impostazione (D-215). La fascia non attraversa la mezzanotte,
// quindi la «coda oltre la mezzanotte» di aggiorna.FuoriOrario (D-214) qui non ha effetto.
var fasceDiApertura = []aggiorna.Fascia{{Da: 6*time.Hour + 30*time.Minute, A: 21 * time.Hour}}

// tempoAttesaEsito è il tempo massimo d'attesa dell'esito dell'aiutante: 1 ora e 50 minuti. L'aiutante gira in
// gestrip-scambio.service con TimeoutStartSec=105min (scambio.TempoMassimoAiutante, deploy/), che contiene tutto il
// suo lavoro: verifica e copia del pacchetto, copia del database di prima, TempoAvvio (15 min) dell'attesa della
// nuova e, con il ritorno della 212, altri 15 per la vecchia, più TempoSystemctl (3 min) per ogni chiamata a
// systemctl. Dopo quel tetto systemd l'ha già fermato: 5 minuti in più coprono l'avvio della unit path e la scrittura
// dell'esito (un test lo tiene sopra il tetto). Una richiesta illeggibile si toglie senza esito (211b): senza questo
// tetto si aspetterebbe per sempre. Con il ritorno «ritornato» arriva prima dell'attesa della vecchia.
const tempoAttesaEsito = 110 * time.Minute

// intervalloAttesaEsito è la pausa fra due letture del file di stato durante l'attesa.
const intervalloAttesaEsito = 2 * time.Second

// Codici d'uscita di gestrip aggiorna (oltre a 0 riuscito e 2 uso sbagliato).
const (
	// uscitaNienteCambiato: rifiuto o fallimento con GestRip rimasto sulla versione di prima.
	uscitaNienteCambiato = 1
	// uscitaFermo: fallito dopo lo scambio, esito mai arrivato o attesa interrotta: GestRip resta fermo sul giornale
	// e serve il tecnico (gestrip giornale stato).
	uscitaFermo = 3
)

// erroreAggiorna è un errore di gestrip aggiorna con il suo codice d'uscita.
type erroreAggiorna struct {
	codice int
	err    error
}

func (e *erroreAggiorna) Error() string { return e.err.Error() }
func (e *erroreAggiorna) Unwrap() error { return e.err }

// codiceAggiorna è il codice d'uscita per l'errore di gestrip aggiorna (1 se non è un erroreAggiorna).
func codiceAggiorna(err error) int {
	var e *erroreAggiorna
	if errors.As(err, &e) {
		return e.codice
	}
	return uscitaNienteCambiato
}

func fermo(formato string, a ...any) error {
	return &erroreAggiorna{codice: uscitaFermo, err: fmt.Errorf(formato, a...)}
}

// errUsoAggiorna: argomenti sbagliati, main esce con 2.
var errUsoAggiorna = errors.New("uso: gestrip aggiorna CARTELLA   (la cartella del pacchetto di aggiornamento; se il nome " +
	"comincia con «-» scrivi ./-NOME)")

// errRoot: un comando che scrive nella cartella dei dati (database, secrets, giornale delle operazioni, lucchetti)
// lanciato da root (D-214, D-220 G, D-227). Qui il nome dell'utente del servizio dell'installazione (utenteDelServizio);
// i comandi della console (guardiaConsole) danno lo stesso testo con il proprietario vero della cartella dei dati, se
// non è root.
var errRoot = errors.New(testoRoot(utenteDelServizio))

// utenteDelServizio è il nome dell'utente del servizio che crea l'installazione (decisione C della T5.4, slice 225a:
// deploy/posa.sh, User= di gestrip.service e gestrip-notte.service; lo controlla un test). Il messaggio di root lo usa
// quando il proprietario vero della cartella dei dati non si sa.
const utenteDelServizio = "gestrip"

// testoRoot è il testo del rifiuto di root con utente nel comando da dare.
func testoRoot(utente string) string {
	return "questo comando non si lancia come root (né con sudo): lancialo come utente del servizio di GestRip, il " +
		"proprietario della cartella dei dati (sudo -u " + utente + " gestrip …), così database, secrets, giornale delle " +
		"operazioni e lucchetti restano suoi"
}

func chiavettaInutilizzabile(err error) error {
	if strings.HasSuffix(err.Error(), ".") {
		return fmt.Errorf("%w Non ho toccato niente", err)
	}
	return fmt.Errorf("la chiavetta dei backup non si può usare: %w. Non ho toccato niente", err)
}

// errChiavettaNonConfigurata: senza chiavetta dei backup niente aggiornamento (D-220 K).
var errChiavettaNonConfigurata = errors.New("la chiavetta dei backup non è configurata (backup_chiavetta nel file di " +
	"configurazione del PC): prima di aggiornare serve un backup verificato sulla chiavetta. Non ho toccato niente")

// uidEffettivo è l'utente effettivo del processo (un aggancio per i test: nessun test gira da root).
var uidEffettivo = os.Geteuid

// rifiutaRoot rifiuta root: restore, conferma-ripristino, import, giornale risolvi, aggiorna, torna-indietro, la copia
// per il ritorno e, dalla slice console (D-227, guardiaConsole), reset-link, primo-titolare, invito, esporta-dettati,
// backup, backup-remoto, prova-backup, verifica-backup, chiave-backup e chiave-sftp.
func rifiutaRoot() error {
	if uidEffettivo() == 0 {
		return errRoot
	}
	return nil
}

// cartellaDaAggiornare legge l'unico argomento di aggiorna: una cartella, non un'opzione.
func cartellaDaAggiornare(args []string) (string, error) {
	if len(args) != 1 || strings.TrimSpace(args[0]) == "" || strings.HasPrefix(args[0], "-") {
		return "", errUsoAggiorna
	}
	return args[0], nil
}

// ambienteAggiorna è tutto quello che aggiorna usa da fuori: nel programma i percorsi fissi e le funzioni vere, nei
// test cartelle temporanee e finti. Nessun percorso viene da opzioni o variabili d'ambiente: il giornale deve essere
// quello che legge serve, la richiesta quella che guarda gestrip-scambio.path.
type ambienteAggiorna struct {
	db, config string
	// regole sono quelle della lettura del file dell'apparecchio: vuote (quelle vere) nel programma, il catalogo dei
	// modelli di prova nei test (slice 260).
	regole                               apparecchio.Regole
	radice, fileStato, cartellaRichiesta string
	// fileRegistro è il registro dell'ultima richiesta dell'aiutante (slice 274): dice se l'ha rifiutata senza toccare niente.
	fileRegistro string
	// programma è la versione di questo binario (versione.Versione): la versione «da».
	programma string

	uid      func() int
	verifica func(cartella, corrente string) (pacchetto.Risultato, error)
	orologio clock.Orologio
	// backup fa il backup a caldo verificato sulla chiavetta, con il lucchetto dei backup già preso.
	backup        func(ctx context.Context, l *backup.Lucchetto, d *db.DB, chiavetta string, out io.Writer) error
	nuovoId       func() (string, error)
	ignoraSegnali func()
	// attesa e intervallo: tempoAttesaEsito e intervalloAttesaEsito nel programma. aspetta è clock.Aspetta.
	attesa, intervallo time.Duration
	aspetta            func(ctx context.Context, d time.Duration) bool
	// cronometro fa partire un cronometro monotono e ne dà il tempo trascorso (clock.Parti): la scadenza dell'attesa
	// non dipende dall'ora del sistema.
	cronometro func() func() time.Duration
	// controllaChiavetta è backup.ControllaChiavetta (montata, scrivibile, su dischi fisici separati dai dati).
	controllaChiavetta func(cartella, dati string) error
	// gidDi è il gruppo principale dell'utente uid secondo il database degli utenti (come l'aiutante della 211b).
	gidDi func(uid uint32) (uint32, error)
	// correnteDopoLoScambio legge current dopo un esito «fallito» (aggiorna.Corrente); togliRichiesta toglie la
	// richiesta rimasta dopo l'attesa scaduta (os.Remove); sincronizzaRichiesta rende durevole la cancellazione
	// (sincronizzaCartella, D-250). Agganci per i test sull'ordine.
	correnteDopoLoScambio func(radice string) (string, error)
	togliRichiesta        func(file string) error
	sincronizzaRichiesta  func(cartella string) error

	// Per gestrip notte (slice 213b, D-229); zero in gestrip aggiorna. downloadBloccato: il lucchetto della cartella
	// dei download lo tiene già chi chiama (notte, per tutto il giro), quindi esegui non lo riprende (un secondo flock
	// sulla stessa cartella sarebbe occupato). dopoInizia si chiama appena il giornale è iniziato, prima del backup:
	// un suo errore chiude il giornale «fallita con ritorno pulito» senza backup né richiesta.
	// tettoPrimaDellaRichiesta (0: nessuno) è il tempo massimo da inizio di esegui alla richiesta di scambio: oltre,
	// il backup si ferma e la richiesta non si scrive, così il TimeoutStartSec dell'unità non manda mai SIGTERM durante
	// l'attesa dell'esito (tettoPrimaDellaRichiestaNotte in notte.go).
	downloadBloccato         bool
	dopoInizia               func() error
	tettoPrimaDellaRichiesta time.Duration
	// chiavettaNotte è la sola chiavetta dei backup che gestrip-notte.service rende scrivibile (chiavettaDellUnità nel
	// programma): gestrip notte rimanda se backup_chiavetta dice un'altra cartella. aggiorna non la guarda.
	chiavettaNotte string
	// Per il ritorno prenotato di gestrip notte (slice 215b, D-231); nil per la console. tornaIndietro usa anche
	// dopoInizia e tettoPrimaDellaRichiesta come esegui (il lucchetto dei download lo tiene notte: tornaIndietro non lo
	// prende mai). controlloDelRitorno si chiama sotto i lucchetti, prima di iniziare il
	// giornale: ricontrolla che il ritorno sia quello prenotato e che la versione di prima dichiari il marcatore (una
	// *decadenza se no). finestra sostituisce la finestra della D-215 (finestraDelRitornoPrenotato).
	controlloDelRitorno func(ctx context.Context, rif aggiornamentoFatto) error
	finestra            func(adesso time.Time, r aggiorna.Regola) aggiorna.Finestra
}

// ambienteVeroAggiorna è l'ambiente di produzione.
func ambienteVeroAggiorna(programma string) *ambienteAggiorna {
	return &ambienteAggiorna{
		db: dbDiDefault, config: apparecchio.PercorsoConfigurazione,
		radice: scambio.Radice, fileStato: scambio.FileStato, cartellaRichiesta: scambio.CartellaRichiesta,
		fileRegistro: scambio.FileRegistro,
		programma:    programma, uid: uidEffettivo, verifica: pacchetto.VerificaConChiaviDelProgramma,
		orologio: clock.Sistema{}, backup: backupDellAggiornamento, nuovoId: idCasuale,
		ignoraSegnali: func() { signal.Ignore(syscall.SIGHUP, syscall.SIGINT) },
		attesa:        tempoAttesaEsito, intervallo: intervalloAttesaEsito, aspetta: clock.Aspetta,
		cronometro:         func() func() time.Duration { return clock.Parti().Trascorso },
		controllaChiavetta: backup.ControllaChiavetta, gidDi: gidDalDatabaseUtenti,
		correnteDopoLoScambio: func(radice string) (string, error) {
			c, err := aggiorna.Corrente(radice)
			return c.String(), err
		},
		togliRichiesta: os.Remove, sincronizzaRichiesta: sincronizzaCartella,
		chiavettaNotte: chiavettaDellUnità,
	}
}

// contestoDiAggiorna è il contesto del comando: SIGINT, SIGHUP e SIGTERM lo chiudono, quindi fermano aggiorna prima
// della richiesta di scambio. Da lì ignoraSegnali toglie SIGINT e SIGHUP (D-220 E): resta solo SIGTERM.
func contestoDiAggiorna() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
}

// gidDalDatabaseUtenti è il gruppo principale dell'utente uid secondo il database degli utenti (/etc/passwd), come
// fa l'aiutante della 211b.
func gidDalDatabaseUtenti(uid uint32) (uint32, error) {
	u, err := user.LookupId(strconv.FormatUint(uint64(uid), 10))
	if err != nil {
		return 0, err
	}
	g, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("gruppo %q non numerico", u.Gid)
	}
	return uint32(g), nil
}

// idCasuale è l'id della richiesta: 16 byte casuali in esadecimale minuscolo (aggiorna.IdValido).
func idCasuale() (string, error) {
	var b [aggiorna.LunghezzaId / 2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// apriDatabase è l'apertura del database di aggiorna e torna-indietro. Un aggancio per i test.
var apriDatabase = db.ApriEsistente

// backupDellAggiornamento è il giro dei backup di sempre (backup.Giro, lo stesso del comando gestrip backup e del
// notturno) sulla chiavetta configurata, con la verifica completa. Senza copia remota: serve il backup locale
// verificato prima dello scambio, la copia remota la fa il notturno. Riuscito con un errore dopo (la rotazione): il
// backup è buono e si va avanti, con l'avviso.
func backupDellAggiornamento(ctx context.Context, l *backup.Lucchetto, d *db.DB, chiavetta string, out io.Writer) error {
	g := backup.Giro{Lucchetto: l, DB: d, Archivio: media.Nuovo(media.CartellaDi(d.Percorso())), Chiavetta: chiavetta,
		Registro: orologioRegistro, Verifica: verificaArchivio,
		Dire: func(riga string) error { _, err := io.WriteString(out, riga); return err }}
	eg, err := g.Esegui(ctx)
	switch {
	case !eg.Riuscito && err == nil:
		return errors.New("backup non verificato")
	case !eg.Riuscito:
		return err
	case err != nil:
		_, _ = fmt.Fprintf(out, "ATTENZIONE: il backup è verificato, ma dopo qualcosa non è andato: %v\n", err)
	}
	return nil
}

// regolaDellOrario è la regola di aggiorna.FuoriOrario: i giorni di apertura della D-17 (jobs.giorni_apertura,
// letti con jobs.LeggiConfig) e le fasce fisse. Con la riga dei giorni assente, vuota o illeggibile per aggiorna
// sono aperti tutti i giorni (D-220 H: si installa solo di notte); il ripiego martedì–sabato dei lavori non cambia.
func regolaDellOrario(ctx context.Context, d *db.DB) (aggiorna.Regola, error) {
	c, err := jobs.LeggiConfig(ctx, d.Lettura)
	if err != nil {
		return aggiorna.Regola{}, fmt.Errorf("giorni di apertura: %w", err)
	}
	r := aggiorna.Regola{Fasce: fasceDiApertura}
	for g := range r.Giorni {
		r.Giorni[g] = !c.GiorniLetti() || c.Aperto(time.Weekday(g))
	}
	return r, nil
}

// fuoriOrario è il rifiuto per il negozio aperto o che apre fra poco.
func fuoriOrario(f aggiorna.Finestra) string { return testoFinestra(f, "aggiorna") }

// testoFinestra è il rifiuto di aggiorna e torna-indietro fuori dalla finestra (slice 215a, T2): il motivo, da quando
// si potrà rifare e la regola, con l'ultimo avvio della notte (l'apertura meno aggiorna.MargineApertura).
func testoFinestra(f aggiorna.Finestra, verbo string) string {
	s := f.Motivo
	if !f.Dalle.IsZero() {
		s += "; si potrà rifare " + aggiorna.FraseDalle(f.Dalle)
	}
	fa := fasceDiApertura[0]
	return fmt.Sprintf("%s: si %s dalle %s alle %s nei giorni di apertura, e nei giorni di chiusura fino a %s prima "+
		"dell'apertura del giorno dopo (l'attesa dell'esito e il rientro devono finire prima delle %s)", s, verbo,
		orarioDelGiorno(fa.A), orarioDelGiorno(fa.Da-aggiorna.MargineApertura), aggiorna.TestoDurata(aggiorna.MargineApertura),
		orarioDelGiorno(fa.Da))
}

// rimandato è il motivo nel giornale quando il negozio è aperto, o apre fra poco, dopo il backup.
func rimandato(f aggiorna.Finestra) string {
	if !f.Apre.IsZero() {
		return "rimandato: il negozio apre fra poco, nulla cambiato (il backup fatto resta; si può riprovare a negozio chiuso)"
	}
	return "rimandato: negozio aperto, nulla cambiato (il backup fatto resta; si può riprovare a negozio chiuso)"
}

// orarioDelGiorno è «hh:mm» di una distanza dalla mezzanotte.
func orarioDelGiorno(d time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(d/time.Hour), int(d%time.Hour/time.Minute))
}

// controllaCartellaRichiesta fa gli stessi controlli dell'aiutante della 211b (utenteDellaCartella in
// internal/scambio), così una richiesta che l'aiutante scarterebbe senza esito non si scrive nemmeno: la cartella della
// richiesta c'è, è una cartella vera (non un collegamento), non è scrivibile da gruppo e altri, è di chi lancia
// aggiorna (per l'aiutante è l'utente del servizio) e il gruppo principale di quell'utente non è root.
func (a *ambienteAggiorna) controllaCartellaRichiesta() error {
	fi, err := os.Lstat(a.cartellaRichiesta)
	if err != nil {
		return fmt.Errorf("la cartella dello scambio %s non c'è o non si legge (la prepara l'installazione): %w", a.cartellaRichiesta, err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok {
		return fmt.Errorf("%s non è una cartella vera (forse un collegamento): non la uso", a.cartellaRichiesta)
	}
	if int64(st.Uid) != int64(a.uid()) {
		return fmt.Errorf("gestrip aggiorna va lanciato dall'utente del servizio, il proprietario di %s (uid %d); "+
			"tu sei l'uid %d. Non ho toccato niente", a.cartellaRichiesta, st.Uid, a.uid())
	}
	if fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("la cartella dello scambio %s deve essere dell'utente del servizio e non scrivibile da gruppo e "+
			"altri (permessi %v): l'aiutante scarterebbe la richiesta. Non ho toccato niente", a.cartellaRichiesta, fi.Mode().Perm())
	}
	gid, err := a.gidDi(st.Uid)
	if err != nil {
		return fmt.Errorf("gruppo dell'utente del servizio (uid %d): %w. Non ho toccato niente", st.Uid, err)
	}
	if gid == 0 {
		return fmt.Errorf("l'utente del servizio (uid %d) ha il gruppo root: l'aiutante scarterebbe la richiesta. Non ho "+
			"toccato niente", st.Uid)
	}
	return nil
}

// controllaCartellaDati fa i controlli dell'aiutante sulla cartella del database (slice 212, controllaSpazio e
// apriCartellaDellUtente in internal/scambio): cartella vera (non un collegamento), di chi lancia aggiorna, non
// scrivibile da gruppo e altri. Senza, l'aiutante rifiuterebbe dopo il backup e il ritorno non si potrebbe fare.
func (a *ambienteAggiorna) controllaCartellaDati() error {
	dati := filepath.Dir(a.db)
	fi, err := os.Lstat(dati)
	if err != nil {
		return fmt.Errorf("la cartella dei dati %s non c'è o non si legge: %w. Non ho toccato niente", dati, err)
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !fi.IsDir() || !ok || int64(st.Uid) != int64(a.uid()) || fi.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("la cartella dei dati %s deve essere una cartella vera (non un collegamento) dell'utente del "+
			"servizio, non scrivibile da gruppo e altri (permessi %v): l'aiutante non potrebbe tornare indietro. Non ho "+
			"toccato niente", dati, fi.Mode().Perm())
	}
	return nil
}

// controllaCorrente rifiuta se la versione corrente non è quella di questo programma. comando è quello da rilanciare.
func (a *ambienteAggiorna) controllaCorrente(comando string) error {
	corrente, err := aggiorna.Corrente(a.radice)
	if err != nil {
		return fmt.Errorf("non riesco a leggere la versione corrente in %s: %w. Non ho toccato niente", a.radice, err)
	}
	if corrente.String() != a.programma {
		c := filepath.Join(a.radice, aggiorna.NomeCorrente)
		return fmt.Errorf("questo programma è la versione %s, ma la versione corrente è %s: lancia il gestrip di %s "+
			"(%s/bin/gestrip %s …). Non ho toccato niente", a.programma, corrente, c, c, comando)
	}
	return nil
}

// testoProgrammaDifettoso è il rifiuto di programmaNelPacchetto, con la versione del pacchetto. Senza punto finale e senza «Non ho
// toccato niente»: li aggiungono messaggioAggiorna e decadi; la pagina Aggiornamenti ci mette dopo la data.
const testoProgrammaDifettoso = "il pacchetto %s è difettoso: il programma che legge i dettati manca o non si può avviare. " +
	"Chiedi un pacchetto nuovo a chi ti aiuta con GestRip"

// programmaNelPacchetto rifiuta un pacchetto che lascerebbe GestRip senza il programma dell'estrazione dai dettati (slice 266, D-262).
// Se la configurazione lo prende da <radice>/current/, dopo lo scambio sarà quello del pacchetto: il manifest deve averlo, ed
// eseguibile, se no serve non parte (non eseguibile) o parte senza estrazione (assente). Vale anche se manca già adesso. In ogni altro
// caso non dice niente, perché un pacchetto buono non va mai rifiutato: nessuna estrazione, programma altrove, o un «..» nel percorso
// (current è un collegamento: togliendo il «..» dal testo si può finire in un posto diverso da quello che apre il kernel).
func programmaNelPacchetto(conf apparecchio.Configurazione, radice string, r pacchetto.Risultato) error {
	i := slices.IndexFunc(conf.Sidecar, func(c sidecar.Comando) bool { return c.Nome == apparecchio.SidecarEstrazione })
	if i < 0 || slices.Contains(strings.Split(conf.Sidecar[i].Programma, "/"), "..") {
		return nil
	}
	relativo, dentro := strings.CutPrefix(filepath.Clean(conf.Sidecar[i].Programma), filepath.Join(radice, aggiorna.NomeCorrente)+"/")
	if !dentro || slices.ContainsFunc(r.Manifest.File, func(f pacchetto.VoceFile) bool { return f.Percorso == relativo && f.Eseguibile }) {
		return nil
	}
	return &pacchetto.Rifiuto{Messaggio: fmt.Sprintf(testoProgrammaDifettoso, r.Versione)}
}

// esegui è gestrip aggiorna. Ordine (D-220):
//
//  1. rifiuti che non toccano niente: root, segreti nell'ambiente, cartella dello scambio (i controlli
//     dell'aiutante), current diversa dal binario lanciato, versione ritirata nei download (D-244), pacchetto (verifica
//     completa con le chiavi del programma),
//     ammissibilità con il massimo mai installato, programma dell'estrazione che nel pacchetto manca o non è eseguibile
//     (programmaNelPacchetto, D-262), chiavetta non configurata o non utilizzabile. Il database non si apre;
//  2. lucchetto del giornale (tenuto fino alla fine, attesa compresa), giornale non fermo, lucchetto dell'aggiornamento (solo
//     aggiorna, lo sonda l'eccezione di serve), stato dell'aiutante, di nuovo massimo e current, lucchetto dei backup;
//     poi si apre il database (slice 274): copia isolata, orario (D-215), richiesta già presente. Ancora rifiuti;
//  3. giornale: Inizia con l'id della richiesta; passo 1, backup a caldo verificato; lucchetto dei backup e
//     database lasciati;
//  4. di nuovo l'orario: con il negozio aperto si chiude «fallita con ritorno pulito» senza richiesta (il backup
//     resta);
//  5. passo 2, «avvio e controllo»; da qui SIGHUP e SIGINT sono ignorati; la richiesta per l'aiutante;
//  6. attesa dell'esito con l'id, al più a.attesa; esito → giornale (riuscita, fallita con o senza ritorno).
func (a *ambienteAggiorna) esegui(ctx context.Context, cartella string, out io.Writer) (err error) {
	if a.uid() == 0 {
		return errRoot
	}
	// ctxPrima vale fino alla richiesta di scambio (controlli e backup); l'attesa dell'esito usa ctx, che il tetto non
	// tocca: un'attesa interrotta lascerebbe GestRip fermo sul giornale.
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
	// Il binario lanciato deve essere quello della versione corrente: la versione «da» del giornale e il confronto
	// dopo un «fallito» la danno per tale.
	if err := a.controllaCorrente("aggiorna"); err != nil {
		return err
	}
	sorgente, err := filepath.Abs(cartella)
	if err != nil {
		return err
	}
	// Una versione scaricata da internet (slice 213): il lucchetto della cartella dei download, tenuto fino alla fine
	// (attesa dell'esito compresa), così il lavoro dei download non la pulisce mentre la si verifica e installa.
	// Con gestrip notte il lucchetto lo tiene già chi chiama (downloadBloccato).
	if !a.downloadBloccato {
		ld, ritirata, err := bloccaSeDownload(sorgente, cartellaDownload(filepath.Dir(a.db)))
		if err != nil {
			return err
		}
		if ld != nil {
			defer func() { _ = ld.Close() }() // solo il lucchetto
		}
		// Ritirata ma non ancora svuotata è un pacchetto intero, che la verifica accetterebbe (slice 244, D-244).
		if ritirata {
			return fmt.Errorf("la versione in %s è stata ritirata e non si installa. Aspetta il prossimo aggiornamento. "+
				"Non ho toccato niente", sorgente)
		}
	}
	r, err := a.verifica(sorgente, a.programma)
	if err != nil {
		return err
	}
	if _, _, err := aggiorna.LeggiStato(a.fileStato); err != nil {
		return fmt.Errorf("niente aggiornamento: %w. Non ho toccato niente", scambio.StatoNonLetto(a.fileStato, err))
	}
	massimo, err := aggiorna.MassimoInstallato(a.radice, a.fileStato)
	if err != nil {
		return fmt.Errorf("non riesco a sapere la versione più alta già installata, niente aggiornamento: %w", err)
	}
	// Il file dell'apparecchio si legge prima dell'ammissione: dà il canale della macchina (slice 213, D-223).
	conf, err := apparecchio.LeggiCon(a.config, a.regole)
	if err != nil {
		return fmt.Errorf("configurazione del PC: %w", err)
	}
	if conf.Assente {
		return fmt.Errorf("niente aggiornamento: %w. Non ho toccato niente", apparecchio.Mancante(a.config))
	}
	if err := aggiorna.Ammissibile(a.programma, massimo, conf.Canale(), r.Manifest); err != nil {
		return err
	}
	if err := programmaNelPacchetto(conf, a.radice, r); err != nil {
		return err
	}
	v := r.Versione.String()
	if strings.TrimSpace(conf.ChiavettaBackup) == "" {
		return errChiavettaNonConfigurata
	}
	if err := a.controllaChiavetta(conf.ChiavettaBackup, filepath.Dir(a.db)); err != nil {
		return chiavettaInutilizzabile(err)
	}
	dati := filepath.Dir(a.db)
	lg, err := giornale.Prendi(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, lg.Rilascia()) }() // dopo Fine: il lucchetto tiene tutto il giro
	if err := giornale.NonFermo(lg); err != nil {
		return err // prima del lucchetto dell'aggiornamento (vedi NonFermo)
	}
	// Il lucchetto dell'aggiornamento: lo tengono solo aggiorna e torna-indietro, ed è quello che sonda l'eccezione di serve. Preso dopo
	// quello del giornale, lasciato prima (i defer vanno all'indietro).
	la, err := giornale.PrendiAggiornamento(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, la.Rilascia()) }()
	// Dopo un'operazione ferma con i dati in movimento non se ne fa un'altra finché il tecnico non l'ha risolta (slice 274): il
	// controllo è lo stesso dell'aiutante. Uno stato che non si legge è un rifiuto: un attimo dopo potrebbe
	// leggersi, e nessuno avrebbe controllato.
	s, _, err := aggiorna.LeggiStato(a.fileStato)
	if err != nil {
		return fmt.Errorf("niente aggiornamento: %w. Non ho toccato niente", scambio.StatoNonLetto(a.fileStato, err))
	}
	if err := scambio.DatiInMovimento(dati, s.UltimoScambio); err != nil {
		return fmt.Errorf("niente aggiornamento: %w. Non ho toccato niente", err)
	}
	// Di nuovo sotto i lucchetti (slice 269): un altro aggiornamento finito nel frattempo può aver installato questa stessa
	// versione, e la ripresa dopo un blackout la crederebbe copiata da questo giro e mai usata.
	if massimo, err = aggiorna.MassimoInstallato(a.radice, a.fileStato); err != nil {
		return fmt.Errorf("non riesco a sapere la versione più alta già installata, niente aggiornamento: %w", err)
	}
	if err := aggiorna.Ammissibile(a.programma, massimo, conf.Canale(), r.Manifest); err != nil {
		return err
	}
	// E la versione corrente è ancora questa (slice 274): un altro giro può averla cambiata, e il giornale direbbe una partenza sbagliata.
	if err := a.controllaCorrente("aggiorna"); err != nil {
		return err
	}
	// Prima del lucchetto dei backup e di aprire (databaseNonVuoto).
	if err := errors.Join(databaseEsistente(a.db), databaseNonVuoto(a.db, false)); err != nil {
		return err
	}
	lb, err := backup.PrendiLucchetto(dati)
	if err != nil {
		return err
	}
	defer func() { _ = lb.Rilascia() }() // già rilasciato dopo il backup; la seconda volta non fa niente
	// Solo adesso si apre il database (slice 274): prima, l'aiutante di un altro comando poteva spostarlo in quel momento. Aprirlo ne
	// crea uno vuoto se manca, e cambia quello che c'è. Si chiude prima di lasciare i lucchetti.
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
	if f := aggiorna.FinestraDiScambio(a.orologio.Adesso(), regola, aggiorna.MargineApertura); !f.Si {
		return fmt.Errorf("adesso non si aggiorna: %s. Non ho toccato niente", fuoriOrario(f))
	}
	fileRichiesta := filepath.Join(a.cartellaRichiesta, scambio.NomeRichiesta)
	if _, err := os.Lstat(fileRichiesta); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("c'è già una richiesta di scambio in %s (un altro aggiornamento la sta aspettando, o è rimasta): "+
			"controlla con gestrip giornale stato prima di toglierla. Non ho toccato niente", fileRichiesta)
	}
	if err := giornale.PreparaLucchettoServe(filepath.Dir(a.db)); err != nil {
		return fmt.Errorf("%w. Non ho toccato niente", err) // senza, l'aiutante non sa se un altro serve usa i dati (slice 285)
	}
	id, err := a.nuovoId()
	if err != nil {
		return fmt.Errorf("id della richiesta: %w", err)
	}
	op, err := giornale.IniziaConId(lg, a.orologio, operazioneAggiornamento, a.programma, v, id, passiAggiornamento)
	if err != nil {
		return err
	}
	if a.dopoInizia != nil {
		if err := a.dopoInizia(); err != nil {
			return a.chiudi(op, giornale.EsitoFallitaConRitorno, "prenotazione notturna non tolta, niente aggiornato", err)
		}
	}
	_, _ = fmt.Fprintf(out, "Aggiornamento da %s a %s: comincio dal backup sulla chiavetta.\n", a.programma, v)

	// Passo 1: il backup a caldo verificato. Niente è ancora cambiato: ogni fallimento qui è «con ritorno pulito».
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
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "backup non riuscito, niente aggiornato", errB)
	}
	_, _ = fmt.Fprintln(out, "Backup verificato.")

	// Di nuovo l'orario (D-220 J): il backup può durare. Il backup fatto resta.
	// Dalla slice 215a (T2) anche con il margine prima dell'apertura.
	if f := aggiorna.FinestraDiScambio(a.orologio.Adesso(), regola, aggiorna.MargineApertura); !f.Si {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, rimandato(f), errors.New(fuoriOrario(f)))
	}
	if err := interrottoPrima(ctxPrima); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "interrotto prima della richiesta di scambio", err)
	}

	// Passo 2: da qui l'aiutante può fermare la vecchia e avviare la nuova in ogni momento.
	if err := op.Passo(2); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "giornale non scritto al passo dell'avvio, niente richiesta", err)
	}
	a.ignoraSegnali()
	// Un SIGINT o un SIGHUP arrivato prima di ignoraSegnali, o un SIGTERM, ha già chiuso il contesto: niente richiesta.
	// Con gestrip notte anche il tetto prima della richiesta.
	if err := interrottoPrima(ctxPrima); err != nil {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "interrotto prima della richiesta di scambio", err)
	}
	ric := scambio.Richiesta{Id: id, Versione: v, Sorgente: sorgente}
	scritta, errR := scriviRichiesta(a.cartellaRichiesta, ric)
	if !scritta {
		return a.chiudi(op, giornale.EsitoFallitaConRitorno, "richiesta di scambio non scritta, niente aggiornato", errR)
	}
	if errR != nil {
		_, _ = fmt.Fprintf(out, "ATTENZIONE: la richiesta è scritta ma non resa durevole (%v): aspetto lo stesso.\n", errR)
	}
	_, _ = fmt.Fprintf(out, "Richiesta di scambio scritta: l'aiutante installa %s, ferma GestRip, fa una copia del "+
		"database, lo riavvia con la versione nuova e controlla che risponda (se non risponde, torna da solo alla "+
		"versione di prima con il database di prima).\n"+
		"Aspetto il suo esito, al più %s. Non spegnere il computer: Ctrl-C e la chiusura del terminale adesso sono ignorati.\n",
		v, durata(a.attesa))
	return a.aspettaEsito(ctx, op, id, fileRichiesta, out)
}

// errTettoPrimaDellaRichiesta è la causa del contesto di esegui quando passa tettoPrimaDellaRichiesta.
var errTettoPrimaDellaRichiesta = errors.New("passato il tempo massimo prima della richiesta di scambio (il backup è " +
	"durato troppo): niente richiesta, si riprova un'altra volta")

// interrottoPrima è l'errore del contesto prima della richiesta: il tetto di gestrip notte con il suo testo, il resto
// com'è (ctx.Err()).
func interrottoPrima(ctx context.Context) error {
	if errors.Is(context.Cause(ctx), errTettoPrimaDellaRichiesta) {
		return errTettoPrimaDellaRichiesta
	}
	return ctx.Err()
}

// aspettaEsito legge il file di stato dell'aiutante finché c'è un esito con l'id della richiesta, al più a.attesa, e
// lo scrive nel giornale. Un esito che non è «riuscito», o niente esito: «fallita senza ritorno» va nel giornale per
// prima cosa, prima di ogni altra azione (D-220 C): dopo un riavvio la versione nuova si ferma sul giornale senza
// migrare. Solo se current punta alla versione di prima l'esito è «fallita con ritorno pulito»: lo scambio non è
// avvenuto («fallito», «fallito-prima») o il ritorno della 212 ha rimesso database e current («ritornato»; l'aiutante
// cambia current solo dopo il database).
func (a *ambienteAggiorna) aspettaEsito(ctx context.Context, op *giornale.Operazione, id, fileRichiesta string, out io.Writer) error {
	sc, err := a.attendiEsito(ctx, op, id, fileRichiesta, "i dati scritti dalla versione nuova sono in ")
	if err != nil {
		return err
	}
	if sc.Esito == aggiorna.EsitoRiuscito {
		if err := op.Fine(giornale.EsitoRiuscita, ""); err != nil {
			return fermo("l'aiutante dice «riuscito», ma il giornale non si scrive: %w", err)
		}
		_, _ = fmt.Fprintf(out, "Aggiornamento riuscito: GestRip ora è alla versione %s e risponde.\n", sc.A)
		return nil
	}
	motivo := "l'aiutante dello scambio dice «" + sc.Esito + "»: " + sc.Messaggio
	c, errC := a.correnteDopoLoScambio(a.radice)
	if errC != nil || c != a.programma || strings.HasPrefix(sc.Messaggio, aggiorna.InizioCurrentIncerto) {
		if err := op.Fine(giornale.EsitoFallitaSenzaRitorno, motivo); err != nil {
			return fermo("%s; e il giornale non si scrive (%v): fermare GestRip a mano e chiamare chi segue lo sviluppo", motivo, err)
		}
		return fermo("aggiornamento non riuscito dopo il cambio di versione: %s.%s GestRip resta fermo con «fallita senza "+
			"ritorno» finché non controlla chi ti aiuta (gestrip giornale stato)", visibile(motivo), datiMessiDaParte(sc))
	}
	if err := op.Fine(giornale.EsitoFallitaConRitorno, motivo); err != nil {
		return fermo("%s; e il giornale non si scrive: %w", motivo, err)
	}
	if err := rifiutoAltroServe("aggiornamento non fatto", a.programma, sc); err != nil {
		return err
	}
	if sc.DatiNuovi != "" {
		// Il ritorno ha rimesso il database di prima («ritornato», o «fallito» se poi la vecchia non ha risposto):
		// dove sono i dati della nuova e i login annullati (D-171) li dice il campo, non il testo.
		riavvia := "Se GestRip non risponde, riavvialo"
		if sc.Esito == aggiorna.EsitoFallito {
			// Il motivo dice «servizio fermato», ma dopo averlo scritto l'aiutante prova a riaccenderlo (slice 278).
			riavvia = "L'aiutante può averlo già riacceso: se GestRip non risponde entro un minuto, riavvialo"
		}
		return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("aggiornamento non riuscito: la versione "+
			"%s non rispondeva e GestRip è tornato da solo alla versione %s con il database di prima (%s).%s %s "+
			"(sudo systemctl restart %s)", sc.A, a.programma, visibile(motivo),
			datiMessiDaParte(sc), riavvia, scambio.NomeServizio)}
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("aggiornamento non riuscito, GestRip è rimasto "+
		"alla versione %s: %s. Se GestRip non risponde, riavvialo (sudo systemctl restart %s)", a.programma, visibile(motivo),
		scambio.NomeServizio)}
}

// errAltroServe: l'aiutante non ha toccato niente perché un serve lanciato a mano tiene il database (slice 285, D-287). Dopo un riavvio del
// PC si può rifare uguale, e gestrip notte rimette la prenotazione.
var errAltroServe = errors.New(aggiorna.MotivoAltroServe)

// rifiutoAltroServe è l'errore del comando per quell'esito, nil per ogni altro. Il giornale è già chiuso.
func rifiutoAltroServe(cosa, programma string, sc aggiorna.Scambio) error {
	resto, suo := strings.CutPrefix(sc.Messaggio, aggiorna.MotivoAltroServe)
	if sc.Esito != aggiorna.EsitoFallitoPrima || !suo {
		return nil
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("%s, GestRip è rimasto alla versione %s: %w%s. Spegni e riaccendi "+
		"il computer, poi riprova", cosa, programma, errAltroServe, visibile(resto))}
}

// attendiEsito legge il file di stato dell'aiutante finché c'è un esito con l'id della richiesta, al più a.attesa
// (gestrip aggiorna e gestrip torna-indietro). «cambio-in-corso», «prova-in-corso», «dati-in-movimento», «ritorno-in-corso» e «rientro-in-corso»
// non sono esiti: si aspetta. Senza esito entro il tempo
// «fallita senza ritorno» va nel giornale per prima cosa, poi si toglie la richiesta rimasta e si fa
// l'fsync della sua cartella (D-250; uscita 3); un SIGTERM
// lascia il giornale senza esito (uscita 3). Un rifiuto nel registro dell'aiutante (slice 274) chiude subito «fallita con ritorno pulito»
// (uscita 1): vedi nienteCambiato e chiudiRifiutata. dove apre la frase sui dati messi da parte di un «ritorno-in-corso»
// rimasto.
func (a *ambienteAggiorna) attendiEsito(ctx context.Context, op *giornale.Operazione, id, fileRichiesta, dove string) (aggiorna.Scambio, error) {
	trascorso := a.cronometro()
	var ultimoErr error  // l'ultimo errore di lettura del file di stato, per il messaggio dell'attesa scaduta
	var datiNuovi string // da un «ritorno-in-corso» rimasto, per il messaggio dell'attesa scaduta
	var disco string     // la nota sul disco di un esito di transizione rimasto (slice 272), per il giornale e il messaggio
	var rientro string   // da un «rientro-in-corso» rimasto (slice 214b), per lo stesso messaggio
	var spostati string  // da un «dati-in-movimento» rimasto (slice 274), per lo stesso messaggio
	var cominciata bool  // nello stato c'è, o c'è stato, qualcosa di questa richiesta: il rifiuto nel registro non vale
	for {
		// Il registro si legge prima dello stato: un esito scritto nel frattempo vince.
		rifiuto, rifiutata := scambio.RifiutataSenzaToccare(a.fileRegistro, id)
		s, presente, err := aggiorna.LeggiStato(a.fileStato)
		cominciata = cominciata || (err == nil && s.UltimoScambio.Id == id)
		if err == nil && presente && s.UltimoScambio.Id == id && s.UltimoScambio.Esito != "" {
			// «ritorno-in-corso» non è un esito: l'aiutante sta controllando la versione di prima (D-222). Nemmeno
			// «rientro-in-corso»: ha rimesso l'attuale e la sta controllando (slice 214b, D-225), né «dati-in-movimento»: sta
			// spostando i database (slice 274, D-269), e viene anche dopo un «ritorno-in-corso».
			if strings.Contains(s.UltimoScambio.Messaggio, aggiorna.NotaDisco) {
				disco = "; ATTENZIONE: " + aggiorna.NotaDisco
			}
			switch s.UltimoScambio.Esito {
			case aggiorna.EsitoRitornoInCorso:
				datiNuovi, rientro, spostati = s.UltimoScambio.DatiNuovi, "", ""
			case aggiorna.EsitoRientroInCorso:
				datiNuovi, rientro, spostati = "", s.UltimoScambio.DatiNuovi, ""
			case aggiorna.EsitoDatiInMovimento:
				datiNuovi, rientro, spostati = "", "", s.UltimoScambio.DatiNuovi
			case aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso: // slice 283: sta cambiando versione, o controlla la nuova
			default:
				return s.UltimoScambio, nil
			}
		}
		if err != nil {
			ultimoErr = err
		}
		if rifiutata && !cominciata && a.nienteCambiato(fileRichiesta) {
			return aggiorna.Scambio{}, a.chiudiRifiutata(op, rifiuto)
		}
		if trascorso() >= a.attesa {
			// Per prima cosa il giornale; solo dopo si toglie la richiesta.
			errF := op.Fine(giornale.EsitoFallitaSenzaRitorno, "nessun esito dall'aiutante dello scambio entro "+durata(a.attesa)+disco)
			// Una richiesta mai letta non deve far partire uno scambio più tardi, a giornale già chiuso.
			errT := a.togliRichiesta(fileRichiesta)
			if errors.Is(errT, fs.ErrNotExist) {
				errT = nil
			}
			// Anche se la richiesta era già sparita: chi l'ha tolta può non aver reso durevole la cancellazione, e dopo un
			// blackout ricomparirebbe (D-250). Un solo tentativo, come nell'aiutante (D-247).
			if errT == nil {
				if errS := a.sincronizzaRichiesta(a.cartellaRichiesta); errS != nil {
					errT = fmt.Errorf("richiesta di scambio tolta, ma la cancellazione non è resa durevole (fsync della cartella): %w", errS)
				}
			}
			lettura := disco
			if ultimoErr != nil {
				lettura += "; ultima lettura del file di stato: " + ultimoErr.Error()
			}
			if datiNuovi != "" {
				lettura += "; l'aiutante aveva già rimesso il database di prima (tutti devono rifare il login), " + dove +
					visibile(datiNuovi) + ": non cancellarli"
			}
			if rientro != "" {
				// Dalla 274 i dati sono già al loro posto, ma una versione di prima lo scriveva prima di spostarli.
				lettura += "; la versione di prima non rispondeva e l'aiutante stava rimettendo la versione attuale con i " +
					"suoi dati (di solito già al loro posto, ma va controllato), che erano in " + visibile(rientro) + " (il database provato dalla versione di prima va in " +
					visibile(filepath.Join(rientro, scambio.CartellaPrimaProvata)) + "): non cancellare niente"
			}
			if spostati != "" {
				lettura += "; l'aiutante stava spostando i dati («" + aggiorna.EsitoDatiInMovimento + "») e non si sa quale database è " +
					"al suo posto. Possono anche non essere stati ancora spostati; quelli messi da parte sono, in tutto o in parte, in " + visibile(spostati) + ". Non cancellare niente"
			}
			return aggiorna.Scambio{}, fermo("nessun esito dall'aiutante dello scambio entro %s%s: GestRip resta fermo "+
				"finché non controlla chi ti aiuta (gestrip giornale stato)%s", durata(a.attesa), lettura, nota(errors.Join(errF, errT)))
		}
		if !a.aspetta(ctx, a.intervallo) {
			// Solo SIGTERM arriva qui (SIGHUP e SIGINT sono ignorati): il giornale resta senza esito, quindi
			// «interrotta» appena il lucchetto è libero, e al prossimo avvio decidono serve e l'aiutante (riprendiAllAvvio).
			return aggiorna.Scambio{}, fermo("attesa dell'esito interrotta: il giornale resta senza esito. Alla prossima " +
				"accensione GestRip prova a finire da solo; se resta fermo deve controllare chi ti aiuta (gestrip giornale stato)")
		}
	}
}

// nienteCambiato: current è ancora la versione di partenza e la richiesta non è di nuovo nella cartella. Che nessun altro giro la
// possa eseguire lo garantisce il registro dell'aiutante, non questo controllo. Nel dubbio no: si aspetta.
func (a *ambienteAggiorna) nienteCambiato(fileRichiesta string) bool {
	if _, err := os.Lstat(fileRichiesta); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	c, err := a.correnteDopoLoScambio(a.radice)
	return err == nil && c == a.programma
}

// chiudiRifiutata: l'aiutante ha tolto la richiesta e l'ha rifiutata senza toccare niente, ma non poteva scriverlo nello stato (slice
// 274). Come dopo l'attesa scaduta, prima il giornale e poi l'fsync della cartella della richiesta (D-250).
func (a *ambienteAggiorna) chiudiRifiutata(op *giornale.Operazione, motivo string) error {
	testo := "l'aiutante dello scambio ha rifiutato la richiesta senza toccare niente: " + motivo
	if err := op.Fine(giornale.EsitoFallitaConRitorno, testo); err != nil {
		return fermo("%s; e il giornale non si scrive (%w): GestRip non riparte finché non controlla chi ti aiuta "+
			"(gestrip giornale stato)", visibile(testo), err)
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: fmt.Errorf("richiesta rifiutata, GestRip non è stato toccato ed è "+
		"rimasto alla versione %s con i suoi dati: %s%s", a.programma, visibile(motivo), nota(a.sincronizzaRichiesta(a.cartellaRichiesta)))}
}

// datiIncerti: dove possono essere i dati lo dice già il messaggio dell'aiutante (slice 274), e una frase generica lo contraddirebbe.
const datiIncerti = " Non cancellare niente."

// datiMessiDaParte è la frase sui dati della nuova messi da parte dal ritorno ("" se non ce ne sono).
func datiMessiDaParte(sc aggiorna.Scambio) string {
	if strings.Contains(sc.Messaggio, aggiorna.NotaDatiIncerti) {
		return datiIncerti
	}
	if sc.DatiNuovi == "" {
		return ""
	}
	return " Tutti devono rifare il login. Le scritture fatte dalla versione nuova non sono perse: sono in " +
		visibile(sc.DatiNuovi) + ", non cancellarle."
}

// chiudi scrive l'esito e dà l'errore per chi ha lanciato il comando (uscita 1 con ritorno pulito, 3 senza).
func (a *ambienteAggiorna) chiudi(op *giornale.Operazione, e giornale.Esito, motivo string, causa error) error {
	testo := motivo
	if causa != nil {
		testo += ": " + causa.Error()
	}
	if err := op.Fine(e, testo); err != nil {
		return fermo("%s; e il giornale non si scrive (%v): GestRip non riparte finché non controlla chi ti aiuta "+
			"(gestrip giornale stato)", testo, err)
	}
	if e != giornale.EsitoFallitaConRitorno {
		return fermo("%s", testo)
	}
	return &erroreAggiorna{codice: uscitaNienteCambiato, err: errors.New(testo)}
}

func nota(err error) string {
	if err == nil {
		return ""
	}
	return " (inoltre: " + err.Error() + ")"
}

// durata scrive una durata in minuti («65 minuti»).
func durata(d time.Duration) string {
	if d < time.Minute {
		return d.String()
	}
	return fmt.Sprintf("%d minuti", int(d/time.Minute))
}

// scriviRichiesta scrive la richiesta in cartella/richiesta.json: temporaneo nella stessa cartella (0600, quindi non
// scrivibile da gruppo e altri come vuole l'aiutante), fsync, collegamento fisso sul nome della richiesta (mai sopra
// una richiesta che c'è già) e fsync della cartella. scritta dice se la richiesta è comparsa: da quel momento
// l'aiutante può partire, anche se dopo qualcosa fallisce (l'fsync della cartella).
func scriviRichiesta(cartella string, r scambio.Richiesta) (scritta bool, err error) {
	b, err := scambio.CodificaRichiesta(r)
	if err != nil {
		return false, err
	}
	f, err := os.CreateTemp(cartella, ".richiesta-*.tmp")
	if err != nil {
		return false, fmt.Errorf("richiesta di scambio: %w", err)
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }() // il temporaneo non serve più in nessun caso: la richiesta è il collegamento
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if errC := f.Close(); err == nil {
		err = errC
	}
	if err != nil {
		return false, fmt.Errorf("richiesta di scambio: %w", err)
	}
	if err := os.Link(tmp, filepath.Join(cartella, scambio.NomeRichiesta)); err != nil {
		return false, fmt.Errorf("richiesta di scambio: %w", err)
	}
	if err := sincronizzaCartella(cartella); err != nil {
		return true, fmt.Errorf("richiesta di scambio (fsync della cartella): %w", err)
	}
	return true, nil
}

// prendiLucchettoOperazioni prende il lucchetto del giornale delle operazioni nella cartella dei dati dati, per
// restore, import (D-220, punto 9) e guardiaConsole: solo il lucchetto, niente giornale. Con una cartella che non
// c'è non prende niente (nil, nil): su quella cartella non c'è nessuna installazione e nessun aggiornamento da
// escludere. Occupato: un rifiuto che lo dice.
func prendiLucchettoOperazioni(dati string) (*giornale.Lucchetto, error) {
	if _, err := os.Stat(dati); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	l, err := giornale.Prendi(dati)
	if errors.Is(err, giornale.ErrOccupato) {
		return nil, fmt.Errorf("%w (lucchetto delle operazioni in %s): non ho fatto niente", err, dati)
	}
	return l, err
}

// datiDellaMacchina è la cartella dei dati di serve e di aggiorna: restore prende lì il lucchetto delle operazioni
// (la sua cartella nuova non c'è ancora). Un aggancio per i test.
var datiDellaMacchina = filepath.Dir(dbDiDefault)

// statoDellaMacchina è il file di stato dell'aiutante per import e restore. Un aggancio per i test.
var statoDellaMacchina = scambio.FileStato

// rifiutaDatiInMovimento ferma import, con il lucchetto delle operazioni preso, dopo un'operazione rimasta con i dati in
// movimento e non risolta (slice 274, D-271; scambio.DatiInMovimento). Un file di stato che non si legge non lo ferma: import non
// lo scrive; si dice.
func rifiutaDatiInMovimento(avvisi io.Writer) error {
	s, _, err := aggiorna.LeggiStato(statoDellaMacchina)
	if err != nil {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: %s\n", visibile(scambio.StatoNonLetto(statoDellaMacchina, err).Error()))
		return nil
	}
	return scambio.DatiInMovimento(datiDellaMacchina, s.UltimoScambio)
}

// avvisaDatiInMovimento è lo stesso controllo per restore, che non si ferma mai (D-271): scrive in una cartella nuova o vuota e
// non tocca lo stato dell'aiutante. Dopo, però, gli aggiornamenti restano fermi: la procedura è in deploy/README.md.
func avvisaDatiInMovimento(avvisi io.Writer) {
	if err := rifiutaDatiInMovimento(avvisi); err != nil {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: %s. Il ripristino va avanti lo stesso, in una cartella nuova: finché "+
			"quell'operazione non risulta risolta anche lì, gli aggiornamenti restano fermi\n", visibile(err.Error()))
	}
}

// messaggioAggiorna è la riga per stderr: un rifiuto del pacchetto con le sue parole, il resto com'è.
func messaggioAggiorna(err error) string {
	var r *pacchetto.Rifiuto
	if errors.As(err, &r) {
		return pacchettoRifiutato(r) + ". Non ho toccato niente"
	}
	return err.Error()
}

// pacchettoRifiutato è il rifiuto senza la coda, per chi la aggiunge da sé (decadi).
func pacchettoRifiutato(r *pacchetto.Rifiuto) string { return "pacchetto rifiutato: " + r.Messaggio }
