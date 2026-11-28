<script lang="ts">
	import { Select as Primitive } from 'bits-ui';
	import type { Snippet } from 'svelte';
	import { cn } from '$lib/utils';

	let { value, items, label, onValueChange, icon, placeholder = label, invalid, triggerClass, mobileIconOnly = false, id, disabled, required, describedBy }: {
		value: string;
		items: { value: string; label: string; disabled?: boolean; group?: string }[];
		label: string;
		onValueChange: (value: string) => void;
		icon?: Snippet;
		placeholder?: string;
		invalid?: boolean;
		triggerClass?: string;
		mobileIconOnly?: boolean;
		id?: string;
		disabled?: boolean;
		required?: boolean;
		describedBy?: string;
	} = $props();
</script>

<Primitive.Root type="single" {value} {items} {onValueChange} {disabled} {required}>
	<Primitive.Trigger
		{id}
		aria-label={label}
		aria-describedby={describedBy}
		title={mobileIconOnly ? label : undefined}
		aria-invalid={invalid}
		class={cn(
			'flex h-[var(--control-height-sm)] shrink-0 items-center gap-1.5 rounded-button border border-control-border bg-control px-2.5 text-left text-xs font-medium text-foreground shadow-button outline-none transition-colors hover:border-control-border-hover hover:bg-control-hover focus-visible:border-primary disabled:opacity-50 aria-invalid:border-destructive data-[state=open]:bg-control-hover',
			mobileIconOnly && 'max-sm:w-[var(--control-height-sm)] max-sm:justify-center max-sm:px-0',
			triggerClass
		)}
	>
		{@render icon?.()}
		<span class={cn('min-w-0 truncate', mobileIconOnly && 'max-sm:hidden')}>{items.find((item) => item.value === value)?.label ?? placeholder}</span>
		<svg class={cn('ml-auto size-3.5 shrink-0 text-stone-600', mobileIconOnly && 'max-sm:hidden')} viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m4.5 6.5 3.5 3.5 3.5-3.5" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" /></svg>
	</Primitive.Trigger>
	<Primitive.Portal>
		<Primitive.Content align="end" sideOffset={5} class="z-60 min-w-[var(--bits-select-anchor-width)] rounded-md border border-stone-200 bg-popover p-1 text-popover-foreground shadow-md">
			<Primitive.Viewport class="max-h-72 overflow-y-auto overscroll-contain">
				{#each items as item, index (item.value)}
				{#if item.group && item.group !== items[index - 1]?.group}
					<div class="px-2 pb-0.5 pt-2 text-[11px] font-medium text-muted-foreground" aria-hidden="true">{item.group}</div>
				{/if}
					<Primitive.Item value={item.value} label={item.label} disabled={item.disabled} aria-disabled={item.disabled || undefined} class="data-[disabled]:opacity-50 flex cursor-default items-center justify-between gap-3 rounded-sm px-2 py-1.5 text-[13px] outline-none select-none data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground">
						{#snippet children({ selected })}
							{item.label}
							{#if selected}
								<svg class="size-3.5" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m3.5 8 3 3 6-6" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
							{/if}
						{/snippet}
					</Primitive.Item>
				{/each}
			</Primitive.Viewport>
		</Primitive.Content>
	</Primitive.Portal>
</Primitive.Root>
