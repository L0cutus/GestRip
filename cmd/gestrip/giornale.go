package main

// Il giornale delle operazioni dalla console e all'avvio di serve (slice 210, D-207; voce OPS-22). Il pacchetto è
// internal/giornale; qui ci sono i testi: quello per il titolare quando serve non parte, l'avviso nel registro,
// gestrip giornale stato e gestrip giornale risolvi.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/versione"
)

// dbDiDefault è il database di sempre (lo stesso default di -db degli altri comandi).
const dbDiDefault = "/var/lib/gestrip/gestrip.db"

// parolaRisolto è la parola di conferma di gestrip giornale risolvi, maiuscole esatte.
const parolaRisolto = "RISOLTO"

// lunghezzaNota è il massimo di caratteri della nota di risolvi.
const lunghezzaNota = 500

// opzioniGiornale sono le opzioni di gestrip giornale.
type opzioniGiornale struct {
	Azione   string // stato o risolvi
	DB       string // il giornale sta nella cartella del database
	Conferma string
	Nota     string
}

// errUsoGiornale è un'opzione sbagliata: main esce con 2.
var errUsoGiornale = errors.New("uso: gestrip giornale stato [-db FILE] | gestrip giornale risolvi -conferma " + parolaRisolto +
	" [-nota \"COSA HAI FATTO\"] [-db FILE]")

// errConfermaGiornale: la parola di conferma di risolvi non è RISOLTO.
var errConfermaGiornale = errors.New("la parola di conferma è " + parolaRisolto + ", tutta in maiuscolo (-conferma " +
	parolaRisolto + "): non ho fatto niente, il giornale è com'era")

