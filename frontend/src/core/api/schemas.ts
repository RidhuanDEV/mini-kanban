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

export const policyProfiles = [
  "GENERAL",
  "SOLO_STRICT",
  "STAGED_APPROVAL",
] as const;

export const batchPolicy = z.strictObject({
  maxSp: z.int().min(1).max(200),
  maxLightTasks: z.int().min(1).max(50),
  maxHeavyTasks: z.int().min(1).max(20),
  heavySpThreshold: z.int().min(1).max(100),
  lightLabels: z.array(z.string().trim().min(1).max(40)).max(20),
  requireEstimate: z.boolean(),
});

export const columnConfigItem = z.strictObject({
  status: z.enum([
    "BACKLOG",
    "READY",
    "IN_PROGRESS",
    "BLOCKED",
    "IN_REVIEW",
    "DONE",
  ]),
  label: z.string().trim().min(1).max(40),
  enabled: z.boolean(),
  wipLimit: z.int().min(0).max(50).optional(),
});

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
  figcraftDir: z.string().trim().max(300).optional(),
  requireFigcraftOnUi: z.boolean().optional(),
  repoUrl: z.string().trim().max(300).optional(),
  defaultBranch: z.string().trim().max(80).optional(),
  defaultDodTemplate: z
    .array(z.string().trim().min(1).max(200))
    .max(20)
    .optional(),
  leaseTtlMinutes: z.int().min(5).max(240).optional(),
  customLabels: z.array(z.string().trim().min(1).max(40)).max(30).optional(),
  policyProfile: z.enum(policyProfiles).optional(),
  batchPolicy: batchPolicy.optional(),
});

export const updateProjectSettings = z.strictObject({
  name: nameUpTo(LIMITS.projectName).optional(),
  description: z.string().trim().max(LIMITS.projectDescription).optional(),
  wipLimit: z.int().min(1).max(50).optional(),
  figcraftDir: z.string().trim().max(300).optional(),
  requireFigcraftOnUi: z.boolean().optional(),
  repoUrl: z.string().trim().max(300).optional(),
  defaultBranch: z.string().trim().max(80).optional(),
  defaultDodTemplate: z
    .array(z.string().trim().min(1).max(200))
    .max(20)
    .optional(),
  leaseTtlMinutes: z.int().min(5).max(240).optional(),
  customLabels: z.array(z.string().trim().min(1).max(40)).max(30).optional(),
  policyProfile: z.enum(policyProfiles).optional(),
  batchPolicy: batchPolicy.optional(),
});

export const setMockupLifecycle = z.strictObject({
  lifecycleStatus: z.enum(["ACTIVE", "ARCHIVED"]),
});

export const migrateMockups = z.strictObject({
  dryRun: z.boolean().optional(),
  oldFigcraftPath: z.string().trim().max(500).optional(),
  newFigcraftPath: z.string().trim().min(1).max(500),
  nodeMappings: z.record(z.string(), z.string()).optional(),
  expectedMockupVersions: z.record(z.string(), z.int().min(1)).optional(),
  expectedTaskVersions: z.record(z.string(), z.int().min(1)).optional(),
});

export const validateBatch = z.strictObject({
  taskCodes: z.array(z.string().trim().min(1).max(32)).min(1).max(50),
});

export const approveArtifact = z.strictObject({
  artifactKind: z.enum(["DOCUMENT", "MOCKUP", "ERD"]),
  artifactCode: z.string().trim().min(1).max(80),
  expectedVersion: z.int().min(0).optional(),
  note: z.string().trim().max(500).optional(),
});

export const bulkTaskEditItem = z.strictObject({
  taskCode: z.string().trim().min(1).max(32),
  expectedVersion: z.int().min(0),
  priority: z.enum(["P0", "P1", "P2"]).optional(),
  sprintCode: z.string().trim().max(32).optional(),
  epicCode: z.string().trim().max(32).optional(),
  assigneeLabel: z.string().trim().max(LIMITS.assigneeLabel).optional(),
  storyPoints: z.int().min(0).max(100).optional(),
  addLabels: z.array(z.string().trim().min(1).max(40)).max(20).optional(),
  removeLabels: z.array(z.string().trim().min(1).max(40)).max(20).optional(),
  labels: z.array(z.string().trim().min(1).max(40)).max(20).optional(),
});

