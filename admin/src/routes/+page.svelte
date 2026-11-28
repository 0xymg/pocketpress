<script lang="ts">
	import { fetchHealth, listPosts, type HealthStatus, type PostSummary } from '$lib/api';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import PostStatusBadge from '$lib/components/posts/PostStatusBadge.svelte';

	type Status = 'pending' | 'success' | 'error';

	let health = $state<HealthStatus | null>(null);
	let healthStatus = $state<Status>('pending');
	let healthError = $state('');

	let draftCount = $state<number | null>(null);
	let scheduledCount = $state<number | null>(null);
	let publishedCount = $state<number | null>(null);
	let archivedCount = $state<number | null>(null);
	let recent = $state<PostSummary[]>([]);
	let postsStatus = $state<Status>('pending');
	const counts = $derived([
		{ label: 'Published', value: publishedCount },
		{ label: 'Drafts', value: draftCount },
		{ label: 'Scheduled', value: scheduledCount },
		{ label: 'Archived', value: archivedCount }
	]);

	$effect(() => {
		let cancelled = false;

		fetchHealth()
			.then((result) => {
				if (cancelled) return;
				health = result;
				healthStatus = 'success';
			})
			.catch((err: unknown) => {
				if (cancelled) return;
				healthError = err instanceof Error ? err.message : '';
				healthStatus = 'error';
			});

		Promise.all([
			listPosts({ status: 'draft', per_page: 1 }),
			listPosts({ status: 'scheduled', per_page: 1 }),
			listPosts({ status: 'published', per_page: 1 }),
			listPosts({ status: 'archived', per_page: 1 }),
			listPosts({ per_page: 5 })
		])
			.then(([drafts, scheduled, published, archived, recentResult]) => {
				if (cancelled) return;
				draftCount = drafts.meta.total_items;
				scheduledCount = scheduled.meta.total_items;
				publishedCount = published.meta.total_items;
				archivedCount = archived.meta.total_items;
				recent = recentResult.posts;
				postsStatus = 'success';
			})
			.catch(() => {
				if (cancelled) return;
				postsStatus = 'error';
			});

		return () => {
			cancelled = true;
		};
	});

	function formatDate(iso: string): string {
		const date = new Date(iso);
		if (Number.isNaN(date.getTime())) return '';
		return date.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });
	}
</script>
<section class="mx-auto w-full max-w-7xl space-y-6 text-foreground compact:space-y-4">
	<header class="flex flex-wrap items-center justify-between gap-3">
		<h1 class="pp-page-title">Dashboard</h1>
		<Button href="/posts/new" variant="primary"><Icon name="plus" />New post</Button>
	</header>

	<dl aria-label="Post counts" class="grid grid-cols-2 gap-px overflow-hidden rounded-lg border border-border bg-border sm:grid-cols-4">
		{#each counts as { label, value } (label)}
			<div class="flex min-w-0 items-baseline justify-between gap-2 bg-card px-3.5 py-3.5 sm:px-4.5 compact:px-3 compact:py-2.5">
				<dt class="text-xs font-medium text-muted-foreground">{label}</dt>
				<dd class="text-xl leading-none font-medium tracking-tight tabular-nums compact:text-lg">{value ?? (postsStatus === 'error' ? '—' : '…')}</dd>
			</div>
		{/each}
	</dl>

	<section aria-labelledby="recently-edited" class="space-y-3">
		<div class="flex items-center justify-between gap-3">
			<h2 id="recently-edited" class="text-[15px] font-semibold tracking-tight">Recently edited</h2>
			<Button href="/posts" variant="outline" size="sm">
				View posts <Icon name="navArrowRight" />
			</Button>
		</div>
		<div class="overflow-hidden rounded-lg border border-border bg-card">
			{#if postsStatus === 'pending'}
				<p role="status" class="px-4 py-7 text-sm text-muted-foreground">Loading posts…</p>
			{:else if postsStatus === 'error'}
				<p role="alert" class="px-4 py-7 text-sm text-destructive">Unable to load posts.</p>
			{:else if recent.length === 0}
				<p class="px-4 py-7 text-sm text-muted-foreground">
					No posts yet. <a href="/posts/new" class="rounded-sm font-medium text-foreground underline underline-offset-4 focus-visible:outline-1 focus-visible:outline-offset-2">Write your first.</a>
				</p>
			{:else}
				<table class="w-full table-fixed text-left" aria-labelledby="recently-edited">
					<thead class="border-b border-border bg-muted/60 text-xs text-muted-foreground">
						<tr>
							<th scope="col" class="px-4 py-2 font-medium">Title</th>
							<th scope="col" class="w-24 px-3 py-2 font-medium sm:w-32">Status</th>
							<th scope="col" class="hidden w-36 py-2 pr-4 text-right font-medium sm:table-cell">Updated</th>
						</tr>
					</thead>
					<tbody class="divide-y divide-border">
						{#each recent as post (post.id)}
							<tr class="transition-colors hover:bg-muted focus-within:bg-muted">
								<td class="px-4 py-3 compact:py-2">
									<a href={`/${post.kind === 'page' ? 'pages' : 'posts'}/${post.id}`}
										class="block truncate rounded-sm text-[13px] font-medium text-foreground underline-offset-4 hover:underline focus-visible:outline-1 focus-visible:outline-offset-2">{post.title}</a>
									<time datetime={post.updated_at} class="mt-0.5 block text-[11px] text-muted-foreground sm:hidden">{formatDate(post.updated_at)}</time>
								</td>
								<td class="px-3 py-3 compact:py-2"><PostStatusBadge status={post.status} /></td>
								<td class="hidden pr-4 text-right text-xs tabular-nums text-muted-foreground sm:table-cell">
									<time datetime={post.updated_at}>{formatDate(post.updated_at)}</time>
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/if}
		</div>
	</section>

	<div class="flex flex-wrap items-center gap-2 border-t border-border pt-3 text-xs text-muted-foreground">
		<span>API status</span>
		{#if healthStatus === 'pending'}
			<span>Checking…</span>
		{:else if healthStatus === 'error'}
			<span role="alert" class="max-w-full break-words text-destructive">Unable to reach the API{healthError ? `: ${healthError}` : ''}</span>
		{:else if health}
			<span class="inline-flex items-center gap-1.5 text-foreground">
				<span class={`size-1.5 rounded-full ${health.status === 'ok' ? 'bg-emerald-500' : 'bg-amber-500'}`} aria-hidden="true"></span>
				{health.status}
			</span>
			<span class="border-l border-border pl-2 font-mono text-[11px] tabular-nums">{health.version}</span>
		{/if}
	</div>
</section>
