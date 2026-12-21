package pulizia

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// Le regole di Stefano (D-203, D-226) sono numeri fissati: cambiarli è una decisione, non un ritocco.
func TestRegoleFissate(t *testing.T) {
	if GiorniConservazione != 90 || GiorniAvviso != 14 || CopieDaTenere != 3 || CopieMigrazioneDaTenere != 3 ||
		RiproveOccupato != 6 || AttesaRiprova != 10*time.Minute || PrefissoTemporanea != ".pulizia-" {
		t.Fatal("regole della pulizia cambiate")
	}
}

// La fascia è 07:00–19:59 di Roma, con l'ora legale e senza; una volta al giorno.
func TestDovutoFascia(t *testing.T) {
	casi := []struct {
		q    time.Time
		vale bool
	}{
		{time.Date(2027, 1, 15, 5, 59, 0, 0, time.UTC), false}, // 06:59 d'inverno
		{time.Date(2027, 1, 15, 6, 0, 0, 0, time.UTC), true},   // 07:00
		{time.Date(2027, 1, 15, 18, 59, 0, 0, time.UTC), true}, // 19:59
		{time.Date(2027, 1, 15, 19, 0, 0, 0, time.UTC), false}, // 20:00
		{time.Date(2027, 7, 15, 4, 59, 0, 0, time.UTC), false}, // 06:59 d'estate
		{time.Date(2027, 7, 15, 5, 0, 0, 0, time.UTC), true},   // 07:00
		{time.Date(2027, 7, 15, 17, 59, 0, 0, time.UTC), true}, // 19:59
		{time.Date(2027, 7, 15, 18, 0, 0, 0, time.UTC), false}, // 20:00
	}
	for _, c := range casi {
		if dovuto(c.q, clock.Data{}) != c.vale {
			t.Errorf("%v (Roma %v): atteso %v", c.q, clock.Locale(c.q), c.vale)
		}
	}
	if q := time.Date(2027, 1, 15, 9, 0, 0, 0, time.UTC); dovuto(q, clock.DataDi(q)) {
		t.Error("due volte nello stesso giorno")
	}
}

// avvisoNellAudit scrive a mano una riga d'avviso per la voce (dati facoltativi).
func (x *prova) avvisoNellAudit(t *testing.T, nome string, dati map[string]any) {
	t.Helper()
	if err := x.p.Audit.Registra(context.Background(), audit.Contesto{Attore: AttoreAudit}, AzioneInScadenza, "update", nome,
		"ok", dati); err != nil {
		t.Fatal(err)
	}
}

// Il primo avviso viene dall'audit: la PRIMA riga (non l'ultima), il suo notice_at o, se manca, l'ora della riga; e
// la cancellazione non arriva mai prima dei 90 giorni dal nome, anche con un avviso più vecchio.
func TestPrimoAvvisoDallAudit(t *testing.T) {
	t.Run("mai prima dei 90 giorni", func(t *testing.T) {
		x := nuovaProva(t)
		x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
		q := adesso.Add(-giorni(200))
		m := nomeMessi(q, 1)
		x.cartella(t, scambio.CartellaMessiDaParte, m)
		x.avvisoNellAudit(t, filepath.Join(scambio.CartellaMessiDaParte, m),
			map[string]any{"notice_at": q.Add(giorni(10)).Format(time.RFC3339Nano)})
		x.giro(t, q.Add(giorni(GiorniConservazione)-time.Second))
		if !x.presente(t, scambio.CartellaMessiDaParte, m) {
			t.Fatal("cancellato prima dei 90 giorni dal nome")
		}
		x.giro(t, q.Add(giorni(GiorniConservazione)))
		if x.presente(t, scambio.CartellaMessiDaParte, m) {
			t.Fatal("non cancellato a 90 giorni")
		}
	})
	t.Run("la prima riga", func(t *testing.T) {
		x := nuovaProva(t)
		x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
		q := adesso.Add(-giorni(200))
		m := nomeMessi(q, 1)
		x.cartella(t, scambio.CartellaMessiDaParte, m)
		nome := filepath.Join(scambio.CartellaMessiDaParte, m)
		x.avvisoNellAudit(t, nome, map[string]any{"notice_at": q.Add(giorni(80)).Format(time.RFC3339Nano)})
		x.avvisoNellAudit(t, nome, map[string]any{"notice_at": q.Add(giorni(85)).Format(time.RFC3339Nano)})
		x.giro(t, q.Add(giorni(94)))
		if x.presente(t, scambio.CartellaMessiDaParte, m) {
			t.Fatal("contato l'ultimo avviso invece del primo")
		}
	})
	t.Run("riga senza notice_at", func(t *testing.T) {
		x := nuovaProva(t)
		x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
		m := nomeMessi(adesso.Add(-giorni(200)), 1)
		x.cartella(t, scambio.CartellaMessiDaParte, m)
		x.avvisoNellAudit(t, filepath.Join(scambio.CartellaMessiDaParte, m), map[string]any{"kind": TipoMessiDaParte})
		x.giro(t, adesso.Add(giorni(GiorniAvviso)-time.Second))
		if !x.presente(t, scambio.CartellaMessiDaParte, m) {
			t.Fatal("cancellato prima di 14 giorni dalla riga")
		}
		x.giro(t, adesso.Add(giorni(GiorniAvviso)))
		if x.presente(t, scambio.CartellaMessiDaParte, m) {
			t.Fatal("l'ora della riga senza notice_at non vale come primo avviso")
		}
	})
}

