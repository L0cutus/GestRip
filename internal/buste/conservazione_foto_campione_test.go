package buste

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/db"
)

// La D-135 aggiornata, terza parte (coordinatore, 03/12/2026, ALTA della seconda revisione): con il disco staccato il
// programma salva le foto nuove nel punto di montaggio vuoto, quindi la cartella non è vuota e, dopo un primo giorno che
// rende note tutte le candidate, il giro ripartirebbe e cancellerebbe con il disco ancora staccato. Il conto in partenza
// guarda anche un campione sparso di foto non candidate, lungo tutta la storia dell'archivio, senza quelle caricate negli
// ultimi campioneGiorniEsclusi giorni: se ne manca più della metà, con almeno 5, l'archivio è giù (media_unavailable).
// E i file noti come persi sono solo quelli degli avvisi degli ultimi 30 giorni.

// righeFoto scrive n righe di foto_buste (senza file) nella busta, caricate all'istante quando, e ne dà gli id e le chiavi.
func (pe *provaElimina) righeFoto(t *testing.T, busta int64, seme string, n int, quando time.Time) (ids []int64, chiavi []string) {
	t.Helper()
	var pos int64
	if err := pe.d.Lettura.QueryRow(`SELECT coalesce(max(posizione), 0) FROM foto_buste WHERE busta_id = ?`, busta).Scan(&pos); err != nil {
		t.Fatal(err)
	}
	ts := quando.Format(db.FormatoIstante)
	for i := range n {
		h := sha256.Sum256(fmt.Appendf(nil, "%s %d", seme, i))
		r, err := pe.d.Scrittura.Exec(`INSERT INTO foto_buste (busta_id, posizione, chiave, nome_file, byte, sha256, visibile_cliente,
			visibile_artigiano, visibile_oreficeria, creato_il, aggiornato_il) VALUES (?, ?, ?, 'f.png', 10, ?, 1, 0, 0, ?, ?)`,
			busta, pos+int64(i)+1, hex.EncodeToString(h[:]), h[:], ts, ts)
		if err != nil {
			t.Fatal(err)
		}
		id, _ := r.LastInsertId()
		ids, chiavi = append(ids, id), append(chiavi, hex.EncodeToString(h[:]))
	}
	return ids, chiavi
}

// inventario: RIP-S-55
// Il campione è deterministico: fra le foto caricate prima degli ultimi campioneGiorniEsclusi giorni del negozio (e senza
// quelle escluse, le candidate), in ordine di id, campioneFoto foto distribuite su tutta la storia (la prima di ogni
// ventesimo); con meno foto, tutte.
func TestCampioneSparso(t *testing.T) {
	pe := provaEliminazione(t)
	pe.o.Imposta(scadeIl.Add(-time.Hour))
	busta := crea(t, pe.b, modulo()).ID
	_, vecchie := pe.righeFoto(t, busta, "vecchia", 100, conservataIl)
	limite := mezzanottePrima(scadeIl, campioneGiorniEsclusi)
	_, alLimite := pe.righeFoto(t, busta, "al limite", 1, limite.Add(-time.Microsecond))
	pe.righeFoto(t, busta, "recente", 10, limite)
	var attese []string
	tutte := append(append([]string{}, vecchie...), alLimite...)
	for r := range tutte {
		if r == 0 || (r*20)/101 != ((r-1)*20)/101 {
			attese = append(attese, tutte[r])
		}
	}
	got, err := campioneSparso(t.Context(), pe.d.Lettura, scadeIl, nil)
	if err != nil || len(got) != campioneFoto || !reflect.DeepEqual(got, attese) {
		t.Errorf("campione %v, %v\natteso %v", got, err, attese)
	}
	// Le escluse (le candidate) non entrano nel conto.
	ids, err := idDelleChiavi(pe, vecchie[:51])
	if err != nil {
		t.Fatal(err)
	}
	got, err = campioneSparso(t.Context(), pe.d.Lettura, scadeIl, ids)
	tutte = append(append([]string{}, vecchie[51:]...), alLimite...)
	attese = attese[:0]
	for r := range tutte {
		if r == 0 || (r*20)/50 != ((r-1)*20)/50 {
			attese = append(attese, tutte[r])
		}
	}
	if err != nil || !reflect.DeepEqual(got, attese) {
		t.Errorf("con le escluse: %v, %v\natteso %v", got, err, attese)
	}
	// Con poche foto, tutte.
	ids, _ = idDelleChiavi(pe, vecchie[:95])
	got, err = campioneSparso(t.Context(), pe.d.Lettura, scadeIl, ids)
	if err != nil || !reflect.DeepEqual(got, append(append([]string{}, vecchie[95:]...), alLimite...)) {
		t.Errorf("poche foto: %v, %v", got, err)
	}
	if campioneFoto != 20 || campioneGiorniEsclusi != 7 {
		t.Errorf("campione %d, giorni %d", campioneFoto, campioneGiorniEsclusi)
	}
}

