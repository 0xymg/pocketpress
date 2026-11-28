<script lang="ts">
	import { Dialog } from 'bits-ui';
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import type { FormDefinition } from '$lib/public-forms';
	import { formTemplates, type FormTemplate } from './form-templates';
	let { onChoose }: { onChoose: (definition: FormDefinition) => void } = $props();
	let open = $state(false);
	function choose(template: FormTemplate) {
		open = false;
		onChoose(structuredClone(template.definition));
	}
</script>

<Dialog.Root bind:open>
	<Dialog.Trigger class="inline-flex h-8 items-center gap-1.5 rounded-md border border-border bg-card px-2.5 text-xs font-medium hover:bg-accent">
		<Icon name="layout" class="size-3.5" /> Templates
	</Dialog.Trigger>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content class="fixed top-1/2 left-1/2 z-50 w-[min(34rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-card p-5 text-foreground shadow-lg">
			<Dialog.Title class="text-base font-semibold">Start from a template</Dialog.Title>
			<Dialog.Description class="mt-1 text-[13px] text-muted-foreground">Choose a starting point. Every field and step is editable.</Dialog.Description>
			<div class="my-4 grid gap-2 sm:grid-cols-2">
				{#each formTemplates as template (template.label)}
					<button type="button" class="grid gap-1 rounded-md border border-border px-3 py-2.5 text-left hover:bg-accent focus-visible:outline-2" onclick={() => choose(template)}>
						<span class="text-sm font-medium">{template.label}</span>
						<span class="text-xs text-muted-foreground">{template.summary}</span>
						<span class="mt-1 text-xs text-muted-foreground">{template.definition.fields.length} fields · {template.definition.steps?.length ?? 1} {template.definition.steps ? 'steps' : 'step'}</span>
					</button>
				{/each}
			</div>
			<Button size="sm" variant="outline" onclick={() => open = false}>Cancel</Button>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
