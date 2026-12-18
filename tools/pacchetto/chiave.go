package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"aead.dev/minisign"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// I nomi dei file della chiave sono quelli del minisign classico (minisign -G scrive minisign.key e minisign.pub).
const (
	NomePrivata  = "minisign.key"
	NomePubblica = "minisign.pub"
)

// LimiteFileChiave è il file della chiave più grande che si legge (una chiave minisign cifrata sta in circa 260 byte).
const LimiteFileChiave = 4 << 10

// cifraChiave cifra la privata con la password (scrypt con i parametri «sensitive» di libsodium, come minisign). I
// test di unità la sostituiscono con una cifratura dagli stessi formati ma leggera; il test del programma vero usa
// questa.
var cifraChiave = minisign.EncryptKey

// stdoutÈUnTerminale dice se lo standard output è un terminale: chiave-nuova ci stampa la privata cifrata e si
// rifiuta se finirebbe in un file, una pipe o un tee. Aggancio interno per i test.
var stdoutÈUnTerminale = func() bool { return term.IsTerminal(int(os.Stdout.Fd())) }

// comandoChiaveNuova crea la coppia Ed25519 nella cartella -out (su una chiavetta, fuori da ogni repo git), con la
// privata cifrata con una password chiesta due volte, e stampa quello che va copiato su carta.
func comandoChiaveNuova(argomenti []string, stdout, stderr io.Writer) error {
	opz := flag.NewFlagSet("chiave-nuova", flag.ContinueOnError)
	out := opz.String("out", "", "cartella sulla chiavetta dove scrivere minisign.key e minisign.pub")
	resto, err := leggiOpzioni(opz, argomenti, "out")
	if err != nil {
		return err
	}
	if len(resto) > 0 {
		return usoSbagliato("chiave-nuova: argomenti in più: %q", resto)
	}
	cartella, err := filepath.Abs(filepath.Clean(*out))
	if err != nil {
		return err
	}

	// 1. Dove e come: lo standard output è un terminale; la cartella (o, se non c'è ancora, quella che la conterrà)
	// esiste, sta fuori da ogni repo git e su un dispositivo rimovibile; i file della chiave non ci sono.
	if !stdoutÈUnTerminale() {
		return errors.New("l'uscita non è un terminale (file, pipe o tee): la chiave privata cifrata finirebbe lì; " +
			"lancia il comando in un terminale, senza «>» o «|»")
	}
	esistente, daCreare, err := cartellaPerLaChiave(cartella)
	if err != nil {
		return err
	}
	if repo, err := dentroRepoGit(esistente); err != nil {
		return fmt.Errorf("non riesco a controllare se %s sta in un repo git: %v", esistente, err)
	} else if repo != "" {
		return fmt.Errorf("%s sta dentro il repo git %s: la chiave privata non va mai in un repo", cartella, repo)
	}
	if err := controllaRimovibile(esistente); err != nil {
		return err
	}
	privata := filepath.Join(cartella, NomePrivata)
	pubblica := filepath.Join(cartella, NomePubblica)
	if !daCreare {
		for _, f := range []string{privata, pubblica} {
			if _, err := os.Lstat(f); err == nil {
				return fmt.Errorf("%s esiste già: non sovrascrivo mai una chiave (spostala o scegli un'altra cartella)", f)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("non riesco a controllare %s: %v", f, err)
			}
		}
	}

	// 2. Password, due volte, di almeno MinimoPassword caratteri.
	pw, err := leggiPassword("Password per la chiave privata (almeno 12 caratteri): ", stderr)
	if err != nil {
		return err
	}
	defer azzera(pw)
	if err := passwordAbbastanzaLunga(pw); err != nil {
		return err
	}
	pw2, err := leggiPassword("Riscrivi la password: ", stderr)
	if err != nil {
		return err
	}
	uguali := bytes.Equal(pw, pw2)
	azzera(pw2)
	if !uguali {
		return errors.New("le due password sono diverse: non ho scritto niente, riprova")
	}

	// 3. La coppia, la privata cifrata.
	pub, priv, err := minisign.GenerateEdDSAKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("non riesco a creare la chiave: %v", err)
	}
	blocca(byteDi(&priv), stderr)
	_, _ = fmt.Fprintln(stderr, "Cifro la chiave privata (qualche secondo, serve 1 GiB di memoria)…")
	cifrata, err := cifraChiave(string(pw), priv)
	azzeraChiave(&priv)
	if err != nil {
		return fmt.Errorf("non riesco a cifrare la chiave: %v", err)
	}
	testoPub, err := pub.MarshalText()
	if err != nil {
		return err
	}

	// 4. I file: prima in temporanei sulla chiavetta, poi rinominati senza mai sostituire niente, prima la pubblica
	// e poi la privata. Con un errore o un segnale non resta mai una privata senza la sua pubblica, né temporanei.
	if err := scriviCoppia(cartella, daCreare, privata, pubblica, cifrata, testoPub); err != nil {
		return err
	}

	// 5. Rilettura: la privata scritta sulla chiavetta si apre con la password e dà la stessa chiave pubblica.
	_, _ = fmt.Fprintln(stderr, "Rileggo la chiave dalla chiavetta con la password…")
	letta, err := leggiPrivata(privata, pw, stderr)
	if err != nil {
		return fmt.Errorf("ho scritto la chiave ma non riesco a rileggerla: %v (cancella %s e %s e riprova)", err, privata, pubblica)
	}
	ok := letta.Public().(minisign.PublicKey).Equal(pub)
	azzeraChiave(&letta)
	if !ok {
		return fmt.Errorf("la chiave riletta non corrisponde: cancella %s e %s e riprova", privata, pubblica)
	}

	_, err = fmt.Fprintf(stdout, `Chiave creata in %s
  %s  chiave privata, cifrata con la password
  %s  chiave pubblica

Key id: %016X

Chiave pubblica (andrà nel programma con una slice futura):
%s
Da copiare su carta (key id, chiave pubblica e questa chiave privata cifrata; la password NON si scrive sullo stesso
foglio):
%s
`, cartella, NomePrivata, NomePubblica, pub.ID(), pub.String(), cifrata)
	if err != nil {
		return fmt.Errorf("la chiave è scritta in %s ma non riesco a stampare il testo per la carta: %v", cartella, err)
	}
	return nil
}

