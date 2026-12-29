// Package pacchetto verifica un pacchetto di aggiornamento di GestRip prima di qualsiasi installazione (slice 208,
// D-209; D-200 per la libreria aead.dev/minisign, D-201 per la chiave). Non installa e non scrive niente: dice se la
// cartella è esattamente il pacchetto firmato e restituisce il manifest con le impronte firmate.
//
// La cartella contiene manifest.json, la sua firma manifest.json.minisig e i file elencati nel manifest, nient'altro.
// L'ordine dei controlli è fisso (docs/SVILUPPO.md, «Versione e firma dei pacchetti»):
//
//  1. ci sono chiavi fidate;
//  2. si leggono, con i limiti, il solo manifest e la sua firma, e si verifica la firma sui byte letti;
//  3. il manifest si decodifica in JSON stretto da quegli stessi byte (mai riletto dal disco);
//  4. il commento fidato della firma è esattamente «gestrip <versione> <canale>» del manifest;
//  5. versione e canale del pacchetto, e versione del pacchetto più nuova di quella del programma;
//  6. tetti (numero di file, dimensione di ognuno e totale), percorsi e impronte scritte bene;
//  7. inventario esatto della cartella, senza seguire collegamenti;
//  8. per ogni file la dimensione e poi lo SHA-256, letto a pezzi.
//
// Prima che i passi 1–6 siano buoni nessun file del pacchetto, a parte manifest e firma, si apre o si elenca.
package pacchetto

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	jsonv2 "encoding/json/v2"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/versione"
)

// chiaviFidate sono le chiavi pubbliche minisign (Ed25519) con cui il programma accetta i pacchetti. Oggi è VUOTA:
// la chiave vera la crea Stefano e la sua parte privata non sta mai su disco (D-201); la parte pubblica entrerà qui
// con una slice futura. Con l'elenco vuoto ogni pacchetto si rifiuta e gli aggiornamenti sono disattivati. Non è
// esportata: fuori dal pacchetto la usa solo VerificaConChiaviDelProgramma, che ne passa una copia. Nessun test e
// nessuna opzione la cambia.
var chiaviFidate = []minisign.PublicKey{}

// I due file fissi del pacchetto, nella sua radice.
const (
	NomeManifest = "manifest.json"
	NomeFirma    = "manifest.json.minisig"
)

// FormatoManifest è il solo formato del manifest che questo programma conosce.
const FormatoManifest = 1

// Tetti. Il manifest si legge al più per LimiteManifest byte e la firma per LimiteFirma (una firma Ed25519 prehashed
// sta in meno di 400 byte; il limite lascia passare una firma SLH-DSA di minisign 2.0 solo per poterla rifiutare con
// il suo messaggio). MassimoFile sta sotto LimiteManifest: 5000 voci con percorsi di qualche decina di caratteri
// fanno meno di 1 MiB di JSON. I tetti sulle dimensioni si controllano sui numeri del manifest, prima di guardare la
// cartella.
const (
	LimiteManifest  = 1 << 20 // 1 MiB
	LimiteFirma     = 16 << 10
	MassimoFile     = 5000
	MassimoPerFile  = 4 << 30  // 4 GiB
	MassimoTotale   = 16 << 30 // 16 GiB
	MassimoPercorso = 1024     // byte di un percorso intero
	MassimoNome     = 255      // byte di un nome fra due «/»
)

// Manifest è manifest.json.
type Manifest struct {
	Formato  int        `json:"formato"`
	Versione string     `json:"versione"`
	Canale   string     `json:"canale"`
	Creato   string     `json:"creato"` // RFC 3339
	File     []VoceFile `json:"file"`
}

// VoceFile è un file del pacchetto con la dimensione e l'impronta firmate.
type VoceFile struct {
	Percorso   string `json:"percorso"` // relativo alla cartella del pacchetto, con «/»
	Dimensione int64  `json:"dimensione"`
	SHA256     string `json:"sha256"` // 64 cifre esadecimali minuscole
	Eseguibile bool   `json:"eseguibile"`
}

