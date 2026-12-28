package backup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// Come in apparecchio/volume_test.go, i link in /sys portano alle cartelle dei dispositivi.
type alberoDischi struct {
	t      *testing.T
	radice string
}

func nuoviDischi(t *testing.T) *alberoDischi {
	a := &alberoDischi{t, t.TempDir()}
	a.dispositivo("pci/nvme0/nvme0n1", "259:0")
	a.partizione("nvme0n1", "nvme0n1p2", "259:2")
	a.dispositivo("pci/usb/block/sdb", "8:16")
	a.partizione("sdb", "sdb1", "8:17")
	a.scrivi("sys/class/block/sdb/removable", "0")
	return a
}

func (a *alberoDischi) scrivi(nome, testo string) {
	a.t.Helper()
	p := filepath.Join(a.radice, nome)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		a.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(testo+"\n"), 0o644); err != nil {
		a.t.Fatal(err)
	}
}

func (a *alberoDischi) link(nome, destinazione string) {
	a.t.Helper()
	p := filepath.Join(a.radice, nome)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		a.t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(a.radice, destinazione), p); err != nil {
		a.t.Fatal(err)
	}
}

func (a *alberoDischi) dispositivo(percorso, numero string, sotto ...string) {
	a.t.Helper()
	dir := "sys/devices/" + percorso
	a.scrivi(dir+"/dev", numero)
	if strings.HasPrefix(filepath.Base(dir), "dm-") {
		a.scrivi(dir+"/dm/name", filepath.Base(dir))
	}
	a.link("sys/dev/block/"+numero, dir)
	a.link("sys/class/block/"+filepath.Base(dir), dir)
	if err := os.MkdirAll(filepath.Join(a.radice, dir, "slaves"), 0o755); err != nil {
		a.t.Fatal(err)
	}
	for _, nome := range sotto {
		a.link(dir+"/slaves/"+nome, "sys/class/block/"+nome)
	}
}

func (a *alberoDischi) partizione(padre, nome, numero string) {
	dir := "sys/class/block/" + padre + "/" + nome
	a.scrivi(dir+"/dev", numero)
	a.scrivi(dir+"/partition", "1")
	a.link("sys/dev/block/"+numero, dir)
	a.link("sys/class/block/"+nome, dir)
}

func (a *alberoDischi) btrfs(id string, nomi ...string) {
	for i, nome := range nomi {
		a.link("sys/fs/btrfs/"+id+"/devices/"+nome, "sys/class/block/"+nome)
		a.scrivi(fmt.Sprintf("sys/fs/btrfs/%s/devinfo/%d/missing", id, i+1), "0")
	}
}

func (s *scena) montaDischi(dati, chiavetta string) {
	riga := func(id, punto, spec string) string {
		c := strings.Fields(spec)
		var maggiore, minore uint32
		if _, err := fmt.Sscanf(c[0], "%d:%d", &maggiore, &minore); err != nil {
			s.sis.albero.t.Fatal(err)
		}
		s.sis.dev[punto] = unix.Mkdev(maggiore, minore)
		return id + " 1 " + c[0] + " / " + punto + " rw - " + c[1] + " " + c[2] + " rw\n"
	}
	s.sis.info = rigaRadice() + riga("39", s.dati, dati) + riga("40", s.chiavetta, chiavetta)
}

const (
	stessoDisco = "è sullo stesso disco dei dati"
	discoIgnoto = "non riesco a capire su quale disco sta"
)

