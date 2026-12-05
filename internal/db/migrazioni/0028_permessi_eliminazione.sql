-- L'eliminazione definitiva di una vendita dal cestino (slice 159, T4.12, VEN-18), come le migrazioni 20260917210000
-- (enable_permanent_sale_purge) e 20260918140000 dello standalone a go-baseline: la tabella dei permessi temporanei e i
-- trigger di cancellazione di revisioni, foto delle revisioni, sigilli e revoche rifatti con l'eccezione del permesso.
--
-- Il permesso esiste solo dentro la transazione dell'eliminazione definitiva (buste.EliminaDefinitivamente): la scrive
-- prima di cancellare e la toglie prima del commit; ogni errore la porta via con il rollback. In una copia a riposo la
-- tabella è vuota (l'import dello standalone lo controlla: dati/permessi_eliminazione_presenti). Ogni altra
-- cancellazione incontra lo stesso rifiuto di prima, con lo stesso testo.
--
-- Differenze volute dallo standalone (**D-157**, coordinatore 05/12/2026, domande 1-3 della slice 159):
--   - famiglia solo 'sale' (CHECK): lo standalone non controlla il valore, ma solo le vendite hanno l'eccezione;
--   - il trigger delle **modifiche** delle revisioni (revisioni_vendite_immutabili_modifica) resta senza eccezione: lo
--     standalone la apre (20260917213000) per staccare il legame fra le revisioni prima di cancellarle; il Go invece le
--     cancella dalla più recente (prima quelle che nessun'altra nomina), così il permesso apre solo le DELETE (le
--     riscritture con INSERT OR REPLACE restano rifiutate dalla 0027);
--   - un permesso rimasto (che non può esserci) ferma ogni eliminazione di vendite, con una riga fissa nel registro.
--
-- I trigger mantengono il nome e il messaggio della 0009 (importer.Trigger li lega a quelli dello standalone).

CREATE TABLE permessi_eliminazione_definitiva (
  famiglia   TEXT    NOT NULL CHECK (famiglia IN ('sale')),
  id_risorsa INTEGER NOT NULL,
  PRIMARY KEY (famiglia, id_risorsa)
) STRICT;

DROP TRIGGER revisioni_vendite_immutabili_cancellazione;
CREATE TRIGGER revisioni_vendite_immutabili_cancellazione BEFORE DELETE ON revisioni_vendite
WHEN NOT EXISTS (
  SELECT 1 FROM permessi_eliminazione_definitiva p WHERE p.famiglia = 'sale' AND p.id_risorsa = OLD.vendita_id
)
BEGIN
  SELECT RAISE(ABORT, 'le revisioni delle vendite non si cancellano');
END;

DROP TRIGGER foto_revisioni_vendite_immutabili_cancellazione;
CREATE TRIGGER foto_revisioni_vendite_immutabili_cancellazione BEFORE DELETE ON foto_revisioni_vendite
WHEN NOT EXISTS (
  SELECT 1 FROM revisioni_vendite r
  JOIN permessi_eliminazione_definitiva p ON p.famiglia = 'sale' AND p.id_risorsa = r.vendita_id
  WHERE r.id = OLD.revisione_vendita_id
)
BEGIN
  SELECT RAISE(ABORT, 'le foto delle revisioni non si cancellano');
END;

DROP TRIGGER sigilli_revisioni_vendite_immutabili_cancellazione;
CREATE TRIGGER sigilli_revisioni_vendite_immutabili_cancellazione BEFORE DELETE ON sigilli_revisioni_vendite
WHEN NOT EXISTS (
  SELECT 1 FROM revisioni_vendite r
  JOIN permessi_eliminazione_definitiva p ON p.famiglia = 'sale' AND p.id_risorsa = r.vendita_id
  WHERE r.id = OLD.revisione_vendita_id
)
BEGIN
  SELECT RAISE(ABORT, 'i sigilli delle revisioni non si cancellano');
END;

DROP TRIGGER revoche_revisioni_vendite_immutabili_cancellazione;
CREATE TRIGGER revoche_revisioni_vendite_immutabili_cancellazione BEFORE DELETE ON revoche_revisioni_vendite
WHEN NOT EXISTS (
  SELECT 1 FROM revisioni_vendite r
  JOIN permessi_eliminazione_definitiva p ON p.famiglia = 'sale' AND p.id_risorsa = r.vendita_id
  WHERE r.id = OLD.revisione_vendita_id
)
BEGIN
  SELECT RAISE(ABORT, 'le revoche delle revisioni non si cancellano');
END;
