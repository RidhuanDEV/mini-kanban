import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { CopyIcon, DatabaseIcon, PlusIcon } from "@/components/ui/icons";
import { Badge, EmptyState, SurfaceCard } from "@/components/ui/primitives";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import * as schema from "@/core/api/schemas";
import type {
  APIContract,
  ERDEntity,
  ProjectWorkbench,
} from "@/core/api/schemas";

const CARD_WIDTH = 240;
const CARD_HEADER = 36;
const COL_HEIGHT = 22;
const CANVAS_PAD = 32;

const methodOptions = [
  { id: "GET", name: "GET" },
  { id: "POST", name: "POST" },
  { id: "PUT", name: "PUT" },
  { id: "PATCH", name: "PATCH" },
  { id: "DELETE", name: "DELETE" },
] as const;

const rlsOptions = [
  { id: "true", name: "RLS Aktif (Wajib Multi-Tenant)" },
  { id: "false", name: "RLS Nonaktif" },
] as const;

function methodTone(
  method: string,
): "accent" | "success" | "warn" | "danger" | "neutral" {
  if (method === "GET") {
    return "accent";
  }
  if (method === "POST") {
    return "success";
  }
  if (method === "PATCH" || method === "PUT") {
    return "warn";
  }
  if (method === "DELETE") {
    return "danger";
  }
  return "neutral";
}

function splitCsv(raw: string): string[] {
  return raw
    .split(",")
    .map((item) => item.trim().toUpperCase())
    .filter((item) => item.length > 0);
}

function parseErrorCodes(raw: string): number[] {
  return raw
    .split(",")
    .map((item) => Number.parseInt(item.trim(), 10))
    .filter((num) => Number.isFinite(num) && num >= 100 && num <= 599);
}

function parseMethod(raw: string): "GET" | "POST" | "PUT" | "PATCH" | "DELETE" {
  const parsed = schema.upsertApiContract.shape.method.safeParse(raw);
  return parsed.success ? parsed.data : "GET";
}

function parseColumnsText(raw: string): {
  name: string;
  dataType: string;
  primaryKey: boolean;
  foreignKey: string;
  nullable: boolean;
  unique: boolean;
  defaultVal: string;
}[] {
  const result: {
    name: string;
    dataType: string;
    primaryKey: boolean;
    foreignKey: string;
    nullable: boolean;
    unique: boolean;
    defaultVal: string;
  }[] = [];

  for (const rawLine of raw.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (line.length === 0) {
      continue;
    }
    const parts = line.split(":").map((part) => part.trim());
    const name = parts[0] ?? "";
    const dataType = parts[1] ?? "text";
    if (name.length === 0) {
      continue;
    }
    const flags = (parts[2] ?? "").toUpperCase();
    const fkMatch = /FK=([A-Za-z0-9_.]+)/i.exec(flags);
    result.push({
      name,
      dataType,
      primaryKey: flags.includes("PK"),
      foreignKey: fkMatch?.[1] ?? "",
      nullable: flags.includes("NULL"),
      unique: flags.includes("UNIQUE"),
      defaultVal: "",
    });
  }
  return result;
}

function parseRelationsText(raw: string): {
  targetEntity: string;
  cardinality: "1:1" | "1:N" | "N:M";
  label: string;
}[] {
  const result: {
    targetEntity: string;
    cardinality: "1:1" | "1:N" | "N:M";
    label: string;
  }[] = [];

  for (const rawLine of raw.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (line.length === 0) {
      continue;
    }
    const parts = line.split(":").map((part) => part.trim());
    const targetEntity = (parts[0] ?? "").toUpperCase();
    const rawCard = parts[1] ?? "1:N";
    const cardinality: "1:1" | "1:N" | "N:M" =
      rawCard === "1:1" || rawCard === "N:M" ? rawCard : "1:N";
    const label = parts.slice(2).join(":").trim();
    if (targetEntity.length === 0) {
      continue;
    }
    result.push({ targetEntity, cardinality, label });
  }
  return result;
}

function formatColumnsForEdit(entity: ERDEntity | null): string {
  if (entity === null) {
    return "id:uuid:PK\ncreated_at:timestamptz:";
  }
  return entity.columns
    .map((col) => {
      const flags = [
        col.primaryKey ? "PK" : "",
        col.foreignKey.length > 0 ? `FK=${col.foreignKey}` : "",
        col.unique ? "UNIQUE" : "",
        col.nullable ? "NULL" : "",
      ]
        .filter((f) => f.length > 0)
        .join(",");
      return `${col.name}:${col.dataType}:${flags}`;
    })
    .join("\n");
}

