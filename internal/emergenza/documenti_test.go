package emergenza

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

// Il CSV dei corrispettivi (slice 185, EME-18, EME-23), come EmergencyDocuments.csv/1, csv_values/1 e csv_row/1 dello
// standalone a go-baseline. Tutti i dati sono inventati.

const intestazioneCSVAttesa = "numero;anno;data;ora;descrizione;importo_lordo;aliquota_iva;imponibile;iva;pagamento;cliente;" +
	"riparazione_id;storno_di_id;created_at\r\n"

// inventario: EME-18, EME-23
// Le quattordici colonne byte per byte: «;», ogni riga chiusa da \r\n (anche l'ultima), niente BOM; data, ora e
// created_at dallo stesso istante a Roma (ora legale, ora solare, Capodanno, il giorno del cambio d'ora); importi col
// punto e due decimali, negativi col «-»; aliquota intera; pagamento grezzo; cliente, busta e riga stornata vuoti se
// mancano; virgolette solo con «;», «"», \r o \n, quelle interne raddoppiate (una virgola o uno spazio no).
func TestCSVComeLoStandalone(t *testing.T) {
	busta, stornata := int64(45), int64(10)
	righe := []RigaSalvata{
		{ID: 10, Numero: 1, Anno: 2026, Descrizione: "Batteria; cinturino", Lordo: 1220, Aliquota: 22, Imponibile: 1000, IVA: 220,
			Pagamento: "contanti", Cliente: ptr(`Mario "Bianchi"`), Busta: &busta,
			Il: time.Date(2026, 7, 15, 10, 5, 9, 987654000, time.UTC)},
		{ID: 11, Numero: 1, Anno: 2027, Descrizione: "STORNO Batteria; cinturino", Lordo: -1220, Aliquota: 22, Imponibile: -1000,
			IVA: -220, Pagamento: "contanti", Busta: &busta, StornoDi: &stornata,
			Il: time.Date(2026, 12, 31, 23, 30, 0, 0, time.UTC)},
		{ID: 12, Numero: 2, Anno: 2027, Descrizione: "Due\r\nrighe", Lordo: 5, Aliquota: 4, Imponibile: 5, IVA: 0,
			Pagamento: "non_riscosso", Cliente: ptr("Rossi, Anna"), Il: time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC)},
		{ID: 13, Numero: 3, Anno: 2027, Descrizione: "A capo\nsolo", Lordo: 100, Aliquota: 10, Imponibile: 91, IVA: 9,
			Pagamento: "pos", Cliente: ptr(""), Il: time.Date(2027, 1, 20, 8, 0, 0, 0, time.UTC)},
		{ID: 14, Numero: 4, Anno: 2027, Descrizione: " spazi ", Lordo: 1, Aliquota: 0, Imponibile: 1, IVA: 0,
			Pagamento: "bonifico", Il: time.Date(2027, 1, 20, 8, 0, 0, 0, time.UTC)},
		{ID: 15, Numero: 5, Anno: 2027, Descrizione: "Ritorno\rcarrello", Lordo: math.MaxInt64, Aliquota: 22, Imponibile: 7559321341684242465,
			IVA: 1663050695170533342, Pagamento: "contanti", Il: time.Date(2027, 1, 20, 8, 0, 0, 0, time.UTC)},
		// Il ritorno all'ora solare del 25/10/2026: le 00:30 UTC sono le 02:30 dell'ora legale, le 01:30 UTC le 02:30
		// dell'ora solare (la stessa ora scritta due volte, come Clock.format/2).
		{ID: 16, Numero: 6, Anno: 2026, Descrizione: "Prima delle tre", Lordo: 100, Aliquota: 22, Imponibile: 82, IVA: 18,
			Pagamento: "pos", Il: time.Date(2026, 10, 25, 0, 30, 0, 0, time.UTC)},
		{ID: 17, Numero: 7, Anno: 2026, Descrizione: "Dopo le tre", Lordo: 100, Aliquota: 22, Imponibile: 82, IVA: 18,
			Pagamento: "pos", Il: time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC)},
	}
	atteso := intestazioneCSVAttesa +
		"1;2026;2026-07-15;12:05:09;\"Batteria; cinturino\";12.20;22;10.00;2.20;contanti;\"Mario \"\"Bianchi\"\"\";45;;2026-07-15 12:05:09\r\n" +
		"1;2027;2027-01-01;00:30:00;\"STORNO Batteria; cinturino\";-12.20;22;-10.00;-2.20;contanti;;45;10;2027-01-01 00:30:00\r\n" +
		"2;2027;2026-03-29;03:30:00;\"Due\r\nrighe\";0.05;4;0.05;0.00;non_riscosso;Rossi, Anna;;;2026-03-29 03:30:00\r\n" +
		"3;2027;2027-01-20;09:00:00;\"A capo\nsolo\";1.00;10;0.91;0.09;pos;;;;2027-01-20 09:00:00\r\n" +
		"4;2027;2027-01-20;09:00:00; spazi ;0.01;0;0.01;0.00;bonifico;;;;2027-01-20 09:00:00\r\n" +
		"5;2027;2027-01-20;09:00:00;\"Ritorno\rcarrello\";92233720368547758.07;22;75593213416842424.65;16630506951705333.42;contanti;;;;2027-01-20 09:00:00\r\n" +
		"6;2026;2026-10-25;02:30:00;Prima delle tre;1.00;22;0.82;0.18;pos;;;;2026-10-25 02:30:00\r\n" +
		"7;2026;2026-10-25;02:30:00;Dopo le tre;1.00;22;0.82;0.18;pos;;;;2026-10-25 02:30:00\r\n"
	if got := string(CSV(righe)); got != atteso {
		t.Errorf("CSV:\n%q\natteso:\n%q", got, atteso)
	}
	if got := string(CSV(nil)); got != intestazioneCSVAttesa {
		t.Errorf("CSV di un evento senza righe: %q", got)
	}
	if strings.HasPrefix(string(CSV(nil)), "\xef\xbb\xbf") {
		t.Error("BOM in testa al CSV")
	}
}

