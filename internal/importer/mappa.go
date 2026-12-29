package importer

// Costruttori corti, così ogni riga della mappa sta su una riga.
func u(s, g string) Colonna    { return Colonna{Standalone: s, Go: g, Traduzione: Uguale} }
func ist(s, g string) Colonna  { return Colonna{Standalone: s, Go: g, Traduzione: Istante} }
func data(s, g string) Colonna { return Colonna{Standalone: s, Go: g, Traduzione: Data} }
func bool01(s, g string) Colonna {
	return Colonna{Standalone: s, Go: g, Traduzione: Booleano}
}
func js(s, g string) Colonna { return Colonna{Standalone: s, Go: g, Traduzione: JSON} }

func (c Colonna) nota(n string) Colonna { c.Nota = n; return c }

var (
	id         = u("id", "id")
	creato     = ist("inserted_at", "creato_il")
	aggiornato = ist("updated_at", "aggiornato_il")
)

// Mappa è la mappa di tutte le tabelle dello standalone a go-baseline (6eb93ed), nell'ordine in
// cui l'import le scrive (i genitori prima dei figli).
//
// Regole comuni a tutte le righe:
//   - id: gli stessi numeri dello standalone (l'audit nomina le righe per numero); l'import porta
//     sqlite_sequence di ogni tabella a max(seq dello standalone, max id);
//   - soldi in centesimi interi, come lo standalone (e accanto il testo libero dove lo
//     standalone lo tiene: «vince il testo», OPS-03);
//   - gli stati e gli elenchi tengono le parole dello standalone (in inglese o in italiano come
//     sono), tranne il ruolo degli utenti, che il Go ha già tradotto;
//   - istanti in db.FormatoIstante: lo standalone li scrive con sei decimali e la Z (Ecto e il
//     trigger di Telegram), tranne la migrazione 20260918100000, che con strftime('%fZ') ne ha
//     scritti con tre (per esempio repairs.retention_started_at): l'import li riscrive; senza
//     zona solo nelle colonne di istantiSenzaZona (oggi sale_revision_photos.inserted_at);
//   - hash e sha256 vanno in colonne BLOB di tabelle STRICT, che rifiutano un TEXT. Lo standalone
//     non è STRICT e il suo trigger sul codice Flask fa CAST(… AS BLOB), quindi un hash salvato
//     come testo è possibile: l'import controlla typeof() di ogni colonna BLOB e lo riporta.
var Mappa = []Tabella{
	{Standalone: "users", Go: "utenti", Colonne: []Colonna{
		id,
		{Standalone: "email", Go: "email", Traduzione: Email},
		u("password_hash", "hash_password").nota("PBKDF2 dello standalone, si porta (OPS-02 per il Go); NULL = invito in attesa"),
		bool01("active", "attivo"),
		{Standalone: "role", Go: "ruolo", Traduzione: Ruolo},
		u("display_name", "nome_visibile"),
		ist("last_login_at", "ultimo_accesso_il"),
		ist("deactivated_at", "disattivato_il"),
		creato, aggiornato,
		u("session_version", "versione_sessione").nota("si porta il numero; i cookie dello standalone comunque non valgono nel Go"),
	}},
	{Standalone: "user_invitations", Go: "inviti_utenti", Colonne: []Colonna{
		id,
		u("user_id", "utente_id"),
		u("token_hash", "hash_token"),
		ist("expires_at", "scade_il"),
		ist("accepted_at", "accettato_il"),
		ist("revoked_at", "revocato_il"),
		creato, aggiornato,
	}},
	{Standalone: "password_resets", Go: "reset_password", Colonne: []Colonna{
		id,
		u("user_id", "utente_id"),
		u("token_hash", "hash_token"),
		ist("expires_at", "scade_il"),
		ist("used_at", "usato_il"),
		ist("revoked_at", "revocato_il"),
		u("ip", "ip"),
		u("channel", "canale").nota("«console» è del Go (D-04); lo standalone scrive telegram o email"),
		creato, aggiornato,
	}},
	{Standalone: "settings", Go: "impostazioni", Righe: "tutte le chiavi tranne ChiaviSegreteProvider", Colonne: []Colonna{
		u("key", "chiave").nota("la chiave resta quella dello standalone"),
		u("value", "valore"),
		ist("updated_at", "aggiornata_il"),
	}},
	{Standalone: "settings", Go: "segreti_provider", Righe: "solo le chiavi di ChiaviSegreteProvider (D-03)", Colonne: []Colonna{
		u("key", "nome"),
		u("value", "valore"),
		ist("updated_at", "aggiornato_il"),
	}},
	{Standalone: "audit_events", Go: "eventi_audit", Colonne: []Colonna{
		id,
		u("actor", "attore"),
		u("action", "azione"),
		u("resource", "risorsa"),
		u("resource_id", "id_risorsa"),
		u("outcome", "esito"),
		js("metadata", "dati"),
		u("ip", "ip"),
		u("user_agent", "user_agent"),
		creato,
	}},
	{Standalone: "shop_profiles", Go: "profilo_negozio", Colonne: []Colonna{
		id,
		u("scope", "ambito").nota("sempre 'default': una riga sola"),
		u("shop_name", "nome"),
		u("legal_name", "ragione_sociale"),
		u("address", "indirizzo"),
		u("postal_code", "cap"),
		u("city", "citta"),
		u("province", "provincia"),
		u("email", "email"),
		u("sales_email", "email_vendite"),
		u("phone", "telefono"),
		u("fiscal_id", "partita_iva").nota("nello standalone è la partita IVA (20261027200000)"),
		u("tax_code", "codice_fiscale"),
		u("warranty_terms", "condizioni_garanzia"),
		u("subtitle", "sottotitolo"),
		u("opening_hours", "orari"),
		u("instagram", "instagram"),
		u("facebook", "facebook"),
		u("website", "sito"),
		creato, aggiornato,
	}},
	{Standalone: "branding_assets", Go: "immagini_negozio", Colonne: []Colonna{
		id,
		u("kind", "tipo"),
		u("storage_key", "chiave"),
		u("original_filename", "nome_file"),
		u("mime_type", "tipo_mime"),
		u("byte_size", "byte"),
		u("sha256", "sha256"),
		ist("imported_at", "importata_il"),
	}},
	{Standalone: "customers", Go: "clienti", Colonne: []Colonna{
		id,
		u("name", "nome"),
		u("phone", "telefono"),
		creato, aggiornato,
	}},
	{Standalone: "bag_sequences", Go: "sequenze_buste", Colonne: []Colonna{
		u("year", "anno"),
		u("last_number", "ultimo_numero"),
	}},
	{Standalone: "oreficerie", Go: "oreficerie", Colonne: []Colonna{
		id.nota("la riga 1 è il negozio stesso (Oreficeria.is_b2b: id > 1 è un orefice)"),
		u("name", "nome"),
		u("phone", "telefono"),
	}},
	{Standalone: "artisans", Go: "artigiani", Colonne: []Colonna{
		id,
		u("name", "nome"),
		u("phone", "telefono"),
	}},
	{Standalone: "handovers", Go: "consegne_artigiani", Colonne: []Colonna{
		id,
		u("artisan_id", "artigiano_id"),
		ist("closed_at", "chiusa_il"),
		u("notes", "note"),
		creato, aggiornato,
	}},
	{Standalone: "ready_lots", Go: "lotti_avviso", Colonne: []Colonna{
		id,
		u("oreficeria_id", "oreficeria_id"),
		{Standalone: "token", Go: "hash_token", Traduzione: Impronta, Nota: "solo l'impronta SHA-256: il codice del link /lotto resta all'oreficeria (D-189)"},
		ist("sent_at", "inviato_il"),
		ist("closed_at", "chiuso_il"),
		ist("public_access_disabled_at", "accesso_pubblico_spento_il"),
		creato, aggiornato,
	}},
	{Standalone: "repairs", Go: "buste", Colonne: []Colonna{
		id,
		u("customer_id", "cliente_id"),
		u("customer_name_snapshot", "nome_cliente"),
		u("customer_phone_snapshot", "telefono_cliente"),
		u("bag_number", "numero"),
		data("accepted_on", "data_accettazione"),
		data("expected_on", "data_prevista"),
		u("expected_on_text", "data_prevista_testo"),
		data("ready_on", "data_pronta"),
		data("delivered_on", "data_consegna"),
		u("description", "descrizione"),
		u("public_notes", "note_pubbliche"),
		u("internal_notes", "note_interne"),
		u("status", "stato").nota("la famiglia dipende da compro_oro; «annullata» è di tutte e due"),
		bool01("compro_oro", "compro_oro"),
		u("estimate_cents", "preventivo_centesimi"),
		u("estimate_text", "preventivo_testo"),
		u("final_price_cents", "prezzo_centesimi"),
		u("final_price_text", "prezzo_testo"),
		u("extra_days", "giorni_in_piu"),
		u("oreficeria_id", "oreficeria_id"),
		u("artisan_id", "artigiano_id"),
		u("handover_id", "consegna_artigiano_id"),
		u("ready_lot_id", "lotto_avviso_id"),
		u("public_token_hash", "hash_token_pubblico"),
		u("public_token", "token_pubblico").nota("in chiaro come nello standalone, per riusare il link nei messaggi (CLI-22)"),
		ist("public_token_expires_at", "token_pubblico_scade_il"),
		ist("public_token_revoked_at", "token_pubblico_revocato_il"),
		u("legacy_public_code_hash", "hash_codice_flask"),
		ist("legacy_public_revoked_at", "codice_flask_revocato_il"),
		ist("pinned_at", "fissata_il"),
		u("pinned_at_legacy_text", "fissata_il_testo_flask"),
		bool01("attesa_cliente", "attesa_cliente"),
		u("attesa_dal", "attesa_dal").nota("testo libero del Flask, non un istante"),
		u("attesa_motivo", "attesa_motivo"),
		u("qr_code", "codice_qr"),
		ist("handed_over_at", "consegnata_artigiano_il"),
		ist("returned_from_artisan_at", "rientrata_artigiano_il"),
		u("artisan_notes", "note_artigiano"),
		ist("last_message_at", "ultimo_messaggio_il"),
		ist("messages_read_at", "messaggi_letti_il"),
		u("messages_legacy_text", "messaggi_testo_flask"),
		ist("thread_visible_from", "messaggi_visibili_dal"),
		ist("ready_notified_at", "avviso_pronta_il"),
		ist("quote_approved_at", "preventivo_accettato_il"),
		ist("quote_approved_read_at", "preventivo_accettato_letto_il"),
		ist("quote_rejected_at", "preventivo_rifiutato_il"),
		ist("quote_rejected_read_at", "preventivo_rifiutato_letto_il"),
		u("quote_rejected_reason", "preventivo_rifiuto_motivo"),
		u("signature_storage_key", "firma_chiave"),
		ist("signature_at", "firma_il"),
		u("signature_collected_by", "firma_ritirata_da"),
		u("signature_byte_size", "firma_byte"),
		ist("overdue_notified_at", "ritardo_avvisato_il"),
		ist("chase_notified_at", "sollecito_avvisato_il"),
		ist("link_inviato_at", "link_inviato_il"),
		u("customer_email", "email_cliente").nota("uguale: nessuna normalizzazione, il consenso è legato al testo (CLI-39)"),
		ist("email_confirmed_at", "email_confermata_il"),
		ist("email_ready_sent_at", "email_pronta_inviata_il"),
		ist("retention_started_at", "conservazione_iniziata_il"),
		ist("deleted_at", "cancellata_il"),
		creato, aggiornato,
	}},
	{Standalone: "repair_status_versions", Go: "versioni_stato_buste", Colonne: []Colonna{
		u("repair_id", "busta_id"),
		u("version", "versione"),
	}},
	{Standalone: "repair_photos", Go: "foto_buste", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("position", "posizione"),
		u("storage_key", "chiave"),
		u("original_filename", "nome_file"),
		u("mime_type", "tipo_mime"),
		u("byte_size", "byte"),
		u("sha256", "sha256"),
		bool01("is_bag", "foto_busta"),
		bool01("vis_customer", "visibile_cliente"),
		bool01("vis_artisan", "visibile_artigiano"),
		bool01("vis_orefice", "visibile_oreficeria"),
		ist("retention_compressed_at", "compressa_il"),
		creato, aggiornato,
	}},
	{Standalone: "repair_messages", Go: "messaggi_buste", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("author", "autore"),
		u("channel", "canale"),
		u("body", "testo"),
		ist("sent_at", "inviato_il"),
		creato, aggiornato,
	}},
	{Standalone: "artisan_reminders", Go: "solleciti_artigiani", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("artisan_id", "artigiano_id"),
		u("handover_id", "consegna_artigiano_id"),
		u("actor", "attore"),
		u("days_out", "giorni_fuori"),
		creato,
	}},
	{Standalone: "outgoing_messages", Go: "messaggi_in_uscita", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("channel", "canale"),
		u("party", "destinatario"),
		u("address", "indirizzo"),
		u("subject", "oggetto"),
		{Standalone: "body", Go: "testo", Traduzione: SenzaCodiceLotto, Nota: "i codici dei link dei lotti mascherati (slice 198, " +
			"D-189): «/lotto/<codice>» diventa «/lotto/…», così il codice non resta nella lista degli invii della scheda"},
		u("status", "stato").nota("le righe 'queued' restano ferme finché il titolare non decide (D-27)"),
		u("attempts", "tentativi"),
		ist("next_attempt_at", "prossimo_tentativo_il"),
		ist("queued_at", "accodato_il"),
		ist("accepted_at", "accettato_il"),
		ist("failed_at", "fallito_il"),
		u("provider_reference", "riferimento_provider"),
		u("last_error", "ultimo_errore"),
		u("parse_mode", "formato"),
		js("reply_markup", "tastiera"),
	}},
	{Standalone: "ready_notice_events", Go: "eventi_avviso_pronta", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("event", "evento"),
		u("channel", "canale"),
		u("outgoing_message_id", "messaggio_in_uscita_id"),
		u("actor", "attore"),
		ist("occurred_at", "avvenuto_il"),
		creato, aggiornato,
	}},
	{Standalone: "quote_decision_events", Go: "eventi_preventivo", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("event", "evento"),
		u("party", "parte"),
		u("reason", "motivo"),
		u("actor", "attore"),
		ist("occurred_at", "avvenuto_il"),
		creato, aggiornato,
	}},
	{Standalone: "delivery_signature_events", Go: "eventi_firma_consegna", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("event", "evento"),
		u("storage_key", "chiave"),
		u("collected_by", "ritirata_da"),
		u("actor", "attore"),
		ist("occurred_at", "avvenuto_il"),
		creato, aggiornato,
	}},
	{Standalone: "telegram_subscriptions", Go: "iscrizioni_telegram", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("chat_id", "chat_id"),
		bool01("consent", "consenso"),
		ist("linked_at", "collegata_il"),
		ist("consent_at", "consenso_il"),
		ist("stopped_at", "fermata_il"),
		u("stop_reason", "motivo_fermata"),
		creato, aggiornato,
	}},
	{Standalone: "telegram_link_tokens", Go: "token_telegram", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("token_hash", "hash_token"),
		ist("expires_at", "scade_il"),
		creato,
	}},
	{Standalone: "dettati_addestramento", Go: "dettati_addestramento", Colonne: []Colonna{
		id,
		u("repair_id", "busta_id"),
		u("testo", "testo"),
		js("proposta", "proposta").nota("TEXT nella migrazione, :map nello schema Ecto: JSON"),
		u("modello", "modello"),
		creato,
	}},
	{Standalone: "dettati_esclusioni", Go: "dettati_esclusioni", Colonne: []Colonna{
		id,
		u("customer_id", "cliente_id"),
		creato,
	}},
	{Standalone: "courtesy_document_sequences", Go: "sequenze_documenti_cortesia", Colonne: []Colonna{
		u("year", "anno"),
		u("last_number", "ultimo_numero"),
	}},
	{Standalone: "sales", Go: "vendite", Colonne: []Colonna{
		id,
		data("sale_on", "data_vendita"),
		u("channel", "canale"),
		u("item_description", "descrizione"),
		u("serial_number", "numero_serie"),
		u("price_cents", "prezzo_centesimi"),
		u("price_text", "prezzo_testo"),
		u("warranty_months", "mesi_garanzia"),
		u("buyer_display_name", "acquirente_nome"),
		u("buyer_address", "acquirente_indirizzo"),
		u("buyer_postal_code", "acquirente_cap"),
		u("buyer_city", "acquirente_citta"),
		u("buyer_province", "acquirente_provincia"),
		u("buyer_email", "acquirente_email"),
		u("buyer_phone", "acquirente_telefono"),
		u("buyer_fiscal_id", "acquirente_id_fiscale"),
		u("internal_notes", "note_interne"),
		u("status", "stato"),
		u("document_year", "anno_documento"),
		u("document_number", "numero_documento"),
		ist("issued_at", "emessa_il"),
		data("closed_on", "data_chiusura"),
		u("closed_reason", "motivo_chiusura"),
		u("legacy_id", "id_flask"),
		ist("legacy_access_disabled_at", "accesso_flask_spento_il"),
		u("legacy_source_status", "stato_flask"),
		ist("deleted_at", "cancellata_il"),
		creato, aggiornato,
	}},
	{Standalone: "sale_revisions", Go: "revisioni_vendite", Colonne: []Colonna{
		id,
		u("sale_id", "vendita_id"),
		u("previous_revision_id", "revisione_precedente_id"),
		u("revision_number", "numero_revisione"),
		u("document_year", "anno_documento"),
		u("document_number", "numero_documento"),
		data("sale_on", "data_vendita"),
		u("channel", "canale"),
		u("item_description", "descrizione"),
		u("serial_number", "numero_serie"),
		u("price_cents", "prezzo_centesimi"),
		u("price_text", "prezzo_testo"),
		u("warranty_months", "mesi_garanzia"),
		data("warranty_start_on", "garanzia_dal"),
		data("warranty_end_on", "garanzia_al"),
		u("buyer_display_name", "acquirente_nome"),
		u("buyer_address", "acquirente_indirizzo"),
		u("buyer_postal_code", "acquirente_cap"),
		u("buyer_city", "acquirente_citta"),
		u("buyer_province", "acquirente_provincia"),
		u("buyer_email", "acquirente_email"),
		u("buyer_phone", "acquirente_telefono"),
		u("buyer_fiscal_id", "acquirente_id_fiscale"),
		u("seller_shop_name", "venditore_nome"),
		u("seller_legal_name", "venditore_ragione_sociale"),
		u("seller_address", "venditore_indirizzo"),
		u("seller_postal_code", "venditore_cap"),
		u("seller_city", "venditore_citta"),
		u("seller_province", "venditore_provincia"),
		u("seller_email", "venditore_email"),
		u("seller_sales_email", "venditore_email_vendite"),
		u("seller_phone", "venditore_telefono"),
		u("seller_fiscal_id", "venditore_partita_iva"),
		u("warranty_terms", "condizioni_garanzia"),
		u("public_token_hash", "hash_token_pubblico"),
		ist("public_token_expires_at", "token_pubblico_scade_il"),
		ist("issued_at", "emessa_il"),
		creato,
	}},
	{Standalone: "sale_photos", Go: "foto_vendite", Colonne: []Colonna{
		id,
		u("sale_id", "vendita_id"),
		u("position", "posizione"),
		u("storage_key", "chiave"),
		u("original_filename", "nome_file"),
		u("mime_type", "tipo_mime"),
		u("byte_size", "byte"),
		u("sha256", "sha256"),
		creato,
	}},
	{Standalone: "sale_revision_photos", Go: "foto_revisioni_vendite", Colonne: []Colonna{
		id,
		u("sale_revision_id", "revisione_vendita_id"),
		u("position", "posizione"),
		u("storage_key", "chiave"),
		u("original_filename", "nome_file"),
		u("mime_type", "tipo_mime"),
		u("byte_size", "byte"),
		u("sha256", "sha256"),
		creato,
	}},
	{Standalone: "sale_revision_seals", Go: "sigilli_revisioni_vendite", Colonne: []Colonna{
		id,
		u("sale_revision_id", "revisione_vendita_id"),
		ist("sealed_at", "sigillata_il"),
	}},
	{Standalone: "sale_revision_revocations", Go: "revoche_revisioni_vendite", Colonne: []Colonna{
		id,
		u("sale_revision_id", "revisione_vendita_id"),
		u("reason", "motivo"),
		ist("revoked_at", "revocata_il"),
	}},
	{Standalone: "emergency_events", Go: "eventi_emergenza", Colonne: []Colonna{
		id,
		ist("started_at", "iniziato_il"),
		ist("closed_at", "chiuso_il"),
		u("reason", "motivo"),
		u("recorder_serial", "matricola_registratore"),
		u("notes", "note"),
		u("opened_by", "aperto_da"),
		u("closed_by", "chiuso_da"),
		u("open_lock", "blocco_aperto").nota("sempre 1: l'indice unico parziale sugli eventi aperti ne lascia uno solo"),
		creato, aggiornato,
	}},
	{Standalone: "emergency_entries", Go: "righe_emergenza", Colonne: []Colonna{
		id,
		u("emergency_event_id", "evento_emergenza_id"),
		u("document_year", "anno_documento"),
		u("number", "numero"),
		u("description", "descrizione"),
		u("gross_cents", "lordo_centesimi"),
		u("vat_rate_percent", "aliquota_iva"),
		u("taxable_cents", "imponibile_centesimi"),
		u("vat_cents", "iva_centesimi"),
		u("payment_method", "pagamento"),
		u("customer_name", "nome_cliente"),
		u("repair_id", "busta_id"),
		u("reversal_of_id", "storno_di_id"),
		u("charge_round", "giro_addebito"),
		u("actor", "attore"),
		creato,
	}},
	{Standalone: "job_runs", Go: "esecuzioni_lavori", Colonne: []Colonna{
		id,
		u("job", "lavoro"),
		u("trigger", "avvio"),
		u("outcome", "esito"),
		ist("ran_at", "eseguito_il"),
		data("scheduled_for", "giorno").nota("il giorno del negozio, Europe/Rome"),
		u("notices", "avvisi"),
		u("messages", "messaggi"),
		u("detail", "dettaglio"),
	}},
	{Standalone: "media_deletion_jobs", Go: "cancellazioni_media", Colonne: []Colonna{
		u("storage_key", "chiave"),
		creato,
	}},
	{Standalone: "historical_documents", Go: "documenti_storici", Colonne: []Colonna{
		id,
		u("source_filename", "nome_file_flask"),
		u("storage_key", "chiave"),
		u("byte_size", "byte"),
		u("sha256", "sha256"),
		creato,
	}},
	{Standalone: "legacy_import_mappings", Go: "corrispondenze_import_flask", Nota: "provenienza dell'import Flask→standalone (OPS-04 di allora): si tiene come dati", Colonne: []Colonna{
		id,
		u("source_table", "tabella_flask"),
		u("source_id", "id_flask"),
		u("target_table", "tabella_standalone").nota("nomi delle tabelle dello standalone, lasciati così: è storia"),
		u("target_id", "id_standalone").nota("gli id dello standalone sono quelli del Go"),
		creato,
	}},
	{Standalone: "legacy_import_captures", Go: "cattura_import_flask", Nota: "la cattura del Flask da cui viene lo standalone (OPS-04 di allora): si tiene come dati", Colonne: []Colonna{
		u("id", "id").nota("sempre 1"),
		u("source_size", "byte_sorgente"),
		u("source_sha256", "sha256_sorgente"),
		js("sidecars_json", "file_accanto_json"),
		u("capture_sha256", "sha256_cattura"),
		creato,
	}},

	// Scartate.
	{Standalone: "permanent_deletion_permits", Nota: "nessun dato: le righe esistono solo dentro la transazione di " +
		"eliminazione definitiva e vi tornano indietro con essa, quindi in una copia a riposo è vuota (l'import controlla che lo sia). " +
		"Nel Go è permessi_eliminazione_definitiva (slice 159, VEN-18, migrazione 0028), che l'import lascia vuota (TabelleSoloGo)"},
	{Standalone: "schema_migrations", Nota: "le migrazioni di Ecto: il Go ha le sue (PIANO §1.4); la presenza della colonna version " +
		"è ciò che fa riconoscere un database dello standalone (db.Migra)"},
	{Standalone: "sqlite_sequence", Nota: "tabella interna di SQLite per AUTOINCREMENT: non si copia come tabella, ma l'import porta " +
		"il seq di ogni tabella a max(seq dello standalone, max id), così un id non si riusa mai (PIANO T2)"},
}

