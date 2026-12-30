package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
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

	"aead.dev/minisign"
	"golang.org/x/sys/unix"

	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/versione"
)

// versioneRiverifica è la «versione del programma» con cui crea riverifica il pacchetto appena firmato: la più piccola
// versione valida, così ogni pacchetto è strettamente più nuovo. Un pacchetto 0.0.0-beta.1 non lo potrebbe installare
// nessun programma (sarebbe uguale o più vecchio di tutti): crea lo rifiuta.
const versioneRiverifica = "0.0.0-beta.1"

// adesso è l'ora di creazione del manifest; i test la fissano.
var adesso = time.Now

// primaDellaCopia, se non nil, si chiama con la cartella preparata dopo averla elencata e prima di copiare: i test ci
// scambiano un file per vedere che la copia se ne accorge.
var primaDellaCopia func(sorgente string)

// dopoScrittura, se non nil, si chiama con la cartella temporanea dopo che manifest e firma sono scritti e prima della
// riverifica e della rinomina: i test guardano che la chiave privata non ci sia.
var dopoScrittura func(temporanea string)

// voceSorgente è un file della cartella preparata.
type voceSorgente struct {
	percorso string // relativo, con «/»
	info     fs.FileInfo
}

func comandoCrea(argomenti []string, stdout, stderr io.Writer) error {
	opz := flag.NewFlagSet("crea", flag.ContinueOnError)
	ver := opz.String("versione", "", "versione del pacchetto, per esempio 1.3.0 o 1.3.0-beta.1")
	da := opz.String("da", "", "cartella preparata con i file del pacchetto")
	chiave := opz.String("chiave", "", "file della chiave privata (minisign.key sulla chiavetta)")
	out := opz.String("out", "", "cartella del pacchetto da creare (non deve esistere)")
	resto, err := leggiOpzioni(opz, argomenti, "versione", "da", "chiave", "out")
	if err != nil {
		return err
	}
	if len(resto) > 0 {
		return usoSbagliato("crea: argomenti in più: %q", resto)
	}

	// 1. Versione, cartelle e chiave, prima di copiare e di chiedere la password.
	v, err := versione.Analizza(*ver)
	if err != nil {
		return fmt.Errorf("la versione %q non è valida: si scrive MAJOR.MINOR.PATCH, con -beta.N facoltativo (per esempio 1.3.0 o 1.3.0-beta.1)", *ver)
	}
	if v.String() == versioneRiverifica {
		return fmt.Errorf("la versione %s è la più piccola possibile: nessun programma la potrebbe installare", versioneRiverifica)
	}
	sorgente, err := reale(*da)
	if err != nil {
		return err
	}
	destinazione, err := reale(*out)
	if err != nil {
		return err
	}
	fileChiave, err := reale(*chiave)
	if err != nil {
		return err
	}
	if fi, err := os.Lstat(sorgente); err != nil {
		return fmt.Errorf("la cartella %s non c'è o non si legge", sorgente)
	} else if fi.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("la cartella %s è un collegamento simbolico: indica la cartella vera", sorgente)
	} else if !fi.IsDir() {
		return fmt.Errorf("%s non è una cartella", sorgente)
	}
	genitore := filepath.Dir(destinazione)
	if fi, err := os.Stat(genitore); err != nil || !fi.IsDir() {
		return fmt.Errorf("la cartella %s, dove andrebbe il pacchetto, non c'è", genitore)
	}
	if _, err := os.Lstat(destinazione); err == nil {
		return fmt.Errorf("%s esiste già: il pacchetto si scrive in una cartella nuova", destinazione)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("non riesco a controllare %s: %v", destinazione, err)
	}
	if dentro(destinazione, sorgente) {
		return fmt.Errorf("la cartella del pacchetto %s non può stare dentro la cartella preparata %s", destinazione, sorgente)
	}
	if dentro(fileChiave, sorgente) {
		return fmt.Errorf("la chiave privata %s sta dentro la cartella preparata: finirebbe nel pacchetto", fileChiave)
	}
	fiChiave, err := os.Stat(fileChiave)
	if err != nil || !fiChiave.Mode().IsRegular() {
		return fmt.Errorf("la chiave privata %s non c'è o non è un file normale: la chiavetta è inserita?", fileChiave)
	}
	if repo, err := dentroRepoGit(filepath.Dir(fileChiave)); err != nil {
		return fmt.Errorf("non riesco a controllare se %s sta in un repo git: %v", fileChiave, err)
	} else if repo != "" {
		return fmt.Errorf("la chiave privata %s sta dentro il repo git %s: non deve mai stare in un repo, spostala sulla chiavetta", fileChiave, repo)
	}
	if err := controllaRimovibile(filepath.Dir(fileChiave)); err != nil {
		_, _ = fmt.Fprintf(stderr, "pacchetto: ATTENZIONE: la chiave privata non sembra su una chiavetta (%v). "+
			"La privata non deve stare su un disco fisso (D-201): vado avanti, ma rimettila sulla chiavetta.\n", err)
	}
	voci, err := elencaSorgente(sorgente)
	if err != nil {
		return err
	}
	for _, vc := range voci {
		if os.SameFile(vc.info, fiChiave) {
			return fmt.Errorf("%q è la chiave privata: non va nel pacchetto", vc.percorso)
		}
	}
	if primaDellaCopia != nil {
		primaDellaCopia(sorgente)
	}

	// 2. Copia e manifest in una cartella temporanea accanto a -out; tolta se qualcosa va storto o arriva un segnale.
	temporanea, err := os.MkdirTemp(genitore, "."+filepath.Base(destinazione)+".tmp-")
	if err != nil {
		return fmt.Errorf("non riesco a creare la cartella temporanea in %s: %v", genitore, err)
	}
	togli := allaFine(func() { _ = os.RemoveAll(temporanea) })
	riuscito := false
	defer func() {
		togli()
		if !riuscito {
			_ = os.RemoveAll(temporanea)
		}
	}()
	if err := os.Chmod(temporanea, 0o755); err != nil { // MkdirTemp la crea 0700
		return err
	}
	m := pacchetto.Manifest{
		Formato:  pacchetto.FormatoManifest,
		Versione: v.String(),
		Canale:   v.Canale(),
		Creato:   adesso().UTC().Format(time.RFC3339),
		File:     make([]pacchetto.VoceFile, 0, len(voci)),
	}
	for _, vc := range voci {
		vf, err := copiaFile(sorgente, temporanea, vc)
		if err != nil {
			return err
		}
		m.File = append(m.File, vf)
	}
	// Un controllo solo, qui: vale quello che la copia ha letto, qualunque cosa sia successa dopo l'elenco.
	if err := controllaEseguibili(sorgente, m.File); err != nil {
		return err
	}
	byteMan, err := codificaManifest(m)
	if err != nil {
		return err
	}
	if err := scriviNuovo(filepath.Join(temporanea, pacchetto.NomeManifest), byteMan, 0o644); err != nil {
		return err
	}

	// 3. Chiave privata: letta dal file direttamente in memoria, decifrata con la password, usata per la firma e
	// azzerata. Non si copia da nessuna parte.
	pw, err := leggiPassword("Password della chiave privata: ", stderr)
	if err != nil {
		return err
	}
	priv, err := leggiPrivata(fileChiave, pw, stderr)
	azzera(pw)
	if err != nil {
		return err
	}
	defer azzeraChiave(&priv)
	pub := priv.Public().(minisign.PublicKey)
	firma := firmaManifest(priv, byteMan, m)
	azzeraChiave(&priv)
	if err := scriviNuovo(filepath.Join(temporanea, pacchetto.NomeFirma), firma, 0o644); err != nil {
		return err
	}
	if err := sincronizzaAlbero(temporanea); err != nil {
		return err
	}
	if dopoScrittura != nil {
		dopoScrittura(temporanea)
	}

	// 4. Riverifica con la verifica vera della 208 e la chiave pubblica della privata appena usata.
	r, err := pacchetto.Verifica(temporanea, []minisign.PublicKey{pub}, versioneRiverifica)
	if err != nil {
		return fmt.Errorf("il pacchetto creato non passa la verifica, non l'ho tenuto: %v", err)
	}

	// 5. Rinomina, senza mai sostituire una cartella che nel frattempo è comparsa (anche vuota).
	if err := unix.Renameat2(unix.AT_FDCWD, temporanea, unix.AT_FDCWD, destinazione, unix.RENAME_NOREPLACE); err != nil {
		if errors.Is(err, unix.EEXIST) || errors.Is(err, unix.ENOTEMPTY) {
			return fmt.Errorf("%s è comparsa mentre creavo il pacchetto: non la sostituisco", destinazione)
		}
		return fmt.Errorf("non riesco a rinominare il pacchetto in %s: %v", destinazione, err)
	}
	riuscito = true
	if err := sincronizzaCartella(genitore); err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "Pacchetto %s (canale %s) creato in %s: %d file, firmato con la chiave %016X e riverificato.\n",
		r.Versione, r.Manifest.Canale, destinazione, len(r.Manifest.File), pub.ID())
	return err
}

