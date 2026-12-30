package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveManagerStoreLifecycle(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "manager.json")
	m := loadArchiveManagerAt(storePath)
	a := filepath.Join(dir, "first.faw")
	b := filepath.Join(dir, "second.zip")
	idx, err := m.Add("Первый архив", a, "secret-one")
	if err != nil || idx != 0 {
		t.Fatalf("Add(a) = %d, %v", idx, err)
	}
	if _, err := m.Add("Второй архив", b, "secret-two"); err != nil {
		t.Fatalf("Add(b): %v", err)
	}
	if got, ok := m.Find(a); !ok || got != 0 {
		t.Fatalf("Find(a) = %d, %v", got, ok)
	}
	if got := m.Password(0); got != "secret-one" {
		t.Fatalf("Password(0) = %q", got)
	}
	raw, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(raw)
	if strings.Contains(text, "secret-one") || strings.Contains(text, "secret-two") {
		t.Fatalf("password leaked into manager store: %s", text)
	}
	reloaded := loadArchiveManagerAt(storePath)
	list := reloaded.List()
	if len(list) != 2 || list[0].Title != "Первый архив" || list[1].Path != b {
		t.Fatalf("reloaded list = %#v", list)
	}
	if reloaded.Password(0) != "" {
		t.Fatal("password must not survive reload")
	}
	if err := m.Update(0, "Новое имя", "new-secret"); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if m.List()[0].Title != "Новое имя" || m.Password(0) != "new-secret" {
		t.Fatalf("Update did not apply: %#v %q", m.List()[0], m.Password(0))
	}
	if err := m.Update(0, "Новое имя", ""); err != nil {
		t.Fatalf("Update clear password: %v", err)
	}
	if m.Password(0) != "" {
		t.Fatal("empty password must clear in-memory password")
	}
	if _, err := m.Add("  ", filepath.Join(dir, "bad.faw"), ""); err == nil {
		t.Fatal("empty title accepted")
	}
	if err := m.Remove(0); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if len(m.List()) != 1 || m.List()[0].Path != b {
		t.Fatalf("after Remove: %#v", m.List())
	}
	bad := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(bad, []byte(`{"version":99,"archives":[]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := loadArchiveManagerAt(bad).List(); len(got) != 0 {
		t.Fatalf("invalid store accepted: %#v", got)
	}
}
