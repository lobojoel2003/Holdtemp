// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestHelpers(t *testing.T) {
	if got := redactDSN("postgres://holdtemp:secret@db:5432/holdtemp"); got != "postgres://…@db:5432/holdtemp" {
		t.Fatal(got)
	}
	if got := redactDSN("holdtemp.db"); got != "holdtemp.db" {
		t.Fatal(got)
	}
	for in, want := range map[string]string{":8080": "http://localhost:8080", "0.0.0.0:80": "http://localhost:80", "10.0.0.5:8080": "http://10.0.0.5:8080"} {
		if got := appURL(in); got != want {
			t.Errorf("appURL(%q) = %q", in, got)
		}
	}
	if got := splitList(" a, ,b,"); len(got) != 2 || got[1] != "b" {
		t.Fatal(got)
	}
}

func TestFindConfig(t *testing.T) {
	dir := t.TempDir()
	wd, _ := os.Getwd()
	defer os.Chdir(wd)
	os.Chdir(dir)
	t.Setenv("HOLDTEMP_CONFIG", "")
	if got := findConfig("x.yaml"); got != "x.yaml" {
		t.Fatal(got)
	}
	os.WriteFile(filepath.Join(dir, "holdtemp.yaml"), []byte("{}"), 0o600)
	if got := findConfig(""); got != "holdtemp.yaml" {
		t.Fatal(got)
	}
	t.Setenv("HOLDTEMP_CONFIG", "/etc/x.yaml")
	if got := findConfig(""); got != "/etc/x.yaml" {
		t.Fatal(got)
	}
}

func TestHealthcheck(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer ok.Close()
	if err := cmdHealthcheck([]string{"-url", ok.URL}); err != nil {
		t.Fatal(err)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer bad.Close()
	if err := cmdHealthcheck([]string{"-url", bad.URL}); err == nil {
		t.Fatal("unhealthy hub passed")
	}
}
