<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Textarea } from '$lib/components/ui/textarea/index.js';
	import { ApiError, createPreviewToken, getPost, getWorkingDraft, listCustomFieldGroups, previewWorkingDraft, type PostFull } from '$lib/api';
	import { listReviews, publishReview, requestReviewChanges, type EditorialReview } from '$lib/reviews';
	import PrepublishChecklist from '$lib/components/posts/PrepublishChecklist.svelte';
	import { postPrepublishIssues, type PrepublishIssue } from '$lib/components/posts/prepublish-checklist';

	let reviews = $state<EditorialReview[]>([]);
	let filter = $state<EditorialReview['status']>('pending');
	let selected = $state<EditorialReview | null>(null);
	let inspection = 0;
	let post = $state<PostFull | null>(null);
	let issues = $state<PrepublishIssue[]>([]);
	let previewUrl = $state('');
	let note = $state('');
	let showNote = $state(false);
	let loading = $state(true);
	let detailsLoading = $state(false);
	let acting = $state(false);
	let error = $state('');
	let notice = $state('');
	const visible = $derived(reviews.filter((r) => r.status === filter));
	const filters = [
		{ value: 'pending', label: 'Awaiting review' },
		{ value: 'changes_requested', label: 'Changes requested' }
	] as const;
	const editorHref = (item: EditorialReview) => `/${item.kind === 'page' ? 'pages' : 'posts'}/${encodeURIComponent(item.content_id)}`;

	function message(err: unknown) {
		if (err instanceof ApiError && err.details) return Object.values(err.details).join(' ');
		return err instanceof Error ? err.message : 'Could not load the review queue.';
	}

	async function refresh() {
		loading = true;
		try {
			reviews = (await listReviews()).reviews;
		} catch (err) {
			error = message(err);
		} finally {
			loading = false;
		}
	}
	onMount(refresh);

	function close() {
		inspection++;
		selected = null;
		post = null;
		issues = [];
		previewUrl = '';
		showNote = false;
		note = '';
	}

	async function inspect(review: EditorialReview) {
		close();
		const request = inspection;
		selected = review;
		detailsLoading = true;
		error = '';
		notice = '';
		try {
			const [draft, definitions] = await Promise.all([
				review.working_copy ? getWorkingDraft(review.content_id) : getPost(review.content_id),
				listCustomFieldGroups(review.kind)
			]);
			if (request !== inspection) return;
			if (!draft) throw new Error('This draft is no longer available. Refresh the queue.');
			issues = postPrepublishIssues(draft.post, definitions.groups);
			post = draft.post;
			const preview = await (review.working_copy ? previewWorkingDraft : createPreviewToken)(review.content_id);
			if (request === inspection) previewUrl = preview.preview_url ?? '';
		} catch (err) {
			if (request === inspection) error = message(err);
		} finally {
			if (request === inspection) detailsLoading = false;
		}
	}

	async function decide(review: EditorialReview, publish: boolean) {
		acting = true;
		error = '';
		try {
			if (publish) {
				await publishReview(review);
				notice = `Published “${review.title}”.`;
			} else {
				await requestReviewChanges(review, note);
				notice = 'Changes requested.';
			}
			close();
			await refresh();
		} catch (err) {
			error = message(err);
			if (err instanceof ApiError && err.status === 409) {
				close();
				await refresh();
			}
		} finally {
			acting = false;
		}
	}
</script>