// Risultato è un pacchetto verificato.
//
// Per chi installa (slice 211): Manifest.File porta dimensione e SHA-256 FIRMATE di ogni file. La verifica le ha
// controllate sui file della cartella in quel momento, ma la cartella può cambiare subito dopo: chi installa deve
// ricontrollare dimensione e impronta sulla copia che installa davvero (per esempio copiando in una cartella sua e
// calcolando l'impronta su quella copia, o calcolandola mentre copia), in modo che fra il controllo e l'installazione
// non resti una finestra in cui i file possono cambiare.
//
// ByteManifest e ByteFirma sono i byte di manifest.json e della sua firma letti una volta sola e verificati (slice 261,
// D-256): chi installa conserva questi, mai i file della cartella, che intanto possono essere cambiati.
type Risultato struct {
	Manifest     Manifest
	Versione     versione.V
	ByteManifest []byte
	ByteFirma    []byte
}

// Rifiuto è un pacchetto rifiutato; il messaggio è per il tecnico, in italiano, e cita al più i percorsi del pacchetto.
type Rifiuto struct {
	Messaggio string
}

func (r *Rifiuto) Error() string { return r.Messaggio }

func rifiuta(formato string, a ...any) error {
	return &Rifiuto{Messaggio: fmt.Sprintf(formato, a...)}
}

// VerificaConChiaviDelProgramma è la verifica di produzione: controlla il pacchetto nella cartella con le chiavi del
// programma (una copia, così nessuno le cambia da qui) e la versione del programma corrente (versione.Versione). Ogni
// rifiuto è un *Rifiuto.
func VerificaConChiaviDelProgramma(cartella, corrente string) (Risultato, error) {
	return Verifica(cartella, copiaChiaviDelProgramma(), corrente)
}

// CiSonoChiaviDelProgramma dice se il programma ha almeno una chiave fidata (fino alla D-201 no: allora il controllo
// degli aggiornamenti da internet non parte, slice 213).
func CiSonoChiaviDelProgramma() bool { return len(chiaviFidate) > 0 }

// copiaChiaviDelProgramma è una copia di chiaviFidate.
func copiaChiaviDelProgramma() []minisign.PublicKey { return copiaChiavi(chiaviFidate) }

// copiaChiavi è una copia indipendente delle chiavi date (un array suo, non una vista sulle originali).
func copiaChiavi(c []minisign.PublicKey) []minisign.PublicKey { return slices.Clone(c) }

// Verifica controlla il pacchetto con le chiavi date. Vincolo: il programma usa SOLO VerificaConChiaviDelProgramma;
// Verifica con le chiavi come parametro c'è per i test, che le passano finte e generate in memoria.
func Verifica(cartella string, chiavi []minisign.PublicKey, corrente string) (Risultato, error) {
	return verificaDa(func() (cartellaPacchetto, func(), error) { return apriCartella(cartella) }, chiavi, corrente)
}

// verificaDa fa il passo 1 (chiavi, programma di sviluppo, versione del programma) prima di aprire la cartella, poi
// gli altri passi sulla cartella che apri restituisce.
func verificaDa(apri func() (cartellaPacchetto, func(), error), chiavi []minisign.PublicKey, corrente string) (Risultato, error) {
	if len(chiavi) == 0 {
		return Risultato{}, errNessunaChiave
	}
	if corrente == versione.Sviluppo {
		return Risultato{}, rifiuta("programma di sviluppo: niente aggiornamenti")
	}
	vc, err := versione.Analizza(corrente)
	if err != nil {
		return Risultato{}, rifiuta("la versione del programma «%s» non è valida: niente aggiornamenti", visibile(corrente))
	}
	c, chiudi, err := apri()
	if err != nil {
		return Risultato{}, err
	}
	defer chiudi()
	return verifica(c, chiavi, vc)
}

var errNessunaChiave = &Rifiuto{Messaggio: "nessuna chiave di firma nel programma: aggiornamenti disattivati"}

