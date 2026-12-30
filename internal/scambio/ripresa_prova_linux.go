//go:build linux

package scambio

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// La ripresa di un aggiornamento interrotto con la versione nuova già corrente e il database non ancora spostato (slice 280,
// D-269 parte C, D-280), quadro U5. Due casi:
//   - nessun esito: la nuova era in prova. Si finisce la prova, cioè la si riavvia e la si controlla. Se risponde l'aggiornamento è
//     riuscito e nessun dato si sposta; se no si torna indietro, ma solo se la nuova non si era mai aperta al negozio (NomeAperta) e
//     dopo il tempo della prova nessuno ha scritto nel database. Si guarda prima di riavviarla;
//   - «dati-in-movimento» e niente spostato: l'aiutante aveva già deciso di tornare, e da allora nessuna versione può partire. Si
//     finisce il ritorno.

const (
	// ripreseMassime: quante volte si riavvia la nuova dopo un'interruzione; poi si torna indietro, o ci si ferma.
	ripreseMassime = 3
	// margineProva: una scrittura nel database più tardi di così dall'inizio della prova vuol dire che si è lavorato. È TempoAvvio
	// più il tempo di fermarsi.
	margineProva = TempoAvvio + 5*time.Minute
	// margineMovimento: lo stesso dopo «dati-in-movimento», scritto a servizio già fermo.
	margineMovimento = 5 * time.Second
)

// segnoDi dà il segno della copia c.
func segnoDi(c infoFile) segnoCopia {
	return segnoCopia{Inode: c.ino, Byte: c.dimensione, Scritta: c.scritto.UTC()}
}

// segnaProva scrive il segno di un aggiornamento normale, subito prima di cambiare current.
func (a *ambiente) segnaProva(g *giro) error {
	acc, err := a.accensione()
	if err != nil {
		return err
	}
	return a.scriviSegno(NomeProva, segnoProva{Id: g.ric.Id, Da: g.da, A: g.ric.Versione, Accensione: acc, Quando: a.adesso(), RitornoPermesso: true, Copia: segnoDi(g.copia)})
}

// errSenzaSegno: per quell'operazione il segno non è mai stato scritto.
var errSenzaSegno = errors.New("non c'è il segno di quando è cominciata la prova")

// leggiProva dà il segno dell'operazione id: errSenzaSegno se non c'è o è di un'altra, un altro errore se non si legge o è
// incompleto (e allora poteva essere il suo).
func (a *ambiente) leggiProva(id string) (segnoProva, error) {
	vuoto := segnoProva{Id: id}
	b, err := os.ReadFile(filepath.Join(a.cartellaStato, NomeProva))
	if errors.Is(err, os.ErrNotExist) {
		return vuoto, errSenzaSegno
	}
	var s segnoProva
	var campi map[string]any // un campo che manca non deve valere zero
	if err := errors.Join(err, jsonv2.Unmarshal(b, &campi), jsonv2.Unmarshal(b, &s)); err != nil {
		return vuoto, fmt.Errorf("il segno della prova non si legge: %w", err)
	}
	for _, c := range []string{"id", "da", "a", "accensione", "quando", "riprese", "ritorno_permesso", "copia"} {
		if campi[c] == nil { // assente o null
			return vuoto, fmt.Errorf("il segno della prova è incompleto: manca %s", c)
		}
	}
	if !aggiorna.IdValido(s.Id) || s.Accensione == "" || s.Quando.IsZero() || s.Riprese < 0 {
		return vuoto, errors.New("il segno della prova è incompleto")
	}
	if s.Id != id {
		return vuoto, errSenzaSegno
	}
	return s, nil
}

// contraddice dà errore se il segno, letto senza errori, parla di altre versioni che il giornale.
func contraddice(s segnoProva, errS error, r *giornale.Registrazione) error {
	if errS == nil && (s.Da != r.Da || s.A != r.A) {
		return errors.New(altreVersioni)
	}
	return nil
}

