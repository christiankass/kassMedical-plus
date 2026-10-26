package main

import (
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
)

var (
	shell32         = windows.NewLazySystemDLL("shell32.dll")
	user32          = windows.NewLazySystemDLL("user32.dll")
	extraireIcone   = shell32.NewProc("ExtractIconExW")
	envoyerMessage  = user32.NewProc("SendMessageW")
	afficherFenetre = user32.NewProc("ShowWindow")
)

// ouvrirFenetre affiche kassMedical+ dans sa propre fenêtre (WebView2,
// le moteur d'Edge présent sur Windows 10 et 11). C'est le programme
// kassmedical.exe qui la possède : la barre des tâches montre donc son
// icône K+. Sans WebView2, on se rabat sur le navigateur habituel.
func ouvrirFenetre(url, titre string) {
	runtime.LockOSThread()
	donnees := filepath.Join(os.Getenv("LOCALAPPDATA"), nomAffiche, "fenetre")
	os.MkdirAll(donnees, 0o755)
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		DataPath:  donnees,
		AutoFocus: true,
		WindowOptions: webview2.WindowOptions{
			Title: titre, Width: 1280, Height: 800, Center: true,
		},
	})
	if w == nil {
		ouvrirNavigateur(url)
		return
	}
	defer w.Destroy()
	hwnd := uintptr(w.Window())
	if exe, err := os.Executable(); err == nil {
		chemin, _ := windows.UTF16PtrFromString(exe)
		var grande, petite uintptr
		extraireIcone.Call(uintptr(unsafe.Pointer(chemin)), 0,
			uintptr(unsafe.Pointer(&grande)), uintptr(unsafe.Pointer(&petite)), 1)
		const wmSetIcon = 0x0080
		if grande != 0 {
			envoyerMessage.Call(hwnd, wmSetIcon, 1, grande)
		}
		if petite != 0 {
			envoyerMessage.Call(hwnd, wmSetIcon, 0, petite)
		}
	}
	afficherFenetre.Call(hwnd, 3) // plein écran (agrandie)
	w.Navigate(url)
	w.Run()
}
