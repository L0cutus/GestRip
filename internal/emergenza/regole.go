// Package emergenza è il registro di emergenza (T4.14): gli incassi scritti a mano quando il registratore telematico
// è fermo. Questo file (slice 179, EME-05, EME-06, EME-23) ha solo le regole fiscali, come funzioni pure senza
// database né pagine, copiate dallo standalone a go-baseline (emergency_register/entry.ex, event.ex,
// emergency_register.ex, emergency_documents.ex, jobs/clock.ex):
//   - lo scorporo dell'IVA in centesimi interi (Entry.split/2): aliquota 0 → tutto imponibile; altrimenti imponibile =
//     arrotondamento di lordo×100/(100+aliquota) con la metà lontano da zero, IVA = lordo − imponibile (il resto, mai
//     una seconda divisione). In Elixir gli interi non hanno limite: qui il prodotto si fa a 128 bit (math/bits), così
//     anche il massimo int64 e il suo negativo (lo storno) si scorporano giusti;
//   - il modulo della riga (Entry.changeset/1 con il cast/3 di Ecto 3.14.2): un campo vuoto o di soli spazi Unicode
//     (empty_values) prende il predefinito dello struct: nil per i campi senza predefinito (descrizione, cliente,
//     importo, matricola), 22 per l'aliquota, «contanti» per il pagamento, il motivo predefinito per l'evento; descrizione e cliente ripuliti ai bordi (String.trim/1) e
//     contati in grafemi; l'importo scritto (gross_euros) non si ripulisce: fino a 20 byte, la forma
//     \A[0-9]+(?:[.,][0-9]{1,2})?\z, ×100 esatto, fino al massimo int64; zero passa la forma e cade sul campo dei
//     centesimi (validate_number di gross_cents). Il campo gross_cents mandato a mano non si legge (scelta tecnica 11
//     del piano T4.14): senza importo scritto la riga è «Importo obbligatorio.»;
//   - aliquote e pagamenti ammessi (validate_allowed/3 su get_field/2: anche il valore predefinito passa dal controllo);
//   - l'evento (Event.open_changeset/3, motivo predefinito della D-178) e il motivo dello storno (reversal_reason/1:
//     ripulito, obbligatorio, al massimo 255 **byte**, non grafemi);
//   - i formati: importi con la virgola per le pagine (Entry.euros/1) e con il punto per documenti e CSV
//     (EmergencyDocuments.amount/1), date e ore nel fuso di Roma (Clock.stamp/1, Clock.format/2).
//
// Le chiavi dei campi sono quelle del modulo dello standalone; i messaggi sono i testi del catalogo it dello
// standalone (accanto, il msgid inglese di Ecto) o quelli scritti nel codice dello standalone.
package emergenza

import (
	"math/bits"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/rivo/uniseg"
)

// Chiavi dei campi, come nel modulo dello standalone.
const (
	CampoDescrizione = "description"
	CampoImporto     = "gross_euros"
	CampoCentesimi   = "gross_cents" // solo l'errore dello zero: il campo non si legge dal modulo
	CampoAliquota    = "vat_rate_percent"
	CampoPagamento   = "payment_method"
	CampoCliente     = "customer_name"
	CampoMotivo      = "reason"
	CampoMatricola   = "recorder_serial"
)

// Messaggi.
const (
	MsgImportoNonValido     = "Importo non valido."
	MsgImportoObbligatorio  = "Importo obbligatorio."
	MsgImportoNonPositivo   = "Deve essere maggiore di 0." // must be greater than %{number}, su gross_cents
	MsgValoreNonAmmesso     = "Valore non ammesso."
	MsgValoreNonValido      = "Valore non valido."  // is invalid (cast_integer/1 fallito)
	MsgObbligatorio         = "Campo obbligatorio." // can't be blank
	MsgMotivoStornoMancante = "Serve un motivo per lo storno."
	MsgMotivoStornoLungo    = "Motivo dello storno troppo lungo."
)

// MsgTroppoLungo è «should be at most %{count} character(s)» in italiano.
func MsgTroppoLungo(n int) string { return "Troppo lungo (massimo " + strconv.Itoa(n) + " caratteri)." }

