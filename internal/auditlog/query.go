package auditlog

import (
	"sort"
	"time"
)

// Query filters audit records.
type Query struct {
	Needle    string
	Directory string
	Action    string
	From      time.Time
	To        time.Time
	Limit     int
	Offset    int
}

// Row is one audit event prepared for display.
type Row struct {
	Time      time.Time `json:"time"`
	Directory string    `json:"directory"`
	Action    string    `json:"action"`
	DryRun    bool      `json:"dryRun"`
	Raw       string    `json:"raw"`
	Source    string    `json:"source"`
	Line      int       `json:"line"`
}

// Page is a filtered, paginated view of the audit log directory.
type Page struct {
	Rows        []Row    `json:"rows"`
	Total       int      `json:"total"`
	Directories []string `json:"directories"`
	Actions     []string `json:"actions"`
	Errors      []string `json:"errors"`
}

// QueryDir reads the audit directory and applies the filters.
func QueryDir(dir string, query Query) (Page, error) {
	records, failures := Read(dir)
	page := Page{Errors: make([]string, 0, len(failures))}
	for _, failure := range failures {
		page.Errors = append(page.Errors, failure.Error())
	}

	facets := make(map[string]bool)
	actions := make(map[string]bool)
	for _, record := range records {
		if record.Directory != "" {
			facets[record.Directory] = true
		}
		if record.Action != "" {
			actions[record.Action] = true
		}
	}
	for name := range facets {
		page.Directories = append(page.Directories, name)
	}
	for action := range actions {
		page.Actions = append(page.Actions, action)
	}
	sort.Strings(page.Directories)

	filtered := Filter(records, query.Needle, query.From, query.To)
	if query.Directory != "" || query.Action != "" {
		selected := filtered[:0]
		for _, record := range filtered {
			if query.Directory != "" && record.Directory != query.Directory {
				continue
			}
			if query.Action != "" && record.Action != query.Action {
				continue
			}
			selected = append(selected, record)
		}
		filtered = selected
	}
	page.Total = len(filtered)
	if len(filtered) == 0 {
		page.Rows = []Row{}
		return page, nil
	}

	// Newest first.
	ordered := make([]Record, len(filtered))
	for i, record := range filtered {
		ordered[len(filtered)-1-i] = record
	}
	offset := query.Offset
	if offset < 0 {
		offset = 0
	}
	limit := query.Limit
	if limit <= 0 {
		limit = 500
	}
	end := offset + limit
	if end > len(ordered) {
		end = len(ordered)
	}
	if offset > len(ordered) {
		offset = len(ordered)
	}
	rows := make([]Row, 0, end-offset)
	for _, record := range ordered[offset:end] {
		rows = append(rows, Row{
			Time: record.Time, Directory: record.Directory, Action: record.Action,
			DryRun: record.DryRun, Raw: record.Raw, Source: record.Source, Line: record.Line,
		})
	}
	page.Rows = rows
	return page, nil
}
