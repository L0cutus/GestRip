package main

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// deploy/chiavetta.sh (slice 230, D-303) in una radice finta (CHIAVETTA_RADICE) con comandi finti messi davanti nel PATH: rispondono
// dai file della cartella F e registrano quello che cambierebbe qualcosa. Il montaggio vero, udev e i formati li prova
// TestChiavettaConSystemdVero.
var fintiChiavetta = map[string]string{
	// file system: «UUID FORMATO DISPOSITIVO DISCO RO» per riga.
	"lsblk": `case "$*" in
"-nrpo UUID,FSTYPE,NAME") awk '{print $1,$2,$3}' "$F/dispositivi";;
"-nrspo NAME,TYPE -- "*) awk -v d="$4" '$3==d{print $3,"part"; if ($4!="-") print $4,"disk"}' "$F/dispositivi";;
"-dnro RO -- "*) awk -v d="$4" '$3==d{print $5}' "$F/dispositivi";;
"-dnro MAJ:MIN -- "*) echo "$4" | awk '` + numeroFinto + `{print n($1)}';;
"-o NAME,SIZE,TYPE,FSTYPE,LABEL,UUID,MOUNTPOINT,MODEL") cat "$F/dispositivi";;
*) echo "lsblk: $*" >&2; exit 9;; esac`,
	// montaggi: «PUNTO SORGENTE [FORMATO UUID]» per riga, con la radice finta davanti al punto.
	"findmnt": `[ ! -e "$F/rotto-findmnt" ] || [ "$1" != -rno ] || exit 1
case "$*" in
"-nro SOURCE -T "*|"-nro FSTYPE -T "*|"-nro UUID -T "*) p=$4; while :; do r=$(awk -v p="$p" -v c="$2" '$1==p{r=(c=="SOURCE")?$2:(c=="UUID")?$4:($3?$3:"ext4")} END{print r}' "$F/montaggi"); [ -z "$r" ] || { echo "$r"; exit 0; }
	[ "$p" != "$CHIAVETTA_RADICE" ] && [ "$p" != / ] || exit 1; p=${p%/*}; [ -n "$p" ] || p=/; done;;
"-nro FSTYPE --mountpoint "*) cat "$F/tipo-montato";;
"-nro OPTIONS --mountpoint "*) cat "$F/opzioni-montate";;
"-rno TARGET,MAJ:MIN,SOURCE") awk '` + numeroFinto + `{print $1,($3=="fuseblk")?"0:77":n($2),$2}' "$F/montaggi";;
*) echo "findmnt: $*" >&2; exit 9;; esac`,
	"systemctl": `echo "$*" >>"$F/systemctl.log"; [ ! -e "$F/rotto-$1" ] || exit 1
case $1 in start|restart) cat "$F/monta" >>"$F/montaggi";; esac`,
	"modprobe": `echo "$*" >>"$F/modprobe.log"; for m; do :; done; if grep -qx "$m" "$F/moduli"; then printf '\t%s\n' "$m" >>"$CHIAVETTA_RADICE/proc/filesystems"; else exit 1; fi`,
	"getent":   `[ "$1 $2" = "passwd gestrip" ] && grep '^gestrip:' "$F/passwd"`,
	"runuser":  `echo "$1 $2 $3" >>"$F/runuser.log"; readlink "/proc/$$/cwd" >>"$F/dove.log"; [ ! -e "$F/non-scrive" ] || exit 1; [ "$1 $2 $3" = "-u gestrip --" ] || exit 9; shift 3; "$@" || exit; [ ! -e "$F/sfilata-dopo" ] || sed -i '$d' "$F/montaggi"`,
	"chown":    `echo "$*" >>"$F/chown.log"; readlink "/proc/$$/cwd" >>"$F/dove.log"`,
	"stat": `case "$*" in "-c %d -- .") [ ! -e "$F/sfilata" ] || { echo 2050; exit; }; awk -v p="$CHIAVETTA_RADICE` + chiavettaDellUnità + `" '` + numeroFinto + `$1==p{split(n($2),x,":"); d=x[1]*256+x[2]} END{print d}' "$F/montaggi"
	[ ! -e "$F/sfilata-ora" ] || { p=$CHIAVETTA_RADICE` + chiavettaDellUnità + `; mv "$p" "$p-staccata"; mkdir "$p"; sed -i '$d' "$F/montaggi"; };;
"-c %U:%G:%a -- "*) printf '%s:%s\n' "$(cat "$F/padrone")" "$(command -p stat -c %a -- "$4")";; *) exec /usr/bin/stat "$@";; esac`,
}

// numeroFinto: in awk, il numero di un disco sd come lo dà il kernel (/dev/sdb1 è 8:17).
const numeroFinto = `function n(s) {return "8:" (index("abcdefghijklmnopqrstuvwxyz", substr(s,8,1))-1)*16+substr(s,9)} `

const (
	uuidChiavetta = "1A2B-3C4D"
	unitàMount    = `/etc/systemd/system/media-gestrip\x2dbackup.mount`
	unitàAvvio    = "/etc/systemd/system/gestrip-chiavetta-avvio.service"
	confMacchina  = apparecchio.PercorsoConfigurazione
)

type chiavettaFinta struct {
	radice, f string
	env       []string
}

