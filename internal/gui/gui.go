//go:build desktopgui

package gui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	cleanerapp "directory-cleaner/internal/app"
	"directory-cleaner/internal/auditlog"
	"directory-cleaner/internal/config"
	"directory-cleaner/internal/service"
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
)

type Options struct {
	Version string
	Commit  string
	Built   string
	Config  string
}

type windowState struct {
	application     fyne.App
	window          fyne.Window
	lang            language
	configPath      *widget.Entry
	configText      *widget.Entry
	directory       *widget.Select
	mode            *widget.Select
	runStatus       *widget.Label
	auditDir        *widget.Entry
	auditFrom       *widget.Entry
	auditTo         *widget.Entry
	auditFilter     *widget.Entry
	auditList       *widget.List
	auditDetail     *widget.Entry
	auditRecords    []auditlog.Record
	serviceName     *widget.Entry
	serviceUser     *widget.Entry
	serviceGroup    *widget.Entry
	serviceState    *widget.Label
	service         *service.Manager
	cliPath         string
	version         string
	runMu           sync.Mutex
	runCancel       context.CancelFunc
	runDone         chan error
	runContinuous   bool
	configFields    map[string]*configField
	configSection   *widget.Select
	configSearch    *widget.Entry
	configDirectory *widget.Select
	configBody      *fyne.Container
	configDirty     *widget.Label
	configBaseline  string
}

func Show(application fyne.App, options Options) {
	window := application.NewWindow(translate(languagePreference(application), "Directory Cleaner"))
	window.Resize(fyne.NewSize(1000, 720))
	state := newWindowState(application, window, options)
	if options.Config != "" {
		state.configPath.SetText(options.Config)
		if data, err := os.ReadFile(options.Config); err == nil {
			if _, err := config.Parse(data); err == nil {
				state.configText.SetText(string(data))
				state.loadConfigFields()
				state.configBaseline = string(data)
				state.markConfigClean()
			}
		}
	}
	state.syncAuditDirectory()
	window.SetContent(state.content())
	window.ShowAndRun()
}

func newWindowState(application fyne.App, window fyne.Window, options Options) *windowState {
	configPath := widget.NewEntry()
	configPath.SetText("directory-cleaner.yaml")
	configText := widget.NewMultiLineEntry()
	configText.Wrapping = fyne.TextWrapOff
	configText.SetText(defaultConfig())
	selectedLanguage := languagePreference(application)
	mode := widget.NewSelect([]string{translate(selectedLanguage, "Use configuration"), translate(selectedLanguage, "Force preview"), translate(selectedLanguage, "Delete files")}, nil)
	mode.SetSelected(translate(selectedLanguage, "Use configuration"))
	runStatus := widget.NewLabel(translate(selectedLanguage, "Ready"))
	auditDir := widget.NewEntry()
	auditFrom := widget.NewEntry()
	auditFrom.SetPlaceHolder(translate(selectedLanguage, "From (RFC3339, optional)"))
	auditTo := widget.NewEntry()
	auditTo.SetPlaceHolder(translate(selectedLanguage, "To (RFC3339, optional)"))
	auditFilter := widget.NewEntry()
	auditFilter.SetPlaceHolder(translate(selectedLanguage, "Directory or action"))
	auditDetail := widget.NewMultiLineEntry()
	auditDetail.Wrapping = fyne.TextWrapOff
	serviceName := widget.NewEntry()
	serviceName.SetText("DirectoryCleaner")
	serviceUser := widget.NewEntry()
	serviceGroup := widget.NewEntry()
	serviceUser.SetText("directory-cleaner")
	serviceGroup.SetText("directory-cleaner")
	if runtime.GOOS == "windows" {
		serviceUser.Disable()
		serviceGroup.Disable()
	}
	executable, _ := os.Executable()
	root := filepath.Dir(executable)
	cliName := "dircleaner"
	if runtime.GOOS == "windows" {
		cliName += ".exe"
	}
	return &windowState{
		application: application, window: window, lang: languagePreference(application), configPath: configPath, configText: configText, directory: widget.NewSelect(nil, nil), mode: mode, runStatus: runStatus,
		auditDir: auditDir, auditFrom: auditFrom, auditTo: auditTo, auditFilter: auditFilter,
		auditDetail: auditDetail, serviceName: serviceName, serviceUser: serviceUser,
		serviceGroup: serviceGroup, serviceState: widget.NewLabel(translate(selectedLanguage, "Unknown")), service: service.NewManager(),
		cliPath: filepath.Join(root, cliName), version: options.Version + " (" + options.Commit + ", " + options.Built + ")",
	}
}

