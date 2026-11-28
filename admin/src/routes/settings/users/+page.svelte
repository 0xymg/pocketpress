<script lang="ts">
	/**
	 * Owner-only user management (plan section 9 routes: /settings/users).
	 * The server enforces owner-only access on every /api/admin/v1/users
	 * call; this page mirrors that client-side so editors get a friendly
	 * "no access" state instead of a wall of failed requests.
	 */
	import * as Card from '$lib/components/ui/card/index.js';
	import Select from '$lib/components/ui/select/select.svelte';
	import { Badge } from '$lib/components/ui/badge/index.js';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Dialog } from 'bits-ui';
	import Invitations from './Invitations.svelte';
	import { auth } from '$lib/auth.svelte';
	import { ApiError, createUser, listUsers, updateUser, type User, type UserRole } from '$lib/api';

	type LoadState = 'pending' | 'success' | 'error';

	const roles = [{ value: 'owner', label: 'Owner' }, { value: 'editor', label: 'Editor' }];
	const isOwner = $derived(auth.user?.role === 'owner');

	let users = $state<User[]>([]);
	let loadState = $state<LoadState>('pending');
	let loadError = $state('');

	let newName = $state('');
	let newEmail = $state('');
	let newPassword = $state('');
	let newRole = $state<UserRole>('editor');
	let creating = $state(false);
	let createError = $state('');
	let createFieldErrors = $state<Record<string, string>>({});
	let addOpen = $state(false);
	let inviteOpen = $state(false);
	let addTrigger = $state<HTMLButtonElement | null>(null);
	let inviteTrigger = $state<HTMLButtonElement | null>(null);
	let nameField = $state<HTMLInputElement | null>(null);
	let addedName = $state('');

	let rowBusy = $state<Record<string, boolean>>({});
	let rowErrors = $state<Record<string, string>>({});

	async function loadUsers() {
		loadState = 'pending';
		try {
			const { users: fetched } = await listUsers();
			users = fetched;
			loadState = 'success';
		} catch (err) {
			loadError = err instanceof Error ? err.message : 'Unable to load users.';
			loadState = 'error';
		}
	}

	$effect(() => {
		if (isOwner) {
			loadUsers();
		}
	});

	async function handleCreate(event: SubmitEvent) {
		event.preventDefault();
		if (creating) return;
		createError = '';
		createFieldErrors = {};
		creating = true;

		try {
			const { user } = await createUser({
				name: newName,
				email: newEmail,
				password: newPassword,
				role: newRole
			});
			users = [...users, user];
			addedName = user.name;
			closeAdd();
		} catch (err) {
			if (err instanceof ApiError && err.code === 'validation_failed') {
				createFieldErrors = err.details ?? {};
				createError = err.message;
			} else if (err instanceof ApiError) {
				createError = err.message;
			} else {
				createError = 'Unable to create user.';
			}
		} finally {
			creating = false;
		}
	}

	function closeAdd() {
		addOpen = false;
		newName = '';
		newEmail = '';
		newPassword = '';
		newRole = 'editor';
		createError = '';
		createFieldErrors = {};
	}

	function describeUpdateError(err: unknown): string {
		if (err instanceof ApiError && err.code === 'last_owner') {
			return "This is the last owner — promote another user to owner first.";
		}
		if (err instanceof ApiError) return err.message;
		return err instanceof Error ? err.message : 'Unable to update user.';
	}

	async function toggleActive(user: User) {
		rowErrors = { ...rowErrors, [user.id]: '' };
		rowBusy = { ...rowBusy, [user.id]: true };
		try {
			const { user: updated } = await updateUser(user.id, { active: !user.active });
			users = users.map((u) => (u.id === updated.id ? updated : u));
		} catch (err) {
			rowErrors = { ...rowErrors, [user.id]: describeUpdateError(err) };
		} finally {
			rowBusy = { ...rowBusy, [user.id]: false };
		}
	}

	async function changeRole(user: User, role: UserRole) {
		if (role === user.role) return;
		rowErrors = { ...rowErrors, [user.id]: '' };
		rowBusy = { ...rowBusy, [user.id]: true };
		try {
			const { user: updated } = await updateUser(user.id, { role });
			users = users.map((u) => (u.id === updated.id ? updated : u));
		} catch (err) {
			rowErrors = { ...rowErrors, [user.id]: describeUpdateError(err) };
		} finally {
			rowBusy = { ...rowBusy, [user.id]: false };
		}
	}
</script>