// nuovaChiavetta: un PC posato, con il sistema su /dev/sda e una chiavetta exFAT su /dev/sdb1 non montata.
func nuovaChiavetta(t *testing.T) chiavettaFinta {
	t.Helper()
	d := t.TempDir()
	c := chiavettaFinta{radice: filepath.Join(d, "radice"), f: filepath.Join(d, "finti")}
	for _, p := range []string{"/media", "/proc", "/boot", "/etc/systemd/system", "/etc/gestrip", "/dev/disk/by-uuid", scambio.CartellaDati} {
		must(t, os.MkdirAll(c.radice+p, 0o755))
	}
	must(t, os.MkdirAll(c.f, 0o755))
	for nome, corpo := range fintiChiavetta {
		must(t, os.WriteFile(filepath.Join(c.f, nome), []byte("#!/bin/bash\n"+corpo+"\n"), 0o755))
	}
	for _, u := range []string{"gestrip.service", "gestrip-notte.service"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "deploy", u))
		must(t, err)
		must(t, os.WriteFile(c.radice+"/etc/systemd/system/"+u, b, 0o644))
	}
	must(t, os.WriteFile(c.radice+confMacchina, []byte("# prova\naggiornamenti_canale = stabile\n"), 0o640))
	must(t, os.WriteFile(c.radice+"/proc/filesystems", []byte("nodev\tproc\n\text4\n"), 0o644))
	c.scrivi(t, "passwd", "gestrip:x:998:997::/nonexistent:/usr/sbin/nologin\n")
	c.scrivi(t, "padrone", "root:root\n")
	c.scrivi(t, "moduli", "exfat\n")
	c.scrivi(t, "montaggi", c.radice+"/ /dev/sda2\n"+c.radice+" /dev/sda2\n")
	c.chiavetta(t, uuidChiavetta, "exfat", "/dev/sdb1", "/dev/sdb", "0")
	c.env = append(os.Environ(), "F="+c.f, "CHIAVETTA_RADICE="+c.radice, "CHIAVETTA_UID=0", "CHIAVETTA_COMANDI="+c.f)
	return c
}

// chiavetta mette nell'elenco il disco del sistema e questa chiavetta, con il suo collegamento in by-uuid, e dice che cosa monterà systemctl.
func (c chiavettaFinta) chiavetta(t *testing.T, id, formato, dispositivo, disco, ro string) {
	t.Helper()
	c.scrivi(t, "dispositivi", "aaaa-bbbb ext4 /dev/sda2 /dev/sda 0\n"+strings.Join([]string{id, formato, dispositivo, disco, ro}, " ")+"\n")
	must(t, os.WriteFile(c.radice+dispositivo, nil, 0o600))
	must(t, os.Symlink("../../"+filepath.Base(dispositivo), c.radice+"/dev/disk/by-uuid/"+id))
	c.scrivi(t, "monta", c.radice+chiavettaDellUnità+" "+dispositivo+"\n")
	c.scrivi(t, "tipo-montato", formato+"\n")
	c.scrivi(t, "opzioni-montate", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=0177,dmask=0077\n")
}

func (c chiavettaFinta) scrivi(t *testing.T, nome, testo string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(c.f, nome), []byte(testo), 0o644))
}

func (c chiavettaFinta) aggiungi(t *testing.T, nome, testo string) {
	t.Helper()
	c.scrivi(t, nome, c.leggi(nome)+testo)
}

// btrfs mette i dati su un btrfs di due dischi, /dev/sdd1 e quello dato; manca è il suo «missing», "" se il file non c'è.
func (c chiavettaFinta) btrfs(t *testing.T, secondo, manca string) {
	t.Helper()
	c.aggiungi(t, "dispositivi", "u1 btrfs /dev/sdd1 /dev/sdd 0\nu1 btrfs /dev/"+secondo+" /dev/"+secondo[:3]+" 0\n")
	c.aggiungi(t, "montaggi", c.radice+scambio.CartellaDati+" /dev/sdd1[/dati] btrfs u1\n")
	b := c.radice + "/sys/fs/btrfs/u1"
	for _, d := range []string{"devices/sdd1", "devices/" + secondo, "devinfo/1", "devinfo/2"} {
		must(t, os.MkdirAll(b+"/"+d, 0o755))
	}
	must(t, os.WriteFile(b+"/devinfo/1/missing", []byte("0\n"), 0o644))
	if manca != "" {
		must(t, os.WriteFile(b+"/devinfo/2/missing", []byte(manca+"\n"), 0o644))
	}
}

func (c chiavettaFinta) leggi(nome string) string {
	b, _ := os.ReadFile(filepath.Join(c.f, nome)) // un registro che non c'è è vuoto
	return string(b)
}

func (c chiavettaFinta) lancia(arg ...string) (string, int) {
	cmd := exec.Command("bash", append([]string{filepath.Join("..", "..", "deploy", "chiavetta.sh")}, arg...)...)
	cmd.Env = c.env
	b, _ := cmd.CombinedOutput() // conta il codice d'uscita
	return string(b), cmd.ProcessState.ExitCode()
}