// ColonnaMedia è una colonna dello standalone che nomina un file della cartella media con il suo
// indirizzo di contenuto (slice 023), con le colonne della stessa riga che ne dicono lo SHA-256
// (BLOB di 32 byte) e la dimensione, dove ci sono.
type ColonnaMedia struct {
	Tabella, Chiave, Sha256, Byte string
	// Facoltativo: il file può non esserci più. È la coda delle cancellazioni: lo standalone
	// cancella il file e poi la riga (MediaStore.delete_one_pending).
	Facoltativo bool
}

// ColonneMedia sono tutte le colonne dello standalone che nominano un file (le stesse di
// MediaStore.referenced? più la coda delle cancellazioni), nell'ordine del report: logo e icone,
// firme della busta e dei loro eventi, foto delle buste, delle vendite e delle revisioni, documenti
// storici, coda delle cancellazioni.
var ColonneMedia = []ColonnaMedia{
	{Tabella: "branding_assets", Chiave: "storage_key", Sha256: "sha256", Byte: "byte_size"},
	{Tabella: "repairs", Chiave: "signature_storage_key", Byte: "signature_byte_size"},
	{Tabella: "repair_photos", Chiave: "storage_key", Sha256: "sha256", Byte: "byte_size"},
	{Tabella: "delivery_signature_events", Chiave: "storage_key"},
	{Tabella: "sale_photos", Chiave: "storage_key", Sha256: "sha256", Byte: "byte_size"},
	{Tabella: "sale_revision_photos", Chiave: "storage_key", Sha256: "sha256", Byte: "byte_size"},
	{Tabella: "historical_documents", Chiave: "storage_key", Sha256: "sha256", Byte: "byte_size"},
	{Tabella: "media_deletion_jobs", Chiave: "storage_key", Facoltativo: true},
}

