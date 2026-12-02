//go:build desktopgui

package gui

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"

	"directory-cleaner/internal/config"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"gopkg.in/yaml.v3"
)

type configField struct {
	key, label, description, category string
	entry                             *widget.Entry
	check                             *widget.Check
}

func (s *windowState) configurationTab() fyne.CanvasObject {
	if s.configFields == nil {
		s.configFields = make(map[string]*configField)
		s.configSection = widget.NewSelect([]string{s.t("Directories & capacity"), s.t("Cleanup rules"), s.t("Audit logs")}, nil)
		s.configSection.SetSelected(s.t("Directories & capacity"))
		s.configSearch = widget.NewEntry()
		s.configSearch.SetPlaceHolder(s.t("Search settings"))
		s.configSearch.OnChanged = func(string) { s.renderConfiguration() }
		s.configSection.OnChanged = func(string) { s.renderConfiguration() }
		s.configBody = container.NewVBox()
		s.loadConfigFields()
	}
	open := widget.NewButton(s.t("Open"), func() {
		dialog.ShowFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				s.showError(s.t("Open configuration"), err)
				return
			}
			if reader == nil {
				return
			}
			defer reader.Close()
			data, err := os.ReadFile(reader.URI().Path())
			if err != nil {
				s.showError(s.t("Open configuration"), err)
				return
			}
			if _, err = config.Parse(data); err != nil {
				s.showError(s.t("Invalid configuration"), err)
				return
			}
			s.configPath.SetText(reader.URI().Path())
			s.configText.SetText(string(data))
			s.loadConfigFields()
			s.configBaseline = string(data)
			s.markConfigClean()
		}, s.window)
	})
	newConfig := widget.NewButton(s.t("New"), func() {
		s.configText.SetText(defaultConfig())
		s.loadConfigFields()
		s.markConfigDirty()
	})
	lang := widget.NewSelect([]string{"English", "简体中文"}, nil)
	if s.lang == languageChinese {
		lang.SetSelected("简体中文")
	} else {
		lang.SetSelected("English")
	}
	lang.OnChanged = func(value string) {
		if value == "简体中文" {
			s.setLanguage(languageChinese)
		} else {
			s.setLanguage(languageEnglish)
		}
	}
	s.configDirty = widget.NewLabel(s.t("All changes saved"))
	s.configBody = container.NewVBox()
	s.renderConfiguration()
	head := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel(s.t("Configuration file")), nil, container.NewBorder(nil, nil, nil, widget.NewButton(s.t("Browse"), func() {
			dialog.ShowFileSave(func(writer fyne.URIWriteCloser, err error) {
				if err != nil {
					s.showError(s.t("Save configuration"), err)
					return
				}
				if writer != nil {
					s.configPath.SetText(writer.URI().Path())
					_ = writer.Close()
				}
			}, s.window)
		}), s.configPath)),
		container.NewHBox(open, newConfig, widget.NewLabel(s.t("Language")), lang, s.configDirty),
	)
	navigation := container.NewVBox(s.configSection, s.configSearch)
	footer := container.NewVBox(widget.NewLabel(s.t("Changes apply after saving. Active scans restart with the saved configuration. Installed services require a restart.")), container.NewHBox(
		widget.NewButton(s.t("Save changes"), s.saveVisualConfig),
		widget.NewButton(s.t("Apply"), s.saveVisualConfig),
		widget.NewButton(s.t("Cancel changes"), func() {
			s.configText.SetText(s.configBaseline)
			s.loadConfigFields()
			s.markConfigClean()
		}),
		widget.NewButton(s.t("Restore defaults"), func() { s.configText.SetText(defaultConfig()); s.loadConfigFields(); s.markConfigDirty() }),
	))
	return container.NewBorder(container.NewVBox(head, widget.NewSeparator()), footer, nil, nil, container.NewHSplit(navigation, container.NewVScroll(s.configBody)))
}