const (
	// MotivoPredefinito è il motivo di un evento aperto senza motivo (D-178; lo standalone «Billy non disponibile»).
	MotivoPredefinito = "Registratore telematico non disponibile"
	// AliquotaPredefinita e PagamentoPredefinito sono i default dello schema Entry.
	AliquotaPredefinita  = 22
	PagamentoPredefinito = "contanti"
	// MassimoTesto è il massimo di descrizione, cliente, motivo e matricola (in grafemi) e del motivo dello storno (in
	// byte).
	MassimoTesto = 255
	// massimoTestoImporto è il massimo dell'importo scritto, in byte.
	massimoTestoImporto = 20
)

// Errore è il rifiuto di un campo: la chiave del campo e il messaggio da mostrare sotto.
type Errore struct {
	Campo, Messaggio string
}

func (e *Errore) Error() string { return e.Messaggio }

// Aliquota è un'aliquota IVA del modulo con la sua etichetta.
type Aliquota struct {
	Percento  int
	Etichetta string
}

// Pagamento è un pagamento del modulo: il valore scritto nella riga e l'etichetta.
type Pagamento struct {
	Valore, Etichetta string
}

// Aliquote sono le aliquote ammesse, nell'ordine del modulo (vat_options/0).
func Aliquote() []Aliquota {
	return []Aliquota{{22, "22%"}, {10, "10%"}, {4, "4%"}, {0, "0% / Esente"}}
}

// Pagamenti sono i pagamenti ammessi, nell'ordine del modulo (payment_options/0).
func Pagamenti() []Pagamento {
	return []Pagamento{{"contanti", "Contanti"}, {"pos", "POS"}, {"bonifico", "Bonifico"}, {"non_riscosso", "Non riscosso"}}
}

// EtichettaPagamento è l'etichetta del modulo di un pagamento (D-175); un valore sconosciuto resta com'è.
func EtichettaPagamento(v string) string {
	for _, p := range Pagamenti() {
		if p.Valore == v {
			return p.Etichetta
		}
	}
	return v
}

// Scorpora è Entry.split/2: dal lordo in centesimi l'imponibile e l'IVA, con imponibile + IVA = lordo. Il quoziente
// e il resto si calcolano sul valore assoluto a 128 bit (troncare verso zero e prendere il resto col segno del
// dividendo, come div/2 e rem/2, è la stessa cosa sul modulo); la metà va lontano da zero, poi torna il segno.
// Un'aliquota negativa non è un'aliquota: come la clausola di Elixir che non c'è, si ferma.
func Scorpora(lordo int64, aliquota int) (imponibile, iva int64) {
	if aliquota == 0 {
		return lordo, 0
	}
	if aliquota < 0 {
		panic("emergenza: aliquota negativa")
	}
	d := uint64(100 + aliquota)
	m := uint64(lordo)
	if lordo < 0 {
		m = -m // anche il minimo int64: 2⁶³ sta in uint64
	}
	alto, basso := bits.Mul64(m, 100)
	q, r := bits.Div64(alto, basso, d) // alto ≤ 50 < d: niente panico
	if 2*r >= d {
		q++
	}
	// q ≤ m·100/101 < 2⁶³: sta in int64 con il segno.
	imponibile = int64(q)
	if lordo < 0 {
		imponibile = -imponibile
	}
	return imponibile, lordo - imponibile
}

// formaImporto è @amount_format dello standalone: cifre ASCII, poi virgola o punto con una o due cifre.
var formaImporto = regexp.MustCompile(`\A[0-9]+(?:[.,][0-9]{1,2})?\z`)

// vuoto è empty_trimmed_string?/1 di Ecto: vuoto o di soli spazi Unicode.
func vuoto(s string) bool { return ripulisci(s) == "" }

// ripulisci è String.trim/1.
func ripulisci(s string) string { return strings.TrimFunc(s, unicode.IsSpace) }

