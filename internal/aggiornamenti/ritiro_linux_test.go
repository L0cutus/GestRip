//go:build linux

package aggiornamenti

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/db"
)

// Il ritiro di una versione pronta (slice 243, D-243, voce 61): la cartella prende subito il nome «.ritirata-<versione>»,
// che resta su disco finché la riga dell'audit non è scritta. Un arresto in qualunque punto dopo la rinomina non rende di
// nuovo installabile la versione e non perde la riga.

// Il segno della 1.4.0, scritto per intero: il nome su disco è un contratto fra una versione di GestRip e la successiva.
const segno140 = ".ritirata-1.4.0"

// provaRitiro è una prova con l'audit vero (annuncio del ritiro) e il registro letto dal test.
type provaRitiro struct {
	*prova
	d    *db.DB
	vera func(context.Context, Pronto) error
	log  bytes.Buffer
}

func nuovaProvaRitiro(t *testing.T, canale string) *provaRitiro {
	t.Helper()
	p := &provaRitiro{prova: nuovaProva(t, canale)}
	d, o := databaseDiProva(t)
	p.d, p.vera = d, RitiroNellAudit(d, audit.Nuovo(d, o))
	p.c.AnnunciaRitiro = p.vera
	p.c.Registro = slog.New(slog.NewTextHandler(&p.log, nil))
	return p
}

// riavviato è quello di prova, con lo stesso registro.
func (p *provaRitiro) riavviato() *Controllore {
	c := p.prova.riavviato()
	c.Registro = p.c.Registro
	return c
}

func (p *prova) percorso(nome string) string { return filepath.Join(p.c.Cartella, nome) }

// scaricaPronta pubblica ver e la fa diventare la versione pronta.
func (p *prova) scaricaPronta(t *testing.T, canale, ver string) {
	t.Helper()
	p.s.pubblica(t, p.k, canale, ver)
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != ver {
		t.Fatalf("%+v %v", es, err)
	}
}

func (p *provaRitiro) esegui(t *testing.T, q string) {
	t.Helper()
	if _, err := p.d.Scrittura.Exec(q); err != nil {
		t.Fatal(err)
	}
}

func (p *provaRitiro) rifiutaAudit(t *testing.T) {
	t.Helper()
	p.esegui(t, `CREATE TRIGGER prova_rifiuta BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'rifiutato per prova'); END`)
}

func (p *provaRitiro) accettaAudit(t *testing.T) {
	t.Helper()
	p.esegui(t, `DROP TRIGGER prova_rifiuta`)
}

// righe vuole n righe updates.withdrawn in tutto, tutte della versione ver.
func (p *provaRitiro) righe(t *testing.T, ver string, n int) {
	t.Helper()
	var tutte int
	if err := p.d.Lettura.QueryRow(`SELECT count(*) FROM eventi_audit WHERE azione = ?`, AzioneAuditRitiro).Scan(&tutte); err != nil {
		t.Fatal(err)
	}
	if della := righeAudit(t, p.d, AzioneAuditRitiro, ver); della != n || tutte != n {
		t.Fatalf("righe %s: %d della %s, %d in tutto, attese %d", AzioneAuditRitiro, della, ver, tutte, n)
	}
}

// riga è la sola riga updates.withdrawn, senza id e ora.
func (p *provaRitiro) riga(t *testing.T) string {
	t.Helper()
	var r [6]string
	if err := p.d.Lettura.QueryRow(`SELECT attore, azione, risorsa, id_risorsa, esito, dati FROM eventi_audit WHERE azione = ?`,
		AzioneAuditRitiro).Scan(&r[0], &r[1], &r[2], &r[3], &r[4], &r[5]); err != nil {
		t.Fatal(err)
	}
	return strings.Join(r[:], "|")
}

func nonPronta(t *testing.T, c *Controllore) {
	t.Helper()
	if x, ok := c.Pronto(); ok {
		t.Fatalf("pronta %+v", x)
	}
}

