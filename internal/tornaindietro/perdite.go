// Package tornaindietro calcola, in sola lettura, quello che la pagina «Torna alla versione di prima» (slice 215a,
// T5.3, D-228) mostra al titolare: cosa finirebbe messo da parte confrontando il database di adesso con la copia di
// prima dell'aggiornamento (scambio-prima/<id>/gestrip.db). Non scrive niente: né sul disco, né nel database, né nel
// registro delle attività.
package tornaindietro

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/db"
)

// TempoMassimoConteggi è il tempo massimo dei conteggi della pagina: si fanno solo quando il titolare la apre, anche a
// negozio aperto, e non devono rallentare serve. Se scade, la pagina lo dice e mostra il resto.
const TempoMassimoConteggi = 5 * time.Second

// tipo è un tipo di dato mostrato, in parole, con le tabelle che lo contano.
type tipo struct {
	cosa    string
	tabelle []string
}

// tipiMostrati sono i tipi che la pagina elenca, in quest'ordine. Le altre tabelle (sessioni, impostazioni, code dei
// messaggi…) non si elencano: i loro cambi entrano negli eventi del registro (EventiDopo). Un test controlla che ogni
// tabella ci sia nello schema vero.
var tipiMostrati = []tipo{
	{"buste", []string{"buste"}},
	{"vendite", []string{"vendite"}},
	{"foto", []string{"foto_buste", "foto_vendite"}},
	{"righe del registro di emergenza", []string{"righe_emergenza"}},
	{"clienti", []string{"clienti"}},
	{"consegne agli artigiani", []string{"consegne_artigiani"}},
}

// Voce è un tipo di dato: quanti ce ne sono adesso e quanti nella copia di prima dell'aggiornamento.
type Voce struct {
	Cosa          string
	Adesso, Prima int64
}

// Differenza è Adesso meno Prima: positiva se dopo l'aggiornamento ne sono stati aggiunti, negativa se tolti. È un
// conto netto: una busta aggiunta e una tolta fanno zero (per questo la pagina mostra anche gli eventi).
func (v Voce) Differenza() int64 { return v.Adesso - v.Prima }

// Perdite è il confronto fra il database di adesso e la copia di prima.
type Perdite struct {
	Voci []Voce
	// EventiDopo sono gli eventi del registro delle attività di adesso con l'id dopo l'ultimo della copia: tutto quello
	// che è successo dopo l'aggiornamento, compresi i cambi di stato che i conteggi non vedono.
	EventiDopo int64
}

// ApriCopia apre la copia in sola lettura e immutabile (mode=ro&immutable=1): SQLite non prende lucchetti, non crea
// -wal, -shm o -journal e non guarda il -wal anche se l'intestazione dice WAL (voce 49 di docs/domande-aperte.md).
// Una copia che non c'è non si crea.
func ApriCopia(copia string) (*sql.DB, error) {
	c, err := sql.Open("sqlite", db.URIDi(copia)+"?mode=ro&immutable=1")
	if err != nil {
		return nil, err
	}
	c.SetMaxOpenConns(1)
	return c, nil
}

// Le due letture del registro, per primaDi.
const (
	passoUltimoDellaCopia = "ultimo evento della copia"
	passoEventiDiAdesso   = "eventi di adesso"
)

// primaDi dà il contesto di una lettura del registro: nel programma quello del chiamante; i test lo fanno scadere
// proprio prima di una lettura.
var primaDi = func(ctx context.Context, _ string) context.Context { return ctx }

// ErrCopiaCambiata: la copia di prima è cambiata fra l'inizio e la fine dei conteggi (altro file, altra dimensione o
// altra ora di modifica): i numeri potrebbero essere di un altro database e non si mostrano (voce 52 di
// docs/domande-aperte.md, ripiego semplice della slice 223, D-230).
var ErrCopiaCambiata = errors.New("copia di prima cambiata durante la lettura")

// fraILstat si chiama fra i conteggi e il Lstat di dopo: nel programma non fa niente; i test cambiano la copia lì.
var fraILstat = func(string) {}

