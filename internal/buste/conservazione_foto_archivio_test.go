package buste

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La D-135 (coordinatore, 03/12/2026; slice 144b-bis):
//  1. gli avvisi del giro (D-130 e D-134) restano al più uno al giorno del negozio anche quando l'orologio torna indietro
//     dopo un avviso scritto «nel futuro»: conta solo un avviso dello stesso giorno, non l'ultimo in assoluto;
//  2. con l'archivio vuoto o il disco delle foto non montato, troppi file mancanti nello stesso giro fermano il giro con
//     UN avviso sull'archivio (photo_retention.media_missing) invece di un avviso per foto, e niente si cancella. Il conto
//     si fa prima di toccare qualcosa (tutte le foto candidate, anche quelle da cancellare, che non leggono il file) e
//     durante il giro (foto da comprimere e file orfani spariti con il motivo file_missing).

// avvisiArchivio sono le righe photo_retention.media_missing.
func (pe *provaElimina) avvisiArchivio(t *testing.T) []avvisoSaltato {
	t.Helper()
	return pe.avvisiSaltati(t, AzioneArchivioFotoMancante)
}

// avvisoArchivioAtteso è la riga dell'avviso sull'archivio per troppi file mancanti con l'archivio presente: i conti e le
// chiavi mancanti (che dal giorno dopo sono «note come perse»), scritta all'istante quando.
func avvisoArchivioAtteso(chiavi []string, attesi int, quando time.Time) avvisoSaltato {
	k := append([]string{}, chiavi...)
	sort.Strings(k)
	v := make([]any, len(k))
	for i, x := range k {
		v[i] = x
	}
	return avvisoSaltato{Attore: "retention", Risorsa: "photo_retention", ID: "media", Esito: "skipped",
		Creato: quando.Format(db.FormatoIstante), Dati: map[string]any{"reason": "too_many_missing_files",
			"missing_files": float64(len(k)), "expected_files": float64(attesi), "missing_keys": v, "message": MsgArchivioFotoMancante}}
}

// avvisoArchivioAssente è la riga dell'avviso sull'archivio che non c'è o non ha nessun file, con n chiavi delle foto
// candidate, scritta all'istante quando: niente chiavi, che non diventano mai «note come perse».
func avvisoArchivioAssente(n int, quando time.Time) avvisoSaltato {
	return avvisoSaltato{Attore: "retention", Risorsa: "photo_retention", ID: "media", Esito: "skipped",
		Creato: quando.Format(db.FormatoIstante), Dati: map[string]any{"reason": "media_unavailable",
			"missing_files": float64(n), "expected_files": float64(n), "message": MsgArchivioFotoMancante}}
}

// inventario: RIP-S-55
// D-135: la soglia dei file mancanti. Il giro si ferma con almeno mancantiSempre file mancanti, o con almeno
// mancantiMinimi e almeno la metà dei file che il giro si aspetta di trovare.
func TestTroppiMancanti(t *testing.T) {
	for _, c := range []struct {
		mancanti, attesi int
		troppi           bool
	}{
		{0, 0, false}, {1, 1, false}, {4, 4, false}, {4, 8, false},
		{5, 5, true}, {5, 10, true}, {5, 11, false}, {6, 12, true}, {6, 13, false},
		{49, 1000, false}, {50, 1000, true}, {50, 100000, true}, {3000, 3000, true},
	} {
		if got := troppiMancanti(c.mancanti, c.attesi); got != c.troppi {
			t.Errorf("troppiMancanti(%d, %d) = %v, atteso %v", c.mancanti, c.attesi, got, c.troppi)
		}
	}
	if mancantiMinimi != 5 || mancantiSempre != 50 {
		t.Errorf("soglie %d e %d", mancantiMinimi, mancantiSempre)
	}
}

// fotoSenzaFile crea, nell'ordine dell'id, da cancellare foto di 24 mesi e poi da comprimere foto di 12 mesi (una busta
// ciascuna), con il backup della notte, e toglie dall'archivio i file di tutte. Il contenuto non conta: nessuno lo legge.
func (pe *provaElimina) fotoSenzaFile(t *testing.T, daCancellare, daComprimere int) (foto []int64, chiavi []string) {
	t.Helper()
	for i := range daCancellare + daComprimere {
		iniziata := conservataIl
		if i >= daCancellare {
			iniziata = iniziata12
		}
		_, f, k := pe.bustaChiusa(t, fmt.Sprintf("QR-%03d", i), "consegnata", istantePer(iniziata), fmt.Sprintf("foto inventata %d", i))
		foto, chiavi = append(foto, f[0]), append(chiavi, k[0])
	}
	pe.backup(t, "b.tar.age", backupFotoIl)
	for _, k := range chiavi {
		pe.togliIlFile(t, k)
	}
	return foto, chiavi
}

