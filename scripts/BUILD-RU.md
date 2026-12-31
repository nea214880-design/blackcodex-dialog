# Сборка DIALOG 0.8 — source-only beta, локальная разработка
Готовые бинарники не распространяются. Эти команды создают собственные локальные проверочные артефакты, не развёртывают production и не подписывают файлы. Требуются доверенные источники среды: Linux amd64, Go 1.26.12, Node.js 24.24.0, npm 11.21.3, Python 3.12+, curl, GNU tar, gzip (и Debian NSIS 3.13-1 для desktop). npm 11.21.3 из Node содержит известные уязвимости архиватора. Только для этого проверенного снимка: Linux x64, точные SHA-256 manifest/lock, проверка SHA-512 и структуры каждого реально используемого tarball до установки, затем отдельный временный кэш и npm ci --offline без lifecycle scripts. Сборку чужих PR/новых lockfiles не запускать; изменение зависимостей требует новой приёмки. Необязательный DIALOG_NPM_CACHE_READ указывает на уже заполненный кэш только для чтения; DIALOG_NPM_FETCH=0 запрещает догрузку npm-архивов. Сборка разрешает сетевое получение только стандартных зависимостей.

## Сервер
Из корня репозитория (сохраните исходники в отдельной копии):
```bash
bash scripts/build-server.sh "$PWD/../dialog08-server-build"
```
Выход: runtime/ с Linux x64 статическим Go-бинарником, bundle локального LiveKit SDK, Web, payload.json; LICENSES/; tar.gz с нормализованными метаданными архива и SHA256SUMS.txt. Сравнивайте SHA-256 двух независимых сборок с одинаковыми зафиксированными входами (не только payload.json). Сверка vendored LiveKit JS на байтовую идентичность lockfile-пакету обязательна. Проверьте созданный SHA256SUMS.txt, затем следуйте [локальной инструкции](../docs/SELF-HOST-RU.md). Для кандидата уже подтверждено изолированное локальное развёртывание и API login под TLS; при собственном запуске необходимо выполнить те же проверки заново. Внешнее развёртывание запрещено рекомендовать до устранения открытых security findings.

## Desktop
**Windows x64, локальный неподписанный 0.8 Portable и Setup для разработки; публичная выдача бинарников пока BLOCKED.** Требуются собственная пустая папка, NSIS 3.13-1 и официальный архив Electron 45.8.3. Комплект точных исходников FFmpeg/Opus должен лежать в compliance/media-source/ дерева исходников; отсутствие или несовпадение блокирует сборку. См. [desktop/DESKTOP-RU.md](../desktop/DESKTOP-RU.md) и [README-MEDIA-RU-EN.md](../compliance/media-source/README-MEDIA-RU-EN.md). Команды создают кандидат, не устанавливают его и не подписывают.
```bash
bash scripts/fetch-nsis-debian.sh "$PWD/../nsis-build-tools"
curl --fail --location --silent --show-error https://github.com/electron/electron/releases/download/v45.8.3/electron-v45.8.3-win32-x64.zip -o ../electron-v45.8.3-win32-x64.zip
export NSISDIR="$(cd ../nsis-build-tools/root/usr/share/nsis && pwd)"
python3 scripts/build-windows.py --runtime ../electron-v45.8.3-win32-x64.zip --out ../desktop-qa-out --stage ../desktop-qa-stage --makensis "$(cd ../nsis-build-tools/root/usr/bin && pwd)/makensis"
```
Сверьте SHA256SUMS.txt и внутренний PAYLOAD-SHA256.txt. Настоящая Windows приёмка отдельно: установка рядом со старой версией без изменения её ярлыка, URI и данных; первый вход в изолированный стенд, запуск Portable с отдельным профилем, выход, удаление только 0.8 и проверка прежнего клиента. Если Windows блокирует запуск, не отключать SmartScreen/Defender.

## CI
Workflow ci-unsigned.yml запускает только сборочные и целевые проверки исходного кода только вручную из проверенной default-ветки (не для PR), без загрузки готовых артефактов на GitHub, публикации, подписи либо развёртывания. Плагины Actions зафиксированы SHA. Шаблон будущей отдельной бинарной CI-проверки находится в ../docs/ci/unsigned-windows-job.yml.disabled и не активируется до отдельной санкции и закрытия бинарных ворот. Успешная локальная сборка не является доказательством запуска в GitHub или на Windows.

## Дополнительные DB fixtures
После загрузки зависимостей из build-server и в чистой копии с Go и PostgreSQL tools:
```bash
DIALOG_04_PG_BIN=/absolute/path/to/pg/bin bash qa/backend-eye-fixture.sh
```
Тестовый RoomService — только сигнализация; не доказывает фактическую передачу аудио и видео. В облачной сборке оба ранее пропущенных Go теста прошли на PG 17.12. 


## Целевая проверка First 50
После сборки серверного runtime выполнить python3 qa/bridge-loopback-smoke.py /absolute/path/runtime/lk-bridge.cjs на проверенной версии Node. Используется реальный SDK в синтетическом loopback Twirp fixture; проверяются канонический origin, запрет перенаправлений и базовые RPC без передачи аудио/видео. Для проверки экрана входа и повторной отправки писем: в отдельной копии собрать frontend и запустить python3 qa/auth-entry-ui-mock.py с Playwright и DIALOG_CHROMIUM на sandboxed Chromium. HTTP ответы синтетические; проверка не заменяет нативную Windows-приёмку.


### Целевая проверка интерфейса и сборщика статистики

После сборки фронтенда перед изменением manifest Windows используйте локальный синтетический HTTP-тест с Playwright и Chromium (песочница включена): `python3 qa/stickers-distribution-ui-mock.py frontend/dist`. Проверяются скрытые/разрешённые ссылки, сетка стикеров, метаданные и отправка; реальных скачиваний и Windows-приёмки нет. `python3 qa/test-monitor-first50.py` — проверка агрегирования и точных путей Node с синтетическим запуском, без реального RPC LiveKit.
