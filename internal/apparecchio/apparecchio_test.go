package apparecchio

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scrivi(t *testing.T, testo string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "apparecchio.conf")
	if err := os.WriteFile(p, []byte(testo), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// L'indirizzo della faccia interna sta nel file dell'apparecchio, come PHX_HOST e PHX_URL_PORT
// dello standalone stanno nell'ambiente della macchina: i link si costruiscono lì, mai sull'Host
// della richiesta, e non viaggia con il backup.
func TestIndirizzoInterno(t *testing.T) {
	manca := filepath.Join(t.TempDir(), "manca.conf")
	if _, err := IndirizzoInterno(manca); !errors.Is(err, ErrFileMancante) || errors.Is(err, ErrNonConfigurato) || !strings.Contains(err.Error(), manca) {
		t.Errorf("file mancante: %v", err)
	}
	if _, err := IndirizzoInterno(""); !errors.Is(err, ErrNonConfigurato) {
		t.Errorf("senza percorso: %v", err)
	}
	if _, err := IndirizzoInterno(scrivi(t, "# solo un commento\n\n")); !errors.Is(err, ErrNonConfigurato) {
		t.Errorf("senza la chiave: %v", err)
	}
	p := scrivi(t, "# configurazione scritta dall'installer\n\n  indirizzo_interno =  https://Negozio.esempio.ts.net:8443/  \n")
	if s, err := IndirizzoInterno(p); err != nil || s != "https://Negozio.esempio.ts.net:8443" {
		t.Errorf("lettura: %q %v", s, err)
	}
	if s, err := IndirizzoInterno(scrivi(t, "indirizzo_interno=https://negozio.esempio.ts.net\r\n")); err != nil || s != "https://negozio.esempio.ts.net" {
		t.Errorf("senza spazi, con CRLF: %q %v", s, err)
	}
	for _, testo := range []string{
		"indirizzo_interno = https://h/percorso\n",
		"indirizzo_interno = http://negozio.esempio.ts.net\n",
		"indirizzo_interno = \n",
		"indirizzo_interno https://negozio.esempio.ts.net\n",
		"indirizzo_interno = https://a.esempio.ts.net\nindirizzo_interno = https://b.esempio.ts.net\n",
		"indirizzo_altro = https://a.esempio.ts.net\nindirizzo_interno = https://b.esempio.ts.net\n",
		"indirizzo_pubblico = http://a.esempio.ts.net\nindirizzo_interno = https://b.esempio.ts.net\n",
		"indirizzo_interno = https://a.esempio.ts.net\n" + strings.Repeat("#\n", massimoFile/2),
	} {
		if s, err := IndirizzoInterno(scrivi(t, testo)); err == nil || errors.Is(err, ErrNonConfigurato) {
			t.Errorf("%q accettato: %q %v", testo[:min(len(testo), 70)], s, err)
		}
	}
	// Fino al limite si legge tutto.
	al := "indirizzo_interno = https://a.esempio.ts.net\n"
	al += strings.Repeat("#", massimoFile-len(al))
	if s, err := IndirizzoInterno(scrivi(t, al)); err != nil || s != "https://a.esempio.ts.net" {
		t.Errorf("file al limite: %q %v", s, err)
	}
	// Un file che non si legge (qui una cartella) è un errore, non «non configurato».
	if _, err := IndirizzoInterno(t.TempDir()); err == nil || errors.Is(err, ErrNonConfigurato) {
		t.Errorf("cartella al posto del file: %v", err)
	}
}

// L'indirizzo della faccia pubblica (decisione del 31/10/2026, slice 031) sta nello stesso file,
// con le stesse regole: la riga indirizzo_pubblico, letta insieme all'interno. Manca: vuoto, non è
// un errore (serve parte lo stesso). Ripetuta o sbagliata: errore che nomina la faccia pubblica.
func TestIndirizzoPubblico(t *testing.T) {
	c, err := Leggi(scrivi(t, "indirizzo_interno = https://negozio.esempio.ts.net:8443\nindirizzo_pubblico = https://Negozio.esempio.ts.net:443/\n"))
	if err != nil || c.IndirizzoPubblico != "https://Negozio.esempio.ts.net" || c.IndirizzoInterno != "https://negozio.esempio.ts.net:8443" {
		t.Errorf("lettura: %+v %v", c, err)
	}
	if c, err := Leggi(scrivi(t, "indirizzo_interno = https://negozio.esempio.ts.net:8443\n")); err != nil || c.IndirizzoPubblico != "" {
		t.Errorf("senza la riga: %+v %v", c, err)
	}
	for _, testo := range []string{
		"indirizzo_pubblico = https://h/r\n",
		"indirizzo_pubblico = https://a.esempio.ts.net\nindirizzo_pubblico = https://b.esempio.ts.net\n",
		"indirizzo_pubblico = \n",
	} {
		c, err := Leggi(scrivi(t, testo))
		if err == nil {
			t.Errorf("%q accettato: %+v", testo, c)
		}
	}
	_, err = Leggi(scrivi(t, "indirizzo_pubblico = http://h\n"))
	if err == nil || !strings.Contains(err.Error(), "faccia pubblica") {
		t.Errorf("errore che non nomina la faccia pubblica: %v", err)
	}
}

// La chiavetta dei backup notturni (slice 124): un percorso assoluto e pulito, anche con spazi; senza la riga
// il backup notturno non è configurato. Relativo, con la barra finale o «..», la radice, vuoto o ripetuto
// fermano la lettura.
func TestChiavettaBackup(t *testing.T) {
	c, err := Leggi(scrivi(t, "backup_chiavetta =  /media/gestrip backup  \n"))
	if err != nil || c.ChiavettaBackup != "/media/gestrip backup" {
		t.Errorf("lettura: %+v %v", c, err)
	}
	if c, err := Leggi(scrivi(t, "indirizzo_interno = https://negozio.esempio.ts.net\n")); err != nil || c.ChiavettaBackup != "" {
		t.Errorf("senza la riga: %+v %v", c, err)
	}
	for _, v := range []string{"media/chiavetta", "/media/chiavetta/", "/media/../chiavetta", "/", "", "/media//chiavetta"} {
		if c, err := Leggi(scrivi(t, "backup_chiavetta = "+v+"\n")); err == nil || !strings.Contains(err.Error(), "backup_chiavetta") {
			t.Errorf("%q: %+v %v", v, c, err)
		}
	}
	if _, err := Leggi(scrivi(t, "backup_chiavetta = /a\nbackup_chiavetta = /b\n")); err == nil {
		t.Error("riga ripetuta accettata")
	}
}

// Le regole di forma della 011: https, nome di host valido o indirizzo IP, al più una porta da 1 a
// 65535, niente altro. Una barra finale si toglie, la porta 443 anche (lo standalone la omette).
func TestControllaIndirizzo(t *testing.T) {
	for _, u := range []string{"", "http://negozio.esempio.ts.net:8443", "https://", "https://h/percorso", "https://h?x=1", "https://u@h", "negozio:8443", "https://h#x",
		"https://h:99999", "https://h:65536", "https://h:", "https://h:0", "https://h;x", "https://-h", "https://h_x.it", "https://h..it", "https://h:8443:1", "https://h?", "https://h#"} {
		if s, err := ControllaIndirizzo(u); err == nil {
			t.Errorf("indirizzo %q accettato (%q)", u, s)
		}
	}
	for u, atteso := range map[string]string{
		"https://negozio.esempio.ts.net:8443/": "https://negozio.esempio.ts.net:8443",
		"https://negozio.esempio.ts.net":       "https://negozio.esempio.ts.net",
		"https://negozio.esempio.ts.net:443":   "https://negozio.esempio.ts.net",
		"https://h:0443":                       "https://h",
		"https://h:08443":                      "https://h:8443",
		"https://100.64.0.1:8443":              "https://100.64.0.1:8443",
		"https://[fd7a:115c:a1e0::1]:8443":     "https://[fd7a:115c:a1e0::1]:8443",
		"https://[fd7a:115c:a1e0::1]:443":      "https://[fd7a:115c:a1e0::1]",
		"https://h:1":                          "https://h:1",
		"https://h:65535":                      "https://h:65535",
	} {
		if s, err := ControllaIndirizzo(u); err != nil || s != atteso {
			t.Errorf("%q: %q %v", u, s, err)
		}
	}
}

// L'istruzione dice quale riga e in quale file; senza file non ne inventa uno.
// Assente distingue il file che manca (anche con tutta la cartella) da uno vuoto e da «nessun file chiesto» (slice 292, D-298).
func TestAssente(t *testing.T) {
	for p, vuole := range map[string]bool{
		filepath.Join(t.TempDir(), "manca.conf"): true, filepath.Join(t.TempDir(), "manca", "manca.conf"): true, scrivi(t, ""): false, "": false,
	} {
		for _, r := range []Regole{{}, {SoloForma: true}} {
			c, err := LeggiCon(p, r)
			if err != nil || c.Assente != vuole {
				t.Errorf("%q: Assente %v, %v", p, c.Assente, err)
			}
		}
	}
}

func TestComeConfigurare(t *testing.T) {
	if s := ComeConfigurare("/etc/x.conf"); s != "scrivi «indirizzo_interno = https://host[:porta]» in /etc/x.conf" {
		t.Errorf("con file: %q", s)
	}
	if s := ComeConfigurare(""); strings.Contains(s, " in .") || !strings.Contains(s, "-config") {
		t.Errorf("senza file: %q", s)
	}
}

// I sidecar dell'IA (slice 111): di default nessuno; con le righe, programma, argomenti, porta e salute.
func TestSidecar(t *testing.T) {
	c, err := LeggiCon(scrivi(t, "indirizzo_interno = https://negozio.esempio.ts.net\n"), regoleProva())
	if err != nil || len(c.Sidecar) != 0 {
		t.Fatalf("senza righe: %+v %v", c.Sidecar, err)
	}
	prog := eseguibile(t, 0o755)
	c, err = LeggiCon(scrivi(t, "sidecar_trascrizione = /opt/stt/srv  --porta {porta}\n"+
		"sidecar_estrazione_salute = /v1/models\n"+
		"sidecar_trascrizione_porta = 27302\n"+
		"sidecar_estrazione_modello = prova-0.8b\n"+
		"sidecar_estrazione_programma = "+prog+"\n"+
		"sidecar_estrazione_porta = 27301\n"), regoleProva())
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Sidecar) != 2 {
		t.Fatalf("sidecar: %+v", c.Sidecar)
	}
	e, s := c.Sidecar[0], c.Sidecar[1]
	if e.Nome != "estrazione" || e.Programma != prog || e.Porta != 27301 || e.Salute != "/v1/models" {
		t.Errorf("estrazione: %+v", e)
	}
	if s.Nome != "trascrizione" || s.Programma != "/opt/stt/srv" || s.Porta != 27302 || s.Salute != "" ||
		strings.Join(s.Argomenti, "|") != "--porta|{porta}" || len(s.Ambiente) != 0 || s.PrimaDiAvviare != nil {
		t.Errorf("trascrizione: %+v", s)
	}
	estrazione := "sidecar_estrazione_modello = prova-0.8b\nsidecar_estrazione_programma = " + prog + "\n"
	for _, testo := range []string{
		"sidecar_trascrizione = /opt/srv\n",                                     // manca la porta
		"sidecar_trascrizione_porta = 27302\n",                                  // manca il programma
		"sidecar_trascrizione_salute = /health\n",                               // solo la salute
		"sidecar_trascrizione = srv\nsidecar_trascrizione_porta = 27302\n",      // programma relativo
		"sidecar_trascrizione = \nsidecar_trascrizione_porta = 27302\n",         // programma vuoto
		"sidecar_trascrizione = /opt/srv\nsidecar_trascrizione_porta = 1023\n",  // porta bassa
		"sidecar_trascrizione = /opt/srv\nsidecar_trascrizione_porta = 65536\n", // porta alta
		"sidecar_trascrizione = /opt/srv\nsidecar_trascrizione_porta = 2730x\n", // porta non numero
		"sidecar_trascrizione = /opt/srv {porta}\nsidecar_trascrizione_porta = 27302\nsidecar_trascrizione_salute = health\n",
		"sidecar_trascrizione = /opt/srv {porta}\nsidecar_trascrizione_porta = 27302\nsidecar_trascrizione_salute =\n",
		"sidecar_trascrizione = /opt/srv {porta}\nsidecar_trascrizione_porta = 27302\nsidecar_trascrizione_porta = 27303\n", // ripetuta
		"sidecar_altro = /opt/srv\nsidecar_altro_porta = 27302\n",                                                           // famiglia sconosciuta
		"sidecar_trascrizione_argomenti = -m x\n",                                                                           // chiave sconosciuta
		estrazione + "sidecar_estrazione_porta = 27301\n" +
			"sidecar_trascrizione = /opt/b {porta}\nsidecar_trascrizione_porta = 27301\n", // stessa porta
		"sidecar_trascrizione = /opt/srv --port 27302\nsidecar_trascrizione_porta = 27302\n", // senza {porta}
		estrazione + "sidecar_estrazione_porta = 1023\n",                                     // porta bassa
		estrazione + "sidecar_estrazione_porta = 2730x\n",                                    // porta non numero
		estrazione + "sidecar_estrazione_porta = 27301\nsidecar_estrazione_salute = health\n",
	} {
		if c, err := LeggiCon(scrivi(t, testo), regoleProva()); err == nil {
			t.Errorf("%q accettato: %+v", testo, c.Sidecar)
		}
	}
	// Una riga sola dice quale manca.
	for _, testo := range []string{"sidecar_trascrizione = /opt/srv\n", "sidecar_trascrizione_porta = 27302\n"} {
		if _, err := LeggiCon(scrivi(t, testo), regoleProva()); err == nil ||
			!strings.Contains(err.Error(), "vuole sia «sidecar_trascrizione» sia «sidecar_trascrizione_porta»") {
			t.Errorf("%q: %v", testo, err)
		}
	}
	// Leggi usa il catalogo incorporato: oggi vuoto (D-198), quindi la ricetta dell'estrazione non si accetta ancora.
	if _, err := Leggi(scrivi(t, estrazione+"sidecar_estrazione_porta = 27301\n")); err == nil ||
		!strings.Contains(err.Error(), "catalogo") {
		t.Errorf("catalogo del repo: %v", err)
	}
}

