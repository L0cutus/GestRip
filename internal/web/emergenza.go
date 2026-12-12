package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/accounts"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/emergenza"
	"github.com/L0cutus/gestrip/internal/uscita"
)

// Il registro di emergenza in sola lettura e il banner (slice 180, EME-01, EME-03, EME-04, EME-21), come EmergencyLive
// :index e :show, Layouts.emergency_banner/1 e il pipeline :emergency_banner dello standalone a go-baseline, senza
// LiveView:
//   - GET /emergenza (titolare e dipendente, live_session :authenticated): titolo, frase, «❓ Come funziona», l'evento
//     aperto in sola lettura («⚠ Evento aperto», inizio, motivo, matricola, «📜 Vedi righe»), «Storico eventi chiusi»
//     (50, dal più recente per inizio). Il modulo di apertura e «🔒 Chiudi evento» dalla 181 (sotto);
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
//     login, reset e invito, né su PDF, CSV, foto e JSON, che non passano da mostraConInfo con il guscio interno; mai
//     sulla firma (D-183, slice 189); un registro illeggibile non dà l'errore sulle pagine del backup (voce 41, 189);
//   - niente righe d'audit, come lo standalone.
//
// Apertura e chiusura (slice 181, EME-02, EME-14, EME-22 in parte), come gli eventi open e close di EmergencyLive:
//   - POST /emergenza/apri (titolare e dipendente): il modulo «Apri nuovo evento» dell'indice (event[reason],
//     event[recorder_serial]) letto con emergenza.LeggiEvento (motivo vuoto → D-178); un errore ridisegna l'indice con i
//     valori mandati e l'errore sotto il campo; il secondo evento aperto lo rifiuta l'indice unico («Esiste già un evento
//     aperto…», di nuovo all'indice); aperto, la pagina dell'evento con «Evento d'emergenza aperto.» (un redirect: il
//     banner si ridisegna). Se apre il dipendente, l'avviso Telegram al titolare dopo il commit (emergenza.Apri);
//   - POST /emergenza/{id}/chiudi, solo del titolare dentro la pagina comune (azioneDelTitolare: il dipendente torna
//     all'indice con «Solo il titolare può chiudere l'evento d'emergenza.», niente scritto, ruolo riletto): chiusa,
//     l'indice con «Evento d'emergenza chiuso.»; già chiusa o inesistente (anche un id che non è un intero positivo),
//     l'indice con il rifiuto;
//   - le due conferme (data-confirm, come phoenix_html): l'apertura con il testo dello standalone, la chiusura con
//     quello della D-177 (l'ordine giusto: prima chiudi, poi scarica il pacchetto). Senza JavaScript i pulsanti mandano
//     il modulo senza chiedere, come le altre conferme data-confirm del Go.
//
// La riga libera (slice 182, EME-05, EME-07, EME-11, EME-22 in parte; dalla 183 le altre due modalità e la riga legata a
// una busta: emergenza_busta.go), come gli eventi mode, entry e save di
// EmergencyLive:
//   - la sezione «➕ Aggiungi riga» della pagina dell'evento, solo con l'evento aperto: le modalità sono link ?modo=
//     (D-179) e ognuna compare solo quando c'è la sua rotta (come i link dei documenti): oggi solo «✏ Libera», il suo
//     pannello e il modulo (Descrizione *, Importo lordo € * con la tastiera decimale, IVA %, Pagamento, Cliente
//     (opz.), «➕ Registra riga»). «📷 QR rip.» e «🔎 Ricerca» compaiono con le loro rotte (patternQREmergenza e
//     patternScegliEmergenza, registrate dalla 183);
//   - POST /emergenza/{id}/righe (titolare e dipendente): entry[…] letti con emergenza.LeggiRiga (l'ultimo valore, come
//     Plug; un modulo senza campi entry[…] non fa niente, come save senza entry); busta, numero, anno, evento, autore,
//     imponibile e IVA non si leggono mai dal modulo (nemmeno busta_id o entry[gross_cents]). Un errore dei campi
//     ridisegna la pagina dell'evento (200) con i valori mandati e l'errore sotto il campo (lo zero, dalla 183, sotto
//     l'importo: D-181); scritta, la pagina
//     dell'evento con «Riga #N registrata.» e il modulo vuoto; evento chiuso: la pagina dell'evento con «L'evento è
//     chiuso: non accetta altre righe.»; evento che non c'è (o un id che non è un intero positivo): l'indice con «Evento
//     d'emergenza non trovato.»; un errore della scrittura: la pagina con «Riga non registrata.» e il modulo pieno.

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

	rottaApriEmergenza       = rottaEmergenza + "/apri"
	patternApriEmergenza     = "POST " + rottaApriEmergenza
	patternChiudiEmergenza   = "POST /emergenza/{id}/chiudi"
	msgSoloTitolareChiusura  = "Solo il titolare può chiudere l'evento d'emergenza."
	msgEventoEmergenzaAperto = "Evento d'emergenza aperto."
	msgEventoEmergenzaChiuso = "Evento d'emergenza chiuso."
	msgEmergenzaGiaAperta    = "Esiste già un evento aperto. Chiudilo prima di aprirne un altro."
	msgEmergenzaGiaChiusa    = "L'evento d'emergenza è già chiuso."

	patternRigheEmergenza = "POST /emergenza/{id}/righe"
	// Le rotte delle altre due modalità (piano T4.14, slice 183): la pagina mostra «📷 QR rip.» e «🔎 Ricerca» solo
	// quando ci sono, e la 183 le registra con questi pattern.
	patternQREmergenza     = "POST /emergenza/{id}/qr"
	patternScegliEmergenza = "POST /emergenza/{id}/scegli"
	msgEventoNonAperto     = "L'evento è chiuso: non accetta altre righe."
	msgRigaNonRegistrata   = "Riga non registrata."
	// pannelloLibera è il testo del pannello «✏ Libera».
	pannelloLibera = "Vendita generica, non legata a una riparazione."

	// confermaAperturaEmergenza è il data-confirm di «🚨 Apri evento» dello standalone.
	confermaAperturaEmergenza = "Aprire un nuovo evento d'emergenza? Usalo solo se il registratore telematico non è davvero disponibile."
	// confermaChiusuraEmergenza è la conferma di «🔒 Chiudi evento» della D-177 (lo standalone: la checklist che chiede il
	// pacchetto prima della chiusura).
	confermaChiusuraEmergenza = "Chiudere l'evento d'emergenza? Dopo la chiusura non potrai aggiungere altre righe. Poi scarica il pacchetto completo (PDF+CSV) dallo storico, firmalo e trasmetti i corrispettivi sul portale AdE."
)

