package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/L0cutus/gestrip/internal/apparecchio"
)

// deploy/posa.sh (slice 225a) in una radice finta (POSA_RADICE) con comandi finti: systemctl, useradd, getent e
// runuser registrano e rispondono da file; chown non cambia niente (da non root non si può) e scrive il proprietario,
// per numero di inode (una rinomina lo tiene), in un registro che il finto stat legge (root:root se non c'è: la posa
// gira da root), con i permessi veri. systemctl show (NeedDaemonReload) risponde «no», salvo le righe «risposta unità» del
// file show (yes, vuota, errore: scrive yes ed esce con 1), che un daemon-reload riuscito svuota; se c'è il file
// reload-rotto il daemon-reload fallisce una volta e quel file diventa show.
var finti = map[string]string{
	"systemctl": `echo "$*" >>"$F/systemctl.log"; s="$F/stato"; for u; do :; done
case $1 in
is-enabled) if grep -qx "masked $2" "$s"; then echo masked; elif grep -qx "enabled $2" "$s"; then echo enabled; else exit 1; fi;;
is-active) if grep -qx "active $2" "$s"; then echo active; else echo inactive; exit 3; fi;;
enable) echo "enabled $u" >>"$s"; if [ "$2" = --now ]; then echo "active $u" >>"$s"; fi;;
start) echo "active $u" >>"$s";; mask) echo "masked $2" >>"$s";;
show) [ "$*" = "show -p NeedDaemonReload --value $u" ] || exit 9
	r=$(awk -v u="$u" '$2==u{r=$1} END{print r}' "$F/show")
	case $r in "") echo no;; vuota) ;; errore) echo yes; exit 1;; *) echo "$r";; esac;;
daemon-reload) if [ -e "$F/reload-rotto" ]; then mv "$F/reload-rotto" "$F/show"; exit 1; fi; : >"$F/show";;
esac`,
	"useradd": `echo "$*" >>"$F/useradd.log"; for u; do :; done
echo "$u:x:998:998::/nonexistent:/usr/sbin/nologin" >>"$F/passwd"; echo "$u:x:998:" >>"$F/group"`,
	"getent":  `grep "^$2:" "$F/$1"`,
	"runuser": `echo "$*" >>"$F/runuser.log"; [ "$1 $2 $3" = "-u gestrip --" ] || exit 9; shift 3; exec "$@"`,
	"chown":   `[ "$1" = -R ] && shift; printf '%s\t%s\n' "$1" "$(command stat -c %i -- "$3")" >>"$F/proprietari"`,
	"stat": `o=$(awk -F'\t' -v i="$(command stat -c %i -- "$4")" '$2==i{o=$1} END{print o}' "$F/proprietari")
printf '%s:%s\n' "${o:-root:root}" "$(command stat -c %a -- "$4")"`,
}

// radiceFinta prepara radice, comandi e una versione da posare (bin/gestrip che dice 1.2.3, un file non eseguibile).
// f è la cartella dei finti (registri e log).
type radiceFinta struct{ radice, f, versione string }

func nuovaRadice(t *testing.T) (radiceFinta, []string) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("bash non c'è")
	}
	d := t.TempDir()
	r := radiceFinta{filepath.Join(d, "radice"), filepath.Join(d, "finti"), filepath.Join(d, "1.2.3")}
	for _, c := range []string{r.radice + "/opt", r.radice + "/var/lib", r.radice + "/etc/systemd/system", r.f, r.versione + "/bin"} {
		must(t, os.MkdirAll(c, 0o755))
	}
	env := append(os.Environ(), "F="+r.f, "POSA_RADICE="+r.radice, "POSA_UID=0", "POSA_SALUTE=127.0.0.1:1", "POSA_ATTESA=0")
	for nome, corpo := range finti {
		must(t, os.WriteFile(filepath.Join(r.f, nome), []byte("#!/bin/sh\n"+corpo+"\n"), 0o755))
		env = append(env, "POSA_"+strings.ToUpper(nome)+"="+filepath.Join(r.f, nome))
	}
	for _, n := range []string{"stato", "show", "passwd", "group", "proprietari", "systemctl.log", "useradd.log", "runuser.log"} {
		r.scrivi(t, filepath.Join(r.f, n), "", 0o600)
	}
	r.scrivi(t, r.versione+"/bin/gestrip", "#!/bin/sh\nprintf '1.2.3\\nsa: x\\n'\n", 0o700)
	r.scrivi(t, r.versione+"/LEGGIMI", "x", 0o600)
	return r, env
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (r radiceFinta) scrivi(t *testing.T, p, testo string, modo fs.FileMode) {
	t.Helper()
	must(t, os.WriteFile(p, []byte(testo), modo))
	must(t, os.Chmod(p, modo))
}

// cartella crea p nella radice con modo e, nel registro, il proprietario chi.
func (r radiceFinta) cartella(t *testing.T, p string, modo fs.FileMode, chi string) {
	t.Helper()
	must(t, os.MkdirAll(r.radice+p, 0o755))
	must(t, os.Chmod(r.radice+p, modo))
	r.proprietario(t, p, chi)
}

func (r radiceFinta) proprietario(t *testing.T, p, chi string) {
	t.Helper()
	fi, err := os.Lstat(r.radice + p)
	must(t, err)
	f, err := os.OpenFile(filepath.Join(r.f, "proprietari"), os.O_APPEND|os.O_WRONLY, 0)
	must(t, err)
	_, err = fmt.Fprintf(f, "%s\t%d\n", chi, fi.Sys().(*syscall.Stat_t).Ino)
	must(t, err)
	must(t, f.Close())
}

func (r radiceFinta) leggi(t *testing.T, n string) string {
	b, err := os.ReadFile(filepath.Join(r.f, n))
	must(t, err)
	return string(b)
}