function formatRelationsForEdit(entity: ERDEntity | null): string {
  if (entity === null) {
    return "";
  }
  return entity.relations
    .map((rel) => `${rel.targetEntity}:${rel.cardinality}:${rel.label}`)
    .join("\n");
}

function buildMermaid(entities: readonly ERDEntity[]): string {
  const lines: string[] = ["erDiagram"];
  for (const ent of entities) {
    const safeName = ent.tableName.toUpperCase().replace(/[^A-Z0-9_]/g, "_");
    lines.push(`  ${safeName} {`);
    for (const col of ent.columns) {
      const safeType = col.dataType.replace(/\s+/g, "_");
      const key = col.primaryKey
        ? " PK"
        : col.foreignKey.length > 0
          ? " FK"
          : "";
      lines.push(`    ${safeType} ${col.name}${key}`);
    }
    lines.push("  }");
  }
  for (const ent of entities) {
    const fromName = ent.tableName.toUpperCase().replace(/[^A-Z0-9_]/g, "_");
    for (const rel of ent.relations) {
      const target = entities.find(
        (candidate) => candidate.code === rel.targetEntity,
      );
      const toName = (target?.tableName ?? rel.targetEntity)
        .toUpperCase()
        .replace(/[^A-Z0-9_]/g, "_");
      const connector =
        rel.cardinality === "1:1"
          ? "||--||"
          : rel.cardinality === "N:M"
            ? "}o--o{"
            : "||--o{";
      const label = rel.label.length > 0 ? rel.label : rel.cardinality;
      lines.push(`  ${fromName} ${connector} ${toName} : "${label}"`);
    }
  }
  return lines.join("\n");
}

interface PositionedNode {
  entity: ERDEntity;
  x: number;
  y: number;
  height: number;
}

function layoutEntities(entities: readonly ERDEntity[]): {
  nodes: PositionedNode[];
  width: number;
  height: number;
} {
  const nodes: PositionedNode[] = entities.map((entity, idx) => {
    const hasPos = entity.posX > 0 || entity.posY > 0;
    const x = hasPos ? entity.posX : CANVAS_PAD + (idx % 3) * (CARD_WIDTH + 84);
    const y = hasPos ? entity.posY : CANVAS_PAD + Math.floor(idx / 3) * 230;
    const visibleCols = Math.max(entity.columns.length, 1);
    const height = CARD_HEADER + visibleCols * COL_HEIGHT + 16;
    return { entity, x, y, height };
  });

  let maxX = 820;
  let maxY = 320;
  for (const node of nodes) {
    maxX = Math.max(maxX, node.x + CARD_WIDTH + CANVAS_PAD);
    maxY = Math.max(maxY, node.y + node.height + CANVAS_PAD);
  }
  return { nodes, width: maxX, height: maxY };
}

