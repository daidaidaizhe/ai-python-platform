package model

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

type DiscoveredModel struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

func DiscoverGGUF(root string) ([]DiscoveredModel, error) {
	var found []DiscoveredModel
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if path == root {
				return walkErr
			}
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".gguf") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		found = append(found, DiscoveredModel{
			Name: strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())),
			Path: path,
			Size: info.Size(),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(found, func(i, j int) bool {
		return strings.ToLower(found[i].Path) < strings.ToLower(found[j].Path)
	})
	return found, nil
}
