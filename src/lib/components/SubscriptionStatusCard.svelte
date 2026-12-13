<script lang="ts">
    // "Sua assinatura": current cloud plan, renewal date and "Cancelar renovação" (DELETE /api/subscription).
    // The plan stays until the date already paid; the backend stops the Asaas subscription.
    import { t } from "svelte-i18n";
    import { CalendarClock, AlertCircle, XCircle, CheckCircle2 } from "lucide-svelte";
    import { auth } from "$lib/stores/auth";
    import { API_BASE_URL } from "$lib/config";
    import { customFetch } from "$lib/services/api";
    import { hasActiveCloudPlan } from "$lib/services/adPolicy";
    import { Button } from "./ui";

    let confirming = false;
    let loading = false;
    let error = "";
    let done = false;

    $: user = $auth.user as any;
    $: active = hasActiveCloudPlan(user);
    $: renews = user?.renews ?? (!!user?.asaas_subscription_id && !user?.subscription_canceled_at);
    $: planName = user?.subscription_plan ? $t(`plans.${user.subscription_plan}`, { default: user.subscription_plan }) : "";
    $: date = user?.subscription_expires_at
        ? new Date(user.subscription_expires_at).toLocaleDateString("pt-BR")
        : "";

    async function cancel() {
        loading = true;
        error = "";
        try {
            const res = await customFetch(`${API_BASE_URL}/subscription`, { method: "DELETE" });
            const data = await res.json().catch(() => ({}));
            if (!res.ok) throw new Error(data?.message || res.statusText);
            done = true;
            confirming = false;
            await auth.checkSubscription().catch(() => {});
        } catch (e: any) {
            error = e?.message || $t("app.errors.general");
        } finally {
            loading = false;
        }
    }
</script>

{#if active}
    <div class="card bg-panel-2 space-y-2.5 text-sm" aria-live="polite">
        <div class="flex items-start gap-2.5">
            <CalendarClock class="w-4 h-4 shrink-0 mt-0.5 text-action" />
            <div class="min-w-0">
                <p class="font-semibold text-ink">{$t("plans.checkout.yourPlan", { values: { plan: planName } })}</p>
                {#if date}
                    <p class="text-xs text-muted">
                        {renews ? $t("plans.checkout.renewsOn", { values: { date } }) : $t("plans.checkout.endsOn", { values: { date } })}
                    </p>
                {/if}
            </div>
        </div>

        {#if done}
            <div class="notice notice-success text-xs" role="status">
                <CheckCircle2 class="w-4 h-4 shrink-0 mt-0.5" />
                <span>{$t("plans.checkout.canceled", { values: { date } })}</span>
            </div>
        {:else if renews}
            {#if confirming}
                <p class="text-xs text-ink-2">{$t("plans.checkout.cancelConfirm", { values: { date } })}</p>
                <div class="flex flex-wrap gap-2">
                    <Button variant="danger" size="sm" {loading} disabled={loading} on:click={cancel}>
                        {$t("plans.checkout.cancelYes")}
                    </Button>
                    <Button variant="ghost" size="sm" disabled={loading} on:click={() => (confirming = false)}>
                        {$t("plans.checkout.cancelNo")}
                    </Button>
                </div>
            {:else}
                <Button variant="danger-quiet" size="sm" icon={XCircle} on:click={() => (confirming = true)}>
                    {$t("plans.checkout.cancel")}
                </Button>
            {/if}
        {/if}

        {#if error}
            <div class="notice notice-danger text-xs" role="alert">
                <AlertCircle class="w-4 h-4 shrink-0 mt-0.5" />
                <span>{error}</span>
            </div>
        {/if}
    </div>
{/if}
