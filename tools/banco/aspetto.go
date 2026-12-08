package main

// I colori della barra dopo il livello browser (slice 172, ADM-06, scelta tecnica 4 del piano T4.15). Lo scenario
// browser colori-barra (IN_FONDO, per ultimo) salva i colori nelle due app, e lo stato «mai scelti» non si rimette dalla
// pagina: finito il browser, il banco toglie navbar_bg, navbar_text e navbar_logo_size dal database delle due app
// (come il passo dei token, token.go, scrive nello standalone con lo script della sua immagine), poi fa girare con il
// livello HTTP gli scenari di bench/dopo-browser, che controllano che la barra non abbia più lo style.
//   - Standalone: lo script nell'immagine dello standalone, senza rete, sui dati dell'istanza mentre lo standalone gira
//     (SQLCipher: l'host non lo apre). Non avvia l'applicazione: una connessione Exqlite con la chiave, in WAL e con il
//     busy_timeout dello standalone, una DELETE e il conto delle righe rimaste.
//   - Go: il database dell'istanza aperto dall'host, come la semina (seminaGo), una DELETE e il conto.
// Nessuna riga di registro: è il banco che rimette il suo stato, non un'azione del titolare.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/L0cutus/gestrip/internal/db"
)

const (
	passoAspetto = "aspetto"
	// scenarioBrowserAspetto è lo scenario browser che salva i colori: senza, niente da togliere.
	scenarioBrowserAspetto = "colori-barra"
	// cartellaDopoBrowser sono gli scenari HTTP che girano dopo il browser e la pulizia.
	cartellaDopoBrowser = "bench/dopo-browser"
	// esitoDopoBrowser è l'esito del livello HTTP dopo il browser, accanto a esito.json.
	esitoDopoBrowser = "esito-dopo.json"
)

// chiaviAspettoBarra sono le chiavi dei colori della barra, uguali nelle due app.
var chiaviAspettoBarra = []string{"navbar_bg", "navbar_text", "navbar_logo_size"}

// elencoChiaviSQL è «'navbar_bg', 'navbar_text', 'navbar_logo_size'» (nomi fissi, senza virgolette dentro).
func elencoChiaviSQL() string {
	q := make([]string, len(chiaviAspettoBarra))
	for i, k := range chiaviAspettoBarra {
		q[i] = "'" + k + "'"
	}
	return strings.Join(q, ", ")
}

// scriptAspetto è lo script dello standalone: toglie le tre chiavi e dice quante ne restano (GR_ASPETTO:0).
func scriptAspetto() string {
	return `Logger.configure(level: :error)
Application.load(:gestrip_standalone)
{:ok, _} = Application.ensure_all_started(:ecto_sqlite3)
alias GestripStandalone.Database
alias Exqlite.Basic
key = Database.load_key!("/run/secrets/sqlcipher.key")
{:ok, conn} = Exqlite.Connection.connect(database: "/data/gestrip.db", key: key, journal_mode: :wal, busy_timeout: 5_000)
{:ok, _rows, _columns} = conn |> Basic.exec("DELETE FROM settings WHERE key IN (` + elencoChiaviSQL() + `)") |> Basic.rows()
{:ok, [[restano]], _columns} = conn |> Basic.exec("SELECT count(*) FROM settings WHERE key IN (` + elencoChiaviSQL() + `)") |> Basic.rows()
_ = Basic.close(conn)
IO.puts("GR_ASPETTO:#{restano}")`
}

// comandoAspetto gira come il decifra della catena: stessa immagine, senza rete, stesse protezioni; i dati dell'istanza
// (scrivibili, è il database dello standalone che gira) e i due segreti che config/runtime.exs pretende.
func comandoAspetto(n nomi, img string) []string {
	a := append(passoSenzaRete(n, passoAspetto), protezioniStandalone(n)...)
	a = append(a, monta(filepath.Join(n.dir, "data"), "/data", false)...)
	for _, k := range []string{"sqlcipher.key", "secret_key_base"} {
		a = append(a, monta(filepath.Join(n.dir, "secrets", k), "/run/secrets/"+k, true)...)
	}
	a = append(a, "--env", "DATABASE_PATH=/data/gestrip.db",
		"--env", "SECRET_KEY_BASE_FILE=/run/secrets/secret_key_base", "--env", "SQLCIPHER_KEY_FILE=/run/secrets/sqlcipher.key",
		"--env", "RELEASE_TMP=/tmp", "--env", "RELEASE_DISTRIBUTION=none", "--env", "ERL_CRASH_DUMP=/dev/null")
	return append(a, img, "bin/gestrip_standalone", "eval", scriptAspetto())
}

