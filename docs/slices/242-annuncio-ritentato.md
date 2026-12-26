# 242 — L'annuncio della versione pronta si ritenta (T5.3, D-242, voci 46 e 47)

- **Via:** giro del 26/12/2026 (4ª slice su 5). Perimetro approvato dal coordinatore prima del codice.
- **Voci dell'inventario:** nessuna cambia stato.
- **Modello:** implementatore e revisore su Opus. **Banco:** non serve (vedi «File toccati»).

## Voce 46: corretta
- **Difetto, misurato:** se la riga d'audit `updates.ready` non si scriveva, i controlli dopo trovavano la versione già pronta e
  uscivano senza ritentare. La riga arrivava solo al riavvio di `serve`.
- **Ora:** anche quel ramo di `Controlla` chiama l'annuncio, che tace se è già riuscito. La riga resta una sola per versione e il
  pacchetto non si riscarica.
- **Quando:** un controllo riuscito chiude la giornata, quindi il nuovo tentativo arriva il giorno dopo, o al riavvio.
- **Limiti:** serve l'indice letto e valido. Se intanto l'indice passa a una versione più nuova che non si scarica, l'annuncio di
  quella già pronta non si ritenta.

## Voce 47: era già a posto
- La voce diceva che un rinvio alla ripresa di un download lasciava il `.parziale`. Misurato: con 302, 307 e 302 senza `Location` viene
  tolto. Nessun cambio al programma: `internal/modelli` non è toccato.
- `TestRinvioAllaRipresa` lo fissa per 302 e 307.
- **Limite:** con una `Location` illeggibile (`http://[::1`) il `.parziale` resta, come per un'interruzione.

## File toccati
- `internal/aggiornamenti/aggiornamenti.go`: una riga. È l'unico file del programma che cambia.
- Test: `internal/aggiornamenti/controllo_linux_test.go`, `comune_linux_test.go`, `lavoro_test.go`.
- Documenti: `docs/domande-aperte.md` (voci 46, 47 e 61), questa ricevuta e la ripresa.
- Non toccati: `cmd/` (`serve` compreso), `internal/web` (pagine e rotte), `internal/modelli`, `deploy/`.

## Prove, revisione e mutazioni
- I due test della voce 46 visti rossi prima; uno usa un database vero che rifiuta la prima scrittura.
- Review: nessun rilievo alto. Uno medio, sui documenti: la voce 61 non diceva la conseguenza più importante, aggiunta. Tre bassi: due sui
  limiti della voce 46, aggiunti; uno già presente, l'annuncio che allo spegnimento aspetta la scrittura del database.
- Mutazioni: 20 valide, 18 uccise. Le 2 vive c'erano già: una è equivalente (la riga è già nell'audit), l'altra è l'annuncio senza
  `WithoutCancel`, che nessun test copre. Due mutanti che prima sopravvivevano ora cadono.

## Trovato e messo in lista: voce 61
- Se la riga del ritiro di una versione non si scrive, si perde per sempre.
- Se il programma si ferma fra il ritiro e la pulizia, la versione ritirata resta nella cartella e si può ancora prenotare e installare
  finché un controllo riuscito non la toglie. Riprodotto a pezzi, con verifica e aiutante finti. Il difetto c'era già.

## Per il manuale
Niente: nessun comportamento visibile cambia.
