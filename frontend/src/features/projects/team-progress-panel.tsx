import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { DownloadIcon } from "@/components/ui/icons";
import { Badge, SurfaceCard } from "@/components/ui/primitives";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import * as schema from "@/core/api/schemas";
import type { ProjectWorkbench } from "@/core/api/schemas";
import {
  ArtifactApprovalsPanel,
  AutomationEnginePanel,
  ColumnConfigPanel,
  SafeConfigExportPanel,
} from "./governance-panels";

const policyProfileOptions = [
  { id: "GENERAL", name: "GENERAL (Tim umum fleksibel)" },
  {
    id: "SOLO_STRICT",
    name: "SOLO_STRICT (Maks 21 SP, 4 ringan / 1 berat, wajib estimasi)",
  },
  {
    id: "STAGED_APPROVAL",
    name: "STAGED_APPROVAL (Gate persetujuan revisi manusia)",
  },
] as const;

function parsePolicyProfile(
  raw: string,
): "GENERAL" | "SOLO_STRICT" | "STAGED_APPROVAL" {
  if (raw === "SOLO_STRICT" || raw === "STAGED_APPROVAL") {
    return raw;
  }
  return "GENERAL";
}

const memberRoleOptions = [
  { id: "ADMIN", name: "ADMIN (Kelola anggota, ADR, API key)" },
  { id: "MEMBER", name: "MEMBER (Buat/ubah tiket, spek, mockup)" },
  { id: "VIEWER", name: "VIEWER (Hanya baca)" },
] as const;

const figcraftPolicyOptions = [
  { id: "true", name: "Wajib sinkronisasi FigCraft sebelum UI task DONE" },
  { id: "false", name: "Opsional (proyek non-UI / CLI)" },
] as const;

