import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { useAction } from "@/app/queries";
import { useServices } from "@/app/services";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { settled, useAppForm, validation } from "@/components/ui/form";
import { endpoints } from "@/core/api/endpoints";
import { describeError } from "@/core/api/errors";
import { queryFor } from "@/core/api/queries";
import type { ADR, ProjectWorkbench, SpecDocument } from "@/core/api/schemas";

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
    <Dialog title="Ajukan Keputusan Arsitektur (ADR)" onClose={onClose}>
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
          <div className="stack">
            <p className="mono">
              {`Pratinjau Dampak: ${data.newAdrCode} menggantikan ${data.oldAdrCode}`}
            </p>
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
  const [editingDoc, setEditingDoc] = useState<SpecDocument | null>(null);
  const [creatingAdr, setCreatingAdr] = useState(false);
  const acceptAdr = useAction(endpoints.projects.acceptAdr);
  const addReq = useAction(endpoints.projects.upsertRequirement);

  const acceptedAdrs = workbench.adrs.filter(
    (item) => item.status === "ACCEPTED",
  );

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
      <div className="two-col">
        <div className="panel stack">
          <div className="page-header">
            <h2>Dokumen Hulu (Living PRD & SRS)</h2>
          </div>
          {workbench.documents.map((doc) => (
            <article key={doc.id} className="kanban-card">
              <div className="kanban-col-header">
                <span className="mono">{`${doc.docType} · slug:${doc.slug}`}</span>
                <span className="mono">{`v${doc.currentVersion}`}</span>
              </div>
              <h2>{doc.title}</h2>
              <pre className="code-box">{doc.contentMd}</pre>
              <div className="row">
                <Button
                  variant="quiet"
                  onClick={() => {
                    setEditingDoc(doc);
                  }}
                >
                  {`Edit ${doc.docType}`}
                </Button>
              </div>
            </article>
          ))}

          <h2>Tambah Node Kebutuhan SRS (FR-*)</h2>
          <reqForm.AppForm>
            <reqForm.Frame submit="Simpan Node FR" failure={addReq.error}>
              <reqForm.AppField name="code">
                {(field) => (
                  <field.Text label="Kode FR" hint="Format wajib: FR-MOD-001" />
                )}
              </reqForm.AppField>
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

        <div className="panel stack">
          <div className="page-header">
            <h2>Keputusan Arsitektur (ADR) & Blast Radius</h2>
            <Button
              onClick={() => {
                setCreatingAdr(true);
              }}
            >
              Ajukan ADR Baru
            </Button>
          </div>
          {workbench.adrs.length === 0 ? (
            <p className="quiet">
              Belum ada ADR. Ajukan ADR pertama agar AI agent mengikuti aturan
              arsitektur terverifikasi.
            </p>
          ) : (
            workbench.adrs.map((item) => (
              <article key={item.id} className="kanban-card">
                <div className="kanban-col-header">
                  <span className="mono">{`${item.code} · v${item.version}`}</span>
                  <span className="mono">{item.status}</span>
                </div>
                <h2>{item.title}</h2>
                <p className="quiet">{item.decisionMd}</p>
                {item.status !== "ACCEPTED" &&
                  item.status !== "SUPERSEDED" &&
                  item.supersedesAdrId.length > 0 && (
                    <BlastRadiusPreview
                      projectId={workbench.project.id}
                      item={item}
                    />
                  )}
                {(item.status === "PROPOSED" || item.status === "DRAFT") && (
                  <div className="row">
                    <Button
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
            ))
          )}
        </div>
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
