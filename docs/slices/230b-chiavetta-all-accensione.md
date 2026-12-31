# Slice 230b: la chiavetta già inserita all'accensione (D-304)

Script, prove e documenti. Nessuna modifica al codice Go del programma, niente banco.

**Il difetto.** Con il disco cifrato la chiavetta compare mentre si aspetta la password. Passando al sistema vero systemd la tiene «in attivazione» (`device_coldplug`, systemd 259), e
le dipendenze di un dispositivo partono solo se era inattivo: `WantedBy=` del dispositivo non scattava. GestRip partiva, i backup fallivano. In macchina virtuale: 0 montaggi su 7 accensioni.

**Il rimedio.** `chiavetta.sh` scrive e abilita anche `gestrip-chiavetta-avvio.service`: se la chiavetta c'è (`ConditionPathExists=`) mette in coda lo stesso montaggio prima di GestRip e
della notte. L'aggancio al dispositivo resta. Motivi riga per riga in `deploy/README.md`, «chiavetta.sh».

- Rilanciato su un PC della 230 aggiunge solo il servizio. Con una chiavetta nuova cambiano tutte e due le unità. I messaggi di «NON RIUSCITO» dicono quali delle due sono rimaste.
- Il minuto massimo non cambia: `--no-block`, e un montaggio già in corso non riparte.
- Scartato `multi-user.target` in `WantedBy=` del montaggio: senza chiavetta GestRip aspettava.

**Prove.** `TestChiavetta…` nella cartella finta. `TestChiavettaConSystemdVero`: spento GestRip e smontata la chiavetta, che resta inserita, si avviano insieme le unità abilitate all'accensione;
senza il rimedio è rossa (visto). Imita un dispositivo già presente, **non** la fase della password: quella è provata a mano in una macchina virtuale usa e getta (Ubuntu 26.04.1, LUKS2, chiavetta
USB finta):

| Accensione | Esito |
|---|---|
| chiavetta inserita, script della 230 | 0 su 2 montata |
| chiavetta inserita, script nuovo | 11 su 11 (5 dopo la revisione), GestRip dopo il montaggio |
| senza chiavetta | 6 su 6 (3 dopo la revisione) GestRip parte in meno di 3 secondi dall'avvio del sistema |
| inserita da 1,5 a 5 secondi dopo la password | 7 su 7 montata |

Le righe «script nuovo» e «senza chiavetta» sono state ripetute dopo le correzioni della revisione; l'ultima no, ma le due unità sono rimaste identiche. Dopo quelle accensioni è cambiato solo un controllo dello script prima di scrivere.

Mutazioni: 81 su 81.

**Revisione.** Codex, due giri: 1 alto e 3 medi, poi 1 medio e 1 basso sulle correzioni, corretti e non riletti. Corretti: il messaggio che poteva dire di togliere un servizio già presente, la prova del doppio aggancio che non guardava il secondo. Il
fallimento a metà di `reenable` si ripara rilanciando, e ora il messaggio lo dice. Non seguito `JobTimeoutSec=` sul montaggio: 90 secondi con un comando bloccato nel kernel valgono già dalla 230,
e quel limite conterebbe anche allo spegnimento. È scritto in `deploy/README.md`.

**Mai provati:** una chiavetta vera, un mini PC vero, un blackout durante la scrittura, archivi di grandezza vera.

**Esito:** `scripts/check` 0, con l'esito del banco della 291.

**Per il manuale:** capitolo 15, la password del disco dopo un'accensione.
