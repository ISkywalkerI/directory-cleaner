//go:build desktopgui

package gui

import (
	"strings"
	"testing"

	"directory-cleaner/internal/config"
	"fyne.io/fyne/v2/test"
	"gopkg.in/yaml.v3"
)

func TestModeOverridePreservesConfiguredDefaultAndGlobalModes(t *testing.T) {
	if modeOverride("Use configuration") != nil {
		t.Fatal("configured mode unexpectedly overrides directory settings")
	}
	preview := modeOverride("Force preview")
	if preview == nil || !*preview {
		t.Fatal("preview mode must force all configured directories to preview")
	}
	execute := modeOverride("Delete files")
	if execute == nil || *execute {
		t.Fatal("execute mode must force all configured directories to delete")
	}
}

func TestDestructivePathsRequireConfirmationForConfiguredExecution(t *testing.T) {
	configured := config.Config{
		Version:     1,
		Defaults:    config.Defaults{DryRun: boolPointer(false)},
		Directories: []config.Directory{{Name: "data", Path: "data", TriggerBytes: 10, TargetBytes: 4}, {Name: "logs", Path: "logs", TriggerBytes: 10, TargetBytes: 4, DryRun: boolPointer(true)}},
	}
	paths, err := destructivePaths(configured, "Use configuration")
	if err != nil || len(paths) != 1 || paths[0] != "data" {
		t.Fatalf("configured execution paths=%v err=%v", paths, err)
	}
	paths, err = destructivePaths(configured, "Force preview")
	if err != nil || len(paths) != 0 {
		t.Fatalf("preview paths=%v err=%v", paths, err)
	}
	paths, err = destructivePaths(configured, "Delete files")
	if err != nil || len(paths) != 2 {
		t.Fatalf("forced execution paths=%v err=%v", paths, err)
	}
}

func boolPointer(value bool) *bool { return &value }

func TestWindowBuildsWithCoreOperations(t *testing.T) {
	application := test.NewApp()
	defer application.Quit()
	window := application.NewWindow("test")
	state := newWindowState(application, window, Options{Version: "test", Commit: "abc", Built: "now"})
	content := state.content()
	if content == nil || state.configText.Text == "" || state.service == nil {
		t.Fatal("GUI did not initialize its configuration and service controls")
	}
}

func TestVisualConfigEditPreservesUnknownYAMLFields(t *testing.T) {
	data := []byte("version: 1\nfuture_option: keep-me\ndefaults:\n  scan_interval: 5m\n  dry_run: true\ndirectories:\n  - name: data\n    path: .\n    trigger_bytes: 100MB\n    target_bytes: 80MB\n    vendor_extension: preserve-me\n")
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	setMappingValue(mappingValue(document.Content[0], "defaults"), "scan_interval", "15m")
	encoded, err := yaml.Marshal(&document)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Parse(encoded); err != nil {
		t.Fatalf("edited config invalid: %v", err)
	}
	for _, preserved := range []string{"future_option: keep-me", "vendor_extension: preserve-me", "scan_interval: \"15m\""} {
		if !strings.Contains(string(encoded), preserved) {
			t.Fatalf("saved YAML missing %q:\n%s", preserved, encoded)
		}
	}
}

func TestVisualConfigCreatesOmittedDefaultsMapping(t *testing.T) {
	data := []byte("version: 1\ndirectories:\n  - name: data\n    path: .\n    trigger_bytes: 100MB\n    target_bytes: 80MB\n")
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	root := document.Content[0]
	defaults := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	setMappingNode(root, "defaults", defaults)
	setMappingValue(defaults, "scan_interval", "5m")
	encoded, err := yaml.Marshal(&document)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.Parse(encoded); err != nil {
		t.Fatalf("edited config invalid: %v", err)
	}
}

func TestTranslationsAndLanguagePreference(t *testing.T) {
	if got := translate(languageChinese, "Configuration"); got != "配置" {
		t.Fatalf("Chinese translation=%q", got)
	}
	application := test.NewApp()
	defer application.Quit()
	application.Preferences().SetString("language", string(languageChinese))
	if got := languagePreference(application); got != languageChinese {
		t.Fatalf("stored language=%q", got)
	}
}
