package backup

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/disco"
)

// bloccaCartella sopra disco.BloccaCartella (slice 222): occupata → ErrDestinazioneOccupata; un errore
// dell'apertura torna com'è, senza il prefisso del lucchetto. Un errore del flock diverso da «occupata» non si
// provoca dal test (vedi docs/SVILUPPO.md, «Disco in comune»).
func TestBloccaCartellaSopraDisco(t *testing.T) {
	dir := t.TempDir()
	primo, err := bloccaCartella(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = primo.Close() }()
	if _, err := bloccaCartella(dir); err != ErrDestinazioneOccupata { // il sentinel torna nudo
		t.Errorf("seconda presa: %v, atteso ErrDestinazioneOccupata", err)
	}

	manca := filepath.Join(dir, "manca")
	_, err = bloccaCartella(manca)
	var pe *os.PathError
	if !errors.As(err, &pe) || errors.Is(err, disco.ErrLucchetto) || strings.Contains(err.Error(), "lucchetto") {
		t.Errorf("apertura: %v, atteso *os.PathError com'è", err)
	}
}
