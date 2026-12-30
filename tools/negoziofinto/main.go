// Comando negoziofinto crea i dati sintetici per la demo.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/disco"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/vendite"
)

const (
	dipendente = "demo@example.invalid"
	titolare   = "direzione@example.invalid"
	incompleto = "negozio-incompleto.db"
	database   = "gestrip.db"
)

func main() {
	if err := esegui(os.Args[1:], os.Stderr, rand.Text()); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "negoziofinto:", err)
		os.Exit(1)
	}
}

func esegui(args []string, out io.Writer, segreto string) error {
	f := flag.NewFlagSet("negoziofinto", flag.ContinueOnError)
	f.SetOutput(out)
	dati := f.String("dati", "", "cartella nuova o vuota")
	file := f.String("password-file", "", "file con la password del dipendente (almeno 12 caratteri)")
	foto := f.String("foto", "", "cartella di immagini sintetiche al posto dei disegni")
	ora := f.String("adesso", "", "istante di riferimento RFC3339 (predefinito ora)")
	if err := f.Parse(args); err != nil {
		return err
	}
	if f.NArg() != 0 || *dati == "" || *file == "" {
		return errors.New("uso: negoziofinto -dati CARTELLA -password-file FILE [-adesso RFC3339] [-foto CARTELLA]")
	}
	adesso := clock.Sistema{}.Adesso()
	if *ora != "" {
		t, err := time.Parse(time.RFC3339, *ora)
		if err != nil {
			return fmt.Errorf("-adesso: %w", err)
		}
		adesso = t.UTC()
	}
	raw, err := os.ReadFile(*file)
	if err != nil {
		return fmt.Errorf("-password-file: %w", err)
	}
	password := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
	if !accounts.PasswordAbbastanzaLunga(password) || strings.ContainsAny(password, "\r\n") || strings.TrimSpace(password) == "" {
		return fmt.Errorf("serve una password su una riga di almeno %d caratteri", accounts.LunghezzaMinima)
	}
	if err := os.MkdirAll(*dati, 0700); err != nil {
		return err
	}
	voci, err := os.ReadDir(*dati)
	if err != nil {
		return err
	}
	if len(voci) != 0 {
		return errors.New("cartella dei dati non vuota")
	}
	// Senza gestrip.db la presenza di media blocca già serve (backup.ControllaMancante).
	if err := os.Mkdir(filepath.Join(*dati, media.Cartella), 0700); err != nil {
		return err
	}
	parziale := filepath.Join(*dati, incompleto)
	err = semina(context.Background(), parziale, *foto, adesso, password, segreto)
	if err == nil {
		err = disco.RinominaSenzaSovrascrivere(parziale, filepath.Join(*dati, database))
	}
	if err != nil {
		return fmt.Errorf("creazione incompleta, non usare la cartella dei dati: %w", err)
	}
	// Il negozio è già pronto anche se l'avviso non arriva al terminale.
	_, _ = fmt.Fprintln(out, "Negozio finto pronto. Accesso dipendente:", dipendente)
	return nil
}

func utenti(ctx context.Context, d *db.DB, o clock.Orologio, password, segreto string) error {
	primo := accounts.NuovoPrimoTitolare(d, o)
	codice, _, err := primo.LinkDallaConsole(ctx)
	if err != nil {
		return err
	}
	if _, _, err := primo.Crea(ctx, codice, titolare, segreto, segreto, ""); err != nil {
		return err
	}
	inviti := accounts.NuoviInviti(d, o)
	invito, err := inviti.Invita(ctx, dipendente, "Banco demo", accounts.Dipendente, audit.Contesto{Attore: titolare})
	if err != nil {
		return err
	}
	return inviti.Accetta(ctx, invito.Token, password)
}

func semina(ctx context.Context, percorso, foto string, adesso time.Time, password, segreto string) (err error) {
	d, err := db.Apri(percorso)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }()
	o := clock.NuovoFinto(adesso.AddDate(-3, 0, 0))
	if _, err := d.Migra(ctx, o); err != nil {
		return err
	}
	if err := utenti(ctx, d, o, password, segreto); err != nil {
		return err
	}
	archivio := media.Nuovo(media.CartellaDi(percorso))
	n := negozio{
		o: o,
		b: buste.Nuove(d, o).ConFoto(archivio, normalizzatore{}),
		v: vendite.Nuove(d, o).ConFoto(archivio, normalizzatore{}),
	}
	if foto == "" {
		foto, err = os.MkdirTemp(filepath.Dir(percorso), ".disegni-")
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, os.RemoveAll(foto)) }()
		if err := disegna(foto); err != nil {
			return err
		}
	}
	n.foto, err = leggiFoto(foto)
	if err != nil {
		return err
	}
	if err := n.popola(ctx, adesso); err != nil {
		return err
	}
	// «FINT» nell'intestazione SQLite, indipendente dal profilo e dalla durata dell'audit.
	_, err = d.Scrittura.ExecContext(ctx, "PRAGMA application_id = 0x46494E54")
	return err
}