// mezzanottePrima è la mezzanotte di Roma di giorni giorni prima del giorno del negozio di adesso.
func mezzanottePrima(adesso time.Time, giorni int) time.Time {
	d := clock.DataDi(adesso)
	return time.Date(d.Anno, d.Mese, d.Giorno-giorni, 0, 0, 0, 0, clock.Roma).UTC()
}

// jsonDi è v in JSON.
func jsonDi(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func idDelleChiavi(pe *provaElimina, chiavi []string) ([]int64, error) {
	var v []int64
	for _, k := range chiavi {
		var id int64
		if err := pe.d.Lettura.QueryRow(`SELECT id FROM foto_buste WHERE chiave = ?`, k).Scan(&id); err != nil {
			return nil, err
		}
		v = append(v, id)
	}
	return v, nil
}

// inventario: RIP-S-55
// La soglia del campione: più della metà, con almeno 5.
func TestCampioneGiu(t *testing.T) {
	for _, c := range []struct {
		mancanti, n int
		giu         bool
	}{{0, 0, false}, {4, 4, false}, {5, 5, true}, {5, 9, true}, {5, 10, false}, {10, 20, false}, {11, 20, true}, {20, 20, true}} {
		if got := campioneGiu(c.mancanti, c.n); got != c.giu {
			t.Errorf("campioneGiu(%d, %d) = %v", c.mancanti, c.n, got)
		}
	}
}

// storia scrive venti foto vecchie, non candidate, con il file (la storia dell'archivio), e ne dà le chiavi.
func (pe *provaElimina) storia(t *testing.T) []string {
	t.Helper()
	var chiavi []string
	for i := range 20 {
		_, _, k := pe.bustaChiusa(t, fmt.Sprintf("QR-S%02d", i), "consegnata", nil, fmt.Sprintf("foto della storia %d", i))
		chiavi = append(chiavi, k[0])
	}
	return chiavi
}

// fotoNuovaSulPuntoDiMontaggio salva una foto nuova (busta aperta) come fa il programma con il disco staccato: il file va
// nella cartella vuota, la riga è caricata all'istante quando.
func (pe *provaElimina) fotoNuovaSulPuntoDiMontaggio(t *testing.T, i int, quando time.Time) {
	t.Helper()
	_, foto, _ := pe.bustaChiusa(t, fmt.Sprintf("QR-NUOVA%02d", i), "consegnata", nil, fmt.Sprintf("foto nuova %d", i))
	esegui(t, pe.d, `UPDATE foto_buste SET creato_il = ? WHERE id = ?`, quando.Format(db.FormatoIstante), foto[0])
}

// inventario: RIP-S-55
// D-135 aggiornata, il test del coordinatore: il disco staccato da 3 giorni. Venti foto di storia, 2 foto da cancellare e
// 4 da comprimere; tre giorni fa il vecchio giro ha reso note tutte le candidate (un avviso too_many_missing_files con le
// loro chiavi); da allora le foto nuove vanno nel punto di montaggio vuoto. Oggi il giro si ferma con media_unavailable
// (il campione: 20 su 20 mancanti), senza chiavi, e non cancella niente. Anche con 25 foto nuove nel punto di montaggio,
// più della storia: sono degli ultimi giorni, quindi fuori dal campione.
func TestGiroConservazioneFotoDiscoStaccatoDaTreGiorni(t *testing.T) {
	for _, nuove := range []int{3, 25} {
		t.Run(fmt.Sprintf("%d foto nuove", nuove), func(t *testing.T) {
			pe := provaEliminazione(t)
			pe.conCompressore()
			storia := pe.storia(t)
			foto, chiavi := pe.fotoConFile(t, "QR", 2, 4)
			pe.backup(t, "b.tar.age", backupFotoIl)
			v := make([]any, len(chiavi))
			for i, k := range chiavi {
				v[i] = k
			}
			esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
				'photo_retention', 'media', 'skipped', json_object('reason', 'too_many_missing_files', 'missing_keys', json(?)), ?)`,
				AzioneArchivioFotoMancante, jsonDi(t, v), scadeIl.AddDate(0, 0, -3).Format(db.FormatoIstante))
			for _, k := range append(append([]string{}, storia...), chiavi...) {
				pe.togliIlFile(t, k)
			}
			for i := range nuove {
				pe.fotoNuovaSulPuntoDiMontaggio(t, i, scadeIl.Add(-time.Duration(i%3+1)*24*time.Hour))
			}
			prima := pe.statoFoto(t)
			for g := range 2 {
				if n, err := pe.giroFoto(scadeIl.Add(time.Duration(g) * 24 * time.Hour)); n != 0 || err != nil {
					t.Fatalf("giro %d: %d, %v", g, n, err)
				}
			}
			a := pe.avvisiArchivio(t)
			if len(a) != 3 || a[1].Dati["reason"] != "media_unavailable" || a[2].Dati["reason"] != "media_unavailable" ||
				a[1].Dati["sample_missing"] != float64(20) || a[1].Dati["sample_size"] != float64(20) || a[1].Dati["missing_keys"] != nil {
				t.Fatalf("avvisi sull'archivio %+v", a)
			}
			prima.Audit += 2
			pe.fotoUguali(t, "disco staccato", prima)
			if conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id IN (?, ?)`, foto[0], foto[1]) != 2 {
				t.Error("foto cancellate")
			}
		})
	}
}

