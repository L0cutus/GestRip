package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// firmaFlask è l'HMAC dei link storici con il segreto sintetico del banco, troncato a 32.
func firmaFlask(parti ...string) string {
	m := hmac.New(sha256.New, []byte(segretoFlaskBanco))
	m.Write([]byte(strings.Join(parti, ":")))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

var reStorico = regexp.MustCompile(`^/(stato)/([^/]+)/([^/?]+)|^/(foto|thumb)/([^/]+)/([^/?]+)`)

// Le firme scritte negli scenari dei link storici sono quelle del segreto sintetico del banco, sul
// numero com'è scritto nel percorso (stato) o su slug e file (foto); le uniche sbagliate sono quelle
// volute: la firma di zeri e la firma di a.jpg usata per b.jpg.
func TestFirmeScenariStorici(t *testing.T) {
	sbagliate := 0
	for _, nome := range []string{"pagina-storica.json", "pagina-storica-rifiuti.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "bench", "scenari", nome))
		if err != nil {
			t.Fatal(err)
		}
		var sc scenario
		if err := json.Unmarshal(b, &sc); err != nil {
			t.Fatal(err)
		}
		for i, p := range sc.Passi {
			m := reStorico.FindStringSubmatch(p.Percorso)
			if m == nil {
				continue
			}
			q, _ := url.ParseQuery(p.Percorso[strings.Index(p.Percorso+"?", "?")+min(1, len(p.Percorso)-strings.Index(p.Percorso+"?", "?")):])
			if p.Corpo != "" {
				if c, err := url.ParseQuery(p.Corpo); err == nil {
					for k, v := range c {
						q[k] = v
					}
				}
			}
			var firma, attesa string
			switch {
			case m[1] == "stato" && q.Get("t") != "":
				firma, attesa = q.Get("t"), firmaFlask("stato", m[2]+"/"+m[3], q.Get("exp"))
				// La firma sul numero salvato (senza zeri) di un indirizzo scritto con gli zeri: voluta,
				// lo standalone verifica sul numero salvato.
				if salvato := firmaFlask("stato", strings.TrimLeft(m[2], "0")+"/"+m[3], q.Get("exp")); firma == salvato {
					attesa = salvato
				}
			case m[4] != "" && q.Get("sig") != "":
				firma, attesa = q.Get("sig"), firmaFlask(m[5], m[6], q.Get("exp"))
			default:
				continue
			}
			if firma != attesa {
				if firma != strings.Repeat("0", 32) && !strings.Contains(p.Percorso, "/b.jpg") {
					t.Errorf("%s passo %d: firma %s, attesa %s", nome, i, firma, attesa)
				}
				sbagliate++
			}
		}
	}
	if sbagliate != 2 {
		t.Errorf("firme sbagliate apposta: %d, attese 2", sbagliate)
	}
}

// Il segreto sintetico va al Go in secrets/segreto_flask (0700, 0600) e allo standalone con
// LEGACY_WARRANTY_SECRET_FILE; è chiaramente finto.
func TestSegretoFlaskBanco(t *testing.T) {
	if !strings.Contains(segretoFlaskBanco, "SINTETICO") || len(segretoFlaskBanco) < 16 {
		t.Errorf("segreto del banco: %q", segretoFlaskBanco)
	}
	dir := t.TempDir()
	if err := scriviSegretoFlaskGo(dir); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(dir, "secrets"))
	if err != nil || st.Mode().Perm() != 0o700 {
		t.Errorf("cartella: %v %v", st, err)
	}
	f := filepath.Join(dir, "secrets", "segreto_flask")
	if st, err := os.Stat(f); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("file: %v", err)
	}
	if b, _ := os.ReadFile(f); string(b) != segretoFlaskBanco+"\n" {
		t.Errorf("contenuto: %q", b)
	}
	if err := scriviSegretoFlaskGo(dir); err == nil {
		t.Error("riscrive un segreto che c'è già")
	}
}

// Le firme dei vecchi QR della garanzia negli scenari garanzia-flask* (slice 164) sono quelle del segreto sintetico del
// banco su «garanzia:<id>:<exp>»; le uniche sbagliate sono quelle volute: la firma maiuscola e quella di zeri (l'id non
// numerico non conta: si rifiuta prima della firma). L'id
// della pagina buona è quello che il passo della vendita dà alla vendita sintetica (idFlaskBanco), e la sua scadenza è
// nel 2100.
func TestFirmeScenariGaranziaFlask(t *testing.T) {
	re := regexp.MustCompile(`^/g/([^/?]+)\?(.*)$`)
	sbagliate, buone := 0, 0
	for _, nome := range []string{"garanzia-flask.json", "garanzia-flask-rifiuti.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "bench", "scenari", nome))
		if err != nil {
			t.Fatal(err)
		}
		var sc scenario
		if err := json.Unmarshal(b, &sc); err != nil {
			t.Fatal(err)
		}
		for i, p := range sc.Passi {
			m := re.FindStringSubmatch(p.Percorso)
			if m == nil {
				t.Errorf("%s passo %d: percorso %q", nome, i, p.Percorso)
				continue
			}
			q, err := url.ParseQuery(m[2])
			if err != nil {
				t.Fatal(err)
			}
			f := q.Get("t") + q.Get("sig")
			if f == "" || strings.Trim(m[1], "0123456789") != "" { // senza firma, o l'id non numerico (rifiutato prima)
				continue
			}
			if f == firmaFlask("garanzia", m[1], q.Get("exp")) {
				buone++
				continue
			}
			if f != strings.Repeat("0", 32) && f != strings.ToUpper(firmaFlask("garanzia", m[1], q.Get("exp"))) {
				t.Errorf("%s passo %d: firma %s, attesa %s", nome, i, f, firmaFlask("garanzia", m[1], q.Get("exp")))
			}
			sbagliate++
		}
		if nome == "garanzia-flask.json" && (len(sc.Passi) == 0 || !strings.HasPrefix(sc.Passi[0].Percorso, "/g/"+idFlaskBanco+"?") ||
			!strings.Contains(sc.Passi[0].Percorso, "&exp=4102444800")) {
			t.Errorf("la pagina buona non è quella della vendita sintetica: %q", sc.Passi[0].Percorso)
		}
	}
	if sbagliate != 3 || buone != 5 { // la maiuscola (GET e HEAD) e quella di zeri
		t.Errorf("firme sbagliate apposta: %d (attese 3), buone %d", sbagliate, buone)
	}
}
