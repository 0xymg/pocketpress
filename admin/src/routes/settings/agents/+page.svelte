<script lang="ts">
	import { onMount } from 'svelte';
	import { createAgentKey, listAgentKeys, revokeAgentKey, type AgentKey, type AgentScope } from '$lib/api';
	import { auth } from '$lib/auth.svelte';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Card } from '$lib/components/ui/card/index.js';
	import Checkbox from '$lib/components/ui/checkbox/checkbox.svelte';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';

	const permissions: Record<AgentScope, string> = {
		'content:read': 'Read content',
		'draft:write': 'Write drafts',
		'media:read': 'Read media',
		'preview:read': 'Create previews',
		'media:write': 'Upload media',
		'content:publish': 'Publish and edit live content'
	};
	const draftScopes: AgentScope[] = ['content:read', 'draft:write', 'media:read', 'preview:read', 'media:write'];
	const defaultScopes = draftScopes.slice(0, 4);
	const publishScope = 'content:publish';
	let keys = $state<AgentKey[]>([]);
	let scopes = $state<AgentScope[]>([...defaultScopes]);
	let name = $state('');
	let issued = $state<{ id: string; token: string } | null>(null);
	let copyStatus = $state('');
	let tokenInput = $state<HTMLInputElement | null>(null);
	let creating = $state(false);
	let loading = $state(true);
	let loadError = $state('');
	let createError = $state('');
	let revokeError = $state('');
	let confirming = $state<string | null>(null);
	let revoking = $state(false);
	const isOwner = $derived(auth.user?.role === 'owner');

	onMount(() => {
		if (isOwner) void loadKeys();
	});

	async function loadKeys() {
		loading = true;
		loadError = '';
		try {
			keys = (await listAgentKeys()).keys;
		} catch (err) {
			loadError = err instanceof Error ? err.message : 'Unable to load credentials.';
		} finally {
			loading = false;
		}
	}

	async function create(event: SubmitEvent) {
		event.preventDefault();
		if (creating || loading || loadError || issued || !name.trim() || !scopes.length) return;
		creating = true;
		createError = '';
		try {
			const result = await createAgentKey(name.trim(), scopes);
			keys = [result.key, ...keys];
			issued = { id: result.key.id, token: result.token };
			copyStatus = '';
			name = '';
			scopes = [...defaultScopes];
		} catch (err) {
			createError = err instanceof Error ? err.message : 'Unable to create credential.';
		} finally {
			creating = false;
		}
	}

	async function copyToken() {
		if (!issued) return;
		try {
			await navigator.clipboard.writeText(issued.token);
			copyStatus = 'Copied to clipboard.';
		} catch {
			tokenInput?.focus();
			tokenInput?.select();
			copyStatus = 'Credential selected. Use your keyboard shortcut to copy it.';
		}
	}

	async function revoke(key: AgentKey) {
		if (revoking) return;
		revoking = true;
		revokeError = '';
		try {
			await revokeAgentKey(key.id);
			keys = keys.map((item) => item.id === key.id ? { ...item, revoked_at: new Date().toISOString() } : item);
			confirming = null;
			if (issued?.id === key.id) issued = null;
		} catch (err) {
			revokeError = err instanceof Error ? err.message : 'Unable to revoke credential.';
		} finally {
			revoking = false;
		}
	}

	function toggleScope(scope: AgentScope, checked: boolean) {
		scopes = checked ? [...scopes, scope] : scopes.filter((selected) => selected !== scope);
	}
</script>

<svelte:head><title>Agents</title></svelte:head>

