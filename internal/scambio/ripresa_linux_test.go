//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

const (
	idInterrotta  = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	idDaDisfare   = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	idDiUnAltro   = "cccccccccccccccccccccccccccccccc"
	adessoDiProva = "2026-12-28T21:00:00Z"
)

func oraDiProva(t *testing.T) time.Time {
	t.Helper()
	x, err := time.Parse(time.RFC3339, adessoDiProva)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func scriviFile(t *testing.T, p, c string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
		t.Fatal(err)
	}
}

// passiVeri sono i passi che scrivono i comandi (cmd/gestrip: passiAggiornamento, passiTornaIndietro).
func passiVeri(operazione string) []string {
	if operazione == giornale.OperazioneTornaIndietro {
		return []string{"backup a caldo verificato", giornale.PassoRitorno}
	}
	return []string{"backup a caldo verificato", giornale.PassoAvvio}
}

// interrompi scrive il giornale di un'operazione rimasta senza esito al passo dato (0: nessun passo).
func (p *prova) interrompi(t *testing.T, operazione, da, a, id string, passo int) {
	t.Helper()
	l, err := giornale.Prendi(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraDiProva(t)), operazione, da, a, id, passiVeri(operazione))
	if err == nil && passo > 0 {
		err = op.Passo(passo)
	}
	if err := errors.Join(err, l.Rilascia()); err != nil {
		t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	if err := la.Rilascia(); err != nil {
		t.Fatal(err)
	}
}

func (p *prova) segnaStato(t *testing.T, sc aggiorna.Scambio) {
	t.Helper()
	sc.Quando = oraDiProva(t)
	if err := aggiorna.RegistraScambio(p.a.fileStato, sc); err != nil {
		t.Fatal(err)
	}
}

// interrotta prepara un quadro buono: aggiornamento da 1.0.0 a 1.3.0, oppure torna-indietro da 1.0.0 a 0.9.0.
func interrotta(t *testing.T, torna bool) *prova {
	t.Helper()
	p := nuovaProva(t)
	p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(p.a.cartellaDati, id) }
	if torna {
		p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idDaDisfare, Da: "0.9.0", A: "1.0.0"})
		scriviFile(t, filepath.Join(p.a.cartellaDati, CartellaCopie, idDaDisfare, NomeDatabase), contenutoDiPrima)
		p.interrompi(t, giornale.OperazioneTornaIndietro, "1.0.0", "0.9.0", idInterrotta, 2)
		return p
	}
	p.interrompi(t, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0", idInterrotta, 2)
	return p
}

func (p *prova) chiedi(t *testing.T, r Richiesta) (string, error) {
	t.Helper()
	b, err := CodificaRichiesta(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.a.cartellaRichiesta, NomeRichiesta), b, 0o600); err != nil {
		t.Fatal(err)
	}
	p.chiamate = nil
	return p.a.esegui(context.Background())
}

func ripresaDi(id string) Richiesta { return Richiesta{Tipo: TipoRiprendi, Id: id} }

func (p *prova) ultimo(t *testing.T) aggiorna.Scambio {
	t.Helper()
	s, _, err := aggiorna.LeggiStato(p.a.fileStato)
	if err != nil {
		t.Fatal(err)
	}
	return s.UltimoScambio
}

