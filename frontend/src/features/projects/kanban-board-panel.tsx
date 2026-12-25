import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import * as schema from "@/core/api/schemas";
import type { ProjectMember, ProjectWorkbench, Task } from "@/core/api/schemas";

const taskTypeOptions = [
  { id: "FEATURE", name: "FEATURE" },
  { id: "REFACTOR", name: "REFACTOR" },
  { id: "BUG", name: "BUG" },
  { id: "DESIGN", name: "DESIGN" },
  { id: "CHORE", name: "CHORE" },
] as const;

const priorityOptions = [
  { id: "P0", name: "P0 (Must-Have)" },
  { id: "P1", name: "P1 (Should-Have)" },
  { id: "P2", name: "P2 (Nice-to-Have)" },
] as const;

type BoardColumn =
  "BACKLOG" | "READY" | "IN_PROGRESS" | "BLOCKED" | "IN_REVIEW" | "DONE";

type TaskStatus = BoardColumn | "CANCELLED";

const BOARD_COLUMNS: readonly {
  readonly id: BoardColumn;
  readonly label: string;
}[] = [
  { id: "BACKLOG", label: "BACKLOG" },
  { id: "READY", label: "READY" },
  { id: "IN_PROGRESS", label: "IN_PROGRESS" },
  { id: "BLOCKED", label: "BLOCKED" },
  { id: "IN_REVIEW", label: "IN_REVIEW" },
  { id: "DONE", label: "DONE" },
] as const;

function splitCsv(raw: string): string[] {
  return raw
    .split(",")
    .map((item) => item.trim().toUpperCase())
    .filter((item) => item.length > 0);
}

function parseTaskType(
  raw: string,
): "FEATURE" | "BUG" | "REFACTOR" | "DESIGN" | "CHORE" {
  const parsed = schema.newTask.shape.taskType.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "FEATURE";
}

function parsePriority(raw: string): "P0" | "P1" | "P2" {
  const parsed = schema.newTask.shape.priority.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "P1";
}

