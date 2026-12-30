import { useQuery } from "@tanstack/react-query";
import { useMemo, useRef, useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { Message } from "@/components/ui/feedback";
import { SelectField, TextArea, TextField } from "@/components/ui/fields";
import { settled, useAppForm, validation } from "@/components/ui/form";
import {
  AlertIcon,
  CheckSquareIcon,
  CpuIcon,
  DocIcon,
  MoveIcon,
  SquareIcon,
} from "@/components/ui/icons";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import * as schema from "@/core/api/schemas";
import type {
  ChecklistItem,
  Epic,
  ProjectMember,
  Sprint,
  Task,
  TaskPlacement,
} from "@/core/api/schemas";

export type BoardColumn =
  "BACKLOG" | "READY" | "IN_PROGRESS" | "BLOCKED" | "IN_REVIEW" | "DONE";

export type TaskStatus = BoardColumn | "CANCELLED";

export const BOARD_COLUMNS: readonly {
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

export const ALL_STATUS_OPTIONS = [
  { id: "BACKLOG", name: "BACKLOG" },
  { id: "READY", name: "READY" },
  { id: "IN_PROGRESS", name: "IN_PROGRESS" },
  { id: "BLOCKED", name: "BLOCKED" },
  { id: "IN_REVIEW", name: "IN_REVIEW" },
  { id: "DONE", name: "DONE" },
  { id: "CANCELLED", name: "CANCELLED (Arsip)" },
] as const;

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

const placementModeOptions = [
  { id: "last", name: "Akhir kolom" },
  { id: "first", name: "Awal kolom" },
  { id: "before", name: "Sebelum kartu tertentu" },
  { id: "after", name: "Sesudah kartu tertentu" },
] as const;

const commentKindOptions = [
  { id: "COMMENT", name: "Komentar umum" },
  { id: "REVISION_REQUEST", name: "Catatan revisi" },
  { id: "BLOCK_NOTE", name: "Catatan hambatan" },
  { id: "APPROVAL_NOTE", name: "Catatan persetujuan" },
] as const;

export function splitCsv(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(/[,\r\n]+/)) {
    const clean = part.trim().toUpperCase();
    if (clean.length === 0 || seen.has(clean)) {
      continue;
    }
    seen.add(clean);
    out.push(clean);
  }
  return out;
}

export function splitFilePaths(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(/[,\r\n]+/)) {
    const clean = part.trim();
    if (clean.length === 0 || seen.has(clean)) {
      continue;
    }
    seen.add(clean);
    out.push(clean);
  }
  return out;
}

export function splitLabels(raw: string): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const part of raw.split(",")) {
    const trimmed = part.trim();
    if (trimmed.length === 0) {
      continue;
    }
    const key = trimmed.toLowerCase();
    if (seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(trimmed);
  }
  return out;
}

export function toggleLabelInCsv(raw: string, target: string): string {
  const current = splitLabels(raw);
  const needle = target.trim().toLowerCase();
  const exists = current.some((item) => item.toLowerCase() === needle);
  const next = exists
    ? current.filter((item) => item.toLowerCase() !== needle)
    : [...current, target.trim()];
  return next.join(", ");
}

export function hasLabel(csv: string, target: string): boolean {
  const needle = target.trim().toLowerCase();
  return splitLabels(csv).some((item) => item.toLowerCase() === needle);
}

export function parseTaskStatus(raw: string): TaskStatus {
  const parsed = schema.transitionTask.shape.status.safeParse(raw);
  return parsed.success ? parsed.data : "BACKLOG";
}

export function parseTaskType(
  raw: string,
): "FEATURE" | "BUG" | "REFACTOR" | "DESIGN" | "CHORE" {
  const parsed = schema.newTask.shape.taskType.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "FEATURE";
}

export function parsePriority(raw: string): "P0" | "P1" | "P2" {
  const parsed = schema.newTask.shape.priority.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "P1";
}

function parsePlacementMode(raw: string): TaskPlacement["mode"] {
  const parsed = schema.taskPlacement.shape.mode.safeParse(raw);
  return parsed.success ? parsed.data : "last";
}

function parseCommentKind(
  raw: string,
):
  | "COMMENT"
  | "REVISION_REQUEST"
  | "BLOCK_NOTE"
  | "REOPEN_NOTE"
  | "APPROVAL_NOTE" {
  const parsed = schema.addTaskComment.shape.kind.safeParse(raw);
  return parsed.success && parsed.data !== undefined ? parsed.data : "COMMENT";
}

export function parseDodLines(raw: string): ChecklistItem[] {
  return raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0)
    .map((label, idx) => ({
      id: `dod-${idx + 1}`,
      label,
      done: false,
    }));
}

export function isFabricatedReceipt(
  files: readonly string[],
  summary: string,
): boolean {
  if (summary.trim().toLowerCase() === "verified in mini kanban ui") {
    return true;
  }
  return files.some(
    (f) =>
      f.trim().replaceAll("\\", "/").toLowerCase() ===
      "docs/verified-by-owner.md",
  );
}

export function hasRealReceipt(item: Task): boolean {
  return (
    item.touchedFiles.length > 0 &&
    item.verificationSummary.trim().length > 0 &&
    !isFabricatedReceipt(item.touchedFiles, item.verificationSummary)
  );
}

export function needsGuardDialogForMove(
  item: Task,
  targetStatus: TaskStatus,
): boolean {
  if (item.status === targetStatus) {
    return false;
  }
  if (targetStatus === "BLOCKED") {
    return true;
  }
  if (item.status === "IN_REVIEW" && targetStatus === "IN_PROGRESS") {
    return true;
  }
  if (
    item.status === "DONE" &&
    targetStatus !== "DONE" &&
    targetStatus !== "CANCELLED"
  ) {
    return true;
  }
  if (
    (targetStatus === "IN_REVIEW" || targetStatus === "DONE") &&
    !hasRealReceipt(item)
  ) {
    return true;
  }
  return false;
}

