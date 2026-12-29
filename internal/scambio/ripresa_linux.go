//go:build linux

package scambio

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// La ripresa di un aggiornamento o di un torna-indietro interrotto PRIMA di toccare il database (slice 269, D-264, D-266,
// voci 55 e 56). L'aiutante non rimette a posto niente: guarda il disco e, solo se riconosce il quadro per intero, scrive
// per quell'operazione l'esito «fallito-prima», che vuol dire proprio questo. Il giornale lo chiude poi serve, all'avvio.
// Un ritorno con il database di prima già rimesso lo finisce finisciIlRitorno (slice 276); una versione nuova in prova,
// finisciLaProva (slice 280).
// Ogni dubbio è un rifiuto: niente scritto, tranne il segno del tentativo, e GestRip resta fermo come prima della 269.

// motivoRipresa è il messaggio dell'esito.
const motivoRipresa = "interrotto prima di toccare i dati, di solito perché è mancata la corrente: niente cambiato"

// erroreGiàChiusa: per quell'id c'è già un esito finale; tocca solo a serve.
var erroreGiàChiusa = errors.New("l'esito di questa operazione è già scritto")

// comandoAspettaVero: il comando che ha scritto la richiesta tiene il lucchetto dell'aggiornamento per tutto il giro, e nel
// giornale la sua operazione è senza esito. Un lucchetto che non si riesce a provare è un errore, non un «no».
func comandoAspettaVero(dati, id string) (bool, error) {
	l, err := giornale.TieniAggiornamento(dati)
	switch {
	case err == nil:
		return false, l.Rilascia()
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case !errors.Is(err, giornale.ErrOccupato):
		return false, err
	}
	let := giornale.Leggi(dati)
	switch let.Stato {
	case giornale.Illeggibile:
		return false, errors.New("giornale delle operazioni illeggibile")
	case giornale.InCorso:
		return let.Reg.Id == id, nil
	case giornale.Interrotta:
		// L'operazione è senza esito e il lucchetto dell'aggiornamento è tenuto, ma quello del giornale no (o non si riesce a
		// provarlo): il comando può essere vivo.
		if let.Reg.Id == id {
			return false, errors.New("i due lucchetti dell'operazione non vanno d'accordo")
		}
	}
	return false, nil
}

// ancoraAtteso si chiama subito prima di fermare il servizio. Fra questo controllo e la fermata resta una finestra di
// millisecondi.
func (a *ambiente) ancoraAtteso(id string) error {
	atteso, err := a.comandoAspetta(id)
	if err != nil {
		return errors.Join(pubblico("non si sa se il comando che ha chiesto lo scambio aspetta ancora"), err)
	}
	if !atteso {
		return pubblico("il comando che ha chiesto lo scambio non aspetta più")
	}
	return nil
}

// leggiStatoDaFile è una variabile solo per i test.
var leggiStatoDaFile = aggiorna.LeggiStato

// leggiStatoConCalma riprova una lettura dello stato non riuscita: un errore di un istante non deve decidere niente.
func (a *ambiente) leggiStatoConCalma() (aggiorna.Stato, bool, error) {
	for i := 0; ; i++ {
		s, presente, err := leggiStatoDaFile(a.fileStato)
		if err == nil || i == 2 {
			return s, presente, err
		}
		clock.Aspetta(context.Background(), 200*time.Millisecond)
	}
}

