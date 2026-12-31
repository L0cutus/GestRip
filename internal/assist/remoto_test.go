package assist

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/tools/banco/modellofinto"
)

// La seconda serratura e la conferma degli indirizzi remoti (slice 201e-2, D-221, nota 8 di docs/domande-aperte.md):
//   - (A) una famiglia con la chiave e un indirizzo http verso un'altra macchina vale non configurata anche in uso, come
//     la seconda serratura dell'SMTP (069): niente richieste, niente audit;
//   - (B) un indirizzo remoto (host che non è questa macchina, https compreso) si usa solo se è quello confermato dal
//     titolare (assist.<famiglia>.remoto_confermato): «Salva» con l'indirizzo cambiato lo conferma, il pulsante a parte
//     (Conferma) lo conferma con l'audit assist.remote_confirmed, senza l'indirizzo.
//
// Il server «remoto» dei test ascolta su 127.0.0.2: per GestRip non è questa macchina (solo 127.0.0.1, localhost e
// ::1 lo sono), ma la richiesta resta sul PC. I database «scritti a mano» sono righe messe con l'SQL, come le porterebbe
// un import da un database sorgente ritoccato.

// serverRemoto è il modello finto su 127.0.0.2, con l'indirizzo http.
func serverRemoto(t *testing.T) (*modellofinto.Server, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.2:0")
	if err != nil {
		// Su Linux tutto 127.0.0.0/8 è di loopback: se non si apre, le prove «mai una richiesta» non varrebbero niente.
		if runtime.GOOS == "linux" {
			t.Fatalf("127.0.0.2 non disponibile: %v", err)
		}
		t.Skipf("127.0.0.2 non disponibile fuori da Linux: %v", err)
	}
	f := modellofinto.Nuovo()
	s := httptest.NewUnstartedServer(f)
	_ = s.Listener.Close()
	s.Listener = l
	s.Start()
	t.Cleanup(s.Close)
	return f, s.URL
}

// scriviAMano mette le righe della famiglia come le porta l'import: indirizzo (e modello) in impostazioni, la chiave
// (se c'è) in segreti_provider, senza la validazione del salvataggio e senza conferma.
func scriviAMano(t *testing.T, d *db.DB, famiglia, indirizzo, chiave string) {
	t.Helper()
	ora := "2026-11-20T09:00:00.000000Z"
	if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)
		ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore`, chiaveDi(famiglia, campoIndirizzo), indirizzo, ora); err != nil {
		t.Fatal(err)
	}
	if famiglia == FamigliaEstrazione {
		if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, 'gestrip-prova', ?)
			ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore`, chiaveDi(famiglia, campoModello), ora); err != nil {
			t.Fatal(err)
		}
	}
	if chiave != "" {
		if _, err := d.Scrittura.Exec(`INSERT INTO segreti_provider (nome, valore, aggiornato_il) VALUES (?, ?, ?)
			ON CONFLICT (nome) DO UPDATE SET valore = excluded.valore`, chiaveDi(famiglia, campoChiave), chiave, ora); err != nil {
			t.Fatal(err)
		}
	}
}

