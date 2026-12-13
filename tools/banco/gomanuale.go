package main

// I Go in più delle schermate dei capitoli 11 e 12 (slice 196, docs/SVILUPPO.md «Schermate del manuale»). Le figure che
// il Go del confronto e il Go con Telegram non sanno mostrare (backup automatico spento, nessuna chiavetta, nessun
// server SFTP, nessun ripristino) si fanno con il programma vero su due copie dei dati sintetici, accese solo mentre gira
// `banco manuale`, più il server SFTP finto (sftpfinto.go). Niente cambia nel codice del programma:
//
//   - il Go dei backup (grgo-<nome>-gobk, https://go-backup.invalid:8443): una copia dei dati del Go del confronto con
//     il file dell'apparecchio che dice dov'è la chiavetta (backup_chiavetta = /media/gestrip-backup, una cartella che
//     nel container non c'è): il backup automatico è configurato e la chiavetta manca, quindi il titolare vede il
//     riquadro rosso «⚠ Backup: c'è un problema» (figura 11.6). Prima di avviarlo, con le funzioni del programma:
//     una busta buttata nel cestino 45 giorni fa (buste.SpostaNelCestino con l'orologio indietro: «Finestra scaduta» ed
//     «Elimina definitivamente», e il rifiuto «Serve un backup verificato dopo il cestinamento.», figura 12.4) e la riga
//     d'avviso della conservazione delle foto della D-130 nel registro attività (figura 12.7): il giro vero della
//     conservazione su dati importati si ferma prima (serve un backup verificato su una chiavetta vera), quindi la riga
//     si scrive con il registro del programma, uguale a quella che scriverebbe il giro;
//   - la copia isolata (grgo-<nome>-goiso, https://go-isolata.invalid:8443): un ripristino vero. Sulla copia dei dati
//     del Go con Telegram si crea la chiave dei backup (backup.CreaChiave), `gestrip backup -cartella` fa un archivio e
//     `gestrip restore -chiave` lo ripristina in una cartella nuova, tutti e due nel loro container senza rete; il Go
//     che parte su quei dati è isolato (riquadro giallo e pagina «Conferma del ripristino», figure 11.7 e 11.8);
//   - il server SFTP finto (grgo-<nome>-sftp, alias sftp.esempio.invalid, porta 23): le figure 11.4 e 11.5 si fanno sul
//     Go del confronto, dopo la figura 11.3 che gli crea la chiave del PC.
//
// Le copie si fanno con il Go di partenza in pausa (docker pause): in quel momento non lavora nessuno (i lavori
// automatici sono spenti e il browser non è ancora partito), e la pausa toglie anche il dubbio. Caddy conosce i due
// indirizzi da `banco su` (caddyfileCon); senza i container risponde 502, ma nessuno li chiama.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

const (
	hostGoBackup        = "go-backup.invalid"
	indirizzoGoBackup   = "https://" + hostGoBackup + ":8443"
	hostGoIsolata       = "go-isolata.invalid"
	indirizzoGoIsolata  = "https://" + hostGoIsolata + ":8443"
	suffissoGoBackup    = "-gobk"
	suffissoGoIsolata   = "-goiso"
	suffissoSFTPFinto   = "-sftp"
	passoBackupManuale  = "bkman"
	passoRipristinoMan  = "ripman"
	cartellaGoBackup    = "go-backup-data"
	fileConfGoBackup    = "go-backup.conf"
	cartellaSorgenteIso = "go-isolata-sorgente"
	cartellaArchiviIso  = "go-isolata-archivi"
	cartellaGoIsolata   = "go-isolata" // il ripristino scrive in go-isolata/dati (la cartella sopra deve essere scrivibile)
	// chiavettaGoBackup è il punto della chiavetta del Go dei backup: nel container non c'è, quindi «non c'è o non risponde».
	chiavettaGoBackup = "/media/gestrip-backup"
	// giorniCestinoScaduto: la busta del Go dei backup è nel cestino da 45 giorni, con la finestra di 30.
	giorniCestinoScaduto = 45
	// attoreConservazione è l'attore dei lavori di conservazione (buste.attoreScadenza, «retention»).
	attoreConservazione = "retention"
)

