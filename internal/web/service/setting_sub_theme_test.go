package service

import "testing"

func TestSubPageThemeRoundTrip(t *testing.T) {
	setupSettingTestDB(t)
	s := &SettingService{}
	if got := s.GetSubPageTheme(); got != "silver" {
		t.Fatalf("default %q", got)
	}
	settings, err := s.GetAllSetting()
	if err != nil {
		t.Fatal(err)
	}
	for _, theme := range []string{"silver", "aurora", "sunset", "circuit", "orchid", "christmas", "minimal"} {
		settings.SubPageTheme = theme
		if err := s.UpdateAllSetting(settings, SecretClears{}); err != nil {
			t.Fatal(err)
		}
		saved, err := s.GetAllSetting()
		if err != nil || saved.SubPageTheme != theme || s.GetSubPageTheme() != theme {
			t.Fatalf("theme %q did not persist: %v", theme, err)
		}
	}
	settings.SubPageTheme = ""
	if err := s.UpdateAllSetting(settings, SecretClears{}); err != nil || s.GetSubPageTheme() != "minimal" {
		t.Fatal("old client lost theme", err)
	}
	settings.SubPageTheme = "../invalid"
	if err := s.UpdateAllSetting(settings, SecretClears{}); err == nil || s.GetSubPageTheme() != "minimal" {
		t.Fatal("invalid theme accepted")
	}
}
