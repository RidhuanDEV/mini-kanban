import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { AlertIcon, DocIcon, PlusIcon } from "@/components/ui/icons";
import {
  Badge,
  EmptyState,
  StatTile,
  SurfaceCard,
} from "@/components/ui/primitives";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import type { ADR, ProjectWorkbench, SpecDocument } from "@/core/api/schemas";

function adrStatusTone(
  status: string,
): "success" | "warn" | "neutral" | "danger" {
  if (status === "ACCEPTED") {
    return "success";
  }
  if (status === "PROPOSED" || status === "DRAFT") {
    return "warn";
  }
  if (status === "REJECTED") {
    return "danger";
  }
  return "neutral";
}

function priorityTone(priority: string): "danger" | "warn" | "neutral" {
  if (priority === "P0") {
    return "danger";
  }
  if (priority === "P1") {
    return "warn";
  }
  return "neutral";
}

function EditDocumentDialog({
  projectId,
  doc,
  onClose,
}: {
  projectId: string;
  doc: SpecDocument;
  onClose: () => void;
}) {
  const { notices } = useServices();
  const save = useAction(endpoints.projects.upsertDoc);
  const form = useAppForm({
    defaultValues: {
      title: doc.title,
      contentMd: doc.contentMd,
      changeSummary: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        save.mutateAsync(
          {
            params: { id: projectId },
            body: {
              docType: parseDocType(doc.docType),
              slug: doc.slug,
              title: value.title.trim(),
              contentMd: value.contentMd.trim(),
              changeSummary:
                value.changeSummary.trim().length > 0
                  ? value.changeSummary.trim()
                  : "Revisi spesifikasi melalui Web UI",
              expectedVersion: doc.currentVersion,
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(
                `Disimpan ${reply.data.slug} v${reply.data.currentVersion}.`,
              );
              onClose();
            },
          },
        ),
      ),
  });

  return (
    <Dialog
      title={`Edit ${doc.docType} (v${doc.currentVersion})`}
      subtitle={`slug:${doc.slug}`}
      size="lg"
      onClose={onClose}
    >
      <form.AppForm>
        <form.Frame
          submit="Simpan Versi Baru"
          failure={save.error}
          onCancel={onClose}
        >
          <form.AppField name="title">
            {(field) => <field.Text label="Judul Dokumen" />}
          </form.AppField>
          <form.AppField name="contentMd">
            {(field) => <field.LongText label="Isi Markdown" />}
          </form.AppField>
          <form.AppField name="changeSummary">
            {(field) => <field.Text label="Ringkasan Perubahan" />}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function parseDocType(raw: string): "PRD" | "SRS" | "OVERVIEW" {
  if (raw === "SRS") {
    return "SRS";
  }
  if (raw === "OVERVIEW") {
    return "OVERVIEW";
  }
  return "PRD";
}

function CreateAdrDialog({
  projectId,
  acceptedAdrs,
  onClose,
}: {
  projectId: string;
  acceptedAdrs: readonly ADR[];
  onClose: () => void;
}) {
  const { notices } = useServices();
  const create = useAction(endpoints.projects.createAdr);
  const supersedeChoices = acceptedAdrs.map((item) => ({
    id: item.id,
    name: `${item.code}: ${item.title}`,
  }));

  const form = useAppForm({
    defaultValues: {
      title: "",
      supersedesAdrId: "",
      contextMd: "",
      optionA: "",
      optionB: "",
      decisionMd: "",
      consequencesMd: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        create.mutateAsync(
          {
            params: { id: projectId },
            body: {
              title: value.title.trim(),
              status: "PROPOSED",
              supersedesAdrId:
                value.supersedesAdrId.length > 0
                  ? value.supersedesAdrId
                  : undefined,
              contextMd: value.contextMd.trim(),
              optionsConsidered: [
                {
                  title: "Opsi A (Alternatif)",
                  summary: value.optionA.trim(),
                  chosen: false,
                },
                {
                  title: "Opsi B (Keputusan Terpilih)",
                  summary: value.optionB.trim(),
                  chosen: true,
                },
              ],
              decisionMd: value.decisionMd.trim(),
              consequencesMd: value.consequencesMd.trim(),
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Diajukan ${reply.data.code} (PROPOSED).`);
              onClose();
            },
          },
        ),
      ),
  });

  return (
    <Dialog
      title="Ajukan Keputusan Arsitektur (ADR)"
      size="lg"
      onClose={onClose}
    >
      <form.AppForm>
        <form.Frame
          submit="Ajukan ADR (PROPOSED)"
          failure={create.error}
          onCancel={onClose}
        >
          <form.AppField
            name="title"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan judul ADR" }
                  : undefined,
            }}
          >
            {(field) => <field.Text label="Judul Keputusan ADR" />}
          </form.AppField>
          {supersedeChoices.length > 0 && (
            <form.AppField name="supersedesAdrId">
              {(field) => (
                <field.Select
                  label="Menggantikan ADR Lama (Opsional — Memicu Refactor Backlog)"
                  placeholder="Keputusan baru (tidak menggantikan ADR lama)"
                  options={supersedeChoices}
                />
              )}
            </form.AppField>
          )}
          <form.AppField
            name="contextMd"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan konteks masalah" }
                  : undefined,
            }}
          >
            {(field) => <field.LongText label="Konteks & Masalah" />}
          </form.AppField>
          <div className="two-col">
            <form.AppField
              name="optionA"
              validators={{
                onDynamic: ({ value }) =>
                  value.trim().length === 0
                    ? { message: "Masukkan minimal 2 opsi perbandingan" }
                    : undefined,
              }}
            >
              {(field) => <field.Text label="Ringkasan Opsi A (Ditolak)" />}
            </form.AppField>
            <form.AppField
              name="optionB"
              validators={{
                onDynamic: ({ value }) =>
                  value.trim().length === 0
                    ? { message: "Masukkan ringkasan opsi terpilih" }
                    : undefined,
              }}
            >
              {(field) => <field.Text label="Ringkasan Opsi B (Dipilih)" />}
            </form.AppField>
          </div>
          <form.AppField
            name="decisionMd"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan keputusan teknis" }
                  : undefined,
            }}
          >
            {(field) => <field.LongText label="Keputusan & Invariant" />}
          </form.AppField>
          <form.AppField
            name="consequencesMd"
            validators={{
              onDynamic: ({ value }) =>
                value.trim().length === 0
                  ? { message: "Masukkan konsekuensi & trade-off" }
                  : undefined,
            }}
          >
            {(field) => <field.LongText label="Konsekuensi & Dampak" />}
          </form.AppField>
        </form.Frame>
      </form.AppForm>
    </Dialog>
  );
}

function BlastRadiusPreview({
  projectId,
  item,
}: {
  projectId: string;
  item: ADR;
}) {
  const { api } = useServices();
  const query = useQuery(
    queryFor(api, endpoints.projects.previewImpact, {
      params: { id: projectId, adrId: item.id },
    }),
  );

  return (
    <QueryView query={query} loading="Menghitung blast radius perubahan ADR...">
      {({ data }) => (
        <div className="banner-warn">
          <div className="stack-xs">
            <div className="row-tight">
              <AlertIcon size={14} />
              <span className="mono">
                {`Pratinjau Dampak: ${data.newAdrCode} menggantikan ${data.oldAdrCode}`}
              </span>
            </div>
            <p>
              {`Akan menerbitkan ${data.refactorToSpawn} tiket REFACTOR langsung ke BACKLOG dan menahan ${data.wipToBlock} tiket IN_PROGRESS.`}
            </p>
            {data.touchedFiles.length > 0 && (
              <p className="mono">{`File terdampak: ${data.touchedFiles.join(", ")}`}</p>
            )}
          </div>
        </div>
      )}
    </QueryView>
  );
}

export function AdrSpecPanel({ workbench }: { workbench: ProjectWorkbench }) {
  const { notices } = useServices();
  const canMutate = workbench.viewerRole !== "VIEWER";
  const [editingDoc, setEditingDoc] = useState<SpecDocument | null>(null);
  const [creatingAdr, setCreatingAdr] = useState(false);
  const [selectedSlug, setSelectedSlug] = useState<string>(
    workbench.documents[0]?.slug ?? "",
  );
  const acceptAdr = useAction(endpoints.projects.acceptAdr);
  const addReq = useAction(endpoints.projects.upsertRequirement);

  const acceptedAdrs = workbench.adrs.filter(
    (item) => item.status === "ACCEPTED",
  );
  const proposedCount = workbench.adrs.filter(
    (item) => item.status === "PROPOSED" || item.status === "DRAFT",
  ).length;
  const activeDoc =
    workbench.documents.find((doc) => doc.slug === selectedSlug) ??
    workbench.documents[0] ??
    null;

  const reqForm = useAppForm({
    defaultValues: {
      code: "FR-AUTH-001",
      title: "",
      priority: "P0",
      gherkinAc: "",
    },
    validationLogic: validation,
    onSubmit: ({ value }) =>
      settled(
        addReq.mutateAsync(
          {
            params: { id: workbench.project.id },
            body: {
              code: value.code.trim().toUpperCase(),
              title: value.title.trim(),
              priority:
                value.priority === "P1" || value.priority === "P2"
                  ? value.priority
                  : "P0",
              gherkinAc: value.gherkinAc.trim(),
            },
          },
          {
            onSuccess: (reply) => {
              notices.success(`Disimpan ${reply.data.code}.`);
            },
          },
        ),
      ),
  });

  function handleAccept(item: ADR): void {
    acceptAdr.mutate(
      {
        params: { id: workbench.project.id, adrId: item.id },
        body: { idempotencyKey: `ui-accept-${item.id}-${item.version}` },
      },
      {
        onSuccess: (reply) => {
          const spawned = reply.data.spawnedTaskCodes.length;
          notices.success(
            spawned > 0
              ? `${reply.data.adr.code} ACCEPTED. ${spawned} tiket REFACTOR diterbitkan ke BACKLOG.`
              : `${reply.data.adr.code} ACCEPTED.`,
          );
        },
        onError: (err) => {
          notices.danger(describeError(err));
        },
      },
    );
  }

  return (
    <section className="stack" aria-label="Living Spec dan ADR">
      <div className="metrics-grid">
        <StatTile
          label="Dokumen Hulu"
          value={workbench.documents.length}
          meta="Living PRD, SRS & Overview"
        />
        <StatTile
          label="Node Requirement"
          value={workbench.requirements.length}
          meta="Terhubung ke RTM & kartu"
        />
        <StatTile
          label="ADR Aktif (ACCEPTED)"
          value={acceptedAdrs.length}
          meta="Disuntikkan ke kapsul MCP"
          tone="accent"
        />
        <StatTile
          label="Menunggu Persetujuan"
          value={proposedCount}
          meta="PROPOSED / DRAFT"
          tone={proposedCount > 0 ? "warn" : "neutral"}
        />
      </div>

      <div className="two-col">
        <div className="stack">
          <SurfaceCard
            title="Dokumen Hulu (Living PRD & SRS)"
            description="Pilih dokumen untuk membaca revisi terbaru atau perbarui isi Markdown berversi."
            actions={
              activeDoc !== null && canMutate ? (
                <Button
                  variant="quiet"
                  size="sm"
                  onClick={() => {
                    setEditingDoc(activeDoc);
                  }}
                >
                  {`Edit ${activeDoc.docType}`}
                </Button>
              ) : undefined
            }
          >
            {workbench.documents.length === 0 ? (
              <p className="quiet">Belum ada dokumen PRD/SRS terdaftar.</p>
            ) : (
              <div className="stack-sm">
                <div
                  className="row-tight"
                  role="region"
                  aria-label="Pilih Dokumen"
                >
                  {workbench.documents.map((doc) => (
                    <Button
                      key={doc.id}
                      size="xs"
                      variant="quiet"
                      active={activeDoc?.id === doc.id}
                      onClick={() => {
                        setSelectedSlug(doc.slug);
                      }}
                    >
                      {`${doc.docType} · v${doc.currentVersion}`}
                    </Button>
                  ))}
                </div>
                {activeDoc !== null && (
                  <article className="sub-card">
                    <div className="kanban-col-header">
                      <h3>{activeDoc.title}</h3>
                      <Badge tone="accent">{`${activeDoc.docType} · v${activeDoc.currentVersion}`}</Badge>
                    </div>
                    <pre className="code-box doc-preview-box">
                      {activeDoc.contentMd}
                    </pre>
                  </article>
                )}
              </div>
            )}
          </SurfaceCard>

          <SurfaceCard
            title={`Node Kebutuhan SRS (${workbench.requirements.length})`}
            description="Kebutuhan terstruktur FR-* dengan kriteria Gherkin yang memetakan cakupan RTM."
          >
            {workbench.requirements.length > 0 && (
              <div className="stack-sm">
                {workbench.requirements.map((req) => (
                  <article key={req.id} className="sub-card">
                    <div className="kanban-col-header">
                      <span className="mono">{req.code}</span>
                      <div className="row-tight">
                        <Badge tone={priorityTone(req.priority)}>
                          {req.priority}
                        </Badge>
                        <Badge>{`v${req.version}`}</Badge>
                      </div>
                    </div>
                    <h3>{req.title}</h3>
                  </article>
                ))}
              </div>
            )}

            {canMutate && (
              <details
                className="kanban-archive"
                open={workbench.requirements.length === 0}
              >
                <summary className="kanban-archive-summary">
                  <span>Tambah Node Kebutuhan SRS (FR-*)</span>
                  <span className="mono quiet">Form FR-*</span>
                </summary>
                <div style={{ marginTop: "0.75rem" }}>
                  <reqForm.AppForm>
                    <reqForm.Frame
                      submit="Simpan Node FR"
                      failure={addReq.error}
                    >
                      <div className="two-col">
                        <reqForm.AppField name="code">
                          {(field) => (
                            <field.Text
                              label="Kode FR"
                              hint="Format wajib: FR-MOD-001"
                            />
                          )}
                        </reqForm.AppField>
                        <reqForm.AppField name="priority">
                          {(field) => (
                            <field.Select
                              label="Prioritas"
                              placeholder="Pilih prioritas"
                              options={[
                                { id: "P0", name: "P0 (Must-Have)" },
                                { id: "P1", name: "P1 (Should-Have)" },
                                { id: "P2", name: "P2 (Nice-to-Have)" },
                              ]}
                            />
                          )}
                        </reqForm.AppField>
                      </div>
                      <reqForm.AppField
                        name="title"
                        validators={{
                          onDynamic: ({ value }) =>
                            value.trim().length === 0
                              ? { message: "Masukkan judul kebutuhan" }
                              : undefined,
                        }}
                      >
                        {(field) => <field.Text label="Judul Kebutuhan" />}
                      </reqForm.AppField>
                      <reqForm.AppField
                        name="gherkinAc"
                        validators={{
                          onDynamic: ({ value }) =>
                            value.trim().length === 0
                              ? { message: "Masukkan Given/When/Then Gherkin" }
                              : undefined,
                        }}
                      >
                        {(field) => (
                          <field.LongText label="Kriteria Penerimaan Gherkin" />
                        )}
                      </reqForm.AppField>
                    </reqForm.Frame>
                  </reqForm.AppForm>
                </div>
              </details>
            )}
          </SurfaceCard>
        </div>

        <SurfaceCard
          title="Keputusan Arsitektur (ADR) & Blast Radius"
          description="ADR berstatus ACCEPTED disuntikkan ke kapsul MCP; ADR pengganti otomatis menerbitkan tiket REFACTOR."
          actions={
            canMutate ? (
              <Button
                size="sm"
                onClick={() => {
                  setCreatingAdr(true);
                }}
              >
                <PlusIcon size={14} />
                Ajukan ADR Baru
              </Button>
            ) : undefined
          }
        >
          {workbench.adrs.length === 0 ? (
            <EmptyState
              icon={<DocIcon size={18} />}
              title="Belum ada ADR terdaftar"
              description="Ajukan keputusan arsitektur pertama agar AI agent selalu patuh pada invariant teknis proyek."
              action={
                canMutate ? (
                  <Button
                    size="sm"
                    onClick={() => {
                      setCreatingAdr(true);
                    }}
                  >
                    <PlusIcon size={14} />
                    Ajukan ADR Pertama
                  </Button>
                ) : undefined
              }
            />
          ) : (
            <div className="stack-sm">
              {workbench.adrs.map((item) => (
                <article key={item.id} className="sub-card">
                  <div className="kanban-col-header">
                    <span className="mono quiet">{`${item.code} · v${item.version}`}</span>
                    <Badge tone={adrStatusTone(item.status)}>
                      {item.status}
                    </Badge>
                  </div>
                  <h3>{item.title}</h3>
                  <p className="quiet">{item.decisionMd}</p>
                  {item.status !== "ACCEPTED" &&
                    item.status !== "SUPERSEDED" &&
                    item.supersedesAdrId.length > 0 && (
                      <BlastRadiusPreview
                        projectId={workbench.project.id}
                        item={item}
                      />
                    )}
                  {canMutate &&
                    (item.status === "PROPOSED" || item.status === "DRAFT") && (
                      <div className="row-tight">
                        <Button
                          size="sm"
                          disabled={acceptAdr.isPending}
                          onClick={() => {
                            handleAccept(item);
                          }}
                        >
                          {item.supersedesAdrId.length > 0
                            ? "Setujui & Terbitkan Refactor"
                            : "Setujui ADR (ACCEPT)"}
                        </Button>
                      </div>
                    )}
                </article>
              ))}
            </div>
          )}
        </SurfaceCard>
      </div>

      {editingDoc !== null && (
        <EditDocumentDialog
          projectId={workbench.project.id}
          doc={editingDoc}
          onClose={() => {
            setEditingDoc(null);
          }}
        />
      )}

      {creatingAdr && (
        <CreateAdrDialog
          projectId={workbench.project.id}
          acceptedAdrs={acceptedAdrs}
          onClose={() => {
            setCreatingAdr(false);
          }}
        />
      )}
    </section>
  );
}
