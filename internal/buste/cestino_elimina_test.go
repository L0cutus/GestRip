package buste

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// L'eliminazione definitiva dal cestino, il motore (slice 139, Trash.purge/4 dello standalone): la finestra, la prova
// del backup sul registro e su un archivio inventati (come la 122), il ricontrollo nella transazione, ogni tabella figlia,
// il cliente orfano, le righe di emergenza staccate, la coda dei media, l'audit, tutto o niente.
//
// Il registro dei backup guarda l'orologio del sistema (adessoRegistro della 122), le buste quello finto del negozio:
// tutti gli istanti dei test sono nel passato vero (marzo e aprile 2026).

// I tempi dei test: la busta va nel cestino il 10/03/2026 alle 10:00 di Roma; la finestra di base (30 giorni) scade il
// 09/04/2026 (giorni di calendario del negozio).
var (
	cestinataIl = time.Date(2026, 3, 10, 9, 0, 0, 0, time.UTC)
	scadutaIl   = time.Date(2026, 4, 9, 8, 0, 0, 0, time.UTC)
)

// provaElimina è un database con l'archivio dei media, la pulizia e una cartella «chiavetta» per gli archivi finti.
type provaElimina struct {
	b         *Buste
	d         *db.DB
	o         *clock.Finto
	a         *media.Archivio
	p         *media.Pulizia
	media     string
	chiavetta string
}

