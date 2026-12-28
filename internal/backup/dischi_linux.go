package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/disco"
)

// dischiFisici risale dal montaggio fino ai dischi che lo ospitano (slice 256, D-252).
// Una sola incertezza su un ramo invalida tutto l'insieme. Si rilegge /sys a ogni controllo,
// anche alla conferma prima del registro. Non si apre nessun dispositivo.
func dischiFisici(radice string, m montaggio, dev uint64) (map[string]bool, *problemaDisco) {
	switch {
	case m.tipo == "overlay":
		return nil, &problemaDisco{discoOverlay, errors.New("montaggio overlay")}
	case fuseSenzaBlocchi(m.tipo):
		return nil, &problemaDisco{discoFUSE, fmt.Errorf("montaggio %s senza dispositivo a blocchi", m.tipo)}
	case strings.HasPrefix(m.sorgente, "/dev/loop"):
		return nil, &problemaDisco{discoLoop, fmt.Errorf("sorgente %q", m.sorgente)}
	case strings.HasPrefix(m.sorgente, "/dev/zram"):
		return nil, &problemaDisco{discoZram, fmt.Errorf("sorgente %q", m.sorgente)}
	}
	var radici []string
	if m.tipo == "btrfs" {
		// Il sottovolume può avere un altro 0:N rispetto al montaggio.
		if unix.Major(dev) != 0 || !strings.HasPrefix(m.majmin, "0:") || !strings.HasPrefix(m.sorgente, "/dev/") {
			return nil, &problemaDisco{discoIncoerente, fmt.Errorf("btrfs: stat %s, sorgente %q", numeroDispositivo(dev), m.sorgente)}
		}
		var err error
		radici, err = membriBtrfs(radice, m.sorgente)
		if err != nil {
			return nil, &problemaDisco{btrfsIncerto, fmt.Errorf("btrfs %q: %w", m.sorgente, err)}
		}
	} else {
		// Anche per ntfs-3g (fuseblk) conta il numero confermato da stat e da /sys.
		// Il nome della sorgente non prova mai su quale disco si scrive.
		numero := numeroDispositivo(dev)
		if numero != m.majmin {
			return nil, &problemaDisco{discoIncoerente, fmt.Errorf("stat %s diverso dal montaggio %s", numero, m.majmin)}
		}
		if unix.Major(dev) == 0 {
			return nil, &problemaDisco{discoAnonimo, fmt.Errorf("montaggio %s con dispositivo anonimo", m.tipo)}
		}
		radici = []string{filepath.Join(radice, "sys/dev/block", numero)}
	}
	dischi := map[string]bool{}
	ramo := map[string]bool{}
	for _, d := range radici {
		if problema := risali(radice, d, ramo, dischi); problema != nil {
			return nil, problema
		}
	}
	if len(dischi) == 0 {
		return nil, &problemaDisco{volumeVuoto, errors.New("nessun disco fisico")}
	}
	return dischi, nil
}

func numeroDispositivo(dev uint64) string {
	return fmt.Sprintf("%d:%d", unix.Major(dev), unix.Minor(dev))
}

var (
	reNumeroDispositivo = regexp.MustCompile(`^[1-9][0-9]*:[0-9]+$`)
	reNVMeMultipath     = regexp.MustCompile(`^virtual/nvme-subsystem/nvme-subsys[0-9]+/nvme[0-9]+n[0-9]+$`)
	reControllerNVMe    = regexp.MustCompile(`^nvme[0-9]+$`)
	reVolume            = regexp.MustCompile(`^(dm-|md|md_d)[0-9]+$`)
)