// inventario: RIP-S-55
// D-135, archivio vuoto o disco non montato (la cartella c'è, i file no): sei foto candidate, le prime due da cancellare
// (la cancellazione non legge il file), tutte senza file. Il giro si ferma prima di toccare qualcosa, senza errore (il
// giorno vale fatto): un avviso sull'archivio, nessun avviso per foto, niente cancellato, compresso o in coda, il
// processo delle immagini mai chiamato. Lo stesso giorno nessun altro avviso; il giorno dopo il giro riprova da capo e
// riscrive l'avviso, uno.
func TestGiroConservazioneFotoArchivioVuoto(t *testing.T) {
	pe := provaEliminazione(t)
	cp := pe.conCompressore()
	pe.fotoSenzaFile(t, 2, 4)
	prima := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAssente(6, scadeIl)) {
		t.Fatalf("avvisi sull'archivio\n%+v\natteso\n%+v", a, avvisoArchivioAssente(6, scadeIl))
	}
	if cp.chiamate != 0 || conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione IN (?, ?)`, AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato) != 0 {
		t.Errorf("%d chiamate al compressore, o avvisi per foto", cp.chiamate)
	}
	prima.Audit++
	pe.fotoUguali(t, "archivio vuoto", prima)
	roma := time.Date(2026, 9, 15, 23, 30, 0, 0, time.UTC).Add(-2 * time.Hour) // 23:30 di Roma
	for i, adesso := range []time.Time{scadeIl.Add(time.Minute), roma} {
		if n, err := pe.giroFoto(adesso); n != 0 || err != nil {
			t.Fatalf("giro %d dello stesso giorno: %d, %v", i, n, err)
		}
	}
	pe.fotoUguali(t, "stesso giorno", prima)
	domani := roma.Add(time.Hour) // 00:30 di Roma del 16/09
	for i := range 2 {
		if n, err := pe.giroFoto(domani.Add(time.Duration(i) * time.Minute)); n != 0 || err != nil {
			t.Fatalf("giro %d del giorno dopo: %d, %v", i, n, err)
		}
	}
	if a := pe.avvisiArchivio(t); len(a) != 2 || !reflect.DeepEqual(a[1], avvisoArchivioAssente(6, domani)) {
		t.Errorf("giorno dopo: %+v", a)
	}
	prima.Audit++
	pe.fotoUguali(t, "giorno dopo", prima)
}

// inventario: RIP-S-55
// D-135: ogni file conta una volta, anche se lo usano più foto. Cinque file mancanti, ognuno di due foto da comprimere,
// e cinque foto da cancellare con il file: cinque su dieci file (non su quindici foto), quindi il giro si ferma.
func TestGiroConservazioneFotoArchivioFileCondivisi(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	var chiavi []string
	for i := range 10 {
		_, _, k := pe.bustaChiusa(t, fmt.Sprintf("QR-M%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("foto condivisa %d", i%5))
		chiavi = append(chiavi, k[0])
	}
	for i := range 5 {
		pe.bustaChiusa(t, fmt.Sprintf("QR-C%d", i), "consegnata", istantePer(conservataIl), fmt.Sprintf("foto da cancellare %d", i))
	}
	pe.backup(t, "b.tar.age", backupFotoIl)
	for _, k := range chiavi[:5] {
		pe.togliIlFile(t, k)
	}
	prima := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAtteso(chiavi[:5], 10, scadeIl)) {
		t.Fatalf("avvisi sull'archivio %+v", a)
	}
	prima.Audit++
	pe.fotoUguali(t, "file condivisi", prima)
}

// inventario: RIP-S-55
// D-135, sotto la soglia il giro fa come la 144b: ogni foto senza file ha il suo avviso, le altre vanno avanti. Quattro
// file mancanti (meno di mancantiMinimi) anche se sono tutti; cinque su undici (meno della metà); cinque su dieci foto e
// un orfano (il file orfano conta fra quelli che il giro si aspetta di trovare); cinque file rovinati su cinque (contano
// solo i file che mancano).
func TestGiroConservazioneFotoPocheMancanti(t *testing.T) {
	for _, c := range []struct {
		nome                                     string
		mancanti, daCancellare, orfani, rovinati int
	}{
		{"quattro su quattro", 4, 0, 0, 0},
		{"cinque su undici", 5, 6, 0, 0},
		{"cinque su dieci e un orfano", 5, 5, 1, 0},
		{"cinque rovinati su cinque", 0, 0, 0, 5},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio") // l'archivio non è vuoto
			var mancanti []string
			for i := range c.mancanti {
				_, _, k := pe.bustaChiusa(t, fmt.Sprintf("QR-M%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("foto mancante %d", i))
				mancanti = append(mancanti, k[0])
			}
			var rovinati []string
			for i := range c.rovinati {
				_, _, k := pe.bustaChiusa(t, fmt.Sprintf("QR-R%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("foto rovinata %d", i))
				rovinati = append(rovinati, k[0])
			}
			for i := range c.daCancellare {
				pe.bustaChiusa(t, fmt.Sprintf("QR-C%d", i), "consegnata", istantePer(conservataIl), fmt.Sprintf("foto da cancellare %d", i))
			}
			var orfano string
			if c.orfani > 0 {
				orfano = pe.orfano(t, "orfano buono")
			}
			pe.backup(t, "b.tar.age", backupFotoIl)
			for _, k := range mancanti {
				pe.togliIlFile(t, k)
			}
			for _, k := range rovinati {
				pe.guastaIlFile(t, k)
			}
			if c.orfani > 0 {
				pe.backupDopoIFile(t, "c.tar.age")
			}
			n, err := pe.giroFoto(scadeIl)
			if n != int64(c.daCancellare+c.orfani) || err != nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if a := pe.avvisiArchivio(t); len(a) != 0 {
				t.Errorf("avviso sull'archivio: %+v", a)
			}
			if a := pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata); len(a) != c.mancanti+c.rovinati {
				t.Errorf("%d avvisi per foto", len(a))
			}
			if c.orfani > 0 && pe.presenteIn(t, orfano) {
				t.Error("l'orfano non è andato via")
			}
		})
	}
}

// inventario: RIP-S-55
// D-135, il disco che si stacca durante il giro: otto foto da comprimere e poi una da cancellare, più un file orfano;
// prima della prima foto spariscono tutti i file delle foto. Le prime quattro hanno il loro avviso (sotto la soglia); alla
// quinta (cinque su dieci file attesi) il giro si ferma con l'avviso sull'archivio e da lì niente: nessun avviso per le
// altre, la foto da cancellare resta, l'orfano non va in coda.
func TestGiroConservazioneFotoArchivioSparisceDuranteIlGiro(t *testing.T) {
	pe := provaEliminazione(t)
	cp := pe.conCompressore()
	var chiavi []string
	var foto []int64
	for i := range 8 {
		_, f, k := pe.bustaChiusa(t, fmt.Sprintf("QR-%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("foto inventata %d", i))
		foto, chiavi = append(foto, f[0]), append(chiavi, k[0])
	}
	_, vecchia, k := pe.bustaChiusa(t, "QR-V", "consegnata", istantePer(conservataIl), "foto da cancellare")
	chiavi = append(chiavi, k[0])
	orfano := pe.orfano(t, "orfano buono")
	pe.backupDopoIFile(t, "b.tar.age")
	pe.b.primaDellaFotoConservata = func(id int64) {
		if id == foto[0] {
			for _, k := range chiavi {
				pe.togliIlFile(t, k)
			}
		}
	}
	prima := pe.statoFoto(t)
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAtteso(chiavi[:5], 10, scadeIl)) {
		t.Fatalf("avvisi sull'archivio %+v", a)
	}
	var viste []int64
	for _, a := range pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata) {
		viste = append(viste, int64(a.Dati["photo_id"].(float64)))
	}
	if !reflect.DeepEqual(viste, foto[:4]) {
		t.Errorf("avvisi per foto %v, attesi %v", viste, foto[:4])
	}
	if cp.chiamate != 0 || conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id = ?`, vecchia[0]) != 1 ||
		conta(t, pe.d, `SELECT count(*) FROM foto_buste`) != prima.Foto || conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`) != 0 ||
		!pe.presenteIn(t, orfano) {
		t.Error("qualcosa è stato compresso, cancellato o messo in coda")
	}
}

// inventario: RIP-S-55, RIP-S-57
// D-135 per i file orfani: sei orfani, che spariscono tutti prima del primo. I primi quattro hanno il loro avviso; al
// quinto (cinque su sei) il giro si ferma con l'avviso sull'archivio; il sesto non ha avvisi.
func TestGiroOrfaniArchivioSparisceDuranteIlGiro(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	crea(t, pe.b, modulo())
	var orfani []string
	for i := range 6 {
		orfani = append(orfani, pe.orfano(t, fmt.Sprintf("orfano %d", i)))
	}
	pe.backupDopoIFile(t, "b.tar.age")
	ordinati := append([]string{}, orfani...)
	sort.Strings(ordinati)
	pe.b.primaDellOrfano = func(k string) {
		if k == ordinati[0] {
			for _, o := range orfani {
				pe.togliIlFile(t, o)
			}
		}
	}
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAtteso(ordinati[:5], 6, scadeIl)) {
		t.Fatalf("avvisi sull'archivio %+v", a)
	}
	var visti []string
	for _, a := range pe.avvisiSaltati(t, AzioneOrfanoSaltato) {
		visti = append(visti, a.ID)
	}
	if !reflect.DeepEqual(visti, ordinati[:4]) {
		t.Errorf("avvisi per file %v, attesi %v", visti, ordinati[:4])
	}
	if conta(t, pe.d, `SELECT count(*) FROM cancellazioni_media`) != 0 {
		t.Error("qualcosa in coda")
	}
}

// inventario: RIP-S-55, RIP-S-57
// D-135: contano solo i file che mancano. Cinque file orfani rovinati: cinque avvisi, nessun avviso sull'archivio.
func TestGiroOrfaniRovinatiNonFermano(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	crea(t, pe.b, modulo())
	for b := range byte(5) {
		k := hex.EncodeToString(append(make([]byte, 31), b))
		if err := os.WriteFile(filepath.Join(pe.media, k), []byte("contenuto di un altro"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	pe.backupDopoIFile(t, "b.tar.age")
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a, r := pe.avvisiArchivio(t), pe.avvisiSaltati(t, AzioneOrfanoSaltato); len(a) != 0 || len(r) != 5 {
		t.Errorf("%d avvisi sull'archivio, %d per file", len(a), len(r))
	}
}

// inventario: RIP-S-55
// D-135: l'avviso sull'archivio rifiutato (errore del database) ferma il giro con il genere «database»; niente cambia.
func TestGiroConservazioneFotoAvvisoArchivioNonScritto(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	pe.fotoSenzaFile(t, 2, 4)
	esegui(t, pe.d, `CREATE TRIGGER no_avviso BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'photo_retention.media_missing'
		BEGIN SELECT RAISE(ABORT, 'avviso rifiutato'); END`)
	prima := pe.statoFoto(t)
	n, err := pe.giroFoto(scadeIl)
	var e *ErroreConservazioneFoto
	if n != 0 || err == nil || !strings.Contains(err.Error(), "avviso rifiutato") || !errors.As(err, &e) || e.Genere() != "database" {
		t.Fatalf("giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "avviso non scritto", prima)
}

// inventario: OPS-17, RIP-S-55
// D-135 punto 1: un avviso scritto «nel futuro» (l'orologio era avanti, poi è tornato indietro) non vale per oggi, quindi
// oggi se ne scrive uno, uno solo anche se il giro riparte ogni minuto; un avviso più tardi ma dello stesso giorno del
// negozio vale invece per oggi (al più uno al giorno). Per tutti e quattro gli avvisi del giro.
func TestGiroConservazioneFotoAvvisoOrologioIndietro(t *testing.T) {
	zero := hex.EncodeToString(make([]byte, 32))
	for _, c := range []struct {
		nome, azione string
		// prepara mette a posto il caso e dà la risorsa, l'id e i dati della riga «nel futuro».
		prepara func(t *testing.T, pe *provaElimina) (risorsa, id, dati string)
	}{
		{"D-130", AzioneCancellazioneFotoSospesa, func(t *testing.T, pe *provaElimina) (string, string, string) {
			pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(conservataIl), "foto vecchia")
			pe.backup(t, "b.tar.age", backupFotoIl)
			esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
			return "photo_retention", "config", `{}`
		}},
		{"foto saltata", AzioneCompressioneFotoSaltata, func(t *testing.T, pe *provaElimina) (string, string, string) {
			pe.conCompressore()
			pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio") // l'archivio non è vuoto
			busta, foto, chiavi := pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(iniziata12), fotoJPEG(1))
			pe.backup(t, "b.tar.age", backupFotoIl)
			pe.togliIlFile(t, chiavi[0])
			return "repair", strconv.FormatInt(busta, 10), fmt.Sprintf(`{"photo_id": %d}`, foto[0])
		}},
		{"orfano saltato", AzioneOrfanoSaltato, func(t *testing.T, pe *provaElimina) (string, string, string) {
			pe.o.Imposta(scadeIl.Add(-time.Hour))
			crea(t, pe.b, modulo())
			if err := os.WriteFile(filepath.Join(pe.media, zero), []byte("contenuto di un altro"), 0o400); err != nil {
				t.Fatal(err)
			}
			pe.backupDopoIFile(t, "b.tar.age")
			return "media_object", zero, `{}`
		}},
		{"archivio", AzioneArchivioFotoMancante, func(t *testing.T, pe *provaElimina) (string, string, string) {
			pe.conCompressore()
			pe.fotoSenzaFile(t, 2, 4)
			return "photo_retention", "media", `{}`
		}},
	} {
		for _, f := range []struct {
			nome   string
			quando time.Time
			nuovi  int
		}{
			{"tre giorni dopo", scadeIl.AddDate(0, 0, 3), 1},
			{"il giorno dopo a mezzanotte e mezza di Roma", time.Date(2026, 9, 15, 22, 30, 0, 0, time.UTC), 1},
			{"più tardi lo stesso giorno", scadeIl.Add(13 * time.Hour), 0}, // 23:00 di Roma
		} {
			t.Run(c.nome+", "+f.nome, func(t *testing.T) {
				pe := provaEliminazione(t)
				risorsa, id, dati := c.prepara(t, pe)
				esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?, ?, ?,
					'skipped', ?, ?)`, c.azione, risorsa, id, dati, f.quando.Format(db.FormatoIstante))
				for i := range 3 {
					if _, err := pe.giroFoto(scadeIl.Add(time.Duration(i) * time.Minute)); err != nil {
						t.Fatalf("giro %d: %v", i, err)
					}
				}
				if n := conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, c.azione); n != 1+f.nuovi {
					t.Errorf("%d righe, attese %d", n, 1+f.nuovi)
				}
			})
		}
	}
}

