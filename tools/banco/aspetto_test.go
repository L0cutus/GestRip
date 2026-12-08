package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// I colori della barra dopo il livello browser (aspetto.go, slice 172): le tre chiavi tolte dalle due app, poi la barra
// ricontrollata dal livello HTTP sugli scenari di bench/dopo-browser.

// inventario: ADM-06
// Lo script dello standalone non avvia l'applicazione: apre il database con la chiave, in WAL e con il busy_timeout dello
// standalone (lo standalone sta girando), toglie le tre chiavi e ne conta quelle rimaste.
func TestScriptAspetto(t *testing.T) {
	s := scriptAspetto()
	chiavi := `'navbar_bg', 'navbar_text', 'navbar_logo_size'`
	for _, x := range []string{`Database.load_key!("/run/secrets/sqlcipher.key")`, `database: "/data/gestrip.db", key: key, journal_mode: :wal, busy_timeout: 5_000`,
		`"DELETE FROM settings WHERE key IN (` + chiavi + `)"`, `"SELECT count(*) FROM settings WHERE key IN (` + chiavi + `)"`, `IO.puts("GR_ASPETTO:#{restano}")`} {
		if !strings.Contains(s, x) {
			t.Errorf("script senza %q", x)
		}
	}
	if strings.Contains(s, "ensure_all_started(:gestrip_standalone)") || strings.Contains(s, "Repo") {
		t.Error("lo script avvia l'applicazione")
	}
}

// inventario: ADM-06
// Il container dello script: senza rete, con le protezioni dello standalone, i dati dell'istanza scrivibili e i due segreti
// in sola lettura; niente media e niente credenziali degli account.
func TestComandoAspetto(t *testing.T) {
	n := nomi{base: "grgo-t0", dir: "/run/t0"}
	c := strings.Join(comandoAspetto(n, "img:1"), " ")
	for _, x := range []string{"run --rm --name grgo-t0-aspetto --network none", "--read-only", "--cap-drop ALL",
		"type=bind,src=/run/t0/data,dst=/data", "type=bind,src=/run/t0/secrets/sqlcipher.key,dst=/run/secrets/sqlcipher.key,readonly",
		"DATABASE_PATH=/data/gestrip.db", "RELEASE_DISTRIBUTION=none", "img:1 bin/gestrip_standalone eval "} {
		if !strings.Contains(c, x) {
			t.Errorf("comando senza %q: %s", x, c)
		}
	}
	for _, x := range []string{"/data/media", "admin_password", "admin_email", "dst=/data,readonly"} {
		if strings.Contains(c, x) {
			t.Errorf("comando con %q", x)
		}
	}
	if !slices.Contains(suffissiContainer(), "-aspetto") || !slices.Contains(suffissiContainer(), "-dopo") {
		t.Error("giu non toglie i container dell'aspetto")
	}
}

// inventario: ADM-06
func TestLeggiEsitoAspetto(t *testing.T) {
	if err := leggiEsitoAspetto("x\nGR_ASPETTO:0\n"); err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{"", "GR_ASPETTO:1", "GR_ASPETTO:0\nGR_ASPETTO:0", "GR_ASPETTO:"} {
		if err := leggiEsitoAspetto(out); err == nil {
			t.Errorf("%q accettato", out)
		}
	}
}

