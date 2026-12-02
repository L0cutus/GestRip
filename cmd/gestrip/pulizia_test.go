package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// inventario: RIP-S-57
// serve fa girare la pulizia dei media (MediaCleanup) in sottofondo: il giro dell'avvio toglie il
// file in coda che nessuna riga usa, con la sua miniatura, e i temporanei «.upload-» abbandonati;
// allo stop il lavoro esce e serve torna senza errori. La pulizia usa lo stesso archivio dei
// caricamenti (con il suo lucchetto preso il giro aspetta) e la cache delle miniature di serve.
func TestServePuliziaDeiMedia(t *testing.T) {
	percorso := filepath.Join(t.TempDir(), "gestrip.db")
	d, err := db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	a := media.Nuovo(media.CartellaDi(percorso))
	k, err := a.Salva([]byte("foto inventata da togliere"))
	if err != nil {
		t.Fatal(err)
	}
	mini := filepath.Join(media.MiniatureDi(percorso), k+".webp")
	if err := os.MkdirAll(filepath.Dir(mini), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mini, []byte("RIFF\x04\x00\x00\x00WEBP"), 0o600); err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(media.CartellaDi(percorso), ".upload-abbandonato")
	if err := os.WriteFile(tmp, []byte("x"), 0o400); err != nil {
		t.Fatal(err)
	}
	tx, err := d.Scrittura.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := media.Accoda(context.Background(), tx, []string{k}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	ctx, ferma := context.WithCancel(context.Background())
	giro := make(chan struct{}, 1)
	uscito := make(chan struct{})
	preso, lascia := make(chan struct{}), make(chan struct{})
	o := opzioniServe{SenzaVolumeCifrato: true, DB: percorso, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard,
		aspettaConservazione: func(ctx context.Context) bool { <-ctx.Done(); return false },
		aspettaPulizia: func(ctx context.Context) bool {
			giro <- struct{}{}
			<-ctx.Done()
			close(uscito)
			return false
		},
		conMedia: func(ms mediaServe) {
			// Il lucchetto dell'archivio dei caricamenti, preso prima che la pulizia parta.
			go func() {
				_ = ms.archivio.ConLucchetto(func() error {
					close(preso)
					<-lascia
					return nil
				})
			}()
			<-preso
		}}
	finito := make(chan error, 1)
	go func() { finito <- serve(ctx, o, nil) }()
	select {
	case <-giro:
		t.Fatal("giro della pulizia con il lucchetto dei caricamenti preso: non è lo stesso archivio")
	case err := <-finito:
		t.Fatal(err)
	case <-time.After(500 * time.Millisecond):
	}
	if _, err := os.Lstat(tmp); err != nil {
		t.Fatalf("temporaneo tolto con il lucchetto preso: %v", err)
	}
	close(lascia)
	select {
	case <-giro:
	case err := <-finito:
		t.Fatal(err)
	case <-time.After(10 * time.Second):
		t.Fatal("la pulizia non ha fatto il giro dell'avvio")
	}
	for _, p := range []string{filepath.Join(media.CartellaDi(percorso), k), tmp, mini} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("rimasto dopo il giro dell'avvio: %v", err)
		}
	}
	ferma()
	select {
	case err := <-finito:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve non si ferma")
	}
	select {
	case <-uscito:
	default:
		t.Error("serve è tornato prima che la pulizia uscisse")
	}
}

