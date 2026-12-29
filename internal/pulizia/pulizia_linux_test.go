package pulizia

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/aggiornamenti"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// adesso è l'ora dei giri di prova (UTC).
var adesso = time.Date(2027, 3, 31, 10, 0, 0, 0, time.UTC)

func id(n int) string { return fmt.Sprintf("%032x", n) }

// prova è una cartella dei dati con il file di stato dell'aiutante accanto.
type prova struct {
	p    *Pulitore
	dati string
}

func nuovaProva(t *testing.T) *prova {
	t.Helper()
	dati := t.TempDir()
	d, err := db.Apri(filepath.Join(t.TempDir(), "gestrip.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.Chiudi() })
	if _, err := d.Migra(context.Background(), clock.NuovoFinto(adesso)); err != nil {
		t.Fatal(err)
	}
	return &prova{dati: dati, p: &Pulitore{Dati: dati, Database: scambio.NomeDatabase,
		FileStato: filepath.Join(t.TempDir(), "stato.json"), Download: filepath.Join(dati, "aggiornamenti"),
		DB: d, Audit: audit.Nuovo(d, clock.NuovoFinto(adesso))}}
}

// righe conta le righe dell'audit con quell'azione.
func (x *prova) righe(t *testing.T, azione string) int {
	t.Helper()
	var n int
	if err := x.p.DB.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit WHERE azione = ?`, azione).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (x *prova) cartella(t *testing.T, rel ...string) string {
	t.Helper()
	p := filepath.Join(append([]string{x.dati}, rel...)...)
	if err := os.MkdirAll(p, 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}

func (x *prova) file(t *testing.T, rel ...string) string {
	t.Helper()
	p := filepath.Join(append([]string{x.dati}, rel...)...)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("dati"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func (x *prova) presente(t *testing.T, rel ...string) bool {
	t.Helper()
	_, err := os.Lstat(filepath.Join(append([]string{x.dati}, rel...)...))
	return err == nil
}

func (x *prova) stato(t *testing.T, sc aggiorna.Scambio) {
	t.Helper()
	if sc.Quando.IsZero() {
		sc.Quando = adesso
	}
	if sc.Messaggio == "" {
		sc.Messaggio = "prova"
	}
	if err := aggiorna.RegistraScambio(x.p.FileStato, sc); err != nil {
		t.Fatal(err)
	}
}

// operazione scrive nel giornale un'operazione chiusa con quell'esito (la precedente va nello storico).
func (x *prova) operazione(t *testing.T, quando time.Time, op, da, a, idOp string, e giornale.Esito) {
	t.Helper()
	l, err := giornale.Prendi(x.dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	o, err := giornale.IniziaConId(l, clock.NuovoFinto(quando), op, da, a, idOp, []string{"uno"})
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Fine(e, ""); err != nil {
		t.Fatal(err)
	}
}

func (x *prova) giro(t *testing.T, quando time.Time) Esito {
	t.Helper()
	es, err := x.p.Giro(context.Background(), quando)
	if err != nil {
		t.Fatal(err)
	}
	return es
}

func giorni(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func nomeMessi(q time.Time, n int) string {
	return q.UTC().Format(scambio.FormatoTimbroMessiDaParte) + "-" + id(n)
}

func nomeDopo(q time.Time, n int) string {
	return scambio.PrefissoDopo + id(n) + "-" + q.UTC().Format(scambio.FormatoTimbroDopo)
}

func nomePrimaDi(q time.Time, n int) string {
	return fmt.Sprintf("%s%s%04d-%s", scambio.NomeDatabase, db.PrefissoPrimaDi, n, q.UTC().Format(db.FormatoTimbroPrimaDi))
}

// scambio-prima: restano le ultime 3 nell'ordine del giornale, più quella dell'ultimo aggiornamento riuscito (da
// disfare con il torna-indietro) anche se è la più vecchia.
func TestCopieScambioUltimeTreEQuellaDaDisfare(t *testing.T) {
	x := nuovaProva(t)
	base := adesso.Add(-giorni(30))
	x.operazione(t, base, OperazioneAggiornamento, "1.0.0", "1.1.0", id(1), giornale.EsitoRiuscita)
	for i := 2; i <= 5; i++ {
		x.operazione(t, base.Add(giorni(i)), OperazioneAggiornamento, "1.1.0", "1.2.0", id(i), giornale.EsitoFallitaConRitorno)
	}
	for i := 1; i <= 5; i++ {
		x.file(t, scambio.CartellaCopie, id(i), scambio.NomeDatabase)
		// Date di modifica al contrario del giornale: deve contare il giornale.
		q := adesso.Add(-giorni(i))
		_ = os.Chtimes(filepath.Join(x.dati, scambio.CartellaCopie, id(i)), q, q)
	}
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: id(5), Da: "1.1.0", A: "1.2.0"})
	es := x.giro(t, adesso)
	if !slices.Equal(es.Tolte[TipoCopiaScambio], []string{filepath.Join(scambio.CartellaCopie, id(2))}) {
		t.Fatalf("tolte %v", es.Tolte)
	}
	for _, i := range []int{1, 3, 4, 5} {
		if !x.presente(t, scambio.CartellaCopie, id(i)) {
			t.Errorf("tolta la copia %d", i)
		}
	}
}

// Senza giornale l'ordine è la data di modifica; i nomi che non sono esattamente un id e i collegamenti restano.
func TestCopieScambioDallaDataDiModifica(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	for i := 1; i <= 5; i++ {
		x.file(t, scambio.CartellaCopie, id(i), scambio.NomeDatabase)
		q := adesso.Add(-giorni(10 - i)) // la 5 è la più recente
		_ = os.Chtimes(filepath.Join(x.dati, scambio.CartellaCopie, id(i)), q, q)
	}
	strani := []string{id(6)[:31], strings.ToUpper(id(7)[:30]) + "AB", id(8) + ".vecchia"}
	for _, n := range strani {
		x.cartella(t, scambio.CartellaCopie, n)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(x.dati, scambio.CartellaCopie, id(9))); err != nil {
		t.Fatal(err)
	}
	x.giro(t, adesso)
	for i, resta := range []bool{false, false, true, true, true} {
		if x.presente(t, scambio.CartellaCopie, id(i+1)) != resta {
			t.Errorf("copia %d: attesa presente=%v", i+1, resta)
		}
	}
	for _, n := range append(strani, id(9)) {
		if !x.presente(t, scambio.CartellaCopie, n) {
			t.Errorf("toccato %s", n)
		}
	}
}

// Le copie prima delle migrazioni: le ultime 3; nomi simili non validi restano.
func TestCopiePrimaDelleMigrazioni(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	var nomi []string
	for i := 1; i <= 5; i++ {
		n := nomePrimaDi(adesso.Add(-giorni(100-i)), i)
		x.file(t, n)
		nomi = append(nomi, n)
	}
	strani := []string{scambio.NomeDatabase + ".prima-di-0001-20200101T000000Z", "altro.db.prima-di-0001-20200101T000000.000Z",
		nomePrimaDi(adesso.Add(-giorni(400)), 1) + "-wal"}
	for _, n := range strani {
		x.file(t, n)
	}
	es := x.giro(t, adesso)
	if tolte := slices.Sorted(slices.Values(es.Tolte[TipoCopiaMigrazione])); !slices.Equal(tolte, nomi[:2]) {
		t.Fatalf("tolte %v", es.Tolte[TipoCopiaMigrazione])
	}
	for _, n := range append(nomi[2:], strani...) {
		if !x.presente(t, n) {
			t.Errorf("tolto %s", n)
		}
	}
}

// 90 giorni dalla data nel NOME, non dalla data di modifica: a 89 giorni restano, a 90 si cancellano, con prima-provata
// e con tutti i file del gruppo dopo-… . Nomi simili non validi restano anche se vecchi.
func TestNovantaGiorni(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio, giovane := adesso.Add(-giorni(90)), adesso.Add(-giorni(89))
	mv, mg := nomeMessi(vecchio, 1), nomeMessi(giovane, 2)
	for _, n := range []string{mv, mg} {
		x.file(t, scambio.CartellaMessiDaParte, n, scambio.NomeDatabase)
		x.file(t, scambio.CartellaMessiDaParte, n, "media", "ab", "foto.jpg")
		x.cartella(t, scambio.CartellaMessiDaParte, n, scambio.CartellaPrimaProvata)
		// La data di modifica dice «nuovissima»: non conta.
		_ = os.Chtimes(filepath.Join(x.dati, scambio.CartellaMessiDaParte, n), adesso, adesso)
	}
	dv, dg := nomeDopo(vecchio, 3), nomeDopo(giovane, 4)
	for _, n := range []string{dv, dv + "-wal", dv + "-shm", dg, dg + "-journal"} {
		x.file(t, n)
	}
	strani := []string{nomeDopo(vecchio, 5) + ".bak", "x" + nomeDopo(vecchio, 6)}
	for _, n := range strani {
		x.file(t, n)
	}
	stranaCart := vecchio.Format("20060102_150405") + "-" + id(7)
	x.cartella(t, scambio.CartellaMessiDaParte, stranaCart)
	x.giro(t, adesso.Add(-giorni(GiorniAvviso))) // il giro dell'avviso, al 76° giorno della più vecchia
	es := x.giro(t, adesso)
	if !slices.Equal(es.Tolte[TipoMessiDaParte], []string{filepath.Join(scambio.CartellaMessiDaParte, mv)}) ||
		!slices.Equal(es.Tolte[TipoDopoRitorno], []string{dv}) {
		t.Fatalf("tolte %v", es.Tolte)
	}
	for _, n := range []string{dv, dv + "-wal", dv + "-shm"} {
		if x.presente(t, n) {
			t.Errorf("resta %s", n)
		}
	}
	for _, n := range append([]string{dg, dg + "-journal"}, strani...) {
		if !x.presente(t, n) {
			t.Errorf("tolto %s", n)
		}
	}
	if x.presente(t, scambio.CartellaMessiDaParte, mv) || !x.presente(t, scambio.CartellaMessiDaParte, mg) ||
		!x.presente(t, scambio.CartellaMessiDaParte, stranaCart) {
		t.Fatal("cartelle messe da parte sbagliate")
	}
	// Solo i vicini rimasti di un gruppo (il database già tolto da un giro interrotto) si tolgono lo stesso.
	solo := nomeDopo(vecchio, 8)
	x.file(t, solo+"-wal")
	x.giro(t, adesso.Add(-giorni(GiorniAvviso)))
	es = x.giro(t, adesso)
	if x.presente(t, solo+"-wal") || !slices.Equal(es.Tolte[TipoDopoRitorno], []string{solo}) {
		t.Fatalf("vicino rimasto: %v", es.Tolte)
	}
}

// dati_nuovi di un esito che li vuole intatti («fallito», «ritorno-in-corso», «rientro-in-corso», «dati-in-movimento») non si cancellano
// mai; con «ritornato» o «rientrato» vale la regola dei 90 giorni.
func TestDatiNuoviProtetti(t *testing.T) {
	vecchio := adesso.Add(-giorni(200))
	casi := []struct {
		esito    string
		protetto bool
	}{
		{aggiorna.EsitoFallito, true}, {aggiorna.EsitoRitornoInCorso, true}, {aggiorna.EsitoRientroInCorso, true},
		{aggiorna.EsitoDatiInMovimento, true},
		{aggiorna.EsitoRitornato, false}, {aggiorna.EsitoRientrato, false},
	}
	for _, c := range casi {
		for _, dopo := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s dopo=%v", c.esito, dopo), func(t *testing.T) {
				x := nuovaProva(t)
				nome := nomeMessi(vecchio, 1)
				dn := filepath.Join(x.dati, scambio.CartellaMessiDaParte, nome)
				if dopo {
					nome = nomeDopo(vecchio, 1)
					dn = filepath.Join(x.dati, nome)
					x.file(t, nome)
					x.file(t, nome+"-wal")
				} else {
					x.file(t, scambio.CartellaMessiDaParte, nome, scambio.NomeDatabase)
				}
				x.stato(t, aggiorna.Scambio{Esito: c.esito, Id: id(2), Riferimento: id(3), Da: "1.1.0", A: "1.0.0", DatiNuovi: dn})
				x.giro(t, adesso.Add(-giorni(GiorniAvviso)))
				x.giro(t, adesso)
				if _, err := os.Lstat(dn); (err == nil) != c.protetto {
					t.Fatalf("presente=%v, atteso protetto=%v", err == nil, c.protetto)
				}
				if v := x.p.InScadenza(adesso); c.protetto && len(v) != 0 {
					t.Fatalf("banner per dati protetti: %v", v)
				}
			})
		}
	}
}

// dati_nuovi che dice solo un vicino (rinomine disfatte in parte, slice 274) protegge tutto il suo gruppo.
func TestDatiNuoviDiUnVicino(t *testing.T) {
	x := nuovaProva(t)
	nome := nomeDopo(adesso.Add(-giorni(200)), 1)
	x.file(t, nome+"-wal")
	x.file(t, nome+"-shm")
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallito, Id: id(2), Da: "1.0.0", A: "1.1.0", DatiNuovi: filepath.Join(x.dati, nome+"-wal")})
	x.giro(t, adesso.Add(-giorni(GiorniAvviso)))
	x.giro(t, adesso)
	if !x.presente(t, nome+"-wal") || !x.presente(t, nome+"-shm") {
		t.Fatal("vicini cancellati")
	}
}

// Un «dati-in-movimento» risolto a mano dal tecnico (slice 274): finché l'esito resta nello stato i suoi dati sono protetti,
// anche dopo la risoluzione; quando un'operazione nuova lo copre valgono le regole di tutti, almeno 90 giorni dalla data nel
// nome e almeno 14 dal primo avviso, mai prima.
func TestDatiInMovimentoRisoltoAMano(t *testing.T) {
	for _, dopo := range []bool{false, true} {
		t.Run(fmt.Sprintf("dopo=%v", dopo), func(t *testing.T) {
			x := nuovaProva(t)
			t0 := adesso.Add(-giorni(400))
			nome := filepath.Join(scambio.CartellaMessiDaParte, nomeMessi(t0, 1))
			if dopo {
				nome = nomeDopo(t0, 1)
				x.file(t, nome)
			} else {
				x.file(t, nome, scambio.NomeDatabase)
			}
			x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: id(1), Riferimento: id(3), Da: "1.1.0", A: "1.0.0",
				DatiNuovi: filepath.Join(x.dati, nome)})
			l, err := giornale.Prendi(x.dati)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.IniziaConId(l, clock.NuovoFinto(t0), giornale.OperazioneTornaIndietro, "1.1.0", "1.0.0", id(1), []string{"uno"}); err != nil {
				t.Fatal(err)
			}
			if err := l.Rilascia(); err != nil {
				t.Fatal(err)
			}
			if l, err = giornale.Prendi(x.dati); err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.Risolvi(l, clock.NuovoFinto(t0.Add(giorni(1))), "controllato"); err != nil {
				t.Fatal(err)
			}
			if err := l.Rilascia(); err != nil {
				t.Fatal(err)
			}
			for _, g := range []int{80, 95, 200} {
				x.giro(t, t0.Add(giorni(g)))
			}
			if !x.presente(t, nome) || x.righe(t, AzioneInScadenza) != 0 {
				t.Fatal("dati di «dati-in-movimento» cancellati o avvisati")
			}
			// L'aggiornamento dopo, riuscito, copre lo stato: sono già passati più di 90 giorni, ma l'avviso non c'è mai stato.
			x.operazione(t, t0.Add(giorni(200)), OperazioneAggiornamento, "1.1.0", "1.2.0", id(2), giornale.EsitoRiuscita)
			x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(2), Da: "1.1.0", A: "1.2.0"})
			for _, g := range []int{201, 214} {
				x.giro(t, t0.Add(giorni(g)))
				if !x.presente(t, nome) || x.righe(t, AzioneInScadenza) != 1 {
					t.Fatalf("giorno %d: cancellati prima dei 14 giorni dall'avviso, o senza avviso", g)
				}
			}
			x.giro(t, t0.Add(giorni(215)))
			if x.presente(t, nome) {
				t.Fatal("non cancellati 14 giorni dopo l'avviso")
			}
		})
	}
}

// Un dati_nuovi che non c'è (slice 274: spostamento mai cominciato) non ferma il giro e non protegge altro.
func TestDatiInMovimentoMaiSpostati(t *testing.T) {
	x := nuovaProva(t)
	altro := nomeDopo(adesso.Add(-giorni(200)), 1)
	x.file(t, altro)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoDatiInMovimento, Id: id(2), Da: "1.0.0", A: "1.1.0",
		DatiNuovi: filepath.Join(x.dati, nomeDopo(adesso, 2))})
	x.giro(t, adesso.Add(-giorni(GiorniAvviso)))
	x.giro(t, adesso)
	if x.presente(t, altro) {
		t.Fatal("la pulizia si è fermata")
	}
}

// Un collegamento simbolico al posto di una cartella o di un file non si segue e non si tocca.
func TestCollegamentiSimbolici(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(200))
	fuori := t.TempDir()
	bersaglio := filepath.Join(fuori, "importante")
	if err := os.WriteFile(bersaglio, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// messi-da-parte/<nome valido> e gestrip.db.dopo-… collegamenti.
	x.cartella(t, scambio.CartellaMessiDaParte)
	if err := os.Symlink(fuori, filepath.Join(x.dati, scambio.CartellaMessiDaParte, nomeMessi(vecchio, 1))); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bersaglio, filepath.Join(x.dati, nomeDopo(vecchio, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bersaglio, filepath.Join(x.dati, nomePrimaDi(vecchio, 1))); err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 4; i++ {
		x.file(t, nomePrimaDi(vecchio.Add(giorni(i)), i))
	}
	// scambio-prima stessa collegamento a una cartella con tante copie.
	altre := t.TempDir()
	for i := 1; i <= 5; i++ {
		if err := os.MkdirAll(filepath.Join(altre, id(i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(altre, filepath.Join(x.dati, scambio.CartellaCopie)); err != nil {
		t.Fatal(err)
	}
	if _, err := x.p.Giro(context.Background(), adesso); err == nil {
		t.Fatal("atteso l'errore per scambio-prima collegamento")
	}
	for _, p := range []string{filepath.Join(x.dati, scambio.CartellaMessiDaParte, nomeMessi(vecchio, 1)),
		filepath.Join(x.dati, nomeDopo(vecchio, 2)), filepath.Join(x.dati, nomePrimaDi(vecchio, 1)), bersaglio} {
		if _, err := os.Lstat(p); err != nil {
			t.Errorf("toccato %s", p)
		}
	}
	if v, _ := os.ReadDir(altre); len(v) != 5 {
		t.Fatalf("copie dietro il collegamento: %d", len(v))
	}
	// messi-da-parte stessa collegamento: niente dentro si tocca.
	y := nuovaProva(t)
	y.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	altrove := t.TempDir()
	if err := os.MkdirAll(filepath.Join(altrove, nomeMessi(vecchio, 3)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(altrove, filepath.Join(y.dati, scambio.CartellaMessiDaParte)); err != nil {
		t.Fatal(err)
	}
	_, _ = y.p.Giro(context.Background(), adesso)
	if _, err := os.Stat(filepath.Join(altrove, nomeMessi(vecchio, 3))); err != nil {
		t.Fatal("cancellato dietro il collegamento messi-da-parte")
	}
}

// vecchieDaTogliere mette una voce per tipo che il giro toglierebbe; dice se ci sono ancora tutte.
func vecchieDaTogliere(t *testing.T, x *prova) func() bool {
	vecchio := adesso.Add(-giorni(200))
	m := nomeMessi(vecchio, 1)
	x.file(t, scambio.CartellaMessiDaParte, m, scambio.NomeDatabase)
	d := nomeDopo(vecchio, 2)
	x.file(t, d)
	for i := 1; i <= 4; i++ {
		x.file(t, scambio.CartellaCopie, id(10+i), scambio.NomeDatabase)
		x.file(t, nomePrimaDi(vecchio.Add(giorni(i)), i))
	}
	return func() bool {
		return x.presente(t, scambio.CartellaMessiDaParte, m) && x.presente(t, d) && x.presente(t, scambio.CartellaCopie, id(11)) &&
			x.presente(t, nomePrimaDi(vecchio.Add(giorni(1)), 1))
	}
}

// Il giro si salta (niente toccato) con il lucchetto del giornale occupato, il giornale in corso o fermo, una richiesta
// di scambio presente o il file di stato illeggibile.
func TestGiroSaltato(t *testing.T) {
	casi := map[string]func(t *testing.T, x *prova) func(){
		"lucchetto occupato": func(t *testing.T, x *prova) func() {
			l, err := giornale.Prendi(x.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		},
		"giornale in corso": func(t *testing.T, x *prova) func() {
			l, err := giornale.Prendi(x.dati)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.IniziaConId(l, clock.NuovoFinto(adesso), OperazioneAggiornamento, "1.0.0", "1.1.0", id(1), []string{"a"}); err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		},
		"giornale interrotto": func(t *testing.T, x *prova) func() {
			l, err := giornale.Prendi(x.dati)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := giornale.IniziaConId(l, clock.NuovoFinto(adesso), OperazioneAggiornamento, "1.0.0", "1.1.0", id(1), []string{"a"}); err != nil {
				t.Fatal(err)
			}
			_ = l.Rilascia()
			return func() {}
		},
		"giornale fallito senza ritorno": func(t *testing.T, x *prova) func() {
			x.operazione(t, adesso, OperazioneAggiornamento, "1.0.0", "1.1.0", id(1), giornale.EsitoFallitaSenzaRitorno)
			return func() {}
		},
		"richiesta presente": func(t *testing.T, x *prova) func() {
			x.file(t, "scambio", scambio.NomeRichiesta)
			return func() {}
		},
		"stato illeggibile": func(t *testing.T, x *prova) func() {
			if err := os.WriteFile(x.p.FileStato, []byte(`{"formato":1`), 0o600); err != nil {
				t.Fatal(err)
			}
			return func() {}
		},
	}
	for nome, prepara := range casi {
		t.Run(nome, func(t *testing.T) {
			x := nuovaProva(t)
			tutte := vecchieDaTogliere(t, x)
			if nome != "stato illeggibile" {
				x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
			}
			fine := prepara(t, x)
			defer fine()
			es, err := x.p.Giro(context.Background(), adesso)
			if err != nil || es.Saltato == "" || len(es.Tolte) != 0 {
				t.Fatalf("esito %+v %v", es, err)
			}
			if !tutte() {
				t.Fatal("il giro saltato ha tolto qualcosa")
			}
		})
	}
	// Controprova: senza niente di tutto questo, si toglie.
	x := nuovaProva(t)
	tutte := vecchieDaTogliere(t, x)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	if x.giro(t, adesso); tutte() {
		t.Fatal("il giro normale non ha tolto niente")
	}
}

// Uno stop fra la rinomina e la rimozione lascia una temporanea che non sembra più valida; il giro dopo la toglie.
func TestStopAMetaERipresa(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(120))
	m := nomeMessi(vecchio, 1)
	x.file(t, scambio.CartellaMessiDaParte, m, "media", "ab", "foto.jpg")
	x.giro(t, adesso.Add(-giorni(GiorniAvviso)))
	dopoRinomina = func(string) error { return errors.New("stop") }
	t.Cleanup(func() { dopoRinomina = nil })
	if _, err := x.p.Giro(context.Background(), adesso); err == nil {
		t.Fatal("atteso l'errore dello stop")
	}
	voci, _ := os.ReadDir(filepath.Join(x.dati, scambio.CartellaMessiDaParte))
	if len(voci) != 1 || !èTemporanea(voci[0].Name()) {
		t.Fatalf("dopo lo stop: %v", voci)
	}
	if _, _, ok := scambio.LeggiNomeMessiDaParte(voci[0].Name()); ok {
		t.Fatal("la temporanea sembra ancora una cartella messa da parte")
	}
	dopoRinomina = nil
	es := x.giro(t, adesso)
	if v, _ := os.ReadDir(filepath.Join(x.dati, scambio.CartellaMessiDaParte)); len(v) != 0 {
		t.Fatalf("restano %v", v)
	}
	if len(es.Tolte[TipoTemporanea]) != 1 {
		t.Fatalf("tolte %v", es.Tolte)
	}
	// Nomi simili alle temporanee non si toccano.
	for _, n := range []string{PrefissoTemporanea + "0123", PrefissoTemporanea + "0123456789ABCDEF", ".pulizia"} {
		x.file(t, n)
	}
	x.giro(t, adesso)
	for _, n := range []string{PrefissoTemporanea + "0123", PrefissoTemporanea + "0123456789ABCDEF", ".pulizia"} {
		if !x.presente(t, n) {
			t.Errorf("tolto %s", n)
		}
	}
}

// S-c (coordinatore): una foto cancellata dall'archivio media resta leggibile attraverso il collegamento fisso in
// messi-da-parte/…/media/ finché la cartella non è cancellata (al più 90 giorni).
func TestFotoCancellataLeggibileNeiMessiDaParte(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	quando := adesso.Add(-giorni(80))
	m := nomeMessi(quando, 1)
	originale := x.file(t, scambio.CartellaMedia, "ab", "foto.jpg")
	if err := os.WriteFile(originale, []byte("la foto"), 0o600); err != nil {
		t.Fatal(err)
	}
	collegata := filepath.Join(x.cartella(t, scambio.CartellaMessiDaParte, m, "media", "ab"), "foto.jpg")
	if err := os.Link(originale, collegata); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(originale); err != nil { // il programma la cancella (scadenza o cestino)
		t.Fatal(err)
	}
	x.giro(t, adesso) // 80 giorni: resta
	if b, err := os.ReadFile(collegata); err != nil || string(b) != "la foto" {
		t.Fatalf("foto non più leggibile: %q %v", b, err)
	}
	// L'avviso è del giro dell'80° giorno: si cancella 14 giorni dopo, al 94°.
	x.giro(t, quando.Add(giorni(GiorniConservazione)))
	if _, err := os.ReadFile(collegata); err != nil {
		t.Fatal("foto cancellata prima dei 14 giorni dell'avviso")
	}
	x.giro(t, adesso.Add(giorni(GiorniAvviso)))
	if _, err := os.Lstat(collegata); err == nil {
		t.Fatal("la foto resta dopo i 14 giorni dell'avviso")
	}
}

// Il banner: dal 76° giorno compiuto dalla data nel nome (al primo giro o alla lettura dell'avvio, che scrive il primo
// avviso), non al 75°; con la data di cancellazione e la versione dal giornale.
func TestInScadenzaDal76Giorno(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	quando := adesso.Add(-giorni(76))
	x.operazione(t, quando, OperazioneTornaIndietro, "1.2.0", "1.1.0", id(1), giornale.EsitoRiuscita)
	m := nomeMessi(quando, 1)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	ieri := adesso.Add(-time.Second)
	if err := x.p.Rileggi(context.Background(), ieri); err != nil {
		t.Fatal(err)
	}
	if v := x.p.InScadenza(ieri); len(v) != 0 || x.righe(t, AzioneInScadenza) != 0 {
		t.Fatalf("al 75° giorno: %v", v)
	}
	if err := x.p.Rileggi(context.Background(), adesso); err != nil {
		t.Fatal(err)
	}
	v := x.p.InScadenza(adesso)
	if len(v) != 1 || v[0].Nome != filepath.Join(scambio.CartellaMessiDaParte, m) || v[0].Versione != "1.2.0" ||
		!v[0].Cancellazione().Equal(quando.Add(giorni(90))) || x.righe(t, AzioneInScadenza) != 1 {
		t.Fatalf("al 76° giorno: %+v", v)
	}
}

// L'audit: una riga per tipo cancellato con quante voci, una sola riga «in scadenza» per voce anche dopo più giri.
func TestAudit(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	x.cartella(t, scambio.CartellaMessiDaParte, nomeMessi(adesso.Add(-giorni(95)), 1))
	x.cartella(t, scambio.CartellaMessiDaParte, nomeMessi(adesso.Add(-giorni(95)), 2))
	x.cartella(t, scambio.CartellaMessiDaParte, nomeMessi(adesso.Add(-giorni(80)), 3))
	x.giro(t, adesso.Add(-giorni(GiorniAvviso)))
	x.giro(t, adesso)
	x.giro(t, adesso.Add(time.Hour))
	conta := func(azione string) (n int, dati string) {
		_ = x.p.DB.Lettura.QueryRow(`SELECT count(*), coalesce(max(dati), '') FROM eventi_audit WHERE azione = ?`, azione).Scan(&n, &dati)
		return n, dati
	}
	if n, dati := conta(AzionePulizia); n != 1 || !strings.Contains(dati, `"count":2`) || !strings.Contains(dati, TipoMessiDaParte) {
		t.Fatalf("pulizia: %d %s", n, dati)
	}
	if n, dati := conta(AzioneInScadenza); n != 3 || !strings.Contains(dati, "deletion_date") || !strings.Contains(dati, "notice_at") {
		t.Fatalf("in scadenza: %d %s", n, dati)
	}
}

// La cartella dei download si svuota senza indirizzo (con il suo lucchetto e una riga d'audit), resta con l'indirizzo
// o con il lucchetto occupato.
func TestDownloadSenzaIndirizzo(t *testing.T) {
	prepara := func(t *testing.T) *prova {
		x := nuovaProva(t)
		x.file(t, "aggiornamenti", "1.3.0", "manifest.json")
		x.file(t, "aggiornamenti", "scaricamento", "gestrip-1.4.0.tar.parziale")
		return x
	}
	x := prepara(t)
	if n, err := x.p.SvuotaDownload(context.Background()); n != 0 || err != nil || !x.presente(t, "aggiornamenti", "1.3.0") {
		t.Fatalf("con indirizzo: %d %v", n, err)
	}
	x.p.SenzaIndirizzo = true
	l, err := aggiornamenti.BloccaCartella(x.p.Download)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := x.p.SvuotaDownload(context.Background()); n != 0 || err != nil || !x.presente(t, "aggiornamenti", "1.3.0") {
		t.Fatalf("lucchetto occupato: %d %v", n, err)
	}
	_ = l.Close()
	if n, err := x.p.SvuotaDownload(context.Background()); n != 2 || err != nil {
		t.Fatalf("senza indirizzo: %d %v", n, err)
	}
	if v, _ := os.ReadDir(x.p.Download); len(v) != 0 || !x.presente(t, "aggiornamenti") {
		t.Fatalf("restano %v", v)
	}
	// Cartella che non c'è: niente.
	y := nuovaProva(t)
	y.p.SenzaIndirizzo = true
	if n, err := y.p.SvuotaDownload(context.Background()); n != 0 || err != nil {
		t.Fatalf("senza cartella: %d %v", n, err)
	}
}

// Il lavoro: all'avvio svuota i download senza indirizzo; la pulizia una volta al giorno, solo fra le 07:00 e le 19:59.
func TestLavoroUnaVoltaAlGiorno(t *testing.T) {
	x := nuovaProva(t)
	x.p.SenzaIndirizzo = true
	x.file(t, "aggiornamenti", "1.3.0", "manifest.json")
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	// Martedì 30 marzo 2027, 05:00 a Roma (ora legale: UTC+2).
	o := clock.NuovoFinto(time.Date(2027, 3, 30, 3, 0, 0, 0, time.UTC))
	var giri []time.Time
	x.p.dopoGiro = func(q time.Time, _ Esito) { giri = append(giri, q) }
	passi := 0
	aspetta := func(ctx context.Context, d time.Duration) bool {
		o.Sposta(30 * time.Minute)
		passi++
		return passi < 96 // due giorni
	}
	x.p.Lavoro(context.Background(), aspetta, o)
	if v, _ := os.ReadDir(x.p.Download); len(v) != 0 {
		t.Fatalf("download non svuotati all'avvio: %v", v)
	}
	if len(giri) != 2 {
		t.Fatalf("giri: %v", giri)
	}
	for _, g := range giri {
		if h := clock.Locale(g).Hour(); h < 7 || h >= 20 {
			t.Errorf("giro alle %v", clock.Locale(g))
		}
	}
}

// Con il lucchetto del giornale occupato il giorno non si perde: riprove ogni 10 minuti, al più 6, dentro la fascia;
// poi si salta il giorno. Appena il lucchetto è libero il giro si fa e il giorno è chiuso.
func TestRiproveConLucchettoOccupato(t *testing.T) {
	for _, libera := range []int{0, 3} { // 0: mai libero; 3: libero dopo la terza prova
		t.Run(fmt.Sprint("libera dopo ", libera), func(t *testing.T) {
			x := nuovaProva(t)
			x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
			l, err := giornale.Prendi(x.dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			// 06:50 a Roma, poi un minuto per passo per un giorno.
			o := clock.NuovoFinto(time.Date(2027, 3, 30, 4, 50, 0, 0, time.UTC))
			var prove []time.Time
			var fatti int
			x.p.dopoGiro = func(q time.Time, es Esito) {
				prove = append(prove, q)
				if !es.Occupato {
					fatti++
				}
				if len(prove) == libera {
					_ = l.Rilascia()
				}
			}
			passi := 0
			x.p.Lavoro(context.Background(), func(ctx context.Context, d time.Duration) bool {
				o.Sposta(time.Minute)
				passi++
				return passi < 24*60
			}, o)
			attese := 1 + RiproveOccupato
			if libera > 0 {
				attese = libera + 1
			}
			if len(prove) != attese {
				t.Fatalf("prove %d (attese %d): %v", len(prove), attese, prove)
			}
			for i := 1; i < len(prove); i++ {
				if d := prove[i].Sub(prove[i-1]); d != AttesaRiprova {
					t.Fatalf("fra la prova %d e la %d: %v", i, i+1, d)
				}
			}
			if h := clock.Locale(prove[0]); h.Hour() != 7 || h.Minute() != 0 {
				t.Fatalf("prima prova alle %v", h)
			}
			if libera > 0 && fatti != 1 || libera == 0 && fatti != 0 {
				t.Fatalf("giri fatti %d", fatti)
			}
		})
	}
}

// Punto 1 della revisione (D-226 aggiornata): la cancellazione arriva solo quando l'avviso è stato visibile almeno 14
// giorni. PC spento dal 75° al 96° giorno: al rientro niente cancellazione, avviso scritto, cancellazione 14 giorni dopo.
func TestAvvisoGarantitoPCSpento(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	t0 := adesso.Add(-giorni(200))
	m, d := nomeMessi(t0, 1), nomeDopo(t0, 2)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	x.file(t, d)
	x.giro(t, t0.Add(giorni(75)))
	if x.righe(t, AzioneInScadenza) != 0 {
		t.Fatal("avviso al 75° giorno")
	}
	rientro := t0.Add(giorni(96))
	x.giro(t, rientro)
	if !x.presente(t, scambio.CartellaMessiDaParte, m) || !x.presente(t, d) || x.righe(t, AzioneInScadenza) != 2 {
		t.Fatal("al rientro: cancellato senza avviso, o avviso non scritto")
	}
	v := x.p.InScadenza(rientro)
	if len(v) != 2 || !v[0].Cancellazione().Equal(rientro.Add(giorni(GiorniAvviso))) {
		t.Fatalf("banner: %+v", v)
	}
	x.giro(t, rientro.Add(giorni(GiorniAvviso)-time.Second))
	if !x.presente(t, scambio.CartellaMessiDaParte, m) || !x.presente(t, d) {
		t.Fatal("cancellato prima dei 14 giorni dell'avviso")
	}
	x.giro(t, rientro.Add(giorni(GiorniAvviso)))
	if x.presente(t, scambio.CartellaMessiDaParte, m) || x.presente(t, d) {
		t.Fatal("non cancellato dopo i 14 giorni dell'avviso")
	}
}

// Data nel nome già vecchia (orologio che era indietro): avviso al primo giro, cancellazione 14 giorni dopo.
func TestAvvisoConDataNelNomeGiaVecchia(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	m := nomeMessi(adesso.Add(-giorni(400)), 1)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	x.giro(t, adesso)
	if !x.presente(t, scambio.CartellaMessiDaParte, m) || x.righe(t, AzioneInScadenza) != 1 {
		t.Fatal("primo giro: cancellato senza avviso")
	}
	x.giro(t, adesso.Add(giorni(13)))
	if !x.presente(t, scambio.CartellaMessiDaParte, m) {
		t.Fatal("cancellato al 13° giorno dell'avviso")
	}
	x.giro(t, adesso.Add(giorni(14)))
	if x.presente(t, scambio.CartellaMessiDaParte, m) {
		t.Fatal("non cancellato al 14° giorno dell'avviso")
	}
}

// La riga del primo avviso tolta dall'audit (per esempio dalla conservazione): mai cancellare, l'avviso si riscrive e
// diventa il nuovo primo avviso.
func TestPrimoAvvisoMancante(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	t0 := adesso.Add(-giorni(200))
	m := nomeMessi(t0, 1)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	x.giro(t, t0.Add(giorni(80)))
	if _, err := x.p.DB.Scrittura.Exec(`DELETE FROM eventi_audit WHERE azione = ?`, AzioneInScadenza); err != nil {
		t.Fatal(err)
	}
	secondo := t0.Add(giorni(100))
	x.giro(t, secondo)
	if !x.presente(t, scambio.CartellaMessiDaParte, m) || x.righe(t, AzioneInScadenza) != 1 {
		t.Fatal("senza la riga del primo avviso: cancellato, o avviso non riscritto")
	}
	x.giro(t, secondo.Add(giorni(13)))
	if !x.presente(t, scambio.CartellaMessiDaParte, m) {
		t.Fatal("cancellato prima di 14 giorni dal nuovo avviso")
	}
	x.giro(t, secondo.Add(giorni(14)))
	if x.presente(t, scambio.CartellaMessiDaParte, m) {
		t.Fatal("non cancellato 14 giorni dopo il nuovo avviso")
	}
}

// Punto 2: con stato.json ASSENTE niente parte dei 90 giorni (né avvisi né cancellazioni); scambio-prima e prima-di sì.
func TestStatoAssenteNienteNovantaGiorni(t *testing.T) {
	x := nuovaProva(t)
	vecchio := adesso.Add(-giorni(300))
	m, d := nomeMessi(vecchio, 1), nomeDopo(vecchio, 2)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	x.file(t, d)
	for i := 1; i <= 4; i++ {
		x.file(t, scambio.CartellaCopie, id(10+i), scambio.NomeDatabase)
		x.file(t, nomePrimaDi(vecchio.Add(giorni(i)), i))
	}
	x.giro(t, adesso)
	es := x.giro(t, adesso.Add(giorni(30)))
	_ = es
	if !x.presente(t, scambio.CartellaMessiDaParte, m) || !x.presente(t, d) || x.righe(t, AzioneInScadenza) != 0 ||
		len(x.p.InScadenza(adesso.Add(giorni(30)))) != 0 {
		t.Fatal("stato assente: toccata la parte dei 90 giorni")
	}
	n := 0
	for i := 1; i <= 4; i++ {
		if x.presente(t, scambio.CartellaCopie, id(10+i)) {
			n++
		}
	}
	if n != 3 || x.presente(t, nomePrimaDi(vecchio.Add(giorni(1)), 1)) {
		t.Fatalf("stato assente: scambio-prima e prima-di non potate (%d copie)", n)
	}
}

// Punto 4: un collegamento simbolico con un nome valido non si tocca e dà UNA riga nel registro, non una per giro.
func TestCollegamentoConNomeValidoUnaRiga(t *testing.T) {
	x := nuovaProva(t)
	var reg strings.Builder
	x.p.Registro = slog.New(slog.NewTextHandler(&reg, nil))
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(200))
	fuori := t.TempDir()
	x.cartella(t, scambio.CartellaMessiDaParte)
	x.cartella(t, scambio.CartellaCopie)
	nomi := []string{filepath.Join(scambio.CartellaMessiDaParte, nomeMessi(vecchio, 1)), nomeDopo(vecchio, 2),
		filepath.Join(scambio.CartellaCopie, id(3)), nomePrimaDi(vecchio, 4)}
	for _, n := range nomi {
		if err := os.Symlink(fuori, filepath.Join(x.dati, n)); err != nil {
			t.Fatal(err)
		}
	}
	x.giro(t, adesso)
	x.giro(t, adesso.Add(giorni(1)))
	for _, n := range nomi {
		if c := strings.Count(reg.String(), n); c != 1 {
			t.Errorf("%s: %d righe nel registro\n%s", n, c, reg.String())
		}
		if !x.presente(t, n) {
			t.Errorf("toccato %s", n)
		}
	}
	if strings.Contains(reg.String(), x.dati) {
		t.Error("percorso assoluto nel registro")
	}
}

// Punto 5: l'id e il riferimento dell'ultimo scambio in stato.json restano protetti anche fuori dalle ultime 3
// (riprova del torna-indietro dopo un tentativo fallito pulito).
func TestCopieProtetteDalloStato(t *testing.T) {
	x := nuovaProva(t)
	base := adesso.Add(-giorni(30))
	for i := 1; i <= 6; i++ {
		x.operazione(t, base.Add(giorni(i)), OperazioneTornaIndietro, "1.2.0", "1.1.0", id(i), giornale.EsitoFallitaConRitorno)
		x.file(t, scambio.CartellaCopie, id(i), scambio.NomeDatabase)
	}
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoFallitoPrima, Id: id(1), Riferimento: id(2), Da: "1.2.0", A: "1.1.0"})
	x.giro(t, adesso)
	for i, resta := range []bool{true, true, false, true, true, true} {
		if x.presente(t, scambio.CartellaCopie, id(i+1)) != resta {
			t.Errorf("copia %d: attesa presente=%v", i+1, resta)
		}
	}
}

// Slice 216b: la pagina «Aggiornamenti» vede tutti i dati messi da parte (anche quelli non ancora nei 14 giorni
// dell'avviso), dal più vecchio, con la stessa data del banner (Cancellazione) per quelli avvisati e «non prima del»
// nome + 90 giorni per gli altri. Voci non legge il disco: è la lista dell'ultima lettura.
func TestVociPerLaPagina(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchia, nuova := adesso.Add(-giorni(80)), adesso.Add(-giorni(10))
	x.cartella(t, scambio.CartellaMessiDaParte, nomeMessi(vecchia, 1))
	x.file(t, nomeDopo(nuova, 2))
	if v := x.p.Voci(); len(v) != 0 {
		t.Fatalf("prima della lettura: %+v", v)
	}
	if err := x.p.Rileggi(context.Background(), adesso); err != nil {
		t.Fatal(err)
	}
	v := x.p.Voci()
	if len(v) != 2 || v[0].Nome != filepath.Join(scambio.CartellaMessiDaParte, nomeMessi(vecchia, 1)) || v[1].Nome != nomeDopo(nuova, 2) {
		t.Fatalf("voci: %+v", v)
	}
	if !v[0].Cancellazione().Equal(adesso.Add(giorni(14))) || !v[0].NonPrimaDel().Equal(vecchia.Add(giorni(90))) {
		t.Fatalf("avvisata: %v %v", v[0].Cancellazione(), v[0].NonPrimaDel())
	}
	if !v[1].Cancellazione().IsZero() || !v[1].NonPrimaDel().Equal(nuova.Add(giorni(90))) {
		t.Fatalf("non avvisata: %v %v", v[1].Cancellazione(), v[1].NonPrimaDel())
	}
	// La lista è una copia: cambiarla non cambia quella del banner.
	v[0].Nome = "altro"
	if x.p.Voci()[0].Nome == "altro" {
		t.Fatal("Voci dà la lista interna")
	}
}

// Slice 216b (revisione): la fascia del giro in parole per la pagina, dalle costanti del lavoro.
func TestFasciaInParole(t *testing.T) {
	if f := FasciaInParole(); f != "fra le 07:00 e le 19:59" {
		t.Fatal(f)
	}
}
