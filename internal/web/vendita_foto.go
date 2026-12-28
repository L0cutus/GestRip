package web

import (
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/vendite"
)

// Le foto di una vendita per il personale (slice 151, VEN-08, VEN-09, VEN-10), come gli eventi validate-photo, save-photo
// e remove-photo di SalesLive, la griglia #staff-photos e SalePhotoController.show/2 dello standalone a go-baseline,
// senza LiveView:
//   - la griglia #staff-photos sta sotto il riquadro di ogni vendita salvata: una cella per foto con l'immagine
//     (/sales/{id}/photos/{posizione}, «Foto articolo N») e, solo per una bozza, «Rimuovi foto N» con la conferma
//     «Rimuovere la foto dalla bozza?». Le foto sono quelle di vendite.FotoVisibili, la stessa risposta della rotta dei
//     byte: di una vendita emessa o chiusa quelle della revisione corrente, mai quelle della bozza;
//   - il modulo #photo-form, solo su una bozza, sotto il modulo della bozza: «Foto salvate: N / 6», il testo dello
//     standalone, il campo file «photo» (accept .jpg .jpeg .png .webp, una foto: allow_upload con max_entries 1) e «Salva
//     foto», spento con sei foto;
//   - POST /sales/{id}/foto (personale) è save-photo: un modulo multipart con il token in testa (csrf.ModuloConFile),
//     letto come le foto della busta (foto_scheda.go) con le regole di allow_upload(:photo): la prima voce del campo
//     «photo» si misura (oltre 25 MiB «too_large») e si guarda il formato (estensione o tipo dichiarato, altrimenti
//     «not_accepted»); con più voci «too_many_files». Con uno di questi errori lo standalone non manda il modulo: niente si
//     salva, nessun messaggio in alto, solo gli errori sotto il campo, una volta,
//     con le frasi della busta (D-144: «Foto oltre il limite di 25 MiB.», «Formato non supportato.», «Una foto per
//     volta.»; lo standalone stampa «Caricamento non valido: <atomo>»). Con la foto salvata «Foto salvata.»; senza foto
//     salvata (nessuna voce, immagine non valida, la settima, la vendita non più in bozza, un guasto) «Foto
//     rifiutata: massimo sei immagini valide, solo su bozza salvata.» in rosso, o «Foto non elaborata adesso: riprova
//     tra poco.» se il processo delle foto non ce l'ha fatta adesso (D-48 estesa). Una vendita che non c'è o nel cestino porta al registro con lo
//     stesso messaggio (come la 150, scelta 5);
//   - POST /sales/{id}/foto/{posizione}/rimuovi (personale) è remove-photo: riuscito, la scheda senza messaggio (lo
//     standalone ridisegna solo la griglia); altrimenti «Rimozione non consentita.» (sul registro se la vendita non c'è);
//   - GET /sales/{id}/photos/{posizione} (personale, nella catena delle pagine ma senza guscio: sono byte) è
//     SalePhotoController.show/2: no-store e no-referrer sempre; un id che non è un intero positivo è il 404 senza riga
//     d'audit (Id.positive/1 prima di read_staff/4); ogni altra richiesta scrive la sua riga (vendite.LeggiFotoPersonale):
//     la foto con il tipo dei suoi byte, o il 404 «Foto non disponibile» senza tipo; se la riga non si scrive la pagina
//     d'errore 500 senza byte (D-100 estesa, come le foto delle buste; lo standalone dà il 404).
// Nel registro dell'applicazione mai nomi di file, percorsi, chiavi o byte delle foto.

