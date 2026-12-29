package db

import (
	"context"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// primaDella dà le migrazioni del prodotto prima del nome dato: quelle della versione precedente.
func primaDella(t *testing.T, nome string) (tutte fs.FS, prima fstest.MapFS) {
	t.Helper()
	tutte, err := fs.Sub(migrazioniProdotto, "migrazioni")
	if err != nil {
		t.Fatal(err)
	}
	voci, err := fs.ReadDir(tutte, ".")
	if err != nil {
		t.Fatal(err)
	}
	prima = fstest.MapFS{}
	for _, v := range voci {
		if v.Name() >= nome {
			continue
		}
		b, err := fs.ReadFile(tutte, v.Name())
		if err != nil {
			t.Fatal(err)
		}
		prima[v.Name()] = &fstest.MapFile{Data: b}
	}
	return tutte, prima
}

func contaVerifiche(t *testing.T, d *DB) (n int) {
	t.Helper()
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM verifiche_backup WHERE archivio = '/ch/a' AND sha256 = ?`, strings.Repeat("a", 64)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// La migrazione 0032 (slice 271): un database della versione precedente con dati si aggiorna e resta uguale, con la
// tabella nuova vuota; la versione precedente lo rifiuta senza toccarlo, e dopo un ritorno (la copia fatta prima
// dell'aggiornamento al suo posto) lo apre come prima; un aggiornamento nuovo va ancora.
func TestMigrazioneArchiviSoloRotazione(t *testing.T) {
	d, _ := apriProva(t)
	ctx, o := context.Background(), orologio()
	tutte, prima := primaDella(t, "0032")
	if _, err := d.migraDa(ctx, prima, o); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 1, 30, 0, 0, time.UTC)
	v := VerificaBackup{Riuscita: true, Destinazione: DestinazioneChiavetta, Archivio: "/ch/a", SHA256: strings.Repeat("a", 64), Byte: 9,
		CatturatoIl: at, VerificatoIl: at.Add(time.Minute), Conteggi: map[string]int64{"buste": 1}}
	if err := RegistraVerificaBackup(ctx, d, v); err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(t.TempDir(), "gestrip.db")
	if err := d.CopiaPerIlRitorno(ctx, copia, o); err != nil {
		t.Fatal(err)
	}
	fatte, err := d.migraDa(ctx, tutte, o)
	if err != nil || len(fatte) == 0 || fatte[0] != 32 {
		t.Fatalf("0032: %v %v", fatte, err)
	}
	if r, err := ArchiviSoloRotazione(ctx, d.Lettura, DestinazioneChiavetta); err != nil || len(r) != 0 || contaVerifiche(t, d) != 1 {
		t.Fatalf("dopo l'aggiornamento: %v %v", r, err)
	}
	if _, err := d.migraDa(ctx, prima, o); err == nil || !strings.Contains(err.Error(), "più nuovo del programma") {
		t.Errorf("la versione precedente sul database nuovo: %v", err)
	}
	r, err := Apri(copia)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Chiudi() }()
	if fatte, err := r.migraDa(ctx, prima, o); err != nil || len(fatte) != 0 || contaVerifiche(t, r) != 1 {
		t.Errorf("la versione precedente dopo il ritorno: %v %v", fatte, err)
	}
	if fatte, err := r.migraDa(ctx, tutte, o); err != nil || len(fatte) == 0 || contaVerifiche(t, r) != 1 {
		t.Errorf("un aggiornamento nuovo: %v %v", fatte, err)
	}
}

// Le righe si aggiungono una volta per ritorno, solo se il registro non conosce quel percorso nella stessa destinazione,
// tutte o nessuna; rilette sono uguali. I vincoli della tabella rifiutano le righe storte.
func TestAggiungiArchiviSoloRotazione(t *testing.T) {
	d, _ := apriProva(t)
	ctx := context.Background()
	if _, err := d.Migra(ctx, orologio()); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 1, 30, 0, 0, time.UTC)
	if err := RegistraVerificaBackup(ctx, d, VerificaBackup{Riuscita: true, Destinazione: DestinazioneChiavetta, Archivio: "/ch/a",
		SHA256: strings.Repeat("a", 64), Byte: 9, CatturatoIl: at, VerificatoIl: at, Conteggi: map[string]int64{"buste": 1}}); err != nil {
		t.Fatal(err)
	}
	riga := func(dest, p, id string) ArchivioSoloRotazione {
		return ArchivioSoloRotazione{Destinazione: dest, Archivio: p, SHA256: strings.Repeat("b", 64), Byte: 9, CatturatoIl: at,
			Ritorno: strings.Repeat(id, 32), RitornatoIl: at.Add(time.Hour), ScadeIl: at.AddDate(0, 0, 90)}
	}
	v := []ArchivioSoloRotazione{riga("chiavetta", "/ch/a", "1"), riga("sftp", "/ch/a", "1"), riga("chiavetta", "/ch/b", "1")}
	for i, attesi := range []int{2, 0} {
		if n, err := AggiungiArchiviSoloRotazione(ctx, d, v); err != nil || n != attesi {
			t.Errorf("volta %d: %d %v, attesi %d", i+1, n, err, attesi)
		}
	}
	if n, err := AggiungiArchiviSoloRotazione(ctx, d, []ArchivioSoloRotazione{riga("chiavetta", "/ch/b", "2")}); err != nil || n != 1 {
		t.Errorf("un altro ritorno: %d %v", n, err)
	}
	storta := riga("chiavetta", "/ch/d", "x")
	if n, err := AggiungiArchiviSoloRotazione(ctx, d, []ArchivioSoloRotazione{riga("chiavetta", "/ch/c", "1"), storta}); err == nil || n != 0 {
		t.Errorf("riga storta: %d %v", n, err)
	}
	r, err := ArchiviSoloRotazione(ctx, d.Lettura, DestinazioneChiavetta)
	if err != nil || len(r) != 2 {
		t.Fatalf("rilette %+v %v", r, err)
	}
	attesa := riga("chiavetta", "/ch/b", "1")
	attesa.ID = r[0].ID
	if r[0] != attesa {
		t.Errorf("riletta %+v, attesa %+v", r[0], attesa)
	}
	if err := SegnaArchiviProvati(ctx, d, []int64{r[0].ID}, at.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := SegnaArchiviDiversi(ctx, d, []int64{r[1].ID}, at); err != nil {
		t.Fatal(err)
	}
	if err := SegnaArchiviTolti(ctx, d, []int64{r[1].ID}, at); err != nil {
		t.Fatal(err)
	}
	for id, atteso := range map[string]bool{"1": true, "2": true, "3": false} {
		if si, err := RitornoAnnotato(ctx, d.Lettura, strings.Repeat(id, 32)); err != nil || si != atteso {
			t.Errorf("ritorno %s annotato: %v %v", id, si, err)
		}
	}
	if r, _ := ArchiviSoloRotazione(ctx, d.Lettura, DestinazioneChiavetta); !r[0].ProvatoIl.Equal(at.Add(time.Minute)) || r[0].Diverso ||
		r[0].Tolto || !r[1].ProvatoIl.IsZero() || !r[1].Diverso || !r[1].Tolto {
		t.Errorf("segni %+v", r)
	}
	for _, q := range []string{
		`UPDATE archivi_solo_rotazione SET scade_il = ritornato_il`,
		`UPDATE archivi_solo_rotazione SET destinazione = 'cartella'`,
		`UPDATE archivi_solo_rotazione SET byte = 0`,
		`UPDATE archivi_solo_rotazione SET sha256 = 'x'`,
	} {
		if _, err := d.Scrittura.Exec(q); err == nil {
			t.Errorf("accettata: %s", q)
		}
	}
}
