# 177 — Manuale: capitolo 14 «Amministrazione» (chiusura della T4.15)

- **Decisione:** riga 177 del piano T4.15 approvato da Stefano il 07/12/2026 (domanda F, opzione a: un capitolo 14
  «Amministrazione»). Via dell'8/12 (Orchestratore, ok di Stefano «ok x stanotte»), 5ª slice del giro, confermata dal
  coordinatore. La 176 (testo dell'informativa) è spostata nella T5 e aspetta la D-168.
- **Voci:** nessuna voce cambia stato. ADM-23 e CLI-54 restano in `vociDivise` fino alla D-168. **D-169** (Stefano,
  08/12/2026, registrata dal coordinatore): un link della console `gestrip reset-link` non manda l'avviso «password
  cambiata». Ultima D usata: D-169 (D-168 riservata all'informativa).
- **Modelli:** implementatore Opus (~200k token / ~8 min); revisione Opus in sola lettura (~145k / ~3 min). LSP:
  implementatore sì, 4 chiamate (2 fallite per una colonna sbagliata), utile per saltare a `resetLink` e `invito` in
  `cmd/gestrip/main.go`; per il resto grep sui template. Revisore: sì, per le prove file:riga.

## Cosa cambia

- `docs/manuale/14-amministrazione.md` (nuovo): utenti e inviti; accesso e password dimenticata (pagina, Telegram o
  email, avviso «password cambiata», `gestrip reset-link`); «Termina tutte le sessioni»; impostazioni del negozio
  (profilo, operatività e galleria, logo, colori della barra); app sul telefono; informativa privacy (solo quello che
  c'è oggi; il testo viene dal programma di prima e sarà riscritto, D-168); comandi da dare sul PC (`invito`,
  `reset-link`, `esporta-dettati`); import. Figure 14.1–14.9.
- `docs/manuale/00-sommario.md`: il 14 diventa un link. `docs/manuale/99-glossario.md`: Account, App sul telefono
  (anche «PWA»), Invito, Link della password dimenticata, Logo del negozio, Operatività, Profilo del negozio, Sessione,
  Staff; Dipendente ritoccata.
- `docs/manuale/da-scrivere.md`: tolte sette sezioni (Profilo del negozio, Esportazione dei dettati, Operatività e
  galleria, Logo e app sul telefono, Caricare il logo, Import dallo standalone, Accesso T1); intro aggiornata; sezione
  nuova «Amministrazione: figure mancanti»; la riga dell'informativa (065) annotata come passata, resta il testo (D-168).
- Schermate: 9 voci `14-` in fondo a `bench/manuale/schermate.json` e le ricette in `tools/banco/browser/manuale.mjs`
  (`utenti-invito`, `invito-pagina`, `password-dimenticata`, `negozio-profilo`, `negozio-operativita`, `negozio-logo`,
  `negozio-colori`, `barra-telefono`, `sessioni-terminate`, per ultima; aiuti `fissaEmailTitolare` e `fuori`). Il link
  d'invito si riscrive con uno inventato prima della foto; nei messaggi d'errore i token diventano `/invito|reset/<token>`.
  Le ricette che cambiano i dati (account staff, logo, colori, sessioni) stanno in fondo. `docs/SVILUPPO.md`: un punto
  per il capitolo 14 in «Schermate del manuale».
- `docs/manuale/img/`: le 9 schermate nuove; rifatte `03-foto-coda-telefono`, `05-firma-pagina-telefono`,
  `06-fotocamera-telefono`, `06-senza-fotocamera-telefono`, `10-dettato-non-configurato-desktop` perché ora la testata
  mostra il logo del negozio sintetico (slice 170–171). Le altre differenze di pochi pixel (date del giro, rumore)
  rimesse come prima.
- `docs/domande-aperte.md`: voci 36 (dipendente che dimentica la password) e 37 (nome sotto l'icona dell'app).

## Revisione

0 ALTA, 2 MEDIA, 8 BASSE. Sistemate nel testo: informativa (un testo c'è, viene dal programma di prima); didascalia
della figura 14.5 (nell'immagine è compilato solo il nome); «manca l'indirizzo interno» fra i casi in cui la pagina non
manda niente (D-167); «primo titolare attivo con la password» invece di «primo creato»; `-nome`/`-ruolo` fanno
rifiutare `gestrip invito` su un account in attesa; file del logo oltre 8 MB non accettato; riga 065 in `da-scrivere.md`
e una riga vuota doppia. Lasciate: il link di `gestrip reset-link` senza avviso era «da confermare con Stefano»: confermato l'08/12 come
**D-169** (commento di `canaleDellAvviso` aggiornato, ricevuta 174 corretta); «Choose File» in inglese nel campo file
(Chromium del banco, già scritto in SVILUPPO); l'email `dipendente…` col nome dell'istanza (si usa sempre `-nome man`).

## Mutazioni

Nessuna: slice di testi e dello strumento delle schermate. `TestSchermateDelRepo` trova le 9 ricette nuove;
`node --check` sulle ricette passa.

## Banco

Solo `banco manuale`, con il «memoria libera» del coordinatore, su un'istanza sua. Primo giro con `-nome man177`
(65 s, minimo ~37,6 GiB): rifatto perché il nome dell'istanza finiva in un'email della figura 14.1. Secondo giro con
`-nome man` (66 s, minimo ~37,7 GiB): tutte le 68 schermate al primo colpo. Guardia mai scattata, `banco giu` fatto,
«banco finito» al coordinatore tutte e due le volte. Totale immagini oltre 3 MB (avviso già noto);
`13-garanzia-valida-telefono.png` resta 290 KB. Nessun giro HTTP/browser: la slice non tocca il codice del programma.
`scripts/check` verde (uscita 0).

**Schermate viste da Stefano** (pagina in bacheca del coordinatore, 08/12): ok («si ok») alle schermate e alle domande
della pagina. Correzioni chieste: «Comandi sull'apparecchio» → «Comandi da dare sul PC»; poi «apparecchio» → «PC» in
tutto il manuale (solo la prosa: i testi del programma citati restano, il programma non cambia); nel glossario «File di
configurazione del PC» con il rimando da «File dell'apparecchio».

## Osservazioni

- Le pagine «Scegli la tua password», «Hai dimenticato la password?» e «Accesso laboratorio» appaiono con campi
  affiancati e poca grafica (figure 14.2, 14.3, 14.9): viste da Stefano l'08/12, vanno bene così.

## Per il manuale

È la slice del manuale: il capitolo 14 spiega le cose che fa il titolare (utenti, accesso, impostazioni del negozio,
app, informativa, comandi, import).
