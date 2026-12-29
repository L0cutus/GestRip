package web

import (
	"strconv"
	"time"
)

// I testi del modo demo (slice 268, D-263), tutti qui.
//
// Approvati il 29/12/2026 (D-272): un cambio a testoFasciaDemo o testoPrivacyDemo va approvato di nuovo.
// Sono testo semplice (html/template lo scrive com'è, senza HTML). La durata è quella della riga demo_ricambio del file
// dell'apparecchio (slice 270), la stessa che legge chi azzera la demo: i testi non possono promettere altro.
func testoFasciaDemo(ricambio time.Duration) string {
	return "NEGOZIO DI PROVA, dati inventati. Quello che scrivi lo vedono tutti i visitatori: " +
		"non scrivere nomi, telefoni, email o altri dati veri. " + ogniQuanto(ricambio) + " si cancella tutto e si ricomincia."
}

// oreInLettere sono le ore scritte a parole; dalle undici in poi si scrivono in cifre.
var oreInLettere = []string{2: "due", 3: "tre", 4: "quattro", 5: "cinque", 6: "sei", 7: "sette", 8: "otto", 9: "nove", 10: "dieci"}

// ogniQuanto è «Ogni due ore»: demo_ricambio è fatta di ore intere, da una a ventiquattro.
func ogniQuanto(d time.Duration) string {
	switch ore := int(d / time.Hour); {
	case ore == 1:
		return "Ogni ora"
	case ore < len(oreInLettere):
		return "Ogni " + oreInLettere[ore] + " ore"
	default:
		return "Ogni " + strconv.Itoa(ore) + " ore"
	}
}

// testoPrivacyDemo sono i paragrafi di /privacy nel modo demo, al posto dell'informativa del negozio.
func testoPrivacyDemo(ricambio time.Duration) []string {
	return []string{
		"Questo è un negozio di prova di GestRip. Clienti, riparazioni e vendite sono inventati: qui non c'è nessun negozio vero e nessun cliente vero.",
		"Quello che scrivi lo può leggere chiunque apra la prova. Per favore non scrivere dati veri, né tuoi né di altri: niente nomi, telefoni, email o foto.",
		"Da qui non parte nessun messaggio: email, Telegram e stampe sono spenti. I pulsanti di WhatsApp aprono solo un testo sul tuo telefono, " +
			"senza un numero: decidi tu se mandarlo.",
		"Per funzionare la prova usa solo cookie tecnici e conserva, insieme alle azioni fatte, l'indirizzo di rete (IP) da cui arrivano. " +
			"Non ci sono statistiche né pubblicità.",
		ogniQuanto(ricambio) + " i dati della prova, compreso quello che hai scritto, si cancellano e si ricomincia da capo.",
		"Per domande, o per far togliere subito qualcosa, scrivi nel gruppo Telegram di GestRip.",
	}
}

// msgSpentoInDemo è la frase del 403 di una funzione chiusa nel modo demo.
const msgSpentoInDemo = "Nel negozio di prova questa funzione è spenta: niente è stato cambiato."
