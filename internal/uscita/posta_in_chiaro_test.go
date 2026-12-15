package uscita

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// La posta senza cifratura solo verso questo PC (D-194, slice 200, solo Go): la sicurezza «Nessuna» vale per un relay
// sullo stesso PC (gli host di assist.HostDiQuestaMacchina); verso un server esterno la pagina non la salva, e una
// configurazione così arrivata dall'import ferma gli invii (quelle già in coda aspettano, le nuove non si accodano) e
// si vede in rosso. Dati
// inventati, nessun server vero.

// inventario: ADM-09, CLI-43
func TestPostaInChiaroSoloVersoQuestoPC(t *testing.T) {
	casi := []struct {
		server string
		fuori  bool
	}{
		{"localhost", false},
		{"127.0.0.1", false},
		{"::1", false},
		{"[::1]", false},
		{"smtp.example.invalid", true},
		{"127.0.0.2", true}, // come l'assistente: solo gli host della lista, non tutta la 127/8
		{"LOCALHOST", true}, // scritto diverso: esterno, il caso prudente
		{"192.168.1.10", true},
	}
	for _, k := range casi {
		t.Run(k.server, func(t *testing.T) {
			cfg := ConfigSMTP{Server: k.server, Porta: 25, Sicurezza: SicurezzaNessuna, Mittente: "negozio@example.invalid"}
			if cfg.InChiaroFuori() != k.fuori || cfg.Usabile() == k.fuori {
				t.Errorf("in chiaro fuori %v, usabile %v", cfg.InChiaroFuori(), cfg.Usabile())
			}
			for _, s := range []string{SicurezzaStartTLS, SicurezzaTLS} {
				cfg.Sicurezza = s
				if cfg.InChiaroFuori() || !cfg.Usabile() {
					t.Errorf("%s: in chiaro fuori %v, usabile %v", s, cfg.InChiaroFuori(), cfg.Usabile())
				}
			}
		})
	}
	// Senza server non è «in chiaro fuori» (è solo non configurata).
	if (ConfigSMTP{Sicurezza: SicurezzaNessuna}).InChiaroFuori() {
		t.Error("senza server: in chiaro fuori")
	}
}

// inventario: ADM-09
// La pagina rifiuta «Nessuna» verso un server esterno con l'errore sotto la sicurezza (e niente scritto); verso
// questo PC salva. Si guardano i valori finali: un modulo che cambia solo il nome lascia la configurazione importata
// in chiaro verso fuori, e anche lui è rifiutato finché non si corregge.
func TestSalvaSMTPInChiaroVersoFuori(t *testing.T) {
	ctx := context.Background()
	c, _ := codaSMTP(t)
	m := ModuloSMTP{"host": "smtp.example.invalid", "port": "25", "security": "none", "username": "", "password": "",
		"from_address": "negozio@example.invalid", "from_name": "Negozio"}
	rif, err := c.SalvaSMTP(ctx, m, contesto)
	if err != nil {
		t.Fatal(err)
	}
	if rif == nil {
		t.Fatal("salvato in chiaro verso fuori")
	}
	if want := []string{msgChiaroFuori}; !slices.Equal(rif.Errori["security"], want) || len(rif.Errori) != 1 {
		t.Errorf("errori %q", rif.Errori)
	}
	if n := conta(t, c.d, `SELECT (SELECT count(*) FROM impostazioni WHERE chiave LIKE 'outgoing.%') + (SELECT count(*) FROM eventi_audit)`); n != 0 {
		t.Errorf("scritto qualcosa: %d", n)
	}
	for _, server := range []string{"localhost", "127.0.0.1", "::1"} {
		if rif, err := c.SalvaSMTP(ctx, con(m, "host", server), contesto); err != nil || rif != nil {
			t.Errorf("%s: %v %+v", server, err, rif)
		}
	}
	for _, s := range []string{"starttls", "tls"} {
		if rif, err := c.SalvaSMTP(ctx, con(m, "security", s), contesto); err != nil || rif != nil {
			t.Errorf("%s verso fuori: %v %+v", s, err, rif)
		}
	}
	// La configurazione importata in chiaro verso fuori: cambiare solo il nome non basta.
	scriviConfigSMTP(t, c.d, map[string]string{"outgoing.smtp.host": "smtp.example.invalid", "outgoing.smtp.security": "none"}, "")
	rif, err = c.SalvaSMTP(ctx, ModuloSMTP{"from_name": "Negozio nuovo"}, contesto)
	if err != nil || rif == nil || !slices.Equal(rif.Errori["security"], []string{msgChiaroFuori}) {
		t.Errorf("solo il nome: %v %+v", err, rif)
	}
	if rif, err := c.SalvaSMTP(ctx, ModuloSMTP{"security": "starttls"}, contesto); err != nil || rif != nil {
		t.Errorf("corretta: %v %+v", err, rif)
	}
	// Svuotare tutto resta possibile (nessun server).
	if rif, err := c.SalvaSMTP(ctx, ModuloSMTP{"host": "", "security": "none", "from_address": ""}, contesto); err != nil || rif != nil {
		t.Errorf("vuota: %v %+v", err, rif)
	}
}

