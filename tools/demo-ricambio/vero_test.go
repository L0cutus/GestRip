//go:build linux

package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/disco"
)

// Il giro intero con i programmi veri, negoziofinto e gestrip serve, e al posto di systemd la prova che li avvia e li ferma.
// Dice quello che i finti non possono dire: una sessione di prima non vale più, quello che i visitatori hanno scritto è
// sparito, la password resta la stessa. Con l'area misurata.

// compila mette in dir i programmi dati.
func compila(t *testing.T, dir string, pacchetti ...string) {
	t.Helper()
	args := append([]string{"build", "-tags", "nodynamic", "-o", dir + "/"}, pacchetti...)
	if out, err := exec.Command("go", args...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

// visitatore è un browser ridotto all'osso: i cookie sono Secure e qui si parla in chiaro, quindi si portano a mano.
type visitatore struct{ cookie map[string]string }

func (v *visitatore) vai(t *testing.T, metodo, indirizzo string, form url.Values) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(metodo, indirizzo, strings.NewReader(form.Encode()))
	must(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for n, c := range v.cookie {
		req.AddCookie(&http.Cookie{Name: n, Value: c})
	}
	c := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Do(req)
	must(t, err)
	defer func() { _ = r.Body.Close() }()
	b, err := io.ReadAll(r.Body)
	must(t, err)
	for _, k := range r.Cookies() {
		if v.cookie == nil {
			v.cookie = map[string]string{}
		}
		v.cookie[k.Name] = k.Value
	}
	return r, string(b)
}

var gettoneCSRF = regexp.MustCompile(`name="_csrf_token" type="hidden" value="([^"]+)"`)

// entra fa l'accesso del dipendente della demo.
func (v *visitatore) entra(t *testing.T, base, password string) {
	t.Helper()
	_, login := v.vai(t, "GET", base+"/login", nil)
	m := gettoneCSRF.FindStringSubmatch(login)
	if m == nil {
		t.Fatalf("login senza gettone: %.300q", login)
	}
	if r, corpo := v.vai(t, "POST", base+"/login", url.Values{"_csrf_token": {m[1]}, "user[email]": {"demo@example.invalid"}, "user[password]": {password}}); r.StatusCode != http.StatusFound {
		t.Fatalf("accesso: %d %.300q", r.StatusCode, corpo)
	}
}

// dentroLaLista dice se la sessione vale: la lista risponde 200, altrimenti rimanda all'accesso.
func (v *visitatore) dentroLaLista(t *testing.T, base string) bool {
	t.Helper()
	r, _ := v.vai(t, "GET", base+"/", nil)
	if r.StatusCode != http.StatusOK && r.Header.Get("Location") != "/login" {
		t.Fatalf("lista: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	return r.StatusCode == http.StatusOK
}

func TestRicambioVero(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	compila(t, dir, "../../cmd/gestrip", "../negoziofinto")
	password := rand.Text()
	filePw, conf := filepath.Join(dir, "password"), filepath.Join(dir, "apparecchio.conf")
	must(t, os.WriteFile(filePw, []byte(password+"\n"), 0o600))
	must(t, os.WriteFile(conf, []byte("demo = si\ndemo_ricambio = 3h\n"), 0o600))
	a := area{base: filepath.Join(dir, "demo"), semina: negozioFinto(filepath.Join(dir, "negoziofinto"), filePw), adesso: time.Now,
		durata: func() (time.Duration, error) { return durataDi(conf) }}
	a.libero = func() (uint64, error) { return disco.SpazioLibero(a.base) }
	must(t, os.Mkdir(a.base, 0o700))

	var demo *exec.Cmd
	var interna string
	ferma := func() error {
		if demo == nil {
			return nil
		}
		err := errors.Join(demo.Process.Signal(syscall.SIGTERM), demo.Wait())
		demo = nil
		return err
	}
	t.Cleanup(func() { _ = ferma() })
	r := ricambio{attesa: attesaSalute, registro: io.Discard,
		passo: func(ctx context.Context, nome string) (string, error) {
			var out strings.Builder
			err := a.passo(ctx, nome, &out)
			return out.String(), err
		},
		salute: func(ctx context.Context) error { return saluteDi(ctx, "http://"+interna+"/healthz") },
		systemctl: func(ctx context.Context, args ...string) (string, error) {
			switch args[0] {
			case "is-active":
				return "active\n", nil
			case "stop":
				return "", ferma()
			}
			if err := a.passo(ctx, "avvio", io.Discard); err != nil {
				return "", err
			}
			c := exec.Command(filepath.Join(dir, "gestrip"), "serve", "-db", a.in(inUso, nomeDatabase), "-config", conf,
				"-interna", "127.0.0.1:0", "-pubblica", "127.0.0.1:0", "-senza-volume-cifrato")
			c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
			errori, err := c.StderrPipe()
			if err != nil {
				return "", err
			}
			if err := c.Start(); err != nil {
				return "", err
			}
			demo = c
			sc := bufio.NewScanner(errori)
			for sc.Scan() {
				if _, resto, ok := strings.Cut(sc.Text(), "in ascolto: interna "); ok {
					interna, _, _ = strings.Cut(resto, ",")
					go func() { _, _ = io.Copy(io.Discard, errori) }()
					return "", nil
				}
			}
			return "", fmt.Errorf("serve non è partito: %w", ferma())
		}}

	must(t, r.avvia(ctx))
	var peso int64
	must(t, filepath.WalkDir(a.in(inUso), func(p string, v os.DirEntry, err error) error {
		if err != nil || v.IsDir() {
			return err
		}
		fi, err := v.Info()
		if err == nil {
			peso += (fi.Size() + 4095) &^ 4095
		}
		return err
	}))
	t.Logf("un negozio finto acceso pesa %d kB", peso/1024)
	if peso > postoPerUnNegozio/4 {
		t.Errorf("un negozio finto pesa %d byte: le misure dell'area vanno riviste", peso)
	}

	v := &visitatore{}
	v.entra(t, "http://"+interna, password)
	if !v.dentroLaLista(t, "http://"+interna) {
		t.Fatal("la sessione nuova non vale")
	}
	const scritto = "scritto da un visitatore"
	must(t, os.WriteFile(a.in(inUso, scritto), nil, 0o600))

	// Il giro del timer allo scadere.
	must(t, r.controllo(ctx))
	if !v.dentroLaLista(t, "http://"+interna) {
		t.Fatal("azzerata prima del tempo")
	}
	// La durata promessa ai visitatori è quella che usa il ricambio: tutti e due la leggono dallo stesso file.
	if _, corpo := v.vai(t, "GET", "http://"+interna+"/", nil); !strings.Contains(corpo, "Ogni tre ore si cancella tutto") {
		t.Errorf("la fascia non dice tre ore: %.500q", corpo)
	}
	invecchia := func(d time.Duration) { q := time.Now().Add(-d); must(t, os.Chtimes(a.in(inUso, segnoNato), q, q)) }
	invecchia(3*time.Hour - time.Minute)
	must(t, r.controllo(ctx))
	if !v.dentroLaLista(t, "http://"+interna) {
		t.Fatal("azzerata prima della durata scritta nella fascia")
	}
	invecchia(3 * time.Hour)
	must(t, r.controllo(ctx))
	if _, err := os.Stat(a.in(inUso, scritto)); err == nil {
		t.Error("quello che ha scritto il visitatore c'è ancora")
	}
	if v.dentroLaLista(t, "http://"+interna) {
		t.Error("un accesso di prima del ricambio vale ancora")
	}
	altro := &visitatore{}
	altro.entra(t, "http://"+interna, password)
	if !altro.dentroLaLista(t, "http://"+interna) {
		t.Error("dopo il ricambio non si entra con la stessa password")
	}
	must(t, ferma())
}
