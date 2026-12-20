package assist

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// La seconda serratura e la conferma degli indirizzi remoti (slice 201e-2, D-221; nota 8 di docs/domande-aperte.md),
// solo Go. Lo standalone controlla gli indirizzi solo al salvataggio della pagina; l'import copia le assist.ai.* e
// assist.stt.* così come sono, quindi un database sorgente ritoccato a mano può portare nel Go un indirizzo che la
// pagina non avrebbe accettato, o uno che il titolare non ha mai scelto in questa installazione. Allora, in uso
// (estrazione, prova, dettato, trascrizione e microfono), una famiglia vale non configurata (niente richieste, niente
// audit) se:
//   - (A) ha la chiave e un indirizzo http verso un'altra macchina (inChiaroAltrove), come la seconda serratura
//     dell'SMTP della 069: la conferma non la apre, serve https o un indirizzo di questa macchina;
//   - (B) l'indirizzo è remoto (non è di questa macchina: 127.0.0.1, localhost, ::1), http o https, e non è quello
//     confermato dal titolare in assist.<famiglia>.remoto_confermato (uguale a parte spazi ai bordi e a capo).
// La conferma la scrive «Salva» quando il titolare cambia l'indirizzo con uno remoto (nella stessa transazione), o il
// pulsante «Conferma l'indirizzo» della pagina (Conferma), con l'audit assist.remote_confirmed che nomina solo la
// famiglia. Le due chiavi sono solo del Go (importer.ChiaviSoloGo): un import non le porta.

// StatoRemoto è quello che la pagina dice dell'indirizzo salvato di una famiglia.
type StatoRemoto string

const (
	// RemotoNo: niente da dire (indirizzo vuoto, di questa macchina o remoto confermato).
	RemotoNo StatoRemoto = ""
	// RemotoDaConfermare: un indirizzo remoto che il titolare non ha confermato (B).
	RemotoDaConfermare StatoRemoto = "da_confermare"
	// RemotoInChiaro: la chiave andrebbe in chiaro a un'altra macchina (A).
	RemotoInChiaro StatoRemoto = "in_chiaro"
)

// Le chiavi della conferma delle due famiglie, in impostazioni.
const (
	ChiaveConfermaEstrazione   = "assist.ai.remoto_confermato"
	ChiaveConfermaTrascrizione = "assist.stt.remoto_confermato"
)

// ErrNienteDaConfermare: la conferma non scrive niente perché l'indirizzo salvato non è remoto, è già confermato, è
// bloccato dalla serratura A o non è quello che la pagina mostrava (un salvataggio nel frattempo).
var ErrNienteDaConfermare = errors.New("assist: nessun indirizzo remoto da confermare")

// ChiaveConferma è la chiave della conferma di una famiglia: «assist.<famiglia>.remoto_confermato».
func ChiaveConferma(famiglia string) string { return "assist." + famiglia + ".remoto_confermato" }

// remoto dice se l'indirizzo va a un'altra macchina: non vuoto e non di questa macchina (anche senza schema o senza
// host: un indirizzo così non l'ha scritto la pagina, e resta fuori finché il titolare non lo conferma).
func remoto(indirizzo string) bool {
	return trimElixir(indirizzo) != "" && !diQuestaMacchina(indirizzo)
}

// normaleIndirizzo è l'indirizzo come lo confrontano conferma e salvataggio: senza spazi ai bordi e senza gli a capo
// (\r, \n), anche in mezzo, che il browser toglie da una casella di una riga senza che chi scrive li veda. Così un
// indirizzo importato con un a capo, risalvato dalla pagina senza toccarlo, non risulta cambiato (e non si conferma).
func normaleIndirizzo(s string) string {
	return trimElixir(strings.NewReplacer("\r", "", "\n", "").Replace(s))
}