function parseLines(raw: string): string[] {
  return raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

function parseCsvLabels(raw: string): string[] {
  return raw
    .split(",")
    .map((item) => item.trim())
    .filter((item) => item.length > 0);
}

function ProjectSettingsCard({
  workbench,
  canManage,
}: {
  workbench: ProjectWorkbench;
  canManage: boolean;
}) {
  const { notices } = useServices();
  const update = useAction(endpoints.projects.updateSettings);
  const project = workbench.project;

  const form = useAppForm({
    defaultValues: {
      name: project.name,
      description: project.description,
      wipLimit: String(project.wipLimit),
      figcraftDir: project.figcraftDir,
      requireFigcraftOnUi: project.requireFigcraftOnUi ? "true" : "false",
      repoUrl: project.repoUrl,
      defaultBranch: project.defaultBranch,
      leaseTtlMinutes: String(project.leaseTtlMinutes),
      policyProfile: project.policyProfile,
      batchMaxSp: String(project.batchPolicy.maxSp),
      batchMaxLight: String(project.batchPolicy.maxLightTasks),
      defaultDodText: project.defaultDodTemplate.join("\n"),
      customLabelsCsv: project.customLabels.join(", "),
    },
    validationLogic: validation,
    onSubmit: ({ value }) => {
      const wip = Number.parseInt(value.wipLimit, 10);
      const lease = Number.parseInt(value.leaseTtlMinutes, 10);
      const maxSp = Number.parseInt(value.batchMaxSp, 10);
      const maxLight = Number.parseInt(value.batchMaxLight, 10);
      const profile = parsePolicyProfile(value.policyProfile);
      return settled(
        update.mutateAsync(
          {
            params: { id: project.id },
            body: {
              name: value.name.trim(),
              description: value.description.trim(),
              wipLimit: Number.isFinite(wip) && wip >= 1 && wip <= 50 ? wip : 3,
              figcraftDir: value.figcraftDir.trim(),
              requireFigcraftOnUi: value.requireFigcraftOnUi === "true",
              repoUrl: value.repoUrl.trim(),
              defaultBranch: value.defaultBranch.trim() || "main",
              leaseTtlMinutes:
                Number.isFinite(lease) && lease >= 5 && lease <= 240
                  ? lease
                  : 30,
              policyProfile: profile,
              batchPolicy: {
                maxSp:
                  Number.isFinite(maxSp) && maxSp >= 1 && maxSp <= 200
                    ? maxSp
                    : 21,
                maxLightTasks:
                  Number.isFinite(maxLight) && maxLight >= 1 && maxLight <= 50
                    ? maxLight
                    : 4,
                maxHeavyTasks: project.batchPolicy.maxHeavyTasks,
                heavySpThreshold: project.batchPolicy.heavySpThreshold,
                lightLabels: project.batchPolicy.lightLabels,
                requireEstimate: profile === "SOLO_STRICT",
              },
              defaultDodTemplate: parseLines(value.defaultDodText),
              customLabels: parseCsvLabels(value.customLabelsCsv),
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(
                `Pengaturan proyek ${reply.data.code} berhasil disimpan.`,
              );
            },
          },
        ),
      );
    },
  });

  if (!canManage) {
    return (
      <section
        className="panel stack"
        aria-label="Pengaturan Proyek (Isolasi Scope)"
      >
        <div>
          <h2>Pengaturan Proyek (Isolasi Scope)</h2>
          <p className="quiet">
            Hanya OWNER atau ADMIN yang dapat mengubah pengaturan khusus proyek
            ini.
          </p>
        </div>
        <dl className="facts">
          <div>
            <dt>Batas WIP &amp; Lease Agent</dt>
            <dd className="mono">{`WIP ${project.wipLimit} · Lease ${project.leaseTtlMinutes} menit`}</dd>
          </div>
          <div>
            <dt>Folder FigCraft Khusus</dt>
            <dd className="mono">
              {project.figcraftDir.length > 0 ? project.figcraftDir : "-"}
            </dd>
          </div>
          <div>
            <dt>Repo &amp; Branch Default</dt>
            <dd className="mono">{`${project.repoUrl || "-"} (${project.defaultBranch})`}</dd>
          </div>
        </dl>
      </section>
    );
  }

  return (
    <section
      className="panel stack"
      aria-label="Pengaturan Proyek (Isolasi Scope)"
    >
      <div>
        <h2>Pengaturan Proyek (Isolasi Scope)</h2>
        <p className="quiet">
          Seluruh nilai ini tersimpan khusus untuk{" "}
          <span className="mono">{project.code}</span> di dalam 1 shared Mini
          Kanban hub tanpa memengaruhi proyek lain.
        </p>
      </div>
      <form.AppForm>
        <form.Frame submit="Simpan Pengaturan Proyek" failure={update.error}>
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
          <div className="two-col">
            <form.AppField
              name="wipLimit"
              validators={{
                onDynamic: ({ value }) => {
                  const n = Number.parseInt(value, 10);
                  return Number.isFinite(n) && n >= 1 && n <= 50
                    ? undefined
                    : { message: "Gunakan 1-50" };
                },
              }}
            >
              {(field) => <field.Text label="Batas WIP (1-50)" />}
            </form.AppField>
            <form.AppField
              name="leaseTtlMinutes"
              validators={{
                onDynamic: ({ value }) => {
                  const n = Number.parseInt(value, 10);
                  return Number.isFinite(n) && n >= 5 && n <= 240
                    ? undefined
                    : { message: "Gunakan 5-240 menit" };
                },
              }}
            >
              {(field) => <field.Text label="Durasi Lease Agent (menit)" />}
            </form.AppField>
          </div>
          <div className="two-col">
            <form.AppField name="figcraftDir">
              {(field) => (
                <field.Text
                  label="Folder FigCraft Khusus Proyek"
                  hint="Tanpa traversal (..); mis. designs/shadow-company"
                />
              )}
            </form.AppField>
            <form.AppField name="requireFigcraftOnUi">
              {(field) => (
                <field.Select
                  label="Wajib Sinkronisasi FigCraft"
                  placeholder="Pilih kebijakan"
                  options={figcraftPolicyOptions}
                />
              )}
            </form.AppField>
          </div>
          <div className="two-col">
            <form.AppField name="repoUrl">
              {(field) => (
                <field.Text
                  label="URL Repo Git Proyek (opsional)"
                  hint="https://github.com/org/repo.git"
                />
              )}
            </form.AppField>
            <form.AppField name="defaultBranch">
              {(field) => <field.Text label="Branch Git Default" />}
            </form.AppField>
          </div>
          <div className="two-col">
            <form.AppField name="policyProfile">
              {(field) => (
                <field.Select
                  label="Profil Kebijakan Proyek (MK-10)"
                  placeholder="Pilih profil"
                  options={policyProfileOptions}
                />
              )}
            </form.AppField>
            <div className="two-col">
              <form.AppField name="batchMaxSp">
                {(field) => <field.Text label="Batas SP/Batch" />}
              </form.AppField>
              <form.AppField name="batchMaxLight">
                {(field) => <field.Text label="Maks Tiket Ringan" />}
              </form.AppField>
            </div>
          </div>
          <form.AppField name="defaultDodText">
            {(field) => (
              <field.LongText label="Template Definition of Done Default (1 item per baris; otomatis diwariskan saat create_task)" />
            )}
          </form.AppField>
          <form.AppField name="customLabelsCsv">
            {(field) => (
              <field.Text
                label="Label Kustom Proyek (pisahkan koma)"
                hint="Contoh: backend, ui, billing"
              />
            )}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </section>
  );
}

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
    <SurfaceCard
      title="Snapshot docs/PROGRESS.md (Bebas Rahasia)"
      description="Simpan ringkasan papan Kanban dan ADR aktif ini ke repo proyek tanpa menyertakan API key atau rahasia."
      ariaLabel="Snapshot PROGRESS.md"
      actions={
        <Button
          size="sm"
          onClick={() => {
            if (loaded) {
              void snapshotQuery.refetch();
            } else {
              setLoaded(true);
            }
          }}
        >
          <DownloadIcon size={13} />
          {loaded ? "Muat Ulang Snapshot" : "Muat Snapshot PROGRESS.md"}
        </Button>
      }
    >
      {loaded && (
        <QueryView
          query={snapshotQuery}
          loading="Menyusun snapshot Markdown..."
        >
          {({ data }) => (
            <div className="stack-sm">
              <div className="row-tight">
                <Badge tone="accent">{data.projectCode}</Badge>
                <Badge>{`ADR Aktif: ${data.activeAdrCount}`}</Badge>
                <span className="mono quiet">{data.generatedAt}</span>
              </div>
              <pre className="code-box doc-preview-box">{data.markdown}</pre>
            </div>
          )}
        </QueryView>
      )}

      <div className="sub-card">
        <h3>Backup Database di Luar Git</h3>
        <p className="quiet">
          Salin <span className="mono">.kanban-local.example.json</span> menjadi{" "}
          <span className="mono">.kanban-local.json</span> (di-ignore Git), lalu
          jalankan skrip backup aditif di PowerShell:
        </p>
        <pre className="code-box">
          {".\\backend\\scripts\\backup_kanban.ps1"}
        </pre>
      </div>
    </SurfaceCard>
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
                      <td>
                        <Badge
                          tone={
                            member.memberRole === "OWNER"
                              ? "accent"
                              : member.memberRole === "ADMIN"
                                ? "warn"
                                : "neutral"
                          }
                        >
                          {member.memberRole}
                        </Badge>
                      </td>
                      {canManage && (
                        <td>
                          <div className="actions">
                            {canRemove && (
                              <Button
                                size="sm"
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

      <ProjectSettingsCard
        key={`${workbench.project.id}-${workbench.project.wipLimit}-${workbench.project.leaseTtlMinutes}-${workbench.project.figcraftDir}-${workbench.project.policyProfile}`}
        workbench={workbench}
        canManage={canManage}
      />

      <ArtifactApprovalsPanel workbench={workbench} canApprove={canManage} />

      <ColumnConfigPanel
        key={`${workbench.project.id}-cols-${workbench.project.columnConfig.length}`}
        workbench={workbench}
        canManage={canManage}
      />

      <AutomationEnginePanel workbench={workbench} canManage={canManage} />

      <SafeConfigExportPanel workbench={workbench} canManage={canManage} />

      <ProgressSnapshotCard projectId={workbench.project.id} />
    </section>
  );
}
