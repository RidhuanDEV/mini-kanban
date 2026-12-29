import { z } from "zod";
import * as schema from "./schemas";

export const PERMISSIONS = {
  users: "manage_users",
  roles: "manage_roles",
  permissions: "manage_permissions",
} as const;

type PermissionName = (typeof PERMISSIONS)[keyof typeof PERMISSIONS];
/** `session` needs a signed-in user. A permission name also needs that grant. */
export type Access = "public" | "session" | PermissionName;

/** What each cached resource holds. Query keys start with its name. */
interface Resources {
  readonly session: schema.Profile;
  readonly users: schema.User;
  readonly roles: schema.Role;
  readonly permissions: schema.Permission;
  readonly projects: schema.Project;
  readonly capsules: schema.TaskCapsule;
  readonly comments: schema.TaskComment;
  readonly impacts: schema.ADRImpactPreview;
  readonly progress: schema.ProgressMarkdownResult;
}
export type Resource = keyof Resources;

type Method = "GET" | "POST" | "PATCH" | "DELETE";

export interface Endpoint<
  Path extends string,
  Body extends z.ZodType,
  Query extends z.ZodType,
  Data extends z.ZodType,
> {
  readonly method: Method;
  readonly path: Path;
  readonly access: Access;
  readonly resource: Resource;
  readonly body: Body;
  readonly query: Query;
  readonly data: Data;
  /** Cached resources that a successful write makes outdated. */
  readonly changes: readonly Resource[];
}

/** Checks the definition and keeps its exact types. */
function define<
  const Path extends `/api/${string}`,
  Body extends z.ZodType,
  Query extends z.ZodType,
  Data extends z.ZodType,
>(
  endpoint: Endpoint<Path, Body, Query, Data>,
): Endpoint<Path, Body, Query, Data> {
  return endpoint;
}

const reads = {
  method: "GET",
  body: schema.none,
  changes: [],
} as const;

/**
 * Every request the interface can make. Each entry matches one endpoint in the
 * backend's registry. Add an endpoint here before calling it.
 */