func posa(t *testing.T, env []string, arg ...string) (string, error) {
	cmd := exec.Command("bash", append([]string{filepath.Join("..", "..", "deploy", "posa.sh")}, arg...)...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// cambiDiSystemctl: le righe del registro di systemctl che cambiano qualcosa, cioè tutte tranne le domande (is-* e show).
func cambiDiSystemctl(log string) []string {
	var cambi []string
	for _, riga := range strings.Split(log, "\n") {
		if riga != "" && !strings.HasPrefix(riga, "is-") && !strings.HasPrefix(riga, "show ") {
			cambi = append(cambi, riga)
		}
	}
	return cambi
}

// fotoDellaRadice: per ogni voce della radice permessi e contenuto (o destinazione del collegamento).
func fotoDellaRadice(t *testing.T, radice string) map[string]string {
	m := map[string]string{}
	must(t, filepath.WalkDir(radice, func(p string, d fs.DirEntry, err error) error {
		must(t, err)
		fi, _ := d.Info()
		v := fi.Mode().String()
		if d.Type()&fs.ModeSymlink != 0 {
			l, _ := os.Readlink(p)
			v += " -> " + l
		} else if fi.Mode().IsRegular() {
			b, _ := os.ReadFile(p)
			v += " " + string(b)
		}
		m[strings.TrimPrefix(p, radice)] = v
		return nil
	}))
	return m
}

// La drop-in di logind com'è scritta da posa.sh.
const logindAtteso = `-rw-r--r-- # Scritto da posa.sh (GestRip): il PC del negozio non va mai in sospensione.
[Login]
HandleSuspendKey=ignore
HandleHibernateKey=ignore
HandleLidSwitch=ignore
HandleLidSwitchExternalPower=ignore
HandleLidSwitchDocked=ignore
IdleAction=ignore
`

func TestPosaDueVolte(t *testing.T) {
	r, env := nuovaRadice(t)
	// Una cartella «estratta» (il nome non è una versione: vale quello che dice il programma) con un secondo eseguibile.
	estratta := filepath.Join(filepath.Dir(r.versione), "estratta")
	must(t, os.Rename(r.versione, estratta))
	r.scrivi(t, estratta+"/bin/aiuto", "#!/bin/sh\n", 0o700)
	out, err := posa(t, env, estratta)
	if err != nil {
		t.Fatalf("prima posa: %v\n%s", err, out)
	}
	foto := fotoDellaRadice(t, r.radice)
	for p, voluto := range map[string]string{
		"/opt/gestrip/current": "Lrwxrwxrwx -> releases/1.2.3", "/opt/gestrip/releases/1.2.3/LEGGIMI": "-rw-r--r-- x",
		"/opt/gestrip/releases/1.2.3/bin/gestrip": "-rwxr-xr-x", "/opt/gestrip/releases/1.2.3/bin/aiuto": "-rwxr-xr-x",
		"/opt/gestrip/releases/1.2.3": "drwxr-xr-x", "/opt/gestrip/releases/1.2.3/bin": "drwxr-xr-x",
		"/etc/systemd/logind.conf.d": "drwxr-xr-x", "/etc/gestrip/apparecchio.conf": "-rw-r--r--",
		"/var/lib/gestrip": "drwxr-x---", "/var/lib/gestrip/scambio": "drwx------", "/var/lib/gestrip-scambio": "drwxr-xr-x",
		"/etc/systemd/system/gestrip.service": "-rw-r--r--",
	} {
		if foto[p] != voluto && !strings.HasPrefix(foto[p], voluto+" ") {
			t.Errorf("%s: %q, voluto %q", p, foto[p], voluto)
		}
	}
	if foto["/etc/systemd/logind.conf.d/gestrip.conf"] != logindAtteso {
		t.Errorf("logind: %q", foto["/etc/systemd/logind.conf.d/gestrip.conf"])
	}
	if !strings.Contains(foto["/etc/gestrip/apparecchio.conf"], "\naggiornamenti_canale = stabile\n") {
		t.Errorf("apparecchio.conf: %q", foto["/etc/gestrip/apparecchio.conf"])
	}
	if u := r.leggi(t, "useradd.log"); u != "--system --user-group --no-create-home --home-dir /nonexistent "+
		"--shell /usr/sbin/nologin --comment GestRip gestrip\n" {
		t.Errorf("useradd: %q", u)
	}
	if !strings.Contains(out, "posa: gestrip versione (utente gestrip): 1.2.3\n") {
		t.Errorf("manca la versione finale:\n%s", out)
	}
	// runuser solo come gestrip: la versione nella temporanea e poi quella di current.
	ru := strings.Split(strings.TrimSuffix(r.leggi(t, "runuser.log"), "\n"), "\n")
	if len(ru) != 2 || !regexp.MustCompile(`^-u gestrip -- `+regexp.QuoteMeta(r.radice)+
		`/opt/gestrip/releases/\.posa\.tmp-[A-Za-z0-9]{6}/bin/gestrip versione$`).MatchString(ru[0]) ||
		ru[1] != "-u gestrip -- "+r.radice+"/opt/gestrip/current/bin/gestrip versione" {
		t.Errorf("runuser: %q", ru)
	}
	log := r.leggi(t, "systemctl.log")
	for _, riga := range []string{"daemon-reload", "enable gestrip.service", "enable --now gestrip-scambio.path",
		"enable --now gestrip-notte.timer", "mask sleep.target"} {
		if !strings.Contains(log, riga+"\n") {
			t.Errorf("systemctl non ha avuto %q:\n%s", riga, log)
		}
	}
	// Senza --avvia gestrip.service non parte, e la posa dice come continuare.
	if strings.Contains(log, "--now gestrip.service") || strings.Contains(log, "start gestrip.service") {
		t.Errorf("gestrip.service avviato senza --avvia:\n%s", log)
	}
	for _, s := range []string{"gestrip.service abilitato, non avviato", "docs/guida-import.md", "capitolo 11",
		"sudo systemctl start gestrip"} {
		if !strings.Contains(out, s) {
			t.Errorf("manca %q:\n%s", s, out)
		}
	}
	// Una configurazione scritta dal tecnico non si tocca; la seconda posa non cambia niente, non chiama useradd e non
	// accende di nuovo.
	r.scrivi(t, r.radice+"/etc/gestrip/apparecchio.conf", "indirizzo_interno = https://negozio.example\n", 0o644)
	foto = fotoDellaRadice(t, r.radice)
	must(t, os.WriteFile(filepath.Join(r.f, "runuser.log"), nil, 0o600))
	out, err = posa(t, env, estratta)
	if err != nil || !strings.Contains(out, "già fatto") || !strings.Contains(out, "niente da fare") {
		t.Fatalf("seconda posa: %v\n%s", err, out)
	}
	if dopo := fotoDellaRadice(t, r.radice); !maps.Equal(foto, dopo) {
		t.Errorf("la seconda posa ha cambiato qualcosa:\nprima %v\ndopo  %v", foto, dopo)
	}
	if cambi := cambiDiSystemctl(strings.TrimPrefix(r.leggi(t, "systemctl.log"), log)); len(cambi) != 0 {
		t.Errorf("seconda posa: systemctl %q", cambi)
	}
	if n := strings.Count(r.leggi(t, "useradd.log"), "\n"); n != 1 {
		t.Errorf("useradd chiamato %d volte", n)
	}
	// Con il conf che c'è già, si controlla che gestrip lo legga; la versione di current una volta.
	if ru := r.leggi(t, "runuser.log"); ru != "-u gestrip -- test -r "+r.radice+"/etc/gestrip/apparecchio.conf\n"+
		"-u gestrip -- "+r.radice+"/opt/gestrip/current/bin/gestrip versione\n" {
		t.Errorf("runuser alla seconda posa: %q", ru)
	}
}

// Il ramo BINARIO: il solo programma diventa releases/<versione>/bin/gestrip 0755; rilanciata, già fatto; un binario
// diverso con lo stesso numero si rifiuta.
func TestPosaBinario(t *testing.T) {
	r, env := nuovaRadice(t)
	bin := r.versione + "/bin/gestrip"
	out, err := posa(t, env, bin)
	foto := fotoDellaRadice(t, r.radice)
	if err != nil || !strings.HasPrefix(foto["/opt/gestrip/releases/1.2.3/bin/gestrip"], "-rwxr-xr-x ") ||
		foto["/opt/gestrip/current"] != "Lrwxrwxrwx -> releases/1.2.3" || foto["/opt/gestrip/releases/1.2.3/LEGGIMI"] != "" {
		t.Fatalf("%v\n%s\n%v", err, out, foto)
	}
	if out, err = posa(t, env, bin); err != nil || !strings.Contains(out, "uguale a "+bin) || !strings.Contains(out, "niente da fare") {
		t.Errorf("seconda posa: %v\n%s", err, out)
	}
	altro := filepath.Join(filepath.Dir(r.versione), "altro")
	r.scrivi(t, altro, "#!/bin/sh\n# un altro programma\nprintf '1.2.3\\n'\n", 0o755)
	out, err = posa(t, env, altro)
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 || !strings.Contains(out, "RIFIUTO") || !strings.Contains(out, "non è un aggiornamento") {
		t.Errorf("binario diverso: %v\n%s", err, out)
	}
	if dopo := fotoDellaRadice(t, r.radice); !maps.Equal(foto, dopo) {
		t.Errorf("il rifiuto ha cambiato qualcosa")
	}
}

// Con GestRip già installato e il file di configurazione tolto, la posa si rifiuta e non ne scrive uno quasi vuoto, che nasconderebbe il
// guasto (slice 292, D-298): né se current è a posto, né se punta nel vuoto. Rimesso il file, passa.
func TestPosaSenzaConfigurazione(t *testing.T) {
	r, env := nuovaRadice(t)
	if out, err := posa(t, env, r.versione); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	conf, via := r.radice+"/etc/gestrip/apparecchio.conf", filepath.Join(r.f, "via")
	must(t, os.Rename(conf, via))
	rifiutata := func(quando string) {
		t.Helper()
		foto := fotoDellaRadice(t, r.radice)
		out, err := posa(t, env, r.versione)
		if err == nil || !strings.Contains(out, "RIFIUTO: /etc/gestrip/apparecchio.conf manca") || !strings.Contains(out, "Rimetti la copia che hai messo da parte;") {
			t.Errorf("%s: %v\n%s", quando, err, out)
		}
		if !maps.Equal(foto, fotoDellaRadice(t, r.radice)) {
			t.Errorf("%s: il rifiuto ha cambiato qualcosa", quando)
		}
	}
	rifiutata("current a posto")
	rilascio := r.radice + "/opt/gestrip/releases/1.2.3"
	must(t, os.Rename(rilascio, rilascio+"-via"))
	rifiutata("current nel vuoto")
	must(t, os.Rename(rilascio+"-via", rilascio))
	must(t, os.Rename(via, conf))
	if out, err := posa(t, env, r.versione); err != nil {
		t.Errorf("con il file rimesso: %v\n%s", err, out)
	}
}

// inventario: OPS-15
// Con --avvia gestrip.service parte; un'unità riscritta mentre il servizio è attivo dà l'avviso.
func TestPosaAvvia(t *testing.T) {
	r, env := nuovaRadice(t)
	// La path abilitata ma non attiva va comunque avviata.
	r.scrivi(t, filepath.Join(r.f, "stato"), "enabled gestrip-scambio.path\n", 0o600)
	indirizzo, _ := saluteFinta(t, []risposta{{}})
	out, err := posa(t, append(env, "POSA_SALUTE="+indirizzo), "--avvia", r.versione)
	if err != nil || !strings.Contains(r.leggi(t, "systemctl.log"), "enable --now gestrip.service\n") ||
		!strings.Contains(r.leggi(t, "systemctl.log"), "enable --now gestrip-scambio.path\n") ||
		!strings.Contains(out, "gestrip.service è attivo ma GestRip non risponde ancora") {
		t.Fatalf("%v\n%s\n%s", err, out, r.leggi(t, "systemctl.log"))
	}
	r.scrivi(t, r.radice+"/etc/systemd/system/gestrip.service", "vecchia\n", 0o644)
	if out, err = posa(t, env, r.versione); err != nil || !strings.Contains(out, "vale dal prossimo riavvio del servizio") {
		t.Errorf("%v\n%s", err, out)
	}
}

// inventario: OPS-15
// Alla fine la posa dice se GestRip lavora, non solo se il servizio è acceso (slice 287, voce 78): smette di chiedere solo con «ok», se
// no decide l'ultima risposta. L'uscita resta 0.
func TestPosaDiceSeLavora(t *testing.T) {
	const lavora, fermo, muto, altro = "stato: GestRip lavora (gestrip.service attivo e risponde)",
		"ma GestRip NON lavora: è fermo o non riesce a leggere i dati. Il motivo: journalctl -u gestrip",
		"ma GestRip non risponde ancora", "risponde qualcosa che non è GestRip"
	esiti := []string{lavora, fermo, muto, altro}
	ko, ok := risposta{503, "unavailable"}, risposta{200, "ok"}
	for _, c := range []struct {
		nome     string
		risposte []risposta // una per domanda; l'ultima resta
		attesa   string
		vuole    string
		domande  int // -1: più di una
	}{
		{"ok", []risposta{ok}, "30", lavora, 1},
		{"unavailable e poi ok", []risposta{ko, ko, ok}, "30", lavora, 3},
		{"muto e poi ok", []risposta{{}, ok}, "30", lavora, 2},
		{"altro e poi ok", []risposta{{404, "pagina"}, ok}, "30", lavora, 2},
		{"unavailable", []risposta{ko}, "0", fermo, 1},
		{"muto", []risposta{{}}, "0", muto, 1},
		{"altro", []risposta{{200, "ok ma non è GestRip"}}, "0", altro, 1},
		{"altro che finisce con ok", []risposta{{200, "pagina\n\nok"}}, "0", altro, 1},
		{"ok con 503", []risposta{{503, "ok"}}, "0", altro, 1},
		{"unavailable con 200", []risposta{{200, "unavailable"}}, "0", altro, 1},
		{"ok con un byte zero", []risposta{{200, "o\x00k"}}, "0", altro, 1},
		{"unavailable e poi muto", []risposta{ko, {}}, "5", fermo, -1},
		{"unavailable e poi altro", []risposta{ko, {404, "pagina"}}, "5", altro, -1},
		{"altro e poi unavailable", []risposta{{404, "pagina"}, ko}, "5", fermo, -1},
	} {
		for _, acceso := range []bool{false, true} { // acceso: lavorava già, e la posa si rilancia senza --avvia
			t.Run(fmt.Sprintf("%s, già acceso %v", c.nome, acceso), func(t *testing.T) {
				t.Parallel()
				r, env := nuovaRadice(t)
				indirizzo, domande := saluteFinta(t, c.risposte)
				arg := []string{"--avvia", r.versione}
				if acceso {
					r.scrivi(t, filepath.Join(r.f, "stato"), "enabled gestrip.service\nactive gestrip.service\n", 0o600)
					arg = arg[1:]
				}
				out, err := posa(t, append(env, "POSA_SALUTE="+indirizzo, "POSA_ATTESA="+c.attesa), arg...)
				if err != nil || !strings.Contains(out, "posa: aspetto che GestRip risponda (al più 60 secondi)\n") {
					t.Fatalf("%v\n%s", err, out)
				}
				for _, e := range esiti {
					if strings.Contains(out, e) != (e == c.vuole) {
						t.Errorf("«%s» detto %v:\n%s", e, e != c.vuole, out)
					}
				}
				if n := int(domande.Load()); n != c.domande && (c.domande >= 0 || n < 2) {
					t.Errorf("domande %d, volute %d", n, c.domande)
				}
			})
		}
	}
	// Un server che risponde e non chiude la connessione: la risposta vale. Una senza intestazioni non è GestRip.
	for detta, vuole := range map[string]string{"HTTP/1.0 200 OK\r\nContent-Length: 2\r\n\r\nok": lavora, "ok": altro} {
		r, env := nuovaRadice(t)
		l, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		t.Cleanup(func() { _ = l.Close() })
		go func() {
			c, err := l.Accept()
			if err != nil {
				return
			}
			t.Cleanup(func() { _ = c.Close() })
			_, _ = c.Write([]byte(detta))
		}()
		out, err := posa(t, append(env, "POSA_SALUTE="+l.Addr().String()), "--avvia", r.versione)
		if err != nil || !strings.Contains(out, vuole) {
			t.Errorf("connessione aperta, %q: %v\n%s", detta, err, out)
		}
	}
	// In riavvio o fallito, senza --avvia: non è una prima installazione, quindi niente «metti i dati».
	for _, stato := range []string{"activating", "failed"} {
		r, env := nuovaRadice(t)
		r.scrivi(t, filepath.Join(r.f, "systemctl"), "#!/bin/sh\n"+strings.Replace(finti["systemctl"], "is-active) ",
			`is-active) if [ "$2" = gestrip.service ]; then echo `+stato+`; exit 3; fi; `, 1)+"\n", 0o755)
		out, err := posa(t, env, r.versione)
		if err != nil || !strings.Contains(out, "stato: gestrip.service "+stato+": controlla con journalctl -u gestrip") || strings.Contains(out, "metti i dati") {
			t.Errorf("%s: %v\n%s", stato, err, out)
		}
	}
	// Spento, non si chiede niente. Spento mentre si aspettava: lo dice lo stato del servizio.
	r, env := nuovaRadice(t)
	indirizzo, domande := saluteFinta(t, []risposta{ok})
	env = append(env, "POSA_SALUTE="+indirizzo)
	if out, err := posa(t, env, r.versione); err != nil || domande.Load() != 0 || strings.Contains(out, "aspetto") || !strings.Contains(out, "abilitato, non avviato") {
		t.Errorf("spento: %v, domande %d\n%s", err, domande.Load(), out)
	}
	r, env = nuovaRadice(t)
	r.scrivi(t, filepath.Join(r.f, "systemctl"), "#!/bin/sh\n"+strings.Replace(finti["systemctl"], "is-active) ",
		`is-active) if [ "$2" = gestrip.service ] && [ -e "$F/chiesto" ]; then echo failed; exit 3; fi; `, 1)+"\n", 0o755)
	indirizzo, _ = saluteFinta(t, []risposta{{503, "unavailable"}}, filepath.Join(r.f, "chiesto"))
	out, err := posa(t, append(env, "POSA_SALUTE="+indirizzo), "--avvia", r.versione)
	if err != nil || !strings.Contains(out, "stato: gestrip.service failed: controlla con journalctl -u gestrip") || strings.Contains(out, "ATTENZIONE") {
		t.Errorf("morto nell'attesa: %v\n%s", err, out)
	}
}

// risposta di /healthz; codice 0: la connessione si chiude senza rispondere.
type risposta struct {
	codice int
	corpo  string
}

// saluteFinta è un server su 127.0.0.1 che dà quelle risposte in ordine e conta le domande. segno: un file da creare alla prima.
func saluteFinta(t *testing.T, risposte []risposta, segno ...string) (string, *atomic.Int32) {
	t.Helper()
	n := new(atomic.Int32)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		i := int(n.Add(1)) - 1
		for _, f := range segno {
			if err := os.WriteFile(f, nil, 0o600); err != nil {
				t.Error(err)
			}
		}
		x := risposte[min(i, len(risposte)-1)]
		if r.Method != http.MethodGet || r.URL.Path != "/healthz" || r.Host != r.Context().Value(http.LocalAddrContextKey).(net.Addr).String() {
			t.Errorf("domanda %s %s a %s", r.Method, r.URL.Path, r.Host)
		}
		if x.codice == 0 {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(x.codice)
		_, _ = w.Write([]byte(x.corpo))
	}))
	t.Cleanup(s.Close)
	return s.Listener.Addr().String(), n
}