// inventario: ADM-06
// Nel Go si tolgono le tre chiavi e solo quelle; un database che non c'è è un errore (non se ne crea uno vuoto).
func TestTogliAspettoGo(t *testing.T) {
	p := filepath.Join(t.TempDir(), "gestrip.db")
	d, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"navbar_bg", "navbar_text", "navbar_logo_size", "logo_modalita"} {
		if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, '1', '2026-01-01T00:00:00Z')`, k); err != nil {
			t.Fatal(err)
		}
	}
	if err := togliAspettoGo(p); err != nil {
		t.Fatal(err)
	}
	var resto []string
	righe, err := d.Lettura.Query(`SELECT chiave FROM impostazioni ORDER BY chiave`)
	if err != nil {
		t.Fatal(err)
	}
	for righe.Next() {
		var k string
		if err := righe.Scan(&k); err != nil {
			t.Fatal(err)
		}
		resto = append(resto, k)
	}
	if err := errors.Join(righe.Err(), righe.Close(), d.Chiudi()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(resto, "logo_modalita") || slices.ContainsFunc(resto, func(k string) bool { return strings.HasPrefix(k, "navbar_") }) {
		t.Errorf("chiavi rimaste %v", resto)
	}
	if err := togliAspettoGo(filepath.Join(t.TempDir(), "manca.db")); err == nil {
		t.Error("database mancante accettato")
	}
}

// aspettoFinto prepara un'istanza per aspettoDopoIlBrowser: runtime.json, esito.json verde, il database del Go e i ganci di
// docker (lo script dello standalone risponde out; il livello HTTP dopo risponde errDopo).
func aspettoFinto(t *testing.T, out string, errDopo error) (nomi, opzioniEsegui, *[]string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GESTRIP_BANCO_RUN", filepath.Join(dir, "run"))
	n, _ := nomiPer("t0")
	for _, d := range []string{filepath.Join(n.dir, "esito"), filepath.Join(n.dir, "go-data"), filepath.Join(dir, "scen"), filepath.Join(dir, "dopo-browser"), filepath.Join(dir, "browser")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for p, c := range map[string]string{
		filepath.Join(n.dir, "runtime.json"):               `{"sintetica":true,"dati":"sintetici-import","immagine_standalone":"img:1"}`,
		filepath.Join(n.dir, "esito", "esito.json"):        `{"verde":true,"dati":"sintetici-import","scenari":{"colori-barra":true}}`,
		filepath.Join(dir, "banco"):                        "x",
		filepath.Join(dir, "dev.json"):                     "[]",
		filepath.Join(dir, "browser", "colori-barra.json"): `{}`,
	} {
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	d, err := db.Apri(filepath.Join(n.dir, "go-data", "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('navbar_bg', '#123456', '2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	var comandi []string
	fa, tiene := dockerFa, dockerTiene
	t.Cleanup(func() { dockerFa, dockerTiene = fa, tiene })
	dockerTiene = func(args ...string) (string, error) {
		comandi = append(comandi, strings.Join(args, " "))
		return out, nil
	}
	dockerFa = func(args ...string) error {
		comandi = append(comandi, strings.Join(args, " "))
		return errDopo
	}
	return n, opzioniEsegui{bin: filepath.Join(dir, "banco"), scen: filepath.Join(dir, "scen"), dev: filepath.Join(dir, "dev.json"),
		inv: filepath.Join(dir, "manca.md"), scenBrowser: filepath.Join(dir, "browser")}, &comandi
}

// inventario: ADM-06
// Dopo il browser: lo script dello standalone, le chiavi tolte dal Go, poi il livello HTTP su bench/dopo-browser con il
// suo container e il suo esito; l'esito resta verde con dopo_browser «verde». Un rifiuto rende rosso l'esito e lo
// scenario colori-barra; senza lo scenario nel livello browser non si fa niente.
func TestAspettoDopoIlBrowser(t *testing.T) {
	t.Run("verde", func(t *testing.T) {
		n, o, comandi := aspettoFinto(t, "GR_ASPETTO:0", nil)
		dopo := filepath.Join(filepath.Dir(o.scen), "dopo-browser")
		if err := aspettoDopoIlBrowser(n, o, dopo); err != nil {
			t.Fatal(err)
		}
		if len(*comandi) != 2 || !strings.Contains((*comandi)[0], "--name "+n.base+"-aspetto") ||
			!strings.Contains((*comandi)[1], "--name "+n.base+"-dopo") || !strings.Contains((*comandi)[1], "-esito /banco/esito/esito-dopo.json") ||
			!strings.Contains((*comandi)[1], "src="+dopo+",dst=/banco/scenari") || strings.Contains((*comandi)[1], "esito/esito.json") {
			t.Fatalf("comandi %q", *comandi)
		}
		e, err := leggiEsito(filepath.Join(n.dir, "esito", "esito.json"))
		if err != nil || e["verde"] != true || e["dopo_browser"] != "verde" {
			t.Fatalf("esito %v %v", e, err)
		}
		// Le chiavi del Go devono essere già tolte da aspettoDopoIlBrowser: si contano, non si ritolgono.
		d, err := db.Apri(filepath.Join(n.dir, "go-data", "gestrip.db"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = d.Chiudi() }()
		var restano int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM impostazioni WHERE chiave LIKE 'navbar_%'`).Scan(&restano); err != nil || restano != 0 {
			t.Fatalf("chiavi della barra rimaste nel Go: %d %v", restano, err)
		}
	})
	t.Run("cartella dopo assente", func(t *testing.T) {
		n, o, comandi := aspettoFinto(t, "GR_ASPETTO:0", nil)
		if err := aspettoDopoIlBrowser(n, o, filepath.Join(filepath.Dir(o.scen), "manca")); err != nil {
			t.Fatal(err)
		}
		if len(*comandi) != 1 || !strings.Contains((*comandi)[0], "--name "+n.base+"-aspetto") {
			t.Fatalf("comandi %q", *comandi)
		}
	})
	for nome, c := range map[string]struct {
		out     string
		errDopo error
		quanti  int
	}{
		"standalone con chiavi": {"GR_ASPETTO:3", nil, 1},
		"barra ancora colorata": {"GR_ASPETTO:0", errors.New("banco rosso"), 2},
	} {
		t.Run(nome, func(t *testing.T) {
			n, o, comandi := aspettoFinto(t, c.out, c.errDopo)
			err := aspettoDopoIlBrowser(n, o, filepath.Join(filepath.Dir(o.scen), "dopo-browser"))
			if err == nil || len(*comandi) != c.quanti {
				t.Fatalf("errore %v, comandi %q", err, *comandi)
			}
			e, _ := leggiEsito(filepath.Join(n.dir, "esito", "esito.json"))
			if e["verde"] != false || !strings.HasPrefix(e["dopo_browser"].(string), "rosso: ") || e["scenari"].(map[string]any)["colori-barra"] != false {
				t.Fatalf("esito %v", e)
			}
		})
	}
	t.Run("senza lo scenario", func(t *testing.T) {
		n, o, comandi := aspettoFinto(t, "GR_ASPETTO:0", nil)
		if err := os.Remove(filepath.Join(o.scenBrowser, "colori-barra.json")); err != nil {
			t.Fatal(err)
		}
		if err := aspettoDopoIlBrowser(n, o, filepath.Join(filepath.Dir(o.scen), "dopo-browser")); err != nil || len(*comandi) != 0 {
			t.Fatalf("errore %v, comandi %q", err, *comandi)
		}
	})
}