// foto è il contenuto di una cartella: percorso → contenuto, collegamento o «cartella».
func foto(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		switch {
		case d.IsDir():
			m[rel] = "cartella"
		case d.Type()&fs.ModeSymlink != 0:
			m[rel], err = os.Readlink(p)
		default:
			var b []byte
			b, err = os.ReadFile(p)
			m[rel] = string(b)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func uguali(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

// inventario: OPS-22
func TestRipresaQuadroBuono(t *testing.T) {
	for _, c := range []struct {
		nome        string
		torna       bool
		riferimento string
		prepara     func(t *testing.T, p *prova)
	}{
		{nome: "aggiornamento"},
		{nome: "torna-indietro", torna: true, riferimento: idDaDisfare},
		{nome: "fallito già scritto, giornale no", prepara: func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "1.0.0", A: "1.3.0"})
		}},
		{nome: "fallito prima di leggere current", prepara: func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, A: "1.3.0"})
		}},
		{nome: "torna-indietro, fallito già scritto", torna: true, riferimento: idDaDisfare, prepara: func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "1.0.0", A: "0.9.0", Riferimento: idDaDisfare})
		}},
		{nome: "torna-indietro, secondo tentativo", torna: true, riferimento: idDaDisfare, prepara: func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idDiUnAltro, Da: "1.0.0", A: "0.9.0", Riferimento: idDaDisfare})
		}},
		{nome: "torna-indietro, media già collegati", torna: true, riferimento: idDaDisfare, prepara: func(t *testing.T, p *prova) {
			scriviFile(t, filepath.Join(p.a.cartellaDati, CartellaMessiDaParte, "20261228-210000-"+idInterrotta, CartellaMedia, "x"), "x")
		}},
		{nome: "torna-indietro, dati in movimento ma niente spostato", torna: true, riferimento: idDaDisfare, prepara: preparaMovimento},
		{nome: "cambio in corso, current mai cambiato", prepara: func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoCambioInCorso, Id: idInterrotta, Da: "1.0.0", A: "1.3.0"})
		}},
		{nome: "copia del database a metà", prepara: func(t *testing.T, p *prova) {
			scriviFile(t, filepath.Join(p.a.cartellaDati, CartellaCopie, idInterrotta, NomeDatabase), "metà")
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := interrotta(t, c.torna)
			if c.prepara != nil {
				c.prepara(t, p)
			}
			prima := foto(t, p.a.cartellaDati)
			esito, err := p.chiedi(t, ripresaDi(idInterrotta))
			if err != nil || esito != aggiorna.EsitoFallitoPrima {
				t.Fatalf("esito %q, %v", esito, err)
			}
			u := p.ultimo(t)
			a := "1.3.0"
			if c.torna {
				a = "0.9.0"
			}
			if u.Esito != aggiorna.EsitoFallitoPrima || u.Id != idInterrotta || u.Da != "1.0.0" || u.A != a ||
				u.Riferimento != c.riferimento || u.DatiNuovi != "" {
				t.Errorf("stato scritto: %+v", u)
			}
			if !uguali(prima, foto(t, p.a.cartellaDati)) {
				t.Error("la cartella dei dati è cambiata")
			}
			if got := strings.Join(p.chiamate, " "); got != "esito avvia" {
				t.Errorf("passi: %s", got)
			}
			if _, err := os.Lstat(filepath.Join(p.a.cartellaRichiesta, NomeRichiesta)); !errors.Is(err, fs.ErrNotExist) {
				t.Error("la richiesta è rimasta")
			}
		})
	}
}

// movimento è lo stato di un torna-indietro fermato fra «dati-in-movimento» e la prima rinomina (slice 274).
func movimento(p *prova) aggiorna.Scambio {
	return aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: idInterrotta, Da: "1.0.0", A: "0.9.0", Riferimento: idDaDisfare,
		DatiNuovi: filepath.Join(p.a.cartellaDati, CartellaMessiDaParte, "20261228-210000-"+idInterrotta)}
}

func preparaMovimento(t *testing.T, p *prova) {
	t.Helper()
	s := movimento(p)
	scriviFile(t, filepath.Join(s.DatiNuovi, CartellaMedia, "x"), "x")
	p.segnaStato(t, s)
}

