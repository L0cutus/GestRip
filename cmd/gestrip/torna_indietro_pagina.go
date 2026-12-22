package main

// La pagina «Torna alla versione di prima» del titolare (slice 215a, D-228): serve calcola l'anteprima con gli stessi
// controlli di gestrip torna-indietro senza -conferma (aggiornamentoDaDisfare, la finestra oraria con il margine), più
// «cosa si perde» (tornaindietro.ContaPerdite). Solo quando il titolare apre la pagina, con un tempo massimo; in sola
// lettura: niente scritto sul disco né nel database, nessuna richiesta all'aiutante, nessuna riga del registro.

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
)

// anteprimaDiServe è web.TornaIndietro: l'ambiente di gestrip torna-indietro (percorsi fissi, programma, utente,
// orologio), il database di serve e il tempo massimo dei conteggi.
type anteprimaDiServe struct {
	a     *ambienteAggiorna
	d     *db.DB
	tempo time.Duration
}

// contaPerdite è tornaindietro.ContaPerdite; i test la sostituiscono per provare come la pagina legge i suoi errori.
var contaPerdite = tornaindietro.ContaPerdite

// nonHoToccatoNiente è la coda dei rifiuti della console, che sulla pagina non serve.
const nonHoToccatoNiente = ". Non ho toccato niente"

// Anteprima è l'anteprima del torna-indietro per la pagina.
func (s anteprimaDiServe) Anteprima(ctx context.Context) tornaindietro.Anteprima {
	ap := tornaindietro.Anteprima{Adesso: s.a.programma}
	niente := func(err error) tornaindietro.Anteprima {
		ap.Niente = strings.TrimSuffix(err.Error(), nonHoToccatoNiente)
		return ap
	}
	// Come la console: il programma che gira deve essere la versione corrente.
	if corrente, err := aggiorna.Corrente(s.a.radice); err != nil {
		ap.Niente = "non riesco a leggere la versione corrente in " + s.a.radice + ": " + err.Error()
		return ap
	} else if corrente.String() != s.a.programma {
		ap.Niente = "questo programma è la versione " + s.a.programma + ", ma la versione corrente è " + corrente.String() +
			": riavvia GestRip"
		return ap
	}
	rif, err := s.a.aggiornamentoDaDisfare()
	if err != nil {
		return niente(err)
	}
	dati := filepath.Dir(s.a.db)
	ap.DiPrima, ap.Iniziato, ap.Riferimento = rif.da, rif.quando, rif.id
	ap.MessiDaParte = filepath.Join(dati, scambio.CartellaMessiDaParte)
	ap.Comando = "gestrip torna-indietro -conferma " + tornaindietro.Parola
	if regola, err := regolaDellOrario(ctx, s.d); err != nil {
		ap.Finestra = aggiorna.Finestra{Motivo: "i giorni di apertura non si leggono"}
	} else {
		ap.Finestra = aggiorna.FinestraDiScambio(s.a.orologio.Adesso(), regola, aggiorna.MargineApertura)
	}
	cc, ferma := context.WithTimeout(ctx, s.tempo)
	defer ferma()
	copia := filepath.Join(dati, scambio.CartellaCopie, rif.id, scambio.NomeDatabase)
	p, err := contaPerdite(cc, s.d.Lettura, copia)
	switch {
	case err == nil:
		ap.Perdite = p
	case errors.Is(err, tornaindietro.ErrCopiaCambiata):
		ap.Conteggi = tornaindietro.ConteggiCopiaCambiata
	case cc.Err() != nil:
		ap.Conteggi = tornaindietro.ConteggiScaduti
	default:
		ap.Conteggi = tornaindietro.ConteggiNonRiusciti
	}
	return ap
}
