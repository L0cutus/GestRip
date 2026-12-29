package scambio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Il torna-indietro quando cade la pulizia delle temporanee o la lettura di current (slice 254, D-251): il «fallito»
// porta il riferimento se current si legge, e dopo «rientrato» o «rientro-in-corso» con lo stesso riferimento lo stato
// non si riscrive mai (D-225).

const (
	motivoPulizia = "pulizia delle temporanee non riuscita, niente installato"
	motivoCurrent = "current non leggibile, niente installato"
	erroreRidotto = "errore di sistema (dettagli nel giornale di systemd)"
)

// rompiLaPulizia mette nella radice una temporanea di Scambia che non si toglie (una cartella piena) e dà come levarla.
func (p *prova) rompiLaPulizia(t *testing.T) (ripara func()) {
	t.Helper()
	tmp := filepath.Join(p.a.radice, ".current.tmp-0123456789abcdef")
	if err := os.MkdirAll(filepath.Join(tmp, "dentro"), 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.RemoveAll(tmp); err != nil {
			t.Fatal(err)
		}
	}
}

// rompiCurrent fa puntare current fuori da releases: non si legge più come versione.
func (p *prova) rompiCurrent(t *testing.T) {
	t.Helper()
	cur := filepath.Join(p.a.radice, aggiorna.NomeCorrente)
	if err := errors.Join(os.Remove(cur), os.Symlink("altrove/1.0.0", cur)); err != nil {
		t.Fatal(err)
	}
}

// statoDiPrima scrive l'ultimo esito dell'aiutante di un torna-indietro da 1.3.0 a 1.0.0 con il riferimento dato.
func (p *prova) statoDiPrima(t *testing.T, esito, riferimento, datiNuovi string) {
	t.Helper()
	if err := aggiorna.RegistraScambio(p.a.fileStato, aggiorna.Scambio{Esito: esito, Id: strings.Repeat("1", 32),
		Da: "1.3.0", A: "1.0.0", Quando: time.Date(2026, 12, 19, 1, 0, 0, 0, time.UTC), Messaggio: "x",
		Riferimento: riferimento, DatiNuovi: datiNuovi}); err != nil {
		t.Fatal(err)
	}
}

