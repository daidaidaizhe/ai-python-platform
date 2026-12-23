package model

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLlamaHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_LLAMA_HELPER") != "1" {
		return
	}
	port := ""
	for index, value := range os.Args {
		if value == "--port" && index+1 < len(os.Args) {
			port = os.Args[index+1]
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v1/models", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"local-model"}]}`))
	})
	mux.HandleFunc("/v1/chat/completions", func(w http.ResponseWriter, _ *http.Request) {
		content := `{"summary":"真实模型修改","changes":[{"path":"main.py","content":"print('真实模型')\n"}],"runRequested":true,"explanation":"由测试推理进程返回"}`
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []any{map[string]any{
				"message": map[string]any{"role": "assistant", "content": content},
			}},
		})
	})
	if err := http.ListenAndServe("127.0.0.1:"+port, mux); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

func TestLlamaServerProviderStartsModelServesRequestsAndStops(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("shell helper is unavailable")
	}
	testBinary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GO_WANT_LLAMA_HELPER", "1")
	wrapper := filepath.Join(t.TempDir(), "llama-server")
	script := "#!/bin/sh\nexec '" + testBinary + "' -test.run='^TestLlamaHelperProcess$' -- \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(modelPath, []byte("gguf"), 0o600); err != nil {
		t.Fatal(err)
	}
	provider := &LlamaServerProvider{
		Executable:     wrapper,
		ModelPath:      modelPath,
		LogDir:         filepath.Join(t.TempDir(), "logs"),
		ContextSize:    2048,
		Threads:        2,
		StartupTimeout: 5 * time.Second,
	}
	if err := provider.Load(context.Background()); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	response, err := provider.Generate(context.Background(), Request{Goal: "任意自然语言任务"})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	if len(response.Changes) != 1 || response.Changes[0].Path != "main.py" {
		t.Fatalf("response = %#v", response)
	}
	if err := provider.Stop(context.Background()); err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
}
