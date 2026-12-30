<script lang="ts">
  /**
   * Superadmin: conexão com o Asaas (ambiente sandbox/produção, chave da API e webhook). A chave e o token ficam só no
   * servidor (bot_settings "asaas"); a API devolve apenas o final da chave. Sem nada salvo aqui, valem as variáveis do
   * .env (ASAAS_API_KEY, ASAAS_API_URL, ASAAS_WEBHOOK_AccessToken). API: /api/admin/payments* (handlers/payment_settings.go).
   */
  import { onMount } from "svelte";
  import { api } from "../session";
  import AdminSection from "./AdminSection.svelte";
  import KeyRound from "lucide-svelte/icons/key-round";
  import PlugZap from "lucide-svelte/icons/plug-zap";
  import Webhook from "lucide-svelte/icons/webhook";
  import Copy from "lucide-svelte/icons/copy";
  import Check from "lucide-svelte/icons/check";
  import RefreshCw from "lucide-svelte/icons/refresh-cw";
  import TriangleAlert from "lucide-svelte/icons/triangle-alert";

  type Env = "production" | "sandbox";
  interface Status {
    env: Env;
    configured: boolean;
    key_source: "admin" | "env" | "";
    key_hint: string;
    key_env: Env | "";
    webhook_token_set: boolean;
    token_source: "admin" | "env" | "";
    webhook_url: string;
    webhook_events: string[];
    updated_at?: string | null;
  }
  interface HookView {
    found?: boolean;
    enabled?: boolean;
    interrupted?: boolean;
    events?: string[];
    error?: string;
  }
  interface TestResult {
    ok: boolean;
    env: Env;
    balance: number;
    account_name: string;
    webhook: HookView;
  }

  let st = $state<Status | null>(null);
  let loadError = $state("");
  let fEnv = $state<Env>("sandbox");
  let fKey = $state("");
  let busy = $state("");
  let msg = $state<{ kind: "ok" | "err"; text: string } | null>(null);
  let test = $state<TestResult | null>(null);
  let copied = $state(false);
  let confirmProd = $state(false);
  let confirmRotate = $state(false);

  const brl = (v: number) => v.toLocaleString("pt-BR", { style: "currency", currency: "BRL" });
  const envName = (e: string) => (e === "production" ? "Produção" : "Sandbox (testes)");
  const keyMismatch = $derived.by(() => {
    const k = fKey.trim();
    if (k.startsWith("$aact_prod_") && fEnv !== "production") return "Essa chave é de produção.";
    if (k.startsWith("$aact_hmlg_") && fEnv !== "sandbox") return "Essa chave é do sandbox.";
    return "";
  });
  const hookOk = $derived(!!test?.webhook?.found && !!test.webhook.enabled && !test.webhook.interrupted);

  async function load() {
    loadError = "";
    try {
      st = await api<Status>("/admin/payments");
      fEnv = st.env;
    } catch (e) {
      loadError = (e as Error).message;
    }
  }

  async function save() {
    msg = null;
    if (fEnv === "production" && st?.env !== "production" && !confirmProd) {
      confirmProd = true;
      return;
    }
    busy = "save";
    try {
      st = await api<Status>("/admin/payments", { method: "PUT", body: JSON.stringify({ env: fEnv, api_key: fKey.trim() }) });
      fKey = "";
      confirmProd = false;
      msg = { kind: "ok", text: `Salvo. Cobranças agora vão para: ${envName(st.env)}.` };
      await runTest();
    } catch (e) {
      msg = { kind: "err", text: (e as Error).message };
    } finally {
      busy = "";
    }
  }

  async function runTest() {
    busy = busy || "test";
    try {
      test = await api<TestResult>("/admin/payments/test", { method: "POST" });
    } catch (e) {
      test = null;
      msg = { kind: "err", text: (e as Error).message };
    } finally {
      if (busy === "test") busy = "";
    }
  }

  async function setupWebhook() {
    msg = null;
    busy = "webhook";
    try {
      const r = await api<{ webhook: HookView; note?: string; status: Status }>("/admin/payments/webhook", { method: "POST" });
      st = r.status;
      msg = { kind: "ok", text: r.note || "Webhook configurado no Asaas com o token e os eventos certos." };
      await runTest();
    } catch (e) {
      msg = { kind: "err", text: (e as Error).message };
    } finally {
      busy = "";
    }
  }

  /** Segredo novo no servidor e, em seguida, o mesmo segredo no webhook do Asaas. O valor nunca aparece na tela. */
  async function rotateToken() {
    msg = null;
    if (!confirmRotate) {
      confirmRotate = true;
      return;
    }
    busy = "rotate";
    let saved = false;
    try {
      st = await api<Status>("/admin/payments", { method: "PUT", body: JSON.stringify({ generate_webhook_token: true }) });
      saved = true;
      const r = await api<{ note?: string; status: Status }>("/admin/payments/webhook", { method: "POST" });
      st = r.status;
      await runTest();
      msg = hookOk
        ? { kind: "ok", text: "Segredo trocado no servidor e no Asaas. O antigo não vale mais." }
        : { kind: "err", text: "Segredo trocado, mas o webhook não aparece ativo no Asaas. Clique em \"Corrigir webhook\"." };
    } catch (e) {
      const why = (e as Error).message;
      msg = {
        kind: "err",
        text: saved ? `O servidor já usa o segredo novo, mas o Asaas não foi atualizado: ${why} Clique em "Corrigir webhook" agora, senão os pagamentos não ativam.` : `Nada foi trocado: ${why}`,
      };
    } finally {
      confirmRotate = false;
      busy = "";
    }
  }

  async function resetToEnv() {
    msg = null;
    busy = "reset";
    try {
      st = await api<Status>("/admin/payments", { method: "PUT", body: JSON.stringify({ reset: true }) });
      fEnv = st.env;
      test = null;
      msg = { kind: "ok", text: "Configuração do painel apagada: valem as variáveis do .env do servidor." };
    } catch (e) {
      msg = { kind: "err", text: (e as Error).message };
    } finally {
      busy = "";
    }
  }

  async function copyUrl() {
    if (!st) return;
    try {
      await navigator.clipboard.writeText(st.webhook_url);
      copied = true;
      setTimeout(() => (copied = false), 2000);
    } catch {
      /* clipboard blocked */
    }
  }

  onMount(async () => {
    await load();
    if (st?.configured) await runTest();
  });