// TabelleSoloGo sono le tabelle del Go che non vengono dallo standalone, con il perché.
var TabelleSoloGo = map[string]string{
	"sessioni": "le sessioni tenute sul server (slice 199, D-192, migrazione 0030): l'impronta del codice del cookie di " +
		"ogni accesso, perché «Esci» chiuda davvero; lo standalone tiene la sessione solo nel cookie e i suoi cookie non si " +
		"portano (D-31), quindi l'import la lascia vuota e al passaggio si rifà l'accesso",
	"segreti": "la chiave del server del Go (slice 008a), creata al primo avvio; lo standalone tiene la sua " +
		"secret_key_base fuori dal database, e i cookie e i Phoenix.Token non si portano (D-02, D-31)",
	"codici_primo_titolare": "i codici del link /configura del primo titolare (slice 020, ACC-16 sostituita): lo standalone " +
		"crea il primo titolare dall'installer, senza codici; valgono solo con utenti vuota, quindi l'import la lascia vuota",
	"import_standalone": "il segno dell'import (slice 022): una riga con modalità, impronta e dimensione della sorgente e " +
		"l'istante, scritta dall'import stesso; finché c'è e manca un backup verificato, la conservazione dell'audit non " +
		"cancella (PIANO T2, ADM-17)",
	"giri_artigiani": "i giri dall'artigiano (slice 081, ART-19): lo standalone li ricostruisce a ogni lettura dall'audit " +
		"(HandoverHistory.cycles/1), che nel Go si cancella dopo 5 anni (D-14); l'import non la copia, la rifà dall'audit e " +
		"dalle buste copiate (buste.RicostruisciGiri, le istruzioni della migrazione 0019)",
	"verifiche_backup": "il registro dei backup verificati (slice 122, D-11): lo standalone non ha una tabella, scrive una " +
		"prova firmata accanto a ogni archivio; gli archivi registrati sono di questa macchina, quindi l'import la lascia " +
		"vuota e dopo l'import serve un backup nuovo (BloccatoDopoImport)",
	"esecuzioni_backup": "lo storico delle esecuzioni del backup notturno e di «Esegui adesso» (slice 124, D-115): lo " +
		"standalone fa il backup fuori dal pacchetto e non ha uno storico; le esecuzioni sono di questa macchina, quindi " +
		"l'import la lascia vuota (come verifiche_backup)",
	"prove_ripristino": "il registro delle prove di ripristino settimanali (slice 125, D-15): lo standalone fa la prova " +
		"su otto-vps, fuori dal pacchetto; le prove sono degli archivi di questa macchina, quindi l'import la lascia vuota " +
		"(come verifiche_backup)",
	"copie_remote": "le copie remote dei backup su SFTP (slice 128): lo standalone copia fuori sede con restic da otto-vps, " +
		"fuori dal pacchetto; le copie sono degli archivi di questa macchina, quindi l'import la lascia vuota (come " +
		"verifiche_backup)",
	"prove_remote": "il registro delle prove mensili della copia remota (slice 129c, download e verifica): lo standalone " +
		"controlla la copia fuori sede su otto-vps, fuori dal pacchetto; le prove sono delle copie di questa macchina, " +
		"quindi l'import la lascia vuota (come verifiche_backup)",
	"archivi_solo_rotazione": "gli archivi di backup di prima di un ritorno alla versione precedente (slice 271, D-268), che " +
		"servono solo alla rotazione; sono archivi di questa macchina, quindi l'import la lascia vuota (come verifiche_backup)",
	"permessi_eliminazione_definitiva": "il permesso temporaneo dell'eliminazione definitiva di una vendita (slice 159, " +
		"VEN-18, migrazione 0028): è permanent_deletion_permits dello standalone, che la mappa scarta perché a riposo è " +
		"vuota (l'import lo controlla); le righe esistono solo dentro la transazione dell'eliminazione, quindi l'import la " +
		"lascia vuota",
	"invii_foto": "gli invii riusciti della coda delle foto in background (slice 044b, D-58): l'identificativo casuale di " +
		"ogni foto e la foto salvata, perché un nuovo invio non la duplichi; lo standalone non ha l'identificativo, e una " +
		"coda di prima dell'import non ha niente da riprendere, quindi l'import la lascia vuota",
}

