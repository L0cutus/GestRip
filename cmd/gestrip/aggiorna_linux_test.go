package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"aead.dev/minisign"

	"github.com/L0cutus/gestrip/internal/aggiorna"
	"github.com/L0cutus/gestrip/internal/backup"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
	"github.com/L0cutus/gestrip/internal/giornale"
	"github.com/L0cutus/gestrip/internal/importer"
	"github.com/L0cutus/gestrip/internal/pacchetto"
	"github.com/L0cutus/gestrip/internal/scambio"
)

// gestrip aggiorna (slice 211c, D-220). Voce OPS-22, in parte: niente segno «inventario:» (la voce chiude con la
// prova vera della 217).

const idAggiorna = "0123456789abcdef0123456789abcdef"

// oraChiusa è martedì 15/12/2026 alle 22:00 di Roma: negozio chiuso, si aggiorna.
var oraChiusa = time.Date(2026, 12, 15, 21, 0, 0, 0, time.UTC)

// provaAggiorna è un giro di aggiorna con cartelle temporanee, il pacchetto finto (1.4.0 → 1.5.0, chiave finta) e
// un aiutante finto che lavora alla prima attesa.
type provaAggiorna struct {
	a                                                *ambienteAggiorna
	db, dati, radice, fileStato, cartella, pacchetto string
	config                                           string
	orologio                                         *clock.Finto
	eventi                                           []string
	erroreBackup                                     error
	dopoBackup                                       func()
	aiutante                                         func(t *testing.T, p *provaAggiorna)
	aiutanteFatto                                    bool
	t                                                *testing.T
	// ctx è il contesto del giro (nil: Background); trascorso è il tempo del cronometro finto (orologio monotono).
	ctx       context.Context
	trascorso time.Duration
}

func nuovaProvaAggiorna(t *testing.T) *provaAggiorna {
	t.Helper()
	p := &provaAggiorna{t: t, db: databaseVuoto(t), radice: t.TempDir(), orologio: clock.NuovoFinto(oraChiusa)}
	p.dati = filepath.Dir(p.db)
	// Come l'installazione: la cartella dei dati dell'utente del servizio, non scrivibile da gruppo e altri (212).
	if err := os.Chmod(p.dati, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(p.radice, aggiorna.CartellaReleases, "1.4.0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := aggiorna.Scambia(p.radice, "1.4.0"); err != nil {
		t.Fatal(err)
	}
	p.fileStato = filepath.Join(t.TempDir(), "stato.json")
	p.cartella = filepath.Join(p.dati, "scambio")
	if err := os.Mkdir(p.cartella, 0o700); err != nil {
		t.Fatal(err)
	}
	p.config = filepath.Join(t.TempDir(), "apparecchio.conf")
	if err := os.WriteFile(p.config, []byte("backup_chiavetta = /mnt/chiavetta-inventata\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var pub minisign.PublicKey
	p.pacchetto, pub = pacchettoFinto(t, "1.5.0", "stabile")
	p.a = &ambienteAggiorna{db: p.db, config: p.config, radice: p.radice, fileStato: p.fileStato, cartellaRichiesta: p.cartella,
		fileRegistro: filepath.Join(filepath.Dir(p.fileStato), scambio.NomeRegistro),
		programma:    "1.4.0", uid: os.Geteuid, orologio: p.orologio,
		verifica: func(c, corrente string) (pacchetto.Risultato, error) {
			return pacchetto.Verifica(c, []minisign.PublicKey{pub}, corrente)
		},
		backup: func(_ context.Context, l *backup.Lucchetto, d *db.DB, chiavetta string, _ io.Writer) error {
			if !l.Preso() || d == nil {
				t.Error("backup senza lucchetto o senza database")
			}
			p.eventi = append(p.eventi, "backup "+chiavetta)
			if p.dopoBackup != nil {
				p.dopoBackup()
			}
			return p.erroreBackup
		},
		nuovoId:       func() (string, error) { return idAggiorna, nil },
		ignoraSegnali: func() { p.eventi = append(p.eventi, "ignora") },
		attesa:        time.Hour, intervallo: time.Second,
		// L'attesa avanza solo il cronometro (monotono), mai l'orologio: la scadenza non deve dipendere dall'ora del
		// sistema. Un tetto di 500 attese evita un test appeso se la scadenza non arriva.
		aspetta: func(context.Context, time.Duration) bool {
			p.eventi = append(p.eventi, "aspetta")
			p.trascorso += time.Minute
			if p.aiutante != nil && !p.aiutanteFatto {
				p.aiutanteFatto = true
				p.aiutante(t, p)
			}
			return len(p.eventi) < 500
		},
		cronometro: func() func() time.Duration {
			inizio := p.trascorso
			return func() time.Duration { return p.trascorso - inizio }
		},
		controllaChiavetta: func(string, string) error { return nil },
		gidDi:              func(uint32) (uint32, error) { return 4242, nil },
		correnteDopoLoScambio: func(radice string) (string, error) {
			p.eventi = append(p.eventi, "corrente")
			c, err := aggiorna.Corrente(radice)
			return c.String(), err
		},
		togliRichiesta: func(f string) error {
			p.eventi = append(p.eventi, "togli con il giornale "+giornale.Leggi(p.dati).Stato.String())
			return os.Remove(f)
		},
		sincronizzaRichiesta: func(c string) error {
			p.eventi = append(p.eventi, "fsync di "+c)
			return sincronizzaCartella(c)
		},
	}
	return p
}

func (p *provaAggiorna) esegui() (string, error) {
	var out bytes.Buffer
	ctx := p.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	err := p.a.esegui(ctx, p.pacchetto, &out)
	return out.String(), err
}

// leggiRichiesta è la lettura dell'aiutante finto: la richiesta c'è, è un file 0600 ed è valida; poi la toglie.
func (p *provaAggiorna) leggiRichiesta(t *testing.T) scambio.Richiesta {
	t.Helper()
	f := filepath.Join(p.cartella, scambio.NomeRichiesta)
	fi, err := os.Lstat(f)
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		t.Fatalf("richiesta: %v %v", fi, err)
	}
	if _, err := os.Lstat(filepath.Join(p.dati, giornale.NomeLucchettoServe)); err != nil {
		t.Errorf("richiesta senza il lucchetto di serve, l'aiutante la rifiuterebbe: %v", err)
	}
	b, err := os.ReadFile(f)
	if err != nil {
		t.Fatal(err)
	}
	r, err := scambio.DecodificaRichiesta(b)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	return r
}

// scambia mette la versione v in releases e ci punta current, come l'aiutante.
func (p *provaAggiorna) scambia(t *testing.T, v string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(p.radice, aggiorna.CartellaReleases, v), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := aggiorna.Scambia(p.radice, v); err != nil {
		t.Fatal(err)
	}
}

func registraEsito(t *testing.T, file, esito, id, messaggio string) {
	t.Helper()
	if err := aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: esito, Id: id, Da: "1.4.0", A: "1.5.0",
		Quando: oraChiusa, Messaggio: messaggio}); err != nil {
		t.Fatal(err)
	}
}

