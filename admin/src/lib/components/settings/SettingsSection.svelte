<script lang="ts">
	import type { Snippet } from 'svelte';

	let { title, children }: { title: string; children: Snippet } = $props();
	const heading = $props.id();
</script>

<section aria-labelledby={heading} class="@container min-w-0">
	<h2 id={heading} class="mb-2.5 text-sm font-semibold tracking-tight text-foreground compact:mb-2">{title}</h2>
	<div class="divide-y divide-border overflow-hidden rounded-lg border border-border bg-card">
		{@render children()}
	</div>
</section>
