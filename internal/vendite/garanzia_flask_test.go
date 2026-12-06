package vendite

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/media"
)

// I vecchi QR della garanzia del Flask /g/<id>?t=…&exp=… (slice 164, VEN-28, VEN-30 per /g/; D-138, D-160), come
// OnlineSales.get_legacy_public_sale/4 e public_sale_legacy_test.exs dello standalone a go-baseline. Il segreto, gli id
// del Flask e tutti i dati sono inventati.

// segretoFlaskProva è il segreto sintetico dei vettori dello standalone (LegacyPublicLinks, «synthetic-legacy-secret»).
const segretoFlaskProva = "synthetic-legacy-secret"

// scad2100 è una scadenza lontana (01/01/2100 00:00:00 UTC), come quelle del banco.
const scad2100 = "4102444800"

// firmaFlask è la firma del Flask scritta qui a mano, non presa dal codice in prova (come sign/2 del test dello
// standalone): HMAC-SHA256 di «garanzia:<id>:<exp>», primi 32 esadecimali minuscoli.
func firmaFlask(id, exp string) string {
	m := hmac.New(sha256.New, []byte(segretoFlaskProva))
	m.Write([]byte("garanzia:" + id + ":" + exp))
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// conFlask è una prova con il segreto Flask sintetico e il profilo del negozio.
func conFlask(t *testing.T) provaFoto {
	t.Helper()
	p := provaConFoto(t)
	p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskProva))
	profiloProva(t, p.d, nil)
	return p
}

// collegaFlask dà alla vendita id l'id della riga del Flask (come l'import storico con sales.legacy_id).
func collegaFlask(t *testing.T, p provaFoto, id, idFlask int64) {
	t.Helper()
	eseguiSQL(t, p.d, `UPDATE vendite SET id_flask = ? WHERE id = ?`, idFlask, id)
}

