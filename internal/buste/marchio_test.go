package buste

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/imaging"
	"github.com/L0cutus/gestrip/internal/media"
)

// Il caricamento del logo (slice 171, ADM-05): Branding.replace/3 e Branding.preferences/0 dello standalone
// (go-baseline). Immagini inventate, generate qui; il disegno gira nel processo (disegnoNelProcesso), il figlio lo
// provano i test di imaging.

const azioneLogo = "branding.updated"

// disegnoNelProcesso è il disegnatore dei test: imaging.DisegnaMarchio nel processo, o l'errore dato.
type disegnoNelProcesso struct{ err error }

func (d disegnoNelProcesso) Marchio(_ context.Context, in []byte, s imaging.SceltaMarchio) (imaging.Marchio, error) {
	if d.err != nil {
		return imaging.Marchio{}, d.err
	}
	return imaging.DisegnaMarchio(in, s)
}

// conMarchio sono le buste con l'archivio e il disegnatore, il database e la cartella dei media.
func conMarchio(t *testing.T) (*Buste, *db.DB, string) {
	t.Helper()
	b, dir := conImmagini(t)
	b.ConMarchio(disegnoNelProcesso{})
	return b, b.d, dir
}

// moduloLogo sono i campi del modulo del logo dati, come testo.
func moduloLogo(kv ...string) ModuloLogo {
	m := ModuloLogo{}
	for i := 0; i+1 < len(kv); i += 2 {
		v := kv[i+1]
		switch kv[i] {
		case "modalita":
			m.Modalita = &v
		case "sfondo":
			m.Sfondo = &v
		case "margine":
			m.Margine = &v
		}
	}
	return m
}

