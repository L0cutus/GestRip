package firmeflask

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// I vettori sintetici dello standalone (LegacyPublicLinks.compatibility_evidence/0, go-baseline):
// segreto «synthetic-legacy-secret», scadenza 2000000000, adesso 2000000000. Inventati, non di una
// installazione vera.
const (
	segretoVettori = "synthetic-legacy-secret"
	scadVettori    = "2000000000"
	adessoVettori  = int64(2_000_000_000)
)

// inventario: CLI-16, OPS-05
// La firma dello stato del vettore dello standalone apre «42/26»; tutto il resto no: un altro
// numero, una firma toccata, maiuscola, corta o lunga, una scadenza passata o non di cifre, nessun
// segreto o un altro segreto.
func TestVerificaStatoVettori(t *testing.T) {
	s := Nuovo(segretoVettori)
	const buona = "dabbdeed7a356af74ce85ca0fd25b859"
	if !s.VerificaStato("42/26", buona, scadVettori, adessoVettori) {
		t.Fatal("il vettore dello standalone non passa")
	}
	// exp ≥ adesso: alla scadenza esatta vale ancora, un secondo dopo no.
	if !s.VerificaStato("42/26", buona, scadVettori, adessoVettori) || s.VerificaStato("42/26", buona, scadVettori, adessoVettori+1) {
		t.Error("scadenza: vale fino all'istante compreso")
	}
	// Gli zeri davanti alla scadenza non contano (Integer.to_string/1 nel messaggio firmato).
	if !s.VerificaStato("42/26", buona, "0002000000000", adessoVettori) {
		t.Error("scadenza con zeri davanti rifiutata")
	}
	for _, c := range []struct{ nome, numero, firma, scad string }{
		{"altro numero", "43/26", buona, scadVettori},
		{"numero con zeri", "042/26", buona, scadVettori},
		{"numero vuoto", "", buona, scadVettori},
		{"firma toccata", "42/26", "dabbdeed7a356af74ce85ca0fd25b858", scadVettori},
		{"firma maiuscola", "42/26", strings.ToUpper(buona), scadVettori},
		{"firma corta", "42/26", buona[:31], scadVettori},
		{"firma lunga", "42/26", buona + "0", scadVettori},
		{"firma intera (64)", "42/26", buona + buona, scadVettori},
		{"firma vuota", "42/26", "", scadVettori},
		{"scadenza vuota", "42/26", buona, ""},
		{"scadenza con segno", "42/26", buona, "+2000000000"},
		{"scadenza con spazio", "42/26", buona, " 2000000000"},
		{"scadenza non ASCII", "42/26", buona, "２000000000"},
		{"altra scadenza", "42/26", buona, "2000000001"},
	} {
		if s.VerificaStato(c.numero, c.firma, c.scad, adessoVettori) {
			t.Errorf("%s: passa", c.nome)
		}
	}
	if (Segreto{}).VerificaStato("42/26", buona, scadVettori, adessoVettori) {
		t.Error("senza segreto passa")
	}
	if Nuovo("").VerificaStato("42/26", buona, scadVettori, adessoVettori) {
		t.Error("con il segreto vuoto passa")
	}
	if Nuovo(segretoVettori+"x").VerificaStato("42/26", buona, scadVettori, adessoVettori) {
		t.Error("con un altro segreto passa")
	}
}

// inventario: CLI-16
// Una scadenza oltre i 64 bit è sempre dopo adesso (Elixir non ha limiti sugli interi): con la firma
// giusta per quel numero passa.
func TestVerificaStatoScadenzaEnorme(t *testing.T) {
	s := Nuovo(segretoVettori)
	scad := "99999999999999999999999"
	f := s.firma([]string{"stato", "42/26"}, scad, 32)
	if !s.VerificaStato("42/26", f, scad, adessoVettori) {
		t.Error("scadenza oltre int64 rifiutata")
	}
	if !s.VerificaStato("42/26", f, "000"+scad, adessoVettori) {
		t.Error("la stessa con zeri davanti rifiutata")
	}
}

