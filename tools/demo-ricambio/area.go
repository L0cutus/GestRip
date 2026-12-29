//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/disco"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// I nomi dentro la cartella della demo: solo questi si creano, si rinominano o si cancellano.
const (
	inUso      = "negozio"  // il negozio che serve apre
	nuovo      = "nuovo"    // quello in preparazione; dopo lo scambio, il vecchio
	daButtare  = "butta"    // si cancella solo da qui: una cancellazione a metà non passa mai per un negozio intero
	segnoCorso = "in-corso" // c'è mentre la demo è ferma per un ricambio: se resta, il controllo dopo lo finisce
	segnoProva = "tentato"  // l'ultimo ricambio cominciato; uno riuscito lo toglie
	segnoNato  = "nato"     // dentro ogni negozio: quando è stato creato

	nomeDatabase = "gestrip.db"
	// nomeIncompleto è il database che negoziofinto sta ancora scrivendo: non ha ancora il segno.
	nomeIncompleto = "negozio-incompleto.db"
)

// pausa è il tempo minimo dopo un ricambio non riuscito: se il nuovo non parte la demo non si ferma a ogni giro. Dopo uno
// riuscito non c'è, così l'area riempita di nuovo si azzera al giro dopo.
const pausa = 5 * time.Minute

var errPosto = errors.New("spazio finito: il negozio nuovo non ci sta accanto a quello in uso")

// area è la cartella della demo, come la vede il suo utente.
type area struct {
	base   string
	semina func(ctx context.Context, dir string) error
	libero func() (uint64, error)
	adesso func() time.Time
	durata func() (time.Duration, error)
	punto  func(string) // solo le prove: il processo ucciso in quel punto
}

func (a area) in(nomi ...string) string {
	return filepath.Join(append([]string{a.base}, nomi...)...)
}

func (a area) qui(punto string) {
	if a.punto != nil {
		a.punto(punto)
	}
}