func opzioniDiGiornale(args []string) (opzioniGiornale, error) {
	if len(args) == 0 || (args[0] != "stato" && args[0] != "risolvi") {
		return opzioniGiornale{}, errUsoGiornale
	}
	o := opzioniGiornale{Azione: args[0]}
	fl := flag.NewFlagSet("giornale "+o.Azione, flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	fl.StringVar(&o.DB, "db", dbDiDefault, "file del database (il giornale sta nella sua cartella)")
	if o.Azione == "risolvi" {
		fl.StringVar(&o.Conferma, "conferma", "", "la parola "+parolaRisolto+", per sbloccare dopo aver controllato")
		fl.StringVar(&o.Nota, "nota", "", "cosa ha controllato o rimesso a posto chi ti aiuta con GestRip (facoltativa)")
	}
	if err := fl.Parse(args[1:]); err != nil || fl.NArg() != 0 || strings.TrimSpace(o.DB) == "" {
		return opzioniGiornale{}, errUsoGiornale
	}
	if utf8.RuneCountInString(o.Nota) > lunghezzaNota || !utf8.ValidString(o.Nota) ||
		strings.IndexFunc(o.Nota, daNascondere) >= 0 {
		return opzioniGiornale{}, fmt.Errorf("%w (la nota sta su una riga, al più %d caratteri)", errUsoGiornale, lunghezzaNota)
	}
	var err error
	if o.DB, err = percorsoDelDatabase(o.DB); err != nil {
		return opzioniGiornale{}, err
	}
	return o, nil
}

// comandoGiornale è gestrip giornale: stato legge e basta; risolvi, solo con la parola RISOLTO, prende il lucchetto
// delle operazioni e, se l'aiutante non sta lavorando, sblocca a mano (giornale.Risolvi).
func comandoGiornale(o opzioniGiornale, out io.Writer, orologio clock.Orologio) error {
	dati := filepath.Dir(o.DB)
	if o.Azione == "stato" {
		// Con un -db collegamento si leggerebbe il giornale della cartella sbagliata (slice 223).
		if err := dbNonCollegamento(o.DB); err != nil {
			return err
		}
		_, err := io.WriteString(out, descriviStato(giornale.Leggi(dati), o.DB))
		return err
	}
	if o.Conferma != parolaRisolto {
		return errConfermaGiornale
	}
	// Giornale e lucchetto sono dell'utente del servizio (D-220 G): root li renderebbe suoi e serve non li leggerebbe.
	// Root prima del -db collegamento, come nella guardia comune.
	if err := rifiutaRoot(); err != nil {
		return err
	}
	// Con un -db collegamento si sbloccherebbe il giornale della cartella sbagliata (slice 223).
	if err := dbNonCollegamento(o.DB); err != nil {
		return err
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		return err
	}
	defer func() { _ = l.Rilascia() }() // il lavoro è già scritto e reso durevole da Risolvi
	if err := aiutanteFermo(dati, o.DB); err != nil {
		return err
	}
	r, err := giornale.Risolvi(l, orologio, strings.TrimSpace(o.Nota))
	if err != nil {
		if errors.Is(err, giornale.ErrNienteDaRisolvere) {
			return fmt.Errorf("%w: non ho fatto niente", err)
		}
		return err
	}
	_, err = fmt.Fprintf(out, "Giornale risolto a mano il %s.\n"+
		"Il giornale di prima («%s») è conservato così com'era in %s.\n"+
		"Ora nessuna operazione è in sospeso: GestRip può ripartire.\n",
		quando(r.Quando), visibile(r.StatoPrima), filepath.Join(dati, visibile(r.Storico)))
	return err
}

// aiutanteAlLavoro è un aggancio per i test.
var aiutanteAlLavoro = scambio.AiutanteAlLavoro

// aiutanteFermo rifiuta risolvi, con il lucchetto delle operazioni già preso, se l'aiutante sta ancora lavorando nella cartella della
// macchina, qualunque sia il nome del file in -db: dati è la cartella da cui si sono presi giornale e lucchetto, db serve solo ai messaggi
// (voce 76, slice 283): il comando può essere morto e lui no, e senza il giornale fermo passerebbe tutto mentre sposta i
// dati. Nella ripresa tiene il lucchetto dell'aggiornamento; nel giro normale lo sa solo systemd. Se parte subito dopo non fa danni:
// senza il comando fa solo la ripresa, e i casi che spostano i dati vogliono anche il lucchetto che ha risolvi.
func aiutanteFermo(dati, db string) error {
	if !èLaCartellaDellaMacchina(dati) {
		return nil
	}
	lavora := giornale.AggiornamentoInCorso(dati)
	if !lavora {
		var err error
		if lavora, err = aiutanteAlLavoro(context.Background()); err != nil {
			return fmt.Errorf("non riesco a sapere se l'aiutante dello scambio sta lavorando (%w): non ho fatto niente. Riprova fra "+
				"poco; se resta così riavvia il PC e ricontrolla con «%s»", err, comandoStato(db))
		}
	}
	if lavora {
		return fmt.Errorf("l'aiutante dello scambio sta ancora lavorando, anche per più di un'ora: non ho fatto niente. Aspetta che "+
			"«systemctl is-active %s» dica «inactive» o «failed», poi ricontrolla con «%s»", scambio.NomeAiutante, comandoStato(db))
	}
	return nil
}

// controllaGiornale è il controllo del giornale all'avvio di serve: con un giornale che ferma dà l'errore per il
// titolare (serve non parte); con uno che non ferma scrive al più una riga su avvisi; senza giornale non fa niente
// e non scrive niente. Non crea file.
func controllaGiornale(db string, avvisi io.Writer) error {
	return controllaGiornaleCon(db, avvisi, versione.Versione, scambio.FileStato)
}

// controllaGiornaleCon è controllaGiornale con la versione di questo programma e il file di stato dell'aiutante
// dello scambio dati (i test li cambiano). Un giornale «in corso» non ferma solo nell'eccezione della D-207 per
// l'aggiornamento (eccezioneDellAggiornamento).
func controllaGiornaleCon(db string, avvisi io.Writer, programma, fileStato string) error {
	return controllaLettura(giornale.Leggi(filepath.Dir(db)), db, avvisi, programma, fileStato)
}

// controllaLettura è controllaGiornaleCon su un giornale già letto.
func controllaLettura(let giornale.Lettura, db string, avvisi io.Writer, programma, fileStato string) error {
	if ok, perché := eccezioneDellAggiornamento(let, programma, fileStato); ok {
		chi := "la versione nuova"
		switch {
		case let.Reg.Operazione == operazioneTornaIndietro && let.Reg.Da == programma:
			chi = "la versione attuale"
		case let.Reg.A != programma || let.Reg.Operazione == operazioneTornaIndietro:
			chi = "la versione di prima"
		}
		_, _ = fmt.Fprintf(avvisi, "gestrip: giornale delle operazioni: %s al passo «%s»: parto, sono %s (%s)\n",
			cosaEra(let.Reg), visibile(let.Reg.Passi[let.Reg.Passo-1]), chi, perché)
		return nil
	}
	if let.Stato.Fermo() {
		return messaggioFermo(let, db)
	}
	if r := let.Reg; r != nil {
		switch let.Stato {
		case giornale.Riuscita:
			_, _ = fmt.Fprintf(avvisi, "gestrip: giornale delle operazioni: l'ultima operazione (%s) è riuscita il %s\n",
				cosaEra(r), quandoPtr(r.Finita))
		case giornale.FallitaConRitorno:
			_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: giornale delle operazioni: l'ultima operazione (%s) è fallita il %s "+
				"ed è tornata indietro pulita alla versione di prima (errore: %s)\n", cosaEra(r), quandoPtr(r.Finita), visibile(r.Errore))
		case giornale.RisoltaAMano:
			_, _ = fmt.Fprintf(avvisi, "gestrip: giornale delle operazioni: nessuna operazione in sospeso (l'ultima è stata "+
				"risolta a mano il %s; il giornale di prima è in %s)\n", quando(r.Risolta.Quando), visibile(r.Risolta.Storico))
		}
	}
	if len(let.Temporanei) > 0 {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: giornale delle operazioni: nella cartella dei dati è rimasto un file "+
			"temporaneo del giornale (%s), da una scrittura mai finita: %s\n", visibile(strings.Join(let.Temporanei, ", ")),
			valeCosa(let))
	}
	return nil
}

