package main

import (
	"flag"
	"fmt"
	"os"

	"ai-python-platform/internal/installerpayload"
)

func main() {
	stub := flag.String("stub", "", "Windows installer stub executable")
	app := flag.String("app", "", "AI Python Studio executable")
	model := flag.String("model", "", "Bundled GGUF model")
	output := flag.String("output", "", "Final setup executable")
	flag.Parse()
	if *stub == "" || *app == "" || *model == "" || *output == "" {
		flag.Usage()
		os.Exit(2)
	}
	err := installerpayload.Append(*stub, *output, []installerpayload.File{
		{Source: *app, Target: "bin/AIPythonStudio.exe"},
		{Source: *model, Target: "models/qwen2.5-coder-1.5b-instruct-q4_k_m.gguf"},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "创建安装程序失败：", err)
		os.Exit(1)
	}
}
