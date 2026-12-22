package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Le unità di gestrip notte (slice 213b, D-229) in deploy/: righe chiave, tempi legati alle costanti del codice e,
// se c'è systemd-analyze, l'OnCalendar. Solo lettura: niente si installa.

// righeDiDeploy legge un'unità di deploy/ e dà le righe significative (niente commenti né righe vuote).
func righeDiDeploy(t *testing.T, nome string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", nome))
	if err != nil {
		t.Fatal(err)
	}
	var righe []string
	for _, r := range strings.Split(string(b), "\n") {
		r = strings.TrimSpace(r)
		if r != "" && !strings.HasPrefix(r, "#") {
			righe = append(righe, r)
		}
	}
	return righe
}

func conRighe(t *testing.T, nome string, righe []string, attese ...string) {
	t.Helper()
	for _, a := range attese {
		trovata := false
		for _, r := range righe {
			trovata = trovata || r == a
		}
		if !trovata {
			t.Errorf("%s: manca la riga %q", nome, a)
		}
	}
}

func senzaRighe(t *testing.T, nome string, righe []string, prefissi ...string) {
	t.Helper()
	for _, p := range prefissi {
		for _, r := range righe {
			if strings.HasPrefix(r, p) {
				t.Errorf("%s: riga vietata %q", nome, r)
			}
		}
	}
}

// minuti è una durata nella forma di systemd («300min»).
func minuti(d time.Duration) string { return fmt.Sprintf("%dmin", int(d/time.Minute)) }

func TestUnitàDellaNotte(t *testing.T) {
	timer := righeDiDeploy(t, "gestrip-notte.timer")
	conRighe(t, "gestrip-notte.timer", timer,
		"[Timer]",
		"OnCalendar=*-*-* "+prenotazione.Ora+":00",
		// Un PC spento alle 23:00 salta la notte: niente recupero all'accensione (magari a negozio aperto).
		"Persistent=false",
		"Unit=gestrip-notte.service",
		"[Install]",
		"WantedBy=timers.target",
	)
	senzaRighe(t, "gestrip-notte.timer", timer, "RandomizedDelaySec=", "OnBootSec=", "OnStartupSec=", "AccuracySec=")

	serv := righeDiDeploy(t, "gestrip-notte.service")
	conRighe(t, "gestrip-notte.service", serv,
		"[Service]",
		"Type=oneshot",
		"User=gestrip",
		"ExecStart="+scambio.Programma+" notte",
		"TimeoutStartSec="+minuti(tempoMassimoNotte),
		"UMask=0077",
		"LimitCORE=0",
		"NoNewPrivileges=yes",
		"PrivateTmp=yes",
		"ProtectHome=yes",
		"ProtectSystem=strict",
		// La cartella dei dati (database, giornale, lucchetti, prenotazione, download e, dentro, la richiesta dello
		// scambio) e la chiavetta dei backup; il «-»: una chiavetta mai montata non ferma l'avvio (il rifiuto lo dà
		// aggiorna, con la prenotazione che resta).
		"ReadWritePaths="+scambio.CartellaDati+" -"+chiavettaDellUnità,
		"PrivateDevices=yes",
		"ProtectKernelTunables=yes",
		"ProtectKernelModules=yes",
		"ProtectControlGroups=yes",
		"RestrictSUIDSGID=yes",
		"LockPersonality=yes",
		"SystemCallArchitectures=native",
	)
	// Mai root né utenti dinamici, niente ambiente o comandi in più presi da fuori, nessun montaggio sopra i segreti
	// (il backup cifra con la chiave in secrets/).
	senzaRighe(t, "gestrip-notte.service", serv, "User=root", "DynamicUser=", "Environment", "PassEnvironment=",
		"ExecStartPre=", "ExecStartPost=", "InaccessiblePaths=", "Restart=")
	for _, r := range serv {
		if strings.HasPrefix(r, "ExecStart=") && r != "ExecStart="+scambio.Programma+" notte" {
			t.Errorf("ExecStart in più: %q", r)
		}
	}
	if !strings.HasPrefix(scambio.CartellaRichiesta, scambio.CartellaDati+"/") {
		t.Fatal("la cartella della richiesta non sta in quella dei dati")
	}
}

// Il tetto dell'unità contiene il tetto prima della richiesta e l'attesa dell'esito, con un margine: così il SIGTERM
// di systemd non arriva mai durante l'attesa (che lascerebbe GestRip fermo sul giornale). E l'ultima richiesta
// possibile (23:00 + tetto) lascia l'attesa e il rientro finire prima delle 06:30: altrimenti la finestra della D-215
// la rifiuterebbe comunque.
func TestTempiDellaNotte(t *testing.T) {
	if tempoMassimoNotte <= tettoPrimaDellaRichiestaNotte+tempoAttesaEsito {
		t.Fatalf("TimeoutStartSec %v non sta sopra tetto %v + attesa %v", tempoMassimoNotte, tettoPrimaDellaRichiestaNotte, tempoAttesaEsito)
	}
	if fine := 23*time.Hour + tettoPrimaDellaRichiestaNotte + tempoAttesaEsito; fine > 24*time.Hour+6*time.Hour+30*time.Minute {
		t.Fatalf("l'ultima attesa finirebbe dopo l'apertura: %v", fine)
	}
}

// systemd-analyze calendar sull'OnCalendar del timer (se il comando c'è): la forma è valida e normalizzata. verify
// non si usa: vuole il binario in /opt/gestrip e l'utente gestrip, che qui non ci sono, e fallirebbe per quelli.
func TestCalendarioDellaNotte(t *testing.T) {
	sa, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("systemd-analyze non c'è")
	}
	var oc string
	for _, r := range righeDiDeploy(t, "gestrip-notte.timer") {
		if v, ok := strings.CutPrefix(r, "OnCalendar="); ok {
			oc = v
		}
	}
	cmd := exec.Command(sa, "calendar", oc)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(string(out), "Normalized form: *-*-* 23:00:00") {
		t.Fatalf("%s", out)
	}
}
