package main

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"time"

	"github.com/L0cutus/gestrip/internal/audit"
	"github.com/L0cutus/gestrip/internal/buste"
	"github.com/L0cutus/gestrip/internal/clock"
	"github.com/L0cutus/gestrip/internal/vendite"
)

type negozio struct {
	o          *clock.Finto
	b          *buste.Buste
	v          *vendite.Vendite
	foto       []string
	artigiani  []int64
	oreficerie []string
}

var banco = audit.Contesto{Attore: dipendente}

func (n *negozio) anagrafiche(ctx context.Context) error {
	if err := n.b.SalvaProfilo(ctx, buste.ModuloProfilo{
		"shop_name":      new("Oreficeria del Sole di Carta"),
		"subtitle":       new("Laboratorio e riparazioni · Negozio dimostrativo"),
		"email":          new("bottega@example.invalid"),
		"sales_email":    new("vendite@example.invalid"),
		"opening_hours":  new("Da martedì a sabato, 9–12.30 e 15–19"),
		"warranty_terms": new("Conservare il certificato e la prova di acquisto. Per assistenza portare il gioiello in negozio."),
	}, audit.Contesto{Attore: titolare}); err != nil {
		return err
	}
	for _, nome := range []string{"Castoni di Nuvola", "Il Minuto di Carta", "Perle di Nebbia", "Maglie di Luna"} {
		a, err := n.b.CreaArtigiano(ctx, buste.DatiArtigiano{Nome: &nome}, banco)
		if err != nil {
			return err
		}
		n.artigiani = append(n.artigiani, a.ID)
	}
	for _, nome := range []string{"Oro di Cartapesta", "Gioielli del Borgo Dipinto", "La Vetrina delle Comete"} {
		o, err := n.b.CreaOreficeria(ctx, buste.DatiOreficeria{Nome: &nome}, banco)
		if err != nil {
			return err
		}
		n.oreficerie = append(n.oreficerie, fmt.Sprint(o.ID))
	}
	return nil
}

var clienti = []string{
	"Alia Fiordiluce", "Nilo Valdineve", "Elva Fogliadoro", "Miro Piumachiara", "Vera Rivadiseta",
	"Luce Brezzafina", "Timo Gocciafredda", "Iride Pianodimiele", "Eno Colleblu", "Dalia Raggiodoro",
	"Teo Ventaluna", "Zita Fossodiperla", "Ivo Pratodivetro", "Alba Mezzaluce", "Nora Settefoglie",
	"Dino Scogliolilla", "Mila Ricciodambra", "Lino Casadivento", "Gioia Stellapiana", "Lia Filodiris",
}

type evento struct {
	quando time.Time
	esegui func() error
}

// Intercala le storie senza mai far tornare indietro l'orologio.
func (n *negozio) popola(ctx context.Context, adesso time.Time) error {
	if err := n.anagrafiche(ctx); err != nil {
		return err
	}
	r := rand.New(rand.NewPCG(267, 263))
	oggi := clock.Locale(adesso)
	var agenda []evento
	giorno := func(fa int) time.Time {
		t := time.Date(oggi.Year(), oggi.Month(), oggi.Day()-fa, 9+r.IntN(9), r.IntN(60), 0, 0, clock.Roma)
		if t.After(adesso) {
			return adesso
		}
		return t
	}
	for i, s := range venduto {
		var id int64
		agenda = append(agenda, evento{giorno(s.giorniFa), func() error {
			var err error
			id, err = n.vendita(ctx, s, i)
			return err
		}})
		if slices.Contains(vendite.StatiChiusi(), s.stato) {
			dopo := 6
			if s.stato == vendite.StatoAnnullata {
				dopo = 1
			}
			agenda = append(agenda, evento{giorno(s.giorniFa - dopo), func() error {
				data := clock.Oggi(n.o).String()
				return n.v.Chiudi(ctx, id, s.stato, &data, &s.motivo, audit.Contesto{Attore: titolare})
			}})
		}
	}
	for i, l := range lavori {
		var x buste.Creata
		nome := clienti[r.IntN(len(clienti))]
		var esterna string
		if !l.oro && i%4 == 0 {
			esterna = n.oreficerie[i/4%len(n.oreficerie)]
		}
		agenda = append(agenda, evento{giorno(l.giorniFa), func() error {
			var err error
			x, err = n.accetta(ctx, l, i, nome, esterna)
			return err
		}})
		for j, passo := range l.passi {
			agenda = append(agenda, evento{giorno(l.giorniFa - 2*(j+1)), func() error {
				if err := n.avanza(ctx, x, l, passo, nome); err != nil {
					return fmt.Errorf("busta %s, %s: %w", x.Numero, passo, err)
				}
				return nil
			}})
		}
	}
	slices.SortStableFunc(agenda, func(a, b evento) int { return a.quando.Compare(b.quando) })
	for _, e := range agenda {
		n.o.Imposta(e.quando)
		if err := e.esegui(); err != nil {
			return err
		}
	}
	n.o.Imposta(adesso)
	return nil
}

