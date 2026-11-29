<script lang="ts">
	import defaultLogo from '$lib/assets/pocketpress-rounded.svg';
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
	<img src={defaultLogo} alt="" class={cn('h-7 w-auto shrink-0 object-contain', className)} />
{/if}