// riprendi chiude come «fallito-prima» l'operazione interrotta id. Ordine: segno del tentativo, quadro, lucchetto
// dell'aggiornamento, di nuovo il quadro, esito, lucchetto lasciato, avvio del servizio. Il quadro si guarda anche prima del
// lucchetto perché, con il lucchetto tenuto, l'eccezione della D-207 potrebbe far partire una versione che deve stare ferma.
func (a *ambiente) riprendi(ctx context.Context, id string, u Utente) (string, error) {
	rifiuto := func(err error) (string, error) {
		return "", fmt.Errorf("operazione %s interrotta, non la riprendo da solo: %w. Non ho toccato niente", id, err)
	}
	_, err := a.quadroIntatto(id, u)
	if errors.Is(err, erroreGiàChiusa) {
		return "", a.avviaDopoLaRipresa(ctx)
	}
	var errRimesso, errProva error
	if err != nil {
		var g *giro
		if g, errRimesso = a.quadroRimesso(id, u, giornale.Interrotta); errRimesso == nil {
			return a.finisciIlRitorno(ctx, id, g)
		}
		if g, errProva = a.quadroInProva(id, u, giornale.Interrotta); errProva == nil {
			return a.finisciLaProva(ctx, id, g)
		}
	}
	if err := a.segnaTentativo(id); err != nil {
		return rifiuto(err)
	}
	if _, err := a.quadroIntatto(id, u); err != nil {
		if errRimesso != nil {
			err = fmt.Errorf("%w; non è un ritorno con il database già rimesso: %w; e non è una versione nuova in prova: %w", err, errRimesso, errProva)
		}
		return rifiuto(err)
	}
	l, err := prendiConCalma(ctx, giornale.TieniAggiornamento, a.cartellaDati)
	if err != nil {
		return rifiuto(err)
	}
	defer func() { _ = l.Rilascia() }() // già lasciato prima dell'avvio; qui solo per i rifiuti
	g, err := a.quadroIntatto(id, u)
	if err != nil {
		return rifiuto(err)
	}
	// Quello che si vede di current può non essere ancora sul disco, se è morto solo il comando e non il PC: prima di partire
	// con questa versione, e di togliere l'altra, si rende durevole.
	if err := fsyncDellaCartella(a.radice); err != nil {
		return rifiuto(fmt.Errorf("current non è sicuro sul disco: %w", err))
	}
	if g.installata {
		// Come in chiudi: una versione mai diventata corrente che resta in releases farebbe rifiutare lo stesso aggiornamento.
		if err := a.togliVersione(a.radice, g.ric.Versione); err != nil {
			return "", fmt.Errorf("operazione %s interrotta, non la riprendo da solo: la versione copiata e mai usata %s/%s non si "+
				"toglie, o si è tolta solo in parte: %w. Database, current e stato non toccati", id, aggiorna.CartellaReleases,
				g.ric.Versione, err)
		}
	}
	err = g.registra(aggiorna.EsitoFallitoPrima, motivoRipresa)
	if err := errors.Join(err, l.Rilascia()); err != nil {
		return "", err
	}
	return aggiorna.EsitoFallitoPrima, a.avviaDopoLaRipresa(ctx)
}

func (a *ambiente) avviaDopoLaRipresa(ctx context.Context) error {
	if err := a.servizio.Avvia(context.WithoutCancel(ctx)); err != nil {
		return fmt.Errorf("operazione interrotta già chiusa, ma l'avvio del servizio non è riuscito: %w", err)
	}
	return nil
}

// segnaTentativo scrive il segno prima di guardare il disco: così vale un solo tentativo per accensione anche se
// l'aiutante si ferma a metà, e dopo un altro blackout si riprova.
func (a *ambiente) segnaTentativo(id string) error {
	acc, err := a.accensione()
	if err != nil {
		return err
	}
	file := filepath.Join(a.cartellaStato, NomeRipresa)
	già, err := GiàTentata(file, id, acc)
	if err != nil {
		return err
	}
	if già {
		return errors.New("già provato in questa accensione del PC")
	}
	return a.scriviSegno(NomeRipresa, tentativo{Id: id, Accensione: acc})
}

// scriviSegno scrive un piccolo file JSON dell'aiutante nella cartella dello stato, leggibile da serve.
func (a *ambiente) scriviSegno(nome string, v any) error {
	b, err := jsonv2.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(a.cartellaStato, "."+nome+"-*.tmp")
	if err != nil {
		return fmt.Errorf("%s: %w", nome, err)
	}
	defer func() { _ = os.Remove(f.Name()) }() // dopo la rinomina non c'è più
	_, err = f.Write(append(b, '\n'))
	err = errors.Join(err, f.Chmod(0o644), f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), filepath.Join(a.cartellaStato, nome))
	}
	if err == nil {
		err = fsyncDellaCartella(a.cartellaStato)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", nome, err)
	}
	return nil
}

// nomeInstallazione dice quale operazione sta copiando quale versione in releases. Il giornale lo può scrivere l'utente del
// servizio: da solo non basta perché root tolga una versione.
const nomeInstallazione = "installazione.json"

type installazione struct {
	Id       string `json:"id"`
	Versione string `json:"versione"`
}

