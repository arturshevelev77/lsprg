package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Config — пользовательские настройки из ~/.config/lsprg/lsprg.conf.
type Config struct {
	CorePoint string
}

const defaultCorePoint = "◎"

func configPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".config", "lsprg", "lsprg.conf")
}

// loadConfig читает настройки. Если файла нет — создаёт его с значениями по умолчанию.
func loadConfig(path string) Config {
	cfg := Config{CorePoint: defaultCorePoint}
	if path == "" {
		return cfg
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			_ = writeDefaultConfig(path)
		}
		return cfg
	}
	for _, line := range strings.Split(string(data), "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "core_point="); ok {
			if v = strings.TrimSpace(v); v != "" {
				cfg.CorePoint = v
			}
		}
	}
	return cfg
}

func writeDefaultConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(fmt.Sprintf("core_point=%s\n", defaultCorePoint)), 0o644)
}

// useColor: цвета только в терминале и если не запрещены флагом или NO_COLOR.
func useColor(disabled bool) bool {
	if disabled || os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func writeText(w io.Writer, pkgs []Package, cfg Config, color bool) {
	if len(pkgs) == 0 {
		fmt.Fprintln(w, "ничего не найдено")
		return
	}
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}

	fmt.Fprintf(w, "найдено: %d\n", len(pkgs))
	for _, p := range pkgs {
		fmt.Fprintf(w, "  %s %s %s %s\n",
			paint("38;5;205", cfg.CorePoint), p.Name, p.Version, paint("38;5;178", "("+p.Repo+")"))
		if d := truncate(p.Description, 70); d != "" {
			fmt.Fprintf(w, "      %s\n", paint("2", d))
		}
	}
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
