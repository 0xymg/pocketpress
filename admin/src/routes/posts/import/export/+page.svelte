<script lang="ts">
	import { ApiError, importBlogExport, previewBlogExport } from '$lib/api';
	import type { ExportImportPost, ExportPreviewPost, ImportedDraft } from '$lib/api';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { convertImportedHTML } from '$lib/components/posts/lexical/import-html';
	import { slugify } from '$lib/slugify';

	const MAX_FILE_BYTES = 16 << 20;
	const MAX_BATCH = 100;
	const PAGE_SIZE = 25;

	interface Row extends ExportPreviewPost {
		id: number;
		originalSlug: string;
		selected: boolean;
		imported: boolean;
	}

	let file = $state<File | undefined>();
	let sourceUrl = $state('');
	let rows = $state<Row[]>([]);
	let imported = $state<ImportedDraft[]>([]);
	let serverErrors = $state<Record<number, string[]>>({});
	let skipped = $state(0);
	let page = $state(0);
	let previewId = $state<number | null>(null);
	let error = $state('');
	let busy = $state(false);

	const remaining = $derived(rows.filter((row) => !row.imported));
	const visibleRows = $derived(remaining.slice(page * PAGE_SIZE, (page + 1) * PAGE_SIZE));
	const pageCount = $derived(Math.max(1, Math.ceil(remaining.length / PAGE_SIZE)));
	const selected = $derived(remaining.filter((row) => row.selected));
	const draftSlugs = $derived(new Set(imported.map((post) => post.slug)));
	const selectedSlugs = $derived.by(() => {
		const counts = new Map<string, number>();
		for (const row of selected) {
			const slug = normalizedSlug(row);
			counts.set(slug, (counts.get(slug) ?? 0) + 1);
		}
		return counts;
	});

	function normalizedSlug(row: Row): string {
		return slugify(row.slug.trim() || row.title).slice(0, 200).replace(/-+$/, '');
	}

	function rowIssue(row: Row): string {
		const normalized = normalizedSlug(row);
		if (row.unavailable) return row.unavailable;
		if (!row.title.trim()) return 'Enter a title.';
		if ([...row.title.trim()].length > 200) return 'Titles can be at most 200 characters.';
		if (!normalized) return 'Enter a slug using letters or numbers.';
		if ((row.slug_taken && normalized === row.originalSlug) || draftSlugs.has(normalized)) return 'This slug is already in use.';
		if (row.selected && (selectedSlugs.get(normalized) ?? 0) > 1) return 'Another selected post uses this slug.';
		return '';
	}

	function chooseFile(event: Event) {
		file = (event.currentTarget as HTMLInputElement).files?.[0];
		rows = [];
		serverErrors = {};
		skipped = 0;
		page = 0;
		previewId = null;
		error = '';
	}

	async function reviewExport() {
		if (!file) return;
		error = '';
		if (file.size > MAX_FILE_BYTES) {
			error = 'Choose an export file up to 16 MiB.';
			return;
		}
		const extension = file.name.toLowerCase().split('.').pop();
		if (extension !== 'json' && extension !== 'xml') {
			error = 'Choose a Ghost .json or a WordPress .xml file.';
			return;
		}
		busy = true;
		rows = [];
		page = 0;
		previewId = null;
		serverErrors = {};
		try {
			const review = await previewBlogExport(file, extension === 'json' ? 'ghost' : 'wordpress', sourceUrl);
			skipped = review.skipped;
			rows = review.posts.map((post, id) => ({
				...post, id, originalSlug: post.slug, selected: false, imported: false
			}));
		} catch (err) {
			error = readableError(err);
		} finally {
			busy = false;
		}
	}

	function readableError(err: unknown) {
		if (err instanceof ApiError && err.details) {
			return Object.values(err.details).join(' ');
		}
		return err instanceof Error ? err.message : 'The export could not be imported.';
	}

	function selectReady() {
		let count = selected.length;
		const seen = new Set(selected.map(normalizedSlug));
		for (const row of remaining) {
			if (count >= MAX_BATCH) break;
			const slug = normalizedSlug(row);
			if (!row.selected && !rowIssue(row) && !serverErrors[row.id]?.length && !seen.has(slug)) {
				row.selected = true;
				seen.add(slug);
				count++;
			}
		}
	}

	async function saveDrafts() {
		if (busy || !selected.length || selected.length > MAX_BATCH || selected.some(rowIssue)) return;
		const batch = [...selected];
		busy = true;
		error = '';
		serverErrors = {};
		try {
			const posts: ExportImportPost[] = [];
			for (const row of batch) {
				try {
					posts.push({
						title: row.title, slug: row.slug, excerpt: row.excerpt,
						categories: row.categories, tags: row.tags,
						...convertImportedHTML(row.content_html)
					});
				} catch {
					serverErrors[row.id] = ['The body could not be converted into editable content.'];
				}
			}
			if (Object.keys(serverErrors).length) {
				error = 'Review the highlighted posts or remove them from the selection.';
				const first = remaining.findIndex((row) => serverErrors[row.id]?.length);
				if (first >= 0) page = Math.floor(first / PAGE_SIZE);
				return;
			}
			const result = await importBlogExport(posts);
			imported = [...imported, ...result.posts];
			for (const row of batch) {
				row.imported = true;
				row.selected = false;
			}
			previewId = null;
			page = Math.min(page, pageCount - 1);
		} catch (err) {
			if (err instanceof ApiError && err.details) {
				const other: string[] = [];
				for (const [key, message] of Object.entries(err.details)) {
					const match = /^(\d+)\./.exec(key);
					const row = match && batch[Number(match[1])];
					if (row) {
						serverErrors[row.id] = [...(serverErrors[row.id] ?? []), message];
						if (key.endsWith('.slug') && message === 'This slug is already in use.') {
							row.slug_taken = true;
							row.originalSlug = normalizedSlug(row);
						}
					} else {
						other.push(message);
					}
				}
				error = other.join(' ') || 'Review the highlighted posts and try again.';
				const first = remaining.findIndex((row) => serverErrors[row.id]?.length);
				if (first >= 0) page = Math.floor(first / PAGE_SIZE);
			} else {
				error = readableError(err);
			}
		} finally {
			busy = false;
		}
	}