func (s *windowState) t(text string) string { return translate(s.lang, text) }

func (s *windowState) setLanguage(lang language) {
	if lang != languageChinese {
		lang = languageEnglish
	}
	s.lang = lang
	s.application.Preferences().SetString("language", string(lang))
	mode := "Use configuration"
	if strings.Contains(s.mode.Selected, "preview") || strings.Contains(s.mode.Selected, "预演") {
		mode = "Force preview"
	}
	if strings.Contains(s.mode.Selected, "Delete") || strings.Contains(s.mode.Selected, "删除") {
		mode = "Delete files"
	}
	s.mode.SetOptions([]string{s.t("Use configuration"), s.t("Force preview"), s.t("Delete files")})
	s.mode.SetSelected(s.t(mode))
	s.auditFrom.SetPlaceHolder(s.t("From (RFC3339, optional)"))
	s.auditTo.SetPlaceHolder(s.t("To (RFC3339, optional)"))
	s.auditFilter.SetPlaceHolder(s.t("Directory or action"))
	if s.configSection != nil {
		selected := s.configSection.Selected
		for _, section := range []string{"Directories & capacity", "Cleanup rules", "Audit logs"} {
			if selected == translate(languageEnglish, section) || selected == translate(languageChinese, section) {
				selected = s.t(section)
			}
		}
		s.configSection.SetOptions([]string{s.t("Directories & capacity"), s.t("Cleanup rules"), s.t("Audit logs")})
		s.configSection.SetSelected(selected)
		s.configSearch.SetPlaceHolder(s.t("Search settings"))
	}
	s.window.SetTitle(s.t("Directory Cleaner"))
	s.window.SetContent(s.content())
}

func (s *windowState) content() fyne.CanvasObject {
	tabs := container.NewAppTabs(
		container.NewTabItem(s.t("Configuration"), s.configurationTab()),
		container.NewTabItem(s.t("Run"), s.runTab()),
		container.NewTabItem(s.t("Audit"), s.auditTab()),
		container.NewTabItem(s.t("Service"), s.serviceTab()),
	)
	tabs.SetTabLocation(container.TabLocationTop)
	return container.NewBorder(nil, widget.NewLabel(s.t("Directory Cleaner")+"  ·  "+s.version), nil, nil, tabs)
}

func (s *windowState) legacyConfigurationTab() fyne.CanvasObject {
	open := widget.NewButton(s.t("Open"), func() {
		dialog.ShowFileOpen(func(reader fyne.URIReadCloser, err error) {
			if err != nil {
				s.showError("Open configuration", err)
				return
			}
			if reader == nil {
				return
			}
			defer reader.Close()
			data, err := os.ReadFile(reader.URI().Path())
			if err != nil {
				s.showError("Open configuration", err)
				return
			}
			if _, err := config.Parse(data); err != nil {
				s.showError("Invalid configuration", err)
				return
			}
			s.configPath.SetText(reader.URI().Path())
			s.configText.SetText(string(data))
			s.syncDirectories()
			s.syncAuditDirectory()
		}, s.window)
	})
	create := widget.NewButton(s.t("New"), func() {
		s.configPath.SetText("directory-cleaner.yaml")
		s.configText.SetText(defaultConfig())
		s.syncDirectories()
	})
	chooseFolder := widget.NewButton(s.t("Choose directory path"), s.chooseDirectory)
	validate := widget.NewButton(s.t("Validate"), func() {
		if _, err := config.Parse([]byte(s.configText.Text)); err != nil {
			s.showError("Invalid configuration", err)
			return
		}
		dialog.ShowInformation(s.t("Configuration"), s.t("Configuration is valid."), s.window)
	})
	save := widget.NewButton(s.t("Save"), s.saveConfig)
	pathForm := container.NewBorder(nil, nil, widget.NewLabel(s.t("Config file")), nil, s.configPath)
	toolbar := container.NewHBox(open, create, s.directory, chooseFolder, validate, save)
	return container.NewBorder(container.NewVBox(pathForm, toolbar), nil, nil, nil, s.configText)
}