// inventario: CLI-20, OPS-05
// La firma delle foto: il vettore dello standalone su slug e nome del file, e la firma che il Go
// rifà per la pagina /stato è la stessa che verifica.
func TestFotoBustaVettori(t *testing.T) {
	s := Nuovo(segretoVettori)
	const buona = "4b47ae564a07d5a8053794293d71d08e"
	if !s.VerificaFotoBusta("42_26", "front.png", buona, scadVettori, adessoVettori) {
		t.Fatal("il vettore dello standalone non passa")
	}
	if g := s.FirmaFotoBusta("42_26", "front.png", adessoVettori); g != buona {
		t.Errorf("firma %q, attesa %q", g, buona)
	}
	for _, c := range []struct{ nome, slug, file, firma string }{
		{"altro file", "42_26", "back.png", buona},
		{"altro slug", "43_26", "front.png", buona},
		{"slug con zeri", "042_26", "front.png", buona},
		{"slug con la barra", "42/26", "front.png", buona},
		{"slug vuoto", "", "front.png", buona},
		{"file vuoto", "42_26", "", buona},
		{"firma di zeri", "42_26", "front.png", strings.Repeat("0", 32)},
	} {
		if s.VerificaFotoBusta(c.slug, c.file, c.firma, scadVettori, adessoVettori) {
			t.Errorf("%s: passa", c.nome)
		}
	}
	if s.VerificaFotoBusta("42_26", "front.png", buona, scadVettori, adessoVettori+1) {
		t.Error("scaduta passa")
	}
	if (Segreto{}).VerificaFotoBusta("42_26", "front.png", buona, scadVettori, adessoVettori) {
		t.Error("senza segreto passa")
	}
	if g := (Segreto{}).FirmaFotoBusta("42_26", "front.png", adessoVettori); g != "" {
		t.Errorf("senza segreto firma %q", g)
	}
	if g := s.FirmaFotoBusta("", "front.png", adessoVettori); g != "" {
		t.Errorf("slug vuoto: firma %q", g)
	}
}

// inventario: CLI-16
// Le altre famiglie del Flask usano la stessa firma con le loro parti: i vettori dello standalone di
// garanzia (32), foto delle vendite (32) e artigiano (16) escono da firma.
func TestFirmaAltreFamiglie(t *testing.T) {
	s := Nuovo(segretoVettori)
	for _, c := range []struct {
		parti  []string
		n      int
		attesa string
	}{
		{[]string{"garanzia", "4711"}, 32, "be1ef8346aa9e1af8b075773dfe98b1a"},
		{[]string{"vendite/4711", "ring.png"}, 32, "452b22abd305edfe3ef9b04db47862c4"},
		{[]string{"artigiano", "42/26"}, 16, "ea27d8f154a4c60f"},
	} {
		if g := s.firma(c.parti, scadVettori, c.n); g != c.attesa {
			t.Errorf("%v: %q, attesa %q", c.parti, g, c.attesa)
		}
		if !s.verifica(c.parti, c.attesa, scadVettori, adessoVettori, c.n) {
			t.Errorf("%v: la verifica non passa", c.parti)
		}
	}
}

// inventario: CLI-16, OPS-05
// Il codice breve: spazi ai bordi tolti e maiuscolo, impronta sul numero; un altro numero (anche con
// gli zeri), un altro codice o un'impronta che non è di 32 byte non passano.
func TestCodiceBreve(t *testing.T) {
	imp := ImprontaCodice("42/26", "AB-CD")
	// sha256sum di «42/26:AB-CD», calcolato fuori dal codice.
	if hex.EncodeToString(imp) != "ca3abe06ca2268a8ab1f58d824f376031b9600f9c6602cf6ab785eff0cd60ae6" {
		t.Fatalf("impronta %x", imp)
	}
	for _, c := range []string{"AB-CD", " ab-cd ", "\tAb-Cd\n", "ab-cd"} {
		if !VerificaCodice("42/26", c, imp) {
			t.Errorf("%q non passa", c)
		}
	}
	for _, c := range []struct{ numero, codice string }{
		{"042/26", "AB-CD"}, {"43/26", "AB-CD"}, {"42/26", "AB-CE"}, {"42/26", "AB CD"}, {"42/26", ""}, {"", "AB-CD"},
	} {
		if VerificaCodice(c.numero, c.codice, imp) {
			t.Errorf("%q %q passa", c.numero, c.codice)
		}
	}
	if VerificaCodice("42/26", "AB-CD", imp[:31]) || VerificaCodice("42/26", "AB-CD", nil) {
		t.Error("un'impronta che non è di 32 byte passa")
	}
}

