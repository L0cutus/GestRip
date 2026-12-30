package web

// La pagina «Aggiornamenti» (slice 216b, D-226), solo Go, solo il titolare, in sola lettura:
//   - GET /settings/aggiornamenti: versione di adesso, canale, server degli aggiornamenti solo «impostato» o «non
//     impostato» (mai l'indirizzo), controllo giornaliero acceso o spento con il motivo, ultimo controllo (in memoria:
//     dopo un riavvio «non ancora fatto»), versione nuova pronta, ultimo esito del giornale e dello stato dell'aiutante,
//     versioni tenute in releases con la corrente, spazio di copie e dati messi da parte con la data di cancellazione
//     (la stessa del banner), il link a «Torna alla versione di prima» solo quando c'è un aggiornamento da disfare;
//   - lo stato lo calcola serve (PaginaAggiornamenti) solo quando il titolare apre la pagina, con un tempo massimo per
//     le letture dal disco: niente scritto sul disco o nel database, nessuna richiesta all'aiutante, nessuna riga del
//     registro;
//   - dalla slice 213b (D-229) l'unica azione è «Aggiorna stanotte» con il suo annullamento (notte.go), con lo stato
//     della prenotazione.

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
)

// PaginaAggiornamenti è lo stato della pagina «Aggiornamenti» di serve (cmd/gestrip, paginaAggiornamentiDiServe).
type PaginaAggiornamenti interface {
	Stato(ctx context.Context) StatoAggiornamenti
}

// StatoAggiornamenti è quello che la pagina mostra. Le parti lette dal disco hanno un Problema: se non è vuoto la
// parte non si è letta (o il tempo è scaduto) e la pagina mostra quello al suo posto.
type StatoAggiornamenti struct {
	Versione, Canale string
	// IndirizzoImpostato: aggiornamenti_indirizzo c'è nel file dell'apparecchio (l'indirizzo non si mostra).
	IndirizzoImpostato bool
	// ControlloSpento è il motivo in parole del controllo giornaliero spento; "" se è acceso.
	ControlloSpento string
	// UltimoControllo è nil se il lavoro non ne ha ancora fatto uno da quando serve è partito.
	UltimoControllo *ControlloFatto
	// Disponibile è la versione nuova già scaricata e controllata ("" se nessuna), con il suo canale.
	Disponibile, CanaleDisponibile string
	// Giornale è l'ultima operazione del giornale, Stato l'ultimo scambio nel file di stato dell'aiutante.
	Giornale, Stato UltimaOperazione
	// Versioni sono quelle tenute in releases, dalla più vecchia; Corrente quella in uso ("" se non si legge).
	Versioni         []string
	Corrente         string
	VersioniProblema string
	Spazio           SpazioAggiornamenti
	// DaDisfare: c'è un aggiornamento da disfare (il link alla pagina del torna-indietro). DaDisfareProblema: il
	// controllo non si è fatto (tempo scaduto o errore), la pagina lo dice al posto del link.
	DaDisfare         bool
	DaDisfareProblema string
	// Prenotazione è la prenotazione dell'aggiornamento notturno (slice 213b, notte.go); nil se non c'è.
	Prenotazione *StatoPrenotazione
}

// ControlloFatto è l'ultimo controllo degli aggiornamenti: quando e com'è andato, in parole.
type ControlloFatto struct {
	Quando time.Time
	Esito  string
}

// UltimaOperazione è l'ultima operazione del giornale o l'ultimo scambio dell'aiutante. Esito è già in parole.
type UltimaOperazione struct {
	Problema   string
	Nessuna    bool
	Operazione string
	Da, A      string
	Quando     time.Time
	Esito      string
	// RisoltaAMano: il giornale risolto a mano dal tecnico (slice 223); Quando è l'ora della risoluzione, Operazione
	// (con Da e A) quella risolta se si sa, altrimenti vuota. Esito non serve.
	RisoltaAMano bool
}

