import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { Button } from "@/components/ui/button";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { Badge, SurfaceCard } from "@/components/ui/primitives";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import * as schema from "@/core/api/schemas";
import type { ProjectWorkbench } from "@/core/api/schemas";
import { DesignMigrationDialog } from "./governance-panels";

const scopeOptions = [
  { id: "read:specs", name: "read:specs (Baca PRD, SRS, ADR aktif & Mockup)" },
  { id: "read:tasks", name: "read:tasks (Baca papan Kanban)" },
  {
    id: "agent:implement",
    name: "agent:implement (Buat task, klaim lease 30m & kirim Implementation Receipt)",
  },
  {
    id: "agent:architect",
    name: "agent:architect (Ajukan revisi PRD/SRS, kontrak mockup FigCraft & draf ADR)",
  },
  {
    id: "approve:adr",
    name: "approve:adr (Otorisasi auto-supersede ADR tanpa antrean HITL)",
  },
] as const;

type ValidScope = (typeof schema.mcpScopes)[number];

function filterScopes(values: readonly string[]): ValidScope[] {
  const out: ValidScope[] = [];
  for (const item of values) {
    const parsed = schema.newApiKey.shape.scopes.element.safeParse(item);
    if (parsed.success) {
      out.push(parsed.data);
    }
  }
  return out;
}

function resolveMcpEndpointUrl(): string {
  const configured: unknown = import.meta.env.VITE_MCP_BASE_URL;
  if (typeof configured === "string" && configured.trim().length > 0) {
    return `${configured.trim().replace(/\/+$/, "")}/api/mcp`;
  }
  if (
    window.location.port === "5173" &&
    (window.location.hostname === "localhost" ||
      window.location.hostname === "127.0.0.1")
  ) {
    return "http://127.0.0.1:8080/api/mcp";
  }
  return `${window.location.origin}/api/mcp`;
}

