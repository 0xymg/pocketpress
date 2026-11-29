<script lang="ts">
	import { onMount } from 'svelte';
	import { backupDownloadURL, createBackup, listBackups, type BackupArchive } from '$lib/api';
	import { auth } from '$lib/auth.svelte';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Card } from '$lib/components/ui/card/index.js';

	const isOwner = $derived(auth.user?.role === 'owner');
	const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
	const sizeFormat = new Intl.NumberFormat(undefined, { maximumFractionDigits: 1 });
	let archives = $state<BackupArchive[]>([]);
	let canCreate = $state(false);
	let loading = $state(true);
	let creating = $state(false);
	let error = $state('');
	let created = $state('');

	onMount(() => {
		if (isOwner) void load();
	});

	async function load() {
		loading = true;
		error = '';
		try {
			const result = await listBackups();
			archives = result.archives;
			canCreate = result.can_create;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Unable to load backups.';
		} finally {
			loading = false;
		}
	}

	async function create() {
		if (creating || !canCreate) return;
		creating = true;
		created = '';
		error = '';
		try {
			const archive = await createBackup();
			archives = [archive, ...archives];
			created = archive.name;
		} catch (err) {
			error = err instanceof Error ? err.message : 'Unable to create a backup.';
		} finally {
			creating = false;
		}
	}
</script>

<svelte:head><title>Backups</title></svelte:head>

<div class="mx-auto flex w-full max-w-4xl flex-col gap-5">
	<div class="flex flex-wrap items-start justify-between gap-3">
		<div>
			<h1 class="text-2xl font-semibold tracking-tight">Backups</h1>
			<p class="mt-1 text-sm text-muted-foreground">Download a ZIP archive to keep a copy off the server.</p>
		</div>
		{#if isOwner && canCreate}
			<Button variant="primary" disabled={creating} onclick={create}>{creating ? 'Creating ZIP…' : 'Create backup'}</Button>
		{/if}
	</div>

	{#if !isOwner}
		<p class="text-sm text-muted-foreground">Only site owners can access backups.</p>
	{:else}
		{#if error}
			<p class="text-sm text-destructive" role="alert">{error}</p>
			{#if !canCreate && archives.length === 0}<Button variant="outline" onclick={load}>Retry</Button>{/if}
		{/if}
		<Card class="gap-0 p-0">
			{#if loading}
				<p class="p-4 text-sm text-muted-foreground" role="status">Loading backups…</p>
			{:else if archives.length === 0}
				<p class="p-4 text-sm text-muted-foreground">No backup archives yet.</p>
			{:else}
				<ul class="divide-y divide-border">
					{#each archives as archive (archive.name)}
						<li class="flex flex-wrap items-center justify-between gap-3 p-4">
							<div class="min-w-0">
								<p class="break-all text-sm font-medium">{archive.name}</p>
								<p class="mt-1 text-xs text-muted-foreground">{dateFormat.format(new Date(archive.created_at))} · {sizeFormat.format(archive.size / 1024)} KB</p>
							</div>
							<Button variant="outline" size="sm" href={backupDownloadURL(archive.name)} download={archive.name}>Download ZIP</Button>
						</li>
					{/each}
				</ul>
			{/if}
		</Card>
		{#if created}<p class="text-sm text-muted-foreground" role="status">Backup ready to download.</p>{/if}
		{#if !loading && !error}
			<p class="text-xs text-muted-foreground">{canCreate ? 'ZIP archives include the SQLite database and local uploads. Back up any S3 bucket separately.' : 'Use your database provider’s backup tools for PostgreSQL or MySQL.'}</p>
		{/if}
	{/if}
</div>