// reale è il percorso assoluto e pulito con la cartella che lo contiene risolta dai collegamenti simbolici (l'ultimo
// nome resta com'è: può non esistere o essere un collegamento da rifiutare). Così un -out che passa per un
// collegamento non finisce dentro -da senza che dentro se ne accorga.
func reale(p string) (string, error) {
	a, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		return "", err
	}
	su, err := filepath.EvalSymlinks(filepath.Dir(a))
	if err != nil {
		return "", fmt.Errorf("la cartella %s non c'è o non si legge", filepath.Dir(a))
	}
	return filepath.Join(su, filepath.Base(a)), nil
}

// dentro dice se p è base o sta sotto base (percorsi assoluti e puliti, già passati da reale).
func dentro(p, base string) bool {
	rel, err := filepath.Rel(base, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// elencaSorgente elenca i file della cartella preparata senza seguire collegamenti, in ordine di percorso (byte per
// byte). Rifiuta collegamenti simbolici, file speciali, cartelle vuote (la verifica le rifiuterebbe come «cartella in
// più») e i nomi del manifest e della firma nella radice. I percorsi che la verifica della 208 non accetta li rifiuta
// la riverifica alla fine, con il messaggio della 208.
func elencaSorgente(sorgente string) ([]voceSorgente, error) {
	var voci []voceSorgente
	piene := map[string]bool{}
	var cartelle []string
	err := filepath.WalkDir(sorgente, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("non riesco a leggere %s: %v", p, err)
		}
		rel, err := filepath.Rel(sorgente, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "." {
			return nil
		}
		switch t := d.Type(); {
		case t&fs.ModeSymlink != 0:
			return fmt.Errorf("collegamento simbolico nella cartella preparata: %q (metti il file vero)", rel)
		case d.IsDir():
			cartelle = append(cartelle, rel)
			return nil
		case !t.IsRegular():
			return fmt.Errorf("file speciale (dispositivo, FIFO o socket) nella cartella preparata: %q", rel)
		}
		if !strings.Contains(rel, "/") {
			for _, n := range []string{pacchetto.NomeManifest, pacchetto.NomeFirma} {
				if strings.EqualFold(rel, n) {
					return fmt.Errorf("%q nella cartella preparata: è il nome del manifest o della firma, che scrive questo comando", rel)
				}
			}
		}
		info, err := d.Info()
		if err != nil {
			return fmt.Errorf("non riesco a leggere %q: %v", rel, err)
		}
		voci = append(voci, voceSorgente{percorso: rel, info: info})
		for c := rel; strings.Contains(c, "/"); {
			c = c[:strings.LastIndex(c, "/")]
			piene[c] = true
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, c := range cartelle {
		if !piene[c] {
			return nil, fmt.Errorf("cartella vuota nella cartella preparata: %q (la verifica la rifiuterebbe: toglila)", c)
		}
	}
	if len(voci) == 0 {
		return nil, errors.New("la cartella preparata non contiene nessun file")
	}
	slices.SortFunc(voci, func(a, b voceSorgente) int { return strings.Compare(a.percorso, b.percorso) })
	return voci, nil
}

// copiaFile copia un file della cartella preparata nella temporanea senza seguire collegamenti (O_NOFOLLOW, e lo
// stesso file visto da WalkDir), calcolando dimensione e SHA-256 sui byte copiati. Il permesso è 0755 se il file
// originale ha almeno un bit x, altrimenti 0644.
func copiaFile(sorgente, temporanea string, vc voceSorgente) (pacchetto.VoceFile, error) {
	da := filepath.Join(sorgente, filepath.FromSlash(vc.percorso))
	in, err := os.OpenFile(da, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return pacchetto.VoceFile{}, fmt.Errorf("non riesco ad aprire %q: %v", vc.percorso, err)
	}
	defer func() { _ = in.Close() }() // solo lettura
	fi, err := in.Stat()
	if err != nil || !fi.Mode().IsRegular() || !os.SameFile(fi, vc.info) {
		return pacchetto.VoceFile{}, fmt.Errorf("%q è cambiato mentre creavo il pacchetto", vc.percorso)
	}
	eseguibile := fi.Mode().Perm()&0o111 != 0
	permessi := os.FileMode(0o644)
	if eseguibile {
		permessi = 0o755
	}
	a := filepath.Join(temporanea, filepath.FromSlash(vc.percorso))
	if err := creaCartelle(temporanea, path.Dir(vc.percorso)); err != nil {
		return pacchetto.VoceFile{}, fmt.Errorf("non riesco a creare la cartella per %q: %v", vc.percorso, err)
	}
	f, err := os.OpenFile(a, os.O_WRONLY|os.O_CREATE|os.O_EXCL, permessi)
	if err != nil {
		return pacchetto.VoceFile{}, fmt.Errorf("non riesco a creare %q nel pacchetto: %v", vc.percorso, err)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), in)
	if err == nil {
		err = f.Chmod(permessi) // senza la umask
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return pacchetto.VoceFile{}, fmt.Errorf("non riesco a copiare %q: %v", vc.percorso, err)
	}
	return pacchetto.VoceFile{Percorso: vc.percorso, Dimensione: n, SHA256: hex.EncodeToString(h.Sum(nil)), Eseguibile: eseguibile}, nil
}

// controllaEseguibili rifiuta un pacchetto che nessun PC potrebbe usare (slice 266, D-262): bin/gestrip deve esserci ed essere
// eseguibile, e ogni file di nome llama-server, il programma dell'estrazione dai dettati, deve essere eseguibile. llama-server può
// mancare: se serve lo sa solo il PC (gestrip aggiorna). Gli altri file non si guardano: una libreria .so senza bit x va bene.
func controllaEseguibili(sorgente string, file []pacchetto.VoceFile) error {
	const programma = "bin/gestrip"
	trovato := false
	for _, f := range file {
		trovato = trovato || f.Percorso == programma
		if !f.Eseguibile && (f.Percorso == programma || path.Base(f.Percorso) == "llama-server") {
			return fmt.Errorf("%q non è eseguibile: rendilo tale con chmod +x %q", f.Percorso, filepath.Join(sorgente, f.Percorso))
		}
	}
	if !trovato {
		return fmt.Errorf("manca %q nella cartella preparata: è il programma, mettilo in %q", programma, filepath.Join(sorgente, programma))
	}
	return nil
}

// creaCartelle crea le cartelle di un percorso relativo dentro la temporanea con i permessi 0755, qualunque sia la
// umask di chi lancia il comando.
func creaCartelle(radice, rel string) error {
	if rel == "." {
		return nil
	}
	d := radice
	for nome := range strings.SplitSeq(rel, "/") {
		d = filepath.Join(d, nome)
		if err := os.Mkdir(d, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
		if err := os.Chmod(d, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// codificaManifest scrive il manifest in JSON con due spazi di rientro e un a capo finale. I campi escono nell'ordine
// di pacchetto.Manifest e i file nell'ordine dei percorsi.
func codificaManifest(m pacchetto.Manifest) ([]byte, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(m); err != nil {
		return nil, fmt.Errorf("non riesco a scrivere il manifest: %v", err)
	}
	return b.Bytes(), nil
}

// firmaManifest firma i byte del manifest con Ed25519 prehashed (algoritmo «ED», come il minisign classico: la
// SignWithComments del pacchetto minisign farebbe la firma vecchia non prehashed, che la 208 rifiuta) e il commento
// fidato «gestrip <versione> <canale>».
func firmaManifest(priv minisign.PrivateKey, byteMan []byte, m pacchetto.Manifest) []byte {
	return firmaPrehashed(priv, byteMan, "gestrip "+m.Versione+" "+m.Canale, "firma di un pacchetto di GestRip")
}

// firmaPrehashed è la firma Ed25519 prehashed (BLAKE2b-512 del messaggio) di minisign, con i commenti dati.
func firmaPrehashed(priv minisign.PrivateKey, messaggio []byte, fidato, nonFidato string) []byte {
	r := minisign.NewReader(bytes.NewReader(messaggio))
	_, _ = io.Copy(io.Discard, r) // da un bytes.Reader non fallisce
	return r.SignWithComments(priv, fidato, nonFidato)
}

// sincronizzaAlbero porta su disco le cartelle della temporanea (i file sono già sincronizzati uno per uno).
func sincronizzaAlbero(radice string) error {
	return filepath.WalkDir(radice, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return sincronizzaCartella(p)
		}
		return nil
	})
}
