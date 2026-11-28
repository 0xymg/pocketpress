<script lang="ts">
	import { tick } from 'svelte';
	import { Dialog } from 'bits-ui';
	import {
		ApiError, createInvitation, listInvitations, reissueInvitation, revokeInvitation,
		type IssuedInvitation, type UserInvitation, type UserRole
	} from '$lib/api';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import * as Card from '$lib/components/ui/card/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import Select from '$lib/components/ui/select/select.svelte';

	let { open = $bindable(false), trigger }: { open?: boolean; trigger?: HTMLButtonElement | null } = $props();
	const roles = [{ value: 'editor', label: 'Editor' }, { value: 'owner', label: 'Owner' }];
	const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });
	let invites = $state<UserInvitation[]>([]);
	let smtp = $state<boolean | null>(null);
	let loading = $state(true);
	let loadError = $state('');
	let email = $state('');
	let role = $state<UserRole>('editor');
	let creating = $state(false);
	let busyId = $state('');
	let revokeId = $state('');
	let actionError = $state<{ id: string; message: string } | null>(null);
	let error = $state('');
	let fields = $state<Record<string, string>>({});
	let receipt = $state<IssuedInvitation | null>(null);
	let link = $state('');
	let linkField = $state<HTMLInputElement | null>(null);
	let emailField = $state<HTMLInputElement | null>(null);
	let copied = $state(false);
	let copyError = $state('');
	let updatedAt = $state(Date.now());
	let returnFocus: HTMLButtonElement | undefined;
	let generation = 0;

	function errorMessage(err: unknown) {
		return err instanceof Error ? err.message : 'Unable to update the invitation.';
	}

	async function load() {
		const request = ++generation;
		loading = true;
		loadError = '';
		try {
			const result = await listInvitations();
			if (request !== generation) return;
			invites = result.invitations;
			smtp = result.smtp_configured;
		} catch (err) {
			if (request === generation) loadError = errorMessage(err);
		} finally {
			if (request === generation) loading = false;
		}
	}

	$effect(() => {
		void load();
		return () => { generation++; };
	});

	function expired(invitation: UserInvitation) {
		return invitation.status === 'expired' || Date.parse(invitation.expires_at) <= updatedAt;
	}

	$effect(() => {
		const next = Math.min(...invites.map((item) => Date.parse(item.expires_at)).filter((time) => time > updatedAt));
		if (!Number.isFinite(next)) return;
		const timer = setTimeout(() => updatedAt = Date.now(), Math.min(2_147_483_647, Math.max(1, next - Date.now())));
		return () => clearTimeout(timer);
	});

	async function showIssued(result: IssuedInvitation) {
		receipt = result;
		link = new URL(result.invite_url, window.location.origin).href;
		copied = false;
		copyError = '';
		invites = [result.invitation, ...invites.filter((item) => item.id !== result.invitation.id)];
		if (loading) void load();
		await tick();
		requestAnimationFrame(() => linkField?.focus());
	}

	async function submit(event: SubmitEvent) {
		event.preventDefault();
		if (creating) return;
		creating = true;
		error = '';
		fields = {};
		try {
			await showIssued(await createInvitation(email.trim(), role));
		} catch (err) {
			error = errorMessage(err);
			if (err instanceof ApiError) {
				fields = err.details ?? {};
				if (err.code === 'invitation_pending' || err.code === 'email_taken') fields = { email: err.message };
				if (fields.email) emailField?.focus();
			}
		} finally {
			creating = false;
		}
	}

	async function reissue(invitation: UserInvitation, button: HTMLButtonElement) {
		busyId = invitation.id;
		actionError = null;
		returnFocus = button;
		try {
			await showIssued(await reissueInvitation(invitation.id));
		} catch (err) {
			returnFocus = undefined;
			actionError = { id: invitation.id, message: errorMessage(err) };
		} finally {
			busyId = '';
		}
	}

	async function revoke(invitation: UserInvitation) {
		busyId = invitation.id;
		actionError = null;
		try {
			await revokeInvitation(invitation.id);
			invites = invites.filter((item) => item.id !== invitation.id);
			revokeId = '';
			await tick();
			trigger?.focus();
		} catch (err) {
			actionError = { id: invitation.id, message: errorMessage(err) };
		} finally {
			busyId = '';
		}
	}

	function close() {
		if (creating) return;
		const previous = returnFocus?.isConnected ? returnFocus : trigger;
		returnFocus = undefined;
		open = false;
		receipt = null;
		link = '';
		email = '';
		role = 'editor';
		error = '';
		fields = {};
		copied = false;
		copyError = '';
		requestAnimationFrame(() => previous?.focus());
	}

	async function copyLink() {
		try {
			await navigator.clipboard.writeText(link);
			copied = true;
			copyError = '';
		} catch {
			linkField?.focus();
			linkField?.select();
			copyError = 'Use your copy shortcut to copy the selected link.';
		}
	}
