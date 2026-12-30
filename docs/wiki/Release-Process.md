# Release Process — Fawusk Beta 10 → v1.0

1. **Заморозка**: Engine 4.4.0 и FAW 5 v5 заморожены; новые фичи запрещены.
2. **Beta 10** — финальная бета: багфиксы, 8 ассетов (Windows exe/setup, Linux tar.gz/installer.run, RPM, CLI exe/Linux, SHA256SUMS).
3. **RC1** — правки после Beta 10, зелёный CI, чистые VM, подпись, Red OS VM + `dnf install` RPM.
4. **RC2** — только при необходимости важных правок.
5. **v1.0** — стабильный релиз + публикация Wiki.

## Чек-лист перед v1.0
- [ ] CI Ubuntu + Windows + `-race` зелёный.
- [ ] Чистая Windows VM: install → update → self-update → uninstall.
- [ ] Red OS VM: `dnf install ./Fawusk-*.rpm`, запуск `fawusk`/`fawusk-cli`, удаление.
- [ ] Подпись релиза (GPG/minisign) и Authenticode (если есть сертификат); подписанный RPM.
- [ ] FAW 5 v5 спецификация и golden-фикстуры; матрица чтения Beta 3 → Beta 9+.
- [ ] Fuzz/soak и `-race` на Linux; ноль критических багов.
- [ ] README/Wiki/Changelog/Security policy/известные ограничения.

## Правила
Артефакты собирать только из чистого дерева; тег бета-версии не двигать; SHA256SUMS.txt содержит все бинарные ассеты, включая RPM.
