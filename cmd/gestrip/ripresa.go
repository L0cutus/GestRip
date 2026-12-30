package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// All'avvio serve prova a chiudere da solo un aggiornamento o un torna-indietro interrotto (slice 269, D-264, D-266, voci 55
// e 56). Quattro casi soli:
//   - l'aiutante ha già scritto l'esito finale di quell'operazione e current è dove l'esito dice: si scrive la fine nel
//     giornale e si parte;
//   - current è ancora la versione di partenza: si chiede all'aiutante di controllare che il database non sia mai stato
//     toccato («riprendi»). Se lo conferma scrive l'esito e riavvia serve, che ricade nel primo caso;
//   - un ritorno cominciato e non finito (ritornoDaFinire, slice 276): la stessa richiesta, e l'aiutante lo finisce se il
//     database di prima è già al suo posto;
//   - la versione nuova era in prova quando tutto si è interrotto (provaDaFinire, slice 280): la stessa richiesta, e l'aiutante la
//     riavvia e la controlla.
// In ogni altro caso non si fa niente e vale il fermo di sempre (controllaGiornale).

// luoghiRipresa sono i percorsi della ripresa; i test ne passano di finti.
type luoghiRipresa struct {
	radice, richieste, segno string
	accensione               func() (string, error)
	integro                  func(context.Context, string) error // il controllo del database (db.Integro)
}

// tempoIntegro è il tempo massimo del controllo del database prima di dire che i dati ci sono tutti: GestRip intanto non risponde.
const tempoIntegro = time.Minute

// cartellaDellaMacchina è un aggancio per i test.
var cartellaDellaMacchina = scambio.CartellaDati

// èLaCartellaDellaMacchina: dati è la cartella dei dati della macchina, anche vista da un collegamento. Se le cartelle non si possono
// confrontare vale il percorso scritto.
func èLaCartellaDellaMacchina(dati string) bool {
	p, err := filepath.Abs(dati)
	if err != nil {
		return false
	}
	if p == cartellaDellaMacchina {
		return true
	}
	sua, errS := os.Stat(p)
	vera, errV := os.Stat(cartellaDellaMacchina)
	return errS == nil && errV == nil && os.SameFile(sua, vera)
}

// luoghiDellaMacchina vale solo per il database della macchina: un serve su un'altra cartella (sviluppo, banco, copia
// isolata) o su un altro file della stessa cartella (un negozio finto, slice 268) non parla con l'aiutante e non chiude il
// giornale, che è del negozio. Un collegamento al file non vale: db.Apri lo rifiuta.
func luoghiDellaMacchina(percorso string) *luoghiRipresa {
	// Il nome si guarda sul percorso ripulito, come lo apre db.Apri: «gestrip.db/.» è lo stesso file.
	if p, err := filepath.Abs(percorso); err != nil || filepath.Base(p) != scambio.NomeDatabase || !èLaCartellaDellaMacchina(filepath.Dir(p)) {
		return nil
	}
	return &luoghiRipresa{radice: scambio.Radice, richieste: scambio.CartellaRichiesta, segno: scambio.FileRipresa,
		accensione: scambio.Accensione, integro: db.Integro}
}

// inizioRichiusa apre il motivo nel giornale di un'operazione chiusa così: la pagina «Aggiornamenti» lo riconosce.
const inizioRichiusa = "Si è interrotto, di solito perché è mancata la corrente. "

// chiusura è la fine da scrivere nel giornale per un esito dell'aiutante.
type chiusura struct {
	current string // dove deve essere current
	esito   giornale.Esito
	testo   string
}