// Il giro buono: richiesta giusta (id, versione, sorgente assoluta, 0600), durante l'attesa la nuova versione parte
// (eccezione della D-207) e la vecchia no, poi «riuscita» con l'id nel giornale e il lucchetto libero. Ordine: backup,
// segnali ignorati, attesa.
func TestAggiornaRiuscito(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		r := p.leggiRichiesta(t)
		if r.Id != idAggiorna || r.Versione != "1.5.0" || r.Sorgente != p.pacchetto {
			t.Errorf("richiesta %+v", r)
		}
		if err := controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato); err != nil {
			t.Errorf("la nuova non parte durante l'attesa: %v", err)
		}
		if !giornale.AggiornamentoInCorso(p.dati) {
			t.Error("lucchetto dell'aggiornamento libero durante l'attesa")
		}
		if err := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato); err == nil {
			t.Error("la vecchia parte durante l'attesa")
		}
		p.scambia(t, "1.5.0")
		registraEsito(t, p.fileStato, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
	}
	out, err := p.esegui()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !strings.Contains(out, "Aggiornamento riuscito") || !strings.Contains(out, "Ctrl-C") {
		t.Errorf("uscita:\n%s", out)
	}
	if want := []string{"backup /mnt/chiavetta-inventata", "ignora", "aspetta"}; !slices.Equal(p.eventi, want) {
		t.Errorf("eventi %v, attesi %v", p.eventi, want)
	}
	let := giornale.Leggi(p.dati)
	if let.Stato != giornale.Riuscita || let.Reg.Id != idAggiorna || let.Reg.Passo != 2 || let.Reg.Da != "1.4.0" ||
		let.Reg.A != "1.5.0" || !slices.Equal(let.Reg.Passi, passiAggiornamento) {
		t.Errorf("giornale %+v %+v", let, let.Reg)
	}
	l, err := giornale.Prendi(p.dati)
	if err != nil {
		t.Fatalf("lucchetto non rilasciato: %v", err)
	}
	_ = l.Rilascia()
	if giornale.AggiornamentoInCorso(p.dati) {
		t.Error("lucchetto dell'aggiornamento non rilasciato")
	}
}

// Dall'esito al giornale (D-220 C): «fallito» con current sulla vecchia → con ritorno pulito (uscita 1, la vecchia
// riparte); con current sulla nuova, anche «interrotto», o current illeggibile → senza ritorno (uscita 3) e serve,
// anche nella versione nuova, non parte.
func TestAggiornaEsitoFallito(t *testing.T) {
	casi := []struct {
		nome     string
		aiutante func(t *testing.T, p *provaAggiorna)
		codice   int
		stato    giornale.Stato
	}{
		{"prima dello scambio", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiesta(t)
			registraEsito(t, p.fileStato, aggiorna.EsitoFallito, idAggiorna, "pacchetto rifiutato")
		}, 1, giornale.FallitaConRitorno},
		{"dopo lo scambio", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiesta(t)
			p.scambia(t, "1.5.0")
			registraEsito(t, p.fileStato, aggiorna.EsitoFallito, idAggiorna, "la versione nuova non risponde")
		}, 3, giornale.FallitaSenzaRitorno},
		{"interrotto dopo lo scambio", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiesta(t)
			p.scambia(t, "1.5.0")
			registraEsito(t, p.fileStato, aggiorna.EsitoFallito, idAggiorna, "interrotto da un segnale: avviata la versione di current (1.5.0)")
		}, 3, giornale.FallitaSenzaRitorno},
		{"current illeggibile", func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiesta(t)
			if err := os.Remove(filepath.Join(p.radice, aggiorna.NomeCorrente)); err != nil {
				t.Fatal(err)
			}
			registraEsito(t, p.fileStato, aggiorna.EsitoFallito, idAggiorna, "x")
		}, 3, giornale.FallitaSenzaRitorno},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			p.aiutante = c.aiutante
			_, err := p.esegui()
			if err == nil || codiceAggiorna(err) != c.codice {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			let := giornale.Leggi(p.dati)
			if let.Stato != c.stato || !strings.Contains(let.Reg.Errore, "fallito") {
				t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
			}
			// Ordine (D-220 C): dopo l'esito solo la lettura di current, poi il giornale; nessun'altra azione.
			if n := len(p.eventi); n < 2 || p.eventi[n-1] != "corrente" || p.eventi[n-2] != "aspetta" {
				t.Errorf("eventi %v", p.eventi)
			}
			errVecchia := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato)
			errNuova := controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato)
			if c.stato == giornale.FallitaConRitorno {
				if errVecchia != nil || !strings.Contains(err.Error(), "systemctl restart") {
					t.Errorf("la vecchia non riparte: %v (%v)", errVecchia, err)
				}
				return
			}
			if errVecchia == nil || errNuova == nil || !strings.Contains(errNuova.Error(), "non è riuscita") {
				t.Errorf("serve parte dopo «fallita senza ritorno»: vecchia %v, nuova %v", errVecchia, errNuova)
			}
			if err := avviaServe(t, opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: "1.5.0",
				fileStatoScambio: p.fileStato}); err == nil {
				t.Error("serve (versione nuova) è partito dopo «fallita senza ritorno»")
			}
		})
	}
}

// Senza esito con il suo id entro il tempo massimo (nessun esito, o un «fallito» di un'altra richiesta): «fallita senza
// ritorno», uscita 3, la richiesta rimasta si toglie e serve non parte.
func TestAggiornaAttesaScaduta(t *testing.T) {
	for _, nome := range []string{"nessun esito", "esito di un'altra richiesta"} {
		t.Run(nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				if nome != "nessun esito" {
					registraEsito(t, p.fileStato, aggiorna.EsitoFallito, strings.Repeat("f", 32), "vecchio")
				}
			}
			_, err := p.esegui()
			if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), "nessun esito") {
				t.Fatalf("errore %v", err)
			}
			if n := strings.Count(strings.Join(p.eventi, ","), "aspetta,"); n != 60 {
				t.Errorf("%d attese, attese 60 (un'ora a passi di un minuto)", n)
			}
			if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaSenzaRitorno {
				t.Errorf("giornale %v", let.Stato)
			}
			// «fallita senza ritorno» è scritta prima di togliere la richiesta; per ultimo l'fsync (D-250).
			controllaFineAttesa(t, p)
			if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("richiesta rimasta: %v", err)
			}
			if err := controllaGiornaleCon(p.db, io.Discard, "1.5.0", p.fileStato); err == nil {
				t.Error("serve parte dopo l'attesa scaduta")
			}
		})
	}
}

