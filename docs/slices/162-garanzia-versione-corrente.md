# 162 — La versione corrente della garanzia `/w/{token}/current` (T4.13)

- **Piano:** `piano-T4.13-bozza.md` (approvato da Stefano il 05/12/2026), riga della 162.
- **Voci:** **VEN-22** fatta; **VEN-26** fatta sulla `/w/` (restano il vecchio QR `/g/`, 164, e l'avviso della 167:
  resta in `vociDivise`); **VEN-21** completa a parte le foto (163); VEN-27 anche per `/current`.
- **D applicate:** D-138 (cestino), D-160 (la `/current` scrive la riga della revisione del token e divide con la pagina la
  finestra dei 15 minuti). Nessuna D nuova (ultima D-161). Decisioni del coordinatore (05/12): token buono con corrente
  chiusa → riga `sale.public_viewed` e rifiuto, come lo standalone; passo in più «correzione dopo la revoca» nello
  scenario browser, tenuto.
- **Riferimento dello standalone:** `go-baseline` = `302439d` (`current_revision/2`, `current_public_revision/2`,
  `get_public_revision/2`, `document/3`).
- **Modelli:** implementatore Opus (~266k token contati dallo strumento / ~19 min, più correzioni ~45k / ~20 min);
  revisione Opus (~131k / ~6 min). LSP: non usato.

## Cosa cambia

- `internal/vendite/garanzia_pubblica.go`: `VersioneCorrente` e `queryCorrente` (la revisione sigillata più alta della
  stessa vendita, solo se non revocata, non scaduta e con la vendita fuori dal cestino; non ripiega su revisioni più
  vecchie); `PaginaGaranzia` e `VersioneCorrente` passano da `garanzia`; campo `CorrenteAperta` nella proiezione.
- `internal/web/garanzia_pubblica.go`, `pagine/garanzia.html`: rotta `GET /w/{token}/current` solo sulla faccia pubblica;
  il link «Consulta la versione corrente» dentro «Versione sostituita» solo se la corrente è aperta, con il token della
  pagina e mai quello della corrente; rifiuto unico identico al byte fra pagina e `/current`, anche con HEAD e guasto.
- Effetto pubblico della revoca: revocare la corrente chiude le `/current` di tutti i QR della vendita (la pagina di ogni
  QR resta, «sostituita» senza link); revocare una revisione chiude la sua `/w/`; una correzione nuova riapre le
  `/current`; chiusura rossa e riapertura verde subito.
- Banco: scenario browser **`garanzia-pubblica`** sul Go con l'indirizzo pubblico, anno **2018**, 120 mesi (verde fino al
  14/03/2028; dal 14/03/2030 i token scadono e le pagine diventano il rifiuto: annotato). `percorsoErrore` in
  `banco.mjs`: nelle risposte d'errore di tutti gli scenari il segmento dopo `/w/` diventa `<token>`
  (`TestPercorsoErroreSenzaToken`).
- `docs/SVILUPPO.md`: sezione della 162.

## Revisione

0 ALTA, 1 MEDIA (il token sarebbe finito nel rapporto del banco se una pagina `/w/` avesse dato ≥400: mascherato), 4 BASSE
(revisione più alta non sigillata, altra vendita con più revisioni, errore del database nella seconda query: test
aggiunti; scadenza dello scenario annotata). Test temporaneo di concorrenza del revisore (60 letture con revoca e
correzione, `-race` ×3): pulito.

## Mutazioni

Revisore: **31 provate, 29 valide, 20 uccise, 4 equivalenti, 5 vive**; le vive rifatte dopo le correzioni muoiono, una
variante in più (JOIN del sigillo tolta dalla parte principale di `queryCorrente`) è equivalente.

## Banco — rosso due volte sulla nota 8, aspetta Stefano

Con il «memoria libera» del coordinatore (Strata spenta, 28 GB, disco al 77%). Guardia mai scattata (minimo ~26,6 GiB).
- **s162a:** HTTP verde (113 scenari, 1518 passi, 0 inattese); browser 52 scenari, 104 viste, **41 inattese e 2 errori**,
  tutti di scenari estranei (`consegne-solleciti` 37, `vendite-revoca-link` 4), standalone con «Database busy» /
  «database is locked» (nota 8). Righe in `to-be-deleted-after-use/slice-162/nota8-s162a.txt`.
- **s162b** (l'unica ripetizione, istanza nuova): HTTP verde (stessi numeri); browser **96 inattese e 3 errori**, di nuovo
  estranei (`testi-invii` 92, `storico-correzioni` 4), standalone con la nota 8. Righe in `nota8-s162b.txt`.
- **`garanzia-pubblica`, lo scenario nuovo, è verde in tutti e due i giri.** `banco giu`: «AVANZI: nessuno» tutte e due.
- Copertura senza esito del banco verde.

## Per il manuale (168)

- Dopo una correzione, il QR vecchio mostra «Versione sostituita» con il link «Consulta la versione corrente», che apre la
  versione più recente con lo stato attuale della garanzia.
- Se revochi il link della versione più recente, «Consulta la versione corrente» sparisce da tutti i QR della vendita;
  ogni QR continua ad aprire la sua versione. Il QR della versione revocata mostra «Documento non disponibile».
- Una nuova correzione fa tornare il link alla versione corrente su tutti i QR non revocati.
- Vendita resa o rimborsata: rossa anche nella versione corrente; riaperta torna verde. Nel cestino: «Documento non
  disponibile» finché non la ripristini.
