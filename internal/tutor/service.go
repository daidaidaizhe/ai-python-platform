package tutor

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"ai-python-platform/internal/model"
	"ai-python-platform/internal/runner"
)

type Service struct {
	Provider model.Provider
	Runner   *runner.PythonRunner
}

type SubmitResult struct {
	Summary     string             `json:"summary"`
	Explanation string             `json:"explanation"`
	Files       []model.FileChange `json:"files"`
	Run         *runner.Result     `json:"run,omitempty"`
}

func (s *Service) Submit(ctx context.Context, workspace, goal string) (SubmitResult, error) {
	response, err := s.Provider.Generate(ctx, model.Request{Goal: goal})
	if err != nil {
		return SubmitResult{}, err
	}
	if err := applyChanges(workspace, response.Changes); err != nil {
		return SubmitResult{}, err
	}

	result := SubmitResult{
		Summary:     response.Summary,
		Explanation: response.Explanation,
		Files:       response.Changes,
	}
	if response.RunRequested {
		entry, ok := pythonEntry(response.Changes)
		if !ok {
			return SubmitResult{}, errors.New("模型没有生成 Python 入口文件")
		}
		run, err := s.Runner.Run(ctx, workspace, entry)
		if err != nil {
			return SubmitResult{}, err
		}
		result.Run = &run
		if run.ExitCode != 0 || run.TimedOut {
			repair, err := s.Provider.Generate(ctx, model.Request{
				Goal:   goal,
				Files:  filesAsMap(response.Changes),
				Error:  strings.TrimSpace(run.Stderr + "\n" + run.Stdout),
				Repair: true,
			})
			if err != nil {
				return SubmitResult{}, err
			}
			if err := applyChanges(workspace, repair.Changes); err != nil {
				return SubmitResult{}, err
			}
			entry, ok = pythonEntry(repair.Changes)
			if !ok {
				return SubmitResult{}, errors.New("修复结果中没有 Python 入口文件")
			}
			repairedRun, err := s.Runner.Run(ctx, workspace, entry)
			if err != nil {
				return SubmitResult{}, err
			}
			result.Summary = repair.Summary
			result.Explanation = repair.Explanation
			result.Files = repair.Changes
			result.Run = &repairedRun
		}
	}
	return result, nil
}

func applyChanges(workspace string, changes []model.FileChange) error {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return err
	}
	for _, change := range changes {
		target, err := safeProjectPath(root, change.Path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(target, []byte(change.Content), 0o600); err != nil {
			return err
		}
	}
	return nil
}

func safeProjectPath(root, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) {
		return "", errors.New("模型返回了不安全的文件路径")
	}
	target := filepath.Join(root, filepath.FromSlash(relative))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("模型不能修改课堂工作区以外的文件")
	}
	return target, nil
}

func pythonEntry(changes []model.FileChange) (string, bool) {
	for _, change := range changes {
		if change.Path == "main.py" {
			return change.Path, true
		}
	}
	for _, change := range changes {
		if strings.EqualFold(filepath.Ext(change.Path), ".py") {
			return change.Path, true
		}
	}
	return "", false
}

func filesAsMap(changes []model.FileChange) map[string]string {
	files := make(map[string]string, len(changes))
	for _, change := range changes {
		files[change.Path] = change.Content
	}
	return files
}
