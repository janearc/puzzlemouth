package accessibility

import (
	"golang.org/x/sys/windows"
	"unsafe"
)

// screenReader reads the accessibility setting for the current Windows session.
func Active() bool {
	const getScreenReader = 0x0046
	var enabled int32
	ok, _, _ := windows.NewLazySystemDLL("user32.dll").NewProc("SystemParametersInfoW").Call(getScreenReader, 0, uintptr(unsafe.Pointer(&enabled)), 0)
	return ok != 0 && enabled != 0
}
