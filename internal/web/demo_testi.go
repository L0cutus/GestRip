package web

// I testi del modo demo (slice 268, D-263), tutti qui.
//
// BOZZE: testoFasciaDemo e testoPrivacyDemo li deve approvare il titolare del progetto prima che la demo vada in linea.
// Sono testo semplice (html/template lo scrive com'è, senza HTML). Le «due ore» sono la durata prevista dalla slice 270:
// se cambia là, cambia qui.
const testoFasciaDemo = "NEGOZIO DI PROVA, dati inventati. Quello che scrivi lo vedono tutti i visitatori: " +
	"non scrivere nomi, telefoni, email o altri dati veri. Ogni due ore si cancella tutto e si ricomincia."

// testoPrivacyDemo sono i paragrafi di /privacy nel modo demo, al posto dell'informativa del negozio.
var testoPrivacyDemo = []string{
	"Questo è un negozio di prova di GestRip. Clienti, riparazioni e vendite sono inventati: qui non c'è nessun negozio vero e nessun cliente vero.",
	"Quello che scrivi lo può leggere chiunque apra la prova. Per favore non scrivere dati veri, né tuoi né di altri: niente nomi, telefoni, email o foto.",
	"Da qui non parte nessun messaggio: email, Telegram e stampe sono spenti. I pulsanti di WhatsApp aprono solo un testo sul tuo telefono, " +
		"senza un numero: decidi tu se mandarlo.",
	"Per funzionare la prova usa solo cookie tecnici e conserva, insieme alle azioni fatte, l'indirizzo di rete (IP) da cui arrivano. " +
		"Non ci sono statistiche né pubblicità.",
	"Ogni due ore i dati della prova, compreso quello che hai scritto, si cancellano e si ricomincia da capo.",
	"Per domande, o per far togliere subito qualcosa: [contatto da decidere].",
}

// msgSpentoInDemo è la frase del 403 di una funzione chiusa nel modo demo.
const msgSpentoInDemo = "Nel negozio di prova questa funzione è spenta: niente è stato cambiato."
