// Package weakening finds changes that weaken a repository's safety net:
// deleted tests, added skips, loosened lint or complexity configuration and
// inline suppressions. This file set holds the building blocks: the file
// classification and the diff parser; the analysis builds on both.
package weakening
