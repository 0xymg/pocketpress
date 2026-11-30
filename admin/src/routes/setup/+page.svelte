<script lang="ts">
	/**
	 * First-run setup wizard (plan section 9). Only reachable while the
	 * instance is not yet initialized — src/routes/+layout.svelte's guard
	 * redirects here when GET /setup/status says {"initialized": false}, and
	 * redirects away from here once it flips to true (the server enforces
	 * this too; the UI just mirrors it so /setup doesn't dead-end).
	 */
	import * as Card from '$lib/components/ui/card/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import AdminLogo from '$lib/components/nav/AdminLogo.svelte';
	import { goto } from '$app/navigation';
	import { auth } from '$lib/auth.svelte';
	import { ApiError, testSetupDatabase } from '$lib/api';
	import { buildTimezoneOptions, detectTimezone } from '$lib/timezones';

	const timezoneOptions = buildTimezoneOptions();
	const steps = ['Database', 'Media storage', 'Site and owner'];
	const databaseOptions = [
		{ value: 'sqlite', label: 'SQLite', description: 'Local file' },
		{ value: 'postgresql', label: 'PostgreSQL', description: 'Server connection' },
		{ value: 'mysql', label: 'MySQL', description: 'Server connection' }
	];

	let siteName = $state('');
	let siteUrl = $state('');
	let ownerName = $state('');
	let ownerEmail = $state('');
	let password = $state('');
	let timezone = $state(detectTimezone());
	let databaseDriver = $state(auth.setupDatabase.default_driver);
	let databaseConnections = $state<Record<string, string>>({ postgresql: '', mysql: '' });
	let databaseSetupToken = $state('');
	const needsConnection = $derived(auth.setupDatabase.needs_connection?.includes(databaseDriver) ?? false);
	const needsSetupCode = $derived(auth.setupDatabase.setup_token_required || needsConnection);
	let selectedStorageDriver = $state('');
	const storageDriver = $derived(selectedStorageDriver || auth.setupStorage.default_driver);
	const s3Available = $derived(auth.setupStorage.drivers.includes('s3'));

	let step = $state(0);
	let submitting = $state(false);
	let formError = $state('');
	let fieldErrors = $state<Record<string, string>>({});
	const databasePayload = $derived({
		database_driver: databaseDriver,
		...(needsConnection ? { database_connection: databaseConnections[databaseDriver] } : {}),
		...(needsSetupCode ? { database_setup_token: databaseSetupToken.trim() } : {})
	});

	function validate(): boolean {
		const errors: Record<string, string> = {};
		if (!siteName.trim()) errors.site_name = 'Site name is required.';
		if (!siteUrl.trim()) errors.site_url = 'Site URL is required.';
		if (!ownerName.trim()) errors.owner_name = 'Owner name is required.';
		if (!ownerEmail.trim()) errors.owner_email = 'Owner email is required.';
		if (!password) errors.password = 'Password is required.';
		if (!timezone) errors.timezone = 'Timezone is required.';
		fieldErrors = errors;
		return Object.keys(errors).length === 0;
	}

	async function handleSubmit(event: SubmitEvent) {
		event.preventDefault();
		if (submitting) return;
		formError = '';

		if (step < steps.length - 1) {
			fieldErrors = {};
			if (step === 0) {
				if (needsConnection && !databaseConnections[databaseDriver]?.trim()) fieldErrors.database_connection = 'Enter a database connection string.';
				if (needsSetupCode && !databaseSetupToken.trim()) fieldErrors.database_setup_token = 'Enter the setup code.';
				if (Object.keys(fieldErrors).length > 0) return;
				submitting = true;
				try {
					await testSetupDatabase(databasePayload);
				} catch (err) {
					if (err instanceof ApiError && err.details) fieldErrors = err.details;
					else formError = err instanceof Error ? err.message : 'Unable to test the database connection.';
					return;
				} finally {
					submitting = false;
				}
			}
			step++;
			return;
		}
		if (!validate()) return;

		submitting = true;
		try {
			await auth.setup({
				site_name: siteName,
				site_url: siteUrl,
				owner_name: ownerName,
				owner_email: ownerEmail,
				password,
				timezone,
				...databasePayload,
				storage_driver: storageDriver
			});
			// Plan section 9: after first-run setup, drop the owner straight into
			// writing their first post.
			await goto('/posts/new');
		} catch (err) {
			if (err instanceof ApiError && err.code === 'validation_failed') {
				fieldErrors = err.details ?? {};
				if (fieldErrors.database_driver || fieldErrors.database_connection || fieldErrors.database_setup_token) step = 0;
				else if (fieldErrors.storage_driver) step = 1;
				formError = err.message;
			} else if (err instanceof ApiError && err.code === 'already_initialized') {
				formError = 'Setup has already been completed.';
			} else {
				formError = err instanceof Error ? err.message : 'Something went wrong. Please try again.';
			}
		} finally {
			submitting = false;
		}
	}
