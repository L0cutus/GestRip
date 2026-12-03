package buste

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
)

// La D-134 (Stefano, 02/12/2026; slice 144b, modifica la D-132 e la D-133): una foto che non si comprime perché il suo
// file manca o è rovinato, o perché il processo delle immagini la rifiuta, e un file orfano rovinato o sparito si
// saltano: un avviso nel registro attività (al più uno al giorno del negozio per foto o per file) e il giro va avanti con
// gli altri. Un errore del database, o uno che non riguarda quella foto o quel file (la cartella dell'archivio, i
// permessi, il processo delle immagini che non parte o non ce la fa adesso, il salvataggio, i lucchetti, il backup),
// ferma il giro come prima.

// avvisoSaltato è una riga d'audit di un avviso della D-134.
type avvisoSaltato struct {
	Attore, Risorsa, ID, Esito, Creato string
	IP                                 sql.NullString
	Dati                               map[string]any
}

// avvisiSaltati sono le righe d'audit dell'azione, in ordine.
func (pe *provaElimina) avvisiSaltati(t *testing.T, azione string) []avvisoSaltato {
	t.Helper()
	rr, err := pe.d.Lettura.Query(`SELECT attore, risorsa, id_risorsa, esito, ip, dati, creato_il FROM eventi_audit WHERE azione = ? ORDER BY id`, azione)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var v []avvisoSaltato
	for rr.Next() {
		var a avvisoSaltato
		var j string
		if err := rr.Scan(&a.Attore, &a.Risorsa, &a.ID, &a.Esito, &a.IP, &j, &a.Creato); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(j), &a.Dati); err != nil {
			t.Fatal(err)
		}
		v = append(v, a)
	}
	if err := rr.Err(); err != nil {
		t.Fatal(err)
	}
	return v
}

// guastaIlFile riscrive il file della chiave k con un altro contenuto (il nome resta).
func (pe *provaElimina) guastaIlFile(t *testing.T, k string) {
	t.Helper()
	p := filepath.Join(pe.media, k)
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(fotoJPEG(9)), 0o400); err != nil {
		t.Fatal(err)
	}
}

// togliIlFile toglie il file della chiave k dall'archivio.
func (pe *provaElimina) togliIlFile(t *testing.T, k string) {
	t.Helper()
	if err := os.Remove(filepath.Join(pe.media, k)); err != nil {
		t.Fatal(err)
	}
}

// fotoGuaste prepara, nell'ordine dell'id, la foto guasta (busta «QR-A», 12 mesi), una foto da comprimere (busta «QR-B»,
// 12 mesi) e una da cancellare (busta «QR-C», 24 mesi), con il backup della notte.
type fotoGuaste struct {
	bustaA, fotoA, fotoB, fotoC int64
	chiaveA                     string
}

func (pe *provaElimina) treFoto(t *testing.T, contenutoA string) fotoGuaste {
	t.Helper()
	var g fotoGuaste
	var foto []int64
	var chiavi []string
	g.bustaA, foto, chiavi = pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(iniziata12), contenutoA)
	g.fotoA, g.chiaveA = foto[0], chiavi[0]
	_, foto, _ = pe.bustaChiusa(t, "QR-B", "consegnata", istantePer(iniziata12), fotoJPEG(2))
	g.fotoB = foto[0]
	_, foto, _ = pe.bustaChiusa(t, "QR-C", "consegnata", istantePer(conservataIl), "foto da cancellare")
	g.fotoC = foto[0]
	pe.backup(t, "b.tar.age", backupFotoIl)
	return g
}

