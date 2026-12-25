import { createFileRoute } from "@tanstack/react-router";
import { ProjectsPage } from "@/features/projects/projects-page";
import { requireAccess } from "@/features/session/require";

export const Route = createFileRoute("/_app/projects")({
  beforeLoad: requireAccess("session"),
  component: ProjectsPage,
});
