package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func rigaLogo(json string) string { return "GR_LOGO:" + json + "\n" }

const esitoLogoBuono = `{"esito":"ok","modalita":"centrato_sfondo","immagini":[{"tipo":"icon_192","mime":"image/png","byte":900},{"tipo":"icon_512","mime":"image/png","byte":4000},{"tipo":"logo","mime":"image/jpeg","byte":3000}]}`

// inventario: ADM-05
// Il passo del logo gira come le foto delle buste: immagine dello standalone, senza rete, con le protezioni e i
// dati dell'istanza, più il solo PNG inventato in sola lettura; banco giu toglie il suo container.
func TestComandoLogo(t *testing.T) {
	n, _ := istanzaDiProva(t)
	p := catenaPer(n)
	c := comandoLogo(n, "img:1", []string{"--env", "DATABASE_PATH=/data/gestrip.db"}, p)
	s := strings.Join(c, " ")
	if valoreDopo(c, "--name") != n.base+"-"+passoLogo || valoreDopo(c, "--network") != "none" || indice(c, "--rm") < 0 {
		t.Errorf("nome, rete o --rm: %s", s)
	}
	if !strings.Contains(s, strings.Join(protezioniStandalone(n), " ")) || !strings.Contains(s, "--env DATABASE_PATH=/data/gestrip.db") {
		t.Errorf("protezioni o ambiente: %s", s)
	}
	montaggi := 0
	for _, a := range c {
		if strings.HasPrefix(a, "type=bind,") {
			montaggi++
		}
	}
	if src, ro := montaggio(c, "/catena/logo.png"); montaggi != 4 || src != p.logo || !ro {
		t.Errorf("%d montaggi, logo da %q ro=%v: %s", montaggi, src, ro, s)
	}
	i := indice(c, "img:1")
	if i < 0 || len(c) != i+4 || c[i+1] != "bin/gestrip_standalone" || c[i+2] != "eval" || c[i+3] != logoStandalone {
		t.Fatalf("comando = %v", c)
	}
	found := false
	for _, x := range suffissiContainer() {
		found = found || x == "-"+passoLogo
	}
	if !found {
		t.Error("banco giu non toglie il container del logo")
	}
}

// inventario: ADM-05
// Lo script usa la funzione del caricamento del titolare (Branding.replace/3) con il file montato e le scelte
// predefinite; nessuna scrittura diretta nel database o nei media.
func TestScriptLogoComeIlCaricamento(t *testing.T) {
	for _, voluto := range []string{
		"GestripStandalone.LegacyImport.Release.quiet!()",
		`Branding.replace("/catena/logo.png", %{}, %{actor: email})`,
		`IO.puts("GR_LOGO:" <> Jason.encode!(risultato))`,
	} {
		if !strings.Contains(logoStandalone, voluto) {
			t.Errorf("manca %q", voluto)
		}
	}
	for _, vietato := range []string{"Repo.insert", "Repo.update", "Repo.query", "Repo.delete", "MediaStore.store", "Settings.put"} {
		if strings.Contains(logoStandalone, vietato) {
			t.Errorf("scrittura diretta %q", vietato)
		}
	}
}

// inventario: ADM-05
// La riga GR_LOGO si legge in modo stretto: una sola, riuscita, senza campi in più, la modalità predefinita e
// le tre immagini con i tipi giusti.
func TestLeggiEsitoLogo(t *testing.T) {
	if _, err := leggiEsitoLogo("avvio\n" + rigaLogo(esitoLogoBuono)); err != nil {
		t.Fatal(err)
	}
	cambia := func(vecchio, nuovo string) string {
		if !strings.Contains(esitoLogoBuono, vecchio) {
			t.Fatalf("%q non c'è", vecchio)
		}
		return rigaLogo(strings.Replace(esitoLogoBuono, vecchio, nuovo, 1))
	}
	for nome, out := range map[string]string{
		"nessuna riga":       "fatto\n",
		"due righe":          rigaLogo(esitoLogoBuono) + rigaLogo(esitoLogoBuono),
		"esito errore":       rigaLogo(`{"esito":"errore","motivo":"{:error, :invalid_image}"}`),
		"campo in più":       cambia(`"esito":"ok"`, `"esito":"ok","chiave":"x"`),
		"altra modalità":     cambia(`centrato_sfondo`, `crop`),
		"logo PNG":           cambia(`"logo","mime":"image/jpeg"`, `"logo","mime":"image/png"`),
		"icona mancante":     cambia(`{"tipo":"icon_512","mime":"image/png","byte":4000},`, ``),
		"immagine vuota":     cambia(`"byte":900`, `"byte":0`),
		"dati in coda":       strings.TrimSuffix(rigaLogo(esitoLogoBuono), "\n") + "{}\n",
		"immagini nel nulla": rigaLogo(`{"esito":"ok","modalita":"centrato_sfondo","immagini":[]}`),
	} {
		if _, err := leggiEsitoLogo(out); err == nil {
			t.Errorf("%s: accettato", nome)
		}
	}
}

