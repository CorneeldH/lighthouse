---
type: added
---
With the `sensitive-refs` component on, forge writes (`lighthouse forge`, `post-artefact` and the controller's own comments) are checked against the patterns and the name list before a request leaves, and a controller run whose write was refused is returned with the fixed reason `reason_sensitive_refs` (#1170).
