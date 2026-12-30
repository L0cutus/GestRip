package main

import "golang.org/x/sys/unix"

// cartellaCorrente è quella vera, chiesta al sistema: os.Getwd si fida di PWD, che può passare da un collegamento.
func cartellaCorrente() (string, error) { return unix.Getwd() }
