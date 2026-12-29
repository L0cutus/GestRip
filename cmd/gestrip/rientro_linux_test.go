package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Il rientro del torna-indietro (slice 214b, D-225), il lato della console: la versione di prima non risponde,
// l'aiutante rimette l'attuale con i suoi dati («rientro-in-corso», poi «rientrato»).

// esitoRientro scrive un esito del torna-indietro con il riferimento e i dati messi da parte, come l'aiutante vero.
func esitoRientro(t *testing.T, file, esito string) {
	t.Helper()
	if err := aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: esito, Id: idTorna, Da: "1.5.0", A: "1.4.0",
		Quando: oraChiusa, Messaggio: "prova", DatiNuovi: datiMessiDiProva, Riferimento: idAggiorna}); err != nil {
		t.Fatal(err)
	}
}

// aiutanteCheRientra: torna-indietro, la versione di prima non risponde, rientro all'attuale. Controlla a ogni
// passo chi passa l'eccezione di serve: con «rientro-in-corso» e «rientrato» solo l'attuale, mai la versione di prima.
func aiutanteCheRientra(t *testing.T, p *provaAggiorna) {
	p.leggiRichiestaTorna(t)
	vale := func(v string) (bool, string) {
		var avvisi bytes.Buffer
		err := controllaGiornaleCon(p.db, &avvisi, v, p.fileStato)
		return err == nil, avvisi.String()
	}
	p.scambia(t, "1.4.0")
	esitoRientro(t, p.fileStato, aggiorna.EsitoRitornoInCorso)
	if ok, _ := vale("1.4.0"); !ok {
		t.Error("con «ritorno-in-corso» la versione di prima non parte")
	}
	esitoRientro(t, p.fileStato, aggiorna.EsitoRientroInCorso)
	if ok, _ := vale("1.4.0"); ok {
		t.Error("con «rientro-in-corso» parte la versione di prima")
	}
	p.scambia(t, "1.5.0")
	if ok, avvisi := vale("1.5.0"); !ok || !strings.Contains(avvisi, "parto, sono la versione attuale") ||
		!strings.Contains(avvisi, "«rientro-in-corso»") || !strings.Contains(avvisi, "«"+passoRitorno+"»") {
		t.Errorf("con «rientro-in-corso» l'attuale: %v %q", ok, avvisi)
	}
	esitoRientro(t, p.fileStato, aggiorna.EsitoRientrato)
	if ok, avvisi := vale("1.5.0"); !ok || !strings.Contains(avvisi, "«rientrato»") {
		t.Errorf("con «rientrato» l'attuale: %v %q", ok, avvisi)
	}
	if ok, _ := vale("1.4.0"); ok {
		t.Error("con «rientrato» parte la versione di prima")
	}
}

// «rientrato» con current sull'attuale: giornale «fallita con ritorno pulito», uscita 1, il testo dice cosa è
// successo e cosa no; dopo, il giornale chiuso non ferma l'attuale.
func TestTornaIndietroRientrato(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.aiutante = aiutanteCheRientra
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato {
		t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
	}
	for _, frase := range []string{"la versione di prima 1.4.0 non risponde", "di nuovo sulla versione 1.5.0 con i suoi dati",
		"nessun login da rifare", "non si riprova", "serve chi ti aiuta con GestRip", filepath.Join(datiMessiDiProva, scambio.CartellaPrimaProvata)} {
		if !strings.Contains(err.Error(), frase) {
			t.Errorf("manca %q: %v", frase, err)
		}
	}
	if strings.Contains(err.Error(), "Si può riprovare") {
		t.Errorf("dice di riprovare: %v", err)
	}
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.FallitaConRitorno || let.Reg.Operazione != operazioneTornaIndietro {
		t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
	}
	if err := controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato); err != nil {
		t.Errorf("l'attuale non riparte dopo «rientrato»: %v", err)
	}
	// La riprova si rifiuta, senza toccare niente (nemmeno stato.json), sia nell'anteprima sia con la conferma.
	statoPrima, err := os.ReadFile(p.fileStato)
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []bool{false, true} {
		p.aiutante, p.aiutanteFatto = nil, false
		conferma := ""
		if data {
			conferma = "TORNA-INDIETRO"
		}
		_, err := p.torna(conferma, data)
		if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "è già tornato alla versione attuale") ||
			!strings.Contains(err.Error(), "serve chi ti aiuta con GestRip") {
			t.Fatalf("riprova dopo «rientrato» (conferma %v): %v", data, err)
		}
		if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Id != idTorna {
			t.Fatalf("giornale toccato dalla riprova: %v %+v", let.Stato, let.Reg)
		}
		if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("richiesta scritta dalla riprova")
		}
	}
	if dopo, err := os.ReadFile(p.fileStato); err != nil || !bytes.Equal(statoPrima, dopo) {
		t.Fatalf("stato.json cambiato dalla riprova: %s (%v)", dopo, err)
	}
	// Con lo stato rimasto «rientrato» l'eccezione di serve fa ancora partire l'attuale (e solo lei) se il
	// torna-indietro di quell'id è in corso al passo del controllo.
	if !eccezioneConStato(t, p.fileStato, "1.5.0") || eccezioneConStato(t, p.fileStato, "1.4.0") {
		t.Fatal("eccezione di serve sbagliata con lo stato «rientrato» rimasto")
	}
}

