// Package buste è il nucleo di dominio della busta (T4.1), senza pagine: creazione con il cliente
// (RIP-H-30, 33, 34, 35, 38, 39), numerazione N/AA (RIP-H-31), prezzi a testo (RIP-H-36,
// RIP-S-05), consegna prevista (RIP-H-37, RIP-S-06), stati con la chiusura del lotto alla consegna
// (RIP-S-13), riapertura (RIP-S-14) e attesa del cliente (RIP-S-15). Copia Workshop e
// Workshop.Repair dello standalone (go-baseline) e, per il cliente, resolve_intake_customer/2 di
// WorkshopLive.
//
// I testi arrivano come li manda il modulo. Come il cast di Ecto, un testo vuoto o fatto di soli
// spazi vale «niente» (NULL); un testo scritto si salva com'è, spazi ai bordi compresi. I messaggi
// d'errore sono quelli dello standalone, parola per parola; quelli di Ecto come li mostra il suo
// catalogo italiano (priv/gettext/it/LC_MESSAGES/errors.po, slice 220): «Campo obbligatorio.»,
// «Valore non valido.».
package buste

import (
	"database/sql"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/firmeflask"
	"github.com/L0cutus/gestrip/internal/firmephoenix"
	"github.com/L0cutus/gestrip/internal/media"
)

