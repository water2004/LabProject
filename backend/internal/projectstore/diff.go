package projectstore

import (
	"context"
	"strings"
)

// Diff returns a structured diff between two commits.
// If againstID is empty, compares against the target's parent commit.
func (s *Store) Diff(ctx context.Context, targetID, againstID string) (DiffResult, error) {
	target, err := s.CommitByID(ctx, targetID)
	if err != nil {
		return DiffResult{}, err
	}
	if againstID == "" {
		againstID = target.ParentCommitID
	}
	var baseContent string
	if againstID != "" {
		base, err := s.CommitByID(ctx, againstID)
		if err != nil {
			return DiffResult{}, err
		}
		baseContent = base.ContentMarkdown
	}

	aLines := splitLines(baseContent)
	bLines := splitLines(target.ContentMarkdown)
	blocks := computeDiff(aLines, bLines)

	var stats DiffStats
	for _, e := range merge(myersDiff(aLines, bLines)) {
		switch e.Op {
		case opEqual:
			stats.LinesUnchanged += len(e.Lines)
		case opDelete:
			stats.LinesDeleted += len(e.Lines)
		case opInsert:
			stats.LinesAdded += len(e.Lines)
		}
	}

	result := DiffResult{
		TargetCommitID: targetID,
		BaseCommitID:   againstID,
		OldContent:     baseContent,
		NewContent:     target.ContentMarkdown,
		Blocks:         blocks,
		Stats:          stats,
	}
	result.DiffUnified = formatUnified(result)
	return result, nil
}

// UnifiedDiff returns a plain-text unified diff (used by existing callers).
func (s *Store) UnifiedDiff(ctx context.Context, targetID, againstID string) (string, error) {
	result, err := s.Diff(ctx, targetID, againstID)
	if err != nil {
		return "", err
	}
	return formatUnified(result), nil
}

func formatUnified(r DiffResult) string {
	var out strings.Builder
	out.WriteString("--- base\n+++ target\n")
	for _, b := range r.Blocks {
		switch b.Op {
		case "equal":
			for _, l := range b.Lines {
				out.WriteString(" " + l + "\n")
			}
		case "delete":
			for _, l := range b.Lines {
				out.WriteString("-" + l + "\n")
			}
		case "insert":
			for _, l := range b.Lines {
				out.WriteString("+" + l + "\n")
			}
		}
	}
	return out.String()
}

// splitLines splits content into lines, preserving the trailing empty line behavior.
func splitLines(content string) []string {
	if content == "" {
		return nil
	}
	return strings.Split(content, "\n")
}

func merge(edits []diffEdit) []diffEdit {
	return mergeConsecutive(edits)
}
