import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import {
  ChoiceList,
  SelectField,
  TextArea,
  TextField,
} from "@/components/ui/fields";
import { DownloadIcon, PlayIcon } from "@/components/ui/icons";
import { Badge } from "@/components/ui/primitives";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import * as schema from "@/core/api/schemas";
import type {
  AutomationSimulationResult,
  BatchValidationResult,
  BulkEditResult,
  ColumnConfigItem,
  DesignMigrationResult,
  ProjectConfigSnapshot,
  ProjectWorkbench,
  Task,
} from "@/core/api/schemas";
import { BOARD_COLUMNS, splitLabels } from "./task-dialogs";

const bulkModeOptions = [
  {
    id: "ATOMIC",
    name: "ATOMIC (Semua atau batal — 0 perubahan jika konflik)",
  },
  { id: "PARTIAL", name: "PARTIAL (Terapkan kartu valid, laporkan konflik)" },
] as const;

const priorityEditOptions = [
  { id: "P0", name: "P0 (Tinggi)" },
  { id: "P1", name: "P1 (Menengah)" },
  { id: "P2", name: "P2 (Rendah)" },
] as const;

const triggerEventOptions = [
  { id: "TASK_MOVED", name: "TASK_MOVED (Saat status kartu berpindah)" },
  { id: "TASK_CREATED", name: "TASK_CREATED (Saat kartu baru dibuat)" },
  { id: "TASK_BLOCKED", name: "TASK_BLOCKED (Saat kartu masuk BLOCKED)" },
  { id: "LABEL_ADDED", name: "LABEL_ADDED (Saat label ditambahkan)" },
] as const;

const automationActionOptions = [
  { id: "ADD_LABEL", name: "ADD_LABEL (Tambah label otomatis)" },
  { id: "SET_PRIORITY", name: "SET_PRIORITY (Atur prioritas P0/P1/P2)" },
  { id: "POST_COMMENT", name: "POST_COMMENT (Tambah catatan triase)" },
  {
    id: "MOVE_STATUS",
    name: "MOVE_STATUS (Pindah BACKLOG/READY/IN_PROGRESS/BLOCKED)",
  },
] as const;

type TriggerEvent =
  "TASK_MOVED" | "TASK_CREATED" | "TASK_BLOCKED" | "LABEL_ADDED";

function parseTriggerEvent(raw: string): TriggerEvent {
  if (
    raw === "TASK_CREATED" ||
    raw === "TASK_BLOCKED" ||
    raw === "LABEL_ADDED"
  ) {
    return raw;
  }
  return "TASK_MOVED";
}

function parseBoardColumnStatus(
  raw: string,
): "BACKLOG" | "READY" | "IN_PROGRESS" | "BLOCKED" | "IN_REVIEW" | "DONE" {
  if (
    raw === "READY" ||
    raw === "IN_PROGRESS" ||
    raw === "BLOCKED" ||
    raw === "IN_REVIEW" ||
    raw === "DONE"
  ) {
    return raw;
  }
  return "BACKLOG";
}

function parseNodeMappings(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (trimmed.length === 0) {
      continue;
    }
    const idx = trimmed.indexOf("=");
    if (idx <= 0) {
      continue;
    }
    const key = trimmed.slice(0, idx).trim();
    const val = trimmed.slice(idx + 1).trim();
    if (key.length > 0 && val.length > 0) {
      out[key] = val;
    }
  }
  return out;
}