// inventario: RIP-S-55
// D-134: la foto da comprimere il cui file manca o è rovinato, o che il processo delle immagini rifiuta (anche perché non
// è una foto di un formato che si riconosce), si salta: la riga e il file restano com'erano, una riga
// photo_retention.compression_skipped (risorsa repair, id della busta, esito skipped, con photo_id, storage_key, reason e
// il testo), e il giro va avanti: la foto dopo si comprime, quella di 24 mesi si cancella. Nello stesso giorno del negozio
// (Roma, anche alle 23:30) i giri dopo non scrivono un altro avviso; il giorno dopo (alle 00:30 di Roma, ancora lo stesso
// giorno in UTC) sì, uno. La foto resta sempre.
func TestGiroConservazioneFotoSaltaLaFotoGuasta(t *testing.T) {
	nonFoto := "non è una foto, ma una foto lunga"
	for _, c := range []struct {
		nome     string
		foto     string
		prepara  func(t *testing.T, pe *provaElimina, k string)
		f        func(ctx context.Context, in []byte) ([]byte, error)
		motivo   string
		chiamate int // chiamate al compressore nel primo giro
		file     bool
	}{
		{"file mancante", fotoJPEG(1), func(t *testing.T, pe *provaElimina, k string) { pe.togliIlFile(t, k) }, nil, "file_missing", 1, false},
		{"file rovinato", fotoJPEG(1), func(t *testing.T, pe *provaElimina, k string) { pe.guastaIlFile(t, k) }, nil, "file_corrupt", 1, true},
		{"rifiutata dal processo delle immagini", fotoJPEG(1), nil, func(_ context.Context, in []byte) ([]byte, error) {
			if bytes.Equal(in, []byte(fotoJPEG(1))) {
				return nil, imaging.ErrImmagine
			}
			return imaging.Comprimi(in)
		}, "image_rejected", 2, true},
		{"non è una foto", nonFoto, nil, nil, "image_rejected", 2, true},
		{"non è una foto, il compressore risponde", nonFoto, nil, func(_ context.Context, in []byte) ([]byte, error) {
			if bytes.Equal(in, []byte(nonFoto)) {
				return []byte("non è una foto"), nil
			}
			return imaging.Comprimi(in)
		}, "image_rejected", 2, true},
		// Revisione: l'ingresso che non è una foto si salta anche se il compressore risponde con una foto vera (la guardia
		// sull'ingresso viene prima di quella sul formato del risultato).
		{"non è una foto, il compressore dà una foto", nonFoto, nil, func(_ context.Context, in []byte) ([]byte, error) {
			if bytes.Equal(in, []byte(nonFoto)) {
				return []byte(fotoGiaPiccola()), nil
			}
			return imaging.Comprimi(in)
		}, "image_rejected", 2, true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			cp.f = c.f
			g := pe.treFoto(t, c.foto)
			if c.prepara != nil {
				c.prepara(t, pe, g.chiaveA)
			}
			rigaA := pe.riga(t, g.fotoA)
			fileA := pe.haFile(g.chiaveA)
			n, err := pe.giroFoto(scadeIl)
			if n != 2 || err != nil || cp.chiamate != c.chiamate {
				t.Fatalf("giro: %d, %v, %d chiamate", n, err, cp.chiamate)
			}
			if !pe.riga(t, g.fotoB).Compressa.Valid {
				t.Error("la foto dopo non si è compressa")
			}
			if conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id = ?`, g.fotoC) != 0 {
				t.Error("la foto di 24 mesi non si è cancellata")
			}
			resta := func(cosa string) {
				t.Helper()
				if r := pe.riga(t, g.fotoA); !reflect.DeepEqual(r, rigaA) {
					t.Errorf("%s: riga della foto saltata cambiata: %+v", cosa, r)
				}
				if pe.haFile(g.chiaveA) != fileA || fileA != c.file {
					t.Errorf("%s: file della foto saltata %v, atteso %v", cosa, pe.haFile(g.chiaveA), c.file)
				}
			}
			resta("primo giro")
			avvisi := pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)
			if len(avvisi) != 1 {
				t.Fatalf("%d avvisi", len(avvisi))
			}
			atteso := avvisoSaltato{Attore: "retention", Risorsa: "repair", ID: strconv.FormatInt(g.bustaA, 10), Esito: "skipped",
				Creato: scadeIl.Format(db.FormatoIstante), Dati: map[string]any{"photo_id": float64(g.fotoA), "storage_key": g.chiaveA,
					"reason": c.motivo, "message": MsgCompressioneFotoSaltata}}
			if !reflect.DeepEqual(avvisi[0], atteso) {
				t.Errorf("avviso\n%+v\natteso\n%+v", avvisi[0], atteso)
			}
			if conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, AzioneOrfanoSaltato) != 0 {
				t.Error("avviso di un orfano")
			}
			roma := time.Date(2026, 9, 15, 23, 30, 0, 0, time.UTC).Add(-2 * time.Hour) // 23:30 di Roma (ora legale)
			for i, adesso := range []time.Time{scadeIl.Add(time.Minute), roma} {
				if n, err := pe.giroFoto(adesso); n != 0 || err != nil {
					t.Fatalf("giro %d dello stesso giorno: %d, %v", i, n, err)
				}
				if a := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)); a != 1 {
					t.Errorf("giro %d dello stesso giorno: %d avvisi", i, a)
				}
			}
			domani := roma.Add(time.Hour) // 00:30 di Roma del 16/09, ancora il 15/09 in UTC
			for i := range 2 {
				if n, err := pe.giroFoto(domani.Add(time.Duration(i) * time.Hour)); n != 0 || err != nil {
					t.Fatalf("giro %d del giorno dopo: %d, %v", i, n, err)
				}
			}
			avvisi = pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)
			if len(avvisi) != 2 || avvisi[1].Creato != domani.Format(db.FormatoIstante) || !reflect.DeepEqual(avvisi[1].Dati, atteso.Dati) {
				t.Errorf("giorno dopo: %+v", avvisi)
			}
			resta("giorno dopo")
		})
	}
}

// inventario: RIP-S-55
// D-134: l'avviso è uno al giorno per foto. Due foto guaste nella stessa busta e una in un'altra: tre avvisi nello stesso
// giro, nessuno in più nello stesso giorno; il giorno dopo tre di nuovo.
func TestGiroConservazioneFotoSaltateUnAvvisoPerFoto(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	busta, foto, chiavi := pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(iniziata12), fotoJPEG(1), fotoJPEG(2))
	altra, fotoAltra, chiaviAltra := pe.bustaChiusa(t, "QR-B", "consegnata", istantePer(iniziata12), fotoJPEG(3))
	pe.backup(t, "b.tar.age", backupFotoIl)
	pe.togliIlFile(t, chiavi[0])
	pe.guastaIlFile(t, chiavi[1])
	pe.togliIlFile(t, chiaviAltra[0])
	for i, adesso := range []time.Time{scadeIl, scadeIl.Add(time.Hour), scadeIl.Add(24 * time.Hour), scadeIl.Add(25 * time.Hour)} {
		if n, err := pe.giroFoto(adesso); n != 0 || err != nil {
			t.Fatalf("giro %d: %d, %v", i, n, err)
		}
	}
	avvisi := pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)
	var visti []string
	for _, a := range avvisi {
		visti = append(visti, a.ID+"/"+strconv.FormatFloat(a.Dati["photo_id"].(float64), 'f', 0, 64)+"/"+a.Dati["reason"].(string))
	}
	b, a := strconv.FormatInt(busta, 10), strconv.FormatInt(altra, 10)
	f := func(id int64) string { return strconv.FormatInt(id, 10) }
	uno := []string{b + "/" + f(foto[0]) + "/file_missing", b + "/" + f(foto[1]) + "/file_corrupt", a + "/" + f(fotoAltra[0]) + "/file_missing"}
	if !reflect.DeepEqual(visti, append(append([]string{}, uno...), uno...)) {
		t.Errorf("avvisi %v", visti)
	}
}

// inventario: RIP-S-55
// D-134, quello che non si salta: un errore che non riguarda la foto (il processo delle immagini che non parte o non ce
// la fa adesso, un risultato di un altro formato, la cartella dell'archivio che non si legge, un file senza il
// permesso di lettura) ferma il giro con il genere «compressione», come prima: niente avviso, le foto dopo restano.
func TestGiroConservazioneFotoNonSaltaGliErroriDelSistema(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina, k string)
		f       func(ctx context.Context, in []byte) ([]byte, error)
		daRoot  bool
	}{
		{"processo delle immagini che non parte", nil, func(context.Context, []byte) ([]byte, error) {
			return nil, &imaging.ErroreRisorse{Causa: imaging.CausaAvvio, Dettaglio: "non partito"}
		}, true},
		{"processo delle immagini fermato dopo il suo tempo", nil, func(context.Context, []byte) ([]byte, error) {
			return nil, &imaging.ErroreRisorse{Causa: imaging.CausaTempo}
		}, true},
		{"processo delle immagini senza memoria", nil, func(context.Context, []byte) ([]byte, error) {
			return nil, &imaging.ErroreRisorse{Causa: imaging.CausaMemoria}
		}, true},
		{"risultato di un altro formato", nil, func(context.Context, []byte) ([]byte, error) { return []byte(fotoGiaPiccola()), nil }, true},
		{"cartella dell'archivio che non si legge", func(t *testing.T, pe *provaElimina, _ string) {
			// Con la chiave della cancellazione rovinata gli orfani non si scelgono (la cartella che non si elenca fermerebbe
			// il giro prima, con il genere «archivio»): così la si incontra alla foto.
			esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
			if err := os.Chmod(pe.media, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(pe.media, 0o700) })
		}, nil, false},
		// Il caso «cartella dell'archivio sparita» della 144b non è più qui: dalla 144b-bis (D-135 aggiornata) la cartella che
		// non c'è vale come archivio vuoto e ferma il giro con l'avviso sull'archivio, senza errore
		// (TestGiroConservazioneFotoCartellaArchivioAssente).
		{"file senza permesso di lettura", func(t *testing.T, pe *provaElimina, k string) {
			if err := os.Chmod(filepath.Join(pe.media, k), 0o000); err != nil {
				t.Fatal(err)
			}
		}, nil, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			if !c.daRoot && os.Geteuid() == 0 {
				t.Skip("da root i permessi non contano")
			}
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			cp.f = c.f
			g := pe.treFoto(t, fotoJPEG(1))
			if c.prepara != nil {
				c.prepara(t, pe, g.chiaveA)
			}
			foto := conta(t, pe.d, `SELECT count(*) FROM foto_buste`)
			righe := conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE compressa_il IS NULL`)
			n, err := pe.giroFoto(scadeIl)
			var e *ErroreConservazioneFoto
			if n != 0 || !errors.Is(err, ErrCompressioneFoto) || !errors.As(err, &e) || e.Genere() != "compressione" {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if a := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione IN (?, ?, 'repair.photo_compressed', 'repair.photo_retention_deleted')`,
				AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato); a != 0 {
				t.Errorf("%d righe d'audit di foto o avvisi", a)
			}
			if f, r := conta(t, pe.d, `SELECT count(*) FROM foto_buste`), conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE compressa_il IS NULL`); f != foto || r != righe {
				t.Errorf("foto da %d a %d, da comprimere da %d a %d", foto, f, righe, r)
			}
		})
	}
}

