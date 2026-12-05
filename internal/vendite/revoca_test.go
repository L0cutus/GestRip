package vendite

import (
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/db"
)

// La revoca del link di una revisione (slice 155, VEN-26 parte interna), come OnlineSales.revoke_public_access/3,
// SaleRevisionRevocation.changeset/2 e i test di online_sales_test.exs («public token reads and revocation are audited and
// fail closed», «a sale in the trash takes no revocation») e di sales_live_test.exs («the owner revokes one revision with a
// reason and only that link stops», «a reason is required and is at most 2000 characters», «a second revocation from
// another open page is refused without a crash», «a sale moved to the trash meanwhile is not revoked») dello standalone a
// go-baseline. Tutti i dati sono inventati.

// corretta è una vendita emessa con una foto e corretta un'ora dopo (revisioni 1 e 2): dà l'id e le due emissioni;
// l'orologio va avanti di un'altra ora (2026-11-20T11:00).
func corretta(t *testing.T, p provaFoto) (int64, Emissione, Emissione) {
	t.Helper()
	id := crea(t, p.v, minimo("sale_on", "2026-09-05", "internal_notes", "Nota interna inventata"))
	p.allega(t, id, 1)
	e1 := emetti(t, p.v, id)
	p.o.Sposta(time.Hour)
	e2 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Anello corretto"))
	p.o.Sposta(time.Hour)
	return id, e1, e2
}

const istanteRevoca = "2026-11-20T11:00:00.000000Z"

// revoche sono le righe di revoche_revisioni_vendite come «revisione:motivo:ora», nell'ordine dell'id.
func revoche(t *testing.T, d *db.DB) []string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT revisione_vendita_id, motivo, revocata_il FROM revoche_revisioni_vendite ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var r int64
		var m, il string
		if err := righe.Scan(&r, &m, &il); err != nil {
			t.Fatal(err)
		}
		v = append(v, sid(r)+":"+m+":"+il)
	}
	return v
}

// tuttoComEra è la vendita con revisioni, foto, sigilli, audit e contatori (istantanea) più le revoche.
func tuttoComEra(t *testing.T, d *db.DB, id int64) string {
	t.Helper()
	return istantanea(t, d, id) + strings.Join(revoche(t, d), "\n")
}

func revocaErr(v *Vendite, vendita, revisione int64, motivo *string) error {
	return v.Revoca(ctx, vendita, revisione, motivo, chi)
}