// Emergenza è quello che le pagine e il banner leggono del registro (internal/emergenza).
type Emergenza interface {
	EventoCorrente(ctx context.Context) (*emergenza.EventoSalvato, error)
	Storico(ctx context.Context) ([]emergenza.EventoSalvato, error)
	Evento(ctx context.Context, id int64) (emergenza.EventoSalvato, []emergenza.RigaSalvata, error)
	Apri(ctx context.Context, e emergenza.Evento, c audit.Contesto, avvisaTitolare bool) (emergenza.Aperto, error)
	Chiudi(ctx context.Context, id int64, c audit.Contesto) error
	Registra(ctx context.Context, evento int64, riga emergenza.Riga, c audit.Contesto) (emergenza.RigaScritta, error)
	// Dalla 183 (emergenza_busta.go): la scansione, l'elenco della ricerca e la riga legata a una busta.
	Scansiona(ctx context.Context, evento int64, codice string, c audit.Contesto) (emergenza.Precompilata, error)
	Disponibili(ctx context.Context) ([]emergenza.Precompilata, error)
	RegistraBusta(ctx context.Context, evento int64, riga emergenza.Riga, busta int64, c audit.Contesto) (emergenza.RigaScritta, error)
	// Dalla 186 (emergenza_documenti.go): la riga della ricevuta, cercata con il suo evento.
	Ricevuta(ctx context.Context, evento, riga int64) (emergenza.RicevutaLetta, error)
	// Dalla 187 (emergenza_documenti.go): evento, righe e profilo del riepilogo in una lettura.
	Riepilogo(ctx context.Context, id int64) (emergenza.RiepilogoLetto, error)
}

