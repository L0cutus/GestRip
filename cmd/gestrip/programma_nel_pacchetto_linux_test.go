package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/sidecar"
)

// Il programma dell'estrazione nel pacchetto (slice 266, D-262): gestrip aggiorna rifiuta, prima di toccare qualunque cosa, un
// pacchetto che lascerebbe GestRip senza. In ogni altro caso il pacchetto passa.

const fraseProgrammaDifettoso = "il pacchetto 1.5.0 è difettoso: il programma che legge i dettati manca o non si può avviare. " +
	"Chiedi un pacchetto nuovo a chi ti aiuta con GestRip"

// conPacchetto mette al posto del pacchetto della prova una 1.5.0 firmata con bin/gestrip e i file dati (percorso → eseguibile).
func (p *provaAggiorna) conPacchetto(t *testing.T, file map[string]bool) {
	t.Helper()
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	must(t, err)
	must(t, os.RemoveAll(p.pacchetto))
	m := pacchetto.Manifest{Formato: pacchetto.FormatoManifest, Versione: "1.5.0", Canale: "stabile", Creato: "2026-12-30T10:00:00Z"}
	metti := func(nome string, eseguibile bool) {
		dove, b := filepath.Join(p.pacchetto, nome), []byte("finto "+nome)
		must(t, os.MkdirAll(filepath.Dir(dove), 0o755))
		must(t, os.WriteFile(dove, b, 0o644))
		s := sha256.Sum256(b)
		m.File = append(m.File, pacchetto.VoceFile{Percorso: nome, Dimensione: int64(len(b)), SHA256: hex.EncodeToString(s[:]), Eseguibile: eseguibile})
	}
	metti("bin/gestrip", true)
	for nome, eseguibile := range file {
		metti(nome, eseguibile)
	}
	b, err := json.Marshal(m)
	must(t, err)
	r := minisign.NewReader(bytes.NewReader(b))
	_, err = io.Copy(io.Discard, r)
	must(t, err)
	must(t, os.WriteFile(filepath.Join(p.pacchetto, pacchetto.NomeManifest), b, 0o644))
	must(t, os.WriteFile(filepath.Join(p.pacchetto, pacchetto.NomeFirma), r.SignWithComments(priv, "gestrip 1.5.0 stabile", "firma di prova"), 0o644))
	p.a.verifica = func(c, corrente string) (pacchetto.Risultato, error) {
		return pacchetto.Verifica(c, []minisign.PublicKey{pub}, corrente)
	}
}

// conEstrazione aggiunge al file dell'apparecchio l'estrazione con quel programma, e dà a chi lo legge il catalogo di prova.
func (p *provaAggiorna) conEstrazione(t *testing.T, programma string) {
	t.Helper()
	testo, cat, _, _ := ricettaConProgramma(t, programma)
	p.aggiungiConfig(t, testo)
	p.a.regole = apparecchio.Regole{Catalogo: cat, Effimere: &effimereDiProva}
}

func (p *provaAggiorna) aggiungiConfig(t *testing.T, testo string) {
	t.Helper()
	b, err := os.ReadFile(p.config)
	must(t, err)
	must(t, os.WriteFile(p.config, append(b, testo...), 0o600))
}

// installato mette nella versione di adesso, la 1.4.0, un programma eseguibile.
func (p *provaAggiorna) installato(t *testing.T, relativo string) {
	t.Helper()
	f := filepath.Join(p.radice, aggiorna.CartellaReleases, "1.4.0", relativo)
	must(t, os.MkdirAll(filepath.Dir(f), 0o755))
	must(t, os.WriteFile(f, []byte("#!/bin/sh\n"), 0o755))
}

