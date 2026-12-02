package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Il lucchetto delle cancellazioni (slice 120): vale fra due archivi della stessa cartella come fra due
// processi (gestrip backup accanto a serve), e ogni attesa finisce con il contesto (difetto 5a della
// review della 119: lo stop di serve non resta appeso a un backup).

// tieniLettura tiene SenzaCancellazioni su a finché non si chiude libera; torna quando il lucchetto è
// preso. Il canale dà l'errore di SenzaCancellazioni.
func tieniLettura(t *testing.T, a *Archivio) (libera chan struct{}, fatto chan error) {
	t.Helper()
	libera, fatto = make(chan struct{}), make(chan error, 1)
	preso := make(chan struct{})
	go func() {
		fatto <- a.SenzaCancellazioni(context.Background(), func() error {
			close(preso)
			<-libera
			return nil
		})
	}()
	select {
	case <-preso:
	case err := <-fatto:
		t.Fatalf("SenzaCancellazioni non è partita: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("SenzaCancellazioni non prende il lucchetto")
	}
	return libera, fatto
}

// Un backup di un altro processo (qui un secondo Archivio sulla stessa cartella: un RWMutex diverso, lo
// stesso file del flock) ferma la coda delle cancellazioni di serve finché legge.
func TestCancellazioniAspettanoUnAltroProcesso(t *testing.T) {
	b := bancoPulizia(t)
	k := b.oggetto(t, "foto inventata in coda")
	b.accoda(t, k)
	altro := Nuovo(b.media) // l'archivio del processo «gestrip backup»
	libera, fatto := tieniLettura(t, altro)
	pulita := make(chan error, 1)
	go func() { pulita <- b.p.CancellaInCoda(context.Background()) }()
	select {
	case err := <-pulita:
		t.Fatalf("la coda è passata durante il backup dell'altro processo (%v)", err)
	case <-time.After(300 * time.Millisecond):
	}
	if !presente(t, filepath.Join(b.media, k)) {
		t.Fatal("la foto in coda è sparita durante il backup")
	}
	close(libera)
	if err := <-fatto; err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-pulita:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("finito il backup, la coda non riparte")
	}
	if presente(t, filepath.Join(b.media, k)) {
		t.Error("finito il backup, la foto in coda resta")
	}
	// Il file del lucchetto sta accanto a media/, non dentro (il backup lì accetta solo oggetti), ed è 0600.
	fi, err := os.Lstat(filepath.Join(filepath.Dir(b.media), LucchettoCancellazioni))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("permessi del lucchetto %v, attesi 0600", fi.Mode().Perm())
	}
	if presente(t, filepath.Join(b.media, LucchettoCancellazioni)) {
		t.Error("il lucchetto sta dentro media/")
	}
}

// Due backup insieme (due letture) non si aspettano.
func TestDueBackupInsieme(t *testing.T) {
	b := bancoPulizia(t)
	libera, fatto := tieniLettura(t, Nuovo(b.media))
	defer rilascia(t, libera, fatto)
	ctx, annulla := context.WithTimeout(context.Background(), 5*time.Second)
	defer annulla()
	if err := b.a.SenzaCancellazioni(ctx, func() error { return nil }); err != nil {
		t.Fatalf("il secondo backup aspetta il primo: %v", err)
	}
}

