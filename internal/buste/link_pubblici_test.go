package buste

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/firmeflask"
)

// I link pubblici della slice 198 (D-189, D-190, D-191, Stefano 14/12/2026), solo Go: il lotto che tiene solo
// l'impronta del codice e si spegne alla chiusura, dopo 90 giorni, con «Spegni il link» e al reinvio; la versione
// dei link dell'artigiano; l'avviso che parte senza link quando il titolare l'ha revocato.

// apreLotto dice se il codice apre la pagina pubblica del lotto; ogni rifiuto deve essere ErrLottoNonDisponibile.
func apreLotto(t *testing.T, b *Buste, codice string) bool {
	t.Helper()
	_, err := b.PaginaLottoPubblica(ctx, codice)
	switch {
	case err == nil:
		return true
	case errors.Is(err, ErrLottoNonDisponibile):
		return false
	}
	t.Fatalf("pagina del lotto: %v", err)
	return false
}

// lottoConCodice invia un lotto con una busta pronta (non ritirata, così la lettura non lo chiude) e un codice noto.
func lottoConCodice(t *testing.T, b *Buste) (lotto, busta int64, codice string) {
	t.Helper()
	busta = prontaPerLotto(t, b, "")
	lotto = lottoDel(t, b, 2, istanteProva)
	nelLotto(t, b, lotto, busta)
	codice = gettoneDelLotto(t, b, lotto)
	x, err := b.InviaLotto(ctx, lotto, basePubblicaProva, chi)
	if err != nil {
		t.Fatal(err)
	}
	if x.Link != basePubblicaProva+"/lotto/"+codice {
		t.Fatalf("link dell'invio: %q", x.Link)
	}
	return lotto, busta, codice
}

// inventario: ORE-14
// D-189: il lotto tiene solo l'impronta SHA-256 del codice (mai il codice, né all'apertura né all'invio); il link
// vale dall'invio per 90 giorni meno un istante, poi è lo stesso rifiuto di un codice che non c'è. Un codice
// vuoto, l'impronta stessa usata come codice o un codice simile non aprono niente.
func TestLinkLottoImprontaENovantaGiorni(t *testing.T) {
	b, d, o := prova(t)
	l, _, codice := lottoConCodice(t, b)
	if v := valore(t, d, `SELECT hash_token FROM lotti_avviso WHERE id = ?`, l); v != db.ImprontaEsadecimale(codice) {
		t.Fatalf("impronta: %v", v)
	}
	if conta(t, d, `SELECT count(*) FROM lotti_avviso WHERE hash_token LIKE '%`+codice+`%'`) != 0 {
		t.Fatal("il codice in chiaro è nel database")
	}
	if !apreLotto(t, b, codice) {
		t.Fatal("appena inviato")
	}
	for nome, g := range map[string]string{"vuoto": "", "impronta": db.ImprontaEsadecimale(codice), "simile": codice + "x"} {
		if apreLotto(t, b, g) {
			t.Errorf("%s: aperto", nome)
		}
	}
	o.Sposta(DurataLinkLotto - time.Microsecond)
	if !apreLotto(t, b, codice) {
		t.Fatal("un istante prima dei 90 giorni")
	}
	lo, err := b.LottoAvviso(ctx, l)
	if err != nil || lo.StatoLink(o.Adesso()) != LinkLottoAcceso {
		t.Fatalf("stato prima: %v %v", lo.StatoLink(o.Adesso()), err)
	}
	o.Sposta(time.Microsecond)
	if apreLotto(t, b, codice) {
		t.Fatal("a 90 giorni esatti vale ancora")
	}
	if lo.StatoLink(o.Adesso()) != LinkLottoScaduto || !lo.Reinviabile() {
		t.Fatalf("stato a 90 giorni: %v %v", lo.StatoLink(o.Adesso()), lo.Reinviabile())
	}
}

