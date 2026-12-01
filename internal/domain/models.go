package domain

import "time"

type User struct {
	ID           int64
	Email        string
	Name         string
	PasswordHash string
	CreatedAt    time.Time
}

type Organization struct {
	ID        int64
	Name      string
	Slug      string
	CreatedAt time.Time
}

type MembershipRole string

const (
	RoleOwner  MembershipRole = "owner"
	RoleAdmin  MembershipRole = "admin"
	RoleMember MembershipRole = "member"
)

type Membership struct {
	ID             int64
	OrganizationID int64
	UserID         int64
	Role           MembershipRole
	CreatedAt      time.Time
}

type MonitorKind string

const (
	MonitorKindHTTP      MonitorKind = "http"
	MonitorKindHeartbeat MonitorKind = "heartbeat"
)

type MonitorStatus string

const (
	MonitorStatusUp      MonitorStatus = "up"
	MonitorStatusDown    MonitorStatus = "down"
	MonitorStatusPaused  MonitorStatus = "paused"
	MonitorStatusPending MonitorStatus = "pending"
)

type Monitor struct {
	ID             int64
	OrganizationID int64
	Name           string
	Kind           MonitorKind
	URL            string
	Method         string
	ExpectedStatus int
	IntervalSec    int
	TimeoutSec     int
	GraceSec       int
	HeartbeatToken string
	Status         MonitorStatus
	LastCheckedAt  *time.Time
	LastLatencyMs  *int64
	CreatedAt      time.Time
}

type CheckResult struct {
	ID         int64
	MonitorID  int64
	Success    bool
	StatusCode int
	LatencyMs  int64
	Error      string
	CheckedAt  time.Time
}

type IncidentStatus string

const (
	IncidentInvestigating IncidentStatus = "investigating"
	IncidentIdentified    IncidentStatus = "identified"
	IncidentMonitoring    IncidentStatus = "monitoring"
	IncidentResolved      IncidentStatus = "resolved"
)

type IncidentImpact string

const (
	ImpactNone     IncidentImpact = "none"
	ImpactMinor    IncidentImpact = "minor"
	ImpactMajor    IncidentImpact = "major"
	ImpactCritical IncidentImpact = "critical"
)

type Incident struct {
	ID             int64
	OrganizationID int64
	MonitorID      *int64
	Title          string
	Status         IncidentStatus
	Impact         IncidentImpact
	CreatedAt      time.Time
	ResolvedAt     *time.Time
	Updates        []IncidentUpdate
}

type IncidentUpdate struct {
	ID         int64
	IncidentID int64
	Status     IncidentStatus
	Message    string
	CreatedAt  time.Time
}

type StatusPage struct {
	ID             int64
	OrganizationID int64
	Name           string
	Slug           string
	Headline       string
	IsPublic       bool
	CreatedAt      time.Time
}

type StatusPageComponent struct {
	ID           int64
	StatusPageID int64
	MonitorID    int64
	DisplayName  string
	SortOrder    int
	Monitor      *Monitor
}

type ServiceNode struct {
	ID             int64
	OrganizationID int64
	Name           string
	Tier           string // edge | api | data | worker
	MonitorID      *int64
	CreatedAt      time.Time
	Monitor        *Monitor
	DependsOn      []int64
	Dependents     []int64
}

type ServiceEdge struct {
	ID             int64
	OrganizationID int64
	FromServiceID  int64
	ToServiceID    int64
}

type SLO struct {
	ID             int64
	OrganizationID int64
	Name           string
	MonitorID      int64
	TargetPercent  float64
	WindowDays     int
	CreatedAt      time.Time
	Monitor        *Monitor
	CurrentUptime  float64
	ErrorBudgetPct float64
	BudgetRemaining float64
	Burning        bool
}

type MaintenanceWindow struct {
	ID             int64
	OrganizationID int64
	Title          string
	StartsAt       time.Time
	EndsAt         time.Time
	CreatedAt      time.Time
}

type AlertChannel struct {
	ID             int64
	OrganizationID int64
	Name           string
	Kind           string // webhook
	TargetURL      string
	Enabled        bool
	CreatedAt      time.Time
}

type APIKey struct {
	ID             int64
	OrganizationID int64
	Name           string
	Prefix         string
	KeyHash        string
	CreatedAt      time.Time
	LastUsedAt     *time.Time
}

type AuditEntry struct {
	ID             int64
	OrganizationID int64
	Actor          string
	Action         string
	Target         string
	Detail         string
	CreatedAt      time.Time
}

type LiveEvent struct {
	OrganizationID int64     `json:"organization_id"`
	Type           string    `json:"type"`
	Title          string    `json:"title"`
	Detail         string    `json:"detail"`
	Severity       string    `json:"severity"`
	At             time.Time `json:"at"`
}

type DashboardStats struct {
	MonitorCount      int
	UpCount           int
	DownCount         int
	HeartbeatCount    int
	OpenIncidents     int
	AvgUptime30d      float64
	ChecksLast24h     int
	SLOsAtRisk        int
	ActiveMaintenance int
	ServicesCount     int
}

type BlastRadius struct {
	Root      ServiceNode
	Affected  []ServiceNode
	Depth     int
}

type SessionUser struct {
	UserID int64
	Email  string
	Name   string
}
