export const API_ERROR_CODES = [
  "VALIDATION_FAILED",
  "SESSION_INVALID",
  "LOGIN_FAILED",
  "ACCOUNT_LOCKED",
  "ACCOUNT_DISABLED",
  "PASSWORD_CHANGE_REQUIRED",
  "FORBIDDEN",
  "ORIGIN_REJECTED",
  "NOT_FOUND",
  "VERSION_CONFLICT",
  "NAME_TAKEN",
  "NEEDS_CONFIRM",
  "RULE_VIOLATION",
  "ALREADY_INITIALIZED",
  "NOT_INITIALIZED",
  "PAYLOAD_TOO_LARGE",
  "INTERNAL_ERROR",
  "BACKUP_FAILED",
  "DATA_UNAVAILABLE",
] as const;

export type ApiErrorCode = (typeof API_ERROR_CODES)[number];

export const FRONTEND_ERROR_CODES = ["NETWORK_ERROR", "TIMEOUT"] as const;

export const API_ENUMS = {
  role: ["admin", "member"],
  projectStatus: ["active", "pending", "blocked", "paused", "done"],
  taskStatus: ["todo", "doing", "done"],
  priority: ["high", "medium", "low"],
  logKind: ["note", "progress", "blocker", "decision"],
  riskLevel: ["done", "overdue", "blocked", "unscheduled", "urgent", "slipping", "soon", "normal"],
  backupKind: ["auto", "manual"],
  backupStatus: ["ok", "failed"],
} as const;

export type Role = (typeof API_ENUMS.role)[number];
export type ProjectStatus = (typeof API_ENUMS.projectStatus)[number];
export type TaskStatus = (typeof API_ENUMS.taskStatus)[number];
export type Priority = (typeof API_ENUMS.priority)[number];
export type LogKind = (typeof API_ENUMS.logKind)[number];
export type RiskLevel = (typeof API_ENUMS.riskLevel)[number];
export type BackupKind = (typeof API_ENUMS.backupKind)[number];
export type BackupStatus = (typeof API_ENUMS.backupStatus)[number];

export interface HealthResponse {
  status: "ok" | "degraded";
  version: string;
  db: "ok" | "unavailable";
  lastBackupAt: string | null;
}

export interface Me {
  id: number;
  username: string;
  displayName: string;
  role: Role;
  mustChangePassword: boolean;
  version: number;
}

export interface Bootstrap {
  initialized: boolean;
  teamName: string | null;
  today: string;
  weekStart: string;
  weekEnd: string;
  user: Me | null;
}

export interface SetupResponse {
  user: Me;
  replayed?: boolean;
}

export interface LoginResponse {
  user: Me;
}

export interface Risk {
  level: RiskLevel;
  reason: string;
  daysLeft: number | null;
  timeProgress: number | null;
}

export interface UserRef {
  id: number;
  displayName: string;
  disabled: boolean;
}

export interface ProjectSummary {
  id: number;
  name: string;
  groupId: number;
  status: ProjectStatus;
  progress: number;
  startDate: string | null;
  dueDate: string | null;
  owner: UserRef;
  memberIds: number[];
  tags: string[];
  openTaskCount: number;
  risk: Risk;
  updatedAt: string;
  version: number;
}

export interface ProjectPermissions {
  editProject: boolean;
  manageMembers: boolean;
  trashProject: boolean;
  writeTasks: boolean;
  deleteAnyTask: boolean;
  addLogs: boolean;
  deleteAnyLog: boolean;
}

export interface ProjectMember {
  user: UserRef;
  isOwner: boolean;
}

export interface ProjectMembersResponse {
  members: ProjectMember[];
}

export interface Log {
  id: number;
  projectId: number;
  kind: "note" | "progress" | "blocker" | "decision";
  body: string;
  author: UserRef;
  createdAt: string;
}

export interface LogPage {
  items: Log[];
  nextCursor: string | null;
}

