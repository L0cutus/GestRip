//go:build linux

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// La prova vera della demo (slice 270, D-267): i tre programmi compilati, posa-demo.sh e le unità di deploy/demo/ con le loro
// protezioni. Dice quello che in locale non si può: il montaggio in memoria e il suo proprietario, il cambio d'utente dei
// passi sotto quei vincoli, l'area piena davvero, l'area vuota dopo un riavvio, niente connessioni in uscita. Gira in CI
// (passo a sé): scrive in /opt, /etc e /var/lib e crea un utente, quindi vuole una macchina usa e getta.

const accensioneProvaDemo = "GESTRIP_PROVA_DEMO"

func provaDaRoot(args ...string) (string, error) {
	ctx, fine := context.WithTimeout(context.Background(), 4*time.Minute)
	defer fine()
	out, err := exec.CommandContext(ctx, "sudo", append([]string{"-n"}, args...)...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func daRoot(t *testing.T, args ...string) string {
	t.Helper()
	out, err := provaDaRoot(args...)
	if err != nil {
		t.Fatalf("sudo %v: %v\n%s", args, err, out)
	}
	return out
}

func TestDemoConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaDemo) != "1" {
		t.Skipf("prova vera con sudo e systemd, solo in CI; si accende con %s=1", accensioneProvaDemo)
	}
	// Da qui in poi niente salti: quello che manca è un errore.
	if os.Geteuid() == 0 {
		t.Fatal("la prova va lanciata da un utente normale")
	}
	const montaggio = `var-lib-gestrip\x2ddemo.mount`
	daRoot(t, "true")
	unità := []string{"gestrip-demo-ricambio.timer", "gestrip-demo-ricambio.service", servizio, montaggio}
	luoghi := []string{"/opt/gestrip-demo", "/etc/gestrip-demo", cartellaDati}
	for _, u := range unità {
		luoghi = append(luoghi, "/etc/systemd/system/"+u)
	}
	for _, l := range luoghi {
		if _, err := os.Lstat(l); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s c'è già (o non si guarda: %v): la prova non tocca niente", l, err)
		}
	}
	if err := exec.Command("getent", "passwd", utente).Run(); err == nil {
		t.Fatalf("l'utente %s c'è già: la prova non tocca niente", utente)
	}

	dir := t.TempDir()
	compila(t, dir, "../../cmd/gestrip", "../negoziofinto", ".")
	posa := filepath.Join(deployDemo, "posa-demo.sh")
	t.Cleanup(func() {
		if t.Failed() {
			s, _ := provaDaRoot("journalctl", "--no-pager", "-n", "120", "-u", "gestrip-demo*", "-u", montaggio)
			t.Log(s)
		}
		for _, u := range unità {
			_, _ = provaDaRoot("systemctl", "disable", "--now", u)
		}
		for _, l := range luoghi {
			if out, err := provaDaRoot("rm", "-rf", "--", l); err != nil {
				t.Errorf("%v %s", err, out)
			}
		}
		_, _ = provaDaRoot("userdel", utente)
		_, _ = provaDaRoot("systemctl", "daemon-reload")
	})
	daRoot(t, "bash", posa, dir)
	password := rand.Text()
	pw := filepath.Join(dir, "password")
	must(t, os.WriteFile(pw, []byte(password+"\n"), 0o600))
	daRoot(t, "install", "-o", utente, "-g", utente, "-m", "0400", pw, filePassword)
	daRoot(t, "bash", posa, "--avvia", dir)

	base := "http://" + facciaInterna
	risponde := func(cosa string) {
		t.Helper()
		var err error
		for fine := time.Now().Add(time.Minute); time.Now().Before(fine); time.Sleep(200 * time.Millisecond) {
			if err = saluteDi(t.Context(), base+"/healthz"); err == nil {
				return
			}
		}
		t.Fatalf("%s: la demo non risponde: %v", cosa, err)
	}
	quale := func() string {
		t.Helper()
		return daRoot(t, "cat", filepath.Join(cartellaDati, inUso, "prova"))
	}
	// segna mette nel negozio in uso un nome: se dopo c'è ancora, il negozio è lo stesso.
	segna := func() {
		t.Helper()
		daRoot(t, "runuser", "-u", utente, "--", "touch", filepath.Join(cartellaDati, inUso, "prova"))
		quale()
	}
	cambiato := func(cosa string) {
		t.Helper()
		if _, err := provaDaRoot("test", "-e", filepath.Join(cartellaDati, inUso, "prova")); err == nil {
			t.Errorf("%s: il negozio è ancora quello di prima", cosa)
		}
		for _, n := range []string{nuovo, daButtare, segnoCorso} {
			if _, err := provaDaRoot("test", "-e", filepath.Join(cartellaDati, n)); err == nil {
				t.Errorf("%s: è rimasto %s", cosa, n)
			}
		}
	}

	// 1. Accesa, con il timer; l'area è in memoria, della demo e di nessun altro.
	risponde("accensione")
	if s := daRoot(t, "systemctl", "is-active", "gestrip-demo-ricambio.timer"); s != "active" {
		t.Errorf("timer %q", s)
	}
	if s := daRoot(t, "stat", "-f", "-c", "%T", cartellaDati); s != "tmpfs" {
		t.Errorf("l'area è %q", s)
	}
	if s := daRoot(t, "stat", "-c", "%U:%a", cartellaDati); s != utente+":700" {
		t.Errorf("l'area è di %q", s)
	}
	v := &visitatore{}
	v.entra(t, base, password)
	if !v.dentroLaLista(t, base) {
		t.Fatal("la sessione nuova non vale")
	}

	// 2. Il giro del timer: con la demo appena nata non cambia niente. Poi il timer si ferma: i giri li fa la prova.
	segna()
	daRoot(t, "systemctl", "start", "gestrip-demo-ricambio.service")
	quale()
	daRoot(t, "systemctl", "stop", "gestrip-demo-ricambio.timer")

	// 3. Niente in uscita: dal gruppo di processi della demo non si raggiunge un indirizzo che non è loopback, nemmeno di
	// questa macchina; loopback sì. Da fuori quel gruppo lo stesso indirizzo risponde.
	fuori := ascoltaFuoriDaLoopback(t)
	gruppo := "/sys/fs/cgroup" + daRoot(t, "systemctl", "show", "-p", "ControlGroup", "--value", servizio) + "/cgroup.procs"
	dallaDemo := func(indirizzo string) (string, error) {
		return provaDaRoot("sh", "-c", `echo $$ >"$1" && exec curl -sS --noproxy "*" --max-time 5 "$2"`, "sh", gruppo, indirizzo)
	}
	if out, err := exec.Command("curl", "-sS", "--noproxy", "*", "--max-time", "5", fuori).CombinedOutput(); err != nil || string(out) != "raggiunto" {
		t.Fatalf("la prova dell'uscita non prova niente: %v %s", err, out)
	}
	if out, err := dallaDemo(base + "/healthz"); err != nil || out != "ok" {
		t.Errorf("dalla demo loopback non risponde: %v %s", err, out)
	}
	if out, err := dallaDemo(fuori); err == nil || strings.Contains(out, "raggiunto") {
		t.Errorf("dalla demo si esce: %s", out)
	}

	// 4. A mano, subito: negozio nuovo, e l'accesso di prima non vale più.
	daRoot(t, radice+"/demo-ricambio", "subito")
	risponde("ricambio a mano")
	cambiato("ricambio a mano")
	if v.dentroLaLista(t, base) {
		t.Error("un accesso di prima del ricambio vale ancora")
	}

	// 5. L'area piena davvero: il giro del timer la azzera.
	segna()
	if out, err := provaDaRoot("runuser", "-u", utente, "--", "dd", "if=/dev/zero", "of="+filepath.Join(cartellaDati, inUso, "zavorra"), "bs=1M"); err == nil {
		t.Fatalf("l'area non ha un tetto: %s", out)
	}
	daRoot(t, "rm", "-f", filepath.Join(cartellaDati, segnoProva)) // la pausa dopo il ricambio di poco fa
	daRoot(t, "systemctl", "start", "gestrip-demo-ricambio.service")
	risponde("area piena")
	cambiato("area piena")

	// 6. Un riavvio della macchina: l'area rinasce vuota, e il negozio nasce prima di serve.
	segna()
	daRoot(t, "systemctl", "stop", servizio)
	daRoot(t, "systemctl", "stop", montaggio)
	if _, err := provaDaRoot("test", "-e", filepath.Join(cartellaDati, inUso)); err == nil {
		t.Fatal("senza l'area i dati ci sono ancora: stanno sul disco")
	}
	daRoot(t, "systemctl", "start", servizio)
	risponde("riavvio")
	cambiato("riavvio")
	(&visitatore{}).entra(t, base, password)

	// 7. Fermata a mano resta ferma.
	daRoot(t, "systemctl", "stop", servizio)
	daRoot(t, "rm", "-f", filepath.Join(cartellaDati, segnoProva), filepath.Join(cartellaDati, inUso, segnoNato))
	daRoot(t, "systemctl", "start", "gestrip-demo-ricambio.service")
	if s, _ := provaDaRoot("systemctl", "is-active", servizio); s != "inactive" {
		t.Errorf("dopo una fermata a mano la demo è %q", s)
	}
}