const (
	msgFotoSalvata             = "Foto salvata."
	msgFotoVenditaRifiutata    = "Foto rifiutata: massimo sei immagini valide, solo su bozza salvata."
	msgRimozioneNonConsentita  = "Rimozione non consentita."
	confermaRimuoviFotoVendita = "Rimuovere la foto dalla bozza?"
	// campoFotoVendita è il campo file del modulo (allow_upload(:photo)).
	campoFotoVendita = "photo"
	// Gli errori di LiveView (too_large, not_accepted, too_many_files) con le frasi della busta, senza il prefisso
	// «Caricamento non valido: » con cui SalesLive stampa le parole inglesi (D-144, Stefano 03/12/2026): le prime due sono
	// msgFotoOltreLimite e msgFormatoFoto di foto_scheda.go (RepairLive.upload_error/1).
	msgUnaFotoPerVolta = "Una foto per volta."
	// limiteCaricamentoVendita è il corpo più grande di un caricamento: una foto da 25 MiB con un MiB per le intestazioni
	// delle parti e i campi. Oltre, la regola delle foto della busta (redirect con gli errori se c'è già una violazione,
	// altrimenti 413).
	limiteCaricamentoVendita = imaging.MaxByteIngresso + 1<<20
)

// rottaFotoVendita è il pattern della rotta dei byte (router.ex: get "/sales/:id/photos/:position").
const rottaFotoVendita = "GET /sales/{id}/photos/{posizione}"

// registraFotoVendite mette le tre rotte delle foto delle vendite, per tutto il personale.
func (f *facciaWeb) registraFotoVendite(mux *http.ServeMux) {
	f.rotta(mux, rottaFotoVendita, personale, f.fotoVendita)
	f.rottaConFile(mux, "POST /sales/{id}/foto", personale, limiteCaricamentoVendita, f.caricaFotoVendita)
	f.rotta(mux, "POST /sales/{id}/foto/{posizione}/rimuovi", personale, f.rimuoviFotoVendita)
}

// fotoVenditaVista è una cella di #staff-photos.
type fotoVenditaVista struct {
	Posizione int64
	Src       string
	Rimuovi   string // l'azione di «Rimuovi foto N», "" fuori dalla bozza
}

// caricaFotoVista è il modulo #photo-form di una bozza.
type caricaFotoVista struct {
	Azione string
	Quante int
	Piena  bool     // sei foto: «Salva foto» spento
	Errori []string // gli errori dell'ultimo caricamento, una volta
}

// conFotoDellaScheda mette nella pagina la griglia della vendita s e, per una bozza, il modulo del caricamento con gli
// errori dell'ultimo caricamento di questa vendita (presi qui: mostraCon li toglie dalla sessione).
func conFotoDellaScheda(r *http.Request, d *datiVendite, s vendite.Scheda) {
	bozza := s.Stato == vendite.StatoBozza
	d.Foto = []fotoVenditaVista{}
	for _, x := range s.Foto {
		pos := strconv.FormatInt(x.Posizione, 10)
		c := fotoVenditaVista{Posizione: x.Posizione, Src: rottaRegistroVendite + "/" + strconv.FormatInt(s.ID, 10) + "/photos/" + pos}
		if bozza {
			c.Rimuovi = indirizzoVendita(s.ID, "/foto/"+pos+"/rimuovi", d.selezione)
		}
		d.Foto = append(d.Foto, c)
	}
	if !bozza {
		return
	}
	d.CaricaFoto = &caricaFotoVista{Azione: indirizzoVendita(s.ID, "/foto", d.selezione), Quante: len(s.Foto),
		Piena: len(s.Foto) >= vendite.MaxFotoBozza}
	if st := statoDi(r); st.dati.ErroriFotoVendita == s.ID {
		d.CaricaFoto.Errori = st.dati.ErroriFoto
	}
}

// arrivoVendita è quello che il corpo ha portato: il file della richiesta (di una voce che passa misura e formato), quante voci, gli errori di LiveView delle voci e se la lettura si è fermata al limite con una violazione.
type arrivoVendita struct {
	percorso     string
	voci         int
	errori       []string // gli errori delle voci, nell'ordine
	troppoGrande bool
	interrotto   bool
}

// erroriDelModulo sono gli errori del modulo nell'ordine di SalesLive: prima quelli del caricamento (upload_errors/1), poi
// quelli delle voci (upload_errors/2).
func (a *arrivoVendita) erroriDelModulo() []string {
	var v []string
	if a.voci > 1 {
		v = append(v, msgUnaFotoPerVolta)
	}
	return append(v, a.errori...)
}