// inventario: RIP-S-55
// D-134: un errore del database non si salta. L'avviso della foto saltata rifiutato (un trigger) ferma il giro con il
// genere «database»: le foto dopo restano com'erano.
func TestGiroConservazioneFotoAvvisoSaltataNonScritto(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	g := pe.treFoto(t, fotoJPEG(1))
	pe.togliIlFile(t, g.chiaveA)
	esegui(t, pe.d, `CREATE TRIGGER no_avviso BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'photo_retention.compression_skipped'
		BEGIN SELECT RAISE(ABORT, 'avviso rifiutato'); END`)
	prima := pe.statoFoto(t)
	n, err := pe.giroFoto(scadeIl)
	var e *ErroreConservazioneFoto
	if n != 0 || err == nil || !strings.Contains(err.Error(), "avviso rifiutato") || !errors.As(err, &e) || e.Genere() != "database" {
		t.Fatalf("giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "avviso non scritto", prima)
}

// inventario: RIP-S-55
// D-134 con la chiave della cancellazione rovinata (D-130): non si cancella niente e nessun orfano va in coda (né riceve
// un avviso, anche se rovinato); la compressione va avanti e salta la foto guasta con il suo avviso, accanto a quello
// della D-130.
func TestGiroConservazioneFotoSaltataChiaveRovinata(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	_, guasta, chiavi := pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(conservataIl), fotoJPEG(1))
	_, buona, _ := pe.bustaChiusa(t, "QR-B", "consegnata", istantePer(conservataIl), fotoJPEG(2))
	zero := hex.EncodeToString(make([]byte, 32))
	if err := os.WriteFile(filepath.Join(pe.media, zero), []byte("contenuto di un altro"), 0o400); err != nil {
		t.Fatal(err)
	}
	orfano := pe.orfano(t, "orfano")
	pe.backup(t, "b.tar.age", backupFotoIl)
	pe.backupDopoIFile(t, "c.tar.age")
	pe.togliIlFile(t, chiavi[0])
	esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
	n, err := pe.giroFoto(scadeIl)
	if n != 1 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id IN (?, ?)`, guasta[0], buona[0]) != 2 || !pe.riga(t, buona[0]).Compressa.Valid {
		t.Error("foto cancellate, o la buona non compressa")
	}
	if a := pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata); len(a) != 1 || a[0].Dati["reason"] != "file_missing" {
		t.Errorf("avvisi della compressione: %+v", a)
	}
	if conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, AzioneCancellazioneFotoSospesa) != 1 {
		t.Error("avviso della D-130")
	}
	if conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione IN (?, 'media.orphan_queued')`, AzioneOrfanoSaltato) != 0 ||
		!pe.presenteIn(t, zero) || !pe.presenteIn(t, orfano) || conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media WHERE chiave IN (?, ?)`, zero, orfano) != 0 {
		t.Error("orfani toccati con la chiave rovinata")
	}
}

// inventario: RIP-S-55
// D-110 anche per gli avvisi della D-134 e della D-135: le righe photo_retention.compression_skipped,
// media.orphan_skipped e photo_retention.media_missing (144b-bis) scritte con l'orologio avanti non contano come evento recente, quindi con l'orologio oltre il margine il giro salta.
func TestGiroConservazioneFotoAvvisiSaltatiOrologioAvanti(t *testing.T) {
	for _, azione := range []string{AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato, AzioneArchivioFotoMancante} {
		t.Run(azione, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(conservataIl), fotoJPEG(1))
			pe.backup(t, "b.tar.age", backupFotoIl)
			avanti := scadeIl.AddDate(0, 0, 32)
			esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('retention', ?,
				'repair', '1', 'skipped', ?)`, azione, avanti.Add(-time.Hour).Format(db.FormatoIstante))
			prima := pe.statoFoto(t)
			if n, err := pe.giroFoto(avanti); err != nil || n != 0 {
				t.Fatalf("giro: %d, %v", n, err)
			}
			pe.fotoUguali(t, "orologio avanti", prima)
		})
	}
}

