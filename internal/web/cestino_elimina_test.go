package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/media"
)

// L'eliminazione definitiva dalla pagina del cestino (slice 140, RIP-S-53 «pagina», D-129), come l'evento purge di
// TrashLive dello standalone a go-baseline: «Elimina definitivamente» solo per il titolare e solo a finestra scaduta, la
// conferma, il POST con CSRF e confirm=1, «Eliminato definitivamente.», i quattro messaggi dello standalone e i due della
// D-129, i rifiuti senza messaggio. Registro dei backup e archivio inventati in cartelle temporanee; il registro guarda
// l'orologio del sistema, la pagina quello finto (22/11/2026 09:00 UTC): gli istanti del cestino e dei backup sono
// nel passato vero (ottobre 2026). Nomi inventati.

// Il cestinamento che scade (2 ottobre a Roma: 51 giorni prima del 22/11) e quello che non scade (ieri: 29 giorni rimasti).
const (
	cestinataScaduta = "2026-10-01T22:30:00.000000Z"
	cestinataIeri    = "2026-11-21T09:00:00.000000Z"
)

func azioneEliminaBusta(id int64) string {
	return "/cestino/repair/" + strconv.FormatInt(id, 10) + "/elimina"
}

func postElimina(b *browser, id int64) risposta {
	return b.vai("POST", azioneEliminaBusta(id), url.Values{"_csrf_token": {b.token}, "confirm": {"1"}}, nil)
}

// provaElimina140 è la faccia con le buste vere, l'archivio dei media con la sua pulizia e una «chiavetta».
type provaElimina140 struct {
	provaRaccolta
	a         *media.Archivio
	chiavetta string
	reg       *bytes.Buffer
}

