//go:build linux

package scambio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

const idRicostruito = "77777777777777777777777777777777"

// daRicostruire è una macchina a servizi fermi, senza stato e senza giornale.
func daRicostruire(t *testing.T) *prova {
	t.Helper()
	p := nuovaProva(t)
	p.serviziFermi(t, "1.0.0")
	return p
}

func (p *prova) serviziFermi(t *testing.T, corrente string) {
	t.Helper()
	p.a.unitàAttive = func(context.Context) ([]string, error) { return nil, nil }
	p.a.rinominaIn = rinominaSenzaSovrascrivereIn
	p.a.versione = versioneVera{tempo: TempoVersione, senzaCambioUtente: true}
	p.programmaFinto(t, corrente, corrente)
}

// programmaFinto mette in releases/v un programma vero che dice la versione detta.
func (p *prova) programmaFinto(t *testing.T, v, detta string) {
	t.Helper()
	b := binarioDi(p.a.radice, v)
	scriviFile(t, b, "#!/bin/sh\necho "+detta+"\n")
	if err := os.Chmod(b, 0o755); err != nil {
		t.Fatal(err)
	}
}

func (p *prova) ricostruisci(o OpzioniRicostruisci) (string, error) {
	var b bytes.Buffer
	err := p.a.ricostruisci(context.Background(), o, &b)
	return b.String(), err
}

// chiusa mette nel giornale un aggiornamento da 0.9.0 a 1.0.0; con esito "" resta aperto.
func (p *prova) chiusa(t *testing.T, id string, esito giornale.Esito) {
	t.Helper()
	l, err := giornale.Prendi(p.a.cartellaDati)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraDiProva(t)), giornale.OperazioneAggiornamento, "0.9.0", "1.0.0", id, passiVeri(giornale.OperazioneAggiornamento))
	if err == nil && esito != "" {
		err = op.Fine(esito, "")
	}
	if err := errors.Join(err, l.Rilascia()); err != nil {
		t.Fatal(err)
	}
}

func (p *prova) rovinati(t *testing.T) []string {
	t.Helper()
	m, err := filepath.Glob(filepath.Join(p.a.cartellaStato, "*"+segnoRovinato+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func contieneTutto(t *testing.T, testo string, pezzi ...string) {
	t.Helper()
	for _, x := range pezzi {
		if !strings.Contains(testo, x) {
			t.Errorf("manca %q in:\n%s", x, testo)
		}
	}
}

// Il giro intero: senza conferma non cambia niente, con la conferma il file rovinato resta byte per byte e il nuovo si legge.
func TestRicostruisciStato(t *testing.T) {
	const rotto = `{"formato":1,"massimo":"1.2.0","ultimo_sc`
	p := daRicostruire(t)
	p.chiusa(t, idDiProva, giornale.EsitoRiuscita)
	p.nelRegistro(t, registro{Id: idDiProva, Fase: faseCominciata})
	scriviFile(t, p.a.fileStato, rotto)
	stato, dati, radice := foto(t, p.a.cartellaStato), foto(t, p.a.cartellaDati), foto(t, p.a.radice)

	testo, err := p.ricostruisci(OpzioniRicostruisci{})
	if err != nil {
		t.Fatal(err)
	}
	contieneTutto(t, testo, "Versione in uso: 1.0.0. Versione più alta mai installata: 1.2.0", "aggiornamento da 0.9.0 a 1.0.0, riuscita",
		idDiProva+", preso dal registro", "    nessuno", "NON si può più tornare", "si corregge con -massimo", "-conferma "+ParolaRicostruisci)
	if strings.Contains(testo, NonSiSaDeiDati) {
		t.Errorf("il giornale dice com'è finita:\n%s", testo)
	}
	if !uguali(stato, foto(t, p.a.cartellaStato)) || !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
		t.Fatal("senza conferma è cambiato qualcosa")
	}

	testo, err = p.ricostruisci(OpzioniRicostruisci{Conferma: true})
	if err != nil {
		t.Fatal(err)
	}
	r := p.rovinati(t)
	if len(r) != 1 {
		t.Fatalf("messi da parte: %v", r)
	}
	contieneTutto(t, testo, "Fatto", r[0])
	if b, err := os.ReadFile(r[0]); err != nil || string(b) != rotto {
		t.Errorf("%q %v", b, err)
	}
	s, presente, err := aggiorna.LeggiStato(p.a.fileStato)
	u := s.UltimoScambio
	if err != nil || !presente || s.Massimo != "1.2.0" || u.Esito != aggiorna.EsitoFallito || u.Id != idDiProva || u.A != "1.0.0" || u.Da != "" ||
		u.DatiNuovi != "" || !strings.HasPrefix(u.Messaggio, aggiorna.InizioStatoRicostruito) {
		t.Errorf("%+v %v", s, err)
	}
	if fi, err := os.Stat(p.a.fileStato); err != nil || fi.Mode().Perm() != 0o644 {
		t.Errorf("permessi: %v %v", fi, err)
	}
	if !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) || len(p.chiamate) != 0 {
		t.Error("dati, versioni o servizio toccati")
	}
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); !errors.Is(err, ErrGiàRicostruito) {
		t.Errorf("la seconda volta: %v", err)
	}
}

