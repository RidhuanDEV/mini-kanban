import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useState } from "react";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { SelectField, TextField } from "@/components/ui/fields";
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
    <div className="stack">
      <div className="page-header">
        <div>
          <h1>Portfolio Lintas Proyek</h1>
          <p className="quiet">
            Hanya menampilkan proyek tempat akun Anda terdaftar pada{" "}
            <span className="mono">mk_project_members</span>. Angka, pencarian,
            dan daftar kartu terisolasi penuh sesuai izin pengguna.
          </p>
        </div>
        <Link to="/projects" className="button quiet">
          Buka Workbench Proyek
        </Link>
      </div>

      <section className="panel stack" aria-label="Filter Portfolio">
        <div className="two-col">
          <TextField
            label="Cari kode kartu, judul, atau proyek"
            value={searchQuery}
            placeholder="Contoh: TASK-1 atau nama proyek..."
            onValueChange={setSearchQuery}
          />
          <SelectField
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
              <div className="kpi-card">
                <span className="quiet">Proyek Terotorisasi</span>
                <strong>{data.totalProjects}</strong>
                <span className="mono">{`${data.totalTasks} total kartu`}</span>
              </div>
              <div className="kpi-card">
                <span className="quiet">WIP Aktif / Dalam Alur</span>
                <strong>{`${data.activeWipTotal} / ${data.inFlowWipTotal}`}</strong>
                <span className="mono">Lintas semua proyek Anda</span>
              </div>
              <div className="kpi-card">
                <span className="quiet">Kartu Terblokir</span>
                <strong>{data.blockedTotal}</strong>
                <span className="mono">Perlu perhatian segera</span>
              </div>
              <div className="kpi-card">
                <span className="quiet">Antrean Review</span>
                <strong>{data.reviewTotal}</strong>
                <span className="mono">Menunggu tinjauan manusia</span>
              </div>
            </section>

            <section className="panel stack" aria-label="Daftar Proyek Anda">
              <h2>Proyek dalam Ruang Lingkup Akun Ini</h2>
              {data.projects.length === 0 ? (
                <p className="quiet">
                  Belum ada proyek yang dapat diakses. Buat proyek baru di
                  halaman Mini Kanban.
                </p>
              ) : (
                <div className="stack">
                  {data.projects.map((proj) => (
                    <article key={proj.projectId} className="item-card stack">
                      <div className="kanban-col-header">
                        <strong>{`${proj.projectCode} — ${proj.projectName}`}</strong>
                        <span className="mono">{`${proj.viewerRole} · ${proj.policyProfile}`}</span>
                      </div>
                      <div className="meta-row">
                        <span className="assignee-chip">{`Aktif ${proj.activeWipCount}/${proj.wipLimit}`}</span>
                        <span className="assignee-chip">{`Dalam alur ${proj.inFlowWipCount}`}</span>
                        <span className="assignee-chip">{`Terblokir ${proj.blockedCount}`}</span>
                        <span className="assignee-chip">{`Review ${proj.reviewCount}`}</span>
                        <span className="assignee-chip">
                          {proj.oldestReviewAgeHrs > 0
                            ? `Review tertua ${formatAgeHours(proj.oldestReviewAgeHrs)}`
                            : "Review tertua: -"}
                        </span>
                        {proj.staleApprovalsCount > 0 && (
                          <span className="badge-warn">{`${proj.staleApprovalsCount} persetujuan STALE`}</span>
                        )}
                      </div>
                    </article>
                  ))}
                </div>
              )}
            </section>

            <section className="panel stack" aria-label="Kartu Lintas Proyek">
              <h2>{`Hasil Kartu Terotorisasi (${data.matchingTasks.length})`}</h2>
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
                          <td className="mono">{hit.status}</td>
                          <td className="mono">{hit.priority}</td>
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
            </section>
          </div>
        )}
      </QueryView>
    </div>
  );
}