// inventario: OPS-16
func TestChiavettaPreparata(t *testing.T) {
	for _, x := range []struct{ formato, tipo, opzioni string }{
		{"exfat", "exfat", "nofail,nosuid,nodev,noexec,uid=998,gid=997,fmask=0177,dmask=0077"},
		{"ext4", "ext4", "nofail,nosuid,nodev,noexec"},
	} {
		t.Run(x.formato, func(t *testing.T) {
			c := nuovaChiavetta(t)
			must(t, os.Remove(c.radice+"/dev/disk/by-uuid/"+uuidChiavetta))
			c.chiavetta(t, uuidChiavetta, x.formato, "/dev/sdb1", "/dev/sdb", "0")
			out, codice := c.lancia(uuidChiavetta)
			if codice != 0 {
				t.Fatalf("esce con %d:\n%s", codice, out)
			}
			voluta := []string{"[Unit]", "Description=GestRip: chiavetta dei backup", "Before=gestrip.service gestrip-notte.service",
				"[Mount]", "What=/dev/disk/by-uuid/" + uuidChiavetta, "Where=" + chiavettaDellUnità, "Type=" + x.tipo, "Options=" + x.opzioni,
				"LazyUnmount=yes", "TimeoutSec=30s", "[Install]", `WantedBy=dev-disk-by\x2duuid-1A2B\x2d3C4D.device`}
			if righe := righeUnità(t, c.radice+unitàMount); !slices.Equal(righe, voluta) {
				t.Errorf("unità:\n%q\nvoluta:\n%q", righe, voluta)
			}
			// Il servizio dell'accensione (230b): se la chiavetta c'è mette in coda quel montaggio; il «\» del nome in ExecStart va raddoppiato.
			voluta = []string{"[Unit]", "Description=GestRip: chiavetta dei backup già inserita all'accensione",
				"ConditionPathExists=/dev/disk/by-uuid/" + uuidChiavetta, "Before=gestrip.service gestrip-notte.service", "[Service]", "Type=oneshot",
				`ExecStart=/usr/bin/systemctl start --no-block media-gestrip\\x2dbackup.mount`, "TimeoutStartSec=30s", "[Install]", "WantedBy=multi-user.target"}
			if righe := righeUnità(t, c.radice+unitàAvvio); !slices.Equal(righe, voluta) {
				t.Errorf("servizio dell'accensione:\n%q\nvoluto:\n%q", righe, voluta)
			}
			if s := c.leggi("systemctl.log"); s != "daemon-reload\nreenable "+filepath.Base(unitàMount)+" "+filepath.Base(unitàAvvio)+"\nstart "+filepath.Base(unitàMount)+"\n" {
				t.Errorf("systemctl: %q", s)
			}
			// Solo in ext4 la cartella principale cambia proprietario, e solo lei.
			volutoChown := ""
			if x.formato == "ext4" {
				volutoChown = "998:997 -- .\n"
			}
			if s := c.leggi("chown.log"); s != volutoChown {
				t.Errorf("chown: %q", s)
			}
			if s := c.leggi("runuser.log"); s != "-u gestrip --\n" {
				t.Errorf("runuser: %q", s)
			}
			if resti, _ := os.ReadDir(c.radice + chiavettaDellUnità); len(resti) != 0 {
				t.Errorf("la prova di scrittura ha lasciato %v", resti)
			}
			conf, err := os.ReadFile(c.radice + confMacchina)
			must(t, err)
			if string(conf) != "# prova\naggiornamenti_canale = stabile\n\nbackup_chiavetta = /media/gestrip-backup\n" {
				t.Errorf("apparecchio.conf: %q", conf)
			}
			if fi, err := os.Stat(c.radice + confMacchina); err != nil || fi.Mode().Perm() != 0o640 {
				t.Errorf("apparecchio.conf: i permessi sono cambiati: %v %v", fi.Mode(), err)
			}
			letta, err := apparecchio.Leggi(c.radice + confMacchina)
			if err != nil || letta.ChiavettaBackup != chiavettaDellUnità {
				t.Errorf("GestRip legge %q %v", letta.ChiavettaBackup, err)
			}

			// Rilanciato: niente cambia.
			foto := fotoDellaRadice(t, c.radice)
			if out, codice := c.lancia(uuidChiavetta); codice != 0 || strings.Count(out, "già fatto") != 3 {
				t.Errorf("rilanciato esce con %d:\n%s", codice, out)
			}
			if dopo := fotoDellaRadice(t, c.radice); !maps.Equal(foto, dopo) {
				t.Errorf("rilanciato ha cambiato qualcosa:\n%v\n%v", foto, dopo)
			}
		})
	}
}

// righeUnità: le righe di un'unità, senza commenti e righe vuote.
func righeUnità(t *testing.T, percorso string) []string {
	t.Helper()
	b, err := os.ReadFile(percorso)
	must(t, err)
	return slices.DeleteFunc(strings.Split(string(b), "\n"), func(r string) bool { return r == "" || strings.HasPrefix(r, "#") })
}

