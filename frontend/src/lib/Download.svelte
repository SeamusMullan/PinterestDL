<script lang="ts">
  import { DetectTarget, StartJob, OpenFolder } from './bindings';
  import type { Target, JobSnapshot, ItemEvent } from './bindings';
  import { jobs, items } from './stores';
  import JobCard from './JobCard.svelte';

  let input = '';
  let detected: Target | null = null;
  let detectErr = '';
  let starting = false;
  let debounceTimer: ReturnType<typeof setTimeout>;

  const kindIcon: Record<string, string> = {
    board: '📌', profile: '👤', pin: '📍', search: '🔍',
  };

  function onInput() {
    clearTimeout(debounceTimer);
    detected = null;
    detectErr = '';
    const value = input.trim();
    if (!value) return;
    debounceTimer = setTimeout(async () => {
      try {
        detected = await DetectTarget(value);
      } catch (e) {
        detectErr = String(e);
      }
    }, 250);
  }

  async function start() {
    const value = input.trim();
    if (!value || starting) return;
    starting = true;
    try {
      await StartJob(value);
      input = '';
      detected = null;
    } catch (e) {
      detectErr = String(e);
    } finally {
      starting = false;
    }
  }

  function onKey(e: KeyboardEvent) {
    if (e.key === 'Enter') start();
  }

  // Newest jobs first.
  $: jobList = (Object.values($jobs) as JobSnapshot[]).sort((a, b) =>
    b.id.localeCompare(a.id, undefined, { numeric: true })
  );
  $: gallery = ($items as ItemEvent[]).filter((it) => !it.error);
</script>

<div class="wrap">
  <div class="search">
    <input
      type="text"
      placeholder="Paste a Pinterest board, profile, or pin URL — or type a search…"
      bind:value={input}
      on:input={onInput}
      on:keydown={onKey}
    />
    <button class="primary" on:click={start} disabled={!input.trim() || starting}>
      {starting ? 'Starting…' : 'Download'}
    </button>
  </div>

  {#if detected}
    <div class="detected">
      <span class="chip">{kindIcon[detected.kind] || '•'} {detected.kind}</span>
      <span class="muted">{detected.label}</span>
    </div>
  {:else if detectErr}
    <div class="detected"><span class="err">{detectErr}</span></div>
  {:else}
    <div class="detected faint">
      Examples: pinterest.com/user/board/ · pinterest.com/user/ · pinterest.com/pin/123/ · "cozy cabins"
    </div>
  {/if}

  <div class="columns">
    <section class="jobs">
      <div class="section-head">
        <h3>Jobs</h3>
        <button class="ghost sm" on:click={() => OpenFolder('')}>Open downloads</button>
      </div>
      {#if jobList.length === 0}
        <div class="empty">No jobs yet. Paste a link above to begin.</div>
      {:else}
        {#each jobList as job (job.id)}
          <JobCard {job} />
        {/each}
      {/if}
    </section>

    <section class="gallery">
      <div class="section-head"><h3>Recent media</h3><span class="faint">{gallery.length}</span></div>
      {#if gallery.length === 0}
        <div class="empty">Thumbnails appear here as media downloads.</div>
      {:else}
        <div class="grid">
          {#each gallery as it (it.pinId + it.file)}
            <div class="thumb" class:skipped={it.skipped} title={it.skipped ? 'Already downloaded' : ''}>
              <img src={it.thumb} alt="" loading="lazy" />
              {#if it.type === 'video'}<span class="tag">▶</span>{/if}
              {#if it.skipped}<span class="tag skip">⏭</span>{/if}
            </div>
          {/each}
        </div>
      {/if}
    </section>
  </div>
</div>

<style>
  .wrap { display: flex; flex-direction: column; height: 100%; }
  .search { display: flex; gap: 10px; }
  .search input { flex: 1; font-size: 15px; padding: 13px 16px; }
  .search button { white-space: nowrap; }

  .detected { margin: 10px 2px 4px; display: flex; align-items: center; gap: 10px; font-size: 13px; min-height: 20px; }
  .chip { background: var(--bg-elev-2); border-radius: 999px; padding: 3px 11px; font-size: 12px; text-transform: capitalize; }
  .err { color: var(--red); user-select: text; }

  .columns { display: grid; grid-template-columns: minmax(360px, 460px) 1fr; gap: 20px; flex: 1; min-height: 0; margin-top: 12px; }
  section { display: flex; flex-direction: column; min-height: 0; }
  .section-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px; }
  .section-head h3 { margin: 0; font-size: 13px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--text-dim); }
  button.sm { padding: 6px 12px; font-size: 12px; }

  .jobs, .gallery { overflow-y: auto; padding-right: 6px; }
  .empty { color: var(--text-faint); font-size: 13px; padding: 24px 4px; }

  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(118px, 1fr)); gap: 8px; }
  .thumb { position: relative; aspect-ratio: 1; border-radius: var(--radius-sm); overflow: hidden; background: var(--bg-elev-2); }
  .thumb img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .thumb.skipped img { opacity: 0.45; }
  .tag { position: absolute; top: 6px; right: 6px; background: rgba(0,0,0,0.65); color: #fff; font-size: 11px; border-radius: 6px; padding: 2px 6px; }
  .tag.skip { left: 6px; right: auto; }
</style>
