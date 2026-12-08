package buste

import (
	"errors"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
)

// I colori della barra e la grandezza del logo (slice 172, ADM-06), come Branding.Appearance dello standalone
// (go-baseline, branding/appearance.ex e appearance_test.exs): tre chiavi di settings, navbar_bg, navbar_text e
// navbar_logo_size; i due colori devono essere #RRGGBB dopo il trim o non si salva niente; la grandezza si riporta in
// 24-64 e un testo illeggibile vale 40; la lettura passa lo stesso controllo, perché il valore finisce in uno style.

const azioneAspetto = "branding.appearance_updated"

// moduloAspetto è il modulo appearance[<campo>]: i campi dati, come testo.
func moduloAspetto(kv ...string) ModuloAspetto {
	m := ModuloAspetto{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		m[kv[i]] = &v
	}
	return m
}

// salvateAspetto dà le tre chiavi come sono nella tabella: «#123456|#fafafa|48», «∅» per una riga che non c'è.
func salvateAspetto(t *testing.T, d *db.DB) string {
	t.Helper()
	var out []string
	for _, k := range []string{ChiaveBarraSfondo, ChiaveBarraTesto, ChiaveBarraLogo} {
		var v string
		if err := d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = ?`, k).Scan(&v); err != nil {
			v = "∅"
		}
		out = append(out, v)
	}
	return strings.Join(out, "|")
}

func leggiAspetto(t *testing.T, b *Buste) Aspetto {
	t.Helper()
	a, err := b.LeggiAspetto(ctx)
	if err != nil {
		t.Fatalf("LeggiAspetto: %v", err)
	}
	return a
}

func mettiAspetto(t *testing.T, d *db.DB, chiave, v string) {
	t.Helper()
	esegui(t, d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, '2026-01-01T00:00:00Z')
		ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore`, chiave, v)
}

// inventario: ADM-06
// Un'installazione che non ha mai scelto non ha niente da applicare: nessuno style, nessuna classe; il modulo mostra i
// predefiniti della sorgente (#1a1a1a, #ffffff, 40). Le scelte salvate si rileggono; una grandezza salvata fuori dal
// cursore si riporta dentro.
func TestAspettoLettura(t *testing.T) {
	b, d, _ := prova(t)
	a := leggiAspetto(t, b)
	if a != (Aspetto{}) || a.CSS() != "" || a.Colorata() {
		t.Fatalf("mai scelto: %+v %q %v", a, a.CSS(), a.Colorata())
	}
	if v := a.ValoriModulo(); v != (ValoriAspetto{Sfondo: "#1a1a1a", Testo: "#ffffff", Grandezza: "40"}) {
		t.Fatalf("predefiniti %+v", v)
	}
	mettiAspetto(t, d, ChiaveBarraSfondo, "#123456")
	mettiAspetto(t, d, ChiaveBarraTesto, "#FAFAFA")
	mettiAspetto(t, d, ChiaveBarraLogo, "48")
	if a := leggiAspetto(t, b); a != (Aspetto{Sfondo: "#123456", Testo: "#FAFAFA", Grandezza: 48}) {
		t.Fatalf("salvate %+v", a)
	}
	if v := leggiAspetto(t, b).ValoriModulo(); v != (ValoriAspetto{Sfondo: "#123456", Testo: "#FAFAFA", Grandezza: "48"}) {
		t.Fatalf("modulo %+v", v)
	}
	mettiAspetto(t, d, ChiaveBarraLogo, "9999")
	if a := leggiAspetto(t, b); a.Grandezza != 64 {
		t.Fatalf("9999: %d", a.Grandezza)
	}
	mettiAspetto(t, d, ChiaveBarraLogo, "3")
	if a := leggiAspetto(t, b); a.Grandezza != 24 {
		t.Fatalf("3: %d", a.Grandezza)
	}
	mettiAspetto(t, d, ChiaveBarraLogo, " 50 ")
	if a := leggiAspetto(t, b); a.Grandezza != 50 {
		t.Fatalf("« 50 »: %d", a.Grandezza)
	}
	mettiAspetto(t, d, ChiaveBarraSfondo, " #abcdef\n")
	if a := leggiAspetto(t, b); a.Sfondo != "#abcdef" {
		t.Fatalf("colore con gli spazi: %q", a.Sfondo)
	}
}

