import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import * as schema from "@/core/api/schemas";
import type {
  ProjectWorkbench,
  Sprint,
  SprintMetrics,
} from "@/core/api/schemas";
import { BatchValidatorPanel, DependencyDagPanel } from "./governance-panels";

const priorityOptions = [
  { id: "P0", name: "P0 (Must-Have)" },
  { id: "P1", name: "P1 (Should-Have)" },
  { id: "P2", name: "P2 (Nice-to-Have)" },
] as const;

const sprintStatusOptions = [
  { id: "PLANNING", name: "PLANNING" },
  { id: "ACTIVE", name: "ACTIVE" },
  { id: "CLOSED", name: "CLOSED" },
] as const;

function parsePriority(raw: string): "P0" | "P1" | "P2" {
  const parsed = schema.upsertEpic.shape.priority.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "P1";
}

function parseSprintStatus(raw: string): "PLANNING" | "ACTIVE" | "CLOSED" {
  const parsed = schema.upsertSprint.shape.status.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "PLANNING";
}

function CreateEpicDialog({
  projectId,
  onClose,
}: {
  projectId: string;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const save = useAction(endpoints.projects.upsertEpic);
  const form = useAppForm({
    defaultValues: {
      title: "",
      priority: "P1",
      descriptionMd: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        save.mutateAsync(
          {
            params: { id: projectId },
            body: {
              title: value.title.trim(),
              priority: parsePriority(value.priority),
              descriptionMd: value.descriptionMd.trim(),
              status: "OPEN",
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Epic ${reply.data.code} tersimpan.`);
              onClose();
            },
          },
        ),
      ),
  });

  return (
    <Dialog title="Buat Epic Baru" onClose={onClose}>
      <form.AppForm>
        <form.Frame
          submit="Simpan Epic"
          failure={save.error}
          onCancel={onClose}
        >
          <form.AppField
            name="title"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan judul epic" }
                  : undefined,
            }}
          >
            {(field) => <field.Text label="Judul Epic" />}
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
          <form.AppField name="descriptionMd">
            {(field) => <field.LongText label="Ruang Lingkup Epic" />}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function UpsertSprintDialog({
  projectId,
  initial,
  onClose,
}: {
  projectId: string;
  initial: Sprint | null;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const save = useAction(endpoints.projects.upsertSprint);
  const form = useAppForm({
    defaultValues: {
      name: initial?.name ?? "",
      goalMd: initial?.goalMd ?? "",
      status: initial?.status ?? "PLANNING",
      capacityPoints: String(initial?.capacityPoints ?? 20),
      startDate: initial?.startDate ?? "",
      endDate: initial?.endDate ?? "",
      retroSummaryMd: initial?.retroSummaryMd ?? "",
      retroActionsText: (initial?.retroActions ?? []).join("\n"),
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const cap = Number.parseInt(value.capacityPoints, 10);
      const actions = value.retroActionsText
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter((line) => line.length > 0);
      return settled(
        save.mutateAsync(
          {
            params: { id: projectId },
            body: {
              ...(initial !== null ? { code: initial.code } : {}),
              name: value.name.trim(),
              goalMd: value.goalMd.trim(),
              status: parseSprintStatus(value.status),
              capacityPoints: Number.isFinite(cap) && cap >= 0 ? cap : 0,
              startDate: value.startDate.trim(),
              endDate: value.endDate.trim(),
              retroSummaryMd: value.retroSummaryMd.trim(),
              retroActions: actions,
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Sprint ${reply.data.code} tersimpan.`);
              onClose();
            },
          },
        ),
      );
    },
  });

  return (
    <Dialog
      title={initial === null ? "Buat Sprint Baru" : `Kelola ${initial.code}`}
      onClose={onClose}
    >
      <form.AppForm>
        <form.Frame
          submit="Simpan Sprint"
          failure={save.error}
          onCancel={onClose}
        >
          <form.AppField
            name="name"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan nama sprint" }
                  : undefined,
            }}
          >
            {(field) => <field.Text label="Nama Sprint" />}
          </form.AppField>
          <form.AppField name="status">
            {(field) => (
              <field.Select
                label="Status Sprint (maks 1 ACTIVE)"
                placeholder="Pilih status"
                options={sprintStatusOptions}
              />
            )}
          </form.AppField>
          <form.AppField name="capacityPoints">
            {(field) => <field.Text label="Kapasitas Story Points" />}
          </form.AppField>
          <form.AppField name="startDate">
            {(field) => (
              <field.Text label="Tanggal Mulai" hint="Format YYYY-MM-DD" />
            )}
          </form.AppField>
          <form.AppField name="endDate">
            {(field) => (
              <field.Text label="Tanggal Selesai" hint="Format YYYY-MM-DD" />
            )}
          </form.AppField>
          <form.AppField name="goalMd">
            {(field) => <field.LongText label="Sprint Goal" />}
          </form.AppField>
          <form.AppField name="retroSummaryMd">
            {(field) => (
              <field.LongText label="Ringkasan Retrospektif (opsional)" />
            )}
          </form.AppField>
          <form.AppField name="retroActionsText">
            {(field) => (
              <field.LongText label="Action Items Retrospektif (1 per baris)" />
            )}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function BurndownChart({ metrics }: { metrics: SprintMetrics }) {
  const w = 420;
  const h = 180;
  const pad = 28;
  const points = metrics.burndown;
  if (points.length === 0) {
    return (
      <p className="quiet">
        Aktifkan satu sprint dengan story points untuk melihat grafik burndown.
      </p>
    );
  }
  const maxVal = Math.max(
    1,
    ...points.map((p) => Math.max(p.ideal, p.remaining)),
  );
  const maxDay = Math.max(1, points.length - 1);
  const sx = (idx: number) => pad + (idx / maxDay) * (w - pad * 2);
  const sy = (val: number) => h - pad - (val / maxVal) * (h - pad * 2);

  const idealLine = points
    .map((p, idx) => `${sx(idx)},${sy(p.ideal)}`)
    .join(" ");
  const actualLine = points
    .map((p, idx) => `${sx(idx)},${sy(p.remaining)}`)
    .join(" ");

  return (
    <svg
      className="chart-svg"
      viewBox={`0 0 ${w} ${h}`}
      role="img"
      aria-label="Grafik Burndown Sprint"
    >
      <line
        x1={pad}
        y1={h - pad}
        x2={w - pad}
        y2={h - pad}
        stroke="var(--color-line)"
      />
      <line
        x1={pad}
        y1={pad}
        x2={pad}
        y2={h - pad}
        stroke="var(--color-line)"
      />
      <polyline
        fill="none"
        stroke="var(--color-control)"
        strokeWidth={2}
        strokeDasharray="5 4"
        points={idealLine}
      />
      <polyline
        fill="none"
        stroke="var(--color-accent)"
        strokeWidth={2.5}
        points={actualLine}
      />
      <text
        x={pad}
        y={16}
        fontSize="11"
        fill="var(--color-text-quiet)"
        fontFamily="var(--font-mono)"
      >
        {`Burndown ${metrics.activeSprintCode} (${metrics.remainingPoints} / ${metrics.totalPoints} pts tersisa)`}
      </text>
    </svg>
  );
}

