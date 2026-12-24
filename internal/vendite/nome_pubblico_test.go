package vendite

import (
	"testing"
	"time"
)

// Il nome abbreviato della pagina pubblica della garanzia (slice 224, D-168/D-234; solo iniziali per le vendite
// importate dal vecchio programma, slice 235, D-237). Tutti i nomi sono inventati.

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
		{"Mario \u02bbRossi", "Mario R."},
	} {
		if got := AbbreviaNome(c.nome); got != c.atteso {
			t.Errorf("AbbreviaNome(%q) = %q, atteso %q", c.nome, got, c.atteso)
		}
	}
}

// inventario: VEN-21
// InizialiNome (D-237): l'iniziale di ogni parola, anche della prima, con le stesse parole e le stesse iniziali di
// AbbreviaNome; nessuna lettera → "".
func TestInizialiNome(t *testing.T) {
	for _, c := range []struct{ nome, atteso string }{
		{"Mario Rossi", "M. R."},
		{"Rossi Mario", "R. M."},
		{"Mario", "M."},
		{"Maria Grazia De Luca", "M. G. D. L."},
		{"mario rossi", "M. R."},
		{"  Mario   Rossi  ", "M. R."},
		{"Mario\tRossi\nBianchi", "M. R. B."},
		{"Mario\u00a0Rossi", "M. R."},
		{"Rossi,Mario", "R. M."},
		{"Rossi; Mario", "R. M."},
		{"Rossi/Mario", "R. M."},
		{"Mario\u200bRossi", "M. R."},
		{"Mario\u200cRossi\u200dBianchi", "M. R. B."},
		{"\ufeffMario\u2060Rossi", "M. R."},
		{"Mario\u180eRossi", "M. R."},
		{"e\u0301va Rossi", "É. R."},
		{"Èrica ölz", "È. Ö."},
		{"\u02bcMario \u02bcRossi", "M. R."},
		{"D'Angelo Luca", "D. L."},
		{"Anna-Maria Rossi-Bianchi", "A. R."},
		{"(Mario) 'rossi", "M. R."},
		{"M.Rossi Bianchi", "M. B."},
		{"\u02bbRossi Mario", "R. M."},
		{"王 小明", "王. 小."},
		{"ǆuro Rossi", "Ǆ. R."},
		{"123 Mario 456 Rossi", "M. R."},
		{"\u02bc Mario", "M."},
		{"123 456", ""},
		{"\u02bc", ""},
		{"-", ""},
		{" , ; / ", ""},
		{"   ", ""},
		{"", ""},
	} {
		if got := InizialiNome(c.nome); got != c.atteso {
			t.Errorf("InizialiNome(%q) = %q, atteso %q", c.nome, got, c.atteso)
		}
	}
}

// acquirentePubblico vuole che la pagina del token (/w/) e la sua versione aggiornata (/current) mostrino l'acquirente
// atteso.
func acquirentePubblico(t *testing.T, p provaFoto, caso, token, atteso string) {
	t.Helper()
	g, err := p.v.PaginaGaranzia(ctx, token, pubblico("203.0.113.9"))
	if err != nil || g.AcquirenteNome != atteso {
		t.Errorf("%s, /w/: %v, acquirente %q, atteso %q", caso, err, g.AcquirenteNome, atteso)
	}
	c, err := p.v.VersioneCorrente(ctx, token, pubblico("203.0.113.9"))
	if err != nil || c.AcquirenteNome != atteso {
		t.Errorf("%s, /current: %v, acquirente %q, atteso %q", caso, err, c.AcquirenteNome, atteso)
	}
}

// acquirenteFlask vuole che il vecchio QR /g/4711 mostri l'acquirente atteso.
func acquirenteFlask(t *testing.T, p provaFoto, caso, atteso string) {
	t.Helper()
	g, err := apriFlask(p, "4711", firmaFlask("4711", scad2100), scad2100, "203.0.113.9")
	if err != nil || g.AcquirenteNome != atteso {
		t.Errorf("%s, /g/: %v, acquirente %q, atteso %q", caso, err, g.AcquirenteNome, atteso)
	}
}

