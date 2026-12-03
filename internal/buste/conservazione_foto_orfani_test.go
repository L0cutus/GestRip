package buste

import (
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// I file orfani (slice 144, orphan_candidates/0, process_orphans/4 e queue_orphan/3 di PhotoRetention.run/1 dello
// standalone): un file dell'archivio che nessuna riga usa e che non è in coda va in coda solo con un backup verificato
// catturato dopo il file (mtime e ctime, più un secondo, al secondo intero per eccesso), con i blocchi del giro della conservazione.
//
// Le ore dei file sono quelle vere del sistema, come il registro dei backup: i backup di questi test sono catturati
// «adesso» (orologio vero), dopo la soglia di ogni file (backupDopoIFile aspetta il secondo dopo). L'orologio del negozio
// resta quello finto delle altre prove della conservazione (settembre 2026).

// orfano salva contenuto nell'archivio senza nessuna riga che lo usi e ne dà la chiave.
func (pe *provaElimina) orfano(t *testing.T, contenuto string) string {
	t.Helper()
	k, err := pe.a.Salva([]byte(contenuto))
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// adessoVero è l'ora del sistema al microsecondo (la precisione del registro).
func adessoVero() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// backupVero scrive un archivio finto sulla «chiavetta» e la sua riga 'ok' nel registro, catturata e verificata
// all'istante c (che non deve essere nel futuro dell'orologio vero).
func (pe *provaElimina) backupVero(t *testing.T, nome string, c time.Time) string {
	t.Helper()
	p := pe.backup(t, nome, c)
	esegui(t, pe.d, `UPDATE verifiche_backup SET verificato_il = catturato_il WHERE archivio = ?`, p)
	return p
}

// sogliaDeiFile è la soglia più alta fra gli oggetti dell'archivio.
func (pe *provaElimina) sogliaDeiFile(t *testing.T) time.Time {
	t.Helper()
	oo, err := pe.a.Oggetti()
	if err != nil {
		t.Fatal(err)
	}
	var s time.Time
	for _, o := range oo {
		if o.SogliaBackup().After(s) {
			s = o.SogliaBackup()
		}
	}
	return s
}

// aspettaLeSoglie aspetta che l'orologio vero passi la soglia di ogni file (altrimenti la prova dice «nel futuro»).
func (pe *provaElimina) aspettaLeSoglie(t *testing.T) {
	t.Helper()
	s := pe.sogliaDeiFile(t)
	for !adessoVero().After(s) {
		time.Sleep(5 * time.Millisecond)
	}
}

// backupDopoIFile registra un backup catturato adesso (orologio vero), strettamente dopo la soglia di ogni file
// dell'archivio, e ne dà l'ora di cattura.
func (pe *provaElimina) backupDopoIFile(t *testing.T, nome string) time.Time {
	t.Helper()
	pe.aspettaLeSoglie(t)
	c := adessoVero()
	pe.backupVero(t, nome, c)
	return c
}

// usaOgniRiferimento scrive, per ogni colonna di media.Riferimenti, un file e una riga che lo nomina (la busta busta,
// una vendita e la sua revisione inventate). Una colonna nuova in media.Riferimenti va aggiunta qui.
func (pe *provaElimina) usaOgniRiferimento(t *testing.T, busta int64) map[media.Riferimento]string {
	t.Helper()
	ist := scadeIl.Add(-3 * time.Hour).Format(db.FormatoIstante)
	sha0 := make([]byte, 32)
	esegui(t, pe.d, `INSERT INTO vendite (id, data_vendita, canale, descrizione, acquirente_nome, creato_il, aggiornato_il)
		VALUES (1, '2026-09-14', 'Sito', 'orologio', 'Acquirente Prova', ?1, ?1)`, ist)
	esegui(t, pe.d, `INSERT INTO revisioni_vendite (id, vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita, canale,
		descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
		VALUES (1, 1, 1, 2026, 1, '2026-09-14', 'Sito', 'orologio', 24, '2026-09-14', '2028-09-14', 'Acquirente Prova',
		'Negozio Prova', '24 mesi', ?1, ?2, ?2, ?2)`, sha0, ist)
	m := map[media.Riferimento]string{}
	for _, r := range media.Riferimenti {
		k := pe.orfano(t, "usato da "+r.Tabella+"."+r.Colonna)
		pe.usa(t, r, k, busta)
		m[r] = k
	}
	return m
}

// usa scrive una riga che nomina k nella colonna r (la busta busta; la vendita e la revisione 1).
func (pe *provaElimina) usa(t *testing.T, r media.Riferimento, k string, busta int64) {
	t.Helper()
	sha, err := hex.DecodeString(k)
	if err != nil {
		t.Fatal(err)
	}
	ist := scadeIl.Add(-3 * time.Hour).Format(db.FormatoIstante)
	switch r {
	case media.Riferimento{Tabella: "foto_buste", Colonna: "chiave"}:
		esegui(t, pe.d, `INSERT INTO foto_buste (busta_id, posizione, chiave, nome_file, byte, sha256, visibile_cliente, visibile_artigiano,
			visibile_oreficeria, creato_il, aggiornato_il) VALUES (?1, (SELECT coalesce(max(posizione), 0) + 1 FROM foto_buste WHERE busta_id = ?1),
			?2, 'a.jpg', 10, ?3, 1, 1, 1, ?4, ?4)`, busta, k, sha, ist)
	case media.Riferimento{Tabella: "buste", Colonna: "firma_chiave"}:
		esegui(t, pe.d, `UPDATE buste SET firma_chiave = ?1, firma_byte = 10, firma_il = ?2 WHERE id = ?3`, k, ist, busta)
	case media.Riferimento{Tabella: "eventi_firma_consegna", Colonna: "chiave"}:
		esegui(t, pe.d, `INSERT INTO eventi_firma_consegna (busta_id, evento, chiave, avvenuto_il, creato_il, aggiornato_il)
			VALUES (?1, 'reset', ?2, ?3, ?3, ?3)`, busta, k, ist)
	case media.Riferimento{Tabella: "foto_vendite", Colonna: "chiave"}:
		esegui(t, pe.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
			VALUES (1, (SELECT coalesce(max(posizione), 0) + 1 FROM foto_vendite WHERE vendita_id = 1), ?1, 'a.jpg', 'image/jpeg', 10, ?2, ?3)`, k, sha, ist)
	case media.Riferimento{Tabella: "foto_revisioni_vendite", Colonna: "chiave"}:
		esegui(t, pe.d, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
			VALUES (1, (SELECT coalesce(max(posizione), 0) + 1 FROM foto_revisioni_vendite WHERE revisione_vendita_id = 1), ?1, 'a.jpg',
			'image/jpeg', 10, ?2, ?3)`, k, sha, ist)
	case media.Riferimento{Tabella: "documenti_storici", Colonna: "chiave"}:
		esegui(t, pe.d, `INSERT INTO documenti_storici (nome_file_flask, chiave, byte, sha256, creato_il) VALUES (?1, ?1, 10, ?2, ?3)`, k, sha, ist)
	case media.Riferimento{Tabella: "immagini_negozio", Colonna: "chiave"}:
		esegui(t, pe.d, `INSERT INTO immagini_negozio (tipo, chiave, nome_file, tipo_mime, byte, sha256, importata_il)
			VALUES ((SELECT CASE count(*) WHEN 0 THEN 'logo' WHEN 1 THEN 'icon_192' ELSE 'icon_512' END FROM immagini_negozio),
			?1, 'logo.png', 'image/png', 10, ?2, ?3)`, k, sha, ist)
	default:
		t.Fatalf("manca in questo test la riga che usa %s.%s", r.Tabella, r.Colonna)
	}
}

// accodaAMano mette k in coda come farebbe un'altra operazione.
func (pe *provaElimina) accodaAMano(t *testing.T, k string) {
	t.Helper()
	tx, err := pe.d.Scrittura.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := media.Accoda(ctx, tx, []string{k}, scadeIl.Add(-time.Hour)); err != nil {
		_ = tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

// righeOrfani sono le righe media.orphan_queued: id della risorsa e dati, nell'ordine.
func (pe *provaElimina) righeOrfani(t *testing.T) ([]string, []map[string]any) {
	t.Helper()
	rr, err := pe.d.Lettura.Query(`SELECT attore, risorsa, id_risorsa, esito, ip, dati FROM eventi_audit WHERE azione = 'media.orphan_queued' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var chiavi []string
	var dati []map[string]any
	for rr.Next() {
		var attore, risorsa, id, esito, j string
		var ip sql.NullString
		if err := rr.Scan(&attore, &risorsa, &id, &esito, &ip, &j); err != nil {
			t.Fatal(err)
		}
		if attore != "retention" || risorsa != "media_object" || esito != "ok" || ip.Valid {
			t.Errorf("riga dell'orfano %s: attore %q, risorsa %q, esito %q, ip %v", id, attore, risorsa, esito, ip)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(j), &m); err != nil {
			t.Fatal(err)
		}
		chiavi, dati = append(chiavi, id), append(dati, m)
	}
	if err := rr.Err(); err != nil {
		t.Fatal(err)
	}
	return chiavi, dati
}

// presenteIn dice se il nome n c'è nella cartella media.
func (pe *provaElimina) presenteIn(t *testing.T, n string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(pe.media, n))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return err == nil
}

// modificatoIl è modified_at dello standalone per il file k: l'ora di modifica al secondo intero più 999 999 µs.
func (pe *provaElimina) modificatoIl(t *testing.T, k string) string {
	t.Helper()
	fi, err := os.Lstat(filepath.Join(pe.media, k))
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime().UTC().Truncate(time.Second).Add(time.Second - time.Microsecond).Format(db.FormatoIstante)
}

// inventario: RIP-S-55, RIP-S-57, RIP-S-32
// Il giro mette in coda i file che nessuna riga usa, con un backup verificato catturato dopo: il file di una foto tolta
// dalla scheda (RIP-S-32: RimuoviFoto toglie solo la riga) e quello di un caricamento la cui riga non c'è. Una riga
// media.orphan_queued per file (nell'ordine del nome, con i dati dello standalone); la coda poi li toglie. Restano: i file
// usati da ognuna delle colonne di media.Riferimenti, quello già in coda (che la coda toglie, senza una riga dell'orfano),
// e ciò che non è un oggetto (un nome che non è una chiave, una cartella, un link, un file vuoto, un temporaneo). Il giro
// dopo non fa niente.
func TestGiroOrfaniInCoda(t *testing.T) {
	pe := provaEliminazione(t)
	busta, foto, chiavi := pe.bustaChiusa(t, "QR-144", "consegnata", nil, "foto tolta dalla scheda", "foto che resta")
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	if err := pe.b.RimuoviFoto(ctx, busta, foto[0], chi); err != nil {
		t.Fatal(err)
	}
	tolta := chiavi[0]
	senzaRiga := pe.orfano(t, "caricamento la cui riga non si è scritta")
	usati := pe.usaOgniRiferimento(t, busta)
	gia := pe.orfano(t, "già in coda")
	pe.accodaAMano(t, gia)
	link := hex.EncodeToString(make([]byte, 32))
	vuoto := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	cartella := "ab" + link[2:]
	for _, f := range []func() error{
		func() error {
			return os.WriteFile(filepath.Join(pe.media, "leggimi.txt"), []byte("non una chiave"), 0o400)
		},
		func() error { return os.Mkdir(filepath.Join(pe.media, cartella), 0o700) },
		func() error { return os.Symlink(filepath.Join(pe.media, senzaRiga), filepath.Join(pe.media, link)) },
		func() error { return os.WriteFile(filepath.Join(pe.media, vuoto), nil, 0o400) },
	} {
		if err := f(); err != nil {
			t.Fatal(err)
		}
	}
	attesi := []string{tolta, senzaRiga}
	slices.Sort(attesi)
	modificati := []string{pe.modificatoIl(t, attesi[0]), pe.modificatoIl(t, attesi[1])}
	c := pe.backupDopoIFile(t, "b.tar.age")
	n, err := pe.giroFoto(scadeIl)
	if err != nil || n != 2 {
		t.Fatalf("giro: %d, %v", n, err)
	}
	k, dati := pe.righeOrfani(t)
	if !reflect.DeepEqual(k, attesi) {
		t.Fatalf("orfani in coda %v, attesi %v", k, attesi)
	}
	for i, d := range dati {
		voluti := map[string]any{"byte_size": float64(len(map[string]string{tolta: "foto tolta dalla scheda", senzaRiga: "caricamento la cui riga non si è scritta"}[k[i]])),
			"modified_at": modificati[i], "backup_sha256": shaArchivio("b.tar.age"), "backup_captured_at": c.Format(db.FormatoIstante)}
		if !reflect.DeepEqual(d, voluti) {
			t.Errorf("dati di %s: %v, voluti %v", k[i], d, voluti)
		}
	}
	for _, x := range []string{tolta, senzaRiga, gia} {
		if pe.presenteIn(t, x) {
			t.Errorf("il file %s è rimasto", x)
		}
	}
	for r, x := range usati {
		if !pe.presenteIn(t, x) {
			t.Errorf("cancellato il file usato da %s.%s", r.Tabella, r.Colonna)
		}
	}
	for _, x := range []string{chiavi[1], "leggimi.txt", cartella, link, vuoto} {
		if !pe.presenteIn(t, x) {
			t.Errorf("toccato %s, che non è un orfano", x)
		}
	}
	if q := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); q != 0 {
		t.Errorf("coda con %d righe, attesa vuota", q)
	}
	prima := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 0 {
		t.Fatalf("secondo giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "secondo giro", prima)
}

// inventario: RIP-S-55
// Senza un backup buono niente va in coda (verify_after/1 per ogni orfano): nessun backup, solo fallito o nella cartella,
// catturato prima del file o nello stesso secondo, il file toccato dopo il backup (il ctime: lo standalone guarda solo
// l'mtime), archivio sparito o cambiato, una verifica nel futuro, la copia isolata dopo un ripristino. Errore col suo
// genere, niente toccato.
func TestGiroOrfaniBackup(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
		atteso  error
		causa   error
	}{
		{"nessun backup", func(t *testing.T, pe *provaElimina) { pe.orfano(t, "orfano") }, ErrSenzaBackupVerificato, nil},
		{"solo un backup fallito", func(t *testing.T, pe *provaElimina) {
			pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			esegui(t, pe.d, `UPDATE verifiche_backup SET esito = 'fallita', errore = 'rotto'`)
		}, ErrSenzaBackupVerificato, nil},
		{"solo nella cartella", func(t *testing.T, pe *provaElimina) {
			pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			esegui(t, pe.d, `UPDATE verifiche_backup SET destinazione = ?`, db.DestinazioneCartella)
		}, ErrSenzaBackupVerificato, nil},
		{"backup prima del file", func(t *testing.T, pe *provaElimina) {
			pe.backupVero(t, "b.tar.age", adessoVero())
			pe.orfano(t, "orfano")
		}, ErrBackupPrecedente, nil},
		{"backup nello stesso secondo del file", func(t *testing.T, pe *provaElimina) {
			for i := 0; ; i++ {
				k := pe.orfano(t, fmt.Sprintf("orfano %d", i))
				o, _ := pe.a.Oggetto(k)
				c := adessoVero()
				if c.After(o.Cambiato) && c.After(o.Modificato) && c.Truncate(time.Second).Equal(o.Cambiato.Truncate(time.Second)) {
					pe.backupVero(t, "b.tar.age", c)
					return
				}
				if err := os.Remove(filepath.Join(pe.media, k)); err != nil {
					t.Fatal(err)
				}
				if i > 20 {
					t.Fatal("mai nello stesso secondo")
				}
			}
		}, ErrBackupPrecedente, nil},
		{"file toccato dopo il backup", func(t *testing.T, pe *provaElimina) {
			k := pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			vecchio := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(filepath.Join(pe.media, k), vecchio, vecchio); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupPrecedente, nil},
		{"archivio sparito", func(t *testing.T, pe *provaElimina) {
			pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			if err := os.Remove(filepath.Join(pe.chiavetta, "b.tar.age")); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, nil},
		{"archivio con un byte diverso", func(t *testing.T, pe *provaElimina) {
			pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			p := filepath.Join(pe.chiavetta, "b.tar.age")
			b, _ := os.ReadFile(p)
			b[0] ^= 1
			if err := os.WriteFile(p, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrArchivioCambiato},
		{"una verifica nel futuro", func(t *testing.T, pe *provaElimina) {
			pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			esegui(t, pe.d, `UPDATE verifiche_backup SET verificato_il = '2999-01-01T00:00:00.000000Z'`)
		}, ErrBackupNonVerificabile, db.ErrOrologioBackup},
		{"copia isolata dopo un ripristino", func(t *testing.T, pe *provaElimina) {
			pe.orfano(t, "orfano")
			c := pe.backupDopoIFile(t, "b.tar.age")
			if _, err := db.IsolaRipristino(ctx, pe.d, pe.o, db.Isolamento{Archivio: "b.tar.age", SHA256: shaArchivio("b.tar.age"),
				CatturatoIl: c.Format(db.FormatoIstante)}, nil, nil); err != nil {
				t.Fatal(err)
			}
		}, ErrSenzaBackupVerificato, nil},
	} {
		t.Run(c.nome, func(t *testing.T) {
			t.Parallel()
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			c.prepara(t, pe)
			pe.aspettaLeSoglie(t)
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
				t.Errorf("rifiutato solo dentro la transazione: %v", err)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// orfaniInOrdine crea un orfano «vecchio» e, dopo un backup, uno «recente» con la chiave prima o dopo nell'ordine dei
// nomi. Dà le due chiavi.
func (pe *provaElimina) orfaniInOrdine(t *testing.T, recentePrima bool) (vecchio, recente string) {
	t.Helper()
	vecchio = pe.orfano(t, "orfano vecchio")
	pe.backupDopoIFile(t, "a.tar.age")
	for i := 0; ; i++ {
		k := pe.orfano(t, fmt.Sprintf("orfano recente %d", i))
		if (k < vecchio) == recentePrima {
			return vecchio, k
		}
		if err := os.Remove(filepath.Join(pe.media, k)); err != nil {
			t.Fatal(err)
		}
	}
}

// inventario: RIP-S-55
// Come lo standalone (:halt al primo :stale): gli orfani vanno nell'ordine del nome, e quello più recente del backup
// ferma il giro con ErrBackupPrecedente; quelli prima restano in coda (e la coda li toglie), quelli dopo restano. Il
// giro dopo, con un backup nuovo, finisce il lavoro.
func TestGiroOrfaniSiFermaAlFileRecente(t *testing.T) {
	for _, recentePrima := range []bool{false, true} {
		t.Run(fmt.Sprintf("recente prima %v", recentePrima), func(t *testing.T) {
			t.Parallel()
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			vecchio, recente := pe.orfaniInOrdine(t, recentePrima)
			n, err := pe.giroFoto(scadeIl)
			voluti := int64(1)
			if recentePrima {
				voluti = 0
			}
			if n != voluti || !errors.Is(err, ErrBackupPrecedente) {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if pe.presenteIn(t, vecchio) == !recentePrima || !pe.presenteIn(t, recente) {
				t.Errorf("vecchio presente %v, recente presente %v", pe.presenteIn(t, vecchio), pe.presenteIn(t, recente))
			}
			pe.backupDopoIFile(t, "b.tar.age")
			if n, err := pe.giroFoto(scadeIl.Add(time.Hour)); err != nil || n != 2-voluti {
				t.Fatalf("giro dopo il backup nuovo: %d, %v", n, err)
			}
			if pe.presenteIn(t, vecchio) || pe.presenteIn(t, recente) {
				t.Error("un orfano è rimasto dopo il backup nuovo")
			}
		})
	}
}

// inventario: RIP-S-55, RIP-S-57
// Fra la scelta delle candidate e la transazione (queue_orphan/3 ricontrolla tutto): una riga che lo usa (in ognuna delle
// colonne di media.Riferimenti), messo in coda da un altro, il file sostituito o toccato, l'orologio avanti, la chiave
// della cancellazione rovinata → saltato senza errore e niente in coda per l'orfano; il file tolto → errore «archivio»;
// un backup nuovo o l'archivio tolto → non verificabile; l'import dopo il backup → precede. Mai una riga d'orfano.
func TestGiroOrfaniCambiaNelFrattempo(t *testing.T) {
	type caso struct {
		nome    string
		cambia  func(t *testing.T, pe *provaElimina, k string, busta int64)
		atteso  error
		causa   error
		resta   bool // il file c'è ancora dopo il giro
		inCoda0 bool // la coda è vuota dopo il giro
	}
	casi := []caso{}
	for _, r := range media.Riferimenti {
		casi = append(casi, caso{"una riga lo usa: " + r.Tabella + "." + r.Colonna, func(t *testing.T, pe *provaElimina, k string, busta int64) {
			if r.Tabella == "foto_vendite" || r.Tabella == "foto_revisioni_vendite" {
				ist := scadeIl.Add(-3 * time.Hour).Format(db.FormatoIstante)
				esegui(t, pe.d, `INSERT INTO vendite (id, data_vendita, canale, descrizione, acquirente_nome, creato_il, aggiornato_il)
					VALUES (1, '2026-09-14', 'Sito', 'orologio', 'Acquirente Prova', ?1, ?1)`, ist)
				esegui(t, pe.d, `INSERT INTO revisioni_vendite (id, vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita,
					canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
					hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il)
					VALUES (1, 1, 1, 2026, 1, '2026-09-14', 'Sito', 'orologio', 24, '2026-09-14', '2028-09-14', 'Acquirente Prova',
					'Negozio Prova', '24 mesi', zeroblob(32), ?1, ?1, ?1)`, ist)
			}
			pe.usa(t, r, k, busta)
		}, nil, nil, true, true})
	}
	casi = append(casi,
		caso{"messo in coda da un altro", func(t *testing.T, pe *provaElimina, k string, _ int64) { pe.accodaAMano(t, k) }, nil, nil, false, true},
		caso{"file sostituito", func(t *testing.T, pe *provaElimina, k string, _ int64) {
			if err := os.Remove(filepath.Join(pe.media, k)); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Millisecond)
			pe.orfano(t, "orfano")
		}, nil, nil, true, true},
		caso{"file toccato", func(t *testing.T, pe *provaElimina, k string, _ int64) {
			vecchio := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
			if err := os.Chtimes(filepath.Join(pe.media, k), vecchio, vecchio); err != nil {
				t.Fatal(err)
			}
		}, nil, nil, true, true},
		caso{"orologio avanti", func(t *testing.T, pe *provaElimina, _ string, _ int64) {
			pe.o.Imposta(scadeIl.AddDate(0, 0, 32))
		}, nil, nil, true, true},
		caso{"chiave della cancellazione rovinata", func(t *testing.T, pe *provaElimina, _ string, _ int64) {
			esegui(t, pe.d, `INSERT OR REPLACE INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('photo_retention.delete_after_months', 'tanti', ?)`,
				scadeIl.Format(db.FormatoIstante))
		}, nil, nil, true, true},
		// Dalla 144b (D-134) il file sparito si salta con un avviso (TestGiroOrfaniSaltaIlFileGuasto).
		caso{"file tolto", func(t *testing.T, pe *provaElimina, k string, _ int64) {
			if err := os.Remove(filepath.Join(pe.media, k)); err != nil {
				t.Fatal(err)
			}
		}, nil, nil, false, true},
		caso{"backup nuovo", func(t *testing.T, pe *provaElimina, _ string, _ int64) {
			pe.backupVero(t, "c.tar.age", adessoVero())
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata, true, true},
		caso{"archivio tolto", func(t *testing.T, pe *provaElimina, _ string, _ int64) {
			if err := os.Remove(filepath.Join(pe.chiavetta, "b.tar.age")); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile, db.ErrProvaCambiata, true, true},
		caso{"import dopo il backup", func(t *testing.T, pe *provaElimina, _ string, _ int64) {
			pe.segnoImport(t, adessoVero().Format(db.FormatoIstante))
		}, ErrBackupPrecedente, nil, true, true},
	)
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			t.Parallel()
			pe := provaEliminazione(t)
			busta, _, _ := pe.bustaChiusa(t, "QR-144", "consegnata", nil)
			k := pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			chiamate := 0
			pe.b.primaDellOrfano = func(x string) {
				if x != k {
					t.Errorf("gancio con %s, atteso %s", x, k)
				}
				chiamate++
				c.cambia(t, pe, k, busta)
			}
			n, err := pe.giroFoto(scadeIl)
			if n != 0 || chiamate != 1 || (c.atteso == nil) != (err == nil) || (c.atteso != nil && !errors.Is(err, c.atteso)) ||
				(c.causa != nil && !errors.Is(err, c.causa)) {
				t.Fatalf("giro: %d, %v (gancio %d volte); atteso %v (%v)", n, err, chiamate, c.atteso, c.causa)
			}
			if c.atteso != nil {
				var e *ErroreConservazioneFoto
				if !errors.As(err, &e) || e.Genere() != genereConservazione(c.atteso) {
					t.Errorf("genere dell'errore: %v", err)
				}
			}
			if pe.presenteIn(t, k) != c.resta {
				t.Errorf("file presente %v, atteso %v", pe.presenteIn(t, k), c.resta)
			}
			if q := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); (q == 0) != c.inCoda0 {
				t.Errorf("coda con %d righe", q)
			}
			if r := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'media.orphan_queued'`); r != 0 {
				t.Errorf("%d righe dell'orfano", r)
			}
		})
	}
}

// inventario: RIP-S-55
// Un file con il nome di una chiave ma con un altro contenuto (read_object/1 lo rifiuta) non va in coda: dalla 144b
// (D-134) si salta con un avviso e il giro finisce, invece di fermarsi con il genere «archivio» come lo standalone (gli
// altri casi in TestGiroOrfaniSaltaIlFileGuasto). Una cartella media che non si legge ferma ancora il giro.
func TestGiroOrfaniArchivioGuasto(t *testing.T) {
	t.Run("file guasto", func(t *testing.T) {
		pe := provaEliminazione(t)
		pe.o.Imposta(scadeIl.Add(-time.Hour))
		k := hex.EncodeToString(make([]byte, 32)) // lo SHA-256 di nessun contenuto vero
		if err := os.WriteFile(filepath.Join(pe.media, k), []byte("contenuto di un altro"), 0o400); err != nil {
			t.Fatal(err)
		}
		pe.backupDopoIFile(t, "b.tar.age")
		prima := pe.statoFoto(t)
		if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
			t.Fatalf("giro: %d, %v", n, err)
		}
		prima.Audit++ // l'avviso media.orphan_skipped
		pe.fotoUguali(t, "file guasto", prima)
		if conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'media.orphan_skipped' AND id_risorsa = ?`, k) != 1 {
			t.Error("avviso del file guasto")
		}
	})
	t.Run("righe che usano i file illeggibili", func(t *testing.T) {
		// Se non si sa chi usa i file (qui una tabella di media.Riferimenti che manca), niente va in coda e il giro è
		// un errore: mai «nessuna candidata» in silenzio.
		pe := provaEliminazione(t)
		pe.o.Imposta(scadeIl.Add(-time.Hour))
		k := pe.orfano(t, "orfano")
		pe.backupDopoIFile(t, "b.tar.age")
		esegui(t, pe.d, `DROP TABLE immagini_negozio`)
		n, err := pe.giroFoto(scadeIl)
		var e *ErroreConservazioneFoto
		if n != 0 || err == nil || !errors.As(err, &e) || e.Genere() != "database" {
			t.Fatalf("giro: %d, %v", n, err)
		}
		if !pe.presenteIn(t, k) || conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`) != 0 {
			t.Error("l'orfano è andato in coda")
		}
	})
	t.Run("cartella che non si legge", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("da root la cartella si legge comunque")
		}
		pe := provaEliminazione(t)
		pe.o.Imposta(scadeIl.Add(-time.Hour))
		pe.orfano(t, "orfano")
		pe.backupDopoIFile(t, "b.tar.age")
		if err := os.Chmod(pe.media, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(pe.media, 0o700) })
		n, err := pe.giroFoto(scadeIl)
		var e *ErroreConservazioneFoto
		if n != 0 || !errors.Is(err, ErrArchivioOrfani) || !errors.As(err, &e) || e.Genere() != "archivio" {
			t.Fatalf("giro: %d, %v", n, err)
		}
		if err := os.Chmod(pe.media, 0o700); err != nil {
			t.Fatal(err)
		}
		if q := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); q != 0 {
			t.Errorf("coda con %d righe", q)
		}
	})
}

