//go:build !windows

package runtimepack

func EmbeddedWindowsPython() []byte {
	return nil
}

func EmbeddedWindowsLlama() []byte {
	return nil
}
