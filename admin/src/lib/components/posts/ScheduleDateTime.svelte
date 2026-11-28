<script lang="ts">
	import { getLocalTimeZone, today, toCalendarDate, type CalendarDate, type DateValue } from '@internationalized/date';
	import { Popover } from 'bits-ui';
	import { Button } from '$lib/components/ui/button/index.js';
	import Calendar from '$lib/components/ui/calendar/calendar.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';

	let {
		date = $bindable(), time = $bindable(''), dateTrigger = $bindable(null), timezone, disabled, error
	}: {
		date: CalendarDate | undefined;
		time: string;
		dateTrigger?: HTMLButtonElement | null;
		timezone: string;
		disabled: boolean;
		error: string;
	} = $props();

	const id = $props.id();
	const zone = getLocalTimeZone();
	const format = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeZone: zone });
	let open = $state(false);
	const description = $derived(error ? `${id}-timezone ${id}-error` : `${id}-timezone`);

	function selectDay(day: DateValue | undefined) {
		if (!day) return;
		date = toCalendarDate(day);
		open = false;
	}
</script>

<div class="space-y-2.5">
	<div class="space-y-1">
		<Label for={`${id}-date`}>Date</Label>
		<Popover.Root bind:open>
			<Popover.Trigger id={`${id}-date`} {disabled}>
				{#snippet child({ props })}
					<Button
						{...props}
						bind:ref={dateTrigger}
						variant="outline"
						size="sm"
						class="w-full justify-start px-2.5 text-left focus-visible:bg-accent focus-visible:underline focus-visible:ring-0 focus-visible:ring-offset-0"
						aria-label={date ? `Date, ${format.format(date.toDate(zone))}` : 'Choose a date'}
						aria-describedby={description}
						aria-invalid={!!error}
					>
						<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.35" stroke-linecap="round" aria-hidden="true"><rect x="3.5" y="4.5" width="13" height="12" rx="2" /><path d="M7 3v3m6-3v3M4 8h12" /></svg>
						{date ? format.format(date.toDate(zone)) : 'Choose a date'}
					</Button>
				{/snippet}
			</Popover.Trigger>
			<Popover.Portal>
				<Popover.Content align="start" sideOffset={6} class="z-60 w-[min(17.5rem,calc(100vw-1.5rem))] rounded-lg border border-stone-200 bg-popover text-popover-foreground shadow-lg">
					<Calendar value={date} onValueChange={selectDay} minValue={today(zone)} calendarLabel="Publish date" weekdayFormat="short" preventDeselect />
				</Popover.Content>
			</Popover.Portal>
		</Popover.Root>
	</div>
	<div class="space-y-1">
		<Label for={`${id}-time`}>Time</Label>
		<Input
			id={`${id}-time`}
			type="time"
			class="h-8 appearance-none px-2.5 shadow-none focus-visible:ring-0"
			bind:value={time}
			{disabled}
			aria-describedby={description}
			aria-invalid={!!error}
		/>
	</div>
	<p id={`${id}-timezone`} class="text-xs text-stone-600">{timezone}</p>
	{#if error}
		<p id={`${id}-error`} class="text-xs text-destructive" role="alert">{error}</p>
	{/if}
</div>
