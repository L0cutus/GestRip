package emergenza

import (
	"errors"
	"testing"
	"time"
)

// La ricevuta della riga come dati (slice 186, EME-15), come EmergencyDocuments.load_entry/2, receipt_filename/1,
// shop_name/1, address_line/1, fiscal_line/1 e il testo fisso di receipt_html/3 dello standalone a go-baseline. Tutti
// i dati sono inventati.

// mettiProfilo scrive il profilo del negozio con i campi della ricevuta.
func mettiProfilo(t *testing.T, r *Registro, nome string, indirizzo, citta, piva, cf *string) {
	t.Helper()
	if _, err := r.d.Scrittura.ExecContext(ctx, `INSERT INTO profilo_negozio (nome, indirizzo, citta, partita_iva, codice_fiscale,
		condizioni_garanzia, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?, 'Garanzia di prova', ?, ?)`,
		nome, indirizzo, citta, piva, cf, istante(base), istante(base)); err != nil {
		t.Fatal(err)
	}
}

// inventario: EME-15, EME-19
// load_entry/2: la riga si cerca **con** l'evento nella stessa lettura, quindi la riga di un altro evento, una riga che
// non c'è o un evento che non c'è sono lo stesso rifiuto (ErrRigaNonTrovata); con la riga arrivano l'evento (anche
// chiuso, per l'intestazione) e il profilo del negozio, nil se il negozio non ne ha uno. Lo storno si legge come ogni
// altra riga.
func TestRicevutaLetta(t *testing.T) {
	r, d := registroProva(t)
	fine := base.Add(time.Hour)
	ev := mettiEvento(t, d, base, &fine, "Prova", nil)
	altro := mettiEvento(t, d, base.Add(-48*time.Hour), &fine, "Altro", nil)
	riga := mettiRiga(t, d, ev, 7, 3550, 22, "non_riscosso", ptr("Cliente Prova"), 0, base.Add(10*time.Minute))
	storno := mettiRiga(t, d, ev, 8, -3550, 22, "non_riscosso", ptr("Cliente Prova"), riga, base.Add(20*time.Minute))
	diAltro := mettiRiga(t, d, altro, 1, 500, 10, "pos", nil, 0, base.Add(-47*time.Hour))

	x, err := r.Ricevuta(ctx, ev, riga)
	if err != nil {
		t.Fatal(err)
	}
	if x.Negozio != nil {
		t.Errorf("senza profilo: %+v", x.Negozio)
	}
	if x.Evento.ID != ev || !x.Evento.Inizio.Equal(base) || x.Evento.Fine == nil || x.Riga.ID != riga || x.Riga.Numero != 7 ||
		x.Riga.Anno != 2026 || x.Riga.Lordo != 3550 || x.Riga.Imponibile != 2910 || x.Riga.IVA != 640 || x.Riga.Aliquota != 22 ||
		x.Riga.Pagamento != "non_riscosso" || x.Riga.Cliente == nil || *x.Riga.Cliente != "Cliente Prova" ||
		x.Riga.Descrizione != "Riga di prova 7" || !x.Riga.Il.Equal(base.Add(10*time.Minute)) || x.Riga.StornoDi != nil {
		t.Errorf("riga: %+v", x)
	}
	s, err := r.Ricevuta(ctx, ev, storno)
	if err != nil || s.Riga.ID != storno || s.Riga.Lordo != -3550 || s.Riga.StornoDi == nil || *s.Riga.StornoDi != riga {
		t.Errorf("storno: %+v %v", s, err)
	}
	for _, c := range [][2]int64{{ev, diAltro}, {altro, riga}, {ev, diAltro + 100}, {ev + 100, riga}, {0, riga}} {
		if _, err := r.Ricevuta(ctx, c[0], c[1]); !errors.Is(err, ErrRigaNonTrovata) {
			t.Errorf("evento %d riga %d: %v", c[0], c[1], err)
		}
	}
	mettiProfilo(t, r, "Bottega Sintetica", ptr("Via Inventata 1"), ptr("Cittàfinta"), ptr("00000000000"), nil)
	x, err = r.Ricevuta(ctx, ev, riga)
	if err != nil || x.Negozio == nil || x.Negozio.Nome != "Bottega Sintetica" || *x.Negozio.Indirizzo != "Via Inventata 1" ||
		*x.Negozio.Citta != "Cittàfinta" || *x.Negozio.PartitaIVA != "00000000000" || x.Negozio.CodiceFiscale != nil {
		t.Errorf("con il profilo: %+v %v", x.Negozio, err)
	}
}

