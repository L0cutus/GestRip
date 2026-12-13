package main

// Il server SFTP finto del banco (slice 196): la «Storage Box» delle figure 11.4 e 11.5 del manuale (i due passi della
// copia remota: l'impronta mostrata e «Prova collegamento e salva»). Gira come `banco sftp-finto -ascolta :23` in un
// container della rete interna dell'istanza, con l'alias sftp.esempio.invalid, solo mentre gira `banco manuale`
// (gomanuale.go); nessuna porta sull'host, nessun server vero.
//
// Fa solo quello che la pagina Backup chiede al server (internal/backup, Remoto.ChiaveDelServer e Remoto.Prova): SSH con
// una chiave del server ed25519 fissa (la stessa a ogni giro, così l'impronta della figura non cambia; non è un segreto:
// il seme è scritto qui sotto), l'accesso con la chiave del PC per l'utente del sottoaccount finto (qualunque chiave
// ed25519: la Storage Box finta fa come se la chiave fosse già stata incollata nel pannello) e SFTP su una cartella in
// memoria, con la cartella dei backup già creata. Le cartelle relative partono da /home, come la porta 23 della Storage
// Box: «backup» diventa /home/backup.

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"net"
	"os/signal"
	"path"
	"syscall"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const (
	portaSFTPFinto    = "23"
	aliasSFTPFinto    = "sftp.esempio.invalid"
	utenteSFTPFinto   = "u000000-sub1"
	cartellaSFTPFinto = "backup"
	inizioSFTPFinto   = "/home"
	// semeSFTPFinto fa la chiave del server: fissa e pubblica, solo per il banco.
	semeSFTPFinto = "gestrip banco: chiave del server SFTP finto delle schermate del manuale (slice 196), non segreta"
	// tempoConnessioneSFTPFinto è quanto può durare una connessione (la pagina ne fa di brevi).
	tempoConnessioneSFTPFinto = 2 * time.Minute
)

// chiaveSFTPFinto è la chiave del server finto, sempre la stessa.
func chiaveSFTPFinto() (ssh.Signer, error) {
	seme := sha256.Sum256([]byte(semeSFTPFinto))
	return ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(seme[:]))
}

// sftpFinto è il server: la chiave, la configurazione SSH e la cartella in memoria, la stessa per tutte le connessioni.
type sftpFinto struct {
	cfg   *ssh.ServerConfig
	file  sftp.Handlers
	tempo time.Duration
}

func nuovoSFTPFinto() (*sftpFinto, error) {
	k, err := chiaveSFTPFinto()
	if err != nil {
		return nil, err
	}
	h := sftp.InMemHandler()
	for _, d := range []string{inizioSFTPFinto, path.Join(inizioSFTPFinto, cartellaSFTPFinto)} {
		if err := h.FileCmd.Filecmd(sftp.NewRequest("Mkdir", d)); err != nil {
			return nil, fmt.Errorf("cartella %s del server finto: %w", d, err)
		}
	}
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
		if c.User() != utenteSFTPFinto || k.Type() != ssh.KeyAlgoED25519 {
			return nil, errors.New("chiave non accettata")
		}
		return nil, nil
	}}
	cfg.AddHostKey(k)
	return &sftpFinto{cfg: cfg, file: h, tempo: tempoConnessioneSFTPFinto}, nil
}

// servi tiene una connessione: SSH, poi solo il sottosistema sftp.
func (s *sftpFinto) servi(nc net.Conn) {
	defer func() { _ = nc.Close() }()
	_ = nc.SetDeadline(time.Now().Add(s.tempo))
	_, canali, richieste, err := ssh.NewServerConn(nc, s.cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(richieste)
	for nuovo := range canali {
		if nuovo.ChannelType() != "session" {
			_ = nuovo.Reject(ssh.UnknownChannelType, "solo session")
			continue
		}
		ch, reqs, err := nuovo.Accept()
		if err != nil {
			return
		}
		go func() {
			defer func() { _ = ch.Close() }()
			for r := range reqs {
				ok := r.Type == "subsystem" && len(r.Payload) >= 4 && string(r.Payload[4:]) == "sftp"
				_ = r.Reply(ok, nil)
				if ok {
					rs := sftp.NewRequestServer(ch, s.file, sftp.WithStartDirectory(inizioSFTPFinto))
					_ = rs.Serve()
					_ = rs.Close()
					return
				}
			}
		}()
	}
}

// serviSFTPFinto ascolta su ascolta finché ctx non finisce; pronto riceve l'indirizzo vero.
func serviSFTPFinto(ctx context.Context, ascolta string, pronto func(string)) error {
	s, err := nuovoSFTPFinto()
	if err != nil {
		return err
	}
	l, err := net.Listen("tcp", ascolta)
	if err != nil {
		return err
	}
	go func() {
		<-ctx.Done()
		_ = l.Close()
	}()
	pronto(l.Addr().String())
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go s.servi(c)
	}
}

// cmdSFTPFinto è `banco sftp-finto -ascolta IND`: resta in piedi fino a SIGTERM o SIGINT (lo stop del container).
func cmdSFTPFinto(args []string) error {
	fs := flag.NewFlagSet("sftp-finto", flag.ContinueOnError)
	ascolta := fs.String("ascolta", ":"+portaSFTPFinto, "indirizzo su cui ascoltare")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("argomenti in più non riconosciuti: %v", fs.Args())
	}
	ctx, ferma := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer ferma()
	return serviSFTPFinto(ctx, *ascolta, func(a string) { fmt.Println("server SFTP finto in ascolto su", a) })
}
