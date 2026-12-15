package emergenza

import (
	"strconv"
	"strings"
)

// I documenti del registro come dati (slice 185, EME-18), come EmergencyDocuments dello standalone a go-baseline: qui il
// CSV dei corrispettivi (csv/1, csv_values/1, csv_row/1, csv_filename/1); ricevuta, riepilogo e pacchetto nelle slice
// 186–188. Le righe vengono da Evento (load/1): una sola lettura per documento, e il pacchetto della 188 metterà dentro
// gli stessi byte che dà CSV, dalla stessa lettura del riepilogo.

// intestazioneCSV è @csv_header.
var intestazioneCSV = []string{"numero", "anno", "data", "ora", "descrizione", "importo_lordo", "aliquota_iva", "imponibile",
	"iva", "pagamento", "cliente", "riparazione_id", "storno_di_id", "created_at"}

// NomeCSV è csv_filename/1: «evento-<id>.csv».
func NomeCSV(evento int64) string { return "evento-" + strconv.FormatInt(evento, 10) + ".csv" }

// NomePacchetto è package_filename/1: «pacchetto-evento-<id>.pdf», il riepilogo con dentro il CSV (slice 188).
func NomePacchetto(evento int64) string {
	return "pacchetto-evento-" + strconv.FormatInt(evento, 10) + ".pdf"
}

// DescrizioneCSV è @csv_description: la descrizione del CSV allegato al pacchetto (/Desc della specifica del file).
const DescrizioneCSV = "Corrispettivi emergenza CSV (trasmissione AdE)"

// CSV sono i byte del CSV di un evento con le sue righe (già per numero), come csv_bytes/1: l'intestazione e una riga
// per riga, ognuna chiusa da \r\n, niente BOM. Data, ora e created_at vengono dallo stesso istante, a Roma.
func CSV(righe []RigaSalvata) []byte {
	var b strings.Builder
	rigaCSV(&b, intestazioneCSV)
	for _, x := range righe {
		rigaCSV(&b, valoriCSV(x))
	}
	return []byte(b.String())
}

// valoriCSV è csv_values/1: le quattordici colonne nell'ordine dello standalone.
func valoriCSV(x RigaSalvata) []string {
	cliente, busta, storno := "", "", ""
	if x.Cliente != nil {
		cliente = *x.Cliente
	}
	if x.Busta != nil {
		busta = strconv.FormatInt(*x.Busta, 10)
	}
	if x.StornoDi != nil {
		storno = strconv.FormatInt(*x.StornoDi, 10)
	}
	return []string{
		strconv.FormatInt(x.Numero, 10),
		strconv.Itoa(x.Anno),
		DataCSV(x.Il),
		OraCSV(x.Il),
		testoCSV(x.Descrizione),
		Importo(x.Lordo),
		strconv.Itoa(x.Aliquota),
		Importo(x.Imponibile),
		Importo(x.IVA),
		testoCSV(x.Pagamento),
		testoCSV(cliente),
		busta,
		storno,
		IstanteCSV(x.Il),
	}
}

// rigaCSV è csv_row/1: i campi separati da «;» e chiusi da \r\n.
func rigaCSV(b *strings.Builder, campi []string) {
	for i, c := range campi {
		if i > 0 {
			b.WriteByte(';')
		}
		b.WriteString(campoCSV(c))
	}
	b.WriteString("\r\n")
}

// testoCSV protegge una cella di testo (descrizione, pagamento, cliente) dalle formule dei fogli di calcolo (slice 200,
// solo Go: lo standalone la scrive com'è). Una cella che comincia con «=», «+», «-» o «@», anche dopo spazi, tab, \r o
// \n iniziali, o che comincia con un tab o un \r, Excel e LibreOffice la leggono come formula (o la puliscono in modo
// che lo diventi): prende davanti l'apostrofo «'», il segno con cui il foglio di calcolo dice «questo è testo», e la
// cella resta leggibile da una persona. Solo le celle di testo: i numeri li scrive il programma (Importo, con il «-»
// degli storni) e non cambiano mai. Le virgolette, se servono, le mette dopo campoCSV.
func testoCSV(s string) string {
	if s == "" {
		return s
	}
	if s[0] == '\t' || s[0] == '\r' {
		return "'" + s
	}
	if t := strings.TrimLeft(s, " \t\r\n"); t != "" && strings.ContainsRune("=+-@", rune(t[0])) {
		return "'" + s
	}
	return s
}

// campoCSV è csv_field/1: tra virgolette, con quelle interne raddoppiate, solo se il campo contiene «;», «"», \r o \n.
func campoCSV(s string) string {
	if !strings.ContainsAny(s, ";\"\r\n") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
