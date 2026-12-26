package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// La prova vera della domanda che posa.sh fa a systemd (slice 241, D-241): NeedDaemonReload è «yes» per un'unità
// riscritta e non ricaricata, «no» prima e dopo. Gira in CI (passo a sé in .github/workflows/ci.yml): scrive in
// /etc/systemd/system con sudo, quindi vuole una macchina usa e getta.

const (
	// accensioneProvaRicarica vale "1" solo nel passo della CI.
	accensioneProvaRicarica = "GESTRIP_PROVA_RICARICA"
	// L'unità di prova: un nome solo suo, che non comincia come quelle del prodotto.
	unitàRicarica     = "prova-ricarica-di-posa.service"
	fileUnitàRicarica = "/etc/systemd/system/" + unitàRicarica
)

func TestNeedDaemonReloadConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaRicarica) != "1" {
		t.Skipf("prova vera con sudo e systemd: scrive %s, quindi gira solo in CI; si accende con %s=1",
			fileUnitàRicarica, accensioneProvaRicarica)
	}
	// Da qui in poi niente salti: chi ha acceso la prova la vuole, e quello che manca è un errore.
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		t.Fatalf("systemd non governa questa macchina: %v", err)
	}
	for _, c := range []string{"sudo", "systemctl"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Fatal(err)
		}
	}
	comandoDaRoot(t, "true")

	// Niente di quel nome, né su disco né in memoria: altrimenti ci si ferma prima di toccare qualunque cosa.
	if _, err := os.Lstat(fileUnitàRicarica); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s c'è già (o non si guarda: %v): la prova non tocca niente", fileUnitàRicarica, err)
	}
	if s := mostra(t, unitàRicarica, "LoadState"); s != "not-found" {
		t.Fatalf("%s: LoadState %q, voluto not-found: la prova non tocca niente", unitàRicarica, s)
	}
	// Un'unità che systemd non trova: qualunque risposta ma non «yes».
	if s := mostra(t, "prova-ricarica-inesistente.service", "NeedDaemonReload"); s != "no" && s != "" {
		t.Errorf("unità inesistente: NeedDaemonReload %q, voluto no o vuoto", s)
	}

	// Il segno di questo giro sta dentro il file e nel nome della temporanea: la pulizia toglie solo quello che lo porta.
	segno := rand.Text()
	provvisorio := fileUnitàRicarica + "." + segno + ".prova-tmp"
	t.Cleanup(func() {
		pulisci := func(arg ...string) {
			if _, err := lanciaDaRoot(arg...); err != nil {
				t.Errorf("pulizia: %v", err)
			}
		}
		pulisci("rm", "-f", "--", provvisorio)
		switch b, err := os.ReadFile(fileUnitàRicarica); {
		case err == nil && strings.Contains(string(b), segno):
			pulisci("systemctl", "stop", unitàRicarica)
			pulisci("rm", "-f", "--", fileUnitàRicarica)
		case !errors.Is(err, fs.ErrNotExist):
			t.Errorf("pulizia: %s non è di questa prova, resta lì (%v)", fileUnitàRicarica, err)
		}
		pulisci("systemctl", "daemon-reload")
	})

	// prepara scrive la temporanea accanto all'unità (conv=excl: mai sopra un file che c'è), leggibile da tutti.
	prepara := func(descrizione string) {
		t.Helper()
		sorgente := filepath.Join(t.TempDir(), "unità")
		// Un oneshot che non fa niente; RemainAfterExit la tiene attiva, e quindi in memoria: un'unità inattiva systemd
		// può scaricarla e rileggerla a ogni domanda, e la risposta sarebbe sempre «no».
		must(t, os.WriteFile(sorgente, []byte("# "+segno+"\n[Unit]\nDescription="+descrizione+
			"\n[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/bin/true\n"), 0o600))
		comandoDaRoot(t, "dd", "if="+sorgente, "of="+provvisorio, "conv=excl", "status=none")
		comandoDaRoot(t, "chmod", "0644", "--", provvisorio)
	}
	controlla := func(quando, descrizione, ricarica string) {
		t.Helper()
		for _, v := range [][2]string{{"ActiveState", "active"}, {"Description", descrizione}, {"NeedDaemonReload", ricarica}} {
			if s := mostra(t, unitàRicarica, v[0]); s != v[1] {
				t.Errorf("%s: %s %q, voluto %q", quando, v[0], s, v[1])
			}
		}
	}

	// systemd confronta la data di modifica del file con quella che aveva al caricamento, e due scritture vicine possono
	// avere la stessa data (l'orologio dei file va a scatti di qualche millisecondo). Niente attese: la prima versione
	// porta una data di un'ora fa, messa prima di caricarla; la seconda ha quella naturale, come in posa.sh.
	prepara("prima versione")
	comandoDaRoot(t, "touch", "-d", "@"+strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10), "--", provvisorio)
	// ln fallisce se il nome c'è già: l'unità nasce intera e mai al posto di un'altra.
	comandoDaRoot(t, "ln", "-T", "--", provvisorio, fileUnitàRicarica)
	comandoDaRoot(t, "rm", "--", provvisorio)
	comandoDaRoot(t, "systemctl", "daemon-reload")
	comandoDaRoot(t, "systemctl", "start", unitàRicarica)
	controlla("caricata", "prima versione", "no")

	// Riscritta come fa posa.sh, con una rinomina, e non ricaricata: in memoria resta la prima versione.
	prepara("seconda versione")
	comandoDaRoot(t, "mv", "-T", "--", provvisorio, fileUnitàRicarica)
	controlla("riscritta senza ricaricare", "prima versione", "yes")

	comandoDaRoot(t, "systemctl", "daemon-reload")
	controlla("ricaricata", "seconda versione", "no")
}