// Il banner: dal più vecchio, solo da quando c'è l'avviso, con la versione del giornale (Da di un torna-indietro, A di
// un aggiornamento) e la data di cancellazione nella riga d'audit. Con stato.json assente Rileggi non legge niente.
func TestBannerOrdineVersioniEData(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	q1, q2 := adesso.Add(-giorni(85)), adesso.Add(-giorni(80))
	x.operazione(t, q1, OperazioneTornaIndietro, "1.2.0", "1.1.0", id(1), giornale.EsitoRiuscita)
	x.operazione(t, q2, OperazioneAggiornamento, "1.1.0", "1.3.0", id(2), giornale.EsitoFallitaConRitorno)
	m, d := nomeMessi(q1, 1), nomeDopo(q2, 2)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	x.file(t, d)
	if err := x.p.Rileggi(context.Background(), adesso); err != nil {
		t.Fatal(err)
	}
	if v := x.p.InScadenza(adesso.Add(-time.Second)); len(v) != 0 {
		t.Fatalf("banner prima dell'avviso: %+v", v)
	}
	v := x.p.InScadenza(adesso)
	if len(v) != 2 || v[0].Nome != filepath.Join(scambio.CartellaMessiDaParte, m) || v[0].Versione != "1.2.0" ||
		v[1].Nome != d || v[1].Versione != "1.3.0" {
		t.Fatalf("banner: %+v", v)
	}
	var dati string
	if err := x.p.DB.Lettura.QueryRow(`SELECT dati FROM eventi_audit WHERE azione = ? AND id_risorsa = ?`, AzioneInScadenza,
		d).Scan(&dati); err != nil {
		t.Fatal(err)
	}
	if data := clock.Locale(adesso.Add(giorni(GiorniAvviso))).Format("2006-01-02"); !strings.Contains(dati, `"deletion_date":"`+data+`"`) {
		t.Fatalf("data di cancellazione nell'audit: %s (attesa %s)", dati, data)
	}
	// stato.json assente: Rileggi non scrive avvisi e il banner è vuoto.
	y := nuovaProva(t)
	y.cartella(t, scambio.CartellaMessiDaParte, nomeMessi(q2, 3))
	if err := y.p.Rileggi(context.Background(), adesso); err != nil {
		t.Fatal(err)
	}
	if len(y.p.InScadenza(adesso)) != 0 || y.righe(t, AzioneInScadenza) != 0 {
		t.Fatal("stato assente: Rileggi ha letto i dati messi da parte")
	}
}