</script>

<div class="flex min-h-screen items-center justify-center bg-stone-50 px-4 py-10">
	<Card.Root class="w-full max-w-lg">
		<Card.Header>
			<AdminLogo class="mb-2 h-10 self-start" />
			<h1 class="text-2xl font-semibold text-stone-900">Set up PocketPress</h1>
			<Card.Description>Create your site and owner account to get started.</Card.Description>
		</Card.Header>

		<Card.Content>
			<ol aria-label="Setup progress" class="mb-5 grid grid-cols-3 gap-2">
				{#each steps as label, index (label)}
					<li aria-current={step === index ? 'step' : undefined} class="border-t-2 pt-2 text-xs {step === index ? 'border-primary font-semibold text-foreground' : 'border-border text-muted-foreground'}">
						{label}
					</li>
				{/each}
			</ol>
			<form class="space-y-4" onsubmit={handleSubmit} novalidate>
				{#if step === 0}
					<fieldset class="min-w-0 space-y-2" aria-describedby={fieldErrors.database_driver ? 'setup-database-error' : undefined}>
						<legend class="pb-2 text-[13px] text-foreground">Database</legend>
						<div class="grid grid-cols-3 gap-2 sm:gap-3">
							{#each databaseOptions as option (option.value)}
								<label class="min-w-0">
									<input
										type="radio"
										name="database_driver"
										class="peer sr-only"
										value={option.value}
										bind:group={databaseDriver}
										disabled={submitting || !auth.setupDatabase.drivers.includes(option.value)}
										aria-labelledby={`setup-db-${option.value}-name`}
										aria-describedby={`setup-db-${option.value}-description`}
									/>
									<span class="relative flex aspect-square cursor-pointer flex-col items-center justify-center gap-1 rounded-lg border border-border bg-background p-1.5 text-center transition-colors peer-checked:border-primary peer-checked:bg-accent peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring peer-disabled:cursor-not-allowed peer-disabled:bg-muted/30 peer-disabled:text-muted-foreground sm:gap-1.5">
										<span class="absolute top-1.5 right-1.5 grid size-3.5 place-items-center rounded-full border border-muted-foreground sm:top-2.5 sm:right-2.5" aria-hidden="true">
											{#if databaseDriver === option.value}
												<span class="size-2 rounded-full bg-primary"></span>
											{/if}
										</span>
										<Icon name="database" class="size-5 sm:size-6" />
										<span id={`setup-db-${option.value}-name`} class="text-xs font-medium sm:text-sm">{option.label}</span>
										<span id={`setup-db-${option.value}-description`} class="text-[11px] text-muted-foreground">{auth.setupDatabase.drivers.includes(option.value) ? option.description : 'Not configured'}</span>
									</span>
								</label>
							{/each}
						</div>
						{#if auth.setupDatabase.drivers.length === 1 && auth.setupDatabase.default_driver === 'sqlite'}
							<p class="text-xs text-muted-foreground">Enable a setup token in your deployment to enter a remote database connection here.</p>
						{/if}
						{#if fieldErrors.database_driver}
							<p id="setup-database-error" class="text-xs text-destructive">{fieldErrors.database_driver}</p>
						{/if}
					</fieldset>
					{#if needsConnection}
						<div class="space-y-1.5">
							<Label for="database-connection">Connection string</Label>
							<Input
								id="database-connection"
								type="password"
								disabled={submitting}
								autocomplete="off"
								bind:value={databaseConnections[databaseDriver]}
								placeholder={databaseDriver === 'postgresql' ? 'postgresql://user:password@host/db' : 'user:password@tcp(host:3306)/db'}
								aria-invalid={!!fieldErrors.database_connection}
							/>
							{#if fieldErrors.database_connection}<p class="text-xs text-destructive">{fieldErrors.database_connection}</p>{/if}
						</div>
					{/if}
					{#if needsSetupCode}
						<div class="space-y-1.5">
							<Label for="database-setup-token">Setup code</Label>
							<Input id="database-setup-token" type="password" autocomplete="off" bind:value={databaseSetupToken} aria-invalid={!!fieldErrors.database_setup_token} disabled={submitting} />
							<p class="text-xs text-muted-foreground">Enter the code shown when PocketPress was installed.</p>
							{#if fieldErrors.database_setup_token}<p class="text-xs text-destructive">{fieldErrors.database_setup_token}</p>{/if}
						</div>
					{/if}
				{:else if step === 1}
					<p class="text-xs text-muted-foreground" role="status">{databaseOptions.find((option) => option.value === databaseDriver)?.label} connection verified.</p>
					<div class="space-y-1.5">
						<Label for="storage-driver">Media storage</Label>
						<select
							id="storage-driver"
							class="border-input h-9 w-full rounded-md border bg-transparent px-3 py-1 text-sm shadow-xs"
							value={storageDriver}
							onchange={(event) => { selectedStorageDriver = event.currentTarget.value; }}
							aria-invalid={!!fieldErrors.storage_driver}
							aria-describedby={s3Available ? undefined : 'setup-storage-help'}
						>
							<option value="local">Local filesystem</option>
							<option value="s3" disabled={!s3Available}>S3-compatible bucket</option>
						</select>
						{#if !s3Available}
							<p id="setup-storage-help" class="text-xs text-muted-foreground">Configure the server’s PP_S3_* settings to use a bucket.</p>
						{/if}
						{#if fieldErrors.storage_driver}
							<p class="text-xs text-destructive">{fieldErrors.storage_driver}</p>
						{/if}
					</div>
				{:else}
					<div class="space-y-1.5">
						<Label for="site-name">Site name</Label>
						<Input id="site-name" name="site_name" bind:value={siteName} aria-invalid={!!fieldErrors.site_name} />
						{#if fieldErrors.site_name}
							<p class="text-xs text-destructive">{fieldErrors.site_name}</p>
						{/if}
					</div>

					<div class="space-y-1.5">
						<Label for="site-url">Site URL</Label>
						<Input
							id="site-url"
							name="site_url"
							type="url"
							placeholder="https://example.com"
							bind:value={siteUrl}
							aria-invalid={!!fieldErrors.site_url}
						/>
						{#if fieldErrors.site_url}
							<p class="text-xs text-destructive">{fieldErrors.site_url}</p>
						{/if}
					</div>

					<div class="grid gap-4 sm:grid-cols-2">
						<div class="space-y-1.5">
							<Label for="owner-name">Owner name</Label>
							<Input
								id="owner-name"
								name="owner_name"
								bind:value={ownerName}
								aria-invalid={!!fieldErrors.owner_name}
							/>
							{#if fieldErrors.owner_name}
								<p class="text-xs text-destructive">{fieldErrors.owner_name}</p>
							{/if}
						</div>

						<div class="space-y-1.5">
							<Label for="owner-email">Owner email</Label>
							<Input
								id="owner-email"
								name="owner_email"
								type="email"
								autocomplete="email"
								bind:value={ownerEmail}
								aria-invalid={!!fieldErrors.owner_email}
							/>
							{#if fieldErrors.owner_email}
								<p class="text-xs text-destructive">{fieldErrors.owner_email}</p>
							{/if}
						</div>
					</div>

					<div class="space-y-1.5">
						<Label for="password">Password</Label>
						<Input
							id="password"
							name="password"
							type="password"
							autocomplete="new-password"
							bind:value={password}
							aria-invalid={!!fieldErrors.password}
						/>
						{#if fieldErrors.password}
							<p class="text-xs text-destructive">{fieldErrors.password}</p>
						{/if}
					</div>

					<div class="space-y-1.5">
						<Label for="timezone">Timezone</Label>
						<select
							id="timezone"
							name="timezone"
							class="border-input h-9 w-full rounded-md border bg-transparent px-3 py-1 text-sm shadow-xs"
							bind:value={timezone}
							aria-invalid={!!fieldErrors.timezone}
						>
							{#each timezoneOptions as zone (zone)}
								<option value={zone}>{zone}</option>
							{/each}
						</select>
						{#if fieldErrors.timezone}
							<p class="text-xs text-destructive">{fieldErrors.timezone}</p>
						{/if}
					</div>

				{/if}

				{#if formError}
					<p class="text-sm text-destructive" role="alert">{formError}</p>
				{/if}

				<div class="flex justify-end gap-2">
					{#if step > 0}
						<Button type="button" variant="outline" disabled={submitting} onclick={() => { step--; formError = ''; }}>Back</Button>
					{/if}
					<Button type="submit" variant="primary" disabled={submitting}>
						{step < steps.length - 1 ? (submitting ? 'Testing connection…' : 'Continue') : submitting ? 'Setting up…' : 'Create site'}
					</Button>
				</div>
			</form>
		</Card.Content>
	</Card.Root>
</div>
