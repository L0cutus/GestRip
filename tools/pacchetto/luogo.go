package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// controllaRimovibile dice se la cartella (che esiste) sta su un dispositivo rimovibile. È un aggancio interno non
// esportato: i test di unità lo sostituiscono; il binario compilato con il tag pacchettotest (solo per il test del
// programma vero, vedi prova_pacchettotest.go) lo spegne. Il binario normale non ha nessun modo di cambiarlo.
var controllaRimovibile = func(cartella string) error { return rimovibile(radiceSys, cartella) }

// radiceSys è la radice di sysfs; i test usano un albero finto.
var radiceSys = "/sys"

// avvisoProva, se non vuoto, si stampa su stderr a ogni avvio: lo imposta solo il binario di prova.
var avvisoProva string

// rimovibile risale dal dispositivo che contiene la cartella al disco fisico e guarda /sys/block/<disco>/removable:
// passa solo con «1». Il dispositivo è st_dev della cartella (maggiore:minore), cercato in <sys>/dev/block; da una
// partizione (c'è il file «partition») si sale al disco padre; da un dispositivo con un solo dispositivo sotto
// (slaves/, per esempio una chiavetta cifrata con LUKS) si scende a quello. Ogni caso che non si riesce a stabilire si
// rifiuta: file system senza disco (tmpfs, btrfs, rete, overlay), più dispositivi sotto (RAID, LVM su più dischi),
// removable mancante o diverso da 1.
func rimovibile(sys, cartella string) error {
	var st unix.Stat_t
	if err := unix.Stat(cartella, &st); err != nil {
		return fmt.Errorf("non riesco a leggere la cartella %s: %v", cartella, err)
	}
	return rimovibileDispositivo(sys, unix.Major(st.Dev), unix.Minor(st.Dev))
}

func rimovibileDispositivo(sys string, maggiore, minore uint32) error {
	nonSo := func(perché string) error {
		return fmt.Errorf("non riesco a stabilire se la cartella sta su un dispositivo rimovibile (%s): "+
			"la chiave si crea solo su una chiavetta vera; prova un'altra chiavetta o formattala FAT32 o exFAT", perché)
	}
	if maggiore == 0 {
		return nonSo("il file system non sta direttamente su un disco: tmpfs, btrfs, rete o simili")
	}
	d, err := filepath.EvalSymlinks(filepath.Join(sys, "dev", "block", fmt.Sprintf("%d:%d", maggiore, minore)))
	if err != nil {
		return nonSo(fmt.Sprintf("dispositivo %d:%d sconosciuto", maggiore, minore))
	}
	for range 8 {
		if _, err := os.Stat(filepath.Join(d, "partition")); err == nil {
			d = filepath.Dir(d) // da sdb1 a sdb
			continue
		}
		sotto, err := os.ReadDir(filepath.Join(d, "slaves"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nonSo("non leggo " + filepath.Join(d, "slaves"))
		}
		switch {
		case len(sotto) == 1:
			if d, err = filepath.EvalSymlinks(filepath.Join(d, "slaves", sotto[0].Name())); err != nil {
				return nonSo("non seguo " + sotto[0].Name())
			}
			continue
		case len(sotto) > 1:
			return nonSo(filepath.Base(d) + " sta su più dispositivi")
		}
		b, err := os.ReadFile(filepath.Join(d, "removable"))
		if err != nil {
			return nonSo(filepath.Base(d) + " non dice se è rimovibile")
		}
		if strings.TrimSpace(string(b)) != "1" {
			return fmt.Errorf("la cartella sta sul disco %s, che non è rimovibile: la chiave privata non deve stare "+
				"su un disco fisso (D-201), usa una chiavetta vera (alcuni dischi e chiavette USB si dichiarano fissi: "+
				"prova un'altra chiavetta)", filepath.Base(d))
		}
		return nil
	}
	return nonSo("troppi livelli di dispositivi")
}

// dentroRepoGit dice il repo git che contiene la cartella (salendo fino alla radice si cerca «.git», cartella o
// file), o "" se non ce n'è. La cartella deve esistere; i collegamenti simbolici si risolvono prima. Non riconosce un
// repo bare (senza .git: la cartella stessa è il repo, con HEAD, objects/ e refs/) né un GIT_DIR altrove: lì non si
// lavora per sbaglio come in un repo normale, e il caso non si controlla.
func dentroRepoGit(cartella string) (string, error) {
	d, err := filepath.EvalSymlinks(cartella)
	if err != nil {
		return "", err
	}
	if d, err = filepath.Abs(d); err != nil {
		return "", err
	}
	for {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d, nil
		}
		su := filepath.Dir(d)
		if su == d {
			return "", nil
		}
		d = su
	}
}
