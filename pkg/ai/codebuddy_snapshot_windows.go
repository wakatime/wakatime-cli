package ai

import (
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

func codeBuddySnapshot(path string) checkpointSource {
	//nolint:gosec // Path discovered in the CodeBuddy transcript directory.
	file, err := os.Open(path)
	if err != nil {
		return checkpointSource{}
	}
	defer file.Close() // nolint:errcheck,gosec

	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &info); err != nil ||
		(info.FileIndexHigh == 0 && info.FileIndexLow == 0) {
		return checkpointSource{}
	}

	return checkpointSource{
		Size:     int64(info.FileSizeHigh)<<32 | int64(info.FileSizeLow),
		Modified: time.Unix(0, info.LastWriteTime.Nanoseconds()),
		Identity: fmt.Sprintf("%d:%d:%d:%d", info.VolumeSerialNumber, info.FileIndexHigh,
			info.FileIndexLow, info.CreationTime.Nanoseconds()),
	}
}
