package web

// Il caricamento del logo (slice 171, ADM-05): BrandingController.update/2 dello standalone (go-baseline), POST
// /settings/logo, un modulo multipart normale del titolare (dietro :require_owner_user e CSRF), e la sezione «Logo e
// icone» di ShopLive nella pagina del negozio (negozio.go).
//   - Il corpo: il limite di Plug.Parsers, 8 000 000 di byte contati sui contenuti delle parti (token e campi compresi,
//     intestazioni e separatori no); oltre è il 413 «Request Entity Too Large» e niente si scrive. Le intestazioni hanno
//     un margine loro (margineTesteLogo) nel lettore del corpo.
//   - Come i parametri di Phoenix: la query vale come il corpo, e il corpo vince; per ogni nome vale l'ultima parte;
//     un file con il nome vuoto (un campo file senza scelta) si scarta; logo come testo non è un file, e modalita,
//     sfondo o margine come file tornano al predefinito. Il tipo dichiarato dal browser non conta: decide il disegno dai
//     byte.
//   - Senza file «Nessun file selezionato.»; un'immagine che il disegno non dà «Il file deve essere un'immagine JPG, PNG
//     o WebP (fino a 16 megapixel).»; archivio o database guasti «Logo non salvato: riprova.» (con una riga nel
//     registro, mai l'immagine); riuscito «Logo aggiornato. Le icone PWA sono state rigenerate.». Sempre il ritorno a
//     /settings/shop. Il figlio delle immagini che non parte è il 500 (System.cmd con :enoent).

import (
	"errors"
	"io"
	"net/http"
	"unicode/utf8"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/imaging"
)

const (
	rottaLogo = "/settings/logo"
	// limiteLogo è :length di Plug.Parsers per il multipart (8_000_000).
	limiteLogo = 8_000_000
	// margineTesteLogo è quanto il lettore del corpo lascia in più per le intestazioni e i separatori delle parti, che
	// Plug non conta.
	margineTesteLogo = 64 << 10
	campoFileLogo    = "logo"

	msgLogoAggiornato  = "Logo aggiornato. Le icone PWA sono state rigenerate."
	msgLogoNonImmagine = "Il file deve essere un'immagine JPG, PNG o WebP (fino a 16 megapixel)."
	msgLogoNonSalvato  = "Logo non salvato: riprova."
	msgLogoNessunFile  = "Nessun file selezionato."
)

// errLogoGrande è il corpo oltre limiteLogo.
var errLogoGrande = errors.New("web: logo oltre il limite del corpo")

// moduloLogo è quello che il modulo porta: il file (se c'è) e i tre campi della scelta.
type moduloLogo struct {
	file    []byte
	conFile bool
	scelta  buste.ModuloLogo
}

// metti tiene il valore di un campo di testo (l'ultimo vince); logo come testo toglie il file.
func (m *moduloLogo) metti(nome, v string) {
	switch nome {
	case "modalita":
		m.scelta.Modalita = &v
	case "sfondo":
		m.scelta.Sfondo = &v
	case "margine":
		m.scelta.Margine = &v
	case campoFileLogo:
		m.file, m.conFile = nil, false
	}
}

// mettiFile tiene una parte file (con il nome) del campo nome: il logo, o un %Plug.Upload{} al posto di un campo di
// testo, che lo standalone riporta al predefinito (mode/1, background/1 e margin/1 vogliono un testo). inventario: ADM-05
func (m *moduloLogo) mettiFile(nome string, dati []byte) {
	switch nome {
	case "modalita":
		m.scelta.Modalita = nil
	case "sfondo":
		m.scelta.Sfondo = nil
	case "margine":
		m.scelta.Margine = nil
	case campoFileLogo:
		m.file, m.conFile = dati, true
	}
}