// ColonneSoloGo sono le colonne del Go che non vengono dallo standalone, con il perché e il valore
// che l'import scrive.
var ColonneSoloGo = map[string]map[string]string{
	"buste": {
		// Non sta in ValoriSoloGo: il valore non è fisso e riscriviBuste lo sovrascrive subito con numero.
		"numero_import": "il numero interno com'era nello standalone (slice 134, D-120, migrazione 0026): l'import lo " +
			"scrive per ogni busta prima della riscrittura della D-77 (riscriviBuste), quindi «0046/26» resta qui anche " +
			"quando numero diventa «46/26»; una busta nata nel Go ha NULL. Lo standalone non riscrive i numeri e non ce l'ha",
		"versione_link_artigiano": "la versione dei link dell'artigiano (slice 198, D-190, migrazione 0031): alzarla spegne i link " +
			"mandati prima; l'import scrive 0, così i link già in giro (Phoenix.Token dello standalone, D-87, e quelli del Flask) " +
			"valgono finché la busta non rientra, non cambia artigiano o il titolare non li revoca. Lo standalone non la ha",
		"token_pubblico_revocato_dal_titolare": "1 quando il link del cliente è revocato da «Revoca link» del titolare (slice " +
			"198, D-191, migrazione 0031): solo allora gli avvisi partono senza link. L'import scrive 0, così le revoche " +
			"dello standalone (che non distingue il titolare dal cambio di controparte) rinascono come lì",
	},
	"lotti_avviso": {
		"link_inviato_il": "l'ultimo reinvio del link del lotto (slice 198, D-189, migrazione 0031), da cui contano i 90 giorni: " +
			"l'import scrive NULL, cioè conta il primo invio (inviato_il), così un lotto importato inviato da più di 90 giorni arriva " +
			"già spento. Lo standalone rimanda sempre lo stesso link e non la ha",
		"link_spento_il": "«Spegni il link» del titolare (slice 198, D-189, migrazione 0031): l'import scrive NULL; lo standalone " +
			"non ha il pulsante (lo spegnimento dell'import resta accesso_pubblico_spento_il)",
	},
	"reset_password": {
		"origine": "da dove è partito il link (D-04: la pagina o il comando locale); lo standalone ha solo la pagina, " +
			"quindi l'import scrive 'pagina'",
	},
}