// righeLogo sono le righe di immagini_negozio come «tipo nome mime byte chiave», in ordine di tipo.
func righeLogo(t *testing.T, d *db.DB) []string {
	t.Helper()
	r, err := d.Lettura.Query(`SELECT tipo, nome_file, tipo_mime, byte, chiave, lower(hex(sha256)) FROM immagini_negozio ORDER BY tipo`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var v []string
	for r.Next() {
		var tipo, nome, mime, chiave, impronta string
		var n int64
		if err := r.Scan(&tipo, &nome, &mime, &n, &chiave, &impronta); err != nil {
			t.Fatal(err)
		}
		if impronta != chiave {
			t.Errorf("%s: sha256 %s e chiave %s", tipo, impronta, chiave)
		}
		v = append(v, strings.Join([]string{tipo, nome, mime, chiave}, " "))
	}
	return v
}

// chiaviLogo sono le chiavi di immagini_negozio.
func chiaviLogo(t *testing.T, d *db.DB) []string {
	t.Helper()
	var v []string
	for _, r := range righeLogo(t, d) {
		v = append(v, r[strings.LastIndexByte(r, ' ')+1:])
	}
	return v
}

// sceltaSalvata sono le tre impostazioni del logo come stanno nella tabella («∅» se manca).
func sceltaSalvata(t *testing.T, d *db.DB) string {
	t.Helper()
	var out []string
	for _, k := range []string{ChiaveLogoModalita, ChiaveLogoSfondo, ChiaveLogoMargine} {
		var v string
		if err := d.Lettura.QueryRow(`SELECT valore FROM impostazioni WHERE chiave = ?`, k).Scan(&v); err != nil {
			v = "∅"
		}
		out = append(out, v)
	}
	return strings.Join(out, "|")
}

func chiaviInCoda(t *testing.T, d *db.DB) []string {
	t.Helper()
	r, err := d.Lettura.Query(`SELECT chiave FROM cancellazioni_media ORDER BY chiave`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	var v []string
	for r.Next() {
		var k string
		if err := r.Scan(&k); err != nil {
			t.Fatal(err)
		}
		v = append(v, k)
	}
	return v
}

// fileMedia sono i file dell'archivio (senza i temporanei).
func fileMedia(t *testing.T, dir string) []string {
	t.Helper()
	voci, err := os.ReadDir(dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var v []string
	for _, x := range voci {
		v = append(v, x.Name())
	}
	slices.Sort(v)
	return v
}

// inventario: ADM-05
// Un caricamento riuscito salva il logo JPEG e le due icone PNG nell'archivio e nelle tre righe di immagini_negozio (con
// il nome, il tipo, la dimensione e lo SHA-256 dei byte), le tre impostazioni della scelta e una riga «branding.updated»
// su «branding/logo» con la modalità, lo sfondo e il margine (come numero). Le immagini si rileggono subito; la versione
// del logo è la sua chiave; le preferenze del modulo sono la scelta salvata.
func TestLogoSostituito(t *testing.T) {
	b, d, dir := conMarchio(t)
	if p, err := b.PreferenzeLogo(ctx); err != nil || p != (SceltaLogo{Modalita: "centrato_sfondo", Sfondo: "#FFFFFF"}) {
		t.Fatalf("preferenze senza scelta: %+v %v", p, err)
	}
	s, err := b.SostituisciLogo(ctx, pngProva(t, 60), moduloLogo("modalita", "crop", "sfondo", "#abcDEF", "margine", "12.7"), chi)
	if err != nil {
		t.Fatal(err)
	}
	if s != (SceltaLogo{Modalita: "crop", Sfondo: "#abcDEF", Margine: 12}) {
		t.Errorf("scelta %+v", s)
	}
	righe := righeLogo(t, d)
	if len(righe) != 3 || !strings.HasPrefix(righe[0], "icon_192 icon-192.png image/png ") ||
		!strings.HasPrefix(righe[1], "icon_512 icon-512.png image/png ") || !strings.HasPrefix(righe[2], "logo logo.jpg image/jpeg ") {
		t.Fatalf("righe %q", righe)
	}
	for _, tipo := range []string{TipoLogo, TipoIcona192, TipoIcona512} {
		im, ok, err := b.LeggiImmagineNegozio(ctx, tipo)
		h := sha256.Sum256(im.Byte)
		if err != nil || !ok || hex.EncodeToString(h[:]) != im.Chiave {
			t.Errorf("%s non si rilegge: %v %v", tipo, ok, err)
		}
	}
	if v, _ := b.VersioneLogo(ctx); v != chiaviLogo(t, d)[2][:12] {
		t.Errorf("versione %q", v)
	}
	if got := sceltaSalvata(t, d); got != "crop|#abcDEF|12" {
		t.Errorf("impostazioni %s", got)
	}
	if got := ultimoAudit(t, d, azioneLogo); got != azioneLogo+`|branding|logo|ok|{"margine":12,"modalita":"crop","sfondo":"#abcDEF"}` {
		t.Errorf("audit %q", got)
	}
	if got := valore(t, d, `SELECT attore FROM eventi_audit WHERE azione = ?`, azioneLogo); got != chi.Attore {
		t.Errorf("attore %v", got)
	}
	if p, err := b.PreferenzeLogo(ctx); err != nil || p != s {
		t.Errorf("preferenze %+v %v", p, err)
	}
	if f := fileMedia(t, dir); len(f) != 3 {
		t.Errorf("file %q", f)
	}
	if c := chiaviInCoda(t, d); len(c) != 0 {
		t.Errorf("in coda %q", c)
	}
}

// inventario: ADM-05
// La scelta non si rifiuta mai: una modalità sconosciuta, un colore che non è #rrggbb e un margine illeggibile valgono i
// predefiniti; il margine è Float.parse/1 per intero, troncato e portato in 0-30. Lo stesso per le impostazioni salvate a
// mano (preferences/0).
func TestLogoScelteRiportate(t *testing.T) {
	b, d, _ := conMarchio(t)
	for _, c := range []struct {
		modulo ModuloLogo
		attesa SceltaLogo
	}{
		{ModuloLogo{}, SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		{moduloLogo("modalita", "tonda", "sfondo", "red", "margine", "abc"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		{moduloLogo("modalita", "stira", "sfondo", "#abc", "margine", "45"), SceltaLogo{"stira", "#FFFFFF", 30}},
		{moduloLogo("modalita", "centrato_trasparente", "sfondo", " #123456", "margine", "-3"), SceltaLogo{"centrato_trasparente", "#FFFFFF", 0}},
		{moduloLogo("modalita", "Crop", "sfondo", "#12345g", "margine", "5."), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		{moduloLogo("sfondo", "#123456\n", "margine", "1e1"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 10}},
		{moduloLogo("margine", "+7"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 7}},
		{moduloLogo("margine", " 5"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		{moduloLogo("margine", "29.99"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 29}},
		{moduloLogo("margine", ""), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		// Float.parse/1 dà :error oltre il massimo dei float (non +Inf, quindi 0, non 30).
		{moduloLogo("margine", "1e400"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		{moduloLogo("margine", "2e308"), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
		// 309 cifre senza esponente: lo standalone va in crash (ArgumentError, 500), qui vale 0.
		{moduloLogo("margine", strings.Repeat("9", 309)), SceltaLogo{"centrato_sfondo", "#FFFFFF", 0}},
	} {
		s, err := b.SostituisciLogo(ctx, pngProva(t, 20), c.modulo, chi)
		if err != nil || s != c.attesa {
			t.Errorf("%+v: %+v %v, attesa %+v", c.modulo, s, err, c.attesa)
		}
	}
	esegui(t, d, `UPDATE impostazioni SET valore = 'nessuna' WHERE chiave = ?`, ChiaveLogoModalita)
	esegui(t, d, `UPDATE impostazioni SET valore = '#ZZZZZZ' WHERE chiave = ?`, ChiaveLogoSfondo)
	esegui(t, d, `UPDATE impostazioni SET valore = '99' WHERE chiave = ?`, ChiaveLogoMargine)
	if p, err := b.PreferenzeLogo(ctx); err != nil || p != (SceltaLogo{"centrato_sfondo", "#FFFFFF", 30}) {
		t.Errorf("preferenze salvate a mano: %+v %v", p, err)
	}
}

// inventario: ADM-05
// Un secondo caricamento sostituisce le tre righe e mette in coda di cancellazione le chiavi vecchie che non usa più (la
// pulizia dei media le toglie); la stessa immagine con la stessa scelta non mette in coda niente.
func TestLogoVecchiInCoda(t *testing.T) {
	b, d, _ := conMarchio(t)
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 60), ModuloLogo{}, chi); err != nil {
		t.Fatal(err)
	}
	vecchie := chiaviLogo(t, d)
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 60), ModuloLogo{}, chi); err != nil {
		t.Fatal(err)
	}
	if c := chiaviInCoda(t, d); len(c) != 0 || !slices.Equal(chiaviLogo(t, d), vecchie) {
		t.Fatalf("stessa immagine: in coda %q", c)
	}
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 80), moduloLogo("modalita", "stira"), chi); err != nil {
		t.Fatal(err)
	}
	nuove := chiaviLogo(t, d)
	c := chiaviInCoda(t, d)
	slices.Sort(vecchie)
	if len(nuove) != 3 || !slices.Equal(c, vecchie) {
		t.Errorf("in coda %q, vecchie %q, nuove %q", c, vecchie, nuove)
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, azioneLogo); n != 3 {
		t.Errorf("righe d'audit %d", n)
	}
}

// inventario: ADM-05
// Un'immagine che il disegno rifiuta (non un'immagine, un formato non ammesso, troppi pixel, un file vuoto) o che il
// figlio non disegna per i suoi limiti (ErrRisorse: lo script dello standalone esce con 1 anche lì) è
// ErrLogoNonImmagine, e non cambia niente: nessuna riga, impostazione, audit, file o chiave in coda. Un figlio che non
// parte è ErrLogoFiglioNonPartito (il 500), e nemmeno lui cambia niente.
func TestLogoImmagineRifiutata(t *testing.T) {
	b, d, dir := conMarchio(t)
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 30), moduloLogo("modalita", "crop"), chi); err != nil {
		t.Fatal(err)
	}
	prima, scelta, file := righeLogo(t, d), sceltaSalvata(t, d), fileMedia(t, dir)
	for cosa, in := range map[string][]byte{
		"testo": []byte("non sono un'immagine"),
		"GIF":   []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;"),
		"vuoto": nil,
	} {
		if _, err := b.SostituisciLogo(ctx, in, ModuloLogo{}, chi); !errors.Is(err, ErrLogoNonImmagine) {
			t.Errorf("%s: %v", cosa, err)
		}
	}
	b.ConMarchio(disegnoNelProcesso{err: &imaging.ErroreRisorse{Causa: imaging.CausaCPU}})
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 30), ModuloLogo{}, chi); !errors.Is(err, ErrLogoNonImmagine) {
		t.Errorf("limiti del figlio: %v", err)
	}
	if !slices.Equal(righeLogo(t, d), prima) || sceltaSalvata(t, d) != scelta || !slices.Equal(fileMedia(t, dir), file) || len(chiaviInCoda(t, d)) != 0 {
		t.Error("un rifiuto ha cambiato qualcosa")
	}
	if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, azioneLogo); n != 1 {
		t.Errorf("righe d'audit %d", n)
	}
	// Il figlio che non parte (eseguibile mancante) non è un rifiuto: è ErrLogoFiglioNonPartito (il 500 dello
	// standalone, System.cmd con :enoent), e non cambia niente.
	b.ConMarchio(disegnoNelProcesso{err: &imaging.ErroreRisorse{Causa: imaging.CausaAvvio, Dettaglio: imaging.DettaglioNonPartito}})
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 30), ModuloLogo{}, chi); !errors.Is(err, ErrLogoFiglioNonPartito) || errors.Is(err, ErrLogoNonImmagine) {
		t.Errorf("figlio non partito: %v", err)
	}
	if !slices.Equal(righeLogo(t, d), prima) || sceltaSalvata(t, d) != scelta || !slices.Equal(fileMedia(t, dir), file) || len(chiaviInCoda(t, d)) != 0 {
		t.Error("il figlio non partito ha cambiato qualcosa")
	}
	// Senza archivio o senza disegnatore non si salva niente.
	senza, _, _ := prova(t)
	if _, err := senza.SostituisciLogo(ctx, pngProva(t, 30), ModuloLogo{}, chi); !errors.Is(err, ErrLogoNonSalvato) {
		t.Errorf("senza disegnatore: %v", err)
	}
}