func provaEliminazione(t *testing.T) *provaElimina {
	t.Helper()
	b, d, o := prova(t)
	pe := &provaElimina{b: b, d: d, o: o, media: media.CartellaDi(d.Percorso()), chiavetta: filepath.Join(t.TempDir(), "chiavetta")}
	for _, c := range []string{pe.media, pe.chiavetta} {
		if err := os.MkdirAll(c, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	pe.a = media.Nuovo(pe.media)
	pe.p = media.NuovaPulizia(d, pe.a, nil)
	b.ConFoto(pe.a, nelProcesso{}).ConPulizia(pe.p)
	return pe
}

// nelCestino crea una busta (con un cliente suo se telefono è nuovo) e la mette nel cestino all'istante quando.
func (pe *provaElimina) nelCestino(t *testing.T, nome, telefono string, quando time.Time) int64 {
	t.Helper()
	pe.o.Imposta(quando.Add(-time.Hour))
	id := crea(t, pe.b, con(modulo(), func(a *Accettazione) {
		a.NomeCliente, a.TelefonoCliente, a.CodiceQR = nome, telefono, "QR-"+strings.ReplaceAll(telefono, " ", "")
		a.DataAccettazione = quando.Format("2006-01-02")
	})).ID
	pe.o.Imposta(quando)
	if _, err := pe.b.SpostaNelCestino(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	return id
}

// backup scrive un archivio finto sulla «chiavetta» e la sua riga 'ok' nel registro, catturata all'istante catturato.
func (pe *provaElimina) backup(t *testing.T, nome string, catturato time.Time) string {
	t.Helper()
	p := filepath.Join(pe.chiavetta, nome)
	contenuto := []byte("archivio cifrato inventato " + nome)
	if err := os.WriteFile(p, contenuto, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(contenuto)
	if err := db.RegistraVerificaBackup(ctx, pe.d, db.VerificaBackup{
		Riuscita: true, Destinazione: db.DestinazioneChiavetta, Archivio: p, SHA256: hex.EncodeToString(h[:]),
		Byte: int64(len(contenuto)), CatturatoIl: catturato, VerificatoIl: catturato.Add(time.Minute),
		Conteggi: map[string]int64{"buste": 1},
	}); err != nil {
		t.Fatal(err)
	}
	return p
}

// elimina è EliminaDefinitivamente confermata della busta id, all'istante adesso del negozio.
func (pe *provaElimina) elimina(id int64, adesso time.Time) (Eliminazione, error) {
	pe.o.Imposta(adesso)
	return pe.b.EliminaDefinitivamente(ctx, FamigliaBuste, id, chi, true)
}

// colonneBusta sono le colonne dello schema vero (le migrazioni) che hanno una chiave esterna verso buste.
func colonneBusta(t *testing.T, d *db.DB) []figliaBusta {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT m.name, f."from" FROM sqlite_schema m, pragma_foreign_key_list(m.name) f
		WHERE m.type = 'table' AND f."table" = 'buste' ORDER BY m.name, f."from"`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var v []figliaBusta
	for rr.Next() {
		var f figliaBusta
		if err := rr.Scan(&f.tabella, &f.colonna); err != nil {
			t.Fatal(err)
		}
		v = append(v, f)
	}
	if err := rr.Err(); err != nil {
		t.Fatal(err)
	}
	return v
}

// righeFiglie conta, per ogni colonna dello schema che nomina una busta, le righe della busta id.
func righeFiglie(t *testing.T, d *db.DB, id int64) map[string]int {
	t.Helper()
	m := map[string]int{}
	for _, f := range colonneBusta(t, d) {
		m[f.tabella+"."+f.colonna] = conta(t, d, "SELECT count(*) FROM "+f.tabella+" WHERE "+f.colonna+" = ?", id)
	}
	return m
}

// semina scrive una riga (o due) in ogni tabella figlia per la busta id, dopo il cestinamento (il trigger della 0014
// toglie i gettoni Telegram al cestino), e dà le chiavi dei media che la busta usa: due foto, la firma attuale e una
// vecchia firma azzerata. condivisa è una chiave che anche un'altra busta usa (nessuna se vuota).
func (pe *provaElimina) semina(t *testing.T, id int64, segno, condivisa string) []string {
	t.Helper()
	ts := "2026-03-01T09:00:00.000000Z"
	salva := func(s string) string {
		k, err := pe.a.Salva([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	foto1, firma, firmaVecchia := salva("foto 1 "+segno), salva("firma "+segno), salva("firma vecchia "+segno)
	foto2 := condivisa
	if foto2 == "" {
		foto2 = salva("foto 2 " + segno)
	}
	for i, k := range []string{foto1, foto2} {
		sha, _ := hex.DecodeString(k)
		esegui(t, pe.d, `INSERT INTO foto_buste (busta_id, posizione, chiave, nome_file, byte, sha256, visibile_cliente,
			visibile_artigiano, visibile_oreficeria, creato_il, aggiornato_il) VALUES (?, ?, ?, 'f.png', 10, ?, 1, 0, 0, ?, ?)`,
			id, i+1, k, sha, ts, ts)
	}
	esegui(t, pe.d, `UPDATE buste SET firma_chiave = ?, firma_il = ?, firma_ritirata_da = 'Cliente Prova', firma_byte = 10 WHERE id = ?`, firma, ts, id)
	// La firma attuale senza il suo evento (una busta importata può averla così): la coda deve prenderla da buste.
	esegui(t, pe.d, `INSERT INTO eventi_firma_consegna (busta_id, evento, chiave, avvenuto_il, creato_il, aggiornato_il) VALUES
		(?1, 'captured', ?2, ?3, ?3, ?3), (?1, 'reset', ?2, ?3, ?3, ?3)`, id, firmaVecchia, ts)
	esegui(t, pe.d, `INSERT INTO invii_foto (busta_id, identificativo, foto_id, creato_il)
		VALUES (?, ?, (SELECT min(id) FROM foto_buste WHERE busta_id = ?), ?)`, id, fmt.Sprintf("invio%017d", id), id, ts)
	esegui(t, pe.d, `INSERT INTO giri_artigiani (busta_id, consegna_artigiano_id, uscita_il) VALUES (?, NULL, ?)`, id, ts)
	esegui(t, pe.d, `INSERT INTO messaggi_in_uscita (busta_id, canale, destinatario, indirizzo, testo, prossimo_tentativo_il, accodato_il)
		VALUES (?, 'email', 'customer', 'cliente@esempio.test', 'Ciao Cliente Prova, la tua busta è pronta', ?, ?)`, id, ts, ts)
	esegui(t, pe.d, `INSERT INTO eventi_avviso_pronta (busta_id, evento, canale, messaggio_in_uscita_id, avvenuto_il, creato_il, aggiornato_il)
		VALUES (?, 'notified', 'email', (SELECT max(id) FROM messaggi_in_uscita WHERE busta_id = ?), ?, ?, ?)`, id, id, ts, ts, ts)
	esegui(t, pe.d, `INSERT INTO messaggi_buste (busta_id, autore, canale, testo, inviato_il, creato_il, aggiornato_il)
		VALUES (?, 'customer', 'telegram', 'Quando è pronta?', ?, ?, ?)`, id, ts, ts, ts)
	esegui(t, pe.d, `INSERT INTO solleciti_artigiani (busta_id, artigiano_id, giorni_fuori, creato_il) VALUES (?, 1, 12, ?)`, id, ts)
	esegui(t, pe.d, `INSERT INTO eventi_preventivo (busta_id, evento, parte, avvenuto_il, creato_il, aggiornato_il)
		VALUES (?, 'approved', 'customer', ?, ?, ?)`, id, ts, ts, ts)
	esegui(t, pe.d, `INSERT INTO iscrizioni_telegram (busta_id, chat_id, collegata_il, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?)`, id, 9000+id, ts, ts, ts)
	esegui(t, pe.d, `INSERT INTO token_telegram (busta_id, hash_token, scade_il, creato_il) VALUES (?, randomblob(32), ?, ?)`, id, ts, ts)
	esegui(t, pe.d, `INSERT OR REPLACE INTO versioni_stato_buste (busta_id, versione) VALUES (?, 3)`, id)
	esegui(t, pe.d, `INSERT INTO dettati_addestramento (busta_id, testo, proposta, creato_il) VALUES (?, 'anello da stringere', '{}', ?)`, id, ts)
	esegui(t, pe.d, `INSERT OR IGNORE INTO eventi_emergenza (id, iniziato_il, motivo, creato_il, aggiornato_il) VALUES (1, ?, 'prova', ?, ?)`, ts, ts, ts)
	esegui(t, pe.d, `INSERT INTO righe_emergenza (evento_emergenza_id, anno_documento, numero, descrizione, lordo_centesimi, aliquota_iva,
		imponibile_centesimi, iva_centesimi, pagamento, nome_cliente, busta_id, creato_il)
		VALUES (1, 2026, (SELECT count(*) + 1 FROM righe_emergenza), 'Riparazione anello', 12200, 22, 10000, 2200, 'contanti', 'Cliente Prova', ?, ?)`, id, ts)
	v := []string{foto1, foto2, firma, firmaVecchia}
	sort.Strings(v)
	return v
}

// stato è tutto quello che un'eliminazione rifiutata non deve toccare.
type statoElimina struct {
	Buste, Clienti, Audit, Coda, Emergenze int
	Figlie                                 map[string]int
	File                                   []string
}

func (pe *provaElimina) stato(t *testing.T, id int64) statoElimina {
	t.Helper()
	s := statoElimina{
		Buste:     conta(t, pe.d, `SELECT count(*) FROM buste`),
		Clienti:   conta(t, pe.d, `SELECT count(*) FROM clienti`),
		Audit:     conta(t, pe.d, `SELECT count(*) FROM eventi_audit`),
		Coda:      conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`),
		Emergenze: conta(t, pe.d, `SELECT count(*) FROM righe_emergenza WHERE busta_id IS NULL`),
		Figlie:    righeFiglie(t, pe.d, id),
	}
	ee, err := os.ReadDir(pe.media)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ee {
		s.File = append(s.File, e.Name())
	}
	return s
}

func (pe *provaElimina) uguale(t *testing.T, cosa string, prima statoElimina, id int64) {
	t.Helper()
	if dopo := pe.stato(t, id); !reflect.DeepEqual(prima, dopo) {
		t.Errorf("%s: il database o l'archivio sono cambiati\nprima %+v\ndopo  %+v", cosa, prima, dopo)
	}
}

// Voce RIP-S-53 e OPS-17, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// L'eliminazione riuscita (D-121): ogni colonna dello schema che nomina la busta non ha più righe della busta (lette
// dallo schema vero, e tutte seminate prima), le righe di emergenza restano staccate con i dati fiscali, il cliente
// senza altre buste se ne va, le chiavi dei media in coda, una riga repair.purged dell'autore con la data del cestino,
// la finestra, l'impronta e l'ora di cattura del backup usato; la coda si svuota subito (la chiave che un'altra busta
// usa resta); l'altra busta e il suo cliente non si toccano.
func TestEliminaDefinitivamente(t *testing.T) {
	pe := provaEliminazione(t)
	altra := pe.nelCestino(t, "Cliente Altro", "333 000 0099", cestinataIl.Add(-48*time.Hour))
	chiaviAltra := pe.semina(t, altra, "altra", "")
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
	chiavi := pe.semina(t, id, "busta", chiaviAltra[0])
	for k, n := range righeFiglie(t, pe.d, id) {
		if n == 0 {
			t.Fatalf("%s non seminata: una tabella nuova che nomina le buste va seminata qui (e in figlieBusta)", k)
		}
	}
	cliente := valore(t, pe.d, `SELECT cliente_id FROM buste WHERE id = ?`, id)
	catturato := cestinataIl.Add(time.Hour)
	archivio := pe.backup(t, "backup-dopo.tar.age", catturato)
	sha := sha256.Sum256([]byte("archivio cifrato inventato backup-dopo.tar.age"))
	e, err := pe.elimina(id, scadutaIl)
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != id || e.MediaInCoda != 4 || !e.ClienteEliminato || e.Svuotamento != nil {
		t.Errorf("esito %+v", e)
	}
	for k, n := range righeFiglie(t, pe.d, id) {
		if n != 0 {
			t.Errorf("%s: %d righe della busta eliminata", k, n)
		}
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM buste WHERE id = ?`, id); got != 0 {
		t.Error("la busta c'è ancora")
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM messaggi_in_uscita WHERE testo LIKE '%Cliente Prova%' AND busta_id IS NULL`); got != 0 {
		t.Error("il messaggio in uscita è rimasto senza busta (D-121)")
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM righe_emergenza WHERE busta_id IS NULL AND nome_cliente = 'Cliente Prova'
		AND lordo_centesimi = 12200 AND descrizione = 'Riparazione anello' AND numero = 2`); got != 1 {
		t.Errorf("riga di emergenza staccata: %d", got)
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM clienti WHERE id = ?`, cliente); got != 0 {
		t.Error("il cliente senza altre buste è rimasto")
	}
	var dati string
	if err := pe.d.Lettura.QueryRow(`SELECT dati FROM eventi_audit WHERE azione = 'repair.purged' AND attore = ? AND risorsa = 'repair'
		AND id_risorsa = ? AND esito = 'ok' AND ip = ?`, chi.Attore, itoa(id), chi.IP).Scan(&dati); err != nil {
		t.Fatalf("repair.purged: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(dati), &m); err != nil {
		t.Fatal(err)
	}
	atteso := map[string]any{
		"deleted_at": cestinataIl.Format(db.FormatoIstante), "retention_days": float64(30),
		"backup_sha256": hex.EncodeToString(sha[:]), "backup_captured_at": catturato.Format(db.FormatoIstante),
		"media_objects_queued": float64(4),
	}
	if !reflect.DeepEqual(m, atteso) {
		t.Errorf("dati di repair.purged %v, attesi %v", m, atteso)
	}
	// La coda svuotata subito, con i lucchetti ancora presi: via i file che nessuno usa, la foto condivisa resta.
	if got := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); got != 0 {
		t.Errorf("coda: %d chiavi", got)
	}
	for _, k := range chiavi {
		_, err := os.Stat(filepath.Join(pe.media, k))
		if usata := slices.Contains(chiaviAltra, k); usata != (err == nil) {
			t.Errorf("file %s: presente %t, usato dall'altra %t", k, err == nil, usata)
		}
	}
	// L'altra busta, il suo cliente, i suoi figli e l'archivio del backup restano.
	for k, n := range righeFiglie(t, pe.d, altra) {
		if n == 0 {
			t.Errorf("%s dell'altra busta: toccata", k)
		}
	}
	if _, err := os.Stat(archivio); err != nil {
		t.Error("l'archivio del backup è sparito")
	}
	// Una seconda volta: niente da eliminare.
	if _, err := pe.elimina(id, scadutaIl); !errors.Is(err, ErrNienteDaEliminare) {
		t.Errorf("seconda volta: %v", err)
	}
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// Il cliente con un'altra busta resta, anche se l'altra è nel cestino (si può ripristinare e vuole il suo cliente);
// con l'opposizione alla raccolta dei dettati, che va via con il cliente solo quando il cliente va via.
func TestEliminaDefinitivamenteClienteConAltreBuste(t *testing.T) {
	for _, altraNelCestino := range []bool{false, true} {
		t.Run(fmt.Sprint("altra nel cestino ", altraNelCestino), func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
			pe.o.Imposta(cestinataIl.Add(time.Minute))
			altra := crea(t, pe.b, con(modulo(), func(a *Accettazione) { a.DataAccettazione = "2026-03-10"; a.CodiceQR = "QR-SECONDA" })).ID
			if altraNelCestino {
				if _, err := pe.b.SpostaNelCestino(ctx, altra, chi); err != nil {
					t.Fatal(err)
				}
			}
			cliente := valore(t, pe.d, `SELECT cliente_id FROM buste WHERE id = ?`, id)
			if valore(t, pe.d, `SELECT cliente_id FROM buste WHERE id = ?`, altra) != cliente {
				t.Fatal("le due buste non sono dello stesso cliente")
			}
			esegui(t, pe.d, `INSERT INTO dettati_esclusioni (cliente_id, creato_il) VALUES (?, '2026-03-01T09:00:00.000000Z')`, cliente)
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			e, err := pe.elimina(id, scadutaIl)
			if err != nil || e.ClienteEliminato {
				t.Fatalf("%+v %v", e, err)
			}
			if conta(t, pe.d, `SELECT count(*) FROM clienti WHERE id = ?`, cliente) != 1 ||
				conta(t, pe.d, `SELECT count(*) FROM dettati_esclusioni WHERE cliente_id = ?`, cliente) != 1 {
				t.Error("il cliente con un'altra busta (o la sua opposizione) è andato via")
			}
		})
	}
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// La finestra in giorni di calendario del negozio (eligible?/3): un giorno prima no, il giorno giusto sì, ai bordi del
// fuso di Roma (mezzanotte del negozio con l'ora legale di mezzo), la finestra cambiata (1 giorno, 365, valore rovinato
// = 30), un cestinamento nel futuro mai. Un rifiuto non tocca niente; la finestra si guarda prima del backup.
func TestEliminaDefinitivamenteFinestra(t *testing.T) {
	// Il 09/03/2026 alle 23:30 UTC a Roma è già il 10/03 (00:30, ora solare); il 30° giorno, l'08/04 alle 22:30 UTC, a
	// Roma è il 09/04 alle 00:30 (ora legale dal 29/03), un'ora prima è ancora l'08/04 (23:30).
	dopoMezzanotte := time.Date(2026, 3, 9, 23, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		nome              string
		cestinata, adesso time.Time
		finestra          string // "" = di base
		scaduta           bool
	}{
		{"un giorno prima", cestinataIl, scadutaIl.Add(-24 * time.Hour), "", false},
		{"il giorno stesso", cestinataIl, cestinataIl.Add(time.Hour), "", false},
		{"appena scaduta", cestinataIl, scadutaIl, "", true},
		{"un anno dopo", cestinataIl, scadutaIl.AddDate(0, 0, 335), "", true},
		{"mezzanotte di Roma, scaduta", dopoMezzanotte, time.Date(2026, 4, 8, 22, 30, 0, 0, time.UTC), "", true},
		{"mezzanotte di Roma, un minuto prima", dopoMezzanotte, time.Date(2026, 4, 8, 21, 59, 0, 0, time.UTC), "", false},
		{"cestinata prima della mezzanotte di Roma", time.Date(2026, 3, 9, 22, 59, 0, 0, time.UTC), time.Date(2026, 4, 7, 22, 30, 0, 0, time.UTC), "", true},
		{"finestra di un giorno, il giorno dopo", cestinataIl, cestinataIl.Add(24 * time.Hour), "1", true},
		{"finestra di un giorno, la sera stessa", cestinataIl, cestinataIl.Add(12 * time.Hour), "1", false},
		{"finestra di 365", cestinataIl, scadutaIl, "365", false},
		{"finestra rovinata vale 30", cestinataIl, scadutaIl, "trenta", true},
		{"cestinata nel futuro", cestinataIl, cestinataIl.Add(-48 * time.Hour), "1", false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", c.cestinata)
			if c.finestra != "" {
				esegui(t, pe.d, `INSERT OR REPLACE INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, '2026-03-01T09:00:00.000000Z')`, ChiaveGiorniCestino, c.finestra)
			}
			// Il backup solo dove la finestra è scaduta: così un rifiuto della finestra si vede prima di quello del backup
			// (la finestra si guarda fuori, prima di rileggere l'archivio).
			if c.scaduta {
				pe.backup(t, "b.tar.age", c.cestinata.Add(time.Minute))
			}
			prima := pe.stato(t, id)
			_, err := pe.elimina(id, c.adesso)
			if c.scaduta {
				if err != nil {
					t.Fatalf("scaduta: %v", err)
				}
				return
			}
			if !errors.Is(err, ErrFinestraNonScaduta) || MessaggioEliminazione(err) != MsgFinestraNonScaduta {
				t.Fatalf("errore %v (%q)", err, MessaggioEliminazione(err))
			}
			pe.uguale(t, "finestra non scaduta", prima, id)
		})
	}
}

// Voce RIP-S-53 e OPS-17, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// La prova del backup (D-11, come la 122): nessun backup, solo verifiche fallite o fuori dalla chiavetta, l'ultimo
// prima del cestinamento o nello stesso istante (anche con uno buono più vecchio), dopo ma con l'archivio sparito, con
// un altro SHA-256, con un altro tipo di file, il registro illeggibile, l'orologio che non torna, la copia isolata dopo
// un ripristino. Ogni caso ha il suo errore e il messaggio dello standalone, e niente si tocca.
func TestEliminaDefinitivamenteProvaDelBackup(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
		atteso  error
		causa   error
		msg     string
	}{
		{"nessun backup", func(*testing.T, *provaElimina) {}, ErrSenzaBackupVerificato, nil, MsgServeBackupVerificato},
		{"solo fallite, cartella e sftp", func(t *testing.T, pe *provaElimina) {
			dopo := cestinataIl.Add(time.Hour)
			for _, v := range []db.VerificaBackup{
				{Riuscita: false, Errore: "verifica non passata", Destinazione: db.DestinazioneChiavetta},
				{Riuscita: true, Destinazione: db.DestinazioneCartella},
				{Riuscita: true, Destinazione: db.DestinazioneSFTP},
			} {
				v.Archivio, v.SHA256, v.Byte, v.CatturatoIl, v.VerificatoIl = filepath.Join(pe.chiavetta, "x.tar.age"), sha, 10, dopo, dopo
				v.Conteggi = map[string]int64{"buste": 1}
				if err := db.RegistraVerificaBackup(ctx, pe.d, v); err != nil {
					t.Fatal(err)
				}
			}
		}, ErrSenzaBackupVerificato, nil, MsgServeBackupVerificato},
		{"prima del cestinamento", func(t *testing.T, pe *provaElimina) {
			pe.backup(t, "prima.tar.age", cestinataIl.Add(-time.Hour))
		}, ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"nello stesso istante", func(t *testing.T, pe *provaElimina) {
			pe.backup(t, "stesso.tar.age", cestinataIl)
		}, ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"l'ultimo sulla chiavetta prima, uno della cartella dopo non conta", func(t *testing.T, pe *provaElimina) {
			pe.backup(t, "prima.tar.age", cestinataIl.Add(-time.Hour))
			pe.backup(t, "cartella.tar.age", cestinataIl.Add(time.Hour))
			esegui(t, pe.d, `UPDATE verifiche_backup SET destinazione = 'cartella' WHERE archivio LIKE '%cartella.tar.age'`)
		}, ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"archivio sparito", func(t *testing.T, pe *provaElimina) {
			if err := os.Remove(pe.backup(t, "via.tar.age", cestinataIl.Add(time.Hour))); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, nil, MsgBackupNonVerificabile},
		{"un byte diverso", func(t *testing.T, pe *provaElimina) {
			p := pe.backup(t, "cambiato.tar.age", cestinataIl.Add(time.Hour))
			b, _ := os.ReadFile(p)
			b[0] ^= 1
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrArchivioCambiato, MsgBackupNonVerificabile},
		{"un collegamento al posto dell'archivio", func(t *testing.T, pe *provaElimina) {
			p := pe.backup(t, "link.tar.age", cestinataIl.Add(time.Hour))
			copia := p + ".copia"
			b, _ := os.ReadFile(p)
			if err := os.WriteFile(copia, b, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(p); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(copia, p); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrArchivioCambiato, MsgBackupNonVerificabile},
		{"registro illeggibile", func(t *testing.T, pe *provaElimina) {
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			esegui(t, pe.d, `ALTER TABLE verifiche_backup RENAME TO verifiche_backup_via`)
		}, ErrBackupNonVerificabile, nil, MsgBackupNonVerificabile},
		{"una verifica nel futuro", func(t *testing.T, pe *provaElimina) {
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			esegui(t, pe.d, `UPDATE verifiche_backup SET verificato_il = '2999-01-01T00:00:00.000000Z'`)
		}, ErrBackupNonVerificabile, db.ErrOrologioBackup, MsgBackupNonVerificabile},
		{"copia isolata dopo un ripristino", func(t *testing.T, pe *provaElimina) {
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			if _, err := db.IsolaRipristino(ctx, pe.d, pe.o, db.Isolamento{Archivio: "b.tar.age", SHA256: sha,
				CatturatoIl: cestinataIl.Add(time.Hour).Format(db.FormatoIstante)}, nil, nil); err != nil {
				t.Fatal(err)
			}
		}, ErrSenzaBackupVerificato, nil, MsgServeBackupVerificato},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
			pe.semina(t, id, "busta", "")
			c.prepara(t, pe)
			prima := pe.stato(t, id)
			_, err := pe.elimina(id, scadutaIl)
			if !errors.Is(err, c.atteso) || (c.causa != nil && !errors.Is(err, c.causa)) {
				t.Fatalf("errore %v, atteso %v (%v)", err, c.atteso, c.causa)
			}
			if errors.Is(err, db.ErrProvaCambiata) {
				t.Errorf("rifiutata solo dentro la transazione, non dalla prova fuori: %v", err)
			}
			if got := MessaggioEliminazione(err); got != c.msg {
				t.Errorf("messaggio %q, atteso %q", got, c.msg)
			}
			pe.uguale(t, c.nome, prima, id)
		})
	}
}

// errSegnoImport è una causa che si riconosce dal testo: il segno dell'import illeggibile (db.IstanteImport non ha un
// errore suo), non un istante zero preso dalla guardia del registro.
var errSegnoImport = errors.New("segno dell'import")

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// Fra la prova del backup (fuori) e la transazione (dentro) tutto si ricontrolla (purge_transaction/6): la busta
// ripristinata, ripristinata e rimessa nel cestino (un'altra data), la finestra allungata, un backup nuovo che diventa
// l'ultimo, l'archivio tolto o sostituito da un file identico: niente si cancella, ognuno con il suo errore.
func TestEliminaDefinitivamenteCambiaNelFrattempo(t *testing.T) {
	for _, c := range []struct {
		nome    string
		intanto func(t *testing.T, pe *provaElimina, id int64, archivio string)
		atteso  error
		causa   error
	}{
		{"ripristinata", func(t *testing.T, pe *provaElimina, id int64, _ string) {
			if err := pe.b.RipristinaDalCestino(ctx, FamigliaBuste, id, chi); err != nil {
				t.Fatal(err)
			}
		}, ErrCambiataNelFrattempo, nil},
		{"ripristinata e ributtata", func(t *testing.T, pe *provaElimina, id int64, _ string) {
			if err := pe.b.RipristinaDalCestino(ctx, FamigliaBuste, id, chi); err != nil {
				t.Fatal(err)
			}
			pe.o.Imposta(scadutaIl.Add(time.Second))
			if _, err := pe.b.SpostaNelCestino(ctx, id, chi); err != nil {
				t.Fatal(err)
			}
			pe.o.Imposta(scadutaIl)
		}, ErrCambiataNelFrattempo, nil},
		{"cliente cambiato", func(t *testing.T, pe *provaElimina, id int64, _ string) {
			esegui(t, pe.d, `INSERT INTO clienti (nome, telefono, creato_il, aggiornato_il) VALUES ('Cliente Nuovo', '333 000 0077', ?1, ?1)`, "2026-03-01T09:00:00.000000Z")
			esegui(t, pe.d, `UPDATE buste SET cliente_id = (SELECT max(id) FROM clienti) WHERE id = ?`, id)
		}, ErrCambiataNelFrattempo, nil},
		{"finestra allungata", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			esegui(t, pe.d, `INSERT OR REPLACE INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, '60', '2026-03-01T09:00:00.000000Z')`, ChiaveGiorniCestino)
		}, ErrFinestraNonScaduta, nil},
		{"un backup nuovo", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			pe.backup(t, "nuovo.tar.age", cestinataIl.Add(2*time.Hour))
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"archivio tolto", func(t *testing.T, pe *provaElimina, _ int64, archivio string) {
			if err := os.Remove(archivio); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"archivio sostituito da uno identico", func(t *testing.T, pe *provaElimina, _ int64, archivio string) {
			b, _ := os.ReadFile(archivio)
			if err := os.Remove(archivio); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(archivio, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"riga del registro cambiata", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			esegui(t, pe.d, `UPDATE verifiche_backup SET sha256 = ?`, strings.Repeat("cd", 32))
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"orologio del registro andato avanti", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			esegui(t, pe.d, `UPDATE verifiche_backup SET verificato_il = '2999-01-01T00:00:00.000000Z'`)
		}, ErrBackupNonVerificabile, db.ErrOrologioBackup},
		{"import dopo il backup (D-128)", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			pe.segnoImport(t, cestinataIl.Add(2*time.Hour).Format(db.FormatoIstante))
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"import nel futuro (D-128)", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			pe.segnoImport(t, "2999-01-01T00:00:00.000000Z")
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"ora dell'import illeggibile (D-128)", func(t *testing.T, pe *provaElimina, _ int64, _ string) {
			pe.segnoImport(t, "2026-13-01T00:00:00.000000Z")
		}, ErrBackupNonVerificabile, errSegnoImport},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
			pe.semina(t, id, "busta", "")
			archivio := pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			var prima statoElimina
			pe.b.traProvaETransazione = func() {
				c.intanto(t, pe, id, archivio)
				prima = pe.stato(t, id)
			}
			_, err := pe.elimina(id, scadutaIl)
			causa := c.causa != nil && !errors.Is(err, c.causa)
			if c.causa == errSegnoImport {
				causa = err == nil || errors.Is(err, db.ErrOrologioBackup) || !strings.Contains(err.Error(), errSegnoImport.Error())
			}
			if !errors.Is(err, c.atteso) || causa {
				t.Fatalf("errore %v, atteso %v (%v)", err, c.atteso, c.causa)
			}
			pe.uguale(t, c.nome, prima, id)
			if got := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'`); got != 0 {
				t.Errorf("repair.purged: %d", got)
			}
		})
	}
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// Due eliminazioni insieme della stessa busta: una sola riesce, l'altra non trova più niente (o la busta cambiata),
// una sola riga repair.purged.
func TestEliminaDefinitivamenteDueInsieme(t *testing.T) {
	pe := provaEliminazione(t)
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
	pe.semina(t, id, "busta", "")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	pe.o.Imposta(scadutaIl)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	parti := make(chan struct{})
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-parti
			_, err := pe.b.EliminaDefinitivamente(context.Background(), FamigliaBuste, id, chi, true)
			mu.Lock()
			errs = append(errs, err)
			mu.Unlock()
		}()
	}
	close(parti)
	wg.Wait()
	riuscite := 0
	for _, err := range errs {
		switch {
		case err == nil:
			riuscite++
		case errors.Is(err, ErrNienteDaEliminare), errors.Is(err, ErrCambiataNelFrattempo):
		default:
			t.Errorf("errore inatteso: %v", err)
		}
	}
	if riuscite != 1 {
		t.Errorf("%d eliminazioni riuscite: %v", riuscite, errs)
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'`); got != 1 {
		t.Errorf("repair.purged: %d", got)
	}
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// Tutto o niente: un guasto a metà (un trigger che rifiuta la cancellazione del cliente, dopo le figlie e la busta),
// l'audit che non si scrive (attore vuoto), un errore prima del commit: niente cancellato, niente in coda, niente audit,
// i file al loro posto.
func TestEliminaDefinitivamenteTuttoONiente(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
	}{
		{"guasto a metà", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_139 BEFORE DELETE ON clienti BEGIN SELECT RAISE(ABORT, 'guasto-prova-139'); END`)
		}},
		{"guasto alla riga di emergenza", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_139 BEFORE UPDATE ON righe_emergenza BEGIN SELECT RAISE(ABORT, 'guasto-prova-139'); END`)
		}},
		{"audit guasto", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_139 BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.purged' BEGIN SELECT RAISE(ABORT, 'guasto-prova-139'); END`)
		}},
		{"prima del commit", func(t *testing.T, pe *provaElimina) {
			pe.b.primaDelCommit = func(*sql.Tx) error { return errors.New("guasto-prova-139") }
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
			pe.semina(t, id, "busta", "")
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			c.prepara(t, pe)
			prima := pe.stato(t, id)
			if _, err := pe.elimina(id, scadutaIl); err == nil || !strings.Contains(err.Error(), "guasto-prova-139") {
				t.Fatalf("errore %v", err)
			}
			pe.uguale(t, c.nome, prima, id)
		})
	}
	// Un contesto senza attore: l'audit non si scrive, niente si cancella.
	pe := provaEliminazione(t)
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
	pe.semina(t, id, "busta", "")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	prima := pe.stato(t, id)
	pe.o.Imposta(scadutaIl)
	senzaAttore := chi
	senzaAttore.Attore = ""
	if _, err := pe.b.EliminaDefinitivamente(ctx, FamigliaBuste, id, senzaAttore, true); err == nil {
		t.Fatal("eliminata senza attore")
	}
	pe.uguale(t, "senza attore", prima, id)
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// I rifiuti prima di tutto: senza conferma, una famiglia che non c'è (le vendite arrivano con la T4.12), un id non
// positivo o che non c'è, una busta fuori dal cestino, le buste senza la pulizia dei media o con la pulizia di un altro
// archivio. Niente si tocca e nessuno ha un messaggio della pagina.
func TestEliminaDefinitivamenteRifiuti(t *testing.T) {
	pe := provaEliminazione(t)
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
	pe.o.Imposta(cestinataIl)
	viva := crea(t, pe.b, con(modulo(), func(a *Accettazione) { a.CodiceQR = "QR-VIVA" })).ID
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	pe.o.Imposta(scadutaIl)
	prima := pe.stato(t, id)
	for _, c := range []struct {
		nome     string
		famiglia FamigliaCestino
		id       int64
		conferma bool
		atteso   error
	}{
		{"senza conferma", FamigliaBuste, id, false, ErrConfermaEliminazione},
		{"vendita", "sale", id, true, ErrNienteDaEliminare},
		{"famiglia vuota", "", id, true, ErrNienteDaEliminare},
		{"id zero", FamigliaBuste, 0, true, ErrNienteDaEliminare},
		{"id negativo", FamigliaBuste, -1, true, ErrNienteDaEliminare},
		{"id che non c'è", FamigliaBuste, viva + 100, true, ErrNienteDaEliminare},
		{"fuori dal cestino", FamigliaBuste, viva, true, ErrNienteDaEliminare},
	} {
		if _, err := pe.b.EliminaDefinitivamente(ctx, c.famiglia, c.id, chi, c.conferma); !errors.Is(err, c.atteso) || MessaggioEliminazione(err) != "" {
			t.Errorf("%s: %v, atteso %v", c.nome, err, c.atteso)
		}
	}
	pe.b.ConPulizia(nil)
	if _, err := pe.b.EliminaDefinitivamente(ctx, FamigliaBuste, id, chi, true); !errors.Is(err, ErrSenzaCodaMedia) {
		t.Errorf("senza pulizia: %v", err)
	}
	pe.b.ConPulizia(media.NuovaPulizia(pe.d, media.Nuovo(pe.media), nil))
	if _, err := pe.b.EliminaDefinitivamente(ctx, FamigliaBuste, id, chi, true); !errors.Is(err, ErrSenzaCodaMedia) {
		t.Errorf("pulizia di un altro archivio: %v", err)
	}
	pe.uguale(t, "rifiuti", prima, id)
}

