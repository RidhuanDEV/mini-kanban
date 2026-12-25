import { ApiClient } from "../api/client";
import { Session } from "../session";

export const ID = "11111111-1111-4111-8111-111111111111";
export const ME = {
  id: ID,
  email: "admin@example.test",
  roleId: ID,
  permissions: ["manage_users", "manage_roles", "manage_permissions"],
};

export interface Call {
  readonly method: string;
  readonly url: string;
  readonly body: unknown;
  readonly form: FormData | undefined;
  readonly headers: Headers;
  readonly signal: AbortSignal | null | undefined;
}
type Handler = (call: Call) => Response | Promise<Response>;

export function ok(data: unknown, meta?: object): Response {
  return Response.json({ success: true, data, meta });
}

export function refused(status: number, message: string): Response {
  return Response.json({ success: false, message }, { status });
}

/** A backend in memory. `routes` maps "METHOD /path" to a handler. */
export function fakeBackend(routes: Record<string, Handler>) {
  const calls: Call[] = [];
  const session = new Session();
  const api = new ApiClient(session, async (url, init) => {
    const text = typeof init.body === "string" ? init.body : "null";
    const body: unknown = JSON.parse(text);
    const call: Call = {
      method: init.method ?? "GET",
      url,
      body,
      form: init.body instanceof FormData ? init.body : undefined,
      headers: new Headers(init.headers),
      signal: init.signal,
    };
    calls.push(call);
    const [path] = url.split("?");
    const handler = routes[`${call.method} ${path ?? ""}`];
    return handler ? handler(call) : refused(404, "Resource not found");
  });
  return { api, session, calls };
}