func (s *windowState) loadConfigFields() {
	raw, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		return
	}
	s.configFields = make(map[string]*configField)
	s.configDirectory = widget.NewSelect(nil, nil)
	s.configDirectory.OnChanged = func(string) { s.renderConfiguration() }
	for i, directory := range raw.Directories {
		name := directory.Name
		if name == "" {
			name = fmt.Sprintf("directory-%d", i+1)
		}
		s.configDirectory.Options = append(s.configDirectory.Options, name)
	}
	if len(s.configDirectory.Options) > 0 {
		s.configDirectory.SetSelected(s.configDirectory.Options[0])
	}
	add := func(key, label, description, category, value string) {
		if strings.HasSuffix(key, ".dry_run") {
			check := widget.NewCheck("", func(bool) { s.markConfigDirty() })
			if value != "" {
				check.SetChecked(strings.EqualFold(value, "true"))
			}
			s.configFields[key] = &configField{key: key, label: label, description: description, category: category, check: check}
			return
		}
		entry := widget.NewEntry()
		entry.SetText(value)
		entry.OnChanged = func(string) { s.markConfigDirty() }
		s.configFields[key] = &configField{key: key, label: label, description: description, category: category, entry: entry}
	}
	add("defaults.scan_interval", "scan_interval", "Duration such as 5m or 1h. Scan interval must be greater than zero.", "Cleanup rules", fallback(raw.Defaults.ScanInterval, "5m"))
	add("defaults.stable_for", "stable_for", "Duration such as 10m. Zero is allowed.", "Cleanup rules", fallback(raw.Defaults.StableFor, "2m"))
	add("defaults.min_age", "min_age", "Duration such as 10m. Zero is allowed.", "Cleanup rules", fallback(raw.Defaults.MinAge, "10m"))
	workers := raw.Defaults.MaxWorkers
	if workers == 0 {
		workers = 1
	}
	add("defaults.max_workers", "max_workers", "At least 1 parallel metadata check.", "Cleanup rules", strconv.Itoa(workers))
	add("defaults.dry_run", "dry_run", "Preview deletions without removing files.", "Cleanup rules", boolValue(raw.Defaults.DryRun, true))
	add("defaults.audit_log_dir", "audit_log_dir", "A relative path uses the program working directory.", "Audit logs", fallback(raw.Defaults.AuditLogDir, "logs"))
	add("defaults.audit_log_max_bytes", "audit_log_max_bytes", "Bytes or KB, MB, GB, TB. Zero disables rotation.", "Audit logs", byteSizeValue(raw.Defaults.AuditLogMaxBytes, "10MB"))
	for i, directory := range raw.Directories {
		prefix := fmt.Sprintf("directories.%d.", i)
		category := "Directories & capacity"
		add(prefix+"name", "name", "A unique name shown in audit records.", category, directory.Name)
		add(prefix+"path", "path", "A relative path uses the program working directory.", category, directory.Path)
		add(prefix+"trigger_bytes", "trigger_bytes", "Bytes or KB, MB, GB, TB. Trigger must exceed target.", category, strconv.FormatInt(int64(directory.TriggerBytes), 10))
		add(prefix+"target_bytes", "target_bytes", "Bytes or KB, MB, GB, TB. Trigger must exceed target.", category, strconv.FormatInt(int64(directory.TargetBytes), 10))
		add(prefix+"scan_interval", "scan_interval", "Leave blank to inherit the shared rule.", "Cleanup rules", directory.ScanInterval)
		add(prefix+"stable_for", "stable_for", "Leave blank to inherit the shared rule.", "Cleanup rules", directory.StableFor)
		add(prefix+"min_age", "min_age", "Leave blank to inherit the shared rule.", "Cleanup rules", directory.MinAge)
		add(prefix+"max_workers", "max_workers", "Leave blank to inherit the shared rule.", "Cleanup rules", optionalInt(directory.MaxWorkers))
		add(prefix+"dry_run", "dry_run", "true, false, or blank to inherit.", "Cleanup rules", optionalBool(directory.DryRun))
	}
	if s.configSection != nil {
		s.configSection.Options = []string{s.t("Directories & capacity"), s.t("Cleanup rules"), s.t("Audit logs")}
	}
	if s.configSearch != nil {
		s.renderConfiguration()
	}
}

