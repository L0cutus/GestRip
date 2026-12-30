//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/jobs"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// La prova vera del comando morto (slice 291, D-293, voce 92): `gestrip aggiorna` ucciso mentre la versione nuova è in prova. Dice che
// l'aiutante smette subito di aspettare, che gestrip-scambio.path lo fa ripartire da solo per la richiesta «riprendi» rimasta lì, e che
// i giri sono due e mai di più. Comando, aiutante, serve e unità sono quelli veri. Gira in CI (passo a sé): scrive in /opt, /etc e
// /var/lib, quindi vuole una macchina usa e getta. Con le stesse cose posate fa anche il ritorno per intero, con il comando vivo (slice 266).

const (
	accensioneProvaComandoMorto = "GESTRIP_PROVA_COMANDO_MORTO"
	// chiavettaDellaProva: il montaggio con i pacchetti e i backup. Non in /tmp: l'aiutante ha PrivateTmp e non li vedrebbe.
	chiavettaDellaProva = "/mnt/gestrip-prova-comando-morto"
	// pausaDellaProva: quanto serve aspetta prima di partire. In quel tempo il comando deve morire.
	pausaDellaProva  = 4
	guastoDellaProva = "guasto della prova: questa versione non parte mai"
)

// sostituzione cambia un pezzo di un sorgente nei soli binari della prova (go build -overlay). da ci deve essere una volta sola.
type sostituzione struct{ file, da, a string }

// sostituzioniDellaProva: la chiave fidata è quella della prova, e un disco loop vale come chiavetta (il runner non ne ha un'altra).
func sostituzioniDellaProva(chiave string) []sostituzione {
	return []sostituzione{
		{"internal/pacchetto/pacchetto.go", "var chiaviFidate = []minisign.PublicKey{}", `var chiaviFidate = func() []minisign.PublicKey {
	var k minisign.PublicKey
	if err := k.UnmarshalText([]byte("` + chiave + `")); err != nil {
		panic(err)
	}
	return []minisign.PublicKey{k}
}()`},
		{"internal/backup/dischi_linux.go", `case strings.HasPrefix(m.sorgente, "/dev/loop"):`, "case false:"},
		{"internal/backup/dischi_linux.go", `return &problemaDisco{discoLoop, fmt.Errorf("dispositivo loop %s", reale)}`, "dischi[numero] = true\n\t\treturn nil"},
	}
}

// sostituzioneDelGuasto: la nuova legge il giornale e mostra la pagina di blocco come sempre, ma se il giornale la lascia passare esce
// con un errore, prima di toccare il database.
var sostituzioneDelGuasto = sostituzione{"cmd/gestrip/main.go", "\tif err := controllaDemo(conf.Demo, o.DB); err != nil {",
	"\tif true {\n\t\treturn errors.New(\"" + guastoDellaProva + "\")\n\t}\n\tif err := controllaDemo(conf.Demo, o.DB); err != nil {"}

// preparaOverlay scrive in dir i sorgenti cambiati e l'elenco per -overlay, di cui dà il percorso.
func preparaOverlay(t *testing.T, dir string, ss []sostituzione) string {
	t.Helper()
	testi := map[string]string{}
	for _, s := range ss {
		vero, err := filepath.Abs(filepath.Join("..", "..", filepath.FromSlash(s.file)))
		must(t, err)
		if _, ok := testi[vero]; !ok {
			b, err := os.ReadFile(vero)
			must(t, err)
			testi[vero] = string(b)
		}
		if n := strings.Count(testi[vero], s.da); n != 1 {
			t.Fatalf("%s: «%s» c'è %d volte, voluta una", s.file, s.da, n)
		}
		testi[vero] = strings.Replace(testi[vero], s.da, s.a, 1)
	}
	elenco := struct{ Replace map[string]string }{map[string]string{}}
	for vero, testo := range testi {
		finto := filepath.Join(dir, fmt.Sprintf("overlay-%d-%s", len(elenco.Replace), filepath.Base(vero)))
		must(t, os.WriteFile(finto, []byte(testo), 0o600))
		elenco.Replace[vero] = finto
	}
	b, err := json.Marshal(elenco)
	must(t, err)
	f := filepath.Join(dir, "overlay.json")
	must(t, os.WriteFile(f, b, 0o600))
	return f
}

