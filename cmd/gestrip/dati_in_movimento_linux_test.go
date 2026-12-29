//go:build linux

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/importer"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// «dati-in-movimento» (slice 274) visto dai comandi, da serve e dalla pagina.

// Le eccezioni vere di serve contro la tabella con cui le prove di internal/scambio giudicano, a ogni passo dei tre giri, chi
// può partire. Con «dati-in-movimento» non parte nessuno.
func TestChiParteDuranteIGiri(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "scambio", "testdata", "chi-parte.json"))
	must(t, err)
	var tabella map[string]map[string][]string
	must(t, json.Unmarshal(b, &tabella))
	esiti := []string{"", aggiorna.EsitoRiuscito, aggiorna.EsitoFallito, aggiorna.EsitoFallitoPrima, aggiorna.EsitoDatiInMovimento,
		aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato, aggiorna.EsitoRientroInCorso, aggiorna.EsitoRientrato}
	for operazione, passi := range map[string][]string{operazioneAggiornamento: passiAggiornamento, operazioneTornaIndietro: passiTornaIndietro} {
		if len(tabella[operazione]) != len(esiti) {
			t.Fatalf("%s: %d esiti nella tabella, voluti %d", operazione, len(tabella[operazione]), len(esiti))
		}
		for _, esito := range esiti {
			ruoli, ok := tabella[operazione][esito]
			if !ok {
				t.Fatalf("%s: manca «%s»", operazione, esito)
			}
			dati, fileStato := t.TempDir(), filepath.Join(t.TempDir(), "stato.json")
			sc := aggiorna.Scambio{Esito: esito, Id: idTorna, Da: "1.4.0", A: "1.5.0", Quando: oraChiusa}
			if esito == "" { // lo stato parla di un'altra operazione
				sc.Esito, sc.Id = aggiorna.EsitoFallito, strings.Repeat("9", 32)
			}
			if esito == aggiorna.EsitoDatiInMovimento {
				sc.DatiNuovi = "/x/y"
			}
			must(t, aggiorna.RegistraScambio(fileStato, sc))
			func() {
				l, err := giornale.Prendi(dati)
				must(t, err)
				defer func() { _ = l.Rilascia() }()
				op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazione, "1.4.0", "1.5.0", idTorna, passi)
				must(t, err)
				must(t, op.Passo(2))
				la, err := giornale.PrendiAggiornamento(dati)
				must(t, err)
				defer func() { _ = la.Rilascia() }()
				for ruolo, programma := range map[string]string{"partenza": "1.4.0", "arrivo": "1.5.0"} {
					vale, _ := eccezioneDellAggiornamento(giornale.Leggi(dati), programma, fileStato)
					if vale != slices.Contains(ruoli, ruolo) {
						t.Errorf("%s, «%s»: la versione di %s parte %v, la tabella dice %v", operazione, esito, ruolo, vale, ruoli)
					}
					if err := controllaGiornaleCon(filepath.Join(dati, "gestrip.db"), io.Discard, programma, fileStato); (err == nil) != vale {
						t.Errorf("%s, «%s», %s: serve %v", operazione, esito, ruolo, err)
					}
				}
			}()
		}
	}
}

// inMovimento scrive «dati-in-movimento» per l'operazione id.
func inMovimento(t *testing.T, file, id, riferimento, posto string) {
	t.Helper()
	must(t, aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: id, Da: "1.4.0", A: "1.5.0",
		Quando: oraChiusa, Messaggio: "prova", DatiNuovi: posto, Riferimento: riferimento}))
}

// «dati-in-movimento» non è un esito: si aspetta quello dopo, anche se viene dopo un «ritorno-in-corso»; rimasto lì, l'attesa
// scade e il messaggio dice dove possono essere i dati, non che il database è al suo posto.
func TestAttesaConDatiInMovimento(t *testing.T) {
	const posto = "/var/lib/gestrip/da-parte"
	for _, prima := range []string{"", aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRientroInCorso} {
		for _, poi := range []string{"", aggiorna.EsitoRitornoInCorso, aggiorna.EsitoRitornato} {
			t.Run(fmt.Sprintf("prima «%s», poi «%s»", prima, poi), func(t *testing.T) {
				p := nuovaProvaAggiorna(t)
				giro := 0
				p.a.aspetta = func(context.Context, time.Duration) bool {
					p.trascorso += time.Minute
					switch giro++; giro {
					case 1:
						p.leggiRichiesta(t)
						if prima != "" {
							registraConDati(t, p.fileStato, prima, "prova", datiNuoviDiProva)
						}
					case 2:
						inMovimento(t, p.fileStato, idAggiorna, "", posto)
					case 3:
						if s := giornale.Leggi(p.dati).Stato; s != giornale.InCorso {
							t.Errorf("giornale chiuso: %v", s)
						}
						if poi != "" {
							registraConDati(t, p.fileStato, poi, "prova", datiNuoviDiProva)
						}
					}
					return giro < 500
				}
				_, err := p.esegui()
				if poi == aggiorna.EsitoRitornato {
					if codiceAggiorna(err) != uscitaNienteCambiato || giro != 3 {
						t.Fatalf("%v, giri %d", err, giro)
					}
					return
				}
				if codiceAggiorna(err) != uscitaFermo || giornale.Leggi(p.dati).Stato != giornale.FallitaSenzaRitorno {
					t.Fatalf("%v", err)
				}
				fermo := strings.Contains(err.Error(), "non si sa quale database è al suo posto") && strings.Contains(err.Error(), posto) &&
					strings.Contains(err.Error(), "Non cancellare niente")
				if fermo != (poi == "") || strings.Contains(err.Error(), "aveva già rimesso il database") != (poi != "") ||
					strings.Contains(err.Error(), "stava rimettendo la versione attuale") {
					t.Errorf("messaggio: %v", err)
				}
			})
		}
	}
}