export const bulkEditTasks = z.strictObject({
  dryRun: z.boolean().optional(),
  mode: z.enum(["ATOMIC", "PARTIAL"]).optional(),
  items: z.array(bulkTaskEditItem).min(1).max(100),
});

export const importProjectConfig = z.strictObject({
  schemaVersion: z.string().trim().max(64).optional(),
  exportedAt: z.string().optional(),
  projectCode: z.string().trim().max(20).optional(),
  name: z.string().trim().max(LIMITS.projectName).optional(),
  description: z.string().trim().max(LIMITS.projectDescription).optional(),
  wipLimit: z.int().min(1).max(50).optional(),
  requireFigcraftOnUi: z.boolean().optional(),
  defaultBranch: z.string().trim().max(80).optional(),
  defaultDodTemplate: z
    .array(z.string().trim().min(1).max(200))
    .max(20)
    .optional(),
  leaseTtlMinutes: z.int().min(5).max(240).optional(),
  customLabels: z.array(z.string().trim().min(1).max(40)).max(30).optional(),
  policyProfile: z.enum(policyProfiles).optional(),
  batchPolicy: batchPolicy.optional(),
  columnConfig: z.array(columnConfigItem).max(10).optional(),
});

export const updateColumns = z.strictObject({
  columns: z.array(columnConfigItem).min(1).max(10),
  statusMapping: z.record(z.string(), z.string()).optional(),
});

export const automationCondition = z.strictObject({
  status: z.string().trim().max(24).optional(),
  priority: z.string().trim().max(8).optional(),
  label: z.string().trim().max(40).optional(),
  taskType: z.string().trim().max(24).optional(),
});

export const automationAction = z.strictObject({
  type: z.string().trim().min(1).max(40),
  value: z.string().trim().min(1).max(300),
});

export const upsertAutomationRule = z.strictObject({
  id: z.string().trim().max(64).optional(),
  name: z.string().trim().min(1).max(120),
  enabled: z.boolean(),
  triggerEvent: z.enum([
    "TASK_MOVED",
    "TASK_CREATED",
    "TASK_BLOCKED",
    "LABEL_ADDED",
  ]),
  condition: automationCondition.optional(),
  action: automationAction,
});

export const simulateAutomation = z.strictObject({
  triggerEvent: z.enum([
    "TASK_MOVED",
    "TASK_CREATED",
    "TASK_BLOCKED",
    "LABEL_ADDED",
  ]),
  taskCode: z.string().trim().max(32).optional(),
  targetStatus: z.string().trim().max(24).optional(),
  addedLabel: z.string().trim().max(40).optional(),
  recordLog: z.boolean().optional(),
});

export const portfolioQuery = z
  .strictObject({
    q: z.string().trim().max(120),
    status: z.string().trim().max(24),
  })
  .partial();

export const pagedTasksQuery = z
  .strictObject({
    status: z.string().trim().max(24),
    q: z.string().trim().max(120),
    limit: z.int().min(1).max(200),
    offset: z.int().min(0),
  })
  .partial();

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

export const checklistItem = z.strictObject({
  id: z.string().trim().min(1).max(64),
  label: z.string().trim().min(1).max(240),
  done: z.boolean(),
});

export const erdColumn = z.strictObject({
  name: z.string().trim().min(1).max(64),
  dataType: z.string().trim().min(1).max(64),
  primaryKey: z.boolean(),
  foreignKey: z.string().trim().max(120),
  nullable: z.boolean(),
  unique: z.boolean(),
  defaultVal: z.string().trim().max(120),
});

export const erdIndex = z.strictObject({
  name: z.string().trim().min(1).max(80),
  columns: z.array(z.string().trim().min(1)).max(16),
  unique: z.boolean(),
  where: z.string().trim().max(240),
});

export const erdRelation = z.strictObject({
  targetEntity: z.string().trim().min(1).max(64),
  cardinality: z.enum(["1:1", "1:N", "N:M"]),
  label: z.string().trim().max(80),
});