// scriviCoppia scrive privata e pubblica nella cartella (creandola se serve) passando da temporanei nella stessa
// cartella. Ordine delle rinomine: pubblica, poi privata. Con un errore, o con un segnale (pulizia registrata), si
// tolgono i temporanei, la pubblica se la privata non c'è ancora e la cartella se l'ha creata e è vuota.
func scriviCoppia(cartella string, daCreare bool, privata, pubblica string, cifrata, testoPub []byte) (err error) {
	if daCreare {
		if err := os.Mkdir(cartella, 0o700); err != nil {
			return fmt.Errorf("non riesco a creare la cartella %s: %v", cartella, err)
		}
	}
	var (
		mu                     sync.Mutex
		tmpPriv, tmpPub        string
		pubFatta, privataFatta bool
	)
	pulisci := func() {
		mu.Lock()
		defer mu.Unlock()
		for _, t := range []string{tmpPriv, tmpPub} {
			if t != "" {
				_ = os.Remove(t)
			}
		}
		if pubFatta && !privataFatta {
			_ = os.Remove(pubblica)
		}
		if daCreare && !privataFatta {
			_ = os.Remove(cartella) // solo se vuota
		}
	}
	togli := allaFine(pulisci)
	defer func() {
		togli()
		if err != nil {
			pulisci()
		}
	}()
	scriviTmp := func(dove *string, nome string, dati []byte, permessi os.FileMode) error {
		f, err := os.CreateTemp(cartella, "."+nome+".tmp-*")
		if err != nil {
			return fmt.Errorf("non riesco a scrivere nella cartella %s: %v", cartella, err)
		}
		mu.Lock()
		*dove = f.Name()
		mu.Unlock()
		_, err = f.Write(dati)
		if err == nil {
			err = f.Chmod(permessi)
		}
		if err == nil {
			err = f.Sync()
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err != nil {
			return fmt.Errorf("non riesco a scrivere %s: %v", f.Name(), err)
		}
		return nil
	}
	if err := scriviTmp(&tmpPriv, NomePrivata, cifrata, 0o600); err != nil {
		return err
	}
	if err := scriviTmp(&tmpPub, NomePubblica, testoPub, 0o644); err != nil {
		return err
	}
	rinomina := func(da *string, a string, fatto *bool) error {
		mu.Lock()
		defer mu.Unlock()
		if err := unix.Renameat2(unix.AT_FDCWD, *da, unix.AT_FDCWD, a, unix.RENAME_NOREPLACE); err != nil {
			if errors.Is(err, unix.EEXIST) {
				return fmt.Errorf("%s esiste già: non sovrascrivo mai una chiave", a)
			}
			return fmt.Errorf("non riesco a scrivere %s: %v", a, err)
		}
		*da, *fatto = "", true
		return nil
	}
	if err := rinomina(&tmpPub, pubblica, &pubFatta); err != nil {
		return err
	}
	if err := rinomina(&tmpPriv, privata, &privataFatta); err != nil {
		return err
	}
	return sincronizzaCartella(cartella)
}

// cartellaPerLaChiave controlla -out: se c'è deve essere una cartella (non un collegamento) e si controlla lei; se non
// c'è, deve esserci la cartella che la contiene, e si controlla quella. daCreare dice se -out va creata.
func cartellaPerLaChiave(cartella string) (esistente string, daCreare bool, err error) {
	fi, err := os.Lstat(cartella)
	switch {
	case err == nil && fi.IsDir():
		return cartella, false, nil
	case err == nil:
		return "", false, fmt.Errorf("%s esiste e non è una cartella", cartella)
	case !errors.Is(err, fs.ErrNotExist):
		return "", false, fmt.Errorf("non riesco a leggere %s: %v", cartella, err)
	}
	su := filepath.Dir(cartella)
	if fi, err := os.Stat(su); err != nil || !fi.IsDir() {
		return "", false, fmt.Errorf("la cartella %s non c'è: la chiavetta è inserita e montata?", su)
	}
	return su, true, nil
}

// scriviNuovo scrive un file che non deve esistere (O_EXCL: mai sovrascritto) con i permessi dati (qualunque sia la
// umask) e lo porta su disco.
func scriviNuovo(nome string, dati []byte, permessi os.FileMode) error {
	f, err := os.OpenFile(nome, os.O_WRONLY|os.O_CREATE|os.O_EXCL, permessi)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return fmt.Errorf("%s esiste già: non lo sovrascrivo", nome)
		}
		return fmt.Errorf("non riesco a creare %s: %v", nome, err)
	}
	_, err = f.Write(dati)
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
		_ = os.Remove(nome)
		return fmt.Errorf("non riesco a scrivere %s: %v", nome, err)
	}
	return nil
}