// registraEmergenza registra le due pagine, per tutto il personale, l'apertura (tutto il personale) e la chiusura (solo
// il titolare, dentro la pagina comune).
func (f *facciaWeb) registraEmergenza(mux *http.ServeMux) {
	f.rottaConGuscio(mux, patternIndiceEmergenza, personale, f.indiceEmergenza)
	f.rottaConGuscio(mux, patternEventoEmergenza, personale, f.eventoEmergenza)
	f.rottaConGuscio(mux, patternApriEmergenza, personale, f.apriEmergenza) // ridisegna l'indice dopo un errore dei campi
	f.azioneDelTitolare(mux, patternChiudiEmergenza, msgSoloTitolareChiusura, func(*http.Request) string { return rottaEmergenza },
		f.chiudiEmergenza)
	f.rottaConGuscio(mux, patternRigheEmergenza, personale, f.righeEmergenza) // ridisegna l'evento dopo un errore dei campi
	f.rottaConGuscio(mux, patternQREmergenza, personale, f.qrEmergenza)       // ridisegna l'evento con il modulo precompilato
	f.rottaConGuscio(mux, patternScegliEmergenza, personale, f.scegliEmergenza)
	f.registraDocumentiEmergenza(mux) // emergenza_documenti.go, senza guscio
}

// bannerEmergenzaVista è il banner del guscio: l'evento aperto a cui porta «Apri registro →».
type bannerEmergenzaVista struct {
	ID int64
}

// senzaBannerEmergenza sono le pagine interne senza il banner del registro (e senza la sua lettura): la firma, che il
// titolare passa al cliente sul tablet (D-183, Stefano 09/12/2026, fatta nella 189; lo standalone lo mostra).
var senzaBannerEmergenza = map[string]bool{"firma": true}

// emergenzaIlleggibileTollerata sono le pagine interne che un registro illeggibile non manda in errore: le due pagine
// del backup, che esistono solo nel Go e servono a rimettere a posto i dati (voce 41 di domande-aperte, coordinatore
// 09/12/2026, fatta nella 189). Lì, se la lettura fallisce, niente banner; se riesce, il banner c'è come altrove.
var emergenzaIlleggibileTollerata = map[string]bool{"backup": true, "ripristino": true}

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

// moduloAperturaEmergenza è il modulo «Apri nuovo evento»: i valori (il motivo della D-178 la prima volta, quelli mandati
// dopo un errore) e gli errori sotto i campi.
type moduloAperturaEmergenza struct {
	Motivo, Matricola             string
	ErroriMotivo, ErroriMatricola []string
	ConfermaApertura              string
}

// datiEmergenza è l'indice.
type datiEmergenza struct {
	Aperto *eventoEmergenzaVista
	// Chiudi: «🔒 Chiudi evento» nel riquadro dell'evento aperto, solo per il titolare, con la conferma della D-177.
	Chiudi           bool
	ConfermaChiusura string
	// Modulo: «Apri nuovo evento», solo senza un evento aperto.
	Modulo   *moduloAperturaEmergenza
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
	f.mostraIndiceEmergenza(w, r, nil)
}

