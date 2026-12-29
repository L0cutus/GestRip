// Package pulizia è la pulizia dei resti degli aggiornamenti nella cartella dei dati (slice 216a, D-226; base D-203):
// le copie del database di prima degli scambi (scambio-prima/<id>), le copie prima delle migrazioni
// (gestrip.db.prima-di-…), i dati messi da parte dal ritorno automatico (gestrip.db.dopo-…, 212) e dal torna-indietro
// (messi-da-parte/<…>, 214 e 214b) e la versione scaricata quando il controllo degli aggiornamenti è spento.
//
// Gira in serve, come utente del servizio, una volta al giorno (Lavoro). Le versioni in /opt/gestrip/releases le pota
// l'aiutante root (aggiorna.PotaVersioni). Regole in docs/SVILUPPO.md, «Pulizia dei resti degli aggiornamenti (slice
// 216a, D-226)».
package pulizia

import (
	"context"
	"database/sql"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Regole di Stefano (D-203, D-226).
const (
	// GiorniConservazione: i dati messi da parte si cancellano dopo 90 giorni, contati dalla data nel nome.
	GiorniConservazione = 90
	// GiorniAvviso: il banner del titolare comincia 14 giorni prima, cioè dal 76° giorno.
	GiorniAvviso = 14
	// CopieDaTenere: le ultime copie del database di prima degli scambi (scambio-prima/<id>).
	CopieDaTenere = 3
	// CopieMigrazioneDaTenere: le ultime copie del database fatte prima delle migrazioni.
	CopieMigrazioneDaTenere = 3
)

// Operazioni del giornale che la pulizia riconosce (le stesse di cmd/gestrip: lo controlla un test).
const (
	OperazioneAggiornamento = "aggiornamento"
	OperazioneTornaIndietro = "torna-indietro"
)

// PrefissoTemporanea apre il nome che una voce prende prima di essere cancellata: .pulizia-<16 cifre esadecimali>,
// nella stessa cartella. Una voce rinominata così non sembra più valida a nessuno; se la cancellazione si interrompe,
// il resto lo toglie il giro dopo.
const PrefissoTemporanea = ".pulizia-"

// Tipi delle voci (anche nei dati dell'audit).
const (
	TipoCopiaScambio    = "scambio_prima"
	TipoCopiaMigrazione = "prima_di_migrazione"
	TipoMessiDaParte    = "messi_da_parte"
	TipoDopoRitorno     = "dopo_ritorno"
	TipoTemporanea      = "temporanea"
)

// Righe dell'audit (attore AttoreAudit, risorsa «update»).
const (
	// AzionePulizia: una riga per tipo con quante voci sono state cancellate (e, per i dati messi da parte, i nomi).
	AzionePulizia = "aggiornamenti.pulizia"
	// AzioneInScadenza: una riga per voce, una volta sola, quando entra nei 14 giorni dell'avviso.
	AzioneInScadenza = "aggiornamenti.messi_da_parte_in_scadenza"
	// AzioneDownloadSvuotati: la cartella dei download svuotata perché il controllo degli aggiornamenti è spento.
	AzioneDownloadSvuotati = "aggiornamenti.download_svuotati"
	AttoreAudit            = "scheduler"
)

// OgniQuanto è il giro del lavoro: ogni minuto guarda se la pulizia di oggi è dovuta.
const OgniQuanto = time.Minute

// Con il lucchetto del giornale occupato il giorno non si perde: al più RiproveOccupato riprove a AttesaRiprova
// l'una dall'altra, dentro la fascia; poi si salta il giorno.
const (
	RiproveOccupato = 6
	AttesaRiprova   = 10 * time.Minute
)

// Fascia della pulizia giornaliera (ora di Roma): fuori dalla finestra d'installazione della D-215, come il controllo
// della 213, così non tiene il lucchetto del giornale quando il tecnico aggiorna.
const (
	inizioFascia = 7 * time.Hour
	fineFascia   = 20 * time.Hour
)

// FasciaInParole è la fascia del giro di ogni giorno per la pagina «Aggiornamenti» (slice 216b): «fra le 07:00 e le
// 19:59».
func FasciaInParole() string {
	ora := func(d time.Duration) string { return fmt.Sprintf("%02d:%02d", int(d.Hours()), int(d.Minutes())%60) }
	return "fra le " + ora(inizioFascia) + " e le " + ora(fineFascia-time.Minute)
}

// Pulitore è la pulizia di una cartella dei dati.
type Pulitore struct {
	// Dati è la cartella dei dati (quella del database, del giornale, di scambio-prima e messi-da-parte).
	Dati string
	// Database è il nome del file del database in Dati (gestrip.db): le copie prima delle migrazioni hanno il suo nome.
	Database string
	// FileStato è il file di stato dell'aiutante (scambio.FileStato): esiti e dati_nuovi da non toccare.
	FileStato string
	// Download è la cartella dei download degli aggiornamenti; SenzaIndirizzo: il controllo è spento
	// (aggiornamenti_indirizzo vuoto) e la cartella si svuota.
	Download       string
	SenzaIndirizzo bool
	Registro       *slog.Logger
	// DB e Audit: dove si scrivono le righe dell'audit (nil: nessuna riga).
	DB    *db.DB
	Audit *audit.Registro

	mu       sync.Mutex
	voci     []Voce          // i dati messi da parte visti per ultimi, per il banner
	giàDetti map[string]bool // nomi già scritti da nonToccato
	// dopoGiro si chiama dopo ogni prova del giro del giorno (nil nel programma; i test contano le prove).
	dopoGiro func(adesso time.Time, es Esito)
}

// Voce è un dato messo da parte che si cancella a 90 giorni.
type Voce struct {
	// Nome è relativo alla cartella dei dati: messi-da-parte/<…> o gestrip.db.dopo-<…> (il database del gruppo).
	Nome string
	Tipo string
	// Quando è l'ora nel nome (UTC); Versione la versione di cui sono i dati, dal giornale ("" se non si trova).
	Quando   time.Time
	Versione string
	// PrimoAvviso è l'ora della prima riga AzioneInScadenza di questa voce che c'è ancora nell'audit (zero: nessun
	// avviso scritto, quindi niente banner e niente cancellazione).
	PrimoAvviso time.Time
}

// Cancellazione è il primo istante in cui la voce si cancella: il più tardo fra 90 giorni dalla data nel nome e 14
// giorni dal primo avviso (D-226 aggiornata: l'avviso resta visibile almeno 14 giorni, anche dopo un PC spento o con
// una data nel nome già vecchia). Senza avviso non c'è una data: zero.
func (v Voce) Cancellazione() time.Time {
	if v.PrimoAvviso.IsZero() {
		return time.Time{}
	}
	c := v.NonPrimaDel()
	if a := v.PrimoAvviso.AddDate(0, 0, GiorniAvviso); a.After(c) {
		c = a
	}
	return c
}

// NonPrimaDel è il primo istante in cui la voce potrebbe cancellarsi: 90 giorni dalla data nel nome. Vale anche prima
// dell'avviso (pagina «Aggiornamenti», slice 216b): l'avviso arriva al più presto dal 76° giorno, quindi la
// cancellazione non viene mai prima.
func (v Voce) NonPrimaDel() time.Time { return v.Quando.AddDate(0, 0, GiorniConservazione) }

// daAvvisare dice se adesso la voce entra (o è) nei giorni dell'avviso: dal 76° giorno compiuto dalla data nel nome.
func (v Voce) daAvvisare(adesso time.Time) bool {
	return !adesso.Before(v.Quando.AddDate(0, 0, GiorniConservazione-GiorniAvviso))
}

// scaduta dice se adesso la voce si cancella: c'è un primo avviso e la data di Cancellazione è passata.
func (v Voce) scaduta(adesso time.Time) bool {
	return !v.PrimoAvviso.IsZero() && !adesso.Before(v.Cancellazione())
}

// InScadenza sono i dati messi da parte con l'avviso già scritto (da adesso o prima), dal più vecchio. Non legge il
// disco: la lista è quella dell'ultimo giro (o della lettura all'avvio).
func (p *Pulitore) InScadenza(adesso time.Time) []Voce {
	p.mu.Lock()
	defer p.mu.Unlock()
	var r []Voce
	for _, v := range p.voci {
		if !v.PrimoAvviso.IsZero() && !adesso.Before(v.PrimoAvviso) {
			r = append(r, v)
		}
	}
	return r
}

// Voci sono tutti i dati messi da parte che la regola dei 90 giorni guarda, avvisati o no, dal più vecchio: per la
// pagina «Aggiornamenti» (slice 216b). Come InScadenza non legge il disco; la lista è una copia.
func (p *Pulitore) Voci() []Voce {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.voci)
}