// I rifiuti prima del giornale: niente giornale, niente richiesta, niente backup, lucchetti liberi.
func TestAggiornaRifiutiPrimaDelGiornale(t *testing.T) {
	casi := []struct {
		nome    string
		prepara func(t *testing.T, p *provaAggiorna) func()
		dice    string
	}{
		{"root", func(t *testing.T, p *provaAggiorna) func() { p.a.uid = func() int { return 0 }; return nil }, "root"},
		{"proprietario diverso della cartella dello scambio", func(t *testing.T, p *provaAggiorna) func() {
			p.a.uid = func() int { return os.Geteuid() + 1 }
			return nil
		}, "utente del servizio"},
		{"cartella dello scambio collegamento", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Remove(p.cartella); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(t.TempDir(), p.cartella); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "cartella vera"},
		{"cartella dello scambio assente", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Remove(p.cartella); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "non c'è"},
		{"pacchetto non più nuovo del programma", func(t *testing.T, p *provaAggiorna) func() {
			p.a.programma = "1.5.0"
			p.scambia(t, "1.5.0")
			return nil
		}, "già questa versione"},
		{"cartella dello scambio scrivibile dal gruppo", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Chmod(p.cartella, 0o770); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "non scrivibile da gruppo e altri"},
		// La cartella dei dati (212): l'aiutante vuole anche lei dell'utente del servizio e non scrivibile da gruppo e
		// altri, se no il ritorno non si potrebbe fare; il rifiuto arriva prima del backup.
		{"cartella dei dati scrivibile dal gruppo", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Chmod(p.dati, 0o770); err != nil {
				t.Fatal(err)
			}
			return func() { _ = os.Chmod(p.dati, 0o700) }
		}, "cartella dei dati"},
		{"cartella dei dati collegamento", func(t *testing.T, p *provaAggiorna) func() {
			altra := filepath.Join(t.TempDir(), "dati")
			if err := os.Symlink(p.dati, altra); err != nil {
				t.Fatal(err)
			}
			p.a.db = filepath.Join(altra, filepath.Base(p.db))
			return nil
		}, "cartella dei dati"},
		// Una cartella dei dati di un altro utente (qui /usr, di root e non scrivibile da altri: i test non possono
		// fare chown); se i test girano da root il caso non ha senso.
		{"cartella dei dati di un altro utente", func(t *testing.T, p *provaAggiorna) func() {
			if os.Geteuid() == 0 {
				t.Skip("da root /usr è di chi lancia")
			}
			p.a.db = "/usr/gestrip.db"
			return nil
		}, "cartella dei dati"},
		{"utente del servizio con il gruppo root", func(t *testing.T, p *provaAggiorna) func() {
			p.a.gidDi = func(uint32) (uint32, error) { return 0, nil }
			return nil
		}, "gruppo root"},
		{"current diversa dal programma lanciato", func(t *testing.T, p *provaAggiorna) func() {
			p.scambia(t, "1.3.0")
			return nil
		}, "/current"},
		{"current illeggibile", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.Remove(filepath.Join(p.radice, aggiorna.NomeCorrente)); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "non riesco a leggere la versione corrente"},
		{"chiavetta configurata ma non montata", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(p.config, []byte("backup_chiavetta = "+t.TempDir()+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			p.a.controllaChiavetta = backup.ControllaChiavetta
			return nil
		}, "punto di montaggio"},
		{"massimo già installato", func(t *testing.T, p *provaAggiorna) func() {
			if err := aggiorna.AggiornaMassimo(p.fileStato, "1.5.0"); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "più alta già installata"},
		// Il canale della macchina (slice 213): senza la riga vale stabile, e una beta non passa.
		{"macchina stabile e pacchetto beta", func(t *testing.T, p *provaAggiorna) func() {
			var pub minisign.PublicKey
			p.pacchetto, pub = pacchettoFinto(t, "1.5.0-beta.1", "beta")
			p.a.verifica = func(c, corrente string) (pacchetto.Risultato, error) {
				return pacchetto.Verifica(c, []minisign.PublicKey{pub}, corrente)
			}
			return nil
		}, "la macchina è sul canale stabile"},
		{"canale della macchina sconosciuto", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(p.config, []byte("backup_chiavetta = /mnt/chiavetta-inventata\naggiornamenti_canale = nightly\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "aggiornamenti_canale"},
		{"chiavi del programma vuote", func(t *testing.T, p *provaAggiorna) func() {
			p.a.verifica = pacchetto.VerificaConChiaviDelProgramma
			return nil
		}, "nessuna chiave di firma"},
		{"file di configurazione che manca", func(t *testing.T, p *provaAggiorna) func() {
			must(t, os.Remove(p.config))
			return nil
		}, "niente aggiornamento: il file con le impostazioni di questo computer non è al suo posto"},
		{"chiavetta non configurata", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(p.config, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "chiavetta dei backup non è configurata"},
		{"negozio aperto", func(t *testing.T, p *provaAggiorna) func() {
			p.orologio.Imposta(time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC))
			return nil
		}, "martedì 06:30–21:00"},
		{"richiesta già presente", func(t *testing.T, p *provaAggiorna) func() {
			if err := os.WriteFile(filepath.Join(p.cartella, scambio.NomeRichiesta), []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil
		}, "già una richiesta"},
		{"lucchetto del giornale occupato", func(t *testing.T, p *provaAggiorna) func() {
			l, err := giornale.Prendi(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, "un'altra operazione"},
		{"lucchetto dei backup occupato", func(t *testing.T, p *provaAggiorna) func() {
			l, err := backup.PrendiLucchetto(p.dati)
			if err != nil {
				t.Fatal(err)
			}
			return func() { _ = l.Rilascia() }
		}, "un altro backup"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			if libera := c.prepara(t, p); libera != nil {
				defer libera()
			}
			_, err := p.esegui()
			if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(messaggioAggiorna(err), c.dice) {
				t.Fatalf("errore %v (%q), codice %d", err, c.dice, codiceAggiorna(err))
			}
			if _, err := os.Lstat(filepath.Join(p.dati, giornale.NomeGiornale)); !errors.Is(err, os.ErrNotExist) {
				t.Error("giornale scritto")
			}
			if len(p.eventi) != 0 {
				t.Errorf("eventi %v", p.eventi)
			}
			if c.nome != "richiesta già presente" {
				if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
					t.Error("richiesta scritta")
				}
			}
		})
	}
}

// Backup fallito (finto, e quello vero su una chiavetta che non è montata): «fallita con ritorno pulito», nessuna
// richiesta, segnali non toccati, lucchetti liberi; serve vecchio riparte.
func TestAggiornaBackupFallito(t *testing.T) {
	{
		t.Run("finto", func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			p.erroreBackup = errors.New("chiavetta piena inventata")
			dice := "chiavetta piena inventata"
			_, err := p.esegui()
			if codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), dice) {
				t.Fatalf("errore %v", err)
			}
			if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Passo != 1 {
				t.Errorf("giornale %v %+v", let.Stato, let.Reg)
			}
			if slices.Contains(p.eventi, "ignora") || slices.Contains(p.eventi, "aspetta") {
				t.Errorf("eventi %v", p.eventi)
			}
			if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
				t.Error("richiesta scritta")
			}
			for _, prendi := range []func() error{
				func() error { l, err := giornale.Prendi(p.dati); _ = l.Rilascia(); return err },
				func() error { l, err := backup.PrendiLucchetto(p.dati); _ = l.Rilascia(); return err },
			} {
				if err := prendi(); err != nil {
					t.Errorf("lucchetto non rilasciato: %v", err)
				}
			}
			if err := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato); err != nil {
				t.Errorf("la vecchia non riparte: %v", err)
			}
		})
	}
}

