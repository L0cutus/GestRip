//go:build linux

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// I file di deploy/demo/: le righe che contano, lette dal disco, e la posa in una radice finta. L'accensione vera è in
// systemd_test.go, solo in CI.

var deployDemo = filepath.Join("..", "..", "deploy", "demo")

// righe sono le righe significative di un file di deploy/ (o di deploy/demo/), come le legge systemd.
func righe(t *testing.T, percorso string) []string {
	t.Helper()
	b, err := os.ReadFile(percorso)
	must(t, err)
	var rr []string
	for _, r := range strings.Split(string(b), "\n") {
		if r = strings.TrimSpace(r); r != "" && r[0] != '#' && r[0] != ';' {
			rr = append(rr, r)
		}
	}
	return rr
}

// chiavi sono le assegnazioni di un'unità; una ripetuta fa cadere la prova, perché systemd tiene l'ultima o le somma.
func chiavi(t *testing.T, percorso string) map[string]string {
	t.Helper()
	m := map[string]string{}
	for _, r := range righe(t, percorso) {
		k, v, ok := strings.Cut(r, "=")
		if !ok {
			continue
		}
		if _, già := m[k]; già && k == "ExecStartPre" { // le sole che si sommano apposta
			v = m[k] + "|" + v
		} else if già {
			t.Errorf("%s: %s ripetuta", percorso, k)
		}
		m[k] = v
	}
	return m
}

func uguali(t *testing.T, file string, m map[string]string, volute ...string) {
	t.Helper()
	for _, r := range volute {
		if k, v, _ := strings.Cut(r, "="); m[k] != v {
			t.Errorf("%s: %s=%q, voluto %q", file, k, m[k], v)
		}
	}
}

func durata(t *testing.T, s string) time.Duration {
	t.Helper()
	d, err := time.ParseDuration(strings.Replace(s, "min", "m", 1))
	must(t, err)
	return d
}

func megaDi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(strings.TrimSuffix(s, "M"))
	must(t, err)
	return n * mega
}

