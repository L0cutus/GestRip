package media_test

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/importer"
	"github.com/L0cutus/gestrip/internal/media"
)

// nonOggetti sono le colonne dello schema che per il nome (sembraUnFile) sembrano puntare a un file dell'archivio e non
// lo fanno, con il perché. È l'elenco esplicito, come figlieBusta della 139: una colonna nuova che sembra un file deve
// stare qui o in Riferimenti (slice 144: un file che una riga usa e che Riferimenti non conosce sarebbe preso per orfano e
// cancellato per sempre).
var nonOggetti = map[media.Riferimento]string{
	{Tabella: "impostazioni", Colonna: "chiave"}:        "il nome di un'impostazione",
	{Tabella: "cancellazioni_media", Colonna: "chiave"}: "la coda stessa: una chiave in coda è da cancellare, non usata (la raccolta degli orfani la salta a parte)",
	// Le impronte e i nomi delle righe che nominano un file: la chiave è la forma esadecimale dell'impronta (CHECK), e il
	// nome è quello mostrato, non l'indirizzo nell'archivio.
	{Tabella: "foto_buste", Colonna: "sha256"}:                 "impronta della riga, uguale alla chiave",
	{Tabella: "foto_buste", Colonna: "nome_file"}:              "nome mostrato della foto",
	{Tabella: "foto_buste", Colonna: "foto_busta"}:             "segno della foto della busta (0 o 1)",
	{Tabella: "foto_vendite", Colonna: "sha256"}:               "impronta della riga, uguale alla chiave",
	{Tabella: "foto_vendite", Colonna: "nome_file"}:            "nome mostrato della foto",
	{Tabella: "foto_revisioni_vendite", Colonna: "sha256"}:     "impronta della riga, uguale alla chiave",
	{Tabella: "foto_revisioni_vendite", Colonna: "nome_file"}:  "nome mostrato della foto",
	{Tabella: "documenti_storici", Colonna: "sha256"}:          "impronta della riga, uguale alla chiave",
	{Tabella: "documenti_storici", Colonna: "nome_file_flask"}: "nome del PDF nel Flask, non un file dell'archivio",
	{Tabella: "immagini_negozio", Colonna: "sha256"}:           "impronta della riga, uguale alla chiave",
	{Tabella: "immagini_negozio", Colonna: "nome_file"}:        "nome mostrato dell'immagine",
	// La firma della consegna: il file è firma_chiave (in Riferimenti); le altre colonne sono i suoi dati.
	{Tabella: "buste", Colonna: "firma_il"}:          "ora della firma",
	{Tabella: "buste", Colonna: "firma_ritirata_da"}: "nome di chi ha ritirato",
	{Tabella: "buste", Colonna: "firma_byte"}:        "dimensione della firma",
	{Tabella: "invii_foto", Colonna: "foto_id"}:      "id di una riga di foto_buste, non un file (la riga ha la sua chiave)",
	// Impronte di segreti (token, codici, password): non sono file.
	{Tabella: "buste", Colonna: "hash_token_pubblico"}:             "impronta del token del link del cliente",
	{Tabella: "lotti_avviso", Colonna: "hash_token"}:               "impronta del codice del link del lotto (slice 198)",
	{Tabella: "buste", Colonna: "hash_codice_flask"}:               "impronta del codice del Flask",
	{Tabella: "revisioni_vendite", Colonna: "hash_token_pubblico"}: "impronta del token del link della vendita",
	{Tabella: "codici_primo_titolare", Colonna: "hash_codice"}:     "impronta del codice del primo titolare",
	{Tabella: "inviti_utenti", Colonna: "hash_token"}:              "impronta del token dell'invito",
	{Tabella: "reset_password", Colonna: "hash_token"}:             "impronta del token del reset",
	{Tabella: "sessioni", Colonna: "impronta"}:                     "impronta del codice della sessione sul server",
	{Tabella: "token_telegram", Colonna: "hash_token"}:             "impronta del gettone Telegram",
	{Tabella: "utenti", Colonna: "hash_password"}:                  "impronta della password",
	// Import e migrazioni: impronte di file fuori dall'archivio.
	{Tabella: "import_standalone", Colonna: "sha256_sorgente"}:      "impronta del database dello standalone importato",
	{Tabella: "cattura_import_flask", Colonna: "sha256_sorgente"}:   "impronta del database del Flask",
	{Tabella: "cattura_import_flask", Colonna: "sha256_cattura"}:    "impronta della cattura del Flask",
	{Tabella: "cattura_import_flask", Colonna: "file_accanto_json"}: "elenco dei file accanto al database del Flask, fuori dall'archivio",
	{Tabella: "schema_migrations", Colonna: "sha256"}:               "impronta di una migrazione",
	// I backup: archivi cifrati fuori dall'archivio dei media (cartella, chiavetta, sftp), con impronta e conteggi.
	{Tabella: "archivi_solo_rotazione", Colonna: "archivio"}:      "percorso di un archivio di backup, fuori da media/",
	{Tabella: "archivi_solo_rotazione", Colonna: "sha256"}:        "impronta dell'archivio di backup",
	{Tabella: "verifiche_backup", Colonna: "archivio"}:            "percorso di un archivio di backup, fuori da media/",
	{Tabella: "verifiche_backup", Colonna: "sha256"}:              "impronta dell'archivio di backup",
	{Tabella: "verifiche_backup", Colonna: "media_rovinati"}:      "quanti file rovinati nel backup",
	{Tabella: "verifiche_backup", Colonna: "media_rovinati_nomi"}: "nomi dei file rovinati dentro il backup, solo per il messaggio",
	{Tabella: "esecuzioni_backup", Colonna: "archivio"}:           "percorso di un archivio di backup, fuori da media/",
	{Tabella: "copie_remote", Colonna: "archivio"}:                "percorso di un archivio di backup, fuori da media/",
	{Tabella: "prove_ripristino", Colonna: "archivio"}:            "percorso di un archivio di backup, fuori da media/",
	{Tabella: "prove_ripristino", Colonna: "sha256"}:              "impronta dell'archivio di backup",
	{Tabella: "prove_ripristino", Colonna: "media_rovinati"}:      "quanti file rovinati nel backup",
	{Tabella: "prove_remote", Colonna: "archivio"}:                "percorso di un archivio di backup, fuori da media/",
	{Tabella: "prove_remote", Colonna: "sha256"}:                  "impronta dell'archivio di backup",
	{Tabella: "prove_remote", Colonna: "media_rovinati"}:          "quanti file rovinati nel backup",
	// Parole uguali, altro senso.
	{Tabella: "messaggi_in_uscita", Colonna: "oggetto"}:         "oggetto di un'email",
	{Tabella: "vendite", Colonna: "anno_documento"}:             "numero del documento di cortesia",
	{Tabella: "vendite", Colonna: "numero_documento"}:           "numero del documento di cortesia",
	{Tabella: "revisioni_vendite", Colonna: "anno_documento"}:   "numero del documento di cortesia",
	{Tabella: "revisioni_vendite", Colonna: "numero_documento"}: "numero del documento di cortesia",
	{Tabella: "righe_emergenza", Colonna: "anno_documento"}:     "numero del documento del registro di emergenza",
}

