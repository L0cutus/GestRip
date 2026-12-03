package vendite

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il registro delle vendite (slice 148), come sale_index_test.exs dello standalone a go-baseline. Tutti i dati sono
// inventati.

var ctx = context.Background()

const istanteProva = "2026-11-20T09:00:00.000000Z"

func prova(t *testing.T) (*Vendite, *db.DB) {
	t.Helper()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	o := clock.NuovoFinto(time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
	if _, err := d.Migra(ctx, o); err != nil {
		t.Fatal(err)
	}
	return Nuove(d, o), d
}

// vendita è una riga di prova: senza numero è una bozza, con il numero è emessa (o lo stato dato).
type vendita struct {
	data, canale, descrizione, acquirente, serie, stato string
	anno, numero                                        int64
	prezzoTesto                                         *string
	prezzo                                              *int64
	cestino                                             bool
}

// metti scrive la vendita e dà il suo id.
func metti(t *testing.T, d *db.DB, v vendita) int64 {
	t.Helper()
	if v.data == "" {
		v.data = "2026-10-15"
	}
	if v.canale == "" {
		v.canale = "eBay"
	}
	if v.descrizione == "" {
		v.descrizione = "Anello di prova"
	}
	if v.acquirente == "" {
		v.acquirente = "Acquirente Prova"
	}
	var anno, numero, emessa, chiusa, motivo, serie, cestino any
	stato := "draft"
	if v.numero != 0 {
		anno, numero, emessa, stato = v.anno, v.numero, istanteProva, "issued"
	}
	if v.stato != "" {
		stato = v.stato
	}
	if stato != "draft" && stato != "issued" {
		chiusa, motivo = "2026-11-01", "Motivo di prova"
	}
	if v.serie != "" {
		serie = v.serie
	}
	if v.cestino {
		cestino = istanteProva
	}
	r, err := d.Scrittura.ExecContext(ctx, `INSERT INTO vendite (data_vendita, canale, descrizione, numero_serie, prezzo_centesimi,
		prezzo_testo, acquirente_nome, stato, anno_documento, numero_documento, emessa_il, data_chiusura, motivo_chiusura,
		cancellata_il, creato_il, aggiornato_il) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		v.data, v.canale, v.descrizione, serie, v.prezzo, v.prezzoTesto, v.acquirente, stato, anno, numero, emessa, chiusa, motivo,
		cestino, istanteProva, istanteProva)
	if err != nil {
		t.Fatal(err)
	}
	id, err := r.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func registro(t *testing.T, v *Vendite, f Filtri) Registro {
	t.Helper()
	r, err := v.Registro(ctx, f)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func ids(r Registro) []int64 {
	var out []int64
	for _, x := range r.Righe {
		out = append(out, x.ID)
	}
	return out
}

func trovati(t *testing.T, v *Vendite, cerca string) []int64 {
	t.Helper()
	return ids(registro(t, v, Filtri{Cerca: cerca, Pagina: 1}))
}

// inventario: VEN-01
// Registro vuoto: nessuna riga, una pagina, totale zero.
func TestRegistroVuoto(t *testing.T) {
	v, _ := prova(t)
	r := registro(t, v, Filtri{Pagina: 1})
	if len(r.Righe) != 0 || r.Totale != 0 || r.Pagine != 1 || r.Filtri.Pagina != 1 {
		t.Errorf("registro vuoto = %+v", r)
	}
}

// inventario: VEN-01
// L'ordine di order_rows/1: le bozze davanti (fra loro dall'id più alto), poi anno e numero del documento a scendere;
// le vendite nel cestino non ci sono e non contano nel totale, bozze o emesse.
func TestRegistroOrdine(t *testing.T) {
	v, d := prova(t)
	e2025n9 := metti(t, d, vendita{anno: 2025, numero: 9})
	bozzaVecchia := metti(t, d, vendita{})
	e2026n2 := metti(t, d, vendita{anno: 2026, numero: 2, stato: "returned"})
	e2026n10 := metti(t, d, vendita{anno: 2026, numero: 10, data: "2026-01-02"})
	metti(t, d, vendita{anno: 2026, numero: 11, cestino: true, stato: "refunded"})
	bozzaNuova := metti(t, d, vendita{data: "2020-01-01"})
	e2026n1 := metti(t, d, vendita{anno: 2026, numero: 1, data: "2026-12-31"})
	r := registro(t, v, Filtri{Pagina: 1})
	atteso := []int64{bozzaNuova, bozzaVecchia, e2026n10, e2026n2, e2026n1, e2025n9}
	if !slices.Equal(ids(r), atteso) || r.Totale != 6 {
		t.Errorf("ordine = %v (totale %d), atteso %v (6)", ids(r), r.Totale, atteso)
	}
	// La riga porta quello che il registro mostra.
	x := r.Righe[2]
	if x.Codice() != "V-2026-0010" || x.DataVendita != "2026-01-02" || x.Stato != "issued" || x.Canale != "eBay" ||
		x.Descrizione != "Anello di prova" || x.Acquirente != "Acquirente Prova" || x.Prezzo() != "" {
		t.Errorf("riga = %+v", x)
	}
	if r.Righe[0].Codice() != "" || r.Righe[0].Stato != "draft" {
		t.Errorf("bozza = %+v", r.Righe[0])
	}
	// Anche nel cestino una bozza non c'è (lo schema lo permette, l'import potrebbe portarla).
	metti(t, d, vendita{cestino: true})
	if r := registro(t, v, Filtri{Pagina: 1}); r.Totale != 6 || len(r.Righe) != 6 {
		t.Errorf("con una bozza nel cestino: %v (totale %d)", ids(r), r.Totale)
	}
}

// inventario: VEN-01
// 30 righe per pagina; il totale conta tutta la selezione; una pagina oltre l'ultima è l'ultima, una pagina sotto la 1 è
// la 1.
func TestRegistroPagine(t *testing.T) {
	v, d := prova(t)
	var tutte []int64
	for i := 1; i <= 31; i++ {
		tutte = append(tutte, metti(t, d, vendita{anno: 2026, numero: int64(i)}))
	}
	metti(t, d, vendita{anno: 2026, numero: 99, cestino: true})
	slices.Reverse(tutte)
	prima := registro(t, v, Filtri{Pagina: 1})
	if prima.Totale != 31 || prima.Pagine != 2 || !slices.Equal(ids(prima), tutte[:30]) {
		t.Errorf("prima pagina: totale %d, pagine %d, %v", prima.Totale, prima.Pagine, ids(prima))
	}
	for _, p := range []int64{2, 3, 99} {
		r := registro(t, v, Filtri{Pagina: p})
		if r.Filtri.Pagina != 2 || !slices.Equal(ids(r), tutte[30:]) {
			t.Errorf("pagina %d: %d, %v", p, r.Filtri.Pagina, ids(r))
		}
	}
	for _, p := range []int64{0, -3} {
		if r := registro(t, v, Filtri{Pagina: p}); r.Filtri.Pagina != 1 || len(r.Righe) != 30 {
			t.Errorf("pagina %d: %d, %d righe", p, r.Filtri.Pagina, len(r.Righe))
		}
	}
	// Una selezione stretta ha le sue pagine.
	if r := registro(t, v, Filtri{Cerca: "V-2026-003", Pagina: 2}); r.Totale != 2 || r.Pagine != 1 || r.Filtri.Pagina != 1 {
		t.Errorf("selezione stretta: %+v", r)
	}
}

// inventario: VEN-02
// La ricerca: nome dell'acquirente, descrizione, matricola e codice stampato (solo con il numero), senza badare alle
// maiuscole; «%», «_» e «\» si cercano come scritti; le bozze non rispondono a «V-0-0000».
func TestRegistroRicerca(t *testing.T) {
	v, d := prova(t)
	anello := metti(t, d, vendita{anno: 2026, numero: 7, descrizione: "Anello con zaffiro", acquirente: "Mario Esempio", serie: "SN-77"})
	sconto := metti(t, d, vendita{anno: 2025, numero: 12345, descrizione: "Collana sconto 50% oro_bianco", acquirente: "Luisa Prova"})
	barra := metti(t, d, vendita{descrizione: `Ciondolo C:\vetrina`, acquirente: "Paolo Finto"})
	bozza := metti(t, d, vendita{descrizione: "Bracciale", acquirente: "Anna Inventata", serie: "SN-88"})
	metti(t, d, vendita{anno: 2026, numero: 8, descrizione: "Anello nel cestino", acquirente: "Mario Esempio", cestino: true})
	casi := []struct {
		cerca  string
		attese []int64
	}{
		{"mario", []int64{anello}},
		{"ZAFFIRO", []int64{anello}},
		{"sn-", []int64{bozza, anello}},
		{"V-2026-0007", []int64{anello}},
		{"v-2026-000", []int64{anello}},
		{"2026-0007", []int64{anello}},
		{"V-2025-12345", []int64{sconto}},
		{"V-0-0000", nil},
		{"V-0", nil},
		{"V-", []int64{anello, sconto}},
		{"50%", []int64{sconto}},
		{"%", []int64{sconto}},
		{"_", []int64{sconto}},
		{"oro_b", []int64{sconto}},
		{"a_ello", nil},
		{"An%llo", nil},
		{`C:\vetrina`, []int64{barra}},
		{`\`, []int64{barra}},
		{"nel cestino", nil},
		{"Inventata", []int64{bozza}},
	}
	for _, c := range casi {
		if got := trovati(t, v, c.cerca); !slices.Equal(got, c.attese) {
			t.Errorf("cerca %q = %v, attese %v", c.cerca, got, c.attese)
		}
	}
}

// inventario: VEN-02
// Stato e canale: un'uguaglianza esatta, quindi uno sconosciuto non trova niente; le date di vendita con gli estremi
// inclusi; tutti i filtri insieme in AND.
func TestRegistroFiltri(t *testing.T) {
	v, d := prova(t)
	bozza := metti(t, d, vendita{data: "2026-03-01", canale: "Vinted"})
	emessa := metti(t, d, vendita{anno: 2026, numero: 1, data: "2026-03-10", canale: "eBay"})
	reso := metti(t, d, vendita{anno: 2026, numero: 2, data: "2026-03-20", canale: "Etsy", stato: "returned"})
	metti(t, d, vendita{anno: 2026, numero: 3, data: "2026-03-15", canale: "eBay", stato: "returned", cestino: true})
	casi := []struct {
		nome   string
		f      Filtri
		attese []int64
	}{
		{"bozze", Filtri{Stato: "draft"}, []int64{bozza}},
		{"emesse", Filtri{Stato: "issued"}, []int64{emessa}},
		{"reso", Filtri{Stato: "returned"}, []int64{reso}},
		{"stato scritto in italiano", Filtri{Stato: "Bozza"}, nil},
		{"stato sconosciuto", Filtri{Stato: "xyz"}, nil},
		{"stato maiuscolo", Filtri{Stato: "DRAFT"}, nil},
		{"stato con il jolly", Filtri{Stato: "%"}, nil},
		{"canale con il jolly", Filtri{Canale: "%"}, nil},
		{"canale", Filtri{Canale: "eBay"}, []int64{emessa}},
		{"canale minuscolo", Filtri{Canale: "ebay"}, nil},
		{"dal, incluso", Filtri{DataDa: "2026-03-10"}, []int64{reso, emessa}},
		{"al, incluso", Filtri{DataA: "2026-03-10"}, []int64{bozza, emessa}},
		{"un giorno", Filtri{DataDa: "2026-03-20", DataA: "2026-03-20"}, []int64{reso}},
		{"estremi rovesciati", Filtri{DataDa: "2026-03-20", DataA: "2026-03-01"}, nil},
		{"insieme", Filtri{Canale: "Etsy", Stato: "returned", DataDa: "2026-03-01", Cerca: "anello"}, []int64{reso}},
		{"insieme, uno non torna", Filtri{Canale: "Etsy", Stato: "issued"}, nil},
	}
	for _, c := range casi {
		c.f.Pagina = 1
		r := registro(t, v, c.f)
		if !slices.Equal(ids(r), c.attese) || r.Totale != int64(len(c.attese)) {
			t.Errorf("%s: %v (totale %d), attese %v", c.nome, ids(r), r.Totale, c.attese)
		}
		if r.Filtri.Stato != c.f.Stato || r.Filtri.Canale != c.f.Canale || r.Filtri.DataDa != c.f.DataDa {
			t.Errorf("%s: filtri restituiti %+v", c.nome, r.Filtri)
		}
	}
}

// inventario: VEN-01
// Il codice (document_code/1), il prezzo (price_display/2), le etichette degli stati (status_label/1) e Attivi.
func TestCodicePrezzoEtichette(t *testing.T) {
	n := func(x int64) *int64 { return &x }
	s := func(x string) *string { return &x }
	codici := []struct {
		anno, numero *int64
		atteso       string
	}{
		{n(2026), n(1), "V-2026-0001"}, {n(2026), n(42), "V-2026-0042"}, {n(2026), n(9999), "V-2026-9999"},
		{n(2026), n(12345), "V-2026-12345"}, {nil, nil, ""}, {n(2026), nil, ""}, {nil, n(3), ""},
	}
	for _, c := range codici {
		if got := CodiceDocumento(c.anno, c.numero); got != c.atteso {
			t.Errorf("codice %v %v = %q, atteso %q", c.anno, c.numero, got, c.atteso)
		}
	}
	prezzi := []struct {
		testo  *string
		cent   *int64
		atteso string
	}{
		{nil, n(12050), "120,50 €"}, {nil, n(5), "0,05 €"}, {nil, n(0), "0,00 €"}, {nil, n(100), "1,00 €"},
		{s("150"), n(15000), "150 €"}, {s("1.200,00"), nil, "1.200,00 €"}, {s(""), n(990), "9,90 €"},
		{s(" "), nil, "  €"}, {nil, nil, ""}, {s(""), nil, ""}, {nil, n(-1), ""},
	}
	for _, c := range prezzi {
		if got := PrezzoDaMostrare(c.testo, c.cent); got != c.atteso {
			t.Errorf("prezzo %v %v = %q, atteso %q", c.testo, c.cent, got, c.atteso)
		}
	}
	var etichette []string
	for _, st := range Stati() {
		etichette = append(etichette, EtichettaStato(st))
	}
	if fmt.Sprint(etichette) != "[Bozza Emessa Reso Rimborsata Annullata]" || EtichettaStato("altro") != "altro" {
		t.Errorf("etichette = %v", etichette)
	}
	if fmt.Sprint(Canali()) != "[eBay Vinted Etsy Subito Sito Altro]" {
		t.Errorf("canali = %v", Canali())
	}
	for _, f := range []Filtri{{Cerca: "x"}, {Stato: "x"}, {Canale: "x"}, {DataDa: "2026-01-01"}, {DataA: "2026-01-01"}} {
		if !f.Attivi() {
			t.Errorf("%+v non attivo", f)
		}
	}
	if (Filtri{Pagina: 3}).Attivi() {
		t.Error("la sola pagina non è un filtro")
	}
}

// inventario: VEN-02
// ModelloRicerca: l'escape davanti a «\», «%» e «_», fra due «%», il resto com'è.
func TestModelloRicerca(t *testing.T) {
	for in, atteso := range map[string]string{"": "%%", "anello": "%anello%", "50%": `%50\%%`, "a_b": `%a\_b%`, `c:\x`: `%c:\\x%`,
		"è": "%è%"} {
		if got := ModelloRicerca(in); got != atteso {
			t.Errorf("ModelloRicerca(%q) = %q, atteso %q", in, got, atteso)
		}
	}
}
