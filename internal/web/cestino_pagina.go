package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// La pagina «🗑 Cestino» e il ripristino (slice 137, RIP-S-51, RIP-S-52), come TrashLive dello standalone a go-baseline,
// senza LiveView:
//   - GET /cestino (titolare e dipendente): il titolo, la frase con la finestra («… resta recuperabile per X giorni.
//     Passata la finestra non sparisce da solo: …»), «Il cestino è vuoto.» senza voci, altrimenti una riga per voce dal
//     più recente: il tipo («Busta»), il numero visibile (D-64), «descrizione · stato · cestinato il gg/mm/aaaa hh:mm»
//     (ora del negozio), i giorni rimasti con «giorni», «Finestra scaduta» a zero giorni e «↩ Ripristina» con la
//     conferma «Riportare questo elemento fra quelli attivi?». Nessun link alla scheda (la busta nel cestino non si
//     apre), mai il token del link del cliente. La voce del menu ☰ compare da sola con la rotta (vociMenu);
//   - lo stato con l'etichetta delle altre pagine («In lavorazione», etichettaStato; D-125, Stefano 28/11/2026: lo
//     standalone stampa lo stato com'è salvato);
//   - POST /cestino/<famiglia>/{id}/ripristina, con il CSRF di ogni modulo: riuscita «Ripristinato.» sulla pagina;
//     niente da ripristinare (id malformato, che non c'è, fuori dal cestino) o un guasto: la pagina con il messaggio
//     della famiglia, «Busta non ripristinata.» o «Vendita non ripristinata.», nel riquadro degli errori (D-136, che
//     aggiorna la D-126; lo standalone ignora l'evento); il guasto con una riga fissa nel registro, senza numeri.
//
// Le famiglie (domanda K): una rotta di ripristino per famiglia (buste.FamiglieCestino), con il permesso di
// buste.FamigliaCestino.SoloTitolare, che decide anche se il pulsante si disegna; il tipo della voce e il messaggio del
// ripristino non riuscito vengono da tipiCestino. Le vendite (slice 158, VEN-18): «Vendita», solo del titolare, con il
// numero del documento davanti alla descrizione dell'articolo e lo stato in italiano (D-137, come la D-125 per le buste);
// «Elimina definitivamente» come per le buste dalla slice 159, con la frase in più della D-138 nella domanda. Il ripristino di una
// vendita è solo del titolare: il dipendente che lo forgia (con il suo token) va a / con «Operazione riservata al
// titolare.», come le altre rotte soloTitolare (**D-155**; lo standalone ignora l'evento in silenzio).
//
// L'eliminazione definitiva (slice 140, RIP-S-53 «pagina», D-129), come l'evento purge di TrashLive:
//   - «Elimina definitivamente» solo per il titolare e solo a finestra scaduta (zero giorni rimasti, come
//     days_left == 0 and Accounts.owner?), con la conferma «Eliminare definitivamente questo elemento? Un backup
//     verificato è obbligatorio e l'operazione non può essere annullata.»; per una vendita (slice 159, D-138) con in fondo
//     «Il QR del pacco non funzionerà mai più.» (lo standalone ha la stessa domanda per tutti);
//   - POST /cestino/<famiglia>/{id}/elimina, solo titolare per ogni famiglia (il dipendente, anche con un modulo vero
//     e il suo token, va a / con «Operazione riservata al titolare.», come le altre rotte soloTitolare), con il CSRF e
//     confirm=1 (phx-value-confirm): chiama buste.EliminaDalCestino, che ricontrolla tutto (anche la finestra: un
//     modulo falso del titolare prima della scadenza è «La finestra non è ancora scaduta.»);
//   - riuscita: «Eliminato definitivamente.» sulla pagina, la riga sparita; i rifiuti con il loro messaggio
//     (buste.MessaggioEliminazione: i quattro dello standalone e i due della D-129) nel blocco degli errori; quelli
//     senza messaggio (manca la conferma, id malformato, la busta non più nel cestino o cambiata) solo la pagina, come
//     lo standalone che ignora l'evento; un guasto il messaggio rosso msgEliminazioneGuasta (slice 159, D-158) e
//     una riga fissa nel registro, senza numeri.