func TestChiavettaDischiFisici(t *testing.T) {
	s := nuovaScena(t, "chiavetta")
	a := s.sis.albero
	a.dispositivo("pci/block/sda", "8:0")
	a.partizione("sda", "sda1", "8:1")
	a.partizione("sda", "sda2", "8:2")
	a.partizione("nvme0n1", "nvme0n1p1", "259:1")
	a.dispositivo("pci/nvme1/nvme1n1", "259:3")
	a.scrivi("sys/devices/pci/nvme1/dev", "240:1") // Il controller è un dispositivo a caratteri.
	a.partizione("nvme1n1", "nvme1n1p1", "259:4")
	a.dispositivo("pci/block/mmcblk0", "179:0")
	a.partizione("mmcblk0", "mmcblk0p1", "179:1")
	a.dispositivo("pci/block/mmcblk0/mmcblk0boot0", "179:8")
	a.dispositivo("pci/block/mmcblk0/mmcblk0gp0", "179:32")
	a.dispositivo("pseudo_0/adapter0/host1/target1:0:0/1:0:0:0/block/sdc", "8:32")
	a.partizione("sdc", "sdc1", "8:33")
	a.dispositivo("virtual/nvme-subsystem/nvme-subsys12/nvme3n10", "259:5")
	a.scrivi("sys/devices/pci/nvme3/transport", "pcie")
	a.link("sys/devices/virtual/nvme-subsystem/nvme-subsys12/nvme3", "sys/devices/pci/nvme3")
	a.partizione("nvme3n10", "nvme3n10p1", "259:6")
	a.partizione("nvme3n10", "nvme3n10p2", "259:7")
	a.dispositivo("virtual/block/dm-0", "253:0", "sda1")
	a.scrivi("sys/class/block/dm-0/dm/uuid", "CRYPT-LUKS2-dati")
	a.scrivi("sys/class/block/dm-0/dm/name", "dati")
	a.dispositivo("virtual/block/dm-1", "253:1", "dm-0")
	a.scrivi("sys/class/block/dm-1/dm/uuid", "LVM-dati")
	a.dispositivo("virtual/block/dm-2", "253:2", "dm-0")
	a.dispositivo("virtual/block/md0", "9:0", "sdb1", "nvme0n1p1")
	a.partizione("md0", "md0p1", "9:1")
	a.dispositivo("virtual/block/md1", "9:2", "dm-1", "sdb1")
	a.dispositivo("virtual/block/md2", "9:3", "sda1", "sda2")
	a.btrfs("uno", "dm-0", "nvme0n1p1")
	a.btrfs("due", "sdb1", "nvme1n1p1")
	a.link("dev/disk/by-uuid/due", "dev/sdb1")
	a.scrivi("dev/sdb1", "")
	const (
		sata  = "8:1 ext4 /dev/sda1"
		usb   = "8:17 exfat /dev/sdb1"
		nvme  = "259:2 ext4 /dev/nvme0n1p2"
		lv    = "253:1 ext4 /dev/mapper/lv"
		raid  = "9:1 ext4 /dev/md0p1"
		btrfs = "0:31 btrfs /dev/mapper/dati"
	)
	for _, c := range []struct{ nome, dati, chiavetta, motivo string }{
		{"partizioni sorelle", sata, "8:2 ext4 /dev/sda2", stessoDisco},
		{"USB con removable a zero", sata, usb, ""},
		{"NVMe stesso disco", nvme, "259:1 ext4 /dev/nvme0n1p1", stessoDisco},
		{"secondo NVMe interno", nvme, "259:4 ext4 /dev/nvme1n1p1", ""},
		{"SD in lettore MMC", nvme, "179:1 exfat /dev/mmcblk0p1", ""},
		{"eMMC boot0", "179:1 ext4 /dev/mmcblk0p1", "179:8 ext4 /dev/mmcblk0boot0", stessoDisco},
		{"eMMC gp0", "179:1 ext4 /dev/mmcblk0p1", "179:32 ext4 /dev/mmcblk0gp0", stessoDisco},
		{"due LV sopra LUKS", lv, "253:2 ext4 /dev/mapper/altro", stessoDisco},
		{"oltre LUKS", lv, "8:2 ext4 /dev/sda2", stessoDisco},
		{"LVM e LUKS separati", usb, lv, ""},
		{"due RAID con un disco in comune", raid, "9:2 ext4 /dev/md1", stessoDisco},
		{"RAID separati con due rami sullo stesso disco", raid, "9:3 ext4 /dev/md2", ""},
		{"btrfs secondo disco in comune", nvme, btrfs, stessoDisco},
		{"btrfs su LUKS", sata, btrfs, stessoDisco},
		{"due btrfs separati", btrfs, "0:32 btrfs /dev/disk/by-uuid/due", ""},
		{"overlay dei dati", "0:99 overlay overlay", usb, discoIgnoto},
		{"overlay al posto della chiavetta", sata, "0:99 overlay overlay", discoIgnoto},
		{"scsi_debug", sata, "8:33 ext4 /dev/sdc1", ""},
		{"NVMe multipath", "259:6 ext4 /dev/nvme3n10p1", usb, ""},
		{"NVMe multipath condiviso", "259:6 ext4 /dev/nvme3n10p1", "259:7 ext4 /dev/nvme3n10p2", stessoDisco},
		{"FUSE a blocchi", sata, "8:17 fuseblk /dev/sdb1", ""},
		{"FUSE a blocchi senza disco", sata, "8:99 fuseblk /dev/sdb1", discoIgnoto},
		{"FUSE a blocchi anonimo", sata, "0:99 fuseblk /dev/sdb1", discoIgnoto},
		{"FUSE a blocchi con sorgente falsa", sata, "8:2 fuseblk /dev/sdb1", stessoDisco},
		{"FUSE a blocchi su disco separato malgrado il nome", sata, "8:17 fuseblk /dev/sda2", ""},
		{"FUSE ordinario", sata, "8:17 fuse /dev/sdb1", discoIgnoto},
		{"FUSE con sottotipo", "8:1 fuse.esempio /dev/sda1", usb, discoIgnoto},
		{"anonimo", sata, "0:99 ext4 /dev/sdb1", discoIgnoto},
	} {
		t.Run(c.nome, func(t *testing.T) {
			s.montaDischi(c.dati, c.chiavetta)
			err := ControllaChiavetta(s.chiavetta, s.dati)
			if c.motivo == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), c.motivo) ||
				errors.Is(err, ErrStessoDisco) != (c.motivo == stessoDisco) ||
				errors.Is(err, ErrDiscoNonIdentificato) != (c.motivo == discoIgnoto) {
				t.Fatalf("atteso %q, avuto %v", c.motivo, err)
			}
		})
	}
}

