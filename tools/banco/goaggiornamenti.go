package main

// Le figure del capitolo 15 (slice 218b, D-232) sul Go dei backup delle schermate (gomanuale.go), accese solo da `banco
// manuale`. Il Go dei backup gira con i lavori automatici spenti, come gli altri Go del banco: senza la pagina offre
// soltanto da guardare, ed è proprio quello che queste figure mostrano. Prima dell'avvio, sulla sua copia dei dati e con
// le funzioni del programma:
//
//   - una prenotazione dell'aggiornamento notturno alla versione 1.4.1 (prenotazione.Scrivi, il formato vero), poi
//     `gestrip notte` vero in un container di passo senza rete con i dati montati dove li cerca (/var/lib/gestrip):
//     la cartella dei download non c'è, quindi la fa decadere con il suo motivo (riquadro «Aggiorna stanotte» con
//     «Decaduta: …»). Esce con 1, che qui è l'esito atteso: si controlla il file;
//   - il giornale delle operazioni con un aggiornamento da 1.3.0 a 1.4.0 rimasto a metà (giornale.IniziaConId fino al
//     passo «avvio e controllo», lucchetto lasciato: «interrotta») e sbloccato a mano dal tecnico (giornale.Risolvi,
//     quello che fa `gestrip giornale risolvi`): «Risolta a mano dal tecnico il … (era: aggiornamento da … a …)». Con
//     l'orologio delle figure, così data e ora non dipendono dal giro;
//   - il file di stato dell'aiutante con il ritorno automatico di quell'aggiornamento (aggiorna.AggiornaMassimo e
//     RegistraScambio, quello che scrive l'aiutante), in una cartella dell'istanza montata in sola lettura dove il Go lo
//     cerca (/var/lib/gestrip-scambio): «Ultimo scambio dell'aiutante» con «tornato da solo alla versione di prima».
//
// /opt/gestrip non c'è nel container: la pagina «Torna alla versione di prima» dice «Adesso non c'è un aggiornamento da
// disfare.» con il motivo per il tecnico. Niente cambia nel codice del programma.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/prenotazione"
	"github.com/L0cutus/gestrip/internal/scambio"
)

const (
	// cartellaScambioGoBackup è la cartella dell'istanza con il file di stato dell'aiutante del Go dei backup, montata in
	// sola lettura in scambio.CartellaStato.
	cartellaScambioGoBackup = "go-backup-scambio"
	// passoNotteManuale è il container di passo di `gestrip notte` sui dati del Go dei backup.
	passoNotteManuale = "notteman"
	// cartellaDownloadAggiornamenti è la cartella dei download degli aggiornamenti nella cartella dei dati
	// (cartellaDownload in cmd/gestrip): non ci deve essere, perché la prenotazione decada con il motivo della figura.
	cartellaDownloadAggiornamenti = "aggiornamenti"
	// Le versioni e l'id inventati delle figure: l'aggiornamento da 1.3.0 a 1.4.0 tornato indietro da solo, la 1.4.1
	// prenotata dopo.
	versioneDiPrimaManuale   = "1.3.0"
	versioneNuovaManuale     = "1.4.0"
	versionePrenotataManuale = "1.4.1"
	idAggiornamentoManuale   = "218b0000000000000000000000000015"
	// utentePrenotazioneManuale è chi ha prenotato (la pagina non lo mostra per una prenotazione decaduta).
	utentePrenotazioneManuale = "titolare"
	notaRisoluzioneManuale    = "Controllato: la 1.3.0 è tornata da sola e risponde, niente da recuperare."
	// messaggioRitornoManuale ha la forma del messaggio dell'aiutante dopo un ritorno (internal/scambio/flusso.go):
	// motivo, versione di prima e dove sono i dati della nuova (il file gestrip.db.dopo-… nella cartella dei dati).
	messaggioRitornoManuale = "la versione nuova non risponde: ritorno alla versione " + versioneDiPrimaManuale +
		" con il database di prima (tutti i login annullati); i dati della versione nuova sono in " +
		"/var/lib/gestrip/gestrip.db.dopo-20260314-220600-" + idAggiornamentoManuale
	// motivoDecadutaManuale è l'inizio del motivo con cui gestrip notte fa decadere la prenotazione senza la cartella dei
	// download (cmd/gestrip/notte.go): un altro motivo vuol dire che il comando ha preso un'altra strada.
	motivoDecadutaManuale = "la cartella dei download degli aggiornamenti non c'è più"
	// operazioneAggiornamentoManuale e passiAggiornamentoManuale sono quelli di gestrip aggiorna (cmd/gestrip/aggiorna.go).
	operazioneAggiornamentoManuale = "aggiornamento"
)

var (
	passiAggiornamentoManuale = []string{"backup a caldo verificato", "avvio e controllo"}
	// Le ore delle figure: l'aggiornamento la sera prima del giorno fisso (15/03/2026), la risoluzione e la prenotazione
	// il giorno fisso.
	inizioAggiornamentoManuale  = time.Date(2026, 3, 14, 23, 0, 0, 0, clock.Roma)
	ritornoAggiornamentoManuale = time.Date(2026, 3, 14, 23, 6, 0, 0, clock.Roma)
	risoluzioneManuale          = time.Date(2026, 3, 15, 9, 10, 0, 0, clock.Roma)
	prenotazioneManuale         = time.Date(2026, 3, 15, 18, 20, 0, 0, clock.Roma)
)