const firmaNonValida = "firma non valida: %s o la sua firma sono stati cambiati"

// verifica fa i controlli nell'ordine del commento del pacchetto, sulla cartella data.
func verifica(c cartellaPacchetto, chiavi []minisign.PublicKey, corrente versione.V) (Risultato, error) {
	// 1. Chiavi e versione del programma: già fatti da verificaDa, prima di aprire la cartella.
	// 2. Manifest e firma, letti una volta sola, e la firma.
	byteMan, err := leggiFisso(c, NomeManifest, LimiteManifest)
	if err != nil {
		return Risultato{}, err
	}
	byteFirma, err := leggiFisso(c, NomeFirma, LimiteFirma)
	if err != nil {
		return Risultato{}, err
	}
	firma, err := controllaFirma(byteMan, byteFirma, chiavi, NomeManifest)
	if err != nil {
		return Risultato{}, err
	}
	// 3. JSON stretto dagli stessi byte.
	m, err := decodifica(byteMan)
	if err != nil {
		return Risultato{}, err
	}
	// 4. Commento fidato.
	if firma.TrustedComment != "gestrip "+m.Versione+" "+m.Canale { // sui byte veri
		return Risultato{}, rifiuta("il commento fidato della firma non corrisponde al manifest: deve essere «gestrip %s %s»",
			visibile(m.Versione), visibile(m.Canale))
	}
	// 5. Versione e canale.
	v, err := controllaVersione(m, corrente)
	if err != nil {
		return Risultato{}, err
	}
	// 6. Tetti, percorsi, impronte scritte bene.
	if err := controllaElenco(m.File); err != nil {
		return Risultato{}, err
	}
	// 7. Inventario esatto.
	if err := controllaInventario(c, m.File); err != nil {
		return Risultato{}, err
	}
	// 8. Dimensione e impronta di ogni file.
	for _, f := range m.File {
		if err := controllaFile(c, f); err != nil {
			return Risultato{}, err
		}
	}
	return Risultato{Manifest: m, Versione: v, ByteManifest: byteMan, ByteFirma: byteFirma}, nil
}

// leggiFisso legge manifest o firma con il limite, traducendo gli errori in rifiuti.
func leggiFisso(c cartellaPacchetto, nome string, limite int64) ([]byte, error) {
	b, err := c.leggiPiccolo(nome, limite)
	switch {
	case err == nil:
		return b, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, rifiuta("manca %s nella cartella del pacchetto", nome)
	case errors.Is(err, errNonRegolare):
		return nil, rifiuta("%s non è un file normale (collegamento, cartella o altro)", nome)
	case errors.Is(err, errTroppoGrande):
		return nil, rifiuta("%s è più grande di %d byte", nome, limite)
	}
	return nil, rifiuta("non riesco a leggere %s nella cartella del pacchetto", nome)
}

// VerificaFirma controlla la firma minisign di un altro file firmato con le chiavi dei pacchetti (l'indice degli
// aggiornamenti da internet, slice 213) con le stesse regole del manifest: solo Ed25519 prehashed, forma canonica,
// key id di una delle chiavi date. Dà il commento fidato, che chi chiama deve confrontare con il contenuto (per il
// manifest lo fa verifica). nome è il file firmato, per i messaggi (la firma è nome+".minisig"). Ogni rifiuto è un
// *Rifiuto; senza chiavi si rifiuta tutto. Vincolo: il programma usa SOLO VerificaFirmaConChiaviDelProgramma.
func VerificaFirma(dati, firma []byte, chiavi []minisign.PublicKey, nome string) (string, error) {
	if len(chiavi) == 0 {
		return "", errNessunaChiave
	}
	s, err := controllaFirma(dati, firma, chiavi, nome)
	if err != nil {
		return "", err
	}
	return s.TrustedComment, nil
}

