<script lang="ts" module>
	import type { Media, MediaSort, MediaOrder } from '$lib/api';
	import type { MediaFolder } from '$lib/media-folders';

	export interface MediaGridProps {
		/** Called when a thumbnail is clicked/activated — selection (picker) or "open detail" (media page). */
		onSelect?: (media: Media) => void;
		/** Media id to visually highlight as currently selected/active. */
		selectedId?: string | null;
		/** Focus the search input as soon as this grid mounts (used by MediaPicker). */
		autofocusSearch?: boolean;
		/** Page size — defaults to the contract's 40. */
		perPage?: number;
		/** Bump this (e.g. += 1) to force a re-fetch of the current page/search from outside — e.g. after an external alt-text edit or delete. */
		refreshToken?: number;
		manageFolders?: boolean;
		folders?: MediaFolder[];
		/** Standalone library location. Pickers omit this and browse locally. */
		routeFolder?: string;
		onNavigate?: (id: string, replace: boolean) => void;
		onMoved?: (id: string) => void;
		view?: 'details' | 'grid';
		sort?: MediaSort;
		order?: MediaOrder;
		onSortChange?: (field: MediaSort, order: MediaOrder) => void;
		onViewChange?: (view: 'details' | 'grid') => void;
	}
</script>

<script lang="ts">
	/**
	 * Shared media grid: responsive thumbnail grid + search + pagination +
	 * upload (button and drag-drop), used by both /media (src/routes/media)
	 * and MediaPicker.svelte (plan section 9/13 Phase 4). This component owns
	 * its own data fetching; callers only get an onSelect callback.
	 */
	import { onMount, untrack } from 'svelte';
	import MediaFolders from './MediaFolders.svelte';
	import MediaTree from './MediaTree.svelte';
	import { allMedia, folderDrop, folderPath, isMediaCollection, mediaDragType, mediaFolderFilter, moveMedia, unfiledMedia } from '$lib/media-folders';
	import { ApiError, listMedia, uploadMedia, type MediaListMeta } from '$lib/api';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { cn, formatBytes } from '$lib/utils.js';

	const SEARCH_DEBOUNCE_MS = 300;
	const ACCEPTED_TYPES = 'image/jpeg,image/png,image/webp,image/gif';

	let {
		onSelect,
		selectedId = null,
		autofocusSearch = false,
		perPage = 40,
		refreshToken = 0,
		manageFolders = false,
		folders = $bindable([]),
		routeFolder,
		onNavigate,
		onMoved,
		view = 'grid',
		sort,
		order,
		onSortChange,
		onViewChange
	}: MediaGridProps = $props();

	type LoadState = 'pending' | 'success' | 'error';

	let media = $state<Media[]>([]);
	// Placeholder until the first load() resolves — not read reactively, so a
	// prop literal here (rather than `perPage`) avoids capturing a stale value.
	let meta = $state<MediaListMeta>({ page: 1, per_page: 40, total_items: 0, total_pages: 1 });
	let loadState = $state<LoadState>('pending');
	let loadError = $state('');

	let folderId = $state(untrack(() => routeFolder ?? ''));
	let requestVersion = 0;
	let searchInput = $state('');
	let debouncedSearch = $state('');
	let page = $state(1);
	let searchTimeout: ReturnType<typeof setTimeout> | undefined;

	let showTree = $state(true);
	const byId = $derived(new Map(folders.map(folder => [folder.id, folder])));
	const sortField = $derived(sort ?? 'date');
	const direction = $derived(order ?? (sortField === 'date' ? 'desc' : 'asc'));
	const columns = [
		{ field: 'name', label: 'Name' }, { field: 'type', label: 'Type' },
		{ field: 'size', label: 'Size' }, { field: 'date', label: 'Date added' }
	] as const;
	const showFileLocation = $derived(manageFolders && (folderId === allMedia || (!folderId && !!debouncedSearch.trim())));

	function selectSort(field: MediaSort) {
		const initial = field === 'date' ? 'desc' : 'asc';
		onSortChange?.(field, field === sortField ? (direction === 'asc' ? 'desc' : 'asc') : initial);
	}

	function containingFolder(item: Media) {
		const path = folderPath(byId, item.folder_id ?? '');
		return ['Media library', ...path.map(folder => folder.name)].join(' / ');
	}

	const visibleFolders = $derived.by(() => {
		if (!manageFolders || isMediaCollection(folderId)) return [];
		const query = debouncedSearch.trim().toLocaleLowerCase();
		return folders.filter(folder => (folder.parent_id === folderId || (!folderId && query)) &&
			folder.name.toLocaleLowerCase().includes(query)).sort((a, b) => a.name.localeCompare(b.name) * (sortField === 'name' && direction === 'desc' ? -1 : 1));
	});
	const showDetails = $derived(manageFolders && view === 'details');

	let uploading = $state(false);
	let uploadError = $state('');
	let dragDepth = $state(0);
	let dragged = $state<Media | null>(null);
	let dragMoveError = $state('');
	const isDragging = $derived(dragDepth > 0);

	let fileInputEl: HTMLInputElement | undefined = $state();
	// Input.svelte's bindable `ref` is typed HTMLElement (its WithElementRef
	// default), not HTMLInputElement — match that here rather than casting.
	let searchInputEl: HTMLElement | null = $state(null);

	function handleSearchInput(value: string) {
		searchInput = value;
		clearTimeout(searchTimeout);
		searchTimeout = setTimeout(() => {
			debouncedSearch = value;
			page = 1;
		}, SEARCH_DEBOUNCE_MS);
	}

	function resetFolder(id: string) {
		clearTimeout(searchTimeout);
		if (id === folderId && !debouncedSearch && page === 1) {
			searchInput = '';
			return;
		}
		requestVersion++;
		folderId = id;
		searchInput = '';
		debouncedSearch = '';
		page = 1;
		media = [];
		meta = { page: 1, per_page: perPage, total_items: 0, total_pages: 1 };
	}

	function navigateFolder(id: string, replace = false) {
		resetFolder(id);
		onNavigate?.(id, replace);
	}

	$effect.pre(() => {
		const location = routeFolder;
		untrack(() => {
			if (location !== undefined && location !== folderId) resetFolder(location);
		});
	});

	$effect.pre(() => {
		void sort;
		void order;
		page = 1;
	});

	async function load() {
		const request = ++requestVersion;
		loadState = 'pending';
		try {
			const result = await listMedia({
				page,
				per_page: perPage,
				search: debouncedSearch || undefined,
				folder_id: mediaFolderFilter(folderId, debouncedSearch),
				sort,
				order
			});
			if (request !== requestVersion) return;
			media = result.media;
			meta = result.meta;
			loadState = 'success';
		} catch (err) {
			if (request !== requestVersion) return;
			loadError = err instanceof Error ? err.message : 'Unable to load media.';
			loadState = 'error';
		}
	}

	$effect(() => {
		void folderId;
		void debouncedSearch;
		void page;
		void refreshToken;
		load();
	});

	onMount(() => {
		if (autofocusSearch) searchInputEl?.focus();
		if (typeof matchMedia === 'function' && matchMedia('(max-width: 639px)').matches) showTree = false;
		return () => { clearTimeout(searchTimeout); requestVersion++; };
	});

	function describeUploadError(err: unknown): string {
		if (err instanceof ApiError) {
			return err.details?.file ?? err.message;
		}
		return err instanceof Error ? err.message : 'Upload failed.';
	}

	async function uploadFiles(files: FileList | File[], destination = isMediaCollection(folderId) ? '' : folderId) {
		dragDepth = 0;
		const list = Array.from(files);
		if (list.length === 0 || uploading) return;
		uploadError = '';
		uploading = true;
		try {
			// Sequential on purpose — keeps upload order predictable and avoids
			// hammering the server with parallel multipart requests.
			for (const file of list) {
				await uploadMedia(file, undefined, destination);
			}
		} catch (err) {
			uploadError = describeUploadError(err);
		} finally {
			await load();
			uploading = false;
		}
	}

	function handleFileInputChange(event: Event) {
		const input = event.currentTarget as HTMLInputElement;
		if (input.files && input.files.length > 0) uploadFiles(input.files);
		input.value = '';
	}

	function startMediaDrag(event: DragEvent, item: Media) {
		if (!manageFolders || !event.dataTransfer) return;
		event.dataTransfer.setData(mediaDragType, item.id);
		event.dataTransfer.effectAllowed = 'move';
		dragged = item;
		dragMoveError = '';
	}

	async function dropMedia(target: string) {
		const item = dragged;
		dragged = null;
		if (!item || (item.folder_id || '') === target) return;
		try {
			await moveMedia(item.id, target);
			onMoved?.(item.id);
			await load();
		} catch (err) {
			dragMoveError = err instanceof Error ? err.message : 'Could not move the file.';
		}
	}

	function handleDragEnter(event: DragEvent) {
		if (dragged) return;
		event.preventDefault();
		dragDepth += 1;
	}

	function handleDragOver(event: DragEvent) {
		if (!dragged) event.preventDefault();
	}

	function handleDragLeave(event: DragEvent) {
		event.preventDefault();
		dragDepth = Math.max(0, dragDepth - 1);
	}

	function handleDrop(event: DragEvent) {
		event.preventDefault();
		if (dragged) return;
		dragDepth = 0;
		const files = event.dataTransfer?.files;
		if (files && files.length > 0) uploadFiles(files);
	}
	function imageType(mime: string) {
		return `${mime.replace('image/', '').toUpperCase()} image`;
	}

	const dateFormat = new Intl.DateTimeFormat(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
</script>

<div class="overflow-hidden rounded-lg border border-border bg-card">
	<div class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-3 py-2.5 compact:py-2">
		{#if manageFolders}
			<Button variant="outline" size="icon" aria-label="Folder navigation" aria-expanded={showTree} title="Toggle folder navigation"
				class="aria-expanded:bg-accent" onclick={() => showTree = !showTree}>
				<Icon name="layout" />
			</Button>
		{/if}
		<div class="min-w-0 max-w-sm flex-1">
			<label class="sr-only" for="media-search">Search</label>
			<Input
				id="media-search"
				bind:ref={searchInputEl}
				placeholder={folderId === unfiledMedia ? 'Search unfiled media…' : !folderId || folderId === allMedia ? 'Search all media…' : 'Search this folder…'}
				value={searchInput}
				oninput={(event) => handleSearchInput(event.currentTarget.value)}
			/>
		</div>
		<div class="ml-auto flex items-center gap-2">
			{#if manageFolders}
				<div role="group" aria-label="File view" class="flex h-[var(--control-height-sm)] items-center gap-px rounded-button border border-control-border bg-control p-px shadow-button">
					<Button variant="ghost" size="icon" aria-label="Details view" title="Details" aria-pressed={showDetails} class="size-[calc(var(--control-height-sm)-4px)] rounded-sm"
						onclick={() => onViewChange?.('details')}><Icon name="list" /></Button>
					<Button variant="ghost" size="icon" aria-label="Thumbnails view" title="Thumbnails" aria-pressed={!showDetails} class="size-[calc(var(--control-height-sm)-4px)] rounded-sm"
						onclick={() => onViewChange?.('grid')}><Icon name="grid" /></Button>
				</div>
			{/if}
			<input
				bind:this={fileInputEl}
				type="file"
				accept={ACCEPTED_TYPES}
				multiple
				class="sr-only"
				aria-label="Upload media"
				onchange={handleFileInputChange}
			/>
			<Button
				type="button"
				size="sm"
				variant="primary"
				disabled={uploading}
				onclick={() => fileInputEl?.click()}
			>
				<Icon name="plus" /> {uploading ? 'Uploading…' : 'Upload'}
			</Button>
		</div>
	</div>

	<div class={manageFolders && showTree ? 'grid min-w-0 sm:grid-cols-[clamp(9.5rem,18vw,13rem)_minmax(0,1fr)]' : 'min-w-0'}>
	{#if manageFolders && showTree}
		<div class="max-h-48 overflow-auto border-b border-border sm:max-h-none sm:border-r sm:border-b-0">
			<MediaTree {folders} location={folderId} navigate={navigateFolder} {dragged} move={dropMedia} upload={uploadFiles} />
		</div>
	{/if}
	<section class="min-w-0" aria-label="Media files">
	<MediaFolders {folderId} query={debouncedSearch} manage={manageFolders} bind:folders onNavigate={navigateFolder} {dragged} onFileMove={dropMedia} onFileUpload={uploadFiles} />

	{#if dragMoveError}<p role="alert" class="px-4 pt-3 text-sm text-destructive">{dragMoveError}</p>{/if}
	{#if uploadError}
		<p class="px-4 pt-3 text-sm text-destructive" role="alert">{uploadError}</p>
	{/if}

	<div
		class={cn(
			'border border-dashed transition-colors',
			showDetails ? 'px-1 pb-2' : 'p-3 compact:p-2.5',
			manageFolders && 'min-h-[20rem]',
			isDragging ? 'border-primary bg-accent' : 'border-transparent'
		)}
		role="region"
		aria-label="Media dropzone — drag and drop images here to upload"
		ondragenter={handleDragEnter}
		ondragover={handleDragOver}
		ondragleave={handleDragLeave}
		ondrop={handleDrop}
	>
		{#if isDragging}
			<p class="pb-3 text-center text-sm font-medium text-accent-foreground">Drop images to upload</p>
		{/if}

		{#if loadState === 'pending' && media.length === 0 && !visibleFolders.length}
			<p class="px-4 py-10 text-center text-[13px] text-muted-foreground">Loading media…</p>
		{:else if loadState === 'error'}
			<p class="p-6 text-center text-sm text-destructive">{loadError}</p>
		{:else if !media.length && !visibleFolders.length}
			<p class="px-4 py-10 text-center text-[13px] text-muted-foreground">
				{debouncedSearch.trim() ? 'No matching files.' : folderId === unfiledMedia ? 'No unfiled media.' : folderId === allMedia || (!folderId && !folders.length) ? 'No media yet — upload your first image.' : 'No files in this folder.'}
			</p>
		{:else if showDetails}
			<div class="overflow-x-auto">
				<table aria-label="File details" class="explorer-table">
					<thead><tr>
						{#each columns as column (column.field)}
							<th scope="col" aria-sort={sortField === column.field ? (direction === 'asc' ? 'ascending' : 'descending') : undefined}>
								<button type="button" class="inline-flex items-center gap-1 hover:text-foreground" onclick={() => selectSort(column.field)}>
									{column.label}
									{#if sortField === column.field}<Icon name="navArrowDown" class={direction === 'asc' ? 'size-3 rotate-180' : 'size-3'} />{/if}
								</button>
							</th>
						{/each}
					</tr></thead>
					<tbody>
						{#each visibleFolders as folder (folder.id)}
							<tr use:folderDrop={{ id: folder.id, dragged, move: dropMedia, upload: uploadFiles }}>
								<td><button class="file-name" type="button" aria-label={`Open folder ${folder.name}`} title={folderPath(byId, folder.id).map(item => item.name).join(' / ')}
									onclick={() => navigateFolder(folder.id)}>
									<span class="file-icon"><Icon name="folder" class="size-5" /></span>
									<span class="truncate">{folder.name}</span>
								</button></td>
								<td>File folder</td><td>—</td><td>—</td>
							</tr>
						{/each}
						{#each media as item (item.id)}
							<tr class:selected={item.id === selectedId} draggable="true"
								ondragstart={(event) => startMediaDrag(event, item)} ondragend={() => dragged = null}>
								<td><button class="file-name" type="button" aria-pressed={item.id === selectedId} title={item.filename} onclick={() => onSelect?.(item)}>
									<img src={item.url} alt="" loading="lazy" draggable="false" class="file-icon object-cover" />
									<span class="grid min-w-0 text-left"><span class="truncate">{item.filename}</span>
										{#if !showFileLocation}<span class="text-[10px] font-normal text-muted-foreground">{item.width}×{item.height}</span>{/if}
									</span>
								</button>
								{#if showFileLocation}
									<button type="button" class="file-location" title={containingFolder(item)}
										aria-label={`Open containing folder for ${item.filename}`} onclick={() => navigateFolder(item.folder_id ?? '')}>{containingFolder(item)}</button>
								{/if}</td>
								<td>{imageType(item.mime)}</td><td>{formatBytes(item.size)}</td><td><time datetime={item.created_at}>{dateFormat.format(new Date(item.created_at))}</time></td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{:else}
			<div class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,9rem),1fr))] gap-3 compact:gap-2">
				{#each visibleFolders as folder (folder.id)}
					<button type="button" class="group relative min-w-0 overflow-hidden rounded-md border border-border bg-card text-left hover:border-foreground/40 data-[drop-target=true]:bg-accent"
						aria-label={`Open folder ${folder.name}`} title={folderPath(byId, folder.id).map(item => item.name).join(' / ')}
						use:folderDrop={{ id: folder.id, dragged, move: dropMedia, upload: uploadFiles }} onclick={() => navigateFolder(folder.id)}>
						<span class="grid aspect-[4/3] place-items-center border-b border-border bg-muted/50"><Icon name="folder" class="size-10 text-muted-foreground" /></span>
						<span class="block truncate px-2.5 pt-2 text-xs font-medium">{folder.name}</span>
						<span class="block px-2.5 pb-2 text-[11px] text-muted-foreground">File folder</span>
					</button>
				{/each}
				{#each media as item (item.id)}
					<button
						type="button"
						class={cn(
							'min-w-0 overflow-hidden rounded-md border bg-card text-left transition-colors focus-visible:outline-1 focus-visible:outline-offset-2 focus-visible:outline-primary',
							item.id === selectedId
								? 'border-primary bg-accent'
								: 'border-border hover:border-foreground/40'
						)}
						draggable={manageFolders}
						ondragstart={(event) => startMediaDrag(event, item)}
						ondragend={() => { dragged = null; }}
						aria-pressed={item.id === selectedId}
						onclick={() => onSelect?.(item)}
					>
						<img
							src={item.url}
							draggable="false"
							alt={item.alt}
							loading="lazy"
							class="aspect-[4/3] w-full border-b border-border bg-muted object-cover"
						/>
						<div class="space-y-0.5 px-2.5 py-2">
							<p class="truncate text-xs font-medium text-foreground">{item.filename}</p>
								{#if showFileLocation}<p class="truncate text-[11px] text-muted-foreground" title={containingFolder(item)}>{containingFolder(item)}</p>{/if}
							<p class="text-[11px] tabular-nums text-muted-foreground">
								{item.width}&times;{item.height} &middot; {formatBytes(item.size)}
							</p>
						</div>
					</button>
				{/each}
			</div>
		{/if}
	</div>

	{#if loadState === 'success' && meta.total_pages > 1}
		<div class="flex flex-wrap items-center justify-between gap-2 border-t border-border px-3 py-2">
			<p class="text-sm text-stone-500">
				Page {meta.page} of {meta.total_pages} &middot; {meta.total_items} files
			</p>
			<div class="flex gap-2">
				<Button
					variant="outline"
					size="sm"
					disabled={meta.page <= 1}
					onclick={() => (page = page - 1)}
				>
					Previous
				</Button>
				<Button
					variant="outline"
					size="sm"
					disabled={meta.page >= meta.total_pages}
					onclick={() => (page = page + 1)}
				>
					Next
				</Button>
			</div>
		</div>
	{/if}
	</section>
	</div>
</div>

<style>
	.explorer-table {width:100%;min-width:28rem;border-collapse:collapse;text-align:left;font-size:.75rem;table-layout:fixed}
	.explorer-table th {border-bottom:1px solid var(--border);padding:.45rem .5rem;font-weight:500;color:var(--muted-foreground)}
	.explorer-table th:first-child {width:44%}
	.explorer-table th:nth-child(2) {width:19%}
	.explorer-table th:nth-child(3) {width:14%}
	.explorer-table td {border-bottom:1px solid var(--border);padding:.2rem .5rem;white-space:nowrap;overflow:hidden;text-overflow:ellipsis;color:var(--muted-foreground)}
	.explorer-table td:first-child {padding-left:.35rem;color:var(--foreground)}
	.explorer-table tbody tr:hover, .explorer-table tr.selected,.explorer-table :global([data-drop-target="true"]) {background:var(--accent)}
	.explorer-table :global([data-drop-target="true"]) {outline:1px dashed var(--primary);outline-offset:-1px}
	.explorer-table .file-name {display:flex;align-items:center;gap:.6rem;width:100%;min-width:0;min-height:2.3rem;text-align:left;font-weight:500}
	.file-location {display:block;max-width:calc(100% - 2.45rem);margin:.05rem 0 .25rem 2.45rem;overflow:hidden;text-overflow:ellipsis;text-align:left;color:var(--muted-foreground);font-size:.68rem}
	.file-location:hover {color:var(--foreground);text-decoration:underline}
	.file-icon {display:grid;place-items:center;width:1.85rem;height:1.85rem;flex:none;border-radius:.25rem;color:var(--muted-foreground);background:var(--muted)}
	:global([data-admin-density="compact"]) .explorer-table .file-name {min-height:1.9rem}
</style>
