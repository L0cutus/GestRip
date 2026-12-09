package web

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/L0cutus/gestrip/internal/emergenza"
)

// Il registro di emergenza in sola lettura e il banner (slice 180, EME-01, EME-03, EME-04, EME-21), come EmergencyLive
// :index e :show, Layouts.emergency_banner/1 e il pipeline :emergency_banner dello standalone a go-baseline, senza
// LiveView:
//   - GET /emergenza (titolare e dipendente, live_session :authenticated): titolo, frase, «❓ Come funziona», l'evento
//     aperto in sola lettura («⚠ Evento aperto», inizio, motivo, matricola, «📜 Vedi righe»), «Storico eventi chiusi»
//     (50, dal più recente per inizio). Il modulo di apertura e «🔒 Chiudi evento» arrivano nella 181;
//   - GET /emergenza/{id}: intestazione, righe per numero con «STORNO», ora e importo, il pagamento con le parole del
//     modulo (D-175), conteggio e totale (somma esatta, anche oltre int64: emergenza.TotaleEuro). I moduli delle righe
//     arrivano dalla 182. Un id che non è un intero positivo (Id.positive/1: «+5» e «007» valgono), oltre i 64 bit (D-56)
//     o un evento che non c'è: l'indice con «Evento d'emergenza non trovato.»;
//   - i link ai documenti («Pacchetto» e «CSV» dello storico, «📄 Ricevuta» e «📲 Condividi / Stampa» delle righe, la
//     sezione «📦 Documenti dell'evento») compaiono ognuno solo quando la sua rotta c'è (haRotta, come le voci del menu):
//     niente link verso un 404 finché le slice 185–188 non le registrano con i pattern qui sotto. La ricevuta, quando
//     arriva, si mostra anche a evento chiuso (D-176);
//   - il banner (bannerEmergenza) su ogni pagina interna con il guscio, una lettura dell'evento corrente per pagina (la
//     pagina dell'indice passa la sua, così banner e riquadro dicono la stessa cosa); mai sulle pagine pubbliche, su
//     login, reset e invito, né su PDF, CSV, foto e JSON, che non passano da mostraConInfo con il guscio interno;
//   - niente righe d'audit, come lo standalone.

const (
	rottaEmergenza         = "/emergenza"
	patternIndiceEmergenza = "GET " + rottaEmergenza
	patternEventoEmergenza = "GET /emergenza/{id}"
	// Le rotte dei documenti (piano T4.14, slice 185–188): i pattern che quelle slice registrano. Le pagine ne mostrano i
	// link solo quando ci sono.
	patternRicevutaEmergenza  = "GET /emergenza/{evento}/riga/{id}/ricevuta.pdf"
	patternRiepilogoEmergenza = "GET /emergenza/{evento}/cumulativo.pdf"
	patternPacchettoEmergenza = "GET /emergenza/{evento}/pacchetto.pdf"
	patternCSVEmergenza       = "GET /emergenza/{evento}/export.csv"

	msgEventoEmergenzaNonTrovato = "Evento d'emergenza non trovato."
)

// Emergenza è quello che le pagine e il banner leggono del registro (internal/emergenza).
type Emergenza interface {
	EventoCorrente(ctx context.Context) (*emergenza.EventoSalvato, error)
	Storico(ctx context.Context) ([]emergenza.EventoSalvato, error)
	Evento(ctx context.Context, id int64) (emergenza.EventoSalvato, []emergenza.RigaSalvata, error)
}

// registraEmergenza registra le due pagine, per tutto il personale.
func (f *facciaWeb) registraEmergenza(mux *http.ServeMux) {
	f.rottaConGuscio(mux, patternIndiceEmergenza, personale, f.indiceEmergenza)
	f.rottaConGuscio(mux, patternEventoEmergenza, personale, f.eventoEmergenza)
}

// bannerEmergenzaVista è il banner del guscio: l'evento aperto a cui porta «Apri registro →».
type bannerEmergenzaVista struct {
	ID int64
}

// conEventoCorrente è una pagina che ha già letto l'evento corrente (l'indice): il banner usa quello.
type conEventoCorrente interface {
	eventoCorrente() *emergenza.EventoSalvato
}

// bannerEmergenza è il banner di una pagina interna: load_emergency_event/2, una lettura per pagina. Il falso è un
// registro che non si legge: la pagina è l'errore, come lo standalone (current_event/0 solleva nel pipeline).
func (f *facciaWeb) bannerEmergenza(r *http.Request, dati any) (*bannerEmergenzaVista, bool) {
	var e *emergenza.EventoSalvato
	if c, ok := dati.(conEventoCorrente); ok {
		e = c.eventoCorrente()
	} else {
		if f.emergenza == nil {
			return nil, true
		}
		var err error
		if e, err = f.emergenza.EventoCorrente(r.Context()); err != nil {
			f.registro.Error("evento d'emergenza corrente non letto", "errore", err.Error())
			return nil, false
		}
	}
	if e == nil {
		return nil, true
	}
	return &bannerEmergenzaVista{ID: e.ID}, true
}

// eventoEmergenzaVista è un evento come lo scrivono le due pagine.
type eventoEmergenzaVista struct {
	ID        int64
	Inizio    string
	Fine      string // "" se aperto
	Motivo    string
	Matricola *string
}

func vistaEventoEmergenza(e emergenza.EventoSalvato) eventoEmergenzaVista {
	v := eventoEmergenzaVista{ID: e.ID, Inizio: emergenza.Timbro(e.Inizio), Motivo: e.Motivo, Matricola: e.Matricola}
	if e.Fine != nil {
		v.Fine = emergenza.Timbro(*e.Fine)
	}
	return v
}