// Su un PC preparato con la 230 il rilancio aggiunge il servizio dell'accensione e non tocca il resto. Se poi non riesce dice di togliere solo quello.
func TestChiavettaDellaSlice230(t *testing.T) {
	for _, rotto := range []string{"", "rotto-reenable"} {
		c := nuovaChiavetta(t)
		if out, codice := c.lancia(uuidChiavetta); codice != 0 {
			t.Fatalf("%d\n%s", codice, out)
		}
		voluta := fotoDellaRadice(t, c.radice)
		must(t, os.Remove(c.radice+unitàAvvio))
		if rotto != "" {
			c.scrivi(t, rotto, "")
		}
		out, codice := c.lancia(uuidChiavetta)
		if rotto == "" && (codice != 0 || !strings.Contains(out, unitàMount+": già fatto") || !strings.Contains(out, unitàAvvio+": scritto")) {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
		if rotto != "" {
			if codice != 1 || strings.Contains(out, "disable --now 'media") {
				t.Errorf("esce con %d:\n%s", codice, out)
			}
			contieneTutto(t, "come si toglie", out, unitàMount+" c'era già, uguale", "sudo systemctl disable --now 'gestrip-chiavetta-avvio.service'\n", "sudo rm '"+unitàAvvio+"'\n")
		}
		if dopo := fotoDellaRadice(t, c.radice); !maps.Equal(voluta, dopo) {
			t.Errorf("%q: è cambiato altro:\n%v\n%v", rotto, voluta, dopo)
		}
	}
}

// Una chiavetta nuova al posto di quella di prima: cambiano le due unità, non la configurazione.
func TestChiavettaNuova(t *testing.T) {
	c := nuovaChiavetta(t)
	if out, codice := c.lancia(uuidChiavetta); codice != 0 {
		t.Fatalf("%d\n%s", codice, out)
	}
	c.scrivi(t, "montaggi", c.radice+" /dev/sda2\n")
	c.chiavetta(t, "9999-0000", "exfat", "/dev/sdc1", "/dev/sdc", "0")
	conf := fotoDellaRadice(t, c.radice)[confMacchina]
	if out, codice := c.lancia("9999-0000"); codice != 0 {
		t.Fatalf("%d\n%s", codice, out)
	}
	foto := fotoDellaRadice(t, c.radice)
	if !strings.Contains(foto[unitàMount], "What=/dev/disk/by-uuid/9999-0000\n") || strings.Contains(foto[unitàMount], uuidChiavetta) || foto[confMacchina] != conf {
		t.Errorf("unità %q, configurazione %q", foto[unitàMount], foto[confMacchina])
	}
	if !strings.Contains(foto[unitàAvvio], "ConditionPathExists=/dev/disk/by-uuid/9999-0000\n") || strings.Contains(foto[unitàAvvio], uuidChiavetta) {
		t.Errorf("servizio dell'accensione: %q", foto[unitàAvvio])
	}
}

// Già montata con altre opzioni (a mano, o da un lancio interrotto dopo aver scritto l'unità): si rimonta. Con quelle giuste no.
func TestChiavettaGiaMontata(t *testing.T) {
	c := nuovaChiavetta(t)
	if out, codice := c.lancia(uuidChiavetta); codice != 0 {
		t.Fatalf("%d\n%s", codice, out)
	}
	for _, x := range []struct{ tipo, opzioni, voluto string }{
		{"exfat", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=0177,dmask=0077", "start"},
		{"exfat", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=177,dmask=77,iocharset=utf8", "start"},
		{"exfat", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=99,fmask=0177,dmask=0077", "restart"},
		{"exfat", "rw,nosuid,nodev,relatime,uid=998,gid=997,fmask=0177,dmask=0077", "restart"},
		{"exfat", "ro,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=0177,dmask=0077", "restart"},
		{"exfat", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=0000,dmask=0077", "restart"},
		{"exfat", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=0177", "restart"},
		{"fuseblk", "rw,nosuid,nodev,noexec,relatime,uid=998,gid=997,fmask=0177,dmask=0077", "restart"},
	} {
		c.scrivi(t, "tipo-montato", x.tipo+"\n")
		c.scrivi(t, "opzioni-montate", x.opzioni+"\n")
		c.scrivi(t, "systemctl.log", "")
		if out, codice := c.lancia(uuidChiavetta); codice != 0 || !strings.HasSuffix(c.leggi("systemctl.log"), "\n"+x.voluto+" "+filepath.Base(unitàMount)+"\n") {
			t.Errorf("%+v: esce con %d, systemctl %q:\n%s", x, codice, c.leggi("systemctl.log"), out)
		}
	}
	// Se non si riesce a leggere com'è montata ci si ferma prima di toccarla: un restart la staccherebbe durante un backup.
	c.scrivi(t, "opzioni-montate", "")
	c.scrivi(t, "systemctl.log", "")
	foto := fotoDellaRadice(t, c.radice)
	if out, codice := c.lancia(uuidChiavetta); codice != 1 || !strings.Contains(out, "RIFIUTO: non riesco a leggere come è montata") || c.leggi("systemctl.log") != "" || !maps.Equal(foto, fotoDellaRadice(t, c.radice)) {
		t.Errorf("esce con %d, systemctl %q:\n%s", codice, c.leggi("systemctl.log"), out)
	}
}

// Macchine sane che non vanno rifiutate.
func TestChiavettaAccettate(t *testing.T) {
	for nome, prepara := range map[string]func(*testing.T, chiavettaFinta){
		"btrfs su due dischi": func(t *testing.T, c chiavettaFinta) { c.btrfs(t, "sdc2", "0") },
		"il nome della chiave in un percorso": func(t *testing.T, c chiavettaFinta) {
			must(t, os.WriteFile(c.radice+confMacchina, []byte("# backup_chiavetta = /x\nmodelli_cartella = /opt/backup_chiavetta/modelli\n"), 0o640))
		},
		"fstab con altro": func(t *testing.T, c chiavettaFinta) {
			must(t, os.WriteFile(c.radice+"/etc/fstab", []byte("# x "+chiavettaDellUnità+"\nUUID=x / ext4 defaults 0 1\nUUID=y /media/gestrip-backup2 ext4 nofail 0 0\n"), 0o644))
		},
	} {
		t.Run(nome, func(t *testing.T) {
			c := nuovaChiavetta(t)
			prepara(t, c)
			if out, codice := c.lancia(uuidChiavetta); codice != 0 {
				t.Errorf("esce con %d:\n%s", codice, out)
			}
		})
	}
}

// inventario: OPS-16
// Ogni controllo è prima di ogni scrittura: un rifiuto lascia la macchina com'era.
func TestChiavettaRifiuti(t *testing.T) {
	const punto = chiavettaDellUnità
	aggiungi := func(t *testing.T, p, testo string) {
		t.Helper()
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		must(t, err)
		_, err = f.WriteString(testo)
		must(t, err)
		must(t, f.Close())
	}
	conf := func(testo string) func(*testing.T, chiavettaFinta) {
		return func(t *testing.T, c chiavettaFinta) { aggiungi(t, c.radice+confMacchina, testo) }
	}
	formato := func(f, disco, ro string) func(*testing.T, chiavettaFinta) {
		return func(t *testing.T, c chiavettaFinta) {
			must(t, os.Remove(c.radice+"/dev/disk/by-uuid/"+uuidChiavetta))
			c.chiavetta(t, uuidChiavetta, f, "/dev/sdb1", disco, ro)
		}
	}
	btrfs := func(secondo, manca string) func(*testing.T, chiavettaFinta) {
		return func(t *testing.T, c chiavettaFinta) { c.btrfs(t, secondo, manca) }
	}
	for _, x := range []struct {
		nome, dice string
		prepara    func(*testing.T, chiavettaFinta)
	}{
		{"nessun utente", "manca l'utente gestrip", func(t *testing.T, c chiavettaFinta) { c.scrivi(t, "passwd", "") }},
		{"unità senza la chiavetta", "è di una versione vecchia", func(t *testing.T, c chiavettaFinta) {
			must(t, os.WriteFile(c.radice+"/etc/systemd/system/gestrip.service", []byte("[Service]\nReadWritePaths=/var/lib/gestrip\n"), 0o644))
		}},
		{"unità con un altro percorso", "è di una versione vecchia", func(t *testing.T, c chiavettaFinta) {
			must(t, os.WriteFile(c.radice+"/etc/systemd/system/gestrip-notte.service", []byte("[Service]\nReadWritePaths=/var/lib/gestrip -/media/gestrip-backup2\n"), 0o644))
		}},
		{"senza configurazione", "manca o non è un file normale", func(t *testing.T, c chiavettaFinta) { must(t, os.Remove(c.radice+confMacchina)) }},
		{"fstab", "/etc/fstab monta già qualcosa", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.radice+"/etc/fstab", "UUID=x "+punto+" exfat nofail 0 0\n")
		}},
		{"unità mascherata", "forse un'unità mascherata", func(t *testing.T, c chiavettaFinta) { must(t, os.Symlink("/dev/null", c.radice+unitàMount)) }},
		{"servizio mascherato", "forse un'unità mascherata", func(t *testing.T, c chiavettaFinta) { must(t, os.Symlink("/dev/null", c.radice+unitàAvvio)) }},
		{"servizio di un altro", unitàAvvio + " non l'ho scritta io", func(t *testing.T, c chiavettaFinta) {
			must(t, os.WriteFile(c.radice+unitàAvvio, []byte("[Service]\nExecStart=/bin/true\n"), 0o644))
		}},
		{"altro percorso nella configurazione", "GestRip può scrivere solo in", conf("backup_chiavetta = /media/altra\n")},
		{"riga vuota nella configurazione", "GestRip può scrivere solo in", conf("backup_chiavetta =\n")},
		{"riga doppia nella configurazione", "GestRip può scrivere solo in", conf("backup_chiavetta=" + punto + "\n backup_chiavetta = " + punto + "\n")},
		{"chiavetta assente", "la chiavetta è inserita?", func(t *testing.T, c chiavettaFinta) {
			c.scrivi(t, "dispositivi", "aaaa-bbbb ext4 /dev/sda2 /dev/sda 0\n")
		}},
		{"due con lo stesso UUID", "ci sono più file system", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.f+"/dispositivi", uuidChiavetta+" exfat /dev/sdc1 /dev/sdc 0\n")
		}},
		{"FAT32", "Io non formatto", formato("vfat", "/dev/sdb", "0")},
		{"by-uuid di un altro", "non porta a /dev/sdb1", func(t *testing.T, c chiavettaFinta) {
			must(t, os.Remove(c.radice+"/dev/disk/by-uuid/"+uuidChiavetta))
			must(t, os.Symlink("../../sda2", c.radice+"/dev/disk/by-uuid/"+uuidChiavetta))
		}},
		{"disco sconosciuto", "non riesco a capire su quale disco sta /dev/sdb1", formato("exfat", "-", "0")},
		{"disco del sistema", "sullo stesso disco di /:", formato("exfat", "/dev/sda", "0")},
		{"disco dei dati", "sullo stesso disco di /var/lib/gestrip", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.f+"/dispositivi", "cccc ext4 /dev/sdb2 /dev/sdb 0\n")
			aggiungi(t, c.f+"/montaggi", c.radice+scambio.CartellaDati+" /dev/sdb2\n")
		}},
		{"disco dei dati sconosciuto", "non riesco a capire su quale disco sta /var/lib/gestrip", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.f+"/montaggi", c.radice+scambio.CartellaDati+" tank/dati\n")
		}},
		{"secondo disco di un btrfs", "sullo stesso disco di /var/lib/gestrip", btrfs("sdb2", "0")},
		{"btrfs senza un disco", "non riesco a capire su quale disco sta /var/lib/gestrip", btrfs("sdc2", "1")},
		{"btrfs con un disco che non si legge", "non riesco a capire su quale disco sta /var/lib/gestrip", btrfs("sdc2", "")},
		{"montata altrove con ntfs-3g", "è già montata in", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.f+"/montaggi", "/media/utente/X /dev/sdb1 fuseblk\n")
		}},
		{"fstab scritto in un altro modo", "/etc/fstab monta già qualcosa", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.radice+"/etc/fstab", "UUID=x /media//./gestrip-backup exfat nofail 0 0\n")
		}},
		{"montaggi illeggibili", "non riesco a leggere che cosa è montato", func(t *testing.T, c chiavettaFinta) { c.scrivi(t, "rotto-findmnt", "") }},
		{"unità di un altro", "non l'ho scritta io", func(t *testing.T, c chiavettaFinta) {
			must(t, os.WriteFile(c.radice+unitàMount, []byte("[Mount]\nWhat=/dev/x\n"), 0o644))
		}},
		{"spazio unicode nella configurazione", "GestRip può scrivere solo in", conf("\u00a0backup_chiavetta = /media/altra\n")},
		{"configurazione troppo lunga", "è troppo lungo", conf("#" + strings.Repeat("x", 16320) + "\n")},
		{"fstab con la barra", "/etc/fstab monta già qualcosa", func(t *testing.T, c chiavettaFinta) {
			aggiungi(t, c.radice+"/etc/fstab", "UUID=x "+punto+"/ exfat nofail 0 0\n")
		}},
		{"un altro lancio", "sta già lavorando", func(t *testing.T, c chiavettaFinta) {
			f, err := os.Open(c.radice + "/etc/systemd/system")
			must(t, err)
			t.Cleanup(func() { _ = f.Close() }) // in sola lettura
			must(t, syscall.Flock(int(f.Fd()), syscall.LOCK_EX))
		}},
		{"sola lettura", "è in sola lettura", formato("exfat", "/dev/sdb", "1")},
		{"kernel senza exFAT", "non ha il driver «exfat»", func(t *testing.T, c chiavettaFinta) { c.scrivi(t, "moduli", "") }},
		{"NTFS", "Serve exFAT", formato("ntfs", "/dev/sdb", "0")},
		{"montata altrove", "è già montata in", func(t *testing.T, c chiavettaFinta) { aggiungi(t, c.f+"/montaggi", "/media/utente/X /dev/sdb1\n") }},
		{"un'altra al suo posto", "è già montato /dev/sdz1", func(t *testing.T, c chiavettaFinta) { aggiungi(t, c.f+"/montaggi", c.radice+punto+" /dev/sdz1\n") }},
		{"montata a mano lì", "ma non da GestRip", func(t *testing.T, c chiavettaFinta) { aggiungi(t, c.f+"/montaggi", c.radice+punto+" /dev/sdb1\n") }},
		{"punto di gestrip", "atteso root:root:755", func(t *testing.T, c chiavettaFinta) {
			must(t, os.Mkdir(c.radice+punto, 0o755))
			c.scrivi(t, "padrone", "gestrip:gestrip\n")
		}},
		{"punto scrivibile da tutti", "atteso root:root:755", func(t *testing.T, c chiavettaFinta) {
			must(t, os.Mkdir(c.radice+punto, 0o755))
			must(t, os.Chmod(c.radice+punto, 0o777))
		}},
		{"punto non vuoto", "non è vuota", func(t *testing.T, c chiavettaFinta) {
			must(t, os.Mkdir(c.radice+punto, 0o755))
			must(t, os.WriteFile(c.radice+punto+"/x", nil, 0o644))
		}},
		{"punto collegamento", "è un collegamento simbolico", func(t *testing.T, c chiavettaFinta) { must(t, os.Symlink("/tmp", c.radice+punto)) }},
	} {
		t.Run(x.nome, func(t *testing.T) {
			c := nuovaChiavetta(t)
			x.prepara(t, c)
			foto := fotoDellaRadice(t, c.radice)
			out, codice := c.lancia(uuidChiavetta)
			if codice != 1 || !strings.Contains(out, "RIFIUTO: ") || !strings.Contains(out, x.dice) || !strings.Contains(out, "non ho cambiato niente") {
				t.Errorf("esce con %d, voluto un rifiuto con «%s»:\n%s", codice, x.dice, out)
			}
			dopo := fotoDellaRadice(t, c.radice)
			delete(foto, "/proc/filesystems") // un modulo caricato non è una modifica
			delete(dopo, "/proc/filesystems")
			if !maps.Equal(foto, dopo) {
				t.Errorf("un rifiuto ha cambiato qualcosa:\n%v\n%v", foto, dopo)
			}
			if s := c.leggi("systemctl.log") + c.leggi("chown.log") + c.leggi("runuser.log"); s != "" {
				t.Errorf("un rifiuto ha lanciato %q", s)
			}
		})
	}
}