func (s *windowState) chooseDirectory() {
	parsed, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		s.showError("Invalid configuration", err)
		return
	}
	index := -1
	for i, dir := range parsed.Directories {
		name := dir.Name
		if name == "" {
			name = fmt.Sprintf("directory-%d", i+1)
		}
		if name == s.directory.Selected {
			index = i
			break
		}
	}
	if index < 0 {
		s.showError("Configuration", fmt.Errorf("select a directory entry first"))
		return
	}
	dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			s.showError("Choose directory", err)
			return
		}
		if uri == nil {
			return
		}
		data, err := config.SetDirectoryPath([]byte(s.configText.Text), index, uri.Path())
		if err != nil {
			s.showError("Update configuration", err)
			return
		}
		if _, err := config.Parse(data); err != nil {
			s.showError("Update configuration", err)
			return
		}
		s.configText.SetText(string(data))
		s.syncDirectories()
	}, s.window)
}

func (s *windowState) syncDirectories() {
	parsed, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		s.directory.SetOptions([]string{})
		return
	}
	names := make([]string, 0, len(parsed.Directories))
	for i, dir := range parsed.Directories {
		name := dir.Name
		if name == "" {
			name = fmt.Sprintf("directory-%d", i+1)
		}
		names = append(names, name)
	}
	s.directory.SetOptions(names)
	if len(names) == 0 {
		return
	}
	selected := s.directory.Selected
	for _, name := range names {
		if name == selected {
			return
		}
	}
	s.directory.SetSelected(names[0])
}

func (s *windowState) saveConfig() {
	data := []byte(s.configText.Text)
	if _, err := config.Parse(data); err != nil {
		s.showError("Invalid configuration", err)
		return
	}
	path := strings.TrimSpace(s.configPath.Text)
	if path == "" {
		s.showError("Save configuration", fmt.Errorf("enter a configuration file path"))
		return
	}
	s.saveParsed(path, data)
}

func (s *windowState) saveParsed(path string, data []byte) {
	wasContinuous := s.isContinuous()
	go func() {
		if err := s.stopAndWait(); err != nil {
			fyne.Do(func() { s.showError("Stop current run", err) })
			return
		}
		if err := config.SaveBytes(path, data); err != nil {
			fyne.Do(func() { s.showError("Save configuration", err) })
			return
		}
		fyne.Do(func() {
			s.runStatus.SetText(s.t("Configuration saved"))
			s.markConfigClean()
			s.configBaseline = string(data)
			s.syncAuditDirectory()
			if wasContinuous {
				s.startRun(false)
			}
		})
	}()
}

func (s *windowState) runTab() fyne.CanvasObject {
	runOnce := widget.NewButton(s.t("Scan once"), func() { s.confirmAndRun(true) })
	start := widget.NewButton(s.t("Start continuous"), func() { s.confirmAndRun(false) })
	stop := widget.NewButton(s.t("Stop"), func() {
		go func() {
			if err := s.stopAndWait(); err != nil {
				fyne.Do(func() { s.showError("Stop", err) })
				return
			}
			fyne.Do(func() { s.runStatus.SetText(s.t("Stopped and audit log flushed")) })
		}()
	})
	return container.NewVBox(widget.NewLabel(s.t("Mode")), s.mode, container.NewHBox(runOnce, start, stop), s.runStatus)
}

func (s *windowState) confirmAndRun(once bool) {
	parsed, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		s.showError("Invalid configuration", err)
		return
	}
	paths, err := destructivePaths(parsed, s.mode.Selected)
	if err != nil {
		s.showError("Invalid configuration", err)
		return
	}
	if len(paths) > 0 {
		message := s.t("This will permanently delete eligible files in these directories:\n\n") + strings.Join(paths, "\n")
		dialog.ShowConfirm(s.t("Confirm file deletion"), message, func(ok bool) {
			if ok {
				s.startRun(once)
			}
		}, s.window)
		return
	}
	s.startRun(once)
}

func (s *windowState) startRun(once bool) {
	if err := s.stopAndWait(); err != nil {
		s.showError("Stop previous run", err)
		return
	}
	parsed, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		s.showError("Invalid configuration", err)
		return
	}
	resolved, err := config.Resolve(parsed)
	if err != nil {
		s.showError("Invalid configuration", err)
		return
	}
	override := modeOverride(s.mode.Selected)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	s.runMu.Lock()
	s.runCancel, s.runDone, s.runContinuous = cancel, done, !once
	s.runMu.Unlock()
	s.runStatus.SetText(map[bool]string{true: "Scanning once...", false: "Continuous scanning..."}[once])
	go func() {
		err := cleanerapp.Run(ctx, resolved, once, override)
		done <- err
		cancel()
		fyne.Do(func() {
			s.runMu.Lock()
			if s.runDone == done {
				s.runCancel, s.runDone, s.runContinuous = nil, nil, false
			}
			s.runMu.Unlock()
			if err != nil {
				s.runStatus.SetText(s.t("Stopped with error: ") + err.Error())
			} else if once {
				s.runStatus.SetText(s.t("Scan complete. Audit log flushed."))
				s.refreshAudit()
			} else {
				s.runStatus.SetText(s.t("Stopped. Audit log flushed."))
			}
		})
	}()
}

