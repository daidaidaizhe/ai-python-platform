package runner

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func testInterpreter(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"python3", "python"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	t.Skip("Python interpreter unavailable")
	return ""
}

func TestPythonRunnerExecutesEntryFileInWorkspaceAndCapturesOutput(t *testing.T) {
	workspace := t.TempDir()
	code := "from pathlib import Path\nprint('你好，Python')\nPath('result.txt').write_text('完成', encoding='utf-8')\n"
	if err := os.WriteFile(filepath.Join(workspace, "main.py"), []byte(code), 0o600); err != nil {
		t.Fatal(err)
	}

	run := &PythonRunner{
		Interpreter: testInterpreter(t),
		Timeout:     defaultTimeout,
	}
	result, err := run.Run(context.Background(), workspace, "main.py")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if result.ExitCode != 0 {
		t.Fatalf("ExitCode = %d, stderr = %q", result.ExitCode, result.Stderr)
	}
	if !strings.Contains(result.Stdout, "你好，Python") {
		t.Fatalf("stdout = %q", result.Stdout)
	}
	content, err := os.ReadFile(filepath.Join(workspace, "result.txt"))
	if err != nil {
		t.Fatalf("read result: %v", err)
	}
	if string(content) != "完成" {
		t.Fatalf("result = %q", content)
	}
}
