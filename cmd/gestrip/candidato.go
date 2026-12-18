package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	banchi "github.com/L0cutus/gestrip/bench/modello"
	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/modelli"
	"github.com/L0cutus/gestrip/internal/sidecar"
	"github.com/L0cutus/gestrip/internal/verifica"
)

// `gestrip verifica-modello -candidato NOME` (slice 205, D-208): prova un modello del catalogo incorporato senza
// toccare quello in servizio. Verifica il file del modello, controlla memoria, programma e porta, accende un
// llama-server suo con la ricetta fissa dell'estrazione (203), gli manda il banco del modello e dice se il candidato
// è promuovibile con le soglie D-208 (verifica.Giudica). Il server si ferma sempre prima che il comando esca.
//
// Uscite: 0 promuovibile, 3 non promuovibile, 1 corsa interrotta, server che non parte, memoria insufficiente o
// modello non verificato, 2 opzioni sbagliate.

// PortaCandidatoDiDefault è la porta del llama-server del candidato: dopo quelle dei sidecar degli esempi (27301
// estrazione, 27302 trascrizione), fuori dall'intervallo effimero di Linux.
const PortaCandidatoDiDefault = 27303

// PerCategoriaCandidato è il campione di default del candidato: al più 10 casi per categoria di ogni banco.
const PerCategoriaCandidato = 10

// MargineMemoria è la memoria libera che serve oltre la dimensione del file del modello prima di accenderlo.
const MargineMemoria int64 = 1 << 30

// NiceCandidato è la priorità del llama-server del candidato: la più bassa, perché GestRip in servizio non rallenti.
const NiceCandidato = 19

// opzioniCandidato sono le opzioni di -candidato e, non da riga di comando, quello che i test iniettano.
type opzioniCandidato struct {
	Candidato, Programma, Cartella, Config string
	Porta                                  int // 0: PortaCandidatoDiDefault
	// candidatoDato: -candidato c'era (anche vuoto); perCategoriaData: -per-categoria c'era; configData: -config c'era
	// (main, con fs.Visit).
	candidatoDato, perCategoriaData, configData bool

	// Solo i test: catalogo al posto di quello incorporato (D-198: è vuoto), intervallo effimero, memoria libera,
	// picco di memoria del server, tempi del server. nil o zero: quelli veri.
	catalogo      *modelli.Catalogo
	effimere      *apparecchio.Intervallo
	memoriaLibera func() (int64, error)
	picco         func(pid int) (int64, error)
	tempi         sidecar.Tempi
	// avvia sostituisce sidecar.AvviaUnaVolta (i test ci mettono un Ctrl-C alla fine dell'avvio).
	avvia func(context.Context, sidecar.Comando, sidecar.Tempi, int) (*sidecar.Processo, error, error)
}

// opzioniDiCandidato aggiunge le opzioni del candidato.
func opzioniDiCandidato(fs *flag.FlagSet, o *opzioniCandidato) {
	fs.StringVar(&o.Candidato, "candidato", "", "prova il modello NOME del catalogo con un llama-server suo e dice se è promuovibile (D-208)")
	fs.StringVar(&o.Programma, "programma", "", "con -candidato: percorso assoluto di llama-server (default: sidecar_estrazione_programma del file -config)")
	fs.IntVar(&o.Porta, "porta", 0, fmt.Sprintf("con -candidato: porta su 127.0.0.1 del server del candidato (default %d)", PortaCandidatoDiDefault))
	fs.StringVar(&o.Cartella, "cartella", "", "con -candidato: cartella dei modelli (default: modelli_cartella del file -config, o "+modelli.CartellaDiDefault+")")
	fs.StringVar(&o.Config, "config", apparecchio.PercorsoConfigurazione, "con -candidato: file di configurazione del PC (solo letto)")
}

// visteCandidato segna dopo fs.Parse le opzioni date esplicitamente.
func visteCandidato(fs *flag.FlagSet, o *opzioniVerifica) {
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "candidato":
			o.candidatoDato = true
		case "per-categoria":
			o.perCategoriaData = true
		case "config":
			o.configData = true
		}
	})
}

// soloCandidato dice se c'è un'opzione che vale solo con -candidato.
func (o opzioniCandidato) soloCandidato() bool {
	return o.Programma != "" || o.Cartella != "" || o.Porta != 0 || o.configData
}

// erroreDUso è un'opzione sbagliata con il suo motivo: main esce con 2 (errors.Is con errUsoVerifica).
type erroreDUso string

func (e erroreDUso) Error() string        { return string(e) }
func (e erroreDUso) Is(target error) bool { return target == errUsoVerifica }

// codiceDUscita è l'uscita di `gestrip verifica-modello` per l'esito err: 0 nessun errore (promuovibile, o la corsa
// senza -candidato), 2 opzioni sbagliate, 3 non promuovibile, 1 tutto il resto.
func codiceDUscita(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsoVerifica):
		return 2
	case errors.Is(err, errNonPromuovibile):
		return 3
	}
	return 1
}