// Un PC già posato con l'unità dell'aiutante di prima della D-239 (User=root): la posa rilanciata con la stessa versione
// la riscrive uguale a deploy/ e poi ricarica systemd una volta sola; nient'altro cambia. È la strada con cui la
// correzione arriva alle macchine già installate: gestrip aggiorna non tocca le unità.
func TestPosaRiscriveLAiutanteVecchio(t *testing.T) {
	r, env := nuovaRadice(t)
	if out, err := posa(t, env, r.versione); err != nil {
		t.Fatalf("prima posa: %v\n%s", err, out)
	}
	const nome = "/etc/systemd/system/gestrip-scambio.service"
	voluta, err := os.ReadFile(filepath.Join("..", "..", "deploy", "gestrip-scambio.service"))
	must(t, err)
	vecchia := strings.Replace(string(voluta), "Type=oneshot\n", "Type=oneshot\nUser=root\n", 1)
	if vecchia == string(voluta) {
		t.Fatal("l'unità vecchia non si distingue dalla nuova")
	}
	foto := fotoDellaRadice(t, r.radice)
	r.scrivi(t, r.radice+nome, vecchia, 0o644)
	r.scrivi(t, filepath.Join(r.f, "systemctl.log"), "", 0o600)
	// Il finto systemctl, prima di registrare, confronta l'unità con quella di deploy/: al daemon-reload deve essere già
	// quella nuova.
	r.scrivi(t, filepath.Join(r.f, "voluta"), string(voluta), 0o600)
	r.scrivi(t, filepath.Join(r.f, "systemctl"), "#!/bin/sh\n[ \"$1\" != daemon-reload ] || cmp -s \"$F/voluta\" \"$POSA_RADICE"+
		nome+"\" || echo 'PRIMA DELLA SCRITTURA' >>\"$F/systemctl.log\"\n"+finti["systemctl"]+"\n", 0o755)
	out, err := posa(t, env, r.versione)
	if err != nil || !strings.Contains(out, nome+": scritto") {
		t.Fatalf("posa rilanciata: %v\n%s", err, out)
	}
	// La foto è quella di prima di rimettere l'unità vecchia: uguale vuol dire unità nuova e tutto il resto (le altre
	// unità, current, la versione) com'era.
	if dopo := fotoDellaRadice(t, r.radice); !maps.Equal(foto, dopo) {
		t.Errorf("non è cambiata solo l'unità:\nprima %v\ndopo  %v", foto, dopo)
	}
	cambi := cambiDiSystemctl(r.leggi(t, "systemctl.log"))
	if len(cambi) != 1 || cambi[0] != "daemon-reload" {
		t.Errorf("systemctl: %q, voluto un solo daemon-reload dopo la scrittura", cambi)
	}
	if n := strings.Count(out, ": scritto\n"); n != 2 { // la riga del passo e quella del riassunto
		t.Errorf("file scritti: %d righe\n%s", n, out)
	}
}

