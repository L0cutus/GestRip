package web

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/L0cutus/gestrip/internal/media"
)

// L'eliminazione definitiva di una vendita dalla pagina del cestino (slice 159, VEN-18, D-138), come l'evento purge di
// TrashLive dello standalone a go-baseline con la famiglia "sale": lo stesso pulsante, la stessa rotta e gli stessi
// messaggi delle buste (140), la domanda con la frase della D-138. L'orologio della prova è fermo al 22/11/2026 09:00 UTC;
// il cestinamento e i backup sono nel passato vero (ottobre e novembre 2026). Dati inventati.

// inventario: VEN-18, ACC-05
// Il pulsante solo per il titolare e solo a finestra scaduta, con la domanda della D-138; i moduli falsi: senza CSRF o con
// un CSRF falso il 403, senza accesso il login, il dipendente con il suo token vero e confirm=1 a / con «Operazione
// riservata al titolare.»; il titolare senza backup «Serve un backup verificato dopo il cestinamento.» (il rifiuto del
// piano), con la finestra non scaduta «La finestra non è ancora scaduta.», senza conferma o con un id che non c'è la pagina
// senza messaggi. Niente si tocca. Poi, con il backup, la riuscita: «Eliminato definitivamente.», la riga sparita, la
// vendita con revisioni, foto, sigilli e revoche via, il file in coda e cancellato, sale.purged con l'impronta e l'ora del
// backup; nessun permesso rimasto; un secondo invio non fa niente. Un permesso rimasto (D-157) dà il messaggio provvisorio
// del guasto (slice 159, revisione B1) e la riga fissa nel registro.
func TestCestinoVenditaElimina(t *testing.T) {
	p := facciaConCestinoVendite(t)
	cartella := media.CartellaDi(p.d.Percorso())
	chiavetta := filepath.Join(t.TempDir(), "chiavetta")
	for _, c := range []string{cartella, chiavetta} {
		if err := os.MkdirAll(c, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	a := media.Nuovo(cartella)
	p.b.ConPulizia(media.NuovaPulizia(p.d, a, nil))
	k, err := a.Salva([]byte("foto inventata 159"))
	if err != nil {
		t.Fatal(err)
	}
	id := p.vendita(t, "2026-10-15", "eBay", "Anello inventato 159", "Acquirente Uno", "", 2026, 7, nil, true)
	nuova := p.vendita(t, "2026-10-16", "eBay", "Spilla inventata 159", "Acquirente Due", "", 2026, 8, nil, true)
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, cestinataScaduta, id)
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, cestinataIeri, nuova)
	r1 := p.revisioneConToken(t, id, 1, tokenProva1, k)
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'Inventato', '2026-11-01T10:00:00.000000Z')`, r1)
	eseguiSQL(t, p.d, `INSERT INTO revisioni_vendite (vendita_id, revisione_precedente_id, numero_revisione, anno_documento, numero_documento,
		data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il) SELECT vendita_id, id, 2, anno_documento, numero_documento,
		data_vendita, canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		randomblob(32), token_pubblico_scade_il, emessa_il, creato_il FROM revisioni_vendite WHERE id = ?`, r1)
	tit, dip := titolareDentro(t, p.h), dipendenteDentro(t, p.h)
	tit.vai("GET", "/cestino", nil, nil) // il token CSRF della sessione dopo l'accesso
	dip.vai("GET", "/cestino", nil, nil)
	resta := func(cosa string) {
		t.Helper()
		if p.conta(t, `SELECT count(*) FROM vendite WHERE id = ? AND cancellata_il = ?`, id, cestinataScaduta) != 1 ||
			p.conta(t, `SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, id) != 2 ||
			p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.purged'`) != 0 ||
			p.conta(t, `SELECT count(*) FROM permessi_eliminazione_definitiva`) != 0 {
			t.Errorf("%s: la vendita è cambiata", cosa)
		}
	}
	// Il pulsante: titolare a finestra scaduta sì, con la domanda della D-138; la vendita di ieri no; il dipendente mai.
	c := tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "titolare", c, formEliminaVendita(tit, id))
	nonContiene(t, "titolare", c, `id="purge-sale-`+sid(nuova)+`"`)
	nonContiene(t, "dipendente", dip.vai("GET", "/cestino", nil, nil).corpo, "purge-sale", "Elimina definitivamente")
	// Moduli falsi.
	modulo := func(b *browser) url.Values { return url.Values{"_csrf_token": {b.token}, "confirm": {"1"}} }
	azione := "/cestino/sale/" + sid(id) + "/elimina"
	for nome, v := range map[string]url.Values{"senza CSRF": {"confirm": {"1"}}, "CSRF falso": {"_csrf_token": {"falso"}, "confirm": {"1"}}} {
		if r := tit.vai("POST", azione, v, nil); r.codice != 403 {
			t.Errorf("%s: %d", nome, r.codice)
		}
	}
	fuori := nuovoBrowser(t, p.h)
	fuori.vai("GET", "/login", nil, nil)
	if r := fuori.vai("POST", azione, modulo(fuori), nil); !redirectA(r, "/login") {
		t.Errorf("senza accesso: %d %q", r.codice, r.location)
	}
	scriviBackupProva(t, p.d, chiavetta, "2026-10-02T01:00:00.000000Z") // un backup buono: il rifiuto viene dal ruolo
	if r := dip.vai("POST", azione, modulo(dip), nil); !redirectA(r, "/") {
		t.Errorf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", "/", nil, nil).corpo, msgSoloTitolareAtteso)
	resta("moduli falsi")
	// Il titolare: senza conferma, id che non c'è, malformato o fuori dal cestino: la pagina senza messaggi.
	viva := p.vendita(t, "2026-10-17", "eBay", "Viva inventata 159", "Acquirente Tre", "", 2026, 9, nil, false)
	for _, x := range []struct {
		percorso string
		v        url.Values
	}{
		{azione, url.Values{"_csrf_token": {tit.token}}},
		{azione, url.Values{"_csrf_token": {tit.token}, "confirm": {"0"}}},
		{"/cestino/sale/999/elimina", modulo(tit)},
		{"/cestino/sale/x/elimina", modulo(tit)},
		{"/cestino/sale/0/elimina", modulo(tit)},
		{"/cestino/sale/" + sid(viva) + "/elimina", modulo(tit)},
	} {
		if r := tit.vai("POST", x.percorso, x.v, nil); !redirectA(r, "/cestino") {
			t.Errorf("%s %v: %d %q", x.percorso, x.v, r.codice, r.location)
		}
		nonContiene(t, x.percorso, tit.vai("GET", "/cestino", nil, nil).corpo, "flash-errore", "flash-info")
	}
	resta("titolare senza conferma")
	// I rifiuti con il messaggio: la finestra non scaduta; poi, tolto il backup, «Serve un backup verificato…».
	if r := tit.vai("POST", "/cestino/sale/"+sid(nuova)+"/elimina", modulo(tit), nil); !redirectA(r, "/cestino") {
		t.Fatalf("finestra: %d %q", r.codice, r.location)
	}
	contiene(t, "finestra", tit.vai("GET", "/cestino", nil, nil).corpo, flashErrore+"La finestra non è ancora scaduta.</div>")
	eseguiSQL(t, p.d, `DELETE FROM verifiche_backup`)
	if r := tit.vai("POST", azione, modulo(tit), nil); !redirectA(r, "/cestino") {
		t.Fatalf("senza backup: %d %q", r.codice, r.location)
	}
	g := tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "senza backup", g, flashErrore+"Serve un backup verificato dopo il cestinamento.</div>", `id="trash-sale-`+sid(id)+`"`)
	nonContiene(t, "senza backup", g, "Eliminato definitivamente.")
	resta("senza backup")
	// Un guasto vero del motore (B1): un permesso rimasto (buste.ErrPermessoRimasto, D-157) ferma l'eliminazione; la pagina
	// ha il messaggio rosso provvisorio e il registro la riga fissa, senza numero né nome. Niente si tocca.
	scriviBackupProva(t, p.d, chiavetta, "2026-10-02T02:00:00.000000Z")
	eseguiSQL(t, p.d, `INSERT INTO permessi_eliminazione_definitiva (famiglia, id_risorsa) VALUES ('sale', ?)`, nuova)
	p.reg.Reset()
	if r := tit.vai("POST", azione, modulo(tit), nil); !redirectA(r, "/cestino") {
		t.Fatalf("permesso rimasto: %d %q", r.codice, r.location)
	}
	g = tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "permesso rimasto", g, flashErrore+msgEliminazioneGuasta+"</div>", `id="trash-sale-`+sid(id)+`"`)
	nonContiene(t, "permesso rimasto", g, "Eliminato definitivamente.", "permess")
	contiene(t, "registro", p.reg.String(), "elemento non eliminato dal cestino")
	nonContiene(t, "registro", p.reg.String(), "Anello inventato", "Acquirente Uno", "permess")
	eseguiSQL(t, p.d, `DELETE FROM permessi_eliminazione_definitiva`)
	resta("permesso rimasto")
	// La riuscita.
	if r := tit.vai("POST", azione, modulo(tit), nil); !redirectA(r, "/cestino") {
		t.Fatalf("eliminazione: %d %q", r.codice, r.location)
	}
	g = tit.vai("GET", "/cestino", nil, nil).corpo
	contiene(t, "eliminata", g, flashInfo+"Eliminato definitivamente.</div>", `id="trash-sale-`+sid(nuova)+`"`)
	nonContiene(t, "eliminata", g, "flash-errore", `id="trash-sale-`+sid(id)+`"`)
	for _, x := range []struct {
		q   string
		arg int64
	}{
		{`SELECT count(*) FROM vendite WHERE id = ?`, id},
		{`SELECT count(*) FROM revisioni_vendite WHERE vendita_id = ?`, id},
		{`SELECT count(*) FROM foto_revisioni_vendite WHERE revisione_vendita_id = ?`, r1},
		{`SELECT count(*) FROM sigilli_revisioni_vendite WHERE revisione_vendita_id = ?`, r1},
		{`SELECT count(*) FROM revoche_revisioni_vendite WHERE revisione_vendita_id = ?`, r1},
		{`SELECT count(*) FROM permessi_eliminazione_definitiva WHERE ? > 0`, 1},
		{`SELECT count(*) FROM cancellazioni_media WHERE ? > 0`, 1},
	} {
		if n := p.conta(t, x.q, x.arg); n != 0 {
			t.Errorf("%s: %d righe", x.q, n)
		}
	}
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.purged' AND attore = 'titolare@esempio.it'
		AND risorsa = 'sale' AND id_risorsa = ? AND json_extract(dati, '$.deleted_at') = ?
		AND json_extract(dati, '$.media_objects_queued') = 1 AND json_extract(dati, '$.backup_captured_at') = '2026-10-02T02:00:00.000000Z'
		AND length(json_extract(dati, '$.backup_sha256')) = 64`, sid(id), cestinataScaduta); n != 1 {
		t.Errorf("sale.purged: %d", n)
	}
	if _, err := os.Stat(filepath.Join(cartella, k)); !os.IsNotExist(err) {
		t.Errorf("il file della foto è ancora nell'archivio: %v", err)
	}
	if n := p.conta(t, `SELECT count(*) FROM vendite WHERE id = ?`, nuova); n != 1 {
		t.Error("l'altra vendita nel cestino è sparita")
	}
	if r := tit.vai("POST", azione, modulo(tit), nil); !redirectA(r, "/cestino") {
		t.Fatalf("di nuovo: %d %q", r.codice, r.location)
	}
	nonContiene(t, "di nuovo", tit.vai("GET", "/cestino", nil, nil).corpo, "flash-errore", "flash-info")
	if n := p.conta(t, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.purged'`); n != 1 {
		t.Errorf("il secondo invio ha scritto: %d", n)
	}
}
