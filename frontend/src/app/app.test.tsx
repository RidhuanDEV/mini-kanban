import { RouterProvider, createMemoryHistory } from "@tanstack/react-router";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import axe from "axe-core";
import { afterEach, describe, expect, it } from "vitest";
import { transitionTask } from "@/core/api/schemas";
import { fakeBackend, ID, ME, ok, refused } from "@/core/test/backend";
import { createAppRouter } from "./router";
import { createServices } from "./services";

const admin = { id: ID, name: "admin", permissions: [] };
const user = { id: ID, email: ME.email, roleId: ID, role: admin };
const meta = {
  page: 1,
  limit: 10,
  totalItems: 1,
  totalPages: 1,
  hasNextPage: false,
  hasPrevPage: false,
};

function open(path: string, routes: Parameters<typeof fakeBackend>[0] = {}) {
  const backend = fakeBackend({
    "POST /api/auth/login": () => ok({ token: "fresh" }),
    "GET /api/auth/me": () => ok(ME),
    "GET /api/users": () => ok([user], meta),
    "GET /api/roles": () => ok([admin]),
    "GET /api/projects": () => ok([]),
    ...routes,
  });
  const services = createServices(backend.session, backend.api);
  const history = createMemoryHistory({ initialEntries: [path] });
  const router = createAppRouter(services, history);
  render(<RouterProvider router={router} />);
  return { ...backend, router };
}

/** Colors need a real browser, so contrast is not checked here. */
async function accessibilityProblems(): Promise<string[]> {
  const options = { rules: { "color-contrast": { enabled: false } } };
  const { violations } = await axe.run(document.body, options);
  return violations.map(({ id, nodes }) => `${id}: ${nodes[0]?.html ?? ""}`);
}

afterEach(cleanup);

