package buste

import (
	"context"
	"sync"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
)

// Una riga repair.public_photo_viewed per foto, indirizzo e finestra (D-122, slice 145). Lo
// standalone scrive una riga a ogni lettura (audit_public_read/6), anche rifiutata: chi ha un link
// valido può chiedere la stessa foto a raffica e riempire il registro. Il Go:
//   - una foto servita: una riga per busta, foto, variante servita, pubblico e indirizzo ogni
//     FinestraRigaFoto. La riga si scrive, o si trova già scritta da questo processo nella finestra,
//     **prima** di dare i byte; una riga che non si scrive è l'errore di sempre, niente byte (D-100).
//     La finestra parte dalla riga scritta: chi guarda una foto per un'ora lascia quattro righe;
//   - una lettura rifiutata con una credenziale buona (foto che non c'è, di un'altra busta, nascosta, id
//     non valido, file guasto): una riga «denied» per busta, pubblico e indirizzo ogni FinestraRigaFoto,
//     con la foto e la variante della prima. Le foto rifiutate non escono, quindi la D-100 non c'entra;
//     così un link valido non scrive più di una riga «denied» ogni quarto d'ora, qualunque id chieda.
//
// Le finestre stanno in memoria: un riavvio le azzera (al più una riga in più, mai una in meno). Una
// finestra si apre solo dopo una riga scritta davvero (Registra senza errore, che la rende definitiva).

// FinestraRigaFoto è la finestra della D-122 (numero proposto dalla slice 145, confermato dal
// coordinatore il 03/12/2026): 15 minuti, come le finestre del limite ai tentativi.
const FinestraRigaFoto = 15 * time.Minute

// chiaveRigaFoto distingue le righe: per una foto servita la foto (id della riga) e la variante
// scritta nella riga; per un rifiuto foto 0 e variante vuota (una riga per busta).
type chiaveRigaFoto struct {
	ip       string
	busta    int64
	pubblico Pubblico
	esito    string
	foto     int64
	variante string
}

// finestraFoto è la finestra di una chiave: l'istante della riga scritta (zero: nessuna ancora). mu tiene
// insieme controllo e scrittura, così due letture insieme scrivono una riga sola; inUso (sotto il
// lucchetto di righeFotoPubbliche) impedisce alla pulizia di toglierla mentre qualcuno la usa.
type finestraFoto struct {
	mu      sync.Mutex
	scritta time.Time
	inUso   int
}

// righeFotoPubbliche tiene le finestre aperte; si usa da più goroutine.
type righeFotoPubbliche struct {
	mu     sync.Mutex
	voci   map[chiaveRigaFoto]*finestraFoto
	pulito time.Time
}

func nuoveRigheFoto() *righeFotoPubbliche {
	return &righeFotoPubbliche{voci: map[chiaveRigaFoto]*finestraFoto{}}
}

// nellaFinestra: la riga scritta a «scritta» copre adesso. Con l'orologio tornato indietro no (una
// riga in più).
func nellaFinestra(scritta, adesso time.Time) bool {
	return !scritta.IsZero() && !adesso.Before(scritta) && adesso.Sub(scritta) < FinestraRigaFoto
}

// prendi dà la finestra di k (nuova se non c'è) segnandola in uso, e al più una volta al minuto toglie
// quelle finite e non in uso.
func (r *righeFotoPubbliche) prendi(k chiaveRigaFoto, adesso time.Time) *finestraFoto {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := adesso.Sub(r.pulito); d < 0 || d >= time.Minute {
		r.pulito = adesso
		for x, v := range r.voci {
			if v.inUso == 0 && !nellaFinestra(v.scritta, adesso) {
				delete(r.voci, x)
			}
		}
	}
	v := r.voci[k]
	if v == nil {
		v = &finestraFoto{}
		r.voci[k] = v
	}
	v.inUso++
	return v
}

func (r *righeFotoPubbliche) lascia(v *finestraFoto) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v.inUso--
}

// quante conta le finestre tenute (per i test della pulizia).
func (r *righeFotoPubbliche) quante() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.voci)
}

// rigaFotoPubblica scrive la riga repair.public_photo_viewed della lettura, se la sua finestra non ne ha
// già una scritta; nil vuol dire che la riga c'è. Un errore vuol dire che la riga non c'è: la finestra
// resta chiusa e la foto non si serve.
func (b *Buste) rigaFotoPubblica(ctx context.Context, c audit.Contesto, k chiaveRigaFoto, dati map[string]any) error {
	v := b.righeFoto.prendi(k, b.o.Adesso())
	defer b.righeFoto.lascia(v)
	v.mu.Lock()
	defer v.mu.Unlock()
	adesso := b.o.Adesso()
	if nellaFinestra(v.scritta, adesso) {
		return nil
	}
	if err := b.reg.Registra(ctx, c, "repair.public_photo_viewed", "repair", k.busta, k.esito, dati); err != nil {
		return err
	}
	v.scritta = adesso
	return nil
}