// Uno storico del giornale illeggibile: scambio-prima non si tocca (non si sa quale copia serve al torna-indietro);
// le copie prima delle migrazioni sì.
func TestStoricoIlleggibile(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(100))
	for i := 1; i <= 4; i++ {
		x.file(t, scambio.CartellaCopie, id(10+i), scambio.NomeDatabase)
		x.file(t, nomePrimaDi(vecchio.Add(giorni(i)), i))
	}
	if err := os.WriteFile(filepath.Join(x.dati, "giornale-storico-20270101-000000.json"), []byte("{rotto"), 0o600); err != nil {
		t.Fatal(err)
	}
	es := x.giro(t, adesso)
	for i := 1; i <= 4; i++ {
		if !x.presente(t, scambio.CartellaCopie, id(10+i)) {
			t.Errorf("storico illeggibile: tolta la copia %d", i)
		}
	}
	if len(es.Tolte[TipoCopiaMigrazione]) != 1 {
		t.Fatalf("prima-di: %v", es.Tolte)
	}
}

// La copia protetta è quella dell'ULTIMO aggiornamento riuscito (il giornale di adesso prima dello storico), una sola,
// e mai quella di un torna-indietro.
func TestCopiaProtettaUltimoAggiornamentoRiuscito(t *testing.T) {
	casi := map[string]struct {
		op2      string
		protetta int
	}{
		"due aggiornamenti riusciti":         {OperazioneAggiornamento, 2},
		"aggiornamento e poi torna-indietro": {OperazioneTornaIndietro, 1},
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			x := nuovaProva(t)
			x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
			base := adesso.Add(-giorni(30))
			x.operazione(t, base, OperazioneAggiornamento, "1.0.0", "1.1.0", id(1), giornale.EsitoRiuscita)
			x.operazione(t, base.Add(giorni(1)), c.op2, "1.1.0", "1.2.0", id(2), giornale.EsitoRiuscita)
			x.file(t, scambio.CartellaCopie, id(1), scambio.NomeDatabase)
			x.file(t, scambio.CartellaCopie, id(2), scambio.NomeDatabase)
			for i := 10; i <= 13; i++ { // più recenti, senza operazione nel giornale
				x.file(t, scambio.CartellaCopie, id(i), scambio.NomeDatabase)
				q := adesso.Add(-time.Duration(i) * time.Hour)
				_ = os.Chtimes(filepath.Join(x.dati, scambio.CartellaCopie, id(i)), q, q)
			}
			es := x.giro(t, adesso)
			tolta := 3 - c.protetta // 1 o 2
			atteso := []string{filepath.Join(scambio.CartellaCopie, id(tolta)), filepath.Join(scambio.CartellaCopie, id(13))}
			if got := slices.Sorted(slices.Values(es.Tolte[TipoCopiaScambio])); !slices.Equal(got, atteso) {
				t.Fatalf("tolte %v, attese %v", got, atteso)
			}
		})
	}
}

// Con la cartella della richiesta che non si riesce a guardare il giro si salta.
func TestGiroSaltatoRichiestaNonGuardabile(t *testing.T) {
	x := nuovaProva(t)
	tutte := vecchieDaTogliere(t, x)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	cart := x.cartella(t, filepath.Base(scambio.CartellaRichiesta))
	if err := os.Chmod(cart, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(cart, 0o700) })
	if _, err := os.Lstat(filepath.Join(cart, scambio.NomeRichiesta)); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Skip("la cartella si guarda lo stesso (root?)")
	}
	es, err := x.p.Giro(context.Background(), adesso)
	if err != nil || es.Saltato == "" || !tutte() {
		t.Fatalf("esito %+v %v", es, err)
	}
}

