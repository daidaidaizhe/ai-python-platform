package webapp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-python-platform/internal/config"
	"ai-python-platform/internal/model"
)

func testPython(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"python3", "python"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path
		}
	}
	t.Skip("Python interpreter unavailable")
	return ""
}

func TestChatAPITurnsNaturalLanguageIntoRunningPythonProgram(t *testing.T) {
	app, err := New(filepath.Join(t.TempDir(), "session-data"), testPython(t))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer app.Close()
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	loadResponse, err := http.Post(server.URL+"/api/model/load", "application/json", bytes.NewBufferString(`{"provider":"mock"}`))
	if err != nil {
		t.Fatalf("POST /api/model/load: %v", err)
	}
	defer loadResponse.Body.Close()
	if loadResponse.StatusCode != http.StatusOK {
		t.Fatalf("model load status = %d", loadResponse.StatusCode)
	}

	body := bytes.NewBufferString(`{"message":"统计三门课程平均成绩"}`)
	response, err := http.Post(server.URL+"/api/chat", "application/json", body)
	if err != nil {
		t.Fatalf("POST /api/chat: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}

	var payload struct {
		Result struct {
			Summary string `json:"summary"`
			Run     struct {
				ExitCode int    `json:"exitCode"`
				Stdout   string `json:"stdout"`
			} `json:"run"`
		} `json:"result"`
		Files []struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		} `json:"files"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if payload.Result.Run.ExitCode != 0 || !strings.Contains(payload.Result.Run.Stdout, "平均分") {
		t.Fatalf("run result = %#v", payload.Result.Run)
	}
	if len(payload.Files) != 1 || payload.Files[0].Path != "main.py" {
		t.Fatalf("files = %#v", payload.Files)
	}
}

func TestChatIsBlockedUntilStudentExplicitlyLoadsAModel(t *testing.T) {
	app, err := New(filepath.Join(t.TempDir(), "session-data"), testPython(t))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer app.Close()
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	bootstrap, err := http.Get(server.URL + "/api/bootstrap")
	if err != nil {
		t.Fatal(err)
	}
	defer bootstrap.Body.Close()
	var state struct {
		Model struct {
			Status string `json:"status"`
		} `json:"model"`
	}
	if err := json.NewDecoder(bootstrap.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if state.Model.Status != "needs_selection" {
		t.Fatalf("model status = %q, want needs_selection", state.Model.Status)
	}

	chat, err := http.Post(server.URL+"/api/chat", "application/json", bytes.NewBufferString(`{"message":"成绩统计"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer chat.Body.Close()
	if chat.StatusCode != http.StatusConflict {
		t.Fatalf("chat status = %d, want 409 before model selection", chat.StatusCode)
	}
}

func TestRootServesTheOfflineStudentWorkbench(t *testing.T) {
	app, err := New(filepath.Join(t.TempDir(), "session-data"), testPython(t))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	defer app.Close()
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	response, err := http.Get(server.URL + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	var page bytes.Buffer
	if _, err := page.ReadFrom(response.Body); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "AI Python 创作台") {
		t.Fatalf("page does not contain workbench title")
	}
}

func TestAppStillOpensWhenConfiguredModelServiceIsUnavailable(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "session-data")
	store := &config.Store{Path: filepath.Join(dataDir, "config.json")}
	if err := store.Save(config.Settings{
		Provider:       "compatible",
		Endpoint:       "http://127.0.0.1:1/v1",
		RemoteModel:    "missing-local-model",
		ContextSize:    4096,
		DefaultModelID: "",
	}); err != nil {
		t.Fatal(err)
	}

	app, err := New(dataDir, testPython(t))
	if err != nil {
		t.Fatalf("New() should keep the workbench open: %v", err)
	}
	defer app.Close()
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	response, err := http.Get(server.URL + "/api/bootstrap")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var payload struct {
		Model struct {
			Status string `json:"status"`
		} `json:"model"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Model.Status != "needs_selection" {
		t.Fatalf("startup model status = %q, want needs_selection", payload.Model.Status)
	}

	load, err := http.Post(
		server.URL+"/api/model/load",
		"application/json",
		bytes.NewBufferString(`{"provider":"compatible","endpoint":"http://127.0.0.1:1/v1","remoteModel":"missing-local-model"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer load.Body.Close()
	if load.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unavailable model load status = %d, want 422", load.StatusCode)
	}

	after, err := http.Get(server.URL + "/api/bootstrap")
	if err != nil {
		t.Fatal(err)
	}
	defer after.Body.Close()
	if err := json.NewDecoder(after.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Model.Status != "error" {
		t.Fatalf("failed load status = %q, want error", payload.Model.Status)
	}
}

func TestTeacherSavingAModelPresetDoesNotSkipStudentModelSelection(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "session-data")
	app, err := New(dataDir, testPython(t))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	request, err := http.NewRequest(
		http.MethodPut,
		server.URL+"/api/settings",
		bytes.NewBufferString(`{"provider":"compatible","endpoint":"http://127.0.0.1:1234/v1","remoteModel":"classroom-model","contextSize":4096}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("settings status = %d", response.StatusCode)
	}

	bootstrap, err := http.Get(server.URL + "/api/bootstrap")
	if err != nil {
		t.Fatal(err)
	}
	defer bootstrap.Body.Close()
	var payload struct {
		Model struct {
			Status string `json:"status"`
		} `json:"model"`
	}
	if err := json.NewDecoder(bootstrap.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Model.Status != "needs_selection" {
		t.Fatalf("teacher save changed student gate to %q", payload.Model.Status)
	}
}

func TestStudentCanLoadRegisteredGGUFModelThroughModelGate(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "session-data")
	modelPath := filepath.Join(t.TempDir(), "class-model.gguf")
	if err := os.WriteFile(modelPath, []byte("gguf-placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &config.Store{Path: filepath.Join(dataDir, "config.json")}
	if err := store.Save(config.Settings{
		Provider:    "mock",
		ContextSize: 4096,
		Models: []config.RegisteredModel{{
			ID:   "class-model",
			Name: "课堂 GGUF",
			Path: modelPath,
			Size: 15,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	app, err := New(dataDir, testPython(t))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	loaded := false
	app.localModelFactory = func(registered config.RegisteredModel, contextSize, threads int) model.Provider {
		loaded = true
		if registered.ID != "class-model" || contextSize != 2048 || threads != 3 {
			t.Fatalf("factory input = %#v, ctx=%d, threads=%d", registered, contextSize, threads)
		}
		return &model.MockProvider{}
	}
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	response, err := http.Post(
		server.URL+"/api/model/load",
		"application/json",
		bytes.NewBufferString(`{"provider":"llama_cpp","registeredModelID":"class-model","contextSize":2048,"threads":3}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		var body bytes.Buffer
		_, _ = body.ReadFrom(response.Body)
		t.Fatalf("load status = %d: %s", response.StatusCode, body.String())
	}
	if !loaded {
		t.Fatal("registered GGUF model provider was not started")
	}
	var payload struct {
		Model struct {
			Provider string `json:"provider"`
			Status   string `json:"status"`
		} `json:"model"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload.Model.Provider != "llama_cpp" || payload.Model.Status != "ready" {
		t.Fatalf("model = %#v", payload.Model)
	}
}

func TestInstalledDefaultGGUFModelLoadsAutomaticallyAtStartup(t *testing.T) {
	dataDir := filepath.Join(t.TempDir(), "session-data")
	modelPath := filepath.Join(t.TempDir(), "bundled-qwen.gguf")
	if err := os.WriteFile(modelPath, []byte("gguf-placeholder"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := &config.Store{Path: filepath.Join(dataDir, "config.json")}
	if err := store.Save(config.Settings{
		Provider:        "llama_cpp",
		AutoLoadModelID: "bundled-qwen",
		DefaultModelID:  "bundled-qwen",
		ContextSize:     4096,
		Threads:         4,
		Models: []config.RegisteredModel{{
			ID:   "bundled-qwen",
			Name: "Qwen 1.5B",
			Path: modelPath,
			Size: 15,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	app, err := New(dataDir, testPython(t))
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	started := false
	app.localModelFactory = func(registered config.RegisteredModel, contextSize, threads int) model.Provider {
		started = true
		return &model.MockProvider{}
	}
	// NewWithRuntime is the production path; assign the factory before autoload in this test
	// by rebuilding the server state through the explicit loader is not needed when startup is fast.
	server := httptest.NewServer(app.Handler())
	defer server.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		response, requestErr := http.Get(server.URL + "/api/bootstrap")
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		var payload struct {
			Model struct {
				Status string `json:"status"`
			} `json:"model"`
		}
		_ = json.NewDecoder(response.Body).Decode(&payload)
		_ = response.Body.Close()
		if payload.Model.Status == "ready" {
			if !started {
				t.Fatal("automatic model load did not use the registered model factory")
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("installed default model was not loaded automatically")
}