// inventario: OPS-22
// Ogni condizione tolta da sola è un rifiuto, e non cambia niente né nei dati né nello stato né in current.
func TestRipresaQuadroNonBuono(t *testing.T) {
	dati := func(p *prova, x ...string) string { return filepath.Join(append([]string{p.a.cartellaDati}, x...)...) }
	togli := func(t *testing.T, p string) {
		if err := os.RemoveAll(p); err != nil {
			t.Fatal(err)
		}
	}
	corrente := func(t *testing.T, p *prova, v string) {
		if err := os.MkdirAll(filepath.Join(p.a.radice, "releases", v), 0o755); err != nil {
			t.Fatal(err)
		}
		togli(t, filepath.Join(p.a.radice, "current"))
		if err := os.Symlink("releases/"+v, filepath.Join(p.a.radice, "current")); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		nome   string
		torna  bool
		guasta func(t *testing.T, p *prova)
	}{
		{"current sulla nuova (U5)", false, func(t *testing.T, p *prova) { corrente(t, p, "1.3.0") }},
		{"current che manca", false, func(t *testing.T, p *prova) { togli(t, filepath.Join(p.a.radice, "current")) }},
		{"database da parte, a metà (U6)", false, func(t *testing.T, p *prova) {
			scriviFile(t, dati(p, NomeDatabase+".dopo-"+idInterrotta+"-20261228T210000Z-wal"), "x")
		}},
		{"database che manca", false, func(t *testing.T, p *prova) { togli(t, dati(p, NomeDatabase)) }},
		{"database che è un collegamento", false, func(t *testing.T, p *prova) {
			togli(t, dati(p, NomeDatabase))
			if err := os.Symlink("altrove", dati(p, NomeDatabase)); err != nil {
				t.Fatal(err)
			}
		}},
		{"ritorno in corso (U8)", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRitornoInCorso, Id: idInterrotta, Da: "1.0.0", A: "1.3.0"})
		}},
		// L'aiutante lo scrive solo con current durevole sulla nuova: con la partenza non dovrebbe esistere (D-285).
		{"prova in corso con current sulla partenza", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoProvaInCorso, Id: idInterrotta, Da: "1.0.0", A: "1.3.0"})
		}},
		{"cambio in corso da un'altra partenza", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoCambioInCorso, Id: idInterrotta, A: "1.3.0"})
		}},
		{"cambio in corso verso un'altra versione", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoCambioInCorso, Id: idInterrotta, Da: "1.0.0", A: "1.4.0"})
		}},
		{"cambio in corso con un riferimento", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoCambioInCorso, Id: idInterrotta, Da: "1.0.0", A: "1.3.0", Riferimento: idDaDisfare})
		}},
		{"cambio in corso in un torna-indietro", true, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoCambioInCorso, Id: idInterrotta, Da: "1.0.0", A: "0.9.0", Riferimento: idDaDisfare})
		}},
		{"fallito con dati da parte", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "1.0.0", A: "1.3.0", DatiNuovi: "/x/y"})
		}},
		{"segno della prova di altre versioni", false, func(t *testing.T, p *prova) {
			if err := p.a.scriviSegno(NomeProva, segnoProva{Id: idInterrotta, Da: "0.9.0", A: "1.0.0", Accensione: "x", Quando: p.a.adesso()}); err != nil {
				t.Fatal(err)
			}
		}},
		{"versione corrente incerta", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "1.0.0", A: "1.3.0",
				Messaggio: aggiorna.InizioCurrentIncerto + "x"})
		}},
		{"fallito con un altro arrivo", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "1.0.0", A: "1.4.0"})
		}},
		{"fallito con un'altra partenza", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idInterrotta, Da: "0.9.0", A: "1.3.0"})
		}},
		{"stato illeggibile", false, func(t *testing.T, p *prova) { scriviFile(t, p.a.fileStato, "{") }},
		{"giornale illeggibile", false, func(t *testing.T, p *prova) { scriviFile(t, dati(p, giornale.NomeGiornale), "{") }},
		{"giornale di un'altra operazione", false, func(t *testing.T, p *prova) {
			togli(t, dati(p, giornale.NomeGiornale))
			p.interrompi(t, giornale.OperazioneAggiornamento, "1.0.0", "1.3.0", idDiUnAltro, 2)
		}},
		{"operazione sconosciuta", false, func(t *testing.T, p *prova) {
			togli(t, dati(p, giornale.NomeGiornale))
			p.interrompi(t, "ripristino", "1.0.0", "1.3.0", idInterrotta, 2)
		}},
		{"lucchetto che manca", false, func(t *testing.T, p *prova) { togli(t, dati(p, giornale.NomeLucchettoAggiornamento)) }},
		{"già provato in questa accensione", false, func(t *testing.T, p *prova) {
			if err := p.a.segnaTentativo(idInterrotta); err != nil {
				t.Fatal(err)
			}
		}},
		{"accensione illeggibile", false, func(t *testing.T, p *prova) {
			p.a.accensione = func() (string, error) { return "", errFinto }
		}},
		{"torna: database da parte, a metà (T2)", true, func(t *testing.T, p *prova) {
			scriviFile(t, dati(p, CartellaMessiDaParte, "20261228-210000-"+idInterrotta, NomeDatabase+"-wal"), "x")
		}},
		{"torna: copia già spostata (T3)", true, func(t *testing.T, p *prova) { togli(t, dati(p, CartellaCopie, idDaDisfare, NomeDatabase)) }},
		{"torna: current sulla versione di prima (T4)", true, func(t *testing.T, p *prova) { corrente(t, p, "0.9.0") }},
		{"torna: rientro in corso (T5)", true, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRientroInCorso, Id: idInterrotta, Da: "1.0.0", A: "0.9.0", DatiNuovi: "/x/y", Riferimento: idDaDisfare})
		}},
		{"aggiornamento con i dati in movimento, niente spostato", false, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: idInterrotta, Da: "1.0.0", A: "1.3.0",
				DatiNuovi: dati(p, NomeDatabase+".dopo-"+idInterrotta+"-20261228T210000Z")})
		}},
		{"aggiornamento con lo stato di un torna-indietro in movimento", false, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.A = "1.3.0"
			p.segnaStato(t, s)
		}},
		{"movimento: un altro id", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.Id = idDiUnAltro
			p.segnaStato(t, s)
		}},
		{"movimento: un'altra partenza", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.Da = "1.1.0"
			p.segnaStato(t, s)
		}},
		{"movimento: partenza che manca", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.Da = ""
			p.segnaStato(t, s)
		}},
		{"movimento: un altro arrivo", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.A = "0.8.0"
			p.segnaStato(t, s)
		}},
		{"movimento: senza riferimento", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.Riferimento = ""
			p.segnaStato(t, s)
			p.motivo = "l'esito già scritto non dice quale aggiornamento si stava disfacendo"
		}},
		// mettiDaParteIMedia crea sempre la cartella media, prima dello stato (TestMovimentoMediaSempre).
		{"movimento: senza media", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			togli(t, filepath.Join(movimento(p).DatiNuovi, CartellaMedia))
		}},
		{"movimento: media è un file", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			m := filepath.Join(movimento(p).DatiNuovi, CartellaMedia)
			togli(t, m)
			scriviFile(t, m, "x")
		}},
		{"movimento: media è un collegamento", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			m := filepath.Join(movimento(p).DatiNuovi, CartellaMedia)
			togli(t, m)
			if err := os.Symlink(t.TempDir(), m); err != nil {
				t.Fatal(err)
			}
		}},
		{"movimento: media scrivibile da altri", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			if err := os.Chmod(filepath.Join(movimento(p).DatiNuovi, CartellaMedia), 0o777); err != nil {
				t.Fatal(err)
			}
		}},
		{"movimento: cartella di un altro id", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.DatiNuovi = dati(p, CartellaMessiDaParte, "20261228-210000-"+idDiUnAltro)
			scriviFile(t, filepath.Join(s.DatiNuovi, CartellaMedia, "x"), "x")
			p.segnaStato(t, s)
		}},
		{"movimento: cartella fuori da messi-da-parte", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			s := movimento(p)
			s.DatiNuovi = dati(p, "20261228-210000-"+idInterrotta)
			scriviFile(t, filepath.Join(s.DatiNuovi, CartellaMedia, "x"), "x")
			p.segnaStato(t, s)
		}},
		{"movimento: la cartella non c'è", true, func(t *testing.T, p *prova) {
			scriviFile(t, dati(p, CartellaMessiDaParte, "20261228-210000-"+idDiUnAltro, CartellaMedia, "x"), "x")
			p.segnaStato(t, movimento(p))
		}},
		{"movimento: la cartella è un file", true, func(t *testing.T, p *prova) {
			scriviFile(t, movimento(p).DatiNuovi, "x")
			p.segnaStato(t, movimento(p))
		}},
		{"movimento: un vicino già spostato", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			scriviFile(t, filepath.Join(movimento(p).DatiNuovi, NomeDatabase+"-wal"), "x")
		}},
		{"movimento: rientro a metà, prima-provata", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			if err := os.Mkdir(filepath.Join(movimento(p).DatiNuovi, CartellaPrimaProvata), 0o700); err != nil {
				t.Fatal(err)
			}
		}},
		{"movimento: database che manca", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			togli(t, dati(p, NomeDatabase))
		}},
		{"movimento: copia già spostata", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			togli(t, dati(p, CartellaCopie, idDaDisfare, NomeDatabase))
		}},
		{"movimento: current sulla versione di prima", true, func(t *testing.T, p *prova) {
			preparaMovimento(t, p)
			corrente(t, p, "0.9.0")
		}},
		{"torna: riferimento sconosciuto", true, func(t *testing.T, p *prova) {
			p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idDaDisfare, Da: "0.8.0", A: "1.0.0"})
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := interrotta(t, c.torna)
			c.guasta(t, p)
			primaDati, primaRadice := foto(t, p.a.cartellaDati), foto(t, p.a.radice)
			primaStato, _ := os.ReadFile(p.a.fileStato)
			esito, err := p.chiedi(t, ripresaDi(idInterrotta))
			if err == nil || esito != "" {
				t.Fatalf("accettato: %q, %v", esito, err)
			}
			if !strings.Contains(err.Error(), p.motivo) {
				t.Errorf("motivo %v, voluto %q", err, p.motivo)
			}
			dopoStato, _ := os.ReadFile(p.a.fileStato)
			if !uguali(primaDati, foto(t, p.a.cartellaDati)) || !uguali(primaRadice, foto(t, p.a.radice)) || string(primaStato) != string(dopoStato) {
				t.Error("un rifiuto ha cambiato qualcosa")
			}
			if len(p.chiamate) != 0 {
				t.Errorf("passi: %v", p.chiamate)
			}
			if _, err := os.Lstat(filepath.Join(p.a.cartellaRichiesta, NomeRichiesta)); !errors.Is(err, fs.ErrNotExist) {
				t.Error("la richiesta è rimasta: la unit path rilancerebbe l'aiutante")
			}
		})
	}
}

