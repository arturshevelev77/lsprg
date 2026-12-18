package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestCompilePattern(t *testing.T) {
	cases := []struct {
		glob, name string
		want       bool
	}{
		{"fire", "Firefox", true},
		{"fire", "chromium", false},
		{"lib*gl", "libgl", true},
		{"lib*gl", "lib-mesa-gl", true},
		{"lib*gl", "libx", false},
		{"g++", "g++", true}, // спецсимволы — обычный текст, не ошибка
		{"g++", "gcc", false},
	}
	for _, c := range cases {
		re, err := compilePattern(c.glob)
		if err != nil {
			t.Fatalf("compilePattern(%q): %v", c.glob, err)
		}
		if got := re.MatchString(c.name); got != c.want {
			t.Errorf("pattern %q vs %q: got %v, want %v", c.glob, c.name, got, c.want)
		}
	}
	if _, err := compilePattern("  "); err == nil {
		t.Error("пустой шаблон должен давать ошибку")
	}
}

func TestParseDesc(t *testing.T) {
	desc := "%NAME%\nfirefox\n\n%VERSION%\n162.0-1.1\n\n%DESC%\nFast, Private & Safe\n\n%INSTALLED_DB%\ncachyos-extra-v3\n\n%REASON%\n0\n"
	kv := parseDesc(strings.NewReader(desc))
	want := map[string]string{
		"NAME": "firefox", "VERSION": "162.0-1.1", "DESC": "Fast, Private & Safe",
		"INSTALLED_DB": "cachyos-extra-v3", "REASON": "0",
	}
	for k, v := range want {
		if kv[k] != v {
			t.Errorf("%s = %q, want %q", k, kv[k], v)
		}
	}
}

// makeTar собирает tar с записями «<имя>/desc» — так устроены базы pacman.
func makeTar(t *testing.T, pkgs map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, body := range pkgs {
		hdr := &tar.Header{Name: name + "/desc", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func descOf(name string) string {
	return "%NAME%\n" + name + "\n\n%VERSION%\n1.0-1\n"
}

func writeLocal(t *testing.T, dir, name, extra string) {
	t.Helper()
	p := filepath.Join(dir, name+"-1.0-1")
	if err := os.MkdirAll(p, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p, "desc"), []byte(descOf(name)+extra), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSearchRepoDetection(t *testing.T) {
	localDir := t.TempDir()
	syncDir := t.TempDir()

	// alpha: репозиторий записан прямо в локальной базе.
	writeLocal(t, localDir, "alpha", "\n%INSTALLED_DB%\ncachyos-extra-v3\n")
	// beta: записи нет, берём из gzip-базы core.
	writeLocal(t, localDir, "beta", "")
	// gamma: записи нет, в sync-базах не найден → local (AUR или вручную).
	writeLocal(t, localDir, "gamma", "")
	// delta: записи нет, в zstd-базе extra.
	writeLocal(t, localDir, "delta", "")

	var gz bytes.Buffer
	w := gzip.NewWriter(&gz)
	w.Write(makeTar(t, map[string]string{"beta-1.0-1": descOf("beta")}))
	w.Close()
	if err := os.WriteFile(filepath.Join(syncDir, "core.db"), gz.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	var zs bytes.Buffer
	zw, err := zstd.NewWriter(&zs)
	if err != nil {
		t.Fatal(err)
	}
	zw.Write(makeTar(t, map[string]string{"delta-1.0-1": descOf("delta")}))
	zw.Close()
	if err := os.WriteFile(filepath.Join(syncDir, "extra.db"), zs.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}

	all, err := search(localDir, syncDir, mustCompile(t, "a"))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range all {
		got[p.Name] = p.Repo
	}
	want := map[string]string{
		"alpha": "cachyos-extra-v3",
		"beta":  "core",
		"gamma": localRepo,
		"delta": "extra",
	}
	for name, repo := range want {
		if got[name] != repo {
			t.Errorf("%s: repo = %q, want %q", name, got[name], repo)
		}
	}
}

func mustCompile(t *testing.T, glob string) *regexp.Regexp {
	t.Helper()
	re, err := compilePattern(glob)
	if err != nil {
		t.Fatal(err)
	}
	return re
}
