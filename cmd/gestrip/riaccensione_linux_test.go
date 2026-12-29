//go:build linux

package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Che cosa fa serve quando l'aiutante lo riaccende dopo un «fallito» (slice 278, D-279), con il giornale ancora in corso, chiuso dal
// comando o interrotto: nessuna versione apre il database, e quella di current mostra la pagina. L'altra non la avvia nessuno.
func TestServeRiaccesoDopoFallito(t *testing.T) {
	for op, a := range map[string]string{operazioneAggiornamento: "1.5.0", operazioneTornaIndietro: "1.3.0"} {
		for _, corrente := range []string{"1.4.0", a} {
			for _, com := range []string{"comando vivo", "comando morto", "chiuso senza ritorno"} {
				t.Run(op+", current "+corrente+", "+com, func(t *testing.T) {
					p := nuovaRipresa(t, op, a, corrente)
					p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idRipresa, Da: "1.4.0", A: a, DatiNuovi: "/x/y"})
					switch com {
					case "comando vivo":
						l, err := giornale.Prendi(p.dati)
						must(t, err)
						la, err := giornale.PrendiAggiornamento(p.dati)
						must(t, err)
						t.Cleanup(func() { must(t, errors.Join(la.Rilascia(), l.Rilascia())) })
					case "chiuso senza ritorno":
						l, err := giornale.Prendi(p.dati)
						must(t, err)
						o, err := giornale.Riprendi(l, clock.Sistema{}, giornale.Leggi(p.dati).Reg)
						must(t, errors.Join(err, o.Fine(giornale.EsitoFallitaSenzaRitorno, "prova"), l.Rilascia()))
					}
					prima, err := os.ReadFile(p.db)
					must(t, err)
					err = avviaServe(t, opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: corrente,
						fileStatoScambio: p.stato, ripresa: p.l})
					if pagina := errors.Is(err, errPaginaDiBlocco); err == nil || pagina == (com == "comando vivo") {
						t.Errorf("uscita %v", err)
					}
					if com == "comando vivo" && !strings.Contains(err.Error(), "in questo momento è in corso") {
						t.Errorf("non è il giornale a fermarlo: %v", err)
					}
					if dopo, err := os.ReadFile(p.db); err != nil || !bytes.Equal(prima, dopo) {
						t.Errorf("database cambiato: %v", err)
					}
					if voci, _ := filepath.Glob(p.db + "-*"); len(voci) > 0 {
						t.Errorf("database aperto: %v", voci)
					}
					if p.richiesta(t) != nil {
						t.Error("una seconda ripresa chiesta dopo «fallito»")
					}
				})
			}
		}
	}
}
