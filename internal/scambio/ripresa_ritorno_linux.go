//go:build linux

package scambio

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// La ripresa di un ritorno (automatico o torna-indietro) interrotto con il database di prima GIÀ rimesso (slice 276, D-269
// parte B2, D-275): quadri U7, U8, T3 e T4. Non sposta nessun dato: porta current sulla versione di prima, la avvia e la
// controlla come il giro normale. Resta fermo tutto il resto: rinomine a metà, rientro, «fallito».

// diPrima è la versione a cui il giro torna: l'arrivo di un torna-indietro, la partenza di un aggiornamento.
func (g *giro) diPrima() string {
	if g.riferimento != "" {
		return g.ric.Versione
	}
	return g.da
}

// operazioneAllUltimoPasso: il giornale, nello stato atteso, parla dell'operazione id fra due versioni diverse, ed è all'ultimo
// passo, quello in cui serve può partire.
func (a *ambiente) operazioneAllUltimoPasso(id string, atteso giornale.Stato) (*giornale.Registrazione, error) {
	let := giornale.Leggi(a.cartellaDati)
	r := let.Reg
	if let.Stato != atteso || !aggiorna.IdValido(id) || r.Id != id {
		return nil, fmt.Errorf("il giornale dice «%s» o parla di un'altra operazione", let.Stato)
	}
	torna := r.Operazione == giornale.OperazioneTornaIndietro
	if (!torna && r.Operazione != giornale.OperazioneAggiornamento) || r.Da == "" || r.A == "" || r.Da == r.A {
		return nil, errors.New("nel giornale non c'è un aggiornamento o un torna-indietro fra due versioni")
	}
	passo := giornale.PassoAvvio
	if torna {
		passo = giornale.PassoRitorno
	}
	if r.Passo < 1 || r.Passo != len(r.Passi) || r.Passi[r.Passo-1] != passo {
		return nil, fmt.Errorf("nel giornale l'operazione non era all'ultimo passo, «%s»", passo) // serve non partirebbe
	}
	return r, nil
}

// installata: la versione v è in releases, con il suo programma.
func (a *ambiente) installata(v string) error {
	if fi, err := os.Lstat(filepath.Join(a.radice, aggiorna.CartellaReleases, v)); err != nil || !fi.IsDir() {
		return errors.Join(fmt.Errorf("la versione %s non è installata", v), err)
	}
	if fi, err := os.Lstat(binarioDi(a.radice, v)); err != nil || !fi.Mode().IsRegular() {
		return errors.Join(fmt.Errorf("manca il programma della versione %s", v), err)
	}
	return nil
}

// quadroRimesso riconosce, in sola lettura, un ritorno a cui manca solo di finire. atteso è lo stato del giornale:
// Interrotta, oppure InCorso quando i due lucchetti li tiene già l'aiutante. Devono valere tutte insieme:
//   - il giornale parla di quell'id, di due versioni diverse, ed è all'ultimo passo, quello in cui serve può partire;
//   - l'esito di quell'id è «dati-in-movimento», oppure «ritorno-in-corso» con current già sulla versione di prima;
//   - mai un torna-indietro «dati-in-movimento» con current sulla versione di prima: può essere un rientro appena annunciato, e
//     sul disco i due casi sono uguali. Con current sull'altra non ci si confonde: il rientro lo cambia dopo prima-provata;
//   - dati_nuovi è proprio il posto di quell'operazione, uno solo, con il suo database e niente di inatteso (per il
//     torna-indietro anche media; prima-provata vorrebbe dire un rientro cominciato);
//   - la copia non è più in scambio-prima e gestrip.db è al suo posto;
//   - con «dati-in-movimento» la versione di prima non è mai partita: database non in WAL e niente accanto;
//   - la versione di prima è installata.
func (a *ambiente) quadroRimesso(id string, u Utente, atteso giornale.Stato) (*giro, error) {
	r, err := a.operazioneAllUltimoPasso(id, atteso)
	if err != nil {
		return nil, err
	}
	torna := r.Operazione == giornale.OperazioneTornaIndietro
	s, presente, err := a.leggiStatoConCalma()
	if err != nil {
		return nil, err
	}
	u0 := s.UltimoScambio
	maiPartita := u0.Esito == aggiorna.EsitoDatiInMovimento
	switch {
	case !presente || u0.Id != id:
		return nil, errors.New("nello stato non c'è un esito di questa operazione")
	case !maiPartita && u0.Esito != aggiorna.EsitoRitornoInCorso:
		return nil, fmt.Errorf("l'esito scritto è «%s»", u0.Esito)
	case u0.Da != r.Da || u0.A != r.A:
		return nil, fmt.Errorf("l'esito «%s» parla di altre versioni", u0.Esito)
	case torna != (u0.Riferimento != "") || (torna && !aggiorna.IdValido(u0.Riferimento)):
		return nil, errors.New("il riferimento dell'esito non va con l'operazione")
	}
	g := &giro{a: a, ric: Richiesta{Id: id, Versione: r.A}, da: r.Da, utente: u, stato: s, statoPresente: true,
		datiNuovi: u0.DatiNuovi, riferimento: u0.Riferimento}
	c, err := aggiorna.Corrente(a.radice)
	if err != nil {
		return nil, err
	}
	prima := g.diPrima()
	if v := c.String(); v != prima && (!maiPartita || (v != r.Da && v != r.A)) {
		return nil, fmt.Errorf("current è la versione %s con l'esito «%s»", v, u0.Esito)
	} else if torna && maiPartita && v == prima {
		return nil, errors.New("può essere un rientro alla versione attuale appena cominciato")
	}
	if err := a.installata(prima); err != nil {
		return nil, err
	}

	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	alPosto, err := a.databaseAlSuoPosto(dfd, maiPartita, u)
	if err != nil {
		return nil, err
	}
	copia := id
	if torna {
		copia = u0.Riferimento
	}
	cfd, err := a.apriCopia(dfd, copia, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(cfd) }() // solo lettura
	if nomi, err := nomiDi(cfd); err != nil || len(nomi) != 0 {
		return nil, errors.Join(fmt.Errorf("in %s/%s ci sono ancora dei file: %v", CartellaCopie, copia, nomi), err)
	}
	return g, a.soloIDatiNuovi(dfd, id, u0.DatiNuovi, torna, alPosto, u)
}

