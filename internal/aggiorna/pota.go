package aggiorna

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/L0cutus/gestrip/internal/versione"
)

// VersioniDaTenere è quante versioni restano in releases dopo la potatura, la corrente compresa (slice 216a, D-226).
const VersioniDaTenere = 3

// PotaVersioni toglie da radice/releases le versioni vecchie (slice 216a, D-226). La chiama l'aiutante root a inizio
// giro, dopo PulisciTemporanee e prima di Installa. Restano sempre: la corrente; il Da e l'A dell'ultimo scambio nel
// file di stato (il Da dell'ultimo aggiornamento riuscito serve al torna-indietro; l'A di un torna-indietro fallito
// pulito è la versione verso cui si riprova); **ogni versione più nuova della corrente** (toglierla abbasserebbe il
// pavimento di MassimoInstallato). Poi le più alte fra quelle più vecchie della corrente, finché le versioni tenute
// sono VersioniDaTenere; le altre si tolgono una alla volta con TogliVersione (rinomina atomica in una temporanea di
// PulisciTemporanee, fsync di releases, rimozione).
//
// Niente potatura (nessuna versione tolta) se il file di stato è illeggibile (errore) o assente (nessun aggiornamento
// registrato: niente da potare), se current manca o è illeggibile (errore). Contano solo le cartelle vere con il nome
// esattamente di una versione: un collegamento simbolico o un altro nome non si tocca. Un errore su una versione non
// ferma le altre: gli errori tornati insieme, con le versioni tolte (dalla più alta alla più bassa).
func PotaVersioni(radice, fileStato string) ([]string, error) {
	s, presente, err := LeggiStato(fileStato)
	if err != nil {
		return nil, fmt.Errorf("aggiorna: potatura delle versioni saltata: %w", err)
	}
	if !presente {
		return nil, nil
	}
	c, err := Corrente(radice)
	if err != nil {
		return nil, fmt.Errorf("aggiorna: potatura delle versioni saltata: %w", err)
	}
	voci, err := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if err != nil {
		return nil, fmt.Errorf("aggiorna: potatura delle versioni saltata: %w", err)
	}
	protette := map[string]bool{c.String(): true, s.UltimoScambio.Da: true, s.UltimoScambio.A: true}
	type voce struct {
		nome string
		v    versione.V
	}
	var tenute int
	var vecchie []voce
	for _, e := range voci {
		pv, ok := analizzaNome(e.Name())
		if !ok || e.Type() != os.ModeDir {
			continue // un collegamento, un file o un altro nome: non conta e non si tocca
		}
		if protette[e.Name()] || pv.Confronta(c) >= 0 {
			tenute++
			continue
		}
		vecchie = append(vecchie, voce{e.Name(), pv})
	}
	slices.SortFunc(vecchie, func(a, b voce) int { return b.v.Confronta(a.v) }) // dalla più alta
	var tolte []string
	var errs []error
	for _, x := range vecchie {
		if tenute < VersioniDaTenere {
			tenute++
			continue
		}
		if err := TogliVersione(radice, x.nome); err != nil {
			errs = append(errs, fmt.Errorf("aggiorna: potatura di %s/%s: %w", CartellaReleases, x.nome, err))
			continue
		}
		tolte = append(tolte, x.nome)
	}
	return tolte, errors.Join(errs...)
}

// VersioniInstallate sono le versioni tenute in radice/releases, dalla più vecchia (slice 216b, la pagina
// «Aggiornamenti»), riconosciute come la potatura: solo cartelle vere con il nome esattamente di una versione. Non
// tocca niente; errore se releases non si legge.
func VersioniInstallate(radice string) ([]string, error) {
	voci, err := os.ReadDir(filepath.Join(radice, CartellaReleases))
	if err != nil {
		return nil, fmt.Errorf("aggiorna: %w", err)
	}
	var vv []versione.V
	for _, e := range voci {
		if pv, ok := analizzaNome(e.Name()); ok && e.Type() == os.ModeDir {
			vv = append(vv, pv)
		}
	}
	slices.SortFunc(vv, func(a, b versione.V) int { return a.Confronta(b) })
	r := make([]string, 0, len(vv))
	for _, v := range vv {
		r = append(r, v.String())
	}
	return r, nil
}