// Il file della configurazione del PC non si legge se altri possono scriverlo (slice 200, solo Go), come i segreti
// (segreti.LeggiFile): chi può cambiarlo sceglie gli indirizzi su cui nascono i link e i programmi dei sidecar. Il
// gruppo o gli altri con il permesso di scrittura, un link al posto del file o un file che non è regolare fermano la
// lettura con un errore che dice cosa correggere; leggibile da tutti va bene (non è un segreto). Un file che manca
// resta una configurazione vuota.
func TestPermessiDelFile(t *testing.T) {
	testo := "indirizzo_interno = https://negozio.esempio.ts.net\n"
	for _, perm := range []os.FileMode{0o600, 0o640, 0o644, 0o444, 0o400} {
		p := scrivi(t, testo)
		if err := os.Chmod(p, perm); err != nil {
			t.Fatal(err)
		}
		if c, err := Leggi(p); err != nil || c.IndirizzoInterno != "https://negozio.esempio.ts.net" {
			t.Errorf("%04o: %+v %v", perm, c, err)
		}
	}
	for _, perm := range []os.FileMode{0o660, 0o664, 0o606, 0o666, 0o620, 0o602, 0o777} {
		p := scrivi(t, testo)
		if err := os.Chmod(p, perm); err != nil {
			t.Fatal(err)
		}
		c, err := Leggi(p)
		if err == nil || c.IndirizzoInterno != "" || !strings.Contains(err.Error(), "scriverlo") || !strings.Contains(err.Error(), p) {
			t.Errorf("%04o: %+v %v", perm, c, err)
		}
	}
	vero := scrivi(t, testo)
	link := filepath.Join(t.TempDir(), "link.conf")
	if err := os.Symlink(vero, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Leggi(link); err == nil || !strings.Contains(err.Error(), "non un link") {
		t.Errorf("un link al posto del file: %v", err)
	}
	// Un errore che non è il link (qui: la cartella non si attraversa) dice l'errore vero, non «link» (giro 200a).
	if os.Geteuid() != 0 {
		chiusa := t.TempDir()
		dentro := filepath.Join(chiusa, "apparecchio.conf")
		if err := os.WriteFile(dentro, []byte(testo), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(chiusa, 0o000); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(chiusa, 0o700) })
		_, err := Leggi(dentro)
		if err == nil || strings.Contains(err.Error(), "link") || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("permesso negato: %v", err)
		}
	}
	// Una cartella si ferma al controllo del file regolare, con il suo messaggio (prove di mutazione della slice 200).
	if _, err := Leggi(t.TempDir()); err == nil || !strings.Contains(err.Error(), "deve essere un file regolare") {
		t.Errorf("una cartella: %v", err)
	}
	if c, err := Leggi(filepath.Join(t.TempDir(), "manca.conf")); err != nil || c.IndirizzoInterno != "" {
		t.Errorf("file che manca: %+v %v", c, err)
	}
}