func scriviSegreto(t *testing.T, contenuto string, permessi os.FileMode) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "secrets")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "segreto_flask")
	if err := os.WriteFile(p, []byte(contenuto), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, permessi); err != nil {
		t.Fatal(err)
	}
	return p
}

// inventario: CLI-16, OPS-27
// Il file del segreto: assente vuol dire nessun segreto (nessun errore); presente e giusto, il valore
// senza gli spazi ai bordi; ogni file sbagliato è un errore che non riporta il contenuto.
func TestLeggi(t *testing.T) {
	assente := filepath.Join(t.TempDir(), "secrets", "segreto_flask")
	s, err := Leggi(assente)
	if err != nil || s.Presente() {
		t.Fatalf("file assente: %v, presente %v", err, s.Presente())
	}
	p := scriviSegreto(t, "  "+segretoVettori+" \n", 0o600)
	s, err = Leggi(p)
	if err != nil || !s.VerificaStato("42/26", "dabbdeed7a356af74ce85ca0fd25b859", scadVettori, adessoVettori) {
		t.Fatalf("file giusto: %v", err)
	}
	const contenutoSbagliato = "segreto-SINTETICO-che-non-deve-uscire"
	for _, c := range []struct {
		nome      string
		contenuto string
		permessi  os.FileMode
	}{
		{"permessi al gruppo", contenutoSbagliato, 0o640},
		{"permessi a tutti", contenutoSbagliato, 0o644},
		{"troppo corto", "corto-15-byte!!", 0o600},
		{"corto dopo gli spazi", "   corto-15-byte!!   ", 0o600},
		{"troppo lungo", strings.Repeat("x", MassimoSegreto+1), 0o600},
		{"non UTF-8", contenutoSbagliato + "\xff", 0o600},
	} {
		_, err := Leggi(scriviSegreto(t, c.contenuto, c.permessi))
		if err == nil {
			t.Errorf("%s: nessun errore", c.nome)
			continue
		}
		if strings.Contains(err.Error(), "SINTETICO") || strings.Contains(err.Error(), "corto-15") {
			t.Errorf("%s: l'errore riporta il contenuto: %v", c.nome, err)
		}
	}
	// Un link al file giusto non vale, una cartella nemmeno.
	link := filepath.Join(t.TempDir(), "segreto_flask")
	if err := os.Symlink(p, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Leggi(link); err == nil {
		t.Error("un link passa")
	}
	if _, err := Leggi(filepath.Dir(p)); err == nil {
		t.Error("una cartella passa")
	}
}

// inventario: CLI-16
// Il segreto non si stampa: fmt con ogni verbo (anche dentro una struttura), slog e JSON danno il
// segnaposto o un indirizzo, mai i byte.
func TestSegretoNonSiStampa(t *testing.T) {
	s := Nuovo(segretoVettori)
	esadecimale := hex.EncodeToString([]byte(segretoVettori))
	controlla := func(nome, v string) {
		t.Helper()
		if strings.Contains(v, "synthetic") || strings.Contains(v, esadecimale) || strings.Contains(v, "115 121 110") {
			t.Errorf("%s mostra il segreto: %s", nome, v)
		}
	}
	for _, verbo := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d"} {
		controlla(verbo, fmt.Sprintf(verbo, s))
		controlla(verbo+" in una struttura", fmt.Sprintf(verbo, struct {
			nascosto Segreto
			Pubblico Segreto
		}{s, s}))
		controlla(verbo+" puntatore", fmt.Sprintf(verbo, &s))
	}
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("prova", "segreto", s)
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("prova", "segreto", s)
	controlla("slog", buf.String())
	j, err := json.Marshal(map[string]any{"s": s})
	if err != nil {
		t.Fatal(err)
	}
	controlla("json", string(j))
	if s.String() != segnaposto || !strings.Contains(fmt.Sprint(s), "segreto Flask") {
		t.Errorf("segnaposto: %q", fmt.Sprint(s))
	}
}