// Dopo la ricostruzione il torna-indietro, che un attimo prima si poteva fare, si rifiuta proprio per lo stato.
func TestRicostruisciPoiTornaIndietro(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.serviziFermi(t, "1.3.0")
	if err := os.Remove(filepath.Join(p.a.cartellaRichiesta, NomeRichiesta)); err != nil {
		t.Fatal(err)
	}
	p.nelRegistro(t, registro{Id: idRiferimento, Fase: faseCominciata})
	scriviFile(t, p.a.fileStato, "")
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
		t.Fatal(err)
	}
	p.richiediTorna(t, "1.0.0", idRiferimento)
	if esito, err := p.a.esegui(context.Background()); esito == aggiorna.EsitoRiuscito || err == nil || !strings.Contains(err.Error(), "non è riuscito («"+aggiorna.EsitoFallito+"»)") {
		t.Errorf("%q %v", esito, err)
	}
	p.nessunServizio(t)
	p.nienteToccato(t)
}

// Dopo la ricostruzione un aggiornamento intero riesce al primo colpo, anche con il registro che era rotto.
func TestRicostruisciPoiAggiorna(t *testing.T) {
	for _, registroRotto := range []bool{false, true} {
		p := daRicostruire(t)
		p.chiusa(t, idInterrotta, giornale.EsitoRiuscita)
		scriviFile(t, p.a.fileStato, "")
		if registroRotto {
			scriviFile(t, p.fileRegistro(), "{")
		}
		if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
			t.Fatal(err)
		}
		p.a.versione = versioneFinta{p} // il pacchetto di prova non ha un programma vero
		p.richiedi(t, "1.3.0")
		if esito, err := p.a.esegui(context.Background()); err != nil || esito != aggiorna.EsitoRiuscito {
			t.Errorf("registro rotto %v, aggiornamento: %q %v", registroRotto, esito, err)
		}
	}
}

