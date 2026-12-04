package main

import (
	"syscall"
	"unsafe"
)

// noPackage is what Windows answers a process that is in no package
// (APPMODEL_ERROR_NO_PACKAGE).
const noPackage = 15700

// fromStore tells whether the app runs from a package, as the Microsoft
// Store installs it: the Store brings its updates then, and the app asks
// for none.
func fromStore() bool {
	name := syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentPackageFullName")
	if name.Find() != nil {
		return false // a Windows before packages
	}
	// Asked with no room for the name: all but "no package" is a package.
	var length uint32
	answer, _, _ := name.Call(uintptr(unsafe.Pointer(&length)), 0)
	return answer != noPackage
}
