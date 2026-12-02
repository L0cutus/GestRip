package buste

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// L'eliminazione definitiva della pagina (slice 140, D-129): EliminaDalCestino riprova una volta sola quando la prova del
// backup è cambiata fra il controllo e la transazione; un backup che tiene il lucchetto delle cancellazioni dei media si
// aspetta al massimo AttesaEliminazione (nei test un tempo corto, mai 30 secondi veri); una chiave dei media rovinata ha
// il suo errore e il suo messaggio. In tutti i rifiuti la busta resta nel cestino e niente cambia. Nomi inventati.

// inventario: RIP-S-53
// Voce OPS-17, in parte (senza segno «inventario:»: si chiude con la 142).
// D-129 (a): la prova cambia una volta (il backup della notte finito fra il controllo e la transazione) → il secondo
// tentativo rifà la prova con il registro di adesso e riesce, con l'impronta del backup nuovo nell'audit.
func TestEliminaDalCestinoRiprovaERiesce(t *testing.T) {
	pe := provaEliminazione(t)
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
	pe.semina(t, id, "busta", "")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	volte := 0
	pe.b.traProvaETransazione = func() {
		volte++
		if volte == 1 {
			pe.backup(t, "nuovo.tar.age", cestinataIl.Add(2*time.Hour))
		}
	}
	pe.o.Imposta(scadutaIl)
	e, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true)
	if err != nil || e.ID != id {
		t.Fatalf("eliminazione: %+v %v", e, err)
	}
	if volte != 2 {
		t.Errorf("tentativi %d, attesi 2", volte)
	}
	if n := conta(t, pe.d, `SELECT count(*) FROM buste WHERE id = ?`, id); n != 0 {
		t.Errorf("la busta c'è ancora: %d", n)
	}
	nuovo := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'
		AND json_extract(dati, '$.backup_sha256') = (SELECT sha256 FROM verifiche_backup WHERE archivio LIKE '%nuovo.tar.age')`)
	if n := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'`); n != 1 || nuovo != 1 {
		t.Errorf("repair.purged %d, con il backup nuovo %d", n, nuovo)
	}
	if n := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); n != 0 {
		t.Errorf("coda non svuotata: %d", n)
	}
}

// inventario: RIP-S-53
// D-129 (a): la prova cambia a ogni tentativo → due tentativi, non tre; poi l'errore del secondo, con il messaggio
// dello standalone «Il backup non è verificabile.»; niente toccato. Gli altri rifiuti non si riprovano (un tentativo).
func TestEliminaDalCestinoRiprovaUnaVoltaSola(t *testing.T) {
	t.Run("cade due volte", func(t *testing.T) {
		pe := provaEliminazione(t)
		id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
		pe.semina(t, id, "busta", "")
		pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
		volte, tentativi := 0, 0
		pe.b.inizioTentativo = func() { tentativi++ }
		var prima statoElimina
		pe.b.traProvaETransazione = func() {
			volte++
			pe.backup(t, fmt.Sprintf("nuovo-%d.tar.age", volte), cestinataIl.Add(time.Duration(1+volte)*time.Hour))
			prima = pe.stato(t, id)
		}
		pe.o.Imposta(scadutaIl)
		_, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true)
		if !errors.Is(err, ErrBackupNonVerificabile) || !errors.Is(err, db.ErrProvaCambiata) {
			t.Fatalf("errore %v", err)
		}
		if got := MessaggioEliminazione(err); got != MsgBackupNonVerificabile {
			t.Errorf("messaggio %q", got)
		}
		if volte != 2 || tentativi != 2 {
			t.Errorf("tentativi %d (gancio %d), attesi 2", tentativi, volte)
		}
		pe.uguale(t, "due volte", prima, id)
	})
	for _, c := range []struct {
		nome    string
		intanto func(t *testing.T, pe *provaElimina, id int64)
		atteso  error
	}{
		{"ripristinata", func(t *testing.T, pe *provaElimina, id int64) {
			if err := pe.b.RipristinaDalCestino(ctx, FamigliaBuste, id, chi); err != nil {
				t.Fatal(err)
			}
		}, ErrCambiataNelFrattempo},
		{"orologio del registro avanti", func(t *testing.T, pe *provaElimina, _ int64) {
			esegui(t, pe.d, `UPDATE verifiche_backup SET verificato_il = '2999-01-01T00:00:00.000000Z'`)
		}, db.ErrOrologioBackup},
		{"finestra allungata", func(t *testing.T, pe *provaElimina, _ int64) {
			esegui(t, pe.d, `INSERT OR REPLACE INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, '60', '2026-03-01T09:00:00.000000Z')`, ChiaveGiorniCestino)
		}, ErrFinestraNonScaduta},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			volte, tentativi := 0, 0
			pe.b.traProvaETransazione = func() {
				volte++
				if volte == 1 {
					c.intanto(t, pe, id)
				}
			}
			// Contati all'inizio di ogni tentativo: un secondo tentativo che cade già fuori (prima del gancio) si vede.
			pe.b.inizioTentativo = func() { tentativi++ }
			pe.o.Imposta(scadutaIl)
			if _, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true); !errors.Is(err, c.atteso) || errors.Is(err, db.ErrProvaCambiata) {
				t.Fatalf("errore %v, atteso %v", err, c.atteso)
			}
			if volte != 1 || tentativi != 1 {
				t.Errorf("tentativi %d (gancio %d), atteso 1", tentativi, volte)
			}
		})
	}
}

