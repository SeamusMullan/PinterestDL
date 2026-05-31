import { writable } from 'svelte/store';
import type { JobSnapshot, ItemEvent, Config } from './bindings';

// Jobs keyed by id, newest activity reflected via updates.
export const jobs = writable<Record<string, JobSnapshot>>({});

// Recently downloaded media items for the live gallery (capped).
export const items = writable<ItemEvent[]>([]);

// Current settings, loaded at startup.
export const cfg = writable<Config | null>(null);

// Free-form log lines for the activity strip.
export const logs = writable<string[]>([]);

const MAX_ITEMS = 400;
const MAX_LOGS = 100;

export function pushItem(it: ItemEvent) {
  items.update((arr) => {
    const next = [it, ...arr];
    if (next.length > MAX_ITEMS) next.length = MAX_ITEMS;
    return next;
  });
}

export function updateJob(j: JobSnapshot) {
  jobs.update((m) => ({ ...m, [j.id]: j }));
}

export function pushLog(line: string) {
  logs.update((arr) => {
    const next = [line, ...arr];
    if (next.length > MAX_LOGS) next.length = MAX_LOGS;
    return next;
  });
}
