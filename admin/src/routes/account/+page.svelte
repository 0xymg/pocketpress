<script lang="ts">
	import { tick, untrack } from 'svelte';
	import { ApiError, updateAccount, type AccountUpdate } from '$lib/api';
	import { auth } from '$lib/auth.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import SettingsRow from '$lib/components/settings/SettingsRow.svelte';
	import SettingsSection from '$lib/components/settings/SettingsSection.svelte';
	import { Input } from '$lib/components/ui/input/index.js';

	let name = $state(untrack(() => auth.user?.name ?? ''));
	let email = $state(untrack(() => auth.user?.email ?? ''));
	let changingPassword = $state(false);
	let currentPassword = $state('');
	let newPassword = $state('');
	let confirmation = $state('');
	let errors = $state<Record<string, string>>({});
	let errorMessage = $state('');
	let savedMessage = $state('');
	let saving = $state(false);
	const emailChanged = $derived(email.trim().toLowerCase() !== auth.user?.email.toLowerCase());
	const needsPassword = $derived(emailChanged || changingPassword);
	const dirty = $derived(emailChanged || name.trim() !== auth.user?.name || changingPassword);

	function togglePassword() {
		changingPassword = !changingPassword;
		newPassword = confirmation = '';
		if (!needsPassword) currentPassword = '';
		errors = {};
		errorMessage = savedMessage = '';
	}

	function handleInput(event: Event) {
		savedMessage = errorMessage = '';
		if (event.target instanceof HTMLInputElement) delete errors[event.target.name];
	}

	async function save(event: SubmitEvent) {
		event.preventDefault();
		if (saving || !auth.user || !dirty) return;
		const form = event.currentTarget as HTMLFormElement;
		errorMessage = savedMessage = '';
		errors = {};
		if (!name.trim()) errors.name = 'Enter a display name.';
		const emailInput = form.elements.namedItem('email') as HTMLInputElement;
		if (!email.trim() || emailInput.validity.typeMismatch) errors.email = 'Enter a valid email address.';
		if (needsPassword && !currentPassword) errors.current_password = 'Enter your current password.';
		if (changingPassword) {
			if (Array.from(newPassword).length < 10) errors.new_password = 'Use at least 10 characters.';
			if (confirmation !== newPassword) errors.confirmation = 'Enter the same new password in both fields.';
		}
		if (Object.keys(errors).length) {
			await tick();
			form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
			return;
		}

		const changes: AccountUpdate = {};
		if (name.trim() !== auth.user.name) changes.name = name.trim();
		if (emailChanged) changes.email = email.trim();
		if (changingPassword) changes.new_password = newPassword;
		if (needsPassword) changes.current_password = currentPassword;
		saving = true;
		try {
			const { user } = await updateAccount(changes);
			auth.user = user;
			name = user.name;
			email = user.email;
			currentPassword = newPassword = confirmation = '';
			changingPassword = false;
			savedMessage = changes.current_password
				? 'Account updated. Your other sessions were signed out.'
				: 'Account updated.';
		} catch (error) {
			if (error instanceof ApiError && error.details) errors = error.details;
			else errorMessage = error instanceof ApiError ? error.message : 'Could not save your account. Try again.';
		} finally {
			saving = false;
		}
		await tick();
		form.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus();
	}
</script>

<svelte:head><title>Account settings · {auth.adminTitle}</title></svelte:head>

<div class="mx-auto w-full max-w-[54rem]">
	<form novalidate onsubmit={save} oninput={handleInput}>
		<header class="mb-7 flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-border pb-4 compact:mb-5 compact:pb-3">
			<h1 class="pp-page-title">Account settings</h1>
			<Button type="submit" size="sm" variant="primary" disabled={saving || !dirty}>{saving ? 'Saving…' : 'Save changes'}</Button>
			{#if savedMessage}<p role="status" class="w-full text-xs text-muted-foreground">{savedMessage}</p>{/if}
			{#if errorMessage}<p role="alert" class="w-full text-xs text-destructive">{errorMessage}</p>{/if}
		</header>

		<fieldset disabled={saving} class="min-w-0 space-y-7 compact:space-y-5">
			<SettingsSection title="Profile">
				<SettingsRow label="Display name" control="account-name">
					<Input id="account-name" name="name" autocomplete="name" required bind:value={name}
						aria-invalid={!!errors.name} aria-describedby={errors.name ? 'account-name-error' : undefined} />
					{#if errors.name}<p id="account-name-error" class="text-xs text-destructive">{errors.name}</p>{/if}
				</SettingsRow>
				<SettingsRow label="Sign-in email" control="account-email">
					<Input id="account-email" name="email" type="email" autocomplete="username" required bind:value={email}
						aria-invalid={!!errors.email} aria-describedby={errors.email ? 'account-email-error' : undefined} />
					{#if errors.email}<p id="account-email-error" class="text-xs text-destructive">{errors.email}</p>{/if}
				</SettingsRow>
				<SettingsRow label="Role">
					<p class="text-[13px] text-muted-foreground">{auth.user?.role === 'owner' ? 'Owner' : 'Editor'}</p>
				</SettingsRow>
			</SettingsSection>

			<SettingsSection title="Account security">
				<SettingsRow label="Password">
					<Button variant="outline" size="sm" aria-expanded={changingPassword} aria-controls={changingPassword ? 'account-new-password-fields' : undefined} onclick={togglePassword}>
						{changingPassword ? 'Cancel password change' : 'Change password'}
					</Button>
				</SettingsRow>
				{#if needsPassword}
					<SettingsRow label="Current password" control="account-current-password"
						hint="Changing your email or password signs out your other sessions." hintId="account-session-help">
						<Input id="account-current-password" name="current_password" type="password" autocomplete="current-password" required bind:value={currentPassword}
							aria-invalid={!!errors.current_password} aria-describedby={errors.current_password ? 'account-current-error account-session-help' : 'account-session-help'} />
						{#if errors.current_password}<p id="account-current-error" class="text-xs text-destructive">{errors.current_password}</p>{/if}
					</SettingsRow>
				{/if}
				{#if changingPassword}
					<div id="account-new-password-fields" class="divide-y divide-border">
						<SettingsRow label="New password" control="account-new-password" hint="At least 10 characters." hintId="account-new-help">
							<Input id="account-new-password" name="new_password" type="password" autocomplete="new-password" required bind:value={newPassword}
								aria-invalid={!!errors.new_password} aria-describedby={errors.new_password ? 'account-new-error' : 'account-new-help'} />
							{#if errors.new_password}<p id="account-new-error" class="text-xs text-destructive">{errors.new_password}</p>{/if}
						</SettingsRow>
						<SettingsRow label="Confirm new password" control="account-confirmation">
							<Input id="account-confirmation" name="confirmation" type="password" required autocomplete="new-password" bind:value={confirmation}
								aria-invalid={!!errors.confirmation} aria-describedby={errors.confirmation ? 'account-confirmation-error' : undefined} />
							{#if errors.confirmation}<p id="account-confirmation-error" class="text-xs text-destructive">{errors.confirmation}</p>{/if}
						</SettingsRow>
					</div>
				{/if}
			</SettingsSection>
		</fieldset>
	</form>
</div>
