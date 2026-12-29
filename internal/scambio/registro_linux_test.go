//go:build linux

package scambio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Il registro dell'ultima richiesta (slice 274) con il comando vero dall'altra parte: giornale «in corso» e i due lucchetti.

func (p *prova) fileRegistro() string { return filepath.Join(p.a.cartellaStato, NomeRegistro) }

// nelRegistro lascia r nel registro.
func (p *prova) nelRegistro(t *testing.T, r registro) {
	t.Helper()
	if err := p.a.scriviSegno(NomeRegistro, r); err != nil {
		t.Fatal(err)
	}
}

// fase è quella nel registro per la richiesta id; "" se non parla di lei.
func (p *prova) fase(t *testing.T, id string) string {
	t.Helper()
	r, err := leggiRegistro(p.fileRegistro())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if r.Id != id {
		return ""
	}
	return r.Fase
}

func (p *prova) rifiutata(t *testing.T, dice ...string) {
	t.Helper()
	motivo, ok := RifiutataSenzaToccare(p.fileRegistro(), p.id)
	if !ok {
		t.Fatal("nessun rifiuto nel registro")
	}
	for _, d := range dice {
		if !strings.Contains(motivo, d) {
			t.Errorf("il motivo non dice %q: %s", d, motivo)
		}
	}
	if fi, err := os.Lstat(p.fileRegistro()); err != nil || fi.Mode() != 0o644 {
		t.Errorf("registro %v %v, voluto un file 0644", fi, err)
	}
}

func richiestaInByte(t *testing.T, r Richiesta) []byte {
	t.Helper()
	b, err := CodificaRichiesta(r)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// casiRifiuto sono i due rifiuti che vanno nel registro; prepara lascia lo stato, con un giornale che non dice niente di idFermo.
var casiRifiuto = []struct {
	nome, dice string
	prepara    func(t *testing.T, p *prova)
}{
	{"stato illeggibile", "non si legge", func(t *testing.T, p *prova) { scriviFile(t, p.a.fileStato, "{") }},
	{"dati in movimento", "/x/da-parte", func(t *testing.T, p *prova) { p.segnaStato(t, fermo(false)) }},
}

// inAttesa è una prova con un comando che aspetta la sua richiesta. scrivi la (ri)mette nella cartella; muori lascia i lucchetti
// senza un esito, come un blackout.
type inAttesa struct {
	*prova
	op     *giornale.Operazione
	muori  func()
	scrivi func()
}

func comandoInAttesa(t *testing.T, torna bool) *inAttesa {
	t.Helper()
	p := nuovaProva(t)
	p.id = idInterrotta
	p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(p.a.cartellaDati, id) }
	operazione, da, a := giornale.OperazioneAggiornamento, "1.0.0", "1.3.0"
	ric := Richiesta{Id: p.id, Versione: a, Sorgente: p.sorgente}
	if torna {
		pt := nuovaProvaTorna(t)
		p = pt.prova
		p.id = idInterrotta
		p.a.comandoAspetta = func(id string) (bool, error) { return comandoAspettaVero(p.a.cartellaDati, id) }
		operazione, da, a = giornale.OperazioneTornaIndietro, "1.3.0", "1.0.0"
		ric = Richiesta{Tipo: TipoTornaIndietro, Id: p.id, Versione: a, Riferimento: idRiferimento}
	}
	l, err := giornale.Prendi(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraDiProva(t)), operazione, da, a, p.id, passiVeri(operazione))
	if err == nil {
		err = op.Passo(2)
	}
	if err != nil {
		t.Fatal(err)
	}
	vivo := true
	muori := func() {
		if vivo {
			vivo = false
			if err := errors.Join(la.Rilascia(), l.Rilascia()); err != nil {
				t.Error(err)
			}
		}
	}
	t.Cleanup(muori)
	return &inAttesa{p, op, muori, func() { p.scriviRichiesta(t, richiestaInByte(t, ric)) }}
}