// compilaPerLaProva compila gestrip della versione ver con le sostituzioni.
func compilaPerLaProva(t *testing.T, ver string, ss []sostituzione) string {
	t.Helper()
	dir := t.TempDir()
	binario := filepath.Join(dir, "gestrip")
	b, err := exec.Command("go", "build", "-tags", "nodynamic", "-overlay", preparaOverlay(t, dir, ss), "-o", binario,
		"-ldflags=-X github.com/L0cutus/gestrip/internal/versione.Versione="+ver, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return binario
}

// pacchettoDellaProva mette in dir, che crea, il pacchetto stabile della versione ver con quel binario, firmato con priv.
func pacchettoDellaProva(t *testing.T, dir, ver, binario string, priv minisign.PrivateKey) {
	t.Helper()
	b, err := os.ReadFile(binario)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(dir, "bin"), 0o755))
	must(t, os.WriteFile(filepath.Join(dir, "bin", "gestrip"), b, 0o755))
	s := sha256.Sum256(b)
	m, err := json.Marshal(pacchetto.Manifest{Formato: pacchetto.FormatoManifest, Versione: ver, Canale: "stabile", Creato: "2026-12-30T10:00:00Z",
		File: []pacchetto.VoceFile{{Percorso: "bin/gestrip", Dimensione: int64(len(b)), SHA256: hex.EncodeToString(s[:]), Eseguibile: true}}})
	must(t, err)
	r := minisign.NewReader(bytes.NewReader(m))
	_, err = io.Copy(io.Discard, r)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, pacchetto.NomeManifest), m, 0o644))
	must(t, os.WriteFile(filepath.Join(dir, pacchetto.NomeFirma), r.SignWithComments(priv, "gestrip "+ver+" stabile", "firma di prova"), 0o644))
}

// voceJournal è una riga del giornale di systemd di un'unità, di systemd stesso o del programma.
type voceJournal struct {
	giro      string // InvocationID
	messaggio string
	tipo      string // MESSAGE_ID, solo nelle righe di systemd
	risultato string // UNIT_RESULT di «Failed with result»
	uscita    string // «exited 1»: com'è finito il processo principale
	quando    time.Time
}

// avvioDiUnità è il MESSAGE_ID di systemd per «Starting …» (SD_MESSAGE_UNIT_STARTING).
const avvioDiUnità = "7d4958e842da4a758f6c1cdc7b36dcc5"

// leggiJournal legge l'uscita di journalctl -o json, dalle righe scritte da dal in poi.
func leggiJournal(uscita string, dal time.Time) ([]voceJournal, error) {
	var voci []voceJournal
	for _, r := range strings.Split(uscita, "\n") {
		if r == "" {
			continue
		}
		var campi map[string]any
		if err := json.Unmarshal([]byte(r), &campi); err != nil {
			return nil, fmt.Errorf("riga del journal: %w: %s", err, r)
		}
		campo := func(nome string) string {
			switch v := campi[nome].(type) {
			case string:
				return v
			case []any: // un testo con caratteri che non si stampano arriva byte per byte
				var b []byte
				for _, x := range v {
					if n, ok := x.(float64); ok {
						b = append(b, byte(n))
					}
				}
				return string(b)
			}
			return ""
		}
		µs, err := strconv.ParseInt(campo("__REALTIME_TIMESTAMP"), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("riga del journal senza ora: %s", r)
		}
		v := voceJournal{giro: campo("INVOCATION_ID"), messaggio: campo("MESSAGE"), tipo: campo("MESSAGE_ID"), risultato: campo("UNIT_RESULT"),
			uscita: strings.TrimSpace(campo("EXIT_CODE") + " " + campo("EXIT_STATUS")), quando: time.UnixMicro(µs)}
		if v.giro == "" && campo("_PID") != "1" { // una riga del programma
			v.giro = campo("_SYSTEMD_INVOCATION_ID")
		}
		if !v.quando.Before(dal) {
			voci = append(voci, v)
		}
	}
	return voci, nil
}

func journalDi(t *testing.T, unità string, dal time.Time) []voceJournal {
	t.Helper()
	comandoDaRoot(t, "journalctl", "--sync")
	voci, err := leggiJournal(comandoDaRoot(t, "journalctl", "--no-pager", "-o", "json", "--since", fmt.Sprintf("@%d", dal.Unix()), "-u", unità), dal)
	must(t, err)
	return voci
}

// quanteDicono conta le righe che contengono testo.
func quanteDicono(voci []voceJournal, testo string) (n int) {
	for _, v := range voci {
		if strings.Contains(v.messaggio, testo) {
			n++
		}
	}
	return n
}

