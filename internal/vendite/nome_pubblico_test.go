package vendite

import "testing"

// Il nome abbreviato della pagina pubblica della garanzia (slice 224, D-168/D-234). Tutti i nomi sono inventati.

// inventario: VEN-21
// AbbreviaNome: prima parola com'è scritta, di ogni parola che segue la prima lettera in maiuscolo col punto; spazi di
// ogni tipo, «,», «;», «/» e caratteri invisibili come separatori, NFC prima, lettere modificatrici (Lm) mai iniziali,
// parole senza lettere saltate, vuoto o soli separatori → "".
func TestAbbreviaNome(t *testing.T) {
	for _, c := range []struct{ nome, atteso string }{
		{"Mario Rossi", "Mario R."},
		{"Maria Grazia De Luca", "Maria G. D. L."},
		{"Anna-Maria Rossi", "Anna-Maria R."},
		{"Luca D'Angelo", "Luca D."},
		{"Èrica ölz", "Èrica Ö."},
		{"mario rossi", "mario R."},
		{"  Mario   Rossi  ", "Mario R."},
		{"Mario\tRossi\nBianchi", "Mario R. B."},
		{"Mario\u00a0Rossi", "Mario R."},
		{"Mario", "Mario"},
		{"  mario  ", "mario"},
		{"", ""},
		{"   ", ""},
		{"\t\n", ""},
		{"Mario 123 Rossi", "Mario R."},
		{"Mario (Rossi)", "Mario R."},
		{"Mario 'ölz", "Mario Ö."},
		{"Mario rossi-bianchi", "Mario R."},
		{"Acquirente Inventato", "Acquirente I."},
		{"Mario,Rossi", "Mario R."},
		{"Rossi; Mario", "Rossi M."},
		{"Mario/Rossi", "Mario R."},
		{"Mario\u200bRossi", "Mario R."},
		{"Mario\u200cRossi\u200dBianchi", "Mario R. B."},
		{"\ufeffMario\u2060Rossi", "Mario R."},
		{"Mario\u180eRossi", "Mario R."},
		{" , ; / ", ""},
		{"Mario e\u0301va", "Mario É."},
		{"Mario \u02bcRossi", "Mario R."},
		{"Mario \u02bc", "Mario"},
		{"Mario ǆuro", "Mario Ǆ."},
		{"Ra\ufb00aella Rossi", "Ra\ufb00aella R."},
		{"Mario Rossi.Bianchi", "Mario R."},
		{"M.Rossi Bianchi", "M.Rossi B."},
	} {
		if got := AbbreviaNome(c.nome); got != c.atteso {
			t.Errorf("AbbreviaNome(%q) = %q, atteso %q", c.nome, got, c.atteso)
		}
	}
}

// inventario: VEN-21, VEN-22, VEN-28
// Il nome abbreviato arriva da tutte le strade della proiezione pubblica: la pagina del token (/w/), la versione
// aggiornata (/w/…/current) e il vecchio QR del Flask (/g/) danno «Maria G. D. L.», mai il nome intero. La scheda interna
// e la revisione del PDF col QR tengono il nome intero (D-234: cambia solo la faccia pubblica).
func TestProiezionePubblicaNomeAbbreviato(t *testing.T) {
	const intero, breve = "Maria Grazia De Luca", "Maria G. D. L."
	p := conFlask(t)
	id := crea(t, p.v, minimo("buyer_display_name", "  "+intero+" "))
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	g, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("203.0.113.9"))
	if err != nil {
		t.Fatal(err)
	}
	c, err := p.v.VersioneCorrente(ctx, e.Token, pubblico("203.0.113.9"))
	if err != nil {
		t.Fatal(err)
	}
	f, err := p.v.PaginaGaranziaFlask(ctx, "4711", firmaFlask("4711", scad2100), scad2100, pubblico("203.0.113.9"))
	if err != nil {
		t.Fatal(err)
	}
	for strada, v := range map[string]PaginaGaranzia{"/w/": g, "/w/current": c, "/g/": f} {
		if v.AcquirenteNome != breve {
			t.Errorf("%s: acquirente %q, atteso %q", strada, v.AcquirenteNome, breve)
		}
	}
	s, err := p.v.Dettaglio(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Acquirente != intero {
		t.Errorf("scheda interna: acquirente %q, atteso il nome intero %q", s.Acquirente, intero)
	}
	ff := &faiFinto{}
	if _, err := p.documento(id, e.Revisione, e.Token, ff); err != nil {
		t.Fatal(err)
	}
	if len(ff.viste) != 1 || ff.viste[0].AcquirenteNome != intero {
		t.Errorf("PDF col QR: revisioni %+v, atteso il nome intero %q", ff.viste, intero)
	}
}