func modeOverride(mode string) *bool {
	switch mode {
	case "Force preview", "强制预演":
		value := true
		return &value
	case "Delete files", "删除文件":
		value := false
		return &value
	default:
		return nil
	}
}

func destructivePaths(raw config.Config, mode string) ([]string, error) {
	if mode == "Force preview" || mode == "强制预演" {
		return nil, nil
	}
	resolved, err := config.Resolve(raw)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, dir := range resolved.Directories {
		if mode == "Delete files" || mode == "删除文件" || (mode == "Use configuration" || mode == "使用配置文件") && !dir.DryRun {
			paths = append(paths, dir.Path)
		}
	}
	return paths, nil
}

func (s *windowState) stopAndWait() error {
	s.runMu.Lock()
	cancel, done := s.runCancel, s.runDone
	s.runMu.Unlock()
	if cancel == nil || done == nil {
		return nil
	}
	cancel()
	return <-done
}

func (s *windowState) isContinuous() bool {
	s.runMu.Lock()
	defer s.runMu.Unlock()
	return s.runContinuous
}

func (s *windowState) auditTab() fyne.CanvasObject {
	s.auditList = widget.NewList(
		func() int { return len(s.filteredAudit()) },
		func() fyne.CanvasObject { return widget.NewLabel(s.t("Time · Directory · Action")) },
		func(index widget.ListItemID, item fyne.CanvasObject) {
			records := s.filteredAudit()
			if index >= len(records) {
				return
			}
			record := records[len(records)-1-int(index)]
			item.(*widget.Label).SetText(fmt.Sprintf("%s  %s  %s", record.Time.Format(time.RFC3339), record.Directory, record.Action))
		},
	)
	s.auditList.OnSelected = func(index widget.ListItemID) {
		records := s.filteredAudit()
		if index < len(records) {
			s.auditDetail.SetText(records[len(records)-1-int(index)].Raw)
		}
	}
	refresh := widget.NewButton(s.t("Refresh"), s.refreshAudit)
	browse := widget.NewButton(s.t("Choose log folder"), func() {
		dialog.ShowFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil {
				s.showError("Choose audit folder", err)
				return
			}
			if uri != nil {
				s.auditDir.SetText(uri.Path())
				s.refreshAudit()
			}
		}, s.window)
	})
	applyFilter := widget.NewButton(s.t("Filter"), s.applyAuditFilter)
	filters := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel(s.t("Audit folder")), nil, container.NewBorder(nil, nil, nil, browse, s.auditDir)),
		container.NewGridWithColumns(2,
			container.NewBorder(nil, nil, widget.NewLabel(s.t("Directory or action")), nil, s.auditFilter),
			container.NewHBox(s.auditFrom, s.auditTo, applyFilter, refresh),
		),
	)
	left := container.NewBorder(filters, nil, nil, nil, s.auditList)
	right := container.NewBorder(widget.NewLabel(s.t("Raw event")), nil, nil, nil, s.auditDetail)
	return container.NewHSplit(left, right)
}

func (s *windowState) filteredAudit() []auditlog.Record {
	var from, to time.Time
	if s.auditFrom.Text != "" {
		from, _ = time.Parse(time.RFC3339, s.auditFrom.Text)
	}
	if s.auditTo.Text != "" {
		to, _ = time.Parse(time.RFC3339, s.auditTo.Text)
	}
	return auditlog.Filter(s.auditRecords, s.auditFilter.Text, from, to)
}

func (s *windowState) refreshAudit() {
	dir := strings.TrimSpace(s.auditDir.Text)
	if dir == "" {
		dir = "logs"
	}
	records, failures := auditlog.Read(dir)
	s.auditRecords = records
	if s.auditList != nil {
		s.auditList.Refresh()
	}
	if len(failures) != 0 {
		s.showError("Audit log read errors", fmt.Errorf("%s", strings.Join(errorStrings(failures), "\n")))
	}
}

func (s *windowState) applyAuditFilter() {
	for _, value := range []string{s.auditFrom.Text, s.auditTo.Text} {
		if value != "" {
			if _, err := time.Parse(time.RFC3339, value); err != nil {
				s.showError("Audit filter", fmt.Errorf("time filters must use RFC3339, for example 2026-01-02T15:04:05Z"))
				return
			}
		}
	}
	s.auditList.Refresh()
}

