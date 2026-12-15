//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !dragonfly && !windows

package ai

// Without a stable file identity, read the transcript on every sync.
func codeBuddySnapshot(_ string) checkpointSource { return checkpointSource{} }