// Lo stop di serve (il contesto della pulizia finito) interrompe l'attesa di un backup, dello stesso
// processo o di un altro, e la coda non si tocca.
func TestAttesaDellaPuliziaSiInterrompe(t *testing.T) {
	for _, c := range []struct {
		nome   string
		stesso bool
	}{{"stesso processo", true}, {"altro processo", false}} {
		t.Run(c.nome, func(t *testing.T) {
			b := bancoPulizia(t)
			k := b.oggetto(t, "foto inventata in coda")
			b.accoda(t, k)
			a := Nuovo(b.media)
			if c.stesso {
				a = b.a
			}
			libera, fatto := tieniLettura(t, a)
			defer rilascia(t, libera, fatto)
			ctx, annulla := context.WithCancel(context.Background())
			pulita := make(chan error, 1)
			go func() { pulita <- b.p.CancellaInCoda(ctx) }()
			time.Sleep(100 * time.Millisecond)
			annulla()
			select {
			case err := <-pulita:
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("errore %v, atteso context.Canceled", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("con il contesto finito la pulizia resta appesa al backup")
			}
			if !presente(t, filepath.Join(b.media, k)) {
				t.Error("la foto in coda è sparita")
			}
			if got := b.coda(t); len(got) != 1 {
				t.Errorf("coda %v, attesa intatta", got)
			}
			// Anche l'eliminazione definitiva (slice 139): aspetta il backup prima di entrare, e con il contesto finito
			// non esegue dentro né svuota.
			ctx2, annulla2 := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer annulla2()
			entrato := false
			svuotata, err := b.p.ConLucchettiESvuota(ctx2, func() error { entrato = true; return nil })
			if !errors.Is(err, context.DeadlineExceeded) || svuotata != nil || entrato {
				t.Errorf("ConLucchettiESvuota: %v %v entrato %t, atteso context.DeadlineExceeded senza entrare", svuotata, err, entrato)
			}
			if got := b.coda(t); len(got) != 1 {
				t.Errorf("coda %v, attesa intatta", got)
			}
		})
	}
}

// Un backup che aspetta la coda (che sta cancellando) si interrompe con il suo contesto, senza leggere.
func TestAttesaDelBackupSiInterrompe(t *testing.T) {
	b := bancoPulizia(t)
	libera, preso, fatto := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	altro := Nuovo(b.media) // la coda di serve, in un altro processo
	go func() {
		fatto <- altro.conCancellazioni(context.Background(), true, func() error {
			close(preso)
			<-libera
			return nil
		})
	}()
	<-preso
	defer rilascia(t, libera, fatto)
	ctx, annulla := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer annulla()
	letto := false
	err := b.a.SenzaCancellazioni(ctx, func() error { letto = true; return nil })
	if !errors.Is(err, context.DeadlineExceeded) || letto {
		t.Fatalf("errore %v, letto %v: atteso context.DeadlineExceeded senza leggere", err, letto)
	}
	// Con il contesto già finito non si prova nemmeno.
	ctx3, annulla3 := context.WithCancel(context.Background())
	annulla3()
	if err := Nuovo(t.TempDir()).SenzaCancellazioni(ctx3, func() error { letto = true; return nil }); !errors.Is(err, context.Canceled) || letto {
		t.Fatalf("contesto finito: errore %v, letto %v", err, letto)
	}
}

// rilascia chiude libera e controlla l'esito della lettura tenuta da tieniLettura o dalla coda.
func rilascia(t *testing.T, libera chan struct{}, fatto chan error) {
	t.Helper()
	close(libera)
	if err := <-fatto; err != nil {
		t.Error(err)
	}
}

// Un file del lucchetto che non si apre (qui una cartella al suo posto; sull'apparecchio un file di root
// lasciato da un «gestrip backup» lanciato come root) ferma la coda con ErrLucchetto, e il registro
// dice «lucchetto», non «database» (review della 120).
func TestLucchettoCheNonSiApre(t *testing.T) {
	b := bancoPulizia(t)
	if err := os.Mkdir(filepath.Join(filepath.Dir(b.media), LucchettoCancellazioni), 0o700); err != nil {
		t.Fatal(err)
	}
	err := b.p.CancellaInCoda(context.Background())
	if !errors.Is(err, ErrLucchetto) || causa(err) != "lucchetto" {
		t.Fatalf("errore %v, causa %q", err, causa(err))
	}
}

// Difetto 6a della 120 (slice 139): ConLucchettiESvuota prende i lucchetti nell'ordine del giro e del backup, prima le
// cancellazioni e poi mu. Mentre aspetta un backup che legge l'archivio non tiene mu: un caricamento va avanti (con
// l'ordine invertito della vecchia CancellaInCodaConLucchetto resterebbe fermo). Finito il backup entra, esegue dentro
// e svuota la coda.
func TestConLucchettiESvuotaOrdineDeiLucchetti(t *testing.T) {
	b := bancoPulizia(t)
	k := b.oggetto(t, "foto inventata da eliminare")
	b.accoda(t, k)
	libera, fatto := tieniLettura(t, b.a)
	entrato := make(chan struct{})
	finito := make(chan error, 1)
	go func() {
		svuotata, err := b.p.ConLucchettiESvuota(context.Background(), func() error { close(entrato); return nil })
		finito <- errors.Join(svuotata, err)
	}()
	time.Sleep(100 * time.Millisecond)
	select {
	case <-entrato:
		t.Fatal("è entrata mentre il backup legge l'archivio")
	default:
	}
	salvato := make(chan error, 1)
	go func() { _, err := b.a.Salva([]byte("caricamento durante l'attesa")); salvato <- err }()
	select {
	case err := <-salvato:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("un caricamento aspetta l'eliminazione che aspetta il backup: l'ordine dei lucchetti è invertito (6a)")
	}
	rilascia(t, libera, fatto)
	select {
	case err := <-finito:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("finito il backup l'eliminazione non entra")
	}
	if presente(t, filepath.Join(b.media, k)) || len(b.coda(t)) != 0 {
		t.Error("la coda non è stata svuotata")
	}
}

// Mentre dentro gira (la transazione dell'eliminazione) i lucchetti sono presi: un backup e il giro della pulizia
// aspettano; finito, ripartono.
func TestConLucchettiESvuotaTieneILucchetti(t *testing.T) {
	b := bancoPulizia(t)
	dentro, esci := make(chan struct{}), make(chan struct{})
	finito := make(chan error, 1)
	go func() {
		_, err := b.p.ConLucchettiESvuota(context.Background(), func() error { close(dentro); <-esci; return nil })
		finito <- err
	}()
	<-dentro
	var una sync.Once
	libera := func() { una.Do(func() { close(esci) }) }
	defer libera() // anche quando il test cade: l'eliminazione finisce e il giro appeso riparte
	ctx, annulla := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer annulla()
	if err := b.a.SenzaCancellazioni(ctx, func() error { return nil }); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("il backup non aspetta l'eliminazione: %v", err)
	}
	// Il giro in una goroutine, con un tempo massimo: senza il lucchetto delle cancellazioni resterebbe appeso a mu
	// (che non guarda il contesto), e il test cade subito invece di aspettare il limite di go test.
	ctx2, annulla2 := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer annulla2()
	giro := make(chan error, 1)
	go func() { giro <- b.p.CancellaInCoda(ctx2) }()
	select {
	case err := <-giro:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("il giro non aspetta l'eliminazione: %v", err)
		}
	case <-time.After(2 * time.Second):
		libera()
		if err := <-giro; err != nil { // il giro appeso riparte
			t.Logf("giro dopo l'attesa: %v", err)
		}
		t.Fatal("il giro resta appeso all'archivio invece di aspettare le cancellazioni con il contesto")
	}
	libera()
	if err := <-finito; err != nil {
		t.Fatal(err)
	}
	if err := b.a.SenzaCancellazioni(context.Background(), func() error { return nil }); err != nil {
		t.Errorf("dopo l'eliminazione il backup non riparte: %v", err)
	}
}