// Ricontrollo dell'orario dopo il backup (D-220 J): il negozio ha aperto mentre il backup girava → nessuna richiesta,
// nessun segnale ignorato, «fallita con ritorno pulito», il backup è stato fatto.
func TestAggiornaFinestraChiusaDopoIlBackup(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.dopoBackup = func() { p.orologio.Imposta(time.Date(2026, 12, 16, 6, 0, 0, 0, time.UTC)) } // mercoledì 07:00
	_, err := p.esegui()
	const rimandato = "rimandato: negozio aperto, nulla cambiato"
	if codiceAggiorna(err) != 1 || !strings.HasPrefix(err.Error(), rimandato) || !strings.Contains(err.Error(), "il backup fatto resta") ||
		!strings.Contains(err.Error(), "mercoledì") {
		t.Fatalf("errore %v", err)
	}
	if want := []string{"backup /mnt/chiavetta-inventata"}; !slices.Equal(p.eventi, want) {
		t.Errorf("eventi %v", p.eventi)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Passo != 1 ||
		!strings.HasPrefix(let.Reg.Errore, rimandato) {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Error("richiesta scritta")
	}
}

// La regola dell'orario (D-215, D-220 H): giorni di apertura letti da jobs.giorni_apertura, fascia 06:30–21:00; senza
// giorni letti (riga assente o illeggibile) tutti i giorni sono aperti; ora legale.
func TestRegolaDellOrario(t *testing.T) {
	p := databaseVuoto(t)
	d, err := db.Apri(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = d.Chiudi() }()
	roma := func(a int, m time.Month, g, h, min int) time.Time {
		return time.Date(a, m, g, h, min, 0, 0, clock.Roma)
	}
	casi := []struct {
		giorni string // "-": nessuna riga
		quando time.Time
		fuori  bool
	}{
		{"-", roma(2026, 12, 14, 10, 0), false}, // lunedì: senza riga tutti aperti
		{"-", roma(2026, 12, 14, 22, 0), true},
		{"lunedì", roma(2026, 12, 14, 10, 0), false}, // illeggibile: tutti aperti
		{"", roma(2026, 12, 14, 10, 0), false},
		{"2,3,4,5,6", roma(2026, 12, 14, 10, 0), true}, // lunedì chiuso: a qualsiasi ora
		{"2,3,4,5,6", roma(2026, 12, 13, 15, 0), true}, // domenica chiusa
		{"2,3,4,5,6", roma(2026, 12, 15, 6, 29), true},
		{"2,3,4,5,6", roma(2026, 12, 15, 6, 30), false},
		{"2,3,4,5,6", roma(2026, 12, 15, 20, 59), false},
		{"2,3,4,5,6", roma(2026, 12, 15, 21, 0), true},
		{"2,3,4,5,6", roma(2026, 12, 19, 23, 30), true}, // sabato sera
		{"2,3,4,5,6", roma(2026, 12, 20, 3, 0), true},   // domenica notte
		// Ora legale: domenica 29/03/2026 e 25/10/2026, tutti i giorni aperti.
		{"1,2,3,4,5,6,7", time.Date(2026, 3, 29, 4, 29, 0, 0, time.UTC), true},   // 06:29 CEST
		{"1,2,3,4,5,6,7", time.Date(2026, 3, 29, 4, 30, 0, 0, time.UTC), false},  // 06:30 CEST
		{"1,2,3,4,5,6,7", time.Date(2026, 3, 29, 19, 0, 0, 0, time.UTC), true},   // 21:00 CEST
		{"1,2,3,4,5,6,7", time.Date(2026, 10, 25, 5, 29, 0, 0, time.UTC), true},  // 06:29 CET
		{"1,2,3,4,5,6,7", time.Date(2026, 10, 25, 5, 30, 0, 0, time.UTC), false}, // 06:30 CET
		{"1,2,3,4,5,6,7", time.Date(2026, 10, 25, 1, 30, 0, 0, time.UTC), true},  // 02:30 CET, la seconda volta
	}
	for _, c := range casi {
		if _, err := d.Scrittura.Exec(`DELETE FROM impostazioni WHERE chiave = 'jobs.giorni_apertura'`); err != nil {
			t.Fatal(err)
		}
		if c.giorni != "-" {
			if _, err := d.Scrittura.Exec(`INSERT INTO impostazioni (chiave, valore, aggiornata_il) VALUES ('jobs.giorni_apertura', ?,
				'2026-11-01T08:00:00.000000Z')`, c.giorni); err != nil {
				t.Fatal(err)
			}
		}
		r, err := regolaDellOrario(context.Background(), d)
		if err != nil {
			t.Fatal(err)
		}
		if fuori, motivo := aggiorna.FuoriOrario(c.quando, r); fuori != c.fuori {
			t.Errorf("giorni %q, %s: fuori %v (%s)", c.giorni, c.quando.In(clock.Roma), fuori, motivo)
		}
	}
}

// L'eccezione della D-207 per serve (D-220 punto 8): una riga per combinazione.
func TestEccezioneDellAggiornamento(t *testing.T) {
	const altroId = "ffffffffffffffffffffffffffffffff"
	casi := []struct {
		nome       string
		operazione string
		id         string
		passo      int
		programma  string
		stato      func(t *testing.T, file string)
		rilascia   bool // giornale «interrotta» (blackout)
		// altroComando: il lucchetto del giornale lo tiene un altro comando (restore, import…) dopo un aggiorna ucciso,
		// e nessuno tiene quello dell'aggiornamento.
		altroComando bool
		// fine: l'operazione è già chiusa con questo esito (per esempio dopo l'attesa scaduta).
		fine giornale.Esito
		vale bool
	}{
		{nome: "stato assente", vale: true},
		{nome: "stato illeggibile", stato: func(t *testing.T, f string) {
			if err := os.WriteFile(f, []byte(`{"formato":1`), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{nome: "stato senza permessi", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRiuscito, altroId, "vecchio")
			if err := os.Chmod(f, 0); err != nil {
				t.Fatal(err)
			}
		}},
		{nome: "fallito con lo stesso id", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoFallito, idAggiorna, "non risponde")
		}},
		{nome: "fallito con un altro id", vale: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoFallito, altroId, "vecchio")
		}},
		{nome: "riuscito con lo stesso id", vale: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
		}},
		{nome: "passo del backup", passo: 1},
		{nome: "altra operazione", operazione: "ritorno indietro"},
		{nome: "versione di arrivo diversa", programma: "1.6.0"},
		{nome: "senza id", id: "-"},
		{nome: "interrotta (blackout)", rilascia: true},
		{nome: "fallita senza ritorno con i lucchetti presi", fine: giornale.EsitoFallitaSenzaRitorno},
		{nome: "lucchetto del giornale tenuto da un altro comando", altroComando: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
		}},
		// La nuova con gli esiti della 212 per il suo id: mai (il database è quello di prima o non è mai stata avviata).
		{nome: "nuova, ritornato con lo stesso id", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
		}},
		{nome: "nuova, fallito-prima con lo stesso id", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoFallitoPrima, idAggiorna, "fermata")
		}},
		// La vecchia (D-220 stretta, D-222): solo con «ritornato» o «fallito-prima» per QUELL'id.
		// «ritorno-in-corso» (D-222, aggiunta): la vecchia sì (database già quello di prima), la nuova no.
		{nome: "vecchia, ritorno-in-corso con lo stesso id", programma: "1.4.0", vale: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornoInCorso, idAggiorna, "ritorno")
		}},
		{nome: "nuova, ritorno-in-corso con lo stesso id", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornoInCorso, idAggiorna, "ritorno")
		}},
		{nome: "vecchia, ritorno-in-corso con un altro id", programma: "1.4.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornoInCorso, altroId, "ritorno")
		}},
		{nome: "vecchia, ritornato con lo stesso id", programma: "1.4.0", vale: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
		}},
		{nome: "vecchia, fallito-prima con lo stesso id", programma: "1.4.0", vale: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoFallitoPrima, idAggiorna, "fermata")
		}},
		{nome: "vecchia, stato assente", programma: "1.4.0"},
		{nome: "vecchia, stato illeggibile", programma: "1.4.0", stato: func(t *testing.T, f string) {
			if err := os.WriteFile(f, []byte(`{"formato":1`), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
		{nome: "vecchia, stato senza permessi", programma: "1.4.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
			if err := os.Chmod(f, 0); err != nil {
				t.Fatal(err)
			}
		}},
		{nome: "vecchia, fallito con lo stesso id", programma: "1.4.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoFallito, idAggiorna, "non risponde")
		}},
		{nome: "vecchia, riuscito con lo stesso id", programma: "1.4.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRiuscito, idAggiorna, "riuscito")
		}},
		{nome: "vecchia, ritornato con un altro id", programma: "1.4.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, altroId, "vecchio")
		}},
		{nome: "vecchia, fallito-prima con un altro id", programma: "1.4.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoFallitoPrima, altroId, "vecchio")
		}},
		{nome: "vecchia, ritornato ma passo del backup", programma: "1.4.0", passo: 1, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
		}},
		{nome: "vecchia, ritornato ma interrotta (blackout)", programma: "1.4.0", rilascia: true, stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
		}},
		{nome: "vecchia, ritornato ma senza id nel giornale", programma: "1.4.0", id: "-", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
		}},
		{nome: "vecchia, ritornato ma altra operazione", programma: "1.4.0", operazione: "ritorno indietro",
			stato: func(t *testing.T, f string) { registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno") }},
		{nome: "vecchia, ritornato ma lucchetto tenuto da un altro comando", programma: "1.4.0", altroComando: true,
			stato: func(t *testing.T, f string) { registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno") }},
		{nome: "terza versione, ritornato con lo stesso id", programma: "1.3.0", stato: func(t *testing.T, f string) {
			registraEsito(t, f, aggiorna.EsitoRitornato, idAggiorna, "ritorno")
		}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			if strings.HasSuffix(c.nome, "stato senza permessi") && os.Geteuid() == 0 {
				t.Skip("da root i permessi non contano")
			}
			dati := t.TempDir()
			fileStato := filepath.Join(t.TempDir(), "stato.json")
			if c.stato != nil {
				c.stato(t, fileStato)
			}
			op, id, passo, programma := operazioneAggiornamento, idAggiorna, 2, "1.5.0"
			if c.operazione != "" {
				op = c.operazione
			}
			if c.id == "-" {
				id = ""
			}
			if c.passo != 0 {
				passo = c.passo
			}
			if c.programma != "" {
				programma = c.programma
			}
			l, err := giornale.Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), op, "1.4.0", "1.5.0", id, passiAggiornamento)
			if err != nil {
				t.Fatal(err)
			}
			if err := o.Passo(passo); err != nil {
				t.Fatal(err)
			}
			if c.fine != "" {
				if err := o.Fine(c.fine, "nessun esito dall'aiutante"); err != nil {
					t.Fatal(err)
				}
			}
			if !c.altroComando {
				la, err := giornale.PrendiAggiornamento(dati)
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = la.Rilascia() }()
				if c.rilascia {
					_ = la.Rilascia()
				}
			}
			if c.rilascia {
				_ = l.Rilascia()
			}
			var avvisi bytes.Buffer
			err = controllaGiornaleCon(filepath.Join(dati, "gestrip.db"), &avvisi, programma, fileStato)
			if (err == nil) != c.vale {
				t.Fatalf("vale %v, errore %v", c.vale, err)
			}
			chi := "parto, sono la versione nuova"
			if programma == "1.4.0" {
				chi = "parto, sono la versione di prima"
			}
			if c.vale && !strings.Contains(avvisi.String(), chi) {
				t.Errorf("avvisi %q", avvisi.String())
			}
			if vale, _ := eccezioneDellAggiornamento(giornale.Leggi(dati), programma, fileStato); vale != c.vale {
				t.Errorf("eccezioneDellAggiornamento: %v", vale)
			}
		})
	}
}