// mostraIndiceEmergenza disegna l'indice; modulo è il modulo di apertura rifiutato (nil: quello nuovo, con il motivo
// della D-178).
func (f *facciaWeb) mostraIndiceEmergenza(w http.ResponseWriter, r *http.Request, modulo *moduloAperturaEmergenza) {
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
		if u := statoDi(r).utente; u != nil && u.Ruolo == accounts.Titolare {
			d.Chiudi, d.ConfermaChiusura = true, confermaChiusuraEmergenza
		}
	} else {
		if modulo == nil {
			modulo = &moduloAperturaEmergenza{Motivo: emergenza.MotivoPredefinito}
		}
		modulo.ConfermaApertura = confermaAperturaEmergenza
		d.Modulo = modulo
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

// modoRigaVista è un pulsante di modalità di «➕ Aggiungi riga» (un link ?modo=, D-179).
type modoRigaVista struct {
	Modo, Etichetta, Indirizzo string
	Attivo                     bool
}

// opzioneVista è un'opzione di una tendina; Scelta se è il valore mandato.
type opzioneVista struct {
	Valore, Etichetta string
	Scelta            bool
}

// moduloRigaEmergenza è il modulo «➕ Aggiungi riga»: i valori come sono stati mandati ("" la prima volta) e gli errori
// sotto i campi. Dalla 183: Modo è la modalità del campo nascosto (solo fuori da «✏ Libera»), Legame e Busta il legame
// firmato e il numero di «🏷️ Busta» di una busta legata ("" senza).
type moduloRigaEmergenza struct {
	Descrizione, Importo, Cliente                                                    string
	Aliquote, Pagamenti                                                              []opzioneVista
	ErroriDescrizione, ErroriImporto, ErroriAliquota, ErroriPagamento, ErroriCliente []string
	Modo, Legame, Busta                                                              string
}

// pannelloQRVista è il pannello «📷 QR rip.»: il modulo della scansione, l'aliquota e il pagamento scelti (i campi
// nascosti che la scansione tiene) e il rifiuto dell'ultima scansione.
type pannelloQRVista struct {
	Testo, Azione, Errore string
	Aliquota, Pagamento   string
}

// pannelloCercaVista è il pannello «🔎 Ricerca»: la tendina delle buste disponibili e il pulsante «Scegli» (D-179).
type pannelloCercaVista struct {
	Testo, Azione       string
	Voci                []opzioneVista
	Aliquota, Pagamento string
}

// aggiungiRigaVista è la sezione «➕ Aggiungi riga» di un evento aperto.
type aggiungiRigaVista struct {
	Azione   string
	Modi     []modoRigaVista
	Pannello string // il pannello di «✏ Libera», "" nelle altre modalità
	QR       *pannelloQRVista
	Cerca    *pannelloCercaVista
	Modulo   moduloRigaEmergenza
}

// sezioneRiga è lo stato della sezione «➕ Aggiungi riga» da disegnare: la modalità, il modulo (nil: vuoto), il rifiuto
// della scansione e la busta legata.
type sezioneRiga struct {
	modo     string
	modulo   *moduloRigaEmergenza
	erroreQR string
	legata   *bustaLegata
}

// scelta è il valore scelto di una tendina del modulo, "" se nessuno.
func scelta(oo []opzioneVista) string {
	for _, o := range oo {
		if o.Scelta {
			return o.Valore
		}
	}
	return ""
}

// datiEventoEmergenza è il dettaglio.
type datiEventoEmergenza struct {
	Evento    eventoEmergenzaVista
	Righe     []rigaEmergenzaVista
	Totale    string
	Documenti *documentiEmergenzaVista // nil senza nessuna rotta dei documenti
	Aggiungi  *aggiungiRigaVista       // nil a evento chiuso
}

func (datiEventoEmergenza) titoloPagina() string { return "Registro d'Emergenza" }

// eventoEmergenza è GET /emergenza/{id} (show_event/2), nella modalità di ?modo= (D-179; «✏ Libera» se manca o è un'altra).
func (f *facciaWeb) eventoEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("evento d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
		return
	}
	f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modoDi(r.URL.Query().Get("modo"))}, "")
}

// mostraEventoEmergenza disegna la pagina dell'evento id con la sezione della riga s (il modulo mandato e rifiutato o
// precompilato, nil: quello vuoto), errore il messaggio della risposta. Un modulo (o una scansione, una busta legata) su
// un evento ormai chiuso non ha più dove mostrarsi: la pagina dice che l'evento è chiuso.
func (f *facciaWeb) mostraEventoEmergenza(w http.ResponseWriter, r *http.Request, id int64, s sezioneRiga, errore string) {
	e, righe, err := f.emergenza.Evento(r.Context(), id)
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
	switch {
	case e.Fine == nil:
		a, err := f.aggiungiRiga(r, e.ID, s)
		if err != nil {
			f.registro.Error("buste disponibili non lette", "errore", err.Error())
			Errore(w, r)
			return
		}
		d.Aggiungi = a
	case (s.modulo != nil || s.legata != nil || s.erroreQR != "") && errore == "":
		errore = msgEventoNonAperto
	}
	f.mostraCon(w, r, "emergenza_evento", http.StatusOK, errore, d)
}

