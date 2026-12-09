// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/siyuan-note/siyuan/kernel/conf"
	"github.com/siyuan-note/siyuan/kernel/util"
)

func writeTestPlugin(t *testing.T, dir, version, js string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"` + filepath.Base(dir) + `","version":"` + version + `","minAppVersion":"0.0.1","frontends":["all"],"backends":["all"]}`
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), []byte(manifest), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.js"), []byte(js), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestBundledPluginInstallAndUntrustedLoad(t *testing.T) {
	originalConf, originalDataDir, originalWorkingDir, originalContainer := Conf, util.DataDir, util.WorkingDir, util.Container
	util.Container = util.ContainerStd
	Conf = NewAppConf()
	Conf.Sync.Store(conf.NewSync())
	Conf.Bazaar.Store(&conf.Bazaar{Trust: false})
	util.DataDir = t.TempDir()
	util.WorkingDir = t.TempDir()
	t.Cleanup(func() {
		Conf, util.DataDir, util.WorkingDir, util.Container = originalConf, originalDataDir, originalWorkingDir, originalContainer
	})

	writeTestPlugin(t, filepath.Join(util.WorkingDir, "bundled-plugins", "connector"), "1.0.0", "module.exports = 1")
	writeTestPlugin(t, filepath.Join(util.DataDir, "plugins", "other"), "1.0.0", "module.exports = 2")
	if err := os.MkdirAll(filepath.Join(util.DataDir, "storage", "petal"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := savePetals0([]*Petal{{Name: "other", Enabled: true}}); err != nil {
		t.Fatal(err)
	}

	installBundledPlugins()
	if v := pluginManifestVersion(filepath.Join(util.DataDir, "plugins", "connector")); v != "1.0.0" {
		t.Fatalf("bundled plugin not installed, version %q", v)
	}
	petal := getPetalByName("connector", getPetals0())
	if petal == nil || !petal.Enabled {
		t.Fatal("bundled plugin should be added enabled")
	}
	if getPetalByName("other", getPetals0()) == nil {
		t.Fatal("existing petals must be kept")
	}

	// 未信任时只加载附带插件
	loaded := loadPetals("desktop", false, false, nil)
	if len(loaded) != 1 || loaded[0].Name != "connector" {
		t.Fatalf("untrusted load should only return the bundled plugin, got %d", len(loaded))
	}
	Conf.Bazaar.Store(&conf.Bazaar{Trust: true})
	if loaded = loadPetals("desktop", false, false, nil); len(loaded) != 2 {
		t.Fatalf("trusted load should return both plugins, got %d", len(loaded))
	}
	Conf.Bazaar.Store(&conf.Bazaar{Trust: true, PetalDisabled: true})
	if loaded = loadPetals("desktop", false, false, nil); len(loaded) != 0 {
		t.Fatal("disabled plugins must not load bundled plugins either")
	}

	// 用户停用后保持停用；附带版本更新时覆盖，旧版本或同版本不覆盖
	if _, err := SetPetalEnabled("connector", false); err != nil {
		t.Fatal(err)
	}
	writeTestPlugin(t, filepath.Join(util.WorkingDir, "bundled-plugins", "connector"), "1.1.0", "module.exports = 3")
	installBundledPlugins()
	if v := pluginManifestVersion(filepath.Join(util.DataDir, "plugins", "connector")); v != "1.1.0" {
		t.Fatalf("newer bundled plugin not installed, version %q", v)
	}
	if petal = getPetalByName("connector", getPetals0()); petal == nil || petal.Enabled {
		t.Fatal("user disabling must be kept")
	}
	writeTestPlugin(t, filepath.Join(util.DataDir, "plugins", "connector"), "2.0.0", "module.exports = 4")
	installBundledPlugins()
	if v := pluginManifestVersion(filepath.Join(util.DataDir, "plugins", "connector")); v != "2.0.0" {
		t.Fatalf("newer workspace plugin overwritten, version %q", v)
	}
}