// inventario: ADM-06
// Quello che l'import ha portato e non è un colore o un numero si legge come niente, mai come markup.
func TestAspettoLetturaSporca(t *testing.T) {
	b, d, _ := prova(t)
	mettiAspetto(t, d, ChiaveBarraSfondo, "red;}</style><script>alert(1)</script>")
	mettiAspetto(t, d, ChiaveBarraTesto, "#12345")
	mettiAspetto(t, d, ChiaveBarraLogo, "50px")
	a := leggiAspetto(t, b)
	if a != (Aspetto{}) || a.CSS() != "" {
		t.Fatalf("sporca: %+v %q", a, a.CSS())
	}
	for _, v := range []string{"javascript:alert(1)", "#1234567", "#GGGGGG", "123456", "", "#12 456", "＃123456"} {
		mettiAspetto(t, d, ChiaveBarraTesto, v)
		if a := leggiAspetto(t, b); a.Testo != "" {
			t.Errorf("%q letto come %q", v, a.Testo)
		}
	}
	for _, v := range []string{"9999px;position:fixed", "40.5", "", "abc", "+-5", "1e2"} {
		mettiAspetto(t, d, ChiaveBarraLogo, v)
		if a := leggiAspetto(t, b); a.Grandezza != 0 {
			t.Errorf("%q letto come %d", v, a.Grandezza)
		}
	}
}

// inventario: ADM-06
// Lo style della barra (Appearance.css/1): sfondo, inchiostro e grandezza, e niente di quello che non si è scelto; un
// solo colore scelto prende il predefinito della sorgente per l'altro; la grandezza vale anche senza colori.
// Colorata (tinted?/1) appena uno dei due colori c'è.
func TestAspettoCSS(t *testing.T) {
	for _, c := range []struct {
		a        Aspetto
		css      string
		colorata bool
	}{
		{Aspetto{Sfondo: "#123456", Testo: "#fafafa", Grandezza: 48}, "background-color:#123456;--navbar-text:#fafafa;--navbar-logo-size:48px", true},
		{Aspetto{Grandezza: 30}, "--navbar-logo-size:30px", false},
		{Aspetto{Sfondo: "#00ff00"}, "background-color:#00ff00;--navbar-text:#ffffff", true},
		{Aspetto{Testo: "#00ff00"}, "background-color:#1a1a1a;--navbar-text:#00ff00", true},
		{Aspetto{}, "", false},
	} {
		if got := c.a.CSS(); got != c.css {
			t.Errorf("%+v: %q, atteso %q", c.a, got, c.css)
		}
		if c.a.Colorata() != c.colorata {
			t.Errorf("%+v: colorata %v", c.a, c.a.Colorata())
		}
	}
}

// inventario: ADM-06
// Salvare scrive le tre chiavi e una riga «branding.appearance_updated» su «branding/appearance» con l'attore e le tre
// scelte (la grandezza come numero); un salvataggio dopo sostituisce quello di prima. I colori si tengono come sono
// scritti, dopo il trim (maiuscole comprese).
func TestAspettoSalvaEAudit(t *testing.T) {
	b, d, _ := prova(t)
	a, err := b.SalvaAspetto(ctx, moduloAspetto("navbar_bg", "#123456", "navbar_text", "#fafafa", "navbar_logo_size", "48"), chi)
	if err != nil || a != (Aspetto{Sfondo: "#123456", Testo: "#fafafa", Grandezza: 48}) {
		t.Fatalf("SalvaAspetto: %+v %v", a, err)
	}
	if got := salvateAspetto(t, d); got != "#123456|#fafafa|48" {
		t.Fatalf("salvate %s", got)
	}
	if got := ultimoAudit(t, d, azioneAspetto); got != azioneAspetto+`|branding|appearance|ok|{"bg":"#123456","size":48,"text":"#fafafa"}` {
		t.Fatalf("audit %q", got)
	}
	if got := valore(t, d, `SELECT attore FROM eventi_audit WHERE azione = ?`, azioneAspetto); got != chi.Attore {
		t.Fatalf("attore %v", got)
	}
	if _, err := b.SalvaAspetto(ctx, moduloAspetto("navbar_bg", " #ABCDEF ", "navbar_text", "#000000\n", "navbar_logo_size", "30"), chi); err != nil {
		t.Fatal(err)
	}
	if got := salvateAspetto(t, d); got != "#ABCDEF|#000000|30" {
		t.Fatalf("dopo %s", got)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, azioneAspetto); n != 2 {
		t.Fatalf("righe d'audit %d", n)
	}
	if a := leggiAspetto(t, b); a != (Aspetto{Sfondo: "#ABCDEF", Testo: "#000000", Grandezza: 30}) {
		t.Fatalf("riletto %+v", a)
	}
}

