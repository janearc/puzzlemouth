//go:build !darwin && !windows && !linux

package accessibility

// PZM_ASSISTIVE_OUTPUT supplies an explicit preference on other systems.
func Active() bool { return false }
