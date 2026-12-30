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
	esiti := []string{"", aggiorna.EsitoRiuscito, aggiorna.EsitoFallito, aggiorna.EsitoFallitoPrima, aggiorna.EsitoCambioInCorso, aggiorna.EsitoProvaInCorso, aggiorna.EsitoDatiInMovimento,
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
					strings.Contains(err.Error(), "Non cancellare niente") && strings.Contains(err.Error(), "Possono anche non essere stati ancora spostati")
				if fermo != (poi == "") || strings.Contains(err.Error(), "aveva già rimesso il database") != (poi != "") ||
					strings.Contains(err.Error(), "stava rimettendo la versione attuale") {
					t.Errorf("messaggio: %v", err)
				}
			})
		}
	}
}

// «cambio-in-corso» e «prova-in-corso» (slice 283) non sono esiti: si aspetta quello dopo; rimasti lì, l'attesa scade senza parlare di
// dati spostati.
func TestAttesaConCambioEProvaInCorso(t *testing.T) {
	for _, poi := range []string{aggiorna.EsitoRiuscito, aggiorna.EsitoFallitoPrima, ""} {
		p := nuovaProvaAggiorna(t)
		giro := 0
		p.a.aspetta = func(context.Context, time.Duration) bool {
			p.trascorso += time.Minute
			switch giro++; {
			case giro == 1:
				p.leggiRichiesta(t)
				registraEsito(t, p.fileStato, aggiorna.EsitoCambioInCorso, idAggiorna, "prova")
			case giro == 2:
				registraEsito(t, p.fileStato, aggiorna.EsitoProvaInCorso, idAggiorna, "prova")
			case giro == 3:
				if s := giornale.Leggi(p.dati).Stato; s != giornale.InCorso {
					t.Errorf("giornale chiuso: %v", s)
				}
				if poi == aggiorna.EsitoRiuscito {
					p.scambia(t, "1.5.0")
				}
				if poi != "" {
					registraEsito(t, p.fileStato, poi, idAggiorna, "prova")
				}
			}
			return giro < 500
		}
		_, err := p.esegui()
		s := giornale.Leggi(p.dati).Stato
		switch poi {
		case aggiorna.EsitoRiuscito:
			if err != nil || s != giornale.Riuscita || giro != 3 {
				t.Errorf("%v, giornale %v, giri %d", err, s, giro)
			}
		case aggiorna.EsitoFallitoPrima:
			if codiceAggiorna(err) != uscitaNienteCambiato || s != giornale.FallitaConRitorno || giro != 3 {
				t.Errorf("%v, giornale %v, giri %d", err, s, giro)
			}
		default:
			if codiceAggiorna(err) != uscitaFermo || s != giornale.FallitaSenzaRitorno || strings.Contains(err.Error(), "database") {
				t.Errorf("%v, giornale %v", err, s)
			}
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
			if codiceAggiorna(err) != uscitaNienteCambiato || !strings.Contains(err.Error(), "erve chi ti aiuta con GestRip") ||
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
		{"lo stesso", idAggiorna, "Il torna-indietro non si riprova, serve chi ti aiuta con GestRip"},
		{"un altro", strings.Repeat("5", 32), "Serve chi ti aiuta con GestRip: finché non ha controllato e risolto"},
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
				if !errors.As(err, &d) || !strings.Contains(err.Error(), "/x/da-parte") ||
					(!risolto || c.riferimento == idAggiorna) && !strings.Contains(err.Error(), "possono anche non essere stati ancora spostati") {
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

// import: rifiuto senza creare niente; restore: solo un avviso (D-271), scrive in una cartella nuova. Dopo la risoluzione, o con
// uno stato che non c'è o non si legge, si va avanti tutti e due (qui fino all'errore degli argomenti finti).
func TestImportERestoreConDatiInMovimento(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, dati, stato string)
		ferma   bool // l'operazione non è risolta
		avviso  bool // lo stato non si legge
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
			macchinaDiProva(t, dati, stato)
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
				if err == nil {
					t.Fatalf("%s: senza errore", nome)
				}
				dove := map[bool]string{true: avvisi.String(), false: err.Error()}
				restore := nome == "restore"
				if strings.Contains(dove[restore], "dati-in-movimento") != c.ferma || strings.Contains(dove[!restore], "dati-in-movimento") {
					t.Errorf("%s: %v, avvisi %q", nome, err, avvisi.String())
				}
				if c.ferma && (!strings.Contains(dove[restore], "/x/da-parte") ||
					!strings.Contains(dove[restore], map[bool]string{true: "Il ripristino va avanti lo stesso", false: "Non ho toccato niente"}[restore])) {
					t.Errorf("%s: %v, avvisi %q", nome, err, avvisi.String())
				}
				if strings.Contains(avvisi.String(), "il file di stato dell'aiutante "+stato+" non si legge") != c.avviso ||
					strings.Contains(avvisi.String(), "non va cancellato") != c.avviso {
					t.Errorf("%s: avvisi %q", nome, avvisi.String())
				}
				if _, err := os.Lstat(nuova); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("%s: destinazione creata", nome)
				}
			}
		})
	}
}