// segnoImport scrive il segno dell'import dallo standalone con l'ora il (com'è scritta nel database).
func (pe *provaElimina) segnoImport(t *testing.T, il string) {
	t.Helper()
	esegui(t, pe.d, `INSERT OR REPLACE INTO import_standalone (id, modalita, sha256_sorgente, byte_sorgente, importato_il)
		VALUES (1, 'sintetico', zeroblob(32), 4096, ?)`, il)
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// D-128: dopo un import il backup che sblocca va catturato strettamente dopo il cestinamento **e** dopo l'import (D-55;
// una busta importata dal cestino dello standalone ha la data del cestino prima dell'import). Un backup fra i due è
// «precede»; un segno dell'import illeggibile o nel futuro è «non verificabile»; senza import conta solo il cestinamento.
// Quando passa, il backup dopo l'import sblocca anche la coda dei media: i file se ne vanno subito.
func TestEliminaDefinitivamenteBackupDopoImport(t *testing.T) {
	istante := func(d time.Duration) string { return cestinataIl.Add(d).Format(db.FormatoIstante) }
	for _, c := range []struct {
		nome    string
		importo string // "" = mai importato
		backup  time.Duration
		rovina  string // SQL dopo il segno: un registro dell'import che non si legge
		atteso  error
		causa   error
		msg     string
	}{
		{"mai importato", "", time.Hour, "", nil, nil, ""},
		{"import prima del cestinamento, backup dopo il cestinamento", istante(-24 * time.Hour), time.Hour, "", nil, nil, ""},
		{"backup dopo il cestinamento e dopo l'import", istante(2 * time.Hour), 3 * time.Hour, "", nil, nil, ""},
		{"backup dopo il cestinamento ma prima dell'import", istante(2 * time.Hour), time.Hour, "", ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"backup nello stesso istante dell'import", istante(2 * time.Hour), 2 * time.Hour, "", ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"import un attimo dopo il backup", istante(time.Hour + time.Microsecond), time.Hour, "", ErrBackupPrecedente, nil, MsgBackupPrecedente},
		// Revisione D-128, R3: frazioni di secondo. Il primo è il caso chiesto (con l'import troncato al secondo resta
		// «precede» per lo stesso istante); il secondo prende il troncamento (backup fra il secondo intero e l'import).
		{"import a +1h+500ms, backup a +1h", istante(time.Hour + 500*time.Millisecond), time.Hour, "", ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"import a +1h+500ms, backup a +1h+250ms", istante(time.Hour + 500*time.Millisecond), time.Hour + 250*time.Millisecond, "", ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"backup prima di tutti e due", istante(-24 * time.Hour), -time.Hour, "", ErrBackupPrecedente, nil, MsgBackupPrecedente},
		{"ora dell'import illeggibile", "2026-13-01T00:00:00.000000Z", time.Hour, "", ErrBackupNonVerificabile, nil, MsgBackupNonVerificabile},
		{"segno dell'import che non si legge", istante(-24 * time.Hour), time.Hour, `ALTER TABLE import_standalone RENAME TO import_standalone_via`, ErrBackupNonVerificabile, nil, MsgBackupNonVerificabile},
		{"ora dell'import nel futuro", "2999-01-01T00:00:00.000000Z", time.Hour, "", ErrBackupNonVerificabile, db.ErrOrologioBackup, MsgBackupNonVerificabile},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", cestinataIl)
			chiavi := pe.semina(t, id, "busta", "")
			pe.backup(t, "b.tar.age", cestinataIl.Add(c.backup))
			if c.importo != "" {
				pe.segnoImport(t, c.importo)
			}
			if c.rovina != "" {
				esegui(t, pe.d, c.rovina)
			}
			prima := pe.stato(t, id)
			e, err := pe.elimina(id, scadutaIl)
			if c.atteso == nil {
				if err != nil || e.ID != id || e.Svuotamento != nil {
					t.Fatalf("%+v %v", e, err)
				}
				if got := conta(t, pe.d, `SELECT count(*) FROM buste WHERE id = ?`, id); got != 0 {
					t.Errorf("busta ancora lì: %d", got)
				}
				if got := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); got != 0 {
					t.Errorf("coda %d dopo il backup dopo l'import", got)
				}
				for _, k := range chiavi {
					if _, err := os.Stat(filepath.Join(pe.media, k)); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("file %s ancora lì: %v", k, err)
					}
				}
				return
			}
			if !errors.Is(err, c.atteso) || (c.causa != nil && !errors.Is(err, c.causa)) {
				t.Fatalf("errore %v, atteso %v (%v)", err, c.atteso, c.causa)
			}
			if errors.Is(err, db.ErrProvaCambiata) {
				t.Errorf("rifiutata solo dentro la transazione, non dalla prova fuori: %v", err)
			}
			// Rifiutata per il segno dell'import, non per un istante zero (la guardia del registro) che lo coprirebbe.
			if c.importo == "2026-13-01T00:00:00.000000Z" && (errors.Is(err, db.ErrOrologioBackup) || !strings.Contains(err.Error(), "segno dell'import")) {
				t.Errorf("rifiutata per un'altra causa: %v", err)
			}
			if got := MessaggioEliminazione(err); got != c.msg {
				t.Errorf("messaggio %q, atteso %q", got, c.msg)
			}
			pe.uguale(t, c.nome, prima, id)
		})
	}
}