// inventario: ADM-06
// Un colore che non è #RRGGBB rifiuta tutto il salvataggio (ErrColoriNonValidi): niente scritto, niente nel registro.
// Anche un colore che manca o che non è un testo (una lista nel modulo).
func TestAspettoColoriNonValidi(t *testing.T) {
	b, d, _ := prova(t)
	mettiAspetto(t, d, ChiaveBarraSfondo, "#abcdef")
	for _, cattivo := range []*string{ptrTesto("red"), ptrTesto("#12345"), ptrTesto("#1234567"), ptrTesto("#GGGGGG"), ptrTesto("123456"), ptrTesto(""), nil, ptrTesto("#12 456")} {
		for _, campo := range []string{"navbar_bg", "navbar_text"} {
			m := moduloAspetto("navbar_bg", "#123456", "navbar_text", "#fafafa", "navbar_logo_size", "48")
			m[campo] = cattivo
			if _, err := b.SalvaAspetto(ctx, m, chi); !errors.Is(err, ErrColoriNonValidi) {
				t.Errorf("%s %v: %v", campo, cattivo, err)
			}
		}
	}
	if _, err := b.SalvaAspetto(ctx, moduloAspetto("navbar_logo_size", "50"), chi); !errors.Is(err, ErrColoriNonValidi) {
		t.Errorf("senza colori: %v", err)
	}
	if got := salvateAspetto(t, d); got != "#abcdef|∅|∅" {
		t.Fatalf("salvate %s", got)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, azioneAspetto); n != 0 {
		t.Fatalf("righe d'audit %d", n)
	}
}

func ptrTesto(s string) *string { return &s }

// inventario: ADM-06
// La grandezza non rifiuta mai: si riporta in 24-64 e vale 40 quando non è un intero intero (Integer.parse/1 senza
// resto, dopo il trim); un campo che manca o che non è un testo vale 40.
func TestAspettoGrandezza(t *testing.T) {
	b, d, _ := prova(t)
	for _, c := range []struct {
		scritto *string
		tenuta  string
	}{
		{ptrTesto("10"), "24"}, {ptrTesto("23"), "24"}, {ptrTesto("24"), "24"}, {ptrTesto("65"), "64"}, {ptrTesto("64"), "64"}, {ptrTesto("99"), "64"}, {ptrTesto("100"), "64"},
		{ptrTesto(" 50 "), "50"}, {ptrTesto("abc"), "40"}, {ptrTesto("50px"), "40"}, {ptrTesto("40.5"), "40"}, {ptrTesto(""), "40"},
		{nil, "40"}, {ptrTesto("+30"), "30"}, {ptrTesto("-5"), "24"}, {ptrTesto("007"), "24"},
		{ptrTesto("99999999999999999999999"), "64"}, {ptrTesto("-99999999999999999999999"), "24"},
	} {
		m := moduloAspetto("navbar_bg", "#123456", "navbar_text", "#fafafa")
		if c.scritto != nil {
			m["navbar_logo_size"] = c.scritto
		}
		a, err := b.SalvaAspetto(ctx, m, chi)
		if err != nil {
			t.Fatal(err)
		}
		if got := salvateAspetto(t, d); got != "#123456|#fafafa|"+c.tenuta || a.ValoriModulo().Grandezza != c.tenuta {
			t.Errorf("%v: salvata %s, attesa %s", c.scritto, got, c.tenuta)
		}
	}
	m := moduloAspetto("navbar_bg", "#123456", "navbar_text", "#fafafa")
	m["navbar_logo_size"] = nil
	if _, err := b.SalvaAspetto(ctx, m, chi); err != nil || salvateAspetto(t, d) != "#123456|#fafafa|40" {
		t.Errorf("non testo: %v %s", err, salvateAspetto(t, d))
	}
}

// inventario: ADM-06
// Tutto o niente: se la riga del registro non si scrive non cambia nessuna delle tre chiavi.
func TestAspettoTuttoONiente(t *testing.T) {
	b, d, _ := prova(t)
	if _, err := b.SalvaAspetto(ctx, moduloAspetto("navbar_bg", "#123456", "navbar_text", "#fafafa", "navbar_logo_size", "48"), chi); err != nil {
		t.Fatal(err)
	}
	esegui(t, d, `CREATE TRIGGER no_aspetto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'branding.appearance_updated' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	_, err := b.SalvaAspetto(ctx, moduloAspetto("navbar_bg", "#000000", "navbar_text", "#ffffff", "navbar_logo_size", "30"), chi)
	if err == nil || errors.Is(err, ErrColoriNonValidi) {
		t.Fatalf("l'audit non si scrive: %v", err)
	}
	if got := salvateAspetto(t, d); got != "#123456|#fafafa|48" {
		t.Fatalf("il salvataggio fallito ha cambiato le chiavi: %s", got)
	}
}
