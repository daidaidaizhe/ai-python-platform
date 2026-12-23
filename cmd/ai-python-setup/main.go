package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"ai-python-platform/internal/config"
	"ai-python-platform/internal/installerpayload"
)

const (
	bundledModelFile = "qwen2.5-coder-1.5b-instruct-q4_k_m.gguf"
	bundledModelID   = "qwen2-5-coder-1-5b-classroom"
	bundledModelSize = int64(1117320768)
)

func main() {
	if err := install(); err != nil {
		fmt.Println("\n安装失败：", err)
		fmt.Println("请关闭正在运行的 AI Python 平台后重新运行本安装程序。")
		fmt.Print("按回车键退出...")
		_, _ = fmt.Scanln()
		os.Exit(1)
	}
}

func install() error {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		userConfig, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		base = userConfig
	}
	dataDir := filepath.Join(base, "AIPythonPlatform")
	fmt.Println("AI Python 创作台安装程序")
	fmt.Println("正在安装平台和内置 Qwen2.5 Coder 1.5B 模型，请勿关闭窗口...")

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	lastPercent := -1
	if err := installerpayload.Extract(executable, dataDir, func(done, total int64) {
		if total <= 0 {
			return
		}
		percent := int(done * 100 / total)
		if percent != lastPercent {
			lastPercent = percent
			fmt.Printf("\r安装进度：%3d%%", percent)
		}
	}); err != nil {
		return err
	}
	fmt.Println("\r安装进度：100%")

	modelPath := filepath.Join(dataDir, "models", bundledModelFile)
	info, err := os.Stat(modelPath)
	if err != nil {
		return fmt.Errorf("安装后的模型文件不存在: %w", err)
	}
	if info.Size() != bundledModelSize {
		return fmt.Errorf("安装后的模型文件大小不正确：%d", info.Size())
	}
	store := &config.Store{Path: filepath.Join(dataDir, "config.json")}
	settings := config.Settings{
		Provider:        "llama_cpp",
		AutoLoadModelID: bundledModelID,
		DefaultModelID:  bundledModelID,
		ContextSize:     4096,
		Threads:         4,
		Models: []config.RegisteredModel{{
			ID:   bundledModelID,
			Name: "Qwen2.5 Coder 1.5B",
			Path: modelPath,
			Size: info.Size(),
		}},
	}
	if err := store.Save(settings); err != nil {
		return err
	}
	appPath := filepath.Join(dataDir, "bin", "AIPythonStudio.exe")
	if runtime.GOOS == "windows" {
		if err := createDesktopShortcut(appPath, filepath.Dir(appPath)); err != nil {
			fmt.Println("提示：桌面快捷方式未能创建，可以直接运行：", appPath)
		}
	}
	fmt.Println("安装完成，正在启动 AI Python 创作台...")
	return exec.Command(appPath).Start()
}