// ValoriAllImport sono le chiavi dello standalone che l'import copia con un valore fisso al posto del loro, con il
// perché. La riga resta (con il suo istante); cambia solo il valore.
var ValoriAllImport = map[string]struct{ Valore, Perché string }{
	"assist.training.collect": {"0", "D-105 (slice 113): dopo l'import la raccolta dei dettati è spenta, come i canali della D-03; " +
		"le buste rimaste del lotto (assist.training.remaining) si conservano e il titolare la riaccende con il testo della D-07"},
}

// ChiaviSoloGo sono le chiavi di impostazioni che scrive solo il Go, con il perché.
var ChiaviSoloGo = map[string]string{
	"audit.conservazione": "lo stato del giro mensile della conservazione dell'audit (audit.ChiaveConservazione, slice 016, D-14): " +
		"lo standalone non cancella l'audit e non ha la chiave; una riga così nella sorgente farebbe credere al Go un giro già fatto",
	"etichette_qr_anno": "l'anno dell'ultimo foglio di etichette QR confermato (buste.ChiaveAnnoEtichette, slice 045, D-66): " +
		"lo standalone non ha la conferma (D-08) e non lo ricorda; una riga così nella sorgente farebbe proporre o tacere a torto " +
		"l'azzeramento del nuovo anno",
	"stampa_coda_etichette_qr": "la coda CUPS scelta per le etichette QR (buste.ChiaveCodaQR, slice 046, D-08): lo standalone non ha la " +
		"stampa diretta; una riga così nella sorgente manderebbe i fogli a una stampante che il titolare non ha scelto nel Go",
	"stampa_opzioni_etichette_qr": "le opzioni di lp per quella coda (buste.ChiaveOpzioniQR, slice 046): solo Go come la coda",
	"stampa_coda_etichetta_busta": "la coda CUPS scelta per l'etichetta busta 76×127 (buste.ChiaveCodaBusta, slice 046, D-09): " +
		"lo standalone non ha la stampa diretta; una riga così nella sorgente manderebbe le etichette a una stampante non scelta nel Go",
	"stampa_opzioni_etichetta_busta": "le opzioni di lp per quella coda (buste.ChiaveOpzioniBusta, slice 046): solo Go come la coda",
	"canale_email_acceso": "l'interruttore del canale email (uscita.ChiaveEmailAcceso, slice 069, D-03): lo standalone non lo ha, " +
		"perché lì la configurazione salvata basta; una riga così nella sorgente accenderebbe l'email importata senza che il titolare " +
		"l'abbia accesa nel Go, e partirebbero le email rimaste in coda (D-27)",
	"canale_telegram_acceso": "l'interruttore dell'invio Telegram (uscita.ChiaveTelegramAcceso, slice 071, D-03): lo standalone non lo " +
		"ha (lì il bot configurato manda le righe del negozio, e «Notifiche Telegram ai clienti» quelle dei clienti); una riga così " +
		"nella sorgente accenderebbe il bot importato senza che il titolare l'abbia acceso nel Go, e partirebbero i messaggi " +
		"Telegram rimasti in coda (D-27)",
	"backup.ora": "l'ora del backup notturno (backup.ChiaveOra, slice 124, D-115): lo standalone non fa il backup dentro " +
		"il pacchetto (lo fa un timer di otto-vps alle 02:30) e non ha la chiave; una riga così nella sorgente sceglierebbe " +
		"l'ora al posto del titolare",
	"backup.ora_cambiata": "l'ultimo cambio dell'ora del backup notturno dalla pagina Backup (backup.ChiaveCambioOra, slice " +
		"133b): quando, il primo turno all'ora nuova e il primo backup previsto; lo standalone non ha la pagina né la chiave, e " +
		"una riga così nella sorgente sposterebbe il calendario dei backup di questa macchina",
	"backup.avvisi": "lo stato degli avvisi dell'allarme dei backup al negozio (backup.ChiaveAvvisi, slice 127): quali problemi " +
		"sono già stati detti su email e Telegram e il giorno dell'ultimo messaggio; lo standalone non ha l'allarme (lo fa otto-vps) " +
		"e non ha la chiave; una riga così nella sorgente farebbe tacere a torto la nascita di un problema o mandare un «risolto» " +
		"per un problema mai detto",
	"backup.remoto": "la configurazione della copia remota dei backup su SFTP (backup.ChiaveRemoto, slice 128): host, porta, " +
		"utente, cartella e impronta del server; lo standalone copia fuori sede con restic da otto-vps e non ha la chiave; una " +
		"riga così nella sorgente manderebbe i backup del Go (e ne cancellerebbe con la rotazione) su un server che il titolare " +
		"non ha configurato nel Go",
	"ripristino.isolato": "lo stato della copia ripristinata e non ancora confermata (db.ChiaveIsolamento, slice 130, OPS-19, " +
		"D-12): finché c'è, serve tiene spenti canali, lavori, backup e copia remota e la faccia pubblica è in manutenzione; lo " +
		"standalone isola la copia con la rete Docker (state.json) e non ha la chiave; una riga così nella sorgente isolerebbe a " +
		"torto il negozio importato",
	"assist.ai.remoto_confermato": "l'indirizzo remoto dell'estrazione confermato dal titolare in questa installazione " +
		"(assist.ChiaveConfermaEstrazione, slice 201e-2, D-221): lo standalone non ha la conferma; una riga così nella sorgente " +
		"farebbe usare senza conferma un indirizzo remoto importato",
	"assist.stt.remoto_confermato": "l'indirizzo remoto della trascrizione confermato dal titolare in questa installazione " +
		"(assist.ChiaveConfermaTrascrizione, slice 201e-2, D-221): solo Go come quella dell'estrazione",
	"jobs.giorni_apertura": "i giorni di apertura dei lavori automatici (jobs.ChiaveGiorniApertura, slice 094, D-17): lo standalone " +
		"non ha giorni di apertura e fa girare i lavori tutti i giorni; una riga così nella sorgente sceglierebbe i giorni al posto " +
		"del titolare",
}