func TestChiavettaTrasportiNVMe(t *testing.T) {
	const sottosistema = "virtual/nvme-subsystem/nvme-subsys1"
	for _, c := range []struct {
		nome      string
		trasporti []string
		causa     string
	}{
		{"senza controller", nil, "controller"},
		{"due PCIe", []string{"pcie", "pcie"}, ""},
		{"loop", []string{"loop"}, "loop"},
		{"TCP dopo PCIe", []string{"pcie", "tcp"}, "tcp"},
		{"RDMA prima di PCIe", []string{"rdma", "pcie"}, "rdma"},
		{"FC", []string{"fc"}, "fc"},
		{"file assente", []string{"pcie", "assente"}, "transport"},
		{"file illeggibile", []string{"illeggibile"}, "transport"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			s := nuovaScena(t, "chiavetta")
			a := s.sis.albero
			a.dispositivo(sottosistema+"/nvme1n1", "259:9")
			for i, trasporto := range c.trasporti {
				nome := fmt.Sprintf("nvme%d", i+10)
				dir := "sys/devices/virtual/nvme-fabrics/ctl/" + nome
				if trasporto == "pcie" {
					dir = "sys/devices/pci/" + nome
				}
				a.link("sys/devices/"+sottosistema+"/"+nome, dir)
				switch trasporto {
				case "assente":
					a.scrivi(dir+"/dev", "240:1")
				case "illeggibile":
					a.link(dir+"/transport", dir+"/transport")
				default:
					a.scrivi(dir+"/transport", trasporto)
				}
			}
			s.montaDischi("259:2 ext4 /dev/nvme0n1p2", "259:9 ext4 /dev/nvme1n1")
			err := ControllaChiavetta(s.chiavetta, s.dati)
			if c.causa == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var r *rifiutoDisco
			if !errors.Is(err, ErrDiscoNonIdentificato) || !errors.As(err, &r) || !strings.Contains(r.causa.Error(), c.causa) {
				t.Fatalf("attesa causa %q, avuto %+v", c.causa, r)
			}
		})
	}
}

