package web

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// La guardia della D-253 (slice 257): in internal/web una lettura non riuscita passa da letturaNonRiuscita, che sa se il
// browser ha solo cambiato pagina; una riga ERROR scritta direttamente la farebbe sembrare un guasto. Il controllo legge i
// sorgenti, senza i tipi. Una riga ERROR è di una lettura se vale almeno una di queste:
//   - messaggio: il testo parla di una lettura («non letto», «non riletta», «non contati», «apertura … non registrata»);
//   - GET: la funzione si raggiunge da una rotta GET, seguendo i nomi delle funzioni del pacchetto, e la riga non sta nel
//     ramo «f.x == nil» di una dipendenza che manca, dove non si è letto niente;
//   - metodo: l'errore viene da un metodo che altrove finisce in letturaNonRiuscita, o che si chiama come una lettura
//     (prefissiDiLettura).
//
// Non vede: una lettura in una funzione raggiunta solo da POST (o da nessuna rotta) con un messaggio diverso da questi e un
// metodo mai usato da letturaNonRiuscita né chiamato come una lettura; una riga ERROR scritta da un altro pacchetto, o da
// un aiuto che riceve il livello in una variabile; una lettura il cui errore non finisce in nessun registro; una scrittura
// passata per sbaglio da letturaNonRiuscita (quello lo provano i test di comportamento).

// lettureErrore sono le righe ERROR che la guardia prende per letture e che restano ERROR, con il motivo. Ognuna vale per
// una riga sola (dove il messaggio è una variabile vale il suo nome): due righe uguali nella stessa funzione, o nessuna, fanno cadere il test.
var lettureErrore = []struct{ file, funzione, messaggio, motivo string }{
	{"avvisi.go", "apriAvviso", "stato di Telegram non letto per il popup",
		"l'errore è già perso: ApriAvviso dà solo il segno TelegramNonLetto"},
	{"backup.go", "avviaLettura", "stato dei backup non letto",
		"lettura condivisa e staccata dalla richiesta (context.WithoutCancel): un annullamento non può venire dal browser"},
	{"backup_remoto.go", "datiCopiaRemota", "chiave della copia remota non letta",
		"ChiavePubblica legge un file senza contesto: il browser non la può annullare"},
	{"consegne.go", "paginaConsegne", "consegne vuote non pulite",
		"è una scrittura: la pulizia delle consegne vuote"},
	{"dettato.go", "estraiDettato", "dettato: estrazione non riuscita",
		"non è una lettura: l'estrazione chiama il modello e registra; l'annullamento è già escluso lì"},
	{"email_cliente.go", "esitoConferma", "conferma dell'email non letta",
		"la riga è comune al GET che controlla e al POST che conferma, che scrive"},
	{"emergenza_documenti.go", "pacchettoEmergenza", "pacchetto d'emergenza impossibile",
		"non legge: unisce il CSV al PDF già fatto, senza contesto"},
	{"emergenza_documenti.go", "stampaEmergenza", "documento d'emergenza non generato",
		"non legge: genera il PDF, senza contesto"},
	{"lotti.go", "paginaLotti", "lotti vuoti non puliti",
		"è una scrittura: la pulizia dei lotti vuoti"},
	{"portale_privacy.go", "privacy", "QR dell'informativa non fatto",
		"non legge: disegna il QR, senza contesto"},
	{"ricevuta.go", "inviaPDF", "messaggio",
		"solo per /labels.pdf (scrive), che salva il contatore delle etichette"},
	{"scheda.go", "paginaScheda", "busta con una data illeggibile",
		"non legge: è un dato guasto della busta già letta"},
	{"telegram_cliente.go", "esitoIscrizioneTelegram", "link Telegram non emesso",
		"è una scrittura: il token del collegamento a Telegram"},
	{"telegram_cliente.go", "linkTelegramWhatsApp", "link Telegram non risolto",
		"è una scrittura: il GET emette il token del collegamento a Telegram"},
}