// inventario: RIP-S-53
// D-129 (b): un backup tiene il lucchetto delle cancellazioni dei media (SenzaCancellazioni) → l'eliminazione aspetta
// al massimo l'attesa (qui 150 ms) e rinuncia con ErrBackupInCorso, «È in corso un backup: riprova fra qualche
// minuto.», senza toccare niente e senza tentativi in più; se il backup finisce prima del limite, riesce.
func TestEliminaDalCestinoAspettaUnBackup(t *testing.T) {
	// Senza ConAttesaEliminazione (serve) l'attesa è 30 secondi (D-129), mai «senza limite».
	if got := (&Buste{}).attesaPerEliminare(); got != 30*time.Second {
		t.Errorf("attesa di base %s, la D-129 dice 30 secondi", got)
	}
	if got := (&Buste{}).ConAttesaEliminazione(-time.Second).attesaPerEliminare(); got != 30*time.Second {
		t.Errorf("attesa negativa: %s", got)
	}
	if got := (&Buste{}).ConAttesaEliminazione(time.Millisecond).attesaPerEliminare(); got != time.Millisecond {
		t.Errorf("attesa dei test: %s", got)
	}
	t.Run("oltre il limite", func(t *testing.T) {
		pe := provaEliminazione(t)
		id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
		pe.semina(t, id, "busta", "")
		pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
		pe.b.ConAttesaEliminazione(150 * time.Millisecond)
		volte := 0
		pe.b.traProvaETransazione = func() { volte++ }
		pe.o.Imposta(scadutaIl)
		prima := pe.stato(t, id)
		tieniLucchetto(t, pe, 10*time.Second)
		inizio := time.Now()
		_, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true)
		durata := time.Since(inizio)
		if !errors.Is(err, ErrBackupInCorso) || !errors.Is(err, media.ErrCancellazioniOccupate) {
			t.Fatalf("errore %v", err)
		}
		if got := MessaggioEliminazione(err); got != "È in corso un backup: riprova fra qualche minuto." {
			t.Errorf("messaggio %q", got)
		}
		if durata < 150*time.Millisecond || durata > 5*time.Second {
			t.Errorf("ha aspettato %s", durata)
		}
		if volte != 1 {
			t.Errorf("tentativi %d", volte)
		}
		pe.uguale(t, "backup in corso", prima, id)
	})
	t.Run("il backup finisce prima", func(t *testing.T) {
		pe := provaEliminazione(t)
		id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
		pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
		pe.b.ConAttesaEliminazione(5 * time.Second)
		pe.o.Imposta(scadutaIl)
		tieniLucchetto(t, pe, 200*time.Millisecond)
		if _, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true); err != nil {
			t.Fatalf("errore %v", err)
		}
		if n := conta(t, pe.d, `SELECT count(*) FROM buste WHERE id = ?`, id); n != 0 {
			t.Errorf("la busta c'è ancora")
		}
	})
	t.Run("la richiesta finisce prima del limite", func(t *testing.T) {
		// Un ctx che finisce mentre aspetta non è «backup in corso»: è l'errore del ctx, senza messaggio.
		pe := provaEliminazione(t)
		id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
		pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
		pe.b.ConAttesaEliminazione(5 * time.Second)
		pe.o.Imposta(scadutaIl)
		breve, ferma := context.WithTimeout(ctx, 100*time.Millisecond)
		defer ferma()
		pe.semina(t, id, "busta", "")
		prima := pe.stato(t, id)
		tieniLucchetto(t, pe, 10*time.Second)
		_, err := pe.b.EliminaDalCestino(breve, FamigliaBuste, id, chi, true)
		if err == nil || errors.Is(err, ErrBackupInCorso) || MessaggioEliminazione(err) != "" {
			t.Fatalf("errore %v", err)
		}
		pe.uguale(t, "richiesta finita", prima, id)
	})
}