// inventario: ART-26, OPS-05
// Il gettone artigiano del vettore dello standalone («<scadenza>.<16 esadecimali>» su
// «artigiano:<numero>:<scadenza>») apre «42/26» fino alla scadenza compresa; tutto il resto no: un
// altro numero, la firma di /stato, una forma diversa (maiuscole, 15 o 17 caratteri, niente punto,
// due punti, scadenza vuota o non di cifre, spazi), nessun segreto o un altro segreto.
func TestVerificaArtigianoVettori(t *testing.T) {
	s := Nuovo(segretoVettori)
	const buono = "2000000000.ea27d8f154a4c60f"
	if !s.VerificaArtigiano("42/26", buono, adessoVettori) {
		t.Fatal("il vettore dello standalone non passa")
	}
	if s.VerificaArtigiano("42/26", buono, adessoVettori+1) {
		t.Error("scaduto accettato")
	}
	if !s.VerificaArtigiano("42/26", "0"+buono, adessoVettori) {
		t.Error("zeri davanti alla scadenza: Integer.to_string/1 nel messaggio")
	}
	if g := s.FirmaArtigiano("42/26", 2000000000); g != buono {
		t.Errorf("firma: %s", g)
	}
	for nome, x := range map[string]struct{ numero, gettone string }{
		"altro numero":   {"43/26", buono},
		"numero vuoto":   {"", buono},
		"maiuscole":      {"42/26", "2000000000.EA27D8F154A4C60F"},
		"15":             {"42/26", "2000000000.ea27d8f154a4c60"},
		"17":             {"42/26", "2000000000.ea27d8f154a4c60f0"},
		"senza punto":    {"42/26", "2000000000ea27d8f154a4c60f"},
		"due punti":      {"42/26", "2000000000.ea27d8f1.4a4c60f"},
		"scadenza vuota": {"42/26", ".ea27d8f154a4c60f"},
		"scadenza segno": {"42/26", "+2000000000.ea27d8f154a4c60f"},
		"spazio":         {"42/26", " 2000000000.ea27d8f154a4c60f"},
		"a capo":         {"42/26", buono + "\n"},
		"firma di stato": {"42/26", "2000000000.dabbdeed7a356af7"},
		"toccata":        {"42/26", "2000000000.ea27d8f154a4c60e"},
		// La firma giusta del numero vuoto («artigiano::2000000000», calcolata fuori): il numero vuoto non apre.
		"numero vuoto firmato": {"", "2000000000.9725fb1320a377ea"},
	} {
		if s.VerificaArtigiano(x.numero, x.gettone, adessoVettori) {
			t.Errorf("%s: accettato", nome)
		}
	}
	if Nuovo("altro-segreto-SINTETICO").VerificaArtigiano("42/26", buono, adessoVettori) || (Segreto{}).VerificaArtigiano("42/26", buono, adessoVettori) {
		t.Error("altro segreto o nessun segreto")
	}
	if (Segreto{}).FirmaArtigiano("42/26", 1) != "" || s.FirmaArtigiano("", 1) != "" {
		t.Error("firma senza segreto o senza numero")
	}
}

