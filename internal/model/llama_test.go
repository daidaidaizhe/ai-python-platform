package model

import (
	"reflect"
	"testing"
)

func TestLlamaServerArgumentsLoadSelectedGGUFOnCPU(t *testing.T) {
	args := llamaServerArgs(`D:\AI Models\qwen-small.gguf`, `D:\Logs\aipython_schema.json`, 43127, 2048, 4)
	want := []string{
		"--model", `D:\AI Models\qwen-small.gguf`,
		"--host", "127.0.0.1",
		"--port", "43127",
		"--ctx-size", "2048",
		"--threads", "4",
		"--ngl", "99",
		"--alias", "classroom-model",
		"--json-schema-file", `D:\Logs\aipython_schema.json`,
		"--temp", "0.2",
		"--repeat-penalty", "1.05",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %#v\nwant   %#v", args, want)
	}
}
