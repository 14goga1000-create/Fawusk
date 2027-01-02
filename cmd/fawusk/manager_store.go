package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Archive manager metadata. Passwords are kept only in memory and never
// written to disk.

const (
	managerStoreVersion  = 1
	managerStoreMaxFiles = 200
	managerStoreMaxBytes = 256 << 10
)

type managerArchive struct {
	Title string `json:"title"`
	Path  string `json:"path"`
	Added int64  `json:"added"`
}

type managerStoreData struct {
	Version  int              `json:"version"`
	Archives []managerArchive `json:"archives"`
}

type archiveManager struct {
	mu        sync.Mutex
	storePath string
	data      managerStoreData
	passwords map[string]string
}

func managerStorePath() string {
	p, err := settingsPath()
	if err == nil {
		return filepath.Join(filepath.Dir(p), "manager.json")
	}
	if base, err := os.UserCacheDir(); err == nil && base != "" {
		return filepath.Join(base, "Fawusk", "manager.json")
	}
	return ""
}

func managerCleanPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New(tr("Укажите путь к архиву"))
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func managerSamePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return filepath.Clean(a) == filepath.Clean(b)
}

func managerValidTitle(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New(tr("Название архива не может быть пустым"))
	}
	if len([]rune(s)) > 120 {
		return "", errors.New(tr("Название архива слишком длинное"))
	}
	return s, nil
}

func loadArchiveManagerAt(path string) *archiveManager {
	m := &archiveManager{storePath: path, passwords: map[string]string{}}
	m.data.Version = managerStoreVersion
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= 0 || st.Size() > managerStoreMaxBytes {
		return m
	}
	f, err := os.Open(path)
	if err != nil {
		return m
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, managerStoreMaxBytes+1))
	if err != nil || len(raw) == 0 || len(raw) > managerStoreMaxBytes {
		return m
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var data managerStoreData
	if err := dec.Decode(&data); err != nil {
		return m
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return m
	}
	if data.Version != managerStoreVersion || len(data.Archives) > managerStoreMaxFiles {
		return m
	}
	seen := make(map[string]bool, len(data.Archives))
	clean := make([]managerArchive, 0, len(data.Archives))
	for _, a := range data.Archives {
		p, err := managerCleanPath(a.Path)
		if err != nil {
			return &archiveManager{storePath: path, passwords: map[string]string{}, data: managerStoreData{Version: managerStoreVersion}}
		}
		title, err := managerValidTitle(a.Title)
		if err != nil {
			return &archiveManager{storePath: path, passwords: map[string]string{}, data: managerStoreData{Version: managerStoreVersion}}
		}
		key := strings.ToLower(p)
		if runtime.GOOS != "windows" {
			key = p
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		clean = append(clean, managerArchive{Title: title, Path: p, Added: a.Added})
	}
	m.data.Archives = clean
	return m
}

func loadArchiveManager() *archiveManager {
	return loadArchiveManagerAt(managerStorePath())
}

func (m *archiveManager) saveLocked() error {
	if m.storePath == "" {
		return errors.New(tr("Не удалось сохранить список архивов"))
	}
	if st, err := os.Lstat(m.storePath); err == nil && (!st.Mode().IsRegular() || st.Mode()&os.ModeSymlink != 0) {
		return errors.New("manager store path is not a regular file")
	}
	if err := os.MkdirAll(filepath.Dir(m.storePath), 0700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m.data, "", "  ")
	if err != nil {
		return err
	}
	if len(raw) > managerStoreMaxBytes {
		return errors.New(tr("Список архивов слишком большой"))
	}
	tmp, err := os.CreateTemp(filepath.Dir(m.storePath), ".manager-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(0600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, m.storePath)
}

func (m *archiveManager) List() []managerArchive {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]managerArchive, len(m.data.Archives))
	copy(out, m.data.Archives)
	return out
}

func (m *archiveManager) Find(archivePath string) (int, bool) {
	p, err := managerCleanPath(archivePath)
	if err != nil {
		return -1, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, a := range m.data.Archives {
		if managerSamePath(a.Path, p) {
			return i, true
		}
	}
	return -1, false
}

func (m *archiveManager) Add(title, archivePath, password string) (int, error) {
	p, err := managerCleanPath(archivePath)
	if err != nil {
		return -1, err
	}
	title, err = managerValidTitle(title)
	if err != nil {
		return -1, err
	}
	if len(password) > faw4MaxPasswordLen {
		return -1, errors.New(tr("Пароль слишком длинный"))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, a := range m.data.Archives {
		if managerSamePath(a.Path, p) {
			if title != a.Title {
				m.data.Archives[i].Title = title
				if err := m.saveLocked(); err != nil {
					m.data.Archives[i].Title = a.Title
					return -1, err
				}
			}
			if password != "" {
				m.passwords[p] = password
			}
			return i, nil
		}
	}
	if len(m.data.Archives) >= managerStoreMaxFiles {
		return -1, errors.New(tr("Достигнут лимит списка архивов"))
	}
	added := managerArchive{Title: title, Path: p, Added: time.Now().Unix()}
	m.data.Archives = append(m.data.Archives, added)
	if err := m.saveLocked(); err != nil {
		m.data.Archives = m.data.Archives[:len(m.data.Archives)-1]
		return -1, err
	}
	if password != "" {
		m.passwords[p] = password
	}
	return len(m.data.Archives) - 1, nil
}

func (m *archiveManager) Update(index int, title, password string) error {
	title, err := managerValidTitle(title)
	if err != nil {
		return err
	}
	if len(password) > faw4MaxPasswordLen {
		return errors.New(tr("Пароль слишком длинный"))
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.data.Archives) {
		return errors.New(tr("Архив не выбран"))
	}
	old := m.data.Archives[index].Title
	m.data.Archives[index].Title = title
	if err := m.saveLocked(); err != nil {
		m.data.Archives[index].Title = old
		return err
	}
	p := m.data.Archives[index].Path
	if password == "" {
		delete(m.passwords, p)
	} else {
		m.passwords[p] = password
	}
	return nil
}

func (m *archiveManager) Remove(index int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.data.Archives) {
		return errors.New(tr("Архив не выбран"))
	}
	removed := m.data.Archives[index]
	m.data.Archives = append(m.data.Archives[:index], m.data.Archives[index+1:]...)
	if err := m.saveLocked(); err != nil {
		m.data.Archives = append(m.data.Archives, managerArchive{})
		copy(m.data.Archives[index+1:], m.data.Archives[index:])
		m.data.Archives[index] = removed
		return err
	}
	delete(m.passwords, removed.Path)
	return nil
}

func (m *archiveManager) Password(index int) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index < 0 || index >= len(m.data.Archives) {
		return ""
	}
	return m.passwords[m.data.Archives[index].Path]
}

func (m *archiveManager) ForgotPassword(index int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if index >= 0 && index < len(m.data.Archives) {
		delete(m.passwords, m.data.Archives[index].Path)
	}
}