// Il logo inventato è un PNG vero di 320×200 con la trasparenza, stabile da un giro all'altro.
func TestLogoSintetico(t *testing.T) {
	a, err := logoSintetico()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := logoSintetico()
	img, err := png.Decode(bytes.NewReader(a))
	if err != nil || !bytes.Equal(a, b) {
		t.Fatalf("logo: %v", err)
	}
	if img.Bounds() != image.Rect(0, 0, 320, 200) {
		t.Errorf("dimensioni %v", img.Bounds())
	}
	if _, _, _, alfa := img.At(0, 0).RGBA(); alfa != 0 {
		t.Errorf("angolo non trasparente: %d", alfa)
	}
	if r, g, _, alfa := img.At(110, 100).RGBA(); alfa != 0xffff || r>>8 != 184 || g>>8 != 150 {
		t.Errorf("centro del tondo: %d %d %d", r>>8, g>>8, alfa)
	}
}

// inventario: ADM-05, ADM-07
// Lo scenario HTTP della lettura (slice 170), senza accesso: il logo (anche con la versione nella query) e le due
// icone, con tipo, dimensioni, cache di 5 minuti, nessun cookie e nessun nosniff (fuori da :browser) uguali nelle due
// app. Con i dati il logo è quello della catena (320×200, JPEG); senza, le differenze sono le righe D-165 (il marchio
// di Phoenix nello standalone, l'icona di GestRip da 192 nel Go, con la sua impronta vera).
func TestScenarioBrandingLettura(t *testing.T) {
	ss, err := leggiScenari(filepath.Join("..", "..", "bench", "scenari"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(filepath.Join("..", "..", "bench", "deviazioni.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	devs, err := leggiDeviazioni(f)
	if err != nil {
		t.Fatal(err)
	}
	icona, err := os.ReadFile(filepath.Join("..", "..", "internal", "web", "statici", "icon-192.png"))
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(icona)
	var s *scenario
	for i := range ss {
		if ss[i].Nome == "branding-lettura" {
			s = &ss[i]
		}
	}
	if s == nil || len(s.Passi) != 4 || !slices.Equal(s.Inventario, []string{"ADM-05", "ADM-07"}) {
		t.Fatalf("scenario: %+v", s)
	}
	percorsi := []string{"/branding/logo.jpg", "/branding/logo.jpg?v=0123456789ab", "/branding/icon-192.png", "/branding/icon-512.png"}
	for i, p := range s.Passi {
		if p.Metodo != "GET" || p.Percorso != percorsi[i] || p.SoloGo != "" || p.Corpo != "" {
			t.Errorf("passo %d: %s %s", i, p.Metodo, p.Percorso)
		}
		for _, c := range []string{"codice", "impronta", "dimensioni", "intestazione:content-type", "intestazione:cache-control",
			"presenza:set-cookie", "presenza:x-content-type-options"} {
			if !slices.Contains(p.Confronta, c) {
				t.Errorf("passo %d non confronta %s", i, c)
			}
		}
		for _, dati := range []string{"", datiSinteticiImport} {
			a := attesePer(p, dati)
			if a["codice"] != "200" || a["intestazione:cache-control"] != "public, max-age=300, must-revalidate" ||
				a["presenza:set-cookie"] != "assente" {
				t.Errorf("passo %d con %q: %v", i, dati, a)
			}
			// nosniff: lo standalone non lo manda, il Go sì dalla slice 200 (coperturaD205).
			if _, c := a["presenza:x-content-type-options"]; c || p.AttesoGo["presenza:x-content-type-options"] != "presente" {
				t.Errorf("passo %d con %q: nosniff %v %v", i, dati, a, p.AttesoGo)
			}
			tipo, lato := "image/png; charset=utf-8", map[int]string{2: "192x192", 3: "512x512"}[i]
			if i < 2 {
				tipo, lato = "", ""
				if dati != "" {
					tipo, lato = "image/jpeg; charset=utf-8", "320x200"
				}
			}
			if a["intestazione:content-type"] != tipo || a["dimensioni"] != lato {
				t.Errorf("passo %d con %q: tipo %q dimensioni %q", i, dati, a["intestazione:content-type"], a["dimensioni"])
			}
		}
		righe := map[string]string{}
		for _, d := range devs {
			if d.Scenario == s.Nome && d.Passo == i {
				if d.ID != "D-165" {
					t.Errorf("passo %d: deviazione %s", i, d.ID)
				}
				righe[d.Campo] = d.Go
			}
		}
		atteso := map[string]string{}
		if i < 2 {
			atteso = map[string]string{"impronta": hex.EncodeToString(h[:]), "lunghezza": strconv.Itoa(len(icona)),
				"dimensioni": "192x192", "intestazione:content-type": "image/png; charset=utf-8"}
		}
		if !maps.Equal(righe, atteso) {
			t.Errorf("passo %d: righe D-165 %v, attese %v", i, righe, atteso)
		}
	}
}
