<script lang="ts">
	import { auth } from '$lib/auth.svelte';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import CustomFieldControls from './CustomFieldControls.svelte';
	import type { CustomFieldGroup, CustomFieldValue, PostKind } from '$lib/api';

	let { kind, groups, values, errors, change }: {
		kind: PostKind;
		groups: CustomFieldGroup[];
		values: Record<string, CustomFieldValue>;
		errors: Record<string, string>;
		change: (key: string, value: CustomFieldValue) => void;
	} = $props();
</script>

{#if auth.user?.role === 'owner'}
	<div class="flex justify-end">
		<a href={'/settings/custom-fields?kind=' + kind} target="_blank" rel="noopener noreferrer"
			class="inline-flex items-center gap-1.5 rounded px-1.5 py-1 text-xs text-muted-foreground hover:bg-muted hover:text-foreground focus-visible:underline">
			<Icon name="settings" class="size-3.5" />Manage custom fields<span class="sr-only"> (opens in a new tab)</span>
		</a>
	</div>
{/if}
{#each groups as group (group.id)}
	<section class="space-y-3 rounded-lg border border-stone-200 bg-card p-4">
		<h2 class="text-sm font-semibold">{group.name}</h2>
		<CustomFieldControls fields={group.fields} {values} {errors} {change} label={group.name} />
	</section>
{/each}
