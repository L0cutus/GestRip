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
		// La cartella dei dati intera (212): rinominare il database e i suoi vicini vuole la cartella scrivibile, e la
		// copia (figlio dell'aiutante, stesso spazio dei montaggi) scrive in scambio-prima/ e nei -wal/-shm. Contiene
		// la cartella della richiesta.
		"ReadWritePaths="+Radice+" "+CartellaStato+" "+CartellaDati,
		"TimeoutStartSec=105min",
		// Verificato (212): né l'aiutante né `gestrip copia-per-il-ritorno` (db.Apri del solo database, VACUUM INTO,
		// rinnovo della chiave nella tabella segreti del database) toccano secrets/ o cache/. media/ non è più in sola
		// lettura dalla 214: il torna-indietro ne fa collegamenti fissi, e link() da un montaggio in sola lettura (il
		// bind mount di ReadOnlyPaths) dà EXDEV anche sullo stesso disco.
		"InaccessiblePaths=-"+CartellaDati+"/secrets",
		"ReadOnlyPaths=-"+CartellaDati+"/cache",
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
		// Nessun montaggio sopra l'archivio media (214): farebbe fallire i collegamenti fissi del torna-indietro.
		if !strings.HasPrefix(r, "#") && strings.Contains(r, CartellaDati+"/"+CartellaMedia) {
			t.Errorf("riga che monta l'archivio media: %q", r)
		}
	}
}

// I tempi del giro (212): il tetto dell'unità contiene la copia del database e le due attese (nuova e vecchia) con le
// chiamate a systemctl; la cartella della richiesta sta dentro quella dei dati (coperta da ReadWritePaths).
func TestTempiERicopertura(t *testing.T) {
	if TempoMassimoAiutante < TempoCopiaDatabase+2*TempoAvvio+6*TempoSystemctl {
		t.Fatalf("TempoMassimoAiutante %v troppo corto", TempoMassimoAiutante)
	}
	if !strings.HasPrefix(CartellaRichiesta, CartellaDati+"/") {
		t.Fatal("la cartella della richiesta non sta in quella dei dati")
	}
}
