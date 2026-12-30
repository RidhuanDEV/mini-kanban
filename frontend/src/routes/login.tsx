import { createFileRoute, Link, redirect } from "@tanstack/react-router";
import { z } from "zod";
import { BrandMark } from "@/components/ui/icons";
import { safeRedirect } from "@/core/navigation";
import { LoginForm } from "@/features/session/login-form";

export const Route = createFileRoute("/login")({
  validateSearch: z.object({
    redirect: z.string().transform(safeRedirect).optional().catch(undefined),
  }),
  beforeLoad: async ({ context, search }) => {
    // A failed check must not block signing in again.
    const isSignedIn = await context.api.restore().catch(() => false);
    if (isSignedIn) {
      throw redirect({ href: search.redirect ?? "/" });
    }
  },
  component: LoginPage,
});

function LoginPage() {
  const { redirect: target } = Route.useSearch();
  const navigate = Route.useNavigate();
  return (
    <main className="centered">
      <div className="auth-shell">
        <div className="stack-sm">
          <div className="auth-brand">
            <BrandMark size={24} />
            <span className="brand">Mini Kanban</span>
          </div>
          <h1>Sign in</h1>
          <p className="quiet">
            Masuk untuk mengelola Living PRD/SRS, ADR, dan papan Kanban MCP.
          </p>
        </div>
        <LoginForm onDone={() => navigate({ href: target ?? "/" })} />
        <p className="auth-footer">
          No account yet? <Link to="/register">Create an account</Link>
        </p>
      </div>
    </main>
  );
}