var (
	messaggioDiLettura = regexp.MustCompile(`\bnon (ri)?(lett[oaie]|contat[oaie])\b|\b(lettur[ae]|apertur[ae]|anteprim[ae])\b.*\bnon registrat[oaie]\b`)
	prefissiDiLettura  = []string{"Leggi", "Elenco", "Conta", "Cerca", "Pagina", "Dettaglio", "Riquadro"}
)

// rigaErrore è una riga ERROR del pacchetto; perche sono i modi in cui si riconosce come lettura, vuoto se non lo è.
type rigaErrore struct {
	file, funzione, messaggio string
	pos                       token.Position
	perche                    []string
}

// costanti sono le costanti e le variabili di testo del pacchetto, per leggere i pattern delle rotte.
type costanti map[string]ast.Expr

// testo è il valore di e se è un testo che si legge dal codice; di una somma basta l'inizio, che per una rotta è il metodo.
func (c costanti) testo(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.BasicLit:
		s, _ := strconv.Unquote(x.Value)
		return s
	case *ast.ParenExpr:
		return c.testo(x.X)
	case *ast.BinaryExpr:
		return c.testo(x.X) + c.testo(x.Y)
	case *ast.Ident:
		if v, ok := c[x.Name]; ok {
			return c.testo(v)
		}
	}
	return ""
}

// codice è n come lo scrive gofmt, su una riga.
func codice(n ast.Node) string {
	var b bytes.Buffer
	_ = printer.Fprint(&b, token.NewFileSet(), n)
	return strings.Join(strings.Fields(b.String()), " ")
}

// messaggioErrore dà il messaggio di c se c scrive una riga ERROR: Error, ErrorContext, e Log e LogAttrs con LevelError, su
// qualunque registro (anche With(…) o una variabile). http.Error e il metodo Error() degli errori non c'entrano.
func messaggioErrore(c *ast.CallExpr) (ast.Expr, bool) {
	s, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	if x, ok := s.X.(*ast.Ident); ok && x.Name == "http" {
		return nil, false
	}
	switch {
	case s.Sel.Name == "Error" && len(c.Args) > 0:
		return c.Args[0], true
	case s.Sel.Name == "ErrorContext" && len(c.Args) > 1:
		return c.Args[1], true
	case (s.Sel.Name == "Log" || s.Sel.Name == "LogAttrs") && len(c.Args) > 2 && strings.HasSuffix(codice(c.Args[1]), "LevelError"):
		return c.Args[2], true
	}
	return nil, false
}

// origine è il metodo da cui viene l'errore di una riga in pos: l'ultima chiamata assegnata a una variabile err… ancora
// visibile lì. pila sono i nodi intorno alla riga, dal più esterno.
func origine(pila []ast.Node, pos token.Pos) string {
	var ultima *ast.AssignStmt
	guarda := func(s ast.Stmt) {
		a, ok := s.(*ast.AssignStmt)
		if !ok || a.Pos() >= pos {
			return
		}
		if id, ok := a.Lhs[len(a.Lhs)-1].(*ast.Ident); ok && strings.HasPrefix(id.Name, "err") && (ultima == nil || a.Pos() > ultima.Pos()) {
			ultima = a
		}
	}
	for _, n := range pila {
		switch x := n.(type) {
		case *ast.BlockStmt:
			for _, s := range x.List {
				guarda(s)
				if i, ok := s.(*ast.IfStmt); ok && i.End() <= pos { // «if ok { x, err = … }» prima del controllo
					ast.Inspect(i, func(n ast.Node) bool {
						if a, ok := n.(*ast.AssignStmt); ok && a.Tok == token.ASSIGN {
							guarda(a)
						}
						return true
					})
				}
			}
		case *ast.CaseClause:
			for _, s := range x.Body {
				guarda(s)
			}
		case *ast.IfStmt:
			guarda(x.Init)
		case *ast.SwitchStmt:
			guarda(x.Init)
		}
	}
	if ultima == nil {
		return ""
	}
	if c, ok := ultima.Rhs[0].(*ast.CallExpr); ok {
		if s, ok := c.Fun.(*ast.SelectorExpr); ok {
			return codice(s)
		}
	}
	return ""
}