// ascoltaFuoriDaLoopback apre un server su un indirizzo di questa macchina che non è loopback e ne dà l'URL.
func ascoltaFuoriDaLoopback(t *testing.T) string {
	t.Helper()
	aa, err := net.InterfaceAddrs()
	must(t, err)
	for _, a := range aa {
		n, ok := a.(*net.IPNet)
		if !ok || !n.IP.IsGlobalUnicast() || n.IP.To4() == nil {
			continue
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(n.IP.String(), "0"))
		if err != nil {
			continue
		}
		s := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("raggiunto")) })}
		go func() { _ = s.Serve(ln) }()
		t.Cleanup(func() { _ = s.Close() })
		return "http://" + ln.Addr().String() + "/"
	}
	t.Fatal("nessun indirizzo fuori da loopback: la prova dell'uscita non si può fare")
	return ""
}

// Il passo della CI c'è, accende la prova e pretende la riga del suo PASS.
func TestPassoDellaDemoInCI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	must(t, err)
	_, passo, ok := strings.Cut(string(b), "\n      - name: demo pubblica con systemd vero\n")
	if !ok {
		t.Fatal("ci.yml: manca il passo della demo")
	}
	passo, _, _ = strings.Cut(passo, "\n      - ")
	var rr []string
	for _, r := range strings.Split(passo, "\n") {
		if r = strings.TrimSpace(r); r != "" && r[0] != '#' {
			rr = append(rr, r)
		}
	}
	voluto := []string{"if: ${{ !cancelled() }}", "env:", accensioneProvaDemo + `: "1"`, "run: |", "set -o pipefail",
		`go test -tags nodynamic -v -count=1 -timeout 10m -run '^TestDemoConSystemdVero$' ./tools/demo-ricambio | tee "$RUNNER_TEMP/demo.txt"`,
		`grep -q '^--- PASS: TestDemoConSystemdVero ' "$RUNNER_TEMP/demo.txt"`}
	if strings.Join(rr, "\n") != strings.Join(voluto, "\n") {
		t.Errorf("passo della CI:\n%s\nvoluto:\n%s", strings.Join(rr, "\n"), strings.Join(voluto, "\n"))
	}
}