function CreateTaskDialog({
  projectId,
  members,
  onClose,
}: {
  projectId: string;
  members: readonly ProjectMember[];
  onClose: () => void;
}) {
  const { notices } = useServices();
  const create = useAction(endpoints.projects.createTask);
  const memberOptions = members.map((member) => ({
    id: member.userId,
    name: `${member.email} (${member.memberRole})`,
  }));

  const form = useAppForm({
    defaultValues: {
      title: "",
      taskType: "FEATURE",
      priority: "P1",
      assigneeUserId: "",
      assigneeLabel: "",
      acceptanceCriteriaMd: "",
      frCsv: "",
      adrCsv: "",
      mockupCsv: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const uid = value.assigneeUserId.trim();
      const label = value.assigneeLabel.trim();
      const payload = {
        title: value.title.trim(),
        taskType: parseTaskType(value.taskType),
        priority: parsePriority(value.priority),
        acceptanceCriteriaMd: value.acceptanceCriteriaMd.trim(),
        status:
          value.acceptanceCriteriaMd.trim().length > 0
            ? ("READY" as const)
            : ("BACKLOG" as const),
        ...(uid.length > 0 ? { assigneeUserId: uid } : {}),
        ...(label.length > 0 ? { assigneeLabel: label } : {}),
        frCodes: splitCsv(value.frCsv),
        adrCodes: splitCsv(value.adrCsv),
        mockupCodes: splitCsv(value.mockupCsv),
      };
      return settled(
        create.mutateAsync(
          { params: { id: projectId }, body: payload },
          {
            onSuccess: (reply) => {
              notices.success(`Created ${reply.data.code}.`);
              onClose();
            },
          },
        ),
      );
    },
  });

  return (
    <Dialog title="Buat Tiket Kanban" onClose={onClose}>
      <form.AppForm>
        <form.Frame
          submit="Simpan Tiket"
          failure={create.error}
          onCancel={onClose}
        >
          <form.AppField
            name="title"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan judul tiket" }
                  : undefined,
            }}
          >
            {(field) => <field.Text label="Judul Tiket" />}
          </form.AppField>
          <form.AppField name="taskType">
            {(field) => (
              <field.Select
                label="Tipe Tiket"
                placeholder="Pilih tipe"
                options={taskTypeOptions}
              />
            )}
          </form.AppField>
          <form.AppField name="priority">
            {(field) => (
              <field.Select
                label="Prioritas"
                placeholder="Pilih prioritas"
                options={priorityOptions}
              />
            )}
          </form.AppField>
          {memberOptions.length > 0 && (
            <form.AppField name="assigneeUserId">
              {(field) => (
                <field.Select
                  label="Assignee (Anggota Proyek)"
                  placeholder="Belum di-assign"
                  options={memberOptions}
                />
              )}
            </form.AppField>
          )}
          <form.AppField name="assigneeLabel">
            {(field) => (
              <field.Text
                label="Label Git Teammate (opsional)"
                hint="Dipakai jika anggota belum login ke web ini"
              />
            )}
          </form.AppField>
          <form.AppField name="acceptanceCriteriaMd">
            {(field) => (
              <field.LongText label="Kriteria Penerimaan (Gherkin / DoR)" />
            )}
          </form.AppField>
          <form.AppField name="frCsv">
            {(field) => (
              <field.Text
                label="Tautan FR (pisahkan koma)"
                hint="Contoh: FR-AUTH-001"
              />
            )}
          </form.AppField>
          <form.AppField name="adrCsv">
            {(field) => (
              <field.Text
                label="Tautan ADR Aktif (pisahkan koma)"
                hint="Contoh: ADR-001"
              />
            )}
          </form.AppField>
          <form.AppField name="mockupCsv">
            {(field) => (
              <field.Text
                label="Tautan Mockup FigCraft (pisahkan koma)"
                hint="Contoh: MOCK-001"
              />
            )}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function TaskQuickActions({
  item,
  canMutate,
  pending,
  selected,
  onSelect,
  onMove,
}: {
  item: Task;
  canMutate: boolean;
  pending: boolean;
  selected: boolean;
  onSelect: () => void;
  onMove: (next: TaskStatus) => void;
}) {
  return (
    <div className="row">
      <Button variant="quiet" onClick={onSelect}>
        {selected ? "Kapsul Aktif" : "Lihat Kapsul MCP"}
      </Button>
      {canMutate && item.status === "BACKLOG" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onMove("READY");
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
            onMove("IN_PROGRESS");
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
            onMove("IN_REVIEW");
          }}
        >
          Kirim Review
        </Button>
      )}
      {canMutate && item.status === "IN_REVIEW" && (
        <Button
          disabled={pending}
          onClick={() => {
            onMove("DONE");
          }}
        >
          Tandai DONE
        </Button>
      )}
      {canMutate && item.status !== "CANCELLED" && item.status !== "DONE" && (
        <Button
          variant="quiet"
          disabled={pending}
          onClick={() => {
            onMove("CANCELLED");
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
            onMove("BACKLOG");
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
  selected,
  onSelect,
}: {
  projectId: string;
  item: Task;
  canMutate: boolean;
  selected: boolean;
  onSelect: () => void;
}) {
  const { notices } = useServices();
  const transition = useAction(endpoints.projects.transitionTask);
  const specChain = [
    ...item.frCodes,
    ...item.adrCodes,
    ...item.mockupCodes,
  ].join(" · ");

  const classes = [
    "kanban-card",
    selected ? "kanban-card-selected" : "",
    item.status === "BLOCKED" ? "kanban-card-blocked" : "",
    item.taskType === "REFACTOR" ? "kanban-card-refactor" : "",
  ]
    .filter((name) => name.length > 0)
    .join(" ");

  function moveTo(next: TaskStatus): void {
    transition.mutate(
      {
        params: { id: projectId, taskId: item.code },
        body: {
          status: next,
          expectedVersion: item.version,
          touchedFiles:
            item.touchedFiles.length > 0
              ? item.touchedFiles
              : ["docs/verified-by-owner.md"],
          verificationSummary:
            item.verificationSummary.length > 0
              ? item.verificationSummary
              : "Verified in Mini Kanban UI",
        },
      },
      {
        onSuccess: () => {
          notices.success(`${item.code} -> ${next}`);
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  }

  return (
    <article className={classes}>
      <div className="kanban-col-header">
        <span className="mono">{`${item.code} · ${item.taskType}`}</span>
        <span className="mono">{item.priority}</span>
      </div>
      <h2>{item.title}</h2>
      {item.assigneeLabel.length > 0 && (
        <span className="assignee-chip">{`PIC: ${item.assigneeLabel}`}</span>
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
        onMove={moveTo}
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

export function KanbanBoardPanel({
  workbench,
}: {
  workbench: ProjectWorkbench;
}) {
  const { api } = useServices();
  const meQuery = useQuery(queryFor(api, endpoints.session.me, {}));
  const myUserId = meQuery.data?.data.id ?? "";
  const canMutate = workbench.viewerRole !== "VIEWER";

  const [creating, setCreating] = useState(false);
  const [assigneeFilter, setAssigneeFilter] = useState<string>("ALL");
  const firstCode = workbench.tasks[0]?.code ?? null;
  const [selectedTask, setSelectedTask] = useState<string | null>(firstCode);
  const activeTaskCode = selectedTask ?? firstCode;

  const filteredTasks = filterTasksByAssignee(
    workbench.tasks,
    assigneeFilter,
    myUserId,
  );
  const cancelledTasks = filteredTasks.filter(
    (item) => item.status === "CANCELLED",
  );
  const wipCount = workbench.tasks.filter(
    (item) => item.status === "IN_PROGRESS",
  ).length;

  return (
    <section className="stack" aria-label="Papan Kanban">
      <div className="page-header">
        <p className="quiet">
          {`Peran Anda: ${workbench.viewerRole} · WIP: ${wipCount} / ${workbench.project.wipLimit} · ${workbench.project.activeAdrs} ADR Aktif`}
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
      ) : (
        <div className="workbench-split">
          <div className="stack">
            <div className="kanban-board-scroll" aria-label="6 Kolom Kanban">
              <div className="kanban-grid-6">
                {BOARD_COLUMNS.map((col) => {
                  const colTasks = filteredTasks.filter(
                    (item) => item.status === col.id,
                  );
                  return (
                    <div key={col.id} className="kanban-column">
                      <div className="kanban-col-header">
                        <h2>{col.label}</h2>
                        <span className="mono">
                          {col.id === "IN_PROGRESS"
                            ? `${colTasks.length} / ${workbench.project.wipLimit}`
                            : `${colTasks.length} tiket`}
                        </span>
                      </div>
                      {colTasks.map((item) => (
                        <TaskCard
                          key={item.id}
                          projectId={workbench.project.id}
                          item={item}
                          canMutate={canMutate}
                          selected={activeTaskCode === item.code}
                          onSelect={() => {
                            setSelectedTask(item.code);
                          }}
                        />
                      ))}
                    </div>
                  );
                })}
              </div>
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
                      selected={activeTaskCode === item.code}
                      onSelect={() => {
                        setSelectedTask(item.code);
                      }}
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

      {creating && (
        <CreateTaskDialog
          projectId={workbench.project.id}
          members={workbench.members}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}
    </section>
  );
}