// versioneFuoriPosto ferma serve se questo programma non è la versione corrente, anche a giornale chiuso o senza giornale (slice 283,
// D-285). L'eccezione della D-207 si fida dei due lucchetti tenuti, ma nella ripresa quello dell'aggiornamento lo tiene
// l'aiutante e quello del giornale può averlo un altro comando: senza questo controllo una versione lanciata a mano da
// releases partirebbe sui dati di un'altra. Lo stesso una nuova partita da fuori che si sveglia dopo il ritorno, a giornale chiuso
// (voce 74). Nel giro normale serve parte sempre da current. Se current manca del tutto (posa a mano) si parte, con una riga negli
// avvisi, ma mai con un'operazione senza esito. Un altro giornale che ferma lo dice controllaLettura, subito dopo.
func versioneFuoriPosto(let giornale.Lettura, programma string, l *luoghiRipresa, avvisi io.Writer) error {
	if l == nil {
		return nil
	}
	r := let.Reg
	senzaEsito := r != nil && r.Esito == "" && r.Risolta == nil && (r.Operazione == operazioneAggiornamento || r.Operazione == operazioneTornaIndietro)
	if !senzaEsito && let.Stato.Fermo() {
		return nil
	}
	c, err := aggiorna.Corrente(l.radice)
	switch {
	case errors.Is(err, aggiorna.ErrNessunaCorrente) && !senzaEsito:
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: in %s manca il collegamento %s: non so qual è la versione in uso, parto lo stesso (%s)\n",
			l.radice, aggiorna.NomeCorrente, programma)
		return nil
	case err != nil:
		return fmt.Errorf("la versione in uso non si legge: GestRip non parte: %w", err)
	case c.String() != programma:
		return fmt.Errorf("questa è la versione %s, ma quella in uso è la %s: GestRip non parte, per non aprire i dati con la versione "+
			"sbagliata. Si avvia con «sudo systemctl start %s»", programma, c, strings.TrimSuffix(scambio.NomeServizio, ".service"))
	}
	return nil
}

// èLaCorrente: programma è la versione corrente. Fuori dal database della macchina (l nil) non c'è niente da confrontare.
func èLaCorrente(programma string, l *luoghiRipresa) bool {
	if l == nil {
		return true
	}
	c, err := aggiorna.Corrente(l.radice)
	return err == nil && c.String() == programma
}

// esitoCoerente: l'esito parla proprio dell'operazione r, con tutti i campi che l'aiutante scrive per lei.
func esitoCoerente(r *giornale.Registrazione, sc aggiorna.Scambio) bool {
	return sc.Id == r.Id && sc.Da == r.Da && sc.A == r.A && (sc.Riferimento != "") == (r.Operazione == operazioneTornaIndietro) &&
		(sc.Esito != aggiorna.EsitoFallitoPrima || sc.DatiNuovi == "")
}

// chiusuraPer dice come si chiude l'operazione r con quell'esito dell'aiutante; falso se l'esito non è finale o non basta.
func chiusuraPer(r *giornale.Registrazione, esito string) (chiusura, bool) {
	pulita, bene := giornale.EsitoFallitaConRitorno, giornale.EsitoRiuscita
	switch r.Operazione {
	case operazioneAggiornamento:
		switch esito {
		case aggiorna.EsitoRiuscito:
			return chiusura{r.A, bene, "L'aggiornamento però era già finito bene: GestRip è alla versione " + r.A + "."}, true
		case aggiorna.EsitoRitornato:
			return chiusura{r.Da, pulita, "La versione " + r.A + " non rispondeva e GestRip era già tornato alla " + r.Da +
				" con i dati di prima dell'aggiornamento."}, true
		case aggiorna.EsitoFallitoPrima:
			return chiusura{r.Da, pulita, "L'aggiornamento non è stato fatto: GestRip è rimasto alla versione " + r.Da +
				" e i dati non sono stati toccati. Si può riprovare."}, true
		}
	case operazioneTornaIndietro:
		switch esito {
		case aggiorna.EsitoRitornato:
			return chiusura{r.A, bene, "Il ritorno però era già finito bene: GestRip è alla versione " + r.A + "."}, true
		case aggiorna.EsitoRientrato:
			return chiusura{r.Da, pulita, "La versione " + r.A + " non rispondeva e GestRip era già tornato alla " + r.Da +
				" con i suoi dati. Il ritorno non si riprova: serve chi ti aiuta con GestRip."}, true
		case aggiorna.EsitoFallitoPrima:
			return chiusura{r.Da, pulita, "Il ritorno non è stato fatto: GestRip è rimasto alla versione " + r.Da +
				" e i dati non sono stati toccati. Si può riprovare."}, true
		}
	}
	return chiusura{}, false
}

