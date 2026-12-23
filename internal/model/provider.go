package model

import (
	"context"
	"errors"
	"strings"
)

type Request struct {
	Goal   string            `json:"goal"`
	Files  map[string]string `json:"files,omitempty"`
	Error  string            `json:"error,omitempty"`
	Repair bool              `json:"repair,omitempty"`
}

type FileChange struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type Response struct {
	Summary      string       `json:"summary"`
	Changes      []FileChange `json:"changes"`
	RunRequested bool         `json:"runRequested"`
	Explanation  string       `json:"explanation"`
}

type Provider interface {
	Load(context.Context) error
	Generate(context.Context, Request) (Response, error)
	Stop(context.Context) error
}

type MockProvider struct{}

func (m *MockProvider) Load(context.Context) error {
	return nil
}

func (m *MockProvider) Stop(context.Context) error {
	return nil
}

func (m *MockProvider) Generate(_ context.Context, request Request) (Response, error) {
	var code, summary, explanation string
	switch {
	case strings.Contains(request.Goal, "成绩") || strings.Contains(request.Goal, "平均分"):
		summary = "创建成绩统计程序"
		explanation = "程序使用字典保存三门课程的成绩，通过 statistics.mean 计算每门课和全部成绩的平均分。"
		code = `import statistics

scores = {
    "语文": [86, 91, 78],
    "数学": [92, 88, 95],
    "英语": [80, 84, 89],
}

print("三门课程成绩统计")
print("-" * 28)
all_scores = []
for course, values in scores.items():
    average = statistics.mean(values)
    all_scores.extend(values)
    print(f"{course}：平均分 {average:.1f}")

print(f"全部成绩平均分：{statistics.mean(all_scores):.1f}")
print(f"最高分：{max(all_scores)}，最低分：{min(all_scores)}")
`
	case strings.Contains(request.Goal, "清单") || strings.Contains(request.Goal, "待办"):
		summary = "创建今日学习清单"
		explanation = "程序用列表保存任务，用布尔值记录完成状态，再通过切片和除法计算完成进度。"
		code = `tasks = [
    ("阅读 Python 基础", True),
    ("完成成绩分析", False),
    ("检查运行结果", True),
    ("写下一条修改需求", False),
]

print("今日学习清单")
print("-" * 28)
completed = 0
for index, (name, done) in enumerate(tasks, start=1):
    mark = "完成" if done else "待办"
    completed += int(done)
    print(f"{index}. [{mark}] {name}")

progress = completed / len(tasks) * 100
print(f"完成进度：{completed}/{len(tasks)}（{progress:.0f}%）")
`
	case strings.Contains(request.Goal, "词频") || strings.Contains(request.Goal, "高频") ||
		strings.Contains(request.Goal, "最多"):
		summary = "创建文字词频分析程序"
		explanation = "程序先清理标点并把文字切成词语，再用 Counter 统计次数，最后按出现频率排序。"
		code = `from collections import Counter
import re

text = "学习 Python 可以完成数据统计，学习代码也需要检查结果，结果比猜测更重要。"
words = re.findall(r"[\u4e00-\u9fff]{2}|[A-Za-z]+", text)
counts = Counter(words)

print("文字高频词")
print("-" * 28)
for word, count in counts.most_common(5):
    print(f"{word:<8} {count} 次")
`
	default:
		return Response{}, errors.New("演示模型暂时只支持成绩统计、学习清单和文字词频三个示例")
	}
	return Response{
		Summary: summary,
		Changes: []FileChange{{
			Path:    "main.py",
			Content: code,
		}},
		RunRequested: true,
		Explanation:  explanation,
	}, nil
}