// segnoVuoto vuole il segno sul disco come cartella vuota.
func (p *prova) segnoVuoto(t *testing.T, nome string) {
	t.Helper()
	if es, err := os.ReadDir(p.percorso(nome)); err != nil || len(es) != 0 {
		t.Fatalf("segno %s: %d voci, %v", nome, len(es), err)
	}
}

// saltaDaRoot: root scrive anche dove i permessi lo vietano, quindi il guasto non si provoca.
func saltaDaRoot(t *testing.T) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non fermano niente")
	}
}

// permessi cambia i permessi di una cartella e li rimette a 0700 alla fine (se c'è ancora).
func permessi(t *testing.T, dir string, m os.FileMode) {
	t.Helper()
	if err := os.Chmod(dir, m); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

// Arresto durante l'annuncio (un panico al suo posto): i lucchetti si rilasciano, e dopo il riavvio la versione
// ritirata non torna pronta, la riga si scrive una volta e non resta niente.
func TestRitiroArrestoDuranteLAnnuncio(t *testing.T) {
	p := nuovaProvaRitiro(t, "stabile")
	p.scaricaPronta(t, "stabile", "1.4.0")
	p.s.pubblica(t, p.k, "stabile", "1.2.0")
	p.c.AnnunciaRitiro = func(context.Context, Pronto) error { panic("arresto per prova") }
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("nessun panico")
			}
		}()
		_, _ = p.c.Controlla(bg)
	}()
	if !p.c.mu.TryLock() {
		t.Fatal("mutex non rilasciato")
	}
	p.c.mu.Unlock()
	l, err := BloccaCartella(p.c.Cartella)
	if err != nil {
		t.Fatalf("lucchetto non rilasciato: %v", err)
	}
	_ = l.Close()
	nonPronta(t, p.c)
	p.righe(t, "1.4.0", 0)

	p.c.AnnunciaRitiro = p.vera
	c := p.riavviato()
	if err := c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	nonPronta(t, c)
	p.righe(t, "1.4.0", 1)
	p.vociSono(t, NomeScaricamento)
	if es, err := c.Controlla(bg); err != nil || es.Pronta != "" {
		t.Fatalf("%+v %v", es, err)
	}
	p.righe(t, "1.4.0", 1)
	p.vociSono(t, NomeScaricamento)
}

// Arresto in ogni punto dopo la rinomina, con lo stato del disco preparato a mano: un controllore nuovo finisce il
// ritiro, sia con Riprendi sia con un controllo.
func TestRitiroArrestoNegliAltriPunti(t *testing.T) {
	rinomina := func(t *testing.T, p *provaRitiro) {
		if err := os.Rename(p.percorso("1.4.0"), p.percorso(segno140)); err != nil {
			t.Fatal(err)
		}
	}
	togli := func(t *testing.T, p *provaRitiro, nomi ...string) {
		for _, n := range nomi {
			if err := os.RemoveAll(filepath.Join(p.percorso(segno140), n)); err != nil {
				t.Fatal(err)
			}
		}
	}
	stati := []struct {
		nome    string
		prepara func(t *testing.T, p *provaRitiro)
	}{
		{"dopo la rinomina", rinomina},
		{"dopo l'annuncio", func(t *testing.T, p *provaRitiro) {
			rinomina(t, p)
			if err := p.vera(bg, Pronto{Versione: "1.4.0", Canale: "stabile"}); err != nil {
				t.Fatal(err)
			}
		}},
		{"pulizia a metà", func(t *testing.T, p *provaRitiro) {
			rinomina(t, p)
			togli(t, p, "bin", "manifest.json")
		}},
		{"cartella vuota", func(t *testing.T, p *provaRitiro) {
			if err := os.RemoveAll(p.percorso("1.4.0")); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(p.percorso(segno140), 0o700); err != nil {
				t.Fatal(err)
			}
		}},
	}
	chi := map[string]func(*Controllore) error{
		"Riprendi":  func(c *Controllore) error { return c.Riprendi(bg) },
		"Controlla": func(c *Controllore) error { _, err := c.Controlla(bg); return err },
	}
	for _, s := range stati {
		for nome, fai := range chi {
			t.Run(s.nome+"/"+nome, func(t *testing.T) {
				p := nuovaProvaRitiro(t, "stabile")
				p.scaricaPronta(t, "stabile", "1.4.0")
				p.s.pubblica(t, p.k, "stabile", "1.2.0")
				s.prepara(t, p)
				c := p.riavviato()
				for range 2 {
					if err := fai(c); err != nil {
						t.Fatal(err)
					}
					nonPronta(t, c)
					p.righe(t, "1.4.0", 1)
					p.vociSono(t, NomeScaricamento)
				}
			})
		}
	}
}