// databaseAlSuoPosto: gestrip.db c'è. Se la versione di prima non è mai partita non è in WAL e non ha niente accanto; dopo
// può avere -wal e -shm. Dà i file che ci sono.
func (a *ambiente) databaseAlSuoPosto(dfd int, maiPartita bool, u Utente) ([]infoFile, error) {
	db, err := a.fileDellUtente(dfd, NomeDatabase, u, 0o022)
	if err != nil {
		return nil, err
	}
	if !db.presente || db.dimensione == 0 {
		return nil, errors.New("il database non è al suo posto o è vuoto")
	}
	ci := []infoFile{db}
	for _, s := range accanto {
		v, err := a.fileDellUtente(dfd, NomeDatabase+s, u, 0o022)
		if err != nil {
			return nil, err
		}
		if v.presente && (maiPartita || s == "-journal") {
			return nil, fmt.Errorf("accanto al database c'è un %s", s)
		}
		if v.presente {
			ci = append(ci, v)
		}
	}
	if !maiPartita {
		return ci, nil
	}
	if err := a.copiaNonInWAL(dfd, db); err != nil {
		return nil, fmt.Errorf("il database al suo posto non è la copia di prima mai aperta: %w", err)
	}
	return ci, nil
}

// daParteDi elenca ciò che l'operazione id ha messo da parte: i gestrip.db.dopo-<id>… e le cartelle …-<id> di messi-da-parte.
func (a *ambiente) daParteDi(dfd int, id string, u Utente) (gruppo, cartelle []string, err error) {
	nomi, err := nomiDi(dfd)
	if err != nil {
		return nil, nil, err
	}
	gruppo = slices.DeleteFunc(nomi, func(n string) bool { return !strings.HasPrefix(n, PrefissoDopo+id) })
	pfd, err := a.apriMessiDaParte(dfd, u)
	if errors.Is(err, unix.ENOENT) {
		return gruppo, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = unix.Close(pfd) }() // solo lettura
	if cartelle, err = nomiDi(pfd); err != nil {
		return nil, nil, err
	}
	return gruppo, slices.DeleteFunc(cartelle, func(n string) bool { return !strings.HasSuffix(n, "-"+id) }), nil
}

// postoDelRitorno: posto è un nome che il ritorno automatico dell'operazione id dà ai dati messi da parte.
func (a *ambiente) postoDelRitorno(id, posto string) error {
	nome := filepath.Base(posto)
	timbro, ok := strings.CutPrefix(nome, PrefissoDopo+id+"-")
	if _, err := time.Parse(FormatoTimbroDopo, timbro); !ok || err != nil || posto != filepath.Join(a.cartellaDati, nome) {
		return fmt.Errorf("lo stato mette i dati da parte in %s, che non è il posto di questa operazione", posto)
	}
	return nil
}