// Le unità che posa.sh installa, nel suo ordine.
var unitàDellaPosa = []string{"gestrip.service", "gestrip-scambio.path", "gestrip-scambio.service",
	"gestrip-notte.service", "gestrip-notte.timer"}

const avvisoRiavvio = "vale dal prossimo riavvio del servizio"

// Le unità su disco sono già giuste ma systemd dice NeedDaemonReload=yes (voce 59, D-241): un solo daemon-reload, dopo
// aver guardato tutte le unità e prima degli enable, e nessun file cambiato. L'avviso del riavvio esce solo se è
// gestrip.service ed era attiva.
func TestPosaRicaricaSeSystemdLoChiede(t *testing.T) {
	type caso struct {
		nome    string
		yes     []string
		attiva  bool // gestrip.service attiva
		scritta string
	}
	casi := []caso{
		{nome: "gestrip.service attiva", yes: unitàDellaPosa[:1], attiva: true},
		{nome: "tutte", yes: unitàDellaPosa, attiva: true},
		{nome: "una da ricaricare e una riscritta", yes: unitàDellaPosa[4:], scritta: "gestrip-scambio.path"},
	}
	for _, u := range unitàDellaPosa {
		casi = append(casi, caso{nome: u + ", gestrip.service ferma", yes: []string{u}})
		if u != "gestrip.service" {
			casi = append(casi, caso{nome: u + ", gestrip.service attiva", yes: []string{u}, attiva: true})
		}
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			r, env := nuovaRadice(t)
			if out, err := posa(t, env, r.versione); err != nil {
				t.Fatalf("prima posa: %v\n%s", err, out)
			}
			foto := fotoDellaRadice(t, r.radice)
			if c.scritta != "" {
				r.scrivi(t, r.radice+"/etc/systemd/system/"+c.scritta, "vecchia\n", 0o644)
			}
			// Lo stato riparte da vuoto (niente abilitato), così si vede il daemon-reload prima degli enable.
			stato := ""
			if c.attiva {
				stato = "active gestrip.service\n"
			}
			r.scrivi(t, filepath.Join(r.f, "stato"), stato, 0o600)
			// Come systemd vero, «yes» anche per l'unità che la posa riscrive: per lei la riga del motivo non deve uscire.
			r.scrivi(t, filepath.Join(r.f, "show"), "yes "+strings.Join(c.yes, "\nyes ")+"\nyes "+c.scritta+"\n", 0o600)
			r.scrivi(t, filepath.Join(r.f, "systemctl.log"), "", 0o600)
			out, err := posa(t, env, r.versione)
			if err != nil {
				t.Fatalf("posa rilanciata: %v\n%s", err, out)
			}
			log := r.leggi(t, "systemctl.log")
			cambi := cambiDiSystemctl(log)
			if strings.Count(log, "daemon-reload\n") != 1 || cambi[0] != "daemon-reload" || !strings.Contains(log, "\nenable ") {
				t.Errorf("systemctl: %q, voluto un solo daemon-reload prima degli enable", cambi)
			}
			if !strings.Contains(out, "posa:   - systemctl daemon-reload\n") {
				t.Errorf("la ricarica manca dal riassunto:\n%s", out)
			}
			if _, dopo, _ := strings.Cut(log, "daemon-reload\n"); strings.Contains(dopo, "show ") {
				t.Errorf("daemon-reload prima di aver guardato tutte le unità:\n%s", log)
			}
			for _, u := range unitàDellaPosa {
				if voluta := slices.Contains(c.yes, u); strings.Contains(out, "posa: "+u+": già uguale su disco, ma systemd") != voluta {
					t.Errorf("%s: riga del motivo, voluta %v:\n%s", u, voluta, out)
				}
			}
			if voluto := c.attiva && slices.Contains(c.yes, "gestrip.service"); strings.Contains(out, avvisoRiavvio) != voluto {
				t.Errorf("avviso del riavvio, voluto %v:\n%s", voluto, out)
			}
			if strings.Contains(out, "è stata riscritta mentre era attiva") {
				t.Errorf("gestrip.service detta riscritta, ma era già uguale:\n%s", out)
			}
			if strings.Contains(log, "restart") {
				t.Errorf("la posa ha riavviato qualcosa:\n%s", log)
			}
			if dopo := fotoDellaRadice(t, r.radice); !maps.Equal(foto, dopo) {
				t.Errorf("file cambiati:\nprima %v\ndopo  %v", foto, dopo)
			}
		})
	}
}

