import { useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { useAction, useProfile } from "@/app/queries";
import { useServices } from "@/app/services";
import { DeleteDialog, NameDialog } from "@/components/item-dialogs";
import { QueryView } from "@/components/query-view";
import { Button } from "@/components/ui/button";
import { columnsFor, DataTable } from "@/components/ui/data-table";
import { PlusIcon } from "@/components/ui/icons";
import { Badge } from "@/components/ui/primitives";
import { endpoints, PERMISSIONS } from "@/core/api/endpoints";
import { listAll } from "@/core/api/queries";
import { roleName, type Role } from "@/core/api/schemas";
import { can } from "@/core/navigation";
import { GrantsDialog } from "./grants-dialog";

type Open =
  | { readonly kind: "none" | "new" }
  | { readonly kind: "rename" | "grants" | "delete"; readonly role: Role };

const column = columnsFor<Role>();

export function RolesPage() {
  const { api } = useServices();
  const profile = useProfile();
  const [open, setOpen] = useState<Open>({ kind: "none" });
  const roles = useQuery(listAll(api, endpoints.roles.list));
  const create = useAction(endpoints.roles.create);
  const rename = useAction(endpoints.roles.rename);
  const remove = useAction(endpoints.roles.remove);
  // The permission list has its own permission.
  const canGrant = can(profile, PERMISSIONS.permissions);
  const columns = useMemo(() => roleColumns(canGrant, setOpen), [canGrant]);

  const close = () => {
    for (const action of [create, rename, remove]) {
      action.reset();
    }
    setOpen({ kind: "none" });
  };

  return (
    <div className="page-container stack">
      <header className="page-header">
        <div className="stack-sm">
          <h1>Roles</h1>
          <p className="quiet">Atur peran sistem dan izin terkait.</p>
        </div>
        <Button
          size="sm"
          onClick={() => {
            setOpen({ kind: "new" });
          }}
        >
          <PlusIcon size={14} />
          Add role
        </Button>
      </header>
      <QueryView query={roles} loading="Loading roles">
        {(rows) => (
          <DataTable
            caption="Roles"
            columns={columns}
            rows={rows}
            rowId={(role) => role.id}
            empty="No roles yet."
          />
        )}
      </QueryView>
      {open.kind === "new" && (
        <NameDialog
          title="Add role"
          submit="Add role"
          schema={roleName}
          failure={create.error}
          onSave={(body) => create.mutateAsync({ body })}
          onClose={close}
        />
      )}
      {open.kind === "rename" && (
        <NameDialog
          title={`Rename ${open.role.name}`}
          submit="Save"
          schema={roleName}
          initial={open.role.name}
          failure={rename.error}
          onSave={(body) =>
            rename.mutateAsync({ params: { id: open.role.id }, body })
          }
          onClose={close}
        />
      )}
      {open.kind === "grants" && (
        <GrantsDialog role={open.role} onClose={close} />
      )}
      {open.kind === "delete" && (
        <DeleteDialog
          title="Delete role"
          name={open.role.name}
          consequence={`Delete ${open.role.name}? A role that still has users cannot be deleted.`}
          pending={remove.isPending}
          failure={remove.error}
          onDelete={() => remove.mutateAsync({ params: { id: open.role.id } })}
          onClose={close}
        />
      )}
    </div>
  );
}

function roleColumns(canGrant: boolean, onOpen: (open: Open) => void) {
  return column.columns([
    column.accessor("name", {
      header: "Name",
      enableSorting: false,
      cell: ({ getValue }) => <Badge tone="accent">{getValue()}</Badge>,
    }),
    column.accessor((role) => grantNames(role), {
      id: "permissions",
      header: "Permissions",
      enableSorting: false,
      cell: ({ row: { original: role } }) => {
        const names = role.permissions.map((p) => p.name).sort();
        if (names.length === 0) {
          return <span className="quiet">None</span>;
        }
        return (
          <div className="row-tight">
            {names.map((name) => (
              <Badge key={name}>{name}</Badge>
            ))}
          </div>
        );
      },
    }),
    column.display({
      id: "actions",
      header: () => <span className="visually-hidden">Actions</span>,
      cell: ({ row: { original: role } }) => (
        <div className="actions">
          {canGrant && (
            <Button
              variant="quiet"
              size="sm"
              aria-label={`Permissions of ${role.name}`}
              onClick={() => {
                onOpen({ kind: "grants", role });
              }}
            >
              Permissions
            </Button>
          )}
          <Button
            variant="quiet"
            size="sm"
            aria-label={`Rename ${role.name}`}
            onClick={() => {
              onOpen({ kind: "rename", role });
            }}
          >
            Rename
          </Button>
          <Button
            variant="quiet"
            size="sm"
            aria-label={`Delete ${role.name}`}
            onClick={() => {
              onOpen({ kind: "delete", role });
            }}
          >
            Delete
          </Button>
        </div>
      ),
    }),
  ]);
}

function grantNames(role: Role): string {
  const names = role.permissions.map((permission) => permission.name).sort();
  return names.length > 0 ? names.join(", ") : "None";
}
