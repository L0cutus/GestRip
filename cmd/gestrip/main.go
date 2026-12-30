// Comando gestrip: il binario unico dell'apparecchio.
//
//	gestrip serve [-db FILE] [-config FILE] [-interna IND] [-pubblica IND]
//	gestrip reset-link [-url https://HOST[:PORTA]] [-db FILE] [-config FILE]
//	gestrip invito -email EMAIL [-ruolo titolare|dipendente] [-nome NOME] [-url https://HOST[:PORTA]] [-db FILE] [-config FILE]
//	gestrip primo-titolare [-url https://HOST[:PORTA]] [-db FILE] [-config FILE]
//	gestrip import -sintetico|-autorizzato -riferimento "CHI E QUANDO" -sorgente FILE -sha256 HEX [-dimensione BYTE] -destinazione FILE -report FILE
//	gestrip verifica-modello -indirizzo URL -modello NOME [-casi FILE,…] [-oreficerie NOMI] [-per-categoria N]
//	gestrip verifica-modello -candidato NOME [-programma FILE] [-porta N] [-cartella CARTELLA] [-config FILE] [-casi FILE,…] [-per-categoria N]
//	gestrip esporta-dettati [-db FILE] FILE.jsonl
//	gestrip modelli elenco|scarica|verifica [-cartella CARTELLA] [-catalogo FILE] [NOME]
//
// Il file -config (di default /etc/gestrip/apparecchio.conf, lo scrive l'installer) dà gli
// indirizzi delle due facce su cui si costruiscono i link: l'interna per reset e inviti, la
// pubblica per il link cliente /r/ di una busta nuova (senza, serve parte e la pagina dice che il
// link non si può mostrare):
//
//	indirizzo_interno = https://negozio.tailnet.ts.net:8443
//	indirizzo_pubblico = https://negozio.tailnet.ts.net
//
// e, se ci sono, i sidecar dell'IA che serve avvia e sorveglia (PIANO §1.8; di default nessuno):
//
//	sidecar_estrazione_modello = NOME
//	sidecar_estrazione_programma = /opt/gestrip/current/llama-server
//	sidecar_estrazione_porta = 27301
//
// L'estrazione ha la ricetta fissa (slice 203): NOME è un modello del catalogo (gestrip modelli elenco), gli argomenti
// li compone GestRip e il modello si verifica prima di ogni avvio; le porte stanno fuori da quelle effimere. Se il
// programma non c'è serve parte lo stesso, con l'estrazione ferma e un avviso al titolare (slice 260).
//
// serve parte solo se la cartella del database sta su un volume cifrato (LUKS, OPS-12), se le due
// facce ascoltano su loopback e se nell'ambiente non c'è un segreto come valore (SECRET_KEY_BASE,
// LEGACY_WARRANTY_SECRET: OPS-13). Le opzioni che spengono i primi due controlli, solo per lo
// sviluppo e il banco, sono in docs/SVILUPPO.md: i rifiuti non le nominano.
//
// Uno stop (SIGTERM, SIGINT) che arriva mentre serve si avvia non è un errore: serve esce con 0.
//
// import porta il SQLite in chiaro dello standalone in un database Go nuovo (PIANO T2) e scrive il
// report; esce con 0 solo con il verdetto «riconciliato». Come serve, vuole la cartella della
// destinazione su un volume cifrato.
//
// verifica-modello è il banco del modello di estrazione (slice 112): manda i dettati inventati di
// bench/modello/ (dentro il binario) al server dato come la nuova busta e stampa il punteggio per campo e i tempi, mai
// un dettato. Non apre database e non manda chiavi. Con -candidato NOME (slice 205, D-208) accende un llama-server suo
// con un modello del catalogo, gli manda il banco e dice se il candidato è promuovibile: uscita 0 promuovibile, 3 non
// promuovibile, 1 corsa interrotta, server che non parte, memoria insufficiente o modello non verificato (candidato.go).
//
// reset-link, primo-titolare, invito, esporta-dettati, chiave-backup, backup, chiave-sftp, backup-remoto, prova-backup e
// verifica-backup (slice console, D-227) non si lanciano da root e prendono il lucchetto del giornale delle operazioni
// nella cartella di -db; tutti tranne verifica-backup rifiutano anche un giornale fermo e una richiesta di scambio
// (guardia_console.go).
//
// esporta-dettati (slice 117) scrive in un file nuovo, del solo proprietario, i dettati raccolti per l'addestramento con
// nomi e telefoni inventati, poi cancella le righe lette; stampa solo numeri.
//
// modelli (slice 202) scarica i pesi dei modelli dell'IA del catalogo in /var/lib/gestrip-models,
// con ripresa, controllo dello spazio e dello SHA-256, senza mai sovrascrivere un modello; verifica
// quelli che ci sono (modelli.go).
//
// versione stampa la versione del programma, messa al build con -ldflags -X (internal/versione; senza: «sviluppo»).
// verifica-pacchetto CARTELLA (slice 208, D-209) verifica firma, versione e file di un pacchetto di aggiornamento senza
// installare né scrivere niente: uscita 0 buono, 1 rifiutato, 2 uso sbagliato (pacchetto.go).
//
// notte (slice 213b, D-229) installa l'aggiornamento prenotato dal titolare con «Aggiorna stanotte»: lo lancia solo
// gestrip-notte.timer alle 23:00 (deploy/), senza argomenti, con lo stesso giro di aggiorna (notte.go).
//
// torna-indietro [-conferma PAROLA] (slice 214, D-224; la parola è tornaindietro.Parola, oggi TORNA-INDIETRO) rimette la versione di prima dell'ultimo aggiornamento
// riuscito con il database di prima; quello scritto dopo va da parte (torna_indietro.go).
//
// scambio (slice 211b, D-214) è l'aiutante root dell'aggiornamento: lo lancia solo gestrip-scambio.service (deploy/),
// senza argomenti e con i percorsi fissi nel codice (internal/scambio).
//
// ricostruisci-stato (slice 289a, D-292) è del tecnico, da root e a servizi fermi: rifà lo stato dell'aiutante quando il file è rovinato.
// Senza -conferma RICOSTRUISCI guarda soltanto (ricostruisci_stato.go).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/firmephoenix"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/importer"
	"github.com/L0cutus/gestrip/internal/jobs"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/printing"
	"github.com/L0cutus/gestrip/internal/pulizia"
	"github.com/L0cutus/gestrip/internal/ratelimit"
	"github.com/L0cutus/gestrip/internal/scambio"
	"github.com/L0cutus/gestrip/internal/segreti"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/tornaindietro"
	"github.com/L0cutus/gestrip/internal/uscita"
	"github.com/L0cutus/gestrip/internal/vendite"
	"github.com/L0cutus/gestrip/internal/versione"
	"github.com/L0cutus/gestrip/internal/web"
)