function UpsertErdDialog({
  projectId,
  initial,
  onClose,
}: {
  projectId: string;
  initial: ERDEntity | null;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const save = useAction(endpoints.projects.upsertErd);
  const form = useAppForm({
    defaultValues: {
      code: initial?.code ?? "ERD-",
      tableName: initial?.tableName ?? "",
      descriptionMd: initial?.descriptionMd ?? "",
      rlsEnabled: initial === null || initial.rlsEnabled ? "true" : "false",
      columnsText: formatColumnsForEdit(initial),
      relationsText: formatRelationsForEdit(initial),
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const code = value.code.trim().toUpperCase();
      const tableName = value.tableName.trim().toLowerCase();
      return settled(
        save.mutateAsync(
          {
            params: { id: projectId },
            body: {
              code,
              tableName,
              descriptionMd: value.descriptionMd.trim(),
              rlsEnabled: value.rlsEnabled === "true",
              columns: parseColumnsText(value.columnsText),
              relations: parseRelationsText(value.relationsText),
              indexes: initial?.indexes ?? [],
              posX: initial?.posX ?? 0,
              posY: initial?.posY ?? 0,
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Entitas ${reply.data.code} tersimpan.`);
              onClose();
            },
          },
        ),
      );
    },
  });

  return (
    <Dialog
      title={initial === null ? "Tambah Entitas ERD" : `Ubah ${initial.code}`}
      onClose={onClose}
    >
      <form.AppForm>
        <form.Frame
          submit="Simpan Entitas ERD"
          failure={save.error}
          onCancel={onClose}
        >
          <form.AppField
            name="code"
            validators={{
              onDynamic: ({ value }) =>
                /^ERD-[A-Za-z0-9_-]{2,40}$/.test(value.trim())
                  ? undefined
                  : { message: "Gunakan format ERD-USERS" },
            }}
          >
            {(field) => <field.Text label="Kode ERD" />}
          </form.AppField>
          <form.AppField
            name="tableName"
            validators={{
              onDynamic: ({ value }) =>
                /^[a-z][a-z0-9_]{1,62}$/.test(value.trim().toLowerCase())
                  ? undefined
                  : { message: "Gunakan snake_case (mis. app_users)" },
            }}
          >
            {(field) => <field.Text label="Nama Tabel Postgres" />}
          </form.AppField>
          <form.AppField name="rlsEnabled">
            {(field) => (
              <field.Select
                label="Row Level Security (RLS)"
                placeholder="Pilih status RLS"
                options={rlsOptions}
              />
            )}
          </form.AppField>
          <form.AppField name="descriptionMd">
            {(field) => <field.Text label="Deskripsi Entitas" />}
          </form.AppField>
          <form.AppField name="columnsText">
            {(field) => (
              <field.LongText label="Kolom (nama:tipe:PK/FK=tabel.kol/UNIQUE/NULL, mis. user_id:uuid:FK=users.id,NULL)" />
            )}
          </form.AppField>
          <form.AppField name="relationsText">
            {(field) => (
              <field.LongText label="Relasi (ERD-TUJUAN:1:1|1:N|N:M:label, mis. ERD-TASKS:1:N:owns)" />
            )}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function UpsertApiDialog({
  projectId,
  initial,
  onClose,
}: {
  projectId: string;
  initial: APIContract | null;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const save = useAction(endpoints.projects.upsertApiContract);
  const form = useAppForm({
    defaultValues: {
      code: initial?.code ?? "API-",
      method: initial?.method ?? "GET",
      path: initial?.path ?? "/api/",
      summary: initial?.summary ?? "",
      authPolicy: initial?.authPolicy ?? "session",
      errorCodesCsv: (initial?.errorCodes ?? [400, 401, 403, 404]).join(", "),
      frCsv: (initial?.frCodes ?? []).join(", "),
      erdCsv: (initial?.erdCodes ?? []).join(", "),
      requestSchemaMd: initial?.requestSchemaMd ?? "",
      responseSchemaMd: initial?.responseSchemaMd ?? "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        save.mutateAsync(
          {
            params: { id: projectId },
            body: {
              code: value.code.trim().toUpperCase(),
              method: parseMethod(value.method),
              path: value.path.trim(),
              summary: value.summary.trim(),
              authPolicy: value.authPolicy.trim(),
              errorCodes: parseErrorCodes(value.errorCodesCsv),
              frCodes: splitCsv(value.frCsv),
              erdCodes: splitCsv(value.erdCsv),
              requestSchemaMd: value.requestSchemaMd.trim(),
              responseSchemaMd: value.responseSchemaMd.trim(),
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Kontrak ${reply.data.code} tersimpan.`);
              onClose();
            },
          },
        ),
      ),
  });

  return (
    <Dialog
      title={initial === null ? "Tambah Kontrak API" : `Ubah ${initial.code}`}
      onClose={onClose}
    >
      <form.AppForm>
        <form.Frame
          submit="Simpan Kontrak API"
          failure={save.error}
          onCancel={onClose}
        >
          <form.AppField
            name="code"
            validators={{
              onDynamic: ({ value }) =>
                /^API-[A-Za-z0-9-]{2,40}$/.test(value.trim())
                  ? undefined
                  : { message: "Gunakan format API-AUTH-LOGIN" },
            }}
          >
            {(field) => <field.Text label="Kode API" />}
          </form.AppField>
          <form.AppField name="method">
            {(field) => (
              <field.Select
                label="HTTP Method"
                placeholder="Pilih method"
                options={methodOptions}
              />
            )}
          </form.AppField>
          <form.AppField
            name="path"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().startsWith("/")
                  ? undefined
                  : { message: "Path harus diawali /" },
            }}
          >
            {(field) => <field.Text label="Path Endpoint" />}
          </form.AppField>
          <form.AppField
            name="summary"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan ringkasan endpoint" }
                  : undefined,
            }}
          >
            {(field) => <field.Text label="Ringkasan" />}
          </form.AppField>
          <form.AppField name="authPolicy">
            {(field) => <field.Text label="Kebijakan Auth / Scope" />}
          </form.AppField>
          <form.AppField name="errorCodesCsv">
            {(field) => <field.Text label="Status Error (pisahkan koma)" />}
          </form.AppField>
          <form.AppField name="frCsv">
            {(field) => <field.Text label="Tautan FR (pisahkan koma)" />}
          </form.AppField>
          <form.AppField name="erdCsv">
            {(field) => <field.Text label="Tautan ERD (pisahkan koma)" />}
          </form.AppField>
          <form.AppField name="requestSchemaMd">
            {(field) => <field.LongText label="Skema Request (JSON / MD)" />}
          </form.AppField>
          <form.AppField name="responseSchemaMd">
            {(field) => <field.LongText label="Skema Response (JSON / MD)" />}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function ErdCanvas({
  entities,
  zoom,
  selectedCode,
  onSelect,
}: {
  entities: readonly ERDEntity[];
  zoom: number;
  selectedCode: string | null;
  onSelect: (code: string) => void;
}) {
  const layout = layoutEntities(entities);
  const byCode = new Map(layout.nodes.map((node) => [node.entity.code, node]));
  const scaledWidth = Math.round((layout.width * zoom) / 100);
  const scaledHeight = Math.round((layout.height * zoom) / 100);

  return (
    <div className="erd-viewport" aria-label="Kanvas ERD Interaktif">
      <svg
        className="erd-svg"
        width={scaledWidth}
        height={scaledHeight}
        viewBox={`0 0 ${layout.width} ${layout.height}`}
        role="group"
        aria-label="Diagram Relasi Entitas Database"
      >
        {layout.nodes.flatMap((fromNode) =>
          fromNode.entity.relations.map((rel, relIdx) => {
            const toNode = byCode.get(rel.targetEntity);
            if (toNode === undefined) {
              return null;
            }
            const x1 = fromNode.x + CARD_WIDTH;
            const y1 = fromNode.y + 42 + relIdx * 14;
            const x2 = toNode.x;
            const y2 = toNode.y + 42;
            const midX = (x1 + x2) / 2;
            const midY = (y1 + y2) / 2 - 6;
            const d = `M ${x1} ${y1} C ${midX} ${y1}, ${midX} ${y2}, ${x2} ${y2}`;
            return (
              <g key={`${fromNode.entity.code}-${rel.targetEntity}-${relIdx}`}>
                <path
                  d={d}
                  fill="none"
                  stroke="var(--color-control)"
                  strokeWidth={1.75}
                />
                <text
                  x={midX}
                  y={midY}
                  textAnchor="middle"
                  fill="var(--color-text-quiet)"
                  fontSize="11"
                  fontFamily="var(--font-mono)"
                >
                  {rel.cardinality}
                </text>
              </g>
            );
          }),
        )}

        {layout.nodes.map((node) => {
          const isSelected = selectedCode === node.entity.code;
          return (
            <g
              key={node.entity.id}
              transform={`translate(${node.x}, ${node.y})`}
              role="button"
              tabIndex={0}
              aria-label={`Pilih entitas ${node.entity.tableName}`}
              style={{ cursor: "pointer" }}
              onClick={() => {
                onSelect(node.entity.code);
              }}
              onKeyDown={(event) => {
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  onSelect(node.entity.code);
                }
              }}
            >
              <rect
                width={CARD_WIDTH}
                height={node.height}
                rx={6}
                fill="var(--color-surface)"
                stroke={
                  isSelected ? "var(--color-accent)" : "var(--color-control)"
                }
                strokeWidth={isSelected ? 2.5 : 1.25}
              />
              <rect
                width={CARD_WIDTH}
                height={CARD_HEADER}
                rx={6}
                fill={
                  isSelected
                    ? "var(--color-accent-surface)"
                    : "var(--color-track)"
                }
              />
              <text
                x={12}
                y={22}
                fill="var(--color-text)"
                fontSize="12"
                fontWeight="700"
                fontFamily="var(--font-mono)"
              >
                {node.entity.tableName}
              </text>
              {node.entity.rlsEnabled && (
                <text
                  x={CARD_WIDTH - 12}
                  y={22}
                  textAnchor="end"
                  fill="var(--color-accent)"
                  fontSize="10"
                  fontWeight="700"
                  fontFamily="var(--font-mono)"
                >
                  RLS
                </text>
              )}
              {node.entity.columns.map((col, colIdx) => {
                const badge = col.primaryKey
                  ? "PK"
                  : col.foreignKey.length > 0
                    ? "FK"
                    : "";
                const y = CARD_HEADER + 20 + colIdx * COL_HEIGHT;
                return (
                  <g key={`${node.entity.code}-${col.name}`}>
                    <text
                      x={12}
                      y={y}
                      fill="var(--color-text)"
                      fontSize="11"
                      fontFamily="var(--font-mono)"
                    >
                      {`${badge.length > 0 ? `${badge} ` : ""}${col.name}`}
                    </text>
                    <text
                      x={CARD_WIDTH - 12}
                      y={y}
                      textAnchor="end"
                      fill="var(--color-text-quiet)"
                      fontSize="10"
                      fontFamily="var(--font-mono)"
                    >
                      {col.dataType}
                    </text>
                  </g>
                );
              })}
            </g>
          );
        })}
      </svg>
    </div>
  );
}

