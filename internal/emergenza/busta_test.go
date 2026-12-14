package emergenza

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/buste"
)

// La scansione, la ricerca e la riga legata a una busta (slice 183, EME-08, EME-09, EME-10; D-172, D-173), come scan/4,
// prefill/1, available_repairs/0 e create_entry/5 con la busta dello standalone a go-baseline (emergency_register_test.exs:
// describe "scan/2", "available_repairs/0", "a reversal is not a charge", "a bag whose charge was reversed"). Tutti i dati
// sono inventati.

// adessoProva è l'istante dell'orologio di registroScritture, come lo salva il database; oggiProva il giorno a Roma.
const (
	adessoProva = "2026-12-09T07:15:30.123456Z"
	oggiProva   = "2026-12-09"
)

// bustaCon è bustaProva con le colonne date cambiate (nomi del Go).
func bustaCon(t *testing.T, r *Registro, id int64, colonne map[string]any) int64 {
	t.Helper()
	bustaProva(t, r, id)
	if len(colonne) == 0 {
		return id
	}
	var set []string
	var args []any
	for k, v := range colonne { // una sola UPDATE: il CHECK della famiglia vuole stato e compro_oro insieme
		set, args = append(set, k+" = ?"), append(args, v)
	}
	if _, err := r.d.Scrittura.Exec(`UPDATE buste SET `+strings.Join(set, ", ")+` WHERE id = ?`, append(args, id)...); err != nil {
		t.Fatalf("%v: %v", colonne, err)
	}
	return id
}

type bustaScansionata struct {
	stato, aggiornato       string
	consegna, conservazione *string
}

func bustaDelDB(t *testing.T, r *Registro, id int64) bustaScansionata {
	t.Helper()
	var x bustaScansionata
	if err := r.d.Lettura.QueryRow(`SELECT stato, aggiornato_il, data_consegna, conservazione_iniziata_il FROM buste WHERE id = ?`, id).
		Scan(&x.stato, &x.aggiornato, &x.consegna, &x.conservazione); err != nil {
		t.Fatal(err)
	}
	return x
}

