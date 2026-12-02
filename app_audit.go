//go:build desktopgui

package main

import (
	"dircleaner/internal/auditlog"
)

// AuditDir reports the folder the audit log reader uses.
func (a *App) AuditDir() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg.AuditLogDir == "" {
		return "logs"
	}
	return a.cfg.AuditLogDir
}

// QueryAudit filters and paginates the JSONL audit files.
func (a *App) QueryAudit(query AuditQuery) (auditlog.Page, error) {
	return auditlog.QueryDir(a.AuditDir(), auditlog.Query{
		Needle:    query.Needle,
		Directory: query.Directory,
		Action:    query.Action,
		From:      query.From,
		To:        query.To,
		Limit:     query.Limit,
		Offset:    query.Offset,
	})
}
