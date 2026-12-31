package main

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/scambio"
)

// La prova vera della chiavetta dei backup (slice 230, D-303): posa.sh, chiavetta.sh e il backup, con systemd e udev veri e un disco SCSI
// finto (scsi_debug: il programma rifiuta apposta i dischi loop) che si toglie e si rimette. Gira in CI (passo a sé), su una macchina usa
// e getta. Il backup si lancia dentro lo spazio dei montaggi di gestrip.service e con il suo utente: vede quello che vede il servizio.

const (
	accensioneProvaChiavetta = "GESTRIP_PROVA_CHIAVETTA"
	nomeMount                = `media-gestrip\x2dbackup.mount`
	targetSpegni             = "gestrip-prova-spegni.target"
	targetAccendi            = "gestrip-prova-accendi.target"
	aggiuntaMount            = unitàMount + ".d"
	aggiuntaNotte            = "/etc/systemd/system/gestrip-notte.service.d"
	mountAppeso              = "/usr/sbin/mount.appeso"
	diarioOrdine             = scambio.CartellaDati + "/prova-ordine.txt"
)

type provaChiavetta struct {
	*provaProcedura
	script, disco string // disco: il nome del momento, per esempio sdb
}

// discoFinto è il disco di scsi_debug, "" se non c'è.
func discoFinto(t *testing.T) string {
	t.Helper()
	b, err := exec.Command("lsblk", "-dnro", "NAME,MODEL").Output()
	must(t, err)
	for _, r := range strings.Split(string(b), "\n") {
		if nome, modello, _ := strings.Cut(r, " "); strings.Contains(modello, "scsi_debug") {
			return nome
		}
	}
	return ""
}

