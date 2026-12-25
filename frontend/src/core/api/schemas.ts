import { z } from "zod";

// Zod compiles schemas with `new Function`, which the Content-Security-Policy blocks.
z.config({ jitless: true });

/**
 * The limits every backend enforces. docs/API-CONTRACT.md lists them, and the
 * backends' strict-validation check proves them. Change both sides together.
 */
export const LIMITS = {
  email: 255,
  passwordCharacters: 6,
  passwordBytes: 72,
  roleName: 64,
  permissionName: 128,
  title: 160,
  body: 4000,
  pageSize: 100,
  projectCode: 20,
  projectName: 140,
  projectDescription: 1000,
  docSlug: 80,
  docTitle: 200,
  docContent: 32000,
  frCode: 32,
  gherkinAc: 16000,
  adrTitle: 220,
  adrBody: 12000,
  taskTitle: 240,
  assigneeLabel: 120,
  apiKeyName: 100,
} as const;

const encoder = new TextEncoder();

function fitsPasswordHash(value: string): boolean {
  return encoder.encode(value).length <= LIMITS.passwordBytes;
}

function hasNoRepeats(values: readonly string[]): boolean {
  return new Set(values).size === values.length;
}

const email = z
  .string()
  .trim()
  .toLowerCase()
  .max(LIMITS.email, `Use at most ${LIMITS.email} characters`)
  .pipe(z.email("Enter an email address such as name@company.com"));

const newPassword = z
  .string()
  .min(
    LIMITS.passwordCharacters,
    `Use at least ${LIMITS.passwordCharacters} characters`,
  )
  .refine(fitsPasswordHash, `Use at most ${LIMITS.passwordBytes} bytes`);

function nameUpTo(maximum: number) {
  return z
    .string()
    .trim()
    .min(1, "Enter a name")
    .max(maximum, `Use at most ${maximum} characters`);
}

// Requests are strict: an unknown field is a bug here, and the backend rejects it.
export const credentials = z.strictObject({
  email,
  // Older accounts may have a longer password, so the server decides.
  password: z.string().min(1, "Enter your password"),
});

export const registration = z.strictObject({ email, password: newPassword });

export const newUser = z.strictObject({
  email,
  password: newPassword,
  roleId: z.guid("Choose a role"),
});

export const userChanges = z.strictObject({
  email,
  roleId: z.guid("Choose a role"),
});

export const roleName = z.strictObject({ name: nameUpTo(LIMITS.roleName) });

export const permissionName = z.strictObject({
  name: nameUpTo(LIMITS.permissionName),
});

export const roleGrants = z.strictObject({
  permissionIds: z
    .array(z.guid())
    .min(1, "Choose at least one permission")
    .refine(hasNoRepeats, "Choose each permission once"),
});

export const userListQuery = z.strictObject({
  page: z.int().min(1),
  limit: z.int().min(1).max(LIMITS.pageSize),
  search: z.string().trim().max(LIMITS.email).optional(),
  sortBy: z.enum(["email", "createdAt"]).optional(),
  orderBy: z.enum(["asc", "desc"]).optional(),
});

export const pageQuery = z.strictObject({ page: z.int().min(1) }).partial();

// Mini Kanban strict request schemas
export const newProject = z.strictObject({
  code: z
    .string()
    .trim()
    .toUpperCase()
    .min(2, "Use 2 to 20 characters")
    .max(LIMITS.projectCode)
    .regex(/^[A-Z0-9-]+$/, "Use uppercase letters, digits or hyphens"),
  name: nameUpTo(LIMITS.projectName),
  description: z.string().trim().max(LIMITS.projectDescription).optional(),
  wipLimit: z.int().min(1).max(50).optional(),
});

export const upsertDoc = z.strictObject({
  docType: z.enum(["PRD", "SRS", "OVERVIEW"]),
  slug: z
    .string()
    .trim()
    .toLowerCase()
    .min(2)
    .max(LIMITS.docSlug)
    .regex(/^[a-z0-9-]+$/, "Use lowercase letters, digits or hyphens"),
  title: nameUpTo(LIMITS.docTitle),
  contentMd: z
    .string()
    .trim()
    .min(1, "Enter document content")
    .max(LIMITS.docContent),
  changeSummary: z.string().trim().max(240).optional(),
  expectedVersion: z.int().min(0).optional(),
});

