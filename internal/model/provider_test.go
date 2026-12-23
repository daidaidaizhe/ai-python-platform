package model

import (
	"context"
	"strings"
	"testing"
)

func TestMockProviderProducesRunnableGradeStatisticsChange(t *testing.T) {
	provider := &MockProvider{}
	if err := provider.Load(context.Background()); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	response, err := provider.Generate(context.Background(), Request{
		Goal: "请做一个统计三门课程平均成绩的 Python 程序",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if len(response.Changes) != 1 || response.Changes[0].Path != "main.py" {
		t.Fatalf("changes = %#v", response.Changes)
	}
	code := response.Changes[0].Content
	if !strings.Contains(code, "平均分") || !strings.Contains(code, "statistics") {
		t.Fatalf("generated code is not grade statistics program:\n%s", code)
	}
	if !response.RunRequested {
		t.Fatal("RunRequested = false, want true")
	}
}

func TestMockProviderSupportsEveryBuiltInClassroomExample(t *testing.T) {
	provider := &MockProvider{}
	tests := []struct {
		goal    string
		content string
	}{
		{goal: "打印一份今日学习清单，并显示完成进度", content: "学习清单"},
		{goal: "分析一段文字中出现最多的词语", content: "Counter"},
	}
	for _, test := range tests {
		t.Run(test.content, func(t *testing.T) {
			response, err := provider.Generate(context.Background(), Request{Goal: test.goal})
			if err != nil {
				t.Fatalf("Generate() error = %v", err)
			}
			if len(response.Changes) != 1 || !strings.Contains(response.Changes[0].Content, test.content) {
				t.Fatalf("response = %#v", response)
			}
		})
	}
}
