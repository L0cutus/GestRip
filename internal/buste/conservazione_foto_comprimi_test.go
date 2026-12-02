package buste

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/imaging/sintetiche"
	"github.com/L0cutus/gestrip/internal/media"
	xwebp "golang.org/x/image/webp"
)

// La conservazione delle foto, la compressione (slice 143, PhotoRetention.run/1 dello standalone per :compress): le foto
// delle buste chiuse da 12 mesi si ricodificano nel loro formato, lato lungo 1280, senza metadati, tenute solo se più
// piccole; il file nuovo prima, la riga poi, il file vecchio in coda; con lo stesso backup, gli stessi blocchi e lo stesso
// giro della cancellazione (142). Le foto sono inventate (sintetiche); i tempi quelli della 142.

// iniziata12 è l'inizio della conservazione che a scadeIl ha 12 mesi esatti (giorno del negozio).
var iniziata12 = scadeIl.AddDate(-1, 0, 0)

// compressoreProva è il compressore dei test: imaging.Comprimi nel processo, oppure f; conta le chiamate.
type compressoreProva struct {
	chiamate int
	f        func(ctx context.Context, in []byte) ([]byte, error)
}

func (c *compressoreProva) Comprimi(ctx context.Context, in []byte) ([]byte, error) {
	c.chiamate++
	if c.f != nil {
		return c.f(ctx, in)
	}
	return imaging.Comprimi(in)
}

func (pe *provaElimina) conCompressore() *compressoreProva {
	c := &compressoreProva{}
	pe.b.ConCompressoreFoto(c)
	return c
}

// fotoJPEG, fotoPNG e fotoWebP sono foto inventate più grandi del riquadro.
func fotoJPEG(seme uint32) string {
	return string(sintetiche.JPEG(sintetiche.Gradiente(2000, 1500, seme), sintetiche.OpzioniJPEG{Orientamento: 6}))
}

func fotoPNG(seme uint32) string {
	return string(sintetiche.ConChunkPNG(sintetiche.CodificaPNG(sintetiche.Gradiente(1400, 700, seme)), "tEXt",
		[]byte("customer\x00nome-cliente-inventato")))
}

func fotoWebP(seme uint32) string { return string(sintetiche.WebP(1600, 1200, seme)) }

// fotoGiaPiccola è un PNG che la compressione non rimpicciolisce: già nel riquadro, opaco, con la compressione più forte
// dello zlib di Go (la ricodifica dà gli stessi byte).
func fotoGiaPiccola() string {
	m := image.NewRGBA(image.Rect(0, 0, 40, 30))
	draw.Draw(m, m.Bounds(), &image.Uniform{color.RGBA{90, 120, 150, 255}}, image.Point{}, draw.Src)
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, m); err != nil {
		panic(err)
	}
	return b.String()
}

// rigaFoto sono le colonne di una foto.
type rigaFoto struct {
	Busta, Posizione, Byte                    int64
	Chiave, NomeFile, Tipo                    string
	FotoBusta, Cliente, Artigiano, Oreficeria int64
	Compressa                                 sql.NullString
	Creata, Aggiornata                        string
	Sha                                       []byte
}

func (pe *provaElimina) riga(t *testing.T, id int64) rigaFoto {
	t.Helper()
	var r rigaFoto
	if err := pe.d.Lettura.QueryRow(`SELECT busta_id, posizione, byte, chiave, nome_file, tipo_mime, foto_busta, visibile_cliente,
		visibile_artigiano, visibile_oreficeria, compressa_il, creato_il, aggiornato_il, sha256 FROM foto_buste WHERE id = ?`, id).
		Scan(&r.Busta, &r.Posizione, &r.Byte, &r.Chiave, &r.NomeFile, &r.Tipo, &r.FotoBusta, &r.Cliente, &r.Artigiano, &r.Oreficeria,
			&r.Compressa, &r.Creata, &r.Aggiornata, &r.Sha); err != nil {
		t.Fatal(err)
	}
	return r
}

func (pe *provaElimina) haFile(k string) bool {
	_, err := os.Stat(pe.media + "/" + k)
	return err == nil
}

// righeAudit sono azione e dati delle righe d'audit dopo l'id dopo, in ordine.
func (pe *provaElimina) righeAudit(t *testing.T, dopo int) ([]string, []map[string]any) {
	t.Helper()
	rr, err := pe.d.Lettura.Query(`SELECT azione, attore, risorsa, esito, ip, dati, creato_il FROM eventi_audit WHERE id > ? ORDER BY id`, dopo)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	var azioni []string
	var dati []map[string]any
	for rr.Next() {
		var azione, attore, risorsa, esito, d, creato string
		var ip sql.NullString
		if err := rr.Scan(&azione, &attore, &risorsa, &esito, &ip, &d, &creato); err != nil {
			t.Fatal(err)
		}
		if attore != "retention" || risorsa != "repair" || esito != "ok" || ip.Valid || creato != scadeIl.Format(db.FormatoIstante) {
			t.Errorf("riga %s: %s %s %s %v %s", azione, attore, risorsa, esito, ip, creato)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(d), &m); err != nil {
			t.Fatal(err)
		}
		azioni, dati = append(azioni, azione), append(dati, m)
	}
	return azioni, dati
}