export interface Task {
  id: number;
  projectId: number;
  title: string;
  description: string | null;
  assignee: UserRef | null;
  assigneeInProject: boolean;
  dueDate: string | null;
  priority: "high" | "medium" | "low";
  status: "todo" | "doing" | "done";
  completedAt: string | null;
  completedBy: UserRef | null;
  createdBy: UserRef;
  updatedBy: UserRef;
  createdAt: string;
  updatedAt: string;
  version: number;
}

export interface TaskProjectRef {
  id: number;
  name: string;
  groupId: number;
}

export interface TaskWithProject extends Task {
  project: TaskProjectRef;
}

export interface MyTaskBuckets {
  overdue: TaskWithProject[];
  today: TaskWithProject[];
  thisWeek: TaskWithProject[];
  later: TaskWithProject[];
  unscheduled: TaskWithProject[];
}

export interface MyTasksOpenResponse {
  today: string;
  weekEnd: string;
  buckets: MyTaskBuckets;
}

export interface MyTasksDoneResponse {
  items: TaskWithProject[];
}

export interface OverviewKPIs {
  totalProjects: number;
  activeProjects: number;
  blockedProjects: number;
  attentionProjects: number;
  dangerProjects: number;
  watchProjects: number;
  dueThisWeekProjects: number;
  overdueTasks: number;
  overdueTaskProjects: number;
  myOpenTasks: number;
  myOverdueTasks: number;
  myDueTodayTasks: number;
  avgProgress: number | null;
}

export interface OverviewConclusion {
  kind: "overdue" | "attention" | "normal" | "empty";
  total: number;
  overdue: number;
  danger: number;
  attention: number;
  dueThisWeek: number;
  avgProgress: number | null;
}

export interface OverviewResponse {
  today: string;
  weekStart: string;
  weekEnd: string;
  kpis: OverviewKPIs;
  conclusion: OverviewConclusion;
  attention: {
    items: ProjectSummary[];
    total: number;
  };
  dueThisWeek: ProjectSummary[];
  myTasks: TaskWithProject[];
}

export interface BackupItem {
  id: number;
  kind: "auto" | "manual";
  fileName: string;
  sizeBytes: number;
  createdAt: string;
}

export interface BackupFailure {
  at: string;
  reason: string;
}

export interface BackupsResponse {
  items: BackupItem[];
  lastFailure: BackupFailure | null;
}

export interface TrashGroupRef {
  id: number;
  name: string;
}

export interface TrashItem {
  id: number;
  name: string;
  group: TrashGroupRef;
  owner: UserRef;
  trashedBy: UserRef;
  trashedAt: string;
  purgeOn: string;
  daysLeft: number;
  canRestore: boolean;
  canPurge: boolean;
}

export interface TrashListResponse {
  items: TrashItem[];
}

export interface ProjectDetail extends ProjectSummary {
  description: string | null;
  link: string | null;
  members: ProjectMember[];
  tasks: Task[];
  logs: LogPage;
  role: "admin" | "owner" | "member" | "viewer";
  permissions: ProjectPermissions;
  createdAt: string;
  createdBy: UserRef;
  updatedBy: UserRef;
}

export interface ProjectListResponse {
  today: string;
  weekStart: string;
  weekEnd: string;
  items: ProjectSummary[];
}

export interface ProjectSearchResponse {
  ids: number[];
}

export interface Group {
  id: number;
  name: string;
  sortOrder: number;
  version: number;
}

export interface GroupListResponse {
  items: Group[];
}

export interface Member {
  id: number;
  username: string;
  displayName: string;
  role: Role;
  disabled: boolean;
  disabledAt: string | null;
  createdAt: string;
  version: number;
}

export interface MemberListResponse {
  items: Member[];
}

export interface DirectoryEntry {
  id: number;
  displayName: string;
  disabled: boolean;
}

export interface DirectoryResponse {
  items: DirectoryEntry[];
}

export interface ApiError {
  code: string;
  message: string;
  details?: unknown;
  traceId: string;
}

