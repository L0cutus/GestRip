package buste

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// La conservazione delle foto, la cancellazione (slice 142, PhotoRetention.run/1 dello standalone per :delete): le buste
// chiuse da 24 mesi perdono le foto, solo con un backup verificato sulla chiavetta catturato dopo l'ultima modifica della
// foto e della busta (e dopo l'import), con i blocchi della D-110 e della D-130.
//
// Come nella 139 il registro dei backup guarda l'orologio del sistema, le buste quello finto del negozio: tutti gli
// istanti sono nel passato vero (settembre 2026 il più recente).

// I tempi: la busta si chiude il 15/09/2024 alle 10:00 di Roma; i 24 mesi arrivano il 15/09/2026 (giorno del negozio);
// il backup della notte prima è catturato il 15/09/2026 alle 03:00 di Roma.
var (
	conservataIl = time.Date(2024, 9, 15, 8, 0, 0, 0, time.UTC)
	scadeIl      = time.Date(2026, 9, 15, 8, 0, 0, 0, time.UTC)
	backupFotoIl = time.Date(2026, 9, 15, 1, 0, 0, 0, time.UTC)
)

// bustaChiusa crea una busta (accettata due ore prima di scadeIl: l'audit della creazione è l'evento recente che
// guarda la guardia dell'orologio), le dà lo stato e l'inizio della conservazione (nil: NULL) e le foto con i contenuti
// dati, tutte con l'ultima modifica all'inizio della conservazione (o a conservataIl). Dà l'id della busta, delle foto e le
// chiavi.
func (pe *provaElimina) bustaChiusa(t *testing.T, qr, stato string, iniziata *time.Time, contenuti ...string) (int64, []int64, []string) {
	t.Helper()
	pe.o.Imposta(scadeIl.Add(-2 * time.Hour))
	id := crea(t, pe.b, con(modulo(), func(a *Accettazione) {
		a.CodiceQR, a.DataAccettazione = qr, "2024-09-01"
	})).ID
	modifica := conservataIl
	var inizio any
	if iniziata != nil {
		modifica, inizio = *iniziata, iniziata.Format(db.FormatoIstante)
	}
	compro := 0
	if stato == "chiusa" {
		compro = 1 // «chiusa» è uno stato del compro oro (CHECK dello schema)
	}
	esegui(t, pe.d, `UPDATE buste SET compro_oro = ?, stato = ?, conservazione_iniziata_il = ?, aggiornato_il = ? WHERE id = ?`,
		compro, stato, inizio, modifica.Format(db.FormatoIstante), id)
	var foto []int64
	var chiavi []string
	for i, c := range contenuti {
		k, err := pe.a.Salva([]byte(c))
		if err != nil {
			t.Fatal(err)
		}
		sha, _ := hex.DecodeString(k)
		ts := modifica.Format(db.FormatoIstante)
		r, err := pe.d.Scrittura.Exec(`INSERT INTO foto_buste (busta_id, posizione, chiave, nome_file, byte, sha256, visibile_cliente,
			visibile_artigiano, visibile_oreficeria, creato_il, aggiornato_il) VALUES (?, ?, ?, 'f.png', ?, ?, 1, 0, 0, ?, ?)`,
			id, i+1, k, len(c), sha, ts, ts)
		if err != nil {
			t.Fatal(err)
		}
		fid, _ := r.LastInsertId()
		foto, chiavi = append(foto, fid), append(chiavi, k)
	}
	return id, foto, chiavi
}

// giroFoto è GiroConservazioneFoto all'istante adesso del negozio.
func (pe *provaElimina) giroFoto(adesso time.Time) (int64, error) {
	pe.o.Imposta(adesso)
	return pe.b.GiroConservazioneFoto(ctx)
}

// statoFoto è tutto quello che un giro che non cancella non deve toccare.
type statoFoto struct {
	Foto, Buste, Audit, Coda int
	File                     []string
	Righe                    string
}

