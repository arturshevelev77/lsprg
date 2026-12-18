# lsprg

Быстрый поиск установленных пакетов для **pacman** (Arch, CachyOS, Manjaro и др.).
Читает базу pacman напрямую, без запуска `pacman`, поэтому работает за миллисекунды.

```console
$ lsprg fire
найдено: 4
  ◎ firefox 162.0-1.1 (cachyos-extra-v3)
      Fast, Private & Safe Web Browser
  ◎ firefox-i18n-ru 162.0-1 (extra)
      Russian language pack for Firefox
```

Репозиторий показан для каждого пакета: из `INSTALLED_DB` (если pacman записал его при установке)
или по sync-базам `/var/lib/pacman/sync`. Пакеты вне баз (AUR, сборка вручную) помечаются как `local`.

## Установка

Из исходников (нужен Go 1.26.4 или новее, как в go.mod):

```bash
go install github.com/arturshevelev77/lsprg@latest
```

Или вручную:

```bash
git clone https://github.com/arturshevelev77/lsprg
cd lsprg
go build -trimpath -ldflags "-s -w" -o lsprg .
sudo install -Dm755 lsprg /usr/local/bin/lsprg
```

Из AUR (после публикации пакета): `yay -S lsprg`.

## Использование

```
lsprg [флаги] ШАБЛОН
```

- `ШАБЛОН` — часть имени пакета без учёта регистра. `*` — любой фрагмент.
- `lsprg fire` — пакеты, в имени которых есть «fire».
- `lsprg 'lib*gl'` — по шаблону. Символы вроде `+` и `.` обычный текст.

| Флаг | Что делает |
|---|---|
| `-json` | вывод в JSON (имя, версия, репозиторий, описание, установлен ли явно) |
| `-no-color` | без цветов (цвета и так выключаются, если вывод не в терминале или задан `NO_COLOR`) |
| `-version` | версия |

Пример для скриптов:

```bash
lsprg -json python | jq -r '.[] | select(.explicit) | .name'
```

## Настройки

При первом запуске создаётся `~/.config/lsprg/lsprg.conf`:

```
core_point=◎
```

`core_point` — значок перед каждым пакетом.

## Скорость

Замеры на CachyOS, 1443 установленных пакета:

- `lsprg fire` — около 10 мс (все пакеты из локальной базы, sync-базы не читаются).
- `lsprg python` — около 250 мс (часть пакетов без `INSTALLED_DB`, поэтому читаются sync-базы gzip и zstd).

## Разработка

```bash
go test ./...
go vet ./...
```

Тесты собирают поддельные локальную и sync-базы во временных каталогах, поэтому на реальной системе pacman не нужны.

## Лицензия

MIT, см. [LICENSE](LICENSE).
