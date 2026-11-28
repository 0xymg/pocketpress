<script lang="ts">
	/**
	 * Media library (plan section 9 routes: /media; section 13 Phase 4):
	 * the shared MediaGrid (search, pagination, upload) plus an inline detail
	 * panel for whichever item is selected — full preview, alt text edit,
	 * copy-URL and delete with confirmation.
	 */
	import * as Card from '$lib/components/ui/card/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import Select from '$lib/components/ui/select/select.svelte';
	import { allMedia, folderDestinations, isMediaCollection, moveMedia, unfiledMedia, type MediaFolder } from '$lib/media-folders';
	import MediaGrid from '$lib/components/media/MediaGrid.svelte';
	import { ApiError, deleteMedia, updateMediaAlt, type Media, type MediaSort, type MediaOrder } from '$lib/api';
	import { formatBytes } from '$lib/utils.js';
	import { goto } from '$app/navigation';
	import { page } from '$app/state';

	let selected = $state<Media | null>(null);
	const routeFolder = $derived(page.url.searchParams.get('folder') || (page.url.searchParams.get('scope') === 'all' ? allMedia : page.url.searchParams.get('scope') === 'unfiled' ? unfiledMedia : ''));
	const sort = $derived.by((): MediaSort | undefined => {
		const value = page.url.searchParams.get('sort');
		if (value === 'name' || value === 'type' || value === 'size' || value === 'date') return value;
	});
	const order = $derived.by((): MediaOrder | undefined => {
		const value = page.url.searchParams.get('order');
		if (value === 'asc' || value === 'desc') return value;
	});
	const view = $derived(page.url.searchParams.get('view') === 'grid' ? 'grid' : 'details');
	let folders = $state<MediaFolder[]>([]);
	const destinations = $derived(folderDestinations(folders));
	let destination = $state('root');
	let moving = $state(false);
	let moveError = $state('');
	let moveNotice = $state('');
	let altDraft = $state('');
	let altSaving = $state(false);
	let altError = $state('');

	let deleting = $state(false);
	let confirmingDelete = $state(false);
	let deleteError = $state('');

	let copyFeedback = $state('');

	// Bumped after an out-of-band change (alt save, delete) so MediaGrid
	// re-fetches its current page/search — it owns the list itself.
	let gridRefreshToken = $state(0);

	function describeError(err: unknown): string {
		if (err instanceof ApiError) return err.message;
		return err instanceof Error ? err.message : 'Something went wrong.';
	}

	function handleSelect(media: Media) {
		selected = media;
		destination = media.folder_id || 'root';
		moveError = '';
		moveNotice = '';
		altDraft = media.alt;
		altError = '';
		deleteError = '';
		confirmingDelete = false;
		copyFeedback = '';
	}

	function closeDetail() {
		selected = null;
	}

	let pendingURL = '';
	async function navigateFolder(id: string, replace: boolean) {
		closeDetail();
		const url = new URL(page.url);
		if (isMediaCollection(id)) {
			url.searchParams.delete('folder');
			url.searchParams.set('scope', id === allMedia ? 'all' : 'unfiled');
		} else {
			url.searchParams.delete('scope');
			if (id) url.searchParams.set('folder', id);
			else url.searchParams.delete('folder');
		}
		if (url.href === (pendingURL || page.url.href)) return;
		pendingURL = url.href;
		try {
			await goto(url, { replaceState: replace || url.href === page.url.href, keepFocus: true, noScroll: true });
		} finally {
			if (pendingURL === url.href) pendingURL = '';
		}
	}

	async function changeSort(field: MediaSort, direction: MediaOrder) {
		const url = new URL(page.url);
		url.searchParams.set('sort', field);
		url.searchParams.set('order', direction);
		await goto(url, { keepFocus: true, noScroll: true });
	}

	async function changeView(next: 'grid' | 'details') {
		if (next === view) return;
		const url = new URL(page.url);
		url.searchParams.set('view', next);
		await goto(url, { keepFocus: true, noScroll: true });
	}

	$effect(() => {
		routeFolder;
		closeDetail();
		moveNotice = '';
	});

	async function moveSelected() {
		if (!selected || moving) return;
		const id = selected.id;
		const folderId = destination === 'root' ? '' : destination;
		moving = true;
		moveError = '';
		try {
			await moveMedia(id, folderId);
			if (selected?.id === id) closeDetail();
			moveNotice = `Moved to ${destinations.find(item => item.value === (folderId || 'root'))?.label ?? 'Media library'}.`;
			gridRefreshToken++;
		} catch (err) {
			if (selected?.id === id) moveError = describeError(err);
		} finally {
			moving = false;
		}
	}

	async function saveAlt() {
		if (!selected || altSaving || altDraft === selected.alt) return;
		const id = selected.id;
		const draft = altDraft;
		altError = '';
		altSaving = true;
		try {
			const { media } = await updateMediaAlt(id, draft);
			if (selected?.id === id) {
				selected = media;
				if (altDraft === draft) altDraft = media.alt;
			}
			gridRefreshToken += 1;
		} catch (err) {
			if (selected?.id === id) altError = describeError(err);
		} finally {
			altSaving = false;
		}
	}

	async function copyUrl() {
		if (!selected) return;
		const absolute = new URL(selected.url, window.location.origin).toString();
		try {
			await navigator.clipboard.writeText(absolute);
			copyFeedback = 'Copied!';
		} catch {
			copyFeedback = 'Unable to copy — copy it manually.';
		}
	}

	async function handleDelete() {
		if (!selected) return;
		deleteError = '';
		deleting = true;
		try {
			await deleteMedia(selected.id);
			selected = null;
			confirmingDelete = false;
			gridRefreshToken += 1;
		} catch (err) {
			if (err instanceof ApiError && err.code === 'media_in_use') {
				deleteError = 'Used as a cover/OG image on a post.';
			} else {
				deleteError = describeError(err);
			}
			confirmingDelete = false;
		} finally {
			deleting = false;
		}
	}
