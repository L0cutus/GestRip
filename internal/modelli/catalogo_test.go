package modelli

import (
	"errors"
	"strings"
	"testing"
)

const impronta0 = "0000000000000000000000000000000000000000000000000000000000000000"

// catalogoCon è un catalogo con una voce valida in JSON, con i campi cambiati (chiave → valore JSON
// già scritto; «-» toglie il campo).
func catalogoCon(cambi map[string]string) string {
	campi := map[string]string{
		"nome": `"prova-0.5b"`, "file": `"prova-0.5b.gguf"`, "url": `"https://esempio.invalid/prova.gguf"`,
		"dimensione": `1234`, "sha256": `"` + impronta0 + `"`, "licenza": `"Apache-2.0"`,
	}
	for k, v := range cambi {
		campi[k] = v
	}
	var b strings.Builder
	b.WriteString(`{"versione": 1, "modelli": [{`)
	primo := true
	for _, k := range []string{"nome", "file", "url", "dimensione", "sha256", "licenza", "extra"} {
		v, ok := campi[k]
		if !ok || v == "-" {
			continue
		}
		if !primo {
			b.WriteString(",")
		}
		primo = false
		b.WriteString(`"` + k + `": ` + v)
	}
	b.WriteString(`}]}`)
	return b.String()
}

// Il catalogo del repo (nel binario) si legge ed è valido; oggi è vuoto: il modello della v1 si
// sceglie con la 205 e la 207 (D-198), e nel repo non ci sono ancora indirizzo e impronta verificati.
func TestCatalogoDelRepo(t *testing.T) {
	c, err := DelRepo()
	if err != nil {
		t.Fatal(err)
	}
	if c.Versione != VersioneCatalogo {
		t.Errorf("versione %d", c.Versione)
	}
	for _, v := range c.Modelli {
		if err := v.Controlla(); err != nil {
			t.Error(err)
		}
	}
}

// Una voce valida si legge e si trova per nome.
func TestCatalogoValido(t *testing.T) {
	c, err := Leggi(strings.NewReader(catalogoCon(nil)))
	if err != nil {
		t.Fatal(err)
	}
	v, ok := c.Cerca("prova-0.5b")
	if !ok || v.Dimensione != 1234 || v.File != "prova-0.5b.gguf" || v.Licenza != "Apache-2.0" {
		t.Errorf("voce: %+v %v", v, ok)
	}
	if _, ok := c.Cerca("altro"); ok {
		t.Error("trovato un nome che non c'è")
	}
	if c, err := Leggi(strings.NewReader(`{"versione":1}`)); err != nil || len(c.Modelli) != 0 {
		t.Errorf("catalogo senza modelli: %v %v", c, err)
	}
}

// Ogni voce malformata fa rifiutare il catalogo intero, con un messaggio che dice il campo.
func TestCatalogoMalformato(t *testing.T) {
	casi := []struct {
		nome, testo, dice string
	}{
		{"nome vuoto", catalogoCon(map[string]string{"nome": `""`}), "nome"},
		{"nome maiuscolo", catalogoCon(map[string]string{"nome": `"Prova"`}), "nome"},
		{"nome con barra", catalogoCon(map[string]string{"nome": `"a/b"`}), "nome"},
		{"file con cartella", catalogoCon(map[string]string{"file": `"../x.gguf"`}), "file"},
		{"file nascosto", catalogoCon(map[string]string{"file": `".x.gguf"`}), "file"},
		{"file parziale", catalogoCon(map[string]string{"file": `"x.gguf.parziale"`}), "file"},
		{"http", catalogoCon(map[string]string{"url": `"http://esempio.invalid/x"`}), "https"},
		{"ftp", catalogoCon(map[string]string{"url": `"ftp://esempio.invalid/x"`}), "https"},
		{"senza host", catalogoCon(map[string]string{"url": `"https:///x"`}), "host"},
		{"credenziali", catalogoCon(map[string]string{"url": `"https://u:p@esempio.invalid/x"`}), "utente"},
		{"frammento", catalogoCon(map[string]string{"url": `"https://esempio.invalid/x#y"`}), "frammento"},
		{"frammento vuoto", catalogoCon(map[string]string{"url": `"https://esempio.invalid/x#"`}), "frammento"},
		{"url illeggibile", catalogoCon(map[string]string{"url": `"https://esempio.invalid/%zz"`}), "illeggibile"},
		{"dimensione zero", catalogoCon(map[string]string{"dimensione": `0`}), "dimensione"},
		{"dimensione negativa", catalogoCon(map[string]string{"dimensione": `-5`}), "dimensione"},
		{"dimensione enorme", catalogoCon(map[string]string{"dimensione": `2000000000000`}), "dimensione"},
		{"dimensione decimale", catalogoCon(map[string]string{"dimensione": `1.5`}), "JSON"},
		{"sha corta", catalogoCon(map[string]string{"sha256": `"abc"`}), "sha256"},
		{"sha maiuscola", catalogoCon(map[string]string{"sha256": `"` + strings.Repeat("A", 64) + `"`}), "sha256"},
		{"sha non esadecimale", catalogoCon(map[string]string{"sha256": `"` + strings.Repeat("g", 64) + `"`}), "sha256"},
		{"licenza vuota", catalogoCon(map[string]string{"licenza": `"  "`}), "licenza"},
		{"licenza mancante", catalogoCon(map[string]string{"licenza": "-"}), "licenza"},
		{"licenza su due righe", catalogoCon(map[string]string{"licenza": `"MIT\nx"`}), "licenza"},
		{"campo sconosciuto", catalogoCon(map[string]string{"extra": `1`}), "JSON"},
		{"versione 2", `{"versione": 2, "modelli": []}`, "versione"},
		{"versione mancante", `{"modelli": []}`, "versione"},
		{"testo dopo", `{"versione": 1} {}`, "testo in più"},
		{"non JSON", `nome=prova`, "JSON"},
		{"vuoto", ``, "JSON"},
		{"troppo grande", `{"versione": 1, "modelli": [], "x": "` + strings.Repeat("a", 1<<20) + `"}`, "troppo grande"},
	}
	for _, c := range casi {
		t.Run(c.nome, func(t *testing.T) {
			_, err := Leggi(strings.NewReader(c.testo))
			if !errors.Is(err, ErrCatalogo) || !strings.Contains(err.Error(), c.dice) {
				t.Errorf("errore %v, voluto ErrCatalogo con %q", err, c.dice)
			}
		})
	}
	doppio := strings.Replace(catalogoCon(nil), `}]}`, `}, `+strings.TrimSuffix(strings.TrimPrefix(catalogoCon(map[string]string{"file": `"altro.gguf"`}), `{"versione": 1, "modelli": [`), `]}`)+`]}`, 1)
	if _, err := Leggi(strings.NewReader(doppio)); !errors.Is(err, ErrCatalogo) || !strings.Contains(err.Error(), "nome") {
		t.Errorf("nome doppio: %v", err)
	}
	doppioFile := strings.Replace(catalogoCon(nil), `}]}`, `}, `+strings.TrimSuffix(strings.TrimPrefix(catalogoCon(map[string]string{"nome": `"altro"`}), `{"versione": 1, "modelli": [`), `]}`)+`]}`, 1)
	if _, err := Leggi(strings.NewReader(doppioFile)); !errors.Is(err, ErrCatalogo) || !strings.Contains(err.Error(), "file") {
		t.Errorf("file doppio: %v", err)
	}
}