// serve vero con l'eccezione: parte con il giornale «in corso» al passo «avvio e controllo»; con «fallito» per quell'id
// nel file di stato non parte.
func TestServeEccezioneDellAggiornamento(t *testing.T) {
	// La vecchia, dopo il ritorno (212): parte con «ritornato» per quell'id, non con «fallito».
	for _, esito := range []string{aggiorna.EsitoRitornato, aggiorna.EsitoRitornoInCorso, aggiorna.EsitoFallitoPrima,
		aggiorna.EsitoFallito} {
		t.Run("vecchia "+esito, func(t *testing.T) {
			dati := t.TempDir()
			fileStato := filepath.Join(t.TempDir(), "stato.json")
			registraEsito(t, fileStato, esito, idAggiorna, "prova")
			l, err := giornale.Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneAggiornamento, "1.4.0", "1.5.0", idAggiorna, passiAggiornamento)
			if err != nil {
				t.Fatal(err)
			}
			if err := o.Passo(2); err != nil {
				t.Fatal(err)
			}
			la, err := giornale.PrendiAggiornamento(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = la.Rilascia() }()
			var avvisi bytes.Buffer
			err = avviaServe(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), SenzaVolumeCifrato: true, avvisi: &avvisi,
				versione: "1.4.0", fileStatoScambio: fileStato})
			if (err != nil) != (esito == aggiorna.EsitoFallito) {
				t.Fatalf("errore %v\n%s", err, avvisi.String())
			}
		})
	}
	for _, fallito := range []bool{false, true} {
		t.Run(map[bool]string{false: "parte", true: "fallito"}[fallito], func(t *testing.T) {
			dati := t.TempDir()
			fileStato := filepath.Join(t.TempDir(), "stato.json")
			if fallito {
				registraEsito(t, fileStato, aggiorna.EsitoFallito, idAggiorna, "non risponde")
			}
			l, err := giornale.Prendi(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = l.Rilascia() }()
			o, err := giornale.IniziaConId(l, clock.NuovoFinto(oraChiusa), operazioneAggiornamento, "1.4.0", "1.5.0", idAggiorna, passiAggiornamento)
			if err != nil {
				t.Fatal(err)
			}
			if err := o.Passo(2); err != nil {
				t.Fatal(err)
			}
			la, err := giornale.PrendiAggiornamento(dati)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = la.Rilascia() }()
			var avvisi bytes.Buffer
			err = avviaServe(t, opzioniServe{DB: filepath.Join(dati, "gestrip.db"), SenzaVolumeCifrato: true, avvisi: &avvisi,
				versione: "1.5.0", fileStatoScambio: fileStato})
			if (err != nil) != fallito {
				t.Fatalf("errore %v\n%s", err, avvisi.String())
			}
		})
	}
}

