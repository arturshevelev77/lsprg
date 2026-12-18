package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"
)

const (
	defaultLocalDB = "/var/lib/pacman/local"
	defaultSyncDir = "/var/lib/pacman/sync"
	// localRepo — метка для пакетов, которых нет ни в одной sync-базе (AUR, сборка вручную).
	localRepo = "local"
	workers   = 8
)

// Package — установленный пакет.
type Package struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Repo        string `json:"repo"`
	Description string `json:"description"`
	Explicit    bool   `json:"explicit"`
}

// compilePattern превращает шаблон с «*» в регулярку без учёта регистра.
// Остальные символы экранируются, поэтому «g++» — обычная строка, а не ошибка.
func compilePattern(glob string) (*regexp.Regexp, error) {
	if strings.TrimSpace(glob) == "" {
		return nil, errors.New("пустой шаблон")
	}
	parts := strings.Split(glob, "*")
	for i, p := range parts {
		parts[i] = regexp.QuoteMeta(p)
	}
	return regexp.Compile("(?i)" + strings.Join(parts, ".*"))
}

// parseDesc читает файл desc из базы pacman: блоки «%КЛЮЧ%» со значением на следующей строке.
// Возвращает первое значение каждого ключа.
func parseDesc(r io.Reader) map[string]string {
	out := make(map[string]string)
	sc := bufio.NewScanner(r)
	key := ""
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
			key = ""
		case key == "" && len(line) > 2 && strings.HasPrefix(line, "%") && strings.HasSuffix(line, "%"):
			key = line[1 : len(line)-1]
		case key != "":
			if _, seen := out[key]; !seen {
				out[key] = line
			}
		}
	}
	return out
}

// listInstalled читает все пакеты из локальной базы параллельно.
func listInstalled(localDir string) ([]Package, error) {
	entries, err := os.ReadDir(localDir)
	if err != nil {
		return nil, err
	}

	jobs := make(chan string)
	results := make(chan Package, len(entries))
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for dir := range jobs {
				if p, ok := readLocal(dir); ok {
					results <- p
				}
			}
		}()
	}
	for _, e := range entries {
		if e.IsDir() {
			jobs <- filepath.Join(localDir, e.Name())
		}
	}
	close(jobs)
	wg.Wait()
	close(results)

	var pkgs []Package
	for p := range results {
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

func readLocal(dir string) (Package, bool) {
	f, err := os.Open(filepath.Join(dir, "desc"))
	if err != nil {
		return Package{}, false
	}
	defer f.Close()

	kv := parseDesc(f)
	if kv["NAME"] == "" {
		return Package{}, false
	}
	return Package{
		Name:        kv["NAME"],
		Version:     kv["VERSION"],
		Description: kv["DESC"],
		// INSTALLED_DB есть у пакетов, поставленных из репозитория (pacman 6+).
		Repo: kv["INSTALLED_DB"],
		// REASON 0 — установлен явно, 1 — как зависимость.
		Explicit: kv["REASON"] == "0",
	}, true
}

// loadSyncRepos возвращает «имя пакета → репозиторий» по всем *.db в syncDir.
// Если пакет есть в нескольких репозиториях, побеждает тот, что идёт first по имени файла.
func loadSyncRepos(syncDir string) map[string]string {
	files, _ := filepath.Glob(filepath.Join(syncDir, "*.db"))
	sort.Strings(files)

	names := make([][]string, len(files))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Add(1)
		go func() {
			defer wg.Done()
			names[i], _ = readSyncDB(f) // битая база просто пропускается
		}()
	}
	wg.Wait()

	repos := make(map[string]string)
	for i, f := range files {
		repo := strings.TrimSuffix(filepath.Base(f), ".db")
		for _, n := range names[i] {
			if _, ok := repos[n]; !ok {
				repos[n] = repo
			}
		}
	}
	return repos
}

// readSyncDB достаёт имена пакетов из sync-базы. Поддерживаются gzip и zstd (определяем по сигнатуре).
func readSyncDB(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	magic := make([]byte, 4)
	if _, err := io.ReadFull(f, magic); err != nil {
		return nil, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}

	var src io.Reader
	switch {
	case magic[0] == 0x1f && magic[1] == 0x8b:
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		src = gz
	case bytes.Equal(magic, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		zr, err := zstd.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer zr.Close()
		src = zr
	default:
		return nil, fmt.Errorf("%s: неизвестный формат базы", path)
	}

	tr := tar.NewReader(src)
	var names []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return names, err
		}
		if !strings.HasSuffix(h.Name, "/desc") {
			continue
		}
		if n := parseDesc(tr)["NAME"]; n != "" {
			names = append(names, n)
		}
	}
	return names, nil
}

// search находит установленные пакеты, чьё имя подходит под шаблон.
// Репозитории читаем из sync-баз только если они нужны (INSTALLED_DB не везде есть).
func search(localDir, syncDir string, pat *regexp.Regexp) ([]Package, error) {
	all, err := listInstalled(localDir)
	if err != nil {
		return nil, err
	}

	hits := []Package{}
	needSync := false
	for _, p := range all {
		if pat.MatchString(p.Name) {
			hits = append(hits, p)
			if p.Repo == "" {
				needSync = true
			}
		}
	}

	var repos map[string]string
	if needSync {
		repos = loadSyncRepos(syncDir)
	}
	for i := range hits {
		if hits[i].Repo != "" {
			continue
		}
		if r, ok := repos[hits[i].Name]; ok {
			hits[i].Repo = r
		} else {
			hits[i].Repo = localRepo
		}
	}

	sort.Slice(hits, func(i, j int) bool { return hits[i].Name < hits[j].Name })
	return hits, nil
}
