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

	"github.com/L0cutus/gestrip/internal/db"
)

// L'eliminazione definitiva di una vendita (slice 159, VEN-18, purge_dependents(:sale) dello standalone a go-baseline):
// lo stesso motore delle buste (finestra, prova del backup, lucchetti, ricontrollo), più il permesso temporaneo della
// migrazione 0028 e le tabelle delle vendite. Dati inventati; gli istanti sono quelli dei test della 139 (cestinataIl,
// scadutaIl), nel passato vero.

// tabelleVendita sono le tabelle che un'eliminazione di una vendita tocca, per lo stato prima e dopo.
var tabelleVendita = []string{"vendite", "revisioni_vendite", "foto_vendite", "foto_revisioni_vendite", "sigilli_revisioni_vendite",
	"revoche_revisioni_vendite", "sequenze_documenti_cortesia", "permessi_eliminazione_definitiva", "eventi_audit", "cancellazioni_media"}

// statoVendite è tutto quello che un'eliminazione rifiutata non deve toccare: le righe di ogni tabella e i file.
type statoVendite struct {
	Righe map[string]int
	File  []string
}

func (pe *provaElimina) statoV(t *testing.T) statoVendite {
	t.Helper()
	s := statoVendite{Righe: map[string]int{}}
	for _, tab := range tabelleVendita {
		s.Righe[tab] = conta(t, pe.d, "SELECT count(*) FROM "+tab)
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

func (pe *provaElimina) ugualeV(t *testing.T, cosa string, prima statoVendite) {
	t.Helper()
	if dopo := pe.statoV(t); !reflect.DeepEqual(prima, dopo) {
		t.Errorf("%s: il database o l'archivio sono cambiati\nprima %+v\ndopo  %+v", cosa, prima, dopo)
	}
}

// salvaFile scrive il file s nell'archivio e dà la sua chiave.
func (pe *provaElimina) salvaFile(t *testing.T, s string) string {
	t.Helper()
	k, err := pe.a.Salva([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// revisione scrive una revisione inventata della vendita id (precedente 0: nessuna) e dà il suo id.
func revisione(t *testing.T, d *db.DB, id, numero, precedente int64, segno string) int64 {
	t.Helper()
	var prec any
	if precedente > 0 {
		prec = precedente
	}
	h := sha256.Sum256([]byte(fmt.Sprintf("token %s %d %d", segno, id, numero)))
	r, err := d.Scrittura.Exec(`INSERT INTO revisioni_vendite (vendita_id, revisione_precedente_id, numero_revisione, anno_documento,
		numero_documento, data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome,
		condizioni_garanzia, hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
		SELECT id, ?, ?, anno_documento, numero_documento, data_vendita, canale, descrizione, 24, data_vendita, '2027-03-15',
		acquirente_nome, 'Negozio Inventato', 'Condizioni inventate', ?, '2029-03-15T23:59:59.999999Z', emessa_il, emessa_il
		FROM vendite WHERE id = ?`, prec, numero, h[:], id)
	if err != nil {
		t.Fatal(err)
	}
	rid, _ := r.LastInsertId()
	return rid
}

// fotoRevisione scrive una foto della revisione rid con la chiave k (prima del sigillo).
func fotoRevisione(t *testing.T, d *db.DB, rid int64, posizione int, k string) {
	t.Helper()
	sha, _ := hex.DecodeString(k)
	esegui(t, d, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		VALUES (?, ?, ?, 'f.jpg', 'image/jpeg', 10, ?, '2025-03-15T09:00:00.000000Z')`, rid, posizione, k, sha)
}

// venditaNelCestino crea una vendita emessa con tre revisioni sigillate in catena (la prima e la seconda revocate), una
// foto della bozza copiata nelle revisioni, una rimasta solo nella bozza, una foto solo della seconda e una della prima
// con la chiave condivisa (se non vuota), e la mette nel cestino all'istante quando. Dà l'id e le chiavi dei media della
// vendita, in ordine.
func (pe *provaElimina) venditaNelCestino(t *testing.T, segno string, numero int64, quando time.Time, condivisa string) (int64, []string) {
	t.Helper()
	id := venditaProva(t, pe.d, "issued", "Anello "+segno, "Acquirente "+segno, numero)
	bozza := pe.salvaFile(t, "bozza "+segno)
	seconda := pe.salvaFile(t, "seconda "+segno)
	sha, _ := hex.DecodeString(bozza)
	esegui(t, pe.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		VALUES (?, 1, ?, 'f.jpg', 'image/jpeg', 10, ?, '2025-03-15T09:00:00.000000Z')`, id, bozza, sha)
	// Una foto rimasta solo nella bozza (per esempio aggiunta dopo l'ultima revisione, o importata così).
	sola := pe.salvaFile(t, "sola bozza "+segno)
	shaSola, _ := hex.DecodeString(sola)
	esegui(t, pe.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		VALUES (?, 2, ?, 'g.jpg', 'image/jpeg', 10, ?, '2025-03-15T09:00:00.000000Z')`, id, sola, shaSola)
	chiavi := []string{bozza, seconda, sola}
	r1 := revisione(t, pe.d, id, 1, 0, segno)
	fotoRevisione(t, pe.d, r1, 1, bozza)
	if condivisa != "" {
		fotoRevisione(t, pe.d, r1, 2, condivisa)
		chiavi = append(chiavi, condivisa)
	}
	r2 := revisione(t, pe.d, id, 2, r1, segno)
	fotoRevisione(t, pe.d, r2, 1, bozza)
	fotoRevisione(t, pe.d, r2, 2, seconda)
	r3 := revisione(t, pe.d, id, 3, r2, segno)
	for _, r := range []int64{r1, r2, r3} {
		esegui(t, pe.d, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, '2025-03-15T09:00:00.000000Z')`, r)
	}
	for _, r := range []int64{r1, r2} {
		esegui(t, pe.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'Corretta', '2025-03-16T09:00:00.000000Z')`, r)
	}
	pe.o.Imposta(quando)
	if err := pe.b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	sort.Strings(chiavi)
	return id, chiavi
}

// eliminaV è EliminaDefinitivamente confermata della vendita id, all'istante adesso del negozio.
func (pe *provaElimina) eliminaV(id int64, adesso time.Time) (Eliminazione, error) {
	pe.o.Imposta(adesso)
	return pe.b.EliminaDefinitivamente(ctx, FamigliaVendite, id, chi, true)
}

// colonneVendita sono le colonne dello schema vero (le migrazioni) con una chiave esterna verso vendite o
// revisioni_vendite.
func colonneVendita(t *testing.T, d *db.DB) []figliaVendita {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT m.name, f."from" FROM sqlite_schema m, pragma_foreign_key_list(m.name) f
		WHERE m.type = 'table' AND f."table" IN ('vendite', 'revisioni_vendite') ORDER BY m.name, f."from"`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var v []figliaVendita
	for rr.Next() {
		var f figliaVendita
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

// righeDellaVendita conta, per ogni colonna dello schema che nomina una vendita o una sua revisione, le righe della
// vendita id (quelle di una revisione: delle revisioni della vendita).
func righeDellaVendita(t *testing.T, d *db.DB, id int64) map[string]int {
	t.Helper()
	m := map[string]int{}
	for _, f := range colonneVendita(t, d) {
		k := f.tabella + "." + f.colonna
		switch f.colonna {
		case "vendita_id":
			m[k] = conta(t, d, "SELECT count(*) FROM "+f.tabella+" WHERE vendita_id = ?", id)
		default: // revisione_vendita_id, revisione_precedente_id
			m[k] = conta(t, d, "SELECT count(*) FROM "+f.tabella+" x JOIN revisioni_vendite r ON r.id = x."+f.colonna+" WHERE r.vendita_id = ?", id)
		}
	}
	return m
}

// inventario: VEN-18
// L'eliminazione riuscita di una vendita: nessuna riga in ogni colonna dello schema che nomina la vendita o una sua
// revisione (lette dallo schema vero, e tutte seminate prima), la vendita via, le chiavi dei media in coda e la coda
// svuotata (la chiave che un'altra vendita usa resta), una riga sale.purged dell'autore con la data del cestino, la
// finestra, l'impronta e l'ora di cattura del backup e quante chiavi; il permesso non c'è più; il contatore dell'anno e
// le righe d'audit della vendita restano; l'altra vendita non si tocca; la seconda volta non c'è niente da eliminare.
func TestEliminaVenditaDefinitivamente(t *testing.T) {
	pe := provaEliminazione(t)
	altra, chiaviAltra := pe.venditaNelCestino(t, "altra", 1, cestinataIl.Add(-48*time.Hour), "")
	id, chiavi := pe.venditaNelCestino(t, "prova", 2, cestinataIl, chiaviAltra[0])
	esegui(t, pe.d, `INSERT INTO sequenze_documenti_cortesia (anno, ultimo_numero) VALUES (2025, 2)`)
	for k, n := range righeDellaVendita(t, pe.d, id) {
		if n == 0 {
			t.Fatalf("%s non seminata: una tabella nuova che nomina le vendite va seminata qui (e in figlieVendita)", k)
		}
	}
	auditPrima := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE risorsa = 'sale' AND id_risorsa = ?`, itoa(id))
	catturato := cestinataIl.Add(time.Hour)
	archivio := pe.backup(t, "backup-dopo.tar.age", catturato)
	sha := sha256.Sum256([]byte("archivio cifrato inventato backup-dopo.tar.age"))
	e, err := pe.eliminaV(id, scadutaIl)
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != id || e.MediaInCoda != 4 || e.ClienteEliminato || e.Svuotamento != nil {
		t.Errorf("esito %+v", e)
	}
	for k, n := range righeDellaVendita(t, pe.d, id) {
		if n != 0 {
			t.Errorf("%s: %d righe della vendita eliminata", k, n)
		}
	}
	for q, atteso := range map[string]int{
		`SELECT count(*) FROM vendite WHERE id = ?`:                                                                             0,
		`SELECT count(*) FROM permessi_eliminazione_definitiva WHERE ? > 0`:                                                     0,
		`SELECT count(*) FROM sequenze_documenti_cortesia WHERE anno = 2025 AND ultimo_numero = 2 AND ? > 0`:                    1,
		`SELECT count(*) FROM eventi_audit WHERE risorsa = 'sale' AND id_risorsa = CAST(? AS TEXT) AND azione != 'sale.purged'`: auditPrima,
	} {
		if got := conta(t, pe.d, q, id); got != atteso {
			t.Errorf("%s: %d, atteso %d", q, got, atteso)
		}
	}
	var dati string
	if err := pe.d.Lettura.QueryRow(`SELECT dati FROM eventi_audit WHERE azione = 'sale.purged' AND attore = ? AND risorsa = 'sale'
		AND id_risorsa = ? AND esito = 'ok' AND ip = ?`, chi.Attore, itoa(id), chi.IP).Scan(&dati); err != nil {
		t.Fatalf("sale.purged: %v", err)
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
		t.Errorf("dati di sale.purged %v, attesi %v", m, atteso)
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'`); got != 0 {
		t.Errorf("repair.purged per una vendita: %d", got)
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); got != 0 {
		t.Errorf("coda: %d chiavi", got)
	}
	for _, k := range chiavi {
		_, err := os.Stat(filepath.Join(pe.media, k))
		if usata := slices.Contains(chiaviAltra, k); usata != (err == nil) {
			t.Errorf("file %s: presente %t, usato dall'altra %t", k, err == nil, usata)
		}
	}
	for k, n := range righeDellaVendita(t, pe.d, altra) {
		if n == 0 {
			t.Errorf("%s dell'altra vendita: toccata", k)
		}
	}
	if _, err := os.Stat(archivio); err != nil {
		t.Error("l'archivio del backup è sparito")
	}
	if _, err := pe.eliminaV(id, scadutaIl); !errors.Is(err, ErrNienteDaEliminare) {
		t.Errorf("seconda volta: %v", err)
	}
}

// inventario: VEN-18
// I rifiuti dell'eliminazione di una vendita, con i messaggi dello standalone: la finestra non scaduta, nessun backup,
// il backup prima del cestinamento, l'archivio sparito; senza conferma, una vendita fuori dal cestino, una bozza, un id
// che non c'è, zero o negativo. Niente si tocca, il permesso non resta.
func TestEliminaVenditaRifiuti(t *testing.T) {
	pe := provaEliminazione(t)
	id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
	viva := venditaProva(t, pe.d, "issued", "Anello vivo", "Acquirente vivo", 2)
	bozza := venditaProva(t, pe.d, StatoVenditaBozza, "Bozza", "Acquirente bozza", 0)
	prima := pe.statoV(t)
	controlla := func(nome string, err, atteso error, msg string) {
		t.Helper()
		if !errors.Is(err, atteso) || MessaggioEliminazione(err) != msg {
			t.Errorf("%s: %v (%q), atteso %v (%q)", nome, err, MessaggioEliminazione(err), atteso, msg)
		}
		pe.ugualeV(t, nome, prima)
	}
	_, err := pe.eliminaV(id, scadutaIl.Add(-24*time.Hour))
	controlla("finestra", err, ErrFinestraNonScaduta, MsgFinestraNonScaduta)
	_, err = pe.eliminaV(id, scadutaIl)
	controlla("senza backup", err, ErrSenzaBackupVerificato, MsgServeBackupVerificato)
	pe.backup(t, "prima.tar.age", cestinataIl.Add(-time.Hour))
	prima = pe.statoV(t)
	_, err = pe.eliminaV(id, scadutaIl)
	controlla("backup prima", err, ErrBackupPrecedente, MsgBackupPrecedente)
	p := pe.backup(t, "dopo.tar.age", cestinataIl.Add(time.Hour))
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	prima = pe.statoV(t)
	_, err = pe.eliminaV(id, scadutaIl)
	controlla("archivio sparito", err, ErrBackupNonVerificabile, MsgBackupNonVerificabile)
	pe.backup(t, "buono.tar.age", cestinataIl.Add(2*time.Hour))
	prima = pe.statoV(t)
	pe.o.Imposta(scadutaIl)
	_, err = pe.b.EliminaDefinitivamente(ctx, FamigliaVendite, id, chi, false)
	controlla("senza conferma", err, ErrConfermaEliminazione, "")
	for nome, x := range map[string]int64{"fuori dal cestino": viva, "bozza": bozza, "che non c'è": viva + 100, "zero": 0, "negativo": -1} {
		_, err = pe.eliminaV(x, scadutaIl)
		controlla(nome, err, ErrNienteDaEliminare, "")
	}
}

// inventario: VEN-18, VEN-32
// Tutto o niente: un guasto a ogni passo (la cancellazione delle foto della bozza, dei sigilli, della vendita, l'audit,
// prima del commit, un contesto senza attore): niente cancellato, niente in coda, niente audit, i file al loro posto e
// nessun permesso rimasto.
func TestEliminaVenditaTuttoONiente(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
	}{
		{"foto della bozza", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_159 BEFORE DELETE ON foto_vendite BEGIN SELECT RAISE(ABORT, 'guasto-prova-159'); END`)
		}},
		{"sigilli", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_159 AFTER DELETE ON sigilli_revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto-prova-159'); END`)
		}},
		{"vendita", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_159 BEFORE DELETE ON vendite BEGIN SELECT RAISE(ABORT, 'guasto-prova-159'); END`)
		}},
		{"audit", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER guasto_159 BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.purged' BEGIN SELECT RAISE(ABORT, 'guasto-prova-159'); END`)
		}},
		{"prima del commit", func(t *testing.T, pe *provaElimina) {
			pe.b.primaDelCommit = func(*sql.Tx) error { return errors.New("guasto-prova-159") }
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			c.prepara(t, pe)
			prima := pe.statoV(t)
			if _, err := pe.eliminaV(id, scadutaIl); err == nil || !strings.Contains(err.Error(), "guasto-prova-159") {
				t.Fatalf("errore %v", err)
			}
			pe.ugualeV(t, c.nome, prima)
		})
	}
	pe := provaEliminazione(t)
	id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	prima := pe.statoV(t)
	pe.o.Imposta(scadutaIl)
	senzaAttore := chi
	senzaAttore.Attore = ""
	if _, err := pe.b.EliminaDefinitivamente(ctx, FamigliaVendite, id, senzaAttore, true); err == nil {
		t.Fatal("eliminata senza attore")
	}
	pe.ugualeV(t, "senza attore", prima)
}

// inventario: VEN-18
// Il permesso esiste solo dentro la transazione dell'eliminazione: subito dopo la scrittura la transazione lo vede e la
// lettura (un'altra connessione) no; prima del commit la transazione stessa non lo vede più (tolto prima della vendita)
// e la lettura vede ancora tutte le revisioni; dopo la
// riuscita o un guasto la tabella è vuota. Un permesso rimasto (che non può esserci) ferma l'eliminazione senza toccare
// niente, anche se è di un'altra vendita.
func TestPermessoSoloNellaTransazione(t *testing.T) {
	pe := provaEliminazione(t)
	id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	visti := -1
	fuori := -1
	dentroSubito, fuoriSubito := -1, -1
	provaDopoIlPermesso = func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT count(*) FROM permessi_eliminazione_definitiva WHERE famiglia = 'sale' AND id_risorsa = ?`, id).Scan(&dentroSubito); err != nil {
			return err
		}
		// Subito dopo la scrittura, a transazione aperta: la lettura (un'altra connessione, WAL) non lo vede.
		fuoriSubito = conta(t, pe.d, `SELECT count(*) FROM permessi_eliminazione_definitiva`)
		return nil
	}
	t.Cleanup(func() { provaDopoIlPermesso = nil })
	pe.b.primaDelCommit = func(tx *sql.Tx) error {
		if err := tx.QueryRow(`SELECT count(*) FROM permessi_eliminazione_definitiva`).Scan(&visti); err != nil {
			return err
		}
		// Un'altra connessione (la lettura, WAL): non vede niente di una transazione aperta.
		fuori = conta(t, pe.d, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, id)
		return nil
	}
	if _, err := pe.eliminaV(id, scadutaIl); err != nil {
		t.Fatal(err)
	}
	provaDopoIlPermesso = nil
	if dentroSubito != 1 || fuoriSubito != 0 {
		t.Errorf("subito dopo la scrittura: %d permessi nella transazione, %d visti dalla lettura", dentroSubito, fuoriSubito)
	}
	if visti != 0 || fuori != 3 {
		t.Errorf("prima del commit: %d permessi nella transazione, %d revisioni viste fuori", visti, fuori)
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM permessi_eliminazione_definitiva`); got != 0 {
		t.Errorf("permessi dopo la riuscita: %d", got)
	}
	// Un permesso rimasto, della stessa vendita o di un'altra: ErrPermessoRimasto, niente toccato.
	for nome, di := range map[string]func(id int64) int64{"stessa": func(id int64) int64 { return id }, "altra": func(id int64) int64 { return id + 1000 }} {
		t.Run(nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			esegui(t, pe.d, `INSERT INTO permessi_eliminazione_definitiva (famiglia, id_risorsa) VALUES ('sale', ?)`, di(id))
			prima := pe.statoV(t)
			if _, err := pe.eliminaV(id, scadutaIl); !errors.Is(err, ErrPermessoRimasto) {
				t.Fatalf("errore %v", err)
			}
			pe.ugualeV(t, "permesso rimasto", prima)
		})
	}
}

