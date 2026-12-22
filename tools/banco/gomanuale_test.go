package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// dbConBuste crea in dir un database del Go migrato con tre buste inventate (con un'etichetta ciascuna), un artigiano, il
// titolare con la password e il profilo del negozio, e lo chiude.
func dbConBuste(t *testing.T, dir string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "gestrip.db")
	d, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	if _, err := d.Migra(ctx, clock.Sistema{}); err != nil {
		t.Fatal(err)
	}
	b := buste.Nuove(d, clock.Sistema{})
	for i, desc := range []string{"Anello da stringere", "Collana da accorciare", "Bracciale da saldare"} {
		if _, err := b.Crea(ctx, buste.Accettazione{NomeCliente: "Cliente Prova", TelefonoCliente: "333 000 0001",
			DataAccettazione: "2026-10-31", Descrizione: desc, CodiceQR: []string{"QR-PROVA-1", "QR-PROVA-2", "QR-PROVA-3"}[i]}, auditBanco); err != nil {
			t.Fatal(err)
		}
	}
	nome := "Laboratorio Prova"
	if _, err := b.CreaArtigiano(ctx, buste.DatiArtigiano{Nome: &nome}, auditBanco); err != nil {
		t.Fatal(err)
	}
	adesso := clock.Sistema{}.Adesso().Format(db.FormatoIstante)
	if _, err := d.Scrittura.ExecContext(ctx, `INSERT INTO utenti (email, hash_password, ruolo, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?)`,
		"titolare@example.invalid", accounts.Hash("password-inventata-di-prova"), accounts.Titolare, adesso, adesso); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Scrittura.ExecContext(ctx, `INSERT INTO profilo_negozio (nome, condizioni_garanzia, creato_il, aggiornato_il)
		VALUES ('Negozio Prova', 'Condizioni di garanzia inventate.', ?, ?)`, adesso, adesso); err != nil {
		t.Fatal(err)
	}
	return p
}

// I dati del Go dei backup: una busta nel cestino da 45 giorni (zero giorni rimasti: «Finestra scaduta»), che non si
// elimina senza un backup verificato, e l'avviso della D-130 nel registro con l'attore della conservazione.
func TestSeminaGoBackup(t *testing.T) {
	if _, err := seminaGoBackup(filepath.Join(t.TempDir(), "gestrip.db"), time.Now()); err == nil {
		t.Fatal("database assente accettato")
	}
	p := dbConBuste(t, t.TempDir())
	adesso := time.Now().UTC()
	semi, err := seminaGoBackup(p, adesso)
	if err != nil {
		t.Fatal(err)
	}
	id := semi.Busta
	d, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	b := buste.Nuove(d, clock.Sistema{})
	c, err := b.Cestino(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Voci) != 1 || c.Voci[0].ID != id || c.Voci[0].GiorniRimasti != 0 {
		t.Fatalf("cestino %+v", c)
	}
	if giorni := clock.DataDi(adesso).Sub(clock.DataDi(c.Voci[0].CancellataIl)); giorni != giorniCestinoScaduto {
		t.Errorf("nel cestino da %d giorni", giorni)
	}
	// Con la coda dei media, come in serve: il rifiuto è quello della figura 12.4, e la busta resta nel cestino.
	b.ConPulizia(media.NuovaPulizia(d, media.Nuovo(media.CartellaDi(p)), nil))
	_, err = b.EliminaDalCestino(ctx, buste.FamigliaBuste, id, auditBanco, true)
	if !errors.Is(err, buste.ErrSenzaBackupVerificato) || buste.MessaggioEliminazione(err) != buste.MsgServeBackupVerificato {
		t.Errorf("eliminazione: %v (%q)", err, buste.MessaggioEliminazione(err))
	}
	if c, err := b.Cestino(ctx); err != nil || len(c.Voci) != 1 {
		t.Errorf("dopo il rifiuto il cestino ha %+v (%v)", c, err)
	}
	var attore, risorsa, esito, dati string
	if err := d.Lettura.QueryRow(`SELECT attore, risorsa, esito, dati FROM eventi_audit WHERE azione = ?`,
		buste.AzioneCancellazioneFotoSospesa).Scan(&attore, &risorsa, &esito, &dati); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(dati), &m); err != nil {
		t.Fatal(err)
	}
	if attore != "retention" || risorsa != "photo_retention" || esito != "skipped" || m["message"] != buste.MsgCancellazioneFotoSospesa {
		t.Errorf("avviso %s %s %s %v", attore, risorsa, esito, m)
	}
	// La consegna rimasta aperta (slice 197): del 12/03/2026 alle 15:04, con le due buste fuori dal cestino.
	rimaste, err := b.ConsegneRimasteAperte(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(rimaste) != 1 || rimaste[0].ID != semi.Consegna || rimaste[0].Buste != 2 || rimaste[0].Artigiano != "Laboratorio Prova" ||
		!rimaste[0].Aperta.Equal(aperturaConsegnaRimasta) || clock.Timbro(rimaste[0].Aperta) != "12/03/2026 15:04" {
		t.Errorf("rimaste aperte %+v", rimaste)
	}
	// L'account disattivato e il link della password dimenticata, che apre la pagina per il titolare.
	var email string
	var attivo int
	if err := d.Lettura.QueryRow(`SELECT email, attivo FROM utenti WHERE id = ?`, semi.Utente).Scan(&email, &attivo); err != nil ||
		email != emailDisattivato || attivo != 0 {
		t.Errorf("account disattivato %q %d %v", email, attivo, err)
	}
	if semi.Reset == "" {
		t.Fatal("nessun link della password dimenticata")
	}
	if email, ok, err := accounts.NuovoRecupero(d, clock.Sistema{}).AccountDel(ctx, semi.Reset); err != nil || !ok || email != "titolare@example.invalid" {
		t.Errorf("link della password dimenticata: %q %v %v", email, ok, err)
	}
}

