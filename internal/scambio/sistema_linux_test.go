package scambio

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// copione scrive uno script di shell eseguibile in una cartella temporanea (al posto del binario nuovo o di systemctl).
func copione(t *testing.T, corpo string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "finto")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+corpo+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

// versioneDiProva non cambia utente (i test non sono root).
var versioneDiProva = versioneVera{tempo: 5 * time.Second, senzaCambioUtente: true}

var utenteDiProva = Utente{Uid: 1000, Gid: 1000}

func TestControlloVersioneVero(t *testing.T) {
	t.Setenv("GESTRIP_PROVA_AMBIENTE", "sporco")
	casi := []struct {
		nome, corpo string
		buono       bool
	}{
		// Argomento, ambiente vuoto e cartella di lavoro «/» controllati dallo script stesso.
		{"giusto", `[ "$1" = versione ] && [ $# -eq 1 ] && [ -z "$GESTRIP_PROVA_AMBIENTE$HOME" ] && [ "$(pwd)" = / ] && echo 1.3.0`, true},
		{"altra versione", `echo 1.2.0`, false},
		{"senza a capo", `printf 1.3.0`, false},
		{"righe in più", `echo 1.3.0; echo altro`, false},
		// Dalla 214 `versione` dice anche cosa sa fare, una riga «sa: …» per capacità.
		{"con le capacità", `echo 1.3.0; echo "sa: torna-indietro-1"`, true},
		{"capacità vuota", `echo 1.3.0; echo "sa: "`, false},
		{"capacità con spazi", `echo 1.3.0; echo "sa: torna indietro"`, false},
		{"riga vuota dopo", `echo 1.3.0; echo`, false},
		{"capacità prima della versione", `echo "sa: torna-indietro-1"; echo 1.3.0`, false},
		{"spazi", `echo " 1.3.0"`, false},
		{"esce con errore", `echo 1.3.0; exit 1`, false},
		{"uscita enorme", `i=0; while [ $i -lt 2000 ]; do echo 1.3.0; i=$((i+1)); done`, false},
		{"stdin chiuso", `read x && echo letto; echo 1.3.0`, true},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			err := versioneDiProva.Controlla(context.Background(), copione(t, c.corpo), "1.3.0", "", utenteDiProva)
			if (err == nil) != c.buono {
				t.Fatalf("buono atteso %v, errore %v", c.buono, err)
			}
		})
	}
}

// La capacità richiesta (slice 214, D-224: la versione di prima deve saper tornare indietro): senza la riga
// «sa: torna-indietro-1» ErrSenzaCapacita; con un'altra versione o un'uscita rotta un errore qualsiasi.
func TestControlloVersioneCapacita(t *testing.T) {
	casi := []struct {
		nome, corpo string
		buono       bool
		senza       bool
	}{
		{"la sa", `echo 1.0.0; echo "sa: torna-indietro-1"`, true, false},
		{"la sa fra altre", `echo 1.0.0; echo "sa: altro-2"; echo "sa: torna-indietro-1"`, true, false},
		{"versione di prima della 214", `echo 1.0.0`, false, true},
		{"un'altra capacità", `echo 1.0.0; echo "sa: torna-indietro-2"`, false, true},
		{"altra versione", `echo 1.1.0; echo "sa: torna-indietro-1"`, false, false},
		{"esce con errore", `echo 1.0.0; echo "sa: torna-indietro-1"; exit 1`, false, false},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			err := versioneDiProva.Controlla(context.Background(), copione(t, c.corpo), "1.0.0", CapacitaTornaIndietro,
				utenteDiProva)
			if (err == nil) != c.buono || errors.Is(err, ErrSenzaCapacita) != c.senza {
				t.Fatalf("buono %v, senza capacità %v; errore %v", c.buono, c.senza, err)
			}
		})
	}
	if UscitaVersione("1.0.0") != "1.0.0\nsa: torna-indietro-1\nsa: torna-indietro-2\n" {
		t.Fatalf("UscitaVersione %q", UscitaVersione("1.0.0"))
	}
}

