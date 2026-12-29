package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/jobs"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/uscita"
	"github.com/L0cutus/gestrip/internal/versione"
)

// Il modo demo di serve (slice 268, D-263): l'accensione doppia e tutto quello che resta spento.

const pwDemo = "password-della-prova-268"

// databaseDemo crea un database; migrato lo porta allo schema di oggi, segno ci mette il segno del negozio finto.
func databaseDemo(t *testing.T, migrato, segno bool) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "g.db")
	conDatabase(t, p, func(d *db.DB) {
		if migrato {
			if _, err := d.Migra(context.Background(), clock.Sistema{}); err != nil {
				t.Fatal(err)
			}
		}
		if segno {
			mettiSegno(t, d)
		}
	})
	return p
}

func mettiSegno(t *testing.T, d *db.DB) {
	t.Helper()
	if _, err := d.Scrittura.Exec(fmt.Sprintf("PRAGMA application_id = %d", db.SegnoNegozioFinto)); err != nil {
		t.Fatal(err)
	}
}

// cartellaCome è l'impronta di ogni file della cartella: nomi e byte.
func cartellaCome(t *testing.T, dir string) string {
	t.Helper()
	voci, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var s strings.Builder
	for _, v := range voci {
		b, err := os.ReadFile(filepath.Join(dir, v.Name()))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&s, "%s %x\n", v.Name(), sha256.Sum256(b))
	}
	return s.String()
}

// demoRifiutata lancia un serve che non deve partire; se parte la prova cade e lo ferma, invece di restare appesa.
func demoRifiutata(t *testing.T, nome string, o opzioniServe) error {
	t.Helper()
	ctx, ferma := context.WithCancel(context.Background())
	defer ferma()
	return serve(ctx, o, func(net.Addr, net.Addr) { t.Errorf("%s: serve è partito", nome); ferma() })
}