func (s *windowState) serviceTab() fyne.CanvasObject {
	status := widget.NewButton(s.t("Refresh status"), func() {
		go func() {
			output, err := s.service.Status(context.Background(), s.serviceName.Text)
			fyne.Do(func() {
				if err != nil {
					s.serviceState.SetText(err.Error())
				} else {
					s.serviceState.SetText(output)
				}
			})
		}()
	})
	actionButton := func(label string, action service.Action) *widget.Button {
		return widget.NewButton(s.t(label), func() { s.performService(action) })
	}
	buttons := container.NewHBox(
		actionButton("Install", service.Install), actionButton("Start", service.Start),
		actionButton("Stop", service.Stop), actionButton("Restart", service.Restart),
		actionButton("Uninstall", service.Uninstall), status,
	)
	form := widget.NewForm(
		widget.NewFormItem(s.t("Service name"), s.serviceName),
		widget.NewFormItem(s.t("Linux user"), s.serviceUser),
		widget.NewFormItem(s.t("Linux group"), s.serviceGroup),
	)
	return container.NewVBox(widget.NewLabel(s.t("Windows uses NSSM. Linux uses systemd.")), form, buttons, s.serviceState)
}

func (s *windowState) performService(action service.Action) {
	if action == service.Uninstall || action == service.Install {
		message := "Install and start the Directory Cleaner service?"
		if action == service.Uninstall {
			message = "Stop and remove the service registration? Configuration and data will remain."
		}
		dialog.ShowConfirm(s.t("Confirm service change"), s.t(message), func(ok bool) {
			if ok {
				s.runServiceAction(action)
			}
		}, s.window)
		return
	}
	s.runServiceAction(action)
}

func (s *windowState) runServiceAction(action service.Action) {
	options, err := s.serviceOptions()
	if err != nil {
		s.showError("Service", err)
		return
	}
	s.serviceState.SetText(s.t("Working..."))
	go func() {
		err := service.Execute(context.Background(), action, options)
		fyne.Do(func() {
			if err != nil {
				s.serviceState.SetText(err.Error())
			} else {
				s.serviceState.SetText(s.t("Service action completed"))
			}
		})
	}()
}

func (s *windowState) serviceOptions() (service.Options, error) {
	parsed, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		return service.Options{}, err
	}
	resolved, err := config.Resolve(parsed)
	if err != nil {
		return service.Options{}, err
	}
	root := filepath.Dir(s.cliPath)
	options := service.Options{
		Name: strings.TrimSpace(s.serviceName.Text), Root: root, Executable: s.cliPath,
		Config: strings.TrimSpace(s.configPath.Text), User: strings.TrimSpace(s.serviceUser.Text), Group: strings.TrimSpace(s.serviceGroup.Text),
	}
	if options.Config == "" {
		return service.Options{}, fmt.Errorf("save or select a configuration file first")
	}
	if runtime.GOOS == "linux" {
		if !filepath.IsAbs(options.Config) {
			options.Config, err = filepath.Abs(options.Config)
			if err != nil {
				return service.Options{}, err
			}
		}
		paths := []string{resolved.AuditLogDir}
		for _, dir := range resolved.Directories {
			paths = append(paths, dir.Path)
		}
		for _, path := range paths {
			if !filepath.IsAbs(path) {
				path, err = filepath.Abs(path)
				if err != nil {
					return service.Options{}, err
				}
			}
			options.WritePaths = append(options.WritePaths, path)
		}
	}
	return options, nil
}

func (s *windowState) syncAuditDirectory() {
	parsed, err := config.Parse([]byte(s.configText.Text))
	if err != nil {
		return
	}
	resolved, err := config.Resolve(parsed)
	if err == nil {
		s.auditDir.SetText(resolved.AuditLogDir)
	}
}

func (s *windowState) showError(title string, err error) {
	dialog.ShowError(fmt.Errorf("%s: %w", s.t(title), err), s.window)
}

func defaultConfig() string {
	return "version: 1\ndefaults:\n  scan_interval: 5m\n  stable_for: 2m\n  min_age: 10m\n  max_workers: 1\n  dry_run: true\n  audit_log_dir: logs\n  audit_log_max_bytes: 10MB\ndirectories:\n  - name: data\n    path: .\n    trigger_bytes: 100GB\n    target_bytes: 80GB\n"
}

func errorStrings(failures []error) []string {
	result := make([]string, len(failures))
	for i, err := range failures {
		result[i] = err.Error()
	}
	return result
}