// voceStoricoEmergenza è un evento chiuso dello storico con i suoi link, "" senza la rotta.
type voceStoricoEmergenza struct {
	eventoEmergenzaVista
	Pacchetto, CSV string
}

// datiEmergenza è l'indice.
type datiEmergenza struct {
	Aperto   *eventoEmergenzaVista
	Storico  []voceStoricoEmergenza
	corrente *emergenza.EventoSalvato
}

func (d datiEmergenza) eventoCorrente() *emergenza.EventoSalvato { return d.corrente }
func (datiEmergenza) titoloPagina() string                       { return "Registro d'Emergenza" }

// indirizzoEvento è /emergenza/<id> seguito da coda.
func indirizzoEvento(id int64, coda string) string {
	return rottaEmergenza + "/" + strconv.FormatInt(id, 10) + coda
}

// indiceEmergenza è GET /emergenza (handle_params :index).
func (f *facciaWeb) indiceEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("registro di emergenza senza il registro")
		Errore(w, r)
		return
	}
	corrente, err := f.emergenza.EventoCorrente(r.Context())
	if err != nil {
		f.registro.Error("evento d'emergenza corrente non letto", "errore", err.Error())
		Errore(w, r)
		return
	}
	storico, err := f.emergenza.Storico(r.Context())
	if err != nil {
		f.registro.Error("storico del registro di emergenza non letto", "errore", err.Error())
		Errore(w, r)
		return
	}
	d := datiEmergenza{corrente: corrente}
	if corrente != nil {
		v := vistaEventoEmergenza(*corrente)
		d.Aperto = &v
	}
	pacchetto, csv := f.haRotta(patternPacchettoEmergenza), f.haRotta(patternCSVEmergenza)
	for _, e := range storico {
		x := voceStoricoEmergenza{eventoEmergenzaVista: vistaEventoEmergenza(e)}
		if pacchetto {
			x.Pacchetto = indirizzoEvento(e.ID, "/pacchetto.pdf?download=1")
		}
		if csv {
			x.CSV = indirizzoEvento(e.ID, "/export.csv")
		}
		d.Storico = append(d.Storico, x)
	}
	f.mostraCon(w, r, "emergenza", http.StatusOK, "", d)
}

// rigaEmergenzaVista è una riga del dettaglio.
type rigaEmergenzaVista struct {
	ID, Numero  int64
	Storno      bool
	Ora         string
	Importo     string
	Descrizione string
	Cliente     *string
	Pagamento   string // l'etichetta del modulo (D-175)
	Aliquota    int
	IVA         string
	Ricevuta    string // l'indirizzo della ricevuta, "" senza la rotta
}

// documentiEmergenzaVista sono i link della sezione «📦 Documenti dell'evento», "" senza la rotta.
type documentiEmergenzaVista struct {
	Pacchetto, Riepilogo, CSV string // senza query: la pagina aggiunge ?download=1 dove serve
}

// datiEventoEmergenza è il dettaglio.
type datiEventoEmergenza struct {
	Evento    eventoEmergenzaVista
	Righe     []rigaEmergenzaVista
	Totale    string
	Documenti *documentiEmergenzaVista // nil senza nessuna rotta dei documenti
}

func (datiEventoEmergenza) titoloPagina() string { return "Registro d'Emergenza" }

// eventoEmergenza è GET /emergenza/{id} (show_event/2).
func (f *facciaWeb) eventoEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("evento d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	var e emergenza.EventoSalvato
	var righe []emergenza.RigaSalvata
	err := emergenza.ErrEventoNonTrovato
	if ok {
		e, righe, err = f.emergenza.Evento(r.Context(), id)
	}
	switch {
	case errors.Is(err, emergenza.ErrEventoNonTrovato):
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
		return
	case err != nil:
		f.registro.Error("evento d'emergenza non letto", "errore", err.Error())
		Errore(w, r)
		return
	}
	d := datiEventoEmergenza{Evento: vistaEventoEmergenza(e)}
	ricevuta := f.haRotta(patternRicevutaEmergenza)
	lordi := make([]int64, 0, len(righe))
	for _, x := range righe {
		v := rigaEmergenzaVista{ID: x.ID, Numero: x.Numero, Storno: x.StornoDi != nil, Ora: emergenza.Ora(x.Il),
			Importo: emergenza.Euro(x.Lordo), Descrizione: x.Descrizione, Cliente: x.Cliente,
			Pagamento: emergenza.EtichettaPagamento(x.Pagamento), Aliquota: x.Aliquota, IVA: emergenza.Euro(x.IVA)}
		if ricevuta {
			v.Ricevuta = indirizzoEvento(e.ID, "/riga/"+strconv.FormatInt(x.ID, 10)+"/ricevuta.pdf")
		}
		d.Righe = append(d.Righe, v)
		lordi = append(lordi, x.Lordo)
	}
	d.Totale = emergenza.TotaleEuro(lordi)
	var doc documentiEmergenzaVista
	if f.haRotta(patternPacchettoEmergenza) {
		doc.Pacchetto = indirizzoEvento(e.ID, "/pacchetto.pdf")
	}
	if f.haRotta(patternRiepilogoEmergenza) {
		doc.Riepilogo = indirizzoEvento(e.ID, "/cumulativo.pdf")
	}
	if f.haRotta(patternCSVEmergenza) {
		doc.CSV = indirizzoEvento(e.ID, "/export.csv")
	}
	if doc != (documentiEmergenzaVista{}) {
		d.Documenti = &doc
	}
	f.mostraCon(w, r, "emergenza_evento", http.StatusOK, "", d)
}
