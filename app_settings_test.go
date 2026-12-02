//go:build desktopgui

package main

import "testing"

func TestMigrateServiceName(t *testing.T) {
	cases := map[string]string{
		"":                  defaultServiceName,
		"DirectoryCleaner":  defaultServiceName,
		"directory-cleaner": defaultServiceName,
		"my-cleaner":        "my-cleaner",
		"Cleaner_2":         "Cleaner_2",
	}
	for input, want := range cases {
		if got := migrateServiceName(input); got != want {
			t.Fatalf("migrateServiceName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestDefaultSettingsUseLowercaseServiceName(t *testing.T) {
	settings := defaultSettings()
	if settings.ServiceName != "directory-cleaner" {
		t.Fatalf("unexpected default service name %q", settings.ServiceName)
	}
	if settings.ServiceName != defaultServiceName {
		t.Fatalf("defaultServiceName constant drifted from defaultSettings")
	}
}
