package scambio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// La richiesta ricomparsa dopo un blackout (slice 255, D-249): con l'id dell'ultimo scambio registrato non si esegue e
// lo stato non si riscrive, qualunque sia l'esito e qualunque ramo di esegui avrebbe scritto «fallito».

const motivoRipetuta = "richiesta già eseguita, non la ripeto"

// tipoRipetuta è uno dei due tipi di richiesta, con la richiesta già scritta.
type tipoRipetuta struct {
	nome, da, a, riferimento string
	prepara                  func(*testing.T) *prova
}

var tipiRipetuta = []tipoRipetuta{
	{"aggiornamento", "1.0.0", "1.3.0", "", func(t *testing.T) *prova {
		p := nuovaProva(t)
		p.richiedi(t, "1.3.0")
		return p
	}},
	{"torna-indietro", "1.3.0", "1.0.0", idRiferimento, func(t *testing.T) *prova { return nuovaProvaTorna(t).prova }},
}

// registraEsito scrive lo stato come l'avrebbe lasciato il giro della richiesta con l'id dato.
func (c tipoRipetuta) registraEsito(t *testing.T, p *prova, id, esito string) {
	t.Helper()
	s := aggiorna.Scambio{Esito: esito, Id: id, Da: c.da, A: c.a, Riferimento: c.riferimento, Messaggio: "di prima",
		Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC)}
	switch esito {
	case aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato, aggiorna.EsitoRientroInCorso, aggiorna.EsitoRientrato,
		aggiorna.EsitoDatiInMovimento:
		s.DatiNuovi = "/var/lib/gestrip/messi-da-parte/x"
	}
	if err := aggiorna.RegistraScambio(p.a.fileStato, s); err != nil {
		t.Fatal(err)
	}
}

// guastiRipetuta sono i rami di esegui dopo la lettura della richiesta: i tre che scrivono «fallito» e quello buono.
var guastiRipetuta = []struct {
	nome, causa string // causa: quello che l'errore deve dire del guasto
	rompi       func(*testing.T, *prova)
	fsync       error
}{
	{"tutto a posto", "", func(*testing.T, *prova) {}, nil},
	{"pulizia fallita", ".current.tmp-", func(t *testing.T, p *prova) { p.rompiLaPulizia(t) }, nil},
	{"current illeggibile", "", func(t *testing.T, p *prova) { p.rompiCurrent(t) }, nil},
	{"fsync fallito", "guasto finto", func(*testing.T, *prova) {}, errFinto},
	{"pulizia e fsync falliti", ".current.tmp-", func(t *testing.T, p *prova) { p.rompiLaPulizia(t) }, errFinto},
}

func TestRichiestaRipetutaNonSiEsegue(t *testing.T) {
	esiti := []string{aggiorna.EsitoRiuscito, aggiorna.EsitoFallito, aggiorna.EsitoFallitoPrima,
		aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato, aggiorna.EsitoRientroInCorso, aggiorna.EsitoRientrato,
		aggiorna.EsitoDatiInMovimento}
	for _, c := range tipiRipetuta {
		for _, e := range esiti {
			for _, g := range guastiRipetuta {
				t.Run(c.nome+"/"+e+"/"+g.nome, func(t *testing.T) {
					p := c.prepara(t)
					c.registraEsito(t, p, idDiProva, e)
					versioni := p.versioniInstallate(t)
					g.rompi(t, p)
					current, err := os.Readlink(p.a.radice + "/" + aggiorna.NomeCorrente)
					if err != nil {
						t.Fatal(err)
					}
					prima := p.byteDelloStato(t)
					p.fsyncDellaRichiesta(t, g.fsync)

					esito, err := p.a.esegui(context.Background())
					if esito != "" || err == nil {
						t.Fatalf("atteso nessun esito con errore, avuto %q %v", esito, err)
					}
					for _, voluto := range []string{motivoRipetuta, idDiProva, "«" + e + "»", "versione d'arrivo " + c.a, g.causa} {
						if !strings.Contains(err.Error(), voluto) {
							t.Errorf("errore senza %q: %v", voluto, err)
						}
					}
					if errors.Is(err, errFinto) != (g.fsync != nil) {
						t.Errorf("errore dell'fsync: %v", err)
					}
					// Solo l'fsync della richiesta: niente verifica, servizio, copia, scambio o esito.
					p.chiamateUguali(t, fsyncRichiesta)
					p.richiestaTolta(t)
					p.databaseIntatto(t)
					if dopo := p.byteDelloStato(t); !bytes.Equal(prima, dopo) {
						t.Errorf("stato riscritto:\nprima %s\ndopo  %s", prima, dopo)
					}
					if ora, err := os.Readlink(p.a.radice + "/" + aggiorna.NomeCorrente); err != nil || ora != current {
						t.Errorf("current %q %v, prima %q", ora, err, current)
					}
					if ora := p.versioniInstallate(t); !slices.Equal(ora, versioni) {
						t.Errorf("versioni %v, prima %v", ora, versioni)
					}
					// Il giro dopo non trova niente: la unit path non ha di che riscattare.
					// Resta solo la pulizia, se è ancora rotta.
					puliziaRotta := g.causa == ".current.tmp-"
					if esito, err := p.a.esegui(context.Background()); esito != "" || (err != nil) != puliziaRotta ||
						(err != nil && (!strings.Contains(err.Error(), g.causa) || strings.Contains(err.Error(), motivoRipetuta))) {
						t.Errorf("giro dopo: %q %v", esito, err)
					}
				})
			}
		}
	}
}

