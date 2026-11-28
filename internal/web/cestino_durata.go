package web

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"github.com/L0cutus/gestrip/internal/buste"
)

// Impostazioni › «Cestino» (slice 138, RIP-S-54, ADM-14), come TrashConfigLive dello standalone a go-baseline, senza
// LiveView, solo per il titolare (live_session :owner):
//   - GET /settings/cestino: la scheda «Cestino», il titolo e la frase dello standalone, il modulo #trash-form con
//     «Giorni di recupero» (number, min 1, max 365, il valore di adesso: la lettura di buste.GiorniCestino) e «Salva»,
//     il rimando «Il cestino è in 🗑 Cestino.»;
//   - POST /settings/cestino è l'evento save (trash[retention_days]): accettato, ritorno alla pagina (302) con
//     «Impostazioni salvate.» (anche senza cambi: l'audit c'è lo stesso); rifiutato, la pagina ridisegnata (200) con
//     il valore mandato e l'errore sotto il campo, niente scritto; un modulo senza la mappa trash (o con «trash» testo o
//     lista) è il catch-all di handle_event: niente salvato, niente detto, di nuovo la pagina.
// Solo del Go: un guasto del database ridisegna la pagina con «Impostazioni non salvate: riprova.» (il testo dei
// promemoria, 098; D-127); lo standalone, con un guasto vero, lancia un'eccezione senza messaggio.

const (
	rottaCestinoDurata       = "/settings/cestino"
	msgCestinoDurataSalvate  = "Impostazioni salvate."
	msgCestinoDurataNonSalva = "Impostazioni non salvate: riprova."
)

type datiCestinoDurata struct {
	Valore, Minimo, Massimo string
	Errori                  []string
}

// mostraCestinoDurata disegna la pagina; con valore il modulo rifiutato (il valore mandato e il suo errore).
func (f *facciaWeb) mostraCestinoDurata(w http.ResponseWriter, r *http.Request, codice int, errore string, valore *string, errori []string) {
	d := datiCestinoDurata{Minimo: strconv.Itoa(buste.GiorniCestinoMin), Massimo: strconv.Itoa(buste.GiorniCestinoMax), Errori: errori}
	if valore != nil {
		d.Valore = *valore
	} else {
		g, err := f.buste.GiorniCestino(r.Context())
		if err != nil {
			f.registro.Error("durata del cestino non letta", "tipo", fmt.Sprintf("%T", err))
			Errore(w, r)
			return
		}
		d.Valore = strconv.FormatInt(g, 10)
	}
	f.mostraCon(w, r, "cestino_durata", codice, errore, d)
}

func (f *facciaWeb) paginaCestinoDurata(w http.ResponseWriter, r *http.Request) {
	f.mostraCestinoDurata(w, r, http.StatusOK, "", nil, nil)
}

// reCampoCestino è un nome del modulo: trash[<campo>] con, dopo, niente (un testo) o altre parentesi.
var reCampoCestino = regexp.MustCompile(`^trash\[([^\[\]]+)\](.*)$`)

// moduloCestinoDurata legge trash[retention_days] (l'ultimo valore, come Plug). Il secondo valore dice se il modulo è
// la mappa trash (almeno un campo trash[…], e nessun «trash» o «trash[]», che Plug farebbe testo o lista). Deterministico,
// in due passi: prima la forma lista o mappa del campo (trash[retention_days][…]), che vince sempre sul testo, poi il testo.
func moduloCestinoDurata(r *http.Request) (buste.ValoreGiorniCestino, bool) {
	mappa, nonTesto := false, false
	for k := range r.PostForm {
		if k == "trash" || k == "trash[]" {
			return buste.ValoreGiorniCestino{}, false
		}
		sotto := reCampoCestino.FindStringSubmatch(k)
		if sotto == nil {
			continue
		}
		mappa = true
		// cast/3 prende solo retention_days: una lista o una mappa non è un testo.
		nonTesto = nonTesto || (sotto[1] == buste.CampoGiorniCestino && sotto[2] != "")
	}
	switch vs := r.PostForm["trash["+buste.CampoGiorniCestino+"]"]; {
	case nonTesto:
		return buste.ValoreGiorniCestino{Mandato: true}, mappa
	case len(vs) > 0:
		return buste.ValoreGiorniCestino{Mandato: true, Testo: true, Valore: vs[len(vs)-1]}, mappa
	}
	return buste.ValoreGiorniCestino{}, mappa
}

// salvaCestinoDurata è l'evento save.
func (f *facciaWeb) salvaCestinoDurata(w http.ResponseWriter, r *http.Request) {
	v, mappa := moduloCestinoDurata(r)
	if !mappa {
		f.vaiA(w, r, rottaCestinoDurata)
		return
	}
	rifiuto, err := f.buste.SalvaGiorniCestino(r.Context(), v, contestoDi(r))
	switch {
	case err != nil:
		// Un guasto del database: nel registro solo il genere.
		f.registro.Error("durata del cestino non salvata", "tipo", fmt.Sprintf("%T", err))
		f.mostraCestinoDurata(w, r, http.StatusOK, msgCestinoDurataNonSalva, nil, nil)
	case rifiuto != "":
		f.mostraCestinoDurata(w, r, http.StatusOK, "", &v.Valore, []string{rifiuto})
	default:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgCestinoDurataSalvate, true
		f.vaiA(w, r, rottaCestinoDurata)
	}
}

// registraCestinoDurata registra le rotte della pagina (solo il titolare); la scheda «Cestino» compare da sola.
func (f *facciaWeb) registraCestinoDurata(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaCestinoDurata, soloTitolare, f.paginaCestinoDurata)
	f.rottaConGuscio(mux, "POST "+rottaCestinoDurata, soloTitolare, f.salvaCestinoDurata) // ridisegna dopo un rifiuto
}