// root rifiutato da restore, conferma-ripristino, import e giornale risolvi (D-220 G), prima di toccare qualcosa.
func TestRootRifiutato(t *testing.T) {
	vecchio := uidEffettivo
	uidEffettivo = func() int { return 0 }
	t.Cleanup(func() { uidEffettivo = vecchio })
	dir := t.TempDir()
	ctx := context.Background()
	_, errImport := importa(ctx, opzioniImport{}, io.Discard)
	for nome, err := range map[string]error{
		"restore": ripristina(ctx, opzioniRipristino{Archivio: filepath.Join(dir, "a"), Cartella: filepath.Join(dir, "nuova")},
			io.Discard, strings.NewReader(""), io.Discard),
		"conferma-ripristino": confermaRipristino(ctx, opzioniConfermaRipristino{DB: filepath.Join(dir, "gestrip.db")}, io.Discard, nil),
		"import":              errImport,
		"giornale risolvi": comandoGiornale(opzioniGiornale{Azione: "risolvi", DB: filepath.Join(dir, "gestrip.db"),
			Conferma: parolaRisolto}, io.Discard, clock.NuovoFinto(oraChiusa)),
	} {
		if !errors.Is(err, errRoot) {
			t.Errorf("%s: %v", nome, err)
		}
	}
	if v := vociDi(t, dir); v != "" {
		t.Errorf("creato: %s", v)
	}
	p := nuovaProvaAggiorna(t)
	p.a.uid = uidEffettivo
	if _, err := p.esegui(); !errors.Is(err, errRoot) {
		t.Errorf("aggiorna: %v", err)
	}
}

// Il lucchetto del giornale su restore, conferma-ripristino e import (D-220 punto 9): occupato → rifiuto chiaro, nessun
// giornale scritto; libero → si prende e si lascia.
func TestLucchettoOperazioniOccupato(t *testing.T) {
	ctx := context.Background()
	p := databaseVuoto(t)
	dati := filepath.Dir(p)
	vecchio := datiDellaMacchina
	datiDellaMacchina = dati
	t.Cleanup(func() { datiDellaMacchina = vecchio })
	nuova := filepath.Join(t.TempDir(), "nuova")
	comandi := map[string]func() error{
		"restore": func() error {
			return ripristina(ctx, opzioniRipristino{Archivio: filepath.Join(dati, "manca.tar.age"), Cartella: nuova},
				io.Discard, strings.NewReader(""), io.Discard)
		},
		"conferma-ripristino": func() error {
			return confermaRipristino(ctx, opzioniConfermaRipristino{DB: p}, io.Discard, strings.NewReader(""))
		},
		"import": func() error {
			_, err := importa(ctx, opzioniImport{Opzioni: importer.Opzioni{Destinazione: filepath.Join(dati, "nuovo.db")}, SenzaVolumeCifrato: true}, io.Discard)
			return err
		},
	}
	l, err := giornale.Prendi(dati)
	if err != nil {
		t.Fatal(err)
	}
	for nome, f := range comandi {
		if err := f(); !errors.Is(err, giornale.ErrOccupato) || !strings.Contains(err.Error(), "non ho fatto niente") {
			t.Errorf("%s con il lucchetto occupato: %v", nome, err)
		}
	}
	if _, err := os.Stat(nuova); !errors.Is(err, os.ErrNotExist) {
		t.Error("restore ha creato la cartella")
	}
	_ = l.Rilascia()
	for nome, f := range comandi {
		if err := f(); errors.Is(err, giornale.ErrOccupato) {
			t.Errorf("%s con il lucchetto libero: %v", nome, err)
		}
		l, err := giornale.Prendi(dati)
		if err != nil {
			t.Fatalf("%s non ha lasciato il lucchetto: %v", nome, err)
		}
		_ = l.Rilascia()
	}
	if _, err := os.Lstat(filepath.Join(dati, giornale.NomeGiornale)); !errors.Is(err, os.ErrNotExist) {
		t.Error("giornale scritto")
	}
	// Una cartella dei dati che non c'è: niente lucchetto e niente rifiuto per il lucchetto.
	if l, err := prendiLucchettoOperazioni(filepath.Join(t.TempDir(), "manca")); l != nil || err != nil {
		t.Errorf("cartella assente: %v %v", l, err)
	}
}

// SIGHUP e SIGINT dopo ignoraSegnali non fermano l'attesa (D-220 E); SIGTERM sì. Processo figlio vero, con il contesto
// e l'aggancio di produzione.
func TestSegnaliIgnoratiNellAttesa(t *testing.T) {
	casi := []struct {
		segnali []syscall.Signal
		riga    string
	}{
		{[]syscall.Signal{syscall.SIGHUP, syscall.SIGINT}, "attesa finita"},
		{[]syscall.Signal{syscall.SIGTERM}, "attesa interrotta"},
	}
	for _, c := range casi {
		cmd, righe := figlio(t, []string{"GESTRIP_TEST_AGGIORNA_SEGNALI=1"})
		var visto strings.Builder
		pronto := false
		for !pronto {
			select {
			case r, ok := <-righe:
				if !ok {
					t.Fatalf("il figlio è uscito prima:\n%s", visto.String())
				}
				visto.WriteString(r + "\n")
				pronto = r == rigaSegnaliIgnorati
			case <-time.After(20 * time.Second):
				t.Fatal("il figlio non parte")
			}
		}
		for _, s := range c.segnali {
			if err := cmd.Process.Signal(s); err != nil {
				t.Fatal(err)
			}
		}
		_ = aspettaFine(cmd, righe, &visto, 30*time.Second)
		if !strings.Contains(visto.String(), c.riga) {
			t.Errorf("segnali %v: atteso %q, visto:\n%s", c.segnali, c.riga, visto.String())
		}
	}
}

// rigaSegnaliIgnorati è la riga del figlio di TestSegnaliIgnoratiNellAttesa dopo ignoraSegnali.
const rigaSegnaliIgnorati = "gestrip-test: segnali ignorati"

// figlioSegnaliAggiorna è il figlio di TestSegnaliIgnoratiNellAttesa: il contesto di main, l'aggancio vero, poi
// un'attesa di 3 s.
func figlioSegnaliAggiorna() int {
	ctx, stop := contestoDiAggiorna()
	defer stop()
	ambienteVeroAggiorna("x").ignoraSegnali()
	_, _ = io.WriteString(os.Stderr, rigaSegnaliIgnorati+"\n")
	if !clock.Aspetta(ctx, 3*time.Second) {
		_, _ = io.WriteString(os.Stderr, "attesa interrotta\n")
		return 4
	}
	_, _ = io.WriteString(os.Stderr, "attesa finita\n")
	return 0
}

