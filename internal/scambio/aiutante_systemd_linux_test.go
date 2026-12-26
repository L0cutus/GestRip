package scambio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// La prova vera del cambio d'utente dell'aiutante (slice 239, D-239): versioneVera e copiaVera, da root, dentro
// un'unità passeggera con i vincoli di deploy/gestrip-scambio.service. Gira in CI (passo a sé in
// .github/workflows/ci.yml): vuole systemd, sudo senza password e una macchina usa e getta. Le parti pure (proprietà,
// capability, esito, giudizio) stanno in aiutante_systemd_giudizio_linux_test.go e si provano ovunque.

const (
	// accensioneProvaAiutante vale "1" solo nel passo della CI.
	accensioneProvaAiutante = "GESTRIP_PROVA_AIUTANTE"
	// internoProvaAiutante porta al test interno, dentro l'unità, il giro da fare (giroProva in JSON).
	internoProvaAiutante = "GESTRIP_PROVA_AIUTANTE_INTERNO"

	tempoUnitàProva = 60 // secondi: tetto dell'unità passeggera (RuntimeMaxSec)
	// Il binario di test e il programma finto stanno sotto Radice: /home e /tmp dentro l'unità non si vedono.
	binarioDellaProva = Radice + "/scambio.test"
	programmaFintoIn  = Radice + "/finto"
)

func TestAiutanteConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaAiutante) != "1" {
		t.Skipf("prova vera con sudo e systemd: crea %s, %s e %s e lancia unità da root, "+
			"quindi gira solo in CI; si accende con %s=1", Radice, CartellaStato, CartellaDati, accensioneProvaAiutante)
	}
	// Da qui in poi niente salti: chi ha acceso la prova la vuole, e quello che manca è un errore.
	uid, gid := os.Getuid(), os.Getgid()
	if uid == 0 || gid == 0 {
		t.Fatalf("la prova va lanciata da un utente normale (uid %d, gid %d): è lui l'utente del servizio", uid, gid)
	}
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		t.Fatalf("systemd non governa questa macchina: %v", err)
	}
	for _, c := range []string{"sudo", "systemd-run", "systemctl"} {
		if _, err := exec.LookPath(c); err != nil {
			t.Fatal(err)
		}
	}
	comeRoot(t, "true")
	versione, err := exec.Command("systemctl", "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	prima, _, _ := strings.Cut(string(versione), "\n")
	t.Log(prima)

	unità, err := os.ReadFile(filepath.Join("..", "..", "deploy", "gestrip-scambio.service"))
	if err != nil {
		t.Fatal(err)
	}
	proprietà, err := proprietàDelServizio(string(unità))
	if err != nil {
		t.Fatal(err)
	}

	preparaCartelleDellaProva(t, uid, gid)
	questo, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	finto := filepath.Join(t.TempDir(), "finto")
	if err := os.WriteFile(finto, []byte(programmaFinto(uid, gid, strconv.Itoa(gid), CartellaDati)), 0o600); err != nil {
		t.Fatal(err)
	}
	comeRoot(t, "install", "-m", "0755", questo, binarioDellaProva)
	comeRoot(t, "install", "-m", "0755", finto, programmaFintoIn)

	// A: l'unità com'è. B, la controprova: la stessa più User=root, che su questo stesso systemd deve mostrare il difetto;
	// se non lo mostra, il verde di A non dice niente.
	a, errA := lanciaGiro(t, giroProva{Id: strings.Repeat("a", 32), Uid: uid, Gid: gid}, proprietà)
	b, errB := lanciaGiro(t, giroProva{Id: strings.Repeat("b", 32), Uid: uid, Gid: gid},
		append(slices.Clone(proprietà), "User=root"))
	if err := errors.Join(errA, errB); err != nil {
		t.Fatal(err)
	}
	if err := giudicaGiri(a, b); err != nil {
		t.Error(err)
	}
	if err := controllaTraccia(a.Id, uid, gid); err != nil {
		t.Errorf("giro A: %v", err)
	}
	if _, err := os.Lstat(tracciaDi(CartellaDati, b.Id)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("giro B: la copia ha lasciato una traccia (o non si guarda): %v", err)
	}
}

// TestInternoAiutanteConSystemdVero è la parte che gira da root dentro l'unità: chiama le due funzioni vere e scrive
// l'esito su stdout. Non giudica: lo fa il test esterno, che ha tutti e due i giri.
func TestInternoAiutanteConSystemdVero(t *testing.T) {
	v := os.Getenv(internoProvaAiutante)
	if v == "" {
		t.Skip("parte interna di TestAiutanteConSystemdVero: la lancia lui dentro un'unità passeggera")
	}
	var g giroProva
	if err := json.Unmarshal([]byte(v), &g); err != nil {
		t.Fatal(err)
	}
	stato, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	e := esitoGiro{Id: g.Id, Euid: os.Geteuid(),
		CapEff: campoDiStato(string(stato), "CapEff"), CapBnd: campoDiStato(string(stato), "CapBnd")}
	u := Utente{Uid: uint32(g.Uid), Gid: uint32(g.Gid)}
	ctx := context.Background()
	e.Versione = esitoDi(versioneVera{tempo: TempoVersione}.Controlla(ctx, programmaFintoIn, versioneDelFinto, capacitàFinta, u))
	e.Copia = esitoDi(copiaVera{tempo: 20 * time.Second}.Copia(ctx, programmaFintoIn, g.Id, u))
	riga, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Printf("%s%s\n", prefissoEsito, riga); err != nil {
		t.Fatal(err)
	}
}

