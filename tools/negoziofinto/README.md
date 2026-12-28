# Negozio finto per la demo

Da Linux, con una cartella dei dati nuova o vuota, eseguire

```sh
negoziofinto -dati CARTELLA -password-file FILE [-adesso RFC3339] [-foto CARTELLA_FOTO]
```

Il file della password va tenuto fuori dalla cartella dei dati. Contiene una sola riga di almeno
12 caratteri per `demo@example.invalid`. Gli spazi contano, il terminatore di riga viene tolto.
La password casuale del titolare viene usata una volta per creare l'account. Nel database resta
solo il suo hash.

L'istante di riferimento predefinito è l'ora di avvio. Per ripetere una prova usare ad esempio
`-adesso 2027-01-03T00:05:00+01:00`. Il calendario del negozio segue il fuso Europe/Rome.

Con `-foto` usare solo immagini inventate. I file JPEG, PNG e WebP vengono letti in ordine
di nome, saltando cartelle e collegamenti. Sostituiscono nell'ordine solitario, orologio, perle,
bracciale, fede, cronografo, pendenti, catena, collana e cerchi. Se sono meno di dieci si
riparte dal primo. I successivi al decimo non servono. La normalizzazione toglie i metadati
e le schede usano nomi generici.

## Come riconoscere i dati della demo

Il comando pubblica `gestrip.db` solo dopo aver chiuso il database, con una rinomina senza
sovrascrittura. In caso di interruzione, la presenza di `media/` senza `gestrip.db` blocca
già l'avvio di `serve`. Lasciare da parte la cartella incompleta e ripartire in una nuova.

Per la slice 268 leggere `PRAGMA application_id` su `gestrip.db` e richiedere esattamente
`0x46494E54` (ASCII `FINT`). Il campo dell'intestazione SQLite è libero nel progetto e
non richiede una migrazione. Rimane anche se si modifica il profilo o si pulisce l'audit.
Il segno distingue una demo creata dal comando. Chi può scrivere il database può anche
alterarlo.
