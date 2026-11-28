// Package version is the supaverse version written into every bundle. It is
// a constant, not `git describe`, because a bundle is identified by (seed,
// version, fidelity map) and must be byte-identical for the same three; a
// dirty-tree suffix would break that. Bump it when generation changes.
package version

const Version = "0.5.0"