// Esito è quello che un giro ha fatto.
type Esito struct {
	// Saltato dice perché il giro non ha fatto niente ("" se ha girato); Occupato: perché il lucchetto del giornale
	// era occupato (il lavoro riprova più tardi nella giornata).
	Saltato  string
	Occupato bool
	// Tolte: per tipo, i nomi cancellati (relativi alla cartella dei dati).
	Tolte map[string][]string
}

func (p *Pulitore) log() *slog.Logger {
	if p.Registro == nil {
		return slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return p.Registro
}

// contesto è quello che il giro sa da fuori: stato dell'aiutante e giornale.
type contesto struct {
	stato aggiorna.Stato
	// regs: il giornale di adesso e poi lo storico, dal più recente; storicoOk falso se lo storico non si legge.
	regs      []giornale.Registrazione
	storicoOk bool
	// statoPresente: il file di stato c'è. Senza, la parte dei 90 giorni non gira (non si sa quali dati_nuovi tenere).
	statoPresente bool
}

func (p *Pulitore) leggiContesto(let giornale.Lettura) (contesto, error) {
	s, presente, err := aggiorna.LeggiStato(p.FileStato)
	if err != nil {
		return contesto{}, err
	}
	c := contesto{stato: s, storicoOk: true, statoPresente: presente}
	if let.Reg != nil {
		c.regs = append(c.regs, *let.Reg)
	}
	storico, err := giornale.Storico(p.Dati)
	if err != nil {
		c.storicoOk = false
	}
	c.regs = append(c.regs, storico...)
	return c, nil
}

// protetto dice se il nome (base) è quello dei dati_nuovi di un esito che li vuole intatti: «fallito»,
// «ritorno-in-corso», «rientro-in-corso», «dati-in-movimento» (serve il tecnico o l'aiutante sta ancora lavorando).
func (c contesto) protetto(nome string) bool {
	u := c.stato.UltimoScambio
	switch u.Esito {
	case aggiorna.EsitoFallito, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRientroInCorso, aggiorna.EsitoDatiInMovimento:
		da := filepath.Base(u.DatiNuovi)
		if _, _, base, _, ok := scambio.LeggiNomeDopo(da); ok {
			da = base // può essere solo un vicino (slice 274): si tiene tutto il gruppo
		}
		return u.DatiNuovi != "" && da == nome
	}
	return false
}

// copieProtette sono gli id di scambio-prima da tenere sempre: quello dell'ultimo aggiornamento riuscito del giornale
// (lo cerca il torna-indietro, anche dietro i tentativi falliti puliti) e gli id dell'ultimo scambio nel file di stato.
func (c contesto) copieProtette() map[string]bool {
	m := map[string]bool{}
	for _, r := range c.regs {
		if r.Operazione == OperazioneAggiornamento && r.Esito == giornale.EsitoRiuscita && r.Risolta == nil && aggiorna.IdValido(r.Id) {
			m[r.Id] = true
			break
		}
	}
	u := c.stato.UltimoScambio
	m[u.Id], m[u.Riferimento] = true, true
	delete(m, "")
	return m
}

// operazione è la registrazione del giornale con quell'id (nil se non c'è).
func (c contesto) operazione(id string) *giornale.Registrazione {
	for i := range c.regs {
		if c.regs[i].Id == id {
			return &c.regs[i]
		}
	}
	return nil
}

// versioneDi è la versione dei dati messi da parte dall'operazione id: il Da di un torna-indietro, l'A di un
// aggiornamento (i dati della nuova messi da parte dal ritorno).
func (c contesto) versioneDi(id string) string {
	r := c.operazione(id)
	switch {
	case r == nil:
		return ""
	case r.Operazione == OperazioneTornaIndietro:
		return r.Da
	default:
		return r.A
	}
}

// Giro è la pulizia di oggi. Si salta (Esito.Saltato, nessun errore) se il lucchetto del giornale è occupato, se il
// giornale ferma (in corso, interrotto, fallito senza ritorno, illeggibile), se c'è una richiesta di scambio o se il
// file di stato dell'aiutante è illeggibile. Altrimenti, tenendo il lucchetto del giornale: temporanee rimaste,
// scambio-prima (le ultime CopieDaTenere più quella protetta; saltata se lo storico del giornale non si legge), copie
// prima delle migrazioni (le ultime CopieMigrazioneDaTenere), dati messi da parte scaduti (90 giorni dalla data nel
// nome, mai i dati_nuovi da tenere). Un errore su una voce non ferma le altre.
func (p *Pulitore) Giro(ctx context.Context, adesso time.Time) (Esito, error) {
	l, err := giornale.Prendi(p.Dati)
	if errors.Is(err, giornale.ErrOccupato) {
		return Esito{Saltato: "il lucchetto del giornale è occupato (un'operazione è in corso)", Occupato: true}, nil
	}
	if err != nil {
		return Esito{}, fmt.Errorf("pulizia: %w", err)
	}
	defer func() { _ = l.Rilascia() }()
	let := giornale.Leggi(p.Dati)
	if let.Stato.Fermo() {
		return Esito{Saltato: "il giornale delle operazioni ferma GestRip (" + let.Stato.String() + ")"}, nil
	}
	richiesta := filepath.Join(p.Dati, filepath.Base(scambio.CartellaRichiesta), scambio.NomeRichiesta)
	if _, err := os.Lstat(richiesta); !errors.Is(err, fs.ErrNotExist) {
		return Esito{Saltato: "c'è una richiesta di scambio (o non si riesce a guardare se c'è)"}, nil
	}
	c, err := p.leggiContesto(let)
	if err != nil {
		return Esito{Saltato: "file di stato dell'aiutante illeggibile: " + err.Error()}, nil
	}
	d, err := apriCartella(p.Dati)
	if err != nil {
		return Esito{}, fmt.Errorf("pulizia: cartella dei dati: %w", err)
	}
	defer d.chiudi()
	es := Esito{Tolte: map[string][]string{}}
	var errs []error
	togli := func(tipo string, cart *cartella, rel, nome string, èCartella bool) {
		if err := cart.togli(nome, èCartella); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Join(rel, nome), err))
			return
		}
		es.Tolte[tipo] = append(es.Tolte[tipo], filepath.Join(rel, nome))
	}

	copie, errC := d.sotto(scambio.CartellaCopie)
	messi, errM := d.sotto(scambio.CartellaMessiDaParte)
	for _, e := range []error{errC, errM} {
		if e != nil {
			errs = append(errs, e)
		}
	}
	defer copie.chiudi()
	defer messi.chiudi()

	// Le temporanee rimaste da un giro interrotto.
	for _, x := range []struct {
		c   *cartella
		rel string
	}{{d, ""}, {copie, scambio.CartellaCopie}, {messi, scambio.CartellaMessiDaParte}} {
		voci, err := x.c.elenca()
		if err != nil {
			errs = append(errs, err)
			continue
		}
		for _, v := range voci {
			if èTemporanea(v.nome) {
				if err := x.c.rimuoviTutto(v.nome); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", filepath.Join(x.rel, v.nome), err))
					continue
				}
				es.Tolte[TipoTemporanea] = append(es.Tolte[TipoTemporanea], filepath.Join(x.rel, v.nome))
			}
		}
	}

	// scambio-prima: le ultime CopieDaTenere, ordinate dal giornale (o dalla data di modifica), più quelle protette.
	if !c.storicoOk {
		p.log().Warn("pulizia: lo storico del giornale non si legge: scambio-prima non si tocca oggi")
	} else if voci, err := copie.elenca(); err != nil {
		errs = append(errs, err)
	} else {
		type copia struct {
			id     string
			quando time.Time
		}
		var tutte []copia
		for _, v := range voci {
			if aggiorna.IdValido(v.nome) && v.tipo != tipoCartella {
				p.nonToccato(filepath.Join(scambio.CartellaCopie, v.nome))
			}
			if !aggiorna.IdValido(v.nome) || v.tipo != tipoCartella {
				continue
			}
			q := v.modifica
			if r := c.operazione(v.nome); r != nil && r.Iniziata != nil {
				q = *r.Iniziata
			}
			tutte = append(tutte, copia{v.nome, q})
		}
		slices.SortStableFunc(tutte, func(a, b copia) int { return b.quando.Compare(a.quando) })
		protette := c.copieProtette()
		for i, x := range tutte {
			if i < CopieDaTenere || protette[x.id] {
				continue
			}
			togli(TipoCopiaScambio, copie, scambio.CartellaCopie, x.id, true)
		}
	}

	voci, err := d.elenca()
	if err != nil {
		errs = append(errs, err)
	}
	// Le copie prima delle migrazioni: le ultime CopieMigrazioneDaTenere (ora nel nome, poi numero della migrazione).
	type primaDi struct {
		nome   string
		n      int
		quando time.Time
	}
	var prime []primaDi
	for _, v := range voci {
		n, q, ok := db.LeggiNomePrimaDi(v.nome, p.Database)
		switch {
		case ok && v.tipo == tipoFile:
			prime = append(prime, primaDi{v.nome, n, q})
		case ok:
			p.nonToccato(v.nome)
		}
	}
	slices.SortFunc(prime, func(a, b primaDi) int {
		if x := b.quando.Compare(a.quando); x != 0 {
			return x
		}
		return b.n - a.n
	})
	for i, x := range prime {
		if i >= CopieMigrazioneDaTenere {
			togli(TipoCopiaMigrazione, d, "", x.nome, false)
		}
	}

	// I dati messi da parte: si cancellano solo dopo 90 giorni dalla data nel nome E 14 dal primo avviso, mai quelli
	// da tenere; senza file di stato niente di questa parte.
	var tutteVoci []Voce
	if !c.statoPresente {
		p.log().Info("pulizia: file di stato dell'aiutante assente: i dati messi da parte non si toccano")
	} else {
		tutteVoci = p.vociA90Giorni(c, voci, messi)
		p.avvisa(ctx, adesso, tutteVoci)
	}
	for _, v := range tutteVoci {
		if !v.scaduta(adesso) {
			continue
		}
		switch v.Tipo {
		case TipoMessiDaParte:
			togli(TipoMessiDaParte, messi, scambio.CartellaMessiDaParte, filepath.Base(v.Nome), true)
		case TipoDopoRitorno:
			// Prima il database del gruppo (dopo non sembra più un database da riaprire), poi i vicini.
			ok := true
			for _, s := range append([]string{""}, scambio.SuffissiVicini...) {
				if !slices.ContainsFunc(voci, func(x voceDisco) bool { return x.nome == v.Nome+s && x.tipo == tipoFile }) {
					continue
				}
				if err := d.togli(v.Nome+s, false); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", v.Nome+s, err))
					ok = false
					break
				}
			}
			if ok {
				es.Tolte[TipoDopoRitorno] = append(es.Tolte[TipoDopoRitorno], v.Nome)
			}
		}
	}
	var restano []Voce
	for _, v := range tutteVoci {
		if !v.scaduta(adesso) || !slices.Contains(es.Tolte[v.Tipo], v.Nome) {
			restano = append(restano, v)
		}
	}
	p.mettiVoci(restano)
	p.annota(ctx, es)
	return es, errors.Join(errs...)
}

