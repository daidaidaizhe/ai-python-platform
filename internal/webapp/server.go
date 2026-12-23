package webapp

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"ai-python-platform/internal/config"
	"ai-python-platform/internal/model"
	"ai-python-platform/internal/runner"
	"ai-python-platform/internal/session"
	"ai-python-platform/internal/tutor"
)

//go:embed web/*
var webAssets embed.FS

type ModelInfo struct {
	Status   string `json:"status"`
	Provider string `json:"provider"`
	Name     string `json:"name"`
	Message  string `json:"message"`
}

type Turn struct {
	Goal      string             `json:"goal"`
	Result    tutor.SubmitResult `json:"result"`
	CreatedAt time.Time          `json:"createdAt"`
}

type localModelFactory func(config.RegisteredModel, int, int) model.Provider

type Server struct {
	mu                sync.Mutex
	dataDir           string
	interpreter       string
	configStore       *config.Store
	settings          config.Settings
	sessions          *session.Manager
	current           *session.Session
	provider          model.Provider
	runner            *runner.PythonRunner
	mux               *http.ServeMux
	modelInfo         ModelInfo
	llamaServer       string
	localModelFactory localModelFactory
	autoLoadOnce      sync.Once
	files             map[string]string
	history           []Turn
}

func New(dataDir, interpreter string) (*Server, error) {
	return NewWithRuntime(dataDir, interpreter, "")
}

func NewWithRuntime(dataDir, interpreter, llamaServer string) (*Server, error) {
	store := &config.Store{Path: filepath.Join(dataDir, "config.json")}
	settings, err := store.Load()
	if err != nil {
		return nil, err
	}
	sessions, err := session.NewManager(filepath.Join(dataDir, "sessions"))
	if err != nil {
		return nil, err
	}
	if err := sessions.CleanupStale(); err != nil {
		return nil, err
	}
	current, err := sessions.Start()
	if err != nil {
		return nil, err
	}
	server := &Server{
		dataDir:     dataDir,
		interpreter: interpreter,
		configStore: store,
		settings:    settings,
		llamaServer: llamaServer,
		sessions:    sessions,
		current:     current,
		runner:      &runner.PythonRunner{Interpreter: interpreter, Timeout: 30 * time.Second},
		mux:         http.NewServeMux(),
		files:       make(map[string]string),
		modelInfo: ModelInfo{
			Status:  "needs_selection",
			Message: "请先选择并加载一个大模型",
		},
	}
	if settings.AutoLoadModelID != "" {
		server.modelInfo = ModelInfo{
			Status:   "loading",
			Provider: "llama_cpp",
			Name:     "正在加载内置模型",
			Message:  "正在启动内置 GGUF 模型",
		}
		for _, registered := range settings.Models {
			if registered.ID == settings.AutoLoadModelID {
				server.modelInfo.Name = registered.Name
				break
			}
		}
	}
	server.localModelFactory = func(registered config.RegisteredModel, contextSize, threads int) model.Provider {
		return &model.LlamaServerProvider{
			Executable:  llamaServer,
			ModelPath:   registered.Path,
			ModelName:   registered.Name,
			LogDir:      filepath.Join(dataDir, "logs"),
			ContextSize: contextSize,
			Threads:     threads,
		}
	}
	server.routes()
	return server, nil
}

func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provider != nil {
		_ = s.provider.Stop(context.Background())
	}
	_ = s.sessions.End()
}

func (s *Server) routes() {
	s.mux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	s.mux.HandleFunc("/api/model/load", s.handleModelLoad)
	s.mux.HandleFunc("/api/model/unload", s.handleModelUnload)
	s.mux.HandleFunc("/api/chat", s.handleChat)
	s.mux.HandleFunc("/api/run", s.handleRun)
	s.mux.HandleFunc("/api/file", s.handleFile)
	s.mux.HandleFunc("/api/session/reset", s.handleSessionReset)
	s.mux.HandleFunc("/api/settings", s.handleSettings)
	s.mux.HandleFunc("/api/models/scan", s.handleModelScan)
	s.mux.HandleFunc("/api/models/register", s.handleModelRegister)
	s.mux.HandleFunc("/api/models/default", s.handleModelDefault)
	s.mux.HandleFunc("/api/models/remove", s.handleModelRemove)

	assets, err := fs.Sub(webAssets, "web")
	if err == nil {
		s.mux.Handle("/assets/", http.StripPrefix("/assets/", http.FileServer(http.FS(assets))))
	}
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := webAssets.ReadFile("web/index.html")
		if err != nil {
			writeError(w, http.StatusInternalServerError, "界面资源缺失")
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})
}

