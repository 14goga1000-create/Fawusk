# Fawusk Beta 9 / Engine 4.4.0 — MegaPatch I

Крупный стабилизационный патч по итогам разбора Beta 8.1: только исправления, заморозка формата и инфраструктура, без новых крупных фич.

## P0 / P1 исправления

- **FAW 5 и каталоги на Linux.** `statToRec` принудительно пишет `size=0` для каталогов; раньше Linux `st_size=4096` приводил к `ErrCorrupt` при открытии. Добавлены тесты `engine/faw5/dir_size_test.go` и `engine/facade/beta9_dir_test.go`: вложенные/пустые каталоги, шифрование, тома, recovery, UpdateFile, Convert.
- **RAR-время UTC.** `parseDosTime` использует UTC вместо локального времени; тест `TestRAR3Subdirs` и `timezone_test.go` не зависят от пояса.
- **Golden-фикстуры FAW 5 v5.** `engine/faw5/testdata/golden_plain.faw5` и `golden_encrypted.faw5` (шифрование + recovery), проверки чтения/распаковки/пароля/recovery и `size=0` у каталогов.
- **CI.** `.github/workflows/build.yml` обновлён под Beta 9: обязательные `core-tests` (Ubuntu + Windows), `race-tests`, Windows GUI smoke; `release-artifacts` зависит от тестов; артефакты и команды используют пути `cmd/fawusk`, в сборку добавлен RPM.
- **Чистая страница Code.** 170 корневых `*.go` и `linuxui` перенесены в `cmd/fawusk`; скрипты сборки/установки обновлены.

## RPM для школ (Red OS / Альт / Астра)

- Дополнительный ассет: **`Fawusk-beta9-linux-x64.rpm`**.
- Содержит `/usr/bin/fawusk`, `/usr/bin/fawusk-cli`, desktop-файл, иконку и документацию; установка: `sudo dnf install ./Fawusk-beta9-linux-x64.rpm`.
- RPM-пакет собран собственным Python-генератором `installer/build_rpm.py` (RPM lead + signature header + main header + gzip cpio newc), без rpmbuild и WSL; добавлен в `SHA256SUMS.txt` (7 строк, 8 ассетов релиза).
- Честные ограничения: пакет **не подписан**, на реальной Red OS VM не проверялся; проверена только структура RPM (заголовки/теги/cpio). Для школ позже нужны подпись, тест в Red OS VM, локальный репозиторий.

## Прочее

- Engine 4.4.0 / lawo-av/4.4.0; формат FAW 5 остался версии 5.
- Проверки: engine и root `go vet`/полные тесты/Linux-сборки PASS; `node --check cmd/fawusk/linuxui/app.js` PASS; RPM-структура PASS; Windows GUI smoke; CLI smoke.
- Ограничения: `-race` локально недоступен (нет gcc/cgo; включён в CI), внешнего криптоаудита/подписи нет, реальная Red OS VM не запускалась, Fawusk Backup не входит.

## Ассеты релиза (8)

`Fawusk-beta9.exe`, `Fawusk-beta9-setup.exe`, `Fawusk-beta9-linux-x64.tar.gz`, `Fawusk-beta9-linux-x64-installer.run`, `Fawusk-beta9-linux-x64.rpm`, `Fawusk-cli-beta9.exe`, `Fawusk-cli-beta9-linux-x64`, `SHA256SUMS.txt`.
