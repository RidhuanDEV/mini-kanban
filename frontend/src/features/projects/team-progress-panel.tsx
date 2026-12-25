import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import * as schema from "@/core/api/schemas";
import type { ProjectWorkbench } from "@/core/api/schemas";

const memberRoleOptions = [
  { id: "ADMIN", name: "ADMIN (Kelola anggota, ADR, API key)" },
  { id: "MEMBER", name: "MEMBER (Buat/ubah tiket, spek, mockup)" },
  { id: "VIEWER", name: "VIEWER (Hanya baca)" },
] as const;

function parseAssignableRole(raw: string): "ADMIN" | "MEMBER" | "VIEWER" {
  const parsed = schema.addProjectMember.shape.memberRole.safeParse(raw);
  return parsed.success ? parsed.data : "MEMBER";
}

function AddMemberForm({ projectId }: { projectId: string }) {
  const { notices } = useServices();
  const addMember = useAction(endpoints.projects.addMember);
  const form = useAppForm({
    defaultValues: { email: "", memberRole: "MEMBER" },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        addMember.mutateAsync(
          {
            params: { id: projectId },
            body: {
              email: value.email.trim().toLowerCase(),
              memberRole: parseAssignableRole(value.memberRole),
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(
                `Anggota ${reply.data.email} disimpan sebagai ${reply.data.memberRole}.`,
              );
              form.reset();
            },
          },
        ),
      ),
  });

  return (
    <form.AppForm>
      <form.Frame submit="Tambah Anggota" failure={addMember.error}>
        <form.AppField
          name="email"
          validators={{
            onDynamic: ({ value }) => {
              const checked =
                schema.addProjectMember.shape.email.safeParse(value);
              return checked.success
                ? undefined
                : { message: "Masukkan email akun yang valid" };
            },
          }}
        >
          {(field) => <field.Text label="Email Akun Terdaftar" />}
        </form.AppField>
        <form.AppField name="memberRole">
          {(field) => (
            <field.Select
              label="Peran Proyek"
              placeholder="Pilih peran"
              options={memberRoleOptions}
            />
          )}
        </form.AppField>
      </form.Frame>
    </form.AppForm>
  );
}

function ProgressSnapshotCard({ projectId }: { projectId: string }) {
  const { api } = useServices();
  const [loaded, setLoaded] = useState(false);
  const snapshotQuery = useQuery({
    ...queryFor(api, endpoints.projects.progressMd, {
      params: { id: projectId },
    }),
    enabled: loaded,
  });

  return (
    <section className="panel stack" aria-label="Snapshot PROGRESS.md">
      <div className="page-header">
        <div>
          <h2>Snapshot docs/PROGRESS.md (Bebas Rahasia)</h2>
          <p className="quiet">
            Simpan ringkasan papan Kanban dan ADR aktif ini ke repo proyek tanpa
            menyertakan API key atau rahasia.
          </p>
        </div>
        <Button
          onClick={() => {
            if (loaded) {
              void snapshotQuery.refetch();
            } else {
              setLoaded(true);
            }
          }}
        >
          {loaded ? "Muat Ulang Snapshot" : "Muat Snapshot PROGRESS.md"}
        </Button>
      </div>

      {loaded && (
        <QueryView
          query={snapshotQuery}
          loading="Menyusun snapshot Markdown..."
        >
          {({ data }) => (
            <div className="stack">
              <p className="mono">
                {`Proyek: ${data.projectCode} · ADR Aktif: ${data.activeAdrCount} · Dibuat: ${data.generatedAt}`}
              </p>
              <pre className="code-box">{data.markdown}</pre>
            </div>
          )}
        </QueryView>
      )}

      <div className="stack">
        <h2>Backup Database di Luar Git</h2>
        <p className="quiet">
          Salin <span className="mono">.kanban-local.example.json</span> menjadi{" "}
          <span className="mono">.kanban-local.json</span> (di-ignore Git), lalu
          jalankan skrip backup aditif di PowerShell:
        </p>
        <pre className="code-box">
          {".\\backend\\scripts\\backup_kanban.ps1"}
        </pre>
      </div>
    </section>
  );
}

export function TeamProgressPanel({
  workbench,
}: {
  workbench: ProjectWorkbench;
}) {
  const { notices } = useServices();
  const removeMember = useAction(endpoints.projects.removeMember);
  const canManage =
    workbench.viewerRole === "OWNER" || workbench.viewerRole === "ADMIN";

  return (
    <section className="stack" aria-label="Tim dan Progress">
      <div className="two-col">
        <div className="panel stack">
          <div>
            <h2>{`Anggota Proyek (${workbench.members.length})`}</h2>
            <p className="quiet">
              {`Peran aktif Anda di proyek ini: ${workbench.viewerRole}.`}
            </p>
          </div>
          <div className="table-frame">
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">Email</th>
                  <th scope="col">Peran</th>
                  {canManage && <th scope="col">Aksi</th>}
                </tr>
              </thead>
              <tbody>
                {workbench.members.map((member) => {
                  const canRemove =
                    canManage &&
                    (member.memberRole !== "OWNER" ||
                      workbench.viewerRole === "OWNER");
                  return (
                    <tr key={member.userId}>
                      <td className="mono">{member.email}</td>
                      <td className="mono">{member.memberRole}</td>
                      {canManage && (
                        <td>
                          <div className="actions">
                            {canRemove && (
                              <Button
                                variant="quiet"
                                disabled={removeMember.isPending}
                                onClick={() => {
                                  removeMember.mutate(
                                    {
                                      params: {
                                        id: workbench.project.id,
                                        userId: member.userId,
                                      },
                                    },
                                    {
                                      onSuccess: () => {
                                        notices.success(
                                          `Anggota ${member.email} dihapus dari proyek.`,
                                        );
                                      },
                                      onError: (err) => {
                                        notices.danger(describeError(err));
                                      },
                                    },
                                  );
                                }}
                              >
                                Hapus
                              </Button>
                            )}
                          </div>
                        </td>
                      )}
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>

        <div className="panel stack">
          <h2>Tambah / Ubah Peran Anggota</h2>
          {canManage ? (
            <AddMemberForm projectId={workbench.project.id} />
          ) : (
            <p className="quiet">
              Hanya OWNER atau ADMIN proyek yang dapat menambahkan atau
              menghapus anggota.
            </p>
          )}
        </div>
      </div>

      <ProgressSnapshotCard projectId={workbench.project.id} />
    </section>
  );
}