// eccezioneConStato dice se programma parte con il giornale «torna-indietro» di idTorna in corso al passo del
// controllo (lucchetto dell'aggiornamento tenuto) e il file di stato dato.
func eccezioneConStato(t *testing.T, fileStato, programma string) bool {
	t.Helper()
	dati := t.TempDir()
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneTornaIndietro, "1.5.0", "1.4.0", idTorna,
		passiTornaIndietro)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Passo(2); err != nil {
		t.Fatal(err)
	}
	la, err := giornale.PrendiAggiornamento(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = la.Rilascia() }()
	return controllaGiornaleCon(filepath.Join(dati, "gestrip.db"), io.Discard, programma, fileStato) == nil
}

// Gli altri esiti del rientro nel comando: «rientro-in-corso» rimasto non chiude l'attesa (scade: «fallita senza
// ritorno», uscita 3, con dove sono i dati); «rientrato» con current non sull'attuale → uscita 3; «fallito» dopo il
// rientro (l'attuale non risponde) → uscita 3 come oggi.
func TestTornaIndietroEsitiDelRientro(t *testing.T) {
	casi := map[string]struct {
		aiutante func(t *testing.T, p *provaAggiorna)
		dice     string
	}{
		"rientro-in-corso rimasto": {func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			esitoRientro(t, p.fileStato, aggiorna.EsitoRientroInCorso)
		}, "nessun esito"},
		"rientrato con current sulla versione di prima": {func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			p.scambia(t, "1.4.0")
			esitoRientro(t, p.fileStato, aggiorna.EsitoRientrato)
		}, "fallita senza ritorno"},
		"l'attuale non risponde dopo il rientro": {func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiestaTorna(t)
			esitoRientro(t, p.fileStato, aggiorna.EsitoFallito)
		}, datiMessiDiProva},
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			p.aiutante = c.aiutante
			_, err := p.torna("TORNA-INDIETRO", true)
			if err == nil || codiceAggiorna(err) != 3 || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			if nome == "rientro-in-corso rimasto" && (!strings.Contains(err.Error(), "stava rimettendo la versione attuale") ||
				!strings.Contains(err.Error(), filepath.Join(datiMessiDiProva, scambio.CartellaPrimaProvata)) ||
				!strings.Contains(err.Error(), "non cancellare niente") || strings.Contains(err.Error(), "rifare il login")) {
				t.Fatalf("attesa scaduta senza il rientro (o con il ritorno): %v", err)
			}
			if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaSenzaRitorno {
				t.Fatalf("giornale %v", let.Stato)
			}
		})
	}
}

// attendiEsito non prende «rientro-in-corso» come esito: il giornale resta in corso e si aspetta fino a «rientrato».
func TestAttendiEsitoAspettaIlRientro(t *testing.T) {
	p := nuovaProvaTorna(t)
	giro := 0
	p.a.aspetta = func(context.Context, time.Duration) bool {
		p.trascorso += time.Minute
		giro++
		switch giro {
		case 1:
			p.leggiRichiestaTorna(t)
			esitoRientro(t, p.fileStato, aggiorna.EsitoRientroInCorso)
		case 2:
			if let := giornale.Leggi(p.dati); let.Stato != giornale.InCorso {
				t.Errorf("giornale chiuso su «rientro-in-corso»: %v", let.Stato)
			}
		case 3:
			esitoRientro(t, p.fileStato, aggiorna.EsitoRientrato)
		}
		return giro < 50
	}
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != uscitaNienteCambiato || giro != 3 {
		t.Fatalf("errore %v, codice %d, giri %d", err, codiceAggiorna(err), giro)
	}
}

