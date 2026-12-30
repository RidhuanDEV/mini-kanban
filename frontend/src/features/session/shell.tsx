import { useMutation } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useEffect, useRef, useState, type ReactNode } from "react";
import { useProfile } from "@/app/queries";
import { useServices } from "@/app/services";
import { Button } from "@/components/ui/button";
import {
  BrandMark,
  CloseIcon,
  KanbanIcon,
  KeyIcon,
  LogoutIcon,
  MenuIcon,
  MoonIcon,
  PanelLeftIcon,
  PortfolioIcon,
  ShieldIcon,
  SunIcon,
  UserIcon,
  UsersIcon,
} from "@/components/ui/icons";
import { describeError } from "@/core/api/errors";
import { can, navigation, type NavigationItem } from "@/core/navigation";

function initialsFor(email: string): string {
  const local = email.split("@")[0] ?? "U";
  const parts = local.split(/[._-]+/).filter((p) => p.length > 0);
  if (parts.length >= 2) {
    return `${parts[0]?.[0] ?? ""}${parts[1]?.[0] ?? ""}`.toUpperCase();
  }
  return local.slice(0, 2).toUpperCase() || "U";
}

function navIconFor(path: string): ReactNode {
  if (path === "/projects") {
    return <KanbanIcon size={16} />;
  }
  if (path === "/portfolio") {
    return <PortfolioIcon size={16} />;
  }
  if (path === "/users") {
    return <UsersIcon size={16} />;
  }
  if (path === "/roles") {
    return <ShieldIcon size={16} />;
  }
  if (path === "/permissions") {
    return <KeyIcon size={16} />;
  }
  return <UserIcon size={16} />;
}

function readInitialDarkMode(): boolean {
  if (typeof document === "undefined") {
    return false;
  }
  const explicit = document.documentElement.dataset.theme;
  if (explicit === "dark") {
    return true;
  }
  if (explicit === "light") {
    return false;
  }
  if (
    typeof window !== "undefined" &&
    typeof window.matchMedia === "function"
  ) {
    return window.matchMedia("(prefers-color-scheme: dark)").matches;
  }
  return false;
}

function NavGroup({
  title,
  items,
  onNavigate,
}: {
  title: string;
  items: readonly NavigationItem[];
  onNavigate: () => void;
}) {
  if (items.length === 0) {
    return null;
  }
  return (
    <div className="nav-group">
      <span className="nav-group-label">{title}</span>
      {items.map((item) => (
        <Link
          key={item.path}
          to={item.path}
          className="nav-link"
          title={item.label}
          aria-label={item.label}
          activeOptions={{ exact: true, includeSearch: false }}
          onClick={onNavigate}
        >
          {navIconFor(item.path)}
          <span className="nav-link-text">{item.label}</span>
        </Link>
      ))}
    </div>
  );
}

export function Shell({ children }: { children: ReactNode }) {
  const { api, notices } = useServices();
  const profile = useProfile();
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [isDark, setIsDark] = useState<boolean>(() => readInitialDarkMode());
  const mobileTriggerRef = useRef<HTMLButtonElement>(null);

  const logout = useMutation({
    mutationFn: () => api.logout(),
    onError: (error) => {
      notices.danger(describeError(error));
    },
  });

  useEffect(() => {
    if (!mobileOpen) {
      return;
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        setMobileOpen(false);
        mobileTriggerRef.current?.focus();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => {
      window.removeEventListener("keydown", onKeyDown);
    };
  }, [mobileOpen]);

  function toggleTheme(): void {
    const nextDark = !isDark;
    setIsDark(nextDark);
    document.documentElement.dataset.theme = nextDark ? "dark" : "light";
  }

  const allowed = navigation.filter((item) => can(profile, item.access));
  const workspaceItems = allowed.filter(
    (item) => item.path === "/projects" || item.path === "/portfolio",
  );
  const adminItems = allowed.filter(
    (item) => item.path !== "/projects" && item.path !== "/portfolio",
  );

  return (
    <div className={collapsed ? "shell shell-collapsed" : "shell"}>
      <a className="skip" href="#content">
        Skip to content
      </a>
      <header className="sidebar">
        <div className="brand-row">
          <Link to="/projects" className="brand-identity" title="Mini Kanban">
            <BrandMark size={22} />
            <span className="brand">Mini Kanban</span>
          </Link>
          <Button
            variant="icon"
            size="sm"
            className="sidebar-desktop-collapse"
            aria-expanded={!collapsed}
            aria-label={collapsed ? "Lebarkan sidebar" : "Ciutkan sidebar"}
            title={collapsed ? "Lebarkan sidebar" : "Ciutkan sidebar"}
            onClick={() => {
              setCollapsed((prev) => !prev);
            }}
          >
            <PanelLeftIcon size={15} />
          </Button>
          <Button
            ref={mobileTriggerRef}
            variant="quiet"
            size="sm"
            className="sidebar-mobile-trigger"
            aria-expanded={mobileOpen}
            aria-controls="mobile-nav-drawer"
            onClick={() => {
              setMobileOpen((prev) => !prev);
            }}
          >
            {mobileOpen ? <CloseIcon size={14} /> : <MenuIcon size={14} />}
            <span>{mobileOpen ? "Tutup" : "Menu"}</span>
          </Button>
        </div>

        <div
          id="mobile-nav-drawer"
          className={mobileOpen ? "sidebar-body is-open" : "sidebar-body"}
        >
          <nav className="stack-sm" aria-label="Main">
            <NavGroup
              title="Workspace"
              items={workspaceItems}
              onNavigate={() => {
                setMobileOpen(false);
              }}
            />
            <NavGroup
              title="Administrasi"
              items={adminItems}
              onNavigate={() => {
                setMobileOpen(false);
              }}
            />
          </nav>

          <div className="account">
            <div className="account-user" title={profile.email}>
              <span className="avatar-badge" aria-hidden="true">
                {initialsFor(profile.email)}
              </span>
              <span className="account-email">{profile.email}</span>
            </div>
            <div className="account-actions">
              <Button
                variant="ghost"
                size="sm"
                aria-label={
                  isDark ? "Beralih ke tema terang" : "Beralih ke tema gelap"
                }
                title={isDark ? "Tema terang" : "Tema gelap"}
                onClick={toggleTheme}
              >
                {isDark ? <SunIcon size={14} /> : <MoonIcon size={14} />}
                <span className="account-btn-text">
                  {isDark ? "Terang" : "Gelap"}
                </span>
              </Button>
              <Button
                variant="quiet"
                size="sm"
                disabled={logout.isPending}
                aria-label="Sign out"
                title="Sign out"
                onClick={() => {
                  logout.mutate();
                }}
              >
                <LogoutIcon size={14} />
                <span className="account-btn-text">Sign out</span>
              </Button>
            </div>
          </div>
        </div>
      </header>

      <main id="content" className="content" tabIndex={-1}>
        {children}
      </main>
    </div>
  );
}