</script>

<svelte:head><title>Import blog export · PocketPress</title></svelte:head>

<header class="mb-6 pt-2">
	<h1 class="pp-page-title">Import Ghost or WordPress</h1>
	<p class="mt-2 text-sm text-stone-500">Review a blog export and choose which posts to save as drafts.</p>
</header>

<form class="mb-6 grid max-w-3xl gap-4 rounded border border-stone-200 p-5 sm:grid-cols-2"
	onsubmit={(event) => { event.preventDefault(); void reviewExport(); }}>
	<div class="space-y-2">
		<Label for="blog-export">Export file</Label>
		<input id="blog-export" type="file" accept=".json,.xml,application/json,application/xml,text/xml"
			onchange={chooseFile} disabled={busy} class="block w-full text-sm" />
		<p class="text-xs text-stone-500">Ghost JSON or WordPress XML. Up to 16 MiB and 2,000 posts.</p>
	</div>
	<div class="space-y-2">
		<Label for="blog-source-url">Original site URL <span class="font-normal text-stone-500">(optional)</span></Label>
		<Input id="blog-source-url" type="url" bind:value={sourceUrl} disabled={busy} placeholder="https://old-blog.example" />
		<p class="text-xs text-stone-500">Use this if relative links or images need a source address.</p>
	</div>
	<div><Button type="submit" disabled={!file || busy}>Review export</Button></div>
</form>