// vociA90Giorni sono i dati messi da parte che la regola dei 90 giorni guarda, dal più vecchio: le cartelle di
// messi-da-parte e i gruppi gestrip.db.dopo-… (uno per database, anche se ne restano solo i vicini). I dati_nuovi da
// tenere sono esclusi: non si cancellano e il banner non li mostra (non hanno una data di cancellazione).
func (p *Pulitore) vociA90Giorni(c contesto, voci []voceDisco, messi *cartella) (daGuardare []Voce) {
	if m, err := messi.elenca(); err == nil {
		for _, v := range m {
			id, q, ok := scambio.LeggiNomeMessiDaParte(v.nome)
			if ok && v.tipo != tipoCartella {
				p.nonToccato(filepath.Join(scambio.CartellaMessiDaParte, v.nome))
			}
			if !ok || v.tipo != tipoCartella || c.protetto(v.nome) {
				continue
			}
			daGuardare = append(daGuardare, Voce{Nome: filepath.Join(scambio.CartellaMessiDaParte, v.nome), Tipo: TipoMessiDaParte,
				Quando: q, Versione: c.versioneDi(id)})
		}
	}
	visti := map[string]bool{}
	for _, v := range voci {
		id, q, base, _, ok := scambio.LeggiNomeDopo(v.nome)
		if ok && v.tipo != tipoFile {
			p.nonToccato(v.nome)
		}
		if !ok || v.tipo != tipoFile || visti[base] || c.protetto(base) {
			continue
		}
		visti[base] = true
		daGuardare = append(daGuardare, Voce{Nome: base, Tipo: TipoDopoRitorno, Quando: q, Versione: c.versioneDi(id)})
	}
	slices.SortFunc(daGuardare, func(a, b Voce) int { return a.Quando.Compare(b.Quando) })
	return daGuardare
}

