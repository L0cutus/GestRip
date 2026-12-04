package vendite

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/buste"
)

// Una vendita nel cestino sparisce da ogni lettura delle vendite (slice 158, VEN-18; rischio del piano T4.12 «una pagina
// che dimentica il cestino mostra una vendita buttata»), come il filtro di Repo.prepare_query/3 dello standalone su Sale:
// lo spostamento vero (buste.SpostaVenditaNelCestino, il cestino sta nelle buste) e poi ogni funzione del pacchetto che
// legge o scrive una vendita, le sue revisioni o le sue foto. Revisioni, foto, sigilli e revoche non si toccano; il
// ripristino (buste.RipristinaDalCestino) riporta tutto com'era. L'inventario delle query è nella ricevuta della 158.
// Tutti i dati sono inventati.

// inventario: VEN-18
func TestVenditaNelCestinoSparisceOvunque(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	chiusa := chiusaDiProva(t, p, StatoReso)
	b := buste.Nuove(p.d, p.o)
	vede := func(cosa string, atteso bool) {
		t.Helper()
		for _, f := range []Filtri{{Pagina: 1}, {Cerca: "Anello corretto", Pagina: 1}, {Stato: StatoEmessa, Pagina: 1}} {
			if got := slices.Contains(ids(registro(t, p.v, f)), id); got != atteso {
				t.Errorf("%s: registro %+v: %v", cosa, f, got)
			}
		}
		_, err := p.v.Dettaglio(ctx, id)
		if (err == nil) != atteso || !atteso && !errors.Is(err, ErrVenditaNonTrovata) {
			t.Errorf("%s: scheda %v", cosa, err)
		}
		ff, err := p.v.FotoVisibili(ctx, id)
		if atteso && (err != nil || len(ff) != 1) || !atteso && !errors.Is(err, ErrVenditaNonTrovata) {
			t.Errorf("%s: foto visibili %d %v", cosa, len(ff), err)
		}
		m, err := p.v.LeggiFotoPersonale(ctx, id, "1", chi)
		if err != nil || (m != nil) != atteso {
			t.Errorf("%s: foto del personale %v %v", cosa, m != nil, err)
		}
		for _, e := range []Emissione{e1, e2} {
			_, err = p.documento(id, e.Revisione, e.Token, &faiFinto{})
			if (err == nil) != atteso || !atteso && !errors.Is(err, ErrDocumentoNonDisponibile) {
				t.Errorf("%s: PDF della revisione %d: %v", cosa, e.Revisione, err)
			}
		}
	}
	vede("prima", true)
	foto := righeAudit(t, p.d, "sale.staff_photo_viewed", id)
	pdf := len(righeDocumento(t, p))
	prima := soloRevisioni(t, p.d, id) + "\n" + strings.Join(revoche(t, p.d), "\n")
	primaChiusa := soloRevisioni(t, p.d, chiusa)
	for _, x := range []int64{id, chiusa} {
		if err := b.SpostaVenditaNelCestino(ctx, x, chi); err != nil {
			t.Fatal(err)
		}
	}
	vede("nel cestino", false)
	// La foto negata scrive la sua riga «denied» (D-100 estesa), il PDF negato niente.
	if got := righeAudit(t, p.d, "sale.staff_photo_viewed", id); len(got) != len(foto)+1 {
		t.Errorf("foto negata: %v", got)
	}
	if got := len(righeDocumento(t, p)); got != pdf {
		t.Errorf("PDF nel cestino: %d righe, prima %d", got, pdf)
	}
	// Le azioni sulla vendita nel cestino: tutte rifiutate, niente scritto.
	audit := conta(t, p.d, `SELECT count(*) FROM eventi_audit`)
	for nome, err := range map[string]error{
		"correzione": correggiErr(p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Nel cestino")),
		"chiusura":   chiudiErr(p.v, id, StatoReso, testo("2026-11-20"), testo("Motivo")),
		"revoca 1":   revocaErr(p.v, id, e1.Revisione, testo("Motivo")),
		"revoca 2":   revocaErr(p.v, id, e2.Revisione, testo("Motivo")),
		"emissione":  func() error { _, err := p.v.Emetti(ctx, id, chi); return err }(),
		"modifica":   p.v.ModificaBozza(ctx, id, minimo(), chi),
		"elimina":    p.v.EliminaBozza(ctx, id, chi),
		"foto":       func() error { _, err := p.v.FotoAllegata(ctx, id, p.immagine(t, 9), chi); return err }(),
		"rimozione":  p.v.RimuoviFoto(ctx, id, "1", chi),
		"riapertura": p.v.Riapri(ctx, chiusa, testo("Motivo"), chi),
	} {
		atteso := ErrVenditaNonTrovata
		switch nome {
		case "revoca 1", "revoca 2":
			atteso = ErrRevocaNonConsentita
		case "riapertura":
			atteso = ErrNonChiusa
		}
		if !errors.Is(err, atteso) {
			t.Errorf("%s: %v, atteso %v", nome, err, atteso)
		}
	}
	if conta(t, p.d, `SELECT count(*) FROM eventi_audit`) != audit {
		t.Error("un'azione su una vendita nel cestino ha scritto")
	}
	// Revisioni, foto, sigilli e revoche come prima; della vendita sono cambiati solo i due segni e l'audit.
	if got := soloRevisioni(t, p.d, id) + "\n" + strings.Join(revoche(t, p.d), "\n"); got != prima {
		t.Errorf("revisioni cambiate:\n%s\nprima\n%s", got, prima)
	}
	if got := soloRevisioni(t, p.d, chiusa); got != primaChiusa {
		t.Errorf("revisioni della chiusa cambiate:\n%s\nprima\n%s", got, primaChiusa)
	}
	// Il ripristino riporta tutto.
	for _, x := range []int64{id, chiusa} {
		if err := b.RipristinaDalCestino(ctx, buste.FamigliaVendite, x, chi); err != nil {
			t.Fatal(err)
		}
	}
	vede("ripristinata", true)
	if err := p.v.Riapri(ctx, chiusa, testo("Motivo della riapertura"), chi); err != nil {
		t.Errorf("riapertura dopo il ripristino: %v", err)
	}
}
