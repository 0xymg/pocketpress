<script lang="ts">
	import { Dialog } from 'bits-ui';
	import { tick } from 'svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import FormRunner from '$lib/components/forms/FormRunner.svelte';
	import type { FormDefinition } from '$lib/public-forms';
	let { definition }: { definition: FormDefinition } = $props();
	let open = $state(false);
	let submitted = $state(false);
	let resetButton = $state<HTMLButtonElement | null>(null);
	async function complete() {
		submitted = true;
		await tick();
		resetButton?.focus();
	}
	const fields = $derived(definition.fields.map((field, index) => ({
		...field, key: 'preview_field_' + index, label: field.label || 'Untitled field',
		options: field.options ? [...new Set(field.options)] : undefined
	})));
</script>

<Dialog.Root bind:open onOpenChange={(next) => { if (next) submitted = false; }}>
	<Dialog.Trigger>
		{#snippet child({ props })}
			<Button {...props} variant="outline" size="sm">Preview draft</Button>
		{/snippet}
	</Dialog.Trigger>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content class="fixed top-1/2 left-1/2 z-60 flex max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-lg -translate-x-1/2 -translate-y-1/2 flex-col rounded-lg border border-border bg-card shadow-xl">
			<header class="flex items-start justify-between gap-2 border-b border-border px-4 py-3">
				<div>
					<Dialog.Title class="text-sm font-semibold">Draft preview</Dialog.Title>
					<Dialog.Description class="mt-0.5 text-xs text-muted-foreground">Test the form locally. Preview responses stay in this window.</Dialog.Description>
				</div>
				<Dialog.Close>{#snippet child({ props })}<Button {...props} variant="ghost" size="sm">Close</Button>{/snippet}</Dialog.Close>
			</header>
			<div class="space-y-4 overflow-y-auto p-5">
				<h3 class="text-lg font-semibold tracking-tight">{definition.name || 'Untitled form'}</h3>
				{#if submitted}
					<p role="status" class="whitespace-pre-wrap text-[13px]">{definition.success_message || 'Thank you for your response.'}</p>
					<Button bind:ref={resetButton} size="sm" variant="outline" onclick={() => submitted = false}>Reset preview</Button>
				{:else if !definition.fields.length}
					<p class="text-[13px] text-muted-foreground">Add a field to preview the form.</p>
				{:else}
					<FormRunner definition={{ ...definition, fields }} onSubmit={complete} />
				{/if}
			</div>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
