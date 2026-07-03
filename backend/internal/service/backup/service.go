package backup

import (
	"labproject/backend/internal/database"
)

type Service struct {
	DB         *database.DB
	StorageDir string
}

type Manifest struct {
	Format    string             `json:"format"`
	Version   int                `json:"format_version"`
	Kind      string             `json:"kind"`
	CreatedAt int64              `json:"created_at"`
	Projects  []database.Project `json:"projects"`
}

type ImportResult struct {
	ImportedProjects int `json:"imported_projects"`
}
