package vendite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/rivo/uniseg"
)

// La bozza di una vendita (slice 150, VEN-04…VEN-07), come Sale.draft_changeset/2, OnlineSales.create_draft/2,
// update_draft/3 e delete_draft/2 dello standalone a go-baseline. Il changeset di Ecto 3.14.2 si porta com'è, perché i
// casi limite si vedono nei dati:
//   - cast/3 sui campi di @draft_fields più price_euros: un campo che non arriva non cambia; vuoto o di soli spazi
//     Unicode vale nil (empty_trimmed_string?); è un cambio solo se il valore letto è diverso dal salvato; un campo che
//     non si legge (una lista o una mappa nel modulo, una data o un intero illeggibili) è «Valore non valido.» e non
//     cambia. La data è cast_date/1 di Ecto: Date.from_iso8601/1 (il segno davanti, l'anno zero e i negativi
//     compresi), altrimenti NaiveDateTime.from_iso8601/1 tenendo il giorno (con «T» o lo spazio, frazioni e fuso
//     facoltativi), o le tre parti sale[sale_on][year|month|day] (DataDaiPezzi); l'intero è cast_integer/1: meno di
//     32 byte e Integer.parse/1 letto per intero (il segno, gli zeri davanti, nessuno spazio);
//   - trim_strings: i soli cambi di testo si ripuliscono dagli spazi ai bordi (String.trim/1), e un valore ripulito
//     uguale al salvato non è più un cambio (put_change/3);
//   - validate_required su data, canale, articolo, acquirente e mesi di garanzia, sul valore che resterebbe e solo per
//     i campi senza un errore di cast;
//   - validate_sale_date (anno fino al 9987, con il testo della D-142), validate_inclusion del canale, i numeri e le lunghezze (in grafemi):
//     solo sui cambi;
//   - cast_price_euros: il prezzo scritto in euro (Money.cents/1) diventa i centesimi e toglie il testo importato;
//     svuotato toglie centesimi e testo; non toccato lascia tutti e due; un importo che non lo è resta sul campo con il
//     suo messaggio. price_cents è nel cast (un modulo forgiato lo può mandare): si legge come intero e deve essere
//     almeno 0, senza toccare il testo importato;
//   - i CHECK del database: tutti coperti dalle validazioni, tranne l'intervallo delle date dal 0001-01-01
//     (valid_sale_date_range): una data prima, valida per il changeset, è «Valore non valido.» quando il resto è buono.
// La scrittura e la sua riga d'audit (sale.draft_created, sale.draft_updated, sale.draft_deleted: attore, risorsa
// «sale», l'id, esito «ok», dati vuoti) stanno in una transazione: se la riga non si scrive, niente cambia. La modifica
// e l'eliminazione rileggono la vendita nella transazione: solo una bozza fuori dal cestino (fetch_sale/2 e
// require_status/2).

// I messaggi dei campi: quelli di Ecto sono i testi del catalogo it dello standalone (slice 220; accanto, il msgid
// inglese); la data fuori intervallo, che lo standalone mostra in inglese («is outside the supported range», fuori dal
// catalogo), è in italiano per la D-142; il prezzo ha il suo.
const (
	MsgObbligatorio      = "Campo obbligatorio."                                               // can't be blank
	MsgNonValido         = "Valore non valido."                                                // is invalid
	MsgAlmenoZero        = "Almeno 0."                                                         // must be greater than or equal to %{number}
	MsgAlMassimo120      = "Al massimo 120."                                                   // must be less than or equal to %{number}
	MsgDataFuoriAmbito   = "Data fuori dall'intervallo consentito (al massimo il 31/12/9987)." // D-142
	MsgPrezzoNonValido   = "Prezzo non valido: scrivi l'importo in euro, per esempio 150 oppure 150,50."
	annoMassimoVendita   = 9987
	dataMinimaVendita    = "0001-01-01" // valid_sale_date_range
	mesiGaranziaIniziali = 24           // il default dello schema
	mesiGaranziaMassimi  = 120
)

// MsgTroppoLungo è «should be at most %{count} character(s)» in italiano.
func MsgTroppoLungo(n int) string { return "Troppo lungo (massimo " + strconv.Itoa(n) + " caratteri)." }

// Gli errori della modifica e dell'eliminazione che non sono del modulo.
var (
	// ErrNonInBozza: la vendita non è (più) una bozza (require_status/2, «must be draft»).
	ErrNonInBozza = errors.New("vendite: la vendita non è una bozza")
)

