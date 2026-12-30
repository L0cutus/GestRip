package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"image/jpeg"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
	"github.com/L0cutus/gestrip/internal/vendite"
)

const riferimento = "2027-01-03T00:05:00+01:00"

func controlla(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func argomenti(t *testing.T, dir, password string) []string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "password")
	controlla(t, os.WriteFile(file, []byte(password+"\r\n"), 0600))
	return []string{"-dati", dir, "-password-file", file, "-adesso", riferimento}
}

func crea(t *testing.T, password string, extra ...string) (*db.DB, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "dati")
	segreto := rand.Text()
	var out bytes.Buffer
	controlla(t, esegui(append(argomenti(t, dir, password), extra...), &out, segreto))
	if strings.Contains(out.String(), titolare) || strings.Contains(out.String(), segreto) || strings.Contains(out.String(), password) {
		t.Fatal("credenziali in uscita")
	}
	controlla(t, filepath.WalkDir(dir, func(p string, v fs.DirEntry, err error) error {
		if err != nil || v.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if bytes.Contains(b, []byte(segreto)) || bytes.Contains(b, []byte(password)) {
			t.Error("password in chiaro nei dati")
		}
		if v.Name() != database && bytes.Contains(b, []byte(titolare)) {
			t.Error("email del titolare fuori dal database")
		}
		return err
	}))
	p := filepath.Join(dir, database)
	_, err := os.Stat(p)
	controlla(t, err)
	d, err := db.Apri(p)
	controlla(t, err)
	t.Cleanup(func() { controlla(t, d.Chiudi()) })
	var hash string
	controlla(t, d.Lettura.QueryRow("SELECT hash_password FROM utenti WHERE ruolo=?", accounts.Titolare).Scan(&hash))
	if !accounts.Verifica(segreto, hash) {
		t.Fatal("password del titolare errata")
	}
	return d, p
}

func numero(t *testing.T, d *db.DB, q string, atteso int, args ...any) {
	t.Helper()
	var n int
	controlla(t, d.Lettura.QueryRow(q, args...).Scan(&n))
	if n != atteso {
		t.Errorf("%s ha dato %d, atteso %d", q, n, atteso)
	}
}

func testi(t *testing.T, d *db.DB, q string) []string {
	t.Helper()
	rr, err := d.Lettura.Query(q)
	controlla(t, err)
	defer rr.Close()
	var testi []string
	for rr.Next() {
		var s string
		controlla(t, rr.Scan(&s))
		testi = append(testi, s)
	}
	controlla(t, rr.Err())
	return testi
}

func TestNegozio(t *testing.T) {
	password := rand.Text()
	d, p := crea(t, password)
	altro, _ := crea(t, password)
	confronta(t, d, altro)

	if s := testi(t, d, "PRAGMA integrity_check"); len(s) != 1 || s[0] != "ok" {
		t.Fatalf("integrità: %v", s)
	}
	numero(t, d, "SELECT count(*) FROM pragma_foreign_key_check", 0)
	numero(t, d, "PRAGMA application_id", 0x46494E54)
	numero(t, d, "SELECT count(*) FROM utenti", 2)
	numero(t, d, "SELECT count(*) FROM utenti WHERE ruolo=? AND email=?", 1, accounts.Dipendente, dipendente)
	numero(t, d, "SELECT count(*) FROM artigiani", 4)
	numero(t, d, "SELECT count(*) FROM oreficerie WHERE id>1", 3)
	numero(t, d, "SELECT count(*) FROM buste", 40)
	numero(t, d, "SELECT count(DISTINCT oreficeria_id) FROM buste", 3)
	numero(t, d, "SELECT count(DISTINCT artigiano_id) FROM consegne_artigiani", 4)
	numero(t, d, "SELECT count(DISTINCT busta_id) FROM foto_buste", 40)
	for _, stato := range buste.TuttiGliStati() {
		numero(t, d, "SELECT EXISTS(SELECT 1 FROM buste WHERE stato=?)", 1, stato)
	}
	for _, cond := range []string{
		"preventivo_accettato_il IS NOT NULL", "preventivo_rifiutato_il IS NOT NULL",
		"stato='preventivo' AND preventivo_accettato_il IS NULL AND preventivo_rifiutato_il IS NULL",
		"consegna_artigiano_id IS NOT NULL AND consegnata_artigiano_il IS NULL",
		"consegnata_artigiano_il IS NOT NULL AND rientrata_artigiano_il IS NULL",
		"rientrata_artigiano_il IS NOT NULL", "firma_chiave IS NOT NULL",
	} {
		numero(t, d, "SELECT EXISTS(SELECT 1 FROM buste WHERE "+cond+")", 1)
	}
	adesso, err := time.Parse(time.RFC3339, riferimento)
	controlla(t, err)
	var ritardi int
	oggi := clock.DataDi(adesso).String()
	controlla(t, d.Lettura.QueryRow("SELECT count(*) FROM buste WHERE data_prevista<? AND stato NOT IN ('consegnata','annullata','chiusa')", oggi).Scan(&ritardi))
	if ritardi < 1 || ritardi > 5 {
		t.Errorf("%d buste in ritardo, attese da 1 a 5", ritardi)
	}
	numero(t, d, "SELECT count(*) FROM vendite", 8)
	numero(t, d, "SELECT count(*) FROM vendite WHERE data_chiusura <= data_vendita", 0)
	numero(t, d, "SELECT count(DISTINCT vendita_id) FROM foto_vendite", 8)
	for _, stato := range vendite.Stati() {
		numero(t, d, "SELECT EXISTS(SELECT 1 FROM vendite WHERE stato=?)", 1, stato)
	}
	for _, op := range []string{"<", ">="} {
		numero(t, d, "SELECT EXISTS(SELECT 1 FROM revisioni_vendite r JOIN vendite v ON v.id=r.vendita_id WHERE v.stato=? AND r.garanzia_al "+op+" ?)", 1, vendite.StatoEmessa, clock.DataDi(adesso).String())
	}
	numero(t, d, "SELECT count(*) FROM eventi_audit a JOIN eventi_audit b ON b.id=a.id+1 WHERE a.creato_il>b.creato_il OR b.creato_il>?", 0, adesso.UTC().Format(db.FormatoIstante))
	foto := testi(t, d, "SELECT DISTINCT chiave FROM foto_buste")
	if len(foto) < 8 {
		t.Fatalf("solo %d foto diverse", len(foto))
	}
	archivio := media.Nuovo(media.CartellaDi(p))
	for _, k := range foto {
		b, err := archivio.Leggi(k)
		controlla(t, err)
		_, err = jpeg.Decode(bytes.NewReader(b))
		controlla(t, err)
	}
	pagine(t, d, archivio, clock.NuovoFinto(adesso), password)
}