func TestChiavettaDiscoNonIdentificato(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(*alberoDischi)
	}{
		{"loop", func(a *alberoDischi) { a.dispositivo("virtual/block/loop0", "7:0") }},
		{"zram", func(a *alberoDischi) { a.dispositivo("virtual/block/zram0", "7:0") }},
		{"NVMe fuori dal sottosistema", func(a *alberoDischi) { a.dispositivo("virtual/block/nvme3n1", "7:0") }},
		{"NVMe nome incompleto", func(a *alberoDischi) { a.dispositivo("virtual/nvme-subsystem/nvme-subsys0/nvme3n", "7:0") }},
		{"NVMe percorso più lungo", func(a *alberoDischi) { a.dispositivo("virtual/nvme-subsystem/nvme-subsys0/altro/nvme3n1", "7:0") }},
		{"virtuale sconosciuto", func(a *alberoDischi) { a.dispositivo("virtual/block/altro", "7:0") }},
		{"dm senza dischi", func(a *alberoDischi) { a.dispositivo("virtual/block/dm-0", "7:0") }},
		{"md senza dischi", func(a *alberoDischi) { a.dispositivo("virtual/block/md0", "7:0") }},
		{"loop sotto dm", func(a *alberoDischi) {
			a.dispositivo("virtual/block/loop0", "7:1")
			a.dispositivo("virtual/block/dm-0", "7:0", "sdb1", "loop0")
		}},
		{"zram sotto dm", func(a *alberoDischi) {
			a.dispositivo("virtual/block/zram0", "7:1")
			a.dispositivo("virtual/block/dm-0", "7:0", "sdb1", "zram0")
		}},
		{"ciclo con un ramo buono", func(a *alberoDischi) {
			a.dispositivo("virtual/block/dm-0", "7:0", "dm-1", "sdb1")
			a.dispositivo("virtual/block/dm-1", "7:1", "dm-0")
		}},
		{"troppi livelli", func(a *alberoDischi) {
			sotto := "sdb1"
			for i := 17; i >= 0; i-- {
				nome := fmt.Sprintf("dm-%d", i)
				a.dispositivo("virtual/block/"+nome, fmt.Sprintf("7:%d", i), sotto)
				sotto = nome
			}
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			s := nuovaScena(t, "chiavetta")
			a := s.sis.albero
			c.prepara(a)
			d, err := filepath.EvalSymlinks(filepath.Join(a.radice, "sys/dev/block/7:0"))
			if err != nil {
				t.Fatal(err)
			}
			s.montaDischi("259:2 ext4 /dev/nvme0n1p2", "7:0 ext4 /dev/"+filepath.Base(d))
			if err := ControllaChiavetta(s.chiavetta, s.dati); !errors.Is(err, ErrDiscoNonIdentificato) {
				t.Fatalf("atteso disco ignoto, avuto %v", err)
			}
		})
	}
}

func TestChiavettaBtrfsIncerto(t *testing.T) {
	for _, c := range []struct {
		nome   string
		guasto func(*alberoDischi)
	}{
		{"nome del membro diverso dal link", func(a *alberoDischi) {
			a.link("sys/fs/btrfs/uno/devices/sdc", "sys/class/block/sdb")
			a.scrivi("sys/fs/btrfs/uno/devinfo/2/missing", "0")
		}},
		{"due filesystem con la stessa sorgente", func(a *alberoDischi) { a.btrfs("altro", "sdb1") }},
		{"link pendente", func(a *alberoDischi) {
			a.link("sys/fs/btrfs/uno/devices/sdc", "sys/class/block/sdc")
			a.scrivi("sys/fs/btrfs/uno/devinfo/2/missing", "0")
		}},
		{"membro mancante", func(a *alberoDischi) { a.scrivi("sys/fs/btrfs/uno/devinfo/1/missing", "1") }},
		{"membro senza link", func(a *alberoDischi) { a.scrivi("sys/fs/btrfs/uno/devinfo/2/missing", "0") }},
		{"elenco illeggibile", func(a *alberoDischi) { a.link("sys/fs/btrfs/altro/devices", "sys/assente") }},
	} {
		t.Run(c.nome, func(t *testing.T) {
			s := nuovaScena(t, "chiavetta")
			a := s.sis.albero
			a.btrfs("uno", "sdb1")
			c.guasto(a)
			s.montaDischi("259:2 ext4 /dev/nvme0n1p2", "0:31 btrfs /dev/sdb1")
			if err := ControllaChiavetta(s.chiavetta, s.dati); !errors.Is(err, ErrDiscoNonIdentificato) {
				t.Fatalf("atteso disco ignoto, avuto %v", err)
			}
		})
	}
}

func TestChiavettaCollegamentoIncoerente(t *testing.T) {
	s := nuovaScena(t, "chiavetta")
	// Il numero in mountinfo e quello di stat concordano, ma il link in /sys porta a un altro dispositivo.
	s.sis.albero.link("sys/dev/block/8:18", "sys/class/block/sdb1")
	s.montaDischi("259:2 ext4 /dev/nvme0n1p2", "8:18 ext4 /dev/sdb2")
	if err := ControllaChiavetta(s.chiavetta, s.dati); !errors.Is(err, ErrDiscoNonIdentificato) {
		t.Fatalf("link incoerente: %v", err)
	}
}