// maiAperta dà errore se la versione nuova dell'operazione id si è aperta al negozio, o non si può escludere (NomeAperta).
func (a *ambiente) maiAperta(id string, u Utente) error {
	nonSiSa := func(err error) error { return fmt.Errorf("non si sa se la versione nuova si era già aperta: %w", err) }
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return nonSiSa(err)
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	c, err := a.fileDellUtente(dfd, NomeAperta, u, 0o022)
	if err != nil {
		return nonSiSa(err)
	}
	if !c.presente {
		return nil
	}
	fd, err := unix.Openat(dfd, NomeAperta, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nonSiSa(err)
	}
	f := os.NewFile(uintptr(fd), NomeAperta)
	b, err := io.ReadAll(io.LimitReader(f, 4<<10))
	_ = f.Close() // solo lettura
	var s segnoAperta
	if err := errors.Join(err, jsonv2.Unmarshal(b, &s)); err != nil {
		return nonSiSa(err)
	}
	if !aggiorna.IdValido(s.Id) {
		return nonSiSa(errors.New(NomeAperta + " non è valido"))
	}
	if s.Id == id {
		return errors.New("la versione nuova si era già aperta: qualcuno può averci lavorato")
	}
	return nil
}

const (
	copiaCambiata = "la copia del database di prima non è più quella controllata prima dell'aggiornamento"
	altreVersioni = "il segno della prova parla di altre versioni che il giornale"
)

// provaDopo dà il segno da scrivere prima della prossima prova di g. perché dice come mai il ritorno è vietato ("" se si può).
// Senza un segno di questa operazione (la versione di prima non lo scriveva, o non si legge) è vietato.
func (a *ambiente) provaDopo(g *giro) (s segnoProva, perché string, err error) {
	acc, err := a.accensione()
	if err != nil {
		return s, "", err
	}
	scritto, err := a.ultimaScrittura(g.utente)
	if err != nil {
		return s, "", err
	}
	adesso := a.adesso()
	s, errS := g.segno, g.errSegno
	errA, errV := a.maiAperta(g.ric.Id, g.utente), a.installata(g.da)
	switch {
	case errS != nil:
		perché = errS.Error()
	case !s.RitornoPermesso:
		perché = "era già vietato"
	case errA != nil:
		perché = errA.Error()
	case s.Accensione == acc:
		perché = "il computer non si è mai spento: con la versione nuova si può aver lavorato"
	case s.Quando.After(adesso):
		perché = "la prova risulta cominciata nel futuro: l'orologio non è affidabile"
	case scritto.After(s.Quando.Add(margineProva)):
		perché = "nel database si è scritto dopo il tempo della prova: con la versione nuova si è lavorato"
	case s.Copia != segnoDi(g.copia):
		perché = copiaCambiata
	case errV != nil:
		perché = errV.Error()
	}
	s.RitornoPermesso = perché == ""
	s.Da, s.A = g.da, g.ric.Versione // un segno nuovo, con il ritorno vietato: alla prossima interruzione deve valere
	s.Accensione, s.Quando = acc, adesso
	return s, perché, nil
}

// ultimaScrittura è l'ora più recente fra il database e i file accanto. -shm no: si scrive anche solo leggendo.
func (a *ambiente) ultimaScrittura(u Utente) (time.Time, error) {
	var t time.Time
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return t, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	for _, s := range []string{"", "-wal", "-journal"} {
		f, err := a.fileDellUtente(dfd, NomeDatabase+s, u, 0o022)
		if err != nil {
			return t, err
		}
		if f.presente && f.scritto.After(t) {
			t = f.scritto
		}
	}
	return t, nil
}

