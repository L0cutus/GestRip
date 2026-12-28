package scambio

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
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// La prova vera della versione in crash (slice 258, D-254): aspettaLaVersione e servizioSystemctl, quelli del programma,
// contro un'unità di prova che cade e si riavvia ogni secondo. Gira in CI (passo a sé in .github/workflows/ci.yml):
// scrive in /etc/systemd/system con sudo, quindi vuole una macchina usa e getta. Con «utente» usa il systemd dell'utente,
// senza sudo e con le unità in una cartella che sparisce al riavvio: si può lanciare a mano su un PC normale. Le parti pure (testi delle unità,
// programma e systemctl di prova, giudizi) stanno in riavvii_systemd_giudizio_linux_test.go e si provano ovunque.

const (
	// accensioneProvaRiavvii vale "1" solo nel passo della CI, "utente" a mano.
	accensioneProvaRiavvii = "GESTRIP_PROVA_RIAVVII"
	provaDaUtente          = "utente"
	// Le unità di prova: nomi solo loro, che non cominciano come quelli del prodotto. La seconda tiene caricata la prima.
	unitàInCrash      = "prova-riavvii-di-scambio.service"
	unitàCheLaTiene   = "prova-riavvii-di-scambio-tiene.service"
	cartellaDiSystemd = "/etc/systemd/system"
)