// ValoriSoloGo sono i valori che l'import scrive nelle ColonneSoloGo, per tabella e colonna.
var ValoriSoloGo = map[string]map[string]any{
	"reset_password": {"origine": "pagina"},
	"buste":          {"versione_link_artigiano": int64(0), "token_pubblico_revocato_dal_titolare": int64(0)},
}

// IndiciSoloGo sono gli indici del Go che lo standalone non ha, nella forma «tabella(colonne)»
// con « unico» e « parziale» dove vale, e il perché.
var IndiciSoloGo = map[string]string{
	"sessioni(utente_id)": "la chiave esterna delle sessioni sul server (slice 199, tabella solo Go): l'account che se ne " +
		"va non legge tutta la tabella",
	"sessioni(scade_il)": "a ogni accesso si tolgono le sessioni scadute (slice 199, tabella solo Go) senza leggere tutta " +
		"la tabella",
	"invii_foto(foto_id)": "la traccia di un invio della coda (slice 044b) perde la foto quando la foto si toglie (ON DELETE " +
		"SET NULL): l'indice evita di leggere tutta la tabella a ogni foto tolta (tabella solo Go)",
	"messaggi_in_uscita(busta_id)": "la lista «📨 Invii registrati» della scheda (slice 067) e l'avviso di ritiro leggono le " +
		"righe di una busta: senza indice leggevano tutta la tabella (slice 068, Dubbio 5 della 067)",
	"giri_artigiani(busta_id)": "i giri di una busta sulla scheda (slice 081, tabella solo Go)",
	"giri_artigiani(consegna_artigiano_id)": "i giri di una consegna nel dettaglio dello storico, le «riaperte» (slice 082, " +
		"tabella solo Go)",
	"verifiche_backup(esito,catturato_il)": "l'ultima verifica riuscita per ora di cattura, letta da BloccatoDopoImport a " +
		"ogni giro della pulizia dei media (slice 122, tabella solo Go)",
	"esecuzioni_backup(avvio,turno)": "le esecuzioni automatiche di un turno, lette dal backup notturno a ogni giro " +
		"(slice 124, tabella solo Go)",
	"prove_ripristino(avvio,settimana)": "le prove automatiche di una settimana, lette dalla prova di ripristino a ogni " +
		"giro del lavoro notturno (slice 125, tabella solo Go)",
	"prove_remote(avvio,mese,turno)": "le prove automatiche della copia remota di un mese e di una notte, lette dal calendario della prova " +
		"mensile a ogni giro del lavoro notturno (slice 129c, tabella solo Go)",
	"archivi_solo_rotazione(destinazione,archivio,sha256,byte,ritorno) unico": "un archivio di prima di un ritorno si copia una " +
		"volta sola per ritorno, anche rifacendo la copia a ogni avvio (slice 271, tabella solo Go)",
	"codici_primo_titolare(hash_codice) unico": "lo SHA-256 del codice del primo titolare è unico, come quello dei token " +
		"di reset e invito (tabella solo Go, slice 020)",
}