// inventario: VEN-18
// I trigger della 0028: senza permesso revisioni, foto delle revisioni, sigilli e revoche non si cancellano (con i
// messaggi della 0009); il permesso di una vendita apre le cancellazioni di quella vendita soltanto, mai le modifiche
// (le revisioni restano immutabili anche con il permesso: il Go non stacca il legame, le cancella dalla più recente) né
// le riscritture con INSERT OR REPLACE di revisioni, foto, sigilli e revoche (la 0027; D-157).
func TestPermessoApreSoloLaSuaVendita(t *testing.T) {
	pe := provaEliminazione(t)
	id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
	altra, _ := pe.venditaNelCestino(t, "altra", 2, cestinataIl, "")
	messaggi := map[string]string{
		"revoche_revisioni_vendite": "le revoche delle revisioni non si cancellano",
		"foto_revisioni_vendite":    "le foto delle revisioni non si cancellano",
		"sigilli_revisioni_vendite": "i sigilli delle revisioni non si cancellano",
		"revisioni_vendite":         "le revisioni delle vendite non si cancellano",
	}
	riscritture := map[string]string{
		"revoche_revisioni_vendite": "le revoche delle revisioni non si riscrivono",
		"foto_revisioni_vendite":    "le foto delle revisioni non si riscrivono",
		"sigilli_revisioni_vendite": "i sigilli delle revisioni non si riscrivono",
		"revisioni_vendite":         "le revisioni delle vendite non si riscrivono",
	}
	elimina := func(tx *sql.Tx, tab string, v int64) error {
		q := "DELETE FROM " + tab + " WHERE revisione_vendita_id IN (SELECT id FROM revisioni_vendite WHERE vendita_id = ?)"
		if tab == "revisioni_vendite" {
			q = "DELETE FROM revisioni_vendite WHERE vendita_id = ? AND numero_revisione = 3"
		}
		_, err := tx.Exec(q, v)
		return err
	}
	prova := func(permesso any, v int64, passa bool) {
		t.Helper()
		tx, err := pe.d.Scrittura.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if permesso != nil {
			if _, err := tx.Exec(`INSERT INTO permessi_eliminazione_definitiva (famiglia, id_risorsa) VALUES ('sale', ?)`, permesso); err != nil {
				t.Fatal(err)
			}
		}
		// Revisione B3: con il permesso (e senza) una riscrittura con INSERT OR REPLACE resta rifiutata dalla 0027 (D-157: il
		// permesso apre solo le DELETE). La riga riscritta è una vera della vendita, presa dalla tabella stessa.
		for tab, msg := range riscritture {
			sel := "SELECT * FROM " + tab + " WHERE revisione_vendita_id IN (SELECT id FROM revisioni_vendite WHERE vendita_id = ?) LIMIT 1"
			if tab == "revisioni_vendite" {
				sel = "SELECT * FROM revisioni_vendite WHERE vendita_id = ? LIMIT 1"
			}
			var n int
			if err := tx.QueryRow("SELECT count(*) FROM ("+sel+")", v).Scan(&n); err != nil || n != 1 {
				t.Fatalf("%s: nessuna riga da riscrivere (%d, %v)", tab, n, err)
			}
			if _, err := tx.Exec("INSERT OR REPLACE INTO "+tab+" "+sel, v); err == nil || !strings.Contains(err.Error(), msg) {
				t.Errorf("permesso %v, vendita %d, %s riscritta: %v", permesso, v, tab, err)
			}
		}
		for _, tab := range []string{"revoche_revisioni_vendite", "foto_revisioni_vendite", "sigilli_revisioni_vendite", "revisioni_vendite"} {
			err := elimina(tx, tab, v)
			if passa != (err == nil) || !passa && !strings.Contains(err.Error(), messaggi[tab]) {
				t.Errorf("permesso %v, vendita %d, %s: %v", permesso, v, tab, err)
			}
		}
		if _, err := tx.Exec(`UPDATE revisioni_vendite SET revisione_precedente_id = NULL WHERE vendita_id = ?`, v); err == nil ||
			!strings.Contains(err.Error(), "non si modificano") {
			t.Errorf("permesso %v, vendita %d: revisione modificata: %v", permesso, v, err)
		}
	}
	prova(nil, id, false)
	prova(altra, id, false)
	prova(id, altra, false)
	prova(id, id, true)
	if got := conta(t, pe.d, `SELECT count(*) FROM permessi_eliminazione_definitiva`); got != 0 {
		t.Errorf("permessi: %d", got)
	}
	// Una famiglia diversa da 'sale' non si scrive (CHECK della 0028).
	if _, err := pe.d.Scrittura.Exec(`INSERT INTO permessi_eliminazione_definitiva (famiglia, id_risorsa) VALUES ('repair', 1)`); err == nil {
		t.Error("permesso per una busta scritto")
	}
}

