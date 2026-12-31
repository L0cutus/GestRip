package importer

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/db"
)

// inventario: OPS-07
// I resti di un import interrotto senza pulizia (SIGKILL, corrente) nella cartella della
// destinazione fermano l'import prima di qualsiasi lavoro: l'import non li cancella da solo.
func TestAvanziDiUnImportInterrotto(t *testing.T) {
	dir, o := preparaImport(t, nil)
	resti := filepath.Join(dir, ".gestrip-import-123456")
	if err := os.Mkdir(resti, 0o700); err != nil {
		t.Fatal(err)
	}
	scriviFile(t, filepath.Join(resti, "sorgente.db"))
	prima := fileDi(t, dir)
	_, err := Importa(context.Background(), o)
	if err == nil || !strings.Contains(err.Error(), "resti di un import interrotto") || !strings.Contains(err.Error(), resti) {
		t.Errorf("errore %v", err)
	}
	if dopo := fileDi(t, dir); !reflect.DeepEqual(prima, dopo) {
		t.Errorf("file prima %v, dopo %v", prima, dopo)
	}
	if _, err := os.Stat(filepath.Join(resti, "sorgente.db")); err != nil {
		t.Errorf("i resti sono stati toccati: %v", err)
	}
}

// cartelleConMetacaratteri sono nomi di cartella con i caratteri speciali di filepath.Glob, ognuno
// con una cartella vicina che il nome, letto come schema, prenderebbe al suo posto.
var cartelleConMetacaratteri = []struct{ nome, vicina string }{
	{"negozio[", "negozio1"},
	{"negozio[1]", "negozio1"},
	{"negozio*", "negozio-vicino"},
	{"negozio?", "negozioX"},
	{`nego\zio`, "negozio"},
}

// I resti si cercano nella cartella della destinazione com'è scritta, anche con i caratteri
// speciali di uno schema: quelli dentro fermano l'import, quelli di una cartella vicina no.
func TestRestiNellaCartellaConMetacaratteri(t *testing.T) {
	for _, c := range cartelleConMetacaratteri {
		t.Run(c.nome, func(t *testing.T) {
			t.Run("resti dentro", func(t *testing.T) {
				dir, o := preparaImport(t, nil)
				d := filepath.Join(dir, c.nome)
				resti := filepath.Join(d, ".gestrip-import-123456")
				if err := os.MkdirAll(resti, 0o700); err != nil {
					t.Fatal(err)
				}
				o.Destinazione, o.Report = filepath.Join(d, "gestrip.db"), filepath.Join(d, "report.json")
				_, err := Importa(context.Background(), o)
				if err == nil || !strings.Contains(err.Error(), "resti di un import interrotto in "+resti) {
					t.Errorf("errore %v", err)
				}
				if got := fileDi(t, d); !reflect.DeepEqual(got, []string{".gestrip-import-123456"}) {
					t.Errorf("nella cartella: %v", got)
				}
			})
			t.Run("resti nella cartella vicina", func(t *testing.T) {
				dir, o := preparaImport(t, nil)
				d := filepath.Join(dir, c.nome)
				if err := os.Mkdir(d, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.MkdirAll(filepath.Join(dir, c.vicina, ".gestrip-import-123456"), 0o700); err != nil {
					t.Fatal(err)
				}
				o.Destinazione, o.Report = filepath.Join(d, "gestrip.db"), filepath.Join(d, "report.json")
				if es, err := Importa(context.Background(), o); err != nil || es.Verdetto != Riconciliato {
					t.Errorf("esito %+v %v", es, err)
				}
			})
		})
	}
}

// RestiDiImport con una cartella che non c'è non trova resti (come prima, con lo schema); con una
// cartella che non si può elencare lo dice, invece di dire che i resti non ci sono.
func TestRestiDiImportCartellaAssenteOIlleggibile(t *testing.T) {
	t.Run("assente", func(t *testing.T) {
		resti, err := RestiDiImport(filepath.Join(t.TempDir(), "manca", "gestrip.db"))
		if err != nil || resti != nil {
			t.Errorf("resti %v, errore %v", resti, err)
		}
	})
	t.Run("non si elenca", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root elenca anche senza il permesso di lettura")
		}
		d := filepath.Join(t.TempDir(), "chiusa")
		if err := os.MkdirAll(filepath.Join(d, ".gestrip-import-123"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(d, 0o300); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(d, 0o700) })
		resti, err := RestiDiImport(filepath.Join(d, "gestrip.db"))
		if !errors.Is(err, fs.ErrPermission) {
			t.Errorf("resti %v, errore %v", resti, err)
		}
	})
}