// giudicaIGiri: nel journal dell'aiutante ci sono due giri soli, e il primo è finito presto, con codice 1 e il messaggio del comando
// morto. Dà l'inizio del secondo.
func giudicaIGiri(voci []voceJournal) (secondo time.Time, err error) {
	var giri []string
	var avvii []voceJournal
	for _, v := range voci {
		if v.giro != "" && !slices.Contains(giri, v.giro) {
			giri = append(giri, v.giro)
		}
		if v.tipo == avvioDiUnità {
			avvii = append(avvii, v)
		}
		if v.risultato == "start-limit-hit" {
			return secondo, errors.New("l'aiutante ha superato il tetto di avvii")
		}
	}
	if len(giri) != 2 || len(avvii) != 2 || avvii[0].giro != giri[0] || avvii[1].giro != giri[1] {
		return secondo, fmt.Errorf("giri dell'aiutante %q, avvii %+v: voluti due", giri, avvii)
	}
	const morto = "il comando che aspettava l'esito non c'è più e GestRip mostra la pagina di blocco"
	var detto, codice, risultato bool
	var fine time.Time
	for _, v := range voci {
		if strings.Contains(v.messaggio, morto) {
			if v.giro != giri[0] {
				return secondo, fmt.Errorf("il messaggio del comando morto è di un altro giro: %+v", v)
			}
			detto = true
		}
		if v.giro == giri[0] {
			codice = codice || v.uscita == "exited 1"
			if v.risultato == "exit-code" {
				risultato, fine = true, v.quando
			}
		}
	}
	if !detto || !codice || !risultato {
		return secondo, fmt.Errorf("primo giro: messaggio del comando morto %v, codice 1 %v, risultato exit-code %v", detto, codice, risultato)
	}
	if d := fine.Sub(avvii[0].quando); d > 2*time.Minute { // il tempo massimo è scambio.TempoAvvio, 15 minuti
		return secondo, fmt.Errorf("il primo giro è durato %v: ha aspettato troppo", d)
	}
	return avvii[1].quando, nil
}

func rispondeOk() bool {
	b, err := exec.Command("curl", "-fsS", "--max-time", "2", "http://"+scambio.IndirizzoSalute+"/healthz").Output()
	return err == nil && string(b) == "ok"
}

// uccidiInProva lancia il vero `gestrip aggiorna` dal percorso di current e lo uccide appena lo stato dice «prova-in-corso», prima che
// serve della nuova sia partito. Dà l'id dell'operazione.
func uccidiInProva(t *testing.T, ver string) string {
	t.Helper()
	uscita, err := os.Create(filepath.Join(t.TempDir(), "aggiorna.txt"))
	must(t, err)
	defer func() { _ = uscita.Close() }() // solo per il log
	dice := func() string {
		b, _ := os.ReadFile(uscita.Name())
		return string(b)
	}
	cmd := exec.Command(scambio.Programma, "aggiorna", filepath.Join(chiavettaDellaProva, "gestrip-"+ver))
	cmd.Stdout, cmd.Stderr = uscita, uscita
	must(t, cmd.Start())
	finito := make(chan error, 1)
	go func() { finito <- cmd.Wait() }()
	id := ""
	for fine := time.Now().Add(2 * time.Minute); id == ""; {
		select {
		case err := <-finito:
			t.Fatalf("gestrip aggiorna è finito da solo: %v\n%s", err, dice())
		case <-time.After(20 * time.Millisecond):
		}
		s, _, err := aggiorna.LeggiStato(scambio.FileStato)
		if err == nil && s.UltimoScambio.A == ver && s.UltimoScambio.Esito == aggiorna.EsitoProvaInCorso {
			id = s.UltimoScambio.Id
		} else if time.Now().After(fine) {
			_ = cmd.Process.Kill()
			t.Fatalf("la nuova non è mai in prova: stato %+v %v\n%s", s.UltimoScambio, err, dice())
		}
	}
	must(t, cmd.Process.Kill()) // SIGKILL
	if err := <-finito; err == nil {
		t.Fatal("il comando è finito bene prima dell'uccisione")
	}
	if s := mostra(t, scambio.NomeServizio, "SubState"); s != "dead" && s != "start-pre" {
		t.Fatalf("comando ucciso troppo tardi: gestrip.service è già %q", s)
	}
	if let := giornale.Leggi(scambio.CartellaDati); let.Stato != giornale.Interrotta || let.Reg.Id != id {
		t.Fatalf("giornale dopo l'uccisione: %v", let.Stato)
	}
	t.Logf("comando ucciso:\n%s", dice())
	return id
}

// seguiFinoA aspetta l'esito voluto senza dare nessun comando. Prima di lui valgono solo i due esiti di passaggio. Dice se nel
// frattempo si è vista la pagina di blocco.
func seguiFinoA(t *testing.T, id, voluto string, tetto time.Duration) (vista bool) {
	t.Helper()
	aspettaChe(t, "l'aiutante non ha scritto «"+voluto+"»", tetto, func() bool {
		vista = vista || paginaDiBlocco("si è interrotto a metà")
		s, _, err := aggiorna.LeggiStato(scambio.FileStato)
		if err != nil {
			return false // riscritto in questo momento
		}
		switch u := s.UltimoScambio; {
		case u.Id != id:
			t.Fatalf("lo stato parla di un'altra operazione: %+v", u)
		case u.Esito == voluto:
			return true
		case u.Esito != aggiorna.EsitoProvaInCorso && u.Esito != aggiorna.EsitoCambioInCorso:
			t.Fatalf("esito inatteso: %+v", u)
		}
		return false
	})
	return vista
}

