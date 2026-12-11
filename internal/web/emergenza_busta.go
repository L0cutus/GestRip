package web

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/emergenza"
)

// La scansione, la ricerca e la riga legata a una busta (slice 183, EME-08, EME-09, EME-10; D-172, D-173, D-179), come
// gli eventi mode, scan, pick e save di EmergencyLive dello standalone a go-baseline, senza LiveView:
//   - le modalità sono link ?modo= (D-179): «📷 QR rip.» disegna il pannello con il campo del codice, «📷 Scansiona» (il
//     lettore con la fotocamera di app.js) e «Cerca»; «🔎 Ricerca» la tendina delle buste disponibili (rilette a ogni
//     disegno, come mode "cerca") con il pulsante «Scegli» (con JavaScript la scelta parte da sola al cambio); «✏ Libera»
//     il suo pannello. Un link non scrive niente; cambiare modalità ridisegna la pagina e il modulo riparte vuoto (in
//     LiveView il modulo restava; solo «✏ Libera» lo svuotava);
//   - POST /emergenza/{id}/qr (tutto il personale): emergenza.Scansiona; trovata, la pagina (200, l'indirizzo resta /qr)
//     con il modulo precompilato (prefill/1: descrizione, importo, cliente), l'aliquota e il pagamento già scelti tenuti
//     (@kept_on_bind: i due campi nascosti del modulo della scansione, che app.js tiene uguali alle tendine al momento
//     dell'invio), «🏷️ Busta <numero>» e il legame firmato; un rifiuto, il pannello con «⚠️ <messaggio>» e il modulo vuoto
//     (clear_entry); l'evento chiuso, la sua pagina con «L'evento è chiuso: non accetta altre righe.»; un evento che non
//     c'è, l'indice (come la 182). Senza il campo qr non fa niente (handle_event("scan", _)): di nuovo alla modalità;
//   - POST /emergenza/{id}/scegli (tutto il personale): l'elenco riletto adesso (D-179); si lega solo una busta che ci sta
//     (pick[repair_id] uguale all'id scritto in cifre, come to_string/1); la scelta non cambia lo stato della busta. Una
//     scelta che non sta nell'elenco non lega niente: la ricerca con il modulo vuoto (aliquota e pagamento tenuti);
//   - il legame (scelta tecnica 2 del piano): la busta vive in un campo nascosto firmato (HMAC con una sottochiave della
//     chiave del server) con evento, busta, utente, numero mostrato e scadenza di un'ora. «➕ Registra riga» lega la riga
//     alla busta solo con la firma giusta per quell'evento e quell'utente, non scaduta; un legame manomesso, di un altro
//     evento o utente, o scaduto: la riga non si scrive, «Riga non registrata.» con il modulo pieno (senza legame). Un campo
//     busta_id in chiaro non si legge mai (182). Il doppione dell'addebito vivo: «Riparazione già in registro emergenza.»
//     con il modulo pieno e il legame tenuto, come lo standalone che tiene la busta nella connessione;
//   - scritta la riga, la pagina dell'evento in «✏ Libera» con il modulo vuoto (clear_entry).

const (
	msgQRNonFornito      = "QR non fornito"
	msgNessunaRiparazion = "Nessuna riparazione trovata per questo QR"
	msgGiaInRegistro     = "Riparazione già in registro emergenza."
	// pannelloQREmergenza e pannelloCercaEmergenza sono i testi dei pannelli delle due modalità.
	pannelloQREmergenza    = "Scansiona il QR sulla busta: la riparazione viene marcata consegnata e i dati precompilati nel modulo qui sotto."
	pannelloCercaEmergenza = "Seleziona una riparazione pronta o consegnata non ancora registrata."

	modoQR     = "qr"
	modoCerca  = "cerca"
	modoLibera = "libera"

	// durataLegame è la scadenza del legame firmato della busta.
	durataLegame = time.Hour
)

