//go:build !darwin && !linux

package cli

func platformParentPID(int) (int, error) { return 0, errAncestryUnsupported }

func platformProcessBirth(int) uint64 { return 0 }
func localBootID() string             { return "" }
