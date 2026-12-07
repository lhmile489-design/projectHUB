package domain

// Enum values from docs/数据库设计.md section 1.2.
const (
	RoleAdmin  = "admin"
	RoleMember = "member"

	ProjectStatusActive  = "active"
	ProjectStatusPending = "pending"
	ProjectStatusBlocked = "blocked"
	ProjectStatusPaused  = "paused"
	ProjectStatusDone    = "done"

	TaskStatusTodo  = "todo"
	TaskStatusDoing = "doing"
	TaskStatusDone  = "done"

	PriorityHigh   = "high"
	PriorityMedium = "medium"
	PriorityLow    = "low"

	LogKindNote     = "note"
	LogKindProgress = "progress"
	LogKindBlocker  = "blocker"
	LogKindDecision = "decision"

	RiskDone        = "done"
	RiskOverdue     = "overdue"
	RiskBlocked     = "blocked"
	RiskUnscheduled = "unscheduled"
	RiskUrgent      = "urgent"
	RiskSlipping    = "slipping"
	RiskSoon        = "soon"
	RiskNormal      = "normal"

	BackupKindAuto   = "auto"
	BackupKindManual = "manual"

	BackupStatusOK     = "ok"
	BackupStatusFailed = "failed"
)

var (
	RoleValues = []string{RoleAdmin, RoleMember}

	ProjectStatusValues = []string{
		ProjectStatusActive,
		ProjectStatusPending,
		ProjectStatusBlocked,
		ProjectStatusPaused,
		ProjectStatusDone,
	}

	TaskStatusValues = []string{TaskStatusTodo, TaskStatusDoing, TaskStatusDone}

	PriorityValues = []string{PriorityHigh, PriorityMedium, PriorityLow}

	LogKindValues = []string{LogKindNote, LogKindProgress, LogKindBlocker, LogKindDecision}

	RiskLevelValues = []string{
		RiskDone,
		RiskOverdue,
		RiskBlocked,
		RiskUnscheduled,
		RiskUrgent,
		RiskSlipping,
		RiskSoon,
		RiskNormal,
	}

	BackupKindValues   = []string{BackupKindAuto, BackupKindManual}
	BackupStatusValues = []string{BackupStatusOK, BackupStatusFailed}
)

// Enums groups the enum lists under the keys used by contract/enums.json.
var Enums = map[string][]string{
	"role":          RoleValues,
	"projectStatus": ProjectStatusValues,
	"taskStatus":    TaskStatusValues,
	"priority":      PriorityValues,
	"logKind":       LogKindValues,
	"riskLevel":     RiskLevelValues,
	"backupKind":    BackupKindValues,
	"backupStatus":  BackupStatusValues,
}