// senzaDipendenza dice se la riga più interna di pila sta nel ramo di un «f.x == nil».
func senzaDipendenza(pila []ast.Node) bool {
	for i := len(pila) - 1; i >= 0; i-- {
		if s, ok := pila[i].(*ast.IfStmt); ok {
			b, ok := s.Cond.(*ast.BinaryExpr)
			return ok && b.Op == token.EQL && strings.HasPrefix(codice(b.X), "f.") && codice(b.Y) == "nil"
		}
	}
	return false
}

// righeErrore dà le righe ERROR dei sorgenti, con il modo in cui si riconoscono come letture.
func righeErrore(fset *token.FileSet, sorgenti []*ast.File) []rigaErrore {
	testi, funzioni := costanti{}, map[string][]*ast.FuncDecl{}
	for _, f := range sorgenti {
		for _, d := range f.Decls {
			switch x := d.(type) {
			case *ast.FuncDecl:
				nome := x.Name.Name
				if x.Recv != nil {
					nome = "." + nome // un metodo e una funzione, o una variabile, possono chiamarsi uguale
				}
				funzioni[nome] = append(funzioni[nome], x)
			case *ast.GenDecl:
				for _, s := range x.Specs {
					if v, ok := s.(*ast.ValueSpec); ok && len(v.Names) == len(v.Values) {
						for i, n := range v.Names {
							testi[n.Name] = v.Values[i]
						}
					}
				}
			}
		}
	}
	// rotta dà il pattern se n registra una rotta: una chiamata con il mux, il pattern e il gestore.
	rotta := func(n ast.Node) string {
		if c, ok := n.(*ast.CallExpr); ok && len(c.Args) > 2 {
			for _, a := range c.Args {
				if s := testi.testo(a); strings.HasPrefix(s, "GET ") || strings.HasPrefix(s, "POST ") {
					return s
				}
			}
		}
		return ""
	}
	registraRotte := func(d *ast.FuncDecl) (si bool) {
		ast.Inspect(d, func(n ast.Node) bool {
			si = si || rotta(n) != ""
			return !si
		})
		return si
	}
	// Le funzioni che una rotta GET raggiunge: quelle nominate dove si registra e poi, a catena, quelle nominate dentro. Non
	// si passa da chi registra le rotte, che le nomina tutte.
	daGET := map[string]bool{}
	var raggiungi func(ast.Node)
	segui := func(nome string) {
		if len(funzioni[nome]) == 0 || daGET[nome] {
			return
		}
		daGET[nome] = true
		for _, d := range funzioni[nome] {
			if d.Body != nil && !registraRotte(d) {
				raggiungi(d.Body)
			}
		}
	}
	raggiungi = func(n ast.Node) {
		ast.Inspect(n, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.KeyValueExpr:
				if _, ok := x.Key.(*ast.Ident); ok { // il campo di una struct può chiamarsi come una funzione
					raggiungi(x.Value)
					return false
				}
			case *ast.SelectorExpr:
				if _, ok := x.X.(*ast.Ident); ok { // f.buste.Scheda non è un metodo della faccia
					segui("." + x.Sel.Name)
				}
				raggiungi(x.X)
				return false
			case *ast.Ident:
				segui(x.Name)
			}
			return true
		})
	}
	for _, f := range sorgenti {
		ast.Inspect(f, func(n ast.Node) bool {
			if strings.HasPrefix(rotta(n), "GET ") {
				raggiungi(n)
			}
			return true
		})
	}
	// Ogni chiamata del pacchetto con i nodi che ha intorno.
	perOgniChiamata := func(fai func(file, funzione string, get bool, pila []ast.Node, c *ast.CallExpr)) {
		for _, f := range sorgenti {
			file := filepath.Base(fset.Position(f.Pos()).Filename)
			for _, d := range f.Decls {
				funzione, get := "", false
				if x, ok := d.(*ast.FuncDecl); ok {
					funzione = x.Name.Name
					get = daGET[funzione] && x.Recv == nil || daGET["."+funzione] && x.Recv != nil
				}
				var pila []ast.Node
				ast.Inspect(d, func(n ast.Node) bool {
					if n == nil {
						pila = pila[:len(pila)-1]
						return true
					}
					pila = append(pila, n)
					if c, ok := n.(*ast.CallExpr); ok {
						fai(file, funzione, get, pila, c)
					}
					return true
				})
			}
		}
	}
	metodi := map[string]bool{}
	perOgniChiamata(func(_, _ string, _ bool, pila []ast.Node, c *ast.CallExpr) {
		if s, ok := c.Fun.(*ast.SelectorExpr); ok && s.Sel.Name == "letturaNonRiuscita" {
			if o := origine(pila, c.Pos()); o != "" {
				metodi[o] = true
			}
		}
	})
	var righe []rigaErrore
	perOgniChiamata(func(file, funzione string, get bool, pila []ast.Node, c *ast.CallExpr) {
		m, ok := messaggioErrore(c)
		if !ok || funzione == "letturaNonRiuscita" {
			return
		}
		r := rigaErrore{file: file, funzione: funzione, messaggio: codice(m), pos: fset.Position(c.Pos())}
		if l, ok := m.(*ast.BasicLit); ok {
			r.messaggio = testi.testo(l)
		}
		if messaggioDiLettura.MatchString(r.messaggio) || messaggioDiLettura.MatchString(testi.testo(m)) {
			r.perche = append(r.perche, "il messaggio parla di una lettura")
		}
		if get && !senzaDipendenza(pila) {
			r.perche = append(r.perche, "la funzione si raggiunge da una rotta GET")
		}
		if o := origine(pila, c.Pos()); o != "" {
			nome := o[strings.LastIndex(o, ".")+1:]
			if metodi[o] || slices.ContainsFunc(prefissiDiLettura, func(p string) bool { return strings.HasPrefix(nome, p) }) {
				r.perche = append(r.perche, "l'errore viene da "+o+", una lettura")
			}
		}
		righe = append(righe, r)
	})
	return righe
}

