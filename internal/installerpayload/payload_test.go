package installerpayload

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppendedPayloadExtractsAllBundledFiles(t *testing.T) {
	root := t.TempDir()
	stub := filepath.Join(root, "setup-stub.exe")
	model := filepath.Join(root, "model.gguf")
	output := filepath.Join(root, "setup.exe")
	if err := os.WriteFile(stub, []byte("stub-binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(model, []byte("bundled-model"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Append(stub, output, []File{{
		Source: model,
		Target: "models/model.gguf",
	}}); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	target := filepath.Join(root, "installed")
	if err := Extract(output, target, nil); err != nil {
		t.Fatalf("Extract() error = %v", err)
	}
	content, err := os.ReadFile(filepath.Join(target, "models", "model.gguf"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "bundled-model" {
		t.Fatalf("extracted content = %q", content)
	}
}