// seminaAggiornamentiGoBackup scrive nei dati del Go dei backup (fermo) la prenotazione e il giornale risolto a mano, e in
// stato il file di stato dell'aiutante.
func seminaAggiornamentiGoBackup(dati, stato string) error {
	if _, err := os.Lstat(filepath.Join(dati, cartellaDownloadAggiornamenti)); !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("il Go dei backup ha già la cartella dei download degli aggiornamenti, o non si legge (%v): gestrip "+
			"notte non farebbe decadere la prenotazione con il motivo della figura", err)
	}
	// Solo il file, come lo scrive serve: la riga d'audit updates.booked che serve scrive con la prenotazione vera non c'è.
	// Le figure non la guardano (la pagina legge solo il file, e gestrip notte non cerca l'audit); il registro attività
	// del Go dei backup è fotografato solo con l'attore della conservazione (figura 12.7).
	impronta := sha256.Sum256([]byte("manifest inventato della versione " + versionePrenotataManuale + " del manuale"))
	p := prenotazione.Prenotazione{Operazione: prenotazione.OperazioneAggiorna, Versione: versionePrenotataManuale,
		SHA256: hex.EncodeToString(impronta[:]), Utente: utentePrenotazioneManuale, Quando: prenotazioneManuale}
	if err := prenotazione.Scrivi(prenotazione.Percorso(dati), p); err != nil {
		return fmt.Errorf("prenotazione del Go dei backup: %w", err)
	}
	if err := giornaleRisoltoAMano(dati); err != nil {
		return fmt.Errorf("giornale del Go dei backup: %w", err)
	}
	file := filepath.Join(stato, filepath.Base(scambio.FileStato))
	if err := aggiorna.AggiornaMassimo(file, versioneNuovaManuale); err != nil {
		return fmt.Errorf("stato dell'aiutante del Go dei backup: %w", err)
	}
	if err := aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: aggiorna.EsitoRitornato, Id: idAggiornamentoManuale,
		Da: versioneDiPrimaManuale, A: versioneNuovaManuale, Quando: ritornoAggiornamentoManuale,
		Messaggio: messaggioRitornoManuale}); err != nil {
		return fmt.Errorf("stato dell'aiutante del Go dei backup: %w", err)
	}
	return nil
}

// giornaleRisoltoAMano lascia a metà un aggiornamento (al passo dell'avvio, lucchetto lasciato: «interrotta») e lo
// sblocca come il tecnico.
func giornaleRisoltoAMano(dati string) (err error) {
	l, err := giornale.Prendi(dati)
	if err != nil {
		return err
	}
	op, err := giornale.IniziaConId(l, clock.NuovoFinto(inizioAggiornamentoManuale), operazioneAggiornamentoManuale,
		versioneDiPrimaManuale, versioneNuovaManuale, idAggiornamentoManuale, passiAggiornamentoManuale)
	if err == nil {
		err = errors.Join(op.Passo(1), op.Passo(2))
	}
	if err = errors.Join(err, l.Rilascia()); err != nil {
		return err
	}
	if l, err = giornale.Prendi(dati); err != nil {
		return err
	}
	_, err = giornale.Risolvi(l, clock.NuovoFinto(risoluzioneManuale), notaRisoluzioneManuale)
	return errors.Join(err, l.Rilascia())
}

// comandoNotteManuale è `gestrip notte` sui dati del Go dei backup, senza rete: i dati vanno nella cartella fissa del
// comando (scambio.CartellaDati, la cartella di dbDiDefault).
func comandoNotteManuale(n nomi, gestrip, dati string) []string {
	a := protezioniPassoGo(n, passoNotteManuale, gestrip)
	a = append(a, monta(dati, scambio.CartellaDati, false)...)
	return append(a, immagineBase, "/gestrip", "notte")
}

// notteGoBackup lancia gestrip notte e vuole la prenotazione decaduta con il motivo della cartella dei download: il
// rifiuto del comando (uscita 1, niente cambiato) è quello atteso, un'uscita 0 vuol dire che non l'ha fatta decadere.
func notteGoBackup(n nomi, gestrip, dati string) error {
	errNotte := dockerFa(comandoNotteManuale(n, gestrip, dati)...)
	if err := prenotazioneDecaduta(dati); err != nil {
		return errors.Join(fmt.Errorf("gestrip notte sul Go dei backup: %w", err), errNotte)
	}
	if errNotte == nil {
		return errors.New("gestrip notte sul Go dei backup: uscito con 0, ma facendo decadere la prenotazione deve uscire " +
			"con 1 (rifiuto, niente cambiato)")
	}
	return nil
}

// prenotazioneDecaduta controlla che la prenotazione dei dati ci sia e sia decaduta.
func prenotazioneDecaduta(dati string) error {
	p, presente, err := prenotazione.Leggi(prenotazione.Percorso(dati))
	switch {
	case err != nil:
		return err
	case !presente:
		return errors.New("la prenotazione non c'è")
	case p.Decaduta == nil:
		return errors.New("la prenotazione non è decaduta")
	case !strings.Contains(p.Decaduta.Motivo, motivoDecadutaManuale):
		return fmt.Errorf("la prenotazione è decaduta per un altro motivo: «%s», atteso «%s…»", p.Decaduta.Motivo,
			motivoDecadutaManuale)
	}
	return nil
}

// preparaAggiornamentiGoBackup prepara gli stati del capitolo 15 sul Go dei backup (fermo): la cartella dello stato
// dell'aiutante, i semi e gestrip notte.
func preparaAggiornamentiGoBackup(n nomi, gestrip, dati string) error {
	stato := filepath.Join(n.dir, cartellaScambioGoBackup)
	if err := dentroIstanza(n, stato); err != nil {
		return err
	}
	if err := os.Mkdir(stato, 0o700); err != nil {
		return err
	}
	if err := seminaAggiornamentiGoBackup(dati, stato); err != nil {
		return err
	}
	return notteGoBackup(n, gestrip, dati)
}
