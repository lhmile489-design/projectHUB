package domain

// ProjectPermissions is the API 2.2 Permissions shape for one project role.
type ProjectPermissions struct {
	EditProject   bool `json:"editProject"`
	ManageMembers bool `json:"manageMembers"`
	TrashProject  bool `json:"trashProject"`
	WriteTasks    bool `json:"writeTasks"`
	DeleteAnyTask bool `json:"deleteAnyTask"`
	AddLogs       bool `json:"addLogs"`
	DeleteAnyLog  bool `json:"deleteAnyLog"`
}

// ProjectPermissionsFor returns the permission matrix from PRD section 3.
// Unknown roles are treated as viewer.
func ProjectPermissionsFor(role string) ProjectPermissions {
	switch role {
	case "admin":
		return ProjectPermissions{
			EditProject: true, ManageMembers: true, TrashProject: true,
			WriteTasks: true, DeleteAnyTask: true, AddLogs: true, DeleteAnyLog: true,
		}
	case "owner":
		return ProjectPermissions{
			EditProject: true, ManageMembers: true, TrashProject: true,
			WriteTasks: true, DeleteAnyTask: true, AddLogs: true,
		}
	case "member":
		return ProjectPermissions{
			WriteTasks: true, AddLogs: true,
		}
	default:
		return ProjectPermissions{}
	}
}

// CanDeleteTask reports whether a role may delete a task. Members may delete
// only tasks they created.
func CanDeleteTask(role string, createdByCurrent bool) bool {
	switch role {
	case "admin", "owner":
		return true
	case "member":
		return createdByCurrent
	default:
		return false
	}
}

// CanDeleteLog reports whether a role may delete a progress log. Admins may
// delete any log; owners and members may delete only logs they wrote.
func CanDeleteLog(role string, authorCurrent bool) bool {
	switch role {
	case "admin":
		return true
	case "owner", "member":
		return authorCurrent
	default:
		return false
	}
}