// I messaggi della pagina (la 140): i quattro rifiuti dello standalone, anche con la causa unita; gli altri niente.
func TestMessaggioEliminazione(t *testing.T) {
	for err, atteso := range map[error]string{
		ErrFinestraNonScaduta:    MsgFinestraNonScaduta,
		ErrSenzaBackupVerificato: MsgServeBackupVerificato,
		ErrBackupPrecedente:      MsgBackupPrecedente,
		ErrBackupNonVerificabile: MsgBackupNonVerificabile,
		errors.Join(ErrBackupNonVerificabile, db.ErrArchivioCambiato): MsgBackupNonVerificabile,
		ErrCambiataNelFrattempo: "",
		ErrNienteDaEliminare:    "",
		ErrConfermaEliminazione: "",
		ErrSenzaCodaMedia:       "",
		errors.New("altro"):     "",
	} {
		if got := MessaggioEliminazione(err); got != atteso {
			t.Errorf("%v: %q, atteso %q", err, got, atteso)
		}
	}
}

// Il valore zero dell'esito della prova non sblocca (revisione, BASSA 1): un «return …, 0, nil» dimenticato nel registro
// è un rifiuto, non un sì; così anche ogni esito che il motore non conosce.
func TestEliminaDefinitivamenteProvaValoreZero(t *testing.T) {
	var zero db.EsitoProva
	if zero == db.ProvaValida || zero != db.ProvaInvalida {
		t.Fatalf("il valore zero di EsitoProva è %d, ProvaValida %d", zero, db.ProvaValida)
	}
	for _, e := range []db.EsitoProva{zero, db.ProvaInvalida, db.EsitoProva(99)} {
		if err := rifiutoProva(e, nil); !errors.Is(err, ErrBackupNonVerificabile) {
			t.Errorf("esito %d: %v", e, err)
		}
	}
	if err := rifiutoProva(db.ProvaValida, nil); err != nil {
		t.Errorf("valida: %v", err)
	}
}

