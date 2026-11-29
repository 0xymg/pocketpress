<script lang="ts">
	import { goto } from '$app/navigation';
	import { Dialog, DropdownMenu } from 'bits-ui';
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { Popup, popupItemClass } from '$lib/components/ui/popup/index.js';
	import PostStatusBadge from '$lib/components/posts/PostStatusBadge.svelte';
	import {
		ApiError,
		createPostFromTemplate,
		createTemplate,
		deletePost,
		duplicatePost,
		listCategories,
		listPosts,
		listTemplates,
		type Category,
		type PostKind,
		type PostListMeta,
		type PostStatus,
		type PostSummary,
		type PostTemplate
	} from '$lib/api';

	let { kind = 'post' }: { kind?: PostKind } = $props();
	const isPage = $derived(kind === 'page');
	const collection = $derived(isPage ? 'Pages' : 'Posts');
	const basePath = $derived(isPage ? '/pages' : '/posts');

	const SEARCH_DEBOUNCE_MS = 300;
	const PER_PAGE = 20;
	const STATUS_FILTERS = [
		{ value: 'all', label: 'All' },
		{ value: 'published', label: 'Published' },
		{ value: 'draft', label: 'Drafts' },
		{ value: 'scheduled', label: 'Scheduled' },
		{ value: 'archived', label: 'Archived' }
	] as const;

	type LoadState = 'pending' | 'success' | 'error';
	type SortKey = 'updated_at' | 'title';

	const COLUMNS = [
		{ key: 'status', label: 'Status' },
		{ key: 'scheduled', label: 'Scheduled' },
		{ key: 'author', label: 'Author' },
		{ key: 'updated', label: 'Updated' }
	] as const;
	type ColKey = (typeof COLUMNS)[number]['key'];
	const columnsStorage = $derived(`pp:${collection.toLowerCase()}:columns`);

	let posts = $state<PostSummary[]>([]);
	// Note: loadPosts() reads PER_PAGE (a plain constant), never meta.per_page,
	// for its request params — meta is reassigned wholesale from the response, so
	// reading it back would loop the fetch effect.
	let meta = $state<PostListMeta>({ page: 1, per_page: PER_PAGE, total_items: 0, total_pages: 1 });
	let loadState = $state<LoadState>('pending');
	let loadError = $state('');

	let categories = $state<Category[]>([]);

	let searchInput = $state('');
	let debouncedSearch = $state('');
	let statusFilter = $state<'all' | PostStatus>('all');
	let categoryFilter = $state('');
	let page = $state(1);
	let sortKey = $state<SortKey>('updated_at');
	let sortDesc = $state(true);

	let rowBusy = $state<Record<string, boolean>>({});
	let rowError = $state<Record<string, string>>({});
	let confirmDeleteId = $state<string | null>(null);
	let templates = $state<PostTemplate[]>([]);
	let loadingTemplates = $state(false);
	let templateListError = $state('');
	let creatingFromTemplate = $state(false);
	let templateActionError = $state('');
	let templateNotice = $state('');
	let templateSource = $state<PostSummary | null>(null);
	let templateName = $state('');
	let savingTemplate = $state(false);
	let saveTemplateError = $state('');
	let saveTemplateTrigger: HTMLElement | null = null;
	const templateNameId = $props.id();

	// --- selection (bulk delete) ---
	let selectedIds = $state<Set<string>>(new Set());
	let confirmBulk = $state(false);
	let bulkDeleting = $state(false);
	let bulkError = $state('');
	let selectAllEl = $state<HTMLInputElement | undefined>();

	const allSelected = $derived(posts.length > 0 && posts.every((p) => selectedIds.has(p.id)));
	const someSelected = $derived(posts.some((p) => selectedIds.has(p.id)));

	$effect(() => {
		if (selectAllEl) selectAllEl.indeterminate = someSelected && !allSelected;
	});

	// --- column visibility (persisted) ---
	let visibleColumns = $state<Record<ColKey, boolean>>({
		status: true,
		scheduled: true,
		author: true,
		updated: true
	});

	function loadColumns() {
		if (typeof localStorage === 'undefined') return;
		try {
			const raw = localStorage.getItem(columnsStorage);
			if (raw) visibleColumns = { ...visibleColumns, ...JSON.parse(raw) };
		} catch {
			// Corrupt/absent preference — keep the all-visible default.
		}
	}
	function toggleColumn(key: ColKey) {
		visibleColumns = { ...visibleColumns, [key]: !visibleColumns[key] };
		try {
			localStorage?.setItem(columnsStorage, JSON.stringify(visibleColumns));
		} catch {
			// Persistence is best-effort.
		}
	}
	$effect(() => {
		loadColumns();
	});

	let searchTimeout: ReturnType<typeof setTimeout> | undefined;

	function handleSearchInput(value: string) {
		searchInput = value;
		clearTimeout(searchTimeout);
		searchTimeout = setTimeout(() => {
			debouncedSearch = value;
			page = 1;
		}, SEARCH_DEBOUNCE_MS);
	}

	function handleStatusChange(value: 'all' | PostStatus) {
		statusFilter = value;
		page = 1;
	}

	function handleCategoryChange(value: string) {
		categoryFilter = value;
		page = 1;
	}

	function sortBy(key: SortKey, desc: boolean) {
		sortKey = key;
		sortDesc = desc;
		page = 1;
	}

	function isActiveSort(key: SortKey, desc: boolean): boolean {
		return sortKey === key && sortDesc === desc;
	}

	let listRequest = 0;

	async function loadPosts() {
		const request = ++listRequest;
		loadState = 'pending';
		selectedIds = new Set();
		confirmBulk = false;
		try {
			const result = await listPosts({
				...(isPage ? { kind } : {}),
				page,
				per_page: PER_PAGE,
				status: statusFilter === 'all' ? undefined : statusFilter,
				category: categoryFilter || undefined,
				search: debouncedSearch || undefined,
				sort: `${sortDesc ? '-' : ''}${sortKey}`
			});
			if (request !== listRequest) return;
			posts = result.posts;
			meta = result.meta;
			loadState = 'success';
		} catch (err) {
			if (request !== listRequest) return;
			loadError = err instanceof Error ? err.message : `Unable to load ${collection.toLowerCase()}.`;
			loadState = 'error';
		}
	}

	async function loadCategories() {
		try {
			const { categories: fetched } = await listCategories();
			categories = fetched;
		} catch {
			// The category filter just renders "All categories" if this fails.
		}
	}

	$effect(() => {
		if (!isPage) loadCategories();
	});

	$effect(() => {
		// Re-fetch whenever any filter, the sort or the page changes.
		void debouncedSearch;
		void statusFilter;
		void categoryFilter;
		void sortKey;
		void sortDesc;
		void page;
		loadPosts();
	});

	function describeError(err: unknown): string {
		if (err instanceof ApiError) return err.message;
		return err instanceof Error ? err.message : 'Something went wrong.';
	}

	async function loadTemplates() {
		if (loadingTemplates) return;
		loadingTemplates = true;
		templateListError = '';
		try {
			({ templates } = await listTemplates());
		} catch (err) {
			templateListError = describeError(err);
		} finally {
			loadingTemplates = false;
		}
	}

	async function useTemplate(template: PostTemplate) {
		if (creatingFromTemplate) return;
		creatingFromTemplate = true;
		templateActionError = '';
		templateNotice = '';
		try {
			const { post } = await createPostFromTemplate(template.id);
			await goto(`/posts/${post.id}`);
		} catch (err) {
			templateActionError = describeError(err);
		} finally {
			creatingFromTemplate = false;
		}
	}

	function openSaveTemplate(post: PostSummary, trigger: HTMLElement) {
		templateSource = post;
		templateName = `${[...(post.title.trim() || 'Untitled')].slice(0, 91).join('')} template`;
		saveTemplateTrigger = trigger;
		saveTemplateError = '';
		templateNotice = '';
	}

	async function savePostAsTemplate(event: SubmitEvent) {
		event.preventDefault();
		if (!templateSource || savingTemplate) return;
		const name = templateName.trim();
		if (!name) {
			saveTemplateError = 'Template name is required.';
			return;
		}
		savingTemplate = true;
		saveTemplateError = '';
		try {
			const { template } = await createTemplate({ name, from_post: templateSource.id });
			templateNotice = `Saved “${template.name}” as a template.`;
			templateSource = null;
		} catch (err) {
			saveTemplateError = err instanceof ApiError
				? (err.details?.name ?? err.message)
				: describeError(err);
		} finally {
			savingTemplate = false;
		}
	}

	function toggleSelect(id: string) {
		const next = new Set(selectedIds);
		if (next.has(id)) next.delete(id);
		else next.add(id);
		selectedIds = next;
	}

	function toggleSelectAll() {
		selectedIds = allSelected ? new Set() : new Set(posts.map((p) => p.id));
	}

	async function bulkDelete() {
		bulkError = '';
		bulkDeleting = true;
		try {
			for (const id of selectedIds) {
				await deletePost(id);
			}
			confirmBulk = false;
			await loadPosts();
		} catch (err) {
			bulkError = describeError(err);
		} finally {
			bulkDeleting = false;
		}
	}

	async function handleDuplicate(post: PostSummary) {
		rowError = { ...rowError, [post.id]: '' };
		rowBusy = { ...rowBusy, [post.id]: true };
		try {
			await duplicatePost(post.id);
			await loadPosts();
		} catch (err) {
			rowError = { ...rowError, [post.id]: describeError(err) };
		} finally {
			rowBusy = { ...rowBusy, [post.id]: false };
		}
	}

	async function handleDelete(post: PostSummary) {
		rowError = { ...rowError, [post.id]: '' };
		rowBusy = { ...rowBusy, [post.id]: true };
		try {
			await deletePost(post.id);
			confirmDeleteId = null;
			await loadPosts();
		} catch (err) {
			rowError = { ...rowError, [post.id]: describeError(err) };
		} finally {
			rowBusy = { ...rowBusy, [post.id]: false };
		}
	}

	function formatDate(value: string): string {
		return new Date(value).toLocaleDateString(undefined, {
			year: 'numeric',
			month: 'short',
			day: 'numeric'
		});
	}

	function formatDateTime(value: string): string {
		return new Date(value).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' });
	}