// riprendiAllAvvio fa quello che si può per un giornale «interrotta». Non dà errori: quello che non va è una riga negli
// avvisi, e poi decide controllaGiornale come sempre. daRifare: fra poco può riuscire (il giornale o i download tenuti da un altro
// comando, una scrittura non riuscita, uno stop durante il controllo del database). Allora serve esce e systemd riprova, invece di
// restare con la pagina di blocco (277).
func riprendiAllAvvio(ctx context.Context, percorso string, avvisi io.Writer, programma, fileStato string, l *luoghiRipresa, o clock.Orologio) (daRifare bool) {
	if l == nil {
		return false
	}
	// Lo stesso percorso ripulito di luoghiDellaMacchina e di db.Apri: con «link/..» il sistema guarderebbe un altro file.
	percorso, err := filepath.Abs(percorso)
	if err != nil {
		return false
	}
	dati := filepath.Dir(percorso)
	let := giornale.Leggi(dati)
	if let.Stato == giornale.InCorso {
		return true // se il comando finisce o muore adesso, qui non si è chiesto niente
	}
	r := let.Reg
	if let.Stato != giornale.Interrotta || !aggiorna.IdValido(r.Id) || r.Da == r.A ||
		(r.Operazione != operazioneAggiornamento && r.Operazione != operazioneTornaIndietro) {
		return false
	}
	dillo := func(formato string, a ...any) {
		_, _ = fmt.Fprintf(avvisi, "gestrip: operazione interrotta: "+formato+"\n", a...)
	}
	c, err := aggiorna.Corrente(l.radice)
	if err != nil {
		dillo("versione corrente illeggibile: %v", err)
		return false
	}
	if c.String() != programma {
		return false
	}
	s, presente, err := aggiorna.LeggiStato(fileStato)
	if err != nil {
		dillo("stato dell'aiutante illeggibile: %v", err)
		return false
	}
	suo := presente && s.UltimoScambio.Id == r.Id
	if suo {
		if ch, ok := chiusuraPer(r, s.UltimoScambio.Esito); ok {
			if !esitoCoerente(r, s.UltimoScambio) {
				dillo("l'esito «%s» nello stato non corrisponde all'operazione del giornale: non la chiudo", s.UltimoScambio.Esito)
				return false
			}
			if ch.current != programma {
				dillo("l'esito è «%s» ma la versione corrente è %s: non la chiudo", s.UltimoScambio.Esito, programma)
				return false
			}
			// Un database che manca non è un'operazione finita: db.Apri ne creerebbe uno vuoto.
			if fi, err := os.Lstat(percorso); err != nil || !fi.Mode().IsRegular() {
				dillo("il database non è al suo posto: non la chiudo")
				return false
			}
			integro := false
			if provaFinita(s.UltimoScambio) {
				// Nessuno usa il database: la versione nuova si è chiusa e l'aiutante ha lasciato i lucchetti. Un database rovinato qui
				// non ferma la chiusura: subito dopo ferma serve, che riusa questo esito (slice 288).
				err := l.controllaDatabase(ctx, percorso)
				switch {
				case ctx.Err() != nil:
					return true // uno stop: si chiude al prossimo avvio
				case errors.Is(err, db.ErrRovinato):
					dillo("ATTENZIONE: il database %s è rovinato, va controllato: %v", percorso, err)
				case err != nil:
					dillo("il controllo del database non è riuscito, non so se è intero: %v", err)
				}
				integro = err == nil
			}
			ch.testo = fraseDiChiusura(r, s.UltimoScambio, ch, integro)
			if err := chiudiInterrotta(dati, fileStato, r, s.UltimoScambio, ch, avvisi, o); err != nil {
				dillo("non riesco a chiuderla: %v", err)
				return true
			}
			dillo("chiusa (%s). %s", cosaEra(r), ch.testo)
			return false
		}
	}
	ritorno := suo && ritornoDaFinire(r, s.UltimoScambio.Esito, programma)
	fallitoPulito := suo && s.UltimoScambio.Esito == aggiorna.EsitoFallito && s.UltimoScambio.DatiNuovi == ""
	// Slice 283: nessuno dei due dice dati spostati. Con «cambio-in-corso» la nuova non ha mai potuto partire, quindi se current è ancora
	// la partenza il database non è stato toccato; con «prova-in-corso» e la partenza non si sa come ci si è arrivati: resta fermo.
	cambio := suo && s.UltimoScambio.Esito == aggiorna.EsitoCambioInCorso && r.Operazione == operazioneAggiornamento
	inProva := suo && s.UltimoScambio.Esito == aggiorna.EsitoProvaInCorso
	prova := (!suo || cambio || inProva) && provaDaFinire(r, programma)
	if !ritorno && !prova && (r.Da != programma || (suo && !fallitoPulito && !cambio)) {
		return false
	}
	chiesto, err := chiediRipresa(l, dati, r.Id)
	switch {
	case err != nil:
		dillo("non riesco a chiedere il controllo all'aiutante: %v", err)
		return true
	case chiesto && ritorno:
		dillo("ho chiesto all'aiutante di controllare com'è rimasto il disco e, se può, di finire il ritorno; se ci riesce GestRip " +
			"riparte da solo fra poco")
	case chiesto && prova:
		dillo("ho chiesto all'aiutante di controllare com'è rimasto il disco e, se può, di finire la prova della versione %s; se risponde "+
			"GestRip riparte da solo fra poco", r.A)
	case chiesto:
		dillo("ho chiesto all'aiutante di controllare che i dati non siano stati toccati; se è così GestRip riparte da solo fra poco")
	}
	return false
}

