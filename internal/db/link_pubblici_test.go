package db

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

// inventario: OPS-05
// La migrazione 0031 (slice 198, D-189 e D-190) su un database che ha già lotti e buste: i codici in chiaro dei lotti
// diventano la loro impronta SHA-256 (la stessa di ImprontaEsadecimale, così i link già mandati valgono ancora), le
// date nuove sono NULL e la versione dei link dell'artigiano è 0.
func TestMigrazioneLinkPubblici(t *testing.T) {
	d, _ := apriProva(t)
	ctx := context.Background()
	o := orologio()
	tutte, err := fs.Sub(migrazioniProdotto, "migrazioni")
	if err != nil {
		t.Fatal(err)
	}
	prima := fstest.MapFS{}
	voci, err := fs.ReadDir(tutte, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range voci {
		if v.Name() >= "0031" {
			continue
		}
		b, err := fs.ReadFile(tutte, v.Name())
		if err != nil {
			t.Fatal(err)
		}
		prima[v.Name()] = &fstest.MapFile{Data: b}
	}
	if _, err := d.migraDa(ctx, prima, o); err != nil {
		t.Fatal(err)
	}
	const istante = "2026-10-01T09:00:00.000000Z"
	for _, q := range []string{
		`INSERT INTO oreficerie (id, nome) VALUES (2, 'Oreficeria Sintetica')`,
		`INSERT INTO lotti_avviso (id, oreficeria_id, token, inviato_il, creato_il, aggiornato_il) VALUES (1, 2, 'codice-sintetico-uno', '` + istante + `', '` + istante + `', '` + istante + `')`,
		`INSERT INTO lotti_avviso (id, oreficeria_id, token, creato_il, aggiornato_il) VALUES (2, 2, 'disabled-import-2', '` + istante + `', '` + istante + `')`,
		`INSERT INTO messaggi_in_uscita (id, canale, destinatario, indirizzo, testo, stato, prossimo_tentativo_il, accodato_il, accettato_il)
			VALUES (1, 'whatsapp', 'oreficeria', '390000000', 'Dettagli: https://negozio.example/lotto/AbC_123-xyz e https://negozio.example/lotto/Zz9', 'accepted', '` + istante + `', '` + istante + `', '` + istante + `')`,
		`INSERT INTO messaggi_in_uscita (id, canale, destinatario, indirizzo, testo, stato, prossimo_tentativo_il, accodato_il, accettato_il)
			VALUES (2, 'whatsapp', 'customer', '390000001', 'Link: https://negozio.example/r/AbC123 e /lotto/ vuoto', 'accepted', '` + istante + `', '` + istante + `', '` + istante + `')`,
	} {
		if _, err := d.Scrittura.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	fatte, err := d.migraDa(ctx, tutte, o)
	if err != nil || len(fatte) == 0 || fatte[0] != 31 {
		t.Fatalf("0031: %v %v", fatte, err)
	}
	righe, err := d.Lettura.Query(`SELECT id, hash_token, link_inviato_il IS NULL AND link_spento_il IS NULL FROM lotti_avviso ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer righe.Close()
	attese := map[int64]string{1: ImprontaEsadecimale("codice-sintetico-uno"), 2: ImprontaEsadecimale("disabled-import-2")}
	n := 0
	for righe.Next() {
		var id int64
		var h string
		var nulle bool
		if err := righe.Scan(&id, &h, &nulle); err != nil {
			t.Fatal(err)
		}
		if h != attese[id] || !nulle || len(h) != 64 || strings.Contains(h, "codice") {
			t.Errorf("lotto %d: %q %v", id, h, nulle)
		}
		n++
	}
	if n != 2 {
		t.Fatalf("lotti: %d", n)
	}
	// D-189 (giro di correzioni della 198): il codice del lotto non resta in chiaro nei testi degli invii registrati;
	// il link /r/ del cliente e un «/lotto/» senza codice restano com'erano.
	for id, atteso := range map[int64]string{
		1: "Dettagli: https://negozio.example/lotto/… e https://negozio.example/lotto/…",
		2: "Link: https://negozio.example/r/AbC123 e /lotto/ vuoto",
	} {
		var testo string
		if err := d.Lettura.QueryRow(`SELECT testo FROM messaggi_in_uscita WHERE id = ?`, id).Scan(&testo); err != nil {
			t.Fatal(err)
		}
		if testo != atteso || testo != MascheraLinkLotto(testoPrima(id)) {
			t.Errorf("messaggio %d: %q", id, testo)
		}
	}
	// L'impronta della funzione SQL è quella di Go; NULL resta NULL.
	var h string
	var nullo *string
	if err := d.Lettura.QueryRow(`SELECT gestrip_sha256_esadecimale('abc'), gestrip_sha256_esadecimale(NULL)`).Scan(&h, &nullo); err != nil {
		t.Fatal(err)
	}
	if h != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" || h != ImprontaEsadecimale("abc") || nullo != nil {
		t.Fatalf("impronta: %q %v", h, nullo)
	}
}

// testoPrima è il testo dei messaggi di TestMigrazioneLinkPubblici prima della migrazione.
func testoPrima(id int64) string {
	return map[int64]string{1: "Dettagli: https://negozio.example/lotto/AbC_123-xyz e https://negozio.example/lotto/Zz9",
		2: "Link: https://negozio.example/r/AbC123 e /lotto/ vuoto"}[id]
}