const (
	rottaCestino      = "/cestino"
	msgRipristinato   = "Ripristinato."
	domandaRipristino = "Riportare questo elemento fra quelli attivi?"
	// L'evento purge di TrashLive.
	msgEliminato        = "Eliminato definitivamente."
	domandaEliminazione = "Eliminare definitivamente questo elemento? Un backup verificato è obbligatorio e l'operazione non può essere annullata."
	// D-138 (Stefano, 03/12/2026, risposta D del piano T4.12): la frase in più per l'eliminazione di una vendita.
	fraseQRMaiPiu = "Il QR del pacco non funzionerà mai più."
	// Slice 159 (revisione B1, stile D-129): un guasto dell'eliminazione (per esempio una catena di revisioni rovinata
	// o buste.ErrPermessoRimasto) non lascia più la pagina muta. D-158 (Stefano, 05/12/2026): testo approvato, per vendite e
	// buste; si cambia solo qui.
	msgEliminazioneGuasta = "Eliminazione non riuscita: avvisa chi ti segue il programma."
)

// tipoCestino è quello che la pagina dice di una famiglia: il cartellino (family_label/1), il messaggio del ripristino
// non riuscito (D-126, poi D-136: uno per tipo, nel riquadro degli errori) e la domanda dell'eliminazione definitiva
// (D-138 per le vendite).
type tipoCestino struct {
	Cartellino, NonRipristinata, DomandaEliminazione string
}

// tipiCestino sono i tipi delle famiglie.
var tipiCestino = map[buste.FamigliaCestino]tipoCestino{
	buste.FamigliaBuste: {Cartellino: "Busta", NonRipristinata: "Busta non ripristinata.", DomandaEliminazione: domandaEliminazione},
	buste.FamigliaVendite: {Cartellino: "Vendita", NonRipristinata: "Vendita non ripristinata.",
		DomandaEliminazione: domandaEliminazione + " " + fraseQRMaiPiu},
}

// azioneRipristino è l'indirizzo del ripristino di una voce.
func azioneRipristino(f buste.FamigliaCestino, id string) string {
	return rottaCestino + "/" + string(f) + "/" + id + "/ripristina"
}

// azioneEliminazione è l'indirizzo dell'eliminazione definitiva di una voce.
func azioneEliminazione(f buste.FamigliaCestino, id string) string {
	return rottaCestino + "/" + string(f) + "/" + id + "/elimina"
}

type voceCestinoVista struct {
	Famiglia, ID, Tipo, Etichetta, Dettaglio, Stato, Il string
	Giorni                                              int64
	Scaduta                                             bool
	Ripristina                                          string // l'azione del modulo; "" senza pulsante
	Elimina                                             string // l'azione dell'eliminazione definitiva; "" senza pulsante
	DomandaEliminazione                                 string // la domanda del pulsante dell'eliminazione (della famiglia)
}

type datiCestino struct {
	Giorni            int64
	Voci              []voceCestinoVista
	DomandaRipristino string
}

// registraCestino mette la pagina e una rotta di ripristino per famiglia.
func (f *facciaWeb) registraCestino(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaCestino, personale, f.paginaCestino)
	for _, fam := range buste.FamiglieCestino() {
		chi := personale
		if fam.SoloTitolare() {
			chi = soloTitolare // le vendite: D-155
		}
		f.rotta(mux, "POST "+azioneRipristino(fam, "{id}"), chi, f.ripristinaDalCestino(fam))
		// L'eliminazione definitiva è del titolare per ogni famiglia (Accounts.owner? nell'evento purge), e solo per quelle
		// che ce l'hanno (buste e, dalla slice 159, vendite).
		if fam.Eliminabile() {
			f.rotta(mux, "POST "+azioneEliminazione(fam, "{id}"), soloTitolare, f.eliminaDalCestino(fam))
		}
	}
}