// confGoBackup è il file dell'apparecchio del Go dei backup: solo la chiavetta.
func confGoBackup() string {
	return "# banco 196: Go dei backup delle schermate del manuale, la chiavetta che manca\nbackup_chiavetta = " + chiavettaGoBackup + "\n"
}

// sitiGoManuale sono i siti di Caddy dei due Go delle schermate (scritti da banco su con i dati sintetici).
func sitiGoManuale(n nomi) string {
	return "\n" + sitoGo(indirizzoGoBackup, n.base+suffissoGoBackup) + "\n" + sitoGo(indirizzoGoIsolata, n.base+suffissoGoIsolata)
}

// comandoSFTPFinto avvia il server SFTP finto nella rete interna, con l'alias sftp.esempio.invalid, dal binario del banco
// in sola lettura (come il bot finto); nessuna porta sull'host.
func comandoSFTPFinto(n nomi, banco string) []string {
	return []string{"run", "-d", "--name", n.base + suffissoSFTPFinto, "--network", n.rete, "--network-alias", aliasSFTPFinto, "--label", "grgo=1",
		"--init", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true", "--read-only",
		"--cpus", "1", "--memory", "256m", "--pids-limit", "64",
		"--log-opt", "max-size=10m", "--log-opt", "max-file=2",
		"--mount", "type=bind,src=" + banco + ",dst=/banco/banco,readonly",
		immagineBase, "/banco/banco", "sftp-finto", "-ascolta", ":" + portaSFTPFinto}
}

// comandoGoManuale avvia un Go delle schermate come il Go con Telegram, sui suoi dati e, se c'è, con il suo file
// dell'apparecchio.
func comandoGoManuale(n nomi, gestrip, suffisso, dati, conf string) []string {
	a := []string{"run", "-d", "--name", n.base + suffisso, "--network", n.rete, "--label", "grgo=1",
		"--init", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--read-only", "--tmpfs", "/tmp:uid=1000,gid=1000,mode=1777,size=64m",
		"--log-opt", "max-size=10m", "--log-opt", "max-file=2"}
	a = append(a, monta(gestrip, "/gestrip", true)...)
	a = append(a, monta(dati, "/data", false)...)
	if conf != "" {
		a = append(a, monta(conf, "/conf/apparecchio.conf", true)...)
	}
	a = append(a, monta(filepath.Join(n.dir, "stampa-finta"), cartellaStampaFinta, true)...)
	a = append(a, limitiContainer...)
	a = append(a, immagineBase, "/gestrip", "serve", "-db", "/data/gestrip.db")
	if conf != "" {
		a = append(a, "-config", "/conf/apparecchio.conf")
	}
	return append(a, "-interna", "0.0.0.0:47101", "-pubblica", "0.0.0.0:47102", "-senza-volume-cifrato", "-ascolto-non-locale",
		"-comandi-stampa", cartellaStampaFinta, opzioneSenzaLavori)
}

// protezioniPassoGo sono le opzioni dei comandi gestrip di un passo senza rete.
func protezioniPassoGo(n nomi, passo, gestrip string) []string {
	a := append(passoSenzaRete(n, passo),
		"--init", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--read-only", "--tmpfs", "/tmp:uid=1000,gid=1000,mode=1777,size=64m",
		"--log-opt", "max-size=10m", "--log-opt", "max-file=2")
	a = append(a, limitiContainer...)
	return append(a, monta(gestrip, "/gestrip", true)...)
}

// comandoBackupManuale è `gestrip backup -cartella` sulla copia sorgente della copia isolata, senza rete.
func comandoBackupManuale(n nomi, gestrip string) []string {
	a := protezioniPassoGo(n, passoBackupManuale, gestrip)
	a = append(a, monta(filepath.Join(n.dir, cartellaSorgenteIso), "/data", false)...)
	a = append(a, monta(filepath.Join(n.dir, cartellaArchiviIso), "/archivi", false)...)
	return append(a, immagineBase, "/gestrip", "backup", "-cartella", "/archivi", "-db", "/data/gestrip.db")
}

