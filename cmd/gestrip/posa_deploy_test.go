package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// gestrip.service e deploy/posa.sh (slice 225a, D-236): righe chiave e nomi legati alle costanti del codice. Solo
// lettura: niente si installa.

// valoreDi è il valore della riga «chiave=…» (l'ultima, come systemd); "" se manca.
func valoreDi(righe []string, chiave string) string {
	v := ""
	for _, r := range righe {
		if x, ok := strings.CutPrefix(r, chiave+"="); ok {
			v = x
		}
	}
	return v
}

// durataSystemd legge le sole forme usate nelle unità: «Nmin» e «Ns».
func durataSystemd(t *testing.T, s string) time.Duration {
	t.Helper()
	for suffisso, unità := range map[string]time.Duration{"min": time.Minute, "s": time.Second} {
		if n, ok := strings.CutSuffix(s, suffisso); ok {
			if v, err := strconv.Atoi(n); err == nil && v > 0 {
				return time.Duration(v) * unità
			}
		}
	}
	t.Fatalf("durata %q non letta", s)
	return 0
}

// inventario: OPS-15, OPS-25
func TestUnitaDelServizio(t *testing.T) {
	// Il file si chiama come il servizio che l'aiutante ferma e avvia, e come quello che il tecnico riavvia.
	serv := righeDiDeploy(t, scambio.NomeServizio)
	if apparecchio.ComandoRiavvio != "sudo systemctl restart "+strings.TrimSuffix(scambio.NomeServizio, ".service") {
		t.Errorf("ComandoRiavvio %q non riavvia %s", apparecchio.ComandoRiavvio, scambio.NomeServizio)
	}
	conRighe(t, scambio.NomeServizio, serv, "[Unit]", "[Service]", "[Install]")
	// Ogni chiave una sola volta e con il valore giusto: una seconda riga (systemd tiene l'ultima, e ReadWritePaths le
	// somma) non deve passare.
	for _, kv := range [][2]string{
		{"StartLimitIntervalSec", "5min"}, {"StartLimitBurst", "20"},
		{"Type", "exec"}, {"User", utenteDelServizio}, {"Group", utenteDelServizio},
		{"ExecStart", scambio.Programma + " serve"}, {"Restart", "on-failure"}, {"RestartSec", "30s"},
		{"TimeoutStartSec", "10min"}, {"TimeoutStopSec", "2min"},
		{"MemoryMax", "5G"}, {"MemorySwapMax", "0"}, {"OOMPolicy", "continue"},
		{"UMask", "0077"}, {"LimitCORE", "0"}, {"NoNewPrivileges", "yes"}, {"PrivateTmp", "yes"}, {"ProtectHome", "yes"},
		{"ProtectSystem", "strict"},
		// La cartella dei dati e la chiavetta dei backup (230), come nella notte; il «-»: senza la cartella parte lo stesso.
		{"ReadWritePaths", scambio.CartellaDati + " -" + chiavettaDellUnità},
		{"ProtectKernelTunables", "yes"}, {"ProtectKernelModules", "yes"}, {"ProtectKernelLogs", "yes"},
		{"ProtectControlGroups", "yes"}, {"RestrictSUIDSGID", "yes"}, {"LockPersonality", "yes"},
		{"SystemCallArchitectures", "native"}, {"WantedBy", "multi-user.target"},
	} {
		var trovate []string
		for _, r := range serv {
			if strings.HasPrefix(r, kv[0]+"=") {
				trovate = append(trovate, r)
			}
		}
		if len(trovate) != 1 || trovate[0] != kv[0]+"="+kv[1] {
			t.Errorf("%s: righe %q, voluta solo %q", scambio.NomeServizio, trovate, kv[0]+"="+kv[1])
		}
	}
	// Niente PrivateDevices (230): nasconderebbe la scheda grafica ai sidecar. Niente attese della chiavetta, niente root, ambiente, comandi in più o montaggi dentro i dati;
	// senza KillMode= vale quello di systemd, che alla fermata chiude anche i sidecar.
	senzaRighe(t, scambio.NomeServizio, serv, "PrivateDevices=", "After=", "Requires=", "RequiresMountsFor=", "BindsTo=", "User=root", "DynamicUser=", "Environment",
		"PassEnvironment=", "ExecStartPre=", "ExecStartPost=", "PrivateNetwork=", "PrivateUsers=", "InaccessiblePaths=",
		"ReadOnlyPaths=", "KillMode=")
	for _, r := range serv {
		if strings.HasPrefix(r, "ExecStart=") && r != "ExecStart="+scambio.Programma+" serve" {
			t.Errorf("ExecStart in più: %q", r)
		}
	}
	// La notte gira con lo stesso utente (il proprietario dei dati).
	conRighe(t, "gestrip-notte.service", righeDiDeploy(t, "gestrip-notte.service"), "User="+utenteDelServizio)
}

