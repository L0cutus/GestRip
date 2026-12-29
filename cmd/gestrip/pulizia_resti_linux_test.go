package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/pulizia"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Slice 216a: le operazioni del giornale che la pulizia riconosce sono quelle che scrivono aggiorna e torna-indietro.
func TestOperazioniDellaPulizia(t *testing.T) {
	if pulizia.OperazioneAggiornamento != operazioneAggiornamento || pulizia.OperazioneTornaIndietro != operazioneTornaIndietro {
		t.Fatal("operazioni del giornale diverse fra la pulizia e i comandi")
	}
}

// Slice 216a (D-226): serve senza aggiornamenti_indirizzo svuota all'avvio la cartella dei download (una versione
// scaricata quando c'era l'indirizzo non resta per sempre) e poi aspetta il giro dopo.
func TestServeSvuotaIDownloadSenzaIndirizzo(t *testing.T) {
	percorso := filepath.Join(t.TempDir(), "gestrip.db")
	pronta := filepath.Join(filepath.Dir(percorso), "aggiornamenti", "1.3.0")
	if err := os.MkdirAll(pronta, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pronta, "manifest.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, ferma := context.WithCancel(context.Background())
	giro := make(chan struct{}, 1)
	fermo := func(ctx context.Context) bool { <-ctx.Done(); return false }
	o := opzioniServe{SenzaVolumeCifrato: true, DB: percorso, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard,
		aspettaConservazione: fermo, aspettaPulizia: fermo, aspettaLavori: fermo,
		aspettaBackup: func(ctx context.Context, _ time.Duration) bool { <-ctx.Done(); return false },
		aspettaAvvisi: func(ctx context.Context, _ time.Duration) bool { <-ctx.Done(); return false },
		aspettaResti: func(ctx context.Context, _ time.Duration) bool {
			select {
			case giro <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return false
		}}
	finito := make(chan error, 1)
	go func() { finito <- serve(ctx, o, nil) }()
	select {
	case <-giro:
	case err := <-finito:
		t.Fatal(err)
	case <-time.After(10 * time.Second):
		t.Fatal("la pulizia dei resti non è partita")
	}
	if v, err := os.ReadDir(filepath.Dir(pronta)); err != nil || len(v) != 0 {
		t.Fatalf("cartella dei download: %v %v", v, err)
	}
	ferma()
	if err := <-finito; err != nil {
		t.Fatal(err)
	}
}

// Slice 216a: la pulizia di serve guarda la cartella del database (con il suo nome), il file di stato vero
// dell'aiutante e la cartella dei download; l'audit c'è con il database. Il banner riceve cartella, versione e data di
// cancellazione di ogni voce.
func TestPuliziaDeiRestiEBanner(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	percorso := filepath.Join(dir, "negozio.db")
	d, err := db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	p := puliziaDeiResti(apparecchio.Configurazione{}, percorso, d, nil)
	if p.Dati != dir || p.Database != "negozio.db" || p.FileStato != scambio.FileStato || p.Download != cartellaDownload(dir) ||
		!p.SenzaIndirizzo || p.DB != d || p.Audit == nil {
		t.Fatalf("pulizia: %+v", p)
	}
	if q := puliziaDeiResti(apparecchio.Configurazione{IndirizzoAggiornamenti: "https://esempio.invalid"}, percorso, nil, nil); q.SenzaIndirizzo || q.DB != nil || q.Audit != nil {
		t.Fatalf("con indirizzo e senza database: %+v", q)
	}
	// Il banner: un torna-indietro di 80 giorni fa ha messo da parte i dati della 1.2.0.
	const idOp = "0123456789abcdef0123456789abcdef"
	p.FileStato = filepath.Join(t.TempDir(), "stato.json")
	adesso := clock.Sistema{}.Adesso().UTC()
	if err := aggiorna.RegistraScambio(p.FileStato, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: idOp, Da: "1.0.0", A: "1.1.0",
		Quando: adesso, Messaggio: "prova"}); err != nil {
		t.Fatal(err)
	}
	q := adesso.Add(-80 * 24 * time.Hour)
	l, err := giornale.Prendi(dir)
	if err != nil {
		t.Fatal(err)
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(q), pulizia.OperazioneTornaIndietro, "1.2.0", "1.1.0", idOp, []string{"uno"})
	if err != nil {
		t.Fatal(err)
	}
	if err := op.Fine(giornale.EsitoRiuscita, ""); err != nil {
		t.Fatal(err)
	}
	_ = l.Rilascia()
	nome := filepath.Join(scambio.CartellaMessiDaParte, q.Format(scambio.FormatoTimbroMessiDaParte)+"-"+idOp)
	if err := os.MkdirAll(filepath.Join(dir, nome), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.Rileggi(ctx, adesso); err != nil {
		t.Fatal(err)
	}
	v := messiDellaPulizia{p}.InScadenza(adesso)
	if len(v) != 1 || v[0].Cosa != nome || v[0].Versione != "1.2.0" || !v[0].Cancellazione.Equal(adesso.Add(14*24*time.Hour)) {
		t.Fatalf("banner: %+v", v)
	}
}

// Gli archivi di prima di un ritorno scadono con i dati messi da parte (slice 271, D-268): stesso numero di giorni.
func TestArchiviDiPrimaScadonoConIMessiDaParte(t *testing.T) {
	if backup.GiorniDopoIlRitorno != pulizia.GiorniConservazione {
		t.Errorf("%d giorni per gli archivi, %d per i dati messi da parte", backup.GiorniDopoIlRitorno, pulizia.GiorniConservazione)
	}
}
