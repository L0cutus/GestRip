package emergenza

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Il controllo di EME-22 della slice 189 (chiusura del lato tecnico della T4.14): tutte le righe d'audit del registro
// che il Go scrive oggi, in un giro solo, contro Audit.insert/6 dello standalone a go-baseline (emergency_register.ex:
// emergency.event_open, emergency.entry_create, emergency.qr_scan, emergency.event_close). Storno ed eliminazione
// (emergency.entry_reversal, emergency.entry_delete) arrivano con la 184. Tutti i dati sono inventati.

// datiAudit sono le chiavi dei dati di ogni azione, come le scrive lo standalone.
var datiAudit = map[string][]string{
	AzioneApertura:  {"recorder_serial_present"},
	AzioneChiusura:  nil,
	AzioneRiga:      {"document_year", "emergency_event_id", "gross_cents", "number", "payment_method", "repair_id", "vat_rate_percent"},
	AzioneScansione: {"bag_number"},
}

// inventario: EME-22
// Un giro intero (apertura con motivo e matricola, riga libera con il cliente, scansione, riga legata alla busta,
// chiusura): cinque righe d'audit nell'ordine, ognuna con la sua azione, la sua risorsa, il suo id, l'attore, l'esito
// «ok» e esattamente le chiavi dei dati dello standalone; mai il cliente (né quello scritto nella riga né quello della
// busta), mai la descrizione, il motivo o la matricola.
func TestAuditDelRegistroTutto(t *testing.T) {
	r, _ := registroRighe(t)
	a, err := r.Apri(ctx, leggi(t, ptr("Motivo riservato 189"), ptr("MATRICOLA-189")), ctxTitolare, false)
	if err != nil {
		t.Fatal(err)
	}
	cliente := "Cliente Riservato Della Riga"
	libera, rif := LeggiRiga(ModuloRiga{Descrizione: ptr("Descrizione riservata libera"), Importo: ptr("12,34"), Cliente: &cliente})
	if rif != nil {
		t.Fatal(rif.Errori)
	}
	s1, err := r.Registra(ctx, a.ID, libera, ctxTitolare)
	if err != nil {
		t.Fatal(err)
	}
	busta := bustaCon(t, r, 30, map[string]any{"codice_qr": "RIP-2026-0189", "stato": "pronta", "nome_cliente": "Cliente Riservato Della Busta"})
	p, err := r.Scansiona(ctx, a.ID, "RIP-2026-0189", ctxTitolare)
	if err != nil || p.Busta != busta {
		t.Fatalf("scansione: %+v %v", p, err)
	}
	legata, rif := LeggiRiga(ModuloRiga{Descrizione: ptr("Descrizione riservata legata"), Importo: ptr("10"), Cliente: ptr("Cliente Riservato Della Busta")})
	if rif != nil {
		t.Fatal(rif.Errori)
	}
	s2, err := r.RegistraBusta(ctx, a.ID, legata, busta, ctxTitolare)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Chiudi(ctx, a.ID, ctxTitolare); err != nil {
		t.Fatal(err)
	}
	ev := strconv.FormatInt(a.ID, 10)
	attese := []struct{ azione, risorsa, id string }{
		{AzioneApertura, risorsaEvento, ev},
		{AzioneRiga, risorsaRiga, strconv.FormatInt(s1.ID, 10)},
		{AzioneScansione, "repair", strconv.FormatInt(busta, 10)},
		{AzioneRiga, risorsaRiga, strconv.FormatInt(s2.ID, 10)},
		{AzioneChiusura, risorsaEvento, ev},
	}
	righe := righeAudit(t, r.d)
	if len(righe) != len(attese) {
		t.Fatalf("righe d'audit: %+v", righe)
	}
	riservati := []string{"Riservat", "MATRICOLA", "Descrizione"}
	for i, x := range righe {
		w := attese[i]
		if x.azione != w.azione || x.risorsa != w.risorsa || x.id != w.id || x.attore != ctxTitolare.Attore || x.esito != "ok" {
			t.Errorf("riga %d: %+v, attesa %+v", i, x, w)
		}
		var dati map[string]any
		if x.dati != "" {
			if err := json.Unmarshal([]byte(x.dati), &dati); err != nil {
				t.Fatalf("riga %d: dati %q: %v", i, x.dati, err)
			}
		}
		if chiavi := slices.Sorted(maps.Keys(dati)); !slices.Equal(chiavi, datiAudit[x.azione]) {
			t.Errorf("riga %d (%s): chiavi %v, attese %v", i, x.azione, chiavi, datiAudit[x.azione])
		}
		for _, no := range riservati {
			if strings.Contains(x.dati, no) {
				t.Errorf("riga %d (%s): %q nei dati %s", i, x.azione, no, x.dati)
			}
		}
	}
	// I valori: la matricola c'è (solo il sì), la riga libera senza busta, quella legata con la busta, la scansione col
	// numero interno.
	if !strings.Contains(righe[0].dati, `"recorder_serial_present":true`) || !strings.Contains(righe[1].dati, `"repair_id":null`) ||
		!strings.Contains(righe[3].dati, `"repair_id":`+strconv.FormatInt(busta, 10)) || !strings.Contains(righe[2].dati, `"bag_number":"30/26"`) {
		t.Errorf("valori dei dati: %v", righe)
	}
}

// inventario: EME-22
// La riga legata a una busta senza la sua riga d'audit: niente riga, la busta non risulta addebitata (si può ancora
// registrare), il numero non è consumato; come la riga libera (TestRigaSenzaAuditNonScrive).
func TestRigaLegataSenzaAuditNonScrive(t *testing.T) {
	r, _ := registroRighe(t)
	ev := apriProva(t, r)
	busta := bustaCon(t, r, 31, map[string]any{"stato": "pronta"})
	if _, err := r.d.Scrittura.Exec(`CREATE TRIGGER prova_audit BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'emergency.entry_create'
		BEGIN SELECT RAISE(ABORT, 'audit inventato rifiutato'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := r.RegistraBusta(ctx, ev, rigaDi(t, "Senza audit", "5"), busta, ctxTitolare)
	if err == nil || errors.Is(err, ErrRigaNonRegistrata) || errors.Is(err, ErrGiaInRegistro) {
		t.Fatalf("scritta senza audit: %v", err)
	}
	if n := contaRighe(t, r); n != 0 {
		t.Fatalf("righe: %d", n)
	}
	if _, err := r.d.Scrittura.Exec(`DROP TRIGGER prova_audit`); err != nil {
		t.Fatal(err)
	}
	if s, err := r.RegistraBusta(ctx, ev, rigaDi(t, "Con audit", "5"), busta, ctxTitolare); err != nil || s.Numero != 1 {
		t.Errorf("dopo: %+v %v", s, err)
	}
}
