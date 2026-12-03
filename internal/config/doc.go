package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Edit is a single scalar change addressed by a dotted path.
// Paths are either "defaults.<key>" or "directories[<name>].<key>".
// An empty Value removes the key so the field falls back to inheritance.
type Edit struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

// Doc is a comment-preserving view of a configuration file.
type Doc struct {
	Path string
	root *yaml.Node
}

// TemplateYAML is the configuration written for a brand new file.
const TemplateYAML = `# Directory Cleaner configuration
# 相对路径以程序工作目录为基准；先用 -once -dry-run 验证再开启真实删除。
version: 1

defaults:
  # 连续运行时的扫描周期（例如 30s、5m、1h）
  scan_interval: 1h
  # 删除前的稳定性观察时间
  stable_for: 10s
  # 文件最小年龄
  min_age: 24h
  max_workers: 4
  # 预演模式：true 只记录计划，不真正删除
  dry_run: true
  audit_log_dir: logs
  audit_log_max_bytes: 10MB

directories:
  - name: data
    path: .
    trigger_bytes: 100GB
    target_bytes: 80GB
`

var defaultKeys = map[string]bool{
	"scan_interval": true, "stable_for": true, "min_age": true, "max_workers": true,
	"dry_run": true, "audit_log_dir": true, "audit_log_max_bytes": true,
}

var directoryKeys = map[string]bool{
	"name": true, "path": true, "trigger_bytes": true, "target_bytes": true,
	"scan_interval": true, "stable_for": true, "min_age": true, "max_workers": true,
	"dry_run": true,
}

// LoadDoc reads a configuration file while keeping its comments and unknown keys.
func LoadDoc(path string) (*Doc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseDoc(path, data)
}

// ParseDoc parses raw YAML into an editable document.
func ParseDoc(path string, data []byte) (*Doc, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if root.Kind != yaml.DocumentNode || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("config must be a YAML mapping")
	}
	return &Doc{Path: path, root: &root}, nil
}

// NewDoc creates an in-memory document from the built-in template.
func NewDoc(path string) (*Doc, error) {
	return ParseDoc(path, []byte(TemplateYAML))
}

// Bytes serializes the document, keeping comments and unknown keys intact.
func (d *Doc) Bytes() ([]byte, error) {
	data, err := yaml.Marshal(d.root)
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return data, nil
}

// Config decodes the document into the typed config without validating it.
func (d *Doc) Config() (Config, error) {
	data, err := d.Bytes()
	if err != nil {
		return Config{}, err
	}
	var raw Config
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return raw, nil
}

// Resolved decodes and fully validates the document.
func (d *Doc) Resolved() (ResolvedConfig, error) {
	data, err := d.Bytes()
	if err != nil {
		return ResolvedConfig{}, err
	}
	return LoadBytes(data)
}

// Apply patches scalar values in place. Unknown paths or keys are rejected.
func (d *Doc) Apply(edits []Edit) error {
	for _, edit := range edits {
		if err := d.apply(edit); err != nil {
			return err
		}
	}
	return nil
}

func (d *Doc) apply(edit Edit) error {
	section, name, key, err := splitEditPath(edit.Path)
	if err != nil {
		return err
	}
	switch section {
	case "defaults":
		if !defaultKeys[key] {
			return fmt.Errorf("unknown defaults key %q", key)
		}
		mapping, err := d.ensureMapping(d.mapping(), "defaults")
		if err != nil {
			return err
		}
		return setOrDelete(mapping, key, edit.Value)
	case "directories":
		entry, err := d.directoryEntry(name)
		if err != nil {
			return err
		}
		if !directoryKeys[key] {
			return fmt.Errorf("unknown directory key %q", key)
		}
		if key == "name" && strings.TrimSpace(edit.Value) == "" {
			return fmt.Errorf("directory name is required")
		}
		return setOrDelete(entry, key, edit.Value)
	default:
		return fmt.Errorf("unknown config section %q", section)
	}
}