// VerificaFirmaConChiaviDelProgramma è VerificaFirma con le chiavi del programma (una copia).
func VerificaFirmaConChiaviDelProgramma(dati, firma []byte, nome string) (string, error) {
	return VerificaFirma(dati, firma, copiaChiaviDelProgramma(), nome)
}

// controllaFirma accetta solo una firma minisign Ed25519 prehashed, scritta nella forma canonica, fatta da una delle
// chiavi date sui byte del file nome (manifest.json per i pacchetti).
func controllaFirma(byteMan, byteFirma []byte, chiavi []minisign.PublicKey, nome string) (minisign.Signature, error) {
	var s minisign.Signature
	if err := s.UnmarshalText(byteFirma); err != nil {
		return s, rifiuta("%s.minisig non è una firma minisign nella forma attesa", nome)
	}
	// Byte per byte la forma che scrive minisign: niente \r, righe spezzate o righe in più che il parser tollera.
	if canonica, err := s.MarshalText(); err != nil || !bytes.Equal(canonica, byteFirma) {
		return s, rifiuta("%s.minisig non è una firma minisign nella forma attesa", nome)
	}
	switch s.Algorithm {
	case minisign.HashEdDSA:
	case minisign.EdDSA:
		return s, rifiuta("firma nel formato vecchio di minisign (non prehashed): non si accetta")
	default:
		return s, rifiuta("firma con un algoritmo diverso da Ed25519 prehashed: non si accetta")
	}
	// Più chiavi fidate possono avere lo stesso key id (è solo un'etichetta): si provano tutte.
	conosciuta := false
	for _, k := range chiavi {
		if k.Algorithm() != minisign.EdDSA || k.ID() != s.KeyID {
			continue
		}
		conosciuta = true
		if minisign.Verify(k, byteMan, byteFirma) {
			return s, nil
		}
	}
	if conosciuta {
		return s, rifiuta(firmaNonValida, nome)
	}
	return s, rifiuta("firma fatta con una chiave che il programma non conosce (key id %016X)", s.KeyID)
}

// decodifica legge il manifest in JSON stretto: un solo oggetto, nessun campo sconosciuto, ripetuto o scritto con
// maiuscole diverse, UTF-8 valido, solo spazi dopo. Poi formato e data.
func decodifica(b []byte) (Manifest, error) {
	var g manifestGrezzo
	if !bytes.HasPrefix(bytes.TrimLeft(b, " \t\r\n"), []byte("{")) ||
		jsonv2.Unmarshal(b, &g, jsonv2.RejectUnknownMembers(true)) != nil {
		return Manifest{}, rifiuta("manifest.json non è nel formato atteso (un solo oggetto JSON, nessun campo sconosciuto o ripetuto, niente dopo)")
	}
	m, err := g.completo()
	if err != nil {
		return Manifest{}, err
	}
	if m.Formato != FormatoManifest {
		return Manifest{}, rifiuta("formato del manifest %d sconosciuto: questo programma conosce solo il formato %d", m.Formato, FormatoManifest)
	}
	if _, err := time.Parse(time.RFC3339, m.Creato); err != nil {
		return Manifest{}, rifiuta("la data di creazione del manifest non è nel formato RFC 3339")
	}
	return m, nil
}

// manifestGrezzo e voceGrezza sono Manifest e VoceFile con i campi a puntatore: un campo assente (o null) resta nil e
// si rifiuta, invece di valere zero.
type manifestGrezzo struct {
	Formato  *int          `json:"formato"`
	Versione *string       `json:"versione"`
	Canale   *string       `json:"canale"`
	Creato   *string       `json:"creato"`
	File     *[]voceGrezza `json:"file"`
}

type voceGrezza struct {
	Percorso   *string `json:"percorso"`
	Dimensione *int64  `json:"dimensione"`
	SHA256     *string `json:"sha256"`
	Eseguibile *bool   `json:"eseguibile"`
}

func manca(campo string) error { return rifiuta("nel manifest manca il campo «%s»", campo) }

