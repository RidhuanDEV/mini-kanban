import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useRef, useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { SelectField, TextField } from "@/components/ui/fields";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import type { ProjectWorkbench, Task, TaskPlacement } from "@/core/api/schemas";
import {
  BOARD_COLUMNS,
  CreateTaskDialog,
  MoveTaskDialog,
  TaskDetailDialog,
  formatAgeHours,
  makeIdempotencyKey,
  needsGuardDialogForMove,
  parseTaskStatus,
  splitLabels,
  type BoardColumn,
  type TaskStatus,
} from "./task-dialogs";
import { BulkEditDialog } from "./governance-panels";

type SortMode = "manual" | "priority" | "age";
type SwimlaneMode = "NONE" | "EPIC" | "ASSIGNEE" | "PRIORITY";

const PAGE_STEP = 25;

const sortOptions = [
  { id: "manual", name: "Urutan manual (tim)" },
  { id: "priority", name: "Prioritas (P0 → P2)" },
  { id: "age", name: "Usia tertua dulu" },
] as const;

const swimlaneOptions = [
  { id: "NONE", name: "Tanpa Swimlane" },
  { id: "EPIC", name: "Swimlane: Per Epic (Visual)" },
  { id: "ASSIGNEE", name: "Swimlane: Per Assignee (Visual)" },
  { id: "PRIORITY", name: "Swimlane: Per Prioritas (Visual)" },
] as const;

function parseSwimlaneMode(raw: string): SwimlaneMode {
  if (raw === "EPIC" || raw === "ASSIGNEE" || raw === "PRIORITY") {
    return raw;
  }
  return "NONE";
}

function buildSwimlanes(
  tasks: readonly Task[],
  mode: SwimlaneMode,
): { key: string; label: string; tasks: Task[] }[] {
  if (mode === "NONE") {
    return [{ key: "ALL", label: "", tasks: [...tasks] }];
  }
  const map = new Map<string, Task[]>();
  for (const tk of tasks) {
    let key: string;
    if (mode === "EPIC") {
      key = tk.epicCode.length > 0 ? tk.epicCode : "Tanpa Epic";
    } else if (mode === "ASSIGNEE") {
      key = tk.assigneeLabel.length > 0 ? tk.assigneeLabel : "Belum Di-assign";
    } else {
      key = `Prioritas ${tk.priority}`;
    }
    const existing = map.get(key);
    if (existing === undefined) {
      map.set(key, [tk]);
    } else {
      existing.push(tk);
    }
  }
  return [...map.entries()].map(([key, items]) => ({
    key,
    label: key,
    tasks: items,
  }));
}

interface VisibleBoardColumn {
  readonly id: BoardColumn;
  readonly label: string;
}

function resolveVisibleColumns(
  workbench: ProjectWorkbench,
): VisibleBoardColumn[] {
  if (workbench.project.columnConfig.length === 0) {
    return BOARD_COLUMNS.map((c) => ({ id: c.id, label: c.label }));
  }
  const out: VisibleBoardColumn[] = [];
  for (const cfg of workbench.project.columnConfig) {
    const id = parseBoardColumn(cfg.status);
    if (id !== null && cfg.enabled) {
      out.push({ id, label: cfg.label.trim() || id });
    }
  }
  return out.length > 0
    ? out
    : BOARD_COLUMNS.map((c) => ({ id: c.id, label: c.label }));
}

interface DragSession {
  readonly taskCode: string;
  readonly sourceStatus: TaskStatus;
  readonly targetStatus: BoardColumn | null;
  readonly placement: TaskPlacement | null;
  readonly slotKey: string | null;
}

interface PendingMoveDialog {
  readonly taskCode: string;
  readonly initialStatus?: TaskStatus;
  readonly initialPlacement?: TaskPlacement;
}

interface UndoEntry {
  readonly taskCode: string;
  readonly fromStatus: TaskStatus;
  readonly toStatus: TaskStatus;
  readonly previousVersion: number;
  readonly newVersion: number;
  readonly summary: string;
}

function parseSortMode(raw: string): SortMode {
  if (raw === "priority" || raw === "age") {
    return raw;
  }
  return "manual";
}

function priorityRank(priority: string): number {
  if (priority === "P0") {
    return 0;
  }
  if (priority === "P1") {
    return 1;
  }
  return 2;
}

function cardAgeHours(item: Task): number {
  const ref =
    item.statusChangedAt.length > 0
      ? item.statusChangedAt
      : (item.startedAt ?? "");
  if (ref.length === 0) {
    return 0;
  }
  const ms = Date.parse(ref);
  if (!Number.isFinite(ms)) {
    return 0;
  }
  return Math.max(0, (Date.now() - ms) / 3_600_000);
}

function sortTasksForView(tasks: readonly Task[], mode: SortMode): Task[] {
  const list = [...tasks];
  if (mode === "manual") {
    list.sort((a, b) => {
      if (a.position !== b.position) {
        return a.position - b.position;
      }
      return a.code.localeCompare(b.code);
    });
    return list;
  }
  if (mode === "priority") {
    list.sort((a, b) => {
      const diff = priorityRank(a.priority) - priorityRank(b.priority);
      if (diff !== 0) {
        return diff;
      }
      return a.position - b.position;
    });
    return list;
  }
  list.sort((a, b) => cardAgeHours(b) - cardAgeHours(a));
  return list;
}

function filterTasksByAssignee(
  tasks: readonly Task[],
  filter: string,
  myUserId: string,
): Task[] {
  if (filter === "ALL") {
    return [...tasks];
  }
  if (filter === "MINE") {
    return tasks.filter(
      (item) => myUserId.length > 0 && item.assigneeUserId === myUserId,
    );
  }
  if (filter === "UNASSIGNED") {
    return tasks.filter(
      (item) =>
        item.assigneeUserId.length === 0 && item.assigneeLabel.length === 0,
    );
  }
  return tasks.filter(
    (item) => item.assigneeUserId === filter || item.assigneeLabel === filter,
  );
}

