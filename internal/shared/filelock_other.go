//go:build !unix

package shared

// Lock is a no-op on platforms without flock(2).
func (r *RealFS) Lock(_ string) (func() error, error) {
	return func() error { return nil }, nil
}
