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
// Dalla slice 197 gli stessi due Go servono anche ai capitoli 08, 13 e 14, sempre con le funzioni del programma prima
// dell'avvio (seminaGoBackup e seminaCopiaIsolata):
//
//   - sul Go dei backup: una consegna all'artigiano aperta il 12/03/2026 alle 15:04 con due buste e mai confermata
//     (buste.ApriConsegna e AggiungiAllaConsegna con l'orologio di quel giorno: il riquadro «Rimaste aperte dai giorni
//     scorsi»), un account Staff invitato e poi disattivato (accounts.Invita e Disattiva: «Mostra disattivati (1)») e un
//     link della password dimenticata del titolare (accounts.LinkDallaConsole, il comando `gestrip reset-link`): il
//     token va solo nel file privato go-backup-reset dell'istanza, che banco manuale monta nel container delle schermate
//     (mai in una foto, in un messaggio o nell'uscita), e vale 30 minuti;
//   - sulla copia sorgente della copia isolata, prima del backup: una vendita emessa e buttata nel cestino 45 giorni fa
//     (vendite.CreaBozza ed Emetti, buste.SpostaVenditaNelCestino con l'orologio indietro). Sta lì e non sul Go dei
//     backup perché la figura 12.4 fotografa tutto il cestino del Go dei backup, che deve restare con la sola busta.
//
// Dalla slice 218b il Go dei backup ha anche gli stati del capitolo 15 (goaggiornamenti.go): una prenotazione decaduta da
// `gestrip notte`, il giornale risolto a mano e lo stato dell'aiutante con il ritorno automatico.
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

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/vendite"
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
	// fileResetGoBackup è il file privato dell'istanza con il token del link della password dimenticata del Go dei backup
	// (slice 197); banco manuale lo monta in sola lettura in /banco/cred/reset del container delle schermate.
	fileResetGoBackup = "go-backup-reset"
	// Le persone e la vendita inventate della slice 197.
	emailDisattivato     = "marco.esempio@example.com"
	nomeDisattivato      = "Marco Esempio"
	articoloVenditaIso   = "Collana in oro rosa con pendente a goccia"
	acquirenteVenditaIso = "Quinto acquirente del manuale"
)

// aperturaConsegnaRimasta è quando si apre la consegna rimasta in raccolta del Go dei backup: tre giorni prima del giorno
// fisso delle figure (15/03/2026), sempre la stessa, così la riga dice «aperta il 12/03 alle 15:04» a ogni giro.
var aperturaConsegnaRimasta = time.Date(2026, 3, 12, 15, 4, 0, 0, clock.Roma)