// agganci: i collegamenti alle due unità della chiavetta nelle cartelle .wants.
func agganci(t *testing.T) string {
	t.Helper()
	return comandoDaRoot(t, "find", "/etc/systemd/system", "-type", "l", "(", "-name", strings.ReplaceAll(nomeMount, `\`, `\\`), "-o", "-name", filepath.Base(unitàAvvio), ")")
}

// togli stacca il disco come se qualcuno sfilasse la chiavetta: nessuno smontaggio prima.
func (c *provaChiavetta) togli(t *testing.T) {
	t.Helper()
	c.riesce(t, "", "echo 1 >/sys/block/"+c.disco+"/device/delete")
	aspettaChe(t, "il disco finto c'è ancora", 20*time.Second, func() bool { return discoFinto(t) == "" })
}

// rimetti rimette lo stesso disco, con quello che c'era sopra.
func (c *provaChiavetta) rimetti(t *testing.T) {
	t.Helper()
	c.riesce(t, "", `for h in /sys/bus/pseudo/devices/adapter*/host*; do echo "- - -" >"/sys/class/scsi_host/${h##*/}/scan"; done`)
	aspettaChe(t, "il disco finto non torna", 20*time.Second, func() bool { c.disco = discoFinto(t); return c.disco != "" })
	comandoDaRoot(t, "udevadm", "settle")
}

func (c *provaChiavetta) montata(t *testing.T) bool {
	t.Helper()
	return mostra(t, nomeMount, "ActiveState") == "active"
}

// nelServizio lancia un comando con l'utente di GestRip dentro lo spazio dei montaggi di gestrip.service.
func (c *provaChiavetta) nelServizio(t *testing.T, comando string) rispostaRoot {
	t.Helper()
	return c.esegui(t, "", "nsenter -t "+mostra(t, scambio.NomeServizio, "MainPID")+" -m -- setpriv --reuid="+utenteDelServizio+" --regid="+utenteDelServizio+
		" --clear-groups -- "+comando)[0]
}

func (c *provaChiavetta) backup(t *testing.T, quando string) {
	t.Helper()
	time.Sleep(1100 * time.Millisecond) // il nome dell'archivio ha i secondi
	r := c.nelServizio(t, scambio.Programma+" backup -chiavetta "+chiavettaDellUnità)
	if r.codice != 0 || !strings.Contains(r.uscita, "archivi sulla chiavetta: ") || !strings.Contains(r.uscita, "backup riuscito") {
		t.Fatalf("backup, %s: esce con %d:\n%s", quando, r.codice, r.uscita)
	}
}

func (c *provaChiavetta) riavvia(t *testing.T) {
	t.Helper()
	comandoDaRoot(t, "systemctl", "restart", scambio.NomeServizio)
	c.risponde(t)
}

func (c *provaChiavetta) risponde(t *testing.T) {
	t.Helper()
	aspettaChe(t, "GestRip non risponde «ok»", time.Minute, func() bool {
		b, err := exec.Command("curl", "-s", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && strings.TrimSpace(string(b)) == "ok"
	})
}

// senzaChiavetta: smontata, il backup si rifiuta e nella cartella vuota del disco interno GestRip non riesce a scrivere niente.
func (c *provaChiavetta) senzaChiavetta(t *testing.T) {
	t.Helper()
	aspettaChe(t, "la chiavetta tolta risulta ancora montata", 45*time.Second, func() bool { return !c.montata(t) })
	if r := c.nelServizio(t, scambio.Programma+" backup -chiavetta "+chiavettaDellUnità); r.codice == 0 || !strings.Contains(r.uscita, "è montata?") {
		t.Fatalf("senza chiavetta il backup esce con %d:\n%s", r.codice, r.uscita)
	}
	// Se all'avvio del servizio la chiavetta c'era, la cartella sotto resta in sola lettura; se mancava la ferma solo il proprietario.
	if r := c.nelServizio(t, "touch "+chiavettaDellUnità+"/x"); r.codice == 0 || !strings.Contains(r.uscita, "Permission denied") && !strings.Contains(r.uscita, "Read-only file system") {
		t.Errorf("senza chiavetta GestRip può scrivere sul disco interno: %+v", r)
	}
	if s := comandoDaRoot(t, "stat", "-c", "%U:%G:%a", chiavettaDellUnità) + comandoDaRoot(t, "ls", "-A", chiavettaDellUnità); s != "root:root:755\n" {
		t.Errorf("la cartella senza chiavetta: %q", s)
	}
}

func TestChiavettaConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaChiavetta) != "1" {
		t.Skipf("prova vera con sudo, systemd e un disco finto, solo in CI; si accende con %s=1", accensioneProvaChiavetta)
	}
	c := &provaChiavetta{provaProcedura: &provaProcedura{segno: rand.Text()}}
	if _, err := os.Lstat("/sys/module/scsi_debug"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("scsi_debug è già caricato (%v): la prova non lo tocca", err)
	}
	if _, err := os.Lstat(chiavettaDellUnità); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s c'è già (%v): la prova non lo tocca", chiavettaDellUnità, err)
	}
	t.Cleanup(func() { // dopo la pulizia della macchina
		// Solo rmdir: una cancellazione ricorsiva, se lo smontaggio è fallito, andrebbe sulla chiavetta.
		_, _ = lanciaDaRoot("rmdir", "--", chiavettaDellUnità)
		if _, err := os.Lstat(chiavettaDellUnità); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("pulizia: resta %s (%v)", chiavettaDellUnità, err)
		}
		if s := agganci(t); s != "" {
			t.Errorf("pulizia: restano gli agganci %q", s)
		}
		if _, err := os.Lstat("/sys/module/scsi_debug"); errors.Is(err, fs.ErrNotExist) {
			return // il disco può mancare e il modulo restare: conta il modulo
		}
		aspettaChe(t, "scsi_debug non si scarica", 30*time.Second, func() bool { _, err := lanciaDaRoot("modprobe", "-r", "scsi_debug"); return err == nil })
	})
	c.macchinaPosata(t, []string{nomeMount, filepath.Base(unitàAvvio), targetSpegni, targetAccendi}, []string{aggiuntaMount, aggiuntaNotte, mountAppeso})
	var err error
	c.script, err = filepath.Abs(filepath.Join("..", "..", "deploy", "chiavetta.sh"))
	must(t, err)
	t.Cleanup(func() { // gira prima della pulizia della macchina, che toglie le cartelle: lì non deve esserci più niente di montato
		_, _ = lanciaDaRoot("systemctl", "stop", "gestrip-prova-aperto.service")
		_, _ = lanciaDaRoot("systemctl", "stop", nomeMount)
		if _, err := lanciaDaRoot("mountpoint", "-q", chiavettaDellUnità); err == nil {
			t.Error("pulizia: la chiavetta è ancora montata, la stacco")
			_, _ = lanciaDaRoot("umount", "-l", chiavettaDellUnità)
		}
	})
	c.negozio(t)
	// Leggibile solo dal gruppo, come può averla fatta un tecnico: proprietario e permessi devono restare questi.
	comandoDaRoot(t, "chown", "root:"+utenteDelServizio, confMacchina)
	comandoDaRoot(t, "chmod", "0640", confMacchina)

	// Senza la cartella e senza chiavetta GestRip parte.
	comandoDaRoot(t, "systemctl", "start", scambio.NomeServizio)
	c.risponde(t)
	comandoDaRoot(t, "modprobe", "scsi_debug", "dev_size_mb=256")
	aspettaChe(t, "il disco finto non c'è", 20*time.Second, func() bool { c.disco = discoFinto(t); return c.disco != "" })

	for _, x := range []struct {
		formato string
		mkfs    []string
	}{
		{"exfat", []string{"mkfs.exfat"}}, {"ext4", []string{"mkfs.ext4", "-q", "-F"}},
	} {
		if !t.Run(x.formato, func(t *testing.T) { c.formato(t, x.formato, x.mkfs) }) {
			return
		}
	}
	if !t.Run("spegnimento durante una scrittura", c.ordineDiFermata) {
		return
	}
	t.Run("montaggio che non finisce", c.montaggioAppeso)
}

func (c *provaChiavetta) formato(t *testing.T, formato string, mkfs []string) {
	// La chiavetta la prepara il tecnico: lo script non formatta. È nuova, e il montaggio di quella di prima non la prende.
	comandoDaRoot(t, append(mkfs, "/dev/"+c.disco)...)
	c.togli(t)
	c.rimetti(t)
	id := strings.TrimSpace(comandoDaRoot(t, "blkid", "-o", "value", "-s", "UUID", "/dev/"+c.disco))
	time.Sleep(2 * time.Second)
	if c.montata(t) {
		t.Fatal("una chiavetta nuova è diventata da sola quella dei backup")
	}
	contieneTutto(t, "elenco", c.riesce(t, "", "bash '"+c.script+"'")[0].uscita, id)
	uscita := c.riesce(t, "", "bash '"+c.script+"' "+id)[0].uscita
	contieneTutto(t, "chiavetta.sh", uscita, "GestRip ci può scrivere", "in "+chiavettaDellUnità)
	contieneTutto(t, "configurazione", comandoDaRoot(t, "cat", "/etc/gestrip/apparecchio.conf"), "\nbackup_chiavetta = "+chiavettaDellUnità+"\n")
	if s := comandoDaRoot(t, "stat", "-c", "%U:%G:%a", confMacchina); s != "root:"+utenteDelServizio+":640\n" {
		t.Errorf("proprietario e permessi della configurazione: %q", s)
	}
	voluti := []string{"/etc/systemd/system/multi-user.target.wants/" + filepath.Base(unitàAvvio),
		"/etc/systemd/system/" + strings.TrimSpace(comandoDaRoot(t, "systemd-escape", "-p", "--suffix=device", "/dev/disk/by-uuid/"+id)) + ".wants/" + nomeMount}
	if s := strings.Fields(agganci(t)); !slices.Equal(slices.Sorted(slices.Values(s)), slices.Sorted(slices.Values(voluti))) {
		t.Errorf("agganci: %q, voluti %q", s, voluti)
	}
	// Con le opzioni che scrive il kernel vero lo script la riconosce a posto, e non la rimonta.
	da := mostra(t, nomeMount, "ActiveEnterTimestampMonotonic")
	contieneTutto(t, "rilanciato", c.riesce(t, "", "bash '"+c.script+"' "+id)[0].uscita, nomeMount+": già fatto", unitàAvvio+": già fatto", "apparecchio.conf: già fatto")
	if a := mostra(t, nomeMount, "ActiveEnterTimestampMonotonic"); a != da || a == "0" {
		t.Errorf("rilanciato ha rimontato la chiavetta: %q e %q", da, a)
	}
	c.backup(t, "inserita dopo l'avvio")
	c.riavvia(t)
	c.backup(t, "già inserita all'avvio")

	// Accensione con la chiavetta che per systemd c'è già, come con il disco cifrato: l'aggancio al dispositivo non scatta (slice 230b, D-304).
	comandoDaRoot(t, "systemctl", "stop", scambio.NomeServizio, nomeMount)
	time.Sleep(2 * time.Second)
	if c.montata(t) {
		t.Fatal("la chiavetta si è rimontata da sola: la prova non imita un dispositivo già presente")
	}
	c.accendi(t)
	if !c.montata(t) {
		t.Fatal("accesa con la chiavetta già presente: non è montata")
	}
	if m, g := istanteDi(t, nomeMount, "ActiveEnterTimestampMonotonic"), istanteDi(t, scambio.NomeServizio, "InactiveExitTimestampMonotonic"); g < m {
		t.Errorf("GestRip è partito %v prima del montaggio", m-g)
	}
	c.backup(t, "già presente all'accensione")

	c.togli(t)
	c.senzaChiavetta(t)
	c.rimetti(t)
	aspettaChe(t, "la chiavetta rimessa non si monta da sola", 30*time.Second, func() bool { return c.montata(t) })
	c.backup(t, "rimessa a servizio acceso")

	// Tolta con un file aperto dal servizio, come durante un backup.
	pid := mostra(t, scambio.NomeServizio, "MainPID")
	c.riesce(t, "", "systemd-run --quiet --unit=gestrip-prova-aperto nsenter -t "+pid+" -m -- bash -c 'exec 9>"+chiavettaDellUnità+"/aperto; sleep 120'")
	aspettaChe(t, "il file aperto non c'è", 10*time.Second, func() bool { return c.nelServizio(t, "test -e "+chiavettaDellUnità+"/aperto").codice == 0 })
	const aperto = "gestrip-prova-aperto.service"
	if s := comandoDaRoot(t, "readlink", "/proc/"+mostra(t, aperto, "MainPID")+"/fd/9"); s != chiavettaDellUnità+"/aperto\n" {
		t.Fatalf("il file non è aperto: %q", s)
	}
	c.togli(t)
	c.senzaChiavetta(t)
	if s := mostra(t, aperto, "ActiveState"); s != "active" {
		t.Errorf("chi teneva aperto il file è finito prima: %q", s)
	}
	comandoDaRoot(t, "systemctl", "stop", aperto)
	c.rimetti(t)
	aspettaChe(t, "dopo il file aperto la chiavetta non si rimonta", 30*time.Second, func() bool { return c.montata(t) })
	c.backup(t, "tolta con un file aperto e rimessa")

	// Assente all'avvio, inserita dopo.
	c.togli(t)
	c.senzaChiavetta(t)
	comandoDaRoot(t, "systemctl", "stop", scambio.NomeServizio)
	da = mostra(t, filepath.Base(unitàAvvio), "ConditionTimestampMonotonic")
	prima := time.Now()
	c.accendi(t)
	if d := time.Since(prima); d > 15*time.Second {
		t.Errorf("senza chiavetta GestRip ha aspettato %v", d)
	}
	if s, a := mostra(t, filepath.Base(unitàAvvio), "ConditionResult"), mostra(t, filepath.Base(unitàAvvio), "ConditionTimestampMonotonic"); s != "no" || a == da {
		t.Errorf("senza chiavetta la condizione del servizio dà %q (guardata a %s, prima %s)", s, a, da)
	}
	c.senzaChiavetta(t)
	c.rimetti(t)
	aspettaChe(t, "inserita dopo l'avvio non si monta", 30*time.Second, func() bool { return c.montata(t) })
	c.backup(t, "assente all'avvio, inserita dopo")
	comandoDaRoot(t, "systemctl", "stop", nomeMount) // per la formattazione dopo
}

// accendi avvia in una transazione sola le unità di GestRip abilitate all'accensione, come fa multi-user.target, e aspetta che GestRip risponda.
func (c *provaChiavetta) accendi(t *testing.T) {
	t.Helper()
	unità := strings.Join(strings.Fields(comandoDaRoot(t, "find", "/etc/systemd/system/multi-user.target.wants", "-name", "gestrip*", "-printf", "%f ")), " ")
	contieneTutto(t, "unità dell'accensione", unità, scambio.NomeServizio)
	f := filepath.Join(t.TempDir(), "accendi")
	must(t, os.WriteFile(f, []byte("[Unit]\nWants="+unità+"\nAfter="+unità+"\n"), 0o600))
	comandoDaRoot(t, "install", "-m", "0644", f, "/etc/systemd/system/"+targetAccendi)
	comandoDaRoot(t, "systemctl", "daemon-reload")
	comandoDaRoot(t, "systemctl", "start", "--no-block", targetAccendi) // con un montaggio appeso dura più del limite di comandoDaRoot
	aspettaChe(t, "l'accensione non finisce", 100*time.Second, func() bool { return mostra(t, targetAccendi, "ActiveState") == "active" })
	c.risponde(t)
	comandoDaRoot(t, "systemctl", "stop", targetAccendi)
}

// istanteDi è una proprietà …Monotonic di un'unità.
func istanteDi(t *testing.T, unità, proprietà string) time.Duration {
	t.Helper()
	n, err := strconv.ParseInt(mostra(t, unità, proprietà), 10, 64)
	must(t, err)
	return time.Duration(n) * time.Microsecond
}

// dropIn scrive una drop-in e ricarica systemd.
func dropIn(t *testing.T, cartella, testo string) {
	t.Helper()
	f := filepath.Join(t.TempDir(), "prova.conf")
	must(t, os.WriteFile(f, []byte(testo), 0o600))
	comandoDaRoot(t, "install", "-D", "-m", "0644", f, cartella+"/prova.conf")
	comandoDaRoot(t, "systemctl", "daemon-reload")
}

// ordineDiFermata ferma insieme il montaggio e la notte che sta scrivendo: nessuna scrittura si perde. Come lo spegnimento, con un target
// che ha Conflicts= con tutti: una transazione sola. «systemctl stop A B C» no: ne fa tre, e la prima parte prima che le altre siano in coda.
func (c *provaChiavetta) ordineDiFermata(t *testing.T) {
	comandoDaRoot(t, "systemctl", "start", nomeMount)
	dropIn(t, aggiuntaNotte, `[Service]
Type=exec
ExecStart=
ExecStart=/bin/bash -c 'n=0; persi=0; fine=0; s() { fine=$$((SECONDS+4)); }; trap s TERM; while ((fine==0 || SECONDS<fine)); do if echo x >>`+
		chiavettaDellUnità+`/ordine; then n=$$((n+1)); else persi=$$((persi+1)); fi; sleep 0.1; done; echo "scritte $$n perse $$persi" >`+diarioOrdine+`'
`)
	comandoDaRoot(t, "systemctl", "start", "gestrip-notte.service")
	aspettaChe(t, "la notte finta non scrive", 10*time.Second, func() bool { _, err := lanciaDaRoot("test", "-s", chiavettaDellUnità+"/ordine"); return err == nil })
	tutti := nomeMount + " gestrip-notte.service " + scambio.NomeServizio
	f := filepath.Join(t.TempDir(), "spegni")
	must(t, os.WriteFile(f, []byte("[Unit]\nConflicts="+tutti+"\nAfter="+tutti+"\n"), 0o600))
	comandoDaRoot(t, "install", "-m", "0644", f, "/etc/systemd/system/"+targetSpegni)
	comandoDaRoot(t, "systemctl", "daemon-reload")
	comandoDaRoot(t, "systemctl", "start", targetSpegni)
	if s := comandoDaRoot(t, "cat", diarioOrdine); !strings.HasSuffix(s, " perse 0\n") || strings.HasPrefix(s, "scritte 0 ") {
		t.Errorf("allo stop la chiavetta si è staccata prima della fine: %q", s)
	}
	if c.montata(t) {
		t.Error("la chiavetta è rimasta montata")
	}
	comandoDaRoot(t, "rm", "-f", "--", diarioOrdine)
}

// montaggioAppeso: un montaggio che non finisce ritarda GestRip di un minuto al massimo, anche se lo chiedono tutti e due gli agganci, e poi GestRip parte.
func (c *provaChiavetta) montaggioAppeso(t *testing.T) {
	f := filepath.Join(t.TempDir(), "appeso")
	must(t, os.WriteFile(f, []byte("#!/bin/bash\ntrap '' TERM INT HUP\nwhile :; do sleep 1; done\n"), 0o600))
	comandoDaRoot(t, "install", "-m", "0755", f, mountAppeso)
	dropIn(t, aggiuntaMount, "[Mount]\nType=appeso\nOptions=\nOptions=nofail\n")
	comandoDaRoot(t, "systemctl", "start", "--no-block", nomeMount) // l'aggancio al dispositivo
	aspettaChe(t, "il montaggio appeso non parte", 10*time.Second, func() bool { return mostra(t, nomeMount, "ActiveState") == "activating" })
	da := istanteDi(t, nomeMount, "InactiveExitTimestampMonotonic")
	c.accendi(t)
	// Quanto è rimasto fermo GestRip e quanto è durato il montaggio, dai tempi di systemd: 30 s se mount si lascia fermare, 60 se va ucciso.
	for nome, a := range map[string]time.Duration{"il montaggio appeso è durato": istanteDi(t, nomeMount, "InactiveEnterTimestampMonotonic"),
		"GestRip ha aspettato": istanteDi(t, scambio.NomeServizio, "InactiveExitTimestampMonotonic")} {
		if d := a - da; d < 29*time.Second || d > 65*time.Second {
			t.Errorf("%s %v, voluti da 30 a 60 s", nome, d)
		}
	}
	// Il secondo aggancio c'è stato davvero, a montaggio in corso, ed è riuscito.
	servizio := filepath.Base(unitàAvvio)
	if a := istanteDi(t, servizio, "ExecMainStartTimestampMonotonic"); a < da || a > istanteDi(t, nomeMount, "InactiveEnterTimestampMonotonic") ||
		mostra(t, servizio, "ConditionResult") != "yes" || mostra(t, servizio, "Result") != "success" || mostra(t, servizio, "ExecMainStatus") != "0" {
		t.Errorf("il servizio dell'accensione non ha chiesto il montaggio mentre era in corso: partito %v dopo, condizione %q, esito %q", a-da, mostra(t, servizio, "ConditionResult"), mostra(t, servizio, "Result"))
	}
	if a := istanteDi(t, nomeMount, "InactiveExitTimestampMonotonic"); a != da {
		t.Errorf("il secondo aggancio ha fatto ripartire il montaggio, %v dopo", a-da)
	}
	c.risponde(t)
	if s := mostra(t, nomeMount, "Result"); s != "timeout" {
		t.Errorf("il montaggio appeso finisce con %q", s)
	}
}

// Il passo della CI c'è, accende la prova e pretende la riga del suo PASS.
func TestPassoDellaChiavettaInCI(t *testing.T) {
	controllaPassoInCI(t, "chiavetta dei backup con systemd vero", accensioneProvaChiavetta, "TestChiavettaConSystemdVero", "chiavetta.txt")
}
