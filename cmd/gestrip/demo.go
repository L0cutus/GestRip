package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/db"
)

// L'accensione doppia del modo demo (slice 268, D-263): la riga «demo = si» nel file dell'apparecchio e il segno del
// negozio finto nel database. Con una sola delle due serve non parte: così il modo demo non si accende sul negozio vero
// e il negozio finto non passa per vero. Che cosa spegne lo dice serve (main.go), che cosa cambia nelle pagine
// internal/web/demo.go.

// avvisoDemo è la riga di serve nel modo demo.
const avvisoDemo = "gestrip: MODO DEMO (negozio finto): email, Telegram (invio e lettura), lavori automatici, backup, copia " +
	"remota, aggiornamenti, stampanti, assistente e sidecar spenti; scritture solo quelle permesse nella demo"

// Le quote della demo (slice 270, D-267), fra un azzeramento e l'altro: chiunque può entrare e aprire pagine senza fine.
const (
	// sessioniInDemo sono gli accessi aperti insieme; uno in più chiude il più vecchio.
	sessioniInDemo = 200
	// visiteInDemo sono le righe di visita nel registro delle azioni (al più una decina di MB); oltre si scrivono solo le
	// modifiche.
	visiteInDemo = 20_000
)

// controllaRicambio vuole la durata con «demo = si»: la fascia e la privacy la promettono, demo-ricambio la applica.
// Senza la demo la riga non serve, e se c'è non fa niente.
func controllaRicambio(conf apparecchio.Configurazione) error {
	if conf.Demo && conf.DemoRicambio == 0 {
		return fmt.Errorf("modo demo: nel file dell'apparecchio manca ogni quanto si azzera, per esempio «%s = 2h»: non parto. "+
			"Niente è stato toccato", apparecchio.ChiaveDemoRicambio)
	}
	return nil
}

// controllaDemo confronta le due metà prima di aprire il database: legge solo l'intestazione del file, e un rifiuto non
// lo tocca. Senza la riga un file che manca o non si legge non è affare suo: lo dice db.Apri, come sempre.
func controllaDemo(demo bool, percorso string) error {
	segno, err := db.SegnoNelFile(percorso)
	switch {
	case err != nil && !demo:
		return nil
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("modo demo: il database %s non c'è: si crea con lo strumento negoziofinto, non qui", percorso)
	case err != nil:
		return fmt.Errorf("modo demo: segno del negozio finto non letto: %w", err)
	}
	if err := demoConcorde(demo, segno, percorso); err != nil {
		return fmt.Errorf("%w. Niente è stato toccato", err)
	}
	return nil
}

// controllaDemoAperto ripete il confronto sul database aperto e non ancora migrato: un segno rimasto solo nel -wal
// (processo ucciso) nell'intestazione del file non si vede. Chiudendo, db.Chiudi porta il -wal nel file: il messaggio non
// promette che il file è rimasto com'era. Il caso opposto, demo = si con il segno ancora nel -wal, l'ha già rifiutato
// controllaDemo: negoziofinto chiude il database prima di dargli il suo nome, quindi un negozio finto finito ha il segno nel file.
func controllaDemoAperto(ctx context.Context, demo bool, d *db.DB, percorso string) error {
	segno, err := db.LeggiSegno(ctx, d.Lettura)
	if err != nil {
		return fmt.Errorf("segno del negozio finto: %w", err)
	}
	return demoConcorde(demo, segno, percorso)
}

func demoConcorde(demo, segno bool, percorso string) error {
	switch {
	case demo && !segno:
		return fmt.Errorf("modo demo: il file dell'apparecchio dice «%s = si» ma il database %s non è un negozio finto: non parto. "+
			"Se è un negozio vero togli quella riga; se vuoi la demo crea i dati con negoziofinto",
			apparecchio.ChiaveDemo, percorso)
	case segno && !demo:
		return fmt.Errorf("il database %s è un negozio finto, per la demo: non parto. "+
			"Per la demo scrivi «%s = si» nel file dell'apparecchio; per il negozio indica il suo database", percorso, apparecchio.ChiaveDemo)
	}
	return nil
}