// inventario: OPS-17, RIP-S-55
// Revisione 144b-bis: «oggi» di avvisoGiaOggi è il giorno del negozio anche nei giorni del cambio dell'ora, che a Roma
// durano 25 ore (25/10/2026) o 23 (29/03/2026): una riga delle 23:30 di Roma del giorno lungo vale per quel giorno, una
// delle 00:30 di Roma del giorno dopo quello corto no.
func TestAvvisoGiaOggiCambioDellOra(t *testing.T) {
	pe := provaEliminazione(t)
	for _, c := range []struct {
		nome         string
		riga, adesso time.Time
		fatto        bool
	}{
		{"giorno di 25 ore, riga alle 23:30", time.Date(2026, 10, 25, 22, 30, 0, 0, time.UTC), time.Date(2026, 10, 25, 9, 0, 0, 0, time.UTC), true},
		{"giorno di 25 ore, riga alle 00:30", time.Date(2026, 10, 24, 22, 30, 0, 0, time.UTC), time.Date(2026, 10, 25, 9, 0, 0, 0, time.UTC), true},
		{"giorno di 23 ore, riga del giorno dopo", time.Date(2026, 3, 29, 22, 30, 0, 0, time.UTC), time.Date(2026, 3, 29, 9, 0, 0, 0, time.UTC), false},
		{"giorno di 23 ore, riga alle 23:30", time.Date(2026, 3, 29, 21, 30, 0, 0, time.UTC), time.Date(2026, 3, 29, 9, 0, 0, 0, time.UTC), true},
	} {
		t.Run(c.nome, func(t *testing.T) {
			esegui(t, pe.d, `DELETE FROM eventi_audit WHERE azione = ?`, AzioneArchivioFotoMancante)
			esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
				'photo_retention', 'media', 'skipped', '{}', ?)`, AzioneArchivioFotoMancante, c.riga.Format(db.FormatoIstante))
			fatto, err := avvisoGiaOggi(t.Context(), pe.d.Lettura, c.adesso, AzioneArchivioFotoMancante, "photo_retention", "media", 0)
			if err != nil || fatto != c.fatto {
				t.Errorf("avvisoGiaOggi: %v, %v; atteso %v", fatto, err, c.fatto)
			}
		})
	}
}

// inventario: RIP-S-55
// Revisione 144b-bis: una foto che il processo delle immagini rifiuta (image_rejected) non è un file mancante. Cinque foto
// da comprimere che non sono foto: cinque avvisi per foto, nessun avviso sull'archivio.
func TestGiroConservazioneFotoArchivioRifiutateNonFermano(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	for i := range 5 {
		pe.bustaChiusa(t, fmt.Sprintf("QR-N%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("non è una foto, ma una foto lunga %d", i))
	}
	pe.backup(t, "b.tar.age", backupFotoIl)
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	a, r := pe.avvisiArchivio(t), pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)
	if len(a) != 0 || len(r) != 5 {
		t.Fatalf("%d avvisi sull'archivio, %d per foto", len(a), len(r))
	}
	for _, x := range r {
		if x.Dati["reason"] != "image_rejected" {
			t.Errorf("motivo %v", x.Dati["reason"])
		}
	}
}

// fotoConFile crea da cancellare foto di 24 mesi e poi da comprimere foto di 12 mesi (una busta ciascuna, il codice QR con
// il prefisso qr), con i file al loro posto, e ne dà gli id e le chiavi.
func (pe *provaElimina) fotoConFile(t *testing.T, qr string, daCancellare, daComprimere int) (foto []int64, chiavi []string) {
	t.Helper()
	for i := range daCancellare + daComprimere {
		iniziata := conservataIl
		if i >= daCancellare {
			iniziata = iniziata12
		}
		_, f, k := pe.bustaChiusa(t, fmt.Sprintf("%s-%03d", qr, i), "consegnata", istantePer(iniziata), fmt.Sprintf("foto %s %d", qr, i))
		foto, chiavi = append(foto, f[0]), append(chiavi, k[0])
	}
	return foto, chiavi
}

// via toglie la cartella dell'archivio come dice il caso («spostata», «link a un disco non montato», «vuota») e dà la
// funzione che la rimette com'era.
func (pe *provaElimina) via(t *testing.T, come string) func() {
	t.Helper()
	altrove := pe.media + "-altrove"
	if err := os.Rename(pe.media, altrove); err != nil {
		t.Fatal(err)
	}
	rimetti := func() {
		_ = os.Remove(pe.media)
		_ = os.RemoveAll(pe.media + "-vuota")
		if err := os.Rename(altrove, pe.media); err != nil {
			t.Fatal(err)
		}
	}
	switch come {
	case "link a un disco non montato":
		if err := os.Symlink(pe.media+"-disco-non-montato", pe.media); err != nil {
			t.Fatal(err)
		}
	case "vuota":
		if err := os.Mkdir(pe.media, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return rimetti
}

// inventario: RIP-S-55
// D-135 aggiornata (coordinatore, 03/12/2026, domanda 1 e MEDIA della revisione): la cartella dell'archivio che non c'è
// (spostata, o un link a un disco non montato) vale come archivio vuoto. Il caso del revisore: 6 foto da cancellare e 4
// da comprimere; con la 144b le 6 si cancellavano e la prima da comprimere fermava il giro con «compressione». Ora il giro
// si ferma prima di toccare qualcosa, senza errore, con un avviso sull'archivio (media_unavailable). Anche con una sola foto
// candidata: senza cartella non c'è dubbio, la soglia non serve. Lo stesso giorno nessun altro avviso.
func TestGiroConservazioneFotoCartellaArchivioAssente(t *testing.T) {
	for _, c := range []struct {
		nome, come                 string
		daCancellare, daComprimere int
	}{
		{"spostata, 6 e 4", "spostata", 6, 4},
		{"link a un disco non montato, 6 e 4", "link a un disco non montato", 6, 4},
		{"spostata, una sola da cancellare", "spostata", 1, 0},
		{"vuota, una sola da cancellare", "vuota", 1, 0},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			cp := pe.conCompressore()
			pe.fotoConFile(t, "QR", c.daCancellare, c.daComprimere)
			pe.backup(t, "b.tar.age", backupFotoIl)
			prima := pe.statoFoto(t)
			rimetti := pe.via(t, c.come)
			for i := range 2 {
				if n, err := pe.giroFoto(scadeIl.Add(time.Duration(i) * time.Minute)); n != 0 || err != nil {
					t.Fatalf("giro %d: %d, %v", i, n, err)
				}
			}
			rimetti()
			n := c.daCancellare + c.daComprimere
			if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAssente(n, scadeIl)) {
				t.Fatalf("avvisi sull'archivio\n%+v\natteso\n%+v", a, avvisoArchivioAssente(n, scadeIl))
			}
			if cp.chiamate != 0 || conta(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione IN (?, ?)`, AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato) != 0 {
				t.Errorf("%d chiamate al compressore, o avvisi per foto", cp.chiamate)
			}
			prima.Audit++
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: gli errori di sistema sulla cartella dell'archivio non diventano «manca». La cartella che c'è ma è un
// file ferma il giro come nella 144b: con la chiave della cancellazione buona alla scelta degli orfani (genere «archivio»),
// con la chiave rovinata alla prima foto da comprimere (genere «compressione»). Niente avviso sull'archivio, niente
// cancellato.
func TestGiroConservazioneFotoCartellaArchivioErrori(t *testing.T) {
	for _, c := range []struct {
		nome     string
		rovinata bool
		genere   string
	}{
		{"chiave buona", false, "archivio"},
		{"chiave rovinata", true, "compressione"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			pe.fotoConFile(t, "QR", 6, 4)
			pe.backup(t, "b.tar.age", backupFotoIl)
			if c.rovinata {
				esegui(t, pe.d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'rovinato', ?)`, ChiaveMesiEliminaFoto, istanteProva)
			}
			prima := pe.statoFoto(t)
			rimetti := pe.via(t, "spostata")
			if err := os.WriteFile(pe.media, []byte("non una cartella"), 0o600); err != nil {
				t.Fatal(err)
			}
			n, err := pe.giroFoto(scadeIl)
			rimetti()
			var e *ErroreConservazioneFoto
			if n != 0 || !errors.As(err, &e) || e.Genere() != c.genere {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if a := pe.avvisiArchivio(t); len(a) != 0 {
				t.Errorf("avviso sull'archivio %+v", a)
			}
			if c.rovinata {
				prima.Audit++ // l'avviso della D-130
			}
			pe.fotoUguali(t, c.nome, prima)
		})
	}
}

// inventario: RIP-S-55
// D-135 aggiornata (seconda MEDIA della revisione): il blocco si sblocca da solo. Cinque file persi davvero con l'archivio
// al suo posto. Il primo giorno, con due sole altre candidate, il giro si ferma (5 su 7) e l'avviso sull'archivio elenca le
// chiavi; con sei altre (5 su 11) il giro scrive i cinque avvisi per foto. Dal giorno dopo quei cinque file sono «noti come
// persi» e non contano più né fra i mancanti né fra gli attesi: il giro non si ferma, le altre foto si lavorano, e le
// cinque foto ricevono il loro avviso, uno al giorno ciascuna.
func TestGiroConservazioneFotoFilePersiNoti(t *testing.T) {
	for _, c := range []struct {
		nome  string
		altre int
		ferma bool
	}{
		{"il primo giorno si ferma", 2, true},
		{"il primo giorno avvisa", 6, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			persi, chiaviPerse := pe.fotoConFile(t, "QR-P", 0, 5)
			pe.fotoConFile(t, "QR-A", c.altre, 0)
			pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio") // l'archivio non è mai vuoto
			pe.backup(t, "b.tar.age", backupFotoIl)
			for _, k := range chiaviPerse {
				pe.togliIlFile(t, k)
			}
			n, err := pe.giroFoto(scadeIl)
			if err != nil {
				t.Fatalf("primo giorno: %v", err)
			}
			if c.ferma {
				if a := pe.avvisiArchivio(t); n != 0 || len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAtteso(chiaviPerse, 5+c.altre, scadeIl)) {
					t.Fatalf("primo giorno: %d, %+v", n, a)
				}
			} else if a := pe.avvisiArchivio(t); n != int64(c.altre) || len(a) != 0 || len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)) != 5 {
				t.Fatalf("primo giorno: %d, %+v", n, a)
			}
			// Il giorno dopo c'è un'altra foto da cancellare, con il file.
			_, nuova, _ := pe.bustaChiusa(t, "QR-N", "consegnata", istantePer(conservataIl), "foto del giorno dopo")
			attese := int64(1)
			if c.ferma {
				attese += int64(c.altre)
			}
			domani := scadeIl.Add(24 * time.Hour)
			if n, err := pe.giroFoto(domani); n != attese || err != nil {
				t.Fatalf("giorno dopo: %d, %v", n, err)
			}
			if a := pe.avvisiArchivio(t); len(a) != map[bool]int{true: 1, false: 0}[c.ferma] {
				t.Errorf("giorno dopo: %d avvisi sull'archivio", len(a))
			}
			if conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id = ?`, nuova[0]) != 0 {
				t.Error("la foto del giorno dopo non si è cancellata")
			}
			conta5 := func(giorni int) {
				t.Helper()
				per := map[float64]int{}
				for _, a := range pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata) {
					per[a.Dati["photo_id"].(float64)]++
				}
				for _, f := range persi {
					if per[float64(f)] != giorni {
						t.Errorf("foto %d: %d avvisi, attesi %d", f, per[float64(f)], giorni)
					}
				}
			}
			primo := 1
			if c.ferma {
				primo = 0
			}
			conta5(primo + 1)
			if _, err := pe.giroFoto(domani.Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			conta5(primo + 1)
			if n, err := pe.giroFoto(domani.Add(24 * time.Hour)); n != 0 || err != nil {
				t.Fatalf("terzo giorno: %d, %v", n, err)
			}
			conta5(primo + 2)
		})
	}
}

// inventario: RIP-S-55
// D-135 aggiornata, il test del coordinatore: i file noti come persi non nascondono il disco smontato. Il primo giorno
// cinque file persi davvero (5 su 11: un avviso per foto, le altre lavorate). Il secondo giorno arrivano sei foto da
// cancellare e il disco si smonta (cartella vuota, o che non c'è), o spariscono solo i file nuovi con l'archivio presente
// (6 su 7 file non noti): il giro si ferma lo stesso, senza cancellazioni.
func TestGiroConservazioneFotoDiscoSmontatoDopoFileNoti(t *testing.T) {
	for _, come := range []string{"vuota", "spostata", "solo i file nuovi"} {
		t.Run(come, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			_, chiaviPerse := pe.fotoConFile(t, "QR-P", 0, 5)
			pe.fotoConFile(t, "QR-A", 6, 0)
			pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio")
			pe.backup(t, "b.tar.age", backupFotoIl)
			for _, k := range chiaviPerse {
				pe.togliIlFile(t, k)
			}
			if n, err := pe.giroFoto(scadeIl); n != 6 || err != nil {
				t.Fatalf("primo giorno: %d, %v", n, err)
			}
			nuove := []string{}
			for i := range 6 {
				_, _, k := pe.bustaChiusa(t, fmt.Sprintf("QR-N%d", i), "consegnata", istantePer(conservataIl), fmt.Sprintf("foto nuova %d", i))
				nuove = append(nuove, k[0])
			}
			altro := pe.orfano(t, "un file che resta")
			domani := scadeIl.Add(24 * time.Hour)
			var n int64
			var err error
			var prima statoFoto
			if come == "solo i file nuovi" {
				for _, k := range nuove {
					pe.togliIlFile(t, k)
				}
				prima = pe.statoFoto(t)
				n, err = pe.giroFoto(domani)
			} else {
				prima = pe.statoFoto(t)
				rimetti := pe.via(t, come)
				n, err = pe.giroFoto(domani)
				rimetti()
			}
			if n != 0 || err != nil {
				t.Fatalf("secondo giorno: %d, %v", n, err)
			}
			a := pe.avvisiArchivio(t)
			atteso := avvisoArchivioAssente(11, domani)
			if come == "solo i file nuovi" {
				atteso = avvisoArchivioAtteso(nuove, 7, domani)
			}
			if len(a) != 1 || !reflect.DeepEqual(a[0], atteso) {
				t.Fatalf("avvisi sull'archivio\n%+v\natteso\n%+v", a, atteso)
			}
			prima.Audit++
			pe.fotoUguali(t, come, prima)
			if !pe.presenteIn(t, altro) {
				t.Error("il file orfano è andato via")
			}
		})
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: un errore del database leggendo gli avvisi passati (i file noti come persi) ferma il giro con il
// genere «database»; niente cambia. Il guasto: una riga d'audit con i dati che non sono JSON, scritta scavalcando i
// controlli dello schema.
func TestGiroConservazioneFotoNotiNonLeggibili(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	pe.fotoConFile(t, "QR", 2, 1)
	pe.backup(t, "b.tar.age", backupFotoIl)
	conn, err := pe.d.Scrittura.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`PRAGMA ignore_check_constraints = ON`,
		`INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention',
			'photo_retention.compression_skipped', 'repair', '999', 'skipped', 'non è JSON', '` + scadeIl.Add(-24*time.Hour).Format(db.FormatoIstante) + `')`,
		`PRAGMA ignore_check_constraints = OFF`} {
		if _, err := conn.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	_ = conn.Close()
	prima := pe.statoFoto(t)
	n, err := pe.giroFoto(scadeIl)
	var e *ErroreConservazioneFoto
	if n != 0 || !errors.As(err, &e) || e.Genere() != "database" || !strings.Contains(err.Error(), "JSON") {
		t.Fatalf("giro: %d, %v", n, err)
	}
	pe.fotoUguali(t, "avvisi passati illeggibili", prima)
}

// inventario: RIP-S-55
// D-135 aggiornata: sono «noti come persi» solo i file degli avvisi dei giorni prima. Lo stesso giorno, un secondo giro
// conta ancora i file che il primo ha trovato mancanti. Tre foto che non sono foto (il file c'è, image_rejected) e
// quattro senza file: il primo giro scrive gli avvisi per foto (4 su 7). Poi sparisce anche un file delle tre e il giro
// riparte nello stesso giorno: 5 su 7, si ferma. Oppure il primo giro si ferma già (5 su 7, con le chiavi nell'avviso) e
// il secondo dello stesso giorno si ferma ancora: nessun avviso per foto.
func TestGiroConservazioneFotoNotiSoloDeiGiorniPrima(t *testing.T) {
	for _, c := range []struct {
		nome   string
		persi  int
		perdi1 bool // un file sparisce fra il primo e il secondo giro
	}{
		{"avvisi per foto di oggi", 4, true},
		{"avviso sull'archivio di oggi", 5, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio")
			_, persi := pe.fotoConFile(t, "QR-P", 0, c.persi)
			var rifiutate []string
			for i := range 7 - c.persi {
				_, _, k := pe.bustaChiusa(t, fmt.Sprintf("QR-R%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("non è una foto, ma una foto lunga %d", i))
				rifiutate = append(rifiutate, k[0])
			}
			pe.backup(t, "b.tar.age", backupFotoIl)
			for _, k := range persi {
				pe.togliIlFile(t, k)
			}
			if _, err := pe.giroFoto(scadeIl); err != nil {
				t.Fatal(err)
			}
			if c.perdi1 {
				if a := pe.avvisiArchivio(t); len(a) != 0 {
					t.Fatalf("primo giro: %+v", a)
				}
				pe.togliIlFile(t, rifiutate[0])
				persi = append(persi, rifiutate[0])
			}
			prima := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata))
			if n, err := pe.giroFoto(scadeIl.Add(time.Hour)); n != 0 || err != nil {
				t.Fatalf("secondo giro: %d, %v", n, err)
			}
			if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0].Dati["missing_keys"], avvisoArchivioAtteso(persi, 7, scadeIl).Dati["missing_keys"]) {
				t.Errorf("avvisi sull'archivio %+v", a)
			}
			if dopo := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)); dopo != prima {
				t.Errorf("avvisi per foto da %d a %d", prima, dopo)
			}
		})
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: sono «noti come persi» solo i file degli avvisi con il motivo file_missing. Il primo giorno sei foto
// che non sono foto (image_rejected, il file c'è); il giorno dopo cinque foto nuove senza file: 5 su 11, sotto la soglia,
// cinque avvisi per foto e nessun avviso sull'archivio.
func TestGiroConservazioneFotoNotiSoloFileMancanti(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	for i := range 6 {
		pe.bustaChiusa(t, fmt.Sprintf("QR-R%d", i), "consegnata", istantePer(iniziata12), fmt.Sprintf("non è una foto, ma una foto lunga %d", i))
	}
	pe.backup(t, "b.tar.age", backupFotoIl)
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil || len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)) != 6 {
		t.Fatalf("primo giorno: %d, %v", n, err)
	}
	_, persi := pe.fotoConFile(t, "QR-P", 0, 5)
	for _, k := range persi {
		pe.togliIlFile(t, k)
	}
	if n, err := pe.giroFoto(scadeIl.Add(24 * time.Hour)); n != 0 || err != nil {
		t.Fatalf("giorno dopo: %d, %v", n, err)
	}
	mancanti := 0
	for _, a := range pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata) {
		if a.Dati["reason"] == "file_missing" {
			mancanti++
		}
	}
	if a := pe.avvisiArchivio(t); len(a) != 0 || mancanti != 5 {
		t.Errorf("%d avvisi sull'archivio, %d per foto senza file", len(a), mancanti)
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: l'archivio vuoto o senza cartella ferma il giro solo se ci sono foto candidate. Senza nessuna foto da
// cancellare o da comprimere (un negozio appena aperto, o le foto tutte troppo giovani) il giro finisce senza avvisi.
func TestGiroConservazioneFotoArchivioVuotoSenzaCandidate(t *testing.T) {
	for _, come := range []string{"vuota", "spostata"} {
		t.Run(come, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			pe.bustaChiusa(t, "QR-G", "consegnata", istantePer(scadeIl.AddDate(0, -1, 0)), "foto giovane")
			pe.backup(t, "b.tar.age", backupFotoIl)
			if come == "vuota" {
				for _, e := range pe.statoFoto(t).File {
					pe.togliIlFile(t, e)
				}
			} else {
				defer pe.via(t, come)()
			}
			if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
				t.Fatalf("giro: %d, %v", n, err)
			}
			if a := pe.avvisiArchivio(t); len(a) != 0 {
				t.Errorf("avviso sull'archivio senza candidate: %+v", a)
			}
		})
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: nell'avviso dell'archivio che non c'è ogni file conta una volta. Due foto da cancellare con lo stesso
// file e la cartella spostata: un file mancante su uno.
func TestGiroConservazioneFotoArchivioAssenteFileCondiviso(t *testing.T) {
	pe := provaEliminazione(t)
	pe.bustaChiusa(t, "QR-A", "consegnata", istantePer(conservataIl), "la stessa foto")
	pe.bustaChiusa(t, "QR-B", "consegnata", istantePer(conservataIl), "la stessa foto")
	pe.backup(t, "b.tar.age", backupFotoIl)
	rimetti := pe.via(t, "spostata")
	n, err := pe.giroFoto(scadeIl)
	rimetti()
	if n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAssente(1, scadeIl)) {
		t.Errorf("avvisi sull'archivio %+v", a)
	}
}