func (s *windowState) renderConfiguration() {
	if s.configBody == nil {
		return
	}
	items := []fyne.CanvasObject{}
	query := strings.ToLower(strings.TrimSpace(s.configSearch.Text))
	section := s.configSection.Selected
	if section == s.t("Directories & capacity") {
		items = append(items, widget.NewLabel(s.t("Select a directory")), s.configDirectory,
			container.NewHBox(widget.NewButton(s.t("Add directory"), s.addDirectory), widget.NewButton(s.t("Remove directory"), s.removeDirectory)))
	}
	keys := make([]string, 0, len(s.configFields))
	for key := range s.configFields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		field := s.configFields[key]
		if s.t(field.category) != section && query == "" {
			continue
		}
		if strings.HasPrefix(field.key, "directories.") {
			parts := strings.Split(field.key, ".")
			index, _ := strconv.Atoi(parts[1])
			if query == "" && index != s.selectedDirectoryIndex() {
				continue
			}
		}
		if query != "" && !strings.Contains(strings.ToLower(field.key+" "+field.label+" "+field.description+" "+s.t(field.label)+" "+s.t(field.description)), query) {
			continue
		}
		if strings.HasPrefix(field.key, "directories.") && section != s.t("Directories & capacity") && query == "" {
			continue
		}
		if !strings.HasPrefix(field.key, "directories.") && section == s.t("Directories & capacity") && query == "" {
			continue
		}
		input := fyne.CanvasObject(field.entry)
		if field.check != nil {
			input = field.check
		}
		if field.entry != nil && (strings.HasSuffix(field.key, ".path") || field.key == "defaults.audit_log_dir") {
			input = container.NewBorder(nil, nil, nil, widget.NewButton(s.t("Choose path"), func() {
				dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
					if err != nil {
						s.showError(s.t("Choose directory path"), err)
						return
					}
					if uri != nil {
						field.entry.SetText(uri.Path())
					}
				}, s.window)
			}), field.entry)
		}
		items = append(items, container.NewVBox(widget.NewLabel(s.t(field.label)), input, widget.NewLabel(s.t(field.description)), widget.NewSeparator()))
	}
	if len(items) == 0 {
		items = append(items, widget.NewLabel(s.t("No settings match this search.")))
	}
	s.configBody.Objects = items
	s.configBody.Refresh()
}

func (s *windowState) addDirectory() {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(s.configText.Text), &document); err != nil {
		s.showError(s.t("Invalid configuration"), err)
		return
	}
	root := document.Content[0]
	sequence := mappingValue(root, "directories")
	if sequence == nil || sequence.Kind != yaml.SequenceNode {
		s.showError(s.t("Invalid configuration"), fmt.Errorf("directories must be a sequence"))
		return
	}
	var item yaml.Node
	if err := yaml.Unmarshal([]byte("name: new-directory\npath: .\ntrigger_bytes: 100MB\ntarget_bytes: 80MB\n"), &item); err != nil {
		return
	}
	sequence.Content = append(sequence.Content, item.Content[0])
	s.setDraftDocument(&document)
	s.loadConfigFields()
	s.markConfigDirty()
}

func (s *windowState) removeDirectory() {
	index := s.selectedDirectoryIndex()
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(s.configText.Text), &document); err != nil {
		return
	}
	sequence := mappingValue(document.Content[0], "directories")
	if sequence == nil || len(sequence.Content) <= 1 {
		s.showError(s.t("Invalid configuration"), fmt.Errorf("at least one directory is required"))
		return
	}
	sequence.Content = append(sequence.Content[:index], sequence.Content[index+1:]...)
	s.setDraftDocument(&document)
	s.loadConfigFields()
	s.markConfigDirty()
}