// Buste lavora sulle buste del database.
type Buste struct {
	d   *db.DB
	o   clock.Orologio
	reg *audit.Registro
	// righeFoto sono le finestre delle righe d'audit delle foto pubbliche (D-122, foto_righe.go).
	righeFoto *righeFotoPubbliche
	// dopoLettura, solo nei test, gira in ApriScheda dopo la lettura della busta e prima dei segni
	// «letto»: quello che un'altra richiesta può fare in quel momento. nil fuori dai test.
	dopoLettura func()
	// nuovoGettone, solo nei test, sta al posto di gettone in NuovoLink: un token noto, per provare
	// che gli errori non lo portano. nil fuori dai test.
	nuovoGettone func() (string, []byte)
	// codiceLottoProva, solo nei test, sta al posto di nuovoCodiceLotto all'invio e al reinvio di un lotto: un codice
	// noto. nil fuori dai test.
	codiceLottoProva func() string
	// archivio e normalizzatore servono alle foto (ConFoto); nil: le foto non si allegano.
	archivio       *media.Archivio
	normalizzatore Normalizzatore
	// marchio disegna il logo e le icone del negozio (ConMarchio, slice 171); nil: il logo non si carica.
	marchio DisegnatoreMarchio
	// miniature fa le miniature delle foto (ConMiniature); nil: si serve sempre la foto intera.
	miniature MiniatureFoto
	// riscaldatore prepara le miniature dopo un caricamento (ConRiscaldatore); nil: niente.
	riscaldatore Riscaldatore
	// segretoFlask verifica e firma i link storici della vecchia app (ConSegretoFlask, storica.go);
	// il valore zero rifiuta ogni firma.
	segretoFlask firmeflask.Segreto
	// frenoCodici ferma i codici ?pw= di una busta dopo troppi sbagliati (slice 200, D-195, freno_codice.go).
	frenoCodici *frenoCodici
	// disparte fa girare dopo la risposta le scritture che non devono rallentarla (la riga d'inizio blocco del freno,
	// giro 200a); i test la fanno girare subito.
	disparte func(func())
	// chiaveArtigiano e segretoStandalone servono ai link dell'artigiano (ConLinkArtigiano,
	// artigiano_link.go): la sottochiave dei gettoni del Go e il secret_key_base dello standalone per i
	// Phoenix.Token già mandati (D-87). Vuoti: nessun gettone di quel tipo è accettato.
	chiaveArtigiano   []byte
	segretoStandalone firmephoenix.Segreto
	// posta e chiaveEmail servono all'avviso email del cliente (ConPosta, email_cliente.go): la coda
	// in uscita e la sottochiave dei link di conferma e di disattivazione. nil: email mai disponibile.
	posta       Posta
	chiaveEmail []byte
	// pubblico è indirizzo_pubblico (ConIndirizzoPubblico): i link dell'email di pronta, che parte da sola
	// dopo un cambio di stato del negozio (email_pronta.go). "": l'email di pronta non parte (D-16).
	pubblico string
	// interno è indirizzo_interno (ConIndirizzoInterno): il link della scheda nell'avviso Telegram al negozio
	// di un messaggio del cliente (CLI-13, slice 074). "": il link è il solo percorso /repairs/<id>.
	interno string
	// primaDelCommit, solo nei test, gira nella transazione di un cambio di stato prima del commit; un
	// errore la annulla. nil fuori dai test.
	primaDelCommit func(tx *sql.Tx) error
	// primaDiCollegare, solo nei test, gira nella transazione dell'aggiunta a una consegna dopo i controlli e
	// prima della scrittura (consegne.go): quello che un'altra richiesta può fare in quel momento. nil fuori
	// dai test.
	primaDiCollegare func(tx *sql.Tx) error
	// primaDelLotto, solo nei test, gira nella transazione dell'aggiunta a un lotto d'avviso dopo la lettura della
	// busta e prima della scrittura condizionata (lotto_buste.go): quello che un'altra richiesta può aver scritto
	// in quel momento. nil fuori dai test.
	primaDelLotto func(tx *sql.Tx) error
	// dopoAvvisoNelLotto, solo nei test, gira nella transazione dell'invio di un lotto dopo l'avviso di ogni busta
	// (lotto_invio.go): un errore lo annulla tutto. nil fuori dai test.
	dopoAvvisoNelLotto func(tx *sql.Tx, busta int64) error
	// primaDelBloccoNelLotto, solo nei test, gira nella transazione dell'invio di un lotto dopo la lettura di una busta
	// e prima del suo blocco (avvisaRitiroIn): quello che può cambiare fra la lettura e la scrittura. nil fuori dai test.
	primaDelBloccoNelLotto func(tx *sql.Tx, busta int64) error
	// primaDelToken, solo nei test, gira dopo la verifica della credenziale storica e prima della
	// transazione che emette il token Telegram (telegram_cliente.go). nil fuori dai test.
	primaDelToken func()
	// fileEsportazione, solo nei test, avvolge il file dell'esportazione dei dettati (esporta_dettati.go): una scrittura o
	// una sync che falliscono. nil fuori dai test: il file vero.
	fileEsportazione func(f *os.File) fileDettati
	// syncCartellaEsportazione, solo nei test, sta al posto della sync della cartella del file esportato. nil fuori dai
	// test.
	syncCartellaEsportazione func(cartella string) error
	// pulizia è la pulizia dei media (ConPulizia): i lucchetti e la coda dell'eliminazione definitiva (cestino_elimina.go).
	// nil: l'eliminazione rifiuta.
	pulizia *media.Pulizia
	// traProvaETransazione, solo nei test, gira nell'eliminazione definitiva dopo la prova del backup e prima dei
	// lucchetti e della transazione: quello che un'altra richiesta può fare in quel momento. nil fuori dai test.
	traProvaETransazione func()
	// attesaEliminazione è quanto l'eliminazione definitiva aspetta un backup che tiene il lucchetto delle cancellazioni
	// dei media (D-129); zero: AttesaEliminazione. La accorciano solo i test (ConAttesaEliminazione).
	attesaEliminazione time.Duration
	// primaDellaFotoConservata, solo nei test, gira nel giro della conservazione delle foto (GiroConservazioneFoto) dopo
	// la prova del backup e prima dei lucchetti e della transazione di ogni foto: quello che un'altra richiesta può fare
	// in quel momento. nil fuori dai test.
	primaDellaFotoConservata func(foto int64)
	// primaDellOrfano, solo nei test, gira nel giro della conservazione delle foto prima dei lucchetti di ogni file orfano
	// (slice 144), dopo il controllo della sua soglia.
	primaDellOrfano func(chiave string)
	// compressore comprime le foto della conservazione (ConCompressoreFoto, slice 143); nil: il giro della conservazione
	// non comprime (cancella soltanto).
	compressore CompressoreFoto
	// inizioTentativo, solo nei test, gira all'inizio di ogni tentativo dell'eliminazione definitiva (eliminaUnaVolta).
	inizioTentativo func()
	// orologioAttesa, solo nei test, misura l'attesa del lucchetto dell'eliminazione al posto dell'orologio del sistema. nil fuori dai test.
	orologioAttesa func() time.Time
	// dopoCommitEsportazione, solo nei test, gira dopo il commit della transazione finale dell'esportazione; un errore
	// fa da «commit riuscito ma con errore» (D-112). nil fuori dai test.
	dopoCommitEsportazione func() error
}

