package vendite

import (
	"context"
	"strings"
)

// Il registro delle vendite in sola lettura (slice 148, VEN-01, VEN-02), come OnlineSales.SaleIndex.build/1 dello
// standalone a go-baseline:
//   - le vendite nel cestino non ci sono mai (il filtro globale di Repo.prepare_query/3);
//   - i filtri (normalize/1) li legge la pagina (internal/web): cerca, stato e canale senza spazi ai bordi, data_da e
//     data_a come date ISO (illeggibili: nessuna), la pagina da 1;
//   - la ricerca (search/2): il testo dentro nome dell'acquirente, descrizione, matricola e, solo per le vendite con il
//     numero, il codice stampato «V-AAAA-NNNN»; «\», «%» e «_» si cercano come scritti (escape_like/1);
//   - stato e canale: qualunque testo non vuoto è un'uguaglianza, quindi uno sconosciuto non trova niente;
//   - le date: data di vendita fra gli estremi, inclusi;
//   - ordine (order_rows/1): prima le bozze (senza numero), poi anno e numero del documento a scendere, poi l'id a
//     scendere;
//   - 30 righe per pagina; una pagina oltre l'ultima è l'ultima.
// Niente righe d'audit: SalesLive non ne scrive per il registro.

// VenditePerPagina è @page_size di SaleIndex.
const VenditePerPagina = 30

// Filtri sono i filtri del registro, già ripuliti (normalize/1).
type Filtri struct {
	Cerca, Stato, Canale string // "" nessuno
	DataDa, DataA        string // AAAA-MM-GG come Date.to_iso8601/1, "" nessuna
	Pagina               int64  // da 1
}

// Attivi dice se c'è un filtro (SaleIndex.query/2 senza la pagina non è vuota): decide il messaggio dell'elenco vuoto.
func (f Filtri) Attivi() bool {
	return f.Cerca != "" || f.Stato != "" || f.Canale != "" || f.DataDa != "" || f.DataA != ""
}

// Riga è una vendita del registro, con quello che la sua riga mostra.
type Riga struct {
	ID              int64
	Anno, Numero    *int64 // il documento, nil per una bozza
	DataVendita     string // AAAA-MM-GG
	Canale          string
	Descrizione     string
	Acquirente      string
	Stato           string
	PrezzoTesto     *string
	PrezzoCentesimi *int64
}

// Codice è il codice del documento, "" per una bozza.
func (r Riga) Codice() string { return CodiceDocumento(r.Anno, r.Numero) }

// Prezzo è il prezzo da mostrare, "" senza prezzo.
func (r Riga) Prezzo() string { return PrezzoDaMostrare(r.PrezzoTesto, r.PrezzoCentesimi) }

// Registro è una pagina del registro (build/1).
type Registro struct {
	Righe  []Riga
	Filtri Filtri // con la pagina portata dentro i limiti
	Pagine int64  // almeno 1
	Totale int64  // le vendite della selezione, tutte le pagine
}

// ModelloRicerca è il modello del LIKE di search/2: «\», «%» e «_» prendono l'escape davanti (escape_like/1), fra due
// «%». Il testo non passa da altre trasformazioni (la ricerca delle buste normalizza il numero, questa no).
func ModelloRicerca(cerca string) string {
	var b strings.Builder
	b.WriteByte('%')
	for i := 0; i < len(cerca); i++ {
		if c := cerca[i]; c == '\\' || c == '%' || c == '_' {
			b.WriteByte('\\')
		}
		b.WriteByte(cerca[i])
	}
	b.WriteByte('%')
	return b.String()
}

// cercaSQL è search/2 (quattro argomenti, lo stesso modello). Il codice si compone come document_code/1 e solo per le
// vendite con il numero: per una bozza printf leggerebbe zero e risponderebbe a «V-0-0000».
const cercaSQL = `(v.acquirente_nome LIKE ? ESCAPE '\' OR v.descrizione LIKE ? ESCAPE '\' OR v.numero_serie LIKE ? ESCAPE '\'
	OR (v.numero_documento IS NOT NULL AND printf('V-%d-%04d', v.anno_documento, v.numero_documento) LIKE ? ESCAPE '\'))`

// colonneRegistro sono le colonne di una riga del registro, nell'ordine di Registro.
const colonneRegistro = `v.id, v.anno_documento, v.numero_documento, v.data_vendita, v.canale, v.descrizione, v.acquirente_nome,
	v.stato, v.prezzo_testo, v.prezzo_centesimi`

// ordineRegistro è order_rows/1: le bozze davanti, poi anno e numero del documento, poi l'id; tutto a scendere.
const ordineRegistro = `ORDER BY CASE WHEN v.numero_documento IS NULL THEN 1 ELSE 0 END DESC, v.anno_documento DESC,
	v.numero_documento DESC, v.id DESC`

// condizioni sono il WHERE di apply_filters/2 con i suoi argomenti, sempre fuori dal cestino.
func condizioni(f Filtri) (string, []any) {
	w := []string{"v.cancellata_il IS NULL"}
	var a []any
	if f.Cerca != "" {
		m := ModelloRicerca(f.Cerca)
		w, a = append(w, cercaSQL), append(a, m, m, m, m)
	}
	if f.Stato != "" {
		w, a = append(w, "v.stato = ?"), append(a, f.Stato)
	}
	if f.Canale != "" {
		w, a = append(w, "v.canale = ?"), append(a, f.Canale)
	}
	if f.DataDa != "" {
		w, a = append(w, "v.data_vendita >= ?"), append(a, f.DataDa)
	}
	if f.DataA != "" {
		w, a = append(w, "v.data_vendita <= ?"), append(a, f.DataA)
	}
	return "WHERE " + strings.Join(w, " AND "), a
}

// Registro è build/1: la pagina del registro con i filtri f. Non scrive niente.
func (v *Vendite) Registro(ctx context.Context, f Filtri) (Registro, error) {
	where, arg := condizioni(f)
	var r Registro
	if err := v.d.Lettura.QueryRowContext(ctx, `SELECT count(*) FROM vendite v `+where, arg...).Scan(&r.Totale); err != nil {
		return Registro{}, err
	}
	r.Pagine = max(1, (r.Totale+VenditePerPagina-1)/VenditePerPagina)
	f.Pagina = min(max(f.Pagina, 1), r.Pagine)
	r.Filtri = f
	righe, err := v.d.Lettura.QueryContext(ctx, `SELECT `+colonneRegistro+` FROM vendite v `+where+` `+ordineRegistro+
		` LIMIT ? OFFSET ?`, append(arg, VenditePerPagina, (f.Pagina-1)*VenditePerPagina)...)
	if err != nil {
		return Registro{}, err
	}
	defer func() { _ = righe.Close() }()
	for righe.Next() {
		var x Riga
		if err := righe.Scan(&x.ID, &x.Anno, &x.Numero, &x.DataVendita, &x.Canale, &x.Descrizione, &x.Acquirente, &x.Stato,
			&x.PrezzoTesto, &x.PrezzoCentesimi); err != nil {
			return Registro{}, err
		}
		r.Righe = append(r.Righe, x)
	}
	if err := righe.Err(); err != nil {
		return Registro{}, err
	}
	return r, nil
}