// righeAssist conta le righe d'audit di estrazione, trascrizione e conferma.
func righeAssist(t *testing.T, d *db.DB) int {
	t.Helper()
	return conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione IN ('assist.extract', 'assist.transcribe', 'assist.remote_confirmed')`)
}

// usaTutto prova estrazione, prova del modello e trascrizione e dice se le tre sono state rifiutate come non configurate.
func usaTutto(t *testing.T, i *Impostazioni) (estrOK, trascOK bool, estrazione, prova, trascrizione error) {
	t.Helper()
	ctx := context.Background()
	_, estrazione = i.EstraiDettato(ctx, dettatoDiProva, negozioVuoto, chi)
	_, prova = i.Prova(ctx, chi)
	_, trascrizione = i.Trascrivi(ctx, clipFinta(ClipMinima+10), "audio/webm", chi)
	var err error
	if estrOK, err = i.EstrazioneConfigurata(ctx); err != nil {
		t.Fatal(err)
	}
	if trascOK, err = i.TrascrizioneConfigurata(ctx); err != nil {
		t.Fatal(err)
	}
	return
}

// inventario: RIP-H-46
// (A) Chiave e indirizzo http verso un'altra macchina, da un database scritto a mano: nessuna richiesta, nessun audit,
// le due famiglie non configurate; anche dopo una conferma scritta a mano (la conferma non apre la serratura A), e il
// pulsante non conferma. La pagina lo dice (RemotoInChiaro).
func TestChiaveInChiaroMaiInUso(t *testing.T) {
	i, d := impostazioniDiProva(t)
	f, url := serverRemoto(t)
	scriviAMano(t, d, FamigliaEstrazione, url, chiaveFinta)
	scriviAMano(t, d, FamigliaTrascrizione, url, chiaveFinta)
	controlla := func(quando string) {
		t.Helper()
		estrOK, trascOK, e, p, tr := usaTutto(t, i)
		if !errors.Is(e, ErrNonConfigurato) || !errors.Is(p, ErrNonConfigurato) || !errors.Is(tr, ErrTrascrizioneNonConfigurata) || estrOK || trascOK {
			t.Errorf("%s: %v %v %v %v %v", quando, e, p, tr, estrOK, trascOK)
		}
		if n := len(f.Richieste()) + len(f.RichiesteSTT()); n != 0 {
			t.Errorf("%s: %d richieste partite con la chiave in chiaro", quando, n)
		}
		if n := righeAssist(t, d); n != 0 {
			t.Errorf("%s: %d righe d'audit", quando, n)
		}
	}
	controlla("senza conferma")
	for _, fam := range []string{FamigliaEstrazione, FamigliaTrascrizione} {
		if err := i.Conferma(context.Background(), fam, url, chi); !errors.Is(err, ErrNienteDaConfermare) {
			t.Errorf("conferma %s: %v", fam, err)
		}
	}
	for _, fam := range []string{FamigliaEstrazione, FamigliaTrascrizione} {
		if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, '2026-11-20T09:00:00.000000Z')`, ChiaveConferma(fam), url); err != nil {
			t.Fatal(err)
		}
	}
	controlla("con la conferma scritta a mano")
	p, err := i.Pagina(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Estrazione.Remoto != RemotoInChiaro || p.Trascrizione.Remoto != RemotoInChiaro || p.Estrazione.Configurata || p.Trascrizione.Configurata {
		t.Errorf("pagina %+v", p)
	}
	if p.Estrazione.Indirizzo != url {
		t.Errorf("la pagina non mostra quello che è salvato: %q", p.Estrazione.Indirizzo)
	}
}

