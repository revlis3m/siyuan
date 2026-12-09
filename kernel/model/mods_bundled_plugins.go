// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/88250/gulu"
	"github.com/siyuan-note/filelock"
	"github.com/siyuan-note/logging"
	"github.com/siyuan-note/siyuan/kernel/util"
	"golang.org/x/mod/semver"
)

// mods：安装包附带的插件位于 <WorkingDir>/bundled-plugins/<名称>/（如连接会议电脑的 meeting-connect）。
// 进程内第一次读取插件列表时，工作空间缺少该插件或其版本更旧就复制过去；插件列表中还没有它时加入并启用，
// 之后用户停用会保留。未确认集市信任时仍加载这些插件，插件整体停用时不加载。

var bundledPluginsOnce sync.Once

func bundledPluginsDir() string {
	return filepath.Join(util.WorkingDir, "bundled-plugins")
}

func bundledPluginNames() (ret []string) {
	entries, err := os.ReadDir(bundledPluginsDir())
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() && pluginManifestVersion(filepath.Join(bundledPluginsDir(), entry.Name())) != "" {
			ret = append(ret, entry.Name())
		}
	}
	return
}

func isBundledPlugin(name string) bool {
	return slices.Contains(bundledPluginNames(), name)
}

func pluginManifestVersion(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return ""
	}
	var manifest struct {
		Version string `json:"version"`
	}
	if err = json.Unmarshal(data, &manifest); err != nil {
		return ""
	}
	return manifest.Version
}

// copyPluginDir 复制插件目录，plugin.json 最后写入，中断时工作空间中不会留下看似完整的插件。
func copyPluginDir(src, dst string) error {
	if err := os.RemoveAll(dst); err != nil {
		return err
	}
	var manifest []byte
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if rel == "plugin.json" {
			manifest = data
			return nil
		}
		return os.WriteFile(target, data, 0644)
	})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dst, "plugin.json"), manifest, 0644)
}

// installBundledPlugins 由 getPetals0 在持有 petalsStoreLock 时调用。
func installBundledPlugins() {
	names := bundledPluginNames()
	if 1 > len(names) {
		return
	}

	for _, name := range names {
		src := filepath.Join(bundledPluginsDir(), name)
		dst := filepath.Join(util.DataDir, "plugins", name)
		srcVer, dstVer := pluginManifestVersion(src), pluginManifestVersion(dst)
		if "" != dstVer && 0 >= semver.Compare("v"+srcVer, "v"+dstVer) {
			continue
		}
		if err := copyPluginDir(src, dst); err != nil {
			logging.LogErrorf("install bundled plugin [%s] failed: %s", name, err)
			continue
		}
		logging.LogInfof("installed bundled plugin [%s] %s", name, srcVer)
	}

	// 插件列表无法解析时不改写，以免覆盖用户的插件设置
	confPath := filepath.Join(util.DataDir, "storage", "petal", "petals.json")
	var petals []*Petal
	if filelock.IsExist(confPath) {
		data, err := filelock.ReadFile(confPath)
		if err != nil {
			logging.LogErrorf("read petal file [%s] failed: %s", confPath, err)
			return
		}
		if err = gulu.JSON.UnmarshalJSON(data, &petals); err != nil {
			logging.LogErrorf("unmarshal petals failed: %s", err)
			return
		}
	}
	added := false
	for _, name := range names {
		if slices.ContainsFunc(petals, func(petal *Petal) bool { return petal.Name == name }) {
			continue
		}
		petals = append(petals, &Petal{Name: name, Version: pluginManifestVersion(filepath.Join(bundledPluginsDir(), name)), Enabled: true})
		added = true
	}
	if added {
		if err := os.MkdirAll(filepath.Dir(confPath), 0755); err != nil {
			logging.LogErrorf("create petal dir failed: %s", err)
			return
		}
		_ = savePetals0(petals)
	}
}