// Con un altro id, o senza un ultimo scambio da confrontare, si va avanti come prima.
func TestRichiestaNonRipetutaSiEsegue(t *testing.T) {
	riuscito := map[string]string{"aggiornamento": aggiorna.EsitoRiuscito, "torna-indietro": aggiorna.EsitoRitornato}
	for _, c := range tipiRipetuta {
		t.Run(c.nome+"/id diverso", func(t *testing.T) {
			p := c.prepara(t)
			// Per il torna-indietro un «fallito» pulito dello stesso riferimento si può riprovare. L'id differisce solo
			// nell'ultima cifra.
			c.registraEsito(t, p, idDiProva[:31]+"0", aggiorna.EsitoFallito)
			if esito, err := p.a.esegui(context.Background()); esito != riuscito[c.nome] || err != nil {
				t.Fatalf("%q %v", esito, err)
			}
			if s, _ := p.stato(t); s.UltimoScambio.Id != idDiProva || p.corrente(t) != c.a {
				t.Fatalf("stato %+v, current %s", s.UltimoScambio, p.corrente(t))
			}
		})
		t.Run(c.nome+"/stato illeggibile", func(t *testing.T) {
			p := c.prepara(t)
			// L'id c'è, ma il file non si legge: non basta per dire che è già stata eseguita.
			rotto := []byte(`{"ultimo_scambio":{"id":"` + idDiProva + `"}}`)
			if err := os.WriteFile(p.a.fileStato, rotto, 0o644); err != nil {
				t.Fatal(err)
			}
			_, err := p.a.esegui(context.Background())
			if err == nil || strings.Contains(err.Error(), motivoRipetuta) ||
				// Il torna-indietro senza stato non scrive niente: potrebbe coprire un «rientrato» (slice 269).
				slices.Contains(p.chiamate, "esito") != (c.riferimento == "") ||
				!strings.Contains(err.Error(), "file di stato dell'aggiornamento illeggibile") {
				t.Fatalf("%v %v", err, p.chiamate)
			}
			// L'aggiornamento va avanti fino a installare la versione; il torna-indietro senza stato si rifiuta.
			if c.riferimento == "" && !slices.Equal(p.chiamate[:min(2, len(p.chiamate))], []string{"verifica", "copia"}) {
				t.Fatalf("aggiornamento rifiutato prima di cominciare: %v", p.chiamate)
			}
		})
	}
	t.Run("aggiornamento/stato assente", func(t *testing.T) {
		p := tipiRipetuta[0].prepara(t)
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", esito, err)
		}
	})
	t.Run("torna-indietro/stato assente", func(t *testing.T) {
		p := tipiRipetuta[1].prepara(t)
		if err := os.Remove(p.a.fileStato); err != nil {
			t.Fatal(err)
		}
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, "non è l'ultimo registrato")
	})
	// Il massimo c'è già, ma nessuno scambio è mai stato registrato (id vuoto nello stato).
	t.Run("aggiornamento/stato senza scambi", func(t *testing.T) {
		p := tipiRipetuta[0].prepara(t)
		if err := aggiorna.AggiornaMassimo(p.a.fileStato, "1.0.0"); err != nil {
			t.Fatal(err)
		}
		if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRiuscito || err != nil {
			t.Fatalf("%q %v", esito, err)
		}
	})
}

