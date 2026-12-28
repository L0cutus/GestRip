package backup

import (
	"errors"
	"fmt"
)

const (
	testoNonChiavetta = "Al posto della chiavetta dei backup c'è qualcos'altro: il backup non si fa. Chiedi assistenza."
	cartellaBackup    = "la cartella dei backup sulla chiavetta"
	cartellaDati      = "la cartella dei dati"
)

// Le regole hanno testi fissi: dallo storico si può riprendere il motivo anche se
// al controllo successivo il problema è sparito, senza inoltrare errori del sistema.
type regolaDisco int

const (
	discoIlleggibile regolaDisco = iota
	discoIncoerente
	discoAnonimo
	discoVirtuale
	discoLoop
	discoZram
	discoOverlay
	discoFUSE
	discoCiclico
	discoTroppoProfondo
	volumeVuoto
	volumeSconosciuto
	btrfsIncerto
)

var regoleDisco = [...]string{
	discoIlleggibile:    "Non riesco a leggere le informazioni sul disco. Riprova e, se succede ancora, chiedi assistenza.",
	discoIncoerente:     "Le informazioni sul disco non coincidono. Chiedi assistenza.",
	discoAnonimo:        "Il PC non indica il disco usato. Chiedi assistenza.",
	discoVirtuale:       "Il PC indica solo un disco virtuale. Serve un disco fisico.",
	discoLoop:           "Un disco virtuale di tipo loop non è ammesso.",
	discoZram:           "Un disco in memoria di tipo zram non è ammesso.",
	discoOverlay:        "Con un file system di tipo overlay non posso verificare i dischi usati.",
	discoFUSE:           "Questo tipo di montaggio FUSE non permette di verificare il disco.",
	discoCiclico:        "Il PC rimanda da un volume all'altro in un ciclo. Chiedi assistenza.",
	discoTroppoProfondo: "Ci sono troppi livelli di volumi da controllare. Chiedi assistenza.",
	volumeVuoto:         "Il PC non indica i dischi che compongono il volume. Chiedi assistenza.",
	volumeSconosciuto:   "Non riconosco il tipo di volume che unisce i dischi. Chiedi assistenza.",
	btrfsIncerto:        "Non posso identificare con certezza tutti i dischi del volume btrfs. Chiedi assistenza.",
}

type problemaDisco struct {
	regola regolaDisco
	causa  error
}

func (r regolaDisco) testo(cartella string) string {
	return "Il backup non si fa perché non riesco a capire su quale disco sta " + cartella + ". " + regoleDisco[r]
}

func motivoDiscoNelloStorico(testo string) bool {
	switch testo {
	case testoStessoDisco, testoNonChiavetta, testoDiscoNonIdentificato:
		return true
	}
	for i := range regoleDisco {
		r := regolaDisco(i)
		if testo == r.testo(cartellaBackup) || testo == r.testo(cartellaDati) {
			return true
		}
	}
	return false
}

// rifiutoDisco tiene separati il messaggio per il titolare e i dettagli per il
// registro del server. La causa può contenere percorsi e nomi dei dispositivi.
type rifiutoDisco struct {
	tipo            error
	testo           string
	chiavetta, dati string
	causa           error
}

func (r *rifiutoDisco) Error() string { return "backup: " + r.testo }
func (r *rifiutoDisco) Unwrap() error { return r.tipo }

func dischiRifiutati(err error) bool {
	return errors.Is(err, ErrStessoDisco) || errors.Is(err, ErrDiscoNonIdentificato) || errors.Is(err, ErrNonChiavetta)
}

func (p *problemaDisco) rifiuto(cartella string, mc, md montaggio) error {
	return &rifiutoDisco{ErrDiscoNonIdentificato, p.regola.testo(cartella), mc.majmin, md.majmin,
		fmt.Errorf("%s: %w", cartella, p.causa)}
}