func mancaInVoce(n int, campo string) error {
	return rifiuta("nella voce %d del manifest manca il campo «%s»", n, campo)
}

// completo controlla che ci siano tutti i campi e dà il Manifest.
func (g manifestGrezzo) completo() (Manifest, error) {
	switch {
	case g.Formato == nil:
		return Manifest{}, manca("formato")
	case g.Versione == nil:
		return Manifest{}, manca("versione")
	case g.Canale == nil:
		return Manifest{}, manca("canale")
	case g.Creato == nil:
		return Manifest{}, manca("creato")
	case g.File == nil:
		return Manifest{}, manca("file")
	}
	m := Manifest{Formato: *g.Formato, Versione: *g.Versione, Canale: *g.Canale, Creato: *g.Creato,
		File: make([]VoceFile, 0, len(*g.File))}
	for i, v := range *g.File {
		n := i + 1
		switch {
		case v.Percorso == nil:
			return Manifest{}, mancaInVoce(n, "percorso")
		case v.Dimensione == nil:
			return Manifest{}, mancaInVoce(n, "dimensione")
		case v.SHA256 == nil:
			return Manifest{}, mancaInVoce(n, "sha256")
		case v.Eseguibile == nil:
			return Manifest{}, mancaInVoce(n, "eseguibile")
		}
		m.File = append(m.File, VoceFile{Percorso: *v.Percorso, Dimensione: *v.Dimensione, SHA256: *v.SHA256, Eseguibile: *v.Eseguibile})
	}
	return m, nil
}

// controllaVersione: versione e canale coerenti, e versione del pacchetto strettamente più nuova del programma.
func controllaVersione(m Manifest, c versione.V) (versione.V, error) {
	v, err := versione.Analizza(m.Versione)
	if err != nil {
		return v, rifiuta("la versione del pacchetto «%s» non è valida", visibile(m.Versione))
	}
	if m.Canale != versione.CanaleStabile && m.Canale != versione.CanaleBeta {
		return v, rifiuta("il canale «%s» non esiste: %s o %s", visibile(m.Canale), versione.CanaleStabile, versione.CanaleBeta)
	}
	if v.Canale() != m.Canale {
		return v, rifiuta("la versione %s sta sul canale «%s», il manifest dice «%s»", v, v.Canale(), m.Canale)
	}
	switch v.Confronta(c) {
	case 0:
		return v, rifiuta("il programma è già questa versione (%s)", c)
	case -1:
		return v, rifiuta("il pacchetto %s è più vecchio del programma %s: non si torna indietro", v, c)
	}
	return v, nil
}

// visibile toglie da un testo del manifest i caratteri che non si stampano e lo accorcia, per i messaggi.
func visibile(s string) string {
	q := fmt.Sprintf("%+q", s)
	q = q[1 : len(q)-1]
	if len(q) > 80 {
		q = q[:80] + "…"
	}
	return q
}

// citato è un percorso non ancora controllato, fra virgolette con i caratteri strani resi visibili e accorciato.
func citato(p string) string {
	if len(p) > MassimoPercorso {
		p = p[:MassimoPercorso] + "…"
	}
	return fmt.Sprintf("%q", p)
}

