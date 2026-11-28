<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { listForms, formEditHref, formSubmissionsHref, formError, formStatus, type ManagedForm } from '$lib/forms';
	let forms = $state<ManagedForm[]>([]);
	let loading = $state(true);
	let error = $state('');

	async function load() {
		loading = true;
		error = '';
		try {
			forms = (await listForms()).forms;
		} catch (err) {
			error = formError(err);
		} finally {
			loading = false;
		}
	}
	onMount(load);
</script>

<svelte:head><title>Forms</title></svelte:head>
<header class="mb-5 flex flex-wrap items-center justify-between gap-3 compact:mb-3">
	<h1 class="pp-page-title">Forms</h1>
	<Button href="/forms/new" size="sm" variant="primary"><Icon name="plus" /> New form</Button>
</header>
<div class="overflow-x-auto rounded-lg border border-border bg-card">
	{#if loading}
		<p role="status" class="p-5 text-[13px] text-muted-foreground">Loading forms…</p>
	{:else if error}
		<div class="flex items-center gap-3 p-5"><p role="alert" class="text-[13px] text-destructive">{error}</p><Button size="sm" variant="outline" onclick={load}>Retry</Button></div>
	{:else if !forms.length}
		<div class="space-y-1 px-5 py-8">
			<p class="text-sm font-medium">No forms yet</p>
			<p class="text-[13px] text-muted-foreground">Create a form to collect responses through a link or an embed.</p>
		</div>
	{:else}
		<table class="w-full min-w-[550px] text-left text-[13px]">
			<thead class="border-b border-border bg-muted/40 text-xs text-muted-foreground">
				<tr><th class="px-4 py-2 font-medium">Form</th><th class="px-3 py-2 font-medium">Status</th><th class="px-3 py-2 font-medium">Submissions</th><th class="px-3 py-2 font-medium">Updated</th></tr>
			</thead>
			<tbody>
				{#each forms as form (form.id)}
					<tr class="border-b border-border last:border-b-0 hover:bg-muted/30">
						<td class="px-4 py-3 compact:py-2">
							<a href={formEditHref(form.id)} class="font-medium underline-offset-2 hover:underline">{form.draft.name}</a>
							{#if form.published}<p class="mt-0.5 text-xs text-muted-foreground">/f/{form.published.slug}</p>{/if}
						</td>
						<td class="px-3 py-2"><Badge variant="outline">{formStatus(form)}</Badge></td>
						<td class="px-3 py-2"><a href={formSubmissionsHref(form.id)} aria-label={'View submissions for ' + form.draft.name} class="tabular-nums underline decoration-stone-300 underline-offset-2">{form.submission_count}</a></td>
						<td class="px-3 py-2 text-xs tabular-nums text-muted-foreground"><time datetime={form.updated_at}>{new Date(form.updated_at).toLocaleDateString()}</time></td>
					</tr>
				{/each}
			</tbody>
		</table>
	{/if}
</div>
