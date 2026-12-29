package main

import (
	"strings"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Le frasi per il titolare di un ritorno finito dalla ripresa (slice 276), approvate da Stefano parola per parola (C-137, D-277).

// ritornoFinito è nelle frasi delle operazioni finite dalla ripresa: la pagina «Aggiornamenti» le riconosce da qui.
const ritornoFinito = "è finito: GestRip è alla versione "

// tornatoDaSolo: lo stesso per la prova che non è riuscita (slice 280).
const tornatoDaSolo = "GestRip è tornato da solo alla versione "

const datiAParte = " Quello che è stato scritto dopo non si vede più, ma è conservato a parte su questo computer per almeno 90 " +
	"giorni: se ti serve, chiama chi ti aiuta con GestRip. Tutti devono rifare l'accesso."

const fraseDisco = " Il disco di questo computer ha sbagliato una scrittura. GestRip funziona, ma fai controllare il disco da chi " +
	"ti aiuta con GestRip."

// fraseProvaFinita: l'aggiornamento finito dalla ripresa (slice 280), approvata da Stefano parola per parola (C-142). «I dati ci sono
// tutti» vale perché finisciLaProva dà «riuscito» solo con il database al suo posto, niente messo da parte e la nuova che risponde, e
// perché serve ha appena controllato il database.
func fraseProvaFinita(nuova string) string {
	return "L'aggiornamento alla " + nuova + " si era interrotto, di solito perché è mancata la corrente. Adesso " + ritornoFinito + nuova +
		" e i dati ci sono tutti."
}

// fraseProvaTornata: la prova interrotta non è riuscita nemmeno dopo, o si è interrotta troppe volte (slice 280),
// approvata da Stefano parola per parola (C-144).
func fraseProvaTornata(r *giornale.Registrazione) string {
	return "L'aggiornamento alla " + r.A + " si era interrotto, di solito perché è mancata la corrente, e non è andato a buon fine. " +
		tornatoDaSolo + r.Da + ", con i dati di prima dell'aggiornamento iniziato il " + quandoPtr(r.Iniziata) +
		"." + datiAParte
}

// provaFinita: sc è l'aggiornamento finito dalla ripresa, senza niente messo da parte.
func provaFinita(sc aggiorna.Scambio) bool {
	return sc.Esito == aggiorna.EsitoRiuscito && sc.DatiNuovi == "" && strings.HasPrefix(sc.Messaggio, aggiorna.InizioProvaRipresa)
}

// fraseDiChiusura è il testo che serve scrive nel giornale quando chiude da solo l'operazione r con l'esito sc. integro: il database è
// stato controllato adesso ed è intero; se no «i dati ci sono tutti» non si dice.
func fraseDiChiusura(r *giornale.Registrazione, sc aggiorna.Scambio, ch chiusura, integro bool) string {
	testo := inizioRichiusa + ch.testo
	if sc.Esito == aggiorna.EsitoRitornato && strings.HasPrefix(sc.Messaggio, aggiorna.InizioRitornoRipreso) {
		if r.Operazione == operazioneTornaIndietro {
			testo = "Il ritorno alla versione di prima si era interrotto, di solito perché è mancata la corrente. Adesso " +
				ritornoFinito + r.A + ", con i dati di prima dell'ultimo aggiornamento." + datiAParte
		} else {
			testo = "La versione nuova " + r.A + " non è partita bene, e mentre GestRip tornava alla " + r.Da + " si è interrotto " +
				"tutto, di solito perché è mancata la corrente. Adesso il ritorno " + ritornoFinito + r.Da + ", con i dati di prima " +
				"dell'aggiornamento iniziato il " + quandoPtr(r.Iniziata) + "." + datiAParte
		}
	}
	if provaFinita(sc) && integro {
		testo = fraseProvaFinita(r.A)
	}
	if sc.Esito == aggiorna.EsitoRitornato && strings.HasPrefix(sc.Messaggio, aggiorna.InizioAggiornamentoTornato) {
		testo = fraseProvaTornata(r)
	}
	if strings.Contains(sc.Messaggio, aggiorna.NotaDisco) {
		testo += fraseDisco
	}
	return testo
}