// riceviLogo legge il modulo: la query, i campi di testa (già letti, in r.PostForm) e le parti dal primo file in poi.
// Come Plug.Parsers i parametri del corpo vanno sopra quelli della query (per ogni nome l'ultimo). inventario: ADM-05
func riceviLogo(r *http.Request) (*moduloLogo, error) {
	m := &moduloLogo{}
	for nome, vs := range r.URL.Query() {
		m.metti(nome, vs[len(vs)-1])
	}
	letti := 0
	for nome, vs := range r.PostForm {
		for _, v := range vs {
			letti += len(v)
		}
		m.metti(nome, vs[len(vs)-1])
	}
	c := fileDelModulo(r)
	if c == nil {
		return m, nil
	}
	for p, n := c.primo, 0; p != nil; n++ {
		if n >= maxParti {
			return nil, errCorpoMalformato
		}
		dati, err := io.ReadAll(io.LimitReader(p, int64(limiteLogo-letti+1)))
		if err != nil {
			return nil, err
		}
		letti += len(dati)
		if letti > limiteLogo {
			return nil, errLogoGrande
		}
		nome, conFile := nomeDelFile(p)
		switch {
		case conFile && nome == "":
			// Un campo file senza scelta: Plug lo salta.
		case conFile:
			m.mettiFile(p.FormName(), dati)
		default:
			if !utf8.Valid(dati) || !utf8.ValidString(p.FormName()) {
				return nil, errCorpoMalformato
			}
			m.metti(p.FormName(), string(dati))
		}
		p, err = c.mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	return m, nil
}

// caricaLogo è POST /settings/logo (BrandingController.update/2).
func (f *facciaWeb) caricaLogo(w http.ResponseWriter, r *http.Request) {
	if c := fileDelModulo(r); c != nil {
		// Token, sessione e permesso sono a posto: da qui il tempo è per pezzo, non per tutto il corpo.
		c.lettore.alPezzo = allungaLettura(w, f.tempoPezzo)
	}
	m, err := riceviLogo(r)
	switch {
	case errors.Is(err, errLogoGrande):
		TroppoGrande(w, r)
		return
	case err != nil:
		erroreDelCorpo(w, r, err)
		return
	}
	togliScadenzaLettura(w)
	st := statoDi(r)
	st.cambiata = true
	if !m.conFile {
		st.dati.Errore = msgLogoNessunFile
		f.vaiA(w, r, rottaPaginaNegozio)
		return
	}
	_, err = f.buste.SostituisciLogo(r.Context(), m.file, m.scelta, contestoDi(r))
	clear(m.file)
	switch {
	case err == nil:
		st.dati.Info = msgLogoAggiornato
	case errors.Is(err, buste.ErrLogoFiglioNonPartito):
		// System.cmd che solleva con :enoent nello standalone: il 500, nessun messaggio. inventario: ADM-05
		f.registro.Error("logo: il figlio delle immagini non è partito", "errore", err.Error())
		st.cambiata = false
		Errore(w, r)
		return
	case errors.Is(err, buste.ErrLogoNonImmagine):
		// La causa (rifiuto o limiti del figlio) nel registro, mai l'immagine.
		f.registro.Info("logo rifiutato", "causa", string(imaging.CausaDi(err)))
		st.dati.Errore = msgLogoNonImmagine
	default:
		f.registro.Error("logo non salvato", "errore", err.Error())
		st.dati.Errore = msgLogoNonSalvato
	}
	f.vaiA(w, r, rottaPaginaNegozio)
}

// logoNegozio è la sezione «Logo e icone»: l'indirizzo dell'anteprima (con la versione se c'è un logo) e le ultime
// scelte, con le quattro modalità nell'ordine del modulo dello standalone.
type logoNegozio struct {
	Anteprima string
	Modalita  []opzioneGalleria
	Sfondo    string
	Margine   int
}

// etichetteModalita sono logo_modes/0 di ShopLive.
var etichetteModalita = map[string]string{
	imaging.ModalitaCentratoSfondo:      "Centrato su sfondo",
	imaging.ModalitaCentratoTrasparente: "Centrato, sfondo trasparente",
	imaging.ModalitaRitaglio:            "Ritaglia al quadrato",
	imaging.ModalitaStira:               "Adatta stirando",
}

// sezioneLogo legge la versione del logo e le preferenze (Branding.logo_version/0 e preferences/0 nel mount).
func (f *facciaWeb) sezioneLogo(r *http.Request) (logoNegozio, error) {
	v, err := f.buste.VersioneLogo(r.Context())
	if err != nil {
		return logoNegozio{}, err
	}
	p, err := f.buste.PreferenzeLogo(r.Context())
	if err != nil {
		return logoNegozio{}, err
	}
	l := logoNegozio{Anteprima: indirizzoLogo, Sfondo: p.Sfondo, Margine: p.Margine}
	if v != "" {
		l.Anteprima += "?v=" + v
	}
	for _, m := range imaging.ModalitaMarchio {
		l.Modalita = append(l.Modalita, opzioneGalleria{Valore: m, Etichetta: etichetteModalita[m], Scelta: m == p.Modalita})
	}
	return l, nil
}
