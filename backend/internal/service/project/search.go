package project

import (
	"context"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/search"
)

func (s Service) Search(ctx context.Context, actor permission.Actor, q string) ([]search.Result, error) {
	if !actor.HasAny("project_search.read.owned", "project_search.read.assigned", "project_search.read.any") {
		return nil, permission.ErrForbidden
	}
	if strings.TrimSpace(q) == "" {
		return []search.Result{}, nil
	}
	if s.SearchIndex == nil {
		return []search.Result{}, nil
	}
	visible, err := s.DB.ListAllVisibleProjects(ctx, actor.UserID, actor.SubjectID, actor.Has("project_search.read.any"))
	if err != nil {
		return nil, err
	}
	if err := s.ensureVisibleProjectsIndexed(ctx, visible); err != nil {
		return nil, err
	}
	allowed := make(map[string]bool, len(visible))
	for _, project := range visible {
		allowed[project.ID] = true
	}
	out, err := s.filteredSearch(q, allowed)
	if err != nil {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}
	s.reindexProjects(ctx, visible)
	return s.filteredSearch(q, allowed)
}

func (s Service) indexProject(ctx context.Context, project database.Project, markdown string) {
	if s.SearchIndex == nil {
		return
	}
	err := s.SearchIndex.Index(search.Document{
		ProjectID:        project.ID,
		ProjectName:      project.Name,
		OwnerUserID:      project.OwnerUserID,
		OwnerDisplayName: project.OwnerDisplayName,
		HeadCommitID:     project.HeadCommitID,
		HeadCommitNo:     project.HeadCommitNo,
		Title:            project.Name,
		Content:          search.PlainMarkdown(markdown),
		UpdatedAt:        project.UpdatedAt,
	})
	if err != nil {
		_ = s.DB.AddSearchReindexJob(ctx, project.ID, "index_project", err.Error())
	}
}

func (s Service) ensureVisibleProjectsIndexed(ctx context.Context, projects []database.Project) error {
	for _, project := range projects {
		ok, err := s.SearchIndex.Has(project.ID)
		if err != nil {
			return err
		}
		if !ok {
			s.reindexProjects(ctx, projects)
			return nil
		}
	}
	return nil
}

func (s Service) reindexProjects(ctx context.Context, projects []database.Project) {
	for _, project := range projects {
		store, err := projectstore.Open(project.SQLitePath)
		if err != nil {
			_ = s.DB.AddSearchReindexJob(ctx, project.ID, "search_reindex", err.Error())
			continue
		}
		head, err := store.Head(ctx)
		_ = store.Close()
		if err != nil {
			_ = s.DB.AddSearchReindexJob(ctx, project.ID, "search_reindex", err.Error())
			continue
		}
		project.HeadCommitID = head.ID
		project.HeadCommitNo = head.CommitNo
		s.indexProject(ctx, project, head.ContentMarkdown)
	}
}

func (s Service) filteredSearch(q string, allowed map[string]bool) ([]search.Result, error) {
	results, err := s.SearchIndex.Search(q, 50)
	if err != nil {
		return nil, err
	}
	out := make([]search.Result, 0, len(results))
	for _, result := range results {
		if allowed[result.ProjectID] {
			out = append(out, result)
		}
	}
	return out, nil
}