// risolviOperazione lascia nel giornale di dati l'operazione id interrotta e risolta a mano.
func risolviOperazione(t *testing.T, dati, id string) {
	t.Helper()
	l, err := giornale.Prendi(dati)
	must(t, err)
	_, err = giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneAggiornamento, "1.4.0", "1.5.0", id, passiAggiornamento)
	must(t, errors.Join(err, l.Rilascia()))
	l, err = giornale.Prendi(dati)
	must(t, err)
	_, err = giornale.Risolvi(l, clock.NuovoFinto(oraChiusa), "controllato")
	must(t, errors.Join(err, l.Rilascia()))
}

const idFermato = "77777777777777777777777777777777"

// aggiorna: rifiuto prima del backup e del giornale, stato intatto; dopo la risoluzione di quell'operazione (e solo di quella)
// arriva in fondo.
func TestAggiornaConDatiInMovimento(t *testing.T) {
	for _, c := range []struct {
		nome    string
		risolta string
		passa   bool
	}{{"non risolta", "", false}, {"risolta un'altra", strings.Repeat("5", 32), false}, {"risolta", idFermato, true}} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			inMovimento(t, p.fileStato, idFermato, "", "/x/da-parte")
			if c.risolta != "" {
				risolviOperazione(t, p.dati, c.risolta)
			}
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				p.leggiRichiesta(t)
				p.scambia(t, "1.5.0")
				registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
			}
			stato, err := os.ReadFile(p.fileStato)
			must(t, err)
			giornalePrima, _ := os.ReadFile(filepath.Join(p.dati, giornale.NomeGiornale))
			_, err = p.esegui()
			if c.passa {
				if err != nil || giornale.Leggi(p.dati).Stato != giornale.Riuscita {
					t.Fatal(err)
				}
				return
			}
			if codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "erve il tecnico") ||
				!strings.Contains(err.Error(), "/x/da-parte") || !strings.Contains(err.Error(), "Non ho toccato niente") {
				t.Fatalf("%v", err)
			}
			dopo, _ := os.ReadFile(p.fileStato)
			giornaleDopo, _ := os.ReadFile(filepath.Join(p.dati, giornale.NomeGiornale))
			if len(p.eventi) != 0 || !bytes.Equal(stato, dopo) || !bytes.Equal(giornalePrima, giornaleDopo) {
				t.Errorf("toccato qualcosa: %v", p.eventi)
			}
		})
	}
}

// torna-indietro: lo stesso non si riprova mai, neanche risolto; con quello di un'altra operazione vale il rifiuto di tutti.
func TestTornaIndietroConDatiInMovimento(t *testing.T) {
	for _, c := range []struct{ nome, riferimento, dice string }{
		{"lo stesso", idAggiorna, "Il torna-indietro non si riprova, serve il tecnico"},
		{"un altro", strings.Repeat("5", 32), "Serve il tecnico: finché non ha controllato e risolto"},
	} {
		for _, risolto := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, risolto=%v", c.nome, risolto), func(t *testing.T) {
				p := nuovaProvaTorna(t)
				inMovimento(t, p.fileStato, idFermato, c.riferimento, "/x/da-parte")
				if risolto {
					// Il tecnico ha risolto e rimesso nel giornale l'aggiornamento riuscito: resta la risoluzione nello storico.
					buono, err := os.ReadFile(filepath.Join(p.dati, giornale.NomeGiornale))
					must(t, err)
					risolviOperazione(t, p.dati, idFermato)
					must(t, os.Rename(filepath.Join(p.dati, giornale.NomeGiornale), filepath.Join(p.dati, "giornale-storico-20991231-000000.json")))
					must(t, os.WriteFile(filepath.Join(p.dati, giornale.NomeGiornale), buono, 0o600))
				}
				stato, err := os.ReadFile(p.fileStato)
				must(t, err)
				_, err = p.torna("TORNA-INDIETRO", true)
				var d *decadenza
				if !errors.As(err, &d) || !strings.Contains(err.Error(), "/x/da-parte") {
					t.Fatalf("%v", err)
				}
				if dice := strings.Contains(err.Error(), c.dice); dice == (risolto && c.riferimento != idAggiorna) {
					t.Errorf("%v", err)
				}
				if dopo, _ := os.ReadFile(p.fileStato); !bytes.Equal(stato, dopo) || len(p.eventi) != 0 {
					t.Errorf("toccato qualcosa: %v", p.eventi)
				}
				giornaleDellAggiornamento(t, p)
			})
		}
	}
}