// Quando nessuno dice com'è finita l'ultima operazione, il testo lo dice prima della conferma, qualunque cosa sia rimasta dello stato.
func TestRicostruisciDatiIncerti(t *testing.T) {
	riuscita := func(id string) func(*testing.T, *prova) {
		return func(t *testing.T, p *prova) { p.chiusa(t, id, giornale.EsitoRiuscita) }
	}
	reg := func(id, fase string) func(*testing.T, *prova) {
		return func(t *testing.T, p *prova) {
			r := registro{Id: id, Fase: fase}
			if fase == faseRifiutata {
				r.Motivo = "x"
			}
			p.nelRegistro(t, r)
		}
	}
	for _, c := range []struct {
		nome    string
		prepara []func(*testing.T, *prova)
		incerti bool
		id      string // "" inventato
	}{
		{"solo il registro", []func(*testing.T, *prova){reg(idDiProva, faseCominciata)}, true, idDiProva},
		{"il giornale parla di un'altra", []func(*testing.T, *prova){riuscita(idFermo), reg(idDiProva, faseCominciata)}, true, idDiProva},
		{"rifiutata, quella di prima non si sa", []func(*testing.T, *prova){riuscita(idDiProva), reg(idDiProva, faseRifiutata)}, true, idDiProva},
		{"giornale chiuso", []func(*testing.T, *prova){riuscita(idDiProva), reg(idDiProva, faseCominciata)}, false, idDiProva},
		{"giornale chiuso, senza registro", []func(*testing.T, *prova){riuscita(idDiProva)}, false, idDiProva},
		{"chiusa, poi un'altra", []func(*testing.T, *prova){riuscita(idDiProva), riuscita(idFermo), reg(idDiProva, faseCominciata)}, false, idDiProva},
		{"risolta a mano", []func(*testing.T, *prova){func(t *testing.T, p *prova) {
			p.chiusa(t, idDiProva, "")
			l, err := giornale.Prendi(p.a.cartellaDati)
			if err == nil {
				_, err = giornale.Risolvi(l, clock.NuovoFinto(oraDiProva(t)), "prova")
			}
			if err := errors.Join(err, l.Rilascia()); err != nil {
				t.Fatal(err)
			}
		}}, false, idDiProva},
		{"solo lo storico, il giornale di adesso è sparito", []func(*testing.T, *prova){riuscita(idDiProva), riuscita(idFermo), func(t *testing.T, p *prova) {
			if err := os.Remove(filepath.Join(p.a.cartellaDati, giornale.NomeGiornale)); err != nil {
				t.Fatal(err)
			}
		}}, true, idDiProva},
		{"risolta a mano, ma lo storico è sparito", []func(*testing.T, *prova){riuscita(idDiProva), func(t *testing.T, p *prova) {
			p.chiusa(t, idFermo, "")
			l, err := giornale.Prendi(p.a.cartellaDati)
			if err != nil {
				t.Fatal(err)
			}
			r, err := giornale.Risolvi(l, clock.NuovoFinto(oraDiProva(t)), "prova")
			if err := errors.Join(err, l.Rilascia(), os.Remove(filepath.Join(p.a.cartellaDati, r.Storico))); err != nil {
				t.Fatal(err)
			}
		}}, true, idDiProva},
		{"dati da parte di un'operazione sconosciuta", []func(*testing.T, *prova){riuscita(idDiProva), reg(idDiProva, faseCominciata), func(t *testing.T, p *prova) {
			scriviFile(t, filepath.Join(p.a.cartellaDati, PrefissoDopo+idFermo+"-20261201T210000Z"), "x")
		}}, true, idDiProva},
		{"dati da parte dell'ultima", []func(*testing.T, *prova){riuscita(idDiProva), reg(idDiProva, faseCominciata), func(t *testing.T, p *prova) {
			scriviFile(t, filepath.Join(p.a.cartellaDati, PrefissoDopo+idDiProva+"-20261201T210000Z"), "x")
		}}, false, idDiProva},
		{"solo dati da parte", []func(*testing.T, *prova){func(t *testing.T, p *prova) {
			scriviFile(t, filepath.Join(p.a.cartellaDati, PrefissoDopo+idFermo+"-20261201T210000Z"), "x")
		}}, true, ""},
		{"registro rotto, niente giornale", []func(*testing.T, *prova){func(t *testing.T, p *prova) { scriviFile(t, p.fileRegistro(), "{") }}, true, ""},
		{"solo un file messo da parte", []func(*testing.T, *prova){func(t *testing.T, p *prova) {
			scriviFile(t, p.a.fileStato+segnoRovinato+"20261230-100000", "{")
		}}, true, ""},
	} {
		for _, manca := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/stato che manca=%v", c.nome, manca), func(t *testing.T) {
				p := daRicostruire(t)
				for _, f := range c.prepara {
					f(t, p)
				}
				if !manca {
					scriviFile(t, p.a.fileStato, "\x00\x00")
				}
				testo, err := p.ricostruisci(OpzioniRicostruisci{})
				if err != nil {
					t.Fatal(err)
				}
				if strings.Contains(testo, NonSiSaDeiDati) != c.incerti {
					t.Errorf("incerti %v:\n%s", c.incerti, testo)
				}
				if c.id == "" {
					contieneTutto(t, testo, "inventato adesso")
				} else {
					contieneTutto(t, testo, "Id: "+c.id)
				}
				if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
					t.Fatal(err)
				}
				if u := p.ultimo(t); !aggiorna.IdValido(u.Id) || (c.id != "" && u.Id != c.id) {
					t.Errorf("%+v", u)
				}
			})
		}
	}
}