func TestUnitàDellaDemo(t *testing.T) {
	f := func(n string) string { return filepath.Join(deployDemo, n) }
	serv := chiavi(t, f(servizio))
	db := cartellaDati + "/" + inUso + "/" + nomeDatabase
	// Il divieto di uscita si prova prima di tutto, poi nasce il negozio.
	uguali(t, servizio, serv, "ExecStartPre="+radice+"/demo-ricambio rete|"+radice+"/demo-ricambio avvio")
	uguali(t, servizio, serv, "User="+utente, "Group="+utente, "Type=exec", "StateDirectory="+strings.TrimPrefix(cartellaDati, "/var/lib/"),
		"StateDirectoryMode=0700", "RequiresMountsFor="+cartellaDati, "AssertPathIsMountPoint="+cartellaDati, "StartLimitIntervalSec=0",
		"ExecStart="+radice+"/gestrip serve -db "+db+" -config "+configurazione+
			" -interna "+facciaInterna+" -pubblica "+facciaPubblica+" -senza-volume-cifrato",
		"IPAddressDeny=any", "IPAddressAllow=localhost", "Restart=on-failure", "MemorySwapMax=0", "WantedBy=multi-user.target")
	ric := chiavi(t, f("gestrip-demo-ricambio.service"))
	uguali(t, "ricambio", ric, "Type=oneshot", "ExecStart="+radice+"/demo-ricambio controllo", "RequiresMountsFor="+cartellaDati,
		"AssertPathIsMountPoint="+cartellaDati, "ReadWritePaths="+cartellaDati, "IPAddressDeny=any", "IPAddressAllow=localhost")
	// D-239: con un utente scritto e questi vincoli il figlio non potrebbe cambiare utente. E niente che tolga a root systemctl.
	for _, k := range []string{"User", "Group", "DynamicUser", "AmbientCapabilities", "CapabilityBoundingSet", "PrivateNetwork", "PrivateUsers", "WantedBy"} {
		if v, ok := ric[k]; ok {
			t.Errorf("ricambio: riga vietata %s=%s", k, v)
		}
	}
	// I vincoli della demo sono almeno quelli del negozio.
	negozio, contati := chiavi(t, filepath.Join("..", "..", "deploy", "gestrip.service")), 0
	for k, v := range negozio {
		if strings.HasPrefix(k, "Protect") || strings.HasPrefix(k, "Restrict") || strings.HasPrefix(k, "Private") ||
			k == "NoNewPrivileges" || k == "LockPersonality" || k == "SystemCallArchitectures" || k == "UMask" || k == "LimitCORE" {
			contati++
			uguali(t, servizio, serv, k+"="+v)
			if k != "ProtectKernelLogs" { // come gestrip-scambio.service, da cui vengono i vincoli del ricambio
				uguali(t, "ricambio", ric, k+"="+v)
			}
		}
	}
	if contati < 12 {
		t.Errorf("solo %d vincoli confrontati", contati)
	}
	tim := chiavi(t, f("gestrip-demo-ricambio.timer"))
	uguali(t, "timer", tim, "OnCalendar=*:0/2", "WantedBy=timers.target")

	// I tempi: un systemctl della demo finisce prima che il ricambio ci rinunci, e il giro più lungo sta nel suo tetto.
	avvio, arresto := durata(t, serv["TimeoutStartSec"]), durata(t, serv["TimeoutStopSec"])
	if avvio >= tempoComando || arresto >= tempoComando {
		t.Errorf("avvio %v, arresto %v: oltre tempoComando", avvio, arresto)
	}
	if giro := 4*(avvio+attesaSalute) + 3*arresto + 5*time.Minute; giro > durata(t, ric["TimeoutStartSec"]) || attesaLucchetto < giro {
		t.Errorf("il giro più lungo (%v) supera %s", giro, ric["TimeoutStartSec"])
	}

	// L'area: tiene il vecchio cresciuto fino alla soglia e il nuovo, con il margine, e sta nella memoria della demo.
	area := chiavi(t, f("gestrip-demo-area.mount"))
	uguali(t, "area", area, "What=tmpfs", "Type=tmpfs", "Where="+cartellaDati)
	dim, resto, _ := strings.Cut(strings.TrimPrefix(area["Options"], "size="), ",")
	if resto != "mode=0755,nosuid,nodev,noexec" {
		t.Errorf("opzioni %q", area["Options"])
	}
	if megaDi(t, dim) != misuraArea {
		t.Errorf("area di %s, il ricambio conta su %d MB", dim, misuraArea/mega)
	}
	if megaDi(t, dim) < massimoDatabase+sogliaLibero+postoPerUnNegozio || sogliaLibero <= postoPerUnNegozio {
		t.Errorf("area di %s: non tiene due negozi con il margine", dim)
	}
	if megaDi(t, serv["MemoryMax"]) < 2*megaDi(t, dim) {
		t.Errorf("MemoryMax %s: l'area piena non lascia memoria a serve", serv["MemoryMax"])
	}
}

// comeSiSpegne è il comando del README per spegnere la demo, senza sudo.
func comeSiSpegne(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(deployDemo, "README.md"))
	must(t, err)
	m := regexp.MustCompile(`(?m)^ *sudo (flock .*)$`).FindAllStringSubmatch(string(b), -1)
	if len(m) != 1 {
		t.Fatalf("README: %d comandi per spegnere, voluto uno", len(m))
	}
	return strings.Fields(m[0][1])
}

// Lo spegnimento scritto nel README aspetta il lucchetto del ricambio e ferma anche il timer. Lo esegue TestDemoConSystemdVero.
func TestSpegnimentoNelREADME(t *testing.T) {
	if s := strings.Join(comeSiSpegne(t), " "); s != "flock "+fileLucchetto+" systemctl disable --now "+timer+" "+servizio {
		t.Errorf("%q", s)
	}
}