// inventario: EME-18
// Il nome del file è csv_filename/1: «evento-<id>.csv».
func TestNomeCSV(t *testing.T) {
	if got := NomeCSV(7); got != "evento-7.csv" {
		t.Errorf("NomeCSV(7) = %q", got)
	}
}

// inventario: EME-18
// Le righe del CSV sono quelle di load/1: dell'evento soltanto, per numero, con anno, imponibile e busta letti dalle
// colonne (lo storno compreso, come lo scrive lo standalone); un evento che non c'è è ErrEventoNonTrovato.
func TestEventoLeggeLeColonneDelCSV(t *testing.T) {
	r, d := registroProva(t)
	ev := mettiEvento(t, d, base, nil, "Prova", nil)
	altro := mettiEvento(t, d, base.Add(-48*time.Hour), ptr(base.Add(-24*time.Hour)), "Altro", nil)
	mettiRiga(t, d, altro, 7, 900, 22, "pos", nil, 0, base.Add(-30*time.Hour))
	seconda := mettiRiga(t, d, ev, 2, 1220, 22, "contanti", ptr("Cliente di prova"), 0, base.Add(2*time.Minute))
	mettiRiga(t, d, ev, 3, -1220, 22, "contanti", ptr("Cliente di prova"), seconda, base.Add(3*time.Minute))
	mettiRiga(t, d, ev, 1, 500, 10, "pos", nil, 0, base.Add(time.Minute))
	if _, err := d.Scrittura.ExecContext(ctx, `UPDATE righe_emergenza SET anno_documento = 2025 WHERE numero = 1`); err != nil {
		t.Fatal(err)
	}
	_, righe, err := r.Evento(ctx, ev)
	if err != nil {
		t.Fatal(err)
	}
	if len(righe) != 3 {
		t.Fatalf("righe: %+v", righe)
	}
	for i, x := range righe {
		if x.Numero != int64(i+1) || x.Imponibile+x.IVA != x.Lordo || x.Busta != nil {
			t.Errorf("riga %d: %+v", i, x)
		}
	}
	if righe[0].Anno != 2025 || righe[1].Anno != 2026 || righe[0].Imponibile != 455 || righe[2].Imponibile != -1000 {
		t.Errorf("anno o imponibile: %+v", righe)
	}
	if _, _, err := r.Evento(ctx, ev+10); !errors.Is(err, ErrEventoNonTrovato) {
		t.Errorf("evento che non c'è: %v", err)
	}
}