// nienteToccato fotografa quello che un rifiuto non deve cambiare; la funzione che dà lo ricontrolla.
func (p *provaAggiorna) nienteToccato(t *testing.T) func() {
	t.Helper()
	p.a.controllaChiavetta = func(string, string) error { p.eventi = append(p.eventi, "chiavetta"); return nil }
	voci := vociDi(t, p.dati)
	prima, err := os.ReadFile(p.db)
	must(t, err)
	return func() {
		t.Helper()
		if len(p.eventi) != 0 {
			t.Errorf("eventi %v: niente chiavetta, backup o attesa", p.eventi)
		}
		if v := vociDi(t, p.dati); v != voci {
			t.Errorf("cartella dei dati cambiata: %s, prima %s", v, voci)
		}
		if v := vociDi(t, p.cartella); v != "" {
			t.Errorf("nella cartella della richiesta: %s", v)
		}
		if let := giornale.Leggi(p.dati); let.Stato != giornale.Nessuna {
			t.Errorf("giornale %v", let.Stato)
		}
		if c, err := aggiorna.Corrente(p.radice); err != nil || c.String() != "1.4.0" {
			t.Errorf("current %v %v", c, err)
		}
		if dopo, err := os.ReadFile(p.db); err != nil || !bytes.Equal(dopo, prima) {
			t.Errorf("database cambiato (%v)", err)
		}
		if _, err := os.Lstat(p.fileStato); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("file di stato: %v", err)
		}
	}
}

func TestAggiornaRifiutaSenzaIlProgrammaDellEstrazione(t *testing.T) {
	for _, c := range []struct {
		nome, relativo string
		file           map[string]bool
	}{
		{"non eseguibile", "/llama-server", map[string]bool{"llama-server": false}},
		{"assente", "/llama-server", nil},
		{"con due barre", "//ai//llama-server", map[string]bool{"ai/llama-server": false}},
		{"con un punto", "/./llama-server", nil},
		{"in un altro posto", "/ai/llama-server", map[string]bool{"llama-server": true}},
		{"maiuscole diverse", "/llama-server", map[string]bool{"Llama-Server": true}},
	} {
		for nome, presente := range map[string]bool{"adesso c'è": true, "adesso manca": false} {
			t.Run(c.nome+", "+nome, func(t *testing.T) {
				p := nuovaProvaAggiorna(t)
				p.conPacchetto(t, c.file)
				p.conEstrazione(t, p.radice+"/current"+c.relativo)
				if presente {
					p.installato(t, c.relativo)
				}
				controlla := p.nienteToccato(t)
				out, err := p.esegui()
				var r *pacchetto.Rifiuto
				if !errors.As(err, &r) || r.Messaggio != fraseProgrammaDifettoso || codiceAggiorna(err) != uscitaNienteCambiato || out != "" {
					t.Fatalf("%v\n%s", err, out)
				}
				if m := messaggioAggiorna(err); m != "pacchetto rifiutato: "+fraseProgrammaDifettoso+". Non ho toccato niente" {
					t.Errorf("in console: %s", m)
				}
				controlla()
			})
		}
	}
}

// Un pacchetto buono non si rifiuta mai: ognuno di questi arriva alla richiesta e in fondo.
func TestAggiornaNonRifiutaPerIlProgrammaDellEstrazione(t *testing.T) {
	sotto := func(relativo string) func(*testing.T, *provaAggiorna) {
		return func(t *testing.T, p *provaAggiorna) { p.conEstrazione(t, p.radice+relativo) }
	}
	trascrizione := func(t *testing.T, p *provaAggiorna) {
		p.aggiungiConfig(t, "sidecar_trascrizione = "+p.radice+"/current/stt {porta}\nsidecar_trascrizione_porta = 27302\n")
	}
	for nome, c := range map[string]struct {
		file    map[string]bool
		prepara func(*testing.T, *provaAggiorna)
	}{
		"nessuna estrazione":               {nil, func(*testing.T, *provaAggiorna) {}},
		"nessuna estrazione, file senza x": {map[string]bool{"llama-server": false}, func(*testing.T, *provaAggiorna) {}},
		"programma altrove": {nil, func(t *testing.T, p *provaAggiorna) {
			p.conEstrazione(t, filepath.Join(t.TempDir(), "current", "llama-server"))
		}},
		"falso prefisso":       {nil, sotto("/current-vecchia/llama-server")},
		"in releases":          {nil, sotto("/releases/1.4.0/llama-server")},
		"due punti":            {nil, sotto("/current/../current/llama-server")},
		"due punti in fondo":   {nil, sotto("/current/ai/../llama-server")},
		"solo la trascrizione": {nil, trascrizione},
		"trascrizione sotto current, estrazione altrove": {nil, func(t *testing.T, p *provaAggiorna) {
			trascrizione(t, p)
			p.conEstrazione(t, filepath.Join(t.TempDir(), "llama-server"))
		}},
		"nel pacchetto":                   {map[string]bool{"llama-server": true}, sotto("/current/llama-server")},
		"nel pacchetto, in sottocartella": {map[string]bool{"ai/bin/llama-server": true, "ai/bin/libggml.so": false}, sotto("/current/ai/bin/llama-server")},
		"nel pacchetto, con due barre":    {map[string]bool{"ai/llama-server": true}, sotto("//current//ai/./llama-server")},
		"nel pacchetto, con maiuscole":    {map[string]bool{"AI/Llama-Server": true}, sotto("/current/AI/Llama-Server")},
	} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			p.conPacchetto(t, c.file)
			c.prepara(t, p)
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				if r := p.leggiRichiesta(t); r.Versione != "1.5.0" || r.Sorgente != p.pacchetto {
					t.Errorf("richiesta %+v", r)
				}
				p.scambia(t, "1.5.0")
				registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
			}
			out, err := p.esegui()
			if err != nil || !p.aiutanteFatto || !slices.Contains(p.eventi, "backup /mnt/chiavetta-inventata") {
				t.Fatalf("%v, eventi %v\n%s", err, p.eventi, out)
			}
		})
	}
}