// Ogni rifiuto dice come se ne esce e non cambia niente, con e senza conferma.
func TestRicostruisciRifiuti(t *testing.T) {
	const buono = `{"formato":1,"massimo":"1.0.0","ultimo_scambio":{"esito":"","id":"","da":"","a":"","quando":"","messaggio":""}}`
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, p *prova)
		o       OpzioniRicostruisci
		dice    []string
	}{
		{"non root", func(_ *testing.T, p *prova) { p.a.èRoot = func() bool { return false } }, OpzioniRicostruisci{}, []string{ErrNonRoot.Error()}},
		{"servizi attivi", func(_ *testing.T, p *prova) {
			p.a.unitàAttive = func(context.Context) ([]string, error) { return []string{NomeServizio}, nil }
		}, OpzioniRicostruisci{}, []string{NomeServizio, "punto 1"}},
		{"systemd non risponde", func(_ *testing.T, p *prova) {
			p.a.unitàAttive = func(context.Context) ([]string, error) { return nil, errFinto }
		}, OpzioniRicostruisci{}, []string{"non riesco a sapere"}},
		{"stato buono", func(t *testing.T, p *prova) {
			scriviFile(t, p.a.fileStato, buono)
			if err := os.Chmod(p.a.fileStato, 0o644); err != nil {
				t.Fatal(err)
			}
		}, OpzioniRicostruisci{}, []string{"si legge"}},
		{"stato buono, ma solo per root", func(t *testing.T, p *prova) { scriviFile(t, p.a.fileStato, buono) }, OpzioniRicostruisci{}, []string{"chmod 0644"}},
		{"permessi", func(t *testing.T, p *prova) {
			if err := os.Chmod(p.a.fileStato, 0); err != nil {
				t.Fatal(err)
			}
		}, OpzioniRicostruisci{}, []string{"permessi"}},
		{"di una versione più nuova", func(t *testing.T, p *prova) {
			scriviFile(t, p.a.fileStato, strings.Replace(buono, `"formato":1`, `"formato":2`, 1))
			p.programmaFinto(t, "1.4.0", "1.4.0")
		}, OpzioniRicostruisci{}, []string{"più nuova", "1.4.0", ComandoRicostruisci}},
		{"di una versione più nuova che non risponde in tempo", func(t *testing.T, p *prova) {
			scriviFile(t, p.a.fileStato, strings.Replace(buono, `"formato":1`, `"formato":2`, 1))
			p.programmaFinto(t, "1.4.0", "1.4.0")
			p.a.versione = lentaSolo{p.a.versione, "1.4.0"}
		}, OpzioniRicostruisci{}, []string{"si riprova", "1.4.0"}},
		{"mai servito", func(t *testing.T, p *prova) {
			if err := os.Remove(p.a.fileStato); err != nil {
				t.Fatal(err)
			}
		}, OpzioniRicostruisci{}, []string{"Non è mai servito"}},
		{"richiesta rimasta", func(t *testing.T, p *prova) { p.scriviRichiesta(t, []byte("{}")) }, OpzioniRicostruisci{}, []string{"mv -nT "}},
		{"giornale fermo", func(t *testing.T, p *prova) { p.chiusa(t, idDiProva, "") }, OpzioniRicostruisci{}, []string{"giornale stato", giornale.Interrotta.String()}},
		{"current che non porta a niente", func(t *testing.T, p *prova) {
			if err := os.Remove(binarioDi(p.a.radice, "1.0.0")); err != nil {
				t.Fatal(err)
			}
		}, OpzioniRicostruisci{}, []string{"segue lo sviluppo"}},
		{"current con dentro un'altra versione", func(t *testing.T, p *prova) { p.programmaFinto(t, "1.0.0", "0.9.0") }, OpzioniRicostruisci{}, []string{"segue lo sviluppo"}},
		{"current vuoto", func(t *testing.T, p *prova) {
			if err := os.Truncate(binarioDi(p.a.radice, "1.0.0"), 0); err != nil {
				t.Fatal(err)
			}
		}, OpzioniRicostruisci{}, []string{"segue lo sviluppo"}},
		{"current con una cartella al posto del programma", func(t *testing.T, p *prova) {
			b := binarioDi(p.a.radice, "1.0.0")
			if err := errors.Join(os.Remove(b), os.Mkdir(b, 0o755)); err != nil {
				t.Fatal(err)
			}
			scriviFile(t, filepath.Join(b, "x"), "x")
		}, OpzioniRicostruisci{}, []string{"segue lo sviluppo"}},
		{"current non eseguibile", func(t *testing.T, p *prova) {
			if err := os.Chmod(binarioDi(p.a.radice, "1.0.0"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, OpzioniRicostruisci{}, []string{"segue lo sviluppo"}},
		{"massimo che non è una versione", nil, OpzioniRicostruisci{Massimo: "boh"}, []string{"non è una versione"}},
		{"massimo troppo basso", nil, OpzioniRicostruisci{Massimo: "0.9.0"}, []string{"più basso"}},
		{"dati da parte che non ci sono", nil, OpzioniRicostruisci{DatiDaParte: "media"}, []string{"non è fra i dati"}},
	} {
		for _, conferma := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/conferma=%v", c.nome, conferma), func(t *testing.T) {
				p := daRicostruire(t)
				scriviFile(t, p.a.fileStato, "{")
				if c.prepara != nil {
					c.prepara(t, p)
				}
				elenco := func() string {
					var b strings.Builder
					voci, err := os.ReadDir(p.a.cartellaStato)
					if err != nil {
						t.Fatal(err)
					}
					for _, e := range voci {
						fi, err := e.Info()
						if err != nil {
							t.Fatal(err)
						}
						fmt.Fprintln(&b, e.Name(), fi.Size(), fi.ModTime().UnixNano())
					}
					return b.String()
				}
				prima, dati := elenco(), foto(t, p.a.cartellaDati)
				o := c.o
				o.Conferma = conferma
				testo, err := p.ricostruisci(o)
				if err == nil || testo != "" {
					t.Fatalf("%v\n%s", err, testo)
				}
				contieneTutto(t, err.Error(), c.dice...)
				if prima != elenco() || !uguali(dati, foto(t, p.a.cartellaDati)) {
					t.Error("è cambiato qualcosa")
				}
			})
		}
	}
}

