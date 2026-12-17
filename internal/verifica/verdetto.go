package verifica

import (
	"fmt"
	"time"
)

// Le soglie del verdetto del candidato (slice 205, D-208, modificabili da Stefano). Le percentuali sono intere e si
// confrontano con interi (giusti·100 contro soglia·contati): niente arrotondamenti che fanno passare 84,9%.
const (
	// SogliaTutteGiuste: schede tutte giuste almeno all'85% sul campione incorporato (D-208, modificabile da Stefano).
	SogliaTutteGiuste = 85
	// SogliaPerFile: nessun banco (B, C, D, D2) sotto il 70% di schede tutte giuste (D-208, modificabile da Stefano).
	SogliaPerFile = 70
	// SogliaPreventivo e SogliaAcconto: il campo giusto almeno al 95% (D-208, modificabili da Stefano).
	SogliaPreventivo = 95
	SogliaAcconto    = 95
	// AccontiInventatiAmmessi e BusteInventateAmmesse: nessuno (D-208, modificabili da Stefano).
	AccontiInventatiAmmessi = 0
	BusteInventateAmmesse   = 0
	// SogliaIlleggibili e SogliaRifiuti: al più l'1% dei casi (D-208, modificabili da Stefano).
	SogliaIlleggibili = 1
	SogliaRifiuti     = 1
	// TempoP90Massimo: tempo per scheda al 90° percentile (D-208, modificabile da Stefano; da rivedere con le misure
	// della 207 sul mini PC).
	TempoP90Massimo = 3 * time.Second
	// MemoriaMassima: il picco di memoria residente di llama-server (VmHWM) a fine corsa, 2 GiB (D-208, modificabile
	// da Stefano).
	MemoriaMassima int64 = 2 << 30
)

// Soglia è una riga del verdetto: che cosa, il valore misurato, la soglia e se è rispettata.
type Soglia struct {
	Lettera, Nome, Misurato, Limite string
	OK                              bool
}

// Riga è la soglia come la stampa il comando.
func (s Soglia) Riga() string {
	esito := "mancata"
	if s.OK {
		esito = "ok"
	}
	return fmt.Sprintf("  %s. %s: %s, soglia %s: %s", s.Lettera, s.Nome, s.Misurato, s.Limite, esito)
}

// Verdetto sono le soglie misurate; il candidato è promuovibile solo se tutte sono rispettate.
type Verdetto struct{ Soglie []Soglia }

// Promuovibile dice se ogni soglia è rispettata (e ce n'è almeno una).
func (v Verdetto) Promuovibile() bool {
	for _, s := range v.Soglie {
		if !s.OK {
			return false
		}
	}
	return len(v.Soglie) > 0
}

// Righe sono «Verdetto: promuovibile» o «Verdetto: non promuovibile» e una riga per soglia.
func (v Verdetto) Righe() []string {
	testa := "Verdetto: non promuovibile"
	if v.Promuovibile() {
		testa = "Verdetto: promuovibile"
	}
	righe := []string{testa}
	for _, s := range v.Soglie {
		righe = append(righe, s.Riga())
	}
	return righe
}

// almeno dice se giusti/contati è almeno percento%, con interi; nessun caso contato non basta mai.
func almeno(giusti, contati, percento int) bool { return contati > 0 && giusti*100 >= percento*contati }

// alPiu dice se n/contati è al più percento%, con interi; nessun caso contato non basta mai.
func alPiu(n, contati, percento int) bool { return contati > 0 && n*100 <= percento*contati }

// percentuale è n/contati in percento con un decimale, e il conto. Per una soglia «almeno» il decimale è troncato
// (84,97 è «84,9%»), per una «al più» arrotondato per eccesso (1,01 è «1,1%»): una soglia mancata non stampa mai il
// valore della soglia.
func percentuale(n, contati int, perEccesso bool) string {
	if contati == 0 {
		return "nessun caso"
	}
	m := n * 1000 / contati
	if perEccesso && m*contati < n*1000 {
		m++
	}
	return fmt.Sprintf("%d,%d%% (%d/%d)", m/10, m%10, n, contati)
}

