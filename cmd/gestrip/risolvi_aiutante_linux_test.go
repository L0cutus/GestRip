package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Voce 76 (slice 283): con il comando morto e l'aiutante ancora al lavoro gestrip giornale risolvi non sblocca niente.
func TestRisolviConLAiutanteAlLavoro(t *testing.T) {
	const alLavoro = "l'aiutante dello scambio sta ancora lavorando, anche per più di un'ora: non ho fatto niente. Aspetta che " +
		"«systemctl is-active gestrip-scambio.service» dica «inactive» o «failed», poi ricontrolla con «gestrip giornale stato"
	guasto := errors.New("guasto finto")
	for _, c := range []struct {
		nome      string
		macchina  bool // il -db è nella cartella della macchina
		lucchetto bool // l'aiutante tiene il lucchetto dell'aggiornamento
		systemd   func(context.Context) (bool, error)
		rifiuto   string // vuoto: risolve
	}{
		{"fermo", true, false, func(context.Context) (bool, error) { return false, nil }, ""},
		{"nella ripresa", true, true, func(context.Context) (bool, error) { return false, nil }, alLavoro},
		{"nel giro normale", true, false, func(context.Context) (bool, error) { return true, nil }, alLavoro},
		{"systemd non risponde", true, false, func(context.Context) (bool, error) { return false, guasto },
			"non riesco a sapere se l'aiutante dello scambio sta lavorando (guasto finto): non ho fatto niente. Riprova fra poco; se resta " +
				"così riavvia il PC e ricontrolla con «gestrip giornale stato"},
		// La cartella messa da parte della procedura di deploy/README.md: non è quella su cui lavora l'aiutante.
		{"un'altra cartella", false, true, func(context.Context) (bool, error) { return true, guasto }, ""},
	} {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
			posto := filepath.Join(p.dati, "gestrip.db.dopo-"+idRipresa+"-20261230T010000Z")
			p.esito(t, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: idRipresa, Da: "1.4.0", A: "1.5.0", DatiNuovi: posto})
			prima, systemd := cartellaDellaMacchina, aiutanteAlLavoro
			t.Cleanup(func() { cartellaDellaMacchina, aiutanteAlLavoro = prima, systemd })
			if c.macchina {
				cartellaDellaMacchina = p.dati
			}
			aiutanteAlLavoro = c.systemd
			la, err := giornale.PrendiAggiornamento(p.dati)
			must(t, err)
			if !c.lucchetto {
				must(t, la.Rilascia())
			}
			t.Cleanup(func() { must(t, la.Rilascia()) })
			err = comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: p.db, Conferma: parolaRisolto}, io.Discard, p.o)
			voluto := giornale.RisoltaAMano
			if c.rifiuto != "" {
				voluto = giornale.Interrotta
			}
			if (err == nil) != (c.rifiuto == "") || (err != nil && !strings.HasPrefix(err.Error(), c.rifiuto)) {
				t.Errorf("%v", err)
			}
			if s := giornale.Leggi(p.dati).Stato; s != voluto {
				t.Errorf("giornale %v", s)
			}
			s, _, err := aggiorna.LeggiStato(p.stato)
			must(t, err)
			if err := scambio.DatiInMovimento(p.dati, s.UltimoScambio); (err == nil) != (c.rifiuto == "") {
				t.Errorf("il rifiuto dei dati in movimento: %v", err)
			}
		})
	}
}

// Per risolvi conta la cartella, non il nome del file, che può anche non esserci: il lucchetto e il giornale sono i suoi. Per la ripresa
// conta anche il nome. Una cartella vista da un collegamento è la stessa.
func TestCartellaDellaMacchina(t *testing.T) {
	base := t.TempDir()
	vera, altra, link := filepath.Join(base, "gestrip"), filepath.Join(base, "gestrip-prima"), filepath.Join(base, "link")
	must(t, errors.Join(os.Mkdir(vera, 0o700), os.Mkdir(altra, 0o700), os.Symlink(vera, link)))
	must(t, os.WriteFile(filepath.Join(vera, "gestrip.db"), nil, 0o600))
	must(t, os.Symlink(filepath.Join(vera, "gestrip.db"), filepath.Join(altra, "gestrip.db"))) // il collegamento al file non vale
	prima := cartellaDellaMacchina
	t.Cleanup(func() { cartellaDellaMacchina = prima })
	prova := func(percorso string, risolvi, ripresa bool) {
		t.Helper()
		if èLaCartellaDellaMacchina(filepath.Dir(percorso)) != risolvi || (luoghiDellaMacchina(percorso) != nil) != ripresa {
			t.Errorf("%s: risolvi %v, ripresa %v", percorso, !risolvi, !ripresa)
		}
	}
	// Cartella che non c'è: vale il percorso scritto.
	prova(dbDiDefault, true, true)
	prova(filepath.Dir(dbDiDefault)+"/altro.db", true, false)
	prova("/var/lib/gestrip-prima/gestrip.db", false, false)
	cartellaDellaMacchina = vera
	for _, c := range []string{vera, link} {
		prova(c+"/gestrip.db", true, true)
		prova(c+"/altro.db", true, false)
		// Il nome si guarda sul percorso ripulito, quello che apre db.Apri.
		prova(c+"/gestrip.db/.", false, true)
		prova(c+"/gestrip.db/x/..", false, true)
	}
	prova(altra+"/gestrip.db", false, false)
	prova(filepath.Join(base, "manca", "gestrip.db"), false, false)

	// Il comando vero, da un nome di file che non c'è.
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	cartellaDellaMacchina = p.dati
	la, err := giornale.PrendiAggiornamento(p.dati)
	must(t, err)
	defer func() { must(t, la.Rilascia()) }()
	collegamento := filepath.Join(t.TempDir(), "dati")
	must(t, os.Symlink(p.dati, collegamento))
	// Giornale e lucchetto vengono dalla cartella di -db, anche quando -db è la cartella stessa con la barra o il punto in fondo.
	for _, percorso := range []string{p.dati + "/altro.db", p.dati + "/", p.dati + "/.", collegamento + "/", collegamento + "/."} {
		err = comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: percorso, Conferma: parolaRisolto}, io.Discard, p.o)
		if err == nil || !strings.HasPrefix(err.Error(), "l'aiutante dello scambio sta ancora lavorando") || giornale.Leggi(p.dati).Stato != giornale.Interrotta {
			t.Fatalf("%s: %v, giornale %v", percorso, err, giornale.Leggi(p.dati).Stato)
		}
	}
}