// Una cancellazione non riuscita non è contata come fatta, non toglie i vicini del gruppo dopo il database e la voce
// resta nel banner; quando riesce la voce sparisce dal banner.
func TestTogliNonRiuscita(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(200))
	m, d := nomeMessi(vecchio, 1), nomeDopo(vecchio, 2)
	x.file(t, scambio.CartellaMessiDaParte, m, scambio.NomeDatabase)
	x.file(t, d)
	x.file(t, d+"-wal")
	x.giro(t, adesso)
	vera := rinomina
	t.Cleanup(func() { rinomina = vera })
	rinomina = func(fd int, da, a string) error {
		if da == m || da == d {
			return errors.New("disco rotto")
		}
		return vera(fd, da, a)
	}
	dopo := adesso.Add(giorni(GiorniAvviso))
	es, err := x.p.Giro(context.Background(), dopo)
	if err == nil || len(es.Tolte[TipoMessiDaParte]) != 0 || len(es.Tolte[TipoDopoRitorno]) != 0 {
		t.Fatalf("esito %+v %v", es, err)
	}
	if !x.presente(t, d+"-wal") || !x.presente(t, scambio.CartellaMessiDaParte, m) {
		t.Fatal("tolto un vicino dopo il database non tolto")
	}
	if v := x.p.InScadenza(dopo); len(v) != 2 {
		t.Fatalf("banner dopo la cancellazione non riuscita: %+v", v)
	}
	rinomina = vera
	x.giro(t, dopo)
	if v := x.p.InScadenza(dopo); len(v) != 0 || x.presente(t, d+"-wal") {
		t.Fatalf("banner dopo la cancellazione: %+v", v)
	}
}

// Le temporanee della pulizia si tolgono nella cartella dei dati, in scambio-prima e in messi-da-parte; nomi simili
// (una cifra in più, una lettera oltre la f, 16 cifre senza il prefisso) restano. Una temporanea che non si toglie non
// è contata.
func TestTemporaneeOvunque(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	tmp := []string{PrefissoTemporanea + "0123456789abcdef", filepath.Join(scambio.CartellaCopie, PrefissoTemporanea+"fedcba9876543210"),
		filepath.Join(scambio.CartellaMessiDaParte, PrefissoTemporanea+"00000000000000ff")}
	for _, n := range tmp {
		x.file(t, n, "dentro")
	}
	simili := []string{PrefissoTemporanea + "0123456789abcdef0", PrefissoTemporanea + "0123456789abcdeg", "0123456789abcdef",
		filepath.Join(scambio.CartellaMessiDaParte, "0123456789abcdef")}
	for _, n := range simili {
		x.file(t, n)
	}
	es := x.giro(t, adesso)
	if got := slices.Sorted(slices.Values(es.Tolte[TipoTemporanea])); !slices.Equal(got, slices.Sorted(slices.Values(tmp))) {
		t.Fatalf("temporanee tolte %v", got)
	}
	for _, n := range simili {
		if !x.presente(t, n) {
			t.Errorf("tolto %s", n)
		}
	}
	// Una temporanea che non si riesce a togliere (cartella senza scrittura) dà un errore e non è contata.
	bloccata := x.cartella(t, scambio.CartellaMessiDaParte, PrefissoTemporanea+"1111111111111111")
	x.file(t, scambio.CartellaMessiDaParte, PrefissoTemporanea+"1111111111111111", "dentro")
	if err := os.Chmod(bloccata, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(bloccata, 0o700) })
	es, err := x.p.Giro(context.Background(), adesso)
	if err == nil || len(es.Tolte[TipoTemporanea]) != 0 {
		t.Fatalf("temporanea bloccata: %+v %v", es, err)
	}
}

// Copie prima delle migrazioni con la stessa ora: decide il numero della migrazione (si tiene il più alto).
func TestPrimaDiStessaOra(t *testing.T) {
	x := nuovaProva(t)
	q := adesso.Add(-giorni(10))
	for i := 1; i <= 4; i++ {
		x.file(t, nomePrimaDi(q, i))
	}
	es := x.giro(t, adesso)
	if !slices.Equal(es.Tolte[TipoCopiaMigrazione], []string{nomePrimaDi(q, 1)}) {
		t.Fatalf("tolte %v", es.Tolte)
	}
}

