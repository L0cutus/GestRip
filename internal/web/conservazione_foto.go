package web

import (
	"fmt"
	"net/http"
	"regexp"
	"strconv"

	"github.com/L0cutus/gestrip/internal/buste"
)

// Impostazioni › «Foto» (slice 141, RIP-S-56, ADM-15), come PhotoRetentionLive dello standalone a go-baseline, senza
// LiveView, solo per il titolare (live_session :owner):
//   - GET /settings/retention-foto: la scheda «Foto», il titolo «Ritenzione foto» e la frase dello standalone, il modulo
//     #photo-retention-form con «Comprimi dopo (mesi)» e «Elimina dopo (mesi)» (number, min 1, max 120, le soglie di
//     adesso: la lettura di buste.ConservazioneFoto) e «Salva»;
//   - POST /settings/retention-foto è l'evento save (photo_retention[…]): accettato, ritorno alla pagina (302) con
//     «Politica salvata.» (anche senza cambi: l'audit c'è lo stesso); rifiutato, la pagina ridisegnata (200) con i
//     valori mandati (un campo non mandato con il valore di adesso) e gli errori sotto i campi, niente scritto; un
//     modulo senza la mappa photo_retention (o con «photo_retention» testo o lista) è la seconda clausola di
//     handle_event: «Richiesta non valida.» (flash d'errore) e di nuovo la pagina, niente scritto.
// Solo del Go: un guasto del database ridisegna la pagina con «Impostazioni non salvate: riprova.» (come la durata del
// cestino, D-127); lo standalone mostra «politica non salvata: …» sotto la cancellazione quando le impostazioni o l'audit
// rifiutano la riga, e con un guasto vero lancia un'eccezione.

const (
	rottaConservazioneFoto       = "/settings/retention-foto"
	msgConservazioneFotoSalvata  = "Politica salvata."
	msgConservazioneFotoNonSalva = "Impostazioni non salvate: riprova."
)

type campoConservazioneFoto struct {
	Valore string
	Errori []string
}

type datiConservazioneFoto struct {
	Comprimi, Elimina campoConservazioneFoto
	Minimo, Massimo   string
}

// mostraConservazioneFoto disegna la pagina; con m il modulo rifiutato (i valori mandati e i loro errori).
func (f *facciaWeb) mostraConservazioneFoto(w http.ResponseWriter, r *http.Request, codice int, errore string, m *buste.ModuloConservazioneFoto, errori buste.ErroriConservazioneFoto) {
	p, err := f.buste.ConservazioneFoto(r.Context())
	if err != nil {
		f.registro.Error("conservazione delle foto non letta", "tipo", fmt.Sprintf("%T", err))
		Errore(w, r)
		return
	}
	d := datiConservazioneFoto{
		Comprimi: campoConservazioneFoto{Valore: strconv.FormatInt(p.ComprimiDopo, 10), Errori: errori.Comprimi},
		Elimina:  campoConservazioneFoto{Valore: strconv.FormatInt(p.EliminaDopo, 10), Errori: errori.Elimina},
		Minimo:   strconv.Itoa(buste.MesiFotoMin), Massimo: strconv.Itoa(buste.MesiFotoMax),
	}
	if m != nil {
		// input_value/2: il parametro mandato se c'è (una lista o una mappa non si disegnano), altrimenti il dato.
		for _, x := range []struct {
			v *buste.ValoreMesiFoto
			c *campoConservazioneFoto
		}{{&m.Comprimi, &d.Comprimi}, {&m.Elimina, &d.Elimina}} {
			if x.v.Mandato {
				x.c.Valore = x.v.Valore
			}
		}
	}
	f.mostraCon(w, r, "conservazione_foto", codice, errore, d)
}

func (f *facciaWeb) paginaConservazioneFoto(w http.ResponseWriter, r *http.Request) {
	f.mostraConservazioneFoto(w, r, http.StatusOK, "", nil, buste.ErroriConservazioneFoto{})
}

// reCampoConservazione è un nome del modulo: photo_retention[<campo>] con, dopo, niente (un testo) o altre parentesi.
var reCampoConservazione = regexp.MustCompile(`^photo_retention\[([^\[\]]+)\](.*)$`)

// moduloConservazioneFoto legge photo_retention[compress_after_months] e photo_retention[delete_after_months] (l'ultimo
// valore, come Plug). Il secondo valore dice se il modulo è la mappa photo_retention (almeno un campo
// photo_retention[…], e nessun «photo_retention» o «photo_retention[]», che Plug farebbe testo o lista). Deterministico,
// come la durata del cestino (138): la forma lista o mappa di un campo vince sempre sul testo.
func moduloConservazioneFoto(r *http.Request) (buste.ModuloConservazioneFoto, bool) {
	mappa := false
	nonTesto := map[string]bool{}
	for k := range r.PostForm {
		if k == "photo_retention" || k == "photo_retention[]" {
			return buste.ModuloConservazioneFoto{}, false
		}
		sotto := reCampoConservazione.FindStringSubmatch(k)
		if sotto == nil {
			continue
		}
		mappa = true
		if sotto[2] != "" {
			nonTesto[sotto[1]] = true
		}
	}
	campo := func(nome string) buste.ValoreMesiFoto {
		if nonTesto[nome] {
			return buste.ValoreMesiFoto{Mandato: true}
		}
		if vs := r.PostForm["photo_retention["+nome+"]"]; len(vs) > 0 {
			return buste.ValoreMesiFoto{Mandato: true, Testo: true, Valore: vs[len(vs)-1]}
		}
		return buste.ValoreMesiFoto{}
	}
	return buste.ModuloConservazioneFoto{Comprimi: campo(buste.CampoMesiComprimiFoto), Elimina: campo(buste.CampoMesiEliminaFoto)}, mappa
}

// salvaConservazioneFoto è l'evento save.
func (f *facciaWeb) salvaConservazioneFoto(w http.ResponseWriter, r *http.Request) {
	m, mappa := moduloConservazioneFoto(r)
	if !mappa {
		f.vaiAConErrore(w, r, rottaConservazioneFoto, msgRichiestaNonValida)
		return
	}
	errori, err := f.buste.SalvaConservazioneFoto(r.Context(), m, contestoDi(r))
	switch {
	case err != nil:
		// Un guasto del database: nel registro solo il genere.
		f.registro.Error("conservazione delle foto non salvata", "tipo", fmt.Sprintf("%T", err))
		f.mostraConservazioneFoto(w, r, http.StatusOK, msgConservazioneFotoNonSalva, nil, buste.ErroriConservazioneFoto{})
	case !errori.Nessuno():
		f.mostraConservazioneFoto(w, r, http.StatusOK, "", &m, errori)
	default:
		st := statoDi(r)
		st.dati.Info, st.cambiata = msgConservazioneFotoSalvata, true
		f.vaiA(w, r, rottaConservazioneFoto)
	}
}

// registraConservazioneFoto registra le rotte della pagina (solo il titolare); la scheda «Foto» compare da sola.
func (f *facciaWeb) registraConservazioneFoto(mux *http.ServeMux) {
	f.rottaConGuscio(mux, "GET "+rottaConservazioneFoto, soloTitolare, f.paginaConservazioneFoto)
	f.rottaConGuscio(mux, "POST "+rottaConservazioneFoto, soloTitolare, f.salvaConservazioneFoto) // ridisegna dopo un rifiuto
}
