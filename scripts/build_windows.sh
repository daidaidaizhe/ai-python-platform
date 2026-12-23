#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PYTHON_VERSION="${PYTHON_VERSION:-3.12.10}"
PYTHON_ZIP="${ROOT_DIR}/internal/runtimepack/python-embed.zip"
PYTHON_URL="https://www.python.org/ftp/python/${PYTHON_VERSION}/python-${PYTHON_VERSION}-embed-amd64.zip"
PYTHON_SHA256="4acbed6dd1c744b0376e3b1cf57ce906f9dc9e95e68824584c8099a63025a3c3"
LLAMA_VERSION="${LLAMA_VERSION:-b13656}"
LLAMA_ZIP="${ROOT_DIR}/internal/runtimepack/llama-win-cpu-x64.zip"
LLAMA_URL="https://github.com/ggml-org/llama.cpp/releases/download/${LLAMA_VERSION}/llama-${LLAMA_VERSION}-bin-win-cpu-x64.zip"
LLAMA_SHA256="d31d5d1a9ee27524ddc0d0258175d0e36791558b55edda0cdc251f65d0354426"
OUTPUT_DIR="${ROOT_DIR}/dist/windows"
BUILD_DIR="${ROOT_DIR}/build/windows"
MODEL_FILE="${ROOT_DIR}/packaging/bundled/qwen2.5-coder-1.5b-instruct-q4_k_m.gguf"
MODEL_SHA256="cc324af070c2ecbfd324a30884d2f951a7ff756aba85cb811a6ec436933bb046"

mkdir -p "$(dirname "$PYTHON_ZIP")"
if [[ ! -f "$PYTHON_ZIP" ]]; then
  curl -fL "$PYTHON_URL" -o "$PYTHON_ZIP"
fi

if [[ ! -f "$LLAMA_ZIP" ]]; then
  curl -fL "https://gh-proxy.com/${LLAMA_URL}" -o "$LLAMA_ZIP"
fi

if command -v shasum >/dev/null 2>&1; then
  ACTUAL_SHA256="$(shasum -a 256 "$PYTHON_ZIP" | awk '{print $1}')"
  ACTUAL_LLAMA_SHA256="$(shasum -a 256 "$LLAMA_ZIP" | awk '{print $1}')"
else
  ACTUAL_SHA256="$(sha256sum "$PYTHON_ZIP" | awk '{print $1}')"
  ACTUAL_LLAMA_SHA256="$(sha256sum "$LLAMA_ZIP" | awk '{print $1}')"
fi
if [[ "$ACTUAL_SHA256" != "$PYTHON_SHA256" ]]; then
  echo "Python 运行时校验失败：$ACTUAL_SHA256" >&2
  exit 1
fi
if [[ "$ACTUAL_LLAMA_SHA256" != "$LLAMA_SHA256" ]]; then
  echo "llama.cpp 运行时校验失败：$ACTUAL_LLAMA_SHA256" >&2
  exit 1
fi
if [[ ! -f "$MODEL_FILE" ]]; then
  echo "缺少内置模型：$MODEL_FILE" >&2
  exit 1
fi
if command -v shasum >/dev/null 2>&1; then
  ACTUAL_MODEL_SHA256="$(shasum -a 256 "$MODEL_FILE" | awk '{print $1}')"
else
  ACTUAL_MODEL_SHA256="$(sha256sum "$MODEL_FILE" | awk '{print $1}')"
fi
if [[ "$ACTUAL_MODEL_SHA256" != "$MODEL_SHA256" ]]; then
  echo "内置模型校验失败：$ACTUAL_MODEL_SHA256" >&2
  exit 1
fi

cd "$ROOT_DIR"
go test ./...
rm -rf "$OUTPUT_DIR"
rm -rf "$BUILD_DIR"
mkdir -p "$OUTPUT_DIR" "$BUILD_DIR"
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w -H=windowsgui" \
  -o "$BUILD_DIR/AIPythonStudio.exe" ./cmd/ai-python-studio
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
  go build -trimpath -ldflags="-s -w" \
  -o "$BUILD_DIR/AI-Python-Platform-Setup-stub.exe" ./cmd/ai-python-setup
go run ./cmd/makeinstaller \
  -stub "$BUILD_DIR/AI-Python-Platform-Setup-stub.exe" \
  -app "$BUILD_DIR/AIPythonStudio.exe" \
  -model "$MODEL_FILE" \
  -output "$OUTPUT_DIR/AI-Python-Platform-Setup.exe"
cp "$ROOT_DIR/packaging/windows/教师使用说明.txt" "$OUTPUT_DIR/"
cp "$ROOT_DIR/packaging/windows/THIRD_PARTY_NOTICES.txt" "$OUTPUT_DIR/"
cp "$ROOT_DIR/README.md" "$OUTPUT_DIR/开发与验收说明.md"

(
  cd "$OUTPUT_DIR"
  if command -v shasum >/dev/null 2>&1; then
    shasum -a 256 AI-Python-Platform-Setup.exe > SHA256SUMS.txt
  else
    sha256sum AI-Python-Platform-Setup.exe > SHA256SUMS.txt
  fi
)

echo "Windows 构建完成：$OUTPUT_DIR"
ls -lh "$OUTPUT_DIR"
