-- Le sessioni tenute sul server (slice 199, D-192, che aggiorna la D-31). Una riga per ogni accesso riuscito: l'impronta
-- SHA-256 del codice casuale del cookie (mai il codice), l'account e la scadenza, 30 giorni dall'accesso. Il cookie vale
-- solo se la sua riga c'è ancora: «Esci» la cancella, così una copia del cookie presa prima non vale più. La versione di
-- sessione dell'account resta («Termina tutte», disattivazione, reset). Le righe scadute si tolgono a ogni accesso.
-- Lo standalone non ce l'ha: l'import la lascia vuota, e al passaggio chi aveva una sessione aperta rifà l'accesso.
CREATE TABLE sessioni (
  impronta  BLOB    PRIMARY KEY,
  utente_id INTEGER NOT NULL REFERENCES utenti (id) ON DELETE CASCADE,
  scade_il  TEXT    NOT NULL CHECK (scade_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z'),
  creato_il TEXT    NOT NULL CHECK (creato_il GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]T[0-2][0-9]:[0-5][0-9]:[0-6][0-9].[0-9][0-9][0-9][0-9][0-9][0-9]Z')
) STRICT;

CREATE INDEX sessioni_utente ON sessioni (utente_id);
CREATE INDEX sessioni_scadenza ON sessioni (scade_il);