// righeFlask sono le righe sale.legacy_public_viewed e sale.legacy_public_denied come «azione risorsa id esito dati attore
// ip ua», nell'ordine.
func righeFlask(t *testing.T, p provaFoto) []string {
	t.Helper()
	righe, err := p.d.Lettura.Query(`SELECT azione, risorsa, id_risorsa, esito, dati, attore, coalesce(ip, '-'),
		coalesce(user_agent, '-') FROM eventi_audit WHERE azione LIKE 'sale.legacy%' ORDER BY id`)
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

func vistaFlask(rev int64, ip string) string {
	return "sale.legacy_public_viewed sale_revision " + sid(rev) + " ok {} public " + ip + " -"
}

func negataFlask(ip string) string {
	return "sale.legacy_public_denied sale_revision unknown denied {} public " + ip + " -"
}

// apriFlask apre /g/<id>?t=<firma>&exp=<exp> dall'indirizzo ip.
func apriFlask(p provaFoto, id, firma, exp, ip string) (PaginaGaranzia, error) {
	return p.v.PaginaGaranziaFlask(ctx, id, firma, exp, pubblico(ip))
}

// inventario: VEN-28
// Il vettore dello standalone (id 4711, scadenza 2000000000, «synthetic-legacy-secret»): la firma scritta qui è quella
// di LegacyPublicLinks, e con l'orologio al 2000000000 il QR apre la vendita con id_flask 4711.
func TestPaginaGaranziaFlaskVettore(t *testing.T) {
	if g := firmaFlask("4711", "2000000000"); g != "be1ef8346aa9e1af8b075773dfe98b1a" {
		t.Fatalf("firma del vettore %q", g)
	}
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	p.o.Imposta(time.Unix(2_000_000_000, 0))
	g, err := apriFlask(p, "4711", "be1ef8346aa9e1af8b075773dfe98b1a", "2000000000", "192.0.2.40")
	if err != nil || g.Codice != "V-2026-0001" {
		t.Fatalf("vettore: %v %+v", err, g)
	}
	if got := righeFlask(t, p); !slices.Equal(got, []string{vistaFlask(e.Revisione, "192.0.2.40")}) {
		t.Errorf("righe: %q", got)
	}
}

// inventario: VEN-28
// Una vendita corretta con il vecchio QR del Flask: la pagina è sempre quella della revisione corrente (la 2), con lo stato
// attuale, mai Sostituita né CorrenteAperta, con la griglia delle foto della corrente (slice 165); la riga
// sale.legacy_public_viewed sulla revisione mostrata, senza dati, con attore «public» e indirizzo. L'id del percorso si
// legge come Id.positive/1 («+4711», «04711» e «+004711» sono 4711) e la scadenza con gli zeri davanti vale: tutte le
// forme aprono la stessa pagina. La scadenza del token /w/ non conta: a token scaduto il vecchio QR apre ancora.
func TestPaginaGaranziaFlask(t *testing.T) {
	p := conFlask(t)
	crea(t, p.v, minimo("item_description", "Bozza inventata")) // gli id della vendita non sono quelli delle revisioni
	emetti(t, p.v, crea(t, p.v, minimo("item_description", "Altra vendita inventata")))
	id, e1, e2 := corretta(t, p)
	collegaFlask(t, p, id, 4711)
	if e2.Revisione == 2 {
		t.Fatal("id della revisione uguale al numero")
	}
	atteso := PaginaGaranzia{Codice: "V-2026-0002", NumeroRevisione: 2, DataVendita: "2026-09-05",
		Descrizione: "Anello corretto", AcquirenteNome: "Acquirente Prova", MesiGaranzia: 24, GaranziaDal: "2026-09-05",
		GaranziaAl: "2028-09-05", StatoGaranzia: GaranziaValida, StatoVendita: StatoEmessa, VenditoreNome: "Negozio Prova",
		VenditoreRagioneSociale: ptr("Negozio Prova S.r.l."), VenditoreIndirizzo: ptr("Via Inventata 1"), VenditoreCAP: ptr("00000"),
		VenditoreCitta: ptr("Paese di Prova"), VenditoreProvincia: ptr("PR"), VenditoreEmail: ptr("negozio@example.test"),
		VenditoreTelefono: ptr("000 000"), VenditorePartitaIVA: ptr("00000000000"), Condizioni: "Condizioni di garanzia inventate."}
	// La griglia delle foto della pagina /g/ (slice 165): la foto della corrente con la firma sul nome, per un'ora.
	scadFoto := strconv.FormatInt(p.o.Adesso().Unix()+3600, 10)
	atteso.FotoFlask = []FotoFlask{{Posizione: 1, NomeFile: "photo.jpg", Firma: firmaFotoFlask("4711", "photo.jpg", scadFoto)}}
	atteso.ScadenzaFotoFlask = scadFoto
	firma := firmaFlask("4711", scad2100)
	var attese []string
	for i, c := range []struct{ id, exp string }{
		{"4711", scad2100}, {"+4711", scad2100}, {"04711", scad2100}, {"+004711", scad2100}, {"4711", "000" + scad2100},
	} {
		ip := "192.0.2." + sid(int64(50+i))
		g, err := apriFlask(p, c.id, firma, c.exp, ip)
		a := atteso
		if strings.HasPrefix(c.id, "+") { // legacy_photos/2: l'id con il segno non dà firme (slice 165)
			a.FotoFlask = []FotoFlask{{Posizione: 1, NomeFile: "photo.jpg"}}
		}
		if err != nil || !reflect.DeepEqual(g, a) {
			t.Errorf("%s %s: %v\n%+v\natteso\n%+v", c.id, c.exp, err, g, atteso)
		}
		attese = append(attese, vistaFlask(e2.Revisione, ip))
	}
	// Il token /w/ scaduto (il giorno dopo la scadenza del link) non chiude il vecchio QR, che ha la sua scadenza.
	p.o.Imposta(time.Date(2030, 9, 6, 0, 0, 0, 0, time.UTC))
	if _, err := p.v.PaginaGaranzia(ctx, e2.Token, pubblico("192.0.2.60")); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Fatalf("token /w/ non scaduto: %v", err)
	}
	g, err := apriFlask(p, "4711", firma, scad2100, "192.0.2.60")
	if err != nil || g.Descrizione != "Anello corretto" || g.StatoGaranzia != GaranziaTerminata {
		t.Errorf("token /w/ scaduto: %v %+v", err, g)
	}
	attese = append(attese, vistaFlask(e2.Revisione, "192.0.2.60"))
	if got := righeFlask(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token)
	firmaMaiNelDatabase(t, p, firma)
}