// dopoIDueGiri: passato RestartSec non è partito nessun altro giro, la unit path aspetta ancora e la richiesta non c'è più. Dà l'inizio
// del secondo giro.
func dopoIDueGiri(t *testing.T, id string, dal time.Time, vista bool) time.Time {
	t.Helper()
	aspettaChe(t, "l'aiutante non finisce", time.Minute, func() bool {
		s := mostra(t, scambio.NomeAiutante, "ActiveState")
		return s == "inactive" || s == "failed"
	})
	time.Sleep(40 * time.Second) // oltre RestartSec
	secondo, err := giudicaIGiri(journalDi(t, scambio.NomeAiutante, dal))
	if err != nil {
		t.Error(err)
	}
	if s := mostra(t, "gestrip-scambio.path", "ActiveState"); s != "active" {
		t.Errorf("gestrip-scambio.path è %q", s)
	}
	if s := mostra(t, scambio.NomeAiutante, "Result"); s == "start-limit-hit" {
		t.Errorf("l'aiutante è in %q", s)
	}
	if _, err := os.Lstat(scambio.FileRichiesta); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("la richiesta c'è ancora: %v", err)
	}
	// La pagina esce da sola ogni dieci minuti: che non chieda un terzo giro lo dice questo segno, senza aspettarli.
	acc, err := scambio.Accensione()
	must(t, err)
	if già, err := scambio.GiàTentata(scambio.FileRipresa, id, acc); err != nil || !già {
		t.Errorf("il tentativo di questa accensione non è segnato: %v %v", già, err)
	}
	// La pagina fra i due giri dura pochi secondi: se la prova non l'ha colta, deve averla detta serve. Quella dopo «fallito» non conta.
	fraIGiri := slices.DeleteFunc(journalDi(t, scambio.NomeServizio, dal), func(v voceJournal) bool { return !v.quando.Before(secondo) })
	detta := quanteDicono(fraIGiri, "mostro la pagina di blocco")
	t.Logf("pagina di blocco: vista %v, nel journal %d volte", vista, detta)
	if !vista && detta == 0 {
		t.Error("la pagina di blocco non c'è mai stata")
	}
	return secondo
}

// tornaDaSola: `gestrip aggiorna` alla 1.5.1 guasta, lasciato vivo. L'aiutante vede i riavvii e rimette da solo la 1.5.0 con il database di
// prima, in un giro solo, e il comando esce dicendolo.
func tornaDaSola(t *testing.T, percorso string) {
	// Un segno scritto adesso, con la 1.5.0 al lavoro: la copia fatta per l'aggiornamento di prima, dalla 1.4.0, non ce l'ha.
	const segno = "2026-12-31T11:22:33.000000Z"
	d, err := db.ApriEsistente(percorso)
	must(t, err)
	e, err := d.Scrittura.Exec(`UPDATE impostazioni SET aggiornata_il = ? WHERE chiave = ?`, segno, jobs.ChiaveGiorniApertura)
	must(t, errors.Join(err, d.Chiudi()))
	if n, err := e.RowsAffected(); err != nil || n != 1 {
		t.Fatalf("segno nel database: %d righe, %v", n, err)
	}
	dal := time.Now()
	prima, err := os.Stat(percorso)
	must(t, err)
	ctx, annulla := context.WithTimeout(context.Background(), 4*time.Minute)
	defer annulla()
	b, err := exec.CommandContext(ctx, scambio.Programma, "aggiorna", filepath.Join(chiavettaDellaProva, "gestrip-1.5.1")).CombinedOutput()
	detto := string(b)
	t.Logf("comando finito in %.1f s: %v\n%s", time.Since(dal).Seconds(), err, detto)
	var uscita *exec.ExitError
	if !errors.As(err, &uscita) || uscita.ExitCode() != uscitaNienteCambiato ||
		!strings.Contains(detto, "la versione 1.5.1 non rispondeva e GestRip è tornato da solo alla versione 1.5.0 con il database di prima") {
		t.Fatalf("il comando non dice il ritorno: %v", err)
	}
	// L'aiutante esce poco dopo l'esito, e senza Restart= resta fermo: il caso dopo conta solo i suoi giri.
	aspettaChe(t, "l'aiutante non finisce", time.Minute, func() bool {
		s := mostra(t, scambio.NomeAiutante, "ActiveState")
		return s == "inactive" || s == "failed"
	})

	s, _, err := aggiorna.LeggiStato(scambio.FileStato)
	must(t, err)
	u := s.UltimoScambio
	if u.Esito != aggiorna.EsitoRitornato || u.Da != "1.5.0" || u.A != "1.5.1" || !strings.Contains(u.Messaggio, "la versione nuova non resta in funzione") {
		t.Fatalf("stato %+v", u)
	}
	if let := giornale.Leggi(scambio.CartellaDati); let.Stato != giornale.FallitaConRitorno || let.Reg.Id != u.Id {
		t.Errorf("giornale %v", let.Stato)
	}
	if c, err := aggiorna.Corrente(scambio.Radice); err != nil || c.String() != "1.5.0" {
		t.Errorf("current %v %v", c, err)
	}
	// La 1.5.1 non si reinstalla: il ritorno non abbassa il massimo.
	if m, err := aggiorna.MassimoInstallato(scambio.Radice, scambio.FileStato); err != nil || m != "1.5.1" {
		t.Errorf("massimo installato %q %v", m, err)
	}
	giri := 0
	for _, v := range journalDi(t, scambio.NomeAiutante, dal) {
		if v.tipo == avvioDiUnità {
			giri++
		}
	}
	if giri != 1 {
		t.Errorf("giri dell'aiutante: %d, voluto uno", giri)
	}
	if n := quanteDicono(journalDi(t, scambio.NomeServizio, dal), guastoDellaProva); n <= scambio.RiavviiMassimi {
		t.Errorf("la nuova guasta è caduta %d volte, volute più di %d", n, scambio.RiavviiMassimi)
	}

	// Il database che aveva la nuova è da parte, e al suo posto c'è la copia fatta per questo aggiornamento, con il segno.
	daParte, err := os.Stat(u.DatiNuovi)
	must(t, err)
	adesso, err := os.Stat(percorso)
	must(t, err)
	if !os.SameFile(daParte, prima) || os.SameFile(adesso, prima) {
		t.Errorf("il database di prima non è al suo posto (dati della nuova in %s)", u.DatiNuovi)
	}
	d, err = db.ApriEsistente(percorso)
	must(t, err)
	var valore string
	err = d.Lettura.QueryRow(`SELECT aggiornata_il FROM impostazioni WHERE chiave = ?`, jobs.ChiaveGiorniApertura).Scan(&valore)
	if err := errors.Join(err, d.Chiudi()); err != nil || valore != segno {
		t.Errorf("nel database di prima il segno è %q, voluto %q (%v)", valore, segno, err)
	}

	// Risponde proprio la 1.5.0.
	if !rispondeOk() {
		t.Error("la 1.5.0 non risponde")
	}
	file := strings.Fields(comandoDaRoot(t, "stat", "-L", "-c", "%d:%i", "/proc/"+mostra(t, scambio.NomeServizio, "MainPID")+"/exe",
		filepath.Join(scambio.Radice, aggiorna.CartellaReleases, "1.5.0", "bin", "gestrip")))
	if len(file) != 2 || file[0] != file[1] {
		t.Errorf("il processo del servizio non è la 1.5.0: %q", file)
	}

	// Il caso dopo vuole che non ci siano database messi da parte: questi li toglie chi li ha fatti nascere.
	messi, err := filepath.Glob(percorso + ".dopo-*")
	must(t, err)
	for _, f := range messi {
		must(t, os.Remove(f))
	}
}

