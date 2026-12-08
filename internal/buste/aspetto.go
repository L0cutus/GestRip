package buste

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/audit"
)

// I colori della barra in alto e la grandezza del logo (slice 172, ADM-06): Branding.Appearance dello standalone
// (go-baseline, branding/appearance.ex) e l'evento save_appearance di ShopLive. Tre impostazioni con le chiavi dello
// standalone (e del Flask: app_settings_bp.py), così un'installazione importata le porta già.
//   - Si salvano insieme. Un colore che non è #RRGGBB dopo il trim (o che manca, o che non è un testo) rifiuta tutto
//     il salvataggio: ErrColoriNonValidi, niente scritto. La grandezza non rifiuta mai: un intero letto per intero
//     (Integer.parse/1 senza resto, dopo il trim) portato in 24-64, altrimenti 40.
//   - Un solo audit, «branding.appearance_updated» su «branding/appearance», con le tre scelte (non sono dati di
//     persone: scelta tecnica 9 del piano T4.15), nella stessa transazione delle chiavi.
//   - Finché il titolare non sceglie non si applica niente: LeggiAspetto dà i campi vuoti per quello che non c'è. Un
//     valore salvato si legge con lo stesso controllo della scrittura, perché la tabella ha anche quello che l'import ha
//     portato e il valore finisce in uno style: quello che non è un colore o un numero si scarta, mai si ripara.

// Le chiavi di settings dello standalone.
const (
	ChiaveBarraSfondo = "navbar_bg"
	ChiaveBarraTesto  = "navbar_text"
	ChiaveBarraLogo   = "navbar_logo_size"
)

// I predefiniti della sorgente (@default_bg, @default_text, @default_size) e i limiti del cursore.
const (
	barraSfondoPredefinito = "#1a1a1a"
	barraTestoPredefinito  = "#ffffff"
	barraLogoPredefinito   = 40
	barraLogoMinimo        = 24
	barraLogoMassimo       = 64
)

// ErrColoriNonValidi è {:error, :invalid_colors}: uno dei due colori non è #RRGGBB.
var ErrColoriNonValidi = errors.New("buste: colori della barra non validi")

// reColoreBarra è ~r/\A#[0-9A-Fa-f]{6}\z/ (re.fullmatch('#[0-9A-Fa-f]{6}') della sorgente).
var reColoreBarra = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

// Aspetto è %Appearance{}: "" e 0 per quello che non c'è o non si può usare.
type Aspetto struct {
	Sfondo, Testo string
	Grandezza     int
}

// ValoriAspetto sono le scelte come le manda il modulo (form_values/1), con i predefiniti per quello che non c'è.
type ValoriAspetto struct {
	Sfondo, Testo, Grandezza string
}

// ModuloAspetto è il modulo appearance[<campo>] (i campi hanno i nomi delle chiavi): il testo di ogni campo arrivato; nil è un campo arrivato che non è un
// testo (una lista o una mappa); un campo che non c'è non è nella mappa.
type ModuloAspetto map[string]*string

// coloreBarra è color_or_nil/1: il colore dopo il trim, o "" se non è #RRGGBB.
func coloreBarra(v string) string {
	// strings.TrimSpace al posto di String.trim/1: possono differire solo su spazi Unicode rari (coordinatore, 08/12).
	v = strings.TrimSpace(v)
	if reColoreBarra.MatchString(v) {
		return v
	}
	return ""
}

// grandezzaBarra è size_or_nil/1: Integer.parse/1 per intero dopo il trim (segno ammesso), portato in 24-64; 0 se non è
// un intero. Un intero oltre i 64 bit va al suo estremo.
func grandezzaBarra(v string) int {
	v = strings.TrimSpace(v)
	cifre := strings.TrimLeft(v, "+-")
	if len(v)-len(cifre) > 1 || cifre == "" || strings.Trim(cifre, "0123456789") != "" {
		return 0
	}
	n, err := strconv.ParseInt(v, 10, 64)
	switch {
	case err != nil && strings.HasPrefix(v, "-"), err == nil && n < barraLogoMinimo:
		return barraLogoMinimo
	case err != nil, n > barraLogoMassimo:
		return barraLogoMassimo
	}
	return int(n)
}

