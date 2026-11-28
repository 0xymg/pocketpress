<script lang="ts">
	import { goto } from '$app/navigation';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import {
		ApiError, previewMarkdownImport, importMarkdown,
		type MarkdownImportPayload, type MarkdownImportPreview
	} from '$lib/api';
	import { convertMarkdown, MAX_MARKDOWN_BYTES } from '$lib/markdown-import';

	let filename = $state('');
	let source = $state('');
	let converted = $state<{ content_json: string; content_html: string } | null>(null);
	let title = $state('');
	let slug = $state('');
	let preview = $state<MarkdownImportPreview | null>(null);
	let busy = $state(false);
	let saving = $state(false);
	let errorMessage = $state('');
	let fieldErrors = $state<Record<string, string>>({});
	const canSave = $derived(!!preview && !!converted && !busy && !saving && !errorMessage &&
		title === preview.title && slug === preview.slug && Object.keys(fieldErrors).length === 0);

	function payload(): MarkdownImportPayload {
		if (!converted) throw new Error('Choose a Markdown file first.');
		return { filename, markdown: source, ...converted };
	}

	function showError(error: unknown) {
		errorMessage = error instanceof Error ? error.message : 'Unable to import Markdown.';
		fieldErrors = error instanceof ApiError ? (error.details ?? {}) : {};
	}

	async function review(overrides = true) {
		busy = true;
		errorMessage = '';
		try {
			const { preview: next } = await previewMarkdownImport({
				...payload(), ...(overrides ? { title, slug } : {})
			});
			preview = next;
			title = next.title;
			slug = next.slug;
			fieldErrors = next.errors;
		} catch (error) { showError(error); }
		finally { busy = false; }
	}

	async function chooseFile(event: Event) {
		const file = (event.currentTarget as HTMLInputElement).files?.[0];
		if (!file) return;
		preview = null;
		converted = null;
		errorMessage = '';
		fieldErrors = {};
		busy = true;
		try {
			if (!/\.(md|markdown)$/i.test(file.name)) throw new Error('Choose a .md or .markdown file.');
			if (file.size > MAX_MARKDOWN_BYTES) throw new Error('Markdown files must be at most 1 MiB.');
			filename = file.name;
			try { source = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer()); }
			catch { throw new Error('Markdown must be UTF-8 text.'); }
			converted = convertMarkdown(source);
			await review(false);
		} catch (error) { showError(error); }
		finally { busy = false; }
	}

	async function saveDraft() {
		if (!canSave) return;
		saving = true;
		errorMessage = '';
		try {
			const { post } = await importMarkdown({ ...payload(), title, slug });
			await goto(`/posts/${post.id}`);
		} catch (error) { showError(error); }
		finally { saving = false; }
	}
</script>

<svelte:head><title>Import Markdown · PocketPress</title></svelte:head>

<header class="mb-8 pt-2">
	<h1 class="pp-page-title">Import Markdown</h1>
	<p class="mt-2 text-sm text-stone-500">Review a file, then create a new draft. Existing posts stay untouched.</p>
</header>

<div class="max-w-4xl space-y-6">
	<div class="space-y-2 rounded-md border border-stone-200 p-5">
		<Label for="markdown-file">Markdown file</Label>
		<input id="markdown-file" type="file" accept=".md,.markdown,text/markdown" onchange={chooseFile}
			disabled={busy || saving} class="block w-full text-sm" />
		<p class="text-xs text-stone-500">UTF-8, up to 1 MiB. Optional YAML frontmatter: title, slug, excerpt, categories and tags.</p>
		<p class="text-xs text-stone-500">Supports headings, emphasis, lists, quotes, links, code blocks and standalone images. Raw HTML is treated as text.</p>
	</div>
	{#if busy}<p role="status" class="text-sm text-stone-500">Preparing preview…</p>{/if}
	{#if errorMessage}<p role="alert" class="text-sm text-destructive">{errorMessage}</p>{/if}
	{#if Object.keys(fieldErrors).length > 0}
		<div role="alert" class="rounded-md border border-red-200 p-4 text-sm text-destructive">
			<ul class="list-inside list-disc">
				{#each Object.entries(fieldErrors) as [field, message] (field)}<li>{field}: {message}</li>{/each}
			</ul>
		</div>
	{/if}
	{#if preview}
		<section class="space-y-5 rounded-md border border-stone-200 p-5" aria-label="Import review">
			<p class="text-xs text-stone-500">{filename} · Will be saved as a draft under your account.</p>
			<div class="grid gap-4 sm:grid-cols-2">
				<div class="space-y-1.5">
					<Label for="import-title">Title</Label>
					<Input id="import-title" bind:value={title} disabled={busy || saving} aria-invalid={!!fieldErrors.title} />
				</div>
				<div class="space-y-1.5">
					<Label for="import-slug">Slug</Label>
					<Input id="import-slug" bind:value={slug} disabled={busy || saving} aria-invalid={!!fieldErrors.slug} />
				</div>
			</div>
			{#if preview.excerpt}<p class="text-sm text-stone-600">{preview.excerpt}</p>{/if}
			{#each [{ label: 'Categories', terms: preview.categories }, { label: 'Tags', terms: preview.tags }] as group (group.label)}
				{#if group.terms.length > 0}
					<div class="text-sm"><h2 class="mb-2 font-medium">{group.label}</h2>
						<ul class="flex flex-wrap gap-2">
							{#each group.terms as term (term.slug)}
								<li class="rounded bg-stone-100 px-2 py-1">{term.name} <span class="text-xs text-stone-500">({term.existing_id ? 'existing' : 'will be created'})</span></li>
							{/each}
						</ul>
					</div>
				{/if}
			{/each}
			{#if preview.warnings.length > 0}
				<ul class="list-inside list-disc space-y-1 text-sm text-stone-600">
					{#each preview.warnings as warning}<li>{warning}</li>{/each}
				</ul>
			{/if}
			<h2 class="text-sm font-medium">Content preview</h2>
			<iframe title="Markdown preview" sandbox="" referrerpolicy="no-referrer"
				srcdoc={`<!doctype html><html><head><meta charset="utf-8"><meta name="referrer" content="no-referrer"></head><body>${preview.content_html}</body></html>`}
				class="h-96 w-full rounded border border-stone-200 bg-white"></iframe>
			<div class="flex flex-wrap items-center gap-3">
				<Button variant="primary" onclick={saveDraft} disabled={!canSave}>{saving ? 'Creating draft…' : 'Create draft'}</Button>
				<Button onclick={() => review()} disabled={busy || saving}>Refresh preview</Button>
				<Button href="/posts" variant="ghost">Cancel</Button>
			</div>
			{#if title !== preview.title || slug !== preview.slug}
				<p class="text-xs text-stone-500">Refresh the preview to validate your changes before importing.</p>
			{/if}
		</section>
	{/if}
</div>
