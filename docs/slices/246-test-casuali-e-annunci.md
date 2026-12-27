# 246 — Un test che cadeva per caso e due buchi degli aggiornamenti (solo test, voce 9)

- **Via:** giro del 27/12/2026 (3ª slice). Perimetro approvato dal coordinatore prima del lavoro.
- **Voci dell'inventario:** nessuna cambia stato. **Codice di produzione:** nessuna riga. **Banco:** non serve.
- **Modello:** implementatore e revisore su Opus.

## `TestPaginaClienteMostra`
- **Causa:** non era il carico. Il test voleva che «333» (il telefono del cliente) non comparisse nella pagina, ma lo cercava anche
  dentro due valori a caso: il token CSRF e quello della busta negli indirizzi.
- **Misura:** 538.282 pagine, «333» nel CSRF 176 volte (attese 170) e nel token della busta 88 (attese 82): una caduta ogni 2.100 giri
  circa. Il test vecchio, ripetuto 7.200 volte, è caduto una volta proprio così.
- **Correzione:** i valori cercati sono gli stessi, nella pagina senza quei due token (`senzaCSRFDellaPagina`). Dopo: 14.400 giri verdi.
- Se il telefono compare davvero nella pagina, anche in un campo nascosto, il test cade (provato).
- Che la caduta vista dal revisore della 108 fosse questa è dedotto: la sua uscita non c'è più.

## Aggiornamenti
- `TestAnnunciConIlControlloAnnullato`: se il controllo si annulla durante un annuncio (versione pronta o ritirata), l'annuncio
  finisce e la riga d'audit si scrive.
- `TestRitiroPrimaIlDiscoPoiLaMemoria`: la cartella ritirata cambia nome sul disco prima che la versione esca dalla memoria.

## Mutazioni e revisione
- Dell'implementatore: togliere `WithoutCancel` dall'annuncio e invertire l'ordine del ritiro fanno cadere solo i test nuovi. Per il
  ritiro `WithoutCancel` era già coperto da `TestRitiroConIlContestoChiuso`.
- Review: 0 alti, 0 medi, 3 bassi, tutti limiti scritti qui. Tolti i token, due pagine di due database diversi sono identiche: non
  restano altri valori a caso. Test degli aggiornamenti verdi 30 volte, anche con `-race`.
- Mutazioni del revisore: 12 valide, 11 uccise; viva solo quella del `Sync`.

## Limiti
- Lo stesso schema c'è in `TestPaginaStoricaHTTP` e `TestPaginaGaranziaNomeAbbreviato` (voce 9): in lista, non corretti.
- Se cambia un file CSS o JS, la sua impronta nella pagina potrebbe contenere «333»: il test cadrebbe sempre, non a caso.
- Il solo `Sync` tolto dal ritiro resta senza un test. Il test sull'ordine si salta da root.

## Per il manuale
Niente: cambiano solo i test.