// inventario: RIP-S-53
// D-129 (c), D-128 dubbio 4: una firma importata con una chiave dei media rovinata → media.Accoda la rifiuta, l'errore è
// ErrFileNonValido con il suo messaggio, la busta resta nel cestino con tutto il resto; nessun nuovo tentativo.
func TestEliminaDalCestinoChiaveRovinata(t *testing.T) {
	pe := provaEliminazione(t)
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
	pe.semina(t, id, "busta", "")
	// Le foto hanno il CHECK chiave = hex(sha256) nello schema; la firma importata no: un nome dello standalone vecchio.
	esegui(t, pe.d, `UPDATE buste SET firma_chiave = '../firma_importata.png' WHERE id = ?`, id)
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	volte := 0
	pe.b.traProvaETransazione = func() { volte++ }
	pe.o.Imposta(scadutaIl)
	prima := pe.stato(t, id)
	_, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true)
	if !errors.Is(err, ErrFileNonValido) || !errors.Is(err, media.ErrChiave) {
		t.Fatalf("errore %v", err)
	}
	if got := MessaggioEliminazione(err); got != "Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma." {
		t.Errorf("messaggio %q", got)
	}
	if volte != 1 {
		t.Errorf("tentativi %d", volte)
	}
	pe.uguale(t, "chiave rovinata", prima, id)
	if n := conta(t, pe.d, `SELECT count(*) FROM buste WHERE id = ? AND cancellata_il IS NOT NULL`, id); n != 1 {
		t.Errorf("la busta non è più nel cestino")
	}
	if strings.Contains(err.Error(), "firma_importata") {
		t.Errorf("l'errore porta la chiave: %v", err)
	}
}

// I messaggi della D-129 (b) e (c), accanto ai quattro dello standalone: nessuno si sovrappone.
func TestMessaggioEliminazioneD129(t *testing.T) {
	for err, atteso := range map[error]string{
		errors.Join(ErrBackupInCorso, media.ErrCancellazioniOccupate): MsgBackupInCorso,
		errors.Join(ErrFileNonValido, media.ErrChiave):                MsgFileNonValido,
		media.ErrCancellazioniOccupate:                                "",
		media.ErrChiave:                                               "",
	} {
		if got := MessaggioEliminazione(err); got != atteso {
			t.Errorf("%v: %q, atteso %q", err, got, atteso)
		}
	}
}

// tieniLucchetto fa da backup: tiene il lucchetto delle cancellazioni dei media (SenzaCancellazioni) per al massimo per,
// o fino alla fine del test; torna quando il lucchetto è preso.
func tieniLucchetto(t *testing.T, pe *provaElimina, per time.Duration) {
	t.Helper()
	preso, finito, lascia := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finito)
		_ = pe.a.SenzaCancellazioni(ctx, func() error {
			close(preso)
			select {
			case <-lascia:
			case <-time.After(per):
			}
			return nil
		})
	}()
	t.Cleanup(func() { close(lascia); <-finito })
	<-preso
}

