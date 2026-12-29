import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { endpoints } from "@/core/api/endpoints";
import { queryFor } from "@/core/api/queries";
import { AdrSpecPanel } from "./adr-spec-panel";
import { ErdApiPanel } from "./erd-api-panel";
import { KanbanBoardPanel } from "./kanban-board-panel";
import { McpMockupPanel } from "./mcp-mockup-panel";
import { ScrumMetricsPanel } from "./scrum-metrics-panel";
import { TeamProgressPanel } from "./team-progress-panel";
import { useProjectEvents } from "./use-project-events";

type ActiveTab = "kanban" | "specs" | "erd" | "scrum" | "mcp" | "team";

const figcraftGateOptions = [
  { id: "true", name: "Wajib sinkronisasi FigCraft sebelum UI task DONE" },
  { id: "false", name: "Opsional (proyek non-UI / CLI)" },
] as const;

function CreateProjectDialog({
  onCreated,
  onClose,
}: {
  onCreated: (projectId: string) => void;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const create = useAction(endpoints.projects.create);
  const form = useAppForm({
    defaultValues: {
      code: "MK-CORE",
      name: "",
      description: "",
      wipLimit: "3",
      figcraftDir: "",
      requireFigcraftOnUi: "true",
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const parsedWip = Number.parseInt(value.wipLimit, 10);
      const wipLimit =
        Number.isFinite(parsedWip) && parsedWip >= 1 && parsedWip <= 50
          ? parsedWip
          : 3;
      const figcraftDir = value.figcraftDir.trim();
      return settled(
        create.mutateAsync(
          {
            body: {
              code: value.code.trim().toUpperCase(),
              name: value.name.trim(),
              description: value.description.trim(),
              wipLimit,
              ...(figcraftDir.length > 0 ? { figcraftDir } : {}),
              requireFigcraftOnUi: value.requireFigcraftOnUi === "true",
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Proyek ${reply.data.code} berhasil dibuat.`);
              onCreated(reply.data.id);
              onClose();
            },
          },
        ),
      );
    },
  });

  return (
    <Dialog title="Buat Proyek Mini Kanban" onClose={onClose}>
      <form.AppForm>
        <form.Frame
          submit="Buat Proyek"
          failure={create.error}
          onCancel={onClose}
        >
          <form.AppField
            name="code"
            validators={{
              onDynamic: ({ value }) =>
                /^[A-Za-z0-9-]{2,20}$/.test(value.trim())
                  ? undefined
                  : {
                      message: "Gunakan 2-20 huruf/angka/strip (mis. MK-CORE)",
                    },
            }}
          >
            {(field) => <field.Text label="Kode Proyek" />}
          </form.AppField>
          <form.AppField
            name="name"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan nama proyek" }
                  : undefined,
            }}
          >
            {(field) => <field.Text label="Nama Proyek" />}
          </form.AppField>
          <form.AppField name="description">
            {(field) => <field.LongText label="Deskripsi Ruang Lingkup" />}
          </form.AppField>
          <form.AppField
            name="wipLimit"
            validators={{
              onDynamic: ({ value }) => {
                const n = Number.parseInt(value, 10);
                return Number.isFinite(n) && n >= 1 && n <= 50
                  ? undefined
                  : { message: "Gunakan angka 1-50" };
              },
            }}
          >
            {(field) => (
              <field.Text label="Batas WIP (1-50)" hint="Default: 3" />
            )}
          </form.AppField>
          <form.AppField name="figcraftDir">
            {(field) => (
              <field.Text
                label="Folder FigCraft Khusus Proyek (opsional)"
                hint="Contoh: designs/shadow-company (tanpa ..)"
              />
            )}
          </form.AppField>
          <form.AppField name="requireFigcraftOnUi">
            {(field) => (
              <field.Select
                label="Aturan Sinkronisasi FigCraft"
                placeholder="Pilih kebijakan"
                options={figcraftGateOptions}
              />
            )}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function WorkbenchView({ projectId }: { projectId: string }) {
  const { api } = useServices();
  const [tab, setTab] = useState<ActiveTab>("kanban");
  const [dragActive, setDragActive] = useState(false);
  const { status: liveStatus, pendingWhilePaused } = useProjectEvents(
    projectId,
    dragActive,
  );
  const query = useQuery(
    queryFor(api, endpoints.projects.overview, {
      params: { id: projectId },
    }),
  );

  const liveLabel =
    liveStatus === "live"
      ? "Live SSE"
      : liveStatus === "reconnecting"
        ? "Menyambung ulang..."
        : liveStatus === "connecting"
          ? "Menghubungkan..."
          : "Mode Sinkronisasi Manual";

  return (
    <QueryView query={query} loading="Memuat workbench proyek & graf ADR...">
      {({ data }) => (
        <div className="stack">
          <div className="page-header">
            <span
              className={
                liveStatus === "live" ? "sse-badge sse-badge-live" : "sse-badge"
              }
              aria-live="polite"
            >
              {liveLabel}
            </span>
          </div>

          {data.project.driftCount > 0 && (
            <div className="banner-warn" role="status">
              <p>
                {`Perhatian Arsitektur: terdapat ${data.project.driftCount} tiket terdampak perubahan ADR atau berstatus BLOCKED.`}
              </p>
              <Button
                variant="quiet"
                onClick={() => {
                  setTab("kanban");
                }}
              >
                Periksa Papan Kanban
              </Button>
            </div>
          )}

          <div className="row" role="region" aria-label="Mode Workbench">
            <Button
              variant={tab === "kanban" ? "primary" : "quiet"}
              onClick={() => {
                setTab("kanban");
              }}
            >
              {`1. Papan Kanban & Kapsul (${data.tasks.length})`}
            </Button>
            <Button
              variant={tab === "specs" ? "primary" : "quiet"}
              onClick={() => {
                setTab("specs");
              }}
            >
              {`2. Living PRD/SRS & ADR (${data.adrs.length})`}
            </Button>
            <Button
              variant={tab === "erd" ? "primary" : "quiet"}
              onClick={() => {
                setTab("erd");
              }}
            >
              {`3. ERD & API Contracts (${data.erdEntities.length})`}
            </Button>
            <Button
              variant={tab === "scrum" ? "primary" : "quiet"}
              onClick={() => {
                setTab("scrum");
              }}
            >
              {`4. Scrum, RTM & Metrics (${data.sprints.length})`}
            </Button>
            <Button
              variant={tab === "mcp" ? "primary" : "quiet"}
              onClick={() => {
                setTab("mcp");
              }}
            >
              {`5. MCP Keys & Mockup FigCraft (${data.apiKeys.length})`}
            </Button>
            <Button
              variant={tab === "team" ? "primary" : "quiet"}
              onClick={() => {
                setTab("team");
              }}
            >
              {`6. Tim & PROGRESS.md (${data.members.length})`}
            </Button>
          </div>

          {tab === "kanban" && (
            <KanbanBoardPanel
              workbench={data}
              pendingSseUpdate={pendingWhilePaused}
              onDragActiveChange={setDragActive}
            />
          )}
          {tab === "specs" && <AdrSpecPanel workbench={data} />}
          {tab === "erd" && <ErdApiPanel workbench={data} />}
          {tab === "scrum" && <ScrumMetricsPanel workbench={data} />}
          {tab === "mcp" && <McpMockupPanel workbench={data} />}
          {tab === "team" && <TeamProgressPanel workbench={data} />}
        </div>
      )}
    </QueryView>
  );
}

export function ProjectsPage() {
  const { api } = useServices();
  const [creating, setCreating] = useState(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const projectsQuery = useQuery(queryFor(api, endpoints.projects.list, {}));

  return (
    <div className="stack">
      <div className="page-header">
        <div>
          <h1>Mini Kanban & Living ADR Workbench</h1>
          <p className="quiet">
            Kendalikan spesifikasi PRD/SRS, dampak perubahan ADR, rancangan
            FigCraft, dan eksekusi AI agent melalui MCP API Key.
          </p>
        </div>
        <Button
          onClick={() => {
            setCreating(true);
          }}
        >
          Proyek Baru
        </Button>
      </div>

      <QueryView query={projectsQuery} loading="Memuat daftar proyek...">
        {({ data: projects }) => {
          const activeId = selectedId ?? projects[0]?.id ?? null;
          if (projects.length === 0 || activeId === null) {
            return (
              <div className="panel state">
                <h2>Belum ada proyek terdaftar</h2>
                <p className="quiet">
                  Buat proyek pertama untuk menyiapkan dokumen PRD/SRS, papan
                  Kanban Scrum, dan kunci MCP bagi AI agent Anda.
                </p>
                <Button
                  onClick={() => {
                    setCreating(true);
                  }}
                >
                  Buat Proyek Pertama
                </Button>
              </div>
            );
          }

          return (
            <div className="stack">
              {projects.length > 1 && (
                <div className="row">
                  {projects.map((proj) => (
                    <Button
                      key={proj.id}
                      variant={proj.id === activeId ? "primary" : "quiet"}
                      onClick={() => {
                        setSelectedId(proj.id);
                      }}
                    >
                      {`${proj.code} · ${proj.name}`}
                    </Button>
                  ))}
                </div>
              )}
              <WorkbenchView projectId={activeId} />
            </div>
          );
        }}
      </QueryView>

      {creating && (
        <CreateProjectDialog
          onCreated={(id) => {
            setSelectedId(id);
          }}
          onClose={() => {
            setCreating(false);
          }}
        />
      )}
    </div>
  );
}