// paginaCestino è GET /cestino (mount/3 e render/1 di TrashLive).
func (f *facciaWeb) paginaCestino(w http.ResponseWriter, r *http.Request) {
	c, err := f.buste.Cestino(r.Context())
	if err != nil {
		f.letturaNonRiuscita(r, "cestino non letto", "tipo", err)
		Errore(w, r)
		return
	}
	titolare := titolareDi(r)
	d := datiCestino{Giorni: c.Giorni, DomandaRipristino: domandaRipristino}
	for _, v := range c.Voci {
		id := strconv.FormatInt(v.ID, 10)
		x := voceCestinoVista{Famiglia: string(v.Famiglia), ID: id, Tipo: tipiCestino[v.Famiglia].Cartellino, Etichetta: v.Etichetta,
			Dettaglio: v.Dettaglio, Stato: etichettaStato(v.Stato), Il: clock.Timbro(v.CancellataIl), Giorni: v.GiorniRimasti,
			Scaduta: v.GiorniRimasti == 0}
		if v.Famiglia == buste.FamigliaVendite {
			// D-137: il numero del documento davanti alla descrizione, lo stato con la parola del registro delle vendite.
			x.Etichetta, x.Stato = etichettaVenditaCestino(v), vendite.EtichettaStato(v.Stato)
		}
		if !v.Famiglia.SoloTitolare() || titolare {
			x.Ripristina = azioneRipristino(v.Famiglia, id)
		}
		// days_left == 0 and Accounts.owner?: lo stesso zero che disegna «Finestra scaduta»; solo dove l'eliminazione c'è.
		if x.Scaduta && titolare && v.Famiglia.Eliminabile() {
			x.Elimina, x.DomandaEliminazione = azioneEliminazione(v.Famiglia, id), tipiCestino[v.Famiglia].DomandaEliminazione
		}
		d.Voci = append(d.Voci, x)
	}
	f.mostraCon(w, r, "cestino", http.StatusOK, "", d)
}

// etichettaVenditaCestino è l'etichetta di una vendita nel cestino (D-137): «V-AAAA-NNNN · descrizione», o la sola
// descrizione senza numero (una vendita non in bozza ha sempre il numero; un dato importato strano no).
func etichettaVenditaCestino(v buste.VoceCestino) string {
	if c := vendite.CodiceDocumento(v.AnnoDocumento, v.NumeroDocumento); c != "" {
		return c + " · " + v.Etichetta
	}
	return v.Etichetta
}

// ripristinaDalCestino è POST /cestino/<famiglia>/{id}/ripristina (l'evento restore). Ogni rifiuto (id malformato,
// riga che non c'è o non più nel cestino, guasto) torna alla pagina con il messaggio della famiglia nel riquadro degli
// errori (D-136: lo standalone lo ignora in silenzio).
func (f *facciaWeb) ripristinaDalCestino(fam buste.FamigliaCestino) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st := statoDi(r)
		id, ok := idPositivo(r.PathValue("id"))
		err := buste.ErrNonNelCestino
		if ok {
			err = f.buste.RipristinaDalCestino(r.Context(), fam, id, contestoDi(r))
		}
		switch {
		case err == nil:
			st.dati.Info = msgRipristinato
		case errors.Is(err, buste.ErrNonNelCestino):
			st.dati.Errore = tipiCestino[fam].NonRipristinata
		default:
			f.registro.Error("elemento non ripristinato dal cestino")
			st.dati.Errore = tipiCestino[fam].NonRipristinata
		}
		st.cambiata = true
		f.vaiA(w, r, rottaCestino)
	}
}

// eliminaDalCestino è POST /cestino/<famiglia>/{id}/elimina (l'evento purge, solo titolare: la rotta). Torna sempre
// alla pagina: con «Eliminato definitivamente.», con il messaggio del rifiuto, o senza niente per i rifiuti che lo
// standalone ignora.
func (f *facciaWeb) eliminaDalCestino(fam buste.FamigliaCestino) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		st := statoDi(r)
		id, ok := idPositivo(r.PathValue("id"))
		err := buste.ErrNienteDaEliminare
		var e buste.Eliminazione
		if ok {
			// phx-value-confirm="1": un solo valore, proprio «1» (il modulo è già letto dal CSRF).
			conferma := r.PostForm["confirm"]
			e, err = f.buste.EliminaDalCestino(r.Context(), fam, id, contestoDi(r), len(conferma) == 1 && conferma[0] == "1")
		}
		switch msg := buste.MessaggioEliminazione(err); {
		case err == nil:
			st.dati.Info = msgEliminato
			if e.Svuotamento != nil {
				// L'eliminazione è fatta; la coda dei media la finisce il giro della pulizia.
				f.registro.Warn("coda dei media non svuotata dopo un'eliminazione definitiva")
			}
		case msg != "":
			st.dati.Errore = msg
		case errors.Is(err, buste.ErrNienteDaEliminare), errors.Is(err, buste.ErrCambiataNelFrattempo),
			errors.Is(err, buste.ErrConfermaEliminazione):
			// Come lo standalone: l'evento si ignora, la pagina si ridisegna senza messaggi.
		default:
			st.dati.Errore = msgEliminazioneGuasta
			f.registro.Error("elemento non eliminato dal cestino")
		}
		st.cambiata = true
		f.vaiA(w, r, rottaCestino)
	}
}
