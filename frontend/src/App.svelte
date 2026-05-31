<script lang="ts">
  import { onMount } from 'svelte';
  import { EventsOn, GetConfig } from './lib/bindings';
  import type { JobSnapshot, ItemEvent, LogEvent } from './lib/bindings';
  import { updateJob, pushItem, pushLog, cfg } from './lib/stores';
  import Download from './lib/Download.svelte';
  import Auth from './lib/Auth.svelte';
  import Settings from './lib/Settings.svelte';

  type Tab = 'download' | 'account' | 'settings';
  let tab: Tab = 'download';

  const tabs: { id: Tab; label: string; icon: string }[] = [
    { id: 'download', label: 'Download', icon: '⬇' },
    { id: 'account', label: 'Account', icon: '🔑' },
    { id: 'settings', label: 'Settings', icon: '⚙' },
  ];

  onMount(async () => {
    cfg.set(await GetConfig());
    EventsOn('job:progress', (j: JobSnapshot) => updateJob(j));
    EventsOn('job:item', (it: ItemEvent) => pushItem(it));
    EventsOn('log', (l: LogEvent) => pushLog(l.msg));
  });
</script>

<div class="shell">
  <aside class="sidebar">
    <div class="brand">
      <div class="mark">P</div>
      <div class="name">PinterestDL</div>
    </div>
    <nav>
      {#each tabs as t (t.id)}
        <button class="nav" class:active={tab === t.id} on:click={() => (tab = t.id)}>
          <span class="icon">{t.icon}</span>{t.label}
        </button>
      {/each}
    </nav>
    <div class="foot faint">v0.1 · personal use</div>
  </aside>

  <main>
    {#if tab === 'download'}
      <Download />
    {:else if tab === 'account'}
      <Auth />
    {:else}
      <Settings />
    {/if}
  </main>
</div>

<style>
  .shell { display: flex; height: 100vh; width: 100%; }

  .sidebar {
    width: 210px;
    flex: none;
    background: var(--bg-elev);
    border-right: 1px solid var(--border);
    display: flex;
    flex-direction: column;
    padding: 18px 14px;
  }
  .brand { display: flex; align-items: center; gap: 10px; padding: 4px 6px 22px; }
  .mark { width: 30px; height: 30px; border-radius: 8px; background: var(--accent); color: #fff; font-weight: 800; display: flex; align-items: center; justify-content: center; }
  .name { font-weight: 700; font-size: 15px; }

  nav { display: flex; flex-direction: column; gap: 4px; }
  .nav {
    display: flex; align-items: center; gap: 11px;
    background: transparent; text-align: left; width: 100%;
    padding: 10px 12px; border-radius: var(--radius-sm);
    color: var(--text-dim); font-weight: 500;
  }
  .nav:hover { background: var(--bg-elev-2); color: var(--text); }
  .nav.active { background: var(--bg-elev-2); color: var(--text); }
  .nav .icon { width: 18px; text-align: center; }

  .foot { margin-top: auto; padding: 8px 6px 0; }

  main { flex: 1; min-width: 0; padding: 26px 30px; overflow-y: auto; }
</style>
