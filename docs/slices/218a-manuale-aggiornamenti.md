# 218a — Manuale «Aggiornamenti e modelli» e chiusura tecnica della T5.3 (T5.3, D-232)

- **Via:** giro del 22/12/2026 (via dell'Orchestratore alle 00:37, tetto 5, solo Opus), passato dal coordinatore; 4ª
  slice del giro. Il perimetro è stato mandato al coordinatore prima di scrivere ed è stato approvato come **D-232**: la
  218 del piano T5.1–T5.3 si divide in **218a** (testo e chiusura tecnica, senza figure e senza banco) e **218b**
  (figure), che il coordinatore decide dopo la pubblicazione della 218a.
- **Decisioni (D-232):** capitolo 15 «Aggiornamenti e modelli». Le regole provvisorie S-a (ritorno solo di notte) e
  S-d (la parola TORNA-INDIETRO) stanno in un solo riquadro, con un commento HTML per chi lo modifica. OPS-20 e OPS-21
  restano parziali fino alla 217; OPS-23 fino alla chiave vera e alla 217 (la D-201 decide solo la procedura). Il
  manuale va online con il push, perché è solo documentazione (sì del coordinatore). Dalla revisione, strada (a) del
  coordinatore: segni `// inventario:` per OPS-21 e OPS-23 nei test che provano davvero il torna-indietro e la firma.
- **Voci:** nessuna voce si chiude. OPS-20, OPS-21 e OPS-23 diventano «parziali» con la nota della D-232; OPS-22 è
  già chiusa (211c). **La T5.3 è fatta salvo la 217**, che resta aperta (aspetta Stefano e l'hardware).
- **Modelli:** tutto Opus. Scrittura (un giro più le correzioni) e revisione affidate a sottoagenti; check rilanciato
  dal capo-slice.

## Cosa cambia
- **Capitolo nuovo `docs/manuale/15-aggiornamenti-e-modelli.md`.** Parla di: la versione e il pacchetto firmato
  (chiavetta o internet, canali, avviso «c'è un aggiornamento»); la pagina Aggiornamenti; «Aggiorna stanotte» e
  «Annulla la prenotazione» (il testo rinviato dalla 223); cosa succede di notte, il ritorno automatico e il rientro
  automatico; la pagina «Torna alla versione di prima» e «Torna indietro stanotte»; per il tecnico, `gestrip aggiorna`,
  `torna-indietro`, `giornale stato` e `risolvi`, la pulizia, i comandi della console comando per comando, i modelli
  dell'AI (`gestrip modelli`, la ricetta fissa, `verifica-modello -candidato`). I testi visibili sono copiati dai
  template e dai messaggi del codice, non dalle ricevute.
- **Riquadro S-a/S-d** (ancora `#quando-e-con-quale-parola`): è l'unico punto del manuale con la parola e l'ora del
  ritorno prenotato. Gli altri punti, compresi il glossario e il passo 3 di «Torna indietro stanotte», rimandano lì.
  Dice in modo esplicito che sono provvisorie solo la parola e la regola «solo di notte»; la finestra con il margine
  (D-215) non è provvisoria.
- **Capitolo 10:** due paragrafi in «Quando il dettato non va», per la risposta non riconosciuta (219) e i nomi
  riconosciuti dal programma (220). Il resto del capitolo non cambia.
- **Sommario e glossario:** capitolo 15 nel sommario (il glossario diventa il 16) e 12 voci nuove nel glossario.
  Rimando al capitolo 15 dal capitolo 14.
- **`docs/manuale/da-scrivere.md`:** paragrafo iniziale aggiornato, la riga «S-a/S-d da confermare (D-231, D-232)» e
  la sezione «Aggiornamenti: figure da fare (218b)», con 11 figure.
- **`docs/PIANO.md`:** §2.6 e la riga della T5.3 descrivono il Go vero (`gestrip aggiorna`, aiutante dello scambio,
  giornale, ritorno automatico, torna-indietro, prenotazioni notturne): «T5.3 fatta, salvo la 217 … la 217 resta
  aperta». **`docs/SVILUPPO.md`:** «Manuale: nel capitolo 15, slice 218a.».
- **Copertura:** OPS-20, OPS-21 e OPS-23 in `vociDivise` (`tools/copertura/copertura.go`), con un test in
  `copertura_test.go` (le tre note, OPS-22 non divisa, 12 voci divise).

## File toccati
- Documenti: `docs/manuale/15-aggiornamenti-e-modelli.md` (nuovo), `00-sommario.md`,
  `10-dettato-ai-e-stima-dei-tempi.md`, `14-amministrazione.md`, `99-glossario.md`, `da-scrivere.md`, `docs/PIANO.md`,
  `docs/SVILUPPO.md`, questa ricevuta.
- Copertura: `tools/copertura/copertura.go`, `tools/copertura/copertura_test.go`.
- **Solo commenti** (una riga `// inventario:` in più, nessuna riga di codice; strada (a) del coordinatore):
  `cmd/gestrip/torna_indietro_linux_test.go` (OPS-21 su `TestTornaIndietroRiuscito` e `TestTornaIndietroRifiuti`),
  `internal/pacchetto/pacchetto_test.go` (OPS-23 su `TestVerificaBuono` e `TestFirma`), `cmd/gestrip/pacchetto_test.go`
  (OPS-23 su `TestComandoVerificaPacchetto`).
- Nessun file di codice di prodotto, template o CSS.

## Per il manuale
Questa slice è il manuale: capitolo 15 nuovo e due paragrafi nel capitolo 10. Non cambia niente nel programma.

## Revisione (sottoagente Opus, sola lettura)
Nessuna ALTA. **MEDIA** (tutte corrette):
1. Le note di OPS-21 e OPS-23 non avevano effetto, perché le due voci non avevano segni nei test e restavano «aperte».
   Corretta con i segni (strada (a) del coordinatore).
2. La frase sui comandi che si rifiutano valeva per tutti: ora è scritta comando per comando, come in
   `guardia_console.go`.
3. Le versioni vecchie le toglie l'aiutante a inizio scambio (ne tiene 3), non la pulizia giornaliera.
4. I due messaggi per la versione di prima «troppo vecchia» e per «il programma di prima non va» erano confusi.

**BASSE** (tutte corrette): l'ora del ritorno ripetuta fuori dal riquadro (passo 4, glossario, poi anche il passo 3);
«queste due regole» nel riquadro; «mai con sudo» contro `sudo -u`; il secondo testo dello stop («rimandato: il
negozio apre fra poco…»); l'ordine del controllo dello spazio; il caso «non prima del …» della pulizia; il nome di
una persona nel manuale (tolto, al suo posto «D-231, D-232»); la sigla di un modello nel capitolo 10, che è per il
titolare.

**Testi delle ricevute diversi dal codice** (nel manuale vale il codice): 211c «fino alle 06:30» (con il margine della
215a si parte fino alle 04:25); 216b «dalla pagina si guarda soltanto» (dalla 213b si prenota); 210 «GestRip mostra un
messaggio» (con il giornale fermo `serve` non parte e il messaggio resta sul PC); la ricevuta 220 nomina una macchina
interna, il manuale no.

## Mutazioni
Non fatte: la slice cambia solo documenti, commenti nei test e una mappa di note della copertura. Il test nuovo
controlla le tre note e che OPS-22 non sia divisa.

## Banco
Non lanciato, come da D-232: nessun codice del programma cambia.

## Check
`scripts/check` rilanciato dal capo-slice sul testo finale: uscita 0, «voci 353: chiuse 63, rosse 0, parziali 261,
aperte 18, fuori v1 11», segreti e dati veri OK. Prima dei segni: parziali 259, aperte 20; OPS-21 e OPS-23 passano da
aperte a parziali, come vuole la D-232.

## In lista
- Con il giornale fermo il titolare non vede nessun messaggio dentro GestRip: la pagina semplicemente non si apre.
  Riguarda l'installer o la T5.4.
- Per l'esito «rientrato» `gestrip torna-indietro` suggerisce `sudo systemctl restart …`: è corretto, ma accanto alla
  regola «mai da root» può confondere chi legge.
- La finestra di `gestrip aggiorna` (21:00–04:25, D-215) è scritta anche nella sezione del tecnico, fuori dal
  riquadro: non è S-a. Se cambia la D-215, va cambiata in due punti.
- 218b: le 11 figure elencate in `da-scrivere.md`, con il banco.
