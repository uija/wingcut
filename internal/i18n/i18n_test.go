package i18n

import "testing"

func TestFallsBackToEnglish(t *testing.T) {
	t.Cleanup(func() { SetLanguage(DefaultLanguage) })
	if err := SetLanguage("de"); err != nil {
		t.Fatal(err)
	}
	if got := T("This text has no translation"); got != "This text has no translation" {
		t.Fatalf("got %q", got)
	}
}

func TestTranslates(t *testing.T) {
	t.Cleanup(func() { SetLanguage(DefaultLanguage) })
	if err := SetLanguage("de"); err != nil {
		t.Fatal(err)
	}
	if got := T("Quit"); got != "Beenden" {
		t.Fatalf("got %q", got)
	}
	if Current() != "de" {
		t.Fatalf("current language is %q", Current())
	}
}

func TestTfFormatsTranslation(t *testing.T) {
	t.Cleanup(func() { SetLanguage(DefaultLanguage) })
	if got := Tf("%s is not implemented yet.", "Design"); got != "Design is not implemented yet." {
		t.Fatalf("got %q", got)
	}
}

func TestUnknownLanguageKeepsCurrent(t *testing.T) {
	t.Cleanup(func() { SetLanguage(DefaultLanguage) })
	if err := SetLanguage("de"); err != nil {
		t.Fatal(err)
	}
	if err := SetLanguage("xx"); err == nil {
		t.Fatal("expected error for unknown language")
	}
	if Current() != "de" {
		t.Fatalf("current language changed to %q", Current())
	}
}

func TestAllLocalesLoad(t *testing.T) {
	languages := Languages()
	if languages[0].Code != DefaultLanguage {
		t.Fatalf("first language is %q", languages[0].Code)
	}
	if len(languages) < 2 {
		t.Fatal("no locale files embedded")
	}
	for _, language := range languages[1:] {
		if _, err := loadLocale(language.Code); err != nil {
			t.Fatal(err)
		}
		if language.Name == language.Code {
			t.Errorf("locale %q has no display name", language.Code)
		}
	}
}