// aggiungiRiga è la sezione «➕ Aggiungi riga» di s: le modalità, il pannello della modalità (la ricerca rilegge le buste
// disponibili, come mode "cerca") e il modulo con la busta legata.
func (f *facciaWeb) aggiungiRiga(r *http.Request, id int64, s sezioneRiga) (*aggiungiRigaVista, error) {
	modo := modoDi(s.modo)
	modulo := s.modulo
	if modulo == nil {
		modulo = moduloRigaDa(emergenza.ModuloRiga{}, nil)
	}
	if modo != modoLibera {
		modulo.Modo = modo
	}
	if l := s.legata; l != nil {
		modulo.Legame, modulo.Busta = l.legame, l.numero
	}
	a := &aggiungiRigaVista{Azione: indirizzoEvento(id, "/righe"), Modi: f.modiRiga(id, modo), Modulo: *modulo}
	aliquota, pagamento := scelta(modulo.Aliquote), scelta(modulo.Pagamenti)
	switch modo {
	case modoQR:
		a.QR = &pannelloQRVista{Testo: pannelloQREmergenza, Azione: indirizzoEvento(id, "/qr"), Errore: s.erroreQR, Aliquota: aliquota,
			Pagamento: pagamento}
	case modoCerca:
		dd, err := f.emergenza.Disponibili(r.Context())
		if err != nil {
			return nil, err
		}
		c := &pannelloCercaVista{Testo: pannelloCercaEmergenza, Azione: indirizzoEvento(id, "/scegli"), Aliquota: aliquota, Pagamento: pagamento}
		for _, p := range dd {
			c.Voci = append(c.Voci, opzioneVista{Valore: strconv.FormatInt(p.Busta, 10), Etichetta: p.Voce(),
				Scelta: s.legata != nil && s.legata.busta == p.Busta})
		}
		a.Cerca = c
	default:
		a.Pannello = pannelloLibera
	}
	return a, nil
}

// modiRiga sono i pulsanti delle modalità, nell'ordine dello standalone, ognuno solo con la sua rotta; «✏ Libera» c'è
// sempre; attivo è quella attiva (dalla 183 ci sono tutte e tre).
func (f *facciaWeb) modiRiga(id int64, attivo string) []modoRigaVista {
	var mm []modoRigaVista
	for _, m := range []struct{ modo, etichetta, pattern string }{
		{"qr", "📷 QR rip.", patternQREmergenza}, {"cerca", "🔎 Ricerca", patternScegliEmergenza}, {"libera", "✏ Libera", ""},
	} {
		if m.pattern == "" || f.haRotta(m.pattern) {
			mm = append(mm, modoRigaVista{Modo: m.modo, Etichetta: m.etichetta, Indirizzo: indirizzoEvento(id, "?modo="+m.modo),
				Attivo: m.modo == attivo})
		}
	}
	return mm
}

// moduloRigaDa è il modulo da ridisegnare con i valori mandati (nil: il campo non c'era) e gli errori dei campi; le
// tendine scelgono l'opzione con il valore mandato esatto, come options_for_select (nessuna, se non c'è). Lo zero
// (D-181, slice 183): l'errore che lo standalone mette sul campo dei centesimi, che il modulo non disegna, va sotto
// l'importo.
func moduloRigaDa(m emergenza.ModuloRiga, errori map[string]string) *moduloRigaEmergenza {
	val := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	err := func(c string) []string {
		if x, ok := errori[c]; ok {
			return []string{x}
		}
		return nil
	}
	v := &moduloRigaEmergenza{Descrizione: val(m.Descrizione), Importo: val(m.Importo), Cliente: val(m.Cliente),
		ErroriDescrizione: err(emergenza.CampoDescrizione), ErroriImporto: append(err(emergenza.CampoImporto), err(emergenza.CampoCentesimi)...),
		ErroriAliquota: err(emergenza.CampoAliquota), ErroriPagamento: err(emergenza.CampoPagamento),
		ErroriCliente: err(emergenza.CampoCliente)}
	aliquota, pagamento := val(m.Aliquota), val(m.Pagamento)
	for _, a := range emergenza.Aliquote() {
		x := strconv.Itoa(a.Percento)
		v.Aliquote = append(v.Aliquote, opzioneVista{Valore: x, Etichetta: a.Etichetta, Scelta: m.Aliquota != nil && x == aliquota})
	}
	for _, p := range emergenza.Pagamenti() {
		v.Pagamenti = append(v.Pagamenti, opzioneVista{Valore: p.Valore, Etichetta: p.Etichetta, Scelta: m.Pagamento != nil && p.Valore == pagamento})
	}
	return v
}

