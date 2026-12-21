package scambio

import (
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
)

// Formati dei nomi dei dati messi da parte (slice 216a, D-226): li riconosce la pulizia di serve (internal/pulizia),
// che li cancella dopo 90 giorni contati dalla data nel nome. Il codice del ritorno della 212 scrive il suo nome da sé
// (non si tocca): un test controlla che quel nome si legga con queste costanti.
const (
	// PrefissoDopo apre il nome del database della nuova messo da parte dal ritorno automatico (slice 212):
	// gestrip.db.dopo-<id>-<AAAAMMGGThhmmssZ> più, per i vicini, lo stesso suffisso (SuffissiVicini).
	PrefissoDopo = NomeDatabase + ".dopo-"
	// FormatoTimbroDopo è l'ora UTC nel nome dopo-… (formato di time).
	FormatoTimbroDopo = "20060102T150405Z"
	// FormatoTimbroMessiDaParte è l'ora UTC all'inizio del nome di CartellaMessiDaParte/<AAAAMMGG-hhmmss>-<id>
	// (torna-indietro, slice 214).
	FormatoTimbroMessiDaParte = "20060102-150405"
)

// SuffissiVicini sono i file che accompagnano un database SQLite e si spostano con lui (come accanto nel ritorno).
var SuffissiVicini = []string{"-wal", "-shm", "-journal"}

// LeggiNomeDopo legge un nome del ritorno della 212, gestrip.db.dopo-<id>-<timbro> con un suffisso facoltativo fra
// SuffissiVicini, in modo stretto: id valido, timbro che si rilegge uguale. Dà l'id, l'ora, il nome del database del
// gruppo (senza suffisso) e il suffisso.
func LeggiNomeDopo(nome string) (id string, quando time.Time, base, suffisso string, ok bool) {
	resto, ok := strings.CutPrefix(nome, PrefissoDopo)
	if !ok {
		return "", time.Time{}, "", "", false
	}
	for _, s := range SuffissiVicini {
		if r, tolto := strings.CutSuffix(resto, s); tolto {
			resto, suffisso = r, s
			break
		}
	}
	if len(resto) != aggiorna.LunghezzaId+1+len(FormatoTimbroDopo) || resto[aggiorna.LunghezzaId] != '-' {
		return "", time.Time{}, "", "", false
	}
	id, timbro := resto[:aggiorna.LunghezzaId], resto[aggiorna.LunghezzaId+1:]
	quando, ok = leggiTimbro(FormatoTimbroDopo, timbro)
	if !ok || !aggiorna.IdValido(id) {
		return "", time.Time{}, "", "", false
	}
	return id, quando, PrefissoDopo + resto, suffisso, true
}

// LeggiNomeMessiDaParte legge il nome di una cartella in CartellaMessiDaParte, <AAAAMMGG-hhmmss>-<id>, in modo
// stretto. Dà l'id e l'ora (UTC).
func LeggiNomeMessiDaParte(nome string) (id string, quando time.Time, ok bool) {
	n := len(FormatoTimbroMessiDaParte)
	if len(nome) != n+1+aggiorna.LunghezzaId || nome[n] != '-' {
		return "", time.Time{}, false
	}
	quando, ok = leggiTimbro(FormatoTimbroMessiDaParte, nome[:n])
	if !ok || !aggiorna.IdValido(nome[n+1:]) {
		return "", time.Time{}, false
	}
	return nome[n+1:], quando, true
}

// leggiTimbro legge un'ora UTC che, riscritta, deve dare gli stessi byte (niente forme alternative).
func leggiTimbro(formato, s string) (time.Time, bool) {
	t, err := time.ParseInLocation(formato, s, time.UTC)
	return t, err == nil && t.Format(formato) == s
}