func confronta(t *testing.T, a, b *db.DB) {
	t.Helper()
	tabelle := "SELECT name FROM sqlite_schema WHERE type='table' ORDER BY name"
	nomi := testi(t, a, tabelle)
	if !reflect.DeepEqual(nomi, testi(t, b, tabelle)) {
		t.Fatal("tabelle diverse")
	}
	for _, nome := range nomi {
		x, y := righe(t, a, nome), righe(t, b, nome)
		if !reflect.DeepEqual(x, y) {
			t.Errorf("dati diversi in %s", nome)
		}
	}
}

var dominio = regexp.MustCompile(`@([[:alnum:]._-]+)`)

func righe(t *testing.T, d *db.DB, tabella string) [][]any {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT * FROM "` + tabella + `" ORDER BY rowid`)
	controlla(t, err)
	defer rr.Close()
	colonne, err := rr.Columns()
	controlla(t, err)
	var tutte [][]any
	for rr.Next() {
		r := make([]any, len(colonne))
		dest := make([]any, len(r))
		for i := range r {
			dest[i] = &r[i]
		}
		controlla(t, rr.Scan(dest...))
		for i, c := range colonne {
			campo := tabella + "." + c
			// Solo token e hash casuali. Restano gli id, le chiavi e le impronte delle foto.
			switch campo {
			case "utenti.hash_password", "codici_primo_titolare.hash_codice", "inviti_utenti.hash_token",
				"buste.token_pubblico", "buste.hash_token_pubblico", "revisioni_vendite.hash_token_pubblico":
				r[i] = nil
			}
			if strings.Contains(c, "telefono") && r[i] != nil && r[i] != "" {
				t.Errorf("telefono in %s", campo)
			}
			if s, ok := r[i].(string); ok {
				for _, m := range dominio.FindAllStringSubmatch(s, -1) {
					if m[1] != "example.invalid" {
						t.Errorf("email esterna in %s", campo)
					}
				}
			}
		}
		tutte = append(tutte, r)
	}
	controlla(t, rr.Err())
	return tutte
}

func TestCartellaOccupata(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".presente")
	controlla(t, os.WriteFile(p, []byte("intatto"), 0600))
	var out bytes.Buffer
	if err := esegui(argomenti(t, dir, rand.Text()), &out, rand.Text()); err == nil || !strings.Contains(err.Error(), "non vuota") {
		t.Fatalf("rifiuto inatteso: %v", err)
	}
	v, err := os.ReadDir(dir)
	controlla(t, err)
	b, err := os.ReadFile(p)
	controlla(t, err)
	if len(v) != 1 || string(b) != "intatto" {
		t.Fatal("cartella alterata")
	}
}

func TestFotoEInterruzione(t *testing.T) {
	foto := t.TempDir()
	file := filepath.Join(foto, "esterno.jpg")
	controlla(t, os.WriteFile(file, []byte("file guasto"), 0600))
	dir := t.TempDir()
	var out bytes.Buffer
	segreto := rand.Text()
	err := esegui(append(argomenti(t, dir, rand.Text()), "-foto", foto), &out, segreto)
	if err == nil || !strings.Contains(err.Error(), "incompleta") || strings.Contains(err.Error()+out.String(), segreto) {
		t.Fatal("interruzione non segnalata correttamente")
	}
	p := filepath.Join(dir, database)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("database pubblicato")
	}
	if err := backup.ControllaMancante(p); !errors.Is(err, backup.ErrMancante) {
		t.Fatalf("serve potrebbe partire: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, incompleto))
	controlla(t, err)
	if bytes.Contains(b, []byte(segreto)) {
		t.Fatal("password esposta dopo l'interruzione")
	}
	var buf bytes.Buffer
	controlla(t, jpeg.Encode(&buf, disegno(fede), nil))
	controlla(t, os.WriteFile(file, buf.Bytes(), 0600))
	d, percorso := crea(t, rand.Text(), "-foto", foto)
	numero(t, d, "SELECT count(DISTINCT chiave) FROM foto_buste", 1)
	numero(t, d, "SELECT count(*) FROM foto_buste WHERE nome_file LIKE '%esterno%'", 0)
	attesa, err := imaging.Normalizza(buf.Bytes())
	controlla(t, err)
	var chiave string
	controlla(t, d.Lettura.QueryRow("SELECT chiave FROM foto_buste LIMIT 1").Scan(&chiave))
	salvata, err := media.Nuovo(media.CartellaDi(percorso)).Leggi(chiave)
	controlla(t, err)
	if !bytes.Equal(salvata, attesa) {
		t.Fatal("immagine esterna non usata")
	}
}