<div class="max-w-6xl">
	<header class="mb-6 pt-1 compact:mb-4">
		<h1 class="pp-page-title">Agents</h1>
		<p class="mt-1.5 text-[13px] leading-5 text-muted-foreground">Manage credentials for the Agent API and MCP clients.</p>
	</header>

	{#if isOwner}
		<div class="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_21rem]">
			<div class="min-w-0 space-y-4">
				{#if issued}
					<Card class="border-primary/20">
						<div class="space-y-3 p-5 compact:p-4">
							<div class="flex items-start gap-3">
								<Icon name="key" class="mt-0.5 text-primary" />
								<div>
									<h2 class="text-sm font-semibold">Credential created</h2>
									<p class="mt-1 text-[13px] text-stone-600">Copy this key now. It is shown only once.</p>
								</div>
							</div>
							<div class="flex flex-wrap items-center gap-2">
								<Input bind:ref={tokenInput} value={issued.token} readonly aria-label="Agent key" class="min-w-0 flex-1 basis-48 font-mono shadow-none focus-visible:ring-0" />
								<Button variant="outline" onclick={copyToken}><Icon name="copy" /> Copy key</Button>
								<Button variant="ghost" onclick={() => { issued = null; }}>Done</Button>
							</div>
							{#if copyStatus}<p role="status" class="text-xs text-stone-600">{copyStatus}</p>{/if}
						</div>
					</Card>
				{/if}
				<Card>
					<header class="border-b border-border px-4 py-3 compact:py-2.5">
						<h2 class="text-[13px] font-semibold text-foreground">Credentials</h2>
					</header>
					{#if loading}
						<p role="status" class="px-5 py-8 text-center text-sm text-stone-500">Loading credentials…</p>
					{:else if loadError}
						<div class="space-y-3 p-5">
							<p role="alert" class="text-sm text-destructive">{loadError}</p>
							<Button size="sm" variant="outline" onclick={loadKeys}>Retry</Button>
						</div>
					{:else if !keys.length}
						<div class="flex flex-col items-center px-6 py-10 text-center compact:py-7">
							<div class="mb-3 grid size-10 place-items-center rounded-lg border border-stone-200 bg-stone-50 text-stone-700">
								<Icon name="key" class="size-5" />
							</div>
							<p class="text-sm font-medium">No credentials yet</p>
							<p class="mt-1 text-[13px] text-stone-500">Create a key to connect your first agent.</p>
						</div>
					{:else}
						<ul class="divide-y divide-border">
							{#each keys as key (key.id)}
								{@const expired = key.expires_at !== null && Date.parse(key.expires_at) <= Date.now()}
								<li class="px-4 py-3.5 compact:py-2.5">
									<div class="flex flex-wrap items-start justify-between gap-3">
										<div class="min-w-0 space-y-1.5">
											<div class="flex flex-wrap items-center gap-2">
												<h3 class="break-all text-sm font-medium text-stone-900">{key.name}</h3>
												<Badge variant={key.revoked_at || expired ? 'secondary' : 'outline'}>{key.revoked_at ? 'Revoked' : expired ? 'Expired' : 'Active'}</Badge>
											</div>
											<p class="font-mono text-xs text-stone-500">{key.prefix}…</p>
										</div>
										{#if !key.revoked_at && confirming !== key.id}
											<Button size="sm" variant="outline" disabled={revoking} onclick={() => { confirming = key.id; revokeError = ''; }}>
												Revoke<span class="sr-only"> {key.name}</span>
											</Button>
										{/if}
									</div>
									<p class="mt-2 text-xs leading-5 text-stone-600">{key.scopes.map((scope) => permissions[scope] ?? scope).join(' · ')}</p>
									{#if key.expires_at}
										<p class="mt-1 text-xs text-stone-500">{expired ? 'Expired' : 'Expires'} <time datetime={key.expires_at}>{new Date(key.expires_at).toLocaleString()}</time></p>
									{/if}
									{#if confirming === key.id}
										<div class="mt-3 space-y-2 rounded-md border border-stone-200 bg-stone-50 p-3">
											<p class="text-[13px] text-stone-700">Clients using this key will lose access immediately.</p>
											{#if revokeError}<p role="alert" class="text-[13px] text-destructive">{revokeError}</p>{/if}
											<div class="flex gap-2">
												<Button size="sm" variant="destructive" disabled={revoking} onclick={() => revoke(key)}>{revoking ? 'Revoking…' : 'Confirm revoke'}</Button>
												<Button size="sm" variant="ghost" disabled={revoking} onclick={() => { confirming = null; }}>Cancel</Button>
											</div>
										</div>
									{/if}
								</li>
							{/each}
						</ul>
					{/if}
				</Card>
			</div>
			<Card>
				<header class="border-b border-border px-4 py-3 compact:py-2.5">
					<h2 class="text-[13px] font-semibold text-foreground">New credential</h2>
				</header>
				<form onsubmit={create}>
					<div class="space-y-5 px-5 py-4 compact:space-y-4 compact:px-4 compact:py-3">
						<div class="space-y-1.5">
							<Label for="agent-name" class="font-medium text-stone-700">Agent name</Label>
							<Input id="agent-name" bind:value={name} required maxlength={120} placeholder="e.g. Editorial assistant"
								disabled={creating || !!issued} class="shadow-none focus-visible:ring-0" />
						</div>
						<fieldset>
							<legend class="mb-2 text-[13px] font-medium text-stone-700">Permissions</legend>
							<div class="grid gap-x-3 gap-y-1.5 sm:grid-cols-2">
								{#each draftScopes as scope (scope)}
									<label class="flex min-h-6 cursor-pointer items-center gap-2 text-[13px] text-stone-700">
										<Checkbox checked={scopes.includes(scope)} disabled={creating || !!issued}
											onCheckedChange={(checked) => toggleScope(scope, checked)} />
										{permissions[scope]}
									</label>
								{/each}
							</div>
						</fieldset>
						<div class="rounded-md border border-border bg-muted/40 p-3">
							<div class="flex items-center gap-2">
								<Icon name="shieldCheck" class="text-stone-600" />
								<p class="text-[13px] font-medium text-stone-800">Publishing access</p>
							</div>
							<label class="mt-2 flex min-h-6 cursor-pointer items-center gap-2 text-[13px] text-stone-700">
								<Checkbox checked={scopes.includes(publishScope)} disabled={creating || !!issued}
									aria-describedby="agent-publish-help" onCheckedChange={(checked) => toggleScope(publishScope, checked)} />
								{permissions[publishScope]}
							</label>
							<p id="agent-publish-help" class="mt-1 pl-6 text-xs leading-5 text-stone-500">Also allows the agent to schedule publication.</p>
						</div>
						{#if createError}<p role="alert" class="text-[13px] text-destructive">{createError}</p>{/if}
					</div>
					<footer class="flex justify-end border-t border-border px-4 py-3 compact:px-4 compact:py-2.5">
						<Button type="submit" variant="primary" disabled={creating || loading || !!loadError || !!issued || !name.trim() || !scopes.length}>
							<Icon name="plus" /> {creating ? 'Creating…' : 'Create credential'}
						</Button>
					</footer>
				</form>
			</Card>
		</div>
	{:else}
		<p class="text-sm text-stone-600">Ask an owner to manage agent credentials.</p>
	{/if}
</div>