// inventario: ADM-09, CLI-43, CLI-51
// Una configurazione importata in chiaro verso un server esterno, con l'invio acceso: il canale non è attivo, Accoda
// la rifiuta come non configurata, il giro lascia ferme le email in coda (nessun tentativo), «Manda» a mano, la prova e
// l'invio subito al negozio danno «not_configured» senza aprire connessioni, l'accensione è rifiutata e la pagina lo
// segnala. Corretta (STARTTLS), il canale torna attivo e le email in coda ripartono.
func TestPostaImportataInChiaroFermaGliInvii(t *testing.T) {
	ctx := context.Background()
	c, p := codaSMTP(t)
	scriviConfigSMTP(t, c.d, map[string]string{"outgoing.smtp.host": "127.0.0.9", "outgoing.smtp.port": "1",
		"outgoing.smtp.security": "none", "outgoing.smtp.from_address": "negozio@example.invalid"}, "")
	res, err := c.d.Scrittura.Exec(`INSERT INTO messaggi_in_uscita (canale, destinatario, indirizzo, testo, stato, tentativi,
		prossimo_tentativo_il, accodato_il) VALUES ('email', 'customer', 'cliente@example.com', 'importata', 'queued', 0, ?1, ?1)`,
		"2026-01-01T09:00:00.000000Z")
	if err != nil {
		t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	if err := c.ImpostaEmail(ctx, true, contesto); !errors.Is(err, ErrNonConfigurato) {
		t.Errorf("accensione: %v", err)
	}
	accendiEmail(t, c.d) // acceso prima della 200, o a mano: gli invii si fermano lo stesso
	if a, err := EmailAttiva(ctx, c.d.Lettura); err != nil || a {
		t.Errorf("attiva %v %v", a, err)
	}
	dest, cont := email("cliente@example.com", "testo")
	if _, err := c.Accoda(ctx, dest, cont, contesto); !errors.Is(err, ErrNonConfigurato) {
		t.Errorf("Accoda: %v", err)
	}
	if e, err := c.Giro(ctx, PerGiro); err != nil || e != (Esito{}) {
		t.Errorf("giro: %+v %v", e, err)
	}
	if got := riga(t, c.d, id); !strings.HasPrefix(got, "queued|0|") {
		t.Errorf("riga dopo il giro: %s", got)
	}
	if _, err := p.ConsegnaAMano(ctx, Messaggio{ID: id, Canale: CanaleEmail, Destinatario: "customer", Indirizzo: "cliente@example.com",
		Testo: "importata"}); rifiuto(t, err) != erroreNonConfigurato {
		t.Errorf("a mano: %v", err)
	}
	if e := c.MandaSubitoAlNegozio(ctx, CanaleEmail, "oggetto", "testo"); e != erroreNonConfigurato {
		t.Errorf("subito al negozio: %q", e)
	}
	if _, err := c.MandaProva(ctx, contesto); !errors.Is(err, ErrNonConfigurato) {
		t.Errorf("prova: %v", err)
	}
	pg, err := c.PaginaSMTP(ctx)
	if err != nil || !pg.InChiaroFuori || pg.Configurata {
		t.Errorf("pagina: %+v %v", pg, err)
	}
	// Corretta: il canale torna attivo e la riga in coda si prova (il server non c'è: un tentativo fallito).
	scriviConfigSMTP(t, c.d, map[string]string{"outgoing.smtp.security": "starttls"}, "")
	if a, err := EmailAttiva(ctx, c.d.Lettura); err != nil || !a {
		t.Errorf("corretta: attiva %v %v", a, err)
	}
	if pg, _ := c.PaginaSMTP(ctx); pg.InChiaroFuori || !pg.Configurata {
		t.Errorf("pagina corretta: %+v", pg)
	}
	if e, err := c.Giro(ctx, PerGiro); err != nil || e.Riprovati+e.Falliti != 1 {
		t.Errorf("giro dopo la correzione: %+v %v", e, err)
	}
}
