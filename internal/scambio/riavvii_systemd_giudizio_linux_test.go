package scambio

import (
	"context"
	"errors"
	"fmt"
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

// Le parti pure di TestRiavviiConSystemdVero (slice 258, D-254): i testi delle due unità, il programma che cade, il
// systemctl di prova e i giudizi sui casi. Qui si provano senza systemd.

// cadeSempre, al posto del numero di cadute: il programma di prova cade finché non lo si prepara di nuovo.
const cadeSempre = -1

// testoUnitàInCrash è l'unità di prova: le righe di gestrip.service che contano per i riavvii, con RestartSec=1s e senza
// tetto di avvii (quello vero non si raggiunge mai, lo controlla TestTempiDelServizio).
func testoUnitàInCrash(segno, programma string) string {
	return "# " + segno + "\n[Unit]\nDescription=prova dei riavvii dell'aiutante\nStartLimitIntervalSec=0\n" +
		"[Service]\nType=exec\nExecStart=/bin/sh " + programma + "\nRestart=on-failure\nRestartSec=1s\nTimeoutStopSec=10s\n"
}

// testoUnitàCheLaTiene è la seconda unità: attiva, vuole la prima e così la tiene caricata.
func testoUnitàCheLaTiene(segno string) string {
	return "# " + segno + "\n[Unit]\nDescription=tiene caricata la prova dei riavvii\nWants=" + unitàInCrash + "\n" +
		"[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/bin/true\n"
}

// testoProgrammaInCrash: se il processo prova non c'è più esce senza errore, e con Restart=on-failure systemd non lo riavvia
// (una prova interrotta non lascia un servizio che cade per sempre). Finché c'è dir/guasto esce con errore senza toccare altro,
// dopo due decimi: così le letture vedono anche l'avvio, come su un runner lento; poi, finché in dir/cadute c'è un numero sopra zero lo cala di uno ed esce con errore; poi aspetta
// dir/ritardo secondi, crea dir/pronto (la salute) e resta vivo per vita secondi.
func testoProgrammaInCrash(dir, vita string, prova int) string {
	return "[ -d /proc/" + strconv.Itoa(prova) + " ] || exit 0\ncd '" + dir + "' || exit 9\n[ -e guasto ] && { sleep 0.2; exit 1; }\nread -r n < cadute || exit 9\nif [ \"$n\" -gt 0 ]; then echo $((n - 1)) > cadute; exit 1; fi\n" +
		"read -r r < ritardo || exit 9\nsleep \"$r\"\n: > pronto\nexec sleep " + vita + "\n"
}

// corpoSystemctlDiProva è il corpo di uno script che sta al posto di systemctl: cambia il nome del servizio in unità e
// lancia comando con gli stessi argomenti. Così la prova usa servizioSystemctl com'è, che conosce solo NomeServizio.
func corpoSystemctlDiProva(unità, comando string) string {
	return "for a do\n  shift\n  [ \"$a\" = " + NomeServizio + " ] && a=" + unità + "\n  set -- \"$@\" \"$a\"\ndone\nexec " + comando + " \"$@\""
}

// salutePronta risponde quando c'è il file.
type salutePronta string

func (s salutePronta) Prova(context.Context) error {
	_, err := os.Lstat(string(s))
	return err
}

// servizioCheRicorda tiene le letture dello stato riuscite.
type servizioCheRicorda struct {
	Servizio
	letture []StatoServizio
}

func (s *servizioCheRicorda) Stato(ctx context.Context) (StatoServizio, error) {
	st, err := s.Servizio.Stato(ctx)
	if err == nil {
		s.letture = append(s.letture, st)
	}
	return st, err
}

// appenaCaduto: st è l'attesa del prossimo avvio e la lettura prima non era la stessa attesa. Il numero da solo non basta: sale
// già con «auto-restart-queued», quindi una lettura durante l'avvio lo mostra prima dell'attesa che segue (CI del 28/12/2026).
func appenaCaduto(prima, st StatoServizio) bool {
	inAttesa := func(s StatoServizio) bool {
		return s.RiavviiNoti && s.Attivo == "activating" && s.Sotto == "auto-restart" && s.PID == 0
	}
	return inAttesa(st) && (!inAttesa(prima) || prima.Riavvii != st.Riavvii)
}

// controllaLetture: ce n'è almeno una, systemd dice sempre NRestarts e il servizio non è mai «failed».
func controllaLetture(letture []StatoServizio) error {
	if len(letture) == 0 {
		return errors.New("nessuna lettura dello stato")
	}
	for i, st := range letture {
		if !st.RiavviiNoti || st.Attivo == "failed" {
			return fmt.Errorf("lettura %d: %+v", i, st)
		}
	}
	return nil
}

// giudicaCiclo: l'attesa è finita per la soglia, con i riavvii contati da zero.
func giudicaCiclo(letture []StatoServizio, esito error) error {
	if err := controllaLetture(letture); err != nil {
		return err
	}
	var e *erroreCiclo
	if !errors.As(esito, &e) {
		return fmt.Errorf("esito %v, voluto il ciclo di riavvii", esito)
	}
	// Con una lettura ogni 200 ms e un riavvio al secondo la soglia si vede appena raggiunta; il doppio è per un runner lento.
	if e.da != 0 || e.a < RiavviiMassimi || e.a > 2*RiavviiMassimi {
		return fmt.Errorf("riavvii da %d a %d, voluti da 0 a circa %d", e.da, e.a, RiavviiMassimi)
	}
	return nil
}

// giudicaBaseSporca: il conto è rimasto alto per tutta l'attesa e dopo l'inciampo è salito (altrimenti la prova non dice
// niente), si è visto il servizio fra due avvii oltre il valore della soglia, e l'attesa è finita bene.
func giudicaBaseSporca(letture []StatoServizio, esito error) error {
	if err := controllaLetture(letture); err != nil {
		return err
	}
	for i, st := range letture {
		if st.Riavvii < RiavviiMassimi {
			return fmt.Errorf("lettura %d, %+v: il conto è ripartito da capo, la trappola non si è vista", i, st)
		}
	}
	if primo, ultimo := letture[0].Riavvii, letture[len(letture)-1].Riavvii; ultimo <= primo {
		return fmt.Errorf("riavvii da %d a %d: nessun inciampo durante l'attesa", primo, ultimo)
	}
	if !slices.ContainsFunc(letture, func(st StatoServizio) bool {
		return st.Attivo == "activating" && st.Sotto == "auto-restart" && st.PID == 0 && st.Riavvii >= RiavviiMassimi
	}) {
		return fmt.Errorf("mai fra due avvii con almeno %d riavvii: %+v", RiavviiMassimi, letture)
	}
	if esito != nil {
		return fmt.Errorf("versione sana rifiutata: %w", esito)
	}
	return nil
}

// giudicaAvvioLento: nessun riavvio, il processo si è visto vivo senza rispondere più volte, e l'attesa è finita bene.
func giudicaAvvioLento(letture []StatoServizio, esito error) error {
	if err := controllaLetture(letture); err != nil {
		return err
	}
	vive := 0
	for _, st := range letture {
		if st.Riavvii != 0 {
			return fmt.Errorf("riavviato: %+v", st)
		}
		if st.PID > 0 {
			vive++
		}
	}
	if vive < 5 {
		return fmt.Errorf("solo %d letture con il processo vivo: l'avvio non era lento", vive)
	}
	if esito != nil {
		return fmt.Errorf("avvio lento interrotto: %w", esito)
	}
	return nil
}

func TestGiudiziDeiRiavvii(t *testing.T) {
	ciclo := func(da, a int) error { return fmt.Errorf("fuori: %w", &erroreCiclo{da: da, a: a}) }
	lente := slices.Repeat([]StatoServizio{inFunzione(0)}, 5)
	for _, c := range []struct {
		nome    string
		giudice func([]StatoServizio, error) error
		letture []StatoServizio
		esito   error
		buono   bool
	}{
		{"ciclo", giudicaCiclo, []StatoServizio{fraDueAvvii(0), fraDueAvvii(3)}, ciclo(0, 3), true},
		{"ciclo: riuscito", giudicaCiclo, []StatoServizio{fraDueAvvii(3)}, nil, false},
		{"ciclo: tempo massimo", giudicaCiclo, []StatoServizio{fraDueAvvii(3)}, errFinto, false},
		{"ciclo: base sbagliata", giudicaCiclo, []StatoServizio{fraDueAvvii(3)}, ciclo(1, 4), false},
		{"ciclo: tardi", giudicaCiclo, []StatoServizio{fraDueAvvii(3)}, ciclo(0, 7), false},
		{"ciclo: troppo presto", giudicaCiclo, []StatoServizio{fraDueAvvii(3)}, ciclo(0, 2), false},
		{"ciclo: failed", giudicaCiclo, []StatoServizio{{Attivo: "failed", RiavviiNoti: true}, fraDueAvvii(3)}, ciclo(0, 3), false},
		{"ciclo: conto non noto", giudicaCiclo, []StatoServizio{{Attivo: "activating"}}, ciclo(0, 3), false},
		{"ciclo: nessuna lettura", giudicaCiclo, nil, ciclo(0, 3), false},
		{"base sporca", giudicaBaseSporca, []StatoServizio{fraDueAvvii(3), fraDueAvvii(4), inFunzione(4)}, nil, true},
		{"base sporca: conto azzerato", giudicaBaseSporca, []StatoServizio{fraDueAvvii(0), fraDueAvvii(3), inFunzione(4)}, nil, false},
		{"base sporca: azzerato dopo", giudicaBaseSporca, []StatoServizio{fraDueAvvii(3), fraDueAvvii(0), inFunzione(1)}, nil, false},
		{"base sporca: risalito", giudicaBaseSporca, []StatoServizio{fraDueAvvii(3), fraDueAvvii(0), inFunzione(4)}, nil, false},
		{"base sporca: conto fermo", giudicaBaseSporca, []StatoServizio{fraDueAvvii(3), inFunzione(3)}, nil, false},
		{"base sporca: mai fra due avvii", giudicaBaseSporca, []StatoServizio{inFunzione(3), inFunzione(4)}, nil, false},
		{"base sporca: rifiutata", giudicaBaseSporca, []StatoServizio{fraDueAvvii(3), fraDueAvvii(4)}, ciclo(3, 4), false},
		{"avvio lento", giudicaAvvioLento, lente, nil, true},
		{"avvio lento: pochi", giudicaAvvioLento, lente[:4], nil, false},
		{"avvio lento: riavviato", giudicaAvvioLento, append(slices.Clone(lente), inFunzione(1)), nil, false},
		{"avvio lento: interrotto", giudicaAvvioLento, lente, ciclo(0, 3), false},
	} {
		if err := c.giudice(c.letture, c.esito); (err == nil) != c.buono {
			t.Errorf("%s: %v", c.nome, err)
		}
	}
}

func TestAppenaCaduto(t *testing.T) {
	inCoda := StatoServizio{Attivo: "activating", Sotto: "auto-restart-queued", Riavvii: 5, RiavviiNoti: true}
	ignoto := fraDueAvvii(5)
	ignoto.RiavviiNoti = false
	for _, c := range []struct {
		nome      string
		prima, st StatoServizio
		voluto    bool
	}{
		{"attesa dopo un avvio già contato", inFunzione(5), fraDueAvvii(5), true},
		{"attesa dopo il riavvio in coda", inCoda, fraDueAvvii(5), true},
		{"avvio non visto", fraDueAvvii(4), fraDueAvvii(5), true},
		{"stessa attesa", fraDueAvvii(5), fraDueAvvii(5), false},
		{"in coda", fraDueAvvii(4), inCoda, false},
		{"processo vivo", fraDueAvvii(4), inFunzione(5), false},
		{"conto non noto", inFunzione(5), ignoto, false},
	} {
		if avuto := appenaCaduto(c.prima, c.st); avuto != c.voluto {
			t.Errorf("%s: %v", c.nome, avuto)
		}
	}
}

// Il systemctl di prova cambia solo il nome del servizio e tiene gli argomenti com'erano, in ordine e interi.
func TestSystemctlDiProva(t *testing.T) {
	s := servizioSystemctl{programma: copione(t, corpoSystemctlDiProva(unitàInCrash, "/usr/bin/printf '<%s>'")), tempo: 5 * time.Second}
	for _, c := range []struct {
		args   []string
		voluto string
	}{
		{[]string{"stop", NomeServizio}, "<--no-ask-password><stop><" + unitàInCrash + ">"},
		{[]string{"start", "--no-block", NomeServizio}, "<--no-ask-password><start><--no-block><" + unitàInCrash + ">"},
		{[]string{"show", "-p", "Active State", NomeServizio}, "<--no-ask-password><show><-p><Active State><" + unitàInCrash + ">"},
	} {
		if b, err := s.esegui(context.Background(), c.args...); err != nil || string(b) != c.voluto {
			t.Errorf("%v: %q %v", c.args, b, err)
		}
	}
}

// Il programma di prova, lanciato a mano: cade quante volte gli si dice, poi è pronto dopo il ritardo.
func TestProgrammaInCrash(t *testing.T) {
	b := bancoRiavvii{dir: t.TempDir()}
	b.scrivi(t, "programma", testoProgrammaInCrash(b.dir, "0", os.Getpid()))
	pronto := salutePronta(filepath.Join(b.dir, "pronto"))
	lancia := func() int {
		cmd := exec.Command("/bin/sh", filepath.Join(b.dir, "programma"))
		_ = cmd.Run() // conta il codice d'uscita
		return cmd.ProcessState.ExitCode()
	}
	b.prepara(t, cadeSempre, 0)
	for range 3 {
		if n := lancia(); n != 1 {
			t.Fatalf("con il guasto: uscita %d, voluta 1", n)
		}
	}
	// La prova che l'ha lanciato non c'è più: un processo finito e raccolto.
	finito := exec.Command("/bin/true")
	if err := finito.Run(); err != nil {
		t.Fatal(err)
	}
	b.scrivi(t, "programma", testoProgrammaInCrash(b.dir, "0", finito.Process.Pid))
	if n := lancia(); n != 0 {
		t.Fatalf("senza la prova: uscita %d, voluta 0", n)
	}
	b.scrivi(t, "programma", testoProgrammaInCrash(b.dir, "0", os.Getpid()))
	b.prepara(t, 2, 0)
	for i, voluto := range []int{1, 1, 0} {
		if pronto.Prova(context.Background()) == nil {
			t.Fatalf("giro %d: pronto troppo presto", i)
		}
		if n := lancia(); n != voluto {
			t.Fatalf("giro %d: uscita %d, voluta %d", i, n, voluto)
		}
	}
	if err := pronto.Prova(context.Background()); err != nil {
		t.Fatal(err)
	}
	b.prepara(t, 0, 1)
	if pronto.Prova(context.Background()) == nil {
		t.Fatal("prepara non toglie «pronto»")
	}
	if inizio := time.Now(); lancia() != 0 || time.Since(inizio) < time.Second {
		t.Fatal("ritardo non rispettato")
	}
}

// Le unità di prova: i riavvii come in deploy/gestrip.service, tranne l'intervallo, e la seconda che vuole la prima.
func TestUnitàDeiRiavvii(t *testing.T) {
	prova := strings.Split(testoUnitàInCrash("segno", "/x/programma"), "\n")
	contiene(t, unitàInCrash, prova, "# segno", "RestartSec=1s", "ExecStart=/bin/sh /x/programma")
	contiene(t, unitàCheLaTiene, strings.Split(testoUnitàCheLaTiene("segno"), "\n"), "# segno", "Wants="+unitàInCrash,
		"RemainAfterExit=yes")
	vera := righeUnità(t, NomeServizio)
	for _, r := range []string{"Type=exec", "Restart=on-failure"} {
		contiene(t, NomeServizio, vera, r)
		contiene(t, unitàInCrash, prova, r)
	}
}

// Il passo della CI c'è, accende la prova, lancia proprio quel test e pretende la riga del suo PASS. Si confrontano tutte
// le righe: un «if: false» o un «exit 0» in più spegnerebbero la prova senza che nessuno se ne accorga.
func TestPassoDeiRiavviiInCI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	intero := runtime.FuncForPC(reflect.ValueOf(TestRiavviiConSystemdVero).Pointer()).Name()
	nome := intero[strings.LastIndex(intero, ".")+1:]
	_, job, _ := strings.Cut(string(b), "\n  test:\n")
	_, dopoTest, ok := strings.Cut(job, "\n      - name: test\n")
	_, passo, ok2 := strings.Cut(dopoTest, "\n      - name: versione in crash con systemd vero\n")
	if !ok || !ok2 {
		t.Fatal("ci.yml: manca il passo della versione in crash dopo il passo «test»")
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
		accensioneProvaRiavvii + `: "1"`,
		"run: |",
		"set -o pipefail",
		`go test -tags nodynamic -v -count=1 -timeout 10m -run '^` + nome + `$' ./internal/scambio | tee "$RUNNER_TEMP/riavvii.txt"`,
		`grep -q '^--- PASS: ` + nome + ` ' "$RUNNER_TEMP/riavvii.txt"`,
	}
	if !slices.Equal(righe, volute) {
		t.Errorf("ci.yml, passo della versione in crash:\n%s\nvoluto:\n%s", strings.Join(righe, "\n"), strings.Join(volute, "\n"))
	}
}
