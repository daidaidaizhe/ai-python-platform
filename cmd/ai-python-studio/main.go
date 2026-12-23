package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"ai-python-platform/internal/runtimepack"
	"ai-python-platform/internal/webapp"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	dataDir, err := platformDataDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	logFile, err := os.OpenFile(filepath.Join(dataDir, "platform.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		defer logFile.Close()
		log.SetOutput(logFile)
	}

	interpreter, err := ensurePython(dataDir)
	if err != nil {
		return err
	}
	llamaServer, err := ensureLlamaServer(dataDir)
	if err != nil {
		log.Printf("GGUF runtime unavailable: %v", err)
		llamaServer = ""
	}
	app, err := webapp.NewWithRuntime(dataDir, interpreter, llamaServer)
	if err != nil {
		return err
	}
	defer app.Close()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return fmt.Errorf("无法启动本地课堂服务: %w", err)
	}
	server := &http.Server{
		Handler:           app.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	url := "http://" + listener.Addr().String()
	go func() {
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server stopped: %v", err)
		}
	}()

	windowClosed := openStudentWindow(url, dataDir)
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	select {
	case <-windowClosed:
	case <-signals:
	}
	shutdownContext, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = server.Shutdown(shutdownContext)
	return nil
}

func platformDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		base = os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", errors.New("无法找到 Windows 本地应用目录")
		}
	}
	return filepath.Join(base, "AIPythonPlatform"), nil
}

func ensureLlamaServer(dataDir string) (string, error) {
	if configured := os.Getenv("AI_LLAMA_SERVER"); configured != "" {
		if info, err := os.Stat(configured); err == nil && !info.IsDir() {
			return configured, nil
		}
	}
	if runtime.GOOS != "windows" {
		return "", nil
	}
	runtimeDir := filepath.Join(dataDir, "runtime", "llama")
	if err := runtimepack.EnsureWindowsLlama(runtimeDir, runtimepack.EmbeddedWindowsLlama()); err != nil {
		return "", err
	}
	serverExe := filepath.Join(runtimeDir, "llama-server.exe")
	if _, err := os.Stat(serverExe); err != nil {
		return "", fmt.Errorf("内置 GGUF 推理运行时缺少 llama-server.exe")
	}
	return serverExe, nil
}

func ensurePython(dataDir string) (string, error) {
	if configured := os.Getenv("AI_PYTHON_RUNTIME"); configured != "" {
		if info, err := os.Stat(configured); err == nil && !info.IsDir() {
			return configured, nil
		}
	}
	if runtime.GOOS == "windows" {
		runtimeDir := filepath.Join(dataDir, "runtime", "python")
		if err := runtimepack.EnsureWindows(runtimeDir, runtimepack.EmbeddedWindowsPython()); err != nil {
			return "", err
		}
		pythonExe := filepath.Join(runtimeDir, "python.exe")
		if _, err := os.Stat(pythonExe); err != nil {
			return "", fmt.Errorf("内置 Python 运行时缺少 python.exe")
		}
		return pythonExe, nil
	}
	for _, candidate := range []string{"python3", "python"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
	}
	return "", errors.New("找不到可用的 Python 运行时")
}

func openStudentWindow(url, dataDir string) <-chan struct{} {
	closed := make(chan struct{})
	if os.Getenv("AI_PYTHON_NO_BROWSER") != "" {
		log.Printf("AI Python Studio is ready at %s", url)
		return closed
	}
	go func() {
		defer close(closed)
		if runtime.GOOS == "windows" {
			if edge := findEdge(); edge != "" {
				profile := filepath.Join(dataDir, "edge-profile")
				cmd := exec.Command(edge,
					"--app="+url,
					"--user-data-dir="+profile,
					"--no-first-run",
					"--disable-features=msEdgeFirstRunExperience",
				)
				if err := cmd.Run(); err == nil {
					return
				}
			}
			_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
			select {}
		}
		if runtime.GOOS == "darwin" {
			_ = exec.Command("open", url).Start()
		} else {
			_ = exec.Command("xdg-open", url).Start()
		}
		select {}
	}()
	return closed
}

func findEdge() string {
	candidates := []string{
		filepath.Join(os.Getenv("PROGRAMFILES(X86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("PROGRAMFILES"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}
