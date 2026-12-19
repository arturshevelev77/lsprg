// lsprg — быстрый поиск установленных пакетов pacman (Arch, CachyOS, Manjaro…).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
)

const version = "1.1.0"

func main() {
	jsonOut := flag.Bool("json", false, "вывести результат в JSON")
	noColor := flag.Bool("no-color", false, "отключить цвета")
	showVersion := flag.Bool("version", false, "показать версию и выйти")
	flag.Usage = usage
	flag.Parse()

	if *showVersion {
		fmt.Println("lsprg", version)
		return
	}
	if flag.NArg() != 1 {
		usage()
		os.Exit(2)
	}

	pat, err := compilePattern(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "lsprg:", err)
		os.Exit(2)
	}

	pkgs, err := search(defaultLocalDB, defaultSyncDir, pat)
	if err != nil {
		fmt.Fprintln(os.Stderr, "lsprg: не удалось прочитать базу pacman:", err)
		os.Exit(1)
	}

	if *jsonOut {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(pkgs); err != nil {
			fmt.Fprintln(os.Stderr, "lsprg:", err)
			os.Exit(1)
		}
		return
	}

	cfg := loadConfig(configPath())
	writeText(os.Stdout, pkgs, cfg, useColor(*noColor))
}

func usage() {
	fmt.Fprintln(os.Stderr, `Использование: lsprg [флаги] ШАБЛОН

ШАБЛОН — часть имени пакета без учёта регистра; «*» — любой фрагмент.

Примеры:
  lsprg fire        пакеты, в имени которых есть «fire»
  lsprg 'lib*gl'    пакеты по шаблону

Флаги:`)
	flag.PrintDefaults()
}
