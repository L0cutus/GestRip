package main

// La pagina «Aggiornamenti» del titolare (slice 216b, D-226): serve mette insieme quello che sa in memoria (versione,
// canale, controllo giornaliero della 213 con l'ultimo controllo e la versione pronta, dati messi da parte della
// pulizia della 216a con le date del banner) e quello che legge dal disco solo quando la pagina si apre, con un tempo
// massimo: giornale, file di stato dell'aiutante, versioni in releases, spazio di copie e dati messi da parte, e se
// c'è un aggiornamento da disfare (gli stessi controlli leggeri della pagina del torna-indietro, senza conteggi). In
// sola lettura: niente scritto sul disco né nel database, nessuna richiesta all'aiutante, nessuna riga del registro.
// Dalla 213b legge anche la prenotazione notturna; prenotarla e annullarla sono in notte_pagina.go.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pulizia"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/web"
)

// Motivi del controllo degli aggiornamenti spento (riga del registro di serve; spentoPerLaPagina li dice al titolare).
const (
	motivoSenzaIndirizzo = "aggiornamenti_indirizzo vuoto"
	motivoSviluppo       = "programma di sviluppo"
	motivoSenzaChiavi    = "nessuna chiave di firma"
	motivoCopiaIsolata   = "copia isolata"
	motivoSenzaLavori    = "lavori automatici spenti"
	// motivoNelRegistro è la riga del registro di serve quando il controllo non si crea per la copia isolata o per i
	// lavori automatici spenti (com'era prima della 216b); la pagina distingue i due casi.
	motivoNelRegistro = "lavori automatici spenti o copia isolata"
)

// spentoPerLaPagina è il motivo del controllo spento in parole per il titolare (mai l'indirizzo né le chiavi).
func spentoPerLaPagina(motivo string) string {
	switch motivo {
	case motivoSenzaIndirizzo:
		return "manca l'indirizzo del server degli aggiornamenti (lo imposta chi ti aiuta con GestRip)"
	case motivoSviluppo:
		return "questo è un programma di sviluppo"
	case motivoSenzaChiavi:
		return "il programma non ha ancora le chiavi per controllare le firme degli aggiornamenti"
	case motivoCopiaIsolata:
		return "questa è una copia isolata"
	case motivoSenzaLavori:
		return "i lavori automatici sono spenti (sviluppo o prove)"
	}
	return motivo
}

// paginaAggiornamentiDiServe è web.PaginaAggiornamenti.
type paginaAggiornamentiDiServe struct {
	// a dà i percorsi (database, radice, file di stato) e il programma; gli stessi di gestrip torna-indietro.
	a         *ambienteAggiorna
	canale    string
	indirizzo bool
	// controllo è il controllo degli aggiornamenti della 213 (nil se spento, con il motivo in parole in spento).
	controllo *aggiornamenti.Controllore
	spento    string
	// pulizia è la pulizia dei resti della 216a (nil se non gira).
	pulizia *pulizia.Pulitore
	isolata bool
	tempo   time.Duration
	// registro riceve le righe degli errori (nil: niente); prima, se c'è, si chiama all'inizio di ogni parte letta
	// dal disco (agganci per i test: una parte che si blocca o va in panico).
	registro *slog.Logger
	prima    func(parte string)
	// giàDetti sono i nomi già scritti da nonCartella finché serve resta acceso (nil: ogni volta).
	giàDetti *sync.Map
}

// nonCartella scrive una volta sola per nome (con giàDetti) la riga di una scambio-prima o messi-da-parte che non è
// una cartella vera, come la pulizia della 216a per i collegamenti: non a ogni visita della pagina.
func (s paginaAggiornamentiDiServe) nonCartella(nome string) {
	if s.giàDetti != nil {
		if _, detto := s.giàDetti.LoadOrStore(nome, true); detto {
			return
		}
	}
	s.log().Warn("aggiornamenti: pagina, non è una cartella vera: non si conta", "voce", nome)
}