// Il «dati-in-movimento» di un'altra operazione non si copre con l'esito della ripresa, finché non è stata risolta a mano: il
// giornale lo scrive l'utente del servizio e può parlare di un'operazione nuova che non doveva cominciare (slice 274).
func TestRipresaConUnAltraInMovimento(t *testing.T) {
	for _, torna := range []bool{false, true} {
		for _, risolta := range []bool{false, true} {
			t.Run(fmt.Sprintf("torna=%v, risolta=%v", torna, risolta), func(t *testing.T) {
				p := interrotta(t, torna)
				if risolta {
					if err := os.Remove(filepath.Join(p.a.cartellaDati, giornale.NomeGiornale)); err != nil {
						t.Fatal(err)
					}
					g := nuovoGiornaleDi(t, p.a.cartellaDati)
					g.interrotta(idFermo)
					g.risolvi()
					a, operazione := "1.3.0", giornale.OperazioneAggiornamento
					if torna {
						a, operazione = "0.9.0", giornale.OperazioneTornaIndietro
					}
					p.interrompi(t, operazione, "1.0.0", a, idInterrotta, 2)
				}
				if err := aggiorna.RegistraScambio(p.a.fileStato, fermo(false)); err != nil {
					t.Fatal(err)
				}
				stato := p.byteDelloStato(t)
				esito, err := p.chiedi(t, ripresaDi(idInterrotta))
				if risolta && !torna {
					if err != nil || esito != aggiorna.EsitoFallitoPrima || p.ultimo(t).Id != idInterrotta {
						t.Fatalf("%q %v %+v", esito, err, p.ultimo(t))
					}
					return
				}
				if esito != "" || string(stato) != string(p.byteDelloStato(t)) || len(p.chiamate) != 0 {
					t.Errorf("esito %q, chiamate %v, stato %+v", esito, p.chiamate, p.ultimo(t))
				}
				if risolta { // il torna-indietro si ferma lo stesso: lo stato non parla dell'aggiornamento da disfare
					if err == nil || !strings.Contains(err.Error(), "non dice quale aggiornamento si stava disfacendo") {
						t.Errorf("%v", err)
					}
					return
				}
				controllaRifiuto(t, err, nil)
			})
		}
	}
}