export const upsertRequirement = z.strictObject({
  code: z
    .string()
    .trim()
    .toUpperCase()
    .min(6)
    .max(LIMITS.frCode)
    .regex(/^FR-[A-Z0-9]+-[0-9]{3,4}$/, "Use format FR-MOD-001"),
  title: nameUpTo(LIMITS.docTitle),
  priority: z.enum(["P0", "P1", "P2"]),
  invariantsMd: z.string().trim().max(8000).optional(),
  gherkinAc: z
    .string()
    .trim()
    .min(1, "Enter Gherkin criteria")
    .max(LIMITS.gherkinAc),
});

export const upsertMockup = z.strictObject({
  code: z
    .string()
    .trim()
    .toUpperCase()
    .min(6)
    .max(20)
    .regex(/^MOCK-[0-9]{3,4}$/, "Use format MOCK-001"),
  title: nameUpTo(LIMITS.docTitle),
  assetKind: z
    .enum(["FIGCRAFT_LOCAL", "FIGCRAFT_SNAPSHOT_DB", "EXTERNAL_FIGMA"])
    .optional(),
  figcraftPath: z.string().trim().max(500).optional(),
  figcraftPage: z.string().trim().max(200).optional(),
  figcraftNodeId: z.string().trim().max(64).optional(),
  externalUrl: z.string().trim().max(500).optional(),
  uiStateContract: z.record(z.string(), z.string()).optional(),
});

export const adrOption = z.strictObject({
  title: z.string().trim().min(1),
  summary: z.string().trim().min(1),
  chosen: z.boolean(),
});

export const newAdr = z.strictObject({
  title: nameUpTo(LIMITS.adrTitle),
  status: z.enum(["DRAFT", "PROPOSED"]).optional(),
  supersedesAdrId: z.string().trim().max(64).optional(),
  contextMd: z.string().trim().min(1, "Enter context").max(LIMITS.adrBody),
  optionsConsidered: z
    .array(adrOption)
    .min(2, "Provide at least 2 options")
    .max(10),
  decisionMd: z.string().trim().min(1, "Enter decision").max(LIMITS.adrBody),
  consequencesMd: z
    .string()
    .trim()
    .min(1, "Enter consequences")
    .max(LIMITS.adrBody),
});

export const acceptAdr = z.strictObject({
  idempotencyKey: z.string().trim().max(120).optional(),
});

export const newTask = z.strictObject({
  taskType: z
    .enum(["FEATURE", "BUG", "REFACTOR", "DESIGN", "CHORE"])
    .optional(),
  title: nameUpTo(LIMITS.taskTitle),
  descriptionMd: z.string().trim().max(LIMITS.adrBody).optional(),
  acceptanceCriteriaMd: z.string().trim().max(LIMITS.adrBody).optional(),
  status: z.enum(["BACKLOG", "READY"]).optional(),
  priority: z.enum(["P0", "P1", "P2"]).optional(),
  assigneeUserId: z.string().trim().max(64).optional(),
  assigneeLabel: z.string().trim().max(LIMITS.assigneeLabel).optional(),
  frCodes: z.array(z.string()).max(20).optional(),
  adrCodes: z.array(z.string()).max(20).optional(),
  mockupCodes: z.array(z.string()).max(20).optional(),
});

export const transitionTask = z.strictObject({
  status: z.enum([
    "BACKLOG",
    "READY",
    "IN_PROGRESS",
    "BLOCKED",
    "IN_REVIEW",
    "DONE",
    "CANCELLED",
  ]),
  expectedVersion: z.int().min(0).optional(),
  blockedReason: z.string().trim().max(500).optional(),
  assigneeUserId: z.string().trim().max(64).optional(),
  assigneeLabel: z.string().trim().max(LIMITS.assigneeLabel).optional(),
  clearAssignee: z.boolean().optional(),
  touchedFiles: z.array(z.string()).max(100).optional(),
  verificationSummary: z.string().trim().max(1000).optional(),
  gitCommitSha: z.string().trim().max(64).optional(),
  compliedAdrCodes: z.array(z.string()).max(20).optional(),
});