// Il comando per spostare la richiesta la porta fuori dalla cartella guardata, e poi si va avanti.
func TestRicostruisciRichiestaSpostata(t *testing.T) {
	p := daRicostruire(t)
	scriviFile(t, p.a.fileStato, "{")
	p.scriviRichiesta(t, []byte("{}"))
	_, err := p.ricostruisci(OpzioniRicostruisci{})
	if err == nil {
		t.Fatal("accettata")
	}
	_, dopo, _ := strings.Cut(err.Error(), "mv -nT ")
	riga, _, _ := strings.Cut(dopo, "\n")
	da, a, ok := strings.Cut(riga, " ")
	if !ok || da != filepath.Join(p.a.cartellaRichiesta, NomeRichiesta) || filepath.Dir(a) != p.a.cartellaStato {
		t.Fatalf("%q", riga)
	}
	if err := os.Rename(da, a); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
		t.Fatal(err)
	}
}

// Ogni lucchetto tenuto da qualcun altro ferma il comando.
func TestRicostruisciLucchetti(t *testing.T) {
	for _, c := range []struct {
		nome   string
		prendi func(p *prova) (func(), error)
	}{
		{"aiutante", func(p *prova) (func(), error) { return p.a.prendiLucchetto() }},
		{"giornale", func(p *prova) (func(), error) {
			l, err := giornale.Prendi(p.a.cartellaDati)
			return func() { _ = l.Rilascia() }, err
		}},
		{"aggiornamento", func(p *prova) (func(), error) {
			l, err := giornale.PrendiAggiornamento(p.a.cartellaDati)
			return func() { _ = l.Rilascia() }, err
		}},
		{"serve", func(p *prova) (func(), error) {
			l, err := giornale.TieniServe(p.a.cartellaDati)
			return func() { _ = l.Rilascia() }, err
		}},
	} {
		p := daRicostruire(t)
		scriviFile(t, p.a.fileStato, "{")
		libera, err := c.prendi(p)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err == nil || !strings.Contains(err.Error(), "sta ancora lavorando") || len(p.rovinati(t)) != 0 {
			t.Errorf("%s: %v", c.nome, err)
		}
		libera()
		if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
			t.Errorf("%s, dopo: %v", c.nome, err)
		}
	}
}