// Nuove dà le buste del database d, con l'orologio del negozio.
func Nuove(d *db.DB, o clock.Orologio) *Buste {
	return &Buste{d: d, o: o, reg: audit.Nuovo(d, o), righeFoto: nuoveRigheFoto(), frenoCodici: &frenoCodici{},
		disparte: func(f func()) { go f() }}
}

func (b *Buste) adesso() (time.Time, string) {
	t := b.o.Adesso().UTC()
	return t, t.Format(db.FormatoIstante)
}

// Rifiuto è un no con il messaggio dello standalone, da mostrare com'è (un flash nella pagina).
type Rifiuto string

func (r Rifiuto) Error() string { return string(r) }

// I rifiuti, con i testi dello standalone.
const (
	ErrNomeCliente   Rifiuto = "Inserisci il nome del cliente."
	ErrCliente       Rifiuto = "Controlla nome e telefono del cliente."
	ErrOreficeria    Rifiuto = "Seleziona un'oreficeria valida."
	ErrArtigiano     Rifiuto = "Seleziona un artigiano valido."
	ErrTransizione   Rifiuto = "Transizione non consentita."
	ErrImportoLungo  Rifiuto = "Importo troppo lungo: massimo 255 caratteri."
	ErrConsegnaLunga Rifiuto = "Consegna troppo lunga: massimo 255 caratteri."
)

// MessaggioNonSalvata è quello che la pagina mostra per ogni altro errore della creazione.
const MessaggioNonSalvata = "Non è stato possibile salvare la riparazione."

// I messaggi sui campi del modulo. Quelli di Ecto sono i testi del catalogo it dello standalone
// (slice 220): accanto, il msgid inglese.
const (
	MsgObbligatorio    = "Campo obbligatorio." // can't be blank
	MsgNonValido       = "Valore non valido."  // is invalid
	MsgFormatoNumero   = "formato richiesto N/AA (es. 12/26)"
	MsgNumeroEsistente = "Numero busta già esistente."
)

// Campi sono gli errori del modulo, per campo, tutti insieme come nel changeset: restano sul
// modulo con i valori scritti. I campi: numero, data_accettazione, data_prevista, descrizione,
// preventivo.
type Campi map[string][]string

func (c Campi) aggiungi(campo, messaggio string) { c[campo] = append(c[campo], messaggio) }

func (c Campi) Error() string {
	nomi := make([]string, 0, len(c))
	for n := range c {
		nomi = append(nomi, n)
	}
	sort.Strings(nomi)
	parti := make([]string, 0, len(nomi))
	for _, n := range nomi {
		parti = append(parti, fmt.Sprintf("%s: %s", n, strings.Join(c[n], ", ")))
	}
	return "buste: " + strings.Join(parti, "; ")
}

// vuoto dice se un testo del modulo vale «niente» per il cast di Ecto (empty_trimmed_string?).
func vuoto(s string) bool { return strings.TrimSpace(s) == "" }

// testoONulla è il testo com'è, o NULL se vuoto.
func testoONulla(s string) any {
	if vuoto(s) {
		return nil
	}
	return s
}

// CampiRifiutati sono gli errori del modulo con il numero che la creazione aveva risolto (il
// prossimo dell'anno, o quello scritto senza spazi ai bordi): il changeset dello standalone lo
// porta nei protected_attrs, quindi il modulo lo rimostra. Il contatore non avanza: la
// transazione si annulla. errors.As trova anche Campi.
type CampiRifiutati struct {
	Campi  Campi
	Numero string
}

func (e *CampiRifiutati) Error() string { return e.Campi.Error() }

// Unwrap dà i Campi.
func (e *CampiRifiutati) Unwrap() error { return e.Campi }