// inventario: ADM-06
// Gli scenari di bench/dopo-browser si leggono come quelli HTTP e controllano la barra con lo style vuoto nelle due barre
// (LiveView stampa uno style nil come attributo vuoto; banco s172a, coordinatore 08/12).
func TestScenariDopoBrowser(t *testing.T) {
	ss, err := leggiScenari(filepath.Join("..", "..", cartellaDopoBrowser))
	if err != nil {
		t.Fatal(err)
	}
	if len(ss) != 1 || ss[0].Nome != "aspetto-barra-tolto" {
		t.Fatalf("scenari %v", ss)
	}
	visti := 0
	for _, p := range ss[0].Passi {
		for k, v := range p.Atteso {
			if k == "attributo:.navbar@1:style" || k == "attributo:.workshop-header@1:style" {
				if v != "" {
					t.Errorf("%s = %q", k, v)
				}
				visti++
			}
		}
	}
	if visti != 2 {
		t.Errorf("barre controllate %d", visti)
	}
}

// inventario: ADM-06
// Nello script del browser colori-barra è fra gli scenari IN_FONDO e gira dopo tutti, anche dopo domanda-foto.
func TestColoriBarraPerUltimo(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("browser", "banco.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, x := range []string{`'domanda-foto': domandaFoto, 'colori-barra': coloriBarra};`, `const ULTIMI = ['domanda-foto', 'colori-barra'];`,
		`.sort((x, y) => rangoUltimo(x) - rangoUltimo(y))`, `'colori-barra': null};`} {
		if !strings.Contains(s, x) {
			t.Errorf("banco.mjs senza %q", x)
		}
	}
}
