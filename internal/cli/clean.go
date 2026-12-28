package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/KurobaneShin/hiraishin/internal/ledger"
	"github.com/KurobaneShin/hiraishin/internal/reclaim"
)

type cleanDoc struct {
	SchemaVersion int    `json:"schema_version"`
	Apply         bool   `json:"apply"`
	OlderThan     string `json:"older_than"`
	reclaim.Report
}

func cleanCmd(a *app) *cobra.Command {
	var apply, asJSON bool
	var olderThan string
	cmd := &cobra.Command{
		Use:   "clean",
		Short: "List merged, idle worktrees and old job logs; remove them with --apply",
		Args:  args(0, ""),
		RunE: func(cmd *cobra.Command, _ []string) error {
			d, err := parseBefore(olderThan)
			if err != nil || d < 0 {
				return usageError{msg: fmt.Sprintf("--older-than: want a duration such as 14d or 720h, got %q", olderThan)}
			}
			ctx := cmd.Context()
			e, err := a.open(ctx)
			if err != nil {
				return err
			}
			defer func() { _ = e.Close() }()
			rep, err := reclaim.Run(ctx, reclaim.Options{
				DataDir: e.Paths.DataDir, Cutoff: a.env.Now().Add(-d), Apply: apply,
				Jobs: func(ctx context.Context) ([]ledger.JobRow, error) { return e.Ledger.Reader().Jobs(ctx) },
			})
			if err != nil {
				return err
			}
			doc := cleanDoc{SchemaVersion: 1, Apply: apply, OlderThan: olderThan, Report: rep}
			if asJSON {
				err = writeJSON(cmd.OutOrStdout(), doc)
			} else {
				_, err = fmt.Fprint(cmd.OutOrStdout(), renderClean(doc))
			}
			if err != nil {
				return err
			}
			failed := 0
			for _, items := range [][]reclaim.Item{rep.Worktrees, rep.Logs} {
				for _, it := range items {
					if it.Action == reclaim.ActionFailed {
						failed++
					}
				}
			}
			if failed > 0 {
				return fmt.Errorf("%d removal(s) failed", failed)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "remove what the dry run lists")
	cmd.Flags().StringVar(&olderThan, "older-than", "14d", "only worktrees and logs idle longer than this (e.g. 14d, 720h)")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON (docs/schemas/clean.schema.json)")
	return cmd
}

func renderClean(doc cleanDoc) string {
	var b strings.Builder
	if doc.Orca != "ok" {
		fmt.Fprintf(&b, "Orca %s\n", clean(doc.Orca))
	}
	for _, w := range doc.Warnings {
		fmt.Fprintf(&b, "warning: %s\n", clean(w))
	}
	var total int64
	line := func(it reclaim.Item) {
		amount := "-"
		if it.Bytes > 0 {
			amount = byteSize(it.Bytes)
		}
		fmt.Fprintf(&b, "  %-7s  %9s  %s  (%s)\n", it.Action, amount, clean(it.Path), clean(it.Reason))
	}
	if len(doc.Worktrees) > 0 {
		b.WriteString("Worktrees\n")
	}
	for _, it := range doc.Worktrees {
		line(it)
		if it.Action != reclaim.ActionFailed {
			total += it.Bytes
		}
	}
	if len(doc.Logs) > 0 {
		b.WriteString("Job logs (each job: --json)\n")
	}
	count, bytes := map[string]int{}, map[string]int64{}
	for _, it := range doc.Logs {
		if it.Action == reclaim.ActionFailed {
			line(it)
			continue
		}
		count[it.Action]++
		bytes[it.Action] += it.Bytes
		total += it.Bytes
	}
	for _, action := range []string{reclaim.ActionRemove, reclaim.ActionRemoved, reclaim.ActionKeep} {
		if count[action] == 0 {
			continue
		}
		noun := "jobs"
		if count[action] == 1 {
			noun = "job"
		}
		fmt.Fprintf(&b, "  %-7s  %d %s", action, count[action], noun)
		if bytes[action] > 0 {
			fmt.Fprintf(&b, ", %s", byteSize(bytes[action]))
		}
		b.WriteByte('\n')
	}
	if doc.Apply {
		fmt.Fprintf(&b, "Freed %s. Branches are kept.\n", byteSize(total))
	} else {
		fmt.Fprintf(&b, "Dry run: nothing removed. --apply would free %s.\n", byteSize(total))
	}
	return b.String()
}

func byteSize(n int64) string {
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	v, i := float64(n), 0
	for v >= 1024 && i < len(units)-1 {
		v, i = v/1024, i+1
	}
	if i == 0 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f %s", v, units[i])
}