// inventario: VEN-26
// Il titolare revoca il link della revisione 1 di una vendita corretta: una revoca con il motivo ripulito e l'ora; la
// vendita, le revisioni, le foto, i sigilli e i contatori come prima; una riga sale.public_access_revoked sulla
// sale_revision con l'id della revisione, l'attore e nessun dato (mai il token né la sua impronta, in nessuna tabella
// tranne l'impronta della revisione). La scheda mostra la revoca solo sotto la revisione 1. Una seconda revoca della stessa
// revisione è ErrGiaRevocata e non cambia niente; la revisione 2 (la corrente) si revoca a parte.
func TestRevocaLink(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	// Una bozza prima: la vendita non ha lo stesso id della sua revisione 1 (l'audit deve nominare la revisione).
	crea(t, p.v, minimo("item_description", "Bozza inventata"))
	id, e1, e2 := corretta(t, p)
	if id == e1.Revisione {
		t.Fatal("vendita e revisione con lo stesso id")
	}
	prima := istantanea(t, p.d, id)
	if err := revocaErr(p.v, id, e1.Revisione, testo("  QR sbagliato\r\nnel pacco 　")); err != nil {
		t.Fatal(err)
	}
	if got := revoche(t, p.d); len(got) != 1 || got[0] != sid(e1.Revisione)+":QR sbagliato\r\nnel pacco:"+istanteRevoca {
		t.Errorf("revoche %q", got)
	}
	// L'istantanea cambia solo nel conto dell'audit (una riga in più).
	if got := istantanea(t, p.d, id); got != strings.Replace(prima, "audit 5 ", "audit 6 ", 1) || !strings.Contains(prima, "audit 5 ") {
		t.Errorf("è cambiato altro:\n%s\n%s", prima, got)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_access_revoked' AND risorsa = 'sale_revision'
		AND id_risorsa = ? AND esito = 'ok' AND dati = '{}' AND attore = ?`, sid(e1.Revisione), chi.Attore); n != 1 {
		t.Errorf("righe d'audit %d", n)
	}
	for _, tok := range []string{e1.Token, e2.Token} {
		if dove := tokenNelDatabase(t, p.d, tok); len(dove) != 0 {
			t.Errorf("token nel database: %v", dove)
		}
		impronta := hex.EncodeToString(ImprontaToken(tok))
		if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE instr(lower(dati), ?) > 0 OR instr(lower(id_risorsa), ?) > 0`, impronta, impronta); n != 0 {
			t.Errorf("impronta del token nell'audit: %d", n)
		}
	}
	s, err := p.v.Dettaglio(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Revisioni) != 2 || s.Revisioni[0].Revoca == nil || s.Revisioni[0].Revoca.Motivo != "QR sbagliato\r\nnel pacco" ||
		s.Revisioni[0].Revoca.Il.Format(db.FormatoIstante) != istanteRevoca || s.Revisioni[1].Revoca != nil {
		t.Errorf("scheda %+v", s.Revisioni)
	}
	dopo := tuttoComEra(t, p.d, id)
	p.o.Sposta(time.Minute)
	if err := revocaErr(p.v, id, e1.Revisione, testo("Di nuovo")); !errors.Is(err, ErrGiaRevocata) {
		t.Errorf("seconda revoca: %v", err)
	}
	if got := tuttoComEra(t, p.d, id); got != dopo {
		t.Errorf("la seconda revoca ha cambiato qualcosa:\n%s\n%s", dopo, got)
	}
	if err := revocaErr(p.v, id, e2.Revisione, testo("Correzione sbagliata")); err != nil {
		t.Fatal(err)
	}
	if got := revoche(t, p.d); len(got) != 2 || got[1] != sid(e2.Revisione)+":Correzione sbagliata:2026-11-20T11:01:00.000000Z" {
		t.Errorf("revoche %q", got)
	}
}

// inventario: VEN-26
// Lo stato della vendita non conta (come lo standalone): si revoca il link di una vendita chiusa, e la vendita resta chiusa.
func TestRevocaSuUnaChiusa(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := chiusaDiProva(t, p, StatoAnnullata)
	var rev int64
	if err := p.d.Lettura.QueryRow(`SELECT id FROM revisioni_vendite WHERE vendita_id = ?`, id).Scan(&rev); err != nil {
		t.Fatal(err)
	}
	prima := colonne(t, p.d, id)
	if err := revocaErr(p.v, id, rev, testo("Annullata e QR da spegnere")); err != nil {
		t.Fatal(err)
	}
	if got := colonne(t, p.d, id); !maps.Equal(got, prima) {
		t.Errorf("la vendita è cambiata:\n%v\n%v", prima, got)
	}
	if got := revoche(t, p.d); len(got) != 1 {
		t.Errorf("revoche %q", got)
	}
}

