package runtimepack

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func EnsureWindows(target string, archive []byte) error {
	return extractOnce(target, "python.exe", archive)
}

func EnsureWindowsLlama(target string, archive []byte) error {
	return extractOnce(target, "llama-server.exe", archive)
}

func extractOnce(target, marker string, archive []byte) error {
	executable := filepath.Join(target, marker)
	if info, err := os.Stat(executable); err == nil && !info.IsDir() {
		return nil
	}
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		return fmt.Errorf("读取内置 Python 运行时失败: %w", err)
	}
	root, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	for _, file := range reader.File {
		destination := filepath.Join(root, filepath.FromSlash(file.Name))
		relative, err := filepath.Rel(root, destination)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return fmt.Errorf("内置 Python 运行时包含不安全路径")
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(destination, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return err
		}
		source, err := file.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
		if err != nil {
			_ = source.Close()
			return err
		}
		_, copyErr := io.Copy(output, source)
		closeErr := output.Close()
		sourceCloseErr := source.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if sourceCloseErr != nil {
			return sourceCloseErr
		}
	}
	return nil
}