// controllaElenco: tetti, poi percorsi e impronte voce per voce.
func controllaElenco(file []VoceFile) error {
	if len(file) == 0 {
		return rifiuta("il manifest non elenca nessun file")
	}
	if len(file) > MassimoFile {
		return rifiuta("il manifest elenca %d file, il massimo è %d", len(file), MassimoFile)
	}
	var totale int64
	for _, f := range file {
		if f.Dimensione < 0 {
			return rifiuta("%s dichiara una dimensione negativa", citato(f.Percorso))
		}
		if f.Dimensione > MassimoPerFile {
			return rifiuta("%s dichiara %d byte, il massimo per un file è %d", citato(f.Percorso), f.Dimensione, int64(MassimoPerFile))
		}
		totale += f.Dimensione // al più 5000 × 4 GiB: non trabocca
	}
	if totale > MassimoTotale {
		return rifiuta("i file del manifest fanno %d byte in tutto, il massimo è %d", totale, int64(MassimoTotale))
	}
	var (
		esatti   = map[string]bool{}
		file1    = map[string]string{} // percorso in minuscolo → percorso del manifest
		cartelle = map[string]string{} // cartella in minuscolo → cartella come scritta
		daChi    = map[string]string{} // cartella in minuscolo → il file che la porta
	)
	// Manifest e firma occupano i loro nomi nella radice: nessun file e nessuna cartella può chiamarsi così, a meno di
	// maiuscole e minuscole.
	for _, n := range []string{NomeManifest, NomeFirma} {
		esatti[n], file1[n] = true, n
	}
	for _, f := range file {
		p := f.Percorso
		if motivo := motivoPercorso(p); motivo != "" {
			return rifiuta("percorso non accettato nel manifest: %s: %s", citato(p), motivo)
		}
		basso := strings.ToLower(p) // i percorsi sono ASCII
		switch {
		case esatti[p]:
			return rifiuta("percorso non accettato nel manifest: %s: compare due volte", citato(p))
		case file1[basso] != "":
			return rifiuta("percorso non accettato nel manifest: %s: differisce solo per maiuscole e minuscole da %s", citato(p), citato(file1[basso]))
		case daChi[basso] != "":
			return rifiuta("percorso non accettato nel manifest: %s: sta dentro o sopra %s", citato(p), citato(daChi[basso]))
		}
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			db := strings.ToLower(d)
			if altro := file1[db]; altro != "" {
				return rifiuta("percorso non accettato nel manifest: %s: sta dentro o sopra %s", citato(p), citato(altro))
			}
			if scritta, c := cartelle[db]; c && scritta != d {
				return rifiuta("percorso non accettato nel manifest: %s: differisce solo per maiuscole e minuscole da %s", citato(p), citato(daChi[db]))
			}
		}
		for d := path.Dir(p); d != "."; d = path.Dir(d) {
			db := strings.ToLower(d)
			if _, c := cartelle[db]; !c {
				cartelle[db], daChi[db] = d, p
			}
		}
		esatti[p], file1[basso] = true, p
		if !impronta(f.SHA256) {
			return rifiuta("impronta SHA-256 di %s scritta male nel manifest (servono 64 cifre esadecimali minuscole)", citato(p))
		}
	}
	return nil
}

// motivoPercorso dice perché un percorso non va bene, o "". Caratteri ammessi: lettere e cifre ASCII, «.», «-», «_»,
// e «/» fra i nomi; nessun nome comincia con «.» o «-» (niente «.», «..», file nascosti, nomi che sembrano opzioni).
func motivoPercorso(p string) string {
	switch {
	case p == "":
		return "è vuoto"
	case strings.HasPrefix(p, "/"):
		return "è assoluto"
	case len(p) > MassimoPercorso:
		return fmt.Sprintf("è più lungo di %d byte", MassimoPercorso)
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_' || c == '/') {
			return "caratteri non ammessi (solo lettere e cifre ASCII, punto, trattino, trattino basso e / fra i nomi)"
		}
	}
	nomi := strings.Split(p, "/")
	for _, n := range nomi {
		if n == ".." {
			return "contiene «..»"
		}
	}
	if path.Clean(p) != p {
		return "non è in forma pulita"
	}
	for _, n := range nomi {
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "-") {
			return "un nome non può cominciare con un punto o un trattino"
		}
		if len(n) > MassimoNome {
			return fmt.Sprintf("un nome è più lungo di %d byte", MassimoNome)
		}
	}
	if b := strings.ToLower(p); b == NomeManifest || b == NomeFirma {
		return "è il nome del manifest o della firma"
	}
	return ""
}

// impronta: 64 cifre esadecimali minuscole.
func impronta(s string) bool {
	if len(s) != 2*sha256.Size {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !(s[i] >= '0' && s[i] <= '9' || s[i] >= 'a' && s[i] <= 'f') {
			return false
		}
	}
	return true
}