// Il lucchetto è tenuto mentre si scrive l'esito e libero quando il servizio parte.
func TestRipresaLucchetto(t *testing.T) {
	p := interrotta(t, false)
	registra := p.a.registra
	var durante, dopo bool
	p.a.registra = func(f string, s aggiorna.Scambio) error {
		durante = giornale.AggiornamentoInCorso(p.a.cartellaDati)
		return registra(f, s)
	}
	p.a.servizio = servizioChe{servizioFinto{p}, func() { dopo = giornale.AggiornamentoInCorso(p.a.cartellaDati) }}
	if _, err := p.chiedi(t, ripresaDi(idInterrotta)); err != nil {
		t.Fatal(err)
	}
	if !durante || dopo {
		t.Errorf("lucchetto durante l'esito %v, all'avvio %v", durante, dopo)
	}
	// Tenuto da un altro: rifiuto.
	p = interrotta(t, false)
	l, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	if e, err := p.chiedi(t, ripresaDi(idInterrotta)); err == nil || e != "" || len(p.chiamate) != 0 {
		t.Errorf("con il lucchetto tenuto: %q %v %v", e, err, p.chiamate)
	}
	if err := l.Rilascia(); err != nil {
		t.Fatal(err)
	}
}

type servizioChe struct {
	servizioFinto
	avvio func()
}

func (s servizioChe) Avvia(ctx context.Context) error { s.avvio(); return s.servizioFinto.Avvia(ctx) }

