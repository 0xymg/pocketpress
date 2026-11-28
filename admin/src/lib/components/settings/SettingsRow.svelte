<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Label } from '$lib/components/ui/label/index.js';

	let { label, control, hint, hintId, children }: {
		label: string;
		control?: string;
		hint?: string;
		hintId?: string;
		children: Snippet;
	} = $props();
</script>

<div class="grid min-w-0 items-center gap-2 px-4 py-3.5 @min-[32rem]:grid-cols-[minmax(9rem,0.85fr)_minmax(0,1.4fr)] @min-[32rem]:gap-6 compact:px-3 compact:py-2.5">
	<div class="min-w-0">
		{#if control}
			<Label for={control} class="font-medium text-foreground">{label}</Label>
		{:else}
			<span class="text-[13px] font-medium leading-5 text-foreground">{label}</span>
		{/if}
		{#if hint}<p id={hintId} class="mt-1 text-xs leading-relaxed text-muted-foreground">{hint}</p>{/if}
	</div>
	<div class="min-w-0 space-y-1.5">
		{@render children()}
	</div>
</div>