</script>

{#snippet sortHead(label: string, key: SortKey)}
	<div class="flex items-center gap-1.5">
		<span>{label}</span>
		<span class="flex flex-col leading-[0]">
			<button
				type="button"
				aria-label={`Sort by ${label} ascending`}
				class={isActiveSort(key, false) ? 'text-stone-700' : 'text-stone-300 hover:text-stone-500'}
				onclick={() => sortBy(key, false)}
			>
				<svg width="12" height="8" viewBox="0 0 20 12" fill="none" aria-hidden="true"><path d="M14 8 10 4 6 8" stroke="currentColor" stroke-width="2" stroke-linecap="square" /></svg>
			</button>
			<button
				type="button"
				aria-label={`Sort by ${label} descending`}
				class={isActiveSort(key, true) ? 'text-stone-700' : 'text-stone-300 hover:text-stone-500'}
				onclick={() => sortBy(key, true)}
			>
				<svg width="12" height="8" viewBox="0 0 20 12" fill="none" aria-hidden="true"><path d="M6 4l4 4 4-4" stroke="currentColor" stroke-width="2" stroke-linecap="square" /></svg>
			</button>
		</span>
	</div>
{/snippet}

<header class="mb-5 flex flex-wrap items-center justify-between gap-3 compact:mb-3">
	<h1 class="pp-page-title">{collection}</h1>
	<div class="flex flex-wrap items-center gap-2">
		{#if !isPage}
			<DropdownMenu.Root onOpenChange={(open) => { if (open) void loadTemplates(); }}>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button {...props} variant="outline" size="sm" disabled={creatingFromTemplate}>
							<Icon name="layout" />
							{creatingFromTemplate ? 'Creating draft…' : 'New from template'}
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Portal>
					<DropdownMenu.Content align="end" sideOffset={6} class="z-50 max-h-64 min-w-52 overflow-auto rounded-md border border-border bg-popover p-1 shadow-md">
						{#if loadingTemplates}
							<p role="status" class="px-2.5 py-2 text-xs text-muted-foreground">Loading templates…</p>
						{:else if templateListError}
							<p role="alert" class="max-w-64 px-2.5 py-2 text-xs text-destructive">{templateListError}</p>
							<DropdownMenu.Item onSelect={(event) => { event.preventDefault(); void loadTemplates(); }} class={popupItemClass}>Try again</DropdownMenu.Item>
						{:else}
							{#each templates as template (template.id)}
								<DropdownMenu.Item onSelect={() => void useTemplate(template)} class={`${popupItemClass} outline-none data-[highlighted]:bg-accent`}>
									{template.name}
								</DropdownMenu.Item>
							{:else}
								<p class="px-2.5 py-2 text-xs text-muted-foreground">No templates yet.</p>
							{/each}
							<DropdownMenu.Item>
								{#snippet child({ props })}
									<a {...props} href="/templates" class={`${popupItemClass} outline-none data-[highlighted]:bg-accent`}>Manage templates</a>
								{/snippet}
							</DropdownMenu.Item>
						{/if}
					</DropdownMenu.Content>
				</DropdownMenu.Portal>
			</DropdownMenu.Root>
			<DropdownMenu.Root>
				<DropdownMenu.Trigger>
					{#snippet child({ props })}
						<Button {...props} variant="outline" size="icon" aria-label="More post actions" title="More post actions">
							<Icon name="moreHoriz" />
						</Button>
					{/snippet}
				</DropdownMenu.Trigger>
				<DropdownMenu.Portal>
					<DropdownMenu.Content align="end" sideOffset={6} class="z-50 min-w-52 rounded-md border border-stone-200 bg-popover p-1 shadow-md">
						<DropdownMenu.Item>
							{#snippet child({ props })}
								<a {...props} href="/posts/import" class={`${popupItemClass} outline-none data-[highlighted]:bg-accent`}>
									<Icon name="pageDown" />
									Import Markdown
								</a>
							{/snippet}
						</DropdownMenu.Item>
						<DropdownMenu.Item>
							{#snippet child({ props })}
								<a {...props} href="/posts/import/export" class={`${popupItemClass} outline-none data-[highlighted]:bg-accent`}>
									<Icon name="archive" />
									Import Ghost or WordPress
								</a>
							{/snippet}
						</DropdownMenu.Item>
					</DropdownMenu.Content>
				</DropdownMenu.Portal>
			</DropdownMenu.Root>
		{/if}
		<Button href={`${basePath}/new`} variant="primary" size="sm">
			<Icon name="plus" />
			New {kind}
		</Button>
	</div>
</header>
{#if templateActionError}
	<p role="alert" class="mb-3 text-sm text-destructive">{templateActionError}</p>
{/if}
{#if templateNotice}
	<p role="status" class="mb-3 text-sm text-muted-foreground">{templateNotice}</p>
{/if}
<Dialog.Root open={templateSource !== null} onOpenChange={(open) => { if (!open && !savingTemplate) templateSource = null; }}>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content
			class="fixed top-1/2 left-1/2 z-60 w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 rounded-lg border border-border bg-card p-5 shadow-lg"
			onCloseAutoFocus={(event) => {
				event.preventDefault();
				saveTemplateTrigger?.focus();
			}}
		>
			<Dialog.Title class="text-base font-semibold">Save as template</Dialog.Title>
			<Dialog.Description class="mt-1 text-sm text-muted-foreground">{templateSource?.title}</Dialog.Description>
			<form class="mt-4 space-y-4" onsubmit={savePostAsTemplate}>
				<div class="space-y-1.5">
					<Label for={templateNameId}>Template name</Label>
					<Input id={templateNameId} bind:value={templateName} required disabled={savingTemplate} aria-invalid={!!saveTemplateError} />
					{#if saveTemplateError}<p role="alert" class="text-xs text-destructive">{saveTemplateError}</p>{/if}
				</div>
				<div class="flex justify-end gap-2">
					<Button type="button" variant="outline" size="sm" disabled={savingTemplate} onclick={() => (templateSource = null)}>Cancel</Button>
					<Button type="submit" variant="primary" size="sm" disabled={savingTemplate}>{savingTemplate ? 'Saving…' : 'Save template'}</Button>
				</div>
			</form>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
{#if selectedIds.size > 0}
	<div class="mb-3 flex items-center gap-2 rounded-md border border-stone-200 bg-card px-3 py-2 text-xs text-stone-600">
		<span>{selectedIds.size} selected</span>
		<span class="text-stone-300">—</span>
		{#if confirmBulk}
			<button
				type="button"
				class="text-destructive underline underline-offset-2 disabled:opacity-50"
				disabled={bulkDeleting}
				onclick={bulkDelete}
			>
				{bulkDeleting ? 'Deleting…' : 'Confirm delete'}
			</button>
			<button
				type="button"
				class="text-stone-700 underline underline-offset-2"
				disabled={bulkDeleting}
				onclick={() => (confirmBulk = false)}
			>
				Cancel
			</button>
		{:else}
			<button
				type="button"
				class="text-stone-800 underline underline-offset-2 hover:text-stone-900"
				onclick={() => (confirmBulk = true)}
			>
				Delete
			</button>
		{/if}
	</div>
{/if}

{#if bulkError}
	<p class="mb-3 text-[13px] text-destructive" role="alert">{bulkError}</p>
{/if}

<div class="mb-4 overflow-x-auto border-b border-stone-200 compact:mb-3">
	<div role="group" aria-label={isPage ? "Page status" : "Post status"} class="flex w-max min-w-full items-center gap-4">
		{#each STATUS_FILTERS as status (status.value)}
			<button
				type="button"
				aria-pressed={statusFilter === status.value}
				onclick={() => handleStatusChange(status.value)}
				class="min-h-9 border-b-2 px-0.5 pt-1 pb-2 text-[13px] outline-none hover:text-stone-900 focus-visible:underline focus-visible:underline-offset-4 {statusFilter === status.value
					? 'border-primary font-semibold text-primary'
					: 'border-transparent text-stone-600'}"
			>{status.label}</button>
		{/each}
	</div>
</div>

<div class="rounded-lg border border-stone-200 bg-card">
	<div class="flex flex-wrap items-center justify-end gap-2 border-b border-stone-200 px-3 py-2.5 compact:py-1.5">
		<div class="relative mr-auto w-full sm:max-w-72 sm:flex-1">
			<svg
				class="pointer-events-none absolute left-2 top-1/2 -translate-y-1/2 text-stone-400"
				width="16" height="16" viewBox="0 0 24 24" fill="none" aria-hidden="true"
			>
				<circle cx="11" cy="11" r="7" stroke="currentColor" stroke-width="2" />
				<path d="m20 20-3.5-3.5" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
			</svg>
			<label for="post-search" class="sr-only">Search</label>
			<input
				id="post-search"
				type="search"
				maxlength={256}
				placeholder="Search titles, excerpts and content"
				value={searchInput}
				oninput={(event) => handleSearchInput(event.currentTarget.value)}
				class="h-[var(--control-height-sm)] w-full rounded-md border border-control-border bg-[var(--theme-input-bg)] pr-2 pl-8 text-[13px] text-foreground outline-none transition-colors placeholder:text-muted-foreground hover:border-control-border-hover focus-visible:border-primary"
			/>
		</div>
		{#if !isPage}
			<label for="category-filter" class="sr-only">Category</label>
			<select
				id="category-filter"
				class="h-[var(--control-height-sm)] max-w-full cursor-pointer rounded-md border border-control-border bg-control px-2 text-xs font-medium text-foreground outline-none hover:bg-control-hover focus-visible:border-primary"
				value={categoryFilter}
				onchange={(event) => handleCategoryChange(event.currentTarget.value)}
			>
				<option value="">All categories</option>
				{#each categories as category (category.id)}
					<option value={category.id}>{category.name}</option>
				{/each}
			</select>
		{/if}
		<Popup align="right">
			{#snippet trigger(toggle: () => void, open: boolean)}
				<Button
					type="button"
					variant="outline"
					size="sm"
					aria-expanded={open}
					onclick={toggle}
				>
					<Icon name="layout" class="size-3.5" />
					Columns
				</Button>
			{/snippet}
			{#snippet children(_close: () => void)}
				<p class="mb-2 px-1 text-[10px] text-stone-400">Toggle columns</p>
				<div class="flex max-w-[220px] flex-wrap gap-1.5">
					{#each COLUMNS as col (col.key)}
						<button
							type="button"
							aria-pressed={visibleColumns[col.key]}
							onclick={() => toggleColumn(col.key)}
							class={'inline-flex items-center gap-1 rounded-[3px] px-2 py-1 text-[12px] ' +
								(visibleColumns[col.key]
									? 'bg-stone-100 text-stone-800'
									: 'border border-stone-200 text-stone-400 hover:text-stone-600')}
						>
							{col.label}
							{#if visibleColumns[col.key]}
								<svg width="11" height="11" viewBox="0 0 20 20" fill="none" aria-hidden="true"><path d="M14 6 6 14M6 6l8 8" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" /></svg>
							{/if}
						</button>
					{/each}
				</div>
			{/snippet}
		</Popup>



	</div>

	{#if loadState === 'pending'}
		<p class="px-4 py-9 text-center text-[13px] text-stone-500">Loading {collection.toLowerCase()}…</p>
	{:else if loadState === 'error'}
		<p class="px-4 py-9 text-center text-[13px] text-destructive">{loadError}</p>
	{:else if posts.length === 0}
		<p class="px-4 py-9 text-center text-[13px] text-stone-500">No {collection.toLowerCase()} match these filters yet.</p>
	{:else}
		<div class="overflow-x-auto">
			<table class="w-full min-w-[625px] border-collapse text-left text-[13px] compact:[&_td]:py-2 compact:[&_th]:py-2">
				<thead>
					<tr class="border-b border-border bg-muted/60 text-xs text-muted-foreground">
						<th class="w-9 px-3 py-2 pl-4">
							<input
								type="checkbox"
								aria-label={`Select all ${collection.toLowerCase()}`}
								bind:this={selectAllEl}
								checked={allSelected}
								onchange={toggleSelectAll}
								class="h-4 w-4 accent-stone-700"
							/>
						</th>
						<th class="px-3 py-2 font-medium">{@render sortHead('Title', 'title')}</th>
						{#if visibleColumns.status}<th class="px-3 py-2 font-medium">Status</th>{/if}
						{#if visibleColumns.scheduled}<th class="px-3 py-2 font-medium">Scheduled</th>{/if}
						{#if visibleColumns.author}<th class="px-3 py-2 font-medium">Author</th>{/if}
						{#if visibleColumns.updated}
							<th class="px-3 py-2 font-medium">{@render sortHead('Updated', 'updated_at')}</th>
						{/if}
						<th class="w-20 px-3 py-2 pr-4 text-right font-medium">Actions</th>
					</tr>
				</thead>
				<tbody>
					{#each posts as post (post.id)}
						<tr class="border-b border-stone-100 align-middle transition-colors last:border-b-0 hover:bg-stone-50/80 has-[:checked]:bg-accent">
							<td class="rounded-l-[3px] px-3 py-3 pl-4">
								<input
									type="checkbox"
									aria-label={`Select ${post.title}`}
									checked={selectedIds.has(post.id)}
									onchange={() => toggleSelect(post.id)}
									class="h-4 w-4 accent-stone-700"
								/>
							</td>
							<td class="max-w-sm px-3 py-3">
								<a href={`${basePath}/${post.id}`} class="font-medium text-stone-900 underline-offset-2 hover:underline focus-visible:underline"
									>{post.title}</a
								>
								{#if post.excerpt}
									<p class="mt-0.5 truncate text-xs leading-4 text-stone-500">{post.excerpt}</p>
								{/if}
							</td>
							{#if visibleColumns.status}
								<td class="px-3 py-3"><PostStatusBadge status={post.status} /></td>
							{/if}
							{#if visibleColumns.scheduled}
								<td class="whitespace-nowrap px-3 py-3 text-xs tabular-nums text-stone-500">
									{#if post.status === 'scheduled' && post.scheduled_for}
										{formatDateTime(post.scheduled_for)}
									{:else}
										&mdash;
									{/if}
								</td>
							{/if}
							{#if visibleColumns.author}
								<td class="px-3 py-3 text-stone-600">{post.author.name}</td>
							{/if}
							{#if visibleColumns.updated}
								<td class="whitespace-nowrap px-3 py-3 text-xs tabular-nums text-stone-500">{formatDate(post.updated_at)}</td>
							{/if}
							<td class="rounded-r-[3px] px-3 py-3 pr-4">
								<div class="flex items-center justify-end gap-0.5">
									<Button
										variant="ghost"
										size="icon"
										title="Duplicate" aria-label="Duplicate"
										disabled={rowBusy[post.id]}
										onclick={() => handleDuplicate(post)}
									>
										<Icon name="copy" class="size-3.5" />
									</Button>
									{#if !isPage}
										<Button
											variant="ghost"
											size="icon"
											title="Save as template"
											aria-label="Save as template"
											disabled={rowBusy[post.id]}
											onclick={(event) => openSaveTemplate(post, event.currentTarget)}
										>
											<Icon name="layout" class="size-3.5" />
										</Button>
									{/if}
									{#if confirmDeleteId === post.id}
										<Button
											variant="destructive"
											size="sm"
											disabled={rowBusy[post.id]}
											onclick={() => handleDelete(post)}
										>
											Confirm
										</Button>
										<Button
											variant="outline"
											size="sm"
											disabled={rowBusy[post.id]}
											onclick={() => (confirmDeleteId = null)}
										>
											Cancel
										</Button>
									{:else}
										<Button
											variant="ghost"
											size="icon"
											title="Delete" aria-label="Delete" class="text-stone-500 hover:text-destructive"
											disabled={rowBusy[post.id]}
											onclick={() => (confirmDeleteId = post.id)}
										>
											<Icon name="trash" class="size-3.5" />
										</Button>
									{/if}
								</div>
								{#if rowError[post.id]}
									<p class="mt-1 text-[12px] text-destructive">{rowError[post.id]}</p>
								{/if}
							</td>
						</tr>
					{/each}
				</tbody>
			</table>
		</div>

		<div class="flex flex-wrap items-center justify-end gap-4 border-t border-stone-200 px-4 py-2 text-xs tabular-nums text-stone-500">
			{#if meta.total_pages > 1}
				<div class="flex items-center gap-1">
					<button
						type="button"
						class="flex h-[30px] w-[30px] items-center justify-center rounded-[3px] text-stone-700 hover:bg-stone-50 disabled:opacity-40"
						disabled={meta.page <= 1}
						aria-label="Previous page"
						onclick={() => (page = page - 1)}>‹</button
					>
					{#each Array(meta.total_pages) as _, i (i)}
						<button
							type="button"
							aria-current={meta.page === i + 1 ? 'page' : undefined}
							class="flex h-[30px] w-[30px] items-center justify-center rounded-[3px] {meta.page === i + 1
								? 'bg-stone-100 text-stone-400'
								: 'text-stone-700 hover:bg-stone-50'}"
							onclick={() => (page = i + 1)}>{i + 1}</button
						>
					{/each}
					<button
						type="button"
						class="flex h-[30px] w-[30px] items-center justify-center rounded-[3px] text-stone-700 hover:bg-stone-50 disabled:opacity-40"
						disabled={meta.page >= meta.total_pages}
						aria-label="Next page"
						onclick={() => (page = page + 1)}>›</button
					>
				</div>
			{/if}
			<span>
				{(meta.page - 1) * meta.per_page + 1}&ndash;{Math.min(
					meta.page * meta.per_page,
					meta.total_items
				)} of {meta.total_items}
			</span>
			<span class="font-medium text-stone-700">{meta.per_page} per page</span>
		</div>
	{/if}
</div>