// Nessun file della demo nomina come proprio qualcosa del negozio: ogni «gestrip…» è della demo, salvo il nome del programma e
// del database. posa-demo.sh nomina il negozio solo per rifiutarsi, e lo prova TestPosaRifiutaIlNegozio.
func TestDemoNonNominaIlNegozio(t *testing.T) {
	voci, err := os.ReadDir(deployDemo)
	must(t, err)
	nome, visti := regexp.MustCompile(`[/\w-]*gestrip[\w./-]*`), 0
	for _, v := range voci {
		if v.Name() == "posa-demo.sh" || v.Name() == "README.md" {
			continue
		}
		visti++
		for _, r := range righe(t, filepath.Join(deployDemo, v.Name())) {
			for _, n := range nome.FindAllString(r, -1) {
				if !strings.Contains(n, "gestrip-demo") {
					t.Errorf("%s: %q in %q", v.Name(), n, r)
				}
			}
		}
	}
	if visti != 4 {
		t.Errorf("%d unità, volute 4", visti)
	}
}

// radiceDiPosa è una radice finta con i comandi finti: registrano in log e rispondono da file.
type radiceDiPosa struct {
	radice, finti, programmi string
	env                      []string
}

func nuovaRadiceDiPosa(t *testing.T) *radiceDiPosa {
	t.Helper()
	d := t.TempDir()
	r := &radiceDiPosa{radice: filepath.Join(d, "radice"), finti: filepath.Join(d, "finti"), programmi: filepath.Join(d, "programmi")}
	for _, c := range []string{"/opt", "/var/lib", "/etc/systemd/system", "/run/systemd/system", "/usr/lib/systemd/system"} {
		must(t, os.MkdirAll(r.radice+c, 0o755))
	}
	must(t, os.MkdirAll(r.finti, 0o755))
	must(t, os.MkdirAll(r.programmi, 0o755))
	r.env = append(os.Environ(), "F="+r.finti, "POSA_RADICE="+r.radice, "POSA_UID=0")
	for nome, corpo := range map[string]string{
		"systemctl": `echo "$*" >>"$F/log"
case $1 in
show) [ ! -e "$F/muto" ] || exit 1; cat "$F/carico";;
is-active) if [ -e "$F/attiva" ]; then echo active; else echo inactive; exit 3; fi;;
enable) : >"$F/attiva"; flock -n "$POSA_RADICE/etc/gestrip-demo/ricambio.lock" true && echo "acceso senza lucchetto" >>"$F/log"; exit 0;;
esac`,
		"useradd": `echo "useradd $*" >>"$F/log"; echo "gestrip-demo:x:998:998::/nonexistent:/usr/sbin/nologin" >>"$F/passwd"`,
		"getent":  `grep "^$2:" "$F/$1"`,
		"chown":   `echo "chown $1" >>"$F/log"`,
		"stat": `case $4 in */password) chi=$(cat "$F/chi");; *) chi=root; grep -qxF "${4#"$POSA_RADICE"}" "$F/non-di-root" 2>/dev/null && chi=gestrip-demo;; esac
echo "$chi:$(command stat -c %a -- "$4")"`,
	} {
		must(t, os.WriteFile(filepath.Join(r.finti, nome), []byte("#!/bin/sh\n"+corpo+"\n"), 0o755))
		r.env = append(r.env, "POSA_"+strings.ToUpper(nome)+"="+filepath.Join(r.finti, nome))
	}
	r.metti(t, "passwd", "root:x:0:0::/root:/bin/bash\n")
	r.metti(t, "carico", "not-found\n")
	r.metti(t, "chi", utente)
	for _, p := range []string{"gestrip", "negoziofinto", "demo-ricambio"} {
		must(t, os.WriteFile(filepath.Join(r.programmi, p), []byte("#!/bin/sh\n[ \"$1\" != rete ] || exec test -e \"$F/firewall\"\necho \""+p+" $*\" >>\"$F/log\"\n"), 0o755))
	}
	return r
}

func (r *radiceDiPosa) metti(t *testing.T, nome, testo string) {
	t.Helper()
	must(t, os.WriteFile(filepath.Join(r.finti, nome), []byte(testo), 0o600))
}

func (r *radiceDiPosa) password(t *testing.T, modo os.FileMode) {
	t.Helper()
	must(t, os.WriteFile(r.radice+filePassword, []byte("inventata-per-la-prova\n"), modo))
	must(t, os.Chmod(r.radice+filePassword, modo))
}