<header class="mb-6 flex max-w-6xl flex-wrap items-center justify-between gap-3 pt-1 compact:mb-4">
	<div>
		<h1 class="pp-page-title">Users</h1>
		<p class="mt-1.5 text-[13px] leading-5 text-muted-foreground">Manage who can sign in to this site.</p>
	</div>
	{#if isOwner}
		<div class="flex flex-wrap items-center gap-2">
			<Button size="sm" variant="outline" bind:ref={addTrigger} aria-haspopup="dialog"
				onclick={() => { addedName = ''; addOpen = true; }}>Add user</Button>
			<Button size="sm" variant="primary" bind:ref={inviteTrigger} aria-haspopup="dialog"
				onclick={() => { addedName = ''; inviteOpen = true; }}><Icon name="plus" /> Invite by email</Button>
		</div>
	{/if}
</header>

{#if !isOwner}
			<Card.Root class="max-w-6xl">
				<Card.Content class="py-10 text-center text-sm text-stone-500">
					You don't have access to this page. Ask an owner for access.
				</Card.Content>
			</Card.Root>
		{:else}
			{#if addedName}<p role="status" class="mb-3 text-[13px] text-muted-foreground">{addedName} added.</p>{/if}
			<Card.Root class="max-w-6xl overflow-hidden">
				<Card.Header class="border-b border-border px-4 py-3">
					<Card.Title class="text-[13px] font-semibold">All users</Card.Title>
				</Card.Header>
				<Card.Content class="p-0">
					{#if loadState === 'pending'}
						<p class="px-4 py-6 text-sm text-muted-foreground">Loading users…</p>
					{:else if loadState === 'error'}
						<p class="px-4 py-6 text-sm text-destructive">{loadError}</p>
					{:else}
						<div class="overflow-x-auto">
							<table class="w-full text-left text-[13px]">
								<thead>
									<tr class="border-b border-border bg-muted/50 text-xs text-muted-foreground">
										<th class="py-2 pl-4 pr-3 font-medium">Name</th>
										<th class="py-2 pr-4 font-medium">Role</th>
										<th class="py-2 pr-4 font-medium">Active</th>
										<th class="py-2 pr-4 font-medium">Last login</th>
										<th class="py-2 pr-4 font-medium">Actions</th>
									</tr>
								</thead>
								<tbody>
									{#each users as user (user.id)}
										<tr class="border-b border-border align-middle last:border-b-0 hover:bg-muted/30">
											<td class="py-2.5 pr-3 pl-4 compact:py-1.5">
												<span class="block font-medium text-foreground">{user.name}</span>
												<span class="block text-xs text-muted-foreground">{user.email}</span>
											</td>
											<td class="py-2 pr-4">
												<Select label={'Role for ' + user.name} value={user.role} items={roles}
													disabled={rowBusy[user.id]} onValueChange={(role) => changeRole(user, role as UserRole)} />
											</td>
											<td class="py-2 pr-4">
												<Badge variant={user.active ? 'outline' : 'secondary'}>
													{user.active ? 'Active' : 'Inactive'}
												</Badge>
											</td>
											<td class="py-2 pr-4 text-stone-500">
												{user.last_login_at ? new Date(user.last_login_at).toLocaleString() : 'Never'}
											</td>
											<td class="py-2 pr-4">
												<Button
													variant="outline"
													size="sm"
													disabled={rowBusy[user.id]}
													onclick={() => toggleActive(user)}
												>
													{user.active ? 'Deactivate' : 'Activate'}
												</Button>
											</td>
										</tr>
										{#if rowErrors[user.id]}
											<tr>
												<td colspan="5" class="pb-2 text-xs text-destructive">{rowErrors[user.id]}</td>
											</tr>
										{/if}
									{/each}
								</tbody>
							</table>
						</div>
					{/if}
				</Card.Content>
			</Card.Root>

			<Invitations bind:open={inviteOpen} trigger={inviteTrigger} />

			<Dialog.Root open={addOpen} onOpenChange={(open) => { if (!open && !creating) closeAdd(); }}>
				<Dialog.Portal>
					<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
					<Dialog.Content class="fixed top-1/2 left-1/2 z-60 max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-lg -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-lg border border-border bg-card p-5 shadow-xl"
						onOpenAutoFocus={(event) => { event.preventDefault(); nameField?.focus(); }}
						onCloseAutoFocus={(event) => { event.preventDefault(); addTrigger?.focus(); }}>
					<Dialog.Title class="text-base font-semibold tracking-tight">Add user</Dialog.Title>
					<Dialog.Description class="mt-1 text-[13px] text-muted-foreground">Create an account with a password for immediate sign-in.</Dialog.Description>
					<form class="mt-4 space-y-4" onsubmit={handleCreate} novalidate>
						<div class="grid gap-4 sm:grid-cols-2">
							<div class="space-y-1.5">
								<Label for="new-user-name">Name</Label>
								<Input id="new-user-name" bind:ref={nameField} bind:value={newName} aria-invalid={!!createFieldErrors.name} />
								{#if createFieldErrors.name}
									<p class="text-xs text-destructive">{createFieldErrors.name}</p>
								{/if}
							</div>

							<div class="space-y-1.5">
								<Label for="new-user-email">Email</Label>
								<Input
									id="new-user-email"
									type="email"
									bind:value={newEmail}
									aria-invalid={!!createFieldErrors.email}
								/>
								{#if createFieldErrors.email}
									<p class="text-xs text-destructive">{createFieldErrors.email}</p>
								{/if}
							</div>

							<div class="space-y-1.5">
								<Label for="new-user-password">Password</Label>
								<Input
									id="new-user-password"
									type="password"
									autocomplete="new-password"
									bind:value={newPassword}
									aria-invalid={!!createFieldErrors.password}
								/>
								{#if createFieldErrors.password}
									<p class="text-xs text-destructive">{createFieldErrors.password}</p>
								{/if}
							</div>

							<div class="space-y-1.5">
								<Label for="new-user-role">Role</Label>
								<Select id="new-user-role" label="Role" value={newRole} items={roles}
									triggerClass="w-full h-[var(--control-height)]" onValueChange={(role) => { newRole = role as UserRole; }} />
							</div>
						</div>

						{#if createError}
							<p class="text-sm text-destructive" role="alert">{createError}</p>
						{/if}

						<div class="flex justify-end gap-2">
							<Button variant="outline" size="sm" disabled={creating} onclick={closeAdd}>Cancel</Button>
							<Button type="submit" variant="primary" size="sm" disabled={creating}>{creating ? 'Creating…' : 'Create user'}</Button>
						</div>
					</form>
					</Dialog.Content>
				</Dialog.Portal>
			</Dialog.Root>
	{/if}