// inventario: EME-15
// shop_name/1, address_line/1 e fiscal_line/1 della ricevuta: «Negozio» senza profilo o con il nome vuoto; «via -
// città» solo se c'è la via (la città sola non si stampa); «P.IVA <p.iva> · C.F. <c.f.>» solo con la partita IVA, con
// la partita IVA al posto del codice fiscale quando questo manca o è vuoto (le tre varianti).
func TestTestataRicevuta(t *testing.T) {
	vuoto := ""
	for _, c := range []struct {
		nome              string
		n                 *NegozioDocumenti
		testa, via, fisco string
	}{
		{"senza profilo", nil, "Negozio", "", ""},
		{"nome vuoto", &NegozioDocumenti{Citta: ptr("Cittàfinta")}, "Negozio", "", ""},
		{"solo il nome", &NegozioDocumenti{Nome: "Bottega"}, "Bottega", "", ""},
		{"via e città", &NegozioDocumenti{Nome: "B", Indirizzo: ptr("Via Uno 1"), Citta: ptr("Cittàfinta")}, "B", "Via Uno 1 - Cittàfinta", ""},
		{"via sola", &NegozioDocumenti{Nome: "B", Indirizzo: ptr("Via Uno 1"), Citta: &vuoto}, "B", "Via Uno 1", ""},
		{"via vuota", &NegozioDocumenti{Nome: "B", Indirizzo: &vuoto, Citta: ptr("Cittàfinta")}, "B", "", ""},
		{"p.iva senza c.f.", &NegozioDocumenti{Nome: "B", PartitaIVA: ptr("01234567890")}, "B", "", "P.IVA 01234567890 · C.F. 01234567890"},
		{"c.f. vuoto", &NegozioDocumenti{Nome: "B", PartitaIVA: ptr("01234567890"), CodiceFiscale: &vuoto}, "B", "", "P.IVA 01234567890 · C.F. 01234567890"},
		{"p.iva e c.f.", &NegozioDocumenti{Nome: "B", PartitaIVA: ptr("01234567890"), CodiceFiscale: ptr("SNTBTG00A01H501X")}, "B", "",
			"P.IVA 01234567890 · C.F. SNTBTG00A01H501X"},
		{"c.f. senza p.iva", &NegozioDocumenti{Nome: "B", CodiceFiscale: ptr("SNTBTG00A01H501X")}, "B", "", ""},
		{"p.iva vuota", &NegozioDocumenti{Nome: "B", PartitaIVA: &vuoto, CodiceFiscale: ptr("SNTBTG00A01H501X")}, "B", "", ""},
	} {
		if got := NomeNegozioDocumenti(c.n); got != c.testa {
			t.Errorf("%s: nome %q", c.nome, got)
		}
		if got := RigaIndirizzoDocumenti(c.n); got != c.via {
			t.Errorf("%s: via %q", c.nome, got)
		}
		if got := RigaFiscaleRicevuta(c.n); got != c.fisco {
			t.Errorf("%s: fisco %q", c.nome, got)
		}
	}
}

// inventario: EME-15
// receipt_filename/1: «ricevuta-em-AAAA-NNNN.pdf», il numero con gli zeri fino a 4 cifre (String.pad_leading/3: oltre
// le 4 cifre resta com'è).
func TestNomeRicevuta(t *testing.T) {
	for _, c := range []struct {
		anno   int
		numero int64
		nome   string
	}{
		{2026, 1, "ricevuta-em-2026-0001.pdf"}, {2026, 12, "ricevuta-em-2026-0012.pdf"}, {2025, 999, "ricevuta-em-2025-0999.pdf"},
		{2026, 9999, "ricevuta-em-2026-9999.pdf"}, {2026, 12345, "ricevuta-em-2026-12345.pdf"},
	} {
		if got := NomeRicevuta(c.anno, c.numero); got != c.nome {
			t.Errorf("%d/%d: %q", c.numero, c.anno, got)
		}
	}
}

// inventario: EME-15
// L'intestazione della ricevuta sta in un punto solo (TitoloRicevuta: è oggetto di una domanda al commercialista, un
// cambio deve essere di una riga): il testo dello standalone senza l'emoji «📋» (D-174), e l'avviso che la segue. Se
// cambia il titolo, questo test cambia con lui (e con lui la sezione della 186 in docs/SVILUPPO.md).
func TestTitoloRicevuta(t *testing.T) {
	if TitoloRicevuta != "Documento commerciale d'emergenza" {
		t.Errorf("titolo %q", TitoloRicevuta)
	}
	if AvvisoRicevuta != " — emesso ai sensi del Provv. AdE 28/10/2016, art. 2 c. 6. Il registratore telematico è temporaneamente "+
		"non disponibile. I corrispettivi verranno trasmessi a chiusura evento." {
		t.Errorf("avviso %q", AvvisoRicevuta)
	}
	if PiedeRicevuta != "Documento non fiscale. La ricevuta fiscale definitiva verrà trasmessa all'Agenzia delle Entrate alla "+
		"riapertura del registratore telematico." {
		t.Errorf("piede %q", PiedeRicevuta)
	}
}
