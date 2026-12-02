//go:build !windows && !linux

package service

import "context"

// Manager is a placeholder on platforms without service support.
type Manager struct{}

func NewManager() *Manager { return &Manager{} }

func (m *Manager) Status(ctx context.Context, name string) (string, error) {
	return "", ErrUnsupported
}

func (m *Manager) Perform(ctx context.Context, action Action, options Options) error {
	return ErrUnsupported
}

func Execute(ctx context.Context, action Action, options Options) error {
	return ErrUnsupported
}

func RunHelper(ctx context.Context, encoded string) error {
	return ErrUnsupported
}
