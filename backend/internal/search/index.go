package search

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/blevesearch/bleve/v2"
	_ "github.com/blevesearch/bleve/v2/analysis/lang/cjk"
)

type Index struct {
	path string
	mu   sync.Mutex
	idx  bleve.Index
}

type Document struct {
	ProjectID        string `json:"project_id"`
	ProjectName      string `json:"project_name"`
	OwnerUserID      string `json:"owner_user_id"`
	OwnerDisplayName string `json:"owner_display_name"`
	HeadCommitID     string `json:"head_commit_id"`
	HeadCommitNo     int    `json:"head_commit_no"`
	Title            string `json:"title"`
	Content          string `json:"content"`
	UpdatedAt        int64  `json:"updated_at"`
}

type Result struct {
	ProjectID        string  `json:"project_id"`
	ProjectName      string  `json:"project_name"`
	OwnerDisplayName string  `json:"owner_display_name"`
	HeadCommitID     string  `json:"head_commit_id"`
	Snippet          string  `json:"snippet"`
	Rank             float64 `json:"rank"`
	UpdatedAt        int64   `json:"updated_at"`
}

func Open(path string) (*Index, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	var idx bleve.Index
	var err error
	if _, statErr := os.Stat(path); statErr == nil {
		idx, err = bleve.Open(path)
	} else {
		mapping := bleve.NewIndexMapping()
		mapping.DefaultAnalyzer = "cjk"
		idx, err = bleve.New(path, mapping)
	}
	if err != nil {
		if removeErr := os.RemoveAll(path); removeErr != nil {
			return nil, removeErr
		}
		mapping := bleve.NewIndexMapping()
		mapping.DefaultAnalyzer = "cjk"
		idx, err = bleve.New(path, mapping)
		if err != nil {
			return nil, err
		}
	}
	return &Index{path: path, idx: idx}, nil
}

func (i *Index) Close() error {
	if i == nil || i.idx == nil {
		return nil
	}
	return i.idx.Close()
}

func (i *Index) Index(doc Document) error {
	if i == nil || i.idx == nil {
		return nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.idx.Index(doc.ProjectID, doc)
}

func (i *Index) Has(projectID string) (bool, error) {
	if i == nil || i.idx == nil {
		return false, nil
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	doc, err := i.idx.Document(projectID)
	if err != nil {
		return false, err
	}
	return doc != nil, nil
}

func (i *Index) Search(query string, limit int) ([]Result, error) {
	if i == nil || i.idx == nil {
		return nil, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	q := bleve.NewQueryStringQuery(strings.TrimSpace(query))
	req := bleve.NewSearchRequestOptions(q, limit, 0, false)
	req.Fields = []string{"project_id", "project_name", "owner_display_name", "head_commit_id", "updated_at"}
	req.Highlight = bleve.NewHighlight()
	res, err := i.idx.Search(req)
	if err != nil {
		return nil, err
	}
	out := make([]Result, 0, len(res.Hits))
	for _, hit := range res.Hits {
		result := Result{ProjectID: hit.ID, Rank: hit.Score}
		if value, ok := hit.Fields["project_name"].(string); ok {
			result.ProjectName = value
		}
		if value, ok := hit.Fields["owner_display_name"].(string); ok {
			result.OwnerDisplayName = value
		}
		if value, ok := hit.Fields["head_commit_id"].(string); ok {
			result.HeadCommitID = value
		}
		if value, ok := hit.Fields["updated_at"].(float64); ok {
			result.UpdatedAt = int64(value)
		}
		for _, fragments := range hit.Fragments {
			if len(fragments) > 0 {
				result.Snippet = fragments[0]
				break
			}
		}
		out = append(out, result)
	}
	return out, nil
}

var markdownSyntax = regexp.MustCompile(`[#>*_\x60\[\]()` + "`" + `]+`)

func PlainMarkdown(markdown string) string {
	clean := markdownSyntax.ReplaceAllString(markdown, " ")
	return strings.Join(strings.Fields(clean), " ")
}
