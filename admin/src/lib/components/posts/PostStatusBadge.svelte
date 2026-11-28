<script lang="ts">
	import { Badge } from '$lib/components/ui/badge/index.js';
	import type { PostStatus } from '$lib/api';
	import { cn } from '$lib/utils';

	let { status }: { status: PostStatus } = $props();

	const dots: Record<PostStatus, string> = {
		draft: 'border border-dashed border-stone-500',
		published: 'bg-emerald-500',
		scheduled: 'bg-amber-500',
		archived: 'bg-stone-400'
	};
</script>

<Badge variant="outline" class="gap-1.5 rounded-md bg-card px-1.5 py-0.5 text-[11px] font-medium leading-[15px] text-stone-700 capitalize">
	<span class={cn('size-2 shrink-0 rounded-full', dots[status])} aria-hidden="true"></span>
	{status}
</Badge>
