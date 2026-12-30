# 288 — GestRip si ferma se il database è rovinato

- **Via:** coordinatore, 30/12/2026. **Decisione:** D-290, voce 81. **Rischio:** alto (tocca l'avvio): diff letto e approvato dal coordinatore su `3bdd9fc`; la differenza dopo gli è stata mandata.
- **Modello:** Opus. Sottoagente: primo giro circa 150 mila token e 20 minuti, secondo fino a circa 317 mila e 24 minuti; il resto l'ha scritto la sessione. LSP usato una volta.
- **Revisione:** Codex, quattro giri, **mai «si unisce»**. I quattro rilievi dell'ultimo sono corretti, ma Codex non ha rivisto né quelle righe né la correzione del testo «backup vecchio». Che cosa resta è sotto «Limiti».

## Cosa cambia
- **All'avvio** `serve` controlla il database in sola lettura prima di aprirlo. Rovinato (codici 11 e 26 di SQLite, o un quick_check diverso da ok): pagina «GestRip è fermo» con il motivo. Permessi, disco
  che non risponde o tempo scaduto: riga nel registro e si va avanti come prima.
- **Durante un aggiornamento** `serve` esce con un errore solo se l'aiutante aspetta davvero quella versione, così si torna indietro; se no mostra la pagina. Niente riavvii senza fine.
- **Zero byte:** in un negozio che ha già lavorato vale come rovinato. Vale anche se non si riesce a sapere se ha lavorato (segno illeggibile, foto su un disco non montato). Si fermano anche i comandi da
  terminale e la copia che fa l'aiutante. Senza quel segno `serve` parte come prima.
- **Backup:** con il database rovinato non si fa e quelli vecchi restano. Riquadro rosso, email e Telegram dicono il motivo finché un controllo non trova il database intero. In quel caso del backup vecchio
  resta solo la data, senza il consiglio di premere «Esegui adesso».

## Per il manuale
Capitoli 11 e 15 aggiornati, con `docs/guida-import.md` e `deploy/README.md`. I testi nuovi sono provvisori finché Stefano non li approva.

## Limiti
- Comando dell'aggiornamento morto e aiutante vivo: circa 30 minuti fermi più le fermate, poi serve chi interviene. Calcolato e provato con tempi corti; c'era già (voce 92).
- All'avvio il controllo può aggiungere circa 1 minuto, 2 se il file cambia fra i due controlli. Ragionato, non misurato.
- quick_check non confronta gli indici con le tabelle: un danno solo lì non si vede.
- `torna-indietro` non arriva in fondo con il database rovinato (voce 94); se la copia per il ritorno è rovinata, dopo 15 minuti l'esito è «fallito» (ragionato).
- Se il file manca del tutto GestRip può ripartire da nuovo (voce 93).
- Storico dei backup illeggibile: il backup della notte si ferma prima del controllo, ma l'avviso rosso c'è (provato).
- Con l'orologio tornato indietro una riga dello storico può stare nel posto sbagliato (voce 95), e lo storico può mostrare undici righe invece di dieci.
- La prova dell'aiutante usa un server finto che risponde 503; la pagina vera a 503 è provata in `internal/web`.
- La procedura nuova di `deploy/README.md` **non è stata provata su una macchina** (voce 73). Senza un giornale il suo `ls` esce con errore: c'è scritto.

## Prove
- **Mutazioni:** quelle del sottoagente sui primi due giri, uccise tranne poche ritenute equivalenti. Sulle parti scritte dopo il secondo giro di Codex (file di zero byte, allarme in memoria, `stato.go`, `avvisi.go`)
  rifatte il 30/12 dopo il banco: 72, uccise 71. Al primo giro ne vivevano 13: 12 prove mancanti, aggiunte senza toccare il codice. Resta viva «errore del lucchetto dei backup ignorato»: vuole un errore
  del disco su quel solo file mentre il database accanto si legge, e non si riproduce in una prova. Non è equivalente: è un caso non provato.
- Pagina di blocco vista su un `serve` vero con un database rovinato apposta; pagina Backup e riquadro rosso con dati finti, a 390 pixel e da computer.
- **`scripts/check`:** 0 sul codice (`d9c3730`), e di nuovo con le prove aggiunte e l'esito di questo banco.
- **CI di prova:** corsa 52728392491 verde su `d9c3730`, prima delle prove aggiunte; 52740682750 verde su `1c9ad43`, con quelle dentro. CI di main 52767608175 verde (C-150).
- **Banco:** verde su `9d56755` (stesso codice di `d9c3730`), 1945 s, 62 scenari del browser, 109 differenze attese, 0 inattese, 0 errori; memoria minima 70 GB. Dopo il banco solo prove e documenti.
  Figure non rifatte: nessuna mostra un database rovinato.
