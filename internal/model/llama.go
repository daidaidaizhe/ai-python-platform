package model

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed aipython_schema.json
var aipythonJSONSchema []byte

type LlamaServerProvider struct {
	Executable     string
	ModelPath      string
	ModelName      string
	LogDir         string
	ContextSize    int
	Threads        int
	StartupTimeout time.Duration

	mu         sync.Mutex
	cmd        *exec.Cmd
	done       chan error
	logFile    *os.File
	compatible *CompatibleProvider
}

func (p *LlamaServerProvider) Load(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if strings.TrimSpace(p.Executable) == "" {
		return errors.New("平台没有可用的内置 GGUF 推理程序")
	}
	if info, err := os.Stat(p.Executable); err != nil || info.IsDir() {
		return errors.New("平台内置的 GGUF 推理程序不存在")
	}
	if info, err := os.Stat(p.ModelPath); err != nil || info.IsDir() {
		return fmt.Errorf("模型文件不存在：%s", p.ModelPath)
	}
	if err := p.stopLocked(); err != nil {
		return err
	}

	port, err := freeLocalPort()
	if err != nil {
		return err
	}
	if p.ContextSize <= 0 {
		p.ContextSize = 4096
	}
	logFile, err := p.openLog()
	if err != nil {
		return err
	}
	schemaPath := filepath.Join(filepath.Dir(logFile.Name()), "aipython_schema.json")
	if err := os.WriteFile(schemaPath, aipythonJSONSchema, 0o600); err != nil {
		_ = logFile.Close()
		return err
	}
	cmd := exec.Command(p.Executable, llamaServerArgs(p.ModelPath, schemaPath, port, p.ContextSize, p.Threads)...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	configureModelProcess(cmd)
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return fmt.Errorf("无法启动 GGUF 推理程序：%w", err)
	}
	p.cmd = cmd
	p.logFile = logFile
	p.done = make(chan error, 1)
	go func() {
		p.done <- cmd.Wait()
		close(p.done)
	}()

	timeout := p.StartupTimeout
	if timeout <= 0 {
		timeout = 3 * time.Minute
	}
	waitContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	endpoint := "http://127.0.0.1:" + strconv.Itoa(port)
	if err := p.waitUntilReady(waitContext, endpoint); err != nil {
		logTail := p.logTail()
		_ = p.stopLocked()
		if logTail != "" {
			return fmt.Errorf("%w\n推理程序日志：%s", err, logTail)
		}
		return err
	}
	p.compatible = &CompatibleProvider{
		Endpoint: endpoint + "/v1",
		Model:    "classroom-model",
	}
	return nil
}

func (p *LlamaServerProvider) Generate(ctx context.Context, request Request) (Response, error) {
	p.mu.Lock()
	compatible := p.compatible
	p.mu.Unlock()
	if compatible == nil {
		return Response{}, errors.New("所选 GGUF 模型尚未加载")
	}
	return compatible.Generate(ctx, request)
}

func (p *LlamaServerProvider) Stop(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stopLocked()
}

func (p *LlamaServerProvider) waitUntilReady(ctx context.Context, endpoint string) error {
	client := &http.Client{Timeout: 2 * time.Second}
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	for {
		response, err := client.Get(endpoint + "/health")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errors.New("加载模型超时，请换用更小的模型或降低上下文长度")
		case processErr, ok := <-p.done:
			if !ok {
				return errors.New("GGUF 推理程序提前退出")
			}
			if processErr != nil {
				return fmt.Errorf("GGUF 推理程序提前退出：%w", processErr)
			}
			return errors.New("GGUF 推理程序提前退出")
		case <-ticker.C:
		}
	}
}

func (p *LlamaServerProvider) stopLocked() error {
	if p.cmd == nil || p.cmd.Process == nil {
		p.closeLogLocked()
		return nil
	}
	_ = p.cmd.Process.Kill()
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
	}
	p.cmd = nil
	p.done = nil
	p.compatible = nil
	p.closeLogLocked()
	return nil
}

func (p *LlamaServerProvider) closeLogLocked() {
	if p.logFile != nil {
		_ = p.logFile.Close()
		p.logFile = nil
	}
}

func (p *LlamaServerProvider) openLog() (*os.File, error) {
	directory := p.LogDir
	if directory == "" {
		directory = os.TempDir()
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(filepath.Join(directory, "llama-server.log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
}

func (p *LlamaServerProvider) logTail() string {
	if p.logFile != nil {
		_ = p.logFile.Sync()
	}
	path := filepath.Join(p.LogDir, "llama-server.log")
	if p.LogDir == "" {
		path = filepath.Join(os.TempDir(), "llama-server.log")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	if len(data) > 2500 {
		data = data[len(data)-2500:]
	}
	return strings.TrimSpace(string(data))
}

func llamaServerArgs(modelPath, schemaPath string, port, contextSize, threads int) []string {
	args := []string{
		"--model", modelPath,
		"--host", "127.0.0.1",
		"--port", strconv.Itoa(port),
		"--ctx-size", strconv.Itoa(contextSize),
	}
	if threads > 0 {
		args = append(args, "--threads", strconv.Itoa(threads))
	}
	args = append(args,
		"--ngl", "99",
		"--alias", "classroom-model",
		"--json-schema-file", schemaPath,
		"--temp", "0.2",
		"--repeat-penalty", "1.05",
	)
	return args
}

func freeLocalPort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}