// violazione: una voce oltre 25 MiB o di troppo, che il browser con LiveView non avrebbe mandato.
func (a *arrivoVendita) violazione() bool { return a.voci > 1 || a.troppoGrande }

// riceviFotoVendita legge le parti dopo i campi di testa, come riceviFoto per la busta con un campo solo (photo): le voci
// con un nome del campo photo; un campo file senza scelta e il testo dopo i file si scartano; un file in un altro campo, o
// più di maxParti parti, è un corpo malformato. Ogni voce che passa misura e formato si scrive; il gestore ne usa una
// sola, e solo se è l'unica. Oltre il limite del corpo la lettura si ferma: con una violazione già vista
// si decide con quello che c'è, altrimenti è l'errore del limite (413).
func riceviFotoVendita(c *corpoConFile, cartella *cartellaPigra) (*arrivoVendita, error) {
	a := &arrivoVendita{}
	if c == nil {
		return a, nil
	}
	p := c.primo
	for n := 0; p != nil; n++ {
		if n >= maxParti {
			return nil, errCorpoMalformato
		}
		nome, conFile := nomeDelFile(p)
		var err error
		switch {
		case !conFile || nome == "":
			_, err = io.Copy(io.Discard, p)
		case p.FormName() != campoFotoVendita:
			return nil, errCorpoMalformato
		default:
			a.voci++
			var v voceFoto
			// Ogni voce buona si scrive (il limite del corpo ne lascia arrivare intera una sola); con più voci non si salva
			// niente comunque.
			v, err = riceviUna(p, campoFotoVendita, buste.PulisciNomeFile(nome), cartella, true, n)
			if _, oltre := errors.AsType[*http.MaxBytesError](err); oltre && a.violazione() {
				// La voce interrotta dal limite non è arrivata intera.
				v.rifiuto, v.percorso = msgFotoOltreLimite, ""
			}
			// riceviUna dà già le frasi della busta (D-144): msgFotoOltreLimite o msgFormatoFoto.
			if v.rifiuto != "" {
				a.errori = append(a.errori, v.rifiuto)
			}
			a.troppoGrande = a.troppoGrande || v.rifiuto == msgFotoOltreLimite
			if v.percorso != "" {
				a.percorso = v.percorso
			}
		}
		if err != nil {
			if _, oltre := errors.AsType[*http.MaxBytesError](err); oltre && a.violazione() {
				a.interrotto = true
				return a, nil
			}
			return nil, err
		}
		p, err = c.mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if _, oltre := errors.AsType[*http.MaxBytesError](err); oltre && a.violazione() {
				a.interrotto = true
				return a, nil
			}
			return nil, err
		}
	}
	return a, nil
}

