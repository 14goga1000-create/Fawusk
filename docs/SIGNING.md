# Подпись релиза, офлайн-репозиторий и RC1 CI (Beta 10 / Engine 4.4.0)

Документ описывает CI-инфраструктуру RC1 в `.github/workflows/build.yml` и скрипты в `scripts/`.
Версии заморожены: Engine 4.4.0, FAW 5 v5, CustomAV V7; артефакты Beta 10 собираются существующими
`build.ps1` / `installer/build_linux.py`, RPM — существующим `installer/build_rpm.py` (изначально без подписи).

## Задачи CI

| Job | Runner | Что делает |
|---|---|---|
| `core-tests` | ubuntu/windows | `go vet` + тесты engine и root, Linux CLI self-test, Windows GUI smoke |
| `race-tests` | ubuntu-latest | `CGO_ENABLED=1`, gcc; `cd engine && go test -race -count=1 -timeout=600s ./...` и root `go test -race -count=1 -timeout=600s ./...` (полный набор, без `-run`) |
| `stress-soak` | ubuntu-latest | RC1 stress/soak/fuzz: `FAW_RC_STRESS=1` race-тесты `TestRC1Stress` в `./faw5 ./av`, corrupt/ENOSPC/update-cleanup тесты, fuzz `FuzzOpenReaderAt` 45 c, `FAW_FAW4_SOAK=1` soak, CLI corrupt/recovery тесты, `scripts/ci_stress_soak.sh` |
| `release-artifacts` | windows-latest | `build.ps1` (exe/setup/CLI), `installer/build_linux.py` (tar.gz/installer.run/CLI/RPM), `SHA256SUMS.txt`; опционально Authenticode; upload `Fawusk-beta10-windows-linux-x64` |
| `signing` | ubuntu-latest | Если задан secret `GPG_PRIVATE_KEY`: подпись RPM, обновление и GPG-подпись `SHA256SUMS.txt`; иначе notice и успешный skip |
| `windows-install-test` | windows-latest | Скачивает артефакт, тихо ставит `Fawusk-beta10-setup.exe /S`, проверяет файлы/иконки/реестр/ярлыки, CLI `pack/list/verify/unpack/repair`, переустановку и тихое удаление |
| `linux-rpm-docker-test` | ubuntu-latest | Собирает `offline-repo/redos` из RPM-артефакта, загружает его как артефакт `Fawusk-beta10-offline-repo`, в Docker-образе (по умолчанию `almalinux:9`) ставит `fawusk` через dnf, проверяет версии/права/CLI, `dnf reinstall`, `dnf remove` |

`release-artifacts` зависит от `core-tests`, `race-tests`, `stress-soak`. `signing`, `windows-install-test`
и `linux-rpm-docker-test` зависят от `release-artifacts`. Имена релизных артефактов не менялись:
`Fawusk-beta10.exe`, `Fawusk-beta10-setup.exe`, `Fawusk-beta10-linux-x64.tar.gz`,
`Fawusk-beta10-linux-x64-installer.run`, `Fawusk-beta10-linux-x64.rpm`, `Fawusk-cli-beta10.exe`,
`Fawusk-cli-beta10-linux-x64`, `SHA256SUMS.txt`.

## GPG-подпись (RPM и SHA256SUMS)

Секреты репозитория (Settings → Secrets and variables → Actions):

- `GPG_PRIVATE_KEY` — приватный ключ в ASCII-armored формате (`gpg --armor --export-secret-keys <KEYID>`).
  Если секрет не задан, job `signing` не падает, а пишет notice и пропускает подпись.
- `GPG_PASSPHRASE` — опционально, пароль приватного ключа.
- `GPG_KEY_ID` — опционально, key id/fingerprint; по умолчанию берётся первый ключ из импортированного.

Локальный запуск:

```bash
export GPG_PRIVATE_KEY="$(cat private-key.asc)"   # или путь к файлу ключа
export GPG_PASSPHRASE="..."                        # если ключ с паролем
bash scripts/sign_release.sh dist
```

Что делает `scripts/sign_release.sh`:

1. Импортирует ключ во временный `GNUPGHOME` (не трогает ключницу пользователя).
2. Подписывает каждый `dist/*.rpm`: `rpm --addsign` (с `_gpg_name`, `_gpg_path`; при пароле — временная
   обёртка gpg с `--pinentry-mode loopback --passphrase-file`), затем проверяет `rpm -K`.
3. Пересчитывает `SHA256SUMS.txt` через `installer/update_sums.py` (подпись RPM меняет байты файла),
   проверяет `sha256sum -c SHA256SUMS.txt`.
4. Делает detached-подпись `dist/SHA256SUMS.txt.asc` и проверяет `gpg --verify`.
5. При наличии RPM и отсутствии секрета — печатает skip и выходит с кодом 0 (подпись не создаётся).

Проверка вручную:

```bash
gpg --verify dist/SHA256SUMS.txt.asc dist/SHA256SUMS.txt
rpm -K dist/Fawusk-beta10-linux-x64.rpm     # ожидается "digests signatures OK"
sha256sum -c dist/SHA256SUMS.txt            # из каталога dist
```

Job `signing` при наличии секрета загружает артефакт `Fawusk-beta10-signed`
(`SHA256SUMS.txt`, `SHA256SUMS.txt.asc`, подписанный RPM).

## Authenticode-подпись Windows

Переменные окружения (локально или secrets в job `release-artifacts`):

