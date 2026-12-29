package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/giornale"
)

// Voce OPS-22, in parte: niente segno «inventario:» (la voce chiude con gestrip aggiorna della 211).

var oraGiornale = time.Date(2026, 12, 17, 20, 30, 0, 0, time.UTC)

// mettiGiornale scrive nella cartella dati un giornale con le modifiche di cambia a un aggiornamento riuscito.
func mettiGiornale(t *testing.T, dati string, cambia func(*giornale.Registrazione)) {
	t.Helper()
	inizio, fine := oraGiornale, oraGiornale.Add(10*time.Minute)
	r := giornale.Registrazione{Formato: 1, Operazione: "aggiornamento", Da: "1.4.0", A: "1.5.0",
		Passi: []string{"backup", "cambio di versione", "riavvio"}, Iniziata: &inizio, Passo: 3,
		Esito: giornale.EsitoRiuscita, Finita: &fine}
	if cambia != nil {
		cambia(&r)
	}
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dati, giornale.NomeGiornale), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func interrottaAlPasso2(r *giornale.Registrazione) { r.Passo, r.Esito, r.Finita = 2, "", nil }

// serve con un giornale che ferma non parte: nel registro un messaggio per il titolare (cosa, a che passo, i dati non toccati,
// chi chiamare, il comando esatto) e niente database creato, niente file nuovi nella cartella dei dati.
func TestServeFermoDalGiornale(t *testing.T) {
	casi := []struct {
		nome     string
		prepara  func(t *testing.T, dati string)
		contiene []string
	}{
		{"interrotta", func(t *testing.T, dati string) { mettiGiornale(t, dati, interrottaAlPasso2) },
			[]string{"GestRip non parte", "si è interrotta a metà", "aggiornamento da 1.4.0 a 1.5.0",
				"17/12/2026 alle 21:30", "passo 2 di 3, «cambio di versione»",
				"Da allora GestRip non riparte da solo e non tocca i dati finché chi ti aiuta con GestRip non controlla.",
				"Spegnere e riaccendere non serve: il messaggio resterà questo.",
				"Non cancellare né spostare file nella cartella di GestRip.", "chiama chi ti aiuta con GestRip", "gestrip giornale stato"}},
		{"fallita senza ritorno pulito", func(t *testing.T, dati string) {
			mettiGiornale(t, dati, func(r *giornale.Registrazione) { r.Esito, r.Errore = giornale.EsitoFallitaSenzaRitorno, "x" })
		}, []string{"GestRip non parte", "il ritorno alla versione di prima non si è concluso", "passo 3 di 3, «riavvio»",
			"Non cancellare né spostare file nella cartella di GestRip.", "chiama chi ti aiuta con GestRip", "gestrip giornale stato"}},
		{"illeggibile", func(t *testing.T, dati string) {
			if err := os.WriteFile(filepath.Join(dati, giornale.NomeGiornale), []byte(`{"formato":1,"oper`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"GestRip non parte", "rovinato o incompleto", "Non cancellare né spostare file nella cartella di GestRip.",
			"chiama chi ti aiuta con GestRip", "gestrip giornale stato"}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dati := t.TempDir()
			c.prepara(t, dati)
			prima := vociDi(t, dati)
			db := filepath.Join(dati, "gestrip.db")
			var avvisi bytes.Buffer
			err := avviaServe(t, opzioniServe{DB: db, SenzaVolumeCifrato: true, avvisi: &avvisi})
			if !errors.Is(err, errPaginaDiBlocco) {
				t.Fatalf("serve con il giornale fermo non mostra la pagina di blocco: %v", err)
			}
			messaggio := avvisi.String()
			for _, s := range c.contiene {
				if !strings.Contains(messaggio, s) {
					t.Errorf("manca %q nel messaggio:\n%s", s, messaggio)
				}
			}
			if strings.Contains(messaggio, "non ha fatto altre modifiche") || strings.Count(messaggio, "non tocca i dati") > 1 {
				t.Errorf("frase vecchia o ripetuta:\n%s", messaggio)
			}
			if !strings.Contains(messaggio, "gestrip giornale stato -db "+db) {
				t.Errorf("il comando non dice la cartella dei dati non standard:\n%s", messaggio)
			}
			if dopo := vociDi(t, dati); dopo != prima {
				t.Errorf("serve fermo ha cambiato la cartella dei dati: %s → %s", prima, dopo)
			}
		})
	}
}

// vociDi elenca i nomi nella cartella.
func vociDi(t *testing.T, dati string) string {
	t.Helper()
	voci, err := os.ReadDir(dati)
	if err != nil {
		t.Fatal(err)
	}
	var nomi []string
	for _, v := range voci {
		nomi = append(nomi, v.Name())
	}
	return strings.Join(nomi, ",")
}

// Il comando nel messaggio è solo «gestrip giornale stato» con il database di sempre.
func TestMessaggioFermoDatabaseStandard(t *testing.T) {
	dati := t.TempDir()
	mettiGiornale(t, dati, interrottaAlPasso2)
	err := messaggioFermo(giornale.Leggi(dati), dbDiDefault)
	if !strings.Contains(err.Error(), "    gestrip giornale stato\n") {
		t.Errorf("messaggio:\n%s", err)
	}
}

// Senza giornale serve parte come sempre: nessun avviso sul giornale e nessun file nuovo (né giornale né lucchetto).
func TestServeSenzaGiornale(t *testing.T) {
	dati := t.TempDir()
	var avvisi bytes.Buffer
	if err := avviaServe(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), SenzaVolumeCifrato: true, avvisi: &avvisi}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(avvisi.String(), "giornale") {
		t.Errorf("avviso sul giornale senza giornale:\n%s", avvisi.String())
	}
	for _, n := range []string{giornale.NomeGiornale, giornale.NomeLucchetto} {
		if _, err := os.Lstat(filepath.Join(dati, n)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("serve ha creato %s", n)
		}
	}
}

