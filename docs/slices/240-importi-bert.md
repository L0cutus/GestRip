# 240 — Prezzi con la virgola e con il punto letti da BERT (D-240)

- **Via:** giro del 26/12/2026 (2ª slice su 5). Perimetro approvato dal coordinatore il 26/12.
- **Voci:** nessuna cambia stato. **Modello:** scritta dal capo-slice, su Opus; revisione di un sottoagente, su Opus.

## Il difetto
`tools/bert-ner/servi.py` prendeva ogni gruppo di cifre come un numero a sé: «18,50 euro» diventava il preventivo «18/50», «1.200 euro»
«1/200», un acconto di «1.200 euro» «Acconto 1 €».

## Cosa cambia
- `importi()`, uguale a quella dello standalone (C-113, in uso dal 25/12): «18,50» e «18.50» → «18,50», «1.200» → «1200». Vale per il
  preventivo (i primi due importi, uniti da «/») e per l'acconto (il primo). Busta e busta cliente restano numeri di sole cifre.
- **Nessun Go del programma cambia.** Il campo del preventivo accettava già «18,50» (1850 centesimi) e «1200» (120000): un test nuovo
  segue i due valori dalla risposta del modello al prezzo della busta e alla nota dell'acconto.
- Le coppie («80/20», «da 80 a 100») restano come prima, solo testo.

## Prove
- Test Python rossi prima della correzione (18 casi), verdi dopo; quelli delle coppie semplici erano e restano verdi.
- Il test Go era verde da subito: descrive un comportamento che c'era e che nessun test copriva.
- Revisione: nessun rilievo medio o alto. La regola è identica a quella dello standalone su un milione di stringhe a caso; circa 50 modi
  italiani di dire un prezzo confrontati prima e dopo, nessuna regressione. Cinque mutazioni sulla parte Python, tutte cadute.
- **Non provato:** il modello vero. Gli esiti con il modello sono quelli dello standalone (C-113, 41 frasi inventate).

## Limiti
Uguali allo standalone, voce 60 di `docs/domande-aperte.md`: importi da 100.000 in su con il punto, «80,20» detto come coppia, «18 euro e
50», e «1.250,50» che con il modello vero esce 1250.

## Per il manuale
- Nel dettato si possono dire prezzi con i centesimi («18,50 euro») e in migliaia («1.200 euro»): preventivo e acconto escono giusti.
- Va sempre riletto il preventivo prima di salvare: «18 euro e 50» esce ancora «18/50», e «1.250,50 euro» può perdere i centesimi.