</script>

<header class="mb-4 pt-1 compact:mb-3">
	<h1 class="pp-page-title">Media</h1>
</header>

{#if moveNotice}<p role="status" class="mb-3 text-xs text-muted-foreground">{moveNotice}</p>{/if}

<div class={selected ? "grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_18rem]" : "min-w-0"}>
			<div class="min-w-0">
				<MediaGrid
					onSelect={handleSelect}
					manageFolders
					onMoved={(id) => { if (selected?.id === id) closeDetail(); }}
					bind:folders
					{routeFolder}
					{view}
					{sort}
					{order}
					onSortChange={changeSort}
					onViewChange={changeView}
					onNavigate={navigateFolder}
					selectedId={selected?.id ?? null}
					refreshToken={gridRefreshToken}
				/>
			</div>

			{#if selected}
				<aside aria-label="Image details">
					<Card.Root>
						<Card.Content class="space-y-4 p-4">
							<img
								src={selected.url}
								alt={selected.alt}
								class="w-full rounded-md border border-border object-cover"
							/>
							<div>
								<p class="truncate font-medium text-foreground">{selected.filename}</p>
								<p class="text-xs text-muted-foreground">
									{selected.mime} &middot; {selected.width}&times;{selected.height} &middot; {formatBytes(
										selected.size
									)}
								</p>
							</div>

							<div class="space-y-1.5">
								<Label for="media-alt">Alt text</Label>
								<Input
									id="media-alt"
									bind:value={altDraft}
									onblur={saveAlt}
									aria-invalid={!!altError}
								/>
								{#if altSaving}
									<p class="text-xs text-muted-foreground">Saving…</p>
								{/if}
								{#if altError}
									<p class="text-xs text-destructive">{altError}</p>
								{/if}
								<Button type="button" variant="outline" size="sm" onclick={saveAlt}>
									Save alt text
								</Button>
							</div>

							{#if folders.length}
								<div class="space-y-1.5">
									<Label for="media-folder">Folder</Label>
									<div class="flex min-w-0 flex-wrap items-center gap-1.5">
										<Select id="media-folder" label="File destination folder" items={destinations} value={destination}
											onValueChange={(value) => destination = value} disabled={moving} triggerClass="min-w-0 max-w-full flex-1" />
										<Button variant="outline" size="sm" disabled={moving || destination === (selected.folder_id || 'root')} onclick={moveSelected}>
											{moving ? 'Moving…' : 'Move file'}
										</Button>
									</div>
									{#if moveError}<p role="alert" class="text-xs text-destructive">{moveError}</p>{/if}
								</div>
							{/if}

							<div class="flex items-center gap-2">
								<Button type="button" variant="outline" size="sm" onclick={copyUrl}>
									Copy URL
								</Button>
								{#if copyFeedback}
									<span class="text-xs text-muted-foreground">{copyFeedback}</span>
								{/if}
							</div>

							<div>
								{#if confirmingDelete}
									<div class="flex gap-2">
										<Button
											variant="destructive"
											size="sm"
											disabled={deleting}
											onclick={handleDelete}
										>
											{deleting ? 'Deleting…' : 'Confirm delete'}
										</Button>
										<Button
											variant="outline"
											size="sm"
											disabled={deleting}
											onclick={() => (confirmingDelete = false)}
										>
											Cancel
										</Button>
									</div>
								{:else}
									<Button
										variant="outline"
										size="sm"
										onclick={() => (confirmingDelete = true)}
									>
										Delete
									</Button>
								{/if}
								{#if deleteError}
									<p class="mt-1 text-xs text-destructive">{deleteError}</p>
								{/if}
							</div>

							<Button type="button" variant="ghost" size="sm" onclick={closeDetail}>
								Close
							</Button>
						</Card.Content>
					</Card.Root>
				</aside>
		{/if}
	</div>