function VelocityChart({ metrics }: { metrics: SprintMetrics }) {
  const w = 420;
  const h = 180;
  const pad = 28;
  const items = metrics.velocity;
  if (items.length === 0) {
    return (
      <p className="quiet">Belum ada sprint untuk perhitungan velocity.</p>
    );
  }
  const maxVal = Math.max(
    1,
    ...items.map((v) => Math.max(v.committed, v.completed)),
  );
  const slot = (w - pad * 2) / items.length;
  const barW = Math.min(24, Math.max(10, slot * 0.3));

  return (
    <svg
      className="chart-svg"
      viewBox={`0 0 ${w} ${h}`}
      role="img"
      aria-label="Grafik Velocity per Sprint"
    >
      <line
        x1={pad}
        y1={h - pad}
        x2={w - pad}
        y2={h - pad}
        stroke="var(--color-line)"
      />
      {items.map((item, idx) => {
        const cx = pad + idx * slot + slot / 2;
        const ch = (item.committed / maxVal) * (h - pad * 2);
        const dh = (item.completed / maxVal) * (h - pad * 2);
        return (
          <g key={item.sprintCode}>
            <rect
              x={cx - barW - 2}
              y={h - pad - ch}
              width={barW}
              height={ch}
              rx={2}
              fill="var(--color-control)"
            />
            <rect
              x={cx + 2}
              y={h - pad - dh}
              width={barW}
              height={dh}
              rx={2}
              fill="var(--color-accent)"
            />
            <text
              x={cx}
              y={h - 10}
              textAnchor="middle"
              fontSize="10"
              fill="var(--color-text-quiet)"
              fontFamily="var(--font-mono)"
            >
              {item.sprintCode}
            </text>
          </g>
        );
      })}
      <text
        x={pad}
        y={16}
        fontSize="11"
        fill="var(--color-text-quiet)"
        fontFamily="var(--font-mono)"
      >
        Velocity (Committed vs Completed)
      </text>
    </svg>
  );
}

