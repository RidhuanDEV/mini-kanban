package httpapi

import (
	"errors"
	"fmt"
	"net/http"

	"minikanban/backend/internal/config"
)

type AuditMode string

const (
	AuditRequired AuditMode = "required"
	AuditOptional AuditMode = "optional"
	AuditNone     AuditMode = "none"
)

type CacheMode string

const (
	CacheRead CacheMode = "read"
	CacheOff  CacheMode = "off"
)

type RateGroup string

const (
	RateAuth     RateGroup = "auth"
	RatePublic   RateGroup = "public"
	RateInternal RateGroup = "internal"
)

type AuditCapability string

const (
	AuditTransaction AuditCapability = "transaction"
	AuditRead        AuditCapability = "read"
	AuditUnsupported AuditCapability = "none"
)

type EndpointID string
type Endpoint struct {
	ID                                        EndpointID
	Method, Path, Module, Summary, Permission string
	Public                                    bool
	Audit                                     AuditMode
	Cache                                     CacheMode
	Rate                                      RateGroup
	Status                                    int
	AuditCapability                           AuditCapability
	// Live checks the user and permissions in the database on every call instead of the access
	// cache. Set it on sensitive endpoints such as access changes, payments or refunds.
	Live bool
}

var Definitions = []Endpoint{
	{ID: "health.get", Method: "GET", Path: "/health", Module: "system", Summary: "Health check", Public: true, Audit: AuditNone, Cache: CacheOff, Rate: RatePublic, Status: 200, AuditCapability: AuditRead},
	{ID: "live.get", Method: "GET", Path: "/live", Module: "system", Summary: "Process liveness", Public: true, Audit: AuditNone, Cache: CacheOff, Rate: RatePublic, Status: 200, AuditCapability: AuditRead},
	{ID: "ready.get", Method: "GET", Path: "/ready", Module: "system", Summary: "Dependency readiness", Public: true, Audit: AuditNone, Cache: CacheOff, Rate: RatePublic, Status: 200, AuditCapability: AuditRead},
	{ID: "docs.ui", Method: "GET", Path: "/docs", Module: "docs", Summary: "API documentation", Public: true, Audit: AuditNone, Cache: CacheOff, Rate: RatePublic, Status: 200, AuditCapability: AuditRead},
	{ID: "docs.spec", Method: "GET", Path: "/docs/openapi.json", Module: "docs", Summary: "OpenAPI specification", Public: true, Audit: AuditNone, Cache: CacheOff, Rate: RatePublic, Status: 200, AuditCapability: AuditRead},
	{ID: "docs.moduleSpec", Method: "GET", Path: "/docs/specs/{module}.json", Module: "docs", Summary: "Module specification", Public: true, Audit: AuditNone, Cache: CacheOff, Rate: RatePublic, Status: 200, AuditCapability: AuditRead},
	{ID: "auth.register", Method: "POST", Path: "/api/auth/register", Module: "auth", Summary: "Register account", Public: true, Audit: AuditRequired, Cache: CacheOff, Rate: RateAuth, Status: 201, AuditCapability: AuditTransaction},
	{ID: "auth.login", Method: "POST", Path: "/api/auth/login", Module: "auth", Summary: "Login", Public: true, Audit: AuditOptional, Cache: CacheOff, Rate: RateAuth, Status: 200, AuditCapability: AuditTransaction},
	{ID: "auth.refresh", Method: "POST", Path: "/api/auth/refresh", Module: "auth", Summary: "Rotate refresh token", Public: true, Audit: AuditRequired, Cache: CacheOff, Rate: RateAuth, Status: 200, AuditCapability: AuditTransaction},
	{ID: "auth.logout", Method: "POST", Path: "/api/auth/logout", Module: "auth", Summary: "Revoke refresh family", Public: true, Audit: AuditOptional, Cache: CacheOff, Rate: RateAuth, Status: 204, AuditCapability: AuditTransaction},
	{ID: "auth.me", Method: "GET", Path: "/api/auth/me", Module: "auth", Summary: "Current user", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "user.list", Method: "GET", Path: "/api/users", Module: "user", Summary: "List users", Permission: "manage_users", Audit: AuditNone, Cache: CacheRead, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "user.get", Method: "GET", Path: "/api/users/{id}", Module: "user", Summary: "Get user", Permission: "manage_users", Audit: AuditNone, Cache: CacheRead, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "user.create", Method: "POST", Path: "/api/users", Module: "user", Summary: "Create user", Permission: "manage_users", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction, Live: true},
	{ID: "user.update", Method: "PATCH", Path: "/api/users/{id}", Module: "user", Summary: "Update user", Permission: "manage_users", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction, Live: true},
	{ID: "user.delete", Method: "DELETE", Path: "/api/users/{id}", Module: "user", Summary: "Delete user", Permission: "manage_users", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 204, AuditCapability: AuditTransaction, Live: true},
	{ID: "role.list", Method: "GET", Path: "/api/roles", Module: "roles", Summary: "List roles", Permission: "manage_roles", Audit: AuditNone, Cache: CacheRead, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "role.get", Method: "GET", Path: "/api/roles/{id}", Module: "roles", Summary: "Get role", Permission: "manage_roles", Audit: AuditNone, Cache: CacheRead, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "role.create", Method: "POST", Path: "/api/roles", Module: "roles", Summary: "Create role", Permission: "manage_roles", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction, Live: true},
	{ID: "role.update", Method: "PATCH", Path: "/api/roles/{id}", Module: "roles", Summary: "Update role", Permission: "manage_roles", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction, Live: true},
	{ID: "role.delete", Method: "DELETE", Path: "/api/roles/{id}", Module: "roles", Summary: "Delete role", Permission: "manage_roles", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 204, AuditCapability: AuditTransaction, Live: true},
	{ID: "role.assignPermissions", Method: "POST", Path: "/api/roles/{id}/permissions", Module: "roles", Summary: "Assign permissions", Permission: "manage_roles", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction, Live: true},
	{ID: "permission.list", Method: "GET", Path: "/api/permissions", Module: "permissions", Summary: "List permissions", Permission: "manage_permissions", Audit: AuditNone, Cache: CacheRead, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "permission.get", Method: "GET", Path: "/api/permissions/{id}", Module: "permissions", Summary: "Get permission", Permission: "manage_permissions", Audit: AuditNone, Cache: CacheRead, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "permission.create", Method: "POST", Path: "/api/permissions", Module: "permissions", Summary: "Create permission", Permission: "manage_permissions", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction, Live: true},
	{ID: "permission.update", Method: "PATCH", Path: "/api/permissions/{id}", Module: "permissions", Summary: "Update permission", Permission: "manage_permissions", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction, Live: true},
	{ID: "permission.delete", Method: "DELETE", Path: "/api/permissions/{id}", Module: "permissions", Summary: "Delete permission", Permission: "manage_permissions", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 204, AuditCapability: AuditTransaction, Live: true},
	{ID: "portfolio.get", Method: "GET", Path: "/api/portfolio", Module: "projects", Summary: "Cross-project portfolio strictly scoped by user memberships", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "project.list", Method: "GET", Path: "/api/projects", Module: "projects", Summary: "List projects", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "project.create", Method: "POST", Path: "/api/projects", Module: "projects", Summary: "Create project", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction},
	{ID: "project.updateSettings", Method: "PATCH", Path: "/api/projects/{id}", Module: "projects", Summary: "Update per-project settings", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "project.updateColumns", Method: "PUT", Path: "/api/projects/{id}/columns", Module: "projects", Summary: "Update custom column configuration and status migration mapping", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "project.overview", Method: "GET", Path: "/api/projects/{id}", Module: "projects", Summary: "Get project workbench", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "project.addMember", Method: "POST", Path: "/api/projects/{id}/members", Module: "members", Summary: "Add or update project member role", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction, Live: true},
	{ID: "project.removeMember", Method: "DELETE", Path: "/api/projects/{id}/members/{userId}", Module: "members", Summary: "Remove project member", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 204, AuditCapability: AuditTransaction, Live: true},
	{ID: "project.progressMd", Method: "GET", Path: "/api/projects/{id}/progress-md", Module: "projects", Summary: "Export secret-free PROGRESS.md snapshot", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "project.exportConfig", Method: "GET", Path: "/api/projects/{id}/config-export", Module: "projects", Summary: "Export secret-free project JSON config", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "project.importConfig", Method: "POST", Path: "/api/projects/{id}/config-import", Module: "projects", Summary: "Restore safe project JSON config", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "project.events", Method: "GET", Path: "/api/projects/{id}/events", Module: "projects", Summary: "Real-time SSE event stream for project mutations", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "scrum.upsertEpic", Method: "POST", Path: "/api/projects/{id}/epics", Module: "scrum", Summary: "Create or update Agile Scrum epic", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "scrum.upsertSprint", Method: "POST", Path: "/api/projects/{id}/sprints", Module: "scrum", Summary: "Create or update Agile Scrum sprint", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "scrum.validateBatch", Method: "POST", Path: "/api/projects/{id}/batch-validate", Module: "scrum", Summary: "Validate task batch against project policy profile", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "spec.upsertErd", Method: "POST", Path: "/api/projects/{id}/erd-entities", Module: "specs", Summary: "Create or update Living ERD entity schema", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.upsertApiContract", Method: "POST", Path: "/api/projects/{id}/api-contracts", Module: "specs", Summary: "Create or update Living API contract", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.upsertDoc", Method: "POST", Path: "/api/projects/{id}/documents", Module: "specs", Summary: "Create or update living PRD/SRS document", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.upsertRequirement", Method: "POST", Path: "/api/projects/{id}/requirements", Module: "specs", Summary: "Create or update FR requirement node", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.upsertMockup", Method: "POST", Path: "/api/projects/{id}/mockups", Module: "specs", Summary: "Create or update FigCraft mockup contract", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.setMockupLifecycle", Method: "PATCH", Path: "/api/projects/{id}/mockups/{code}/lifecycle", Module: "specs", Summary: "Archive or restore FigCraft mockup lifecycle", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.migrateMockups", Method: "POST", Path: "/api/projects/{id}/mockups/migrate", Module: "specs", Summary: "Preview or atomically migrate FigCraft design links", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "spec.approveArtifact", Method: "POST", Path: "/api/projects/{id}/approvals", Module: "specs", Summary: "Human OWNER/ADMIN approval of current artifact revision", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "adr.create", Method: "POST", Path: "/api/projects/{id}/adrs", Module: "adrs", Summary: "Propose architecture decision record", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction},
	{ID: "adr.previewImpact", Method: "GET", Path: "/api/projects/{id}/adrs/{adrId}/impact", Module: "adrs", Summary: "Preview ADR supersession blast radius", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "adr.accept", Method: "POST", Path: "/api/projects/{id}/adrs/{adrId}/accept", Module: "adrs", Summary: "Accept ADR and auto-spawn refactor backlog", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "task.listPaged", Method: "GET", Path: "/api/projects/{id}/tasks", Module: "kanban", Summary: "List Kanban tasks with progressive paging and per-status totals", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "task.create", Method: "POST", Path: "/api/projects/{id}/tasks", Module: "kanban", Summary: "Create Kanban task", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction},
	{ID: "task.bulkEdit", Method: "POST", Path: "/api/projects/{id}/tasks/bulk", Module: "kanban", Summary: "Preview or apply atomic/partial bulk task metadata edits", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "automation.list", Method: "GET", Path: "/api/projects/{id}/automations", Module: "automations", Summary: "List automation rules and loop/human-gate run logs", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "automation.upsert", Method: "POST", Path: "/api/projects/{id}/automations", Module: "automations", Summary: "Create or update project automation rule", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "automation.delete", Method: "DELETE", Path: "/api/projects/{id}/automations/{ruleId}", Module: "automations", Summary: "Delete project automation rule", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 204, AuditCapability: AuditTransaction},
	{ID: "automation.simulate", Method: "POST", Path: "/api/projects/{id}/automations/simulate", Module: "automations", Summary: "Simulate automation rules with loop breaker preview", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "task.transition", Method: "PATCH", Path: "/api/projects/{id}/tasks/{taskId}", Module: "kanban", Summary: "Transition Kanban task status, order, relations, and receipt", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
	{ID: "task.capsule", Method: "GET", Path: "/api/projects/{id}/tasks/{taskId}/capsule", Module: "kanban", Summary: "Preview compiled MCP context capsule", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "task.listComments", Method: "GET", Path: "/api/projects/{id}/tasks/{taskId}/comments", Module: "kanban", Summary: "List task comments and review notes", Audit: AuditNone, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditRead},
	{ID: "task.addComment", Method: "POST", Path: "/api/projects/{id}/tasks/{taskId}/comments", Module: "kanban", Summary: "Add comment or review note on a Kanban task", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction},
	{ID: "apikey.create", Method: "POST", Path: "/api/projects/{id}/api-keys", Module: "apikeys", Summary: "Create project-scoped MCP API key", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 201, AuditCapability: AuditTransaction, Live: true},
	{ID: "apikey.revoke", Method: "DELETE", Path: "/api/projects/{id}/api-keys/{keyId}", Module: "apikeys", Summary: "Revoke MCP API key", Audit: AuditRequired, Cache: CacheOff, Rate: RateInternal, Status: 204, AuditCapability: AuditTransaction, Live: true},
	{ID: "mcp.rpc", Method: "POST", Path: "/api/mcp", Module: "mcp", Summary: "Streamable HTTP MCP JSON-RPC 2.0 endpoint", Public: true, Audit: AuditOptional, Cache: CacheOff, Rate: RateInternal, Status: 200, AuditCapability: AuditTransaction},
}

func Resolve(c config.Config) (map[EndpointID]Endpoint, error) {
	result := make(map[EndpointID]Endpoint, len(Definitions))
	routes := map[string]struct{}{}
	for _, base := range Definitions {
		if _, exists := result[base.ID]; exists {
			return nil, fmt.Errorf("duplicate endpoint ID %s", base.ID)
		}
		key := base.Method + " " + base.Path
		if _, exists := routes[key]; exists {
			return nil, fmt.Errorf("duplicate route %s", key)
		}
		routes[key] = struct{}{}
		if _, ok := c.Rates[string(base.Rate)]; !ok {
			return nil, fmt.Errorf("missing rate group for %s", base.ID)
		}
		if override, ok := c.Policies[string(base.ID)]; ok {
			if override.Audit != "" {
				mode := AuditMode(override.Audit)
				if mode != AuditRequired && mode != AuditOptional && mode != AuditNone {
					return nil, fmt.Errorf("invalid audit policy for %s", base.ID)
				}
				if base.AuditCapability != AuditTransaction && mode == AuditRequired {
					return nil, fmt.Errorf("required GET audit producer missing for %s", base.ID)
				}
				if mode != AuditNone && base.AuditCapability == AuditUnsupported {
					return nil, fmt.Errorf("audit producer missing for %s", base.ID)
				}
				base.Audit = mode
			}
			if override.RateLimit != "" {
				group := RateGroup(override.RateLimit)
				if _, found := c.Rates[string(group)]; !found {
					return nil, fmt.Errorf("invalid rate group for %s", base.ID)
				}
				base.Rate = group
			}
			if override.Cache != "" {
				mode := CacheMode(override.Cache)
				if mode != CacheRead && mode != CacheOff {
					return nil, fmt.Errorf("invalid cache policy for %s", base.ID)
				}
				if base.Method != http.MethodGet && mode == CacheRead {
					return nil, errors.New("cache read only allowed for GET")
				}
				// File metadata needs a fresh uploader or root authorization check.
				if base.ID != "upload.get" {
					base.Cache = mode
				}
			}
		}
		result[base.ID] = base
	}
	for id := range c.Policies {
		if _, found := result[EndpointID(id)]; !found {
			return nil, fmt.Errorf("unknown endpoint policy override %s", id)
		}
	}
	return result, nil
}
