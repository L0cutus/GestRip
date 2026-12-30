package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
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
		if nellaCartellaDellaMacchina(percorso) != risolvi || (luoghiDellaMacchina(percorso) != nil) != ripresa {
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
	}
	prova(altra+"/gestrip.db", false, false)
	prova(filepath.Join(base, "manca", "gestrip.db"), false, false)

	// Il comando vero, da un nome di file che non c'è.
	p := nuovaRipresa(t, operazioneAggiornamento, "1.5.0", "1.5.0")
	cartellaDellaMacchina = p.dati
	la, err := giornale.PrendiAggiornamento(p.dati)
	must(t, err)
	defer func() { must(t, la.Rilascia()) }()
	err = comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: filepath.Join(p.dati, "altro.db"), Conferma: parolaRisolto}, io.Discard, p.o)
	if err == nil || !strings.HasPrefix(err.Error(), "l'aiutante dello scambio sta ancora lavorando") || giornale.Leggi(p.dati).Stato != giornale.Interrotta {
		t.Errorf("%v, giornale %v", err, giornale.Leggi(p.dati).Stato)
	}
}
