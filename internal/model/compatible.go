package model

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type CompatibleProvider struct {
	Endpoint   string
	Model      string
	HTTPClient *http.Client
}

func (p *CompatibleProvider) Load(ctx context.Context) error {
	if strings.TrimSpace(p.Endpoint) == "" || strings.TrimSpace(p.Model) == "" {
		return fmt.Errorf("本地模型接口地址和模型名称不能为空")
	}
	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	url := strings.TrimRight(p.Endpoint, "/") + "/models"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("无法连接本地模型服务: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("本地模型服务检查失败，返回状态 %d", response.StatusCode)
	}
	return nil
}

func (p *CompatibleProvider) Stop(context.Context) error {
	return nil
}

func (p *CompatibleProvider) Generate(ctx context.Context, request Request) (Response, error) {
	payload := map[string]any{
		"model": p.Model,
		"messages": []map[string]string{
			{
				"role": "system",
				"content": `你是 Python 入门教学助手。根据学生目标和当前文件，返回一个 JSON 对象，不要输出 JSON 以外的内容。
JSON 格式必须是：
{"summary":"修改摘要","changes":[{"path":"main.py","content":"完整的新文件内容"}],"runRequested":true,"explanation":"给学生的简短解释"}
只创建项目内的相对路径。优先使用 main.py，只使用 Python 标准库，不写需要终端输入的交互程序。`,
			},
			{"role": "user", "content": buildUserPrompt(request)},
		},
		"temperature": 0.1,
		"max_tokens":  2048,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return Response{}, err
	}

	url := strings.TrimRight(p.Endpoint, "/") + "/chat/completions"
	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpRequest.Header.Set("Content-Type", "application/json")

	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}
	httpResponse, err := client.Do(httpRequest)
	if err != nil {
		return Response{}, fmt.Errorf("连接本地模型服务失败: %w", err)
	}
	defer httpResponse.Body.Close()
	data, err := io.ReadAll(io.LimitReader(httpResponse.Body, 2<<20))
	if err != nil {
		return Response{}, err
	}
	if httpResponse.StatusCode < 200 || httpResponse.StatusCode >= 300 {
		return Response{}, fmt.Errorf("本地模型服务返回 %d: %s", httpResponse.StatusCode, strings.TrimSpace(string(data)))
	}

	var completion struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &completion); err != nil {
		return Response{}, fmt.Errorf("无法解析模型服务响应: %w", err)
	}
	if len(completion.Choices) == 0 {
		return Response{}, fmt.Errorf("模型服务没有返回候选结果")
	}
	return parseResponseJSON(completion.Choices[0].Message.Content)
}

func buildUserPrompt(request Request) string {
	data, _ := json.Marshal(request)
	if request.Error == "" {
		return "学生目标：" + request.Goal + "\n上下文：" + string(data)
	}
	return "学生目标：" + request.Goal + "\n上次运行失败，请根据真实错误修复。上下文：" + string(data)
}

func parseResponseJSON(content string) (Response, error) {
	start := strings.Index(content, "{")
	end := strings.LastIndex(content, "}")
	if start < 0 || end < start {
		return Response{}, fmt.Errorf("模型没有返回约定的 JSON")
	}
	var response Response
	if err := json.Unmarshal([]byte(content[start:end+1]), &response); err != nil {
		return Response{}, fmt.Errorf("模型返回的 JSON 无效: %w", err)
	}
	if len(response.Changes) == 0 {
		return Response{}, fmt.Errorf("模型没有提出文件修改")
	}
	return response, nil
}
