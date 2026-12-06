-- L'accesso storico dei vecchi QR del Flask (/g/<id_flask>) vuole la revisione 1 sigillata (slice 166, VEN-31, D-161).
-- È sales_legacy_access_requires_seal_update dello standalone (20260919120000) con i nomi del Go: una MODIFICA che dà un
-- id_flask a una vendita, o gliene cambia uno, o le riaccende l'accesso storico, è rifiutata se la vendita non ha la
-- revisione 1 sigillata. Come lo standalone scatta solo sul passaggio (accesso prima spento, o id_flask diverso da prima) e
-- lascia all'indice unico vendite_id_flask il rifiuto di un id_flask già di un'altra vendita.
-- Il trigger sugli INSERT dello standalone (sales_legacy_access_requires_seal_insert) qui non c'è: l'import scrive le
-- vendite prima delle revisioni e dei sigilli (tabella per tabella), e lo farebbe cadere. Il controllo degli INSERT è
-- nell'import, dopo la copia e nella stessa transazione (importer, controllaAccessoFlask), con anche le foto della
-- revisione 1 uguali a quelle della vendita, come activate_imported_legacy_access/1. Nessun codice del Go modifica
-- id_flask o accesso_flask_spento_il: il trigger è una rete.

CREATE TRIGGER vendite_accesso_flask_richiede_sigillo
BEFORE UPDATE OF id_flask, accesso_flask_spento_il ON vendite
WHEN NEW.id_flask IS NOT NULL
  AND NEW.accesso_flask_spento_il IS NULL
  AND (OLD.accesso_flask_spento_il IS NOT NULL OR OLD.id_flask IS NOT NEW.id_flask)
  AND NOT EXISTS (SELECT 1 FROM vendite altra WHERE altra.id != NEW.id AND altra.id_flask = NEW.id_flask)
  AND NOT EXISTS (
    SELECT 1
    FROM revisioni_vendite r
    JOIN sigilli_revisioni_vendite s ON s.revisione_vendita_id = r.id
    WHERE r.vendita_id = NEW.id AND r.numero_revisione = 1
  )
BEGIN
  SELECT RAISE(ABORT, 'l''accesso storico di una vendita vuole la revisione 1 sigillata');
END;