// Riuscita, fallita con ritorno pulito e risolta a mano non fermano: serve parte con una riga nel registro.
func TestServeGiornaleCheNonFerma(t *testing.T) {
	casi := []struct {
		nome   string
		cambia func(*giornale.Registrazione)
		riga   string
	}{
		{"riuscita", nil, "gestrip: giornale delle operazioni: l'ultima operazione (aggiornamento da 1.4.0 a 1.5.0) " +
			"è riuscita il 17/12/2026 alle 21:40\n"},
		{"fallita con ritorno", func(r *giornale.Registrazione) {
			r.Esito, r.Errore = giornale.EsitoFallitaConRitorno, "il controllo d'avvio non ha risposto"
		}, "gestrip: ATTENZIONE: giornale delle operazioni: l'ultima operazione (aggiornamento da 1.4.0 a 1.5.0) è fallita " +
			"il 17/12/2026 alle 21:40 ed è tornata indietro pulita alla versione di prima (errore: il controllo d'avvio non ha risposto)\n"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			dati := t.TempDir()
			mettiGiornale(t, dati, c.cambia)
			var avvisi bytes.Buffer
			if err := avviaServe(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), SenzaVolumeCifrato: true, avvisi: &avvisi}); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(avvisi.String(), c.riga) {
				t.Errorf("manca la riga %q in:\n%s", c.riga, avvisi.String())
			}
		})
	}
}

// gestrip giornale stato: sola lettura, dice lo stato, se blocca, operazione, passi ed esito; non crea niente.
func TestGiornaleStato(t *testing.T) {
	dati := t.TempDir()
	db := filepath.Join(dati, "gestrip.db")
	var out bytes.Buffer
	if err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: db}, &out, clock.NuovoFinto(oraGiornale)); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Stato: nessuna operazione") {
		t.Errorf("senza giornale:\n%s", out.String())
	}
	mettiGiornale(t, dati, interrottaAlPasso2)
	if err := os.WriteFile(filepath.Join(dati, ".giornale-42.tmp"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	prima := vociDi(t, dati)
	out.Reset()
	if err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: db}, &out, clock.NuovoFinto(oraGiornale)); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"Stato: interrotta", "GestRip non parte", "Operazione: aggiornamento da 1.4.0 a 1.5.0",
		"1. backup: fatto", "→ 2. cambio di versione: iniziato, senza esito", "3. riavvio: non iniziato", ".giornale-42.tmp",
		"gestrip giornale risolvi -conferma RISOLTO"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("manca %q in:\n%s", s, out.String())
		}
	}
	if vociDi(t, dati) != prima {
		t.Error("stato ha cambiato la cartella dei dati")
	}
}

