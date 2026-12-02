package media

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// Le parti di MediaCleanup (RIP-S-57) che non stanno nella slice 041. Finché questi test sono
// saltati, la voce resta parziale; ognuna va nel giro (Pulizia.giro, al suo punto) con la sua slice.

// inventario: RIP-S-57
// cleanup_stale_exports/0: a ogni giro, prima del resto, le esportazioni vecchie
// (InstanceExport.cleanup_stale/1) nella cartella di lavoro delle esportazioni.
func TestPuliziaEsportazioniVecchie(t *testing.T) {
	t.Skip("esportazioni vecchie: con l'esportazione dell'istanza")
}

// erroreConGenere è un errore con il genere per il registro, come buste.ErroreConservazioneFoto.
type erroreConGenere struct{ genere, testo string }

func (e erroreConGenere) Error() string  { return e.testo }
func (e erroreConGenere) Genere() string { return e.genere }

// inventario: RIP-S-57, OPS-17
// run_retention/3 (slice 142): una volta al giorno del negozio (Europe/Rome) la conservazione delle foto
// (PhotoRetention.run/0, buste.GiroConservazioneFoto), prima della scadenza dei dettati (l'ordine di drain/1); riuscita
// segna il giorno, un errore o un panico la fanno riprovare al giro dopo (ogni minuto, come lo standalone) senza fermare
// la coda dello stesso giro. Nel registro una riga al giorno al più, con il genere dell'errore (mai il testo: una
// chiave o un percorso); allo stop niente riga e il giorno resta da rifare.
func TestPuliziaConservazioneFotoUnaVoltaAlGiorno(t *testing.T) {
	b := bancoPulizia(t)
	o := clock.NuovoFinto(time.Date(2026, 11, 24, 22, 30, 0, 0, time.UTC)) // 23:30 del 24/11 in negozio
	var ordine []string
	var esito func() (int64, error)
	b.p.ConConservazioneFoto(o, func(ctx context.Context) (int64, error) {
		ordine = append(ordine, "foto")
		return esito()
	}).ConScadenzaDettati(o, func(ctx context.Context) (int64, error) {
		ordine = append(ordine, "dettati")
		return 0, nil
	})
	var reg registroFinto
	giro := func() { t.Helper(); b.p.giro(context.Background(), reg.logger()) }
	conta := func() int {
		n := 0
		for _, v := range ordine {
			if v == "foto" {
				n++
			}
		}
		return n
	}

	esito = func() (int64, error) { return 2, nil }
	giro()
	giro()
	if strings.Join(ordine, ",") != "foto,dettati" {
		t.Fatalf("stesso giorno, ordine %v", ordine)
	}
	// Mezzanotte e mezza in negozio è già il 25/11: un giorno nuovo, senza backup per tre giri.
	o.Imposta(time.Date(2026, 11, 24, 23, 30, 0, 0, time.UTC))
	esito = func() (int64, error) {
		return 0, erroreConGenere{"senza_backup", "archivio /media/chiavetta/Ofelia.tar.age"}
	}
	b.accoda(t, b.oggetto(t, "foto della conservazione"))
	giro()
	if c := b.coda(t); len(c) != 0 {
		t.Errorf("coda %v: la conservazione guasta ha fermato la coda", c)
	}
	giro()
	esito = func() (int64, error) { panic("valore segreto Ofelia") }
	giro()
	esito = func() (int64, error) { return 0, errors.New("guasto con Ofelia Inventata") }
	giro()
	if conta() != 5 {
		t.Fatalf("riprova a ogni giro: %d chiamate", conta())
	}
	s := reg.righe.String()
	if strings.Count(s, "conservazione delle foto non riuscita") != 1 || !strings.Contains(s, "tipo=senza_backup") {
		t.Errorf("registro del primo giorno %q", s)
	}
	// Il giorno dopo, di nuovo una riga; poi la riuscita segna il giorno.
	o.Imposta(time.Date(2026, 11, 25, 23, 30, 0, 0, time.UTC))
	giro()
	esito = func() (int64, error) { return 0, nil }
	giro()
	giro()
	if conta() != 7 {
		t.Errorf("dopo la riuscita: %d chiamate", conta())
	}
	s = reg.righe.String()
	if strings.Count(s, "conservazione delle foto non riuscita") != 2 || !strings.Contains(s, "tipo=*errors.errorString") {
		t.Errorf("registro %q", s)
	}
	if strings.Contains(s, "Ofelia") || strings.Contains(s, "segreto") || strings.Contains(s, "chiavetta") {
		t.Errorf("testo dell'errore nel registro: %q", s)
	}
	// Allo stop un errore non va nel registro e il giorno resta da rifare.
	o.Imposta(time.Date(2026, 11, 26, 23, 30, 0, 0, time.UTC))
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	esito = func() (int64, error) { return 0, ctx.Err() }
	b.p.giro(ctx, reg.logger())
	esito = func() (int64, error) { return 0, nil }
	giro()
	if conta() != 9 || strings.Count(reg.righe.String(), "conservazione delle foto non riuscita") != 2 {
		t.Errorf("allo stop: %d chiamate, registro %q", conta(), reg.righe.String())
	}
}