// inventario: ORE-14, ORE-15
// D-189: il lotto si spegne quando si chiude. La consegna dell'ultima busta chiude il lotto (chiudiLottoCompleto): da
// lì il link è il rifiuto di un codice che non c'è, e il lotto non si reinvia né si spegne. La chiusura alla visita è
// TestLinkLottoChiusoAllaVisita.
func TestLinkLottoSpentoAllaChiusura(t *testing.T) {
	b, _, _ := prova(t)
	l, busta, codice := lottoConCodice(t, b)
	if _, err := b.CambiaStato(ctx, busta, "consegnata", chi); err != nil {
		t.Fatal(err)
	}
	lo, err := b.LottoAvviso(ctx, l)
	if err != nil || lo.Chiuso == nil {
		t.Fatalf("la consegna non ha chiuso il lotto: %+v %v", lo, err)
	}
	if apreLotto(t, b, codice) {
		t.Fatal("lotto chiuso dalla consegna ancora aperto")
	}
	if lo.StatoLink(b.o.Adesso()) != LinkLottoCompletato || lo.Reinviabile() || lo.Spegnibile() {
		t.Fatalf("dopo la chiusura: %+v", lo)
	}
}

// inventario: ORE-14, ORE-15, ORE-16
// D-189, la visita che chiude: un lotto completo rimasto aperto (chiuso_il NULL, tutte le buste consegnate, come un
// lotto importato) si chiude alla visita, che vede ancora «Lotto completato» ma senza miniature (le foto darebbero il
// rifiuto subito dopo); la visita dopo e le foto sono il rifiuto di un codice che non c'è.
func TestLinkLottoChiusoAllaVisita(t *testing.T) {
	b, d, _ := provaConFoto(t)
	busta := prontaDiOreficeria(t, b)
	foto := fotoDelLotto(t, b, busta, "busta.png")
	l := lottoInviatoCon(t, b, "gettone-alla-visita", busta)
	esegui(t, d, `UPDATE buste SET stato = 'consegnata', data_consegna = '2026-12-01' WHERE id = ?`, busta)
	esegui(t, d, `UPDATE lotti_avviso SET chiuso_il = NULL WHERE id = ?`, l)
	if m, err := b.LeggiFotoLotto(ctx, "gettone-alla-visita", itoa(busta), itoa(foto.ID), VarianteIntera, chi); err != nil || m == nil {
		t.Fatalf("foto prima della visita: %v %v", m, err)
	}
	p, err := b.PaginaLottoPubblica(ctx, "gettone-alla-visita")
	if err != nil || !p.Completato || len(p.Buste) != 1 || p.Buste[0].FotoID != nil {
		t.Fatalf("la visita che chiude: %+v %v", p, err)
	}
	if conta(t, d, `SELECT count(*) FROM lotti_avviso WHERE id = `+itoa(l)+` AND chiuso_il IS NOT NULL`) != 1 {
		t.Fatal("la visita non ha chiuso il lotto")
	}
	if _, err := b.PaginaLottoPubblica(ctx, "gettone-alla-visita"); !errors.Is(err, ErrLottoNonDisponibile) {
		t.Fatalf("la visita dopo: %v", err)
	}
	if m, err := b.LeggiFotoLotto(ctx, "gettone-alla-visita", itoa(busta), itoa(foto.ID), VarianteIntera, chi); err != nil || m != nil {
		t.Fatalf("foto dopo la chiusura: %v %v", m, err)
	}
}