func (l *luoghiRipresa) controllaDatabase(ctx context.Context, percorso string) error {
	ctx, annulla := context.WithTimeout(ctx, tempoIntegro)
	defer annulla()
	return l.integro(ctx, percorso)
}

// provaDaFinire: current è già la versione nuova dell'aggiornamento all'ultimo passo. Che l'aiutante non abbia già
// deciso (niente, «cambio-in-corso» o «prova-in-corso» nello stato) lo guarda chi chiama.
func provaDaFinire(r *giornale.Registrazione, programma string) bool {
	return r.Operazione == operazioneAggiornamento && r.A == programma && r.Passo > 0 && r.Passo == len(r.Passi) && r.Passi[r.Passo-1] == passoAvvio
}

// inProvaAdesso: r è l'aggiornamento, ancora senza esito, che ha avviato questo programma per provarlo.
func inProvaAdesso(r *giornale.Registrazione, programma string) bool {
	return r != nil && r.Esito == "" && r.Risolta == nil && provaDaFinire(r, programma)
}

// ritornoDaFinire: il database può essere già stato spostato (slice 276), o non ancora («dati-in-movimento» di un
// torna-indietro, slice 274): quale dei due lo guarda l'aiutante. Con «dati-in-movimento» chiede la versione corrente, qualunque
// delle due sia, ma in un torna-indietro solo l'attuale: con current su quella di prima può essere un rientro cominciato. Con
// «ritorno-in-corso» chiede solo quella di prima.
func ritornoDaFinire(r *giornale.Registrazione, esito, programma string) bool {
	prima, torna := r.Da, r.Operazione == operazioneTornaIndietro
	if torna {
		prima = r.A
	}
	return (esito == aggiorna.EsitoDatiInMovimento && (programma == r.Da || (programma == r.A && !torna))) ||
		(esito == aggiorna.EsitoRitornoInCorso && programma == prima)
}

// chiediRipresa scrive la richiesta «riprendi», al più una volta per accensione del PC e mai sopra una che c'è già (la
// scrive con un collegamento, che non sovrascrive).
func chiediRipresa(l *luoghiRipresa, dati, id string) (bool, error) {
	acc, err := l.accensione()
	if err != nil {
		return false, err
	}
	if già, err := scambio.GiàTentata(l.segno, id, acc); err != nil || già {
		return false, err
	}
	if _, err := os.Lstat(filepath.Join(l.richieste, scambio.NomeRichiesta)); !errors.Is(err, fs.ErrNotExist) {
		return false, err // c'è già: la legge l'aiutante
	}
	// Dopo un aggiornamento da una versione che non conosceva il lucchetto il file può non esserci ancora (slice 285).
	if err := giornale.PreparaLucchettoServe(dati); err != nil {
		return false, err
	}
	scritta, err := scriviRichiesta(l.richieste, scambio.Richiesta{Tipo: scambio.TipoRiprendi, Id: id})
	if errors.Is(err, fs.ErrExist) {
		return false, nil
	}
	return scritta, err
}

