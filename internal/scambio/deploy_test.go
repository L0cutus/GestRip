package scambio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// senzaSpazi riscrive un'assegnazione come la legge systemd, che toglie gli spazi attorno all'uguale: «User = root»
// diventa «User=root», così i divieti e le righe volute valgono comunque sia scritta.
func senzaSpazi(riga string) string {
	k, v, ok := strings.Cut(riga, "=")
	if !ok {
		return strings.TrimSpace(riga)
	}
	return strings.TrimSpace(k) + "=" + strings.TrimSpace(v)
}

// righeUnità legge un'unità di deploy/ e dà le righe significative (niente commenti né righe vuote), con le
// assegnazioni senza spazi attorno all'uguale.
func righeUnità(t *testing.T, nome string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", nome))
	if err != nil {
		t.Fatal(err)
	}
	var righe []string
	for _, r := range strings.Split(string(b), "\n") {
		r = senzaSpazi(r)
		if r != "" && !strings.HasPrefix(r, "#") && !strings.HasPrefix(r, ";") {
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
	// Niente che impedisca la salute su loopback (PrivateNetwork), il cambio d'utente di `versione` (PrivateUsers) e
	// niente ambiente o comandi in più presi da fuori.
	nonContiene(t, "gestrip-scambio.service", serv,
		"PrivateNetwork=", "PrivateUsers=", "Environment", "PassEnvironment=", "ExecStartPre=", "ExecStartPost=")
	// D-239: nessuna riga sull'utente, nemmeno User=root. Senza, un servizio di sistema gira comunque da root; con un
	// utente indicato e un vincolo che usa seccomp systemd toglie CAP_SETUID, e con NoNewPrivileges l'aiutante non la
	// riprende: `versione` e la copia del database come utente del servizio danno EPERM. AmbientCapabilities= sarebbe
	// il rimedio sbagliato: la capability passerebbe anche ai programmi lanciati.
	nonContiene(t, "gestrip-scambio.service", serv,
		"User=", "Group=", "SupplementaryGroups=", "DynamicUser=", "AmbientCapabilities=")
	// Una chiave ripetuta potrebbe annullare la riga buona di sopra (per systemd vale l'ultima: «NoNewPrivileges=no»).
	viste := map[string]bool{}
	for _, r := range serv {
		if k, _, ok := strings.Cut(r, "="); ok && viste[k] {
			t.Errorf("gestrip-scambio.service: %s= ripetuta", k)
		} else if ok {
			viste[k] = true
		}
	}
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

func TestSenzaSpazi(t *testing.T) {
	for riga, voluta := range map[string]string{
		"User = root": "User=root", " User\t=root ": "User=root", "User=": "User=", "[Service]": "[Service]",
		"ReadWritePaths= /a /b": "ReadWritePaths=/a /b", "A=b = c": "A=b = c",
	} {
		if r := senzaSpazi(riga); r != voluta {
			t.Errorf("%q: %q, voluto %q", riga, r, voluta)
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