// eccezioneDellAggiornamento è l'eccezione della D-207 per serve (D-214, D-220 punto 8): la versione nuova che
// l'aiutante dello scambio avvia mentre gestrip aggiorna aspetta parte anche con il giornale «in corso», ma solo se
// valgono tutte insieme:
//   - stato InCorso e il lucchetto dell'aggiornamento tenuto da un processo vivo (giornale.AggiornamentoInCorso): il
//     lucchetto delle operazioni da solo non basta, lo tengono anche restore, import, conferma-ripristino e risolvi
//     (dopo un aggiorna ucciso non devono far passare serve); dopo un blackout il giornale è «interrotta» e
//     l'eccezione non vale (risposta B);
//   - operazione «aggiornamento», passo corrente «avvio e controllo», un id valido nel giornale;
//   - la versione nuova (arrivo = questo programma): il file di stato dell'aiutante per QUELL'id non dice niente o
//     dice «riuscito», o dalla 283 «prova-in-corso», che l'aiutante scrive appena current è durevole («cambio-in-corso»,
//     prima, ferma tutte e due; niente scritto lo lascia solo un aiutante di prima della 283) (risposta A; dalla 212 anche «ritornato» e «fallito-prima» la fermano: il database è quello di
//     prima o non è mai stata avviata): file assente → vale; illeggibile (anche senza permessi) → non vale; un esito
//     con un altro id → non conta;
//   - la versione di prima (partenza = questo programma, slice 212, D-220 stretta, D-222): il file di stato per
//     QUELL'id dice esplicitamente «ritorno-in-corso» o «ritornato» (database di prima rimesso) o «fallito-prima»
//     (database mai toccato).
//     Con «fallito», un altro id, file assente o illeggibile non vale: mai la vecchia sui dati già cambiati (D-204).
//
// Con l'operazione «torna-indietro» (slice 214, D-224) vale eccezioneDelTornaIndietro; le regole dell'aggiornamento
// restano queste. Il secondo valore dice perché vale, per la riga negli avvisi.
func eccezioneDellAggiornamento(let giornale.Lettura, programma, fileStato string) (bool, string) {
	r := let.Reg
	if let.Stato != giornale.InCorso || !giornale.AggiornamentoInCorso(filepath.Dir(let.Percorso)) || r == nil ||
		r.Passo < 1 || r.Passo > len(r.Passi) || !aggiorna.IdValido(r.Id) {
		return false, ""
	}
	if r.Operazione == operazioneTornaIndietro {
		return eccezioneDelTornaIndietro(r, programma, fileStato)
	}
	if r.Operazione != operazioneAggiornamento || r.Passi[r.Passo-1] != passoAvvio || (r.A != programma && r.Da != programma) {
		return false, ""
	}
	s, presente, err := aggiorna.LeggiStato(fileStato)
	if err != nil {
		return false, ""
	}
	suo := presente && s.UltimoScambio.Id == r.Id
	if r.A != programma { // la versione di prima
		switch {
		case suo && s.UltimoScambio.Esito == aggiorna.EsitoRitornoInCorso:
			return true, "l'aiutante ha rimesso il database di prima e mi sta controllando («ritorno-in-corso»)"
		case suo && s.UltimoScambio.Esito == aggiorna.EsitoRitornato:
			return true, "l'aiutante ha rimesso il database di prima («ritornato»)"
		case suo && s.UltimoScambio.Esito == aggiorna.EsitoFallitoPrima:
			return true, "l'aiutante si è fermato prima dello scambio, database mai toccato («fallito-prima»)"
		}
		return false, ""
	}
	switch {
	case !presente:
		return true, "nessun esito dell'aiutante ancora scritto"
	case suo && s.UltimoScambio.Esito == aggiorna.EsitoProvaInCorso:
		return true, "l'aiutante ha cambiato versione e mi sta controllando («prova-in-corso»)"
	case suo && s.UltimoScambio.Esito != aggiorna.EsitoRiuscito:
		return false, ""
	}
	return true, "l'aiutante non ha scritto un esito di fallimento per questo aggiornamento"
}

