//go:build !windows

package main

import (
	"os"
	"os/exec"
)

// relancer démarre la nouvelle version avec les mêmes options, sans
// rouvrir le navigateur.
func relancer(exe string) {
	cmd := exec.Command(exe, argumentsRelance()...)
	cmd.Dir = dossierDe(exe)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	_ = cmd.Start()
}