// soloIDatiNuovi: posto è dove quell'operazione mette i dati da parte, con dentro il database, e non c'è altro di suo.
func (a *ambiente) soloIDatiNuovi(dfd int, id, posto string, torna bool, alPosto []infoFile, u Utente) error {
	nome := filepath.Base(posto)
	suoi, cartelle, err := a.daParteDi(dfd, id, u)
	if err != nil {
		return err
	}
	if !torna {
		if err := a.postoDelRitorno(id, posto); err != nil {
			return err
		}
		if len(cartelle) != 0 {
			return fmt.Errorf("in %s c'è %v, che un aggiornamento non crea", CartellaMessiDaParte, cartelle)
		}
		return a.gruppoDaParte(dfd, nome, suoi, alPosto, u)
	}
	if err := a.cartellaDelMovimento(dfd, id, posto, u); err != nil {
		return err
	}
	if len(suoi) != 0 || !slices.Equal(cartelle, []string{nome}) {
		return fmt.Errorf("ci sono altri dati messi da parte da questa operazione: %v %v", suoi, cartelle)
	}
	fd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, posto, u)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }() // solo lettura
	dentro, err := nomiDi(fd)
	if err != nil {
		return err
	}
	dentro = slices.DeleteFunc(dentro, func(n string) bool { return n == CartellaMedia })
	return a.gruppoDaParte(fd, NomeDatabase, dentro, alPosto, u)
}

// gruppoDaParte: nomi è il database base con, al più, i suoi vicini, tutti file dell'utente del servizio. Il database non è vuoto
// e nessuno è lo stesso file di uno di alPosto, quelli che lavorano.
func (a *ambiente) gruppoDaParte(dfd int, base string, nomi []string, alPosto []infoFile, u Utente) error {
	if !slices.Contains(nomi, base) {
		return errors.New("fra i dati messi da parte non c'è il database")
	}
	for _, n := range nomi {
		if s := strings.TrimPrefix(n, base); s != "" && !slices.Contains(accanto, s) {
			return fmt.Errorf("fra i dati messi da parte c'è un file inatteso: %s", n)
		}
		f, err := a.fileDellUtente(dfd, n, u, 0o022)
		if err != nil {
			return err
		}
		if !f.presente || (n == base && f.dimensione == 0) || slices.ContainsFunc(alPosto, func(x infoFile) bool { return x.dev == f.dev && x.ino == f.ino }) {
			return fmt.Errorf("fra i dati messi da parte %s è sparito, vuoto o è lo stesso file di uno che lavora", n)
		}
	}
	return nil
}

// giàAlLavoro: current è la versione v, il servizio è attivo e qualcuno risponde: può essere lei al lavoro, e non si
// ferma. Succede se è morto solo l'aiutante e la ripresa la chiede qualcuno che non è il servizio (un serve lanciato a mano).
// «Attivo» da solo non basta: il serve che ha appena scritto la richiesta può essere ancora vivo per un istante. Una sola
// domanda; nessuna risposta è un no. Il binario non si confronta: non riuscirci non deve far fermare un negozio che lavora.
func (a *ambiente) giàAlLavoro(ctx context.Context, v string) (bool, error) {
	if c, err := aggiorna.Corrente(a.radice); err != nil || c.String() != v {
		return false, err
	}
	if a.salute.Prova(ctx) != nil {
		return false, ctx.Err() // la domanda interrotta non è un no
	}
	st, err := a.servizio.Stato(ctx)
	if err != nil {
		return false, fmt.Errorf("qualcuno risponde, e non si sa se è il servizio: %w", err)
	}
	return st.Attivo == "active" && st.PID > 0, nil
}

// prendiConCalma riprova un lucchetto occupato: può essere serve che lo prova per un istante.
func prendiConCalma[L any](ctx context.Context, prendi func(string) (L, error), dati string) (L, error) {
	l, err := prendi(dati)
	for i := 0; i < 3 && errors.Is(err, giornale.ErrOccupato); i++ {
		clock.Aspetta(ctx, 200*time.Millisecond)
		l, err = prendi(dati)
	}
	return l, err
}