// modoDi è la modalità scritta se è una delle tre, altrimenti «✏ Libera» (mode con un valore sconosciuto non fa niente e
// la pagina parte in «✏ Libera»).
func modoDi(m string) string {
	switch m {
	case modoQR, modoCerca:
		return m
	}
	return modoLibera
}

// legameBusta firma il legame della busta nel modulo della riga.
type legameBusta struct{ chiave []byte }

func (l legameBusta) mac(dati string) []byte {
	h := hmac.New(sha256.New, l.chiave)
	h.Write([]byte("gestrip legame busta emergenza\x00" + dati)) // hash.Hash.Write non fallisce
	return h.Sum(nil)
}

// firma dà il legame di busta (mostrata come numero) all'evento e all'utente, valido fino a scade.
func (l legameBusta) firma(evento, busta, utente int64, numero string, scade time.Time) string {
	dati := strings.Join([]string{strconv.FormatInt(evento, 10), strconv.FormatInt(busta, 10), strconv.FormatInt(utente, 10),
		strconv.FormatInt(scade.UnixMilli(), 10), numero}, "|")
	return base64.RawURLEncoding.EncodeToString([]byte(dati)) + "." + base64.RawURLEncoding.EncodeToString(l.mac(dati))
}

// leggi dà la busta e il numero del legame tok, se è firmato con questa chiave per l'evento e l'utente e non è scaduto.
func (l legameBusta) leggi(tok string, evento, utente int64, adesso time.Time) (int64, string, bool) {
	if len(l.chiave) == 0 {
		return 0, "", false
	}
	d64, m64, ok := strings.Cut(tok, ".")
	if !ok {
		return 0, "", false
	}
	dati, err1 := base64.RawURLEncoding.DecodeString(d64)
	mac, err2 := base64.RawURLEncoding.DecodeString(m64)
	if err1 != nil || err2 != nil || !hmac.Equal(mac, l.mac(string(dati))) {
		return 0, "", false
	}
	parti := strings.SplitN(string(dati), "|", 5)
	if len(parti) != 5 {
		return 0, "", false
	}
	var n [4]int64
	for i := range n {
		v, err := strconv.ParseInt(parti[i], 10, 64)
		if err != nil {
			return 0, "", false
		}
		n[i] = v
	}
	if n[0] != evento || n[2] != utente || adesso.UnixMilli() >= n[3] {
		return 0, "", false
	}
	return n[1], parti[4], true
}

// bustaLegata è la busta legata al modulo della riga: l'id, il numero mostrato in «🏷️ Busta» e il legame firmato.
type bustaLegata struct {
	busta          int64
	numero, legame string
}

// idUtente è l'id di chi fa la richiesta (0 se nessuno: le rotte del registro sono del personale).
func idUtente(r *http.Request) int64 {
	if u := statoDi(r).utente; u != nil {
		return u.ID
	}
	return 0
}

// scelteTenute sono l'aliquota e il pagamento mandati con la scansione o la scelta (@kept_on_bind).
func scelteTenute(r *http.Request) emergenza.ModuloRiga {
	m, _ := campiRigaEmergenza(r)
	return emergenza.ModuloRiga{Aliquota: m.Aliquota, Pagamento: m.Pagamento}
}

// legaBusta è bind_bag/2: il modulo con la precompilazione e le scelte tenute, e il legame firmato della busta.
func (f *facciaWeb) legaBusta(r *http.Request, evento int64, p emergenza.Precompilata, modo string, tenute emergenza.ModuloRiga) sezioneRiga {
	importo := ""
	if p.Importo != nil {
		importo = *p.Importo
	}
	descr, cliente := p.Descrizione, p.Cliente
	tenute.Descrizione, tenute.Importo, tenute.Cliente = &descr, &importo, &cliente
	tok := f.legame.firma(evento, p.Busta, idUtente(r), p.Numero, f.orologio.Adesso().Add(durataLegame))
	return sezioneRiga{modo: modo, modulo: moduloRigaDa(tenute, nil), legata: &bustaLegata{busta: p.Busta, numero: p.Numero, legame: tok}}
}