{#if error}<p role="alert" class="mb-4 text-sm text-destructive">{error}</p>{/if}
{#if busy}<p role="status" class="mb-4 text-sm text-stone-600">Working on your import…</p>{/if}

{#if imported.length}
	<section aria-label="Imported drafts" class="mb-6 rounded border border-stone-200 px-5 py-4">
		<h2 class="font-medium" role="status">{imported.length} {imported.length === 1 ? 'draft' : 'drafts'} created</h2>
		<ul class="mt-2 flex flex-wrap gap-x-5 gap-y-2 text-sm">
			{#each imported as post (post.id)}
				<li><a class="underline underline-offset-2" href={'/posts/' + post.id}>{post.title}</a></li>
			{/each}
		</ul>
	</section>
{/if}

{#if rows.length}
	<section aria-label="Posts to import" aria-busy={busy} class="max-w-5xl space-y-4">
		<div class="flex flex-wrap items-center justify-between gap-3">
			<p class="text-sm text-stone-600">
				{remaining.length} posts left · {selected.length} selected
				{#if skipped} · {skipped} non-post or discarded items skipped{/if}
			</p>
			<div class="flex flex-wrap items-center gap-2">
				<Button variant="ghost" disabled={busy || !selected.length} onclick={() => { for (const row of selected) row.selected = false; }}>Clear selection</Button>
				<Button disabled={busy || !remaining.length || selected.length >= MAX_BATCH} onclick={selectReady}>Select ready posts</Button>
				<Button variant="primary" disabled={busy || !selected.length || selected.length > MAX_BATCH || selected.some(rowIssue)} onclick={saveDrafts}>
					{selected.length ? 'Create ' + selected.length + (selected.length === 1 ? ' draft' : ' drafts') : 'Create drafts'}
				</Button>
			</div>
		</div>
		{#if remaining.length}
			<p class="text-xs text-stone-500">Import up to 100 posts at a time. Images keep their source URLs.</p>
			<div class="divide-y divide-stone-200 rounded border border-stone-200">
				{#each visibleRows as row (row.id)}
					{@const issue = rowIssue(row)}
					<div class="space-y-3 p-4">
						<div class="flex flex-wrap items-center gap-3">
							<label class="flex min-w-0 flex-1 items-center gap-3 text-sm">
								<input type="checkbox" bind:checked={row.selected} disabled={busy || !!row.unavailable || (!row.selected && selected.length >= MAX_BATCH)} />
								<span class="min-w-0 break-words">{row.title || row.slug || 'Untitled post'}</span>
							</label>
							<Button variant="ghost" size="sm" aria-expanded={previewId === row.id}
								onclick={() => (previewId = previewId === row.id ? null : row.id)}>
								{previewId === row.id ? 'Close preview' : 'Preview'}
							</Button>
						</div>
						{#if issue || serverErrors[row.id]?.length}
							<p class="text-sm text-destructive">{issue || serverErrors[row.id]?.join(' ')}</p>
						{/if}
						{#if previewId === row.id}
							<div class="grid gap-3 sm:grid-cols-2">
								<div class="space-y-1">
									<Label for={'export-title-' + row.id}>Title</Label>
									<Input id={'export-title-' + row.id} bind:value={row.title} oninput={() => delete serverErrors[row.id]} disabled={busy} />
								</div>
								<div class="space-y-1">
									<Label for={'export-slug-' + row.id}>Slug</Label>
									<Input id={'export-slug-' + row.id} bind:value={row.slug} oninput={() => delete serverErrors[row.id]} disabled={busy} />
								</div>
							</div>
							{#if row.excerpt}<p class="text-sm text-stone-600">{row.excerpt}</p>{/if}
							{#if row.categories.length}<p class="break-words text-sm"><strong>Categories</strong> {row.categories.join(', ')}</p>{/if}
							{#if row.tags.length}<p class="break-words text-sm"><strong>Tags</strong> {row.tags.join(', ')}</p>{/if}
							{#if row.warnings.length}
								<ul class="list-inside list-disc text-sm text-stone-600">
									{#each row.warnings as warning}<li>{warning}</li>{/each}
								</ul>
							{/if}
							{#if row.content_html}
								<iframe title="Post content preview" sandbox="" referrerpolicy="no-referrer"
									srcdoc={'<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer"><meta http-equiv="Content-Security-Policy" content="default-src &apos;none&apos;; img-src https: http:; form-action &apos;none&apos;; base-uri &apos;none&apos;">' + row.content_html}
									class="h-64 w-full rounded border border-stone-200 bg-white"></iframe>
							{/if}
						{/if}
					</div>
				{/each}
			</div>
			{#if pageCount > 1}
				<nav aria-label="Export pages" class="flex items-center gap-3 text-sm">
					<Button disabled={page === 0 || busy} onclick={() => { page--; previewId = null; }}>Previous</Button>
					<span>Page {page + 1} of {pageCount}</span>
					<Button disabled={page + 1 >= pageCount || busy} onclick={() => { page++; previewId = null; }}>Next</Button>
				</nav>
			{/if}
		{/if}
	</section>
{/if}