// inventario: VEN-18
// Le revisioni si cancellano dalla più recente anche quando gli id non seguono la catena (dati importati); un legame da
// una revisione di un'altra vendita (che nessun codice scrive) ferma tutto senza toccare niente.
func TestEliminaVenditaCatenaDelleRevisioni(t *testing.T) {
	pe := provaEliminazione(t)
	id := venditaProva(t, pe.d, "issued", "Anello catena", "Acquirente", 1)
	esegui(t, pe.d, `INSERT INTO revisioni_vendite (id, vendita_id, revisione_precedente_id, numero_revisione, anno_documento, numero_documento,
		data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il) VALUES
		(500, ?1, NULL, 1, 2025, 1, '2025-03-15', 'Etsy', 'x', 24, '2025-03-15', '2027-03-15', 'a', 'n', 'c', randomblob(32), '2029-03-15T00:00:00.000000Z', '2025-03-15T09:00:00.000000Z', '2025-03-15T09:00:00.000000Z'),
		(400, ?1, 500, 2, 2025, 1, '2025-03-15', 'Etsy', 'x', 24, '2025-03-15', '2027-03-15', 'a', 'n', 'c', randomblob(32), '2029-03-15T00:00:00.000000Z', '2025-03-15T09:00:00.000000Z', '2025-03-15T09:00:00.000000Z'),
		(450, ?1, 400, 3, 2025, 1, '2025-03-15', 'Etsy', 'x', 24, '2025-03-15', '2027-03-15', 'a', 'n', 'c', randomblob(32), '2029-03-15T00:00:00.000000Z', '2025-03-15T09:00:00.000000Z', '2025-03-15T09:00:00.000000Z')`, id)
	pe.o.Imposta(cestinataIl)
	if err := pe.b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	legata := venditaProva(t, pe.d, "issued", "Anello legato", "Acquirente", 2)
	pe.o.Imposta(cestinataIl)
	if err := pe.b.SpostaVenditaNelCestino(ctx, legata, chi); err != nil {
		t.Fatal(err)
	}
	r := revisione(t, pe.d, legata, 1, 0, "legata")
	// Un'altra vendita che nomina come precedente una revisione di quella legata.
	terza := venditaProva(t, pe.d, "issued", "Anello terzo", "Acquirente", 3)
	revisione(t, pe.d, terza, 1, r, "terza")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	prima := pe.statoV(t)
	if _, err := pe.eliminaV(legata, scadutaIl); !errors.Is(err, errRevisioniLegate) {
		t.Fatalf("legata: %v", err)
	}
	pe.ugualeV(t, "legata", prima)
	if _, err := pe.eliminaV(id, scadutaIl); err != nil {
		t.Fatal(err)
	}
	if got := conta(t, pe.d, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, id); got != 0 {
		t.Errorf("revisioni rimaste: %d", got)
	}
}

