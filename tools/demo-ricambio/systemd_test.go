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
	const senzaDivieto = "/etc/systemd/system/gestrip-demo.service.d"
	const maiDaSolo = "/etc/systemd/system/gestrip-demo-ricambio.timer.d"
	luoghi := []string{"/opt/gestrip-demo", "/etc/gestrip-demo", cartellaDati, senzaDivieto, maiDaSolo}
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
		// I comandi possono fallire se la prova si è fermata presto; conta com'è la macchina alla fine.
		for _, u := range unità {
			_, _ = provaDaRoot("systemctl", "disable", "--now", u)
			_, _ = provaDaRoot("systemctl", "reset-failed", u)
		}
		if s := montatoIn(t, cartellaDati); s != "" {
			t.Fatalf("l'area è ancora montata, non cancello niente: %s", s)
		}
		_, _ = provaDaRoot(append([]string{"rm", "-rf", "--one-file-system", "--"}, luoghi...)...)
		_, _ = provaDaRoot("userdel", utente)
		_, _ = provaDaRoot("systemctl", "daemon-reload")
		for _, l := range luoghi {
			if _, err := os.Lstat(l); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("pulizia: resta %s (%v)", l, err)
			}
		}
		for _, u := range unità {
			if s, err := provaDaRoot("systemctl", "show", "-p", "LoadState,ActiveState", u); err != nil || !strings.Contains(s, "LoadState=not-found") || !strings.Contains(s, "ActiveState=inactive") {
				t.Errorf("pulizia: %s è %q %v", u, s, err)
			}
		}
		var uscita *exec.ExitError
		if err := exec.Command("getent", "passwd", utente).Run(); !errors.As(err, &uscita) || uscita.ExitCode() != 2 {
			t.Errorf("pulizia: l'utente %s c'è ancora (%v)", utente, err)
		}
		if out, err := exec.Command("pgrep", "-f", "^"+radice+"/").Output(); !errors.As(err, &uscita) || uscita.ExitCode() != 1 {
			t.Errorf("pulizia: processi rimasti %q %v", out, err)
		}
	})
	// Il timer è acceso ma non scatta: i giri li fa la prova, quando vuole lei.
	fermo := filepath.Join(dir, "mai-da-solo.conf")
	must(t, os.WriteFile(fermo, []byte("[Timer]\nOnCalendar=\nOnCalendar=2099-01-01\n"), 0o600))
	daRoot(t, "install", "-D", "-m", "0644", fermo, maiDaSolo+"/mai-da-solo.conf")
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
		if !manca(t, filepath.Join(cartellaDati, inUso, "prova")) {
			t.Errorf("%s: il negozio è ancora quello di prima", cosa)
		}
		for _, n := range []string{nuovo, daButtare, segnoCorso} {
			if !manca(t, filepath.Join(cartellaDati, n)) {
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

	// 2. Il giro del timer: con la demo appena nata non cambia niente.
	segna()
	daRoot(t, "systemctl", "start", "gestrip-demo-ricambio.service")
	quale()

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
	// 28 è il tempo scaduto: il filtro scarta i pacchetti di un TCP senza dirlo a chi si collega (rete.go).
	if out, err := dallaDemo(fuori); uscitaDi(err) != 28 || strings.Contains(out, "raggiunto") {
		t.Errorf("dalla demo verso fuori: voluto il tempo scaduto, avuto %v %s", err, out)
	}
	// La causa esatta: lì dentro un pacchetto prende EPERM, fuori di lì parte.
	if out, err := provaDaRoot("sh", "-c", `echo $$ >"$1" && exec "$2" rete`, "sh", gruppo, radice+"/demo-ricambio"); err != nil {
		t.Errorf("il divieto di uscita non si vede dalla demo: %v %s", err, out)
	}
	if out, err := provaDaRoot(radice+"/demo-ricambio", "rete"); err == nil || !strings.Contains(out, "un pacchetto è partito") {
		t.Errorf("fuori dalla demo il pacchetto doveva partire: %v %s", err, out)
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
	// Il tetto di dd è sopra i 256 MB: se l'area non si riempie la prova cade, non riempie la macchina.
	if out, err := provaDaRoot("runuser", "-u", utente, "--", "env", "LC_ALL=C", "dd", "if=/dev/zero",
		"of="+filepath.Join(cartellaDati, inUso, "zavorra"), "bs=1M", "count=400"); err == nil || !strings.Contains(out, "No space left on device") {
		t.Fatalf("voluto il disco pieno, avuto %v: %s", err, out)
	}
	if s := strings.Fields(daRoot(t, "df", "--output=avail", "-B1M", cartellaDati)); s[len(s)-1] != "0" && s[len(s)-1] != "1" {
		t.Errorf("area piena, ma restano %s MB", s[len(s)-1])
	}
	// Subito dopo un ricambio riuscito: la pausa non vale.
	daRoot(t, "systemctl", "start", "gestrip-demo-ricambio.service")
	risponde("area piena")
	cambiato("area piena")

	// 6. Un riavvio della macchina: l'area rinasce vuota, e il negozio nasce prima di serve.
	segna()
	daRoot(t, "systemctl", "stop", servizio)
	daRoot(t, "systemctl", "stop", montaggio)
	if !manca(t, filepath.Join(cartellaDati, inUso)) {
		t.Fatal("senza l'area i dati ci sono ancora: stanno sul disco")
	}
	daRoot(t, "systemctl", "start", servizio)
	risponde("riavvio")
	cambiato("riavvio")
	(&visitatore{}).entra(t, base, password)

	// 7. Senza il divieto di uscita la demo non parte. Una riga vuota lo toglie, come una macchina dove systemd lo salta.
	daRoot(t, "systemctl", "stop", servizio)
	divieto := filepath.Join(dir, "senza-divieto.conf")
	must(t, os.WriteFile(divieto, []byte("[Service]\nIPAddressDeny=\n"), 0o600))
	daRoot(t, "install", "-D", "-m", "0644", divieto, senzaDivieto+"/senza-divieto.conf")
	daRoot(t, "systemctl", "daemon-reload")
	// Solo il journal di questo avvio: un rifiuto di prima non deve valere.
	_, cursore, ok := strings.Cut(daRoot(t, "journalctl", "--no-pager", "-n", "0", "--show-cursor"), "-- cursor: ")
	if !ok || cursore == "" {
		t.Fatal("journal senza cursore")
	}
	if out, err := provaDaRoot("systemctl", "start", servizio); err == nil {
		t.Errorf("senza il divieto di uscita la demo è partita: %s", out)
	}
	if err := saluteDi(t.Context(), base+"/healthz"); err == nil {
		t.Error("senza il divieto di uscita la demo risponde")
	}
	daRoot(t, "journalctl", "--sync")
	if s := daRoot(t, "journalctl", "--no-pager", "--after-cursor="+cursore, "-u", servizio); !strings.Contains(s, "un pacchetto è partito") {
		t.Errorf("la demo non è partita per un altro motivo:\n%s", s)
	}
	daRoot(t, "systemctl", "stop", servizio)
	daRoot(t, "rm", "-r", "--", senzaDivieto)
	daRoot(t, "systemctl", "daemon-reload")

	// 8. Senza l'area montata il comando a mano si rifiuta.
	daRoot(t, "systemctl", "stop", montaggio)
	if out, err := provaDaRoot(radice+"/demo-ricambio", "subito"); err == nil || !strings.Contains(out, "non è il montaggio in memoria") {
		t.Errorf("subito senza l'area: %v %s", err, out)
	}
	daRoot(t, "systemctl", "start", servizio)
	risponde("dopo le prove della rete e dell'area")

	// 9. Fermata a mano resta ferma.
	daRoot(t, "systemctl", "stop", servizio)
	daRoot(t, "rm", "-f", filepath.Join(cartellaDati, segnoProva), filepath.Join(cartellaDati, inUso, segnoNato))
	daRoot(t, "systemctl", "start", "gestrip-demo-ricambio.service")
	if s, _ := provaDaRoot("systemctl", "is-active", servizio); s != "inactive" {
		t.Errorf("dopo una fermata a mano la demo è %q", s)
	}

	// 10. La demo non resta mai accesa senza il timer: fermato il timer si ferma, e «subito» si rifiuta; avviata lei, parte anche lui.
	attive := func(cosa, voluto string) {
		t.Helper()
		for _, u := range []string{servizio, timer} {
			if s, _ := provaDaRoot("systemctl", "is-active", u); s != voluto {
				t.Errorf("%s: %s è %q", cosa, u, s)
			}
		}
	}
	daRoot(t, "systemctl", "start", servizio)
	attive("avviata la demo", "active")
	daRoot(t, "systemctl", "stop", timer)
	attive("fermato il timer", "inactive")
	if out, err := provaDaRoot(radice+"/demo-ricambio", "subito"); err == nil || !strings.Contains(out, "non è attivo") {
		t.Errorf("subito con il timer fermo: %v %s", err, out)
	}
	attive("dopo il rifiuto", "inactive")

	// 11. Riaccesa e spenta come dice il README, mentre un «subito» lavora: alla fine è spenta, timer compreso.
	daRoot(t, strings.Fields(accendi)...)
	risponde("riaccesa")
	attive("riaccesa", "active")
	in := exec.Command("sudo", "-n", radice+"/demo-ricambio", "subito")
	must(t, in.Start())
	time.Sleep(300 * time.Millisecond)
	daRoot(t, strings.Fields(spegni)...)
	_ = in.Wait() // riuscito, o rifiutato perché arrivato dopo lo spegnimento
	attive("spenta", "inactive")
	for _, u := range []string{servizio, timer} {
		if s, _ := provaDaRoot("systemctl", "is-enabled", u); s != "disabled" {
			t.Errorf("dopo lo spegnimento %s è %q", u, s)
		}
	}
}

// uscitaDi è il codice con cui è uscito un comando; -1 se non è uscito da sé.
func uscitaDi(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

// manca dice se p non c'è: test esce con 1 e non scrive niente. Ogni altro esito, sudo compreso, ferma la prova.
func manca(t *testing.T, p string) bool {
	t.Helper()
	out, err := provaDaRoot("test", "-e", p)
	if err != nil && (uscitaDi(err) != 1 || out != "") {
		t.Fatalf("test -e %s: %v %s", p, err, out)
	}
	return err != nil
}

// montatoIn è la riga di /proc/self/mounts per p, vuota se lì non è montato niente.
func montatoIn(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile("/proc/self/mounts")
	must(t, err)
	for _, r := range strings.Split(string(b), "\n") {
		if c := strings.Fields(r); len(c) > 1 && c[1] == p {
			return r
		}
	}
	return ""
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
