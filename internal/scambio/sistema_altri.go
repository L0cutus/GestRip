//go:build !linux

package scambio

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// L'aiutante c'è solo su Linux.
var errSoloLinux = errors.New("scambio: l'aiutante dello scambio c'è solo su Linux")

type statoFile = struct{}

func ambienteVero(string) (*ambiente, error) { return nil, errSoloLinux }

// ControllaVersioneQui c'è solo su Linux (slice 215b).
func ControllaVersioneQui(context.Context, string, string, string, time.Duration) error {
	return errSoloLinux
}

// AiutanteAlLavoro: fuori da Linux l'aiutante non c'è.
func AiutanteAlLavoro(context.Context) (bool, error) { return false, nil }

// RicostruisciStato c'è solo su Linux (slice 289a).
func RicostruisciStato(context.Context, string, OpzioniRicostruisci, io.Writer) error {
	return errSoloLinux
}

func (a *ambiente) prendiLucchetto() (func(), error)        { return nil, errSoloLinux }
func (a *ambiente) scartaRichiesta() error                  { return errSoloLinux }
func (a *ambiente) controllaSpazio(Utente) error            { return errSoloLinux }
func (a *ambiente) copiaPrima(context.Context, *giro) error { return errSoloLinux }
func (a *ambiente) rimettiIlDatabase(*giro, string) error   { return errSoloLinux }

func (a *ambiente) tornaIndietro(context.Context, *giro) (string, error) { return "", errSoloLinux }

func (a *ambiente) rifiutaSubito(*giro, error, string) (string, error) { return "", errSoloLinux }

func (a *ambiente) riprendi(context.Context, string, Utente) (string, error) {
	return "", errSoloLinux
}

func (a *ambiente) segnaTentativo(string) error { return errSoloLinux }

func (a *ambiente) giàNelRegistro(string) (bool, error) { return true, errSoloLinux }
func (a *ambiente) segnaCominciata(string) error        { return errSoloLinux }
func (a *ambiente) segnaRifiutata(string, error) error  { return errSoloLinux }

func (a *ambiente) segnaInstallazione(string, string) error { return errSoloLinux }
func (a *ambiente) segnaProva(*giro) error                  { return errSoloLinux }

func (a *ambiente) ancoraAtteso(string) error { return errSoloLinux }

// erroreRitorno c'è anche qui perché flusso.go lo usa.
type erroreRitorno struct {
	err                   error
	toccato, copiaAlPosto bool
	rimasti               []string
}

func (e *erroreRitorno) dove(string, string) string { return "" }

func (e *erroreRitorno) Error() string { return e.err.Error() }

func (a *ambiente) leggiRichiesta() (Richiesta, Utente, error) {
	return Richiesta{}, Utente{}, errSoloLinux
}

func (a *ambiente) ripresaChiesta(string) bool { return false }

func (a *ambiente) riaccendi(context.Context, string) error { return errSoloLinux }

func (a *ambiente) leggiStatoConCalma() (aggiorna.Stato, bool, error) {
	return aggiorna.LeggiStato(a.fileStato)
}