// Quello che non è un file normale si mette da parte senza seguirlo, e un nome già preso non si sovrascrive.
func TestRicostruisciNonSovrascrive(t *testing.T) {
	p := daRicostruire(t)
	fuori := filepath.Join(t.TempDir(), "fuori")
	const altro = `{"massimo":"9.0.0"`
	scriviFile(t, fuori, altro)
	if err := os.Symlink(fuori, p.a.fileStato); err != nil {
		t.Fatal(err)
	}
	scriviFile(t, p.fileRegistro(), "{")
	timbro := p.a.adesso().UTC().Format(FormatoTimbroMessiDaParte)
	for _, n := range []string{p.a.fileStato, p.fileRegistro()} {
		scriviFile(t, n+segnoRovinato+timbro, "di prima")
		scriviFile(t, n+segnoRovinato+timbro+"-2", "di prima")
	}
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
		t.Fatal(err)
	}
	if r := p.rovinati(t); len(r) != 6 {
		t.Fatalf("%v", r)
	}
	for _, n := range []string{p.a.fileStato, p.fileRegistro()} {
		for _, s := range []string{"", "-2"} {
			if b, err := os.ReadFile(n + segnoRovinato + timbro + s); err != nil || string(b) != "di prima" {
				t.Errorf("%q %v", b, err)
			}
		}
	}
	if d, err := os.Readlink(p.a.fileStato + segnoRovinato + timbro + "-3"); err != nil || d != fuori {
		t.Errorf("%q %v", d, err)
	}
	if b, err := os.ReadFile(fuori); err != nil || string(b) != altro {
		t.Errorf("%q %v", b, err)
	}
	if s, _, err := aggiorna.LeggiStato(p.a.fileStato); err != nil || s.Massimo != "1.0.0" {
		t.Errorf("massimo preso da un file di un altro: %+v %v", s, err)
	}
	if _, err := os.Lstat(p.fileRegistro()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("registro: %v", err)
	}
}

// Un valore letto male nel file rovinato non deve bloccare gli aggiornamenti per sempre.
func TestRicostruisciMassimo(t *testing.T) {
	for _, c := range []struct{ rotto, chiesto, vuole string }{
		{`{"massimo":"0.5.0"`, "", "1.0.0"},
		{`{"massimo":"9.0.0"`, "", "9.0.0"},
		{`{"massimo":"9.0.0"`, "1.0.0", "1.0.0"},
		{`{"massimo":"boh"`, "", "1.0.0"},
		{`{`, "1.2.0", "1.2.0"},
		// Un esito con un bit rovinato, e nessuna versione più nuova che possa averlo scritto.
		{`{"formato":1,"massimo":"1.0.0","ultimo_scambio":{"esito":"riuscitp","id":"","da":"","a":"","quando":"","messaggio":""}}`, "", "1.0.0"},
		{`{"formato":1,"massimo":"9.0.0","ultimo_scambio":{"esito":"riuscitp","id":"","da":"","a":"","quando":"","messaggio":""}}`, "1.0.0", "1.0.0"},
	} {
		p := daRicostruire(t)
		scriviFile(t, p.a.fileStato, c.rotto)
		if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true, Massimo: c.chiesto}); err != nil {
			t.Fatal(err)
		}
		if s, _, err := aggiorna.LeggiStato(p.a.fileStato); err != nil || s.Massimo != c.vuole {
			t.Errorf("%+v: %q %v", c, s.Massimo, err)
		}
	}
}

// Un gruppo solo di dati messi da parte finisce nello stato; con più di uno decide il tecnico.
func TestRicostruisciDatiDaParte(t *testing.T) {
	p := daRicostruire(t)
	scriviFile(t, p.a.fileStato, "{")
	dopo := PrefissoDopo + idDiProva + "-20261201T210000Z"
	scriviFile(t, filepath.Join(p.a.cartellaDati, dopo+"-wal"), "x") // anche solo un vicino
	testo, err := p.ricostruisci(OpzioniRicostruisci{})
	if err != nil {
		t.Fatal(err)
	}
	contieneTutto(t, testo, "Da ricordare: "+dopo+".")
	messi := filepath.Join(CartellaMessiDaParte, "20261202-210000-"+idFermo)
	scriviFile(t, filepath.Join(p.a.cartellaDati, messi, NomeDatabase), strings.Repeat("x", 3<<20))
	if _, err = p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err == nil {
		t.Fatal("due gruppi: non si sceglie da soli")
	}
	contieneTutto(t, err.Error(), dopo, messi, "01/12/2026", "3 MB", "-dati-da-parte")
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true, DatiDaParte: messi}); err != nil {
		t.Fatal(err)
	}
	if u := p.ultimo(t); u.DatiNuovi != filepath.Join(p.a.cartellaDati, messi) {
		t.Errorf("%+v", u)
	}
}

