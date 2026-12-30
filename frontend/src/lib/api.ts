import { Browser, Events } from "@wailsio/runtime";
import type { Event as FactoryEvent } from "../../bindings/umbra-factory/internal/factory/models";

export * from "../../bindings/umbra-factory/internal/desktop/service";
export type { CLI, Config as CLIConfig } from "../../bindings/umbra-factory/internal/agent/models";
export type { AddResult, File as StepFile, Project, SaveResult } from "../../bindings/umbra-factory/internal/project/models";
export type { Project as ProjectSettings, Settings } from "../../bindings/umbra-factory/internal/settings/models";
export type {
  Attempt,
  LogEntry,
  Record as BuildRecord,
  Start as BuildStart,
} from "../../bindings/umbra-factory/internal/build/models";
export type { Result as CheckResult } from "../../bindings/umbra-factory/internal/check/models";
export type {
  LogEntry as DeployLogEntry,
  Plan as DeployPlan,
  Record as DeployRecord,
} from "../../bindings/umbra-factory/internal/deploy/models";
export type { Operation } from "../../bindings/umbra-factory/internal/factory/models";
export type { Goal, Review } from "../../bindings/umbra-factory/internal/goals/models";
export type { Status as ProjectStatus } from "../../bindings/umbra-factory/internal/overview/models";
export type { Plan as PublishPlan, Result as PublishResult } from "../../bindings/umbra-factory/internal/publish/models";
export type { Entry as ChatEntry } from "../../bindings/umbra-factory/internal/spec/models";
export type { FactoryEvent };

/** Calls the handler for every event of every project, until the returned function is called. */
export function onFactoryEvent(handler: (event: FactoryEvent) => void): () => void {
  return Events.On("factory", (event) => handler(event.data));
}

/** Opens a link in the browser, as the window itself has to stay on the app. */
export function openLink(href: string): Promise<void> {
  return Browser.OpenURL(href);
}