// nomeInteroDentro vuole il nome intero nella scheda interna e nella revisione del PDF col QR.
func nomeInteroDentro(t *testing.T, p provaFoto, caso string, id int64, e Emissione, intero string) {
	t.Helper()
	s, err := p.v.Dettaglio(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if s.Acquirente != intero {
		t.Errorf("%s, scheda interna: acquirente %q, atteso il nome intero %q", caso, s.Acquirente, intero)
	}
	ff := &faiFinto{}
	if _, err := p.documento(id, e.Revisione, e.Token, ff); err != nil {
		t.Fatal(err)
	}
	if len(ff.viste) != 1 || ff.viste[0].AcquirenteNome != intero {
		t.Errorf("%s, PDF col QR: revisioni %+v, atteso il nome intero %q", caso, ff.viste, intero)
	}
}

// inventario: VEN-21, VEN-22, VEN-28
// Il nome sulle strade della proiezione pubblica. Una vendita creata ed emessa qui (id_flask vuoto) dà «Maria G. D. L.»
// dalla pagina del token (/w/) e dalla versione aggiornata (/w/…/current), anche dopo una correzione (D-234). La stessa
// vendita con l'id del Flask (importata, D-237) dà «M. G. D. L.» da /w/, da /current e dal vecchio QR (/g/); con l'accesso
// storico spento /g/ è chiuso e le altre due danno ancora le iniziali. La scheda interna e la revisione del PDF col QR
// tengono sempre il nome intero.
func TestProiezionePubblicaNomeAbbreviato(t *testing.T) {
	const intero, breve, iniziali = "Maria Grazia De Luca", "Maria G. D. L.", "M. G. D. L."
	p := conFlask(t)
	id := crea(t, p.v, minimo("buyer_display_name", "  "+intero+" "))
	e := emetti(t, p.v, id)
	acquirentePubblico(t, p, "nata qui", e.Token, breve)
	nomeInteroDentro(t, p, "nata qui", id, e, intero)
	p.o.Sposta(time.Hour)
	e2 := correggi(t, p.v, id, minimo("buyer_display_name", intero, "item_description", "Anello corretto"))
	acquirentePubblico(t, p, "nata qui e corretta, revisione 1", e.Token, breve)
	acquirentePubblico(t, p, "nata qui e corretta, revisione 2", e2.Token, breve)

	// L'accesso storico spento senza l'id del Flask (lo schema lo ammette) non fa di una vendita un'importata.
	eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = ? WHERE id = ?`, istanteProva, id)
	acquirentePubblico(t, p, "nata qui, solo accesso spento", e2.Token, breve)
	eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = NULL WHERE id = ?`, id)

	collegaFlask(t, p, id, 4711)
	acquirentePubblico(t, p, "importata", e2.Token, iniziali)
	acquirenteFlask(t, p, "importata", iniziali)
	nomeInteroDentro(t, p, "importata", id, e2, intero)

	eseguiSQL(t, p.d, `UPDATE vendite SET accesso_flask_spento_il = ? WHERE id = ?`, istanteProva, id)
	if _, err := apriFlask(p, "4711", firmaFlask("4711", scad2100), scad2100, "203.0.113.9"); err == nil {
		t.Error("accesso storico spento: il vecchio QR apre")
	}
	acquirentePubblico(t, p, "accesso storico spento", e2.Token, iniziali)
}

// inventario: VEN-21, VEN-22, VEN-28
// Una vendita importata resta importata (D-237): corretta qui in un altro campo e poi nel nome, la pagina di ogni
// revisione, vecchia o nuova, la versione aggiornata e il vecchio QR danno solo le iniziali.
func TestProiezionePubblicaImportataCorretta(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo("buyer_display_name", "Rossi Mario"))
	e1 := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	acquirentePubblico(t, p, "revisione 1", e1.Token, "R. M.")

	p.o.Sposta(time.Hour)
	e2 := correggi(t, p.v, id, minimo("buyer_display_name", "Rossi Mario", "item_description", "Anello corretto"))
	acquirentePubblico(t, p, "altro campo, revisione 1", e1.Token, "R. M.")
	acquirentePubblico(t, p, "altro campo, revisione 2", e2.Token, "R. M.")
	acquirenteFlask(t, p, "altro campo", "R. M.")

	p.o.Sposta(time.Hour)
	e3 := correggi(t, p.v, id, minimo("buyer_display_name", "Luca Bianchi", "item_description", "Anello corretto"))
	for _, c := range []struct{ caso, token, pagina string }{
		{"nome corretto, revisione 1", e1.Token, "R. M."},
		{"nome corretto, revisione 2", e2.Token, "R. M."},
		{"nome corretto, revisione 3", e3.Token, "L. B."},
	} {
		g, err := p.v.PaginaGaranzia(ctx, c.token, pubblico("203.0.113.9"))
		if err != nil || g.AcquirenteNome != c.pagina {
			t.Errorf("%s, /w/: %v, acquirente %q, atteso %q", c.caso, err, g.AcquirenteNome, c.pagina)
		}
		v, err := p.v.VersioneCorrente(ctx, c.token, pubblico("203.0.113.9"))
		if err != nil || v.AcquirenteNome != "L. B." {
			t.Errorf("%s, /current: %v, acquirente %q, atteso «L. B.»", c.caso, err, v.AcquirenteNome)
		}
	}
	acquirenteFlask(t, p, "nome corretto", "L. B.")
	nomeInteroDentro(t, p, "nome corretto", id, e3, "Luca Bianchi")
}

// inventario: VEN-21, VEN-22, VEN-28
// Le iniziali di una vendita importata non dipendono dallo stato (D-237): resa, rimborsata, annullata o con la garanzia
// terminata, le tre strade danno sempre «R. M.».
func TestProiezionePubblicaImportataOgniStato(t *testing.T) {
	p := conFlask(t)
	id := crea(t, p.v, minimo("buyer_display_name", "Rossi Mario"))
	e := emetti(t, p.v, id)
	collegaFlask(t, p, id, 4711)
	for _, stato := range StatiChiusi() {
		if err := chiudiErr(p.v, id, stato, testo("2026-11-20"), testo("Motivo inventato")); err != nil {
			t.Fatal(err)
		}
		acquirentePubblico(t, p, stato, e.Token, "R. M.")
		acquirenteFlask(t, p, stato, "R. M.")
		if err := p.v.Riapri(ctx, id, testo("Riaperta"), chi); err != nil {
			t.Fatal(err)
		}
	}
	p.o.Sposta(800 * 24 * time.Hour) // dopo la fine della garanzia (24 mesi), prima della scadenza del link
	g, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("203.0.113.9"))
	if err != nil || g.StatoGaranzia != GaranziaTerminata {
		t.Fatalf("garanzia terminata: %v, stato %q", err, g.StatoGaranzia)
	}
	acquirentePubblico(t, p, "garanzia terminata", e.Token, "R. M.")
	acquirenteFlask(t, p, "garanzia terminata", "R. M.")
}