export const upsertEpic = z.strictObject({
  code: z.string().trim().max(32).optional(),
  title: nameUpTo(LIMITS.docTitle),
  descriptionMd: z.string().trim().max(8000).optional(),
  status: z.enum(["OPEN", "IN_PROGRESS", "DONE", "CANCELLED"]).optional(),
  priority: z.enum(["P0", "P1", "P2"]).optional(),
});

export const upsertSprint = z.strictObject({
  code: z.string().trim().max(32).optional(),
  name: nameUpTo(LIMITS.projectName),
  goalMd: z.string().trim().max(4000).optional(),
  status: z.enum(["PLANNING", "ACTIVE", "CLOSED"]).optional(),
  startDate: z.string().trim().max(20).optional(),
  endDate: z.string().trim().max(20).optional(),
  capacityPoints: z.int().min(0).max(500).optional(),
  retroSummaryMd: z.string().trim().max(8000).optional(),
  retroActions: z.array(z.string().trim().min(1).max(240)).max(40).optional(),
});

export const upsertErdEntity = z.strictObject({
  code: z
    .string()
    .trim()
    .toUpperCase()
    .min(5)
    .max(44)
    .regex(/^ERD-[A-Z0-9_-]{2,40}$/, "Use format ERD-USERS"),
  tableName: z
    .string()
    .trim()
    .toLowerCase()
    .min(2)
    .max(63)
    .regex(/^[a-z][a-z0-9_]{1,62}$/, "Use lowercase snake_case"),
  descriptionMd: z.string().trim().max(4000).optional(),
  rlsEnabled: z.boolean(),
  columns: z.array(erdColumn).max(80),
  indexes: z.array(erdIndex).max(40).optional(),
  relations: z.array(erdRelation).max(40).optional(),
  posX: z.int().optional(),
  posY: z.int().optional(),
});

export const upsertApiContract = z.strictObject({
  code: z
    .string()
    .trim()
    .toUpperCase()
    .min(5)
    .max(44)
    .regex(/^API-[A-Z0-9-]{2,40}$/, "Use format API-AUTH-LOGIN"),
  method: z.enum(["GET", "POST", "PUT", "PATCH", "DELETE"]),
  path: z.string().trim().min(1).max(200),
  summary: z.string().trim().min(1).max(240),
  authPolicy: z.string().trim().max(120).optional(),
  requestSchemaMd: z.string().trim().max(8000).optional(),
  responseSchemaMd: z.string().trim().max(8000).optional(),
  errorCodes: z.array(z.int().min(100).max(599)).max(20).optional(),
  frCodes: z.array(z.string()).max(20).optional(),
  erdCodes: z.array(z.string()).max(20).optional(),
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
  epicCode: z.string().trim().max(32).optional(),
  sprintCode: z.string().trim().max(32).optional(),
  storyPoints: z.int().min(0).max(100).optional(),
  dependsOnCodes: z.array(z.string()).max(20).optional(),
  erdCodes: z.array(z.string()).max(20).optional(),
  apiCodes: z.array(z.string()).max(20).optional(),
  dodChecklist: z.array(checklistItem).max(30).optional(),
  frCodes: z.array(z.string()).max(20).optional(),
  adrCodes: z.array(z.string()).max(20).optional(),
  mockupCodes: z.array(z.string()).max(20).optional(),
  labels: z.array(z.string().trim().min(1).max(40)).max(20).optional(),
});

