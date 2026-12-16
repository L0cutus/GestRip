package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/L0cutus/gestrip/internal/apparecchio"
	"github.com/L0cutus/gestrip/internal/modelli"
)

// modelli (slice 202, T5.1) scarica e verifica i pesi dei modelli dell'IA del catalogo
// (internal/modelli/catalogo.json, dentro il binario) nella cartella dei modelli dell'apparecchio,
// /var/lib/gestrip-models (PIANO §1.9). Non apre il database e non legge segreti.
//
//	gestrip modelli elenco [-catalogo FILE] [-cartella CARTELLA] [-config FILE]
//	gestrip modelli scarica [-catalogo FILE] [-cartella CARTELLA] [-config FILE] NOME
//	gestrip modelli verifica [-catalogo FILE] [-cartella CARTELLA] [-config FILE] [NOME]
//
// Senza -cartella la cartella è modelli_cartella del file dell'apparecchio (-config, di default
// /etc/gestrip/apparecchio.conf), o /var/lib/gestrip-models (slice 203).
//
// Uscita 2 per un uso sbagliato (azione, opzione, nome che il catalogo non ha), 1 per un errore
// (catalogo sbagliato, scaricamento non riuscito o interrotto, verifica con un modello non a posto).

// opzioniModelli sono l'azione, il nome (facoltativo per elenco e verifica), la cartella dei
// modelli (vuota: quella di modelli_cartella nel file dell'apparecchio Config, o la cartella di default; slice 203) e
// il file del catalogo (vuoto: quello del binario).
type opzioniModelli struct{ Azione, Nome, Cartella, Catalogo, Config string }

// errUsoModelli è un uso sbagliato del comando (uscita 2).
var errUsoModelli = errors.New("uso: gestrip modelli elenco|scarica|verifica [-cartella CARTELLA] [-config FILE] [-catalogo FILE] [NOME] (NOME obbligatorio per scarica)")

// errModelloSconosciuto: il nome non è nel catalogo (uscita 2, come un uso sbagliato).
var errModelloSconosciuto = errors.New("modello sconosciuto")

// errVerificaModelli: almeno un modello non è a posto (uscita 1).
var errVerificaModelli = errors.New("verifica dei modelli non riuscita")

// opzioniDiModelli legge gli argomenti dopo «modelli»: l'azione, le opzioni e al più un nome
// (obbligatorio per scarica, vietato per elenco).
func opzioniDiModelli(args []string) (opzioniModelli, error) {
	if len(args) == 0 {
		return opzioniModelli{}, errUsoModelli
	}
	o := opzioniModelli{Azione: args[0]}
	fl := flag.NewFlagSet("modelli "+o.Azione, flag.ContinueOnError)
	fl.SetOutput(io.Discard)
	fl.StringVar(&o.Cartella, "cartella", "", "cartella dei modelli (default: modelli_cartella del file -config, o "+modelli.CartellaDiDefault+")")
	fl.StringVar(&o.Config, "config", apparecchio.PercorsoConfigurazione, "file di configurazione del PC")
	fl.StringVar(&o.Catalogo, "catalogo", "", "file del catalogo (default: quello dentro il programma)")
	if err := fl.Parse(args[1:]); err != nil {
		return opzioniModelli{}, fmt.Errorf("%w (%v)", errUsoModelli, err)
	}
	cartellaData := false
	fl.Visit(func(f *flag.Flag) { cartellaData = cartellaData || f.Name == "cartella" })
	if (cartellaData && o.Cartella == "") || fl.NArg() > 1 {
		return opzioniModelli{}, errUsoModelli
	}
	o.Nome = fl.Arg(0)
	switch {
	case o.Azione == "scarica" && o.Nome == "", o.Azione == "elenco" && o.Nome != "":
		return opzioniModelli{}, errUsoModelli
	case o.Azione != "scarica" && o.Azione != "elenco" && o.Azione != "verifica":
		return opzioniModelli{}, errUsoModelli
	}
	return o, nil
}

// catalogoDi legge il catalogo del file dato o, senza, quello del binario.
func catalogoDi(file string) (modelli.Catalogo, error) {
	if file == "" {
		return modelli.DelRepo()
	}
	f, err := os.Open(file)
	if err != nil {
		return modelli.Catalogo{}, fmt.Errorf("catalogo dei modelli: %w", err)
	}
	defer func() { _ = f.Close() }() // solo lettura
	return modelli.Leggi(f)
}

// cartellaDiModelli è -cartella se c'è, altrimenti modelli_cartella del file dell'apparecchio (letto solo nella forma:
// «gestrip modelli» non avvia sidecar), altrimenti la cartella di default.
func cartellaDiModelli(o opzioniModelli) (string, error) {
	if o.Cartella != "" {
		return o.Cartella, nil
	}
	if o.Config == "" {
		return modelli.CartellaDiDefault, nil
	}
	d, err := apparecchio.CartellaModelli(o.Config)
	if err != nil {
		return "", fmt.Errorf("configurazione del PC: %w", err)
	}
	return d, nil
}