// Dopo la prima scrittura un guasto dice che cosa resta e come si toglie; la configurazione non cambia.
func TestChiavettaNonRiuscita(t *testing.T) {
	for _, x := range []struct{ nome, rotto, dice string }{
		{"daemon-reload", "rotto-daemon-reload", "systemd non rilegge le unità"},
		{"abilitazione", "rotto-reenable", "le unità non si abilitano"},
		{"montaggio", "rotto-start", "non si monta"},
		{"scrittura", "non-scrive", "non riesce a scrivere sulla chiavetta"},
		{"sfilata prima della prova", "sfilata", "è stata tolta?"},
		{"sfilata dopo la prova", "sfilata-dopo", "è stata tolta?"},
	} {
		t.Run(x.nome, func(t *testing.T) {
			c := nuovaChiavetta(t)
			c.scrivi(t, x.rotto, "")
			prima := fotoDellaRadice(t, c.radice)[confMacchina]
			out, codice := c.lancia(uuidChiavetta)
			if codice != 1 || !strings.Contains(out, "NON RIUSCITO: ") || !strings.Contains(out, x.dice) || strings.Contains(out, "RIFIUTO") {
				t.Fatalf("esce con %d:\n%s", codice, out)
			}
			contieneTutto(t, "come si toglie", out, `sudo systemctl disable --now 'media-gestrip\x2dbackup.mount' 'gestrip-chiavetta-avvio.service'`,
				`sudo rm '`+unitàMount+`' '`+unitàAvvio+`'`, "sudo systemctl daemon-reload", confMacchina+" non è cambiato")
			if dopo := fotoDellaRadice(t, c.radice); dopo[confMacchina] != prima {
				t.Errorf("configurazione cambiata: %q", dopo[confMacchina])
			}
			// Tolto il guasto, lo stesso comando finisce il lavoro.
			must(t, os.Remove(filepath.Join(c.f, x.rotto)))
			if out, codice := c.lancia(uuidChiavetta); codice != 0 {
				t.Errorf("rilanciato esce con %d:\n%s", codice, out)
			}
		})
	}
	// Sfilata in mezzo, con ext4: il proprietario non cambia sul disco interno.
	t.Run("ext4 sfilata", func(t *testing.T) {
		c := nuovaChiavetta(t)
		must(t, os.Remove(c.radice+"/dev/disk/by-uuid/"+uuidChiavetta))
		c.chiavetta(t, uuidChiavetta, "ext4", "/dev/sdb1", "/dev/sdb", "0")
		c.scrivi(t, "sfilata", "")
		if out, codice := c.lancia(uuidChiavetta); codice != 1 || c.leggi("chown.log")+c.leggi("runuser.log") != "" {
			t.Errorf("esce con %d, chown %q:\n%s", codice, c.leggi("chown.log"), out)
		}
	})
	// Sfilata subito dopo il controllo: chown e prova restano nella cartella staccata, quella nuova del disco interno non si tocca.
	t.Run("ext4 sfilata dopo il controllo", func(t *testing.T) {
		c := nuovaChiavetta(t)
		must(t, os.Remove(c.radice+"/dev/disk/by-uuid/"+uuidChiavetta))
		c.chiavetta(t, uuidChiavetta, "ext4", "/dev/sdb1", "/dev/sdb", "0")
		c.scrivi(t, "sfilata-ora", "")
		out, codice := c.lancia(uuidChiavetta)
		staccata, err := filepath.EvalSymlinks(c.radice + chiavettaDellUnità + "-staccata")
		must(t, err)
		if codice != 1 || !strings.Contains(out, "è stata tolta?") || c.leggi("dove.log") != staccata+"\n"+staccata+"\n" || c.leggi("chown.log") != "998:997 -- .\n" {
			t.Errorf("esce con %d, ha lavorato in %q:\n%s", codice, c.leggi("dove.log"), out)
		}
		if fi, err := os.Stat(c.radice + chiavettaDellUnità); err != nil || fi.Mode().Perm() != 0o755 {
			t.Errorf("la cartella del disco interno è cambiata: %v %v", fi, err)
		}
	})
	// Rilanciato su un'unità che c'era già: non dice di toglierla.
	t.Run("unità di prima", func(t *testing.T) {
		c := nuovaChiavetta(t)
		if out, codice := c.lancia(uuidChiavetta); codice != 0 {
			t.Fatalf("%d\n%s", codice, out)
		}
		c.scrivi(t, "rotto-daemon-reload", "")
		if out, codice := c.lancia(uuidChiavetta); codice != 1 || strings.Count(out, "c'era già, uguale") != 2 || strings.Contains(out, "sudo rm") {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
	})
	// L'unità non si scrive: il messaggio non dice di toglierla. Con una chiavetta di prima dice come tornarci.
	t.Run("unità non scritta", func(t *testing.T) {
		c := nuovaChiavetta(t)
		must(t, os.WriteFile(filepath.Join(c.f, "mv"), []byte("#!/bin/bash\nexit 1\n"), 0o755))
		out, codice := c.lancia(uuidChiavetta)
		if codice != 1 || !strings.Contains(out, "NON RIUSCITO: non riesco a scrivere") || strings.Count(out, "non è cambiato") != 3 || strings.Contains(out, "sudo rm") {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
	})
	// Le due unità puntano a chiavette diverse (un cambio interrotto fra le due scritture). Tornando alla prima, se il montaggio non si scrive, il
	// servizio che c'era già non va tolto.
	t.Run("cambio interrotto", func(t *testing.T) {
		c := nuovaChiavetta(t)
		if out, codice := c.lancia(uuidChiavetta); codice != 0 {
			t.Fatalf("%d\n%s", codice, out)
		}
		voluta := fotoDellaRadice(t, c.radice)
		must(t, os.WriteFile(c.radice+unitàMount, []byte(strings.ReplaceAll(strings.Join(append([]string{"# Scritto da deploy/chiavetta.sh (GestRip)"}, righeUnità(t, c.radice+unitàMount)...), "\n"), uuidChiavetta, "9999-0000")), 0o644))
		mv := filepath.Join(c.f, "mv")
		must(t, os.WriteFile(mv, []byte("#!/bin/bash\nexit 1\n"), 0o755))
		out, codice := c.lancia(uuidChiavetta)
		if codice != 1 || !strings.Contains(out, unitàAvvio+" c'era già, uguale") || !strings.Contains(out, unitàMount+" non è cambiato") || strings.Contains(out, "sudo rm") {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
		must(t, os.Remove(mv))
		// Un confronto che non riesce non è un «diverso»: si rifiuta prima di scrivere.
		cmp, prima := filepath.Join(c.f, "cmp"), fotoDellaRadice(t, c.radice)
		must(t, os.WriteFile(cmp, []byte("#!/bin/bash\nexit 2\n"), 0o755))
		if out, codice := c.lancia(uuidChiavetta); codice != 1 || !strings.Contains(out, "RIFIUTO: non riesco a leggere") || !maps.Equal(prima, fotoDellaRadice(t, c.radice)) {
			t.Errorf("confronto rotto: esce con %d:\n%s", codice, out)
		}
		must(t, os.Remove(cmp))
		if out, codice := c.lancia(uuidChiavetta); codice != 0 || !maps.Equal(voluta, fotoDellaRadice(t, c.radice)) {
			t.Errorf("rilanciato esce con %d, o le unità non tornano uguali:\n%s", codice, out)
		}
	})
	// Scritto il montaggio, il servizio no: si toglie solo il primo, e il rilancio finisce il lavoro.
	t.Run("servizio non scritto", func(t *testing.T) {
		c := nuovaChiavetta(t)
		mv := filepath.Join(c.f, "mv")
		must(t, os.WriteFile(mv, []byte("#!/bin/bash\ncase \"$*\" in *avvio.service*) exit 1;; esac\nexec /usr/bin/mv \"$@\"\n"), 0o755))
		out, codice := c.lancia(uuidChiavetta)
		if codice != 1 || !strings.Contains(out, "sudo rm '"+unitàMount+"'\n") || !strings.Contains(out, unitàAvvio+" non è cambiato") || c.leggi("systemctl.log") != "" {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
		must(t, os.Remove(mv))
		if out, codice := c.lancia(uuidChiavetta); codice != 0 {
			t.Errorf("rilanciato esce con %d:\n%s", codice, out)
		}
	})
	t.Run("nuova che non si monta", func(t *testing.T) {
		c := nuovaChiavetta(t)
		if out, codice := c.lancia(uuidChiavetta); codice != 0 {
			t.Fatalf("%d\n%s", codice, out)
		}
		c.scrivi(t, "montaggi", c.radice+" /dev/sda2\n")
		c.chiavetta(t, "9999-0000", "exfat", "/dev/sdc1", "/dev/sdc", "0")
		c.scrivi(t, "rotto-start", "")
		if out, codice := c.lancia("9999-0000"); codice != 1 || !strings.Contains(out, "chiavetta di prima: sudo ") || !strings.Contains(out, "chiavetta.sh "+uuidChiavetta+"\n") {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
	})
	t.Run("montato un altro", func(t *testing.T) {
		c := nuovaChiavetta(t)
		c.scrivi(t, "monta", c.radice+chiavettaDellUnità+" /dev/sdz1\n")
		if out, codice := c.lancia(uuidChiavetta); codice != 1 || !strings.Contains(out, "risulta montato «/dev/sdz1»") {
			t.Errorf("esce con %d:\n%s", codice, out)
		}
	})
}

// La riga si aggiunge con una rinomina: se la copia o la rinomina falliscono resta il file vecchio intero, e nessun resto.
func TestChiavettaConfigurazioneAMeta(t *testing.T) {
	for _, comando := range []string{"cp", "sync", "mv"} {
		t.Run(comando, func(t *testing.T) {
			c := nuovaChiavetta(t)
			// Il comando finto fallisce solo sul file nuovo della configurazione.
			must(t, os.WriteFile(filepath.Join(c.f, comando), []byte(fmt.Sprintf("#!/bin/bash\ncase \"$*\" in *apparecchio.conf.chiavetta-*) exit 1;; esac\nexec /usr/bin/%s \"$@\"\n", comando)), 0o755))
			prima := fotoDellaRadice(t, c.radice)[confMacchina]
			out, codice := c.lancia(uuidChiavetta)
			dopo := fotoDellaRadice(t, c.radice)
			if codice != 1 || !strings.Contains(out, "non riesco ad aggiungere la riga") || dopo[confMacchina] != prima {
				t.Errorf("esce con %d, configurazione %q:\n%s", codice, dopo[confMacchina], out)
			}
			for p := range dopo {
				if strings.Contains(p, ".chiavetta-") {
					t.Errorf("resta %s", p)
				}
			}
		})
	}
	t.Run("senza a capo in fondo", func(t *testing.T) {
		c := nuovaChiavetta(t)
		must(t, os.WriteFile(c.radice+confMacchina, []byte("aggiornamenti_canale = beta"), 0o644))
		out, codice := c.lancia(uuidChiavetta)
		if s := fotoDellaRadice(t, c.radice)[confMacchina]; codice != 0 || !strings.HasSuffix(s, " aggiornamenti_canale = beta\nbackup_chiavetta = /media/gestrip-backup\n") {
			t.Errorf("esce con %d, configurazione %q:\n%s", codice, s, out)
		}
	})
}

// Senza argomenti solo l'elenco; un uso sbagliato esce con 2; senza root si rifiuta.
func TestChiavettaUso(t *testing.T) {
	c := nuovaChiavetta(t)
	must(t, os.WriteFile(c.radice+confMacchina+".chiavetta-ABCDEF", nil, 0o600)) // di un altro lancio: non si tocca
	foto := fotoDellaRadice(t, c.radice)
	if out, codice := c.lancia(); codice != 0 || !strings.Contains(out, uuidChiavetta+" exfat /dev/sdb1") {
		t.Errorf("elenco: %d\n%s", codice, out)
	}
	for _, arg := range [][]string{{"-x"}, {""}, {uuidChiavetta, "altro"}} {
		if out, codice := c.lancia(arg...); codice != 2 || !strings.Contains(out, "uso: ") {
			t.Errorf("%q: %d\n%s", arg, codice, out)
		}
	}
	for _, id := range []string{"LABEL=BACKUP", "../sda2", "a b", "x\nType=ext4"} {
		if out, codice := c.lancia(id); codice != 1 || !strings.Contains(out, "non è un UUID") {
			t.Errorf("%q: %d\n%s", id, codice, out)
		}
	}
	c.env = append(c.env, "CHIAVETTA_UID=1000")
	if out, codice := c.lancia(uuidChiavetta); codice != 1 || !strings.Contains(out, "va lanciato da root") {
		t.Errorf("senza root: %d\n%s", codice, out)
	}
	if dopo := fotoDellaRadice(t, c.radice); !maps.Equal(foto, dopo) {
		t.Errorf("è cambiato qualcosa:\n%v\n%v", foto, dopo)
	}
}

// Lo script usa i percorsi del codice e delle unità, e non contiene comandi che formattano o cancellano sulla chiavetta.
func TestChiavettaConLeCostanti(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "chiavetta.sh"))
	must(t, err)
	for _, riga := range []string{"PUNTO=" + chiavettaDellUnità, "CONF=" + apparecchio.PercorsoConfigurazione, "DATI=" + scambio.CartellaDati,
		"UTENTE=" + utenteDelServizio, "CHIAVE=backup_chiavetta"} {
		if strings.Count("\n"+string(b), "\n"+riga+"\n") != 1 {
			t.Errorf("manca la riga %q", riga)
		}
	}
	if m := regexp.MustCompile(`(?m)^[^#\n]*\b(mkfs|wipefs|parted|sfdisk|fdisk|dd|tune2fs|rm -r\w*|chown -R|chmod -R)\b.*$`).FindString(string(b)); m != "" {
		t.Errorf("riga vietata: %q", m)
	}
	if fi, err := os.Stat(filepath.Join("..", "..", "deploy", "chiavetta.sh")); err != nil || fi.Mode()&fs.ModePerm&0o111 == 0 {
		t.Errorf("chiavetta.sh non è eseguibile: %v", err)
	}
}