function filterTasksBySprint(
  tasks: readonly Task[],
  sprintFilter: string,
  activeSprintCode: string,
): Task[] {
  if (sprintFilter === "ALL") {
    return [...tasks];
  }
  if (sprintFilter === "ACTIVE") {
    return activeSprintCode.length === 0
      ? []
      : tasks.filter((item) => item.sprintCode === activeSprintCode);
  }
  if (sprintFilter === "BACKLOG_POOL") {
    return tasks.filter((item) => item.sprintCode.length === 0);
  }
  return tasks.filter((item) => item.sprintCode === sprintFilter);
}

function filterTasksByLabel(
  tasks: readonly Task[],
  labelFilter: string,
): Task[] {
  if (labelFilter === "ALL") {
    return [...tasks];
  }
  const needle = labelFilter.trim().toLowerCase();
  return tasks.filter((item) =>
    item.labels.some((lbl) => lbl.trim().toLowerCase() === needle),
  );
}

function filterTasksByQuery(tasks: readonly Task[], query: string): Task[] {
  const needle = query.trim().toLowerCase();
  if (needle.length === 0) {
    return [...tasks];
  }
  return tasks.filter((item) => {
    const hay = [
      item.code,
      item.title,
      item.descriptionMd,
      item.assigneeLabel,
      item.reviewerLabel,
      ...item.labels,
    ]
      .join(" ")
      .toLowerCase();
    return hay.includes(needle);
  });
}

function parseBoardColumn(raw: string | undefined): BoardColumn | null {
  for (const col of BOARD_COLUMNS) {
    if (col.id === raw) {
      return col.id;
    }
  }
  return null;
}

function readUrlTaskParam(): string | null {
  if (typeof window === "undefined") {
    return null;
  }
  const val = new URLSearchParams(window.location.search).get("task");
  return val !== null && val.trim().length > 0
    ? val.trim().toUpperCase()
    : null;
}

function writeUrlTaskParam(taskCode: string | null): void {
  if (typeof window === "undefined") {
    return;
  }
  const url = new URL(window.location.href);
  if (taskCode === null) {
    url.searchParams.delete("task");
  } else {
    url.searchParams.set("task", taskCode);
  }
  window.history.replaceState(window.history.state, "", url.toString());
}

function hitTestDropTarget(
  clientX: number,
  clientY: number,
  draggedCode: string,
): {
  targetStatus: BoardColumn | null;
  placement: TaskPlacement | null;
  slotKey: string | null;
} {
  if (typeof document.elementsFromPoint !== "function") {
    return { targetStatus: null, placement: null, slotKey: null };
  }
  const stack = document.elementsFromPoint(clientX, clientY);
  for (const el of stack) {
    if (!(el instanceof HTMLElement)) {
      continue;
    }
    const cardEl = el.closest("[data-drop-card]");
    if (cardEl instanceof HTMLElement) {
      const anchor = cardEl.dataset.dropCard ?? "";
      const col = parseBoardColumn(cardEl.dataset.dropColumn);
      if (col !== null && anchor.length > 0 && anchor !== draggedCode) {
        const rect = cardEl.getBoundingClientRect();
        const isTopHalf = clientY < rect.top + rect.height / 2;
        const mode = isTopHalf ? ("before" as const) : ("after" as const);
        return {
          targetStatus: col,
          placement: { mode, anchorCode: anchor },
          slotKey: `${col}:${mode}:${anchor}`,
        };
      }
    }
    const colEl = el.closest("[data-drop-column]");
    if (colEl instanceof HTMLElement) {
      const col = parseBoardColumn(colEl.dataset.dropColumn);
      if (col !== null) {
        return {
          targetStatus: col,
          placement: { mode: "last" },
          slotKey: `${col}:last`,
        };
      }
    }
  }
  return { targetStatus: null, placement: null, slotKey: null };
}

function TaskQuickActions({
  item,
  canMutate,
  pending,
  selected,
  onSelect,
  onOpenDetail,
  onOpenMove,
  onQuickStatus,
}: {
  item: Task;
  canMutate: boolean;
  pending: boolean;
  selected: boolean;
  onSelect: () => void;
  onOpenDetail: () => void;
  onOpenMove: () => void;
  onQuickStatus: (next: TaskStatus) => void;
}) {
  return (
    <div className="row">
      <Button variant="quiet" onClick={onOpenDetail}>
        Detail
      </Button>
      {canMutate && (
        <Button variant="quiet" disabled={pending} onClick={onOpenMove}>
          Pindahkan
        </Button>
      )}
      <Button variant="quiet" onClick={onSelect}>
        {selected ? "Kapsul Aktif" : "Lihat Kapsul MCP"}
      </Button>
      {canMutate && item.status === "BACKLOG" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onQuickStatus("READY");
          }}
        >
          Siapkan READY
        </Button>
      )}
      {canMutate && item.status === "READY" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onQuickStatus("IN_PROGRESS");
          }}
        >
          Mulai WIP
        </Button>
      )}
      {canMutate && item.status === "IN_PROGRESS" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onQuickStatus("IN_REVIEW");
          }}
        >
          Kirim Review
        </Button>
      )}
      {canMutate && item.status === "IN_REVIEW" && (
        <Button
          disabled={pending}
          onClick={() => {
            onQuickStatus("DONE");
          }}
        >
          Tandai DONE
        </Button>
      )}
      {canMutate && item.status === "BLOCKED" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onQuickStatus("READY");
          }}
        >
          Buka Blokir
        </Button>
      )}
      {canMutate && item.status !== "CANCELLED" && item.status !== "DONE" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onQuickStatus("CANCELLED");
          }}
        >
          Batalkan
        </Button>
      )}
      {canMutate && item.status === "CANCELLED" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onQuickStatus("BACKLOG");
          }}
        >
          Aktifkan
        </Button>
      )}
    </div>
  );
}