type tipoCampo int

const (
	campoTesto tipoCampo = iota
	campoData
	campoIntero
)

// campoBozza è un campo di @draft_fields: il nome nel modulo (sale[<Chiave>], lo stesso dello standalone), la colonna,
// il tipo e la lunghezza massima in grafemi (0: nessuna).
type campoBozza struct {
	Chiave, Colonna string
	tipo            tipoCampo
	massimo         int
}

// campiBozza sono @draft_fields, nell'ordine dello standalone.
var campiBozza = []campoBozza{
	{"sale_on", "data_vendita", campoData, 0},
	{"channel", "canale", campoTesto, 0},
	{"item_description", "descrizione", campoTesto, 2000},
	{"serial_number", "numero_serie", campoTesto, 255},
	{"price_cents", "prezzo_centesimi", campoIntero, 0},
	{"warranty_months", "mesi_garanzia", campoIntero, 0},
	{"buyer_display_name", "acquirente_nome", campoTesto, 255},
	{"buyer_address", "acquirente_indirizzo", campoTesto, 255},
	{"buyer_postal_code", "acquirente_cap", campoTesto, 20},
	{"buyer_city", "acquirente_citta", campoTesto, 120},
	{"buyer_province", "acquirente_provincia", campoTesto, 20},
	{"buyer_email", "acquirente_email", campoTesto, 255},
	{"buyer_phone", "acquirente_telefono", campoTesto, 80},
	{"buyer_fiscal_id", "acquirente_id_fiscale", campoTesto, 40},
	{"internal_notes", "note_interne", campoTesto, 0},
}

// Il campo virtuale del prezzo in euro e la colonna del testo importato.
const (
	chiavePrezzoEuro = "price_euros"
	chiaveCentesimi  = "price_cents"
	chiaveTesto      = "price_text" // non è nel cast: la tocca solo cast_price_euros
	colonnaTesto     = "prezzo_testo"
)

// obbligatori è validate_required/2 di draft_changeset.
var obbligatori = []string{"sale_on", "channel", "item_description", "buyer_display_name", "warranty_months"}

// ModuloBozza sono i campi arrivati con il modulo, per nome (sale[<chiave>]): un testo, o nil se il campo è arrivato in
// una forma che non è un testo. Un campo che non c'è non è arrivato.
type ModuloBozza map[string]*string

// BozzaRifiutata è un salvataggio che il changeset ha rifiutato: gli errori per campo, solo per i campi arrivati (il
// modulo li mostra solo così, used_input?/1), e i valori da rimettere nel modulo (input_value/3: il cambio, il testo
// scritto se non è un cambio, altrimenti il salvato).
type BozzaRifiutata struct {
	Errori map[string][]string
	Valori map[string]string
}

func (e *BozzaRifiutata) Error() string { return "vendite: bozza rifiutata" }

// datiBozza sono i valori salvati di una vendita, per chiave del modulo, già scritti come li legge il cast (testi com'è,
// date ISO, interi in decimale); nil per NULL. price_euros è price_input/2 (with_price_euros/1), price_text il testo
// importato.
type datiBozza map[string]*string

// IngressoEuro è price_input/2: il testo importato se, tolti gli spazi, non è vuoto; altrimenti i centesimi come
// «120,50» (Money.euros/2 con la virgola); nil senza prezzo.
func IngressoEuro(testo *string, centesimi *int64) *string {
	if testo != nil && strings.TrimFunc(*testo, unicode.IsSpace) != "" {
		return testo
	}
	if centesimi == nil {
		return nil
	}
	c := *centesimi
	s := strconv.FormatInt(c/100, 10) + "," + strconv.FormatInt(c%100/10, 10) + strconv.FormatInt(c%10, 10)
	return &s
}

// vuoto dice se un testo del modulo vale «niente» per il cast di Ecto (empty_trimmed_string?).
func vuoto(s string) bool { return strings.TrimFunc(s, unicode.IsSpace) == "" }

// formatoImporto è @amount_format di Money: cifre ASCII, poi virgola o punto e al più due decimali.
var formatoImporto = regexp.MustCompile(`\A[0-9]+(?:[.,][0-9]{1,2})?\z`)

