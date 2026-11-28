<script lang="ts">
	import { Checkbox as Primitive } from 'bits-ui';

	let { checked = $bindable(false), ...props }: Omit<Primitive.RootProps, 'children'> = $props();
</script>

<Primitive.Root
	{...props}
	bind:checked
	class="grid size-4 shrink-0 cursor-pointer place-items-center rounded-[4px] border border-stone-300 bg-card text-primary-foreground outline-none transition-colors hover:border-primary focus-visible:outline-1 focus-visible:outline-offset-2 focus-visible:outline-primary data-[state=checked]:border-primary data-[state=checked]:bg-primary disabled:cursor-not-allowed disabled:opacity-50"
>
	{#snippet children({ checked: selected })}
		{#if selected}
			<svg class="size-3" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m3.5 8 3 3 6-6" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" /></svg>
		{/if}
	{/snippet}
</Primitive.Root>
