package vendite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
)

// Le foto delle vendite (slice 151, VEN-08, VEN-09, VEN-10), come SalePhotos e sale_photos_test.exs,
// sale_photo_audience_test.exs dello standalone a go-baseline. Le immagini si fanno qui (PNG di 2×2 pixel di un colore):
// niente foto vere. La normalizzazione gira nel processo del test (in produzione nel figlio, imaging.Lavoratore).

// normalizzaQui è il normalizzatore dei test, nel processo.
type normalizzaQui struct{}

func (normalizzaQui) Normalizza(_ context.Context, in []byte) ([]byte, error) {
	return imaging.Normalizza(in)
}

// normalizzaGuasto risponde sempre con l'errore dato.
type normalizzaGuasto struct{ err error }

func (n normalizzaGuasto) Normalizza(context.Context, []byte) ([]byte, error) { return nil, n.err }

type provaFoto struct {
	v        *Vendite
	d        *db.DB
	archivio *media.Archivio
	dir      string
	o        *clock.Finto
}

func provaConFoto(t *testing.T) provaFoto {
	t.Helper()
	v, d, o := provaConOrologio(t)
	dir := t.TempDir()
	a := media.Nuovo(filepath.Join(dir, "media"))
	return provaFoto{v: v.ConFoto(a, normalizzaQui{}), d: d, archivio: a, dir: dir, o: o}
}