func (r *radiceDiPosa) log() string {
	b, _ := os.ReadFile(filepath.Join(r.finti, "log"))
	return string(b)
}

func (r *radiceDiPosa) posa(args ...string) (string, error) {
	cmd := exec.Command("bash", append([]string{filepath.Join(deployDemo, "posa-demo.sh")}, args...)...)
	cmd.Env = r.env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestPosaDellaDemo(t *testing.T) {
	r := nuovaRadiceDiPosa(t)
	// Senza --avvia: tutto posato, niente acceso né abilitato, e dice come scrivere la password.
	out, err := r.posa(r.programmi)
	if err != nil || !strings.Contains(out, "manca la password") || strings.Contains(r.log(), "enable") || strings.Contains(r.log(), "start") {
		t.Fatalf("%v\n%s\n%s", err, out, r.log())
	}
	// La configurazione scritta è quella che il ricambio e serve accettano, con la durata prevista.
	if d, err := durataDi(r.radice + configurazione); err != nil || d != 2*time.Hour {
		t.Errorf("durata %v %v", d, err)
	}
	montaggio := strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(cartellaDati, "/"), "-", `\x2d`), "/", "-") + ".mount"
	for file, modo := range map[string]os.FileMode{
		radice + "/gestrip": 0o755, radice + "/negoziofinto": 0o755, radice + "/demo-ricambio": 0o755, configurazione: 0o644, fileLucchetto: 0o600,
		"/etc/systemd/system/" + servizio: 0o644, "/etc/systemd/system/gestrip-demo-ricambio.service": 0o644,
		"/etc/systemd/system/gestrip-demo-ricambio.timer": 0o644, "/etc/systemd/system/" + montaggio: 0o644,
	} {
		if fi, err := os.Lstat(r.radice + file); err != nil || fi.Mode() != modo {
			t.Errorf("%s: %v %v", file, fi, err)
		}
	}
	if fi, err := os.Lstat(r.radice + cartellaDati); err != nil || !fi.IsDir() {
		t.Errorf("%s: %v", cartellaDati, err)
	}

	// --avvia senza password o con una password che altri leggono: rifiuto, niente acceso.
	if out, err := r.posa("--avvia", r.programmi); err == nil || !strings.Contains(out, "RIFIUTO") || strings.Contains(r.log(), "enable") {
		t.Errorf("senza password: %v\n%s", err, out)
	}
	for _, c := range []struct {
		modo os.FileMode
		chi  string
	}{{0o644, utente}, {0o440, utente}, {0o400, "root"}} {
		_ = os.Remove(r.radice + filePassword)
		r.password(t, c.modo)
		r.metti(t, "chi", c.chi)
		if out, err := r.posa("--avvia", r.programmi); err == nil || !strings.Contains(out, "leggibile solo da lui") || strings.Contains(r.log(), "enable") {
			t.Errorf("password %v di %s: %v\n%s", c.modo, c.chi, err, out)
		}
	}
	_ = os.Remove(r.radice + filePassword)
	r.password(t, 0o400)
	r.metti(t, "chi", utente)
	if out, err = r.posa("--avvia", r.programmi); err != nil || !strings.Contains(r.log(), "enable --now gestrip-demo.service gestrip-demo-ricambio.timer\n") {
		t.Fatalf("accensione: %v\n%s", err, out)
	}
	if strings.Contains(r.log(), "senza lucchetto") || strings.Contains(out, "ATTENZIONE") {
		t.Errorf("accensione:\n%s\n%s", out, r.log())
	}
	if strings.Contains(out+r.log(), "inventata-per-la-prova") {
		t.Error("la password è stata stampata")
	}

	// La prima accensione è una posa da finire: la demo deve rispondere, poi il segno sparisce.
	incompiuta := r.radice + "/etc/gestrip-demo/posa-incompiuta"
	if _, err := os.Lstat(incompiuta); err == nil || strings.Count(r.log(), "demo-ricambio subito\n") != 1 {
		t.Errorf("dopo l'accensione: segno rimasto (%v) o demo non provata\n%s", err, r.log())
	}
	must(t, os.Remove(filepath.Join(r.finti, "log")))

	// Un firewall che blocca già l'indirizzo di prova: un avviso, non un rifiuto.
	r.metti(t, "firewall", "")
	if out, err := r.posa("--avvia", r.programmi); err != nil || !strings.Contains(out, "ATTENZIONE: un firewall") {
		t.Errorf("con il firewall: %v\n%s", err, out)
	}
	must(t, os.Remove(filepath.Join(r.finti, "firewall")))

	// Un permesso più stretto o più largo del voluto si rimette, anche se il file è uguale.
	for p, modo := range map[string]os.FileMode{radice + "/gestrip": 0o700, "/etc/systemd/system/" + servizio: 0o755} {
		must(t, os.Chmod(r.radice+p, modo))
		if out, err := r.posa(r.programmi); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if fi, err := os.Stat(r.radice + p); err != nil || fi.Mode().Perm() == modo {
			t.Errorf("%s: permessi %v %v", p, fi.Mode(), err)
		}
	}

	// Con un ricambio in corso la posa aspetta, e se non finisce si rifiuta senza cambiare niente.
	must(t, os.WriteFile(filepath.Join(r.programmi, "negoziofinto"), []byte("#!/bin/sh\n# nuovo\n"), 0o755))
	libera, err := prendiLucchetto(r.radice + fileLucchetto)
	must(t, err)
	r.env = append(r.env, "POSA_ATTESA=1")
	prima := impronta(t, r.radice)
	if out, err := r.posa("--avvia", r.programmi); err == nil || !strings.Contains(out, "RIFIUTO: il ricambio in corso") || impronta(t, r.radice) != prima {
		t.Errorf("con un ricambio in corso: %v\n%s", err, out)
	}
	r.env = append(r.env, "POSA_ATTESA=30")
	time.AfterFunc(500*time.Millisecond, libera)
	if out, err := r.posa("--avvia", r.programmi); err != nil || !strings.Contains(out, "aspetto che finisca") {
		t.Errorf("finito il ricambio: %v\n%s", err, out)
	}
	must(t, os.Remove(filepath.Join(r.finti, "log")))

	// Di nuovo, uguale: niente ricambio, la configurazione resta. Con un programma nuovo a demo accesa: si azzera.
	must(t, os.WriteFile(r.radice+configurazione, []byte("demo = si\ndemo_ricambio = 5h\n"), 0o644))
	if out, err = r.posa("--avvia", r.programmi); err != nil || strings.Contains(r.log(), "demo-ricambio subito") {
		t.Errorf("rilanciata uguale: %v\n%s", err, out)
	}
	if d, _ := durataDi(r.radice + configurazione); d != 5*time.Hour {
		t.Errorf("la posa ha riscritto la configurazione: %v", d)
	}
	must(t, os.WriteFile(filepath.Join(r.programmi, "gestrip"), []byte("#!/bin/sh\n# nuovo\n"), 0o755))
	if out, err = r.posa("--avvia", r.programmi); err != nil || !strings.Contains(r.log(), "demo-ricambio subito") {
		t.Errorf("programma nuovo: %v\n%s", err, out)
	}

	// Interrotta: i programmi nuovi sono al loro posto ma la demo non risponde. Il segno resta, e la posa dopo la finisce anche
	// se non cambia più nessun file.
	ricambio := filepath.Join(r.programmi, "demo-ricambio")
	must(t, os.WriteFile(ricambio, []byte("#!/bin/sh\n[ \"$1\" != rete ] || exit 1\n[ -e \"$F/risponde\" ] || exit 1\necho \"finita $*\" >>\"$F/log\"\n"), 0o755))
	if out, err = r.posa("--avvia", r.programmi); err == nil {
		t.Errorf("la demo non risponde e la posa dice di sì:\n%s", out)
	}
	if _, err := os.Lstat(incompiuta); err != nil {
		t.Errorf("il segno della posa interrotta: %v", err)
	}
	r.metti(t, "risponde", "")
	if out, err = r.posa("--avvia", r.programmi); err != nil || !strings.Contains(r.log(), "finita subito") {
		t.Errorf("ripresa della posa: %v\n%s", err, out)
	}
	if _, err := os.Lstat(incompiuta); err == nil {
		t.Error("il segno è rimasto dopo la ripresa")
	}
	// Il segno c'è già mentre si cambia il primo programma.
	must(t, os.WriteFile(filepath.Join(r.programmi, "gestrip"), []byte("#!/bin/sh\n# ancora\n"), 0o755))
	must(t, os.WriteFile(filepath.Join(r.finti, "chown"), []byte("#!/bin/sh\nexit 1\n"), 0o755))
	if out, err = r.posa("--avvia", r.programmi); err == nil {
		t.Errorf("chown fallito e la posa dice di sì:\n%s", out)
	}
	if _, err := os.Lstat(incompiuta); err != nil {
		t.Errorf("programmi in cambiamento senza il segno: %v", err)
	}
	if resti, _ := filepath.Glob(r.radice + radice + "/.posa-demo.*"); len(resti) != 0 {
		t.Errorf("temporanei rimasti: %v", resti)
	}
	// Di tutto quello che systemctl si è sentito chiedere, del negozio c'è solo la domanda.
	for _, l := range strings.Split(strings.TrimSpace(r.log()), "\n") {
		if strings.Contains(l, "gestrip.service") && l != "show -p LoadState --value gestrip.service" {
			t.Errorf("comando sul negozio: %q", l)
		}
	}
}