// firmaMaiNelDatabase: la firma del vecchio QR non è in nessuna riga d'audit.
func firmaMaiNelDatabase(t *testing.T, p provaFoto, firme ...string) {
	t.Helper()
	var tutto string
	if err := p.d.Lettura.QueryRow(`SELECT coalesce(group_concat(azione || risorsa || id_risorsa || esito || dati || attore ||
		coalesce(ip, '') || coalesce(user_agent, ''), '|'), '') FROM eventi_audit`).Scan(&tutto); err != nil {
		t.Fatal(err)
	}
	for _, f := range firme {
		if strings.Contains(strings.ToLower(tutto), f) {
			t.Errorf("la firma %s… nell'audit", f[:6])
		}
	}
}

// inventario: VEN-28, VEN-30, VEN-26
// Ogni rifiuto è ErrGaranziaNonDisponibile con una riga sale.legacy_public_denied («unknown», nessun dato, l'indirizzo), e
// la firma mai nell'errore: firma maiuscola (tutta o un carattere), toccata, corta, lunga, vuota, di un altro id, del
// vettore di stato; scadenza passata (firmata giusta), con il segno, con lo spazio, vuota, a parole; id zero (firmato
// giusto), negativo, con spazi, decimale, esadecimale, con «_», oltre int64, vuoto, a parole; un id del Flask che nessuna
// vendita ha; la vendita nel cestino; l'accesso storico spento; la revisione corrente revocata (senza ripiego sulla
// revisione 1, che non è revocata); senza segreto o con un altro segreto. Rimessa a posto ogni cosa, il QR riapre.
func TestPaginaGaranziaFlaskRifiuti(t *testing.T) {
	p := conFlask(t)
	id, _, e2 := corretta(t, p)
	collegaFlask(t, p, id, 4711)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-06"))
	emetti(t, p.v, altra)
	collegaFlask(t, p, altra, 4712)
	buona := firmaFlask("4711", scad2100)
	lettera := strings.IndexAny(buona, "abcdef") // una maiuscola: la prima lettera della firma
	passata := "1795000000"                      // prima dell'orologio della prova (2026-11-20)
	if p.o.Adesso().Unix() <= 1795000000 {
		t.Fatal("la scadenza passata non è passata")
	}
	casi := []struct {
		nome                 string
		id, firma, exp       string
		prepara, rimetti     func()
		senzaSegreto, altroS bool
	}{
		{nome: "firma maiuscola", id: "4711", firma: strings.ToUpper(buona), exp: scad2100},
		{nome: "una maiuscola", id: "4711", firma: buona[:lettera] + strings.ToUpper(buona[lettera:lettera+1]) + buona[lettera+1:], exp: scad2100},
		{nome: "firma toccata", id: "4711", firma: buona[:31] + string("0123456789abcdef"[(strings.IndexByte("0123456789abcdef", buona[31])+1)%16]), exp: scad2100},
		{nome: "firma corta", id: "4711", firma: buona[:31], exp: scad2100},
		{nome: "firma lunga", id: "4711", firma: buona + "0", exp: scad2100},
		{nome: "firma vuota", id: "4711", firma: "", exp: scad2100},
		{nome: "firma di zeri", id: "4711", firma: strings.Repeat("0", 32), exp: scad2100},
		{nome: "firma di un altro id", id: "4711", firma: firmaFlask("4712", scad2100), exp: scad2100},
		{nome: "firma di 4711 su 4712", id: "4712", firma: buona, exp: scad2100},
		{nome: "firma di stato", id: "4711", firma: "dabbdeed7a356af74ce85ca0fd25b859", exp: scad2100},
		{nome: "scadenza passata", id: "4711", firma: firmaFlask("4711", passata), exp: passata},
		{nome: "scadenza con segno", id: "4711", firma: buona, exp: "+" + scad2100},
		{nome: "scadenza con spazio", id: "4711", firma: buona, exp: scad2100 + " "},
		{nome: "scadenza vuota", id: "4711", firma: buona, exp: ""},
		{nome: "scadenza a parole", id: "4711", firma: buona, exp: "domani"},
		{nome: "scadenza di un'altra firma", id: "4711", firma: buona, exp: "4102444801"},
		{nome: "id zero", id: "0", firma: firmaFlask("0", scad2100), exp: scad2100},
		{nome: "id +0", id: "+0", firma: firmaFlask("0", scad2100), exp: scad2100},
		{nome: "id negativo", id: "-4711", firma: buona, exp: scad2100},
		{nome: "id con spazio", id: "4711 ", firma: buona, exp: scad2100},
		{nome: "id con spazio davanti", id: " 4711", firma: buona, exp: scad2100},
		{nome: "id decimale", id: "4711.0", firma: buona, exp: scad2100},
		{nome: "id esadecimale", id: "0x1267", firma: buona, exp: scad2100},
		{nome: "id con _", id: "4_711", firma: buona, exp: scad2100},
		{nome: "id oltre int64", id: "9223372036854775808", firma: firmaFlask("9223372036854775808", scad2100), exp: scad2100},
		{nome: "id vuoto", id: "", firma: buona, exp: scad2100},
		{nome: "id a parole", id: "abc", firma: buona, exp: scad2100},
		{nome: "id che nessuna vendita ha", id: "4799", firma: firmaFlask("4799", scad2100), exp: scad2100},
		{nome: "nel cestino", id: "4711", firma: buona, exp: scad2100,
			prepara: func() { eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id) },
			rimetti: func() { eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id) }},
		{nome: "accesso storico spento", id: "4711", firma: buona, exp: scad2100,
			prepara: func() {
				eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = ? WHERE id = ?`, istanteProva, id)
			},
			rimetti: func() { eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = NULL WHERE id = ?`, id) }},
		{nome: "senza segreto", id: "4711", firma: buona, exp: scad2100, senzaSegreto: true},
		{nome: "altro segreto", id: "4711", firma: buona, exp: scad2100, altroS: true},
	}
	var attese []string
	for _, c := range casi {
		if c.prepara != nil {
			c.prepara()
		}
		switch {
		case c.senzaSegreto:
			p.v.ConSegretoFlask(firmeflask.Segreto{})
		case c.altroS:
			p.v.ConSegretoFlask(firmeflask.Nuovo("un-altro-segreto-inventato"))
		}
		g, err := apriFlask(p, c.id, c.firma, c.exp, "198.51.100.40")
		if !errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
			t.Errorf("%s: %v %+v", c.nome, err, g)
		}
		if err != nil && c.firma != "" && strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.firma)) {
			t.Errorf("%s: la firma nell'errore", c.nome)
		}
		attese = append(attese, negataFlask("198.51.100.40"))
		p.v.ConSegretoFlask(firmeflask.Nuovo(segretoFlaskProva))
		if c.rimetti != nil {
			c.rimetti()
		}
	}
	// La corrente revocata: niente ripiego sulla revisione 1 (non revocata). Poi il QR di 4711 riapre con una correzione.
	if err := p.v.Revoca(ctx, id, e2.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	if _, err := apriFlask(p, "4711", buona, scad2100, "198.51.100.40"); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("corrente revocata: %v", err)
	}
	attese = append(attese, negataFlask("198.51.100.40"))
	e3 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Anello ricorretto"))
	g, err := apriFlask(p, "4711", buona, scad2100, "198.51.100.40")
	if err != nil || g.NumeroRevisione != 3 || g.Descrizione != "Anello ricorretto" {
		t.Errorf("dopo la correzione: %v %+v", err, g)
	}
	attese = append(attese, vistaFlask(e3.Revisione, "198.51.100.40"))
	if got := righeFlask(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	firmaMaiNelDatabase(t, p, buona)
}

