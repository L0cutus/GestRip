package aggiorna

import (
	"errors"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// conAggancio mette un aggancio per la durata del test.
func conAggancio[T any](t *testing.T, p *T, v T) {
	t.Helper()
	vecchio := *p
	*p = v
	t.Cleanup(func() { *p = vecchio })
}

func rifiutoCon(t *testing.T, err error, atteso string) {
	t.Helper()
	var r *pacchetto.Rifiuto
	if !errors.As(err, &r) {
		t.Fatalf("atteso un rifiuto %q, avuto %v", atteso, err)
	}
	if !strings.Contains(r.Messaggio, atteso) {
		t.Fatalf("rifiuto %q, atteso che contenga %q", r.Messaggio, atteso)
	}
}