// inventario: VEN-28, OPS-05
// La firma dei vecchi QR della garanzia (verify_warranty/5): il vettore dello standalone (id 4711, scadenza 2000000000)
// apre; la scadenza con gli zeri davanti vale (si firma il numero, Integer.to_string/1); il secondo della scadenza è
// ancora buono, quello dopo no; tutto il resto no: firma maiuscola, corta, lunga, toccata, di un altro id, di un'altra
// famiglia (lo stato, la foto della vendita), scadenza non di cifre, id zero o negativo, nessun segreto o un altro. Le firme
// attese sono calcolate fuori dal codice (HMAC-SHA256 di Python).
func TestVerificaGaranziaVettori(t *testing.T) {
	s := Nuovo(segretoVettori)
	const buona = "be1ef8346aa9e1af8b075773dfe98b1a"
	if !s.VerificaGaranzia(4711, buona, scadVettori, adessoVettori) {
		t.Fatal("il vettore dello standalone non passa")
	}
	if g := s.FirmaGaranzia(4711, 2_000_000_000); g != buona {
		t.Errorf("firma %q", g)
	}
	if !s.VerificaGaranzia(4711, buona, "0002000000000", adessoVettori) {
		t.Error("la scadenza con gli zeri davanti non passa")
	}
	if !s.VerificaGaranzia(4711, buona, scadVettori, adessoVettori-1) {
		t.Error("prima della scadenza non passa")
	}
	for nome, c := range map[string]struct {
		id          int64
		firma, scad string
		adesso      int64
		segreto     Segreto
	}{
		"secondo dopo":       {4711, buona, scadVettori, adessoVettori + 1, s},
		"maiuscole":          {4711, strings.ToUpper(buona), scadVettori, adessoVettori, s},
		"una maiuscola":      {4711, "B" + buona[1:], scadVettori, adessoVettori, s},
		"31":                 {4711, buona[:31], scadVettori, adessoVettori, s},
		"33":                 {4711, buona + "0", scadVettori, adessoVettori, s},
		"64":                 {4711, buona + buona, scadVettori, adessoVettori, s},
		"toccata":            {4711, buona[:31] + "b", scadVettori, adessoVettori, s},
		"vuota":              {4711, "", scadVettori, adessoVettori, s},
		"altro id":           {4712, buona, scadVettori, adessoVettori, s},
		"id zero":            {0, "3c84f46a8551af6a950600e9e28289be", scadVettori, adessoVettori, s}, // la firma giusta di «garanzia:0:…»
		"id negativo":        {-4711, buona, scadVettori, adessoVettori, s},
		"firma dello stato":  {4711, "dabbdeed7a356af74ce85ca0fd25b859", scadVettori, adessoVettori, s},
		"firma della foto":   {4711, "452b22abd305edfe3ef9b04db47862c4", scadVettori, adessoVettori, s},
		"scadenza con segno": {4711, buona, "+2000000000", adessoVettori, s},
		"scadenza vuota":     {4711, buona, "", adessoVettori, s},
		"scadenza parola":    {4711, buona, "domani", adessoVettori, s},
		"scadenza spazio":    {4711, buona, "2000000000 ", adessoVettori, s},
		"senza segreto":      {4711, buona, scadVettori, adessoVettori, Segreto{}},
		"altro segreto":      {4711, buona, scadVettori, adessoVettori, Nuovo("un-altro-segreto-inventato")},
	} {
		if c.segreto.VerificaGaranzia(c.id, c.firma, c.scad, c.adesso) {
			t.Errorf("%s: passa", nome)
		}
	}
	// Firme calcolate fuori: un'altra scadenza (2100) e un'altra riga.
	for _, c := range []struct {
		id    int64
		scad  int64
		firma string
	}{{4711, 4102444800, "67f3a25dad5295aad08d8eead28ccf89"}, {4712, 4102444800, "6661bf51ef7070735a5ddfbf374f8c76"},
		{4711, 1999999999, "490df817f65bb77dd6e321a5227e38aa"}} {
		if g := s.FirmaGaranzia(c.id, c.scad); g != c.firma {
			t.Errorf("%d %d: %q", c.id, c.scad, g)
		}
	}
	if g := s.FirmaGaranzia(0, 2_000_000_000); g != "" {
		t.Errorf("firma dell'id zero: %q", g)
	}
	if g := (Segreto{}).FirmaGaranzia(4711, 2_000_000_000); g != "" {
		t.Errorf("firma senza segreto: %q", g)
	}
}