// Testi delle parti che mancano: fissi, senza percorsi (l'errore intero va solo nel registro).
const (
	testoScaduto           = "la lettura ci ha messo troppo e si è fermata, per non rallentare il programma: riprova più tardi"
	testoSpazioScaduto     = "il conto dello spazio ci ha messo troppo e si è fermato, per non rallentare il programma: riprova più tardi"
	testoNonRiuscita       = "questa parte non si è potuta leggere per un errore del programma: chiedi a chi ti aiuta con GestRip"
	testoSpazioNonRiuscito = "lo spazio non si è potuto contare: chiedi a chi ti aiuta con GestRip"
	testoNonControllato    = "non controllato (tempo scaduto o errore): riprova più tardi"
	testoIsolata           = "non si guarda da una copia isolata: qui c'è la copia, non la macchina"
)

// Le parti della pagina lette dal disco (nel registro e negli agganci dei test).
const (
	parteGiornale      = "giornale"
	parteStato         = "stato"
	parteVersioni      = "versioni"
	parteSpazio        = "spazio"
	parteTornaIndietro = "torna-indietro"
)

// parteFinita, se c'è, si chiama quando la goroutine di una parte finisce (anche dopo il tempo scaduto). Serve ai
// test: nessuna goroutine resta bloccata.
var parteFinita func(parte string)

// esitoParte è come è andata una parte.
type esitoParte int

const (
	parteFatta esitoParte = iota
	parteScaduta
	parteNonRiuscita
)

func (s paginaAggiornamentiDiServe) log() *slog.Logger {
	if s.registro == nil {
		return slog.New(slog.DiscardHandler)
	}
	return s.registro
}

// entro fa la parte f in sottofondo e ne aspetta il risultato al più fino alla fine di ctx (parteScaduta: f può
// finire dopo, il canale ha posto e il suo risultato non si usa). Con ctx già finito f non parte. Un panico in f è
// una riga nel registro e parteNonRiuscita, mai uno stop di serve.
func entro[T any](ctx context.Context, s paginaAggiornamentiDiServe, parte string, f func() T) (T, esitoParte) {
	type risultato struct {
		v      T
		panico bool
	}
	var zero T
	if ctx.Err() != nil {
		return zero, parteScaduta
	}
	ch := make(chan risultato, 1)
	go func() {
		defer func() {
			if parteFinita != nil {
				parteFinita(parte)
			}
		}()
		defer func() {
			if v := recover(); v != nil {
				s.log().Error("aggiornamenti: pagina, parte interrotta da un panico", "parte", parte, "tipo", fmt.Sprintf("%T", v),
					"stack", string(debug.Stack()))
				ch <- risultato{panico: true}
			}
		}()
		if s.prima != nil {
			s.prima(parte)
		}
		ch <- risultato{v: f()}
	}()
	select {
	case r := <-ch:
		if r.panico {
			return zero, parteNonRiuscita
		}
		return r.v, parteFatta
	case <-ctx.Done():
		return zero, parteScaduta
	}
}

// problema è il testo di una parte non fatta.
func problema(e esitoParte, scaduto string) string {
	if e == parteScaduta {
		return scaduto
	}
	return testoNonRiuscita
}