// leggiEsitoAspetto vuole una sola riga GR_ASPETTO:, con zero chiavi rimaste.
func leggiEsitoAspetto(out string) error {
	righe := righeMarcatore(out, "GR_ASPETTO:")
	switch {
	case len(righe) != 1:
		return fmt.Errorf("colori della barra nello standalone: %d righe GR_ASPETTO, ne serve una", len(righe))
	case righe[0] != "0":
		return fmt.Errorf("colori della barra nello standalone: restano %s chiavi", righe[0])
	}
	return nil
}

// togliAspettoGo toglie le tre chiavi dal database del Go in percorso e controlla che non ne resti nessuna.
func togliAspettoGo(percorso string) error {
	if _, err := os.Stat(percorso); err != nil {
		return fmt.Errorf("database del Go: %w", err)
	}
	d, err := db.Apri(percorso)
	if err != nil {
		return err
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	if _, err := d.Scrittura.ExecContext(ctx, `DELETE FROM impostazioni WHERE chiave IN (`+elencoChiaviSQL()+`)`); err != nil {
		return fmt.Errorf("colori della barra nel Go: %w", err)
	}
	var restano int
	if err := d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM impostazioni WHERE chiave IN (`+elencoChiaviSQL()+`)`).Scan(&restano); err != nil {
		return err
	}
	if restano != 0 {
		return fmt.Errorf("colori della barra nel Go: restano %d chiavi", restano)
	}
	return nil
}

// immagineStandalone è l'immagine dello standalone da runtime.json dell'istanza.
func immagineStandalone(n nomi) (string, error) {
	b, err := leggiPiccolo(filepath.Join(n.dir, "runtime.json"), 1<<20)
	if err != nil {
		return "", err
	}
	var rt struct {
		Immagine string `json:"immagine_standalone"`
	}
	if err := json.Unmarshal(b, &rt); err != nil || rt.Immagine == "" {
		return "", errors.Join(errors.New("runtime.json: manca immagine_standalone"), err)
	}
	return rt.Immagine, nil
}

// togliAspetto toglie i colori della barra dalle due app dell'istanza n.
func togliAspetto(n nomi) error {
	img, err := immagineStandalone(n)
	if err != nil {
		return err
	}
	fmt.Println("dopo il browser: colori della barra tolti dalle due app…")
	out, errDocker := dockerTiene(comandoAspetto(n, img)...)
	if err := leggiEsitoAspetto(out); err != nil {
		return errors.Join(err, errDocker)
	}
	if errDocker != nil {
		return fmt.Errorf("colori della barra nello standalone: %w", errDocker)
	}
	return togliAspettoGo(filepath.Join(n.dir, "go-data", "gestrip.db"))
}

// comandoDopoBrowser è il livello HTTP sugli scenari di dir, con il suo nome di container e il suo esito.
func comandoDopoBrowser(n nomi, bin, dir, dev, inv, dati string) ([]string, error) {
	cmds, err := comandiEseguiCon(n, bin, dir, dev, inv, dati, false)
	if err != nil {
		return nil, err
	}
	c := slices.Clone(cmds[1])
	for i, a := range c {
		switch a {
		case n.base + "-banco":
			c[i] = n.base + "-dopo"
		case "/banco/esito/esito.json":
			c[i] = "/banco/esito/" + esitoDopoBrowser
		}
	}
	return c, nil
}

// aspettoDopoIlBrowser, se il livello browser ha lo scenario dei colori, toglie i colori dalle due app e fa girare gli
// scenari di dirDopo; un errore rende rosso l'esito (verde false, dopo_browser con il motivo, colori-barra rosso).
func aspettoDopoIlBrowser(n nomi, o opzioniEsegui, dirDopo string) error {
	if _, err := os.Stat(filepath.Join(o.scenBrowser, scenarioBrowserAspetto+".json")); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := os.Stat(dirDopo); errors.Is(err, os.ErrNotExist) {
		// Scenari da una cartella diversa dal solito (-scenari): niente controllo dopo la pulizia, ma le chiavi si tolgono.
		fmt.Println("aspetto: cartella", dirDopo, "assente, controllo della barra dopo il browser saltato")
		return togliAspetto(n)
	}
	err := togliAspetto(n)
	if err == nil {
		var dati string
		if dati, err = datiIstanza(n); err == nil {
			var c []string
			if c, err = comandoDopoBrowser(n, o.bin, dirDopo, o.dev, o.inv, dati); err == nil {
				err = dockerFa(c...)
			}
		}
	}
	esito := filepath.Join(n.dir, "esito", "esito.json")
	e, errEsito := leggiEsito(esito)
	if errEsito != nil {
		return errors.Join(err, errEsito)
	}
	if err != nil {
		e["verde"] = false
		e["dopo_browser"] = "rosso: " + err.Error()
		if s, ok := e["scenari"].(map[string]any); ok {
			s[scenarioBrowserAspetto] = false
		}
		return errors.Join(fmt.Errorf("dopo il browser: %w", err), scriviEsito(esito, e))
	}
	e["dopo_browser"] = "verde"
	return scriviEsito(esito, e)
}