export function BulkEditDialog({
  workbench,
  selectedTasks,
  onClearSelection,
  onClose,
}: {
  workbench: ProjectWorkbench;
  selectedTasks: readonly Task[];
  onClearSelection: () => void;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const bulkEdit = useAction(endpoints.projects.bulkEditTasks);
  const [mode, setMode] = useState<"ATOMIC" | "PARTIAL">("ATOMIC");
  const [priority, setPriority] = useState("");
  const [sprintCode, setSprintCode] = useState("");
  const [epicCode, setEpicCode] = useState("");
  const [assigneeLabel, setAssigneeLabel] = useState("");
  const [addLabelsCsv, setAddLabelsCsv] = useState("");
  const [preview, setPreview] = useState<BulkEditResult | null>(null);

  const sprintOptions = workbench.sprints.map((sp) => ({
    id: sp.code,
    name: `${sp.code} · ${sp.name}`,
  }));
  const epicOptions = workbench.epics.map((ep) => ({
    id: ep.code,
    name: `${ep.code} · ${ep.title}`,
  }));

  const buildItems = () => {
    const addLabels = splitLabels(addLabelsCsv);
    let parsedPriority: "P0" | "P1" | "P2" | undefined;
    if (priority === "P0" || priority === "P1" || priority === "P2") {
      parsedPriority = priority;
    }
    return selectedTasks.map((tk) => ({
      taskCode: tk.code,
      expectedVersion: tk.version,
      ...(parsedPriority !== undefined ? { priority: parsedPriority } : {}),
      ...(sprintCode.length > 0 ? { sprintCode } : {}),
      ...(epicCode.length > 0 ? { epicCode } : {}),
      ...(assigneeLabel.trim().length > 0
        ? { assigneeLabel: assigneeLabel.trim() }
        : {}),
      ...(addLabels.length > 0 ? { addLabels } : {}),
    }));
  };

  const runBulk = (dryRun: boolean) => {
    bulkEdit.mutate(
      {
        params: { id: workbench.project.id },
        body: {
          dryRun,
          mode,
          items: buildItems(),
        },
      },
      {
        onSuccess: (reply) => {
          setPreview(reply.data);
          if (!dryRun && reply.data.appliedCount > 0) {
            notices.success(
              `${reply.data.appliedCount} kartu berhasil diperbarui (${reply.data.mode}).`,
            );
            if (reply.data.conflictCount === 0) {
              onClearSelection();
              onClose();
            }
          } else if (!dryRun && reply.data.rolledBack) {
            notices.danger(
              `Mode ATOMIC membatalkan seluruh perubahan karena ${reply.data.conflictCount} konflik.`,
            );
          }
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  };

  return (
    <Dialog
      title={`Edit Massal (${selectedTasks.length} Kartu Terpilih)`}
      onClose={onClose}
    >
      <div className="stack">
        <p className="quiet">
          Kartu terpilih:{" "}
          <span className="mono">
            {selectedTasks.map((t) => `${t.code}(v${t.version})`).join(", ")}
          </span>
        </p>

        <SelectField
          label="Mode Eksekusi Massal"
          value={mode}
          placeholder="Pilih mode"
          options={bulkModeOptions}
          onValueChange={(val) => {
            setMode(val === "PARTIAL" ? "PARTIAL" : "ATOMIC");
          }}
        />

        <div className="two-col">
          <SelectField
            label="Ubah Prioritas (opsional)"
            value={priority}
            placeholder="Pertahankan prioritas saat ini"
            options={priorityEditOptions}
            onValueChange={setPriority}
          />
          <SelectField
            label="Tetapkan Sprint (opsional)"
            value={sprintCode}
            placeholder="Pertahankan sprint saat ini"
            options={sprintOptions}
            onValueChange={setSprintCode}
          />
        </div>

        <div className="two-col">
          <SelectField
            label="Tetapkan Epic (opsional)"
            value={epicCode}
            placeholder="Pertahankan epic saat ini"
            options={epicOptions}
            onValueChange={setEpicCode}
          />
          <TextField
            label="Assignee Baru (opsional)"
            value={assigneeLabel}
            placeholder="Kosongkan untuk pertahankan"
            onValueChange={setAssigneeLabel}
          />
        </div>

        <TextField
          label="Tambah Label (pisahkan koma, opsional)"
          value={addLabelsCsv}
          placeholder="Contoh: hardening, release-q1"
          onValueChange={setAddLabelsCsv}
        />

        {preview !== null && (
          <div
            className="panel stack"
            role="region"
            aria-label="Pratinjau Edit Massal"
          >
            <div className="kanban-col-header">
              <strong>
                {preview.dryRun
                  ? `Pratinjau (${preview.mode})`
                  : `Hasil Eksekusi (${preview.mode})`}
              </strong>
              <span className="mono">{`Diterapkan: ${preview.appliedCount} · Konflik: ${preview.conflictCount}`}</span>
            </div>
            {preview.rolledBack && (
              <p className="field-error">
                ATOMIC rollback: 0 kartu diubah karena ditemukan konflik.
                Perbaiki item atau beralih ke mode PARTIAL.
              </p>
            )}
            <ul className="audit-list">
              {preview.items.map((it) => (
                <li key={it.taskCode} className="audit-row">
                  <span className="mono">{`${it.taskCode} (v${it.serverVersion})`}</span>
                  <span className={it.ok ? "mono" : "field-error"}>
                    {it.ok
                      ? it.applied
                        ? "TERSIMPAN"
                        : "SIAP TERAPKAN"
                      : `${it.code ?? "ERROR"}: ${it.reason ?? ""}`}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        )}

        <div className="actions">
          <Button
            size="sm"
            variant="quiet"
            disabled={bulkEdit.isPending}
            onClick={() => {
              runBulk(true);
            }}
          >
            Pratinjau (Dry-Run)
          </Button>
          <Button
            size="sm"
            disabled={bulkEdit.isPending}
            onClick={() => {
              runBulk(false);
            }}
          >
            {bulkEdit.isPending ? "Menyimpan..." : `Terapkan (${mode})`}
          </Button>
          <Button size="sm" variant="quiet" onClick={onClose}>
            Tutup
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function DesignMigrationDialog({
  workbench,
  onClose,
}: {
  workbench: ProjectWorkbench;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const migrate = useAction(endpoints.projects.migrateMockups);
  const activeMockups = workbench.mockups.filter(
    (m) => m.lifecycleStatus !== "ARCHIVED",
  );
  const [oldPath, setOldPath] = useState(activeMockups[0]?.figcraftPath ?? "");
  const [newPath, setNewPath] = useState("");
  const [mappingsText, setMappingsText] = useState(
    activeMockups
      .map((m) => `${m.code}=${m.figcraftNodeId || "100"}`)
      .join("\n"),
  );
  const [result, setResult] = useState<DesignMigrationResult | null>(null);

  const runMigration = (dryRun: boolean) => {
    const expectedMockupVersions: Record<string, number> = {};
    for (const mk of activeMockups) {
      expectedMockupVersions[mk.code] = mk.version;
    }
    const expectedTaskVersions: Record<string, number> = {};
    for (const tk of workbench.tasks) {
      if (tk.mockupCodes.length > 0) {
        expectedTaskVersions[tk.code] = tk.version;
      }
    }
    migrate.mutate(
      {
        params: { id: workbench.project.id },
        body: {
          dryRun,
          ...(oldPath.trim().length > 0
            ? { oldFigcraftPath: oldPath.trim() }
            : {}),
          newFigcraftPath: newPath.trim(),
          nodeMappings: parseNodeMappings(mappingsText),
          expectedMockupVersions,
          expectedTaskVersions,
        },
      },
      {
        onSuccess: (reply) => {
          setResult(reply.data);
          if (!dryRun && reply.data.applied) {
            notices.success(
              `${reply.data.updatedMockups.length} mockup berhasil dimigrasikan secara atomik.`,
            );
          } else if (!dryRun && reply.data.conflicts.length > 0) {
            notices.danger(
              `Migrasi dibatalkan atomik: ${reply.data.conflicts.length} konflik terdeteksi.`,
            );
          }
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  };

  return (
    <Dialog title="Migrasi Tautan Desain FigCraft (Atomik)" onClose={onClose}>
      <div className="stack">
        <p className="quiet">
          Pindahkan path <span className="mono">.figcraft</span> dan node ID
          untuk mockup <span className="mono">ACTIVE</span> dengan pratinjau
          konflik. Satu node hilang atau satu kartu berubah versi membatalkan
          seluruh migrasi.
        </p>
        <TextField
          label="Path FigCraft Lama (opsional, filter exact match)"
          value={oldPath}
          onValueChange={setOldPath}
        />
        <TextField
          label="Path FigCraft Baru (wajib)"
          value={newPath}
          placeholder="./designs/03-Wireframes-v2.figcraft"
          onValueChange={setNewPath}
        />
        <TextArea
          label="Pemetaan Node (format MOCK-001=2410 per baris)"
          value={mappingsText}
          rows={5}
          onValueChange={setMappingsText}
        />

        {result !== null && (
          <div
            className="panel stack"
            role="region"
            aria-label="Hasil Migrasi FigCraft"
          >
            <div className="kanban-col-header">
              <strong>
                {result.dryRun ? "Pratinjau Migrasi" : "Hasil Migrasi Atomik"}
              </strong>
              <span className="mono">{`Mockup: ${result.matchedMockups.length} · Tiket: ${result.affectedTasks.length} · Konflik: ${result.conflicts.length}`}</span>
            </div>
            {result.conflicts.length > 0 ? (
              <ul className="audit-list">
                {result.conflicts.map((c, idx) => (
                  <li key={`${c.entityCode}-${idx}`} className="audit-row">
                    <span className="field-error">{`${c.entityType} ${c.entityCode}: ${c.code}`}</span>
                    <span>{c.reason}</span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="quiet">
                {result.applied
                  ? "Seluruh tautan mockup ACTIVE berhasil diperbarui secara atomik."
                  : "0 konflik — siap diterapkan."}
              </p>
            )}
          </div>
        )}

        <div className="actions">
          <Button
            size="sm"
            variant="quiet"
            disabled={migrate.isPending || newPath.trim().length === 0}
            onClick={() => {
              runMigration(true);
            }}
          >
            Pratinjau Konflik (Dry-Run)
          </Button>
          <Button
            size="sm"
            disabled={migrate.isPending || newPath.trim().length === 0}
            onClick={() => {
              runMigration(false);
            }}
          >
            {migrate.isPending ? "Memigrasikan..." : "Terapkan Migrasi Atomik"}
          </Button>
          <Button size="sm" variant="quiet" onClick={onClose}>
            Tutup
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

export function BatchValidatorPanel({
  workbench,
}: {
  workbench: ProjectWorkbench;
}) {
  const { notices } = useServices();
  const validate = useAction(endpoints.projects.validateBatch);
  const eligible = workbench.tasks.filter(
    (t) => t.status !== "DONE" && t.status !== "CANCELLED",
  );
  const [selectedCodes, setSelectedCodes] = useState<string[]>(() =>
    eligible.slice(0, 3).map((t) => t.code),
  );
  const [result, setResult] = useState<BatchValidationResult | null>(null);

  const options = eligible.map((t) => ({
    id: t.code,
    name: `${t.code} · ${t.storyPoints} SP · ${t.title}`,
  }));

  return (
    <section
      className="panel stack"
      aria-label="Validator Perencanaan Batch SP"
    >
      <div className="kanban-col-header">
        <div>
          <h2>Validator Batch &amp; Profil Kebijakan (MK-10)</h2>
          <p className="quiet">
            Profil aktif:{" "}
            <span className="mono">{workbench.project.policyProfile}</span> ·
            Batas{" "}
            <span className="mono">
              {workbench.project.batchPolicy.maxSp} SP
            </span>{" "}
            · Maks{" "}
            <span className="mono">
              {workbench.project.batchPolicy.maxLightTasks}
            </span>{" "}
            ringan /{" "}
            <span className="mono">
              {workbench.project.batchPolicy.maxHeavyTasks}
            </span>{" "}
            berat ({`>= ${workbench.project.batchPolicy.heavySpThreshold} SP`}).
          </p>
        </div>
        <Button
          size="sm"
          disabled={validate.isPending || selectedCodes.length === 0}
          onClick={() => {
            validate.mutate(
              {
                params: { id: workbench.project.id },
                body: { taskCodes: selectedCodes },
              },
              {
                onSuccess: (reply) => {
                  setResult(reply.data);
                },
                onError: (err) => {
                  notices.danger(describeError(err));
                },
              },
            );
          }}
        >
          {validate.isPending ? "Memvalidasi..." : "Validasi Batch Terpilih"}
        </Button>
      </div>

      {options.length === 0 ? (
        <p className="quiet">Tidak ada kartu aktif untuk divalidasi.</p>
      ) : (
        <ChoiceList
          label="Pilih Kartu untuk Batch Berikutnya"
          options={options}
          selected={selectedCodes}
          onSelectedChange={setSelectedCodes}
        />
      )}

      {result !== null && (
        <div
          className={result.allowed ? "banner-info" : "banner-warn"}
          role="status"
        >
          <div className="stack">
            <strong>
              {result.allowed
                ? `LULUS (${result.policyProfile}): ${result.totalSp} / ${result.maxSp} SP · ${result.lightCount} ringan · ${result.heavyCount} berat`
                : `DITOLAK (${result.policyProfile}): ${result.totalSp} / ${result.maxSp} SP · ${result.violations.length} pelanggaran`}
            </strong>
            {result.violations.map((v) => (
              <p key={v.code} className="mono">
                {`${v.code}: ${v.message}`}
              </p>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}

export function DependencyDagPanel({
  workbench,
}: {
  workbench: ProjectWorkbench;
}) {
  const tasks = workbench.tasks.filter((t) => t.status !== "CANCELLED");
  const edges: { from: Task; to: Task; unmet: boolean }[] = [];
  const byCode = new Map(tasks.map((t) => [t.code, t]));

  for (const tk of tasks) {
    for (const depCode of tk.dependsOnCodes) {
      const parent = byCode.get(depCode);
      if (parent !== undefined) {
        edges.push({ from: parent, to: tk, unmet: parent.status !== "DONE" });
      }
    }
  }

  const involvedCodes = new Set<string>();
  for (const e of edges) {
    involvedCodes.add(e.from.code);
    involvedCodes.add(e.to.code);
  }
  const nodes = tasks.filter((t) => involvedCodes.has(t.code));

  const positions = new Map<string, { x: number; y: number }>();
  const colWidth = 220;
  const rowHeight = 96;
  const columns = 3;
  nodes.forEach((node, idx) => {
    const col = idx % columns;
    const row = Math.floor(idx / columns);
    positions.set(node.code, {
      x: 24 + col * colWidth,
      y: 24 + row * rowHeight,
    });
  });
  const svgHeight = Math.max(
    140,
    Math.ceil(nodes.length / columns) * rowHeight + 36,
  );

  return (
    <section className="panel stack" aria-label="Graf Dependensi DAG">
      <div className="kanban-col-header">
        <div>
          <h2>Graf Dependensi Kartu DAG (MK-11)</h2>
          <p className="quiet">
            Panah mengarah dari prasyarat ke kartu turunan. Server menolak
            siklus melingkar (<span className="mono">DAG_CYCLE_DETECTED</span>).
          </p>
        </div>
        <span className="mono">{`${nodes.length} simpul · ${edges.length} relasi`}</span>
      </div>

      {edges.length === 0 ? (
        <p className="quiet">
          Belum ada relasi dependensi antar kartu. Tambahkan{" "}
          <span className="mono">dependsOnCodes</span> lewat Detail Kartu untuk
          menampilkan graf DAG.
        </p>
      ) : (
        <div className="dag-canvas-wrap">
          <svg
            className="dag-svg"
            viewBox={`0 0 700 ${svgHeight}`}
            role="img"
            aria-label="Visualisasi graf dependensi tugas"
          >
            {edges.map((edge) => {
              const fromPos = positions.get(edge.from.code);
              const toPos = positions.get(edge.to.code);
              if (fromPos === undefined || toPos === undefined) {
                return null;
              }
              return (
                <line
                  key={`${edge.from.code}-${edge.to.code}`}
                  x1={fromPos.x + 170}
                  y1={fromPos.y + 30}
                  x2={toPos.x}
                  y2={toPos.y + 30}
                  className={edge.unmet ? "dag-edge-unmet" : "dag-edge-done"}
                />
              );
            })}
            {nodes.map((node) => {
              const pos = positions.get(node.code);
              if (pos === undefined) {
                return null;
              }
              return (
                <g key={node.code} transform={`translate(${pos.x}, ${pos.y})`}>
                  <rect
                    width="172"
                    height="62"
                    rx="6"
                    className={
                      node.status === "DONE"
                        ? "dag-node-done"
                        : node.status === "BLOCKED"
                          ? "dag-node-blocked"
                          : "dag-node-active"
                    }
                  />
                  <text x="10" y="22" className="dag-node-code">
                    {`${node.code} · ${node.status}`}
                  </text>
                  <text x="10" y="44" className="dag-node-title">
                    {node.title.length > 22
                      ? `${node.title.slice(0, 22)}...`
                      : node.title}
                  </text>
                </g>
              );
            })}
          </svg>
        </div>
      )}
    </section>
  );
}

export function ArtifactApprovalsPanel({
  workbench,
  canApprove,
}: {
  workbench: ProjectWorkbench;
  canApprove: boolean;
}) {
  const { notices } = useServices();
  const approve = useAction(endpoints.projects.approveArtifact);

  const approvalByKey = new Map(
    workbench.approvals.map((ap) => [
      `${ap.artifactKind}:${ap.artifactCode.toUpperCase()}`,
      ap,
    ]),
  );

  const rows: {
    kind: "DOCUMENT" | "MOCKUP" | "ERD";
    code: string;
    title: string;
    version: number;
  }[] = [
    ...workbench.documents.map((d) => ({
      kind: "DOCUMENT" as const,
      code: d.slug,
      title: `${d.docType} — ${d.title}`,
      version: d.currentVersion,
    })),
    ...workbench.mockups
      .filter((m) => m.lifecycleStatus !== "ARCHIVED")
      .map((m) => ({
        kind: "MOCKUP" as const,
        code: m.code,
        title: m.title,
        version: m.version,
      })),
    ...workbench.erdEntities.map((e) => ({
      kind: "ERD" as const,
      code: e.code,
      title: e.tableName,
      version: e.version,
    })),
  ];

  return (
    <section
      className="panel stack"
      aria-label="Persetujuan Revisi Artefak Manusia"
    >
      <div>
        <h2>Persetujuan Revisi Artefak — Human Only (MK-11)</h2>
        <p className="quiet">
          Setiap revisi baru pada PRD/SRS, Mockup FigCraft, atau ERD otomatis
          mengubah persetujuan sebelumnya menjadi{" "}
          <span className="mono">STALE</span> (Q21). Agen MCP tidak dapat
          menyetujui atas nama manusia.
        </p>
      </div>
      {rows.length === 0 ? (
        <p className="quiet">Belum ada artefak untuk disetujui.</p>
      ) : (
        <div className="stack">
          {rows.map((item) => {
            const existing = approvalByKey.get(
              `${item.kind}:${item.code.toUpperCase()}`,
            );
            const isApproved =
              existing !== undefined &&
              existing.status === "APPROVED" &&
              existing.approvedVersion === item.version;
            const isStale =
              existing !== undefined && existing.status === "STALE";
            return (
              <div
                key={`${item.kind}-${item.code}`}
                className="item-card kanban-col-header"
              >
                <div>
                  <div className="mono">{`${item.kind} · ${item.code} (v${item.version})`}</div>
                  <div>{item.title}</div>
                  {existing !== undefined && (
                    <span className={isStale ? "field-error" : "quiet"}>
                      {isStale
                        ? `STALE: disetujui v${existing.approvedVersion} oleh ${existing.approverLabel}, revisi kini v${item.version}`
                        : `APPROVED v${existing.approvedVersion} oleh ${existing.approverLabel}`}
                    </span>
                  )}
                </div>
                <div className="row-tight">
                  <Badge
                    tone={
                      isApproved ? "success" : isStale ? "danger" : "neutral"
                    }
                  >
                    {isApproved
                      ? "APPROVED"
                      : isStale
                        ? "STALE"
                        : "BELUM DISETUJUI"}
                  </Badge>
                  {canApprove && !isApproved && (
                    <Button
                      size="sm"
                      variant="primary"
                      disabled={approve.isPending}
                      onClick={() => {
                        approve.mutate(
                          {
                            params: { id: workbench.project.id },
                            body: {
                              artifactKind: item.kind,
                              artifactCode: item.code,
                              expectedVersion: item.version,
                              note: `Disetujui manusia pada v${item.version}`,
                            },
                          },
                          {
                            onSuccess: (reply) => {
                              notices.success(
                                `${reply.data.artifactKind} ${reply.data.artifactCode} v${reply.data.approvedVersion} disetujui.`,
                              );
                            },
                            onError: (err) => {
                              notices.danger(describeError(err));
                            },
                          },
                        );
                      }}
                    >
                      {`Setujui v${item.version}`}
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}

export function SafeConfigExportPanel({
  workbench,
  canManage,
}: {
  workbench: ProjectWorkbench;
  canManage: boolean;
}) {
  const { api, notices } = useServices();
  const importCfg = useAction(endpoints.projects.importConfig);
  const [exported, setExported] = useState<ProjectConfigSnapshot | null>(null);
  const [importJsonText, setImportJsonText] = useState("");
  const [busyExport, setBusyExport] = useState(false);

  const handleExport = () => {
    setBusyExport(true);
    void api
      .call(endpoints.projects.exportConfig, {
        params: { id: workbench.project.id },
      })
      .then((reply) => {
        setExported(reply.data);
        setImportJsonText(JSON.stringify(reply.data, null, 2));
        notices.success(
          "Snapshot konfigurasi JSON aman (bebas rahasia & path lokal) dibuat.",
        );
      })
      .catch((err: unknown) => {
        notices.danger(describeError(err));
      })
      .finally(() => {
        setBusyExport(false);
      });
  };

  const handleImport = () => {
    let raw: unknown;
    try {
      raw = JSON.parse(importJsonText);
    } catch {
      notices.danger("JSON konfigurasi tidak valid.");
      return;
    }
    const parsed = schema.importProjectConfig.safeParse(raw);
    if (!parsed.success) {
      notices.danger("Skema konfigurasi JSON tidak sesuai batas backend.");
      return;
    }
    importCfg.mutate(
      {
        params: { id: workbench.project.id },
        body: parsed.data,
      },
      {
        onSuccess: (reply) => {
          notices.success(
            `Konfigurasi ${reply.data.code} berhasil dipulihkan (${reply.data.policyProfile}).`,
          );
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  };

  return (
    <section
      className="panel stack"
      aria-label="Ekspor dan Pulihkan Konfigurasi Aman"
    >
      <div className="kanban-col-header">
        <div>
          <h2>Ekspor &amp; Pulihkan Konfigurasi Aman (MK-15)</h2>
          <p className="quiet">
            Mengekspor profil kebijakan, batas batch SP, DoD default, label, dan
            kolom tanpa API key, password, email, atau path lokal mesin.
          </p>
        </div>
        <Button
          size="sm"
          variant="quiet"
          disabled={busyExport}
          onClick={handleExport}
        >
          <DownloadIcon size={13} />
          {busyExport ? "Mengekspor..." : "Ekspor JSON Aman"}
        </Button>
      </div>

      {exported !== null && (
        <pre className="code-box">{JSON.stringify(exported, null, 2)}</pre>
      )}

      {canManage && (
        <div className="stack">
          <TextArea
            label="Pulihkan dari JSON Konfigurasi Proyek"
            value={importJsonText}
            rows={5}
            placeholder='{"schemaVersion":"mini-kanban-config/v1","wipLimit":3,...}'
            onValueChange={setImportJsonText}
          />
          <div className="row">
            <Button
              size="sm"
              disabled={
                importCfg.isPending || importJsonText.trim().length === 0
              }
              onClick={handleImport}
            >
              {importCfg.isPending
                ? "Memulihkan..."
                : "Pulihkan Konfigurasi Proyek"}
            </Button>
          </div>
        </div>
      )}
    </section>
  );
}

export function ColumnConfigPanel({
  workbench,
  canManage,
}: {
  workbench: ProjectWorkbench;
  canManage: boolean;
}) {
  const { notices } = useServices();
  const saveCols = useAction(endpoints.projects.updateColumns);

  const initialCols: ColumnConfigItem[] =
    workbench.project.columnConfig.length > 0
      ? workbench.project.columnConfig
      : BOARD_COLUMNS.map((c) => ({
          status: c.id,
          label: c.label,
          enabled: true,
        }));

  const [columns, setColumns] = useState<ColumnConfigItem[]>(initialCols);
  const [mapping, setMapping] = useState<Record<string, string>>({});

  const enabledOptions = columns
    .filter((c) => c.enabled)
    .map((c) => ({ id: c.status, name: `${c.label} (${c.status})` }));

  const handleSave = () => {
    saveCols.mutate(
      {
        params: { id: workbench.project.id },
        body: {
          columns: columns.map((c) => ({
            status: parseBoardColumnStatus(c.status),
            label: c.label.trim() || c.status,
            enabled: c.enabled,
            ...(c.wipLimit !== undefined ? { wipLimit: c.wipLimit } : {}),
          })),
          statusMapping: mapping,
        },
      },
      {
        onSuccess: (reply) => {
          notices.success(
            `Konfigurasi kolom disimpan (${reply.data.migratedTasks} kartu dipetakan).`,
          );
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  };

  return (
    <section
      className="panel stack"
      aria-label="Konfigurasi Kolom Tersuai dan Pemetaan Status"
    >
      <div>
        <h2>Kolom Tersuai &amp; Pemetaan Status (MK-17)</h2>
        <p className="quiet">
          Ubah label atau nonaktifkan kolom opsional (BACKLOG &amp; DONE tetap
          aktif). Menonaktifkan kolom berisi kartu mewajibkan target pemetaan
          dan menjaga riwayat metrik (Q27).
        </p>
      </div>

      <div className="col-config-grid">
        {columns.map((col, idx) => {
          const cardsInCol = workbench.tasks.filter(
            (t) => t.status === col.status,
          ).length;
          const locked = col.status === "BACKLOG" || col.status === "DONE";
          return (
            <div key={col.status} className="item-card stack">
              <div className="kanban-col-header">
                <span className="mono">{`${col.status} (${cardsInCol} kartu)`}</span>
                {canManage && !locked && (
                  <Button
                    size="sm"
                    variant={col.enabled ? "primary" : "quiet"}
                    onClick={() => {
                      setColumns((prev) =>
                        prev.map((item, i) =>
                          i === idx
                            ? { ...item, enabled: !item.enabled }
                            : item,
                        ),
                      );
                    }}
                  >
                    {col.enabled ? "Aktif (Klik Nonaktifkan)" : "Nonaktif"}
                  </Button>
                )}
              </div>
              {canManage && (
                <TextField
                  label={`Label Tampilan ${col.status}`}
                  value={col.label}
                  onValueChange={(val) => {
                    setColumns((prev) =>
                      prev.map((item, i) =>
                        i === idx ? { ...item, label: val } : item,
                      ),
                    );
                  }}
                />
              )}
              {canManage && !col.enabled && cardsInCol > 0 && (
                <SelectField
                  label={`Target Pemetaan Wajib untuk ${cardsInCol} Kartu di ${col.status}`}
                  value={mapping[col.status] ?? ""}
                  placeholder="Pilih kolom aktif tujuan"
                  options={enabledOptions}
                  onValueChange={(val) => {
                    setMapping((prev) => ({ ...prev, [col.status]: val }));
                  }}
                />
              )}
            </div>
          );
        })}
      </div>

      {canManage && (
        <div className="row">
          <Button size="sm" disabled={saveCols.isPending} onClick={handleSave}>
            {saveCols.isPending
              ? "Menyimpan Kolom..."
              : "Simpan Kolom & Pemetaan"}
          </Button>
        </div>
      )}
    </section>
  );
}

export function AutomationEnginePanel({
  workbench,
  canManage,
}: {
  workbench: ProjectWorkbench;
  canManage: boolean;
}) {
  const { api, notices } = useServices();
  const autoQuery = useQuery(
    queryFor(api, endpoints.projects.listAutomations, {
      params: { id: workbench.project.id },
    }),
  );
  const upsertRule = useAction(endpoints.projects.upsertAutomation);
  const deleteRule = useAction(endpoints.projects.deleteAutomation);
  const simulate = useAction(endpoints.projects.simulateAutomation);

  const [ruleName, setRuleName] = useState("");
  const [triggerEvent, setTriggerEvent] =
    useState<TriggerEvent>("TASK_BLOCKED");
  const [condLabel, setCondLabel] = useState("");
  const [actionType, setActionType] = useState("ADD_LABEL");
  const [actionValue, setActionValue] = useState("needs-triage");
  const [simTrigger, setSimTrigger] = useState<TriggerEvent>("TASK_BLOCKED");
  const [simLabel, setSimLabel] = useState("");
  const [simResult, setSimResult] = useState<AutomationSimulationResult | null>(
    null,
  );

  const handleCreateRule = () => {
    upsertRule.mutate(
      {
        params: { id: workbench.project.id },
        body: {
          name: ruleName.trim(),
          enabled: true,
          triggerEvent,
          condition:
            condLabel.trim().length > 0 ? { label: condLabel.trim() } : {},
          action: {
            type: actionType,
            value: actionValue.trim(),
          },
        },
      },
      {
        onSuccess: (reply) => {
          notices.success(`Aturan otomasi "${reply.data.name}" tersimpan.`);
          setRuleName("");
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  };

  const handleSimulate = () => {
    const sampleCode = workbench.tasks[0]?.code;
    simulate.mutate(
      {
        params: { id: workbench.project.id },
        body: {
          triggerEvent: simTrigger,
          ...(sampleCode !== undefined ? { taskCode: sampleCode } : {}),
          ...(simLabel.trim().length > 0
            ? { addedLabel: simLabel.trim() }
            : {}),
          recordLog: true,
        },
      },
      {
        onSuccess: (reply) => {
          setSimResult(reply.data);
          if (reply.data.loopStopped) {
            notices.danger(
              "Pemutus siklus aktif: rantai aturan saling memicu dihentikan aman.",
            );
          }
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  };

  return (
    <section
      className="panel stack"
      aria-label="Mesin Otomasi Aturan dengan Simulasi dan Pemutus Loop"
    >
      <div>
        <h2>Otomasi Aturan, Simulasi &amp; Anti-Loop (MK-18)</h2>
        <p className="quiet">
          Keputusan manusia (terima ADR, persetujuan revisi artefak, pindah ke
          IN_REVIEW/DONE) tidak dapat diotomasi (
          <span className="mono">BLOCKED_HUMAN_GATE</span>). Rantai saling
          memicu dihentikan otomatis (<span className="mono">LOOP_STOPPED</span>
          ).
        </p>
      </div>

      {canManage && (
        <div className="item-card stack">
          <h3>Tambah Aturan Otomasi</h3>
          <div className="two-col">
            <TextField
              label="Nama Aturan"
              value={ruleName}
              placeholder="Contoh: Tandai kartu terblokir"
              onValueChange={setRuleName}
            />
            <SelectField
              label="Event Pemicu"
              value={triggerEvent}
              placeholder="Pilih event"
              options={triggerEventOptions}
              onValueChange={(v) => {
                setTriggerEvent(parseTriggerEvent(v));
              }}
            />
          </div>
          <div className="two-col">
            <SelectField
              label="Aksi Aman"
              value={actionType}
              placeholder="Pilih aksi"
              options={automationActionOptions}
              onValueChange={setActionType}
            />
            <TextField
              label="Nilai Aksi"
              value={actionValue}
              placeholder="Contoh: needs-triage atau P0"
              onValueChange={setActionValue}
            />
          </div>
          <TextField
            label="Syarat Label (opsional)"
            value={condLabel}
            placeholder="Kosongkan agar berlaku untuk semua label"
            onValueChange={setCondLabel}
          />
          <div className="row">
            <Button
              size="sm"
              disabled={
                upsertRule.isPending ||
                ruleName.trim().length === 0 ||
                actionValue.trim().length === 0
              }
              onClick={handleCreateRule}
            >
              {upsertRule.isPending ? "Menyimpan..." : "Simpan Aturan Otomasi"}
            </Button>
          </div>
        </div>
      )}

      <div className="item-card stack">
        <h3>Simulasi Dry-Run &amp; Uji Pemutus Siklus (Q28)</h3>
        <div className="two-col">
          <SelectField
            label="Event Simulasi"
            value={simTrigger}
            placeholder="Pilih event"
            options={triggerEventOptions}
            onValueChange={(v) => {
              setSimTrigger(parseTriggerEvent(v));
            }}
          />
          <TextField
            label="Label Uji (untuk LABEL_ADDED)"
            value={simLabel}
            placeholder="Contoh: pong"
            onValueChange={setSimLabel}
          />
        </div>
        <div className="row">
          <Button
            size="sm"
            variant="quiet"
            disabled={simulate.isPending}
            onClick={handleSimulate}
          >
            <PlayIcon size={13} />
            {simulate.isPending
              ? "Menjalankan Simulasi..."
              : "Jalankan Simulasi"}
          </Button>
        </div>

        {simResult !== null && (
          <div
            className={simResult.loopStopped ? "banner-warn" : "banner-info"}
            role="status"
          >
            <div className="stack">
              <strong>
                {`Simulasi ${simResult.triggerEvent} pada ${simResult.taskCode}: ${simResult.executedActions} aksi · Loop dihentikan: ${simResult.loopStopped ? "YA" : "TIDAK"}`}
              </strong>
              {simResult.steps.map((st, idx) => (
                <p key={`${st.ruleId}-${idx}`} className="mono">
                  {`[d=${st.depth}] ${st.status} · ${st.ruleName} -> ${st.detail}`}
                </p>
              ))}
            </div>
          </div>
        )}
      </div>

      <QueryView query={autoQuery} loading="Memuat aturan otomasi...">
        {({ data }) => (
          <div className="stack">
            <h3>{`Aturan Aktif (${data.rules.length})`}</h3>
            {data.rules.length === 0 ? (
              <p className="quiet">Belum ada aturan otomasi di proyek ini.</p>
            ) : (
              <ul className="audit-list">
                {data.rules.map((r) => (
                  <li key={r.id} className="audit-row">
                    <div>
                      <strong>{r.name}</strong>
                      <div className="mono">{`${r.triggerEvent} -> ${r.action.type}(${r.action.value})`}</div>
                    </div>
                    {canManage && (
                      <Button
                        size="sm"
                        variant="quiet"
                        disabled={deleteRule.isPending}
                        onClick={() => {
                          deleteRule.mutate(
                            {
                              params: {
                                id: workbench.project.id,
                                ruleId: r.id,
                              },
                            },
                            {
                              onSuccess: () => {
                                notices.success(`Aturan "${r.name}" dihapus.`);
                              },
                            },
                          );
                        }}
                      >
                        Hapus
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )}
            {data.runs.length > 0 && (
              <div className="stack">
                <h3>Riwayat Simulasi &amp; Eksekusi</h3>
                <ul className="audit-list">
                  {data.runs.slice(0, 8).map((run) => (
                    <li key={run.id} className="audit-row">
                      <span className="mono">{`${run.status} · ${run.ruleName} (${run.entityCode})`}</span>
                      <span>{run.detail}</span>
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </div>
        )}
      </QueryView>
    </section>
  );
}