// Colorata è tinted?/1: vero appena uno dei due colori è scelto (la barra prende allora tutti e due, l'altro dal
// predefinito).
func (a Aspetto) Colorata() bool { return a.Sfondo != "" || a.Testo != "" }

// CSS è css/1: lo style della barra, "" se non si è scelto niente. Lo sfondo direttamente (uno style vince su ogni
// classe), l'inchiostro e la grandezza come proprietà che il foglio legge, così il pannello del menu tiene i suoi
// colori. Solo valori già controllati (coloreBarra, grandezzaBarra o i predefiniti): mai testo libero.
func (a Aspetto) CSS() string {
	var parti []string
	if a.Colorata() {
		sfondo, testo := a.Sfondo, a.Testo
		if sfondo == "" {
			sfondo = barraSfondoPredefinito
		}
		if testo == "" {
			testo = barraTestoPredefinito
		}
		parti = append(parti, "background-color:"+sfondo, "--navbar-text:"+testo)
	}
	if a.Grandezza != 0 {
		parti = append(parti, "--navbar-logo-size:"+strconv.Itoa(a.Grandezza)+"px")
	}
	return strings.Join(parti, ";")
}

// ValoriModulo è form_values/1.
func (a Aspetto) ValoriModulo() ValoriAspetto {
	v := ValoriAspetto{Sfondo: a.Sfondo, Testo: a.Testo, Grandezza: strconv.Itoa(a.Grandezza)}
	if v.Sfondo == "" {
		v.Sfondo = barraSfondoPredefinito
	}
	if v.Testo == "" {
		v.Testo = barraTestoPredefinito
	}
	if a.Grandezza == 0 {
		v.Grandezza = strconv.Itoa(barraLogoPredefinito)
	}
	return v
}

// LeggiAspetto è read/0: quello che è salvato, ogni campo vuoto se manca o non si può usare.
func (b *Buste) LeggiAspetto(ctx context.Context) (Aspetto, error) {
	var a Aspetto
	for _, x := range []struct {
		chiave string
		metti  func(string)
	}{
		{ChiaveBarraSfondo, func(v string) { a.Sfondo = coloreBarra(v) }},
		{ChiaveBarraTesto, func(v string) { a.Testo = coloreBarra(v) }},
		{ChiaveBarraLogo, func(v string) { a.Grandezza = grandezzaBarra(v) }},
	} {
		v, c, err := b.impostazione(ctx, b.d.Lettura, x.chiave)
		if err != nil {
			return Aspetto{}, err
		}
		if c {
			x.metti(v)
		}
	}
	return a, nil
}

// SalvaAspetto è put/2: i due colori o ErrColoriNonValidi (niente scritto), la grandezza riportata, le tre chiavi e
// l'audit in una transazione. Un guasto del database dà l'errore del database e non lascia niente.
func (b *Buste) SalvaAspetto(ctx context.Context, m ModuloAspetto, c audit.Contesto) (Aspetto, error) {
	testo := func(campo string) string {
		if v := m[campo]; v != nil {
			return *v
		}
		return ""
	}
	a := Aspetto{Sfondo: coloreBarra(testo(ChiaveBarraSfondo)), Testo: coloreBarra(testo(ChiaveBarraTesto))}
	if a.Sfondo == "" || a.Testo == "" {
		return Aspetto{}, ErrColoriNonValidi
	}
	// typed_size/1: size_or_nil(value) || 40.
	if a.Grandezza = grandezzaBarra(testo(ChiaveBarraLogo)); a.Grandezza == 0 {
		a.Grandezza = barraLogoPredefinito
	}
	err := b.inTransazione(ctx, func(tx esecutoreLettore, ora string) error {
		for _, r := range [][2]string{{ChiaveBarraSfondo, a.Sfondo}, {ChiaveBarraTesto, a.Testo}, {ChiaveBarraLogo, strconv.Itoa(a.Grandezza)}} {
			if err := b.salvaImpostazione(ctx, tx, r[0], r[1], ora); err != nil {
				return err
			}
		}
		return b.reg.Scrivi(ctx, tx, c, "branding.appearance_updated", "branding", "appearance", "ok",
			map[string]any{"bg": a.Sfondo, "text": a.Testo, "size": a.Grandezza})
	})
	if err != nil {
		return Aspetto{}, err
	}
	return a, nil
}