// La versione copiata ma mai usata si toglie, altrimenti lo stesso aggiornamento sarebbe rifiutato; una che era già stata
// la più alta installata resta.
func TestRipresaVersioneMaiUsata(t *testing.T) {
	for _, usata := range []bool{false, true} {
		p := interrotta(t, false)
		nuova := filepath.Join(p.a.radice, "releases", "1.3.0")
		if err := os.Mkdir(nuova, 0o755); err != nil {
			t.Fatal(err)
		}
		p.copiata(t)
		if usata {
			if err := aggiorna.AggiornaMassimo(p.a.fileStato, "1.3.0"); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := p.chiedi(t, ripresaDi(idInterrotta)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(nuova); (err == nil) != usata {
			t.Errorf("usata %v: %v", usata, err)
		}
	}
}

// copiata segna la versione 1.3.0 come copiata dall'operazione interrotta (la cartella può esserci già).
func (p *prova) copiata(t *testing.T) {
	t.Helper()
	if err := p.a.scriviSegno(nomeInstallazione, installazione{Id: idInterrotta, Versione: "1.3.0"}); err != nil {
		t.Fatal(err)
	}
}

// Il giornale lo può scrivere l'utente del servizio: senza il segno dell'aiutante per quell'operazione e quella versione, root
// non toglie niente. Il segno non si scrive per una versione che c'era già.
func TestRipresaVersioneSenzaIlSegno(t *testing.T) {
	for _, segno := range []*installazione{nil, {Id: idDiUnAltro, Versione: "1.3.0"}, {Id: idInterrotta, Versione: "1.2.0"}} {
		p := interrotta(t, false)
		nuova := filepath.Join(p.a.radice, "releases", "1.3.0")
		if err := os.Mkdir(nuova, 0o755); err != nil {
			t.Fatal(err)
		}
		if segno != nil {
			if err := p.a.scriviSegno(nomeInstallazione, *segno); err != nil {
				t.Fatal(err)
			}
		}
		if err := p.a.segnaInstallazione(idInterrotta, "1.3.0"); err != nil {
			t.Fatal(err)
		}
		if _, err := p.chiedi(t, ripresaDi(idInterrotta)); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(nuova); err != nil {
			t.Errorf("%+v: tolta: %v", segno, err)
		}
	}
}

// Un blackout in ogni passo della ripresa: alla nuova accensione si riprova e finisce bene, con i dati identici.
func TestRipresaInterrotta(t *testing.T) {
	for _, torna := range []bool{false, true} {
		for _, passo := range []string{"togli", "esito", "avvia"} {
			if torna && passo == "togli" {
				continue
			}
			p := interrotta(t, torna)
			if !torna {
				if err := os.Mkdir(filepath.Join(p.a.radice, "releases", "1.3.0"), 0o755); err != nil {
					t.Fatal(err)
				}
				p.copiata(t)
			}
			prima := foto(t, p.a.cartellaDati)
			p.panico = passo
			func() {
				defer func() {
					if _, ok := recover().(blackout); !ok {
						t.Fatalf("%s: niente blackout", passo)
					}
				}()
				_, _ = p.chiedi(t, ripresaDi(idInterrotta))
			}()
			p.panico = ""
			p.a.accensione = func() (string, error) { return "accensione-2", nil }
			if _, err := p.chiedi(t, ripresaDi(idInterrotta)); err != nil {
				t.Errorf("torna %v, %s: %v", torna, passo, err)
			}
			if u := p.ultimo(t); u.Id != idInterrotta || u.Esito != aggiorna.EsitoFallitoPrima {
				t.Errorf("torna %v, %s: %+v", torna, passo, u)
			}
			if !uguali(prima, foto(t, p.a.cartellaDati)) {
				t.Errorf("torna %v, %s: dati cambiati", torna, passo)
			}
			if p.chiamate[len(p.chiamate)-1] != "avvia" {
				t.Errorf("torna %v, %s: servizio non avviato: %v", torna, passo, p.chiamate)
			}
		}
	}
}

// Con l'esito finale già scritto l'aiutante avvia soltanto: chiude serve.
func TestRipresaGiàChiusa(t *testing.T) {
	p := interrotta(t, false)
	p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idInterrotta, Da: "1.0.0", A: "1.3.0"})
	if e, err := p.chiedi(t, ripresaDi(idInterrotta)); err != nil || e != "" || strings.Join(p.chiamate, " ") != "avvia" {
		t.Errorf("%q %v %v", e, err, p.chiamate)
	}
	if u := p.ultimo(t); u.Esito != aggiorna.EsitoRiuscito {
		t.Errorf("esito riscritto: %+v", u)
	}
}

// Una richiesta di scambio rimasta da un comando morto non si esegue: si chiude l'operazione (voce 56).
func TestRichiestaDiUnComandoMorto(t *testing.T) {
	p := interrotta(t, false)
	e, err := p.chiedi(t, Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente})
	if err != nil || e != aggiorna.EsitoFallitoPrima || strings.Join(p.chiamate, " ") != "esito avvia" {
		t.Errorf("aggiornamento: %q %v %v", e, err, p.chiamate)
	}
	p = interrotta(t, true)
	e, err = p.chiedi(t, Richiesta{Tipo: TipoTornaIndietro, Id: idInterrotta, Versione: "0.9.0", Riferimento: idDaDisfare})
	if err != nil || e != aggiorna.EsitoFallitoPrima || strings.Join(p.chiamate, " ") != "esito avvia" {
		t.Errorf("torna-indietro: %q %v %v", e, err, p.chiamate)
	}
	if u := p.ultimo(t); u.Riferimento != idDaDisfare {
		t.Errorf("riferimento perso: %+v", u)
	}
}

