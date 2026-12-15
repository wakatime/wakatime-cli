//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package ai

import (
	"fmt"
	"time"

	"golang.org/x/sys/unix"
)

// Include the file identity and change time: a replacement can preserve
// both size and mtime, and an in-place rewrite can restore mtime.
func codeBuddySnapshot(path string) checkpointSource {
	var stat unix.Stat_t
	if err := unix.Stat(path, &stat); err != nil || stat.Ino == 0 {
		return checkpointSource{}
	}

	return checkpointSource{
		Size:     stat.Size,
		Modified: time.Unix(stat.Mtim.Unix()),
		Identity: fmt.Sprintf("%d:%d", stat.Dev, stat.Ino),
		Changed:  stat.Ctim.Nano(),
	}
}
