package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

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
	raw, err := os.ReadFile(p)
	if err != nil {
		return true
	}
	var st whatsNewState
	if json.Unmarshal(raw, &st) != nil {
		return true
	}
	return strings.TrimSpace(st.Version) != appVersion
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

func whatsNewNotes(version, language string) (string, string) {
	title := "Что нового в Fawusk Beta 8.1"
	lines := []string{
		"Fawusk Beta 8.1 · Engine 4.3.0",
		"",
		"• Ускорен запуск: окно появляется быстрее, таблица и анимации кнопок создаются после показа.",
		"• Исправлено обрезанное окно загрузки обновления — кнопки «Установить и закрыть» и «Позже» теперь видны полностью.",
		"• Добавлено это окно «Что нового» на языке приложения.",
		"• Engine 4.3.0: FAW 5 Pack и Update переиспользуют один буфер блоков — упаковка множества файлов до ~4× быстрее и меньше памяти.",
		"• Сохранены исправления безопасности и ошибок лёгкого CLI и движка из Beta 7.1.",
		"• Формат FAW 5 не менялся — архивы Beta 3–7.1 открываются как прежде.",
		"",
		"Спасибо, что пользуетесь Fawusk!",
	}
	if strings.EqualFold(strings.TrimSpace(language), "EN") {
		title = "What's new in Fawusk Beta 8.1"
		lines = []string{
			"Fawusk Beta 8.1 · Engine 4.3.0",
			"",
			"• Faster startup: the main window appears sooner; the file table and button hover effects are created after it is shown.",
			"• Fixed the clipped update download dialog — the Install and close and Later buttons are fully visible now.",
			"• Added this What's new window in the application language.",
			"• Engine 4.3.0: FAW 5 Pack and Update reuse one chunk buffer — packing many files is up to ~4× faster with much less memory.",
			"• Kept the lightweight CLI and engine safety fixes from Beta 7.1.",
			"• The FAW 5 format is unchanged — archives from Beta 3–7.1 open as before.",
			"",
			"Thank you for using Fawusk!",
		}
	}
	return title, strings.Join(lines, "\r\n")
}
