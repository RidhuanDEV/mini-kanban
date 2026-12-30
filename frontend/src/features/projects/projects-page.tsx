import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import {
  AlertIcon,
  ChartIcon,
  DatabaseIcon,
  DocIcon,
  KanbanIcon,
  KeyIcon,
  PlusIcon,
  SlidersIcon,
} from "@/components/ui/icons";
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
          <div className="two-col">
            <form.AppField
              name="code"
              validators={{
                onDynamic: ({ value }) =>
                  /^[A-Za-z0-9-]{2,20}$/.test(value.trim())
                    ? undefined
                    : {
                        message: "2-20 huruf/angka/strip (mis. MK-CORE)",
                      },
              }}
            >
              {(field) => <field.Text label="Kode Proyek" />}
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
          </div>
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
          : "Manual Sync";

  return (
    <QueryView query={query} loading="Memuat workbench proyek & graf ADR...">
      {({ data }) => (
        <div className="stack">
          <div
            className="workbench-tabs"
            role="region"
            aria-label="Mode Workbench"
          >
            <Button
              variant="tab"
              active={tab === "kanban"}
              onClick={() => {
                setTab("kanban");
              }}
            >
              <KanbanIcon size={14} />
              <span>Papan Kanban</span>
              <span className="tab-count">{data.tasks.length}</span>
            </Button>
            <Button
              variant="tab"
              active={tab === "specs"}
              onClick={() => {
                setTab("specs");
              }}
            >
              <DocIcon size={14} />
              <span>PRD/SRS &amp; ADR</span>
              <span className="tab-count">{data.adrs.length}</span>
            </Button>
            <Button
              variant="tab"
              active={tab === "erd"}
              onClick={() => {
                setTab("erd");
              }}
            >
              <DatabaseIcon size={14} />
              <span>ERD &amp; API</span>
              <span className="tab-count">{data.erdEntities.length}</span>
            </Button>
            <Button
              variant="tab"
              active={tab === "scrum"}
              onClick={() => {
                setTab("scrum");
              }}
            >
              <ChartIcon size={14} />
              <span>Scrum &amp; RTM</span>
              <span className="tab-count">{data.sprints.length}</span>
            </Button>
            <Button
              variant="tab"
              active={tab === "mcp"}
              onClick={() => {
                setTab("mcp");
              }}
            >
              <KeyIcon size={14} />
              <span>MCP &amp; Mockup</span>
              <span className="tab-count">{data.apiKeys.length}</span>
            </Button>
            <Button
              variant="tab"
              active={tab === "team"}
              onClick={() => {
                setTab("team");
              }}
            >
              <SlidersIcon size={14} />
              <span>Tim &amp; Pengaturan</span>
              <span className="tab-count">{data.members.length}</span>
            </Button>
            <span
              className={
                liveStatus === "live" ? "sse-badge sse-badge-live" : "sse-badge"
              }
              style={{ marginInlineStart: "auto" }}
              aria-live="polite"
            >
              <span className="sse-dot" aria-hidden="true" />
              {liveLabel}
            </span>
          </div>

          {data.project.driftCount > 0 && (
            <div className="banner-warn" role="status">
              <div className="row">
                <AlertIcon size={15} />
                <p>
                  {`Perhatian Arsitektur: terdapat ${data.project.driftCount} tiket terdampak perubahan ADR atau berstatus BLOCKED.`}
                </p>
              </div>
              {tab !== "kanban" && (
                <Button
                  variant="quiet"
                  size="sm"
                  onClick={() => {
                    setTab("kanban");
                  }}
                >
                  Periksa Papan Kanban
                </Button>
              )}
            </div>
          )}

          {tab === "kanban" && (
            <KanbanBoardPanel
              workbench={data}
              pendingSseUpdate={pendingWhilePaused}
              onDragActiveChange={setDragActive}
            />
          )}
          {tab === "specs" && (
            <div className="page-container">
              <AdrSpecPanel workbench={data} />
            </div>
          )}
          {tab === "erd" && (
            <div className="page-container">
              <ErdApiPanel workbench={data} />
            </div>
          )}
          {tab === "scrum" && (
            <div className="page-container">
              <ScrumMetricsPanel workbench={data} />
            </div>
          )}
          {tab === "mcp" && (
            <div className="page-container">
              <McpMockupPanel workbench={data} />
            </div>
          )}
          {tab === "team" && (
            <div className="page-container">
              <TeamProgressPanel workbench={data} />
            </div>
          )}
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
      <QueryView query={projectsQuery} loading="Memuat daftar proyek...">
        {({ data: projects }) => {
          const activeId = selectedId ?? projects[0]?.id ?? null;
          const activeProject = projects.find((p) => p.id === activeId) ?? null;

          return (
            <div className="stack">
              <div className="workbench-header">
                <div className="workbench-title-row">
                  <h1>
                    {activeProject !== null
                      ? `${activeProject.code} · ${activeProject.name}`
                      : "Mini Kanban & Living ADR Workbench"}
                  </h1>
                  {projects.length > 1 && (
                    <div
                      className="project-switcher"
                      role="region"
                      aria-label="Pilih Proyek"
                    >
                      {projects.map((proj) => (
                        <Button
                          key={proj.id}
                          variant="quiet"
                          size="xs"
                          active={proj.id === activeId}
                          onClick={() => {
                            setSelectedId(proj.id);
                          }}
                        >
                          {proj.code}
                        </Button>
                      ))}
                    </div>
                  )}
                </div>
                <Button
                  size="sm"
                  onClick={() => {
                    setCreating(true);
                  }}
                >
                  <PlusIcon size={14} />
                  Proyek Baru
                </Button>
              </div>

              {projects.length === 0 || activeId === null ? (
                <div className="page-container">
                  <div className="panel state">
                    <h2>Belum ada proyek terdaftar</h2>
                    <p className="quiet">
                      Buat proyek pertama untuk menyiapkan dokumen PRD/SRS,
                      papan Kanban Scrum, dan kunci MCP bagi AI agent Anda.
                    </p>
                    <Button
                      size="sm"
                      onClick={() => {
                        setCreating(true);
                      }}
                    >
                      <PlusIcon size={14} />
                      Buat Proyek Pertama
                    </Button>
                  </div>
                </div>
              ) : (
                <WorkbenchView projectId={activeId} />
              )}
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
