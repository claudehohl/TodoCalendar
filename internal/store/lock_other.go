//go:build !unix && !windows

package store

// lock does nothing where there is no flock: one instance is up to the user.
func lock(string) (func(), error) { return func() {}, nil }