export const taskPlacement = z.strictObject({
  mode: z.enum(["first", "last", "before", "after"]),
  anchorCode: z.string().trim().max(32).optional(),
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
  expectedOrderVersion: z.int().min(0).optional(),
  placement: taskPlacement.optional(),
  idempotencyKey: z.string().trim().max(120).optional(),
  transitionReason: z.string().trim().max(500).optional(),
  releaseLease: z.boolean().optional(),
  blockedReason: z.string().trim().max(500).optional(),
  taskType: z
    .enum(["FEATURE", "BUG", "REFACTOR", "DESIGN", "CHORE"])
    .optional(),
  priority: z.enum(["P0", "P1", "P2"]).optional(),
  title: nameUpTo(LIMITS.taskTitle).optional(),
  descriptionMd: z.string().trim().max(LIMITS.adrBody).optional(),
  acceptanceCriteriaMd: z.string().trim().max(LIMITS.adrBody).optional(),
  labels: z.array(z.string().trim().min(1).max(40)).max(20).optional(),
  assigneeUserId: z.string().trim().max(64).optional(),
  assigneeLabel: z.string().trim().max(LIMITS.assigneeLabel).optional(),
  clearAssignee: z.boolean().optional(),
  reviewerLabel: z.string().trim().max(LIMITS.assigneeLabel).optional(),
  epicCode: z.string().trim().max(32).optional(),
  sprintCode: z.string().trim().max(32).optional(),
  storyPoints: z.int().min(0).max(100).optional(),
  dependsOnCodes: z.array(z.string()).max(20).optional(),
  frCodes: z.array(z.string()).max(20).optional(),
  adrCodes: z.array(z.string()).max(20).optional(),
  mockupCodes: z.array(z.string()).max(20).optional(),
  erdCodes: z.array(z.string()).max(20).optional(),
  apiCodes: z.array(z.string()).max(20).optional(),
  dodChecklist: z.array(checklistItem).max(30).optional(),
  touchedFiles: z.array(z.string()).max(100).optional(),
  verificationSummary: z.string().trim().max(1000).optional(),
  gitCommitSha: z.string().trim().max(64).optional(),
  compliedAdrCodes: z.array(z.string()).max(20).optional(),
});

