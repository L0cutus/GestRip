package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Altri bordi di gestrip torna-indietro (slice 214, D-224), aggiunti dopo i mutanti.

// aggiungiOperazione mette nel giornale un'operazione chiusa con l'esito dato (quella di prima va nello storico).
func aggiungiOperazione(t *testing.T, p *provaAggiorna, op, da, a, id string, passi []string, e giornale.Esito) {
	t.Helper()
	l, err := giornale.Prendi(p.dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	o, err := giornale.IniziaConId(l, p.orologio, op, da, a, id, passi)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Fine(e, "prova"); err != nil {
		t.Fatal(err)
	}
}

// Il rifiuto di root viene per primo, con il suo errore.
func TestTornaIndietroRootPerPrimo(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.a.uid = func() int { return 0 }
	if _, err := p.torna("TORNA-INDIETRO", true); !errors.Is(err, errRoot) {
		t.Fatalf("%v", err)
	}
	giornaleDellAggiornamento(t, p)
}

// Altri rifiuti prima del giornale, come in TestTornaIndietroRifiuti: uscita 1, niente backup, niente richiesta.
func TestTornaIndietroAltriRifiuti(t *testing.T) {
	casi := []struct {
		nome             string
		prepara          func(t *testing.T, p *provaAggiorna) func()
		dice             string
		giornaleCambiato bool
	}{
		{nome: "cartella dello scambio scrivibile dal gruppo", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Chmod(p.cartella, 0o770); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "cartella dello scambio"},
		{nome: "copia isolata", prepara: func(t *testing.T, p *provaAggiorna) func() {
			d, err := db.Apri(p.db)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = d.Chiudi() }()
			iso := `{"formato":1,"ripristinato_il":"2026-12-15T21:00:00.000000Z","archivio":"a","sha256":"b",` +
				`"catturato_il":"c","spento":{}}`
			if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)`,
				db.ChiaveIsolamento, iso, "2026-12-15T21:00:00.000000Z"); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "copia isolata"},
		{nome: "aggiornamento senza id", giornaleCambiato: true, prepara: func(t *testing.T, p *provaAggiorna) func() {
			aggiungiOperazione(t, p, operazioneAggiornamento, "1.4.0", "1.5.0", "", passiAggiornamento, giornale.EsitoRiuscita)
			return nil
		}, dice: "non ha un id"},
		{nome: "stato riuscito da un'altra versione", prepara: func(t *testing.T, p *provaAggiorna) func() {
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idAggiorna,
				Da: "1.3.0", A: "1.5.0", Quando: oraChiusa, Messaggio: "x"}); err != nil {
				t.Fatal(err)
			}
			return nil
		}, dice: "non conferma"},
		// Fra il primo controllo e il lucchetto: la copia sparisce, o l'ultima operazione diventa un altro
		// aggiornamento riuscito (con stato e copia giusti).
		{nome: "copia sparita prima del lucchetto", prepara: func(t *testing.T, p *provaAggiorna) func() {
			p.a.controllaChiavetta = func(string, string) error {
				return os.Remove(filepath.Join(p.dati, scambio.CartellaCopie, idAggiorna, scambio.NomeDatabase))
			}
			return nil
		}, dice: "copia del database"},
		{nome: "altro aggiornamento prima del lucchetto", giornaleCambiato: true, prepara: func(t *testing.T, p *provaAggiorna) func() {
			const altro = "fedcba9876543210fedcba9876543210"
			p.a.controllaChiavetta = func(string, string) error {
				aggiungiOperazione(t, p, operazioneAggiornamento, "1.4.0", "1.5.0", altro, passiAggiornamento, giornale.EsitoRiuscita)
				registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, altro, "riuscito")
				copia := filepath.Join(p.dati, scambio.CartellaCopie, altro)
				if err := os.MkdirAll(copia, 0o700); err != nil {
					return err
				}
				return os.WriteFile(filepath.Join(copia, scambio.NomeDatabase), []byte("altra copia"), 0o600)
			}
			return nil
		}, dice: "è cambiata mentre controllavo"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			if libera := c.prepara(t, p); libera != nil {
				defer libera()
			}
			_, err := p.torna("TORNA-INDIETRO", true)
			if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("errore %v (%q), codice %d", err, c.dice, codiceAggiorna(err))
			}
			if len(p.eventi) != 0 {
				t.Errorf("eventi %v", p.eventi)
			}
			if !c.giornaleCambiato {
				giornaleDellAggiornamento(t, p)
			} else if let := giornale.Leggi(p.dati); let.Reg.Operazione == operazioneTornaIndietro {
				t.Fatal("giornale del torna-indietro scritto")
			}
		})
	}
}

// Interrotto subito dopo aver ignorato i segnali: niente richiesta, «fallita con ritorno pulito», uscita 1.
func TestTornaIndietroInterrottoDopoISegnali(t *testing.T) {
	p := nuovaProvaTorna(t)
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	p.ctx = ctx
	p.a.ignoraSegnali = func() { p.eventi = append(p.eventi, "ignora"); annulla() }
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "interrotto prima della richiesta") {
		t.Fatalf("%v (codice %d)", err, codiceAggiorna(err))
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) || p.aiutanteFatto {
		t.Fatal("richiesta scritta")
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Operazione != operazioneTornaIndietro {
		t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
	}
}

// La richiesta non si scrive: «fallita con ritorno pulito», uscita 1, niente attesa.
func TestTornaIndietroRichiestaNonScritta(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.dopoBackup = func() {
		if err := os.Chmod(p.cartella, 0o500); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { _ = os.Chmod(p.cartella, 0o700) }()
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "richiesta di scambio non scritta") {
		t.Fatalf("%v (codice %d)", err, codiceAggiorna(err))
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno {
		t.Fatalf("giornale %v", let.Stato)
	}
}

// «fallito» senza dati messi da parte ma con current già sulla versione di prima: non è un ritorno pulito.
func TestTornaIndietroFallitoConCurrentSpostato(t *testing.T) {
	p := nuovaProvaTorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiestaTorna(t)
		p.scambia(t, "1.4.0")
		esitoTorna(t, p.fileStato, aggiorna.EsitoFallito, "")
	}
	_, err := p.torna("TORNA-INDIETRO", true)
	if err == nil || codiceAggiorna(err) != 3 {
		t.Fatalf("%v (codice %d)", err, codiceAggiorna(err))
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaSenzaRitorno {
		t.Fatalf("giornale %v", let.Stato)
	}
}

// Altre riprove rifiutate (come TestTornaIndietroRiprovaRifiutata): stato verso un'altra versione, nella catena un
// torna-indietro riuscito o da un'altra versione, un aggiornamento da un'altra versione o non riuscito, storico
// illeggibile.
func TestTornaIndietroAltreRiproveRifiutate(t *testing.T) {
	torna := func(t *testing.T, p *provaAggiorna, da, a string, e giornale.Esito) {
		aggiungiOperazione(t, p, operazioneTornaIndietro, da, a, strings.Repeat("d", 32), passiTornaIndietro, e)
	}
	casi := map[string]struct {
		prepara func(t *testing.T, p *provaAggiorna)
		dice    string
	}{
		"stato verso un'altra versione": {func(t *testing.T, p *provaAggiorna) {
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idTorna,
				Da: "1.5.0", A: "1.3.0", Quando: oraChiusa, Riferimento: idAggiorna}); err != nil {
				t.Fatal(err)
			}
		}, "non conferma"},
		"torna-indietro riuscito nella catena": {func(t *testing.T, p *provaAggiorna) {
			torna(t, p, "1.5.0", "1.4.0", giornale.EsitoRiuscita)
			torna(t, p, "1.5.0", "1.4.0", giornale.EsitoFallitaConRitorno)
		}, "un passo solo"},
		"torna-indietro da un'altra versione nella catena": {func(t *testing.T, p *provaAggiorna) {
			torna(t, p, "1.6.0", "1.4.0", giornale.EsitoFallitaConRitorno)
			torna(t, p, "1.5.0", "1.4.0", giornale.EsitoFallitaConRitorno)
		}, "un passo solo"},
		"aggiornamento da un'altra versione nello storico": {func(t *testing.T, p *provaAggiorna) {
			aggiungiOperazione(t, p, operazioneAggiornamento, "1.3.0", "1.5.0", idAggiorna, passiAggiornamento,
				giornale.EsitoRiuscita)
			torna(t, p, "1.5.0", "1.4.0", giornale.EsitoFallitaConRitorno)
			if err := aggiorna.RegistraScambio(p.fileStato, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: idTorna,
				Da: "1.5.0", A: "1.3.0", Quando: oraChiusa, Riferimento: idAggiorna}); err != nil {
				t.Fatal(err)
			}
		}, "un passo solo"},
		"aggiornamento non riuscito nello storico": {func(t *testing.T, p *provaAggiorna) {
			aggiungiOperazione(t, p, operazioneAggiornamento, "1.4.0", "1.5.0", idAggiorna, passiAggiornamento,
				giornale.EsitoFallitaConRitorno)
			torna(t, p, "1.5.0", "1.4.0", giornale.EsitoFallitaConRitorno)
		}, "un passo solo"},
		"storico illeggibile": {func(t *testing.T, p *provaAggiorna) {
			if err := os.WriteFile(filepath.Join(p.dati, "giornale-storico-20991231-235959.json"), []byte("{"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, "storico del giornale non si legge"},
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaTorna(t)
			idsDiversi(p)
			tentativoPulito(t, p, "fallito-prima")
			c.prepara(t, p)
			p.aiutante, p.aiutanteFatto = ritornatoFinto, false
			_, err := p.torna("TORNA-INDIETRO", true)
			if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), c.dice) {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			if p.aiutanteFatto {
				t.Fatal("richiesta scritta")
			}
		})
	}
}

// L'eccezione del torna-indietro: l'avviso nomina il passo vero; un giornale da una versione a sé stessa non vale.
func TestEccezioneDelTornaIndietroBordi(t *testing.T) {
	prepara := func(t *testing.T, da, a, esito string) (string, string, func()) {
		dati := t.TempDir()
		fileStato := filepath.Join(t.TempDir(), "stato.json")
		if err := aggiorna.RegistraScambio(fileStato, aggiorna.Scambio{Esito: esito, Id: idTorna, Da: da, A: a,
			Quando: oraChiusa}); err != nil {
			t.Fatal(err)
		}
		l, err := giornale.Prendi(dati)
		if err != nil {
			t.Fatal(err)
		}
		o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneTornaIndietro, da, a, idTorna, passiTornaIndietro)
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
		return dati, fileStato, func() { _ = la.Rilascia(); _ = l.Rilascia() }
	}
	dati, fileStato, libera := prepara(t, "1.5.0", "1.4.0", aggiorna.EsitoRitornato)
	var avvisi bytes.Buffer
	if err := controllaGiornaleCon(filepath.Join(dati, "gestrip.db"), &avvisi, "1.4.0", fileStato); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(avvisi.String(), "al passo «"+passoRitorno+"»") {
		t.Errorf("avvisi %q", avvisi.String())
	}
	libera()
	dati, fileStato, libera = prepara(t, "1.5.0", "1.5.0", aggiorna.EsitoFallitoPrima)
	defer libera()
	if v, _ := eccezioneDellAggiornamento(giornale.Leggi(dati), "1.5.0", fileStato); v {
		t.Error("torna-indietro da una versione a sé stessa fatto passare")
	}
}