describe("app", () => {
  it("asks a visitor to sign in, then returns to the requested page", async () => {
    const { router } = open("/users");
    await userEvent.type(await screen.findByLabelText("Email"), ME.email);
    await userEvent.type(screen.getByLabelText("Password"), "secret-password");
    expect(await accessibilityProblems()).toEqual([]);
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("heading", { name: "Users" })).toBeVisible();
    expect(router.state.location.pathname).toBe("/users");
    await screen.findByRole("cell", { name: ME.email });
    expect(await accessibilityProblems()).toEqual([]);
  });

  it("shows field errors and sends nothing for invalid input", async () => {
    const { calls } = open("/login");
    await userEvent.type(await screen.findByLabelText("Email"), "person");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByText(/Enter an email address/)).toBeVisible();
    expect(screen.getByText("Enter your password")).toBeVisible();
    await waitFor(() => {
      expect(screen.getByLabelText("Email")).toHaveFocus();
    });
    expect(calls).toHaveLength(0);
  });

  it("shows the server's message when the password is wrong", async () => {
    open("/login", {
      "POST /api/auth/login": () => refused(401, "Invalid credentials"),
    });
    await userEvent.type(await screen.findByLabelText("Email"), ME.email);
    await userEvent.type(screen.getByLabelText("Password"), "wrong-password");
    await userEvent.click(screen.getByRole("button", { name: "Sign in" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Invalid credentials",
    );
  });

  it("hides and refuses pages without the permission", async () => {
    const backend = { ...ME, permissions: [] };
    const { session, router } = open("/login", {
      "GET /api/auth/me": () => ok(backend),
    });
    session.start("fresh");
    await router.navigate({ to: "/users" });
    await screen.findByRole("heading", { name: "You cannot open this page" });
    expect(screen.queryByRole("link", { name: "Users" })).toBeNull();
  });

  it("adds a role, reports it and reloads the list", async () => {
    const { session, router, calls } = open("/login", {
      "POST /api/roles": () => ok({ id: ID }),
    });
    session.start("fresh");
    await router.navigate({ to: "/roles" });
    await userEvent.click(
      await screen.findByRole("button", { name: "Add role" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Add role" });
    expect(await accessibilityProblems()).toEqual([]);
    await userEvent.type(screen.getByLabelText("Name"), "  Editor ");
    await userEvent.click(
      screen.getAllByRole("button", { name: "Add role" }).at(-1) ?? dialog,
    );
    expect(await screen.findByText("Saved Editor.")).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
    const sent = calls.find((call) => call.method === "POST");
    expect(sent?.body).toEqual({ name: "Editor" });
    const reads = calls.filter((call) => call.url === "/api/roles");
    expect(reads.filter((call) => call.method === "GET")).toHaveLength(2);
  });

  it("renders Mini Kanban workbench, compiles task capsule without superseded ADRs, and issues scoped MCP API key", async () => {
    const projectItem = {
      id: ID,
      code: "MK-CORE",
      name: "Mini Kanban Platform",
      description: "AI MCP Kanban",
      wipLimit: 3,
      figcraftDir: "designs/mk-core",
      requireFigcraftOnUi: true,
      repoUrl: "https://github.com/example/mk-core.git",
      defaultBranch: "main",
      defaultDodTemplate: ["Unit test pass", "FigCraft synced"],
      leaseTtlMinutes: 30,
      customLabels: ["core", "security"],
      taskCount: 1,
      activeAdrs: 1,
      driftCount: 1,
    };
    let taskItem = {
      id: ID,
      code: "TASK-40",
      taskType: "REFACTOR",
      title: "Migrasi sesi token dari LocalStorage ke HttpOnly Cookie",
      descriptionMd: "Auto-spawned by ADR-008",
      acceptanceCriteriaMd: "Use HttpOnly cookie",
      status: "BACKLOG",
      priority: "P0",
      driftStatus: "CLEAN",
      blockedReason: "",
      version: 1,
      claimedByAgent: "",
      assigneeUserId: ID,
      assigneeLabel: ME.email,
      frCodes: ["FR-AUTH-001"],
      adrCodes: ["ADR-008"],
      mockupCodes: ["MOCK-001"],
      labels: ["core"],
      touchedFiles: ["frontend/src/auth/sessionClient.ts"],
      verificationSummary: "",
      gitCommitSha: "",
    };
    const activeAdr = {
      id: ID,
      code: "ADR-008",
      title: "Gunakan Cookie Sesi HttpOnly SameSite=Lax",
      status: "ACCEPTED",
      version: 1,
      supersedesAdrId: "",
      supersededByAdrId: "",
      contextMd: "Prevent XSS token theft",
      optionsConsidered: [
        { title: "JWT", summary: "Old", chosen: false },
        { title: "Cookie", summary: "Chosen", chosen: true },
      ],
      decisionMd: "HttpOnly cookie",
      consequencesMd: "Safe session revocation",
    };

    const { session, router } = open("/login", {
      "GET /api/projects": () => ok([projectItem]),
      [`GET /api/projects/${ID}`]: () =>
        ok({
          project: projectItem,
          viewerRole: "OWNER",
          members: [
            {
              projectId: ID,
              userId: ID,
              email: ME.email,
              memberRole: "OWNER",
            },
          ],
          documents: [],
          requirements: [],
          adrs: [activeAdr],
          mockups: [
            {
              id: ID,
              code: "MOCK-001",
              title: "Kanban Screen",
              assetKind: "FIGCRAFT_LOCAL",
              figcraftPath: "./designs/02-Wireframes.figcraft",
              figcraftPage: "01 Papan Kanban",
              figcraftNodeId: "19",
              figcraftUri: "figcraft://node/19",
              externalUrl: "",
              uiStateContract: { default: "3 columns" },
              version: 1,
            },
          ],
          epics: [
            {
              id: ID,
              code: "EPIC-1",
              title: "Core Platform",
              descriptionMd: "Scrum foundation",
              status: "IN_PROGRESS",
              priority: "P0",
            },
          ],
          sprints: [
            {
              id: ID,
              code: "SPR-1",
              name: "Sprint 1 Foundation",
              goalMd: "Ship Living ERD",
              status: "ACTIVE",
              startDate: "2026-12-20",
              endDate: "2027-01-03",
              capacityPoints: 13,
              retroSummaryMd: "",
              retroActions: [],
            },
          ],
          erdEntities: [
            {
              id: ID,
              code: "ERD-USERS",
              tableName: "app_users",
              descriptionMd: "Accounts table",
              rlsEnabled: true,
              columns: [
                {
                  name: "id",
                  dataType: "uuid",
                  primaryKey: true,
                  foreignKey: "",
                  nullable: false,
                  unique: true,
                  defaultVal: "",
                },
              ],
              indexes: [],
              relations: [],
              posX: 40,
              posY: 40,
              version: 1,
            },
          ],
          apiContracts: [
            {
              id: ID,
              code: "API-AUTH-LOGIN",
              method: "POST",
              path: "/api/auth/login",
              summary: "Issue session token",
              authPolicy: "public",
              requestSchemaMd: "{}",
              responseSchemaMd: "{}",
              errorCodes: [401],
              frCodes: ["FR-AUTH-001"],
              erdCodes: ["ERD-USERS"],
              version: 1,
            },
          ],
          metrics: {
            activeSprintCode: "SPR-1",
            totalPoints: 8,
            completedPoints: 3,
            remainingPoints: 5,
            avgCycleTimeHrs: 4.5,
            refactorRatioPct: 20,
            rtmCoveragePct: 100,
            burndown: [
              { day: 0, ideal: 8, remaining: 8 },
              { day: 1, ideal: 4, remaining: 5 },
            ],
            velocity: [{ sprintCode: "SPR-1", committed: 8, completed: 3 }],
          },
          rtm: [
            {
              frCode: "FR-AUTH-001",
              frTitle: "Session Auth",
              priority: "P0",
              apiCodes: ["API-AUTH-LOGIN"],
              erdCodes: ["ERD-USERS"],
              mockCodes: ["MOCK-001"],
              taskCodes: ["TASK-40"],
              doneTasks: 0,
              totalTasks: 1,
              status: "IN_PROGRESS",
            },
          ],
          tasks: [taskItem],
          apiKeys: [],
          auditLogs: [],
        }),
      [`PATCH /api/projects/${ID}/tasks/TASK-40`]: (call) => {
        const parsed = transitionTask.safeParse(call.body);
        if (parsed.success) {
          taskItem = {
            ...taskItem,
            status: parsed.data.status,
            title: parsed.data.title ?? taskItem.title,
            descriptionMd: parsed.data.descriptionMd ?? taskItem.descriptionMd,
            acceptanceCriteriaMd:
              parsed.data.acceptanceCriteriaMd ?? taskItem.acceptanceCriteriaMd,
            labels: parsed.data.labels ?? taskItem.labels,
            frCodes: parsed.data.frCodes ?? taskItem.frCodes,
            adrCodes: parsed.data.adrCodes ?? taskItem.adrCodes,
            mockupCodes: parsed.data.mockupCodes ?? taskItem.mockupCodes,
            touchedFiles: parsed.data.touchedFiles ?? taskItem.touchedFiles,
            verificationSummary:
              parsed.data.verificationSummary ?? taskItem.verificationSummary,
            version: taskItem.version + 1,
          };
        }
        return ok(taskItem);
      },
      [`GET /api/projects/${ID}/tasks/TASK-40/comments`]: () => ok([]),
      [`POST /api/projects/${ID}/tasks/TASK-40/comments`]: () =>
        ok({
          id: ID,
          projectId: ID,
          taskId: ID,
          taskCode: "TASK-40",
          authorUserId: ID,
          authorLabel: ME.email,
          kind: "COMMENT",
          bodyMd: "Cek dependensi @lead@example.test",
          mentions: ["lead@example.test"],
          createdAt: "2026-12-29T10:30:00Z",
        }),
      [`GET /api/projects/${ID}/tasks/TASK-40/capsule`]: () =>
        ok({
          task: taskItem,
          activeAdrs: [activeAdr],
          excludedSupersededAdrs: ["ADR-002"],
          requirements: [],
          mockups: [],
          payloadBytes: 1840,
        }),
      [`GET /api/projects/${ID}/progress-md`]: () =>
        ok({
          projectCode: "MK-CORE",
          markdown: "# PROGRESS — Mini Kanban Platform (MK-CORE)",
          generatedAt: "2026-12-25T02:00:00Z",
          activeAdrCount: 1,
          taskCounts: {
            BACKLOG: 1,
            READY: 0,
            IN_PROGRESS: 0,
            BLOCKED: 0,
            IN_REVIEW: 0,
            DONE: 0,
            CANCELLED: 0,
          },
        }),
      [`POST /api/projects/${ID}/api-keys`]: () =>
        ok({
          key: {
            id: ID,
            name: "antigravity-local",
            keyPrefix: "mk_live_9f3a2c1b",
            scopes: ["read:specs", "read:tasks", "agent:implement"],
          },
          plaintextKey: "mk_live_9f3a2c1b_SecretTokenShownOnce123456789012",
        }),
      [`GET /api/projects/${ID}/automations`]: () =>
        ok({
          rules: [],
          runs: [],
        }),
      [`POST /api/projects/${ID}/tasks/bulk`]: () =>
        ok({
          dryRun: true,
          mode: "ATOMIC",
          appliedCount: 0,
          conflictCount: 0,
          rolledBack: false,
          items: [
            {
              taskCode: "TASK-40",
              ok: true,
              applied: false,
              serverVersion: taskItem.version,
            },
          ],
          updatedTasks: [],
        }),
      [`POST /api/projects/${ID}/batch-validate`]: () =>
        ok({
          allowed: true,
          policyProfile: "GENERAL",
          taskCodes: ["TASK-40"],
          totalSp: 5,
          maxSp: 21,
          lightCount: 1,
          heavyCount: 0,
          unestimatedCodes: [],
          violations: [],
        }),
      "GET /api/portfolio": () =>
        ok({
          totalProjects: 1,
          totalTasks: 1,
          activeWipTotal: 0,
          inFlowWipTotal: 1,
          blockedTotal: 0,
          reviewTotal: 1,
          projects: [
            {
              projectId: ID,
              projectCode: "MK-CORE",
              projectName: "Mini Kanban Platform",
              viewerRole: "OWNER",
              policyProfile: "GENERAL",
              wipLimit: 3,
              taskCount: 1,
              activeWipCount: 0,
              inFlowWipCount: 1,
              blockedCount: 0,
              reviewCount: 1,
              oldestReviewAgeHrs: 2,
              staleApprovalsCount: 0,
            },
          ],
          matchingTasks: [
            {
              projectId: ID,
              projectCode: "MK-CORE",
              projectName: "Mini Kanban Platform",
              taskCode: "TASK-40",
              title: "Migrasi Cookie HttpOnly Selesai",
              status: "IN_REVIEW",
              priority: "P0",
              assigneeLabel: "",
              blockedReason: "",
              updatedAt: "2026-12-29T10:30:00Z",
            },
          ],
        }),
    });

    session.start("fresh");
    await router.navigate({ to: "/projects" });
    expect(
      await screen.findByRole("heading", {
        name: "MK-CORE · Mini Kanban Platform",
      }),
    ).toBeVisible();

    // Native HTML5 drag-and-drop moves TASK-40 from BACKLOG into READY column directly.
    const cardEl = document.querySelector<HTMLElement>(
      '[data-drop-card="TASK-40"]',
    );
    const readyCol = document.querySelector<HTMLElement>(
      '[data-drop-column="READY"]',
    );
    expect(cardEl).not.toBeNull();
    expect(readyCol).not.toBeNull();
    if (cardEl !== null && readyCol !== null) {
      const store = new Map<string, string>();
      const dataTransfer = {
        effectAllowed: "move",
        dropEffect: "move",
        setData: (type: string, val: string) => {
          store.set(type, val);
        },
        getData: (type: string) => store.get(type) ?? "",
      };
      fireEvent.dragStart(cardEl, { dataTransfer });
      fireEvent.dragOver(readyCol, { dataTransfer });
      fireEvent.drop(readyCol, { dataTransfer });
      fireEvent.dragEnd(cardEl, { dataTransfer });
      expect(
        (await screen.findAllByText("TASK-40 dipindahkan ke READY.")).length,
      ).toBeGreaterThanOrEqual(1);
    }

    await userEvent.click(
      screen.getByRole("link", { name: /Detail TASK-40:/ }),
    );
    const detailDlg = await screen.findByRole("dialog", {
      name: /TASK-40 · Migrasi sesi token dari LocalStorage ke HttpOnly Cookie/,
    });
    expect(detailDlg).toBeVisible();
    expect(screen.getByText("Auto-spawned by ADR-008")).toBeVisible();
    expect(screen.getByText("Use HttpOnly cookie")).toBeVisible();
    // Inspect MCP Capsule on demand inside TaskDetailDialog (no permanent right sidebar).
    await userEvent.click(
      within(detailDlg).getByRole("button", { name: "Kapsul MCP" }),
    );
    expect(await within(detailDlg).findByText("ADR-002")).toBeVisible();
    await userEvent.click(
      within(detailDlg).getByRole("button", { name: /Ringkasan & DoD/ }),
    );
    expect(await accessibilityProblems()).toEqual([]);

    // Edit title, descriptionMd, acceptanceCriteriaMd, dependencies, and labels in TaskDetailDialog.
    await userEvent.click(
      within(detailDlg).getByRole("button", { name: "Ubah Detail" }),
    );
    const editDialog = await screen.findByRole("dialog");
    const editTitle = await within(editDialog).findByLabelText("Judul Tiket");
    await userEvent.clear(editTitle);
    await userEvent.type(editTitle, "Migrasi Cookie HttpOnly Selesai");
    const editDesc = within(editDialog).getByLabelText(
      "Deskripsi Tugas (Markdown)",
    );
    await userEvent.clear(editDesc);
    await userEvent.type(editDesc, "Deskripsi diperbarui via Ubah Detail");
    await userEvent.click(
      within(editDialog).getByRole("button", { name: "security" }),
    );
    await userEvent.click(
      within(editDialog).getByRole("button", { name: "Simpan Perubahan" }),
    );
    expect(
      await screen.findByText("Deskripsi diperbarui via Ubah Detail"),
    ).toBeVisible();
    expect(screen.getByText("core, security")).toBeVisible();
    expect(await accessibilityProblems()).toEqual([]);
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Tutup",
      }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();

    // MoveTaskDialog (keyboard/menu alternative to drag-and-drop) uses custom combobox Select, rejects empty evidence on IN_REVIEW, and accepts real evidence.
    await userEvent.click(
      screen.getByRole("button", { name: "Pindahkan TASK-40" }),
    );
    const moveDlg = await screen.findByRole("dialog", {
      name: "Pindahkan TASK-40",
    });
    await userEvent.click(within(moveDlg).getByLabelText(/Status Tujuan/));
    await userEvent.click(
      within(moveDlg).getByRole("option", { name: "IN_REVIEW" }),
    );
    await userEvent.click(
      within(moveDlg).getByRole("button", { name: "Simpan Perpindahan" }),
    );
    expect(
      await within(moveDlg).findByText(
        /Isi file kode yang disentuh dan ringkasan verifikasi nyata/,
      ),
    ).toBeVisible();
    await userEvent.type(
      within(moveDlg).getByLabelText(/Ringkasan Verifikasi Nyata/),
      "Vitest & Playwright PASS",
    );
    await userEvent.click(
      within(moveDlg).getByRole("button", { name: "Simpan Perpindahan" }),
    );
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).toBeNull();
    });
    expect(
      (await screen.findAllByText("TASK-40 dipindahkan ke IN_REVIEW.")).length,
    ).toBeGreaterThanOrEqual(1);
    expect(screen.getByRole("button", { name: "Urungkan" })).toBeVisible();

    // Sort mode switches via custom combobox Select and offers 1-click return to manual order.
    await userEvent.click(screen.getByLabelText("Urutan kartu"));
    await userEvent.click(
      screen.getByRole("option", { name: "Urutan: Prioritas" }),
    );
    expect(
      await screen.findByRole("button", { name: "Gunakan urutan manual" }),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "Gunakan urutan manual" }),
    );

    // Search filter narrows board by code/title.
    const searchInput = screen.getByLabelText("Cari kode atau judul");
    await userEvent.type(searchInput, "TIDAK-ADA-999");
    expect(
      await screen.findByText("Tidak ada kartu cocok dengan filter saat ini"),
    ).toBeVisible();
    await userEvent.click(
      screen.getAllByRole("button", { name: "Reset Filter" })[0] ?? searchInput,
    );

    // Label filter custom combobox filters tasks accurately.
    await userEvent.click(screen.getByLabelText("Filter Label"));
    await userEvent.click(screen.getByRole("option", { name: "security" }));
    const board = screen.getByLabelText("6 Kolom Kanban");
    expect(
      within(board).getByText(/Migrasi Cookie HttpOnly Selesai/),
    ).toBeVisible();
    await userEvent.click(screen.getByLabelText("Filter Label"));
    await userEvent.click(screen.getByRole("option", { name: "Semua Label" }));

    // Swimlane custom combobox activates visual-only grouping without silent mutations (MK-16).
    await userEvent.click(screen.getByLabelText("Swimlane (Visual)"));
    await userEvent.click(
      screen.getByRole("option", { name: "Swimlane: Prioritas" }),
    );
    expect(
      await screen.findByText(/Mode Swimlane aktif \(tampilan visual saja\)/),
    ).toBeVisible();
    await userEvent.click(screen.getByLabelText("Swimlane (Visual)"));
    await userEvent.click(
      screen.getByRole("option", { name: "Swimlane: Tanpa" }),
    );

    // Multi-select card and run Bulk Edit dry-run preview (MK-15).
    await userEvent.click(
      screen.getByRole("button", { name: "Pilih TASK-40 untuk edit massal" }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Edit Massal (1)" }),
    );
    const bulkDlg = await screen.findByRole("dialog", {
      name: "Edit Massal (1 Kartu Terpilih)",
    });
    await userEvent.click(
      within(bulkDlg).getByRole("button", { name: "Pratinjau (Dry-Run)" }),
    );
    expect(await within(bulkDlg).findByText("SIAP TERAPKAN")).toBeVisible();
    await userEvent.click(
      within(bulkDlg).getByRole("button", { name: "Tutup" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();

    // CreateTaskDialog prefills project defaultDodTemplate lines.
    await userEvent.click(screen.getByRole("button", { name: "Buat Tiket" }));
    const createDialog = await screen.findByRole("dialog", {
      name: "Buat Tiket Kanban",
    });
    expect(
      within(createDialog).getByLabelText(/Definition of Done/),
    ).toHaveValue("Unit test pass\nFigCraft synced");
    await userEvent.click(
      within(createDialog).getByRole("button", { name: "Cancel" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();

    await userEvent.click(screen.getByRole("button", { name: /ERD & API/ }));
    expect(
      await screen.findByRole("heading", {
        name: "Living ERD Visualizer & Kontrak Skema",
      }),
    ).toBeVisible();
    expect(await screen.findByText("API-AUTH-LOGIN")).toBeVisible();
    expect(await accessibilityProblems()).toEqual([]);

    await userEvent.click(screen.getByRole("button", { name: /Scrum & RTM/ }));
    expect(
      await screen.findByRole("heading", {
        name: "Requirement Traceability Matrix (RTM)",
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("heading", {
        name: "Validator Batch & Profil Kebijakan (MK-10)",
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("heading", {
        name: "Graf Dependensi Kartu DAG (MK-11)",
      }),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: "Validasi Batch Terpilih" }),
    );
    expect(
      await screen.findByText(/LULUS \(GENERAL\): 5 \/ 21 SP/),
    ).toBeVisible();
    expect(await screen.findByText("Sprint 1 Foundation")).toBeVisible();
    expect(await accessibilityProblems()).toEqual([]);

    await userEvent.click(screen.getByRole("button", { name: /MCP & Mockup/ }));
    await userEvent.type(
      await screen.findByLabelText("Nama Agent / Klien MCP"),
      "antigravity-local",
    );
    await userEvent.click(
      screen.getByRole("button", { name: "Buat Scoped API Key" }),
    );
    expect(
      await screen.findByText(
        "mk_live_9f3a2c1b_SecretTokenShownOnce123456789012",
      ),
    ).toBeVisible();
    expect(
      screen.getByText(/"\/api\/mcp"|"http:\/\/.*\/api\/mcp"/),
    ).toBeVisible();
    expect(
      screen.getByText(
        /Bearer mk_live_9f3a2c1b_SecretTokenShownOnce123456789012/,
      ),
    ).toBeVisible();
    await userEvent.click(
      screen.getByRole("button", { name: /Tim & Pengaturan/ }),
    );
    expect(
      await screen.findByRole("heading", {
        name: "Pengaturan Proyek (Isolasi Scope)",
      }),
    ).toBeVisible();
    await userEvent.click(
      await screen.findByRole("button", { name: "Muat Snapshot PROGRESS.md" }),
    );
    expect(
      await screen.findByText("# PROGRESS — Mini Kanban Platform (MK-CORE)"),
    ).toBeVisible();
    expect(
      await screen.findByRole("heading", {
        name: "Persetujuan Revisi Artefak — Human Only (MK-11)",
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("heading", {
        name: "Kolom Tersuai & Pemetaan Status (MK-17)",
      }),
    ).toBeVisible();
    expect(
      await screen.findByRole("heading", {
        name: "Otomasi Aturan, Simulasi & Anti-Loop (MK-18)",
      }),
    ).toBeVisible();
    expect(await accessibilityProblems()).toEqual([]);

    // Navigate to Portfolio route (/portfolio, MK-19) and verify zero a11y violations.
    await router.navigate({ to: "/portfolio" });
    expect(
      await screen.findByRole("heading", { name: "Portfolio Lintas Proyek" }),
    ).toBeVisible();
    expect(
      await screen.findByText("MK-CORE — Mini Kanban Platform"),
    ).toBeVisible();
    expect(await accessibilityProblems()).toEqual([]);
  }, 15_000);
});
