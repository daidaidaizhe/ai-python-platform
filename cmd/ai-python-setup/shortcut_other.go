//go:build !windows

package main

func createDesktopShortcut(string, string) error {
	return nil
}