// LeggiImporto è l'importo scritto della riga (cast_gross/1 con cents/1 e validate_gross/1), in centesimi. Vuoto o di
// soli spazi: «Importo obbligatorio.»; più di 20 byte, fuori forma o oltre il massimo int64: «Importo non valido.»;
// zero: «Deve essere maggiore di 0.» sul campo dei centesimi. Il testo non si ripulisce: uno spazio è fuori forma.
func LeggiImporto(testo string) (int64, *Errore) {
	if vuoto(testo) {
		return 0, &Errore{CampoImporto, MsgImportoObbligatorio}
	}
	if len(testo) > massimoTestoImporto || !formaImporto.MatchString(testo) {
		return 0, &Errore{CampoImporto, MsgImportoNonValido}
	}
	interi, decimali, _ := strings.Cut(strings.Replace(testo, ",", ".", 1), ".")
	decimali = (decimali + "00")[:2]
	c, err := strconv.ParseUint(interi+decimali, 10, 64) // al più 20 cifre: o sta in uint64 o è fuori limite
	if err != nil || c > 1<<63-1 {
		return 0, &Errore{CampoImporto, MsgImportoNonValido}
	}
	if c == 0 {
		return 0, &Errore{CampoCentesimi, MsgImportoNonPositivo}
	}
	return int64(c), nil
}

// formaIntero è quello che Integer.parse/1 legge per intero: un segno facoltativo e cifre ASCII.
var formaIntero = regexp.MustCompile(`\A[+-]?[0-9]+\z`)

// LeggiAliquota è il campo vat_rate_percent: cast_integer/1 di Ecto (meno di 32 byte, Integer.parse/1 per intero),
// poi validate_allowed/3. nil (il campo non è arrivato), vuoto o di soli spazi: vale il predefinito dello struct (22);
// un testo che non è un intero: «Valore non valido.» (e il valore resta il predefinito, ammesso).
func LeggiAliquota(testo *string) (int, *Errore) {
	if testo == nil || vuoto(*testo) {
		return AliquotaPredefinita, nil
	}
	if len(*testo) >= 32 || !formaIntero.MatchString(*testo) {
		return 0, &Errore{CampoAliquota, MsgValoreNonValido}
	}
	n, err := strconv.Atoi(*testo) // legge anche il «+»; oltre i 64 bit non è comunque un'aliquota
	if err == nil {
		for _, a := range Aliquote() {
			if a.Percento == n {
				return n, nil
			}
		}
	}
	return 0, &Errore{CampoAliquota, MsgValoreNonAmmesso}
}

// LeggiPagamento è il campo payment_method: nil, vuoto o di soli spazi vale il predefinito dello struct («contanti»);
// altrimenti il valore non si ripulisce e deve essere uno di quelli ammessi, se no «Valore non ammesso.».
func LeggiPagamento(testo *string) (string, *Errore) {
	if testo == nil || vuoto(*testo) {
		return PagamentoPredefinito, nil
	}
	for _, p := range Pagamenti() {
		if p.Valore == *testo {
			return *testo, nil
		}
	}
	return "", &Errore{CampoPagamento, MsgValoreNonAmmesso}
}

// testoFacoltativo è blank_to_nil/1 dopo il cast: nil se manca, vuoto o di spazi, altrimenti ripulito.
func testoFacoltativo(p *string) *string {
	if p == nil || vuoto(*p) {
		return nil
	}
	t := ripulisci(*p)
	return &t
}

func troppoLungo(s string) bool { return uniseg.GraphemeClusterCount(s) > MassimoTesto }

// ModuloRiga è il modulo di una riga libera: nil, il campo non è arrivato. Busta, numero, anno, evento, autore,
// imponibile e IVA non ci sono: li decide il server.
type ModuloRiga struct {
	Descrizione, Importo, Aliquota, Pagamento, Cliente *string
}

// Riga è una riga letta dal modulo, con lo scorporo fatto.
type Riga struct {
	Descrizione     string
	Lordo           int64
	Aliquota        int
	Imponibile, IVA int64
	Pagamento       string
	Cliente         *string
}

// RigaRifiutata sono gli errori dei campi (chiave del campo → messaggio), come il changeset rifiutato.
type RigaRifiutata struct {
	Errori map[string]string
}

func (r *RigaRifiutata) Error() string { return "emergenza: riga rifiutata" }