// byteDelloStato dà il file di stato com'è sul disco.
func (p *prova) byteDelloStato(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(p.a.fileStato)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// testoDelRientro: un rientro interrotto non si racconta come finito.
var testoDelRientro = map[string]string{
	aggiorna.EsitoRientrato:      "è già tornato alla versione attuale",
	aggiorna.EsitoRientroInCorso: "si è fermato mentre rimetteva la versione attuale («rientro-in-corso»): non si sa quale database è al suo posto",
}

func TestTornaIndietroPuliziaOCurrentRotti(t *testing.T) {
	const datiDiPrima = "/var/lib/gestrip/messi-da-parte/x"
	guasti := []struct {
		nome, motivo     string
		pulizia, current bool // che cosa si rompe
		messaggio        string
	}{
		{"pulizia", motivoPulizia, true, false, motivoPulizia + ": " + erroreRidotto},
		{"pulizia e current", motivoPulizia, true, true, motivoPulizia + ": " + erroreRidotto},
		{"current", motivoCurrent, false, true, motivoCurrent + ": " + erroreRidotto},
	}
	stati := []struct {
		nome        string
		prepara     func(*testing.T, *provaTorna)
		confermato  bool // il riferimento si può confermare (se current si legge)
		nonScrivere bool
	}{
		{"stato vuoto", func(t *testing.T, p *provaTorna) {
			if err := os.Remove(p.a.fileStato); err != nil {
				t.Fatal(err)
			}
		}, false, false},
		{"riuscito", func(*testing.T, *provaTorna) {}, true, false},
		{"fallito che si può riprovare", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoFallito, idRiferimento, "")
		}, true, false},
		{"fallito-prima che si può riprovare", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoFallitoPrima, idRiferimento, "")
		}, true, false},
		// Conta current, non la versione di questo binario.
		{"riuscito con il programma diverso da current", func(_ *testing.T, p *provaTorna) {
			p.a.programma = "1.2.0"
		}, true, false},
		{"fallito con dati messi da parte", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoFallito, idRiferimento, datiDiPrima)
		}, false, false},
		{"rientrato", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoRientrato, idRiferimento, datiDiPrima)
		}, false, true},
		{"rientro-in-corso", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoRientroInCorso, idRiferimento, datiDiPrima)
		}, false, true},
		{"rientrato di un altro riferimento", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoRientrato, strings.Repeat("2", 32), datiDiPrima)
		}, false, false},
		{"rientro-in-corso di un altro riferimento", func(t *testing.T, p *provaTorna) {
			p.statoDiPrima(t, aggiorna.EsitoRientroInCorso, strings.Repeat("2", 32), datiDiPrima)
		}, false, false},
	}
	for _, g := range guasti {
		for _, s := range stati {
			for _, fsync := range []error{nil, errFinto} {
				nome := g.nome + "/" + s.nome
				if fsync != nil {
					nome += "/anche l'fsync"
				}
				t.Run(nome, func(t *testing.T) {
					p := nuovaProvaTorna(t)
					s.prepara(t, p)
					if g.pulizia {
						p.rompiLaPulizia(t)
					}
					if g.current {
						p.rompiCurrent(t)
					}
					var prima []byte
					if s.nonScrivere {
						prima = p.byteDelloStato(t)
					}
					p.fsyncDellaRichiesta(t, fsync)
					esito, err := p.a.esegui(context.Background())
					p.richiestaTolta(t)
					p.databaseIntatto(t)
					p.nienteMessoDaParte(t)
					if fsync != nil && !errors.Is(err, errFinto) && !strings.Contains(err.Error(), errFinto.Error()) {
						t.Errorf("errore senza l'fsync: %v", err)
					}
					// Il giornale di systemd dice tutti e due i guasti.
					if g.current && (err == nil || !strings.Contains(err.Error(), "punta fuori da")) {
						t.Errorf("errore senza la causa di current: %v", err)
					}
					if g.pulizia && (err == nil || !strings.Contains(err.Error(), ".current.tmp-")) {
						t.Errorf("errore senza la causa della pulizia: %v", err)
					}
					if s.nonScrivere {
						if esito != "" || err == nil || !strings.Contains(err.Error(), g.motivo) ||
							!strings.Contains(err.Error(), "stato non scritto") ||
							!strings.Contains(err.Error(), testoDelRientro[s.nome]) {
							t.Fatalf("%q %v", esito, err)
						}
						p.chiamateUguali(t, fsyncRichiesta)
						if dopo := p.byteDelloStato(t); !bytes.Equal(prima, dopo) {
							t.Fatalf("stato riscritto:\nprima %s\ndopo  %s", prima, dopo)
						}
						return
					}
					p.fallitoCon(t, esito, err, g.motivo)
					p.chiamateUguali(t, fsyncRichiesta, "esito")
					voluto := aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idDiProva, A: "1.0.0",
						Quando: p.a.adesso(), Messaggio: g.messaggio}
					if !g.current {
						voluto.Da = "1.3.0"
						if s.confermato {
							voluto.Riferimento = idRiferimento
						}
					}
					if st, _ := p.stato(t); st.UltimoScambio != voluto {
						t.Fatalf("esito %+v\natteso %+v", st.UltimoScambio, voluto)
					}
				})
			}
		}
	}
}

// Il «fallito» con il riferimento permette davvero di riprovare, con un id nuovo ogni volta: due pulizie cadute di fila, poi il giro riesce.
func TestTornaIndietroRiprovaDopoLaPulizia(t *testing.T) {
	p := nuovaProvaTorna(t)
	ripara := p.rompiLaPulizia(t)
	for i := range 2 {
		if i > 0 {
			p.idNuovo(t)
			p.richiediTorna(t, "1.0.0", idRiferimento)
		}
		esito, err := p.a.esegui(context.Background())
		p.fallitoCon(t, esito, err, motivoPulizia)
		p.nienteToccato(t)
	}
	ripara()
	p.idNuovo(t)
	p.richiediTorna(t, "1.0.0", idRiferimento)
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("riprova: %q %v", esito, err)
	}
	if p.corrente(t) != "1.0.0" || p.leggi(t, NomeDatabase) != contenutoDiPrima {
		t.Fatal("riprova senza effetto")
	}
}