// inventario: VEN-29, OPS-05
// La firma delle foto dei vecchi QR della garanzia (verify_sale_photo/6, sign_sale_photo/4): il vettore dello standalone
// (vendita 4711, «ring.png», scadenza 2000000000) apre; la scadenza con gli zeri davanti vale; il secondo della scadenza è
// ancora buono, quello dopo no; tutto il resto no: firma maiuscola, corta, lunga, toccata, di un'altra vendita, di un
// altro nome (anche solo una maiuscola), di un'altra famiglia (la garanzia, lo stato), nome vuoto, id zero o negativo,
// nessun segreto o un altro. Il nome entra nel testo com'è (anche con «:» o lettere accentate). Le firme attese sono
// calcolate fuori dal codice (HMAC-SHA256 di Python).
func TestVerificaFotoVenditaVettori(t *testing.T) {
	s := Nuovo(segretoVettori)
	const buona = "452b22abd305edfe3ef9b04db47862c4"
	if !s.VerificaFotoVendita(4711, "ring.png", buona, scadVettori, adessoVettori) {
		t.Fatal("il vettore dello standalone non passa")
	}
	if g := s.FirmaFotoVendita(4711, "ring.png", 2_000_000_000); g != buona {
		t.Errorf("firma %q", g)
	}
	if !s.VerificaFotoVendita(4711, "ring.png", buona, "0002000000000", adessoVettori) {
		t.Error("la scadenza con gli zeri davanti non passa")
	}
	if !s.VerificaFotoVendita(4711, "ring.png", buona, scadVettori, adessoVettori-1) {
		t.Error("prima della scadenza non passa")
	}
	for nome, c := range map[string]struct {
		id                int64
		file, firma, scad string
		adesso            int64
		segreto           Segreto
	}{
		"secondo dopo":         {4711, "ring.png", buona, scadVettori, adessoVettori + 1, s},
		"maiuscole":            {4711, "ring.png", strings.ToUpper(buona), scadVettori, adessoVettori, s},
		"31":                   {4711, "ring.png", buona[:31], scadVettori, adessoVettori, s},
		"33":                   {4711, "ring.png", buona + "0", scadVettori, adessoVettori, s},
		"toccata":              {4711, "ring.png", buona[:31] + "5", scadVettori, adessoVettori, s},
		"vuota":                {4711, "ring.png", "", scadVettori, adessoVettori, s},
		"altra vendita":        {4712, "ring.png", buona, scadVettori, adessoVettori, s},
		"altro nome":           {4711, "photo.jpg", buona, scadVettori, adessoVettori, s},
		"nome maiuscolo":       {4711, "Ring.png", buona, scadVettori, adessoVettori, s},
		"nome vuoto":           {4711, "", "2029c3a515d2c47a6e1c70a4317fb97e", scadVettori, adessoVettori, s},      // giusta per il nome vuoto
		"id zero":              {0, "ring.png", "190255e4f08da9151ef7363fa22a523e", scadVettori, adessoVettori, s}, // giusta per «vendite/0»
		"id negativo":          {-4711, "ring.png", buona, scadVettori, adessoVettori, s},
		"firma della garanzia": {4711, "ring.png", "be1ef8346aa9e1af8b075773dfe98b1a", scadVettori, adessoVettori, s},
		"firma dello stato":    {4711, "ring.png", "dabbdeed7a356af74ce85ca0fd25b859", scadVettori, adessoVettori, s},
		"scadenza con segno":   {4711, "ring.png", buona, "+2000000000", adessoVettori, s},
		"scadenza vuota":       {4711, "ring.png", buona, "", adessoVettori, s},
		"senza segreto":        {4711, "ring.png", buona, scadVettori, adessoVettori, Segreto{}},
		"altro segreto":        {4711, "ring.png", buona, scadVettori, adessoVettori, Nuovo("un-altro-segreto-inventato")},
	} {
		if c.segreto.VerificaFotoVendita(c.id, c.file, c.firma, c.scad, c.adesso) {
			t.Errorf("%s: passa", nome)
		}
	}
	for _, c := range []struct {
		id    int64
		file  string
		scad  int64
		firma string
	}{{4711, "ring.png", 4102444800, "c2e8b9050806a0bcb827bcadab7a3d51"}, {4712, "ring.png", 2_000_000_000, "9074b51a37d3f82a6da2589973fb589f"},
		{4711, "photo.jpg", 2_000_000_000, "e02b27a4757a53c8c806d0168b8848f6"}, {4711, "a:b.png", 2_000_000_000, "8d99e80496c96b358e909a993c41c680"},
		{4711, "anello è.png", 2_000_000_000, "e5df0e0587cd669f8efc7356f98df05b"}} {
		if g := s.FirmaFotoVendita(c.id, c.file, c.scad); g != c.firma {
			t.Errorf("%d %q %d: %q", c.id, c.file, c.scad, g)
		}
		if !s.VerificaFotoVendita(c.id, c.file, c.firma, strconv.FormatInt(c.scad, 10), 0) {
			t.Errorf("%d %q: non passa", c.id, c.file)
		}
	}
	for nome, g := range map[string]string{"id zero": s.FirmaFotoVendita(0, "ring.png", 2_000_000_000),
		"nome vuoto": s.FirmaFotoVendita(4711, "", 2_000_000_000), "senza segreto": (Segreto{}).FirmaFotoVendita(4711, "ring.png", 2_000_000_000)} {
		if g != "" {
			t.Errorf("firma con %s: %q", nome, g)
		}
	}
}
