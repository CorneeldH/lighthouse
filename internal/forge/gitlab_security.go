package forge

import "context"

// Security is not supported on GitLab.
func (g *GitLab) Security(context.Context) (SecurityState, error) {
	return SecurityState{}, ErrNotSupported
}

// EnableSecurity is not supported on GitLab.
func (g *GitLab) EnableSecurity(context.Context, SecurityRequest) error {
	return ErrNotSupported
}