// blocca tiene fuori l'avvio di serve mentre gira un passo, e viceversa.
func (a area) blocca(ctx context.Context) (func(), error) {
	ctx, fine := context.WithTimeout(ctx, time.Minute)
	defer fine()
	for {
		f, err := disco.BloccaCartella(a.base)
		if err == nil {
			return func() { _ = f.Close() }, nil
		}
		if !errors.Is(err, disco.ErrOccupata) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("%s è occupata da un altro ricambio", a.base)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// montata rifiuta una cartella che non è il montaggio in memoria della demo: senza, si scriverebbe e si cancellerebbe sul disco
// vero.
func montata(p string) error {
	var f unix.Statfs_t
	var qui, sopra unix.Stat_t
	if err := errors.Join(unix.Statfs(p, &f), unix.Lstat(p, &qui), unix.Lstat(filepath.Dir(p), &sopra)); err != nil {
		return fmt.Errorf("%s: montaggio non controllato: %w", p, err)
	}
	if f.Type != unix.TMPFS_MAGIC || qui.Dev == sopra.Dev {
		return fmt.Errorf("%s non è il montaggio in memoria della demo, non tocco niente. Per accendere la demo: systemctl enable --now %s %s", p, timer, servizio)
	}
	return nil
}

// controlla viene prima di ogni passo: la cartella non è quella di un negozio, non passa da un collegamento, e ogni
// database che contiene ha il segno del negozio finto. Altrimenti non si tocca niente.
func (a area) controlla() error {
	if !filepath.IsAbs(a.base) || filepath.Clean(a.base) != a.base {
		return fmt.Errorf("%q: serve un percorso assoluto e pulito", a.base)
	}
	if dentro(a.base, scambio.CartellaDati) || dentro(scambio.CartellaDati, a.base) {
		return fmt.Errorf("%s è la cartella del negozio, o la contiene: non tocco niente", a.base)
	}
	if vera, err := filepath.EvalSymlinks(a.base); err != nil {
		return err
	} else if vera != a.base {
		return fmt.Errorf("%s passa da un collegamento: non tocco niente", a.base)
	}
	for _, n := range []string{inUso, nuovo, daButtare} {
		if fi, err := os.Lstat(a.in(n)); err == nil && !fi.IsDir() {
			return fmt.Errorf("%s non è una cartella vera: non tocco niente", a.in(n))
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return filepath.WalkDir(a.base, func(p string, v fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) { // serve lavora mentre si guarda
			return nil
		}
		if err != nil {
			return err
		}
		if v.IsDir() || !strings.HasSuffix(v.Name(), ".db") || p == a.in(nuovo, nomeIncompleto) || p == a.in(daButtare, nomeIncompleto) {
			return nil
		}
		if segno, err := db.SegnoNelFile(p); errors.Is(err, fs.ErrNotExist) {
			return nil
		} else if err != nil {
			return fmt.Errorf("%s: segno del negozio finto non letto, non tocco niente: %w", p, err)
		} else if !segno {
			return fmt.Errorf("%s non è un negozio finto: non tocco niente", p)
		}
		return nil
	})
}

// dentro dice se p è dir o sta sotto dir.
func dentro(p, dir string) bool {
	r, err := filepath.Rel(dir, p)
	return err == nil && r != ".." && !strings.HasPrefix(r, "../")
}

// intero dice se la cartella nome tiene un negozio finito: negoziofinto dà il nome al database per ultimo, e una
// cancellazione comincia cambiando nome alla cartella.
func (a area) intero(nome string) (bool, error) {
	segno, err := db.SegnoNelFile(a.in(nome, nomeDatabase))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return segno, err
}

// avvio garantisce un negozio intero prima di serve: dopo un riavvio la cartella è vuota (sta in memoria), dopo
// un'interruzione può mancare il negozio in uso. Quello trovato in «nuovo» può essere di una creazione interrotta prima dei
// controlli: si rifanno.
func (a area) avvio(ctx context.Context) error {
	if ok, err := a.intero(inUso); ok || err != nil {
		return err
	}
	ok, err := a.intero(nuovo)
	if err != nil {
		return err
	}
	if ok {
		err := errors.Join(a.pesoAmmesso(), verifica(ctx, a.in(nuovo, nomeDatabase)))
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if ok = err == nil; !ok {
			fmt.Fprintf(os.Stderr, "demo-ricambio: il negozio pronto non va bene, ne creo un altro: %v\n", err)
		}
	}
	if ok { // interrotto prima del segno: senza, il primo controllo lo azzererebbe subito
		if _, err := os.Lstat(a.in(nuovo, segnoNato)); errors.Is(err, fs.ErrNotExist) {
			if err := a.segnaOra(a.in(nuovo, segnoNato)); err != nil {
				return err
			}
		}
	}
	if !ok {
		if err := a.svuota(); err != nil {
			return err
		}
		if err := a.crea(ctx); err != nil {
			return err
		}
	}
	if err := a.scambia(); err != nil {
		return err
	}
	// Un negozio nato per un riavvio della macchina non è un ricambio da ritentare. Dentro un ricambio lo dice chi lo conduce.
	if _, err := os.Lstat(a.in(segnoCorso)); errors.Is(err, fs.ErrNotExist) {
		return a.togliSegno(segnoProva)
	}
	return nil
}

// esito di «passo stato».
type stato struct {
	InCorso bool   // un ricambio è rimasto a metà
	Altro   bool   // e in «nuovo» c'è un negozio intero: quello di prima, o quello non ancora messo in uso
	Motivo  string // perché azzerare adesso; vuoto: non serve
}

func (a area) stato() (stato, error) {
	if _, err := os.Lstat(a.in(segnoCorso)); err == nil {
		altro, err := a.intero(nuovo)
		return stato{InCorso: true, Altro: altro}, err
	} else if !errors.Is(err, fs.ErrNotExist) {
		return stato{}, err
	}
	if ok, err := a.intero(inUso); !ok || err != nil { // lo crea avvio
		return stato{}, err
	}
	if da, ok, err := a.passato(a.in(segnoProva)); err != nil || ok && da >= 0 && da < pausa {
		return stato{}, err
	}
	durata, err := a.durata()
	if err != nil {
		return stato{}, err
	}
	// Un segno che manca o nel futuro (interruzione, orologio spostato) vale come scaduto.
	if da, ok, err := a.passato(a.in(inUso, segnoNato)); err != nil {
		return stato{}, err
	} else if !ok || da < 0 || da >= durata {
		return stato{Motivo: fmt.Sprintf("sono passate %v", durata)}, nil
	}
	libero, err := a.libero()
	if err != nil {
		return stato{}, err
	}
	if libero < sogliaLibero {
		return stato{Motivo: fmt.Sprintf("restano solo %d MB liberi", libero/mega)}, nil
	}
	var peso int64
	for _, coda := range []string{"", "-wal"} {
		if fi, err := os.Lstat(a.in(inUso, nomeDatabase+coda)); err == nil {
			peso += fi.Size()
		} else if !errors.Is(err, fs.ErrNotExist) {
			return stato{}, err
		}
	}
	if peso > massimoDatabase {
		return stato{Motivo: fmt.Sprintf("il database pesa %d MB", peso/mega)}, nil
	}
	return stato{}, nil
}

// passato è il tempo trascorso dal segno p; ok falso se il segno non c'è.
func (a area) passato(p string) (time.Duration, bool, error) {
	fi, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return a.adesso().Sub(fi.ModTime()), true, nil
}

// segnaOra lascia un file vuoto con l'ora di adesso: vuoto, così si scrive anche a disco pieno.
func (a area) segnaOra(p string) error {
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|unix.O_NOFOLLOW, 0o600)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Chtimes(p, a.adesso(), a.adesso())
}

// crea prepara e controlla un negozio nuovo accanto a quello in uso, che non si tocca. Se non c'è posto l'errore è errPosto.
func (a area) crea(ctx context.Context) error {
	if err := a.segnaOra(a.in(segnoProva)); err != nil {
		return err
	}
	if err := a.togli(nuovo); err != nil {
		return err
	}
	if libero, err := a.libero(); err != nil {
		return err
	} else if libero < postoPerUnNegozio {
		return errPosto
	}
	err := a.semina(ctx, a.in(nuovo))
	a.qui("creato")
	// Il peso viene prima dello spazio: un negozio troppo grande che riempie l'area non deve far togliere quello in uso.
	if errPeso := a.pesoAmmesso(); errPeso != nil {
		return errors.Join(errPeso, err, a.togli(nuovo))
	}
	if err == nil {
		err = verifica(ctx, a.in(nuovo, nomeDatabase))
	}
	if err == nil {
		err = a.segnaOra(a.in(nuovo, segnoNato))
	}
	if err == nil {
		a.qui("pronto")
		return nil
	}
	// I visitatori possono aver riempito il disco durante la creazione. Si guarda prima di pulire: un negozio a metà pesa
	// molto meno della differenza.
	if libero, errLibero := a.libero(); errLibero == nil && libero < postoPerUnNegozio/2 {
		err = fmt.Errorf("%w (%w)", errPosto, err)
	}
	return errors.Join(err, a.togli(nuovo))
}

// pesoAmmesso rifiuta un negozio nuovo che non lascerebbe nell'area il posto per il prossimo.
func (a area) pesoAmmesso() error {
	peso, err := pesoDi(a.in(nuovo))
	if err != nil {
		return err
	}
	if peso > massimoNegozio {
		return fmt.Errorf("il negozio nuovo pesa %.1f MB e può pesarne al più %d: due non starebbero nell'area con la riserva. "+
			"Probabilmente sono le foto messe con -foto", float64(peso)/mega, massimoNegozio/mega)
	}
	return nil
}

// pesoDi è lo spazio che i file sotto dir occupano nell'area, a pagine intere; zero se dir non c'è.
func pesoDi(dir string) (peso int64, err error) {
	const pagina = 4096
	err = filepath.WalkDir(dir, func(_ string, v fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		fi, err := v.Info()
		if err != nil {
			return err
		}
		peso += (fi.Size() + pagina - 1) / pagina * pagina
		return nil
	})
	return peso, err
}

// verifica apre il negozio nuovo e ne controlla la struttura e il segno.
func verifica(ctx context.Context, percorso string) (err error) {
	if _, err := os.Lstat(percorso); err != nil { // db.Apri lo creerebbe
		return err
	}
	d, err := db.Apri(percorso)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }()
	var esito string
	if err := d.Lettura.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&esito); err != nil {
		return fmt.Errorf("negozio nuovo non controllato: %w", err)
	} else if esito != "ok" {
		return fmt.Errorf("negozio nuovo guasto: %s", esito)
	}
	if segno, err := db.LeggiSegno(ctx, d.Lettura); err != nil {
		return err
	} else if !segno {
		return errors.New("il negozio nuovo non ha il segno del negozio finto")
	}
	return nil
}