// Il comando smette di aspettare durante verifica e copia: il servizio non si ferma.
func TestComandoCheSmetteDiAspettare(t *testing.T) {
	for _, c := range []struct {
		nome string
		err  error
	}{{"non aspetta più", nil}, {"non si sa", errFinto}} {
		p := nuovaProva(t)
		volte := 0
		p.a.comandoAspetta = func(string) (bool, error) {
			volte++
			if volte == 1 {
				return true, nil
			}
			return false, c.err
		}
		e, err := p.chiedi(t, Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente})
		if err == nil || e != aggiorna.EsitoFallito || strings.Contains(strings.Join(p.chiamate, " "), "ferma") {
			t.Errorf("%s: %q %v %v", c.nome, e, err, p.chiamate)
		}
	}
	// Se non si sa già all'inizio, si rifiuta con un esito: il comando può essere vivo e aspettarlo.
	p := nuovaProva(t)
	p.a.comandoAspetta = func(string) (bool, error) { return false, errFinto }
	e, err := p.chiedi(t, Richiesta{Id: idInterrotta, Versione: "1.3.0", Sorgente: p.sorgente})
	if err == nil || e != aggiorna.EsitoFallito || strings.Join(p.chiamate, " ") != "esito" {
		t.Errorf("all'inizio: %q %v %v", e, err, p.chiamate)
	}
}

func TestComandoAspettaVero(t *testing.T) {
	p := interrotta(t, false)
	dati := p.a.cartellaDati
	prova := func(nome, id string, voluto bool) {
		t.Helper()
		if c, err := comandoAspettaVero(dati, id); err != nil || c != voluto {
			t.Errorf("%s: %v %v", nome, c, err)
		}
	}
	prova("nessuno", idInterrotta, false)
	lg, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	prova("solo il giornale", idInterrotta, false)
	la, err := giornale.PrendiAggiornamento(dati)
	if err != nil {
		t.Fatal(err)
	}
	prova("il comando", idInterrotta, true)
	prova("un altro id", idDiUnAltro, false)
	if err := errors.Join(la.Rilascia(), lg.Rilascia(), os.Remove(filepath.Join(dati, giornale.NomeLucchettoAggiornamento))); err != nil {
		t.Fatal(err)
	}
	prova("file che manca", idInterrotta, false)
	if _, err := os.Lstat(filepath.Join(dati, giornale.NomeLucchettoAggiornamento)); !errors.Is(err, fs.ErrNotExist) {
		t.Error("il controllo ha creato il lucchetto")
	}
	if err := os.Symlink("x", filepath.Join(dati, giornale.NomeLucchettoAggiornamento)); err != nil {
		t.Fatal(err)
	}
	if _, err := comandoAspettaVero(dati, idInterrotta); err == nil {
		t.Error("un collegamento deve essere un errore")
	}
}

// Senza il segno durevole non si copia niente: dopo un blackout la versione resterebbe lì e l'aggiornamento sarebbe rifiutato.
func TestSegnoDellInstallazioneNonDurevole(t *testing.T) {
	p := nuovaProva(t)
	p.richiedi(t, "1.3.0")
	vera := fsyncDellaCartella
	t.Cleanup(func() { fsyncDellaCartella = vera })
	fsyncDellaCartella = func(string) error { return errFinto }
	if e, err := p.a.esegui(context.Background()); e != aggiorna.EsitoFallito || err == nil ||
		strings.Contains(strings.Join(p.chiamate, " "), "copia") {
		t.Errorf("%q %v %v", e, err, p.chiamate)
	}
}