// finisciIlRitorno finisce il ritorno interrotto id, già riconosciuto da quadroRimesso (g). Ordine: segno del tentativo,
// fermata, quadro, i due lucchetti, quadro, database e current durevoli, «ritorno-in-corso», avvio e controllo, «ritornato»,
// lucchetti lasciati e riavvio, perché il giornale lo chiude serve quando parte. Fino al cambio di current ogni dubbio è un
// rifiuto con niente toccato; da lì in poi è «fallito», e poi dopoIlFallito (slice 278).
func (a *ambiente) finisciIlRitorno(ctx context.Context, id string, g *giro) (esito string, err error) {
	// Per primo, quindi eseguito per ultimo: a lucchetti lasciati, se no serve troverebbe «in corso». g è quello riletto sotto.
	defer func() { err = a.dopoIlFallito(ctx, g, esito, err) }()
	fermo := context.WithoutCancel(ctx)
	u := g.utente
	rifiuto := func(err error) error {
		return fmt.Errorf("ritorno %s interrotto, non lo finisco da solo: %w. Dati, current e stato non toccati", id, err)
	}
	lavora, err := a.giàAlLavoro(ctx, g.diPrima())
	if err != nil {
		return "", rifiuto(err)
	}
	if lavora {
		return "", rifiuto(fmt.Errorf("current è già sulla versione di prima %s, il servizio è attivo e risponde: non lo fermo; il giornale resta «interrotta» "+
			"finché il servizio non si riavvia o chi ti aiuta con GestRip non lo risolve", g.diPrima()))
	}
	if err := a.segnaTentativo(id); err != nil {
		return "", rifiuto(err)
	}
	if err := g.ferma(fermo); err != nil {
		return "", rifiuto(fmt.Errorf("fermata del servizio non riuscita, non lo avvio: %w", err))
	}
	g, lascia, err := a.quadroSottoILucchetti(ctx, id, u, a.quadroRimesso)
	defer func() { _ = lascia() }() // già lasciati prima di ogni riavvio del servizio; qui solo per gli errori
	if err == nil {
		g.fermato = true
		// I nomi già spostati, prima di toccare current: se è morto solo l'aiutante possono non essere ancora sul disco.
		err = a.rinomineDurevoli(g)
	}
	if err != nil {
		return "", rifiuto(errors.Join(err, lascia(), a.riaccendi(fermo, "")))
	}

	prima := g.diPrima()
	dati := "; i dati della versione " + g.dopo() + " sono in " + g.datiNuovi
	c := g.scambiaDopoIlDatabase(prima)
	if c.err != nil {
		return g.fallito(c.err, c.inizio+"ritorno interrotto e ripreso; database di prima al suo posto ma "+c.guasto+dati)
	}
	if !strings.Contains(c.nota, aggiorna.NotaDisco) && strings.Contains(g.stato.UltimoScambio.Messaggio, aggiorna.NotaDisco) {
		c.nota += "; ATTENZIONE: " + aggiorna.NotaDisco // la sapeva solo l'esito che sto per coprire
	}
	dati += c.nota
	errA := g.registra(aggiorna.EsitoRitornoInCorso, "ritorno interrotto e ripreso: database di prima al suo posto e current sulla "+
		"versione "+prima+", che si avvia e si controlla adesso"+dati)
	if errA == nil {
		errA = g.avvia(fermo)
	}
	if errA == nil {
		_, errA = a.aspettaLaVersione(ctx, binarioDi(a.radice, prima), senzaSoglia)
	}
	if errA != nil && a.siSpegne() {
		return "", spegnimento(errA) // resta «ritorno-in-corso»
	}
	if errA != nil {
		come := "servizio fermato"
		if errF := g.ferma(fermo); errF != nil {
			errA, come = errors.Join(errA, errF), "fermata del servizio non riuscita (servizio da controllare)"
		}
		return g.fallito(errA, "ritorno interrotto e ripreso, ma la versione di prima "+prima+" non è partita: "+come+dati)
	}
	if err := g.registra(aggiorna.EsitoRitornato, aggiorna.InizioRitornoRipreso+"versione "+prima+" con il database di prima (tutti i "+
		"login annullati)"+dati); err != nil {
		// Risponde, con i dati giusti: la lascio al lavoro, come nel giro normale. Alla prossima accensione lo stato dice ancora
		// «ritorno-in-corso», e si riprende, oppure già «ritornato» (scritto ma non durevole), e serve chiude.
		return aggiorna.EsitoRitornoInCorso, err
	}
	return aggiorna.EsitoRitornato, a.riavviaPerChiudere(fermo, lascia)
}