// segnaInstallazione scrive il segno solo se la versione non c'è ancora: una che c'era già non è di questo giro.
func (a *ambiente) segnaInstallazione(id, versione string) error {
	if _, err := os.Lstat(filepath.Join(a.radice, aggiorna.CartellaReleases, versione)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return a.scriviSegno(nomeInstallazione, installazione{Id: id, Versione: versione})
}

// installataDa dice se la versione risulta copiata dall'operazione id. Un segno che non si legge vale no: la versione resta.
func (a *ambiente) installataDa(id, versione string) bool {
	b, err := os.ReadFile(filepath.Join(a.cartellaStato, nomeInstallazione))
	var i installazione
	return err == nil && jsonv2.Unmarshal(b, &i) == nil && i == installazione{Id: id, Versione: versione}
}

// quadroIntatto riconosce il quadro «database mai toccato», in sola lettura, e dà il giro con cui scrivere l'esito. Devono
// valere tutte insieme:
//   - giornale «interrotta» con quell'id, un aggiornamento o un torna-indietro fra due versioni diverse;
//   - current sulla versione di partenza;
//   - nello stato, per quell'id, niente, oppure «fallito» senza dati messi da parte, oppure, solo per un torna-indietro,
//     «dati-in-movimento» con niente ancora spostato (cartellaDelMovimento, slice 274). Un «dati-in-movimento» di un'altra
//     operazione solo se è già stata risolta a mano (DatiInMovimento): l'esito della ripresa lo coprirebbe;
//   - gestrip.db al suo posto, e nessun pezzo di un database messo da parte da quell'operazione;
//   - per il torna-indietro, l'aggiornamento da disfare ancora riconoscibile e la sua copia ancora intera.
func (a *ambiente) quadroIntatto(id string, u Utente) (*giro, error) {
	let := giornale.Leggi(a.cartellaDati)
	r := let.Reg
	if let.Stato != giornale.Interrotta || !aggiorna.IdValido(id) || r.Id != id {
		return nil, fmt.Errorf("il giornale dice «%s» o parla di un'altra operazione", let.Stato)
	}
	torna := r.Operazione == giornale.OperazioneTornaIndietro
	if (!torna && r.Operazione != giornale.OperazioneAggiornamento) || r.Da == "" || r.A == "" || r.Da == r.A {
		return nil, errors.New("nel giornale non c'è un aggiornamento o un torna-indietro fra due versioni")
	}
	s, presente, err := a.leggiStatoConCalma()
	if err != nil {
		return nil, err
	}
	u0 := s.UltimoScambio
	suo := presente && u0.Id == id
	if suo {
		switch u0.Esito {
		case aggiorna.EsitoRiuscito, aggiorna.EsitoRitornato, aggiorna.EsitoFallitoPrima, aggiorna.EsitoRientrato:
			return nil, erroreGiàChiusa
		}
		// Per l'aggiornamento «dati-in-movimento» non si accetta mai: resta fermo.
		inMovimento := torna && u0.Esito == aggiorna.EsitoDatiInMovimento && u0.Da == r.Da
		if !inMovimento && (u0.Esito != aggiorna.EsitoFallito || u0.DatiNuovi != "") {
			return nil, fmt.Errorf("l'esito scritto è «%s»: i dati possono essere già stati spostati", u0.Esito)
		}
		// Un riavvio del solo servizio non dice che cosa c'è davvero sul disco.
		if strings.HasPrefix(u0.Messaggio, aggiorna.InizioCurrentIncerto) {
			return nil, errors.New("il cambio di versione non era sicuro sul disco: serve chi ti aiuta con GestRip")
		}
		// La partenza può mancare: un «fallito» prima di leggere current.
		if u0.A != r.A || (u0.Da != r.Da && u0.Da != "") {
			return nil, fmt.Errorf("l'esito «%s» parla di altre versioni", u0.Esito)
		}
	}
	if !suo {
		if err := DatiInMovimento(a.cartellaDati, u0); err != nil {
			return nil, err
		}
	}
	c, err := aggiorna.Corrente(a.radice)
	if err != nil {
		return nil, err
	}
	if c.String() != r.Da {
		return nil, fmt.Errorf("current è la versione %s, non quella di partenza %s", c, r.Da)
	}
	g := &giro{a: a, ric: Richiesta{Id: id, Versione: r.A}, da: r.Da, utente: u}

	dfd, err := a.apriCartellaDellUtente(unix.AT_FDCWD, a.cartellaDati, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dfd) }() // solo lettura
	db, err := a.fileDellUtente(dfd, NomeDatabase, u, 0o022)
	if err != nil {
		return nil, err
	}
	if !db.presente {
		return nil, errors.New("il database non è al suo posto")
	}
	if err := a.nienteMessoDaParte(dfd, id, u); err != nil {
		return nil, err
	}
	if suo && u0.Esito == aggiorna.EsitoDatiInMovimento {
		if err := a.cartellaDelMovimento(dfd, id, u0.DatiNuovi, u); err != nil {
			return nil, err
		}
	}
	if !torna {
		// Se c'è e risulta copiata da questa operazione, non è mai stata usata: current è ancora sulla partenza.
		if s.Massimo != r.A && a.installataDa(id, r.A) {
			fi, err := os.Lstat(filepath.Join(a.radice, aggiorna.CartellaReleases, r.A))
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			g.installata = err == nil && fi.IsDir()
		}
		return g, nil
	}
	stesse := u0.Da == r.Da && u0.A == r.A
	switch {
	case suo:
		g.riferimento = u0.Riferimento
		if g.riferimento == "" {
			return nil, errors.New("l'esito già scritto non dice quale aggiornamento si stava disfacendo")
		}
	case presente && u0.Esito == aggiorna.EsitoRiuscito && u0.A == r.Da && u0.Da == r.A:
		g.riferimento = u0.Id
	case presente && (u0.Esito == aggiorna.EsitoFallito || u0.Esito == aggiorna.EsitoFallitoPrima) && u0.DatiNuovi == "" &&
		u0.Riferimento != "" && stesse:
		g.riferimento = u0.Riferimento // un tentativo fallito prima, rifatto
	default:
		return nil, errors.New("lo stato non dice quale aggiornamento si stava disfacendo")
	}
	cfd, err := a.apriCopia(dfd, g.riferimento, u)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(cfd) }() // solo lettura
	if _, err := a.controllaCopiaIn(cfd, u); err != nil {
		return nil, err
	}
	return g, nil
}

