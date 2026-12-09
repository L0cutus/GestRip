package emergenza

import (
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"
)

func p(s string) *string { return &s }

// scorporoDiRiferimento è split/2 dello standalone con gli interi senza limite (math/big): div/2 e rem/2 troncano
// verso zero, la metà va lontano da zero.
func scorporoDiRiferimento(lordo int64, aliquota int) (int64, int64) {
	if aliquota == 0 {
		return lordo, 0
	}
	n := new(big.Int).Mul(big.NewInt(lordo), big.NewInt(100))
	d := big.NewInt(int64(100 + aliquota))
	q, r := new(big.Int).QuoRem(n, d, new(big.Int))
	doppio := new(big.Int).Mul(new(big.Int).Abs(r), big.NewInt(2))
	if r.Sign() != 0 && doppio.Cmp(d) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return q.Int64(), lordo - q.Int64()
}

// inventario: EME-06
// Lo scorporo dell'IVA in centesimi: tutti gli esempi di «Entry.split/2» e di «create_entry/4 arithmetic» dello
// standalone, le metà esatte (al 4% i soli lordi con resto metà sono 13, 39, 65… e i loro negativi; al 22% e al 10% non
// esistono), il resto appena sotto la metà, 1 centesimo, il massimo int64 e il suo negativo (lo storno della riga più
// grande), senza overflow.
func TestScorpora(t *testing.T) {
	casi := []struct {
		lordo           int64
		aliquota        int
		imponibile, iva int64
	}{
		// Entry.split/2
		{1220, 22, 1000, 220},
		{10_000, 22, 8197, 1803},
		{10_000, 10, 9091, 909},
		{10_000, 4, 9615, 385},
		{10_000, 0, 10_000, 0},
		{1, 22, 1, 0},
		{13, 4, 13, 0},
		{-1220, 22, -1000, -220},
		{-13, 4, -13, 0},
		// create_entry/4 arithmetic: 12.20, 100.00, 40.00 esente
		{4000, 0, 4000, 0},
		// metà esatte lontano da zero
		{39, 4, 38, 1},
		{-39, 4, -38, -1},
		{65, 4, 63, 2},
		{-65, 4, -63, -2},
		// sotto la metà si tiene il quoziente, sopra si sale
		{2, 22, 2, 0},
		{3, 22, 2, 1},
		{-3, 22, -2, -1},
		{1, 4, 1, 0},
		{-1, 22, -1, 0},
		{1, 0, 1, 0},
		{0, 22, 0, 0},
		// massimo int64: lordo × 100 esce dai 64 bit
		{math.MaxInt64, 22, 7560141013815390006, 1663231023039385801},
		{math.MaxInt64, 10, 8384883669867978006, 838488366986797801},
		{math.MaxInt64, 4, 8868626958514207507, 354745078340568300},
		{math.MaxInt64, 0, math.MaxInt64, 0},
		{-math.MaxInt64, 22, -7560141013815390006, -1663231023039385801},
		{-math.MaxInt64, 4, -8868626958514207507, -354745078340568300},
	}
	for _, c := range casi {
		imp, iva := Scorpora(c.lordo, c.aliquota)
		if imp != c.imponibile || iva != c.iva {
			t.Errorf("Scorpora(%d, %d) = %d, %d; atteso %d, %d", c.lordo, c.aliquota, imp, iva, c.imponibile, c.iva)
		}
	}
	// Lo standalone: per 1..400 e ogni aliquota le due metà fanno il lordo. Qui anche i negativi (lo storno è il
	// negativo esatto) e il confronto con la regola scritta con gli interi senza limite.
	for _, a := range []int{0, 4, 10, 22} {
		for g := int64(-400); g <= 400; g++ {
			imp, iva := Scorpora(g, a)
			if imp+iva != g {
				t.Fatalf("Scorpora(%d, %d): %d + %d ≠ lordo", g, a, imp, iva)
			}
			if ri, rv := scorporoDiRiferimento(g, a); ri != imp || rv != iva {
				t.Fatalf("Scorpora(%d, %d) = %d, %d; riferimento %d, %d", g, a, imp, iva, ri, rv)
			}
			if ni, nv := Scorpora(-g, a); ni != -imp || nv != -iva {
				t.Fatalf("Scorpora(%d, %d) non è il negativo di Scorpora(%d, %d)", -g, a, g, a)
			}
		}
		for _, g := range []int64{math.MaxInt64, math.MaxInt64 - 1, math.MaxInt64 / 100, math.MaxInt64/100 + 1, 1 << 62, math.MinInt64 + 1, math.MinInt64} {
			imp, iva := Scorpora(g, a)
			if ri, rv := scorporoDiRiferimento(g, a); ri != imp || rv != iva {
				t.Fatalf("Scorpora(%d, %d) = %d, %d; riferimento %d, %d", g, a, imp, iva, ri, rv)
			}
		}
	}
}