func TestRiavviiConSystemdVero(t *testing.T) {
	modo := os.Getenv(accensioneProvaRiavvii)
	if modo != "1" && modo != provaDaUtente {
		t.Skipf("prova vera con sudo e systemd: scrive due unità in %s, quindi gira solo in CI; si accende con %s=1 (a mano, senza sudo: %s=%s)",
			cartellaDiSystemd, accensioneProvaRiavvii, accensioneProvaRiavvii, provaDaUtente)
	}
	// Come si lancia un comando, il systemctl giusto e la cartella delle unità.
	lancia, systemctl, cartella, servono := daRoot, []string{Systemctl}, cartellaDiSystemd, []string{"/usr/bin/sudo", Systemctl}
	comeSystemctl := "/usr/bin/sudo -n -- " + Systemctl
	if modo == provaDaUtente {
		esecuzione := os.Getenv("XDG_RUNTIME_DIR")
		if esecuzione == "" {
			t.Fatal("XDG_RUNTIME_DIR vuota: qui non c'è il systemd dell'utente")
		}
		lancia, systemctl, cartella, servono = daUtente, []string{Systemctl, "--user"}, filepath.Join(esecuzione, "systemd", "user"), []string{Systemctl}
		// servizioSystemctl lascia nell'ambiente solo PATH.
		comeSystemctl = "/usr/bin/env XDG_RUNTIME_DIR='" + esecuzione + "' " + Systemctl + " --user"
	}
	esegui := func(arg ...string) {
		t.Helper()
		if _, _, err := lancia(30, arg...); err != nil {
			t.Fatal(err)
		}
	}
	// ctl è una riga di systemctl per lancia.
	ctl := func(arg ...string) []string { return append(slices.Clone(systemctl), arg...) }
	// Da qui in poi niente salti: chi ha acceso la prova la vuole, e quello che manca è un errore.
	if _, err := os.Stat("/run/systemd/system"); err != nil {
		t.Fatalf("systemd non governa questa macchina: %v", err)
	}
	for _, c := range servono {
		if _, err := exec.LookPath(c); err != nil {
			t.Fatal(err)
		}
	}
	esegui("true")
	if modo == provaDaUtente {
		esegui("mkdir", "-p", "--", cartella)
	}

	dir := t.TempDir()
	// Il segno di questo giro sta dentro le due unità: la pulizia toglie solo i file che lo portano.
	segno := rand.Text()
	unità := map[string]string{
		unitàInCrash:    testoUnitàInCrash(segno, filepath.Join(dir, "programma")),
		unitàCheLaTiene: testoUnitàCheLaTiene(segno),
	}
	// Un Ctrl+C salta la pulizia: il programma se ne accorge e smette da solo (testoProgrammaInCrash). Restano i due file, e il
	// giro dopo si ferma qui sotto finché non si tolgono; nella cartella dell'utente spariscono al riavvio.
	// Niente di quei nomi, né su disco né in memoria: altrimenti ci si ferma prima di toccare qualunque cosa.
	for nome := range unità {
		if _, err := os.Lstat(filepath.Join(cartella, nome)); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s c'è già (o non si guarda: %v): la prova non tocca niente", nome, err)
		}
		s, _, err := lancia(30, ctl("show", "-p", "LoadState", "--value", nome)...)
		if err != nil || strings.TrimSpace(s) != "not-found" {
			t.Fatalf("%s: LoadState %q (%v), voluto not-found: la prova non tocca niente", nome, s, err)
		}
	}
	// nostre: systemd ha caricato proprio i file scritti qui; prima di saperlo non si avvia e non si ferma niente.
	nostre := false
	t.Cleanup(func() {
		pulisci := func(arg ...string) {
			if _, _, err := lancia(30, arg...); err != nil {
				t.Errorf("pulizia: %v", err)
			}
		}
		// Prima quella che tiene, poi quella in crash.
		for _, nome := range []string{unitàCheLaTiene, unitàInCrash} {
			file := filepath.Join(cartella, nome)
			switch b, err := os.ReadFile(file); {
			case err == nil && strings.Contains(string(b), segno):
				if nostre {
					pulisci(ctl("stop", nome)...)
				}
				pulisci("rm", "-f", "--", file)
			case !errors.Is(err, fs.ErrNotExist):
				t.Errorf("pulizia: %s non è di questa prova, resta lì (%v)", file, err)
			}
		}
		pulisci(ctl("daemon-reload")...)
	})

	b := bancoRiavvii{dir: dir}
	b.scrivi(t, "programma", testoProgrammaInCrash(dir, "600", os.Getpid()))
	b.prepara(t, 0, 0)
	for nome, testo := range unità {
		b.scrivi(t, nome, testo)
		// conv=excl: mai sopra un file che c'è.
		esegui("dd", "if="+filepath.Join(dir, nome), "of="+filepath.Join(cartella, nome), "conv=excl", "status=none")
		esegui("chmod", "0644", "--", filepath.Join(cartella, nome))
	}
	esegui(ctl("daemon-reload")...)
	// Un'unità con lo stesso nome in una cartella che viene prima vincerebbe sulla nostra.
	for nome := range unità {
		s, _, err := lancia(30, ctl("show", "-p", "FragmentPath", "--value", nome)...)
		if voluto := filepath.Join(cartella, nome); err != nil || strings.TrimSpace(s) != voluto {
			t.Fatalf("%s caricata da %q (%v), voluto %s: la prova non avvia niente", nome, strings.TrimSpace(s), err, voluto)
		}
	}
	nostre = true
	// Senza una seconda unità attiva che la vuole, systemd scarica quella ferma e il conto torna a 0 da solo: gestrip.service,
	// abilitata, resta caricata.
	esegui(ctl("start", unitàCheLaTiene)...)

	servizio := &servizioCheRicorda{Servizio: servizioSystemctl{
		programma: copione(t, corpoSystemctlDiProva(unitàInCrash, comeSystemctl)), tempo: 30 * time.Second}}
	a := &ambiente{servizio: servizio, salute: salutePronta(filepath.Join(dir, "pronto")), tempoAvvio: time.Minute,
		intervalloAvvio: 200 * time.Millisecond,
		// Il processo è di root: il suo /proc/<pid>/exe da utente normale non si legge, e non è quello che si prova qui.
		stessoBinario: func(int, string) error { return nil }}
	ctx := context.Background()

	// daCapo: servizio fermo, conto azzerato, programma preparato. Poi si avvia come fa l'aiutante.
	daCapo := func(cadute, ritardo int) {
		t.Helper()
		if err := servizio.Ferma(ctx); err != nil {
			t.Fatal(err)
		}
		esegui(ctl("reset-failed", unitàInCrash)...)
		b.prepara(t, cadute, ritardo)
	}
	aspetta := func() ([]StatoServizio, error) {
		t.Helper()
		servizio.letture = nil
		if err := servizio.Avvia(ctx); err != nil {
			t.Fatal(err)
		}
		_, err := a.aspettaLaVersione(ctx, "", RiavviiMassimi)
		return servizio.letture, err
	}
	conta := func(caso string, letture []StatoServizio, err error) {
		t.Helper()
		t.Logf("%s: %d letture, le ultime %+v, esito %v", caso, len(letture), letture[max(0, len(letture)-2):], err)
	}

	// 1. Ciclo di crash: decide la soglia, non il tempo massimo.
	daCapo(cadeSempre, 0)
	letture, err := aspetta()
	conta("ciclo di crash", letture, err)
	if err := giudicaCiclo(letture, err); err != nil {
		t.Errorf("ciclo di crash: %v", err)
	}

	inCrashOltreLaSoglia := func() {
		t.Helper()
		daCapo(cadeSempre, 0)
		if err := servizio.Avvia(ctx); err != nil {
			t.Fatal(err)
		}
		b.aspettaFraDueAvvii(t, servizio)
	}

	// 2. L'attesa comincia con il conto già oltre la soglia, poi il programma inciampa ancora una volta e risponde: il conto
	// di prima non deve contare. Senza fermare: così vale con ogni systemd (vedi il caso 3).
	inCrashOltreLaSoglia()
	b.prepara(t, 1, 0)
	servizio.letture = nil
	_, err = a.aspettaLaVersione(ctx, "", RiavviiMassimi)
	conta("conto già alto, poi sana", servizio.letture, err)
	if err := giudicaBaseSporca(servizio.letture, err); err != nil {
		t.Errorf("conto già alto, poi sana: %v", err)
	}

	// 3. Stop mentre aspetta il riavvio (come fa il ritorno), poi lo stesso inciampo. systemd 255 riparte dal conto di
	// prima, il 259 da zero: qui conta solo che la versione sana passi, e nel log si legge quale dei due è stato.
	inCrashOltreLaSoglia()
	if err := servizio.Ferma(ctx); err != nil {
		t.Fatal(err)
	}
	b.prepara(t, 1, 0)
	letture, err = aspetta()
	conta("stop fra due avvii, poi sana", letture, err)
	if len(letture) > 0 {
		// Il minimo, non il primo: la prima lettura può venire prima dell'azzeramento.
		minimo := slices.MinFunc(letture, func(a, b StatoServizio) int { return a.Riavvii - b.Riavvii })
		t.Logf("stop fra due avvii: conto minimo %d, finale %d", minimo.Riavvii, letture[len(letture)-1].Riavvii)
	}
	if err := errors.Join(controllaLetture(letture), err); err != nil {
		t.Errorf("stop fra due avvii, poi sana: %v", err)
	}

	// 4. Avvio lento: il processo vive e non risponde per più del tempo di RiavviiMassimi riavvii.
	daCapo(0, 2*RiavviiMassimi)
	letture, err = aspetta()
	conta("avvio lento", letture, err)
	if err := giudicaAvvioLento(letture, err); err != nil {
		t.Errorf("avvio lento: %v", err)
	}
}