// Limite fissato: arresto prima della rinomina. Il ritiro non è ancora su disco: Riprendi ridà pronta la versione e il
// primo controllo riuscito la ritira.
func TestRitiroArrestoPrimaDellaRinomina(t *testing.T) {
	p := nuovaProvaRitiro(t, "stabile")
	p.scaricaPronta(t, "stabile", "1.4.0")
	p.s.pubblica(t, p.k, "stabile", "1.2.0")
	c := p.riavviato()
	if err := c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if x, ok := c.Pronto(); !ok || x.Versione != "1.4.0" {
		t.Fatalf("%+v %v", x, ok)
	}
	p.righe(t, "1.4.0", 0)
	if es, err := c.Controlla(bg); err != nil || es.Pronta != "" {
		t.Fatalf("%+v %v", es, err)
	}
	nonPronta(t, c)
	p.righe(t, "1.4.0", 1)
	p.vociSono(t, NomeScaricamento)
}

// Annuncio rifiutato dal database: il segno resta, vuoto, e la riga arriva al controllo dopo anche con l'indice non
// leggibile, o alla ripresa. È uguale a quella scritta al primo colpo, e il canale si ricava dal nome.
func TestRitiroAnnuncioSiRitenta(t *testing.T) {
	for _, caso := range []struct {
		nome, canale, ver string
		conRiprendi       bool
	}{
		{"controllo con il server giù", "stabile", "1.4.0", false},
		{"ripresa", "stabile", "1.4.0", true},
		{"beta, controllo con il server giù", "beta", "1.4.0-beta.2", false},
		{"beta, ripresa", "beta", "1.4.0-beta.2", true},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			ritira := func(rifiutata bool) *provaRitiro {
				p := nuovaProvaRitiro(t, caso.canale)
				p.scaricaPronta(t, caso.canale, caso.ver)
				p.s.pubblica(t, p.k, caso.canale, "1.2.0")
				if rifiutata {
					p.rifiutaAudit(t)
				}
				if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
					t.Fatalf("%+v %v", es, err)
				}
				nonPronta(t, p.c)
				return p
			}
			subito := ritira(false)
			subito.righe(t, caso.ver, 1)

			p := ritira(true)
			segno := ".ritirata-" + caso.ver
			p.righe(t, caso.ver, 0)
			p.vociSono(t, segno, NomeScaricamento)
			p.segnoVuoto(t, segno)
			if !strings.Contains(p.log.String(), "annuncio del ritiro non scritto") {
				t.Fatalf("nessun avviso: %s", p.log.String())
			}
			p.s.aggancio = func(w http.ResponseWriter, _ *http.Request) bool {
				w.WriteHeader(http.StatusServiceUnavailable)
				return true
			}
			// Ancora rifiutata: il segno resta.
			if _, err := p.c.Controlla(bg); err == nil {
				t.Fatal("indice letto con il server giù")
			}
			p.righe(t, caso.ver, 0)
			p.segnoVuoto(t, segno)
			p.accettaAudit(t)
			c := p.c
			if caso.conRiprendi {
				c = p.riavviato()
				if err := c.Riprendi(bg); err != nil {
					t.Fatal(err)
				}
			} else if _, err := c.Controlla(bg); err == nil {
				t.Fatal("indice letto con il server giù")
			}
			nonPronta(t, c)
			p.righe(t, caso.ver, 1)
			p.vociSono(t, NomeScaricamento)
			if a, b := subito.riga(t), p.riga(t); a != b {
				t.Fatalf("riga ritentata %q, al primo colpo %q", b, a)
			}
			if canale := `"channel":"` + caso.canale + `"`; !strings.Contains(p.riga(t), canale) {
				t.Fatalf("riga %q senza %s", p.riga(t), canale)
			}
		})
	}
}