// EsterneSoloGo sono le chiavi esterne del Go che lo standalone non ha, nella forma
// «tabella.colonna -> padre(colonna) AZIONE», con il perché: solo di tabelle in TabelleSoloGo.
var EsterneSoloGo = map[string]string{
	"sessioni.utente_id -> utenti(id) CASCADE": "una sessione sul server (slice 199) è dell'account e se ne va con lui " +
		"(tabella solo Go)",
	"giri_artigiani.busta_id -> buste(id) CASCADE": "i giri dall'artigiano (slice 081) sono della busta e se ne vanno con lei " +
		"(tabella solo Go); la consegna resta un numero senza chiave, come nell'audit",
	"invii_foto.busta_id -> buste(id) CASCADE": "la traccia di un invio della coda (slice 044b) è della busta e se ne va " +
		"con lei (tabella solo Go)",
	"invii_foto.foto_id -> foto_buste(id) SET NULL": "la traccia di un invio della coda (slice 044b) resta senza foto quando " +
		"la foto si toglie: un nuovo invio con lo stesso identificativo è «già fatto» e la foto tolta non torna (tabella solo Go)",
}

// ElenchiSoloGo sono le colonne mappate che nel Go hanno un elenco chiuso di valori che il
// database dello standalone non controlla (lo controlla il suo codice), con il perché.
var ElenchiSoloGo = map[string]string{
	"reset_password.canale": "elenco della slice 011: telegram ed email come lo standalone, più console (D-04)",
}

// ChiaviSegreteProvider sono le chiavi di settings che contengono un segreto di un provider
// (Outgoing.Config e Assist.Config a go-baseline): vanno in segreti_provider, mai in
// impostazioni (D-03). Le altre chiavi di quei provider (server, porta, utente, chat…) non sono
// segrete e restano impostazioni.
var ChiaviSegreteProvider = []string{
	"outgoing.smtp.password",
	"outgoing.telegram.bot_token",
	"assist.ai.api_key",
	"assist.stt.api_key",
}

// TriggerSoloGo sono i trigger del Go che lo standalone non ha, con il perché. L'import li trova già nel database nuovo
// (li crea la migrazione, come gli altri) e li rispetta: scrive ogni riga una volta, in tabelle vuote.
var TriggerSoloGo = map[string]string{
	"buste_link_artigiano_spento": "D-190 (slice 198, migrazione 0031): alza versione_link_artigiano quando la busta passa a un " +
		"altro artigiano o rientra, così i link mandati prima smettono di valere; l'import scrive con INSERT e non lo fa scattare",
	// D-149 (slice 153, migrazione 0027): INSERT OR REPLACE passava i trigger d'immutabilità di cancellazione (con
	// recursive_triggers spento SQLite non li fa scattare). Rifiutano una riga già presente per id o chiave naturale.
	"revisioni_vendite_nessuna_riscrittura":         "VEN-15, D-149: nessuna revisione riscritta con REPLACE (id, vendita e numero, impronta del token)",
	"foto_revisioni_vendite_nessuna_riscrittura":    "VEN-15, D-149: nessuna foto di revisione riscritta con REPLACE (id, revisione e posizione)",
	"sigilli_revisioni_vendite_nessuna_riscrittura": "VEN-15, D-149: nessun sigillo riscritto o spostato con REPLACE (id, revisione)",
	"revoche_revisioni_vendite_nessuna_riscrittura": "VEN-15, D-149: nessuna revoca riscritta o spostata con REPLACE (id, revisione)",
}

