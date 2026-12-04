-- Revisioni, foto delle revisioni, sigilli e revoche delle vendite non si riscrivono con un INSERT (slice 153, D-149,
-- VEN-15). I trigger d'immutabilità della 0009 fermano UPDATE e DELETE, ma non INSERT OR REPLACE (o REPLACE INTO, o
-- un'altra risoluzione REPLACE): SQLite toglie la riga in conflitto senza far scattare i trigger di cancellazione quando
-- recursive_triggers è spento (com'è nel Go e nello standalone). Così si poteva cambiare l'ora di un sigillo o il motivo di
-- una revoca, spostarli su un'altra revisione riusando l'id, o togliere il sigillo all'ultima revisione, riscriverla e
-- risigillarla. Questi trigger rifiutano PRIMA dell'inserimento una riga che ne troverebbe già una con lo stesso id o la
-- stessa chiave naturale: nessun INSERT legittimo (emissione, correzione, import, che scrive in un database vuoto) scrive
-- una riga già presente, quindi non tolgono niente. Un INSERT senza id ha NEW.id che non è di nessuna riga. Vale per
-- ogni INSERT: anche INSERT OR IGNORE e ON CONFLICT DO NOTHING su una riga già presente vanno in ABORT invece di non fare
-- niente (il trigger scatta prima della risoluzione del conflitto); nessun codice li usa su queste tabelle. Solo Go
-- (importer.TriggerSoloGo): lo standalone ha gli stessi trigger della 0009 e lo stesso limite.

CREATE TRIGGER revisioni_vendite_nessuna_riscrittura BEFORE INSERT ON revisioni_vendite
WHEN EXISTS (SELECT 1 FROM revisioni_vendite r WHERE r.id = NEW.id)
  OR EXISTS (SELECT 1 FROM revisioni_vendite r WHERE r.vendita_id = NEW.vendita_id AND r.numero_revisione = NEW.numero_revisione)
  OR EXISTS (SELECT 1 FROM revisioni_vendite r WHERE r.hash_token_pubblico = NEW.hash_token_pubblico)
BEGIN
  SELECT RAISE(ABORT, 'le revisioni delle vendite non si riscrivono');
END;

CREATE TRIGGER foto_revisioni_vendite_nessuna_riscrittura BEFORE INSERT ON foto_revisioni_vendite
WHEN EXISTS (SELECT 1 FROM foto_revisioni_vendite f WHERE f.id = NEW.id)
  OR EXISTS (SELECT 1 FROM foto_revisioni_vendite f WHERE f.revisione_vendita_id = NEW.revisione_vendita_id AND f.posizione = NEW.posizione)
BEGIN
  SELECT RAISE(ABORT, 'le foto delle revisioni non si riscrivono');
END;

CREATE TRIGGER sigilli_revisioni_vendite_nessuna_riscrittura BEFORE INSERT ON sigilli_revisioni_vendite
WHEN EXISTS (SELECT 1 FROM sigilli_revisioni_vendite s WHERE s.id = NEW.id)
  OR EXISTS (SELECT 1 FROM sigilli_revisioni_vendite s WHERE s.revisione_vendita_id = NEW.revisione_vendita_id)
BEGIN
  SELECT RAISE(ABORT, 'i sigilli delle revisioni non si riscrivono');
END;

CREATE TRIGGER revoche_revisioni_vendite_nessuna_riscrittura BEFORE INSERT ON revoche_revisioni_vendite
WHEN EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.id = NEW.id)
  OR EXISTS (SELECT 1 FROM revoche_revisioni_vendite k WHERE k.revisione_vendita_id = NEW.revisione_vendita_id)
BEGIN
  SELECT RAISE(ABORT, 'le revoche delle revisioni non si riscrivono');
END;