// Se systemctl show fallisce (anche dopo aver scritto «yes») o non risponde niente, la posa prosegue senza ricaricare.
func TestPosaShowSenzaRisposta(t *testing.T) {
	for _, risposta := range []string{"errore", "vuota"} {
		t.Run(risposta, func(t *testing.T) {
			r, env := nuovaRadice(t)
			if out, err := posa(t, env, "--avvia", r.versione); err != nil {
				t.Fatalf("prima posa: %v\n%s", err, out)
			}
			r.scrivi(t, filepath.Join(r.f, "show"), risposta+" "+strings.Join(unitàDellaPosa, "\n"+risposta+" ")+"\n", 0o600)
			r.scrivi(t, filepath.Join(r.f, "systemctl.log"), "", 0o600)
			out, err := posa(t, env, r.versione)
			if err != nil || !strings.Contains(out, "niente da fare") || strings.Contains(out, avvisoRiavvio) {
				t.Errorf("%v\n%s", err, out)
			}
			log := r.leggi(t, "systemctl.log")
			if cambi := cambiDiSystemctl(log); len(cambi) != 0 {
				t.Errorf("systemctl: %q", cambi)
			}
			for _, u := range unitàDellaPosa {
				if !strings.Contains(log, "show -p NeedDaemonReload --value "+u+"\n") {
					t.Errorf("%s: NeedDaemonReload non chiesto", u)
				}
			}
		})
	}
}