// eccezioneDelTornaIndietro è l'eccezione della D-207 per gestrip torna-indietro (slice 214, D-224), con le condizioni
// comuni già controllate (in corso, lucchetto dell'aggiornamento tenuto, passo valido, id valido): parte solo la
// versione di prima (arrivo del giornale = questo programma), solo al passo «ritorno e controllo» e solo se il file di
// stato per QUELL'id dice «ritorno-in-corso» o «ritornato» (database di prima già rimesso). La versione attuale (Da)
// per quell'id riparte SOLO se il file di stato dice esplicitamente «fallito-prima» (l'aiutante non ha toccato né
// database né current e la riavvia lui, D-224 corretta) o «rientro-in-corso»/«rientrato» (slice 214b, D-225: la
// versione di prima non rispondeva, l'aiutante ha rimesso il database dell'attuale e current e la avvia lui); con ogni
// altro esito, stato assente, illeggibile o di un altro id resta ferma: dallo stop dell'aiutante il database può
// essere già quello di prima. La versione di prima non parte mai con gli esiti del rientro.
func eccezioneDelTornaIndietro(r *giornale.Registrazione, programma, fileStato string) (bool, string) {
	if r.Passi[r.Passo-1] != passoRitorno || r.A == r.Da || (r.A != programma && r.Da != programma) {
		return false, ""
	}
	s, presente, err := aggiorna.LeggiStato(fileStato)
	if err != nil || !presente || s.UltimoScambio.Id != r.Id {
		return false, ""
	}
	e := s.UltimoScambio.Esito
	switch {
	case r.Da == programma && e == aggiorna.EsitoFallitoPrima:
		return true, "torna-indietro non fatto: l'aiutante non ha toccato niente e mi riavvia («fallito-prima»)"
	case r.Da == programma && e == aggiorna.EsitoRientroInCorso:
		return true, "torna-indietro: la versione di prima non risponde, l'aiutante ha rimesso i miei dati e mi sta " +
			"controllando («rientro-in-corso»)"
	case r.Da == programma && e == aggiorna.EsitoRientrato:
		return true, "torna-indietro: la versione di prima non risponde, l'aiutante ha rimesso i miei dati («rientrato»)"
	case r.A == programma && e == aggiorna.EsitoRitornoInCorso:
		return true, "torna-indietro: l'aiutante ha rimesso il database di prima e mi sta controllando («ritorno-in-corso»)"
	case r.A == programma && e == aggiorna.EsitoRitornato:
		return true, "torna-indietro: l'aiutante ha rimesso il database di prima («ritornato»)"
	}
	return false, ""
}

