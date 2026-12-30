package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"html/template"
	"net/http"
)

// La pagina che prende il posto delle due facce quando GestRip è fermo per il giornale delle operazioni (slice 277, D-274) o
// per il database rovinato (slice 288, D-290) o che manca (slice 290, D-293).
// Parole approvate da Stefano (C-137, D-277; quelle del database, D-290, in parte provvisorie; quelle del database che manca, C-153,
// D-293; quelle del file delle impostazioni, D-298), confrontate per intero nei test.

// Blocco dice che cosa scrivere nella pagina. I testi che vengono dal giornale arrivano già resi visibili.
type Blocco struct {
	Motivo MotivoDelBlocco
	// Dettagli è la riga per chi interviene, senza punto finale; vuota se il giornale non si legge.
	Dettagli string
	// Comando è quello da dare; vuoto se non ce n'è uno.
	Comando string
}

// MotivoDelBlocco è uno dei casi della pagina.
type MotivoDelBlocco int

const (
	// BloccoNonSiSa: il giornale non si legge. È lo zero: nel dubbio si dice che non si sa.
	BloccoNonSiSa MotivoDelBlocco = iota
	BloccoInterrotto
	BloccoNonRiuscito
	// BloccoDatabaseRovinato: non il giornale, il database (slice 288, D-290).
	BloccoDatabaseRovinato
	// BloccoDatabaseMancante: il database non c'è, e il negozio ha già lavorato (slice 290, D-293).
	BloccoDatabaseMancante
	// BloccoConfigurazioneMancante: manca il file di configurazione del PC (slice 292, D-298).
	BloccoConfigurazioneMancante
)

// Successo è la frase su che cosa è successo.
func (b Blocco) Successo() string {
	switch b.Motivo {
	case BloccoInterrotto:
		return "Un aggiornamento, o un'altra operazione sul programma, si è interrotto a metà. Di solito succede quando manca la corrente."
	case BloccoNonRiuscito:
		return "L'ultimo aggiornamento non è riuscito, e GestRip non è potuto tornare da solo alla versione di prima."
	case BloccoDatabaseRovinato:
		return "Il database, cioè l'archivio di clienti e riparazioni, risulta rovinato. Può succedere quando manca la corrente."
	case BloccoDatabaseMancante:
		return "Il database, cioè l'archivio di clienti e riparazioni, non è al suo posto."
	case BloccoConfigurazioneMancante:
		return "Il file con le impostazioni di questo computer non è al suo posto."
	default:
		return "Il file in cui GestRip segna gli aggiornamenti è rovinato: non si può sapere se l'ultimo è finito bene."
	}
}

// Apposta è la frase sul perché si è fermato.
func (b Blocco) Apposta() string {
	switch b.Motivo {
	case BloccoDatabaseRovinato:
		return "GestRip si è fermato apposta, per non peggiorare il danno."
	case BloccoConfigurazioneMancante:
		return "GestRip si è fermato apposta: senza quel file non farebbe i backup e i dettati potrebbero uscire dal negozio."
	}
	return "GestRip si è fermato apposta, per non rischiare di rovinare i dati."
}

// CheFare è la frase dopo «Che cosa fare.».
func (b Blocco) CheFare() string {
	switch b.Motivo {
	case BloccoInterrotto:
		return "Se è appena mancata la corrente aspetta 20 minuti con il computer acceso: GestRip prova a ripartire da solo. " +
			"Poi premi «Riprova». Se la pagina è ancora questa, chiama chi ti aiuta con GestRip."
	case BloccoDatabaseRovinato:
		return "Chiama chi ti aiuta con GestRip: bisogna rimettere i dati dall'ultimo backup buono. Quello che è stato scritto dopo " +
			"quel backup potrebbe mancare."
	case BloccoDatabaseMancante:
		return "Chiama chi ti aiuta con GestRip: bisogna ritrovarlo o rimettere i dati dall'ultimo backup buono. Quello che è stato " +
			"scritto dopo quel backup potrebbe mancare."
	case BloccoConfigurazioneMancante:
		return "Chiama chi ti aiuta con GestRip: bisogna rimettere quel file. I tuoi dati non sono stati toccati."
	}
	return "Chiama chi ti aiuta con GestRip."
}

const stileDelBlocco = `:root{color-scheme:light dark;--fondo:#f7f3ea;--carta:#fff;--testo:#1c1409;--bordo:#b8960c}
@media (prefers-color-scheme:dark){:root{--fondo:#17130c;--carta:#241e14;--testo:#f3ecdc;--bordo:#d4af37}}
*{box-sizing:border-box}
body{margin:0;padding:1rem;background:var(--fondo);color:var(--testo);font:1.125rem/1.55 system-ui,sans-serif}
main{max-width:42rem;margin:1rem auto;padding:1.25rem;background:var(--carta);border:1px solid var(--bordo);border-radius:.75rem;overflow-wrap:anywhere}
h1{margin:0 0 1rem;font-size:1.6rem;line-height:1.25}
a{display:inline-block;padding:.6rem 1.4rem;border:2px solid var(--bordo);border-radius:.5rem;color:inherit;font-weight:600;text-decoration:none}
a:focus-visible{outline:3px solid currentColor;outline-offset:2px}
small{font-size:.9rem}`

var modelloDelBlocco = template.Must(template.New("blocco").Parse(`<!DOCTYPE html>
<html lang="it"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>GestRip è fermo</title><style>` +
	stileDelBlocco + `</style></head><body><main>
<h1>GestRip è fermo</h1>
<p>{{.Successo}}</p>
<p>{{.Apposta}}</p>
<p><b>Che cosa fare.</b> {{.CheFare}}</p>
<p><a href="/">Riprova</a></p>
<p>Non cancellare e non spostare niente. Spegnere e riaccendere più volte non serve.</p>
<p><small>Per chi interviene{{with .Dettagli}}: {{.}}{{end}}{{with .Comando}}. Comando: {{.}}{{end}}</small></p>
</main></body></html>
`))

// cspDelBlocco lascia passare solo il foglio di stile scritto dentro la pagina, riconosciuto dalla sua impronta.
var cspDelBlocco = func() string {
	h := sha256.Sum256([]byte(stileDelBlocco))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(h[:]) +
		"'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

// PagineDiBlocco dà le due facce di GestRip fermo: 503 a tutto, con ogni metodo e su ogni percorso, senza cache. Il personale legge
// la pagina, i clienti solo che c'è una manutenzione. /healthz non dice mai «ok»: l'aiutante dello scambio non deve scambiarle per
// una versione che lavora. Non aprono niente e il corpo delle richieste non lo leggono.
func PagineDiBlocco(b Blocco) (interna, pubblica http.Handler, err error) {
	var pagina bytes.Buffer
	if err := modelloDelBlocco.Execute(&pagina, b); err != nil {
		return nil, nil, err
	}
	return bloccata(func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write(pagina.Bytes()) // il browser può essere già andato via
	}), bloccata(rispondiInManutenzione), nil
}

func bloccata(rispondi func(http.ResponseWriter)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		k := w.Header()
		k.Set("Cache-Control", "no-store")
		k.Set("Content-Security-Policy", cspDelBlocco)
		k.Set("Referrer-Policy", "no-referrer")
		k.Set("X-Content-Type-Options", "nosniff")
		k.Set("Connection", "close") // il corpo non letto non serve a un'altra richiesta, e la chiusura non aspetta
		if r.URL.Path == "/healthz" {
			k.Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("unavailable"))
			return
		}
		rispondi(w)
	})
}
