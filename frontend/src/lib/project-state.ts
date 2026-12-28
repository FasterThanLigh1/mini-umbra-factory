import { End, State } from "../../bindings/umbra-factory/internal/overview/models";
import type { FactoryFloorProps, FloorItem, FloorStation } from "../kitbash/core/iso/factory-floor";
import type { Status } from "../kitbash/core/status";
import type { ProjectStatus } from "./api";
import { attemptLabel } from "./build";

export type Station = "Spec" | "Build" | "Test" | "Approval" | "Deploy";

/** A tab that belongs to a state of the project, where the user can act on it. */
export type StepTab = "spec" | "build" | "deploy" | "chat";

export interface Place {
  /** Not set when the project cannot be on the floor. */
  station?: Station;
  status: Status;
  label: string;
  tab: StepTab;
}

const PLACES: Record<Exclude<State, State.$zero>, Place> = {
  [State.Missing]: { status: "blocked", label: "Folder missing", tab: "spec" },
  [State.Unreadable]: { status: "failed", label: "Cannot be read", tab: "spec" },
  [State.Drafting]: { station: "Spec", status: "idle", label: "No valid spec yet", tab: "spec" },
  [State.Replying]: { station: "Spec", status: "running", label: "Agent replying", tab: "spec" },
  [State.Reviewing]: { station: "Spec", status: "blocked", label: "Waiting for your approval", tab: "spec" },
  [State.Ready]: { station: "Build", status: "queued", label: "Approved, not built yet", tab: "build" },
  [State.Working]: { station: "Build", status: "running", label: "Agent working", tab: "build" },
  [State.Checking]: { station: "Build", status: "running", label: "Checking goals", tab: "build" },
  [State.BuildFailed]: { station: "Test", status: "failed", label: "Build failed", tab: "build" },
  [State.Passed]: { station: "Approval", status: "blocked", label: "Waiting for your approval", tab: "deploy" },
  [State.Deploying]: { station: "Deploy", status: "running", label: "Deploying", tab: "deploy" },
  [State.DeployFailed]: { station: "Deploy", status: "failed", label: "Deploy failed", tab: "deploy" },
  [State.Deployed]: { station: "Deploy", status: "done", label: "Finished, not verified", tab: "deploy" },
};

/** Where a project is now. A reply in the general chat shows at the station where the project already is. */
export function placeOf(status: ProjectStatus): Place {
  const step = stepOf(status);
  return status.answering ? { ...step, status: "running", label: "Agent answering in the chat", tab: "chat" } : step;
}

/** The only place that maps the state of a project to a station, a status, words and a tab. */
export function stepOf({ state, attempt, maxAttempts, end }: ProjectStatus): Place {
  const place = PLACES[state === State.$zero ? State.Unreadable : state];
  switch (state) {
    case State.Working:
    case State.Checking:
      return { ...place, label: attemptLabel(attempt, maxAttempts, state === State.Working) };
    case State.BuildFailed:
      return { ...place, label: `Build ${end}` };
    case State.DeployFailed:
      return { ...place, label: `Deploy ${end}` };
    default:
      return place;
  }
}

/** The place as one line of text. */
export function placeText(status: ProjectStatus): string {
  const { station, label } = placeOf(status);
  return station ? `${station} · ${label}` : label;
}

const STATIONS: { name: Station; variant: FloorStation["variant"] }[] = [
  { name: "Spec", variant: "machine" },
  { name: "Build", variant: "press" },
  { name: "Test", variant: "scanner" },
  { name: "Approval", variant: "gate" },
  { name: "Deploy", variant: "dock" },
];

/** What a station shows when its projects differ: the first of these that one of them has. */
const STRONGEST: Status[] = ["running", "failed", "blocked", "queued", "done", "idle"];

const WITH_AGENT = [State.Replying, State.Working, State.Deploying];

/** Folder names have no slash, so a project can never have the id of a station. */
const stationId = (name: Station) => `/${name}`;

export interface Floor {
  stations: FloorStation[];
  items: FloorItem[];
  rework: NonNullable<FactoryFloorProps["rework"]>;
  /** The projects by item id. */
  projects: Map<string, ProjectStatus>;
}

export function floorOf(statuses: ProjectStatus[]): Floor {
  const placed = statuses.flatMap((status) => {
    const { station, status: lamp } = placeOf(status);
    if (!station) return [];
    const { name, path } = status.project;
    // The id is what a screen reader says for a crate, so it is the name where that is clear.
    const shared = statuses.some(({ project }) => project.id !== status.project.id && project.name === name);
    return [{ id: shared ? `${name} (${path})` : name, station, lamp, status }];
  });
  return {
    stations: STATIONS.map(({ name, variant }) => {
      const here = placed.filter(({ station }) => station === name);
      const status = STRONGEST.find((s) => here.some(({ lamp }) => lamp === s)) ?? "idle";
      return {
        id: stationId(name),
        label: name,
        variant,
        status,
        agents: here.filter(({ status: { state, answering } }) => answering || WITH_AGENT.includes(state)).length,
        detail: status === "blocked" ? "Needs you" : undefined,
      };
    }),
    items: placed.map(({ id, station, lamp }) => ({ id, at: stationId(station), status: lamp })),
    rework: {
      from: stationId("Test"),
      to: stationId("Build"),
      active: statuses.some(({ state, attempt }) => state === State.Working && attempt > 1),
    },
    projects: new Map(placed.map(({ id, status }) => [id, status])),
  };
}

export interface Attention {
  status: ProjectStatus;
  title: string;
  detail: string;
  action: string;
}

/** What waits for the user. Something that the user stopped does not. */
export function attentionOf(statuses: ProjectStatus[]): Attention[] {
  return statuses.flatMap((status) => {
    const { state, end, reason, project } = status;
    if (end === End.Stopped) return [];
    switch (state) {
      case State.Reviewing:
        return [
          {
            status,
            title: `${project.name}: spec to approve`,
            detail: "Read the spec and every check command, then approve them.",
            action: "Review spec",
          },
        ];
      case State.Passed:
        return [
          {
            status,
            title: `${project.name}: deploy to approve`,
            detail: "All goals passed. Nothing is deployed until you approve it.",
            action: "Review deploy",
          },
        ];
      case State.BuildFailed:
        return [{ status, title: `${project.name}: build ${end}`, detail: reason, action: "Open build" }];
      case State.DeployFailed:
        return [{ status, title: `${project.name}: deploy ${end}`, detail: reason, action: "Open deploy" }];
      case State.Unreadable:
        return [{ status, title: `${project.name}: cannot be read`, detail: reason, action: "Open project" }];
      default:
        return [];
    }
  });
}

/** How many things wait for the user, in all or in one tab. */
export function waitingCount(statuses: ProjectStatus[], tab?: StepTab): number {
  return attentionOf(statuses).filter(({ status }) => !tab || stepOf(status).tab === tab).length;
}
