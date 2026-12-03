package buste

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// La conservazione delle foto, la cancellazione dopo i mesi della soglia (slice 142, T4.11; RIP-S-55 parte
// «cancellazione», OPS-17), come PhotoRetention.run/1 dello standalone a go-baseline
// (lib/gestrip_standalone/photo_retention.ex) per l'azione :delete. Dalla slice 143 lo stesso giro fa anche la
// compressione (:compress, conservazione_foto_comprimi.go): per ogni foto, nell'ordine dell'id, l'azione di action/3
// (azioneConservazione: l'età della cancellazione → cancella; altrimenti, non ancora compressa e con l'età della
// compressione → comprime). Dalla slice 144, dopo le foto, i file orfani (conservazione_foto_orfani.go, scelti prima
// delle foto). Irreversibile: ogni dubbio è un «no».
//
// L'ordine:
//  1. fuori da transazioni e lucchetti, i blocchi che saltano il giro senza errore (il giorno vale fatto, si riprova
//     il giorno dopo): l'orologio del negozio andato avanti rispetto all'evento d'audit più recente (D-110, come la
//     scadenza dei dettati) e il blocco dopo l'import senza un backup verificato (D-55, D-110); poi le soglie
//     (LeggiConservazioneFotoPerCancellare, leggiSogliePerGiro): con la chiave della cancellazione salvata e rovinata non
//     si cancella niente e il registro attività riceve un avviso (D-130, più severo dello standalone); la compressione va
//     avanti (D-130: lo stop vale solo per la cancellazione);
//  2. le foto candidate (photo_candidates/0): buste chiuse (consegnata, annullata, chiusa), fuori dal cestino, con
//     l'orologio della conservazione (conservazione_iniziata_il, retention_started_at); la riapertura lo azzera
//     (riapertura.go), quindi una busta riaperta non c'è. Dell'età conta il giorno del negozio: la data d'inizio più i
//     mesi (il giorno che non c'è nel mese di arrivo è l'ultimo del mese: 29 febbraio + 12 mesi = 28 febbraio) deve
//     essere arrivata (old_enough?/3, add_months/2). Il giorno di riferimento è il minimo fra adesso e l'evento d'audit
//     più recente (D-110 punto 3): un orologio avanti di meno del margine non anticipa niente;
//     Prima di toccare qualcosa, il conto dei file mancanti (D-135, slice 144b-bis): se fra le chiavi delle foto candidate
//     e i file orfani scelti ne mancano troppi (troppiMancanti: archivio vuoto, disco delle foto non montato) il giro si
//     ferma con un solo avviso, senza errore, e non cancella niente; lo stesso conto prosegue durante il giro con le foto e
//     i file orfani saltati perché mancano;
//  3. la prova del backup, una volta per giro (verify_after/1, che lo standalone chiama per ogni foto con lo stesso
//     risultato): db.ProvaBackupDopo con la soglia più bassa fra le candidate. La soglia di una foto è il più tardo fra
//     l'ultima modifica della foto, quella della busta, l'inizio della conservazione (require_fresh_proof/3, latest/1)
//     e, se il database viene da un import, l'import (D-128, come l'eliminazione definitiva). Senza prova il giro è un
//     errore (si riprova al giro dopo, come run_retention/3); una foto con la soglia non prima della cattura ferma il
//     giro (:stale_backup), le foto già cancellate restano cancellate;
//  4. per ogni foto, nell'ordine dell'id: i lucchetti dei media (media.Pulizia.ConLucchettiESvuota, l'ordine del giro e
//     del backup) e una transazione immediata che ricontrolla tutto (delete_transaction/3, current/1): la foto c'è
//     ancora, della stessa busta e con lo stesso file; la busta ancora chiusa, fuori dal cestino, con l'età; le soglie
//     rilette (non rovinate); l'orologio; la soglia del backup riletta e la prova ancora valida (ProvaBackup.AncoraValida).
//     Poi via la riga, il file in coda (media.Accoda), repair.photo_retention_deleted. Dopo il commit, con i lucchetti
//     ancora presi, la coda si svuota (drain_after/3): un suo errore non disfa la cancellazione.
//
// Le firme della consegna, le foto delle vendite e i documenti non si toccano: il giro guarda solo foto_buste. Un file
// usato anche da un'altra riga (un'altra busta, una vendita) resta finché qualcuno lo usa (la coda, referenced?/1).

// Le righe d'audit della conservazione delle foto. L'attore è quello dei lavori di conservazione («retention»).
const (
	// azioneFotoConservataCancellata è la riga di ogni foto cancellata (repair.photo_retention_deleted).
	azioneFotoConservataCancellata = "repair.photo_retention_deleted"
	// AzioneCancellazioneFotoSospesa è l'avviso della D-130 (solo Go): la chiave della cancellazione salvata è rovinata
	// e il giro non cancella niente. La pagina /audit la mostra con MsgCancellazioneFotoSospesa (coordinatore, MEDIO
	// della revisione della 142).
	AzioneCancellazioneFotoSospesa = "photo_retention.deletion_skipped"
)

// MsgCancellazioneFotoSospesa è il testo dell'avviso della D-130 nel registro attività (nei dati della riga e nella
// colonna «Azione» di /audit). Lo standalone non ha il caso: testo approvato da Stefano (D-130, dubbio 1 della 142).
const MsgCancellazioneFotoSospesa = "Conservazione delle foto: il valore salvato di «Elimina dopo (mesi)» non è valido, " +
	"quindi oggi nessuna foto è stata cancellata. Apri Impostazioni → Foto e salva di nuovo."