// Il difetto della voce 59: la posa scrive gestrip.service e si ferma sul daemon-reload. Il rilancio trova il file uguale
// ma ricarica lo stesso, e ridà l'avviso del riavvio; quello dopo ancora non fa più niente.
func TestPosaInterrottaPrimaDelReload(t *testing.T) {
	r, env := nuovaRadice(t)
	if out, err := posa(t, env, "--avvia", r.versione); err != nil {
		t.Fatalf("prima posa: %v\n%s", err, out)
	}
	foto := fotoDellaRadice(t, r.radice)
	r.scrivi(t, r.radice+"/etc/systemd/system/gestrip.service", "vecchia\n", 0o644)
	r.scrivi(t, filepath.Join(r.f, "reload-rotto"), "yes gestrip.service\n", 0o600)
	out, err := posa(t, env, r.versione)
	var ee *exec.ExitError
	if !errors.As(err, &ee) || strings.Contains(out, "riassunto:") {
		t.Fatalf("la posa non si è fermata sul daemon-reload: %v\n%s", err, out)
	}
	if dopo := fotoDellaRadice(t, r.radice); !maps.Equal(foto, dopo) {
		t.Fatalf("la posa interrotta non ha lasciato l'unità nuova:\nprima %v\ndopo  %v", foto, dopo)
	}
	for _, giro := range []struct {
		nome     string
		ricarica bool
	}{{"rilancio", true}, {"rilancio dopo", false}} {
		r.scrivi(t, filepath.Join(r.f, "systemctl.log"), "", 0o600)
		out, err := posa(t, env, r.versione)
		if err != nil || strings.Contains(out, avvisoRiavvio) != giro.ricarica {
			t.Errorf("%s: %v, avviso voluto %v\n%s", giro.nome, err, giro.ricarica, out)
		}
		var voluti []string
		if giro.ricarica {
			voluti = []string{"daemon-reload"}
		}
		if cambi := cambiDiSystemctl(r.leggi(t, "systemctl.log")); !slices.Equal(cambi, voluti) {
			t.Errorf("%s: systemctl %q, voluto %q", giro.nome, cambi, voluti)
		}
	}
}

