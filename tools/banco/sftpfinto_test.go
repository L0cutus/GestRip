package main

import (
	"context"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// avviaSFTPFinto accende il server finto su una porta libera di 127.0.0.1 e dà host e porta.
func avviaSFTPFinto(t *testing.T) (string, int) {
	t.Helper()
	ctx, ferma := context.WithCancel(context.Background())
	pronto := make(chan string, 1)
	fatto := make(chan error, 1)
	go func() { fatto <- serviSFTPFinto(ctx, "127.0.0.1:0", func(a string) { pronto <- a }) }()
	t.Cleanup(func() {
		ferma()
		if err := <-fatto; err != nil {
			t.Errorf("server finto: %v", err)
		}
	})
	var ind string
	select {
	case ind = <-pronto:
	case err := <-fatto:
		t.Fatalf("server finto non partito: %v", err)
	}
	h, p, err := net.SplitHostPort(ind)
	if err != nil {
		t.Fatal(err)
	}
	porta, _ := strconv.Atoi(p)
	return h, porta
}

// La chiave del server finto è sempre la stessa (l'impronta della figura 11.4 non cambia da un giro all'altro).
func TestChiaveSFTPFintoFissa(t *testing.T) {
	a, err := chiaveSFTPFinto()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := chiaveSFTPFinto()
	if ssh.FingerprintSHA256(a.PublicKey()) != ssh.FingerprintSHA256(b.PublicKey()) || a.PublicKey().Type() != ssh.KeyAlgoED25519 {
		t.Errorf("chiave non fissa o non ed25519: %s", a.PublicKey().Type())
	}
}

// I due passi della copia remota della pagina Backup, con il codice vero del programma (internal/backup): l'impronta
// letta è quella del server finto, la conferma la fissa, la chiave del PC entra e «backup» diventa /home/backup, come
// dalla porta 23 della Storage Box. Un altro utente non entra.
func TestSFTPFintoConLaCopiaRemota(t *testing.T) {
	host, porta := avviaSFTPFinto(t)
	dati := t.TempDir()
	d, err := db.Apri(filepath.Join(dati, "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := backup.CreaChiaveSFTP(dati); err != nil {
		t.Fatal(err)
	}
	cfg, err := backup.NuovaConfigRemota(host, porta, utenteSFTPFinto, cartellaSFTPFinto)
	if err != nil {
		t.Fatal(err)
	}
	r := &backup.Remoto{Config: cfg, Dati: dati, TempoProva: 20 * time.Second}
	tipo, impronta, err := r.ChiaveDelServer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	k, _ := chiaveSFTPFinto()
	if tipo != ssh.KeyAlgoED25519 || impronta != ssh.FingerprintSHA256(k.PublicKey()) {
		t.Errorf("chiave del server %s %s", tipo, impronta)
	}
	salvata, err := backup.FissaRemoto(ctx, d, &backup.Remoto{Config: cfg, Dati: dati, TempoProva: 20 * time.Second}, impronta, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if salvata.Cartella != "/home/backup" || salvata.Impronta != impronta {
		t.Errorf("configurazione salvata %+v", salvata)
	}
	altro, _ := backup.NuovaConfigRemota(host, porta, "u999999-sub9", cartellaSFTPFinto)
	if _, err := backup.FissaRemoto(ctx, d, &backup.Remoto{Config: altro, Dati: dati, TempoProva: 20 * time.Second}, impronta, time.Now()); err == nil {
		t.Error("un altro utente è entrato")
	}
}
