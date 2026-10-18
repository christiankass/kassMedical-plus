package main

import "golang.org/x/sys/windows"

// preparerConsole fait afficher correctement les accents dans la
// fenêtre de commande Windows.
func preparerConsole() {
	windows.SetConsoleOutputCP(65001) // UTF-8
}