// riavviaPerChiudere, a esito finale scritto e servizio al lavoro: lascia i lucchetti e riavvia, perché il giornale lo chiude serve
// quando parte.
func (a *ambiente) riavviaPerChiudere(ctx context.Context, lascia func() error) error {
	if err := lascia(); err != nil {
		return fmt.Errorf("operazione finita e servizio al lavoro, ma i lucchetti non si lasciano: non lo riavvio, il giornale lo chiude "+
			"serve al prossimo avvio: %w", err)
	}
	// L'avvio si prova anche se la fermata dà errore: il servizio può essersi fermato lo stesso.
	if err := errors.Join(a.servizio.Ferma(ctx), a.servizio.Avvia(ctx)); err != nil {
		return fmt.Errorf("operazione finita, ma il riavvio che fa chiudere il giornale non è riuscito: %w", err)
	}
	return nil
}

// dopo è l'altra versione, quella dei dati messi da parte.
func (g *giro) dopo() string {
	if g.riferimento != "" {
		return g.da
	}
	return g.ric.Versione
}

// quadroSottoILucchetti, a servizio fermo: quadro, i due lucchetti (prima le operazioni, come gestrip aggiorna), di nuovo il
// quadro. lascia non è mai nil; lascia i lucchetti in ordine inverso, e una seconda volta non fa niente.
func (a *ambiente) quadroSottoILucchetti(ctx context.Context, id string, u Utente,
	quadro func(string, Utente, giornale.Stato) (*giro, error)) (g *giro, lascia func() error, err error) {
	var lo *giornale.Lucchetto
	var la *giornale.LucchettoAggiornamento
	lascia = func() error { return errors.Join(la.Rilascia(), lo.Rilascia()) }
	if _, err = quadro(id, u, giornale.Interrotta); err != nil {
		return nil, lascia, err
	}
	if lo, err = prendiConCalma(ctx, giornale.TieniOperazioni, a.cartellaDati); err != nil {
		return nil, lascia, err
	}
	if la, err = prendiConCalma(ctx, giornale.TieniAggiornamento, a.cartellaDati); err != nil {
		return nil, lascia, err
	}
	g, err = quadro(id, u, giornale.InCorso)
	return g, lascia, err
}

// rinomineDurevoli fa l'fsync delle cartelle fra cui il ritorno ha spostato il database.
func (a *ambiente) rinomineDurevoli(g *giro) error {
	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, g.utente)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
	copia := g.ric.Id
	if g.riferimento != "" {
		copia = g.riferimento
		fd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, g.datiNuovi, g.utente)
		if err != nil {
			return err
		}
		defer func() { _ = unix.Close(fd) }()
		if err := a.fsyncCartella(fd); err != nil {
			return fmt.Errorf("dati messi da parte non sicuri sul disco: %w", err)
		}
	}
	cfd, err := a.apriCopia(dfd, copia, g.utente)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(cfd) }()
	if err := errors.Join(a.fsyncCartella(dfd), a.fsyncCartella(cfd)); err != nil {
		return fmt.Errorf("database di prima non sicuro sul disco: %w", err)
	}
	return nil
}

// riaccendi, dopo un rifiuto a servizio già fermato e con niente toccato: serve rifiuta da sé e systemd lo riprova ogni 30
// secondi, così una risoluzione a mano lo fa ripartire. Mai se non è certo quale versione è current: resta spento.
// Con fallito, l'id di un giro appena finito con «fallito» (slice 278), lo stato deve dirlo ancora: senza (qualcuno sta toccando i
// file) una versione potrebbe avere il permesso di partire. Tutto si guarda in una lettura sola.
func (a *ambiente) riaccendi(ctx context.Context, fallito string) error {
	_, err := aggiorna.Corrente(a.radice)
	s, _, errS := a.leggiStatoConCalma()
	if err = errors.Join(err, errS); err == nil && strings.HasPrefix(s.UltimoScambio.Messaggio, aggiorna.InizioCurrentIncerto) {
		err = errors.New("l'ultimo esito dice che la versione corrente è incerta")
	}
	if fallito != "" && errS == nil && (s.UltimoScambio.Id != fallito || s.UltimoScambio.Esito != aggiorna.EsitoFallito) {
		return errors.New("servizio lasciato fermo: «fallito» era scritto e nello stato non c'è più")
	}
	if err == nil {
		err = fsyncDellaCartella(a.radice)
	}
	if err != nil {
		return fmt.Errorf("servizio lasciato fermo, la versione corrente non è sicura: %w", err)
	}
	if err := a.servizio.Avvia(ctx); err != nil {
		return fmt.Errorf("servizio fermato e non riavviato: %w", err)
	}
	return nil
}