func (s *Server) rebuildProvider() error {
	s.provider = nil
	var provider model.Provider
	modelInfo := ModelInfo{Provider: s.settings.Provider}
	switch s.settings.Provider {
	case "", "mock":
		provider = &model.MockProvider{}
		modelInfo.Provider = "mock"
		modelInfo.Name = "课堂演示模型"
	case "compatible":
		provider = &model.CompatibleProvider{
			Endpoint: s.settings.Endpoint,
			Model:    s.settings.RemoteModel,
		}
		modelInfo.Name = s.settings.RemoteModel
		if modelInfo.Name == "" {
			modelInfo.Name = "本机兼容模型"
		}
	default:
		return fmt.Errorf("不支持的模型接口类型: %s", s.settings.Provider)
	}
	if err := provider.Load(context.Background()); err != nil {
		s.modelInfo = ModelInfo{Status: "error", Provider: modelInfo.Provider, Name: modelInfo.Name, Message: err.Error()}
		return err
	}
	s.provider = provider
	modelInfo.Status = "ready"
	modelInfo.Message = "教师配置的本地模型接口已加载"
	s.modelInfo = modelInfo
	return nil
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	s.triggerAutoLoad()
	s.mu.Lock()
	defer s.mu.Unlock()
	files := make([]model.FileChange, 0, len(s.files))
	if content, ok := s.files["main.py"]; ok {
		files = append(files, model.FileChange{Path: "main.py", Content: content})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"model":    s.modelInfo,
		"session":  s.current,
		"settings": s.settings,
		"files":    files,
		"history":  s.history,
	})
}

func (s *Server) triggerAutoLoad() {
	modelID := s.settings.AutoLoadModelID
	if modelID == "" {
		return
	}
	s.autoLoadOnce.Do(func() {
		go s.loadAutoModel(context.Background(), modelID, s.settings.ContextSize, s.settings.Threads)
	})
}

func (s *Server) loadAutoModel(ctx context.Context, modelID string, contextSize, threads int) {
	s.mu.Lock()
	var selected *config.RegisteredModel
	for index := range s.settings.Models {
		if s.settings.Models[index].ID == modelID {
			copy := s.settings.Models[index]
			selected = &copy
			break
		}
	}
	if selected == nil {
		s.modelInfo = ModelInfo{
			Status:   "error",
			Provider: "llama_cpp",
			Name:     "内置模型",
			Message:  "找不到安装时配置的默认模型",
		}
		s.mu.Unlock()
		return
	}
	factory := s.localModelFactory
	s.mu.Unlock()

	provider := factory(*selected, contextSize, threads)
	if provider == nil {
		s.mu.Lock()
		s.modelInfo = ModelInfo{
			Status:   "error",
			Provider: "llama_cpp",
			Name:     selected.Name,
			Message:  "平台没有可用的 GGUF 推理接口",
		}
		s.mu.Unlock()
		return
	}
	if err := provider.Load(ctx); err != nil {
		s.mu.Lock()
		s.modelInfo = ModelInfo{
			Status:   "error",
			Provider: "llama_cpp",
			Name:     selected.Name,
			Message:  err.Error(),
		}
		s.mu.Unlock()
		return
	}
	s.mu.Lock()
	s.provider = provider
	s.modelInfo = ModelInfo{
		Status:   "ready",
		Provider: "llama_cpp",
		Name:     selected.Name,
		Message:  "内置 GGUF 模型已自动加载",
	}
	s.mu.Unlock()
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var request struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		writeError(w, http.StatusConflict, "课堂会话已经结束")
		return
	}
	if s.provider == nil {
		writeError(w, http.StatusConflict, "请先选择并加载一个大模型")
		return
	}
	service := &tutor.Service{Provider: s.provider, Runner: s.runner}
	result, err := service.Submit(r.Context(), s.current.Workspace, request.Message)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	for _, file := range result.Files {
		s.files[file.Path] = file.Content
	}
	s.history = append(s.history, Turn{Goal: request.Message, Result: result, CreatedAt: time.Now()})
	writeJSON(w, http.StatusOK, map[string]any{
		"result": result,
		"files":  result.Files,
	})
}