// comandoRipristinoManuale è `gestrip restore` dell'archivio (solo il nome) in go-isolata/dati, con la chiave dei backup
// della copia sorgente, senza rete.
func comandoRipristinoManuale(n nomi, gestrip, archivio string) []string {
	a := protezioniPassoGo(n, passoRipristinoMan, gestrip)
	a = append(a, monta(filepath.Join(n.dir, cartellaArchiviIso), "/archivi", true)...)
	a = append(a, monta(backup.FileChiave(filepath.Join(n.dir, cartellaSorgenteIso)), "/chiave", true)...)
	a = append(a, monta(filepath.Join(n.dir, cartellaGoIsolata), "/ripristino", false)...)
	return append(a, immagineBase, "/gestrip", "restore", "-archivio", "/archivi/"+archivio, "-cartella", "/ripristino/dati", "-chiave", "/chiave")
}

// seminaGoBackup prepara i dati del Go dei backup (fermo) con le funzioni del programma: la prima busta consegnata (o la
// prima busta) buttata nel cestino giorniCestinoScaduto giorni prima di adesso e l'avviso della D-130 della
// conservazione delle foto, adesso. Dà l'id della busta.
func seminaGoBackup(percorso string, adesso time.Time) (int64, error) {
	if _, err := os.Lstat(percorso); err != nil {
		return 0, fmt.Errorf("database del Go dei backup: %w", err)
	}
	d, err := db.Apri(percorso)
	if err != nil {
		return 0, err
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	var id int64
	err = d.Lettura.QueryRowContext(ctx, `SELECT id FROM buste WHERE cancellata_il IS NULL
		ORDER BY stato <> 'consegnata', id LIMIT 1`).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("busta da buttare nel cestino: %w", err)
	}
	prima := clock.NuovoFinto(adesso.AddDate(0, 0, -giorniCestinoScaduto))
	if _, err := buste.Nuove(d, prima).SpostaNelCestino(ctx, id, auditBanco); err != nil {
		return 0, fmt.Errorf("busta nel cestino: %w", err)
	}
	err = audit.Nuovo(d, clock.NuovoFinto(adesso)).Registra(ctx, audit.Contesto{Attore: attoreConservazione},
		buste.AzioneCancellazioneFotoSospesa, "photo_retention", "config", "skipped",
		map[string]any{"reason": "invalid_delete_after_months", "message": buste.MsgCancellazioneFotoSospesa})
	if err != nil {
		return 0, fmt.Errorf("avviso della conservazione: %w", err)
	}
	return id, nil
}

// gestripDiRuntime è il binario gestrip con cui banco su ha avviato l'istanza (runtime.json).
func gestripDiRuntime(n nomi) (string, error) {
	b, err := leggiPiccolo(filepath.Join(n.dir, "runtime.json"), 1<<20)
	if err != nil {
		return "", fmt.Errorf("runtime.json dell'istanza: %w", err)
	}
	var rt struct {
		Gestrip string `json:"gestrip"`
	}
	if err := json.Unmarshal(b, &rt); err != nil {
		return "", fmt.Errorf("runtime.json dell'istanza: %w", err)
	}
	if rt.Gestrip == "" {
		return "", errors.New("runtime.json: manca «gestrip»")
	}
	if err := percorsoAmmesso(rt.Gestrip); err != nil {
		return "", err
	}
	if _, err := os.Stat(rt.Gestrip); err != nil {
		return "", fmt.Errorf("binario gestrip dell'istanza: %w", err)
	}
	return rt.Gestrip, nil
}