// AddDirectory appends a directory entry and returns its effective name.
func (d *Doc) AddDirectory(dir Directory) (string, error) {
	directories, err := d.ensureSequence(d.mapping(), "directories")
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(dir.Name)
	if name == "" {
		name = fmt.Sprintf("directory-%d", len(directories.Content)+1)
	}
	for i, entry := range directories.Content {
		existing := effectiveName(entry, i)
		if existing == name {
			return "", fmt.Errorf("duplicate directory name %q", name)
		}
	}
	entry := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	appendScalar(entry, "name", name, "!!str")
	appendScalar(entry, "path", dir.Path, "!!str")
	if dir.TriggerBytes != 0 {
		appendScalar(entry, "trigger_bytes", ByteSize(dir.TriggerBytes).String(), "!!str")
	}
	if dir.TargetBytes != 0 {
		appendScalar(entry, "target_bytes", ByteSize(dir.TargetBytes).String(), "!!str")
	}
	for _, optional := range []struct {
		key   string
		value string
	}{
		{"scan_interval", dir.ScanInterval},
		{"stable_for", dir.StableFor},
		{"min_age", dir.MinAge},
	} {
		if strings.TrimSpace(optional.value) != "" {
			appendScalar(entry, optional.key, optional.value, "!!str")
		}
	}
	if dir.MaxWorkers != 0 {
		appendScalar(entry, "max_workers", strconv.Itoa(dir.MaxWorkers), "!!int")
	}
	if dir.DryRun != nil {
		appendScalar(entry, "dry_run", strconv.FormatBool(*dir.DryRun), "!!bool")
	}
	directories.Content = append(directories.Content, entry)
	return name, nil
}

// RemoveDirectory deletes a directory entry by effective name.
func (d *Doc) RemoveDirectory(name string) error {
	directories := d.mappingGet(d.mapping(), "directories")
	if directories == nil || directories.Kind != yaml.SequenceNode {
		return fmt.Errorf("config has no directories")
	}
	for i, entry := range directories.Content {
		if effectiveName(entry, i) == name {
			directories.Content = append(directories.Content[:i], directories.Content[i+1:]...)
			return nil
		}
	}
	return fmt.Errorf("directory %q not found", name)
}

// RenameDirectory changes the name key of an existing entry.
func (d *Doc) RenameDirectory(oldName, newName string) error {
	directories := d.mappingGet(d.mapping(), "directories")
	if directories == nil || directories.Kind != yaml.SequenceNode {
		return fmt.Errorf("config has no directories")
	}
	newName = strings.TrimSpace(newName)
	if newName == "" {
		return fmt.Errorf("directory name is required")
	}
	for i, entry := range directories.Content {
		if effectiveName(entry, i) == oldName {
			if err := setOrDelete(entry, "name", newName); err != nil {
				return err
			}
			return nil
		}
	}
	return fmt.Errorf("directory %q not found", oldName)
}

// Save validates and atomically replaces the file.
func (d *Doc) Save() error { return d.SaveAs(d.Path) }

// SaveAs validates and atomically writes the document to path.
func (d *Doc) SaveAs(path string) error {
	data, err := d.Bytes()
	if err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("configuration path is required")
	}
	if err := SaveBytes(path, data); err != nil {
		return err
	}
	d.Path = path
	return nil
}

func (d *Doc) mapping() *yaml.Node { return d.root.Content[0] }

func (d *Doc) mappingGet(mapping *yaml.Node, key string) *yaml.Node {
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

func (d *Doc) ensureMapping(parent *yaml.Node, key string) (*yaml.Node, error) {
	if existing := d.mappingGet(parent, key); existing != nil {
		if existing.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s must be a mapping", key)
		}
		return existing, nil
	}
	value := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	parent.Content = append(parent.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value)
	return value, nil
}

