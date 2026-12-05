package buste

import (
	"database/sql"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il cestino delle vendite (slice 158, VEN-18 spostamento, pagina e ripristino), come Trash.discard(:sale, …),
// Trash.restore(:sale, …), discarded(:sale) e l'evento trash di SalesLive dello standalone a go-baseline. Dati inventati.
// Le letture delle vendite dopo lo spostamento (registro, scheda, foto, PDF, revoca, chiusura, correzione) le prova
// internal/vendite (cestino_test.go), che può importare questo pacchetto.

// venditaProva scrive una vendita inventata nello stato dato: «draft» senza numero, le altre con il numero del 2025.
func venditaProva(t *testing.T, d *db.DB, stato, descrizione, acquirente string, numero int64) int64 {
	t.Helper()
	var anno, n, emessa, chiusa, motivo any
	if stato != StatoVenditaBozza {
		anno, n, emessa = 2025, numero, "2025-03-15T09:00:00.000000Z"
	}
	if stato != StatoVenditaBozza && stato != "issued" {
		chiusa, motivo = "2025-04-01", "Motivo inventato"
	}
	r, err := d.Scrittura.Exec(`INSERT INTO vendite (data_vendita, canale, descrizione, prezzo_centesimi, acquirente_nome, stato,
		anno_documento, numero_documento, emessa_il, data_chiusura, motivo_chiusura, note_interne, creato_il, aggiornato_il)
		VALUES ('2025-03-15', 'Etsy', ?, 15000, ?, ?, ?, ?, ?, ?, ?, 'Nota interna inventata', '2025-03-15T09:00:00.000000Z',
		'2025-03-15T09:00:00.000000Z')`, descrizione, acquirente, stato, anno, n, emessa, chiusa, motivo)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := r.LastInsertId()
	return id
}

// rigaVendita è la riga intera della vendita, colonna per colonna.
func rigaVendita(t *testing.T, d *db.DB, id int64) map[string]any {
	t.Helper()
	rr, err := d.Lettura.Query(`SELECT * FROM vendite WHERE id = ?`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rr.Close() }()
	cc, _ := rr.Columns()
	if !rr.Next() {
		t.Fatalf("vendita %d assente", id)
	}
	vv := make([]any, len(cc))
	pp := make([]any, len(cc))
	for i := range vv {
		pp[i] = &vv[i]
	}
	if err := rr.Scan(pp...); err != nil {
		t.Fatal(err)
	}
	m := map[string]any{}
	for i, c := range cc {
		m[c] = vv[i]
	}
	return m
}

// tutteLeVendite sono tutte le righe delle vendite e quante righe d'audit ci sono: un rifiuto non deve cambiare niente.
func tutteLeVendite(t *testing.T, d *db.DB) []map[string]any {
	t.Helper()
	var out []map[string]any
	rr, err := d.Lettura.Query(`SELECT id FROM vendite ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for rr.Next() {
		var id int64
		if err := rr.Scan(&id); err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	_ = rr.Close()
	for _, id := range ids {
		out = append(out, rigaVendita(t, d, id))
	}
	return append(out, map[string]any{"audit": conta(t, d, `SELECT count(*) FROM eventi_audit`)})
}

// inventario: VEN-18
// Lo spostamento di un'emessa e di una chiusa: tocca solo cancellata_il e aggiornato_il (adesso), scrive sale.trashed
// (risorsa sale, l'id, esito ok, dati {}, attore e ip), e la vendita compare nel cestino con l'articolo come etichetta,
// l'acquirente come dettaglio, lo stato salvato e il numero del documento. I rifiuti: una bozza (ErrVenditaInBozza), una
// già nel cestino, che non c'è, l'id 0 o negativo (ErrVenditaNonCestinabile); niente cambia e niente audit.
func TestSpostaVenditaNelCestino(t *testing.T) {
	b, d, o := prova(t)
	emessa := venditaProva(t, d, "issued", "Anello inventato 158", "Acquirente Uno", 7)
	chiusa := venditaProva(t, d, "refunded", "Spilla inventata 158", "Acquirente Due", 8)
	bozza := venditaProva(t, d, StatoVenditaBozza, "Bozza inventata 158", "Acquirente Tre", 0)
	adesso := time.Date(2026, 11, 2, 9, 30, 0, 123456000, time.UTC)
	o.Imposta(adesso)
	for _, id := range []int64{emessa, chiusa} {
		prima := rigaVendita(t, d, id)
		if err := b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
			t.Fatalf("%d: %v", id, err)
		}
		dopo := rigaVendita(t, d, id)
		if dopo["cancellata_il"] != adesso.Format(db.FormatoIstante) || dopo["aggiornato_il"] != adesso.Format(db.FormatoIstante) {
			t.Errorf("%d: segni %v %v", id, dopo["cancellata_il"], dopo["aggiornato_il"])
		}
		delete(prima, "cancellata_il")
		delete(prima, "aggiornato_il")
		delete(dopo, "cancellata_il")
		delete(dopo, "aggiornato_il")
		if !reflect.DeepEqual(prima, dopo) {
			t.Errorf("%d: cambiato altro\nprima %v\ndopo  %v", id, prima, dopo)
		}
		if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed' AND attore = ? AND ip = ? AND risorsa = 'sale'
			AND id_risorsa = ? AND esito = 'ok' AND dati = '{}'`, chi.Attore, chi.IP, itoa(id)); n != 1 {
			t.Errorf("%d: sale.trashed %d", id, n)
		}
	}
	c := leggiCestino(t, b)
	if len(c.Voci) != 2 {
		t.Fatalf("voci %+v", c.Voci)
	}
	sette, otto := int64(7), int64(8)
	anno := int64(2025)
	for i, atteso := range []VoceCestino{
		{Famiglia: FamigliaVendite, ID: emessa, CancellataIl: adesso, Etichetta: "Anello inventato 158", Dettaglio: "Acquirente Uno",
			Stato: "issued", GiorniRimasti: 30, AnnoDocumento: &anno, NumeroDocumento: &sette},
		{Famiglia: FamigliaVendite, ID: chiusa, CancellataIl: adesso, Etichetta: "Spilla inventata 158", Dettaglio: "Acquirente Due",
			Stato: "refunded", GiorniRimasti: 30, AnnoDocumento: &anno, NumeroDocumento: &otto},
	} {
		if !reflect.DeepEqual(c.Voci[i], atteso) {
			t.Errorf("voce %d: %+v, attesa %+v", i, c.Voci[i], atteso)
		}
	}
	f := tutteLeVendite(t, d)
	o.Imposta(adesso.Add(time.Hour))
	if err := b.SpostaVenditaNelCestino(ctx, bozza, chi); !errors.Is(err, ErrVenditaInBozza) {
		t.Errorf("bozza: %v", err)
	}
	for _, id := range []int64{emessa, chiusa, 0, -1, bozza + 100} {
		if err := b.SpostaVenditaNelCestino(ctx, id, chi); !errors.Is(err, ErrVenditaNonCestinabile) {
			t.Errorf("%d: %v", id, err)
		}
	}
	if !reflect.DeepEqual(f, tutteLeVendite(t, d)) {
		t.Error("un rifiuto ha cambiato qualcosa")
	}
}