// messaggioFermo è il testo per il titolare del negozio quando serve non parte per il giornale: cosa era in corso, a
// che passo, che GestRip non tocca i dati, chi chiamare e il comando esatto.
func messaggioFermo(let giornale.Lettura, db string) error {
	var b strings.Builder
	r := let.Reg
	nonTocca := "GestRip non riparte da solo e non tocca i dati finché non controlla chi ti aiuta.\n"
	riaccendere := "Spegnere e riaccendere non serve: il messaggio resterà questo.\n"
	switch let.Stato {
	case giornale.InCorso:
		b.WriteString("GestRip non parte: in questo momento è in corso un'operazione di manutenzione del programma.\n")
		fmt.Fprintf(&b, "Cosa è in corso: %s, iniziato il %s.\n", cosaEra(r), quandoPtr(r.Iniziata))
		fmt.Fprintf(&b, "A che punto è: %s.\n", aCheePasso(r))
		b.WriteString("Cosa fare: non spegnere il computer. Aspetta qualche minuto (per esempio 10 minuti) e riprova. Se il " +
			"messaggio resta uguale, chiama chi ti aiuta con GestRip: deve lanciare questo comando sul computer del negozio:\n")
		fmt.Fprintf(&b, "    %s\n", comandoStato(db))
		b.WriteString("Non cancellare né spostare file nella cartella di GestRip.")
		return errors.New(b.String())
	case giornale.Interrotta:
		b.WriteString("GestRip non parte: un'operazione di manutenzione del programma si è interrotta a metà, per esempio " +
			"per un blackout o uno spegnimento improvviso.\n")
		fmt.Fprintf(&b, "Cosa era in corso: %s, iniziato il %s.\n", cosaEra(r), quandoPtr(r.Iniziata))
		fmt.Fprintf(&b, "A che punto si è fermato: %s.\n", aCheePasso(r))
		if luoghiDellaMacchina(db) != nil &&
			(r.Operazione == giornale.OperazioneAggiornamento || r.Operazione == giornale.OperazioneTornaIndietro) {
			// Le sole operazioni che la ripresa sa controllare, sul database della macchina (slice 269): può ancora ripartire.
			nonTocca = "Da allora GestRip non tocca i dati.\n"
			riaccendere = "Se è appena mancata la corrente aspetta 20 minuti: GestRip controlla da solo se può ripartire. " +
				"Se il messaggio resta questo, chiama chi ti aiuta con GestRip: continuare a spegnere e riaccendere di solito non serve.\n"
		} else {
			nonTocca = "Da allora " + nonTocca
		}
	case giornale.FallitaSenzaRitorno:
		b.WriteString("GestRip non parte: un'operazione di manutenzione del programma non è riuscita e il ritorno alla " +
			"versione di prima non si è concluso del tutto.\n")
		fmt.Fprintf(&b, "Cosa era in corso: %s, iniziato il %s e fermato il %s.\n", cosaEra(r), quandoPtr(r.Iniziata),
			quandoPtr(r.Finita))
		fmt.Fprintf(&b, "A che punto si è fermato: %s.\n", aCheePasso(r))
	default: // illeggibile, o uno stato sconosciuto
		b.WriteString("GestRip non parte: il giornale delle operazioni (il file dove GestRip annota gli aggiornamenti) è " +
			"rovinato o incompleto, quindi non posso sapere se un aggiornamento si è interrotto a metà.\n")
	}
	b.WriteString(nonTocca)
	b.WriteString(riaccendere)
	b.WriteString("Cosa fare: chiama chi ti aiuta con GestRip: deve lanciare questo comando sul computer del negozio:\n")
	fmt.Fprintf(&b, "    %s\n", comandoStato(db))
	b.WriteString("Non cancellare né spostare file nella cartella di GestRip.\n")
	b.WriteString("Sarà lui a decidere come rimettere a posto.")
	return errors.New(b.String())
}

