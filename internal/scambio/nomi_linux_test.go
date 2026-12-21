package scambio

import (
	"slices"
	"testing"
	"time"
)

// Slice 216a: il nome che il ritorno della 212 scrive (ritorno_linux_test.go, dopoAtteso: lo stesso del giro vero) e
// i suoi vicini si leggono con le costanti comuni; SuffissiVicini è la lista del ritorno. Nomi simili non validi no.
func TestNomiDeiDatiMessiDaParte(t *testing.T) {
	if !slices.Equal(SuffissiVicini, accanto) {
		t.Fatalf("SuffissiVicini %v diverso da accanto %v", SuffissiVicini, accanto)
	}
	ora := time.Date(2026, 12, 19, 2, 30, 0, 0, time.UTC)
	for _, s := range append([]string{""}, SuffissiVicini...) {
		id, q, base, suf, ok := LeggiNomeDopo(dopoAtteso + s)
		if !ok || id != idDiProva || !q.Equal(ora) || base != dopoAtteso || suf != s {
			t.Fatalf("%s: %q %v %q %q %v", dopoAtteso+s, id, q, base, suf, ok)
		}
	}
	nome := ora.Format(FormatoTimbroMessiDaParte) + "-" + idDiProva
	if id, q, ok := LeggiNomeMessiDaParte(nome); !ok || id != idDiProva || !q.Equal(ora) {
		t.Fatalf("%s: %q %v %v", nome, id, q, ok)
	}
	for _, n := range []string{
		dopoAtteso + "-altro", dopoAtteso + ".bak", NomeDatabase + ".dopo-" + idDiProva + "-20261319T023000Z",
		NomeDatabase + ".dopo-" + idDiProva[:31] + "-20261219T023000Z", NomeDatabase + ".dopo-" + "0123456789ABCDEF0123456789abcdef-20261219T023000Z",
		"x" + dopoAtteso, NomeDatabase + ".dopo-" + idDiProva + "-20261219T023000", NomeDatabase + ".dopo-" + idDiProva + "-20261219T023000Z-wal-wal",
		NomeDatabase + ".dopo-" + idDiProva + "x20261219T023000Z", idDiProva + "-20261219T023000Z",
	} {
		if _, _, _, _, ok := LeggiNomeDopo(n); ok {
			t.Errorf("%q letto come nome del ritorno", n)
		}
	}
	for _, n := range []string{nome + "x", "x" + nome, "20261219_023000-" + idDiProva, "20261219-023060-" + idDiProva,
		"20261219-023000" + idDiProva, "20261219-023000-" + idDiProva[:31] + "g", "20261219-023000x" + idDiProva} {
		if _, _, ok := LeggiNomeMessiDaParte(n); ok {
			t.Errorf("%q letto come cartella messa da parte", n)
		}
	}
}