// Centesimi è Money.cents/1: i centesimi esatti di un importo semplice di al più 20 byte che sta in un intero a 64 bit;
// false altrimenti. È la stessa regola di buste.Centesimi (questo pacchetto non importa internal/buste): lo controlla
// TestCentesimiDelleVenditeComeLeBuste in internal/web.
func Centesimi(testo string) (int64, bool) {
	if len(testo) > 20 || !formatoImporto.MatchString(testo) {
		return 0, false
	}
	intero, decimali, _ := strings.Cut(strings.ReplaceAll(testo, ",", "."), ".")
	n, ok := new(big.Int).SetString(intero+(decimali + "00")[:2], 10)
	if !ok || !n.IsInt64() {
		return 0, false
	}
	return n.Int64(), true
}

// reData è la forma che Date.from_iso8601/1 legge (la stessa di buste.DataISO): un segno facoltativo, quattro cifre
// per l'anno, mese e giorno di due cifre; dopo, facoltativa, l'ora che NaiveDateTime.from_iso8601/1 legge (cast_date/1
// di Ecto la prova quando la data da sola non va): «T» o uno spazio, ore, minuti e secondi di due cifre, una frazione
// con il punto o la virgola, il fuso «Z», ±hh:mm, ±hhmm o ±hh, che si scarta.
var reData = regexp.MustCompile(`^([+-]?)([0-9]{4})-([0-9]{2})-([0-9]{2})` +
	`(?:[T ]([0-9]{2}):([0-9]{2}):([0-9]{2})(?:[.,][0-9]+)?(Z|[+-]([0-9]{2})(?::?([0-9]{2}))?)?)?$`)

// leggiData è il cast :date di un testo: la data scritta come Date.to_iso8601/1 (senza il «+», con il «-» per un anno
// sotto lo zero) e il suo anno; false se non è un giorno del calendario ISO o se l'ora o il fuso non stanno nei loro
// limiti (ore fino a 23, minuti e secondi fino a 59, niente «-00:00»).
func leggiData(s string) (string, int, bool) {
	m := reData.FindStringSubmatch(s)
	if m == nil {
		return "", 0, false
	}
	n := func(i int) int { x, _ := strconv.Atoi(m[i]); return x }
	// Le parti che mancano si leggono 0: senza ora e senza fuso (o con «Z») i controlli passano da soli.
	if n(5) > 23 || n(6) > 59 || n(7) > 59 || n(9) > 23 || n(10) > 59 || m[8] == "-00:00" {
		return "", 0, false
	}
	anno := n(2)
	if m[1] == "-" {
		anno = -anno
	}
	return dataISO(anno, n(3), n(4))
}