// inventario: RIP-S-55
// La sonda della seconda revisione, adattata con la storia dell'archivio: 2 da cancellare e 4 da comprimere senza file,
// una foto nuova salvata nel punto di montaggio. Ogni giorno, per quattro giorni, il giro si ferma con media_unavailable:
// le foto da cancellare restano, nessun avviso per foto, nessuna chiave resa nota.
func TestGiroConservazioneFotoSondaDiscoSmontatoConUnFileNuovo(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	storia := pe.storia(t)
	foto, chiavi := pe.fotoConFile(t, "QR", 2, 4)
	pe.backup(t, "b.tar.age", backupFotoIl)
	for _, k := range append(storia, chiavi...) {
		pe.togliIlFile(t, k)
	}
	pe.fotoNuovaSulPuntoDiMontaggio(t, 0, scadeIl.Add(-time.Hour))
	for g := range 4 {
		adesso := scadeIl.Add(time.Duration(g) * 24 * time.Hour)
		if n, err := pe.giroFoto(adesso); n != 0 || err != nil {
			t.Fatalf("giorno %d: %d, %v", g+1, n, err)
		}
		a := pe.avvisiArchivio(t)
		if len(a) != g+1 || a[g].Dati["reason"] != "media_unavailable" || a[g].Dati["missing_keys"] != nil {
			t.Fatalf("giorno %d: %+v", g+1, a)
		}
		if r := conta(t, pe.d, `SELECT count(*) FROM foto_buste WHERE id IN (?, ?)`, foto[0], foto[1]); r != 2 {
			t.Fatalf("giorno %d: foto da cancellare rimaste %d", g+1, r)
		}
		if p := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)); p != 0 {
			t.Fatalf("giorno %d: %d avvisi per foto", g+1, p)
		}
		if noti, err := fileNotiPersi(t.Context(), pe.d.Lettura, adesso.Add(24*time.Hour)); err != nil || len(noti) != 0 {
			t.Fatalf("giorno %d: noti %v, %v", g+1, noti, err)
		}
	}
}

