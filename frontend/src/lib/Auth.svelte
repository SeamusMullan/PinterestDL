<script lang="ts">
  import { onMount } from 'svelte';
  import {
    GetConfig, SaveConfig, SaveCookie, OAuthLogin, OAuthConnected,
    ListMyBoards, DownloadMyBoard,
  } from './bindings';
  import type { Config, Board } from './bindings';
  import { cfg as cfgStore } from './stores';

  let cfg: Config | null = null;
  let cookieValue = '';
  let clientId = '';
  let clientSecret = '';

  let cookieMsg = '';
  let oauthMsg = '';
  let connected = false;
  let busy = false;
  let boards: Board[] = [];

  onMount(async () => {
    cfg = await GetConfig();
    cookieValue = cfg.sessionCookie || '';
    clientId = cfg.oauthClientId || '';
    clientSecret = cfg.oauthClientSecret || '';
    connected = await OAuthConnected();
  });

  async function saveCookie() {
    busy = true;
    cookieMsg = '';
    try {
      await SaveCookie(cookieValue.trim());
      cfgStore.set(await GetConfig());
      cookieMsg = 'Saved. Private boards you own are now reachable.';
    } catch (e) {
      cookieMsg = 'Error: ' + e;
    } finally {
      busy = false;
    }
  }

  async function saveCreds() {
    if (!cfg) return;
    busy = true;
    oauthMsg = '';
    try {
      const next = { ...cfg, oauthClientId: clientId.trim(), oauthClientSecret: clientSecret.trim() } as Config;
      await SaveConfig(next);
      cfg = await GetConfig();
      cfgStore.set(cfg);
      oauthMsg = 'Credentials saved.';
    } catch (e) {
      oauthMsg = 'Error: ' + e;
    } finally {
      busy = false;
    }
  }

  async function login() {
    busy = true;
    oauthMsg = 'Opening browser… approve access, then return here.';
    try {
      await OAuthLogin();
      connected = await OAuthConnected();
      cfgStore.set(await GetConfig());
      oauthMsg = connected ? 'Connected.' : 'Login finished but no token — check credentials.';
    } catch (e) {
      oauthMsg = 'Error: ' + e;
    } finally {
      busy = false;
    }
  }

  async function loadBoards() {
    busy = true;
    oauthMsg = '';
    try {
      boards = (await ListMyBoards()) || [];
      if (boards.length === 0) oauthMsg = 'No boards found.';
    } catch (e) {
      oauthMsg = 'Error: ' + e;
    } finally {
      busy = false;
    }
  }

  async function download(b: Board) {
    try {
      await DownloadMyBoard(b.id, b.name);
      oauthMsg = `Queued "${b.name}". See the Download tab.`;
    } catch (e) {
      oauthMsg = 'Error: ' + e;
    }
  }
</script>

<div class="wrap">
  <div class="note">
    <strong>Heads up.</strong> Cookie and scraping modes use Pinterest's internal endpoints, which is against their
    Terms of Service. Use them only for your own personal content, and keep request rates polite. Never access another
    person's private boards.
  </div>

  <section class="panel">
    <h3>Session cookie <span class="tag">own private boards</span></h3>
    <p class="muted">
      Log into Pinterest in your browser, open DevTools → Application → Cookies, and copy the
      <code>_pinterest_sess</code> value (or the whole cookie string). This lets the app see your own secret boards
      without registering a developer app.
    </p>
    <textarea bind:value={cookieValue} placeholder="_pinterest_sess value, or name=value; name2=value2 …"></textarea>
    <div class="row">
      <button class="primary" on:click={saveCookie} disabled={busy}>Save cookie</button>
      {#if cookieMsg}<span class="msg">{cookieMsg}</span>{/if}
    </div>
  </section>

  <section class="panel">
    <h3>Official API (OAuth) <span class="tag">ToS-friendly · your account</span></h3>
    <p class="muted">
      Create an app at <code>developers.pinterest.com</code>, set the redirect URI to a loopback
      (<code>http://127.0.0.1</code>), and paste the credentials here. The official API only exposes your own boards.
    </p>
    <div class="grid2">
      <label>Client ID<input type="text" bind:value={clientId} placeholder="app id" /></label>
      <label>Client secret<input type="password" bind:value={clientSecret} placeholder="app secret" /></label>
    </div>
    <div class="row">
      <button class="ghost" on:click={saveCreds} disabled={busy}>Save credentials</button>
      <button class="primary" on:click={login} disabled={busy || !clientId || !clientSecret}>Login with Pinterest</button>
      <span class="status" class:on={connected}>{connected ? '● connected' : '○ not connected'}</span>
    </div>
    {#if oauthMsg}<div class="msg block">{oauthMsg}</div>{/if}

    {#if connected}
      <div class="row" style="margin-top:14px">
        <button class="ghost" on:click={loadBoards} disabled={busy}>List my boards</button>
      </div>
      {#if boards.length}
        <div class="boards">
          {#each boards as b (b.id)}
            <div class="board">
              <div class="bname">{b.name}<span class="faint"> · {b.pinCount} pins</span></div>
              <button class="primary sm" on:click={() => download(b)}>Download</button>
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  </section>
</div>

<style>
  .wrap { max-width: 760px; }
  .note { background: #1f1814; border: 1px solid #3a2c1e; color: #e7c9a8; border-radius: var(--radius); padding: 12px 14px; font-size: 13px; line-height: 1.5; margin-bottom: 18px; }
  .panel { background: var(--bg-elev); border: 1px solid var(--border); border-radius: var(--radius); padding: 18px; margin-bottom: 16px; }
  h3 { margin: 0 0 6px; font-size: 15px; display: flex; align-items: center; gap: 10px; }
  .tag { font-size: 11px; font-weight: 500; color: var(--text-dim); background: var(--bg-elev-2); padding: 2px 8px; border-radius: 999px; }
  p { font-size: 13px; line-height: 1.5; margin: 0 0 12px; }
  code { background: var(--bg-elev-2); padding: 1px 5px; border-radius: 5px; font-size: 12px; user-select: text; }
  .row { display: flex; align-items: center; gap: 12px; margin-top: 12px; flex-wrap: wrap; }
  .grid2 { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
  label { display: flex; flex-direction: column; gap: 6px; font-size: 12px; color: var(--text-dim); }
  .msg { font-size: 12px; color: var(--green); user-select: text; }
  .msg.block { margin-top: 12px; }
  .status { font-size: 12px; color: var(--text-faint); }
  .status.on { color: var(--green); }
  button.sm { padding: 6px 14px; font-size: 12px; }
  .boards { margin-top: 12px; border-top: 1px solid var(--border); }
  .board { display: flex; align-items: center; justify-content: space-between; padding: 10px 2px; border-bottom: 1px solid var(--border); }
  .bname { font-size: 13px; }
</style>
