# 264 — Una prenotazione annullata non torna attiva

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia A. Nata dalla revisione finale di 254 e 255; perimetro deciso dal coordinatore.
  **Decisioni:** D-259 e D-260.
- **Voce:** 56 di `docs/domande-aperte.md`. **Banco:** non fatto. Il diff non tocca file di `serve`, pagine o rotte, ma una frase
  arriva a una pagina (sotto). Pubblicata insieme a 254 e 255.
- **Modello:** implementatore Opus, revisore Codex (gpt-6.3-astra) in sola lettura, sul diff delle tre slice insieme.

## Il difetto
Trovato leggendo il codice, poi riprodotto dai test nuovi, rossi prima della correzione. C'era dalla 213b.
- Con il lucchetto dei download occupato `gestrip notte` riscriveva la prenotazione per annotare il motivo, senza lucchetto: se in quell'istante
  un'altra notte o la pagina la toglieva, tornava attiva. La notte dopo poteva partire un ritorno indietro che nessuno voleva più.
- Prenotata alle 23:00 passate la pagina dice «domani sera», ma se `gestrip notte` la trovava appena scritta la eseguiva subito.
- Annullata fra le due letture del file, i byte letti erano vuoti; il confronto con il file sparito diceva «uguale» e la riscriveva attiva.

## Cosa cambia
- Lucchetto occupato o non preso: non si scrive niente. Il motivo sta nel giornale di systemd, e il messaggio dice che la pagina non lo mostra.
- File sparito in una lettura: «nessuna prenotazione», uscita 0, e non si riscrive. Se cambia fra le due letture: stanotte niente, non si tocca.
- La prenotazione parte dalla prima volta che sono le 23:00 di Roma dopo che è stata fatta (D-260), anche con un lancio a mano. Prima: uscita 0,
  niente scritto, e il messaggio dice quando parte. Pagina e comando si provano con la stessa tabella di orari.
  Se risulta fatta più di un giorno dopo adesso decade con il motivo, invece di restare «stasera» a lungo.
- Sotto il lucchetto la prenotazione deve avere gli stessi byte della prima lettura: rifatta in quell'attimo, slitta alla notte dopo.
- Comando e anteprima del ritorno, come l'aiutante, non dicono più «è già tornato» se il rientro si è fermato a metà.
- Senza lucchetto si scrive solo «decaduta», dove la cartella non c'è o non è vera. Con la cartella non vera ora decade anche il ritorno, che prima
  si riprovava ogni notte; se l'errore è di disco o permessi si riprova senza scrivere. Con il lucchetto preso il motivo si scrive come prima.

## La frase che arriva a una pagina
`aggiornamentoDaDisfare` (`torna_indietro.go`) la usano anche la pagina «Torna alla versione di prima» e il link in «Aggiornamenti». Cambia solo il testo
del motivo quando l'ultimo esito è «rientro-in-corso» con lo stesso riferimento: rifiutava già, quindi link e pulsante restano uguali. Le altre funzioni
cambiate le chiamano solo `gestrip notte` e l'aiutante. Visto cercando i chiamanti nel codice.

## File toccati
`cmd/gestrip/notte.go`, `notte_ritorno.go`, `torna_indietro.go`. Test nuovi: `notte_lucchetto_linux_test.go`, `notte_orario_linux_test.go`,
`internal/web/quando_parte_test.go` con `testdata/quando_parte.txt`; ritoccati quelli della notte, della pagina e del rientro.
Nelle tre slice insieme, di programma: questi tre e `internal/scambio/flusso.go`, `sistema_altri.go`, `torna_indietro_linux.go`.
Dopo il rebase su `ea039b2` le righe cambiate sono identiche a quelle riviste da Codex (confronto dei due diff, senza il contesto).

## Prove e mutazioni
- 18 test nuovi, quasi tutti per aggiornamento e ritorno; suite di `cmd/gestrip` verde.
- Mutazioni: 29 valide, 29 uccise (una dopo aver aggiunto la prova che mancava), comprese le quattro che rimettono la scrittura senza lucchetto.
- Revisione finale di Codex sulle tre slice insieme: si unisce. Sei giri: chiuse le alte, comprese due nate dalle correzioni; restano in lista le voci dei limiti e D-261.

## Limiti
- Due processi veri in gara non provati: i test fermano il codice nei punti giusti con degli agganci.
- In lista per la 265 (D-261), c'era già: se `serve` scrive la prenotazione e poi cade l'fsync della cartella, la pagina dice «non riuscita» ma la
  prenotazione resta attiva. La pagina riletta la mostra.
- C'era già, in lista: prenotata un attimo prima delle 23:00 e confermata un attimo dopo, la pagina dice «domani sera» ma parte subito (265).
- Cartella dei download non vera e data sballata insieme: «decaduta» con il motivo della cartella, scritta senza lucchetto (D-259). Non parte niente.
- Se una notte il lucchetto è occupato, la pagina mostra ancora il motivo di un tentativo precedente, con la sua data.
- Resta una finestra nella scrittura di «decaduta» senza lucchetto: può coprire una prenotazione rifatta in quell'istante. Non fa partire niente.

## Per il manuale
Niente.
