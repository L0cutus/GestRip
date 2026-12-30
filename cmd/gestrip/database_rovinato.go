package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/web"
)

// Il controllo del database a ogni avvio di serve (slice 288, D-290, voce 81): dopo un blackout può essere rovinato, e aprirlo o
// migrarlo peggiorerebbe il danno. Si legge soltanto; rovinato, serve mostra la pagina di blocco.

// errDatabaseRovinato è l'uscita quando la pagina non si può mostrare: il dettaglio è già nel registro.
var errDatabaseRovinato = errors.New("GestRip non parte: il database è rovinato, il dettaglio è nel registro")

// bloccoDatabase è quello che la pagina dice di un database rovinato. L'errore di SQLite no: sta nel registro.
var bloccoDatabase = web.Blocco{Motivo: web.BloccoDatabaseRovinato, Dettagli: "database rovinato, il dettaglio è nel registro",
	Comando: "journalctl -u gestrip"}

// bloccoMancante è quello che la pagina dice di un database che manca (slice 290, D-293): il percorso e il segno stanno nel registro.
var bloccoMancante = web.Blocco{Motivo: web.BloccoDatabaseMancante, Dettagli: "il database manca, il dettaglio è nel registro",
	Comando: "journalctl -u gestrip"}

// segnaLavorato è backup.SegnaLavorato; una variabile per i test.
var segnaLavorato = backup.SegnaLavorato

// controlloDelDatabase è il controllo con il suo ultimo esito. Alla fine di una prova interrotta lo fa già la ripresa: se da allora il
// file è lo stesso serve non lo rifà, e non aspetta un altro minuto dopo uno scaduto.
type controlloDelDatabase struct {
	integro func(context.Context, string) error
	fatto   bool
	foto    string // com'era il database prima del controllo
	err     error
}

// fai controlla il database, al più per tempoIntegro.
func (c *controlloDelDatabase) fai(ctx context.Context, percorso string) error {
	ctx, annulla := context.WithTimeout(ctx, tempoIntegro)
	defer annulla()
	c.foto = comeStaIlDatabase(percorso)
	if c.err = backup.ControllaVuoto(percorso); c.err == nil {
		if c.err = c.integro(ctx, percorso); c.err == nil {
			c.err = backup.ControllaSenzaTabelle(ctx, percorso)
		}
	}
	c.fatto = true
	return c.err
}

// comeStaIlDatabase è la fotografia di gestrip.db e del suo -wal, senza leggerli: con il ctime, che cambia anche se chi riscrive il file
// gli rimette la data di prima. -shm no: cambia anche solo leggendo. Un -wal vuoto vale come assente: non porta niente, e lo crea anche il
// controllo.
func comeStaIlDatabase(percorso string) string {
	var b strings.Builder
	for _, s := range []string{"", "-wal"} {
		var st unix.Stat_t
		err := unix.Lstat(percorso+s, &st)
		switch {
		case errors.Is(err, fs.ErrNotExist), err == nil && s != "" && st.Size == 0:
			fmt.Fprintf(&b, "%s: assente\n", s)
		case err != nil:
			fmt.Fprintf(&b, "%s: errore: %v\n", s, err)
		default:
			fmt.Fprintf(&b, "%s: %d %d %d %d %d\n", s, st.Dev, st.Ino, st.Size, st.Mtim.Nano(), st.Ctim.Nano())
		}
	}
	return b.String()
}

// aiutanteAspetta dice se l'aiutante sta aspettando proprio questo avvio, con let che ha appena passato controllaLettura. Allora con un
// database rovinato serve esce con un errore: l'aiutante conta le uscite e torna indietro in un minuto e mezzo invece che in quindici. In
// ogni altro caso, e anche se non si sa, la pagina: nessuno conta le uscite, e systemd riavvierebbe serve ogni 30 secondi senza fine. Il
// lucchetto dell'aggiornamento non basta, lo tiene anche il comando con l'aiutante già morto. Si guarda a ogni avvio.
func aiutanteAspetta(ctx context.Context, let giornale.Lettura, fileStato string) bool {
	if let.Stato != giornale.InCorso || let.Reg == nil { // «in corso» passa solo con l'eccezione della D-207
		return false
	}
	s, presente, err := aggiorna.LeggiStato(fileStato)
	if err != nil {
		return false
	}
	if presente && s.UltimoScambio.Id == let.Reg.Id {
		switch s.UltimoScambio.Esito {
		case aggiorna.EsitoProvaInCorso, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRientroInCorso:
		default:
			return false // ha già deciso
		}
	}
	lavora, err := aiutanteAlLavoro(ctx)
	return err == nil && lavora
}

// unaVolta fa il controllo di serve, se non vale ancora quello della ripresa. Un errore è solo uno stop; l'esito è in c.err.
func (c *controlloDelDatabase) unaVolta(ctx context.Context, percorso string) (giàDetto bool, err error) {
	if giàDetto = c.fatto && c.foto == comeStaIlDatabase(percorso); !giàDetto {
		_ = c.fai(ctx, percorso)
	}
	return giàDetto, ctx.Err()
}
