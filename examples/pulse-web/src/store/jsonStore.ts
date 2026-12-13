import { existsSync } from "node:fs";
import type { BoardState } from "../types.ts";

export function getDataFilePath(): string {
  return process.env.PULSE_DATA_FILE || "./pulse-data.json";
}

const DEFAULT_STATE: BoardState = {
  incidents: [
    {
      id: "inc-1001",
      title: "Elevated API latency in eu-west",
      description: "p99 response time crossed 1200ms after deploy #412.",
      severity: "high",
      status: "investigating",
      assignee: "alex",
      createdAt: "2026-03-10T09:00:00.000Z",
      updatedAt: "2026-03-10T09:15:00.000Z",
      slaDeadline: "2026-03-10T13:00:00.000Z",
    },
    {
      id: "inc-1002",
      title: "Webhook retry queue backlog",
      description: "Delayed partner notifications for billing events.",
      severity: "medium",
      status: "open",
      assignee: "sam",
      createdAt: "2026-03-10T10:30:00.000Z",
      updatedAt: "2026-03-10T10:30:00.000Z",
      slaDeadline: "2026-03-11T10:30:00.000Z",
    },
  ],
  audit: [],
};

// No write serialization or file locking: concurrent read-modify-write loses updates.
export async function readState(): Promise<BoardState> {
  const path = getDataFilePath();
  if (!existsSync(path)) {
    const initial = structuredClone(DEFAULT_STATE);
    await writeState(initial);
    return initial;
  }
  const text = await Bun.file(path).text();
  return JSON.parse(text) as BoardState;
}

export async function writeState(state: BoardState): Promise<void> {
  const path = getDataFilePath();
  await Bun.write(path, JSON.stringify(state, null, 2));
}