// inventario: RIP-S-55
// Il campione non ferma il giro quando l'archivio c'è, anche con qualche file di storia perso davvero: dieci su venti (la
// metà, non più della metà) non fermano niente e le foto da cancellare si cancellano.
func TestGiroConservazioneFotoCampioneSano(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	storia := pe.storia(t)
	pe.fotoConFile(t, "QR", 6, 0)
	pe.backup(t, "b.tar.age", backupFotoIl)
	for _, k := range storia[:10] {
		pe.togliIlFile(t, k) // metà del campione: non più della metà
	}
	if n, err := pe.giroFoto(scadeIl); n != 6 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 0 {
		t.Errorf("avvisi sull'archivio %+v", a)
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: media_unavailable non rende mai note delle chiavi, nemmeno se (per sbaglio) ne avesse.
func TestNotiMaiDaMediaUnavailable(t *testing.T) {
	pe := provaEliminazione(t)
	k := hex.EncodeToString(make([]byte, 32))
	esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
		'photo_retention', 'media', 'skipped', json_object('reason', 'media_unavailable', 'missing_keys', json_array(?)), ?)`,
		AzioneArchivioFotoMancante, k, scadeIl.AddDate(0, 0, -1).Format(db.FormatoIstante))
	if noti, err := fileNotiPersi(t.Context(), pe.d.Lettura, scadeIl); err != nil || len(noti) != 0 {
		t.Errorf("noti %v, %v", noti, err)
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: noti come persi sono solo i file degli avvisi degli ultimi 30 giorni del negozio (da mezzanotte di
// Roma di 30 giorni fa a quella di oggi), per tutti e tre i tipi di avviso.
func TestNotiUltimiTrentaGiorni(t *testing.T) {
	pe := provaEliminazione(t)
	inizio := mezzanottePrima(scadeIl, 30)
	chiave := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	attesi := map[string]bool{}
	for _, c := range []struct {
		nome   string
		quando time.Time
		noto   bool
	}{
		{"30 giorni fa, a mezzanotte", inizio, true},
		{"31 giorni fa, un microsecondo prima", inizio.Add(-time.Microsecond), false},
		{"ieri", scadeIl.AddDate(0, 0, -1), true},
		{"oggi", scadeIl.Add(-time.Hour), false},
	} {
		for i, azione := range []string{AzioneCompressioneFotoSaltata, AzioneOrfanoSaltato, AzioneArchivioFotoMancante} {
			k := chiave(c.nome + fmt.Sprint(i))
			ts := c.quando.Format(db.FormatoIstante)
			switch i {
			case 0:
				esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
					'repair', '1', 'skipped', json_object('reason', 'file_missing', 'storage_key', ?), ?)`, azione, k, ts)
			case 1:
				esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
					'media_object', ?, 'skipped', json_object('reason', 'file_missing'), ?)`, azione, k, ts)
			case 2:
				esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
					'photo_retention', 'media', 'skipped', json_object('reason', 'too_many_missing_files', 'missing_keys', json_array(?)), ?)`, azione, k, ts)
			}
			if c.noto {
				attesi[k] = true
			}
		}
	}
	if noti, err := fileNotiPersi(t.Context(), pe.d.Lettura, scadeIl); err != nil || !reflect.DeepEqual(noti, attesi) {
		t.Errorf("noti %v, %v\natteso %v", noti, err, attesi)
	}
}

