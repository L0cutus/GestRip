# 193 — Manuale: capitolo 08 «Artigiani»

- **Decisione:** via **C-28** dell'Orchestratore (Stefano, 12/12/2026: «si procedi»; impronta `8e277f0`), terza delle
  quattro slice di solo manuale 191–194.
- **Voci:** nessuna voce cambia stato. Nessuna D nuova (ultima D usata: D-187).
- **Modelli:** scrittore Opus (~260k token / ~30 min, correzioni comprese); revisione Opus in sola lettura (~214k / ~6
  min). LSP: nessuna chiamata (grep e lettura dei file). Niente codice, niente banco.

## Cosa cambia

- `docs/manuale/08-artigiani.md` (nuovo): differenza fra artigiano e oreficeria, chi può fare cosa; anagrafica
  (aggiungere, modificare, eliminare: non c'è la disattivazione); consegnare le buste (aggiungere, rifiuti, regola
  dell'anno D-89, «📷 Scansiona», togliere, confermare, consegna rimasta in raccolta); etichette della consegna e
  «🖨 Stampa e conferma»; rientro (tre esiti, «Fatto» porta a «Pronta» con l'email di pronta, rientro dal QR); storico,
  «Elimina dallo storico» e «Sgancia» (solo titolare); giri («🔁 Cicli»); solleciti e «🔧 Sollecita artigiano» (che non
  registra il sollecito); link dell'artigiano (90 giorni, nessuna revoca); senza JavaScript.
- `00-sommario.md`: l'8 diventa un link. `02-scheda-della-busta.md`: due rimandi al capitolo 8. `07-messaggi.md`: la
  frase sul sollecito distingue la pagina dei solleciti e «🔧 Sollecita artigiano». `99-glossario.md`: Artigiano,
  Consegna all'artigiano, Fuori bottega, Giro dall'artigiano, Link dell'artigiano, Rientro, Sollecito all'artigiano.
  `da-scrivere.md`: paragrafo iniziale aggiornato (le figure dei capitoli 11–14 che il banco non prepara restano
  elencate, decisione del coordinatore).

## Differenze trovate fra ricevute e codice (nel manuale c'è il codice)

- Il riquadro della busta dice «Consegnata il …» (ricevuta 080: «uscita»). Le stampe ci sono dalla 078 (077: «arrivano
  dopo»); «🔧 Sollecita artigiano» c'è dalla 085 (084: «non portato»).

## Revisione

219 frasi fra «» cercate tutte nel codice (196 alla lettera, 23 controllate a mano) e ~60 affermazioni a mano (90
giorni, soglia 14 e campo 1–120, 30 righe, ruoli, esiti del rientro, D-89, eliminazione). Nessuna ALTA; corrette 4 MEDIE
(buste vecchie senza QR salvato rifiutate anche dalla fotocamera; nessuna consegna chiusa si riapre; niente proposta
Telegram dopo il rientro; sollecito registrato solo dalla pagina, anche nel capitolo 7) e 7 BASSE.

## In lista (limiti del programma trovati scrivendo, da decidere)

- **Consegna rimasta in raccolta oltre il giorno:** dal giorno dopo nessuna pagina la mostra per lavorarci, e le sue
  buste non si possono aggiungere a una consegna nuova («Busta già in raccolta in altra consegna») né liberare
  dall'interfaccia (solo il ✕ della sua pagina, che non si raggiunge più). Il manuale dice di confermarla o svuotarla lo
  stesso giorno.
- **Buste vecchie senza QR salvato** con lo stesso numero di un'altra busta consegnabile: non entrano nella consegna né
  con la pistola, né con la fotocamera, né col numero scritto (`bustaPerQR` legge solo `codice_qr`).
- Eliminare un artigiano che ha solo solleciti mostra la pagina d'errore generica (dubbio 3 della 083, «resta così»).
