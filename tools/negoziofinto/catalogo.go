package main

import "github.com/L0cutus/gestrip/internal/vendite"

const (
	solitario = iota
	orologio
	perle
	bracciale
	fede
	cronografo
	pendenti
	catena
	collana
	cerchi
)

// Giorni fa, disegno, lavorazione, euro, compro oro e passaggi a distanza di due giorni.
var lavori = []lavoro{
	{38, solitario, "Rialzare il castone del solitario e serrare le quattro griffe.", "85", false, []string{"preventivo", "approva", "uscita", "rientro", "firma"}},
	{36, orologio, "Sostituire il vetro bombato e controllare la tenuta della cassa.", "72", false, []string{"uscita", "rientro", "firma"}},
	{34, perle, "Reinfilare le perle con nodo fra un elemento e l’altro.", "65", false, []string{"uscita", "rientro", "firma"}},
	{33, bracciale, "Raddrizzare il bracciale rigido senza toccare la satinatura.", "46", false, []string{"pronta", "firma"}},
	{31, catena, "Spezzoni di catena in oro giallo, peso lordo 8,4 g.", "395", true, []string{"valutata", "perfezionata", "firma"}},
	{30, fede, "Allargare la fede di due misure, conservare l’incisione interna.", "58", false, []string{"pronta", "firma"}},
	{29, cronografo, "Revisione del cronografo e ripristino del pulsante di azzeramento.", "215", false, []string{"preventivo", "rifiuta", "annullata"}},
	{28, cerchi, "Sostituire il perno piegato del cerchio destro.", "32", false, []string{"pronta", "consegnata"}},
	{27, pendenti, "Ricostruire la coppia di monachelle in oro bianco.", "98", false, []string{"preventivo", "approva", "in_attesa_materiali"}},
	{25, collana, "Saldare l’anellino del ciondolo e pulire la catenina.", "36", false, []string{"pronta", "firma"}},
	{24, orologio, "Cercare una corona a vite compatibile con il movimento.", "68", false, []string{"in_attesa_materiali"}},
	{23, fede, "Fascia liscia in oro rosso con punzone consumato, 5,1 g.", "228", true, []string{"valutata", "perfezionata", "chiusa"}},
	{22, bracciale, "Rifare la cerniera del bracciale a scatto.", "135", false, []string{"preventivo", "approva", "uscita", "rientro"}},
	{21, solitario, "Controllare la pietra centrale che si muove nella montatura.", "49", false, []string{"uscita", "rientro"}},
	{20, perle, "Sostituire la chiusura del filo con una sfera traforata.", "115", false, []string{"preventivo", "rifiuta"}},
	{19, cronografo, "Verificare la riserva di carica dopo la revisione.", "95", false, []string{"uscita"}},
	{18, catena, "Accorciare la maglia a 18 cm e restituire gli elementi tolti.", "42", false, []string{"uscita", "rientro"}},
	{17, cerchi, "Rigenerare la doratura della coppia di cerchi satinati.", "52", false, []string{"annullata"}},
	{16, fede, "Incidere due iniziali sul lato interno della fedina.", "24", false, []string{"pronta"}},
	{15, pendenti, "Ordinare una goccia della stessa tonalità di quella rimasta.", "88", false, []string{"in_attesa_materiali"}},
	{14, collana, "Rinforzare la contromaglia del pendente a goccia.", "34", false, []string{"pronta"}},
	{14, bracciale, "Bracciale ammaccato senza pietre, oro 750, peso netto 12,2 g.", "560", true, []string{"valutata", "perfezionata"}},
	{13, solitario, "Rifare il gambo assottigliato alla base dell’anello.", "165", false, []string{"preventivo", "rifiuta"}},
	{12, orologio, "Sostituire il cinturino in pelle e recuperare la fibbia originale.", "48", false, []string{"pronta"}},
	{12, perle, "Aggiungere tre perle vicino alla chiusura e pareggiare il filo.", "74", false, []string{"preventivo", "approva", "uscita"}},
	{11, cronografo, "Smontare il quadrante per rimuovere tracce di condensa.", "124", false, []string{"preventivo"}},
	{10, catena, "Ricostruire il fermo di sicurezza della maglia piatta.", "64", false, []string{"uscita"}},
	{10, pendenti, "Lucidare le montature senza immergere le pietre.", "29", false, []string{"pronta"}},
	{9, cerchi, "Coppia di orecchini spaiati in oro giallo, 3,6 g.", "166", true, []string{"valutata"}},
	{9, fede, "Ridurre la misura da 16 a 14 e riprendere la finitura opaca.", "54", false, []string{"preventivo", "approva"}},
	{8, collana, "Accorciare la collana e aggiungere un secondo punto di chiusura.", "38", false, []string{"preventivo"}},
	{7, orologio, "Ordinare il vetro piatto da 28 mm con guarnizione.", "59", false, []string{"in_attesa_materiali"}},
	{6, solitario, "Rodiare l’anello dopo la messa a misura.", "82", false, []string{"preventivo", "approva"}},
	{6, bracciale, "Ripristinare la bombatura e lucidare solo il bordo esterno.", "69", false, []string{"preventivo"}},
	{5, catena, "Controllare le saldature ai lati del moschettone.", "35", false, nil},
	{4, cronografo, "Pulire il fondello e verificare lo scatto del datario.", "55", false, []string{"uscita"}},
	{3, perle, "Controllare il filo vicino ai terminali in oro.", "26", false, nil},
	{2, pendenti, "Rinforzare le asole dei due pendenti a goccia.", "44", false, []string{"raccolta"}},
	{2, fede, "Riprendere i bordi della fede dopo il taglio di emergenza.", "75", false, []string{"raccolta"}},
	{0, collana, "Catenina sottile e medaglia, separare il pendente prima della pesata.", "", true, nil},
}

var venduto = []articolo{
	{890, orologio, "Orologio al quarzo con cinturino in pelle color cuoio", "245", "Sito", vendite.StatoEmessa, ""},
	{780, perle, "Girocollo di perle d’acqua dolce, lunghezza 42 cm", "310", "Etsy", vendite.StatoEmessa, ""},
	{97, bracciale, "Bracciale rigido ovale in argento dorato", "128", "Vinted", vendite.StatoReso, "Misura troppo stretta al polso."},
	{44, solitario, "Solitario in oro giallo con zaffiro tondo", "680", "Sito", vendite.StatoEmessa, ""},
	{21, pendenti, "Orecchini pendenti con gocce di acquamarina", "195", "eBay", vendite.StatoRimborsata, "Chiusura difettosa, coppia di ricambio esaurita."},
	{8, catena, "Bracciale a maglie ovali con moschettone", "275", "Subito", vendite.StatoAnnullata, "Ordine duplicato prima della spedizione."},
	{3, cronografo, "Cronografo da polso con quadrante blu notte", "430", "Sito", vendite.StatoEmessa, ""},
	{0, collana, "Collana sottile con pendente in pietra verde", "158", "Etsy", vendite.StatoBozza, ""},
}