// inventario: OPS-05
// L'import non sovrascrive mai: una destinazione o un report comparsi durante l'import restano
// quelli di chi li ha scritti e niente si attiva; con la cartella del report non scrivibile la
// destinazione non resta attivata.
func TestNonSovrascriveMai(t *testing.T) {
	altrui := []byte("file di un altro")
	t.Run("destinazione creata durante", func(t *testing.T) {
		dir, o := preparaImport(t, nil)
		o.DopoTabella = func(_ context.Context, tab string) {
			if tab == "buste" {
				if err := os.WriteFile(o.Destinazione, altrui, 0o600); err != nil {
					panic(err)
				}
			}
		}
		if _, err := Importa(context.Background(), o); err == nil {
			t.Error("nessun errore")
		}
		if b, err := os.ReadFile(o.Destinazione); err != nil || !bytes.Equal(b, altrui) {
			t.Errorf("destinazione altrui cambiata: %q %v", b, err)
		}
		if got := fileDi(t, dir); !reflect.DeepEqual(got, []string{"gestrip.db", "standalone.db"}) {
			t.Errorf("nella cartella: %v", got)
		}
	})
	t.Run("report creato durante", func(t *testing.T) {
		dir, o := preparaImport(t, nil)
		o.DopoTabella = func(_ context.Context, tab string) {
			if tab == "buste" {
				if err := os.WriteFile(o.Report, altrui, 0o600); err != nil {
					panic(err)
				}
			}
		}
		if _, err := Importa(context.Background(), o); err == nil {
			t.Error("nessun errore")
		}
		if b, err := os.ReadFile(o.Report); err != nil || !bytes.Equal(b, altrui) {
			t.Errorf("report altrui cambiato: %q %v", b, err)
		}
		if got := fileDi(t, dir); !reflect.DeepEqual(got, []string{"report.json", "standalone.db"}) {
			t.Errorf("nella cartella: %v (la destinazione deve essere tolta)", got)
		}
	})
	t.Run("cartella del report non scrivibile", func(t *testing.T) {
		dir, o := preparaImport(t, nil)
		cr := filepath.Join(dir, "report")
		if err := os.Mkdir(cr, 0o700); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(cr, 0o700) }) // per la pulizia di TempDir
		o.Report = filepath.Join(cr, "report.json")
		o.DopoTabella = func(_ context.Context, tab string) {
			if tab == "buste" {
				if err := os.Chmod(cr, 0o500); err != nil {
					panic(err)
				}
			}
		}
		if _, err := Importa(context.Background(), o); err == nil {
			t.Error("nessun errore")
		}
		if got := fileDi(t, dir); !reflect.DeepEqual(got, []string{"report", "standalone.db"}) {
			t.Errorf("nella cartella: %v", got)
		}
		if got := fileDi(t, cr); len(got) != 0 {
			t.Errorf("nella cartella del report: %v", got)
		}
	})
}

// inventario: OPS-07
// Uno stop che arriva dopo il verdetto, subito prima dell'attivazione, è un'interruzione: niente
// attivato, niente report, nessun temporaneo.
func TestStopPrimaDellAttivazione(t *testing.T) {
	dir, o := preparaImport(t, nil)
	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	o.PrimaDiAttivare = func(context.Context) { ferma() }
	_, err := Importa(ctx, o)
	if !errors.Is(err, ErrInterrotto) {
		t.Errorf("errore %v, attesa l'interruzione", err)
	}
	if got := fileDi(t, dir); !reflect.DeepEqual(got, []string{"standalone.db"}) {
		t.Errorf("nella cartella: %v", got)
	}
}

// orologioCheAvanza va avanti di un secondo a ogni lettura.
type orologioCheAvanza struct {
	mu sync.Mutex
	t  time.Time
}

func (o *orologioCheAvanza) Adesso() time.Time {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.t = o.t.Add(time.Second)
	return o.t
}

// Un solo istante dell'import: lo stesso nel report e in import_standalone.importato_il, anche
// con un orologio che va avanti durante l'import.
func TestUnSoloIstanteDellImport(t *testing.T) {
	_, o := preparaImport(t, nil)
	o.Orologio = &orologioCheAvanza{t: istanteImport}
	importa(t, o)
	r, _ := leggiReport(t, o.Report)
	var il string
	if err := apriLettura(t, o.Destinazione).QueryRow(`SELECT importato_il FROM import_standalone`).Scan(&il); err != nil {
		t.Fatal(err)
	}
	if il != r.Istante {
		t.Errorf("importato_il %s, istante del report %s", il, r.Istante)
	}
}