export interface ApiErrorEnvelope {
  error: ApiError;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

export function isHealthResponse(value: unknown): value is HealthResponse {
  if (!isRecord(value)) {
    return false;
  }
  return (
    (value.status === "ok" || value.status === "degraded") &&
    typeof value.version === "string" &&
    (value.db === "ok" || value.db === "unavailable") &&
    (value.lastBackupAt === null || typeof value.lastBackupAt === "string")
  );
}

export function isMe(value: unknown): value is Me {
  if (!isRecord(value)) {
    return false;
  }
  return (
    typeof value.id === "number" &&
    typeof value.username === "string" &&
    typeof value.displayName === "string" &&
    (value.role === "admin" || value.role === "member") &&
    typeof value.mustChangePassword === "boolean" &&
    typeof value.version === "number"
  );
}

export function isBootstrap(value: unknown): value is Bootstrap {
  if (!isRecord(value)) {
    return false;
  }
  return (
    typeof value.initialized === "boolean" &&
    (value.teamName === null || typeof value.teamName === "string") &&
    typeof value.today === "string" &&
    typeof value.weekStart === "string" &&
    typeof value.weekEnd === "string" &&
    (value.user === null || isMe(value.user))
  );
}

export function isRisk(value: unknown): value is Risk {
  return (
    isRecord(value) &&
    typeof value.level === "string" &&
    API_ENUMS.riskLevel.includes(value.level as RiskLevel) &&
    typeof value.reason === "string" &&
    (value.daysLeft === null || typeof value.daysLeft === "number") &&
    (value.timeProgress === null || typeof value.timeProgress === "number")
  );
}

export function isTrashListResponse(value: unknown): value is TrashListResponse {
  return (
    isRecord(value) &&
    Array.isArray(value.items) &&
    value.items.every(
      (item) =>
        isRecord(item) &&
        typeof item.id === "number" &&
        typeof item.name === "string" &&
        isRecord(item.group) &&
        typeof item.group.id === "number" &&
        typeof item.group.name === "string" &&
        isUserRef(item.owner) &&
        isUserRef(item.trashedBy) &&
        typeof item.trashedAt === "string" &&
        typeof item.purgeOn === "string" &&
        typeof item.daysLeft === "number" &&
        typeof item.canRestore === "boolean" &&
        typeof item.canPurge === "boolean",
    )
  );
}

export function isUserRef(value: unknown): value is UserRef {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.displayName === "string" &&
    typeof value.disabled === "boolean"
  );
}

export function isProjectPermissions(value: unknown): value is ProjectPermissions {
  if (!isRecord(value)) {
    return false;
  }
  return (
    typeof value.editProject === "boolean" &&
    typeof value.manageMembers === "boolean" &&
    typeof value.trashProject === "boolean" &&
    typeof value.writeTasks === "boolean" &&
    typeof value.deleteAnyTask === "boolean" &&
    typeof value.addLogs === "boolean" &&
    typeof value.deleteAnyLog === "boolean"
  );
}

export function isProjectMember(value: unknown): value is ProjectMember {
  return isRecord(value) && isUserRef(value.user) && typeof value.isOwner === "boolean";
}

export function isProjectMembersResponse(value: unknown): value is ProjectMembersResponse {
  return (
    isRecord(value) &&
    Array.isArray(value.members) &&
    value.members.every((member) => isProjectMember(member))
  );
}

export function isLog(value: unknown): value is Log {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.projectId === "number" &&
    (value.kind === "note" ||
      value.kind === "progress" ||
      value.kind === "blocker" ||
      value.kind === "decision") &&
    typeof value.body === "string" &&
    isUserRef(value.author) &&
    typeof value.createdAt === "string"
  );
}

export function isLogPage(value: unknown): value is LogPage {
  return (
    isRecord(value) &&
    Array.isArray(value.items) &&
    value.items.every((item) => isLog(item)) &&
    (value.nextCursor === null || typeof value.nextCursor === "string")
  );
}

export function isTask(value: unknown): value is Task {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.projectId === "number" &&
    typeof value.title === "string" &&
    (value.description === null || typeof value.description === "string") &&
    (value.assignee === null || isUserRef(value.assignee)) &&
    typeof value.assigneeInProject === "boolean" &&
    (value.dueDate === null || typeof value.dueDate === "string") &&
    (value.priority === "high" || value.priority === "medium" || value.priority === "low") &&
    (value.status === "todo" || value.status === "doing" || value.status === "done") &&
    (value.completedAt === null || typeof value.completedAt === "string") &&
    (value.completedBy === null || isUserRef(value.completedBy)) &&
    isUserRef(value.createdBy) &&
    isUserRef(value.updatedBy) &&
    typeof value.createdAt === "string" &&
    typeof value.updatedAt === "string" &&
    typeof value.version === "number"
  );
}