func (p *Pulitore) mettiVoci(v []Voce) {
	p.mu.Lock()
	p.voci = v
	p.mu.Unlock()
}

// Rileggi legge, senza cancellare niente e senza lucchetti, i dati messi da parte per il banner (all'avvio di serve:
// il banner non aspetta il primo giro).
func (p *Pulitore) Rileggi(ctx context.Context, adesso time.Time) error {
	c, err := p.leggiContesto(giornale.Leggi(p.Dati))
	if err != nil {
		return err
	}
	if !c.statoPresente {
		p.mettiVoci(nil)
		return nil
	}
	d, err := apriCartella(p.Dati)
	if err != nil {
		return err
	}
	defer d.chiudi()
	messi, err := d.sotto(scambio.CartellaMessiDaParte)
	defer messi.chiudi()
	voci, errV := d.elenca()
	v := p.vociA90Giorni(c, voci, messi)
	p.avvisa(ctx, adesso, v)
	p.mettiVoci(v)
	return errors.Join(err, errV)
}

// annota scrive l'audit del giro: una riga per tipo cancellato.
func (p *Pulitore) annota(ctx context.Context, es Esito) {
	if p.DB == nil || p.Audit == nil {
		return
	}
	tipi := make([]string, 0, len(es.Tolte))
	for t := range es.Tolte {
		tipi = append(tipi, t)
	}
	slices.Sort(tipi)
	for _, t := range tipi {
		dati := map[string]any{"kind": t, "count": len(es.Tolte[t])}
		if t == TipoMessiDaParte || t == TipoDopoRitorno {
			dati["names"] = es.Tolte[t] // date e id casuali: niente dati del negozio
		}
		if err := p.Audit.Registra(ctx, audit.Contesto{Attore: AttoreAudit}, AzionePulizia, "update", t, "ok", dati); err != nil {
			p.log().Warn("pulizia: riga dell'audit non scritta", "motivo", err.Error())
		}
	}
}