// inventario: VEN-28
// La scadenza al secondo (exp ≥ adesso in secondi Unix, «the expiry second the source computed is still good, the next
// one is not»): all'ultimo istante del secondo exp il QR apre, al primo istante del secondo dopo no.
func TestPaginaGaranziaFlaskScadenzaAlSecondo(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	const exp = int64(1_796_000_000) // 2026-11-30, dopo l'orologio della prova e prima della scadenza del token /w/
	firma := firmaFlask("4711", "1796000000")
	p.o.Imposta(time.Unix(exp, 999_999_999))
	if _, err := apriFlask(p, "4711", firma, "1796000000", "192.0.2.70"); err != nil {
		t.Errorf("all'ultimo istante del secondo: %v", err)
	}
	p.o.Imposta(time.Unix(exp+1, 0))
	if _, err := apriFlask(p, "4711", firma, "1796000000", "192.0.2.70"); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("al secondo dopo: %v", err)
	}
}

// inventario: VEN-28
// La revisione corrente è la sigillata più alta (current_revision/2 con la JOIN del sigillo): una revisione più recente
// non sigillata non conta (la pagina resta la 1); una vendita che ha solo una revisione non sigillata dà il rifiuto. Una
// vendita chiusa ha lo stato attuale (non attiva) anche dal vecchio QR, e riaperta torna valida, senza revisioni nuove.
func TestPaginaGaranziaFlaskCorrenteEStato(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	eseguiSQL(t, p.d, `INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita,
		canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, revisione_precedente_id, emessa_il, creato_il) VALUES (?, 2, 2026, 1,
		'2026-09-05', 'Vinted', 'Non sigillata', 24, '2026-09-05', '2028-09-05', 'A', 'N', 'C', ?, '2030-09-05T23:59:59.999999Z',
		?, ?, ?)`, id, ImprontaToken(strings.Repeat("S", LunghezzaToken)), e.Revisione, istanteProva, istanteProva)
	firma := firmaFlask("4711", scad2100)
	g, err := apriFlask(p, "4711", firma, scad2100, "192.0.2.80")
	if err != nil || g.NumeroRevisione != 1 || g.Descrizione != "Anello inventato" {
		t.Errorf("con una revisione 2 non sigillata: %v %+v", err, g)
	}
	// Dalla 0029 (slice 166, D-161) nessuna UPDATE dà un id_flask senza la revisione 1 sigillata: la vendita nasce già così
	// con un INSERT, come la scriverebbe l'import (che poi la rifiuta in controllaAccessoFlask). Qui si prova la rete della
	// lettura.
	sola := crea(t, p.v, minimo("sale_on", "2026-09-07"))
	eseguiSQL(t, p.d, `INSERT INTO vendite (data_vendita, canale, descrizione, acquirente_nome, stato, anno_documento, numero_documento,
		emessa_il, id_flask, creato_il, aggiornato_il) SELECT data_vendita, canale, descrizione, acquirente_nome, 'issued', 2026, 9, ?,
		4713, creato_il, aggiornato_il FROM vendite WHERE id = ?`, istanteProva, sola)
	sola = int64(conta(t, p.d, `SELECT max(id) FROM vendite`))
	eseguiSQL(t, p.d, `INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita,
		canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il) VALUES (?, 1, 2026, 9, '2026-09-07', 'eBay', 'X', 24,
		'2026-09-07', '2028-09-07', 'A', 'N', 'C', ?, '2030-09-07T23:59:59.999999Z', ?, ?)`, sola,
		ImprontaToken(strings.Repeat("N", LunghezzaToken)), istanteProva, istanteProva)
	if _, err := apriFlask(p, "4713", firmaFlask("4713", scad2100), scad2100, "192.0.2.80"); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("solo non sigillata: %v", err)
	}
	revisioni := conta(t, p.d, `SELECT count(*) FROM revisioni_vendite`)
	for _, stato := range []string{StatoReso, StatoRimborsata, StatoAnnullata} {
		if err := chiudiErr(p.v, id, stato, testo("2026-11-20"), testo("Motivo inventato")); err != nil {
			t.Fatal(err)
		}
		g, err := apriFlask(p, "4711", firma, scad2100, "192.0.2.80")
		if err != nil || g.StatoGaranzia != GaranziaNonAttiva || g.StatoVendita != stato {
			t.Errorf("%s: %v %+v", stato, err, g)
		}
		if err := p.v.Riapri(ctx, id, testo("Riaperta"), chi); err != nil {
			t.Fatal(err)
		}
		if g, err := apriFlask(p, "4711", firma, scad2100, "192.0.2.80"); err != nil || g.StatoGaranzia != GaranziaValida {
			t.Errorf("%s riaperta: %v %+v", stato, err, g)
		}
	}
	if n := conta(t, p.d, `SELECT count(*) FROM revisioni_vendite`); n != revisioni {
		t.Errorf("revisioni: %d, prima %d", n, revisioni)
	}
}