// inventario: RIP-S-53
// D-129 (b), 30 secondi **in tutto**: il secondo tentativo ha solo l'attesa che il primo non ha usato. Un backup tiene il
// lucchetto durante il primo tentativo, finisce con un backup nuovo nel registro (la prova cambia: nuovo tentativo) e un
// altro lo riprende fra i due tentativi: il totale dell'attesa resta nel limite e l'esito è «È in corso un backup».
// Con l'orologio dell'attesa finto, il caso peggiore (il primo tentativo ha aspettato 29,9 s) lascia 100 ms al secondo,
// e il primo che ha aspettato tutto il limite lascia zero: subito ErrBackupInCorso, senza aspettare il lucchetto.
func TestEliminaDalCestinoAttesaInTutto(t *testing.T) {
	prepara := func(t *testing.T) (*provaElimina, int64, *int) {
		pe := provaEliminazione(t)
		id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
		pe.semina(t, id, "busta", "")
		pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
		tentativi := new(int)
		pe.b.inizioTentativo = func() { *tentativi++ }
		pe.o.Imposta(scadutaIl)
		return pe, id, tentativi
	}
	controlla := func(t *testing.T, pe *provaElimina, id int64, tentativi int, err error, prima statoElimina) {
		t.Helper()
		if !errors.Is(err, ErrBackupInCorso) || MessaggioEliminazione(err) != MsgBackupInCorso {
			t.Fatalf("errore %v", err)
		}
		if tentativi != 2 {
			t.Errorf("tentativi %d, attesi 2", tentativi)
		}
		pe.uguale(t, "attesa in tutto", prima, id)
	}
	t.Run("backup fra i due tentativi", func(t *testing.T) {
		pe, id, tentativi := prepara(t)
		pe.b.ConAttesaEliminazione(600 * time.Millisecond)
		var prima statoElimina
		volte := 0
		pe.b.traProvaETransazione = func() {
			volte++
			if volte == 1 {
				// Il backup della notte: tiene il lucchetto 450 ms e lascia la sua riga nel registro.
				tieniLucchetto(t, pe, 450*time.Millisecond)
				pe.backup(t, "notte.tar.age", cestinataIl.Add(2*time.Hour))
				return
			}
			prima = pe.stato(t, id)
			tieniLucchetto(t, pe, 10*time.Second) // un altro backup lo riprende
		}
		inizio := time.Now()
		_, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true)
		durata := time.Since(inizio)
		controlla(t, pe, id, *tentativi, err, prima)
		// Con 600 ms per tentativo sarebbero 450 + 600 ms.
		if durata < 600*time.Millisecond || durata > 900*time.Millisecond {
			t.Errorf("attesa in tutto %s, attesi 600 ms (più i controlli)", durata)
		}
	})
	for _, c := range []struct {
		nome    string
		primo   time.Duration // l'attesa del primo tentativo, sull'orologio finto
		massimo time.Duration // l'attesa vera massima del secondo
	}{
		{"caso peggiore: resta 100 ms", 29900 * time.Millisecond, 2 * time.Second},
		{"il primo ha usato tutto", 30 * time.Second, 500 * time.Millisecond},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe, id, tentativi := prepara(t)
			base := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
			letture := 0
			pe.b.orologioAttesa = func() time.Time {
				letture++
				if letture == 2 { // la presa del lucchetto nel primo tentativo
					return base.Add(c.primo)
				}
				return base
			}
			var prima statoElimina
			volte := 0
			pe.b.traProvaETransazione = func() {
				volte++
				if volte == 1 {
					pe.backup(t, "notte.tar.age", cestinataIl.Add(2*time.Hour))
					return
				}
				prima = pe.stato(t, id)
				tieniLucchetto(t, pe, 10*time.Second)
			}
			inizio := time.Now()
			_, err := pe.b.EliminaDalCestino(ctx, FamigliaBuste, id, chi, true)
			durata := time.Since(inizio)
			controlla(t, pe, id, *tentativi, err, prima)
			if durata > c.massimo {
				t.Errorf("il secondo tentativo ha aspettato %s (massimo %s)", durata, c.massimo)
			}
		})
	}
}
