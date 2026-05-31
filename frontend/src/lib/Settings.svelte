<script lang="ts">
  import { onMount } from 'svelte';
  import { GetConfig, SaveConfig, PickFolder, OpenFolder } from './bindings';
  import type { Config } from './bindings';
  import { cfg as cfgStore } from './stores';

  let cfg: Config | null = null;
  let msg = '';
  let busy = false;

  onMount(async () => {
    cfg = await GetConfig();
  });

  async function browse() {
    if (!cfg) return;
    try {
      const dir = await PickFolder();
      if (dir) cfg.outputDir = dir;
    } catch (_) {
      /* canceled */
    }
  }

  async function save() {
    if (!cfg) return;
    busy = true;
    msg = '';
    try {
      // Coerce numeric fields (inputs yield strings).
      cfg.concurrency = Number(cfg.concurrency);
      cfg.scrapeRps = Number(cfg.scrapeRps);
      cfg.downloadRps = Number(cfg.downloadRps);
      cfg.searchLimit = Number(cfg.searchLimit);
      await SaveConfig(cfg);
      cfg = await GetConfig();
      cfgStore.set(cfg);
      msg = 'Saved.';
      setTimeout(() => (msg = ''), 2000);
    } catch (e) {
      msg = 'Error: ' + e;
    } finally {
      busy = false;
    }
  }
</script>

{#if cfg}
  <div class="wrap">
    <section class="panel">
      <h3>Output</h3>
      <label class="field">
        <span>Download folder</span>
        <div class="path">
          <input type="text" bind:value={cfg.outputDir} />
          <button class="ghost" on:click={browse}>Browse…</button>
          <button class="ghost" on:click={() => OpenFolder(cfg.outputDir)}>Open</button>
        </div>
      </label>
      <label class="toggle">
        <input type="checkbox" bind:checked={cfg.organizeByBoard} />
        <span>Organize into <code>owner/board/</code> subfolders</span>
      </label>
      <label class="toggle">
        <input type="checkbox" bind:checked={cfg.writeSidecar} />
        <span>Write a <code>.json</code> metadata file beside each download</span>
      </label>
      <label class="toggle">
        <input type="checkbox" bind:checked={cfg.downloadVideos} />
        <span>Download videos (skips HLS-only pins)</span>
      </label>
    </section>

    <section class="panel">
      <h3>Performance</h3>
      <div class="grid3">
        <label class="field"><span>Download workers</span><input type="number" min="1" max="64" bind:value={cfg.concurrency} /></label>
        <label class="field"><span>Pinterest req/s</span><input type="number" min="1" step="0.5" bind:value={cfg.scrapeRps} /></label>
        <label class="field"><span>CDN req/s</span><input type="number" min="1" step="1" bind:value={cfg.downloadRps} /></label>
      </div>
      <label class="field" style="margin-top:14px"><span>Max pins per search (0 = unlimited)</span><input type="number" min="0" step="50" bind:value={cfg.searchLimit} /></label>
      <p class="faint">Higher rates are faster but riskier — Pinterest may temporarily rate-limit (the app backs off automatically).</p>
    </section>

    <section class="panel">
      <h3>Authentication mode</h3>
      <label class="field">
        <span>How to fetch content</span>
        <select bind:value={cfg.authMode}>
          <option value="public">Public — scrape public boards/pins, no login</option>
          <option value="cookie">Cookie session — your own private boards</option>
          <option value="oauth">Official API — your own boards (ToS-friendly)</option>
        </select>
      </label>
      <p class="faint">Configure cookie or OAuth in the Account tab.</p>
    </section>

    <div class="footer">
      <button class="primary" on:click={save} disabled={busy}>Save settings</button>
      {#if msg}<span class="msg">{msg}</span>{/if}
    </div>
  </div>
{/if}

<style>
  .wrap { max-width: 720px; }
  .panel { background: var(--bg-elev); border: 1px solid var(--border); border-radius: var(--radius); padding: 18px; margin-bottom: 16px; }
  h3 { margin: 0 0 14px; font-size: 15px; }
  .field { display: flex; flex-direction: column; gap: 7px; margin-bottom: 14px; font-size: 13px; color: var(--text-dim); }
  .field:last-child { margin-bottom: 0; }
  .path { display: flex; gap: 8px; }
  .path input { flex: 1; }
  .path button { white-space: nowrap; }
  .grid3 { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; }
  .toggle { display: flex; align-items: center; gap: 10px; margin-bottom: 12px; font-size: 13px; cursor: pointer; }
  .toggle:last-child { margin-bottom: 0; }
  .toggle input { width: auto; }
  code { background: var(--bg-elev-2); padding: 1px 5px; border-radius: 5px; font-size: 12px; }
  .footer { display: flex; align-items: center; gap: 14px; }
  .msg { font-size: 13px; color: var(--green); }
  p { margin: 4px 0 0; line-height: 1.5; }
</style>