// inventario: VEN-26
// I rifiuti: una revisione di un'altra vendita, che non c'è, di una vendita che non c'è o nel cestino è
// ErrRevocaNonConsentita, anche con il motivo vuoto (la revisione si guarda prima); il motivo mancante, vuoto, di soli spazi
// Unicode o di 2001 grafemi è ErrMotivoRevoca, anche su una revisione già revocata (il motivo si guarda prima del doppione);
// 2000 grafemi scritti con 4000 caratteri passano. Ogni volta niente cambia.
func TestRevocaRifiuti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-06", "item_description", "Spilla inventata"))
	ea := emetti(t, p.v, altra)
	buttata := crea(t, p.v, minimo("sale_on", "2026-09-07", "item_description", "Collana inventata"))
	eb := emetti(t, p.v, buttata)
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, buttata)
	if err := revocaErr(p.v, id, e2.Revisione, testo("Già revocata prima")); err != nil {
		t.Fatal(err)
	}
	stato := func() string {
		return tuttoComEra(t, p.d, id) + "|" + tuttoComEra(t, p.d, altra) + "|" + tuttoComEra(t, p.d, buttata)
	}
	prima := stato()
	lungo := strings.Repeat("é", 2001)
	for nome, c := range map[string]struct {
		vendita, revisione int64
		motivo             *string
		atteso             error
	}{
		"revisione d'altri":           {id, ea.Revisione, testo("QR"), ErrRevocaNonConsentita},
		"revisione d'altri e vuoto":   {id, ea.Revisione, testo(""), ErrRevocaNonConsentita},
		"vendita d'altri":             {altra, e1.Revisione, testo("QR"), ErrRevocaNonConsentita},
		"revisione assente":           {id, 999999, testo("QR"), ErrRevocaNonConsentita},
		"revisione zero":              {id, 0, testo("QR"), ErrRevocaNonConsentita},
		"vendita assente":             {999999, e1.Revisione, testo("QR"), ErrRevocaNonConsentita},
		"cestino":                     {buttata, eb.Revisione, testo("Troppo tardi"), ErrRevocaNonConsentita},
		"cestino e motivo mancante":   {buttata, eb.Revisione, nil, ErrRevocaNonConsentita},
		"motivo mancante":             {id, e1.Revisione, nil, ErrMotivoRevoca},
		"motivo vuoto":                {id, e1.Revisione, testo(""), ErrMotivoRevoca},
		"motivo di spazi":             {id, e1.Revisione, testo(" \t\r\n 　"), ErrMotivoRevoca},
		"motivo di 2001":              {id, e1.Revisione, &lungo, ErrMotivoRevoca},
		"già revocata e motivo vuoto": {id, e2.Revisione, testo(" "), ErrMotivoRevoca},
		"già revocata":                {id, e2.Revisione, testo("Di nuovo"), ErrGiaRevocata},
	} {
		if err := revocaErr(p.v, c.vendita, c.revisione, c.motivo); !errors.Is(err, c.atteso) {
			t.Errorf("%s: %v, atteso %v", nome, err, c.atteso)
		}
		if got := stato(); got != prima {
			t.Fatalf("%s: è cambiato qualcosa", nome)
		}
	}
	giusto := " " + strings.Repeat("é", 2000) + " "
	if err := revocaErr(p.v, id, e1.Revisione, &giusto); err != nil {
		t.Fatalf("2000 grafemi: %v", err)
	}
	if got := revoche(t, p.d); len(got) != 2 || got[1] != sid(e1.Revisione)+":"+strings.TrimSpace(giusto)+":"+istanteRevoca {
		t.Errorf("revoca dei 2000 grafemi: %d righe", len(got))
	}
}

// inventario: VEN-26
// La guardia dell'INSERT da sola, dentro una transazione: una revisione di un'altra vendita o di una vendita finita nel
// cestino non prende la revoca (ErrRevocaNonConsentita), una già revocata nemmeno (ErrGiaRevocata); la revisione giusta sì.
func TestScriviRevocaGuardia(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-06", "item_description", "Spilla inventata"))
	ea := emetti(t, p.v, altra)
	prova := func(nome string, prepara string, vendita, revisione int64, atteso error) {
		t.Helper()
		tx := txScrittura(t, p.d)
		defer func() { _ = tx.Rollback() }()
		if prepara != "" {
			if _, err := tx.ExecContext(ctx, prepara, vendita); err != nil {
				t.Fatal(err)
			}
		}
		if err := scriviRevoca(ctx, tx, vendita, revisione, "Motivo", istanteRevoca); !errors.Is(err, atteso) || (atteso == nil) != (err == nil) {
			t.Errorf("%s: %v, atteso %v", nome, err, atteso)
		}
	}
	prova("d'altri", "", id, ea.Revisione, ErrRevocaNonConsentita)
	prova("vendita d'altri", "", altra, e1.Revisione, ErrRevocaNonConsentita)
	prova("cestino", `UPDATE vendite SET cancellata_il = '2026-11-20T09:00:00.000000Z' WHERE id = ?`, id, e1.Revisione, ErrRevocaNonConsentita)
	prova("già revocata", `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il)
		SELECT r.id, 'Prima', '2026-11-20T09:00:00.000000Z' FROM revisioni_vendite r WHERE r.vendita_id = ? AND r.numero_revisione = 1`,
		id, e1.Revisione, ErrGiaRevocata)
	prova("giusta", "", id, e2.Revisione, nil)
	if got := revoche(t, p.d); len(got) != 0 {
		t.Errorf("revoche rimaste dopo il Rollback: %q", got)
	}
}