export function isTaskProjectRef(value: unknown): value is TaskProjectRef {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.name === "string" &&
    typeof value.groupId === "number"
  );
}

export function isTaskWithProject(value: unknown): value is TaskWithProject {
  return isTask(value) && isRecord(value) && isTaskProjectRef(value.project);
}

export function isMyTaskBuckets(value: unknown): value is MyTaskBuckets {
  return (
    isRecord(value) &&
    Array.isArray(value.overdue) &&
    value.overdue.every((item) => isTaskWithProject(item)) &&
    Array.isArray(value.today) &&
    value.today.every((item) => isTaskWithProject(item)) &&
    Array.isArray(value.thisWeek) &&
    value.thisWeek.every((item) => isTaskWithProject(item)) &&
    Array.isArray(value.later) &&
    value.later.every((item) => isTaskWithProject(item)) &&
    Array.isArray(value.unscheduled) &&
    value.unscheduled.every((item) => isTaskWithProject(item))
  );
}

export function isMyTasksOpenResponse(value: unknown): value is MyTasksOpenResponse {
  return (
    isRecord(value) &&
    typeof value.today === "string" &&
    typeof value.weekEnd === "string" &&
    isMyTaskBuckets(value.buckets)
  );
}

export function isMyTasksDoneResponse(value: unknown): value is MyTasksDoneResponse {
  return (
    isRecord(value) &&
    Array.isArray(value.items) &&
    value.items.every((item) => isTaskWithProject(item))
  );
}

export function isOverviewKPIs(value: unknown): value is OverviewKPIs {
  if (!isRecord(value)) {
    return false;
  }
  const numberKeys = [
    "totalProjects",
    "activeProjects",
    "blockedProjects",
    "attentionProjects",
    "dangerProjects",
    "watchProjects",
    "dueThisWeekProjects",
    "overdueTasks",
    "overdueTaskProjects",
    "myOpenTasks",
    "myOverdueTasks",
    "myDueTodayTasks",
  ] as const;
  return (
    numberKeys.every((key) => typeof value[key] === "number") &&
    (value.avgProgress === null || typeof value.avgProgress === "number")
  );
}

export function isOverviewConclusion(value: unknown): value is OverviewConclusion {
  if (!isRecord(value)) {
    return false;
  }
  return (
    (value.kind === "overdue" ||
      value.kind === "attention" ||
      value.kind === "normal" ||
      value.kind === "empty") &&
    typeof value.total === "number" &&
    typeof value.overdue === "number" &&
    typeof value.danger === "number" &&
    typeof value.attention === "number" &&
    typeof value.dueThisWeek === "number" &&
    (value.avgProgress === null || typeof value.avgProgress === "number")
  );
}

export function isOverviewResponse(value: unknown): value is OverviewResponse {
  return (
    isRecord(value) &&
    typeof value.today === "string" &&
    typeof value.weekStart === "string" &&
    typeof value.weekEnd === "string" &&
    isOverviewKPIs(value.kpis) &&
    isOverviewConclusion(value.conclusion) &&
    isRecord(value.attention) &&
    Array.isArray(value.attention.items) &&
    value.attention.items.every((item) => isProjectSummary(item)) &&
    typeof value.attention.total === "number" &&
    Array.isArray(value.dueThisWeek) &&
    value.dueThisWeek.every((item) => isProjectSummary(item)) &&
    Array.isArray(value.myTasks) &&
    value.myTasks.every((item) => isTaskWithProject(item))
  );
}