// Due segni insieme e il database che rifiuta solo il primo: il secondo si annuncia e si toglie lo stesso.
func TestRitiroDueSegni(t *testing.T) {
	p := nuovaProvaRitiro(t, "stabile")
	for _, ver := range []string{"1.4.0", "1.5.0"} {
		if err := os.MkdirAll(p.percorso(".ritirata-"+ver+"/bin"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p.esegui(t, `CREATE TRIGGER prova_rifiuta BEFORE INSERT ON eventi_audit WHEN NEW.id_risorsa = '1.4.0'
		BEGIN SELECT RAISE(ABORT, 'rifiutato per prova'); END`)
	if err := p.c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	p.righe(t, "1.5.0", 1)
	p.segnoVuoto(t, ".ritirata-1.4.0")
	if _, err := os.Lstat(p.percorso(".ritirata-1.5.0")); !os.IsNotExist(err) {
		t.Fatalf("il segno annunciato c'è ancora: %v", err)
	}
	p.accettaAudit(t)
	if err := p.c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	if n := righeAudit(t, p.d, AzioneAuditRitiro, "1.4.0"); n != 1 {
		t.Fatalf("%d righe della 1.4.0, attesa 1", n)
	}
	if _, err := os.Lstat(p.percorso(".ritirata-1.4.0")); !os.IsNotExist(err) {
		t.Fatalf("il segno annunciato c'è ancora: %v", err)
	}
}

// L'annuncio non si ferma se il contesto del controllo si chiude (lo stop di serve).
func TestRitiroConIlContestoChiuso(t *testing.T) {
	p := nuovaProvaRitiro(t, "stabile")
	p.scaricaPronta(t, "stabile", "1.4.0")
	if err := os.Rename(p.percorso("1.4.0"), p.percorso(segno140)); err != nil {
		t.Fatal(err)
	}
	ctx, chiudi := context.WithCancel(bg)
	chiudi()
	if _, err := p.riavviato().Controlla(ctx); err == nil {
		t.Fatal("indice letto con il contesto chiuso")
	}
	p.righe(t, "1.4.0", 1)
	p.vociSono(t, NomeScaricamento)
}

// Il controllo annullato proprio durante un annuncio (lo stop di serve): la funzione dell'annuncio riceve un contesto che
// resta buono, e la riga dell'audit si scrive.
func TestAnnunciConIlControlloAnnullato(t *testing.T) {
	// annulla dà un annuncio che annulla il controllo appena parte, guarda il suo contesto e poi chiama quello vero.
	annulla := func(t *testing.T, chiudi context.CancelFunc, volte *int, vero func(context.Context, Pronto) error) func(context.Context, Pronto) error {
		return func(ctx context.Context, x Pronto) error {
			*volte++
			if err := ctx.Err(); err != nil {
				t.Errorf("contesto dell'annuncio già annullato: %v", err)
			}
			chiudi()
			if err := ctx.Err(); err != nil {
				t.Errorf("contesto dell'annuncio annullato con il controllo: %v", err)
			}
			return vero(ctx, x)
		}
	}
	t.Run("versione pronta", func(t *testing.T) {
		p := nuovaProva(t, "stabile")
		p.s.pubblica(t, p.k, "stabile", "1.4.0")
		d, o := databaseDiProva(t)
		ctx, chiudi := context.WithCancel(bg)
		defer chiudi()
		volte := 0
		p.c.Annuncia = annulla(t, chiudi, &volte, AnnunciaNellAudit(d, audit.Nuovo(d, o)))
		if es, err := p.c.Controlla(ctx); err != nil || es.Pronta != "1.4.0" {
			t.Fatalf("%+v %v", es, err)
		}
		if n := righeAudit(t, d, AzioneAudit, "1.4.0"); volte != 1 || n != 1 {
			t.Fatalf("%d annunci e %d righe, attesi 1 e 1", volte, n)
		}
	})
	t.Run("ritiro", func(t *testing.T) {
		p := nuovaProvaRitiro(t, "stabile")
		p.scaricaPronta(t, "stabile", "1.4.0")
		p.s.pubblica(t, p.k, "stabile", "1.2.0")
		ctx, chiudi := context.WithCancel(bg)
		defer chiudi()
		volte := 0
		p.c.AnnunciaRitiro = annulla(t, chiudi, &volte, p.vera)
		if es, err := p.c.Controlla(ctx); err != nil || es.Pronta != "" {
			t.Fatalf("%+v %v", es, err)
		}
		if volte != 1 {
			t.Fatalf("%d annunci, atteso 1", volte)
		}
		p.righe(t, "1.4.0", 1)
		p.vociSono(t, NomeScaricamento)
	})
}

// spiaRegistro chiama guarda a ogni riga del registro, nel punto del programma che la scrive.
type spiaRegistro struct {
	slog.Handler
	guarda func(messaggio string)
}

func (s spiaRegistro) Handle(ctx context.Context, r slog.Record) error {
	s.guarda(r.Message)
	return s.Handler.Handle(ctx, r)
}

// L'ordine del ritiro: prima il nome .ritirata-<versione> sul disco, poi la versione esce dalla memoria. Il solo punto da
// cui si vede è l'avviso della cartella non sincronizzata, che si scrive dopo la rinomina e prima di tornare al
// controllo: lì il segno c'è già e Pronto dà ancora la versione. Il guasto è quello di TestRitiroSenzaFsync.
func TestRitiroPrimaIlDiscoPoiLaMemoria(t *testing.T) {
	saltaDaRoot(t)
	p := nuovaProvaRitiro(t, "stabile")
	p.scaricaPronta(t, "stabile", "1.4.0")
	p.s.pubblica(t, p.k, "stabile", "1.2.0")
	massimo := p.c.Massimo
	p.c.Massimo = func() (string, error) { // chiamata dopo il lucchetto e prima del ritiro
		permessi(t, p.c.Cartella, 0o300)
		return massimo()
	}
	var visti []string
	p.c.Registro = slog.New(spiaRegistro{Handler: p.c.Registro.Handler(), guarda: func(messaggio string) {
		_, pronta := p.c.Pronto()
		switch {
		case strings.Contains(messaggio, "non sincronizzata dopo il ritiro"):
			visti = append(visti, "rinominata")
			if _, err := os.Lstat(p.percorso(segno140)); err != nil {
				t.Errorf("il segno non è sul disco: %v", err)
			}
			if _, err := os.Lstat(p.percorso("1.4.0")); !os.IsNotExist(err) {
				t.Errorf("la cartella ha ancora il nome della versione: %v", err)
			}
			if !pronta {
				t.Error("la versione è uscita dalla memoria prima della fine della rinomina")
			}
		case strings.Contains(messaggio, "non è più nell'indice (ritirata)"):
			visti = append(visti, "uscita")
			if pronta {
				t.Error("la versione ritirata è ancora in memoria")
			}
		}
	}})
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
		t.Fatalf("%+v %v", es, err)
	}
	if g := strings.Join(visti, ","); g != "rinominata,uscita" {
		t.Fatalf("righe viste %q", g)
	}
	nonPronta(t, p.c)
}

// Rinomina non riuscita: la versione non è più pronta comunque, un avviso, l'annuncio diretto e la cancellazione.
func TestRitiroRinominaNonRiuscita(t *testing.T) {
	saltaDaRoot(t)
	const avviso = "non ha preso il nome di ritirata"
	t.Run("segno vecchio che non si toglie", func(t *testing.T) {
		p := nuovaProvaRitiro(t, "stabile")
		p.scaricaPronta(t, "stabile", "1.4.0")
		p.s.pubblica(t, p.k, "stabile", "1.2.0")
		chiusa := filepath.Join(p.percorso(segno140), "chiusa")
		if err := os.MkdirAll(filepath.Join(chiusa, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
		permessi(t, chiusa, 0o500)
		if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
			t.Fatalf("%+v %v", es, err)
		}
		nonPronta(t, p.c)
		if !strings.Contains(p.log.String(), avviso) {
			t.Fatalf("nessun avviso: %s", p.log.String())
		}
		p.righe(t, "1.4.0", 1)
		p.vociSono(t, segno140, NomeScaricamento) // la cartella della versione è tolta, il segno vecchio no
		// Quando si può togliere, sparisce senza una seconda riga.
		if err := os.Chmod(chiusa, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := p.riavviato().Riprendi(bg); err != nil {
			t.Fatal(err)
		}
		p.righe(t, "1.4.0", 1)
		p.vociSono(t, NomeScaricamento)
	})
	t.Run("cartella dei download non scrivibile", func(t *testing.T) {
		p := nuovaProvaRitiro(t, "stabile")
		p.scaricaPronta(t, "stabile", "1.4.0")
		p.s.pubblica(t, p.k, "stabile", "1.2.0")
		permessi(t, p.c.Cartella, 0o500)
		if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
			t.Fatalf("%+v %v", es, err)
		}
		nonPronta(t, p.c)
		if s := p.log.String(); !strings.Contains(s, avviso) || !strings.Contains(s, "pulizia non riuscita") {
			t.Fatalf("avvisi: %s", s)
		}
		p.righe(t, "1.4.0", 1)
	})
}

// Rinomina riuscita ma cartella madre che non si sincronizza (qui non si apre: tolta la lettura a controllo iniziato):
// un avviso e il ritiro va avanti; il segno si finisce al controllo dopo.
func TestRitiroSenzaFsync(t *testing.T) {
	saltaDaRoot(t)
	p := nuovaProvaRitiro(t, "stabile")
	p.scaricaPronta(t, "stabile", "1.4.0")
	p.s.pubblica(t, p.k, "stabile", "1.2.0")
	massimo := p.c.Massimo
	p.c.Massimo = func() (string, error) { // chiamata dopo il lucchetto e prima del ritiro
		permessi(t, p.c.Cartella, 0o300)
		return massimo()
	}
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
		t.Fatalf("%+v %v", es, err)
	}
	nonPronta(t, p.c)
	if !strings.Contains(p.log.String(), "non sincronizzata") {
		t.Fatalf("nessun avviso: %s", p.log.String())
	}
	p.c.Massimo = massimo
	if err := os.Chmod(p.c.Cartella, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p.percorso("1.4.0")); !os.IsNotExist(err) {
		t.Fatalf("la cartella della versione c'è ancora: %v", err)
	}
	if _, err := p.c.Controlla(bg); err != nil {
		t.Fatal(err)
	}
	p.righe(t, "1.4.0", 1)
	p.vociSono(t, NomeScaricamento)
}

// Senza annuncio (AnnunciaRitiro nil) il ritiro finisce lo stesso, subito o da un segno rimasto.
func TestRitiroSenzaAnnuncio(t *testing.T) {
	p := nuovaProva(t, "stabile")
	p.scaricaPronta(t, "stabile", "1.4.0")
	p.s.pubblica(t, p.k, "stabile", "1.2.0")
	if es, err := p.c.Controlla(bg); err != nil || es.Pronta != "" {
		t.Fatalf("%+v %v", es, err)
	}
	p.vociSono(t, NomeScaricamento)
	if err := os.Mkdir(p.percorso(segno140), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.riavviato().Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	p.vociSono(t, NomeScaricamento)
}

// Un nome che non è un segno vero si toglie senza annuncio, e un collegamento senza toccare quello a cui punta.
func TestRitiroSegniNonValidi(t *testing.T) {
	altrove := t.TempDir()
	dentro := filepath.Join(altrove, "file")
	if err := os.WriteFile(dentro, []byte("intatto"), 0o600); err != nil {
		t.Fatal(err)
	}
	cartella := func(f string) error {
		if err := os.Mkdir(f, 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(f, "x"), nil, 0o600)
	}
	for _, caso := range []struct {
		nome, voce string
		crea       func(f string) error
	}{
		{"non è una versione", ".ritirata-pippo", cartella},
		{"senza versione", ".ritirata-", cartella},
		{"versione con la v davanti", ".ritirata-v1.4.0", cartella},
		{"file", segno140, func(f string) error { return os.WriteFile(f, nil, 0o600) }},
		{"collegamento a una cartella esterna", segno140, func(f string) error { return os.Symlink(altrove, f) }},
		{"collegamento dentro un nome non valido", ".ritirata-pippo", func(f string) error {
			if err := os.Mkdir(f, 0o700); err != nil {
				return err
			}
			return os.Symlink(altrove, filepath.Join(f, "fuori"))
		}},
	} {
		t.Run(caso.nome, func(t *testing.T) {
			p := nuovaProvaRitiro(t, "stabile")
			if err := os.Mkdir(p.c.Cartella, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := caso.crea(p.percorso(caso.voce)); err != nil {
				t.Fatal(err)
			}
			if err := p.c.Riprendi(bg); err != nil {
				t.Fatal(err)
			}
			p.vociSono(t)
			p.righe(t, "1.4.0", 0)
			if b, err := os.ReadFile(dentro); err != nil || string(b) != "intatto" {
				t.Fatalf("toccato quello a cui punta: %q %v", b, err)
			}
		})
	}
	// Anche dentro un segno valido un collegamento si toglie senza seguirlo.
	p := nuovaProvaRitiro(t, "stabile")
	if err := os.MkdirAll(p.percorso(segno140), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(altrove, filepath.Join(p.percorso(segno140), "fuori")); err != nil {
		t.Fatal(err)
	}
	if err := p.c.Riprendi(bg); err != nil {
		t.Fatal(err)
	}
	p.vociSono(t)
	p.righe(t, "1.4.0", 1)
	if b, err := os.ReadFile(dentro); err != nil || string(b) != "intatto" {
		t.Fatalf("toccato quello a cui punta: %q %v", b, err)
	}
}

// Ritirata la 1.4.0, la 1.3.0 dell'indice si scarica e diventa pronta (anche se l'annuncio non riesce: il segno le resta
// accanto). La 1.4.0 torna pronta solo se l'indice la indica di nuovo, e si può ritirare una seconda volta.
func TestRitiroERipubblicazione(t *testing.T) {
	p := nuovaProvaRitiro(t, "stabile")
	controlla := func(pronta string) {
		t.Helper()
		if es, err := p.c.Controlla(bg); err != nil || es.Pronta != pronta {
			t.Fatalf("%+v %v", es, err)
		}
		if x, ok := p.c.Pronto(); !ok || x.Versione != pronta {
			t.Fatalf("pronta %+v %v", x, ok)
		}
	}
	p.scaricaPronta(t, "stabile", "1.4.0")
	p.rifiutaAudit(t)
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	controlla("1.3.0")
	p.vociSono(t, segno140, "1.3.0", NomeScaricamento)
	p.segnoVuoto(t, segno140)
	controlla("1.3.0")
	// Ripubblicata con il segno ancora lì, poi ritirata di nuovo: il segno vecchio lascia il posto al nuovo.
	p.s.pubblica(t, p.k, "stabile", "1.4.0")
	controlla("1.4.0")
	p.vociSono(t, segno140, "1.4.0", NomeScaricamento)
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	controlla("1.3.0")
	p.vociSono(t, segno140, "1.3.0", NomeScaricamento)
	if s := p.log.String(); strings.Contains(s, "non ha preso il nome di ritirata") {
		t.Fatalf("il segno vecchio ha fermato la rinomina: %s", s)
	}
	p.righe(t, "1.4.0", 0)
	p.accettaAudit(t)
	controlla("1.3.0")
	p.vociSono(t, "1.3.0", NomeScaricamento)
	p.righe(t, "1.4.0", 1)
	// Un altro giro intero con l'audit che scrive: una riga per versione, come prima.
	p.s.pubblica(t, p.k, "stabile", "1.4.0")
	controlla("1.4.0")
	p.vociSono(t, "1.4.0", NomeScaricamento)
	p.s.pubblica(t, p.k, "stabile", "1.3.0")
	controlla("1.3.0")
	p.vociSono(t, "1.3.0", NomeScaricamento)
	p.righe(t, "1.4.0", 1)
}