func (s *Server) handleModelLoad(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var request struct {
		Provider          string `json:"provider"`
		Endpoint          string `json:"endpoint"`
		RemoteModel       string `json:"remoteModel"`
		RegisteredModelID string `json:"registeredModelID"`
		ContextSize       int    `json:"contextSize"`
		Threads           int    `json:"threads"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "模型配置格式错误")
		return
	}
	if request.Provider == "" {
		request.Provider = "mock"
	}
	if request.ContextSize <= 0 {
		request.ContextSize = 4096
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provider != nil {
		_ = s.provider.Stop(r.Context())
	}
	if request.Provider == "llama_cpp" {
		var selected *config.RegisteredModel
		for index := range s.settings.Models {
			if s.settings.Models[index].ID == request.RegisteredModelID {
				selected = &s.settings.Models[index]
				break
			}
		}
		if selected == nil {
			writeError(w, http.StatusNotFound, "找不到教师登记的模型文件")
			return
		}
		if info, err := os.Stat(selected.Path); err != nil || info.IsDir() {
			writeError(w, http.StatusUnprocessableEntity, "模型文件不存在："+selected.Path)
			return
		}
		provider := s.localModelFactory(*selected, request.ContextSize, request.Threads)
		if provider == nil {
			writeError(w, http.StatusUnprocessableEntity, "平台没有可用的 GGUF 推理接口")
			return
		}
		if err := provider.Load(r.Context()); err != nil {
			s.modelInfo = ModelInfo{
				Status:   "error",
				Provider: "llama_cpp",
				Name:     selected.Name,
				Message:  err.Error(),
			}
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		s.provider = provider
		s.settings.Provider = "llama_cpp"
		s.settings.DefaultModelID = selected.ID
		s.settings.ContextSize = request.ContextSize
		s.settings.Threads = request.Threads
		s.modelInfo = ModelInfo{
			Status:   "ready",
			Provider: "llama_cpp",
			Name:     selected.Name,
			Message:  "教师登记的 GGUF 模型已加载",
		}
		if err := s.configStore.Save(s.settings); err != nil {
			_ = provider.Stop(r.Context())
			s.provider = nil
			writeError(w, http.StatusInternalServerError, "保存模型选择失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"model": s.modelInfo, "settings": s.settings})
		return
	}
	s.settings.Provider = request.Provider
	s.settings.Endpoint = request.Endpoint
	s.settings.RemoteModel = request.RemoteModel
	s.settings.ContextSize = request.ContextSize
	s.settings.Threads = request.Threads
	if err := s.rebuildProvider(); err != nil {
		_ = s.configStore.Save(s.settings)
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	if err := s.configStore.Save(s.settings); err != nil {
		_ = s.provider.Stop(r.Context())
		s.provider = nil
		writeError(w, http.StatusInternalServerError, "保存模型配置失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": s.modelInfo, "settings": s.settings})
}

func (s *Server) handleModelUnload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.provider != nil {
		_ = s.provider.Stop(r.Context())
	}
	s.provider = nil
	s.modelInfo = ModelInfo{
		Status:  "needs_selection",
		Message: "请先选择并加载一个大模型",
	}
	writeJSON(w, http.StatusOK, map[string]any{"model": s.modelInfo})
}

func (s *Server) handleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		writeError(w, http.StatusConflict, "课堂会话已经结束")
		return
	}
	run, err := s.runner.Run(r.Context(), s.current.Workspace, "main.py")
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run})
}

func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "只支持 PUT")
		return
	}
	var request struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "文件内容格式错误")
		return
	}
	if request.Path != "main.py" {
		writeError(w, http.StatusBadRequest, "当前版本只允许编辑 main.py")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.current == nil {
		writeError(w, http.StatusConflict, "课堂会话已经结束")
		return
	}
	target, err := projectPath(s.current.Workspace, request.Path)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := os.WriteFile(target, []byte(request.Content), 0o600); err != nil {
		writeError(w, http.StatusInternalServerError, "保存代码失败")
		return
	}
	s.files[request.Path] = request.Content
	writeJSON(w, http.StatusOK, map[string]bool{"saved": true})
}

func (s *Server) handleSessionReset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := s.sessions.Start()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "无法创建新的课堂会话")
		return
	}
	s.current = next
	s.files = make(map[string]string)
	s.history = nil
	writeJSON(w, http.StatusOK, map[string]any{"session": next})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"settings": s.settings, "model": s.modelInfo})
	case http.MethodPut:
		var next config.Settings
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&next); err != nil {
			writeError(w, http.StatusBadRequest, "模型配置格式错误")
			return
		}
		if next.ContextSize <= 0 {
			next.ContextSize = 4096
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if err := s.configStore.Save(next); err != nil {
			writeError(w, http.StatusInternalServerError, "保存模型配置失败")
			return
		}
		s.settings = next
		writeJSON(w, http.StatusOK, map[string]any{"settings": s.settings, "model": s.modelInfo})
	default:
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET 或 PUT")
	}
}

func (s *Server) handleModelScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var request struct {
		Folder string `json:"folder"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || strings.TrimSpace(request.Folder) == "" {
		writeError(w, http.StatusBadRequest, "请填写要搜索的模型文件夹")
		return
	}
	request.Folder = strings.Trim(strings.TrimSpace(request.Folder), `"`)
	info, err := os.Stat(request.Folder)
	if err != nil || !info.IsDir() {
		writeError(w, http.StatusBadRequest, "模型文件夹不存在或不是文件夹")
		return
	}
	found, err := model.DiscoverGGUF(request.Folder)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, "搜索模型失败: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": found})
}