// macchinaDiProva mette la cartella dei dati e lo stato della macchina, per import e restore, su quelli di prova.
func macchinaDiProva(t *testing.T, dati, stato string) {
	t.Helper()
	vecchiDati, vecchioStato := datiDellaMacchina, statoDellaMacchina
	datiDellaMacchina, statoDellaMacchina = dati, stato
	t.Cleanup(func() { datiDellaMacchina, statoDellaMacchina = vecchiDati, vecchioStato })
}

// La procedura di deploy/README.md dall'inizio alla fine, con i comandi veri: dati in movimento, restore in una cartella nuova,
// scambio delle cartelle, risolvi sulla cartella di prima (anche già spostata), copia di giornale.json e del suo storico,
// conferma del ripristino, aggiornamento. Senza la copia l'aggiornamento resta fermo e il rifiuto dice che cosa copiare.
// L'aiutante è finto ma fa lo stesso controllo di quello vero (scambio.DatiInMovimento).
func TestAggiornamentoDopoUnRipristino(t *testing.T) {
	_, archivio, chiave := archivioConCanaliAccesi(t)
	for _, c := range []struct {
		nome                         string
		risolviDopo, conCopia, altra bool
	}{
		{"risolta dopo lo scambio delle cartelle", true, true, false},
		{"risolta prima dello scambio delle cartelle", false, true, false},
		{"risolta, poi un'altra operazione interrotta e risolta", false, true, true},
		{"senza la copia", true, false, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			macchinaDiProva(t, p.dati, p.fileStato)
			// L'aggiornamento di prima, rimasto fermo.
			l, err := giornale.Prendi(p.dati)
			must(t, err)
			_, err = giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneAggiornamento, "1.4.0", "1.5.0", idFermato, passiAggiornamento)
			must(t, errors.Join(err, l.Rilascia()))
			inMovimento(t, p.fileStato, idFermato, "", "/x/da-parte")
			if _, err := p.esegui(); err == nil {
				t.Fatal("aggiornamento accettato con il giornale fermo")
			}

			sopra := t.TempDir()
			prima, nuova := filepath.Join(sopra, "gestrip-prima"), filepath.Join(sopra, "gestrip")
			risolvi := func(dati string) {
				o, err := opzioniDiGiornale([]string{"risolvi", "-db", filepath.Join(dati, "gestrip.db"), "-conferma", "RISOLTO"})
				must(t, err)
				must(t, comandoGiornale(o, io.Discard, clock.NuovoFinto(oraChiusa)))
			}
			if !c.risolviDopo {
				risolvi(p.dati)
			}
			if c.altra { // archivia la risoluzione, e il suo messaggio nomina l'operazione di prima
				l, err := giornale.Prendi(p.dati)
				must(t, err)
				op, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneAggiornamento, "1.4.0", "1.5.0",
					strings.Repeat("e", 32), passiAggiornamento)
				must(t, err)
				must(t, op.Fine(giornale.EsitoFallitaSenzaRitorno, "c'era già l'operazione id "+idFermato))
				must(t, l.Rilascia())
				risolvi(p.dati)
			}
			var avvisi bytes.Buffer
			must(t, ripristina(context.Background(), opzioniRipristino{Archivio: archivio, Chiave: chiave, Cartella: nuova}, io.Discard, nil, &avvisi))
			if strings.Contains(avvisi.String(), "dati-in-movimento") != c.risolviDopo {
				t.Errorf("avvisi del ripristino: %q", avvisi.String())
			}
			must(t, os.Rename(p.dati, prima))
			must(t, os.Rename(nuova, p.dati))
			must(t, os.Mkdir(p.cartella, 0o700))
			if c.risolviDopo {
				risolvi(prima)
			}
			if c.conCopia {
				// Le ricerche che il tecnico fa a mano con la procedura, e lo storico nominato da giornale.json.
				storico := trovaNelGiornale(t, prima, `"id": "`+idFermato+`"`)
				risoluzione := trovaNelGiornale(t, prima, `"storico": "`+storico+`"`)
				if (risoluzione == giornale.NomeGiornale) == c.altra {
					t.Errorf("la risoluzione è in %s", risoluzione)
				}
				file := []string{storico, risoluzione, giornale.Leggi(prima).Reg.Risolta.Storico, giornale.NomeGiornale}
				slices.Sort(file)
				file = slices.Compact(file)
				if voluti := map[bool]int{false: 2, true: 4}[c.altra]; len(file) != voluti {
					t.Errorf("file da copiare %v, voluti %d", file, voluti)
				}
				for _, n := range file {
					b, err := os.ReadFile(filepath.Join(prima, n))
					must(t, err)
					f, err := os.OpenFile(filepath.Join(p.dati, n), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
					must(t, err)
					_, err = f.Write(b)
					must(t, errors.Join(err, f.Close()))
				}
			}
			must(t, confermaRipristino(context.Background(), opzioniConfermaRipristino{DB: p.db}, io.Discard, strings.NewReader("\nCONFERMO\n")))
			must(t, controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato))

			p.eventi = nil
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				p.leggiRichiesta(t)
				s, _, err := aggiorna.LeggiStato(p.fileStato)
				must(t, errors.Join(err, scambio.DatiInMovimento(p.dati, s.UltimoScambio)))
				p.scambia(t, "1.5.0")
				registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
			}
			stato, err := os.ReadFile(p.fileStato)
			must(t, err)
			_, err = p.esegui()
			if c.conCopia {
				if err != nil || giornale.Leggi(p.dati).Stato != giornale.Riuscita {
					t.Fatalf("%v, giornale %v", err, giornale.Leggi(p.dati).Stato)
				}
				must(t, controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato))
				return
			}
			for _, m := range []string{"dati-in-movimento", "Se è stato ripristinato un backup in una cartella nuova", giornale.NomeGiornale,
				"giornale-storico-*.json", "senza sovrascrivere niente", "Non ho toccato niente"} {
				if err == nil || !strings.Contains(err.Error(), m) {
					t.Errorf("il rifiuto non dice %q: %v", m, err)
				}
			}
			if dopo, _ := os.ReadFile(p.fileStato); !bytes.Equal(stato, dopo) || len(p.eventi) != 0 {
				t.Errorf("toccato qualcosa: %v", p.eventi)
			}
		})
	}
}

