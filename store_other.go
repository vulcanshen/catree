//go:build !windows

package main

// fromStore tells whether the app runs from a package of the Microsoft
// Store: only on Windows.
func fromStore() bool { return false }