export function ScrumMetricsPanel({
  workbench,
}: {
  workbench: ProjectWorkbench;
}) {
  const { notices } = useServices();
  const canMutate = workbench.viewerRole !== "VIEWER";
  const saveSprint = useAction(endpoints.projects.upsertSprint);
  const [epicOpen, setEpicOpen] = useState(false);
  const [sprintDialog, setSprintDialog] = useState<Sprint | "new" | null>(null);

  const metrics = workbench.metrics;

  function setSprintStatus(
    sp: Sprint,
    status: "PLANNING" | "ACTIVE" | "CLOSED",
  ): void {
    saveSprint.mutate(
      {
        params: { id: workbench.project.id },
        body: {
          code: sp.code,
          name: sp.name,
          goalMd: sp.goalMd,
          status,
          startDate: sp.startDate,
          endDate: sp.endDate,
          capacityPoints: sp.capacityPoints,
          retroSummaryMd: sp.retroSummaryMd,
          retroActions: sp.retroActions,
        },
      },
      {
        onSuccess: () => {
          notices.success(`${sp.code} -> ${status}`);
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  }

  return (
    <section className="stack" aria-label="Agile Scrum, RTM & Metrics">
      <div className="metrics-grid" aria-label="Metrik Sprint">
        <div className="metric-card">
          <span className="quiet">Sprint Aktif</span>
          <span className="metric-value">
            {metrics.activeSprintCode.length > 0
              ? metrics.activeSprintCode
              : "-"}
          </span>
          <span className="mono">{`${metrics.completedPoints} / ${metrics.totalPoints} pts selesai`}</span>
        </div>
        <div className="metric-card">
          <span className="quiet">Cycle Time (Rata-rata · P50 · P85)</span>
          <span className="metric-value">
            {metrics.cycleTimeSampleSize > 0
              ? `${metrics.avgCycleTimeHrs.toFixed(1)} j`
              : "Belum cukup sampel"}
          </span>
          <span className="mono">
            {metrics.cycleTimeSampleSize > 0
              ? `P50 ${metrics.cycleTimeP50Hrs.toFixed(1)}j · P85 ${metrics.cycleTimeP85Hrs.toFixed(1)}j (n=${metrics.cycleTimeSampleSize})`
              : "IN_PROGRESS -> DONE (n=0)"}
          </span>
        </div>
        <div className="metric-card">
          <span className="quiet">WIP Aktif vs Dalam Alur</span>
          <span className="metric-value">
            {`${metrics.activeWipCount} / ${workbench.project.wipLimit}`}
          </span>
          <span className="mono">
            {`Alur: ${metrics.inFlowWipCount} (Blokir ${metrics.blockedCount} · Review ${metrics.reviewCount})`}
          </span>
        </div>
        <div className="metric-card">
          <span className="quiet">Throughput &amp; Buka Ulang</span>
          <span className="metric-value">{`${metrics.completedUniqueCount} unik`}</span>
          <span className="mono">
            {`Selesai ${metrics.completedEventsCount}x · Reopen ${metrics.reopenEventsCount}x · Batal ${metrics.cancelledCount}`}
          </span>
        </div>
        <div className="metric-card">
          <span className="quiet">Rasio REFACTOR</span>
          <span className="metric-value">{`${metrics.refactorRatioPct.toFixed(1)}%`}</span>
          <span className="mono">Dampak perubahan ADR/ERD</span>
        </div>
        <div className="metric-card">
          <span className="quiet">Cakupan RTM</span>
          <span className="metric-value">{`${metrics.rtmCoveragePct.toFixed(0)}%`}</span>
          <span className="mono">{`${workbench.requirements.length} requirement FR-*`}</span>
        </div>
      </div>

      <div className="two-col">
        <div className="panel stack">
          <h2>Sprint Burndown</h2>
          <BurndownChart metrics={metrics} />
        </div>
        <div className="panel stack">
          <h2>Sprint Velocity</h2>
          <VelocityChart metrics={metrics} />
        </div>
      </div>

      <div className="two-col">
        <div className="panel stack">
          <div className="page-header">
            <h2>Epics ({workbench.epics.length})</h2>
            {canMutate && (
              <Button
                variant="quiet"
                onClick={() => {
                  setEpicOpen(true);
                }}
              >
                Tambah Epic
              </Button>
            )}
          </div>
          {workbench.epics.length === 0 ? (
            <p className="quiet">Belum ada Epic terdaftar.</p>
          ) : (
            <ul className="dod-list">
              {workbench.epics.map((ep) => (
                <li key={ep.id} className="dod-item">
                  <span>
                    <strong className="mono">{ep.code}</strong> · {ep.title}
                  </span>
                  <span className="mono">{`${ep.priority} · ${ep.status}`}</span>
                </li>
              ))}
            </ul>
          )}
        </div>

        <div className="panel stack">
          <div className="page-header">
            <h2>Sprints ({workbench.sprints.length})</h2>
            {canMutate && (
              <Button
                onClick={() => {
                  setSprintDialog("new");
                }}
              >
                Buat Sprint
              </Button>
            )}
          </div>
          {workbench.sprints.length === 0 ? (
            <p className="quiet">Belum ada Sprint terdaftar.</p>
          ) : (
            <div className="stack">
              {workbench.sprints.map((sp) => (
                <article key={sp.id} className="kanban-card">
                  <div className="kanban-col-header">
                    <span className="mono">{`${sp.code} · ${sp.status}`}</span>
                    <span className="mono">{`${sp.capacityPoints} pts`}</span>
                  </div>
                  <h2>{sp.name}</h2>
                  {sp.goalMd.length > 0 && <p className="quiet">{sp.goalMd}</p>}
                  {sp.retroSummaryMd.length > 0 && (
                    <p className="field-hint">{`Retro: ${sp.retroSummaryMd}`}</p>
                  )}
                  {canMutate && (
                    <div className="row">
                      <Button
                        variant="quiet"
                        onClick={() => {
                          setSprintDialog(sp);
                        }}
                      >
                        Kelola / Retro
                      </Button>
                      {sp.status === "PLANNING" && (
                        <Button
                          disabled={saveSprint.isPending}
                          onClick={() => {
                            setSprintStatus(sp, "ACTIVE");
                          }}
                        >
                          Aktifkan
                        </Button>
                      )}
                      {sp.status === "ACTIVE" && (
                        <Button
                          variant="quiet"
                          disabled={saveSprint.isPending}
                          onClick={() => {
                            setSprintStatus(sp, "CLOSED");
                          }}
                        >
                          Tutup Sprint
                        </Button>
                      )}
                    </div>
                  )}
                </article>
              ))}
            </div>
          )}
        </div>
      </div>

      <div className="panel stack">
        <div>
          <h2>Requirement Traceability Matrix (RTM)</h2>
          <p className="quiet">
            Melacak cakupan nyata{" "}
            <span className="mono">
              FR-* -&gt; API-* -&gt; ERD-* -&gt; MOCK-* -&gt; TASK-*
            </span>{" "}
            dari seluruh graf proyek.
          </p>
        </div>
        {workbench.rtm.length === 0 ? (
          <p className="quiet">
            Tambahkan requirement <span className="mono">FR-*</span> di Tab 2
            untuk mulai memantau matriks keterlacakan.
          </p>
        ) : (
          <div className="table-frame">
            <table className="table">
              <thead>
                <tr>
                  <th>FR</th>
                  <th>Judul</th>
                  <th>API</th>
                  <th>ERD</th>
                  <th>Mockup</th>
                  <th>Tasks (Done/Total)</th>
                  <th>Status</th>
                </tr>
              </thead>
              <tbody>
                {workbench.rtm.map((row) => (
                  <tr key={row.frCode}>
                    <td className="mono">{row.frCode}</td>
                    <td>{row.frTitle}</td>
                    <td className="mono">{row.apiCodes.join(", ") || "-"}</td>
                    <td className="mono">{row.erdCodes.join(", ") || "-"}</td>
                    <td className="mono">{row.mockCodes.join(", ") || "-"}</td>
                    <td className="mono">
                      {`${row.doneTasks}/${row.totalTasks} ${row.taskCodes.length > 0 ? `(${row.taskCodes.join(", ")})` : ""}`}
                    </td>
                    <td className="mono">{row.status}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>

      <BatchValidatorPanel workbench={workbench} />

      <DependencyDagPanel workbench={workbench} />

      {epicOpen && (
        <CreateEpicDialog
          projectId={workbench.project.id}
          onClose={() => {
            setEpicOpen(false);
          }}
        />
      )}

      {sprintDialog !== null && (
        <UpsertSprintDialog
          projectId={workbench.project.id}
          initial={sprintDialog === "new" ? null : sprintDialog}
          onClose={() => {
            setSprintDialog(null);
          }}
        />
      )}
    </section>
  );
}
