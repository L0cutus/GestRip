# Slice 230: la chiavetta dei backup, montaggio fisso (D-303)

Script, unità, prove e documenti. Nessuna modifica al codice Go del programma, niente banco. UPS e chiavetta nuova senza tecnico (voce 67) restano fuori.

- `deploy/gestrip.service`: `ReadWritePaths=/var/lib/gestrip -/media/gestrip-backup`. Prima una chiavetta già inserita all'avvio era in sola lettura e il backup la rifiutava.
- `deploy/chiavetta.sh`: senza argomenti elenca; con l'UUID controlla, scrive l'unità di montaggio, prova a scrivere come `gestrip` e per ultima aggiunge `backup_chiavetta`,
  solo se manca. Non formatta e non cancella. exFAT o ext4; NTFS rifiutato. Riga per riga e con i motivi in `deploy/README.md`, «chiavetta.sh».
- `docs/guida-passaggio.md`: avviso in cima (comandi mai provati dal vivo) e passo 1.3 con i comandi. `docs/PIANO.md`, T5.4: l'ordine cambia solo per il primo negozio. Manuale, capitolo 11.

**Misurato** (31/12/2026, systemd 255 isolato, pc di sviluppo). Spegnimento durante le scritture: con `Before=` nessuna persa, senza 27 su 67 a chiavetta staccata. Montaggio
che ignora lo stop, con `TimeoutSec=30s`: GestRip parte dopo 60 s (accettato). Con `nofail` il resto del sistema non aspetta.

**Prove.** `TestChiavetta…` in una cartella finta. `TestChiavettaConSystemdVero` in CI (Ubuntu 26.04, systemd 259) con un disco `scsi_debug`: backup veri in exFAT ed ext4, presente e
assente all'avvio, tolta e rimessa, tolta con un file aperto, fermata durante una scrittura, montaggio appeso. Mutazioni: 69 su 69.

**NTFS no.** Condizione di D-303: solo se il backup vero passa in prova. Con `ntfs3` il backup riesce, ma sfilata e rimessa la chiavetta un archivio già confermato non si trovava più
(corsa 52931651095). Lo script rifiuta e propone exFAT.

**Letto in `internal/backup`, niente da cambiare:** file e cartella si sincronizzano prima del «riuscito», e un archivio a metà (`.pending`) si toglie al giro dopo. In lista la voce 104.

**Revisione.** Codex, tre giri. Primo: 5 alti, 7 medi, 2 bassi. Secondo: 9 chiusi, 5 a metà, 8 medi e 2 bassi nuovi. Terzo, sulle correzioni: 1 alto e 2 medi, tutti sul montaggio già presente (`montata_bene`), corretti e non riletti. Non seguiti: l'identità resta
l'UUID (una copia identica verrebbe montata, scritto nei documenti); in CI non si prova che `serve` usi la riga di configurazione, perché quel codice non cambia.

**Mai provati:** una chiavetta vera, un blackout durante la scrittura, l'avvio con il disco cifrato, archivi di grandezza vera, il disco che sparisce con il montaggio in coda, un Ubuntu con la scrivania.

**Esito:** `scripts/check` 0, con l'esito del banco della 291.

**Per il manuale:** capitolo 11, «La chiavetta»: formati, chi la prepara, tolta e rimessa.