// sincronizzaCartella porta su disco l'elenco di una cartella (dopo creazioni o rinomine).
func sincronizzaCartella(cartella string) error {
	d, err := os.Open(cartella)
	if err != nil {
		return err
	}
	err = d.Sync()
	if e := d.Close(); err == nil {
		err = e
	}
	if err != nil {
		return fmt.Errorf("non riesco a portare su disco la cartella %s: %v", cartella, err)
	}
	return nil
}

// leggiPrivata legge il file della chiave privata direttamente in memoria (mai copiato altrove) e la decifra con la
// password. Accetta solo una chiave Ed25519 cifrata. I byte letti si azzerano dopo l'uso.
func leggiPrivata(nome string, pw []byte, stderr io.Writer) (minisign.PrivateKey, error) {
	f, err := os.Open(nome)
	if err != nil {
		return minisign.PrivateKey{}, fmt.Errorf("non riesco ad aprire la chiave privata %s: %v", nome, err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return minisign.PrivateKey{}, fmt.Errorf("%s non è un file normale", nome)
	}
	b := make([]byte, LimiteFileChiave+1)
	blocca(b, stderr)
	defer azzera(b)
	n, err := io.ReadFull(f, b)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return minisign.PrivateKey{}, fmt.Errorf("non riesco a leggere la chiave privata %s: %v", nome, err)
	}
	if n > LimiteFileChiave {
		return minisign.PrivateKey{}, fmt.Errorf("%s è troppo grande per essere una chiave minisign", nome)
	}
	testo := b[:n]
	if !minisign.IsEncrypted(testo) {
		return minisign.PrivateKey{}, fmt.Errorf("%s non è una chiave privata minisign cifrata con una password", nome)
	}
	k, err := minisign.DecryptKey(string(pw), testo)
	if err != nil {
		return minisign.PrivateKey{}, fmt.Errorf("non riesco ad aprire la chiave privata %s: password sbagliata o file rovinato", nome)
	}
	blocca(byteDi(&k), stderr)
	if k.Algorithm() != minisign.EdDSA {
		azzeraChiave(&k)
		return minisign.PrivateKey{}, fmt.Errorf("%s non è una chiave Ed25519 (per esempio una SLH-DSA di minisign 2.0): "+
			"i pacchetti si firmano solo con Ed25519 prehashed (D-209)", nome)
	}
	return k, nil
}

// azzeraChiave mette a zero una chiave privata in chiaro dopo l'uso (i suoi byte stanno dentro la struttura).
func azzeraChiave(k *minisign.PrivateKey) { *k = minisign.PrivateKey{} }