type lavoro struct {
	giorniFa          int
	foto              int
	descrizione, euro string
	oro               bool
	passi             []string
}

func (n *negozio) accetta(ctx context.Context, l lavoro, i int, nome, esterna string) (buste.Creata, error) {
	a := buste.Accettazione{
		NomeCliente: nome, OreficeriaID: esterna, Descrizione: l.descrizione,
		DataAccettazione: clock.Oggi(n.o).String(), CodiceQR: strconv.Itoa(i + 1),
	}
	if l.oro {
		a.CompraOro = "1"
	} else {
		a.Preventivo = l.euro
		giorni := 7 + i%9
		if i%8 != 3 { // solo qualche busta in ritardo: le altre scadono dopo l'istante di riferimento
			giorni = max(giorni, l.giorniFa+1+i%6)
		}
		a.DataPrevista = clock.DataDi(clock.Locale(n.o.Adesso()).AddDate(0, 0, giorni)).String()
	}
	x, err := n.b.Crea(ctx, a, banco)
	if err != nil {
		return x, fmt.Errorf("accettazione %d: %w", i+1, err)
	}
	foto := buste.Caricamento{Percorso: n.foto[l.foto%len(n.foto)], NomeOriginale: fmt.Sprintf("gioiello-%02d.jpg", i+1)}
	_, err = n.b.AllegaFoto(ctx, x.ID, []buste.Caricamento{foto}, nil, banco)
	return x, err
}

func (n *negozio) avanza(ctx context.Context, x buste.Creata, l lavoro, passo, nome string) error {
	if passo == "pronta" || passo == "rientro" || passo == "valutata" {
		if _, err := n.b.Modifica(ctx, x.ID, buste.Modifica{PrezzoFinale: &l.euro}, nil, banco); err != nil {
			return err
		}
	}
	pubblico := audit.Contesto{Attore: "public"}
	switch passo {
	case "approva":
		return n.b.ApprovaPreventivo(ctx, x.Token, pubblico)
	case "rifiuta":
		return n.b.RifiutaPreventivo(ctx, x.Token, "Per ora preferisco ritirare il pezzo così com’è.", pubblico)
	case "raccolta", "uscita":
		id, err := n.b.ApriConsegna(ctx, n.artigiani[l.foto%len(n.artigiani)])
		if err != nil {
			return err
		}
		if _, err := n.b.AggiungiAllaConsegna(ctx, id, x.CodiceQR, buste.LetturaScansione); err != nil {
			return err
		}
		if passo == "uscita" {
			_, err = n.b.ConfermaConsegna(ctx, id, banco)
		}
		return err
	case "rientro":
		_, err := n.b.RientraDallArtigiano(ctx, x.ID, buste.EsitoFatto, "Controllato al banco al rientro.", banco)
		return err
	case "firma":
		png, err := firma(x.ID)
		if err != nil {
			return err
		}
		return n.b.CatturaFirma(ctx, fmt.Sprint(x.ID), png, nome, banco)
	default:
		_, err := n.b.CambiaStato(ctx, x.ID, passo, banco)
		return err
	}
}

type articolo struct {
	giorniFa, foto                           int
	descrizione, euro, canale, stato, motivo string
}

func (n *negozio) vendita(ctx context.Context, s articolo, i int) (int64, error) {
	data := clock.Oggi(n.o).String()
	id, err := n.v.CreaBozza(ctx, vendite.ModuloBozza{
		"sale_on": &data, "channel": &s.canale, "item_description": &s.descrizione,
		"buyer_display_name": &clienti[i], "buyer_email": new(fmt.Sprintf("acquisto%d@example.invalid", i+1)),
		"price_euros": &s.euro, "warranty_months": new("24"),
	}, banco)
	if err != nil {
		return 0, err
	}
	if _, err := n.v.FotoAllegata(ctx, id, n.foto[s.foto%len(n.foto)], banco); err != nil {
		return 0, err
	}
	if s.stato != vendite.StatoBozza {
		_, err = n.v.Emetti(ctx, id, banco)
	}
	return id, err
}
