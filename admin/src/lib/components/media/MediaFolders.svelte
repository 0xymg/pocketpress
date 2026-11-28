<script lang="ts">
	import { onMount, tick } from 'svelte';
	import { DropdownMenu } from 'bits-ui';
	import { ApiError, type Media } from '$lib/api';
	import { allMedia, isMediaCollection, createMediaFolder, deleteMediaFolder, folderDestinations, folderPath, listMediaFolders, mediaDragType, updateMediaFolder, type MediaFolder } from '$lib/media-folders';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import Select from '$lib/components/ui/select/select.svelte';

	let { folderId, query, manage, onNavigate, dragged, onFileMove, onFileUpload, folders = $bindable<MediaFolder[]>([]) }: {
		folderId: string; query: string; manage: boolean; onNavigate: (id: string, replace?: boolean) => void;
		folders?: MediaFolder[];
		dragged: Media | null;
		onFileMove: (target: string) => void;
		onFileUpload: (files: FileList, target: string) => void;
	} = $props();
	const byId = $derived(new Map(folders.map(item => [item.id, item])));
	const path = $derived(folderPath(byId, folderId));
	const current = $derived(byId.get(folderId));
	const matches = $derived(folders.filter(folder => {
		if ((!query.trim() || folderId) && folder.parent_id !== folderId) return false;
		return folder.name.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase());
	}).sort((a, b) => a.name.localeCompare(b.name)));
	let hovered = $state<string | null>(null);
	let action = $state<'create' | 'rename' | 'move' | 'delete' | null>(null);
	let name = $state('');
	let destination = $state('root');
	let busy = $state(false);
	let error = $state('');
	let loadError = $state('');
	let loading = $state(true);
	let folderNav: HTMLElement;
	let actionForm = $state<HTMLFormElement | null>(null);
	const destinations = $derived(folderDestinations(folders, folderId));
	const menuClass = 'cursor-default rounded-sm px-2 py-1.5 text-[13px] outline-none data-[highlighted]:bg-accent data-[highlighted]:text-accent-foreground';

	function dragOver(event: DragEvent, id: string) {
		const transfer = event.dataTransfer;
		if (!transfer || busy) return;
		const files = transfer.types.includes('Files');
		if (!files && (!dragged || !transfer.types.includes(mediaDragType))) return;
		event.preventDefault();
		event.stopPropagation();
		const allowed = files || (dragged?.folder_id || '') !== id;
		hovered = allowed ? id : null;
		transfer.dropEffect = allowed ? (files ? 'copy' : 'move') : 'none';
	}

	function drop(event: DragEvent, id: string) {
		event.preventDefault();
		event.stopPropagation();
		hovered = null;
		if (busy || !event.dataTransfer) return;
		if (dragged && event.dataTransfer.getData(mediaDragType) === dragged.id) onFileMove(id);
		else if (event.dataTransfer.files.length) onFileUpload(event.dataTransfer.files, id);
	}

	async function load() {
		loadError = '';
		loading = true;
		try {
			const { folders: result } = await listMediaFolders();
			folders = result;
		} catch (err) {
			loadError = err instanceof Error ? err.message : 'Could not load folders.';
		} finally {
			loading = false;
		}
	}
	onMount(load);

	$effect(() => {
		if (!loading && !loadError && folderId && !isMediaCollection(folderId) && !byId.has(folderId)) onNavigate('', true);
	});
	$effect(() => {
		folderId;
		action = null;
		error = '';
	});

	async function navigate(id: string, replace = false) {
		action = null;
		error = '';
		onNavigate(id, replace);
		await tick();
		folderNav?.querySelector<HTMLElement>('[aria-current="location"]')?.focus();
	}

	async function edit(next: typeof action) {
		action = next;
		error = '';
		name = next === 'rename' ? current?.name ?? '' : '';
		destination = current?.parent_id || 'root';
		await tick();
		actionForm?.querySelector<HTMLElement>('input, button')?.focus();
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (!action || busy) return;
		error = '';
		busy = true;
		const id = folderId;
		const parent = current?.parent_id ?? '';
		try {
			if (action === 'delete') {
				await deleteMediaFolder(id);
				folders = folders.filter(folder => folder.id !== id);
				if (id === folderId) navigate(parent, true);
			} else if (action === 'create') {
				const { folder } = await createMediaFolder(name.trim(), id);
				folders = [...folders, folder];
				if (id === folderId) navigate(folder.id);
			} else {
				const change = action === 'rename' ? { name: name.trim() } : { parent_id: destination === 'root' ? '' : destination };
				const { folder } = await updateMediaFolder(id, change);
				folders = folders.map(item => item.id === folder.id ? folder : item);
			}
			action = null;
		} catch (err) {
			if (id !== folderId) return;
			error = err instanceof ApiError ? Object.values(err.details ?? {})[0] ?? err.message
				: err instanceof Error ? err.message : 'Could not update folder.';
		} finally {
			busy = false;
		}
	}
</script>

