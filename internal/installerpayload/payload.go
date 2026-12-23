package installerpayload

import (
	"archive/zip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	footerSize  = 16
	footerMagic = "AIPYSET1"
)

type File struct {
	Source string
	Target string
}

type Progress func(done, total int64)

func Append(stubPath, outputPath string, files []File) error {
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o700); err != nil {
		return err
	}
	output, err := os.Create(outputPath)
	if err != nil {
		return err
	}
	defer output.Close()

	stub, err := os.Open(stubPath)
	if err != nil {
		return err
	}
	stubSize, err := io.Copy(output, stub)
	closeErr := stub.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}

	archive := zip.NewWriter(output)
	for _, file := range files {
		header := &zip.FileHeader{Name: filepath.ToSlash(file.Target), Method: zip.Store}
		entry, err := archive.CreateHeader(header)
		if err != nil {
			return err
		}
		source, err := os.Open(file.Source)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(entry, source)
		closeSourceErr := source.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeSourceErr != nil {
			return closeSourceErr
		}
	}
	if err := archive.Close(); err != nil {
		return err
	}
	info, err := output.Stat()
	if err != nil {
		return err
	}
	payloadLength := info.Size() - stubSize
	footer := make([]byte, footerSize)
	copy(footer[:8], footerMagic)
	binary.LittleEndian.PutUint64(footer[8:], uint64(payloadLength))
	if _, err := output.Write(footer); err != nil {
		return err
	}
	return output.Sync()
}

func Extract(executable, target string, progress Progress) error {
	file, err := os.Open(executable)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() <= footerSize {
		return errors.New("安装包不完整")
	}
	footer := make([]byte, footerSize)
	if _, err := file.ReadAt(footer, info.Size()-footerSize); err != nil {
		return err
	}
	if string(footer[:8]) != footerMagic {
		return errors.New("找不到安装包中的模型数据")
	}
	payloadLength := int64(binary.LittleEndian.Uint64(footer[8:]))
	payloadOffset := info.Size() - footerSize - payloadLength
	if payloadOffset < 0 {
		return errors.New("安装包数据长度无效")
	}
	section := io.NewSectionReader(file, payloadOffset, payloadLength)
	archive, err := zip.NewReader(section, payloadLength)
	if err != nil {
		return fmt.Errorf("无法读取安装包数据：%w", err)
	}
	var total int64
	for _, entry := range archive.File {
		total += int64(entry.UncompressedSize64)
	}
	root, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return err
	}
	var done int64
	for _, entry := range archive.File {
		destination := filepath.Join(root, filepath.FromSlash(entry.Name))
		relative, err := filepath.Rel(root, destination)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			return errors.New("安装包包含不安全路径")
		}
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(destination, 0o700); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(destination, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
		if err != nil {
			_ = source.Close()
			return err
		}
		buffer := make([]byte, 1024*1024)
		for {
			read, readErr := source.Read(buffer)
			if read > 0 {
				if _, writeErr := output.Write(buffer[:read]); writeErr != nil {
					_ = output.Close()
					_ = source.Close()
					return writeErr
				}
				done += int64(read)
				if progress != nil {
					progress(done, total)
				}
			}
			if readErr == io.EOF {
				break
			}
			if readErr != nil {
				_ = output.Close()
				_ = source.Close()
				return readErr
			}
		}
		if err := output.Close(); err != nil {
			_ = source.Close()
			return err
		}
		if err := source.Close(); err != nil {
			return err
		}
	}
	return nil
}