</script>

<Card.Root class="mt-5 max-w-6xl">
	<Card.Header class="border-b border-border px-4 py-3">
		<Card.Title class="text-[13px] font-semibold">Invitations</Card.Title>
	</Card.Header>
	<Card.Content class="p-0">
		{#if loading}
			<p class="px-4 py-5 text-[13px] text-muted-foreground">Loading invitations…</p>
		{:else if loadError}
			<div class="flex flex-wrap items-center gap-3 px-4 py-4">
				<p role="alert" class="text-xs text-destructive">{loadError}</p>
				<Button variant="outline" size="sm" onclick={load}>Try again</Button>
			</div>
		{:else if invites.length === 0}
			<p class="px-4 py-5 text-[13px] text-muted-foreground">No outstanding invitations.</p>
		{:else}
			<div class="overflow-x-auto">
				<table class="w-full text-left text-[13px]">
					<thead class="border-b border-border bg-muted/50 text-xs text-muted-foreground">
						<tr>
							<th class="px-4 py-2 font-medium">Email</th>
							<th class="py-2 pr-4 font-medium">Role</th>
							<th class="py-2 pr-4 font-medium">Status</th>
							<th class="py-2 pr-4 font-medium">Expires</th>
							<th class="py-2 pr-4 text-right font-medium">Actions</th>
						</tr>
					</thead>
					<tbody>
						{#each invites as invitation (invitation.id)}
							<tr class="border-b border-border last:border-b-0 hover:bg-muted/30">
								<td class="px-4 py-2.5 font-medium">{invitation.email}</td>
								<td class="py-2 pr-4 capitalize">{invitation.role}</td>
								<td class="py-2 pr-4"><Badge variant={expired(invitation) ? 'secondary' : 'outline'}>{expired(invitation) ? 'Expired' : 'Pending'}</Badge></td>
								<td class="whitespace-nowrap py-2 pr-4 text-xs tabular-nums text-muted-foreground">
									<time datetime={invitation.expires_at}>{dateFormat.format(new Date(invitation.expires_at))}</time>
								</td>
								<td class="py-2 pr-4">
									<div class="flex items-center justify-end gap-1.5">
										{#if revokeId === invitation.id}
											<Button variant="destructive" size="sm" disabled={!!busyId} onclick={() => revoke(invitation)}>Confirm revoke</Button>
											<Button variant="outline" size="sm" disabled={!!busyId} onclick={() => revokeId = ''}>Cancel</Button>
										{:else}
											<Button variant="outline" size="sm" disabled={!!busyId} onclick={(event) => reissue(invitation, event.currentTarget as HTMLButtonElement)}
												title="Replaces the previous invitation link">{smtp ? 'Resend' : 'Renew link'}</Button>
											<Button variant="ghost" size="sm" disabled={!!busyId} onclick={() => { revokeId = invitation.id; actionError = null; }}>Revoke</Button>
										{/if}
									</div>
									{#if actionError?.id === invitation.id}<p role="alert" class="mt-1 text-xs text-destructive">{actionError.message}</p>{/if}
								</td>
							</tr>
						{/each}
					</tbody>
				</table>
			</div>
		{/if}
	</Card.Content>
</Card.Root>

<Dialog.Root open={open || !!receipt} onOpenChange={(next) => { if (!next) close(); }}>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content class="fixed top-1/2 left-1/2 z-60 max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-lg border border-border bg-card p-5 shadow-xl"
			onOpenAutoFocus={(event) => { event.preventDefault(); (receipt ? linkField : emailField)?.focus(); }}
			onCloseAutoFocus={(event) => event.preventDefault()}>
			<Dialog.Title class="text-base font-semibold tracking-tight">{receipt ? 'Invitation link' : 'Invite by email'}</Dialog.Title>
			{#if receipt}
				<Dialog.Description class="mt-1 text-[13px] text-muted-foreground">
					{#if receipt.delivery === 'sent'}Invitation emailed to {receipt.invitation.email}.
					{:else if receipt.delivery === 'failed'}Email delivery failed. Share this link with {receipt.invitation.email}.
					{:else}Share this link with {receipt.invitation.email}.{/if}
				</Dialog.Description>
				{#if expired(receipt.invitation)}
					<p role="status" class="mt-4 text-[13px] text-muted-foreground">This link has expired. Renew the invitation to get a new one.</p>
				{:else}
					<div class="mt-4 space-y-1.5">
						<Label for="invitation-link">Invitation link</Label>
						<Input id="invitation-link" bind:ref={linkField} value={link} readonly onclick={() => linkField?.select()} />
						<p class="text-xs text-muted-foreground">Copy this link before closing. It expires {dateFormat.format(new Date(receipt.invitation.expires_at))}.</p>
					</div>
				{/if}
				{#if copyError}<p role="status" class="mt-2 text-xs text-muted-foreground">{copyError}</p>{/if}
				<div class="mt-5 flex justify-end gap-2">
					<Button variant="outline" size="sm" onclick={close}>Done</Button>
					{#if !expired(receipt.invitation)}
						<Button variant="primary" size="sm" onclick={copyLink}><Icon name={copied ? 'check' : 'copy'} />{copied ? 'Copied' : 'Copy link'}</Button>
					{/if}
				</div>
			{:else}
				<Dialog.Description class="mt-1 text-[13px] text-muted-foreground">
					{smtp === true ? 'Send a link to join this site and choose a password.' : smtp === false ? 'Create a link to share. The recipient chooses their own password.' : 'Invite someone to join this site and choose a password.'}
				</Dialog.Description>
				<form class="mt-4 space-y-3" onsubmit={submit} novalidate>
					<div class="space-y-1.5">
						<Label for="invite-email">Email</Label>
						<Input id="invite-email" type="email" autocomplete="email" bind:ref={emailField} bind:value={email}
							aria-invalid={!!fields.email} aria-describedby={fields.email ? 'invite-email-error' : undefined} />
						{#if fields.email}<p id="invite-email-error" class="text-xs text-destructive">{fields.email}</p>{/if}
					</div>
					<div class="space-y-1.5">
						<Label for="invite-role">Role</Label>
						<Select id="invite-role" label="Role" value={role} items={roles} invalid={!!fields.role}
							triggerClass="w-full h-[var(--control-height)]" onValueChange={(value) => role = value as UserRole} />
						{#if fields.role}<p class="text-xs text-destructive">{fields.role}</p>{/if}
					</div>
					{#if error && error !== fields.email}<p role="alert" class="text-xs text-destructive">{error}</p>{/if}
					<div class="flex justify-end gap-2 pt-2">
						<Button variant="outline" size="sm" disabled={creating} onclick={close}>Cancel</Button>
						<Button variant="primary" size="sm" type="submit" disabled={creating}>{creating ? 'Creating…' : smtp ? 'Send invitation' : 'Create invitation'}</Button>
					</div>
				</form>
			{/if}
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
