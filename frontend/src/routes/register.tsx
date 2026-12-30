import { createFileRoute, Link } from "@tanstack/react-router";
import { BrandMark } from "@/components/ui/icons";
import { RegisterForm } from "@/features/session/register-form";

export const Route = createFileRoute("/register")({ component: RegisterPage });

function RegisterPage() {
  const navigate = Route.useNavigate();
  return (
    <main className="centered">
      <div className="auth-shell">
        <div className="stack-sm">
          <div className="auth-brand">
            <BrandMark size={24} />
            <span className="brand">Mini Kanban</span>
          </div>
          <h1>Create an account</h1>
          <p className="quiet">
            Buat akun untuk berkolaborasi lintas proyek dan AI agent MCP.
          </p>
        </div>
        <RegisterForm onDone={() => navigate({ to: "/" })} />
        <p className="auth-footer">
          Already registered? <Link to="/login">Sign in</Link>
        </p>
      </div>
    </main>
  );
}
