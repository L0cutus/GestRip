package main

// L'indirizzo remoto importato dell'assistente (slice 201e-2, D-221): nello standalone ancora fermo, prima della copia
// che il Go importa (subito prima dei lavori spenti, che restano gli ultimi), il passo scrive con Settings.put/3 (la
// funzione della pagina, senza il suo changeset) l'indirizzo dell'estrazione indirizzoImportatoBanco, un https verso
// un nome .invalid, che non si risolve: nessuna richiesta esce, né dallo standalone né dal Go. Il Go lo riceve con
// l'import, senza la conferma del titolare (assist.ai.remoto_confermato è solo Go), quindi lo tiene fermo finché il
// titolare non lo conferma (lo scenario browser solo Go assistente-conferma).
//
// Perché nell'estrazione e senza modello (e non nella trascrizione): così le due app mostrano lo stesso dappertutto
// fuori dal testo della conferma. L'estrazione senza modello non è configurata nemmeno nello standalone (usable?/1
// vuole indirizzo e modello): la spia della pagina Assistente dice «Non configurato» in tutte e due, la busta nuova ha
// «🔒 Dettato AI» in tutte e due e il microfono non c'è (sta solo dentro il riquadro del dettato), «✦ Prova il modello»
// dice in tutte e due che non è configurato. Con l'indirizzo nella trascrizione invece lo standalone direbbe
// «Configurato» e il Go «Non configurato» (da confermare), e dopo assistente-salva (estrazione sul modello finto) lo
// standalone mostrerebbe il microfono e il Go no. Resta diverso solo il riquadro #ai-remote del Go (testo e
// pulsante), classificato con la D-221.
//
// Lo script controlla con le funzioni dello standalone che l'indirizzo sia quello e che l'estrazione non sia
// configurata. L'esito è una sola riga GR_ASSISTENTE:.

import (
	"errors"
	"fmt"
)

const passoAssistenteRemoto = "assistente-remoto"

// indirizzoImportatoBanco è l'indirizzo remoto importato dei dati sintetici: https, un nome .invalid (RFC 2606).
const indirizzoImportatoBanco = "https://modello-importato.invalid"

// scriptAssistenteRemoto è lo script del passo.
func scriptAssistenteRemoto() string {
	return `GestripStandalone.LegacyImport.Release.quiet!()
{:ok, _} = Application.ensure_all_started(:gestrip_standalone)
alias GestripStandalone.{Assist, Repo, Settings}
scrittura = Settings.put(Repo, "assist.ai.endpoint", "` + indirizzoImportatoBanco + `")
config = Assist.Config.get(:ai)
case {scrittura, config.endpoint, config.model, Assist.configured?(:ai)} do
  {{:ok, _}, "` + indirizzoImportatoBanco + `", nil, false} -> IO.puts("GR_ASSISTENTE:ok")
  altro -> IO.puts("GR_ASSISTENTE:errore " <> inspect(altro, limit: 5)); System.halt(1)
end`
}

// comandoAssistenteRemoto gira come gli altri passi: stessa immagine, senza rete, stesse protezioni e stessi dati
// dell'istanza.
func comandoAssistenteRemoto(n nomi, img string, env []string) []string {
	a := append(passoSenzaRete(n, passoAssistenteRemoto), protezioniStandalone(n)...)
	a = append(a, montaggiStandalone(n)...)
	a = append(a, env...)
	return append(a, img, "bin/gestrip_standalone", "eval", scriptAssistenteRemoto())
}

// leggiEsitoAssistenteRemoto vuole una sola riga GR_ASSISTENTE:, riuscita.
func leggiEsitoAssistenteRemoto(out string) error {
	righe := righeMarcatore(out, "GR_ASSISTENTE:")
	switch {
	case len(righe) != 1:
		return fmt.Errorf("indirizzo remoto nello standalone: %d righe GR_ASSISTENTE, ne serve una", len(righe))
	case righe[0] != "ok":
		return fmt.Errorf("indirizzo remoto nello standalone: %s", righe[0])
	}
	return nil
}

// assistenteRemotoStandalone fa il passo e ne controlla l'esito.
func assistenteRemotoStandalone(n nomi, img string, env []string) error {
	fmt.Println("catena: indirizzo remoto dell'estrazione nello standalone (da confermare nel Go)…")
	out, errDocker := dockerTiene(comandoAssistenteRemoto(n, img, env)...)
	if err := leggiEsitoAssistenteRemoto(out); err != nil {
		return errors.Join(err, errDocker)
	}
	if errDocker != nil {
		return fmt.Errorf("indirizzo remoto nello standalone: %w", errDocker)
	}
	return nil
}