// Stato è lo stato della pagina.
func (s paginaAggiornamentiDiServe) Stato(ctx context.Context) web.StatoAggiornamenti {
	st := web.StatoAggiornamenti{Versione: s.a.programma, Canale: s.canale, IndirizzoImpostato: s.indirizzo, ControlloSpento: s.spento}
	if s.controllo != nil {
		if u, ok := s.controllo.Ultimo(); ok {
			st.UltimoControllo = &web.ControlloFatto{Quando: u.Quando, Esito: esitoDelControlloInParole(u)}
		}
		if p, ok := s.controllo.Pronto(); ok {
			st.Disponibile, st.CanaleDisponibile = p.Versione, p.Canale
		}
	}
	cc, ferma := context.WithTimeout(ctx, s.tempo)
	defer ferma()
	dati := filepath.Dir(s.a.db)
	var e esitoParte
	if st.Giornale, e = entro(cc, s, parteGiornale, func() web.UltimaOperazione { return ultimaDelGiornale(dati) }); e != parteFatta {
		st.Giornale = web.UltimaOperazione{Problema: problema(e, testoScaduto)}
	}
	// Nella copia isolata il file di stato e le versioni sono quelli della macchina, non della copia: non si leggono.
	if s.isolata {
		st.Stato, st.VersioniProblema = web.UltimaOperazione{Problema: testoIsolata}, testoIsolata
	} else {
		if st.Stato, e = entro(cc, s, parteStato, func() web.UltimaOperazione { return ultimoScambio(s.a.fileStato, dati) }); e != parteFatta {
			st.Stato = web.UltimaOperazione{Problema: problema(e, testoScaduto)}
		}
		s.versioni(cc, &st)
	}
	s.spazio(cc, dati, &st)
	// La prenotazione notturna (slice 213b): il file nella cartella dei dati, anche nella copia isolata (lì di solito
	// non c'è: non viaggia con i backup).
	s.prenotazioneNelloStato(cc, &st)
	if !s.isolata {
		if st.DaDisfare, e = entro(cc, s, parteTornaIndietro, s.daDisfare); e != parteFatta {
			st.DaDisfareProblema = testoNonControllato
		}
	}
	return st
}

// versioni mette in st le versioni tenute in releases e la corrente.
func (s paginaAggiornamentiDiServe) versioni(cc context.Context, st *web.StatoAggiornamenti) {
	type versioni struct {
		tenute   []string
		corrente string
		err      error
	}
	v, e := entro(cc, s, parteVersioni, func() versioni {
		t, err := aggiorna.VersioniInstallate(s.a.radice)
		c, errC := aggiorna.Corrente(s.a.radice)
		r := versioni{tenute: t, err: err}
		if errC == nil {
			r.corrente = c.String()
		}
		return r
	})
	switch {
	case e != parteFatta:
		st.VersioniProblema = problema(e, testoScaduto)
	case v.err != nil:
		s.log().Warn("aggiornamenti: pagina, versioni installate non lette", "motivo", v.err.Error())
		st.VersioniProblema = "le versioni installate non si leggono: chiedi a chi ti aiuta con GestRip"
	default:
		st.Versioni, st.Corrente = v.tenute, v.corrente
	}
}

// spazio mette in st lo spazio dei resti, con le date della pulizia.
func (s paginaAggiornamentiDiServe) spazio(cc context.Context, dati string, st *web.StatoAggiornamenti) {
	type spazio struct {
		sp  web.SpazioAggiornamenti
		err error
	}
	sp, e := entro(cc, s, parteSpazio, func() spazio {
		r, err := spazioDegliAggiornamenti(cc, dati, filepath.Base(s.a.db), s.nonCartella)
		return spazio{r, err}
	})
	switch {
	case e == parteScaduta || (e == parteFatta && sp.err != nil && cc.Err() != nil):
		st.Spazio = web.SpazioAggiornamenti{Problema: testoSpazioScaduto}
	case e == parteNonRiuscita:
		st.Spazio = web.SpazioAggiornamenti{Problema: testoNonRiuscita}
	case sp.err != nil:
		s.log().Warn("aggiornamenti: pagina, spazio non contato", "motivo", sp.err.Error())
		st.Spazio = web.SpazioAggiornamenti{Problema: testoSpazioNonRiuscito}
	default:
		st.Spazio = s.conLeDate(sp.sp)
	}
}

// esitoDelControlloInParole è l'esito dell'ultimo controllo per il titolare.
func esitoDelControlloInParole(u aggiornamenti.UltimoControllo) string {
	switch u.Esito {
	case aggiornamenti.ControlloFatto:
		if u.Pronta != "" {
			return "fatto, c'è la versione " + u.Pronta
		}
		return "fatto, nessuna versione nuova"
	case aggiornamenti.ControlloRifiutato:
		return "il server ha dato un aggiornamento non valido, che non si usa: si riprova domani"
	}
	return "non riuscito (rete, server o disco): si riprova più tardi"
}