// controllaInventario: nella cartella ci sono esattamente i file del manifest, manifest e firma, e le cartelle che
// li contengono. Un collegamento simbolico, un file non regolare, un file o una cartella in più, un file che manca:
// rifiuto. Non segue i collegamenti.
func controllaInventario(c cartellaPacchetto, file []VoceFile) error {
	attesi := map[string]bool{}
	cartelle := map[string]bool{}
	for _, f := range file {
		attesi[f.Percorso] = false
		for d := path.Dir(f.Percorso); d != "."; d = path.Dir(d) {
			cartelle[d] = true
		}
	}
	err := c.scorri(func(p string, tipo os.FileMode) error {
		switch {
		case tipo&fs.ModeSymlink != 0:
			return rifiuta("collegamento simbolico nel pacchetto: %s", citato(p))
		case tipo.IsDir():
			if !cartelle[p] {
				return rifiuta("cartella in più nel pacchetto: %s", citato(p))
			}
		case !tipo.IsRegular():
			return rifiuta("file non regolare (dispositivo, FIFO o socket) nel pacchetto: %s", citato(p))
		case p == NomeManifest || p == NomeFirma:
		default:
			if _, ok := attesi[p]; !ok {
				return rifiuta("file in più nella cartella del pacchetto: %s", citato(p))
			}
			attesi[p] = true
		}
		return nil
	})
	var r *Rifiuto
	if errors.As(err, &r) {
		return err
	}
	if err != nil {
		return rifiuta("non riesco a leggere la cartella del pacchetto per intero")
	}
	for _, f := range file {
		if !attesi[f.Percorso] {
			return rifiuta("manca nella cartella del pacchetto: %s", citato(f.Percorso))
		}
	}
	return nil
}

// controllaFile: prima la dimensione del file aperto, poi lo SHA-256 letto a pezzi (mai più byte di quelli firmati
// più uno, per accorgersi di un file che cresce).
func controllaFile(c cartellaPacchetto, f VoceFile) error {
	a, err := c.apri(f.Percorso)
	if errors.Is(err, errNonRegolare) {
		return rifiuta("%s è cambiato durante la verifica (non è più un file normale)", citato(f.Percorso))
	}
	if err != nil {
		return rifiuta("non riesco a leggere %s nella cartella del pacchetto", citato(f.Percorso))
	}
	defer func() { _ = a.Close() }() // solo lettura: la chiusura non perde niente
	if a.dimensione != f.Dimensione {
		return rifiuta("dimensione sbagliata per %s: %d byte invece di %d", citato(f.Percorso), a.dimensione, f.Dimensione)
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(a, f.Dimensione+1))
	if err != nil {
		return rifiuta("non riesco a leggere %s nella cartella del pacchetto", citato(f.Percorso))
	}
	if n != f.Dimensione {
		return rifiuta("dimensione sbagliata per %s: %d byte invece di %d", citato(f.Percorso), n, f.Dimensione)
	}
	if hex.EncodeToString(h.Sum(nil)) != f.SHA256 {
		return rifiuta("impronta SHA-256 sbagliata per %s", citato(f.Percorso))
	}
	return nil
}

// cartellaPacchetto è l'accesso alla cartella del pacchetto; i test la avvolgono per registrare ogni accesso.
type cartellaPacchetto interface {
	// leggiPiccolo legge per intero un file normale della radice, al più limite byte.
	leggiPiccolo(nome string, limite int64) ([]byte, error)
	// scorri passa ogni voce della cartella (percorso con «/», tipo) senza seguire i collegamenti.
	scorri(func(percorso string, tipo os.FileMode) error) error
	// apri apre un file normale per leggerlo.
	apri(nome string) (fileAperto, error)
}

// fileAperto è un file aperto con la sua dimensione al momento dell'apertura.
type fileAperto struct {
	*os.File
	dimensione int64
}

