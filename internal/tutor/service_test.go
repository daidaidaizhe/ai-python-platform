package tutor

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"ai-python-platform/internal/model"
	"ai-python-platform/internal/runner"
)

type sequenceProvider struct {
	requests []model.Request
	outputs  []model.Response
}

func (p *sequenceProvider) Load(context.Context) error { return nil }
func (p *sequenceProvider) Stop(context.Context) error { return nil }
func (p *sequenceProvider) Generate(_ context.Context, request model.Request) (model.Response, error) {
	p.requests = append(p.requests, request)
	index := len(p.requests) - 1
	if index >= len(p.outputs) {
		return p.outputs[len(p.outputs)-1], nil
	}
	return p.outputs[index], nil
}

func pythonForTest(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"python3", "python"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	t.Skip("Python interpreter unavailable")
	return ""
}

func TestSubmitAppliesGeneratedFilesAndReturnsRealPythonOutput(t *testing.T) {
	workspace := t.TempDir()
	service := &Service{
		Provider: &model.MockProvider{},
		Runner: &runner.PythonRunner{
			Interpreter: pythonForTest(t),
		},
	}

	result, err := service.Submit(context.Background(), workspace, "统计三门课程平均成绩")
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if result.Run == nil {
		t.Fatal("Run = nil, generated program was not executed")
	}
	if result.Run.ExitCode != 0 {
		t.Fatalf("program exit = %d, stderr = %q", result.Run.ExitCode, result.Run.Stderr)
	}
	if !strings.Contains(result.Run.Stdout, "全部成绩平均分") {
		t.Fatalf("stdout = %q", result.Run.Stdout)
	}
	if len(result.Files) != 1 || result.Files[0].Path != "main.py" {
		t.Fatalf("files = %#v", result.Files)
	}
}

func TestSubmitRepairsFailedProgramOnceUsingTheRealTraceback(t *testing.T) {
	workspace := t.TempDir()
	provider := &sequenceProvider{outputs: []model.Response{
		{
			Summary: "第一次实现",
			Changes: []model.FileChange{{
				Path:    "main.py",
				Content: "print(8 / 0)\n",
			}},
			RunRequested: true,
		},
		{
			Summary: "修复除法错误",
			Changes: []model.FileChange{{
				Path:    "main.py",
				Content: "print('修复后正常运行')\n",
			}},
			RunRequested: true,
		},
	}}
	service := &Service{
		Provider: provider,
		Runner: &runner.PythonRunner{
			Interpreter: pythonForTest(t),
		},
	}

	result, err := service.Submit(context.Background(), workspace, "运行一个除法程序")
	if err != nil {
		t.Fatalf("Submit() error = %v", err)
	}
	if len(provider.requests) != 2 {
		t.Fatalf("model calls = %d, want 2", len(provider.requests))
	}
	if !provider.requests[1].Repair || !strings.Contains(provider.requests[1].Error, "ZeroDivisionError") {
		t.Fatalf("repair request did not contain real traceback: %#v", provider.requests[1])
	}
	if result.Run == nil || result.Run.ExitCode != 0 || !strings.Contains(result.Run.Stdout, "修复后正常运行") {
		t.Fatalf("final run = %#v", result.Run)
	}
}