// leggiConferma è l'indirizzo confermato di una famiglia ("" se non c'è).
func leggiConferma(ctx context.Context, q db.Interrogatore, famiglia string) (string, error) {
	var v string
	err := q.QueryRowContext(ctx, `SELECT valore FROM impostazioni WHERE chiave = ?`, ChiaveConferma(famiglia)).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// statoRemotoDi è lo stato dell'indirizzo di una famiglia con la sua chiave: prima la serratura A, poi la conferma.
func statoRemotoDi(ctx context.Context, q db.Interrogatore, famiglia, indirizzo, chiave string) (StatoRemoto, error) {
	switch {
	case trimElixir(chiave) != "" && inChiaroAltrove(indirizzo):
		return RemotoInChiaro, nil
	case !remoto(indirizzo):
		return RemotoNo, nil
	}
	confermato, err := leggiConferma(ctx, q, famiglia)
	if err != nil {
		return RemotoNo, err
	}
	if normaleIndirizzo(confermato) != "" && normaleIndirizzo(confermato) == normaleIndirizzo(indirizzo) {
		return RemotoNo, nil
	}
	return RemotoDaConfermare, nil
}

// Conferma è il pulsante «Conferma l'indirizzo» della pagina: conferma l'indirizzo remoto salvato della famiglia, solo
// se è quello che la pagina mostrava (visto, a parte gli spazi ai bordi), se è remoto, non è già confermato e non è
// bloccato dalla serratura A; altrimenti ErrNienteDaConfermare e niente scritto. In una transazione la conferma e la
// riga assist.remote_confirmed con la sola famiglia, mai l'indirizzo.
func (i *Impostazioni) Conferma(ctx context.Context, famiglia, visto string, a audit.Contesto) error {
	if CampiDi(famiglia) == nil {
		return ErrFamiglia
	}
	tx, err := i.d.Scrittura.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // dopo il Commit non fa niente
	v, err := leggiFamiglia(ctx, tx, famiglia)
	if err != nil {
		return err
	}
	indirizzo := testoDi(v[campoIndirizzo])
	st, err := statoRemotoDi(ctx, tx, famiglia, indirizzo, testoDi(v[campoChiave]))
	if err != nil {
		return err
	}
	if st != RemotoDaConfermare || normaleIndirizzo(visto) != normaleIndirizzo(indirizzo) {
		return ErrNienteDaConfermare
	}
	if err := scriviConferma(ctx, tx, famiglia, indirizzo, i.o.Adesso().UTC().Format(db.FormatoIstante)); err != nil {
		return err
	}
	if err := i.reg.Scrivi(ctx, tx, a, "assist.remote_confirmed", "assist_provider", famiglia, "ok", map[string]any{"family": famiglia}); err != nil {
		return err
	}
	return tx.Commit()
}

// scriviConferma scrive (o riscrive) la conferma della famiglia nella transazione tx.
func scriviConferma(ctx context.Context, tx *sql.Tx, famiglia, indirizzo, ora string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES (?, ?, ?)
		ON CONFLICT (chiave) DO UPDATE SET valore = excluded.valore, aggiornata_il = excluded.aggiornata_il`, ChiaveConferma(famiglia), indirizzo, ora)
	return err
}

// confermaDelSalvataggio è la parte di «Salva» sulla conferma (nella sua transazione): solo con l'indirizzo cambiato,
// remoto lo conferma, altrimenti toglie la conferma vecchia. Con l'indirizzo invariato non tocca niente: risalvare il
// modulo con un indirizzo importato non lo conferma. «Cambiato» vuol dire diverso dopo normaleIndirizzo, la stessa
// forma con cui si decide se è confermato (non i valori grezzi: il browser toglie spazi e a capo).
func confermaDelSalvataggio(ctx context.Context, tx *sql.Tx, famiglia string, prima, dopo *string, ora string) error {
	if normaleIndirizzo(testoDi(prima)) == normaleIndirizzo(testoDi(dopo)) {
		return nil
	}
	if indirizzo := testoDi(dopo); remoto(indirizzo) {
		return scriviConferma(ctx, tx, famiglia, indirizzo, ora)
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM impostazioni WHERE chiave = ?`, ChiaveConferma(famiglia))
	return err
}