func TestChiavettaMontaggioIncoerente(t *testing.T) {
	s := nuovaScena(t, "chiavetta")
	s.sis.albero.partizione("sdb", "sdb2", "8:18")
	for _, dev := range []uint64{unix.Mkdev(0, 42), unix.Mkdev(8, 18)} {
		s.sis.dev[s.chiavetta] = dev
		if err := ControllaChiavetta(s.chiavetta, s.dati); !errors.Is(err, ErrDiscoNonIdentificato) || !strings.Contains(err.Error(), "non coincidono") {
			t.Errorf("stat %d:%d diverso dalla tabella: %v", unix.Major(dev), unix.Minor(dev), err)
		}
	}
}

// Lo stesso montaggio (anche alla conferma), ma sotto il volume compare il disco dei dati
// oppure /sys non si legge più. Niente nuova riga, nemmeno «cartella», e nessuna rotazione.
func TestChiavettaRifiutataNelGiro(t *testing.T) {
	for _, quando := range []string{"inizio", "conferma"} {
		for _, motivo := range []string{stessoDisco, discoIgnoto} {
			t.Run(quando+" "+motivo, func(t *testing.T) {
				ctx := context.Background()
				pn := nuovaProvaNotturno(t, adessoStato)
				var registro strings.Builder
				pn.n.ConRegistro(slog.New(slog.NewTextHandler(&registro, nil)))
				s := pn.s
				a := s.sis.albero
				a.dispositivo("virtual/block/dm-0", "253:0", "sdb1")
				s.sis.info = rigaRadice() + strings.NewReplacer("8:17", "253:0", "/dev/sdb1", "/dev/dm-0").Replace(rigaChiavetta(s.chiavetta))
				s.sis.dev[s.chiavetta] = unix.Mkdev(253, 0)
				r := ruotaProva{s, pn.p.s.DB}
				vecchio := r.archivio(t, alle(2026, 1, 1, 2, 30), true, false)
				guasto := func() {
					if motivo == stessoDisco {
						a.link("sys/class/block/dm-0/slaves/nvme0n1", "sys/class/block/nvme0n1")
					} else {
						a.radice = t.TempDir()
					}
				}
				if quando == "inizio" {
					guasto()
				} else {
					pn.n.verifica = func(ctx context.Context, dati, file string) (Verificato, error) {
						v, err := VerificaArchivio(ctx, dati, file)
						guasto()
						return v, err
					}
				}
				e, fatto, err := pn.n.Giro(ctx)
				if !fatto || e.Esito != EsitoFallito || err == nil || !strings.Contains(e.Errore, motivo) || errors.Is(err, ErrChiavettaCambiata) != (quando == "conferma") {
					t.Errorf("giro: %+v %v", e, err)
				}
				causa := "259:0"
				if motivo == discoIgnoto {
					causa = "/sys/dev/block/253:0"
					if !strings.Contains(e.Errore, "chiavetta") || !strings.Contains(e.Errore, "leggere") {
						t.Errorf("mancano lato o regola: %q", e.Errore)
					}
				}
				if !strings.Contains(registro.String(), "chiavetta=253:0") || !strings.Contains(registro.String(), "dati=259:2") ||
					!strings.Contains(registro.String(), causa) {
					t.Errorf("diagnosi nel registro: %s", registro.String())
				}
				st, err := pn.n.Stato(ctx)
				if err != nil {
					t.Fatal(err)
				}
				if len(st.Verifiche) != 1 || st.Verifiche[0].Archivio != vecchio.File || st.CeBackup {
					t.Errorf("registro: %+v", st.Verifiche)
				}
				if _, err := os.Stat(vecchio.File); err != nil {
					t.Errorf("rotazione: %v", err)
				}
				if len(st.Esecuzioni) != 1 || st.Esecuzioni[0].Errore != e.Errore || strings.ContainsAny(e.Errore, "/\n") {
					t.Fatalf("storico: %+v", st.Esecuzioni)
				}
				pp := st.Allarme()
				if len(pp) == 0 || pp[0].Codice != ProblemaChiavetta || pp[0].Testo != e.Errore || strings.Contains(pp[0].Testo, "/") {
					t.Errorf("banner: %+v", pp)
				}
				m, manda, _, _ := decidiAvviso(statoAvvisi{}, pp, false, st.Adesso)
				if !manda || strings.Count(m.Testo, e.Errore) != 1 || strings.Contains(m.Testo, a.radice) {
					t.Errorf("avviso: %q", m.Testo)
				}
				// Quando il problema è sparito, resta il motivo di quel giro, una volta sola.
				st.Chiavetta = nil
				m, manda, _, _ = decidiAvviso(statoAvvisi{}, st.Allarme(), false, st.Adesso)
				if !manda || strings.Count(m.Testo, e.Errore) != 1 {
					t.Errorf("motivo dallo storico: %q", m.Testo)
				}
				st.Esecuzioni[0].Errore += " /percorso/riservato"
				m, _, _, _ = decidiAvviso(statoAvvisi{}, st.Allarme(), false, st.Adesso)
				if strings.Contains(m.Testo, "riservato") {
					t.Errorf("errore grezzo nell'avviso: %q", m.Testo)
				}
			})
		}
	}
}