// gestrip giornale risolvi: con una parola diversa da RISOLTO non fa niente e lo dice; con RISOLTO conserva il
// giornale di prima nello storico, scrive la risoluzione e serve riparte.
func TestGiornaleRisolvi(t *testing.T) {
	dati := t.TempDir()
	db := filepath.Join(dati, "gestrip.db")
	mettiGiornale(t, dati, interrottaAlPasso2)
	vecchio, _ := os.ReadFile(filepath.Join(dati, giornale.NomeGiornale))
	prima := vociDi(t, dati)
	orologio := clock.NuovoFinto(oraGiornale.Add(time.Hour))
	for _, parola := range []string{"", "risolto", "Risolto", "RISOLTO ", "SI"} {
		var out bytes.Buffer
		err := comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: db, Conferma: parola}, &out, orologio)
		if !errors.Is(err, errConfermaGiornale) {
			t.Errorf("parola %q: %v", parola, err)
		}
	}
	if vociDi(t, dati) != prima {
		t.Error("una parola sbagliata ha cambiato la cartella dei dati")
	}
	var out bytes.Buffer
	if err := comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: db, Conferma: "RISOLTO", Nota: "controllato, versione 1.4.0 rimessa"},
		&out, orologio); err != nil {
		t.Fatal(err)
	}
	storico := filepath.Join(dati, "giornale-storico-20261217-223000.json")
	for _, s := range []string{"Giornale risolto a mano il 17/12/2026 alle 22:30", storico, "nessuna operazione è in sospeso"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("manca %q in:\n%s", s, out.String())
		}
	}
	if b, _ := os.ReadFile(storico); !bytes.Equal(b, vecchio) {
		t.Error("lo storico non è il giornale di prima")
	}
	let := giornale.Leggi(dati)
	if let.Stato != giornale.RisoltaAMano || let.Reg.Risolta.Nota != "controllato, versione 1.4.0 rimessa" {
		t.Errorf("dopo risolvi: %+v", let)
	}
	out.Reset()
	if err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: db}, &out, orologio); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"nessuna operazione in sospeso", "controllato, versione 1.4.0 rimessa", "interrotta"} {
		if !strings.Contains(out.String(), s) {
			t.Errorf("stato dopo risolvi, manca %q in:\n%s", s, out.String())
		}
	}
	// Ora non c'è niente da risolvere.
	if err := comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: db, Conferma: "RISOLTO"}, io.Discard, orologio); !errors.Is(err, giornale.ErrNienteDaRisolvere) {
		t.Errorf("seconda risolvi: %v", err)
	}
	var avvisi bytes.Buffer
	if err := avviaServe(t, opzioniServe{DB: db, SenzaVolumeCifrato: true, avvisi: &avvisi}); err != nil {
		t.Fatalf("serve dopo risolvi: %v", err)
	}
	if !strings.Contains(avvisi.String(), "nessuna operazione in sospeso") {
		t.Errorf("avvisi dopo risolvi:\n%s", avvisi.String())
	}
}

// Con il lucchetto delle operazioni tenuto da un altro, risolvi esce subito e non cambia niente.
func TestGiornaleRisolviOccupato(t *testing.T) {
	dati := t.TempDir()
	mettiGiornale(t, dati, interrottaAlPasso2)
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Rilascia() }()
	prima := vociDi(t, dati)
	err = comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: filepath.Join(dati, "g.db"), Conferma: "RISOLTO"}, io.Discard,
		clock.NuovoFinto(oraGiornale))
	if !errors.Is(err, giornale.ErrOccupato) {
		t.Errorf("risolvi con il lucchetto occupato: %v", err)
	}
	if vociDi(t, dati) != prima {
		t.Error("risolvi occupato ha cambiato la cartella dei dati")
	}
}

// Le opzioni: azioni stato e risolvi, -conferma solo per risolvi, niente argomenti in più, nota senza caratteri di
// controllo e non lunghissima.
func TestOpzioniDiGiornale(t *testing.T) {
	buoni := [][]string{{"stato"}, {"stato", "-db", "/x/g.db"}, {"risolvi", "-conferma", "RISOLTO"},
		{"risolvi", "-conferma", "no"}, {"risolvi", "-conferma", "RISOLTO", "-nota", "fatto"}, {"risolvi"}}
	for _, a := range buoni {
		if _, err := opzioniDiGiornale(a); err != nil {
			t.Errorf("%q: %v", a, err)
		}
	}
	cattivi := [][]string{nil, {"boh"}, {"stato", "x"}, {"stato", "-conferma", "RISOLTO"}, {"stato", "-nota", "x"},
		{"risolvi", "-conferma", "RISOLTO", "x"}, {"risolvi", "-nota", "a\nb"}, {"risolvi", "-nota", strings.Repeat("a", 501)},
		{"risolvi", "-nota", "a\u202eb"}, {"risolvi", "-nota", "a\u2028b"}, {"risolvi", "-nota", "a\u2029b"}, {"risolvi", "-nota", "a\u200bb"},
		{"stato", "-db", ""}}
	for _, a := range cattivi {
		if _, err := opzioniDiGiornale(a); !errors.Is(err, errUsoGiornale) {
			t.Errorf("%q: %v", a, err)
		}
	}
	o, _ := opzioniDiGiornale([]string{"stato"})
	if o.DB != dbDiDefault {
		t.Errorf("database di default %q", o.DB)
	}
}