export function isProjectDetail(value: unknown): value is ProjectDetail {
  if (!isProjectSummary(value) || !isRecord(value)) {
    return false;
  }
  return (
    (value.description === null || typeof value.description === "string") &&
    (value.link === null || typeof value.link === "string") &&
    Array.isArray(value.members) &&
    value.members.every((member) => isProjectMember(member)) &&
    Array.isArray(value.tasks) &&
    value.tasks.every((task) => isTask(task)) &&
    isLogPage(value.logs) &&
    (value.role === "admin" ||
      value.role === "owner" ||
      value.role === "member" ||
      value.role === "viewer") &&
    isProjectPermissions(value.permissions) &&
    typeof value.createdAt === "string" &&
    isUserRef(value.createdBy) &&
    isUserRef(value.updatedBy)
  );
}

export function isProjectSummary(value: unknown): value is ProjectSummary {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.name === "string" &&
    typeof value.groupId === "number" &&
    typeof value.status === "string" &&
    API_ENUMS.projectStatus.includes(value.status as ProjectStatus) &&
    typeof value.progress === "number" &&
    (value.startDate === null || typeof value.startDate === "string") &&
    (value.dueDate === null || typeof value.dueDate === "string") &&
    isUserRef(value.owner) &&
    Array.isArray(value.memberIds) &&
    value.memberIds.every((id) => typeof id === "number") &&
    Array.isArray(value.tags) &&
    value.tags.every((tag) => typeof tag === "string") &&
    typeof value.openTaskCount === "number" &&
    isRisk(value.risk) &&
    typeof value.updatedAt === "string" &&
    typeof value.version === "number"
  );
}

export function isProjectSearchResponse(value: unknown): value is ProjectSearchResponse {
  return (
    isRecord(value) && Array.isArray(value.ids) && value.ids.every((id) => typeof id === "number")
  );
}

export function isProjectListResponse(value: unknown): value is ProjectListResponse {
  return (
    isRecord(value) &&
    typeof value.today === "string" &&
    typeof value.weekStart === "string" &&
    typeof value.weekEnd === "string" &&
    Array.isArray(value.items) &&
    value.items.every((item) => isProjectSummary(item))
  );
}

export function isGroup(value: unknown): value is Group {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.name === "string" &&
    typeof value.sortOrder === "number" &&
    typeof value.version === "number"
  );
}

export function isGroupListResponse(value: unknown): value is GroupListResponse {
  return (
    isRecord(value) && Array.isArray(value.items) && value.items.every((item) => isGroup(item))
  );
}

export function isMember(value: unknown): value is Member {
  if (!isRecord(value)) {
    return false;
  }
  return (
    typeof value.id === "number" &&
    typeof value.username === "string" &&
    typeof value.displayName === "string" &&
    (value.role === "admin" || value.role === "member") &&
    typeof value.disabled === "boolean" &&
    (value.disabledAt === null || typeof value.disabledAt === "string") &&
    typeof value.createdAt === "string" &&
    typeof value.version === "number"
  );
}

export function isMemberListResponse(value: unknown): value is MemberListResponse {
  return (
    isRecord(value) && Array.isArray(value.items) && value.items.every((item) => isMember(item))
  );
}

export function isDirectoryEntry(value: unknown): value is DirectoryEntry {
  return (
    isRecord(value) &&
    typeof value.id === "number" &&
    typeof value.displayName === "string" &&
    typeof value.disabled === "boolean"
  );
}

export function isDirectoryResponse(value: unknown): value is DirectoryResponse {
  return (
    isRecord(value) &&
    Array.isArray(value.items) &&
    value.items.every((item) => isDirectoryEntry(item))
  );
}

export function isLoginResponse(value: unknown): value is LoginResponse {
  return isRecord(value) && isMe(value.user);
}

export function isSetupResponse(value: unknown): value is SetupResponse {
  if (!isRecord(value) || !isMe(value.user)) {
    return false;
  }
  return value.replayed === undefined || typeof value.replayed === "boolean";
}

export function isApiErrorEnvelope(value: unknown): value is ApiErrorEnvelope {
  if (!isRecord(value) || !isRecord(value.error)) {
    return false;
  }
  const error = value.error;
  return (
    typeof error.code === "string" &&
    typeof error.message === "string" &&
    typeof error.traceId === "string"
  );
}