// inventario: VEN-18
// Una bozza nel cestino (solo un dato importato o scritto a mano) è ErrVenditaNonCestinabile, non ErrVenditaInBozza:
// la lettura del rifiuto ha il filtro del cestino.
func TestSpostaVenditaNelCestinoBozzaGiaButtata(t *testing.T) {
	b, d, _ := prova(t)
	bozza := venditaProva(t, d, StatoVenditaBozza, "Bozza buttata 158", "Acquirente", 0)
	esegui(t, d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, bozza)
	if err := b.SpostaVenditaNelCestino(ctx, bozza, chi); !errors.Is(err, ErrVenditaNonCestinabile) {
		t.Errorf("bozza nel cestino: %v", err)
	}
}

// inventario: VEN-18, VEN-32
// Tutto o niente: senza autore, con l'audit che non si scrive o un errore prima del commit la vendita resta fuori dal
// cestino, senza righe sale.trashed.
func TestSpostaVenditaNelCestinoTuttoONiente(t *testing.T) {
	b, d, _ := prova(t)
	id := venditaProva(t, d, "issued", "Anello 158", "Acquirente", 1)
	fuori := func(cosa string) {
		t.Helper()
		if valore(t, d, `SELECT cancellata_il FROM vendite WHERE id = ?`, id) != nil ||
			conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed'`) != 0 {
			t.Errorf("%s: scritto a metà", cosa)
		}
	}
	if err := b.SpostaVenditaNelCestino(ctx, id, audit.Contesto{}); err == nil || errors.Is(err, ErrVenditaNonCestinabile) {
		t.Errorf("senza autore: %v", err)
	}
	fuori("senza autore")
	esegui(t, d, `CREATE TRIGGER niente_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.trashed' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if err := b.SpostaVenditaNelCestino(ctx, id, chi); err == nil {
		t.Error("audit guasto senza errore")
	}
	fuori("audit guasto")
	esegui(t, d, `DROP TRIGGER niente_audit`)
	guasto := errors.New("guasto prima del commit")
	b.primaDelCommit = func(*sql.Tx) error { return guasto }
	if err := b.SpostaVenditaNelCestino(ctx, id, chi); !errors.Is(err, guasto) {
		t.Errorf("prima del commit: %v", err)
	}
	fuori("prima del commit")
	b.primaDelCommit = nil
	if err := b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
		t.Errorf("dopo: %v", err)
	}
}

// inventario: VEN-18
// Il ripristino di una vendita (Trash.restore(:sale, …)): solo cancellata_il a NULL e aggiornato_il adesso, anche oltre
// la finestra; sale.restored con risorsa sale; la vendita esce dal cestino. Una vendita fuori dal cestino, che non c'è o
// l'id d'una busta: ErrNonNelCestino e niente scritto. Il ripristino della famiglia sbagliata non prende la riga dell'altra.
func TestRipristinaVenditaDalCestino(t *testing.T) {
	b, d, o := prova(t)
	o.Imposta(time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	id := venditaProva(t, d, "returned", "Collana 158", "Acquirente", 3)
	altra := venditaProva(t, d, "issued", "Altra 158", "Acquirente", 4)
	prima := rigaVendita(t, d, id)
	if err := b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	adesso := time.Date(2026, 12, 20, 9, 30, 0, 654321000, time.UTC)
	o.Imposta(adesso)
	if g := leggiCestino(t, b).Voci[0].GiorniRimasti; g != 0 {
		t.Errorf("giorni %d", g)
	}
	f := tutteLeVendite(t, d)
	if err := b.RipristinaDalCestino(ctx, FamigliaBuste, id, chi); !errors.Is(err, ErrNonNelCestino) {
		t.Errorf("famiglia delle buste: %v", err)
	}
	if !reflect.DeepEqual(f, tutteLeVendite(t, d)) {
		t.Error("il ripristino delle buste ha toccato la vendita")
	}
	pc := chi
	pc.Attore = "banco@esempio.test"
	if err := b.RipristinaDalCestino(ctx, FamigliaVendite, id, pc); err != nil {
		t.Fatalf("ripristino: %v", err)
	}
	dopo := rigaVendita(t, d, id)
	if dopo["cancellata_il"] != nil || dopo["aggiornato_il"] != adesso.Format(db.FormatoIstante) {
		t.Errorf("segni: %v %v", dopo["cancellata_il"], dopo["aggiornato_il"])
	}
	delete(prima, "aggiornato_il")
	delete(dopo, "aggiornato_il")
	if !reflect.DeepEqual(prima, dopo) {
		t.Errorf("la vendita non è tornata com'era:\nprima %v\ndopo  %v", prima, dopo)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored' AND attore = ? AND risorsa = 'sale'
		AND id_risorsa = ? AND esito = 'ok' AND dati = '{}' AND ip = ?`, pc.Attore, itoa(id), pc.IP); n != 1 {
		t.Errorf("sale.restored: %d righe", n)
	}
	if v := leggiCestino(t, b).Voci; len(v) != 0 {
		t.Errorf("ancora nel cestino: %+v", v)
	}
	busta := crea(t, b, modulo())
	if _, err := b.SpostaNelCestino(ctx, busta.ID, chi); err != nil {
		t.Fatal(err)
	}
	f = tutteLeVendite(t, d)
	for _, x := range []int64{id, altra, 0, -1, altra + 100, busta.ID} {
		if err := b.RipristinaDalCestino(ctx, FamigliaVendite, x, chi); !errors.Is(err, ErrNonNelCestino) {
			t.Errorf("%d: %v", x, err)
		}
	}
	if !reflect.DeepEqual(f, tutteLeVendite(t, d)) || valore(t, d, `SELECT cancellata_il FROM buste WHERE id = ?`, busta.ID) == nil {
		t.Error("un rifiuto ha cambiato qualcosa")
	}
}