func TestControlloVersioneTempoScaduto(t *testing.T) {
	pidfile := filepath.Join(t.TempDir(), "pid")
	bin := copione(t, "/bin/sleep 60 &\necho $! > "+pidfile+"\nwait")
	inizio := time.Now()
	breve := versioneDiProva
	breve.tempo = 500 * time.Millisecond
	err := breve.Controlla(context.Background(), bin, "1.3.0", "", utenteDiProva)
	if err == nil || !strings.Contains(err.Error(), "tempo") {
		t.Fatalf("atteso tempo scaduto, avuto %v", err)
	}
	if d := time.Since(inizio); d > 8*time.Second {
		t.Fatalf("durato %v", d)
	}
	// Il nipote nel gruppo è stato ucciso anche lui.
	b, err := os.ReadFile(pidfile)
	if err != nil {
		t.Fatal(err)
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(b)))
	for i := 0; ; i++ {
		if syscall.Kill(pid, 0) != nil {
			break
		}
		if i > 50 {
			t.Fatal("il nipote è ancora vivo")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestControlloVersioneMaiDaRoot(t *testing.T) {
	bin := copione(t, "echo 1.3.0")
	for _, u := range []Utente{{0, 1000}, {1000, 0}} {
		if err := (versioneVera{tempo: time.Second}).Controlla(context.Background(), bin, "1.3.0", "", u); err == nil {
			t.Fatalf("controllo lanciato con %+v", u)
		}
	}
}

// Il comando costruito (non lanciato: i test non sono root) gira come utente del servizio, senza gruppi
// supplementari, in un gruppo di processi suo che muore con l'aiutante, con ambiente vuoto, «/» e stdin da /dev/null.
func TestComandoDellaVersione(t *testing.T) {
	cmd := versioneVera{tempo: time.Second}.comando(context.Background(), "/opt/gestrip/releases/1.3.0/bin/gestrip",
		Utente{Uid: 1234, Gid: 5678})
	a := cmd.SysProcAttr
	if a == nil || a.Credential == nil {
		t.Fatal("nessun cambio d'utente")
	}
	c := a.Credential
	if c.Uid != 1234 || c.Gid != 5678 || c.Groups == nil || len(c.Groups) != 0 || c.NoSetGroups {
		t.Fatalf("credenziale %+v", c)
	}
	if !a.Setpgid || a.Pdeathsig != syscall.SIGKILL || cmd.Cancel == nil {
		t.Fatalf("gruppo di processi: %+v", a)
	}
	if cmd.Env == nil || len(cmd.Env) != 0 || cmd.Dir != "/" || cmd.Stdin != nil ||
		strings.Join(cmd.Args, " ") != "/opt/gestrip/releases/1.3.0/bin/gestrip versione" {
		t.Fatalf("comando %+v", cmd)
	}
}

// inventario: OPS-20
func TestSaluteVera(t *testing.T) {
	casi := []struct {
		nome    string
		gestore func(w http.ResponseWriter)
		buono   bool
	}{
		{"ok", func(w http.ResponseWriter) { _, _ = w.Write([]byte("ok")) }, true},
		{"ok con a capo", func(w http.ResponseWriter) { _, _ = w.Write([]byte("ok\n")) }, false},
		{"200 vuoto", func(w http.ResponseWriter) {}, false},
		{"503", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("unavailable"))
		}, false},
		{"500 con ok", func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte("ok"))
		}, false},
		{"redirect", func(w http.ResponseWriter) {
			w.Header().Set("Location", "/altrove")
			w.WriteHeader(http.StatusFound)
		}, false},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/healthz" || r.Method != http.MethodGet {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				c.gestore(w)
			}))
			defer srv.Close()
			err := saluteHTTP{url: srv.URL + "/healthz", tempo: time.Second}.Prova(context.Background())
			if (err == nil) != c.buono {
				t.Fatalf("buono atteso %v, errore %v", c.buono, err)
			}
		})
	}
	t.Run("nessuno ascolta", func(t *testing.T) {
		srv := httptest.NewServer(http.NotFoundHandler())
		url := srv.URL + "/healthz"
		srv.Close()
		if err := (saluteHTTP{url: url, tempo: time.Second}).Prova(context.Background()); err == nil {
			t.Fatal("salute senza server")
		}
	})
	t.Run("troppo lenta", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}))
		defer srv.Close()
		inizio := time.Now()
		if err := (saluteHTTP{url: srv.URL, tempo: 200 * time.Millisecond}).Prova(context.Background()); err == nil ||
			time.Since(inizio) > 3*time.Second {
			t.Fatalf("tempo della prova non rispettato: %v", err)
		}
	})
	if v := saluteVera(); v.url != "http://"+IndirizzoSalute+"/healthz" || v.tempo != TempoProvaSalute {
		t.Fatalf("salute vera %+v", v)
	}
}