// inventario: ACC-19
// Nessuna lettura di internal/web scrive da sé la riga ERROR, tranne quelle di lettureErrore; e ogni eccezione corrisponde
// ancora a una riga.
func TestLettureSenzaRigaErroreDiretta(t *testing.T) {
	nomi, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var sorgenti []*ast.File
	for _, nome := range nomi {
		if strings.HasSuffix(nome, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, nome, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		sorgenti = append(sorgenti, f)
	}
	righe := righeErrore(fset, sorgenti)
	if len(sorgenti) < 60 || len(righe) < 100 {
		t.Fatalf("letti %d sorgenti con %d righe ERROR: il controllo non sta guardando il pacchetto", len(sorgenti), len(righe))
	}
	usate := make([]int, len(lettureErrore))
	for _, r := range righe {
		if len(r.perche) == 0 {
			continue
		}
		i := slices.IndexFunc(lettureErrore, func(e struct{ file, funzione, messaggio, motivo string }) bool {
			return e.file == r.file && e.funzione == r.funzione && e.messaggio == r.messaggio
		})
		if i < 0 {
			t.Errorf("%s: %s scrive da sé la riga ERROR «%s» per una lettura (%s): usa letturaNonRiuscita, o mettila in lettureErrore con il motivo",
				r.pos, r.funzione, r.messaggio, strings.Join(r.perche, "; "))
			continue
		}
		usate[i]++
	}
	for i, e := range lettureErrore {
		if usate[i] != 1 {
			t.Errorf("l'eccezione %s, %s, «%s» corrisponde a %d righe invece di una", e.file, e.funzione, e.messaggio, usate[i])
		}
		if e.motivo == "" {
			t.Errorf("l'eccezione %s, %s, «%s» non ha il motivo", e.file, e.funzione, e.messaggio)
		}
	}
}

// Il controllo stesso, su un sorgente inventato: ogni modo di riconoscere una lettura, ogni modo di scrivere la riga, e
// quello che deve lasciar stare.
func TestGuardiaDelleLettureVede(t *testing.T) {
	const sorgente = `package web
const rottaProva = "GET /prova"
func registra(mux int) { f.rotta(mux, rottaProva, f.pagina); f.rotta(mux, "GET "+altra, f.pagina2); f.rotta(mux, "POST /prova", f.scrivi) }
func (f *facciaWeb) pagina(w W, r R) { %s }
func (f *facciaWeb) pagina2(w W, r R) { aiuto() }
func aiuto() { %s }
func (f *facciaWeb) scrivi(w W, r R) { %s }
func (f *facciaWeb) altraLettura(w W, r R) {
	x, err := f.buste.Riga(1)
	if err != nil { f.letturaNonRiuscita(r, "x", "tipo", err) }
}`
	for _, c := range []struct {
		nome, pagina, aiuto, scrivi string
		vista                       bool
	}{
		{"GET diretta", `f.registro.Error("guasto")`, "", "", true},
		{"GET con ErrorContext", `f.registro.ErrorContext(ctx, "guasto")`, "", "", true},
		{"GET con Log", `f.registro.Log(ctx, slog.LevelError, "guasto")`, "", "", true},
		{"GET con With", `f.registro.With("a", 1).Error("guasto")`, "", "", true},
		{"GET con un registro in una variabile", `l := f.registro; l.Error("guasto")`, "", "", true},
		{"GET dentro una funzione anonima", `func() { f.registro.Error("guasto") }()`, "", "", true},
		{"GET attraverso un aiuto", "", `f.registro.Error("guasto")`, "", true},
		{"POST con un messaggio di lettura", "", "", `f.registro.Error("busta non riletta")`, true},
		{"POST con il messaggio composto", "", "", `f.registro.Error(cosa + " non letta")`, true},
		{"POST con un'apertura", "", "", `f.registro.Error("apertura della busta non registrata")`, true},
		{"POST con un metodo già di lettura", "", "", `x, err := f.buste.Riga(2); if err != nil { f.registro.Error("guasto") }`, true},
		{"POST con un nome di lettura", "", "", `if _, err := f.buste.LeggiNuova(2); err != nil { f.registro.Error("guasto") }`, true},
		{"GET senza la dipendenza", `if f.vendite == nil { f.registro.Error("guasto") }`, "", "", false},
		{"GET con http.Error e il testo di un errore", `http.Error(w, err.Error(), 500); f.registro.Warn("guasto")`, "", "", false},
		{"POST che scrive", "", "", `_, err := f.buste.Riga(2); if err == nil { return }; err = f.buste.Salva(2); if err != nil { f.registro.Error("busta non salvata") }`, false},
		{"POST che scrive dopo una lettura in un altro blocco", "", "", `err := f.buste.Salva(2); if err == nil { _, err := f.buste.Riga(2); _ = err }; f.registro.Error("busta non salvata")`, false},
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "prova.go", fmt.Sprintf(sorgente, c.pagina, c.aiuto, c.scrivi), 0)
		if err != nil {
			t.Fatal(err)
		}
		vista := false
		for _, r := range righeErrore(fset, []*ast.File{f}) {
			vista = vista || len(r.perche) > 0
		}
		if vista != c.vista {
			t.Errorf("%s: vista %v", c.nome, vista)
		}
	}
}