// inventario: VEN-18
// La corsa: fra la prova del backup e la transazione la vendita è ripristinata, ripristinata e ributtata, o eliminata da
// un'altra richiesta: ErrCambiataNelFrattempo (o niente da eliminare), niente toccato, nessun permesso.
func TestEliminaVenditaCambiaNelFrattempo(t *testing.T) {
	for _, c := range []struct {
		nome   string
		cambia func(t *testing.T, pe *provaElimina, id int64)
	}{
		{"ripristinata", func(t *testing.T, pe *provaElimina, id int64) {
			if err := pe.b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi); err != nil {
				t.Fatal(err)
			}
		}},
		{"ripristinata e ributtata", func(t *testing.T, pe *provaElimina, id int64) {
			if err := pe.b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi); err != nil {
				t.Fatal(err)
			}
			pe.o.Imposta(cestinataIl.Add(time.Minute))
			if err := pe.b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
				t.Fatal(err)
			}
			pe.o.Imposta(scadutaIl.Add(24 * time.Hour))
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
			pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
			pe.b.traProvaETransazione = func() {
				pe.b.traProvaETransazione = nil
				c.cambia(t, pe, id)
			}
			pe.o.Imposta(scadutaIl.Add(24 * time.Hour))
			if _, err := pe.b.EliminaDefinitivamente(ctx, FamigliaVendite, id, chi, true); !errors.Is(err, ErrCambiataNelFrattempo) {
				t.Fatalf("errore %v", err)
			}
			if conta(t, pe.d, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, id) != 3 ||
				conta(t, pe.d, `SELECT count(*) FROM permessi_eliminazione_definitiva`) != 0 ||
				conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.purged'`) != 0 {
				t.Error("toccata")
			}
		})
	}
}