// inventario: EME-18
// A parità di numero (un evento a cavallo di Capodanno: il n. 1 del 2026 e il n. 1 del 2027) le righe vengono
// nell'ordine di scrittura, cioè per id, come la pagina; lo standalone ordina solo per numero.
func TestEventoAParitaDiNumeroPerId(t *testing.T) {
	r, d := registroProva(t)
	ev := mettiEvento(t, d, base, nil, "Prova", nil)
	prima := mettiRiga(t, d, ev, 1, 500, 22, "contanti", nil, 0, base.Add(time.Minute))
	if _, err := d.Scrittura.ExecContext(ctx, `UPDATE righe_emergenza SET anno_documento = 2027 WHERE id = ?`, prima); err != nil {
		t.Fatal(err)
	}
	seconda := mettiRiga(t, d, ev, 1, 700, 22, "pos", nil, 0, base.Add(2*time.Minute))
	mettiRiga(t, d, ev, 2, 900, 22, "pos", nil, 0, base.Add(3*time.Minute))
	_, righe, err := r.Evento(ctx, ev)
	if err != nil {
		t.Fatal(err)
	}
	if len(righe) != 3 || righe[0].ID != prima || righe[1].ID != seconda || righe[2].Numero != 2 {
		t.Errorf("ordine a parità di numero: %+v", righe)
	}
}

// inventario: EME-17
// Il pacchetto (slice 188): package_filename/1 e la descrizione dell'allegato (@csv_description), con il nome del CSV
// allegato che è quello del download.
func TestNomeEDescrizionePacchetto(t *testing.T) {
	if got := NomePacchetto(7); got != "pacchetto-evento-7.pdf" {
		t.Errorf("NomePacchetto(7) = %q", got)
	}
	if got := NomePacchetto(1234567); got != "pacchetto-evento-1234567.pdf" {
		t.Errorf("NomePacchetto(1234567) = %q", got)
	}
	if DescrizioneCSV != "Corrispettivi emergenza CSV (trasmissione AdE)" {
		t.Errorf("DescrizioneCSV = %q", DescrizioneCSV)
	}
}

// inventario: EME-18
// Le celle di testo (descrizione, pagamento, cliente) che Excel o LibreOffice leggerebbero come formula (slice 200,
// solo Go): una che comincia con «=», «+», «-» o «@», anche dopo spazi, tab, \r o \n iniziali, o che comincia con un
// tab o un \r, prende davanti un apostrofo «'» (il segno che il foglio di calcolo usa per «questo è testo»), prima delle
// virgolette. I numeri scritti dal programma (importi negativi degli storni compresi) non cambiano mai, e una cella che
// ha quei segni solo dopo il primo carattere nemmeno.
func TestCSVSenzaFormule(t *testing.T) {
	casi := []struct{ in, out string }{
		{"=1+1", "'=1+1"},
		{"+39 333", "'+39 333"},
		{"-sconto", "'-sconto"},
		{"@SOMMA(A1)", "'@SOMMA(A1)"},
		{"  =HYPERLINK(\"x\")", "\"'  =HYPERLINK(\"\"x\"\")\""},
		{"\t=1", "'\t=1"},
		{"\r=1", "\"'\r=1\""},
		{"\n-1", "\"'\n-1\""},
		{"\tcon tab", "'\tcon tab"},
		{"\rcon CR", "\"'\rcon CR\""},
		{"=a;b", "\"'=a;b\""},
		{"Anello 1-2", "Anello 1-2"},
		{" spazi ", " spazi "},
		{"", ""},
		{"'già", "'già"},
	}
	for _, k := range casi {
		r := RigaSalvata{ID: 1, Numero: 1, Anno: 2026, Descrizione: k.in, Lordo: -1220, Aliquota: 22, Imponibile: -1000, IVA: -220,
			Pagamento: "contanti", Cliente: ptr(k.in), Il: time.Date(2026, 7, 15, 10, 5, 9, 0, time.UTC)}
		atteso := intestazioneCSVAttesa + "1;2026;2026-07-15;12:05:09;" + k.out + ";-12.20;22;-10.00;-2.20;contanti;" + k.out +
			";;;2026-07-15 12:05:09\r\n"
		if got := string(CSV([]RigaSalvata{r})); got != atteso {
			t.Errorf("%q:\n%q\natteso:\n%q", k.in, got, atteso)
		}
	}
	r := RigaSalvata{ID: 1, Numero: 1, Anno: 2026, Descrizione: "x", Pagamento: "-pos", Il: time.Date(2026, 7, 15, 10, 5, 9, 0, time.UTC)}
	if got := string(CSV([]RigaSalvata{r})); !strings.Contains(got, ";'-pos;") {
		t.Errorf("pagamento: %q", got)
	}
}