// spento lancia un giro che può finire con un blackout (panic).
func (p *prova) spento(t *testing.T) (spento bool) {
	t.Helper()
	defer func() {
		if x := recover(); x != nil {
			if _, spento = x.(blackout); !spento {
				panic(x)
			}
		}
	}()
	_, _ = p.a.esegui(context.Background())
	return false
}

// Il comando ha letto «rifiutata» e si ferma lì; la stessa richiesta ricompare con lo stato ormai buono. Non si esegue: quando il
// comando riprende e chiude il giornale, quello che dice è ancora vero.
func TestRegistroComandoSospeso(t *testing.T) {
	for _, torna := range []bool{false, true} {
		t.Run(fmt.Sprintf("torna=%v", torna), func(t *testing.T) {
			p := comandoInAttesa(t, torna)
			buono, errB := os.ReadFile(p.a.fileStato)
			scriviFile(t, p.a.fileStato, "{")
			p.scrivi()
			if esito, err := p.a.esegui(context.Background()); esito != "" || err == nil {
				t.Fatalf("primo giro: %q %v", esito, err)
			}
			motivo, ok := RifiutataSenzaToccare(p.fileRegistro(), p.id) // qui il comando si ferma
			if !ok {
				t.Fatal("nessun rifiuto nel registro")
			}
			if errB == nil {
				scriviFile(t, p.a.fileStato, string(buono))
			} else if err := os.Remove(p.a.fileStato); err != nil {
				t.Fatal(err)
			}
			dati, radice := foto(t, p.a.cartellaDati), foto(t, p.a.radice)
			for range 2 {
				p.chiamate = nil
				p.scrivi()
				esito, err := p.a.esegui(context.Background())
				if esito != "" || err == nil || len(p.chiamate) != 0 || !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
					t.Fatalf("secondo giro: %q %v %v", esito, err, p.chiamate)
				}
				p.richiestaTolta(t)
			}
			if m, ok := RifiutataSenzaToccare(p.fileRegistro(), p.id); !ok || m != motivo {
				t.Errorf("registro cambiato: %q %v", m, ok)
			}
			if err := p.op.Fine(giornale.EsitoFallitaConRitorno, motivo); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// L'aiutante muore subito dopo la prima fermata, quando sul disco non c'è ancora nessuna traccia; la stessa richiesta ricompare, con
// lo stato illeggibile oppure buono. Il comando aspetta ancora: non deve leggere «rifiutata», e niente si esegue di nuovo.
func TestRegistroMortoDopoLaFermata(t *testing.T) {
	for _, torna := range []bool{false, true} {
		for _, rotto := range []bool{true, false} {
			t.Run(fmt.Sprintf("torna=%v/stato rotto=%v", torna, rotto), func(t *testing.T) {
				p := comandoInAttesa(t, torna)
				vero := p.a.servizio
				p.a.servizio = servizioCheMuore{vero}
				p.scrivi()
				if !p.spento(t) || p.chiamate[len(p.chiamate)-1] != "ferma" {
					t.Fatalf("non è morto dopo la fermata: %v", p.chiamate)
				}
				p.a.servizio = vero
				if rotto {
					scriviFile(t, p.a.fileStato, "{")
				}
				p.chiamate = nil
				p.scrivi()
				esito, err := p.a.esegui(context.Background())
				if esito != "" || err == nil || len(p.chiamate) != 0 {
					t.Fatalf("%q %v %v", esito, err, p.chiamate)
				}
				if m, ok := RifiutataSenzaToccare(p.fileRegistro(), p.id); ok {
					t.Errorf("il servizio è stato fermato, ma il registro dice rifiutata: %s", m)
				}
			})
		}
	}
}

type servizioCheMuore struct{ Servizio }

func (s servizioCheMuore) Ferma(ctx context.Context) error {
	_ = s.Servizio.Ferma(ctx)
	panic(blackout{})
}

// Lo stato non si legge più dopo che esegui l'ha già letto: il torna-indietro usa quella lettura e va fino in fondo.
func TestTornaIndietroUnaLetturaSola(t *testing.T) {
	nonDaRoot(t)
	p := nuovaProvaTorna(t).prova
	permessi := func(m os.FileMode) {
		if err := os.Chmod(p.a.fileStato, m); err != nil {
			t.Fatal(err)
		}
	}
	p.a.potaVersioni = func(string, string) ([]string, error) { permessi(0); return nil, nil }
	atteso := 0
	p.a.comandoAspetta = func(string) (bool, error) {
		if atteso++; atteso == 2 { // ancoraAtteso, dopo tutti i controlli
			permessi(0o644)
		}
		return true, nil
	}
	if esito, err := p.a.esegui(context.Background()); esito != aggiorna.EsitoRitornato || err != nil {
		t.Fatalf("%q %v", esito, err)
	}
}

// «cominciata» è sul disco prima di ogni passo del giro, potatura compresa, e resta anche a giro finito.
func TestRegistroCominciata(t *testing.T) {
	for _, tipo := range tipiRipetuta {
		t.Run(tipo.nome, func(t *testing.T) {
			p := tipo.prepara(t)
			potato := false
			p.a.potaVersioni = func(string, string) ([]string, error) {
				potato = true
				if f := p.fase(t, p.id); f != faseCominciata || len(p.chiamate) != 0 {
					t.Errorf("alla potatura il registro dice %q, chiamate %v", f, p.chiamate)
				}
				return nil, nil
			}
			if _, err := p.a.esegui(context.Background()); err != nil || !potato || p.fase(t, p.id) != faseCominciata {
				t.Fatalf("%v, potato %v, fase %q", err, potato, p.fase(t, p.id))
			}
		})
	}
}

// Una richiesta già eseguita, o che non si legge, non pota: si pota solo senza richiesta o dopo «cominciata».
func TestRifiutoSenzaPotatura(t *testing.T) {
	p := tipiRipetuta[0].prepara(t)
	p.a.potaVersioni = func(string, string) ([]string, error) { t.Error("potato"); return nil, nil }
	tipiRipetuta[0].registraEsito(t, p, p.id, aggiorna.EsitoRitornoInCorso)
	if _, err := p.a.esegui(context.Background()); err == nil {
		t.Error("già eseguita: accettata")
	}
	p.scriviRichiesta(t, []byte("{"))
	if _, err := p.a.esegui(context.Background()); err == nil {
		t.Error("illeggibile: accettata")
	}
}

// Il registro che non si scrive: la richiesta che andrebbe eseguita è un «fallito» come gli altri, con niente toccato; il rifiuto
// resta un rifiuto, con un errore in più.
func TestRegistroNonScritto(t *testing.T) {
	guasto := func(t *testing.T) {
		vera := fsyncDellaCartella
		fsyncDellaCartella = func(string) error { return errFinto }
		t.Cleanup(func() { fsyncDellaCartella = vera })
	}
	for _, tipo := range tipiRipetuta {
		t.Run(tipo.nome, func(t *testing.T) {
			p := tipo.prepara(t)
			p.a.potaVersioni = func(string, string) ([]string, error) { t.Error("potato"); return nil, nil }
			guasto(t)
			esito, err := p.a.esegui(context.Background())
			p.fallitoCon(t, esito, err, "servizio non toccato")
			p.chiamateUguali(t, "esito")
			if u := p.ultimo(t); u.Riferimento != tipo.riferimento {
				t.Errorf("%+v", u)
			}
		})
	}
	for _, caso := range casiRifiuto {
		t.Run(caso.nome, func(t *testing.T) {
			p := tipiRipetuta[0].prepara(t)
			caso.prepara(t, p)
			guasto(t)
			esito, err := p.a.esegui(context.Background())
			if esito != "" || !errors.Is(err, errFinto) || !strings.Contains(err.Error(), caso.dice) || len(p.chiamate) != 0 {
				t.Fatalf("%q %v %v", esito, err, p.chiamate)
			}
		})
	}
}

// Un registro che non si legge poteva dire «cominciata» proprio per questa richiesta: non si esegue, non si scrive un esito e il
// comando aspetta. La richiesta dopo passa.
func TestRegistroRotto(t *testing.T) {
	for _, tipo := range tipiRipetuta {
		for _, riscrive := range []bool{true, false} {
			for _, stato := range []string{"buono", casiRifiuto[0].nome, casiRifiuto[1].nome} {
				t.Run(fmt.Sprintf("%s/riscrive=%v/%s", tipo.nome, riscrive, stato), func(t *testing.T) {
					p := tipo.prepara(t)
					buono, errB := os.ReadFile(p.a.fileStato)
					for _, c := range casiRifiuto {
						if c.nome == stato {
							c.prepara(t, p)
						}
					}
					if riscrive {
						scriviFile(t, p.fileRegistro(), "{")
					} else {
						scriviFile(t, filepath.Join(p.fileRegistro(), "dentro"), "x") // una cartella: la rinomina non riesce
					}
					prima, _ := os.ReadFile(p.a.fileStato)
					esito, err := p.a.esegui(context.Background())
					dopo, _ := os.ReadFile(p.a.fileStato)
					if esito != "" || err == nil || !strings.Contains(err.Error(), NomeRegistro) || len(p.chiamate) != 0 || string(prima) != string(dopo) {
						t.Fatalf("%q %v %v", esito, err, p.chiamate)
					}
					p.richiestaTolta(t)
					if _, ok := RifiutataSenzaToccare(p.fileRegistro(), p.id); ok {
						t.Error("rifiutata")
					}
					if !riscrive {
						return
					}
					if f := p.fase(t, p.id); f != faseCominciata {
						t.Errorf("fase %q", f)
					}
					if errB == nil {
						scriviFile(t, p.a.fileStato, string(buono))
					} else {
						_ = os.Remove(p.a.fileStato) // può non esserci
					}
					p.idNuovo(t)
					if tipo.riferimento == "" {
						p.richiedi(t, "1.3.0")
					} else {
						(&provaTorna{prova: p}).richiediTorna(t, "1.0.0", idRiferimento)
					}
					if _, err := p.a.esegui(context.Background()); err != nil || p.fase(t, p.id) != faseCominciata {
						t.Errorf("la richiesta dopo: %v", err)
					}
				})
			}
		}
	}
}

// La corrente che manca intorno a ogni scrittura del registro, con il comando vivo fino a lì. Al riavvio la stessa richiesta
// (se è ricomparsa) o quella di ripresa chiudono l'operazione come prima della 274, quando il quadro lo permette.
func TestRegistroBlackout(t *testing.T) {
	const cominciata, rifiutata = faseCominciata, faseRifiutata
	for _, torna := range []bool{false, true} {
		for _, c := range []struct {
			nome, fase, scritta string
			spegni              func(t *testing.T, p *inAttesa)
		}{
			// La richiesta è tolta in modo durevole, il registro non è ancora scritto.
			{"tolta, prima di cominciata", cominciata, "", func(_ *testing.T, p *inAttesa) {
				vera := p.a.comandoAspetta
				p.a.comandoAspetta = func(id string) (bool, error) { _, _ = vera(id); panic(blackout{}) }
			}},
			{"tolta, prima di rifiutata", rifiutata, "", func(_ *testing.T, p *inAttesa) {
				vera := p.a.comandoAspetta
				p.a.comandoAspetta = func(id string) (bool, error) { _, _ = vera(id); panic(blackout{}) }
			}},
			// Il registro è rinominato al suo posto: manca la corrente nell'fsync della cartella.
			{"durante cominciata", cominciata, cominciata, nil},
			{"durante rifiutata", rifiutata, rifiutata, nil},
			// Subito dopo «cominciata», al primo passo.
			{"dopo cominciata", cominciata, cominciata, func(_ *testing.T, p *inAttesa) {
				p.a.potaVersioni = func(string, string) ([]string, error) { panic(blackout{}) }
			}},
			// L'aiutante ha finito; il comando ha letto «rifiutata» ma non ha ancora chiuso il giornale.
			{"rifiutata, giornale ancora aperto", rifiutata, rifiutata, func(*testing.T, *inAttesa) {}},
		} {
			for _, ricompare := range []bool{false, true} {
				t.Run(fmt.Sprintf("torna=%v/%s/ricompare=%v", torna, c.nome, ricompare), func(t *testing.T) {
					p := comandoInAttesa(t, torna)
					aspetta := p.a.comandoAspetta
					buono, errB := os.ReadFile(p.a.fileStato)
					if c.fase == rifiutata {
						scriviFile(t, p.a.fileStato, "{")
					}
					vera := fsyncDellaCartella
					defer func() { fsyncDellaCartella = vera }()
					if c.spegni != nil {
						c.spegni(t, p)
					} else {
						fsyncDellaCartella = func(string) error { panic(blackout{}) }
					}
					p.scrivi()
					if spento := p.spento(t); spento == (c.nome == "rifiutata, giornale ancora aperto") {
						t.Fatalf("spento %v", spento)
					}
					p.richiestaTolta(t)
					if f := p.fase(t, p.id); f != c.scritta || len(p.chiamate) != 0 {
						t.Fatalf("fase %q, chiamate %v", f, p.chiamate)
					}

					// Alla nuova accensione il comando non c'è più; lo stato si legge di nuovo.
					p.muori()
					fsyncDellaCartella, p.a.comandoAspetta = vera, aspetta
					p.a.potaVersioni = func(string, string) ([]string, error) { t.Error("potato"); return nil, nil }
					p.a.accensione = func() (string, error) { return "accensione-2", nil }
					if c.fase == rifiutata {
						if errB == nil {
							scriviFile(t, p.a.fileStato, string(buono))
						} else if err := os.Remove(p.a.fileStato); err != nil {
							t.Fatal(err)
						}
					}
					if ricompare {
						p.scrivi()
					} else {
						p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(p.id)))
					}
					dati := foto(t, p.a.cartellaDati)
					esito, err := p.a.esegui(context.Background())
					if err != nil || esito != aggiorna.EsitoFallitoPrima || !uguali(dati, foto(t, p.a.cartellaDati)) || p.chiamate[len(p.chiamate)-1] != "avvia" {
						t.Fatalf("ripresa: %q %v %v", esito, err, p.chiamate)
					}
					if f := p.fase(t, p.id); f != c.scritta {
						t.Errorf("la ripresa ha cambiato il registro: %q", f)
					}
				})
			}
		}
	}
}

// Il registro ha solo l'ultimo id. Una richiesta più vecchia che ricompare quando il suo comando è finito cade nel ramo «il comando
// non c'è più»: nessun esito, niente toccato, registro com'era. Vale anche mentre un altro comando aspetta la sua.
func TestRegistroRichiestaVecchia(t *testing.T) {
	const vecchia = "99999999999999999999999999999999"
	for _, stato := range []string{"buono", casiRifiuto[0].nome, casiRifiuto[1].nome} {
		for _, altro := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/un altro comando aspetta=%v", stato, altro), func(t *testing.T) {
				p := comandoInAttesa(t, false)
				for _, c := range casiRifiuto {
					if c.nome == stato {
						c.prepara(t, p.prova)
					}
				}
				p.nelRegistro(t, registro{Id: p.id, Fase: faseCominciata})
				if !altro {
					if err := p.op.Fine(giornale.EsitoFallitaConRitorno, "x"); err != nil {
						t.Fatal(err)
					}
					p.muori()
				}
				p.scriviRichiesta(t, richiestaInByte(t, Richiesta{Id: vecchia, Versione: "1.3.0", Sorgente: p.sorgente}))
				dati, radice := foto(t, p.a.cartellaDati), foto(t, p.a.radice)
				prima, _ := os.ReadFile(p.a.fileStato)
				esito, err := p.a.esegui(context.Background())
				dopo, _ := os.ReadFile(p.a.fileStato)
				if esito != "" || err == nil || len(p.chiamate) != 0 || string(prima) != string(dopo) ||
					!uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
					t.Fatalf("%q %v %v", esito, err, p.chiamate)
				}
				if stato == "buono" && !strings.Contains(err.Error(), "non la riprendo da solo") {
					t.Errorf("%v", err)
				}
				if f := p.fase(t, p.id); f != faseCominciata {
					t.Errorf("registro cambiato: %q", f)
				}
				p.richiestaTolta(t)
			})
		}
	}
}

