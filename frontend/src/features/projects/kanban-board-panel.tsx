import { useQuery } from "@tanstack/react-query";
import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type MouseEvent,
  type WheelEvent,
} from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { Button } from "@/components/ui/button";
import { SelectField, TextField } from "@/components/ui/fields";
import {
  AlertIcon,
  CheckIcon,
  CheckSquareIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  CpuIcon,
  GripIcon,
  LinkIcon,
  MoveIcon,
  PlusIcon,
  RotateCcwIcon,
  SlidersIcon,
  SquareIcon,
} from "@/components/ui/icons";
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
const DND_MIME = "application/x-minikanban-task";

const sortOptions = [
  { id: "manual", name: "Urutan: Manual" },
  { id: "priority", name: "Urutan: Prioritas" },
  { id: "age", name: "Urutan: Usia" },
] as const;

const swimlaneOptions = [
  { id: "NONE", name: "Swimlane: Tanpa" },
  { id: "EPIC", name: "Swimlane: Epic" },
  { id: "ASSIGNEE", name: "Swimlane: Assignee" },
  { id: "PRIORITY", name: "Swimlane: Prioritas" },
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
  if (filter === "ALL" || filter.length === 0) {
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
  if (sprintFilter === "ALL" || sprintFilter.length === 0) {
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
  if (labelFilter === "ALL" || labelFilter.length === 0) {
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

function initialsOf(raw: string): string {
  const clean = raw.split("@")[0] ?? raw;
  const parts = clean.split(/[\s._-]+/).filter((p) => p.length > 0);
  if (parts.length >= 2) {
    return `${parts[0]?.[0] ?? ""}${parts[1]?.[0] ?? ""}`.toUpperCase();
  }
  return clean.slice(0, 2).toUpperCase() || "?";
}

function laneDotClass(col: BoardColumn): string {
  if (col === "READY") {
    return "lane-dot lane-dot-ready";
  }
  if (col === "IN_PROGRESS") {
    return "lane-dot lane-dot-progress";
  }
  if (col === "BLOCKED") {
    return "lane-dot lane-dot-blocked";
  }
  if (col === "IN_REVIEW") {
    return "lane-dot lane-dot-review";
  }
  if (col === "DONE") {
    return "lane-dot lane-dot-done";
  }
  return "lane-dot";
}

function priorityPillClass(priority: string): string {
  if (priority === "P0") {
    return "priority-pill priority-p0";
  }
  if (priority === "P1") {
    return "priority-pill priority-p1";
  }
  return "priority-pill priority-p2";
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

function CompactTaskCard({
  item,
  canMutate,
  canDrag,
  isDragging,
  bulkSelected,
  onToggleBulk,
  onOpenDetail,
  onOpenMove,
  onNativeDragStart,
  onNativeDragEnd,
  onCardDragOver,
  onCardDrop,
  onStartTouchDrag,
}: {
  item: Task;
  canMutate: boolean;
  canDrag: boolean;
  isDragging: boolean;
  bulkSelected?: boolean;
  onToggleBulk?: () => void;
  onOpenDetail: () => void;
  onOpenMove: () => void;
  onNativeDragStart: (item: Task, event: DragEvent<HTMLElement>) => void;
  onNativeDragEnd: () => void;
  onCardDragOver: (item: Task, event: DragEvent<HTMLElement>) => void;
  onCardDrop: (item: Task, event: DragEvent<HTMLElement>) => void;
  onStartTouchDrag: (
    item: Task,
    pointerId: number,
    pointerType: string,
    clientX: number,
    clientY: number,
  ) => void;
}) {
  const dodDone = item.dodChecklist.filter((c) => c.done).length;
  const dodTotal = item.dodChecklist.length;
  const visibleLabels = item.labels.slice(0, 2);
  const extraLabels = item.labels.length - visibleLabels.length;
  const hasFooter =
    dodTotal > 0 ||
    item.dependsOnCodes.length > 0 ||
    item.status === "BLOCKED" ||
    item.driftStatus !== "CLEAN" ||
    item.claimedByAgent.length > 0 ||
    visibleLabels.length > 0 ||
    item.assigneeLabel.length > 0;

  const classes = [
    "kanban-card",
    bulkSelected ? "kanban-card-selected" : "",
    item.status === "BLOCKED" ? "kanban-card-blocked" : "",
    isDragging ? "kanban-card-dragging" : "",
  ]
    .filter((name) => name.length > 0)
    .join(" ");

  const draggable = canMutate && canDrag;

  return (
    <article
      className={classes}
      draggable={draggable}
      data-drop-card={item.code}
      data-drop-column={item.status}
      onDragStart={(event) => {
        if (!draggable) {
          event.preventDefault();
          return;
        }
        onNativeDragStart(item, event);
      }}
      onDragEnd={onNativeDragEnd}
      onDragOver={(event) => {
        onCardDragOver(item, event);
      }}
      onDrop={(event) => {
        onCardDrop(item, event);
      }}
    >
      {/* Row 1: Grip + Code + Priority + SP + Micro Actions */}
      <div className="card-top-row">
        <div className="card-id-group">
          {canMutate && (
            <Button
              variant="handle"
              size="xs"
              disabled={!canDrag}
              aria-label={`Seret ${item.code}`}
              title={
                canDrag
                  ? `Seret kartu ${item.code} untuk memindahkan`
                  : "Kembali ke Urutan manual untuk menyeret kartu"
              }
              onPointerDown={(event) => {
                if (!canDrag || event.pointerType !== "touch") {
                  return;
                }
                onStartTouchDrag(
                  item,
                  event.pointerId,
                  event.pointerType,
                  event.clientX,
                  event.clientY,
                );
              }}
            >
              <GripIcon size={12} />
            </Button>
          )}
          <span className="card-code">{item.code}</span>
          <span className={priorityPillClass(item.priority)}>
            {item.priority}
          </span>
          {item.taskType !== "FEATURE" && (
            <span className="type-pill">{item.taskType}</span>
          )}
        </div>

        <div className="card-actions-micro">
          {item.storyPoints > 0 && (
            <span
              className="sp-pill"
              title={`${item.storyPoints} Story Points`}
            >
              {`${item.storyPoints} SP`}
            </span>
          )}
          {canMutate && (
            <Button
              variant="icon"
              size="xs"
              aria-label={`Pindahkan ${item.code}`}
              title={`Pindahkan ${item.code}`}
              onClick={onOpenMove}
            >
              <MoveIcon size={12} />
            </Button>
          )}
          {canMutate && onToggleBulk !== undefined && (
            <Button
              variant="icon"
              size="xs"
              active={bulkSelected}
              aria-pressed={bulkSelected}
              aria-label={`Pilih ${item.code} untuk edit massal`}
              title="Pilih untuk edit massal"
              onClick={onToggleBulk}
            >
              {bulkSelected ? (
                <CheckSquareIcon size={12} />
              ) : (
                <SquareIcon size={12} />
              )}
            </Button>
          )}
        </div>
      </div>

      {/* Row 2: Crisp 2-line clamped Title — semantic deep-link so grabbing title drags the whole card */}
      <a
        href={`?task=${encodeURIComponent(item.code)}`}
        draggable={false}
        className="button-card-title"
        title={item.title}
        aria-label={`Detail ${item.code}: ${item.title}`}
        onClick={(event) => {
          if (
            event.metaKey ||
            event.ctrlKey ||
            event.shiftKey ||
            event.altKey
          ) {
            return;
          }
          event.preventDefault();
          onOpenDetail();
        }}
      >
        {item.title}
      </a>

      {/* Row 3: Micro Icon Meta Footer */}
      {hasFooter && (
        <div className="card-footer-row">
          <div className="card-meta-icons">
            {dodTotal > 0 && (
              <span
                className={
                  dodDone === dodTotal
                    ? "micro-stat micro-stat-ok"
                    : "micro-stat"
                }
                title={`Definition of Done: ${dodDone}/${dodTotal}`}
              >
                <CheckIcon size={12} />
                {`${dodDone}/${dodTotal}`}
              </span>
            )}
            {item.dependsOnCodes.length > 0 && (
              <span
                className="micro-stat"
                title={`Depends on: ${item.dependsOnCodes.join(", ")}`}
              >
                <LinkIcon size={12} />
                {item.dependsOnCodes.length}
              </span>
            )}
            {item.status === "BLOCKED" && (
              <span
                className="micro-stat micro-stat-danger"
                title={item.blockedReason || "Kartu terblokir"}
              >
                <AlertIcon size={12} />
                Blokir
              </span>
            )}
            {item.status !== "BLOCKED" && item.driftStatus !== "CLEAN" && (
              <span
                className="micro-stat micro-stat-warn"
                title={`Drift: ${item.driftStatus}`}
              >
                <AlertIcon size={12} />
                Drift
              </span>
            )}
            {item.claimedByAgent.length > 0 && (
              <span
                className="micro-stat micro-stat-ok"
                title={`Lease AI Agent: ${item.claimedByAgent}`}
              >
                <CpuIcon size={12} />
              </span>
            )}
            {visibleLabels.map((lbl) => (
              <span key={lbl} className="micro-tag" title={lbl}>
                {lbl}
              </span>
            ))}
            {extraLabels > 0 && (
              <span
                className="micro-tag"
                title={item.labels.slice(2).join(", ")}
              >
                {`+${extraLabels}`}
              </span>
            )}
          </div>
          {item.assigneeLabel.length > 0 && (
            <span className="card-avatar" title={`PIC: ${item.assigneeLabel}`}>
              {initialsOf(item.assigneeLabel)}
            </span>
          )}
        </div>
      )}
    </article>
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
  const [isPanning, setIsPanning] = useState<boolean>(false);
  const [mobileFiltersOpen, setMobileFiltersOpen] = useState<boolean>(false);

  const boardScrollRef = useRef<HTMLDivElement>(null);
  const dragSessionRef = useRef<DragSession | null>(null);
  const tasksRef = useRef<readonly Task[]>(workbench.tasks);
  const orderVersionRef = useRef<number>(workbench.project.orderVersion);
  const pendingDragCleanupRef = useRef<(() => void) | null>(null);
  const panStateRef = useRef<{
    startX: number;
    startScrollLeft: number;
  } | null>(null);

  useEffect(() => {
    tasksRef.current = workbench.tasks;
    orderVersionRef.current = workbench.project.orderVersion;
  }, [workbench.tasks, workbench.project.orderVersion]);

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

  const sprintSelectOptions = useMemo(() => {
    const opts: { id: string; name: string }[] = [];
    if (activeSprintCode.length > 0) {
      opts.push({ id: "ACTIVE", name: `Sprint Aktif (${activeSprintCode})` });
    }
    opts.push({ id: "BACKLOG_POOL", name: "Product Backlog" });
    for (const sp of workbench.sprints) {
      opts.push({ id: sp.code, name: `${sp.code} · ${sp.name}` });
    }
    return opts;
  }, [activeSprintCode, workbench.sprints]);

  const assigneeSelectOptions = useMemo(() => {
    const opts: { id: string; name: string }[] = [
      { id: "MINE", name: "Tugas Saya" },
      { id: "UNASSIGNED", name: "Belum Di-assign" },
    ];
    for (const member of workbench.members) {
      opts.push({ id: member.userId, name: member.email });
    }
    return opts;
  }, [workbench.members]);

  const labelSelectOptions = useMemo(
    () => availableLabels.map((lbl) => ({ id: lbl, name: lbl })),
    [availableLabels],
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

  const activeDropdownFilterCount = [
    sprintFilter !== "ALL" && sprintFilter.length > 0,
    assigneeFilter !== "ALL" && assigneeFilter.length > 0,
    labelFilter !== "ALL" && labelFilter.length > 0,
    sortMode !== "manual",
    swimlaneMode !== "NONE",
  ].filter(Boolean).length;

  const hasFilters =
    searchQuery.trim().length > 0 || activeDropdownFilterCount > 0;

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

  function resetAllFilters(): void {
    setSearchQuery("");
    setSprintFilter("ALL");
    setAssigneeFilter("ALL");
    setLabelFilter("ALL");
    setSortMode("manual");
    setSwimlaneMode("NONE");
  }

  function nudgeBoard(deltaX: number): void {
    boardScrollRef.current?.scrollBy({ left: deltaX, behavior: "smooth" });
  }

  function autoScrollEdge(clientX: number): void {
    const scroller = boardScrollRef.current;
    if (scroller === null) {
      return;
    }
    const rect = scroller.getBoundingClientRect();
    const edge = 72;
    if (clientX < rect.left + edge) {
      scroller.scrollLeft -= 16;
    } else if (clientX > rect.right - edge) {
      scroller.scrollLeft += 16;
    }
  }

  function commitMove(
    task: Task,
    targetStatus: TaskStatus,
    placement?: TaskPlacement,
  ): void {
    if (
      task.status === targetStatus &&
      placement?.mode === "last" &&
      tasksRef.current.filter((t) => t.status === targetStatus).at(-1)?.code ===
        task.code
    ) {
      return;
    }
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
            notices.success(msg);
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

  function clearDrag(): void {
    dragSessionRef.current = null;
    setDragSession(null);
  }

  function readDraggedTaskCode(event: DragEvent<HTMLElement>): string {
    if (dragSessionRef.current !== null) {
      return dragSessionRef.current.taskCode;
    }
    const custom = event.dataTransfer.getData(DND_MIME).trim().toUpperCase();
    if (custom.length > 0) {
      return custom;
    }
    return event.dataTransfer.getData("text/plain").trim().toUpperCase();
  }

  function updateDragTarget(
    draggedCode: string,
    targetStatus: BoardColumn,
    placement: TaskPlacement,
    slotKey: string,
  ): void {
    const prev = dragSessionRef.current;
    if (prev !== null && prev.slotKey === slotKey) {
      return;
    }
    const sourceTask = tasksRef.current.find((t) => t.code === draggedCode);
    const next: DragSession = {
      taskCode: draggedCode,
      sourceStatus:
        prev?.sourceStatus ?? parseTaskStatus(sourceTask?.status ?? "BACKLOG"),
      targetStatus,
      placement,
      slotKey,
    };
    dragSessionRef.current = next;
    setDragSession(next);
  }

  function handleNativeDragStart(
    item: Task,
    event: DragEvent<HTMLElement>,
  ): void {
    event.dataTransfer.effectAllowed = "move";
    event.dataTransfer.setData(DND_MIME, item.code);
    event.dataTransfer.setData("text/plain", item.code);
    const next: DragSession = {
      taskCode: item.code,
      sourceStatus: parseTaskStatus(item.status),
      targetStatus: null,
      placement: null,
      slotKey: null,
    };
    dragSessionRef.current = next;
    // Defer visual dimming to next frame so Chromium captures an opaque drag ghost.
    window.requestAnimationFrame(() => {
      if (dragSessionRef.current?.taskCode === item.code) {
        setDragSession(next);
      }
    });
  }

  function handleCardDragOver(
    anchorItem: Task,
    event: DragEvent<HTMLElement>,
  ): void {
    const col = parseBoardColumn(anchorItem.status);
    if (col === null) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    event.dataTransfer.dropEffect = "move";
    autoScrollEdge(event.clientX);
    const draggedCode = readDraggedTaskCode(event);
    if (draggedCode.length === 0 || draggedCode === anchorItem.code) {
      return;
    }
    const rect = event.currentTarget.getBoundingClientRect();
    const mode =
      event.clientY < rect.top + rect.height / 2
        ? ("before" as const)
        : ("after" as const);
    updateDragTarget(
      draggedCode,
      col,
      { mode, anchorCode: anchorItem.code },
      `${col}:${mode}:${anchorItem.code}`,
    );
  }

  function handleCardDrop(
    anchorItem: Task,
    event: DragEvent<HTMLElement>,
  ): void {
    const col = parseBoardColumn(anchorItem.status);
    if (col === null) {
      return;
    }
    event.preventDefault();
    event.stopPropagation();
    const draggedCode = readDraggedTaskCode(event);
    clearDrag();
    if (draggedCode.length === 0 || draggedCode === anchorItem.code) {
      return;
    }
    const draggedTask = tasksRef.current.find((t) => t.code === draggedCode);
    if (draggedTask === undefined) {
      return;
    }
    const rect = event.currentTarget.getBoundingClientRect();
    const mode =
      event.clientY < rect.top + rect.height / 2
        ? ("before" as const)
        : ("after" as const);
    commitMove(draggedTask, col, { mode, anchorCode: anchorItem.code });
  }

  function handleColumnDragOver(
    col: BoardColumn,
    event: DragEvent<HTMLElement>,
  ): void {
    event.preventDefault();
    event.dataTransfer.dropEffect = "move";
    autoScrollEdge(event.clientX);
    const draggedCode = readDraggedTaskCode(event);
    if (draggedCode.length === 0) {
      return;
    }
    updateDragTarget(draggedCode, col, { mode: "last" }, `${col}:last`);
  }

  function handleColumnDrop(
    col: BoardColumn,
    event: DragEvent<HTMLElement>,
  ): void {
    event.preventDefault();
    event.stopPropagation();
    const draggedCode = readDraggedTaskCode(event);
    clearDrag();
    if (draggedCode.length === 0) {
      return;
    }
    const draggedTask = tasksRef.current.find((t) => t.code === draggedCode);
    if (draggedTask === undefined) {
      return;
    }
    commitMove(draggedTask, col, { mode: "last" });
  }

  function handleBoardWheel(event: WheelEvent<HTMLDivElement>): void {
    if (!event.shiftKey || boardScrollRef.current === null) {
      return;
    }
    if (Math.abs(event.deltaY) > Math.abs(event.deltaX)) {
      boardScrollRef.current.scrollLeft += event.deltaY;
    }
  }

  function handleBoardMouseDown(event: MouseEvent<HTMLDivElement>): void {
    if (event.button !== 0 || boardScrollRef.current === null) {
      return;
    }
    if (!(event.target instanceof HTMLElement)) {
      return;
    }
    if (
      event.target.closest(
        ".kanban-card, button, input, select, textarea, a, summary",
      ) !== null
    ) {
      return;
    }
    const scroller = boardScrollRef.current;
    panStateRef.current = {
      startX: event.clientX,
      startScrollLeft: scroller.scrollLeft,
    };
    setIsPanning(true);

    const onMouseMove = (moveEvent: globalThis.MouseEvent): void => {
      if (panStateRef.current === null || boardScrollRef.current === null) {
        return;
      }
      const dx = moveEvent.clientX - panStateRef.current.startX;
      boardScrollRef.current.scrollLeft =
        panStateRef.current.startScrollLeft - dx;
    };
    const onMouseUp = (): void => {
      panStateRef.current = null;
      setIsPanning(false);
      window.removeEventListener("mousemove", onMouseMove);
      window.removeEventListener("mouseup", onMouseUp);
    };
    window.addEventListener("mousemove", onMouseMove);
    window.addEventListener("mouseup", onMouseUp);
  }

  function startTouchDrag(
    item: Task,
    pointerId: number,
    pointerType: string,
    startX: number,
    startY: number,
  ): void {
    if (!canMutate || sortMode !== "manual" || pointerType !== "touch") {
      return;
    }
    pendingDragCleanupRef.current?.();
    let active = false;
    let pointerX = startX;
    let pointerY = startY;
    let holdTimer: ReturnType<typeof setTimeout> | null = setTimeout(() => {
      active = true;
      const hit = hitTestDropTarget(pointerX, pointerY, item.code);
      const next: DragSession = {
        taskCode: item.code,
        sourceStatus: parseTaskStatus(item.status),
        targetStatus: hit.targetStatus,
        placement: hit.placement,
        slotKey: hit.slotKey,
      };
      dragSessionRef.current = next;
      setDragSession(next);
    }, 250);

    const stopAll = (cancelOnly: boolean): void => {
      if (holdTimer !== null) {
        clearTimeout(holdTimer);
        holdTimer = null;
      }
      window.removeEventListener("pointermove", onMove);
      window.removeEventListener("pointerup", onUp);
      window.removeEventListener("pointercancel", onCancel);
      pendingDragCleanupRef.current = null;

      const snapshot = dragSessionRef.current;
      clearDrag();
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
      }
    };

    const onMove = (ev: PointerEvent): void => {
      if (ev.pointerId !== pointerId) {
        return;
      }
      pointerX = ev.clientX;
      pointerY = ev.clientY;
      if (!active) {
        if (Math.hypot(pointerX - startX, pointerY - startY) > 10) {
          stopAll(true);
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
      if (ev.pointerId === pointerId) {
        stopAll(false);
      }
    };
    const onCancel = (ev: PointerEvent): void => {
      if (ev.pointerId === pointerId) {
        stopAll(true);
      }
    };

    window.addEventListener("pointermove", onMove);
    window.addEventListener("pointerup", onUp);
    window.addEventListener("pointercancel", onCancel);
    pendingDragCleanupRef.current = () => {
      stopAll(true);
    };
  }

  return (
    <section className="kanban-workspace" aria-label="Papan Kanban">
      <div
        role="status"
        aria-live="polite"
        aria-atomic="true"
        className="visually-hidden"
      >
        {announcement}
      </div>

      {/* Single-Row Compact Filter & Action Toolbar */}
      <div
        className="kanban-control-bar"
        role="region"
        aria-label="Cari dan Urutkan Papan"
      >
        <div className="kanban-toolbar-primary">
          <div className="kanban-search-wrap">
            <TextField
              compact
              label="Cari kode atau judul"
              value={searchQuery}
              placeholder="Cari kode, judul, PIC, label..."
              onValueChange={setSearchQuery}
            />
          </div>

          <Button
            variant="quiet"
            size="sm"
            active={mobileFiltersOpen || activeDropdownFilterCount > 0}
            className="kanban-mobile-filter-toggle"
            aria-expanded={mobileFiltersOpen}
            onClick={() => {
              setMobileFiltersOpen((prev) => !prev);
            }}
          >
            <SlidersIcon size={13} />
            <span>
              {activeDropdownFilterCount > 0
                ? `Filter (${activeDropdownFilterCount})`
                : "Filter"}
            </span>
          </Button>
        </div>

        <div
          className={
            mobileFiltersOpen
              ? "kanban-filters-group is-open"
              : "kanban-filters-group"
          }
        >
          {workbench.sprints.length > 0 && (
            <div className="kanban-filter-select">
              <SelectField
                compact
                label="Filter Sprint"
                placeholder="Semua Sprint"
                value={sprintFilter === "ALL" ? "" : sprintFilter}
                options={sprintSelectOptions}
                onValueChange={(next) => {
                  setSprintFilter(next.length === 0 ? "ALL" : next);
                }}
              />
            </div>
          )}

          {workbench.tasks.length > 0 && (
            <div className="kanban-filter-select">
              <SelectField
                compact
                label="Filter Assignee"
                placeholder="Semua PIC"
                value={assigneeFilter === "ALL" ? "" : assigneeFilter}
                options={assigneeSelectOptions}
                onValueChange={(next) => {
                  setAssigneeFilter(next.length === 0 ? "ALL" : next);
                }}
              />
            </div>
          )}

          {availableLabels.length > 0 && (
            <div className="kanban-filter-select">
              <SelectField
                compact
                label="Filter Label"
                placeholder="Semua Label"
                value={labelFilter === "ALL" ? "" : labelFilter}
                options={labelSelectOptions}
                onValueChange={(next) => {
                  setLabelFilter(next.length === 0 ? "ALL" : next);
                }}
              />
            </div>
          )}

          <div className="kanban-filter-select">
            <SelectField
              compact
              label="Swimlane (Visual)"
              placeholder="Swimlane: Tanpa"
              value={swimlaneMode}
              options={swimlaneOptions}
              onValueChange={(next) => {
                setSwimlaneMode(parseSwimlaneMode(next));
              }}
            />
          </div>

          <div className="kanban-filter-select">
            <SelectField
              compact
              label="Urutan kartu"
              placeholder="Urutan: Manual"
              value={sortMode}
              options={sortOptions}
              onValueChange={(next) => {
                setSortMode(parseSortMode(next));
              }}
            />
          </div>
        </div>

        <div className="kanban-actions-group">
          {hasFilters && (
            <Button variant="quiet" size="sm" onClick={resetAllFilters}>
              <RotateCcwIcon size={13} />
              Reset Filter
            </Button>
          )}
          <div className="kanban-pan-controls" aria-label="Geser papan">
            <Button
              variant="icon"
              size="sm"
              aria-label="Geser papan ke kiri"
              title="Geser papan ke kiri"
              onClick={() => {
                nudgeBoard(-300);
              }}
            >
              <ChevronLeftIcon size={15} />
            </Button>
            <Button
              variant="icon"
              size="sm"
              aria-label="Geser papan ke kanan"
              title="Geser papan ke kanan"
              onClick={() => {
                nudgeBoard(300);
              }}
            >
              <ChevronRightIcon size={15} />
            </Button>
          </div>
          {canMutate && (
            <Button
              size="sm"
              onClick={() => {
                setCreating(true);
              }}
            >
              <PlusIcon size={14} />
              Buat Tiket
            </Button>
          )}
        </div>
      </div>

      {/* Slim Metrics & Drag Hint Strip */}
      <div className="kanban-meta-strip">
        <span className="mono">
          {`${workbench.viewerRole} · WIP ${activeWipCount}/${workbench.project.wipLimit} · Alur ${inFlowWipCount} · Review tertua ${formatAgeHours(workbench.metrics.oldestReviewAgeHrs)} · r${workbench.project.orderVersion}`}
        </span>
        <span>
          Seret kartu antar kolom atau klik judul untuk detail &amp; kapsul MCP
        </span>
      </div>

      {canMutate && selectedBulkTasks.length > 0 && (
        <div className="bulk-bar" role="region" aria-label="Bilah Edit Massal">
          <span className="mono">{`${selectedBulkTasks.length} kartu dipilih`}</span>
          <div className="row-tight">
            <Button
              size="sm"
              onClick={() => {
                setBulkOpen(true);
              }}
            >
              {`Edit Massal (${selectedBulkTasks.length})`}
            </Button>
            <Button
              variant="quiet"
              size="sm"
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
            Pengurutan otomatis aktif. Seret kartu dinonaktifkan sementara
            (tombol Pindahkan tetap tersedia).
          </p>
          <Button
            variant="quiet"
            size="sm"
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
            Pembaruan papan diterima dan akan disinkronkan setelah selesai
            menyeret.
          </p>
        </div>
      )}

      {undoEntry !== null && (
        <div className="notice" role="status">
          <p>{undoEntry.summary}</p>
          <div className="row-tight">
            <Button
              variant="quiet"
              size="sm"
              disabled={transition.isPending}
              onClick={handleUndo}
            >
              Urungkan
            </Button>
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                setUndoEntry(null);
              }}
            >
              Tutup
            </Button>
          </div>
        </div>
      )}

      {workbench.tasks.length === 0 ? (
        <div className="page-container">
          <div className="panel state">
            <h2>Belum ada tiket di papan ini</h2>
            <p className="quiet">
              Buat tiket pertama atau setujui ADR pengganti untuk menerbitkan
              tiket REFACTOR otomatis.
            </p>
            {canMutate && (
              <Button
                size="sm"
                onClick={() => {
                  setCreating(true);
                }}
              >
                <PlusIcon size={14} />
                Buat Tiket Pertama
              </Button>
            )}
          </div>
        </div>
      ) : filteredTasks.length === 0 ? (
        <div className="page-container">
          <div className="panel state">
            <h2>Tidak ada kartu cocok dengan filter saat ini</h2>
            <p className="quiet">
              Ubah kata kunci pencarian atau reset filter untuk melihat semua
              kartu proyek.
            </p>
            <Button variant="quiet" size="sm" onClick={resetAllFilters}>
              <RotateCcwIcon size={13} />
              Reset Filter
            </Button>
          </div>
        </div>
      ) : (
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
                  size="sm"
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
            className={
              isPanning
                ? "kanban-board-scroll is-panning"
                : "kanban-board-scroll"
            }
            aria-label="6 Kolom Kanban"
            onWheel={handleBoardWheel}
            onMouseDown={handleBoardMouseDown}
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
                    const isOverWip =
                      col.id === "IN_PROGRESS" &&
                      colTasks.length > workbench.project.wipLimit;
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
                        onDragOver={(event) => {
                          handleColumnDragOver(col.id, event);
                        }}
                        onDrop={(event) => {
                          handleColumnDrop(col.id, event);
                        }}
                      >
                        <div className="kanban-lane-head">
                          <div className="kanban-lane-title">
                            <span
                              className={laneDotClass(col.id)}
                              aria-hidden="true"
                            />
                            <h2>{col.label}</h2>
                          </div>
                          <span
                            className={
                              isOverWip
                                ? "lane-count lane-count-over"
                                : "lane-count"
                            }
                          >
                            {col.id === "IN_PROGRESS"
                              ? `${colTasks.length}/${workbench.project.wipLimit}`
                              : colTasks.length}
                          </span>
                        </div>

                        <div className="kanban-lane-body">
                          {visibleColTasks.length === 0 ? (
                            <div className="kanban-empty-slot">
                              {isDropTargetCol
                                ? "Lepaskan kartu di sini"
                                : "Belum ada kartu"}
                            </div>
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
                                  <CompactTaskCard
                                    item={item}
                                    canMutate={canMutate}
                                    canDrag={sortMode === "manual"}
                                    isDragging={
                                      dragSession?.taskCode === item.code
                                    }
                                    bulkSelected={bulkCodes.includes(item.code)}
                                    onToggleBulk={() => {
                                      toggleBulkCode(item.code);
                                    }}
                                    onOpenDetail={() => {
                                      openDetail(item.code);
                                    }}
                                    onOpenMove={() => {
                                      setMoveDialog({ taskCode: item.code });
                                    }}
                                    onNativeDragStart={handleNativeDragStart}
                                    onNativeDragEnd={clearDrag}
                                    onCardDragOver={handleCardDragOver}
                                    onCardDrop={handleCardDrop}
                                    onStartTouchDrag={startTouchDrag}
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
                              size="sm"
                              onClick={() => {
                                setColumnLimits((prev) => ({
                                  ...prev,
                                  [col.id]:
                                    (prev[col.id] ?? PAGE_STEP) + PAGE_STEP,
                                }));
                              }}
                            >
                              {`Muat +${hiddenCount} kartu`}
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
                <span className="mono quiet">Klik untuk buka</span>
              </summary>
              <div className="kanban-archive-grid">
                {cancelledTasks.map((item) => (
                  <CompactTaskCard
                    key={item.id}
                    item={item}
                    canMutate={canMutate}
                    canDrag={false}
                    isDragging={false}
                    onOpenDetail={() => {
                      openDetail(item.code);
                    }}
                    onOpenMove={() => {
                      setMoveDialog({ taskCode: item.code });
                    }}
                    onNativeDragStart={handleNativeDragStart}
                    onNativeDragEnd={clearDrag}
                    onCardDragOver={handleCardDragOver}
                    onCardDrop={handleCardDrop}
                    onStartTouchDrag={startTouchDrag}
                  />
                ))}
              </div>
            </details>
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
          key={detailTask.code}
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
          onQuickStatus={(next) => {
            commitMove(detailTask, next);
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