// Senza artigiani, o senza due buste libere con un'etichetta sola, la consegna rimasta aperta non si prepara.
func TestSeminaGoBackupSenzaConsegna(t *testing.T) {
	for _, tc := range []struct{ nome, sql string }{
		{"senza artigiani", `DELETE FROM artigiani`},
		{"etichette doppie", `UPDATE buste SET codice_qr = 'QR-PROVA-2' WHERE codice_qr = 'QR-PROVA-3'`},
	} {
		t.Run(tc.nome, func(t *testing.T) {
			p := dbConBuste(t, t.TempDir())
			d, err := db.Apri(p)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := d.Scrittura.Exec(tc.sql); err != nil {
				t.Fatal(err)
			}
			_ = d.Chiudi()
			if _, err := seminaGoBackup(p, time.Now()); err == nil || !strings.Contains(err.Error(), "consegna rimasta aperta") {
				t.Errorf("errore %v", err)
			}
		})
	}
}

// La copia sorgente della copia isolata: una vendita emessa nel cestino da 45 giorni, «Finestra scaduta», che non si
// elimina senza un backup verificato.
func TestSeminaCopiaIsolata(t *testing.T) {
	if _, err := seminaCopiaIsolata(filepath.Join(t.TempDir(), "gestrip.db"), time.Now()); err == nil {
		t.Fatal("database assente accettato")
	}
	p := dbConBuste(t, t.TempDir())
	adesso := time.Now().UTC()
	id, err := seminaCopiaIsolata(p, adesso)
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	ctx := context.Background()
	b := buste.Nuove(d, clock.Sistema{})
	c, err := b.Cestino(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Voci) != 1 || c.Voci[0].Famiglia != buste.FamigliaVendite || c.Voci[0].ID != id || c.Voci[0].GiorniRimasti != 0 ||
		c.Voci[0].Etichetta != articoloVenditaIso || c.Voci[0].Dettaglio != acquirenteVenditaIso || c.Voci[0].Stato != vendite.StatoEmessa ||
		c.Voci[0].NumeroDocumento == nil {
		t.Fatalf("cestino %+v", c)
	}
	if giorni := clock.DataDi(adesso).Sub(clock.DataDi(c.Voci[0].CancellataIl)); giorni != giorniCestinoScaduto {
		t.Errorf("nel cestino da %d giorni", giorni)
	}
	b.ConPulizia(media.NuovaPulizia(d, media.Nuovo(media.CartellaDi(p)), nil))
	if _, err := b.EliminaDalCestino(ctx, buste.FamigliaVendite, id, auditBanco, true); !errors.Is(err, buste.ErrSenzaBackupVerificato) {
		t.Errorf("eliminazione: %v", err)
	}
	// Senza profilo del negozio la vendita non si emette.
	p = dbConBuste(t, t.TempDir())
	d2, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d2.Scrittura.Exec(`DELETE FROM profilo_negozio`); err != nil {
		t.Fatal(err)
	}
	_ = d2.Chiudi()
	if _, err := seminaCopiaIsolata(p, adesso); err == nil || !strings.Contains(err.Error(), "emissione") {
		t.Errorf("senza profilo: %v", err)
	}
}

