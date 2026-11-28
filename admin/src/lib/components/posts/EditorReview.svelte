<script lang="ts">
	import { Button } from '$lib/components/ui/button/index.js';
	import { getReview, submitReview, type EditorialReview } from '$lib/reviews';

	let { id, disabled }: { id: string; disabled: boolean } = $props();
	let review = $state<EditorialReview | null>(null);
	let loading = $state(true);
	let submitting = $state(false);
	let error = $state('');
	let attempt = $state(0);

	$effect(() => {
		attempt;
		let current = true;
		loading = true;
		error = '';
		getReview(id).then((result) => {
			if (current) review = result.review;
		}).catch((err) => {
			if (current) error = err instanceof Error ? err.message : 'Unable to load review.';
		}).finally(() => {
			if (current) loading = false;
		});
		return () => { current = false; };
	});

	async function submit() {
		if (disabled || loading || submitting) return;
		submitting = true;
		error = '';
		try {
			review = (await submitReview(id)).review;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Unable to submit for review.';
		} finally {
			submitting = false;
		}
	}
</script>

<div class="space-y-2 border-t border-stone-100 px-3.5 py-3 text-[13px] compact:px-2.5 compact:py-2">
	{#if review}
		<div class="flex flex-wrap items-baseline justify-between gap-2">
			<span class="font-medium text-stone-800">{review.status === 'pending' ? 'Awaiting review' : 'Changes requested'}</span>
			<a class="text-xs text-stone-600 underline underline-offset-2 hover:text-primary" href="/reviews">Review queue</a>
		</div>
		{#if review.note}<p class="whitespace-pre-wrap break-words text-xs text-stone-600">{review.note}</p>{/if}
	{/if}
	{#if error}
		<p role="alert" class="text-xs text-destructive">{error}</p>
		<Button variant="outline" size="sm" onclick={() => attempt++}>Retry review</Button>
	{:else if !loading && review?.status !== 'pending'}
		<Button variant="outline" size="sm" disabled={disabled || submitting} onclick={submit}>
			{submitting ? 'Submitting…' : review ? 'Resubmit for review' : 'Submit for review'}
		</Button>
	{/if}
</div>