export const memberRoles = ["OWNER", "ADMIN", "MEMBER", "VIEWER"] as const;

export const addProjectMember = z.strictObject({
  email,
  memberRole: z.enum(["ADMIN", "MEMBER", "VIEWER"]),
});

export const mcpScopes = [
  "read:specs",
  "read:tasks",
  "agent:implement",
  "agent:architect",
  "approve:adr",
] as const;

export const newApiKey = z.strictObject({
  name: nameUpTo(LIMITS.apiKeyName),
  scopes: z
    .array(z.enum(mcpScopes))
    .min(1, "Choose at least one MCP scope")
    .max(8)
    .refine(hasNoRepeats, "Choose each scope once"),
  expiresInDays: z.int().min(0).max(3650).optional(),
});

// Replies may gain fields, so unknown ones are dropped instead of rejected.
export const accessToken = z.object({ token: z.string().min(1) });

export const permission = z.object({ id: z.guid(), name: z.string() });

export const profile = z.object({
  id: z.guid(),
  email: z.string(),
  roleId: z.guid(),
  permissions: z.array(z.string()),
});

export const user = z.object({
  id: z.guid(),
  email: z.string(),
  roleId: z.guid(),
  role: z.object({ id: z.guid(), name: z.string() }),
});

export const role = z
  .object({
    id: z.guid(),
    name: z.string(),
    permissions: z.array(z.object({ permission })),
  })
  .transform(({ permissions, ...rest }) => ({
    ...rest,
    permissions: permissions.map((grant) => grant.permission),
  }));

export const project = z.object({
  id: z.guid(),
  code: z.string(),
  name: z.string(),
  description: z.string(),
  wipLimit: z.int(),
  taskCount: z.int(),
  activeAdrs: z.int(),
  driftCount: z.int(),
});

export const specDocument = z.object({
  id: z.guid(),
  projectId: z.guid(),
  docType: z.string(),
  slug: z.string(),
  title: z.string(),
  currentVersion: z.int(),
  contentMd: z.string(),
});

export const requirementNode = z.object({
  id: z.guid(),
  code: z.string(),
  title: z.string(),
  priority: z.string(),
  status: z.string(),
  invariantsMd: z.string(),
  gherkinAc: z.string(),
  version: z.int(),
});

export const adrReplyOption = z.object({
  title: z.string(),
  summary: z.string(),
  chosen: z.boolean(),
});

export const adr = z.object({
  id: z.guid(),
  code: z.string(),
  title: z.string(),
  status: z.string(),
  version: z.int(),
  supersedesAdrId: z.string(),
  supersededByAdrId: z.string(),
  contextMd: z.string(),
  optionsConsidered: z.array(adrReplyOption),
  decisionMd: z.string(),
  consequencesMd: z.string(),
});

export const mockupArtifact = z.object({
  id: z.guid(),
  code: z.string(),
  title: z.string(),
  assetKind: z.string(),
  figcraftPath: z.string(),
  figcraftPage: z.string(),
  figcraftNodeId: z.string(),
  figcraftUri: z.string(),
  externalUrl: z.string(),
  uiStateContract: z.record(z.string(), z.string()),
  version: z.int(),
});

export const task = z.object({
  id: z.guid(),
  code: z.string(),
  taskType: z.string(),
  title: z.string(),
  descriptionMd: z.string(),
  acceptanceCriteriaMd: z.string(),
  status: z.string(),
  priority: z.string(),
  driftStatus: z.string(),
  blockedReason: z.string(),
  version: z.int(),
  claimedByAgent: z.string(),
  leaseExpiresAt: z.string().optional(),
  assigneeUserId: z.string(),
  assigneeLabel: z.string(),
  frCodes: z.array(z.string()),
  adrCodes: z.array(z.string()),
  mockupCodes: z.array(z.string()),
  touchedFiles: z.array(z.string()),
  verificationSummary: z.string(),
  gitCommitSha: z.string(),
});

