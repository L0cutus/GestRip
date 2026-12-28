# 262 — Il testo sui brevetti di libwebp nelle licenze dei componenti

- **Via:** lavoro di giorno del 28/12/2026 (C-124). Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-257.
- **Voce:** nessuna dell'inventario. **Banco:** non serve, il diff non tocca il programma `gestrip`: solo `tools/notices`, `THIRD_PARTY_NOTICES` e documenti.
- **Modello:** scritta dal capo-slice (Opus). Revisione: Codex (gpt-6.3-astra) in sola lettura, 2 medie e 1 bassa, tutte corrette; secondo giro «si unisce».

## Cosa cambia
- `THIRD_PARTY_NOTICES` riporta il file PATENTS di libwebp (concessione dei brevetti di Google), che il modulo Go con libwebp dentro non porta.
- Il generatore ha i testi «aggiunti»: nome, indirizzo d'origine, impronta e testo. Se il testo non ha più quell'impronta la generazione si ferma.
- Tolta la frase che prometteva la cartella `licenses/` di llama.cpp: oggi nessuno la mette. Si fa con la 231. E non dice più che il programma «lo mette l'installazione».

## Fonte
`https://chromium.googlesource.com/webm/libwebp/+/refs/tags/v1.6.0/PATENTS`, scaricato il 28/12/2026; lo specchio su GitHub è identico.
SHA-256: `cc3273e0694ea5896145e0677699b53471b03ea43021ddc50e7923fbb9f5023c`.

## File toccati
`tools/notices/elenco.go`, `notices.go`, `notices_test.go`; `THIRD_PARTY_NOTICES` (rigenerato); `docs/SVILUPPO.md`, questa ricevuta e, in un commit a
parte, quella della 256. Nessun file di `serve`, pagine o rotte.

## Prove e mutazioni
- Due test nuovi: un testo aggiunto non vale come licenza per i titolari del codice; testo al suo posto, e quattro modi di essere sbagliato che fermano la generazione. Il file nel repo è quello generato.
- Mutazioni: 5 valide, 5 uccise (impronta, nome, fonte, testo non scritto, controllo dei titolari dopo l'aggiunta).

## Per il manuale
Niente.