// inventario: RIP-S-57, RIP-H-51
// run_training_expiry/3 (slice 115): una volta al giorno del negozio (Europe/Rome) la scadenza dei dettati di
// addestramento oltre dodici mesi (Assist.Training.expire/0), riprovata al giro dopo se fallisce; nel registro una riga
// fissa con il solo tipo dell'errore, mai il messaggio. Un errore o un panico della scadenza non fermano la coda dello
// stesso giro.
func TestPuliziaScadenzaDeiDettati(t *testing.T) {
	b := bancoPulizia(t)
	o := clock.NuovoFinto(time.Date(2026, 11, 24, 22, 30, 0, 0, time.UTC)) // 23:30 del 24/11 in negozio
	chiamate := 0
	var esito func() (int64, error)
	b.p.ConScadenzaDettati(o, func(ctx context.Context) (int64, error) {
		chiamate++
		return esito()
	})
	var reg registroFinto
	giro := func() { t.Helper(); b.p.giro(context.Background(), reg.logger()) }

	esito = func() (int64, error) { return 3, nil }
	giro()
	giro()
	if chiamate != 1 {
		t.Fatalf("stesso giorno: %d chiamate", chiamate)
	}
	// Mezzanotte e mezza in negozio è già il 25/11 (in UTC è ancora il 24): un giorno nuovo, con la scadenza guasta.
	o.Imposta(time.Date(2026, 11, 24, 23, 30, 0, 0, time.UTC))
	k := b.oggetto(t, "foto della scadenza")
	b.accoda(t, k)
	esito = func() (int64, error) { return 0, errors.New("guasto con Ofelia Inventata") }
	giro()
	if chiamate != 2 {
		t.Fatalf("giorno nuovo: %d chiamate", chiamate)
	}
	if c := b.coda(t); len(c) != 0 {
		t.Errorf("coda %v: la scadenza guasta ha fermato la coda", c)
	}
	esito = func() (int64, error) { panic("valore segreto Ofelia") }
	b.accoda(t, b.oggetto(t, "foto del panico della scadenza"))
	giro()
	if chiamate != 3 {
		t.Fatalf("riprova dopo il guasto: %d chiamate", chiamate)
	}
	if c := b.coda(t); len(c) != 0 {
		t.Errorf("coda %v: il panico della scadenza ha fermato la coda", c)
	}
	esito = func() (int64, error) { return 0, nil }
	giro()
	giro()
	if chiamate != 4 {
		t.Errorf("dopo la riuscita: %d chiamate", chiamate)
	}
	s := reg.righe.String()
	if strings.Count(s, "scadenza dei dettati non riuscita") != 2 || !strings.Contains(s, "tipo=string") {
		t.Errorf("registro %q", s)
	}
	if strings.Contains(s, "Ofelia") || strings.Contains(s, "segreto") {
		t.Errorf("messaggio dell'errore nel registro: %q", s)
	}
	if strings.Count(s, "\n") != 2 {
		t.Errorf("righe del registro: %q", s)
	}
}

// inventario: RIP-S-57, RIP-H-51
// Allo stop (contesto finito) un errore della scadenza non è un avviso e il giorno resta da rifare.
func TestPuliziaScadenzaDeiDettatiFermata(t *testing.T) {
	b := bancoPulizia(t)
	o := clock.NuovoFinto(time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC))
	chiamate := 0
	b.p.ConScadenzaDettati(o, func(ctx context.Context) (int64, error) {
		chiamate++
		return 0, ctx.Err()
	})
	ctx, ferma := context.WithCancel(context.Background())
	ferma()
	var reg registroFinto
	b.p.giro(ctx, reg.logger())
	b.p.giro(context.Background(), reg.logger())
	if chiamate != 2 {
		t.Errorf("%d chiamate", chiamate)
	}
	if s := reg.righe.String(); s != "" {
		t.Errorf("registro %q", s)
	}
}

// inventario: RIP-S-57, OPS-17
// Un panico della conservazione delle foto (revisione della 142, R3) resta dentro conservazioneFoto: nel registro una
// riga con il solo tipo, la scadenza dei dettati e la coda dello stesso giro vanno avanti, il giorno non vale fatto e
// il giro dopo riprova.
func TestPuliziaConservazioneFotoPanico(t *testing.T) {
	b := bancoPulizia(t)
	o := clock.NuovoFinto(time.Date(2026, 11, 24, 9, 0, 0, 0, time.UTC))
	chiamate, dettati := 0, 0
	b.p.ConConservazioneFoto(o, func(ctx context.Context) (int64, error) {
		chiamate++
		if chiamate == 1 {
			panic("valore segreto Ofelia")
		}
		return 0, nil
	}).ConScadenzaDettati(o, func(ctx context.Context) (int64, error) {
		dettati++
		return 0, nil
	})
	b.accoda(t, b.oggetto(t, "foto del panico della conservazione"))
	var reg registroFinto
	b.p.giro(context.Background(), reg.logger())
	if dettati != 1 {
		t.Errorf("dopo il panico la scadenza dei dettati non è partita: %d", dettati)
	}
	if c := b.coda(t); len(c) != 0 {
		t.Errorf("coda %v: il panico della conservazione ha fermato la coda", c)
	}
	s := reg.righe.String()
	if strings.Count(s, "conservazione delle foto non riuscita") != 1 || !strings.Contains(s, "tipo=string") ||
		strings.Contains(s, "Ofelia") || strings.Contains(s, "giro interrotto") {
		t.Errorf("registro %q", s)
	}
	b.p.giro(context.Background(), reg.logger())
	b.p.giro(context.Background(), reg.logger())
	if chiamate != 2 {
		t.Errorf("dopo il panico: %d chiamate", chiamate)
	}
}
