package buste

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/firmeflask"
)

// Una riga repair.public_photo_viewed per foto, indirizzo e finestra (D-122, slice 145), senza mai
// servire una foto senza la sua riga (D-100). Dati inventati.

// lettoreFoto legge la stessa foto per una delle rotte pubbliche: id (o nome) della foto, variante e
// contesto.
type lettoreFoto func(foto Foto, v Variante, c audit.Contesto) (*MediaFoto, error)

// provaRighe prepara una busta con due foto visibili a tutti, il link del cliente, i gettoni
// dell'artigiano e la firma Flask, e dà i lettori di ogni rotta pubblica delle foto di una busta.
func provaRighe(t *testing.T) (*Buste, *clock.Finto, []Foto, map[string]lettoreFoto) {
	t.Helper()
	b, pf := conFoto(t)
	conLink(b)
	s := firmeflask.Nuovo(segretoProva)
	b.ConSegretoFlask(s)
	esegui(t, b.d, `UPDATE buste SET numero = '46/26', numero_import = '0046/26' WHERE id = ?`, pf.busta)
	ff := allega(t, b, pf.busta, pf.due())
	esegui(t, b.d, `UPDATE foto_buste SET visibile_cliente = 1, visibile_artigiano = 1 WHERE busta_id = ?`, pf.busta)
	link, err := b.NuovoLink(ctx, pf.busta, chi)
	if err != nil {
		t.Fatal(err)
	}
	// Il link nuovo chiude quello storico: qui servono tutti e due aperti.
	esegui(t, b.d, `UPDATE buste SET codice_flask_revocato_il = NULL WHERE id = ?`, pf.busta)
	o := b.o.(*clock.Finto)
	g := b.GettoneArtigiano(pf.busta)
	lettori := map[string]lettoreFoto{
		"cliente": func(f Foto, v Variante, c audit.Contesto) (*MediaFoto, error) {
			return b.LeggiFotoCliente(ctx, link.Token, itoa(f.ID), v, c)
		},
		"artigiano": func(f Foto, v Variante, c audit.Contesto) (*MediaFoto, error) {
			return b.LeggiFotoArtigiano(ctx, itoa(pf.busta), g, itoa(f.ID), v, c)
		},
		"artigiano storico": func(f Foto, v Variante, c audit.Contesto) (*MediaFoto, error) {
			return b.LeggiFotoArtigianoStorica(ctx, "0046/26", s.FirmaArtigiano("0046/26", o.Adesso().Unix()), f.NomeFile, v, c)
		},
		"storica": func(f Foto, v Variante, c audit.Contesto) (*MediaFoto, error) {
			scad := o.Adesso().Unix() + 3600
			return b.LeggiFotoStorica(ctx, "0046_26", f.NomeFile, s.FirmaFotoBusta("0046_26", f.NomeFile, scad), strconv.FormatInt(scad, 10), v, c)
		},
	}
	return b, o, ff, lettori
}

