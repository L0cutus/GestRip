package buste

import (
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
)

// Le impostazioni della home scritte dalla sezione «Operatività» della pagina del negozio (slice 169, ADM-03), come
// Settings.Operator.put/2 dello standalone (go-baseline, settings/operator.ex): i giorni della finestra «in scadenza»,
// i due interruttori della lista e la grandezza delle foto della galleria. Le regole sono quelle della lettura (indice.go,
// una sola funzione per lettura e scrittura): i giorni non si rifiutano mai, si riportano in 1-365 e un testo illeggibile
// vale 7; un interruttore è acceso solo con «true», «1» o «on» (un campo che manca è spento); la galleria «S», «M» o «L»,
// altrimenti «M». Un solo audit con i nomi delle chiavi cambiate sul testo salvato, mai i valori.

const azioneOperativita = "settings.operator_updated"

// moduloOperativita è il modulo operator[<campo>]: i campi dati, come testo.
func moduloOperativita(kv ...string) ModuloOperativita {
	m := ModuloOperativita{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		m[kv[i]] = &v
	}
	return m
}

func salvaOperativita(t *testing.T, b *Buste, m ModuloOperativita) {
	t.Helper()
	if err := b.SalvaOperativita(ctx, m, chi); err != nil {
		t.Fatalf("SalvaOperativita: %v", err)
	}
}

// salvateOperativita dà le quattro chiavi come sono nella tabella: «12|1|0|M», «∅» per una riga che non c'è.
func salvateOperativita(t *testing.T, d *db.DB) string {
	t.Helper()
	var out []string
	for _, k := range []string{ChiaveGiorniScadenza, ChiaveMostraPronte, ChiaveMostraConsegnate, ChiaveGalleriaDim} {
		var v string
		if err := d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = ?`, k).Scan(&v); err != nil {
			v = "∅"
		}
		out = append(out, v)
	}
	return strings.Join(out, "|")
}

func impostazioniHome(t *testing.T, b *Buste) ImpostazioniHome {
	t.Helper()
	i, err := b.LeggiImpostazioniHome(ctx)
	if err != nil {
		t.Fatalf("LeggiImpostazioniHome: %v", err)
	}
	return i
}

// inventario: ADM-03
// Salvare scrive le quattro chiavi («1»/«0» per gli interruttori, i giorni come intero) e una riga
// «settings.operator_updated» su «settings/operator» con l'attore e i nomi delle chiavi il cui testo salvato cambia: la
// prima volta tutte e quattro (una riga che non c'è è cambiata), una conferma identica nessuna, poi solo quelle toccate.
// Mai i valori nel registro. La home legge subito quello che si è salvato.
func TestOperativitaSalvaEAudit(t *testing.T) {
	b, d, _ := prova(t)
	if got := salvateOperativita(t, d); got != "∅|∅|∅|∅" {
		t.Fatalf("partenza %s", got)
	}
	salvaOperativita(t, b, moduloOperativita("due_days", "12", "show_ready", "true", "show_delivered", "false", "gallery_size", "L"))
	if got := salvateOperativita(t, d); got != "12|1|0|L" {
		t.Fatalf("salvate %s", got)
	}
	if got := ultimoAudit(t, d, azioneOperativita); got != azioneOperativita+`|settings|operator|ok|{"changed":["scadenza_giorni","home_mostra_pronte","home_mostra_consegnate","galleria_dim"]}` {
		t.Fatalf("audit %q", got)
	}
	if got := valore(t, d, `SELECT attore FROM eventi_audit WHERE azione = ?`, azioneOperativita); got != chi.Attore {
		t.Fatalf("attore %v", got)
	}
	if i := impostazioniHome(t, b); i != (ImpostazioniHome{GiorniScadenza: 12, MostraPronte: true, MostraConsegnate: false, GalleriaDim: "L"}) {
		t.Fatalf("la home legge %+v", i)
	}
	salvaOperativita(t, b, moduloOperativita("due_days", "12", "show_ready", "true", "show_delivered", "false", "gallery_size", "L"))
	if got := ultimoAudit(t, d, azioneOperativita); got != azioneOperativita+`|settings|operator|ok|{"changed":[]}` {
		t.Fatalf("conferma identica %q", got)
	}
	salvaOperativita(t, b, moduloOperativita("due_days", "12", "show_ready", "false", "show_delivered", "false", "gallery_size", "S"))
	if got := ultimoAudit(t, d, azioneOperativita); got != azioneOperativita+`|settings|operator|ok|{"changed":["home_mostra_pronte","galleria_dim"]}` {
		t.Fatalf("due campi %q", got)
	}
	if got := salvateOperativita(t, d); got != "12|0|0|S" {
		t.Fatalf("dopo %s", got)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, azioneOperativita); n != 3 {
		t.Fatalf("righe d'audit %d", n)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ? AND (dati LIKE '%12%' OR dati LIKE '%"S"%' OR dati LIKE '%"L"%')`, azioneOperativita); n != 0 {
		t.Fatal("l'audit porta un valore")
	}
}

// inventario: ADM-03
// I giorni non si rifiutano: si riportano in 1-365 (0 a 1, 366 a 365, un negativo a 1, un intero oltre i 64 bit al suo
// estremo); un testo da cui non si legge un intero per intero («7abc», con spazi, con la virgola, vuoto) vale 7; il segno
// e gli zeri davanti vanno bene (Integer.parse/1 senza resto). Si salva il valore già riportato.
func TestOperativitaGiorniRiportati(t *testing.T) {
	b, d, _ := prova(t)
	for _, c := range []struct{ scritto, salvato string }{
		{"0", "1"}, {"366", "365"}, {"-5", "1"}, {"7abc", "7"}, {"abc", "7"}, {"", "7"}, {" 30", "7"}, {"4,5", "7"},
		{"+20", "20"}, {"007", "7"}, {"365", "365"}, {"1", "1"}, {"99999999999999999999999", "365"}, {"-99999999999999999999999", "1"},
	} {
		salvaOperativita(t, b, moduloOperativita("due_days", c.scritto, "show_ready", "true", "show_delivered", "true", "gallery_size", "M"))
		if got := salvateOperativita(t, d); got != c.salvato+"|1|1|M" {
			t.Errorf("%q: salvate %s, atteso %s", c.scritto, got, c.salvato)
		}
	}
}

