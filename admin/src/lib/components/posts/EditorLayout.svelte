<script lang="ts">
	import { tick, untrack, type Snippet } from 'svelte';
	import type { PostKind } from '$lib/api';
	import EditorPanel from './EditorPanel.svelte';
	import { panelTitle, defaultPanelLayout, movePanel, restorePanelLayout, type PanelColumn, type PanelId } from './editor-layout';

	let { userId, invalid, content, publish, publishActions, panel, editingLocked, kind = 'post' }: {
		userId: string;
		kind?: PostKind;
		invalid: Partial<Record<PanelId, boolean>>;
		content: Snippet;
		publish: Snippet;
		publishActions?: Snippet;
		panel: Snippet<[PanelId]>;
		editingLocked?: boolean;
	} = $props();

	const publishHeadingId = $props.id();
	let root: HTMLDivElement;
	let layout = $state(untrack(() => defaultPanelLayout(kind)));
	let collapsed = $state<Partial<Record<PanelId, boolean>>>({});
	let dragging = $state<PanelId | null>(null);
	let drop = $state<{ column: PanelColumn; index: number } | null>(null);
	let announcement = $state('');
	const legacyStorageKey = $derived(`pp:${kind}-editor:layout:${userId}`);
	const storageKey = $derived(`${legacyStorageKey}:v2`);
	const defaultJSON = $derived(JSON.stringify(defaultPanelLayout(kind)));
	const changed = $derived(JSON.stringify(layout) !== defaultJSON);

	$effect(() => {
		try {
			const saved = localStorage.getItem(storageKey);
			const legacy = saved === null ? localStorage.getItem(legacyStorageKey) : null;
			const restored = restorePanelLayout(saved ?? legacy, kind);
			if (legacy === null) {
				layout = restored;
			} else {
				const column = restored.main.includes('excerpt') ? 'main' : 'sidebar';
				const position = restored[column].filter((id) => id !== 'seo').indexOf('excerpt') + 1;
				layout = movePanel(restored, 'seo', column, position);
				untrack(save);
			}
		} catch {
			layout = defaultPanelLayout(kind);
		}
	});

	function save() {
		try {
			localStorage.setItem(storageKey, JSON.stringify(layout));
		} catch {
			// The editor remains usable when storage is unavailable.
		}
	}

	async function focusHandle(id: PanelId) {
		await tick();
		root.querySelector<HTMLButtonElement>(`[data-panel-handle="${id}"]`)?.focus();
	}

	function place(id: PanelId, column: PanelColumn, index: number) {
		layout = movePanel(layout, id, column, index);
		save();
		const position = layout[column].indexOf(id) + 1;
		announcement = `${panelTitle(id, kind)} moved to position ${position} ${column === 'sidebar' ? 'in the sidebar' : 'below the editor'}.`;
		void focusHandle(id);
	}

	function reset(id: PanelId) {
		layout = defaultPanelLayout(kind);
		save();
		announcement = 'Panel layout reset.';
		void focusHandle(id);
	}

	function startDrag(event: DragEvent, id: PanelId) {
		if (!event.dataTransfer) return;
		dragging = id;
		event.dataTransfer.effectAllowed = 'move';
		event.dataTransfer.setData('text/plain', id);
		const card = (event.currentTarget as HTMLElement).closest<HTMLElement>('[data-editor-panel]');
		if (card) event.dataTransfer.setDragImage(card, 16, 20);
	}

	function endDrag() {
		dragging = null;
		drop = null;
	}

	function dragOver(event: DragEvent, column: PanelColumn) {
		if (!dragging) return;
		event.preventDefault();
		if (event.dataTransfer) event.dataTransfer.dropEffect = 'move';

		const siblings = layout[column].filter((id) => id !== dragging);
		const target = (event.target as HTMLElement).closest<HTMLElement>('[data-editor-panel]');
		const index = siblings.findIndex((id) => id === target?.dataset.editorPanel);
		if (target && index !== -1) {
			const rect = target.getBoundingClientRect();
			drop = { column, index: index + Number(event.clientY > rect.top + rect.height / 2) };
		} else if (!target) {
			drop = { column, index: siblings.length };
		} else {
			drop = null;
		}
	}

	function dropPanel(event: DragEvent, column: PanelColumn) {
		if (!dragging) return;
		event.preventDefault();
		const id = dragging;
		const index = drop?.column === column ? drop.index : null;
		endDrag();
		if (index !== null) place(id, column, index);
	}