// Un errore di dentro torna com'è e la coda non si svuota; un panico dello svuotamento non è un errore di dentro (quello
// che dentro ha fatto resta) ma torna come svuotata; dopo un import senza backup verificato lo svuotamento lascia la
// coda senza errore.
func TestConLucchettiESvuotaErrori(t *testing.T) {
	b := bancoPulizia(t)
	k := b.oggetto(t, "foto inventata in coda")
	b.accoda(t, k)
	guasto := errors.New("dentro guasto")
	svuotata, err := b.p.ConLucchettiESvuota(context.Background(), func() error { return guasto })
	if !errors.Is(err, guasto) || svuotata != nil {
		t.Errorf("errore di dentro: %v %v", svuotata, err)
	}
	if !presente(t, filepath.Join(b.media, k)) || len(b.coda(t)) != 1 {
		t.Error("con dentro guasto la coda è stata svuotata")
	}
	b.p.dopoEliminazione = func() { panic("svuotamento rotto") }
	svuotata, err = b.p.ConLucchettiESvuota(context.Background(), func() error { return nil })
	if err != nil || svuotata == nil || strings.Contains(svuotata.Error(), "svuotamento rotto") {
		t.Errorf("panico dello svuotamento: %v %v (atteso un errore senza il testo del panico)", svuotata, err)
	}
	b.p.dopoEliminazione = nil
	if len(b.coda(t)) != 1 {
		t.Error("il panico ha toccato la coda")
	}
	b.importato(t)
	svuotata, err = b.p.ConLucchettiESvuota(context.Background(), func() error { return nil })
	if err != nil || svuotata != nil {
		t.Errorf("dopo un import: %v %v", svuotata, err)
	}
	if !presente(t, filepath.Join(b.media, k)) || len(b.coda(t)) != 1 {
		t.Error("dopo un import senza backup la coda è stata svuotata")
	}
}