// Il file dell'apparecchio del Go dei backup è valido per il programma e dice solo dov'è la chiavetta.
func TestConfGoBackup(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.conf")
	if err := os.WriteFile(p, []byte(confGoBackup()), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := apparecchio.Leggi(p)
	if err != nil {
		t.Fatal(err)
	}
	if c.ChiavettaBackup != chiavettaGoBackup || c.IndirizzoInterno != "" || c.IndirizzoPubblico != "" {
		t.Errorf("configurazione %+v", c)
	}
}

func TestComandiGoManuale(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GESTRIP_BANCO_RUN", dir)
	n, _ := nomiPer("t9")
	sftp := comandoSFTPFinto(n, "/b/banco")
	s := strings.Join(sftp, " ")
	for _, x := range []string{"run -d ", "--name grgo-t9-sftp", "--network grgo-t9-net", "--network-alias sftp.esempio.invalid",
		"--label grgo=1", "--user 1000:1000", "--cap-drop ALL", "--read-only", "src=/b/banco,dst=/banco/banco,readonly",
		immagineBase + " /banco/banco sftp-finto -ascolta :23"} {
		if !strings.Contains(s, x) {
			t.Errorf("server SFTP senza %q: %s", x, s)
		}
	}
	bk := comandoGoManuale(n, "/g/gestrip", suffissoGoBackup, filepath.Join(n.dir, cartellaGoBackup), filepath.Join(n.dir, fileConfGoBackup),
		filepath.Join(n.dir, cartellaScambioGoBackup))
	iso := comandoGoManuale(n, "/g/gestrip", suffissoGoIsolata, filepath.Join(n.dir, cartellaGoIsolata, "dati"), "", "")
	for nome, c := range map[string][]string{"backup": bk, "isolata": iso} {
		s := strings.Join(c, " ")
		for _, x := range []string{"--name grgo-t9-go", "--network grgo-t9-net", "--read-only", "src=/g/gestrip,dst=/gestrip,readonly",
			"/gestrip serve -db /data/gestrip.db", "-senza-lavori-automatici"} {
			if !strings.Contains(s, x) {
				t.Errorf("Go %s senza %q: %s", nome, x, s)
			}
		}
		// Mai i dati degli altri due Go.
		for _, x := range []string{filepath.Join(n.dir, "go-data") + ",", filepath.Join(n.dir, cartellaGoTelegram) + ","} {
			if strings.Contains(s, x) {
				t.Errorf("Go %s con i dati di un altro Go: %s", nome, s)
			}
		}
	}
	if s := strings.Join(bk, " "); !strings.Contains(s, "--name grgo-t9-gobk") || !strings.Contains(s, "-config /conf/apparecchio.conf") ||
		!strings.Contains(s, "src="+filepath.Join(n.dir, fileConfGoBackup)+",dst=/conf/apparecchio.conf,readonly") ||
		!strings.Contains(s, "src="+filepath.Join(n.dir, cartellaScambioGoBackup)+",dst=/var/lib/gestrip-scambio,readonly") {
		t.Errorf("Go dei backup: %s", s)
	}
	if s := strings.Join(iso, " "); !strings.Contains(s, "--name grgo-t9-goiso") || strings.Contains(s, "-config") ||
		strings.Contains(s, "gestrip-scambio") ||
		!strings.Contains(s, "src="+filepath.Join(n.dir, cartellaGoIsolata, "dati")+",dst=/data") {
		t.Errorf("copia isolata: %s", s)
	}
	b := strings.Join(comandoBackupManuale(n, "/g/gestrip"), " ")
	r := strings.Join(comandoRipristinoManuale(n, "/g/gestrip", "gestrip-backup-20260315T013000Z.tar.age"), " ")
	for _, x := range []string{"--network none", "/gestrip backup -cartella /archivi -db /data/gestrip.db",
		"src=" + filepath.Join(n.dir, cartellaSorgenteIso) + ",dst=/data"} {
		if !strings.Contains(b, x) {
			t.Errorf("backup senza %q: %s", x, b)
		}
	}
	for _, x := range []string{"--network none", "src=" + filepath.Join(n.dir, cartellaArchiviIso) + ",dst=/archivi,readonly",
		"src=" + filepath.Join(n.dir, cartellaSorgenteIso, "secrets", "chiave_backup") + ",dst=/chiave,readonly",
		"/gestrip restore -archivio /archivi/gestrip-backup-20260315T013000Z.tar.age -cartella /ripristino/dati -chiave /chiave"} {
		if !strings.Contains(r, x) {
			t.Errorf("ripristino senza %q: %s", x, r)
		}
	}
	for _, c := range [][]string{sftp, bk, iso, comandoBackupManuale(n, "/g"), comandoRipristinoManuale(n, "/g", "a")} {
		if pubblicaPorte(c) {
			t.Errorf("porta pubblicata sull'host: %v", c)
		}
	}
	for _, x := range []string{"-sftp", "-gobk", "-goiso", "-bkman", "-ripman", "-notteman"} {
		if !slices.Contains(suffissiContainer(), x) {
			t.Errorf("giu non toglie %s", x)
		}
	}
}

func TestCaddyfileConGoManuale(t *testing.T) {
	n := nomi{host: "synthetic-x", app: "grgo-x-app", gox: "grgo-x-go", base: "grgo-x"}
	if strings.Contains(caddyfileCon(n, false), hostGoBackup) {
		t.Error("i Go delle schermate senza i dati sintetici")
	}
	c := caddyfileCon(n, true)
	for _, x := range []struct{ indirizzo, container string }{{indirizzoGoBackup, "grgo-x-gobk"}, {indirizzoGoIsolata, "grgo-x-goiso"}} {
		i := strings.Index(c, x.indirizzo+" {")
		if i < 0 {
			t.Fatalf("manca %s:\n%s", x.indirizzo, c)
		}
		blocco := c[i:]
		blocco = blocco[:strings.Index(blocco, "\n}\n")]
		if !strings.Contains(blocco, "reverse_proxy "+x.container+":27101") || !strings.Contains(blocco, "reverse_proxy "+x.container+":27102") {
			t.Errorf("blocco di %s:\n%s", x.indirizzo, blocco)
		}
	}
}

// istanzaGoManuale prepara una cartella d'istanza finta con i dati dei due Go e docker finto: il backup scrive un
// archivio, il ripristino la cartella dei dati.
func istanzaGoManuale(t *testing.T) (nomi, *[]string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GESTRIP_BANCO_RUN", filepath.Join(dir, "run"))
	n, _ := nomiPer("t9")
	gestrip, banco := filepath.Join(dir, "gestrip"), filepath.Join(dir, "banco")
	for _, f := range []string{gestrip, banco} {
		if err := os.WriteFile(f, []byte("x"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	dbConBuste(t, filepath.Join(n.dir, "go-data"))
	dbConBuste(t, filepath.Join(n.dir, cartellaGoTelegram))
	rt, _ := json.Marshal(map[string]any{"sintetica": true, "dati": datiSinteticiImport, "gestrip": gestrip})
	if err := os.WriteFile(filepath.Join(n.dir, "runtime.json"), rt, 0o600); err != nil {
		t.Fatal(err)
	}
	var comandi []string
	fa, prova, eseg := dockerFa, dockerProva, eseguibileBanco
	t.Cleanup(func() { dockerFa, dockerProva, eseguibileBanco = fa, prova, eseg })
	eseguibileBanco = func() (string, error) { return banco, nil }
	dockerProva = func(...string) error { return nil }
	dockerFa = func(args ...string) error {
		s := strings.Join(args, " ")
		comandi = append(comandi, s)
		switch {
		case strings.Contains(s, "--name grgo-t9-bkman"):
			return os.WriteFile(filepath.Join(n.dir, cartellaArchiviIso, "gestrip-backup-20261213T101500Z.tar.age"), []byte("a"), 0o600)
		case strings.Contains(s, "--name grgo-t9-ripman"):
			return os.Mkdir(filepath.Join(n.dir, cartellaGoIsolata, "dati"), 0o700)
		case strings.Contains(s, "--name grgo-t9-notteman"):
			// gestrip notte senza la cartella dei download: la prenotazione decade e l'uscita è 1.
			faiDecadere(t, filepath.Join(n.dir, cartellaGoBackup))
			return errors.New("exit status 1")
		}
		return nil
	}
	return n, &comandi
}

// La preparazione: le due copie con il Go di partenza in pausa (e di nuovo acceso), i dati del Go dei backup, la chiave
// dei backup della sorgente, backup e ripristino senza rete, poi i tre container; spegni toglie i tre container.
func TestPreparaGoManuale(t *testing.T) {
	n, comandi := istanzaGoManuale(t)
	spegni, err := preparaGoManuale(n)
	if err != nil {
		t.Fatal(err)
	}
	inizi := []string{"pause grgo-t9-go", "unpause grgo-t9-go", "run --rm --name grgo-t9-notteman", "pause grgo-t9-gotg", "unpause grgo-t9-gotg",
		"run --rm --name grgo-t9-bkman", "run --rm --name grgo-t9-ripman", "run -d --name grgo-t9-sftp", "run -d --name grgo-t9-gobk",
		"run -d --name grgo-t9-goiso"}
	if len(*comandi) != len(inizi) {
		t.Fatalf("comandi docker:\n%s", strings.Join(*comandi, "\n"))
	}
	for i, x := range inizi {
		if !strings.HasPrefix((*comandi)[i], x) {
			t.Errorf("comando %d = %s, atteso %s…", i, (*comandi)[i], x)
		}
	}
	if !strings.Contains((*comandi)[6], "/archivi/gestrip-backup-20261213T101500Z.tar.age") {
		t.Errorf("ripristino di un altro archivio: %s", (*comandi)[6])
	}
	// Gli stati del capitolo 15 (slice 218b): la prenotazione decaduta da gestrip notte, il giornale risolto a mano nei dati
	// del Go dei backup e lo stato dell'aiutante nella sua cartella; niente nei dati del Go del confronto.
	if err := prenotazioneDecaduta(filepath.Join(n.dir, cartellaGoBackup)); err != nil {
		t.Error(err)
	}
	if s := giornale.Leggi(filepath.Join(n.dir, cartellaGoBackup)).Stato; s != giornale.RisoltaAMano {
		t.Errorf("giornale del Go dei backup: %v", s)
	}
	if _, presente, err := aggiorna.LeggiStato(filepath.Join(n.dir, cartellaScambioGoBackup, "stato.json")); err != nil || !presente {
		t.Errorf("stato dell'aiutante del Go dei backup: %v %v", presente, err)
	}
	if s := giornale.Leggi(filepath.Join(n.dir, "go-data")).Stato; s != giornale.Nessuna {
		t.Errorf("giornale del Go del confronto: %v", s)
	}
	if fi, err := os.Stat(filepath.Join(n.dir, cartellaSorgenteIso, "secrets", "chiave_backup")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("chiave dei backup della sorgente: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(n.dir, fileConfGoBackup)); err != nil || string(b) != confGoBackup() {
		t.Errorf("file dell'apparecchio del Go dei backup: %q %v", b, err)
	}
	d, err := db.Apri(filepath.Join(n.dir, cartellaGoBackup, "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	var nel int
	_ = d.Lettura.QueryRow(`SELECT count(*) FROM buste WHERE cancellata_il IS NOT NULL`).Scan(&nel)
	_ = d.Chiudi()
	if nel != 1 {
		t.Errorf("buste nel cestino del Go dei backup: %d", nel)
	}
	// I dati dei Go di partenza non cambiano.
	d, _ = db.Apri(filepath.Join(n.dir, "go-data", "gestrip.db"))
	_ = d.Lettura.QueryRow(`SELECT count(*) FROM buste WHERE cancellata_il IS NOT NULL`).Scan(&nel)
	_ = d.Chiudi()
	if nel != 0 {
		t.Errorf("il Go del confronto ha %d buste nel cestino", nel)
	}
	// Il token del link della password dimenticata (slice 197) solo nel file privato dell'istanza, e la vendita nel
	// cestino nella copia sorgente della copia isolata (quella che va nel backup), non nei Go di partenza.
	reset := filepath.Join(n.dir, fileResetGoBackup)
	if fi, err := os.Stat(reset); err != nil || fi.Mode().Perm() != 0o600 || fi.Size() < 10 {
		t.Errorf("file del token: %v %v", fi, err)
	}
	for dir, attese := range map[string]int{cartellaSorgenteIso: 1, cartellaGoTelegram: 0, cartellaGoBackup: 0} {
		d, _ = db.Apri(filepath.Join(n.dir, dir, "gestrip.db"))
		_ = d.Lettura.QueryRow(`SELECT count(*) FROM vendite WHERE cancellata_il IS NOT NULL`).Scan(&nel)
		_ = d.Chiudi()
		if nel != attese {
			t.Errorf("%s: %d vendite nel cestino, attese %d", dir, nel, attese)
		}
	}
	*comandi = nil
	if err := spegni(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(*comandi, "|") != "rm -f grgo-t9-sftp|rm -f grgo-t9-gobk|rm -f grgo-t9-goiso" {
		t.Errorf("spegnimento: %v", *comandi)
	}
	if _, err := os.Stat(reset); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("il file del token resta dopo lo spegnimento: %v", err)
	}
}

// Un passo che fallisce ferma la preparazione e la pausa finisce lo stesso.
func TestPreparaGoManualeErrori(t *testing.T) {
	t.Run("backup fallito", func(t *testing.T) {
		n, comandi := istanzaGoManuale(t)
		vero := dockerFa
		dockerFa = func(args ...string) error {
			if strings.Contains(strings.Join(args, " "), "--name grgo-t9-bkman") {
				*comandi = append(*comandi, "bkman")
				return errors.New("exit status 1")
			}
			return vero(args...)
		}
		if _, err := preparaGoManuale(n); err == nil || !strings.Contains(err.Error(), "gestrip backup") {
			t.Errorf("errore %v", err)
		}
		for _, c := range *comandi {
			if strings.Contains(c, "-gobk") || strings.Contains(c, "ripman") {
				t.Errorf("dopo il backup fallito: %s", c)
			}
		}
	})
	t.Run("copia fallita e pausa finita", func(t *testing.T) {
		n, comandi := istanzaGoManuale(t)
		if err := os.Mkdir(filepath.Join(n.dir, cartellaGoBackup), 0o700); err != nil {
			t.Fatal(err)
		}
		_, err := preparaGoManuale(n)
		if err == nil {
			t.Fatal("copia sopra una cartella che c'è accettata")
		}
		if strings.Join(*comandi, "|") != "pause grgo-t9-go|unpause grgo-t9-go" {
			t.Errorf("comandi %v (%v)", *comandi, err)
		}
	})
	t.Run("senza gestrip in runtime.json", func(t *testing.T) {
		n, _ := istanzaGoManuale(t)
		if err := os.WriteFile(filepath.Join(n.dir, "runtime.json"), []byte(`{"sintetica":true}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := preparaGoManuale(n); err == nil || !strings.Contains(err.Error(), "gestrip") {
			t.Errorf("errore %v", err)
		}
	})
}