// La richiesta non si scrive (cartella dello scambio senza permesso di scrittura): «fallita con ritorno pulito» al
// passo dell'avvio, uscita 1, nessuna attesa.
func TestAggiornaRichiestaNonScritta(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("da root i permessi non contano")
	}
	p := nuovaProvaAggiorna(t)
	if err := os.Chmod(p.cartella, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(p.cartella, 0o700) })
	_, err := p.esegui()
	if codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "richiesta di scambio non scritta") {
		t.Fatalf("errore %v", err)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Passo != 2 {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if slices.Contains(p.eventi, "aspetta") {
		t.Errorf("eventi %v", p.eventi)
	}
}

// Uso: una cartella sola, non un'opzione (main esce con 2).
func TestCartellaDaAggiornare(t *testing.T) {
	for _, args := range [][]string{nil, {}, {""}, {" "}, {"-db"}, {"a", "b"}} {
		if _, err := cartellaDaAggiornare(args); !errors.Is(err, errUsoAggiorna) {
			t.Errorf("%q: %v", args, err)
		}
	}
	if c, err := cartellaDaAggiornare([]string{"./-pacchetto"}); err != nil || c != "./-pacchetto" {
		t.Errorf("%q %v", c, err)
	}
}

// Annullato (SIGTERM) dopo che SIGINT e SIGHUP sono ignorati ma prima della richiesta: nessuna richiesta, «fallita con
// ritorno pulito» al passo dell'avvio, nessuna attesa (secondo giro, punto 6).
func TestAggiornaAnnullatoPrimaDellaRichiesta(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	p.ctx = ctx
	p.a.ignoraSegnali = func() { p.eventi = append(p.eventi, "ignora"); annulla() }
	_, err := p.esegui()
	if codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "interrotto prima della richiesta") {
		t.Fatalf("errore %v", err)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Passo != 2 {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Error("richiesta scritta")
	}
	if slices.Contains(p.eventi, "aspetta") {
		t.Errorf("eventi %v", p.eventi)
	}
}

// Attesa scaduta con il file di stato illeggibile: l'ultimo errore della lettura è nel messaggio (punto 8).
func TestAggiornaAttesaScadutaStatoIlleggibile(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		if err := os.WriteFile(p.fileStato, []byte(`{"formato":1`), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := p.esegui()
	if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), "illeggibile") {
		t.Fatalf("errore %v", err)
	}
}

// La scadenza dell'attesa usa il cronometro (monotono): un orologio di sistema fermo, o portato indietro, non la
// allunga, e uno portato avanti non la accorcia (punto 5).
func TestAggiornaScadenzaMonotona(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.aiutante = func(t *testing.T, p *provaAggiorna) { p.orologio.Sposta(48 * time.Hour) }
	_, err := p.esegui()
	if codiceAggiorna(err) != uscitaFermo || !strings.Contains(err.Error(), "nessun esito") {
		t.Fatalf("errore %v", err)
	}
	if n := strings.Count(strings.Join(p.eventi, ","), "aspetta,"); n != 60 {
		t.Errorf("%d attese con l'orologio portato avanti di due giorni, attese 60", n)
	}
}

// Nessun test tocca la cartella dei dati vera: datiDellaMacchina è una cartella temporanea (TestMain, punto 9).
func TestDatiDellaMacchinaNeiTest(t *testing.T) {
	if datiDellaMacchina == filepath.Dir(dbDiDefault) || !strings.HasPrefix(datiDellaMacchina, os.TempDir()) {
		t.Errorf("datiDellaMacchina = %s", datiDellaMacchina)
	}
}

// Annullato (SIGINT, SIGHUP o SIGTERM) durante il backup: «fallita con ritorno pulito» al passo 1, senza arrivare
// al passo «avvio e controllo», senza segnali ignorati e senza richiesta.
func TestAggiornaAnnullatoDuranteIlBackup(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	ctx, annulla := context.WithCancel(context.Background())
	defer annulla()
	p.ctx = ctx
	p.dopoBackup = annulla
	_, err := p.esegui()
	if codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), "interrotto prima della richiesta") {
		t.Fatalf("errore %v", err)
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno || let.Reg.Passo != 1 {
		t.Errorf("giornale %v %+v", let.Stato, let.Reg)
	}
	if want := []string{"backup /mnt/chiavetta-inventata"}; !slices.Equal(p.eventi, want) {
		t.Errorf("eventi %v", p.eventi)
	}
	if _, err := os.Lstat(filepath.Join(p.cartella, scambio.NomeRichiesta)); !errors.Is(err, os.ErrNotExist) {
		t.Error("richiesta scritta")
	}
}

// «fallito» e current che non si legge, anche se la lettura restituisce la versione di prima: «fallita senza
// ritorno», uscita 3 (non si indovina).
func TestAggiornaFallitoCorrenteNonLetta(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	p.a.correnteDopoLoScambio = func(string) (string, error) { return p.a.programma, errors.New("EIO inventato") }
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiesta(t)
		registraEsito(t, p.fileStato, aggiorna.EsitoFallito, idAggiorna, "x")
	}
	_, err := p.esegui()
	if codiceAggiorna(err) != uscitaFermo {
		t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaSenzaRitorno {
		t.Errorf("giornale %v", let.Stato)
	}
}

// gestrip aggiorna con gli esiti della 212: «ritornato» e «fallito-prima» con current sulla versione di prima →
// «fallita con ritorno pulito», uscita 1, e la vecchia riparte; «ritornato» dice dove sono i dati della nuova e che i
// login sono annullati. Con current sulla nuova (incoerente) resta «fallita senza ritorno», uscita 3.
func TestAggiornaEsitiDelRitorno(t *testing.T) {
	const dopo = "/var/lib/gestrip/gestrip.db.dopo-" + idAggiorna + "-20261219T023000Z"
	casi := []struct {
		nome, esito, messaggio string
		torna                  bool
		codice                 int
		stato                  giornale.Stato
		attesi                 []string
	}{
		{"ritornato", aggiorna.EsitoRitornato, "la versione nuova non risponde: ritorno alla versione 1.4.0 con il database di " +
			"prima (tutti i login annullati); i dati della versione nuova sono in " + dopo, true, 1, giornale.FallitaConRitorno,
			[]string{dopo, "login", "tornato da solo alla versione 1.4.0"}},
		{"fallito-prima", aggiorna.EsitoFallitoPrima, "fermata del servizio non riuscita, niente scambio, riavviata la vecchia",
			true, 1, giornale.FallitaConRitorno, []string{"rimasto alla versione 1.4.0", "fermata"}},
		{"ritornato con current sulla nuova", aggiorna.EsitoRitornato, "incoerente", false, 3, giornale.FallitaSenzaRitorno,
			[]string{"fallita senza ritorno"}},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			p.aiutante = func(t *testing.T, p *provaAggiorna) {
				p.leggiRichiesta(t)
				p.scambia(t, "1.5.0")
				if c.torna {
					p.scambia(t, "1.4.0")
				}
				dati := ""
				if c.esito == aggiorna.EsitoRitornato {
					dati = dopo
				}
				registraConDati(t, p.fileStato, c.esito, c.messaggio, dati)
			}
			_, err := p.esegui()
			if err == nil || codiceAggiorna(err) != c.codice {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			for _, a := range c.attesi {
				if !strings.Contains(err.Error(), a) {
					t.Errorf("il messaggio non contiene %q: %v", a, err)
				}
			}
			let := giornale.Leggi(p.dati)
			if let.Stato != c.stato || !strings.Contains(let.Reg.Errore, c.esito) {
				t.Fatalf("giornale %v %+v", let.Stato, let.Reg)
			}
			errVecchia := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato)
			if (errVecchia == nil) != c.torna {
				t.Errorf("vecchia: %v", errVecchia)
			}
		})
	}
}