// Senza current (assente, non illeggibile) vale la stessa regola: dopo un rientro non si scrive niente, altrimenti
// «fallito» senza riferimento con il motivo di sempre; con lo stato che non si legge non si scrive niente (slice 269).
func TestTornaIndietroSenzaCurrent(t *testing.T) {
	for _, pulizia := range []bool{false, true} {
		nome := "pulizia riuscita"
		if pulizia {
			nome = "pulizia caduta"
		}
		prepara := func(t *testing.T) *provaTorna {
			p := nuovaProvaTorna(t)
			if err := os.Remove(filepath.Join(p.a.radice, aggiorna.NomeCorrente)); err != nil {
				t.Fatal(err)
			}
			if pulizia {
				p.rompiLaPulizia(t)
			}
			return p
		}
		t.Run(nome+"/rientrato", func(t *testing.T) {
			p := prepara(t)
			p.statoDiPrima(t, aggiorna.EsitoRientrato, idRiferimento, "/var/lib/gestrip/messi-da-parte/x")
			prima := p.byteDelloStato(t)
			esito, err := p.a.esegui(context.Background())
			if esito != "" || err == nil || !strings.Contains(err.Error(), "stato non scritto") {
				t.Fatalf("%q %v", esito, err)
			}
			p.chiamateUguali(t)
			if !bytes.Equal(prima, p.byteDelloStato(t)) {
				t.Fatal("stato riscritto")
			}
		})
		t.Run(nome+"/riuscito", func(t *testing.T) {
			p := prepara(t)
			esito, err := p.a.esegui(context.Background())
			atteso := "nessuna versione corrente"
			if pulizia {
				atteso = motivoPulizia
			}
			p.fallitoCon(t, esito, err, atteso)
			if s, _ := p.stato(t); s.UltimoScambio.Riferimento != "" || s.UltimoScambio.Da != "" {
				t.Fatalf("esito %+v", s.UltimoScambio)
			}
		})
	}
	t.Run("stato illeggibile", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		if err := errors.Join(os.Remove(filepath.Join(p.a.radice, aggiorna.NomeCorrente)),
			os.WriteFile(p.a.fileStato, []byte("{"), 0o644)); err != nil {
			t.Fatal(err)
		}
		_, err := p.a.esegui(context.Background())
		if err == nil || !strings.Contains(err.Error(), "il file di stato dell'aiutante "+p.a.fileStato+" non si legge") {
			t.Fatalf("errore %v", err)
		}
	})
}

// L'aggiornamento normale non cambia: con la pulizia caduta «fallito» senza guardare current (né Da né il suo
// errore), anche dopo un rientro; con current illeggibile come prima.
func TestAggiornamentoConLaPuliziaCadutaComePrima(t *testing.T) {
	for _, c := range []struct {
		nome             string
		pulizia, current bool
		motivo           string
	}{
		{"pulizia", true, false, motivoPulizia},
		{"pulizia e current", true, true, motivoPulizia},
		{"current", false, true, motivoCurrent},
	} {
		for _, dopo := range []string{"", "/dopo un rientrato", "/dopo un rientrato senza riferimento"} {
			nome := c.nome + dopo
			t.Run(nome, func(t *testing.T) {
				p := nuovaProva(t)
				p.richiedi(t, "1.3.0")
				switch dopo {
				case "/dopo un rientrato":
					p.statoDiPrima(t, aggiorna.EsitoRientrato, idRiferimento, "/var/lib/gestrip/messi-da-parte/x")
				case "/dopo un rientrato senza riferimento": // l'aiutante non lo scrive mai, ma lo stato si legge
					p.statoDiPrima(t, aggiorna.EsitoRientrato, "", "/var/lib/gestrip/messi-da-parte/x")
				}
				if c.pulizia {
					p.rompiLaPulizia(t)
				}
				if c.current {
					p.rompiCurrent(t)
				}
				esito, err := p.a.esegui(context.Background())
				p.fallitoCon(t, esito, err, c.motivo)
				p.chiamateUguali(t, "esito")
				p.richiestaTolta(t)
				if c.pulizia && strings.Contains(err.Error(), "punta fuori da") {
					t.Fatalf("current letta: %v", err)
				}
				voluto := aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idDiProva, A: "1.3.0", Quando: p.a.adesso(),
					Messaggio: c.motivo + ": " + erroreRidotto}
				if s, _ := p.stato(t); s.UltimoScambio != voluto {
					t.Fatalf("esito %+v\natteso %+v", s.UltimoScambio, voluto)
				}
			})
		}
	}
}