// Ordine di scambio-prima dalla data di modifica anche sotto il secondo.
func TestCopieScambioMillisecondi(t *testing.T) {
	x := nuovaProva(t)
	q := adesso.Add(-giorni(1))
	for i := 1; i <= 4; i++ {
		x.file(t, scambio.CartellaCopie, id(i), scambio.NomeDatabase)
		m := q.Add(time.Duration(i) * time.Millisecond)
		_ = os.Chtimes(filepath.Join(x.dati, scambio.CartellaCopie, id(i)), m, m)
	}
	es := x.giro(t, adesso)
	if !slices.Equal(es.Tolte[TipoCopiaScambio], []string{filepath.Join(scambio.CartellaCopie, id(1))}) {
		t.Fatalf("tolte %v", es.Tolte)
	}
}

// Voci con un nome valido ma del tipo sbagliato (un file al posto della cartella in messi-da-parte, una cartella al
// posto di un file dopo-… o di un suo vicino) non hanno avviso, non si contano e restano.
func TestNomiValidiTipoSbagliato(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(200))
	fileMessi := filepath.Join(scambio.CartellaMessiDaParte, nomeMessi(vecchio, 1))
	x.file(t, fileMessi)
	cartDopo := nomeDopo(vecchio, 2)
	x.cartella(t, cartDopo)
	// Un gruppo vero il cui -wal è una cartella: il database si toglie, la cartella resta, nessun errore.
	d := nomeDopo(vecchio, 3)
	x.file(t, d)
	x.cartella(t, d+"-wal")
	x.giro(t, adesso)
	es := x.giro(t, adesso.Add(giorni(GiorniAvviso)))
	if x.righe(t, AzioneInScadenza) != 1 || !slices.Equal(es.Tolte[TipoDopoRitorno], []string{d}) || len(es.Tolte[TipoMessiDaParte]) != 0 {
		t.Fatalf("avvisi %d, tolte %v", x.righe(t, AzioneInScadenza), es.Tolte)
	}
	for _, n := range []string{fileMessi, cartDopo, d + "-wal"} {
		if !x.presente(t, n) {
			t.Errorf("tolto %s", n)
		}
	}
}

// Le righe della pulizia: i nomi solo per i dati messi da parte (messi_da_parte e dopo_ritorno), non per le copie.
func TestAuditNomi(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	vecchio := adesso.Add(-giorni(200))
	m, d := nomeMessi(vecchio, 1), nomeDopo(vecchio, 2)
	x.cartella(t, scambio.CartellaMessiDaParte, m)
	x.file(t, d)
	for i := 1; i <= 4; i++ {
		x.file(t, scambio.CartellaCopie, id(10+i), scambio.NomeDatabase)
	}
	x.giro(t, adesso)
	x.giro(t, adesso.Add(giorni(GiorniAvviso)))
	riga := func(tipo string) string {
		var dati string
		if err := x.p.DB.Lettura.QueryRow(`SELECT dati FROM eventi_audit WHERE azione = ? AND id_risorsa = ?`, AzionePulizia,
			tipo).Scan(&dati); err != nil {
			t.Fatalf("%s: %v", tipo, err)
		}
		return dati
	}
	if r := riga(TipoMessiDaParte); !strings.Contains(r, m) || !strings.Contains(r, `"names"`) {
		t.Errorf("messi_da_parte: %s", r)
	}
	if r := riga(TipoDopoRitorno); !strings.Contains(r, d) || !strings.Contains(r, `"names"`) {
		t.Errorf("dopo_ritorno: %s", r)
	}
	if r := riga(TipoCopiaScambio); strings.Contains(r, `"names"`) || !strings.Contains(r, `"count":1`) {
		t.Errorf("scambio_prima: %s", r)
	}
}

