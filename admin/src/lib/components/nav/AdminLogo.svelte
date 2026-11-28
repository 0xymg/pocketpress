<script lang="ts">
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { auth } from '$lib/auth.svelte';
	import { cn } from '$lib/utils.js';

	let { class: className }: { class?: string } = $props();
	let failedLogo = $state('');
	const url = $derived(auth.branding.logo?.url);
</script>

{#if url && url !== failedLogo}
	{#key url}
		<img src={url} alt="" class={cn('h-7 max-w-24 shrink-0 object-contain', className)} onerror={() => { failedLogo = url; }} />
	{/key}
{:else}
	<span class={cn('grid size-7 shrink-0 place-items-center rounded-md border border-stone-200 bg-card text-primary', className)} aria-hidden="true">
		<Icon name="page" class="size-[17px]" />
	</span>
{/if}