// avvisa dà a ogni voce dai 76 giorni in su il suo primo avviso: la prima riga AzioneInScadenza che c'è nell'audit,
// oppure, se non c'è (mai scritta, o tolta dalla conservazione dell'audit), una riga nuova adesso, che diventa il
// primo avviso. Senza audit o con un errore la voce resta senza avviso: niente banner e niente cancellazione.
func (p *Pulitore) avvisa(ctx context.Context, adesso time.Time, voci []Voce) {
	for i := range voci {
		if !voci[i].daAvvisare(adesso) {
			continue
		}
		primo, err := p.primoAvviso(ctx, adesso, voci[i])
		if err != nil {
			p.log().Warn("pulizia: avviso dei dati messi da parte non scritto (non si cancellano)", "voce", voci[i].Nome,
				"motivo", err.Error())
			continue
		}
		voci[i].PrimoAvviso = primo
	}
}

// chiaveAvviso è il campo dei dati della riga d'avviso con l'ora del giro che l'ha scritta (l'orologio della pulizia,
// non quello dell'audit).
const chiaveAvviso = "notice_at"

// primoAvviso legge l'ora della prima riga d'avviso della voce (in ordine di scrittura); se non c'è la scrive adesso.
func (p *Pulitore) primoAvviso(ctx context.Context, adesso time.Time, v Voce) (time.Time, error) {
	if p.DB == nil || p.Audit == nil {
		return time.Time{}, errors.New("nessun audit: l'avviso non si può scrivere")
	}
	tx, err := p.DB.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return time.Time{}, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	var dati, creato string
	err = tx.QueryRowContext(ctx, `SELECT coalesce(dati, ''), creato_il FROM eventi_audit WHERE azione = ? AND id_risorsa = ?
		ORDER BY id LIMIT 1`, AzioneInScadenza, v.Nome).Scan(&dati, &creato)
	if err == nil {
		var d map[string]any
		if jsonv2.Unmarshal([]byte(dati), &d) == nil {
			if s, ok := d[chiaveAvviso].(string); ok {
				if q, err := time.Parse(time.RFC3339Nano, s); err == nil {
					return q, nil
				}
			}
		}
		// Una riga senza l'ora del giro: vale l'ora in cui l'audit l'ha scritta.
		return time.Parse(db.FormatoIstante, creato)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, err
	}
	v.PrimoAvviso = adesso.UTC()
	if err := p.Audit.Scrivi(ctx, tx, audit.Contesto{Attore: AttoreAudit}, AzioneInScadenza, "update", v.Nome, "ok",
		map[string]any{"kind": v.Tipo, "version": v.Versione, chiaveAvviso: v.PrimoAvviso.Format(time.RFC3339Nano),
			"deletion_date": clock.Locale(v.Cancellazione()).Format("2006-01-02")}); err != nil {
		return time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return time.Time{}, err
	}
	return v.PrimoAvviso, nil
}