// immagine è un PNG di 2×2 pixel del colore n (n diverso, file diverso dopo la normalizzazione), scritto in un file del
// caricamento; dà il percorso.
func (p provaFoto) immagine(t *testing.T, n int) string {
	t.Helper()
	m := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for x := range 2 {
		for y := range 2 {
			m.Set(x, y, color.RGBA{R: uint8(n * 37), G: uint8(255 - n*29), B: uint8(n * 11), A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return p.file(t, b.Bytes())
}

// file scrive i byte dati in un file del caricamento nuovo e dà il percorso.
func (p provaFoto) file(t *testing.T, b []byte) string {
	t.Helper()
	f, err := os.CreateTemp(p.dir, "caricamento-")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return f.Name()
}

// fileNellArchivio sono i file con il nome di una chiave nell'archivio.
func (p provaFoto) fileNellArchivio(t *testing.T) int {
	t.Helper()
	voci, err := os.ReadDir(p.archivio.Cartella())
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, x := range voci {
		if media.ChiaveValida(x.Name()) {
			n++
		}
	}
	return n
}

// allega allega l'immagine n alla vendita id e dà la posizione.
func (p provaFoto) allega(t *testing.T, id int64, n int) int64 {
	t.Helper()
	pos, err := p.v.FotoAllegata(ctx, id, p.immagine(t, n), chi)
	if err != nil {
		t.Fatalf("immagine %d: %v", n, err)
	}
	return pos
}

func posizioni(ff []Foto) []int64 {
	v := []int64{}
	for _, f := range ff {
		v = append(v, f.Posizione)
	}
	return v
}

func (p provaFoto) visibili(t *testing.T, id int64) []Foto {
	t.Helper()
	ff, err := p.v.FotoVisibili(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return ff
}

// fotoBozza scrive a mano una foto della bozza con la chiave dei byte dati (salvati nell'archivio).
func (p provaFoto) fotoBozza(t *testing.T, id, pos int64, b []byte) string {
	t.Helper()
	k, err := p.archivio.Salva(b)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	eseguiSQL(t, p.d, `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
		VALUES (?, ?, ?, 'photo.jpg', 'image/jpeg', ?, ?, ?)`, id, pos, k, len(b), h[:], istanteProva)
	return k
}

// revisioneConFoto scrive la revisione n della vendita con le foto date (posizione → byte), e il sigillo se sigillata.
func (p provaFoto) revisioneConFoto(t *testing.T, id, n int64, sigillata bool, foto map[int64][]byte) int64 {
	t.Helper()
	r := revisione(t, p.d, id, n, "2026-10-15", "Anello di prova")
	for pos, b := range foto {
		k, err := p.archivio.Salva(b)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		eseguiSQL(t, p.d, `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte,
			sha256, creato_il) VALUES (?, ?, ?, 'photo.jpg', 'image/jpeg', ?, ?, ?)`, r, pos, k, len(b), h[:], istanteProva)
	}
	if sigillata {
		eseguiSQL(t, p.d, `INSERT INTO sigilli_revisioni_vendite (revisione_vendita_id, sigillata_il) VALUES (?, ?)`, r, istanteProva)
	}
	return r
}

// righeAudit sono le righe dell'azione data per la vendita id come «esito dati».
func righeAudit(t *testing.T, d *db.DB, azione string, id int64) []string {
	t.Helper()
	righe, err := d.Lettura.Query(`SELECT esito, dati, attore, risorsa, coalesce(ip, '-'), coalesce(user_agent, '-') FROM eventi_audit
		WHERE azione = ? AND id_risorsa = ? ORDER BY id`, azione, sid(id))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var esito, dati, attore, risorsa, ip, ua string
		if err := righe.Scan(&esito, &dati, &attore, &risorsa, &ip, &ua); err != nil {
			t.Fatal(err)
		}
		if attore != chi.Attore || risorsa != "sale" || ip != "-" || ua != "-" {
			t.Errorf("%s: attore %q risorsa %q ip %q user_agent %q", azione, attore, risorsa, ip, ua)
		}
		v = append(v, esito+" "+dati)
	}
	return v
}

// inventario: VEN-08
// Sei foto nelle posizioni da 1 a 6, ognuna normalizzata in JPEG («photo.jpg», image/jpeg), archiviata con la chiave del
// suo SHA-256 e con la riga sale.photo_added con la posizione; la settima è ErrTroppeFoto, senza riga, senza file e
// senza audit.
func TestFotoAllegataSeiPosizioni(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	for n := 1; n <= MaxFotoBozza; n++ {
		if pos := p.allega(t, id, n); pos != int64(n) {
			t.Fatalf("foto %d alla posizione %d", n, pos)
		}
	}
	righe, err := p.d.Lettura.Query(`SELECT posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il FROM foto_vendite
		WHERE vendita_id = ? ORDER BY posizione`, id)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for righe.Next() {
		var pos, dim int64
		var k, nome, tipo, il string
		var h []byte
		if err := righe.Scan(&pos, &k, &nome, &tipo, &dim, &h, &il); err != nil {
			t.Fatal(err)
		}
		n++
		b, err := p.archivio.Leggi(k)
		if err != nil {
			t.Fatalf("posizione %d: %v", pos, err)
		}
		s := sha256.Sum256(b)
		if hex.EncodeToString(s[:]) != k || !bytes.Equal(h, s[:]) || int64(len(b)) != dim || media.TipoImmagine(b) != media.TipoJPEG ||
			nome != "photo.jpg" || tipo != "image/jpeg" || il != "2026-11-20T09:00:00.000000Z" {
			t.Errorf("posizione %d: chiave %s nome %q tipo %q byte %d/%d ora %s", pos, k, nome, tipo, dim, len(b), il)
		}
	}
	_ = righe.Close()
	if n != MaxFotoBozza || p.fileNellArchivio(t) != MaxFotoBozza {
		t.Fatalf("%d righe, %d file", n, p.fileNellArchivio(t))
	}
	want := []string{}
	for i := 1; i <= MaxFotoBozza; i++ {
		want = append(want, "ok {\"position\":"+sid(int64(i))+"}")
	}
	if got := righeAudit(t, p.d, "sale.photo_added", id); !slices.Equal(got, want) {
		t.Errorf("audit %v", got)
	}
	if _, err := p.v.FotoAllegata(ctx, id, p.immagine(t, 7), chi); !errors.Is(err, ErrTroppeFoto) {
		t.Errorf("settima: %v", err)
	}
	if conta(t, p.d, `SELECT count(*) FROM foto_vendite`) != MaxFotoBozza || p.fileNellArchivio(t) != MaxFotoBozza ||
		len(righeAudit(t, p.d, "sale.photo_added", id)) != MaxFotoBozza {
		t.Error("la settima ha lasciato qualcosa")
	}
}

// inventario: VEN-08, VEN-09
// La posizione è la prima libera fra 1 e 6: tolte la 2 e la 5, le foto nuove vanno alla 2, poi alla 5, poi alla 7 no.
// Le foto di un'altra bozza non contano.
func TestFotoAllegataPrimaPosizioneLibera(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	altra := crea(t, p.v, minimo())
	p.allega(t, altra, 20)
	for n := 1; n <= MaxFotoBozza; n++ {
		p.allega(t, id, n)
	}
	for _, pos := range []string{"5", "2"} {
		if err := p.v.RimuoviFoto(ctx, id, pos, chi); err != nil {
			t.Fatal(err)
		}
	}
	if got := posizioni(p.visibili(t, id)); !slices.Equal(got, []int64{1, 3, 4, 6}) {
		t.Fatalf("dopo la rimozione %v", got)
	}
	if pos := p.allega(t, id, 8); pos != 2 {
		t.Errorf("prima libera %d, attesa 2", pos)
	}
	if pos := p.allega(t, id, 9); pos != 5 {
		t.Errorf("seconda libera %d, attesa 5", pos)
	}
	if _, err := p.v.FotoAllegata(ctx, id, p.immagine(t, 10), chi); !errors.Is(err, ErrTroppeFoto) {
		t.Errorf("settima: %v", err)
	}
	if got := posizioni(p.visibili(t, altra)); !slices.Equal(got, []int64{1}) {
		t.Errorf("l'altra bozza: %v", got)
	}
}

// inventario: VEN-08
// I rifiuti di attach/3: una vendita emessa o chiusa (ErrNonInBozza), nel cestino, che non c'è, l'id 0 (ErrVenditaNonTrovata);
// un'immagine non valida (un SVG, byte a caso, un file vuoto: imaging.ErrImmagine), un file che non c'è o è un link
// (ErrFileCaricamento), il normalizzatore che non ce la fa adesso (il suo errore), senza archivio (ErrSenzaArchivio).
// Nessuna riga, nessun file, nessun audit.
func TestFotoAllegataRifiuti(t *testing.T) {
	p := provaConFoto(t)
	emessa := metti(t, p.d, vendita{anno: 2026, numero: 1})
	chiusa := metti(t, p.d, vendita{anno: 2026, numero: 2, stato: StatoReso})
	cestino := metti(t, p.d, vendita{cestino: true})
	bozza := crea(t, p.v, minimo())
	for nome, c := range map[string]struct {
		id  int64
		err error
	}{"emessa": {emessa, ErrNonInBozza}, "chiusa": {chiusa, ErrNonInBozza}, "cestino": {cestino, ErrVenditaNonTrovata},
		"assente": {999, ErrVenditaNonTrovata}, "zero": {0, ErrVenditaNonTrovata}} {
		if _, err := p.v.FotoAllegata(ctx, c.id, p.immagine(t, 1), chi); !errors.Is(err, c.err) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	for nome, b := range map[string][]byte{"svg": []byte("<svg onload='alert(1)'></svg>"), "a caso": []byte("non un'immagine"),
		"vuoto": {}} {
		if _, err := p.v.FotoAllegata(ctx, bozza, p.file(t, b), chi); !errors.Is(err, imaging.ErrImmagine) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if _, err := p.v.FotoAllegata(ctx, bozza, filepath.Join(p.dir, "manca"), chi); !errors.Is(err, ErrFileCaricamento) {
		t.Errorf("file che manca: %v", err)
	}
	link := filepath.Join(p.dir, "link")
	if err := os.Symlink(p.immagine(t, 2), link); err != nil {
		t.Fatal(err)
	}
	if _, err := p.v.FotoAllegata(ctx, bozza, link, chi); !errors.Is(err, ErrFileCaricamento) {
		t.Errorf("link: %v", err)
	}
	guasto := errors.Join(imaging.ErrRisorse, errors.New("figlio fermo"))
	p.v.normalizzatore = normalizzaGuasto{guasto}
	if _, err := p.v.FotoAllegata(ctx, bozza, p.immagine(t, 3), chi); !errors.Is(err, imaging.ErrRisorse) {
		t.Errorf("figlio: %v", err)
	}
	senza := Nuove(p.d, nil)
	if _, err := senza.FotoAllegata(ctx, bozza, p.immagine(t, 4), chi); !errors.Is(err, ErrSenzaArchivio) {
		t.Errorf("senza archivio: %v", err)
	}
	if _, err := Nuove(p.d, nil).ConFoto(p.archivio, nil).FotoAllegata(ctx, bozza, p.immagine(t, 4), chi); !errors.Is(err, ErrSenzaArchivio) {
		t.Errorf("senza normalizzatore: %v", err)
	}
	if conta(t, p.d, `SELECT count(*) FROM foto_vendite`)+conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.photo_added'`) != 0 ||
		p.fileNellArchivio(t) != 0 {
		t.Error("un rifiuto ha lasciato qualcosa")
	}
}

// inventario: VEN-08, VEN-09, VEN-32
// Se la riga d'audit non si scrive niente cambia: la foto non si registra (il file resta orfano nell'archivio, come nello
// standalone) e la rimozione non toglie la riga.
func TestFotoSenzaAuditNienteCambia(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	if _, err := p.v.FotoAllegata(ctx, id, p.immagine(t, 2), chi); err == nil {
		t.Error("foto allegata senza audit")
	}
	if err := p.v.RimuoviFoto(ctx, id, "1", chi); err == nil || errors.Is(err, ErrFotoNonTrovata) {
		t.Errorf("rimozione senza audit: %v", err)
	}
	if got := posizioni(p.visibili(t, id)); !slices.Equal(got, []int64{1}) {
		t.Errorf("foto %v", got)
	}
	if p.fileNellArchivio(t) != 2 {
		t.Errorf("file %d: l'orfano resta alla pulizia", p.fileNellArchivio(t))
	}
}

// inventario: VEN-09
// remove/3: la posizione scritta come to_string/1 («1»; non «01», «+1», « 1», «1.0», «»), una che non c'è, una vendita
// emessa, nel cestino o che non c'è: errori, niente tolto, niente audit. Riuscita: via la riga con sale.photo_removed e
// la posizione, la foto non si legge più; il file resta nell'archivio, orfano solo se nessun'altra riga lo usa.
func TestRimuoviFoto(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	p.allega(t, id, 2)
	for _, pos := range []string{"01", "+1", " 1", "1 ", "1.0", "", "3", "0", "-1"} {
		if err := p.v.RimuoviFoto(ctx, id, pos, chi); !errors.Is(err, ErrFotoNonTrovata) {
			t.Errorf("posizione %q: %v", pos, err)
		}
	}
	emessa := metti(t, p.d, vendita{anno: 2026, numero: 1})
	p.fotoBozza(t, emessa, 1, []byte("byte inventati della bozza"))
	cestino := metti(t, p.d, vendita{cestino: true})
	p.fotoBozza(t, cestino, 1, []byte("byte inventati del cestino"))
	for nome, c := range map[string]struct {
		id  int64
		err error
	}{"emessa": {emessa, ErrNonInBozza}, "cestino": {cestino, ErrVenditaNonTrovata}, "assente": {999, ErrVenditaNonTrovata}} {
		if err := p.v.RimuoviFoto(ctx, c.id, "1", chi); !errors.Is(err, c.err) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if conta(t, p.d, `SELECT count(*) FROM foto_vendite`) != 4 || conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.photo_removed'`) != 0 {
		t.Fatal("un rifiuto ha tolto qualcosa")
	}
	chiave := p.visibili(t, id)[0].Chiave
	if err := p.v.RimuoviFoto(ctx, id, "1", chi); err != nil {
		t.Fatal(err)
	}
	if got := posizioni(p.visibili(t, id)); !slices.Equal(got, []int64{2}) {
		t.Errorf("dopo %v", got)
	}
	if got := righeAudit(t, p.d, "sale.photo_removed", id); !slices.Equal(got, []string{`ok {"position":1}`}) {
		t.Errorf("audit %v", got)
	}
	if m, err := p.v.LeggiFotoPersonale(ctx, id, "1", chi); err != nil || m != nil {
		t.Errorf("la foto tolta si legge ancora: %v %v", m, err)
	}
	if _, err := p.archivio.Leggi(chiave); err != nil {
		t.Errorf("il file della foto tolta non c'è più: %v", err)
	}
	if usata, err := media.Usata(ctx, p.d.Lettura, chiave); err != nil || usata {
		t.Errorf("il file della foto tolta è ancora usato: %v %v", usata, err)
	}
}

// inventario: VEN-09, VEN-10
// Una foto tolta dalla bozza il cui file usa anche la revisione di un'altra vendita (stesso indirizzo di contenuto): il
// file resta usato, quindi la raccolta degli orfani della 144 non lo tocca (media.Riferimenti conta foto_vendite e
// foto_revisioni_vendite).
func TestRimuoviFotoFileDiUnaRevisione(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	ff := p.visibili(t, id)
	b, err := p.archivio.Leggi(ff[0].Chiave)
	if err != nil {
		t.Fatal(err)
	}
	emessa := metti(t, p.d, vendita{anno: 2026, numero: 1})
	p.revisioneConFoto(t, emessa, 1, true, map[int64][]byte{1: b})
	if err := p.v.RimuoviFoto(ctx, id, "1", chi); err != nil {
		t.Fatal(err)
	}
	if usata, err := media.Usata(ctx, p.d.Lettura, ff[0].Chiave); err != nil || !usata {
		t.Errorf("il file della revisione non risulta usato: %v %v", usata, err)
	}
	if !slices.ContainsFunc(media.Riferimenti, func(r media.Riferimento) bool { return r.Tabella == "foto_vendite" && r.Colonna == "chiave" }) ||
		!slices.ContainsFunc(media.Riferimenti, func(r media.Riferimento) bool {
			return r.Tabella == "foto_revisioni_vendite" && r.Colonna == "chiave"
		}) {
		t.Error("le foto delle vendite non sono fra i riferimenti dell'archivio")
	}
}

// inventario: VEN-10
// Il rischio della slice: dopo l'emissione le foto della bozza non escono mai. Una vendita emessa con le sue foto della
// bozza ancora nella tabella (l'emissione le copia, non le sposta) e una revisione corrente con altre foto: la griglia e i
// byte sono quelli della revisione corrente (la più alta sigillata; non una più alta senza sigillo), mai quelli della
// bozza, nemmeno a una posizione che solo la bozza ha. Una vendita chiusa lo stesso; una emessa senza revisione
// sigillata non ha foto (chiude).
func TestFotoDiUnaVenditaEmessaSoloDellaRevisione(t *testing.T) {
	p := provaConFoto(t)
	emessa := metti(t, p.d, vendita{anno: 2026, numero: 1})
	p.fotoBozza(t, emessa, 1, []byte("bozza uno, inventata"))
	p.fotoBozza(t, emessa, 2, []byte("bozza due, inventata"))
	p.fotoBozza(t, emessa, 3, []byte("bozza tre, inventata"))
	p.revisioneConFoto(t, emessa, 1, true, map[int64][]byte{1: []byte("revisione uno, vecchia"), 2: []byte("revisione due, vecchia")})
	p.revisioneConFoto(t, emessa, 2, true, map[int64][]byte{1: []byte("revisione uno, corrente"), 3: []byte("revisione tre, corrente")})
	p.revisioneConFoto(t, emessa, 3, false, map[int64][]byte{1: []byte("revisione uno, aperta"), 2: []byte("revisione due, aperta")})
	chiusa := metti(t, p.d, vendita{anno: 2026, numero: 2, stato: StatoAnnullata})
	p.fotoBozza(t, chiusa, 1, []byte("bozza della chiusa"))
	p.revisioneConFoto(t, chiusa, 1, true, map[int64][]byte{2: []byte("revisione della chiusa")})
	senzaSigillo := metti(t, p.d, vendita{anno: 2026, numero: 3})
	p.fotoBozza(t, senzaSigillo, 1, []byte("bozza senza sigillo"))
	p.revisioneConFoto(t, senzaSigillo, 1, false, map[int64][]byte{1: []byte("revisione senza sigillo")})

	leggi := func(id int64, pos string) string {
		t.Helper()
		m, err := p.v.LeggiFotoPersonale(ctx, id, pos, chi)
		if err != nil {
			t.Fatal(err)
		}
		if m == nil {
			return "negata"
		}
		return string(m.Byte)
	}
	for _, c := range []struct {
		id          int64
		pos, atteso string
	}{{emessa, "1", "revisione uno, corrente"}, {emessa, "2", "negata"}, {emessa, "3", "revisione tre, corrente"},
		{chiusa, "1", "negata"}, {chiusa, "2", "revisione della chiusa"}, {senzaSigillo, "1", "negata"}} {
		if got := leggi(c.id, c.pos); got != c.atteso {
			t.Errorf("vendita %d posizione %s: %q, atteso %q", c.id, c.pos, got, c.atteso)
		}
	}
	for _, c := range []struct {
		id     int64
		attese []int64
	}{{emessa, []int64{1, 3}}, {chiusa, []int64{2}}, {senzaSigillo, []int64{}}} {
		if got := posizioni(p.visibili(t, c.id)); !slices.Equal(got, c.attese) {
			t.Errorf("griglia di %d: %v, attese %v", c.id, got, c.attese)
		}
		if got := posizioni(scheda(t, p.v, c.id).Foto); !slices.Equal(got, c.attese) {
			t.Errorf("scheda di %d: %v, attese %v", c.id, got, c.attese)
		}
	}
	// Le foto della revisione sono della revisione: «Rimuovi» e il caricamento non le toccano.
	if err := p.v.RimuoviFoto(ctx, emessa, "1", chi); !errors.Is(err, ErrNonInBozza) {
		t.Errorf("rimozione da un'emessa: %v", err)
	}
}

// inventario: VEN-10, VEN-32
// read_staff/4: ogni lettura scrive la sua riga sale.staff_photo_viewed con l'id della vendita, «ok» o «denied», dati
// {} e il solo attore (il contesto del controller). Negate con la riga: posizione che non c'è o scritta diversa, vendita
// nel cestino o che non c'è, file guasto. Il tipo è quello dei byte (JPEG, PNG; «application/octet-stream» per byte
// senza firma), non quello della riga. Di una bozza le foto della bozza.
func TestLeggiFotoPersonale(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	pngByte := []byte("\x89PNG\r\n\x1a\ninventato")
	p.fotoBozza(t, id, 2, pngByte)
	p.fotoBozza(t, id, 3, []byte("senza firma"))
	guasto := p.fotoBozza(t, id, 4, []byte("da guastare"))
	if err := os.Chmod(filepath.Join(p.archivio.Cartella(), guasto), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.archivio.Cartella(), guasto), []byte("guasto"), 0o600); err != nil {
		t.Fatal(err)
	}
	cestino := metti(t, p.d, vendita{cestino: true})
	p.fotoBozza(t, cestino, 1, []byte("foto del cestino"))
	tipi := map[string]string{}
	for _, pos := range []string{"1", "2", "3"} {
		m, err := p.v.LeggiFotoPersonale(ctx, id, pos, chi)
		if err != nil || m == nil {
			t.Fatalf("posizione %s: %v %v", pos, m, err)
		}
		tipi[pos] = m.Tipo
	}
	if tipi["1"] != "image/jpeg" || tipi["2"] != "image/png" || tipi["3"] != "application/octet-stream" {
		t.Errorf("tipi %v", tipi)
	}
	for _, pos := range []string{"4", "5", "01", "+1", "", "uno"} {
		if m, err := p.v.LeggiFotoPersonale(ctx, id, pos, chi); err != nil || m != nil {
			t.Errorf("posizione %q: %v %v", pos, m, err)
		}
	}
	for _, v := range []int64{cestino, 999} {
		if m, err := p.v.LeggiFotoPersonale(ctx, v, "1", chi); err != nil || m != nil {
			t.Errorf("vendita %d: %v %v", v, m, err)
		}
	}
	want := []string{"ok {}", "ok {}", "ok {}", "denied {}", "denied {}", "denied {}", "denied {}", "denied {}", "denied {}"}
	if got := righeAudit(t, p.d, "sale.staff_photo_viewed", id); !slices.Equal(got, want) {
		t.Errorf("righe %v", got)
	}
	for _, v := range []int64{cestino, 999} {
		if got := righeAudit(t, p.d, "sale.staff_photo_viewed", v); !slices.Equal(got, []string{"denied {}"}) {
			t.Errorf("righe di %d: %v", v, got)
		}
	}
	if senza, err := Nuove(p.d, nil).LeggiFotoPersonale(ctx, id, "1", chi); !errors.Is(err, ErrSenzaArchivio) || senza != nil {
		t.Errorf("senza archivio: %v %v", senza, err)
	}
}

// inventario: VEN-10, VEN-32
// D-100 anche qui: se la riga d'audit non si scrive la lettura è un errore senza byte, per una foto concessa e per una
// negata; e un database che non risponde è un errore, senza riga.
func TestLeggiFotoPersonaleSenzaAuditNienteByte(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	p.allega(t, id, 1)
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	for _, pos := range []string{"1", "2"} {
		if m, err := p.v.LeggiFotoPersonale(ctx, id, pos, audit.Contesto{Attore: "chi@example.test"}); err == nil || m != nil {
			t.Errorf("posizione %s: %v %v", pos, m, err)
		}
	}
	eseguiSQL(t, p.d, `DROP TRIGGER audit_rotto`)
	eseguiSQL(t, p.d, `ALTER TABLE foto_vendite RENAME TO foto_vendite_via`)
	if m, err := p.v.LeggiFotoPersonale(ctx, id, "1", chi); err == nil || m != nil {
		t.Errorf("database guasto: %v %v", m, err)
	}
	if n := conta(t, p.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'sale.staff_photo_viewed'`); n != 0 {
		t.Errorf("%d righe", n)
	}
}

// inventario: VEN-10
// FotoVisibili e la scheda: una bozza senza foto ha la griglia vuota; una vendita nel cestino o che non c'è è
// ErrVenditaNonTrovata.
func TestFotoVisibiliVuoteENonTrovate(t *testing.T) {
	p := provaConFoto(t)
	id := crea(t, p.v, minimo())
	if got := p.visibili(t, id); len(got) != 0 {
		t.Errorf("bozza vuota: %v", got)
	}
	if s := scheda(t, p.v, id); len(s.Foto) != 0 {
		t.Errorf("scheda: %v", s.Foto)
	}
	cestino := metti(t, p.d, vendita{cestino: true})
	for _, v := range []int64{cestino, 999} {
		if _, err := p.v.FotoVisibili(ctx, v); !errors.Is(err, ErrVenditaNonTrovata) {
			t.Errorf("vendita %d: %v", v, err)
		}
	}
}

// inventario: VEN-10, VEN-26
// Una revisione corrente con il link revocato mostra ancora le sue foto al personale (visible/2 con :staff non guarda la
// revoca: la revoca chiude solo la pagina pubblica), nella griglia, nella scheda e nei byte.
func TestFotoDiUnaRevisioneRevocata(t *testing.T) {
	p := provaConFoto(t)
	emessa := metti(t, p.d, vendita{anno: 2026, numero: 1})
	r := p.revisioneConFoto(t, emessa, 1, true, map[int64][]byte{1: []byte("revisione revocata, inventata")})
	eseguiSQL(t, p.d, `INSERT INTO revoche_revisioni_vendite (revisione_vendita_id, motivo, revocata_il) VALUES (?, 'QR sbagliato', ?)`,
		r, istanteProva)
	if got := posizioni(p.visibili(t, emessa)); !slices.Equal(got, []int64{1}) {
		t.Errorf("griglia %v", got)
	}
	s := scheda(t, p.v, emessa)
	if len(s.Revisioni) != 1 || s.Revisioni[0].Revoca == nil || !slices.Equal(posizioni(s.Foto), []int64{1}) {
		t.Errorf("scheda: revisioni %+v, foto %v", s.Revisioni, posizioni(s.Foto))
	}
	if m, err := p.v.LeggiFotoPersonale(ctx, emessa, "1", chi); err != nil || m == nil || string(m.Byte) != "revisione revocata, inventata" {
		t.Errorf("lettura: %v %v", m, err)
	}
}
