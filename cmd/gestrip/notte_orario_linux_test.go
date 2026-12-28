package main

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
)

// Slice 264 (D-260): una prenotazione parte dalla prima volta che a Roma sono le 23:00 dopo che è stata fatta.

// La stessa tabella della pagina («stasera», «domani sera»: internal/web, quandoParte), con l'istante di partenza; e il
// giorno di Roma della partenza è quello che la pagina dice.
func TestPartenzaPrenotata(t *testing.T) {
	b, err := os.ReadFile("../../internal/web/testdata/quando_parte.txt")
	if err != nil {
		t.Fatal(err)
	}
	giorni := map[string]int{"stasera": 0, "domani sera": 1}
	n := 0
	for r := range strings.Lines(string(b)) {
		if strings.HasPrefix(r, "#") {
			continue
		}
		c := strings.Split(strings.TrimSpace(r), " | ")
		fatta, err := time.Parse(time.RFC3339Nano, c[0])
		if err != nil || len(c) != 3 {
			t.Fatalf("%q %v", r, err)
		}
		n++
		p := partenzaPrenotata(fatta)
		if p.UTC().Format(time.RFC3339Nano) != c[2] {
			t.Errorf("%s: parte %v, attesa %s", c[0], p, c[2])
		}
		g, ok := giorni[c[1]]
		if d := clock.DataDi(p).Sub(clock.DataDi(fatta)); !ok || d != g || clock.Formatta(p, "15:04") != prenotazione.Ora {
			t.Errorf("%s: la pagina dice %q, parte %v", c[0], c[1], p)
		}
	}
	if n < 10 {
		t.Fatalf("%d casi", n)
	}
}

// prenotataAlle riscrive la prenotazione come fatta in quell'istante.
func (p *provaLucchetto) prenotataAlle(t *testing.T, fatta time.Time, ultimo *prenotazione.Tentativo) {
	t.Helper()
	pr, _, err := prenotazione.Leggi(p.file)
	if err != nil {
		t.Fatal(err)
	}
	pr.Quando, pr.UltimoTentativo = fatta, ultimo
	if err := prenotazione.Scrivi(p.file, pr); err != nil {
		t.Fatal(err)
	}
}

func TestNottePrimaDellaPartenza(t *testing.T) {
	roma := func(g, h, m, s int) time.Time { return time.Date(2026, 12, g, h, m, s, 0, clock.Roma) }
	vecchio := &prenotazione.Tentativo{Quando: roma(14, 23, 0, 2), Motivo: "chiavetta assente"}
	for _, c := range []struct {
		nome          string
		fatta, adesso time.Time
		ultimo        *prenotazione.Tentativo
		parte         string // vuoto: parte adesso
	}{
		{"un secondo prima", roma(15, 22, 59, 59), roma(15, 23, 0, 0), nil, ""},
		{"alle 23 esatte", roma(15, 23, 0, 0), roma(15, 23, 0, 0), nil, "16/12/2026 23:00"},
		{"un secondo dopo", roma(15, 23, 0, 1), roma(15, 23, 0, 2), nil, "16/12/2026 23:00"},
		{"a mano dopo mezzanotte, fatta alle 22", roma(15, 22, 0, 0), roma(16, 0, 30, 0), nil, ""},
		{"a mano dopo mezzanotte, fatta alle 23:10", roma(15, 23, 10, 0), roma(16, 0, 30, 0), nil, "16/12/2026 23:00"},
		{"la sera dopo", roma(15, 23, 10, 0), roma(16, 23, 0, 0), nil, ""},
		{"a mano prima delle 23", roma(15, 10, 0, 0), roma(15, 22, 0, 0), nil, "15/12/2026 23:00"},
		{"orologio tornato indietro", roma(15, 22, 0, 0), roma(14, 23, 0, 0), nil, "15/12/2026 23:00"},
		{"fatta 24 ore esatte dopo adesso", roma(16, 22, 0, 0), roma(15, 22, 0, 0), nil, "16/12/2026 23:00"},
		{"orologio corretto di un secondo", roma(15, 23, 0, 0), roma(15, 22, 59, 59), nil, "16/12/2026 23:00"},
		{"ultimo tentativo vecchio", roma(14, 10, 0, 0), roma(15, 23, 0, 0), vecchio, ""},
		{"ultimo tentativo vecchio, non ancora", roma(15, 23, 10, 0), roma(15, 23, 11, 0), vecchio, "16/12/2026 23:00"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
				p.orologio.Imposta(c.adesso)
				p.prenotataAlle(t, c.fatta, c.ultimo)
				prima, gPrima, provata := p.byteDi(t), giornale.Leggi(p.dati), false
				p.a.controllaChiavetta = func(string, string) error { provata = true; return os.ErrInvalid }
				out, err := p.notte()
				if c.parte == "" {
					// Il giro è cominciato: si ferma alla chiavetta, con il motivo scritto.
					if !provata || err == nil {
						t.Fatalf("non partita: %v\n%s", err, out)
					}
					return
				}
				if err != nil || provata || !strings.Contains(out, "parte dal "+c.parte) {
					t.Fatalf("%v, chiavetta %v\n%s", err, provata, out)
				}
				if dopo := p.byteDi(t); dopo != prima {
					t.Fatalf("scritta:\n%s%s", prima, dopo)
				}
				p.fermo(t, gPrima)
			})
		})
	}
}

