package vendite

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Il documento di cortesia di una revisione (slice 157, VEN-19), come SaleDocument.generate/5, authorized/3 e
// photo_data/1 dello standalone a go-baseline. Tutti i dati sono inventati.

const pdfFinto = "%PDF-1.7 documento finto"

// faiFinto registra le revisioni ricevute e dà un PDF finto.
type faiFinto struct {
	viste []RevisioneDocumento
	prima func() // se c'è, gira dentro fai (quello che succede mentre il PDF si fa)
	pdf   string
	err   error
}

func (f *faiFinto) fai(r RevisioneDocumento) ([]byte, error) {
	f.viste = append(f.viste, r)
	if f.prima != nil {
		f.prima()
	}
	if f.err != nil {
		return nil, f.err
	}
	if f.pdf == "" {
		return []byte(pdfFinto), nil
	}
	return []byte(f.pdf), nil
}

func (p provaFoto) documento(vendita, revisione int64, token string, f *faiFinto) (Documento, error) {
	return p.v.DocumentoCortesia(ctx, vendita, revisione, token, chi, f.fai)
}

// righeDocumento sono le righe sale.pdf_generated come «risorsa id esito dati attore ip ua».
func righeDocumento(t *testing.T, p provaFoto) []string {
	t.Helper()
	righe, err := p.d.Lettura.Query(`SELECT risorsa, id_risorsa, esito, dati, attore, coalesce(ip, '-'), coalesce(user_agent, '-')
		FROM eventi_audit WHERE azione = 'sale.pdf_generated' ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = righe.Close() }()
	var v []string
	for righe.Next() {
		var a [7]string
		if err := righe.Scan(&a[0], &a[1], &a[2], &a[3], &a[4], &a[5], &a[6]); err != nil {
			t.Fatal(err)
		}
		v = append(v, strings.Join(a[:], " "))
	}
	return v
}

// nessunTokenNelDatabase: né il token né la sua impronta in esadecimale nell'audit.
func nessunTokenNelDatabase(t *testing.T, p provaFoto, tokens ...string) {
	t.Helper()
	var tutto string
	if err := p.d.Lettura.QueryRow(`SELECT coalesce(group_concat(azione || risorsa || id_risorsa || esito || dati || attore, '|'), '')
		FROM eventi_audit`).Scan(&tutto); err != nil {
		t.Fatal(err)
	}
	for _, tk := range tokens {
		if strings.Contains(tutto, tk) || strings.Contains(strings.ToLower(tutto), hex.EncodeToString(ImprontaToken(tk))) {
			t.Errorf("il token o la sua impronta nell'audit")
		}
	}
}

// inventario: VEN-19, VEN-32
// Le due revisioni di una vendita corretta, ognuna con il suo token: fai riceve i dati della revisione (non quelli della
// vendita), le foto sigillate nell'ordine con i byte dell'archivio, e Sostituita solo sulla revisione 1; il PDF torna com'è
// fatto con il codice della vendita. Una riga sale.pdf_generated per PDF sulla sale_revision con l'id della revisione,
// l'attore e nessun dato; il resto (vendita, revisioni, foto, sigilli, contatori) com'era.
func TestDocumentoCortesia(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, map[string]any{"email_vendite": "vendite@example.test"})
	crea(t, p.v, minimo("item_description", "Bozza inventata")) // la vendita non ha lo stesso id delle sue revisioni
	id, e1, e2 := corretta(t, p)
	prima := soloRevisioni(t, p.d, id)
	var foto []byte
	var chiave string
	if err := p.d.Lettura.QueryRow(`SELECT chiave FROM foto_revisioni_vendite WHERE revisione_vendita_id = ?`, e2.Revisione).Scan(&chiave); err != nil {
		t.Fatal(err)
	}
	foto, err := p.archivio.Leggi(chiave)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		e           Emissione
		descrizione string
		sostituita  bool
	}{{e2, "Anello corretto", false}, {e1, "Anello inventato", true}} {
		f := &faiFinto{}
		d, err := p.documento(id, c.e.Revisione, c.e.Token, f)
		if err != nil {
			t.Fatalf("revisione %d: %v", c.e.Revisione, err)
		}
		if string(d.Byte) != pdfFinto || d.Codice != "V-2026-0001" || len(f.viste) != 1 {
			t.Fatalf("revisione %d: %q %q %d", c.e.Revisione, d.Byte, d.Codice, len(f.viste))
		}
		r := f.viste[0]
		if r.Descrizione != c.descrizione || r.Sostituita != c.sostituita || r.Anno != 2026 || r.Numero != 1 ||
			r.DataVendita != "2026-09-05" || r.Canale != "Vinted" || r.AcquirenteNome != "Acquirente Prova" ||
			r.VenditoreNome != "Negozio Prova" || valoreDi(r.VenditoreEmailVendite) != "vendite@example.test" ||
			valoreDi(r.VenditoreEmail) != "negozio@example.test" || valoreDi(r.VenditoreRagioneSociale) != "Negozio Prova S.r.l." ||
			valoreDi(r.VenditorePartitaIVA) != "00000000000" || r.Condizioni != "Condizioni di garanzia inventate." ||
			r.MesiGaranzia != 24 || r.GaranziaAl != "2028-09-05" || len(r.Foto) != 1 || !bytes.Equal(r.Foto[0], foto) {
			t.Errorf("revisione %d: %+v", c.e.Revisione, r)
		}
	}
	atteso := []string{"sale_revision " + sid(e2.Revisione) + " ok {} " + chi.Attore + " - -",
		"sale_revision " + sid(e1.Revisione) + " ok {} " + chi.Attore + " - -"}
	if got := righeDocumento(t, p); strings.Join(got, "\n") != strings.Join(atteso, "\n") {
		t.Errorf("audit %q, atteso %q", got, atteso)
	}
	if soloRevisioni(t, p.d, id) != prima {
		t.Error("il PDF ha cambiato revisioni, foto, sigilli o contatori")
	}
	nessunTokenNelDatabase(t, p, e1.Token, e2.Token)
}

func valoreDi(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}

// inventario: VEN-19
// Gli errori: ogni rifiuto è ErrDocumentoNonDisponibile prima di fare il PDF (fai non è chiamato) e senza audit: token di
// lunghezza sbagliata, d'altri o di un'altra revisione, revisione d'altri o che non c'è, vendita che non c'è, nel cestino,
// revisione revocata, non sigillata, scaduta (alla scadenza esatta; un microsecondo prima vale). Il token non è mai
// nell'errore.
func TestDocumentoCortesiaRifiuti(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id, e1, e2 := corretta(t, p)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-06", "item_description", "Spilla inventata"))
	e3 := emetti(t, p.v, altra)
	senzaSigillo := crea(t, p.v, minimo("sale_on", "2026-09-07"))
	eseguiSQL(t, p.d, `UPDATE vendite SET stato = 'issued', anno_documento = 2026, numero_documento = 9, emessa_il = ? WHERE id = ?`, istanteProva, senzaSigillo)
	tokenNS := strings.Repeat("N", LunghezzaToken)
	eseguiSQL(t, p.d, `INSERT INTO revisioni_vendite (vendita_id, numero_revisione, anno_documento, numero_documento, data_vendita,
		canale, descrizione, mesi_garanzia, garanzia_dal, garanzia_al, acquirente_nome, venditore_nome, condizioni_garanzia,
		hash_token_pubblico, token_pubblico_scade_il, emessa_il, creato_il) VALUES (?, 1, 2026, 9, '2026-09-07', 'eBay', 'X', 24,
		'2026-09-07', '2028-09-07', 'A', 'N', 'C', ?, '2030-09-07T23:59:59.999999Z', ?, ?)`, senzaSigillo, ImprontaToken(tokenNS),
		istanteProva, istanteProva)
	var revNS int64
	if err := p.d.Lettura.QueryRow(`SELECT id FROM revisioni_vendite WHERE vendita_id = ?`, senzaSigillo).Scan(&revNS); err != nil {
		t.Fatal(err)
	}
	casi := []struct {
		nome             string
		vendita, rev     int64
		token            string
		prepara, rimetti func()
	}{
		{"token vuoto", id, e2.Revisione, "", nil, nil},
		{"token corto", id, e2.Revisione, e2.Token[:42], nil, nil},
		{"token lungo", id, e2.Revisione, e2.Token + "A", nil, nil},
		{"token sbagliato", id, e2.Revisione, strings.Repeat("A", 43), nil, nil},
		{"token dell'altra revisione", id, e2.Revisione, e1.Token, nil, nil},
		{"token di un'altra vendita", id, e2.Revisione, e3.Token, nil, nil},
		{"revisione d'altri col suo token", id, e3.Revisione, e3.Token, nil, nil},
		{"vendita sbagliata", altra, e2.Revisione, e2.Token, nil, nil},
		{"revisione che non c'è", id, 999, e2.Token, nil, nil},
		{"vendita che non c'è", 999, e2.Revisione, e2.Token, nil, nil},
		{"non sigillata", senzaSigillo, revNS, tokenNS, nil, nil},
		{"nel cestino", id, e2.Revisione, e2.Token,
			func() { eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id) },
			func() { eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = NULL WHERE id = ?`, id) }},
		{"scaduta", id, e2.Revisione, e2.Token,
			func() { p.o.Imposta(time.Date(2030, 9, 5, 23, 59, 59, 999999000, time.UTC)) }, nil},
	}
	for _, c := range casi {
		if c.prepara != nil {
			c.prepara()
		}
		f := &faiFinto{}
		_, err := p.documento(c.vendita, c.rev, c.token, f)
		if !errors.Is(err, ErrDocumentoNonDisponibile) || len(f.viste) != 0 {
			t.Errorf("%s: %v, fai chiamato %d volte", c.nome, err, len(f.viste))
		}
		for _, tk := range []string{e1.Token, e2.Token, e3.Token} {
			if err != nil && strings.Contains(err.Error(), tk) {
				t.Errorf("%s: il token nell'errore", c.nome)
			}
		}
		if c.rimetti != nil {
			c.rimetti()
		}
	}
	// Un microsecondo prima della scadenza vale ancora.
	p.o.Imposta(time.Date(2030, 9, 5, 23, 59, 59, 999998000, time.UTC))
	if _, err := p.documento(id, e2.Revisione, e2.Token, &faiFinto{}); err != nil {
		t.Errorf("prima della scadenza: %v", err)
	}
	// La revoca.
	p.o.Imposta(time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC))
	if err := p.v.Revoca(ctx, id, e1.Revisione, ptr("QR sbagliato"), chi); err != nil {
		t.Fatal(err)
	}
	f := &faiFinto{}
	if _, err := p.documento(id, e1.Revisione, e1.Token, f); !errors.Is(err, ErrDocumentoNonDisponibile) || len(f.viste) != 0 {
		t.Errorf("revocata: %v", err)
	}
	if got := righeDocumento(t, p); len(got) != 1 {
		t.Errorf("righe d'audit: %q (attesa solo quella prima della scadenza)", got)
	}
}

