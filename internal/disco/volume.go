package disco

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// LivelliMassimi limita la discesa in slaves/ (LVM su RAID su LUKS…) e i passaggi da una
// partizione al suo disco, sia per il controllo della cifratura sia per la chiavetta.
const LivelliMassimi = 16

// PadrePartizione dà il disco della partizione d: il padre del percorso risolto in /sys.
// Se d non è una partizione dà la stringa vuota.
func PadrePartizione(d, reale string) (string, error) {
	_, err := os.Stat(filepath.Join(d, "partition"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return filepath.Dir(reale), nil
}

// Sottostanti dà i percorsi in /sys di tutti i dispositivi sotto d.
func Sottostanti(d string) ([]string, error) {
	dir := filepath.Join(d, "slaves")
	voci, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var sotto []string
	for _, v := range voci {
		sotto = append(sotto, filepath.Join(dir, v.Name()))
	}
	return sotto, nil
}

// NomeDellaSorgente dà il nome del kernel (dm-0, nvme1n1p2…) della sorgente in /dev di un
// montaggio. I link sotto /dev (/dev/disk/by-uuid/…, /dev/mapper/…) si risolvono; se non ci sono,
// /dev/mapper/NOME si cerca dal dm/name.
func NomeDellaSorgente(radice, sorgente string, cercaMapper func(classe, nome string) (string, error)) (string, error) {
	radiceReale, err := filepath.EvalSymlinks(radice)
	if err != nil {
		return "", err
	}
	devReale := filepath.Join(radiceReale, "dev")
	if r, err := filepath.EvalSymlinks(filepath.Join(radiceReale, sorgente)); err == nil {
		if rel, err := filepath.Rel(devReale, r); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			sorgente = "/dev/" + rel
		}
	}
	classe := filepath.Join(radice, "sys/class/block")
	if nome, ok := strings.CutPrefix(sorgente, "/dev/mapper/"); ok && !strings.Contains(nome, "/") {
		return cercaMapper(classe, nome)
	}
	nome := strings.TrimPrefix(sorgente, "/dev/")
	if strings.Contains(nome, "/") || nome == "" || nome == "." || nome == ".." {
		return "", errors.New("sorgente non riconosciuta")
	}
	if _, err := os.Stat(filepath.Join(classe, nome)); err != nil {
		return "", errors.New("dispositivo assente in /sys/class/block")
	}
	return nome, nil
}
