package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const whatsNewStateMaxBytes = 4096

type whatsNewState struct {
	Version string `json:"version"`
}

type whatsNewNote struct {
	Heading string
	Bullets []string
}

func whatsNewPath() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("FAWUSK_CONFIG_DIR")); dir != "" {
		return filepath.Join(dir, "whats-new.json"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Fawusk", "whats-new.json"), nil
}

func shouldShowWhatsNew() bool {
	p, err := whatsNewPath()
	if err != nil {
		return false
	}
	st, err := os.Lstat(p)
	if err != nil || !st.Mode().IsRegular() || st.Size() < 0 || st.Size() > whatsNewStateMaxBytes {
		return true
	}
	f, err := os.Open(p)
	if err != nil {
		return true
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, whatsNewStateMaxBytes+1))
	if err != nil || len(raw) > whatsNewStateMaxBytes {
		return true
	}
	var state whatsNewState
	if json.Unmarshal([]byte(strings.TrimPrefix(string(raw), "\ufeff")), &state) != nil {
		return true
	}
	return strings.TrimSpace(state.Version) != appVersion
}

func markWhatsNewSeen() error {
	p, err := whatsNewPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(whatsNewState{Version: appVersion})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".whats-new-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err = tmp.Write(raw); err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, p); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

func whatsNewNotes(version, language string) (title, body string) {
	if strings.EqualFold(strings.TrimSpace(language), "EN") {
		return "What's new in Fawusk 1.5", strings.Join([]string{
			"Fawusk 1.5 · Engine 4.5.0 · Stable release",
			"",
			"• Fixed FAW 5 archives with folders on Linux: directory size is always 0.",
			"• RAR DOS/Unix timestamps now use UTC.",
			"• Added pinned FAW 5 golden fixtures for plain and encrypted archives.",
			"• CI now runs mandatory Engine/Fawusk tests, race tests and Windows GUI smoke.",
			"• Repository cleaned up: application sources moved to cmd/fawusk/.",
			"• Added an RPM package for Red OS / Alt / Astra Linux (unsigned, not yet tested on a real RedOS VM).",
			"• Retained What's new, PE folder view, update dialog and process-name fixes.",
			"• FAW 5 format unchanged: Beta 3–8.1 archives still open.",
			"",
			"Thank you for using Fawusk!",
		}, "\r\n")
	}
	return "Что нового в Fawusk 1.5", strings.Join([]string{
		"Fawusk 1.5 · Engine 4.5.0 · Stable release",
		"",
		"• Исправлены архивы FAW 5 с папками на Linux: размер папки всегда 0.",
		"• RAR-даты DOS/Unix теперь используют UTC.",
		"• Добавлены golden-фикстуры FAW 5 для обычных и зашифрованных архивов.",
		"• CI теперь обязательно запускает тесты Engine/Fawusk, race-тесты и Windows GUI smoke.",
		"• Репозиторий приведён в порядок: исходники приложения перенесены в cmd/fawusk/.",
		"• Добавлен RPM-пакет для Red OS / Альт / Астра Linux (без подписи, на реальной RedOS пока не проверялся).",
		"• Сохранены «Что нового», просмотр EXE как папки, исправления окна обновления и имени процесса.",
		"• Формат FAW 5 не менялся: архивы Beta 3–8.1 открываются.",
		"",
		"Спасибо, что пользуетесь Fawusk!",
	}, "\r\n")
}