// campiRigaEmergenza legge entry[…] (l'ultimo valore, come Plug; nil se non c'è). Il secondo valore dice se il modulo è
// la mappa entry: senza, l'evento save dello standalone non fa niente. Nessun altro campo si legge.
func campiRigaEmergenza(r *http.Request) (emergenza.ModuloRiga, bool) {
	ultimo := func(c string) *string {
		if vs := r.PostForm["entry["+c+"]"]; len(vs) > 0 {
			return &vs[len(vs)-1]
		}
		return nil
	}
	mappa := false
	for k := range r.PostForm {
		if strings.HasPrefix(k, "entry[") {
			mappa = true
			break
		}
	}
	return emergenza.ModuloRiga{Descrizione: ultimo(emergenza.CampoDescrizione), Importo: ultimo(emergenza.CampoImporto),
		Aliquota: ultimo(emergenza.CampoAliquota), Pagamento: ultimo(emergenza.CampoPagamento), Cliente: ultimo(emergenza.CampoCliente)}, mappa
}

// righeEmergenza è POST /emergenza/{id}/righe (l'evento save): il modulo letto, la riga scritta, l'esito.
func (f *facciaWeb) righeEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("riga d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
		return
	}
	// Il modulo l'ha già letto il CSRF (csrf.Modulo): qui solo r.PostForm.
	m, mappa := campiRigaEmergenza(r)
	if !mappa {
		f.vaiA(w, r, indirizzoEvento(id, ""))
		return
	}
	// Dalla 183: la modalità da ridisegnare e la busta del legame firmato, se c'è ed è buono (emergenza_busta.go).
	modo := modoDi(ultimoValore(r, "modo"))
	tok, conLegame := legameMandato(r)
	var legata *bustaLegata
	if conLegame {
		b, numero, ok := f.legame.leggi(tok, id, idUtente(r), f.orologio.Adesso())
		if !ok {
			// Manomesso, di un altro evento o utente, scaduto: prima dei campi (revisione della 183), niente scritto e il
			// modulo svuotato come per la scelta forgiata, con l'aliquota e il pagamento tenuti.
			f.registro.Warn("legame della busta d'emergenza non valido")
			f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modo, modulo: moduloRigaDa(scelteTenute(r), nil)}, msgRigaNonRegistrata)
			return
		}
		legata = &bustaLegata{busta: b, numero: numero, legame: tok}
	}
	riga, rifiuto := emergenza.LeggiRiga(m)
	if rifiuto != nil {
		f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modo, modulo: moduloRigaDa(m, rifiuto.Errori), legata: legata}, "")
		return
	}
	var s emergenza.RigaScritta
	var err error
	if legata != nil {
		s, err = f.emergenza.RegistraBusta(r.Context(), id, riga, legata.busta, contestoDi(r))
	} else {
		s, err = f.emergenza.Registra(r.Context(), id, riga, contestoDi(r))
	}
	switch {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = "Riga #"+strconv.FormatInt(s.Numero, 10)+" registrata.", true
		f.vaiA(w, r, indirizzoEvento(id, ""))
	case errors.Is(err, emergenza.ErrNonAperto):
		f.vaiAConErrore(w, r, indirizzoEvento(id, ""), msgEventoNonAperto)
	case errors.Is(err, emergenza.ErrEventoNonTrovato):
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
	case errors.Is(err, emergenza.ErrGiaInRegistro):
		f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modo, modulo: moduloRigaDa(m, nil), legata: legata}, msgGiaInRegistro)
	case errors.Is(err, emergenza.ErrRigaNonRegistrata):
		f.registro.Warn("riga d'emergenza non registrata", "errore", err.Error())
		f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modo, modulo: moduloRigaDa(m, nil), legata: legata}, msgRigaNonRegistrata)
	default:
		f.registro.Error("riga d'emergenza non scritta", "errore", err.Error())
		Errore(w, r)
	}
}

