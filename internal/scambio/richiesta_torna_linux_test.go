package scambio

import (
	"errors"
	"strings"
	"testing"
)

// La richiesta del torna-indietro (slice 214, D-224): formato 1 con il campo nuovo «tipo» e l'id dell'aggiornamento di
// riferimento, senza sorgente. Una richiesta senza tipo resta quella della 211b, byte per byte.

const idRiferimento = "ffeeddccbbaa99887766554433221100"

const richiestaTorna = `{"formato":1,"tipo":"torna-indietro","id":"00112233445566778899aabbccddeeff","versione":"1.0.0","riferimento":"` +
	idRiferimento + `"}`

func TestRichiestaTornaIndietro(t *testing.T) {
	r, err := DecodificaRichiesta([]byte(richiestaTorna + "\n"))
	want := Richiesta{Tipo: TipoTornaIndietro, Id: idDiProva, Versione: "1.0.0", Riferimento: idRiferimento}
	if err != nil || r != want {
		t.Fatalf("%+v %v", r, err)
	}
	b, err := CodificaRichiesta(r)
	if err != nil || string(b) != richiestaTorna+"\n" {
		t.Fatalf("%s %v", b, err)
	}
	// Senza tipo: identica a oggi, byte per byte.
	b, err = CodificaRichiesta(Richiesta{Id: idDiProva, Versione: "1.3.0", Sorgente: "/var/lib/gestrip/scambio/pacchetto"})
	if err != nil || string(b) != richiestaBuona+"\n" {
		t.Fatalf("%s %v", b, err)
	}
	for nome, r := range map[string]Richiesta{
		"torna con sorgente":            {Tipo: TipoTornaIndietro, Id: idDiProva, Versione: "1.0.0", Riferimento: idRiferimento, Sorgente: "/a"},
		"torna senza riferimento":       {Tipo: TipoTornaIndietro, Id: idDiProva, Versione: "1.0.0"},
		"torna con riferimento = id":    {Tipo: TipoTornaIndietro, Id: idDiProva, Versione: "1.0.0", Riferimento: idDiProva},
		"aggiornamento con riferimento": {Id: idDiProva, Versione: "1.3.0", Sorgente: "/a", Riferimento: idRiferimento},
		"tipo sconosciuto":              {Tipo: "ritorno", Id: idDiProva, Versione: "1.0.0", Riferimento: idRiferimento},
	} {
		if _, err := CodificaRichiesta(r); err == nil {
			t.Errorf("%s: codificata", nome)
		}
	}
	sost := func(da, a string) string { return strings.Replace(richiestaTorna, da, a, 1) }
	casi := map[string]string{
		"tipo sconosciuto":             sost(`"torna-indietro"`, `"ritorno"`),
		"tipo aggiornamento esplicito": sost(`"torna-indietro"`, `"aggiornamento"`),
		"tipo maiuscolo":               sost(`"torna-indietro"`, `"Torna-Indietro"`),
		"tipo null":                    sost(`"torna-indietro"`, `null`),
		"tipo ripetuto":                sost(`"tipo":"torna-indietro",`, `"tipo":"torna-indietro","tipo":"torna-indietro",`),
		"campo in più":                 sost(`"formato":1,`, `"formato":1,"dati":"x",`),
		"sorgente in più":              sost(`"formato":1,`, `"formato":1,"sorgente":"/a",`),
		"riferimento mancante":         sost(`,"riferimento":"`+idRiferimento+`"`, ``),
		"riferimento null":             sost(`"`+idRiferimento+`"`, `null`),
		"riferimento non valido":       sost(idRiferimento, "xyz"),
		"riferimento uguale all'id":    sost(idRiferimento, idDiProva),
		"aggiornamento con riferimento": strings.Replace(richiestaBuona, `"formato":1,`,
			`"formato":1,"riferimento":"`+idRiferimento+`",`, 1),
		"troppo grande": richiestaTorna + strings.Repeat(" ", DimensioneMassimaRichiesta),
	}
	for nome, c := range casi {
		t.Run(nome, func(t *testing.T) {
			if _, err := DecodificaRichiesta([]byte(c)); !errors.Is(err, ErrRichiestaIlleggibile) {
				t.Fatalf("attesa illeggibile, avuto %v", err)
			}
		})
	}
}