<div class="border-b border-border">
	<div class="flex flex-wrap items-center justify-between gap-2 px-3 py-2">
		{#if manage}
			<button type="button" aria-label="Up one level" title="Up one level" disabled={!folderId || busy}
				class="grid size-7 shrink-0 place-items-center rounded-sm text-muted-foreground hover:bg-accent disabled:opacity-35"
				onclick={() => navigate(current?.parent_id ?? '')}>
				<Icon name="navArrowRight" class="size-3.5 -rotate-90" />
			</button>
		{/if}
		<nav bind:this={folderNav} aria-label="Folder path" class="min-w-0 flex-1">
			<ol class="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-xs">
				<li>
					<button type="button" aria-current={!folderId ? 'location' : undefined} disabled={busy} onclick={() => navigate('')}
						class="inline-flex items-center gap-1.5 rounded-sm py-1 font-medium hover:underline focus-visible:outline-2"
						class:bg-accent={hovered === ''} ondragover={(e) => dragOver(e, '')} ondragleave={() => hovered = null} ondrop={(e) => drop(e, '')}>
						<Icon name="folder" class="size-3.5" /> Media library
					</button>
				</li>
				{#if isMediaCollection(folderId)}
					<li class="flex items-center gap-1.5"><Icon name="navArrowRight" class="size-2.5 text-muted-foreground" />
						<span aria-current="location">{folderId === allMedia ? 'All files' : 'Unfiled'}</span></li>
				{/if}
				{#each path as folder (folder.id)}
					<li class="flex min-w-0 items-center gap-1.5">
						<Icon name="navArrowRight" class="size-2.5 text-muted-foreground" />
						<button type="button" aria-current={folder.id === folderId ? 'location' : undefined} disabled={busy}
							class="max-w-48 truncate rounded-sm py-1 hover:underline focus-visible:outline-2" onclick={() => navigate(folder.id)} class:bg-accent={hovered === folder.id}
							ondragover={(e) => dragOver(e, folder.id)} ondragleave={() => hovered = null} ondrop={(e) => drop(e, folder.id)}>{folder.name}</button>
					</li>
				{/each}
			</ol>
		</nav>
		{#if manage && !isMediaCollection(folderId)}
			<div class="flex shrink-0 items-center gap-1">
				<Button variant="ghost" size="sm" disabled={loading || busy || !!loadError} onclick={() => edit('create')}><Icon name="plus" class="size-3.5" />New folder</Button>
				{#if current}
					<DropdownMenu.Root>
						<DropdownMenu.Trigger aria-label="Folder actions" disabled={busy} class="grid size-7 place-items-center rounded-sm hover:bg-accent focus-visible:outline-2">
							<Icon name="moreHoriz" />
						</DropdownMenu.Trigger>
						<DropdownMenu.Portal>
							<DropdownMenu.Content onCloseAutoFocus={(event) => { if (action) event.preventDefault(); }} sideOffset={4} align="end" class="z-60 min-w-36 rounded-md border border-border bg-popover p-1 text-popover-foreground shadow-md">
								<DropdownMenu.Item class={menuClass} onSelect={() => edit('rename')}>Rename folder</DropdownMenu.Item>
								<DropdownMenu.Item class={menuClass} onSelect={() => edit('move')}>Move folder</DropdownMenu.Item>
								<DropdownMenu.Item class={menuClass} onSelect={() => edit('delete')}>Delete folder</DropdownMenu.Item>
							</DropdownMenu.Content>
						</DropdownMenu.Portal>
					</DropdownMenu.Root>
				{/if}
			</div>
		{/if}
	</div>
	{#if loadError}<div role="alert" class="flex items-center gap-2 px-3 pb-2 text-xs text-destructive">{loadError}<Button variant="outline" size="sm" onclick={load}>Retry folders</Button></div>{/if}
	{#if action}
		<form bind:this={actionForm} onsubmit={submit} class="flex flex-wrap items-end gap-2 border-t border-border bg-muted/40 px-3 py-2.5">
			{#if action === 'create' || action === 'rename'}
				<label class="grid min-w-0 flex-1 gap-1 text-xs font-medium">
					Folder name
					<Input bind:value={name} required disabled={busy} />
				</label>
			{:else if action === 'move'}
				<Select value={destination} label="Destination folder" items={destinations} onValueChange={(value) => destination = value} disabled={busy} triggerClass="min-w-32 max-w-full" />
			{:else}
				<p class="w-full break-words text-[13px]">Delete “{current?.name}”? Only empty folders can be deleted.</p>
			{/if}
			<Button type="submit" variant={action === 'delete' ? 'destructive' : 'primary'} size="sm"
				disabled={busy || ((action === 'create' || action === 'rename') && !name.trim()) || (action === 'move' && destination === (current?.parent_id || 'root'))}>
				{action === 'create' ? 'Create folder' : action === 'rename' ? 'Save name' : action === 'move' ? 'Move here' : 'Confirm delete'}
			</Button>
			<Button variant="ghost" size="sm" disabled={busy} onclick={() => { action = null; error = ''; }}>Cancel</Button>
			{#if error}<p role="alert" class="w-full text-xs text-destructive">{error}</p>{/if}
		</form>
	{/if}
	{#if !manage && matches.length}
		<ul aria-label="Folders" class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,10rem),1fr))] gap-2 border-t border-border p-3 compact:p-2">
			{#each matches as folder (folder.id)}
				<li class="min-w-0">
					<button type="button" aria-label={`Open folder ${folder.name}`} title={folderPath(byId, folder.id).map(item => item.name).join(' / ')} disabled={busy}
						class="flex w-full items-center gap-2 rounded-md border border-border bg-card px-2.5 py-2 text-left text-[13px] font-medium hover:bg-muted focus-visible:outline-2 compact:py-1.5"
						class:bg-accent={hovered === folder.id} class:outline={hovered === folder.id}
						ondragover={(e) => dragOver(e, folder.id)} ondragleave={() => hovered = null} ondrop={(e) => drop(e, folder.id)}
						onclick={() => navigate(folder.id)}>
						<Icon name="folder" class="text-muted-foreground" /><span class="truncate">{folder.name}</span>
					</button>
				</li>
			{/each}
		</ul>
	{/if}
</div>
