package forge

import (
	"context"
	"errors"
	"testing"
)

func TestGitLabSecurityNotSupported(t *testing.T) {
	_, g := glClient(t)
	if _, err := g.Security(context.Background()); !errors.Is(err, ErrNotSupported) {
		t.Errorf("Security err = %v, want ErrNotSupported", err)
	}
	if err := g.EnableSecurity(context.Background(), SecurityRequest{Feature: FeatureAlerts}); !errors.Is(err, ErrNotSupported) {
		t.Errorf("EnableSecurity err = %v, want ErrNotSupported", err)
	}
}