// Un id vuoto non combacia mai con uno stato senza id, né assente né senza scambi; e una richiesta con l'id vuoto è
// già rifiutata quando si legge.
func TestIdVuotoNonCombacia(t *testing.T) {
	p := nuovaProva(t)
	if err := p.a.giàEseguita(Richiesta{}); err != nil {
		t.Fatalf("stato assente: %v", err)
	}
	if err := aggiorna.AggiornaMassimo(p.a.fileStato, "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if err := p.a.giàEseguita(Richiesta{}); err != nil {
		t.Fatalf("stato senza scambi: %v", err)
	}
	prima := p.byteDelloStato(t)
	p.scriviRichiesta(t, []byte(`{"formato":1,"id":"","versione":"1.3.0","sorgente":"/a"}`))
	if esito, err := p.a.esegui(context.Background()); esito != "" || !errors.Is(err, ErrRichiestaIlleggibile) {
		t.Fatalf("%q %v", esito, err)
	}
	p.richiestaTolta(t)
	if !bytes.Equal(prima, p.byteDelloStato(t)) {
		t.Fatal("stato riscritto")
	}
}

// Dal vivo: il primo giro cade sull'fsync, la stessa richiesta ricompare e il secondo giro non la esegue.
func TestRichiestaRicompareDopoIlFallito(t *testing.T) {
	for _, c := range tipiRipetuta {
		t.Run(c.nome, func(t *testing.T) {
			p := c.prepara(t)
			richiesta, err := os.ReadFile(p.fileRichiesta())
			if err != nil {
				t.Fatal(err)
			}
			p.fsyncDellaRichiesta(t, errFinto)
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "la cancellazione non è resa durevole")
			prima := p.byteDelloStato(t)
			p.scriviRichiesta(t, richiesta)
			p.fsyncDellaRichiesta(t, nil)
			p.chiamate = nil
			esito, err = p.a.esegui(context.Background())
			if esito != "" || err == nil || !strings.Contains(err.Error(), motivoRipetuta) {
				t.Fatalf("%q %v", esito, err)
			}
			var stderr bytes.Buffer
			if u := uscita(esito, err, &stderr); u != 1 || !strings.Contains(stderr.String(), motivoRipetuta) {
				t.Fatalf("uscita %d, giornale %q", u, stderr.String())
			}
			p.chiamateUguali(t, fsyncRichiesta)
			p.richiestaTolta(t)
			if !bytes.Equal(prima, p.byteDelloStato(t)) {
				t.Fatal("stato riscritto")
			}
		})
	}
}

// Il caso peggiore (revisione della 254): cadono insieme la pulizia e l'fsync, il «fallito» del torna-indietro porta il
// riferimento (si può riprovare), la stessa richiesta ricompare e stavolta la pulizia riesce. Senza il confronto degli id
// il database di prima tornerebbe al suo posto a operazione già chiusa. Con un id nuovo la riprova vera invece va.
func TestTornaIndietroRicompareDopoPuliziaEFsync(t *testing.T) {
	p := nuovaProvaTorna(t)
	richiesta, err := os.ReadFile(p.fileRichiesta())
	if err != nil {
		t.Fatal(err)
	}
	ripara := p.rompiLaPulizia(t)
	p.fsyncDellaRichiesta(t, errFinto)
	esito, err := p.a.esegui(context.Background())
	p.fallitoCon(t, esito, err, motivoPulizia)
	if s, _ := p.stato(t); s.UltimoScambio.Riferimento != idRiferimento {
		t.Fatalf("«fallito» senza riferimento: %+v", s.UltimoScambio)
	}
	prima := p.byteDelloStato(t)

	ripara()
	p.fsyncDellaRichiesta(t, nil)
	p.scriviRichiesta(t, richiesta)
	p.chiamate = nil
	esito, err = p.a.esegui(context.Background())
	if esito != "" || err == nil || !strings.Contains(err.Error(), motivoRipetuta) {
		t.Fatalf("%q %v", esito, err)
	}
	p.chiamateUguali(t, fsyncRichiesta)
	p.richiestaTolta(t)
	p.nienteToccato(t)
	p.nienteMessoDaParte(t)
	if !bytes.Equal(prima, p.byteDelloStato(t)) {
		t.Fatal("stato riscritto")
	}

	p.idNuovo(t)
	p.richiediTorna(t, "1.0.0", idRiferimento)
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("riprova con un id nuovo: %q %v", esito, err)
	}
}
