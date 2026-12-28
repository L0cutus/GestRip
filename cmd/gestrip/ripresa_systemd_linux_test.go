//go:build linux

package main

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// La prova vera della ripresa (slice 269, D-266): il programma compilato, gestrip.service, gestrip-scambio.path e
// gestrip-scambio.service di deploy/ con le loro protezioni. Dice che serve riesce a scrivere la richiesta, che la unit
// path avvia l'aiutante, che GestRip riparte da solo e che dopo un rifiuto nessuno insiste. Gira in CI (passo a sé):
// scrive in /opt, /var/lib e /etc/systemd/system, quindi vuole una macchina usa e getta.

const accensioneProvaRipresa = "GESTRIP_PROVA_RIPRESA"

func TestRipresaConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaRipresa) != "1" {
		t.Skipf("prova vera con sudo e systemd, solo in CI; si accende con %s=1", accensioneProvaRipresa)
	}
	// Da qui in poi niente salti: quello che manca è un errore.
	io, err := user.Current()
	must(t, err)
	if io.Uid == "0" {
		t.Fatal("la prova va lanciata da un utente normale: è lui l'utente del servizio")
	}
	comandoDaRoot(t, "true")
	unità := []string{"gestrip.service", "gestrip-scambio.path", "gestrip-scambio.service"}
	const cartellaUnità = "/etc/systemd/system/"
	luoghi := []string{scambio.Radice, scambio.CartellaStato, scambio.CartellaDati}
	for _, u := range unità {
		luoghi = append(luoghi, cartellaUnità+u)
		if s := mostra(t, u, "LoadState"); s != "not-found" {
			t.Fatalf("%s: LoadState %q: forse è un GestRip vero, la prova non tocca niente", u, s)
		}
	}
	for _, l := range luoghi {
		if _, err := os.Lstat(l); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s c'è già (o non si guarda: %v): la prova non tocca niente", l, err)
		}
	}

	dir := t.TempDir()
	binario := filepath.Join(dir, "gestrip")
	build := exec.Command("go", "build", "-tags", "nodynamic", "-o", binario,
		"-ldflags=-X github.com/L0cutus/gestrip/internal/versione.Versione=1.4.0", ".")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	var creati []string // solo quello che ha creato la prova
	t.Cleanup(func() {
		if t.Failed() {
			s, _ := lanciaDaRoot("journalctl", "--no-pager", "-n", "80", "-u", "gestrip.service", "-u", "gestrip-scambio.service")
			t.Log(s)
		}
		for _, u := range []string{"gestrip-scambio.path", "gestrip.service", "gestrip-scambio.service"} {
			if slices.Contains(creati, cartellaUnità+u) {
				_, _ = lanciaDaRoot("systemctl", "stop", u)
			}
		}
		for _, l := range creati {
			if _, err := lanciaDaRoot("rm", "-rf", "--", l); err != nil {
				t.Error(err)
			}
		}
		_, _ = lanciaDaRoot("systemctl", "daemon-reload")
	})
	versione := filepath.Join(scambio.Radice, "releases", "1.4.0")
	for _, l := range luoghi[:3] { // mkdir senza -p: se nel frattempo c'è, si ferma
		comandoDaRoot(t, "mkdir", "-m", "0755", l)
		creati = append(creati, l)
	}
	comandoDaRoot(t, "install", "-d", "-m", "0755", scambio.Radice+"/releases", versione, versione+"/bin")
	comandoDaRoot(t, "install", "-m", "0755", binario, versione+"/bin/gestrip")
	comandoDaRoot(t, "ln", "-s", "releases/1.4.0", scambio.Radice+"/current")
	comandoDaRoot(t, "install", "-d", "-m", "0700", "-o", io.Uid, "-g", io.Gid, scambio.CartellaDati, scambio.CartellaRichiesta)

	utente := regexp.MustCompile(`(?m)^(User|Group)=.*$`)
	for _, u := range unità {
		b, err := os.ReadFile(filepath.Join("..", "..", "deploy", u))
		must(t, err)
		testo := string(b)
		if u == "gestrip.service" {
			// Sola differenza: l'utente della prova e niente volume cifrato, che qui non c'è.
			testo = utente.ReplaceAllStringFunc(testo, func(r string) string {
				if strings.HasPrefix(r, "User") {
					return "User=" + io.Uid
				}
				return "Group=" + io.Gid
			})
			const avvio = "/bin/gestrip serve"
			if strings.Count(testo, avvio) != 1 {
				t.Fatal("gestrip.service: riga ExecStart inattesa")
			}
			testo = strings.Replace(testo, avvio, avvio+" -senza-volume-cifrato -senza-lavori-automatici", 1)
		}
		f := filepath.Join(dir, u)
		must(t, os.WriteFile(f, []byte(testo), 0o644))
		comandoDaRoot(t, "dd", "if="+f, "of="+cartellaUnità+u, "conv=excl", "status=none")
		creati = append(creati, cartellaUnità+u)
		comandoDaRoot(t, "chmod", "0644", cartellaUnità+u)
	}

	percorso := filepath.Join(scambio.CartellaDati, scambio.NomeDatabase)
	d, err := db.Apri(percorso)
	must(t, err)
	_, err = d.Migra(context.Background(), clock.Sistema{})
	must(t, errors.Join(err, d.Chiudi()))
	interrompi := func(id string) {
		t.Helper()
		l, err := giornale.Prendi(scambio.CartellaDati)
		must(t, err)
		_, err = giornale.IniziaConId(l, clock.Sistema{}, operazioneAggiornamento, "1.4.0", "1.5.0", id, passiAggiornamento)
		must(t, errors.Join(err, l.Rilascia()))
		la, err := giornale.PrendiAggiornamento(scambio.CartellaDati)
		must(t, err)
		must(t, la.Rilascia())
	}
	aspetta := func(cosa string, tetto time.Duration, ok func() bool) {
		t.Helper()
		for fine := time.Now().Add(tetto); !ok(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(fine) {
				t.Fatalf("dopo %v: %s", tetto, cosa)
			}
		}
	}
	comandoDaRoot(t, "systemctl", "daemon-reload")
	comandoDaRoot(t, "systemctl", "start", "gestrip-scambio.path")

	// 1. Database mai toccato: serve chiede, l'aiutante certifica e riavvia, serve chiude il giornale e resta su.
	interrompi(strings.Repeat("a", 32))
	partenza := time.Now()
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service") // Type=exec: l'uscita di serve arriva dopo
	aspetta("il giornale è ancora fermo", time.Minute, func() bool {
		return giornale.Leggi(scambio.CartellaDati).Stato == giornale.FallitaConRitorno
	})
	aspetta("/healthz non risponde", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	t.Logf("ripartito da solo in %.1f s", time.Since(partenza).Seconds())

	// 2. Un pezzo del database messo da parte: rifiuto, e al riavvio dopo nessuno chiede di nuovo.
	comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
	id := strings.Repeat("b", 32)
	interrompi(id)
	must(t, os.WriteFile(percorso+".dopo-"+id+"-20261228T210000Z-wal", []byte("x"), 0o600))
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
	acc, err := scambio.Accensione()
	must(t, err)
	aspetta("l'aiutante non ha provato", time.Minute, func() bool {
		già, err := scambio.GiàTentata(scambio.FileRipresa, id, acc)
		return err == nil && già
	})
	segno, err := os.Stat(scambio.FileRipresa)
	must(t, err)
	prima, giro := mostra(t, "gestrip.service", "NRestarts"), mostra(t, "gestrip-scambio.service", "InvocationID")
	aspetta("serve non è stato riavviato", 90*time.Second, func() bool { return mostra(t, "gestrip.service", "NRestarts") != prima })
	time.Sleep(3 * time.Second) // serve ha avuto il tempo di chiedere e la unit path di scattare
	if s := giornale.Leggi(scambio.CartellaDati).Stato; s != giornale.Interrotta {
		t.Errorf("giornale %v dopo un rifiuto", s)
	}
	if _, err := os.Lstat(scambio.FileRichiesta); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("la richiesta c'è ancora: %v", err)
	}
	if ora, err := os.Stat(scambio.FileRipresa); err != nil || !os.SameFile(segno, ora) || !ora.ModTime().Equal(segno.ModTime()) {
		t.Errorf("l'aiutante ha riprovato nella stessa accensione: %v", err)
	}
	if s := mostra(t, "gestrip-scambio.service", "InvocationID"); s != giro || giro == "" {
		t.Errorf("serve ha chiesto di nuovo nella stessa accensione: aiutante %q, poi %q", giro, s)
	}
	if s := mostra(t, "gestrip-scambio.path", "ActiveState"); s != "active" {
		t.Errorf("gestrip-scambio.path è %q", s)
	}
}