// escluseDaFiglie sono le colonne dello schema che per il nome sembrano un riferimento a una busta e non lo sono, o che
// nominano una busta senza chiave esterna e restano apposta, con il perché.
var escluseDaFiglie = map[string]string{
	"foto_buste.foto_busta":                     "un segno 0/1 (la foto della busta), non un riferimento",
	"buste.numero_import":                       "il numero di prima della D-77 della busta stessa (134)",
	"eventi_audit.id_risorsa":                   "l'audit resta (D-14), anche repair.purged; nomina la busta come risorsa, come nello standalone",
	"corrispondenze_import_flask.id_standalone": "la provenienza dell'import Flask (solo id, nessun dato del cliente): resta come nello standalone; gli id delle buste sono AUTOINCREMENT, mai riusati",
	"corrispondenze_import_flask.id_flask":      "l'id nella vecchia app Flask, non una busta del Go",
	"vendite.id_flask":                          "l'id della vendita nella vecchia app Flask",
	"giri_artigiani.consegna_artigiano_id":      "una consegna all'artigiano, non una busta (senza chiave esterna dalla 0019); la busta del giro è busta_id",
	"iscrizioni_telegram.chat_id":               "la chat Telegram del cliente, non una busta",
}

// reRiferimentoBusta sono i nomi di colonna che fanno pensare a una busta; reIdSenzaChiave quelli di un id di un'altra
// riga («…_id», «id_…»): uno così **senza chiave esterna** potrebbe nominare una busta senza che lo schema lo dica.
var (
	reRiferimentoBusta = regexp.MustCompile(`(?i)bust|repair|ripar|scheda`)
	reIdSenzaChiave    = regexp.MustCompile(`(?i)(_id$|^id_)`)
)

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// D-121: figlieBusta copre lo schema vero (le migrazioni). Fallisce per ogni chiave esterna verso buste che non è in
// figlieBusta; per ogni colonna con un nome da busta («bust», «repair», «ripar», «scheda») che non è né lì né in
// escluseDaFiglie con il perché; per ogni colonna «…_id» o «id_…» **senza chiave esterna** (un id di un'altra riga che
// lo schema non lega) che non è fra le escluse; per una voce che lo schema non ha più. Resta scoperto, e lo deve dire chi
// scrive la tabella: un riferimento a una busta in una colonna con un altro nome e senza chiave esterna (per esempio il
// numero della busta in un testo, «riferimento»), o dentro un JSON (i dati dell'audit, che restano apposta). Le righe di emergenza si staccano (dati fiscali), tutte le altre si cancellano.
func TestFiglieBustaCopronoLoSchema(t *testing.T) {
	pe := provaEliminazione(t)
	nellElenco := map[string]figliaBusta{}
	for _, f := range figlieBusta {
		k := f.tabella + "." + f.colonna
		if _, doppia := nellElenco[k]; doppia {
			t.Errorf("%s due volte in figlieBusta", k)
		}
		nellElenco[k] = f
	}
	conChiave := map[string]bool{}
	for _, f := range colonneBusta(t, pe.d) {
		k := f.tabella + "." + f.colonna
		conChiave[k] = true
		if _, ok := nellElenco[k]; !ok {
			t.Errorf("%s ha una chiave esterna verso buste e non è in figlieBusta: l'eliminazione definitiva deve dire cosa farne (D-121)", k)
		}
	}
	conChiaveEsterna := map[string]bool{}
	fk, err := pe.d.Lettura.Query(`SELECT m.name, f."from" FROM sqlite_schema m, pragma_foreign_key_list(m.name) f
		WHERE m.type = 'table'`)
	if err != nil {
		t.Fatal(err)
	}
	for fk.Next() {
		var tab, col string
		if err := fk.Scan(&tab, &col); err != nil {
			t.Fatal(err)
		}
		conChiaveEsterna[tab+"."+col] = true
	}
	_ = fk.Close()
	rr, err := pe.d.Lettura.Query(`SELECT m.name, c.name FROM sqlite_schema m, pragma_table_info(m.name) c
		WHERE m.type = 'table' ORDER BY m.name, c.cid`)
	if err != nil {
		t.Fatal(err)
	}
	colonne := map[string]bool{}
	for rr.Next() {
		var tab, col string
		if err := rr.Scan(&tab, &col); err != nil {
			t.Fatal(err)
		}
		k := tab + "." + col
		colonne[k] = true
		if tab == "buste" && col != "numero_import" {
			continue // le colonne della busta stessa
		}
		if !reRiferimentoBusta.MatchString(col) && !(reIdSenzaChiave.MatchString(col) && !conChiaveEsterna[k]) {
			continue
		}
		if _, ok := nellElenco[k]; !ok && escluseDaFiglie[k] == "" {
			t.Errorf("%s sembra nominare una busta: va in figlieBusta o in escluseDaFiglie con il perché", k)
		}
	}
	_ = rr.Close()
	for k := range nellElenco {
		if !conChiave[k] {
			t.Errorf("%s è in figlieBusta ma lo schema non ha una chiave esterna verso buste", k)
		}
	}
	for k := range escluseDaFiglie {
		if !colonne[k] {
			t.Errorf("%s è fra le escluse ma lo schema non l'ha", k)
		}
	}
	for k, f := range nellElenco {
		if atteso := cancellaFiglia; k == "righe_emergenza.busta_id" {
			if f.cosa != staccaFiglia {
				t.Errorf("%s: le righe di emergenza si staccano (dati fiscali)", k)
			}
		} else if f.cosa != atteso {
			t.Errorf("%s: si cancella", k)
		}
	}
	// Gli eventi dell'avviso nominano i messaggi in uscita: vanno via prima.
	if slices.IndexFunc(figlieBusta, func(f figliaBusta) bool { return f.tabella == "eventi_avviso_pronta" }) >
		slices.IndexFunc(figlieBusta, func(f figliaBusta) bool { return f.tabella == "messaggi_in_uscita" }) {
		t.Error("eventi_avviso_pronta dopo messaggi_in_uscita")
	}
}

// Voce RIP-S-53, in parte (senza segno «inventario:» fino alla pagina della 140: vedi la ricevuta della 139).
// L'orologio del negozio avanti rispetto a quello del registro (il sistema): per il negozio la finestra è scaduta, ma
// il cestinamento è nel futuro del registro, quindi nessun backup può essere dopo: non verificabile, niente si tocca.
func TestEliminaDefinitivamenteOrologioDelNegozioAvanti(t *testing.T) {
	pe := provaEliminazione(t)
	futuro := time.Date(2999, 1, 10, 9, 0, 0, 0, time.UTC)
	id := pe.nelCestino(t, "Cliente Prova", "333 000 0001", futuro)
	pe.backup(t, "b.tar.age", cestinataIl)
	prima := pe.stato(t, id)
	_, err := pe.elimina(id, futuro.AddDate(0, 2, 0))
	if !errors.Is(err, ErrBackupNonVerificabile) || !errors.Is(err, db.ErrOrologioBackup) || MessaggioEliminazione(err) != MsgBackupNonVerificabile {
		t.Fatalf("errore %v", err)
	}
	pe.uguale(t, "orologio avanti", prima, id)
}