// inventario: VEN-18, VEN-32
// Tutto o niente del ripristino di una vendita: senza autore, con l'audit che non si scrive o un errore prima del commit
// la vendita resta nel cestino con la sua data, senza righe sale.restored.
func TestRipristinaVenditaTuttoONiente(t *testing.T) {
	b, d, _ := prova(t)
	id := venditaProva(t, d, "issued", "Anello 158", "Acquirente", 1)
	if err := b.SpostaVenditaNelCestino(ctx, id, chi); err != nil {
		t.Fatal(err)
	}
	quando := valore(t, d, `SELECT cancellata_il FROM vendite WHERE id = ?`, id)
	resta := func(cosa string) {
		t.Helper()
		if valore(t, d, `SELECT cancellata_il FROM vendite WHERE id = ?`, id) != quando ||
			conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored'`) != 0 {
			t.Errorf("%s: ripristinata a metà", cosa)
		}
	}
	if err := b.RipristinaDalCestino(ctx, FamigliaVendite, id, audit.Contesto{}); err == nil || errors.Is(err, ErrNonNelCestino) {
		t.Errorf("senza autore: %v", err)
	}
	resta("senza autore")
	esegui(t, d, `CREATE TRIGGER niente_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.restored' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if err := b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi); err == nil {
		t.Error("audit guasto senza errore")
	}
	resta("audit guasto")
	esegui(t, d, `DROP TRIGGER niente_audit`)
	guasto := errors.New("guasto prima del commit")
	b.primaDelCommit = func(*sql.Tx) error { return guasto }
	if err := b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi); !errors.Is(err, guasto) {
		t.Errorf("prima del commit: %v", err)
	}
	resta("prima del commit")
}

// inventario: VEN-18
// Buste e vendite in un solo cestino (Trash.list/1): ordinate insieme sulla data del cestino, dalla più recente.
func TestCestinoBusteEVenditeInsieme(t *testing.T) {
	b, d, o := prova(t)
	busta := crea(t, b, con(modulo(), func(a *Accettazione) { a.CodiceQR = "QR-158" }))
	vecchia := venditaProva(t, d, "issued", "Vecchia 158", "Acquirente", 1)
	nuova := venditaProva(t, d, "annulled", "Nuova 158", "Acquirente", 2)
	o.Imposta(time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC))
	if err := b.SpostaVenditaNelCestino(ctx, vecchia, chi); err != nil {
		t.Fatal(err)
	}
	o.Imposta(time.Date(2026, 11, 2, 9, 0, 0, 0, time.UTC))
	if _, err := b.SpostaNelCestino(ctx, busta.ID, chi); err != nil {
		t.Fatal(err)
	}
	o.Imposta(time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
	if err := b.SpostaVenditaNelCestino(ctx, nuova, chi); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range leggiCestino(t, b).Voci {
		got = append(got, string(v.Famiglia)+":"+itoa(v.ID))
	}
	if want := []string{"sale:" + itoa(nuova), "repair:" + itoa(busta.ID), "sale:" + itoa(vecchia)}; !reflect.DeepEqual(got, want) {
		t.Errorf("ordine %v, atteso %v", got, want)
	}
}

// inventario: VEN-18
// Concorrenza: dieci spostamenti insieme della stessa vendita, uno solo riesce (la scrittura condizionata decide) e c'è
// una sola riga sale.trashed; uno spostamento e un ripristino insieme, ripetuti, lasciano sempre un database coerente: la
// vendita è nel cestino se e solo se l'ultimo che è riuscito è lo spostamento, e le righe d'audit sono quante le riuscite.
// Da lanciare anche con -race.
func TestCestinoVenditeConcorrenza(t *testing.T) {
	b, d, _ := prova(t)
	id := venditaProva(t, d, "issued", "Anello concorrente 158", "Acquirente", 1)
	const n = 10
	var (
		wg    sync.WaitGroup
		mu    sync.Mutex
		esiti []error
	)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := b.SpostaVenditaNelCestino(ctx, id, chi)
			mu.Lock()
			esiti = append(esiti, err)
			mu.Unlock()
		}()
	}
	wg.Wait()
	riuscite := 0
	for _, err := range esiti {
		switch {
		case err == nil:
			riuscite++
		case !errors.Is(err, ErrVenditaNonCestinabile):
			t.Errorf("errore inatteso: %v", err)
		}
	}
	if riuscite != 1 || conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed'`) != 1 {
		t.Fatalf("spostamenti insieme: %d riusciti, %d righe", riuscite, conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed'`))
	}
	if err := b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi); err != nil {
		t.Fatal(err)
	}
	cestinate, ripristinate := 1, 1
	for range 20 {
		var sp, ri error
		wg.Add(2)
		go func() { defer wg.Done(); sp = b.SpostaVenditaNelCestino(ctx, id, chi) }()
		go func() { defer wg.Done(); ri = b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi) }()
		wg.Wait()
		if sp != nil && !errors.Is(sp, ErrVenditaNonCestinabile) || ri != nil && !errors.Is(ri, ErrNonNelCestino) {
			t.Fatalf("errori inattesi: %v %v", sp, ri)
		}
		if sp == nil {
			cestinate++
		}
		if ri == nil {
			ripristinate++
		}
		nel := valore(t, d, `SELECT cancellata_il FROM vendite WHERE id = ?`, id) != nil
		// Partendo fuori dal cestino: lo spostamento riesce sempre (il ripristino prima non trova niente), e se dopo riesce
		// anche il ripristino la vendita è di nuovo fuori.
		if sp != nil || nel == (ri == nil) {
			t.Fatalf("stato incoerente: spostamento %v, ripristino %v, nel cestino %v", sp, ri, nel)
		}
		if nel {
			if err := b.RipristinaDalCestino(ctx, FamigliaVendite, id, chi); err != nil {
				t.Fatal(err)
			}
			ripristinate++
		}
	}
	if conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed'`) != cestinate ||
		conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored'`) != ripristinate {
		t.Errorf("audit: %d/%d spostamenti, %d/%d ripristini", conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.trashed'`),
			cestinate, conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.restored'`), ripristinate)
	}
}