export function makeIdempotencyKey(prefix: string): string {
  const rand =
    typeof crypto !== "undefined" && typeof crypto.randomUUID === "function"
      ? crypto.randomUUID().slice(0, 12)
      : `${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`;
  return `${prefix}-${rand}`;
}

export function formatAgeHours(hours: number): string {
  if (!Number.isFinite(hours) || hours <= 0) {
    return "-";
  }
  if (hours >= 48) {
    return `${Math.round(hours / 24)} hari`;
  }
  if (hours >= 1) {
    return `${hours.toFixed(1)} jam`;
  }
  return `${Math.max(1, Math.round(hours * 60))} mnt`;
}

export function CreateTaskDialog({
  projectId,
  members,
  epics,
  sprints,
  defaultDodTemplate,
  customLabels,
  onClose,
}: {
  projectId: string;
  members: readonly ProjectMember[];
  epics: readonly Epic[];
  sprints: readonly Sprint[];
  defaultDodTemplate: readonly string[];
  customLabels: readonly string[];
  onClose: () => void;
}) {
  const { notices } = useServices();
  const create = useAction(endpoints.projects.createTask);
  const memberOptions = members.map((member) => ({
    id: member.userId,
    name: `${member.email} (${member.memberRole})`,
  }));
  const epicOptions = epics.map((epic) => ({
    id: epic.code,
    name: `${epic.code} · ${epic.title}`,
  }));
  const sprintOptions = sprints.map((sp) => ({
    id: sp.code,
    name: `${sp.code} · ${sp.name} (${sp.status})`,
  }));

  const form = useAppForm({
    defaultValues: {
      title: "",
      descriptionMd: "",
      taskType: "FEATURE",
      priority: "P1",
      assigneeUserId: "",
      assigneeLabel: "",
      epicCode: "",
      sprintCode: "",
      storyPoints: "0",
      labelsCsv: "",
      dependsCsv: "",
      erdCsv: "",
      apiCsv: "",
      dodText: defaultDodTemplate.join("\n"),
      acceptanceCriteriaMd: "",
      frCsv: "",
      adrCsv: "",
      mockupCsv: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const uid = value.assigneeUserId.trim();
      const label = value.assigneeLabel.trim();
      const pts = Number.parseInt(value.storyPoints, 10);
      const epicCode = value.epicCode.trim().toUpperCase();
      const sprintCode = value.sprintCode.trim().toUpperCase();
      const labels = splitLabels(value.labelsCsv);
      const payload = {
        title: value.title.trim(),
        taskType: parseTaskType(value.taskType),
        priority: parsePriority(value.priority),
        ...(value.descriptionMd.trim().length > 0
          ? { descriptionMd: value.descriptionMd.trim() }
          : {}),
        acceptanceCriteriaMd: value.acceptanceCriteriaMd.trim(),
        status:
          value.acceptanceCriteriaMd.trim().length > 0
            ? ("READY" as const)
            : ("BACKLOG" as const),
        ...(uid.length > 0 ? { assigneeUserId: uid } : {}),
        ...(label.length > 0 ? { assigneeLabel: label } : {}),
        ...(epicCode.length > 0 ? { epicCode } : {}),
        ...(sprintCode.length > 0 ? { sprintCode } : {}),
        storyPoints: Number.isFinite(pts) && pts >= 0 && pts <= 100 ? pts : 0,
        ...(labels.length > 0 ? { labels } : {}),
        dependsOnCodes: splitCsv(value.dependsCsv),
        erdCodes: splitCsv(value.erdCsv),
        apiCodes: splitCsv(value.apiCsv),
        dodChecklist: parseDodLines(value.dodText),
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
    <Dialog title="Buat Tiket Kanban" size="lg" onClose={onClose}>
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

          <div className="two-col">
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
          </div>

          <div className="two-col">
            <form.AppField name="storyPoints">
              {(field) => (
                <field.Text
                  label="Story Points (0-100)"
                  hint="Fibonacci: 1, 2, 3, 5, 8"
                />
              )}
            </form.AppField>
            {memberOptions.length > 0 ? (
              <form.AppField name="assigneeUserId">
                {(field) => (
                  <field.Select
                    label="Assignee (Anggota Proyek)"
                    placeholder="Belum di-assign"
                    options={memberOptions}
                  />
                )}
              </form.AppField>
            ) : (
              <form.AppField name="assigneeLabel">
                {(field) => (
                  <field.Text
                    label="Label Git Teammate (opsional)"
                    hint="Jika anggota belum login ke web ini"
                  />
                )}
              </form.AppField>
            )}
          </div>

          {(epicOptions.length > 0 || sprintOptions.length > 0) && (
            <div className="two-col">
              {epicOptions.length > 0 && (
                <form.AppField name="epicCode">
                  {(field) => (
                    <field.Select
                      label="Epic (opsional)"
                      placeholder="Tanpa Epic"
                      options={epicOptions}
                    />
                  )}
                </form.AppField>
              )}
              {sprintOptions.length > 0 && (
                <form.AppField name="sprintCode">
                  {(field) => (
                    <field.Select
                      label="Sprint (opsional)"
                      placeholder="Product Backlog"
                      options={sprintOptions}
                    />
                  )}
                </form.AppField>
              )}
            </div>
          )}

          <form.AppField name="descriptionMd">
            {(field) => <field.LongText label="Deskripsi Tugas (Markdown)" />}
          </form.AppField>
          <form.AppField name="acceptanceCriteriaMd">
            {(field) => (
              <field.LongText label="Kriteria Penerimaan (Gherkin / DoR)" />
            )}
          </form.AppField>

          <form.AppField name="labelsCsv">
            {(field) => (
              <div className="stack-sm">
                {customLabels.length > 0 && (
                  <div
                    className="row-tight"
                    role="region"
                    aria-label="Pilih label proyek"
                  >
                    {customLabels.map((lbl) => (
                      <Button
                        key={lbl}
                        size="xs"
                        variant={
                          hasLabel(field.state.value, lbl) ? "primary" : "quiet"
                        }
                        onClick={() => {
                          field.handleChange(
                            toggleLabelInCsv(field.state.value, lbl),
                          );
                        }}
                      >
                        {lbl}
                      </Button>
                    ))}
                  </div>
                )}
                <field.Text
                  label="Label Tiket (pisahkan koma)"
                  hint="Opsional; klik chip proyek di atas atau ketik label (maks. 20)"
                />
              </div>
            )}
          </form.AppField>

          <div className="two-col">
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
          </div>

          <div className="two-col">
            <form.AppField name="erdCsv">
              {(field) => (
                <field.Text
                  label="Tautan ERD (pisahkan koma)"
                  hint="Contoh: ERD-USERS"
                />
              )}
            </form.AppField>
            <form.AppField name="apiCsv">
              {(field) => (
                <field.Text
                  label="Tautan Kontrak API (pisahkan koma)"
                  hint="Contoh: API-AUTH-LOGIN"
                />
              )}
            </form.AppField>
          </div>

          <div className="two-col">
            <form.AppField name="mockupCsv">
              {(field) => (
                <field.Text
                  label="Tautan Mockup FigCraft (pisahkan koma)"
                  hint="Contoh: MOCK-001"
                />
              )}
            </form.AppField>
            <form.AppField name="dependsCsv">
              {(field) => (
                <field.Text
                  label="Depends On (pisahkan koma)"
                  hint="Contoh: TASK-1, TASK-2"
                />
              )}
            </form.AppField>
          </div>

          <form.AppField name="dodText">
            {(field) => (
              <div className="stack-sm">
                <field.LongText label="Definition of Done (1 checklist per baris; wajib selesai sebelum DONE)" />
                <p className="quiet">
                  {defaultDodTemplate.length > 0
                    ? "Diisi otomatis dari defaultDodTemplate proyek; dapat diubah sebelum disimpan."
                    : "Tambahkan daftar periksa verifikasi bila diperlukan."}
                </p>
              </div>
            )}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

export function MoveTaskDialog({
  projectId,
  item,
  allTasks,
  orderVersion,
  initialStatus,
  initialPlacement,
  onMoved,
  onClose,
}: {
  projectId: string;
  item: Task;
  allTasks: readonly Task[];
  orderVersion: number;
  initialStatus?: TaskStatus;
  initialPlacement?: TaskPlacement;
  onMoved: (updated: Task, previousStatus: TaskStatus) => void;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const transition = useAction(endpoints.projects.transitionTask);
  const idemKeyRef = useRef<string>(makeIdempotencyKey(`move-${item.code}`));
  const [targetStatus, setTargetStatus] = useState<TaskStatus>(
    initialStatus ?? parseTaskStatus(item.status),
  );
  const [placementMode, setPlacementMode] = useState<TaskPlacement["mode"]>(
    initialPlacement?.mode ?? "last",
  );
  const [anchorCode, setAnchorCode] = useState<string>(
    initialPlacement?.anchorCode ?? "",
  );
  const [blockedReason, setBlockedReason] = useState<string>(
    item.blockedReason,
  );
  const [transitionReason, setTransitionReason] = useState<string>("");
  const [reviewerLabel, setReviewerLabel] = useState<string>(
    item.reviewerLabel,
  );
  const [touchedFilesText, setTouchedFilesText] = useState<string>(
    isFabricatedReceipt(item.touchedFiles, item.verificationSummary)
      ? ""
      : item.touchedFiles.join("\n"),
  );
  const [verificationSummary, setVerificationSummary] = useState<string>(
    isFabricatedReceipt(item.touchedFiles, item.verificationSummary)
      ? ""
      : item.verificationSummary,
  );
  const [gitCommitSha, setGitCommitSha] = useState<string>(item.gitCommitSha);
  const [clientError, setClientError] = useState<string | undefined>(undefined);

  const siblingsInTarget = useMemo(
    () =>
      allTasks.filter(
        (candidate) =>
          candidate.status === targetStatus && candidate.code !== item.code,
      ),
    [allTasks, item.code, targetStatus],
  );

  const anchorOptions = useMemo(
    () =>
      siblingsInTarget.map((sib) => ({
        id: sib.code,
        name: `${sib.code} · ${sib.title}`,
      })),
    [siblingsInTarget],
  );

  const isEnteringReviewOrDone =
    (targetStatus === "IN_REVIEW" || targetStatus === "DONE") &&
    item.status !== targetStatus;
  const isBlocking = targetStatus === "BLOCKED";
  const isRevision =
    item.status === "IN_REVIEW" && targetStatus === "IN_PROGRESS";
  const isReopen =
    item.status === "DONE" &&
    targetStatus !== "DONE" &&
    targetStatus !== "CANCELLED";
  const downstreamDeps = useMemo(
    () =>
      allTasks
        .filter((t) => t.dependsOnCodes.includes(item.code))
        .map((t) => t.code),
    [allTasks, item.code],
  );

  function submitMove(): void {
    setClientError(undefined);
    if (
      (placementMode === "before" || placementMode === "after") &&
      anchorCode.trim().length === 0
    ) {
      setClientError("Pilih kartu acuan untuk posisi Sebelum/Sesudah.");
      return;
    }
    if (isBlocking && blockedReason.trim().length === 0) {
      setClientError(
        "Alasan hambatan wajib diisi saat memindahkan ke BLOCKED.",
      );
      return;
    }
    if (isRevision && transitionReason.trim().length === 0) {
      setClientError(
        "Alasan revisi wajib diisi saat mengembalikan IN_REVIEW ke IN_PROGRESS.",
      );
      return;
    }
    if (isReopen && !isBlocking && transitionReason.trim().length === 0) {
      setClientError(
        "Alasan pembukaan ulang wajib diisi saat membuka ulang kartu DONE.",
      );
      return;
    }
    const parsedFiles = splitFilePaths(touchedFilesText);
    const cleanSummary = verificationSummary.trim();
    if (isEnteringReviewOrDone) {
      if (parsedFiles.length === 0 || cleanSummary.length === 0) {
        setClientError(
          "Isi file kode yang disentuh dan ringkasan verifikasi nyata sebelum IN_REVIEW/DONE.",
        );
        return;
      }
      if (isFabricatedReceipt(parsedFiles, cleanSummary)) {
        setClientError(
          "Bukti fiktif/bawaan ditolak. Masukkan file dan hasil uji sebenarnya.",
        );
        return;
      }
    }

    const placement: TaskPlacement =
      placementMode === "before" || placementMode === "after"
        ? { mode: placementMode, anchorCode: anchorCode.trim().toUpperCase() }
        : { mode: placementMode };

    const previousStatus = parseTaskStatus(item.status);
    transition.mutate(
      {
        params: { id: projectId, taskId: item.code },
        body: {
          status: targetStatus,
          expectedVersion: item.version,
          expectedOrderVersion: orderVersion,
          placement,
          idempotencyKey: idemKeyRef.current,
          ...(isBlocking ? { blockedReason: blockedReason.trim() } : {}),
          ...(transitionReason.trim().length > 0
            ? { transitionReason: transitionReason.trim() }
            : {}),
          ...(reviewerLabel.trim().length > 0
            ? { reviewerLabel: reviewerLabel.trim() }
            : {}),
          ...(parsedFiles.length > 0 ? { touchedFiles: parsedFiles } : {}),
          ...(cleanSummary.length > 0
            ? { verificationSummary: cleanSummary }
            : {}),
          ...(gitCommitSha.trim().length > 0
            ? { gitCommitSha: gitCommitSha.trim() }
            : {}),
        },
      },
      {
        onSuccess: (reply) => {
          notices.success(`${item.code} dipindahkan ke ${targetStatus}.`);
          onMoved(reply.data, previousStatus);
          onClose();
        },
        onError: () => {
          idemKeyRef.current = makeIdempotencyKey(`move-${item.code}`);
        },
      },
    );
  }

  const failureText =
    clientError ??
    (transition.error === null ? undefined : describeError(transition.error));

  return (
    <Dialog
      title={`Pindahkan ${item.code}`}
      subtitle={`${item.title} · ${item.status} · v${item.version}`}
      onClose={onClose}
    >
      <div className="stack">
        {failureText !== undefined && (
          <Message tone="danger">{failureText}</Message>
        )}
        <div className="two-col">
          <SelectField
            label="Status Tujuan (bebas pilih kolom atau arsip)"
            placeholder="Pilih status tujuan"
            value={targetStatus}
            options={ALL_STATUS_OPTIONS}
            onValueChange={(next) => {
              const parsed = parseTaskStatus(next);
              setTargetStatus(parsed);
              setAnchorCode("");
              idemKeyRef.current = makeIdempotencyKey(`move-${item.code}`);
            }}
          />
          <SelectField
            label="Posisi di Kolom Tujuan"
            placeholder="Pilih posisi"
            value={placementMode}
            options={placementModeOptions}
            onValueChange={(next) => {
              setPlacementMode(parsePlacementMode(next));
              idemKeyRef.current = makeIdempotencyKey(`move-${item.code}`);
            }}
          />
        </div>
        {(placementMode === "before" || placementMode === "after") && (
          <SelectField
            label="Kartu Acuan"
            placeholder={
              anchorOptions.length === 0
                ? "Kolom tujuan belum memiliki kartu lain"
                : "Pilih kartu acuan"
            }
            value={anchorCode}
            options={anchorOptions}
            disabled={anchorOptions.length === 0}
            onValueChange={(next) => {
              setAnchorCode(next);
              idemKeyRef.current = makeIdempotencyKey(`move-${item.code}`);
            }}
          />
        )}

        {targetStatus === "CANCELLED" && downstreamDeps.length > 0 && (
          <Message tone="danger">
            {`Perhatian dependensi: ${downstreamDeps.join(", ")} masih bergantung pada ${item.code}.`}
          </Message>
        )}

        {isBlocking && (
          <TextArea
            label="Alasan Terblokir (wajib)"
            value={blockedReason}
            hint="Jelaskan hambatan, pihak terkait (@mention), dan langkah lanjut."
            onValueChange={setBlockedReason}
          />
        )}

        {(isRevision || (isReopen && !isBlocking)) && (
          <TextArea
            label={
              isRevision
                ? "Alasan Permintaan Revisi (wajib)"
                : "Alasan Membuka Ulang Kartu DONE (wajib)"
            }
            value={transitionReason}
            hint="Bukti kerja dan waktu mulai sebelumnya tetap disimpan."
            onValueChange={setTransitionReason}
          />
        )}

        {(targetStatus === "IN_REVIEW" || targetStatus === "DONE") && (
          <div className="stack">
            <div className="two-col">
              <TextField
                label="Reviewer (opsional)"
                value={reviewerLabel}
                hint="Contoh: lead-dev@example.com"
                onValueChange={setReviewerLabel}
              />
              <TextField
                label="Git Commit SHA (opsional)"
                value={gitCommitSha}
                hint="7-40 karakter hex commit"
                onValueChange={setGitCommitSha}
              />
            </div>
            <TextArea
              label="File Kode / Artefak Nyata yang Disentuh (wajib, 1 per baris atau koma)"
              value={touchedFilesText}
              hint="Path relatif repo tanpa '..' (contoh: backend/internal/kanban/service.go)"
              onValueChange={setTouchedFilesText}
            />
            <TextArea
              label="Ringkasan Verifikasi Nyata (wajib)"
              value={verificationSummary}
              hint="Sebutkan perintah uji/cek yang benar-benar dijalankan dan hasilnya."
              onValueChange={setVerificationSummary}
            />
          </div>
        )}

        <div className="actions">
          <Button variant="quiet" size="sm" onClick={onClose}>
            Batal
          </Button>
          <Button
            size="sm"
            disabled={transition.isPending}
            onClick={submitMove}
          >
            {transition.isPending ? "Menyimpan..." : "Simpan Perpindahan"}
          </Button>
        </div>
      </div>
    </Dialog>
  );
}

function TaskCapsuleSection({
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
    <div className="stack" aria-label="Compiled MCP Capsule">
      <QueryView query={query} loading="Mengompilasi kapsul konteks MCP...">
        {({ data }) => (
          <div className="stack">
            <div className="kanban-col-header">
              <span className="mono">{`${data.task.code} · v${data.task.version}`}</span>
              <span className="sp-pill">{`${data.payloadBytes} B / 32768 B`}</span>
            </div>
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
    </div>
  );
}

function TaskCommentsSection({
  projectId,
  taskCode,
  canMutate,
}: {
  projectId: string;
  taskCode: string;
  canMutate: boolean;
}) {
  const { api, notices } = useServices();
  const commentsQuery = useQuery(
    queryFor(api, endpoints.projects.listTaskComments, {
      params: { id: projectId, taskId: taskCode },
    }),
  );
  const addComment = useAction(endpoints.projects.addTaskComment);
  const [bodyMd, setBodyMd] = useState("");
  const [kind, setKind] = useState<
    | "COMMENT"
    | "REVISION_REQUEST"
    | "BLOCK_NOTE"
    | "REOPEN_NOTE"
    | "APPROVAL_NOTE"
  >("COMMENT");

  function handleAdd(): void {
    if (bodyMd.trim().length === 0) {
      return;
    }
    addComment.mutate(
      {
        params: { id: projectId, taskId: taskCode },
        body: { bodyMd: bodyMd.trim(), kind },
      },
      {
        onSuccess: () => {
          setBodyMd("");
          notices.success("Komentar ditambahkan.");
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  }

  return (
    <div className="stack">
      <QueryView query={commentsQuery} loading="Memuat komentar...">
        {({ data: comments }) =>
          comments.length === 0 ? (
            <p className="quiet">
              Belum ada komentar. Gunakan @email atau @handle untuk mention tim.
            </p>
          ) : (
            <ul className="comment-list">
              {comments.map((c) => (
                <li key={c.id} className="comment-item">
                  <div className="kanban-col-header">
                    <span className="mono">{`${c.authorLabel} · ${c.kind}`}</span>
                    <span className="mono">{c.createdAt.slice(0, 16)}</span>
                  </div>
                  <p>{c.bodyMd}</p>
                  {c.mentions.length > 0 && (
                    <span className="quiet mono">{`Mention: ${c.mentions.join(", ")}`}</span>
                  )}
                </li>
              ))}
            </ul>
          )
        }
      </QueryView>
      {canMutate && (
        <div className="stack-sm">
          <SelectField
            label="Jenis Catatan"
            placeholder="Pilih jenis"
            value={kind}
            options={commentKindOptions}
            onValueChange={(next) => {
              setKind(parseCommentKind(next));
            }}
          />
          <TextArea
            label="Tulis Komentar"
            value={bodyMd}
            hint="Gunakan @nama untuk menyebut anggota tim."
            onValueChange={setBodyMd}
          />
          <div className="actions">
            <Button
              variant="quiet"
              size="sm"
              disabled={addComment.isPending || bodyMd.trim().length === 0}
              onClick={handleAdd}
            >
              {addComment.isPending ? "Mengirim..." : "Kirim Komentar"}
            </Button>
          </div>
        </div>
      )}
    </div>
  );
}

function TaskEditForm({
  projectId,
  item,
  members,
  epics,
  sprints,
  customLabels,
  onSaved,
  onCancel,
}: {
  projectId: string;
  item: Task;
  members: readonly ProjectMember[];
  epics: readonly Epic[];
  sprints: readonly Sprint[];
  customLabels: readonly string[];
  onSaved: () => void;
  onCancel: () => void;
}) {
  const { notices } = useServices();
  const transition = useAction(endpoints.projects.transitionTask);
  const memberOptions = members.map((member) => ({
    id: member.userId,
    name: `${member.email} (${member.memberRole})`,
  }));
  const epicOptions = epics.map((epic) => ({
    id: epic.code,
    name: `${epic.code} · ${epic.title}`,
  }));
  const sprintOptions = sprints.map((sp) => ({
    id: sp.code,
    name: `${sp.code} · ${sp.name} (${sp.status})`,
  }));

  const form = useAppForm({
    defaultValues: {
      title: item.title,
      status: item.status,
      taskType: item.taskType,
      priority: item.priority,
      descriptionMd: item.descriptionMd,
      acceptanceCriteriaMd: item.acceptanceCriteriaMd,
      labelsCsv: item.labels.join(", "),
      assigneeUserId: item.assigneeUserId,
      assigneeLabel: item.assigneeLabel,
      reviewerLabel: item.reviewerLabel,
      epicCode: item.epicCode,
      sprintCode: item.sprintCode,
      storyPoints: String(item.storyPoints),
      dependsCsv: item.dependsOnCodes.join(", "),
      frCsv: item.frCodes.join(", "),
      adrCsv: item.adrCodes.join(", "),
      mockupCsv: item.mockupCodes.join(", "),
      erdCsv: item.erdCodes.join(", "),
      apiCsv: item.apiCodes.join(", "),
      blockedReason: item.blockedReason,
      transitionReason: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const targetStatus = parseTaskStatus(value.status);
      const pts = Number.parseInt(value.storyPoints, 10);
      const uid = value.assigneeUserId.trim();
      const lbl = value.assigneeLabel.trim();
      const clearAssignee =
        uid.length === 0 &&
        lbl.length === 0 &&
        (item.assigneeUserId.length > 0 || item.assigneeLabel.length > 0);
      return settled(
        transition.mutateAsync(
          {
            params: { id: projectId, taskId: item.code },
            body: {
              status: targetStatus,
              expectedVersion: item.version,
              taskType: parseTaskType(value.taskType),
              priority: parsePriority(value.priority),
              title: value.title.trim(),
              descriptionMd: value.descriptionMd.trim(),
              acceptanceCriteriaMd: value.acceptanceCriteriaMd.trim(),
              labels: splitLabels(value.labelsCsv),
              ...(clearAssignee
                ? { clearAssignee: true }
                : {
                    ...(uid.length > 0 ? { assigneeUserId: uid } : {}),
                    ...(lbl.length > 0 ? { assigneeLabel: lbl } : {}),
                  }),
              reviewerLabel: value.reviewerLabel.trim(),
              epicCode: value.epicCode.trim().toUpperCase(),
              sprintCode: value.sprintCode.trim().toUpperCase(),
              storyPoints:
                Number.isFinite(pts) && pts >= 0 && pts <= 100 ? pts : 0,
              dependsOnCodes: splitCsv(value.dependsCsv),
              frCodes: splitCsv(value.frCsv),
              adrCodes: splitCsv(value.adrCsv),
              mockupCodes: splitCsv(value.mockupCsv),
              erdCodes: splitCsv(value.erdCsv),
              apiCodes: splitCsv(value.apiCsv),
              ...(targetStatus === "BLOCKED"
                ? { blockedReason: value.blockedReason.trim() }
                : {}),
              ...(value.transitionReason.trim().length > 0
                ? { transitionReason: value.transitionReason.trim() }
                : {}),
            },
          },
          {
            onSuccess: () => {
              notices.success(
                `Detail & relasi ${item.code} berhasil diperbarui.`,
              );
              onSaved();
            },
          },
        ),
      );
    },
  });

  return (
    <form.AppForm>
      <form.Frame
        submit="Simpan Perubahan"
        failure={transition.error}
        onCancel={onCancel}
      >
        <form.AppField
          name="title"
          validators={{
            onDynamic: ({ value }) =>
              value.trim().length === 0
                ? { message: "Judul tiket wajib diisi" }
                : undefined,
          }}
        >
          {(field) => <field.Text label="Judul Tiket" />}
        </form.AppField>

        <div className="two-col">
          <form.AppField name="status">
            {(field) => (
              <field.Select
                label="Status Tiket (dapat diatur ke status mana pun)"
                placeholder="Pilih status"
                options={ALL_STATUS_OPTIONS}
              />
            )}
          </form.AppField>
          <form.AppField name="storyPoints">
            {(field) => <field.Text label="Story Points (0-100)" />}
          </form.AppField>
        </div>

        <div className="two-col">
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
        </div>

        <form.AppField name="descriptionMd">
          {(field) => <field.LongText label="Deskripsi Tugas (Markdown)" />}
        </form.AppField>
        <form.AppField name="acceptanceCriteriaMd">
          {(field) => (
            <field.LongText label="Kriteria Penerimaan (Gherkin / DoR)" />
          )}
        </form.AppField>

        <form.AppField name="labelsCsv">
          {(field) => (
            <div className="stack-sm">
              {customLabels.length > 0 && (
                <div
                  className="row-tight"
                  role="region"
                  aria-label="Pilih label proyek"
                >
                  {customLabels.map((lbl) => (
                    <Button
                      key={lbl}
                      size="xs"
                      variant={
                        hasLabel(field.state.value, lbl) ? "primary" : "quiet"
                      }
                      onClick={() => {
                        field.handleChange(
                          toggleLabelInCsv(field.state.value, lbl),
                        );
                      }}
                    >
                      {lbl}
                    </Button>
                  ))}
                </div>
              )}
              <field.Text
                label="Label Tiket (pisahkan koma)"
                hint="Maks. 20 label, masing-masing maks. 40 karakter"
              />
            </div>
          )}
        </form.AppField>

        <div className="two-col">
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
            {(field) => <field.Text label="Label Assignee / Git Teammate" />}
          </form.AppField>
        </div>

        <div className="two-col">
          <form.AppField name="reviewerLabel">
            {(field) => (
              <field.Text
                label="Reviewer (opsional)"
                hint="Peninjau untuk kolom IN_REVIEW"
              />
            )}
          </form.AppField>
          <form.AppField name="dependsCsv">
            {(field) => (
              <field.Text
                label="Dependensi DAG / Depends On (pisahkan koma)"
                hint="Kosongkan untuk melepas; siklus otomatis ditolak"
              />
            )}
          </form.AppField>
        </div>

        {(epicOptions.length > 0 || sprintOptions.length > 0) && (
          <div className="two-col">
            {epicOptions.length > 0 && (
              <form.AppField name="epicCode">
                {(field) => (
                  <field.Select
                    label="Epic"
                    placeholder="Tanpa Epic"
                    options={epicOptions}
                  />
                )}
              </form.AppField>
            )}
            {sprintOptions.length > 0 && (
              <form.AppField name="sprintCode">
                {(field) => (
                  <field.Select
                    label="Sprint"
                    placeholder="Product Backlog"
                    options={sprintOptions}
                  />
                )}
              </form.AppField>
            )}
          </div>
        )}

        <div className="two-col">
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
        </div>

        <div className="two-col">
          <form.AppField name="erdCsv">
            {(field) => (
              <field.Text
                label="Tautan ERD (pisahkan koma)"
                hint="Contoh: ERD-USERS"
              />
            )}
          </form.AppField>
          <form.AppField name="apiCsv">
            {(field) => (
              <field.Text
                label="Tautan Kontrak API (pisahkan koma)"
                hint="Contoh: API-AUTH-LOGIN"
              />
            )}
          </form.AppField>
        </div>

        <form.AppField name="mockupCsv">
          {(field) => (
            <field.Text
              label="Tautan Mockup FigCraft (pisahkan koma)"
              hint="Contoh: MOCK-001"
            />
          )}
        </form.AppField>
        <form.AppField name="blockedReason">
          {(field) => (
            <field.Text label="Alasan BLOCKED (wajib jika status diubah ke BLOCKED)" />
          )}
        </form.AppField>
        <form.AppField name="transitionReason">
          {(field) => (
            <field.Text label="Alasan Revisi / Buka Ulang (wajib saat IN_REVIEW -> IN_PROGRESS atau buka ulang DONE)" />
          )}
        </form.AppField>
      </form.Frame>
    </form.AppForm>
  );
}

type DetailTab = "overview" | "comments" | "capsule";

export function TaskDetailDialog({
  projectId,
  item,
  canMutate,
  members,
  epics,
  sprints,
  customLabels,
  initialTab = "overview",
  onOpenMove,
  onQuickStatus,
  onClose,
}: {
  projectId: string;
  item: Task;
  canMutate: boolean;
  members: readonly ProjectMember[];
  epics: readonly Epic[];
  sprints: readonly Sprint[];
  customLabels: readonly string[];
  initialTab?: DetailTab;
  onOpenMove: (presetStatus?: TaskStatus) => void;
  onQuickStatus: (next: TaskStatus) => void;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const transition = useAction(endpoints.projects.transitionTask);
  const [editing, setEditing] = useState(false);
  const [activeTab, setActiveTab] = useState<DetailTab>(initialTab);
  const dodDone = item.dodChecklist.filter((c) => c.done).length;
  const dodTotal = item.dodChecklist.length;
  const specChain = [
    ...item.frCodes,
    ...item.adrCodes,
    ...item.erdCodes,
    ...item.apiCodes,
    ...item.mockupCodes,
  ];
  const agileMeta = [
    item.epicCode,
    item.sprintCode,
    item.storyPoints > 0 ? `${item.storyPoints} SP` : "",
  ]
    .filter((v) => v.length > 0)
    .join(" · ");

  function releaseLease(): void {
    transition.mutate(
      {
        params: { id: projectId, taskId: item.code },
        body: {
          status: parseTaskStatus(item.status),
          expectedVersion: item.version,
          releaseLease: true,
          transitionReason:
            "Lease dilepas secara eksplisit oleh anggota proyek",
        },
      },
      {
        onSuccess: () => {
          notices.success(`Lease eksekusi ${item.code} dilepas.`);
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  }

  return (
    <Dialog
      title={`${item.code} · ${item.title}`}
      subtitle={`${item.taskType} · ${item.priority} · ${item.status} · v${item.version}`}
      size="lg"
      onClose={onClose}
    >
      {editing ? (
        <TaskEditForm
          projectId={projectId}
          item={item}
          members={members}
          epics={epics}
          sprints={sprints}
          customLabels={customLabels}
          onSaved={() => {
            setEditing(false);
          }}
          onCancel={() => {
            setEditing(false);
          }}
        />
      ) : (
        <div className="stack">
          <div
            className="workbench-tabs"
            role="region"
            aria-label="Tab Detail Tiket"
          >
            <Button
              variant="tab"
              active={activeTab === "overview"}
              onClick={() => {
                setActiveTab("overview");
              }}
            >
              <DocIcon size={14} />
              <span>Ringkasan &amp; DoD</span>
            </Button>
            <Button
              variant="tab"
              active={activeTab === "comments"}
              onClick={() => {
                setActiveTab("comments");
              }}
            >
              <span>Komentar</span>
            </Button>
            <Button
              variant="tab"
              active={activeTab === "capsule"}
              onClick={() => {
                setActiveTab("capsule");
              }}
            >
              <CpuIcon size={14} />
              <span>Kapsul MCP</span>
            </Button>
          </div>

          {activeTab === "overview" && (
            <div className="stack">
              {canMutate && (
                <div
                  className="row-tight"
                  role="region"
                  aria-label="Aksi alur kartu"
                >
                  <Button
                    variant="quiet"
                    size="sm"
                    onClick={() => {
                      onOpenMove();
                    }}
                  >
                    <MoveIcon size={13} />
                    Pindahkan Status / Urutan
                  </Button>
                  {item.status === "BACKLOG" && (
                    <Button
                      variant="quiet"
                      size="sm"
                      disabled={transition.isPending}
                      onClick={() => {
                        onQuickStatus("READY");
                      }}
                    >
                      Siapkan READY
                    </Button>
                  )}
                  {item.status === "READY" && (
                    <Button
                      variant="quiet"
                      size="sm"
                      disabled={transition.isPending}
                      onClick={() => {
                        onQuickStatus("IN_PROGRESS");
                      }}
                    >
                      Mulai WIP
                    </Button>
                  )}
                  {item.status === "IN_PROGRESS" && (
                    <Button
                      variant="quiet"
                      size="sm"
                      disabled={transition.isPending}
                      onClick={() => {
                        onQuickStatus("IN_REVIEW");
                      }}
                    >
                      Kirim Review
                    </Button>
                  )}
                  {item.status === "IN_REVIEW" && (
                    <Button
                      size="sm"
                      disabled={transition.isPending}
                      onClick={() => {
                        onQuickStatus("DONE");
                      }}
                    >
                      Tandai DONE
                    </Button>
                  )}
                  {item.status !== "BLOCKED" && (
                    <Button
                      variant="quiet"
                      size="sm"
                      onClick={() => {
                        onOpenMove("BLOCKED");
                      }}
                    >
                      <AlertIcon size={13} />
                      Tandai BLOCKED
                    </Button>
                  )}
                  {item.status === "IN_REVIEW" && (
                    <Button
                      variant="quiet"
                      size="sm"
                      onClick={() => {
                        onOpenMove("IN_PROGRESS");
                      }}
                    >
                      Minta Revisi
                    </Button>
                  )}
                  {item.claimedByAgent.length > 0 && (
                    <Button
                      variant="quiet"
                      size="sm"
                      disabled={transition.isPending}
                      onClick={releaseLease}
                    >
                      Lepas Lease
                    </Button>
                  )}
                </div>
              )}

              <dl className="facts facts-two-col">
                <div className="facts-full">
                  <dt>Deskripsi (descriptionMd)</dt>
                  <dd>
                    {item.descriptionMd.trim().length > 0
                      ? item.descriptionMd
                      : "Belum ada deskripsi."}
                  </dd>
                </div>
                <div className="facts-full">
                  <dt>Kriteria Penerimaan / Gherkin (acceptanceCriteriaMd)</dt>
                  <dd className="mono">
                    {item.acceptanceCriteriaMd.trim().length > 0
                      ? item.acceptanceCriteriaMd
                      : "Belum ada kriteria penerimaan."}
                  </dd>
                </div>
                <div>
                  <dt>Meta Agile, Assignee &amp; Reviewer</dt>
                  <dd className="mono">
                    {[
                      agileMeta,
                      item.assigneeLabel.length > 0
                        ? `PIC: ${item.assigneeLabel}`
                        : "Belum di-assign",
                      item.reviewerLabel.length > 0
                        ? `Reviewer: ${item.reviewerLabel}`
                        : "",
                      item.claimedByAgent.length > 0
                        ? `Lease: ${item.claimedByAgent}`
                        : "",
                    ]
                      .filter((v) => v.length > 0)
                      .join(" · ")}
                  </dd>
                </div>
                <div>
                  <dt>Label</dt>
                  <dd className="mono">
                    {item.labels.length > 0
                      ? item.labels.join(", ")
                      : "Belum ada label."}
                  </dd>
                </div>
                <div>
                  <dt>Dependensi DAG (dependsOnCodes)</dt>
                  <dd className="mono">
                    {item.dependsOnCodes.length > 0
                      ? item.dependsOnCodes.join(", ")
                      : "Tidak ada dependensi."}
                  </dd>
                </div>
                <div>
                  <dt>Rantai Spesifikasi</dt>
                  <dd className="mono">
                    {specChain.length === 0
                      ? "Belum ada tautan spec."
                      : specChain.join(" · ")}
                  </dd>
                </div>
                {item.blockedReason.length > 0 && (
                  <div className="facts-full">
                    <dt>Alasan BLOCKED</dt>
                    <dd className="field-error">{item.blockedReason}</dd>
                  </div>
                )}
                {item.driftStatus !== "CLEAN" && (
                  <div className="facts-full">
                    <dt>Status Drift</dt>
                    <dd className="mono">{item.driftStatus}</dd>
                  </div>
                )}
              </dl>

              {dodTotal > 0 && (
                <div className="stack-sm">
                  <span className="mono">{`Definition of Done: ${dodDone}/${dodTotal}`}</span>
                  <ul className="dod-list">
                    {item.dodChecklist.map((entry) => (
                      <li key={entry.id} className="dod-item">
                        <Button
                          size="sm"
                          variant={entry.done ? "primary" : "quiet"}
                          disabled={!canMutate || transition.isPending}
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
                          {entry.done ? (
                            <CheckSquareIcon size={13} />
                          ) : (
                            <SquareIcon size={13} />
                          )}
                          <span>{entry.label}</span>
                        </Button>
                      </li>
                    ))}
                  </ul>
                </div>
              )}

              <dl className="facts facts-two-col">
                <div>
                  <dt>Implementation Receipt · File Disentuh</dt>
                  <dd className="mono">
                    {item.touchedFiles.length === 0
                      ? "Belum ada receipt file."
                      : item.touchedFiles.join(", ")}
                  </dd>
                </div>
                <div>
                  <dt>Commit SHA</dt>
                  <dd className="mono">
                    {item.gitCommitSha.trim().length > 0
                      ? item.gitCommitSha
                      : "-"}
                  </dd>
                </div>
                <div className="facts-full">
                  <dt>Ringkasan Verifikasi</dt>
                  <dd>
                    {item.verificationSummary.trim().length > 0
                      ? item.verificationSummary
                      : "Belum ada ringkasan verifikasi."}
                  </dd>
                </div>
              </dl>
            </div>
          )}

          {activeTab === "comments" && (
            <TaskCommentsSection
              projectId={projectId}
              taskCode={item.code}
              canMutate={canMutate}
            />
          )}

          {activeTab === "capsule" && (
            <TaskCapsuleSection projectId={projectId} taskCode={item.code} />
          )}

          <div className="actions">
            <Button variant="quiet" size="sm" onClick={onClose}>
              Tutup
            </Button>
            {canMutate && (
              <Button
                variant="quiet"
                size="sm"
                onClick={() => {
                  setEditing(true);
                }}
              >
                Ubah Detail
              </Button>
            )}
            {activeTab !== "capsule" && (
              <Button
                size="sm"
                onClick={() => {
                  setActiveTab("capsule");
                }}
              >
                <CpuIcon size={13} />
                Lihat Kapsul MCP
              </Button>
            )}
          </div>
        </div>
      )}
    </Dialog>
  );
}