func (pe *provaElimina) statoFoto(t *testing.T) statoFoto {
	t.Helper()
	s := statoFoto{
		Foto:  conta(t, pe.d, `SELECT count(*) FROM foto_buste`),
		Buste: conta(t, pe.d, `SELECT count(*) FROM buste`),
		Audit: conta(t, pe.d, `SELECT count(*) FROM eventi_audit`),
		Coda:  conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`),
	}
	var righe sql.NullString
	if err := pe.d.Lettura.QueryRow(`SELECT group_concat(id || ':' || chiave || ':' || aggiornato_il, ',') FROM (SELECT * FROM foto_buste ORDER BY id)`).Scan(&righe); err != nil {
		t.Fatal(err)
	}
	s.Righe = righe.String
	ee, err := os.ReadDir(pe.media)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ee {
		s.File = append(s.File, e.Name())
	}
	return s
}

func (pe *provaElimina) fotoUguali(t *testing.T, cosa string, prima statoFoto) {
	t.Helper()
	if dopo := pe.statoFoto(t); !reflect.DeepEqual(prima, dopo) {
		t.Errorf("%s: il database o l'archivio sono cambiati\nprima %+v\ndopo  %+v", cosa, prima, dopo)
	}
}

// sha è l'impronta di un archivio finto di provaElimina.backup.
func shaArchivio(nome string) string {
	h := sha256.Sum256([]byte("archivio cifrato inventato " + nome))
	return hex.EncodeToString(h[:])
}

// errQualunque nei casi dei test: un errore qualsiasi (il blocco dopo l'import dà quello del segno com'è).
var errQualunque = errors.New("un errore qualsiasi")

func istantePer(t time.Time) *time.Time { return &t }

// Voce RIP-S-55, in parte (senza segno «inventario:»: la compressione è della 143, gli orfani della 144).
// inventario: OPS-17
// La cancellazione riuscita, come «deletes at exactly twenty-four months without touching the parent»: le foto delle
// buste consegnate, annullate e chiuse da 24 mesi esatti (giorno del negozio) se ne vanno con una riga
// repair.photo_retention_deleted ciascuna; il file in coda e tolto subito, tranne quello che un'altra busta usa ancora;
// la busta resta com'è. Non si toccano: un giorno prima dei 24 mesi, l'età della sola compressione, le buste aperte o
// riaperte (orologio azzerato) anche vecchie, quelle senza orologio, quelle nel cestino, la firma della consegna.
func TestGiroConservazioneFotoCancella(t *testing.T) {
	pe := provaEliminazione(t)
	consegnata, fotoC, chiaviC := pe.bustaChiusa(t, "QR-142-1", "consegnata", istantePer(conservataIl), "foto vecchia 1", "condivisa")
	annullata, fotoA, chiaviA := pe.bustaChiusa(t, "QR-142-2", "annullata", istantePer(conservataIl.Add(-400*24*time.Hour)), "foto annullata")
	chiusa, fotoZ, _ := pe.bustaChiusa(t, "QR-142-3", "chiusa", istantePer(conservataIl), "foto chiusa")
	_, _, restano1 := pe.bustaChiusa(t, "QR-142-4", "consegnata", istantePer(conservataIl.Add(24*time.Hour)), "un giorno prima")
	_, _, restano2 := pe.bustaChiusa(t, "QR-142-5", "consegnata", istantePer(scadeIl.AddDate(-1, 0, -1)), "solo compressione")
	_, _, restano3 := pe.bustaChiusa(t, "QR-142-6", "in_lavorazione", nil, "aperta vecchia", "condivisa")
	_, _, restano4 := pe.bustaChiusa(t, "QR-142-7", "consegnata", nil, "consegnata senza orologio")
	cestino, _, restano5 := pe.bustaChiusa(t, "QR-142-8", "annullata", istantePer(conservataIl), "nel cestino")
	esegui(t, pe.d, `UPDATE buste SET cancellata_il = ? WHERE id = ?`, scadeIl.Add(-time.Hour).Format(db.FormatoIstante), cestino)
	// Una busta riaperta (riapertura.go): lo stato aperto e l'orologio azzerato.
	riaperta, _, restano6 := pe.bustaChiusa(t, "QR-142-9", "in_lavorazione", nil, "riaperta")
	firma, err := pe.a.Salva([]byte("firma della consegna"))
	if err != nil {
		t.Fatal(err)
	}
	esegui(t, pe.d, `UPDATE buste SET firma_chiave = ?, firma_il = ?, firma_ritirata_da = 'Cliente Prova', firma_byte = 10 WHERE id = ?`,
		firma, conservataIl.Format(db.FormatoIstante), consegnata)
	pe.backup(t, "b.tar.age", backupFotoIl)
	prima := conta(t, pe.d, `SELECT count(*) FROM eventi_audit`)
	bustePrima := valore(t, pe.d, `SELECT group_concat(id || stato || aggiornato_il || ifnull(conservazione_iniziata_il, '-') || ifnull(firma_chiave, '-'), ',') FROM buste`)

	n, err := pe.giroFoto(scadeIl)
	if err != nil || n != 4 {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE busta_id IN (?, ?, ?)`, consegnata, annullata, chiusa); c != 0 {
		t.Errorf("foto rimaste nelle buste scadute: %d", c)
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM foto_buste`); c != 7 {
		t.Errorf("foto rimaste in tutto: %d, attese 7", c)
	}
	if got := valore(t, pe.d, `SELECT group_concat(id || stato || aggiornato_il || ifnull(conservazione_iniziata_il, '-') || ifnull(firma_chiave, '-'), ',') FROM buste`); got != bustePrima {
		t.Errorf("le buste sono cambiate:\n%v\n%v", bustePrima, got)
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); c != 0 {
		t.Errorf("coda non svuotata: %d", c)
	}
	esiste := func(k string) bool {
		_, err := os.Stat(pe.media + "/" + k)
		return err == nil
	}
	for _, k := range []string{chiaviC[0], chiaviA[0]} {
		if esiste(k) {
			t.Errorf("file %s ancora nell'archivio", k)
		}
	}
	for _, k := range [][]string{{chiaviC[1], firma}, restano1, restano2, restano3, restano4, restano5, restano6} {
		for _, k := range k {
			if !esiste(k) {
				t.Errorf("file %s tolto", k)
			}
		}
	}
	// Una riga per foto, nell'ordine dell'id, con i dati dello standalone (retention_metadata/3 più byte_size, e la
	// prova del backup di audit!/5).
	rr, err := pe.d.Lettura.Query(`SELECT attore, risorsa, id_risorsa, esito, ip, dati, creato_il FROM eventi_audit WHERE id > ? ORDER BY id`, prima)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	attese := []struct {
		busta, foto int64
		posizione   int
		stato       string
		iniziata    time.Time
		byte        int
		chiave      string
	}{
		{consegnata, fotoC[0], 1, "consegnata", conservataIl, len("foto vecchia 1"), chiaviC[0]},
		{consegnata, fotoC[1], 2, "consegnata", conservataIl, len("condivisa"), chiaviC[1]},
		{annullata, fotoA[0], 1, "annullata", conservataIl.Add(-400 * 24 * time.Hour), len("foto annullata"), chiaviA[0]},
		{chiusa, fotoZ[0], 1, "chiusa", conservataIl, len("foto chiusa"), ""},
	}
	i := 0
	for rr.Next() {
		var attore, risorsa, idr, esito, dati, creato string
		var ip sql.NullString
		if err := rr.Scan(&attore, &risorsa, &idr, &esito, &ip, &dati, &creato); err != nil {
			t.Fatal(err)
		}
		if i >= len(attese) {
			t.Fatalf("riga d'audit in più: %s", dati)
		}
		a := attese[i]
		if attore != "retention" || risorsa != "repair" || idr != fmt.Sprint(a.busta) || esito != "ok" || ip.Valid || creato != scadeIl.Format(db.FormatoIstante) {
			t.Errorf("riga %d: %s %s %s %s %v %s", i, attore, risorsa, idr, esito, ip, creato)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(dati), &m); err != nil {
			t.Fatal(err)
		}
		chiave := a.chiave
		if chiave == "" {
			chiave = m["previous_storage_key"].(string)
		}
		atteso := map[string]any{
			"photo_id": float64(a.foto), "position": float64(a.posizione), "status": a.stato,
			"retention_started_at": a.iniziata.Format(db.FormatoIstante), "compress_after_months": float64(12),
			"delete_after_months": float64(24), "previous_storage_key": chiave, "byte_size": float64(a.byte),
			"backup_sha256": shaArchivio("b.tar.age"), "backup_captured_at": backupFotoIl.Format(db.FormatoIstante),
		}
		if !reflect.DeepEqual(m, atteso) {
			t.Errorf("riga %d:\n%v\n%v", i, m, atteso)
		}
		if azione := valore(t, pe.d, `SELECT azione FROM eventi_audit WHERE id = ?`, prima+i+1); azione != "repair.photo_retention_deleted" {
			t.Errorf("azione %v", azione)
		}
		i++
	}
	if i != len(attese) {
		t.Errorf("righe d'audit: %d, attese %d", i, len(attese))
	}
	// La busta riaperta e quella nel cestino hanno ancora le foto.
	for _, id := range []int64{riaperta, cestino} {
		if c := conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE busta_id = ?`, id); c != 1 {
			t.Errorf("busta %d: %d foto", id, c)
		}
	}
	// Il secondo giro non trova più niente e non scrive niente.
	s := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl.Add(time.Hour)); err != nil || n != 0 {
		t.Fatalf("secondo giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "secondo giro", s)
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// L'età in giorni del negozio (old_enough?/3, add_months/2): la data d'inizio più i mesi, con il giorno che non c'è
// nel mese di arrivo portato all'ultimo del mese (29 febbraio), contro il giorno di oggi a Roma; il giorno stesso basta.
func TestConservazioneFotoEta(t *testing.T) {
	roma := func(a int, m time.Month, g, h, min int) time.Time {
		l, _ := time.LoadLocation("Europe/Rome")
		return time.Date(a, m, g, h, min, 0, 0, l).UTC()
	}
	for _, c := range []struct {
		nome             string
		iniziata, adesso time.Time
		mesi             int64
		vecchia          bool
	}{
		{"24 mesi esatti", roma(2024, 9, 15, 10, 0), roma(2026, 9, 15, 0, 1), 24, true},
		{"un giorno prima", roma(2024, 9, 15, 10, 0), roma(2026, 9, 14, 23, 59), 24, false},
		{"un anno dopo", roma(2024, 9, 15, 10, 0), roma(2027, 9, 15, 10, 0), 24, true},
		{"29 febbraio più 12 mesi = 28 febbraio", roma(2024, 2, 29, 12, 0), roma(2025, 2, 28, 0, 0), 12, true},
		{"29 febbraio più 12 mesi, il 27", roma(2024, 2, 29, 12, 0), roma(2025, 2, 27, 23, 59), 12, false},
		{"29 febbraio più 24 mesi = 28 febbraio", roma(2024, 2, 29, 12, 0), roma(2026, 2, 28, 9, 0), 24, true},
		{"29 febbraio più 48 mesi = 29 febbraio", roma(2024, 2, 29, 12, 0), roma(2028, 2, 28, 23, 0), 48, false},
		{"29 febbraio più 48 mesi, il 29", roma(2024, 2, 29, 12, 0), roma(2028, 2, 29, 0, 0), 48, true},
		{"31 gennaio più 1 mese = 28 febbraio", roma(2025, 1, 31, 12, 0), roma(2025, 2, 28, 0, 0), 1, true},
		{"31 gennaio più 1 mese, il 27", roma(2025, 1, 31, 12, 0), roma(2025, 2, 27, 0, 0), 1, false},
		{"31 marzo più 1 mese = 30 aprile", roma(2025, 3, 31, 12, 0), roma(2025, 4, 30, 0, 0), 1, true},
		{"dicembre più 1 mese = gennaio", roma(2025, 12, 15, 12, 0), roma(2026, 1, 15, 0, 0), 1, true},
		{"dicembre più 1 mese, il 14 gennaio", roma(2025, 12, 15, 12, 0), roma(2026, 1, 14, 23, 0), 1, false},
		// Mezzanotte e mezza a Roma è già il giorno dopo, anche se in UTC no.
		{"inizio a mezzanotte e mezza di Roma", roma(2024, 9, 15, 0, 30), roma(2026, 9, 15, 0, 30), 24, true},
		{"inizio alle 23:30 di Roma", roma(2024, 9, 14, 23, 30), roma(2026, 9, 14, 0, 0), 24, true},
		{"ora legale di mezzo", roma(2024, 3, 31, 1, 30), roma(2026, 3, 30, 23, 30), 24, false},
		{"120 mesi", roma(2016, 9, 15, 10, 0), roma(2026, 9, 15, 0, 0), 120, true},
		{"120 mesi meno un giorno", roma(2016, 9, 15, 10, 0), roma(2026, 9, 14, 0, 0), 120, false},
	} {
		if got := abbastanzaVecchia(c.iniziata, c.adesso, c.mesi); got != c.vecchia {
			t.Errorf("%s: %v, atteso %v", c.nome, got, c.vecchia)
		}
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// «a leap-day clock reaches its clamped calendar-month anniversary», per la cancellazione: chiusa il 29/02/2024, con
// 24 mesi la foto se ne va il 28/02/2026 e non il 27.
func TestGiroConservazioneFoto29Febbraio(t *testing.T) {
	pe := provaEliminazione(t)
	iniziata := time.Date(2024, 2, 29, 11, 0, 0, 0, time.UTC)
	pe.o.Imposta(time.Date(2026, 2, 27, 9, 0, 0, 0, time.UTC))
	id := crea(t, pe.b, con(modulo(), func(a *Accettazione) { a.CodiceQR, a.DataAccettazione = "QR-BIS", "2024-02-01" })).ID
	k, err := pe.a.Salva([]byte("foto bisestile"))
	if err != nil {
		t.Fatal(err)
	}
	sha, _ := hex.DecodeString(k)
	ts := iniziata.Format(db.FormatoIstante)
	esegui(t, pe.d, `UPDATE buste SET stato = 'consegnata', conservazione_iniziata_il = ?, aggiornato_il = ? WHERE id = ?`, ts, ts, id)
	esegui(t, pe.d, `INSERT INTO foto_buste (busta_id, posizione, chiave, nome_file, byte, sha256, visibile_cliente,
		visibile_artigiano, visibile_oreficeria, creato_il, aggiornato_il) VALUES (?, 1, ?, 'f.png', 14, ?, 1, 0, 0, ?, ?)`, id, k, sha, ts, ts)
	pe.backup(t, "b.tar.age", time.Date(2026, 2, 26, 2, 0, 0, 0, time.UTC))
	if n, err := pe.giroFoto(time.Date(2026, 2, 27, 22, 59, 0, 0, time.UTC)); err != nil || n != 0 { // 23:59 del 27 a Roma
		t.Fatalf("il 27: %d, %v", n, err)
	}
	// L'evento d'audit più recente deve arrivare al 28 (D-110 punto 3: l'età non va oltre l'ultimo evento).
	esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('titolare@esempio.test', 'prova.evento', 'prova', '1', 'ok', ?)`,
		time.Date(2026, 2, 27, 23, 0, 0, 0, time.UTC).Format(db.FormatoIstante))
	if n, err := pe.giroFoto(time.Date(2026, 2, 27, 23, 0, 0, 0, time.UTC)); err != nil || n != 1 { // mezzanotte del 28
		t.Fatalf("il 28: %d, %v", n, err)
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// «a missing or unverifiable backup leaves an eligible photo and object intact», con le regole del registro della 122
// (come l'eliminazione della 139): senza backup, con il backup prima dell'ultima modifica della foto o della busta,
// nello stesso istante, archivio sparito o cambiato, registro illeggibile, verifica nel futuro, copia isolata dopo un
// ripristino: errore, niente toccato. Una cattura nella cartella o via sftp non conta.
func TestGiroConservazioneFotoBackup(t *testing.T) {
	sha := shaArchivio("b.tar.age")
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina, busta int64, foto int64)
		atteso  error
		causa   error
	}{
		{"nessun backup", func(*testing.T, *provaElimina, int64, int64) {}, ErrSenzaBackupVerificato, nil},
		{"solo un backup fallito", func(t *testing.T, pe *provaElimina, _, _ int64) {
			if err := db.RegistraVerificaBackup(ctx, pe.d, db.VerificaBackup{Destinazione: db.DestinazioneChiavetta, Archivio: "/x/b.tar.age",
				SHA256: strings.Repeat("ab", 32), Byte: 10, CatturatoIl: backupFotoIl, VerificatoIl: backupFotoIl.Add(time.Minute), Errore: "rotto"}); err != nil {
				t.Fatal(err)
			}
		}, ErrSenzaBackupVerificato, nil},
		{"solo nella cartella", func(t *testing.T, pe *provaElimina, _, _ int64) {
			p := pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE verifiche_backup SET destinazione = ? WHERE archivio = ?`, db.DestinazioneCartella, p)
		}, ErrSenzaBackupVerificato, nil},
		{"foto modificata dopo il backup", func(t *testing.T, pe *provaElimina, _, foto int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Add(time.Second).Format(db.FormatoIstante), foto)
		}, ErrBackupPrecedente, nil},
		{"busta modificata dopo il backup", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Add(time.Second).Format(db.FormatoIstante), busta)
		}, ErrBackupPrecedente, nil},
		{"backup nello stesso istante della foto", func(t *testing.T, pe *provaElimina, _, foto int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Format(db.FormatoIstante), foto)
		}, ErrBackupPrecedente, nil},
		{"backup prima della chiusura", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.backup(t, "b.tar.age", conservataIl.Add(-time.Hour))
		}, ErrBackupPrecedente, nil},
		{"l'ultimo prima, uno nella cartella dopo", func(t *testing.T, pe *provaElimina, _, foto int64) {
			pe.backup(t, "a.tar.age", backupFotoIl.Add(-time.Hour))
			esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Add(-30*time.Minute).Format(db.FormatoIstante), foto)
			p := pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE verifiche_backup SET destinazione = ? WHERE archivio = ?`, db.DestinazioneCartella, p)
		}, ErrBackupPrecedente, nil},
		{"archivio sparito", func(t *testing.T, pe *provaElimina, _, _ int64) {
			if err := os.Remove(pe.backup(t, "b.tar.age", backupFotoIl)); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, nil},
		{"archivio con un byte diverso", func(t *testing.T, pe *provaElimina, _, _ int64) {
			p := pe.backup(t, "b.tar.age", backupFotoIl)
			b, _ := os.ReadFile(p)
			b[0] ^= 1
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrArchivioCambiato},
		{"registro illeggibile", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `ALTER TABLE verifiche_backup RENAME TO verifiche_backup_via`)
		}, ErrBackupNonVerificabile, nil},
		{"una verifica nel futuro", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE verifiche_backup SET verificato_il = '2999-01-01T00:00:00.000000Z'`)
		}, ErrBackupNonVerificabile, db.ErrOrologioBackup},
		{"copia isolata dopo un ripristino", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			if _, err := db.IsolaRipristino(ctx, pe.d, pe.o, db.Isolamento{Archivio: "b.tar.age", SHA256: sha,
				CatturatoIl: backupFotoIl.Format(db.FormatoIstante)}, nil, nil); err != nil {
				t.Fatal(err)
			}
			pe.o.Imposta(scadeIl.Add(-time.Hour)) // l'isolamento scrive l'audit con l'orologio del negozio
		}, ErrSenzaBackupVerificato, nil},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			busta, foto, _ := pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto da tenere")
			c.prepara(t, pe, busta, foto[0])
			prima := pe.statoFoto(t)
			n, err := pe.giroFoto(scadeIl)
			if n != 0 || !errors.Is(err, c.atteso) || (c.causa != nil && !errors.Is(err, c.causa)) {
				t.Fatalf("giro: %d, %v; atteso %v (%v)", n, err, c.atteso, c.causa)
			}
			var e *ErroreConservazioneFoto
			if !errors.As(err, &e) || e.Genere() != genereConservazione(c.atteso) {
				t.Errorf("genere dell'errore: %v", err)
			}
			if errors.Is(err, db.ErrProvaCambiata) {
				t.Errorf("rifiutata solo dentro la transazione: %v", err)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// Come lo standalone (verifier per ogni foto, :halt al primo :stale): le foto vanno nell'ordine dell'id; quella
// modificata dopo il backup ferma il giro con ErrBackupPrecedente, quelle prima restano cancellate, quelle dopo
// restano. Il giro dopo, con un backup nuovo, finisce il lavoro.
func TestGiroConservazioneFotoSiFermaAllaFotoRecente(t *testing.T) {
	pe := provaEliminazione(t)
	_, foto, _ := pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "prima", "recente", "dopo")
	esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Add(time.Minute).Format(db.FormatoIstante), foto[1])
	pe.backup(t, "b.tar.age", backupFotoIl)
	n, err := pe.giroFoto(scadeIl)
	if n != 1 || !errors.Is(err, ErrBackupPrecedente) {
		t.Fatalf("giro: %d, %v", n, err)
	}
	rimaste := []int64{}
	rr, err := pe.d.Lettura.Query(`SELECT id FROM foto_buste ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	for rr.Next() {
		var id int64
		_ = rr.Scan(&id)
		rimaste = append(rimaste, id)
	}
	_ = rr.Close()
	if !reflect.DeepEqual(rimaste, foto[1:]) {
		t.Errorf("rimaste %v, attese %v", rimaste, foto[1:])
	}
	pe.backup(t, "c.tar.age", backupFotoIl.Add(time.Hour))
	if n, err := pe.giroFoto(scadeIl.Add(time.Hour)); err != nil || n != 2 {
		t.Fatalf("giro dopo il backup nuovo: %d, %v", n, err)
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// Il blocco dopo l'import (D-55, D-110): finché non c'è un backup verificato catturato dopo l'import, il giro non
// cancella niente, non scrive niente e non dà errore (il giorno vale fatto); poi sì. Un segno dell'import illeggibile è
// un errore. Verifica della domanda M (coordinatore, 02/12/2026): una busta importata chiusa ha l'inizio della
// conservazione all'ora dell'import (retention_start del Flask, la migrazione 20260918 dello standalone), quindi anche
// con le foto vecchie di anni non si tocca: il primo giro dopo il passaggio è vuoto.
func TestGiroConservazioneFotoDopoImport(t *testing.T) {
	importatoIl := backupFotoIl.Add(-48 * time.Hour)
	for _, c := range []struct {
		nome     string
		segno    string
		backup   time.Time
		cancella int64
		atteso   error
	}{
		{"import senza backup", importatoIl.Format(db.FormatoIstante), time.Time{}, 0, nil},
		{"backup prima dell'import", importatoIl.Format(db.FormatoIstante), importatoIl.Add(-time.Hour), 0, nil},
		{"backup nello stesso istante dell'import", importatoIl.Format(db.FormatoIstante), importatoIl, 0, nil},
		{"backup dopo l'import", importatoIl.Format(db.FormatoIstante), backupFotoIl, 1, nil},
		{"segno illeggibile", "2026-19-39T29:00:00.000000Z", backupFotoIl, 0, errQualunque},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
			pe.segnoImport(t, c.segno)
			if !c.backup.IsZero() {
				pe.backup(t, "b.tar.age", c.backup)
			}
			prima := pe.statoFoto(t)
			n, err := pe.giroFoto(scadeIl)
			if n != c.cancella || (c.atteso == errQualunque) != (err != nil) || (c.atteso != errQualunque && !errors.Is(err, c.atteso)) {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if c.cancella == 0 {
				pe.fotoUguali(t, c.nome, prima)
			}
		})
	}
	t.Run("verifica M: busta importata chiusa con la conservazione iniziata all'import", func(t *testing.T) {
		pe := provaEliminazione(t)
		vecchia := time.Date(2019, 5, 10, 9, 0, 0, 0, time.UTC)
		busta, _, _ := pe.bustaChiusa(t, "QR-M", "consegnata", istantePer(vecchia), "foto del 2019", "altra foto del 2019")
		// L'import porta retention_started_at all'ora dell'import (mappa.go: conservazione_iniziata_il).
		esegui(t, pe.d, `UPDATE buste SET conservazione_iniziata_il = ? WHERE id = ?`, importatoIl.Format(db.FormatoIstante), busta)
		pe.segnoImport(t, importatoIl.Format(db.FormatoIstante))
		pe.backup(t, "b.tar.age", backupFotoIl)
		for _, adesso := range []time.Time{scadeIl, scadeIl.AddDate(0, 6, 0), importatoIl.AddDate(2, 0, -1)} {
			esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('titolare@esempio.test', 'prova.evento', 'prova', '1', 'ok', ?)`,
				adesso.Add(-time.Hour).Format(db.FormatoIstante))
			prima := pe.statoFoto(t)
			if n, err := pe.giroFoto(adesso); err != nil || n != 0 {
				t.Fatalf("%v: %d, %v", adesso, n, err)
			}
			pe.fotoUguali(t, "verifica M", prima)
		}
		// Ai 24 mesi dall'import se ne vanno.
		adesso := importatoIl.AddDate(2, 0, 0)
		esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('titolare@esempio.test', 'prova.evento', 'prova', '1', 'ok', ?)`,
			adesso.Add(-time.Hour).Format(db.FormatoIstante))
		if n, err := pe.giroFoto(adesso); err != nil || n != 2 {
			t.Fatalf("ai 24 mesi dall'import: %d, %v", n, err)
		}
	})
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// L'orologio (D-110): con l'orologio del negozio avanti più di audit.MargineOrologio rispetto all'evento d'audit più
// recente il giro salta, senza errore e senza scrivere; le righe del lavoro stesso non contano come evento recente.
// D-110 punto 3: con l'orologio avanti di meno del margine l'età si conta dall'evento più recente, non da adesso.
func TestGiroConservazioneFotoOrologioAvanti(t *testing.T) {
	pe := provaEliminazione(t)
	pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
	pe.backup(t, "b.tar.age", backupFotoIl)
	prima := pe.statoFoto(t)
	// L'evento più recente è la creazione (scadeIl − 2h): 32 giorni dopo l'orologio è «avanti».
	if n, err := pe.giroFoto(scadeIl.Add(-2*time.Hour + 32*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("orologio avanti: %d, %v", n, err)
	}
	pe.fotoUguali(t, "orologio avanti", prima)
	// Una riga del lavoro stesso nel futuro non sblocca.
	esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('retention', 'repair.photo_retention_deleted', 'repair', '1', 'ok', ?),
		('retention', 'photo_retention.deletion_skipped', 'photo_retention', 'config', 'skipped', ?)`,
		scadeIl.Add(30*24*time.Hour).Format(db.FormatoIstante), scadeIl.Add(30*24*time.Hour).Format(db.FormatoIstante))
	prima = pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl.Add(-2*time.Hour + 32*24*time.Hour)); err != nil || n != 0 {
		t.Fatalf("orologio avanti con le righe del lavoro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "orologio avanti con le righe del lavoro", prima)
	esegui(t, pe.d, `DELETE FROM eventi_audit WHERE attore = 'retention'`)
	// D-110 punto 3: l'evento più recente è del 14/09 a Roma; adesso il 15/09 non basta.
	esegui(t, pe.d, `UPDATE eventi_audit SET creato_il = ?`, time.Date(2026, 9, 14, 20, 0, 0, 0, time.UTC).Format(db.FormatoIstante))
	prima = pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 0 {
		t.Fatalf("età dall'evento recente: %d, %v", n, err)
	}
	pe.fotoUguali(t, "età dall'evento recente", prima)
	esegui(t, pe.d, `UPDATE eventi_audit SET creato_il = ?`, time.Date(2026, 9, 14, 22, 0, 0, 0, time.UTC).Format(db.FormatoIstante))
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 1 {
		t.Fatalf("evento del 15/09: %d, %v", n, err)
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// D-130 (Stefano, 02/12/2026): con la chiave della cancellazione salvata e rovinata il giro non cancella nessuna foto e
// scrive un avviso nel registro attività (una riga per giro: la pulizia segna il giorno); la pagina e la compressione
// leggono comunque le basi (LeggiConservazioneFoto, 141). La chiave non salvata vale 24 e cancella; una chiave della
// compressione rovinata non ferma la cancellazione.
func TestGiroConservazioneFotoChiaveRovinata(t *testing.T) {
	for _, c := range []struct {
		nome              string
		comprimi, elimina string // "-" = non salvata
		rovinata          bool
		cancella          int64
	}{
		{"non salvate", "-", "-", false, 1},
		{"salvate pulite", "12", "24", false, 1},
		{"salvate «024»", "12", "024", false, 1},
		{"elimina 36", "12", "36", false, 0},
		{"elimina 23", "12", "23", false, 1},
		{"compressione rovinata", "abc", "24", false, 1},
		{"compressione non salvata, elimina 30", "-", "30", false, 0},
		{"elimina testo", "12", "abc", true, 0},
		{"elimina vuota", "12", "", true, 0},
		{"elimina con spazi", "12", " 24", true, 0},
		{"elimina decimale", "12", "24.0", true, 0},
		{"elimina 0", "12", "0", true, 0},
		{"elimina 121", "12", "121", true, 0},
		{"elimina oltre i 64 bit", "12", "99999999999999999999", true, 0},
		{"elimina uguale alla compressione", "24", "24", true, 0},
		{"elimina minore della compressione", "30", "24", true, 0},
		{"elimina minore della base della compressione rovinata", "abc", "6", true, 0},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
			pe.backup(t, "b.tar.age", backupFotoIl)
			for k, v := range map[string]string{ChiaveMesiComprimiFoto: c.comprimi, ChiaveMesiEliminaFoto: c.elimina} {
				if v != "-" {
					esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)`, k, v, istanteProva)
				}
			}
			_, rovinata, err := LeggiConservazioneFotoPerCancellare(ctx, pe.d.Lettura)
			if err != nil || rovinata != c.rovinata {
				t.Fatalf("rovinata %v, %v", rovinata, err)
			}
			prima := pe.statoFoto(t)
			n, err := pe.giroFoto(scadeIl)
			if err != nil || n != c.cancella {
				t.Fatalf("giro: %d, %v", n, err)
			}
			avvisi := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'photo_retention.deletion_skipped' AND attore = 'retention'
				AND risorsa = 'photo_retention' AND id_risorsa = 'config' AND esito = 'skipped' AND ip IS NULL
				AND json_extract(dati, '$.reason') = 'invalid_delete_after_months' AND json_extract(dati, '$.message') = ?`, MsgCancellazioneFotoSospesa)
			if !c.rovinata {
				if avvisi != 0 {
					t.Errorf("avviso senza chiave rovinata")
				}
				return
			}
			if avvisi != 1 || conta(t, pe.d, `SELECT count(*) FROM eventi_audit`) != prima.Audit+1 {
				t.Errorf("avvisi %d", avvisi)
			}
			prima.Audit++
			pe.fotoUguali(t, c.nome, prima)
			// La pagina legge ancora come lo standalone (le basi).
			if s, err := LeggiConservazioneFoto(ctx, pe.d.Lettura); err != nil || s != (ConservazioneFoto{12, 24}) {
				t.Errorf("lettura della pagina: %+v, %v", s, err)
			}
		})
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// D-130: se l'avviso della chiave rovinata non si può scrivere, il giro dà l'errore (la pulizia riprova al giro dopo,
// il giorno non vale fatto) e non cancella niente.
func TestGiroConservazioneFotoAvvisoNonScritto(t *testing.T) {
	pe := provaEliminazione(t)
	pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
	pe.backup(t, "b.tar.age", backupFotoIl)
	esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
	esegui(t, pe.d, `CREATE TRIGGER no_avviso BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'photo_retention.deletion_skipped'
		BEGIN SELECT RAISE(ABORT, 'avviso rifiutato'); END`)
	prima := pe.statoFoto(t)
	n, err := pe.giroFoto(scadeIl)
	if n != 0 || err == nil || !strings.Contains(err.Error(), "avviso rifiutato") {
		t.Fatalf("giro: %d, %v", n, err)
	}
	var e *ErroreConservazioneFoto
	if !errors.As(err, &e) || e.Genere() != "database" {
		t.Errorf("genere: %v", err)
	}
	pe.fotoUguali(t, "avviso non scritto", prima)
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// «the immediate mutation recheck»: fra la prova del backup e la transazione di una foto (il gancio
// primaDellaFotoConservata) la busta o la foto cambiano. Riaperta, nel cestino, foto tolta o sostituita, soglie cambiate
// o rovinate: la foto resta e il giro va avanti senza errore (:skipped). Foto o busta modificate dopo il backup, un
// import arrivato dopo il backup: ErrBackupPrecedente (:stale_backup). Un backup nuovo, l'archivio tolto: la prova
// non vale più, ErrBackupNonVerificabile con db.ErrProvaCambiata. In tutti i casi niente cambia.
func TestGiroConservazioneFotoCambiaNelFrattempo(t *testing.T) {
	dopo := backupFotoIl.Add(time.Minute).Format(db.FormatoIstante)
	for _, c := range []struct {
		nome   string
		cambia func(t *testing.T, pe *provaElimina, busta, foto int64)
		atteso error
		causa  error
	}{
		{"busta riaperta", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET stato = 'in_lavorazione', conservazione_iniziata_il = NULL WHERE id = ?`, busta)
		}, nil, nil},
		{"busta riaperta con l'orologio rimasto", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET stato = 'in_lavorazione' WHERE id = ?`, busta)
		}, nil, nil},
		{"orologio azzerato", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET conservazione_iniziata_il = NULL WHERE id = ?`, busta)
		}, nil, nil},
		{"busta nel cestino", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET cancellata_il = ? WHERE id = ?`, scadeIl.Format(db.FormatoIstante), busta)
		}, nil, nil},
		{"foto tolta", func(t *testing.T, pe *provaElimina, _, foto int64) {
			esegui(t, pe.d, `DELETE FROM foto_buste WHERE id = ?`, foto)
		}, nil, nil},
		{"foto sostituita", func(t *testing.T, pe *provaElimina, _, foto int64) {
			k, err := pe.a.Salva([]byte("un'altra foto"))
			if err != nil {
				t.Fatal(err)
			}
			sha, _ := hex.DecodeString(k)
			esegui(t, pe.d, `UPDATE foto_buste SET chiave = ?, sha256 = ? WHERE id = ?`, k, sha, foto)
		}, nil, nil},
		{"foto spostata su un'altra busta", func(t *testing.T, pe *provaElimina, _, foto int64) {
			altra := crea(t, pe.b, con(modulo(), func(a *Accettazione) { a.CodiceQR, a.DataAccettazione = "QR-ALTRA", "2024-09-01" })).ID
			esegui(t, pe.d, `UPDATE buste SET stato = 'consegnata', conservazione_iniziata_il = ?, aggiornato_il = ? WHERE id = ?`,
				conservataIl.Format(db.FormatoIstante), conservataIl.Format(db.FormatoIstante), altra)
			esegui(t, pe.d, `UPDATE foto_buste SET busta_id = ? WHERE id = ?`, altra, foto)
		}, nil, nil},
		{"soglie cambiate", func(t *testing.T, pe *provaElimina, _, _ int64) {
			esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, '18', ?), (?, '30', ?)`,
				ChiaveMesiComprimiFoto, istanteProva, ChiaveMesiEliminaFoto, istanteProva)
		}, nil, nil},
		{"chiave della cancellazione rovinata", func(t *testing.T, pe *provaElimina, _, _ int64) {
			esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'x', ?)`, ChiaveMesiEliminaFoto, istanteProva)
		}, nil, nil},
		// D-110 dentro la transazione: l'orologio del negozio salta avanti di 32 giorni fra la prova e la transazione.
		{"orologio avanti nel frattempo", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.o.Imposta(scadeIl.Add(32 * 24 * time.Hour))
		}, nil, nil},
		{"conservazione iniziata dopo", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET conservazione_iniziata_il = ? WHERE id = ?`, conservataIl.Add(48*time.Hour).Format(db.FormatoIstante), busta)
		}, nil, nil},
		{"foto modificata dopo il backup", func(t *testing.T, pe *provaElimina, _, foto int64) {
			esegui(t, pe.d, `UPDATE foto_buste SET visibile_cliente = 0, aggiornato_il = ? WHERE id = ?`, dopo, foto)
		}, ErrBackupPrecedente, nil},
		{"busta modificata dopo il backup", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET aggiornato_il = ? WHERE id = ?`, dopo, busta)
		}, ErrBackupPrecedente, nil},
		{"import arrivato dopo il backup", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.segnoImport(t, dopo)
		}, ErrBackupPrecedente, nil},
		{"segno dell'import illeggibile", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.segnoImport(t, "2026-19-39T29:00:00.000000Z")
		}, ErrBackupNonVerificabile, nil},
		{"backup nuovo", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.backup(t, "c.tar.age", backupFotoIl.Add(time.Hour))
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
		{"archivio tolto", func(t *testing.T, pe *provaElimina, _, _ int64) {
			if err := os.Remove(pe.chiavetta + "/b.tar.age"); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			busta, foto, _ := pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
			pe.backup(t, "b.tar.age", backupFotoIl)
			var prima statoFoto
			chiamate := 0
			pe.b.primaDellaFotoConservata = func(f int64) {
				chiamate++
				if f != foto[0] {
					t.Errorf("foto %d", f)
				}
				c.cambia(t, pe, busta, foto[0])
				prima = pe.statoFoto(t)
			}
			n, err := pe.giroFoto(scadeIl)
			if chiamate != 1 {
				t.Fatalf("gancio chiamato %d volte", chiamate)
			}
			if n != 0 || !errors.Is(err, c.atteso) || (c.atteso == nil && err != nil) || (c.causa != nil && !errors.Is(err, c.causa)) {
				t.Fatalf("giro: %d, %v; atteso %v (%v)", n, err, c.atteso, c.causa)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// Tutto o niente: un guasto prima del commit, un audit rifiutato o una cancellazione della riga rifiutata lasciano la
// foto, il file e la coda come erano, e il giro dà l'errore. Senza la pulizia dei media (o con quella di un altro
// archivio) il giro rifiuta prima di guardare le foto.
func TestGiroConservazioneFotoTuttoONiente(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
	}{
		{"guasto prima del commit", func(t *testing.T, pe *provaElimina) {
			pe.b.primaDelCommit = func(*sql.Tx) error { return errors.New("guasto inventato") }
		}},
		{"audit rifiutato", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.photo_retention_deleted'
				BEGIN SELECT RAISE(ABORT, 'audit rifiutato'); END`)
		}},
		{"cancellazione rifiutata", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_foto BEFORE DELETE ON foto_buste BEGIN SELECT RAISE(ABORT, 'foto rifiutata'); END`)
		}},
		{"coda rifiutata", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_coda BEFORE INSERT ON cancellazioni_media BEGIN SELECT RAISE(ABORT, 'coda rifiutata'); END`)
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
			pe.backup(t, "b.tar.age", backupFotoIl)
			c.prepara(t, pe)
			prima := pe.statoFoto(t)
			n, err := pe.giroFoto(scadeIl)
			if n != 0 || err == nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
	t.Run("senza la pulizia", func(t *testing.T) {
		pe := provaEliminazione(t)
		pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "foto vecchia")
		pe.backup(t, "b.tar.age", backupFotoIl)
		prima := pe.statoFoto(t)
		pe.b.pulizia = nil
		if _, err := pe.giroFoto(scadeIl); !errors.Is(err, ErrSenzaCodaMedia) {
			t.Fatalf("senza pulizia: %v", err)
		}
		pe.b.ConPulizia(media.NuovaPulizia(pe.d, media.Nuovo(t.TempDir()), nil))
		if _, err := pe.giroFoto(scadeIl); !errors.Is(err, ErrSenzaCodaMedia) {
			t.Fatalf("pulizia di un altro archivio: %v", err)
		}
		pe.fotoUguali(t, "senza pulizia", prima)
	})
}

// Voce RIP-S-55, in parte.
// inventario: OPS-17
// «sale and sealed revision photos survive» e «the cleaner removes a shared object only after its final reference
// disappears»: un file che usa anche un'altra riga (qui il logo del negozio e un documento storico, colonne di
// media.Riferimenti) resta nell'archivio; la riga della foto scaduta se ne va lo stesso e la coda si svuota.
func TestGiroConservazioneFotoFileCondivisi(t *testing.T) {
	pe := provaEliminazione(t)
	_, _, chiavi := pe.bustaChiusa(t, "QR-142", "consegnata", istantePer(conservataIl), "logo", "documento", "sola")
	ts := conservataIl.Format(db.FormatoIstante)
	for i, q := range []string{
		`INSERT INTO immagini_negozio (tipo, chiave, nome_file, tipo_mime, byte, sha256, importata_il) VALUES ('logo', ?1, 'logo.png', 'image/png', 4, ?2, ?3)`,
		`INSERT INTO documenti_storici (nome_file_flask, chiave, byte, sha256, creato_il) VALUES ('doc.pdf', ?1, 9, ?2, ?3)`,
	} {
		sha, _ := hex.DecodeString(chiavi[i])
		esegui(t, pe.d, q, chiavi[i], sha, ts)
	}
	pe.backup(t, "b.tar.age", backupFotoIl)
	n, err := pe.giroFoto(scadeIl)
	if err != nil || n != 3 {
		t.Fatalf("giro: %d, %v", n, err)
	}
	var restano []string
	ee, err := os.ReadDir(pe.media)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ee {
		restano = append(restano, e.Name())
	}
	atteso := []string{chiavi[0], chiavi[1]}
	sort.Strings(atteso)
	if !reflect.DeepEqual(restano, atteso) {
		t.Errorf("file rimasti %v, attesi %v", restano, atteso)
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); c != 0 {
		t.Errorf("coda: %d", c)
	}
}