<section class="mx-auto w-full max-w-7xl space-y-5 text-foreground compact:space-y-3">
	<header class="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-4 compact:pb-3">
		<h1 class="pp-page-title">Review queue</h1>
		<div class="flex flex-wrap gap-2">
			<Button variant="outline" size="sm" href="/reviews/approvals">Post approvals</Button>
			<Button variant="outline" size="sm" disabled={loading || acting} onclick={() => { close(); error = ''; notice = ''; void refresh(); }}>Refresh</Button>
		</div>
	</header>
	<div class="flex flex-wrap gap-x-4 gap-y-1 border-b border-border" role="group" aria-label="Review status">
		{#each filters as option}
			<button aria-pressed={filter === option.value} disabled={acting} class={`group -mb-px flex items-center gap-1.5 border-b-2 px-0.5 py-2 text-[13px] transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 compact:py-1.5 ${filter === option.value ? 'border-foreground font-medium text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'}`}
				onclick={() => { filter = option.value; close(); error = ''; notice = ''; }}>
				{option.label} <span class="rounded border border-border px-1 font-mono text-[10px] leading-[1.45] tabular-nums">{reviews.filter((r) => r.status === option.value).length}</span>
			</button>
		{/each}
	</div>
	{#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
	{#if notice}<p role="status" class="text-sm">{notice}</p>{/if}
	{#if loading}
		<p role="status" class="text-sm text-muted-foreground">Loading reviews…</p>
	{:else if visible.length === 0 && !error}
		<p class="rounded-md border border-border bg-card px-4 py-6 text-[13px] text-muted-foreground compact:px-3 compact:py-4">
			{filter === 'pending' ? 'No drafts are awaiting review.' : 'No drafts have outstanding feedback.'}
		</p>
	{:else}
		<ul class="divide-y divide-border rounded-md border border-border bg-card text-card-foreground">
			{#each visible as item (item.id)}
				<li class="px-4 py-3.5 compact:px-3 compact:py-2.5">
					<div class="flex flex-wrap items-center justify-between gap-3">
						<div class="min-w-0">
							<h2 class="break-words text-[14px] leading-5 font-medium tracking-tight">{item.title}</h2>
							<p class="mt-1 text-xs text-muted-foreground">
								{item.kind === 'page' ? 'Page' : 'Post'}{item.working_copy ? ' update' : ''} · {item.submitted_by}{item.submitted_by_agent ? ' (agent)' : ''}
								· <time class="tabular-nums" datetime={item.submitted_at}>{new Date(item.submitted_at).toLocaleString()}</time>
							</p>
						</div>
						<div class="flex gap-2">
							<Button variant="ghost" size="sm" href={editorHref(item)}>Open editor</Button>
							{#if selected?.id === item.id}
								<Button variant="outline" size="sm" disabled={acting} onclick={close}>Close</Button>
							{:else}
								<Button variant="outline" size="sm" disabled={acting} onclick={() => inspect(item)}>View draft</Button>
							{/if}
						</div>
					</div>
					{#if item.note}<p class="mt-3 whitespace-pre-wrap break-words border-l-2 border-border bg-muted/45 px-3 py-2 text-[13px]">{item.note}</p>{/if}
					{#if selected?.id === item.id}
						<div class="mt-4 space-y-3.5 border-t border-border pt-4 compact:mt-3 compact:space-y-3 compact:pt-3" aria-label="Draft review">
							{#if detailsLoading}
								<p role="status" class="text-sm text-muted-foreground">Loading draft…</p>
							{:else if post}
								<div class="flex flex-wrap items-center justify-between gap-3">
									<h3 class="text-sm font-semibold">Saved draft</h3>
									{#if previewUrl}<Button href={previewUrl} target="_blank" rel="noopener noreferrer" variant="outline" size="sm">Preview on site <span aria-hidden="true">↗</span></Button>{/if}
								</div>
								{#if post.excerpt}<p class="break-words text-sm text-muted-foreground">{post.excerpt}</p>{/if}
								{#if post.content_html.trim()}
									<iframe class="h-64 w-full rounded border border-border bg-card compact:h-52" title={`Saved draft body for ${item.title}`} sandbox="" referrerpolicy="no-referrer"
										srcdoc={'<!doctype html><meta name="referrer" content="no-referrer"><style>:root{color-scheme:light dark}body{background:Canvas;color:CanvasText;font:15px/1.65 system-ui,sans-serif;margin:1rem;overflow-wrap:anywhere}img{max-width:100%;height:auto}</style>' + post.content_html}></iframe>
								{/if}
								<PrepublishChecklist {issues} editorHref={editorHref(item)} />
								{#if item.status === 'pending'}
									{#if showNote}
										<label class="block text-sm font-medium" for={'review-note-' + item.id}>What needs to change?</label>
										<Textarea id={'review-note-' + item.id} bind:value={note} maxlength={2000} rows={3} />
										<div class="flex gap-2">
											<Button variant="primary" size="sm" disabled={acting || !note.trim()} onclick={() => decide(item, false)}>Send feedback</Button>
											<Button variant="ghost" size="sm" disabled={acting} onclick={() => { showNote = false; }}>Cancel</Button>
										</div>
									{:else}
										<div class="flex flex-wrap justify-end gap-2">
											<Button variant="outline" size="sm" disabled={acting} onclick={() => { showNote = true; }}>Request changes</Button>
											<Button variant="primary" size="sm" disabled={acting || issues.some((issue) => issue.required)} onclick={() => decide(item, true)}>Approve and publish</Button>
										</div>
									{/if}
								{/if}
							{/if}
						</div>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</section>