// Slice 140, D-129: ConLucchettiESvuotaEntro aspetta un backup al massimo l'attesa data, anche quello di un altro
// processo (il flock), e poi ErrCancellazioniOccupate senza eseguire dentro né toccare la coda; il limite vale solo per
// l'attesa (dentro gira con ctx anche dopo il limite); un ctx che finisce prima è il suo errore, non «occupate»;
// attesa ≤ 0 non mette limiti.
func TestConLucchettiESvuotaEntro(t *testing.T) {
	b := bancoPulizia(t)
	k := b.oggetto(t, "foto inventata in coda")
	b.accoda(t, k)
	for _, nome := range []string{"stesso processo", "altro processo"} {
		a := b.p.a
		if nome == "altro processo" {
			a = Nuovo(b.media)
		}
		libera, fatto := tieniLettura(t, a)
		chiamato := false
		inizio := time.Now()
		_, err := b.p.ConLucchettiESvuotaEntro(context.Background(), 120*time.Millisecond, func() error { chiamato = true; return nil })
		if !errors.Is(err, ErrCancellazioniOccupate) || chiamato {
			t.Errorf("%s: %v (dentro chiamato: %v)", nome, err, chiamato)
		}
		if d := time.Since(inizio); d < 120*time.Millisecond || d > 5*time.Second {
			t.Errorf("%s: ha aspettato %s", nome, d)
		}
		ctx, ferma := context.WithTimeout(context.Background(), 80*time.Millisecond)
		inizio = time.Now()
		_, err = b.p.ConLucchettiESvuotaEntro(ctx, 5*time.Second, func() error { chiamato = true; return nil })
		ferma()
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrCancellazioniOccupate) || chiamato {
			t.Errorf("%s, ctx finito: %v", nome, err)
		}
		if d := time.Since(inizio); d > 2*time.Second {
			t.Errorf("%s, ctx finito: ha aspettato %s invece di fermarsi con ctx", nome, d)
		}
		ctx, ferma = context.WithTimeout(context.Background(), 80*time.Millisecond)
		_, err = b.p.ConLucchettiESvuotaEntro(ctx, 0, func() error { chiamato = true; return nil })
		ferma()
		if !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrCancellazioniOccupate) || chiamato {
			t.Errorf("%s, senza limite: %v", nome, err)
		}
		rilascia(t, libera, fatto)
	}
	if !presente(t, filepath.Join(b.media, k)) || len(b.coda(t)) != 1 {
		t.Fatal("la coda è cambiata durante i rifiuti")
	}
	// Libero: dentro gira e la coda si svuota, anche se dentro dura più del limite dell'attesa.
	svuotata, err := b.p.ConLucchettiESvuotaEntro(context.Background(), 50*time.Millisecond, func() error {
		time.Sleep(120 * time.Millisecond)
		return nil
	})
	if err != nil || svuotata != nil {
		t.Fatalf("libero: %v %v", svuotata, err)
	}
	if presente(t, filepath.Join(b.media, k)) || len(b.coda(t)) != 0 {
		t.Error("libero: la coda non si è svuotata")
	}
}
