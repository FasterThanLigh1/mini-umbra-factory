import { EventKind } from "../../bindings/umbra-factory/internal/agent/models";
import { Phase, State } from "../../bindings/umbra-factory/internal/build/models";
import type { Status } from "../kitbash/core/status";
import type { LogLine } from "../kitbash/core/ui/log-stream";
import type { Attempt, BuildRecord, CheckResult, Goal, LogEntry } from "./api";

export interface Look {
  status: Status;
  label: string;
}

/** Round 0 is the checks before the first attempt. The others are attempts. */
export interface Round {
  number: number;
  attempt?: Attempt;
  checks: CheckResult[];
}

export function roundsOf(build: BuildRecord): Round[] {
  const attempts = (build.attempts ?? []).map((attempt) => ({
    number: attempt.number,
    attempt,
    checks: attempt.checks ?? [],
  }));
  return [{ number: 0, checks: build.baseline ?? [] }, ...attempts].reverse();
}

export function attemptLabel(attempt: number, maxAttempts: number, working: boolean): string {
  const where = attempt ? `Attempt ${attempt} of ${maxAttempts}` : "Before the first attempt";
  return `${where}: ${working ? "agent working" : "checking goals"}`;
}

export function buildLook(build: BuildRecord): Look {
  switch (build.state) {
    case State.Running:
      return {
        status: "running",
        label: attemptLabel(build.attempts?.length ?? 0, build.maxAttempts, build.phase === Phase.Working),
      };
    case State.Passed:
      return { status: "done", label: "Passed" };
    case State.Stopped:
      return { status: "failed", label: "Stopped" };
    case State.Interrupted:
      return { status: "failed", label: "Interrupted" };
    default:
      return { status: "failed", label: "Failed" };
  }
}

/** How a goal did in a round. Only the newest round of a running build has goals that are still to be checked. */
export function goalLook(build: BuildRecord, goal: Goal, round: Round, newest: boolean): Look {
  const result = round.checks.find((check) => check.goal === goal.id);
  if (result?.passed) return { status: "done", label: "Passed" };
  if (result?.timedOut) return { status: "failed", label: "Timed out" };
  if (result) return { status: "failed", label: `Failed, exit code ${result.exitCode}` };
  if (!newest || build.state !== State.Running) return { status: "idle", label: "Not checked" };
  return build.checking === goal.id ? { status: "running", label: "Checking" } : { status: "queued", label: "Waiting" };
}

export const shortCommit = (commit: string) => commit.slice(0, 7);

export const clock = (time: string) => new Date(time).toLocaleTimeString("en-GB");

export const dateAndTime = (time: string) =>
  new Date(time).toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });

export function secondsBetween(start: string, end: string): number {
  return (Date.parse(end) - Date.parse(start)) / 1000;
}

const LEVELS: Partial<Record<EventKind, LogLine["level"]>> = {
  [EventKind.Tool]: "tool",
  [EventKind.Denied]: "warn",
  [EventKind.Problem]: "fail",
};

const MAX_LINE = 2000;

/** The last entries as lines. The whole log stays on disk, but a long one would make the page slow. */
export function logLines(entries: Omit<LogEntry, "attempt">[], max = 500): LogLine[] {
  const first = Math.max(0, entries.length - max);
  return entries.slice(first).map(({ time, kind, tool, text }, i) => ({
    id: first + i,
    time: clock(time),
    level: LEVELS[kind] ?? "info",
    source: kind === EventKind.Denied ? `${tool ?? ""} denied` : tool,
    text: text.length > MAX_LINE ? `${text.slice(0, MAX_LINE)}…` : text,
  }));
}

/** The end of a check's output, where the reason of a failure usually is. */
export function lastLines(text: string, max = 300): { text: string; cut: boolean } {
  const lines = text.trimEnd().split("\n");
  const end = lines.slice(-max).join("\n").slice(-100_000);
  return { text: end, cut: end.length < text.trimEnd().length };
}
