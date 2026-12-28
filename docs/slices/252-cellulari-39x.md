# 252 — I cellulari 391, 392, 393… senza +39 aprono il numero giusto su WhatsApp

- **Via:** giro del 28/12/2026, di giorno. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-248.
- **Voce dell'inventario:** CLI-34, stato invariato. **Banco:** non serve, gli scenari non hanno numeri 39x di 10 cifre.
- **Modello:** implementatore Codex (gpt-6.3-astra, 14k token, 1 minuto) in una copia di lavoro sua; rilettura, prove e mutazioni del capo-slice su
  Opus. Nessun altro revisore: una condizione sola.

## Cosa cambia
`NumeroWhatsApp` prendeva ogni numero che comincia per 39 come già con il prefisso: «391 1234567» dava +3911234567. Ora, senza «+» né «00» davanti,
10 cifre esatte con la terza diversa da 0 sono un cellulare: +393911234567. Vale per ogni link WhatsApp (clienti, artigiani, oreficerie).
Restano uguali +39, 0039, 39 seguito dal numero intero e gli esteri. I dati salvati non cambiano.

## File toccati
`internal/buste/whatsapp.go`, `internal/buste/whatsapp_test.go`, D-248, questa ricevuta e la ripresa.

## Prove e mutazioni
- Test scritti prima: rossi solo i cinque casi nuovi senza prefisso. Mutazioni sulla condizione: 8 valide, 8 uccise.
- Il confronto dei telefoni in `internal/assist` toglie il 39 solo oltre le 10 cifre: non ha lo stesso difetto.

## Limiti
- Un 390 di 10 cifre resta ambiguo e si legge come prima. I numeri 39x con meno o più di 10 cifre non si correggono.
- Lo standalone in uso ha ancora il difetto: lì serve un sì a parte.

## Per il manuale
Niente: gli esempi hanno già il +39.