// trovaNelGiornale dà il solo file, fra il giornale e gli storici di dati, in cui c'è il testo.
func trovaNelGiornale(t *testing.T, dati, testo string) string {
	t.Helper()
	storici, err := filepath.Glob(filepath.Join(dati, "giornale-storico-*.json"))
	must(t, err)
	var in []string
	for _, f := range append(storici, filepath.Join(dati, giornale.NomeGiornale)) {
		b, err := os.ReadFile(f)
		must(t, err)
		if bytes.Contains(b, []byte(testo)) {
			in = append(in, filepath.Base(f))
		}
	}
	if len(in) != 1 {
		t.Fatalf("%s è in %v, voluto in un file solo", testo, in)
	}
	return in[0]
}

// Uno stato che non si legge ferma aggiorna e torna-indietro senza toccare niente, anche se smette di leggersi dopo il primo
// controllo: il messaggio dice quale file è e di non cancellarlo.
func TestComandiConLoStatoCheNonSiLegge(t *testing.T) {
	controlla := func(t *testing.T, p *provaAggiorna, giornalePrima []byte, err error) {
		t.Helper()
		for _, m := range []string{p.fileStato, "non si legge", "erve chi ti aiuta con GestRip", "non va cancellato", "Non ho toccato niente"} {
			if err == nil || !strings.Contains(err.Error(), m) {
				t.Errorf("manca %q: %v", m, err)
			}
		}
		giornaleDopo, _ := os.ReadFile(filepath.Join(p.dati, giornale.NomeGiornale))
		if _, errR := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); len(p.eventi) != 0 || !errors.Is(errR, os.ErrNotExist) ||
			!bytes.Equal(giornalePrima, giornaleDopo) {
			t.Errorf("toccato qualcosa: %v", p.eventi)
		}
	}
	rompi := func(p *provaAggiorna) { must(p.t, os.WriteFile(p.fileStato, []byte("{"), 0o600)) }
	t.Run("aggiorna, subito", func(t *testing.T) {
		p := nuovaProvaAggiorna(t)
		rompi(p)
		_, err := p.esegui()
		controlla(t, p, nil, err)
	})
	t.Run("aggiorna, dopo il primo controllo", func(t *testing.T) {
		p := nuovaProvaAggiorna(t)
		p.a.controllaChiavetta = func(string, string) error { rompi(p); return nil }
		_, err := p.esegui()
		controlla(t, p, nil, err)
	})
	t.Run("torna-indietro", func(t *testing.T) {
		p := nuovaProvaTorna(t)
		rompi(p)
		prima, errG := os.ReadFile(filepath.Join(p.dati, giornale.NomeGiornale))
		must(t, errG)
		_, err := p.torna("TORNA-INDIETRO", true)
		controlla(t, p, prima, err)
	})
}