// errNonPromuovibile: la corsa è finita e il candidato manca almeno una soglia (uscita 3).
var errNonPromuovibile = errors.New("candidato non promuovibile")

// verificaCandidato è `gestrip verifica-modello -candidato NOME`. Su out il resoconto e il verdetto, su avanzamento
// i casi fatti e le fasi; mai dettati, risposte, percorsi dei modelli o impronte.
func verificaCandidato(ctx context.Context, o opzioniVerifica, out, avanzamento io.Writer) error {
	nome := strings.TrimSpace(o.Candidato)
	switch {
	case nome == "":
		return erroreDUso("-candidato vuole il nome di un modello del catalogo")
	case o.Indirizzo != "":
		return erroreDUso("-candidato e -indirizzo non vanno insieme: il server del candidato lo accende il comando")
	case o.Modello != "":
		return erroreDUso("-candidato e -modello non vanno insieme: il nome del modello è quello del candidato")
	case o.PerCategoria < 0:
		return errUsoVerifica
	case o.Cartella != "" && !filepath.IsAbs(o.Cartella):
		return erroreDUso("-cartella vuole il percorso assoluto della cartella dei modelli")
	}
	if !o.perCategoriaData {
		o.PerCategoria = PerCategoriaCandidato
	}
	porta := o.Porta
	if porta == 0 {
		porta = PortaCandidatoDiDefault
	}

	// I casi prima di tutto: un file di -casi sbagliato non accende niente.
	casi, incorporati, err := casiDelBanco(o.Casi, true)
	if err != nil {
		return err
	}
	campione := verifica.Campione(casi[:incorporati], o.PerCategoria)
	nIncorporati := len(campione)
	campione = append(campione, verifica.Campione(casi[incorporati:], o.PerCategoria)...)

	var cat modelli.Catalogo
	if o.catalogo != nil {
		cat = *o.catalogo
	} else if cat, err = modelli.DelRepo(); err != nil {
		return err
	}
	v, ok := cat.Cerca(nome)
	switch {
	case len(cat.Modelli) == 0:
		return erroreDUso("il catalogo di questo GestRip è vuoto: nessun candidato da provare (il modello si sceglie più avanti, D-198)")
	case !ok:
		return erroreDUso(fmt.Sprintf("il catalogo non ha il modello «%s» («gestrip modelli elenco» dice quelli che ci sono)", nome))
	}

	var righe apparecchio.PerIlCandidato
	if o.Config != "" {
		if righe, err = apparecchio.LeggiPerIlCandidato(o.Config); err != nil {
			return fmt.Errorf("configurazione del PC: %w", err)
		}
	}
	programma := o.Programma
	if programma == "" {
		programma = righe.Programma
	}
	if programma == "" {
		return erroreDUso("manca il programma: scrivi -programma /percorso/assoluto/llama-server (o sidecar_estrazione_programma nel file -config)")
	}
	if err := apparecchio.ControllaProgramma(programma); err != nil {
		return erroreDUso(err.Error())
	}
	cartella := o.Cartella
	if cartella == "" {
		cartella = righe.CartellaModelli
	}
	if cartella == "" {
		cartella = modelli.CartellaDiDefault
	}
	effimere := apparecchio.IntervalloEffimero()
	if o.effimere != nil {
		effimere = *o.effimere
	}
	if err := apparecchio.ControllaPortaCandidato(porta, effimere, righe.Porte); err != nil {
		return erroreDUso("-porta: " + err.Error())
	}

	libera := memoriaDisponibile
	if o.memoriaLibera != nil {
		libera = o.memoriaLibera
	}
	disponibile, err := libera()
	if err != nil {
		return errors.New("memoria libera non leggibile (/proc/meminfo)")
	}
	if servono := v.Dimensione + MargineMemoria; disponibile < servono {
		return fmt.Errorf("memoria insufficiente: libera %s, ne servono almeno %s (il modello più 1 GiB): il candidato non parte",
			mib(disponibile), mib(servono))
	}

	_, _ = fmt.Fprintf(avanzamento, "gestrip: verifica-modello: verifico il modello %s (dimensione e SHA-256)\n", v.Nome)
	if err := apparecchio.VerificaModello(ctx, cartella, v); err != nil {
		if ctx.Err() != nil {
			return errors.New("verifica interrotta prima di accendere il candidato")
		}
		return fmt.Errorf("%s: %w", v.Nome, err) // un sidecar.Motivo: testo fisso, senza percorsi né impronte
	}

	comando := sidecar.Comando{Nome: "candidato", Programma: programma,
		Argomenti: apparecchio.ArgomentiEstrazione(modelli.Percorso(cartella, v)), Porta: porta,
		Salute: sidecar.SaluteDiDefault, Ambiente: append([]string(nil), apparecchio.AmbienteEstrazione...)}
	_, _ = fmt.Fprintf(avanzamento, "gestrip: verifica-modello: accendo il candidato sulla porta %d\n", porta)
	avvia := sidecar.AvviaUnaVolta
	if o.avvia != nil {
		avvia = o.avvia
	}
	p, errNice, err := avvia(ctx, comando, o.tempi, NiceCandidato)
	if p != nil {
		defer p.Ferma() // subito: anche se ctx è finito proprio alla fine dell'avvio, il server non resta mai acceso
	}
	if errNice != nil {
		_, _ = fmt.Fprintf(avanzamento, "gestrip: verifica-modello: priorità del candidato non abbassata (nice %d), vado avanti: %v\n", NiceCandidato, errNice)
	}
	switch {
	case errors.Is(err, sidecar.ErrPortaOccupata):
		return fmt.Errorf("la porta %d è già occupata su 127.0.0.1: il candidato non parte (scegline un'altra con -porta)", porta)
	case ctx.Err() != nil:
		return errors.New("verifica interrotta durante l'avvio del candidato: server fermato")
	case err != nil:
		return fmt.Errorf("il candidato non è partito: %w", err)
	}

	// La corsa finisce anche se il server esce da solo.
	ctxCorsa, annulla := context.WithCancel(ctx)
	defer annulla()
	go func() {
		select {
		case <-p.Uscito():
			annulla()
		case <-ctxCorsa.Done():
		}
	}()
	indirizzo := "http://127.0.0.1:" + strconv.Itoa(porta)
	esiti, errCorsa := corsaDelBanco(ctxCorsa, o, indirizzo, v.Nome, campione, avanzamento)

	// Il picco di memoria si legge prima di fermare il server, e solo se è vivo: dopo /proc/<pid> non c'è più. Se la
	// corsa è interrotta o no non lo dice Vivo (una lettura che può arrivare prima o dopo l'uscita: la CI della 208,
	// slice 205b) ma lo stato della wait (D-211): la corsa è finita bene solo se il server è morto per il nostro
	// SIGTERM o SIGKILL, o è uscito con 0 dopo il nostro SIGTERM. Un altro codice o segnale, o un'uscita cominciata
	// prima del nostro arresto, è un server caduto da solo: corsa interrotta, anche se il picco si è letto.
	var picco int64
	errPicco := errors.New("server non vivo")
	if p.Vivo() {
		leggiPicco := piccoDiMemoria
		if o.picco != nil {
			leggiPicco = o.picco
		}
		picco, errPicco = leggiPicco(p.Pid())
	}
	uscito := !p.FermaNostra()

	if err := stampaResoconto(out, v.Nome, esiti, len(campione)); err != nil {
		return err
	}
	switch {
	case uscito:
		return fmt.Errorf("il candidato si è fermato durante la corsa (%s), dopo %d casi su %d", p.Esito(), len(esiti), len(campione))
	case errCorsa != nil:
		return fmt.Errorf("verifica interrotta dopo %d casi su %d: server fermato", len(esiti), len(campione))
	}
	verdetto := verifica.Giudica(verifica.Riassumi(esiti[:nIncorporati]), banchi.File, picco, errPicco == nil)
	testa := fmt.Sprintf("verdetto sui %d casi incorporati del campione", nIncorporati)
	if len(campione) > nIncorporati {
		testa += fmt.Sprintf(" (i %d casi di -casi restano fuori)", len(campione)-nIncorporati)
	}
	if err := scriviRighe(out, append([]string{testa + ":"}, verdetto.Righe()...)); err != nil {
		return err
	}
	if !verdetto.Promuovibile() {
		return errNonPromuovibile
	}
	return nil
}