// comandoModelli esegue l'azione: su out i risultati, su avvisi l'avanzamento dello scaricamento.
func comandoModelli(ctx context.Context, o opzioniModelli, sc *modelli.Scaricatore, out, avvisi io.Writer) error {
	cartella, err := cartellaDiModelli(o)
	if err != nil {
		return err
	}
	o.Cartella = cartella
	c, err := catalogoDi(o.Catalogo)
	if err != nil {
		return err
	}
	voci := c.Modelli
	if o.Nome != "" {
		v, ok := c.Cerca(o.Nome)
		if !ok {
			return fmt.Errorf("%w: il catalogo non ha %q (i nomi li dà «gestrip modelli elenco»)", errModelloSconosciuto, o.Nome)
		}
		voci = []modelli.Voce{v}
	}
	switch o.Azione {
	case "elenco":
		return elencoModelli(o.Cartella, voci, out)
	case "scarica":
		return scaricaModello(ctx, o.Cartella, voci[0], sc, out, avvisi)
	default:
		return verificaModelli(ctx, o.Cartella, voci, o.Nome != "", out)
	}
}

// mib è una dimensione in MiB con un decimale e la virgola, come la leggono i messaggi.
func mib(b int64) string {
	return strings.Replace(fmt.Sprintf("%.1f MiB", float64(b)/(1<<20)), ".", ",", 1)
}

// elencoModelli stampa il catalogo e, per ogni voce, se il file c'è (senza verificarlo: lo fa
// «verifica») o se c'è uno scaricamento a metà.
func elencoModelli(cartella string, voci []modelli.Voce, out io.Writer) error {
	if len(voci) == 0 {
		_, err := fmt.Fprintln(out, "il catalogo non ha modelli: il modello della v1 si sceglie più avanti (D-198)")
		return err
	}
	for _, v := range voci {
		stato := "non scaricato"
		fi, err := os.Lstat(modelli.Percorso(cartella, v))
		switch {
		case err == nil && fi.Mode().IsRegular():
			stato = "presente (da verificare con «gestrip modelli verifica " + v.Nome + "»)"
		case err == nil:
			stato = "al suo posto c'è qualcosa che non è un file"
		case !errors.Is(err, fs.ErrNotExist):
			stato = "non si legge (" + causaDi(err) + ")" // per esempio permesso negato sulla cartella
		default:
			if n, ok := modelli.Parziale(cartella, v); ok {
				stato = "scaricamento a metà (" + mib(n) + ")"
			}
		}
		if _, err := fmt.Fprintf(out, "%s\t%s\t%s\tlicenza %s\t%s\n", v.Nome, v.File, mib(v.Dimensione), v.Licenza, stato); err != nil {
			return err
		}
	}
	return nil
}

// scaricaModello scarica una voce e dice com'è andata; un'interruzione dice come riprendere.
func scaricaModello(ctx context.Context, cartella string, v modelli.Voce, sc *modelli.Scaricatore, out, avvisi io.Writer) error {
	decimo := int64(-1)
	sc.Avanzamento = func(fatti, totale int64) {
		if d := fatti * 10 / totale; d != decimo {
			decimo = d
			_, _ = fmt.Fprintf(avvisi, "gestrip: %s: %d%% (%s di %s)\n", v.Nome, d*10, mib(fatti), mib(totale)) // solo avanzamento
		}
	}
	es, err := sc.Scarica(ctx, cartella, v)
	var interrotto *modelli.Interrotto
	switch {
	case errors.As(err, &interrotto):
		return fmt.Errorf("%s: scaricamento interrotto a %s di %s (%v): rilancia «gestrip modelli scarica %s», riparte da lì",
			v.Nome, mib(interrotto.Fatti), mib(interrotto.Totale), interrotto.Err, v.Nome)
	case err != nil:
		return fmt.Errorf("%s: %w", v.Nome, err)
	case es.GiaPresente:
		_, err = fmt.Fprintf(out, "%s: già presente e verificato in %s, non lo tocco\n", v.Nome, modelli.Percorso(cartella, v))
	case es.Ripresi > 0:
		_, err = fmt.Fprintf(out, "%s: scaricato (ripreso da %s) e verificato (SHA-256) in %s\n", v.Nome, mib(es.Ripresi), modelli.Percorso(cartella, v))
	default:
		_, err = fmt.Fprintf(out, "%s: scaricato e verificato (SHA-256) in %s\n", v.Nome, modelli.Percorso(cartella, v))
	}
	return err
}

// verificaModelli verifica le voci (dimensione e SHA-256, senza scrivere). Un modello presente ma
// diverso dal catalogo è sempre un errore; uno assente lo è solo se chiesto per nome.
func verificaModelli(ctx context.Context, cartella string, voci []modelli.Voce, perNome bool, out io.Writer) error {
	if len(voci) == 0 {
		_, err := fmt.Fprintln(out, "il catalogo non ha modelli: niente da verificare")
		return err
	}
	male := 0
	for _, v := range voci {
		st, err := modelli.Verifica(ctx, cartella, v)
		if err != nil {
			return fmt.Errorf("%s: %w", v.Nome, err)
		}
		riga := v.Nome + ": " + st.String()
		switch st {
		case modelli.Buono:
		case modelli.Assente:
			if n, ok := modelli.Parziale(cartella, v); ok {
				riga += fmt.Sprintf(" (scaricamento a metà, %s di %s: «gestrip modelli scarica %s» riprende)", mib(n), mib(v.Dimensione), v.Nome)
			}
			if perNome {
				male++
			}
		default:
			riga += " (non è il file del catalogo: spostalo o cancellalo a mano, poi «gestrip modelli scarica " + v.Nome + "»)"
			male++
		}
		if _, err := fmt.Fprintln(out, riga); err != nil {
			return err
		}
	}
	if male > 0 {
		return fmt.Errorf("%w: %d non a posto", errVerificaModelli, male)
	}
	return nil
}

// causaDi è l'errore senza il percorso (quello di *fs.PathError), per i messaggi di elenco.
func causaDi(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