// inventario: VEN-18
// Concorrenza: due eliminazioni della stessa vendita insieme (una sola riesce, una riga sale.purged); un'eliminazione
// contro un ripristino, più volte: o la vendita è eliminata (e il ripristino non trova niente) o è ripristinata intera
// (e l'eliminazione non tocca niente), mai a metà; le righe d'audit dicono lo stesso, e nessun permesso resta.
func TestEliminaVenditaConcorrenza(t *testing.T) {
	pe := provaEliminazione(t)
	id, _ := pe.venditaNelCestino(t, "prova", 1, cestinataIl, "")
	pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
	pe.o.Imposta(scadutaIl)
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		errs []error
	)
	parti := make(chan struct{})
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-parti
			_, err := pe.b.EliminaDefinitivamente(context.Background(), FamigliaVendite, id, chi, true)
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
	if riuscite != 1 || conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.purged'`) != 1 {
		t.Errorf("%d eliminazioni riuscite: %v", riuscite, errs)
	}

	eliminate, ripristinate := 0, 0
	for i := range 8 {
		pe := provaEliminazione(t)
		id, _ := pe.venditaNelCestino(t, fmt.Sprint("giro ", i), int64(i+1), cestinataIl, "")
		pe.backup(t, "b.tar.age", cestinataIl.Add(time.Hour))
		pe.o.Imposta(scadutaIl)
		var el, ri error
		parti := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-parti
			_, el = pe.b.EliminaDefinitivamente(context.Background(), FamigliaVendite, id, chi, true)
		}()
		go func() {
			defer wg.Done()
			<-parti
			// Un ritardo che cresce con il giro, così il ripristino arriva prima, durante o dopo l'eliminazione.
			time.Sleep(time.Duration(i) * 3 * time.Millisecond)
			ri = pe.b.RipristinaDalCestino(context.Background(), FamigliaVendite, id, chi)
		}()
		close(parti)
		wg.Wait()
		c := conta(t, pe.d, `SELECT count(*) FROM vendite WHERE id = ?`, id)
		rev := conta(t, pe.d, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, id)
		eliminata := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.purged'`)
		ripristinata := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored'`)
		switch {
		case el == nil && errors.Is(ri, ErrNonNelCestino) && c == 0 && rev == 0 && eliminata == 1 && ripristinata == 0:
			eliminate++
		case ri == nil && (errors.Is(el, ErrCambiataNelFrattempo) || errors.Is(el, ErrNienteDaEliminare)) && c == 1 && rev == 3 &&
			eliminata == 0 && ripristinata == 1 && valore(t, pe.d, `SELECT cancellata_il FROM vendite WHERE id = ?`, id) == nil:
			ripristinate++
		default:
			t.Errorf("giro %d incoerente: eliminazione %v, ripristino %v, vendita %d, revisioni %d, audit %d/%d", i, el, ri, c, rev, eliminata, ripristinata)
		}
		if got := conta(t, pe.d, `SELECT count(*) FROM permessi_eliminazione_definitiva`); got != 0 {
			t.Errorf("giro %d: %d permessi", i, got)
		}
	}
	t.Logf("contro il ripristino: %d eliminate, %d ripristinate", eliminate, ripristinate)
}

