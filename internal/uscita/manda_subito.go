package uscita

import "context"

// esitoRifiutato è l'esito di send_on/2 di PasswordRecovery per ogni errore che non è «not_configured».
const esitoRifiutato = "refused"

// MandaSubitoAlNegozio è destination_for_shop/1 con deliver_now/2 di Outgoing (go-baseline): un messaggio al negozio
// (la chat del bot del negozio per Telegram, il mittente dell'SMTP del negozio per l'email) consegnato adesso dal
// provider del canale e **mai scritto nella coda**, così un link della password dimenticata (slice 174,
// accounts.ConsegnaSubito) non resta salvato in chiaro. oggetto vale solo per l'email ("" nessuno).
//
// Passa da Consegna, con l'interruttore della D-03: un canale spento è come non configurato (D-166). Un canale senza
// provider (la copia isolata di un ripristino, D-118) o sconosciuto, o senza una configurazione usabile, dà
// «not_configured» senza richieste. Dà "" se il provider l'ha preso, altrimenti «not_configured» o «refused» (send_on/2):
// mai le parole del provider né un errore, che potrebbero ripetere il testo; un panico del provider costa «refused» e
// nel registro del processo solo il canale (provaCon).
func (c *Coda) MandaSubitoAlNegozio(ctx context.Context, canale, oggetto, testo string) string {
	p, ok := c.provider[canale]
	if !ok {
		return erroreNonConfigurato
	}
	var indirizzo string
	switch canale {
	case CanaleTelegram:
		cfg, err := LeggiTelegram(ctx, c.d.Lettura)
		if err != nil {
			return esitoRifiutato
		}
		if !cfg.Usabile() {
			return erroreNonConfigurato
		}
		indirizzo = cfg.Chat
	case CanaleEmail:
		cfg, err := LeggiSMTP(ctx, c.d.Lettura)
		if err != nil {
			return esitoRifiutato
		}
		if !cfg.Usabile() {
			return erroreNonConfigurato
		}
		indirizzo = cfg.Mittente
	default:
		return erroreNonConfigurato
	}
	m := Messaggio{Canale: canale, Destinatario: "shop", Indirizzo: indirizzo, Testo: testo}
	if oggetto != "" {
		m.Oggetto = &oggetto
	}
	// Come una riga del giro: l'interruttore non cambia a metà di un invio.
	c.aMano.Lock()
	defer c.aMano.Unlock()
	switch _, errore := c.provaCon(ctx, m, p, p.Consegna); errore {
	case "":
		return ""
	case erroreNonConfigurato:
		return erroreNonConfigurato
	default:
		return esitoRifiutato
	}
}