</script>

{#snippet rotateButton()}
  <div class="cluster">
    <button class="btn btn-quiet btn-sm" onclick={rotateToken} disabled={!st?.configured || !!busy}>
      <RefreshCw size={16} aria-hidden="true" /> {busy === "rotate" ? "Trocando…" : confirmRotate ? "Confirmar troca do segredo" : "Trocar segredo"}
    </button>
    {#if confirmRotate && !busy}<button class="btn btn-ghost btn-sm" onclick={() => (confirmRotate = false)}>Cancelar</button>{/if}
  </div>
{/snippet}

<div class="stack">
  {#if loadError}
    <p class="notice notice-danger" role="alert">Não foi possível ler a configuração de pagamentos: {loadError}</p>
    <button class="btn btn-quiet btn-sm start" onclick={load}><RefreshCw size={16} /> Tentar de novo</button>
  {:else if !st}
    <div class="skel" aria-hidden="true"></div>
  {:else}
    {#if st.token_source === "env"}
      <!-- Fica até o segredo ser trocado aqui: só um segredo gerado pelo painel tem token_source "admin" -->
      <section class="notice notice-warn rotate" aria-labelledby="rotate-title">
        <h3 id="rotate-title"><TriangleAlert size={18} aria-hidden="true" /> Pendente: trocar o segredo do webhook do Asaas</h3>
        <p>
          O segredo em uso ainda é o inicial, do <code>.env</code> do servidor. É ele que prova que um aviso de pagamento veio mesmo do Asaas:
          quem o tiver pode simular um pagamento. Este aviso some quando você trocar.
        </p>
        <ol>
          <li>Escolha um horário calmo: um pagamento avisado no meio da troca pode ser recusado e reenviado depois pelo Asaas.</li>
          <li>Clique em <strong>Trocar segredo</strong> aqui embaixo e confirme. O servidor cria o novo e já o grava no webhook do Asaas.</li>
          <li>Confira se "Webhook" aparece como <strong>ativo</strong> no quadro abaixo.</li>
          <li>No Asaas, em Integrações → Webhooks, veja se a fila não ficou pausada nem com avisos com erro.</li>
          <li>Depois disso, não use "Voltar para o .env": ele traz o segredo antigo de volta.</li>
        </ol>
        <p>
          O que muda: só o segredo do webhook. A chave da API, os planos e as cobranças continuam iguais. Você não precisa copiar nem enviar o
          segredo a ninguém, nem colar em conversa.
        </p>
        {@render rotateButton()}
      </section>
    {/if}

    <div class="card status" aria-live="polite">
      <dl class="kv">
        <div><dt>Ambiente</dt><dd class={st.env === "production" ? "good" : ""}>{envName(st.env)}</dd></div>
        <div><dt>Chave</dt><dd class={st.configured ? "" : "bad"}>{st.configured ? `${st.key_hint || "salva"} (${st.key_source === "admin" ? "painel" : ".env"})` : "não configurada"}</dd></div>
        <div><dt>Conexão</dt><dd class={test?.ok ? "good" : ""}>{test?.ok ? "ok" : busy === "test" ? "testando…" : "—"}</dd></div>
        <div><dt>Saldo no Asaas</dt><dd>{test?.ok ? brl(test.balance) : "—"}</dd></div>
        <div><dt>Webhook</dt><dd class={test ? (hookOk ? "good" : "bad") : ""}>{!test ? "—" : hookOk ? "ativo" : test.webhook?.found ? (test.webhook.interrupted ? "pausado (fila travada)" : "desligado") : "não configurado"}</dd></div>
      </dl>
      {#if test?.account_name}<p class="small muted">Conta: <strong>{test.account_name}</strong></p>{/if}
      {#if st.env === "sandbox" && st.configured}
        <p class="notice notice-warn small"><TriangleAlert size={16} aria-hidden="true" /> Ambiente de testes: nenhuma cobrança é real. Troque para produção quando for vender.</p>
      {/if}
      <div class="cluster">
        <button class="btn btn-quiet btn-sm" onclick={runTest} disabled={!st.configured || !!busy}><PlugZap size={16} /> Testar conexão</button>
      </div>
    </div>

    <AdminSection title="1. Conta do Asaas" summary="Ambiente e chave da API: ficam só no servidor" open={!st.configured || st.env !== "production"}>
      <form class="stack-sm" onsubmit={(e) => (e.preventDefault(), save())}>
        <fieldset class="seg-field">
          <legend class="small muted">Ambiente</legend>
          <div class="segmented" role="group" aria-label="Ambiente do Asaas">
            <button type="button" class="chip" aria-pressed={fEnv === "sandbox"} onclick={() => ((fEnv = "sandbox"), (confirmProd = false))}>Sandbox (testes)</button>
            <button type="button" class="chip" aria-pressed={fEnv === "production"} onclick={() => (fEnv = "production")}>Produção (cobranças reais)</button>
          </div>
        </fieldset>
        <label class="field">
          <span><KeyRound size={14} aria-hidden="true" /> Chave da API ({fEnv === "production" ? "começa com $aact_prod_" : "começa com $aact_hmlg_"})</span>
          <input
            type="password"
            autocomplete="off"
            spellcheck="false"
            placeholder={st.configured ? `salva (${st.key_hint}) — cole outra para trocar` : "$aact_…"}
            bind:value={fKey}
          />
        </label>
        <p class="small muted">No Asaas: Integrações → Chaves de API → Gerar chave. A chave é testada antes de salvar.</p>
        {#if keyMismatch}<p class="notice notice-warn small" role="alert">{keyMismatch} Escolha o ambiente certo.</p>{/if}
        {#if confirmProd}
          <p class="notice notice-warn small" role="alert">
            Em produção as cobranças são reais e os clientes pagam de verdade. Clique em "Salvar" de novo para confirmar.
          </p>
        {/if}
        <div class="cluster">
          <button class="btn btn-primary btn-sm" type="submit" disabled={!!busy || !!keyMismatch || (!fKey.trim() && fEnv === st.env)}>
            {busy === "save" ? "Testando e salvando…" : confirmProd ? "Confirmar produção" : "Salvar"}
          </button>
          {#if st.key_source === "admin"}
            <button type="button" class="btn btn-danger-quiet btn-sm" disabled={!!busy} onclick={resetToEnv}>Voltar para o .env</button>
          {/if}
        </div>
      </form>
    </AdminSection>

    <AdminSection title="2. Webhook" summary="Avisa o servidor quando um pagamento é confirmado" open={!!test && !hookOk}>
      <div class="stack-sm">
        <p class="small">
          Sem o webhook o pagamento entra no Asaas, mas o plano e o "sem anúncios" não ativam. O botão abaixo cria (ou corrige) o webhook
          na sua conta com o segredo do servidor e os eventos que o servidor usa.
        </p>
        <div class="urlrow">
          <code>{st.webhook_url}</code>
          <button class="btn btn-ghost btn-sm" onclick={copyUrl} aria-label="Copiar URL do webhook">
            {#if copied}<Check size={16} /> Copiado{:else}<Copy size={16} /> Copiar{/if}
          </button>
        </div>
        <p class="small muted">Eventos: {st.webhook_events.join(", ")}. Token: {st.webhook_token_set ? `configurado (${st.token_source === "admin" ? "painel" : ".env"})` : "nenhum"}.</p>
        {#if test?.webhook?.error}<p class="notice notice-warn small">Não deu para ler os webhooks: {test.webhook.error}</p>{/if}
        <div class="cluster">
          <button class="btn btn-primary btn-sm" onclick={setupWebhook} disabled={!st.configured || !!busy}>
            <Webhook size={16} /> {busy === "webhook" ? "Configurando…" : test?.webhook?.found ? "Corrigir webhook" : "Configurar webhook no Asaas"}
          </button>
          {#if st.token_source !== "env"}{@render rotateButton()}{/if}
        </div>
      </div>
    </AdminSection>

    <AdminSection title="3. Antes de vender" summary="Checklist de lançamento">
      <ol class="small checklist">
        <li>No sandbox: assine um plano pelo app com PIX e pague pelo painel do Asaas ("Confirmar pagamento"). O plano deve ativar sozinho.</li>
        <li>Teste "Sem anúncios para sempre" do mesmo jeito.</li>
        <li>Cancele a renovação pelo app: o plano continua até a data paga.</li>
        <li>Troque para produção com a chave de produção e clique em "Configurar webhook no Asaas" de novo (o webhook é por ambiente).</li>
      </ol>
    </AdminSection>
  {/if}

  {#if msg}<p class="notice {msg.kind === 'ok' ? 'notice-success' : 'notice-danger'}" role={msg.kind === "ok" ? "status" : "alert"}>{msg.text}</p>{/if}
</div>

<style>
  .start { justify-self: start; }
  .status { display: grid; gap: var(--s-3); }
  .rotate { display: grid; gap: var(--s-3); font-size: var(--fs-sm); }
  .rotate h3 { margin: 0; font-size: var(--fs-md); }
  .rotate p { margin: 0; }
  .rotate ol { margin: 0; padding-left: 1.3em; display: grid; gap: var(--s-1); }
  .seg-field { border: 0; padding: 0; margin: 0; display: grid; gap: var(--s-2); }
  .segmented { display: flex; flex-wrap: wrap; gap: var(--s-2); }
  .field { display: grid; gap: 4px; font-size: var(--fs-sm); color: var(--ink-2); min-width: 0; }
  .field span { display: inline-flex; align-items: center; gap: 6px; }
  .field input {
    height: 44px;
    padding: 0 10px;
    border-radius: var(--r-sm);
    border: 1px solid var(--rule);
    background: var(--night);
    color: var(--ink);
    font: inherit;
    font-size: 14px;
    max-width: 100%;
  }
  .field input:focus-visible { outline: 2px solid var(--focus); outline-offset: 1px; }
  .kv { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: var(--s-2); margin: 0; }
  .kv div { background: var(--panel-2); border: 1px solid var(--rule); border-radius: var(--r-sm); padding: var(--s-2) var(--s-3); min-width: 0; }
  .kv dt { font-size: var(--fs-xs); color: var(--muted); }
  .kv dd { margin: 0; font-size: var(--fs-md); font-weight: 600; color: var(--ink); overflow-wrap: anywhere; }
  .good { color: var(--success-ink) !important; }
  .bad { color: var(--danger-ink) !important; }
  .urlrow { display: flex; align-items: center; gap: var(--s-2); flex-wrap: wrap; min-width: 0; }
  .urlrow code { overflow-wrap: anywhere; min-width: 0; flex: 1 1 240px; padding: var(--s-2) var(--s-3); background: var(--panel-2); border: 1px solid var(--rule); border-radius: var(--r-sm); }
  .checklist { margin: 0; padding-left: 1.2em; display: grid; gap: var(--s-2); color: var(--ink-2); }
  .notice :global(svg) { vertical-align: -3px; }
  .skel { height: 120px; border-radius: var(--r-md); background: var(--panel-2); animation: pulse 1.4s ease-in-out infinite; }
  @keyframes pulse { 50% { opacity: 0.3; } }
  @media (prefers-reduced-motion: reduce) { .skel { animation: none; } }
</style>