// inventario: VEN-28
// D-160 per i vecchi QR: una riga sale.legacy_public_viewed per vendita e indirizzo ogni 15 minuti dalla riga scritta;
// un'altra scadenza dello stesso id è la stessa vendita (stessa finestra), un altro indirizzo o un'altra vendita una riga
// sua; la finestra dei vecchi QR non è quella della pagina /w/ della stessa revisione (due azioni diverse). Ogni rifiuto,
// anche dentro la finestra, scrive la sua riga.
func TestRigaGaranziaFlaskPerFinestra(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-06"))
	ea := emetti(t, p.v, altra)
	collegaFlask(t, p, altra, 4712)
	var attese []string
	for i, c := range []struct {
		id, exp, ip string
		sposta      time.Duration
		riga        string
	}{
		{"4711", scad2100, "192.0.2.90", 0, vistaFlask(e.Revisione, "192.0.2.90")},
		{"4711", scad2100, "192.0.2.90", time.Minute, ""},
		{"4711", "4102444801", "192.0.2.90", 0, ""}, // un'altra scadenza dello stesso QR: la stessa vendita
		{"04711", scad2100, "192.0.2.90", 0, ""},
		{"4711", scad2100, "192.0.2.91", 0, vistaFlask(e.Revisione, "192.0.2.91")},
		{"4712", scad2100, "192.0.2.90", 0, vistaFlask(ea.Revisione, "192.0.2.90")},
		{"4711", scad2100, "192.0.2.90", 14*time.Minute - time.Microsecond, ""},
		{"4711", scad2100, "192.0.2.90", time.Microsecond, vistaFlask(e.Revisione, "192.0.2.90")},  // 15 minuti esatti
		{"4711", scad2100, "192.0.2.90", -20 * time.Minute, vistaFlask(e.Revisione, "192.0.2.90")}, // orologio indietro
	} {
		p.o.Sposta(c.sposta)
		if _, err := apriFlask(p, c.id, firmaFlask(strings.TrimLeft(c.id, "0"), c.exp), c.exp, c.ip); err != nil {
			t.Fatalf("passo %d: %v", i, err)
		}
		if c.riga != "" {
			attese = append(attese, c.riga)
		}
		if got := righeFlask(t, p); !slices.Equal(got, attese) {
			t.Fatalf("passo %d:\n%q\nattese\n%q", i, got, attese)
		}
	}
	// La pagina /w/ della stessa revisione dallo stesso indirizzo scrive la sua riga (sale.public_viewed).
	if _, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("192.0.2.90")); err != nil {
		t.Fatal(err)
	}
	if got := righeGaranzia(t, p); !slices.Equal(got, []string{vista(e.Revisione, 1, "192.0.2.90")}) {
		t.Errorf("riga della /w/: %q", got)
	}
	for range 2 {
		if _, err := apriFlask(p, "4711", strings.Repeat("0", 32), scad2100, "192.0.2.90"); !errors.Is(err, ErrGaranziaNonDisponibile) {
			t.Fatal(err)
		}
		attese = append(attese, negataFlask("192.0.2.90"))
	}
	if got := righeFlask(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe:\n%q\nattese\n%q", got, attese)
	}
}