// risali segue tutti i rami anche oltre LUKS. Un dispositivo già incontrato sullo stesso
// ramo è un ciclo, mentre due partizioni dello stesso disco possono comparire su rami diversi.
func risali(radice, d string, ramo, dischi map[string]bool) *problemaDisco {
	reale, err := filepath.EvalSymlinks(d)
	if err != nil {
		return &problemaDisco{discoIlleggibile, fmt.Errorf("risalita da %s: %w", d, err)}
	}
	if ramo[reale] {
		return &problemaDisco{discoCiclico, fmt.Errorf("ciclo in %s", reale)}
	}
	if len(ramo) > disco.LivelliMassimi {
		return &problemaDisco{discoTroppoProfondo, fmt.Errorf("oltre %d livelli in %s", disco.LivelliMassimi, reale)}
	}
	ramo[reale] = true
	defer delete(ramo, reale)

	// Il link in slaves/ o devices/ deve individuare proprio quel dispositivo a blocchi.
	b, err := os.ReadFile(filepath.Join(reale, "dev"))
	if err != nil {
		return &problemaDisco{discoIlleggibile, err}
	}
	numero := strings.TrimSpace(string(b))
	blocchi := filepath.Join(radice, "sys/dev/block")
	if !reNumeroDispositivo.MatchString(numero) || (filepath.Dir(d) == blocchi && filepath.Base(d) != numero) {
		return &problemaDisco{discoIncoerente, fmt.Errorf("numero %q non valido per %s", numero, d)}
	}
	conferma, err := filepath.EvalSymlinks(filepath.Join(blocchi, numero))
	if err != nil {
		return &problemaDisco{discoIlleggibile, err}
	}
	if conferma != reale {
		return &problemaDisco{discoIncoerente, fmt.Errorf("%s indica %s invece di %s", numero, conferma, reale)}
	}

	nome := filepath.Base(reale)
	if strings.HasPrefix(nome, "loop") {
		return &problemaDisco{discoLoop, fmt.Errorf("dispositivo loop %s", reale)}
	}
	if strings.HasPrefix(nome, "zram") {
		return &problemaDisco{discoZram, fmt.Errorf("dispositivo zram %s", reale)}
	}
	padre, err := disco.PadrePartizione(d, reale)
	if err != nil {
		return &problemaDisco{discoIlleggibile, err}
	}
	if padre != "" {
		return risali(radice, padre, ramo, dischi)
	}
	// Le partizioni hardware eMMC sono sotto il disco ma non hanno "partition".
	// Il solo file dev non basta: anche un controller NVMe a caratteri ce l'ha.
	padre = filepath.Dir(reale)
	inClasse, err := filepath.EvalSymlinks(filepath.Join(radice, "sys/class/block", filepath.Base(padre)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return &problemaDisco{discoIlleggibile, err}
	}
	if inClasse == padre {
		return risali(radice, padre, ramo, dischi)
	}
	sotto, err := disco.Sottostanti(reale)
	if err != nil {
		return &problemaDisco{discoIlleggibile, err}
	}
	if reVolume.MatchString(nome) {
		if len(sotto) == 0 {
			return &problemaDisco{volumeVuoto, fmt.Errorf("nessun dispositivo in %s/slaves", reale)}
		}
		for _, s := range sotto {
			if problema := risali(radice, s, ramo, dischi); problema != nil {
				return problema
			}
		}
		return nil
	}
	// Il multipath NVMe nativo espone il disco sotto virtual/. Per gli altri
	// dispositivi virtuali un elenco slaves/ vuoto non basta a provare che siano dischi.
	rel, err := filepath.Rel(filepath.Join(radice, "sys/devices"), reale)
	if err != nil || !filepath.IsLocal(rel) {
		return &problemaDisco{discoIncoerente, fmt.Errorf("dispositivo fuori da /sys/devices: %s", reale)}
	}
	if strings.HasPrefix(rel, "virtual/") {
		if !reNVMeMultipath.MatchString(rel) {
			return &problemaDisco{discoVirtuale, fmt.Errorf("dispositivo virtuale sconosciuto %s", reale)}
		}
		if problema := controllaTrasportiNVMe(padre); problema != nil {
			return problema
		}
	}
	if len(sotto) != 0 {
		return &problemaDisco{volumeSconosciuto, fmt.Errorf("volume sconosciuto con dispositivi in %s/slaves", reale)}
	}
	dischi[numero] = true
	return nil
}

// Il sottosistema contiene i link ai controller nvmeN e i dischi nvmeXnY.
// Anche un solo controller di rete o loop rende incerta la separazione dei dischi.
func controllaTrasportiNVMe(sottosistema string) *problemaDisco {
	voci, err := os.ReadDir(sottosistema)
	if err != nil {
		return &problemaDisco{discoIlleggibile, err}
	}
	trovato := false
	for _, v := range voci {
		if !reControllerNVMe.MatchString(v.Name()) {
			continue
		}
		file := filepath.Join(sottosistema, v.Name(), "transport")
		b, err := os.ReadFile(file)
		if err != nil {
			return &problemaDisco{discoIlleggibile, err}
		}
		if trasporto := strings.TrimSpace(string(b)); trasporto != "pcie" {
			return &problemaDisco{discoVirtuale, fmt.Errorf("%s: trasporto NVMe %q diverso da pcie", file, trasporto)}
		}
		trovato = true
	}
	if !trovato {
		return &problemaDisco{discoIlleggibile, fmt.Errorf("nessun controller NVMe in %s", sottosistema)}
	}
	return nil
}

// membriBtrfs vuole un solo filesystem con quella sorgente. Glob salterebbe senza dirlo
// gli elenchi illeggibili. Anche i membri mancanti di un btrfs degradato contano: possono
// mancare da devices/, ma risultano in devinfo/.
func membriBtrfs(radice, sorgente string) ([]string, error) {
	nome, err := disco.NomeDellaSorgente(radice, sorgente, mapperUnivoco)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(radice, "sys/fs/btrfs")
	voci, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var membri []string
	for _, v := range voci {
		if v.Name() == "features" {
			continue
		}
		fs := filepath.Join(dir, v.Name())
		dispositivi, err := os.ReadDir(filepath.Join(fs, "devices"))
		if err != nil {
			return nil, err
		}
		trovato := false
		for _, d := range dispositivi {
			if d.Name() == nome {
				trovato = true
				break
			}
		}
		if !trovato {
			continue
		}
		if len(membri) != 0 {
			return nil, errors.New("più file system con la stessa sorgente")
		}
		info, err := os.ReadDir(filepath.Join(fs, "devinfo"))
		if err != nil {
			return nil, err
		}
		if len(info) != len(dispositivi) {
			return nil, fmt.Errorf("%s: %d voci in devinfo e %d in devices", fs, len(info), len(dispositivi))
		}
		for _, i := range info {
			mancante, err := os.ReadFile(filepath.Join(fs, "devinfo", i.Name(), "missing"))
			if err != nil {
				return nil, err
			}
			if strings.TrimSpace(string(mancante)) != "0" {
				return nil, fmt.Errorf("%s: membro %s mancante", fs, i.Name())
			}
		}
		for _, d := range dispositivi {
			p := filepath.Join(fs, "devices", d.Name())
			reale, err := filepath.EvalSymlinks(p)
			if err != nil {
				return nil, err
			}
			if filepath.Base(reale) != d.Name() {
				return nil, fmt.Errorf("%s indica un altro dispositivo: %s", p, reale)
			}
			membri = append(membri, reale)
		}
	}
	if len(membri) == 0 {
		return nil, errors.New("nessun file system con questa sorgente")
	}
	return membri, nil
}

// mapperUnivoco risolve /dev/mapper/NOME anche senza il link di udev. Per la chiavetta
// un nome ambiguo o un errore di lettura non permettono di identificare il btrfs.
func mapperUnivoco(classe, nome string) (string, error) {
	voci, err := os.ReadDir(classe)
	if err != nil {
		return "", err
	}
	var trovato string
	for _, v := range voci {
		if !strings.HasPrefix(v.Name(), "dm-") || !reVolume.MatchString(v.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(classe, v.Name(), "dm/name"))
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(string(b)) == nome {
			if trovato != "" {
				return "", errors.New("nome del volume ambiguo")
			}
			trovato = v.Name()
		}
	}
	if trovato == "" {
		return "", errors.New("volume assente")
	}
	return trovato, nil
}