export const endpoints = {
  session: {
    register: define({
      method: "POST",
      path: "/api/auth/register",
      access: "public",
      resource: "session",
      body: schema.registration,
      query: schema.none,
      data: schema.saved,
      changes: ["users"],
    }),
    login: define({
      method: "POST",
      path: "/api/auth/login",
      access: "public",
      resource: "session",
      body: schema.credentials,
      query: schema.none,
      data: schema.accessToken,
      changes: [],
    }),
    // The refresh token travels in an httpOnly cookie, so the body stays empty.
    refresh: define({
      method: "POST",
      path: "/api/auth/refresh",
      access: "public",
      resource: "session",
      body: z.strictObject({}),
      query: schema.none,
      data: schema.accessToken,
      changes: [],
    }),
    logout: define({
      method: "POST",
      path: "/api/auth/logout",
      access: "public",
      resource: "session",
      body: z.strictObject({}),
      query: schema.none,
      data: schema.ignored,
      changes: [],
    }),
    me: define({
      ...reads,
      path: "/api/auth/me",
      access: "session",
      resource: "session",
      query: schema.none,
      data: schema.profile,
    }),
  },
  projects: {
    list: define({
      ...reads,
      path: "/api/projects",
      access: "session",
      resource: "projects",
      query: schema.none,
      data: z.array(schema.project),
    }),
    create: define({
      method: "POST",
      path: "/api/projects",
      access: "session",
      resource: "projects",
      body: schema.newProject,
      query: schema.none,
      data: schema.project,
      changes: ["projects"],
    }),
    updateSettings: define({
      method: "PATCH",
      path: "/api/projects/{id}",
      access: "session",
      resource: "projects",
      body: schema.updateProjectSettings,
      query: schema.none,
      data: schema.project,
      changes: ["projects", "progress"],
    }),
    overview: define({
      ...reads,
      path: "/api/projects/{id}",
      access: "session",
      resource: "projects",
      query: schema.none,
      data: schema.projectWorkbench,
    }),
    addMember: define({
      method: "POST",
      path: "/api/projects/{id}/members",
      access: "session",
      resource: "projects",
      body: schema.addProjectMember,
      query: schema.none,
      data: schema.projectMember,
      changes: ["projects", "progress"],
    }),
    removeMember: define({
      method: "DELETE",
      path: "/api/projects/{id}/members/{userId}",
      access: "session",
      resource: "projects",
      body: schema.none,
      query: schema.none,
      data: schema.ignored,
      changes: ["projects", "progress"],
    }),
    progressMd: define({
      ...reads,
      path: "/api/projects/{id}/progress-md",
      access: "session",
      resource: "progress",
      query: schema.none,
      data: schema.progressMarkdownResult,
    }),
    events: define({
      ...reads,
      path: "/api/projects/{id}/events",
      access: "session",
      resource: "projects",
      query: schema.none,
      data: schema.ignored,
    }),
    upsertEpic: define({
      method: "POST",
      path: "/api/projects/{id}/epics",
      access: "session",
      resource: "projects",
      body: schema.upsertEpic,
      query: schema.none,
      data: schema.epic,
      changes: ["projects", "progress"],
    }),
    upsertSprint: define({
      method: "POST",
      path: "/api/projects/{id}/sprints",
      access: "session",
      resource: "projects",
      body: schema.upsertSprint,
      query: schema.none,
      data: schema.sprint,
      changes: ["projects", "progress"],
    }),
    upsertErd: define({
      method: "POST",
      path: "/api/projects/{id}/erd-entities",
      access: "session",
      resource: "projects",
      body: schema.upsertErdEntity,
      query: schema.none,
      data: schema.erdEntity,
      changes: ["projects", "capsules", "progress"],
    }),
    upsertApiContract: define({
      method: "POST",
      path: "/api/projects/{id}/api-contracts",
      access: "session",
      resource: "projects",
      body: schema.upsertApiContract,
      query: schema.none,
      data: schema.apiContract,
      changes: ["projects", "capsules", "progress"],
    }),
    upsertDoc: define({
      method: "POST",
      path: "/api/projects/{id}/documents",
      access: "session",
      resource: "projects",
      body: schema.upsertDoc,
      query: schema.none,
      data: schema.specDocument,
      changes: ["projects", "capsules"],
    }),
    upsertRequirement: define({
      method: "POST",
      path: "/api/projects/{id}/requirements",
      access: "session",
      resource: "projects",
      body: schema.upsertRequirement,
      query: schema.none,
      data: schema.requirementNode,
      changes: ["projects", "capsules"],
    }),
    upsertMockup: define({
      method: "POST",
      path: "/api/projects/{id}/mockups",
      access: "session",
      resource: "projects",
      body: schema.upsertMockup,
      query: schema.none,
      data: schema.mockupArtifact,
      changes: ["projects", "capsules"],
    }),
    createAdr: define({
      method: "POST",
      path: "/api/projects/{id}/adrs",
      access: "session",
      resource: "projects",
      body: schema.newAdr,
      query: schema.none,
      data: schema.adr,
      changes: ["projects", "impacts"],
    }),
    previewImpact: define({
      ...reads,
      path: "/api/projects/{id}/adrs/{adrId}/impact",
      access: "session",
      resource: "impacts",
      query: schema.none,
      data: schema.adrImpactPreview,
    }),
    acceptAdr: define({
      method: "POST",
      path: "/api/projects/{id}/adrs/{adrId}/accept",
      access: "session",
      resource: "projects",
      body: schema.acceptAdr,
      query: schema.none,
      data: schema.adrAcceptOutcome,
      changes: ["projects", "capsules", "impacts"],
    }),
    createTask: define({
      method: "POST",
      path: "/api/projects/{id}/tasks",
      access: "session",
      resource: "projects",
      body: schema.newTask,
      query: schema.none,
      data: schema.task,
      changes: ["projects", "impacts", "progress"],
    }),
    transitionTask: define({
      method: "PATCH",
      path: "/api/projects/{id}/tasks/{taskId}",
      access: "session",
      resource: "projects",
      body: schema.transitionTask,
      query: schema.none,
      data: schema.task,
      changes: ["projects", "capsules", "comments", "impacts", "progress"],
    }),
    capsule: define({
      ...reads,
      path: "/api/projects/{id}/tasks/{taskId}/capsule",
      access: "session",
      resource: "capsules",
      query: schema.none,
      data: schema.taskCapsule,
    }),
    listTaskComments: define({
      ...reads,
      path: "/api/projects/{id}/tasks/{taskId}/comments",
      access: "session",
      resource: "comments",
      query: schema.none,
      data: z.array(schema.taskComment),
    }),
    addTaskComment: define({
      method: "POST",
      path: "/api/projects/{id}/tasks/{taskId}/comments",
      access: "session",
      resource: "comments",
      body: schema.addTaskComment,
      query: schema.none,
      data: schema.taskComment,
      changes: ["comments", "projects"],
    }),
    createApiKey: define({
      method: "POST",
      path: "/api/projects/{id}/api-keys",
      access: "session",
      resource: "projects",
      body: schema.newApiKey,
      query: schema.none,
      data: schema.createApiKeyResult,
      changes: ["projects"],
    }),
    revokeApiKey: define({
      method: "DELETE",
      path: "/api/projects/{id}/api-keys/{keyId}",
      access: "session",
      resource: "projects",
      body: schema.none,
      query: schema.none,
      data: schema.ignored,
      changes: ["projects"],
    }),
  },
  users: {
    list: define({
      ...reads,
      path: "/api/users",
      access: PERMISSIONS.users,
      resource: "users",
      query: schema.userListQuery,
      data: z.array(schema.user),
    }),
    create: define({
      method: "POST",
      path: "/api/users",
      access: PERMISSIONS.users,
      resource: "users",
      body: schema.newUser,
      query: schema.none,
      data: schema.saved,
      changes: ["users"],
    }),
    update: define({
      method: "PATCH",
      path: "/api/users/{id}",
      access: PERMISSIONS.users,
      resource: "users",
      body: schema.userChanges,
      query: schema.none,
      data: schema.ignored,
      changes: ["users", "session"],
    }),
    remove: define({
      method: "DELETE",
      path: "/api/users/{id}",
      access: PERMISSIONS.users,
      resource: "users",
      body: schema.none,
      query: schema.none,
      data: schema.ignored,
      changes: ["users"],
    }),
  },
  roles: {
    list: define({
      ...reads,
      path: "/api/roles",
      access: PERMISSIONS.roles,
      resource: "roles",
      query: schema.pageQuery,
      data: z.array(schema.role),
    }),
    create: define({
      method: "POST",
      path: "/api/roles",
      access: PERMISSIONS.roles,
      resource: "roles",
      body: schema.roleName,
      query: schema.none,
      data: schema.saved,
      changes: ["roles"],
    }),
    rename: define({
      method: "PATCH",
      path: "/api/roles/{id}",
      access: PERMISSIONS.roles,
      resource: "roles",
      body: schema.roleName,
      query: schema.none,
      data: schema.ignored,
      changes: ["roles", "users"],
    }),
    remove: define({
      method: "DELETE",
      path: "/api/roles/{id}",
      access: PERMISSIONS.roles,
      resource: "roles",
      body: schema.none,
      query: schema.none,
      data: schema.ignored,
      changes: ["roles"],
    }),
    grant: define({
      method: "POST",
      path: "/api/roles/{id}/permissions",
      access: PERMISSIONS.roles,
      resource: "roles",
      body: schema.roleGrants,
      query: schema.none,
      data: schema.ignored,
      changes: ["roles", "session"],
    }),
  },
  permissions: {
    list: define({
      ...reads,
      path: "/api/permissions",
      access: PERMISSIONS.permissions,
      resource: "permissions",
      query: schema.pageQuery,
      data: z.array(schema.permission),
    }),
    create: define({
      method: "POST",
      path: "/api/permissions",
      access: PERMISSIONS.permissions,
      resource: "permissions",
      body: schema.permissionName,
      query: schema.none,
      data: schema.saved,
      // The backend also grants it to every role that manages permissions.
      changes: ["permissions", "roles", "session"],
    }),
    rename: define({
      method: "PATCH",
      path: "/api/permissions/{id}",
      access: PERMISSIONS.permissions,
      resource: "permissions",
      body: schema.permissionName,
      query: schema.none,
      data: schema.ignored,
      changes: ["permissions", "roles", "session"],
    }),
    remove: define({
      method: "DELETE",
      path: "/api/permissions/{id}",
      access: PERMISSIONS.permissions,
      resource: "permissions",
      body: schema.none,
      query: schema.none,
      data: schema.ignored,
      changes: ["permissions", "roles", "session"],
    }),
  },
} as const;
