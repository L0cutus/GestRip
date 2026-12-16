// Package modelli scarica e verifica i pesi dei modelli dell'IA che i sidecar usano (PIANO §1.9,
// /var/lib/gestrip-models/; T5.1, slice 202). Il catalogo (catalogo.json, nel repo e nel binario)
// dice per ogni modello nome, file, indirizzo https, dimensione, impronta SHA-256 e licenza: un
// modello vale solo se il file sul disco ha quella dimensione e quell'impronta.
//
// Lo scaricamento (Scaricatore.Scarica) scrive in <file>.parziale accanto alla destinazione,
// riprende con Range dove si era fermato, non scrive mai oltre la dimensione del catalogo, controlla
// lo spazio libero prima di partire, ricalcola lo SHA-256 sul file finito e lo pubblica con una
// rinomina che non sovrascrive. Un modello già presente e verificato non si tocca; un file finale
// con un'impronta diversa non si sovrascrive mai. Solo libreria standard per la rete (D-204).
package modelli

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

// VersioneCatalogo è l'unica versione del formato che questo binario legge.
const VersioneCatalogo = 1

// EstensioneParziale è il suffisso del file in corso di scaricamento, accanto alla destinazione.
const EstensioneParziale = ".parziale"

// CartellaDiDefault è la cartella dei modelli sull'apparecchio (PIANO §1.9), fuori dal backup.
const CartellaDiDefault = "/var/lib/gestrip-models"

// dimensioneMassimaCatalogo: un catalogo più grande è un errore (sono poche righe).
const dimensioneMassimaCatalogo = 1 << 20

// dimensioneMassimaModello: oltre 1 TiB è certo un errore di battitura nel catalogo.
const dimensioneMassimaModello = 1 << 40

// ErrCatalogo è un catalogo illeggibile o con una voce sbagliata: il messaggio dice quale e perché.
var ErrCatalogo = errors.New("catalogo dei modelli")

// Voce è un modello del catalogo.
type Voce struct {
	// Nome è quello che si scrive nel comando (minuscole, cifre, «.», «_», «-»; unico).
	Nome string `json:"nome"`
	// File è il nome del file nella cartella dei modelli (senza cartelle; unico).
	File string `json:"file"`
	// URL è l'indirizzo https da cui si scarica.
	URL string `json:"url"`
	// Dimensione in byte, maggiore di zero.
	Dimensione int64 `json:"dimensione"`
	// SHA256 è l'impronta del file intero, 64 cifre esadecimali minuscole.
	SHA256 string `json:"sha256"`
	// Licenza dei pesi (per esempio «Apache-2.0»): la usa anche THIRD_PARTY_NOTICES (slice 206).
	Licenza string `json:"licenza"`
}

// Catalogo è il contenuto di catalogo.json.
type Catalogo struct {
	Versione int    `json:"versione"`
	Modelli  []Voce `json:"modelli"`
}

//go:embed catalogo.json
var fileDelRepo embed.FS

var (
	formaNome   = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	formaFile   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	formaSHA256 = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// DelRepo è il catalogo dentro il binario (internal/modelli/catalogo.json).
func DelRepo() (Catalogo, error) {
	b, err := fileDelRepo.ReadFile("catalogo.json")
	if err != nil {
		return Catalogo{}, err
	}
	return Leggi(bytes.NewReader(b))
}

// Leggi legge e controlla un catalogo: JSON con i soli campi conosciuti, versione 1, ogni voce
// valida (Voce.Controlla), nomi e file senza doppioni. Un catalogo con una voce sbagliata si
// rifiuta tutto (ErrCatalogo).
func Leggi(r io.Reader) (Catalogo, error) {
	b, err := io.ReadAll(io.LimitReader(r, dimensioneMassimaCatalogo+1))
	if err != nil {
		return Catalogo{}, fmt.Errorf("%w: lettura: %w", ErrCatalogo, err)
	}
	if len(b) > dimensioneMassimaCatalogo {
		return Catalogo{}, fmt.Errorf("%w: file troppo grande (più di 1 MiB)", ErrCatalogo)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var c Catalogo
	if err := dec.Decode(&c); err != nil {
		return Catalogo{}, fmt.Errorf("%w: JSON illeggibile: %w", ErrCatalogo, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Catalogo{}, fmt.Errorf("%w: testo in più dopo il JSON", ErrCatalogo)
	}
	if c.Versione != VersioneCatalogo {
		return Catalogo{}, fmt.Errorf("%w: versione %d, questo programma legge solo la %d", ErrCatalogo, c.Versione, VersioneCatalogo)
	}
	nomi, file := map[string]bool{}, map[string]bool{}
	for i, v := range c.Modelli {
		if err := v.Controlla(); err != nil {
			return Catalogo{}, fmt.Errorf("voce %d: %w", i+1, err)
		}
		if nomi[v.Nome] {
			return Catalogo{}, fmt.Errorf("%w: voce %d: il nome %q c'è due volte", ErrCatalogo, i+1, v.Nome)
		}
		if file[v.File] {
			return Catalogo{}, fmt.Errorf("%w: voce %d: il file %q c'è due volte", ErrCatalogo, i+1, v.File)
		}
		nomi[v.Nome], file[v.File] = true, true
	}
	return c, nil
}

// Cerca dà la voce con quel nome.
func (c Catalogo) Cerca(nome string) (Voce, bool) {
	for _, v := range c.Modelli {
		if v.Nome == nome {
			return v, true
		}
	}
	return Voce{}, false
}

// Controlla dice se la voce è valida: nome e file nella forma permessa (il file non finisce con
// .parziale), indirizzo https assoluto senza utente, password o frammento, dimensione da 1 byte a
// 1 TiB, SHA-256 di 64 cifre esadecimali minuscole, licenza non vuota su una riga.
func (v Voce) Controlla() error {
	sbagliata := func(formato string, a ...any) error {
		return fmt.Errorf("%w: modello %q: %s", ErrCatalogo, v.Nome, fmt.Sprintf(formato, a...))
	}
	if !formaNome.MatchString(v.Nome) {
		return sbagliata("nome non valido (minuscole, cifre, «.», «_», «-», al più 64, non vuoto)")
	}
	if !formaFile.MatchString(v.File) || strings.HasSuffix(v.File, EstensioneParziale) {
		return sbagliata("file non valido (un nome senza cartelle: lettere, cifre, «.», «_», «-»; non «…%s»)", EstensioneParziale)
	}
	u, err := url.Parse(v.URL)
	switch {
	case err != nil:
		return sbagliata("indirizzo illeggibile")
	case u.Scheme != "https":
		return sbagliata("l'indirizzo deve essere https")
	case u.Host == "" || u.Hostname() == "":
		return sbagliata("indirizzo senza host")
	case u.User != nil:
		return sbagliata("indirizzo con utente o password")
	case u.Fragment != "" || strings.Contains(v.URL, "#"):
		return sbagliata("indirizzo con frammento (#)")
	}
	if v.Dimensione <= 0 || v.Dimensione > dimensioneMassimaModello {
		return sbagliata("dimensione %d non valida (da 1 byte a 1 TiB)", v.Dimensione)
	}
	if !formaSHA256.MatchString(v.SHA256) {
		return sbagliata("sha256 non valida (64 cifre esadecimali minuscole)")
	}
	l := strings.TrimSpace(v.Licenza)
	if l == "" || l != v.Licenza || len(l) > 200 || strings.ContainsFunc(l, unicode.IsControl) {
		return sbagliata("licenza vuota o non valida (una riga, senza spazi ai bordi, al più 200 caratteri)")
	}
	return nil
}