// millisecondi è una durata in ms con un decimale arrotondato per eccesso (3000 ms e 1 ns è «3000,1 ms»).
func millisecondi(d time.Duration) string {
	decimi := (d + 100*time.Microsecond - 1) / (100 * time.Microsecond)
	return fmt.Sprintf("%d,%d ms", decimi/10, decimi%10)
}

// Giudica dà il verdetto D-208 sul riassunto dei soli casi incorporati del campione: file sono i banchi che devono
// esserci (B, C, D, D2), picco il VmHWM di llama-server in byte (conPicco falso: non letto, la soglia è mancata).
func Giudica(r Riassunto, file []string, picco int64, conPicco bool) Verdetto {
	var v Verdetto
	aggiungi := func(lettera, nome, misurato, limite string, ok bool) {
		v.Soglie = append(v.Soglie, Soglia{Lettera: lettera, Nome: nome, Misurato: misurato, Limite: limite, OK: ok})
	}
	aggiungi("a", "schede tutte giuste", percentuale(r.TutteGiuste, r.Casi, false), fmt.Sprintf("almeno %d%%", SogliaTutteGiuste),
		almeno(r.TutteGiuste, r.Casi, SogliaTutteGiuste))
	for _, f := range file {
		c := r.PerFile[f]
		aggiungi("b", "schede tutte giuste in "+f, percentuale(c.Giusti, c.Contati, false), fmt.Sprintf("almeno %d%%", SogliaPerFile),
			almeno(c.Giusti, c.Contati, SogliaPerFile))
	}
	for _, c := range []struct {
		campo  string
		soglia int
	}{{"preventivo", SogliaPreventivo}, {"acconto", SogliaAcconto}} {
		n := r.PerCampo[c.campo]
		aggiungi("c", c.campo+" giusto", percentuale(n.Giusti, n.Contati, false), fmt.Sprintf("almeno %d%%", c.soglia),
			almeno(n.Giusti, n.Contati, c.soglia))
	}
	aggiungi("d", "acconti inventati", fmt.Sprint(r.AccontiInventati), fmt.Sprintf("al più %d", AccontiInventatiAmmessi),
		r.AccontiInventati <= AccontiInventatiAmmessi)
	aggiungi("d", "buste inventate", fmt.Sprint(r.BusteInventate), fmt.Sprintf("al più %d", BusteInventateAmmesse),
		r.BusteInventate <= BusteInventateAmmesse)
	rifiuti := 0
	for _, n := range r.Rifiutati {
		rifiuti += n
	}
	aggiungi("e", "risposte illeggibili", percentuale(r.Illeggibili, r.Casi, true), fmt.Sprintf("al più %d%%", SogliaIlleggibili),
		alPiu(r.Illeggibili, r.Casi, SogliaIlleggibili))
	aggiungi("e", "rifiuti", percentuale(rifiuti, r.Casi, true), fmt.Sprintf("al più %d%%", SogliaRifiuti),
		alPiu(rifiuti, r.Casi, SogliaRifiuti))
	aggiungi("f", "tempo per scheda p90", millisecondi(r.P90),
		fmt.Sprintf("al più %d ms", TempoP90Massimo.Milliseconds()), r.Casi > 0 && r.P90 <= TempoP90Massimo)
	misurato := "non letto"
	if conPicco {
		misurato = mibPerEccesso(picco)
	}
	aggiungi("g", "memoria di llama-server a fine corsa (VmHWM)", misurato, fmt.Sprintf("al più %d MiB", MemoriaMassima>>20),
		conPicco && picco <= MemoriaMassima)
	return v
}

// mibPerEccesso è una dimensione in MiB con un decimale arrotondato per eccesso, come il p90 (2 GiB e 1 KiB è
// «2048,1 MiB»): mai una stima per difetto.
func mibPerEccesso(b int64) string {
	decimi := (b*10 + 1<<20 - 1) >> 20
	return fmt.Sprintf("%d,%d MiB", decimi/10, decimi%10)
}
