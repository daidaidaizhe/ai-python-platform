package runtimepack

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func zipWithPython(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create("python.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("runtime")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestEnsureWindowsExtractsBundledPythonOnce(t *testing.T) {
	target := filepath.Join(t.TempDir(), "runtime", "python")
	if err := EnsureWindows(target, zipWithPython(t)); err != nil {
		t.Fatalf("EnsureWindows() error = %v", err)
	}
	content, err := os.ReadFile(filepath.Join(target, "python.exe"))
	if err != nil {
		t.Fatalf("read extracted runtime: %v", err)
	}
	if string(content) != "runtime" {
		t.Fatalf("runtime content = %q", content)
	}
}

func TestEnsureWindowsLlamaExtractsBundledServerRuntime(t *testing.T) {
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	file, err := writer.Create("llama-server.exe")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("llama")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "runtime", "llama")
	if err := EnsureWindowsLlama(target, buffer.Bytes()); err != nil {
		t.Fatalf("EnsureWindowsLlama() error = %v", err)
	}
	content, err := os.ReadFile(filepath.Join(target, "llama-server.exe"))
	if err != nil {
		t.Fatalf("read extracted llama runtime: %v", err)
	}
	if string(content) != "llama" {
		t.Fatalf("llama runtime content = %q", content)
	}
}