// Quello che root esegue o riscrive deve essere suo e solo suo: una posa vecchia lasciata aperta all'utente della demo si rifiuta
// prima di toccare niente.
func TestPosaVuoleFileDiRoot(t *testing.T) {
	nomi := []string{"/opt/gestrip-demo", radice, "/etc/gestrip-demo", configurazione, fileLucchetto, radice + "/gestrip", radice + "/negoziofinto",
		radice + "/demo-ricambio", "/etc/systemd/system/" + servizio, "/etc/systemd/system/gestrip-demo-ricambio.timer",
		`/etc/systemd/system/var-lib-gestrip\x2ddemo.mount`}
	for _, p := range nomi {
		for _, come := range []string{"gruppo", "tutti", "altro utente", "collegamento"} {
			r := nuovaRadiceDiPosa(t)
			if out, err := r.posa(r.programmi); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			vero := r.radice + p
			fi, err := os.Lstat(vero)
			must(t, err)
			switch come {
			case "gruppo":
				must(t, os.Chmod(vero, fi.Mode().Perm()|0o020))
			case "tutti":
				must(t, os.Chmod(vero, fi.Mode().Perm()|0o002))
			case "altro utente":
				r.metti(t, "non-di-root", p+"\n")
			case "collegamento":
				must(t, os.Rename(vero, vero+".vero"))
				must(t, os.Symlink(vero+".vero", vero))
			}
			must(t, os.WriteFile(filepath.Join(r.programmi, "gestrip"), []byte("#!/bin/sh\n# nuovo\n"), 0o755))
			_ = os.Remove(filepath.Join(r.finti, "log"))
			prima := impronta(t, r.radice)
			if out, err := r.posa(r.programmi); err == nil || !strings.Contains(out, "RIFIUTO: "+p+" è ") || impronta(t, r.radice) != prima ||
				strings.Contains(r.log(), "chown") {
				t.Errorf("%s, %s: %v\n%s", p, come, err, out)
			}
		}
	}
}