func TestChiavettaErrorePasseggero(t *testing.T) {
	pn := nuovaProvaNotturno(t, adessoStato)
	dir := filepath.Join(pn.s.sis.albero.radice, "sys/class/block/sdb/slaves")
	// Un elenco illeggibile anche se il test gira da root.
	if err := os.Rename(dir, dir+".prima"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, err := pn.n.Giro(context.Background())
	if err := os.Rename(dir, dir+".guasto"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir+".prima", dir); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(err, ErrDiscoNonIdentificato) {
		t.Fatalf("slaves illeggibile: %v", err)
	}
	st, err := pn.n.Stato(context.Background())
	if err != nil || st.Chiavetta != nil {
		t.Fatalf("controllo successivo: %v %v", st.Chiavetta, err)
	}
	m, manda, _, _ := decidiAvviso(statoAvvisi{}, st.Allarme(), false, st.Adesso)
	if !manda || !strings.Contains(m.Testo, discoIgnoto) {
		t.Errorf("motivo del giro fallito: %q", m.Testo)
	}
	pn.o.Sposta(AttesaFraTentativi)
	if e, fatto, err := pn.n.Giro(context.Background()); err != nil || !fatto || e.Esito != EsitoOK {
		t.Fatalf("giro seguente: %+v %v", e, err)
	}
}

func TestChiavettaAlberoIncoerente(t *testing.T) {
	const nv = "259:2 ext4 /dev/nvme0n1p2"
	for _, c := range []struct {
		nome      string
		prepara   func(*alberoDischi)
		chiavetta string
	}{
		{"dm vuoto accanto a un disco buono", func(a *alberoDischi) {
			a.dispositivo("virtual/block/dm-1", "253:1")
			a.dispositivo("virtual/block/dm-0", "253:0", "dm-1", "sdb1")
		}, "253:0 ext4 /dev/dm-0"},
		{"disco con slaves", func(a *alberoDischi) {
			a.dispositivo("pci/block/sdz", "8:32", "nvme0n1p2")
		}, "8:32 ext4 /dev/sdz"},
		{"partition illeggibile", func(a *alberoDischi) {
			a.dispositivo("pci/block/sdz", "8:32")
			a.link("sys/devices/pci/block/sdz/partition", "sys/devices/pci/block/sdz/partition")
		}, "8:32 ext4 /dev/sdz"},
		{"fuori da sys devices", func(a *alberoDischi) {
			a.dispositivo("../altro/sdz", "8:32")
		}, "8:32 ext4 /dev/sdz"},
		{"numero di un altro dispositivo sotto dm", func(a *alberoDischi) {
			a.dispositivo("pci/block/sdz", "8:32")
			a.scrivi("sys/class/block/sdz/dev", "8:16")
			a.dispositivo("virtual/block/dm-0", "253:0", "sdz")
		}, "253:0 ext4 /dev/dm-0"},
		{"dm name illeggibile", func(a *alberoDischi) {
			a.dispositivo("virtual/block/dm-0", "253:0", "sdb1")
			a.scrivi("sys/class/block/dm-0/dm/name", "x")
			a.link("sys/class/block/dm-1", "sys/assente")
			a.btrfs("u", "dm-0")
		}, "0:31 btrfs /dev/mapper/x"},
		{"mapper ambiguo", func(a *alberoDischi) {
			a.dispositivo("virtual/block/dm-0", "253:0", "sdb1")
			a.dispositivo("virtual/block/dm-1", "253:1", "nvme0n1p2")
			a.scrivi("sys/class/block/dm-0/dm/name", "x")
			a.scrivi("sys/class/block/dm-1/dm/name", "x")
			a.btrfs("u", "dm-0")
			a.btrfs("v", "dm-1")
		}, "0:31 btrfs /dev/mapper/x"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			s := nuovaScena(t, "chiavetta")
			c.prepara(s.sis.albero)
			s.montaDischi(nv, c.chiavetta)
			if err := ControllaChiavetta(s.chiavetta, s.dati); !errors.Is(err, ErrDiscoNonIdentificato) {
				t.Fatal(err)
			}
		})
	}
}