// Un temporaneo rimasto senza giornale: nessuna operazione, e l'avviso non dice «vale giornale.json» (non c'è).
func TestServeTemporaneoSenzaGiornale(t *testing.T) {
	dati := t.TempDir()
	if err := os.WriteFile(filepath.Join(dati, ".giornale-7.tmp"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var avvisi bytes.Buffer
	if err := avviaServe(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), SenzaVolumeCifrato: true, avvisi: &avvisi}); err != nil {
		t.Fatal(err)
	}
	a := avvisi.String()
	if !strings.Contains(a, "(.giornale-7.tmp)") || !strings.Contains(a, "è ignorato: nessuna operazione era iniziata") ||
		strings.Contains(a, "vale giornale.json") {
		t.Errorf("avviso del temporaneo senza giornale:\n%s", a)
	}
	var out bytes.Buffer
	if err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: filepath.Join(dati, "gestrip.db")}, &out, clock.NuovoFinto(oraGiornale)); err != nil {
		t.Fatal(err)
	}
	if o := out.String(); !strings.Contains(o, "nessuna operazione era iniziata") || strings.Contains(o, "vale solo giornale.json") {
		t.Errorf("stato con il solo temporaneo:\n%s", o)
	}
}

// I testi letti dal giornale (errore, problema, nomi) arrivano sul terminale e nel registro con i caratteri di
// controllo, di formato (bidi) e i separatori di riga resi visibili, mai così come sono.
func TestGiornaleTestiVisibili(t *testing.T) {
	cattivi := "a\u202eb\x1b[31mc\u2028d\ne"
	dati := t.TempDir()
	mettiGiornale(t, dati, func(r *giornale.Registrazione) {
		r.Esito, r.Errore, r.Passi[0] = giornale.EsitoFallitaConRitorno, cattivi, cattivi
	})
	var avvisi bytes.Buffer
	if err := controllaGiornale(filepath.Join(dati, "gestrip.db"), &avvisi); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: filepath.Join(dati, "gestrip.db")}, &out, clock.NuovoFinto(oraGiornale)); err != nil {
		t.Fatal(err)
	}
	mettiGiornale(t, dati, func(r *giornale.Registrazione) {
		r.Passo, r.Esito, r.Finita, r.Operazione = 1, "", nil, cattivi
	})
	fermo := controllaGiornale(filepath.Join(dati, "gestrip.db"), io.Discard)
	for nome, testo := range map[string]string{"avviso": avvisi.String(), "stato": out.String(), "serve fermo": fermo.Error()} {
		for _, r := range []string{"\u202e", "\x1b", "\u2028", "d\ne"} {
			if strings.Contains(testo, r) {
				t.Errorf("%s: carattere %q arrivato così com'è:\n%s", nome, r, testo)
			}
		}
		if !strings.Contains(testo, `\u202e`) {
			t.Errorf("%s: il carattere bidi non è reso visibile:\n%s", nome, testo)
		}
	}
	// Problema di un giornale illeggibile: lo stesso filtro.
	if err := os.WriteFile(filepath.Join(dati, giornale.NomeGiornale), []byte("{\"formato\u202e\":1}"), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := comandoGiornale(opzioniGiornale{Azione: "stato", DB: filepath.Join(dati, "gestrip.db")}, &out, clock.NuovoFinto(oraGiornale)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "\u202e") {
		t.Errorf("problema non filtrato:\n%s", out.String())
	}
}

