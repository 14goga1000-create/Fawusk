# Fawusk Beta 10 — финальная бета (Engine 4.4.0, FAW 5 v5)

Beta 10 — последняя бета Fawusk. Дальше по плану: 1–2 RC с финальными правками, стабильный релиз v1.0 и GitHub Wiki.

## Заморозка
- **Engine 4.4.0** заморожен: багфиксы без новых API и без изменения поведения.
- **FAW 5 v5** заморожен: формат и golden-фикстуры не меняются. Изменения только с новым номером версии и новыми фикстурами.
- Матрица чтения Beta 3 → Beta 9 и фикстуры `golden_plain.faw5` / `golden_encrypted.faw5` зафиксированы в engine-доках.

## Что в Beta 10
- Финальная стабилизация: исправлений в движке нет, аудит agent-1 новых подтверждённых багов не нашёл.
- Radical cleanup: исходники в `cmd/fawusk`, CLI в `cmd/fawusk-cli`, launcher в `cmd/fawusk-launcher`.
- RPM для Red OS / Alt / Astra: `Fawusk-beta10-linux-x64.rpm` (unsigned, тест на реальной Red OS ещё нужен).
- CI: обязательные core-тесты, race и Windows GUI smoke; релизный workflow с RPM.

## Проверки
Полные тесты root/engine, `go vet`, Linux-сборки, `node --check`, `build.ps1` (exe/setup/CLI/launcher), `build_linux.py` (tar.gz/installer.run/CLI/RPM), структура RPM, GUI/CLI smoke, версии бинарников.

## Честные ограничения
RPM не подписан и не проверялся на реальной Red OS / `dnf` / VM; race локально недоступен (нет gcc/cgo); внешнего криптоаудита, Authenticode, чистых VM, длинных fuzz/soak и Fawusk Backup пока нет. CustomAV — эвристика, не антивирус.

## Артефакты
`Fawusk-beta10.exe`, `Fawusk-beta10-setup.exe`, `Fawusk-beta10-linux-x64.tar.gz`, `Fawusk-beta10-linux-x64-installer.run`, `Fawusk-beta10-linux-x64.rpm`, `Fawusk-cli-beta10.exe`, `Fawusk-cli-beta10-linux-x64`, `SHA256SUMS.txt`.
