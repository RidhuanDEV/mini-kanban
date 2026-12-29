import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useServices } from "@/app/services";
import { endpoints } from "@/core/api/endpoints";

export type LiveStatus = "connecting" | "live" | "reconnecting" | "idle";

interface ParsedFrame {
  id: string;
  event: string;
  data: string;
}

function parseSseChunk(block: string): ParsedFrame | null {
  const lines = block.split(/\r?\n/);
  let id = "";
  let event = "message";
  const dataLines: string[] = [];

  for (const line of lines) {
    if (line.length === 0 || line.startsWith(":")) {
      continue;
    }
    if (line.startsWith("id:")) {
      id = line.slice(3).trim();
    } else if (line.startsWith("event:")) {
      event = line.slice(6).trim();
    } else if (line.startsWith("data:")) {
      dataLines.push(line.slice(5).trim());
    }
  }

  if (dataLines.length === 0) {
    return null;
  }
  return { id, event, data: dataLines.join("\n") };
}

function backoffDelay(attempt: number): number {
  const base = Math.min(30_000, 1_000 * 2 ** Math.min(attempt, 5));
  const jitter = Math.floor(Math.random() * 400);
  return base + jitter;
}

export interface LiveEventsState {
  readonly status: LiveStatus;
  readonly pendingWhilePaused: boolean;
}

export function useProjectEvents(
  projectId: string,
  paused = false,
): LiveEventsState {
  const { api } = useServices();
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<LiveStatus>("connecting");
  const [pendingWhilePaused, setPendingWhilePaused] = useState(false);
  const pausedRef = useRef<boolean>(paused);
  const pendingRef = useRef<boolean>(false);
  const lastIdRef = useRef<string>("");
  const lastSeqRef = useRef<number>(0);
  const mountedRef = useRef<boolean>(false);

  useEffect(() => {
    pausedRef.current = paused;
    if (!paused && pendingRef.current) {
      pendingRef.current = false;
      setPendingWhilePaused(false);
      void queryClient.invalidateQueries({ queryKey: ["projects"] });
      void queryClient.invalidateQueries({ queryKey: ["comments"] });
    }
  }, [paused, queryClient]);

  useEffect(() => {
    mountedRef.current = true;
    let attempt = 0;
    let timer: ReturnType<typeof setTimeout> | null = null;
    let controller = new AbortController();

    lastIdRef.current = "";
    lastSeqRef.current = 0;
    pendingRef.current = false;

    const isMounted = (): boolean => mountedRef.current;

    function scheduleRetry(): void {
      if (!isMounted()) {
        return;
      }
      setStatus("reconnecting");
      const delay = backoffDelay(attempt);
      attempt += 1;
      timer = setTimeout(() => {
        void connect();
      }, delay);
    }

    function handleFrame(frame: ParsedFrame): void {
      if (frame.id.length > 0) {
        const parsedSeq = Number.parseInt(frame.id, 10);
        if (Number.isFinite(parsedSeq) && parsedSeq <= lastSeqRef.current) {
          return;
        }
        if (Number.isFinite(parsedSeq)) {
          lastSeqRef.current = parsedSeq;
        }
        lastIdRef.current = frame.id;
      }
      if (
        frame.event !== "project_update" &&
        frame.event !== "snapshot_required"
      ) {
        return;
      }
      if (pausedRef.current) {
        pendingRef.current = true;
        setPendingWhilePaused(true);
        return;
      }
      void queryClient.invalidateQueries({ queryKey: ["projects"] });
      void queryClient.invalidateQueries({ queryKey: ["comments"] });
    }

    async function readStream(body: ReadableStream<Uint8Array>): Promise<void> {
      const reader = body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";

      for (;;) {
        const chunk = await reader.read();
        if (chunk.done || !isMounted()) {
          return;
        }
        buffer += decoder.decode(chunk.value, { stream: true });
        const parts = buffer.split(/\r?\n\r?\n/);
        buffer = parts.pop() ?? "";
        for (const block of parts) {
          const frame = parseSseChunk(block);
          if (frame !== null) {
            handleFrame(frame);
          }
        }
      }
    }

    async function connect(): Promise<void> {
      if (!isMounted()) {
        return;
      }
      controller = new AbortController();
      setStatus(attempt === 0 ? "connecting" : "reconnecting");
      try {
        const response = await api.stream(
          endpoints.projects.events,
          { id: projectId },
          controller.signal,
          lastIdRef.current,
        );
        if (!isMounted()) {
          return;
        }
        if (!response.ok || response.body === null) {
          setStatus("idle");
          return;
        }
        attempt = 0;
        setStatus("live");
        await readStream(response.body);
        if (isMounted()) {
          scheduleRetry();
        }
      } catch {
        if (!isMounted() || controller.signal.aborted) {
          return;
        }
        scheduleRetry();
      }
    }

    void connect();

    return () => {
      mountedRef.current = false;
      controller.abort();
      if (timer !== null) {
        clearTimeout(timer);
      }
    };
  }, [api, projectId, queryClient]);

  return { status, pendingWhilePaused };
}
