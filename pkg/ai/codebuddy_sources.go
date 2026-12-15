package ai

import (
	"context"
	"maps"

	"github.com/wakatime/wakatime-cli/pkg/log"
)

func (g CodeBuddyCode) parseSources(ctx context.Context, files []codeBuddyCodeTranscript) (Heartbeats, error) {
	var (
		result  Heartbeats
		origins []string
	)

	snapshots, err := g.sourceSnapshots(ctx, files)
	if err != nil {
		return nil, err
	}

	updates := make(map[string]checkpointSource)

	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		snapshot := snapshots[file.path]
		if g.checkpoint != nil && snapshot.Identity != "" {
			old := g.checkpoint.Sources[file.path]
			if snapshot.Identity == old.Identity && snapshot.Changed == old.Changed &&
				snapshot.Size == old.Size && snapshot.Modified.Equal(old.Modified) {
				continue
			}
		}

		values, err := genericAIJSONLines(ctx, g.Name(), file.path)
		if err != nil {
			log.Extract(ctx).Warnf("failed parsing %s transcript %q: %s", g.Name(), file.path, err)
			continue
		}

		hh := g.parseTranscript(ctx, file, values)
		result = append(result, hh...)

		if g.checkpoint != nil {
			updates[file.path] = snapshot

			origin := firstNonEmptyString(snapshot.Origin, snapshot.Identity)
			for range hh {
				origins = append(origins, origin)
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if g.checkpoint != nil {
		g.checkpoint.origins = origins
		if g.checkpoint.Sources == nil {
			g.checkpoint.Sources = updates
		} else {
			maps.Copy(g.checkpoint.Sources, updates)
		}
	}

	return result, nil
}

// Snapshot before reading so concurrent appends trigger a retry. A rename
// keeps its physical file ID. An atomic replacement inherits the original
// boundary only if the old file hasn't moved elsewhere (log rotation).
func (g CodeBuddyCode) sourceSnapshots(
	ctx context.Context, files []codeBuddyCodeTranscript,
) (map[string]checkpointSource, error) {
	if g.checkpoint == nil {
		return nil, nil
	}

	snapshots := make(map[string]checkpointSource, len(files))

	present := make(map[string]bool, len(files))
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		snapshot := codeBuddySnapshot(file.path)
		snapshots[file.path] = snapshot
		present[snapshot.Identity] = true
	}

	// An existing ID wins over a previous occupant of the same path.
	prior := make(map[string]string, len(g.checkpoint.Sources))
	for _, old := range g.checkpoint.Sources {
		if old.Identity != "" {
			prior[old.Identity] = firstNonEmptyString(old.Origin, old.Identity)
		}
	}

	for path, snapshot := range snapshots {
		origin := prior[snapshot.Identity]
		if old := g.checkpoint.Sources[path]; origin == "" && !present[old.Identity] {
			origin = prior[old.Identity]
		}

		if origin != "" && origin != snapshot.Identity {
			snapshot.Origin = origin
			snapshots[path] = snapshot
		}
	}

	return snapshots, nil
}
