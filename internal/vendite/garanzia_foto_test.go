package vendite

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/media"
)

// Le foto pubbliche della garanzia /w/<token>/photos/<posizione> e /w/<token>/current/photos/<posizione> (slice 163,
// VEN-24, VEN-25; D-100 e D-122 estese dalla risposta F del piano T4.13), come OnlineSales.read_public_photo/4 e
// SalePhotos.read_public/5 dello standalone a go-baseline. Tutti i dati, le immagini e i token sono inventati.

// righeFotoGaranzia sono le righe sale.public_photo_viewed e sale.public_photo_denied come «azione risorsa id esito dati
// attore ip ua», nell'ordine.
func righeFotoGaranzia(t *testing.T, p provaFoto) []string {
	t.Helper()
	righe, err := p.d.Lettura.Query(`SELECT azione, risorsa, id_risorsa, esito, dati, attore, coalesce(ip, '-'),
		coalesce(user_agent, '-') FROM eventi_audit WHERE azione IN ('sale.public_photo_viewed', 'sale.public_photo_denied')
		ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var a [8]string
		if err := righe.Scan(&a[0], &a[1], &a[2], &a[3], &a[4], &a[5], &a[6], &a[7]); err != nil {
			t.Fatal(err)
		}
		v = append(v, strings.Join(a[:], " "))
	}
	return v
}

// fotoVista è la riga di una foto servita: la revisione servita e la posizione, attore «public» senza indirizzo (come lo
// standalone, che per le foto passa %{actor: "public"}).
func fotoVista(rev, pos int64) string {
	return "sale.public_photo_viewed sale_revision " + sid(rev) + ` ok {"position":` + sid(pos) + `} public - -`
}

const fotoNegata = "sale.public_photo_denied sale_revision unknown denied {} public - -"

// pngProva è un PNG di 2×2 pixel del colore n, salvato così com'è (non normalizzato: le foto vecchie dello standalone).
func pngProva(t *testing.T, n int) []byte {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 2, 2))
	m.Set(0, 0, color.RGBA{R: uint8(n), A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// mettiFotoRevisione aggiunge alla revisione rev la foto alla posizione pos con i byte dati (salvati nell'archivio). Una
// revisione sigillata non prende foto nuove (trigger foto_revisioni_vendite_solo_aperte): il test lo toglie e lo rimette
// com'era, per scrivere revisioni che nessun programma scrive (foto diverse fra una revisione e la sua correzione).
func (p provaFoto) mettiFotoRevisione(t *testing.T, rev, pos int64, b []byte, tipo string) {
	t.Helper()
	k, err := p.archivio.Salva(b)
	if err != nil {
		t.Fatal(err)
	}
	var trigger string
	if err := p.d.Lettura.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'trigger' AND name = 'foto_revisioni_vendite_solo_aperte'`).
		Scan(&trigger); err != nil {
		t.Fatal(err)
	}
	eseguiSQL(t, p.d, `DROP TRIGGER foto_revisioni_vendite_solo_aperte`)
	h := sha256.Sum256(b)
	eseguiSQL(t, p.d, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte,
		sha256, creato_il) VALUES (?, ?, ?, 'photo.png', ?, ?, ?, ?)`, rev, pos, k, tipo, len(b), h[:], istanteProva)
	eseguiSQL(t, p.d, trigger)
}

// byteFotoRevisione sono i byte della foto alla posizione pos della revisione rev.
func (p provaFoto) byteFotoRevisione(t *testing.T, rev, pos int64) []byte {
	t.Helper()
	var k string
	if err := p.d.Lettura.QueryRow(`SELECT chiave FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? AND posizione = ?`,
		rev, pos).Scan(&k); err != nil {
		t.Fatal(err)
	}
	b, err := p.archivio.Leggi(k)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// garanziaConFoto è una vendita emessa con una foto (posizione 1, JPEG normalizzato) e corretta un'ora dopo; la revisione
// 2 ha in più la foto 2 (un PNG salvato com'è) e la bozza una foto alla posizione 3 che nessuna revisione ha. Dà l'id, le
// due emissioni e i byte delle foto (1 e 2). L'orologio è alle 11:00 del 20/11/2026.
func garanziaConFoto(t *testing.T, p provaFoto) (int64, Emissione, Emissione, []byte, []byte) {
	t.Helper()
	profiloProva(t, p.d, nil)
	// Un'altra vendita emessa prima: gli id delle revisioni non sono i loro numeri.
	emetti(t, p.v, crea(t, p.v, minimo("item_description", "Altra vendita inventata")))
	id, e1, e2 := corretta(t, p)
	foto2 := pngProva(t, 7)
	p.mettiFotoRevisione(t, e2.Revisione, 2, foto2, "image/png")
	p.fotoBozza(t, id, 3, pngProva(t, 9))
	foto1 := p.byteFotoRevisione(t, e1.Revisione, 1)
	if !slices.Equal(foto1, p.byteFotoRevisione(t, e2.Revisione, 1)) || media.TipoImmagine(foto1) != media.TipoJPEG {
		t.Fatal("la foto 1 della correzione non è quella dell'emissione, o non è un JPEG")
	}
	return id, e1, e2, foto1, foto2
}

// leggiFoto legge la foto della garanzia e vuole che non ci siano errori.
func leggiFoto(t *testing.T, p provaFoto, token, pos string, corrente bool, ip string) *FotoLetta {
	t.Helper()
	m, err := p.v.FotoGaranzia(ctx, token, pos, corrente, ip)
	if err != nil {
		t.Fatalf("foto %q (corrente %v): %v", pos, corrente, err)
	}
	return m
}

// inventario: VEN-24
// Le foto della revisione del token, e con /current quelle della revisione corrente (la sigillata più alta, aperta): i
// byte e il tipo letto dai byte (image_type/1: JPEG, PNG; una firma sconosciuta application/octet-stream, mai il tipo
// della riga), una riga sale.public_photo_viewed sulla revisione servita con la posizione. Una posizione che la revisione
// non ha (anche se la ha la corrente, o la bozza: la tabella delle foto della bozza non si raggiunge mai) o scritta in un
// altro modo da to_string/1 («01», «+1», « 1», «1.0», «0», «-1», vuota) è il rifiuto: nil con la riga
// sale.public_photo_denied su «unknown».
func TestFotoGaranzia(t *testing.T) {
	p := provaConFoto(t)
	_, e1, e2, foto1, foto2 := garanziaConFoto(t, p)
	n := 0
	ip := func() string { n++; return fmt.Sprintf("192.0.2.%d", n) } // un indirizzo a lettura: nessuna finestra copre
	var attese []string
	for _, c := range []struct {
		nome     string
		token    string
		corrente bool
		pos      string
		byte     []byte
		tipo     string
		rev      int64
	}{
		{"foto 1 del QR vecchio", e1.Token, false, "1", foto1, media.TipoJPEG, e1.Revisione},
		{"foto 1 del QR nuovo", e2.Token, false, "1", foto1, media.TipoJPEG, e2.Revisione},
		{"foto 2 del QR nuovo", e2.Token, false, "2", foto2, media.TipoPNG, e2.Revisione},
		{"foto 1 della corrente dal QR vecchio", e1.Token, true, "1", foto1, media.TipoJPEG, e2.Revisione},
		{"foto 2 della corrente dal QR vecchio", e1.Token, true, "2", foto2, media.TipoPNG, e2.Revisione},
		{"foto 2 della corrente dal QR nuovo", e2.Token, true, "2", foto2, media.TipoPNG, e2.Revisione},
	} {
		m := leggiFoto(t, p, c.token, c.pos, c.corrente, ip())
		if m == nil || !slices.Equal(m.Byte, c.byte) || m.Tipo != c.tipo {
			t.Errorf("%s: %v", c.nome, m)
		}
		attese = append(attese, fotoVista(c.rev, int64(c.pos[0]-'0')))
	}
	for _, c := range []struct {
		nome     string
		token    string
		corrente bool
		pos      string
	}{
		{"foto 2 che la revisione vecchia non ha", e1.Token, false, "2"},
		{"foto della bozza", e1.Token, false, "3"},
		{"foto della bozza dal QR nuovo", e2.Token, false, "3"},
		{"foto della bozza dalla corrente", e1.Token, true, "3"},
		{"posizione 01", e2.Token, false, "01"},
		{"posizione +1", e2.Token, false, "+1"},
		{"posizione con spazio", e2.Token, false, " 1"},
		{"posizione 1.0", e2.Token, false, "1.0"},
		{"posizione 0", e2.Token, false, "0"},
		{"posizione -1", e2.Token, false, "-1"},
		{"posizione vuota", e2.Token, false, ""},
		{"posizione 7", e2.Token, true, "7"},
	} {
		if m := leggiFoto(t, p, c.token, c.pos, c.corrente, ip()); m != nil {
			t.Errorf("%s: servita", c.nome)
		}
		attese = append(attese, fotoNegata)
	}
	// Una firma che image_type/1 non conosce: application/octet-stream, anche se la riga dice image/png.
	ignoto := []byte("byte inventati senza una firma di immagine")
	p.mettiFotoRevisione(t, e2.Revisione, 4, ignoto, "image/png")
	if m := leggiFoto(t, p, e2.Token, "4", false, ip()); m == nil || m.Tipo != media.TipoIgnoto || !slices.Equal(m.Byte, ignoto) {
		t.Errorf("foto senza firma: %v", m)
	}
	attese = append(attese, fotoVista(e2.Revisione, 4))
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token)
}

// inventario: VEN-24, VEN-26, VEN-27
// Ogni lettura ricontrolla token e revisione (non basta aver visto la pagina): token di forma sbagliata o che non c'è,
// revisione non sigillata, revocata, vendita nel cestino danno il rifiuto con la riga «denied»; il file guasto (manca o ha
// un'altra impronta) pure. Revocata la corrente, le foto /current di tutti i QR sono il rifiuto e quelle della revisione
// del QR vecchio restano. Ripristinata dal cestino, la foto torna. Il token mai negli errori né nell'audit.
func TestFotoGaranziaRifiuti(t *testing.T) {
	p := provaConFoto(t)
	id, e1, e2, foto1, _ := garanziaConFoto(t, p)
	senzaSigillo := crea(t, p.v, minimo("sale_on", "2026-09-07"))
	eseguiSQL(t, p.d, `UPDATE vendite SET stato = 'issued', anno_documento = 2026, numero_documento = 9, emessa_il = ? WHERE id = ?`,
		istanteProva, senzaSigillo)
	tokenNS := strings.Repeat("N", LunghezzaToken)
	eseguiSQL(t, p.d, `INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita,
		canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il) VALUES (?, 1, 2026, 9, '2026-09-07', 'eBay', 'X', 24,
		'2026-09-07', '2028-09-07', 'A', 'N', 'C', ?, '2030-09-07T23:59:59.999999Z', ?, ?)`, senzaSigillo, ImprontaToken(tokenNS),
		istanteProva, istanteProva)
	var rNS int64
	if err := p.d.Lettura.QueryRow(`SELECT id FROM revisioni_vendite WHERE vendita_id = ?`, senzaSigillo).Scan(&rNS); err != nil {
		t.Fatal(err)
	}
	p.mettiFotoRevisione(t, rNS, 1, pngProva(t, 3), "image/png")
	n := 0
	ip := func() string { n++; return fmt.Sprintf("198.51.100.%d", n) }
	var attese []string
	nega := func(nome, token, pos string, corrente bool) {
		t.Helper()
		m, err := p.v.FotoGaranzia(ctx, token, pos, corrente, ip())
		if err != nil || m != nil {
			t.Errorf("%s: %v %v", nome, err, m)
		}
		attese = append(attese, fotoNegata)
	}
	vede := func(nome, token, pos string, corrente bool, rev int64) {
		t.Helper()
		if m := leggiFoto(t, p, token, pos, corrente, ip()); m == nil || !slices.Equal(m.Byte, foto1) {
			t.Errorf("%s: non servita", nome)
		}
		attese = append(attese, fotoVista(rev, 1))
	}
	for _, tk := range []string{"", "corto", e2.Token[:42], e2.Token + "A", e2.Token[:42] + "=", e2.Token[:42] + "/",
		strings.Repeat("A", 43)} {
		nega(fmt.Sprintf("token di %d caratteri", len(tk)), tk, "1", false)
		nega(fmt.Sprintf("token di %d caratteri, corrente", len(tk)), tk, "1", true)
	}
	nega("non sigillata", tokenNS, "1", false)
	nega("non sigillata, corrente", tokenNS, "1", true)
	// Il cestino chiude tutto, il ripristino riapre.
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id)
	nega("nel cestino", e2.Token, "1", false)
	nega("nel cestino, corrente", e1.Token, "1", true)
	eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id)
	vede("ripristinata", e2.Token, "1", false, e2.Revisione)
	// Il file guasto: un'altra impronta, poi mancante.
	var k string
	if err := p.d.Lettura.QueryRow(`SELECT chiave FROM foto_revisioni_vendite WHERE revisione_vendita_id = ? AND posizione = 2`,
		e2.Revisione).Scan(&k); err != nil {
		t.Fatal(err)
	}
	guasta := filepath.Join(p.archivio.Cartella(), k)
	if err := os.Remove(guasta); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(guasta, []byte("byte cambiati"), 0o600); err != nil {
		t.Fatal(err)
	}
	nega("file con un'altra impronta", e2.Token, "2", false)
	if err := os.Remove(guasta); err != nil {
		t.Fatal(err)
	}
	nega("file che manca", e2.Token, "2", false)
	// Revocata la corrente: le /current chiuse per tutti i QR, la foto della revisione vecchia resta.
	if err := p.v.Revoca(ctx, id, e2.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	nega("corrente revocata dal QR vecchio", e1.Token, "1", true)
	nega("revocata", e2.Token, "1", false)
	vede("QR vecchio con la corrente revocata", e1.Token, "1", false, e1.Revisione)
	// Revocata anche la vecchia: niente.
	if err := p.v.Revoca(ctx, id, e1.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	nega("QR vecchio revocato", e1.Token, "1", false)
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token, tokenNS)
}

// inventario: VEN-25
// La scadenza del link (fine della garanzia + 24 mesi, alle 23:59:59.999999 UTC di quel giorno, scritta in ogni revisione)
// chiude, all'istante esatto e non un microsecondo prima, la pagina, la versione aggiornata e le foto di tutte e due; il
// QR della revisione che scade più tardi continua ad aprire la sua pagina e le sue foto (senza la corrente). Il PDF la
// rispetta dalla 157 (TestDocumentoScadutoORevocato).
func TestScadenzaLinkGaranzia(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo("sale_on", "2026-09-05"))
	p.allega(t, id, 1)
	e1 := emetti(t, p.v, id)                                                             // 24 mesi: scade il 2030-09-05
	e2 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "warranty_months", "12")) // 12 mesi: scade il 2029-09-05
	if s := colonneRevisione(t, p.d, e2.Revisione)["token_pubblico_scade_il"]; s != "2029-09-05T23:59:59.999999Z" {
		t.Fatalf("scadenza della correzione: %q", s)
	}
	apre := func(quando time.Time, cosa string, token string, corrente, foto, atteso bool) {
		t.Helper()
		p.o.Imposta(quando)
		const ip = "203.0.113.70" // le finestre delle righe non cambiano cosa si apre
		var err error
		var ok bool
		switch {
		case foto:
			var m *FotoLetta
			m, err = p.v.FotoGaranzia(ctx, token, "1", corrente, ip)
			ok = m != nil
		case corrente:
			_, err = p.v.VersioneCorrente(ctx, token, pubblico(ip))
			ok = err == nil
		default:
			_, err = p.v.PaginaGaranzia(ctx, token, pubblico(ip))
			ok = err == nil
		}
		if err != nil && !errors.Is(err, ErrGaranziaNonDisponibile) {
			t.Fatalf("%s: %v", cosa, err)
		}
		if ok != atteso {
			t.Errorf("%s alle %s: aperta %v, attesa %v", cosa, quando.Format(time.RFC3339Nano), ok, atteso)
		}
	}
	prima := time.Date(2029, 9, 5, 23, 59, 59, 999998000, time.UTC)
	scade := prima.Add(time.Microsecond)
	for _, c := range []struct {
		cosa            string
		token           string
		corrente, foto  bool
		primaOk, dopoOk bool
	}{
		{"pagina del QR nuovo", e2.Token, false, false, true, false},
		{"corrente dal QR vecchio", e1.Token, true, false, true, false},
		{"corrente dal QR nuovo", e2.Token, true, false, true, false},
		{"foto del QR nuovo", e2.Token, false, true, true, false},
		{"foto della corrente dal QR vecchio", e1.Token, true, true, true, false},
		{"pagina del QR vecchio", e1.Token, false, false, true, true},
		{"foto del QR vecchio", e1.Token, false, true, true, true},
	} {
		apre(prima, c.cosa, c.token, c.corrente, c.foto, c.primaOk)
		apre(scade, c.cosa, c.token, c.corrente, c.foto, c.dopoOk)
	}
	// Il QR vecchio scade un anno dopo, allo stesso modo.
	for _, foto := range []bool{false, true} {
		apre(time.Date(2030, 9, 5, 23, 59, 59, 999998000, time.UTC), "vecchio", e1.Token, false, foto, true)
		apre(time.Date(2030, 9, 5, 23, 59, 59, 999999000, time.UTC), "vecchio", e1.Token, false, foto, false)
	}
}

// inventario: VEN-24
// D-122 estesa alle foto della garanzia (risposta F del piano T4.13): una riga «viewed» per revisione servita, posizione e
// indirizzo ogni 15 minuti (la stessa foto dalla pagina del QR nuovo e dalla corrente del QR vecchio è la stessa riga);
// un secondo prima della fine della finestra niente, alla fine una nuova. Una riga «denied» per indirizzo ogni 15 minuti,
// qualunque token o posizione (la riga dice solo «unknown»). La finestra della pagina (D-160) è un'altra.
func TestRigaFotoGaranziaPerFinestra(t *testing.T) {
	p := provaConFoto(t)
	_, e1, e2, _, _ := garanziaConFoto(t, p)
	for range 10 {
		leggiFoto(t, p, e2.Token, "1", false, "192.0.2.80")
	}
	leggiFoto(t, p, e1.Token, "1", true, "192.0.2.80") // la stessa foto della stessa revisione: stessa riga
	leggiFoto(t, p, e2.Token, "2", false, "192.0.2.80")
	leggiFoto(t, p, e1.Token, "1", false, "192.0.2.80") // la foto 1 della revisione 1: un'altra riga
	leggiFoto(t, p, e2.Token, "1", false, "192.0.2.81") // un altro indirizzo
	for _, tk := range []string{strings.Repeat("B", 43), strings.Repeat("C", 43), "corto", e2.Token} {
		for _, pos := range []string{"9", "8", "01"} {
			if m := leggiFoto(t, p, tk, pos, false, "192.0.2.80"); m != nil {
				t.Fatal("servita")
			}
		}
	}
	if _, err := p.v.PaginaGaranzia(ctx, e2.Token, pubblico("192.0.2.80")); err != nil { // la riga della pagina c'è comunque
		t.Fatal(err)
	}
	attese := []string{fotoVista(e2.Revisione, 1), fotoVista(e2.Revisione, 2), fotoVista(e1.Revisione, 1),
		fotoVista(e2.Revisione, 1), fotoNegata}
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Fatalf("righe d'audit:\n%q\nattese\n%q", got, attese)
	}
	p.o.Sposta(FinestraRigaFotoGaranzia - time.Second)
	leggiFoto(t, p, e2.Token, "1", false, "192.0.2.80")
	leggiFoto(t, p, "corto", "1", false, "192.0.2.80")
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Fatalf("un secondo prima della fine:\n%q", got)
	}
	p.o.Sposta(time.Second)
	leggiFoto(t, p, e2.Token, "1", false, "192.0.2.80")
	leggiFoto(t, p, "corto", "1", false, "192.0.2.80")
	leggiFoto(t, p, "corto", "1", false, "192.0.2.82")
	attese = append(attese, fotoVista(e2.Revisione, 1), fotoNegata, fotoNegata)
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, attese) {
		t.Errorf("alla fine della finestra:\n%q\nattese\n%q", got, attese)
	}
	if FinestraRigaFotoGaranzia != 15*time.Minute {
		t.Errorf("finestra: %v", FinestraRigaFotoGaranzia)
	}
}

// inventario: VEN-24
// D-100 estesa alle foto della garanzia: con la riga d'audit che non si scrive, l'errore e niente byte (la pagina dà il
// 500), anche per un rifiuto; la finestra non si apre, quindi la lettura dopo il guasto scrive la riga. Con la riga già
// scritta nella sua finestra la foto si serve anche con il guasto. Il token mai nell'errore.
func TestFotoGaranziaSenzaRigaNonEsce(t *testing.T) {
	p := provaConFoto(t)
	_, _, e2, foto1, _ := garanziaConFoto(t, p)
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, c := range []struct{ token, pos string }{{e2.Token, "1"}, {e2.Token, "9"}, {strings.Repeat("D", 43), "1"}, {"corto", "1"}} {
		m, err := p.v.FotoGaranzia(ctx, c.token, c.pos, false, "192.0.2.90")
		if err == nil || m != nil {
			t.Errorf("%d caratteri, posizione %s: %v %v", len(c.token), c.pos, err, m)
		}
		if err != nil && strings.Contains(err.Error(), e2.Token) {
			t.Error("il token nell'errore")
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if got := righeFotoGaranzia(t, p); len(got) != 0 {
		t.Fatalf("righe scritte col guasto: %q", got)
	}
	if m := leggiFoto(t, p, e2.Token, "1", false, "192.0.2.90"); m == nil || !slices.Equal(m.Byte, foto1) {
		t.Fatal("dopo il guasto: non servita")
	}
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	if m := leggiFoto(t, p, e2.Token, "1", false, "192.0.2.90"); m == nil {
		t.Error("con la riga già scritta nella finestra: non servita")
	}
	if m, err := p.v.FotoGaranzia(ctx, e2.Token, "2", false, "192.0.2.90"); err == nil || m != nil {
		t.Errorf("un'altra foto col guasto: %v %v", err, m)
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	if got := righeFotoGaranzia(t, p); !slices.Equal(got, []string{fotoVista(e2.Revisione, 1)}) {
		t.Errorf("righe: %q", got)
	}
}

// inventario: VEN-24
// Senza l'archivio dei media nessuna foto: ErrSenzaArchivio, nessuna riga.
func TestFotoGaranziaSenzaArchivio(t *testing.T) {
	p := provaConFoto(t)
	_, _, e2, _, _ := garanziaConFoto(t, p)
	v := Nuove(p.d, p.o)
	if m, err := v.FotoGaranzia(ctx, e2.Token, "1", false, "192.0.2.95"); !errors.Is(err, ErrSenzaArchivio) || m != nil {
		t.Errorf("senza archivio: %v %v", err, m)
	}
	if got := righeFotoGaranzia(t, p); len(got) != 0 {
		t.Errorf("righe: %q", got)
	}
}

// inventario: VEN-24
// Tante letture insieme della stessa foto dallo stesso indirizzo: tutte hanno i byte e la riga è una sola; da due
// indirizzi una per indirizzo; tanti rifiuti insieme una riga «denied». Da far girare anche con -race.
func TestRigheFotoGaranziaConcorrenti(t *testing.T) {
	p := provaConFoto(t)
	_, _, e2, foto1, _ := garanziaConFoto(t, p)
	var wg sync.WaitGroup
	via := make(chan struct{})
	errori := make(chan error, 60)
	for i := range 60 {
		wg.Go(func() {
			<-via
			ip, pos := "192.0.2.100", "1"
			switch i % 3 {
			case 1:
				ip = "192.0.2.101"
			case 2:
				pos = "9"
			}
			m, err := p.v.FotoGaranzia(ctx, e2.Token, pos, false, ip)
			switch {
			case err != nil:
			case pos == "1" && (m == nil || !slices.Equal(m.Byte, foto1)):
				err = errors.New("foto non servita")
			case pos == "9" && m != nil:
				err = errors.New("foto 9 servita")
			}
			errori <- err
		})
	}
	close(via)
	wg.Wait()
	close(errori)
	for err := range errori {
		if err != nil {
			t.Error(err)
		}
	}
	got := righeFotoGaranzia(t, p)
	slices.Sort(got)
	want := []string{fotoNegata, fotoVista(e2.Revisione, 1), fotoVista(e2.Revisione, 1)}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("righe d'audit:\n%q\nattese\n%q", got, want)
	}
}

// inventario: VEN-24
// La griglia della pagina viene dalla stessa risposta dei byte (public_photo_positions/1): le posizioni delle foto della
// revisione mostrata, nell'ordine; la versione aggiornata quelle della corrente; mai quelle della bozza.
func TestPaginaGaranziaPosizioniFoto(t *testing.T) {
	p := provaConFoto(t)
	_, e1, e2, _, _ := garanziaConFoto(t, p)
	for _, c := range []struct {
		nome     string
		token    string
		corrente bool
		attese   []int64
	}{{"QR vecchio", e1.Token, false, []int64{1}}, {"QR nuovo", e2.Token, false, []int64{1, 2}},
		{"corrente dal QR vecchio", e1.Token, true, []int64{1, 2}}} {
		leggi := p.v.PaginaGaranzia
		if c.corrente {
			leggi = p.v.VersioneCorrente
		}
		g, err := leggi(ctx, c.token, pubblico("192.0.2.110"))
		if err != nil || !slices.Equal(g.PosizioniFoto, c.attese) {
			t.Errorf("%s: %v %v", c.nome, err, g.PosizioniFoto)
		}
	}
}

// inventario: VEN-24
// Il lucchetto della finestra (revisione della 163): cinquanta scritture insieme della stessa riga, chiamate direttamente
// (senza la lettura nel database che le distanzia), scrivono una riga sola; con un'altra chiave una sua. Senza il
// lucchetto ne escono decine anche senza -race.
func TestRigaFotoGaranziaLucchetto(t *testing.T) {
	p := provaConFoto(t)
	c := pubblico("")
	k := chiaveRigaFotoGaranzia{ip: "192.0.2.120", esito: "ok", revisione: 7, posizione: 1}
	var wg sync.WaitGroup
	via := make(chan struct{})
	errori := make(chan error, 51)
	for i := range 51 {
		wg.Go(func() {
			<-via
			kk := k
			if i == 50 {
				kk.posizione = 2
			}
			errori <- p.v.rigaFotoGaranzia(ctx, c, kk, "sale.public_photo_viewed", kk.revisione, map[string]any{"position": kk.posizione})
		})
	}
	close(via)
	wg.Wait()
	close(errori)
	for err := range errori {
		if err != nil {
			t.Fatal(err)
		}
	}
	got := righeFotoGaranzia(t, p)
	slices.Sort(got)
	if want := []string{fotoVista(7, 1), fotoVista(7, 2)}; !slices.Equal(got, want) {
		t.Errorf("righe: %d\n%q\nattese\n%q", len(got), got, want)
	}
}