// La riga dei download svuotati: una per svuotamento con qualcosa tolto, nessuna con la cartella già vuota. Un
// collegamento simbolico nei download si toglie senza seguirlo.
func TestDownloadAuditECollegamenti(t *testing.T) {
	x := nuovaProva(t)
	x.p.SenzaIndirizzo = true
	x.file(t, "aggiornamenti", "1.3.0", "manifest.json")
	fuori := t.TempDir()
	if err := os.WriteFile(filepath.Join(fuori, "importante"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fuori, filepath.Join(x.p.Download, "collegamento")); err != nil {
		t.Fatal(err)
	}
	if n, err := x.p.SvuotaDownload(context.Background()); n != 2 || err != nil {
		t.Fatalf("svuotamento: %d %v", n, err)
	}
	if _, err := os.Stat(filepath.Join(fuori, "importante")); err != nil {
		t.Fatal("seguito il collegamento")
	}
	if n, err := x.p.SvuotaDownload(context.Background()); n != 0 || err != nil {
		t.Fatalf("secondo svuotamento: %d %v", n, err)
	}
	if r := x.righe(t, AzioneDownloadSvuotati); r != 1 {
		t.Fatalf("righe dei download svuotati: %d", r)
	}
}

// All'avvio il lavoro svuota i download e legge il banner anche fuori dalla fascia; il giro del giorno svuota di nuovo
// i download (una versione scaricata dopo l'avvio).
func TestLavoroAvvioEGiroSvuotano(t *testing.T) {
	x := nuovaProva(t)
	x.p.SenzaIndirizzo = true
	x.file(t, "aggiornamenti", "1.3.0", "manifest.json")
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	o := clock.NuovoFinto(time.Date(2027, 3, 30, 3, 0, 0, 0, time.UTC)) // 05:00 a Roma
	x.cartella(t, scambio.CartellaMessiDaParte, nomeMessi(o.Adesso().Add(-giorni(80)), 1))
	x.p.Lavoro(context.Background(), func(context.Context, time.Duration) bool { return false }, o)
	if v, _ := os.ReadDir(x.p.Download); len(v) != 0 {
		t.Fatalf("download non svuotati all'avvio: %v", v)
	}
	if len(x.p.InScadenza(o.Adesso())) != 1 {
		t.Fatal("banner non letto all'avvio")
	}
	// 06:50 a Roma: la versione arriva dopo l'avvio, il giro delle 07:00 la toglie.
	y := nuovaProva(t)
	y.p.SenzaIndirizzo = true
	y.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	o = clock.NuovoFinto(time.Date(2027, 3, 30, 4, 50, 0, 0, time.UTC))
	passi := 0
	y.p.Lavoro(context.Background(), func(context.Context, time.Duration) bool {
		if passi == 0 {
			y.file(t, "aggiornamenti", "1.4.0", "manifest.json")
		}
		o.Sposta(time.Minute)
		passi++
		return passi < 30
	}, o)
	if v, _ := os.ReadDir(y.p.Download); len(v) != 0 {
		t.Fatalf("download non svuotati dal giro: %v", v)
	}
}

// Le riprove ripartono ogni giorno: con il lucchetto sempre occupato, 1+6 prove al giorno per due giorni.
func TestRiproveOgniGiorno(t *testing.T) {
	x := nuovaProva(t)
	x.stato(t, aggiorna.Scambio{Esito: aggiorna.EsitoRiuscito, Id: id(99), Da: "1.0.0", A: "1.1.0"})
	l, err := giornale.Prendi(x.dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	o := clock.NuovoFinto(time.Date(2027, 3, 30, 4, 50, 0, 0, time.UTC))
	prove := 0
	x.p.dopoGiro = func(time.Time, Esito) { prove++ }
	passi := 0
	x.p.Lavoro(context.Background(), func(context.Context, time.Duration) bool {
		o.Sposta(time.Minute)
		passi++
		return passi < 2*24*60
	}, o)
	if prove != 2*(1+RiproveOccupato) {
		t.Fatalf("prove in due giorni: %d", prove)
	}
}

// togli non segue un collegamento simbolico al posto del file o della cartella attesi.
func TestTogliNonSegueICollegamenti(t *testing.T) {
	dir := t.TempDir()
	bersaglio := filepath.Join(dir, "bersaglio")
	if err := os.WriteFile(bersaglio, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bersaglio, filepath.Join(dir, "collegamento")); err != nil {
		t.Fatal(err)
	}
	c, err := apriCartella(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.chiudi()
	if err := c.togli("collegamento", false); err == nil {
		t.Fatal("tolto un collegamento come se fosse un file")
	}
	if _, err := os.Lstat(filepath.Join(dir, "collegamento")); err != nil {
		t.Fatal("collegamento toccato")
	}
}