// La tabella dell'eccezione di serve con gli esiti del rientro: parte solo l'attuale (Da), con l'id giusto, al passo
// «ritorno e controllo», con il lucchetto dell'aggiornamento tenuto; la versione di prima mai.
func TestEccezioneDelRientro(t *testing.T) {
	const altroId = "ffffffffffffffffffffffffffffffff"
	for _, programma := range []string{"1.4.0", "1.5.0", "1.3.0"} {
		for _, esito := range []string{aggiorna.EsitoRientroInCorso, aggiorna.EsitoRientrato} {
			for _, id := range []string{idTorna, altroId} {
				for _, passo := range []int{1, 2} {
					for _, rilascia := range []bool{false, true} {
						vale := programma == "1.5.0" && id == idTorna && passo == 2 && !rilascia
						dati := t.TempDir()
						fileStato := filepath.Join(t.TempDir(), "stato.json")
						if err := aggiorna.RegistraScambio(fileStato, aggiorna.Scambio{Esito: esito, Id: id, Da: "1.5.0",
							A: "1.4.0", Quando: oraChiusa, DatiNuovi: datiMessiDiProva, Riferimento: idAggiorna}); err != nil {
							t.Fatal(err)
						}
						func() {
							l, err := giornale.Prendi(dati)
							if err != nil {
								t.Fatal(err)
							}
							defer func() { _ = l.Rilascia() }()
							o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneTornaIndietro, "1.5.0",
								"1.4.0", idTorna, passiTornaIndietro)
							if err != nil {
								t.Fatal(err)
							}
							if err := o.Passo(passo); err != nil {
								t.Fatal(err)
							}
							la, err := giornale.PrendiAggiornamento(dati)
							if err != nil {
								t.Fatal(err)
							}
							defer func() { _ = la.Rilascia() }()
							if rilascia {
								_ = la.Rilascia()
							}
							var avvisi bytes.Buffer
							err = controllaGiornaleCon(filepath.Join(dati, "gestrip.db"), &avvisi, programma, fileStato)
							if (err == nil) != vale {
								t.Errorf("%s %s %s passo %d rilascia %v: vale %v, errore %v", programma, esito, id, passo,
									rilascia, vale, err)
							}
							if vale && (!strings.Contains(avvisi.String(), "parto, sono la versione attuale") ||
								!strings.Contains(avvisi.String(), "«"+esito+"»")) {
								t.Errorf("avvisi %q", avvisi.String())
							}
						}()
					}
				}
			}
		}
	}
}

// Le prove qui sotto vengono dalle mutazioni della 214b.

// La riprova si rifiuta anche con «rientro-in-corso» rimasto per lo stesso aggiornamento, senza dire che è
// finito; un rientro di un altro aggiornamento non dà quel rifiuto.
func TestTornaIndietroRiprovaDopoIlRientroInCorso(t *testing.T) {
	p := nuovaProvaTorna(t)
	esitoRientro(t, p.fileStato, aggiorna.EsitoRientroInCorso)
	_, err := p.torna("", false)
	if err == nil || !strings.Contains(err.Error(), "si è fermato mentre rimetteva la versione attuale («rientro-in-corso»") ||
		strings.Contains(err.Error(), "è già tornato") || !strings.Contains(err.Error(), "non si sa quale database è al suo posto") ||
		!strings.Contains(err.Error(), datiMessiDiProva+".") || strings.Contains(err.Error(), scambio.CartellaPrimaProvata) {
		t.Fatalf("riprova con «rientro-in-corso»: %v", err)
	}
	q := nuovaProvaTorna(t)
	if err := aggiorna.RegistraScambio(q.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRientrato, Id: idTorna,
		Da: "1.5.0", A: "1.4.0", Quando: oraChiusa, Messaggio: "prova", DatiNuovi: datiMessiDiProva,
		Riferimento: "ffffffffffffffffffffffffffffffff"}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.torna("", false); err != nil && strings.Contains(err.Error(), "è già tornato alla versione attuale") {
		t.Fatalf("rientro di un altro aggiornamento preso per questo: %v", err)
	}
}

// «rientrato» ma il giornale non si scrive (cartella dei dati senza permesso di scrittura): il comando non dice che è
// andata, si ferma con un errore che lo dice.
func TestTornaIndietroRientratoGiornaleNonScritto(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiestaTorna(t)
		esitoRientro(t, p.fileStato, aggiorna.EsitoRientrato)
		if err := os.Chmod(p.dati, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p.dati, 0o700) })
	}
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || !strings.Contains(err.Error(), "il giornale non si scrive") {
		t.Fatalf("errore %v", err)
	}
}
