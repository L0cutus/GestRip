package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"strings"

	banchi "github.com/L0cutus/gestrip/bench/modello"
	"github.com/L0cutus/gestrip/internal/assist"
	"github.com/L0cutus/gestrip/internal/verifica"
)

// I casi di default sono i quattro banchi B, C, D, D2 del 03/11/2026 (bench/modello/), tutti inventati, incorporati
// nel binario dalla slice 205 (casiIncorporati): il comando non li cerca più nella cartella corrente. Gli 84 casi
// dello standalone restano fuori dal repo (si rigenerano in locale e si passano con -casi: bench/modello/README.md).

// Le due oreficerie che nominano gli esempi del prompt dello standalone e i suoi casi (@default_oreficerie).
const oreficerieDiDefault = "Bottari,Bianchi Gioielli"

// opzioniVerifica sono le opzioni di `gestrip verifica-modello`.
type opzioniVerifica struct {
	Indirizzo, Modello string
	Casi               string // file separati da virgole; vuoto: i banchi incorporati (con -candidato: in più)
	Oreficerie         string // nomi separati da virgole
	PerCategoria       int    // 0: tutti i casi
	// cronometro sostituisce quello vero nei test (orologio finto).
	cronometro verifica.Cronometro
	opzioniCandidato
}

func opzioniDiVerifica(fs *flag.FlagSet) *opzioniVerifica {
	o := &opzioniVerifica{}
	fs.StringVar(&o.Indirizzo, "indirizzo", "", "indirizzo del server compatibile OpenAI (http:// o https://); le misure della slice 112 sono con llama-server --reasoning off -n 256 --cache-ram 0")
	fs.StringVar(&o.Modello, "modello", "", "nome del modello da mandare nel campo model")
	fs.StringVar(&o.Casi, "casi", "", "file di casi separati da virgole (di default i quattro banchi di bench/modello/)")
	fs.StringVar(&o.Oreficerie, "oreficerie", oreficerieDiDefault, "oreficerie che il negozio conosce, separate da virgole (vuoto: nessuna)")
	fs.IntVar(&o.PerCategoria, "per-categoria", 0, "al più N casi per categoria di ogni file, distribuiti uniformi (0: tutti; con -candidato di default 10)")
	opzioniDiCandidato(fs, &o.opzioniCandidato)
	return o
}

// errUsoVerifica è un'opzione sbagliata: main esce con 2.
var errUsoVerifica = errors.New("uso: gestrip verifica-modello -indirizzo URL -modello NOME [-casi FILE,…] [-oreficerie NOMI] [-per-categoria N]" +
	" oppure gestrip verifica-modello -candidato NOME [-programma FILE] [-porta N] [-cartella CARTELLA] [-config FILE] [-casi FILE,…] [-oreficerie NOMI] [-per-categoria N]")

// verificaModello è il banco del modello (slice 112; RIP-H-54, OPS-08, come `mix assist.bench`): manda
// ogni caso al server come la nuova busta e scrive su out il punteggio per campo, i tempi e una riga
// per caso sbagliato; su avanzamento i casi fatti, ogni 25. Non stampa mai il dettato né la risposta,
// non manda chiavi (il comando non ne prende: una chiave sulla riga di comando finisce nella storia
// della shell), non apre database e non scrive audit. Un ctx finito (Ctrl-C, timeout) stampa quello
// che ha fatto e dà l'errore. Con -candidato è verificaCandidato (slice 205, candidato.go).
func verificaModello(ctx context.Context, o opzioniVerifica, out, avanzamento io.Writer) error {
	if o.Candidato != "" || o.candidatoDato {
		return verificaCandidato(ctx, o, out, avanzamento)
	}
	if strings.TrimSpace(o.Modello) == "" || !indirizzoHTTP(o.Indirizzo) || o.PerCategoria < 0 || o.soloCandidato() {
		return errUsoVerifica
	}
	casi, _, err := casiDelBanco(o.Casi, false)
	if err != nil {
		return err
	}
	casi = verifica.Campione(casi, o.PerCategoria)
	esiti, errCorsa := corsaDelBanco(ctx, o, o.Indirizzo, strings.TrimSpace(o.Modello), casi, avanzamento)
	if err := stampaResoconto(out, strings.TrimSpace(o.Modello), esiti, len(casi)); err != nil {
		return err
	}
	if errCorsa != nil {
		return fmt.Errorf("verifica interrotta dopo %d casi su %d", len(esiti), len(casi))
	}
	return nil
}