// inventario: ORE-14
// D-189: «Spegni il link» spegne subito e per sempre il link (rifiuto come un codice che non c'è), scrive
// ready_lot.link_disabled con chi l'ha fatto, e il lotto non si reinvia più. Un lotto già spento, aperto, chiuso o
// che non c'è è ErrLottoNonDisponibile, senza scrivere.
func TestSpegniLinkLotto(t *testing.T) {
	b, d, _ := prova(t)
	l, _, codice := lottoConCodice(t, b)
	if err := b.SpegniLinkLotto(ctx, l, chi); err != nil {
		t.Fatal(err)
	}
	if apreLotto(t, b, codice) {
		t.Fatal("spento ma aperto")
	}
	if a := righeAudit(t, b, "ready_lot.link_disabled"); len(a) != 1 || a[0] != itoa(l)+"|{}" {
		t.Fatalf("audit: %v", a)
	}
	if v := valore(t, d, `SELECT attore FROM eventi_audit WHERE azione = 'ready_lot.link_disabled'`); v != chi.Attore {
		t.Fatalf("attore: %v", v)
	}
	lo, err := b.LottoAvviso(ctx, l)
	if err != nil || lo.LinkSpento == nil || lo.StatoLink(b.o.Adesso()) != LinkLottoSpento || lo.Reinviabile() || lo.Spegnibile() {
		t.Fatalf("lotto spento: %+v %v", lo, err)
	}
	if _, err := b.PreparaReinvio(ctx, l, basePubblicaProva); !errors.Is(err, ErrLottoNonDisponibile) {
		t.Fatalf("reinvio di un lotto spento: %v", err)
	}
	if _, err := b.RegistraReinvio(ctx, l, reinvioProva("Testo"), false, chi); !errors.Is(err, ErrLottoNonDisponibile) {
		t.Fatalf("registrazione di un lotto spento: %v", err)
	}
	aperto := lottoDel(t, b, 2, istanteProva)
	prima := scattaInvio(t, b)
	for _, id := range []int64{l, aperto, 0, 9999} {
		if err := b.SpegniLinkLotto(ctx, id, chi); !errors.Is(err, ErrLottoNonDisponibile) {
			t.Errorf("spegni %d: %v", id, err)
		}
	}
	nienteScritto(t, "rifiuti", prima, scattaInvio(t, b))
}

// inventario: ORE-13, ORE-14
// D-189: il reinvio manda un link con un codice nuovo. Prepararlo non cambia niente (il codice di prima vale
// ancora); registrarlo spegne il codice di prima e accende il nuovo, che vale 90 giorni dal reinvio. Anche un link
// già scaduto si reinvia.
func TestReinvioCambiaIlCodice(t *testing.T) {
	b, d, o := prova(t)
	l, _, vecchio := lottoConCodice(t, b)
	o.Sposta(DurataLinkLotto + time.Hour)
	if apreLotto(t, b, vecchio) {
		t.Fatal("scaduto ma aperto")
	}
	nuovo := "codice-nuovo-del-reinvio"
	b.codiceLottoProva = func() string { return nuovo }
	x, err := b.PreparaReinvio(ctx, l, basePubblicaProva)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(x.Messaggio, basePubblicaProva+"/lotto/"+nuovo) || strings.Contains(x.Messaggio, vecchio) {
		t.Fatalf("testo del reinvio: %q", x.Messaggio)
	}
	if apreLotto(t, b, nuovo) {
		t.Fatal("il codice preparato vale prima della registrazione")
	}
	if _, err := b.RegistraReinvio(ctx, l, x, false, chi); err != nil {
		t.Fatal(err)
	}
	if apreLotto(t, b, vecchio) || !apreLotto(t, b, nuovo) {
		t.Fatal("dopo il reinvio: vale il vecchio o non vale il nuovo")
	}
	// Il testo registrato (la lista «📨 Invii registrati») ha il link mascherato: il codice in chiaro solo nel wa.me.
	if conta(t, d, `SELECT count(*) FROM messaggi_in_uscita WHERE busta_id IS NULL AND testo LIKE '%/lotto/…%'`) != 1 ||
		conta(t, d, `SELECT count(*) FROM messaggi_in_uscita WHERE testo LIKE '%`+nuovo+`%' OR testo LIKE '%`+vecchio+`%'`) != 0 {
		t.Fatal("la riga del reinvio porta il codice in chiaro")
	}
	o.Sposta(DurataLinkLotto - time.Microsecond)
	if !apreLotto(t, b, nuovo) {
		t.Fatal("il codice nuovo vale 90 giorni dal reinvio")
	}
	o.Sposta(time.Microsecond)
	if apreLotto(t, b, nuovo) {
		t.Fatal("il codice nuovo a 90 giorni dal reinvio")
	}
	// Un secondo reinvio spegne anche il primo.
	o.Sposta(-DurataLinkLotto)
	b.codiceLottoProva = func() string { return "codice-del-secondo-reinvio" }
	y, err := b.PreparaReinvio(ctx, l, basePubblicaProva)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.RegistraReinvio(ctx, l, y, true, chi); err != nil {
		t.Fatal(err)
	}
	if apreLotto(t, b, nuovo) || !apreLotto(t, b, "codice-del-secondo-reinvio") {
		t.Fatal("secondo reinvio")
	}
}