// inventario: ADM-05
// Tutto o niente: un guasto a metà della transazione (la terza riga rifiutata, o l'audit) annulla le righe, le
// impostazioni e l'audit, e mette in coda le chiavi appena scritte (non quelle del logo in uso): dopo la pulizia
// dei media restano solo i file del logo di prima. ErrLogoNonSalvato. Lo stesso con l'archivio che non salva.
func TestLogoTuttoONiente(t *testing.T) {
	for _, guasto := range []string{
		`CREATE TRIGGER no_logo BEFORE INSERT ON immagini_negozio WHEN NEW.tipo = 'icon_512' BEGIN SELECT RAISE(ABORT, 'no'); END`,
		`CREATE TRIGGER no_logo BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'branding.updated' BEGIN SELECT RAISE(ABORT, 'no'); END`,
	} {
		b, d, dir := conMarchio(t)
		if _, err := b.SostituisciLogo(ctx, pngProva(t, 30), moduloLogo("modalita", "crop"), chi); err != nil {
			t.Fatal(err)
		}
		prima, scelta, file := righeLogo(t, d), sceltaSalvata(t, d), fileMedia(t, dir)
		esegui(t, d, guasto)
		if _, err := b.SostituisciLogo(ctx, pngProva(t, 50), moduloLogo("modalita", "stira", "margine", "9"), chi); !errors.Is(err, ErrLogoNonSalvato) {
			t.Fatalf("%s: %v", guasto, err)
		}
		if !slices.Equal(righeLogo(t, d), prima) || sceltaSalvata(t, d) != scelta {
			t.Errorf("%s: righe o impostazioni cambiate", guasto)
		}
		if n := conta(t, d, `SELECT count(*) FROM eventi_audit WHERE azione = ?`, azioneLogo); n != 1 {
			t.Errorf("%s: righe d'audit %d", guasto, n)
		}
		c := chiaviInCoda(t, d)
		if len(c) != 3 || slices.ContainsFunc(c, func(k string) bool { return slices.Contains(chiaviLogo(t, d), k) }) {
			t.Errorf("%s: in coda %q", guasto, c)
		}
		if err := media.NuovaPulizia(d, b.archivio, nil).CancellaInCoda(ctx); err != nil {
			t.Fatal(err)
		}
		if f := fileMedia(t, dir); !slices.Equal(f, file) {
			t.Errorf("%s: dopo la pulizia %q, prima %q", guasto, f, file)
		}
	}
	// L'archivio non salva (la cartella è un file): niente righe, niente impostazioni.
	b, d, dir := conMarchio(t)
	if err := os.WriteFile(dir, []byte("non una cartella"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SostituisciLogo(ctx, pngProva(t, 30), ModuloLogo{}, chi); !errors.Is(err, ErrLogoNonSalvato) {
		t.Errorf("archivio guasto: %v", err)
	}
	if len(righeLogo(t, d)) != 0 || sceltaSalvata(t, d) != "∅|∅|∅" {
		t.Error("archivio guasto: scritto qualcosa")
	}
}
