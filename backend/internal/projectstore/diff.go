package projectstore

import (
	"context"
	"strings"
)

func (s *Store) UnifiedDiff(ctx context.Context, targetID, againstID string) (string, error) {
	target, err := s.CommitByID(ctx, targetID)
	if err != nil {
		return "", err
	}
	if againstID == "" {
		againstID = target.ParentCommitID
	}
	var base Commit
	if againstID != "" {
		base, err = s.CommitByID(ctx, againstID)
		if err != nil {
			return "", err
		}
	}
	return simpleDiff(base.ContentMarkdown, target.ContentMarkdown), nil
}

func simpleDiff(a, b string) string {
	aLines := strings.Split(a, "\n")
	bLines := strings.Split(b, "\n")
	var out strings.Builder
	out.WriteString("--- base\n+++ target\n")
	max := len(aLines)
	if len(bLines) > max {
		max = len(bLines)
	}
	for i := 0; i < max; i++ {
		var av, bv string
		if i < len(aLines) {
			av = aLines[i]
		}
		if i < len(bLines) {
			bv = bLines[i]
		}
		if av == bv {
			out.WriteString(" " + av + "\n")
			continue
		}
		if i < len(aLines) {
			out.WriteString("-" + av + "\n")
		}
		if i < len(bLines) {
			out.WriteString("+" + bv + "\n")
		}
	}
	return out.String()
}