// inventario: ORE-13, ORE-14
// D-189, il secondo tocco su un reinvio: ReinvioInVigore è vero solo quando il codice del messaggio è quello del lotto
// (registrato, non sostituito da un altro reinvio) e il link non è spento dal titolare; un messaggio senza codice no.
func TestReinvioInVigore(t *testing.T) {
	b, _, _ := prova(t)
	l, _, _ := lottoConCodice(t, b)
	vale := func(x ReinvioLotto) bool {
		t.Helper()
		v, err := b.ReinvioInVigore(ctx, l, x)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	prepara := func(codice string) ReinvioLotto {
		t.Helper()
		b.codiceLottoProva = func() string { return codice }
		x, err := b.PreparaReinvio(ctx, l, basePubblicaProva)
		if err != nil {
			t.Fatal(err)
		}
		return x
	}
	x := prepara("codice-primo-reinvio")
	if vale(x) {
		t.Fatal("preparato ma non registrato")
	}
	if _, err := b.RegistraReinvio(ctx, l, x, false, chi); err != nil {
		t.Fatal(err)
	}
	if !vale(x) || vale(ReinvioLotto{Messaggio: x.Messaggio}) {
		t.Fatal("dopo la registrazione")
	}
	y := prepara("codice-secondo-reinvio")
	if _, err := b.RegistraReinvio(ctx, l, y, false, chi); err != nil {
		t.Fatal(err)
	}
	if vale(x) || !vale(y) {
		t.Fatal("dopo il secondo reinvio")
	}
	if err := b.SpegniLinkLotto(ctx, l, chi); err != nil {
		t.Fatal(err)
	}
	if vale(y) {
		t.Fatal("il messaggio vale dopo «Spegni il link»")
	}
}

// inventario: ART-23
// D-190: la versione sta dentro la firma del «g2.»: un «g1.» firmato prima della revoca, riscritto come «g2.1.» con la
// stessa firma, non apre la pagina della versione 1; e un «g1.» valido riscritto come «g2.0.» non apre niente nemmeno
// a versione 0 (un «g2.» con la versione 0 non c'è).
func TestVersioneArtigianoNellaFirma(t *testing.T) {
	b, d, _ := prova(t)
	conLink(b)
	c := crea(t, b, modulo())
	esegui(t, d, `UPDATE buste SET artigiano_id = 1 WHERE id = ?`, c.ID)
	g1 := b.GettoneArtigiano(c.ID)
	if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), g1, pubblicoChi); err != nil {
		t.Fatalf("g1 a versione 0: %v", err)
	}
	if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), strings.Replace(g1, "g1.", "g2.0.", 1), pubblicoChi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("g2.0 con la firma del g1: %v", err)
	}
	if err := b.RevocaLinkArtigiano(ctx, c.ID, chi); err != nil {
		t.Fatal(err)
	}
	if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), strings.Replace(g1, "g1.", "g2.1.", 1), pubblicoChi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("g1 di prima riscritto come g2.1: %v", err)
	}
	if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), b.GettoneArtigianoVersione(c.ID, 1), pubblicoChi); err != nil {
		t.Fatalf("g2.1 vero: %v", err)
	}
}