// risolvi con giornale.json che è una cartella: dice al tecnico di spostarla a mano e non fa niente.
func TestGiornaleRisolviCartella(t *testing.T) {
	dati := t.TempDir()
	if err := os.Mkdir(filepath.Join(dati, giornale.NomeGiornale), 0o700); err != nil {
		t.Fatal(err)
	}
	prima := vociDi(t, dati)
	err := comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: filepath.Join(dati, "g.db"), Conferma: "RISOLTO"}, io.Discard,
		clock.NuovoFinto(oraGiornale))
	if !errors.Is(err, giornale.ErrNonFileNormale) || !strings.Contains(err.Error(), "Spostalo a mano") {
		t.Errorf("risolvi su una cartella: %v", err)
	}
	if strings.Contains(err.Error(), "operation not permitted") {
		t.Errorf("errore grezzo: %v", err)
	}
	if vociDi(t, dati) != prima+","+giornale.NomeLucchetto && vociDi(t, dati) != giornale.NomeLucchetto+","+prima {
		t.Errorf("risolvi ha cambiato la cartella: %s", vociDi(t, dati))
	}
}

// Ogni caso ha la sua frase sul riaccendere: solo un aggiornamento o un torna-indietro interrotti possono ripartire da
// soli (slice 269); per ogni altro caso il messaggio resta quello di sempre.
func TestMessaggioFermoFraseDelRiaccendere(t *testing.T) {
	const (
		puo    = "Se è appena mancata la corrente aspetta 20 minuti: GestRip controlla da solo se può ripartire. Se il messaggio resta questo, chiama chi ti aiuta con GestRip: continuare a spegnere e riaccendere di solito non serve."
		nonPuo = "Spegnere e riaccendere non serve: il messaggio resterà questo."
		fermo  = "GestRip non riparte da solo e non tocca i dati finché chi ti aiuta con GestRip non controlla."
	)
	for _, c := range []struct {
		nome, operazione, db string
		stato                giornale.Stato
		riparte              bool
	}{
		{"aggiornamento interrotto", "aggiornamento", dbDiDefault, giornale.Interrotta, true},
		{"torna-indietro interrotto", "torna-indietro", dbDiDefault, giornale.Interrotta, true},
		{"aggiornamento interrotto, altra cartella", "aggiornamento", "/srv/prova/gestrip.db", giornale.Interrotta, false},
		{"aggiornamento interrotto, altro file", "aggiornamento", filepath.Join(filepath.Dir(dbDiDefault), "demo.db"), giornale.Interrotta, false},
		{"ripristino interrotto", "ripristino", dbDiDefault, giornale.Interrotta, false},
		{"import interrotto", "import", dbDiDefault, giornale.Interrotta, false},
		{"operazione sconosciuta interrotta", "", dbDiDefault, giornale.Interrotta, false},
		{"aggiornamento fallito senza ritorno", "aggiornamento", dbDiDefault, giornale.FallitaSenzaRitorno, false},
		{"torna-indietro fallito senza ritorno", "torna-indietro", dbDiDefault, giornale.FallitaSenzaRitorno, false},
		{"illeggibile", "", dbDiDefault, giornale.Illeggibile, false},
	} {
		t.Run(c.nome, func(t *testing.T) {
			m := messaggioFermo(giornale.Lettura{Stato: c.stato, Reg: &giornale.Registrazione{Operazione: c.operazione}}, c.db).Error()
			if strings.Contains(m, puo) != c.riparte || strings.Contains(m, nonPuo) == c.riparte || strings.Contains(m, fermo) == c.riparte {
				t.Errorf("frase sbagliata (può ripartire: %v):\n%s", c.riparte, m)
			}
		})
	}
}

// La ripresa vale solo per il database della macchina: un altro file nella stessa cartella (un negozio finto) non deve
// chiedere niente all'aiutante né chiudere il giornale del negozio.
func TestLuoghiDellaMacchinaSoloIlSuoDatabase(t *testing.T) {
	dati := filepath.Dir(dbDiDefault)
	for db, vale := range map[string]bool{dbDiDefault: true, dati + "/./gestrip.db": true, dati + "/demo.db": false,
		"/srv/prova/gestrip.db": false, "gestrip.db": false} {
		if (luoghiDellaMacchina(db) != nil) != vale {
			t.Errorf("%s: ripresa %v, atteso %v", db, !vale, vale)
		}
	}
	// Un collegamento verso il database della macchina non è il suo percorso: niente ripresa.
	link := filepath.Join(t.TempDir(), "gestrip.db")
	if err := os.Symlink(dbDiDefault, link); err != nil {
		t.Fatal(err)
	}
	if luoghiDellaMacchina(link) != nil {
		t.Error("ripresa accesa da un collegamento simbolico")
	}
}