// Un registro rotto non lo riscrive una richiesta che nessuno aspetta: quella del comando ancora vivo, che era lì dentro, se
// ricompare non si esegue.
func TestRegistroRottoRichiestaVecchia(t *testing.T) {
	p := comandoInAttesa(t, false)
	scriviFile(t, p.fileRegistro(), "{")
	p.scriviRichiesta(t, richiestaInByte(t, Richiesta{Id: "99999999999999999999999999999999", Versione: "1.3.0", Sorgente: p.sorgente}))
	if esito, err := p.a.esegui(context.Background()); esito != "" || err == nil || len(p.chiamate) != 0 {
		t.Fatalf("vecchia: %q %v %v", esito, err, p.chiamate)
	}
	p.scrivi()
	if esito, err := p.a.esegui(context.Background()); esito != "" || err == nil || len(p.chiamate) != 0 || p.fase(t, p.id) != faseCominciata {
		t.Fatalf("quella del comando vivo: %q %v %v", esito, err, p.chiamate)
	}
}

// Il rifiuto nel registro come lo scrive davvero l'aiutante. testdata/rifiuti.json li tiene tutti e due (STATO e DATI al posto dei percorsi) e li
// legge anche la prova dei comandi in cmd/gestrip. Si riscrive con
// GESTRIP_SCRIVI_TESTDATA=1 go test -run TestRegistroRifiutata$ ./internal/scambio
func TestRegistroRifiutata(t *testing.T) {
	segni := map[string]string{}
	for _, c := range casiRifiuto {
		for _, tipo := range tipiRipetuta {
			for _, guasto := range guastiRipetuta {
				t.Run(c.nome+"/"+tipo.nome+"/"+guasto.nome, func(t *testing.T) {
					p := tipo.prepara(t)
					c.prepara(t, p)
					p.nelRegistro(t, registro{Id: idFermo, Fase: faseCominciata}) // di un'altra richiesta: si sovrascrive
					// Altre versioni più vecchie: una potatura toglierebbe qualcosa, anche quella a cui tornare.
					for _, v := range []string{"0.9.0", "0.8.0", "0.7.0"} {
						scriviFile(t, filepath.Join(p.a.radice, aggiorna.CartellaReleases, v, "bin", "gestrip"), v)
					}
					guasto.rompi(t, p)
					p.fsyncDellaRichiesta(t, guasto.fsync)
					stato, dati, radice := p.byteDelloStato(t), foto(t, p.a.cartellaDati), foto(t, p.a.radice)
					esito, err := p.a.esegui(context.Background())
					if err == nil || esito != "" {
						t.Fatalf("%q %v", esito, err)
					}
					if string(stato) != string(p.byteDelloStato(t)) || !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
						t.Error("stato, dati o versioni toccati")
					}
					p.nessunServizio(t)
					p.richiestaTolta(t)
					p.rifiutata(t, c.dice, "erve chi ti aiuta con GestRip")
					b, err := os.ReadFile(p.fileRegistro())
					if err != nil {
						t.Fatal(err)
					}
					segni[c.nome] = strings.NewReplacer(p.a.fileStato, "STATO", p.a.cartellaDati, "DATI").Replace(string(b))

					// Un giro senza richiesta non lo cambia: il comando può non averlo ancora letto.
					if esito, _ := p.a.esegui(context.Background()); esito != "" {
						t.Errorf("giro a vuoto: %q", esito)
					}
					p.rifiutata(t)
				})
			}
		}
	}
	file := filepath.Join("testdata", "rifiuti.json")
	nuovo, err := json.MarshalIndent(segni, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	nuovo = append(nuovo, '\n')
	if os.Getenv("GESTRIP_SCRIVI_TESTDATA") == "1" {
		if err := os.WriteFile(file, nuovo, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != string(nuovo) {
		t.Errorf("%s non è quello che scrive l'aiutante (%v): riscrivilo con GESTRIP_SCRIVI_TESTDATA=1. Adesso:\n%s", file, err, nuovo)
	}
}

func TestRifiutataSenzaToccare(t *testing.T) {
	buono := `{"id":"` + idDiProva + `","fase":"rifiutata","motivo":"perché sì"}`
	for _, c := range []struct {
		nome   string
		scrivi func(t *testing.T, f string)
		vale   bool
	}{
		{"buono", func(t *testing.T, f string) { scriviFile(t, f, buono) }, true},
		{"assente", func(*testing.T, string) {}, false},
		{"di un'altra richiesta", func(t *testing.T, f string) { scriviFile(t, f, strings.Replace(buono, idDiProva, idFermo, 1)) }, false},
		{"senza motivo", func(t *testing.T, f string) {
			scriviFile(t, f, `{"id":"`+idDiProva+`","fase":"rifiutata","motivo":""}`)
		}, false},
		{"cominciata", func(t *testing.T, f string) {
			scriviFile(t, f, `{"id":"`+idDiProva+`","fase":"cominciata","motivo":""}`)
		}, false},
		{"cominciata con un motivo", func(t *testing.T, f string) { scriviFile(t, f, strings.Replace(buono, "rifiutata", "cominciata", 1)) }, false},
		{"fase sconosciuta", func(t *testing.T, f string) { scriviFile(t, f, strings.Replace(buono, "rifiutata", "altro", 1)) }, false},
		{"a metà", func(t *testing.T, f string) { scriviFile(t, f, buono[:len(buono)-3]) }, false},
		{"vuoto", func(t *testing.T, f string) { scriviFile(t, f, "") }, false},
		{"un campo sconosciuto", func(t *testing.T, f string) { scriviFile(t, f, `{"altro":1,`+buono[1:]) }, false},
		{"campo doppio", func(t *testing.T, f string) { scriviFile(t, f, `{"motivo":"x",`+buono[1:]) }, false},
		{"altro in coda", func(t *testing.T, f string) { scriviFile(t, f, buono+buono) }, false},
		{"troppo grande", func(t *testing.T, f string) { scriviFile(t, f, buono+strings.Repeat(" ", fileRegistroMassimo)) }, false},
		{"collegamento", func(t *testing.T, f string) {
			scriviFile(t, f+".vero", buono)
			if err := os.Symlink(f+".vero", f); err != nil {
				t.Fatal(err)
			}
		}, false},
		{"cartella", func(t *testing.T, f string) { scriviFile(t, filepath.Join(f, "x"), buono) }, false},
		{"fifo", func(t *testing.T, f string) {
			if err := unix.Mkfifo(f, 0o644); err != nil {
				t.Fatal(err)
			}
		}, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			f := filepath.Join(t.TempDir(), NomeRegistro)
			c.scrivi(t, f)
			if motivo, ok := RifiutataSenzaToccare(f, idDiProva); ok != c.vale || (motivo == "perché sì") != c.vale {
				t.Errorf("%q %v", motivo, ok)
			}
		})
	}
	// Un id vuoto non combacia mai.
	f := filepath.Join(t.TempDir(), NomeRegistro)
	scriviFile(t, f, `{"id":"","fase":"rifiutata","motivo":"x"}`)
	if _, ok := RifiutataSenzaToccare(f, ""); ok {
		t.Error("id vuoto accettato")
	}
}

// Un motivo lunghissimo o con byte strani si legge ancora.
func TestRegistroMotivoLungo(t *testing.T) {
	p := nuovaProva(t)
	for _, m := range []string{strings.Repeat("è", 5000), "x" + strings.Repeat("è", 5000), strings.Repeat("\x01", 5000), "rotto \xff qui"} {
		if err := p.a.scriviSegno(NomeRegistro, registro{idDiProva, faseRifiutata, motivoPerRegistro(errors.New(m))}); err != nil {
			t.Fatal(err)
		}
		if motivo, ok := RifiutataSenzaToccare(p.fileRegistro(), idDiProva); !ok || len(motivo) > motivoRegistroMassimo+3 {
			t.Errorf("%v, %d byte", ok, len(motivo))
		}
	}
}
