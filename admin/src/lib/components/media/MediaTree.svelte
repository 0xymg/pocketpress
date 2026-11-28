<script lang="ts">
	import { SvelteSet } from 'svelte/reactivity';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { allMedia, folderDrop, folderPath, unfiledMedia, type MediaFolder } from '$lib/media-folders';
	import type { Media } from '$lib/api';

	let { folders, location, navigate, dragged, move, upload }: {
		folders: MediaFolder[];
		location: string;
		navigate: (id: string) => void;
		dragged: Media | null;
		move: (id: string) => void;
		upload: (files: FileList, id: string) => void;
	} = $props();

	const expanded = new SvelteSet<string>(['']);
	const byId = $derived(new Map(folders.map(folder => [folder.id, folder])));
	const children = $derived.by(() => {
		const result = new Map<string, MediaFolder[]>();
		for (const folder of folders) {
			const siblings = result.get(folder.parent_id) ?? [];
			siblings.push(folder);
			result.set(folder.parent_id, siblings);
		}
		for (const siblings of result.values()) siblings.sort((a, b) => a.name.localeCompare(b.name));
		return result;
	});
	$effect(() => {
		const path = folderPath(byId, location);
		if (path.length) expanded.add('');
		for (const folder of path.slice(0, -1)) expanded.add(folder.id);
	});

	function toggle(id: string) {
		if (expanded.has(id)) expanded.delete(id);
		else expanded.add(id);
	}
</script>

{#snippet branch(parent: string)}
	{#each children.get(parent) ?? [] as item (item.id)}
		<li>
			<div class="tree-line" class:active={location === item.id} use:folderDrop={{ id: item.id, dragged, move, upload }}>
				{#if children.has(item.id)}
					<button type="button" class="disclosure" aria-label={`${expanded.has(item.id) ? 'Collapse' : 'Expand'} ${item.name}`}
						aria-expanded={expanded.has(item.id)} onclick={() => toggle(item.id)}>
						<Icon name="navArrowRight" class={expanded.has(item.id) ? 'size-3 rotate-90' : 'size-3'} />
					</button>
				{:else}
					<span class="w-5 shrink-0"></span>
				{/if}
				<button type="button" class="tree-name" aria-label={`Browse ${item.name}`} aria-current={location === item.id ? 'location' : undefined}
					onclick={() => navigate(item.id)}>
					<Icon name="folder" class="size-3.5" /><span class="truncate">{item.name}</span>
				</button>
			</div>
			{#if children.has(item.id) && expanded.has(item.id)}
				<ul class="ml-2.5 border-l border-border pl-1">{@render branch(item.id)}</ul>
			{/if}
		</li>
	{/each}
{/snippet}

<nav aria-label="Media navigation" class="h-full min-w-0 overflow-auto bg-muted/35 p-2 text-[13px]">
	<div class="tree-line" class:active={!location} use:folderDrop={{ id: '', dragged, move, upload }}>
		<button type="button" class="disclosure" aria-label={expanded.has('') ? 'Collapse library folders' : 'Expand library folders'}
			aria-expanded={expanded.has('')} onclick={() => toggle('')}>
			<Icon name="navArrowRight" class={expanded.has('') ? 'size-3 rotate-90' : 'size-3'} />
		</button>
		<button type="button" class="tree-name font-medium" aria-current={!location ? 'location' : undefined} onclick={() => navigate('')}>
			<Icon name="folder" /><span>Media library</span>
		</button>
	</div>
	{#if expanded.has('')}
		<ul class="ml-2.5 border-l border-border pl-1">{@render branch('')}</ul>
	{/if}
	<div class="mt-3 space-y-0.5 border-t border-border pt-2">
		<button type="button" class="shortcut" class:active={location === allMedia} aria-current={location === allMedia ? 'location' : undefined}
			onclick={() => navigate(allMedia)}><Icon name="grid" class="size-3.5" />All files</button>
		<button type="button" class="shortcut" class:active={location === unfiledMedia} aria-current={location === unfiledMedia ? 'location' : undefined}
			use:folderDrop={{ id: '', dragged, move, upload }} onclick={() => navigate(unfiledMedia)}>
			<Icon name="archive" class="size-3.5" />Unfiled</button>
	</div>
</nav>

<style>
	.tree-line,.shortcut {display:flex;align-items:center;width:100%;border-radius:var(--radius-sm,.25rem)}
	.tree-name,.shortcut {display:flex;align-items:center;gap:.45rem;min-width:0;min-height:1.9rem;text-align:left;}
	.tree-name {flex:1;padding-right:.25rem}
	.shortcut {padding:0 .45rem}
	.disclosure {display:grid;place-items:center;width:1.25rem;min-height:1.9rem;flex-shrink:0;color:var(--muted-foreground)}
	.tree-line:hover,.shortcut:hover {background:var(--muted)}
	.active,.active:hover,nav :global([data-drop-target="true"]) {background:var(--accent);color:var(--accent-foreground)}
	nav :global([data-drop-target="true"]) {outline:1px dashed var(--primary);outline-offset:-1px}
</style>