// inventario: ART-23
// D-190: con la versione 0 il link dell'artigiano è il «g1.» di prima (i link già mandati valgono); «Revoca il
// link» alza la versione con repair.artisan_link_revoked e da lì valgono solo i «g2.<versione>.» della versione di
// adesso: il g1, il Phoenix.Token dello standalone (D-87) e il vecchio link del Flask no. Un «g2» con un'altra
// versione, con la versione 0 o con la versione toccata non apre niente. Una busta che non c'è è ErrBustaNonTrovata.
func TestRevocaLinkArtigiano(t *testing.T) {
	b, d, o := prova(t)
	conLink(b)
	b.ConIndirizzoPubblico("https://negozio.example")
	s := firmeflask.Nuovo(segretoProva)
	b.ConSegretoFlask(s)
	c := crea(t, b, modulo())
	esegui(t, d, `UPDATE buste SET artigiano_id = 1 WHERE id = ?`, c.ID)
	if v := valore(t, d, `SELECT versione_link_artigiano FROM buste WHERE id = ?`, c.ID); v != int64(0) {
		// Il primo artigiano non spegne niente: prima non c'era un link.
		t.Fatalf("versione dopo l'assegnazione: %v", v)
	}
	link, err := b.LinkArtigiano(ctx, c.ID)
	if err != nil || !strings.Contains(link, "?t=g1.") {
		t.Fatalf("link della versione 0: %q %v", link, err)
	}
	g1 := tokDi(link)
	phoenix := standaloneProva.FirmaIntero(SaleArtigiano, c.ID, o.Adesso())
	scritto := valore(t, d, `SELECT numero FROM buste WHERE id = ?`, c.ID).(string)
	flask := s.FirmaArtigiano(scritto, o.Adesso().Unix())
	for nome, g := range map[string]string{"g1": g1, "phoenix": phoenix} {
		if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), g, pubblicoChi); err != nil {
			t.Fatalf("%s prima della revoca: %v", nome, err)
		}
	}
	if _, err := b.PaginaArtigianoStorica(ctx, scritto, flask, pubblicoChi); err != nil {
		t.Fatalf("flask prima della revoca: %v", err)
	}
	if err := b.RevocaLinkArtigiano(ctx, c.ID, chi); err != nil {
		t.Fatal(err)
	}
	if a := ultimoAudit(t, d, "repair.artisan_link_revoked"); a != "repair.artisan_link_revoked|repair|"+itoa(c.ID)+`|ok|{"version":1}` {
		t.Fatalf("audit: %q", a)
	}
	for nome, g := range map[string]string{"g1": g1, "phoenix": phoenix} {
		if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), g, pubblicoChi); !errors.Is(err, ErrBustaNonTrovata) {
			t.Errorf("%s dopo la revoca: %v", nome, err)
		}
	}
	if _, err := b.PaginaArtigianoStorica(ctx, scritto, flask, pubblicoChi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("flask dopo la revoca: %v", err)
	}
	link, err = b.LinkArtigiano(ctx, c.ID)
	if err != nil || !strings.Contains(link, "?t=g2.1.") {
		t.Fatalf("link dopo la revoca: %q %v", link, err)
	}
	g2 := tokDi(link)
	if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), g2, pubblicoChi); err != nil {
		t.Fatalf("link nuovo: %v", err)
	}
	testo, err := b.RisolviLinkArtigiano(ctx, c.ID, "Vedi {link}")
	if err != nil || testo != "Vedi "+link {
		t.Fatalf("sollecito: %q %v", testo, err)
	}
	for nome, g := range map[string]string{
		"altra versione":    b.GettoneArtigianoVersione(c.ID, 2),
		"versione 0 in g2":  strings.Replace(g2, "g2.1.", "g2.0.", 1),
		"versione toccata":  strings.Replace(g2, "g2.1.", "g2.2.", 1),
		"versione con zero": strings.Replace(g2, "g2.1.", "g2.01.", 1),
		"g1 con la firma":   strings.Replace(g2, "g2.1.", "g1.", 1),
	} {
		if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), g, pubblicoChi); !errors.Is(err, ErrBustaNonTrovata) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if err := b.RevocaLinkArtigiano(ctx, 9999, chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("busta che non c'è: %v", err)
	}
	esegui(t, d, `UPDATE buste SET cancellata_il = ? WHERE id = ?`, istanteProva, c.ID)
	if err := b.RevocaLinkArtigiano(ctx, c.ID, chi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("busta nel cestino: %v", err)
	}
}