// inventario: RIP-S-55
// D-135 aggiornata: il giro fermo per più di 30 giorni. I cinque file persi hanno l'ultimo avviso per foto di 31 giorni fa
// (da allora il giro si è sempre fermato prima): non sono più noti e la soglia si rifà, 5 su 7, quindi il giro si ferma
// con too_many_missing_files e li elenca di nuovo; il giorno dopo sono noti e il giro va avanti.
func TestGiroConservazioneFotoNotiScadutiDopoTrentaGiorni(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	pe.bustaChiusa(t, "QR-X", "consegnata", nil, "una foto che resta nell'archivio")
	persi, chiavi := pe.fotoConFile(t, "QR-P", 0, 5)
	pe.fotoConFile(t, "QR-A", 2, 0)
	pe.backup(t, "b.tar.age", backupFotoIl)
	for i, k := range chiavi {
		pe.togliIlFile(t, k)
		esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
			'repair', '1', 'skipped', json_object('photo_id', ?, 'reason', 'file_missing', 'storage_key', ?), ?)`,
			AzioneCompressioneFotoSaltata, persi[i], k, mezzanottePrima(scadeIl, 31).Format(db.FormatoIstante))
	}
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 1 || !reflect.DeepEqual(a[0], avvisoArchivioAtteso(chiavi, 7, scadeIl)) {
		t.Fatalf("avvisi sull'archivio %+v", a)
	}
	if n, err := pe.giroFoto(scadeIl.Add(24 * time.Hour)); n != 2 || err != nil {
		t.Fatalf("giorno dopo: %d, %v", n, err)
	}
}

// inventario: RIP-S-55
// Il campione esclude le candidate per id della foto (revisione della terza parte, mutazione M2: per id della busta). Con
// gli id delle buste sfasati da quelli delle foto, 5 foto da comprimere note come perse e 4 foto di storia con il file: il
// campione sono le 4 di storia, l'archivio è sano e il giro salta le 5 con un avviso per foto, senza avvisi sull'archivio.
func TestGiroConservazioneFotoCampioneSenzaCandidate(t *testing.T) {
	pe := provaEliminazione(t)
	pe.conCompressore()
	pe.o.Imposta(scadeIl.Add(-2 * time.Hour))
	for range 10 {
		crea(t, pe.b, modulo()) // buste senza foto: gli id delle buste non sono più quelli delle foto
	}
	for i := range 4 {
		pe.bustaChiusa(t, fmt.Sprintf("QR-S%02d", i), "consegnata", nil, fmt.Sprintf("foto della storia %d", i))
	}
	persi, chiavi := pe.fotoConFile(t, "QR-P", 0, 5)
	pe.backup(t, "b.tar.age", backupFotoIl)
	for i, k := range chiavi {
		pe.togliIlFile(t, k)
		esegui(t, pe.d, `INSERT INTO eventi_audit (attore, azione, risorsa, id_risorsa, esito, dati, creato_il) VALUES ('retention', ?,
			'repair', '1', 'skipped', json_object('photo_id', ?, 'reason', 'file_missing', 'storage_key', ?), ?)`,
			AzioneCompressioneFotoSaltata, persi[i], k, scadeIl.AddDate(0, 0, -1).Format(db.FormatoIstante))
	}
	if n, err := pe.giroFoto(scadeIl); n != 0 || err != nil {
		t.Fatalf("giro: %d, %v", n, err)
	}
	if a := pe.avvisiArchivio(t); len(a) != 0 {
		t.Errorf("avvisi sull'archivio %+v", a)
	}
	if p := len(pe.avvisiSaltati(t, AzioneCompressioneFotoSaltata)); p != 10 {
		t.Errorf("avvisi per foto %d, attesi 10 (5 di ieri e 5 di oggi)", p)
	}
}
