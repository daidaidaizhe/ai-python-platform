//go:build windows

package runtimepack

import _ "embed"

//go:embed python-embed.zip
var windowsPython []byte

//go:embed llama-win-cpu-x64.zip
var windowsLlama []byte

func EmbeddedWindowsPython() []byte {
	return windowsPython
}

func EmbeddedWindowsLlama() []byte {
	return windowsLlama
}
