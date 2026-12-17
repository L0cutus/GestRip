// Package modello incorpora nel binario i quattro banchi del modello di estrazione di questa cartella (B, C, D, D2;
// slice 205): `gestrip verifica-modello` li legge da qui e non dalla cartella corrente, così il comando funziona da
// qualsiasi cartella e il verdetto del candidato (D-208) si calcola sempre sugli stessi casi del repo.
package modello

import "embed"

// File sono i nomi dei banchi, nell'ordine in cui il banco li manda.
var File = []string{"B-difficili.jsonl", "C-acconto-test.jsonl", "D-prezzi-verbo.jsonl", "D2-prezzi-verbo-nuovi.jsonl"}

//go:embed B-difficili.jsonl C-acconto-test.jsonl D-prezzi-verbo.jsonl D2-prezzi-verbo-nuovi.jsonl
var banchi embed.FS

// Leggi dà i byte di un banco per nome (uno di File).
func Leggi(nome string) ([]byte, error) { return banchi.ReadFile(nome) }