</script>

{#snippet columnPanels(column: PanelColumn)}
	{@const destination = layout[column].filter((id) => id !== dragging)}
	{@const highlight = drop?.column === column}
	{@const before = drop?.column === column ? destination[drop.index] : undefined}

	<div
		role="group"
		aria-label={column === 'sidebar' ? 'Sidebar panels' : 'Panels below editor'}
		class="space-y-3 rounded-lg compact:space-y-2"
		class:min-h-14={!!dragging || column === 'sidebar'}
		ondragover={(event) => dragOver(event, column)}
		ondragleave={(event) => {
			const movedWithin = event.relatedTarget instanceof Node && event.currentTarget.contains(event.relatedTarget);
			if (!movedWithin && drop?.column === column) drop = null;
		}}
		ondrop={(event) => dropPanel(event, column)}
	>
		{#if layout[column].length === 0 && (dragging || column === 'sidebar')}
			<div class="rounded-md border border-dashed px-4 py-4 text-center text-[13px] {highlight ? 'border-primary bg-accent text-primary' : 'border-stone-200 text-stone-500'}">
				Drop a panel here
			</div>
		{/if}

		{#each layout[column] as id, index (id)}
			<div data-editor-panel={id} class="relative" class:opacity-45={dragging === id}>
				{#if before === id}
					<div class="pointer-events-none absolute inset-x-0 -top-2 z-10 h-0.5 rounded-full bg-primary" aria-hidden="true"></div>
				{/if}
				<EditorPanel
					{id} {column} {index} title={panelTitle(id, kind)} total={layout[column].length}
					collapsed={!!collapsed[id]} invalid={!!invalid[id]} {changed}
					onToggle={() => { collapsed[id] = !collapsed[id]; }}
					onMove={(nextColumn, nextIndex) => place(id, nextColumn, nextIndex)}
					onReset={() => reset(id)}
					onDragStart={(event) => startDrag(event, id)}
					onDragEnd={endDrag}
				>
					{@render panel(id)}
				</EditorPanel>
			</div>
		{/each}

		{#if highlight && !before && layout[column].length > 0}
			<div class="pointer-events-none h-0.5 rounded-full bg-primary" aria-hidden="true"></div>
		{/if}
	</div>
{/snippet}

<div data-editor-layout bind:this={root} class="grid items-start gap-4 min-[880px]:grid-cols-[minmax(0,1fr)_clamp(245px,26vw,304px)] xl:gap-5 compact:gap-3">
	<div class="min-w-0 space-y-3 compact:space-y-2" inert={editingLocked}>
		{@render content()}
		{@render columnPanels('main')}
	</div>
	<aside aria-label={kind === "page" ? "Page options" : "Post options"} class="min-w-0 space-y-3 compact:space-y-2">
		<section aria-labelledby={publishHeadingId} class="rounded-lg border border-stone-200 bg-card">
			<header class="flex min-h-11 items-center justify-between gap-2 rounded-t-lg border-b border-stone-100 bg-stone-50/60 px-3.5 py-1.5 compact:min-h-9 compact:px-2.5 compact:py-1">
				<h2 id={publishHeadingId} class="text-[13px] font-semibold tracking-tight text-stone-900">Publish</h2>
				{#if publishActions}
					<div role="group" aria-label="Publish options" class="flex shrink-0 items-center gap-1.5">
						{@render publishActions()}
					</div>
				{/if}
			</header>
			{@render publish()}
		</section>
		<div inert={editingLocked}>
			{@render columnPanels('sidebar')}
		</div>
	</aside>
	<p class="sr-only" role="status">{announcement}</p>
</div>