func TestChiavettaLimiteLivelli(t *testing.T) {
	for _, livelli := range []int{16, 17} {
		t.Run(fmt.Sprint(livelli), func(t *testing.T) {
			s := nuovaScena(t, "chiavetta")
			sotto := "sdb"
			for i := livelli - 1; i >= 0; i-- {
				nome := fmt.Sprintf("dm-%d", i)
				s.sis.albero.dispositivo("virtual/block/"+nome, fmt.Sprintf("253:%d", i), sotto)
				sotto = nome
			}
			s.montaDischi("259:2 ext4 /dev/nvme0n1p2", "253:0 ext4 /dev/dm-0")
			err := ControllaChiavetta(s.chiavetta, s.dati)
			if livelli == 16 && err != nil || livelli == 17 && !errors.Is(err, ErrDiscoNonIdentificato) {
				t.Fatalf("%d livelli: %v", livelli, err)
			}
		})
	}
}

func TestChiavettaRegola(t *testing.T) {
	const dati = "259:2 ext4 /dev/nvme0n1p2"
	const usb = "8:17 exfat /dev/sdb1"
	for _, c := range []struct{ nome, origine, destinazione, lato, regola string }{
		{"loop", dati, "253:0 ext4 /dev/dm-0", "chiavetta", "loop"},
		{"zram", dati, "253:1 ext4 /dev/dm-1", "chiavetta", "zram"},
		{"sorgente loop", dati, "8:17 ext4 /dev/loop0", "chiavetta", "loop"},
		{"sorgente zram", dati, "8:17 ext4 /dev/zram0", "chiavetta", "zram"},
		{"FUSE", "0:77 fuse.sshfs server", usb, "dati", "FUSE"},
		{"disco dei dati assente", "8:99 ext4 /dev/sdz", usb, "dati", "leggere"},
		{"overlay", dati, "0:77 overlay overlay", "chiavetta", "overlay"},
		{"ciclo", "253:2 ext4 /dev/dm-2", usb, "dati", "ciclo"},
		{"btrfs incompleto", "0:31 btrfs /dev/nvme0n1p2", usb, "dati", "btrfs"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			s := nuovaScena(t, "chiavetta")
			a := s.sis.albero
			a.dispositivo("virtual/block/loop0", "7:0")
			a.dispositivo("virtual/block/zram0", "252:0")
			a.dispositivo("virtual/block/dm-0", "253:0", "loop0")
			a.dispositivo("virtual/block/dm-1", "253:1", "zram0")
			a.dispositivo("virtual/block/dm-2", "253:2", "dm-2")
			a.btrfs("uno", "nvme0n1p2")
			a.scrivi("sys/fs/btrfs/uno/devinfo/1/missing", "1")
			s.montaDischi(c.origine, c.destinazione)
			err := ControllaChiavetta(s.chiavetta, s.dati)
			testo := testoChiavetta(err)
			if !errors.Is(err, ErrDiscoNonIdentificato) || !strings.Contains(testo, c.lato) ||
				!strings.Contains(testo, c.regola) || !strings.Contains(err.Error(), testo) || strings.ContainsAny(testo, "/\n") {
				t.Fatalf("errore %v, testo %q", err, testo)
			}
		})
	}
}

func TestChiavettaSolaLetturaPrimaDeiDischi(t *testing.T) {
	s := nuovaScena(t, "chiavetta")
	s.sis.info = strings.Replace(s.sis.info, " rw,nosuid", " ro,nosuid", 1)
	s.sis.albero.radice = t.TempDir()
	if err := ControllaChiavetta(s.chiavetta, s.dati); !errors.Is(err, ErrChiavettaSolaLettura) {
		t.Fatalf("sola lettura con dischi ignoti: %v", err)
	}
}

func TestChiavettaMemoriaERete(t *testing.T) {
	for _, spec := range []string{"0:50 tmpfs tmpfs", "0:51 cifs //server/backup"} {
		t.Run(strings.Fields(spec)[1], func(t *testing.T) {
			pn := nuovaProvaNotturno(t, adessoStato)
			pn.s.montaDischi("259:2 ext4 /dev/nvme0n1p2", spec)
			e, _, err := pn.n.Giro(context.Background())
			if !errors.Is(err, ErrNonChiavetta) || strings.Contains(err.Error(), "\n") ||
				!strings.Contains(testoChiavetta(err), "qualcos'altro") || e.Errore != testoChiavetta(err) {
				t.Fatalf("errore %v, storico %q", err, e.Errore)
			}
		})
	}
}

