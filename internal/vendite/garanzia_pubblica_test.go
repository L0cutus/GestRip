package vendite

import (
	"encoding/hex"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
)

// La pagina pubblica della garanzia /w/<token> (slice 161, VEN-21, VEN-23, VEN-27; D-160), come
// OnlineSales.get_public_revision/2, public_revision/1, public_projection/3 e warranty_status/2 dello standalone a
// go-baseline e public_sale_controller_test.exs. Tutti i dati e i token sono inventati.

// pubblico è il contesto di una lettura pubblica (actor "public" con l'indirizzo, come PublicSaleController).
func pubblico(ip string) audit.Contesto { return audit.Contesto{Attore: "public", IP: ip} }

// righeGaranzia sono le righe sale.public_viewed e sale.public_access_denied come «azione risorsa id esito dati attore ip
// ua», nell'ordine.
func righeGaranzia(t *testing.T, p provaFoto) []string {
	t.Helper()
	righe, err := p.d.Lettura.Query(`SELECT azione, risorsa, id_risorsa, esito, dati, attore, coalesce(ip, '-'),
		coalesce(user_agent, '-') FROM eventi_audit WHERE azione IN ('sale.public_viewed', 'sale.public_access_denied') ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var a [8]string
		if err := righe.Scan(&a[0], &a[1], &a[2], &a[3], &a[4], &a[5], &a[6], &a[7]); err != nil {
			t.Fatal(err)
		}
		v = append(v, strings.Join(a[:], " "))
	}
	return v
}

func vista(rev int64, n int, ip string) string {
	return "sale.public_viewed sale_revision " + sid(rev) + ` ok {"revision":` + sid(int64(n)) + `} public ` + ip + " -"
}

func negata(ip string) string {
	return "sale.public_access_denied sale_revision unknown denied {} public " + ip + " -"
}

// inventario: VEN-21
// La pagina di una vendita corretta, con il token di ogni revisione: la proiezione pubblica della revisione del token
// (codice del documento, numero di revisione, data, oggetto, riferimento, acquirente, mesi e periodo della garanzia, i
// dati del negozio fotografati nella revisione, condizioni), lo stato attuale della vendita e Sostituita solo sulla
// revisione 1 (la corrente è la sigillata più alta). Una riga sale.public_viewed sulla sale_revision con il numero della
// revisione, l'attore «public» e l'indirizzo, senza token né impronta.
func TestPaginaGaranzia(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, map[string]any{"email_vendite": "vendite@example.test"})
	crea(t, p.v, minimo("item_description", "Bozza inventata")) // la vendita non ha lo stesso id delle sue revisioni
	// Un'altra vendita emessa prima: gli id delle revisioni non sono i loro numeri, e la riga deve avere il numero.
	emetti(t, p.v, crea(t, p.v, minimo("item_description", "Altra vendita inventata")))
	id, e1, e2 := corretta(t, p)
	if e1.Revisione == 1 || e2.Revisione == 2 {
		t.Fatalf("id delle revisioni uguali ai numeri: %d %d", e1.Revisione, e2.Revisione)
	}
	eseguiSQL(t, p.d, `UPDATE vendite SET numero_serie = 'SN-VENDITA' WHERE id = ?`, id) // la vendita non conta: conta la revisione
	for _, c := range []struct {
		e           Emissione
		n           int64
		descrizione string
		sostituita  bool
	}{{e2, 2, "Anello corretto", false}, {e1, 1, "Anello inventato", true}} {
		g, err := p.v.PaginaGaranzia(ctx, c.e.Token, pubblico("203.0.113.7"))
		if err != nil {
			t.Fatalf("revisione %d: %v", c.n, err)
		}
		atteso := PaginaGaranzia{Codice: "V-2026-0002", NumeroRevisione: c.n, Sostituita: c.sostituita, DataVendita: "2026-09-05",
			Descrizione: c.descrizione, AcquirenteNome: "Acquirente Prova", MesiGaranzia: 24, GaranziaDal: "2026-09-05",
			GaranziaAl: "2028-09-05", StatoGaranzia: GaranziaValida, StatoVendita: StatoEmessa, VenditoreNome: "Negozio Prova",
			VenditoreRagioneSociale: ptr("Negozio Prova S.r.l."), VenditoreIndirizzo: ptr("Via Inventata 1"), VenditoreCAP: ptr("00000"),
			VenditoreCitta: ptr("Paese di Prova"), VenditoreProvincia: ptr("PR"), VenditoreEmail: ptr("negozio@example.test"),
			VenditoreEmailVendite: ptr("vendite@example.test"), VenditoreTelefono: ptr("000 000"), VenditorePartitaIVA: ptr("00000000000"),
			Condizioni: "Condizioni di garanzia inventate.", CorrenteAperta: true, PosizioniFoto: []int64{1}}
		if !reflect.DeepEqual(g, atteso) {
			t.Errorf("revisione %d:\n%+v\natteso\n%+v", c.n, g, atteso)
		}
		if g.EmailVenditore() != "vendite@example.test" {
			t.Errorf("revisione %d: email %q", c.n, g.EmailVenditore())
		}
	}
	if got, want := righeGaranzia(t, p), []string{vista(e2.Revisione, 2, "203.0.113.7"), vista(e1.Revisione, 1, "203.0.113.7")}; !slices.Equal(got, want) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, want)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token)
}

// inventario: VEN-21
// La proiezione pubblica ha solo i campi che la pagina può stampare (public_projection/3, «the buyer's page is given only
// the fields it may print»): nessun campo dell'indirizzo, dell'email, del telefono o del codice fiscale dell'acquirente,
// del prezzo, delle note interne, del canale, del token o della sua impronta. Un campo nuovo va aggiunto qui apposta.
func TestPaginaGaranziaSoloCampiPubblici(t *testing.T) {
	var nomi []string
	tipo := reflect.TypeFor[PaginaGaranzia]()
	for i := range tipo.NumField() {
		nomi = append(nomi, tipo.Field(i).Name)
	}
	slices.Sort(nomi)
	attesi := []string{"AcquirenteNome", "Codice", "Condizioni", "CorrenteAperta", "DataChiusura", "DataVendita", "Descrizione", "FotoFlask", "GaranziaAl",
		"GaranziaDal", "MesiGaranzia", "NumeroRevisione", "NumeroSerie", "PosizioniFoto", "ScadenzaFotoFlask", "StatoGaranzia", "StatoVendita", "Sostituita",
		"VenditoreCAP", "VenditoreCitta", "VenditoreEmail", "VenditoreEmailVendite", "VenditoreIndirizzo", "VenditoreNome",
		"VenditorePartitaIVA", "VenditoreProvincia", "VenditoreRagioneSociale", "VenditoreTelefono"}
	slices.Sort(attesi)
	if !slices.Equal(nomi, attesi) {
		t.Errorf("campi della proiezione pubblica:\n%q\nattesi\n%q", nomi, attesi)
	}
	for _, n := range nomi {
		for _, vietato := range []string{"Prezzo", "Note", "Canale", "Token", "Impronta", "AcquirenteIndirizzo", "AcquirenteEmail",
			"AcquirenteTelefono", "AcquirenteCF", "AcquirenteCAP", "AcquirenteCitta", "AcquirenteProvincia"} {
			if strings.Contains(n, vietato) {
				t.Errorf("campo privato nella proiezione: %s", n)
			}
		}
	}
}

// inventario: VEN-21, VEN-27
// Ogni rifiuto è ErrGaranziaNonDisponibile con una riga sale.public_access_denied sulla risorsa «unknown», nessun dato e
// l'indirizzo, e il token mai nell'errore né nell'audit: token di forma sbagliata (vuoto, 42 o 44 caratteri, caratteri
// fuori da base64url, il riempimento «=»: scelta tecnica 9, rifiutato senza cercarlo), un token che non c'è, la revisione
// non sigillata, revocata, scaduta (alla scadenza esatta; un microsecondo prima vale), la vendita nel cestino (nello stesso
// SQL, D-138). Ripristinata dal cestino, la pagina torna.
func TestPaginaGaranziaRifiuti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	senzaSigillo := crea(t, p.v, minimo("sale_on", "2026-09-07"))
	eseguiSQL(t, p.d, `UPDATE vendite SET stato = 'issued', anno_documento = 2026, numero_documento = 9, emessa_il = ? WHERE id = ?`, istanteProva, senzaSigillo)
	tokenNS := strings.Repeat("N", LunghezzaToken)
	eseguiSQL(t, p.d, `INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita,
		canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il) VALUES (?, 1, 2026, 9, '2026-09-07', 'eBay', 'X', 24,
		'2026-09-07', '2028-09-07', 'A', 'N', 'C', ?, '2030-09-07T23:59:59.999999Z', ?, ?)`, senzaSigillo, ImprontaToken(tokenNS),
		istanteProva, istanteProva)
	if err := p.v.Revoca(ctx, id, e1.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	casi := []struct {
		nome             string
		token            string
		prepara, rimetti func()
	}{
		{"token vuoto", "", nil, nil},
		{"token corto", e2.Token[:42], nil, nil},
		{"token lungo", e2.Token + "A", nil, nil},
		{"token con +", "+" + e2.Token[1:], nil, nil},
		{"token con /", e2.Token[:42] + "/", nil, nil},
		{"token con .", e2.Token[:42] + ".", nil, nil},
		{"token con riempimento", e2.Token[:42] + "=", nil, nil},
		{"token con spazio", " " + e2.Token[1:], nil, nil},
		{"token con accento", e2.Token[:41] + "è", nil, nil},
		{"token che non c'è", strings.Repeat("A", 43), nil, nil},
		{"non sigillata", tokenNS, nil, nil},
		{"revocata", e1.Token, nil, nil},
		{"nel cestino", e2.Token,
			func() { eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id) },
			func() { eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id) }},
		{"scaduta", e2.Token,
			func() { p.o.Imposta(time.Date(2030, 9, 5, 23, 59, 59, 999999000, time.UTC)) },
			func() { p.o.Imposta(time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)) }},
	}
	var attese []string
	for _, c := range casi {
		if c.prepara != nil {
			c.prepara()
		}
		g, err := p.v.PaginaGaranzia(ctx, c.token, pubblico("198.51.100.4"))
		if !errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
			t.Errorf("%s: %v %+v", c.nome, err, g)
		}
		for _, tk := range []string{e1.Token, e2.Token, tokenNS} {
			if err != nil && strings.Contains(err.Error(), tk) {
				t.Errorf("%s: il token nell'errore", c.nome)
			}
		}
		attese = append(attese, negata("198.51.100.4"))
		if c.rimetti != nil {
			c.rimetti()
		}
	}
	// Un microsecondo prima della scadenza vale ancora; dopo il ripristino dal cestino la pagina torna.
	p.o.Imposta(time.Date(2030, 9, 5, 23, 59, 59, 999998000, time.UTC))
	if _, err := p.v.PaginaGaranzia(ctx, e2.Token, pubblico("198.51.100.4")); err != nil {
		t.Errorf("prima della scadenza: %v", err)
	}
	attese = append(attese, vista(e2.Revisione, 2, "198.51.100.4"))
	if got := righeGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token, tokenNS)
}

// inventario: VEN-23
// Lo stato della garanzia (warranty_status/2): vendita emessa con la fine della garanzia oggi o dopo (giorno di Roma) →
// valida; il giorno dopo la fine → terminata (alle 00:30 di Roma del giorno dopo, quando in UTC è ancora il giorno della
// fine); chiusa (reso, rimborso, annullamento) → non attiva con lo stato della vendita, anche dalla revisione vecchia; la
// riapertura la rimette valida senza revisioni nuove. Lo stato è quello di adesso della vendita, non della revisione.
func TestStatoGaranzia(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p) // fine garanzia 2028-09-05
	leggi := func(e Emissione) PaginaGaranzia {
		t.Helper()
		g, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("192.0.2.1"))
		if err != nil {
			t.Fatal(err)
		}
		return g
	}
	for _, c := range []struct {
		quando time.Time
		stato  string
	}{
		{time.Date(2028, 9, 5, 21, 59, 59, 0, time.UTC), GaranziaValida},   // 23:59:59 del 5 a Roma
		{time.Date(2028, 9, 5, 22, 30, 0, 0, time.UTC), GaranziaTerminata}, // 00:30 del 6 a Roma
		{time.Date(2030, 9, 5, 12, 0, 0, 0, time.UTC), GaranziaTerminata},  // l'ultimo giorno del link
		{time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), GaranziaValida},    // oggi
	} {
		p.o.Imposta(c.quando)
		if g := leggi(e2); g.StatoGaranzia != c.stato || g.StatoVendita != StatoEmessa || g.DataChiusura != nil {
			t.Errorf("%s: %+v", c.quando, g)
		}
	}
	for _, stato := range []string{StatoReso, StatoRimborsata, StatoAnnullata} {
		if err := p.v.Chiudi(ctx, id, stato, ptr("2026-11-20"), ptr("Motivo inventato"), chi); err != nil {
			t.Fatal(err)
		}
		for _, e := range []Emissione{e1, e2} {
			if g := leggi(e); g.StatoGaranzia != GaranziaNonAttiva || g.StatoVendita != stato || valoreDi(g.DataChiusura) != "2026-11-20" {
				t.Errorf("%s: %+v", stato, g)
			}
		}
		if err := p.v.Riapri(ctx, id, ptr("Riapertura inventata"), chi); err != nil {
			t.Fatal(err)
		}
		if g := leggi(e1); g.StatoGaranzia != GaranziaValida || g.StatoVendita != StatoEmessa || g.DataChiusura != nil {
			t.Errorf("riaperta dopo %s: %+v", stato, g)
		}
	}
}

// inventario: VEN-23
// warranty_status/2 e le parole della striscia rossa (status_word/1) per ogni stato, anche quelli che una revisione non
// dovrebbe avere: una bozza e uno sconosciuto non sono una garanzia attiva.
func TestStatoGaranziaDi(t *testing.T) {
	for _, c := range []struct {
		stato, fine, oggi, atteso string
	}{
		{StatoEmessa, "2028-09-05", "2028-09-05", GaranziaValida},
		{StatoEmessa, "2028-09-05", "2028-09-04", GaranziaValida},
		{StatoEmessa, "2028-09-05", "2028-09-06", GaranziaTerminata},
		{StatoReso, "2028-09-05", "2026-01-01", GaranziaNonAttiva},
		{StatoRimborsata, "2028-09-05", "2026-01-01", GaranziaNonAttiva},
		{StatoAnnullata, "2028-09-05", "2026-01-01", GaranziaNonAttiva},
		{StatoBozza, "2028-09-05", "2026-01-01", GaranziaNonAttiva},
		{"sconosciuto", "2028-09-05", "2026-01-01", GaranziaNonAttiva},
	} {
		if got := statoGaranziaDi(c.stato, c.fine, c.oggi); got != c.atteso {
			t.Errorf("%s %s %s: %q, atteso %q", c.stato, c.fine, c.oggi, got, c.atteso)
		}
	}
	for stato, parola := range map[string]string{StatoReso: "resa", StatoRimborsata: "rimborsata", StatoAnnullata: "annullata",
		StatoEmessa: "emessa", StatoBozza: "non emessa", "sconosciuto": "non emessa"} {
		if got := ParolaStatoVendita(stato); got != parola {
			t.Errorf("%s: %q, attesa %q", stato, got, parola)
		}
	}
}

// inventario: VEN-21
// L'email del venditore della pagina è SaleRevision.seller_email/1: quella delle vendite se non è vuota, altrimenti quella
// del negozio (anche vuota o assente).
func TestEmailVenditoreGaranzia(t *testing.T) {
	for _, c := range []struct {
		negozio, vendite *string
		attesa           string
	}{
		{ptr("negozio@example.test"), ptr("vendite@example.test"), "vendite@example.test"},
		{ptr("negozio@example.test"), ptr(""), "negozio@example.test"},
		{ptr("negozio@example.test"), nil, "negozio@example.test"},
		{nil, nil, ""},
		{ptr(""), ptr(""), ""},
	} {
		g := PaginaGaranzia{VenditoreEmail: c.negozio, VenditoreEmailVendite: c.vendite}
		if got := g.EmailVenditore(); got != c.attesa {
			t.Errorf("%v %v: %q", c.negozio, c.vendite, got)
		}
	}
}

// La forma del token (scelta tecnica 9): 43 caratteri dell'alfabeto base64url senza riempimento.
func TestFormaTokenGaranzia(t *testing.T) {
	buono := "SINTETICO-garanzia_forma-0123456789abcdefgh"
	if len(buono) != LunghezzaToken || !FormaToken(buono) {
		t.Fatalf("%q: %d", buono, len(buono))
	}
	for _, x := range []string{"", buono[:42], buono + "A", buono[:42] + "=", buono[:42] + "+", buono[:42] + "/", buono[:42] + " ",
		buono[:42] + "\x00", buono[:41] + "é", buono[:42] + "%"} {
		if FormaToken(x) {
			t.Errorf("%q accettato", x)
		}
	}
}

// inventario: VEN-21
// D-160: una riga sale.public_viewed per revisione, indirizzo e 15 minuti. Riaprire la pagina con lo stesso token dallo
// stesso indirizzo nella finestra non scrive; un altro indirizzo, l'altra revisione o la fine della finestra (15 minuti
// dalla riga scritta) sì; i rifiuti scrivono sempre la loro riga, anche dentro la finestra di una pagina vista. Una
// revisione revocata dentro la finestra è subito il rifiuto, con la sua riga.
func TestRigaGaranziaPerFinestra(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	apri := func(e Emissione, ip string) error {
		_, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico(ip))
		return err
	}
	var attese []string
	for i, c := range []struct {
		e      Emissione
		ip     string
		sposta time.Duration
		riga   string
	}{
		{e2, "192.0.2.10", 0, vista(e2.Revisione, 2, "192.0.2.10")},
		{e2, "192.0.2.10", time.Minute, ""},
		{e2, "192.0.2.11", 0, vista(e2.Revisione, 2, "192.0.2.11")},
		{e1, "192.0.2.10", 0, vista(e1.Revisione, 1, "192.0.2.10")},
		{e2, "192.0.2.10", 13 * time.Minute, ""},                                   // 14 minuti dalla prima riga
		{e2, "192.0.2.10", time.Minute - time.Microsecond, ""},                     // un microsecondo prima dei 15
		{e2, "192.0.2.10", time.Microsecond, vista(e2.Revisione, 2, "192.0.2.10")}, // 15 minuti esatti: finestra nuova
		{e2, "192.0.2.10", 14 * time.Minute, ""},
		// L'orologio tornato indietro, prima della riga scritta: una riga in più (mai una in meno).
		{e2, "192.0.2.10", -20 * time.Minute, vista(e2.Revisione, 2, "192.0.2.10")},
		{e2, "192.0.2.10", time.Minute, ""},
	} {
		p.o.Sposta(c.sposta)
		if err := apri(c.e, c.ip); err != nil {
			t.Fatal(err)
		}
		if c.riga != "" {
			attese = append(attese, c.riga)
		}
		// Dopo ogni passo: le righe sono tutte uguali fra loro, quindi conta quando arrivano, non solo quante sono.
		if got := righeGaranzia(t, p); !slices.Equal(got, attese) {
			t.Fatalf("passo %d (%s, %v):\n%q\nattese\n%q", i, c.ip, c.sposta, got, attese)
		}
	}
	// Un rifiuto dentro la finestra di una pagina vista scrive la sua riga, ogni volta.
	for range 2 {
		if _, err := p.v.PaginaGaranzia(ctx, strings.Repeat("B", 43), pubblico("192.0.2.10")); !errors.Is(err, ErrGaranziaNonDisponibile) {
			t.Fatal(err)
		}
		attese = append(attese, negata("192.0.2.10"))
	}
	if err := p.v.Revoca(ctx, id, e2.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	if err := apri(e2, "192.0.2.10"); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("revocata dentro la finestra: %v", err)
	}
	attese = append(attese, negata("192.0.2.10"))
	if got := righeGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
}

// inventario: VEN-21
// La pagina non esce mai senza la sua riga (get_public_revision/2 nella transazione con audit_or_rollback/5): con la riga
// d'audit che non si scrive, una pagina buona e un rifiuto danno l'errore del database (non ErrGaranziaNonDisponibile),
// nessuna pagina e niente scritto, e la finestra non si apre: tolto il guasto, la prima apertura scrive la riga.
func TestPaginaGaranziaSenzaRigaNonEsce(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	e := emetti(t, p.v, crea(t, p.v, minimo()))
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, tk := range []string{e.Token, strings.Repeat("C", 43), "corto"} {
		g, err := p.v.PaginaGaranzia(ctx, tk, pubblico("192.0.2.20"))
		if err == nil || errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
			t.Errorf("%d caratteri: %v %+v", len(tk), err, g)
		}
		if err != nil && strings.Contains(err.Error(), e.Token) {
			t.Error("il token nell'errore")
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if got := righeGaranzia(t, p); len(got) != 0 {
		t.Fatalf("righe scritte col guasto: %q", got)
	}
	if _, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("192.0.2.20")); err != nil {
		t.Fatal(err)
	}
	if got := righeGaranzia(t, p); !slices.Equal(got, []string{vista(e.Revisione, 1, "192.0.2.20")}) {
		t.Errorf("dopo il guasto: %q", got)
	}
}

// inventario: VEN-21
// Tante aperture insieme dello stesso link dallo stesso indirizzo (D-160): tutte vedono la pagina e la riga è una sola;
// da due indirizzi, una per indirizzo. Da far girare anche con -race.
func TestRigheGaranziaConcorrenti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	var wg sync.WaitGroup
	errori := make(chan error, 40)
	for i := range 40 {
		wg.Go(func() {
			ip := "192.0.2.30"
			if i%2 == 1 {
				ip = "192.0.2.31"
			}
			g, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico(ip))
			if err == nil && g.Codice != "V-2026-0001" {
				err = errors.New("pagina sbagliata: " + g.Codice)
			}
			errori <- err
		})
	}
	wg.Wait()
	close(errori)
	for err := range errori {
		if err != nil {
			t.Error(err)
		}
	}
	got := righeGaranzia(t, p)
	slices.Sort(got)
	if want := []string{vista(e.Revisione, 1, "192.0.2.30"), vista(e.Revisione, 1, "192.0.2.31")}; !slices.Equal(got, want) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, want)
	}
}

// Le finestre delle righe in memoria si tolgono quando sono finite e nessuno le usa (al più una volta al minuto), così
// i token inventati di chi prova a caso non restano in memoria.
func TestFinestreGaranziaPulite(t *testing.T) {
	f := nuoveFinestreRighe[chiaveRigaGaranzia](FinestraRigaGaranzia)
	adesso := time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC)
	for i := range 5 {
		v := f.prendi(chiaveRigaGaranzia{impronta: hex.EncodeToString([]byte{byte(i)}), ip: "x"}, adesso)
		f.lascia(v)
	}
	usata := f.prendi(chiaveRigaGaranzia{impronta: "usata", ip: "x"}, adesso)
	usata.scritta = adesso
	f.lascia(usata)
	if n := f.quante(); n != 6 {
		t.Fatalf("finestre: %d", n)
	}
	v := f.prendi(chiaveRigaGaranzia{impronta: "nuova", ip: "x"}, adesso.Add(time.Minute))
	if n := f.quante(); n != 2 { // la usata ancora nella finestra e la nuova, in uso
		t.Errorf("dopo un minuto: %d", n)
	}
	f.lascia(v)
	f.lascia(f.prendi(chiaveRigaGaranzia{impronta: "altra", ip: "x"}, adesso.Add(16*time.Minute)))
	if n := f.quante(); n != 1 { // solo l'ultima presa (finita, la si toglie al giro dopo)
		t.Errorf("dopo 16 minuti: %d", n)
	}
	// Una finestra in uso e mai scritta (una richiesta ancora nella sua transazione) sopravvive alla pulizia: la stessa
	// chiave dà la stessa finestra, così due richieste non scrivono due righe. Lasciata, il giro dopo la toglie.
	k := chiaveRigaGaranzia{impronta: "in-uso", ip: "x"}
	inUso := f.prendi(k, adesso.Add(20*time.Minute))
	f.lascia(f.prendi(chiaveRigaGaranzia{impronta: "pulisce", ip: "x"}, adesso.Add(22*time.Minute)))
	if stessa := f.prendi(k, adesso.Add(22*time.Minute)); stessa != inUso {
		t.Error("finestra in uso tolta dalla pulizia")
	} else {
		f.lascia(stessa)
	}
	f.lascia(inUso)
	f.lascia(f.prendi(chiaveRigaGaranzia{impronta: "ultima", ip: "x"}, adesso.Add(24*time.Minute)))
	if n := f.quante(); n != 1 {
		t.Errorf("dopo aver lasciato la finestra in uso: %d", n)
	}
}