func TestComandoMortoConSystemdVero(t *testing.T) {
	if os.Getenv(accensioneProvaComandoMorto) != "1" {
		t.Skipf("prova vera con sudo e systemd, solo in CI; si accende con %s=1", accensioneProvaComandoMorto)
	}
	// Da qui in poi niente salti: quello che manca è un errore.
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Fatal("la prova crea e cancella in /opt, /etc e /var/lib: gira solo sulla macchina usa e getta di GitHub")
	}
	io, err := user.Current()
	must(t, err)
	if io.Uid == "0" {
		t.Fatal("la prova va lanciata da un utente normale: è lui l'utente del servizio")
	}
	comandoDaRoot(t, "true")
	unità := []string{"gestrip.service", "gestrip-scambio.path", "gestrip-scambio.service"}
	const cartellaUnità = "/etc/systemd/system/"
	cartellaConf := filepath.Dir(apparecchio.PercorsoConfigurazione)
	cartelle := []string{scambio.Radice, scambio.CartellaStato, scambio.CartellaDati, cartellaConf, cartellaUnità + "gestrip.service.d", chiavettaDellaProva}
	luoghi := slices.Clone(cartelle)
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

	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	must(t, err)
	comuni := sostituzioniDellaProva(pub.String())
	vecchia := compilaPerLaProva(t, "1.4.0", comuni)
	buona := compilaPerLaProva(t, "1.5.0", comuni)
	guasta := compilaPerLaProva(t, "1.6.0", append(slices.Clone(comuni), sostituzioneDelGuasto))
	// Un numero suo, fra la buona e la 1.6.0: una versione tornata indietro non si reinstalla.
	guastaVivo := compilaPerLaProva(t, "1.5.1", append(slices.Clone(comuni), sostituzioneDelGuasto))

	dir := t.TempDir()
	inizio := time.Now()
	var creati []string // solo quello che ha creato la prova
	montata := false
	t.Cleanup(func() {
		if t.Failed() {
			s, _ := lanciaDaRoot("journalctl", "--no-pager", "-n", "400", "--since", fmt.Sprintf("@%d", inizio.Unix()),
				"-u", "gestrip.service", "-u", "gestrip-scambio.service", "-u", "gestrip-scambio.path")
			t.Log(s)
		}
		for _, u := range []string{"gestrip-scambio.path", "gestrip-scambio.service", "gestrip.service"} {
			if slices.Contains(creati, cartellaUnità+u) {
				if s, err := lanciaDaRoot("systemctl", "stop", u); err != nil {
					t.Errorf("fermata di %s: %v %s", u, err, s)
				}
				_, _ = lanciaDaRoot("systemctl", "reset-failed", u) // dà errore se non è «failed»: il caso B ci lascia l'aiutante
			}
		}
		if montata {
			if _, err := lanciaDaRoot("umount", chiavettaDellaProva); err != nil {
				t.Error(err)
				creati = slices.DeleteFunc(creati, func(l string) bool { return l == chiavettaDellaProva })
			}
		}
		for _, l := range creati {
			if _, err := lanciaDaRoot("rm", "-rf", "--one-file-system", "--", l); err != nil {
				t.Error(err)
			}
		}
		if _, err := lanciaDaRoot("systemctl", "daemon-reload"); err != nil {
			t.Error(err)
		}
	})
	for _, l := range cartelle { // mkdir senza -p: se nel frattempo c'è, si ferma
		comandoDaRoot(t, "mkdir", "-m", "0755", l)
		creati = append(creati, l)
	}
	versione := filepath.Join(scambio.Radice, aggiorna.CartellaReleases, "1.4.0")
	comandoDaRoot(t, "install", "-d", "-m", "0755", scambio.Radice+"/releases", versione, versione+"/bin")
	comandoDaRoot(t, "install", "-m", "0755", vecchia, versione+"/bin/gestrip")
	comandoDaRoot(t, "ln", "-s", "releases/1.4.0", scambio.Radice+"/current")
	comandoDaRoot(t, "install", "-d", "-m", "0700", "-o", io.Uid, "-g", io.Gid, scambio.CartellaDati, scambio.CartellaRichiesta)

	// La chiavetta: un file system suo, dell'utente del servizio, con i pacchetti.
	disco := filepath.Join(dir, "chiavetta.img")
	must(t, os.WriteFile(disco, nil, 0o600))
	must(t, os.Truncate(disco, 2<<30))
	comandoDaRoot(t, "mkfs.ext4", "-q", "-F", disco)
	comandoDaRoot(t, "mount", "-o", "loop", disco, chiavettaDellaProva)
	montata = true
	comandoDaRoot(t, "chown", io.Uid+":"+io.Gid, chiavettaDellaProva)
	pacchettoDellaProva(t, chiavettaDellaProva+"/gestrip-1.5.0", "1.5.0", buona, priv)
	pacchettoDellaProva(t, chiavettaDellaProva+"/gestrip-1.6.0", "1.6.0", guasta, priv)
	pacchettoDellaProva(t, chiavettaDellaProva+"/gestrip-1.5.1", "1.5.1", guastaVivo, priv)

	// posa mette un file di root dove non c'è niente.
	posa := func(dove, testo string) {
		t.Helper()
		f := filepath.Join(dir, "da-posare")
		must(t, os.WriteFile(f, []byte(testo), 0o644))
		comandoDaRoot(t, "dd", "if="+f, "of="+dove, "conv=excl", "status=none")
		if !slices.Contains(cartelle, filepath.Dir(dove)) {
			creati = append(creati, dove)
		}
		comandoDaRoot(t, "chmod", "0644", dove)
	}
	posa(apparecchio.PercorsoConfigurazione, "backup_chiavetta = "+chiavettaDellaProva+"\n")
	utente := regexp.MustCompile(`(?m)^(User|Group)=.*$`)
	for _, u := range unità {
		b, err := os.ReadFile(filepath.Join("..", "..", "deploy", u))
		must(t, err)
		testo := string(b)
		if u == "gestrip.service" {
			// Come nella prova della ripresa: l'utente della prova e niente volume cifrato, che qui non c'è.
			testo = utente.ReplaceAllStringFunc(testo, func(r string) string {
				if strings.HasPrefix(r, "User") {
					return "User=" + io.Uid
				}
				return "Group=" + io.Gid
			})
			testo = metti(t, testo, "/bin/gestrip serve", "/bin/gestrip serve -senza-volume-cifrato -senza-lavori-automatici")
		}
		posa(cartellaUnità+u, testo)
	}
	// Solo della prova: il tempo per uccidere il comando prima che serve della nuova legga il giornale.
	posa(cartellaUnità+"gestrip.service.d/prova.conf", fmt.Sprintf("[Service]\nExecStartPre=/usr/bin/sleep %d\n", pausaDellaProva))

	percorso := filepath.Join(scambio.CartellaDati, scambio.NomeDatabase)
	d, err := db.Apri(percorso)
	must(t, err)
	_, err = d.Migra(context.Background(), clock.Sistema{})
	must(t, err)
	// Il negozio apre solo fra tre giorni: si aggiorna a qualunque ora giri la prova.
	giorno := int(time.Now().In(clock.Roma).AddDate(0, 0, 3).Weekday())
	if giorno == 0 {
		giorno = 7
	}
	_, err = d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, '2026-12-30T10:00:00.000000Z')`,
		jobs.ChiaveGiorniApertura, strconv.Itoa(giorno))
	must(t, errors.Join(err, d.Chiudi()))
	_, err = backup.CreaChiave(scambio.CartellaDati, time.Now())
	must(t, err)

	comandoDaRoot(t, "systemctl", "daemon-reload")
	comandoDaRoot(t, "systemctl", "start", "gestrip-scambio.path")
	comandoDaRoot(t, "systemctl", "start", "gestrip.service")
	aspettaChe(t, "la 1.4.0 non risponde", time.Minute, rispondeOk)

	// Da qui la prova lancia il comando, di solito lo uccide, e guarda: nessun systemctl che avvia, ferma o riavvia.
	buonaFinita := t.Run("nuova buona", func(t *testing.T) {
		dal := time.Now()
		id := uccidiInProva(t, "1.5.0")
		vista := seguiFinoA(t, id, aggiorna.EsitoRiuscito, 2*time.Minute)
		aspettaChe(t, "serve non ha chiuso il giornale", time.Minute, func() bool {
			return giornale.Leggi(scambio.CartellaDati).Stato == giornale.Riuscita
		})
		aspettaChe(t, "la 1.5.0 non risponde", time.Minute, rispondeOk)
		t.Logf("aggiornamento finito da solo in %.1f s", time.Since(dal).Seconds())
		dopoIDueGiri(t, id, dal, vista)
		if s, _, err := aggiorna.LeggiStato(scambio.FileStato); err != nil || s.UltimoScambio.Id != id || s.UltimoScambio.Esito != aggiorna.EsitoRiuscito {
			t.Errorf("stato %+v %v", s.UltimoScambio, err)
		}
		if let := giornale.Leggi(scambio.CartellaDati); let.Stato != giornale.Riuscita || let.Reg.Id != id {
			t.Errorf("giornale %v", let.Stato)
		}
		if c, err := aggiorna.Corrente(scambio.Radice); err != nil || c.String() != "1.5.0" {
			t.Errorf("current %v %v", c, err)
		}
		if !rispondeOk() {
			t.Error("la 1.5.0 non risponde più")
		}
	})
	if !buonaFinita {
		return // la nuova guasta parte dalla 1.5.0 al lavoro
	}

	// Lascia la 1.5.0 al lavoro sul database di prima, con il giornale chiuso: da lì parte il caso dopo.
	tornata := t.Run("nuova guasta, comando vivo", func(t *testing.T) { tornaDaSola(t, percorso) })
	if !tornata {
		return
	}

	t.Run("nuova guasta", func(t *testing.T) {
		dal := time.Now()
		id := uccidiInProva(t, "1.6.0")
		// A servizio fermo: da qui nessuno deve scrivere nel database.
		database := func() (b [2][]byte) {
			t.Helper()
			for i, suffisso := range []string{"", "-wal"} {
				var err error
				if b[i], err = os.ReadFile(percorso + suffisso); err != nil && (i == 0 || !errors.Is(err, fs.ErrNotExist)) {
					t.Fatal(err)
				}
			}
			return b
		}
		prima := database()
		vista := seguiFinoA(t, id, aggiorna.EsitoFallito, 4*time.Minute)
		s, _, err := aggiorna.LeggiStato(scambio.FileStato)
		must(t, err)
		aspettaChe(t, "dopo «fallito» la pagina di blocco non si vede", time.Minute, func() bool { return paginaDiBlocco("si è interrotto a metà") })
		fermata := mostra(t, "gestrip.service", "InvocationID")
		t.Logf("fallito da solo in %.1f s: %s", time.Since(dal).Seconds(), s.UltimoScambio.Messaggio)
		secondo := dopoIDueGiri(t, id, dal, vista)
		// L'ora nello stato è al secondo.
		if s.UltimoScambio.Quando.Before(secondo.Truncate(time.Second)) {
			t.Errorf("«fallito» scritto alle %v, prima del secondo giro (%v)", s.UltimoScambio.Quando, secondo)
		}
		if !strings.Contains(s.UltimoScambio.Messaggio, "non torno indietro da solo") {
			t.Errorf("motivo: %q", s.UltimoScambio.Messaggio)
		}
		if n := quanteDicono(journalDi(t, scambio.NomeServizio, dal), guastoDellaProva); n <= scambio.RiavviiMassimi {
			t.Errorf("la nuova guasta è caduta %d volte, volute più di %d", n, scambio.RiavviiMassimi)
		}
		if ora, _, err := aggiorna.LeggiStato(scambio.FileStato); err != nil || ora.UltimoScambio != s.UltimoScambio {
			t.Errorf("stato cambiato dopo «fallito»: %+v %v", ora.UltimoScambio, err)
		}
		if c, err := aggiorna.Corrente(scambio.Radice); err != nil || c.String() != "1.6.0" {
			t.Errorf("current %v %v", c, err)
		}
		if ora := database(); !bytes.Equal(ora[0], prima[0]) || !bytes.Equal(ora[1], prima[1]) {
			t.Error("il database è cambiato")
		}
		if messi, err := filepath.Glob(percorso + ".dopo-*"); err != nil || len(messi) != 0 {
			t.Errorf("database messi da parte: %q %v", messi, err)
		}
		if u := mostra(t, "gestrip.service", "InvocationID"); u != fermata || !paginaDiBlocco("si è interrotto a metà") {
			t.Errorf("la pagina di blocco non è rimasta su: %q, poi %q", fermata, u)
		}
	})
}

// Chi cambia uno dei sorgenti che la prova sostituisce lo scopre qui, senza root.
func TestSostituzioniDelComandoMorto(t *testing.T) {
	pub, _, err := minisign.GenerateEdDSAKey(rand.Reader)
	must(t, err)
	dir := t.TempDir()
	preparaOverlay(t, dir, append(sostituzioniDellaProva(pub.String()), sostituzioneDelGuasto))
	file, err := filepath.Glob(filepath.Join(dir, "overlay-*.go"))
	must(t, err)
	if len(file) != 3 {
		t.Fatalf("sorgenti cambiati: %q, voluti tre", file)
	}
	for _, f := range file {
		if _, err := parser.ParseFile(token.NewFileSet(), f, nil, 0); err != nil {
			t.Error(err)
		}
	}
}

// Il giudizio sui giri, con righe come quelle di systemd 255.
func TestGiudizioSuiGiriDellAiutante(t *testing.T) {
	riga := func(secondi int, giro, altro string) string {
		return fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"%d","INVOCATION_ID":"%s",%s}`, (1000+secondi)*1_000_000, giro, altro)
	}
	const avvio = `"MESSAGE_ID":"` + avvioDiUnità + `","MESSAGE":"Starting"`
	morto := fmt.Sprintf(`{"__REALTIME_TIMESTAMP":"1020000000","_SYSTEMD_INVOCATION_ID":"a","MESSAGE":"gestrip: scambio: %s: nessun esito"}`,
		"il comando che aspettava l'esito non c'è più e GestRip mostra la pagina di blocco")
	uscita, risultato := `"EXIT_CODE":"exited","EXIT_STATUS":"1"`, `"UNIT_RESULT":"exit-code"`
	primo := []string{riga(0, "a", avvio), morto, riga(20, "a", uscita), riga(20, "a", risultato)}
	for nome, c := range map[string]struct {
		righe []string
		va    bool
	}{
		"due giri":              {append(slices.Clone(primo), riga(21, "b", avvio)), true},
		"un giro solo":          {primo, false},
		"una catena":            {append(slices.Clone(primo), riga(21, "b", avvio), riga(30, "c", avvio)), false},
		"senza messaggio":       {[]string{primo[0], primo[2], primo[3], riga(21, "b", avvio)}, false},
		"senza codice":          {[]string{primo[0], primo[1], primo[3], riga(21, "b", avvio)}, false},
		"messaggio del secondo": {[]string{primo[0], primo[2], primo[3], riga(21, "b", avvio), strings.Replace(morto, `:"a"`, `:"b"`, 1)}, false},
		"primo giro lungo":      {[]string{primo[0], morto, primo[2], riga(900, "a", risultato), riga(901, "b", avvio)}, false},
		"tetto di avvii":        {append(slices.Clone(primo), riga(21, "b", avvio), riga(22, "b", `"UNIT_RESULT":"start-limit-hit"`)), false},
	} {
		voci, err := leggiJournal(strings.Join(c.righe, "\n")+"\n", time.Unix(1000, 0))
		must(t, err)
		secondo, err := giudicaIGiri(voci)
		if (err == nil) != c.va || (c.va && !secondo.Equal(time.Unix(1021, 0))) {
			t.Errorf("%s: %v %v", nome, secondo, err)
		}
	}
	if voci, err := leggiJournal(primo[0]+"\n", time.Unix(1001, 0)); err != nil || len(voci) != 0 {
		t.Errorf("una riga di prima: %+v %v", voci, err)
	}
	if voci, err := leggiJournal(`{"__REALTIME_TIMESTAMP":"1","MESSAGE":[99,195,168]}`, time.Time{}); err != nil || voci[0].messaggio != "cè" {
		t.Errorf("messaggio a byte: %+v %v", voci, err)
	}
}

// Il passo della CI c'è, accende la prova e pretende la riga del suo PASS.
func TestPassoDelComandoMortoInCI(t *testing.T) {
	controllaPassoInCI(t, "comando morto con systemd vero", accensioneProvaComandoMorto, "TestComandoMortoConSystemdVero", "comando-morto.txt")
}