// casiIncorporati sono i quattro banchi dentro il binario (bench/modello, slice 205), nell'ordine di modello.File.
func casiIncorporati() ([]verifica.Caso, error) {
	var tutti []verifica.Caso
	for _, nome := range banchi.File {
		dati, err := banchi.Leggi(nome)
		if err != nil {
			return nil, err
		}
		casi, err := verifica.CaricaDa(nome, dati)
		if err != nil {
			return nil, err
		}
		tutti = append(tutti, casi...)
	}
	return tutti, nil
}

// casiDelBanco sono i casi da mandare: senza file (o sempre, con conIncorporati) i banchi incorporati, poi i casi dei
// file separati da virgole. Dà anche quanti sono gli incorporati in testa. Due casi con lo stesso id lo rifiutano.
func casiDelBanco(file string, conIncorporati bool) ([]verifica.Caso, int, error) {
	var casi []verifica.Caso
	if conIncorporati || strings.TrimSpace(file) == "" {
		incorporati, err := casiIncorporati()
		if err != nil {
			return nil, 0, err
		}
		casi = incorporati
	}
	n := len(casi)
	if strings.TrimSpace(file) != "" {
		altri, err := verifica.CaricaTutti(elenco(file))
		if err != nil {
			return nil, 0, err
		}
		casi = append(casi, altri...)
	}
	visti := map[string]int{}
	for i, c := range casi {
		if prima, ok := visti[c.ID]; ok {
			if conIncorporati && prima < n {
				return nil, 0, erroreDUso("-casi: " + c.File + " ripete casi dei banchi incorporati: con -candidato " +
					"i quattro banchi di bench/modello sono già inclusi, -casi è solo per file in più")
			}
			return nil, 0, errors.New("id ripetuto: " + c.ID)
		}
		visti[c.ID] = i
	}
	return casi, n, nil
}

// corsaDelBanco manda i casi al server dell'indirizzo con il nome del modello dato (il client della nuova busta) e
// scrive su avanzamento i casi fatti, ogni 25.
func corsaDelBanco(ctx context.Context, o opzioniVerifica, indirizzo, modello string, casi []verifica.Caso, avanzamento io.Writer) ([]verifica.Esito, error) {
	var negozio assist.Negozio
	for i, nome := range elenco(o.Oreficerie) {
		negozio.Oreficerie = append(negozio.Oreficerie, assist.Oreficeria{ID: int64(i + 2), Nome: nome})
	}
	c := &assist.Collegamento{Config: assist.Configurazione{Indirizzo: indirizzo, Modello: modello}}
	corsa := verifica.Corsa{Estrai: verifica.DallaBusta(c), Negozio: negozio, Cronometro: o.cronometro,
		Avanzamento: func(fatti, totale int) {
			if fatti%25 == 0 || fatti == totale {
				_, _ = fmt.Fprintf(avanzamento, "gestrip: verifica-modello: %d/%d\n", fatti, totale) // solo avanzamento
			}
		}}
	return corsa.Gira(ctx, casi)
}

// stampaResoconto scrive il resoconto della corsa: il punteggio per campo, i tempi e una riga per caso sbagliato.
func stampaResoconto(out io.Writer, modello string, esiti []verifica.Esito, totale int) error {
	if _, err := fmt.Fprintf(out, "banco del modello: %s, %d casi su %d\n", modello, len(esiti), totale); err != nil {
		return err
	}
	righe := verifica.Rapporto(verifica.Riassumi(esiti))
	for _, e := range esiti {
		if riga := verifica.RigaDelCaso(e); riga != "" {
			righe = append(righe, riga)
		}
	}
	return scriviRighe(out, righe)
}

// scriviRighe scrive le righe, una per riga.
func scriviRighe(out io.Writer, righe []string) error {
	for _, riga := range righe {
		if _, err := fmt.Fprintln(out, riga); err != nil {
			return err
		}
	}
	return nil
}

// indirizzoHTTP dice se l'indirizzo è http:// o https:// con un host e senza utente né password. Il resto lo controlla il client.
func indirizzoHTTP(s string) bool {
	u, err := url.Parse(strings.TrimSpace(s))
	// Niente credenziali nell'indirizzo: non si manda niente che somigli a una chiave (B6 della revisione).
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

// elenco sono i pezzi non vuoti, senza spazi ai bordi, di un testo separato da virgole.
func elenco(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
