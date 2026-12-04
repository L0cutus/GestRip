package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/L0cutus/gestrip/internal/pdf/lettura"
)

// I PDF del livello browser (slice 157, documento di cortesia): uno scenario browser che scarica un PDF lo mette
// nell'osservazione «<passo>:pdf» in base64, con «<passo>:pdf-link» l'impronta SHA-256 (esadecimale) del link che la
// pagina ha mostrato. Il browser non sa leggere un PDF: lo legge qui il lettore della D-24, come i campi pdf:… del
// livello HTTP. espandiPDF toglie i due campi grezzi (i byte del PDF e l'impronta cambiano a ogni giro) e mette:
//   - «<passo>:pdf:formato» e «<passo>:pdf:testo», come pdf:formato e pdf:testo (valorePDF);
//   - «<passo>:pdf:qr», i QR di ogni pagina: un QR che porta esattamente al link mostrato è «= link mostrato»; un altro
//     ne dice solo la forma (<origine>/w/<token di N>, o «(diverso dal link)»), mai il testo, che porterebbe il token.
// Un campo «:pdf» che non è base64 vale «(non un PDF)» nei tre campi.

const (
	suffissoPDF       = ":pdf"
	suffissoPDFLink   = ":pdf-link"
	qrUgualeAlLink    = "= link mostrato"
	qrDiversoDalLink  = "(diverso dal link)"
	formaQRGaranziaGo = "<origine>/w/<token di %d>"
)

var reQRGaranzia = regexp.MustCompile(`^https?://[^/]+/w/([A-Za-z0-9_-]+)$`)

// qrRispettoAlLink è un QR confrontato con l'impronta del link mostrato.
func qrRispettoAlLink(q, impronta string) string {
	h := sha256.Sum256([]byte(q))
	if impronta != "" && hex.EncodeToString(h[:]) == impronta {
		return qrUgualeAlLink
	}
	if m := reQRGaranzia.FindStringSubmatch(q); m != nil {
		return strings.Replace(formaQRGaranziaGo, "%d", strconv.Itoa(len(m[1])), 1) + " " + qrDiversoDalLink
	}
	return qrDiversoDalLink
}

// espandiPDF cambia le osservazioni m di una vista: ogni «X:pdf» diventa X:pdf:formato, X:pdf:testo e X:pdf:qr.
func espandiPDF(m map[string]string) {
	var nomi []string
	for k := range m {
		if strings.HasSuffix(k, suffissoPDF) {
			nomi = append(nomi, k)
		}
	}
	sort.Strings(nomi)
	for _, k := range nomi {
		impronta := m[strings.TrimSuffix(k, suffissoPDF)+suffissoPDFLink]
		b, err := base64.StdEncoding.DecodeString(m[k])
		delete(m, k)
		delete(m, strings.TrimSuffix(k, suffissoPDF)+suffissoPDFLink)
		if err != nil {
			b = nil
		}
		m[k+":formato"] = valorePDF(string(b), campoPDFFormato)
		m[k+":testo"] = valorePDF(string(b), campoPDFTesto)
		d, err := lettura.Leggi(b)
		if err != nil {
			m[k+":qr"] = nonUnPDF
			continue
		}
		parti := make([]string, len(d.Pagine))
		for i, p := range d.Pagine {
			qq, err := lettura.CodiciQR(p)
			switch {
			case err != nil:
				parti[i] = qrIllegibile
			case len(qq) == 0:
				parti[i] = nessunQR
			default:
				t := make([]string, len(qq))
				for j, q := range qq {
					t[j] = qrRispettoAlLink(q.Testo, impronta)
				}
				parti[i] = strings.Join(t, " + ")
			}
		}
		m[k+":qr"] = strings.Join(parti, " | ")
	}
	// Un'impronta rimasta senza il suo PDF non serve al confronto (e cambia a ogni giro).
	for k := range m {
		if strings.HasSuffix(k, suffissoPDFLink) {
			delete(m, k)
		}
	}
}
