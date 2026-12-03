//go:build windows

package main

import (
	"golang.org/x/sys/windows"
	"runtime"
	"unsafe"
)

// Native failure presentation before ANY CLR load. Fixed text only; never raw
// worker output, exception details, paths, password/code or a retry action.
func notice(held bool) {
	text := "Não foi possível confirmar o pacote e a tentativa originais. Preserve os arquivos e contate o suporte."
	if held {
		text = "O encerramento de uma operação original não foi confirmado. Os recursos continuam preservados; nenhuma operação será repetida. Contate o suporte."
	}
	noticeText(text, 0x10)
}
func noticeReconciliation() {
	noticeText("A etapa não foi confirmada. A tentativa original continua preservada. Feche este aviso e abra o mesmo instalador para consultar e reconciliar o estado. Nenhuma operação incerta será repetida automaticamente.", 0x30)
}
func noticeBusy() {
	noticeText("Este instalador original já está em execução. Use a janela que está aberta; nenhuma segunda tentativa foi iniciada.", 0x40)
}
func noticeRequirements() {
	noticeText("Este instalador requer Windows 10/Windows Server 2016 ou posterior e .NET Framework 4.8. Não foi iniciada a instalação do produto.", 0x30)
}
func noticeText(text string, flags uintptr) {
	message, _ := windows.UTF16PtrFromString(text)
	title, _ := windows.UTF16PtrFromString("Instalador CRM Farma")
	_, _, _ = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), flags)
	runtime.KeepAlive(message)
	runtime.KeepAlive(title)
}