func (d *Doc) ensureSequence(parent *yaml.Node, key string) (*yaml.Node, error) {
	if existing := d.mappingGet(parent, key); existing != nil {
		if existing.Kind != yaml.SequenceNode {
			return nil, fmt.Errorf("%s must be a list", key)
		}
		return existing, nil
	}
	value := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	parent.Content = append(parent.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value)
	return value, nil
}

func (d *Doc) directoryEntry(name string) (*yaml.Node, error) {
	directories := d.mappingGet(d.mapping(), "directories")
	if directories == nil || directories.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("config has no directories")
	}
	for i, entry := range directories.Content {
		if entry.Kind != yaml.MappingNode {
			continue
		}
		if effectiveName(entry, i) == name {
			return entry, nil
		}
	}
	return nil, fmt.Errorf("directory %q not found", name)
}

func effectiveName(entry *yaml.Node, index int) string {
	if entry != nil && entry.Kind == yaml.MappingNode && len(entry.Content) >= 2 {
		for i := 0; i+1 < len(entry.Content); i += 2 {
			if entry.Content[i].Value == "name" {
				if name := entry.Content[i+1].Value; name != "" {
					return name
				}
			}
		}
	}
	return fmt.Sprintf("directory-%d", index+1)
}

func setOrDelete(mapping *yaml.Node, key, value string) error {
	if mapping == nil || mapping.Kind != yaml.MappingNode {
		return fmt.Errorf("cannot edit non-mapping node")
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value != key {
			continue
		}
		if strings.TrimSpace(value) == "" {
			mapping.Content = append(mapping.Content[:i], mapping.Content[i+2:]...)
			return nil
		}
		applyScalar(mapping.Content[i+1], value, scalarTag(key))
		return nil
	}
	if strings.TrimSpace(value) == "" {
		return nil
	}
	appendScalar(mapping, key, value, scalarTag(key))
	return nil
}

func appendScalar(mapping *yaml.Node, key, value, tag string) {
	mapping.Content = append(mapping.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: value, Style: scalarStyle(value)})
}

func applyScalar(node *yaml.Node, value, tag string) {
	node.Kind = yaml.ScalarNode
	node.Tag = tag
	node.Value = value
	node.Style = scalarStyle(value)
}

func scalarStyle(value string) yaml.Style {
	if value == "" || strings.ContainsAny(value, ":#\"'\n\t") ||
		strings.HasPrefix(value, " ") || strings.HasSuffix(value, " ") {
		return yaml.DoubleQuotedStyle
	}
	return 0
}

func scalarTag(key string) string {
	switch key {
	case "dry_run":
		return "!!bool"
	case "max_workers", "version":
		return "!!int"
	default:
		return "!!str"
	}
}

func splitEditPath(path string) (section, name, key string, err error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", "", "", fmt.Errorf("empty edit path")
	}
	if strings.HasPrefix(path, "defaults.") {
		key = strings.TrimPrefix(path, "defaults.")
		if strings.Contains(key, ".") || key == "" {
			return "", "", "", fmt.Errorf("invalid edit path %q", path)
		}
		return "defaults", "", key, nil
	}
	if strings.HasPrefix(path, "directories[") {
		rest := strings.TrimPrefix(path, "directories[")
		end := strings.Index(rest, "]")
		if end <= 0 {
			return "", "", "", fmt.Errorf("invalid edit path %q", path)
		}
		name = rest[:end]
		remainder := rest[end+1:]
		if !strings.HasPrefix(remainder, ".") {
			return "", "", "", fmt.Errorf("invalid edit path %q", path)
		}
		key = strings.TrimPrefix(remainder, ".")
		if key == "" || strings.Contains(key, ".") {
			return "", "", "", fmt.Errorf("invalid edit path %q", path)
		}
		return "directories", name, key, nil
	}
	return "", "", "", fmt.Errorf("invalid edit path %q", path)
}