// Gli avvisi della D-134 (slice 144b, solo Go): una foto che non si comprime perché il suo file manca o è rovinato, o
// perché il processo delle immagini la rifiuta, e un file orfano rovinato o sparito si saltano; il giro va avanti con gli
// altri e il registro attività riceve un avviso, al più uno al giorno del negozio per foto o per file. La pagina /audit li
// mostra con il loro testo, come l'avviso della D-130.
const (
	// AzioneCompressioneFotoSaltata: risorsa repair, id della busta, esito skipped; dati photo_id, storage_key, reason,
	// message.
	AzioneCompressioneFotoSaltata = "photo_retention.compression_skipped"
	// AzioneOrfanoSaltato: risorsa media_object, id la chiave del file, esito skipped; dati reason, message.
	AzioneOrfanoSaltato = "media.orphan_skipped"
)

// I testi degli avvisi della D-134, approvati da Stefano il 03/12/2026 (D-134).
const (
	MsgCompressioneFotoSaltata = "Conservazione delle foto: una foto di questa busta non si è potuta comprimere (il file " +
		"manca, è rovinato o non è una foto valida), quindi oggi è stata saltata e resta com'è. Si riprova domani; se " +
		"l'avviso torna, avvisa chi ti segue il programma."
	MsgOrfanoSaltato = "Conservazione delle foto: un file che nessuna busta usa più è rovinato o è sparito, quindi oggi " +
		"non è stato tolto. Si riprova domani; se l'avviso torna, avvisa chi ti segue il programma."
)

// L'avviso della D-135 (slice 144b-bis, solo Go): con l'archivio vuoto o il disco delle foto non montato quasi ogni file
// «manca». Invece di un avviso per foto (migliaia in un negozio vero) il giro si ferma senza toccare altro e il registro
// attività riceve un solo avviso, al più uno al giorno del negozio, quando la cartella dell'archivio non c'è o non ha
// nessun file con delle foto candidate (media_unavailable), o quando i file mancanti non ancora noti superano la soglia
// (troppiMancanti, too_many_missing_files). Il giorno vale fatto: il giro riprova da capo il giorno dopo.
const (
	// AzioneArchivioFotoMancante: risorsa photo_retention, id «media», esito skipped; dati reason (media_unavailable o
	// too_many_missing_files), missing_files, expected_files, message e, solo con too_many_missing_files, missing_keys
	// (le chiavi mancanti in ordine, che dal giorno dopo sono «note come perse»).
	AzioneArchivioFotoMancante = "photo_retention.media_missing"
	// MsgArchivioFotoMancante è il testo dell'avviso, uno per tutti e due i motivi; approvato da Stefano il
	// 03/12/2026 (D-134).
	MsgArchivioFotoMancante = "Conservazione delle foto: mancano molti file delle foto, come se l'archivio fosse vuoto o " +
		"il disco delle foto non fosse collegato, quindi oggi la conservazione si è fermata e le foto restano come sono. Si " +
		"riprova domani; controlla il disco e, se l'avviso torna, avvisa chi ti segue il programma."
)

// La soglia dei file mancanti (D-135): il giro si ferma quando i file mancanti sono almeno mancantiSempre, o almeno
// mancantiMinimi e almeno la metà dei file che il giro si aspetta di trovare (le chiavi delle foto candidate e i file
// orfani scelti). Qualche file tolto a mano resta sotto (un avviso per foto, come la 144b); un archivio vuoto o un disco
// non montato, dove mancano tutti, la supera già con cinque foto candidate.
const (
	mancantiMinimi = 5
	mancantiSempre = 50
)

// troppiMancanti dice se mancanti file mancanti su attesi superano la soglia della D-135.
func troppiMancanti(mancanti, attesi int) bool {
	return mancanti >= mancantiSempre || (mancanti >= mancantiMinimi && 2*mancanti >= attesi)
}

// contoMancanti sono i file mancanti di un giro (le chiavi, ognuna una volta) su quelli che il giro si aspetta di trovare.
// I file noti come persi (fileNotiPersi) non contano né fra i mancanti né fra gli attesi: la soglia si calcola sui file
// non noti, così cinque file persi davvero non fermano il giro ogni giorno (D-135 aggiornata, seconda MEDIA della
// revisione). assente: la cartella dell'archivio non c'è o non ha nessun file, con delle foto candidate; tutte sono le
// chiavi delle foto candidate, noti compresi.
type contoMancanti struct {
	attesi, tutte  int
	mancanti, noti map[string]bool
	assente        bool
	// campione e campioneMancanti: le foto del campione sparso e quante mancano, quando è il campione che ferma il giro.
	campione, campioneMancanti int
}

// aggiungi conta il file mancante k (se non è noto come perso) e dice se adesso il giro va fermato.
func (c *contoMancanti) aggiungi(k string) bool {
	if !c.noti[k] {
		c.mancanti[k] = true
	}
	return c.troppi()
}

func (c *contoMancanti) troppi() bool { return c.assente || troppiMancanti(len(c.mancanti), c.attesi) }

// fermo è il giro fermato con questo conto.
func (c *contoMancanti) fermo() *archivioMancante {
	if c.assente {
		return &archivioMancante{assente: true, mancanti: c.tutte, attesi: c.tutte, campione: c.campione, campioneMancanti: c.campioneMancanti}
	}
	chiavi := make([]string, 0, len(c.mancanti))
	for k := range c.mancanti {
		chiavi = append(chiavi, k)
	}
	slices.Sort(chiavi)
	return &archivioMancante{mancanti: len(chiavi), attesi: c.attesi, chiavi: chiavi}
}

// archivioMancante è il giro fermato dalla D-135: non esce mai da GiroConservazioneFoto (il giro scrive l'avviso e finisce
// senza errore).
type archivioMancante struct {
	mancanti, attesi           int
	assente                    bool
	chiavi                     []string
	campione, campioneMancanti int
}

func (e *archivioMancante) Error() string {
	return fmt.Sprintf("buste: conservazione delle foto: %d file mancanti su %d", e.mancanti, e.attesi)
}

