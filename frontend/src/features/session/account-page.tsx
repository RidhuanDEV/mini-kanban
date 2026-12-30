import { useProfile } from "@/app/queries";
import { Badge, SurfaceCard } from "@/components/ui/primitives";

export function AccountPage() {
  const profile = useProfile();
  const grants = [...profile.permissions].sort();
  return (
    <div className="page-container stack">
      <header className="page-header">
        <div className="stack-xs">
          <h1>Your account</h1>
          <p className="quiet">
            Identitas sesi aktif dan daftar hak akses sistem Anda.
          </p>
        </div>
      </header>
      <SurfaceCard title="Profil & Hak Akses">
        <dl className="facts">
          <div>
            <dt>Email</dt>
            <dd className="mono">{profile.email}</dd>
          </div>
          <div>
            <dt>Permissions</dt>
            <dd>
              {grants.length > 0 ? (
                <div className="row-tight">
                  {grants.map((grant) => (
                    <Badge key={grant} tone="accent">
                      {grant}
                    </Badge>
                  ))}
                </div>
              ) : (
                "None"
              )}
            </dd>
          </div>
        </dl>
      </SurfaceCard>
    </div>
  );
}
