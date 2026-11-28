<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Popup, popupItemClass } from '$lib/components/ui/popup/index.js';
	import { type PanelColumn, type PanelId } from './editor-layout';

	let {
		id, title, column, index, total, collapsed, invalid, changed, onToggle, onMove, onReset,
		onDragStart, onDragEnd, children
	}: {
		id: PanelId;
		title: string;
		column: PanelColumn;
		index: number;
		total: number;
		collapsed: boolean;
		invalid: boolean;
		changed: boolean;
		onToggle: () => void;
		onMove: (column: PanelColumn, index: number) => void;
		onReset: () => void;
		onDragStart: (event: DragEvent) => void;
		onDragEnd: () => void;
		children: Snippet;
	} = $props();

	const headingId = $props.id();
	const otherColumn = $derived(column === 'main' ? 'sidebar' : 'main');
</script>

<section aria-labelledby={headingId} class="rounded-lg border border-stone-200 bg-card">
	<header class="flex min-h-10 items-center gap-1 px-2 compact:min-h-8">
		<Popup align="left">
			{#snippet trigger(toggle, open)}
				<button
					type="button"
					draggable="true"
					data-panel-handle={id}
					aria-label={`Move ${title}`}
					title={`Drag or choose where to move ${title}`}
					aria-haspopup="menu"
					aria-expanded={open}
					class="grid size-6 shrink-0 cursor-grab place-items-center rounded-sm text-stone-400 transition-colors hover:bg-accent hover:text-primary active:cursor-grabbing focus-visible:bg-accent focus-visible:text-primary"
					ondragstart={onDragStart}
					ondragend={onDragEnd}
					onclick={toggle}
				>
					<svg class="pointer-events-none size-4" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true">
						<circle cx="6" cy="4" r="1" /><circle cx="10" cy="4" r="1" />
						<circle cx="6" cy="8" r="1" /><circle cx="10" cy="8" r="1" />
						<circle cx="6" cy="12" r="1" /><circle cx="10" cy="12" r="1" />
					</svg>
				</button>
			{/snippet}
			{#snippet children(close)}
				<button type="button" role="menuitem" class={popupItemClass} disabled={index === 0} onclick={() => { close(); onMove(column, index - 1); }}>Move up</button>
				<button type="button" role="menuitem" class={popupItemClass} disabled={index === total - 1} onclick={() => { close(); onMove(column, index + 1); }}>Move down</button>
				<button type="button" role="menuitem" class={popupItemClass} onclick={() => { close(); onMove(otherColumn, Infinity); }}>
					{otherColumn === 'sidebar' ? 'Move to sidebar' : 'Move below editor'}
				</button>
				{#if changed}
					<button type="button" role="menuitem" class={popupItemClass} onclick={() => { close(); onReset(); }}>Reset panel layout</button>
				{/if}
			{/snippet}
		</Popup>

		<h2 id={headingId} class="min-w-0 flex-1">
			<button
				type="button"
				aria-controls={`${headingId}-body`}
				aria-expanded={!collapsed || invalid}
				class="flex min-h-9 w-full items-center justify-between gap-2 rounded-sm pr-1 text-left text-[13px] font-medium tracking-tight text-stone-900 focus-visible:underline focus-visible:underline-offset-2 compact:min-h-8 compact:text-xs"
				onclick={onToggle}
			>
				{title}
				<svg class="size-3.5 shrink-0 text-stone-500 transition-transform" class:rotate-180={!collapsed || invalid} viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="m4 6 4 4 4-4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" /></svg>
			</button>
		</h2>
	</header>

	<div id={`${headingId}-body`} hidden={collapsed && !invalid} class="space-y-3 border-t border-stone-100 px-3.5 py-3 compact:space-y-2 compact:px-2.5 compact:py-2">
		{@render children()}
	</div>
</section>