// Con una sola metà dell'accensione serve non parte e dice quale manca; il database, anche mai migrato, resta com'era al
// byte e accanto non nasce niente. Con la riga e senza il file, il file non si crea. Una riga «demo = no» è come nessuna.
func TestServeDemoAccensioneDoppia(t *testing.T) {
	for nome, c := range map[string]struct {
		conf           string
		migrato, segno bool
		vuole          string
	}{
		"solo la riga":                   {"demo = si\n", true, false, "non è un negozio finto"},
		"solo la riga, mai migrato":      {"demo = si\n", false, false, "non è un negozio finto"},
		"solo il segno":                  {"", true, true, "è un negozio finto"},
		"solo il segno, mai migrato":     {"", false, true, "è un negozio finto"},
		"solo il segno e la riga del no": {"demo = no\n", true, true, "è un negozio finto"},
	} {
		p := databaseDemo(t, c.migrato, c.segno)
		prima := cartellaCome(t, filepath.Dir(p))
		o := opzioniServe{SenzaVolumeCifrato: true, DB: p, Config: configurazione(t, c.conf), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard}
		err := demoRifiutata(t, nome, o)
		if err == nil || !strings.Contains(err.Error(), c.vuole) || !strings.Contains(err.Error(), "Niente è stato toccato") || !strings.Contains(err.Error(), "demo = si") {
			t.Errorf("%s: errore %v", nome, err)
		}
		if dopo := cartellaCome(t, filepath.Dir(p)); dopo != prima {
			t.Errorf("%s: database toccato:\n%s\n%s", nome, prima, dopo)
		}
	}
	p := filepath.Join(t.TempDir(), "non-c-e.db")
	o := opzioniServe{SenzaVolumeCifrato: true, DB: p, Config: configurazione(t, "demo = si\n"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard}
	if err := demoRifiutata(t, "senza database", o); err == nil || !strings.Contains(err.Error(), "negoziofinto") {
		t.Errorf("senza database: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Errorf("database creato: %v", err)
	}
}

// Con «demo = si» la durata è obbligatoria: senza, serve non parte e non tocca niente (slice 270). Senza la demo la riga
// non serve e, se c'è, non cambia niente: il serve di TestServeDemoCasoPositivo la ha.
func TestServeDemoVuoleLaDurata(t *testing.T) {
	p := databaseDemo(t, true, true)
	prima := cartellaCome(t, filepath.Dir(p))
	o := opzioniServe{SenzaVolumeCifrato: true, DB: p, Config: configurazione(t, "demo = si\n"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard}
	if err := demoRifiutata(t, "senza durata", o); err == nil || !strings.Contains(err.Error(), "«demo_ricambio = 2h»") {
		t.Errorf("errore %v", err)
	}
	if dopo := cartellaCome(t, filepath.Dir(p)); dopo != prima {
		t.Errorf("database toccato:\n%s\n%s", prima, dopo)
	}
}

// Un segno rimasto solo nel -wal (un processo ucciso) nell'intestazione del file non si vede: lo trova il secondo
// controllo, a database aperto e prima delle migrazioni.
func TestServeDemoSegnoNelWal(t *testing.T) {
	copia := filepath.Join(t.TempDir(), "g.db")
	da := filepath.Join(t.TempDir(), "g.db")
	conDatabase(t, da, func(d *db.DB) {
		if _, err := d.Scrittura.Exec(`CREATE TABLE prova (x)`); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Scrittura.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
			t.Fatal(err)
		}
		mettiSegno(t, d)
		for _, f := range []string{"", "-wal"} {
			b, err := os.ReadFile(da + f)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(copia+f, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	})
	if segno, err := db.SegnoNelFile(copia); err != nil || segno {
		t.Fatalf("la prova non prova niente: segno %v, %v", segno, err)
	}
	// Con la riga giusta e il segno solo nel -wal si rifiuta prima di aprire: il segno deve stare nel file.
	o := opzioniServe{SenzaVolumeCifrato: true, DB: copia, Config: configurazione(t, "demo = si\n"), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard}
	if err := demoRifiutata(t, "riga giusta, segno nel wal", o); err == nil || !strings.Contains(err.Error(), "non è un negozio finto") {
		t.Errorf("riga giusta: errore %v", err)
	}
	o = opzioniServe{SenzaVolumeCifrato: true, DB: copia, Config: configurazione(t, ""), Interna: "127.0.0.1:0", Pubblica: "127.0.0.1:0", avvisi: io.Discard}
	if err := demoRifiutata(t, "segno nel wal", o); err == nil || !strings.Contains(err.Error(), "è un negozio finto") ||
		strings.Contains(strings.ToLower(err.Error()), "toccato") { // aprire e chiudere porta il -wal nel file
		t.Errorf("errore %v", err)
	}
	conDatabase(t, copia, func(d *db.DB) {
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE type = 'table'`).Scan(&n); err != nil || n != 1 {
			t.Errorf("tabelle %d, %v: il database è stato migrato", n, err)
		}
	})
}

// smtpContato è un server SMTP finto che conta le connessioni: basta una per far cadere la prova.
func smtpContato(t *testing.T, n *atomic.Int64) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			n.Add(1)
			_ = c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// dentroDemo entra nella faccia interna e dà una funzione che apre una pagina.
func dentroDemo(t *testing.T, base, email string) func(metodo, percorso string, form url.Values) (int, string) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jarInChiaro{jar}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	vai := func(metodo, percorso string, form url.Values) (int, string) {
		req, err := http.NewRequest(metodo, base+percorso, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = r.Body.Close() }()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	_, login := vai("GET", "/login", nil)
	m := regexp.MustCompile(`name="_csrf_token" type="hidden" value="([^"]+)"`).FindStringSubmatch(login)
	if m == nil {
		t.Fatalf("login senza token: %.300q", login)
	}
	if codice, corpo := vai("POST", "/login", url.Values{"_csrf_token": {m[1]}, "user[email]": {email}, "user[password]": {pwDemo}}); codice != http.StatusFound {
		t.Fatalf("accesso di %s: %d %.300q", email, codice, corpo)
	}
	return vai
}

// jarInChiaro tiene i cookie Secure anche su http://127.0.0.1.
type jarInChiaro struct{ http.CookieJar }

func (j jarInChiaro) SetCookies(u *url.URL, cc []*http.Cookie) {
	s := *u
	s.Scheme = "https"
	j.CookieJar.SetCookies(&s, cc)
}
func (j jarInChiaro) Cookies(u *url.URL) []*http.Cookie {
	s := *u
	s.Scheme = "https"
	return j.CookieJar.Cookies(&s)
}

// canaliFinti sono un Bot API e un server SMTP finti che contano quello che ricevono.
type canaliFinti struct {
	letture, invii, posta atomic.Int64
	porta                 int
}

func nuoviCanaliFinti(t *testing.T) *canaliFinti {
	t.Helper()
	c := &canaliFinti{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/getUpdates") {
			c.letture.Add(1)
			_, _ = io.ReadAll(r.Body)
			select { // la lettura lunga, corta: un lettore acceso non gira a vuoto
			case <-r.Context().Done():
			case <-time.After(300 * time.Millisecond):
			}
			_, _ = io.WriteString(w, `{"ok":true,"result":[]}`)
			return
		}
		c.invii.Add(1)
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":5}}`)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("TELEGRAM_API_ENDPOINT", srv.URL+"/")
	c.porta = smtpContato(t, &c.posta)
	return c
}

// configuraTutto mette nel database due utenti, email e Telegram configurati e accesi, le notifiche ai clienti e una riga
// in coda per canale.
func configuraTutto(t *testing.T, p string, porta int) {
	t.Helper()
	ora := "2026-01-01T09:00:00.000000Z"
	conDatabase(t, p, func(d *db.DB) {
		esegui := func(q string, a ...any) {
			if _, err := d.Scrittura.Exec(q, a...); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
		for email, ruolo := range map[string]string{"direzione@example.invalid": "titolare", "demo@example.invalid": "dipendente"} {
			esegui(`INSERT INTO utenti (email, ruolo, attivo, hash_password, creato_il, aggiornato_il) VALUES (?, ?, 1, ?, ?, ?)`,
				email, ruolo, accounts.Hash(pwDemo), ora, ora)
		}
		esegui(`INSERT INTO segreti_provider (nome, valore, aggiornato_il) VALUES ('outgoing.telegram.bot_token', '42:AAH-finto', ?)`, ora)
		for k, v := range map[string]string{"outgoing.telegram.chat_id": "-1001", uscita.ChiaveTelegramAcceso: "1", uscita.ChiaveEmailAcceso: "1",
			uscita.ChiaveNotificheClienti: "1", // senza, il lettore Telegram non parte neanche fuori dalla demo

			"outgoing.smtp.host": "127.0.0.1", "outgoing.smtp.port": fmt.Sprint(porta), "outgoing.smtp.security": "none",
			"outgoing.smtp.from_address": "negozio@example.invalid"} {
			esegui(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)`, k, v, ora)
		}
		for canale, ind := range map[string]string{"email": "cliente@example.invalid", "telegram": "-1001"} {
			esegui(`INSERT INTO messaggi_in_uscita (canale, destinatario, indirizzo, testo, stato, tentativi, prossimo_tentativo_il, accodato_il)
				VALUES (?, 'shop', ?, 'testo', 'queued', 0, ?, ?)`, canale, ind, ora, ora)
		}
	})
}

// Il caso positivo: la stessa configurazione fuori dalla demo fa partire tutto. Il Bot API finto riceve l'invio e la
// lettura, il server SMTP finto una connessione: gli zeri di TestServeDemo non vengono da una prova vuota.
func TestServeDemoCasoPositivo(t *testing.T) {
	canali := nuoviCanaliFinti(t)
	p := databaseDemo(t, true, false)
	configuraTutto(t, p, canali.porta)
	var partiti sync.Map
	a := serveIsolatoCon(t, p, &partiti, func(o *opzioniServe) { o.Config = configurazione(t, "demo = no\ndemo_ricambio = 2h\n") })
	for fine := time.Now().Add(15 * time.Second); canali.letture.Load() == 0 || canali.invii.Load() == 0 || canali.posta.Load() == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(fine) {
			t.Errorf("fuori dalla demo: letture %d, invii %d, SMTP %d", canali.letture.Load(), canali.invii.Load(), canali.posta.Load())
			break
		}
	}
	if err := a.ferma(); err != nil {
		t.Fatal(err)
	}
	if _, ok := partiti.Load("lavori automatici"); !ok {
		t.Error("fuori dalla demo il pianificatore non parte")
	}
	if a.dip.DemoRicambio != 0 {
		t.Error("la durata arriva alle pagine anche fuori dalla demo")
	}
	if a.dip.Demo || a.dip.Stampanti == nil || a.dip.Assistente == nil || a.dip.CopiaRemota == nil || a.dip.TornaIndietro == nil || a.dip.Aggiornamenti == nil {
		t.Errorf("fuori dalla demo mancano dipendenze: %+v", a.dip)
	}
}

// Il modo demo acceso, con tutto configurato e acceso nel database e nel file dell'apparecchio (email, Telegram, righe in
// coda, chiavetta, aggiornamenti, sidecar): il server SMTP e il Bot API finti non ricevono niente, le righe restano in
// coda, nessun lavoro automatico aspetta il suo giro, nessun sidecar si prepara, e alle pagine mancano stampanti,
// assistente, copia remota, aggiornamenti e ritorno. La faccia pubblica è aperta. Il titolare vede la fascia sulle sue
// pagine e non può riaccendere niente.
func TestServeDemo(t *testing.T) {
	canali := nuoviCanaliFinti(t)
	vera := aspettaPer
	t.Cleanup(func() { aspettaPer = vera })
	// Con le chiavi e una versione vera il controllo degli aggiornamenti partirebbe: a fermarlo è solo la demo.
	chiavi, versioneVera := ciSonoChiavi, versione.Versione
	t.Cleanup(func() { ciSonoChiavi, versione.Versione = chiavi, versioneVera })
	ciSonoChiavi, versione.Versione = func() bool { return true }, "1.2.0"
	var partiti sync.Map
	aspettaPer = func(ctx context.Context, d time.Duration) bool {
		partiti.Store("attesa della coda o del lettore Telegram: "+d.String(), true)
		<-ctx.Done()
		return false
	}
	p := databaseDemo(t, true, true)
	configuraTutto(t, p, canali.porta)
	// Le quote quasi piene: 200 sessioni aperte e una sola visita ancora da scrivere.
	conDatabase(t, p, func(d *db.DB) {
		u := accounts.NuoviUtenti(d, clock.Sistema{})
		for i := range sessioniInDemo {
			if err := u.ApriSessione(context.Background(), 1, fmt.Sprint("vecchia-", i), time.Now().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := d.Scrittura.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < ?)
			INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il)
			SELECT 'demo', 'repair.viewed', 'repair', '1', 'ok', '{}', '2026-01-01T09:00:00.000000Z' FROM n`, visiteInDemo-1); err != nil {
			t.Fatal(err)
		}
	})
	programma := filepath.Join(t.TempDir(), "sidecar-finto")
	if err := os.WriteFile(programma, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	conf := "demo = si\ndemo_ricambio = 3h\nbackup_chiavetta = /mnt/chiavetta-inventata\naggiornamenti_indirizzo = https://aggiornamenti.example.invalid\n" +
		"sidecar_trascrizione = " + programma + " {porta}\nsidecar_trascrizione_porta = 27311\n"
	a := serveIsolatoCon(t, p, &partiti, func(o *opzioniServe) {
		o.Config = configurazione(t, conf)
		o.conSidecar = func(*sidecar.Supervisore) { partiti.Store("sidecar", true) }
	})
	if !strings.Contains(a.avvisi.String(), "MODO DEMO") {
		t.Errorf("avvisi: %q", a.avvisi.String())
	}
	fascia := []byte(`id="demo-band"`)
	for _, u := range []string{a.pubblica + "/privacy", a.interna + "/login"} {
		if c, corpo := richiesta(t, "GET", u); c != http.StatusOK || !bytes.Contains([]byte(corpo), fascia) || strings.Contains(corpo, "manutenzione") {
			t.Errorf("%s: %d", u, c)
		}
	}
	// La durata dei testi è quella della riga.
	if _, corpo := richiesta(t, "GET", a.pubblica+"/privacy"); strings.Count(corpo, "Ogni tre ore") != 2 {
		t.Error("fascia e privacy non dicono la durata di demo_ricambio")
	}
	d := a.dip
	if !d.Demo || d.CopiaIsolata || d.Stampanti != nil || d.Assistente != nil || d.CopiaRemota != nil || d.TornaIndietro != nil || d.RitornoNotte != nil ||
		d.Prenotazione != nil || d.Aggiornamenti != nil || d.Aggiornamento != nil || d.MessiDaParte != nil || d.EstrazioneLocale != nil {
		t.Errorf("dipendenze della demo: %+v", d)
	}
	if a.notturno == nil || a.notturno.Configurato() {
		t.Error("backup sulla chiavetta configurato nella demo")
	}
	if st, err := a.notturno.Stato(context.Background()); err != nil || len(st.Allarme()) != 0 {
		t.Errorf("banner dei backup nella demo: %+v %v", st.Allarme(), err)
	}
	tit := dentroDemo(t, a.interna, "direzione@example.invalid")
	for _, perc := range []string{"/", "/", "/", "/settings/promemoria", "/settings/backup", "/settings/backup/ripristino", "/settings/providers", "/settings/aggiornamenti",
		"/settings/aggiornamenti/torna-indietro", "/settings/stampanti"} {
		if c, corpo := tit("GET", perc, nil); c != http.StatusOK || !strings.Contains(corpo, string(fascia)) {
			t.Errorf("titolare %s: %d", perc, c)
		}
	}
	for _, perc := range []string{"/settings/providers/prova", "/settings/providers/prova-telegram", "/settings/promemoria/esegui", "/settings/backup/esegui"} {
		if c, _ := tit("POST", perc, url.Values{}); c != http.StatusForbidden {
			t.Errorf("titolare POST %s: %d", perc, c)
		}
	}
	dentroDemo(t, a.interna, "demo@example.invalid")
	// Anche senza passare dalle pagine: la coda non ha un canale e «Esegui adesso» rifiuta.
	_, err := d.Lavori.EseguiAMano(context.Background(), jobs.Nomi[0], audit.Contesto{Attore: "direzione@example.invalid"})
	if !errors.Is(err, jobs.ErrCopiaIsolata) {
		t.Errorf("un lavoro a mano nella demo: %v", err)
	}
	time.Sleep(500 * time.Millisecond) // il primo giro della coda e del lettore, come TestServeCopiaIsolata
	if err := a.ferma(); err != nil {
		t.Fatal(err)
	}
	if canali.letture.Load() != 0 || canali.invii.Load() != 0 || canali.posta.Load() != 0 {
		t.Errorf("richieste ricevute: letture Telegram %d, invii %d, SMTP %d", canali.letture.Load(), canali.invii.Load(), canali.posta.Load())
	}
	// Le quote (slice 270): serve le accende davvero.
	conDatabase(t, p, func(d *db.DB) {
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM sessioni`).Scan(&n); err != nil || n != sessioniInDemo {
			t.Errorf("sessioni aperte %d, volute %d: %v", n, sessioniInDemo, err)
		}
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit WHERE azione = 'repair.index_viewed'`).Scan(&n); err != nil || n != 1 {
			t.Errorf("visite scritte %d, voluta una sola, l'ultima prima del tetto: %v", n, err)
		}
	})
	partiti.Range(func(k, _ any) bool { t.Errorf("partito nella demo: %v", k); return true })
	conDatabase(t, p, func(d *db.DB) {
		var n int
		if err := d.Lettura.QueryRow(`SELECT count(*) FROM messaggi_in_uscita WHERE stato = 'queued' AND tentativi = 0`).Scan(&n); err != nil || n != 2 {
			t.Errorf("righe ancora in coda: %d, %v", n, err)
		}
	})
}