// Il passo della CI c'è, accende la prova e pretende la riga del suo PASS.
func TestPassoDellaRipresaInCI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	must(t, err)
	_, passo, ok := strings.Cut(string(b), "\n      - name: ripresa dopo un blackout con systemd vero\n")
	if !ok {
		t.Fatal("ci.yml: manca il passo della ripresa")
	}
	passo, _, _ = strings.Cut(passo, "\n      - ")
	var righe []string
	for _, r := range strings.Split(passo, "\n") {
		if r = strings.TrimSpace(r); r != "" && r[0] != '#' {
			righe = append(righe, r)
		}
	}
	voluto := []string{"if: ${{ !cancelled() }}", "env:", accensioneProvaRipresa + `: "1"`, "run: |", "set -o pipefail",
		`go test -tags nodynamic -v -count=1 -timeout 10m -run '^TestRipresaConSystemdVero$' ./cmd/gestrip | tee "$RUNNER_TEMP/ripresa.txt"`,
		`grep -q '^--- PASS: TestRipresaConSystemdVero ' "$RUNNER_TEMP/ripresa.txt"`}
	if strings.Join(righe, "\n") != strings.Join(voluto, "\n") {
		t.Errorf("passo della CI:\n%s\nvoluto:\n%s", strings.Join(righe, "\n"), strings.Join(voluto, "\n"))
	}
}
