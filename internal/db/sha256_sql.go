package db

import (
	"crypto/sha256"
	"database/sql/driver"
	"encoding/hex"
	"regexp"

	"modernc.org/sqlite"
)

// FnImprontaEsadecimale è il nome della funzione SQL che dà l'impronta SHA-256 di un testo in esadecimale
// minuscolo (64 caratteri); NULL resta NULL. SQLite non ha SHA-256: la funzione Go è registrata nel driver per ogni
// connessione, come gestrip_senza_etichetta delle buste. La usa la migrazione 0031 (slice 198, D-189), che toglie dal
// database i codici in chiaro dei link dei lotti e tiene solo la loro impronta; è la stessa di ImprontaEsadecimale.
const FnImprontaEsadecimale = "gestrip_sha256_esadecimale"

// ImprontaEsadecimale è l'impronta SHA-256 di s in esadecimale minuscolo: quella che i lotti d'avviso tengono al posto
// del codice del loro link (slice 198).
func ImprontaEsadecimale(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// FnMascheraLinkLotto è il nome della funzione SQL che dà MascheraLinkLotto di un testo (NULL resta NULL): la usa la
// migrazione 0031 sui testi degli invii già registrati.
const FnMascheraLinkLotto = "gestrip_maschera_link_lotto"

// reCodiceLotto è il codice di un link del lotto dentro un testo: «/lotto/» e i caratteri url-safe che seguono.
var reCodiceLotto = regexp.MustCompile(`/lotto/[A-Za-z0-9_-]+`)

// MascheraLinkLotto toglie da un testo i codici dei link dei lotti («…/lotto/<codice>» diventa «…/lotto/…»): il testo
// di un invio registrato resta leggibile nella scheda senza essere un link che apre il lotto (slice 198, D-189). Gli
// altri link (/r/ del cliente) restano come sono.
func MascheraLinkLotto(s string) string {
	return reCodiceLotto.ReplaceAllString(s, "/lotto/…")
}

func init() {
	sqlite.MustRegisterDeterministicScalarFunction(FnMascheraLinkLotto, 1, func(_ *sqlite.FunctionContext, a []driver.Value) (driver.Value, error) {
		switch v := a[0].(type) {
		case string:
			return MascheraLinkLotto(v), nil
		case []byte:
			return MascheraLinkLotto(string(v)), nil
		}
		return a[0], nil
	})
	sqlite.MustRegisterDeterministicScalarFunction(FnImprontaEsadecimale, 1, func(_ *sqlite.FunctionContext, a []driver.Value) (driver.Value, error) {
		switch v := a[0].(type) {
		case string:
			return ImprontaEsadecimale(v), nil
		case []byte:
			return ImprontaEsadecimale(string(v)), nil
		case nil:
			return nil, nil
		}
		// Un numero non è un codice: NULL, che una colonna NOT NULL rifiuta (la migrazione si ferma).
		return nil, nil
	})
}
