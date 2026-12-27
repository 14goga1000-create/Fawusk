package main

import "fawusk/internal/l10n"

// Root localization bridge: translation table lives in internal/l10n; the
// active language is read from the application settings at call time.
func init() {
	l10n.SetLanguageProvider(func() string { return currentSettings().Language })
}

func tr(s string) string { return l10n.T(s) }

var englishText = l10n.Table()
