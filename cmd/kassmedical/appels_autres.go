//go:build !windows

package main

// ouvrirPareFeuAppels : hors de Windows, le pare-feu se règle à la main.
func ouvrirPareFeuAppels(port int) {}