func righeFoto(t *testing.T, b *Buste, esito string) int {
	t.Helper()
	return conta(t, b.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.public_photo_viewed' AND esito = ?`, esito)
}

func conIP(ip string) audit.Contesto { return audit.Contesto{Attore: "public", IP: ip} }

// inventario: CLI-04, CLI-20, ART-25, ART-26
// Su ogni rotta pubblica delle foto di una busta: la stessa foto letta dieci volte nella finestra
// scrive una riga sola e si serve tutte le volte; la miniatura è una riga sua; un istante prima della
// fine della finestra niente di nuovo, alla fine della finestra una riga nuova; un altro indirizzo o
// un'altra foto una riga nuova.
func TestRigaFotoUnaPerFinestra(t *testing.T) {
	for nome := range map[string]bool{"cliente": true, "artigiano": true, "artigiano storico": true, "storica": true} {
		t.Run(nome, func(t *testing.T) {
			b, o, ff, lettori := provaRighe(t)
			leggi := lettori[nome]
			servita := func(f Foto, v Variante, c audit.Contesto) {
				t.Helper()
				if m, err := leggi(f, v, c); err != nil || m == nil {
					t.Fatalf("foto %d %s non servita: %v %v", f.ID, v, m, err)
				}
			}
			righe := func(attese int) {
				t.Helper()
				if n := righeFoto(t, b, "ok"); n != attese {
					t.Fatalf("righe ok: %d, attese %d", n, attese)
				}
			}
			for range 10 {
				servita(ff[0], VarianteIntera, conIP("203.0.113.7"))
			}
			righe(1)
			for range 5 {
				servita(ff[0], VarianteMiniatura, conIP("203.0.113.7"))
			}
			righe(2)
			o.Sposta(FinestraRigaFoto - time.Second)
			servita(ff[0], VarianteIntera, conIP("203.0.113.7"))
			righe(2)
			o.Sposta(time.Second)
			servita(ff[0], VarianteIntera, conIP("203.0.113.7"))
			righe(3)
			servita(ff[0], VarianteIntera, conIP("203.0.113.8"))
			righe(4)
			servita(ff[1], VarianteIntera, conIP("203.0.113.7"))
			righe(5)
			servita(ff[1], VarianteIntera, conIP("203.0.113.7"))
			righe(5)
		})
	}
}

// inventario: CLI-04, CLI-20, ART-25, ART-26
// Le letture rifiutate con una credenziale buona (foto che non c'è, nascosta, id non valido, anche in
// miniatura) scrivono una riga denied sola per busta, indirizzo e finestra; non tolgono la riga «ok»
// a una foto vera; dopo la finestra, o da un altro indirizzo, una riga nuova.
func TestRigaFotoNegataUnaPerBusta(t *testing.T) {
	b, o, ff, lettori := provaRighe(t)
	esegui(t, b.d, `UPDATE foto_buste SET visibile_cliente = 0, visibile_artigiano = 0 WHERE id = ?`, ff[1].ID)
	manca := Foto{ID: 999999, NomeFile: "manca.jpg"}
	nomi := []string{"cliente", "artigiano", "artigiano storico", "storica"}
	for i, nome := range nomi {
		leggi := lettori[nome]
		prima := righeFoto(t, b, "denied")
		ip := conIP("198.51.100." + strconv.Itoa(i))
		for _, f := range []Foto{manca, ff[1], manca, ff[1]} {
			for _, v := range []Variante{VarianteIntera, VarianteMiniatura} {
				if m, err := leggi(f, v, ip); err != nil || m != nil {
					t.Fatalf("%s: foto %d servita: %v %v", nome, f.ID, m, err)
				}
			}
		}
		if n := righeFoto(t, b, "denied") - prima; n != 1 {
			t.Errorf("%s: righe denied %d, attesa una", nome, n)
		}
		ok := righeFoto(t, b, "ok")
		if m, err := leggi(ff[0], VarianteIntera, ip); err != nil || m == nil {
			t.Errorf("%s: la foto vera dopo i rifiuti: %v %v", nome, m, err)
		}
		if righeFoto(t, b, "ok") != ok+1 {
			t.Errorf("%s: la foto vera senza la sua riga", nome)
		}
	}
	// Le quattro rotte, quattro indirizzi: quattro righe. Dopo la finestra, una nuova per indirizzo.
	prima := righeFoto(t, b, "denied")
	o.Sposta(FinestraRigaFoto)
	for i, nome := range nomi {
		if _, err := lettori[nome](manca, VarianteIntera, conIP("198.51.100."+strconv.Itoa(i))); err != nil {
			t.Fatal(err)
		}
	}
	if n := righeFoto(t, b, "denied") - prima; n != len(nomi) {
		t.Errorf("dopo la finestra: %d righe denied nuove", n)
	}
}

// inventario: CLI-04, CLI-20, ART-25, ART-26
// D-100 con la finestra: se la riga non si scrive la foto non si serve (errore, niente byte), e il
// tentativo fallito non apre la finestra (la lettura dopo scrive la sua riga prima di servire). Una
// foto con la riga già scritta nella finestra si serve anche senza scrivere.
func TestRigaFotoNonScrittaNienteByte(t *testing.T) {
	for nome := range map[string]bool{"cliente": true, "artigiano": true, "artigiano storico": true, "storica": true} {
		t.Run(nome, func(t *testing.T) {
			b, _, ff, lettori := provaRighe(t)
			leggi := lettori[nome]
			esegui(t, b.d, `CREATE TRIGGER no_foto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.public_photo_viewed'
				BEGIN SELECT RAISE(ABORT, 'no'); END`)
			for _, f := range []Foto{ff[0], ff[0], {ID: 999999, NomeFile: "manca.jpg"}} {
				if m, err := leggi(f, VarianteIntera, chi); err == nil || m != nil {
					t.Fatalf("riga non scritta: %v %v", m, err)
				}
			}
			esegui(t, b.d, `DROP TRIGGER no_foto`)
			if m, err := leggi(ff[0], VarianteIntera, chi); err != nil || m == nil {
				t.Fatalf("dopo il guasto: %v %v", m, err)
			}
			if n := righeFoto(t, b, "ok"); n != 1 {
				t.Fatalf("righe ok: %d", n)
			}
			esegui(t, b.d, `CREATE TRIGGER no_foto BEFORE INSERT ON eventi_audit WHEN NEW.azione = 'repair.public_photo_viewed'
				BEGIN SELECT RAISE(ABORT, 'no'); END`)
			if m, err := leggi(ff[0], VarianteIntera, chi); err != nil || m == nil {
				t.Errorf("con la riga già scritta nella finestra: %v %v", m, err)
			}
			if m, err := leggi(ff[1], VarianteIntera, chi); err == nil || m != nil {
				t.Errorf("un'altra foto senza la sua riga: %v %v", m, err)
			}
		})
	}
}

// inventario: CLI-04
// Insieme (per -race): cinquanta letture della stessa foto dallo stesso indirizzo scrivono una riga
// sola e sono servite tutte; dieci indirizzi insieme, una riga ciascuno.
func TestRigaFotoInsieme(t *testing.T) {
	b, _, ff, lettori := provaRighe(t)
	leggi := lettori["cliente"]
	var wg sync.WaitGroup
	var mu sync.Mutex
	servite := 0
	via := make(chan struct{}) // partono tutte insieme
	for i := range 50 {
		wg.Go(func() {
			<-via
			ip := conIP("203.0.113.7")
			if i%5 == 0 {
				ip = conIP(fmt.Sprintf("192.0.2.%d", i))
			}
			m, err := leggi(ff[0], VarianteIntera, ip)
			mu.Lock()
			defer mu.Unlock()
			if err == nil && m != nil {
				servite++
			}
		})
	}
	close(via)
	wg.Wait()
	if servite != 50 {
		t.Errorf("servite %d di 50", servite)
	}
	if n := righeFoto(t, b, "ok"); n != 11 {
		t.Errorf("righe ok: %d, attese 11 (un indirizzo più dieci)", n)
	}
}

// La pulizia toglie le finestre finite e tiene le altre; una foto riletta dopo la pulizia scrive la
// sua riga.
func TestRigaFotoPulizia(t *testing.T) {
	b, o, ff, lettori := provaRighe(t)
	leggi := lettori["cliente"]
	for i := range 20 {
		if _, err := leggi(ff[0], VarianteIntera, conIP(fmt.Sprintf("192.0.2.%d", i))); err != nil {
			t.Fatal(err)
		}
	}
	if n := b.righeFoto.quante(); n != 20 {
		t.Fatalf("finestre tenute: %d", n)
	}
	o.Sposta(FinestraRigaFoto + 2*time.Minute)
	if _, err := leggi(ff[0], VarianteIntera, conIP("192.0.2.200")); err != nil {
		t.Fatal(err)
	}
	if n := b.righeFoto.quante(); n != 1 {
		t.Errorf("dopo la pulizia: %d finestre", n)
	}
	if _, err := leggi(ff[0], VarianteIntera, conIP("192.0.2.3")); err != nil {
		t.Fatal(err)
	}
	if n := righeFoto(t, b, "ok"); n != 22 {
		t.Errorf("righe ok: %d", n)
	}
}

// inventario: CLI-20, ART-26
// Ritrovamento del coordinatore (esame di sicurezza del 30/11): la firma dei link storici si controlla
// prima di cercare la busta. Con il database chiuso una firma sbagliata (foto, miniatura, foto
// dell'artigiano) è il rifiuto senza errore: non ha toccato il database; una firma giusta lo tocca
// (errore).
func TestFirmaSbagliataNonToccaIlDatabase(t *testing.T) {
	b, o, ff, _ := provaRighe(t)
	s := firmeflask.Nuovo(segretoProva)
	adesso := o.Adesso().Unix()
	scad := strconv.FormatInt(adesso+3600, 10)
	buona := s.FirmaFotoBusta("0046_26", ff[0].NomeFile, adesso+3600)
	if err := b.d.Chiudi(); err != nil {
		t.Fatal(err)
	}
	for _, v := range []Variante{VarianteIntera, VarianteMiniatura} {
		for nome, x := range map[string][3]string{
			"firma di zeri": {"0046_26", ff[0].NomeFile, "00000000000000000000000000000000"},
			"altro file":    {"0046_26", "altro.jpg", buona},
			"altro slug":    {"0047_26", ff[0].NomeFile, buona},
			"vuota":         {"0046_26", ff[0].NomeFile, ""},
		} {
			if m, err := b.LeggiFotoStorica(ctx, x[0], x[1], x[2], scad, v, chi); err != nil || m != nil {
				t.Errorf("storica %s %s: %v %v", nome, v, m, err)
			}
		}
		if m, err := b.LeggiFotoStorica(ctx, "0046_26", ff[0].NomeFile, buona, strconv.FormatInt(adesso-1, 10), v, chi); err != nil || m != nil {
			t.Errorf("storica scaduta %s: %v %v", v, m, err)
		}
		giusto := s.FirmaArtigiano("0046/26", adesso)
		ultima := "0"
		if giusto[len(giusto)-1] == '0' {
			ultima = "1"
		}
		for nome, g := range map[string]string{
			"toccato": giusto[:len(giusto)-1] + ultima,
			"scaduto": s.FirmaArtigiano("0046/26", adesso-1),
			"altro":   s.FirmaArtigiano("0047/26", adesso),
			"vuoto":   "",
		} {
			if m, err := b.LeggiFotoArtigianoStorica(ctx, "0046/26", g, ff[0].NomeFile, v, chi); err != nil || m != nil {
				t.Errorf("artigiano %s %s: %v %v", nome, v, m, err)
			}
		}
	}
	if _, err := b.LeggiFotoStorica(ctx, "0046_26", ff[0].NomeFile, buona, scad, VarianteIntera, chi); err == nil {
		t.Error("la firma giusta non ha toccato il database chiuso: la prova non prova niente")
	}
	if _, err := b.LeggiFotoArtigianoStorica(ctx, "0046/26", s.FirmaArtigiano("0046/26", adesso), ff[0].NomeFile, VarianteIntera, chi); err == nil {
		t.Error("il gettone giusto non ha toccato il database chiuso")
	}
}

// inventario: CLI-04
// Con l'orologio tornato indietro la riga scritta «nel futuro» non copre la lettura: se ne scrive una
// nuova (una riga in più, mai una foto senza la sua).
func TestRigaFotoOrologioIndietro(t *testing.T) {
	b, o, ff, lettori := provaRighe(t)
	leggi := lettori["cliente"]
	if _, err := leggi(ff[0], VarianteIntera, chi); err != nil {
		t.Fatal(err)
	}
	o.Sposta(-time.Hour)
	if m, err := leggi(ff[0], VarianteIntera, chi); err != nil || m == nil {
		t.Fatalf("dopo l'orologio indietro: %v %v", m, err)
	}
	if n := righeFoto(t, b, "ok"); n != 2 {
		t.Errorf("righe ok: %d, attese 2", n)
	}
}

// miniatureAIntermittenza fa la miniatura solo quando pronta è vero (revisione della 145).
type miniatureAIntermittenza struct{ pronta bool }

func (m *miniatureAIntermittenza) Miniatura(context.Context, string) ([]byte, error) {
	if !m.pronta {
		return nil, errors.New("miniatura non pronta")
	}
	return []byte("RIFF-miniatura-finta"), nil
}

// inventario: CLI-04, ART-25
// La chiave della finestra tiene il pubblico e la variante servita, non quella chiesta (revisione della
// 145): la stessa foto vista dallo stesso indirizzo come cliente e poi come artigiano lascia due righe;
// una miniatura chiesta quando non è pronta esce come foto intera (riga «full»), e quando poi esce
// davvero la miniatura scrive la sua riga «thumb».
func TestRigaFotoChiavePubblicoEVariante(t *testing.T) {
	b, _, ff, lettori := provaRighe(t)
	ip := conIP("203.0.113.9")
	for _, nome := range []string{"cliente", "artigiano"} {
		if m, err := lettori[nome](ff[0], VarianteIntera, ip); err != nil || m == nil {
			t.Fatalf("%s: %v %v", nome, m, err)
		}
	}
	if n := righeFoto(t, b, "ok"); n != 2 {
		t.Errorf("cliente e artigiano dallo stesso indirizzo: %d righe, attese 2", n)
	}
	mini := &miniatureAIntermittenza{}
	b.ConMiniature(mini)
	if m, err := lettori["cliente"](ff[1], VarianteMiniatura, ip); err != nil || m == nil || m.Variante != VarianteIntera {
		t.Fatalf("miniatura non pronta: %v %v", m, err)
	}
	mini.pronta = true
	if m, err := lettori["cliente"](ff[1], VarianteMiniatura, ip); err != nil || m == nil || m.Variante != VarianteMiniatura {
		t.Fatalf("miniatura pronta: %v %v", m, err)
	}
	if n := conta(t, b.d, `SELECT count(*) FROM eventi_audit WHERE azione = 'repair.public_photo_viewed' AND esito = 'ok'
		AND json_extract(dati, '$.variant') = 'thumb'`); n != 1 {
		t.Errorf("righe della miniatura servita: %d, attesa 1", n)
	}
}