// nonToccato scrive una volta sola per processo la riga di una voce con un nome valido che non è una cartella vera o
// un file normale (per esempio un collegamento simbolico): non si tocca mai, il tecnico la guarda. Solo il nome
// relativo alla cartella dei dati.
func (p *Pulitore) nonToccato(nome string) {
	p.mu.Lock()
	if p.giàDetti == nil {
		p.giàDetti = map[string]bool{}
	}
	detto := p.giàDetti[nome]
	p.giàDetti[nome] = true
	p.mu.Unlock()
	if !detto {
		p.log().Warn("pulizia: voce con un nome valido che non è una cartella vera o un file normale (forse un collegamento "+
			"simbolico): non la tocco", "voce", nome)
	}
}

// SvuotaDownload, con il controllo degli aggiornamenti spento (SenzaIndirizzo), svuota la cartella dei download
// tenendo il suo lucchetto (aggiornamenti.BloccaCartella): una versione scaricata quando c'era un indirizzo non resta
// per sempre. Cartella che non c'è: niente; lucchetto occupato: niente (si riprova al giro dopo). Dà quante voci ha
// tolto; una riga AzioneDownloadSvuotati nell'audit se ne ha tolta almeno una.
func (p *Pulitore) SvuotaDownload(ctx context.Context) (int, error) {
	if !p.SenzaIndirizzo || p.Download == "" {
		return 0, nil
	}
	if _, err := os.Lstat(p.Download); errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	l, err := aggiornamenti.BloccaCartella(p.Download)
	if errors.Is(err, aggiornamenti.ErrOccupata) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("pulizia: %w", err)
	}
	defer func() { _ = l.Close() }()
	d, err := apriCartella(p.Download)
	if err != nil {
		return 0, fmt.Errorf("pulizia: cartella dei download: %w", err)
	}
	defer d.chiudi()
	voci, err := d.elenca()
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, v := range voci {
		if err := d.rimuoviTutto(v.nome); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", v.nome, err))
			continue
		}
		n++
	}
	if n > 0 && p.DB != nil && p.Audit != nil {
		if err := p.Audit.Registra(ctx, audit.Contesto{Attore: AttoreAudit}, AzioneDownloadSvuotati, "update", "download", "ok",
			map[string]any{"count": n, "reason": "aggiornamenti_indirizzo vuoto"}); err != nil {
			errs = append(errs, err)
		}
	}
	return n, errors.Join(errs...)
}