// quadroInProva riconosce, in sola lettura, un aggiornamento interrotto con la nuova corrente e niente ancora spostato. atteso è
// come in quadroRimesso. Devono valere tutte insieme:
//   - il giornale parla di quell'id, un aggiornamento fra due versioni diverse, all'ultimo passo;
//   - per quell'id nello stato non c'è niente, oppure «cambio-in-corso» o «prova-in-corso» (slice 283), oppure «dati-in-movimento» con
//     un posto valido e nessuna scrittura nel database dopo; di un'altra operazione nessun «dati-in-movimento» ancora aperto;
//   - current è la versione nuova, installata; per finire un ritorno anche quella di prima lo è;
//   - gestrip.db è al suo posto e la copia di prima è ancora in scambio-prima, con i controlli di sempre; per finire un ritorno è
//     anche quella scritta nel segno, se c'è;
//   - quell'operazione non ha messo da parte niente.
func (a *ambiente) quadroInProva(id string, u Utente, atteso giornale.Stato) (*giro, error) {
	r, err := a.operazioneAllUltimoPasso(id, atteso)
	if err != nil {
		return nil, err
	}
	if r.Operazione != giornale.OperazioneAggiornamento {
		return nil, errors.New("non è un aggiornamento")
	}
	s, presente, err := a.leggiStatoConCalma()
	if err != nil {
		return nil, err
	}
	u0 := s.UltimoScambio
	suo := presente && u0.Id == id
	torna := suo && u0.Esito == aggiorna.EsitoDatiInMovimento
	inAvanti := suo && (u0.Esito == aggiorna.EsitoCambioInCorso || u0.Esito == aggiorna.EsitoProvaInCorso)
	if suo && ((!torna && !inAvanti) || u0.Da != r.Da || u0.A != r.A || u0.Riferimento != "") {
		return nil, fmt.Errorf("l'esito scritto è «%s», o parla di altre versioni", u0.Esito)
	}
	if torna {
		if err := a.postoDelRitorno(id, u0.DatiNuovi); err != nil {
			return nil, err
		}
		if err := a.installata(r.Da); err != nil {
			return nil, err
		}
	} else if !suo {
		if err := DatiInMovimento(a.cartellaDati, u0); err != nil {
			return nil, err
		}
	}
	c, err := aggiorna.Corrente(a.radice)
	if err != nil {
		return nil, err
	}
	if c.String() != r.A {
		return nil, fmt.Errorf("current è la versione %s, non quella nuova %s", c, r.A)
	}
	if err := a.installata(r.A); err != nil {
		return nil, err
	}

	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	if _, err := a.databaseAlSuoPosto(dfd, false, u); err != nil {
		return nil, err
	}
	gruppo, cartelle, err := a.daParteDi(dfd, id, u)
	if err != nil {
		return nil, err
	}
	if len(gruppo)+len(cartelle) != 0 {
		return nil, fmt.Errorf("ci sono già dei dati messi da parte: %v %v", gruppo, cartelle)
	}
	cfd, err := a.apriCopia(dfd, id, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(cfd) }() // solo lettura
	copia, err := a.controllaCopiaIn(cfd, u)
	if err != nil {
		return nil, err
	}
	// Il giornale contraddice il segno di root: non si finisce niente, perché l'esito darebbe alla copia una versione che non è la sua, e
	// un torna-indietro dopo ci crederebbe.
	segno, errS := a.leggiProva(id)
	if err := contraddice(segno, errS, r); err != nil {
		return nil, err
	}
	if torna {
		scritto, err := a.ultimaScrittura(u)
		if err != nil {
			return nil, err
		}
		if scritto.After(u0.Quando.Add(margineMovimento)) {
			return nil, errors.New("nel database si è scritto dopo «dati-in-movimento»: qualcuno ci ha lavorato")
		}
		// NomeAperta qui non conta: la decisione di tornare è stata presa con l'aiutante vivo. Per lo stesso motivo il segno può non
		// esserci (l'aggiornamento l'ha fatto una versione che non lo scriveva), ma se c'è si deve leggere.
		switch {
		case errors.Is(errS, errSenzaSegno):
		case errS != nil:
			return nil, errS
		case segno.Copia != segnoDi(copia):
			return nil, errors.New(copiaCambiata)
		}
	}
	return &giro{a: a, ric: Richiesta{Id: id, Versione: r.A}, da: r.Da, utente: u, stato: s, statoPresente: presente, copia: copia,
		ripresa: true, segno: segno, errSegno: errS}, nil
}