// reRiferimentoVendita sono i nomi di colonna che fanno pensare a una vendita o a una sua revisione (vendita_id,
// id_vendita, sale_id, revisione_vendita_id, revisione_precedente_id…), anche senza chiave esterna: una colonna che si
// chiama «vendita», «vendita_…» o «sale_…» (slice 159, revisione B2). Un «…_id» senza chiave esterna con un altro nome
// lo prende già TestFiglieBustaCopronoLoSchema (ogni id senza chiave va classificato). Limite: un riferimento «tabella +
// id» generico (come corrispondenze_import_flask o eventi_audit) non si riconosce dal nome: quelli di oggi sono fra le
// escluse, uno nuovo lo deve vedere la revisione.
var reRiferimentoVendita = regexp.MustCompile(`(?i)(vendit[ae]_?id|id_?vendit|sales?_?id|revision\w*_id|revision\w*_rif|^vendit[ae](_|$)|^sales?(_|$))`)

// inventario: VEN-18
// figlieVendita copre lo schema vero (le migrazioni): fallisce per ogni chiave esterna verso vendite o revisioni_vendite
// che non è in figlieVendita (tranne il legame fra le revisioni, che va via con loro); per ogni colonna con un nome da
// vendita («vendit», «sale», «revision») che non è né lì né fra le escluse con il perché; per una voce che lo schema non
// ha più. Le figlie delle revisioni vanno via prima delle revisioni, le revisioni prima della vendita (sempre dopo).
func TestFiglieVenditaCopronoLoSchema(t *testing.T) {
	pe := provaEliminazione(t)
	escluse := map[string]string{
		"revisioni_vendite.revisione_precedente_id": "il legame fra le revisioni della stessa vendita: va via con le revisioni (cancellaRevisioni, dalla più recente)",
		// Riferimenti «tabella + id» senza chiave esterna (revisione B2): restano come nello standalone.
		"corrispondenze_import_flask.id_standalone": "la corrispondenza degli id Flask (tabella_standalone = 'sales'): resta come nello standalone; nella T4.13 un vecchio QR Flask che arriva qui a una vendita eliminata deve dare 404",
		"eventi_audit.id_risorsa":                   "il registro delle azioni (risorsa = 'sale'): resta per sempre, compresa la sale.purged",
	}
	nellElenco := map[string]bool{}
	for _, f := range figlieVendita {
		k := f.tabella + "." + f.colonna
		if nellElenco[k] {
			t.Errorf("%s due volte in figlieVendita", k)
		}
		nellElenco[k] = true
	}
	conChiave := map[string]bool{}
	for _, f := range colonneVendita(t, pe.d) {
		k := f.tabella + "." + f.colonna
		conChiave[k] = true
		if !nellElenco[k] && escluse[k] == "" {
			t.Errorf("%s ha una chiave esterna verso le vendite e non è in figlieVendita: l'eliminazione definitiva deve dire cosa farne", k)
		}
	}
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
		if !reRiferimentoVendita.MatchString(col) {
			continue
		}
		if !nellElenco[k] && escluse[k] == "" {
			t.Errorf("%s sembra nominare una vendita: va in figlieVendita o fra le escluse con il perché", k)
		}
	}
	_ = rr.Close()
	// Il nome che fa pensare a una vendita prende davvero le colonne di oggi.
	for _, k := range []string{"revisioni_vendite.vendita_id", "foto_revisioni_vendite.revisione_vendita_id", "revisioni_vendite.revisione_precedente_id",
		"x.vendita", "x.vendita_numero", "x.sale_ref"} {
		if col := k[strings.IndexByte(k, '.')+1:]; !reRiferimentoVendita.MatchString(col) {
			t.Errorf("%s: il nome non è riconosciuto", k)
		}
	}
	for k := range nellElenco {
		if !conChiave[k] {
			t.Errorf("%s è in figlieVendita ma lo schema non ha una chiave esterna verso le vendite", k)
		}
	}
	for k := range escluse {
		if !colonne[k] {
			t.Errorf("%s è fra le escluse ma lo schema non l'ha", k)
		}
	}
	ultimaPerRevisione, primaRevisioni := -1, -1
	for i, f := range figlieVendita {
		switch {
		case f.colonna == "revisione_vendita_id":
			ultimaPerRevisione = i
			if f.cosa != perRevisione {
				t.Errorf("%s: si cancella per revisione", f.tabella)
			}
		case f.tabella == "revisioni_vendite":
			primaRevisioni = i
			if f.cosa != revisioni {
				t.Error("revisioni_vendite: si cancella dalla più recente")
			}
		case f.cosa != perVendita:
			t.Errorf("%s: si cancella per vendita", f.tabella)
		}
	}
	if primaRevisioni < 0 || ultimaPerRevisione > primaRevisioni {
		t.Errorf("le figlie delle revisioni vanno via prima delle revisioni (%d, %d)", ultimaPerRevisione, primaRevisioni)
	}
}
