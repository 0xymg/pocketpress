<script lang="ts">
	import { onMount } from 'svelte';
	import { Dialog } from 'bits-ui';
	import { formError, listForms } from '$lib/forms';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import type { EmbeddedForm } from './lexical/form-node';

	let { onClose, onChoose }: { onClose: () => void; onChoose: (form: EmbeddedForm) => void } = $props();
	let forms = $state<EmbeddedForm[]>([]);
	let loading = $state(true);
	let error = $state('');
	let query = $state('');
	let visible = $derived(forms.filter(f => (f.name + ' ' + f.slug).toLowerCase().includes(query.trim().toLowerCase())));

	async function load() {
		loading = true;
		error = '';
		try {
			const response = await listForms();
			forms = response.forms.flatMap(({ published }) => published ? [{ name: published.name, slug: published.slug }] : []);
		} catch (cause) {
			error = formError(cause);
		} finally {
			loading = false;
		}
	}
	onMount(() => { void load(); });
</script>

<Dialog.Root open={true} onOpenChange={(open) => { if (!open) onClose(); }}>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content class="fixed left-1/2 top-1/2 z-50 w-[min(28rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-card p-4 text-foreground shadow-lg">
			<Dialog.Title class="text-base font-semibold">Insert form</Dialog.Title>
			<Dialog.Description class="mt-1 text-xs text-muted-foreground">Choose a published form to embed in this content.</Dialog.Description>
			{#if loading}
				<p class="my-4 text-sm" role="status">Loading forms…</p>
			{:else if error}
				<p class="my-3 text-sm" role="alert">{error}</p>
				<button type="button" class="text-sm underline" onclick={load}>Try again</button>
			{:else if forms.length}
				<input class="my-3 h-9 w-full rounded-md border border-input bg-background px-3 text-sm" type="search" aria-label="Search forms" placeholder="Search forms…" bind:value={query} />
				<div class="max-h-64 overflow-auto">
					{#each visible as form (form.slug)}
						<button type="button" class="flex w-full items-center gap-3 rounded-md px-3 py-2 text-left hover:bg-accent focus-visible:bg-accent" onclick={() => onChoose(form)}>
							<Icon name="form" class="size-4 shrink-0 text-muted-foreground" />
							<span class="grid min-w-0"><span class="truncate text-sm font-medium">{form.name}</span><span class="truncate text-xs text-muted-foreground">/f/{form.slug}</span></span>
						</button>
					{:else}
						<p class="p-2 text-sm text-muted-foreground">No matching forms.</p>
					{/each}
				</div>
			{:else}
				<p class="my-4 text-sm">Publish a form in <a href="/forms" target="_blank" rel="noopener noreferrer" class="underline">Forms</a> to add it here.</p>
			{/if}
			<div class="mt-3 flex justify-end"><button type="button" class="rounded-md border border-border px-3 py-1.5 text-xs hover:bg-accent" onclick={onClose}>Cancel</button></div>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