// import e restore: rifiuto senza creare niente; dopo la risoluzione, o con uno stato che non c'è o non si legge, si va avanti
// (qui fino all'errore degli argomenti finti).
func TestImportERestoreConDatiInMovimento(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, dati, stato string)
		rifiuta bool
		avviso  bool
	}{
		{"nessuno stato", func(*testing.T, string, string) {}, false, false},
		{"non risolta", func(t *testing.T, _, stato string) { inMovimento(t, stato, idFermato, "", "/x/da-parte") }, true, false},
		{"risolta", func(t *testing.T, dati, stato string) {
			inMovimento(t, stato, idFermato, "", "/x/da-parte")
			risolviOperazione(t, dati, idFermato)
		}, false, false},
		{"stato illeggibile", func(t *testing.T, _, stato string) { must(t, os.WriteFile(stato, []byte("{"), 0o600)) }, false, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			dati, nuova := t.TempDir(), filepath.Join(t.TempDir(), "nuova")
			stato := filepath.Join(t.TempDir(), "stato.json")
			vecchiDati, vecchioStato := datiDellaMacchina, statoDellaMacchina
			datiDellaMacchina, statoDellaMacchina = dati, stato
			t.Cleanup(func() { datiDellaMacchina, statoDellaMacchina = vecchiDati, vecchioStato })
			c.prepara(t, dati, stato)
			for nome, f := range map[string]func(io.Writer) error{
				"restore": func(w io.Writer) error {
					return ripristina(context.Background(), opzioniRipristino{Archivio: filepath.Join(dati, "manca.tar.age"), Cartella: nuova},
						io.Discard, strings.NewReader(""), w)
				},
				"import": func(w io.Writer) error {
					_, err := importa(context.Background(), opzioniImport{Opzioni: importer.Opzioni{Destinazione: nuova}, SenzaVolumeCifrato: true}, w)
					return err
				},
			} {
				var avvisi bytes.Buffer
				err := f(&avvisi)
				if err == nil || strings.Contains(err.Error(), "dati-in-movimento") != c.rifiuta {
					t.Errorf("%s: %v", nome, err)
				}
				if c.rifiuta && (!strings.Contains(err.Error(), "/x/da-parte") || !strings.Contains(err.Error(), "Non ho toccato niente")) {
					t.Errorf("%s: %v", nome, err)
				}
				if strings.Contains(avvisi.String(), "file di stato dell'aiutante non si legge") != c.avviso {
					t.Errorf("%s: avvisi %q", nome, avvisi.String())
				}
				if _, err := os.Lstat(nuova); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s: destinazione creata", nome)
				}
			}
		})
	}
}

// La console dopo un rientro fermato con il cambio di versione incerto: il database è già al suo posto, a parte ci sono i media
// e il database provato. Con ogni altro «fallito» il messaggio di sempre.
func TestTornaIndietroRientroConCambioIncerto(t *testing.T) {
	for _, alPosto := range []bool{true, false} {
		p := nuovaProvaTorna(t)
		p.aiutante = func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			m := aggiorna.InizioCurrentIncerto + "rientro"
			if alPosto {
				m += ": " + aggiorna.NotaAttualeAlSuoPosto + ", ma current"
			}
			must(t, aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idTorna, Da: "1.5.0", A: "1.4.0",
				Quando: oraChiusa, Messaggio: m, DatiNuovi: datiMessiDiProva, Riferimento: idAggiorna}))
		}
		_, err := p.torna("TORNA-INDIETRO", true)
		if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), datiMessiDiProva) || !strings.Contains(err.Error(), "non cancellarli") {
			t.Fatalf("%v", err)
		}
		if strings.Contains(err.Error(), "è di nuovo al suo posto nella cartella dei dati. In") != alPosto ||
			strings.Contains(err.Error(), "ci sono solo i collegamenti dei media") != alPosto ||
			strings.Contains(err.Error(), scambio.CartellaPrimaProvata) != alPosto ||
			strings.Contains(err.Error(), "Il database e i media com'erano") == alPosto {
			t.Errorf("al posto %v: %v", alPosto, err)
		}
	}
}

func TestPaginaConDatiInMovimento(t *testing.T) {
	f := filepath.Join(t.TempDir(), "stato.json")
	inMovimento(t, f, idFermato, "", "/x/da-parte-che-non-c-è")
	if u := ultimoScambio(f); u.Esito != "spostamento dei dati in corso" || u.Da != "1.4.0" || u.A != "1.5.0" {
		t.Errorf("%+v", u)
	}
}