// daRoot lancia un comando con sudo. Il tempo massimo lo tiene timeout, lanciato anche lui da root: da utente normale
// non si può uccidere un processo di root.
func daRoot(secondi int, arg ...string) (string, string, error) {
	ctx, annulla := context.WithTimeout(context.Background(), time.Duration(secondi+15)*time.Second)
	defer annulla()
	cmd := exec.CommandContext(ctx, "sudo", append([]string{"-n", "--", "timeout", "-k", "5", strconv.Itoa(secondi)}, arg...)...)
	cmd.WaitDelay = 5 * time.Second
	var uscita, errori bytes.Buffer
	cmd.Stdout, cmd.Stderr = &uscita, &errori
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("sudo %s: %w: %s", strings.Join(arg, " "), err, bytes.TrimSpace(errori.Bytes()))
	}
	return uscita.String(), errori.String(), err
}

func comeRoot(t *testing.T, arg ...string) {
	t.Helper()
	if _, _, err := daRoot(30, arg...); err != nil {
		t.Fatal(err)
	}
}

// preparaCartelleDellaProva crea le tre cartelle di ReadWritePaths (senza, l'unità non parte) e alla fine le toglie. Se
// ne esiste anche una sola si ferma prima di toccare qualunque cosa: potrebbe essere un GestRip vero. mkdir è senza -p,
// quindi fallisce anche se una cartella compare fra il controllo e la creazione; si toglie solo quello creato qui.
func preparaCartelleDellaProva(t *testing.T, uid, gid int) {
	t.Helper()
	cartelle := []string{Radice, CartellaStato, CartellaDati}
	for _, c := range cartelle {
		if _, err := os.Lstat(c); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s c'è già (o non si guarda: %v): forse è un'installazione vera, la prova non tocca niente", c, err)
		}
	}
	for _, c := range cartelle {
		comeRoot(t, "mkdir", "-m", "0755", c)
		t.Cleanup(func() {
			if _, _, err := daRoot(30, "rm", "-rf", c); err != nil {
				t.Errorf("%s non tolta: %v", c, err)
			}
		})
	}
	// Come in negozio: la cartella dei dati è dell'utente del servizio.
	comeRoot(t, "chown", fmt.Sprintf("%d:%d", uid, gid), CartellaDati)
}

// lanciaGiro lancia il test interno in un'unità passeggera con le proprietà date e ne legge l'esito.
func lanciaGiro(t *testing.T, g giroProva, proprietà []string) (esitoGiro, error) {
	t.Helper()
	interno, err := json.Marshal(g)
	if err != nil {
		return esitoGiro{}, err
	}
	nome := fmt.Sprintf("gestrip-prova-aiutante-%s-%d-%d.service", g.Id[:1], os.Getpid(), time.Now().UnixNano())
	arg := []string{"systemd-run", "--wait", "--pipe", "--collect", "--quiet", "--unit=" + nome,
		"--setenv=" + internoProvaAiutante + "=" + string(interno), "-p", "RuntimeMaxSec=" + strconv.Itoa(tempoUnitàProva)}
	for _, p := range proprietà {
		arg = append(arg, "-p", p)
	}
	// Senza il «$» finale: negli argomenti systemd-run espande le variabili, meglio non dargliene.
	arg = append(arg, binarioDellaProva, "-test.run=^TestInternoAiutanteConSystemdVero", "-test.count=1")
	uscita, errori, err := daRoot(tempoUnitàProva+30, arg...)
	var e esitoGiro
	if err == nil {
		e, err = leggiEsito(uscita, g.Id)
	}
	if err != nil {
		// Il motivo di un'unità non partita (per esempio 226/NAMESPACE) sta solo nel giornale.
		giornale, _, errG := daRoot(30, "journalctl", "--no-pager", "-n", "40", "-u", nome)
		return esitoGiro{}, fmt.Errorf("giro %s: %w\nstdout: %s\nstderr: %s\ngiornale (%v): %s",
			g.Id[:1], err, uscita, errori, errG, giornale)
	}
	t.Logf("giro %s: %s", g.Id[:1], strings.Join(proprietà, "; "))
	t.Logf("giro %s: CapEff %s, CapBnd %s", g.Id[:1], e.CapEff, e.CapBnd)
	t.Logf("giro %s: versione %s; copia %s", g.Id[:1], e.Versione, e.Copia)
	return e, nil
}

// controllaTraccia: la copia finta ha davvero scritto, come l'utente del servizio e con la UMask dell'unità.
func controllaTraccia(id string, uid, gid int) error {
	p := tracciaDi(CartellaDati, id)
	fi, err := os.Lstat(p)
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || !fi.Mode().IsRegular() || int(st.Uid) != uid || int(st.Gid) != gid || fi.Mode().Perm() != 0o600 {
		return fmt.Errorf("%s: %v %+v, voluto un file 0600 di %d:%d", p, fi.Mode(), st, uid, gid)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if voluta := fmt.Sprintf("%d %d %d\n", uid, gid, gid); string(b) != voluta {
		return fmt.Errorf("%s: %q, voluto %q", p, b, voluta)
	}
	return nil
}