// inventario: EME-05
// L'importo scritto: gli esempi dei test dello standalone («12.20», «100.00», «40.00», «8,50» e «8.50», «12,20»,
// «1.00», «5,00» validi; «0», «0,00», «-5.00», «da definire», «1.234», «» e «zero» rifiutati) più i casi limite: la
// virgola o il punto con una o due cifre, gli zeri davanti, 20 byte sì e 21 no, il massimo int64 sì e un centesimo
// in più no, niente segno, spazi, migliaia o cifre non ASCII. Zero passa la forma e cade dopo, sul campo dei centesimi
// (validate_number di gross_cents), con il messaggio di Ecto.
func TestLeggiImporto(t *testing.T) {
	validi := map[string]int64{
		"12.20": 1220, "100.00": 10_000, "40.00": 4000, "8,50": 850, "8.50": 850, "12,20": 1220, "1.00": 100,
		"5,00": 500, "2.00": 200, "10.00": 1000,
		"0,5": 50, "0.5": 50, "5": 500, "007": 700, "0,01": 1, "0.01": 1, "1,1": 110,
		"00000000000000000001": 100,
		"92233720368547758.07": math.MaxInt64,
		"92233720368547758,07": math.MaxInt64,
		"92233720368547758,0":  9223372036854775800,
	}
	for testo, atteso := range validi {
		c, err := LeggiImporto(testo)
		if err != nil || c != atteso {
			t.Errorf("LeggiImporto(%q) = %d, %v; atteso %d", testo, c, err, atteso)
		}
	}
	nonValidi := []string{
		"-5.00", "da definire", "1.234", "zero", "1.234,56", "1,234", "12,", "12.", ",5", ".50", "+5", "-0", " 12",
		"12 ", "1 234", "12.2.3", "12,345", "1e3", "١٢", "１２", "12,2０", "0x10", "12€", "€12",
		"000000000000000000001", "0092233720368547758,0", "92233720368547758.08", "92233720368547759",
		"99999999999999999999", "9223372036854775807",
	}
	for _, testo := range nonValidi {
		if c, err := LeggiImporto(testo); err == nil || err.Campo != CampoImporto || err.Messaggio != MsgImportoNonValido || c != 0 {
			t.Errorf("LeggiImporto(%q) = %d, %v; atteso «%s» su %s", testo, c, err, MsgImportoNonValido, CampoImporto)
		}
	}
	for _, testo := range []string{"", "   ", "\t\n "} {
		if c, err := LeggiImporto(testo); err == nil || err.Campo != CampoImporto || err.Messaggio != MsgImportoObbligatorio || c != 0 {
			t.Errorf("LeggiImporto(%q) = %d, %v; atteso «%s»", testo, c, err, MsgImportoObbligatorio)
		}
	}
	for _, testo := range []string{"0", "0,00", "0.0", "00", "00000000000000000000"} {
		if c, err := LeggiImporto(testo); err == nil || err.Campo != CampoCentesimi || err.Messaggio != MsgImportoNonPositivo || c != 0 {
			t.Errorf("LeggiImporto(%q) = %d, %v; atteso «%s» su %s", testo, c, err, MsgImportoNonPositivo, CampoCentesimi)
		}
	}
	if (&Errore{Campo: "x", Messaggio: "y"}).Error() == "" {
		t.Error("Errore senza testo")
	}
}

