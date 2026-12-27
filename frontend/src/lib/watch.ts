import { onMount } from "svelte";
import { EventType } from "../../bindings/umbra-factory/internal/factory/models";
import { onFactoryEvent, type FactoryEvent } from "./api";

/**
 * Keeps a view up to date for as long as it is mounted, and returns a function that reads it again now.
 *
 * Events only say that there is something new. `load` reads everything on screen from the app, because
 * macOS can suspend the page while its window is covered.
 */
export function watchFactory(load: () => Promise<void>, concerns: (event: FactoryEvent) => boolean): () => void {
  let refreshing = false;
  let again = false;
  let closed = false;

  async function run() {
    again = true;
    if (refreshing) return;
    refreshing = true;
    while (again && !closed) {
      again = false;
      await load();
      await new Promise((resolve) => setTimeout(resolve, 200));
    }
    refreshing = false;
  }
  const refresh = () => void run();

  onMount(() => {
    refresh();
    const off = onFactoryEvent((event) => {
      if (concerns(event)) refresh();
    });
    window.addEventListener("focus", refresh);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      closed = true;
      off();
      window.removeEventListener("focus", refresh);
      document.removeEventListener("visibilitychange", refresh);
    };
  });
  return refresh;
}

/** Keeps a view of one project up to date, like watchFactory. */
export function watchProject(
  projectId: () => string,
  load: () => Promise<void>,
  onError: (message: string) => void,
): () => void {
  return watchFactory(load, (event) => {
    if (event.project !== projectId()) return false;
    if (event.type === EventType.Finished && event.error) onError(event.error);
    return true;
  });
}