func deref2(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// addebitaProva scrive un addebito vivo della busta, come la riga legata.
func addebitaProva(t *testing.T, r *Registro, ev, busta int64) RigaScritta {
	t.Helper()
	s, err := r.RegistraBusta(ctx, ev, rigaDi(t, "Rip. prova", "10"), busta, ctxTitolare)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// inventario: EME-08, EME-22
// La scansione di una busta pronta con l'etichetta: il codice letto come la ricerca della home (spazi ai bordi e «rip-»
// minuscolo, NormalizzaCodice), una sola UPDATE che la porta a consegnata con la data di consegna di oggi a Roma, la
// conservazione e l'aggiornamento adesso; emergency.qr_scan sulla busta con il numero interno (come le altre righe d'audit
// del Go), mai il cliente; nessuna riga scritta. La precompilazione con il numero dell'etichetta (D-172), il prezzo
// finale scritto dal negozio, il cliente.
func TestScansionaBusta(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaCon(t, r, 7, map[string]any{"codice_qr": "RIP-2026-0045", "stato": "pronta", "prezzo_testo": "35,50", "prezzo_centesimi": 3550})
	p, err := r.Scansiona(ctx, ev, " rip-2026-0045 \t", ctxTitolare)
	if err != nil {
		t.Fatal(err)
	}
	if p.Busta != b || p.Numero != "0045/26" || p.Descrizione != "Rip. 0045/26 — Anello" || deref2(p.Importo) != "35,50" ||
		p.Cliente != "Cliente Finto" {
		t.Errorf("precompilata: %+v %s", p, deref2(p.Importo))
	}
	x := bustaDelDB(t, r, b)
	if x.stato != "consegnata" || deref2(x.consegna) != oggiProva || deref2(x.conservazione) != adessoProva || x.aggiornato != adessoProva {
		t.Errorf("busta: %+v %s %s", x, deref2(x.consegna), deref2(x.conservazione))
	}
	aa := righeAudit(t, r.d)
	if n := len(aa); n != 2 || aa[1] != (rigaAudit{"titolare@esempio.it", "emergency.qr_scan", "repair", "7", "ok", `{"bag_number":"7/26"}`}) {
		t.Errorf("audit: %+v", aa)
	}
	if contaRighe(t, r) != 0 {
		t.Error("la scansione ha scritto una riga")
	}
}

// inventario: EME-08
// Lo stato scritto non guarda quello di partenza (domanda E del piano, come lo standalone): consegnata per una
// riparazione, chiusa per una scheda compro oro; la data di consegna solo se vuota; la conservazione tenuta (o adesso se
// vuota) se la busta era già consegnata, annullata o chiusa, altrimenti adesso.
func TestScansionaStatiEConservazione(t *testing.T) {
	prima := "2026-03-01T10:00:00.000000Z"
	for _, c := range []struct {
		nome                       string
		colonne                    map[string]any
		stato, consegna, conservaz string
	}{
		{"in lavorazione", map[string]any{}, "consegnata", oggiProva, adessoProva},
		{"pronta con la conservazione vecchia", map[string]any{"stato": "pronta", "conservazione_iniziata_il": prima}, "consegnata", oggiProva, adessoProva},
		{"già consegnata", map[string]any{"stato": "consegnata", "data_consegna": "2026-03-01", "conservazione_iniziata_il": prima}, "consegnata", "2026-03-01", prima},
		{"consegnata senza conservazione", map[string]any{"stato": "consegnata"}, "consegnata", oggiProva, adessoProva},
		{"annullata", map[string]any{"stato": "annullata", "conservazione_iniziata_il": prima}, "consegnata", oggiProva, prima},
		{"compro oro valutata", map[string]any{"compro_oro": 1, "stato": "valutata"}, "chiusa", oggiProva, adessoProva},
		{"compro oro chiusa", map[string]any{"compro_oro": 1, "stato": "chiusa", "conservazione_iniziata_il": prima}, "chiusa", oggiProva, prima},
	} {
		t.Run(c.nome, func(t *testing.T) {
			r, _ := registroRighe(t)
			ev := apriProva(t, r)
			c.colonne["codice_qr"] = "QR-INVENTATO-9"
			b := bustaCon(t, r, 9, c.colonne)
			if _, err := r.Scansiona(ctx, ev, "QR-INVENTATO-9", ctxTitolare); err != nil {
				t.Fatal(err)
			}
			if x := bustaDelDB(t, r, b); x.stato != c.stato || deref2(x.consegna) != c.consegna || deref2(x.conservazione) != c.conservaz {
				t.Errorf("%+v %s %s", x, deref2(x.consegna), deref2(x.conservazione))
			}
		})
	}
}

// inventario: EME-08
// La precompilazione (prefill/1): senza etichetta il numero interno (D-172); il prezzo scritto vince, poi i centesimi in
// euro col punto (Repair.euros/1, Money.euros/1 con il separatore predefinito), poi niente; la descrizione ripulita ai
// bordi (String.trim/1 sulla riga intera).
func TestPrecompilazione(t *testing.T) {
	for _, c := range []struct {
		nome        string
		colonne     map[string]any
		descrizione string
		importo     string
	}{
		{"solo centesimi", map[string]any{"prezzo_centesimi": 1250}, "Rip. 3/26 — Anello", "12.50"},
		{"testo vuoto e centesimi", map[string]any{"prezzo_testo": "", "prezzo_centesimi": 5}, "Rip. 3/26 — Anello", "0.05"},
		{"testo libero", map[string]any{"prezzo_testo": "400/500"}, "Rip. 3/26 — Anello", "400/500"},
		{"senza prezzo", map[string]any{}, "Rip. 3/26 — Anello", "<nil>"},
		{"descrizione vuota", map[string]any{"descrizione": ""}, "Rip. 3/26 —", "<nil>"},
		{"descrizione con spazi", map[string]any{"descrizione": "  Collana \n"}, "Rip. 3/26 —   Collana", "<nil>"},
	} {
		t.Run(c.nome, func(t *testing.T) {
			r, _ := registroRighe(t)
			ev := apriProva(t, r)
			c.colonne["codice_qr"] = "QR-ALTRO-3"
			bustaCon(t, r, 3, c.colonne)
			p, err := r.Scansiona(ctx, ev, "QR-ALTRO-3", ctxTitolare)
			if err != nil {
				t.Fatal(err)
			}
			if p.Numero != "3/26" || p.Descrizione != c.descrizione || deref2(p.Importo) != c.importo {
				t.Errorf("%+v %s", p, deref2(p.Importo))
			}
		})
	}
}

// inventario: EME-08, EME-10, EME-11
// I rifiuti, letti dopo il rollback nell'ordine dello standalone: codice vuoto (prima di tutto), evento non aperto (anche
// con un codice di nessuno), codice di nessuno (anche una busta nel cestino), busta già addebitata. Nessun rifiuto tocca
// la busta né scrive l'audit. Un evento che non c'è è ErrEventoNonTrovato (la pagina va all'indice, come la 182).
func TestScansioneRifiutata(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaCon(t, r, 4, map[string]any{"codice_qr": "QR-CARICO-4", "stato": "pronta"})
	bustaCon(t, r, 5, map[string]any{"codice_qr": "QR-CESTINO-5", "stato": "pronta", "cancellata_il": "2026-12-01T08:00:00.000000Z"})
	libera := bustaCon(t, r, 6, map[string]any{"codice_qr": "QR-LIBERA-6", "stato": "pronta"})
	addebitaProva(t, r, ev, b)
	audit := len(righeAudit(t, r.d))
	for _, c := range []struct {
		codice string
		ev     int64
		err    error
	}{
		{"", ev, ErrQRVuoto}, {" \t ", ev, ErrQRVuoto}, {"QR-DI-NESSUNO", ev, ErrBustaNonTrovata},
		{"QR-CESTINO-5", ev, ErrBustaNonTrovata}, {"QR-CARICO-4", ev, ErrGiaInRegistro}, {"QR-DI-NESSUNO", 999, ErrEventoNonTrovato},
		{"", 999, ErrQRVuoto},
	} {
		if _, err := r.Scansiona(ctx, c.ev, c.codice, ctxTitolare); !errors.Is(err, c.err) {
			t.Errorf("%q evento %d: %v, atteso %v", c.codice, c.ev, err, c.err)
		}
	}
	if x := bustaDelDB(t, r, b); x.stato != "pronta" || x.consegna != nil || x.conservazione != nil {
		t.Errorf("busta addebitata toccata: %+v", x)
	}
	if x := bustaDelDB(t, r, 5); x.stato != "pronta" {
		t.Errorf("busta nel cestino toccata: %+v", x)
	}
	if err := r.Chiudi(ctx, ev, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	audit++ // la chiusura
	for _, codice := range []string{"QR-DI-NESSUNO", "QR-CARICO-4", "QR-LIBERA-6"} {
		if _, err := r.Scansiona(ctx, ev, codice, ctxTitolare); !errors.Is(err, ErrNonAperto) {
			t.Errorf("evento chiuso, %q: %v", codice, err)
		}
	}
	// La busta che a evento aperto si sarebbe scansionata: l'evento chiuso è nella stessa istruzione, non la tocca.
	if x := bustaDelDB(t, r, libera); x.stato != "pronta" || x.consegna != nil || x.conservazione != nil {
		t.Errorf("busta scansionata in un evento chiuso: %+v", x)
	}
	if n := len(righeAudit(t, r.d)); n != audit {
		t.Errorf("audit dei rifiuti: %d righe, attese %d", n, audit)
	}
}

// inventario: EME-08, EME-10
// Dopo lo storno del suo addebito la busta si scansiona di nuovo (slice 218); con due buste dello stesso QR conta la più
// recente fuori dal cestino, anche se addebitata mentre l'altra no (come lo standalone: ORDER BY id DESC LIMIT 1).
func TestScansioneDopoLoStornoEGemelle(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaCon(t, r, 4, map[string]any{"codice_qr": "QR-GIRO-4", "stato": "pronta"})
	a := addebitaProva(t, r, ev, b)
	if _, err := r.Scansiona(ctx, ev, "QR-GIRO-4", ctxTitolare); !errors.Is(err, ErrGiaInRegistro) {
		t.Fatalf("prima dello storno: %v", err)
	}
	stornoAMano(t, r, ev, a.ID, b)
	if p, err := r.Scansiona(ctx, ev, "QR-GIRO-4", ctxTitolare); err != nil || p.Busta != b {
		t.Fatalf("dopo lo storno: %+v %v", p, err)
	}
	vecchia := bustaCon(t, r, 10, map[string]any{"codice_qr": "QR-GEMELLA", "stato": "pronta"})
	nuova := bustaCon(t, r, 11, map[string]any{"codice_qr": "QR-GEMELLA", "stato": "pronta"})
	bustaCon(t, r, 12, map[string]any{"codice_qr": "QR-GEMELLA", "stato": "pronta", "cancellata_il": "2026-12-01T08:00:00.000000Z"})
	if p, err := r.Scansiona(ctx, ev, "QR-GEMELLA", ctxTitolare); err != nil || p.Busta != nuova {
		t.Fatalf("gemelle: %+v %v", p, err)
	}
	addebitaProva(t, r, ev, nuova)
	if _, err := r.Scansiona(ctx, ev, "QR-GEMELLA", ctxTitolare); !errors.Is(err, ErrGiaInRegistro) {
		t.Errorf("gemella recente addebitata: %v", err)
	}
	if x := bustaDelDB(t, r, vecchia); x.stato != "pronta" {
		t.Errorf("gemella vecchia toccata: %+v", x)
	}
}

// inventario: EME-08
// D-173: se nessuna busta fuori dal cestino ha quel codice QR, il numero dell'etichetta scritto a mano con la regola
// della D-89: fra le buste non addebitate; più buste → «Più buste corrispondono a «X»: scrivi il numero con l'anno o usa
// il QR.» senza toccare niente, anche se una sola è dell'anno in corso (D-186, Stefano 11/12/2026, come la D-109); il
// numero con l'anno sceglie; il numero interno vale per una busta senza etichetta. Se tutte le candidate sono
// addebitate, «già in registro».
func TestScansioneNumeroScritto(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	vecchia := bustaCon(t, r, 20, map[string]any{"codice_qr": "RIP-2025-0045", "stato": "pronta"})
	nuova := bustaCon(t, r, 21, map[string]any{"codice_qr": "RIP-2026-0045", "stato": "pronta"})
	for _, scritto := range []string{"45", "0045", " 0045 "} {
		audit := len(righeAudit(t, r.d))
		_, err := r.Scansiona(ctx, ev, scritto, ctxTitolare)
		var piu *buste.RifiutoPiuBuste
		if !errors.As(err, &piu) || err.Error() != "Più buste corrispondono a «"+strings.TrimSpace(scritto)+"»: scrivi il numero con l'anno o usa il QR." {
			t.Fatalf("D-186, «%s» con 0045/25 e 0045/26: %v", scritto, err)
		}
		for _, id := range []int64{vecchia, nuova} {
			if x := bustaDelDB(t, r, id); x.stato != "pronta" {
				t.Errorf("D-186: busta %d toccata da «%s»: %+v", id, scritto, x)
			}
		}
		if n := len(righeAudit(t, r.d)); n != audit {
			t.Errorf("D-186: audit con «%s»: %d, prima %d", scritto, n, audit)
		}
	}
	if p, err := r.Scansiona(ctx, ev, "0045/26", ctxTitolare); err != nil || p.Busta != nuova || p.Numero != "0045/26" {
		t.Fatalf("«0045/26»: %+v %v", p, err)
	}
	if p, err := r.Scansiona(ctx, ev, "0045/25", ctxTitolare); err != nil || p.Busta != vecchia {
		t.Fatalf("«0045/25»: %+v %v", p, err)
	}
	addebitaProva(t, r, ev, nuova)
	if p, err := r.Scansiona(ctx, ev, "0045", ctxTitolare); err != nil || p.Busta != vecchia {
		t.Fatalf("la sola non addebitata: %+v %v", p, err)
	}
	addebitaProva(t, r, ev, vecchia)
	if _, err := r.Scansiona(ctx, ev, "0045", ctxTitolare); !errors.Is(err, ErrGiaInRegistro) {
		t.Errorf("tutte addebitate: %v", err)
	}
	bustaCon(t, r, 40, map[string]any{"codice_qr": "RIP-2026-0088", "stato": "pronta"})
	bustaCon(t, r, 41, map[string]any{"codice_qr": "RIP-2026-0088", "stato": "pronta"})
	audit := len(righeAudit(t, r.d))
	_, err := r.Scansiona(ctx, ev, "0088", ctxTitolare)
	var piu *buste.RifiutoPiuBuste
	if !errors.As(err, &piu) || err.Error() != "Più buste corrispondono a «0088»: scrivi il numero con l'anno o usa il QR." {
		t.Fatalf("più buste: %v", err)
	}
	for _, id := range []int64{40, 41} {
		if x := bustaDelDB(t, r, id); x.stato != "pronta" {
			t.Errorf("busta %d toccata: %+v", id, x)
		}
	}
	if n := len(righeAudit(t, r.d)); n != audit {
		t.Errorf("audit con più buste: %d, prima %d", n, audit)
	}
	senza := bustaCon(t, r, 50, map[string]any{"stato": "pronta"})
	if p, err := r.Scansiona(ctx, ev, "50/26", ctxTitolare); err != nil || p.Busta != senza || p.Numero != "50/26" {
		t.Errorf("numero interno senza etichetta: %+v %v", p, err)
	}
	// D-173 (b), revisione della 183: col numero scritto il compro oro non c'è (le «aggiungibili» della D-89), né da solo
	// né come gemella; resta raggiungibile dal suo QR.
	oro := bustaCon(t, r, 60, map[string]any{"codice_qr": "RIP-2026-0077", "stato": "in_valutazione", "compro_oro": 1})
	for _, scritto := range []string{"77", "0077/26"} {
		if p, err := r.Scansiona(ctx, ev, scritto, ctxTitolare); !errors.Is(err, ErrBustaNonTrovata) {
			t.Errorf("compro oro dal numero %q: %+v %v", scritto, p, err)
		}
	}
	if x := bustaDelDB(t, r, oro); x.stato != "in_valutazione" {
		t.Errorf("compro oro toccato dal numero: %+v", x)
	}
	bustaCon(t, r, 61, map[string]any{"codice_qr": "RIP-2026-0078", "stato": "valutata", "compro_oro": 1})
	gemella := bustaCon(t, r, 62, map[string]any{"codice_qr": "RIP-2026-0078", "stato": "pronta"})
	if p, err := r.Scansiona(ctx, ev, "78", ctxTitolare); err != nil || p.Busta != gemella {
		t.Errorf("gemella del compro oro dal numero: %+v %v", p, err)
	}
	if p, err := r.Scansiona(ctx, ev, "RIP-2026-0077", ctxTitolare); err != nil || p.Busta != oro {
		t.Errorf("compro oro dal QR: %+v %v", p, err)
	} else if x := bustaDelDB(t, r, oro); x.stato != "chiusa" {
		t.Errorf("compro oro dal QR non chiuso: %+v", x)
	}
	if err := r.Chiudi(ctx, ev, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Scansiona(ctx, ev, "0088", ctxTitolare); !errors.Is(err, ErrNonAperto) {
		t.Errorf("più buste a evento chiuso: %v", err)
	}
}

// inventario: EME-08
// La scansione consegna, quindi chiude il lotto d'avviso inviato se era l'ultima busta da ritirare (close_after_delivery,
// slice 212 dello standalone); con un'altra busta ancora da ritirare il lotto resta aperto.
func TestScansioneChiudeIlLotto(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	for _, q := range []string{
		`INSERT INTO oreficerie (id, nome) VALUES (2, 'Oreficeria Inventata')`,
		`INSERT INTO lotti_avviso (id, oreficeria_id, hash_token, inviato_il, creato_il, aggiornato_il) VALUES
			(1, 2, 'lotto-uno', '2026-12-01T08:00:00.000000Z', '2026-12-01T08:00:00.000000Z', '2026-12-01T08:00:00.000000Z'),
			(2, 2, 'lotto-due', '2026-12-01T08:00:00.000000Z', '2026-12-01T08:00:00.000000Z', '2026-12-01T08:00:00.000000Z')`,
	} {
		if _, err := r.d.Scrittura.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	bustaCon(t, r, 60, map[string]any{"codice_qr": "QR-LOTTO-60", "stato": "pronta", "oreficeria_id": 2, "lotto_avviso_id": 1})
	bustaCon(t, r, 61, map[string]any{"codice_qr": "QR-LOTTO-61", "stato": "pronta", "oreficeria_id": 2, "lotto_avviso_id": 2})
	bustaCon(t, r, 62, map[string]any{"stato": "pronta", "oreficeria_id": 2, "lotto_avviso_id": 2})
	for _, c := range []string{"QR-LOTTO-60", "QR-LOTTO-61"} {
		if _, err := r.Scansiona(ctx, ev, c, ctxTitolare); err != nil {
			t.Fatal(err)
		}
	}
	chiuso := func(id int) *string {
		var c *string
		if err := r.d.Lettura.QueryRow(`SELECT chiuso_il FROM lotti_avviso WHERE id = ?`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if deref2(chiuso(1)) != adessoProva || chiuso(2) != nil {
		t.Errorf("lotti: %s %s", deref2(chiuso(1)), deref2(chiuso(2)))
	}
}

// inventario: EME-08, EME-22
// Se la riga d'audit della scansione non si scrive non cambia niente (la UPDATE torna indietro) e l'errore non è un
// rifiuto; un errore della UPDATE stessa (qui un trigger di prova) è un rifiuto letto dopo, come lo standalone
// (rollback(:refused) e scan_failure/2): la busta c'è, quindi «già in registro».
func TestScansioneSenzaAuditOGuasta(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaCon(t, r, 8, map[string]any{"codice_qr": "QR-AUDIT-8", "stato": "pronta"})
	if _, err := r.d.Scrittura.Exec(`CREATE TRIGGER prova_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'emergency.qr_scan'
		BEGIN SELECT RAISE(ABORT, 'audit inventato rifiutato'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := r.Scansiona(ctx, ev, "QR-AUDIT-8", ctxTitolare)
	if err == nil || errors.Is(err, ErrGiaInRegistro) || errors.Is(err, ErrBustaNonTrovata) {
		t.Errorf("senza audit: %v", err)
	}
	if x := bustaDelDB(t, r, b); x.stato != "pronta" || x.conservazione != nil {
		t.Errorf("busta cambiata senza audit: %+v", x)
	}
	if _, err := r.d.Scrittura.Exec(`DROP TRIGGER prova_audit`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.d.Scrittura.Exec(`CREATE TRIGGER prova_busta BEFORE UPDATE ON buste BEGIN SELECT RAISE(ABORT, 'busta inventata rifiutata'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Scansiona(ctx, ev, "QR-AUDIT-8", ctxTitolare); !errors.Is(err, ErrGiaInRegistro) {
		t.Errorf("UPDATE guasta: %v", err)
	}
}

// inventario: EME-09, EME-10
// L'elenco della ricerca (available_repairs/0): buste pronte o consegnate, fuori dal cestino, senza addebito vivo (uno
// stornato non conta), mai il compro oro, dalla più recente per id, al massimo 50; la voce «numero — cliente (prezzo €)»
// con «?» senza prezzo e il numero della D-172.
func TestDisponibili(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	bustaCon(t, r, 1, map[string]any{"stato": "pronta", "codice_qr": "RIP-2026-0009", "prezzo_centesimi": 1250})
	bustaCon(t, r, 2, map[string]any{"stato": "consegnata", "prezzo_testo": "20"})
	bustaCon(t, r, 3, map[string]any{}) // in lavorazione
	bustaCon(t, r, 4, map[string]any{"compro_oro": 1, "stato": "chiusa"})
	bustaCon(t, r, 5, map[string]any{"stato": "pronta", "cancellata_il": "2026-12-01T08:00:00.000000Z"})
	addebitata := bustaCon(t, r, 6, map[string]any{"stato": "pronta"})
	stornata := bustaCon(t, r, 7, map[string]any{"stato": "pronta"})
	addebitaProva(t, r, ev, addebitata)
	stornoAMano(t, r, ev, addebitaProva(t, r, ev, stornata).ID, stornata)
	dd, err := r.Disponibili(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var voci []string
	for _, d := range dd {
		voci = append(voci, strconv.FormatInt(d.Busta, 10)+":"+d.Voce())
	}
	if got := strings.Join(voci, " | "); got != "7:7/26 — Cliente Finto (? €) | 2:2/26 — Cliente Finto (20 €) | 1:0009/26 — Cliente Finto (12.50 €)" {
		t.Errorf("elenco: %s", got)
	}
	if x := bustaDelDB(t, r, 1); x.stato != "pronta" {
		t.Errorf("la lettura ha toccato la busta: %+v", x)
	}
	for i := int64(100); i < 152; i++ {
		bustaCon(t, r, i, map[string]any{"stato": "pronta"})
	}
	if dd, err = r.Disponibili(ctx); err != nil || len(dd) != MassimoDisponibili || dd[0].Busta != 151 || dd[49].Busta != 102 {
		t.Errorf("limite: %d %v", len(dd), err)
	}
}

// inventario: EME-10, EME-22
// La riga legata a una busta: busta_id sulla riga e repair_id nell'audit; un secondo addebito vivo lo rifiuta l'indice e
// il rifiuto si riconosce dalla colonna nel messaggio di SQLite («Riparazione già in registro emergenza.»), senza numeri
// consumati; dopo lo storno la busta si riaddebita nel giro dopo; un evento chiuso resta ErrNonAperto anche con la busta.
func TestRigaLegataAllaBusta(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaCon(t, r, 7, map[string]any{"stato": "pronta"})
	a := addebitaProva(t, r, ev, b)
	if x := rigaDelDB(t, r, a.ID); x.busta == nil || *x.busta != b || x.giro != 0 {
		t.Errorf("riga legata: %+v", x)
	}
	if aa := righeAudit(t, r.d); !strings.Contains(aa[len(aa)-1].dati, `"repair_id":7`) {
		t.Errorf("audit: %+v", aa[len(aa)-1])
	}
	_, err := r.RegistraBusta(ctx, ev, rigaDi(t, "Rip. di nuovo", "10"), b, ctxTitolare)
	if !errors.Is(err, ErrGiaInRegistro) || errors.Is(err, ErrRigaNonRegistrata) || !strings.Contains(err.Error(), "righe_emergenza.busta_id") {
		t.Fatalf("doppio addebito: %v", err)
	}
	stornoAMano(t, r, ev, a.ID, b)
	c := addebitaProva(t, r, ev, b)
	if x := rigaDelDB(t, r, c.ID); x.giro != 1 || c.Numero != a.Numero+2 {
		t.Errorf("riaddebito: %+v numero %d dopo %d", x, c.Numero, a.Numero)
	}
	if err := r.Chiudi(ctx, ev, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	if _, err := r.RegistraBusta(ctx, ev, rigaDi(t, "Rip. chiuso", "10"), b, ctxTitolare); !errors.Is(err, ErrNonAperto) {
		t.Errorf("evento chiuso: %v", err)
	}
	if _, err := r.RegistraBusta(ctx, 999, rigaDi(t, "Rip. nessuno", "10"), b, ctxTitolare); !errors.Is(err, ErrEventoNonTrovato) {
		t.Errorf("evento inesistente: %v", err)
	}
}

// inventario: EME-08
// La data di consegna è il giorno di Roma: alle 23:30 UTC del 31/12 a Roma è già il 1° gennaio.
func TestScansioneGiornoDiRoma(t *testing.T) {
	r, sposta := registroRighe(t)
	ev := apriProva(t, r)
	b := bustaCon(t, r, 7, map[string]any{"codice_qr": "QR-NOTTE", "stato": "pronta"})
	sposta(time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC))
	if _, err := r.Scansiona(ctx, ev, "QR-NOTTE", ctxTitolare); err != nil {
		t.Fatal(err)
	}
	if x := bustaDelDB(t, r, b); deref2(x.consegna) != "2027-01-01" || deref2(x.conservazione) != "2026-12-31T23:30:00.000000Z" {
		t.Errorf("%+v %s", x, deref2(x.consegna))
	}
}

// inventario: EME-10
// Il doppione è «già in registro» solo sulla colonna della busta (scelta tecnica 5): un altro indice unico rotto (uno di
// prova sulla descrizione) è un errore di scrittura qualunque, ErrRigaNonRegistrata.
func TestDoppioneDiUnAltroIndice(t *testing.T) {
	r, _ := registroRighe(t)
	if _, err := r.d.Scrittura.Exec(`CREATE UNIQUE INDEX prova_descrizione_unica ON righe_emergenza(descrizione)`); err != nil {
		t.Fatal(err)
	}
	ev := apriProva(t, r)
	if _, err := r.Registra(ctx, ev, rigaDi(t, "Stessa descrizione", "5"), ctxTitolare); err != nil {
		t.Fatal(err)
	}
	_, err := r.Registra(ctx, ev, rigaDi(t, "Stessa descrizione", "6"), ctxTitolare)
	if !errors.Is(err, ErrRigaNonRegistrata) || errors.Is(err, ErrGiaInRegistro) {
		t.Errorf("doppione della descrizione: %v", err)
	}
}