// SpazioAggiornamenti è lo spazio occupato dai resti degli aggiornamenti nella cartella dei dati.
type SpazioAggiornamenti struct {
	Problema string
	// CopieScambio: scambio-prima/<id>; CopieMigrazione: gestrip.db.prima-di-…
	CopieScambio, CopieMigrazione Occupato
	// MessiDaParte: messi-da-parte/<…> e i gruppi gestrip.db.dopo-…, dal più vecchio.
	MessiDaParte []GruppoMessoDaParte
	// Regole sono quelle della pulizia automatica; nil se qui non gira (copia isolata, sviluppo): niente si cancella
	// da solo.
	Regole *RegolePulizia
}

// RegolePulizia sono i numeri della pulizia dei resti (internal/pulizia) e la fascia del giro di ogni giorno.
type RegolePulizia struct {
	CopieDaTenere, GiorniConservazione, GiorniAvviso int
	Fascia                                           string
}

// Occupato è quante voci e quanti byte; Condivisi sono i file con altri collegamenti fissi (per esempio le foto messe
// da parte con un collegamento all'archivio in uso): non occupano spazio in più e non sono nei byte.
type Occupato struct {
	Voci      int
	Byte      int64
	Condivisi int
}

// GruppoMessoDaParte è un gruppo di dati messi da parte, con le date della pulizia (Cancellazione come nel banner,
// zero senza avviso; NonPrima zero se la pulizia non lo conosce).
type GruppoMessoDaParte struct {
	MessaDaParte
	Occupato
}

const rottaAggiornamenti = "/settings/aggiornamenti"

// datiAggiornamenti è la pagina, con le date e le dimensioni già scritte.
type datiAggiornamenti struct {
	NonDisponibile                 bool
	Versione, Canale               string
	Indirizzo                      bool
	Spento                         string
	UltimoControllo                string
	Disponibile, CanaleDisponibile string
	Giornale, Stato                string
	Versioni                       string
	SpazioProblema                 string
	CopieScambio, CopieMigrazione  string
	Gruppi                         []gruppoVista
	NessunGruppo                   bool
	Regole                         *RegolePulizia
	DaDisfare                      bool
	DaDisfareProblema              string
	RottaTornaIndietro             string
	// Notte è la sezione «Aggiorna stanotte» (nil: niente sezione), con le rotte dei due moduli.
	Notte                       *notteVista
	RottaStanotte, RottaAnnulla string
	// RottaRitornoAnnulla è l'annullamento del ritorno prenotato (215b).
	RottaRitornoAnnulla string
}

type gruppoVista struct {
	Cosa, Versione, Dimensione, Condivisi, Quando string
}

// quando è un istante come lo scrive la pagina: «15/12/2026 alle 22:00» (ora di Roma).
func quando(t time.Time) string { return clock.Formatta(t, "02/01/2006 alle 15:04") }

// condivisi è «più N file in comune con altri file (…)», "" senza.
func condivisi(o Occupato) string {
	if o.Condivisi == 0 {
		return ""
	}
	return fmt.Sprintf("più %d file in comune con altri file (non occupano spazio in più)", o.Condivisi)
}

// copie è «N copie, X MB», con i file in comune se ci sono.
func copie(o Occupato) string {
	n := "copie"
	if o.Voci == 1 {
		n = "copia"
	}
	r := fmt.Sprintf("%d %s, %s", o.Voci, n, dimensione(o.Byte))
	if c := condivisi(o); c != "" {
		r += ", " + c
	}
	return r
}

// operazione è l'ultima operazione in parole, con il testo per «nessuna».
func operazione(u UltimaOperazione, nessuna string) string {
	switch {
	case u.Problema != "":
		return u.Problema
	case u.Nessuna:
		return nessuna
	}
	var b strings.Builder
	if u.RisoltaAMano {
		b.WriteString("Risolta a mano da chi ti aiuta con GestRip il " + quando(u.Quando))
		if u.Operazione != "" {
			b.WriteString(" (era: " + u.Operazione)
			if u.Da != "" || u.A != "" {
				fmt.Fprintf(&b, " da %s a %s", u.Da, u.A)
			}
			b.WriteString(")")
		}
		return b.String()
	}
	b.WriteString(u.Operazione)
	if u.Da != "" || u.A != "" {
		fmt.Fprintf(&b, " da %s a %s", u.Da, u.A)
	}
	if !u.Quando.IsZero() {
		if b.Len() > 0 { // senza operazione: lo stato ricostruito a mano (slice 289a)
			b.WriteString(", ")
		}
		b.WriteString(quando(u.Quando))
	}
	b.WriteString(": " + u.Esito)
	return b.String()
}

