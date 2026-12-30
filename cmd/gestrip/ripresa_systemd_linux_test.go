//go:build linux

package main

import (
	"bytes"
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

	"github.com/L0cutus/gestrip/internal/aggiorna"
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
				_, _ = lanciaDaRoot("systemctl", "disable", "--now", u)
			}
		}
		if slices.Contains(creati, scambio.Radice) {
			if _, err := lanciaDaRoot("chattr", "-i", scambio.Radice); err != nil { // il punto 5
				t.Error(err)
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
	// Con la pagina di blocco accesa l'avvio dell'aiutante non fa niente: la pagina esce da sola e systemd riavvia dopo 30 s (277).
	aspetta("il giornale è ancora fermo", 2*time.Minute, func() bool {
		return giornale.Leggi(scambio.CartellaDati).Stato == giornale.FallitaConRitorno
	})
	aspetta("/healthz non risponde", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	t.Logf("ripartito da solo in %.1f s", time.Since(partenza).Seconds())

	// 1b. Un secondo serve lanciato a mano (slice 285, voce 87): fermare il servizio non lo tocca, il suo lucchetto resta tenuto e
	// l'aiutante lo vede; con il lucchetto preso il servizio non parte, e lasciato riparte da solo.
	must(t, giornale.PreparaLucchettoServe(scambio.CartellaDati))
	aMano := exec.Command(scambio.Radice+"/current/bin/gestrip", "serve", "-db", percorso, "-senza-volume-cifrato", "-senza-lavori-automatici",
		"-interna", "127.0.0.1:18081", "-pubblica", "127.0.0.1:18082")
	must(t, aMano.Start())
	t.Cleanup(func() { _ = aMano.Process.Kill() }) // se la prova si ferma prima
	aspetta("il serve a mano non risponde", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://127.0.0.1:18081/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
	if _, err := giornale.EscludiServe(scambio.CartellaDati); !errors.Is(err, giornale.ErrOccupato) {
		t.Errorf("servizio fermo e serve a mano acceso: %v", err)
	}
	must(t, aMano.Process.Kill())
	_ = aMano.Wait() // ucciso apposta
	ex, err := giornale.EscludiServe(scambio.CartellaDati)
	must(t, err)
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
	aspetta("con l'aiutante al lavoro il servizio non si è fermato da solo", 20*time.Second, func() bool {
		return mostra(t, "gestrip.service", "SubState") == "auto-restart"
	})
	must(t, ex.Rilascia())
	aspetta("lasciato il lucchetto GestRip non riparte da solo", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})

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
	giro := mostra(t, "gestrip-scambio.service", "InvocationID")
	bloccata := func() bool { // la pagina di blocco (slice 277)
		b, err := exec.Command("curl", "-s", "--max-time", "2", "-w", "%{http_code}", "http://"+scambio.IndirizzoSalute+"/").Output()
		return err == nil && strings.Contains(string(b), "GestRip è fermo") && strings.HasSuffix(string(b), "503")
	}
	aspetta("la pagina di blocco non si vede", time.Minute, bloccata)
	// Dopo il rifiuto non cambia niente: la pagina resta, senza riavvii. Un riavvio a mano la rimette e non chiede di nuovo.
	fermata := mostra(t, "gestrip.service", "InvocationID")
	time.Sleep(40 * time.Second) // oltre RestartSec
	if s := mostra(t, "gestrip.service", "InvocationID"); s != fermata || !bloccata() {
		t.Errorf("la pagina di blocco non è rimasta su: %q, poi %q", fermata, s)
	}
	comandoDaRoot(t, "systemctl", "restart", "gestrip.service")
	aspetta("la pagina di blocco non torna dopo un riavvio", time.Minute, bloccata)
	time.Sleep(3 * time.Second) // la unit path avrebbe avuto il tempo di scattare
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

	// 3. «dati-in-movimento» (slice 274): la prova fa la parte di gestrip aggiorna (giornale in corso, lucchetti tenuti) e
	// dell'aiutante (stato, current, fermate, avvio con gli stessi comandi). Durante lo spostamento ogni avvio da fuori si
	// ferma da solo; appena l'esito lo permette la versione giusta parte subito, con un riavvio automatico già in coda.
	// Prima si risolve a mano con la pagina di blocco ancora su (slice 277): GestRip riparte senza altri comandi.
	must(t, os.Remove(percorso+".dopo-"+id+"-20261228T210000Z-wal"))
	// Con il comando vero, che chiede a systemd se l'aiutante sta lavorando (slice 283): qui ha finito, rifiutando.
	aspetta("l'aiutante risulta ancora al lavoro", time.Minute, func() bool {
		lavora, err := scambio.AiutanteAlLavoro(context.Background())
		must(t, err)
		return !lavora
	})
	must(t, comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: percorso, Conferma: parolaRisolto, Nota: "prova"}, &bytes.Buffer{}, clock.Sistema{}))
	aspetta("dopo la risoluzione a mano GestRip non riparte", 2*time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
	nuova := filepath.Join(scambio.Radice, "releases", "1.5.0")
	build = exec.Command("go", "build", "-tags", "nodynamic", "-o", binario,
		"-ldflags=-X github.com/L0cutus/gestrip/internal/versione.Versione=1.5.0", ".")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	comandoDaRoot(t, "install", "-d", "-m", "0755", nuova, nuova+"/bin")
	comandoDaRoot(t, "install", "-m", "0755", binario, nuova+"/bin/gestrip")
	corrente := func(v string) { comandoDaRoot(t, "ln", "-sfn", "releases/"+v, scambio.Radice+"/current") }
	id = strings.Repeat("c", 32)
	esito := func(e string) {
		t.Helper()
		f := filepath.Join(t.TempDir(), "stato.json")
		sc := aggiorna.Scambio{Esito: e, Id: id, Da: "1.4.0", A: "1.5.0", Quando: time.Now().UTC().Truncate(time.Second), Messaggio: "prova"}
		if e != aggiorna.EsitoCambioInCorso && e != aggiorna.EsitoProvaInCorso {
			sc.DatiNuovi = percorso + ".dopo-" + id + "-20261229T210000Z"
		}
		must(t, aggiorna.RegistraScambio(f, sc))
		comandoDaRoot(t, "install", "-m", "0644", f, scambio.FileStato)
	}
	l, err := giornale.Prendi(scambio.CartellaDati)
	must(t, err)
	defer func() { _ = l.Rilascia() }()
	op, err := giornale.IniziaConId(l, clock.Sistema{}, operazioneAggiornamento, "1.4.0", "1.5.0", id, passiAggiornamento)
	must(t, err)
	must(t, op.Passo(2))
	la, err := giornale.PrendiAggiornamento(scambio.CartellaDati)
	must(t, err)
	defer func() { _ = la.Rilascia() }()
	// 3a. Il cambio di versione (slice 283): con «cambio-in-corso» la nuova avviata da fuori si ferma da sola, anche se current è già
	// lei; con «prova-in-corso» parte subito.
	esito(aggiorna.EsitoCambioInCorso)
	corrente("1.5.0")
	giro = mostra(t, "gestrip.service", "InvocationID")
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
	aspetta("la nuova avviata durante il cambio non si è fermata da sola", 20*time.Second, func() bool {
		return mostra(t, "gestrip.service", "InvocationID") != giro && mostra(t, "gestrip.service", "SubState") == "auto-restart"
	})
	esito(aggiorna.EsitoProvaInCorso)
	comandoDaRoot(t, "systemctl", "start", "--no-block", "gestrip.service")
	aspetta("la nuova in prova non risponde", 20*time.Second, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	esito(aggiorna.EsitoDatiInMovimento)
	comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
	for _, v := range []string{"1.5.0", "1.5.0", "1.4.0"} { // current cambia prima dell'esito
		corrente(v)
		giro := mostra(t, "gestrip.service", "InvocationID")
		_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
		aspetta("l'avvio da fuori della "+v+" non si è fermato da solo", 20*time.Second, func() bool {
			return mostra(t, "gestrip.service", "InvocationID") != giro && mostra(t, "gestrip.service", "SubState") == "auto-restart"
		})
	}
	esito(aggiorna.EsitoRitornoInCorso)
	partenza = time.Now()
	comandoDaRoot(t, "systemctl", "start", "--no-block", "gestrip.service")
	// Meno di RestartSec (30 s): parte per questo avvio, non per il riavvio automatico rimasto.
	aspetta("la versione di prima non risponde", 20*time.Second, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	t.Logf("partita dopo lo spostamento in %.1f s", time.Since(partenza).Seconds())
	giro = mostra(t, "gestrip.service", "InvocationID")
	time.Sleep(35 * time.Second) // oltre RestartSec: il riavvio automatico di prima non la tocca
	if s := mostra(t, "gestrip.service", "InvocationID"); s != giro || mostra(t, "gestrip.service", "ActiveState") != "active" {
		t.Errorf("riavviata da sola: %q, poi %q", giro, s)
	}
	must(t, errors.Join(op.Fine(giornale.EsitoFallitaConRitorno, "prova"), la.Rilascia(), l.Rilascia()))

	// 4. Un ritorno interrotto con il database di prima già rimesso e current ancora sulla nuova (slice 276): la nuova chiede,
	// l'aiutante la ferma, porta current sulla versione di prima, la controlla e la riavvia; lei chiude il giornale.
	var posto string
	aMetà := func(cifra string) { // da qui a «esito(…)» il disco com'è dopo un blackout a metà ritorno
		comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
		id = strings.Repeat(cifra, 32)
		l, err := giornale.Prendi(scambio.CartellaDati)
		must(t, err)
		op, err := giornale.IniziaConId(l, clock.Sistema{}, operazioneAggiornamento, "1.4.0", "1.5.0", id, passiAggiornamento)
		must(t, err)
		la, err := giornale.PrendiAggiornamento(scambio.CartellaDati)
		must(t, err)
		must(t, op.Passo(2))
		must(t, comandoCopiaPerIlRitorno(context.Background(), []string{id}, scambio.CartellaDati, clock.Sistema{}))
		must(t, errors.Join(la.Rilascia(), l.Rilascia()))
		posto = percorso + ".dopo-" + id + "-20261229T210000Z"
		for _, s := range []string{"", "-wal", "-shm"} {
			if err := os.Rename(percorso+s, posto+s); err != nil && (s == "" || !errors.Is(err, fs.ErrNotExist)) {
				t.Fatal(err)
			}
		}
		must(t, os.Rename(filepath.Join(scambio.CartellaDati, scambio.CartellaCopie, id, scambio.NomeDatabase), percorso))
		corrente("1.5.0")
		esito(aggiorna.EsitoDatiInMovimento)
	}
	aMetà("d")
	messo, err := os.Stat(posto)
	must(t, err)
	partenza = time.Now()
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
	// Mentre finisce il ritorno systemd deve dire che l'aiutante lavora: è la domanda di «giornale risolvi». Una richiesta scritta in quel
	// momento (slice 283: serve riacceso da un aiutante che sta uscendo) la raccoglie la unit path quando ha finito.
	alLavoro, giroAiutante := false, ""
	richiesta, err := scambio.CodificaRichiesta(scambio.Richiesta{Tipo: scambio.TipoRiprendi, Id: id})
	must(t, err)
	aspetta("il ritorno non è finito", 2*time.Minute, func() bool {
		lavora, err := scambio.AiutanteAlLavoro(context.Background())
		must(t, err)
		if _, err := os.Lstat(scambio.FileRichiesta); lavora && !alLavoro && errors.Is(err, fs.ErrNotExist) { // la sua l'ha già tolta
			alLavoro, giroAiutante = true, mostra(t, "gestrip-scambio.service", "InvocationID")
			must(t, os.WriteFile(scambio.FileRichiesta, richiesta, 0o600))
		}
		return giornale.Leggi(scambio.CartellaDati).Stato == giornale.FallitaConRitorno
	})
	aspetta("/healthz non risponde dopo il ritorno", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	t.Logf("ritorno finito da solo in %.1f s", time.Since(partenza).Seconds())
	if !alLavoro {
		t.Error("l'aiutante non è mai risultato al lavoro")
	}
	aspetta("la richiesta scritta mentre l'aiutante lavorava non è stata raccolta", time.Minute, func() bool {
		_, err := os.Lstat(scambio.FileRichiesta)
		lavora, errL := scambio.AiutanteAlLavoro(context.Background())
		must(t, errL)
		return errors.Is(err, fs.ErrNotExist) && !lavora && mostra(t, "gestrip-scambio.service", "InvocationID") != giroAiutante
	})
	if c, err := aggiorna.Corrente(scambio.Radice); err != nil || c.String() != "1.4.0" {
		t.Errorf("current %v %v", c, err)
	}
	if r := giornale.Leggi(scambio.CartellaDati).Reg; !strings.Contains(r.Errore, ritornoFinito+"1.4.0") {
		t.Errorf("giornale: %q", r.Errore)
	}
	if s, _, err := aggiorna.LeggiStato(scambio.FileStato); err != nil || s.UltimoScambio.Esito != aggiorna.EsitoRitornato {
		t.Errorf("stato %+v %v", s.UltimoScambio, err)
	}
	if ora, err := os.Stat(posto); err != nil || !os.SameFile(messo, ora) || !ora.ModTime().Equal(messo.ModTime()) {
		t.Errorf("i dati messi da parte sono cambiati: %v", err)
	}

	// 4b. La versione nuova era in prova (slice 280): lei chiede, l'aiutante la ferma, la riavvia, la controlla e la riavvia; lei chiude
	// il giornale. Senza prova.json, come dopo un aggiornamento fatto da una versione che non lo scriveva: finire si può.
	comandoDaRoot(t, "systemctl", "stop", "gestrip.service")
	id = strings.Repeat("f", 32)
	l, err = giornale.Prendi(scambio.CartellaDati)
	must(t, err)
	op, err = giornale.IniziaConId(l, clock.Sistema{}, operazioneAggiornamento, "1.4.0", "1.5.0", id, passiAggiornamento)
	must(t, err)
	la, err = giornale.PrendiAggiornamento(scambio.CartellaDati)
	must(t, err)
	must(t, op.Passo(2))
	must(t, comandoCopiaPerIlRitorno(context.Background(), []string{id}, scambio.CartellaDati, clock.Sistema{}))
	must(t, errors.Join(la.Rilascia(), l.Rilascia()))
	corrente("1.5.0")
	partenza = time.Now()
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
	aspetta("la prova non è finita", 2*time.Minute, func() bool {
		return giornale.Leggi(scambio.CartellaDati).Stato == giornale.Riuscita
	})
	aspetta("/healthz non risponde dopo la prova", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
	t.Logf("prova finita da sola in %.1f s", time.Since(partenza).Seconds())
	if r := giornale.Leggi(scambio.CartellaDati).Reg; !strings.Contains(r.Errore, "i dati ci sono tutti") { // il database vero è stato controllato
		t.Errorf("giornale: %q", r.Errore)
	}
	if c, err := aggiorna.Corrente(scambio.Radice); err != nil || c.String() != "1.5.0" {
		t.Errorf("current %v %v", c, err)
	}
	if s, _, err := aggiorna.LeggiStato(scambio.FileStato); err != nil || s.UltimoScambio.Id != id || s.UltimoScambio.Esito != aggiorna.EsitoRiuscito {
		t.Errorf("stato %+v %v", s.UltimoScambio, err)
	}
	if _, err := os.Stat(filepath.Join(scambio.CartellaDati, scambio.CartellaCopie, id, scambio.NomeDatabase)); err != nil {
		t.Errorf("la copia di prima: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(scambio.CartellaStato, scambio.NomeProva)); err != nil || !strings.Contains(string(b), `"ritorno_permesso":false`) {
		t.Errorf("segno della prova: %s %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(scambio.CartellaDati, scambio.NomeAperta)); err != nil || !strings.Contains(string(b), id) {
		t.Errorf("la nuova non ha segnato che si apriva: %s %v", b, err)
	}

	// 5. Lo stesso ritorno, ma current non si può cambiare (cartella immutabile): l'aiutante vero scrive «fallito» e riaccende
	// il servizio solo per la pagina di blocco (slice 278). La nuova trova il database di prima e non lo apre.
	aMetà("e")
	prima, err := os.ReadFile(percorso)
	must(t, err)
	comandoDaRoot(t, "chattr", "+i", scambio.Radice)
	_, _ = lanciaDaRoot("systemctl", "start", "gestrip.service")
	aspetta("l'aiutante non ha scritto «fallito»", 2*time.Minute, func() bool {
		s, _, err := aggiorna.LeggiStato(scambio.FileStato)
		return err == nil && s.UltimoScambio.Id == id && s.UltimoScambio.Esito == aggiorna.EsitoFallito
	})
	comandoDaRoot(t, "chattr", "-i", scambio.Radice) // subito: una prova uccisa la lascerebbe così
	partenza = time.Now()
	aspetta("dopo «fallito» la pagina di blocco non si vede", time.Minute, bloccata)
	t.Logf("pagina di blocco dopo «fallito» in %.1f s", time.Since(partenza).Seconds())
	fermata = mostra(t, "gestrip.service", "InvocationID")
	time.Sleep(40 * time.Second) // oltre RestartSec
	if s := mostra(t, "gestrip.service", "InvocationID"); s != fermata || !bloccata() {
		t.Errorf("la pagina di blocco dopo «fallito» non è rimasta su: %q, poi %q", fermata, s)
	}
	if c, err := aggiorna.Corrente(scambio.Radice); err != nil || c.String() != "1.5.0" {
		t.Errorf("current %v %v", c, err)
	}

	// La procedura del manuale (capitolo 15): fermare tutto, rimettere a posto, risolvere per ultimo, riaccendere. Qui non c'è il
	// timer della notte.
	comandoDaRoot(t, "systemctl", "disable", "--now", "gestrip-scambio.path")
	aspetta("l'aiutante non finisce", time.Minute, func() bool {
		return mostra(t, "gestrip-scambio.service", "ActiveState") == "inactive" ||
			mostra(t, "gestrip-scambio.service", "ActiveState") == "failed"
	})
	comandoDaRoot(t, "systemctl", "disable", "--now", "gestrip.service")
	for _, s := range []string{"-wal", "-shm"} {
		if _, err := os.Lstat(percorso + s); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("la versione della pagina di blocco ha aperto il database: %s, %v", s, err)
		}
	}
	if dopo, err := os.ReadFile(percorso); err != nil || !bytes.Equal(dopo, prima) {
		t.Errorf("il database è cambiato con la pagina di blocco accesa: %v", err)
	}
	corrente("1.4.0")
	comandoDaRoot(t, "sync", "-f", scambio.Radice)
	comandoDaRoot(t, "sync", "-f", scambio.CartellaDati)
	time.Sleep(35 * time.Second) // oltre RestartSec: fermato a mano resta fermo mentre si lavora
	if s := mostra(t, "gestrip.service", "ActiveState"); s != "inactive" {
		t.Errorf("fermato a mano, il servizio è %q", s)
	}
	if b, err := exec.Command(scambio.Radice+"/current/bin/gestrip", "giornale", "risolvi", "-conferma", "RISOLTO").CombinedOutput(); err != nil ||
		!strings.Contains(string(b), "GestRip può ripartire") {
		t.Fatalf("giornale risolvi: %v: %s", err, b)
	}
	comandoDaRoot(t, "systemctl", "enable", "--now", "gestrip.service", "gestrip-scambio.path")
	aspetta("dopo la procedura GestRip non risponde", time.Minute, func() bool {
		b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
		return err == nil && string(b) == "ok"
	})
}

// Il passo della CI c'è, accende la prova e pretende la riga del suo PASS.
func TestPassoDellaRipresaInCI(t *testing.T) {
	controllaPassoInCI(t, "ripresa dopo un blackout con systemd vero", accensioneProvaRipresa, "TestRipresaConSystemdVero", "ripresa.txt")
}

// controllaPassoInCI: ci.yml ha il passo nome, che accende la prova con la sua variabile e ne scrive l'uscita in file.
func controllaPassoInCI(t *testing.T, nome, accensione, prova, file string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	must(t, err)
	_, passo, ok := strings.Cut(string(b), "\n      - name: "+nome+"\n")
	if !ok {
		t.Fatalf("ci.yml: manca il passo «%s»", nome)
	}
	passo, _, _ = strings.Cut(passo, "\n      - ")
	var righe []string
	for _, r := range strings.Split(passo, "\n") {
		if r = strings.TrimSpace(r); r != "" && r[0] != '#' {
			righe = append(righe, r)
		}
	}
	voluto := []string{"if: ${{ !cancelled() }}", "env:", accensione + `: "1"`, "run: |", "set -o pipefail",
		`go test -tags nodynamic -v -count=1 -timeout 10m -run '^` + prova + `$' ./cmd/gestrip | tee "$RUNNER_TEMP/` + file + `"`,
		`grep -q '^--- PASS: ` + prova + ` ' "$RUNNER_TEMP/` + file + `"`}
	if strings.Join(righe, "\n") != strings.Join(voluto, "\n") {
		t.Errorf("passo della CI:\n%s\nvoluto:\n%s", strings.Join(righe, "\n"), strings.Join(voluto, "\n"))
	}
}
