package vendite

import (
	"testing"
	"time"
)

// Il lucchetto delle finestre della D-160 (voce 29 di docs/domande-aperte.md, slice 167), provato senza ganci nel codice
// di produzione (decisione del coordinatore nella 163): il test, dentro il pacchetto, prende lui la finestra di una
// pagina e ne tiene il lucchetto, come un'altra apertura che sta scrivendo la sua riga. L'apertura fatta partire intanto
// deve aspettare (non finisce finché il lucchetto è tenuto); poi il test segna la riga come scritta adesso e lascia il
// lucchetto: l'apertura vede la riga nella finestra e non ne scrive un'altra. Senza il lucchetto l'apertura finirebbe
// subito, con la sua riga. Da far girare anche con -race. Dati e firme inventati.

// tieniFinestra tiene il lucchetto di fin mentre apri gira in un'altra goroutine: apri non deve finire prima che il
// lucchetto sia lasciato. Poi segna la riga scritta adesso, lascia il lucchetto e dà l'errore di apri.
func tieniFinestra(t *testing.T, fin *finestraRiga, adesso time.Time, apri func() error) error {
	t.Helper()
	fin.mu.Lock()
	fatto := make(chan error, 1)
	go func() { fatto <- apri() }()
	select {
	case err := <-fatto:
		fin.mu.Unlock()
		t.Fatalf("l'apertura non ha aspettato il lucchetto della finestra: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	fin.scritta = adesso // come se l'altra apertura avesse appena scritto la riga
	fin.mu.Unlock()
	return <-fatto
}

// inventario: VEN-21
// La pagina /w/<token> (garanzia): l'apertura aspetta il lucchetto della finestra e, trovata la riga già scritta, non
// scrive sale.public_viewed. Senza il lucchetto (finestra di un altro indirizzo) la riga c'è.
func TestLucchettoFinestraGaranzia(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	e := emetti(t, p.v, crea(t, p.v, minimo()))
	adesso := p.o.Adesso()
	k := chiaveRigaGaranzia{impronta: string(ImprontaToken(e.Token)), ip: "192.0.2.41"}
	fin := p.v.righeGaranzia.prendi(k, adesso)
	err := tieniFinestra(t, fin, adesso, func() error {
		g, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("192.0.2.41"))
		if err == nil && g.Codice != "V-2026-0001" {
			t.Errorf("pagina: %q", g.Codice)
		}
		return err
	})
	p.v.righeGaranzia.lascia(fin)
	if err != nil {
		t.Fatal(err)
	}
	if got := righeGaranzia(t, p); len(got) != 0 {
		t.Errorf("riga scritta con la finestra già segnata: %q", got)
	}
	if _, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("192.0.2.42")); err != nil {
		t.Fatal(err)
	}
	if got := righeGaranzia(t, p); len(got) != 1 {
		t.Errorf("un altro indirizzo: %q", got)
	}
}

// inventario: VEN-28
// Il vecchio QR /g/<id> (righeFlask): lo stesso, con la finestra della vendita del Flask e dell'indirizzo; nessuna riga
// sale.legacy_public_viewed in più.
func TestLucchettoFinestraFlask(t *testing.T) {
	p := conFlask(t)
	id, _, _ := corretta(t, p)
	collegaFlask(t, p, id, 4711)
	adesso := p.o.Adesso()
	fin := p.v.righeFlask.prendi(chiaveRigaFlask{id: 4711, ip: "192.0.2.43"}, adesso)
	err := tieniFinestra(t, fin, adesso, func() error {
		_, err := apriFlask(p, "4711", firmaFlask("4711", scad2100), scad2100, "192.0.2.43")
		return err
	})
	p.v.righeFlask.lascia(fin)
	if err != nil {
		t.Fatal(err)
	}
	if got := righeFlask(t, p); len(got) != 0 {
		t.Errorf("riga scritta con la finestra già segnata: %q", got)
	}
	if _, err := apriFlask(p, "4711", firmaFlask("4711", scad2100), scad2100, "192.0.2.44"); err != nil {
		t.Fatal(err)
	}
	if got := righeFlask(t, p); len(got) != 1 {
		t.Errorf("un altro indirizzo: %q", got)
	}
}

// aperteInsieme tiene il lucchetto di fin con la riga non ancora scritta, fa partire n aperture, lascia il lucchetto e
// aspetta che finiscano tutte: le aperture passano una alla volta, e il lucchetto deve coprire insieme il controllo
// della finestra e la scrittura (la prima scrive, le altre vedono la riga). Con il lucchetto lasciato prima della
// scrittura le aperture leggono e scrivono «scritta» insieme: -race lo segnala, e senza -race può uscire più di una riga.
func aperteInsieme(t *testing.T, fin *finestraRiga, n int, apri func() error) {
	t.Helper()
	fin.mu.Lock()
	errori := make(chan error, n)
	for range n {
		go func() { errori <- apri() }()
	}
	time.Sleep(100 * time.Millisecond) // le aperture arrivano al lucchetto
	fin.mu.Unlock()
	for range n {
		if err := <-errori; err != nil {
			t.Error(err)
		}
	}
}

// inventario: VEN-21
// Seconda variante (revisione della 167): lucchetto tenuto con la riga non scritta e otto aperture in attesa; lasciato
// il lucchetto, una riga sola sale.public_viewed.
func TestLucchettoFinestraGaranziaUnaRiga(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	e := emetti(t, p.v, crea(t, p.v, minimo()))
	fin := p.v.righeGaranzia.prendi(chiaveRigaGaranzia{impronta: string(ImprontaToken(e.Token)), ip: "192.0.2.45"}, p.o.Adesso())
	aperteInsieme(t, fin, 8, func() error {
		_, err := p.v.PaginaGaranzia(ctx, e.Token, pubblico("192.0.2.45"))
		return err
	})
	p.v.righeGaranzia.lascia(fin)
	if got := righeGaranzia(t, p); len(got) != 1 {
		t.Errorf("righe: %q", got)
	}
}

// inventario: VEN-28
// Lo stesso per il vecchio QR /g/: una riga sola sale.legacy_public_viewed.
func TestLucchettoFinestraFlaskUnaRiga(t *testing.T) {
	p := conFlask(t)
	id, _, _ := corretta(t, p)
	collegaFlask(t, p, id, 4711)
	fin := p.v.righeFlask.prendi(chiaveRigaFlask{id: 4711, ip: "192.0.2.46"}, p.o.Adesso())
	aperteInsieme(t, fin, 8, func() error {
		_, err := apriFlask(p, "4711", firmaFlask("4711", scad2100), scad2100, "192.0.2.46")
		return err
	})
	p.v.righeFlask.lascia(fin)
	if got := righeFlask(t, p); len(got) != 1 {
		t.Errorf("righe: %q", got)
	}
}
