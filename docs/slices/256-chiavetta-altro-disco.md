# 256 — La chiavetta dei backup deve stare su un disco davvero diverso da quello dei dati

- **Via:** lavoro di giorno del 28/12/2026 (C-124), corsia C. Perimetro approvato dal coordinatore prima del codice. **Decisione:** D-252.
- **Voce:** 9, punto (a), di `docs/domande-aperte.md`. **Banco:** verde il 28/12, insieme alla 263 (195 scenari: 133 HTTP e 62 nel browser; differenze inattese 0, errori 0, non provati 0), 31 minuti.
- **Modello:** implementatore Codex (gpt-6.3-astra), tre giri; revisore Opus, due giri; prove intere rilanciate dal revisore e dal capo-slice.

## Cosa cambia
Prima si confrontavano solo i nomi `/dev/…`: un'altra partizione dello stesso disco passava per una chiavetta. Ora il programma risale in `/sys` ai
dischi fisici dei dati e della chiavetta (partizioni, LVM, LUKS, RAID, btrfs) e vuole due insiemi noti e senza dischi in comune.
Se non riesce a capire su quale disco sta uno dei due, il backup non si fa e il messaggio dice quale lato e perché. Loop e zram sono sempre rifiutati.
Passano NVMe in multipath (solo se collegati via PCIe), scsi_debug e NTFS con ntfs-3g (`fuseblk`), ma solo se il disco si trova dal numero del
dispositivo, mai dal nome scritto come sorgente. Un secondo disco interno passa, come prima. `-cartella` non cambia.
Lo stesso controllo vale per il backup della notte, la prova di ripristino, `aggiorna` e `torna-indietro`. La regola della cifratura è identica: la
parte comune sta in `internal/disco`.

## File toccati
`internal/disco/volume.go` (nuovo), `internal/apparecchio/volume.go`; in `internal/backup` `chiavetta.go`, `dischi_linux.go` e `rifiuto_disco.go`
(nuovi), `giro.go`, `notturno.go`, `prova.go`, `stato.go`, `sistema_altri.go`; `cmd/gestrip/aggiorna.go`, `torna_indietro.go`; i test accanto.

## Prove e mutazioni
- Test con un `/sys` finto, visti rossi prima. Sul `/sys` vero di pc-fisso i sei montaggi sono riconosciuti bene.
- Prima revisione: 44 mutazioni valide, 26 uccise. Seconda: 48 valide, 43 uccise (comprese le 18 vive prima); delle 5 vive, 3 senza effetto e 2 chiuse
  con un test nel terzo giro.

## Limiti
- Mai provato con una vera chiavetta NTFS, un vero NVMe multipath o un eMMC: percorsi dedotti.
- Due namespace dello stesso NVMe passano come dischi diversi. bcache, md con nome e btrfs con sorgente `/dev/root` sono rifiutati.
- I backup «ok» già registrati da una partizione dello stesso disco restano validi.

## Per il manuale
- La chiavetta dei backup deve essere un disco diverso da quello dei dati: un'altra partizione dello stesso disco non va bene, e il programma lo dice.
- Se il programma non capisce su quale disco sta la chiavetta, il backup non si fa e il riquadro rosso dice il motivo.
- Un secondo disco dentro il PC protegge dal guasto ma non dal furto: la chiavetta va tolta e portata via.

## Codice provato dal banco e codice pubblicato
Dopo il banco (codice `496623d`, commit locale con 256 e 263) sono cambiati i documenti e tre commenti `//lint:ignore ST1005` in
`internal/backup/chiavetta.go`, per staticcheck: `git diff 496623d 584fd21 -- . ':!docs'` dà solo quelle tre righe.
Impronta SHA-256 del resto, uguale per i due (elenco `git ls-tree -r` senza `docs/`, con `chiavetta.go` contato senza quei commenti):
`d8199245c10fd30079f54f5f750d40abf7424bb90f93ecc70b56ccee56128113`.
