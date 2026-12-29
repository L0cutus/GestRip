package main

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/L0cutus/gestrip/internal/pacchetto"
)

// Slice 261 (D-256): nei due confronti di posa.sh (current già posata; releases/<v> già presente) manifest.json e la sua
// firma non contano, ma solo nella radice della versione e solo se sono file normali.
func TestPosaManifestEFirma(t *testing.T) {
	const man, fir = pacchetto.NomeManifest, pacchetto.NomeFirma
	// Un nome con spazi e a capo, e un file con il nome del manifest più in basso: si confrontano come tutti.
	const strano = "nome con spazi\nf " + man
	const ultimo = "z\xc3"              // in UTF-8 l'ultimo byte sembra l'inizio di una lettera accentata
	type due struct{ src, inst string } // le due versioni: la sorgente e quella installata
	metti := func(p, testo string) func(t *testing.T) {
		return func(t *testing.T) {
			must(t, os.MkdirAll(filepath.Dir(p), 0o755))
			must(t, os.WriteFile(p, []byte(testo), 0o644))
			must(t, os.Chmod(p, 0o644))
		}
	}
	// finto mette davanti nel PATH un comando che, se l'argomento caso c'è, fa quello vero e poi esce con codice.
	finto := func(t *testing.T, env []string, nome, caso, codice string) []string {
		vero, err := exec.LookPath(nome)
		must(t, err)
		d := t.TempDir()
		must(t, os.WriteFile(filepath.Join(d, nome), []byte("#!/bin/sh\ncase \"$*\" in *"+caso+"*) \""+vero+
			"\" \"$@\"; exit "+codice+";; esac\nexec \""+vero+"\" \"$@\"\n"), 0o755))
		return append(env, "PATH="+d+":"+os.Getenv("PATH"))
	}
	for _, c := range []struct {
		nome    string
		cambia  func(t *testing.T, d due)
		env     func(t *testing.T, env []string) []string
		diversa bool
		ramo    string // solo quel confronto; "": tutti e due
	}{
		{nome: "niente di diverso", cambia: func(*testing.T, due) {}},
		{nome: "solo nell'installata", cambia: func(t *testing.T, d due) {
			metti(d.inst+"/"+man, "{}")(t)
			metti(d.inst+"/"+fir, "firma")(t)
		}},
		{nome: "solo nella sorgente", cambia: func(t *testing.T, d due) {
			metti(d.src+"/"+man, "{}")(t)
			metti(d.src+"/"+fir, "firma")(t)
		}},
		{nome: "diversi, anche nei permessi", cambia: func(t *testing.T, d due) {
			for _, n := range []string{man, fir} {
				metti(d.src+"/"+n, "uno")(t)
				metti(d.inst+"/"+n, "due")(t)
				must(t, os.Chmod(d.inst+"/"+n, 0o600))
			}
		}},
		{nome: "manifest diverso in una sottocartella", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/lib/"+man, "altro")(t) }},
		{nome: "firma in più in una sottocartella", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/lib/"+fir, "x")(t) }},
		{nome: "manifest che manca in una sottocartella", diversa: true, cambia: func(t *testing.T, d due) { must(t, os.Remove(d.inst+"/lib/"+man)) }},
		{nome: "un altro file diverso", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/LEGGIMI", "y")(t) }},
		{nome: "un altro file diverso e il manifest in più", diversa: true, cambia: func(t *testing.T, d due) {
			metti(d.inst+"/LEGGIMI", "y")(t)
			metti(d.inst+"/"+man, "{}")(t)
		}},
		{nome: "un file in più nell'installata", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/"+man+".bak", "x")(t) }},
		{nome: "un file in più nella sorgente", diversa: true, cambia: func(t *testing.T, d due) { metti(d.src+"/x"+man, "x")(t) }},
		{nome: "nome strano con contenuto diverso", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/"+strano, "y")(t) }},
		{nome: "ultimo nome non UTF-8 con contenuto diverso", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/"+ultimo, "y")(t) }},
		{nome: "manifest che è una cartella", diversa: true, cambia: func(t *testing.T, d due) { metti(d.inst+"/"+man+"/x", "x")(t) }},
		{nome: "firma che è un collegamento", diversa: true, cambia: func(t *testing.T, d due) { must(t, os.Symlink("LEGGIMI", d.inst+"/"+fir)) }},
		// diff FILE CARTELLA confronta FILE con CARTELLA/FILE: senza guardare il tipo passerebbe per uguale.
		{nome: "un file diventato cartella", diversa: true, cambia: func(t *testing.T, d due) {
			must(t, os.Remove(d.inst+"/LEGGIMI"))
			metti(d.inst+"/LEGGIMI/LEGGIMI", "x")(t)
		}},
		{nome: "un collegamento a un file uguale più in basso", diversa: true, cambia: func(t *testing.T, d due) {
			copia := filepath.Join(t.TempDir(), "copia")
			must(t, os.Rename(d.inst+"/lib/"+man, copia))
			must(t, os.Symlink(copia, d.inst+"/lib/"+man))
		}},
		// I permessi li guarda solo il confronto con una releases/<v> già presente.
		{nome: "permessi del manifest in una sottocartella", diversa: true, ramo: "releases", cambia: func(t *testing.T, d due) {
			must(t, os.Chmod(d.inst+"/lib/"+man, 0o600))
		}},
		{nome: "permessi di una cartella che si chiama come il manifest", diversa: true, ramo: "releases", cambia: func(t *testing.T, d due) {
			metti(d.src+"/"+man+"/x", "x")(t)
			metti(d.inst+"/"+man+"/x", "x")(t)
			must(t, os.Chmod(d.inst+"/"+man, 0o700))
		}},
		{nome: "permessi scambiati fra due nomi con un a capo", diversa: true, ramo: "releases", cambia: func(t *testing.T, d due) {
			for _, v := range []string{d.src, d.inst} {
				metti(v+"/x\na", "x")(t)
				metti(v+"/x\nb", "x")(t)
			}
			must(t, os.Chmod(d.src+"/x\na", 0o755))
			must(t, os.Chmod(d.inst+"/x\nb", 0o755))
		}},
		{nome: "l'elenco dei permessi dà errore", diversa: true, ramo: "releases", cambia: func(*testing.T, due) {},
			env: func(t *testing.T, env []string) []string { return finto(t, env, "find", "%m", "1") }},
		{nome: "diff dà errore", diversa: true, cambia: func(*testing.T, due) {},
			env: func(t *testing.T, env []string) []string { return finto(t, env, "diff", "LEGGIMI", "2") }},
		{nome: "l'elenco della radice dà errore", diversa: true, cambia: func(*testing.T, due) {},
			env: func(t *testing.T, env []string) []string { return finto(t, env, "find", "-maxdepth", "1") }},
	} {
		for _, ramo := range []string{"current", "releases"} {
			if c.ramo != "" && c.ramo != ramo {
				continue
			}
			t.Run(c.nome+"/"+ramo, func(t *testing.T) {
				r, env := nuovaRadice(t)
				src := filepath.Join(filepath.Dir(r.versione), "versione estratta")
				must(t, os.Rename(r.versione, src))
				metti(src+"/lib/"+man, "{}")(t)
				metti(src+"/"+strano, "x")(t)
				metti(src+"/"+ultimo, "x")(t)
				env = append(env, "LC_ALL=C.UTF-8")
				if out, err := posa(t, env, src); err != nil {
					t.Fatalf("prima posa: %v\n%s", err, out)
				}
				atteso, motivo := "uguale a "+src, "la posa non è un aggiornamento"
				if ramo == "releases" { // la posa si era fermata prima di current
					must(t, os.Remove(r.radice+"/opt/gestrip/current"))
					atteso, motivo = "/opt/gestrip/releases/1.2.3: già fatto", "/opt/gestrip/releases/1.2.3 c'è già ed è diversa"
				}
				c.cambia(t, due{src, r.radice + "/opt/gestrip/releases/1.2.3"})
				if c.env != nil {
					env = c.env(t, env)
				}
				prima := fotoDellaRadice(t, r.radice+"/opt/gestrip/releases")
				out, err := posa(t, env, src)
				if c.diversa {
					var ee *exec.ExitError
					if !errors.As(err, &ee) || ee.ExitCode() != 1 || !strings.Contains(out, "RIFIUTO") || !strings.Contains(out, motivo) {
						t.Errorf("atteso un rifiuto: %v\n%s", err, out)
					}
				} else if err != nil || !strings.Contains(out, atteso) {
					t.Errorf("atteso «già fatto»: %v\n%s", err, out)
				}
				// Uguale o no, la versione installata non si tocca.
				if dopo := fotoDellaRadice(t, r.radice+"/opt/gestrip/releases"); !maps.Equal(prima, dopo) {
					t.Errorf("releases cambiata:\nprima %q\ndopo  %q", prima, dopo)
				}
			})
		}
	}
}

// Una cartella con manifest e firma si posa com'è, senza verificarli: la loro presenza non prova niente.
func TestPosaCopiaIlManifestComÈ(t *testing.T) {
	r, env := nuovaRadice(t)
	r.scrivi(t, r.versione+"/"+pacchetto.NomeManifest, "non è un manifest", 0o600)
	r.scrivi(t, r.versione+"/"+pacchetto.NomeFirma, "non è una firma", 0o600)
	if out, err := posa(t, env, r.versione); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for nome, atteso := range map[string]string{pacchetto.NomeManifest: "non è un manifest", pacchetto.NomeFirma: "non è una firma"} {
		if v := fotoDellaRadice(t, r.radice)["/opt/gestrip/releases/1.2.3/"+nome]; v != "-rw-r--r-- "+atteso {
			t.Errorf("%s posato: %q", nome, v)
		}
	}
}