// Il passo della CI c'è, accende la prova, lancia proprio quel test e pretende la riga del suo PASS. Si confrontano tutte
// le righe: un «if: false» o un «exit 0» in più spegnerebbero la prova senza che nessuno se ne accorga.
func TestPassoDellaRicaricaInCI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	must(t, err)
	intero := runtime.FuncForPC(reflect.ValueOf(TestNeedDaemonReloadConSystemdVero).Pointer()).Name()
	nome := intero[strings.LastIndex(intero, ".")+1:]
	_, job, _ := strings.Cut(string(b), "\n  test:\n")
	_, dopoTest, ok := strings.Cut(job, "\n      - name: test\n")
	_, passo, ok2 := strings.Cut(dopoTest, "\n      - name: NeedDaemonReload con systemd vero\n")
	if !ok || !ok2 {
		t.Fatal("ci.yml: manca il passo di NeedDaemonReload dopo il passo «test»")
	}
	passo, _, _ = strings.Cut(passo, "\n      - ")
	var righe []string
	for _, r := range strings.Split(passo, "\n") {
		if r = strings.TrimSpace(r); r != "" && r[0] != '#' {
			righe = append(righe, r)
		}
	}
	volute := []string{
		"if: ${{ !cancelled() }}",
		"env:",
		accensioneProvaRicarica + `: "1"`,
		"run: |",
		"set -o pipefail",
		`go test -tags nodynamic -v -count=1 -timeout 10m -run '^` + nome + `$' ./cmd/gestrip | tee "$RUNNER_TEMP/ricarica.txt"`,
		`grep -q '^--- PASS: ` + nome + ` ' "$RUNNER_TEMP/ricarica.txt"`,
	}
	if !slices.Equal(righe, volute) {
		t.Errorf("ci.yml, passo di NeedDaemonReload:\n%s\nvoluto:\n%s", strings.Join(righe, "\n"), strings.Join(volute, "\n"))
	}
}

// mostra chiede una proprietà come fa posa.sh: da root, con --value.
func mostra(t *testing.T, unità, proprietà string) string {
	t.Helper()
	return strings.TrimRight(comandoDaRoot(t, "systemctl", "show", "-p", proprietà, "--value", unità), "\n")
}

func comandoDaRoot(t *testing.T, arg ...string) string {
	t.Helper()
	uscita, err := lanciaDaRoot(arg...)
	if err != nil {
		t.Fatal(err)
	}
	return uscita
}

// lanciaDaRoot lancia un comando con sudo. Il tempo massimo lo tiene timeout, lanciato anche lui da root: da utente
// normale non si può uccidere un processo di root.
func lanciaDaRoot(arg ...string) (string, error) {
	ctx, annulla := context.WithTimeout(context.Background(), 45*time.Second)
	defer annulla()
	cmd := exec.CommandContext(ctx, "sudo", append([]string{"-n", "--", "timeout", "-k", "5", "30"}, arg...)...)
	cmd.WaitDelay = 5 * time.Second
	var uscita, errori bytes.Buffer
	cmd.Stdout, cmd.Stderr = &uscita, &errori
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("sudo %s: %w: %s", strings.Join(arg, " "), err, bytes.TrimSpace(errori.Bytes()))
	}
	return uscita.String(), nil
}