// inventario: OPS-01
// Una chiave di settings che usa solo il Go (lo stato della conservazione dell'audit) nella
// sorgente blocca: il report dice il nome della chiave, mai il valore.
func TestChiaviSoloGoNellaSorgente(t *testing.T) {
	dir, o := preparaImport(t, func(c *sql.DB) {
		esegui(c, `INSERT INTO settings (key, value, updated_at) VALUES (?, 'valore-da-non-copiare', '2026-01-01T00:00:00.000000Z')`, audit.ChiaveConservazione)
	})
	r := controllaBloccato(t, dir, o, importa(t, o))
	var trovata bool
	for _, v := range r.Differenze {
		if v.Codice == "settings/chiave_solo_go" && v.Tabella == "settings" && v.Chiave == audit.ChiaveConservazione && v.Id != nil {
			trovata = true
		}
	}
	if !trovata {
		t.Errorf("differenze %+v", r.Differenze)
	}
	if _, b := leggiReport(t, o.Report); bytes.Contains(b, []byte("valore-da-non-copiare")) {
		t.Error("il report contiene il valore")
	}
}

// La conferma di un indirizzo remoto dell'assistente (slice 201e-2, D-221) è solo del Go: una riga con quel nome nella
// sorgente non si copia (l'import si ferma con settings/chiave_solo_go, senza il valore nel report), così un indirizzo
// remoto importato non arriva già confermato.
func TestConfermaRemotoNonSiImporta(t *testing.T) {
	for _, k := range []string{assist.ChiaveConfermaEstrazione, assist.ChiaveConfermaTrascrizione} {
		dir, o := preparaImport(t, func(c *sql.DB) {
			esegui(c, `INSERT INTO settings (key, value, updated_at) VALUES (?, 'https://indirizzo-da-non-copiare.invalid', '2026-01-01T00:00:00.000000Z')`, k)
		})
		r := controllaBloccato(t, dir, o, importa(t, o))
		var trovata bool
		for _, v := range r.Differenze {
			if v.Codice == "settings/chiave_solo_go" && v.Tabella == "settings" && v.Chiave == k && v.Id != nil {
				trovata = true
			}
		}
		if !trovata {
			t.Errorf("%s: differenze %+v", k, r.Differenze)
		}
		if _, b := leggiReport(t, o.Report); bytes.Contains(b, []byte("indirizzo-da-non-copiare")) {
			t.Errorf("%s: il report contiene il valore", k)
		}
	}
}