// Rifatta dal titolare fra la prima lettura e il lucchetto: in quel giro non parte, non decade e non si scrive, qualunque
// cosa faccia l'orologio in mezzo. Con i byte uguali il giro va avanti.
func TestNotteRifattaPrimaDelLucchetto(t *testing.T) {
	alle23 := time.Date(2026, 12, 15, 23, 0, 0, 0, clock.Roma)
	for _, c := range []struct {
		nome    string
		rifatta bool
		salto   time.Duration
	}{
		{"byte uguali", false, 0},
		{"byte uguali, orologio indietro di un giorno", false, -24 * time.Hour},
		{"rifatta", true, 0},
		{"rifatta, orologio indietro di un giorno", true, -24 * time.Hour},
		{"rifatta, orologio avanti di un giorno", true, 24*time.Hour + time.Second},
	} {
		t.Run(c.nome, func(t *testing.T) {
			perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
				p.orologio.Imposta(alle23)
				vecchio := primaDelLucchettoNotte
				t.Cleanup(func() { primaDelLucchettoNotte = vecchio })
				nuova, provata := "", false
				primaDelLucchettoNotte = func() {
					p.orologio.Sposta(c.salto)
					if c.rifatta {
						p.prenotataAlle(t, p.orologio.Adesso(), nil)
					}
					nuova = p.byteDi(t)
				}
				p.a.controllaChiavetta = func(string, string) error { provata = true; return os.ErrInvalid }
				prima := giornale.Leggi(p.dati)
				out, err := p.notte()
				if !c.rifatta {
					if !provata || err == nil || errors.Is(err, errCambiataAdesso) {
						t.Fatalf("non partita: %v\n%s", err, out)
					}
					return
				}
				if !errors.Is(err, errCambiataAdesso) || codiceAggiorna(err) != uscitaNienteCambiato || provata {
					t.Fatalf("%v, chiavetta %v\n%s", err, provata, out)
				}
				if b := p.byteDi(t); b != nuova {
					t.Fatalf("toccata:\n%s%s", nuova, b)
				}
				p.fermo(t, prima)
			})
		})
	}
}

// Fatta con l'orologio del PC avanti e poi corretto: decade con il motivo nella pagina, invece di restare «stasera» fino a
// quella data. Con il lucchetto occupato non si scrive e non parte.
func TestNotteDataSballata(t *testing.T) {
	for _, c := range []struct {
		nome              string
		prenotata, sposta time.Duration
	}{
		{"prenotata 24 ore e un secondo avanti", 24*time.Hour + time.Second, 0},
		{"prenotata un anno avanti", 365 * 24 * time.Hour, 0},
		{"orologio di adesso indietro di anni", 0, -10 * 365 * 24 * time.Hour},
	} {
		t.Run(c.nome, func(t *testing.T) {
			perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
				p.prenotataAlle(t, p.orologio.Adesso().Add(c.prenotata), nil)
				p.orologio.Sposta(c.sposta)
				prima := giornale.Leggi(p.dati)
				l, err := aggiornamenti.BloccaCartella(cartellaDownload(p.dati))
				if err != nil {
					t.Fatal(err)
				}
				p.nonScritta(t, "in uso")
				if err := l.Close(); err != nil {
					t.Fatal(err)
				}
				if out, err := p.notte(); err == nil || codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(out, "è decaduta") {
					t.Fatalf("%v\n%s", err, out)
				}
				st, err := statoDellaPrenotazione(p.file)
				if err != nil || st == nil || st.Decaduta == nil || !strings.Contains(st.Decaduta.Motivo, "data futura rispetto all'orologio di questo PC") {
					t.Fatalf("pagina: %+v %v", st, err)
				}
				p.fermo(t, prima)
			})
		})
	}
}

// Prima dell'ora non si guarda nemmeno il lucchetto né la cartella: niente rifiuto e niente decadenza.
func TestNottePrimaDellaPartenzaSenzaLucchetto(t *testing.T) {
	for _, cartella := range []bool{true, false} {
		t.Run(map[bool]string{true: "lucchetto occupato", false: "cartella non vera"}[cartella], func(t *testing.T) {
			perTutteEDue(t, func(t *testing.T, p *provaLucchetto) {
				if cartella {
					p.occupa(t)
				} else {
					dl := cartellaDownload(p.dati)
					if err := os.Rename(dl, dl+"-vera"); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(dl+"-vera", dl); err != nil {
						t.Fatal(err)
					}
				}
				p.prenotataAlle(t, p.orologio.Adesso(), nil)
				prima, gPrima := p.byteDi(t), giornale.Leggi(p.dati)
				if out, err := p.notte(); err != nil || !strings.Contains(out, "parte dal 15/12/2026 23:00") {
					t.Fatalf("%v\n%s", err, out)
				}
				if dopo := p.byteDi(t); dopo != prima {
					t.Fatalf("scritta:\n%s%s", prima, dopo)
				}
				p.fermo(t, gPrima)
			})
		})
	}
}
