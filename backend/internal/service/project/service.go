package project

import (
	"labproject/backend/internal/database"
	"labproject/backend/internal/search"
)

type Service struct {
	DB          *database.DB
	StorageDir  string
	SearchIndex *search.Index
}

type CreateProjectInput struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	InitialMarkdown string `json:"initial_markdown"`
}

type CommitInput struct {
	BaseCommitID    string `json:"base_commit_id"`
	ContentMarkdown string `json:"content_markdown"`
	Message         string `json:"message"`
}

type MemberInput struct {
	UserID      string `json:"user_id"`
	AccessLevel string `json:"access_level"`
}