// dati sono i dati dell'avviso sull'archivio.
func (e *archivioMancante) dati() map[string]any {
	d := map[string]any{"reason": "too_many_missing_files", "missing_files": e.mancanti, "expected_files": e.attesi,
		"message": MsgArchivioFotoMancante}
	if e.assente {
		d["reason"] = "media_unavailable"
		if e.campione > 0 {
			d["sample_missing"], d["sample_size"] = e.campioneMancanti, e.campione
		}
	} else {
		d["missing_keys"] = e.chiavi
	}
	return d
}

// motivoImmagineRifiutata è il reason dell'avviso di una foto che il processo delle immagini rifiuta o che non è una
// foto di un formato riconosciuto.
const motivoImmagineRifiutata = "image_rejected"

// sqlFotoDaConservare sono le foto candidate (photo_candidates/0), in ordine di id: buste chiuse, fuori dal cestino, con
// l'orologio della conservazione.
const sqlFotoDaConservare = `SELECT f.id, f.busta_id, f.chiave, f.aggiornato_il, b.aggiornato_il, b.conservazione_iniziata_il,
	f.compressa_il IS NOT NULL
	FROM foto_buste f JOIN buste b ON b.id = f.busta_id
	WHERE b.cancellata_il IS NULL AND b.stato IN ` + statiChiusiSQL + ` AND b.conservazione_iniziata_il IS NOT NULL
	ORDER BY f.id`

// sqlFotoConservataAdesso rilegge la foto e la sua busta nella transazione (current/1): la busta fuori dal cestino.
const sqlFotoConservataAdesso = `SELECT f.busta_id, f.posizione, f.chiave, f.byte, f.aggiornato_il, f.compressa_il IS NOT NULL,
	b.stato, b.aggiornato_il, b.conservazione_iniziata_il
	FROM foto_buste f JOIN buste b ON b.id = f.busta_id
	WHERE f.id = ? AND b.cancellata_il IS NULL`

// fotoConservata è una foto come la vede il giro: gli istanti come sono scritti nel database.
type fotoConservata struct {
	id, busta int64
	chiave    string
	// aggiornataFoto, aggiornataBusta e iniziata: foto_buste.aggiornato_il, buste.aggiornato_il e
	// buste.conservazione_iniziata_il.
	aggiornataFoto, aggiornataBusta, iniziata time.Time
	// compressa: foto_buste.compressa_il non è NULL (retention_compressed_at, anche importato dallo standalone).
	compressa bool
	// azione è quello che il giro fa della foto (action/3).
	azione azioneFoto
}

// azioneFoto è il risultato di action/3 dello standalone per una foto.
type azioneFoto int

const (
	nessunaAzione azioneFoto = iota
	azioneCancella
	azioneComprimi
)

// sogliePerGiro sono le soglie che il giro usa: i mesi e quali azioni si fanno.
type sogliePerGiro struct {
	comprimiDopo, eliminaDopo int64
	// cancella è false con la chiave della cancellazione rovinata (D-130); comprimi è false senza il compressore.
	cancella, comprimi bool
}

// azioneConservazione è action/3 dello standalone: con l'età della cancellazione si cancella; altrimenti una foto non
// ancora compressa con l'età della compressione si comprime. Con la cancellazione sospesa (D-130) resta solo la
// compressione, anche per una foto che avrebbe l'età della cancellazione (dubbio 2 della 143).
func azioneConservazione(iniziata, riferimento time.Time, compressa bool, s sogliePerGiro) azioneFoto {
	if s.cancella && abbastanzaVecchia(iniziata, riferimento, s.eliminaDopo) {
		return azioneCancella
	}
	if s.comprimi && !compressa && abbastanzaVecchia(iniziata, riferimento, s.comprimiDopo) {
		return azioneComprimi
	}
	return nessunaAzione
}

// leggiSogliePerGiro legge le soglie del giro su q (la lettura, o la transazione che ricontrolla): quelle dello standalone
// (LeggiConservazioneFoto) con il segnale della D-130. Con la chiave della cancellazione rovinata la compressione va
// avanti (D-130: lo stop vale solo per la cancellazione) con il più tardo fra la soglia dello standalone e la chiave
// della compressione letta da sola (la sua base se rovinata o non salvata): con la coppia non valida lo standalone
// tornerebbe a 12 anche se il titolare ha salvato, per esempio, 18 (dubbio 1 della 143: nel frattempo non si comprime
// mai prima di quello che una delle due letture dice).
func (b *Buste) leggiSogliePerGiro(ctx context.Context, q lettore) (ConservazioneFoto, sogliePerGiro, bool, error) {
	c, rovinata, err := LeggiConservazioneFotoPerCancellare(ctx, q)
	if err != nil {
		return ConservazioneFoto{}, sogliePerGiro{}, false, err
	}
	s := sogliePerGiro{comprimiDopo: c.ComprimiDopo, eliminaDopo: c.EliminaDopo, cancella: !rovinata, comprimi: b.compressore != nil}
	if rovinata {
		sola, err := mesiFotoDa(ctx, q, ChiaveMesiComprimiFoto, MesiComprimiFotoBase)
		if err != nil {
			return ConservazioneFoto{}, sogliePerGiro{}, false, err
		}
		s.comprimiDopo = max(s.comprimiDopo, sola)
	}
	return c, s, rovinata, nil
}

