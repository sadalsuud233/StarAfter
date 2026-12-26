//go:build !windows

package custody

func plainVolumePath(string) bool { return false }