// inventario: EME-05
// Aliquote e pagamenti: esattamente quelli del modulo dello standalone, con le etichette, nell'ordine del modulo; il
// campo che non arriva prende il predefinito (22, contanti); un altro valore, anche forgiato, è «Valore non ammesso.»;
// un'aliquota che non è un intero (cast_integer di Ecto: meno di 32 byte, segno e zeri davanti ammessi) è «Valore non
// valido.»; vuoto o di soli spazi Unicode il cast di Ecto 3.14.2 dà il predefinito dello struct (22, contanti), come
// un campo che non arriva.
func TestAliquoteEPagamenti(t *testing.T) {
	if got, want := Aliquote(), []Aliquota{{22, "22%"}, {10, "10%"}, {4, "4%"}, {0, "0% / Esente"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Aliquote() = %v", got)
	}
	if got, want := Pagamenti(), []Pagamento{{"contanti", "Contanti"}, {"pos", "POS"}, {"bonifico", "Bonifico"}, {"non_riscosso", "Non riscosso"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("Pagamenti() = %v", got)
	}
	aliquote := []struct {
		testo    *string
		aliquota int
		msg      string
	}{
		{nil, 22, ""}, {p("22"), 22, ""}, {p("10"), 10, ""}, {p("4"), 4, ""}, {p("0"), 0, ""},
		{p("+22"), 22, ""}, {p("022"), 22, ""}, {p("-0"), 0, ""},
		{p("7"), 0, MsgValoreNonAmmesso}, {p("-22"), 0, MsgValoreNonAmmesso}, {p("100"), 0, MsgValoreNonAmmesso},
		{p("99999999999999999999999"), 0, MsgValoreNonAmmesso}, {p(""), 22, ""},
		{p("   "), 22, ""}, {p("\u00a0\u3000\u2028"), 22, ""},
		{p("7.5"), 0, MsgValoreNonValido}, {p("abc"), 0, MsgValoreNonValido}, {p(" 22"), 0, MsgValoreNonValido},
		{p("22%"), 0, MsgValoreNonValido}, {p(strings.Repeat("0", 30) + "22"), 0, MsgValoreNonValido},
		{p(strings.Repeat("0", 29) + "22"), 22, ""},
	}
	for _, c := range aliquote {
		a, err := LeggiAliquota(c.testo)
		switch {
		case c.msg == "" && (err != nil || a != c.aliquota):
			t.Errorf("LeggiAliquota(%v) = %d, %v; atteso %d", deref(c.testo), a, err, c.aliquota)
		case c.msg != "" && (err == nil || err.Messaggio != c.msg || err.Campo != CampoAliquota):
			t.Errorf("LeggiAliquota(%v) = %d, %v; atteso «%s»", deref(c.testo), a, err, c.msg)
		}
	}
	pagamenti := []struct {
		testo     *string
		pagamento string
	}{
		{nil, "contanti"}, {p("contanti"), "contanti"}, {p("pos"), "pos"}, {p("bonifico"), "bonifico"},
		{p("non_riscosso"), "non_riscosso"},
		{p("assegno"), ""}, {p("carta"), ""}, {p("POS"), ""}, {p(" pos"), ""}, {p(""), "contanti"}, {p("   "), "contanti"},
		{p("\t\u00a0\u3000\u2028"), "contanti"},
		{p("non riscosso"), ""},
	}
	for _, c := range pagamenti {
		v, err := LeggiPagamento(c.testo)
		switch {
		case c.pagamento != "" && (err != nil || v != c.pagamento):
			t.Errorf("LeggiPagamento(%v) = %q, %v", deref(c.testo), v, err)
		case c.pagamento == "" && (err == nil || err.Messaggio != MsgValoreNonAmmesso || err.Campo != CampoPagamento):
			t.Errorf("LeggiPagamento(%v) = %q, %v; atteso «%s»", deref(c.testo), v, err, MsgValoreNonAmmesso)
		}
	}
	for v, e := range map[string]string{"contanti": "Contanti", "pos": "POS", "bonifico": "Bonifico", "non_riscosso": "Non riscosso", "carta": "carta"} {
		if got := EtichettaPagamento(v); got != e {
			t.Errorf("EtichettaPagamento(%q) = %q; atteso %q", v, got, e)
		}
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// grafemiLunghi è un testo di n grafemi di due rune ciascuno (e con l'accento combinante): 255 grafemi sono 510 rune e
// 765 byte, così un conteggio in rune o in byte lo rifiuterebbe.
func grafemiLunghi(n int) string { return strings.Repeat("é", n) }

// inventario: EME-05, EME-06
// La riga libera: il modulo di prova dello standalone (Cinturino, 12.20) dà 12,20 al 22% → 10,00 + 2,20 in contanti;
// la descrizione è obbligatoria (vuota, di soli spazi o assente: «Campo obbligatorio.»), ripulita, fino a 255 grafemi;
// il cliente vuoto o di spazi è nessuno, quello scritto è ripulito, fino a 255 grafemi; gli errori di più campi
// arrivano insieme, ognuno sul suo campo, e una riga rifiutata non ha lo scorporo.
func TestLeggiRiga(t *testing.T) {
	riga := func(m ModuloRiga) ModuloRiga {
		if m.Descrizione == nil {
			m.Descrizione = p("Cinturino")
		}
		if m.Importo == nil {
			m.Importo = p("12.20")
		}
		return m
	}
	r, rif := LeggiRiga(riga(ModuloRiga{}))
	if rif != nil || r != (Riga{Descrizione: "Cinturino", Lordo: 1220, Aliquota: 22, Imponibile: 1000, IVA: 220, Pagamento: "contanti"}) {
		t.Fatalf("riga di prova = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Importo: p("100.00")}))
	if rif != nil || r.Lordo != 10_000 || r.Imponibile != 8197 || r.IVA != 1803 {
		t.Errorf("100.00 = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Importo: p("40.00"), Aliquota: p("0")}))
	if rif != nil || r.Aliquota != 0 || r.Imponibile != 4000 || r.IVA != 0 {
		t.Errorf("40.00 esente = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Pagamento: p("pos"), Aliquota: p("10"), Importo: p("8,50")}))
	if rif != nil || r.Pagamento != "pos" || r.Aliquota != 10 || r.Lordo != 850 || r.Imponibile != 773 || r.IVA != 77 {
		t.Errorf("8,50 al 10%% = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Descrizione: p("  Cinturino \t"), Cliente: p("  ")}))
	if rif != nil || r.Descrizione != "Cinturino" || r.Cliente != nil {
		t.Errorf("descrizione ripulita e cliente vuoto = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Cliente: p(" Ada Rossi ")}))
	if rif != nil || r.Cliente == nil || *r.Cliente != "Ada Rossi" {
		t.Errorf("cliente = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Cliente: p("")}))
	if rif != nil || r.Cliente != nil {
		t.Errorf("cliente vuoto = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(riga(ModuloRiga{Descrizione: p(" " + grafemiLunghi(255) + " "), Cliente: p(grafemiLunghi(255))}))
	if rif != nil || r.Descrizione != grafemiLunghi(255) || *r.Cliente != grafemiLunghi(255) {
		t.Errorf("255 grafemi = %v", rif)
	}
	rifiuti := []struct {
		m      ModuloRiga
		errori map[string]string
	}{
		{ModuloRiga{Descrizione: p(""), Importo: p("12.20")}, map[string]string{CampoDescrizione: MsgObbligatorio}},
		{ModuloRiga{Descrizione: p("   "), Importo: p("12.20")}, map[string]string{CampoDescrizione: MsgObbligatorio}},
		{ModuloRiga{Importo: p("10.00")}, map[string]string{CampoDescrizione: MsgObbligatorio}},
		{ModuloRiga{Descrizione: p("Cinturino")}, map[string]string{CampoImporto: MsgImportoObbligatorio}},
		{riga(ModuloRiga{Importo: p("0")}), map[string]string{CampoCentesimi: MsgImportoNonPositivo}},
		{riga(ModuloRiga{Importo: p("-5.00")}), map[string]string{CampoImporto: MsgImportoNonValido}},
		{riga(ModuloRiga{Aliquota: p("7")}), map[string]string{CampoAliquota: MsgValoreNonAmmesso}},
		{riga(ModuloRiga{Pagamento: p("assegno")}), map[string]string{CampoPagamento: MsgValoreNonAmmesso}},
		{riga(ModuloRiga{Descrizione: p(grafemiLunghi(256))}), map[string]string{CampoDescrizione: MsgTroppoLungo(255)}},
		{riga(ModuloRiga{Cliente: p(grafemiLunghi(256))}), map[string]string{CampoCliente: MsgTroppoLungo(255)}},
		{ModuloRiga{Descrizione: p(" "), Importo: p("zero"), Aliquota: p("7"), Pagamento: p("carta"), Cliente: p(strings.Repeat("a", 256))},
			map[string]string{CampoDescrizione: MsgObbligatorio, CampoImporto: MsgImportoNonValido, CampoAliquota: MsgValoreNonAmmesso,
				CampoPagamento: MsgValoreNonAmmesso, CampoCliente: MsgTroppoLungo(255)}},
	}
	for _, c := range rifiuti {
		r, rif := LeggiRiga(c.m)
		if rif == nil || !reflect.DeepEqual(rif.Errori, c.errori) || r != (Riga{}) {
			t.Errorf("LeggiRiga(%+v) = %+v, %v; attesi %v", c.m, r, rif, c.errori)
		}
	}
	if (&RigaRifiutata{}).Error() == "" {
		t.Error("RigaRifiutata senza testo")
	}
}

// inventario: EME-05
// L'evento e lo storno. Evento: motivo ripulito, vuoto, di spazi o assente → «Registratore telematico non
// disponibile» (D-178; lo standalone «Billy non disponibile»); matricola vuota o di spazi = nessuna, quella scritta
// ripulita; tutti e due fino a 255 grafemi. Storno: motivo ripulito e obbligatorio («Serve un motivo per lo storno.»),
// fino a 255 **byte** («Motivo dello storno troppo lungo.»): 128 «é» sono 128 grafemi ma 256 byte.
func TestEventoEStorno(t *testing.T) {
	if MotivoPredefinito != "Registratore telematico non disponibile" {
		t.Errorf("MotivoPredefinito = %q", MotivoPredefinito)
	}
	eventi := []struct {
		motivo, matricola *string
		eMotivo           string
		eMatricola        *string
	}{
		{p("Guasto"), p("BY-9"), "Guasto", p("BY-9")},
		{p("   "), nil, MotivoPredefinito, nil},
		{nil, nil, MotivoPredefinito, nil},
		{p(""), p(""), MotivoPredefinito, nil},
		{p(" Guasto "), p("   "), "Guasto", nil},
		{nil, p("  BY-9  "), MotivoPredefinito, p("BY-9")},
		{p(grafemiLunghi(255)), p(grafemiLunghi(255)), grafemiLunghi(255), p(grafemiLunghi(255))},
	}
	for _, c := range eventi {
		e, rif := LeggiEvento(c.motivo, c.matricola)
		if rif != nil || e.Motivo != c.eMotivo || !reflect.DeepEqual(e.Matricola, c.eMatricola) {
			t.Errorf("LeggiEvento(%v, %v) = %+v, %v", deref(c.motivo), deref(c.matricola), e, rif)
		}
	}
	e, rif := LeggiEvento(p(grafemiLunghi(256)), p(" "+grafemiLunghi(256)))
	if rif == nil || !reflect.DeepEqual(rif.Errori, map[string]string{CampoMotivo: MsgTroppoLungo(255), CampoMatricola: MsgTroppoLungo(255)}) || e != (Evento{}) {
		t.Errorf("evento di 256 grafemi = %+v, %v", e, rif)
	}

	storni := []struct {
		motivo *string
		atteso string
		msg    string
	}{
		{p("Importo sbagliato"), "Importo sbagliato", ""},
		{p("  x \n"), "x", ""},
		{p(strings.Repeat("a", 255)), strings.Repeat("a", 255), ""},
		{p(" " + strings.Repeat("a", 255) + " "), strings.Repeat("a", 255), ""},
		{p(strings.Repeat("é", 127) + "a"), strings.Repeat("é", 127) + "a", ""},
		{nil, "", MsgMotivoStornoMancante},
		{p(""), "", MsgMotivoStornoMancante},
		{p(" \t "), "", MsgMotivoStornoMancante},
		{p(strings.Repeat("a", 256)), "", MsgMotivoStornoLungo},
		{p(strings.Repeat("é", 128)), "", MsgMotivoStornoLungo},
	}
	for _, c := range storni {
		m, err := LeggiMotivoStorno(c.motivo)
		switch {
		case c.msg == "" && (err != nil || m != c.atteso):
			t.Errorf("LeggiMotivoStorno(%q) = %q, %v", deref(c.motivo), m, err)
		case c.msg != "" && (err == nil || err.Error() != c.msg || m != ""):
			t.Errorf("LeggiMotivoStorno(%q) = %q, %v; atteso «%s»", deref(c.motivo), m, err, c.msg)
		}
	}
}

// inventario: EME-23
// Gli importi: con la virgola per le pagine (gli esempi di «Entry.euros/1»: 12,20, 0,05, 0,00, -12,20) e con il punto
// per documenti e CSV (EmergencyDocuments.amount/1: 12.20, 10.00, 2.20, -12.20); niente separatore delle migliaia,
// sempre due decimali, il meno solo davanti; i 64 bit interi, anche il minimo.
func TestFormatiImporto(t *testing.T) {
	casi := []struct {
		c           int64
		euro, punto string
	}{
		{1220, "12,20", "12.20"},
		{5, "0,05", "0.05"},
		{0, "0,00", "0.00"},
		{-1220, "-12,20", "-12.20"},
		{1000, "10,00", "10.00"},
		{220, "2,20", "2.20"},
		{-5, "-0,05", "-0.05"},
		{-100, "-1,00", "-1.00"},
		{123_456_789, "1234567,89", "1234567.89"},
		{math.MaxInt64, "92233720368547758,07", "92233720368547758.07"},
		{-math.MaxInt64, "-92233720368547758,07", "-92233720368547758.07"},
		{math.MinInt64, "-92233720368547758,08", "-92233720368547758.08"},
	}
	for _, c := range casi {
		if got := Euro(c.c); got != c.euro {
			t.Errorf("Euro(%d) = %q; atteso %q", c.c, got, c.euro)
		}
		if got := Importo(c.c); got != c.punto {
			t.Errorf("Importo(%d) = %q; atteso %q", c.c, got, c.punto)
		}
	}
}

// inventario: EME-23
// Date e ore sempre nel fuso di Roma, con gli istanti dei test dello standalone: le pagine e i PDF «gg/mm/aaaa hh:mm»
// (09:07 UTC di marzo → 10:07; 22:30 UTC di luglio → 00:30 del giorno dopo; 23:30 UTC del 15 gennaio → 16/01 00:30),
// l'ora della riga «hh:mm», il CSV «aaaa-mm-gg», «hh:mm:ss» e «aaaa-mm-gg hh:mm:ss» (22:30:15 UTC del 15 luglio →
// 2026-07-16, 00:30:15); l'anno del documento è quello di Roma (Clock.today/1), anche a Capodanno.
func TestFormatiData(t *testing.T) {
	u := func(s string) time.Time {
		v, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	timbri := map[string]string{
		"2026-03-04T09:07:00Z":        "04/03/2026 10:07",
		"2026-07-15T08:05:00Z":        "15/07/2026 10:05",
		"2026-07-15T22:30:00Z":        "16/07/2026 00:30",
		"2026-01-15T23:30:00.000001Z": "16/01/2026 00:30",
		"2026-01-15T08:05:00Z":        "15/01/2026 09:05",
		"2026-07-16T06:00:00Z":        "16/07/2026 08:00",
		"2026-07-15T21:59:00Z":        "15/07/2026 23:59",
	}
	for s, atteso := range timbri {
		if got := Timbro(u(s)); got != atteso {
			t.Errorf("Timbro(%s) = %q; atteso %q", s, got, atteso)
		}
	}
	if got := Ora(u("2026-07-15T22:30:00Z")); got != "00:30" {
		t.Errorf("Ora = %q", got)
	}
	if got := Ora(u("2026-01-15T09:05:59Z")); got != "10:05" {
		t.Errorf("Ora d'inverno = %q", got)
	}
	csv := u("2026-07-15T22:30:15.123456Z")
	if DataCSV(csv) != "2026-07-16" || OraCSV(csv) != "00:30:15" || IstanteCSV(csv) != "2026-07-16 00:30:15" {
		t.Errorf("CSV = %q %q %q", DataCSV(csv), OraCSV(csv), IstanteCSV(csv))
	}
	anni := map[string]int{
		"2026-12-31T22:59:59Z": 2026, // 23:59:59 a Roma
		"2026-12-31T23:00:00Z": 2027, // mezzanotte a Roma, ancora il 2026 in UTC
		"2027-06-30T22:30:00Z": 2027,
	}
	for s, atteso := range anni {
		if got := AnnoDocumento(u(s)); got != atteso {
			t.Errorf("AnnoDocumento(%s) = %d; atteso %d", s, got, atteso)
		}
	}
}

// inventario: EME-06
// Un'aliquota negativa non ha clausola in Entry.split/2 (FunctionClauseError): qui si ferma con un panico, mai un
// conto con un divisore sotto 100.
func TestScorporaAliquotaNegativa(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("Scorpora(100, -1) non si è fermato")
		}
	}()
	Scorpora(100, -1)
}

// inventario: EME-05, EME-23
// I messaggi scritti per esteso, non con le costanti: un refuso in una costante cade qui. Sono i testi di
// entry.ex, emergency_live.ex e del catalogo it dello standalone, e il motivo predefinito della D-178.
func TestMessaggiLetterali(t *testing.T) {
	_, e := LeggiImporto("")
	_, e2 := LeggiImporto("x")
	_, e3 := LeggiImporto("0")
	_, e4 := LeggiAliquota(p("7"))
	_, e5 := LeggiAliquota(p("x"))
	_, e6 := LeggiPagamento(p("x"))
	_, e7 := LeggiMotivoStorno(p(" "))
	_, e8 := LeggiMotivoStorno(p(strings.Repeat("a", 256)))
	_, rr := LeggiRiga(ModuloRiga{Descrizione: p(" "), Importo: p("1"), Cliente: p(grafemiLunghi(256))})
	ev, _ := LeggiEvento(nil, nil)
	attesi := []struct{ got, want string }{
		{e.Messaggio, "Importo obbligatorio."}, {e.Campo, "gross_euros"},
		{e2.Messaggio, "Importo non valido."},
		{e3.Messaggio, "Deve essere maggiore di 0."}, {e3.Campo, "gross_cents"},
		{e4.Messaggio, "Valore non ammesso."}, {e4.Campo, "vat_rate_percent"},
		{e5.Messaggio, "Valore non valido."},
		{e6.Messaggio, "Valore non ammesso."}, {e6.Campo, "payment_method"},
		{e7.Messaggio, "Serve un motivo per lo storno."},
		{e8.Messaggio, "Motivo dello storno troppo lungo."},
		{rr.Errori["description"], "Campo obbligatorio."},
		{rr.Errori["customer_name"], "Troppo lungo (massimo 255 caratteri)."},
		{ev.Motivo, "Registratore telematico non disponibile"},
	}
	for _, a := range attesi {
		if a.got != a.want {
			t.Errorf("%q; atteso %q", a.got, a.want)
		}
	}
	_, rev := LeggiEvento(p(grafemiLunghi(256)), p(grafemiLunghi(256)))
	if rev.Errori["reason"] != "Troppo lungo (massimo 255 caratteri)." || rev.Errori["recorder_serial"] != "Troppo lungo (massimo 255 caratteri)." {
		t.Errorf("evento: %v", rev.Errori)
	}
}

// inventario: EME-05
// Gli spazi ai bordi sono tutti quelli Unicode (String.trim/1): lo spazio non separabile U+00A0, lo spazio ideografico
// U+3000 e il separatore di riga U+2028 si tolgono da descrizione, cliente, motivo e matricola dell'evento e motivo
// dello storno; un testo fatto solo di loro è vuoto. Nel mezzo restano.
func TestSpaziUnicode(t *testing.T) {
	const bordo = " 　 "
	r, rif := LeggiRiga(ModuloRiga{Descrizione: p(bordo + "Cintu rino" + bordo), Importo: p("1"), Cliente: p(bordo + "Ada" + bordo)})
	if rif != nil || r.Descrizione != "Cintu rino" || r.Cliente == nil || *r.Cliente != "Ada" {
		t.Errorf("riga = %+v, %v", r, rif)
	}
	r, rif = LeggiRiga(ModuloRiga{Descrizione: p("Cinturino"), Importo: p("1"), Cliente: p(bordo)})
	if rif != nil || r.Cliente != nil {
		t.Errorf("cliente di soli spazi Unicode = %+v, %v", r, rif)
	}
	if _, rif = LeggiRiga(ModuloRiga{Descrizione: p(bordo), Importo: p("1")}); rif == nil || rif.Errori[CampoDescrizione] != "Campo obbligatorio." {
		t.Errorf("descrizione di soli spazi Unicode = %v", rif)
	}
	if _, err := LeggiImporto(bordo); err == nil || err.Messaggio != "Importo obbligatorio." {
		t.Errorf("importo di soli spazi Unicode = %v", err)
	}
	if _, err := LeggiImporto(" 12"); err == nil || err.Messaggio != "Importo non valido." {
		t.Errorf("importo con lo spazio non separabile = %v", err)
	}
	e, rif := LeggiEvento(p(bordo), p(bordo+"BY-9"+bordo))
	if rif != nil || e.Motivo != MotivoPredefinito || e.Matricola == nil || *e.Matricola != "BY-9" {
		t.Errorf("evento = %+v, %v", e, rif)
	}
	if m, err := LeggiMotivoStorno(p(bordo + "Importo sbagliato" + bordo)); err != nil || m != "Importo sbagliato" {
		t.Errorf("motivo dello storno = %q, %v", m, err)
	}
	if _, err := LeggiMotivoStorno(p(bordo)); err == nil || err.Messaggio != "Serve un motivo per lo storno." {
		t.Errorf("motivo dello storno di soli spazi Unicode = %v", err)
	}
	// 255 byte dopo il trim: i bordi (8 byte) non contano.
	if _, err := LeggiMotivoStorno(p(bordo + strings.Repeat("a", 255) + bordo)); err != nil {
		t.Errorf("motivo di 255 byte con i bordi = %v", err)
	}
}
