<script lang="ts">
	import { cn, type WithElementRef } from '$lib/utils.js';
	import type { HTMLInputAttributes } from 'svelte/elements';

	let {
		ref = $bindable(null),
		value = $bindable(),
		class: className,
		type,
		...restProps
	}: WithElementRef<HTMLInputAttributes> = $props();
</script>

<input
	bind:this={ref}
	data-slot="input"
	class={cn(
		'flex h-[var(--field-height)] w-full min-w-0 rounded-md border border-input bg-[var(--theme-input-bg)] px-3 py-2 text-[length:var(--control-font-size)] text-stone-900 compact:px-3 compact:py-1.5 outline-none transition-colors placeholder:text-stone-400 hover:border-stone-300 disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
		'focus-visible:border-primary',
		'aria-invalid:border-[var(--theme-error-500)] aria-invalid:bg-[var(--theme-error-50)]',
		className
	)}
	{type}
	bind:value
	{...restProps}
/>
