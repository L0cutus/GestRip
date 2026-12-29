-- Gli archivi di backup rimasti senza riga nel registro dopo un ritorno alla versione di prima (slice 271, D-265 e
-- D-268). Solo Go (importer.TabelleSoloGo). Il ritorno riporta il database a prima dell'aggiornamento: gli archivi
-- fatti dopo restano sulla chiavetta e sul server, ma verifiche_backup non li conosce più e la rotazione non li
-- toglierebbe mai. gestrip serve ne copia qui le righe dal database messo da parte dal ritorno.
--
-- Perché una tabella nuova e non una colonna in verifiche_backup: chi sblocca le cancellazioni dopo un import (D-11) e
-- chi sceglie i 7 + 4 (D-114) legge verifiche_backup, e queste righe non deve vederle mai. Le leggono solo la
-- rotazione, per togliere un archivio scaduto, e il messaggio della chiavetta piena (db/archivi_rotazione.go).
-- Il ripristino la svuota con gli altri registri dei backup.
--
-- Una riga per archivio e per ritorno, mai tolta: copiarla di nuovo non fa niente (UNIQUE). Colonne:
--   - destinazione, archivio, sha256, byte, catturato_il: come in verifiche_backup;
--   - ritorno: l'id dell'operazione, dal nome dei dati messi da parte; ritornato_il: quando;
--   - scade_il: 90 giorni dopo, la stessa conservazione dei dati messi da parte. Prima l'archivio non si tocca;
--   - provato_il: l'ultima volta che la rotazione ne ha cominciato a rileggere l'impronta (ne prova uno per backup
--     sulla chiavetta e uno per turno sul server, da quello provato meno di recente);
--   - tolto_il: scritto subito prima di cancellare l'archivio. Da allora quel percorso non si tocca più: un file che
--     ricompare lì l'ha messo qualcuno (o la corrente è mancata fra il segno e la cancellazione), e resta;
--   - diverso_il: quando l'impronta ricalcolata non è risultata sha256. Quel file non è il nostro archivio: resta, e
--     non si rilegge più.
CREATE TABLE archivi_solo_rotazione (
  id           INTEGER PRIMARY KEY AUTOINCREMENT,
  destinazione TEXT    NOT NULL CHECK (destinazione IN ('chiavetta', 'sftp')),
  archivio     TEXT    NOT NULL CHECK (length(archivio) > 1 AND substr(archivio, 1, 1) = '/'),
  sha256       TEXT    NOT NULL CHECK (length(sha256) = 64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
  byte         INTEGER NOT NULL CHECK (byte > 0),
  catturato_il TEXT    NOT NULL CHECK (catturato_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  ritorno      TEXT    NOT NULL CHECK (length(ritorno) = 32 AND ritorno NOT GLOB '*[^0-9a-f]*'),
  ritornato_il TEXT    NOT NULL CHECK (ritornato_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  scade_il     TEXT    NOT NULL CHECK (scade_il > ritornato_il AND scade_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  provato_il   TEXT    CHECK (provato_il IS NULL OR provato_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  tolto_il     TEXT    CHECK (tolto_il IS NULL OR tolto_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  diverso_il   TEXT    CHECK (diverso_il IS NULL OR diverso_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  UNIQUE (destinazione, archivio, sha256, byte, ritorno)
) STRICT;