function TaskCard({
  projectId,
  item,
  canMutate,
  canDrag,
  isDragging,
  selected,
  bulkSelected,
  onToggleBulk,
  onSelect,
  onOpenDetail,
  onOpenMove,
  onQuickStatus,
  onStartPointerDrag,
}: {
  projectId: string;
  item: Task;
  canMutate: boolean;
  canDrag: boolean;
  isDragging: boolean;
  selected: boolean;
  bulkSelected?: boolean;
  onToggleBulk?: () => void;
  onSelect: () => void;
  onOpenDetail: () => void;
  onOpenMove: () => void;
  onQuickStatus: (next: TaskStatus) => void;
  onStartPointerDrag: (
    item: Task,
    pointerId: number,
    pointerType: string,
    clientX: number,
    clientY: number,
  ) => void;
}) {
  const { notices } = useServices();
  const transition = useAction(endpoints.projects.transitionTask);
  const specChain = [
    ...item.frCodes,
    ...item.adrCodes,
    ...item.erdCodes,
    ...item.apiCodes,
    ...item.mockupCodes,
  ].join(" · ");
  const agileMeta = [
    item.epicCode,
    item.sprintCode,
    item.storyPoints > 0 ? `${item.storyPoints} pts` : "",
  ]
    .filter((v) => v.length > 0)
    .join(" · ");
  const dodDone = item.dodChecklist.filter((c) => c.done).length;
  const dodTotal = item.dodChecklist.length;
  const ageHours = cardAgeHours(item);

  const classes = [
    "kanban-card",
    selected ? "kanban-card-selected" : "",
    item.status === "BLOCKED" ? "kanban-card-blocked" : "",
    item.taskType === "REFACTOR" ? "kanban-card-refactor" : "",
    isDragging ? "kanban-card-dragging" : "",
  ]
    .filter((name) => name.length > 0)
    .join(" ");

  return (
    <article
      className={classes}
      data-drop-card={item.code}
      data-drop-column={item.status}
    >
      <div className="kanban-col-header">
        <div className="row">
          {canMutate && (
            <Button
              variant="handle"
              disabled={!canDrag}
              aria-label={`Seret ${item.code}`}
              title={
                canDrag
                  ? `Seret ${item.code} untuk memindahkan posisi atau status`
                  : "Kembali ke Urutan manual untuk menyeret kartu"
              }
              onPointerDown={(event) => {
                if (!canDrag || event.button > 0) {
                  return;
                }
                if (event.pointerType !== "touch") {
                  event.preventDefault();
                }
                onStartPointerDrag(
                  item,
                  event.pointerId,
                  event.pointerType,
                  event.clientX,
                  event.clientY,
                );
              }}
            >
              <span aria-hidden="true">⋮⋮</span>
            </Button>
          )}
          <span className="mono">{`${item.code} · ${item.taskType}`}</span>
        </div>
        <div className="row">
          {canMutate && onToggleBulk !== undefined && (
            <Button
              variant={bulkSelected ? "primary" : "quiet"}
              aria-pressed={bulkSelected}
              aria-label={`Pilih ${item.code} untuk edit massal`}
              onClick={onToggleBulk}
            >
              {bulkSelected ? "✓" : "Pilih"}
            </Button>
          )}
          <span className="mono">{item.priority}</span>
        </div>
      </div>
      <h2>{item.title}</h2>
      {agileMeta.length > 0 && (
        <span className="assignee-chip">{agileMeta}</span>
      )}
      {item.labels.length > 0 && (
        <div className="row" aria-label="Label tiket">
          {item.labels.map((lbl) => (
            <span key={lbl} className="assignee-chip">
              {lbl}
            </span>
          ))}
        </div>
      )}
      <div className="row">
        {item.assigneeLabel.length > 0 && (
          <span className="assignee-chip">{`PIC: ${item.assigneeLabel}`}</span>
        )}
        {item.reviewerLabel.length > 0 && (
          <span className="assignee-chip">{`Review: ${item.reviewerLabel}`}</span>
        )}
        {(item.status === "IN_PROGRESS" ||
          item.status === "BLOCKED" ||
          item.status === "IN_REVIEW") &&
          ageHours >= 1 && (
            <span className="assignee-chip">{`Usia: ${formatAgeHours(ageHours)}`}</span>
          )}
      </div>
      {item.dependsOnCodes.length > 0 && (
        <p className="mono">{`DEPENDS: ${item.dependsOnCodes.join(", ")}`}</p>
      )}
      {dodTotal > 0 && (
        <div className="stack">
          <span className="mono">{`DoD: ${dodDone}/${dodTotal}`}</span>
          {canMutate && (
            <ul className="dod-list">
              {item.dodChecklist.map((entry) => (
                <li key={entry.id} className="dod-item">
                  <Button
                    variant={entry.done ? "primary" : "quiet"}
                    disabled={transition.isPending}
                    onClick={() => {
                      const nextDod = item.dodChecklist.map((c) =>
                        c.id === entry.id ? { ...c, done: !c.done } : c,
                      );
                      transition.mutate(
                        {
                          params: { id: projectId, taskId: item.code },
                          body: {
                            status: parseTaskStatus(item.status),
                            expectedVersion: item.version,
                            dodChecklist: nextDod,
                          },
                        },
                        {
                          onError: (err) => {
                            notices.danger(describeError(err));
                          },
                        },
                      );
                    }}
                  >
                    {`${entry.done ? "[x]" : "[ ]"} ${entry.label}`}
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      {specChain.length > 0 && <p className="spec-strip">{specChain}</p>}
      {item.claimedByAgent.length > 0 && (
        <p className="mono">{`LEASE AKTIF: ${item.claimedByAgent}`}</p>
      )}
      {item.blockedReason.length > 0 && (
        <p className="field-error">{item.blockedReason}</p>
      )}
      {item.driftStatus !== "CLEAN" && (
        <p className="mono">{`DRIFT: ${item.driftStatus}`}</p>
      )}
      <TaskQuickActions
        item={item}
        canMutate={canMutate}
        pending={transition.isPending}
        selected={selected}
        onSelect={onSelect}
        onOpenDetail={onOpenDetail}
        onOpenMove={onOpenMove}
        onQuickStatus={onQuickStatus}
      />
    </article>
  );
}

function CapsuleInspector({
  projectId,
  taskCode,
}: {
  projectId: string;
  taskCode: string;
}) {
  const { api } = useServices();
  const query = useQuery(
    queryFor(api, endpoints.projects.capsule, {
      params: { id: projectId, taskId: taskCode },
    }),
  );

  return (
    <aside className="panel stack" aria-label="Compiled MCP Capsule">
      <QueryView query={query} loading="Mengompilasi kapsul konteks MCP...">
        {({ data }) => (
          <div className="stack">
            <div className="kanban-col-header">
              <span className="mono">{`${data.task.code} · v${data.task.version}`}</span>
              <span className="mono">{`${data.payloadBytes} B / 32768 B`}</span>
            </div>
            <h2>{data.task.title}</h2>
            <p className="quiet">
              Kapsul ini dikirim ke AI agent saat memanggil{" "}
              <span className="mono">claim_and_get_task_capsule</span>. ADR
              usang otomatis disaring keluar.
            </p>
            <dl className="facts">
              <div>
                <dt>ADR Aktif yang Wajib Dipatuhi (ACCEPTED)</dt>
                <dd className="mono">
                  {data.activeAdrs.length === 0
                    ? "Belum ada ADR tertaut"
                    : data.activeAdrs
                        .map((item) => `${item.code}: ${item.title}`)
                        .join(" | ")}
                </dd>
              </div>
              <div>
                <dt>ADR Usang yang Disaring Keluar (SUPERSEDED)</dt>
                <dd className="mono">
                  {data.excludedSupersededAdrs.length === 0
                    ? "Tidak ada"
                    : data.excludedSupersededAdrs.join(", ")}
                </dd>
              </div>
              <div>
                <dt>Mockup FigCraft Lokal</dt>
                <dd className="mono">
                  {data.mockups.length === 0
                    ? "Tidak ada mockup tertaut"
                    : data.mockups
                        .map(
                          (mk) =>
                            `${mk.code} (${mk.figcraftUri.length > 0 ? mk.figcraftUri : mk.figcraftPath})`,
                        )
                        .join(" | ")}
                </dd>
              </div>
              <div>
                <dt>Entitas ERD Tertaut</dt>
                <dd className="mono">
                  {data.erdEntities.length === 0
                    ? "Tidak ada ERD tertaut"
                    : data.erdEntities
                        .map((ent) => `${ent.code} (${ent.tableName})`)
                        .join(" | ")}
                </dd>
              </div>
              <div>
                <dt>Kontrak API Tertaut</dt>
                <dd className="mono">
                  {data.apiContracts.length === 0
                    ? "Tidak ada kontrak API tertaut"
                    : data.apiContracts
                        .map(
                          (apiItem) =>
                            `${apiItem.code}: ${apiItem.method} ${apiItem.path}`,
                        )
                        .join(" | ")}
                </dd>
              </div>
              {data.blockedByDependencies.length > 0 && (
                <div>
                  <dt>Terblokir Dependensi</dt>
                  <dd className="field-error">
                    {data.blockedByDependencies.join(", ")}
                  </dd>
                </div>
              )}
              <div>
                <dt>File Kode Terdampak / Receipt</dt>
                <dd className="mono">
                  {data.task.touchedFiles.length === 0
                    ? "Belum ada receipt file"
                    : data.task.touchedFiles.join(", ")}
                </dd>
              </div>
            </dl>
          </div>
        )}
      </QueryView>
    </aside>
  );
}

export function KanbanBoardPanel({
  workbench,
  pendingSseUpdate = false,
  onDragActiveChange,
}: {
  workbench: ProjectWorkbench;
  pendingSseUpdate?: boolean;
  onDragActiveChange?: (active: boolean) => void;
}) {
  const { api, notices } = useServices();
  const meQuery = useQuery(queryFor(api, endpoints.session.me, {}));
  const transition = useAction(endpoints.projects.transitionTask);
  const myUserId = meQuery.data?.data.id ?? "";
  const canMutate = workbench.viewerRole !== "VIEWER";

  const [creating, setCreating] = useState(false);
  const [detailTaskCode, setDetailTaskCode] = useState<string | null>(() =>
    readUrlTaskParam(),
  );
  const [moveDialog, setMoveDialog] = useState<PendingMoveDialog | null>(null);
  const [searchQuery, setSearchQuery] = useState<string>("");
  const [sortMode, setSortMode] = useState<SortMode>("manual");
  const [swimlaneMode, setSwimlaneMode] = useState<SwimlaneMode>("NONE");
  const [bulkCodes, setBulkCodes] = useState<string[]>([]);
  const [bulkOpen, setBulkOpen] = useState<boolean>(false);
  const [columnLimits, setColumnLimits] = useState<Record<string, number>>({});
  const [assigneeFilter, setAssigneeFilter] = useState<string>("ALL");
  const [sprintFilter, setSprintFilter] = useState<string>("ALL");
  const [labelFilter, setLabelFilter] = useState<string>("ALL");
  const [mobileColumn, setMobileColumn] = useState<BoardColumn>("BACKLOG");
  const [announcement, setAnnouncement] = useState<string>("");
  const [undoEntry, setUndoEntry] = useState<UndoEntry | null>(null);
  const [dragSession, setDragSession] = useState<DragSession | null>(null);

  const boardScrollRef = useRef<HTMLDivElement>(null);
  const dragSessionRef = useRef<DragSession | null>(null);
  const tasksRef = useRef<readonly Task[]>(workbench.tasks);
  const orderVersionRef = useRef<number>(workbench.project.orderVersion);
  const pendingDragCleanupRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    tasksRef.current = workbench.tasks;
    orderVersionRef.current = workbench.project.orderVersion;
  }, [workbench.tasks, workbench.project.orderVersion]);

  const firstCode = workbench.tasks[0]?.code ?? null;
  const [selectedTask, setSelectedTask] = useState<string | null>(firstCode);
  const activeTaskCode = selectedTask ?? firstCode;

  const detailTask =
    detailTaskCode === null
      ? null
      : (workbench.tasks.find((item) => item.code === detailTaskCode) ?? null);
  const moveDialogTask =
    moveDialog === null
      ? null
      : (workbench.tasks.find((item) => item.code === moveDialog.taskCode) ??
        null);

  const activeSprintCode =
    workbench.sprints.find((sp) => sp.status === "ACTIVE")?.code ?? "";
  const visibleColumns = useMemo(
    () => resolveVisibleColumns(workbench),
    [workbench],
  );
  const selectedBulkTasks = useMemo(
    () => workbench.tasks.filter((t) => bulkCodes.includes(t.code)),
    [workbench.tasks, bulkCodes],
  );
  const toggleBulkCode = (code: string) => {
    setBulkCodes((prev) =>
      prev.includes(code)
        ? prev.filter((item) => item !== code)
        : [...prev, code],
    );
  };
  const availableLabels = splitLabels(
    [
      ...workbench.project.customLabels,
      ...workbench.tasks.flatMap((item) => item.labels),
    ].join(", "),
  );

  const filteredTasks = useMemo(() => {
    const bySprint = filterTasksBySprint(
      workbench.tasks,
      sprintFilter,
      activeSprintCode,
    );
    const byAssignee = filterTasksByAssignee(
      bySprint,
      assigneeFilter,
      myUserId,
    );
    const byLabel = filterTasksByLabel(byAssignee, labelFilter);
    const byQuery = filterTasksByQuery(byLabel, searchQuery);
    return sortTasksForView(byQuery, sortMode);
  }, [
    workbench.tasks,
    sprintFilter,
    activeSprintCode,
    assigneeFilter,
    myUserId,
    labelFilter,
    searchQuery,
    sortMode,
  ]);

  const cancelledTasks = filteredTasks.filter(
    (item) => item.status === "CANCELLED",
  );
  const activeWipCount = workbench.tasks.filter(
    (item) => item.status === "IN_PROGRESS",
  ).length;
  const inFlowWipCount = workbench.tasks.filter(
    (item) =>
      item.status === "IN_PROGRESS" ||
      item.status === "BLOCKED" ||
      item.status === "IN_REVIEW",
  ).length;

  const hasFilters =
    searchQuery.trim().length > 0 ||
    sprintFilter !== "ALL" ||
    assigneeFilter !== "ALL" ||
    labelFilter !== "ALL" ||
    sortMode !== "manual";

  useEffect(() => {
    onDragActiveChange?.(dragSession !== null);
  }, [dragSession, onDragActiveChange]);

  useEffect(() => {
    return () => {
      pendingDragCleanupRef.current?.();
      pendingDragCleanupRef.current = null;
    };
  }, []);

  function announce(msg: string): void {
    setAnnouncement("");
    window.requestAnimationFrame(() => {
      setAnnouncement(msg);
    });
  }

  function openDetail(taskCode: string): void {
    setDetailTaskCode(taskCode);
    writeUrlTaskParam(taskCode);
  }

  function closeDetail(): void {
    setDetailTaskCode(null);
    writeUrlTaskParam(null);
  }

  function commitMove(
    task: Task,
    targetStatus: TaskStatus,
    placement?: TaskPlacement,
  ): void {
    if (needsGuardDialogForMove(task, targetStatus)) {
      setMoveDialog({
        taskCode: task.code,
        initialStatus: targetStatus,
        ...(placement !== undefined ? { initialPlacement: placement } : {}),
      });
      return;
    }
    const previousStatus = parseTaskStatus(task.status);
    transition.mutate(
      {
        params: { id: workbench.project.id, taskId: task.code },
        body: {
          status: targetStatus,
          expectedVersion: task.version,
          expectedOrderVersion: orderVersionRef.current,
          ...(placement !== undefined ? { placement } : {}),
          idempotencyKey: makeIdempotencyKey(`quick-${task.code}`),
        },
      },
      {
        onSuccess: (reply) => {
          const msg = `${task.code} dipindahkan ke ${targetStatus}.`;
          notices.success(msg);
          announce(msg);
          if (
            targetStatus !== "CANCELLED" &&
            targetStatus !== "DONE" &&
            previousStatus !== "DONE"
          ) {
            setUndoEntry({
              taskCode: task.code,
              fromStatus: previousStatus,
              toStatus: targetStatus,
              previousVersion: task.version,
              newVersion: reply.data.version,
              summary: msg,
            });
          } else {
            setUndoEntry(null);
          }
        },
        onError: (err) => {
          const errMsg = describeError(err);
          notices.danger(errMsg);
          announce(`Perpindahan dibatalkan. ${errMsg}`);
        },
      },
    );
  }

  function handleUndo(): void {
    if (undoEntry === null) {
      return;
    }
    const current = workbench.tasks.find((t) => t.code === undoEntry.taskCode);
    if (current === undefined) {
      setUndoEntry(null);
      return;
    }
    const target = undoEntry.fromStatus;
    transition.mutate(
      {
        params: { id: workbench.project.id, taskId: current.code },
        body: {
          status: target,
          expectedVersion: current.version,
          idempotencyKey: makeIdempotencyKey(`undo-${current.code}`),
        },
      },
      {
        onSuccess: () => {
          const msg = `Urungkan berhasil: ${current.code} kembali ke ${target}.`;
          notices.success(msg);
          announce(msg);
          setUndoEntry(null);
        },
        onError: (err) => {
          notices.danger(describeError(err));
          setUndoEntry(null);
        },
      },
    );
  }

  function startPointerDrag(
    item: Task,
    pointerId: number,
    pointerType: string,
    startX: number,
    startY: number,
  ): void {
    if (!canMutate || sortMode !== "manual") {
      return;
    }
    pendingDragCleanupRef.current?.();

    const isTouch = pointerType === "touch";
    let active = false;
    let pointerX = startX;
    let pointerY = startY;
    let rafId: number | null = null;
    let holdTimer: ReturnType<typeof setTimeout> | null = null;

    const activate = (): void => {
      if (active) {
        return;
      }
      active = true;
      const initialHit = hitTestDropTarget(pointerX, pointerY, item.code);
      const next: DragSession = {
        taskCode: item.code,
        sourceStatus: parseTaskStatus(item.status),
        targetStatus: initialHit.targetStatus,
        placement: initialHit.placement,
        slotKey: initialHit.slotKey,
      };
      dragSessionRef.current = next;
      setDragSession(next);
      startAutoScroll();
    };

    const startAutoScroll = (): void => {
      const tick = (): void => {
        if (!active) {
          return;
        }
        const scroller = boardScrollRef.current;
        if (scroller !== null) {
          const rect = scroller.getBoundingClientRect();
          const edge = 64;
          if (pointerX < rect.left + edge) {
            scroller.scrollLeft -= 10;
          } else if (pointerX > rect.right - edge) {
            scroller.scrollLeft += 10;
          }
        }
        rafId = window.requestAnimationFrame(tick);
      };
      rafId = window.requestAnimationFrame(tick);
    };

    const stopAll = (cancelOnly: boolean): void => {
      if (holdTimer !== null) {
        clearTimeout(holdTimer);
        holdTimer = null;
      }
      if (rafId !== null) {
        window.cancelAnimationFrame(rafId);
        rafId = null;
      }
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onUp);
      window.removeEventListener("pointercancel", onCancel);
      window.removeEventListener("keydown", onKeyDown);
      pendingDragCleanupRef.current = null;

      const snapshot = dragSessionRef.current;
      dragSessionRef.current = null;
      setDragSession(null);

      if (
        !cancelOnly &&
        active &&
        snapshot !== null &&
        snapshot.targetStatus !== null
      ) {
        const latest = tasksRef.current.find(
          (t) => t.code === snapshot.taskCode,
        );
        if (latest !== undefined) {
          commitMove(
            latest,
            snapshot.targetStatus,
            snapshot.placement ?? undefined,
          );
        }
      } else if (cancelOnly && active) {
        announce(`Seret ${item.code} dibatalkan.`);
      }
    };

    const onMove = (ev: PointerEvent): void => {
      if (ev.pointerId !== pointerId) {
        return;
      }
      pointerX = ev.clientX;
      pointerY = ev.clientY;
      const dist = Math.hypot(pointerX - startX, pointerY - startY);
      if (!active) {
        if (isTouch) {
          if (dist > 10) {
            stopAll(true);
          }
          return;
        }
        if (dist >= 6) {
          activate();
        }
        return;
      }
      const hit = hitTestDropTarget(pointerX, pointerY, item.code);
      const prev = dragSessionRef.current;
      if (prev !== null && prev.slotKey !== hit.slotKey) {
        const updated: DragSession = {
          ...prev,
          targetStatus: hit.targetStatus,
          placement: hit.placement,
          slotKey: hit.slotKey,
        };
        dragSessionRef.current = updated;
        setDragSession(updated);
      }
    };

    const onUp = (ev: PointerEvent): void => {
      if (ev.pointerId !== pointerId) {
        return;
      }
      stopAll(false);
    };

    const onCancel = (ev: PointerEvent): void => {
      if (ev.pointerId !== pointerId) {
        return;
      }
      stopAll(true);
    };

    const onKeyDown = (ev: KeyboardEvent): void => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        stopAll(true);
      }
    };

    if (isTouch) {
      holdTimer = setTimeout(() => {
        activate();
      }, 300);
    }

    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
    window.addEventListener("pointercancel", onCancel);
    window.addEventListener("keydown", onKeyDown);
    pendingDragCleanupRef.current = () => {
      stopAll(true);
    };
  }

  return (
    <section className="stack" aria-label="Papan Kanban">
      <div
        role="status"
        aria-live="polite"
        aria-atomic="true"
        className="visually-hidden"
      >
        {announcement}
      </div>

      <div className="page-header">
        <p className="quiet">
          {`Peran: ${workbench.viewerRole} · Aktif: ${activeWipCount}/${workbench.project.wipLimit} · Dalam alur: ${inFlowWipCount} · Review tertua: ${formatAgeHours(workbench.metrics.oldestReviewAgeHrs)} · Urutan r${workbench.project.orderVersion}`}
        </p>
        {canMutate && (
          <Button
            onClick={() => {
              setCreating(true);
            }}
          >
            Buat Tiket
          </Button>
        )}
      </div>

      <div
        className="kanban-toolbar"
        role="region"
        aria-label="Cari dan Urutkan Papan"
      >
        <TextField
          label="Cari kode atau judul"
          value={searchQuery}
          placeholder="Cari TASK-12, judul, PIC, atau label..."
          onValueChange={setSearchQuery}
        />
        <SelectField
          label="Urutan kartu"
          placeholder="Pilih urutan"
          value={sortMode}
          options={sortOptions}
          onValueChange={(next) => {
            setSortMode(parseSortMode(next));
          }}
        />
        <SelectField
          label="Swimlane (Visual)"
          placeholder="Tanpa swimlane"
          value={swimlaneMode}
          options={swimlaneOptions}
          onValueChange={(next) => {
            setSwimlaneMode(parseSwimlaneMode(next));
          }}
        />
        {hasFilters && (
          <Button
            variant="quiet"
            onClick={() => {
              setSearchQuery("");
              setSprintFilter("ALL");
              setAssigneeFilter("ALL");
              setLabelFilter("ALL");
              setSortMode("manual");
              setSwimlaneMode("NONE");
            }}
          >
            Reset Filter
          </Button>
        )}
      </div>

      {canMutate && selectedBulkTasks.length > 0 && (
        <div className="bulk-bar" role="region" aria-label="Bilah Edit Massal">
          <span className="mono">{`${selectedBulkTasks.length} kartu dipilih untuk edit massal`}</span>
          <div className="row">
            <Button
              onClick={() => {
                setBulkOpen(true);
              }}
            >
              {`Edit Massal (${selectedBulkTasks.length})`}
            </Button>
            <Button
              variant="quiet"
              onClick={() => {
                setBulkCodes([]);
              }}
            >
              Kosongkan Pilihan
            </Button>
          </div>
        </div>
      )}

      {swimlaneMode !== "NONE" && (
        <div className="banner-info" role="status">
          <p>
            Mode Swimlane aktif (tampilan visual saja). Memindahkan kartu lintas
            lane tidak mengubah assignee atau epic secara diam-diam (Q26).
          </p>
        </div>
      )}

      {sortMode !== "manual" && (
        <div className="banner-warn" role="status">
          <p>
            Pengurutan otomatis aktif. Seret untuk mengubah urutan manual
            dinonaktifkan sementara (pindah status lewat tombol Pindahkan tetap
            tersedia).
          </p>
          <Button
            variant="quiet"
            onClick={() => {
              setSortMode("manual");
            }}
          >
            Gunakan urutan manual
          </Button>
        </div>
      )}

      {pendingSseUpdate && dragSession !== null && (
        <div className="banner-warn" role="status">
          <p>
            Pembaruan papan dari pengguna/agen lain diterima dan akan
            disinkronkan setelah selesai menyeret.
          </p>
        </div>
      )}

      {undoEntry !== null && (
        <div className="notice" role="status">
          <p>{undoEntry.summary}</p>
          <div className="row">
            <Button
              variant="quiet"
              disabled={transition.isPending}
              onClick={handleUndo}
            >
              Urungkan
            </Button>
            <Button
              variant="quiet"
              onClick={() => {
                setUndoEntry(null);
              }}
            >
              Tutup
            </Button>
          </div>
        </div>
      )}

      {workbench.sprints.length > 0 && (
        <div className="row" role="region" aria-label="Filter Sprint">
          <Button
            variant={sprintFilter === "ALL" ? "primary" : "quiet"}
            onClick={() => {
              setSprintFilter("ALL");
            }}
          >
            Semua Sprint
          </Button>
          {activeSprintCode.length > 0 && (
            <Button
              variant={sprintFilter === "ACTIVE" ? "primary" : "quiet"}
              onClick={() => {
                setSprintFilter("ACTIVE");
              }}
            >
              {`Sprint Aktif (${activeSprintCode})`}
            </Button>
          )}
          <Button
            variant={sprintFilter === "BACKLOG_POOL" ? "primary" : "quiet"}
            onClick={() => {
              setSprintFilter("BACKLOG_POOL");
            }}
          >
            Product Backlog
          </Button>
          {workbench.sprints.map((sp) => (
            <Button
              key={sp.id}
              variant={sprintFilter === sp.code ? "primary" : "quiet"}
              onClick={() => {
                setSprintFilter(sp.code);
              }}
            >
              {sp.code}
            </Button>
          ))}
        </div>
      )}

      {workbench.tasks.length > 0 && (
        <div className="row" role="region" aria-label="Filter Assignee">
          <Button
            variant={assigneeFilter === "ALL" ? "primary" : "quiet"}
            onClick={() => {
              setAssigneeFilter("ALL");
            }}
          >
            Semua
          </Button>
          <Button
            variant={assigneeFilter === "MINE" ? "primary" : "quiet"}
            onClick={() => {
              setAssigneeFilter("MINE");
            }}
          >
            Tugas Saya
          </Button>
          <Button
            variant={assigneeFilter === "UNASSIGNED" ? "primary" : "quiet"}
            onClick={() => {
              setAssigneeFilter("UNASSIGNED");
            }}
          >
            Belum Di-assign
          </Button>
          {workbench.members.map((member) => (
            <Button
              key={member.userId}
              variant={assigneeFilter === member.userId ? "primary" : "quiet"}
              onClick={() => {
                setAssigneeFilter(member.userId);
              }}
            >
              {member.email}
            </Button>
          ))}
        </div>
      )}

      {availableLabels.length > 0 && (
        <div className="row" role="region" aria-label="Filter Label">
          <Button
            variant={labelFilter === "ALL" ? "primary" : "quiet"}
            onClick={() => {
              setLabelFilter("ALL");
            }}
          >
            Semua Label
          </Button>
          {availableLabels.map((lbl) => (
            <Button
              key={lbl}
              variant={labelFilter === lbl ? "primary" : "quiet"}
              onClick={() => {
                setLabelFilter(lbl);
              }}
            >
              {lbl}
            </Button>
          ))}
        </div>
      )}

      {workbench.tasks.length === 0 ? (
        <div className="panel state">
          <h2>Belum ada tiket di papan ini</h2>
          <p className="quiet">
            Buat tiket pertama atau setujui ADR pengganti untuk menerbitkan
            tiket REFACTOR otomatis.
          </p>
          {canMutate && (
            <Button
              onClick={() => {
                setCreating(true);
              }}
            >
              Buat Tiket Pertama
            </Button>
          )}
        </div>
      ) : filteredTasks.length === 0 ? (
        <div className="panel state">
          <h2>Tidak ada kartu cocok dengan filter saat ini</h2>
          <p className="quiet">
            Ubah kata kunci pencarian atau reset filter untuk melihat semua
            kartu proyek.
          </p>
          <Button
            variant="quiet"
            onClick={() => {
              setSearchQuery("");
              setSprintFilter("ALL");
              setAssigneeFilter("ALL");
              setLabelFilter("ALL");
            }}
          >
            Reset Filter
          </Button>
        </div>
      ) : (
        <div className="workbench-split">
          <div className="stack">
            <div
              className="kanban-mobile-switcher"
              role="region"
              aria-label="Pilih Kolom Ponsel"
            >
              {visibleColumns.map((col) => {
                const count = filteredTasks.filter(
                  (t) => t.status === col.id,
                ).length;
                return (
                  <Button
                    key={col.id}
                    variant={mobileColumn === col.id ? "primary" : "quiet"}
                    onClick={() => {
                      setMobileColumn(col.id);
                    }}
                  >
                    {`${col.label} (${count})`}
                  </Button>
                );
              })}
            </div>

            <div
              ref={boardScrollRef}
              className="kanban-board-scroll"
              aria-label="6 Kolom Kanban"
            >
              {buildSwimlanes(filteredTasks, swimlaneMode).map((lane) => (
                <div key={lane.key} className="swimlane-section stack">
                  {lane.label.length > 0 && (
                    <div className="swimlane-header">
                      <strong>{lane.label}</strong>
                      <span className="mono">{`${lane.tasks.length} kartu`}</span>
                    </div>
                  )}
                  <div className="kanban-grid-6">
                    {visibleColumns.map((col) => {
                      const colTasks = lane.tasks.filter(
                        (item) => item.status === col.id,
                      );
                      const colLimit = columnLimits[col.id] ?? PAGE_STEP;
                      const visibleColTasks = colTasks.slice(0, colLimit);
                      const hiddenCount =
                        colTasks.length - visibleColTasks.length;
                      const isDropTargetCol =
                        dragSession !== null &&
                        dragSession.targetStatus === col.id;
                      const colClasses = [
                        "kanban-column",
                        mobileColumn === col.id
                          ? "kanban-column-mobile-active"
                          : "",
                        isDropTargetCol ? "kanban-column-drop-target" : "",
                      ]
                        .filter((c) => c.length > 0)
                        .join(" ");
                      return (
                        <div
                          key={`${lane.key}-${col.id}`}
                          className={colClasses}
                          data-drop-column={col.id}
                        >
                          <div className="kanban-col-header">
                            <h2>{col.label}</h2>
                            <span className="mono">
                              {col.id === "IN_PROGRESS"
                                ? `${colTasks.length} / ${workbench.project.wipLimit}`
                                : `${colTasks.length} tiket`}
                            </span>
                          </div>
                          {visibleColTasks.length === 0 ? (
                            <p className="quiet kanban-empty-slot">
                              {isDropTargetCol
                                ? "Lepaskan kartu di kolom ini"
                                : "Kolom kosong"}
                            </p>
                          ) : (
                            visibleColTasks.map((item) => {
                              const showBeforeLine =
                                dragSession?.slotKey ===
                                `${col.id}:before:${item.code}`;
                              const showAfterLine =
                                dragSession?.slotKey ===
                                `${col.id}:after:${item.code}`;
                              return (
                                <div key={item.id} className="kanban-card-slot">
                                  {showBeforeLine && (
                                    <div
                                      className="kanban-drop-line"
                                      aria-hidden="true"
                                    />
                                  )}
                                  <TaskCard
                                    projectId={workbench.project.id}
                                    item={item}
                                    canMutate={canMutate}
                                    canDrag={sortMode === "manual"}
                                    isDragging={
                                      dragSession?.taskCode === item.code
                                    }
                                    selected={activeTaskCode === item.code}
                                    bulkSelected={bulkCodes.includes(item.code)}
                                    onToggleBulk={() => {
                                      toggleBulkCode(item.code);
                                    }}
                                    onSelect={() => {
                                      setSelectedTask(item.code);
                                    }}
                                    onOpenDetail={() => {
                                      openDetail(item.code);
                                    }}
                                    onOpenMove={() => {
                                      setMoveDialog({ taskCode: item.code });
                                    }}
                                    onQuickStatus={(next) => {
                                      commitMove(item, next);
                                    }}
                                    onStartPointerDrag={startPointerDrag}
                                  />
                                  {showAfterLine && (
                                    <div
                                      className="kanban-drop-line"
                                      aria-hidden="true"
                                    />
                                  )}
                                </div>
                              );
                            })
                          )}
                          {hiddenCount > 0 && (
                            <Button
                              variant="quiet"
                              onClick={() => {
                                setColumnLimits((prev) => ({
                                  ...prev,
                                  [col.id]:
                                    (prev[col.id] ?? PAGE_STEP) + PAGE_STEP,
                                }));
                              }}
                            >
                              {`Muat lebih banyak (${hiddenCount} tersisa di kolom)`}
                            </Button>
                          )}
                          {dragSession?.slotKey === `${col.id}:last` &&
                            visibleColTasks.length > 0 && (
                              <div
                                className="kanban-drop-line"
                                aria-hidden="true"
                              />
                            )}
                        </div>
                      );
                    })}
                  </div>
                </div>
              ))}
            </div>

            {cancelledTasks.length > 0 && (
              <details className="kanban-archive">
                <summary className="kanban-archive-summary">
                  <span>{`Arsip CANCELLED (${cancelledTasks.length})`}</span>
                  <span className="mono">Klik untuk lihat</span>
                </summary>
                <div className="kanban-archive-grid">
                  {cancelledTasks.map((item) => (
                    <TaskCard
                      key={item.id}
                      projectId={workbench.project.id}
                      item={item}
                      canMutate={canMutate}
                      canDrag={false}
                      isDragging={false}
                      selected={activeTaskCode === item.code}
                      onSelect={() => {
                        setSelectedTask(item.code);
                      }}
                      onOpenDetail={() => {
                        openDetail(item.code);
                      }}
                      onOpenMove={() => {
                        setMoveDialog({ taskCode: item.code });
                      }}
                      onQuickStatus={(next) => {
                        commitMove(item, next);
                      }}
                      onStartPointerDrag={startPointerDrag}
                    />
                  ))}
                </div>
              </details>
            )}
          </div>

          {activeTaskCode !== null && (
            <CapsuleInspector
              projectId={workbench.project.id}
              taskCode={activeTaskCode}
            />
          )}
        </div>
      )}

      {bulkOpen && selectedBulkTasks.length > 0 && (
        <BulkEditDialog
          workbench={workbench}
          selectedTasks={selectedBulkTasks}
          onClearSelection={() => {
            setBulkCodes([]);
          }}
          onClose={() => {
            setBulkOpen(false);
          }}
        />
      )}

      {creating && (
        <CreateTaskDialog
          projectId={workbench.project.id}
          members={workbench.members}
          epics={workbench.epics}
          sprints={workbench.sprints}
          defaultDodTemplate={workbench.project.defaultDodTemplate}
          customLabels={workbench.project.customLabels}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}

      {detailTask !== null && (
        <TaskDetailDialog
          projectId={workbench.project.id}
          item={detailTask}
          canMutate={canMutate}
          members={workbench.members}
          epics={workbench.epics}
          sprints={workbench.sprints}
          customLabels={workbench.project.customLabels}
          onOpenMove={(presetStatus) => {
            setMoveDialog({
              taskCode: detailTask.code,
              ...(presetStatus !== undefined
                ? { initialStatus: presetStatus }
                : {}),
            });
          }}
          onInspectCapsule={() => {
            setSelectedTask(detailTask.code);
            closeDetail();
          }}
          onClose={closeDetail}
        />
      )}

      {moveDialog !== null && moveDialogTask !== null && (
        <MoveTaskDialog
          projectId={workbench.project.id}
          item={moveDialogTask}
          allTasks={workbench.tasks}
          orderVersion={workbench.project.orderVersion}
          {...(moveDialog.initialStatus !== undefined
            ? { initialStatus: moveDialog.initialStatus }
            : {})}
          {...(moveDialog.initialPlacement !== undefined
            ? { initialPlacement: moveDialog.initialPlacement }
            : {})}
          onMoved={(updated, previousStatus) => {
            const msg = `${updated.code} dipindahkan ke ${updated.status}.`;
            announce(msg);
            if (
              updated.status !== "CANCELLED" &&
              updated.status !== "DONE" &&
              previousStatus !== "DONE"
            ) {
              setUndoEntry({
                taskCode: updated.code,
                fromStatus: previousStatus,
                toStatus: parseTaskStatus(updated.status),
                previousVersion: moveDialogTask.version,
                newVersion: updated.version,
                summary: msg,
              });
            }
          }}
          onClose={() => {
            setMoveDialog(null);
          }}
        />
      )}
    </section>
  );
}