// dataISO è Date.new/3 del calendario ISO scritta come Date.to_iso8601/1, con il suo anno; l'anno arriva sempre di quattro
// cifre (leggiData lo legge così, DataDaiPezzi lo riporta lì).
func dataISO(anno, mese, giorno int) (string, int, bool) {
	if mese < 1 || mese > 12 || giorno < 1 || giorno > giorniDelMese(anno, mese) {
		return "", 0, false
	}
	iso := fmt.Sprintf("%04d-%02d-%02d", abs(anno), mese, giorno)
	if anno < 0 {
		iso = "-" + iso
	}
	return iso, anno, true
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// reParte è quello che to_i/1 di Ecto.Type legge da una parte della data: Integer.parse/1 per intero.
var reParte = regexp.MustCompile(`^[+-]?[0-9]+$`)

// DataDaiPezzi è cast_date/1 di una mappa sale[sale_on][year|month|day] (nil: la parte non è arrivata o non è un testo):
// le tre parti uguali e vuote sono il campo vuoto (""); altrimenti, se tutte e tre sono interi (Integer.parse/1 per
// intero) di un giorno che esiste, la data come testo da leggere con il cast; nil («Valore non valido.») in ogni altro
// caso, anche con una parte mancante. Date.new/3 accetta qualunque anno intero (misurato sullo standalone, banco
// s150a): un anno oltre il 9999 diventa il 9996 o il 9999 (stesso bisestile), che validate_sale_date ferma con la D-142
// come lo standalone; uno sotto il -9999 diventa il -9996 o il -9999, che il CHECK delle date ferma come lo standalone.
// Mese e giorno li controlla dataISO: con lo stesso bisestile il 29 febbraio vale come sull'anno vero.
func DataDaiPezzi(anno, mese, giorno *string) *string {
	if anno == nil || mese == nil || giorno == nil {
		return nil
	}
	if *anno == "" && *mese == "" && *giorno == "" {
		vuota := ""
		return &vuota
	}
	var x [3]*big.Int
	for i, p := range []string{*anno, *mese, *giorno} {
		if !reParte.MatchString(p) {
			return nil
		}
		x[i], _ = new(big.Int).SetString(p, 10)
	}
	// Mese e giorno fuori dai 64 bit non sono di nessun giorno; il resto dei limiti lo controlla dataISO.
	if !x[1].IsInt64() || !x[2].IsInt64() {
		return nil
	}
	m, g := int(x[1].Int64()), x[2].Int64()
	bisestile := divisibile(x[0], 4) && (!divisibile(x[0], 100) || divisibile(x[0], 400))
	y := 0
	switch {
	case x[0].Cmp(big.NewInt(9999)) > 0:
		y = 9999
	case x[0].Cmp(big.NewInt(-9999)) < 0:
		y = -9999
	default:
		y = int(x[0].Int64())
	}
	if (y == 9999 || y == -9999) && bisestile {
		y = y / 9999 * 9996 // l'anno vero è fuori dai quattro numeri: uno dello stesso segno e dello stesso bisestile
	}
	iso, _, ok := dataISO(y, m, int(g))
	if !ok {
		return nil
	}
	return &iso
}

// divisibile dice se n è un multiplo di d (anche negativo).
func divisibile(n *big.Int, d int64) bool {
	return new(big.Int).Mod(n, big.NewInt(d)).Sign() == 0
}

// giorniDelMese è Calendar.ISO.days_in_month/2 (bisestili proleptici).
func giorniDelMese(anno, mese int) int {
	switch mese {
	case 2:
		if anno%4 == 0 && (anno%100 != 0 || anno%400 == 0) {
			return 29
		}
		return 28
	case 4, 6, 9, 11:
		return 30
	}
	return 31
}

// reIntero è quello che Integer.parse/1 legge per intero: un segno facoltativo e cifre ASCII.
var reIntero = regexp.MustCompile(`^[+-]?[0-9]+$`)

// leggiIntero è cast_integer/1 di Ecto su un testo: meno di 32 byte e Integer.parse/1 per intero; in decimale senza
// segno «+» né zeri davanti (fino a 31 cifre, oltre i 64 bit); false se non è un intero.
func leggiIntero(s string) (string, bool) {
	if len(s) >= 32 || !reIntero.MatchString(s) {
		return "", false
	}
	n, _ := new(big.Int).SetString(s, 10) // SetString legge anche il «+»
	return n.String(), true
}

func stessoValore(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func testoDi(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// changeset è Sale.draft_changeset/2 sui dati salvati (una vendita nuova: i default dello schema): i cambi per colonna
// del database (nil = NULL) o il rifiuto, ed eventualmente l'errore del CHECK delle date (ultimo, dopo le validazioni).
func changeset(m ModuloBozza, dati datiBozza) (map[string]*string, *BozzaRifiutata) {
	errori := map[string][]string{}
	aggiungi := func(k, msg string) { errori[k] = append(errori[k], msg) }
	cambi := map[string]*string{}
	tipi := map[string]tipoCampo{chiavePrezzoEuro: campoTesto}
	chiavi := []string{chiavePrezzoEuro}
	for _, c := range campiBozza {
		tipi[c.Chiave] = c.tipo
		chiavi = append(chiavi, c.Chiave)
	}
	anni := map[string]int{} // l'anno della data letta, per validate_sale_date
	// cast/3
	for _, k := range chiavi {
		v, arrivato := m[k]
		if !arrivato {
			continue
		}
		if v == nil {
			aggiungi(k, MsgNonValido)
			continue
		}
		var nuovo *string
		if !vuoto(*v) {
			switch tipi[k] {
			case campoTesto:
				nuovo = v
			case campoData:
				iso, anno, ok := leggiData(*v)
				if !ok {
					aggiungi(k, MsgNonValido)
					continue
				}
				nuovo, anni[k] = &iso, anno
			case campoIntero:
				n, ok := leggiIntero(*v)
				if !ok {
					aggiungi(k, MsgNonValido)
					continue
				}
				nuovo = &n
			}
		}
		if !stessoValore(nuovo, dati[k]) {
			cambi[k] = nuovo
		}
	}
	// trim_strings: solo i cambi di testo, e un valore ripulito uguale al salvato non è più un cambio (put_change/3).
	for _, k := range chiavi {
		v, ok := cambi[k]
		if !ok || v == nil || tipi[k] != campoTesto {
			continue
		}
		t := strings.TrimFunc(*v, unicode.IsSpace)
		if stessoValore(&t, dati[k]) {
			delete(cambi, k)
		} else {
			cambi[k] = &t
		}
	}
	// put_change/3: un valore uguale al salvato toglie il cambio.
	metti := func(k string, v *string) {
		if stessoValore(v, dati[k]) {
			delete(cambi, k)
		} else {
			cambi[k] = v
		}
	}
	// validate_required/3, sul valore che resterebbe, per i campi senza un errore.
	for _, k := range obbligatori {
		v, cambiato := cambi[k]
		if !cambiato {
			v = dati[k]
		}
		if (v == nil || vuoto(*v)) && len(errori[k]) == 0 {
			aggiungi(k, MsgObbligatorio)
		}
	}
	// validate_sale_date
	if v := cambi["sale_on"]; v != nil && anni["sale_on"] > annoMassimoVendita {
		aggiungi("sale_on", MsgDataFuoriAmbito)
	}
	// validate_inclusion(:channel, @channels)
	if v := cambi["channel"]; v != nil && !contiene(canali, *v) {
		aggiungi("channel", MsgNonValido)
	}
	// cast_price_euros
	if v, cambiato := cambi[chiavePrezzoEuro]; cambiato {
		switch c, ok := Centesimi(testoDi(v)); {
		case v == nil:
			metti(chiaveCentesimi, nil)
			metti(chiaveTesto, nil)
		case !ok:
			aggiungi(chiavePrezzoEuro, MsgPrezzoNonValido)
		default:
			s := strconv.FormatInt(c, 10)
			metti(chiaveCentesimi, &s)
			metti(chiaveTesto, nil)
		}
	}
	// validate_number di price_cents e warranty_months, sui cambi.
	if v := cambi[chiaveCentesimi]; v != nil && strings.HasPrefix(*v, "-") {
		aggiungi(chiaveCentesimi, MsgAlmenoZero)
	}
	if v := cambi["warranty_months"]; v != nil {
		n, _ := new(big.Int).SetString(*v, 10)
		switch {
		case n.Sign() < 0:
			aggiungi("warranty_months", MsgAlmenoZero)
		case n.Cmp(big.NewInt(mesiGaranziaMassimi)) > 0:
			aggiungi("warranty_months", MsgAlMassimo120)
		}
	}
	// validate_length/3, in grafemi.
	for _, c := range campiBozza {
		if v := cambi[c.Chiave]; c.massimo > 0 && v != nil && uniseg.GraphemeClusterCount(*v) > c.massimo {
			aggiungi(c.Chiave, MsgTroppoLungo(c.massimo))
		}
	}
	// I CHECK del database girano solo con il changeset valido: l'unico che le validazioni non coprono è l'intervallo
	// delle date (un anno zero o negativo). Dei centesimi forgiati oltre i 64 bit SQLite non tiene il valore: lo standalone
	// cadrebbe sull'INSERT, il Go lo rifiuta sul campo.
	if len(errori) == 0 {
		if v := cambi["sale_on"]; v != nil && *v < dataMinimaVendita {
			aggiungi("sale_on", MsgNonValido)
		}
		if v := cambi[chiaveCentesimi]; v != nil {
			if _, err := strconv.ParseInt(*v, 10, 64); err != nil {
				aggiungi(chiaveCentesimi, MsgNonValido)
			}
		}
	}
	if len(errori) == 0 {
		return cambi, nil
	}
	return nil, rifiuto(m, dati, cambi, errori)
}

func contiene(elenco []string, v string) bool {
	for _, x := range elenco {
		if x == v {
			return true
		}
	}
	return false
}

// rifiuto scrive il rifiuto: gli errori dei soli campi arrivati e i valori del modulo come input_value/3.
func rifiuto(m ModuloBozza, dati datiBozza, cambi map[string]*string, errori map[string][]string) *BozzaRifiutata {
	r := &BozzaRifiutata{Errori: map[string][]string{}, Valori: map[string]string{}}
	for k, e := range errori {
		if _, arrivato := m[k]; arrivato {
			r.Errori[k] = e
		}
	}
	chiavi := []string{chiavePrezzoEuro}
	for _, c := range campiBozza {
		chiavi = append(chiavi, c.Chiave)
	}
	for _, k := range chiavi {
		switch v, cambiato := cambi[k]; {
		case cambiato:
			r.Valori[k] = testoDi(v)
		case m[k] != nil:
			r.Valori[k] = *m[k]
		default:
			r.Valori[k] = testoDi(dati[k])
		}
	}
	return r
}

// datiNuova sono i default di %Sale{}: solo i mesi di garanzia.
func datiNuova() datiBozza {
	mesi := strconv.Itoa(mesiGaranziaIniziali)
	return datiBozza{"warranty_months": &mesi}
}

// ValoriNuovaBozza sono i valori del modulo di una vendita nuova (new_sale/0: %Sale{sale_on: Clock.today()}): la data di
// oggi (AAAA-MM-GG, in negozio), i mesi di garanzia del default, il resto vuoto.
func ValoriNuovaBozza(oggi string) map[string]string {
	v := map[string]string{chiavePrezzoEuro: ""}
	for _, c := range campiBozza {
		v[c.Chiave] = ""
	}
	v["sale_on"], v["warranty_months"] = oggi, strconv.Itoa(mesiGaranziaIniziali)
	return v
}

// ValoriBozza sono i valori del modulo della vendita s (to_form(draft_changeset(sale, %{}))): quelli salvati, con il
// prezzo come price_input/2.
func ValoriBozza(s Scheda) map[string]string {
	v := map[string]string{}
	for k, x := range datiDellaScheda(s) {
		v[k] = testoDi(x)
	}
	return v
}

func datiDellaScheda(s Scheda) datiBozza {
	cent := func(p *int64) *string {
		if p == nil {
			return nil
		}
		x := strconv.FormatInt(*p, 10)
		return &x
	}
	mesi := strconv.FormatInt(s.MesiGaranzia, 10)
	data, canale, descr, acq := s.DataVendita, s.Canale, s.Descrizione, s.Acquirente
	return datiBozza{"sale_on": &data, "channel": &canale, "item_description": &descr, "serial_number": s.NumeroSerie,
		chiaveCentesimi: cent(s.PrezzoCentesimi), "warranty_months": &mesi, "buyer_display_name": &acq,
		"buyer_address": s.Indirizzo, "buyer_postal_code": s.CAP, "buyer_city": s.Citta, "buyer_province": s.Provincia,
		"buyer_email": s.Email, "buyer_phone": s.Telefono, "buyer_fiscal_id": s.IDFiscale, "internal_notes": s.NoteInterne,
		chiaveTesto: s.PrezzoTesto, chiavePrezzoEuro: IngressoEuro(s.PrezzoTesto, s.PrezzoCentesimi)}
}

// colonnaDi è la colonna della chiave di un cambio.
func colonnaDi(k string) string {
	if k == chiaveTesto {
		return colonnaTesto
	}
	for _, c := range campiBozza {
		if c.Chiave == k {
			return c.Colonna
		}
	}
	return ""
}

// valoreSQL è il cambio come lo scrive il database: NULL o il testo, che una colonna INTEGER delle tabelle STRICT
// converte in intero (il changeset ha già rifiutato quello che non sta nei 64 bit).
func valoreSQL(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

// CreaBozza è create_draft/2: la vendita nuova in bozza con la sua riga sale.draft_created; dà l'id. Un modulo
// rifiutato non scrive niente e dà *BozzaRifiutata.
func (v *Vendite) CreaBozza(ctx context.Context, m ModuloBozza, c audit.Contesto) (int64, error) {
	cambi, rif := changeset(m, datiNuova())
	if rif != nil {
		return 0, rif
	}
	adesso := v.adesso()
	// I mesi di garanzia che non cambiano restano al DEFAULT 24 dello schema, come il default di Ecto.
	cols := []string{"stato", "creato_il", "aggiornato_il"}
	args := []any{StatoBozza, adesso, adesso}
	for _, k := range chiaviOrdinate(cambi) {
		cols, args = append(cols, colonnaDi(k)), append(args, valoreSQL(cambi[k]))
	}
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	res, err := tx.ExecContext(ctx, `INSERT INTO vendite (`+strings.Join(cols, ", ")+`) VALUES (?`+
		strings.Repeat(", ?", len(cols)-1)+`)`, args...)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.draft_created", "sale", id, "ok", nil); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// chiaviOrdinate sono le chiavi dei cambi nell'ordine dei campi (price_text in fondo): una query sempre uguale.
func chiaviOrdinate(cambi map[string]*string) []string {
	var k []string
	for _, c := range campiBozza {
		if _, ok := cambi[c.Chiave]; ok {
			k = append(k, c.Chiave)
		}
	}
	if _, ok := cambi[chiaveTesto]; ok {
		k = append(k, chiaveTesto)
	}
	return k
}

// leggiPerScrivere legge nella transazione lo stato e i valori della vendita id fuori dal cestino (fetch_sale/2), con
// anno e numero del documento (nil per una bozza).
func leggiPerScrivere(ctx context.Context, tx *sql.Tx, id int64) (string, Scheda, error) {
	var s Scheda
	err := tx.QueryRowContext(ctx, `SELECT v.stato, v.anno_documento, v.numero_documento, v.data_vendita, v.canale, v.descrizione, v.numero_serie, v.prezzo_centesimi,
		v.prezzo_testo, v.mesi_garanzia, v.acquirente_nome, v.acquirente_indirizzo, v.acquirente_cap, v.acquirente_citta,
		v.acquirente_provincia, v.acquirente_email, v.acquirente_telefono, v.acquirente_id_fiscale, v.note_interne
		FROM vendite v WHERE v.id = ? AND v.cancellata_il IS NULL`, id).Scan(&s.Stato, &s.Anno, &s.Numero, &s.DataVendita, &s.Canale,
		&s.Descrizione, &s.NumeroSerie, &s.PrezzoCentesimi, &s.PrezzoTesto, &s.MesiGaranzia, &s.Acquirente, &s.Indirizzo,
		&s.CAP, &s.Citta, &s.Provincia, &s.Email, &s.Telefono, &s.IDFiscale, &s.NoteInterne)
	if errors.Is(err, sql.ErrNoRows) {
		return "", Scheda{}, ErrVenditaNonTrovata
	}
	if err != nil {
		return "", Scheda{}, err
	}
	return s.Stato, s, nil
}

// ModificaBozza è update_draft/3: riscrive i campi cambiati della bozza id (senza cambi niente UPDATE e aggiornato_il
// resta, come repo.update/1) e scrive sale.draft_updated. ErrVenditaNonTrovata se non c'è o è nel cestino,
// ErrNonInBozza se non è più una bozza, *BozzaRifiutata per un modulo rifiutato: in tutti e tre i casi niente cambia.
func (v *Vendite) ModificaBozza(ctx context.Context, id int64, m ModuloBozza, c audit.Contesto) error {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stato, s, err := leggiPerScrivere(ctx, tx, id)
	if err != nil {
		return err
	}
	if stato != StatoBozza {
		return ErrNonInBozza
	}
	cambi, rif := changeset(m, datiDellaScheda(s))
	if rif != nil {
		return rif
	}
	if len(cambi) > 0 {
		var sets []string
		var args []any
		for _, k := range chiaviOrdinate(cambi) {
			sets, args = append(sets, colonnaDi(k)+" = ?"), append(args, valoreSQL(cambi[k]))
		}
		sets, args = append(sets, "aggiornato_il = ?"), append(args, v.adesso(), id)
		if _, err := tx.ExecContext(ctx, `UPDATE vendite SET `+strings.Join(sets, ", ")+` WHERE id = ? AND cancellata_il IS NULL`, args...); err != nil {
			return err
		}
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.draft_updated", "sale", id, "ok", nil); err != nil {
		return err
	}
	return tx.Commit()
}

// EliminaBozza è delete_draft/2: cancella davvero la riga della bozza id (le sue foto con ON DELETE CASCADE, come
// sale_photos) e scrive sale.draft_deleted. ErrVenditaNonTrovata o ErrNonInBozza come ModificaBozza.
func (v *Vendite) EliminaBozza(ctx context.Context, id int64, c audit.Contesto) error {
	tx, err := v.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stato, _, err := leggiPerScrivere(ctx, tx, id)
	if err != nil {
		return err
	}
	if stato != StatoBozza {
		return ErrNonInBozza
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM vendite WHERE id = ? AND cancellata_il IS NULL`, id); err != nil {
		return err
	}
	if err := v.reg.Scrivi(ctx, tx, c, "sale.draft_deleted", "sale", id, "ok", nil); err != nil {
		return err
	}
	return tx.Commit()
}

// adesso è l'ora di adesso come la scrive il database.
func (v *Vendite) adesso() string { return v.o.Adesso().UTC().Format(db.FormatoIstante) }