// descriviStato è l'uscita di gestrip giornale stato.
func descriviStato(let giornale.Lettura, db string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Giornale delle operazioni: %s\n", let.Percorso)
	blocca := " (non blocca l'avvio di GestRip)"
	if let.Stato.Fermo() {
		blocca = " (GestRip non parte finché non si risolve)"
	}
	switch let.Stato {
	case giornale.Nessuna:
		b.WriteString("Stato: nessuna operazione (il giornale non c'è): niente in sospeso\n")
	case giornale.RisoltaAMano:
		b.WriteString("Stato: risolta a mano: nessuna operazione in sospeso" + blocca + "\n")
	case giornale.InCorso:
		b.WriteString("Stato: in corso" + blocca + "\n  Un processo tiene adesso il lucchetto delle operazioni: il lavoro " +
			"non è finito.\n")
	case giornale.Interrotta:
		b.WriteString("Stato: interrotta" + blocca + "\n  L'operazione ha scritto l'intenzione ma non l'esito: si è fermata a " +
			"metà (blackout, spegnimento, processo ucciso o disco pieno).\n")
	case giornale.Illeggibile:
		fmt.Fprintf(&b, "Stato: giornale illeggibile%s\n  Problema: %s\n", blocca, visibile(let.Problema))
	default:
		fmt.Fprintf(&b, "Stato: %s%s\n", let.Stato, blocca)
	}
	if r := let.Reg; r != nil && r.Risolta != nil {
		fmt.Fprintf(&b, "Risolta a mano il: %s\n", quando(r.Risolta.Quando))
		fmt.Fprintf(&b, "Stato di prima: %s\n", visibile(r.Risolta.StatoPrima))
		fmt.Fprintf(&b, "Giornale di prima: %s\n", filepath.Join(filepath.Dir(let.Percorso), visibile(r.Risolta.Storico)))
		if r.Risolta.Nota != "" {
			fmt.Fprintf(&b, "Nota: %s\n", visibile(r.Risolta.Nota))
		}
	} else if r != nil {
		fmt.Fprintf(&b, "Operazione: %s\n", cosaEra(r))
		fmt.Fprintf(&b, "Iniziata: %s\n", quandoPtr(r.Iniziata))
		b.WriteString("Passi:\n")
		for i, p := range r.Passi {
			n := i + 1
			segno, cosa := "   ", "non iniziato"
			switch {
			case n < r.Passo:
				cosa = "fatto"
			case n == r.Passo && r.Esito == giornale.EsitoRiuscita:
				cosa = "fatto"
			case n == r.Passo && r.Esito != "":
				segno, cosa = " → ", "ultimo passo iniziato"
			case n == r.Passo:
				segno, cosa = " → ", "iniziato, senza esito"
			case r.Esito != "":
				cosa = "non fatto"
			}
			fmt.Fprintf(&b, "%s%d. %s: %s\n", segno, n, visibile(p), cosa)
		}
		if r.Esito == "" {
			b.WriteString("Esito: nessuno\n")
		} else {
			fmt.Fprintf(&b, "Esito: %s, il %s\n", let.Stato, quandoPtr(r.Finita))
		}
		if r.Errore != "" {
			fmt.Fprintf(&b, "Errore: %s\n", visibile(r.Errore))
		}
	}
	if len(let.Temporanei) > 0 {
		fmt.Fprintf(&b, "File temporanei rimasti da una scrittura mai finita: %s (%s)\n",
			visibile(strings.Join(let.Temporanei, ", ")), valeCosa(let))
	}
	if let.Stato.Fermo() && let.Stato != giornale.InCorso {
		b.WriteString("Per sbloccare, solo dopo aver controllato e rimesso a posto a mano (il giornale di prima resta " +
			"conservato accanto):\n")
		fmt.Fprintf(&b, "    gestrip giornale risolvi -conferma %s [-nota \"COSA HAI FATTO\"]%s\n", parolaRisolto,
			conDB(db))
	}
	return b.String()
}