// fileMeminfo e radiceProc sono dove Linux dice la memoria libera e quella dei processi (variabili solo perché i test le
// spostano su file finti).
var (
	fileMeminfo = "/proc/meminfo"
	radiceProc  = "/proc"
)

// memoriaDisponibile è MemAvailable di /proc/meminfo, in byte.
func memoriaDisponibile() (int64, error) { return valoreInKB(fileMeminfo, "MemAvailable:") }

// piccoDiMemoria è VmHWM di /proc/<pid>/status (il picco della memoria residente del processo), in byte.
func piccoDiMemoria(pid int) (int64, error) {
	return valoreInKB(filepath.Join(radiceProc, strconv.Itoa(pid), "status"), "VmHWM:")
}

// valoreInKB legge dal file la riga «chiave N kB» e dà N·1024.
func valoreInKB(file, chiave string) (int64, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		campi := strings.Fields(sc.Text())
		if len(campi) == 3 && campi[0] == chiave && campi[2] == "kB" {
			n, err := strconv.ParseInt(campi[1], 10, 64)
			if err != nil || n < 0 || n > 1<<50 {
				return 0, fmt.Errorf("%s: valore non valido", chiave)
			}
			return n << 10, nil
		}
	}
	return 0, fmt.Errorf("%s: riga assente", chiave)
}
