package auditlog

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Record struct {
	Time      time.Time
	Directory string
	Action    string
	DryRun    bool
	Raw       string
	Source    string
	Line      int
}

func Read(dir string) ([]Record, []error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		return nil, []error{err}
	}
	sort.Strings(files)
	var records []Record
	var failures []error
	for _, path := range files {
		file, err := os.Open(path)
		if err != nil {
			failures = append(failures, fmt.Errorf("open %s: %w", path, err))
			continue
		}
		scanner := bufio.NewScanner(file)
		scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
		line := 0
		for scanner.Scan() {
			line++
			var fields struct {
				Time      time.Time `json:"time"`
				Directory string    `json:"directory"`
				Action    string    `json:"action"`
				DryRun    bool      `json:"dry_run"`
			}
			if err := json.Unmarshal(scanner.Bytes(), &fields); err != nil {
				failures = append(failures, fmt.Errorf("%s:%d: %w", path, line, err))
				continue
			}
			records = append(records, Record{Time: fields.Time, Directory: fields.Directory, Action: fields.Action, DryRun: fields.DryRun, Raw: scanner.Text(), Source: path, Line: line})
		}
		if err := scanner.Err(); err != nil {
			failures = append(failures, fmt.Errorf("read %s: %w", path, err))
		}
		if err := file.Close(); err != nil {
			failures = append(failures, fmt.Errorf("close %s: %w", path, err))
		}
	}
	sort.SliceStable(records, func(i, j int) bool { return records[i].Time.Before(records[j].Time) })
	return records, failures
}

func Filter(records []Record, directoryOrAction string, from, to time.Time) []Record {
	needle := strings.ToLower(strings.TrimSpace(directoryOrAction))
	filtered := make([]Record, 0, len(records))
	for _, record := range records {
		if needle != "" && !strings.Contains(strings.ToLower(record.Directory+" "+record.Action), needle) {
			continue
		}
		if !from.IsZero() && record.Time.Before(from) || !to.IsZero() && record.Time.After(to) {
			continue
		}
		filtered = append(filtered, record)
	}
	return filtered
}