// dovuto dice se adesso la pulizia di oggi è da fare: una volta al giorno, nella fascia 07:00–19:59 di Roma.
func dovuto(adesso time.Time, ultimo clock.Data) bool {
	l := clock.Locale(adesso)
	ora := time.Duration(l.Hour())*time.Hour + time.Duration(l.Minute())*time.Minute
	return ora >= inizioFascia && ora < fineFascia && clock.DataDi(adesso) != ultimo
}

// Lavoro è il lavoro in sottofondo di serve: all'avvio svuota i download (se il controllo è spento) e legge i dati
// messi da parte per il banner (scrivendo gli avvisi dovuti); poi un giro al minuto e la pulizia una volta al giorno
// nella fascia. Con il lucchetto del giornale occupato riprova (RiproveOccupato, AttesaRiprova); un giro saltato per
// un altro motivo (giornale fermo, richiesta, stato illeggibile) salta il giorno. Finisce con il contesto. Un panico
// in un giro è solo una riga.
func (p *Pulitore) Lavoro(ctx context.Context, aspetta func(context.Context, time.Duration) bool, o clock.Orologio) {
	p.protetto(func() {
		if n, err := p.SvuotaDownload(ctx); err != nil {
			p.log().Warn("pulizia: cartella dei download non svuotata", "motivo", err.Error())
		} else if n > 0 {
			p.log().Info("pulizia: cartella dei download svuotata (controllo degli aggiornamenti spento)", "voci", n)
		}
		if err := p.Rileggi(ctx, o.Adesso()); err != nil {
			p.log().Warn("pulizia: dati messi da parte non riletti all'avvio", "motivo", err.Error())
		}
	})
	var ultimo, giornoProve clock.Data
	var riprove int
	var prossima time.Time
	for ctx.Err() == nil {
		adesso := o.Adesso()
		if dovuto(adesso, ultimo) && !adesso.Before(prossima) {
			oggi := clock.DataDi(adesso)
			if oggi != giornoProve {
				giornoProve, riprove = oggi, 0
			}
			var es Esito
			p.protetto(func() { es = p.giroDelGiorno(ctx, adesso) })
			if p.dopoGiro != nil {
				p.dopoGiro(adesso, es)
			}
			// Lucchetto del giornale occupato: si riprova più tardi, al più RiproveOccupato volte; il giorno è chiuso
			// solo a giro fatto (o saltato per un altro motivo) o a riprove finite.
			if es.Occupato && riprove < RiproveOccupato {
				riprove++
				prossima = adesso.Add(AttesaRiprova)
			} else {
				ultimo, prossima = oggi, time.Time{}
			}
		}
		if !aspetta(ctx, OgniQuanto) {
			return
		}
	}
}