// La console dopo un rientro non riuscito, con i messaggi che l'aiutante scrive davvero in ogni ramo (li controlla
// TestRientroFallitiVeri): dice che il database dell'attuale è al suo posto solo quando c'è.
func TestTornaIndietroConsoleDopoIlRientro(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "internal", "scambio", "testdata", "rientro-falliti.json"))
	must(t, err)
	var esempi []struct {
		Caso, Messaggio string
		AlPosto         bool   `json:"al_posto"`
		DatiNuovi       string `json:"dati_nuovi"`
	}
	must(t, json.Unmarshal(b, &esempi))
	if len(esempi) < 10 {
		t.Fatalf("%d esempi", len(esempi))
	}
	nIncerti := 0
	defer func() {
		if nIncerti != 2 {
			t.Errorf("%d esempi con i dati incerti, voluti 2", nIncerti)
		}
	}()
	for _, e := range esempi {
		t.Run(e.Caso, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			posto := strings.ReplaceAll(e.DatiNuovi, "DATI", "/var/lib/gestrip")
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				p.leggiRichiestaTorna(t)
				must(t, aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: idTorna, Da: "1.5.0", A: "1.4.0",
					Quando: oraChiusa, Messaggio: strings.ReplaceAll(e.Messaggio, "DATI", "/var/lib/gestrip"), DatiNuovi: posto, Riferimento: idAggiorna}))
			}
			_, err := p.torna("TORNA-INDIETRO", true)
			if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), posto) || !strings.Contains(err.Error(), "on cancellar") {
				t.Fatalf("%v", err)
			}
			// Se l'aiutante non è sicuro dei due database la console non aggiunge niente di suo.
			incerti := strings.Contains(e.Messaggio, aggiorna.NotaDatiIncerti)
			nIncerti += map[bool]int{true: 1}[incerti]
			if strings.Contains(err.Error(), "è di nuovo al suo posto nella cartella dei dati. In") != (e.AlPosto && !incerti) ||
				strings.Contains(err.Error(), "ci sono solo i collegamenti dei media") != (e.AlPosto && !incerti) ||
				strings.Contains(err.Error(), "Il database e i media com'erano") != (!e.AlPosto && !incerti) {
				t.Errorf("al posto %v: %v", e.AlPosto, err)
			}
		})
	}
}

// Lo stesso per gestrip aggiorna dopo un ritorno fermato a metà: né «rifare il login» né «sono in», neanche senza dati_nuovi.
func TestAggiornaConDatiIncerti(t *testing.T) {
	for _, posto := range []string{"", datiNuoviDiProva} {
		p := nuovaProvaAggiorna(t)
		p.aiutante = func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiesta(t)
			p.scambia(t, "1.5.0")
			registraConDati(t, p.fileStato, aggiorna.EsitoFallito, "ritorno a metà, "+aggiorna.NotaDatiIncerti, posto)
		}
		_, err := p.esegui()
		if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), "Non cancellare niente") ||
			strings.Contains(err.Error(), "rifare il login") || strings.Contains(err.Error(), "sono in "+datiNuoviDiProva) {
			t.Errorf("%q: %v", posto, err)
		}
	}
}

func TestPaginaConDatiInMovimento(t *testing.T) {
	f := filepath.Join(t.TempDir(), "stato.json")
	inMovimento(t, f, idFermato, "", "/x/da-parte-che-non-c-è")
	dati := t.TempDir()
	mettiGiornale(t, dati, func(r *giornale.Registrazione) { interrottaAlPasso2(r); r.Id = idFermato })
	if u := ultimoScambio(f, dati); u.Esito != "spostamento dei dati in corso" || u.Da != "1.4.0" || u.A != "1.5.0" {
		t.Errorf("%+v", u)
	}
}