// messaggioScansione è scan_error/1 di un rifiuto della scansione (più buste: quello della D-89).
func messaggioScansione(err error) (string, bool) {
	var piu *buste.RifiutoPiuBuste
	switch {
	case errors.Is(err, emergenza.ErrQRVuoto):
		return msgQRNonFornito, true
	case errors.Is(err, emergenza.ErrBustaNonTrovata):
		return msgNessunaRiparazion, true
	case errors.Is(err, emergenza.ErrGiaInRegistro):
		return msgGiaInRegistro, true
	case errors.As(err, &piu):
		return piu.Error(), true
	}
	return "", false
}

// qrEmergenza è POST /emergenza/{id}/qr (l'evento scan).
func (f *facciaWeb) qrEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("scansione d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
		return
	}
	// Il modulo l'ha già letto il CSRF (csrf.Modulo): qui solo r.PostForm.
	vs, ok := r.PostForm["qr"]
	if !ok {
		f.vaiA(w, r, indirizzoEvento(id, "?modo="+modoQR))
		return
	}
	tenute := scelteTenute(r)
	p, err := f.emergenza.Scansiona(r.Context(), id, vs[len(vs)-1], contestoDi(r))
	if err == nil {
		f.mostraEventoEmergenza(w, r, id, f.legaBusta(r, id, p, modoQR, tenute), "")
		return
	}
	if m, ok := messaggioScansione(err); ok {
		f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modoQR, erroreQR: m}, "")
		return
	}
	switch {
	case errors.Is(err, emergenza.ErrNonAperto):
		f.vaiAConErrore(w, r, indirizzoEvento(id, ""), msgEventoNonAperto)
	case errors.Is(err, emergenza.ErrEventoNonTrovato):
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
	default:
		f.registro.Error("scansione d'emergenza non riuscita", "errore", err.Error())
		Errore(w, r)
	}
}

// scegliEmergenza è POST /emergenza/{id}/scegli (l'evento pick, D-179).
func (f *facciaWeb) scegliEmergenza(w http.ResponseWriter, r *http.Request) {
	if f.emergenza == nil {
		f.registro.Error("scelta d'emergenza senza il registro")
		Errore(w, r)
		return
	}
	id, ok := idPositivo(r.PathValue("id"))
	if !ok {
		f.vaiAConErrore(w, r, rottaEmergenza, msgEventoEmergenzaNonTrovato)
		return
	}
	vs, ok := r.PostForm["pick[repair_id]"]
	if !ok {
		f.vaiA(w, r, indirizzoEvento(id, "?modo="+modoCerca))
		return
	}
	tenute := scelteTenute(r)
	dd, err := f.emergenza.Disponibili(r.Context())
	if err != nil {
		f.registro.Error("buste disponibili non lette", "errore", err.Error())
		Errore(w, r)
		return
	}
	scelta := vs[len(vs)-1]
	for _, p := range dd {
		if strconv.FormatInt(p.Busta, 10) == scelta {
			f.mostraEventoEmergenza(w, r, id, f.legaBusta(r, id, p, modoCerca, tenute), "")
			return
		}
	}
	f.mostraEventoEmergenza(w, r, id, sezioneRiga{modo: modoCerca, modulo: moduloRigaDa(tenute, nil)}, "")
}

// legameMandato è il legame del modulo della riga: il valore (l'ultimo, come Plug) e se c'era un legame non vuoto.
func legameMandato(r *http.Request) (string, bool) {
	vs := r.PostForm["legame"]
	if len(vs) == 0 || vs[len(vs)-1] == "" {
		return "", false
	}
	return vs[len(vs)-1], true
}

// ultimoValore è l'ultimo valore del campo k del modulo, "" se non c'è.
func ultimoValore(r *http.Request, k string) string {
	if vs := r.PostForm[k]; len(vs) > 0 {
		return vs[len(vs)-1]
	}
	return ""
}