// inventario: RIP-S-55, RIP-S-57
// D-134 per i file orfani: un file con il nome di una chiave e un altro contenuto, o uno sparito fra la scelta e la
// transazione, si salta con una riga media.orphan_skipped (risorsa media_object, id la chiave, esito skipped, reason e
// testo); l'orfano dopo nell'ordine del nome va in coda e via. Il file rovinato resta; nello stesso giorno nessun altro
// avviso, il giorno dopo uno.
func TestGiroOrfaniSaltaIlFileGuasto(t *testing.T) {
	zero := hex.EncodeToString(make([]byte, 32)) // il primo nell'ordine del nome
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina) string // dà la chiave guasta
		motivo  string
		resta   bool
		domani  int // avvisi dopo il giorno dopo
	}{
		{"file rovinato", func(t *testing.T, pe *provaElimina) string {
			if err := os.WriteFile(filepath.Join(pe.media, zero), []byte("contenuto di un altro"), 0o400); err != nil {
				t.Fatal(err)
			}
			return zero
		}, "file_corrupt", true, 2},
		{"file sparito fra la scelta e la transazione", func(t *testing.T, pe *provaElimina) string {
			if err := os.WriteFile(filepath.Join(pe.media, zero), []byte("contenuto di un altro"), 0o400); err != nil {
				t.Fatal(err)
			}
			pe.b.primaDellOrfano = func(k string) {
				if k == zero {
					pe.togliIlFile(t, zero)
				}
			}
			return zero
		}, "file_missing", false, 1},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			crea(t, pe.b, modulo())
			guasto := c.prepara(t, pe)
			buono := pe.orfano(t, "orfano buono")
			pe.backupDopoIFile(t, "b.tar.age")
			n, err := pe.giroFoto(scadeIl)
			if n != 1 || err != nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if pe.presenteIn(t, buono) {
				t.Error("l'orfano dopo non è andato via")
			}
			if k, _ := pe.righeOrfani(t); !reflect.DeepEqual(k, []string{buono}) {
				t.Errorf("orfani in coda: %v", k)
			}
			if pe.presenteIn(t, guasto) != c.resta || conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`) != 0 {
				t.Error("file guasto toccato")
			}
			avvisi := pe.avvisiSaltati(t, AzioneOrfanoSaltato)
			atteso := avvisoSaltato{Attore: "retention", Risorsa: "media_object", ID: guasto, Esito: "skipped",
				Creato: scadeIl.Format(db.FormatoIstante), Dati: map[string]any{"reason": c.motivo, "message": MsgOrfanoSaltato}}
			if len(avvisi) != 1 || !reflect.DeepEqual(avvisi[0], atteso) {
				t.Fatalf("avvisi\n%+v\natteso\n%+v", avvisi, atteso)
			}
			for i, adesso := range []time.Time{scadeIl.Add(time.Minute), scadeIl.Add(24 * time.Hour), scadeIl.Add(25 * time.Hour)} {
				if n, err := pe.giroFoto(adesso); n != 0 || err != nil {
					t.Fatalf("giro %d: %d, %v", i, n, err)
				}
				if i == 0 && len(pe.avvisiSaltati(t, AzioneOrfanoSaltato)) != 1 {
					t.Error("un altro avviso nello stesso giorno")
				}
			}
			if a := pe.avvisiSaltati(t, AzioneOrfanoSaltato); len(a) != c.domani {
				t.Errorf("giorno dopo: %d avvisi", len(a))
			}
			if pe.presenteIn(t, guasto) != c.resta {
				t.Error("file guasto toccato dopo")
			}
		})
	}
}

// inventario: RIP-S-55
// D-134 per i file orfani, quello che non si salta: un file senza il permesso di lettura (un errore di sistema, non del
// file) ferma il giro con il genere «archivio»; l'avviso dell'orfano saltato rifiutato (errore del database) lo ferma con
// il genere «database». In tutti e due i casi l'orfano dopo non va in coda.
func TestGiroOrfaniNonSaltaGliErroriDelSistema(t *testing.T) {
	zero := hex.EncodeToString(make([]byte, 32))
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
		genere  string
		daRoot  bool
	}{
		{"file senza permesso di lettura", func(t *testing.T, pe *provaElimina) {
			if err := os.Chmod(filepath.Join(pe.media, zero), 0o000); err != nil {
				t.Fatal(err)
			}
		}, "archivio", false},
		{"avviso rifiutato", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_avviso BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'media.orphan_skipped'
				BEGIN SELECT RAISE(ABORT, 'avviso rifiutato'); END`)
		}, "database", true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			if !c.daRoot && os.Geteuid() == 0 {
				t.Skip("da root i permessi non contano")
			}
			pe := provaEliminazione(t)
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			crea(t, pe.b, modulo())
			if err := os.WriteFile(filepath.Join(pe.media, zero), []byte("contenuto di un altro"), 0o400); err != nil {
				t.Fatal(err)
			}
			buono := pe.orfano(t, "orfano buono")
			c.prepara(t, pe) // prima del backup: il cambio dei permessi sposta il ctime
			pe.backupDopoIFile(t, "b.tar.age")
			n, err := pe.giroFoto(scadeIl)
			var e *ErroreConservazioneFoto
			if n != 0 || !errors.As(err, &e) || e.Genere() != c.genere {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if !pe.presenteIn(t, buono) || conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`) != 0 ||
				conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione IN ('media.orphan_queued', 'media.orphan_skipped')`) != 0 {
				t.Error("orfano dopo toccato, o avviso scritto")
			}
		})
	}
}