func (p *Pulitore) giroDelGiorno(ctx context.Context, adesso time.Time) Esito {
	if n, err := p.SvuotaDownload(ctx); err != nil {
		p.log().Warn("pulizia: cartella dei download non svuotata", "motivo", err.Error())
	} else if n > 0 {
		p.log().Info("pulizia: cartella dei download svuotata (controllo degli aggiornamenti spento)", "voci", n)
	}
	es, err := p.Giro(ctx, adesso)
	switch {
	case es.Saltato != "":
		p.log().Info("pulizia: saltata", "motivo", es.Saltato)
	default:
		for t, nomi := range es.Tolte {
			p.log().Info("pulizia: voci cancellate", "tipo", t, "quante", len(nomi))
		}
	}
	if err != nil {
		p.log().Warn("pulizia: alcune voci non sono state cancellate", "motivo", err.Error())
	}
	return es
}

func (p *Pulitore) protetto(f func()) {
	defer func() {
		if v := recover(); v != nil {
			p.log().Error("pulizia: giro interrotto da un panico", "tipo", fmt.Sprintf("%T", v))
		}
	}()
	f()
}

// èTemporanea dice se il nome è una temporanea della pulizia: PrefissoTemporanea e 16 cifre esadecimali minuscole.
func èTemporanea(nome string) bool {
	resto, ok := strings.CutPrefix(nome, PrefissoTemporanea)
	if !ok || len(resto) != 16 {
		return false
	}
	for _, c := range resto {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}
