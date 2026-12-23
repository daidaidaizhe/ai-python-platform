package model

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCompatibleProviderTurnsChatResponseIntoFileChange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s", r.Method)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if body["model"] != "classroom-small-model" {
			t.Fatalf("model = %#v", body["model"])
		}
		content := "说明文字\n```json\n" + `{
  "summary": "创建问候程序",
  "changes": [{"path": "main.py", "content": "print('你好')\n"}],
  "runRequested": true,
  "explanation": "使用 print 输出文字。"
}` + "\n```"
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{
				"message": map[string]any{"role": "assistant", "content": content},
			}},
		})
	}))
	defer server.Close()

	provider := &CompatibleProvider{
		Endpoint:   server.URL + "/v1",
		Model:      "classroom-small-model",
		HTTPClient: server.Client(),
	}
	response, err := provider.Generate(context.Background(), Request{Goal: "打印你好"})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if len(response.Changes) != 1 || !strings.Contains(response.Changes[0].Content, "你好") {
		t.Fatalf("response = %#v", response)
	}
}

func TestCompatibleProviderLoadChecksThatLocalServiceIsReachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
	}))
	defer server.Close()

	provider := &CompatibleProvider{
		Endpoint:   server.URL + "/v1",
		Model:      "local-model",
		HTTPClient: server.Client(),
	}
	if err := provider.Load(context.Background()); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	provider.Endpoint = "http://127.0.0.1:1/v1"
	if err := provider.Load(context.Background()); err == nil {
		t.Fatal("Load() succeeded for an unreachable local service")
	}
}
