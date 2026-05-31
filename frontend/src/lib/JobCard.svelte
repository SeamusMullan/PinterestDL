<script lang="ts">
  import type { JobSnapshot } from './bindings';
  import { CancelJob, OpenFolder } from './bindings';
  import { bytes, speed, duration } from './format';

  export let job: JobSnapshot;

  $: total = job.total || 0;
  $: done = job.completed + job.skipped + job.failed;
  $: pct = total > 0 ? Math.min(100, Math.round((done / total) * 100)) : 0;
  $: active = job.status === 'running' || job.status === 'queued';

  const statusLabel: Record<string, string> = {
    queued: 'Queued',
    running: 'Downloading',
    done: 'Done',
    error: 'Error',
    canceled: 'Canceled',
  };
</script>

<div class="card">
  <div class="head">
    <div class="title">
      <span class="dot {job.status}"></span>
      <span class="label" title={job.label}>{job.label}</span>
    </div>
    <span class="badge {job.status}">{statusLabel[job.status] || job.status}</span>
  </div>

  <div class="bar"><div class="fill {job.status}" style="width:{pct}%"></div></div>

  <div class="stats">
    <span class="ok">✓ {job.completed}</span>
    <span class="skip">⏭ {job.skipped}</span>
    {#if job.failed > 0}<span class="fail">✗ {job.failed}</span>{/if}
    <span class="sep">·</span>
    <span class="muted">{done}/{total || '…'}</span>
    <span class="grow"></span>
    {#if active}<span class="muted">{speed(job.speedBps)}</span>{/if}
    <span class="muted">{bytes(job.bytes)}</span>
    <span class="muted">{duration(job.elapsedMs)}</span>
  </div>

  {#if job.error}<div class="err">{job.error}</div>{/if}

  <div class="actions">
    {#if active}
      <button class="danger" on:click={() => CancelJob(job.id)}>Cancel</button>
    {:else}
      <button class="ghost" on:click={() => OpenFolder('')}>Open folder</button>
    {/if}
  </div>
</div>

<style>
  .card {
    background: var(--bg-elev);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    padding: 14px 16px;
    margin-bottom: 12px;
  }
  .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
  .title { display: flex; align-items: center; gap: 9px; min-width: 0; }
  .label { font-weight: 600; font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .dot { width: 9px; height: 9px; border-radius: 50%; flex: none; background: var(--text-faint); }
  .dot.running, .dot.queued { background: var(--accent); animation: pulse 1.2s infinite; }
  .dot.done { background: var(--green); }
  .dot.error { background: var(--red); }
  .dot.canceled { background: var(--amber); }
  @keyframes pulse { 0%,100% { opacity: 1; } 50% { opacity: 0.3; } }

  .badge { font-size: 11px; font-weight: 600; padding: 3px 9px; border-radius: 999px; background: var(--bg-elev-2); color: var(--text-dim); }
  .badge.running, .badge.queued { background: #2a1418; color: #ff8a8f; }
  .badge.done { background: #14271c; color: var(--green); }
  .badge.error { background: #2a1418; color: var(--red); }
  .badge.canceled { background: #2a2410; color: var(--amber); }

  .bar { height: 6px; background: var(--bg-elev-2); border-radius: 999px; overflow: hidden; margin: 12px 0 10px; }
  .fill { height: 100%; background: var(--accent); transition: width 0.3s ease; }
  .fill.done { background: var(--green); }
  .fill.error { background: var(--red); }
  .fill.canceled { background: var(--amber); }

  .stats { display: flex; align-items: center; gap: 10px; font-size: 12px; }
  .grow { flex: 1; }
  .ok { color: var(--green); }
  .skip { color: var(--text-dim); }
  .fail { color: var(--red); }
  .sep { color: var(--text-faint); }

  .err { margin-top: 8px; font-size: 12px; color: var(--red); background: #1f1417; border-radius: var(--radius-sm); padding: 8px 10px; user-select: text; }
  .actions { margin-top: 12px; display: flex; gap: 8px; }
</style>