// daDisfare è il controllo leggero del link al torna-indietro: lo stesso della sua pagina (versione corrente uguale al
// programma, aggiornamentoDaDisfare: giornale, stato dell'aiutante, versione di prima e copia), senza conteggi.
func (s paginaAggiornamentiDiServe) daDisfare() bool {
	if c, err := aggiorna.Corrente(s.a.radice); err != nil || c.String() != s.a.programma {
		return false
	}
	_, err := s.a.aggiornamentoDaDisfare()
	return err == nil
}

// ultimaDelGiornale è l'ultima operazione del giornale della cartella dei dati (giornale.Leggi non crea niente).
func ultimaDelGiornale(dati string) web.UltimaOperazione {
	let := giornale.Leggi(dati)
	switch {
	case let.Stato == giornale.Illeggibile:
		return web.UltimaOperazione{Problema: "il giornale delle operazioni non si legge: chiedi a chi ti aiuta con GestRip (gestrip giornale stato)"}
	case let.Reg == nil || let.Stato == giornale.Nessuna:
		return web.UltimaOperazione{Nessuna: true}
	}
	r := let.Reg
	if let.Stato == giornale.RisoltaAMano && r.Risolta != nil {
		return risoltaAMano(dati, r.Risolta)
	}
	u := web.UltimaOperazione{Operazione: r.Operazione, Da: r.Da, A: r.A, Esito: let.Stato.String()}
	if u.Operazione == "" {
		u.Operazione = "operazione senza nome"
	}
	if testo, ok := richiusaDaSola(r); ok { // slice 269
		u.Esito += ". " + testo
	}
	switch {
	case r.Finita != nil:
		u.Quando = *r.Finita
	case r.Iniziata != nil:
		u.Quando = *r.Iniziata
	}
	return u
}

// risoltaAMano è il giornale risolto a mano dal tecnico (slice 223): l'ora della risoluzione e, se il giornale di prima
// conservato nello storico si legge, ha un nome e non è a sua volta una risoluzione, l'operazione risolta. La nota del
// tecnico non va sulla pagina.
func risoltaAMano(dati string, ris *giornale.Risoluzione) web.UltimaOperazione {
	u := web.UltimaOperazione{RisoltaAMano: true, Quando: ris.Quando}
	if prima, err := giornale.LeggiStorico(dati, ris.Storico); err == nil && prima.Risolta == nil && prima.Operazione != "" {
		u.Operazione, u.Da, u.A = prima.Operazione, prima.Da, prima.A
	}
	return u
}

// esitiInParole sono gli esiti dello stato dell'aiutante per il titolare.
var esitiInParole = map[string]string{
	aggiorna.EsitoRiuscito:        "riuscito",
	aggiorna.EsitoFallito:         "non riuscito: serve chi ti aiuta con GestRip",
	aggiorna.EsitoRitornoInCorso:  "ritorno alla versione di prima in corso",
	aggiorna.EsitoRitornato:       "tornato da solo alla versione di prima, perché la nuova non rispondeva",
	aggiorna.EsitoFallitoPrima:    "non fatto: fermato prima dello scambio, GestRip è rimasto com'era",
	aggiorna.EsitoRientroInCorso:  "rientro alla versione attuale in corso",
	aggiorna.EsitoCambioInCorso:   "cambio di versione in corso",
	aggiorna.EsitoProvaInCorso:    "controllo della versione nuova in corso",
	aggiorna.EsitoDatiInMovimento: "spostamento dei dati in corso",
	aggiorna.EsitoRientrato:       "tornato alla versione attuale, perché quella di prima non rispondeva",
}

// fraseStatoRicostruito prende il posto dell'esito dopo gestrip ricostruisci-stato (slice 289a, D-292): non è un'operazione non riuscita.
// PROVVISORIA finché Stefano non la approva: sta solo qui e nel capitolo 15 del manuale.
const fraseStatoRicostruito = "sistemato a mano da chi ti aiuta con GestRip. Puoi aggiornare; non puoi tornare alla versione di prima."

// esitiDiPassaggio: l'aiutante sta ancora lavorando, o si è fermato lì.
var esitiDiPassaggio = []string{aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso, aggiorna.EsitoDatiInMovimento,
	aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRientroInCorso}