// semiGoBackup è quello che seminaGoBackup ha preparato: la busta nel cestino, la consegna rimasta aperta, l'account
// disattivato e il token del link della password dimenticata (solo per il file privato: mai stamparlo).
type semiGoBackup struct {
	Busta, Consegna, Utente int64
	Reset                   string
}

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
// dell'apparecchio e la cartella dello stato dell'aiutante (slice 218b, in sola lettura dove il Go la cerca).
func comandoGoManuale(n nomi, gestrip, suffisso, dati, conf, stato string) []string {
	a := []string{"run", "-d", "--name", n.base + suffisso, "--network", n.rete, "--label", "grgo=1",
		"--init", "--user", "1000:1000", "--cap-drop", "ALL", "--security-opt", "no-new-privileges:true",
		"--read-only", "--tmpfs", "/tmp:uid=1000,gid=1000,mode=1777,size=64m",
		"--log-opt", "max-size=10m", "--log-opt", "max-file=2"}
	a = append(a, monta(gestrip, "/gestrip", true)...)
	a = append(a, monta(dati, "/data", false)...)
	if conf != "" {
		a = append(a, monta(conf, "/conf/apparecchio.conf", true)...)
	}
	if stato != "" {
		a = append(a, monta(stato, scambio.CartellaStato, true)...)
	}
	a = append(a, monta(filepath.Join(n.dir, "stampa-finta"), cartellaStampaFinta, true)...)
	a = append(a, limitiContainer...)
	a = append(a, immagineBase, "/gestrip", "serve", "-db", "/data/gestrip.db")
	if conf != "" {
		a = append(a, "-config", "/conf/apparecchio.conf")
	}
	return append(a, "-interna", "0.0.0.0:27101", "-pubblica", "0.0.0.0:27102", "-senza-volume-cifrato", "-ascolto-non-locale",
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
// conservazione delle foto, adesso (slice 196); la consegna rimasta in raccolta, l'account disattivato e il link della
// password dimenticata (slice 197).
func seminaGoBackup(percorso string, adesso time.Time) (semiGoBackup, error) {
	var s semiGoBackup
	if _, err := os.Lstat(percorso); err != nil {
		return s, fmt.Errorf("database del Go dei backup: %w", err)
	}
	d, err := db.Apri(percorso)
	if err != nil {
		return s, err
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	err = d.Lettura.QueryRowContext(ctx, `SELECT id FROM buste WHERE cancellata_il IS NULL
		ORDER BY stato <> 'consegnata', id LIMIT 1`).Scan(&s.Busta)
	if err != nil {
		return s, fmt.Errorf("busta da buttare nel cestino: %w", err)
	}
	prima := clock.NuovoFinto(adesso.AddDate(0, 0, -giorniCestinoScaduto))
	if _, err := buste.Nuove(d, prima).SpostaNelCestino(ctx, s.Busta, auditBanco); err != nil {
		return s, fmt.Errorf("busta nel cestino: %w", err)
	}
	ora := clock.NuovoFinto(adesso)
	err = audit.Nuovo(d, ora).Registra(ctx, audit.Contesto{Attore: attoreConservazione},
		buste.AzioneCancellazioneFotoSospesa, "photo_retention", "config", "skipped",
		map[string]any{"reason": "invalid_delete_after_months", "message": buste.MsgCancellazioneFotoSospesa})
	if err != nil {
		return s, fmt.Errorf("avviso della conservazione: %w", err)
	}
	if s.Consegna, err = seminaConsegnaRimasta(ctx, d); err != nil {
		return s, err
	}
	inv, err := accounts.NuoviInviti(d, ora).Invita(ctx, emailDisattivato, nomeDisattivato, accounts.Dipendente, auditBanco)
	if err != nil {
		return s, fmt.Errorf("account da disattivare: %w", err)
	}
	if err := accounts.NuoviUtenti(d, ora).Disattiva(ctx, inv.UtenteID, auditBanco); err != nil {
		return s, fmt.Errorf("account disattivato: %w", err)
	}
	s.Utente = inv.UtenteID
	if s.Reset, _, _, err = accounts.NuovoRecupero(d, ora).LinkDallaConsole(ctx); err != nil {
		return s, fmt.Errorf("link della password dimenticata: %w", err)
	}
	return s, nil
}

// seminaConsegnaRimasta apre il giorno di aperturaConsegnaRimasta una consegna al primo artigiano per nome e ci mette due
// buste libere con un'etichetta che nessun'altra busta ha, lette come dallo scanner; non la conferma. Dà la consegna.
func seminaConsegnaRimasta(ctx context.Context, d *db.DB) (int64, error) {
	var artigiano int64
	if err := d.Lettura.QueryRowContext(ctx, `SELECT id FROM artigiani ORDER BY nome, id LIMIT 1`).Scan(&artigiano); err != nil {
		return 0, fmt.Errorf("artigiano della consegna rimasta aperta: %w", err)
	}
	// Tutte le etichette fuori dal cestino, lette come le legge la consegna (buste.NormalizzaCodice): va bene solo
	// un'etichetta che nessun'altra busta ha, così lo scanner trova proprio quella busta.
	rr, err := d.Lettura.QueryContext(ctx, `SELECT id, codice_qr, compro_oro = 0 AND stato NOT IN ('consegnata', 'annullata')
		AND consegna_artigiano_id IS NULL FROM buste WHERE cancellata_il IS NULL AND codice_qr IS NOT NULL ORDER BY id`)
	if err != nil {
		return 0, err
	}
	type libera struct {
		id     int64
		codice string
	}
	var candidate []libera
	quante := map[string]int{}
	for rr.Next() {
		var l libera
		var buona bool
		if err := rr.Scan(&l.id, &l.codice, &buona); err != nil {
			_ = rr.Close() // l'errore della lettura è quello che conta
			return 0, err
		}
		quante[buste.NormalizzaCodice(l.codice)]++
		if buona {
			candidate = append(candidate, l)
		}
	}
	if err := errors.Join(rr.Err(), rr.Close()); err != nil {
		return 0, err
	}
	var ll []libera
	for _, l := range candidate {
		if quante[buste.NormalizzaCodice(l.codice)] == 1 && len(ll) < 2 {
			ll = append(ll, l)
		}
	}
	if len(ll) != 2 {
		return 0, fmt.Errorf("buste libere con un'etichetta sola per la consegna rimasta aperta: %d, ne servono 2", len(ll))
	}
	b := buste.Nuove(d, clock.NuovoFinto(aperturaConsegnaRimasta))
	id, err := b.ApriConsegna(ctx, artigiano)
	if err != nil {
		return 0, fmt.Errorf("consegna rimasta aperta: %w", err)
	}
	for _, l := range ll {
		a, err := b.AggiungiAllaConsegna(ctx, id, l.codice, buste.LetturaScansione)
		if err != nil {
			return 0, fmt.Errorf("busta %d nella consegna rimasta aperta: %w", l.id, err)
		}
		if a.Busta.ID != l.id {
			return 0, fmt.Errorf("la consegna rimasta aperta ha preso la busta %d al posto della %d", a.Busta.ID, l.id)
		}
	}
	return id, nil
}

// seminaCopiaIsolata prepara la copia sorgente della copia isolata (prima del backup) con le funzioni del programma: una
// vendita inventata emessa e buttata nel cestino giorniCestinoScaduto giorni prima di adesso. Dà l'id della vendita.
func seminaCopiaIsolata(percorso string, adesso time.Time) (int64, error) {
	if _, err := os.Lstat(percorso); err != nil {
		return 0, fmt.Errorf("database della copia isolata: %w", err)
	}
	d, err := db.Apri(percorso)
	if err != nil {
		return 0, err
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	prima := clock.NuovoFinto(adesso.AddDate(0, 0, -giorniCestinoScaduto))
	v := vendite.Nuove(d, prima)
	campo := func(s string) *string { return &s }
	id, err := v.CreaBozza(ctx, vendite.ModuloBozza{"sale_on": campo("2026-01-10"), "channel": campo("eBay"),
		"item_description": campo(articoloVenditaIso), "buyer_display_name": campo(acquirenteVenditaIso)}, auditBanco)
	if err != nil {
		return 0, fmt.Errorf("bozza della vendita nel cestino: %w", err)
	}
	if _, err := v.Emetti(ctx, id, auditBanco); err != nil {
		return 0, fmt.Errorf("emissione della vendita nel cestino: %w", err)
	}
	if err := buste.Nuove(d, prima).SpostaVenditaNelCestino(ctx, id, auditBanco); err != nil {
		return 0, fmt.Errorf("vendita nel cestino: %w", err)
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
		if err := os.Remove(filepath.Join(n.dir, fileResetGoBackup)); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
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
	semi, err := seminaGoBackup(filepath.Join(backupDati, "gestrip.db"), adesso)
	if err != nil {
		return spegni, err
	}
	if err := scriviPrivato(filepath.Join(n.dir, fileResetGoBackup), semi.Reset+"\n"); err != nil {
		return spegni, err
	}
	conf := filepath.Join(n.dir, fileConfGoBackup)
	if err := scriviPrivato(conf, confGoBackup()); err != nil {
		return spegni, err
	}
	fmt.Println("manuale: aggiornamenti del Go dei backup (prenotazione e gestrip notte, giornale, stato dell'aiutante)…")
	if err := preparaAggiornamentiGoBackup(n, gestrip, backupDati); err != nil {
		return spegni, err
	}
	fmt.Println("manuale: backup e ripristino per la copia isolata…")
	sorgente := filepath.Join(n.dir, cartellaSorgenteIso)
	if err := copiaInPausa(n, n.base+"-gotg", filepath.Join(n.dir, cartellaGoTelegram), sorgente); err != nil {
		return spegni, err
	}
	if _, err := seminaCopiaIsolata(filepath.Join(sorgente, "gestrip.db"), adesso); err != nil {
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
		comandoGoManuale(n, gestrip, suffissoGoBackup, backupDati, conf, filepath.Join(n.dir, cartellaScambioGoBackup)),
		comandoGoManuale(n, gestrip, suffissoGoIsolata, filepath.Join(n.dir, cartellaGoIsolata, "dati"), "", "")} {
		if err := dockerFa(c...); err != nil {
			return spegni, err
		}
	}
	return spegni, nil
}
