package projectstore

// Myers diff implements the O(ND) shortest-edit-script algorithm.
// Reference: Eugene W. Myers, "An O(ND) Difference Algorithm and Its Variations", 1986.

type diffOp int

const (
	opEqual  diffOp = iota
	opDelete
	opInsert
)

type diffEdit struct {
	Op    diffOp
	Lines []string
}

// DiffBlock is a contiguous block of edits with line range metadata for rendering.
type DiffBlock struct {
	Op            string   `json:"op"`
	Lines         []string `json:"lines"`
	OldLineStart  int      `json:"old_line_start"`
	OldLineCount  int      `json:"old_line_count"`
	NewLineStart  int      `json:"new_line_start"`
	NewLineCount  int      `json:"new_line_count"`
}

func opString(op diffOp) string {
	switch op {
	case opEqual:
		return "equal"
	case opDelete:
		return "delete"
	case opInsert:
		return "insert"
	}
	return "unknown"
}

// DiffResult holds the full structured diff between two documents.
type DiffResult struct {
	TargetCommitID string      `json:"target_commit_id"`
	BaseCommitID   string      `json:"base_commit_id"`
	OldContent     string      `json:"old_content"`
	NewContent     string      `json:"new_content"`
	DiffUnified    string      `json:"diff_unified"`
	Blocks         []DiffBlock `json:"blocks"`
	Stats          DiffStats   `json:"stats"`
}

// DiffStats summarizes the diff.
type DiffStats struct {
	LinesAdded      int `json:"lines_added"`
	LinesDeleted    int `json:"lines_deleted"`
	LinesUnchanged  int `json:"lines_unchanged"`
}

// contextLines is the number of unchanged lines to show around changes.
const contextLines = 3

type traceSnapshot struct {
	v []int
}

// computeDiff runs Myers diff and returns structured blocks with context.
func computeDiff(aLines, bLines []string) []DiffBlock {
	return buildBlocks(myersDiff(aLines, bLines))
}

// myersDiff finds the shortest edit script transforming a into b.
func myersDiff(a, b []string) []diffEdit {
	n := len(a)
	m := len(b)
	maxD := n + m

	// v[k] = the farthest x we can reach on diagonal k with d edits.
	// Diagonal k = x - y, so x = (k + (x+y)) / 2
	v := make([]int, 2*maxD+1)
	// trace[d] stores v snapshot for reconstructing the path.
	trace := make([]traceSnapshot, 0, maxD+1)

	for d := 0; d <= maxD; d++ {
		vCopy := make([]int, len(v))
		copy(vCopy, v)
		trace = append(trace, traceSnapshot{v: vCopy})

		for k := -d; k <= d; k += 2 {
			idx := k + maxD
			var x int
			if k == -d || (k != d && v[idx-1] < v[idx+1]) {
				x = v[idx+1] // move down (insert from b)
			} else {
				x = v[idx-1] + 1 // move right (delete from a)
			}
			y := x - k

			// Snake: follow diagonal of equal elements
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[idx] = x

			if x >= n && y >= m {
				// We've reached the end — reconstruct the path.
				return backtrack(a, b, trace, d, maxD, n, m)
			}
		}
	}
	return nil
}