// ChiaviSoloGo nomina tutte le chiavi di impostazioni che il Go scrive da sé, e solo i file che
// conosce toccano impostazioni: un file nuovo che la legge o la scrive deve aggiungere qui la sua
// chiave (o dire che è dello standalone).
func TestChiaviSoloGoComplete(t *testing.T) {
	if ChiaviSoloGo[audit.ChiaveConservazione] == "" {
		t.Errorf("manca %s", audit.ChiaveConservazione)
	}
	if ChiaviSoloGo["etichette_qr_anno"] == "" {
		t.Error("manca etichette_qr_anno (D-66)")
	}
	if ChiaviSoloGo[backup.ChiaveOra] == "" || ChiaviSoloGo[backup.ChiaveAvvisi] == "" {
		t.Errorf("manca %s (slice 124) o %s (slice 127)", backup.ChiaveOra, backup.ChiaveAvvisi)
	}
	for _, k := range []string{"stampa_coda_etichette_qr", "stampa_opzioni_etichette_qr", "stampa_coda_etichetta_busta", "stampa_opzioni_etichetta_busta"} {
		if ChiaviSoloGo[k] == "" {
			t.Errorf("manca %s (slice 046)", k)
		}
	}
	if ChiaviSoloGo["canale_email_acceso"] == "" {
		t.Error("manca canale_email_acceso (slice 069, D-03)")
	}
	if ChiaviSoloGo["canale_telegram_acceso"] == "" {
		t.Error("manca canale_telegram_acceso (slice 071, D-03)")
	}
	if ChiaviSoloGo["jobs.giorni_apertura"] == "" {
		t.Error("manca jobs.giorni_apertura (slice 094, D-17)")
	}
	// pagina_cliente.go legge soltanto le chiavi stima_tempi_* dello standalone (slice 061), modelli.go
	// soltanto i testi outgoing.template.* dello standalone (slice 066): nessuna chiave loro.
	// config_smtp.go legge le outgoing.smtp.* dello standalone e canale_email_acceso (slice 069);
	// pagina_smtp.go le scrive, con l'interruttore (slice 069b): nessuna chiave nuova.
	// config_telegram.go legge le outgoing.telegram.* e telegram_inbound.* dello standalone e
	// canale_telegram_acceso (slice 071); pagina_telegram.go scrive il nome del bot (dello standalone).
	// jobs/config.go legge le jobs.*_enabled e jobs.*_hour dello standalone e jobs.giorni_apertura (slice 094).
	// Lo stesso file legge jobs.overdue_days e legge e scrive jobs.overdue.silenced_history, chiavi dello standalone
	// (slice 095) e briefing_alert_fuori_bottega_giorni (slice 097), chiave dello standalone (in origine del Flask); l'import dallo standalone la porta se la sua pagina l'ha scritta; l'import Flask→standalone non la porta (operational.ex @setting_targets): nessuna chiave nuova.
	// jobs/pagina.go (slice 098) scrive le chiavi della pagina Promemoria: le jobs.* dello standalone, le soglie dei
	// solleciti e del briefing (dello standalone) e jobs.giorni_apertura (solo Go, già qui sopra): nessuna chiave nuova.
	// assist/impostazioni.go (slice 107) scrive le assist.ai.* e assist.stt.* dello standalone (assist/config.go le legge): nessuna
	// chiave nuova.
	// assist/remoto.go (slice 201e-2, D-221) legge e scrive assist.ai.remoto_confermato e assist.stt.remoto_confermato, solo Go.
	if ChiaviSoloGo[assist.ChiaveConfermaEstrazione] == "" || ChiaviSoloGo[assist.ChiaveConfermaTrascrizione] == "" {
		t.Errorf("manca %s o %s (slice 201e-2)", assist.ChiaveConfermaEstrazione, assist.ChiaveConfermaTrascrizione)
	}
	// buste/raccolta.go (slice 113) legge e scrive assist.training.collect e assist.training.remaining dello standalone:
	// nessuna chiave nuova.
	// buste/raccolta_scheda.go e buste/scheda.go (slice 115) leggono solo se assist.training.remaining dello standalone c'è:
	// nessuna chiave nuova.
	// backup/notturno.go (slice 124) legge backup.ora, solo Go (in ChiaviSoloGo).
	// backup/avvisi.go (slice 127) legge e scrive backup.avvisi, solo Go (in ChiaviSoloGo).
	// db/ripristino.go (slice 130) scrive ripristino.isolato, solo Go, e toglie canale_email_acceso,
	// canale_telegram_acceso, backup.remoto e backup.avvisi (già qui).
	// backup/conferma.go (slice 131) rimette canale_email_acceso, canale_telegram_acceso e backup.remoto e toglie
	// ripristino.isolato (già qui): nessuna chiave nuova.
	// buste/cestino_durata.go (slice 138) scrive trash.retention_days dello standalone (Trash.Config): nessuna chiave nuova.
	// buste/conservazione_foto.go (slice 141) legge e scrive photo_retention.compress_after_months e
	// photo_retention.delete_after_months dello standalone (PhotoRetention.Config): nessuna chiave nuova.
	// backup/ora.go (slice 133b) scrive backup.ora (già qui) e backup.ora_cambiata, solo Go, e legge tutte e due.
	if ChiaviSoloGo[backup.ChiaveCambioOra] == "" {
		t.Errorf("manca %s (slice 133b)", backup.ChiaveCambioOra)
	}
	if ChiaviSoloGo[db.ChiaveIsolamento] == "" {
		t.Errorf("manca %s (slice 130)", db.ChiaveIsolamento)
	}
	conosciuti := []string{"internal/assist/impostazioni.go", "internal/assist/remoto.go", "internal/audit/conservazione.go", "internal/backup/avvisi.go", "internal/backup/conferma.go", "internal/backup/notturno.go", "internal/backup/ora.go", "internal/backup/remoto.go", "internal/buste/cestino_durata.go", "internal/buste/conservazione_foto.go", "internal/buste/etichette_qr.go", "internal/buste/modelli.go", "internal/buste/pagina_cliente.go",
		"internal/buste/raccolta.go", "internal/buste/raccolta_scheda.go", "internal/buste/scheda.go", "internal/db/ripristino.go",
		"internal/jobs/config.go", "internal/jobs/pagina.go", "internal/uscita/config_smtp.go", "internal/uscita/config_telegram.go", "internal/uscita/pagina_smtp.go", "internal/uscita/pagina_telegram.go"}
	re := regexp.MustCompile(`(?i)(FROM|INTO|UPDATE)\s+impostazioni\b`)
	var trovati []string
	radice := filepath.Join("..", "..")
	for _, d := range []string{"internal", "cmd"} {
		err := filepath.WalkDir(filepath.Join(radice, d), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") || strings.Contains(p, "importer") {
				return err
			}
			b, err := os.ReadFile(p)
			if err == nil && re.Match(b) {
				rel, _ := filepath.Rel(radice, p)
				trovati = append(trovati, filepath.ToSlash(rel))
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(trovati)
	if !reflect.DeepEqual(trovati, conosciuti) {
		t.Errorf("file che toccano impostazioni %v, conosciuti %v: aggiorna ChiaviSoloGo", trovati, conosciuti)
	}
}

// inventario: OPS-01
// I file accanto alla sorgente si ricontrollano dopo la copia: un -wal comparso mentre si copiava
// ferma l'import, senza file.
func TestFileAccantoDopoLaCopia(t *testing.T) {
	dir, o := preparaImport(t, nil)
	dopoLaCopia = func() { scriviFile(t, o.Sorgente+"-wal") }
	t.Cleanup(func() { dopoLaCopia = nil })
	_, err := Importa(context.Background(), o)
	if err == nil || !strings.Contains(err.Error(), "file -wal") {
		t.Errorf("errore %v", err)
	}
	if got := fileDi(t, dir); !reflect.DeepEqual(got, []string{"standalone.db", "standalone.db-wal"}) {
		t.Errorf("nella cartella: %v", got)
	}
}

// inventario: OPS-01
// Destinazione e report non possono essere la sorgente né uno dei suoi file accanto.
func TestDestinazioneNonELaSorgente(t *testing.T) {
	for _, c := range []struct {
		nome   string
		cambia func(o *Opzioni)
	}{
		{"destinazione = -wal della sorgente", func(o *Opzioni) { o.Destinazione = o.Sorgente + "-wal" }},
		{"destinazione = -journal con un giro nel percorso", func(o *Opzioni) {
			// Scritto a mano: filepath.Join pulirebbe già il percorso.
			o.Destinazione = filepath.Dir(o.Sorgente) + "/./x/../" + filepath.Base(o.Sorgente) + "-journal"
		}},
		{"report = -shm della sorgente", func(o *Opzioni) { o.Report = o.Sorgente + "-shm" }},
	} {
		t.Run(c.nome, func(t *testing.T) {
			dir, o := preparaImport(t, nil)
			if err := os.Mkdir(filepath.Join(dir, "x"), 0o700); err != nil {
				t.Fatal(err)
			}
			c.cambia(&o)
			prima := fileDi(t, dir)
			if _, err := Importa(context.Background(), o); err == nil || !strings.Contains(err.Error(), "sorgente") {
				t.Errorf("errore %v", err)
			}
			if dopo := fileDi(t, dir); !reflect.DeepEqual(prima, dopo) {
				t.Errorf("file prima %v, dopo %v", prima, dopo)
			}
		})
	}
}

// Il database costruito si ricontrolla prima di attivarlo: se la verifica d'integrità fallisce
// (qui il file rovinato apposta), niente si attiva e il report dice bloccato.
func TestVerificaFinaleDelDatabase(t *testing.T) {
	dir, o := preparaImport(t, nil)
	primaDellaVerifica = func(p string) {
		// La pagina radice della tabella delle buste, che ha delle righe (l'ultima pagina del file può
		// essere la radice vuota di una tabella senza righe, che rovinata non si vede).
		c, err := sql.Open("sqlite", "file:"+p+"?mode=ro")
		if err != nil {
			panic(err)
		}
		var radice, pagina int64
		err = c.QueryRow(`SELECT rootpage FROM sqlite_schema WHERE type = 'table' AND name = 'buste'`).Scan(&radice)
		if err == nil {
			err = c.QueryRow(`PRAGMA page_size`).Scan(&pagina)
		}
		if errc := c.Close(); err == nil {
			err = errc
		}
		if err != nil {
			panic(err)
		}
		f, err := os.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
			panic(err)
		}
		// Il contenuto della pagina, lasciando la sua intestazione: integrity_check risponde, e non
		// dice ok.
		if _, err := f.WriteAt(bytes.Repeat([]byte{0x5a}, int(pagina)-100), radice*pagina-(pagina-100)); err != nil {
			panic(err)
		}
		if err := f.Close(); err != nil {
			panic(err)
		}
	}
	t.Cleanup(func() { primaDellaVerifica = nil })
	es, err := Importa(context.Background(), o)
	r := controllaBloccato(t, dir, o, es)
	if err != nil || !ha(r.Differenze, "destinazione/integrita", "", 0, "") {
		t.Errorf("errore %v, differenze %+v", err, r.Differenze)
	}
}
