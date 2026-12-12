# 191 — Manuale: capitolo 07 «Messaggi»

- **Decisione:** via **C-28** dell'Orchestratore (Stefano, 12/12/2026: «si procedi»; impronta `8e277f0`): quattro slice
  di solo manuale 191–194, divisione proposta dal porting e approvata dal coordinatore. Prima delle quattro. Il capitolo
  del registro di emergenza (190) aspetta la 184.
- **Voci:** nessuna voce cambia stato. Nessuna D nuova (ultima D usata: D-187).
- **Modelli:** scrittore Opus (~284k token / ~35 min, correzioni comprese); revisione Opus in sola lettura (~235k / ~5
  min). LSP: nessuna chiamata (grep e lettura dei file). Niente codice, niente banco.

## Cosa cambia

- `docs/manuale/07-messaggi.md` (nuovo): chi può fare cosa; pagina del cliente (link, stati del link, cosa vede il
  cliente, preventivo, conversazione, campanella, anteprima); avviso su WhatsApp (riquadro, avviso di ritiro una volta
  sola, «Salva e avverti», «✅ Valutata» dal QR, invii registrati); testi dei messaggi; avviso email al cliente; Telegram
  per il cliente e per il negozio; provider di invio (posta, Telegram, coda uscente: accensione rifiutata con messaggi
  fermi in coda); promemoria automatici. Video 3, 4 e 5 collegati; niente figure (arrivano con la 194).
- `docs/manuale/00-sommario.md`: il 7 diventa un link. `docs/manuale/99-glossario.md`: 16 termini nuovi (Anteprima
  cliente, Bot del negozio, Campanella, Canale di invio, Chat del negozio, Coda uscente, Conversazione, Indirizzo
  pubblico, Invii registrati, Link del cliente, Notifiche Telegram, Pagina del cliente, Promemoria, Provider di invio,
  Segnaposto, Testi dei messaggi).
- `docs/manuale/da-scrivere.md`: tolte le sezioni 061–065/074c, 066–068, 069–069c, 070/070b, 071–075, 094–098 e le
  righe «07» delle oreficerie; righe tecniche spostate in «Non per il manuale» col motivo; resta la riga
  dell'informativa (D-168).
- Rimandi: `06-ricerca-e-qr.md` («✅ Valutata» ora mostra «↗ Apri WhatsApp»), `09-oreficerie.md` (4 righe) e
  `10-dettato-ai-e-stima-dei-tempi.md` puntano al capitolo 7; `11-backup-e-ripristino.md` corretto (un canale con
  messaggi in coda non si riaccende).

## Differenze trovate fra da-scrivere e codice (nel manuale c'è il codice)

- Dopo una risposta del cliente parte Telegram se è iscritto, altrimenti si apre il riquadro WhatsApp (da-scrivere 063
  diceva «nessun avviso»).
- Il link del cliente nasce al salvataggio della busta, non al primo invio; revocato o scaduto rinasce al prossimo invio.
- Il riquadro WhatsApp resta sempre WhatsApp (`sceglieTelegram` dà sempre nil).

## Revisione

~75 affermazioni verificate sul codice (le 295 frasi tra «» cercate tutte). Corrette: 1 ALTA (i promemoria «Buste in
ritardo» e il briefing scrivono il nome del cliente: avvertenza per la chat-gruppo), 6 MEDIE («Accendi» rifiutato con
qualunque messaggio in coda; «Buste in ritardo» non è tutto o niente; un'esecuzione a mano non sostituisce quella del
giorno; email di pronta anche dal rientro «Fatto»; regole di salvataggio dei testi; due stati del link), 7 BASSE e tre
piccole perdite da da-scrivere.

## In lista (fuori dal manuale)

- `provider.go:81` (`testoNotificheClienti`) dice ancora «l'iscrizione dei clienti non c'è ancora»: testo superato
  nell'app, da correggere in una slice di codice.
