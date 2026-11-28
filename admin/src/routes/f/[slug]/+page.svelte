<script lang="ts">
	import HostedForm from './HostedForm.svelte';

	let { data }: { data: { slug: string } } = $props();
</script>

{#key data.slug}
	<HostedForm slug={data.slug} />
{/key}
