import type { StepFile } from "./api";

export interface Draft {
  /** The content on disk that the text started from. */
  file: StepFile;
  text: string;
  /** What is on disk now, when it changed outside the app and a save was refused. */
  conflict: StepFile | null;
}

/** Open files by project and name. They live here so that switching view does not lose unsaved text. */
export const drafts: Record<string, Draft> = $state({});

/** Chat messages that are not sent yet: by project for the spec chat, by questionDraft for the general one. */
export const messages: Record<string, string> = $state({});

export const questionDraft = (projectId: string) => `${projectId}/questions`;

export function draftKey(projectId: string, name: string): string {
  return `${projectId}/${name}`;
}

export function isDirty(draft: Draft | undefined): boolean {
  return draft !== undefined && draft.text !== draft.file.text;
}

export function hasUnsaved(projectId: string): boolean {
  return Object.entries(drafts).some(([key, draft]) => key.startsWith(`${projectId}/`) && isDirty(draft));
}

export function anyUnsaved(): boolean {
  return Object.values(drafts).some(isDirty);
}

export function forgetDrafts(projectId: string): void {
  delete messages[projectId];
  delete messages[questionDraft(projectId)];
  for (const key of Object.keys(drafts)) {
    if (key.startsWith(`${projectId}/`)) delete drafts[key];
  }
}