// Senza corrente a ogni passo: il comando si rilancia e finisce, e i file rovinati ci sono ancora.
func TestRicostruisciSpento(t *testing.T) {
	for passo := 1; ; passo++ {
		p := daRicostruire(t)
		scriviFile(t, p.a.fileStato, `{"massimo":"1.2.0"`)
		p.chiusa(t, idDiProva, giornale.EsitoRiuscita)
		messi := filepath.Join(p.a.cartellaDati, CartellaMessiDaParte, "20261202-210000-"+idFermo)
		scriviFile(t, filepath.Join(messi, NomeDatabase), "x")
		scriviFile(t, filepath.Join(p.a.cartellaStato, ".stato-1.tmp"), "{") // una scrittura mai finita dello stato nuovo
		scriviFile(t, p.fileRegistro(), "registro rotto")
		vero, n := fsyncDellaCartella, 0
		fsyncDellaCartella = func(d string) error { // dopo radice e richieste, uno per ogni rinomina
			if n++; n == passo {
				panic(blackout{})
			}
			return vero(d)
		}
		rinomina := p.a.rinominaIn
		p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
			if n++; n == passo {
				panic(blackout{})
			}
			return rinomina(dfdDa, da, dfdA, a)
		}
		spento := func() (spento bool) {
			defer func() {
				fsyncDellaCartella, p.a.rinominaIn = vero, rinomina
				if x := recover(); x != nil {
					if _, spento = x.(blackout); !spento {
						panic(x)
					}
				}
			}()
			if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
				t.Fatal(err)
			}
			return false
		}()
		if spento {
			if _, _, err := aggiorna.LeggiStato(p.a.fileStato); err == nil {
				if _, err := os.Lstat(p.a.fileStato); err == nil {
					t.Fatalf("passo %d: lo stato si legge già", passo)
				}
			}
			if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
				t.Fatalf("passo %d: %v", passo, err)
			}
		}
		contenuti := map[string]bool{}
		for _, f := range p.rovinati(t) {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			contenuti[string(b)] = true
		}
		s, _, err := aggiorna.LeggiStato(p.a.fileStato)
		if u := s.UltimoScambio; err != nil || len(contenuti) != 2 || s.Massimo != "1.2.0" || u.Esito != aggiorna.EsitoFallito || u.Id != idDiProva || u.A != "1.0.0" || u.DatiNuovi != messi {
			t.Fatalf("passo %d: %v, %+v %v", passo, contenuti, s, err)
		}
		if !spento {
			if passo != 7 {
				t.Errorf("passi visti: %d", passo-1)
			}
			return
		}
	}
}

// Stato ricostruito con un id nuovo, giornale chiuso o risolto a mano, e la richiesta di prima rimessa lì: non si esegue.
func TestRicostruisciRichiestaVecchia(t *testing.T) {
	for _, torna := range []bool{false, true} {
		for _, chiusura := range []string{"chiuso", "risolto"} {
			for _, reg := range []string{"assente", "rotto", "stesso id"} {
				for _, riprendi := range []bool{false, true} {
					t.Run(fmt.Sprintf("torna=%v/%s/registro %s/riprendi=%v", torna, chiusura, reg, riprendi), func(t *testing.T) {
						p := comandoInAttesa(t, torna)
						if chiusura == "chiuso" {
							if err := p.op.Fine(giornale.EsitoFallitaConRitorno, "x"); err != nil {
								t.Fatal(err)
							}
						}
						p.muori()
						if chiusura == "risolto" {
							l, err := giornale.Prendi(p.a.cartellaDati)
							if err != nil {
								t.Fatal(err)
							}
							if _, err := giornale.Risolvi(l, clock.Sistema{}, "prova"); err != nil {
								t.Fatal(err)
							}
							_ = l.Rilascia()
						}
						if err := os.Remove(p.a.fileStato); err != nil && !errors.Is(err, fs.ErrNotExist) {
							t.Fatal(err)
						}
						c, err := aggiorna.Corrente(p.a.radice)
						if err != nil {
							t.Fatal(err)
						}
						if err := aggiorna.ScriviRicostruito(p.a.fileStato, "1.3.0", aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idRicostruito, A: c.String(),
							Quando: oraDiProva(t), Messaggio: aggiorna.InizioStatoRicostruito + "prova"}); err != nil {
							t.Fatal(err)
						}
						if err := os.Remove(p.fileRegistro()); err != nil && !errors.Is(err, fs.ErrNotExist) {
							t.Fatal(err)
						}
						switch reg {
						case "rotto":
							scriviFile(t, p.fileRegistro(), "{")
						case "stesso id":
							p.nelRegistro(t, registro{Id: p.id, Fase: faseCominciata})
						}
						if riprendi {
							p.scriviRichiesta(t, richiestaInByte(t, ripresaDi(p.id)))
						} else {
							p.scrivi()
						}
						dati, radice := foto(t, p.a.cartellaDati), foto(t, p.a.radice)
						prima := foto(t, p.a.cartellaStato)
						esito, err := p.a.esegui(context.Background())
						if esito != "" || err == nil || len(p.chiamate) != 0 || !uguali(dati, foto(t, p.a.cartellaDati)) || !uguali(radice, foto(t, p.a.radice)) {
							t.Fatalf("toccato: %q %v %v", esito, err, p.chiamate)
						}
						dopo := foto(t, p.a.cartellaStato)
						for _, m := range []map[string]string{prima, dopo} { // il segno del tentativo di ripresa si scrive sempre
							delete(m, NomeRipresa)
							delete(m, NomeLucchetto)
						}
						if !uguali(prima, dopo) {
							t.Errorf("nella cartella dell'aiutante: %v, era %v", dopo, prima)
						}
						p.richiestaTolta(t)
					})
				}
			}
		}
	}
}