// conDB è « -db FILE» da aggiungere ai comandi suggeriti quando il database non è quello di sempre; vuota con
// quello di sempre.
func conDB(db string) string {
	if db == dbDiDefault {
		return ""
	}
	return " -db " + virgolette(db)
}

// comandoStato è il comando esatto da dare al tecnico.
func comandoStato(db string) string { return "gestrip giornale stato" + conDB(db) }

// virgolette mette fra apici un percorso con spazi o caratteri della shell, per copiarlo così com'è.
func virgolette(p string) string {
	if p != "" && strings.IndexFunc(p, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("/._-+,", r))
	}) < 0 {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

// cosaEra descrive l'operazione: «aggiornamento da 1.4.0 a 1.5.0».
func cosaEra(r *giornale.Registrazione) string {
	s := r.Operazione
	if r.Da != "" {
		s += " da " + r.Da
	}
	if r.A != "" {
		s += " a " + r.A
	}
	return visibile(s)
}

// aCheePasso dice il passo corrente: «passo 2 di 3, «cambio di versione»».
func aCheePasso(r *giornale.Registrazione) string {
	if r.Passo == 0 {
		return fmt.Sprintf("prima del primo passo (nessuno dei %d passi era iniziato)", len(r.Passi))
	}
	return fmt.Sprintf("passo %d di %d, «%s»", r.Passo, len(r.Passi), visibile(r.Passi[r.Passo-1]))
}

func quando(t time.Time) string { return clock.Formatta(t, "02/01/2006 alle 15:04") }

func quandoPtr(t *time.Time) string {
	if t == nil {
		return "(data sconosciuta)"
	}
	return quando(*t)
}

// valeCosa dice che cosa conta al posto dei temporanei rimasti.
func valeCosa(let giornale.Lettura) string {
	if let.Stato == giornale.Nessuna {
		return "è ignorato: nessuna operazione era iniziata"
	}
	return "è ignorato, vale " + giornale.NomeGiornale
}

// daNascondere sono i caratteri che non vanno mai sul terminale o nel registro così come sono: di controllo, di
// formato (Cf: bidi come U+202E, spazi di larghezza zero) e i separatori di riga e di paragrafo (U+2028, U+2029).
func daNascondere(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
}

// visibile rende visibili come \uXXXX i caratteri di daNascondere e i byte non UTF-8 (come \xHH) di un testo letto
// dal giornale, prima che arrivi sul terminale o nel registro.
func visibile(s string) string {
	if utf8.ValidString(s) && strings.IndexFunc(s, daNascondere) < 0 {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); {
		c, n := utf8.DecodeRuneInString(s[i:])
		switch {
		case c == utf8.RuneError && n == 1:
			fmt.Fprintf(&b, "\\x%02x", s[i])
		case daNascondere(c):
			fmt.Fprintf(&b, "\\u%04x", c)
		default:
			b.WriteString(s[i : i+n])
		}
		i += n
	}
	return b.String()
}