- `WINDOWS_CERT_PFX_BASE64` — PFX-сертификат в base64 (главный CI-секрет; если не задан — шаг пропускается
  с notice, сборка остаётся unsigned).
- `WINDOWS_CERT_PASSWORD` — пароль PFX (опционально для PFX без пароля).
- `WINDOWS_CERT_PFX_PATH` — локальная альтернатива base64 (путь к `.pfx`).
- `SIGNTOOL_PATH` — путь к `signtool.exe` (иначе ищется в PATH / Windows Kits 10).
- `SIGNTOOL_TIMESTAMP_URL` — RFC 3161 timestamp URL (по умолчанию `http://timestamp.digicert.com`).

```powershell
$env:WINDOWS_CERT_PFX_BASE64 = [Convert]::ToBase64String([IO.File]::ReadAllBytes('cert.pfx'))
$env:WINDOWS_CERT_PASSWORD = '...'
pwsh ./scripts/sign_windows.ps1 -DistDir dist
python installer/update_sums.py dist Fawusk-beta10
Get-AuthenticodeSignature dist/Fawusk-beta10.exe | Format-List Status, SignerCertificate
```

Скрипт подписывает `Fawusk-beta10.exe`, `Fawusk-beta10-setup.exe`, `Fawusk-cli-beta10.exe` и
(если есть) `Fawusk-launcher.exe`, проверяет `signtool verify /pa /v`, удаляет временный PFX.
После подписи workflow пересчитывает `SHA256SUMS.txt`.

## Офлайн-репозиторий RPM (школы / Red OS)

```bash
bash scripts/build_offline_repo.sh --out offline-repo \
  dist/Fawusk-beta10-linux-x64.rpm dist/SHA256SUMS.txt
```

Требуется `createrepo_c` или `createrepo` (Ubuntu: `sudo apt-get install -y createrepo-c`).
Скрипт проверяет SHA-256 RPM по `SHA256SUMS.txt` и создаёт:

- `offline-repo/redos/Fawusk-beta10-linux-x64.rpm`, `SHA256SUMS.txt`, `repodata/`;
- `offline-repo/redos/fawusk.repo` с `baseurl=file:///opt/fawusk-repo`, `enabled=1`, `metadata_expire=never`
  (путь меняется опцией `--repo-path`);
- `offline-repo/Fawusk-beta10-redos-offline-repo.tar.gz` (архив каталога `redos/`).

Для неподписанного RC1 RPM используется `gpgcheck=0`. Для подписанного репозитория:

```bash
gpg --armor --export <KEYID> > RPM-GPG-KEY-fawusk
bash scripts/build_offline_repo.sh --gpg-key RPM-GPG-KEY-fawusk \
  --out offline-repo dist/Fawusk-beta10-linux-x64.rpm dist/SHA256SUMS.txt
```

Тогда в `fawusk.repo` пишутся `gpgcheck=1` и `gpgkey=file:///opt/fawusk-repo/RPM-GPG-KEY-fawusk`,
а ключ копируется в репозиторий. Установка на целевой машине:

```bash
sudo tar -xzf Fawusk-beta10-redos-offline-repo.tar.gz -C /opt
sudo mv /opt/redos /opt/fawusk-repo   # если каталог ещё не там
sudo cp /opt/fawusk-repo/fawusk.repo /etc/yum.repos.d/fawusk.repo
sudo dnf install -y fawusk
fawusk --version
fawusk-cli --version
```

## Docker-тест RPM

```bash
sudo apt-get install -y createrepo-c
bash scripts/build_offline_repo.sh --out offline-repo dist/Fawusk-beta10-linux-x64.rpm dist/SHA256SUMS.txt
RPM_TEST_IMAGE=almalinux:9 bash scripts/ci_linux_docker_rpm_test.sh offline-repo/redos
```

В workflow образ задаётся через `workflow_dispatch` input `rpm_test_image` (по умолчанию `almalinux:9`).
В контейнере: копируется `fawusk.repo`, при `gpgcheck=1` импортируется ключ, далее
`dnf --disablerepo='*' --enablerepo=fawusk install fawusk`, проверка `/usr/bin/fawusk --version`,
`/usr/bin/fawusk-cli --version`, прав 755, desktop/icon файлов, FAW 5 и ZIP через CLI,
`dnf reinstall fawusk`, `dnf remove fawusk` и отсутствие бинарников/пакета после удаления.

## Честные ограничения RC1-инфраструктуры

- **Red OS** не опубликована в Docker Hub; `almalinux:9` (RPM/dnf) — задокументированный стенд-ин,
  реальная Red OS VM в этих проверках не запускается.
- **GPG-подпись** выполняется только при наличии секрета `GPG_PRIVATE_KEY`; без него job завершается
  успешно с notice, RPM остаётся неподписанным. Подпись RPM через `rpm --addsign` и `rpm -K` локально
  не проверялась (в локальном окружении нет rpm/ключа) — проверяется в CI job `signing` при заданном секрете.
- **Authenticode** без реального PFX-сертификата не проверялась; без секрета шаг пропускается.
- **Windows install-test** и **Linux Docker test** являются CI-only проверками на `windows-latest` /
  `ubuntu-latest`; локально в этой сессии они не запускались.
- Docker-тест по умолчанию идёт по неподписанному пути (`gpgcheck=0`); подписанный путь поддерживается
  скриптами, но в CI подключается только при отдельной настройке ключа/подписанного артефакта.
