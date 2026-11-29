//go:build (!freebsd && !openbsd && !netbsd && !dragonfly) || (freebsd && (amd64 || arm64)) || (openbsd && (amd64 || arm64))

package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/wakatime/wakatime-cli/pkg/heartbeat"
)

func TestAntigravitySQLiteModifiedAfter(t *testing.T) {
	cutoff := time.Date(2026, 9, 20, 10, 0, 0, 0, time.UTC)

	for _, product := range antigravityProductDirs() {
		for _, directory := range []string{"conversations", "implicit"} {
			t.Run(product.appDir+"/"+directory, func(t *testing.T) {
				for _, tc := range []struct {
					name     string
					after    time.Time
					modified time.Time
					wal      bool
					wantRead bool
				}{
					{"historical", cutoff, cutoff.Add(-time.Hour), false, false},
					{"recent", cutoff, cutoff.Add(time.Hour), false, true},
					{"at cutoff", cutoff, cutoff, false, true},
					{"no cutoff", time.Time{}, cutoff.Add(-time.Hour), false, true},
					{"recent WAL", cutoff, cutoff.Add(-time.Hour), true, true},
				} {
					t.Run(tc.name, func(t *testing.T) {
						home := updateTestHome(t)
						path := filepath.Join(home, ".gemini", product.appDir, directory, "one.db")

						db := updateDB(t, path)
						if tc.wal {
							updateSQL(t, db, `PRAGMA journal_mode = WAL`)
						}

						updateSQL(t, db, `CREATE TABLE gen_metadata(idx INTEGER, data BLOB)`)
						updateSQL(t, db, `INSERT INTO gen_metadata VALUES(1, ?)`, strings.Repeat("x", 2048))

						if !tc.wal {
							require.NoError(t, db.Close())
						}

						require.NoError(t, os.Chtimes(path, tc.modified, tc.modified))

						if tc.wal {
							recent := cutoff.Add(time.Hour)
							require.NoError(t, os.Chtimes(path+"-wal", recent, recent))
						}

						// Leave only 1 KiB to prove historical payloads never consume the shared budget.
						budget := &aiSQLiteBudget{bytes: aiSQLiteByteLimit - 1024}
						ctx := context.WithValue(t.Context(), aiSQLiteBudgetKey{}, budget)

						_, err := (Gemini{After: tc.after}).antigravitySQLite(ctx, home)
						if tc.wantRead {
							require.ErrorContains(t, err, "sqlite parsing exceeded byte budget")
						} else {
							require.NoError(t, err)
							assert.EqualValues(t, aiSQLiteByteLimit-1024, budget.bytes)
						}
					})
				}
			})
		}
	}
}

func TestAntigravitySQLiteWorkspace(t *testing.T) {
	workspaceURI := []byte("file:///Users/me/project")
	gitRoot := updateProtoBytes(2, []byte("https://github.com/me/project.git"))

	for _, tc := range []struct {
		name       string
		trajectory []byte
		history    string
		want       string
	}{
		{
			name:       "trajectory workspace field",
			trajectory: append(updateProtoBytes(1, updateProtoBytes(3, gitRoot)), updateProtoBytes(7, workspaceURI)...),
			want:       "/Users/me/project",
		},
		{
			name:       "trajectory workspace message",
			trajectory: updateProtoBytes(1, append(updateProtoBytes(1, workspaceURI), updateProtoBytes(3, gitRoot)...)),
			want:       "/Users/me/project",
		},
		{
			name:       "trajectory wins over history",
			trajectory: updateProtoBytes(7, workspaceURI),
			history:    `{"conversationId":"one","workspace":"/Users/me/other"}`,
			want:       "/Users/me/project",
		},
		{
			name:    "history fallback",
			history: `{"conversationId":"one","workspace":"/Users/me/other"}`,
			want:    "/Users/me/other",
		},
		{
			name: "unknown",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := updateTestHome(t)
			appRoot := filepath.Join(home, ".gemini", "antigravity-cli")
			db := updateDB(t, filepath.Join(appRoot, "conversations", "one.db"))
			updateSQL(t, db, `CREATE TABLE gen_metadata(idx INTEGER,data BLOB)`)
			updateSQL(t, db, `CREATE TABLE steps(idx INTEGER,metadata BLOB)`)

			if tc.trajectory != nil {
				updateSQL(t, db, `CREATE TABLE trajectory_metadata_blob(id TEXT,data BLOB)`)
				updateSQL(t, db, `INSERT INTO trajectory_metadata_blob VALUES('main',?)`, tc.trajectory)
			}

			if tc.history != "" {
				updateWrite(t, filepath.Join(appRoot, "history.jsonl"), tc.history+"\n")
			}

			usage := append(updateProtoInt(2, 100), updateProtoInt(3, 20)...)
			usage = append(usage, updateProtoBytes(11, []byte("response-one"))...)
			chat := append(updateProtoBytes(4, usage), updateProtoBytes(19, []byte("gemini-3"))...)
			chat = append(chat, updateProtoBytes(9, updateProtoBytes(4, []byte("2026-09-20T10:00:00Z")))...)
			root := append(updateProtoBytes(1, chat), updateProtoBytes(2, []byte{1})...)
			updateSQL(t, db, `INSERT INTO gen_metadata VALUES(1,?)`, root)

			args := []byte(`{"TargetFile":"/Users/me/project/main.go","CodeContent":"one"}`)
			tool := append(updateProtoBytes(2, []byte("write_to_file")), updateProtoBytes(3, args)...)
			updateSQL(t, db, `INSERT INTO steps VALUES(1,?)`, updateProtoBytes(4, tool))

			hh, err := (Gemini{}).antigravitySQLite(context.Background(), home)
			require.NoError(t, err)

			var apps int

			for _, h := range hh {
				if h.EntityType != heartbeat.AppType {
					continue
				}

				apps++

				assert.Equal(t, filepath.FromSlash(tc.want), h.ProjectPathOverride, h.Entity)
			}

			assert.Equal(t, 2, apps)
		})
	}
}