func main() {
	if len(os.Args) < 2 {
		uso()
	}
	// Il processo tiene in memoria la chiave del server: niente core dump (OPS-13).
	if err := segreti.NonScaricabile(); err != nil {
		fmt.Fprintln(os.Stderr, "gestrip:", err)
		os.Exit(1)
	}
	switch os.Args[1] {
	case "serve":
		fs := flag.NewFlagSet("serve", flag.ExitOnError)
		o := opzioniDiServe(fs)
		_ = fs.Parse(os.Args[2:]) // ExitOnError: con un errore esce da sola
		o.DB = databaseOppureEsce(o.DB)
		o.inAvvio = avvioDeiTest
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		// «in ascolto» dice che le facce servono e serve aspetta il segnale. Un SIGTERM che arriva
		// prima interrompe l'avvio a metà: è uno stop, non un errore (uscita 0, ADM-20).
		inAscolto := func(interna, pubblica net.Addr) {
			fmt.Fprintf(os.Stderr, "gestrip: in ascolto: interna %s, pubblica %s\n", interna, pubblica)
		}
		err := serve(ctx, *o, inAscolto)
		switch {
		case err == nil:
		case err == errFermatoInAvvio: // proprio lui: insieme a un altro errore (la chiusura del database) è un'uscita 1
			fmt.Fprintln(os.Stderr, "gestrip:", err)
		default:
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case "reset-link":
		fs := flag.NewFlagSet("reset-link", flag.ExitOnError)
		o := opzioniReset{}
		fs.StringVar(&o.DB, "db", "/var/lib/gestrip/gestrip.db", "file del database")
		fs.StringVar(&o.Config, "config", apparecchio.PercorsoConfigurazione, "file di configurazione del PC")
		fs.StringVar(&o.URL, "url", "", "solo per questo link, al posto di indirizzo_interno del file di configurazione")
		_ = fs.Parse(os.Args[2:]) // ExitOnError: con un errore esce da sola
		if err := argomentiFiniti(fs.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		o.DB = databaseOppureEsce(o.DB)
		if !terminale(os.Stdout) {
			fmt.Fprintln(os.Stderr, "gestrip: il link si stampa solo su un terminale (non su un file, una pipe o il journal)")
			os.Exit(1)
		}
		if err := resetLink(context.Background(), o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case "primo-titolare":
		fs := flag.NewFlagSet("primo-titolare", flag.ExitOnError)
		o := opzioniPrimo{}
		fs.StringVar(&o.DB, "db", "/var/lib/gestrip/gestrip.db", "file del database")
		fs.StringVar(&o.Config, "config", apparecchio.PercorsoConfigurazione, "file di configurazione del PC")
		fs.StringVar(&o.URL, "url", "", "solo per questo link, al posto di indirizzo_interno del file di configurazione")
		_ = fs.Parse(os.Args[2:]) // ExitOnError: con un errore esce da sola
		if err := argomentiFiniti(fs.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		o.DB = databaseOppureEsce(o.DB)
		if !terminale(os.Stdout) {
			fmt.Fprintln(os.Stderr, "gestrip: il link si stampa solo su un terminale (non su un file, una pipe o il journal)")
			os.Exit(1)
		}
		if err := primoTitolare(context.Background(), o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case "invito":
		fs := flag.NewFlagSet("invito", flag.ExitOnError)
		o := opzioniInvito{}
		fs.StringVar(&o.DB, "db", "/var/lib/gestrip/gestrip.db", "file del database")
		fs.StringVar(&o.Config, "config", apparecchio.PercorsoConfigurazione, "file di configurazione del PC")
		fs.StringVar(&o.URL, "url", "", "solo per questo link, al posto di indirizzo_interno del file di configurazione")
		fs.StringVar(&o.Email, "email", "", "email dell'account da invitare (o in attesa della password)")
		fs.StringVar(&o.Nome, "nome", "", "nome, solo per un account nuovo (facoltativo)")
		fs.StringVar(&o.Ruolo, "ruolo", "", "titolare o dipendente, solo per un account nuovo (di default dipendente)")
		_ = fs.Parse(os.Args[2:]) // ExitOnError: con un errore esce da sola
		if err := argomentiFiniti(fs.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		o.DB = databaseOppureEsce(o.DB)
		if !terminale(os.Stdout) {
			fmt.Fprintln(os.Stderr, "gestrip: il link si stampa solo su un terminale (non su un file, una pipe o il journal)")
			os.Exit(1)
		}
		if err := invito(context.Background(), o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case imaging.ComandoFiglio:
		// Il processo figlio delle foto (tema H): lo avvia imaging.Lavoratore, con l'ambiente vuoto,
		// la foto sullo standard input e il risultato sullo standard output.
		os.Exit(imaging.Figlio(os.Args[2:], os.Stdin, os.Stdout))
	case "import":
		fs := flag.NewFlagSet("import", flag.ExitOnError)
		o := opzioniDiImport(fs)
		_ = fs.Parse(os.Args[2:]) // ExitOnError: con un errore esce da sola
		if err := argomentiFiniti(fs.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		o.dopoTabella = importDeiTest
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		es, err := importa(ctx, *o, os.Stderr)
		if es.Report != "" {
			fmt.Fprintf(os.Stderr, "gestrip: import %s: verdetto %s; report %s; sha256 della sorgente %s; righe lette %d, scritte %d\n",
				es.Modalita, es.Verdetto, es.Report, es.Sha256, es.Lette, es.Scritte)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
		}
		if err != nil || es.Verdetto != importer.Riconciliato {
			stop()
			os.Exit(1)
		}
	case "verifica-modello":
		fs := flag.NewFlagSet("verifica-modello", flag.ExitOnError)
		o := opzioniDiVerifica(fs)
		_ = fs.Parse(os.Args[2:]) // ExitOnError: con un errore esce da sola
		visteCandidato(fs, o)
		if err := argomentiFiniti(fs.Args()); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := verificaModello(ctx, *o, os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(codiceDUscita(err))
		}
	case "esporta-dettati":
		o, err := opzioniDiEsporta(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := esportaDettati(ctx, o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", messaggioEsportazione(err))
			stop()
			os.Exit(1)
		}
	case "modelli":
		o, err := opzioniDiModelli(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := comandoModelli(ctx, o, modelli.Nuovo(), os.Stdout, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			if errors.Is(err, errUsoModelli) || errors.Is(err, errModelloSconosciuto) {
				os.Exit(2)
			}
			os.Exit(1)
		}
	case "chiave-backup":
		o, err := opzioniDiChiave(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		// La chiave privata si mostra una volta sola: solo su un terminale, prima di crearla.
		if !terminale(os.Stdout) {
			fmt.Fprintln(os.Stderr, "gestrip: la chiave dei backup si mostra solo su un terminale (non su un file, una pipe o il journal)")
			os.Exit(1)
		}
		if err := chiaveBackup(o, os.Stdout, clock.Sistema{}); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case "backup":
		o, err := opzioniDiBackup(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := faiBackup(ctx, o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "chiave-sftp":
		o, err := opzioniDiChiaveSFTP(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		if err := chiaveSFTP(o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case "backup-remoto":
		o, err := opzioniDiBackupRemoto(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := backupRemoto(ctx, o, os.Stdout, clock.Sistema{}); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "verifica-backup":
		o, err := opzioniDiVerificaBackup(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := verificaBackup(ctx, o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "restore", "ripristina": // ripristina è l'alias italiano (D-118 (f))
		o, err := opzioniDiRipristino(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := ripristina(ctx, o, os.Stdout, os.Stdin, os.Stderr); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "conferma-ripristino":
		o, err := opzioniDiConfermaRipristino(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := confermaRipristino(ctx, o, os.Stdout, os.Stdin); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "prova-backup":
		o, err := opzioniDiProvaBackup(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := provaBackup(ctx, o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "versione":
		if err := comandoVersione(os.Args[2:], os.Stdout, versione.Versione); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
	case "verifica-pacchetto":
		cartella, err := cartellaDaVerificare(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		if err := comandoVerificaPacchetto(cartella, os.Stdout, verificaDelProgramma(versione.Versione)); err != nil {
			fmt.Fprintln(os.Stderr, messaggioVerificaPacchetto(err))
			os.Exit(1)
		}
	case "scambio":
		os.Exit(scambio.Comando(os.Args[2:], os.Stderr, versione.Versione))
	case scambio.ComandoCopia: // la lancia l'aiutante dello scambio (slice 212), non il tecnico
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := comandoCopiaPerIlRitorno(ctx, os.Args[2:], datiDellaMacchina, clock.Sistema{}); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(1)
		}
	case "aggiorna":
		cartella, err := cartellaDaAggiornare(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := contestoDiAggiorna()
		defer stop()
		if err := ambienteVeroAggiorna(versione.Versione).esegui(ctx, cartella, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", messaggioAggiorna(err))
			stop()
			os.Exit(codiceAggiorna(err))
		}
	case "notte": // lo lancia gestrip-notte.timer alle 23:00 (slice 213b, D-229), non il tecnico
		if err := argomentiNotte(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := contestoDiAggiorna()
		defer stop()
		if err := ambienteVeroAggiorna(versione.Versione).notte(ctx, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", messaggioAggiorna(err))
			stop()
			os.Exit(codiceAggiorna(err))
		}
	case "torna-indietro":
		conferma, data, err := opzioniTornaIndietro(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		ctx, stop := contestoDiAggiorna()
		defer stop()
		if err := ambienteVeroAggiorna(versione.Versione).tornaIndietro(ctx, conferma, data, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			stop()
			os.Exit(codiceAggiorna(err))
		}
	case "giornale":
		o, err := opzioniDiGiornale(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		if err := comandoGiornale(o, os.Stdout, clock.Sistema{}); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	case scambio.ComandoRicostruisci:
		o, err := opzioniDiRicostruisci(os.Args[2:])
		if err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(2)
		}
		if err := scambio.RicostruisciStato(context.Background(), versione.Versione, o, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gestrip:", err)
			os.Exit(1)
		}
	default:
		uso()
	}
}

func uso() {
	fmt.Fprintln(os.Stderr, "uso: gestrip serve [-db FILE] [-config FILE] [-interna IND] [-pubblica IND]")
	fmt.Fprintln(os.Stderr, "     gestrip reset-link [-url https://HOST[:PORTA]] [-db FILE] [-config FILE]")
	fmt.Fprintln(os.Stderr, "     gestrip invito -email EMAIL [-ruolo titolare|dipendente] [-nome NOME] [-url https://HOST[:PORTA]] [-db FILE] [-config FILE]")
	fmt.Fprintln(os.Stderr, "     gestrip primo-titolare [-url https://HOST[:PORTA]] [-db FILE] [-config FILE]")
	fmt.Fprintln(os.Stderr, "     gestrip import -sintetico|-autorizzato -riferimento \"CHI E QUANDO\" -sorgente FILE -sha256 HEX [-dimensione BYTE] -destinazione FILE -report FILE -media CARTELLA|-senza-media [-miniature CARTELLA]")
	fmt.Fprintln(os.Stderr, "     gestrip verifica-modello -indirizzo URL -modello NOME [-casi FILE,…] [-oreficerie NOMI] [-per-categoria N]")
	fmt.Fprintln(os.Stderr, "     gestrip verifica-modello -candidato NOME [-programma FILE] [-porta N] [-cartella CARTELLA] [-config FILE] [-casi FILE,…] [-per-categoria N]   (prova un modello del catalogo: 0 promuovibile, 3 no)")
	fmt.Fprintln(os.Stderr, "     gestrip esporta-dettati [-db FILE] FILE.jsonl")
	fmt.Fprintln(os.Stderr, "     gestrip modelli elenco|scarica|verifica [-cartella CARTELLA] [-catalogo FILE] [NOME]   (modelli dell'IA: scarica con ripresa e SHA-256, verifica)")
	fmt.Fprintln(os.Stderr, "     gestrip chiave-backup [-db FILE]   (crea la chiave dei backup e la mostra una volta sola)")
	fmt.Fprintln(os.Stderr, "     gestrip backup -cartella CARTELLA|-chiavetta CARTELLA [-db FILE]   (scrive l'archivio e lo verifica; sulla chiavetta anche rotazione 7 + 4)")
	fmt.Fprintln(os.Stderr, "     gestrip chiave-sftp [-db FILE]   (crea la chiave del PC per la copia remota e ne mostra la parte pubblica)")
	fmt.Fprintln(os.Stderr, "     gestrip backup-remoto -host HOST [-porta N] -utente UTENTE -cartella CARTELLA [-impronta SHA256:…] [-db FILE] | -togli   (copia remota SFTP)")
	fmt.Fprintln(os.Stderr, "     gestrip verifica-backup [-db FILE] ARCHIVIO")
	fmt.Fprintln(os.Stderr, "     gestrip prova-backup -chiavetta CARTELLA [-db FILE]   (prova di ripristino dell'ultimo backup della chiavetta)")
	fmt.Fprintln(os.Stderr, "     gestrip prova-backup -remota [-db FILE]   (scarica l'ultima copia remota e la verifica per intera)")
	fmt.Fprintln(os.Stderr, "     gestrip restore|ripristina -archivio FILE -cartella CARTELLA-NUOVA [-chiave FILE]   (ripristina un backup in una cartella nuova, isolato)")
	fmt.Fprintln(os.Stderr, "     gestrip conferma-ripristino [-db FILE]   (conferma che la copia ripristinata è ora la macchina vera; poi riavvia serve)")
	fmt.Fprintln(os.Stderr, "     gestrip giornale stato [-db FILE]   (giornale delle operazioni: cosa era in corso, se blocca l'avvio)")
	fmt.Fprintln(os.Stderr, "     gestrip giornale risolvi -conferma RISOLTO [-nota \"COSA HAI FATTO\"] [-db FILE]   (sblocca a mano dopo i controlli)")
	fmt.Fprintln(os.Stderr, "     gestrip versione   (la versione del programma)")
	fmt.Fprintln(os.Stderr, "     gestrip verifica-pacchetto CARTELLA   (verifica firma e file di un pacchetto di aggiornamento, non installa: 0 buono, 1 rifiutato)")
	fmt.Fprintln(os.Stderr, "     gestrip aggiorna CARTELLA   (aggiorna GestRip col pacchetto: come utente del servizio, fuori orario, dopo un backup verificato sulla chiavetta)")
	fmt.Fprintln(os.Stderr, "     gestrip notte   (installa l'aggiornamento prenotato dal titolare: lo lancia solo gestrip-notte.timer alle 23:00, senza argomenti)")
	fmt.Fprintln(os.Stderr, "     gestrip torna-indietro [-conferma "+tornaindietro.Parola+"]   (rimette la versione e il database di prima dell'ultimo aggiornamento; senza -conferma mostra soltanto)")
	fmt.Fprintln(os.Stderr, "     gestrip scambio   (aiutante root dell'aggiornamento: lo lancia solo gestrip-scambio.service, senza argomenti)")
	fmt.Fprintln(os.Stderr, "     gestrip ricostruisci-stato [-massimo VERSIONE] [-dati-da-parte NOME] [-conferma "+scambio.ParolaRicostruisci+"]   (da root, a servizi fermi: rifà il file di stato degli aggiornamenti rovinato; senza -conferma mostra soltanto)")
	fmt.Fprintln(os.Stderr, "     gestrip image-worker normalizza|miniatura   (processo figlio delle foto: lo avvia serve)")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "reset-link, primo-titolare, invito, esporta-dettati, chiave-backup, backup, chiave-sftp, backup-remoto e prova-backup")
	fmt.Fprintln(os.Stderr, "si lanciano come utente del servizio (sudo -u gestrip gestrip …, mai da root) e non partono durante")
	fmt.Fprintln(os.Stderr, "un'altra operazione (aggiornamento, ritorno, ripristino…), con il giornale delle operazioni fermo o con una richiesta")
	fmt.Fprintln(os.Stderr, "di scambio (gestrip giornale stato); verifica-backup parte anche con il giornale fermo.")
	os.Exit(2)
}

type opzioniServe struct {
	DB, Interna, Pubblica string
	// Config è il file di configurazione dell'apparecchio (011b); vuoto: nessun file.
	Config string
	// SenzaVolumeCifrato salta il controllo del volume cifrato.
	SenzaVolumeCifrato bool
	// AscoltoNonLocale permette alle facce un indirizzo fuori da loopback (sviluppo e banco).
	AscoltoNonLocale bool
	// SenzaLavoriAutomatici non fa partire il pianificatore dei lavori automatici (slice 094): solo per
	// lo sviluppo e il banco, dove i lavori non devono scrivere righe da soli.
	SenzaLavoriAutomatici bool
	// ComandiStampa è la cartella di lp, lpstat e lpoptions (slice 046); vuota: /usr/bin. Il banco e
	// lo sviluppo la fanno puntare a comandi finti, mai alle code CUPS vere.
	ComandiStampa string
	// radiceSistema è dove si leggono /proc e /sys; vuota: «/». avvisi riceve gli avvisi
	// dell'avvio; nil: stderr. Servono ai test.
	radiceSistema string
	avvisi        io.Writer
	// aspettaConservazione è l'attesa tra due controlli della conservazione dell'audit; nil:
	// audit.OgniQuantoConservazione sull'orologio vero. Serve ai test.
	aspettaConservazione func(context.Context) bool
	// aspettaPulizia è l'attesa tra due giri della pulizia dei media; nil:
	// media.OgniQuantoPulizia sull'orologio vero. Serve ai test.
	aspettaPulizia func(context.Context) bool
	// aspettaLavori è l'attesa tra due giri del pianificatore dei lavori automatici; nil:
	// jobs.OgniQuanto sull'orologio vero. Serve ai test.
	aspettaLavori func(context.Context) bool
	// orologioLavori è l'orologio del pianificatore dei lavori automatici; nil: l'orologio vero. Serve ai test (slice
	// 133: i lavori del giorno dopo la conferma del ripristino).
	orologioLavori clock.Orologio
	// aspettaBackup è l'attesa del backup notturno (prima AttesaDopoAvvio, poi OgniQuantoNotturno); nil: aspettaPer
	// sull'orologio vero. conBackup, se c'è, riceve il backup notturno di serve. Servono ai test (slice 124).
	aspettaBackup func(context.Context, time.Duration) bool
	conBackup     func(*backup.Notturno)
	// aspettaAvvisi è l'attesa degli avvisi dell'allarme dei backup (prima AttesaAvvisiDopoAvvio, poi
	// OgniQuantoAvvisi); nil: aspettaPer sull'orologio vero. Serve ai test (slice 127).
	aspettaAvvisi func(context.Context, time.Duration) bool
	// aspettaResti è l'attesa fra due giri della pulizia dei resti degli aggiornamenti (pulizia.OgniQuanto); nil:
	// aspettaPer sull'orologio vero. Serve ai test (slice 216a).
	aspettaResti func(context.Context, time.Duration) bool
	// fileStato sostituisce il file di stato dell'aiutante (scambio.FileStato) per la pulizia dei resti e le pagine del
	// titolare; vuoto: quello fisso. Serve ai test (slice 216b, mutante C11 della 216a).
	fileStato string
	// provider sono i provider della coda in uscita, per canale (slice 068); nil: quelli di serve
	// (providerDiServe: SMTP dalla slice 069, il bot Telegram dalla 071). I test ne passano uno finto.
	provider map[string]uscita.Provider
	// ascolta apre le facce; nil: net.Listen. Serve ai test (una faccia che cade).
	ascolta func(rete, indirizzo string) (net.Listener, error)
	// inAvvio, se c'è, gira a metà dell'avvio (dopo le migrazioni, prima della chiave del server)
	// con il contesto di serve. Serve ai test: blocca l'avvio finché arriva lo stop.
	inAvvio func(context.Context)
	// conMedia, se c'è, riceve i media di serve appena preparati, prima dei lavori. Serve ai test
	// (il lucchetto dell'archivio dei caricamenti, la cache delle miniature).
	conMedia func(mediaServe)
	// conDipendenze, se c'è, riceve le dipendenze della faccia interna appena prima di costruirla. Serve ai test
	// (la pagina dei promemoria riceve il pianificatore anche con -senza-lavori-automatici, slice 098).
	conDipendenze func(web.Dipendenze)
	// conSidecar, se c'è, riceve ogni supervisore dei sidecar prima che parta. Serve ai test (slice 111).
	conSidecar func(*sidecar.Supervisore)
	// catalogo, se c'è, prende il posto del catalogo dei modelli incorporato nella lettura del file dell'apparecchio
	// (la ricetta dell'estrazione, slice 203). Serve ai test: il catalogo del repo è vuoto (D-198).
	catalogo *modelli.Catalogo
	// effimere, se c'è, prende il posto dell'intervallo effimero del sistema nella lettura della configurazione e nel
	// controllo delle porte delle facce (slice 221). Serve ai test.
	effimere *apparecchio.Intervallo
	// versione e fileStatoScambio sostituiscono nei test versione.Versione e scambio.FileStato per il giornale
	// (eccezione dell'aggiornamento, slice 211c); vuoti: quelli veri.
	versione, fileStatoScambio string
	// ripresa sostituisce nei test i percorsi della ripresa (slice 269); nil: luoghiDellaMacchina.
	ripresa *luoghiRipresa
	// conBlocco, se c'è, riceve gli indirizzi della pagina di blocco appena aperta; aspettaBlocco è l'attesa fra due sguardi
	// al giornale e allo stato (nil: ogniQuantoIlBlocco sull'orologio vero). Servono ai test (slice 277).
	conBlocco     func(interna, pubblica net.Addr)
	aspettaBlocco func(context.Context) bool
	// primaDiAprire, per i test: fra i controlli e l'apertura del database.
	primaDiAprire func()
}

// avvioDeiTest è inAvvio per il processo figlio dei test (figlio_linux_test.go); nil fuori dai test.
var avvioDeiTest func(context.Context)

// errFermatoInAvvio: lo stop (SIGTERM, SIGINT: il contesto di serve finito) è arrivato mentre
// serve si avviava, prima che le facce fossero su. Non è un errore: main esce con 0.
var errFermatoInAvvio = errors.New("fermato durante l'avvio")

// fermatoOErrore dà errFermatoInAvvio se err viene solo dal contesto di serve, che è finito; ogni
// altro errore resta com'è, anche con il contesto finito: un errore vero non si nasconde dietro lo
// stop, nemmeno quando gli sta accanto (errors.Join dello stop con «copia … da togliere a mano»,
// in backupPrima), che errors.Is darebbe per uno stop.
func fermatoOErrore(ctx context.Context, err error) error {
	if causa := ctx.Err(); causa != nil && soloDa(err, causa) {
		return errFermatoInAvvio
	}
	return err
}

// soloDa dice se ogni ramo degli errori avvolti in err (anche più d'uno, come errors.Join o due
// %w) finisce in causa.
func soloDa(err, causa error) bool {
	if err == causa {
		return true
	}
	switch e := err.(type) {
	case interface{ Unwrap() []error }:
		figli := e.Unwrap()
		for _, f := range figli {
			if !soloDa(f, causa) {
				return false
			}
		}
		return len(figli) > 0
	case interface{ Unwrap() error }:
		f := e.Unwrap()
		return f != nil && soloDa(f, causa)
	}
	return false
}

// opzioneAscoltoNonLocale è l'opzione di serve che lascia le facce fuori da loopback, solo per lo
// sviluppo e il banco. Come per il volume cifrato, il rifiuto non la nomina.
const opzioneAscoltoNonLocale = "-ascolto-non-locale"

// controllaAscoltoLocale accetta solo un indirizzo d'ascolto su loopback: un IP scritto in
// 127.0.0.0/8 o ::1, oppure il nome localhost, sempre con la porta. Nessun nome si risolve; dopo
// l'apertura serve guarda anche dove ascolta davvero la faccia (ascoltoLocale). La sola porta
// (":27101") vuol dire tutte le interfacce: rifiutata.
func controllaAscoltoLocale(indirizzo string) error {
	host, _, err := net.SplitHostPort(indirizzo)
	if err != nil {
		return fmt.Errorf("l'indirizzo d'ascolto %q non è valido (serve HOST:PORTA)", indirizzo)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("l'indirizzo d'ascolto %q non è locale: le facce ascoltano solo su loopback (127.0.0.1 o ::1), "+
		"dietro tailscale serve e funnel", indirizzo)
}

// ascoltoLocale controlla dove ascolta davvero una faccia aperta (localhost si risolve fuori da
// gestrip, in /etc/hosts). Arriva dopo le migrazioni: se localhost finisse fuori da loopback, il
// database sarebbe già creato e migrato prima del rifiuto. È un caso remoto (un /etc/hosts
// sbagliato) e il database resta sul volume cifrato, quindi si lascia così.
func ascoltoLocale(a net.Addr) error {
	if t, ok := a.(*net.TCPAddr); ok && t.IP.IsLoopback() {
		return nil
	}
	return fmt.Errorf("ascolta su %s, che non è locale: le facce ascoltano solo su loopback (127.0.0.1 o ::1)", a)
}

// opzioneSenzaLavoriAutomatici è l'opzione di serve che tiene fermo il pianificatore (slice 094), solo per
// lo sviluppo e il banco.
const opzioneSenzaLavoriAutomatici = "-senza-lavori-automatici"

// lavoriAutomatici sono i lavori che il pianificatore esegue, per nome: i ritardi (slice 095), i solleciti
// (096) e il briefing (097) sulla coda di serve. Un nome senza lavoro non è mai dovuto.
// Ognuno scrive nel registro con lavoro=<nome italiano>.
func lavoriAutomatici(d *db.DB, coda *uscita.Coda, registro *slog.Logger) map[string]jobs.Lavoro {
	con := func(nome string) *slog.Logger {
		if registro == nil {
			return nil
		}
		return registro.With("lavoro", nome)
	}
	return map[string]jobs.Lavoro{
		jobs.Ritardi:   jobs.NuoviRitardi(d, coda).ConRegistro(con("ritardi")),
		jobs.Solleciti: jobs.NuoviSolleciti(d, coda).ConRegistro(con("solleciti")),
		jobs.Briefing:  jobs.NuovoBriefing(d, coda).ConRegistro(con("briefing")),
	}
}

// pulisciAllAvvio toglie le cartelle temporanee rimaste dai backup (backup.PulisciAllAvvio) e lo scrive nel
// registro; con un backup in corso in un altro processo lascia tutto. Un errore è solo una riga.
func pulisciAllAvvio(dati string, registro *slog.Logger) {
	tolti, err := backup.PulisciAllAvvio(dati)
	switch {
	case errors.Is(err, backup.ErrBackupInCorso):
		registro.Info("backup: un backup o una verifica è in corso in un altro processo, le cartelle temporanee restano")
	case err != nil:
		registro.Warn("backup: cartelle temporanee rimaste non tolte", "tipo", fmt.Sprintf("%T", err))
	}
	for _, n := range tolti {
		registro.Info("backup: tolta una cartella temporanea rimasta da un backup interrotto", "nome", n)
	}
}

// aspettaPer è l'attesa vera dei lavori; un test la sostituisce per leggere l'intervallo.
var aspettaPer = clock.Aspetta

// Le porte di default delle due facce (slice 221, D-218): fuori dall'intervallo effimero di default di Linux
// (32768-60999), come quelle dei sidecar della 203, così una connessione in uscita non se le prende mentre serve è
// fermo (riavvio, scambio della 211b). tailscale serve punta a 127.0.0.1:27101, tailscale funnel a 127.0.0.1:27102.
const (
	portaInternaDiDefault  = 27101
	portaPubblicaDiDefault = 27102
)

// controllaPorteDelleFacce rifiuta una faccia la cui porta sta nell'intervallo effimero e (slice 221, D-218): serve
// non deve dipendere dal fatto che nessuna connessione in uscita abbia preso la sua porta. Rifiuta anche una porta
// vuota (il sistema ne sceglierebbe una effimera a caso) e la porta di uno dei sidecar del file dell'apparecchio. Un
// indirizzo che non si scompone lo rifiuta poi l'apertura (l'altra faccia si controlla lo stesso); la porta 0 scritta
// passa: serve ai test, in negozio non si usa.
func controllaPorteDelleFacce(interna, pubblica string, e apparecchio.Intervallo, delFile []sidecar.Comando) error {
	for _, f := range []struct{ nome, opzione, indirizzo string }{
		{"faccia interna", "-interna", interna}, {"faccia pubblica", "-pubblica", pubblica},
	} {
		chi := fmt.Sprintf("%s (%s %s)", f.nome, f.opzione, f.indirizzo)
		_, p, err := net.SplitHostPort(f.indirizzo)
		if err != nil {
			continue
		}
		if p == "" {
			return fmt.Errorf("%s: manca la porta: scrivi HOST:PORTA, per esempio 127.0.0.1:%d", chi, portaInternaDiDefault)
		}
		porta, err := net.LookupPort("tcp", p)
		if err != nil {
			continue
		}
		if err := apparecchio.ControllaFuoriDalleEffimere(porta, e); err != nil {
			return fmt.Errorf("%s: %w", chi, err)
		}
		for _, s := range delFile {
			if porta != 0 && s.Porta == porta {
				return fmt.Errorf("%s: la porta %d è quella del sidecar %s nel file dell'apparecchio: cambia una delle due",
					chi, porta, s.Nome)
			}
		}
	}
	return nil
}

// errAiutanteAlLavoro: l'aiutante sta cambiando versione o spostando i dati. systemd riprova dopo RestartSec.
var errAiutanteAlLavoro = errors.New("è in corso un aggiornamento o un ritorno: GestRip non parte adesso. Riprova quando è finito")

// tieniIlDatabase prende il lucchetto di serve nella cartella dati. Senza, serve non apre mai il database.
func tieniIlDatabase(dati string) (*giornale.LucchettoServe, error) {
	l, err := giornale.TieniServe(dati)
	switch {
	case errors.Is(err, giornale.ErrOccupato):
		return nil, errAiutanteAlLavoro
	case errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("la cartella dei dati %s non c'è: %w", dati, err)
	}
	return l, err
}

// opzioniDiServe registra le opzioni di serve in fs.
func opzioniDiServe(fs *flag.FlagSet) *opzioniServe {
	o := &opzioniServe{}
	fs.StringVar(&o.DB, "db", "/var/lib/gestrip/gestrip.db", "file del database")
	fs.StringVar(&o.Interna, "interna", fmt.Sprintf("127.0.0.1:%d", portaInternaDiDefault),
		"indirizzo della faccia interna (dietro tailscale serve); la porta sta fuori dalle effimere del sistema")
	fs.StringVar(&o.Pubblica, "pubblica", fmt.Sprintf("127.0.0.1:%d", portaPubblicaDiDefault),
		"indirizzo della faccia pubblica (dietro tailscale funnel); la porta sta fuori dalle effimere del sistema")
	fs.StringVar(&o.Config, "config", apparecchio.PercorsoConfigurazione, "file di configurazione del PC")
	fs.BoolVar(&o.SenzaVolumeCifrato, strings.TrimPrefix(apparecchio.OpzioneSenzaVolumeCifrato, "-"), false,
		"salta il controllo che i dati stiano su un volume cifrato (LUKS): solo per lo sviluppo e il banco, mai sul PC del negozio")
	fs.BoolVar(&o.AscoltoNonLocale, strings.TrimPrefix(opzioneAscoltoNonLocale, "-"), false,
		"lascia le facce ascoltare fuori da loopback: solo per lo sviluppo e il banco, mai sul PC del negozio")
	fs.BoolVar(&o.SenzaLavoriAutomatici, strings.TrimPrefix(opzioneSenzaLavoriAutomatici, "-"), false,
		"non fa partire i lavori automatici (ritardi, solleciti, briefing, backup notturno, avvisi dei backup, controllo degli aggiornamenti): solo per lo sviluppo e il banco")
	fs.StringVar(&o.ComandiStampa, "comandi-stampa", "",
		"cartella assoluta di lp, lpstat e lpoptions (vuota: "+printing.CartellaComandi+"): solo per lo sviluppo e il banco, con comandi finti")
	return o
}

// serve apre il database, lo migra e apre le due facce, e resta in piedi fino alla fine di ctx.
// In sottofondo gira la conservazione dell'audit (D-14), che serve ferma e aspetta all'uscita.
// pronto, se c'è, riceve gli indirizzi veri (utile con la porta 0 nei test).
func serve(ctx context.Context, o opzioniServe, pronto func(interna, pubblica net.Addr)) (err error) {
	// Un segreto passato come valore nell'ambiente ferma l'avvio prima di tutto (OPS-13).
	if err := segreti.ControllaAmbiente(os.LookupEnv); err != nil {
		return err
	}
	avvisi := o.avvisi
	if avvisi == nil {
		avvisi = os.Stderr
	}
	// Il giornale delle operazioni (slice 210, D-207): un aggiornamento interrotto, fallito senza ritorno pulito o un
	// giornale rovinato fermano l'avvio prima di toccare qualsiasi cosa, con un messaggio per il titolare. Senza
	// giornale non cambia niente; riuscita e fallita con ritorno pulito danno solo una riga negli avvisi.
	// La versione nuova avviata dall'aiutante durante gestrip aggiorna parte con il giornale «in corso» solo
	// nell'eccezione della D-207 (slice 211c, eccezioneDellAggiornamento).
	programma, fileStato := versione.Versione, scambio.FileStato
	if o.versione != "" {
		programma = o.versione
	}
	if o.fileStatoScambio != "" {
		fileStato = o.fileStatoScambio
	}
	// Prima si prova a chiudere un'operazione interrotta che non ha toccato i dati o che era già finita (slice 269).
	ripresa := o.ripresa
	if ripresa == nil {
		ripresa = luoghiDellaMacchina(o.DB)
	}
	// Il controllo del database (slice 288) può farlo già la ripresa: allora il suo esito serve anche più sotto, prima di aprirlo.
	controllo := &controlloDelDatabase{integro: db.Integro}
	if ripresa != nil {
		controllo.integro = ripresa.integro
		copia := *ripresa
		copia.integro = controllo.fai
		ripresa = &copia
	}
	// Mai con la demo configurata (slice 268): se -db è quello del negozio, serve non parte e non deve toccarne il giornale.
	// La configurazione si legge qui; se è rovinata lo dice dopo il controllo del giornale, come sempre.
	var conf apparecchio.Configurazione
	var errConf error
	if o.Config != "" {
		conf, errConf = apparecchio.LeggiCon(o.Config, apparecchio.Regole{Catalogo: o.catalogo, Effimere: o.effimere})
	}
	// Prima della ripresa e del giornale: un cambio fatto da qui in poi fa chiudere la pagina di blocco (slice 277).
	partenza := guardaIlFermo(o.DB, fileStato)
	daRifare := false
	if !conf.Demo {
		daRifare = riprendiAllAvvio(ctx, o.DB, avvisi, programma, fileStato, ripresa, clock.Sistema{})
	}
	if daRifare && ctx.Err() != nil {
		return fermatoOErrore(ctx, ctx.Err())
	}
	// Una lettura sola per i due controlli: non devono decidere su due giornali diversi.
	let := giornale.Leggi(filepath.Dir(o.DB))
	if err := versioneFuoriPosto(let, programma, ripresa, avvisi); err != nil {
		return err
	}
	if err := controllaLettura(let, o.DB, avvisi, programma, fileStato); err != nil {
		// Con la configurazione illeggibile non si sa se è la demo, che è pubblica: niente pagina. Nemmeno da una versione lanciata a
		// mano che non è quella corrente: terrebbe le porte del servizio.
		if errConf == nil && !conf.Demo && !daRifare && vuoleLaPagina(let.Stato) && èLaCorrente(programma, ripresa) {
			return mostraIlBlocco(ctx, o, conf, avvisi, bloccoPer(let, o.DB), err, func() bool { return guardaIlFermo(o.DB, fileStato) != partenza })
		}
		return err
	}
	// Un file di configurazione rovinato ferma l'avvio prima di toccare il database.
	if errConf != nil {
		return fmt.Errorf("configurazione del PC: %w", errConf)
	}
	// Uno che manca pure, con la pagina di blocco (slice 292, D-298): senza, GestRip lavorerebbe senza backup e il testo dei dettati potrebbe
	// andare all'AI esterna. Con -senza-volume-cifrato (sviluppo, banco e demo, mai il negozio) può mancare: la demo la ferma controllaDemo.
	if conf.Assente && !o.SenzaVolumeCifrato {
		err := fmt.Errorf("GestRip non parte: %w", apparecchio.Mancante(o.Config))
		if aiutanteAspetta(ctx, let, fileStato) { // come per il database: l'aiutante conta le uscite e torna indietro prima
			return err
		}
		return mostraIlBlocco(ctx, o, conf, avvisi, bloccoConfigurazione(o.Config), err, func() bool {
			return guardaIlFermo(o.DB, fileStato) != partenza || comeSta(o.Config) != fileAssente
		})
	}
	// Il modo demo vuole la riga del file e il segno nel database, tutti e due (slice 268, D-263): prima di ogni altra
	// cosa che apra o cambi il database.
	if err := controllaDemo(conf.Demo, o.DB); err != nil {
		return err
	}
	if err := controllaRicambio(conf); err != nil {
		return err
	}
	// Il programma dell'estrazione dai dettati che manca non ferma serve (slice 260, D-255): il sidecar resta configurato
	// e giù, così il testo del dettato non va all'AI esterna per l'estrazione. Vale solo per il testo: l'audio del «Detta
	// a voce» va comunque al trascrittore confermato dal titolare, se c'è (D-199, D-221).
	if conf.ProgrammaEstrazioneAssente {
		_, _ = fmt.Fprintln(avvisi, "gestrip: ATTENZIONE: il programma dell'estrazione dai dettati non esiste "+
			"(sidecar_estrazione_programma): l'estrazione è ferma finché non torna al suo posto; questo non ferma GestRip")
	}
	if o.ComandiStampa != "" && !filepath.IsAbs(o.ComandiStampa) {
		return fmt.Errorf("-comandi-stampa: serve una cartella assoluta, non %q", o.ComandiStampa)
	}
	// L'indirizzo del Bot API si cambia solo dall'ambiente (TELEGRAM_API_ENDPOINT, slice 071, come
	// config/runtime.exs dello standalone): uno sbagliato ferma l'avvio prima del database.
	endpointTelegram, err := uscita.EndpointDaAmbiente(os.LookupEnv("TELEGRAM_API_ENDPOINT"))
	if err != nil {
		return err
	}
	if err := controllaFacce(o, conf, avvisi); err != nil {
		return err
	}
	// Senza il volume cifrato sotto i dati non si parte, e il database in chiaro non si crea
	// (OPS-12); -senza-volume-cifrato, solo per lo sviluppo e il banco, lo dice forte.
	if o.SenzaVolumeCifrato {
		// Un avviso che non si scrive non ferma l'avvio (come le migrazioni qui sotto).
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: controllo del volume cifrato spento (%s): i dati stanno in chiaro; "+
			"solo per lo sviluppo e il banco, mai sul PC del negozio\n", apparecchio.OpzioneSenzaVolumeCifrato)
	} else {
		radice := o.radiceSistema
		if radice == "" {
			radice = "/"
		}
		if err := apparecchio.ControllaVolumeCifrato(apparecchio.Sistema{Radice: radice}, o.DB); err != nil {
			return err
		}
	}
	// Il segreto Flask dei link storici (/stato, /foto, /thumb, /g/; PIANO §1.9 e §2.4) sta accanto al
	// database, in secrets/segreto_flask: assente vuol dire che ogni firma della vecchia app è
	// rifiutata (i codici brevi ?pw= funzionano lo stesso); presente ma sbagliato ferma l'avvio, con
	// un errore che non riporta il contenuto.
	segretoFlask, err := firmeflask.Leggi(percorsoSegretoFlask(o.DB))
	if err != nil {
		return fmt.Errorf("segreto Flask: %w", err)
	}
	// Il secret_key_base dello standalone (D-87, slice 084) sta accanto, in secrets/segreto_standalone:
	// serve solo a verificare i link /artigiano/<id>?t= già mandati dallo standalone (Phoenix.Token).
	// Assente: quei link sono rifiutati; presente ma sbagliato ferma l'avvio senza dirne il contenuto.
	segretoStandalone, err := firmephoenix.Leggi(percorsoSegretoStandalone(o.DB))
	if err != nil {
		return fmt.Errorf("segreto dello standalone: %w", err)
	}
	if !segretoStandalone.Presente() {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: segreto dello standalone assente (%s): i link Phoenix degli artigiani "+
			"saranno rifiutati\n", percorsoSegretoStandalone(o.DB))
	}
	// Il lucchetto di chi ha il database aperto, fino alla fine (slice 285, D-287). Fra i controlli di prima e qui può essere passato un
	// aggiornamento intero (un processo sospeso, voce 87): con il lucchetto in mano, che l'aiutante vede, si rifanno sul giornale e sulla
	// versione di adesso. Si prende solo qui perché un serve che si ferma prima non deve lasciare niente nella cartella dei dati.
	ls, err := tieniIlDatabase(filepath.Dir(o.DB))
	if err != nil {
		return err
	}
	defer func() { _ = ls.Rilascia() }() // dopo la chiusura del database: i defer vanno al contrario
	// Di nuovo, per la pagina del database rovinato: la ripresa può aver chiuso il giornale.
	partenza = guardaIlFermo(o.DB, fileStato)
	// Il controllo del database (slice 288, D-290) può durare un minuto: si fa prima di rileggere il giornale, che intanto può cambiare
	// (muore il comando) e che vince. Il suo esito si guarda più sotto.
	giàDetto := false
	if _, err := os.Lstat(o.DB); !errors.Is(err, fs.ErrNotExist) {
		if giàDetto, err = controllo.unaVolta(ctx, o.DB); err != nil {
			return fermatoOErrore(ctx, err)
		}
	}
	let = giornale.Leggi(filepath.Dir(o.DB))
	if err := versioneFuoriPosto(let, programma, ripresa, io.Discard); err != nil { // gli avvisi sono già usciti sopra
		return err
	}
	if err := controllaLettura(let, o.DB, io.Discard, programma, fileStato); err != nil {
		return err
	}
	// db.Apri crea il database se manca: si lascia fare solo alla prima installazione. Dove il negozio ha già lavorato, la pagina di blocco
	// (slice 290, D-293); accanto alla sola cartella di lavoro di un import interrotto, un errore.
	foto, apri := comeStaIlDatabase(o.DB), db.ApriEsistente
	if _, err := os.Lstat(o.DB); errors.Is(err, fs.ErrNotExist) {
		resti, errResti := importer.RestiDiImport(o.DB)
		if err := backup.ControllaMancante(o.DB); err != nil {
			err = fmt.Errorf("GestRip non parte: %w. Non cancellare niente, nemmeno le foto: va ritrovato, o si rimettono i dati da un backup", err)
			if len(resti) > 0 {
				err = fmt.Errorf("%w. C'è anche %s, di un import interrotto", err, resti[0])
			}
			if conf.Demo || aiutanteAspetta(ctx, let, fileStato) { // la demo è pubblica: mai la pagina
				return err
			}
			if err := ls.Rilascia(); err != nil { // come sotto: il ripristino e l'aiutante devono poter lavorare
				return err
			}
			return mostraIlBlocco(ctx, o, conf, avvisi, bloccoMancante, err, func() bool {
				return guardaIlFermo(o.DB, fileStato) != partenza || comeStaIlDatabase(o.DB) != foto
			})
		}
		if errResti != nil {
			return fmt.Errorf("il database %s non c'è e non riesco a cercare accanto i resti di un import: %w", o.DB, errResti)
		}
		if len(resti) > 0 {
			return fmt.Errorf("il database %s non c'è e accanto c'è %s: probabilmente il resto di un import interrotto; non creo un "+
				"database vuoto. Non cancellare niente: rifai l'import in una cartella dei dati nuova, o indica il database giusto", o.DB, resti[0])
		}
		apri = db.Apri
	} else if err := controllo.err; errors.Is(err, db.ErrRovinato) {
		// Prima di db.Apri: il -wal non è ancora entrato nel file e le migrazioni non hanno scritto niente.
		// La demo è pubblica: mai la pagina.
		if conf.Demo || aiutanteAspetta(ctx, let, fileStato) {
			return fmt.Errorf("GestRip non parte: %w", err)
		}
		if !giàDetto {
			_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: il database %s è rovinato, GestRip non parte: %v\n", o.DB, err)
		}
		// La pagina non tiene lucchetti: il ripristino e l'aiutante devono poter lavorare.
		if err := ls.Rilascia(); err != nil {
			return err
		}
		foto = controllo.foto
		return mostraIlBlocco(ctx, o, conf, avvisi, bloccoDatabase, errDatabaseRovinato, func() bool {
			return guardaIlFermo(o.DB, fileStato) != partenza || comeStaIlDatabase(o.DB) != foto
		})
	} else if err != nil && !giàDetto {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: il controllo del database non è riuscito, non so se è intero: parto lo stesso: %v\n", err)
	}
	if o.primaDiAprire != nil {
		o.primaDiAprire()
	}
	d, err := apri(o.DB)
	if err != nil {
		return err
	}
	// Chiudi porta il WAL nel file principale (checkpoint dello scrittore, chiuso per ultimo): un suo
	// errore va riportato. Senza errore di chiusura err resta com'è (errFermatoInAvvio si confronta
	// così com'è, in main).
	defer func() {
		if e := d.Chiudi(); e != nil {
			err = errors.Join(err, e)
		}
	}()
	if err := controllaDemoAperto(ctx, conf.Demo, d, o.DB); err != nil {
		return fermatoOErrore(ctx, err)
	}
	// Da qui serve usa il contesto: lo stop durante le migrazioni o il salvataggio della chiave
	// non è un errore (fermatoOErrore).
	applicate, err := d.Migra(ctx, clock.Sistema{})
	if err != nil {
		return fermatoOErrore(ctx, err)
	}
	if len(applicate) > 0 {
		fmt.Fprintf(os.Stderr, "gestrip: migrazioni applicate: %v\n", applicate)
	}
	// Prima delle porte: se il database sparisce, questo segno ferma l'avvio dopo invece di farne uno vuoto (slice 290).
	avviso, err := segnaLavorato(o.DB)
	if err != nil {
		return err
	}
	if avviso != nil {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: %v. Parto lo stesso, ma il disco va controllato\n", avviso)
	}
	// Una copia ripristinata e non ancora confermata (slice 130, OPS-19, D-12, risposta I): lo stato sta nei dati e
	// si rilegge a ogni avvio, così l'isolamento sopravvive ai riavvii. Uno stato che non si legge ferma l'avvio
	// prima delle facce: una copia che non sa se è isolata non deve parlare con nessuno.
	iso, isolata, err := db.LeggiIsolamento(ctx, d.Lettura)
	if err != nil {
		return fermatoOErrore(ctx, fmt.Errorf("stato del ripristino: %w", err))
	}
	if isolata {
		_, _ = fmt.Fprintf(avvisi, "gestrip: COPIA ISOLATA (ripristinata il %s da %s): email, Telegram (invio e lettura), lavori "+
			"automatici, backup automatici e copia remota spenti; le pagine pubbliche rispondono «in manutenzione» finché il "+
			"titolare non conferma che questa è la macchina vera\n", iso.RipristinatoIl, iso.Archivio)
	}
	// Il modo demo (slice 268, D-263) spegne quello che spegne la copia isolata, negli stessi punti (spento), e in più
	// stampanti, assistente e sidecar; la faccia pubblica resta aperta. Le righe del file che farebbero partire qualcosa
	// si dimenticano qui, una volta per tutto quello che segue.
	demo := conf.Demo
	spento := isolata || demo
	if demo {
		_, _ = fmt.Fprintln(avvisi, avvisoDemo)
		conf.Sidecar, conf.ModelloEstrazione, conf.ProgrammaEstrazioneAssente = nil, "", false
		conf.ChiavettaBackup, conf.IndirizzoAggiornamenti = "", ""
	}
	// La chiave del server si crea alla prima partenza e poi resta (sessioni e CSRF, 008b); una
	// chiave rovinata ferma l'avvio prima di aprire le facce.
	if o.inAvvio != nil {
		o.inAvvio(ctx)
	}
	// Le sottochiavi (slice 131, D-118 (a)): sessione, CSRF e galleria dalla chiave del server di questa macchina;
	// i link email e artigiano dalla chiave del backup se la copia è stata ripristinata (i link già mandati dalla
	// macchina vecchia valgono ancora), altrimenti dalla stessa.
	chiavi, err := d.SottoChiaviDiServe(ctx, clock.Sistema{})
	if err != nil {
		return fermatoOErrore(ctx, err)
	}
	// La versione nuova in prova dice, prima di aprirsi, che da qui in poi qualcuno può lavorarci (slice 280): dopo un'interruzione
	// l'aiutante non torna indietro da solo. Prima di qui nel database scrivono solo le migrazioni e la chiave del server; coda,
	// Telegram e lavori partono dopo.
	if r := let.Reg; inProvaAdesso(r, programma) { // anche con -db scritto in un altro modo: il giornale è quello accanto
		if err := scambio.SegnaAperta(filepath.Dir(o.DB), r.Id); err != nil {
			return fmt.Errorf("la versione nuova è in prova e non riesco a segnare che si apre: %w", err)
		}
	}
	li, lp, err := apriFacce(o)
	if err != nil {
		return err
	}
	// Registro su stderr (journald): una riga per richiesta, senza percorsi né query.
	registro := slog.New(slog.NewTextHandler(os.Stderr, nil))
	// Le cartelle temporanee rimaste da un backup o da una verifica interrotti (blackout, processo ucciso), nella
	// cartella dei dati (slice 124, nota 7(e)): solo con il lucchetto dei backup libero, quindi mai mentre un
	// gestrip backup o un gestrip verifica-backup lavorano in un altro processo. Un errore non ferma l'avvio.
	pulisciAllAvvio(filepath.Dir(o.DB), registro.With("lavoro", "backup"))
	ms, err := mediaDelServe(o.DB, registro)
	if err != nil {
		return errors.Join(err, li.Close(), lp.Close())
	}
	ms.segretoFlask, ms.segretoStandalone = segretoFlask, segretoStandalone
	if o.conMedia != nil {
		o.conMedia(ms)
	}
	// La coda in uscita (Outgoing.Dispatcher, CLI-51, slice 068) serve anche alla pagina «Provider di
	// invio» della faccia interna (slice 069b): è la stessa, così l'invio a mano di un'email rimasta in
	// coda (D-27) e l'interruttore (D-03) passano dal suo lucchetto.
	provider := o.provider
	if provider == nil {
		provider = providerDiServe(d, endpointTelegram)
	}
	if spento {
		// Nessun provider: la coda non gira (le righe restano in coda), il lettore Telegram non parte, le prove dalle
		// pagine dei provider non trovano un canale. Vale anche con i provider dei test.
		provider = map[string]uscita.Provider{}
	}
	coda := uscita.Nuova(d, clock.Sistema{}, provider).ConRegistro(registro.With("lavoro", "coda_in_uscita"))
	// La stessa coda accoda le email del cliente (conferma e disattivazione, slice 070), con i link
	// firmati da una sottochiave sua.
	ms.posta, ms.chiaveEmail = coda, chiavi.Email
	dip := dipendenzeWeb(d, chiavi, conf, o, ms)
	dip.Uscita = coda
	dip.Recupero = recuperoDiServe(d, coda, conf.IndirizzoInterno, registro)
	// La conferma del ripristino (slice 131) c'è sempre: su una macchina normale la pagina dice che non c'è niente da
	// confermare. Il banner e il rifiuto di «Esegui adesso» valgono per tutto il processo partito isolato, anche dopo
	// la conferma: solo un serve nuovo rilegge lo stato.
	dip.Ripristino, dip.CopiaIsolata = backup.NuovaConferma(d, clock.Sistema{}), isolata
	if dip.Demo = demo; demo {
		dip.Stampanti, dip.Assistente = nil, nil
		dip.DemoRicambio = conf.DemoRicambio
		dip.Utenti = accounts.NuoviUtenti(d, clock.Sistema{}).ConTettoSessioni(sessioniInDemo)
		if err := audit.LimitaVisite(ctx, d, visiteInDemo); err != nil {
			return errors.Join(fermatoOErrore(ctx, err), li.Close(), lp.Close())
		}
	}
	if isolata {
		// Il modello remoto dell'assistente è spento (D-118 (c)); i sidecar locali restano.
		if a, ok := dip.Assistente.(*assist.Impostazioni); ok {
			a.SoloLocale = true
		}
	}
	// I supervisori dei sidecar dell'IA si preparano qui, prima delle facce, e partono più sotto con i lavori. Il sidecar
	// dell'estrazione è l'AI del negozio dell'assistente (slice 201e-1, D-217): configurato, l'estrazione va solo a lui
	// (chiave vuota, solo loopback) e in avvio o giù dà un errore, mai il remoto della pagina.
	var supervisori []*sidecar.Supervisore
	for _, c := range conf.Sidecar {
		sup, err := sidecar.Nuovo(c, sidecar.Tempi{}, registro.With("lavoro", "sidecar"))
		if err != nil {
			return errors.Join(err, li.Close(), lp.Close())
		}
		supervisori = append(supervisori, sup)
		if a, ok := dip.Assistente.(*assist.Impostazioni); ok && c.Nome == apparecchio.SidecarEstrazione {
			a.Locale = motoreDelSidecar{s: sup, modello: conf.ModelloEstrazione}
		}
		if conf.ProgrammaEstrazioneAssente && c.Nome == apparecchio.SidecarEstrazione {
			dip.EstrazioneLocale = estrazioneSenzaProgramma{sup}
		}
	}
	// Il pianificatore dei lavori automatici (Jobs.Scheduler, JOB-02, slice 094) sulla stessa coda (i canali attivi sono
	// i destinatari, D-16). La pagina «Promemoria e job» (slice 098) lo usa sempre per impostazioni, «Esegui adesso» e
	// storico, anche con -senza-lavori-automatici: l'opzione ferma solo il giro al minuto, più sotto.
	var orologioLavori clock.Orologio = clock.Sistema{}
	if o.orologioLavori != nil {
		orologioLavori = o.orologioLavori
	}
	pianificatore := jobs.Nuovo(d, orologioLavori, coda, lavoriAutomatici(d, coda, registro)).ConRegistro(registro.With("lavoro", "pianificatore"))
	if spento {
		// «Esegui adesso» rifiuta (D-118 (b)): una riga accodata ora partirebbe dopo la conferma senza essere vista.
		pianificatore.ConCopiaIsolata()
	}
	dip.Lavori = pianificatore
	// I lavori in sottofondo (la conservazione dell'audit, D-14, e gli altri sotto, più i lavori della
	// pagina di ripiego dell'email, slice 070): serve li ferma e li aspetta prima di chiudere il
	// database, in ogni uscita da qui in poi. Un lavoro della faccia chiesto dopo l'inizio
	// dell'arresto (una richiesta ancora in corso dopo Close) non parte.
	var lavori sync.WaitGroup
	var muLavori sync.Mutex
	arresto := false
	lancia := func(lavoro func()) bool {
		muLavori.Lock()
		defer muLavori.Unlock()
		if !arresto {
			lavori.Go(lavoro)
		}
		return !arresto
	}
	dip.Sottofondo = func(lavoro func()) { lancia(lavoro) }
	// Il contesto dei lavori in sottofondo: lo stop di serve lo chiude prima di aspettarli (il defer più sotto).
	// Nasce qui perché il backup a mano della faccia interna (slice 124) gira con lui.
	ctxLavori, fermaLavori := context.WithCancel(ctx)
	defer fermaLavori()
	// Il backup notturno e «Esegui adesso» del titolare (slice 124, D-115) sulla chiavetta del file
	// dell'apparecchio (backup_chiavetta; senza, non configurato), con lo stesso archivio dei media della pulizia
	// (la coda delle cancellazioni lo aspetta) e il lucchetto dei backup, lo stesso del comando gestrip backup.
	// Nella copia isolata nessuna chiavetta: la chiavetta del file dell'apparecchio è della macchina dove gira la copia
	// (magari quella vera), e «Esegui adesso» dice «non configurato».
	chiavetta := conf.ChiavettaBackup
	if spento {
		chiavetta = ""
	}
	notturno := backup.NuovoNotturno(d, ms.archivio, chiavetta, clock.Sistema{}).
		ConRegistro(registro.With("lavoro", "backup")).ConSottofondo(ctxLavori, lancia)
	// Con -senza-lavori-automatici il lavoro notturno non gira: nel banner rosso del titolare (slice 126) tacciono
	// «non configurato», «backup vecchio» e «prova mancante» (nessun backup automatico è atteso: sviluppo e banco);
	// gli altri problemi suonano. La pagina Backup li mostra tutti.
	if o.SenzaLavoriAutomatici || spento {
		notturno.ConLavoroSpento()
	}
	dip.Backup = notturno
	// La configurazione della copia remota dalla pagina Backup del titolare (slice 129): le stesse regole del comando
	// gestrip backup-remoto (backup.FissaRemoto). Legata allo stop (ctx): una prova lenta (fino a un minuto) finisce
	// subito allo stop, prima dei 10 s che lo spegnimento dei server HTTP le concede (revisione 129, M1).
	dip.CopiaRemota = backup.NuovaConfigurazioneRemota(d, clock.Sistema{}).ConStop(ctx)
	if spento {
		// Niente sezione della copia remota: né prove di collegamento né configurazioni verso la Storage Box.
		dip.CopiaRemota = nil
	}
	if o.conBackup != nil {
		o.conBackup(notturno)
	}
	// Il controllo degli aggiornamenti da internet (slice 213, D-223): solo con aggiornamenti_indirizzo nel file
	// dell'apparecchio, mai nella copia isolata né con -senza-lavori-automatici (sviluppo e banco: nessuna
	// connessione). Il banner del titolare legge la versione pronta in memoria.
	var aggiornamentiDaInternet *aggiornamenti.Controllore
	motivoSpento := motivoNelRegistro
	if !spento && !o.SenzaLavoriAutomatici {
		aggiornamentiDaInternet, motivoSpento = controlloAggiornamentiCon(conf, filepath.Dir(o.DB), versione.Versione, d,
			registro.With("lavoro", "aggiornamenti"))
	}
	if aggiornamentiDaInternet != nil {
		dip.Aggiornamento = prontoDelControllo{aggiornamentiDaInternet}
	} else {
		registro.Info("aggiornamenti da internet: controllo spento: " + motivoSpento)
	}
	// La pulizia dei resti degli aggiornamenti (slice 216a, D-226): stesse condizioni dei lavori automatici; il banner
	// del titolare legge in memoria i dati messi da parte vicini ai 90 giorni.
	var resti *pulizia.Pulitore
	if !spento && !o.SenzaLavoriAutomatici {
		resti = puliziaDeiResti(conf, o.DB, d, registro.With("lavoro", "pulizia_aggiornamenti"))
		if o.fileStato != "" {
			resti.FileStato = o.fileStato
		}
		dip.MessiDaParte = messiDellaPulizia{resti}
	}
	// I percorsi fissi di gestrip torna-indietro (il file di stato dell'aiutante sostituibile nei test) con il database
	// di serve, per le due pagine del titolare.
	amb := ambienteVeroAggiorna(versione.Versione)
	amb.db = o.DB
	if o.fileStato != "" {
		amb.fileStato = o.fileStato
	}
	// La pagina «Torna alla versione di prima» del titolare (slice 215a, D-228): l'anteprima calcolata solo quando la
	// pagina si apre. Non nella copia isolata.
	if !spento {
		dip.TornaIndietro = anteprimaDiServe{a: amb, d: d, tempo: tornaindietro.TempoMassimoConteggi}
	}
	// La pagina «Aggiornamenti» del titolare (slice 216b, D-226): anche nella copia isolata (si guarda soltanto), con
	// lo stesso tempo massimo della 215a.
	pagina := paginaAggiornamentiDiServe{a: amb, canale: conf.Canale(), indirizzo: conf.IndirizzoAggiornamenti != "",
		controllo: aggiornamentiDaInternet, pulizia: resti, isolata: isolata, tempo: tornaindietro.TempoMassimoConteggi,
		registro: registro.With("pagina", "aggiornamenti"), giàDetti: &sync.Map{}}
	switch {
	case aggiornamentiDaInternet != nil:
	case isolata:
		pagina.spento = spentoPerLaPagina(motivoCopiaIsolata)
	case o.SenzaLavoriAutomatici:
		pagina.spento = spentoPerLaPagina(motivoSenzaLavori)
	default:
		pagina.spento = spentoPerLaPagina(motivoSpento)
	}
	dip.Aggiornamenti = pagina
	if demo {
		dip.Aggiornamenti = nil // lo stato è quello della macchina, non del negozio finto: la pagina dice che qui non c'è
	}
	// «Aggiorna stanotte» (slice 213b, D-229) e «Torna indietro stanotte» (slice 215b, D-231): nessuno dei due nella
	// copia isolata né con -senza-lavori-automatici, tutti e due anche con il controllo degli aggiornamenti spento
	// (prenotazioniDiServe). Assegnati solo se offerti: un puntatore nil nell'interfaccia non è nil.
	if pr, rit := prenotazioniDiServe(filepath.Dir(o.DB), aggiornamentiDaInternet, d, clock.Sistema{},
		anteprimaDiServe{a: amb, d: d, tempo: tornaindietro.TempoMassimoConteggi}, spento, o.SenzaLavoriAutomatici); rit != nil {
		dip.Prenotazione, dip.RitornoNotte = pr, rit
	}
	di, dp := dip, dip
	di.Registro, dp.Registro = registro.With("faccia", "interna"), registro.With("faccia", "pubblica")
	if a, ok := di.Assistente.(*assist.Impostazioni); ok {
		a.Registro = di.Registro // il panic del motore della trascrizione (solo famiglia e tipo, slice 109)
	}
	if o.conDipendenze != nil {
		o.conDipendenze(di)
	}
	hi, err := web.Interna(di)
	if err != nil {
		return errors.Join(err, li.Close(), lp.Close())
	}
	pubblica := web.Pubblica
	if isolata {
		pubblica = web.PubblicaInManutenzione
	}
	hp, err := pubblica(dp)
	if err != nil {
		return errors.Join(err, li.Close(), lp.Close())
	}
	accese := accendiFacce(li, lp, hi, hp)
	defer func() {
		fermaLavori()
		muLavori.Lock()
		arresto = true
		muLavori.Unlock()
		lavori.Wait()
	}()
	aspetta := o.aspettaConservazione
	if aspetta == nil {
		aspetta = func(ctx context.Context) bool { return aspettaPer(ctx, audit.OgniQuantoConservazione) }
	}
	lavori.Go(func() {
		audit.NuovaConservazione(d, clock.Sistema{}).Lavoro(ctxLavori, aspetta, registro.With("lavoro", "conservazione_audit"))
	})
	// Il riscaldatore delle miniature (ThumbnailWarmer, acceso in produzione nello standalone):
	// pulisce la cache, prepara le miniature che mancano e poi quelle delle foto nuove.
	lavori.Go(func() {
		ms.riscaldatore.Lavoro(ctxLavori, buste.Nuove(d, clock.Sistema{}).ChiaviFoto, registro.With("lavoro", "miniature"))
	})
	// La pulizia dei media (MediaCleanup, RIP-S-57): un giro subito e poi ogni minuto, con il
	// lucchetto dello stesso archivio dei caricamenti; una volta al giorno del negozio anche la
	// conservazione delle foto (RIP-S-55, slice 142: le buste di serve, con la pulizia dello stesso
	// archivio) e la scadenza dei dettati raccolti oltre 12 mesi (RIP-H-51, slice 115).
	aspettaPulizia := o.aspettaPulizia
	if aspettaPulizia == nil {
		aspettaPulizia = func(ctx context.Context) bool { return aspettaPer(ctx, media.OgniQuantoPulizia) }
	}
	lavori.Go(func() {
		media.NuovaPulizia(d, ms.archivio, ms.miniature).
			ConConservazioneFoto(clock.Sistema{}, ms.buste(d).GiroConservazioneFoto).
			ConScadenzaDettati(clock.Sistema{}, buste.Nuove(d, clock.Sistema{}).ScadenzaDettati).
			Lavoro(ctxLavori, aspettaPulizia, registro.With("lavoro", "pulizia_media"))
	})
	// La coda in uscita (Outgoing.Dispatcher, CLI-51, slice 068): un giro subito, che riprende le righe
	// rimaste in coda prima del riavvio, e poi ogni 30 secondi. Con il provider SMTP (slice 069) gira
	// sempre, ma un giro prende solo le righe dei canali con un provider acceso: l'email solo configurata
	// e accesa (D-03; la configurazione si rilegge a ogni giro), e le righe degli altri canali (i Telegram
	// importati prima della T4.7) restano in coda intatte.
	if len(provider) > 0 {
		lavori.Go(func() {
			coda.Lavoro(ctxLavori, func(ctx context.Context) bool { return aspettaPer(ctx, uscita.OgniQuanto) })
		})
	}
	// Il lettore del bot Telegram (TelegramPoller, CLI-46, slice 073): getUpdates in lettura lunga sullo
	// stesso bot della coda (endpoint e trasporto della 071). Legge solo con «Invio Telegram» (D-03) e
	// «Notifiche Telegram ai clienti» accesi e il bot configurato, riletti a ogni giro: spento, guarda di
	// nuovo ogni 30 secondi senza chiamare la rete. All'arresto la lettura lunga si chiude e serve lo aspetta.
	if bot, ok := provider[uscita.CanaleTelegram].(*uscita.Telegram); ok {
		// Le buste del lettore sono quelle di serve, con la coda e gli indirizzi: la risposta del cliente a una
		// notifica (CLI-49, slice 075) accoda l'avviso alla chat del negozio (CLI-13) con il link della scheda.
		// Con buste.Nuove nudo l'avviso era sempre «not_configured» (banco della 075, giro s075p).
		isc := ms.buste(d).ConIndirizzoPubblico(conf.IndirizzoPubblico).ConIndirizzoInterno(conf.IndirizzoInterno)
		lettore := uscita.NuovoLettoreTelegram(d, clock.Sistema{}, bot, isc, conf.IndirizzoPubblico).
			ConRegistro(registro.With("lavoro", "lettore_telegram"))
		lavori.Go(func() { lettore.Lavoro(ctxLavori, aspettaPer) })
	}
	// Il giro al minuto del pianificatore (Jobs.Scheduler, JOB-02, slice 094), il primo dopo un minuto. Con
	// -senza-lavori-automatici (sviluppo e banco) non parte; «Esegui adesso» della pagina resta possibile.
	// Con l'opzione non parte nemmeno il backup notturno (slice 124): «Esegui adesso» resta. Né gli avvisi
	// dell'allarme dei backup al negozio (slice 127): nel banco e nello sviluppo non si accoda niente.
	switch {
	case spento:
		// Copia isolata o demo: né pianificatore, né backup notturno, né avvisi dei backup (l'avviso è già scritto sopra).
	case o.SenzaLavoriAutomatici:
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: lavori automatici spenti (%s): ritardi, solleciti, briefing, "+
			"backup notturno, avvisi dei backup al negozio e controllo degli aggiornamenti non partono da soli e il banner dei backup non segnala backup "+
			"mancanti o vecchi; solo per lo sviluppo e il banco, mai sul PC del negozio\n", opzioneSenzaLavoriAutomatici)
	default:
		aspettaLavori := o.aspettaLavori
		if aspettaLavori == nil {
			aspettaLavori = func(ctx context.Context) bool { return aspettaPer(ctx, jobs.OgniQuanto) }
		}
		lavori.Go(func() { pianificatore.Lavoro(ctxLavori, aspettaLavori) })
		aspettaBackup := o.aspettaBackup
		if aspettaBackup == nil {
			aspettaBackup = func(ctx context.Context, d time.Duration) bool { return aspettaPer(ctx, d) }
		}
		lavori.Go(func() { notturno.Lavoro(ctxLavori, aspettaBackup) })
		// Gli avvisi dell'allarme dei backup al negozio su email e Telegram (slice 127, risposta H, D-16), sulla
		// stessa coda in uscita: solo sui canali attivi, lo stato degli avvisi con le righe della coda.
		aspettaAvvisi := o.aspettaAvvisi
		if aspettaAvvisi == nil {
			aspettaAvvisi = func(ctx context.Context, d time.Duration) bool { return aspettaPer(ctx, d) }
		}
		avvisiBackup := backup.NuoviAvvisi(notturno, coda).ConRegistro(registro.With("lavoro", "avvisi_backup"))
		lavori.Go(func() { avvisiBackup.Lavoro(ctxLavori, aspettaAvvisi) })
		if resti != nil {
			aspettaResti := o.aspettaResti
			if aspettaResti == nil {
				aspettaResti = func(ctx context.Context, d time.Duration) bool { return aspettaPer(ctx, d) }
			}
			lavori.Go(func() { resti.Lavoro(ctxLavori, aspettaResti, clock.Sistema{}) })
		}
		// Il controllo degli aggiornamenti, una volta al giorno al minuto della macchina (slice 213).
		if aggiornamentiDaInternet != nil {
			minuto := aggiornamenti.MinutoDellaMacchina(aggiornamenti.IdentificativoMacchina())
			lavori.Go(func() {
				aggiornamentiDaInternet.Lavoro(ctxLavori, func(ctx context.Context, d time.Duration) bool { return aspettaPer(ctx, d) },
					clock.Sistema{}, minuto)
			})
		}
	}
	// I sidecar dell'IA (PIANO §1.8, slice 111), solo quelli scritti nel file dell'apparecchio (di default
	// nessuno). Un sidecar che non parte non ferma serve: il supervisore lo riprova con attese crescenti. Per
	// l'estrazione la verifica del modello (slice 203) gira nel supervisore, prima di ogni avvio: non ritarda serve.
	// All'arresto il supervisore ferma il figlio e il suo gruppo prima che serve chiuda il database.
	for _, sup := range supervisori {
		if o.conSidecar != nil {
			o.conSidecar(sup)
		}
		lavori.Go(func() { sup.Lavoro(ctxLavori) })
	}
	if pronto != nil {
		pronto(li.Addr(), lp.Addr())
	}
	select {
	case <-ctx.Done():
		return accese.spegni()
	case err := <-accese.cadute:
		accese.chiudi()
		return err
	}
}

// controllaFacce controlla dove ascolteranno le due facce, prima di aprire qualunque cosa. La usano serve e la pagina di blocco.
func controllaFacce(o opzioniServe, conf apparecchio.Configurazione, avvisi io.Writer) error {
	// Le facce sono in chiaro: ascoltano solo su loopback, dove le raggiunge solo tailscaled che fa
	// il TLS (OPS-12, decisione del 30/10/2026). -ascolto-non-locale, solo per lo sviluppo e il
	// banco (il container), lo dice forte. Il controllo viene prima del database.
	if o.AscoltoNonLocale {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: ascolto fuori da loopback permesso (%s): le facce in chiaro "+
			"si raggiungono dalla rete; solo per lo sviluppo e il banco, mai sul PC del negozio\n", opzioneAscoltoNonLocale)
	} else {
		for _, f := range []struct{ nome, indirizzo string }{{"faccia interna", o.Interna}, {"faccia pubblica", o.Pubblica}} {
			if err := controllaAscoltoLocale(f.indirizzo); err != nil {
				return fmt.Errorf("%s: %w", f.nome, err)
			}
		}
	}
	// Una faccia su una porta effimera ferma l'avvio, anche con -ascolto-non-locale (slice 221, D-218): una
	// connessione in uscita può prendersela mentre serve è fermo e serve non ripartirebbe.
	var effimere apparecchio.Intervallo
	if o.effimere != nil {
		effimere = *o.effimere
	} else {
		radice := o.radiceSistema
		if radice == "" {
			radice = "/"
		}
		effimere = apparecchio.IntervalloEffimeroIn(radice)
	}
	return controllaPorteDelleFacce(o.Interna, o.Pubblica, effimere, conf.Sidecar)
}

// apriFacce apre le due facce e controlla dove ascoltano davvero; con un errore non ne resta aperta nessuna.
func apriFacce(o opzioniServe) (li, lp net.Listener, err error) {
	ascolta := o.ascolta
	if ascolta == nil {
		ascolta = net.Listen
	}
	li, err = ascolta("tcp", o.Interna)
	if err != nil {
		return nil, nil, fmt.Errorf("faccia interna: %w", err)
	}
	if !o.AscoltoNonLocale {
		if err := ascoltoLocale(li.Addr()); err != nil {
			return nil, nil, errors.Join(fmt.Errorf("faccia interna: %w", err), li.Close())
		}
	}
	lp, err = ascolta("tcp", o.Pubblica)
	if err != nil {
		return nil, nil, errors.Join(fmt.Errorf("faccia pubblica: %w", err), li.Close())
	}
	if !o.AscoltoNonLocale {
		if err := ascoltoLocale(lp.Addr()); err != nil {
			return nil, nil, errors.Join(fmt.Errorf("faccia pubblica: %w", err), li.Close(), lp.Close())
		}
	}
	return li, lp, nil
}

// facceAccese sono i server delle due facce; cadute riceve l'errore di quello che smette da solo.
type facceAccese struct {
	interna, pubblica *http.Server
	cadute            chan error
}

func accendiFacce(li, lp net.Listener, interna, pubblica http.Handler) *facceAccese {
	f := &facceAccese{interna: nuovoServer(interna), pubblica: nuovoServer(pubblica), cadute: make(chan error, 2)}
	go func() { f.cadute <- f.interna.Serve(li) }()
	go func() { f.cadute <- f.pubblica.Serve(lp) }()
	return f
}

// chiudi le chiude subito, dopo che una è caduta: conta il suo errore, la chiusura è solo pulizia.
func (f *facceAccese) chiudi() {
	_ = f.interna.Close()
	_ = f.pubblica.Close()
}

// spegni lascia finire le richieste in corso, al più per 10 secondi.
func (f *facceAccese) spegni() error {
	fine, annulla := context.WithTimeout(context.Background(), 10*time.Second)
	defer annulla()
	return errors.Join(f.interna.Shutdown(fine), f.pubblica.Shutdown(fine))
}

// nuovoServer è un server HTTP di una faccia. DisableGeneralOptionsHandler: «OPTIONS *» arriva
// alla faccia (404 come lo standalone). I tempi massimi tengono a bada i client lenti: le facce
// leggono anche i corpi dei moduli (fino a 1 MB) in ReadTimeout. Il caricamento delle foto dalla
// scheda (fino a due foto da 25 MiB, slice 038) dopo il token e la sessione sposta la scadenza di
// lettura a ogni pezzo di 64 000 byte (chunk_timeout di LiveView, 10 s): un telefono lento ma
// costante finisce, uno fermo si ferma; il tetto è il limite dei byte (web.ModuloConFile). Dalla slice 200 c'è anche il
// tempo massimo di scrittura, web.TempoScrittura (cinque minuti, il perché è lì), che gli stessi caricamenti spostano a
// ogni pezzo.
func nuovoServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:                      h,
		ReadHeaderTimeout:            10 * time.Second,
		ReadTimeout:                  60 * time.Second,
		WriteTimeout:                 web.TempoScrittura,
		IdleTimeout:                  120 * time.Second,
		DisableGeneralOptionsHandler: true,
	}
}

type opzioniReset struct {
	DB, Config string
	// URL, se c'è, sostituisce indirizzo_interno del file di configurazione, solo per questo link.
	URL string
}

// resetLink è il comando locale della password dimenticata del titolare (D-04): chi ha in mano
// l'apparecchio è il titolare. Il link si scrive solo su out, il terminale: mai nel registro del
// processo né nel database (lì c'è solo il suo SHA-256). Vale 30 minuti, una volta; il registro
// delle azioni ha la riga password_reset.requested senza il token. Si costruisce sull'indirizzo
// della faccia interna del file dell'apparecchio (011b), o su -url. Il database non si migra: lo
// fa «gestrip serve». Se la scrittura sul terminale fallisce dopo il commit, il link resta valido
// ma non stampato (come nella 011): scade da solo e il comando si rilancia.
func resetLink(ctx context.Context, o opzioniReset, out io.Writer) (err error) {
	// Come serve: un segreto come valore nell'ambiente ferma ogni comando (OPS-13, runtime.exs).
	if err := segreti.ControllaAmbiente(os.LookupEnv); err != nil {
		return err
	}
	base, err := indirizzoDelLink(o.URL, o.Config)
	if err != nil {
		return err
	}
	// db.Apri crea il file se manca: un percorso sbagliato lascerebbe un database vuoto.
	if fi, err := os.Stat(o.DB); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("database %s non trovato: lo crea «gestrip serve»", o.DB)
	}
	// Mai da root, mai durante un'operazione del giornale né con il giornale fermo (slice console, D-227).
	lg, err := guardiaConsole(o.DB, false)
	if err != nil {
		return err
	}
	defer func() { _ = lg.Rilascia() }() // per ultimo: dopo il database
	d, err := db.ApriEsistente(o.DB)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }()
	token, email, scade, err := accounts.NuovoRecupero(d, clock.Sistema{}).LinkDallaConsole(ctx)
	if err != nil {
		return err
	}
	// Un link nuovo annulla quelli aperti, come nello standalone: anche quello chiesto dalla pagina
	// e mandato su Telegram o per email (slice 174).
	_, err = fmt.Fprintf(out, "Link per reimpostare la password di %s,\nvalido fino alle %s (%d minuti) e una sola volta:\n%s/reset/%s\n"+
		"Attenzione: una nuova richiesta dalla pagina «Password dimenticata?» annulla questo link.\n",
		email, clock.Timbro(scade), int(accounts.DurataReset.Minutes()), base, token)
	return err
}

type opzioniInvito struct {
	DB, Config, URL string
	Email           string
	// Nome e Ruolo valgono solo per un account nuovo; vuoti: nessun nome, dipendente.
	Nome, Ruolo string
}

// invito è il comando locale degli inviti (D-32), con le regole di reset-link: l'account nuovo
// riceve il suo link, quello ancora in attesa della password un link nuovo che annulla i vecchi.
// Il link si scrive solo su out, il terminale; il registro delle azioni ha la riga con attore
// «console», senza il token. Il database non si migra e non si crea.
func invito(ctx context.Context, o opzioniInvito, out io.Writer) (err error) {
	// Come serve: un segreto come valore nell'ambiente ferma ogni comando (OPS-13, runtime.exs).
	if err := segreti.ControllaAmbiente(os.LookupEnv); err != nil {
		return err
	}
	base, err := indirizzoDelLink(o.URL, o.Config)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(o.DB); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("database %s non trovato: lo crea «gestrip serve»", o.DB)
	}
	// Mai da root, mai durante un'operazione del giornale né con il giornale fermo (slice console, D-227).
	lg, err := guardiaConsole(o.DB, false)
	if err != nil {
		return err
	}
	defer func() { _ = lg.Rilascia() }() // per ultimo: dopo il database
	d, err := db.ApriEsistente(o.DB)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }()
	inviti := accounts.NuoviInviti(d, clock.Sistema{})
	console := audit.Contesto{Attore: "console"}
	id, inAttesa, trovato, err := inviti.AccountAttivo(ctx, o.Email)
	if err != nil {
		return err
	}
	var inv accounts.Invito
	var testa string
	switch {
	case trovato && !inAttesa:
		return fmt.Errorf("l'account %s ha già una password: nessun nuovo link", accounts.NormalizzaEmail(o.Email))
	case trovato && (o.Ruolo != "" || o.Nome != ""):
		return fmt.Errorf("l'account %s esiste già: -ruolo e -nome valgono solo per un account nuovo", accounts.NormalizzaEmail(o.Email))
	case trovato:
		if inv, err = inviti.NuovoLink(ctx, id, console); err != nil {
			return err
		}
		testa = fmt.Sprintf("Nuovo link d'invito per %s: il precedente non vale più.\n", inv.Email)
	default:
		ruolo := o.Ruolo
		if ruolo == "" {
			ruolo = accounts.Dipendente
		}
		inv, err = inviti.Invita(ctx, o.Email, o.Nome, ruolo, console)
		switch {
		case errors.Is(err, accounts.ErrRuoloNonValido):
			return fmt.Errorf("-ruolo deve essere %s o %s", accounts.Titolare, accounts.Dipendente)
		case errors.Is(err, accounts.ErrEmailNonValida):
			return errors.New("-email non è un indirizzo email valido")
		case errors.Is(err, accounts.ErrNomeNonValido):
			return errors.New("-nome è più lungo di 120 caratteri")
		case err != nil:
			return err
		}
		testa = fmt.Sprintf("Account %s aggiunto come %s.\n", inv.Email, ruolo)
	}
	if inInvito != nil {
		inInvito()
	}
	_, err = fmt.Fprintf(out, "%sLink d'invito, valido fino alle %s (%d minuti) e una sola volta:\n%s/invito/%s\n"+
		"Attenzione: un nuovo link dalla pagina utenti annulla questo link.\n",
		testa, clock.Timbro(inv.Scade), int(accounts.DurataInvito.Minutes()), base, inv.Token)
	return err
}

// inInvito, se c'è, si chiama in invito dopo il lavoro sul database, con i lucchetti ancora tenuti. Serve ai test.
var inInvito func()

type opzioniPrimo struct {
	DB, Config, URL string
}

// primoTitolare è il comando del primo titolare (ACC-16, «sostituita»: al posto dei due file privati
// dell'installer dello standalone), con le regole di reset-link: solo su un database senza nessun
// account, stampa sul terminale il link monouso /configura/<codice>, valido 60 minuti; un codice
// nuovo annulla quelli aperti; il registro delle azioni ha la riga con attore «console», senza il
// codice. Il database non si migra e non si crea: lo fa «gestrip serve», che serve anche la pagina.
func primoTitolare(ctx context.Context, o opzioniPrimo, out io.Writer) (err error) {
	// Come serve: un segreto come valore nell'ambiente ferma ogni comando (OPS-13, runtime.exs).
	if err := segreti.ControllaAmbiente(os.LookupEnv); err != nil {
		return err
	}
	base, err := indirizzoDelLink(o.URL, o.Config)
	if err != nil {
		return err
	}
	if fi, err := os.Stat(o.DB); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("database %s non trovato: lo crea «gestrip serve»", o.DB)
	}
	// Mai da root, mai durante un'operazione del giornale né con il giornale fermo (slice console, D-227).
	lg, err := guardiaConsole(o.DB, false)
	if err != nil {
		return err
	}
	defer func() { _ = lg.Rilascia() }() // per ultimo: dopo il database
	d, err := db.ApriEsistente(o.DB)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, d.Chiudi()) }()
	codice, scade, err := accounts.NuovoPrimoTitolare(d, clock.Sistema{}).LinkDallaConsole(ctx)
	if errors.Is(err, accounts.ErrGiaConfigurato) {
		return fmt.Errorf("%w: il primo titolare si crea solo su un database senza account; per un altro account usa "+
			"«gestrip invito», per la password del titolare «gestrip reset-link»", err)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Link per creare il primo titolare, valido fino alle %s (%d minuti) e una sola volta:\n%s/configura/%s\n"+
		"Attenzione: un nuovo «gestrip primo-titolare» annulla questo link.\n",
		clock.Timbro(scade), int(accounts.DurataPrimoTitolare.Minutes()), base, codice)
	return err
}

type opzioniImport struct {
	importer.Opzioni
	// SenzaVolumeCifrato salta il controllo del volume cifrato sulla cartella della destinazione,
	// come in serve (sviluppo, banco, prove in tmpfs).
	SenzaVolumeCifrato bool
	// radiceSistema è dove si leggono /proc e /sys; vuota: «/». Serve ai test.
	radiceSistema string
	// dopoTabella, se c'è, si chiama dopo ogni tabella copiata. Serve ai test.
	dopoTabella func(context.Context, string)
}

// importDeiTest è dopoTabella per il processo figlio dei test (figlio_linux_test.go); nil fuori
// dai test.
var importDeiTest func(context.Context, string)

func opzioniDiImport(fs *flag.FlagSet) *opzioniImport {
	o := &opzioniImport{}
	fs.BoolVar(&o.Sintetico, "sintetico", false, "la sorgente ha solo dati inventati")
	fs.BoolVar(&o.Autorizzato, "autorizzato", false, "la sorgente è una copia di dati veri, con -riferimento")
	fs.StringVar(&o.Riferimento, "riferimento", "", "con -autorizzato: chi ha autorizzato l'import e quando (va nel report)")
	fs.StringVar(&o.Sorgente, "sorgente", "", "il database dello standalone, già decifrato (SQLite in chiaro)")
	fs.StringVar(&o.Sha256, "sha256", "", "lo SHA-256 atteso della sorgente (sha256sum)")
	fs.Int64Var(&o.Dimensione, "dimensione", 0, "la dimensione attesa della sorgente in byte (facoltativa)")
	fs.StringVar(&o.Destinazione, "destinazione", "", "il database Go nuovo: non deve esistere")
	fs.StringVar(&o.Report, "report", "", "il report.json: non deve esistere")
	fs.StringVar(&o.Media, "media", "", "la cartella media dello standalone (si legge soltanto); i file vanno in media/ accanto alla destinazione, che non deve esistere")
	fs.BoolVar(&o.SenzaMedia, "senza-media", false, "importa il database senza i file media (scelta esplicita, segnalata nel report)")
	fs.StringVar(&o.Miniature, "miniature", "", "la cartella delle miniature dello standalone (facoltativa): si contano, non si importano")
	fs.BoolVar(&o.SenzaVolumeCifrato, strings.TrimPrefix(apparecchio.OpzioneSenzaVolumeCifrato, "-"), false,
		"salta il controllo che la destinazione stia su un volume cifrato (LUKS): solo per lo sviluppo e il banco, mai sul PC del negozio")
	return o
}

// importa è il comando import: i controlli di ogni comando (OPS-13) e del volume cifrato (OPS-12,
// come serve), poi importer.Importa. Il registro (stderr) non ha mai valori dei dati né il
// percorso della sorgente: solo il verdetto, i conteggi, l'impronta e il percorso del report.
func importa(ctx context.Context, o opzioniImport, avvisi io.Writer) (importer.Esito, error) {
	if err := segreti.ControllaAmbiente(os.LookupEnv); err != nil {
		return importer.Esito{}, err
	}
	// Mai da root e mai insieme a un aggiornamento (slice 211c, D-220): il lucchetto delle operazioni della cartella dei
	// dati della macchina, come restore; solo il lucchetto (il giornale non si tocca). Non nella cartella della
	// destinazione: un import rifiutato non deve lasciarci niente.
	if err := rifiutaRoot(); err != nil {
		return importer.Esito{}, err
	}
	lo, err := prendiLucchettoOperazioni(datiDellaMacchina)
	if err != nil {
		return importer.Esito{}, err
	}
	defer func() { _ = lo.Rilascia() }() // solo il lucchetto: niente da scrivere
	if err := rifiutaDatiInMovimento(avvisi); err != nil {
		return importer.Esito{}, fmt.Errorf("%w. Non ho toccato niente", err)
	}
	if err := assolutiDiImport(&o.Opzioni); err != nil {
		return importer.Esito{}, err
	}
	if o.SenzaVolumeCifrato {
		_, _ = fmt.Fprintf(avvisi, "gestrip: ATTENZIONE: controllo del volume cifrato spento (%s): i dati stanno in chiaro; "+
			"solo per lo sviluppo e il banco, mai sul PC del negozio\n", apparecchio.OpzioneSenzaVolumeCifrato)
	} else {
		radice := o.radiceSistema
		if radice == "" {
			radice = "/"
		}
		if o.Destinazione == "" {
			return importer.Esito{}, errors.New("servono -sorgente, -destinazione e -report")
		}
		if err := apparecchio.ControllaVolumeCifrato(apparecchio.Sistema{Radice: radice}, o.Destinazione); err != nil {
			return importer.Esito{}, err
		}
	}
	oi := o.Opzioni
	oi.Orologio = clock.Sistema{}
	oi.DopoTabella = o.dopoTabella
	return importer.Importa(ctx, oi)
}

// dipendenzeWeb è quello che serve alle due facce. Alle facce solo sottochiavi, mai la chiave del
// server; l'indirizzo interno e il percorso del file vengono dalla configurazione dell'apparecchio.
// mediaServe sono i media di serve (T4.3): l'archivio accanto al database, il lavoratore delle foto
// (il processo figlio `gestrip image-worker`: in produzione la conversione non gira mai nel processo
// che serve le pagine) e la cache delle miniature, anche lei accanto al database (come
// thumbnail_cache_path di produzione nello standalone), con il suo riscaldatore.
type mediaServe struct {
	archivio     *media.Archivio
	lavoratore   *imaging.Lavoratore
	miniature    *media.Miniature
	riscaldatore *media.Riscaldatore
	caricamenti  string // la cartella delle foto in arrivo dalla scheda (slice 038), accanto al database
	// segretoFlask verifica e firma i link storici della vecchia app (slice 064); il valore zero
	// rifiuta ogni firma. Non si stampa (firmeflask.Segreto).
	segretoFlask firmeflask.Segreto
	// segretoStandalone verifica i Phoenix.Token degli artigiani già mandati dallo standalone (D-87,
	// slice 084); il valore zero li rifiuta tutti. Non si stampa (firmephoenix.Segreto).
	segretoStandalone firmephoenix.Segreto
	// posta e chiaveEmail sono l'avviso email del cliente (slice 070): la coda in uscita di serve e la
	// sottochiave dei link di conferma e di disattivazione (db.SottoChiaviDiServe: Email). Senza, la
	// pagina del cliente non ha il riquadro email.
	posta       buste.Posta
	chiaveEmail []byte
}

// percorsoSegretoFlask è il file del segreto Flask per il database dbp: secrets/segreto_flask nella
// sua cartella (PIANO §1.9: /var/lib/gestrip/secrets/segreto_flask sull'apparecchio).
func percorsoSegretoFlask(dbp string) string {
	return filepath.Join(filepath.Dir(dbp), "secrets", "segreto_flask")
}

// percorsoSegretoStandalone è il file del secret_key_base dello standalone per il database dbp:
// secrets/segreto_standalone nella sua cartella (/var/lib/gestrip/secrets/segreto_standalone
// sull'apparecchio).
func percorsoSegretoStandalone(dbp string) string {
	return filepath.Join(filepath.Dir(dbp), "secrets", "segreto_standalone")
}

// mediaDelServe dà i media del database dbp; la cache delle miniature scrive in registro.
func mediaDelServe(dbp string, registro *slog.Logger) (mediaServe, error) {
	l, err := imaging.NuovoLavoratore()
	if err != nil {
		return mediaServe{}, err
	}
	a := media.Nuovo(media.CartellaDi(dbp))
	m := media.NuoveMiniature(a, media.MiniatureDi(dbp), l)
	m.Registro = registro
	// Le foto in arrivo dalla scheda stanno accanto al database (sul volume cifrato, OPS-12), mai in
	// /tmp; quelle rimaste da un arresto a metà si tolgono prima di ascoltare.
	caricamenti := filepath.Join(filepath.Dir(dbp), "caricamenti")
	if err := web.PulisciCaricamenti(caricamenti); err != nil {
		return mediaServe{}, fmt.Errorf("cartella dei caricamenti: %w", err)
	}
	return mediaServe{archivio: a, lavoratore: l, miniature: m, riscaldatore: media.NuovoRiscaldatore(m), caricamenti: caricamenti}, nil
}

// buste sono le buste di serve, con i media se ci sono.
func (m mediaServe) buste(d *db.DB) *buste.Buste {
	b := buste.Nuove(d, clock.Sistema{}).ConSegretoFlask(m.segretoFlask)
	if m.posta != nil {
		b.ConPosta(m.posta, m.chiaveEmail)
	}
	if m.archivio != nil {
		// La pulizia dei media dello stesso archivio (slice 140, dubbio 7 della 139): l'eliminazione definitiva del
		// cestino ne prende i lucchetti (sono dell'archivio, condivisi con il giro della pulizia di serve) e ne svuota
		// la coda subito dopo il commit.
		// Il compressore della conservazione delle foto (slice 143) è lo stesso processo delle immagini dei caricamenti.
		b.ConFoto(m.archivio, m.lavoratore).ConMiniature(m.miniature).ConRiscaldatore(m.riscaldatore).
			ConPulizia(media.NuovaPulizia(d, m.archivio, m.miniature)).ConCompressoreFoto(m.lavoratore).
			ConMarchio(m.lavoratore) // il logo e le icone del negozio (slice 171), nello stesso processo delle immagini
	}
	return b
}

// vendite sono le vendite di serve, con le foto (slice 151) se ci sono i media: lo stesso archivio e lo stesso processo
// delle immagini delle buste.
func (m mediaServe) vendite(d *db.DB) *vendite.Vendite {
	// Il segreto Flask anche alle vendite: i vecchi QR della garanzia /g/ (slice 164, VEN-30).
	v := vendite.Nuove(d, clock.Sistema{}).ConSegretoFlask(m.segretoFlask)
	if m.archivio != nil {
		v.ConFoto(m.archivio, m.lavoratore)
	}
	return v
}

func dipendenzeWeb(d *db.DB, chiavi db.SottoChiavi, conf apparecchio.Configurazione, o opzioniServe, m mediaServe) web.Dipendenze {
	registro := audit.Nuovo(d, clock.Sistema{})
	return web.Dipendenze{Sonda: d, Utenti: accounts.NuoviUtenti(d, clock.Sistema{}),
		ChiaveSessione: chiavi.Sessione, ChiaveCSRF: chiavi.CSRF, ChiaveGalleria: chiavi.Galleria,
		Orologio: clock.Sistema{}, Limiti: ratelimit.Nuovo(clock.Sistema{}), Audit: registro, Consultazione: registro,
		Recupero: accounts.NuovoRecupero(d, clock.Sistema{}), Inviti: accounts.NuoviInviti(d, clock.Sistema{}),
		PrimoTitolare: accounts.NuovoPrimoTitolare(d, clock.Sistema{}), Buste: m.buste(d).ConIndirizzoPubblico(conf.IndirizzoPubblico).ConIndirizzoInterno(conf.IndirizzoInterno).
				ConLinkArtigiano(chiavi.Artigiano, m.segretoStandalone),
		Vendite: m.vendite(d),
		// Il registro di emergenza: pagine e banner (slice 180), apertura e chiusura con l'avviso al titolare nella coda in
		// uscita di serve (slice 181; senza coda nessun avviso).
		Emergenza:        emergenza.NuovoRegistro(d, clock.Sistema{}).ConPosta(m.posta),
		IndirizzoInterno: conf.IndirizzoInterno, IndirizzoPubblico: conf.IndirizzoPubblico, Configurazione: o.Config,
		Caricamenti: m.caricamenti, Stampanti: printing.NuovoCUPS(o.ComandiStampa),
		// La pagina dell'assistente (slice 107): la configurazione salvata è quella che il client del modello legge.
		Assistente: assist.NuoveImpostazioni(d, clock.Sistema{})}
}

// recuperoDiServe è la password dimenticata di serve (slice 174): il link della pagina parte subito sui canali del
// negozio della coda in uscita (mai in coda; nella copia isolata nessun provider, quindi nessun invio) ed è costruito
// su indirizzo_interno (D-28; senza, nessun invio: D-167).
func recuperoDiServe(d *db.DB, coda *uscita.Coda, interno string, registro *slog.Logger) *accounts.Recupero {
	return accounts.NuovoRecupero(d, clock.Sistema{}).ConInvio(coda, interno, registro.With("lavoro", "recupero_password"))
}

// indirizzoDelLink è l'indirizzo su cui si costruisce un link della console: -url se c'è,
// altrimenti indirizzo_interno del file dell'apparecchio (011b).
func indirizzoDelLink(u, config string) (string, error) {
	if u != "" {
		base, err := apparecchio.ControllaIndirizzo(u)
		if err != nil {
			return "", fmt.Errorf("-url: %w", err)
		}
		return base, nil
	}
	base, err := apparecchio.IndirizzoInterno(config)
	if errors.Is(err, apparecchio.ErrNonConfigurato) {
		return "", fmt.Errorf("%w: %s, oppure dai -url per questo link", err, apparecchio.ComeConfigurare(config))
	}
	if errors.Is(err, apparecchio.ErrFileMancante) {
		return "", fmt.Errorf("%w. Solo per questo link puoi dare -url", err)
	}
	return base, err
}

// databaseOppureEsce è percorsoDelDatabase per i comandi che leggono le opzioni qui in main: uno sbagliato è un uso sbagliato, uscita 2.
func databaseOppureEsce(scritto string) string {
	p, err := percorsoDelDatabase(scritto)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gestrip:", err)
		os.Exit(2)
	}
	return p
}

// argomentiFiniti: dopo le opzioni non deve restare niente (un -ruolo scritto male finirebbe lì).
func argomentiFiniti(resto []string) error {
	if len(resto) > 0 {
		return fmt.Errorf("argomenti in più: %s", strings.Join(resto, " "))
	}
	return nil
}

// providerDiServe sono i provider veri della coda in uscita: SMTP (slice 069) e il bot Telegram (slice
// 071, sull'indirizzo del Bot API dato), che leggono la loro configurazione dal database a ogni tentativo e
// restano fermi finché il canale non è configurato e acceso (D-03).
func providerDiServe(d *db.DB, endpointTelegram string) map[string]uscita.Provider {
	return map[string]uscita.Provider{uscita.CanaleEmail: uscita.NuovoSMTP(d, clock.Sistema{}),
		uscita.CanaleTelegram: uscita.NuovoTelegram(d, endpointTelegram)}
}