func TestServizioSystemctlVero(t *testing.T) {
	t.Setenv("GESTRIP_PROVA_AMBIENTE", "sporco")
	dir := t.TempDir()
	traccia := filepath.Join(dir, "traccia")
	bin := copione(t, `echo "$@" >> `+traccia+`; env | /usr/bin/sort >> `+traccia+`
[ "$2" = show ] && printf 'ActiveState=active\nSubState=running\nMainPID=4321\nNRestarts=2\n'
exit 0`)
	s := servizioSystemctl{programma: bin, tempo: 5 * time.Second}
	if err := s.Ferma(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := s.Avvia(context.Background()); err != nil {
		t.Fatal(err)
	}
	st, err := s.Stato(context.Background())
	if err != nil || st != (StatoServizio{Attivo: "active", Sotto: "running", PID: 4321, Riavvii: 2, RiavviiNoti: true}) {
		t.Fatalf("%+v %v", st, err)
	}
	b, _ := os.ReadFile(traccia)
	var comandi []string
	for _, r := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		if strings.Contains(r, "GESTRIP_PROVA_AMBIENTE") || strings.HasPrefix(r, "HOME=") {
			t.Fatalf("ambiente non pulito: %q", r)
		}
		if strings.Contains(r, NomeServizio) {
			comandi = append(comandi, r)
		}
	}
	attesi := []string{"--no-ask-password stop " + NomeServizio, "--no-ask-password start --no-block " + NomeServizio,
		"--no-ask-password show -p ActiveState -p SubState -p MainPID -p NRestarts " + NomeServizio}
	if strings.Join(comandi, "|") != strings.Join(attesi, "|") {
		t.Fatalf("comandi %q", comandi)
	}
	if err := (servizioSystemctl{programma: copione(t, "exit 1"), tempo: time.Second}).Ferma(context.Background()); err == nil {
		t.Fatal("errore di systemctl perso")
	}
	inizio := time.Now()
	lento := servizioSystemctl{programma: copione(t, "/bin/sleep 60"), tempo: 300 * time.Millisecond}
	if err := lento.Avvia(context.Background()); err == nil || time.Since(inizio) > 5*time.Second {
		t.Fatalf("tempo massimo non rispettato: %v", err)
	}
	if v := servizioVero(); v.programma != Systemctl || v.tempo != TempoSystemctl {
		t.Fatalf("%+v", v)
	}
}

