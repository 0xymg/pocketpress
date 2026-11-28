<script lang="ts">
	import { onDestroy } from 'svelte';
	import MediaPicker from '$lib/components/media/MediaPicker.svelte';
	import AdminLogo from '$lib/components/nav/AdminLogo.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import SettingsRow from '$lib/components/settings/SettingsRow.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { ApiError, setAdminLogo } from '$lib/api';
	import { auth } from '$lib/auth.svelte';
	import { mediaPicker } from '$lib/media-picker-state.svelte';

	let { adminTitle = $bindable(), titleError, formId }: {
		adminTitle: string;
		titleError?: string;
		formId: string;
	} = $props();

	let picking = $state(false);
	let saving = $state(false);
	let error = $state('');
	let message = $state('');

	async function saveLogo(id: string | null) {
		saving = true;
		message = '';
		error = '';
		try {
			const { branding } = await setAdminLogo(id);
			auth.branding = { ...auth.branding, logo: branding.logo };
			message = id === null ? 'Default logo restored.' : 'Admin logo updated.';
		} catch (err) {
			error = err instanceof ApiError ? (err.details?.logo_id ?? err.message) : 'Unable to update the admin logo.';
		} finally {
			saving = false;
		}
	}

	async function chooseLogo() {
		picking = true;
		const media = await mediaPicker.pick();
		picking = false;
		if (media) await saveLogo(media.id);
	}

	onDestroy(() => {
		if (picking) mediaPicker.cancel();
	});
</script>

<SettingsSection title="Admin branding">
	<SettingsRow label="Logo" hint="Shown in the header, sign-in screen and browser tab.">
		<div class="flex flex-wrap items-center gap-2">
			<div class="mr-1 grid h-10 min-w-10 place-items-center rounded-md border border-border bg-background p-1.5">
				<AdminLogo class="h-6 max-w-24" />
			</div>
			<Button variant="outline" size="sm" disabled={picking || saving} onclick={chooseLogo}>
				{auth.branding.logo ? 'Change logo' : 'Choose logo'}
			</Button>
			{#if auth.branding.logo}
				<Button variant="ghost" size="sm" disabled={picking || saving} onclick={() => saveLogo(null)}>Restore default logo</Button>
			{/if}
		</div>
		{#if error}
			<p class="text-xs text-destructive" role="alert">{error}</p>
		{:else if saving || message}
			<p class="text-xs text-muted-foreground" role="status">{saving ? 'Saving logo…' : message}</p>
		{/if}
	</SettingsRow>
	<SettingsRow label="Admin title" control="settings-admin-title">
		<Input id="settings-admin-title" form={formId} bind:value={adminTitle} aria-invalid={!!titleError}
			aria-describedby={titleError ? 'settings-admin-title-error' : undefined} />
		{#if titleError}<p id="settings-admin-title-error" class="text-xs text-destructive">{titleError}</p>{/if}
	</SettingsRow>
</SettingsSection>

<MediaPicker />