func faccia140(t *testing.T) provaElimina140 {
	t.Helper()
	var reg bytes.Buffer
	p := facciaConRaccolta(t, &reg, nil)
	cartella := media.CartellaDi(p.d.Percorso())
	pe := provaElimina140{provaRaccolta: p, a: media.Nuovo(cartella), chiavetta: filepath.Join(t.TempDir(), "chiavetta"), reg: &reg}
	for _, c := range []string{cartella, pe.chiavetta} {
		if err := os.MkdirAll(c, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p.b.ConPulizia(media.NuovaPulizia(p.d, pe.a, nil))
	return pe
}

// nelCestino crea una busta del cliente nome (una per cliente), la butta e ne scrive la data del cestino il.
func (pe provaElimina140) nelCestino(t *testing.T, nome, qr, il string) buste.Creata {
	t.Helper()
	c := pe.busta(t, nome, qr, false)
	eseguiSQL(t, pe.d, `UPDATE clienti SET telefono = ? WHERE id = (SELECT cliente_id FROM buste WHERE id = ?)`, "333 140 "+qr[len(qr)-4:], c.ID)
	pe.buttaVia(t, c.ID)
	eseguiSQL(t, pe.d, `UPDATE buste SET cancellata_il = ? WHERE id = ?`, il, c.ID)
	return c
}

// backup scrive un archivio inventato sulla «chiavetta» e la sua verifica riuscita, catturata a catturato.
func (pe provaElimina140) backup(t *testing.T, catturato string) {
	t.Helper()
	scriviBackupProva(t, pe.d, pe.chiavetta, catturato)
}

// scriviBackupProva scrive un archivio inventato nella cartella chiavetta e la sua verifica riuscita sulla chiavetta nel
// registro di d, catturata a catturato.
func scriviBackupProva(t *testing.T, d *db.DB, chiavetta, catturato string) {
	t.Helper()
	quando, err := time.Parse(db.FormatoIstante, catturato)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(chiavetta, "b-"+strings.ReplaceAll(catturato, ":", "")+".tar.age")
	contenuto := []byte("archivio cifrato inventato " + catturato)
	if err := os.WriteFile(p, contenuto, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(contenuto)
	if err := db.RegistraVerificaBackup(context.Background(), d, db.VerificaBackup{Riuscita: true, Destinazione: db.DestinazioneChiavetta,
		Archivio: p, SHA256: hex.EncodeToString(h[:]), Byte: int64(len(contenuto)), CatturatoIl: quando, VerificatoIl: quando.Add(time.Minute),
		Conteggi: map[string]int64{"buste": 1}}); err != nil {
		t.Fatal(err)
	}
}

// nelCestinoAncora dice se la busta c'è ancora, nel cestino, e se nessuna riga repair.purged è stata scritta.
func (pe provaElimina140) nelCestinoAncora(t *testing.T, cosa string, id int64) {
	t.Helper()
	if contaRighe(t, pe.d, `SELECT count(*) FROM buste WHERE cancellata_il IS NOT NULL AND id = `+strconv.FormatInt(id, 10)) != 1 ||
		contaRighe(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'`) != 0 {
		t.Errorf("%s: la busta non è più nel cestino o c'è una riga repair.purged", cosa)
	}
}

const (
	flashErrore = `<div role="alert" class="flash flash-errore">`
	flashInfo   = `<div role="status" class="flash flash-info">`
)

// inventario: RIP-S-53
// Il pulsante: solo il titolare, solo a finestra scaduta (lo zero dei giorni rimasti della 137, che disegna anche
// «Finestra scaduta»): con un giorno rimasto no; con la finestra allungata a 60 la stessa busta torna a 9 giorni e il
// pulsante sparisce; con la finestra a 1 la busta di ieri scade e lo ha. Il dipendente non lo vede mai.
func TestPaginaCestinoPulsanteElimina(t *testing.T) {
	pe := faccia140(t)
	scaduta := pe.nelCestino(t, "Ofelia Pagina", "QR-140-A", cestinataScaduta)
	unGiorno := pe.nelCestino(t, "Altro Pagina", "QR-140-B", "2026-10-24T08:00:00.000000Z")
	ieri := pe.nelCestino(t, "Terzo Pagina", "QR-140-C", cestinataIeri)
	tit, dip := titolareDentro(t, pe.h), dipendenteDentro(t, pe.h)
	r := tit.vai("GET", "/cestino", nil, nil)
	contiene(t, "titolare", r.corpo, rigaCestinoCon(tit, scaduta.ID, "N. "+scaduta.Numero, "In lavorazione", "02/10/2026 00:30", 0, true, true),
		rigaCestino(tit, unGiorno.ID, "N. "+unGiorno.Numero, "In lavorazione", "24/10/2026 10:00", 1, false),
		rigaCestino(tit, ieri.ID, "N. "+ieri.Numero, "In lavorazione", "21/11/2026 10:00", 29, false))
	if strings.Count(r.corpo, `id="purge-repair-`) != 1 || strings.Count(r.corpo, "Elimina definitivamente") != 1 {
		t.Error("titolare: pulsanti in più")
	}
	r = dip.vai("GET", "/cestino", nil, nil)
	contiene(t, "dipendente", r.corpo, rigaCestino(dip, scaduta.ID, "N. "+scaduta.Numero, "In lavorazione", "02/10/2026 00:30", 0, true))
	nonContiene(t, "dipendente", r.corpo, "purge-repair-", "/elimina", "Elimina definitivamente", "Un backup verificato")
	eseguiSQL(t, pe.d, `INSERT OR REPLACE INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('trash.retention_days', '60', '2026-11-20T09:00:00.000000Z')`)
	r = tit.vai("GET", "/cestino", nil, nil)
	contiene(t, "60 giorni", r.corpo, rigaCestino(tit, scaduta.ID, "N. "+scaduta.Numero, "In lavorazione", "02/10/2026 00:30", 9, false))
	nonContiene(t, "60 giorni", r.corpo, "purge-repair-")
	eseguiSQL(t, pe.d, `UPDATE impostazioni SET valore = '1' WHERE chiave = 'trash.retention_days'`)
	r = tit.vai("GET", "/cestino", nil, nil)
	for _, c := range []buste.Creata{scaduta, unGiorno, ieri} {
		contiene(t, "1 giorno", r.corpo, formElimina(tit, c.ID))
	}
	nonContiene(t, "1 giorno, dipendente", dip.vai("GET", "/cestino", nil, nil).corpo, "purge-repair-")
}

// inventario: RIP-S-53, OPS-17
// La riuscita (titolare, finestra scaduta, backup verificato sulla chiavetta dopo il cestinamento): la pagina con
// «Eliminato definitivamente.» e il cestino vuoto; la busta e il suo cliente via, la riga repair.purged del titolare con
// l'impronta del backup, il file della firma tolto subito dall'archivio (la coda dei media svuotata con la pulizia,
// ConPulizia); un secondo POST torna alla pagina senza messaggi e senza scrivere.
func TestPaginaCestinoElimina(t *testing.T) {
	pe := faccia140(t)
	c := pe.nelCestino(t, "Ofelia Pagina", "QR-140-R", cestinataScaduta)
	k, err := pe.a.Salva([]byte("firma inventata 140"))
	if err != nil {
		t.Fatal(err)
	}
	eseguiSQL(t, pe.d, `UPDATE buste SET firma_chiave = ?, firma_il = '2026-09-01T09:00:00.000000Z', firma_byte = 19 WHERE id = ?`, k, c.ID)
	pe.backup(t, "2026-10-02T01:00:00.000000Z")
	b := titolareDentro(t, pe.h)
	b.vai("GET", "/cestino", nil, nil)
	if r := postElimina(b, c.ID); !redirectA(r, "/cestino") {
		t.Fatalf("eliminazione: %d %q", r.codice, r.location)
	}
	r := b.vai("GET", "/cestino", nil, nil)
	contiene(t, "pagina", r.corpo, flashInfo+`Eliminato definitivamente.</div>`, `id="trash-empty"`)
	nonContiene(t, "pagina", r.corpo, "flash-errore", "trash-repair-")
	sid := strconv.FormatInt(c.ID, 10)
	if n := contaRighe(t, pe.d, `SELECT count(*) FROM buste WHERE id = `+sid); n != 0 {
		t.Errorf("la busta c'è ancora")
	}
	if n := contaRighe(t, pe.d, `SELECT count(*) FROM clienti WHERE telefono = '333 140 40-R'`); n != 0 {
		t.Errorf("il cliente senza altre buste c'è ancora")
	}
	if n := contaRighe(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged' AND attore = 'titolare@esempio.it'
		AND risorsa = 'repair' AND id_risorsa = '`+sid+`' AND json_extract(dati, '$.deleted_at') = '`+cestinataScaduta+`'
		AND json_extract(dati, '$.media_objects_queued') = 1 AND json_extract(dati, '$.backup_captured_at') = '2026-10-02T01:00:00.000000Z'`); n != 1 {
		t.Errorf("repair.purged: %d", n)
	}
	if _, err := os.Stat(filepath.Join(media.CartellaDi(pe.d.Percorso()), k)); !os.IsNotExist(err) {
		t.Errorf("il file della firma è ancora nell'archivio: %v", err)
	}
	if n := contaRighe(t, pe.d, `SELECT count(*) FROM cancellazioni_media`); n != 0 {
		t.Errorf("coda dei media non svuotata: %d", n)
	}
	if r := postElimina(b, c.ID); !redirectA(r, "/cestino") {
		t.Fatalf("di nuovo: %d %q", r.codice, r.location)
	}
	r = b.vai("GET", "/cestino", nil, nil)
	nonContiene(t, "di nuovo", r.corpo, "flash-errore", "flash-info", "Eliminato definitivamente.")
	if n := contaRighe(t, pe.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.purged'`); n != 1 {
		t.Errorf("il secondo POST ha scritto: %d", n)
	}
}

// inventario: RIP-S-53
// Moduli falsi e permessi, niente cancellato in nessun caso: senza CSRF o con un CSRF falso il 403; il dipendente con il
// suo token vero e confirm=1 va a / con «Operazione riservata al titolare.»; il titolare retrocesso pure; il titolare
// senza confirm, con un id malformato, che non c'è o fuori dal cestino: la pagina senza messaggi (l'evento ignorato
// dello standalone); una famiglia che il Go non ha non ha rotta; il titolare con la finestra non scaduta: «La finestra
// non è ancora scaduta.»; scaduta ma senza backup: «Serve un backup verificato dopo il cestinamento.» (il rifiuto che
// il banco confronta); con il backup prima del cestinamento: «Il backup verificato precede il cestinamento.»; con
// l'archivio del backup sparito: «Il backup non è verificabile.».
func TestPaginaCestinoEliminaRifiuti(t *testing.T) {
	pe := faccia140(t)
	c := pe.nelCestino(t, "Ofelia Pagina", "QR-140-X", cestinataScaduta)
	nuova := pe.nelCestino(t, "Altro Pagina", "QR-140-Y", cestinataIeri)
	fuori := pe.busta(t, "Terzo Pagina", "QR-140-Z", false)
	tit, dip := titolareDentro(t, pe.h), dipendenteDentro(t, pe.h)
	tit.vai("GET", "/cestino", nil, nil)
	dip.vai("GET", "/cestino", nil, nil)
	if r := tit.vai("POST", azioneEliminaBusta(c.ID), url.Values{"confirm": {"1"}}, nil); r.codice != 403 {
		t.Errorf("senza CSRF: %d", r.codice)
	}
	if r := tit.vai("POST", azioneEliminaBusta(c.ID), url.Values{"_csrf_token": {"falso"}, "confirm": {"1"}}, nil); r.codice != 403 {
		t.Errorf("CSRF falso: %d", r.codice)
	}
	pe.backup(t, "2026-10-02T01:00:00.000000Z") // un backup buono: i rifiuti sotto vengono dal ruolo, non dal backup
	if r := postElimina(dip, c.ID); !redirectA(r, "/") {
		t.Errorf("dipendente: %d %q", r.codice, r.location)
	}
	contiene(t, "dipendente", dip.vai("GET", "/", nil, nil).corpo, msgSoloTitolareAtteso)
	pe.nelCestinoAncora(t, "dipendente", c.ID)
	for _, v := range []url.Values{{"_csrf_token": {tit.token}}, {"_csrf_token": {tit.token}, "confirm": {"true"}}, {"_csrf_token": {tit.token}, "confirm": {"0"}},
		{"_csrf_token": {tit.token}, "confirm": {"0", "1"}}, {"_csrf_token": {tit.token}, "confirm": {"1", "0"}},
		{"_csrf_token": {tit.token}, "confirm": {"1", "1"}}} {
		if r := tit.vai("POST", azioneEliminaBusta(c.ID), v, nil); !redirectA(r, "/cestino") {
			t.Errorf("%v: %d %q", v, r.codice, r.location)
		}
		nonContiene(t, "senza conferma", tit.vai("GET", "/cestino", nil, nil).corpo, "flash-errore", "flash-info")
	}
	for _, percorso := range []string{azioneEliminaBusta(c.ID + 100), azioneEliminaBusta(fuori.ID), "/cestino/repair/0/elimina",
		"/cestino/repair/x/elimina", "/cestino/repair/-1/elimina", "/cestino/repair/1;drop/elimina"} {
		if r := tit.vai("POST", percorso, url.Values{"_csrf_token": {tit.token}, "confirm": {"1"}}, nil); !redirectA(r, "/cestino") {
			t.Errorf("%s: %d %q", percorso, r.codice, r.location)
		}
		nonContiene(t, percorso, tit.vai("GET", "/cestino", nil, nil).corpo, "flash-errore", "flash-info")
	}
	if r := tit.vai("POST", "/cestino/user/"+strconv.FormatInt(c.ID, 10)+"/elimina", url.Values{"_csrf_token": {tit.token}, "confirm": {"1"}}, nil); r.codice == 302 {
		t.Errorf("famiglia sconosciuta: %d %q", r.codice, r.location)
	}
	// L'id di una busta chiesto come vendita (slice 159): nessuna vendita nel cestino con quell'id, niente da eliminare.
	if r := tit.vai("POST", "/cestino/sale/"+strconv.FormatInt(c.ID, 10)+"/elimina", url.Values{"_csrf_token": {tit.token}, "confirm": {"1"}}, nil); !redirectA(r, "/cestino") {
		t.Errorf("busta come vendita: %d %q", r.codice, r.location)
	}
	nonContiene(t, "busta come vendita", tit.vai("GET", "/cestino", nil, nil).corpo, "flash-errore", "flash-info")
	pe.nelCestinoAncora(t, "moduli del titolare", c.ID)
	if n := contaRighe(t, pe.d, `SELECT count(*) FROM buste WHERE id = `+strconv.FormatInt(fuori.ID, 10)+` AND cancellata_il IS NULL`); n != 1 {
		t.Error("la busta fuori dal cestino è cambiata")
	}
	rifiuto := func(cosa string, id int64, msg string) {
		t.Helper()
		if r := postElimina(tit, id); !redirectA(r, "/cestino") {
			t.Fatalf("%s: %d %q", cosa, r.codice, r.location)
		}
		r := tit.vai("GET", "/cestino", nil, nil)
		contiene(t, cosa, r.corpo, flashErrore+msg+`</div>`, `id="trash-repair-`+strconv.FormatInt(id, 10)+`"`)
		nonContiene(t, cosa, r.corpo, "Eliminato definitivamente.")
		pe.nelCestinoAncora(t, cosa, id)
	}
	rifiuto("finestra non scaduta", nuova.ID, "La finestra non è ancora scaduta.")
	// Il titolare retrocesso non elimina dal modulo che aveva aperto.
	eseguiSQL(t, pe.d, `UPDATE utenti SET ruolo = 'dipendente' WHERE email = 'titolare@esempio.it'`)
	if r := postElimina(tit, c.ID); !redirectA(r, "/") {
		t.Errorf("retrocesso: %d %q", r.codice, r.location)
	}
	pe.nelCestinoAncora(t, "retrocesso", c.ID)
	eseguiSQL(t, pe.d, `UPDATE utenti SET ruolo = 'titolare' WHERE email = 'titolare@esempio.it'`)
	eseguiSQL(t, pe.d, `DELETE FROM verifiche_backup`)
	rifiuto("senza backup", c.ID, "Serve un backup verificato dopo il cestinamento.")
	pe.backup(t, "2026-10-01T22:00:00.000000Z")
	rifiuto("backup prima", c.ID, "Il backup verificato precede il cestinamento.")
	pe.backup(t, "2026-10-02T02:00:00.000000Z")
	ee, _ := os.ReadDir(pe.chiavetta)
	for _, e := range ee {
		if strings.Contains(e.Name(), "020000") {
			if err := os.Remove(filepath.Join(pe.chiavetta, e.Name())); err != nil {
				t.Fatal(err)
			}
		}
	}
	rifiuto("archivio sparito", c.ID, "Il backup non è verificabile.")
}

// inventario: RIP-S-53
// D-129 (b) e (c) sulla pagina, con il motore vero: un backup che tiene il lucchetto delle cancellazioni dei media
// (l'attesa accorciata a 100 ms: mai 30 secondi veri nei test) → «È in corso un backup: riprova fra qualche minuto.»;
// una firma importata con un nome rovinato → «Questa busta ha un file con un nome non valido e non si può eliminare.
// Avvisa chi ti segue il programma.»; la busta resta nel cestino.
func TestPaginaCestinoEliminaD129(t *testing.T) {
	pe := faccia140(t)
	c := pe.nelCestino(t, "Ofelia Pagina", "QR-140-B", cestinataScaduta)
	pe.backup(t, "2026-10-02T01:00:00.000000Z")
	pe.b.ConAttesaEliminazione(100 * time.Millisecond)
	tit := titolareDentro(t, pe.h)
	tit.vai("GET", "/cestino", nil, nil)
	preso, libera, fatto := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		fatto <- pe.a.SenzaCancellazioni(context.Background(), func() error { close(preso); <-libera; return nil })
	}()
	<-preso
	if r := postElimina(tit, c.ID); !redirectA(r, "/cestino") {
		t.Fatalf("backup in corso: %d %q", r.codice, r.location)
	}
	close(libera)
	if err := <-fatto; err != nil {
		t.Fatal(err)
	}
	contiene(t, "backup in corso", tit.vai("GET", "/cestino", nil, nil).corpo, flashErrore+`È in corso un backup: riprova fra qualche minuto.</div>`)
	pe.nelCestinoAncora(t, "backup in corso", c.ID)
	eseguiSQL(t, pe.d, `UPDATE buste SET firma_chiave = 'firme/3_26.png' WHERE id = ?`, c.ID)
	if r := postElimina(tit, c.ID); !redirectA(r, "/cestino") {
		t.Fatalf("chiave rovinata: %d %q", r.codice, r.location)
	}
	r := tit.vai("GET", "/cestino", nil, nil)
	contiene(t, "chiave rovinata", r.corpo,
		flashErrore+`Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma.</div>`)
	pe.nelCestinoAncora(t, "chiave rovinata", c.ID)
}

// eliminaFinta è il dominio con EliminaDalCestino finto: dà err (o e) e conta le chiamate.
type eliminaFinta struct {
	Buste
	e          buste.Eliminazione
	err        error
	confermata bool
}

func (f *eliminaFinta) EliminaDalCestino(_ context.Context, _ buste.FamigliaCestino, _ int64, _ audit.Contesto, confermata bool) (buste.Eliminazione, error) {
	f.confermata = confermata
	return f.e, f.err
}

// inventario: RIP-S-53
// Ogni errore del motore con il suo messaggio nel blocco degli errori (i quattro dello standalone, anche con la causa
// unita, e i due della D-129); quelli che lo standalone ignora solo la pagina; un guasto il messaggio provvisorio
// msgEliminazioneGuasta (slice 159) e una riga fissa nel registro (senza numero, nome né testo dell'errore); la riuscita con lo svuotamento della coda non riuscito resta una
// riuscita, con un avviso nel registro.
func TestPaginaCestinoEliminaMessaggi(t *testing.T) {
	finta := &eliminaFinta{}
	var reg bytes.Buffer
	p := facciaConRaccolta(t, &reg, func(b Buste) Buste { finta.Buste = b; return finta })
	c := p.busta(t, "Ofelia Pagina", "QR-140-M", false)
	p.buttaVia(t, c.ID)
	b := titolareDentro(t, p.h)
	b.vai("GET", "/cestino", nil, nil)
	for _, caso := range []struct {
		err error
		msg string
	}{
		{buste.ErrFinestraNonScaduta, "La finestra non è ancora scaduta."},
		{buste.ErrSenzaBackupVerificato, "Serve un backup verificato dopo il cestinamento."},
		{buste.ErrBackupPrecedente, "Il backup verificato precede il cestinamento."},
		{buste.ErrBackupNonVerificabile, "Il backup non è verificabile."},
		{errors.Join(buste.ErrBackupNonVerificabile, db.ErrProvaCambiata), "Il backup non è verificabile."},
		{errors.Join(buste.ErrBackupInCorso, media.ErrCancellazioniOccupate), "È in corso un backup: riprova fra qualche minuto."},
		{errors.Join(buste.ErrFileNonValido, media.ErrChiave), "Questa busta ha un file con un nome non valido e non si può eliminare. Avvisa chi ti segue il programma."},
		{buste.ErrCambiataNelFrattempo, ""},
		{buste.ErrNienteDaEliminare, ""},
		{buste.ErrConfermaEliminazione, ""},
		// Slice 159 (B1): un guasto ha il messaggio rosso provvisorio, oltre alla riga fissa nel registro.
		{buste.ErrSenzaCodaMedia, msgEliminazioneGuasta},
		{errors.New("guasto-prova-140 Ofelia"), msgEliminazioneGuasta},
		{fmt.Errorf("guasto-prova-159 Ofelia: %w", buste.ErrPermessoRimasto), msgEliminazioneGuasta},
	} {
		reg.Reset()
		finta.err, finta.confermata = caso.err, false
		if r := postElimina(b, c.ID); !redirectA(r, "/cestino") {
			t.Fatalf("%v: %d %q", caso.err, r.codice, r.location)
		}
		if !finta.confermata {
			t.Errorf("%v: confirm=1 non è arrivato come conferma", caso.err)
		}
		r := b.vai("GET", "/cestino", nil, nil)
		if caso.msg != "" {
			contiene(t, caso.msg, r.corpo, flashErrore+caso.msg+`</div>`)
			if strings.Count(r.corpo, "flash-errore") != 1 {
				t.Errorf("%s: più di un errore", caso.msg)
			}
		} else {
			nonContiene(t, caso.err.Error(), r.corpo, "flash-errore", "flash-info")
		}
		nonContiene(t, caso.err.Error(), r.corpo, "Eliminato definitivamente.")
		guasto := strings.Contains(reg.String(), "elemento non eliminato dal cestino")
		if atteso := errors.Is(caso.err, buste.ErrSenzaCodaMedia) || strings.HasPrefix(caso.err.Error(), "guasto-prova"); guasto != atteso {
			t.Errorf("%v: riga del guasto nel registro %v, attesa %v", caso.err, guasto, atteso)
		}
		nonContiene(t, "registro", reg.String(), "guasto-prova-140", "guasto-prova-159", "Ofelia", c.Numero)
		nonContiene(t, "pagina", r.corpo, "guasto-prova", "permesso")
	}
	reg.Reset()
	finta.err, finta.e = nil, buste.Eliminazione{ID: c.ID, Svuotamento: errors.New("svuotamento-prova Ofelia")}
	postElimina(b, c.ID)
	contiene(t, "riuscita", b.vai("GET", "/cestino", nil, nil).corpo, flashInfo+`Eliminato definitivamente.</div>`)
	contiene(t, "registro", reg.String(), "coda dei media non svuotata dopo un'eliminazione definitiva")
	nonContiene(t, "registro", reg.String(), "svuotamento-prova", "Ofelia")
}
