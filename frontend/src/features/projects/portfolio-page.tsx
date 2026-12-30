import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { SelectField, TextField } from "@/components/ui/fields";
import { KanbanIcon } from "@/components/ui/icons";
import { Badge, StatTile, SurfaceCard } from "@/components/ui/primitives";
import { endpoints } from "@/core/api/endpoints";
import { queryFor } from "@/core/api/queries";
import { formatAgeHours } from "./task-dialogs";

const portfolioStatusOptions = [
  { id: "BACKLOG", name: "Backlog" },
  { id: "READY", name: "Ready" },
  { id: "IN_PROGRESS", name: "In Progress" },
  { id: "BLOCKED", name: "Blocked" },
  { id: "IN_REVIEW", name: "In Review" },
  { id: "DONE", name: "Done" },
] as const;

function priorityTone(p: string): "danger" | "warn" | "neutral" {
  if (p === "P0") {
    return "danger";
  }
  if (p === "P1") {
    return "warn";
  }
  return "neutral";
}

function statusTone(
  s: string,
): "success" | "danger" | "warn" | "accent" | "neutral" {
  if (s === "DONE") {
    return "success";
  }
  if (s === "BLOCKED") {
    return "danger";
  }
  if (s === "IN_REVIEW") {
    return "warn";
  }
  if (s === "IN_PROGRESS" || s === "READY") {
    return "accent";
  }
  return "neutral";
}

export function PortfolioPage() {
  const { api } = useServices();
  const [searchQuery, setSearchQuery] = useState("");
  const [statusFilter, setStatusFilter] = useState("");

  const trimmed = searchQuery.trim();
  const query = useQuery(
    queryFor(api, endpoints.projects.portfolio, {
      query: {
        ...(trimmed.length > 0 ? { q: trimmed } : {}),
        ...(statusFilter.length > 0 ? { status: statusFilter } : {}),
      },
    }),
  );

  return (
    <div className="page-container stack">
      <div className="page-header">
        <div className="stack-xs">
          <h1>Portfolio Lintas Proyek</h1>
          <p className="quiet">
            Hanya menampilkan proyek tempat akun Anda terdaftar pada{" "}
            <span className="mono">mk_project_members</span>. Angka, pencarian,
            dan daftar kartu terisolasi penuh sesuai izin pengguna.
          </p>
        </div>
        <Link to="/projects" className="button button-quiet button-sm">
          <KanbanIcon size={14} />
          Buka Workbench Proyek
        </Link>
      </div>

      <section className="kanban-control-bar" aria-label="Filter Portfolio">
        <div className="kanban-toolbar-primary">
          <div className="kanban-search-wrap">
            <TextField
              compact
              label="Cari kode kartu, judul, atau proyek"
              value={searchQuery}
              placeholder="Cari TASK-1, judul, atau nama proyek..."
              onValueChange={setSearchQuery}
            />
          </div>
        </div>
        <div className="kanban-filter-select">
          <SelectField
            compact
            label="Filter Status Kartu"
            value={statusFilter}
            placeholder="Semua status"
            options={portfolioStatusOptions}
            onValueChange={setStatusFilter}
          />
        </div>
      </section>

      <QueryView query={query} loading="Memuat ringkasan portfolio...">
        {({ data }) => (
          <div className="stack">
            <section className="kpi-grid" aria-label="Ringkasan Portfolio">
              <StatTile
                label="Proyek Terotorisasi"
                value={data.totalProjects}
                meta={`${data.totalTasks} total kartu`}
              />
              <StatTile
                label="WIP Aktif / Dalam Alur"
                value={`${data.activeWipTotal} / ${data.inFlowWipTotal}`}
                meta="Lintas semua proyek Anda"
                tone="accent"
              />
              <StatTile
                label="Kartu Terblokir"
                value={data.blockedTotal}
                meta="Perlu perhatian segera"
                tone={data.blockedTotal > 0 ? "danger" : "neutral"}
              />
              <StatTile
                label="Antrean Review"
                value={data.reviewTotal}
                meta="Menunggu tinjauan manusia"
                tone={data.reviewTotal > 0 ? "warn" : "neutral"}
              />
            </section>

            <SurfaceCard
              title="Proyek dalam Ruang Lingkup Akun Ini"
              ariaLabel="Daftar Proyek Anda"
            >
              {data.projects.length === 0 ? (
                <p className="quiet">
                  Belum ada proyek yang dapat diakses. Buat proyek baru di
                  halaman Mini Kanban.
                </p>
              ) : (
                <div className="stack-sm">
                  {data.projects.map((proj) => (
                    <article key={proj.projectId} className="sub-card">
                      <div className="kanban-col-header">
                        <strong>{`${proj.projectCode} — ${proj.projectName}`}</strong>
                        <div className="row-tight">
                          <Badge tone="accent">{proj.viewerRole}</Badge>
                          <Badge>{proj.policyProfile}</Badge>
                        </div>
                      </div>
                      <div className="meta-row">
                        <Badge>{`Aktif ${proj.activeWipCount}/${proj.wipLimit}`}</Badge>
                        <Badge>{`Dalam alur ${proj.inFlowWipCount}`}</Badge>
                        <Badge
                          tone={proj.blockedCount > 0 ? "danger" : "neutral"}
                        >{`Terblokir ${proj.blockedCount}`}</Badge>
                        <Badge
                          tone={proj.reviewCount > 0 ? "warn" : "neutral"}
                        >{`Review ${proj.reviewCount}`}</Badge>
                        <Badge>
                          {proj.oldestReviewAgeHrs > 0
                            ? `Review tertua ${formatAgeHours(proj.oldestReviewAgeHrs)}`
                            : "Review tertua: -"}
                        </Badge>
                        {proj.staleApprovalsCount > 0 && (
                          <Badge tone="warn">{`${proj.staleApprovalsCount} persetujuan STALE`}</Badge>
                        )}
                      </div>
                    </article>
                  ))}
                </div>
              )}
            </SurfaceCard>

            <SurfaceCard
              title={`Hasil Kartu Terotorisasi (${data.matchingTasks.length})`}
              ariaLabel="Kartu Lintas Proyek"
            >
              {data.matchingTasks.length === 0 ? (
                <p className="quiet">
                  Tidak ada kartu yang cocok dengan filter di proyek milik Anda.
                </p>
              ) : (
                <div className="table-wrap">
                  <table className="data-table">
                    <thead>
                      <tr>
                        <th>Proyek</th>
                        <th>Kode</th>
                        <th>Judul</th>
                        <th>Status</th>
                        <th>Prioritas</th>
                        <th>Pemilik</th>
                      </tr>
                    </thead>
                    <tbody>
                      {data.matchingTasks.map((hit) => (
                        <tr key={`${hit.projectId}-${hit.taskCode}`}>
                          <td className="mono">{hit.projectCode}</td>
                          <td className="mono">{hit.taskCode}</td>
                          <td>
                            <div>{hit.title}</div>
                            {hit.blockedReason.length > 0 && (
                              <span className="field-error">
                                {hit.blockedReason}
                              </span>
                            )}
                          </td>
                          <td>
                            <Badge tone={statusTone(hit.status)}>
                              {hit.status}
                            </Badge>
                          </td>
                          <td>
                            <Badge tone={priorityTone(hit.priority)}>
                              {hit.priority}
                            </Badge>
                          </td>
                          <td>
                            {hit.assigneeLabel.length > 0
                              ? hit.assigneeLabel
                              : "-"}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </SurfaceCard>
          </div>
        )}
      </QueryView>
    </div>
  );
}