// cartellaDelMovimento: i dati_nuovi di «dati-in-movimento» sono proprio la cartella dell'operazione id in messi-da-parte, e
// c'è, con dentro la cartella media (mettiDaParteIMedia la crea sempre, prima dello stato, anche senza un archivio media). Che non ci
// sia altro lo dice già nienteMessoDaParte: dopo un rientro cominciato c'è anche il database
// dell'attuale o prima-provata.
func (a *ambiente) cartellaDelMovimento(dfd int, id, datiNuovi string, u Utente) error {
	nome := filepath.Base(datiNuovi)
	if suo, _, ok := LeggiNomeMessiDaParte(nome); !ok || suo != id || datiNuovi != filepath.Join(a.cartellaDati, CartellaMessiDaParte, nome) {
		return fmt.Errorf("lo stato mette i dati da parte in %s, che non è la cartella di questa operazione", datiNuovi)
	}
	pfd, err := a.apriMessiDaParte(dfd, u)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(pfd) }() // solo lettura
	fd, err := a.apriCartellaDellUtente(pfd, nome, u)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fd) }() // solo lettura
	mfd, err := a.apriCartellaDellUtente(fd, CartellaMedia, u)
	if err != nil {
		return err
	}
	return unix.Close(mfd)
}

// nienteMessoDaParte: nella cartella dei dati non c'è nessun gestrip.db.dopo-<id>…, e nelle cartelle …-<id> di
// messi-da-parte nessun file del database (i collegamenti dei media sì: si fanno prima).
func (a *ambiente) nienteMessoDaParte(dfd int, id string, u Utente) error {
	nomi, err := nomiDi(dfd)
	if err != nil {
		return err
	}
	for _, n := range nomi {
		if strings.HasPrefix(n, NomeDatabase+".dopo-"+id) {
			return fmt.Errorf("c'è un database messo da parte (%s)", n)
		}
	}
	pfd, err := a.apriMessiDaParte(dfd, u)
	if errors.Is(err, unix.ENOENT) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(pfd) }() // solo lettura
	cartelle, err := nomiDi(pfd)
	if err != nil {
		return err
	}
	for _, c := range cartelle {
		if !strings.HasSuffix(c, "-"+id) {
			continue
		}
		// Può essere ancora di root: creaCartella la dà all'utente del servizio solo dopo averla aperta.
		fd, err := unix.Openat(pfd, c, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return fmt.Errorf("%s/%s: %w", CartellaMessiDaParte, c, err)
		}
		dentro, err := nomiDi(fd)
		_ = unix.Close(fd) // solo lettura
		if err != nil {
			return err
		}
		for _, n := range dentro {
			if n != CartellaMedia {
				return fmt.Errorf("in %s/%s c'è %s: il database può essere già stato spostato", CartellaMessiDaParte, c, n)
			}
		}
	}
	return nil
}