// LeggiConservazioneFotoPerCancellare è LeggiConservazioneFoto (le soglie come le legge lo standalone, e come le mostra
// la pagina) più il segnale della D-130: rovinata dice che la chiave della cancellazione è salvata ma le soglie non la
// leggono com'è scritta (non un intero, fuori da 1–120, o la coppia non valida che fa tornare tutte e due le basi).
// Allora la cancellazione non si fa. La chiave non salvata non è rovinata: vale la base (24) e si cancella.
func LeggiConservazioneFotoPerCancellare(ctx context.Context, q lettore) (c ConservazioneFoto, rovinata bool, err error) {
	if c, err = LeggiConservazioneFoto(ctx, q); err != nil {
		return ConservazioneFoto{}, false, err
	}
	v, salvata, err := leggiImpostazione(ctx, q, ChiaveMesiEliminaFoto)
	if err != nil {
		return ConservazioneFoto{}, false, err
	}
	if !salvata {
		return c, false, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < MesiFotoMin || n > MesiFotoMax {
		return c, true, nil
	}
	// La coppia: la compressione com'è letta da sola (la sua base se è rovinata o non salvata) deve stare sotto.
	comprimi, err := mesiFotoDa(ctx, q, ChiaveMesiComprimiFoto, MesiComprimiFotoBase)
	if err != nil {
		return ConservazioneFoto{}, false, err
	}
	if n <= comprimi || n != c.EliminaDopo {
		return c, true, nil
	}
	return c, false, nil
}

// aggiungiMesi è add_months/2: la data più mesi; il giorno che non c'è nel mese di arrivo diventa l'ultimo del mese.
func aggiungiMesi(d clock.Data, mesi int64) clock.Data {
	indice := int64(d.Anno)*12 + int64(d.Mese) - 1 + mesi
	anno, mese := int(indice/12), time.Month(indice%12+1)
	giorno := d.Giorno
	if ultimo := time.Date(anno, mese+1, 0, 12, 0, 0, 0, time.UTC).Day(); giorno > ultimo {
		giorno = ultimo
	}
	return clock.Data{Anno: anno, Mese: mese, Giorno: giorno}
}

// abbastanzaVecchia è old_enough?/3: il giorno del negozio dell'inizio più mesi è arrivato al giorno di riferimento.
func abbastanzaVecchia(iniziata, riferimento time.Time, mesi int64) bool {
	return aggiungiMesi(clock.DataDi(iniziata), mesi).Sub(clock.DataDi(riferimento)) <= 0
}

// riferimentoConservazione è il giorno di riferimento dell'età (D-110): ok false se l'orologio del negozio è andato
// avanti oltre audit.MargineOrologio rispetto all'evento d'audit più recente (le righe di questo lavoro non contano);
// altrimenti il minimo fra adesso e quell'evento (D-110 punto 3).
func riferimentoConservazione(ctx context.Context, q db.Interrogatore, adesso time.Time) (time.Time, bool, error) {
	recente, avanti, err := audit.OrologioAvanti(ctx, q, adesso, azioneFotoConservataCancellata, AzioneCancellazioneFotoSospesa,
		azioneFotoConservataCompressa, azioneOrfanoInCoda, AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato, AzioneArchivioFotoMancante)
	if err != nil || avanti {
		return time.Time{}, false, err
	}
	if !recente.IsZero() && recente.Before(adesso) {
		return recente, true, nil
	}
	return adesso, true, nil
}

// sogliaFoto è latest/1 della foto (l'ultima modifica della foto e della busta, l'inizio della conservazione) e
// dell'import (D-128): il backup che la cancella va catturato strettamente dopo.
func sogliaFoto(f fotoConservata, importato time.Time) time.Time {
	s := f.aggiornataFoto
	for _, t := range []time.Time{f.aggiornataBusta, f.iniziata, importato} {
		if t.After(s) {
			s = t
		}
	}
	return s
}

// istanteImport è db.IstanteImport con lo zero se il database non viene da un import; un errore è un «no».
func istanteImport(ctx context.Context, q db.Interrogatore) (time.Time, error) {
	t, ok, err := db.IstanteImport(ctx, q)
	if err != nil {
		return time.Time{}, errors.Join(ErrBackupNonVerificabile, err)
	}
	if !ok {
		return time.Time{}, nil
	}
	return t, nil
}

// leggiIstanti legge gli istanti scritti nell'ordine dei puntatori; uno illeggibile è un errore.
func leggiIstanti(scritti []string, in ...*time.Time) error {
	for i, s := range scritti {
		t, err := time.Parse(db.FormatoIstante, s)
		if err != nil {
			return fmt.Errorf("buste: conservazione delle foto: istante illeggibile: %w", err)
		}
		*in[i] = t
	}
	return nil
}

// avvisoGiaOggi dice se un avviso del giro (azione, sulla risorsa risorsa con l'id id; con foto diverso da 0, della foto
// foto) è già nel registro per il giorno del negozio di adesso: al più uno al giorno anche quando il giro, dopo
// l'avviso, esce con un errore e la pulizia lo riprova ogni minuto (revisione della 143 per l'avviso della D-130, che è
// sempre su photo_retention «config»; slice 144b per quelli della D-134, uno per foto o per file). Conta solo una riga
// scritta dentro il giorno del negozio di adesso (dalla sua mezzanotte di Roma alla successiva), non l'ultima in
// assoluto: una riga scritta «nel futuro» con l'orologio avanti, poi tornato indietro, non vale per oggi e non fa
// riscrivere l'avviso a ogni giro (D-135, slice 144b-bis).
func avvisoGiaOggi(ctx context.Context, q db.Interrogatore, adesso time.Time, azione, risorsa, id string, foto int64) (bool, error) {
	oggi := clock.DataDi(adesso)
	domani := time.Date(oggi.Anno, oggi.Mese, oggi.Giorno+1, 0, 0, 0, 0, clock.Roma).UTC()
	var fatto bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM eventi_audit WHERE risorsa = ?1 AND id_risorsa = ?2 AND azione = ?3
		AND (?4 = 0 OR json_extract(dati, '$.photo_id') = ?4) AND creato_il >= ?5 AND creato_il < ?6)`, risorsa, id, azione, foto,
		oggi.Inizio().Format(db.FormatoIstante), domani.Format(db.FormatoIstante)).Scan(&fatto)
	return fatto, err
}

// saltata è una foto o un file orfano che il giro salta (D-134, slice 144b): il file manca o è rovinato
// (media.GuastoDelFile), o il processo delle immagini rifiuta la foto. Non esce mai da GiroConservazioneFoto: il giro
// scrive l'avviso (avvisaSaltata) e va avanti.
type saltata struct{ motivo string }

func (s *saltata) Error() string {
	return "buste: conservazione delle foto: saltata (" + s.motivo + ")"
}

// avvisaSaltata scrive l'avviso della D-134 (azione sulla risorsa risorsa con l'id id; foto è l'id della foto, 0 per un
// file orfano), se oggi (giorno del negozio) non c'è già per la stessa foto o lo stesso file. Un suo errore è un errore
// del database e ferma il giro.
func (b *Buste) avvisaSaltata(ctx context.Context, azione, risorsa, id string, foto int64, dati map[string]any) error {
	adesso, _ := b.adesso()
	fatto, err := avvisoGiaOggi(ctx, b.d.Lettura, adesso, azione, risorsa, id, foto)
	if err != nil || fatto {
		return err
	}
	return b.reg.Registra(ctx, audit.Contesto{Attore: attoreScadenza}, azione, risorsa, id, "skipped", dati)
}

// mancantiInPartenza è il conto della D-135 prima di toccare qualcosa: i file che il giro si aspetta di trovare sono le
// chiavi delle foto candidate, da cancellare (che non leggono il file) e da comprimere, tolte quelle note come perse, e i
// file orfani scelti; mancano quelli delle foto che media.Archivio.Manca dice assenti (solo Lstat, con la cartella
// dell'archivio presente). Con delle foto candidate e l'archivio non disponibile (media.Archivio.Disponibile: la
// cartella non c'è, anche un link a un disco non montato, o non ha nessun file) il conto è «assente» e il giro si ferma
// anche sotto la soglia: non è colpa di nessun file. Un errore di Disponibile (la cartella che è un file, permessi, disco)
// non decide niente: il giro va avanti come nella 144b e si ferma dove quell'errore lo ferma, con il suo genere. Un errore
// nel leggere gli avvisi passati è un errore del database.
func (b *Buste) mancantiInPartenza(ctx context.Context, adesso time.Time, candidate []fotoConservata, orfani []media.Oggetto) (*contoMancanti, error) {
	noti, err := fileNotiPersi(ctx, b.d.Lettura, adesso)
	if err != nil {
		return nil, err
	}
	a := b.pulizia.Archivio()
	chiavi := map[string]bool{}
	c := &contoMancanti{mancanti: map[string]bool{}, noti: noti}
	for _, f := range candidate {
		if chiavi[f.chiave] {
			continue
		}
		chiavi[f.chiave] = true
		if noti[f.chiave] {
			continue
		}
		c.attesi++
		if a.Manca(f.chiave) {
			c.mancanti[f.chiave] = true
		}
	}
	c.attesi += len(orfani) // un file orfano scelto c'è: non è mai «perso»
	c.tutte = len(chiavi)
	if len(candidate) == 0 {
		return c, nil
	}
	if disponibile, err := a.Disponibile(); err == nil && !disponibile {
		c.assente = true
		return c, nil
	}
	// Il campione sparso (D-135 aggiornata, terza parte): con il disco staccato le foto nuove finiscono nel punto di
	// montaggio vuoto, quindi la cartella non è vuota; le foto vecchie, fuori dalle candidate, mancano lo stesso.
	escluse := make([]int64, len(candidate))
	for i, f := range candidate {
		escluse[i] = f.id
	}
	campione, err := campioneSparso(ctx, b.d.Lettura, adesso, escluse)
	if err != nil {
		return nil, err
	}
	for _, k := range campione {
		if a.Manca(k) {
			c.campioneMancanti++
		}
	}
	if campioneGiu(c.campioneMancanti, len(campione)) {
		c.assente, c.campione = true, len(campione)
	}
	return c, nil
}

// Il campione sparso della D-135 aggiornata (terza parte, ALTA della seconda revisione). Con il disco delle foto staccato
// il programma continua a salvare le foto nuove nel punto di montaggio vuoto (media.Archivio.Salva crea la cartella se
// manca): la cartella non è vuota e Disponibile dice «sì». Le foto vecchie però mancano tutte. Il conto in partenza
// guarda allora campioneFoto foto non candidate distribuite su tutta la storia dell'archivio (in ordine di id, la prima di
// ogni ventesimo), senza quelle caricate negli ultimi campioneGiorniEsclusi giorni del negozio: con il disco staccato da
// qualche giorno le ultime foto stanno proprio nel punto di montaggio e risulterebbero presenti. Se del campione ne manca
// più della metà, con almeno campioneMinimo, l'archivio è giù (media_unavailable, nessuna chiave resa nota).
//   - 7 giorni: un distacco si vede al più tardi il giorno dopo (il primo giro con le foto vecchie mancanti si ferma) e
//     una settimana copre un fine settimana o una chiusura lunga senza giri; anche oltre, le foto nuove sono una piccola
//     parte di una storia di anni, e con 20 foto sparse ne servono 10 presenti per non fermarsi.
//   - 20 foto: 20 Lstat a giro, niente; abbastanza per la metà con almeno 5 anche con qualche file perso davvero (il
//     campione di un archivio sano ha al più qualche mancante, sotto la metà).
//   - Poche foto in archivio: con meno di 5 foto vecchie non candidate il campione non decide mai (non può arrivare a 5
//     mancanti) e restano le altre regole: cartella vuota o assente, soglia sui file non noti.
const (
	campioneFoto          = 20
	campioneGiorniEsclusi = 7
	campioneMinimo        = 5
)

// campioneGiu dice se mancanti foto del campione di n mancano troppo: più della metà, con almeno campioneMinimo.
func campioneGiu(mancanti, n int) bool {
	return mancanti >= campioneMinimo && 2*mancanti > n
}

// campioneSparso sono le chiavi del campione: fra le foto (foto_buste) caricate prima della mezzanotte di Roma di
// campioneGiorniEsclusi giorni prima di adesso e fuori da escluse (gli id delle candidate), in ordine di id, la prima di
// ognuna delle campioneFoto parti uguali; con meno foto, tutte. Deterministico. Un errore è del database.
func campioneSparso(ctx context.Context, q *sql.DB, adesso time.Time, escluse []int64) ([]string, error) {
	oggi := clock.DataDi(adesso)
	limite := time.Date(oggi.Anno, oggi.Mese, oggi.Giorno-campioneGiorniEsclusi, 0, 0, 0, 0, clock.Roma).UTC()
	if escluse == nil {
		escluse = []int64{} // «null» in JSON farebbe NOT IN (NULL): nessuna foto
	}
	id, err := json.Marshal(escluse)
	if err != nil {
		return nil, err
	}
	rr, err := q.QueryContext(ctx, `WITH e AS (SELECT chiave, row_number() OVER (ORDER BY id) - 1 AS r, count(*) OVER () AS n
			FROM foto_buste WHERE creato_il < ?1 AND id NOT IN (SELECT value FROM json_each(?2)))
		SELECT chiave FROM e WHERE r = 0 OR (r * ?3) / n != ((r - 1) * ?3) / n ORDER BY r`,
		limite.Format(db.FormatoIstante), string(id), campioneFoto)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	var v []string
	for rr.Next() {
		var k string
		if err := rr.Scan(&k); err != nil {
			return nil, err
		}
		v = append(v, k)
	}
	return v, rr.Err()
}

// fileNotiPersi sono le chiavi dei file «noti come persi» (D-135 aggiornata): quelle con un avviso
// photo_retention.compression_skipped o media.orphan_skipped con il motivo file_missing, o elencate in missing_keys di un
// avviso sull'archivio too_many_missing_files (mai media_unavailable), scritti negli ultimi notiGiorni giorni del negozio
// prima di oggi (dalla mezzanotte di Roma di notiGiorni giorni fa a quella di oggi).
func fileNotiPersi(ctx context.Context, q *sql.DB, adesso time.Time) (map[string]bool, error) {
	d := clock.DataDi(adesso)
	oggi := d.Inizio().Format(db.FormatoIstante)
	dal := time.Date(d.Anno, d.Mese, d.Giorno-notiGiorni, 0, 0, 0, 0, clock.Roma).UTC().Format(db.FormatoIstante)
	rr, err := q.QueryContext(ctx, `SELECT json_extract(dati, '$.storage_key') FROM eventi_audit
			WHERE azione = ?1 AND creato_il >= ?5 AND creato_il < ?4 AND json_extract(dati, '$.reason') = 'file_missing'
		UNION SELECT id_risorsa FROM eventi_audit
			WHERE azione = ?2 AND creato_il >= ?5 AND creato_il < ?4 AND json_extract(dati, '$.reason') = 'file_missing'
		UNION SELECT j.value FROM eventi_audit e, json_each(e.dati, '$.missing_keys') j
			WHERE e.azione = ?3 AND e.creato_il >= ?5 AND e.creato_il < ?4
			AND json_extract(e.dati, '$.reason') = 'too_many_missing_files'`,
		AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato, AzioneArchivioFotoMancante, oggi, dal)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	noti := map[string]bool{}
	for rr.Next() {
		var k sql.NullString
		if err := rr.Scan(&k); err != nil {
			return nil, err
		}
		if k.Valid {
			noti[k.String] = true
		}
	}
	return noti, rr.Err()
}

// notiGiorni è la finestra dei file noti come persi (D-135 aggiornata, terza parte): un file noto che manca ancora riceve
// un avviso per foto ogni giorno in cui il giro lavora, quindi resta noto finché manca; la finestra limita la lettura del
// registro (con anni di righe) e fa scadere le chiavi di un vecchio avviso sull'archivio. Se il giro resta fermo per più
// di notiGiorni giorni (archivio giù, nessun avviso per foto), i file tornano «non noti» e la soglia si rifà su di loro.
const notiGiorni = 30

// fotoDaConservare sono le candidate con un'azione al giorno riferimento (photo_candidates/0 e action/3), nell'ordine
// dell'id.
func (b *Buste) fotoDaConservare(ctx context.Context, riferimento time.Time, s sogliePerGiro) ([]fotoConservata, error) {
	rr, err := b.d.Lettura.QueryContext(ctx, sqlFotoDaConservare)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rr.Close() }()
	var v []fotoConservata
	for rr.Next() {
		var (
			f                   fotoConservata
			foto, busta, inizio string
		)
		if err := rr.Scan(&f.id, &f.busta, &f.chiave, &foto, &busta, &inizio, &f.compressa); err != nil {
			return nil, err
		}
		if err := leggiIstanti([]string{foto, busta, inizio}, &f.aggiornataFoto, &f.aggiornataBusta, &f.iniziata); err != nil {
			return nil, err
		}
		if f.azione = azioneConservazione(f.iniziata, riferimento, f.compressa, s); f.azione != nessunaAzione {
			v = append(v, f)
		}
	}
	return v, rr.Err()
}

// GiroConservazioneFoto è PhotoRetention.run/1 per la cancellazione, la compressione e i file orfani (vedi il commento in
// cima al file e quello di conservazione_foto_orfani.go): dice quante foto ha cancellato o compresso più quanti orfani ha
// messo in coda. nil vuol dire che il giro è finito anche se saltato (orologio avanti,
// blocco dopo l'import, troppi file mancanti, niente da fare): la pulizia segna il giorno. Un errore (nessun backup buono, una foto più recente
// del backup, una compressione non riuscita, un file orfano più recente del backup o guasto, un guasto) lascia il giorno
// da rifare; le foto già cancellate o compresse e gli orfani già in coda in questo giro restano così.
//
// L'errore è sempre un *ErroreConservazioneFoto, con il genere per il registro della pulizia (mai il testo).
func (b *Buste) GiroConservazioneFoto(ctx context.Context) (int64, error) {
	n, err := b.giroConservazioneFoto(ctx)
	if err != nil {
		return n, &ErroreConservazioneFoto{genere: genereConservazione(err), err: err}
	}
	return n, nil
}

// ErroreConservazioneFoto è un errore del giro della conservazione delle foto con il suo genere (Genere), che la pulizia
// scrive nel registro al posto del testo: niente percorsi né chiavi.
type ErroreConservazioneFoto struct {
	genere string
	err    error
}

func (e *ErroreConservazioneFoto) Error() string { return e.err.Error() }
func (e *ErroreConservazioneFoto) Unwrap() error { return e.err }

// Genere è il tipo dell'errore per il registro: senza_backup, backup_precedente, backup_non_verificabile, coda_media,
// compressione (slice 143), archivio (i file orfani, slice 144), database.
func (e *ErroreConservazioneFoto) Genere() string { return e.genere }

func genereConservazione(err error) string {
	switch {
	case errors.Is(err, ErrSenzaCodaMedia):
		return "coda_media"
	case errors.Is(err, ErrSenzaBackupVerificato):
		return "senza_backup"
	case errors.Is(err, ErrBackupPrecedente):
		return "backup_precedente"
	case errors.Is(err, ErrBackupNonVerificabile):
		return "backup_non_verificabile"
	case errors.Is(err, ErrCompressioneFoto):
		return "compressione"
	case errors.Is(err, ErrArchivioOrfani):
		return "archivio"
	}
	return "database"
}

func (b *Buste) giroConservazioneFoto(ctx context.Context) (int64, error) {
	if b.pulizia == nil || (b.archivio != nil && b.archivio != b.pulizia.Archivio()) {
		return 0, ErrSenzaCodaMedia
	}
	adesso, _ := b.adesso()
	riferimento, ok, err := riferimentoConservazione(ctx, b.d.Lettura, adesso)
	if err != nil || !ok {
		return 0, err
	}
	// Il ricontrollo dell'archivio del backup dopo un import può leggere qualche GB: prima di tutto il resto.
	if err := db.PreparaBloccoImport(ctx, b.d.Lettura); err != nil {
		return 0, err
	}
	if bloccata, err := db.BloccatoDopoImport(ctx, b.d.Lettura); err != nil || bloccata {
		return 0, err
	}
	_, soglie, rovinata, err := b.leggiSogliePerGiro(ctx, b.d.Lettura)
	if err != nil {
		return 0, err
	}
	if rovinata {
		fatto, err := avvisoGiaOggi(ctx, b.d.Lettura, adesso, AzioneCancellazioneFotoSospesa, "photo_retention", "config", 0)
		if err != nil {
			return 0, err
		}
		if !fatto {
			if err := b.reg.Registra(ctx, audit.Contesto{Attore: attoreScadenza}, AzioneCancellazioneFotoSospesa, "photo_retention", "config",
				"skipped", map[string]any{"reason": "invalid_delete_after_months", "message": MsgCancellazioneFotoSospesa}); err != nil {
				return 0, err
			}
		}
	}
	// I file orfani si scelgono prima delle foto (orphan_candidates/0 prima di process_photos/5, slice 144); con la chiave
	// della cancellazione rovinata non si scelgono e non vanno in coda (dubbio 1 della 144: nel dubbio, niente in coda).
	var orfani []media.Oggetto
	if !rovinata {
		if orfani, err = b.candidateOrfane(ctx); err != nil {
			return 0, err
		}
	}
	candidate, err := b.fotoDaConservare(ctx, riferimento, soglie)
	if err != nil {
		return 0, err
	}
	// D-135: troppi file mancanti già prima di cominciare (archivio vuoto, disco delle foto non montato) fermano il giro
	// prima di qualunque cancellazione, anche di quelle che non leggono il file, e prima della prova del backup.
	mancanti, err := b.mancantiInPartenza(ctx, adesso, candidate, orfani)
	if err != nil {
		return 0, err
	}
	var toccate, n int64
	if mancanti.troppi() {
		err = mancanti.fermo()
	} else {
		var prova *db.ProvaBackup
		toccate, prova, err = b.fotoInConservazione(ctx, candidate, mancanti)
		if err == nil {
			n, err = b.orfaniInCoda(ctx, orfani, prova, mancanti)
		}
	}
	// D-135: il giro fermato per i file mancanti (prima di cominciare, o durante, alla foto o al file che supera la soglia)
	// scrive un solo avviso, al più uno al giorno, e finisce senza errore: si riprova da capo domani.
	if am, ok := errors.AsType[*archivioMancante](err); ok {
		err = b.avvisaSaltata(ctx, AzioneArchivioFotoMancante, "photo_retention", "media", 0, am.dati())
	}
	return toccate + n, err
}

// fotoInConservazione è process_photos/5: cancella o comprime le foto candidate (fotoDaConservare), nell'ordine dell'id,
// e dice quante, con la prova del backup usata (nil se non ce n'erano). mancanti è il conto della D-135: una foto saltata
// perché il suo file manca lo aumenta, e quella che supera la soglia ferma il giro (*archivioMancante) al posto del suo
// avviso.
func (b *Buste) fotoInConservazione(ctx context.Context, candidate []fotoConservata, mancanti *contoMancanti) (int64, *db.ProvaBackup, error) {
	if len(candidate) == 0 {
		return 0, nil, nil
	}
	importato, err := istanteImport(ctx, b.d.Lettura)
	if err != nil {
		return 0, nil, err
	}
	minima := sogliaFoto(candidate[0], importato)
	for _, f := range candidate[1:] {
		if s := sogliaFoto(f, importato); s.Before(minima) {
			minima = s
		}
	}
	// Fuori da transazioni e lucchetti: rilegge tutto l'archivio, una volta per giro.
	prova, esito, err := db.ProvaBackupDopo(ctx, b.d.Lettura, minima)
	if err := rifiutoProva(esito, err); err != nil {
		return 0, nil, err
	}
	var toccate int64
	for _, f := range candidate {
		if !prova.CatturatoIl.After(sogliaFoto(f, importato)) {
			return toccate, nil, fmt.Errorf("%w: foto %d", ErrBackupPrecedente, f.id)
		}
		if b.primaDellaFotoConservata != nil {
			b.primaDellaFotoConservata(f.id)
		}
		var fatta bool
		if f.azione == azioneComprimi {
			fatta, err = b.comprimiFotoConservata(ctx, f, prova)
		} else {
			_, err = b.pulizia.ConLucchettiESvuota(ctx, func() error {
				var err error
				fatta, err = b.cancellaFotoConservata(ctx, f, prova)
				return err
			})
		}
		// D-134: la foto il cui file manca o è rovinato, o che il processo delle immagini rifiuta, si salta con un avviso;
		// la riga resta com'è e il giro va avanti. Un errore nello scrivere l'avviso ferma il giro.
		var s *saltata
		if errors.As(err, &s) && s.motivo == media.GuastoMancante && mancanti.aggiungi(f.chiave) {
			return toccate, nil, mancanti.fermo()
		}
		if errors.As(err, &s) {
			err = b.avvisaSaltata(ctx, AzioneCompressioneFotoSaltata, "repair", strconv.FormatInt(f.busta, 10), f.id, map[string]any{
				"photo_id": f.id, "storage_key": f.chiave, "reason": s.motivo, "message": MsgCompressioneFotoSaltata})
		}
		if err != nil {
			return toccate, nil, err
		}
		if fatta {
			toccate++
		}
	}
	return toccate, &prova, nil
}

// cancellaFotoConservata è delete_transaction/3: ricontrolla e cancella una foto, tutto o niente. fatta false (senza
// errore) è :skipped: la foto o la busta sono cambiate e non hanno più l'età, o le soglie sono rovinate, o l'orologio
// è andato avanti. Un backup che non vale più per la foto è un errore (:stale_backup) che ferma il giro.
func (b *Buste) cancellaFotoConservata(ctx context.Context, f fotoConservata, prova db.ProvaBackup) (fatta bool, _ error) {
	tx, err := b.d.Scrittura.BeginTx(ctx, nil) // immediate (_txlock del DSN)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	adesso, _ := b.adesso()
	riferimento, ok, err := riferimentoConservazione(ctx, tx, adesso)
	if err != nil || !ok {
		return false, err
	}
	soglie, rovinata, err := LeggiConservazioneFotoPerCancellare(ctx, tx)
	if err != nil || rovinata {
		return false, err
	}
	var (
		ora                 fotoConservata
		posizione, byteFoto int64
		stato               string
		foto, busta         string
		iniziata            sql.NullString
	)
	err = tx.QueryRowContext(ctx, sqlFotoConservataAdesso, f.id).
		Scan(&ora.busta, &posizione, &ora.chiave, &byteFoto, &foto, &ora.compressa, &stato, &busta, &iniziata)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if ora.busta != f.busta || ora.chiave != f.chiave || !iniziata.Valid || !slices.Contains(statiChiusi, stato) {
		return false, nil
	}
	if err := leggiIstanti([]string{foto, busta, iniziata.String}, &ora.aggiornataFoto, &ora.aggiornataBusta, &ora.iniziata); err != nil {
		return false, err
	}
	if !abbastanzaVecchia(ora.iniziata, riferimento, soglie.EliminaDopo) {
		return false, nil
	}
	importato, err := istanteImport(ctx, tx)
	if err != nil {
		return false, err
	}
	soglia := sogliaFoto(ora, importato)
	if !prova.CatturatoIl.After(soglia) {
		return false, fmt.Errorf("%w: foto %d cambiata dopo il backup", ErrBackupPrecedente, f.id)
	}
	if err := prova.AncoraValida(ctx, tx, soglia); err != nil {
		return false, errors.Join(ErrBackupNonVerificabile, err)
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM foto_buste WHERE id = ? AND busta_id = ? AND chiave = ?`, f.id, f.busta, f.chiave)
	if err != nil {
		return false, err
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	if err := media.Accoda(ctx, tx, []string{f.chiave}, adesso); err != nil {
		return false, err
	}
	dati := map[string]any{
		"photo_id":              f.id,
		"position":              posizione,
		"status":                stato,
		"retention_started_at":  iniziata.String,
		"compress_after_months": soglie.ComprimiDopo,
		"delete_after_months":   soglie.EliminaDopo,
		"previous_storage_key":  f.chiave,
		"byte_size":             byteFoto,
		"backup_sha256":         prova.SHA256,
		"backup_captured_at":    prova.CatturatoIl.UTC().Format(db.FormatoIstante),
	}
	if err := b.reg.Scrivi(ctx, tx, audit.Contesto{Attore: attoreScadenza}, azioneFotoConservataCancellata, "repair", f.busta, "ok", dati); err != nil {
		return false, err
	}
	if err := b.provaPrimaDelCommit(tx); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return true, nil
}