// registraConDati registra un esito con i dati della nuova messi da parte.
func registraConDati(t *testing.T, file, esito, messaggio, dati string) {
	t.Helper()
	if err := aggiorna.RegistraScambio(file, aggiorna.Scambio{Esito: esito, Id: idAggiorna, Da: "1.4.0", A: "1.5.0",
		Quando: oraChiusa, Messaggio: messaggio, DatiNuovi: dati}); err != nil {
		t.Fatal(err)
	}
}

const datiNuoviDiProva = "/var/lib/gestrip/gestrip.db.dopo-" + idAggiorna + "-20261219T023000Z"

// «ritorno-in-corso» non chiude l'attesa: aggiorna aspetta «ritornato» (o «fallito»). E «fallito» dopo un ritorno vero
// (la vecchia caduta subito dopo): con current sulla vecchia «fallita con ritorno pulito», e il messaggio dice comunque
// dove sono i dati nuovi (campo dati_nuovi, non il testo) e che va rifatto il login.
func TestAggiornaRitornoInCorsoPoiEsito(t *testing.T) {
	for _, finale := range []string{aggiorna.EsitoRitornato, aggiorna.EsitoFallito} {
		t.Run(finale, func(t *testing.T) {
			p := nuovaProvaAggiorna(t)
			giro := 0
			p.a.aspetta = func(context.Context, time.Duration) bool {
				p.eventi = append(p.eventi, "aspetta")
				p.trascorso += time.Minute
				giro++
				switch giro {
				case 1:
					p.leggiRichiesta(t)
					p.scambia(t, "1.5.0")
					p.scambia(t, "1.4.0")
					registraConDati(t, p.fileStato, aggiorna.EsitoRitornoInCorso, "in corso", datiNuoviDiProva)
				case 2:
					// Ancora in corso: il giornale non deve essere chiuso.
					if let := giornale.Leggi(p.dati); let.Stato != giornale.InCorso {
						t.Errorf("giornale chiuso su «ritorno-in-corso»: %v", let.Stato)
					}
				case 3:
					// Messaggio senza il percorso: deve venire dal campo.
					registraConDati(t, p.fileStato, finale, "la versione di prima non risponde", datiNuoviDiProva)
					// L'aiutante riaccende il servizio dopo «fallito» (slice 278), con questo comando ancora vivo: serve esce e
					// systemd riprova; il giornale non è ancora chiuso.
					if err := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato); (err == nil) != (finale == aggiorna.EsitoRitornato) {
						t.Errorf("la vecchia prima della chiusura: %v", err)
					}
				}
				return giro < 50
			}
			_, err := p.esegui()
			if err == nil || codiceAggiorna(err) != 1 || !strings.Contains(err.Error(), datiNuoviDiProva) ||
				!strings.Contains(err.Error(), "login") {
				t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
			}
			if giro != 3 {
				t.Fatalf("giri d'attesa %d", giro)
			}
			if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaConRitorno {
				t.Fatalf("giornale %v", let.Stato)
			}
			if err := controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato); err != nil {
				t.Fatalf("la vecchia non riparte: %v", err)
			}
			// Il titolare non deve leggere che GestRip è spento: può essere già ripartito.
			if s := err.Error(); strings.Contains(s, "può averlo già riacceso") != (finale == aggiorna.EsitoFallito) || !strings.Contains(s, "systemctl restart") ||
				strings.Contains(s, "spento") {
				t.Errorf("messaggio: %s", s)
			}
			if err := avviaServe(t, opzioniServe{DB: p.db, SenzaVolumeCifrato: true, avvisi: io.Discard, versione: "1.4.0",
				fileStatoScambio: p.fileStato}); err != nil {
				t.Errorf("la versione di prima riaccesa non riparte davvero: %v", err)
			}
		})
	}
}

// «ritorno-in-corso» rimasto lì (aiutante morto): la vecchia parte (database già quello di prima, lucchetti ancora
// tenuti da aggiorna); allo scadere aggiorna fa come con l'attesa scaduta: «fallita senza ritorno», uscita 3, e dice
// dove sono i dati nuovi.
func TestAggiornaRitornoInCorsoRimasto(t *testing.T) {
	p := nuovaProvaAggiorna(t)
	vecchiaParte := errors.New("non controllata")
	p.aiutante = func(t *testing.T, p *provaAggiorna) {
		p.leggiRichiesta(t)
		p.scambia(t, "1.5.0")
		p.scambia(t, "1.4.0")
		registraConDati(t, p.fileStato, aggiorna.EsitoRitornoInCorso, "in corso", datiNuoviDiProva)
		vecchiaParte = controllaGiornaleCon(p.db, io.Discard, "1.4.0", p.fileStato)
	}
	_, err := p.esegui()
	if vecchiaParte != nil {
		t.Fatalf("la vecchia non parte con «ritorno-in-corso»: %v", vecchiaParte)
	}
	if err == nil || codiceAggiorna(err) != 3 || !strings.Contains(err.Error(), "nessun esito") ||
		!strings.Contains(err.Error(), datiNuoviDiProva) {
		t.Fatalf("errore %v, codice %d", err, codiceAggiorna(err))
	}
	if let := giornale.Leggi(p.dati); let.Stato != giornale.FallitaSenzaRitorno {
		t.Fatalf("giornale %v", let.Stato)
	}
	// La nota sul disco dell'esito di transizione resta nel giornale e nel messaggio (slice 272).
	for _, nota := range []bool{false, true} {
		p := nuovaProvaAggiorna(t)
		p.aiutante = func(t *testing.T, p *provaAggiorna) {
			p.leggiRichiesta(t)
			m := "in corso"
			if nota {
				m += "; ATTENZIONE: " + aggiorna.NotaDisco
			}
			registraConDati(t, p.fileStato, aggiorna.EsitoRitornoInCorso, m, datiNuoviDiProva)
		}
		_, err := p.esegui()
		if r := giornale.Leggi(p.dati).Reg; err == nil || strings.Contains(err.Error(), aggiorna.NotaDisco) != nota ||
			strings.Contains(r.Errore, aggiorna.NotaDisco) != nota {
			t.Errorf("nota %v: %v, giornale %q", nota, err, r.Errore)
		}
	}
}

func TestAggiornaETornaIndietroRifiutoChiavetta(t *testing.T) {
	for _, motivo := range []error{backup.ErrStessoDisco, backup.ErrNonChiavetta, backup.ErrDiscoNonIdentificato} {
		for _, ritorno := range []bool{false, true} {
			controlla := func(string, string) error { return motivo }
			var err error
			if ritorno {
				p := nuovaProvaTorna(t)
				p.a.controllaChiavetta = controlla
				_, err = p.torna("TORNA-INDIETRO", true)
			} else {
				p := nuovaProvaAggiorna(t)
				p.a.controllaChiavetta = controlla
				_, err = p.esegui()
			}
			if !errors.Is(err, motivo) || strings.Contains(err.Error(), "..") || strings.Contains(err.Error(), "\n") ||
				!strings.Contains(err.Error(), "Non ho toccato niente") {
				t.Errorf("ritorno %t, motivo %v: %v", ritorno, motivo, err)
			}
		}
	}
}