// annunciaIlCambio, a servizio fermo e prima dei lucchetti, rende durevole current e scrive «cambio-in-corso»: con i lucchetti presi e
// l'esito di prima («prova-in-corso», o niente) un avvio da fuori farebbe partire la nuova prima della decisione, anche a tentativi finiti
// (slice 283). Il quadro si rifà subito prima di scrivere: un ritorno già deciso («dati-in-movimento») non si copre. current è già
// durevole sulla nuova, quindi quadroIntatto non può prenderlo per un database mai toccato.
func (a *ambiente) annunciaIlCambio(id string, u Utente) error {
	if err := fsyncDellaCartella(a.radice); err != nil {
		return fmt.Errorf("current non è sicuro sul disco: %w", err)
	}
	g, err := a.quadroInProva(id, u, giornale.Interrotta)
	if err != nil || (g.stato.UltimoScambio.Id == id && g.stato.UltimoScambio.Esito == aggiorna.EsitoDatiInMovimento) {
		return err
	}
	return g.registra(aggiorna.EsitoCambioInCorso, "aggiornamento interrotto: si ricontrolla la versione "+g.ric.Versione)
}

// finisciLaProva finisce l'aggiornamento interrotto id, già riconosciuto da quadroInProva (g). Ordine: segno del tentativo,
// fermata, current durevole, quadro, «cambio-in-corso», i due lucchetti, quadro; poi il ritorno, se era già deciso, oppure segno della
// prova, «prova-in-corso», avvio e controllo della nuova. Fino a «prova-in-corso» ogni dubbio è un rifiuto con dati e current non toccati.
//
// Un segnale mentre si aspetta una versione lascia lo stato com'è, senza esito: il comando non c'è più, e alla prossima
// accensione si riprende. Durante il ritorno le rinomine finiscono comunque.
func (a *ambiente) finisciLaProva(ctx context.Context, id string, g *giro) (esito string, err error) {
	// Per primo, quindi eseguito per ultimo, a lucchetti lasciati: come in finisciIlRitorno.
	defer func() { err = a.dopoIlFallito(ctx, g, esito, err) }()
	ctx, annulla := context.WithCancel(ctx)
	defer annulla()
	segnali := make(chan os.Signal, 1)
	signal.Notify(segnali, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(segnali)
	var interrotto atomic.Bool
	go func() {
		select {
		case <-segnali:
			interrotto.Store(true)
			annulla()
		case <-ctx.Done():
		}
	}()
	fermo := context.WithoutCancel(ctx)
	u, nuova := g.utente, g.ric.Versione
	rifiuto := func(err error) error {
		return fmt.Errorf("aggiornamento %s interrotto, non lo finisco da solo: %w. Dati e current non toccati", id, err)
	}
	lavora, err := a.giàAlLavoro(ctx, nuova)
	if err != nil {
		return "", rifiuto(err)
	}
	if lavora {
		return "", rifiuto(fmt.Errorf("la versione nuova %s è attiva e risponde: non la fermo; il giornale resta «interrotta» finché il "+
			"servizio non si riavvia o chi ti aiuta con GestRip non lo risolve", nuova))
	}
	if err := a.segnaTentativo(id); err != nil {
		return "", rifiuto(err)
	}
	if err := g.fermaPerIDati(fermo); err != nil {
		if g.fermato { // è il lucchetto di serve (slice 285): il servizio si riaccende, e mostra la pagina di blocco
			return "", rifiuto(errors.Join(err, a.riaccendi(fermo, "")))
		}
		return "", rifiuto(fmt.Errorf("fermata del servizio non riuscita, non lo avvio: %w", err))
	}
	if err := a.annunciaIlCambio(id, u); err != nil {
		return "", rifiuto(errors.Join(err, a.riaccendi(fermo, "")))
	}
	g, lascia, err := a.quadroSottoILucchetti(ctx, id, u, a.quadroInProva)
	defer func() { _ = lascia() }() // già lasciati prima di ogni riavvio del servizio; qui solo per gli errori
	var segno segnoProva
	var vietato string
	if err == nil {
		err = ctx.Err() // prima di contare la ripresa: un segnale arrivato fin qui non deve consumarne una
	}
	giàDeciso := err == nil && g.statoPresente && g.stato.UltimoScambio.Id == id && g.stato.UltimoScambio.Esito == aggiorna.EsitoDatiInMovimento
	esaurita := false
	if err == nil && !giàDeciso {
		if segno, vietato, err = a.provaDopo(g); err == nil {
			if esaurita = segno.Riprese >= ripreseMassime; !esaurita {
				segno.Riprese++
			}
			err = a.scriviSegno(NomeProva, segno)
		}
	}
	if err == nil {
		err = ctx.Err() // un segnale mentre si scriveva il segno: niente è cominciato
	}
	if err == nil && !giàDeciso && !esaurita { // senza, la nuova non passerebbe il giornale (slice 283); current è già durevole
		err = g.registra(aggiorna.EsitoProvaInCorso, "aggiornamento interrotto: la versione "+nuova+" si riavvia e si controlla adesso")
	}
	if err != nil {
		return "", rifiuto(errors.Join(err, lascia(), a.riaccendi(fermo, "")))
	}

	causa, motivo := errors.New("il ritorno era già deciso"), "la versione nuova "+nuova+" non rispondeva, e il ritorno si era interrotto "+
		"prima di spostare i dati"
	switch {
	case giàDeciso:
	case esaurita:
		causa = fmt.Errorf("prova interrotta %d volte", ripreseMassime+1)
		motivo = "la prova della versione nuova " + nuova + " si è interrotta troppe volte"
	default:
		errA := g.avvia(fermo)
		if errA == nil {
			_, errA = a.aspettaLaVersione(ctx, binarioDi(a.radice, nuova), RiavviiMassimi, "")
		}
		if errA == nil {
			return a.provaRiuscita(fermo, g, lascia)
		}
		// Un segnale, o chi ha chiamato non aspetta più: non è la nuova che non risponde. Il contesto si guarda per ultimo, perché il
		// segnale può arrivare durante la domanda.
		if a.siSpegne() || ctx.Err() != nil {
			return "", fmt.Errorf("prova della versione nuova %s interrotta: si finisce alla prossima accensione: %w", nuova, errA)
		}
		causa, motivo = errA, "la versione nuova "+nuova+" non risponde nemmeno dopo l'interruzione"
	}
	if vietato != "" {
		come := "servizio fermato"
		if errF := g.ferma(fermo); errF != nil {
			causa, come = errors.Join(causa, errF), "fermata del servizio non riuscita (servizio da controllare)"
		}
		return g.fallito(causa, motivo+"; non torno indietro da solo perché "+vietato+": "+come+", database non toccato, current sulla nuova")
	}
	inizio := aggiorna.InizioAggiornamentoTornato
	if giàDeciso {
		inizio = aggiorna.InizioRitornoRipreso
	}
	esito, err = a.ritorno(ctx, g, causa, inizio+motivo, &interrotto)
	if esito == aggiorna.EsitoRitornato {
		err = errors.Join(err, a.riavviaPerChiudere(fermo, lascia))
	}
	return esito, err
}

// provaRiuscita: la nuova risponde. Se l'esito non si scrive resta al lavoro, e si riprende alla prossima accensione.
func (a *ambiente) provaRiuscita(ctx context.Context, g *giro, lascia func() error) (string, error) {
	messaggio := aggiorna.InizioProvaRipresa + "la versione " + g.ric.Versione + " risponde, nessun dato spostato"
	errMassimo := a.aggiornaMassimo(a.fileStato, g.ric.Versione)
	if errMassimo != nil {
		errMassimo = fmt.Errorf("massimo non aggiornato: %w", errMassimo)
		messaggio = unisci(messaggio, "massimo non aggiornato: "+testoPerStato(errMassimo))
	}
	if err := g.registra(aggiorna.EsitoRiuscito, messaggio); err != nil {
		return "", errors.Join(errMassimo, err)
	}
	return aggiorna.EsitoRiuscito, errors.Join(errMassimo, a.riavviaPerChiudere(ctx, lascia))
}
