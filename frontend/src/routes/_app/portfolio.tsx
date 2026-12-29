import { createFileRoute } from "@tanstack/react-router";
import { PortfolioPage } from "@/features/projects/portfolio-page";
import { requireAccess } from "@/features/session/require";

export const Route = createFileRoute("/_app/portfolio")({
  beforeLoad: requireAccess("session"),
  component: PortfolioPage,
});