// campiAperturaEmergenza legge event[reason] ed event[recorder_serial] (l'ultimo valore, come Plug; nil se non c'è). Il
// secondo valore dice se il modulo è la mappa event (almeno un campo event[…]): senza, l'evento open dello standalone non
// fa niente (handle_event("open", _params, socket)).
func campiAperturaEmergenza(r *http.Request) (motivo, matricola *string, mappa bool) {
	ultimo := func(k string) *string {
		if vs := r.PostForm[k]; len(vs) > 0 {
			return &vs[len(vs)-1]
		}
		return nil
	}
	for k := range r.PostForm {
		if strings.HasPrefix(k, "event[") {
			mappa = true
			break
		}
	}
	return ultimo("event[" + emergenza.CampoMotivo + "]"), ultimo("event[" + emergenza.CampoMatricola + "]"), mappa
}

// apriEmergenza è POST /emergenza/apri (l'evento open): il modulo letto, l'evento scritto (l'indice unico decide il
// doppione), la pagina dell'evento. Il titolare non avvisa nessuno; il dipendente avvisa il titolare (notify_owner).
func (f *facciaWeb) apriEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("apertura dell'evento d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	// Il modulo l'ha già letto il CSRF (csrf.Modulo): qui solo r.PostForm.
	motivo, matricola, mappa := campiAperturaEmergenza(r)
	if !mappa {
		f.vaiA(w, r, rottaEmergenza)
		return
	}
	e, rifiuto := emergenza.LeggiEvento(motivo, matricola)
	if rifiuto != nil {
		m := &moduloAperturaEmergenza{}
		if motivo != nil {
			m.Motivo = *motivo
		}
		if matricola != nil {
			m.Matricola = *matricola
		}
		if x, ok := rifiuto.Errori[emergenza.CampoMotivo]; ok {
			m.ErroriMotivo = []string{x}
		}
		if x, ok := rifiuto.Errori[emergenza.CampoMatricola]; ok {
			m.ErroriMatricola = []string{x}
		}
		f.mostraIndiceEmergenza(w, r, m)
		return
	}
	st := statoDi(r)
	titolare := st.utente != nil && st.utente.Ruolo == accounts.Titolare
	a, err := f.emergenza.Apri(r.Context(), e, contestoDi(r), !titolare)
	switch {
	case errors.Is(err, emergenza.ErrGiaAperto):
		f.vaiAConErrore(w, r, rottaEmergenza, msgEmergenzaGiaAperta)
		return
	case err != nil:
		f.registro.Error("evento d'emergenza non aperto", "errore", err.Error())
		Errore(w, r)
		return
	}
	if a.Avviso != nil && !errors.Is(a.Avviso, uscita.ErrNonConfigurato) {
		// L'evento è aperto: l'avviso perso costa solo il messaggio. Nel registro solo il genere.
		f.registro.Warn("avviso dell'evento d'emergenza al titolare non accodato", "tipo", fmt.Sprintf("%T", a.Avviso))
	}
	st.dati.Info, st.cambiata = msgEventoEmergenzaAperto, true
	f.vaiA(w, r, indirizzoEvento(a.ID, ""))
}

// chiudiEmergenza è POST /emergenza/{id}/chiudi (l'evento close del titolare): sempre di nuovo all'indice, con l'esito.
func (f *facciaWeb) chiudiEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("chiusura dell'evento d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
		return
	}
	switch err := f.emergenza.Chiudi(r.Context(), id, contestoDi(r)); {
	case err == nil:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgEventoEmergenzaChiuso, true
		f.vaiA(w, r, rottaEmergenza)
	case errors.Is(err, emergenza.ErrGiaChiuso):
		f.vaiAConErrore(w, r, rottaEmergenza, msgEmergenzaGiaChiusa)
	case errors.Is(err, emergenza.ErrEventoNonTrovato):
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
	default:
		f.registro.Error("evento d'emergenza non chiuso", "errore", err.Error())
		Errore(w, r)
	}
}