export const apiKeyView = z.object({
  id: z.guid(),
  name: z.string(),
  keyPrefix: z.string(),
  scopes: z.array(z.string()),
  expiresAt: z.string().optional(),
  revokedAt: z.string().optional(),
  lastUsedAt: z.string().optional(),
});

export const createApiKeyResult = z.object({
  key: apiKeyView,
  plaintextKey: z.string(),
});

export const agentAuditEntry = z.object({
  id: z.int(),
  apiKeyPrefix: z.string(),
  actorLabel: z.string(),
  actionOrTool: z.string(),
  entityCode: z.string(),
  outcomeStatus: z.string(),
  summary: z.string(),
});

export const projectMember = z.object({
  projectId: z.guid(),
  userId: z.guid(),
  email: z.string(),
  memberRole: z.string(),
});

export const progressMarkdownResult = z.object({
  projectCode: z.string(),
  markdown: z.string(),
  generatedAt: z.string(),
  activeAdrCount: z.int(),
  taskCounts: z.record(z.string(), z.int()),
});

export const projectWorkbench = z.object({
  project,
  viewerRole: z.string(),
  members: z.array(projectMember),
  documents: z.array(specDocument),
  requirements: z.array(requirementNode),
  adrs: z.array(adr),
  mockups: z.array(mockupArtifact),
  tasks: z.array(task),
  apiKeys: z.array(apiKeyView),
  auditLogs: z.array(agentAuditEntry),
});

export const adrImpactPreview = z.object({
  newAdrCode: z.string(),
  oldAdrCode: z.string(),
  refactorToSpawn: z.int(),
  wipToBlock: z.int(),
  readyToRelink: z.int(),
  touchedFiles: z.array(z.string()),
  impactedTasks: z.array(
    z.object({
      taskCode: z.string(),
      title: z.string(),
      priorStatus: z.string(),
      plannedAction: z.string(),
      touchedFiles: z.array(z.string()),
    }),
  ),
});

export const adrAcceptOutcome = z.object({
  adr,
  supersededAdrCode: z.string(),
  spawnedTaskCodes: z.array(z.string()),
  blockedTaskCodes: z.array(z.string()),
  impact: adrImpactPreview,
});

export const taskCapsule = z.object({
  task,
  activeAdrs: z.array(adr),
  excludedSupersededAdrs: z.array(z.string()),
  requirements: z.array(requirementNode),
  mockups: z.array(mockupArtifact),
  payloadBytes: z.int(),
});

export const pageMeta = z.object({
  page: z.int(),
  limit: z.int(),
  totalItems: z.int(),
  totalPages: z.int(),
  hasNextPage: z.boolean(),
  hasPrevPage: z.boolean(),
});

export const saved = z.object({ id: z.guid() });
/** For endpoints without a request part, such as a GET body. */
export const none = z.undefined();
/** For replies the interface does not read, including 204. */
export const ignored = z.unknown().transform(() => undefined);

export type Credentials = z.output<typeof credentials>;
export type Registration = z.output<typeof registration>;
export type NewUser = z.output<typeof newUser>;
export type UserChanges = z.output<typeof userChanges>;
export type NameInput = z.output<typeof roleName>;
export type UserListQuery = z.output<typeof userListQuery>;
export type Permission = z.output<typeof permission>;
export type Profile = z.output<typeof profile>;
export type User = z.output<typeof user>;
export type Role = z.output<typeof role>;
export type PageMeta = z.output<typeof pageMeta>;
export type Project = z.output<typeof project>;
export type SpecDocument = z.output<typeof specDocument>;
export type RequirementNode = z.output<typeof requirementNode>;
export type ADR = z.output<typeof adr>;
export type MockupArtifact = z.output<typeof mockupArtifact>;
export type Task = z.output<typeof task>;
export type APIKeyView = z.output<typeof apiKeyView>;
export type CreateAPIKeyResult = z.output<typeof createApiKeyResult>;
export type ProjectWorkbench = z.output<typeof projectWorkbench>;
export type ProjectMember = z.output<typeof projectMember>;
export type ProgressMarkdownResult = z.output<typeof progressMarkdownResult>;
export type ADRImpactPreview = z.output<typeof adrImpactPreview>;
export type TaskCapsule = z.output<typeof taskCapsule>;