// LeggiRiga è Entry.changeset/1 su un modulo: tutti gli errori insieme, ognuno sul suo campo; lo scorporo solo se la
// riga è valida (put_split/1).
func LeggiRiga(m ModuloRiga) (Riga, *RigaRifiutata) {
	errori := map[string]string{}
	var r Riga
	if d := testoFacoltativo(m.Descrizione); d == nil {
		errori[CampoDescrizione] = MsgObbligatorio
	} else if troppoLungo(*d) {
		errori[CampoDescrizione] = MsgTroppoLungo(MassimoTesto)
	} else {
		r.Descrizione = *d
	}
	r.Cliente = testoFacoltativo(m.Cliente)
	if r.Cliente != nil && troppoLungo(*r.Cliente) {
		errori[CampoCliente] = MsgTroppoLungo(MassimoTesto)
	}
	var importo string
	if m.Importo != nil {
		importo = *m.Importo
	}
	var err *Errore
	if r.Lordo, err = LeggiImporto(importo); err != nil {
		errori[err.Campo] = err.Messaggio
	}
	if r.Aliquota, err = LeggiAliquota(m.Aliquota); err != nil {
		errori[err.Campo] = err.Messaggio
	}
	if r.Pagamento, err = LeggiPagamento(m.Pagamento); err != nil {
		errori[err.Campo] = err.Messaggio
	}
	if len(errori) > 0 {
		return Riga{}, &RigaRifiutata{Errori: errori}
	}
	r.Imponibile, r.IVA = Scorpora(r.Lordo, r.Aliquota)
	return r, nil
}

// Evento è un evento letto dal modulo di apertura.
type Evento struct {
	Motivo    string
	Matricola *string
}

// LeggiEvento è Event.open_changeset/3 sui due campi: il motivo ripulito, vuoto o assente → MotivoPredefinito; la
// matricola ripulita, vuota = nessuna; tutti e due al massimo 255 grafemi.
func LeggiEvento(motivo, matricola *string) (Evento, *RigaRifiutata) {
	errori := map[string]string{}
	e := Evento{Motivo: MotivoPredefinito, Matricola: testoFacoltativo(matricola)}
	if m := testoFacoltativo(motivo); m != nil {
		e.Motivo = *m
	}
	if troppoLungo(e.Motivo) {
		errori[CampoMotivo] = MsgTroppoLungo(MassimoTesto)
	}
	if e.Matricola != nil && troppoLungo(*e.Matricola) {
		errori[CampoMatricola] = MsgTroppoLungo(MassimoTesto)
	}
	if len(errori) > 0 {
		return Evento{}, &RigaRifiutata{Errori: errori}
	}
	return e, nil
}

// LeggiMotivoStorno è reversal_reason/1: ripulito, obbligatorio, al massimo 255 byte (non grafemi).
func LeggiMotivoStorno(motivo *string) (string, *Errore) {
	m := testoFacoltativo(motivo)
	switch {
	case m == nil:
		return "", &Errore{CampoMotivo, MsgMotivoStornoMancante}
	case len(*m) > MassimoTesto:
		return "", &Errore{CampoMotivo, MsgMotivoStornoLungo}
	}
	return *m, nil
}

// importo scrive i centesimi con il separatore dei decimali sep: il meno davanti, niente migliaia, due decimali.
func importo(c int64, sep byte) string {
	m := uint64(c)
	segno := ""
	if c < 0 {
		m, segno = -m, "-"
	}
	dec := m % 100
	return segno + strconv.FormatUint(m/100, 10) + string(sep) + string(rune('0'+dec/10)) + string(rune('0'+dec%10))
}

// Euro è Entry.euros/1, l'importo delle pagine: «12,20», «-12,20», «0,05».
func Euro(c int64) string { return importo(c, ',') }

// Importo è EmergencyDocuments.amount/1, l'importo di ricevuta, riepilogo e CSV: «12.20».
func Importo(c int64) string { return importo(c, '.') }

// Timbro è Clock.stamp/1 nel fuso di Roma: «gg/mm/aaaa hh:mm» (pagine, ricevuta, riepilogo).
func Timbro(t time.Time) string { return clock.Timbro(t) }

// Ora è l'ora della riga sulla pagina, «hh:mm» a Roma.
func Ora(t time.Time) string { return clock.Formatta(t, "15:04") }

// DataCSV, OraCSV e IstanteCSV sono le colonne data, ora e created_at del CSV, a Roma.
func DataCSV(t time.Time) string    { return clock.Formatta(t, "2006-01-02") }
func OraCSV(t time.Time) string     { return clock.Formatta(t, "15:04:05") }
func IstanteCSV(t time.Time) string { return clock.Formatta(t, "2006-01-02 15:04:05") }

// AnnoDocumento è l'anno della numerazione di una riga scritta all'istante t: quello del negozio (Clock.today/1).
func AnnoDocumento(t time.Time) int { return clock.DataDi(t).Anno }
