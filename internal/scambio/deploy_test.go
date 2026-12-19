package scambio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// righeUnità legge un'unità di deploy/ e dà le righe significative (niente commenti né righe vuote).
func righeUnità(t *testing.T, nome string) []string {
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

func contiene(t *testing.T, nome string, righe []string, attese ...string) {
	t.Helper()
	for _, a := range attese {
		trovata := false
		for _, r := range righe {
			if r == a {
				trovata = true
			}
		}
		if !trovata {
			t.Errorf("%s: manca la riga %q", nome, a)
		}
	}
}

func nonContiene(t *testing.T, nome string, righe []string, prefissi ...string) {
	t.Helper()
	for _, p := range prefissi {
		for _, r := range righe {
			if strings.HasPrefix(r, p) {
				t.Errorf("%s: riga vietata %q", nome, r)
			}
		}
	}
}

func TestUnitàDiDeploy(t *testing.T) {
	path := righeUnità(t, "gestrip-scambio.path")
	contiene(t, "gestrip-scambio.path", path,
		"[Path]",
		"PathExists="+FileRichiesta,
		"Unit=gestrip-scambio.service",
		"[Install]",
		"WantedBy=paths.target",
	)
	serv := righeUnità(t, "gestrip-scambio.service")
	contiene(t, "gestrip-scambio.service", serv,
		"[Service]",
		"Type=oneshot",
		"User=root",
		"ExecStart="+Programma+" scambio",
		"NoNewPrivileges=yes",
		"PrivateTmp=yes",
		"ProtectHome=yes",
		"ProtectSystem=strict",
		"ReadWritePaths="+Radice+" "+CartellaStato+" "+CartellaRichiesta,
		"UMask=0077",
		"LimitCORE=0",
		"PrivateDevices=yes",
		"ProtectKernelTunables=yes",
		"ProtectKernelModules=yes",
		"ProtectControlGroups=yes",
		"RestrictSUIDSGID=yes",
		"LockPersonality=yes",
		"SystemCallArchitectures=native",
	)
	// Niente che impedisca la salute su loopback (PrivateNetwork), il cambio d'utente di `versione` (PrivateUsers),
	// l'esecuzione come root (DynamicUser), e niente ambiente o comandi in più presi da fuori.
	nonContiene(t, "gestrip-scambio.service", serv,
		"PrivateNetwork=", "PrivateUsers=", "Environment", "PassEnvironment=", "ExecStartPre=", "ExecStartPost=",
		"DynamicUser=")
	for _, r := range serv {
		if strings.HasPrefix(r, "ExecStart=") && r != "ExecStart="+Programma+" scambio" {
			t.Errorf("ExecStart in più: %q", r)
		}
	}
}