// daUtente è daRoot senza sudo.
func daUtente(secondi int, arg ...string) (string, string, error) {
	ctx, annulla := context.WithTimeout(context.Background(), time.Duration(secondi)*time.Second)
	defer annulla()
	cmd := exec.CommandContext(ctx, arg[0], arg[1:]...)
	var uscita, errori bytes.Buffer
	cmd.Stdout, cmd.Stderr = &uscita, &errori
	err := cmd.Run()
	if err != nil {
		err = fmt.Errorf("%s: %w: %s", strings.Join(arg, " "), err, bytes.TrimSpace(errori.Bytes()))
	}
	return uscita.String(), errori.String(), err
}

// bancoRiavvii è la cartella con il programma di prova e i file che lo comandano.
type bancoRiavvii struct{ dir string }

func (b bancoRiavvii) scrivi(t *testing.T, nome, testo string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(b.dir, nome), []byte(testo), 0o644); err != nil {
		t.Fatal(err)
	}
}

// prepara, senza un processo che risponde: quante volte cade e dopo quanti secondi risponde. Il guasto si toglie per ultimo:
// prima il programma non legge e non scrive «cadute», quindi i due non si sovrascrivono mai, neanche su un runner lento.
func (b bancoRiavvii) prepara(t *testing.T, cadute, ritardo int) {
	t.Helper()
	// «pronto» l'ha creato il programma (da root in CI), ma la cartella è di chi lancia la prova.
	if err := os.Remove(filepath.Join(b.dir, "pronto")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	if cadute == cadeSempre {
		b.scrivi(t, "guasto", "")
		return
	}
	b.scrivi(t, "cadute", strconv.Itoa(cadute)+"\n")
	b.scrivi(t, "ritardo", strconv.Itoa(ritardo)+"\n")
	if err := os.Remove(filepath.Join(b.dir, "guasto")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

// aspettaFraDueAvvii aspetta che systemd conti più di RiavviiMassimi riavvii e torna appena ne vede uno nuovo: così manca
// quasi tutto RestartSec al prossimo, e la fermata che segue cade nell'attesa e non su un processo vivo.
func (b bancoRiavvii) aspettaFraDueAvvii(t *testing.T, s Servizio) {
	t.Helper()
	prima := RiavviiMassimi
	var st StatoServizio
	for range 300 {
		var err error
		if st, err = s.Stato(context.Background()); err != nil {
			t.Fatal(err)
		}
		if st.RiavviiNoti && st.Riavvii > prima && st.Attivo == "activating" && st.Sotto == "auto-restart" && st.PID == 0 {
			return
		}
		prima = max(prima, st.Riavvii)
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("il servizio di prova non supera %d riavvii: %+v", RiavviiMassimi, st)
}