// inventario: RIP-H-51
// Il giro dell'avvio della pulizia fa anche la scadenza dei dettati (slice 115): un dettato raccolto oltre 12 mesi fa
// sparisce, con l'audit assist.training_expired; uno giovane resta.
func TestServeScadenzaDeiDettati(t *testing.T) {
	percorso := filepath.Join(t.TempDir(), "gestrip.db")
	d, err := db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	b := buste.Nuove(d, clock.Sistema{})
	var id [2]int64
	for i, qr := range []string{"QR-SCAD-1", "QR-SCAD-2"} {
		c, err := b.Crea(ctx, buste.Accettazione{NomeCliente: "Cliente Prova", TelefonoCliente: "333 000 0001", DataAccettazione: "2026-10-31",
			Descrizione: "Anello sintetico", CodiceQR: qr}, audit.Contesto{Attore: "titolare@esempio.it"})
		if err != nil {
			t.Fatal(err)
		}
		id[i] = c.ID
	}
	giovane := time.Now().UTC().Add(-time.Hour).Format(db.FormatoIstante)
	if _, err := d.Scrittura.Exec(`INSERT INTO dettati_addestramento (busta_id, testo, proposta, creato_il) VALUES (?, 'inventato', '{}', '2020-01-01T00:00:00.000000Z'),
		(?, 'inventato', '{}', ?)`, id[0], id[1], giovane); err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	ctx, ferma := context.WithCancel(ctx)
	giro := make(chan struct{}, 1)
	o := opzioniServe{SenzaVolumeCifrato: true, DB: percorso, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard,
		aspettaConservazione: func(ctx context.Context) bool { <-ctx.Done(); return false },
		aspettaPulizia: func(ctx context.Context) bool {
			giro <- struct{}{}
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
		t.Fatal("la pulizia non ha fatto il giro dell'avvio")
	}
	ferma()
	if err := <-finito; err != nil {
		t.Fatal(err)
	}
	d, err = db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	var vecchie, giovani, righe int
	if err := d.Lettura.QueryRow(`SELECT (SELECT count(*) FROM dettati_addestramento WHERE busta_id = ?), (SELECT count(*) FROM dettati_addestramento WHERE busta_id = ?),
		(SELECT count(*) FROM eventi_audit WHERE azione = 'assist.training_expired' AND attore = 'retention' AND dati = '{"cancellati":1}')`, id[0], id[1]).
		Scan(&vecchie, &giovani, &righe); err != nil {
		t.Fatal(err)
	}
	if vecchie != 0 || giovani != 1 || righe != 1 {
		t.Errorf("vecchie %d, giovani %d, audit %d", vecchie, giovani, righe)
	}
}

// inventario: RIP-S-53, OPS-17
// Slice 140 (dubbio 7 della 139): le buste di serve hanno la pulizia dei media dello stesso archivio, quindi
// l'eliminazione definitiva non rifiuta per ErrSenzaCodaMedia (arriva al controllo della busta). Lo svuotamento della
// coda dopo un'eliminazione vera lo provano TestEliminaDefinitivamente (buste) e TestPaginaCestinoElimina (web).
func TestServeBusteConLaPuliziaDeiMedia(t *testing.T) {
	percorso := filepath.Join(t.TempDir(), "gestrip.db")
	d, err := db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	ms, err := mediaDelServe(percorso, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ms.buste(d).EliminaDalCestino(context.Background(), buste.FamigliaBuste, 1, audit.Contesto{Attore: "titolare@esempio.it"}, true)
	if !errors.Is(err, buste.ErrNienteDaEliminare) || errors.Is(err, buste.ErrSenzaCodaMedia) {
		t.Errorf("errore %v, atteso ErrNienteDaEliminare (la pulizia c'è)", err)
	}
	_, err = (mediaServe{}).buste(d).EliminaDalCestino(context.Background(), buste.FamigliaBuste, 1, audit.Contesto{Attore: "titolare@esempio.it"}, true)
	if !errors.Is(err, buste.ErrSenzaCodaMedia) {
		t.Errorf("senza archivio: %v, atteso ErrSenzaCodaMedia", err)
	}
}

// Voce RIP-S-55, in parte (senza segno «inventario:»: la compressione è della 143, gli orfani della 144).
// inventario: OPS-17
// Il giro dell'avvio della pulizia fa anche la conservazione delle foto (slice 142) con le buste di serve, che hanno la
// pulizia dello stesso archivio: la foto di una busta consegnata da più di 24 mesi, con un backup verificato sulla
// chiavetta più recente, se ne va con il suo file e la riga repair.photo_retention_deleted; quella di una busta aperta
// resta.
func TestServeConservazioneDelleFoto(t *testing.T) {
	percorso := filepath.Join(t.TempDir(), "gestrip.db")
	d, err := db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	b := buste.Nuove(d, clock.Sistema{})
	a := media.Nuovo(media.CartellaDi(percorso))
	vecchio := "2020-03-10T09:00:00.000000Z"
	var chiavi [2]string
	for i, qr := range []string{"QR-CONS-1", "QR-CONS-2"} {
		c, err := b.Crea(ctx, buste.Accettazione{NomeCliente: "Cliente Prova", TelefonoCliente: "333 000 0001", DataAccettazione: "2020-03-01",
			Descrizione: "Anello sintetico", CodiceQR: qr}, audit.Contesto{Attore: "titolare@esempio.it"})
		if err != nil {
			t.Fatal(err)
		}
		if chiavi[i], err = a.Salva([]byte("foto inventata " + qr)); err != nil {
			t.Fatal(err)
		}
		sha, _ := hex.DecodeString(chiavi[i])
		stato, inizio := "consegnata", any(vecchio)
		if i == 1 {
			stato, inizio = "in_lavorazione", nil
		}
		if _, err := d.Scrittura.Exec(`UPDATE buste SET stato = ?, conservazione_iniziata_il = ?, aggiornato_il = ? WHERE id = ?`, stato, inizio, vecchio, c.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Scrittura.Exec(`INSERT INTO foto_buste (busta_id, posizione, chiave, nome_file, byte, sha256, visibile_cliente,
			visibile_artigiano, visibile_oreficeria, creato_il, aggiornato_il) VALUES (?, 1, ?, 'f.png', 10, ?, 1, 0, 0, ?, ?)`, c.ID, chiavi[i], sha, vecchio, vecchio); err != nil {
			t.Fatal(err)
		}
	}
	archivio := filepath.Join(t.TempDir(), "b.tar.age")
	contenuto := []byte("archivio cifrato inventato")
	if err := os.WriteFile(archivio, contenuto, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(contenuto)
	catturato := time.Now().UTC().Add(-time.Hour)
	if err := db.RegistraVerificaBackup(ctx, d, db.VerificaBackup{Riuscita: true, Destinazione: db.DestinazioneChiavetta, Archivio: archivio,
		SHA256: hex.EncodeToString(h[:]), Byte: int64(len(contenuto)), CatturatoIl: catturato, VerificatoIl: catturato.Add(time.Minute),
		Conteggi: map[string]int64{"buste": 2}}); err != nil {
		t.Fatal(err)
	}
	if err := d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	ctx, ferma := context.WithCancel(ctx)
	giro := make(chan struct{}, 1)
	o := opzioniServe{SenzaVolumeCifrato: true, DB: percorso, Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard,
		aspettaConservazione: func(ctx context.Context) bool { <-ctx.Done(); return false },
		aspettaPulizia: func(ctx context.Context) bool {
			giro <- struct{}{}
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
		t.Fatal("la pulizia non ha fatto il giro dell'avvio")
	}
	ferma()
	if err := <-finito; err != nil {
		t.Fatal(err)
	}
	d, err = db.Apri(percorso)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	var foto, righe int
	if err := d.Lettura.QueryRow(`SELECT (SELECT count(*) FROM foto_buste WHERE chiave = ?),
		(SELECT count(*) FROM eventi_audit WHERE azione = 'repair.photo_retention_deleted' AND attore = 'retention')`, chiavi[0]).Scan(&foto, &righe); err != nil {
		t.Fatal(err)
	}
	if foto != 0 || righe != 1 {
		t.Errorf("foto scaduta %d, righe d'audit %d", foto, righe)
	}
	if _, err := os.Stat(filepath.Join(media.CartellaDi(percorso), chiavi[0])); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("file della foto scaduta: %v", err)
	}
	if _, err := os.Stat(filepath.Join(media.CartellaDi(percorso), chiavi[1])); err != nil {
		t.Errorf("file della busta aperta: %v", err)
	}
}