export function McpMockupPanel({ workbench }: { workbench: ProjectWorkbench }) {
  const { notices } = useServices();
  const [revealedKey, setRevealedKey] = useState<string | null>(null);
  const [migrationOpen, setMigrationOpen] = useState(false);
  const createKey = useAction(endpoints.projects.createApiKey);
  const revokeKey = useAction(endpoints.projects.revokeApiKey);
  const saveMockup = useAction(endpoints.projects.upsertMockup);
  const setLifecycle = useAction(endpoints.projects.setMockupLifecycle);
  const canEdit = workbench.viewerRole !== "VIEWER";

  const keyForm = useAppForm({
    defaultValues: {
      name: "",
      scopes: ["read:specs", "read:tasks", "agent:implement"],
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        createKey.mutateAsync(
          {
            params: { id: workbench.project.id },
            body: {
              name: value.name.trim(),
              scopes: filterScopes(value.scopes),
              expiresInDays: 90,
            },
          },
          {
            onSuccess: (reply) => {
              setRevealedKey(reply.data.plaintextKey);
              notices.success(
                `API Key ${reply.data.key.keyPrefix} berhasil dibuat.`,
              );
            },
          },
        ),
      ),
  });

  const mockupForm = useAppForm({
    defaultValues: {
      code: "MOCK-001",
      title: "",
      figcraftPath: "./designs/02-Wireframes-Mini-Kanban.figcraft",
      figcraftPage: "01 Papan Kanban & Kapsul MCP",
      figcraftNodeId: "19",
      defaultState: "Tampilan 6 kolom Kanban + panel kapsul konteks MCP",
      errorState: "Pesan error inline aria-describedby tanpa menghapus input",
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        saveMockup.mutateAsync(
          {
            params: { id: workbench.project.id },
            body: {
              code: value.code.trim().toUpperCase(),
              title: value.title.trim(),
              assetKind: "FIGCRAFT_LOCAL",
              figcraftPath: value.figcraftPath.trim(),
              figcraftPage: value.figcraftPage.trim(),
              figcraftNodeId: value.figcraftNodeId.trim(),
              uiStateContract: {
                default: value.defaultState.trim(),
                loading: "Skeleton kartu sesuai geometri akhir",
                empty: "Penjelasan kosong + 1 CTA spesifik",
                error: value.errorState.trim(),
                conflict409: "Peringatan ADR berubah dengan muat ulang kapsul",
              },
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(
                `Mockup ${reply.data.code} (${reply.data.figcraftUri}) tersimpan.`,
              );
            },
          },
        ),
      ),
  });

  return (
    <section className="stack" aria-label="Kontrol MCP dan Mockup FigCraft">
      {revealedKey !== null && (
        <div className="banner-secret" role="status">
          <h2>API Key MCP Baru (Salin Sekarang — Hanya Ditampilkan Sekali)</h2>
          <pre className="code-box">{revealedKey}</pre>
          <p className="quiet">
            Mode dev lokal mengarah langsung ke backend Go di port 8080 (atur{" "}
            <span className="mono">VITE_MCP_BASE_URL</span> bila memakai URL
            deploy berbeda).
          </p>
          <pre className="code-box">
            {JSON.stringify(
              {
                mcpServers: {
                  "mini-kanban": {
                    url: resolveMcpEndpointUrl(),
                    headers: { Authorization: `Bearer ${revealedKey}` },
                  },
                },
              },
              null,
              2,
            )}
          </pre>
        </div>
      )}

      <div className="two-col">
        <SurfaceCard
          title="Scoped API Keys untuk AI Agent (/api/mcp)"
          description="Parameter projectId dikunci di server dari hash kunci ini sehingga AI agent tidak dapat berpindah proyek."
        >
          <keyForm.AppForm>
            <keyForm.Frame
              submit="Buat Scoped API Key"
              failure={createKey.error}
            >
              <keyForm.AppField
                name="name"
                validators={{
                  onDynamic: ({ value }) =>
                    value.trim().length === 0
                      ? { message: "Masukkan label sesi AI agent" }
                      : undefined,
                }}
              >
                {(field) => (
                  <field.Text
                    label="Nama Agent / Klien MCP"
                    hint="Contoh: antigravity-local atau gemini-cli"
                  />
                )}
              </keyForm.AppField>
              <keyForm.AppField
                name="scopes"
                validators={{
                  onDynamic: ({ value }) =>
                    value.length === 0
                      ? { message: "Pilih minimal satu scope MCP" }
                      : undefined,
                }}
              >
                {(field) => (
                  <field.Choices
                    label="Izin Scope MCP"
                    options={scopeOptions}
                  />
                )}
              </keyForm.AppField>
            </keyForm.Frame>
          </keyForm.AppForm>

          <h3>{`Kunci Terdaftar (${workbench.apiKeys.length})`}</h3>
          {workbench.apiKeys.length === 0 ? (
            <p className="quiet">Belum ada API Key MCP pada proyek ini.</p>
          ) : (
            <div className="stack-sm">
              {workbench.apiKeys.map((key) => (
                <article key={key.id} className="sub-card">
                  <div className="kanban-col-header">
                    <span className="mono">{`${key.keyPrefix} · ${key.name}`}</span>
                    <Badge
                      tone={key.revokedAt !== undefined ? "danger" : "success"}
                    >
                      {key.revokedAt !== undefined ? "REVOKED" : "ACTIVE"}
                    </Badge>
                  </div>
                  <div className="row-tight">
                    {key.scopes.map((scope) => (
                      <Badge key={scope}>{scope}</Badge>
                    ))}
                  </div>
                  {key.revokedAt === undefined && (
                    <div className="row">
                      <Button
                        size="sm"
                        variant="danger"
                        disabled={revokeKey.isPending}
                        onClick={() => {
                          revokeKey.mutate(
                            {
                              params: {
                                id: workbench.project.id,
                                keyId: key.id,
                              },
                            },
                            {
                              onSuccess: () => {
                                notices.success(
                                  `Kunci ${key.keyPrefix} dicabut instan.`,
                                );
                              },
                              onError: (err) => {
                                notices.danger(describeError(err));
                              },
                            },
                          );
                        }}
                      >
                        Cabut Kunci
                      </Button>
                    </div>
                  )}
                </article>
              ))}
            </div>
          )}
        </SurfaceCard>

        <SurfaceCard
          title="Kontrak Mockup FigCraft Lokal (Tanpa Cloud Blob)"
          description="Simpan path file .figcraft lokal dan ID node sehingga AI agent langsung membacanya lewat MCP figcraft."
          actions={
            canEdit && workbench.mockups.length > 0 ? (
              <Button
                size="sm"
                variant="quiet"
                onClick={() => {
                  setMigrationOpen(true);
                }}
              >
                Migrasi Tautan FigCraft
              </Button>
            ) : undefined
          }
        >
          {workbench.mockups.length > 0 && (
            <div className="stack-sm">
              {workbench.mockups.map((mk) => {
                const isArchived = mk.lifecycleStatus === "ARCHIVED";
                return (
                  <article key={mk.id} className="sub-card">
                    <div className="kanban-col-header">
                      <div className="row-tight">
                        <span className="mono">{`${mk.code} · v${mk.version}`}</span>
                        <Badge tone={isArchived ? "neutral" : "success"}>
                          {mk.lifecycleStatus}
                        </Badge>
                      </div>
                      <Badge tone="accent">{mk.figcraftUri}</Badge>
                    </div>
                    <h3>{mk.title}</h3>
                    <p className="mono quiet">{mk.figcraftPath}</p>
                    {canEdit && (
                      <div className="row">
                        <Button
                          size="sm"
                          variant="quiet"
                          disabled={setLifecycle.isPending}
                          onClick={() => {
                            setLifecycle.mutate(
                              {
                                params: {
                                  id: workbench.project.id,
                                  code: mk.code,
                                },
                                body: {
                                  lifecycleStatus: isArchived
                                    ? "ACTIVE"
                                    : "ARCHIVED",
                                },
                              },
                              {
                                onSuccess: (reply) => {
                                  notices.success(
                                    `${reply.data.code} berstatus ${reply.data.lifecycleStatus}.`,
                                  );
                                },
                                onError: (err) => {
                                  notices.danger(describeError(err));
                                },
                              },
                            );
                          }}
                        >
                          {isArchived ? "Aktifkan Kembali" : "Arsipkan Mockup"}
                        </Button>
                      </div>
                    )}
                  </article>
                );
              })}
            </div>
          )}

          <details
            className="kanban-archive"
            open={workbench.mockups.length === 0}
          >
            <summary className="kanban-archive-summary">
              <span>Tambah / Perbarui Kontrak Mockup FigCraft</span>
              <span className="mono quiet">Form MOCK-*</span>
            </summary>
            <div style={{ marginTop: "0.75rem" }}>
              <mockupForm.AppForm>
                <mockupForm.Frame
                  submit="Simpan Kontrak Mockup"
                  failure={saveMockup.error}
                >
                  <div className="two-col">
                    <mockupForm.AppField name="code">
                      {(field) => <field.Text label="Kode Mockup (MOCK-001)" />}
                    </mockupForm.AppField>
                    <mockupForm.AppField name="figcraftNodeId">
                      {(field) => (
                        <field.Text label="ID Frame / Node FigCraft" />
                      )}
                    </mockupForm.AppField>
                  </div>
                  <mockupForm.AppField
                    name="title"
                    validators={{
                      onDynamic: ({ value }) =>
                        value.trim().length === 0
                          ? { message: "Masukkan nama layar mockup" }
                          : undefined,
                    }}
                  >
                    {(field) => <field.Text label="Nama Layar" />}
                  </mockupForm.AppField>
                  <mockupForm.AppField name="figcraftPath">
                    {(field) => (
                      <field.Text label="Path File .figcraft Lokal" />
                    )}
                  </mockupForm.AppField>
                  <mockupForm.AppField name="figcraftPage">
                    {(field) => <field.Text label="Nama Halaman FigCraft" />}
                  </mockupForm.AppField>
                  <mockupForm.AppField name="defaultState">
                    {(field) => <field.Text label="Kontrak State Default" />}
                  </mockupForm.AppField>
                  <mockupForm.AppField name="errorState">
                    {(field) => <field.Text label="Kontrak State Error" />}
                  </mockupForm.AppField>
                </mockupForm.Frame>
              </mockupForm.AppForm>
            </div>
          </details>

          {migrationOpen && (
            <DesignMigrationDialog
              workbench={workbench}
              onClose={() => {
                setMigrationOpen(false);
              }}
            />
          )}

          <h3>Log Audit Mutasi AI Agent</h3>
          {workbench.auditLogs.length === 0 ? (
            <p className="quiet">Belum ada aktivitas mutasi tercatat.</p>
          ) : (
            <ul className="audit-list">
              {workbench.auditLogs.slice(0, 8).map((entry) => (
                <li key={entry.id} className="audit-row">
                  <span className="mono">{`${entry.actorLabel} · ${entry.actionOrTool}(${entry.entityCode})`}</span>
                  <Badge
                    tone={
                      entry.outcomeStatus === "SUCCESS" ? "success" : "warn"
                    }
                  >
                    {entry.outcomeStatus}
                  </Badge>
                </li>
              ))}
            </ul>
          )}
        </SurfaceCard>
      </div>
    </section>
  );
}