// datiDegliAggiornamenti prepara la pagina dallo stato.
func datiDegliAggiornamenti(st StatoAggiornamenti) datiAggiornamenti {
	d := datiAggiornamenti{Versione: st.Versione, Canale: st.Canale, Indirizzo: st.IndirizzoImpostato, Spento: st.ControlloSpento,
		UltimoControllo: "non ancora fatto da quando GestRip è partito", Disponibile: st.Disponibile, CanaleDisponibile: st.CanaleDisponibile,
		Giornale: operazione(st.Giornale, "nessuna operazione registrata"), Stato: operazione(st.Stato, "nessuno scambio registrato"),
		DaDisfare: st.DaDisfare, DaDisfareProblema: st.DaDisfareProblema, RottaTornaIndietro: rottaTornaIndietro}
	if u := st.UltimoControllo; u != nil {
		d.UltimoControllo = quando(u.Quando) + ": " + u.Esito
	}
	if st.VersioniProblema != "" {
		d.Versioni = st.VersioniProblema
	} else {
		v := make([]string, 0, len(st.Versioni))
		for _, x := range st.Versioni {
			if x == st.Corrente {
				x += " (quella in uso)"
			}
			v = append(v, x)
		}
		d.Versioni = strings.Join(v, ", ")
	}
	sp := st.Spazio
	if sp.Problema != "" {
		d.SpazioProblema = sp.Problema
		return d
	}
	d.CopieScambio, d.CopieMigrazione, d.Regole = copie(sp.CopieScambio), copie(sp.CopieMigrazione), sp.Regole
	d.NessunGruppo = len(sp.MessiDaParte) == 0
	for _, g := range sp.MessiDaParte {
		v := gruppoVista{Cosa: g.Cosa, Versione: g.Versione, Dimensione: dimensione(g.Byte), Condivisi: condivisi(g.Occupato)}
		switch {
		case sp.Regole == nil:
			v.Quando = "nessuna data di cancellazione: per ora non si cancella da solo"
		case !g.Cancellazione.IsZero():
			v.Quando = "si cancella il " + clock.Locale(g.Cancellazione).Format("02/01/2006")
		case !g.NonPrima.IsZero():
			v.Quando = fmt.Sprintf("si cancella non prima del %s (l'avviso arriva %d giorni prima)",
				clock.Locale(g.NonPrima).Format("02/01/2006"), sp.Regole.GiorniAvviso)
		default:
			v.Quando = "data non ancora calcolata: la pulizia passa ogni giorno " + sp.Regole.Fascia
		}
		d.Gruppi = append(d.Gruppi, v)
	}
	return d
}

// paginaAggiornamenti è GET /settings/aggiornamenti.
func (f *facciaWeb) paginaAggiornamenti(w http.ResponseWriter, r *http.Request) {
	d := datiAggiornamenti{NonDisponibile: true}
	if f.aggiornamenti != nil {
		st := f.aggiornamenti.Stato(r.Context())
		d = datiDegliAggiornamenti(st)
		d.Notte = vistaNotte(st, f.prenotazione != nil, f.ritorno != nil, f.orologio.Adesso())
		d.RottaStanotte, d.RottaAnnulla, d.RottaRitornoAnnulla = rottaStanotte, rottaAnnulla, rottaRitornoAnnulla
	}
	f.mostraConInfo(w, r, "aggiornamenti", http.StatusOK, "", "", d)
}

// registraAggiornamenti registra la pagina e, dalla 213b, le due azioni della prenotazione notturna (solo il
// titolare).
func (f *facciaWeb) registraAggiornamenti(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaAggiornamenti, soloTitolare, f.paginaAggiornamenti)
	f.rotta(mux, "POST "+rottaStanotte, soloTitolare, f.prenotaStanotte)
	f.rotta(mux, "POST "+rottaAnnulla, soloTitolare, f.annullaStanotte)
}
