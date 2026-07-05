package database

type Project struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	OwnerUserID      string `json:"owner_user_id"`
	OwnerSubjectID   string `json:"owner_subject_id"`
	OwnerDisplayName string `json:"owner_display_name"`
	OwnerAvatarPath  string `json:"-"`
	OwnerAvatarURL   string `json:"owner_avatar_url"`
	Color            string `json:"color"`
	Status           string `json:"status"`
	StorageKey       string `json:"-"`
	SQLitePath       string `json:"-"`
	HeadCommitID     string `json:"head_commit_id"`
	HeadCommitNo     int    `json:"head_commit_no"`
	FileCount        int    `json:"file_count"`
	MemberCount      int    `json:"member_count"`
	MyAccessLevel    string `json:"my_access_level"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

type ProjectMember struct {
	ProjectID            string `json:"project_id"`
	SubjectID            string `json:"subject_id"`
	UserID               string `json:"user_id"`
	DisplayName          string `json:"display_name"`
	AvatarPath           string `json:"-"`
	AvatarURL            string `json:"avatar_url"`
	AccessLevel          string `json:"access_level"`
	Status               string `json:"status"`
	GrantedBySubjectID   string `json:"granted_by_subject_id"`
	GrantedByDisplayName string `json:"granted_by_display_name"`
	CreatedAt            int64  `json:"created_at"`
	UpdatedAt            int64  `json:"updated_at"`
}