// Trigger sono i trigger dello standalone e la loro destinazione nel Go.
var Trigger = map[string]DestinoTrigger{
	// Immutabilità (VEN-15): portata subito, perché protegge i dati e non chiede logica. L'eccezione del permesso di
	// eliminazione definitiva (VEN-18) è arrivata con la slice 159 (migrazione 0028), sui soli trigger di cancellazione.
	"sale_revisions_no_update":                   {"revisioni_vendite_immutabili_modifica", "VEN-15, senza il permesso di eliminazione definitiva anche dopo la slice 159: lo standalone lo apre (20260917213000) per staccare il legame fra le revisioni, il Go le cancella dalla più recente"},
	"sale_revisions_no_delete":                   {"revisioni_vendite_immutabili_cancellazione", "VEN-15, con il permesso di eliminazione definitiva come lo standalone (VEN-18, slice 159, migrazione 0028)"},
	"sale_revision_photos_no_update":             {"foto_revisioni_vendite_immutabili_modifica", "VEN-15, come nello standalone"},
	"sale_revision_photos_no_delete":             {"foto_revisioni_vendite_immutabili_cancellazione", "VEN-15, con il permesso di eliminazione definitiva come lo standalone (VEN-18, slice 159, migrazione 0028)"},
	"sale_revision_photos_require_open_revision": {"foto_revisioni_vendite_solo_aperte", "VEN-15: niente foto su una revisione sigillata; l'import scrive le foto prima del sigillo"},
	"sale_revision_revocations_no_update":        {"revoche_revisioni_vendite_immutabili_modifica", "VEN-15, come nello standalone"},
	"sale_revision_revocations_no_delete":        {"revoche_revisioni_vendite_immutabili_cancellazione", "VEN-15, con il permesso di eliminazione definitiva come lo standalone (VEN-18, slice 159, migrazione 0028)"},
	"sale_revision_seals_no_update":              {"sigilli_revisioni_vendite_immutabili_modifica", "VEN-15, come nello standalone"},
	"sale_revision_seals_no_delete":              {"sigilli_revisioni_vendite_immutabili_cancellazione", "VEN-15, con il permesso di eliminazione definitiva come lo standalone (VEN-18, slice 159, migrazione 0028)"},
	"historical_documents_no_update":             {"documenti_storici_immutabili_modifica", "i PDF storici non cambiano, come nello standalone"},
	"historical_documents_no_delete":             {"documenti_storici_immutabili_cancellazione", "i PDF storici non si cancellano, come nello standalone"},
	"legacy_import_capture_immutable_update":     {"cattura_import_flask_immutabile_modifica", "la cattura del Flask non cambia, come nello standalone"},
	"legacy_import_capture_immutable_delete":     {"cattura_import_flask_immutabile_cancellazione", "la cattura del Flask non si cancella, come nello standalone"},

	// Regole di una riga sola: nel Go sono CHECK della tabella (stesso effetto su INSERT e UPDATE).
	"sale_photos_require_content_address":          {"", "CHECK chiave = lower(hex(sha256)) di foto_vendite"},
	"sale_photos_keep_content_address":             {"", "CHECK chiave = lower(hex(sha256)) di foto_vendite"},
	"sale_revision_photos_require_content_address": {"", "CHECK chiave = lower(hex(sha256)) di foto_revisioni_vendite"},
	"repair_photos_require_content_address":        {"", "CHECK chiave = lower(hex(sha256)) di foto_buste"},
	"repair_photos_keep_content_address":           {"", "CHECK chiave = lower(hex(sha256)) di foto_buste"},
	"historical_documents_require_content_address": {"", "CHECK chiave = lower(hex(sha256)) di documenti_storici"},
	"repairs_legacy_public_code_hash_size_insert":  {"", "CHECK length(hash_codice_flask) = 32 di buste"},
	"repairs_legacy_public_code_hash_size_update":  {"", "CHECK length(hash_codice_flask) = 32 di buste"},

	// Logica di un'area: arriva con la sua slice, che scrive anche i test.
	"sale_revisions_validate_chain":            {"", "VEN-11 (slice 152, scelta tecnica 2 del piano T4.12): nel codice dell'emissione, nella sua transazione (vendite.controllaCatena); non nel database perché l'import scrive revisioni storiche con un profilo vecchio, di vendite poi chiuse o corrette, e i sigilli dopo le revisioni"},
	"sales_legacy_access_requires_seal_insert": {"", "VEN-31, D-161 (slice 166): nell'import, dopo la copia e nella sua transazione (controllaAccessoFlask), con anche le foto della revisione 1 uguali a quelle della vendita; non nel database perché l'import scrive le vendite prima delle revisioni e dei sigilli"},
	"sales_legacy_access_requires_seal_update": {"vendite_accesso_flask_richiede_sigillo", "VEN-31, D-161 (slice 166, migrazione 0029): sulle sole modifiche di id_flask e accesso_flask_spento_il, come nello standalone"},
	"telegram_subscriptions_off_when_closed":   {"iscrizioni_telegram_spente_alla_chiusura", "come nello standalone (CLI-50, slice 030 con RIP-S-13): migrazione 0014"},
	"telegram_subscriptions_off_when_trashed":  {"iscrizioni_telegram_spente_nel_cestino", "come nello standalone (CLI-50, slice 030 con RIP-S-13): migrazione 0014"},
	"telegram_subscriptions_off_when_b2b":      {"iscrizioni_telegram_spente_per_oreficeria", "come nello standalone (CLI-50, slice 030 con RIP-S-13): migrazione 0014"},
	"repair_status_versions_bump":              {"versioni_stato_buste_conta", "RIP-S-13, come nello standalone: conta ogni scrittura che cambia lo stato (migrazione 0014_trigger_buste)"},
}