// caricaFotoVendita è POST /sales/{id}/foto (save-photo).
func (f *facciaWeb) caricaFotoVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("foto della vendita senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgFotoVenditaRifiutata)
		return
	}
	corpo := fileDelModulo(r)
	if corpo != nil {
		corpo.lettore.alPezzo = allungaLettura(w, f.tempoPezzo)
	}
	cartella := &cartellaPigra{crea: f.cartellaRichiesta}
	defer func() {
		if err := cartella.togli(); err != nil {
			f.registro.Error("file dei caricamenti non tolti", "errore", erroreSenzaPercorso(err))
		}
	}()
	a, err := riceviFotoVendita(corpo, cartella)
	if err != nil {
		if errors.Is(err, errDisco) {
			f.registro.Error("foto in arrivo non scritta", "errore", erroreSenzaPercorso(err))
			Errore(w, r)
			return
		}
		erroreDelCorpo(w, r, err)
		return
	}
	if !a.interrotto {
		togliScadenzaLettura(w)
	}
	// Gli errori del campo per la scheda di questa vendita, una volta (nil: nessuno); quelli di una busta non valgono più
	// (ErroriFoto è uno solo per le due famiglie).
	st := statoDi(r)
	st.dati.ErroriFoto, st.dati.ErroriFotoVendita, st.dati.ErroriFotoBusta, st.cambiata = a.erroriDelModulo(), id, 0, true
	scheda := indirizzoVendita(id, "", sel)
	if len(st.dati.ErroriFoto) > 0 {
		// Un errore di LiveView (too_large, not_accepted, too_many_files): lo standalone non manda il modulo, quindi niente
		// si salva e non c'è il messaggio in alto, solo gli errori sotto il campo (misurato sul banco s151a).
		f.vaiA(w, r, scheda)
		return
	}
	if a.percorso == "" {
		// consume_uploaded_entries senza voci (results == []): un modulo mandato senza scegliere la foto.
		f.vaiAConErrore(w, r, scheda, msgFotoVenditaRifiutata)
		return
	}
	_, err = f.vendite.FotoAllegata(r.Context(), id, a.percorso, contestoDi(r))
	switch {
	case err == nil:
		st.dati.Info = msgFotoSalvata
		f.vaiA(w, r, scheda)
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		// Il registro non ha il campo: la sua pagina toglie gli errori dalla sessione.
		f.vaiAConErrore(w, r, registro, msgFotoVenditaRifiutata)
	default:
		msg := msgFotoVenditaRifiutata
		switch {
		case errors.Is(err, imaging.ErrRisorse):
			// D-48 estesa alle vendite (Stefano 03/12/2026): il figlio non ce l'ha fatta adesso, la foto non è rifiutata.
			f.registro.Error("foto della vendita non elaborata adesso", "causa", string(imaging.CausaDi(err)))
			msg = buste.MsgFotoNonElaborata
		case !slices.ContainsFunc([]error{imaging.ErrImmagine, vendite.ErrNonInBozza, vendite.ErrTroppeFoto},
			func(e error) bool { return errors.Is(err, e) }):
			f.registro.Error("foto della vendita non salvata")
		}
		f.vaiAConErrore(w, r, scheda, msg)
	}
}

// rimuoviFotoVendita è POST /sales/{id}/foto/{posizione}/rimuovi (remove-photo).
func (f *facciaWeb) rimuoviFotoVendita(w http.ResponseWriter, r *http.Request) {
	if f.vendite == nil {
		f.registro.Error("foto della vendita senza le vendite")
		Errore(w, r)
		return
	}
	sel := selezioneDi(r)
	registro := conQuery(rottaRegistroVendite, sel)
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, registro, msgRimozioneNonConsentita)
		return
	}
	switch err := f.vendite.RimuoviFoto(r.Context(), id, r.PathValue("posizione"), contestoDi(r)); {
	case err == nil:
		f.vaiA(w, r, indirizzoVendita(id, "", sel))
	case errors.Is(err, vendite.ErrVenditaNonTrovata):
		f.vaiAConErrore(w, r, registro, msgRimozioneNonConsentita)
	default:
		if !errors.Is(err, vendite.ErrNonInBozza) && !errors.Is(err, vendite.ErrFotoNonTrovata) {
			f.registro.Error("foto della vendita non tolta")
		}
		f.vaiAConErrore(w, r, indirizzoVendita(id, "", sel), msgRimozioneNonConsentita)
	}
}

// fotoVendita è GET /sales/{id}/photos/{posizione} (SalePhotoController.show/2).
func (f *facciaWeb) fotoVendita(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	if f.vendite == nil {
		f.registro.Error("foto della vendita senza le vendite")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		fotoNonDisponibile(w)
		return
	}
	m, err := f.vendite.LeggiFotoPersonale(r.Context(), id, r.PathValue("posizione"), contestoDi(r))
	if err != nil {
		f.letturaNonRiuscita(r, "foto della vendita non letta", "tipo", err)
		Errore(w, r)
		return
	}
	if m == nil {
		fotoNonDisponibile(w)
		return
	}
	h.Set("Content-Type", m.Tipo)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(m.Byte) // se il client se n'è andato non c'è niente da fare
}