func (s *Server) handleModelRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var request struct {
		Name string `json:"name"`
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "模型信息格式错误")
		return
	}
	if !strings.EqualFold(filepath.Ext(request.Path), ".gguf") {
		writeError(w, http.StatusBadRequest, "第一版只登记 GGUF 模型文件")
		return
	}
	info, err := os.Stat(request.Path)
	if err != nil || info.IsDir() {
		writeError(w, http.StatusBadRequest, "模型文件不存在")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, registered := range s.settings.Models {
		if strings.EqualFold(filepath.Clean(registered.Path), filepath.Clean(request.Path)) {
			writeJSON(w, http.StatusOK, map[string]any{"settings": s.settings})
			return
		}
	}
	displayName := strings.TrimSpace(request.Name)
	if displayName == "" {
		displayName = strings.TrimSuffix(filepath.Base(request.Path), filepath.Ext(request.Path))
	}
	registered := config.RegisteredModel{
		ID:   fmt.Sprintf("model-%d", time.Now().UnixNano()),
		Name: displayName,
		Path: request.Path,
		Size: info.Size(),
	}
	s.settings.Models = append(s.settings.Models, registered)
	if s.settings.DefaultModelID == "" {
		s.settings.DefaultModelID = registered.ID
	}
	if err := s.configStore.Save(s.settings); err != nil {
		writeError(w, http.StatusInternalServerError, "保存模型路径失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.settings})
}

func (s *Server) handleModelDefault(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var request struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "模型编号格式错误")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	found := false
	for _, registered := range s.settings.Models {
		if registered.ID == request.ID {
			found = true
			break
		}
	}
	if !found {
		writeError(w, http.StatusNotFound, "找不到已登记的模型")
		return
	}
	s.settings.DefaultModelID = request.ID
	if err := s.configStore.Save(s.settings); err != nil {
		writeError(w, http.StatusInternalServerError, "保存默认模型失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.settings})
}

func (s *Server) handleModelRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	var request struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeError(w, http.StatusBadRequest, "模型编号格式错误")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	filtered := s.settings.Models[:0]
	removed := false
	for _, registered := range s.settings.Models {
		if registered.ID == request.ID {
			removed = true
			continue
		}
		filtered = append(filtered, registered)
	}
	if !removed {
		writeError(w, http.StatusNotFound, "找不到已登记的模型")
		return
	}
	s.settings.Models = filtered
	if s.settings.DefaultModelID == request.ID {
		s.settings.DefaultModelID = ""
	}
	if err := s.configStore.Save(s.settings); err != nil {
		writeError(w, http.StatusInternalServerError, "移除模型登记失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": s.settings})
}

func projectPath(root, relative string) (string, error) {
	if relative == "" || filepath.IsAbs(relative) {
		return "", errors.New("文件路径不安全")
	}
	absoluteRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absoluteRoot, filepath.FromSlash(relative))
	rel, err := filepath.Rel(absoluteRoot, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errors.New("只能修改当前课堂工作区中的文件")
	}
	return target, nil
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