// inventario: ADM-03
// Un interruttore è acceso solo con «true», «1» o «on» (checked/1): un campo che manca, «false», «0», «yes» o «TRUE» è
// spento. La galleria tiene solo «S», «M» o «L» esatti: «X», «m», vuoto o nessun campo è «M». Un modulo senza i giorni
// vale 7 (non tiene il valore salvato: Map.get/2 dà nil). Un campo che non è un testo (nil: una lista o una mappa) vale
// come un campo che manca.
func TestOperativitaInterruttoriEGalleria(t *testing.T) {
	b, d, _ := prova(t)
	for _, c := range []struct {
		nome    string
		m       ModuloOperativita
		salvate string
	}{
		{"on e 1", moduloOperativita("due_days", "10", "show_ready", "on", "show_delivered", "1", "gallery_size", "S"), "10|1|1|S"},
		{"caselle mancanti", moduloOperativita("due_days", "10", "gallery_size", "L"), "10|0|0|L"},
		{"false e 0", moduloOperativita("due_days", "10", "show_ready", "false", "show_delivered", "0", "gallery_size", "L"), "10|0|0|L"},
		{"altre parole", moduloOperativita("due_days", "10", "show_ready", "yes", "show_delivered", "TRUE", "gallery_size", "L"), "10|0|0|L"},
		{"galleria X", moduloOperativita("due_days", "10", "show_ready", "true", "show_delivered", "true", "gallery_size", "X"), "10|1|1|M"},
		{"galleria minuscola", moduloOperativita("due_days", "10", "show_ready", "true", "show_delivered", "true", "gallery_size", "l"), "10|1|1|M"},
		{"galleria vuota", moduloOperativita("due_days", "10", "show_ready", "true", "show_delivered", "true", "gallery_size", ""), "10|1|1|M"},
		{"senza galleria né giorni", moduloOperativita("show_ready", "true", "show_delivered", "true"), "7|1|1|M"},
		{"non testo", ModuloOperativita{"due_days": nil, "show_ready": nil, "show_delivered": nil, "gallery_size": nil}, "7|0|0|M"},
		{"vuoto", ModuloOperativita{}, "7|0|0|M"},
	} {
		salvaOperativita(t, b, moduloOperativita("due_days", "30", "show_ready", "true", "show_delivered", "true", "gallery_size", "L"))
		salvaOperativita(t, b, c.m)
		if got := salvateOperativita(t, d); got != c.salvate {
			t.Errorf("%s: salvate %s, attese %s", c.nome, got, c.salvate)
		}
	}
}

// inventario: ADM-03
// Le chiavi cambiate si confrontano sul testo salvato, non sul valore riparato: una riga con «abc» e una con «7» si leggono
// tutte e due 7, ma salvare 7 sopra «abc» è un cambio (changed_keys/1). Lo stesso per un interruttore salvato «si» (letto
// acceso) e la galleria «m» (letta «M»).
func TestOperativitaCambiateSulTestoSalvato(t *testing.T) {
	b, d, _ := prova(t)
	for k, v := range map[string]string{ChiaveGiorniScadenza: "abc", ChiaveMostraPronte: "si", ChiaveMostraConsegnate: "1", ChiaveGalleriaDim: "m"} {
		esegui(t, d, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, '2026-01-01T00:00:00Z')`, k, v)
	}
	if i := impostazioniHome(t, b); i != (ImpostazioniHome{GiorniScadenza: 7, MostraPronte: true, MostraConsegnate: true, GalleriaDim: "M"}) {
		t.Fatalf("lettura riparata %+v", i)
	}
	salvaOperativita(t, b, moduloOperativita("due_days", "7", "show_ready", "true", "show_delivered", "true", "gallery_size", "M"))
	if got := ultimoAudit(t, d, azioneOperativita); got != azioneOperativita+`|settings|operator|ok|{"changed":["scadenza_giorni","home_mostra_pronte","galleria_dim"]}` {
		t.Fatalf("audit %q", got)
	}
	if got := salvateOperativita(t, d); got != "7|1|1|M" {
		t.Fatalf("salvate %s", got)
	}
}

// inventario: ADM-03
// Tutto o niente: se la riga del registro non si scrive non cambia nessuna delle quattro chiavi.
func TestOperativitaTuttoONiente(t *testing.T) {
	b, d, _ := prova(t)
	salvaOperativita(t, b, moduloOperativita("due_days", "12", "show_ready", "true", "show_delivered", "false", "gallery_size", "M"))
	esegui(t, d, `CREATE TRIGGER no_operativita BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'settings.operator_updated' BEGIN SELECT RAISE(ABORT, 'no'); END`)
	if err := b.SalvaOperativita(ctx, moduloOperativita("due_days", "30", "show_ready", "false", "show_delivered", "true", "gallery_size", "L"), chi); err == nil {
		t.Fatal("l'audit non si scrive e il salvataggio è riuscito")
	}
	if got := salvateOperativita(t, d); got != "12|1|0|M" {
		t.Fatalf("il salvataggio fallito ha cambiato le chiavi: %s", got)
	}
}
