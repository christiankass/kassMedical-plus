//go:build !windows

package main

// lancerWindows ne fait rien hors de Windows : le programme tourne
// toujours dans la console.
func lancerWindows(o *options) bool { return false }
