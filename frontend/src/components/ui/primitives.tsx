import type { ReactNode } from "react";

type BadgeTone = "neutral" | "accent" | "warn" | "danger" | "success";

interface BadgeProps {
  tone?: BadgeTone;
  mono?: boolean;
  title?: string | undefined;
  children: ReactNode;
}

export function Badge({
  tone = "neutral",
  mono = true,
  title,
  children,
}: BadgeProps) {
  const cls = ["ui-badge", `ui-badge-${tone}`, mono ? "ui-badge-mono" : ""]
    .filter((token) => token.length > 0)
    .join(" ");
  return (
    <span className={cls} title={title}>
      {children}
    </span>
  );
}

interface SurfaceCardProps {
  title?: string | undefined;
  description?: string | undefined;
  actions?: ReactNode | undefined;
  ariaLabel?: string | undefined;
  children: ReactNode;
}

export function SurfaceCard({
  title,
  description,
  actions,
  ariaLabel,
  children,
}: SurfaceCardProps) {
  return (
    <section className="panel stack" aria-label={ariaLabel}>
      {(title !== undefined || actions !== undefined) && (
        <div className="section-card-head">
          <div className="stack-xs">
            {title !== undefined && <h2>{title}</h2>}
            {description !== undefined && (
              <p className="quiet">{description}</p>
            )}
          </div>
          {actions !== undefined && <div className="row-tight">{actions}</div>}
        </div>
      )}
      {children}
    </section>
  );
}

interface EmptyStateProps {
  icon?: ReactNode | undefined;
  title: string;
  description: string;
  action?: ReactNode | undefined;
}

export function EmptyState({
  icon,
  title,
  description,
  action,
}: EmptyStateProps) {
  return (
    <div className="panel state">
      {icon !== undefined && (
        <div className="empty-state-icon" aria-hidden="true">
          {icon}
        </div>
      )}
      <h2>{title}</h2>
      <p className="quiet empty-state-copy">{description}</p>
      {action !== undefined && <div>{action}</div>}
    </div>
  );
}

interface StatTileProps {
  label: string;
  value: string | number;
  meta: string;
  tone?: BadgeTone;
}

export function StatTile({
  label,
  value,
  meta,
  tone = "neutral",
}: StatTileProps) {
  const valueClass =
    tone === "danger"
      ? "metric-value tone-danger"
      : tone === "warn"
        ? "metric-value tone-warn"
        : tone === "accent"
          ? "metric-value tone-accent"
          : "metric-value";
  return (
    <div className="metric-card">
      <span className="quiet">{label}</span>
      <span className={valueClass}>{value}</span>
      <span className="mono quiet">{meta}</span>
    </div>
  );
}