// chiudiInterrotta scrive la fine nel giornale, sotto il suo lucchetto, se lo stato dice ancora l'esito già letto. Prima fa
// decadere la prenotazione di quella stessa operazione (blackout fra l'inizio del giornale e la sua rimozione): non deve
// ripartire da sola la notte dopo; una prenotazione diversa resta. Se non ci riesce non chiude. Se quella prenotazione c'è
// prende anche il lucchetto dei download, prima dell'altro come gestrip notte, che con quello in mano la legge e la
// riscrive; occupato: si riprova al prossimo avvio di serve.
func chiudiInterrotta(dati, fileStato string, r *giornale.Registrazione, sc aggiorna.Scambio, ch chiusura, avvisi io.Writer, o clock.Orologio) (err error) {
	file := prenotazione.Percorso(dati)
	sua := func() (letti []byte, p prenotazione.Prenotazione, _ bool, err error) {
		if letti, err = prenotazione.LeggiByte(file); err != nil || letti == nil {
			return nil, p, false, err
		}
		if p, err = prenotazione.Decodifica(letti); err != nil {
			// Illeggibile: gestrip notte non la esegue comunque.
			_, _ = fmt.Fprintf(avvisi, "gestrip: operazione interrotta: prenotazione illeggibile, la lascio com'è: %v\n", err)
			return nil, p, false, nil
		}
		return letti, p, p.Attiva() && prenotata(r, sc, p), nil
	}
	_, _, prima, err := sua()
	if err != nil {
		return err
	}
	if prima {
		ld, err := bloccaDownloadCreando(dati)
		if err != nil {
			return fmt.Errorf("c'è la sua prenotazione e la cartella dei download non si blocca: %w", err)
		}
		defer func() { _ = ld.Close() }() // solo il lucchetto
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, l.Rilascia()) }()
	op, err := giornale.Riprendi(l, o, r)
	if err != nil {
		return err
	}
	if s, presente, err := aggiorna.LeggiStato(fileStato); err != nil || !presente || s.UltimoScambio != sc {
		return errors.Join(errors.New("lo stato dell'aiutante è cambiato intanto"), err)
	}
	letti, p, adesso, err := sua()
	switch {
	case err != nil:
		return err
	case adesso && !prima:
		return errors.New("la sua prenotazione è comparsa intanto")
	case adesso:
		p.Decaduta = &prenotazione.Tentativo{Quando: o.Adesso(), Motivo: prenotazione.Motivo("l'operazione si è interrotta, " +
			"di solito perché è mancata la corrente: se serve ancora, prenota di nuovo")}
		if err := scriviSeUguale(file, letti, p); err != nil {
			return fmt.Errorf("prenotazione: %w", err)
		}
	}
	return op.Fine(ch.esito, ch.testo)
}

// prenotata dice se p è la prenotazione dell'operazione r, con l'esito sc: stesso tipo, stesse versioni, stesso riferimento.
func prenotata(r *giornale.Registrazione, sc aggiorna.Scambio, p prenotazione.Prenotazione) bool {
	if r.Operazione == operazioneTornaIndietro {
		return p.Operazione == prenotazione.OperazioneTornaIndietro && p.Attuale == r.Da && p.DiPrima == r.A &&
			p.Riferimento == sc.Riferimento
	}
	return p.Operazione == prenotazione.OperazioneAggiorna && p.Versione == r.A
}

// richiusaDaSola dà il testo per la pagina di un'operazione chiusa da chiudiInterrotta.
func richiusaDaSola(r *giornale.Registrazione) (string, bool) {
	return r.Errore, r.Esito != "" && (strings.HasPrefix(r.Errore, inizioRichiusa) || strings.Contains(r.Errore, ritornoFinito) || strings.Contains(r.Errore, tornatoDaSolo))
}