// Voce RIP-S-55, in parte (senza segno «inventario:»: gli orfani sono della 144).
// «compresses at exactly twelve months and preserves identity-independent metadata»: a 12 mesi esatti le foto (JPEG
// raddrizzato, PNG con un testo nei metadati, WebP) diventano nuove nel loro formato, nel riquadro di 1280, senza
// metadati; la riga cambia solo chiave, impronta, byte, compressa_il e aggiornato_il (all'ora del giro); il file vecchio
// va in coda e via; una foto che non diventa più piccola resta com'è ma si segna compressa; una riga
// repair.photo_compressed per foto con i dati dello standalone. Nello stesso giro una foto di 24 mesi si cancella (non
// si comprime). Non si toccano: un giorno prima dei 12 mesi, una foto già compressa (anche importata), una busta aperta.
// La busta non cambia. Il secondo giro non fa niente.
func TestGiroConservazioneFotoComprime(t *testing.T) {
	pe := provaEliminazione(t)
	cp := pe.conCompressore()
	originali := []string{fotoJPEG(1), fotoPNG(2), fotoWebP(3), fotoGiaPiccola()}
	busta, foto, chiavi := pe.bustaChiusa(t, "QR-143-1", "consegnata", istantePer(iniziata12), originali...)
	esegui(t, pe.d, `UPDATE foto_buste SET foto_busta = 1, visibile_cliente = 0, visibile_oreficeria = 1, nome_file = 'scheda.jpg',
		tipo_mime = 'image/jpeg' WHERE id = ?`, foto[0])
	_, restaGiorno, chiaviGiorno := pe.bustaChiusa(t, "QR-143-2", "annullata", istantePer(iniziata12.Add(24*time.Hour)), fotoJPEG(4))
	_, restaCompressa, chiaviCompressa := pe.bustaChiusa(t, "QR-143-3", "chiusa", istantePer(iniziata12.AddDate(0, -1, 0)), fotoJPEG(5))
	esegui(t, pe.d, `UPDATE foto_buste SET compressa_il = ? WHERE id = ?`, iniziata12.Format(db.FormatoIstante), restaCompressa[0])
	_, restaAperta, chiaviAperta := pe.bustaChiusa(t, "QR-143-4", "in_lavorazione", nil, fotoJPEG(6))
	_, scaduta, _ := pe.bustaChiusa(t, "QR-143-5", "consegnata", istantePer(conservataIl), "foto da cancellare")
	pe.backup(t, "b.tar.age", backupFotoIl)
	righePrima := map[int64]rigaFoto{}
	for _, id := range slices.Concat(foto, restaGiorno, restaCompressa, restaAperta) {
		righePrima[id] = pe.riga(t, id)
	}
	bustePrima := valore(t, pe.d, `SELECT group_concat(id || stato || aggiornato_il || ifnull(conservazione_iniziata_il, '-'), ',') FROM buste`)
	audit := conta(t, pe.d, `SELECT max(id) FROM eventi_audit`)

	n, err := pe.giroFoto(scadeIl)
	if err != nil || n != 5 || cp.chiamate != 4 {
		t.Fatalf("giro: %d, %v; compressioni %d", n, err, cp.chiamate)
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id = ?`, scaduta[0]); c != 0 {
		t.Error("la foto di 24 mesi non è stata cancellata")
	}
	ora := scadeIl.Format(db.FormatoIstante)
	nuove := make([]string, len(foto))
	for i, id := range foto {
		prima, dopo := righePrima[id], pe.riga(t, id)
		b, err := pe.a.Leggi(dopo.Chiave)
		if err != nil {
			t.Fatalf("foto %d: file nuovo: %v", i, err)
		}
		h := sha256.Sum256(b)
		if dopo.Chiave != hex.EncodeToString(h[:]) || !bytes.Equal(dopo.Sha, h[:]) || dopo.Byte != int64(len(b)) ||
			dopo.Compressa.String != ora || dopo.Aggiornata != ora {
			t.Errorf("foto %d: riga %+v", i, dopo)
		}
		// Il resto della riga non cambia.
		prima.Chiave, prima.Sha, prima.Byte, prima.Compressa, prima.Aggiornata = dopo.Chiave, dopo.Sha, dopo.Byte, dopo.Compressa, dopo.Aggiornata
		if !reflect.DeepEqual(prima, dopo) {
			t.Errorf("foto %d: colonne cambiate\n%+v\n%+v", i, prima, dopo)
		}
		if media.TipoImmagine(b) != media.TipoImmagine([]byte(originali[i])) {
			t.Errorf("foto %d: formato %s", i, media.TipoImmagine(b))
		}
		nuove[i] = dopo.Chiave
		if i == 3 {
			if dopo.Chiave != chiavi[3] || !pe.haFile(chiavi[3]) {
				t.Errorf("la foto già piccola è cambiata: %s", dopo.Chiave)
			}
			continue
		}
		if dopo.Chiave == chiavi[i] || pe.haFile(chiavi[i]) || len(b) >= len(originali[i]) {
			t.Errorf("foto %d: chiave %s, file vecchio %v, %d byte su %d", i, dopo.Chiave, pe.haFile(chiavi[i]), len(b), len(originali[i]))
		}
	}
	// Formato, dimensioni e metadati dei file nuovi.
	if b, _ := pe.a.Leggi(nuove[0]); true {
		if i, ok := sintetiche.LeggiJPEG(b); !ok || i.Larghezza != 960 || i.Altezza != 1280 || i.EXIF || i.ICC || !i.Base {
			t.Errorf("JPEG: %+v", i)
		}
	}
	if b, _ := pe.a.Leggi(nuove[1]); true {
		cfg, err := png.DecodeConfig(bytes.NewReader(b))
		if err != nil || cfg.Width != 1280 || cfg.Height != 640 || bytes.Contains(b, []byte("nome-cliente-inventato")) {
			t.Errorf("PNG: %+v %v", cfg, err)
		}
	}
	if b, _ := pe.a.Leggi(nuove[2]); true {
		if l, a, ok := sintetiche.DimensioniWebP(b); !ok || l != 1280 || a != 960 {
			t.Errorf("WebP: %d×%d", l, a)
		}
		if _, err := xwebp.Decode(bytes.NewReader(b)); err != nil {
			t.Errorf("WebP: %v", err)
		}
	}
	for _, c := range []struct {
		id     []int64
		chiavi []string
	}{{restaGiorno, chiaviGiorno}, {restaCompressa, chiaviCompressa}, {restaAperta, chiaviAperta}} {
		if r := pe.riga(t, c.id[0]); !reflect.DeepEqual(r, righePrima[c.id[0]]) || !pe.haFile(c.chiavi[0]) {
			t.Errorf("foto %d toccata: %+v", c.id[0], r)
		}
	}
	if got := valore(t, pe.d, `SELECT group_concat(id || stato || aggiornato_il || ifnull(conservazione_iniziata_il, '-'), ',') FROM buste`); got != bustePrima {
		t.Errorf("le buste sono cambiate")
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); c != 0 {
		t.Errorf("coda non svuotata: %d", c)
	}
	azioni, dati := pe.righeAudit(t, audit)
	if want := []string{"repair.photo_compressed", "repair.photo_compressed", "repair.photo_compressed", "repair.photo_compressed",
		"repair.photo_retention_deleted"}; !reflect.DeepEqual(azioni, want) {
		t.Fatalf("azioni %v", azioni)
	}
	for i := range foto {
		dopo := pe.riga(t, foto[i])
		atteso := map[string]any{
			"photo_id": float64(foto[i]), "position": float64(i + 1), "status": "consegnata",
			"retention_started_at": iniziata12.Format(db.FormatoIstante), "compress_after_months": float64(12),
			"delete_after_months": float64(24), "previous_storage_key": chiavi[i], "from_bytes": float64(len(originali[i])),
			"to_bytes": float64(dopo.Byte), "new_storage_key": dopo.Chiave,
			"backup_sha256": shaArchivio("b.tar.age"), "backup_captured_at": backupFotoIl.Format(db.FormatoIstante),
		}
		if !reflect.DeepEqual(dati[i], atteso) {
			t.Errorf("riga d'audit %d:\n%v\n%v", i, dati[i], atteso)
		}
		if id := valore(t, pe.d, `SELECT id_risorsa FROM eventi_audit WHERE id = ?`, audit+i+1); id != fmt.Sprint(busta) {
			t.Errorf("id della risorsa %v", id)
		}
	}
	// Il secondo giro (anche il giorno dopo) non comprime di nuovo.
	s := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl.Add(time.Hour)); err != nil || n != 0 || cp.chiamate != 4 {
		t.Fatalf("secondo giro: %d, %v, %d", n, err, cp.chiamate)
	}
	pe.fotoUguali(t, "secondo giro", s)
}

// Voce RIP-S-55, in parte.
// D-131, D-110, D-55, domanda M: le buste importate portano retention_compressed_at (mappa.go: compressa_il). Una foto
// già compressa nello standalone non si comprime di nuovo (il compressore non è nemmeno chiamato); quella accanto, non
// compressa, sì. Prima del backup verificato dopo l'import non si tocca niente (D-55, D-110).
func TestGiroConservazioneFotoGiaCompressaNelloStandalone(t *testing.T) {
	importatoIl := backupFotoIl.Add(-48 * time.Hour)
	pe := provaEliminazione(t)
	cp := pe.conCompressore()
	_, foto, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12.AddDate(0, -1, 0)), fotoJPEG(1), fotoJPEG(2))
	compressaIl := iniziata12.Format(db.FormatoIstante) // retention_compressed_at dello standalone, portato dall'import
	esegui(t, pe.d, `UPDATE foto_buste SET compressa_il = ? WHERE id = ?`, compressaIl, foto[0])
	pe.segnoImport(t, importatoIl.Format(db.FormatoIstante))
	prima := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 0 || cp.chiamate != 0 {
		t.Fatalf("import senza backup: %d, %v, %d", n, err, cp.chiamate)
	}
	pe.fotoUguali(t, "import senza backup", prima)
	pe.backup(t, "b.tar.age", backupFotoIl)
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 1 || cp.chiamate != 1 {
		t.Fatalf("backup dopo l'import: %d, %v, %d", n, err, cp.chiamate)
	}
	if r := pe.riga(t, foto[0]); r.Chiave != chiavi[0] || r.Compressa.String != compressaIl || !pe.haFile(chiavi[0]) {
		t.Errorf("la foto già compressa è cambiata: %+v", r)
	}
	if r := pe.riga(t, foto[1]); r.Chiave == chiavi[1] || r.Compressa.String != scadeIl.Format(db.FormatoIstante) {
		t.Errorf("la foto non compressa non è stata compressa: %+v", r)
	}
	if n, err := pe.giroFoto(scadeIl.AddDate(0, 6, 0)); err != nil || n != 0 || cp.chiamate != 1 {
		t.Fatalf("sei mesi dopo: %d, %v, %d", n, err, cp.chiamate)
	}
}

// Voce RIP-S-55, in parte.
// «a missing or unverifiable backup leaves an eligible photo and object intact»: senza backup verificato, o con una foto
// modificata dopo il backup, il compressore non è chiamato e niente cambia. Come la cancellazione, le foto vanno
// nell'ordine dell'id e la prima più recente del backup ferma il giro: quella prima resta compressa, quella dopo no.
func TestGiroConservazioneFotoCompressioneBackup(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina, foto int64)
		atteso  error
	}{
		{"nessun backup", func(*testing.T, *provaElimina, int64) {}, ErrSenzaBackupVerificato},
		{"foto modificata dopo il backup", func(t *testing.T, pe *provaElimina, foto int64) {
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Add(time.Second).Format(db.FormatoIstante), foto)
		}, ErrBackupPrecedente},
		{"archivio sparito", func(t *testing.T, pe *provaElimina, _ int64) {
			if err := os.Remove(pe.backup(t, "b.tar.age", backupFotoIl)); err != nil {
				t.Fatal(err)
			}
		}, ErrBackupNonVerificabile},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			_, foto, _ := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1))
			c.prepara(t, pe, foto[0])
			prima := pe.statoFoto(t)
			if n, err := pe.giroFoto(scadeIl); n != 0 || !errors.Is(err, c.atteso) || cp.chiamate != 0 {
				t.Fatalf("giro: %d, %v, %d", n, err, cp.chiamate)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
	t.Run("si ferma alla foto recente", func(t *testing.T) {
		pe := provaEliminazione(t)
		cp := pe.conCompressore()
		_, foto, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1), fotoJPEG(2), fotoJPEG(3))
		esegui(t, pe.d, `UPDATE foto_buste SET aggiornato_il = ? WHERE id = ?`, backupFotoIl.Add(time.Minute).Format(db.FormatoIstante), foto[1])
		pe.backup(t, "b.tar.age", backupFotoIl)
		if n, err := pe.giroFoto(scadeIl); n != 1 || !errors.Is(err, ErrBackupPrecedente) || cp.chiamate != 1 {
			t.Fatalf("giro: %d, %v, %d", n, err, cp.chiamate)
		}
		if pe.riga(t, foto[0]).Chiave == chiavi[0] || pe.riga(t, foto[2]).Chiave != chiavi[2] {
			t.Error("ordine del giro sbagliato")
		}
	})
}

// Voce RIP-S-55, in parte.
// :compression_failed: il file guasto o mancante, il processo delle immagini che rifiuta la foto o non ce la fa adesso,
// un risultato di un altro formato (o di un formato che non si riconosce) fermano il giro con il genere «compressione»;
// niente cambia (riga, file, coda, audit) e la foto dopo, anche se da cancellare, resta (il giro riprova). Una richiesta
// annullata dà l'errore del contesto.
func TestGiroConservazioneFotoCompressioneNonRiuscita(t *testing.T) {
	annullata, annulla := context.WithCancel(ctx)
	for _, c := range []struct {
		nome     string
		foto     string
		prepara  func(t *testing.T, pe *provaElimina, chiave string)
		f        func(ctx context.Context, in []byte) ([]byte, error)
		chiamate int
		atteso   error
	}{
		{"rifiutata", fotoJPEG(1), nil, func(context.Context, []byte) ([]byte, error) { return nil, imaging.ErrImmagine }, 1, ErrCompressioneFoto},
		{"risorse", fotoJPEG(1), nil, func(context.Context, []byte) ([]byte, error) {
			return nil, &imaging.ErroreRisorse{Causa: imaging.CausaTempo}
		}, 1, ErrCompressioneFoto},
		{"file mancante", fotoJPEG(1), func(t *testing.T, pe *provaElimina, k string) {
			if err := os.Remove(pe.media + "/" + k); err != nil {
				t.Fatal(err)
			}
		}, nil, 0, ErrCompressioneFoto},
		{"file guasto", fotoJPEG(1), func(t *testing.T, pe *provaElimina, k string) {
			p := pe.media + "/" + k
			if err := os.Chmod(p, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(fotoJPEG(9)), 0o400); err != nil {
				t.Fatal(err)
			}
		}, nil, 0, ErrCompressioneFoto},
		{"altro formato", fotoJPEG(1), nil, func(_ context.Context, in []byte) ([]byte, error) {
			return []byte(fotoGiaPiccola()), nil
		}, 1, ErrCompressioneFoto},
		{"formato che non si riconosce", "non è una foto, ma una foto lunga", nil, func(_ context.Context, in []byte) ([]byte, error) {
			return []byte("non è una foto"), nil
		}, 1, ErrCompressioneFoto},
		{"richiesta annullata", fotoJPEG(1), nil, func(context.Context, []byte) ([]byte, error) {
			annulla()
			return nil, context.Canceled
		}, 1, context.Canceled},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			cp.f = c.f
			_, _, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), c.foto)
			pe.bustaChiusa(t, "QR-143-2", "consegnata", istantePer(conservataIl), "da cancellare dopo")
			pe.backup(t, "b.tar.age", backupFotoIl)
			if c.prepara != nil {
				c.prepara(t, pe, chiavi[0])
			}
			prima := pe.statoFoto(t)
			pe.o.Imposta(scadeIl)
			giro := ctx
			if c.atteso == context.Canceled {
				giro = annullata
			}
			n, err := pe.b.GiroConservazioneFoto(giro)
			if n != 0 || !errors.Is(err, c.atteso) || cp.chiamate != c.chiamate {
				t.Fatalf("giro: %d, %v, %d", n, err, cp.chiamate)
			}
			var e *ErroreConservazioneFoto
			if c.atteso == ErrCompressioneFoto && (!errors.As(err, &e) || e.Genere() != "compressione") {
				t.Errorf("genere: %v", err)
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// Voce RIP-S-55, in parte.
// «the immediate mutation recheck» per la compressione: fra la prova del backup e la transazione la foto o la busta
// cambiano. La foto ricompressa è già scritta nell'archivio (file nuovo prima), ma la riga non cambia: saltata senza
// errore, oppure l'errore del backup. Il file nuovo resta senza riga (lo raccoglie la 144); quello vecchio resta.
func TestGiroConservazioneFotoCompressioneCambiaNelFrattempo(t *testing.T) {
	dopo := backupFotoIl.Add(time.Minute).Format(db.FormatoIstante)
	for _, c := range []struct {
		nome   string
		cambia func(t *testing.T, pe *provaElimina, busta, foto int64)
		atteso error
	}{
		{"busta riaperta", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET stato = 'in_lavorazione', conservazione_iniziata_il = NULL WHERE id = ?`, busta)
		}, nil},
		{"busta riaperta con l'orologio rimasto", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET stato = 'in_lavorazione' WHERE id = ?`, busta)
		}, nil},
		{"busta nel cestino", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET cancellata_il = ? WHERE id = ?`, scadeIl.Format(db.FormatoIstante), busta)
		}, nil},
		{"foto tolta", func(t *testing.T, pe *provaElimina, _, foto int64) {
			esegui(t, pe.d, `DELETE FROM foto_buste WHERE id = ?`, foto)
		}, nil},
		{"foto sostituita", func(t *testing.T, pe *provaElimina, _, foto int64) {
			k, err := pe.a.Salva([]byte(fotoJPEG(7)))
			if err != nil {
				t.Fatal(err)
			}
			sha, _ := hex.DecodeString(k)
			esegui(t, pe.d, `UPDATE foto_buste SET chiave = ?, sha256 = ? WHERE id = ?`, k, sha, foto)
		}, nil},
		{"foto spostata su un'altra busta", func(t *testing.T, pe *provaElimina, _, foto int64) {
			altra := crea(t, pe.b, con(modulo(), func(a *Accettazione) { a.CodiceQR, a.DataAccettazione = "QR-ALTRA", "2024-09-01" })).ID
			esegui(t, pe.d, `UPDATE buste SET stato = 'consegnata', conservazione_iniziata_il = ?, aggiornato_il = ? WHERE id = ?`,
				iniziata12.Format(db.FormatoIstante), iniziata12.Format(db.FormatoIstante), altra)
			esegui(t, pe.d, `UPDATE foto_buste SET busta_id = ? WHERE id = ?`, altra, foto)
		}, nil},
		{"compressa nel frattempo", func(t *testing.T, pe *provaElimina, _, foto int64) {
			esegui(t, pe.d, `UPDATE foto_buste SET compressa_il = ? WHERE id = ?`, iniziata12.Format(db.FormatoIstante), foto)
		}, nil},
		{"soglie cambiate", func(t *testing.T, pe *provaElimina, _, _ int64) {
			esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, '18', ?), (?, '30', ?)`,
				ChiaveMesiComprimiFoto, istanteProva, ChiaveMesiEliminaFoto, istanteProva)
		}, nil},
		{"arrivata l'età della cancellazione", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET conservazione_iniziata_il = ? WHERE id = ?`, conservataIl.Format(db.FormatoIstante), busta)
		}, nil},
		{"conservazione iniziata dopo", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET conservazione_iniziata_il = ? WHERE id = ?`, iniziata12.Add(48*time.Hour).Format(db.FormatoIstante), busta)
		}, nil},
		{"orologio avanti nel frattempo", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.o.Imposta(scadeIl.Add(32 * 24 * time.Hour))
		}, nil},
		{"foto modificata dopo il backup", func(t *testing.T, pe *provaElimina, _, foto int64) {
			esegui(t, pe.d, `UPDATE foto_buste SET visibile_cliente = 0, aggiornato_il = ? WHERE id = ?`, dopo, foto)
		}, ErrBackupPrecedente},
		{"busta modificata dopo il backup", func(t *testing.T, pe *provaElimina, busta, _ int64) {
			esegui(t, pe.d, `UPDATE buste SET aggiornato_il = ? WHERE id = ?`, dopo, busta)
		}, ErrBackupPrecedente},
		{"backup nuovo", func(t *testing.T, pe *provaElimina, _, _ int64) {
			pe.backup(t, "c.tar.age", backupFotoIl.Add(time.Hour))
		}, ErrBackupNonVerificabile},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			busta, foto, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1))
			pe.backup(t, "b.tar.age", backupFotoIl)
			var prima statoFoto
			pe.b.primaDellaFotoConservata = func(f int64) {
				c.cambia(t, pe, busta, foto[0])
				prima = pe.statoFoto(t)
			}
			n, err := pe.giroFoto(scadeIl)
			if n != 0 || !errors.Is(err, c.atteso) || (c.atteso == nil && err != nil) || cp.chiamate != 1 {
				t.Fatalf("giro: %d, %v, %d", n, err, cp.chiamate)
			}
			dopo := pe.statoFoto(t)
			nuovi := []string{}
			for _, f := range dopo.File {
				if !slices.Contains(prima.File, f) {
					nuovi = append(nuovi, f)
				}
			}
			if len(nuovi) != 1 || !pe.haFile(chiavi[0]) {
				t.Errorf("file nuovi %v, vecchio %v", nuovi, pe.haFile(chiavi[0]))
			}
			dopo.File = prima.File
			if !reflect.DeepEqual(prima, dopo) {
				t.Errorf("cambiato:\n%+v\n%+v", prima, dopo)
			}
		})
	}
}

// Voce RIP-S-55, in parte.
// D-130 per la compressione: con la chiave della cancellazione rovinata (anche la coppia non valida) non si cancella e
// c'è l'avviso, ma la compressione va avanti, anche per le foto con l'età della cancellazione, con la soglia più tarda fra
// quella dello standalone e la chiave della compressione letta da sola (dubbio 1). Con la chiave della compressione
// rovinata si comprime con la base 12 e si cancella normalmente.
func TestGiroConservazioneFotoCompressioneChiaveRovinata(t *testing.T) {
	mesi := []int{6, 11, 12, 18, 24}
	for _, c := range []struct {
		nome              string
		comprimi, elimina string // "-" = non salvata
		compresse         []int  // i mesi delle foto compresse
		cancellate        []int
		avviso            bool
		soglia            float64 // compress_after_months nell'audit
	}{
		{"pulite", "12", "24", []int{12, 18}, []int{24}, false, 12},
		{"compressione rovinata", "abc", "24", []int{12, 18}, []int{24}, false, 12},
		{"cancellazione rovinata", "-", "abc", []int{12, 18, 24}, nil, true, 12},
		{"coppia non valida, compressione 18", "18", "10", []int{18, 24}, nil, true, 18},
		{"coppia non valida, compressione 6", "6", "3", []int{12, 18, 24}, nil, true, 12},
		{"cancellazione rovinata, compressione 30", "30", "abc", nil, nil, true, 0},
		{"compressione 6", "6", "24", []int{6, 11, 12, 18}, []int{24}, false, 6},
		// Senza chiave rovinata vale lo standalone anche con la coppia non valida: 12 e 24, niente «più tardo».
		{"compressione 30, cancellazione non salvata", "30", "-", []int{12, 18}, []int{24}, false, 12},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			foto := map[int]int64{}
			chiavi := map[int]string{}
			for i, m := range mesi {
				_, f, k := pe.bustaChiusa(t, fmt.Sprintf("QR-143-%d", i), "consegnata", istantePer(scadeIl.AddDate(0, -m, 0)), fotoJPEG(uint32(m)))
				foto[m], chiavi[m] = f[0], k[0]
			}
			pe.backup(t, "b.tar.age", backupFotoIl)
			for k, v := range map[string]string{ChiaveMesiComprimiFoto: c.comprimi, ChiaveMesiEliminaFoto: c.elimina} {
				if v != "-" {
					esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)`, k, v, istanteProva)
				}
			}
			n, err := pe.giroFoto(scadeIl)
			if err != nil || n != int64(len(c.compresse)+len(c.cancellate)) {
				t.Fatalf("giro: %d, %v", n, err)
			}
			for _, m := range mesi {
				c1 := conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id = ?`, foto[m])
				switch {
				case slices.Contains(c.cancellate, m):
					if c1 != 0 {
						t.Errorf("%d mesi: non cancellata", m)
					}
				case slices.Contains(c.compresse, m):
					if r := pe.riga(t, foto[m]); r.Chiave == chiavi[m] || !r.Compressa.Valid {
						t.Errorf("%d mesi: non compressa", m)
					}
				default:
					if r := pe.riga(t, foto[m]); c1 != 1 || r.Chiave != chiavi[m] || r.Compressa.Valid {
						t.Errorf("%d mesi: toccata", m)
					}
				}
			}
			if a := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'photo_retention.deletion_skipped'`); (a == 1) != c.avviso || a > 1 {
				t.Errorf("avvisi %d", a)
			}
			// La soglia usata è quella scritta nell'audit di ogni foto compressa.
			if a := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.photo_compressed'
				AND json_extract(dati, '$.compress_after_months') = ?`, c.soglia); a != len(c.compresse) {
				t.Errorf("righe con compress_after_months %v: %d su %d", c.soglia, a, len(c.compresse))
			}
		})
	}
}

// Voce RIP-S-55, in parte.
// D-130, revisione della 143: con la chiave della cancellazione rovinata l'avviso è al più uno per giorno del negozio,
// anche quando il giro dopo l'avviso esce con un errore (compressione rifiutata, nessun backup) e la pulizia lo riprova
// ogni minuto; il giorno dopo un altro. Non si cancella niente.
func TestGiroConservazioneFotoAvvisoUnaVoltaAlGiorno(t *testing.T) {
	for _, c := range []struct {
		nome   string
		backup bool
		atteso error
	}{
		{"compressione rifiutata", true, ErrCompressioneFoto},
		{"nessun backup", false, ErrSenzaBackupVerificato},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			cp.f = func(context.Context, []byte) ([]byte, error) { return nil, imaging.ErrImmagine }
			pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1))
			_, vecchia, _ := pe.bustaChiusa(t, "QR-143-2", "consegnata", istantePer(conservataIl), "foto di 24 mesi")
			if c.backup {
				pe.backup(t, "b.tar.age", backupFotoIl)
			}
			esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
			avvisi := func() int {
				return conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'photo_retention.deletion_skipped'`)
			}
			for i, adesso := range []time.Time{scadeIl, scadeIl.Add(time.Minute), scadeIl.Add(10 * time.Hour)} {
				if n, err := pe.giroFoto(adesso); n != 0 || !errors.Is(err, c.atteso) {
					t.Fatalf("giro %d: %d, %v", i, n, err)
				}
				if a := avvisi(); a != 1 {
					t.Fatalf("giro %d: %d avvisi", i, a)
				}
			}
			if _, err := pe.giroFoto(scadeIl.Add(24 * time.Hour)); !errors.Is(err, c.atteso) {
				t.Fatalf("giorno dopo: %v", err)
			}
			if a := avvisi(); a != 2 {
				t.Errorf("giorno dopo: %d avvisi", a)
			}
			if conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id = ?`, vecchia[0]) != 1 {
				t.Error("cancellata con la chiave rovinata")
			}
		})
	}
}

// Voce RIP-S-55, in parte.
// :storage_failed: il file nuovo non si salva (al suo nome c'è già un file guasto, che la rilettura rifiuta): il giro si
// ferma con il genere «compressione», non «database», e la riga non cambia.
func TestGiroConservazioneFotoCompressioneSalvataggioNonRiuscito(t *testing.T) {
	pe := provaEliminazione(t)
	cp := pe.conCompressore()
	nuova := []byte(fotoGiaPiccola())
	cp.f = func(context.Context, []byte) ([]byte, error) {
		return append([]byte{0xFF, 0xD8, 0xFF}, nuova...), nil // un «JPEG» più piccolo
	}
	_, _, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1))
	pe.backup(t, "b.tar.age", backupFotoIl)
	h := sha256.Sum256(append([]byte{0xFF, 0xD8, 0xFF}, nuova...))
	if err := os.WriteFile(pe.media+"/"+hex.EncodeToString(h[:]), []byte("guasto"), 0o400); err != nil {
		t.Fatal(err)
	}
	prima := pe.statoFoto(t)
	n, err := pe.giroFoto(scadeIl)
	var e *ErroreConservazioneFoto
	if n != 0 || !errors.Is(err, ErrCompressioneFoto) || !errors.Is(err, media.ErrSalvataggio) || !errors.As(err, &e) || e.Genere() != "compressione" {
		t.Fatalf("giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "salvataggio non riuscito", prima)
	if !pe.haFile(chiavi[0]) {
		t.Error("file originale tolto")
	}
}

// Voce RIP-S-55, in parte.
// Tutto o niente: un guasto prima del commit, un audit rifiutato, un aggiornamento della riga o una coda rifiutati
// lasciano la riga, il file vecchio, la coda e l'audit come erano, e il giro dà l'errore. Il file nuovo, scritto prima,
// resta senza riga (144).
func TestGiroConservazioneFotoCompressioneTuttoONiente(t *testing.T) {
	for _, c := range []struct {
		nome    string
		prepara func(t *testing.T, pe *provaElimina)
	}{
		{"guasto prima del commit", func(t *testing.T, pe *provaElimina) {
			pe.b.primaDelCommit = func(*sql.Tx) error { return errors.New("guasto inventato") }
		}},
		{"audit rifiutato", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.photo_compressed'
				BEGIN SELECT RAISE(ABORT, 'audit rifiutato'); END`)
		}},
		{"aggiornamento rifiutato", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_foto BEFORE UPDATE ON foto_buste BEGIN SELECT RAISE(ABORT, 'foto rifiutata'); END`)
		}},
		{"coda rifiutata", func(t *testing.T, pe *provaElimina) {
			esegui(t, pe.d, `CREATE TRIGGER no_coda BEFORE INSERT ON cancellazioni_media BEGIN SELECT RAISE(ABORT, 'coda rifiutata'); END`)
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			_, _, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1))
			pe.backup(t, "b.tar.age", backupFotoIl)
			c.prepara(t, pe)
			prima := pe.statoFoto(t)
			n, err := pe.giroFoto(scadeIl)
			if n != 0 || err == nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			dopo := pe.statoFoto(t)
			if len(dopo.File) != len(prima.File)+1 || !pe.haFile(chiavi[0]) {
				t.Errorf("file: %v", dopo.File)
			}
			dopo.File = prima.File
			if !reflect.DeepEqual(prima, dopo) {
				t.Errorf("cambiato:\n%+v\n%+v", prima, dopo)
			}
		})
	}
}

// Voce RIP-S-55, in parte.
// Un file usato anche da un'altra riga (la stessa foto in un'altra busta, aperta) resta nell'archivio quando la foto
// compressa prende il file nuovo: la coda lo lascia finché qualcuno lo usa.
func TestGiroConservazioneFotoCompressioneFileCondiviso(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	stessa := fotoJPEG(1)
	_, foto, chiavi := pe.bustaChiusa(t, "QR-143-1", "consegnata", istantePer(iniziata12), stessa)
	_, aperta, _ := pe.bustaChiusa(t, "QR-143-2", "in_lavorazione", nil, stessa)
	pe.backup(t, "b.tar.age", backupFotoIl)
	if n, err := pe.giroFoto(scadeIl); err != nil || n != 1 {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if pe.riga(t, foto[0]).Chiave == chiavi[0] || pe.riga(t, aperta[0]).Chiave != chiavi[0] || !pe.haFile(chiavi[0]) {
		t.Error("file condiviso tolto o foto non compressa")
	}
	if c := conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); c != 0 {
		t.Errorf("coda: %d", c)
	}
}

// Voce RIP-S-55, in parte.
// «tenuta solo se più piccola» (compress_object/1): un risultato più pesante dell'originale non si salva; la riga tiene
// il file di prima e si segna compressa (una volta sola), l'audit ha gli stessi byte prima e dopo, niente in coda.
func TestGiroConservazioneFotoCompressioneNonPiuPiccola(t *testing.T) {
	for _, c := range []struct {
		nome   string
		cambia func(in []byte) []byte
	}{
		{"più pesante", func(in []byte) []byte { return append(append([]byte{}, in...), make([]byte, 64)...) }},
		{"stesso peso", func(in []byte) []byte {
			out := append([]byte{}, in...)
			out[len(out)-3] ^= 1 // stesso formato e stessi byte di lunghezza, contenuto diverso
			return out
		}},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			cp.f = func(_ context.Context, in []byte) ([]byte, error) { return c.cambia(in), nil }
			originale := fotoJPEG(1)
			_, foto, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), originale)
			pe.backup(t, "b.tar.age", backupFotoIl)
			audit := conta(t, pe.d, `SELECT max(id) FROM eventi_audit`)
			if n, err := pe.giroFoto(scadeIl); err != nil || n != 1 {
				t.Fatalf("giro: %d, %v", n, err)
			}
			r := pe.riga(t, foto[0])
			if r.Chiave != chiavi[0] || r.Byte != int64(len(originale)) || r.Compressa.String != scadeIl.Format(db.FormatoIstante) {
				t.Errorf("riga %+v", r)
			}
			ee, err := os.ReadDir(pe.media)
			if err != nil || len(ee) != 1 || ee[0].Name() != chiavi[0] {
				t.Errorf("archivio: %v, %v", ee, err)
			}
			_, dati := pe.righeAudit(t, audit)
			if len(dati) != 1 || dati[0]["from_bytes"] != dati[0]["to_bytes"] || dati[0]["new_storage_key"] != chiavi[0] {
				t.Errorf("audit %v", dati)
			}
		})
	}
}

// Voce RIP-S-55, in parte.
// D-110 anche per la compressione: le righe repair.photo_compressed scritte con l'orologio del negozio avanti (meno del
// margine) non contano come evento recente, quindi il giorno dopo, con l'orologio ancora più avanti oltre il margine,
// il giro salta e non comprime la foto rimasta.
func TestGiroConservazioneFotoCompressioneOrologioAvanti(t *testing.T) {
	pe := provaEliminazione(t)
	cp := pe.conCompressore()
	_, foto, chiavi := pe.bustaChiusa(t, "QR-143", "consegnata", istantePer(iniziata12), fotoJPEG(1))
	_, dopo, chiaviDopo := pe.bustaChiusa(t, "QR-143-2", "consegnata", istantePer(iniziata12.AddDate(0, 0, 20)), fotoJPEG(2))
	pe.backup(t, "b.tar.age", backupFotoIl)
	// L'ultimo evento vero è la creazione delle buste (scadeIl - 2 h); 25 giorni dopo l'orologio è ancora nel margine.
	avanti := scadeIl.AddDate(0, 0, 25)
	if n, err := pe.giroFoto(avanti); err != nil || n != 1 || pe.riga(t, foto[0]).Chiave == chiavi[0] {
		t.Fatalf("primo giro: %d, %v", n, err)
	}
	// Dieci giorni dopo: 35 giorni dall'ultimo evento vero, la riga della compressione non lo sposta.
	s := pe.statoFoto(t)
	if n, err := pe.giroFoto(avanti.AddDate(0, 0, 10)); err != nil || n != 0 || cp.chiamate != 1 {
		t.Fatalf("secondo giro: %d, %v, %d", n, err, cp.chiamate)
	}
	if pe.riga(t, dopo[0]).Chiave != chiaviDopo[0] {
		t.Error("compressa con l'orologio avanti")
	}
	pe.fotoUguali(t, "orologio avanti", s)
}