func (a area) segna() error { return a.segnaOra(a.in(segnoCorso)) }

// scambia mette il negozio di «nuovo» al posto di quello in uso, con una sola chiamata: uno intero c'è sempre. Rifarlo
// rimette quello di prima.
func (a area) scambia() error {
	if ok, err := a.intero(nuovo); err != nil {
		return err
	} else if !ok {
		return errors.New("manca un negozio intero da mettere in uso")
	}
	modo := uint(unix.RENAME_EXCHANGE)
	if _, err := os.Lstat(a.in(inUso)); errors.Is(err, fs.ErrNotExist) {
		modo = unix.RENAME_NOREPLACE
	}
	if err := unix.Renameat2(unix.AT_FDCWD, a.in(nuovo), unix.AT_FDCWD, a.in(inUso), modo); err != nil {
		return fmt.Errorf("scambio delle cartelle: %w", err)
	}
	a.qui("scambiato")
	return nil
}

// svuota toglie tutti i negozi, per fare posto a uno nuovo. Lo crea avvio.
func (a area) svuota() error { return errors.Join(a.togli(inUso), a.togli(nuovo)) }

// pulisci chiude il ricambio: via il negozio che non serve più, se è riuscito il segno che farebbe aspettare il prossimo e, per
// ultimo, il segno del ricambio in corso.
func (a area) pulisci(riuscito bool) error {
	if ok, err := a.intero(inUso); err != nil {
		return err
	} else if !ok {
		return errors.New("il negozio in uso non è intero: non tolgo l'altro")
	}
	if err := a.togli(nuovo); err != nil {
		return err
	}
	a.qui("tolto")
	if riuscito {
		if err := a.togliSegno(segnoProva); err != nil {
			return err
		}
		a.qui("riuscito")
	}
	return a.togliSegno(segnoCorso)
}

// togliSegno toglie un segno, che è un file: una cartella al suo posto non si cancella.
func (a area) togliSegno(nome string) error {
	if err := os.Remove(a.in(nome)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// togli cancella la cartella nome passando da daButtare.
func (a area) togli(nome string) error {
	if err := os.RemoveAll(a.in(daButtare)); err != nil {
		return err
	}
	if err := os.Rename(a.in(nome), a.in(daButtare)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	a.qui("da buttare")
	return os.RemoveAll(a.in(daButtare))
}