func TestLeggiShow(t *testing.T) {
	buoni := map[string]StatoServizio{
		"ActiveState=active\nMainPID=12\n":                 {Attivo: "active", PID: 12},
		"MainPID=0\nActiveState=activating":                {Attivo: "activating"},
		"ActiveState=failed\nMainPID=0\n\n\n":              {Attivo: "failed"},
		"NRestarts=3\nMainPID=0\nActiveState=activating\n": {Attivo: "activating", Riavvii: 3, RiavviiNoti: true},
		"ActiveState=active\nMainPID=12\nNRestarts=0\n":    {Attivo: "active", PID: 12, RiavviiNoti: true},
	}
	// NRestarts è in più (slice 258): se manca (sopra) o non è un numero solo, i riavvii non sono noti e il resto vale.
	for _, r := range []string{"NRestarts=", "NRestarts=x", "NRestarts=-1", "NRestarts=+4", "NRestarts=4 ", "NRestarts=4.0",
		"NRestarts=[not set]", "NRestarts=99999999999999999999", "NRestarts=4\nNRestarts=4", "NRestarts=4\nNRestarts=5",
		"NRestarts=\nNRestarts=5", "NRestarts=4\nNRestarts=5\nNRestarts=6"} {
		// In mezzo e in fondo: lo spazio dell'ultima riga conta come gli altri.
		buoni["ActiveState=activating\n"+r+"\nMainPID=0\n"] = StatoServizio{Attivo: "activating"}
		buoni["ActiveState=activating\nMainPID=0\n"+r+"\n"] = StatoServizio{Attivo: "activating"}
	}
	for r, sotto := range map[string]string{"SubState=auto-restart": "auto-restart", "SubState=auto-restart ": "auto-restart ", "SubState=": "",
		"SubState=auto-restart\nSubState=auto-restart": "", "SubState=a\nSubState=b\nSubState=auto-restart": ""} {
		buoni["ActiveState=activating\nMainPID=0\n"+r+"\n"] = StatoServizio{Attivo: "activating", Sotto: sotto}
	}
	for testo, atteso := range buoni {
		if st, err := leggiShow([]byte(testo)); err != nil || st != atteso {
			t.Fatalf("%q: %+v %v", testo, st, err)
		}
	}
	for _, testo := range []string{"", "ActiveState=active", "MainPID=1", "ActiveState=active\nMainPID=x",
		"ActiveState=active\nMainPID=-3", "ActiveState=active\nMainPID=1\nMainPID=2", "ActiveState=active\nMainPID=1\nAltro=2",
		"ActiveState=active\nMainPID 1", "ActiveState=active\nMainPID=1\nNRestarts", "NRestarts=3", "MainPID=0\nNRestarts=3",
		"ActiveState=active\nActiveState=active\nMainPID=1\nNRestarts=3", "ActiveState=active\nMainPID=x\nNRestarts=3"} {
		if _, err := leggiShow([]byte(testo)); err == nil {
			t.Fatalf("%q accettato", testo)
		}
	}
}

func TestStessoBinarioVero(t *testing.T) {
	eseguibile, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := stessoBinarioVero(os.Getpid(), eseguibile); err != nil {
		t.Fatal(err)
	}
	altro := copione(t, "echo")
	if err := stessoBinarioVero(os.Getpid(), altro); err == nil {
		t.Fatal("un altro file accettato")
	}
	for _, pid := range []int{0, 1, -5} {
		if err := stessoBinarioVero(pid, eseguibile); err == nil {
			t.Fatalf("processo %d accettato", pid)
		}
	}
}

func TestGidDalDatabase(t *testing.T) {
	gid, err := gidDalDatabase(uint32(os.Getuid()))
	if err != nil {
		t.Skipf("utente dei test non nel database: %v", err)
	}
	if gid != uint32(os.Getgid()) {
		t.Logf("gruppo principale %d, gruppo del processo %d", gid, os.Getgid())
	}
	if _, err := gidDalDatabase(4000000000); err == nil {
		t.Fatal("utente inesistente accettato")
	}
}

