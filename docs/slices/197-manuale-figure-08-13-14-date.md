# 197 — Manuale: figure dei capitoli 13 e 14, riquadro della 195 nel cap. 08, date in italiano

- **Decisione:** via **C-42** dell'Orchestratore (Stefano, 13/12/2026 sera: «confermo»; impronta `449c8d7`), seconda
  delle due slice di sole figure 196–197. **Il giro C-42 è chiuso, 2 su 2.**
- **Voci:** nessuna voce cambia stato. Nessuna D nuova (ultima D usata: D-188). Niente codice dell'app; cambiano solo
  il banco, l'elenco delle schermate e il manuale.
- **Modelli:** tutto Opus.
  - Implementazione: ~280k token, ~19 min.
  - Review in sola lettura: ~134k token, ~4 min.
  - LSP: nessuna chiamata diretta.

## Cosa cambia

- **8 figure nuove.** I dati inventati li preparano le funzioni del programma, sui Go delle schermate della 196.

  | Figura | File | Cosa mostra | Dove e come |
  |---|---|---|---|
  | 8.3 | `08-rimaste-aperte-desktop.png` | il riquadro della 195 | consegna aperta il 12/03 con `ApriConsegna`/`AggiungiAllaConsegna` |
  | 13.7 | `13-correzione-desktop.png` | il modulo «Emetti correzione» | |
  | 13.8 | `13-revoca-desktop.png` | la Revisione 1 revocata e l'avviso sopra «Revoca link» | |
  | 13.11 | `13-cestino-scaduta-telefono.png` | una vendita nel cestino con «Finestra scaduta» | sulla copia isolata, così la 12.4 resta com'è |
  | 13.17 | `13-garanzia-vecchio-qr-telefono.png` | la pagina aperta da un QR del vecchio programma | `/g/…` con la firma sintetica |
  | 14.3 | `14-utenti-disattivati-desktop.png` | gli utenti disattivati | |
  | 14.5 | `14-reset-inviata-telefono.png` | «Richiesta inviata» | |
  | 14.6 | `14-reset-nuova-telefono.png` | «Scegli una nuova password» | vedi sotto il link di reset |

- **Il link di reset della 14.6.** Lo crea `LinkDallaConsole`, la funzione di `gestrip reset-link`, su un'istanza di
  prova.
  - Il token sta solo in un file privato dell'istanza (0600), montato nel container delle schermate.
  - Nei comandi passa solo il percorso del file, mai il token.
  - Nei messaggi d'errore il token è mascherato.
  - Il file si cancella a fine giro, anche dopo un errore.
  - Il token non compare né nelle PNG né nei log, controllato.
- **Restano a parole**, con il motivo in `da-scrivere.md`:
  - il PDF del documento di cortesia, perché è un file e non una pagina;
  - il messaggio «✅ Password del titolare cambiata», perché arriva su Telegram o per email (sul banco va al bot finto);
  - come prima, le finestre di conferma del browser, l'app installata, l'informativa e i comandi da console.
- **Date in italiano.** Chromium leggeva le date in americano nonostante `--lang` e `locale` («12/13/2026»). Ora i due
  Chromium delle schermate partono con `LANGUAGE`, `LC_ALL` e `LANG` in italiano. Le ricette `lista` e
  `senza-fotocamera` passano da `fissaGiorni`, così le due figure 06 non cambiano a ogni giro.
- Figure dei capitoli 8, 13 e 14 rinumerate, rimandi aggiornati (manuale, `manuale.mjs`, SVILUPPO).

## Revisione

- Nessuna ALTA né MEDIA.
- Controllati: sicurezza del token, preparazioni con le funzioni vere, id e testi delle ricette, ordine delle
  schermate (la 12.4 e le figure della garanzia restano uguali), numerazione.
- 1 BASSA corretta: la didascalia della 8.3 diceva «tre giorni prima», cosa che la figura non mostra.
- Le altre BASSE sono in lista, qui sotto.

## Banco

- Un giro, verde: 106 schermate, 90 s, memoria minima 23 GB, nessun errore.
- Le 8 figure nuove le ho guardate tutte: giuste, solo dati inventati, date in italiano.
- Il giro ha riscritto 15 figure vecchie. Le ho confrontate vecchia/nuova sulle zone cambiate.
  - **Tenute 13**, che cambiano davvero per le date:
    - 01-nuova-modulo, 02-scheda-modifica, 10-dettato, 10-dettato-non-configurato, 13-bozza, 13-scheda-emessa:
      campi data in gg/mm/aaaa;
    - 06-filtri, 08-storico-consegne, 13-registro: segnaposto dd/mm/yyyy;
    - 07-promemoria, 11-backup-pagina: orari a 24 ore («9:00» invece di «9:00 AM»);
    - 06-lista, 06-senza-fotocamera: la data fissa del manuale al posto del giorno del giro.
  - **Rimesse come nel commit 2:** 06-fotocamera (cambia solo il timbro del video finto) e 13-garanzia-rifiuto
    (pixel identici).

## In lista

- 14.1 e 14.3 mostrano `dipendenteman@example.invalid`, che contiene il nome dell'istanza: le figure dipendono
  dall'istanza `man`.
- La 13.17 mostra «acquisto del 15/10/2026», fuori dal giorno fisso. Dopo il 15/10/2027 la striscia diventa gialla.
- L'immagine del browser non installa il locale it_IT: le date in italiano vengono da ICU con `LANGUAGE`/`LC_ALL`. Se
  tornano in americano, guardare lì per primo.
- `docs/manuale/img/` arriva a ~7,5 MB (106 figure).