// inventario: RIP-S-55
// Dopo un import (D-55, D-110, D-128): senza un backup verificato dopo l'import il giro non mette in coda niente e non è
// un errore (il blocco dopo l'import); con il backup dopo l'import sì. L'import nel frattempo è nel caso «import dopo
// il backup» di TestGiroOrfaniCambiaNelFrattempo.
func TestGiroOrfaniDopoImport(t *testing.T) {
	for _, c := range []struct {
		nome   string
		backup string // «prima», «dopo» o «» (nessuno) rispetto all'import
		voluti int64
	}{
		{"import senza backup", "", 0},
		{"backup prima dell'import", "prima", 0},
		{"backup dopo l'import", "dopo", 1},
	} {
		t.Run(c.nome, func(t *testing.T) {
			t.Parallel()
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			k := pe.orfano(t, "orfano")
			if c.backup == "prima" {
				pe.backupDopoIFile(t, "a.tar.age")
			}
			time.Sleep(2 * time.Millisecond)
			pe.segnoImport(t, adessoVero().Format(db.FormatoIstante))
			if c.backup == "dopo" {
				time.Sleep(2 * time.Millisecond)
				pe.backupDopoIFile(t, "b.tar.age")
			}
			prima := pe.statoFoto(t)
			n, err := pe.giroFoto(scadeIl)
			if err != nil || n != c.voluti {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if c.voluti == 0 {
				pe.fotoUguali(t, c.nome, prima)
			} else if pe.presenteIn(t, k) {
				t.Error("l'orfano è rimasto")
			}
		})
	}
}

// inventario: RIP-S-55
// D-130 e gli orfani (dubbio 1 della 144): con la chiave della cancellazione salvata e rovinata il giro scrive l'avviso e
// non mette in coda nessun orfano, senza errore; risalvata buona, l'orfano va in coda.
func TestGiroOrfaniChiaveRovinata(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	k := pe.orfano(t, "orfano")
	pe.backupDopoIFile(t, "b.tar.age")
	esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('photo_retention.delete_after_months', '24 mesi', ?)`,
		scadeIl.Add(-time.Hour).Format(db.FormatoIstante))
	n, err := pe.giroFoto(scadeIl)
	if err != nil || n != 0 || !pe.presenteIn(t, k) {
		t.Fatalf("giro: %d, %v, file presente %v", n, err, pe.presenteIn(t, k))
	}
	if a := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, AzioneCancellazioneFotoSospesa); a != 1 {
		t.Errorf("%d avvisi", a)
	}
	if q := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); q != 0 {
		t.Errorf("coda con %d righe", q)
	}
	esegui(t, pe.d, `UPDATE impostazioni SET valore = '24' WHERE chiave = 'photo_retention.delete_after_months'`)
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 1 || pe.presenteIn(t, k) {
		t.Fatalf("giro con la chiave buona: %d, %v", n, err)
	}
}

// inventario: RIP-S-55
// D-110: con l'orologio del negozio avanti più del margine rispetto all'evento d'audit più recente il giro non mette in
// coda niente (salta, senza errore); le righe media.orphan_queued non contano come evento recente.
func TestGiroOrfaniOrologioAvanti(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	crea(t, pe.b, modulo())
	k := pe.orfano(t, "orfano")
	pe.backupDopoIFile(t, "b.tar.age")
	avanti := scadeIl.AddDate(0, 0, 32)
	esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('retention', 'media.orphan_queued',
		'media_object', ?, 'ok', ?)`, k, avanti.Add(-time.Hour).Format(db.FormatoIstante))
	prima := pe.statoFoto(t)
	if n, err := pe.giroFoto(avanti); err != nil || n != 0 {
		t.Fatalf("giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "orologio avanti", prima)
}

// inventario: RIP-S-55
// Tutto o niente: un guasto prima del commit, l'audit o la coda rifiutati → niente in coda e nessuna riga, il file resta.
func TestGiroOrfaniTuttoONiente(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
	}{
		{"guasto prima del commit", func(t *testing.T, pe *provaElimina) {
			pe.b.primaDelCommit = func(*sql.Tx) error { return errors.New("guasto inventato") }
		}},
		{"audit rifiutato", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'media.orphan_queued'
				BEGIN SELECT RAISE(ABORT, 'audit rifiutato'); END`)
		}},
		{"coda rifiutata", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_coda BEFORE INSERT ON cancellazioni_media BEGIN SELECT RAISE(ABORT, 'coda rifiutata'); END`)
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			t.Parallel()
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			c.prepara(t, pe)
			prima := pe.statoFoto(t)
			if n, err := pe.giroFoto(scadeIl); n != 0 || err == nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// inventario: RIP-S-55
// Le foto prima degli orfani (process_photos/5 poi process_orphans/4), con le candidate scelte prima delle foto: nello
// stesso giro si cancella la foto di 24 mesi (una riga della foto, il file via dalla coda) e va in coda l'orfano (una riga
// sola, la sua: il file della foto cancellata non è un orfano). Se le foto si fermano (una foto più recente del backup),
// gli orfani aspettano.
func TestGiroOrfaniDopoLeFoto(t *testing.T) {
	t.Run("insieme", func(t *testing.T) {
		pe := provaEliminazione(t)
		_, _, chiavi := pe.bustaChiusa(t, "QR-144", "consegnata", istantePer(conservataIl), "foto di 24 mesi")
		k := pe.orfano(t, "orfano")
		pe.backupDopoIFile(t, "b.tar.age")
		if n, err := pe.giroFoto(scadeIl); err != nil || n != 2 {
			t.Fatalf("giro: %d, %v", n, err)
		}
		if got, _ := pe.righeOrfani(t); !reflect.DeepEqual(got, []string{k}) {
			t.Errorf("orfani in coda %v", got)
		}
		if a := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.photo_retention_deleted'`); a != 1 {
			t.Errorf("%d foto cancellate", a)
		}
		if pe.presenteIn(t, k) || pe.presenteIn(t, chiavi[0]) {
			t.Error("un file è rimasto")
		}
	})
	t.Run("le foto si fermano", func(t *testing.T) {
		pe := provaEliminazione(t)
		_, foto, _ := pe.bustaChiusa(t, "QR-144", "consegnata", istantePer(conservataIl), "foto di 24 mesi")
		k := pe.orfano(t, "orfano")
		c := pe.backupDopoIFile(t, "b.tar.age")
		esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, c.Add(time.Microsecond).Format(db.FormatoIstante), foto[0])
		prima := pe.statoFoto(t)
		if n, err := pe.giroFoto(scadeIl); n != 0 || !errors.Is(err, ErrBackupPrecedente) {
			t.Fatalf("giro: %d, %v", n, err)
		}
		pe.fotoUguali(t, "le foto si fermano", prima)
		if !pe.presenteIn(t, k) {
			t.Error("l'orfano è andato via")
		}
	})
}

// inventario: RIP-S-55
// Revisione della 144 (mutazioni R14–R18): un errore delle letture dentro la transazione dell'orfano non vale mai come
// «no» (non rovinata, non usata, non in coda, nessun import): il giro finisce con l'errore, niente va in coda, nessuna
// riga dell'orfano, il file resta. Il più importante: chi usa il file non si sa (una tabella di media.Riferimenti che non
// si legge) → mai in coda.
func TestGiroOrfaniErroriNellaTransazione(t *testing.T) {
	for _, c := range []struct {
		nome, sql string
		coda      string // la tabella vera della coda
	}{
		{"impostazioni illeggibili", `ALTER TABLE impostazioni RENAME TO impostazioni_via`, "cancellazioni_media"},
		{"riferimenti illeggibili", `ALTER TABLE immagini_negozio RENAME TO immagini_negozio_via`, "cancellazioni_media"},
		// La coda diventa una vista che dà errore a ogni lettura ma accetta le scritture (nella tabella vera): così solo
		// InCoda sbaglia, e Accoda riuscirebbe.
		{"coda illeggibile", `ALTER TABLE cancellazioni_media RENAME TO coda_vera;
			CREATE VIEW cancellazioni_media AS SELECT chiave, creato_il FROM coda_vera UNION ALL SELECT json_extract('{', '$'), NULL;
			CREATE TRIGGER coda_scrivibile INSTEAD OF INSERT ON cancellazioni_media
				BEGIN INSERT OR IGNORE INTO coda_vera (chiave, creato_il) VALUES (NEW.chiave, NEW.creato_il); END`, "coda_vera"},
		{"segno dell'import illeggibile", `ALTER TABLE import_standalone RENAME TO import_standalone_via`, "cancellazioni_media"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			t.Parallel()
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			k := pe.orfano(t, "orfano")
			pe.backupDopoIFile(t, "b.tar.age")
			pe.b.primaDellOrfano = func(string) { esegui(t, pe.d, c.sql) }
			n, err := pe.giroFoto(scadeIl)
			if n != 0 || err == nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if q := conta(t, pe.d, `SELECT count(*) FROM `+c.coda); q != 0 {
				t.Errorf("coda con %d righe", q)
			}
			if r := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'media.orphan_queued'`); r != 0 {
				t.Errorf("%d righe dell'orfano", r)
			}
			if !pe.presenteIn(t, k) {
				t.Error("il file è andato via")
			}
		})
	}
	t.Run("segno dell'import illeggibile dopo le foto", func(t *testing.T) {
		// Il segno si rovina nella transazione della foto (prima del suo commit): la lettura dell'import prima degli
		// orfani sbaglia, e anche quella dentro la loro transazione.
		t.Parallel()
		pe := provaEliminazione(t)
		pe.bustaChiusa(t, "QR-144", "consegnata", istantePer(conservataIl), "foto di 24 mesi")
		k := pe.orfano(t, "orfano")
		pe.backupDopoIFile(t, "b.tar.age")
		fatto := false
		pe.b.primaDelCommit = func(tx *sql.Tx) error {
			if fatto {
				return nil
			}
			fatto = true
			_, err := tx.Exec(`ALTER TABLE import_standalone RENAME TO import_standalone_via`)
			return err
		}
		n, err := pe.giroFoto(scadeIl)
		if n != 1 || err == nil {
			t.Fatalf("giro: %d, %v", n, err)
		}
		if r := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'media.orphan_queued'`); r != 0 || !pe.presenteIn(t, k) {
			t.Errorf("orfano in coda: %d righe, file presente %v", r, pe.presenteIn(t, k))
		}
	})
}

// inventario: RIP-S-55
// modified_at dell'audit è l'ora di modifica del file (modified_at dello standalone), non quella di cambio: qui le due
// stanno in secondi diversi (il file toccato con un mtime vecchio, il ctime è di adesso). Revisione della 144, R10.
func TestGiroOrfaniModificatoIl(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	k := pe.orfano(t, "orfano")
	vecchio := time.Date(2025, 6, 7, 8, 9, 10, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(pe.media, k), vecchio, vecchio); err != nil {
		t.Fatal(err)
	}
	if o, _ := pe.a.Oggetto(k); o.Cambiato.Truncate(time.Second).Equal(o.Modificato.Truncate(time.Second)) {
		t.Fatalf("mtime e ctime nello stesso secondo: %+v", o)
	}
	pe.backupDopoIFile(t, "b.tar.age")
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 1 {
		t.Fatalf("giro: %d, %v", n, err)
	}
	_, dati := pe.righeOrfani(t)
	if len(dati) != 1 || dati[0]["modified_at"] != "2025-06-07T08:09:10.999999Z" {
		t.Errorf("dati: %v", dati)
	}
}