// inventario: RIP-S-55
// Revisione della seconda parte: l'archivio che non c'è o è vuoto ferma il giro anche quando tutte le foto candidate sono
// note come perse (nessun file atteso fuori dai noti). Il primo giorno cinque file persi su 11 (avvisi per foto, le altre
// cancellate); il secondo giorno nessuna candidata nuova e il disco smontato: un avviso media_unavailable sulle cinque
// chiavi, nessun avviso per foto, niente cambiato.
func TestGiroConservazioneFotoDiscoSmontatoSoloNoti(t *testing.T) {
	for _, come := range []string{"vuota", "spostata"} {
		t.Run(come, func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			_, chiaviPerse := pe.fotoConFile(t, "QR-P", 0, 5)
			pe.fotoConFile(t, "QR-A", 6, 0)
			pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio")
			pe.backup(t, "b.tar.age", backupFotoIl)
			for _, k := range chiaviPerse {
				pe.togliIlFile(t, k)
			}
			if n, err := pe.giroFoto(scadeIl); n != 6 || err != nil {
				t.Fatalf("primo giorno: %d, %v", n, err)
			}
			perFoto := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata))
			prima := pe.statoFoto(t)
			domani := scadeIl.Add(24 * time.Hour)
			rimetti := pe.via(t, come)
			n, err := pe.giroFoto(domani)
			rimetti()
			if n != 0 || err != nil {
				t.Fatalf("secondo giorno: %d, %v", n, err)
			}
			if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAssente(5, domani)) {
				t.Fatalf("avvisi sull'archivio\n%+v\natteso\n%+v", a, avvisoArchivioAssente(5, domani))
			}
			if dopo := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)); dopo != perFoto {
				t.Errorf("avvisi per foto da %d a %d", perFoto, dopo)
			}
			prima.Audit++
			pe.fotoUguali(t, come, prima)
		})
	}
}