// inventario: RIP-S-55
// D-134: l'avviso è uno al giorno per file. Due file orfani rovinati: due avvisi nello stesso giro, uno per chiave.
func TestGiroOrfaniSaltatiUnAvvisoPerFile(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	crea(t, pe.b, modulo())
	var guasti []string
	for _, b := range []byte{0, 1} {
		k := hex.EncodeToString(append(make([]byte, 31), b))
		if err := os.WriteFile(filepath.Join(pe.media, k), []byte("contenuto di un altro"), 0o400); err != nil {
			t.Fatal(err)
		}
		guasti = append(guasti, k)
	}
	pe.backupDopoIFile(t, "b.tar.age")
	for i, adesso := range []time.Time{scadeIl, scadeIl.Add(time.Hour)} {
		if n, err := pe.giroFoto(adesso); n != 0 || err != nil {
			t.Fatalf("giro %d: %d, %v", i, n, err)
		}
	}
	var visti []string
	for _, a := range pe.avvisiSaltati(t, AzioneOrfanoSaltato) {
		visti = append(visti, a.ID)
	}
	if !reflect.DeepEqual(visti, guasti) {
		t.Errorf("avvisi %v, attesi %v", visti, guasti)
	}
}

// inventario: OPS-17, RIP-S-55
// Revisione della 144b: avvisoGiaOggi guarda solo le righe della stessa azione. Una riga di oggi su photo_retention
// «config» di un'altra azione (photo_retention.configured, il salvataggio della pagina «Foto») non vale come avviso della
// D-130: con la chiave della cancellazione rovinata l'avviso si scrive lo stesso.
func TestGiroConservazioneFotoAvvisoSospesoNonConfusoConAltreRighe(t *testing.T) {
	pe := provaEliminazione(t)
	pe.bustaChiusa(t, "QR-144b", "consegnata", istantePer(conservataIl), "foto vecchia")
	pe.backup(t, "b.tar.age", backupFotoIl)
	esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, creato_il) VALUES ('titolare',
		'photo_retention.configured', 'photo_retention', 'config', 'ok', ?)`, scadeIl.Add(-time.Hour).Format(db.FormatoIstante))
	esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, AzioneCancellazioneFotoSospesa); a != 1 {
		t.Errorf("%d avvisi della D-130", a)
	}
}
