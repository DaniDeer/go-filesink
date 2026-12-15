//go:build !windows

package filesink

func (f *ownedActiveFile) Truncate(size int64) error {
	return f.File.Truncate(size)
}