// reSembraUnFile sono le parole che, nel nome di una colonna, fanno pensare a un file dell'archivio.
var reSembraUnFile = regexp.MustCompile(`(?i)chiave|sha|impronta|hash|file|archivio|percorso|media|oggetto|allegat|pdf|audio|` +
	`immagin|document|firma|foto|logo|icon|blob|path|key`)

// reIndirizzoContenuto trova nel CREATE TABLE le colonne vincolate alla forma di un indirizzo di contenuto (64 cifre, o
// uguali all'esadecimale di un'impronta).
var reIndirizzoContenuto = regexp.MustCompile(`(?i)length\(\s*"?(\w+)"?\s*\)\s*=\s*64|"?(\w+)"?\s*=\s*lower\(\s*hex\(`)

// inventario: RIP-S-57, RIP-S-55
// media.Riferimenti è l'elenco unico delle colonne che nominano un oggetto dell'archivio: la pulizia non cancella un
// oggetto che una di loro nomina, e la raccolta degli orfani (144) non mette in coda un file che una di loro nomina.
// Questo test fallisce se nello schema migrato c'è una colonna che sembra puntare a un file (il nome con una delle parole
// di reSembraUnFile, o un vincolo da indirizzo di contenuto nel CREATE TABLE) e non sta né in Riferimenti né in
// nonOggetti, se uno dei due elenchi nomina una colonna che non c'è, e se Riferimenti non copre ogni colonna di
// referenced?/1 dello standalone (importer.ColonneMedia tradotte con importer.Mappa, tranne la coda).
func TestRiferimentiCopronoLoSchema(t *testing.T) {
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(context.Background(), clock.NuovoFinto(time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	r, err := d.Lettura.Query(`SELECT m.name, c.name FROM sqlite_schema m, pragma_table_info(m.name) c
		WHERE m.type = 'table' ORDER BY m.name, c.cid`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var colonne []media.Riferimento
	for r.Next() {
		var c media.Riferimento
		if err := r.Scan(&c.Tabella, &c.Colonna); err != nil {
			t.Fatal(err)
		}
		colonne = append(colonne, c)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	vincolate := map[media.Riferimento]bool{}
	rs, err := d.Lettura.Query(`SELECT name, sql FROM sqlite_schema WHERE type = 'table' AND sql IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	for rs.Next() {
		var tab, q string
		if err := rs.Scan(&tab, &q); err != nil {
			t.Fatal(err)
		}
		for _, m := range reIndirizzoContenuto.FindAllStringSubmatch(q, -1) {
			vincolate[media.Riferimento{Tabella: tab, Colonna: m[1] + m[2]}] = true
		}
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		t.Fatal(err)
	}
	if len(vincolate) == 0 {
		t.Error("nessuna colonna con il vincolo dell'indirizzo di contenuto: reIndirizzoContenuto non trova più niente")
	}
	for c := range vincolate {
		if !slices.Contains(colonne, c) {
			t.Errorf("%s.%s: vincolo letto male, la colonna non c'è", c.Tabella, c.Colonna)
		}
	}
	for _, c := range colonne {
		if !reSembraUnFile.MatchString(c.Colonna) && !vincolate[c] {
			continue
		}
		if _, ok := nonOggetti[c]; !ok && !slices.Contains(media.Riferimenti, c) {
			t.Errorf("%s.%s sembra puntare a un file dell'archivio: va in media.Riferimenti (la pulizia e la raccolta degli orfani "+
				"devono saperlo) o in nonOggetti con il perché", c.Tabella, c.Colonna)
		}
	}
	for c := range nonOggetti {
		if slices.Contains(media.Riferimenti, c) {
			t.Errorf("%s.%s è sia in Riferimenti sia in nonOggetti", c.Tabella, c.Colonna)
		}
	}
	for _, c := range append(slices.Clone(media.Riferimenti), keys(nonOggetti)...) {
		if !slices.Contains(colonne, c) {
			t.Errorf("%s.%s non c'è nello schema", c.Tabella, c.Colonna)
		}
	}
	var dallImport []media.Riferimento
	for _, cm := range importer.ColonneMedia {
		if cm.Facoltativo {
			continue // media_deletion_jobs: la coda
		}
		g, ok := traduci(cm.Tabella, cm.Chiave)
		if !ok {
			t.Errorf("%s.%s senza traduzione in importer.Mappa", cm.Tabella, cm.Chiave)
			continue
		}
		dallImport = append(dallImport, g)
	}
	a, b := slices.Clone(media.Riferimenti), slices.Clone(dallImport)
	ordina(a)
	ordina(b)
	if !slices.Equal(a, b) {
		t.Errorf("media.Riferimenti %v,\nreferenced?/1 dello standalone %v", a, b)
	}
}

func keys(m map[media.Riferimento]string) []media.Riferimento {
	var v []media.Riferimento
	for k := range m {
		v = append(v, k)
	}
	return v
}

func ordina(v []media.Riferimento) {
	slices.SortFunc(v, func(x, y media.Riferimento) int {
		return strings.Compare(x.Tabella+"."+x.Colonna, y.Tabella+"."+y.Colonna)
	})
}

func traduci(tabella, colonna string) (media.Riferimento, bool) {
	for _, t := range importer.Mappa {
		if t.Standalone != tabella {
			continue
		}
		for _, c := range t.Colonne {
			if c.Standalone == colonna {
				return media.Riferimento{Tabella: t.Go, Colonna: c.Go}, true
			}
		}
	}
	return media.Riferimento{}, false
}