func ptr(s string) *string { return &s }

// inventario: VEN-19
// Il ricontrollo dopo il PDF (Repo.transaction di generate/5): se mentre il PDF si fa la revisione viene revocata, la
// vendita chiusa, buttata nel cestino o il link scade, niente PDF e niente audit (ErrDocumentoNonDisponibile).
func TestDocumentoCortesiaRicontrollo(t *testing.T) {
	for _, caso := range []string{"revoca", "chiusura", "cestino", "scadenza"} {
		p := provaConFoto(t)
		profiloProva(t, p.d, nil)
		id2 := crea(t, p.v, minimo("sale_on", "2026-09-05", "item_description", "Collana inventata"))
		e := emetti(t, p.v, id2)
		f := &faiFinto{prima: func() {
			switch caso {
			case "revoca":
				if err := p.v.Revoca(ctx, id2, e.Revisione, ptr("QR sbagliato"), chi); err != nil {
					t.Fatal(err)
				}
			case "chiusura":
				if err := p.v.Chiudi(ctx, id2, StatoReso, ptr("2026-11-20"), ptr("Reso inventato"), chi); err != nil {
					t.Fatal(err)
				}
			case "cestino":
				eseguiSQL(t, p.d, `UPDATE vendite SET cancellata_il = ? WHERE id = ?`, istanteProva, id2)
			case "scadenza":
				p.o.Imposta(time.Date(2030, 9, 6, 0, 0, 0, 0, time.UTC))
			}
		}}
		_, err := p.documento(id2, e.Revisione, e.Token, f)
		if !errors.Is(err, ErrDocumentoNonDisponibile) || len(f.viste) != 1 {
			t.Errorf("%s: %v, fai %d", caso, err, len(f.viste))
		}
		if got := righeDocumento(t, p); len(got) != 0 {
			t.Errorf("%s: audit %q", caso, got)
		}
	}
}