// stessaCopia: stesso file (dispositivo e inode), stessa dimensione e stessa ora di modifica.
func stessaCopia(prima, dopo os.FileInfo) bool {
	return os.SameFile(prima, dopo) && prima.Size() == dopo.Size() && prima.ModTime().Equal(dopo.ModTime())
}

// ContaPerdite confronta il database di adesso (un collegamento in lettura di serve) con la copia di prima, con le
// righe per tabella di backup.ContaRighe (la fotografia dei backup, registro escluso) e gli eventi del registro dopo
// l'ultimo della copia. Una tabella che la copia non ha conta zero nella copia. Con il contesto scaduto dà il suo
// errore. La copia si guarda con Lstat prima di aprirla (deve essere un file normale, se no ErrCopiaCambiata senza
// aprirla) e dopo i conteggi, anche non riusciti (salvo il contesto scaduto): se nel frattempo è cambiata, niente
// numeri e ErrCopiaCambiata. Il confronto non vede una scrittura sul posto che lascia uguali dimensione e ora di
// modifica.
func ContaPerdite(ctx context.Context, adesso *sql.DB, copia string) (Perdite, error) {
	prima, err := os.Lstat(copia)
	if err != nil {
		return Perdite{}, fmt.Errorf("copia di prima: %w", err)
	}
	if !prima.Mode().IsRegular() {
		// Un collegamento (SQLite lo seguirebbe) o qualcosa che non è un file: non si apre.
		return Perdite{}, fmt.Errorf("%w: non è un file normale (%v)", ErrCopiaCambiata, prima.Mode().Type())
	}
	p, err := contaPerdite(ctx, adesso, copia)
	if err != nil && ctx.Err() != nil {
		return Perdite{}, err
	}
	// Anche con i conteggi non riusciti: se la copia è cambiata intanto, lo dice ErrCopiaCambiata.
	fraILstat(copia)
	dopo, errL := os.Lstat(copia)
	if errL != nil || !stessaCopia(prima, dopo) {
		return Perdite{}, errors.Join(ErrCopiaCambiata, errL)
	}
	if err != nil {
		return Perdite{}, err
	}
	return p, nil
}

// contaPerdite fa i conteggi di ContaPerdite.
func contaPerdite(ctx context.Context, adesso *sql.DB, copia string) (Perdite, error) {
	c, err := ApriCopia(copia)
	if err != nil {
		return Perdite{}, err
	}
	defer func() { _ = c.Close() }() // sola lettura: niente da perdere
	prima, err := backup.ContaRighe(ctx, c)
	if err != nil {
		return Perdite{}, fmt.Errorf("copia di prima: %w", err)
	}
	ora, err := backup.ContaRighe(ctx, adesso)
	if err != nil {
		return Perdite{}, fmt.Errorf("database di adesso: %w", err)
	}
	var p Perdite
	for _, t := range tipiMostrati {
		v := Voce{Cosa: t.cosa}
		for _, n := range t.tabelle {
			v.Adesso += ora.Conteggi[n]
			v.Prima += prima.Conteggi[n]
		}
		p.Voci = append(p.Voci, v)
	}
	var ultimo int64
	// L'id più alto, non il numero delle righe: gli id hanno buchi (eventi cancellati) e non si riusano (AUTOINCREMENT).
	if err := c.QueryRowContext(primaDi(ctx, passoUltimoDellaCopia), `SELECT coalesce(max(id), 0) FROM eventi_audit`).Scan(&ultimo); err != nil {
		return Perdite{}, fmt.Errorf("copia di prima, registro delle attività: %w", err)
	}
	if err := adesso.QueryRowContext(primaDi(ctx, passoEventiDiAdesso), `SELECT count(*) FROM eventi_audit WHERE id > ?`, ultimo).Scan(&p.EventiDopo); err != nil {
		return Perdite{}, fmt.Errorf("database di adesso, registro delle attività: %w", err)
	}
	return p, nil
}