// Due pose insieme: la seconda si rifiuta, anche quando la prima ha già lasciato il lucchetto del ricambio.
func TestDuePoseInsieme(t *testing.T) {
	r := nuovaRadiceDiPosa(t)
	if out, err := r.posa(r.programmi); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	r.password(t, 0o400)
	// La prima posa è dentro «subito», con il lucchetto del ricambio già lasciato: ne parte una seconda.
	seconda := "bash " + filepath.Join(deployDemo, "posa-demo.sh") + ` "$NUOVI" >"$F/seconda" 2>&1; echo "seconda: $?" >>"$F/log"`
	must(t, os.WriteFile(filepath.Join(r.programmi, "demo-ricambio"), []byte("#!/bin/sh\n[ \"$1\" = subito ] || exit 1\n"+seconda+"\n"), 0o755))
	r.env = append(r.env, "NUOVI="+r.programmi)
	out, err := r.posa("--avvia", r.programmi)
	detto, _ := os.ReadFile(filepath.Join(r.finti, "seconda"))
	if err != nil || !strings.Contains(r.log(), "seconda: 1") || !strings.Contains(string(detto), "un'altra posa") {
		t.Errorf("%v\n%s\nseconda: %s\nregistro: %s", err, out, detto, r.log())
	}
}

// Una traccia qualunque di un negozio, o un dubbio, e la posa si rifiuta prima di cambiare qualunque cosa.
func TestPosaRifiutaIlNegozio(t *testing.T) {
	crea := func(p string) func(*testing.T, *radiceDiPosa) {
		return func(t *testing.T, r *radiceDiPosa) {
			must(t, os.MkdirAll(filepath.Dir(r.radice+p), 0o755))
			must(t, os.WriteFile(r.radice+p, nil, 0o600))
		}
	}
	for nome, prepara := range map[string]func(*testing.T, *radiceDiPosa){
		"database del negozio": crea("/var/lib/gestrip/gestrip.db"),
		"cartella dei dati vuota": func(t *testing.T, r *radiceDiPosa) {
			must(t, os.Mkdir(r.radice+"/var/lib/gestrip", 0o700))
		},
		"dati su un altro disco": func(t *testing.T, r *radiceDiPosa) {
			must(t, os.Symlink("/altrove-che-non-c-e", r.radice+"/var/lib/gestrip"))
		},
		"programma":              crea("/opt/gestrip/current"),
		"configurazione":         crea("/etc/gestrip/apparecchio.conf"),
		"unità in /etc":          crea("/etc/systemd/system/gestrip.service"),
		"unità in /usr/lib":      crea("/usr/lib/systemd/system/gestrip.service"),
		"unità in /run":          crea("/run/systemd/system/gestrip.service"),
		"unità solo in systemd":  func(t *testing.T, r *radiceDiPosa) { r.metti(t, "carico", "loaded\n") },
		"systemd non risponde":   func(t *testing.T, r *radiceDiPosa) { r.metti(t, "muto", "") },
		"systemd risponde vuoto": func(t *testing.T, r *radiceDiPosa) { r.metti(t, "carico", "\n") },
		"utente gestrip": func(t *testing.T, r *radiceDiPosa) {
			r.metti(t, "passwd", "gestrip:x:997:997::/nonexistent:/usr/sbin/nologin\n")
		},
		"manca un programma": func(t *testing.T, r *radiceDiPosa) { must(t, os.Remove(filepath.Join(r.programmi, "negoziofinto"))) },
	} {
		t.Run(nome, func(t *testing.T) {
			r := nuovaRadiceDiPosa(t)
			prepara(t, r)
			prima := impronta(t, r.radice)
			out, err := r.posa("--avvia", r.programmi)
			var ee *exec.ExitError
			if !errors.As(err, &ee) || ee.ExitCode() != 1 || !strings.Contains(out, "RIFIUTO") {
				t.Fatalf("%v\n%s", err, out)
			}
			if dopo := impronta(t, r.radice); dopo != prima {
				t.Errorf("la radice è cambiata:\n%s\n%s", prima, dopo)
			}
			for _, l := range strings.Split(strings.TrimSpace(r.log()), "\n") {
				if l != "" && !strings.HasPrefix(l, "show ") {
					t.Errorf("comando dopo un rifiuto: %q", l)
				}
			}
		})
	}
	r := nuovaRadiceDiPosa(t)
	r.env = append(r.env, "POSA_UID=1000")
	if out, err := r.posa(r.programmi); err == nil {
		t.Errorf("posa senza root:\n%s", out)
	}
	if _, err := r.posa(); fmt.Sprint(err) != "exit status 2" {
		t.Errorf("senza cartella: %v", err)
	}
}
