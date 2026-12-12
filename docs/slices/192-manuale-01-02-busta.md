# 192 — Manuale: capitoli 01 «Nuova busta» e 02 «Scheda della busta»

- **Decisione:** via **C-28** dell'Orchestratore (Stefano, 12/12/2026: «si procedi»; impronta `8e277f0`), seconda delle
  quattro slice di solo manuale 191–194.
- **Voci:** nessuna voce cambia stato. Nessuna D nuova (ultima D usata: D-187).
- **Modelli:** scrittore Opus (~255k token / ~25 min, correzioni comprese); revisione Opus in sola lettura (~254k / ~5
  min). LSP: nessuna chiamata (grep e lettura dei file). Niente codice, niente banco.

## Cosa cambia

- `docs/manuale/01-nuova-busta.md` (nuovo): aprire «Nuova riparazione», i campi (cliente già noto, oreficeria e
  artigiano, date, etichetta, lavorazione, note, preventivo, Compro Oro, foto con rimando al 03), «Genera busta» con gli
  avvisi uno a ogni pressione nell'ordine del codice, dopo il salvataggio, il numero della busta, gli errori, senza
  JavaScript. Video 1 collegato.
- `docs/manuale/02-scheda-della-busta.md` (nuovo): chi può fare cosa, titolo e numero, dati, stati delle due famiglie
  con i passaggi consentiti, cambio di stato e cosa succede da solo (email di pronta una volta sola), riapertura e
  l'eccezione della «Revoca» di un rifiuto del preventivo, attesa della risposta del cliente, modifica (solo la busta,
  non il cliente salvato), preventivo, rimandi ai capitoli 3, 4, 5, 7, 8, 10 e 12, storia della busta, senza JavaScript.
- `docs/manuale/00-sommario.md`: 1 e 2 diventano link; «Ogni video è anche nel suo capitolo.».
  `docs/manuale/99-glossario.md`: Attesa della risposta del cliente, Busta aperta e busta chiusa, Preventivo, Prezzo
  finale, Riapertura; Scheda della busta e Stato rimandano al capitolo 2.
- `docs/manuale/da-scrivere.md`: tolte «Numero della busta ed etichette» e «Oreficerie, per i capitoli 01 e 02»; due note
  tecniche (055a, 133) in «Non per il manuale».

## Differenze trovate fra documenti e codice (nel manuale c'è il codice)

- Con un cliente già noto vanno sulla busta il nome salvato e, se il telefono è vuoto, il telefono salvato.
- Nella modifica arriva solo l'avviso sulla forma dell'etichetta, non quello dell'etichetta già usata.
- Il riquadro dell'attesa scrive la data come «dal 2026-11-05» (anno-mese-giorno), diversa dal resto: scritta com'è.

## Revisione

~70 affermazioni verificate a mano (passaggi fra stati completi, limiti 160/40/255/0–90, campi obbligatori, ordine
dei campi e degli avvisi, tutti i testi fra «»); video 1 guardato a fotogrammi: combacia. Nessuna ALTA; corrette 4
MEDIE (eccezione della «Revoca», email di pronta una volta sola, più avvisi uno a pressione, modifica che non tocca il
cliente salvato) e 6 BASSE (255 in byte, numero interno, «← Indietro» e doppio invio senza JavaScript, oreficeria «non
più valida», pulsanti sotto la modifica, altri cambi di stato).

## In lista (fuori dal manuale)

- La data «dal AAAA-MM-GG» del riquadro dell'attesa è diversa dalle altre date dell'app: da valutare in una slice di codice.