func (s *windowState) selectedDirectoryIndex() int {
	for i, name := range s.configDirectory.Options {
		if name == s.configDirectory.Selected {
			return i
		}
	}
	return 0
}

func (s *windowState) saveVisualConfig() {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte(s.configText.Text), &document); err != nil {
		s.showError(s.t("Invalid configuration"), err)
		return
	}
	root := document.Content[0]
	keys := make([]string, 0, len(s.configFields))
	for key := range s.configFields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		field := s.configFields[key]
		parts := strings.Split(key, ".")
		var parent *yaml.Node
		if parts[0] == "defaults" {
			parent = mappingValue(root, "defaults")
			if parent == nil {
				parent = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
				setMappingNode(root, "defaults", parent)
			}
		} else {
			idx, _ := strconv.Atoi(parts[1])
			sequence := mappingValue(root, "directories")
			if sequence == nil || idx >= len(sequence.Content) {
				continue
			}
			parent = sequence.Content[idx]
		}
		if parent != nil {
			value := strings.TrimSpace(field.entry.Text)
			if field.check != nil {
				value = strconv.FormatBool(field.check.Checked)
			}
			setMappingValue(parent, parts[len(parts)-1], value)
		}
	}
	data, err := yaml.Marshal(&document)
	if err != nil {
		s.showError(s.t("Invalid configuration"), err)
		return
	}
	if _, err = config.Parse(data); err != nil {
		s.showError(s.t("Invalid configuration"), err)
		return
	}
	s.configText.SetText(string(data))
	s.saveParsed(s.configPath.Text, data)
}

func (s *windowState) setDraftDocument(document *yaml.Node) {
	data, err := yaml.Marshal(document)
	if err == nil {
		s.configText.SetText(string(data))
	}
}

func (s *windowState) markConfigDirty() {
	if s.configDirty != nil {
		s.configDirty.SetText(s.t("Unsaved changes"))
	}
}
func (s *windowState) markConfigClean() {
	if s.configDirty != nil {
		s.configDirty.SetText(s.t("All changes saved"))
	}
}

func mappingValue(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func setMappingValue(mapping *yaml.Node, key, value string) {
	var scalar yaml.Node
	existing := mappingValue(mapping, key)
	encoded := strconv.Quote(value)
	if existing != nil && (existing.Tag == "!!bool" || existing.Tag == "!!int" || existing.Tag == "!!float") {
		encoded = value
	}
	if err := yaml.Unmarshal([]byte(encoded), &scalar); err != nil {
		return
	}
	if len(scalar.Content) == 1 && scalar.Kind == yaml.DocumentNode {
		scalar = *scalar.Content[0]
	}
	if existing != nil {
		*existing = scalar
		return
	}
	var keyNode yaml.Node
	_ = yaml.Unmarshal([]byte(strconv.Quote(key)), &keyNode)
	if len(keyNode.Content) == 1 && keyNode.Kind == yaml.DocumentNode {
		keyNode = *keyNode.Content[0]
	}
	mapping.Content = append(mapping.Content, &keyNode, &scalar)
}

func setMappingNode(mapping *yaml.Node, key string, value *yaml.Node) {
	if existing := mappingValue(mapping, key); existing != nil {
		*existing = *value
		return
	}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

func boolValue(value *bool, fallback bool) string {
	if value == nil {
		if fallback {
			return "true"
		}
		return "false"
	}
	return strconv.FormatBool(*value)
}
func optionalBool(value *bool) string {
	if value == nil {
		return ""
	}
	return strconv.FormatBool(*value)
}
func optionalInt(value int) string {
	if value == 0 {
		return ""
	}
	return strconv.Itoa(value)
}
func byteSizeValue(value *config.ByteSize, fallback string) string {
	if value == nil {
		return fallback
	}
	return strconv.FormatInt(int64(*value), 10)
}

func fallback(value, defaultValue string) string {
	if value == "" {
		return defaultValue
	}
	return value
}
