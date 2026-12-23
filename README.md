# AI Python 创作台

> **说一句想做什么，本地 AI 写 Python，平台实际运行并检查结果。**  
> 面向大学一年级课堂的 Windows 离线 AI Python 创作环境。

## 下载

[**下载 Windows x64 安装版（内置 Qwen2.5 Coder 1.5B）**](https://github.com/daidaidaizhe/ai-python-platform/releases/latest)

安装后不需要配置 Python、模型路径或 API。学生打开软件，等待本地模型加载完成后即可输入自然语言任务。

面向大学一年级 Python 入门课堂的 Windows 校内教学工具。安装包内置 Qwen2.5 Coder 1.5B 模型、llama.cpp CPU 推理运行时和 Python 3.12 运行时。安装后打开软件，平台会自动加载内置模型，学生可以直接用自然语言制作 Python 作品。

## 安装包内容

- AI Python 创作台本机软件。
- Windows Python 3.12 嵌入式运行时。
- llama.cpp Windows x64 CPU 推理运行时。
- `qwen2.5-coder-1.5b-instruct-q4_k_m.gguf`。
- 平台专用的 `aipython_schema.json`。
- 学生界面、代码编辑、独立进程运行和真实报错修复。

安装程序只生成一个 `AI-Python-Platform-Setup.exe`。学生端不再提供“课堂演示模型”和固定的三个演示任务。

## 安装后的使用流程

1. 教师双击 `AI-Python-Platform-Setup.exe`。
2. 安装程序释放平台、Python、推理运行时和模型，并写入默认模型配置。
3. 安装程序创建桌面快捷方式并启动平台。
4. 学生打开平台后自动加载内置 Qwen2.5 Coder 1.5B。
5. 模型就绪后进入创作台，输入任意自然语言任务。
6. 模型生成或修改 `main.py`，平台在独立 Python 进程中实际运行。
7. 失败时读取真实 traceback，最多自动修复一次。

## 数据边界

- 模型权重由安装程序释放到 `%LOCALAPPDATA%\AIPythonPlatform\models`。
- 教师配置位于 `%LOCALAPPDATA%\AIPythonPlatform\config.json`。
- 模型推理日志位于 `%LOCALAPPDATA%\AIPythonPlatform\logs\llama-server.log`。
- 学生代码、对话和运行结果只存在于当前课堂会话。
- 学生结束课堂或关闭软件后，课堂代码、对话和结果被清除。
- 内置模型和教师配置长期保留。

## 当前边界

- 内置模型固定为 Qwen2.5 Coder 1.5B Instruct Q4_K_M，适合小体量 Python 生成；更复杂任务可能受到模型能力限制。
- 内置 Python 只包含标准库，没有 pandas、绘图库等第三方包。
- Python 在独立进程中运行并限制课堂目录，但尚未配置 Windows 系统级强沙箱。
- Windows 安装包在当前 macOS 环境交叉编译；还需在目标机房电脑上完成第一次真实启动与模型推理验收。

## 开发与构建

```bash
go test ./...
./scripts/build_windows.sh
```

从源码构建安装包前，需要把官方 GGUF 模型放到：

```text
packaging/bundled/qwen2.5-coder-1.5b-instruct-q4_k_m.gguf
```

构建脚本会：

1. 运行全部测试。
2. 检查 Python、llama.cpp 和内嵌模型的 SHA-256。
3. 构建 AI Python 创作台。
4. 构建自解压安装程序。
5. 把平台本体和 1.12 GB 模型封装为单个 Setup.exe。
6. 输出安装包校验值。

## 代码结构

```text
cmd/ai-python-studio      学生平台入口
cmd/ai-python-setup       Windows 自解压安装程序
cmd/makeinstaller         把平台和模型封装进 Setup.exe 的构建工具
internal/installerpayload 自解压格式、封装与安全释放
internal/config          安装后的默认模型配置
internal/model           llama.cpp 进程、JSON Schema 和模型调用
internal/session         课堂临时工作区与清理
internal/runner          独立 Python 进程和真实输出
internal/tutor           生成、写文件、运行和修复流程
internal/runtimepack     内置 Python 与推理运行时释放
internal/webapp          本机 API、学生界面和课堂状态
packaging/bundled        内置模型
```