// inventario: VEN-28
// La pagina non esce mai senza la sua riga: con la riga d'audit che non si scrive, un QR buono e un rifiuto danno l'errore
// del database (non ErrGaranziaNonDisponibile), nessuna pagina e niente scritto, e la finestra non si apre.
func TestPaginaGaranziaFlaskSenzaRigaNonEsce(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	firma := firmaFlask("4711", scad2100)
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, f := range []string{firma, strings.Repeat("0", 32)} {
		g, err := apriFlask(p, "4711", f, scad2100, "192.0.2.100")
		if err == nil || errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
			t.Errorf("%s…: %v %+v", f[:4], err, g)
		}
		if err != nil && strings.Contains(err.Error(), f) {
			t.Error("la firma nell'errore")
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if got := righeFlask(t, p); len(got) != 0 {
		t.Fatalf("righe scritte col guasto: %q", got)
	}
	if _, err := apriFlask(p, "4711", firma, scad2100, "192.0.2.100"); err != nil {
		t.Fatal(err)
	}
	if got := righeFlask(t, p); !slices.Equal(got, []string{vistaFlask(e.Revisione, "192.0.2.100")}) {
		t.Errorf("dopo il guasto: %q", got)
	}
}

// inventario: VEN-28
// Tante aperture insieme dello stesso vecchio QR (D-160): tutte vedono la pagina e la riga è una per indirizzo. Da far
// girare anche con -race.
func TestRigheGaranziaFlaskConcorrenti(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	firma := firmaFlask("4711", scad2100)
	var wg sync.WaitGroup
	errori := make(chan error, 40)
	for i := range 40 {
		wg.Go(func() {
			ip := "192.0.2.110"
			if i%2 == 1 {
				ip = "192.0.2.111"
			}
			g, err := apriFlask(p, "4711", firma, scad2100, ip)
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
	got := righeFlask(t, p)
	slices.Sort(got)
	if want := []string{vistaFlask(e.Revisione, "192.0.2.110"), vistaFlask(e.Revisione, "192.0.2.111")}; !slices.Equal(got, want) {
		t.Errorf("righe:\n%q\nattese\n%q", got, want)
	}
}

// inventario: VEN-28, VEN-18
// Scelta tecnica 2 del piano T4.13: una vendita importata con id_flask e la sua riga in corrispondenze_import_flask,
// eliminata per sempre con il motore della 159 (buste.EliminaDefinitivamente): la corrispondenza resta, il vecchio QR dà
// il rifiuto con la riga «denied»; una vendita nuova dopo l'eliminazione non ha né quell'id (AUTOINCREMENT) né l'id_flask.
func TestPaginaGaranziaFlaskVenditaEliminata(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo())
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	eseguiSQL(t, p.d, `INSERT INTO corrispondenze_import_flask (tabella_flask, id_flask, tabella_standalone, id_standalone, creato_il)
		VALUES ('vendite', '4711', 'sales', ?, ?)`, id, istanteProva)
	firma := firmaFlask("4711", scad2100)
	if _, err := apriFlask(p, "4711", firma, scad2100, "203.0.113.90"); err != nil {
		t.Fatalf("prima: %v", err)
	}
	b := buste.Nuove(p.d, p.o).ConPulizia(media.NuovaPulizia(p.d, p.archivio, nil))
	cestinata := p.o.Adesso()
	if err := b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	// Un backup verificato sulla chiavetta dopo il cestinamento (la prova che chiede il motore), poi la finestra scaduta.
	archivio := filepath.Join(t.TempDir(), "backup.tar.age")
	contenuto := []byte("archivio cifrato inventato")
	if err := os.WriteFile(archivio, contenuto, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(contenuto)
	if err := db.RegistraVerificaBackup(ctx, p.d, db.VerificaBackup{Riuscita: true, Destinazione: db.DestinazioneChiavetta,
		Archivio: archivio, SHA256: hex.EncodeToString(h[:]), Byte: int64(len(contenuto)), CatturatoIl: cestinata.Add(time.Hour),
		VerificatoIl: cestinata.Add(time.Hour + time.Minute), Conteggi: map[string]int64{"vendite": 1}}); err != nil {
		t.Fatal(err)
	}
	p.o.Imposta(cestinata.Add(31 * 24 * time.Hour))
	if _, err := b.EliminaDefinitivamente(ctx, buste.FamigliaVendite, id, audit.Contesto{Attore: chi.Attore}, true); err != nil {
		t.Fatal(err)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM vendite WHERE id = ?`, id); n != 0 {
		t.Fatalf("vendita ancora lì: %d", n)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM corrispondenze_import_flask WHERE id_standalone = ? AND id_flask = '4711'`, id); n != 1 {
		t.Fatalf("la corrispondenza non c'è più (%d): la prova non prova niente", n)
	}
	g, err := apriFlask(p, "4711", firma, scad2100, "203.0.113.90")
	if !errors.Is(err, ErrGaranziaNonDisponibile) || !reflect.DeepEqual(g, PaginaGaranzia{}) {
		t.Errorf("dopo l'eliminazione: %v %+v", err, g)
	}
	if got := righeFlask(t, p); !slices.Equal(got, []string{vistaFlask(e.Revisione, "203.0.113.90"), negataFlask("203.0.113.90")}) {
		t.Errorf("righe: %q", got)
	}
	nuova := crea(t, p.v, minimo("sale_on", "2026-09-06"))
	emetti(t, p.v, nuova)
	if nuova <= id {
		t.Errorf("id riusato: nuova %d, eliminata %d", nuova, id)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM vendite WHERE id_flask IS NOT NULL`); n != 0 {
		t.Errorf("vendite con id_flask dopo l'eliminazione: %d", n)
	}
	if _, err := apriFlask(p, "4711", firma, scad2100, "203.0.113.90"); !errors.Is(err, ErrGaranziaNonDisponibile) {
		t.Errorf("con la vendita nuova: %v", err)
	}
}

// inventario: VEN-28
// Scelta tecnica 2: il codice delle rotte pubbliche (il pacchetto vendite, le rotte pubbliche e le pagine della garanzia
// di internal/web) non nomina corrispondenze_import_flask: i vecchi QR si cercano solo per vendite.id_flask.
func TestRottePubblicheSenzaCorrispondenze(t *testing.T) {
	var file []string
	for _, schema := range []string{"*.go", filepath.Join("..", "web", "garanzia*.go"), filepath.Join("..", "web", "pubblica*.go"),
		filepath.Join("..", "web", "pagine", "garanzia*")} {
		ff, err := filepath.Glob(schema)
		if err != nil {
			t.Fatal(err)
		}
		file = append(file, ff...)
	}
	n := 0
	for _, f := range file {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		n++
		if strings.Contains(strings.ToLower(string(b)), "corrispondenze_import_flask") {
			t.Errorf("%s nomina corrispondenze_import_flask", f)
		}
	}
	if n < 5 || !slices.Contains(file, "garanzia_flask.go") || !slices.Contains(file, filepath.Join("..", "web", "garanzia_flask.go")) {
		t.Errorf("file controllati: %q", file)
	}
}

// inventario: VEN-28
// IdFlask legge come Id.positive/1 (misurato con Integer.parse/1 nell'immagine Elixir dello standalone): cifre con il «+»
// e gli zeri davanti, fino a 2⁶³−1; niente zero, segno meno, spazi, punto, «_», esadecimale, oltre int64, vuoto.
func TestIdFlask(t *testing.T) {
	for s, atteso := range map[string]int64{"4711": 4711, "+4711": 4711, "04711": 4711, "+0004711": 4711, "1": 1,
		"9223372036854775807": 9223372036854775807} {
		if n, ok := IdFlask(s); !ok || n != atteso {
			t.Errorf("%q: %d %v", s, n, ok)
		}
	}
	for _, s := range []string{"", "0", "+0", "-0", "-4711", "4711 ", " 4711", "4711.0", "0x10", "4_711", "+", "-", "+-1",
		"9223372036854775808", "99999999999999999999", "٤٧١١", "abc"} {
		if n, ok := IdFlask(s); ok {
			t.Errorf("%q: letto %d", s, n)
		}
	}
}
