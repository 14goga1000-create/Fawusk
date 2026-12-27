package l10n

import "testing"

func TestTranslationProvider(t *testing.T) {
	old := languageProvider
	defer func() { languageProvider = old }()

	SetLanguageProvider(func() string { return "RU" })
	if got := T("Открыть…"); got != "Открыть…" {
		t.Fatalf("RU translation = %q", got)
	}
	SetLanguageProvider(func() string { return "EN" })
	if got := T("Открыть…"); got != "Open…" {
		t.Fatalf("EN translation = %q", got)
	}
	if got := T("user-file-name"); got != "user-file-name" {
		t.Fatalf("unknown string changed: %q", got)
	}
	if len(Table()) == 0 {
		t.Fatal("translation table is empty")
	}
	SetLanguageProvider(nil)
	if got := T("Открыть…"); got != "Открыть…" {
		t.Fatalf("default provider = %q", got)
	}
}
