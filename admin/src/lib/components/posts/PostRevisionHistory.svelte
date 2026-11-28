<script lang="ts">
	import { createEditor } from 'lexical';
	import { Dialog } from 'bits-ui';
	import { Button } from '$lib/components/ui/button/index.js';
	import { getPostRevision, listPostRevisions, type PostRevision, type PostRevisionSummary } from '$lib/api';
	import { POST_NODES } from './lexical/post-nodes';
	import { convertImportedHTML } from './lexical/import-html';
	import RevisionSnapshot from './RevisionSnapshot.svelte';

	let { postId, current, dirty, restoreBlocked, onClose, onRestore }: {
		postId: string;
		current: Pick<PostRevision, 'title' | 'excerpt' | 'content_html'>;
		dirty: boolean;
		restoreBlocked: string;
		onClose: () => void;
		onRestore: (revision: PostRevision) => void;
	} = $props();

	let history = $state<PostRevisionSummary[]>([]);
	let selectedId = $state('');
	let selected = $state<PostRevision | null>(null);
	let loadingHistory = $state(true);
	let loadingRevision = $state(false);
	let historyError = $state('');
	let revisionError = $state('');
	let restoreError = $state('');
	let confirmingRestore = $state(false);
	let historyAttempt = $state(0);
	let revisionAttempt = $state(0);
	const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'medium' });

	async function loadHistory(id: string, signal: AbortSignal) {
		loadingHistory = true;
		historyError = '';
		history = [];
		selectedId = '';
		selected = null;
		try {
			const { revisions } = await listPostRevisions(id, signal);
			if (signal.aborted) return;
			history = revisions;
			selectedId = revisions[0]?.id ?? '';
		} catch (error) {
			if (!signal.aborted) historyError = error instanceof Error ? error.message : 'Unable to load revisions.';
		} finally {
			if (!signal.aborted) loadingHistory = false;
		}
	}

	async function loadRevision(id: string, revisionId: string, signal: AbortSignal) {
		selected = null;
		loadingRevision = true;
		revisionError = '';
		restoreError = '';
		confirmingRestore = false;
		try {
			const { revision } = await getPostRevision(id, revisionId, signal);
			if (!signal.aborted) selected = revision;
		} catch (error) {
			if (!signal.aborted) revisionError = error instanceof Error ? error.message : 'Unable to load the revision.';
		} finally {
			if (!signal.aborted) loadingRevision = false;
		}
	}

	$effect(() => {
		historyAttempt;
		const controller = new AbortController();
		void loadHistory(postId, controller.signal);
		return () => controller.abort();
	});

	$effect(() => {
		revisionAttempt;
		if (!selectedId) return;
		const controller = new AbortController();
		void loadRevision(postId, selectedId, controller.signal);
		return () => controller.abort();
	});

	function restoreRevision() {
		if (!selected || restoreBlocked) return;
		if (dirty && !confirmingRestore) {
			confirmingRestore = true;
			return;
		}
		const revision = selected;
		const editor = createEditor({ nodes: POST_NODES, onError(error) { throw error; } });
		let validDocument = false;
		try {
			validDocument = !editor.parseEditorState(revision.content_json).isEmpty();
		} catch {
			// HTML-only revisions can be restored through the same converter as blog imports.
		}
		if (validDocument || !revision.content_html.trim()) {
			onRestore(revision);
			return;
		}
		try {
			onRestore({ ...revision, ...convertImportedHTML(revision.content_html) });
		} catch {
			restoreError = 'This revision could not be converted into editable content.';
			confirmingRestore = false;
		}
	}
</script>

<Dialog.Root open={true} onOpenChange={(open) => { if (!open) onClose(); }}>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content class="fixed top-1/2 left-1/2 z-60 flex max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-5xl -translate-x-1/2 -translate-y-1/2 flex-col rounded-xl border border-stone-200 bg-card shadow-lg">
			<header class="flex shrink-0 items-start justify-between gap-3 border-b border-stone-100 px-4 py-3.5">
				<div>
					<Dialog.Title class="text-base font-semibold text-stone-900">Revision history</Dialog.Title>
					<Dialog.Description class="mt-0.5 text-[13px] text-stone-600">
						Compare a saved revision with the current editor.
					</Dialog.Description>
				</div>
				<Dialog.Close>
					{#snippet child({ props })}
						<Button {...props} size="sm" variant="ghost">Close</Button>
					{/snippet}
				</Dialog.Close>
			</header>
			<div class="min-h-0 overflow-y-auto p-4">
				{#if loadingHistory}
					<p role="status" class="text-[13px] text-stone-600">Loading revisions…</p>
				{:else if historyError}
					<p role="alert" class="mb-2 text-[13px] text-destructive">{historyError}</p>
					<Button size="sm" variant="outline" onclick={() => { historyAttempt += 1; }}>Try again</Button>
				{:else if history.length === 0}
					<p class="text-[13px] text-stone-600">This post has no saved revisions.</p>
				{:else}
					<div class="grid items-start gap-4 md:grid-cols-[12.5rem_minmax(0,1fr)]">
						<ul aria-label="Saved revisions" class="max-h-40 space-y-1 overflow-y-auto rounded-lg border border-stone-200 p-1 md:max-h-[26rem]">
							{#each history as revision (revision.id)}
								<li>
									<button
										type="button"
										aria-pressed={selectedId === revision.id}
										class="flex w-full flex-col gap-0.5 rounded-md px-2.5 py-2 text-left text-[13px] text-stone-800 hover:bg-stone-50 focus-visible:outline-1 focus-visible:outline-primary aria-pressed:bg-accent"
										onclick={() => { selectedId = revision.id; }}
									>
										<span class="w-full truncate font-medium">{revision.title}</span>
										<time datetime={revision.created_at} class="text-xs text-stone-600">{dateFormat.format(new Date(revision.created_at))}</time>
										<span class="w-full truncate text-xs text-stone-600">{revision.editor_name}</span>
									</button>
								</li>
							{/each}
						</ul>
						<div class="min-w-0">
							{#if loadingRevision}
								<p role="status" class="text-[13px] text-stone-600">Loading revision…</p>
							{:else if revisionError}
								<p role="alert" class="mb-2 text-[13px] text-destructive">{revisionError}</p>
								<Button size="sm" variant="outline" onclick={() => { revisionAttempt += 1; }}>Try again</Button>
							{:else if selected}
								<div class="grid gap-3 sm:grid-cols-2">
									<RevisionSnapshot label="Current editor" snapshot={current} />
									<RevisionSnapshot label="Saved revision" snapshot={selected} />
								</div>
							{/if}
						</div>
					</div>
				{/if}
			</div>
			{#if selected}
				<footer class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-stone-100 px-4 py-3">
					{#if restoreError}
						<p role="alert" class="text-[13px] text-destructive">{restoreError}</p>
					{:else}
						<p class="text-[13px] text-stone-600">
							{restoreBlocked || (confirmingRestore ? 'Replace the unsaved title, excerpt and body with this revision?' : 'The revision loads into the editor. Save to apply it.')}
						</p>
					{/if}
					<div class="ml-auto flex flex-wrap gap-2">
						{#if confirmingRestore}
							<Button size="sm" variant="outline" onclick={() => { confirmingRestore = false; }}>Cancel</Button>
						{/if}
						<Button size="sm" variant="primary" disabled={!!restoreBlocked} onclick={restoreRevision}>
							{confirmingRestore ? 'Replace and restore' : 'Restore to editor'}
						</Button>
					</div>
				</footer>
			{/if}
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