export const addTaskComment = z.strictObject({
  bodyMd: z.string().trim().min(1, "Masukkan isi komentar").max(4000),
  kind: z
    .enum([
      "COMMENT",
      "REVISION_REQUEST",
      "BLOCK_NOTE",
      "REOPEN_NOTE",
      "APPROVAL_NOTE",
    ])
    .optional(),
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

export const batchPolicyReply = z.object({
  maxSp: z.int().default(21),
  maxLightTasks: z.int().default(4),
  maxHeavyTasks: z.int().default(1),
  heavySpThreshold: z.int().default(8),
  lightLabels: z.array(z.string()).default(["light", "chore"]),
  requireEstimate: z.boolean().default(false),
});

export const columnConfigItemReply = z.object({
  status: z.string(),
  label: z.string(),
  enabled: z.boolean(),
  wipLimit: z.int().optional(),
});

export const project = z.object({
  id: z.guid(),
  code: z.string(),
  name: z.string(),
  description: z.string(),
  wipLimit: z.int(),
  figcraftDir: z.string().default(""),
  requireFigcraftOnUi: z.boolean().default(true),
  repoUrl: z.string().default(""),
  defaultBranch: z.string().default("main"),
  defaultDodTemplate: z.array(z.string()).default([]),
  leaseTtlMinutes: z.int().default(30),
  customLabels: z.array(z.string()).default([]),
  policyProfile: z.string().default("GENERAL"),
  batchPolicy: batchPolicyReply.default({
    maxSp: 21,
    maxLightTasks: 4,
    maxHeavyTasks: 1,
    heavySpThreshold: 8,
    lightLabels: ["light", "chore"],
    requireEstimate: false,
  }),
  columnConfig: z.array(columnConfigItemReply).default([]),
  orderVersion: z.int().default(1),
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
  lifecycleStatus: z.string().default("ACTIVE"),
  figcraftPath: z.string(),
  figcraftPage: z.string(),
  figcraftNodeId: z.string(),
  figcraftUri: z.string(),
  externalUrl: z.string(),
  uiStateContract: z.record(z.string(), z.string()),
  version: z.int(),
});

export const artifactApproval = z.object({
  id: z.guid(),
  projectId: z.guid(),
  artifactKind: z.string(),
  artifactCode: z.string(),
  approvedVersion: z.int(),
  currentVersion: z.int(),
  status: z.string(),
  approverUserId: z.string(),
  approverLabel: z.string(),
  note: z.string(),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const checklistItemReply = z.object({
  id: z.string(),
  label: z.string(),
  done: z.boolean(),
});

export const epic = z.object({
  id: z.guid(),
  code: z.string(),
  title: z.string(),
  descriptionMd: z.string(),
  status: z.string(),
  priority: z.string(),
});

export const sprint = z.object({
  id: z.guid(),
  code: z.string(),
  name: z.string(),
  goalMd: z.string(),
  status: z.string(),
  startDate: z.string(),
  endDate: z.string(),
  capacityPoints: z.int(),
  retroSummaryMd: z.string(),
  retroActions: z.array(z.string()),
});

export const erdEntity = z.object({
  id: z.guid(),
  code: z.string(),
  tableName: z.string(),
  descriptionMd: z.string(),
  rlsEnabled: z.boolean(),
  columns: z.array(
    z.object({
      name: z.string(),
      dataType: z.string(),
      primaryKey: z.boolean(),
      foreignKey: z.string(),
      nullable: z.boolean(),
      unique: z.boolean(),
      defaultVal: z.string(),
    }),
  ),
  indexes: z.array(
    z.object({
      name: z.string(),
      columns: z.array(z.string()),
      unique: z.boolean(),
      where: z.string(),
    }),
  ),
  relations: z.array(
    z.object({
      targetEntity: z.string(),
      cardinality: z.string(),
      label: z.string(),
    }),
  ),
  posX: z.int(),
  posY: z.int(),
  version: z.int(),
});

export const apiContract = z.object({
  id: z.guid(),
  code: z.string(),
  method: z.string(),
  path: z.string(),
  summary: z.string(),
  authPolicy: z.string(),
  requestSchemaMd: z.string(),
  responseSchemaMd: z.string(),
  errorCodes: z.array(z.int()),
  frCodes: z.array(z.string()),
  erdCodes: z.array(z.string()),
  version: z.int(),
});

export const sprintMetrics = z.object({
  activeSprintCode: z.string(),
  totalPoints: z.int(),
  completedPoints: z.int(),
  remainingPoints: z.int(),
  avgCycleTimeHrs: z.number(),
  cycleTimeP50Hrs: z.number().default(0),
  cycleTimeP85Hrs: z.number().default(0),
  cycleTimeSampleSize: z.int().default(0),
  activeWipCount: z.int().default(0),
  inFlowWipCount: z.int().default(0),
  blockedCount: z.int().default(0),
  reviewCount: z.int().default(0),
  oldestReviewAgeHrs: z.number().default(0),
  oldestBlockedAgeHrs: z.number().default(0),
  completedUniqueCount: z.int().default(0),
  completedEventsCount: z.int().default(0),
  reopenEventsCount: z.int().default(0),
  cancelledCount: z.int().default(0),
  refactorRatioPct: z.number(),
  rtmCoveragePct: z.number(),
  burndown: z.array(
    z.object({ day: z.int(), ideal: z.int(), remaining: z.int() }),
  ),
  velocity: z.array(
    z.object({
      sprintCode: z.string(),
      committed: z.int(),
      completed: z.int(),
    }),
  ),
});

export const rtmRow = z.object({
  frCode: z.string(),
  frTitle: z.string(),
  priority: z.string(),
  apiCodes: z.array(z.string()),
  erdCodes: z.array(z.string()),
  mockCodes: z.array(z.string()),
  taskCodes: z.array(z.string()),
  doneTasks: z.int(),
  totalTasks: z.int(),
  status: z.string(),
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
  position: z.int().default(0),
  reopenCount: z.int().default(0),
  statusChangedAt: z.string().default(""),
  reviewerLabel: z.string().default(""),
  claimedByAgent: z.string(),
  leaseExpiresAt: z.string().optional(),
  assigneeUserId: z.string(),
  assigneeLabel: z.string(),
  epicCode: z.string().default(""),
  sprintCode: z.string().default(""),
  storyPoints: z.int().default(0),
  dependsOnCodes: z.array(z.string()).default([]),
  erdCodes: z.array(z.string()).default([]),
  apiCodes: z.array(z.string()).default([]),
  dodChecklist: z.array(checklistItemReply).default([]),
  startedAt: z.string().optional(),
  completedAt: z.string().optional(),
  frCodes: z.array(z.string()),
  adrCodes: z.array(z.string()),
  mockupCodes: z.array(z.string()),
  labels: z.array(z.string()).default([]),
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

export const taskComment = z.object({
  id: z.guid(),
  projectId: z.guid(),
  taskId: z.guid(),
  taskCode: z.string(),
  authorUserId: z.string(),
  authorLabel: z.string(),
  kind: z.string(),
  bodyMd: z.string(),
  mentions: z.array(z.string()).default([]),
  createdAt: z.string(),
});

export const taskStatusEvent = z.object({
  id: z.int(),
  projectId: z.guid(),
  taskId: z.guid(),
  taskCode: z.string(),
  fromStatus: z.string(),
  toStatus: z.string(),
  reason: z.string(),
  actorLabel: z.string(),
  createdAt: z.string(),
});

export const projectWorkbench = z.object({
  project,
  viewerRole: z.string(),
  members: z.array(projectMember),
  documents: z.array(specDocument),
  requirements: z.array(requirementNode),
  adrs: z.array(adr),
  mockups: z.array(mockupArtifact),
  approvals: z.array(artifactApproval).default([]),
  epics: z.array(epic).default([]),
  sprints: z.array(sprint).default([]),
  erdEntities: z.array(erdEntity).default([]),
  apiContracts: z.array(apiContract).default([]),
  tasks: z.array(task),
  metrics: sprintMetrics.default({
    activeSprintCode: "",
    totalPoints: 0,
    completedPoints: 0,
    remainingPoints: 0,
    avgCycleTimeHrs: 0,
    cycleTimeP50Hrs: 0,
    cycleTimeP85Hrs: 0,
    cycleTimeSampleSize: 0,
    activeWipCount: 0,
    inFlowWipCount: 0,
    blockedCount: 0,
    reviewCount: 0,
    oldestReviewAgeHrs: 0,
    oldestBlockedAgeHrs: 0,
    completedUniqueCount: 0,
    completedEventsCount: 0,
    reopenEventsCount: 0,
    cancelledCount: 0,
    refactorRatioPct: 0,
    rtmCoveragePct: 0,
    burndown: [],
    velocity: [],
  }),
  rtm: z.array(rtmRow).default([]),
  statusEvents: z.array(taskStatusEvent).default([]),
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
  erdEntities: z.array(erdEntity).default([]),
  apiContracts: z.array(apiContract).default([]),
  blockedByDependencies: z.array(z.string()).default([]),
  payloadBytes: z.int(),
});

export const designMigrationResult = z.object({
  dryRun: z.boolean(),
  applied: z.boolean(),
  matchedMockups: z.array(z.string()),
  affectedTasks: z.array(z.string()),
  conflicts: z.array(
    z.object({
      entityType: z.string(),
      entityCode: z.string(),
      code: z.string(),
      reason: z.string(),
    }),
  ),
  updatedMockups: z.array(mockupArtifact),
});

export const batchValidationResult = z.object({
  allowed: z.boolean(),
  policyProfile: z.string(),
  taskCodes: z.array(z.string()),
  totalSp: z.int(),
  maxSp: z.int(),
  lightCount: z.int(),
  heavyCount: z.int(),
  unestimatedCodes: z.array(z.string()),
  violations: z.array(
    z.object({
      code: z.string(),
      message: z.string(),
      taskCodes: z.array(z.string()),
    }),
  ),
});

export const bulkEditResult = z.object({
  dryRun: z.boolean(),
  mode: z.string(),
  appliedCount: z.int(),
  conflictCount: z.int(),
  rolledBack: z.boolean(),
  items: z.array(
    z.object({
      taskCode: z.string(),
      ok: z.boolean(),
      applied: z.boolean(),
      serverVersion: z.int(),
      code: z.string().optional(),
      reason: z.string().optional(),
    }),
  ),
  updatedTasks: z.array(task),
});

export const projectConfigSnapshot = z.object({
  schemaVersion: z.string(),
  exportedAt: z.string(),
  projectCode: z.string(),
  name: z.string(),
  description: z.string(),
  wipLimit: z.int(),
  requireFigcraftOnUi: z.boolean(),
  defaultBranch: z.string(),
  defaultDodTemplate: z.array(z.string()),
  leaseTtlMinutes: z.int(),
  customLabels: z.array(z.string()),
  policyProfile: z.string(),
  batchPolicy: batchPolicyReply,
  columnConfig: z.array(columnConfigItemReply).default([]),
});

export const columnConfigUpdateResult = z.object({
  project,
  columns: z.array(columnConfigItemReply),
  migratedTasks: z.int(),
});

export const automationRule = z.object({
  id: z.guid(),
  projectId: z.guid(),
  name: z.string(),
  enabled: z.boolean(),
  triggerEvent: z.string(),
  condition: z.object({
    status: z.string().optional(),
    priority: z.string().optional(),
    label: z.string().optional(),
    taskType: z.string().optional(),
  }),
  action: z.object({
    type: z.string(),
    value: z.string(),
  }),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const automationRun = z.object({
  id: z.int(),
  projectId: z.guid(),
  ruleId: z.string().optional(),
  ruleName: z.string(),
  triggerEvent: z.string(),
  entityCode: z.string(),
  status: z.string(),
  detail: z.string(),
  createdAt: z.string(),
});

export const automationOverview = z.object({
  rules: z.array(automationRule),
  runs: z.array(automationRun),
});

export const automationSimulationResult = z.object({
  triggerEvent: z.string(),
  taskCode: z.string(),
  loopStopped: z.boolean(),
  blockedHuman: z.boolean(),
  executedActions: z.int(),
  steps: z.array(
    z.object({
      depth: z.int(),
      ruleId: z.string(),
      ruleName: z.string(),
      triggerEvent: z.string(),
      actionType: z.string(),
      actionValue: z.string(),
      status: z.string(),
      detail: z.string(),
    }),
  ),
});

export const portfolioSummary = z.object({
  totalProjects: z.int(),
  totalTasks: z.int(),
  activeWipTotal: z.int(),
  inFlowWipTotal: z.int(),
  blockedTotal: z.int(),
  reviewTotal: z.int(),
  projects: z.array(
    z.object({
      projectId: z.guid(),
      projectCode: z.string(),
      projectName: z.string(),
      viewerRole: z.string(),
      policyProfile: z.string(),
      wipLimit: z.int(),
      taskCount: z.int(),
      activeWipCount: z.int(),
      inFlowWipCount: z.int(),
      blockedCount: z.int(),
      reviewCount: z.int(),
      oldestReviewAgeHrs: z.number(),
      staleApprovalsCount: z.int(),
    }),
  ),
  matchingTasks: z.array(
    z.object({
      projectId: z.guid(),
      projectCode: z.string(),
      projectName: z.string(),
      taskCode: z.string(),
      title: z.string(),
      status: z.string(),
      priority: z.string(),
      assigneeLabel: z.string(),
      blockedReason: z.string(),
      updatedAt: z.string(),
    }),
  ),
});

export const pagedTasksResult = z.object({
  tasks: z.array(task),
  limit: z.int(),
  offset: z.int(),
  orderVersion: z.int(),
  totalMatching: z.int(),
  totalPerStatus: z.record(z.string(), z.int()),
  hasMore: z.boolean(),
  hasMorePerStatus: z.record(z.string(), z.boolean()),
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
export type TaskPlacement = z.output<typeof taskPlacement>;
export type TaskComment = z.output<typeof taskComment>;
export type TaskStatusEvent = z.output<typeof taskStatusEvent>;
export type TaskCapsule = z.output<typeof taskCapsule>;
export type Epic = z.output<typeof epic>;
export type Sprint = z.output<typeof sprint>;
export type ERDEntity = z.output<typeof erdEntity>;
export type APIContract = z.output<typeof apiContract>;
export type ChecklistItem = z.output<typeof checklistItemReply>;
export type SprintMetrics = z.output<typeof sprintMetrics>;
export type RTMRow = z.output<typeof rtmRow>;
export type BatchPolicy = z.output<typeof batchPolicyReply>;
export type ColumnConfigItem = z.output<typeof columnConfigItemReply>;
export type ArtifactApproval = z.output<typeof artifactApproval>;
export type DesignMigrationResult = z.output<typeof designMigrationResult>;
export type BatchValidationResult = z.output<typeof batchValidationResult>;
export type BulkEditResult = z.output<typeof bulkEditResult>;
export type ProjectConfigSnapshot = z.output<typeof projectConfigSnapshot>;
export type AutomationRule = z.output<typeof automationRule>;
export type AutomationRun = z.output<typeof automationRun>;
export type AutomationOverview = z.output<typeof automationOverview>;
export type AutomationSimulationResult = z.output<
  typeof automationSimulationResult
>;
export type PortfolioSummary = z.output<typeof portfolioSummary>;
export type PagedTasksResult = z.output<typeof pagedTasksResult>;