// (B) Un indirizzo https remoto importato, non confermato: niente richieste, niente audit, non configurato; un http
// remoto senza chiave pure. Dopo la conferma parte; cambiato l'indirizzo (a mano: un altro import), la conferma decade.
func TestRemotoSoloConfermato(t *testing.T) {
	i, d := impostazioniDiProva(t)
	ctx := context.Background()
	// https remoto (127.0.0.2 non è questa macchina): mai una richiesta, nemmeno la connessione.
	scriviAMano(t, d, FamigliaEstrazione, "https://modello.example.invalid", chiaveFinta)
	scriviAMano(t, d, FamigliaTrascrizione, "https://stt.example.invalid", chiaveFinta)
	estrOK, trascOK, e, p, tr := usaTutto(t, i)
	if !errors.Is(e, ErrNonConfigurato) || !errors.Is(p, ErrNonConfigurato) || !errors.Is(tr, ErrTrascrizioneNonConfigurata) || estrOK || trascOK {
		t.Errorf("https non confermato: %v %v %v %v %v", e, p, tr, estrOK, trascOK)
	}
	if n := righeAssist(t, d); n != 0 {
		t.Errorf("%d righe d'audit", n)
	}
	pag, err := i.Pagina(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if pag.Estrazione.Remoto != RemotoDaConfermare || pag.Trascrizione.Remoto != RemotoDaConfermare || pag.Estrazione.Configurata || pag.Trascrizione.Configurata {
		t.Errorf("pagina %+v", pag)
	}
	// http remoto senza chiave: la serratura A non c'entra, serve la conferma.
	f, url := serverRemoto(t)
	if _, err := d.Scrittura.Exec(`DELETE FROM segreti_provider`); err != nil {
		t.Fatal(err)
	}
	scriviAMano(t, d, FamigliaEstrazione, url, "")
	scriviAMano(t, d, FamigliaTrascrizione, url, "")
	estrOK, trascOK, e, p, tr = usaTutto(t, i)
	if !errors.Is(e, ErrNonConfigurato) || !errors.Is(p, ErrNonConfigurato) || !errors.Is(tr, ErrTrascrizioneNonConfigurata) || estrOK || trascOK {
		t.Errorf("http non confermato: %v %v %v %v %v", e, p, tr, estrOK, trascOK)
	}
	if n := len(f.Richieste()) + len(f.RichiesteSTT()); n != 0 {
		t.Fatalf("%d richieste prima della conferma", n)
	}
	// Una conferma di un indirizzo diverso da quello salvato non vale (la pagina era vecchia).
	if err := i.Conferma(ctx, FamigliaEstrazione, "http://127.0.0.2:1", chi); !errors.Is(err, ErrNienteDaConfermare) {
		t.Errorf("conferma di un altro indirizzo: %v", err)
	}
	// La conferma, con gli spazi ai bordi di quello che la pagina mostrava.
	for _, fam := range []string{FamigliaEstrazione, FamigliaTrascrizione} {
		if err := i.Conferma(ctx, fam, " "+url+" ", chi); err != nil {
			t.Fatalf("conferma %s: %v", fam, err)
		}
		if g := ultimoEvento(t, d, "assist.remote_confirmed"); g.Risorsa != "assist_provider" || g.ID != fam || g.Esito != "ok" ||
			len(g.Dati) != 1 || g.Dati["family"] != fam || g.Attore != chi.Attore {
			t.Errorf("audit %+v", g)
		}
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'assist.remote_confirmed' AND (dati LIKE '%127.0.0.2%' OR dati LIKE '%http%')`); n != 0 {
		t.Error("l'audit della conferma porta l'indirizzo")
	}
	f.Programma(modellofinto.Buona(`{"d": "anello da lucidare"}`))
	if _, err := i.Prova(ctx, chi); err != nil {
		t.Errorf("prova dopo la conferma: %v", err)
	}
	if _, err := i.Trascrivi(ctx, clipFinta(ClipMinima+10), "audio/webm", chi); err != nil {
		t.Errorf("trascrizione dopo la conferma: %v", err)
	}
	if len(f.Richieste()) != 1 || len(f.RichiesteSTT()) != 1 {
		t.Errorf("richieste dopo la conferma %d %d", len(f.Richieste()), len(f.RichiesteSTT()))
	}
	if pag, _ = i.Pagina(ctx); pag.Estrazione.Remoto != RemotoNo || !pag.Estrazione.Configurata || pag.Trascrizione.Remoto != RemotoNo || !pag.Trascrizione.Configurata {
		t.Errorf("pagina dopo la conferma %+v", pag)
	}
	// Una seconda conferma non scrive niente.
	if err := i.Conferma(ctx, FamigliaEstrazione, url, chi); !errors.Is(err, ErrNienteDaConfermare) {
		t.Errorf("seconda conferma: %v", err)
	}
	// Cambiato l'indirizzo senza la pagina (un altro import), la conferma decade.
	altro := strings.Replace(url, "127.0.0.2", "127.0.0.3", 1)
	scriviAMano(t, d, FamigliaEstrazione, altro, "")
	scriviAMano(t, d, FamigliaTrascrizione, altro, "")
	prima := righeAssist(t, d)
	estrOK, trascOK, e, p, tr = usaTutto(t, i)
	if !errors.Is(e, ErrNonConfigurato) || !errors.Is(p, ErrNonConfigurato) || !errors.Is(tr, ErrTrascrizioneNonConfigurata) || estrOK || trascOK {
		t.Errorf("indirizzo cambiato: %v %v %v %v %v", e, p, tr, estrOK, trascOK)
	}
	if righeAssist(t, d) != prima {
		t.Error("audit con l'indirizzo cambiato")
	}
}

// «Salva» conferma solo quando il titolare cambia l'indirizzo con un valore remoto: risalvare il modulo con l'indirizzo
// importato invariato non conferma; cambiarlo sì, nella stessa transazione e senza una riga assist.remote_confirmed (la
// riga del salvataggio dice già endpoint fra i cambiati). Tornare a questa macchina toglie la conferma.
func TestSalvaConfermaSoloSeCambia(t *testing.T) {
	i, d := impostazioniDiProva(t)
	ctx := context.Background()
	scriviAMano(t, d, FamigliaEstrazione, "https://modello.example.invalid", "")
	scriviAMano(t, d, FamigliaTrascrizione, "https://stt.example.invalid", "")
	salvaBene(t, i, FamigliaEstrazione, Modulo{"endpoint": "https://modello.example.invalid", "model": "altro-modello"})
	salvaBene(t, i, FamigliaTrascrizione, Modulo{"endpoint": "https://stt.example.invalid", "glossary": "Poloni"})
	for _, fam := range []string{FamigliaEstrazione, FamigliaTrascrizione} {
		if v := impostazione(t, d, ChiaveConferma(fam)); v != "(assente)" {
			t.Errorf("%s: risalvato invariato e confermato (%q)", fam, v)
		}
	}
	if ok, _ := i.EstrazioneConfigurata(ctx); ok {
		t.Error("estrazione configurata senza conferma")
	}
	// Il browser toglie gli spazi ai bordi e gli a capo di una casella di una riga (anche in mezzo): un indirizzo importato
	// con un a capo o con spazi, risalvato dalla pagina senza toccarlo, arriva diverso dal grezzo ma non è cambiato, e
	// non si conferma da solo (revisione della 201e-2).
	for _, x := range []struct{ salvato, mandato string }{
		{"https://modello.example.invalid\n", "https://modello.example.invalid"},
		{"  https://modello.example.invalid  ", "https://modello.example.invalid"},
		{"https://modello.exa\nmple.invalid", "https://modello.example.invalid"},
		{"https://modello.exa\r\nmple.invalid\r\n", "https://modello.example.invalid"},
	} {
		scriviAMano(t, d, FamigliaEstrazione, x.salvato, chiaveFinta)
		salvaBene(t, i, FamigliaEstrazione, Modulo{"endpoint": x.mandato, "model": "modello-" + strings.Repeat("x", len(x.salvato)%7)})
		if v := impostazione(t, d, ChiaveConferma(FamigliaEstrazione)); v != "(assente)" {
			t.Errorf("%q risalvato come %q: confermato (%q)", x.salvato, x.mandato, v)
		}
		if ok, _ := i.EstrazioneConfigurata(ctx); ok {
			t.Errorf("%q: estrazione configurata senza conferma", x.salvato)
		}
		if _, err := d.Scrittura.Exec(`DELETE FROM segreti_provider`); err != nil {
			t.Fatal(err)
		}
	}
	scriviAMano(t, d, FamigliaEstrazione, "https://modello.example.invalid", "")
	salvaBene(t, i, FamigliaEstrazione, Modulo{"endpoint": "https://altro.example.invalid"})
	salvaBene(t, i, FamigliaTrascrizione, Modulo{"endpoint": "https://altro-stt.example.invalid"})
	if v := impostazione(t, d, ChiaveConferma(FamigliaEstrazione)); v != "https://altro.example.invalid" {
		t.Errorf("conferma dell'estrazione %q", v)
	}
	if v := impostazione(t, d, ChiaveConferma(FamigliaTrascrizione)); v != "https://altro-stt.example.invalid" {
		t.Errorf("conferma della trascrizione %q", v)
	}
	if ok, _ := i.EstrazioneConfigurata(ctx); !ok {
		t.Error("estrazione non configurata dopo il salvataggio")
	}
	if ok, _ := i.TrascrizioneConfigurata(ctx); !ok {
		t.Error("trascrizione non configurata dopo il salvataggio")
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'assist.remote_confirmed'`); n != 0 {
		t.Errorf("%d righe assist.remote_confirmed dal salvataggio", n)
	}
	// Un rifiuto non scrive la conferma.
	if rif := salva(t, i, FamigliaEstrazione, Modulo{"endpoint": "https://terzo.example.invalid", "model": ""}); rif == nil {
		t.Fatal("modello vuoto accettato")
	}
	if v := impostazione(t, d, ChiaveConferma(FamigliaEstrazione)); v != "https://altro.example.invalid" {
		t.Errorf("conferma dopo un rifiuto %q", v)
	}
	// Di nuovo su questa macchina: niente conferma da chiedere, quella vecchia sparisce.
	salvaBene(t, i, FamigliaEstrazione, Modulo{"endpoint": indirizzoLocale})
	if v := impostazione(t, d, ChiaveConferma(FamigliaEstrazione)); v != "(assente)" {
		t.Errorf("conferma rimasta %q", v)
	}
}

// 127.0.0.1, localhost e ::1 non chiedono conferma, http o https, con o senza chiave; il pulsante lì non conferma.
func TestQuestaMacchinaSenzaConferma(t *testing.T) {
	i, d := impostazioniDiProva(t)
	ctx := context.Background()
	for _, indirizzo := range []string{"http://127.0.0.1:8080", "http://localhost:8080", "https://localhost:8443", "http://[::1]:9000"} {
		scriviAMano(t, d, FamigliaEstrazione, indirizzo, chiaveFinta)
		scriviAMano(t, d, FamigliaTrascrizione, indirizzo, chiaveFinta)
		e, tr := false, false
		var err error
		if e, err = i.EstrazioneConfigurata(ctx); err != nil {
			t.Fatal(err)
		}
		if tr, err = i.TrascrizioneConfigurata(ctx); err != nil {
			t.Fatal(err)
		}
		p, err := i.Pagina(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !e || !tr || p.Estrazione.Remoto != RemotoNo || p.Trascrizione.Remoto != RemotoNo || !p.Estrazione.Configurata || !p.Trascrizione.Configurata {
			t.Errorf("%s: %v %v %+v", indirizzo, e, tr, p)
		}
		if err := i.Conferma(ctx, FamigliaEstrazione, indirizzo, chi); !errors.Is(err, ErrNienteDaConfermare) {
			t.Errorf("%s: conferma %v", indirizzo, err)
		}
	}
	if n := conta(t, d, `SELECT count(*) FROM impostazioni WHERE chiave LIKE 'assist.%.remoto_confermato'`); n != 0 {
		t.Errorf("%d conferme scritte", n)
	}
	if err := i.Conferma(ctx, "altro", "https://x.example.invalid", chi); !errors.Is(err, ErrFamiglia) {
		t.Errorf("famiglia sconosciuta: %v", err)
	}
}

// Con l'AI del negozio (il sidecar dell'estrazione) non cambia niente: il remoto non confermato o in chiaro non conta
// (si usa il sidecar) e la pagina non chiede la conferma dell'estrazione; la trascrizione segue le sue regole.
func TestConLocaleNonCambiaNiente(t *testing.T) {
	i, _, remoto, locale := localeERemoto(t, LocalePronta)
	d := i.d
	scriviAMano(t, d, FamigliaEstrazione, "http://modello.example.invalid", chiaveFinta)
	locale.Programma(modellofinto.Buona(`{"d": "anello da lucidare"}`))
	if _, err := i.EstraiDettato(context.Background(), dettatoDiProva, negozioVuoto, chi); err != nil {
		t.Fatalf("estrazione con il sidecar: %v", err)
	}
	if len(locale.Richieste()) != 1 || len(remoto.Richieste()) != 0 {
		t.Errorf("richieste locale %d remoto %d", len(locale.Richieste()), len(remoto.Richieste()))
	}
	if ok, err := i.EstrazioneConfigurata(context.Background()); !ok || err != nil {
		t.Errorf("configurata %v %v", ok, err)
	}
	p, err := i.Pagina(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Estrazione.Remoto != RemotoNo {
		t.Errorf("con il sidecar la pagina chiede la conferma dell'estrazione: %+v", p.Estrazione)
	}
}

// Una chiave di soli spazi non è una chiave: con un indirizzo http remoto la famiglia è da confermare (B), non fermata
// dalla serratura A. Dalla pagina (la lettura toglie già la chiave vuota) e direttamente su statoRemotoDi, che deve
// reggere anche una chiave così passata a mano.
func TestChiaveDiSpaziNonEInChiaro(t *testing.T) {
	i, d := impostazioniDiProva(t)
	scriviAMano(t, d, FamigliaEstrazione, "http://x.invalid", "  ")
	p, err := i.Pagina(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if p.Estrazione.Remoto != RemotoDaConfermare {
		t.Errorf("pagina: %q", p.Estrazione.Remoto)
	}
	st, err := statoRemotoDi(context.Background(), d.Lettura, FamigliaEstrazione, "http://x.invalid", "  ")
	if err != nil || st != RemotoDaConfermare {
		t.Errorf("statoRemotoDi con chiave di spazi: %q %v", st, err)
	}
}

// Confermato dalla pagina, l'indirizzo riscritto a mano con spazi ai bordi e un a capo resta confermato: il confronto
// con la conferma è sulla forma normale, non sui valori grezzi.
func TestConfermaRegeSpaziEACapo(t *testing.T) {
	i, d := impostazioniDiProva(t)
	ctx := context.Background()
	salvaBene(t, i, FamigliaEstrazione, Modulo{"endpoint": "https://x.invalid", "model": "gestrip-prova"})
	if v := impostazione(t, d, ChiaveConferma(FamigliaEstrazione)); v != "https://x.invalid" {
		t.Fatalf("conferma %q", v)
	}
	if _, err := d.Scrittura.Exec(`UPDATE impostazioni SET valore = ? WHERE chiave = ?`, " https://x.invalid\n", chiaveDi(FamigliaEstrazione, campoIndirizzo)); err != nil {
		t.Fatal(err)
	}
	p, err := i.Pagina(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if p.Estrazione.Remoto != RemotoNo || !p.Estrazione.Configurata {
		t.Errorf("pagina %+v", p.Estrazione)
	}
	if ok, err := i.EstrazioneConfigurata(ctx); !ok || err != nil {
		t.Errorf("estrazione usabile: %v %v", ok, err)
	}
}