// inventario: VEN-19
// Gli altri errori, senza audit e senza il token nel messaggio: fai che fallisce (il suo errore, com'è), un PDF che non
// comincia con «%PDF-», la foto sigillata che manca nell'archivio o è guasta (ErrFotoDocumento con «foto 1», fai non
// chiamato), le vendite senza archivio con una foto, la riga d'audit che non si scrive.
func TestDocumentoCortesiaErrori(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	id := crea(t, p.v, minimo("sale_on", "2026-09-05"))
	p.allega(t, id, 1)
	e := emetti(t, p.v, id)
	senzaToken := func(nome string, err error) {
		t.Helper()
		if err != nil && strings.Contains(err.Error(), e.Token) {
			t.Errorf("%s: il token nell'errore", nome)
		}
	}
	guasto := errors.New("motore guasto")
	_, err := p.documento(id, e.Revisione, e.Token, &faiFinto{err: guasto})
	if !errors.Is(err, guasto) {
		t.Errorf("fai guasto: %v", err)
	}
	_, err = p.documento(id, e.Revisione, e.Token, &faiFinto{pdf: "<html>non un PDF"})
	if !errors.Is(err, errNonPDF) {
		t.Errorf("non un PDF: %v", err)
	}
	senzaToken("non un PDF", err)
	// La foto guasta, poi mancante.
	var chiave string
	if err := p.d.Lettura.QueryRow(`SELECT chiave FROM foto_revisioni_vendite WHERE revisione_vendita_id = ?`, e.Revisione).Scan(&chiave); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(p.archivio.Cartella(), chiave)
	if err := os.Chmod(file, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("byte cambiati"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, nome := range []string{"guasta", "mancante"} {
		if nome == "mancante" {
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
		}
		f := &faiFinto{}
		_, err = p.documento(id, e.Revisione, e.Token, f)
		if !errors.Is(err, ErrFotoDocumento) || !strings.Contains(err.Error(), "foto 1: ") || len(f.viste) != 0 ||
			strings.Contains(err.Error(), chiave) {
			t.Errorf("foto %s: %v", nome, err)
		}
		senzaToken("foto "+nome, err)
	}
	senzaArchivio := Nuove(p.d, p.o)
	f := &faiFinto{}
	if _, err := senzaArchivio.DocumentoCortesia(ctx, id, e.Revisione, e.Token, chi, f.fai); !errors.Is(err, ErrFotoDocumento) ||
		!errors.Is(err, ErrSenzaArchivio) || len(f.viste) != 0 {
		t.Errorf("senza archivio: %v", err)
	}
	// Una vendita senza foto non ha bisogno dell'archivio.
	id2 := crea(t, p.v, minimo("sale_on", "2026-09-05", "item_description", "Senza foto"))
	e2 := emetti(t, p.v, id2)
	if _, err := senzaArchivio.DocumentoCortesia(ctx, id2, e2.Revisione, e2.Token, chi, (&faiFinto{}).fai); err != nil {
		t.Errorf("senza foto e senza archivio: %v", err)
	}
	eseguiSQL(t, p.d, `CREATE TRIGGER audit_rotto BEFORE INSERT ON eventi_audit BEGIN SELECT RAISE(ABORT, 'audit rotto'); END`)
	_, err = senzaArchivio.DocumentoCortesia(ctx, id2, e2.Revisione, e2.Token, chi, (&faiFinto{}).fai)
	if err == nil || errors.Is(err, ErrDocumentoNonDisponibile) {
		t.Errorf("audit rotto: %v", err)
	}
	senzaToken("audit rotto", err)
	if got := righeDocumento(t, p); len(got) != 1 {
		t.Errorf("righe d'audit %q (attesa solo quella della vendita senza foto)", got)
	}
}

// inventario: VEN-19
// NomeFileCortesia è filename/1.
func TestNomeFileCortesia(t *testing.T) {
	if got := NomeFileCortesia("V-2026-0001"); got != "cortesia-V-2026-0001.pdf" {
		t.Errorf("%q", got)
	}
	if LunghezzaToken != len(strings.Repeat("x", 43)) {
		t.Error("lunghezza del token")
	}
}

// inventario: VEN-19
// Rischio del piano «foto della bozza contro foto della revisione»: con foto diverse scritte nel database (revisione 1 →
// A, revisione 2 → B, bozza della vendita → C) il PDF di ogni revisione ha solo la sua foto, mai quella della corrente né
// quella della bozza. Un'altra vendita con una revisione di numero più alto non cambia quale è la corrente di questa
// (la revisione 2 non è «sostituita»).
func TestDocumentoCortesiaFotoDellaRevisione(t *testing.T) {
	p := provaConFoto(t)
	profiloProva(t, p.d, nil)
	altra := crea(t, p.v, minimo("sale_on", "2026-09-01", "item_description", "Altra vendita inventata"))
	emetti(t, p.v, altra)
	correggi(t, p.v, altra, minimo("sale_on", "2026-09-01", "item_description", "Altra corretta"))
	correggi(t, p.v, altra, minimo("sale_on", "2026-09-01", "item_description", "Altra corretta due volte"))
	// Una correzione copia le foto della corrente, quindi foto diverse fra le revisioni il negozio non le fa: qui la vendita
	// si emette e si corregge senza foto, poi (tolto, solo in questo database di prova, il trigger che chiude le foto di
	// una revisione sigillata) si scrivono A sulla revisione 1, B sulla 2 e C sulla bozza.
	id := crea(t, p.v, minimo("sale_on", "2026-09-05"))
	e1 := emetti(t, p.v, id)
	e2 := correggi(t, p.v, id, minimo("sale_on", "2026-09-05", "item_description", "Anello corretto"))
	eseguiSQL(t, p.d, `DROP TRIGGER foto_revisioni_vendite_solo_aperte`)
	foto := map[string][]byte{}
	for nome, dove := range map[string]string{
		"A": `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256,
			creato_il) VALUES (` + sid(e1.Revisione) + `, 1, ?, 'foto.png', 'image/png', ?, ?, ?)`,
		"B": `INSERT INTO foto_revisioni_vendite (revisione_vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256,
			creato_il) VALUES (` + sid(e2.Revisione) + `, 1, ?, 'foto.png', 'image/png', ?, ?, ?)`,
		"C": `INSERT INTO foto_vendite (vendita_id, posizione, chiave, nome_file, tipo_mime, byte, sha256, creato_il)
			VALUES (` + sid(id) + `, 1, ?, 'foto.png', 'image/png', ?, ?, ?)`,
	} {
		b := []byte("foto inventata " + nome)
		k, err := p.archivio.Salva(b)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		eseguiSQL(t, p.d, dove, k, len(b), h[:], istanteProva)
		foto[nome] = b
	}
	if bytes.Equal(foto["A"], foto["B"]) || bytes.Equal(foto["B"], foto["C"]) || bytes.Equal(foto["A"], foto["C"]) {
		t.Fatal("le tre foto non sono diverse")
	}
	for _, c := range []struct {
		e          Emissione
		attesa     string
		sostituita bool
	}{{e1, "A", true}, {e2, "B", false}} {
		f := &faiFinto{}
		if _, err := p.documento(id, c.e.Revisione, c.e.Token, f); err != nil {
			t.Fatal(err)
		}
		r := f.viste[0]
		if len(r.Foto) != 1 || !bytes.Equal(r.Foto[0], foto[c.attesa]) || r.Sostituita != c.sostituita {
			t.Errorf("revisione %d: %d foto %q, sostituita %v (attese %s, %v)", c.e.Revisione, len(r.Foto), r.Foto, r.Sostituita,
				c.attesa, c.sostituita)
		}
	}
}
