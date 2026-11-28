<script lang="ts">
	import FormEditor from '../FormEditor.svelte';
	let { data }: { data: { id: string } } = $props();
</script>
{#key data.id}<FormEditor id={data.id} />{/key}