// inventario: VEN-26, VEN-32
// Un guasto dell'INSERT della revoca o della riga d'audit annulla tutto: niente revoca, niente audit; tolto il guasto la
// revoca riesce.
func TestRevocaFallitaNonLasciaNiente(t *testing.T) {
	for nome, guasto := range map[string]string{
		"revoca": `CREATE TRIGGER guasto BEFORE INSERT ON revoche_revisioni_vendite BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
		"audit":  `CREATE TRIGGER guasto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'sale.public_access_revoked' BEGIN SELECT RAISE(ABORT, 'guasto'); END`,
	} {
		t.Run(nome, func(t *testing.T) {
			p := provaConFoto(t)
			profiloProva(t, p.d, nil)
			id, e1, _ := corretta(t, p)
			prima := tuttoComEra(t, p.d, id)
			eseguiSQL(t, p.d, guasto)
			err := revocaErr(p.v, id, e1.Revisione, testo("QR"))
			if err == nil || errors.Is(err, ErrGiaRevocata) || errors.Is(err, ErrRevocaNonConsentita) || errors.Is(err, ErrMotivoRevoca) {
				t.Fatalf("revocata con il guasto: %v", err)
			}
			if got := tuttoComEra(t, p.d, id); got != prima {
				t.Errorf("è rimasto qualcosa:\n%s\n%s", prima, got)
			}
			eseguiSQL(t, p.d, `DROP TRIGGER guasto`)
			if err := revocaErr(p.v, id, e1.Revisione, testo("QR")); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// inventario: VEN-26
// Otto revoche insieme della stessa revisione, con motivi diversi: ne riesce una sola, le altre sono ErrGiaRevocata; una
// revoca e una riga d'audit.
func TestRevocheConcorrenti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, _ := corretta(t, p)
	const quante = 8
	via := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, quante)
	for i := range quante {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-via
			errs[i] = p.v.Revoca(context.Background(), id, e1.Revisione, testo("Revoca "+string(rune('A'+i))), chi)
		}()
	}
	close(via)
	wg.Wait()
	riuscite := 0
	for i, err := range errs {
		switch {
		case err == nil:
			riuscite++
		case !errors.Is(err, ErrGiaRevocata):
			t.Errorf("%d: %v", i, err)
		}
	}
	if riuscite != 1 {
		t.Errorf("revoche riuscite %d", riuscite)
	}
	if got := revoche(t, p.d); len(got) != 1 {
		t.Errorf("revoche %q", got)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.public_access_revoked'`); n != 1 {
		t.Errorf("righe d'audit %d", n)
	}
}

// inventario: VEN-15, VEN-26
// Una revoca scritta non si modifica né si cancella, e non si riscrive con un INSERT (i trigger della 0009 e della 0027):
// la revoca non si annulla.
func TestRevocaNonSiAnnulla(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, _ := corretta(t, p)
	if err := revocaErr(p.v, id, e1.Revisione, testo("QR")); err != nil {
		t.Fatal(err)
	}
	prima := tuttoComEra(t, p.d, id)
	for _, q := range []string{
		`UPDATE revoche_revisioni_vendite SET motivo = 'altro'`,
		`DELETE FROM revoche_revisioni_vendite`,
		`INSERT OR REPLACE INTO revoche_revisioni_vendite (id, revisione_vendita_id, motivo, revocata_il) SELECT id, revisione_vendita_id, 'altro', revocata_il FROM revoche_revisioni_vendite`,
	} {
		if _, err := p.d.Scrittura.ExecContext(ctx, q); err == nil {
			t.Errorf("%s: riuscita", q)
		}
	}
	if got := tuttoComEra(t, p.d, id); got != prima {
		t.Errorf("la revoca è cambiata:\n%s\n%s", prima, got)
	}
}