func TestChiavettaMotivoDalloStorico(t *testing.T) {
	for _, motivo := range []string{discoIlleggibile.testo(cartellaDati), testoNonChiavetta} {
		st := statoBuono()
		st.Esecuzioni[0].Esito = EsitoFallito
		st.Esecuzioni[0].Errore = motivo
		pp := st.Allarme()
		if len(pp) != 1 || pp[0].Codice != ProblemaBackupFallito || !strings.Contains(pp[0].Testo, motivo) {
			t.Errorf("motivo %q assente dall'allarme: %+v", motivo, pp)
		}
	}
}

func TestChiavettaRifiutataAllaConfermaDellaProva(t *testing.T) {
	pn := nuovaProvaNotturno(t, adessoStato)
	fattoBackup(t, pn, adessoStato)
	var registro strings.Builder
	pn.n.ConRegistro(slog.New(slog.NewTextHandler(&registro, nil)))
	l, err := PrendiLucchetto(pn.p.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	p, fatta, err := pn.n.ProvaAMano(context.Background(), l, func(string) error {
		pn.s.sis.albero.radice = t.TempDir()
		return nil
	})
	if !fatta || p.Riuscita || !errors.Is(err, ErrChiavettaCambiata) || !errors.Is(err, ErrDiscoNonIdentificato) {
		t.Fatalf("prova: %+v %v", p, err)
	}
	if p.Errore != discoIlleggibile.testo(cartellaBackup) {
		t.Errorf("motivo nel registro delle prove: %q", p.Errore)
	}
	if !strings.Contains(registro.String(), "chiavetta=8:17") || !strings.Contains(registro.String(), "dati=259:2") ||
		!strings.Contains(registro.String(), "/sys/dev/block/8:17") {
		t.Errorf("diagnosi nel log: %s", registro.String())
	}
}

func TestChiavettaLogConfermaEVerificaFallite(t *testing.T) {
	pn := nuovaProvaNotturno(t, adessoStato)
	var registro strings.Builder
	pn.n.ConRegistro(slog.New(slog.NewTextHandler(&registro, nil)))
	errVerifica := errors.New("verifica fallita per /percorso/riservato")
	pn.n.verifica = func(context.Context, string, string) (Verificato, error) {
		pn.s.sis.albero.radice = t.TempDir()
		return Verificato{}, errVerifica
	}
	e, fatto, err := pn.n.Giro(context.Background())
	if !fatto || !errors.Is(err, errVerifica) || !errors.Is(err, ErrDiscoNonIdentificato) || e.Errore != discoIlleggibile.testo(cartellaBackup) {
		t.Fatalf("giro: %+v %v", e, err)
	}
	if !strings.Contains(registro.String(), errVerifica.Error()) || !strings.Contains(registro.String(), "/sys/dev/block/8:17") {
		t.Errorf("diagnosi nel log: %s", registro.String())
	}
}

func TestChiavettaConfermaEVerificaFallite(t *testing.T) {
	pn := nuovaProvaNotturno(t, adessoStato)
	l, err := PrendiLucchetto(pn.p.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	var righe strings.Builder
	errVerifica := errors.New("verifica fallita")
	errUscita := errors.New("scrittura fallita")
	g := Giro{Lucchetto: l, DB: pn.p.s.DB, Archivio: pn.p.s.Archivio, Chiavetta: pn.s.chiavetta,
		Verifica: func(context.Context, string, string) (Verificato, error) {
			pn.s.sis.albero.radice = t.TempDir()
			return Verificato{}, errVerifica
		},
		Dire: func(riga string) error {
			righe.WriteString(riga)
			if strings.Contains(riga, "BACKUP NON RIUSCITO") {
				return errUscita
			}
			return nil
		},
	}
	e, err := g.Esegui(context.Background())
	if !errors.Is(err, ErrDiscoNonIdentificato) || !errors.Is(err, errVerifica) || !errors.Is(err, errUscita) ||
		e.Riuscito || e.Risultato.File == "" || !strings.Contains(righe.String(), "L'archivio resta in "+e.Risultato.File) {
		t.Fatalf("errore %v, righe %q", err, righe.String())
	}
}
