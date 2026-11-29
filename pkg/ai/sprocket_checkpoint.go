package ai

import (
	"os"
	"path/filepath"
)

func sprocketSourcesByThread(checkpoint *parserCheckpoint) map[string]map[string]checkpointSource {
	if checkpoint == nil {
		return nil
	}

	threads := make(map[string]map[string]checkpointSource)

	for path, source := range checkpoint.Sources {
		thread := filepath.Dir(filepath.Dir(path))
		if threads[thread] == nil {
			threads[thread] = make(map[string]checkpointSource)
		}

		threads[thread][path] = source
	}

	return threads
}

func sprocketThreadSources(groups ...[]string) map[string]checkpointSource {
	sources := make(map[string]checkpointSource)

	for _, paths := range groups {
		for _, path := range paths {
			info, err := os.Stat(path)
			if os.IsNotExist(err) {
				continue
			}

			if err != nil {
				// Parse without caching when the snapshot is incomplete.
				return nil
			}

			sources[path] = checkpointSource{Size: info.Size(), Modified: info.ModTime()}
		}
	}

	return sources
}