func TestAmbienteVeroHaIPercorsiFissi(t *testing.T) {
	a, err := ambienteVero("1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	if a.radice != Radice || a.fileStato != FileStato || a.cartellaStato != CartellaStato ||
		a.cartellaRichiesta != CartellaRichiesta || a.programma != "1.0.0" || a.dopoVerifica != nil ||
		a.dopoAperturaCartella != nil || a.tempoAvvio != TempoAvvio || a.intervalloAvvio != IntervalloAvvio {
		t.Fatalf("%+v", a)
	}
	if FileStato != filepath.Join(CartellaStato, "stato.json") || FileRichiesta != filepath.Join(CartellaRichiesta, NomeRichiesta) {
		t.Fatal("percorsi incoerenti")
	}
	if a.èRoot() != (os.Geteuid() == 0) {
		t.Fatal("controllo di root")
	}
	if c, ok := a.copiaDB.(copiaVera); a.cartellaDati != CartellaDati || !ok || c.tempo != TempoCopiaDatabase ||
		c.senzaCambioUtente || a.spazioLibero == nil || a.rinominaIn == nil || a.fsyncCartella == nil {
		t.Fatalf("ritorno: %+v", a)
	}
}

// La copia del database lanciata davvero (212): argomenti, ambiente vuoto, cartella «/», errore con l'uscita del
// figlio, tempo massimo, mai da root.
func TestCopiaVera(t *testing.T) {
	t.Setenv("GESTRIP_PROVA_AMBIENTE", "sporco")
	c := copiaVera{tempo: 5 * time.Second, senzaCambioUtente: true}
	giusto := `[ "$1" = ` + ComandoCopia + ` ] && [ "$2" = 00112233445566778899aabbccddeeff ] && [ $# -eq 2 ] && ` +
		`[ -z "$GESTRIP_PROVA_AMBIENTE$HOME" ] && [ "$(pwd)" = / ]`
	if err := c.Copia(context.Background(), copione(t, giusto), "00112233445566778899aabbccddeeff", utenteDiProva); err != nil {
		t.Fatal(err)
	}
	err := c.Copia(context.Background(), copione(t, "echo disco pieno >&2; exit 1"), "00112233445566778899aabbccddeeff", utenteDiProva)
	if err == nil || !strings.Contains(err.Error(), "disco pieno") {
		t.Fatalf("errore del figlio: %v", err)
	}
	breve := copiaVera{tempo: 200 * time.Millisecond, senzaCambioUtente: true}
	if err := breve.Copia(context.Background(), copione(t, "exec /bin/sleep 30"), "00112233445566778899aabbccddeeff",
		utenteDiProva); err == nil || !strings.Contains(err.Error(), "tempo massimo") {
		t.Fatalf("tempo scaduto: %v", err)
	}
	for _, u := range []Utente{{Uid: 0, Gid: 5}, {Uid: 5, Gid: 0}} {
		if err := c.Copia(context.Background(), copione(t, "exit 0"), "x", u); err == nil {
			t.Fatalf("copia da root %+v", u)
		}
	}
}

// AiutanteAlLavoro (slice 283): solo «inactive» e «failed» vogliono dire fermo. Senza systemd l'aiutante non può lavorare; con systemd
// che non risponde non si sa.
func TestAiutanteAlLavoro(t *testing.T) {
	c := t.TempDir()
	for _, x := range []struct {
		corpo, cartella string
		lavora, errore  bool
	}{
		{"echo ActiveState=inactive", c, false, false}, // anche un'unità che non c'è
		{"echo ActiveState=failed", c, false, false},
		{"echo ActiveState=activating", c, true, false},
		{"echo ActiveState=active", c, true, false},
		{"echo ActiveState=deactivating", c, true, false},
		{"echo ActiveState=reloading", c, true, false},
		{"echo ActiveState=", c, false, true},
		{"echo boh", c, false, true},
		{"exit 0", c, false, true},
		{"echo ActiveState=inactive; exit 1", c, false, true},
		{"/bin/sleep 60", c, false, true},
		{"echo ActiveState=activating", filepath.Join(c, "manca"), false, false},
	} {
		s := servizioSystemctl{programma: copione(t, `[ "$*" = "--no-ask-password show -p ActiveState `+NomeAiutante+`" ] || exit 9
`+x.corpo), tempo: 500 * time.Millisecond}
		if l, err := s.aiutanteAlLavoro(context.Background(), x.cartella); l != x.lavora || (err != nil) != x.errore {
			t.Errorf("%q, cartella %q: %v %v", x.corpo, x.cartella, l, err)
		}
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "gestrip-scambio.path"))
	if err != nil || !strings.Contains(string(b), "\nUnit="+NomeAiutante+"\n") {
		t.Errorf("%s non è l'unità della path: %v", NomeAiutante, err)
	}
}