// copiaInPausa copia la cartella dei dati src di un Go acceso (container) in dst, con il Go in pausa; lo -shm non si copia
// (SQLite lo rifà).
func copiaInPausa(n nomi, container, src, dst string) (err error) {
	if err := dentroIstanza(n, dst); err != nil {
		return err
	}
	if err := dockerFa("pause", container); err != nil {
		return fmt.Errorf("pausa di %s: %w", container, err)
	}
	defer func() {
		if e := dockerFa("unpause", container); e != nil {
			err = errors.Join(err, fmt.Errorf("fine della pausa di %s: %w", container, e))
		}
	}()
	if _, _, err := copiaAlbero(src, dst); err != nil {
		return fmt.Errorf("copia dei dati di %s: %w", container, err)
	}
	if err := os.Remove(filepath.Join(dst, "gestrip.db-shm")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// archivioUnico è il solo archivio del backup scritto in dir.
func archivioUnico(dir string) (string, error) {
	aa, err := filepath.Glob(filepath.Join(dir, "gestrip-backup-*"+backup.EstensioneArchivio))
	if err != nil {
		return "", err
	}
	if len(aa) != 1 {
		return "", fmt.Errorf("archivi del backup in %s: %d, ne serve uno", dir, len(aa))
	}
	return filepath.Base(aa[0]), nil
}

// preparaGoManuale prepara e accende i due Go delle schermate e il server SFTP finto; dà la funzione che li spegne
// (va chiamata anche dopo un errore: spegne quello che c'è).
func preparaGoManuale(n nomi) (func() error, error) {
	spegni := func() error {
		var errs []error
		for _, s := range []string{suffissoSFTPFinto, suffissoGoBackup, suffissoGoIsolata} {
			if dockerProva("container", "inspect", n.base+s) == nil {
				errs = append(errs, dockerFa("rm", "-f", n.base+s))
			}
		}
		return errors.Join(errs...)
	}
	gestrip, err := gestripDiRuntime(n)
	if err != nil {
		return spegni, err
	}
	banco, err := eseguibileBanco()
	if err == nil {
		banco, err = filepath.EvalSymlinks(banco)
	}
	if err != nil {
		return spegni, fmt.Errorf("binario del banco per il server SFTP finto: %w", err)
	}
	if err := percorsoAmmesso(banco); err != nil {
		return spegni, err
	}
	adesso := clock.Sistema{}.Adesso()
	fmt.Println("manuale: copia dei dati per il Go dei backup…")
	backupDati := filepath.Join(n.dir, cartellaGoBackup)
	if err := copiaInPausa(n, n.gox, filepath.Join(n.dir, "go-data"), backupDati); err != nil {
		return spegni, err
	}
	if _, err := seminaGoBackup(filepath.Join(backupDati, "gestrip.db"), adesso); err != nil {
		return spegni, err
	}
	conf := filepath.Join(n.dir, fileConfGoBackup)
	if err := scriviPrivato(conf, confGoBackup()); err != nil {
		return spegni, err
	}
	fmt.Println("manuale: backup e ripristino per la copia isolata…")
	sorgente := filepath.Join(n.dir, cartellaSorgenteIso)
	if err := copiaInPausa(n, n.base+"-gotg", filepath.Join(n.dir, cartellaGoTelegram), sorgente); err != nil {
		return spegni, err
	}
	if _, err := backup.CreaChiave(sorgente, adesso); err != nil {
		return spegni, fmt.Errorf("chiave dei backup della copia isolata: %w", err)
	}
	for _, d := range []string{cartellaArchiviIso, cartellaGoIsolata} {
		if err := os.Mkdir(filepath.Join(n.dir, d), 0o700); err != nil {
			return spegni, err
		}
	}
	if err := dockerFa(comandoBackupManuale(n, gestrip)...); err != nil {
		return spegni, fmt.Errorf("gestrip backup della copia isolata: %w", err)
	}
	archivio, err := archivioUnico(filepath.Join(n.dir, cartellaArchiviIso))
	if err != nil {
		return spegni, err
	}
	if err := dockerFa(comandoRipristinoManuale(n, gestrip, archivio)...); err != nil {
		return spegni, fmt.Errorf("gestrip restore della copia isolata: %w", err)
	}
	fmt.Println("manuale: server SFTP finto, Go dei backup e copia isolata…")
	for _, c := range [][]string{comandoSFTPFinto(n, banco),
		comandoGoManuale(n, gestrip, suffissoGoBackup, backupDati, conf),
		comandoGoManuale(n, gestrip, suffissoGoIsolata, filepath.Join(n.dir, cartellaGoIsolata, "dati"), "")} {
		if err := dockerFa(c...); err != nil {
			return spegni, err
		}
	}
	return spegni, nil
}
