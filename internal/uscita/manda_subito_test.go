package uscita

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// L'invio subito al negozio (slice 174): destination_for_shop/1 con deliver_now/2, per il link della password
// dimenticata. Solo il Bot API finto e l'SMTP finto: nessun invio vero.

const testoConLink = "🔐 Reset password del titolare\nNegozio: Negozio\n\nLink valido 30 min, monouso:\n" +
	"https://negozio.esempio.ts.net:8443/reset/TOKENINVENTATOTOKENINVENTATOTOKENINVENTATO1\n\nSe non hai richiesto il reset, ignora questo messaggio."

const tokenNelTesto = "TOKENINVENTATOTOKENINVENTATOTOKENINVENTATO1"

func righeInCoda(t *testing.T, d *db.DB) int {
	t.Helper()
	var n int
	if err := d.Lettura.QueryRow(`SELECT count(*) FROM messaggi_in_uscita`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// inventario: ACC-13
// Telegram: un sendMessage alla chat del negozio con il testo com'è (senza parse_mode né tastiera), «» se preso;
// nessuna riga nella coda, niente nel registro del processo.
func TestMandaSubitoTelegram(t *testing.T) {
	c, _, b := codaTelegram(t)
	var reg bytes.Buffer
	c.ConRegistro(slog.New(slog.NewTextHandler(&reg, nil)))
	if e := c.MandaSubitoAlNegozio(context.Background(), CanaleTelegram, "", testoConLink); e != "" {
		t.Fatalf("esito %q", e)
	}
	r := b.tutte()
	if len(r) != 1 || !strings.HasSuffix(r[0].Percorso, "/sendMessage") || r[0].Corpo["chat_id"] != chatFinta ||
		r[0].Corpo["text"] != testoConLink || len(r[0].Corpo) != 2 {
		t.Fatalf("richieste %+v", r)
	}
	if n := righeInCoda(t, c.d); n != 0 {
		t.Errorf("righe nella coda: %d", n)
	}
	if reg.Len() != 0 {
		t.Errorf("registro: %q", reg.String())
	}
}

// inventario: ACC-13
// Telegram spento (D-03, D-166) o senza configurazione: «not_configured» senza richieste; un rifiuto del Bot API
// «refused», mai le sue parole (che potrebbero ripetere il testo); un canale senza provider (copia isolata) o
// sconosciuto «not_configured».
func TestMandaSubitoTelegramCasi(t *testing.T) {
	ctx := context.Background()
	c, _, b := codaTelegram(t)
	impostaTelegram(t, c.d, tokenFinto, chatFinta, false)
	if e := c.MandaSubitoAlNegozio(ctx, CanaleTelegram, "", testoConLink); e != "not_configured" || b.quante() != 0 {
		t.Errorf("spento: %q, richieste %d", e, b.quante())
	}
	impostaTelegram(t, c.d, tokenFinto, "", true)
	if e := c.MandaSubitoAlNegozio(ctx, CanaleTelegram, "", testoConLink); e != "not_configured" || b.quante() != 0 {
		t.Errorf("senza chat: %q, richieste %d", e, b.quante())
	}
	impostaTelegram(t, c.d, tokenFinto, chatFinta, true)
	b.risposta(rifiutoBot(400, "Bad Request: "+testoConLink))
	if e := c.MandaSubitoAlNegozio(ctx, CanaleTelegram, "", testoConLink); e != "refused" || b.quante() != 1 {
		t.Errorf("rifiutato: %q, richieste %d", e, b.quante())
	}
	b.risposta(func(richiestaBot) (int, string) { return 500, "{}" })
	if e := c.MandaSubitoAlNegozio(ctx, CanaleTelegram, "", testoConLink); e != "refused" {
		t.Errorf("500: %q", e)
	}
	if e := c.MandaSubitoAlNegozio(ctx, "sms", "", testoConLink); e != "not_configured" {
		t.Errorf("canale sconosciuto: %q", e)
	}
	isolata := Nuova(c.d, c.o, map[string]Provider{})
	if e := isolata.MandaSubitoAlNegozio(ctx, CanaleTelegram, "", testoConLink); e != "not_configured" || b.quante() != 2 {
		t.Errorf("senza provider: %q, richieste %d", e, b.quante())
	}
	if n := righeInCoda(t, c.d); n != 0 {
		t.Errorf("righe nella coda: %d", n)
	}
}

// providerInPanico va in panico con il testo del messaggio.
type providerInPanico struct{}

func (providerInPanico) Consegna(_ context.Context, m Messaggio) (string, error) { panic(m.Testo) }

// inventario: ACC-13
// Un provider in panico: «refused», e nel registro del processo solo il canale, mai il testo.
func TestMandaSubitoPanico(t *testing.T) {
	d, o := apriDB(t)
	impostaTelegram(t, d, tokenFinto, chatFinta, true)
	var reg bytes.Buffer
	c := Nuova(d, o, map[string]Provider{CanaleTelegram: providerInPanico{}}).ConRegistro(slog.New(slog.NewTextHandler(&reg, nil)))
	if e := c.MandaSubitoAlNegozio(context.Background(), CanaleTelegram, "", testoConLink); e != "refused" {
		t.Errorf("esito %q", e)
	}
	if strings.Contains(reg.String(), tokenNelTesto) || !strings.Contains(reg.String(), "panico") {
		t.Errorf("registro: %q", reg.String())
	}
}

// configuraSMTPFinto scrive la configurazione del server finto, senza cifratura (127.0.0.1), con il mittente
// del negozio.
func configuraSMTPFinto(t *testing.T, d *db.DB, s *serverFinto) {
	t.Helper()
	scriviConfigSMTP(t, d, map[string]string{
		"outgoing.smtp.host": "127.0.0.1", "outgoing.smtp.port": fmt.Sprint(s.porta()), "outgoing.smtp.security": "none",
		"outgoing.smtp.from_address": "negozio@example.invalid",
	}, "")
}

// inventario: ACC-13
// Email: al mittente dell'SMTP del negozio (destination_for_shop(:email)), con l'oggetto; spenta (D-03, D-166)
// «not_configured» senza aprire niente; un rifiuto del server «refused». Mai una riga nella coda.
func TestMandaSubitoEmail(t *testing.T) {
	ctx := context.Background()
	d, o := apriDB(t)
	s := avviaServerFinto(t, &serverFinto{})
	configuraSMTPFinto(t, d, s)
	p := NuovoSMTP(d, o)
	p.tempo = 2 * time.Second
	c := Nuova(d, o, map[string]Provider{CanaleEmail: p})
	if e := c.MandaSubitoAlNegozio(ctx, CanaleEmail, "[Negozio] Reset password del titolare", testoConLink); e != "not_configured" || s.haRicevuto("") {
		t.Fatalf("spenta: %q, ricevuti %q", e, s.ricevuti())
	}
	accendiEmail(t, d)
	if e := c.MandaSubitoAlNegozio(ctx, CanaleEmail, "[Negozio] Reset password del titolare", testoConLink); e != "" {
		t.Fatalf("esito %q", e)
	}
	s.fine(t)
	if !s.haRicevuto("RCPT TO:<negozio@example.invalid>") || !strings.Contains(s.corpo(), "Subject: [Negozio] Reset password del titolare\r\n") {
		t.Errorf("ricevuti %q, corpo %q", s.ricevuti(), s.corpo())
	}
	s2 := avviaServerFinto(t, &serverFinto{Risposte: map[string]string{"RCPT": "550 5.1.1 " + tokenNelTesto}})
	configuraSMTPFinto(t, d, s2)
	if e := c.MandaSubitoAlNegozio(ctx, CanaleEmail, "x", testoConLink); e != "refused" {
		t.Errorf("rifiutata: %q", e)
	}
	if n := righeInCoda(t, d); n != 0 {
		t.Errorf("righe nella coda: %d", n)
	}
}

// inventario: ACC-13
// Revisione 174: una configurazione del canale che non si legge (qui la tabella dei segreti sparita) è «refused», mai
// «not_configured», e non manda niente (decisione del coordinatore dell'08/12).
func TestMandaSubitoConfigurazioneIlleggibile(t *testing.T) {
	c, _, b := codaTelegram(t)
	if _, err := c.d.Scrittura.Exec(`ALTER TABLE segreti_provider RENAME TO segreti_provider_via`); err != nil {
		t.Fatal(err)
	}
	if e := c.MandaSubitoAlNegozio(context.Background(), CanaleTelegram, "", testoConLink); e != esitoRifiutato {
		t.Errorf("esito %q", e)
	}
	if r := b.tutte(); len(r) != 0 {
		t.Errorf("richieste %+v", r)
	}
}