// inventario: ART-23
// D-190: la versione dei link dell'artigiano sale da sola (trigger buste_link_artigiano_spento, chiunque scriva)
// quando la busta rientra dall'artigiano e quando passa da un artigiano a un altro o a nessuno; non sale per il primo
// artigiano, per una scrittura che lascia artigiano e rientro come sono, né quando il rientro si toglie.
func TestVersioneLinkArtigianoAlRientroEAlCambio(t *testing.T) {
	b, d, _ := prova(t)
	conLink(b)
	esegui(t, d, `INSERT INTO artigiani (id, nome) VALUES (2, 'Altro Artigiano')`)
	c := crea(t, b, modulo())
	versione := func() int64 {
		t.Helper()
		return valore(t, d, `SELECT versione_link_artigiano FROM buste WHERE id = ?`, c.ID).(int64)
	}
	esegui(t, d, `UPDATE buste SET artigiano_id = 1 WHERE id = ?`, c.ID)
	g := b.GettoneArtigiano(c.ID)
	passi := []struct {
		nome, colonne string
		dopo          int64
	}{
		{"stesso artigiano", "artigiano_id = 1, descrizione = 'altra'", 0},
		{"rientro", "rientrata_artigiano_il = '2026-11-01T09:00:00.000000Z'", 1},
		{"stesso rientro", "rientrata_artigiano_il = '2026-11-01T09:00:00.000000Z'", 1},
		{"rientro tolto", "rientrata_artigiano_il = NULL", 1},
		{"altro artigiano", "artigiano_id = 2", 2},
		{"nessun artigiano", "artigiano_id = NULL", 3},
		{"di nuovo un artigiano", "artigiano_id = 1", 3},
	}
	for _, p := range passi {
		esegui(t, d, `UPDATE buste SET `+p.colonne+` WHERE id = ?`, c.ID)
		if v := versione(); v != p.dopo {
			t.Fatalf("%s: versione %d, attesa %d", p.nome, v, p.dopo)
		}
	}
	if _, err := b.PaginaArtigiano(ctx, itoa(c.ID), g, pubblicoChi); !errors.Is(err, ErrBustaNonTrovata) {
		t.Fatalf("il link di prima del rientro vale ancora: %v", err)
	}
}