export function ErdApiPanel({ workbench }: { workbench: ProjectWorkbench }) {
  const { notices } = useServices();
  const canMutate = workbench.viewerRole !== "VIEWER";
  const [zoom, setZoom] = useState<number>(100);
  const firstCode = workbench.erdEntities[0]?.code ?? null;
  const [selectedCode, setSelectedCode] = useState<string | null>(firstCode);
  const [erdDialog, setErdDialog] = useState<ERDEntity | "new" | null>(null);
  const [apiDialog, setApiDialog] = useState<APIContract | "new" | null>(null);

  const activeEntity =
    workbench.erdEntities.find(
      (item) => item.code === (selectedCode ?? firstCode),
    ) ?? null;
  const mermaidText = buildMermaid(workbench.erdEntities);
  const linkedTasks =
    activeEntity === null
      ? []
      : workbench.tasks.filter((task) =>
          task.erdCodes.includes(activeEntity.code),
        );

  async function copyMermaid(): Promise<void> {
    try {
      await navigator.clipboard.writeText(mermaidText);
      notices.success("Mermaid erDiagram disalin ke clipboard.");
    } catch (err) {
      notices.danger(describeError(err));
    }
  }

  return (
    <section className="stack" aria-label="Living ERD & API Contracts">
      <SurfaceCard
        title="Living ERD Visualizer & Kontrak Skema"
        description="Perubahan kolom atau penghapusan field pada entitas tertaut menandai tiket DONE dengan ADR/ERD Drift otomatis."
        actions={
          <>
            <Button
              size="xs"
              variant="quiet"
              active={zoom === 75}
              onClick={() => {
                setZoom(75);
              }}
            >
              75%
            </Button>
            <Button
              size="xs"
              variant="quiet"
              active={zoom === 100}
              onClick={() => {
                setZoom(100);
              }}
            >
              100%
            </Button>
            <Button
              size="xs"
              variant="quiet"
              active={zoom === 125}
              onClick={() => {
                setZoom(125);
              }}
            >
              125%
            </Button>
            {workbench.erdEntities.length > 0 && (
              <Button
                size="sm"
                variant="quiet"
                onClick={() => {
                  void copyMermaid();
                }}
              >
                <CopyIcon size={13} />
                Salin Mermaid
              </Button>
            )}
            {canMutate && (
              <Button
                size="sm"
                onClick={() => {
                  setErdDialog("new");
                }}
              >
                <PlusIcon size={14} />
                Tambah Entitas ERD
              </Button>
            )}
          </>
        }
      >
        {workbench.erdEntities.length === 0 ? (
          <EmptyState
            icon={<DatabaseIcon size={18} />}
            title="Belum ada entitas ERD terdaftar"
            description="Tambahkan tabel database atau minta AI agent memanggil upsert_erd_entity agar relasi dan dampak skema terpantau langsung."
          />
        ) : (
          <div className="workbench-split">
            <div className="stack">
              <ErdCanvas
                entities={workbench.erdEntities}
                zoom={zoom}
                selectedCode={activeEntity?.code ?? null}
                onSelect={setSelectedCode}
              />
              <details className="kanban-archive">
                <summary className="kanban-archive-summary">
                  <span>Sumber Mermaid erDiagram</span>
                  <Badge>{`${workbench.erdEntities.length} entitas`}</Badge>
                </summary>
                <pre className="code-box">{mermaidText}</pre>
              </details>
            </div>

            {activeEntity !== null && (
              <aside
                className="sub-card stack"
                aria-label="Inspektor Entitas ERD"
              >
                <div className="kanban-col-header">
                  <span className="mono quiet">{`${activeEntity.code} · v${activeEntity.version}`}</span>
                  <Badge tone={activeEntity.rlsEnabled ? "success" : "warn"}>
                    {activeEntity.rlsEnabled ? "RLS ON" : "RLS OFF"}
                  </Badge>
                </div>
                <h3>{activeEntity.tableName}</h3>
                {activeEntity.descriptionMd.length > 0 && (
                  <p className="quiet">{activeEntity.descriptionMd}</p>
                )}
                <div className="stack-xs">
                  <span className="mono quiet">{`Kolom (${activeEntity.columns.length})`}</span>
                  <ul className="audit-list">
                    {activeEntity.columns.map((c) => (
                      <li key={c.name} className="audit-row">
                        <span className="mono">{c.name}</span>
                        <div className="row-tight">
                          {c.primaryKey && <Badge tone="accent">PK</Badge>}
                          {c.foreignKey.length > 0 && (
                            <Badge tone="warn">FK</Badge>
                          )}
                          <Badge>{c.dataType}</Badge>
                        </div>
                      </li>
                    ))}
                  </ul>
                </div>
                <dl className="facts">
                  <div>
                    <dt>Index ({activeEntity.indexes.length})</dt>
                    <dd className="mono">
                      {activeEntity.indexes.length === 0
                        ? "Belum ada index tercatat"
                        : activeEntity.indexes.map((i) => i.name).join(", ")}
                    </dd>
                  </div>
                  <div>
                    <dt>Tiket Tertaut ({linkedTasks.length})</dt>
                    <dd className="mono">
                      {linkedTasks.length === 0
                        ? "Belum ada tiket tertaut"
                        : linkedTasks
                            .map((t) => `${t.code} (${t.status})`)
                            .join(", ")}
                    </dd>
                  </div>
                </dl>
                {canMutate && (
                  <Button
                    size="sm"
                    variant="quiet"
                    onClick={() => {
                      setErdDialog(activeEntity);
                    }}
                  >
                    Ubah Skema Entitas
                  </Button>
                )}
              </aside>
            )}
          </div>
        )}
      </SurfaceCard>

      <SurfaceCard
        title={`Living API Contracts (${workbench.apiContracts.length})`}
        description="Tautkan kontrak endpoint ke FR-* dan ERD-* agar kapsul MCP AI agent selalu utuh."
        actions={
          canMutate ? (
            <Button
              size="sm"
              onClick={() => {
                setApiDialog("new");
              }}
            >
              <PlusIcon size={14} />
              Tambah Kontrak API
            </Button>
          ) : undefined
        }
      >
        {workbench.apiContracts.length === 0 ? (
          <p className="quiet">
            Belum ada kontrak API terdaftar. Gunakan tombol di atas atau MCP
            tool <span className="mono">upsert_api_contract</span>.
          </p>
        ) : (
          <div className="table-frame">
            <table className="table">
              <thead>
                <tr>
                  <th>Kode</th>
                  <th>Endpoint</th>
                  <th>Ringkasan</th>
                  <th>Auth</th>
                  <th>Tautan FR / ERD</th>
                  {canMutate && <th>Aksi</th>}
                </tr>
              </thead>
              <tbody>
                {workbench.apiContracts.map((item) => (
                  <tr key={item.id}>
                    <td className="mono">{item.code}</td>
                    <td>
                      <div className="row-tight">
                        <Badge tone={methodTone(item.method)}>
                          {item.method}
                        </Badge>
                        <span className="mono">{item.path}</span>
                      </div>
                    </td>
                    <td>{item.summary}</td>
                    <td>
                      <Badge>{item.authPolicy}</Badge>
                    </td>
                    <td className="mono">
                      {[...item.frCodes, ...item.erdCodes].join(", ") || "-"}
                    </td>
                    {canMutate && (
                      <td>
                        <div className="actions">
                          <Button
                            size="sm"
                            variant="quiet"
                            onClick={() => {
                              setApiDialog(item);
                            }}
                          >
                            Ubah
                          </Button>
                        </div>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </SurfaceCard>

      {erdDialog !== null && (
        <UpsertErdDialog
          projectId={workbench.project.id}
          initial={erdDialog === "new" ? null : erdDialog}
          onClose={() => {
            setErdDialog(null);
          }}
        />
      )}

      {apiDialog !== null && (
        <UpsertApiDialog
          projectId={workbench.project.id}
          initial={apiDialog === "new" ? null : apiDialog}
          onClose={() => {
            setApiDialog(null);
          }}
        />
      )}
    </section>
  );
}