// Con «gestrip.db/.» la cartella di -db sarebbe un'altra, senza giornale né lucchetti, ma db.Apri aprirebbe il file vero: chi scrive si
// deve fermare prima. Dalla 284 un percorso così non arriva più fin qui (percorsoDelDatabase): questa è la seconda difesa, che vale con il
// database al suo posto.
func TestDatabaseConUnPuntoInFondo(t *testing.T) {
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	must(t, os.Remove(p.db))
	d, err := db.Apri(p.db)
	must(t, err)
	must(t, d.Chiudi())
	prima, err := os.ReadFile(p.db)
	must(t, err)
	const url = "https://gestrip.example"
	altrove := t.TempDir()
	for _, fine := range []string{"/.", "/", "/x/.."} {
		percorso := p.db + fine
		for nome, comando := range map[string]func() error{
			"reset-link": func() error { return resetLink(t.Context(), opzioniReset{DB: percorso, URL: url}, io.Discard) },
			"invito": func() error {
				return invito(t.Context(), opzioniInvito{DB: percorso, URL: url, Email: "a@example.com"}, io.Discard)
			},
			"primo-titolare": func() error { return primoTitolare(t.Context(), opzioniPrimo{DB: percorso, URL: url}, io.Discard) },
			"esporta-dettati": func() error {
				return esportaDettati(t.Context(), opzioniEsporta{DB: percorso, File: filepath.Join(altrove, "x.jsonl")}, io.Discard)
			},
			"chiave-backup": func() error { return chiaveBackup(opzioniChiave{DB: percorso}, io.Discard, p.o) },
			"backup": func() error {
				return faiBackup(t.Context(), opzioniBackup{DB: percorso, Cartella: altrove}, io.Discard)
			},
			"verifica-backup": func() error {
				return verificaBackup(t.Context(), opzioniVerificaBackup{DB: percorso, Archivio: filepath.Join(altrove, "x")}, io.Discard)
			},
			"prova-backup": func() error {
				return provaBackup(t.Context(), opzioniProvaBackup{DB: percorso, Chiavetta: altrove}, io.Discard)
			},
			"chiave-sftp": func() error { return chiaveSFTP(opzioniChiaveSFTP{DB: percorso}, io.Discard) },
			"backup-remoto": func() error {
				return backupRemoto(t.Context(), opzioniBackupRemoto{DB: percorso, Togli: true}, io.Discard, p.o)
			},
			"conferma-ripristino": func() error {
				return confermaRipristino(t.Context(), opzioniConfermaRipristino{DB: percorso}, io.Discard, strings.NewReader(""))
			},
		} {
			if err := comando(); err == nil || (!strings.Contains(err.Error(), "non trovato") && !strings.Contains(err.Error(), "not a directory")) {
				t.Errorf("%s con %q: %v", nome, fine, err)
			}
		}
		// serve non passa dagli stessi controlli: il giornale di quella cartella non si legge, e lo ferma quello. Resta la pagina di blocco.
		if err := controllaGiornaleCon(percorso, io.Discard, "1.5.0", p.stato); err == nil || giornale.Leggi(filepath.Dir(percorso)).Stato != giornale.Illeggibile {
			t.Errorf("serve con %q: %v, giornale %v", fine, err, giornale.Leggi(filepath.Dir(percorso)).Stato)
		}
		partita := false
		ctx, ferma := context.WithTimeout(t.Context(), 2*time.Second)
		err := serve(ctx, opzioniServe{DB: percorso, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", SenzaVolumeCifrato: true, SenzaLavoriAutomatici: true,
			avvisi: io.Discard, versione: "1.5.0", fileStatoScambio: p.stato, effimere: &apparecchio.Intervallo{}}, func(net.Addr, net.Addr) { partita = true; ferma() })
		ferma()
		if partita {
			t.Errorf("serve con %q è partito con il giornale fermo: %v", fine, err)
		}
	}
	if dopo, err := os.ReadFile(p.db); err != nil || !bytes.Equal(prima, dopo) {
		t.Errorf("database toccato: %v", err)
	}
	if voci, err := os.ReadDir(altrove); err != nil || len(voci) != 0 {
		t.Errorf("file scritti: %v %v", voci, err)
	}
}