var (
	errNonRegolare  = errors.New("non è un file normale")
	errTroppoGrande = errors.New("troppo grande")
)

// cartellaOS è la cartella vera, aperta con os.Root: nessun accesso esce dalla cartella.
type cartellaOS struct {
	radice *os.Root
	// dopoLstat, se c'è, si chiama fra Lstat e apertura di un file; dopoApertura, se c'è, appena il file aperto si è
	// rivelato quello giusto. Solo per i test delle difese contro gli scambi e i file che crescono.
	dopoLstat, dopoApertura func(nome string)
}

// dopoLstatCartella, se c'è, si chiama in apriCartella fra Lstat e apertura della cartella: solo per i test delle
// difese contro gli scambi (nil nel programma).
var dopoLstatCartella func(cartella string)

// apriCartella apre la cartella del pacchetto; non deve essere un collegamento simbolico.
func apriCartella(cartella string) (cartellaPacchetto, func(), error) {
	// Clean toglie la barra finale: con «/link/» Lstat seguirebbe il collegamento.
	cartella = filepath.Clean(cartella)
	st, err := os.Lstat(cartella)
	switch {
	case err != nil:
		return nil, nil, rifiuta("la cartella del pacchetto non c'è o non si legge")
	case st.Mode()&fs.ModeSymlink != 0:
		return nil, nil, rifiuta("la cartella del pacchetto è un collegamento simbolico: indica la cartella vera")
	case !st.IsDir():
		return nil, nil, rifiuta("la cartella del pacchetto non è una cartella")
	}
	if dopoLstatCartella != nil {
		dopoLstatCartella(cartella)
	}
	r, err := os.OpenRoot(cartella)
	if err != nil {
		return nil, nil, rifiuta("la cartella del pacchetto non c'è o non si legge")
	}
	// La cartella aperta è quella vista da Lstat: se nel frattempo è diventata un collegamento, non lo è.
	if aperta, err := r.Stat("."); err != nil || !os.SameFile(st, aperta) {
		_ = r.Close() // solo lettura
		return nil, nil, rifiuta("la cartella del pacchetto è cambiata durante la verifica")
	}
	return &cartellaOS{radice: r}, func() { _ = r.Close() }, nil // solo lettura
}

// apriNormale apre nome solo se è un file normale, e lo stesso file visto prima di aprirlo (niente scambi con un
// collegamento o una FIFO nel frattempo: O_NONBLOCK perché una FIFO non blocchi l'apertura).
func (c *cartellaOS) apriNormale(nome string) (fileAperto, error) {
	prima, err := c.radice.Lstat(nome)
	if err != nil {
		return fileAperto{}, err
	}
	if !prima.Mode().IsRegular() {
		return fileAperto{}, errNonRegolare
	}
	if c.dopoLstat != nil {
		c.dopoLstat(nome)
	}
	f, err := c.radice.OpenFile(nome, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return fileAperto{}, err
	}
	dopo, err := f.Stat()
	if err != nil || !dopo.Mode().IsRegular() || !os.SameFile(prima, dopo) {
		_ = f.Close() // solo lettura
		if err == nil {
			err = errNonRegolare
		}
		return fileAperto{}, err
	}
	if c.dopoApertura != nil {
		c.dopoApertura(nome)
	}
	return fileAperto{File: f, dimensione: dopo.Size()}, nil
}

func (c *cartellaOS) leggiPiccolo(nome string, limite int64) ([]byte, error) {
	f, err := c.apriNormale(nome)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // solo lettura
	if f.dimensione > limite {
		return nil, errTroppoGrande
	}
	b, err := io.ReadAll(io.LimitReader(f, limite+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limite {
		return nil, errTroppoGrande
	}
	return b, nil
}

func (c *cartellaOS) scorri(f func(string, os.FileMode) error) error {
	return fs.WalkDir(c.radice.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		return f(p, d.Type())
	})
}

func (c *cartellaOS) apri(nome string) (fileAperto, error) {
	return c.apriNormale(nome)
}