// Il lucchetto dell'aiutante che manca non si crea per guardare, ma mentre si scrive c'è ed è tenuto.
func TestRicostruisciLucchettoCheManca(t *testing.T) {
	p := daRicostruire(t)
	scriviFile(t, p.a.fileStato, "{")
	lucchetto := filepath.Join(p.a.cartellaStato, NomeLucchetto)
	if _, err := p.ricostruisci(OpzioniRicostruisci{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(lucchetto); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("creato solo per guardare: %v", err)
	}
	visto := false
	p.a.rinominaIn = func(dfdDa int, da string, dfdA int, a string) error {
		_, err := p.a.prendiLucchetto()
		visto = errors.Is(err, ErrOccupato)
		return rinominaSenzaSovrascrivereIn(dfdDa, da, dfdA, a)
	}
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil || !visto {
		t.Errorf("%v, tenuto %v", err, visto)
	}
}

// lentaSolo fa scadere il tempo alla sola versione v.
type lentaSolo struct {
	ControlloVersione
	v string
}

func (l lentaSolo) Controlla(ctx context.Context, binario, attesa, capacita string, u Utente) error {
	if attesa == l.v {
		return rifiutoVersione{"tempo scaduto", ErrTempoVersione}
	}
	return l.ControlloVersione.Controlla(ctx, binario, attesa, capacita, u)
}

// Una versione più nuova che non c'è per intero non può leggere lo stato al posto nostro: si ricostruisce.
func TestRicostruisciVersioneNuovaAMetà(t *testing.T) {
	for nome, prepara := range map[string]func(t *testing.T, p *prova){
		"vuota":         func(t *testing.T, p *prova) { scriviFile(t, binarioDi(p.a.radice, "1.4.0"), "") },
		"dice un'altra": func(t *testing.T, p *prova) { p.programmaFinto(t, "1.4.0", "1.3.0") },
		"una cartella":  func(t *testing.T, p *prova) { scriviFile(t, filepath.Join(binarioDi(p.a.radice, "1.4.0"), "x"), "x") },
	} {
		t.Run(nome, func(t *testing.T) {
			p := daRicostruire(t)
			scriviFile(t, p.a.fileStato, `{"formato":2,"massimo":"1.4.0","ultimo_scambio":{"esito":"","id":"","da":"","a":"","quando":"","messaggio":""}}`)
			prepara(t, p)
			if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true}); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Il massimo confermato è lo stesso dopo uno spegnimento, anche con un file rovinato più vecchio: si vede già prima della conferma.
func TestRicostruisciMassimoDiPrima(t *testing.T) {
	p := daRicostruire(t)
	scriviFile(t, p.a.fileStato+segnoRovinato+"20260101-100000", `{"massimo":"9.0.0"`)
	scriviFile(t, p.a.fileStato, `{"massimo":"1.3.0"`)
	testo, err := p.ricostruisci(OpzioniRicostruisci{})
	if err != nil {
		t.Fatal(err)
	}
	contieneTutto(t, testo, "mai installata: 9.0.0", "si corregge con -massimo")
	if _, err := p.ricostruisci(OpzioniRicostruisci{Conferma: true, Massimo: "1.3.0"}); err != nil {
		t.Fatal(err)
	}
	if s, _, err := aggiorna.LeggiStato(p.a.fileStato); err != nil || s.Massimo != "1.3.0" {
		t.Errorf("%+v %v", s, err)
	}
}
