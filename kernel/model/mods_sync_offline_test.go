// SiYuan - https://github.com/siyuan-note/siyuan
// Copyright (c) 2020-present, b3log.org
// SPDX-License-Identifier: AGPL-3.0-or-later

package model

import (
	"context"
	"errors"
	"testing"

	"github.com/siyuan-note/siyuan/kernel/conf"
)

func stubSyncStorageDial(t *testing.T, reachable bool) *[]string {
	t.Helper()
	previousDial, previousOffline := dialSyncStorage, syncStorageOffline.Load()
	t.Cleanup(func() {
		dialSyncStorage = previousDial
		syncStorageOffline.Store(previousOffline)
	})
	var dialed []string
	dialSyncStorage = func(address string) error {
		dialed = append(dialed, address)
		if reachable {
			return nil
		}
		return errors.New("dial tcp " + address + ": connectex: A connection attempt failed")
	}
	return &dialed
}

func webDAVSync(endpoint string) *conf.Sync {
	return &conf.Sync{Enabled: true, Mode: 1, Provider: conf.ProviderWebDAV, CloudName: "main", WebDAV: &conf.WebDAV{Endpoint: endpoint}}
}

func TestSyncStorageAddress(t *testing.T) {
	for _, tc := range []struct {
		sync *conf.Sync
		want string
	}{
		{webDAVSync("http://192.168.10.107:47831/"), "192.168.10.107:47831"},
		{webDAVSync(" https://dav.example.com/remote.php "), "dav.example.com:443"},
		{webDAVSync("http://dav.example.com"), "dav.example.com:80"},
		{webDAVSync("http://[fe80::1]:8080/"), "[fe80::1]:8080"},
		{webDAVSync(""), ""},
		{webDAVSync("not a url"), ""},
		{&conf.Sync{Provider: conf.ProviderWebDAV}, ""},
		{&conf.Sync{Provider: conf.ProviderS3, S3: &conf.S3{Endpoint: "http://192.168.10.107:9000"}}, ""},
		{&conf.Sync{Provider: conf.ProviderLocal, Local: &conf.Local{Endpoint: `D:\sync`}}, ""},
		{nil, ""},
	} {
		if got := syncStorageAddress(tc.sync); got != tc.want {
			t.Errorf("syncStorageAddress(%+v) = %q, want %q", tc.sync, got, tc.want)
		}
	}
}

func TestSyncStorageUnreachable(t *testing.T) {
	dialed := stubSyncStorageDial(t, false)
	if !syncStorageUnreachable(webDAVSync("http://192.168.10.107:47831/")) {
		t.Fatal("an endpoint that refuses connections must count as unreachable")
	}
	if len(*dialed) != 1 || (*dialed)[0] != "192.168.10.107:47831" {
		t.Fatalf("unexpected dial attempts: %v", *dialed)
	}
	if syncStorageUnreachable(&conf.Sync{Provider: conf.ProviderS3}) {
		t.Fatal("providers without a WebDAV endpoint are never treated as offline")
	}
	if len(*dialed) != 1 {
		t.Fatalf("non-WebDAV providers must not be dialed: %v", *dialed)
	}

	stubSyncStorageDial(t, true)
	if syncStorageUnreachable(webDAVSync("http://192.168.10.107:47831/")) {
		t.Fatal("a reachable endpoint must not count as unreachable")
	}
}

func TestSyncAdmissionSkipsOfflineStorageExceptManualSync(t *testing.T) {
	previousConf := Conf
	t.Cleanup(func() { Conf = previousConf })
	Conf = NewAppConf()
	Conf.Lang = "en"
	Conf.Sync = NewConfSection(webDAVSync("http://192.168.10.107:47831/"))

	stubSyncStorageDial(t, false)
	for _, tc := range []struct {
		name             string
		boot, exit, hand bool
		want             bool
	}{
		{"automatic", false, false, false, false},
		{"boot", true, false, false, false},
		{"exit", false, true, false, false},
		{"manual", false, false, true, true},
	} {
		if ok, _ := syncAdmission(tc.boot, tc.exit, tc.hand); ok != tc.want {
			t.Errorf("%s sync admitted=%v with offline storage, want %v", tc.name, ok, tc.want)
		}
	}

	stubSyncStorageDial(t, true)
	if ok, _ := syncAdmission(false, false, false); !ok {
		t.Fatal("automatic sync must run when the storage is reachable")
	}
}

func TestExitSyncFailedOffline(t *testing.T) {
	syncConf := webDAVSync("http://192.168.10.107:47831/")
	failure := errors.New("download cloud latest failed")

	stubSyncStorageDial(t, false)
	if !exitSyncFailedOffline(context.Background(), failure, syncConf) {
		t.Fatal("a failed exit sync with offline storage must let the kernel exit")
	}
	if exitSyncFailedOffline(context.Background(), nil, syncConf) {
		t.Fatal("a successful exit sync is not an offline failure")
	}
	if exitSyncFailedOffline(context.Background(), context.Canceled, syncConf) {
		t.Fatal("a canceled exit sync keeps the exit confirmation")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if exitSyncFailedOffline(canceled, failure, syncConf) {
		t.Fatal("an exit canceled by the user keeps the exit confirmation")
	}

	stubSyncStorageDial(t, true)
	if exitSyncFailedOffline(context.Background(), failure, syncConf) {
		t.Fatal("a failure while the storage is reachable keeps the exit confirmation")
	}
}