// Current visto ma non durevole: niente esito, e la versione copiata resta.
func TestRipresaCurrentNonDurevole(t *testing.T) {
	p := interrotta(t, false)
	if err := os.Mkdir(filepath.Join(p.a.radice, "releases", "1.3.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	p.copiata(t)
	vera := fsyncDellaCartella
	t.Cleanup(func() { fsyncDellaCartella = vera })
	fsyncDellaCartella = func(d string) error {
		if d == p.a.radice {
			return errFinto
		}
		return vera(d)
	}
	if e, err := p.chiedi(t, ripresaDi(idInterrotta)); e != "" || !errors.Is(err, errFinto) || len(p.chiamate) != 0 {
		t.Errorf("%q %v %v", e, err, p.chiamate)
	}
}

// Un lucchetto tenuto per un istante (una prova di serve) non consuma il tentativo dell'accensione.
func TestRipresaLucchettoPerUnIstante(t *testing.T) {
	p := interrotta(t, false)
	l, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	p.a.comandoAspetta = nil // la richiesta «riprendi» non lo chiede
	time.AfterFunc(250*time.Millisecond, func() { _ = l.Rilascia() })
	if e, err := p.chiedi(t, ripresaDi(idInterrotta)); e != aggiorna.EsitoFallitoPrima || err != nil {
		t.Errorf("%q %v", e, err)
	}
}

func TestTentativo(t *testing.T) {
	p := nuovaProva(t)
	file := filepath.Join(p.a.cartellaStato, NomeRipresa)
	guarda := func(id, acc string, voluto bool) {
		t.Helper()
		if già, err := GiàTentata(file, id, acc); err != nil || già != voluto {
			t.Errorf("%s %s: %v %v", id[:1], acc, già, err)
		}
	}
	guarda(idInterrotta, "accensione-1", false)
	if err := p.a.segnaTentativo(idInterrotta); err != nil {
		t.Fatal(err)
	}
	guarda(idInterrotta, "accensione-1", true)
	guarda(idInterrotta, "accensione-2", false)
	guarda(idDiUnAltro, "accensione-1", false)
	if fi, err := os.Stat(file); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("permessi: %v %v", fi, err)
	}
	var m map[string]string
	b, _ := os.ReadFile(file)
	if json.Unmarshal(b, &m) != nil || len(m) != 2 {
		t.Errorf("contenuto: %s", b)
	}
	scriviFile(t, file, "{rovinato")
	guarda(idInterrotta, "accensione-1", false)
	if a, err := Accensione(); err != nil || len(a) != 36 {
		t.Errorf("accensione vera: %q %v", a, err)
	}
}

func TestRichiestaDiRipresa(t *testing.T) {
	b, err := CodificaRichiesta(ripresaDi(idInterrotta))
	if err != nil {
		t.Fatal(err)
	}
	if r, err := DecodificaRichiesta(b); err != nil || r != ripresaDi(idInterrotta) {
		t.Errorf("%+v %v", r, err)
	}
	for _, s := range []string{
		`{"formato":1,"tipo":"riprendi","id":"` + idInterrotta + `","versione":"1.0.0"}`,
		`{"formato":1,"tipo":"riprendi","id":"` + idInterrotta + `","sorgente":"/x"}`,
		`{"formato":1,"tipo":"riprendi","id":"` + idInterrotta + `","riferimento":"` + idDaDisfare + `"}`,
		`{"formato":1,"tipo":"riprendi","id":"` + idInterrotta + `","sorgente":null}`,
		`{"formato":1,"tipo":"riprendi","id":"corto"}`,
		`{"formato":1,"tipo":"torna-indietro","id":"` + idInterrotta + `","riferimento":"` + idDaDisfare + `"}`,
		`{"formato":1,"id":"` + idInterrotta + `","sorgente":"/x"}`,
	} {
		if _, err := DecodificaRichiesta([]byte(s)); !errors.Is(err, ErrRichiestaIlleggibile) {
			t.Errorf("accettata: %s", s)
		}
	}
	if _, err := CodificaRichiesta(Richiesta{Tipo: TipoRiprendi, Id: idInterrotta, Versione: "1.0.0"}); err == nil {
		t.Error("codificata con la versione")
	}
}

// Lo stato che non si legge per un istante non fa scrivere «fallito» sopra un «rientrato» (voce 56).
func TestStatoCheNonSiLegge(t *testing.T) {
	p := nuovaProva(t)
	p.segnaStato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRientrato, Id: idDiUnAltro, Da: "1.0.0", A: "0.9.0", DatiNuovi: "/x/y", Riferimento: idDaDisfare})
	buono, err := os.ReadFile(p.a.fileStato)
	if err != nil {
		t.Fatal(err)
	}
	scriviFile(t, p.a.fileStato, "{")
	go func() {
		time.Sleep(50 * time.Millisecond)
		_ = os.WriteFile(p.a.fileStato+".n", buono, 0o600)
		_ = os.Rename(p.a.fileStato+".n", p.a.fileStato)
	}()
	e, err := p.chiedi(t, Richiesta{Tipo: TipoTornaIndietro, Id: idInterrotta, Versione: "0.9.0", Riferimento: idDaDisfare})
	if err == nil || e != "" || p.ultimo(t).Esito != aggiorna.EsitoRientrato {
		t.Errorf("%q %v %+v", e, err, p.ultimo(t))
	}
	scriviFile(t, p.a.fileStato, "{")
	if e, err := p.chiedi(t, Richiesta{Tipo: TipoTornaIndietro, Id: idInterrotta, Versione: "0.9.0", Riferimento: idDaDisfare}); err == nil || e != "" || len(p.chiamate) != 0 {
		t.Errorf("illeggibile sempre: %q %v %v", e, err, p.chiamate)
	}
}