// ultimoScambio è l'ultimo scambio del file di stato dell'aiutante (aggiorna.LeggiStato non crea niente). Un esito di passaggio può
// restare lì per sempre (aiutante ucciso, giornale risolto a mano): è «in corso» solo se il giornale di dati ha quell'operazione ancora
// aperta (slice 283).
func ultimoScambio(file, dati string) web.UltimaOperazione {
	s, presente, err := aggiorna.LeggiStato(file)
	switch {
	case err != nil:
		return web.UltimaOperazione{Problema: "il file di stato dell'aiutante degli aggiornamenti non si legge: chiedi a chi ti aiuta con GestRip"}
	case !presente || s.UltimoScambio.Esito == "":
		return web.UltimaOperazione{Nessuna: true}
	}
	u := s.UltimoScambio
	if strings.HasPrefix(u.Messaggio, aggiorna.InizioStatoRicostruito) {
		return web.UltimaOperazione{Quando: u.Quando, Esito: fraseStatoRicostruito}
	}
	op := operazioneAggiornamento
	if u.Riferimento != "" {
		op = operazioneTornaIndietro
	}
	e, ok := esitiInParole[u.Esito]
	if !ok {
		e = visibile(u.Esito)
	}
	if slices.Contains(esitiDiPassaggio, u.Esito) {
		if r := giornale.Leggi(dati).Reg; r == nil || r.Id != u.Id || r.Esito != "" { // risolta a mano: non ha più l'id
			e = "interrotto prima della fine"
		}
	}
	return web.UltimaOperazione{Operazione: op, Da: u.Da, A: u.A, Quando: u.Quando, Esito: e}
}

// conLeDate aggiunge ai gruppi messi da parte versione e date della pulizia, con la stessa conversione del banner.
func (s paginaAggiornamentiDiServe) conLeDate(sp web.SpazioAggiornamenti) web.SpazioAggiornamenti {
	if s.pulizia == nil {
		return sp
	}
	sp.Regole = &web.RegolePulizia{CopieDaTenere: pulizia.CopieDaTenere, GiorniConservazione: pulizia.GiorniConservazione,
		GiorniAvviso: pulizia.GiorniAvviso, Fascia: pulizia.FasciaInParole()}
	voci := map[string]pulizia.Voce{}
	for _, v := range s.pulizia.Voci() {
		voci[v.Nome] = v
	}
	for i := range sp.MessiDaParte {
		if v, ok := voci[sp.MessiDaParte[i].Cosa]; ok {
			sp.MessiDaParte[i].MessaDaParte = messaDaParteDi(v)
		}
	}
	return sp
}

// gruppo è un gruppo messo da parte trovato sul disco, con l'ora del nome per l'ordine.
type gruppo struct {
	g      web.GruppoMessoDaParte
	quando time.Time
}

