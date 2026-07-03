package database

var allPermissions = []string{
	"account.read.self",
	"account.update.self",
	"account_password.update.self",
	"user.read.any",
	"user.update.any",
	"project.read.owned",
	"project.read.assigned",
	"project.read.any",
	"project.create.owned",
	"project.update.owned",
	"project.update.any",
	"project.archive.owned",
	"project.archive.any",
	"project_document.read.owned",
	"project_document.read.assigned",
	"project_document.read.any",
	"project_document.update.owned",
	"project_document.update.assigned",
	"project_document.update.any",
	"project_draft.read.owned",
	"project_draft.read.assigned",
	"project_draft.read.any",
	"project_draft.update.owned",
	"project_draft.update.assigned",
	"project_draft.update.any",
	"project_commit.read.owned",
	"project_commit.read.assigned",
	"project_commit.read.any",
	"project_commit.rollback.owned",
	"project_commit.rollback.assigned",
	"project_commit.rollback.any",
	"project_file.read.owned",
	"project_file.read.assigned",
	"project_file.read.any",
	"project_file.upload.owned",
	"project_file.upload.assigned",
	"project_file.upload.any",
	"project_share.read.owned",
	"project_share.read.any",
	"project_share.manage.owned",
	"project_share.manage.any",
	"project_search.read.owned",
	"project_search.read.assigned",
	"project_search.read.any",
	"project_backup.export.owned",
	"project_backup.export.any",
	"project_backup.import.any",
}

var rolePermissions = map[string][]string{
	"project_leader": {
		"account.read.self",
		"account.update.self",
		"account_password.update.self",
		"project.read.owned",
		"project.read.assigned",
		"project.create.owned",
		"project.update.owned",
		"project.archive.owned",
		"project_document.read.owned",
		"project_document.read.assigned",
		"project_document.update.owned",
		"project_document.update.assigned",
		"project_draft.read.owned",
		"project_draft.read.assigned",
		"project_draft.update.owned",
		"project_draft.update.assigned",
		"project_commit.read.owned",
		"project_commit.read.assigned",
		"project_commit.rollback.owned",
		"project_commit.rollback.assigned",
		"project_file.read.owned",
		"project_file.read.assigned",
		"project_file.upload.owned",
		"project_file.upload.assigned",
		"project_share.read.owned",
		"project_share.manage.owned",
		"project_search.read.owned",
		"project_search.read.assigned",
		"project_backup.export.owned",
	},
	"admin": {
		"user.read.any",
		"user.update.any",
		"project.read.any",
		"project.update.any",
		"project_document.read.any",
		"project_draft.read.any",
		"project_commit.read.any",
		"project_file.read.any",
		"project_share.read.any",
		"project_search.read.any",
		"project_backup.export.any",
	},
	"super_admin": allPermissions,
}

func PermissionsForRoles(roles []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, role := range roles {
		for _, permission := range rolePermissions[role] {
			if !seen[permission] {
				seen[permission] = true
				out = append(out, permission)
			}
		}
	}
	return out
}