// inventario: CLI-32, CLI-22
// D-191: dopo «Revoca link» del titolare un avviso (di chiunque) parte senza link: i segnaposto tolti, nessun token
// nuovo, nessun repair.public_link_issued, la revoca resta, e l'esito lo dice (LinkRevocato). Lo stesso per
// l'avviso di ritiro dal pannello del QR. Il link rinasce solo con «Genera nuovo link» (NuovoLink); un link solo
// scaduto si rinnova come prima (TestLinkDelMessaggio).
func TestAvvisoDopoLaRevoca(t *testing.T) {
	b, _, _ := prova(t)
	id := bustaAvviso(t, b, false, "")
	if _, err := b.RevocaLink(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	emessi := quanteAzioni(t, b, "repair.public_link_issued")
	z := apriAvviso(t, b, id, ScopoControparte)
	inv, err := b.InviaAvviso(ctx, id, disegnata(z), "Qui {link} e {telegram_optin} fine", baseProva, chi)
	if err != nil {
		t.Fatal(err)
	}
	if !inv.LinkRevocato || inv.URL != IndirizzoWaMe("+393331112222", "Qui  e  fine") {
		t.Fatalf("esito: %+v", inv)
	}
	if tokenSalvato(t, b, id) != nil || colonnaBusta(t, b, id, "token_pubblico_revocato_il") == nil ||
		quanteAzioni(t, b, "repair.public_link_issued") != emessi {
		t.Fatal("l'avviso ha fatto rinascere il link")
	}
	// Un testo senza link non dice niente della revoca.
	z = apriAvviso(t, b, id, ScopoControparte)
	if inv, err := b.InviaAvviso(ctx, id, disegnata(z), "Nessun link", baseProva, chi); err != nil || inv.LinkRevocato {
		t.Fatalf("senza link: %+v %v", inv, err)
	}
	// L'avviso di ritiro dal pannello del QR.
	pronta := bustaAvviso(t, b, false, "")
	if _, err := b.RevocaLink(ctx, pronta, chi); err != nil {
		t.Fatal(err)
	}
	if _, err := b.CambiaStato(ctx, pronta, "pronta", chi); err != nil {
		t.Fatal(err)
	}
	r, err := b.AnnunciaRitiro(ctx, pronta, baseProva, chi)
	if err != nil || !r.LinkRevocato || strings.Contains(r.URL, "%2Fr%2F") || tokenSalvato(t, b, pronta) != nil {
		t.Fatalf("avviso di ritiro: %+v %v", r, err)
	}
	// «Genera nuovo link» del titolare: da lì l'avviso porta il link.
	if _, err := b.NuovoLink(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	z = apriAvviso(t, b, id, ScopoControparte)
	inv, err = b.InviaAvviso(ctx, id, disegnata(z), "Qui {link}", baseProva, chi)
	token, _ := tokenSalvato(t, b, id).(string)
	if err != nil || inv.LinkRevocato || token == "" || inv.URL != IndirizzoWaMe("+393331112222", "Qui "+baseProva+"/r/"+token) {
		t.Fatalf("dopo il nuovo link: %+v %v", inv, err)
	}
}

// inventario: CLI-32, RIP-S-24
// D-191 vale solo per la revoca del titolare (token_pubblico_revocato_dal_titolare = 1): il link revocato dal cambio di
// controparte rinasce al prossimo avviso come prima, con un link nuovo che apre la pagina, e la scheda non dice «dal
// titolare». La revoca del titolare scrive 1, «Genera nuovo link» e la rinascita tornano a 0.
func TestAvvisoDopoIlCambioDiControparte(t *testing.T) {
	b, _, _ := prova(t)
	id := bustaAvviso(t, b, false, "")
	if _, err := b.Modifica(ctx, id, Modifica{OreficeriaID: p("2")}, nil, chi); err != nil {
		t.Fatal(err)
	}
	if v := colonnaBusta(t, b, id, "token_pubblico_revocato_dal_titolare"); v != int64(0) {
		t.Fatalf("dopo il cambio: %v", v)
	}
	if l := scheda(t, b, id).Link; l.Stato != LinkRevocato || l.DalTitolare {
		t.Fatalf("scheda dopo il cambio: %+v", l)
	}
	z := apriAvviso(t, b, id, ScopoControparte)
	inv, err := b.InviaAvviso(ctx, id, disegnata(z), "Qui {link}", baseProva, chi)
	token, _ := tokenSalvato(t, b, id).(string)
	if err != nil || inv.LinkRevocato || token == "" || !strings.Contains(inv.URL, url.QueryEscape(baseProva+"/r/"+token)) {
		t.Fatalf("avviso dopo il cambio: %+v %v %q", inv, err, token)
	}
	if _, err := b.bustaDelToken(ctx, token); err != nil {
		t.Fatalf("il link nuovo non apre la pagina: %v", err)
	}
	// La revoca del titolare scrive 1; «Genera nuovo link» torna a 0.
	if _, err := b.RevocaLink(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	if v := colonnaBusta(t, b, id, "token_pubblico_revocato_dal_titolare"); v != int64(1) {
		t.Fatalf("dopo la revoca: %v", v)
	}
	if l := scheda(t, b, id).Link; l.Stato != LinkRevocato || !l.DalTitolare {
		t.Fatalf("scheda dopo la revoca: %+v", l)
	}
	if _, err := b.NuovoLink(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	if v := colonnaBusta(t, b, id, "token_pubblico_revocato_dal_titolare"); v != int64(0) {
		t.Fatalf("dopo il nuovo link: %v", v)
	}
}

// inventario: ORE-10, ORE-14
// D-189 (giro di correzioni): gli avvisi delle buste registrati all'invio del lotto hanno il link del lotto
// mascherato («/lotto/…»): il codice non resta nel database né nella lista degli invii della scheda.
func TestInvioLottoMascheraIlCodice(t *testing.T) {
	b, d, _ := prova(t)
	_, _, codice := lottoConCodice(t, b)
	if n := conta(t, d, `SELECT count(*) FROM messaggi_in_uscita WHERE testo LIKE '%`+codice+`%'`); n != 0 {
		t.Fatalf("righe con il codice in chiaro: %d", n)
	}
	if n := conta(t, d, `SELECT count(*) FROM messaggi_in_uscita WHERE testo LIKE '%/lotto/…%'`); n == 0 {
		t.Fatal("nessuna riga con il link mascherato")
	}
}