// spazioDegliAggiornamenti conta lo spazio dei resti degli aggiornamenti nella cartella dei dati (base è il nome del
// database): scambio-prima, copie prima delle migrazioni, messi-da-parte/<…>, gruppi gestrip.db.dopo-…. Solo i nomi
// esatti che riconosce la pulizia; senza seguire i collegamenti simbolici (una cartella che è un collegamento non si
// apre, un collegamento dentro non conta). Una cartella che manca conta zero.
func spazioDegliAggiornamenti(ctx context.Context, dati, base string, nonCartella func(nome string)) (web.SpazioAggiornamenti, error) {
	if nonCartella == nil {
		nonCartella = func(string) {}
	}
	var sp web.SpazioAggiornamenti
	voci, err := os.ReadDir(dati)
	if err != nil {
		return sp, err
	}
	var gruppi []gruppo
	dopo := map[string]int{}
	for _, e := range voci {
		if err := ctx.Err(); err != nil {
			return sp, err
		}
		nome := e.Name()
		if _, _, ok := db.LeggiNomePrimaDi(nome, base); ok && e.Type().IsRegular() {
			sp.CopieMigrazione.Voci++
			if err := aggiungiFile(filepath.Join(dati, nome), &sp.CopieMigrazione); err != nil {
				return sp, err
			}
			continue
		}
		if _, q, b, _, ok := scambio.LeggiNomeDopo(nome); ok && e.Type().IsRegular() {
			i, c := dopo[b]
			if !c {
				i = len(gruppi)
				dopo[b] = i
				gruppi = append(gruppi, gruppo{g: web.GruppoMessoDaParte{MessaDaParte: web.MessaDaParte{Cosa: b}}, quando: q})
			}
			if err := aggiungiFile(filepath.Join(dati, nome), &gruppi[i].g.Occupato); err != nil {
				return sp, err
			}
		}
	}
	copie := filepath.Join(dati, scambio.CartellaCopie)
	if ok, err := cartellaVera(copie, nonCartella); err != nil {
		return sp, err
	} else if ok {
		dentro, err := leggiCartella(copie)
		if err != nil {
			return sp, err
		}
		for _, e := range dentro {
			if e.Type() == fs.ModeDir && aggiorna.IdValido(e.Name()) {
				sp.CopieScambio.Voci++
				if err := contaOccupato(ctx, filepath.Join(copie, e.Name()), &sp.CopieScambio); err != nil {
					return sp, err
				}
			}
		}
	}
	messi := filepath.Join(dati, scambio.CartellaMessiDaParte)
	if ok, err := cartellaVera(messi, nonCartella); err != nil {
		return sp, err
	} else if ok {
		dentro, err := leggiCartella(messi)
		if err != nil {
			return sp, err
		}
		for _, e := range dentro {
			_, q, ok := scambio.LeggiNomeMessiDaParte(e.Name())
			if !ok || e.Type() != fs.ModeDir {
				continue
			}
			g := gruppo{g: web.GruppoMessoDaParte{MessaDaParte: web.MessaDaParte{Cosa: filepath.Join(scambio.CartellaMessiDaParte, e.Name())}}, quando: q}
			if err := contaOccupato(ctx, filepath.Join(messi, e.Name()), &g.g.Occupato); err != nil {
				return sp, err
			}
			gruppi = append(gruppi, g)
		}
	}
	slices.SortStableFunc(gruppi, func(a, b gruppo) int { return a.quando.Compare(b.quando) })
	for _, g := range gruppi {
		sp.MessiDaParte = append(sp.MessiDaParte, g.g)
	}
	return sp, nil
}

// cartellaVera dice se p è una cartella vera; falso senza errore se non c'è o se non è una cartella vera (per esempio
// un collegamento simbolico, che non si segue: una riga nel registro e niente contato, come fa la pulizia).
func cartellaVera(p string, nonCartella func(nome string)) (bool, error) {
	fi, err := os.Lstat(p)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case !fi.IsDir():
		nonCartella(filepath.Base(p))
		return false, nil
	}
	return true, nil
}

// leggiCartella è os.ReadDir con una cartella sparita intanto (tolta dalla pulizia o da un torna-indietro) vuota.
func leggiCartella(p string) ([]fs.DirEntry, error) {
	v, err := os.ReadDir(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return v, err
}

// aggiungiFile aggiunge a o un file normale (Lstat): i byte, o un file condiviso se ha altri collegamenti fissi. Un
// file sparito intanto non conta e non è un errore.
func aggiungiFile(p string, o *web.Occupato) error {
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	aggiungi(fi, o)
	return nil
}

func aggiungi(fi fs.FileInfo, o *web.Occupato) {
	if !fi.Mode().IsRegular() {
		return
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
		o.Condivisi++
		return
	}
	o.Byte += fi.Size()
}

// dopoElenco, se c'è, si chiama per ogni file normale prima di leggerne la dimensione. Serve ai test (un file che
// sparisce durante il conto).
var dopoElenco func(p string)

// contaOccupato aggiunge a o i file normali sotto dir, senza seguire i collegamenti simbolici (WalkDir non li segue),
// fermandosi quando ctx finisce. Un file o una cartella spariti intanto (pulizia, torna-indietro) non contano.
func contaOccupato(ctx context.Context, dir string, o *web.Occupato) error {
	return filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if !e.Type().IsRegular() {
			return nil
		}
		if dopoElenco != nil {
			dopoElenco(p)
		}
		fi, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		aggiungi(fi, o)
		return nil
	})
}