// Le temporanee di una posa interrotta si tolgono con una riga di log.
func TestPosaTogliResti(t *testing.T) {
	r, env := nuovaRadice(t)
	r.cartella(t, "/opt/gestrip/releases/.posa.tmp-abc123/bin", 0o755, "root:root")
	r.cartella(t, "/opt/gestrip/releases", 0o755, "root:root")
	r.cartella(t, "/opt/gestrip", 0o755, "root:root")
	r.cartella(t, "/var/lib/gestrip.posa-tmp", 0o700, "root:root")
	must(t, os.Symlink("releases/0.9.0", r.radice+"/opt/gestrip/.current.tmp-posa"))
	out, err := posa(t, env, r.versione)
	if err != nil || strings.Count(out, "resto di una posa interrotta") < 3 {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, p := range []string{"/opt/gestrip/releases/.posa.tmp-abc123", "/var/lib/gestrip.posa-tmp"} {
		if _, err := os.Lstat(r.radice + p); err == nil {
			t.Errorf("%s è rimasta", p)
		}
	}
	if l, _ := os.Readlink(r.radice + "/opt/gestrip/current"); l != "releases/1.2.3" {
		t.Errorf("current -> %q", l)
	}
}

// Ogni rifiuto: uscita 1 (2 per l'uso sbagliato), «RIFIUTO» con il motivo, nessuna unità installata (tranne prima di
// quella mascherata), nessun enable né mask, niente corretto.
func TestPosaRifiuta(t *testing.T) {
	type prep = func(t *testing.T, r radiceFinta)
	utente := func(passwd, group string) prep {
		return func(t *testing.T, r radiceFinta) {
			r.scrivi(t, filepath.Join(r.f, "passwd"), passwd, 0o600)
			r.scrivi(t, filepath.Join(r.f, "group"), group, 0o600)
		}
	}
	gestrip := utente("gestrip:x:998:998::/nonexistent:/usr/sbin/nologin\n", "gestrip:x:998:\n")
	opt := func(t *testing.T, r radiceFinta) {
		gestrip(t, r)
		r.cartella(t, "/opt/gestrip/releases", 0o755, "root:root")
		r.cartella(t, "/opt/gestrip", 0o755, "root:root")
		r.cartella(t, "/etc/gestrip", 0o755, "root:root")
		r.scrivi(t, r.radice+"/etc/gestrip/apparecchio.conf", "", 0o644)
		r.proprietario(t, "/etc/gestrip/apparecchio.conf", "root:root")
	}
	conf := func(modo fs.FileMode, chi string) prep {
		return func(t *testing.T, r radiceFinta) {
			gestrip(t, r)
			r.cartella(t, "/etc/gestrip", 0o755, "root:root")
			r.scrivi(t, r.radice+"/etc/gestrip/apparecchio.conf", "", modo)
			r.proprietario(t, "/etc/gestrip/apparecchio.conf", chi)
		}
	}
	dati := func(t *testing.T, r radiceFinta) {
		gestrip(t, r)
		r.cartella(t, "/var/lib/gestrip/scambio", 0o700, "gestrip:gestrip")
		r.cartella(t, "/var/lib/gestrip", 0o750, "gestrip:gestrip")
	}
	// rilasciata mette in releases/1.2.3 una copia della versione (bin/gestrip 0755) con LEGGIMI testo e modo.
	rilasciata := func(testo string, modo fs.FileMode) prep {
		return func(t *testing.T, r radiceFinta) {
			opt(t, r)
			b, err := os.ReadFile(r.versione + "/bin/gestrip")
			must(t, err)
			r.cartella(t, "/opt/gestrip/releases/1.2.3/bin", 0o755, "root:root")
			must(t, os.Chmod(r.radice+"/opt/gestrip/releases/1.2.3", 0o755))
			r.scrivi(t, r.radice+"/opt/gestrip/releases/1.2.3/bin/gestrip", string(b), 0o755)
			r.scrivi(t, r.radice+"/opt/gestrip/releases/1.2.3/LEGGIMI", testo, modo)
		}
	}
	programma := func(dice string) prep {
		return func(t *testing.T, r radiceFinta) {
			r.scrivi(t, r.versione+"/bin/gestrip", "#!/bin/sh\nprintf '"+dice+"\\n'\n", 0o755)
		}
	}
	for _, c := range []struct {
		nome, uid, motivo string
		prepara           prep
		sorgente          string // "": la versione 1.2.3; altrimenti un nome accanto, o argomenti con «-»
		codice            int    // 0: 1
		primaUnità        bool   // gestrip.service installata prima del rifiuto
	}{
		{nome: "non root", uid: "1000", motivo: "da root"},
		{nome: "uso", motivo: "uso: sudo", sorgente: "--aiuto", codice: 2},
		{nome: "permessi", motivo: "/var/lib/gestrip è gestrip:gestrip:755", prepara: func(t *testing.T, r radiceFinta) {
			gestrip(t, r)
			r.cartella(t, "/var/lib/gestrip", 0o755, "gestrip:gestrip")
		}},
		{nome: "proprietario", motivo: "/var/lib/gestrip è altro:altro:750", prepara: func(t *testing.T, r radiceFinta) {
			r.cartella(t, "/var/lib/gestrip", 0o750, "altro:altro")
		}},
		{nome: "uid non di sistema", motivo: "uid 1001", prepara: utente("gestrip:x:1001:1001::/home/g:/usr/sbin/nologin\n", "gestrip:x:1001:\n")},
		{nome: "uid 0", motivo: "uid 0, atteso fra 1 e 999", prepara: utente("gestrip:x:0:998::/nonexistent:/usr/sbin/nologin\n", "gestrip:x:998:\n")},
		{nome: "gid 0", motivo: "(gid 0)", prepara: utente("gestrip:x:998:0::/nonexistent:/usr/sbin/nologin\n", "gestrip:x:0:\n")},
		{nome: "shell di login", motivo: "shell di login (/bin/bash)", prepara: utente("gestrip:x:998:998::/home/g:/bin/bash\n", "gestrip:x:998:\n")},
		{nome: "gruppo non suo", motivo: "gid 100", prepara: utente("gestrip:x:998:100::/nonexistent:/usr/sbin/nologin\n", "gestrip:x:998:\n")},
		{nome: "gruppo senza utente", motivo: "il gruppo gestrip c'è ma l'utente gestrip no", prepara: utente("", "gestrip:x:998:\n")},
		{nome: "stato è un file", motivo: "/var/lib/gestrip-scambio c'è ma non è una cartella", prepara: func(t *testing.T, r radiceFinta) {
			gestrip(t, r)
			r.scrivi(t, r.radice+"/var/lib/gestrip-scambio", "", 0o644)
		}},
		{nome: "secrets aperta", motivo: "/var/lib/gestrip/secrets è gestrip:gestrip:750", prepara: func(t *testing.T, r radiceFinta) {
			r.cartella(t, "/var/lib/gestrip/secrets", 0o750, "gestrip:gestrip")
			dati(t, r)
		}},
		{nome: "secrets di root", motivo: "/var/lib/gestrip/secrets è root:root:700", prepara: func(t *testing.T, r radiceFinta) {
			r.cartella(t, "/var/lib/gestrip/secrets", 0o700, "root:root")
			dati(t, r)
		}},
		{nome: "secrets è un file", motivo: "/var/lib/gestrip/secrets c'è ma non è una cartella vera", prepara: func(t *testing.T, r radiceFinta) {
			dati(t, r)
			r.scrivi(t, r.radice+"/var/lib/gestrip/secrets", "", 0o600)
		}},
		{nome: "conf scrivibile dal gruppo", motivo: "apparecchio.conf è root:root:664", prepara: conf(0o664, "root:root")},
		{nome: "conf dell'utente", motivo: "apparecchio.conf è gestrip:gestrip:644", prepara: conf(0o644, "gestrip:gestrip")},
		// Da non root un file 0600 suo si legge: 0200 fa fallire il finto `runuser … test -r` come root 0600 per gestrip.
		{nome: "conf illeggibile", motivo: "non è leggibile dall'utente gestrip", prepara: conf(0o200, "root:root")},
		{nome: "cartella con un altro numero", motivo: "la cartella si chiama 1.2.4 ma il programma dice 1.2.3", sorgente: "1.2.4"},
		{nome: "build di sviluppo", motivo: "il programma dice «sviluppo», che non è una versione", prepara: programma("sviluppo")},
		{nome: "collegamento nella sorgente", motivo: "contiene collegamenti simbolici", prepara: func(t *testing.T, r radiceFinta) {
			must(t, os.Symlink("LEGGIMI", r.versione+"/link"))
		}},
		{nome: "stesso numero diverso", motivo: "/opt/gestrip/releases/1.2.3 c'è già ed è diversa", prepara: func(t *testing.T, r radiceFinta) {
			opt(t, r)
			r.cartella(t, "/opt/gestrip/releases/1.2.3/bin", 0o755, "root:root")
			r.scrivi(t, r.radice+"/opt/gestrip/releases/1.2.3/bin/gestrip", "altro", 0o755)
		}},
		{nome: "stessi file, contenuto diverso", motivo: "/opt/gestrip/releases/1.2.3 c'è già ed è diversa", prepara: rilasciata("y", 0o644)},
		{nome: "stesso contenuto, permessi diversi", motivo: "/opt/gestrip/releases/1.2.3 c'è già ed è diversa", prepara: rilasciata("x", 0o600)},
		{nome: "current non collegamento", motivo: "current c'è ma non è un collegamento", prepara: func(t *testing.T, r radiceFinta) {
			opt(t, r)
			r.cartella(t, "/opt/gestrip/current", 0o755, "root:root")
		}},
		{nome: "current su un'altra versione", motivo: "la posa non è un aggiornamento", prepara: func(t *testing.T, r radiceFinta) {
			opt(t, r)
			r.cartella(t, "/opt/gestrip/releases/1.0.0/bin", 0o755, "root:root")
			r.scrivi(t, r.radice+"/opt/gestrip/releases/1.0.0/bin/gestrip", "vecchia", 0o755)
			must(t, os.Symlink("releases/1.0.0", r.radice+"/opt/gestrip/current"))
		}},
		{nome: "current su sviluppo", motivo: "non è una versione installata", prepara: func(t *testing.T, r radiceFinta) {
			opt(t, r)
			r.cartella(t, "/opt/gestrip/releases/sviluppo/bin", 0o755, "root:root")
			must(t, os.Symlink("releases/sviluppo", r.radice+"/opt/gestrip/current"))
		}},
		{nome: "timer mascherato", motivo: "gestrip-notte.timer è un collegamento simbolico", primaUnità: true, prepara: func(t *testing.T, r radiceFinta) {
			must(t, os.Symlink("/dev/null", r.radice+"/etc/systemd/system/gestrip-notte.timer"))
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			r, env := nuovaRadice(t)
			if c.prepara != nil {
				c.prepara(t, r)
			}
			sorgente := r.versione
			switch {
			case strings.HasPrefix(c.sorgente, "-"):
				sorgente = c.sorgente
			case c.sorgente != "":
				sorgente = filepath.Join(filepath.Dir(r.versione), c.sorgente)
				must(t, os.Rename(r.versione, sorgente))
			}
			uid, codice := c.uid, c.codice
			if uid == "" {
				uid = "0"
			}
			if codice == 0 {
				codice = 1
			}
			prima := fotoDellaRadice(t, r.radice+"/opt")
			out, err := posa(t, append(env, "POSA_UID="+uid), sorgente)
			var ee *exec.ExitError
			if !errors.As(err, &ee) || ee.ExitCode() != codice || !strings.Contains(out, c.motivo) ||
				(codice == 1 && !strings.Contains(out, "RIFIUTO")) {
				t.Errorf("%v\n%s", err, out)
			}
			if _, err := os.Lstat(r.radice + "/etc/systemd/system/gestrip.service"); (err == nil) != c.primaUnità {
				t.Errorf("gestrip.service installata: %v, voluto %v", err == nil, c.primaUnità)
			}
			for _, riga := range strings.Split(r.leggi(t, "systemctl.log"), "\n") {
				if strings.HasPrefix(riga, "enable") || strings.HasPrefix(riga, "mask") || strings.HasPrefix(riga, "daemon-reload") {
					t.Errorf("systemctl %q dopo un rifiuto", riga)
				}
			}
			// Un rifiuto su current o su releases non copia niente in /opt.
			if strings.Contains(c.nome, "current") || strings.Contains(c.nome, "stess") {
				if dopo := fotoDellaRadice(t, r.radice+"/opt"); !maps.Equal(prima, dopo) {
					t.Errorf("/opt cambiata:\nprima %v\ndopo  %v", prima, dopo)
				}
			}
		})
	}
}

// Nessun file di deploy/ del negozio nomina l'opzione che salta il controllo del volume cifrato, accende il modo demo o
// conosce la demo: in negozio non si usano mai. La demo sta tutta in deploy/demo/ (slice 270, D-267), che posa.sh non guarda.
func TestDeployDelNegozio(t *testing.T) {
	deploy := filepath.Join("..", "..", "deploy")
	voci, err := os.ReadDir(deploy)
	must(t, err)
	accende, guardati := regexp.MustCompile(`(?i)demo\s*=|gestrip-demo|deploy/demo/posa`), 0
	for _, v := range voci {
		if v.IsDir() {
			if v.Name() != "demo" {
				t.Errorf("deploy/%s: una cartella che questa prova non guarda", v.Name())
			}
			continue
		}
		b, err := os.ReadFile(filepath.Join(deploy, v.Name()))
		must(t, err)
		guardati++
		if strings.Contains(string(b), "senza-volume-cifrato") {
			t.Errorf("deploy/%s nomina senza-volume-cifrato", v.Name())
		}
		if m := accende.FindString(string(b)); m != "" {
			t.Errorf("deploy/%s nomina la demo: %q", v.Name(), m)
		}
	}
	if guardati < 7 {
		t.Errorf("guardati solo %d file", guardati)
	}
	// Quello che posa.sh scrive da sé in apparecchio.conf, letto con le regole vere.
	r, env := nuovaRadice(t)
	if out, err := posa(t, env, r.versione); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	c, err := apparecchio.LeggiCon(r.radice+"/etc/gestrip/apparecchio.conf", apparecchio.Regole{SoloForma: true})
	if err != nil || c.Demo || c.DemoRicambio != 0 {
		t.Errorf("la configurazione del negozio: %+v %v", c, err)
	}
	for p := range fotoDellaRadice(t, r.radice) {
		if strings.Contains(p, "demo") {
			t.Errorf("posa.sh ha messo %s", p)
		}
	}
}

// Solo posa.sh, senza le unità accanto (provato sulla VM della 225b: la posa si fermava dopo aver creato utente,
// cartelle e versione): il rifiuto arriva prima di cambiare qualunque cosa.
func TestPosaSenzaUnità(t *testing.T) {
	r, env := nuovaRadice(t)
	sola := filepath.Join(t.TempDir(), "posa.sh")
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "posa.sh"))
	must(t, err)
	must(t, os.WriteFile(sola, b, 0o755))
	prima := fotoDellaRadice(t, r.radice)
	cmd := exec.Command("bash", sola, r.versione)
	cmd.Env = append(env, "POSA_UID=0")
	out, err := cmd.CombinedOutput()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 1 || !strings.Contains(string(out), "RIFIUTO: manca gestrip.service accanto a posa.sh") ||
		!strings.Contains(string(out), "copia la cartella deploy/ intera") {
		t.Fatalf("%v\n%s", err, out)
	}
	if dopo := fotoDellaRadice(t, r.radice); !maps.Equal(prima, dopo) {
		t.Errorf("radice cambiata:\nprima %v\ndopo  %v", prima, dopo)
	}
	if strings.TrimSpace(r.leggi(t, "systemctl.log")) != "" {
		t.Errorf("systemctl chiamato: %q", r.leggi(t, "systemctl.log"))
	}
}