// inventario: OPS-15
// I tempi dell'unità rispetto all'aiutante: l'avvio sotto TempoAvvio, la fermata sotto il tempo di un comando
// systemctl, e il tetto di avvii mai raggiunto dal giro dei riavvii più i due avvii dell'aiutante (nuova e vecchia).
func TestTempiDelServizio(t *testing.T) {
	serv := righeDiDeploy(t, scambio.NomeServizio)
	if d := durataSystemd(t, valoreDi(serv, "TimeoutStartSec")); d >= scambio.TempoAvvio {
		t.Errorf("TimeoutStartSec %v non sta sotto TempoAvvio %v", d, scambio.TempoAvvio)
	}
	if d := durataSystemd(t, valoreDi(serv, "TimeoutStopSec")); d >= scambio.TempoSystemctl {
		t.Errorf("TimeoutStopSec %v non sta sotto TempoSystemctl %v", d, scambio.TempoSystemctl)
	}
	riavvio := durataSystemd(t, valoreDi(serv, "RestartSec"))
	// La versione nuova in crash (slice 258, D-254): RiavviiMassimi riavvii devono passare ben prima del tempo massimo, al
	// più in un quarto; con un RestartSec più lungo la soglia non servirebbe.
	if d := scambio.RiavviiMassimi * riavvio; 4*d > scambio.TempoAvvio {
		t.Errorf("%d riavvii ogni %v fanno %v: non stanno ben sotto TempoAvvio %v", scambio.RiavviiMassimi, riavvio, d, scambio.TempoAvvio)
	}
	intervallo := durataSystemd(t, valoreDi(serv, "StartLimitIntervalSec"))
	tetto, err := strconv.Atoi(valoreDi(serv, "StartLimitBurst"))
	if err != nil || tetto <= int(intervallo/riavvio)+1+2 {
		t.Errorf("StartLimitBurst %d (%v) raggiungibile in %v con un riavvio ogni %v", tetto, err, intervallo, riavvio)
	}
}

// posa.sh usa gli stessi percorsi e nomi del codice e installa tutte le unità di deploy/.
func TestPosaConLeCostanti(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "deploy", "posa.sh"))
	if err != nil {
		t.Fatal(err)
	}
	testo := string(b)
	vars := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^([A-Z_]+)=(.*)$`).FindAllStringSubmatch(testo, -1) {
		if _, già := vars[m[1]]; !già {
			vars[m[1]] = os.Expand(strings.Trim(m[2], "()"), func(k string) string { return vars[k] })
		}
	}
	attese := map[string]string{
		"UTENTE": utenteDelServizio, "OPT": scambio.Radice, "RELEASES": scambio.Radice + "/" + aggiorna.CartellaReleases,
		"CURRENT": scambio.Radice + "/" + aggiorna.NomeCorrente, "CONF": apparecchio.PercorsoConfigurazione,
		"ETC": filepath.Dir(apparecchio.PercorsoConfigurazione), "DATI": scambio.CartellaDati,
		"SCAMBIO": scambio.CartellaRichiesta, "SEGRETI": scambio.CartellaDati + "/" + backup.CartellaSegreti,
		"SALUTE": scambio.IndirizzoSalute, "STATO": scambio.CartellaStato, "MANIFEST": pacchetto.NomeManifest, "FIRMA": pacchetto.NomeFirma,
	}
	for k, v := range attese {
		if vars[k] != v {
			t.Errorf("posa.sh: %s=%q, voluto %q", k, vars[k], v)
		}
	}
	unità, _ := filepath.Glob(filepath.Join("..", "..", "deploy", "gestrip*.*"))
	var nomi []string
	for _, u := range unità {
		nomi = append(nomi, filepath.Base(u))
	}
	if posa := strings.Fields(vars["UNITA"]); !slices.Equal(slices.Sorted(slices.Values(posa)), nomi) {
		t.Errorf("posa.sh installa %v, in deploy/ ci sono %v", posa, nomi)
	}
	if !slices.Equal(strings.Fields(vars["SONNO"]), []string{"sleep.target", "suspend.target", "hibernate.target", "hybrid-sleep.target"}) {
		t.Errorf("posa.sh maschera %q", vars["SONNO"])
	}
	if !slices.Equal(strings.Fields(vars["ACCESE"]), []string{scambio.NomeServizio, "gestrip-scambio.path", "gestrip-notte.timer"}) {
		t.Errorf("posa.sh accende %q", vars["ACCESE"])
	}
	// Proprietari e permessi delle cartelle che l'aiutante e aggiorna controllano; current relativo come Scambia.
	for _, r := range []string{
		`cartella "$DATI" "$UTENTE:$UTENTE" 750`, `cartella "$SCAMBIO" "$UTENTE:$UTENTE" 700`,
		`cartella "$STATO" root:root 755`, `cartella "$OPT" root:root 755`, `cartella "$ETC" root:root 755`,
		`ln -s -- "` + aggiorna.CartellaReleases + `/$V"`, `$OPT/.` + aggiorna.NomeCorrente + `.tmp-posa"`,
	} {
		if !strings.Contains(testo, r) {
			t.Errorf("posa.sh: manca %q", r)
		}
	}
}

// Il testo d'uso di main.go dice il nome vero dell'utente del servizio, non più il segnaposto (slice 225a).
func TestUsoConLUtenteDelServizio(t *testing.T) {
	b, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "sudo -u "+utenteDelServizio+" gestrip") || strings.Contains(string(b), "<utente del servizio>") {
		t.Errorf("main.go: testo d'uso senza «sudo -u %s gestrip» o con il segnaposto", utenteDelServizio)
	}
	if utenteDelServizio != "gestrip" {
		t.Errorf("utenteDelServizio = %q", utenteDelServizio)
	}
}
