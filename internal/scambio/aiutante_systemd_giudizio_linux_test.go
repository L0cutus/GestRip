package scambio

import (
	"context"
	"encoding/json"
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
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// Le parti pure di TestAiutanteConSystemdVero, con i loro test: girano ovunque, anche dove la prova vera si salta.

const (
	prefissoEsito    = "ESITO-AIUTANTE "
	versioneDelFinto = "9.9.9"
	capacitàFinta    = "prova-aiutante"
)

// giroProva è quello che il test esterno chiede all'interno; Id è anche l'id della copia.
type giroProva struct {
	Id       string
	Uid, Gid int
}

// esitoGiro è quello che l'interno risponde.
type esitoGiro struct {
	Id              string
	Euid            int
	CapEff, CapBnd  string // esadecimali, da /proc/self/status
	Versione, Copia esitoChiamata
}

// esitoChiamata: Eperm si calcola dentro l'unità, perché errors.Is non passa da un processo all'altro.
type esitoChiamata struct {
	Riuscita, Eperm bool
	Errore          string
}

func (e esitoChiamata) String() string {
	if e.Riuscita {
		return "riuscita"
	}
	return fmt.Sprintf("fallita (EPERM %v): %s", e.Eperm, e.Errore)
}

func esitoDi(err error) esitoChiamata {
	if err == nil {
		return esitoChiamata{Riuscita: true}
	}
	return esitoChiamata{Eperm: errors.Is(err, syscall.EPERM), Errore: err.Error()}
}

// fuoriDallaProva sono le sole righe di [Service] che non passano all'unità passeggera.
var fuoriDallaProva = map[string]bool{
	"ExecStart":       true, // il comando è il test interno
	"Type":            true, // systemd-run --wait aspetta già la fine
	"TimeoutStartSec": true, // 105 minuti: la prova ha il suo tetto, RuntimeMaxSec
}

// proprietàDelServizio legge le assegnazioni della sezione [Service], nell'ordine, senza fuoriDallaProva. Quello che
// non sa passare così com'è a systemd-run -p (righe che continuano, specificatori %) è un errore, mai una riga
// persa; un nome che systemd-run non conosce fa fallire systemd-run.
func proprietàDelServizio(testo string) ([]string, error) {
	var proprietà []string
	sezione := ""
	for i, riga := range strings.Split(testo, "\n") {
		riga = senzaSpazi(riga)
		switch {
		case riga == "" || riga[0] == '#' || riga[0] == ';':
			continue
		case riga[0] == '[':
			sezione = riga
			continue
		case sezione != "[Service]":
			continue
		}
		nome, _, ok := strings.Cut(riga, "=")
		switch {
		case !ok || nome == "" || strings.HasSuffix(riga, `\`):
			return nil, fmt.Errorf("riga %d: %q non è un'assegnazione su una riga sola", i+1, riga)
		case fuoriDallaProva[nome]:
			continue
		case strings.Contains(riga, "%"):
			return nil, fmt.Errorf("riga %d: %q ha uno specificatore, che systemd-run non espande", i+1, riga)
		}
		proprietà = append(proprietà, riga)
	}
	if len(proprietà) == 0 {
		return nil, errors.New("nessuna proprietà nella sezione [Service]")
	}
	return proprietà, nil
}

// campoDiStato è il valore di «nome:» in /proc/<pid>/status; vuoto se manca.
func campoDiStato(testo, nome string) string {
	for _, riga := range strings.Split(testo, "\n") {
		if v, ok := strings.CutPrefix(riga, nome+":"); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// haCapSetuid dice se l'insieme di capability (esadecimale, 16 cifre) contiene CAP_SETUID.
func haCapSetuid(insieme string) (bool, error) {
	n, err := strconv.ParseUint(insieme, 16, 64)
	if err != nil || len(insieme) != 16 {
		return false, fmt.Errorf("insieme di capability %q illeggibile", insieme)
	}
	return n&(1<<unix.CAP_SETUID) != 0, nil
}

// leggiEsito trova l'unica riga dell'esito nell'uscita dell'interno, intera, del giro id e coerente. Nessuna riga,
// una riga monca o un giro diverso sono errori.
func leggiEsito(uscita, id string) (esitoGiro, error) {
	var e esitoGiro
	trovate := 0
	for _, riga := range strings.SplitAfter(uscita, "\n") {
		corpo, ok := strings.CutPrefix(riga, prefissoEsito)
		if !ok {
			continue
		}
		trovate++
		if !strings.HasSuffix(corpo, "\n") {
			return esitoGiro{}, errors.New("esito dell'interno monco (manca l'a capo)")
		}
		if err := json.Unmarshal([]byte(corpo), &e); err != nil {
			return esitoGiro{}, fmt.Errorf("esito dell'interno: %w", err)
		}
	}
	if trovate != 1 {
		return esitoGiro{}, fmt.Errorf("righe di esito dell'interno: %d, voluta una", trovate)
	}
	if e.Id != id {
		return esitoGiro{}, fmt.Errorf("esito del giro %q, voluto %q", e.Id, id)
	}
	for _, c := range []esitoChiamata{e.Versione, e.Copia} {
		if c.Riuscita == (c.Errore != "") || c.Riuscita && c.Eperm {
			return esitoGiro{}, fmt.Errorf("esito di una chiamata mancante o contraddittorio: %+v", c)
		}
	}
	return e, nil
}

// giudicaGiri: in A (l'unità com'è) CAP_SETUID c'è e tutte e due le chiamate riescono; in B (con User=root) CAP_SETUID
// manca e tutte e due falliscono proprio con EPERM. Se B non fallisce, A non prova niente.
func giudicaGiri(a, b esitoGiro) error {
	var errori []error
	no := func(formato string, arg ...any) { errori = append(errori, fmt.Errorf(formato, arg...)) }
	capA, errA := haCapSetuid(a.CapEff)
	capB, errB := haCapSetuid(b.CapEff)
	if err := errors.Join(errA, errB); err != nil {
		return err
	}
	if a.Euid != 0 || b.Euid != 0 {
		no("l'interno non gira da root (euid %d e %d)", a.Euid, b.Euid)
	}
	if !capA {
		no("giro A: con l'unità di deploy/ l'aiutante non ha CAP_SETUID (CapEff %s)", a.CapEff)
	}
	if capB || b.Versione.Riuscita || b.Copia.Riuscita {
		no("giro B: questo systemd non mostra il difetto: la prova non vale (CapEff %s; versione %s; copia %s)",
			b.CapEff, b.Versione, b.Copia)
	}
	for _, c := range []struct {
		nome string
		a, b esitoChiamata
	}{{"versione", a.Versione, b.Versione}, {"copia", a.Copia, b.Copia}} {
		if !c.a.Riuscita {
			no("giro A: %s %s", c.nome, c.a)
		}
		if !c.b.Riuscita && !c.b.Eperm {
			no("giro B: %s fallita per un motivo diverso dal cambio d'utente: %s", c.nome, c.b)
		}
	}
	return errors.Join(errori...)
}

func tracciaDi(cartella, id string) string { return filepath.Join(cartella, "copia-"+id) }

// programmaFinto è lo script al posto di gestrip: risponde a `versione` e a `copia-per-il-ritorno ID` (lasciando una
// traccia nella cartella) solo se gira davvero come uid e gid, non root, con i soli gruppi dati (l'uscita di id -G).
func programmaFinto(uid, gid int, gruppi, cartella string) string {
	return fmt.Sprintf(`#!/bin/sh
u=$(/usr/bin/id -u) g=$(/usr/bin/id -g) s=$(/usr/bin/id -G)
if [ "$u" = 0 ] || [ "$g" = 0 ] || [ "$u $g $s" != "%d %d %s" ]; then
	echo "identità inattesa: $u $g $s"
	exit 9
fi
case "$#$1" in
1versione) printf '%s\n%s%s\n' ;;
2%s) set -C; printf '%%s\n' "$u $g $s" >"%s/copia-$2" ;;
*) exit 8 ;;
esac
`, uid, gid, gruppi, versioneDelFinto, PrefissoCapacita, capacitàFinta, ComandoCopia, cartella)
}

func TestProprietàDelServizio(t *testing.T) {
	testo := "[Unit]\nDescription=x\n[Service]\nType=oneshot\n# User=no\nUser = root\nExecStart=/a b\nTimeoutStartSec=105min\n" +
		"ReadWritePaths=/a /b\n; altro\nInventata=1\nReadWritePaths=\n[Install]\nWantedBy=y\n"
	p, err := proprietàDelServizio(testo)
	// Un nome mai visto passa (lo giudica systemd-run) e un User= del file resta: così l'unità vecchia dà rosso.
	if voluta := []string{"User=root", "ReadWritePaths=/a /b", "Inventata=1", "ReadWritePaths="}; err != nil || !slices.Equal(p, voluta) {
		t.Errorf("%q %v, voluto %q", p, err, voluta)
	}
	for _, rotto := range []string{"", "[Unit]\nUMask=1\n", "[Service]\nType=oneshot\n", "[Service]\nUMask\n", "[Service]\n=x\n",
		"[Service]\nReadWritePaths=/a \\\n/b\n", "[Service]\nReadWritePaths=/a/%n\n"} {
		if p, err := proprietàDelServizio(rotto); err == nil {
			t.Errorf("%q: accettato, %q", rotto, p)
		}
	}
	// L'unità vera: ogni riga di [Service] o passa o è fra le escluse.
	var volute []string
	for _, r := range righeUnità(t, "gestrip-scambio.service")[2:] { // dopo [Unit] e Description
		if nome, _, ok := strings.Cut(r, "="); ok && nome != "Type" && nome != "ExecStart" && nome != "TimeoutStartSec" {
			volute = append(volute, r)
		}
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "gestrip-scambio.service"))
	if err != nil {
		t.Fatal(err)
	}
	if p, err := proprietàDelServizio(string(b)); err != nil || !slices.Equal(p, volute) || !slices.Contains(p, "NoNewPrivileges=yes") {
		t.Errorf("unità vera: %q %v, voluto %q", p, err, volute)
	}
}

func TestCapSetuid(t *testing.T) {
	stato := "Name:\tx\nCapPrm:\t0000000000000001\nCapEff:\t000001ffffffff7f\nCapBnd:\t000001ffffffffff\n"
	for _, c := range []struct {
		insieme   string
		ha, buono bool
	}{
		{campoDiStato(stato, "CapEff"), false, true}, {campoDiStato(stato, "CapBnd"), true, true},
		{"0000000000000080", true, true}, {"0000000000000000", false, true},
		{campoDiStato(stato, "CapAmb"), false, false}, {"80", false, false}, {"00000000000000zz", false, false},
	} {
		if ha, err := haCapSetuid(c.insieme); ha != c.ha || (err == nil) != c.buono {
			t.Errorf("%q: %v %v", c.insieme, ha, err)
		}
	}
}

func TestLeggiEsito(t *testing.T) {
	buono := esitoGiro{Id: "a", CapEff: "x", CapBnd: "y", Versione: esitoDi(nil),
		Copia: esitoDi(fmt.Errorf("copia: %w", &os.PathError{Op: "fork/exec", Path: "/x", Err: syscall.EPERM}))}
	if !buono.Copia.Eperm || esitoDi(os.ErrNotExist).Eperm {
		t.Fatal("EPERM non riconosciuto")
	}
	b, err := json.Marshal(buono)
	if err != nil {
		t.Fatal(err)
	}
	riga := prefissoEsito + string(b) + "\n"
	if e, err := leggiEsito("=== RUN\n"+riga+"PASS\n", "a"); err != nil || e != buono {
		t.Errorf("%+v %v", e, err)
	}
	for nome, uscita := range map[string]string{
		"vuota": "", "saltato": "PASS\n", "senza a capo": strings.TrimSuffix(riga, "\n"), "monca": riga[:len(riga)/2] + "\n",
		"due": riga + riga, "altro giro": strings.Replace(riga, `"Id":"a"`, `"Id":"b"`, 1),
		"senza chiamate": prefissoEsito + `{"Id":"a","CapEff":"x"}` + "\n",
	} {
		if e, err := leggiEsito(uscita, "a"); err == nil {
			t.Errorf("%s: accettato, %+v", nome, e)
		}
	}
}

func TestGiudicaGiri(t *testing.T) {
	const piena, senza = "000001ffffffffff", "000001ffffffff7f"
	ok, eperm, altro := esitoChiamata{Riuscita: true}, esitoDi(syscall.EPERM), esitoDi(syscall.ENOENT)
	a, b := esitoGiro{CapEff: piena, Versione: ok, Copia: ok}, esitoGiro{CapEff: senza, Versione: eperm, Copia: eperm}
	if err := giudicaGiri(a, b); err != nil {
		t.Fatal(err)
	}
	const nonVale = "questo systemd non mostra il difetto: la prova non vale"
	for _, c := range []struct {
		nome, motivo string
		cambia       func(a, b *esitoGiro)
	}{
		{"unità vecchia", "giro A: con l'unità", func(a, b *esitoGiro) { *a = *b }},
		{"A senza capability", "non ha CAP_SETUID", func(a, _ *esitoGiro) { a.CapEff = senza }},
		{"A versione", "giro A: versione", func(a, _ *esitoGiro) { a.Versione = eperm }},
		{"A copia", "giro A: copia", func(a, _ *esitoGiro) { a.Copia = altro }},
		{"B uguale ad A", nonVale, func(a, b *esitoGiro) { *b = *a }},
		{"B versione riuscita", nonVale, func(_, b *esitoGiro) { b.Versione = ok }},
		{"B copia riuscita", nonVale, func(_, b *esitoGiro) { b.Copia = ok }},
		{"B con la capability", nonVale, func(_, b *esitoGiro) { b.CapEff = piena }},
		{"B versione per altro", "motivo diverso", func(_, b *esitoGiro) { b.Versione = altro }},
		{"B copia per altro", "motivo diverso", func(_, b *esitoGiro) { b.Copia = altro }},
		{"non root", "non gira da root", func(a, _ *esitoGiro) { a.Euid = 1000 }},
		{"illeggibile", "illeggibile", func(_, b *esitoGiro) { b.CapEff = "" }},
	} {
		a, b := a, b
		c.cambia(&a, &b)
		if err := giudicaGiri(a, b); err == nil || !strings.Contains(err.Error(), c.motivo) {
			t.Errorf("%s: %v, voluto «%s»", c.nome, err, c.motivo)
		}
	}
}

// Il programma finto, lanciato dalle funzioni vere senza cambio d'utente: con l'identità giusta risponde nel formato
// che l'aiutante legge e lascia la traccia; con un gruppo in più o un altro uid si rifiuta.
func TestProgrammaFinto(t *testing.T) {
	uid, gid := os.Getuid(), os.Getgid()
	if uid == 0 || gid == 0 {
		t.Skip("il programma finto rifiuta root")
	}
	b, err := exec.Command("/usr/bin/id", "-G").Output()
	if err != nil {
		t.Fatal(err)
	}
	gruppi, dati, ctx := strings.TrimSpace(string(b)), t.TempDir(), context.Background()
	copia := copiaVera{tempo: 5 * time.Second, senzaCambioUtente: true}
	prova := func(uid int, gruppi string) (error, error) {
		p := filepath.Join(t.TempDir(), "finto")
		if err := os.WriteFile(p, []byte(programmaFinto(uid, gid, gruppi, dati)), 0o755); err != nil {
			t.Fatal(err)
		}
		return versioneDiProva.Controlla(ctx, p, versioneDelFinto, capacitàFinta, utenteDiProva),
			copia.Copia(ctx, p, idDiProva, utenteDiProva)
	}
	for _, c := range []struct {
		uid    int
		gruppi string
	}{{uid + 1, gruppi}, {uid, gruppi + " 4242"}} {
		if v, c := prova(c.uid, c.gruppi); v == nil || c == nil || !strings.Contains(c.Error(), "identità inattesa") {
			t.Errorf("identità sbagliata accettata: %v, %v", v, c)
		}
	}
	if _, err := os.Lstat(tracciaDi(dati, idDiProva)); err == nil {
		t.Error("traccia lasciata da un'identità sbagliata")
	}
	if v, c := prova(uid, gruppi); v != nil || c != nil {
		t.Fatalf("versione %v, copia %v", v, c)
	}
	if b, err := os.ReadFile(tracciaDi(dati, idDiProva)); err != nil || string(b) != fmt.Sprintf("%d %d %s\n", uid, gid, gruppi) {
		t.Errorf("traccia %q %v", b, err)
	}
}

// Il passo della CI c'è, accende la prova, lancia proprio quel test e pretende la riga del suo PASS: `go test -run` che
// non trova niente, e un test saltato, escono con 0.
func TestPassoDellaProvaInCI(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	intero := runtime.FuncForPC(reflect.ValueOf(TestAiutanteConSystemdVero).Pointer()).Name()
	nome := intero[strings.LastIndex(intero, ".")+1:]
	_, job, _ := strings.Cut(string(b), "\n  test:\n")
	_, dopoTest, ok := strings.Cut(job, "\n      - name: test\n")
	_, passo, ok2 := strings.Cut(dopoTest, "\n      - name: aiutante degli aggiornamenti con systemd vero\n")
	if !ok || !ok2 {
		t.Fatal("ci.yml: manca il passo dell'aiutante dopo il passo «test»")
	}
	passo, _, _ = strings.Cut(passo, "\n      - ")
	var righe []string
	for _, r := range strings.Split(passo, "\n") {
		if r = strings.TrimSpace(r); r != "" && r[0] != '#' {
			righe = append(righe, r)
		}
	}
	// Tutte le righe, non solo quelle che servono: un «if: false», un «exit 0» o un continue-on-error in più spegnerebbero
	// la prova senza che nessuno se ne accorga.
	volute := []string{
		"if: ${{ !cancelled() }}",
		"env:",
		accensioneProvaAiutante + `: "1"`,
		"run: |",
		"set -o pipefail",
		`go test -tags nodynamic -v -count=1 -timeout 10m -run '^` + nome + `$' ./internal/scambio | tee "$RUNNER_TEMP/aiutante.txt"`,
		`grep -q '^--- PASS: ` + nome + ` ' "$RUNNER_TEMP/aiutante.txt"`,
	}
	if !slices.Equal(righe, volute) {
		t.Errorf("ci.yml, passo dell'aiutante:\n%s\nvoluto:\n%s", strings.Join(righe, "\n"), strings.Join(volute, "\n"))
	}
}
