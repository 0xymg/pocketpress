<script lang="ts">
	import { tick } from 'svelte';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import type { PrepublishIssue } from './prepublish-checklist';

	let { issues, editorHref, fieldStatus = 'ready' }: {
		issues: PrepublishIssue[];
		editorHref?: string;
		fieldStatus?: 'loading' | 'ready' | 'unavailable';
	} = $props();
	const required = $derived(issues.filter(issue => issue.required));
	const suggestions = $derived(issues.filter(issue => !issue.required));
	let expanded = $state(false);

	async function goToField(button: HTMLButtonElement, target: PrepublishIssue['target']) {
		const layout = button.closest('[data-editor-layout]');
		if (!layout) return;
		if (typeof target === 'object') {
			const field = Array.from(layout.querySelectorAll<HTMLLabelElement>('label[data-field-key]'))
				.find(label => label.dataset.fieldKey === target.field);
			if (field?.control instanceof HTMLElement) field.control.focus();
			return;
		}
		if (target === 'body-images') {
			const image = Array.from(layout.querySelectorAll<HTMLImageElement>('[data-pp-image] img'))
				.find(image => !image.alt.trim());
			if (image) {
				image.click();
				await tick();
				layout.querySelector<HTMLInputElement>('[data-image-alt]')?.focus();
			}
			return;
		}
		const panel = layout.querySelector(`[data-editor-panel="${target === 'cover' ? 'cover' : 'seo'}"]`);
		const collapsed = panel?.querySelector<HTMLButtonElement>('h2 button[aria-expanded="false"]');
		if (collapsed) {
			collapsed.click();
			await tick();
		}
		const control = target === 'cover'
			? panel?.querySelector<HTMLElement>('[data-cover-picker]')
			: panel?.querySelector<HTMLElement>(`#${target}`);
		control?.focus();
	}
</script>

<div class="border-t border-stone-100 px-3.5 py-2 text-xs compact:px-2.5">
	{#if issues.length}
		<button type="button" aria-expanded={expanded} onclick={() => (expanded = !expanded)}
			class="flex w-full items-center gap-2 rounded-sm py-1 text-left focus-visible:underline">
			<span class="font-medium">Pre-publish checks</span>
			<span class="ml-auto text-right" class:text-destructive={required.length > 0} class:text-muted-foreground={!required.length}>
				{#if required.length}{required.length} required{:else}{suggestions.length} {suggestions.length === 1 ? 'suggestion' : 'suggestions'}{/if}
			</span>
			<Icon name="navArrowDown" class={expanded ? 'size-3 rotate-180' : 'size-3'} />
		</button>
		{#if expanded}
			{#each [{ label: 'Required to publish', items: required }, { label: 'Suggestions', items: suggestions }] as group (group.label)}
				{#if group.items.length}
					<p class="mt-2 font-medium text-muted-foreground">{group.label}</p>
					<ul class="mb-1 mt-1 space-y-1">
						{#each group.items as issue (typeof issue.target === 'object' ? issue.target.field : issue.target)}
							<li>
								{#if editorHref}
									<span>{issue.label}</span>
								{:else}
									<button type="button" class="rounded-sm text-left underline decoration-stone-300 underline-offset-2 hover:decoration-current focus-visible:decoration-current"
									onclick={(event) => goToField(event.currentTarget, issue.target)}>{issue.label}</button>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			{/each}
			{#if editorHref}
				<a href={editorHref} class="mt-2 inline-block rounded-sm font-medium underline underline-offset-2">Open editor</a>
			{/if}
		{/if}
	{:else if fieldStatus === 'ready'}
		<p class="flex items-center gap-2 py-1 text-muted-foreground">
			<Icon name="shieldCheck" class="size-3.5" /> Pre-publish checks passed
		</p>
	{/if}
	{#if fieldStatus !== 'ready'}
		<p class="py-1 text-muted-foreground" role="status">
			{fieldStatus === 'loading' ? 'Checking required fields…' : 'Required field checks are unavailable. PocketPress will check them when you publish.'}
		</p>
	{/if}
</div>