// backtrack reconstructs the edit script from trace.
func backtrack(a, b []string, trace []traceSnapshot, d, maxD, n, m int) []diffEdit {
	var edits []diffEdit
	x := n
	y := m

	for d > 0 {
		v := trace[d].v
		k := x - y
		idx := k + maxD

		var prevK int
		if k == -d || (k != d && v[idx-1] < v[idx+1]) {
			prevK = k + 1 // came from below (insert)
		} else {
			prevK = k - 1 // came from left (delete)
		}

		prevX := v[prevK+maxD]
		prevY := prevX - prevK

		// Follow snake backwards
		for x > prevX && y > prevY {
			edits = append(edits, diffEdit{Op: opEqual, Lines: []string{a[x-1]}})
			x--
			y--
		}

		if x == prevX && y > prevY {
			// Insert
			edits = append(edits, diffEdit{Op: opInsert, Lines: []string{b[y-1]}})
			y--
		} else if y == prevY && x > prevX {
			// Delete
			edits = append(edits, diffEdit{Op: opDelete, Lines: []string{a[x-1]}})
			x--
		}

		d--
	}

	// Follow remaining snake to (0,0)
	for x > 0 && y > 0 {
		edits = append(edits, diffEdit{Op: opEqual, Lines: []string{a[x-1]}})
		x--
		y--
	}

	// Reverse (we built it backwards)
	for i, j := 0, len(edits)-1; i < j; i, j = i+1, j-1 {
		edits[i], edits[j] = edits[j], edits[i]
	}

	return mergeConsecutive(edits)
}

// mergeConsecutive merges adjacent edits of the same type.
func mergeConsecutive(edits []diffEdit) []diffEdit {
	if len(edits) == 0 {
		return edits
	}
	result := []diffEdit{edits[0]}
	for i := 1; i < len(edits); i++ {
		last := &result[len(result)-1]
		cur := edits[i]
		if last.Op == cur.Op {
			last.Lines = append(last.Lines, cur.Lines...)
		} else {
			result = append(result, cur)
		}
	}
	return result
}

// buildBlocks merges edits into context-windowed blocks.
func buildBlocks(edits []diffEdit) []DiffBlock {
	type rawBlock struct {
		Op          diffOp
		Lines       []string
		OldStart    int
		NewStart    int
	}

	var raw []rawBlock
	oldLine := 0
	newLine := 0

	for _, e := range edits {
		r := rawBlock{
			Op:       e.Op,
			Lines:    e.Lines,
			OldStart: oldLine,
			NewStart: newLine,
		}
		if e.Op != opInsert {
			oldLine += len(e.Lines)
		}
		if e.Op != opDelete {
			newLine += len(e.Lines)
		}
		raw = append(raw, r)
	}

	// Identify indices where there are changes (non-equal blocks).
	changed := make([]bool, len(raw))
	for i, r := range raw {
		changed[i] = r.Op != opEqual
	}

	// Expand to include context around changes.
	include := make([]bool, len(raw))
	for i := range raw {
		if !changed[i] {
			continue
		}
		include[i] = true
		// Expand backwards
		gap := 0
		for j := i - 1; j >= 0 && gap < contextLines && raw[j].Op == opEqual; j-- {
			if !include[j] {
				include[j] = true
				gap += len(raw[j].Lines)
			}
		}
		// Expand forwards
		gap = 0
		for j := i + 1; j < len(raw) && gap < contextLines && raw[j].Op == opEqual; j++ {
			if !include[j] {
				include[j] = true
				gap += len(raw[j].Lines)
			}
		}
	}

	var blocks []DiffBlock
	for i, r := range raw {
		if !include[i] {
			// Collapse large unchanged regions: show a single "N unchanged lines" marker.
			// We only add this marker once per gap, so check if the previous block
			// was already a gap marker.
			continue
		}
		blocks = append(blocks, DiffBlock{
			Op:           opString(r.Op),
			Lines:        r.Lines,
			OldLineStart: r.OldStart + 1, // 1-based
			OldLineCount: len(r.Lines),
			NewLineStart: r.NewStart + 1,
			NewLineCount: len(r.Lines),
		})
	}

	// Compute stats
	var stats DiffStats
	for _, e := range edits {
		switch e.Op {
		case opEqual:
			stats.LinesUnchanged += len(e.Lines)
		case opDelete:
			stats.LinesDeleted += len(e.Lines)
		case opInsert:
			stats.LinesAdded += len(e.Lines)
		}
	}

	// Assign stats to each block's meta... actually stats is on DiffResult.
	// We don't need per-block stats.
	return blocks
}