// I percorsi che il file dell'apparecchio non lascerebbe arrivare fin qui.
func TestProgrammaNelPacchettoBordi(t *testing.T) {
	r := pacchetto.Risultato{Manifest: pacchetto.Manifest{File: []pacchetto.VoceFile{{Percorso: "bin/gestrip", Eseguibile: true}}}}
	for programma, rifiuta := range map[string]bool{
		"/opt/gestrip/current":                 false,
		"/opt/gestrip/current/":                false,
		"/opt/gestrip/current/..":              false,
		"current/llama-server":                 false,
		"":                                     false,
		"/altro/opt/gestrip/current/x":         false,
		"/opt/gestrip/current/..llama-server":  true, // un nome che comincia con due punti non è un «..»
		"/opt/gestrip/current/bin":             true,
		"/opt/gestrip/current/bin/gestrip":     false,
		"/opt/./gestrip//current/llama-server": true,
	} {
		conf := apparecchio.Configurazione{Sidecar: []sidecar.Comando{
			{Nome: "trascrizione", Programma: "/opt/gestrip/current/manca"}, {Nome: apparecchio.SidecarEstrazione, Programma: programma}}}
		if err := programmaNelPacchetto(conf, "/opt/gestrip/", r); (err != nil) != rifiuta {
			t.Errorf("%q: %v", programma, err)
		}
	}
}

// Di notte la prenotazione decade invece di riprovare ogni notte, e il motivo dice perché, una volta sola.
func TestNotteDecadeSenzaIlProgrammaDellEstrazione(t *testing.T) {
	p := nuovaProvaNotte(t)
	p.conPacchetto(t, map[string]bool{"llama-server": false})
	p.conEstrazione(t, p.radice+"/current/llama-server")
	pr, _ := p.leggiPrenotazione(t)
	var err error
	pr.SHA256, err = prenotazione.ImprontaManifest(p.pacchetto)
	must(t, err)
	must(t, prenotazione.Scrivi(p.file, pr))
	controlla := p.nienteToccato(t)
	out, err := p.notte()
	const motivo = "pacchetto rifiutato: " + fraseProgrammaDifettoso
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.HasSuffix(messaggioAggiorna(err), "è decaduta: "+motivo+". Non ho toccato niente") ||
		strings.Count(err.Error(), "Non ho toccato niente") != 1 {
		t.Fatalf("%v\n%s", err, out)
	}
	if pr, presente := p.leggiPrenotazione(t); !presente || pr.Attiva() || pr.Decaduta.Motivo != motivo {
		t.Errorf("prenotazione %+v %+v", pr, pr.Decaduta)
	}
	controlla()
}
