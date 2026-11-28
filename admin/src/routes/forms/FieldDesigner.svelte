<script lang="ts">
	import { tick } from 'svelte';
	import gripIcon from 'iconoir/icons/drag.svg';
	import { Button } from '$lib/components/ui/button/index.js';
	import Icon from '$lib/components/ui/icon/Icon.svelte';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';
	import { Textarea } from '$lib/components/ui/textarea/index.js';
	import Select from '$lib/components/ui/select/select.svelte';
	import { formRows, fieldColumnClass } from '$lib/form-layout';
	import type { FormField, FormFieldType, FormStep } from '$lib/public-forms';
	import { copyKey, fieldRow, fieldTypes, fieldValue, groupedRows, placeRow, type FieldRow } from './form-designer';
	import FieldProperties from './FieldProperties.svelte';

	let { rows = $bindable(), steps = $bindable(), invalid }: {
		rows: FieldRow[]; steps?: FormStep[]; invalid: Record<string,string>;
	} = $props();
	const groups = $derived(steps?.length ? steps : [{ id: '', title: '', description: '' }]);
	let selected = $state<number | null>(null);
	let editingStep = $state<string | null>(null);
	let activeStep = $state('');
	let removing = $state<string | null>(null);
	const currentStep = $derived(groups.find(group => group.id === activeStep)?.id ?? groups[0].id);
	const inStep = (id:string) => rows.filter(row => (row.field.step_id || '') === id);
	type Drag = { kind: 'palette'; type: FormFieldType } | { kind: 'field'; uid: number } | { kind: 'step'; id: string };
	let drag = $state<Drag | null>(null);
	let marker = $state('');
	const canAdd = $derived(rows.length < 32);
	let announcement = $state('');

	function nextStep(): FormStep {
		let index = (steps?.length ?? 0) + 1;
		while (steps?.some(step => step.id === 'step_' + index || step.title === 'Step ' + index)) index++;
		return { id: 'step_' + index, title: 'Step ' + index };
	}
	function addStep() {
		if ((steps?.length ?? 0) >= 12) return;
		if (!steps?.length && rows.length) {
			const first = nextStep();
			steps = [first];
			for (const row of rows) row.field.step_id = first.id;
		}
		const step = nextStep();
		steps = [...(steps ?? []),step];
		activeStep = editingStep = step.id;
		removing = null;
		void tick().then(() => document.getElementById('step-title-' + step.id)?.focus());
	}
	function removeStep(id: string) {
		if (!steps) return;
		const index = steps.findIndex(step => step.id === id);
		if (index < 0) return;
		const rest = steps.filter(step => step.id !== id);
		const destination = rest[Math.min(index,rest.length - 1)]?.id;
		for (const row of inStep(id)) row.field.step_id = destination;
		steps = rest.length ? rest : undefined;
		rows = groupedRows(rows, steps);
		activeStep = destination ?? '';
		removing = editingStep = null;
		announcement = 'Step removed. Its fields have been kept.';
	}
	function reorderStep(id: string, target: string, after: boolean) {
		if (!steps || id === target) return;
		const source = steps.find(step => step.id === id);
		if (!source) return;
		const rest = steps.filter(step => step.id !== id);
		const index = rest.findIndex(step => step.id === target);
		if (index < 0) return;
		rest.splice(index + Number(after),0,source);
		steps = rest;
		rows = groupedRows(rows, steps);
		announcement = 'Step order updated.';
	}
	function focusField(uid: number) {
		selected = uid;
		void tick().then(() => document.getElementById('label-' + uid)?.focus());
	}
	function add(type: FormFieldType, stepId = currentStep, before: number | null = null, width?: FormField['width']) {
		if (!canAdd) return;
		const row = fieldRow({ key: '', label: '', type, required: false, width });
		rows = placeRow(rows,row,stepId,before,steps);
		activeStep = stepId;
		focusField(row.uid);
	}
	function move(uid: number, stepId: string, before: number | null) {
		const row = rows.find(item => item.uid === uid);
		if (!row) return;
		rows = placeRow(rows,row,stepId,before,steps);
		activeStep = stepId;
		announcement = (row.field.label || 'Field') + ' moved.';
	}
	function shift(row: FieldRow, direction: number) {
		const stepId = row.field.step_id || '';
		const siblings = inStep(stepId);
		const index = siblings.findIndex(item => item.uid === row.uid);
		if (index + direction < 0 || index + direction >= siblings.length) return;
		move(row.uid,stepId,siblings[index + (direction < 0 ? -1 : 2)]?.uid ?? null);
	}
	function duplicate(row: FieldRow) {
		if (!canAdd) return;
		const field = fieldValue(row);
		const copy = fieldRow({ ...field, label: ((field.label || 'Field').slice(0,115) + ' copy'), key: copyKey(field.key,rows) });
		const stepId = row.field.step_id || '';
		const siblings = inStep(stepId);
		const next = siblings[siblings.findIndex(item => item.uid === row.uid) + 1];
		rows = placeRow(rows,copy,stepId,next?.uid ?? null,steps);
		focusField(copy.uid);
	}
	function start(event: DragEvent, data: Drag) {
		event.stopPropagation();
		drag = data;
		marker = '';
		if (event.dataTransfer) {
			event.dataTransfer.effectAllowed = data.kind === 'palette' ? 'copy' : 'move';
			event.dataTransfer.setData('application/x-pocketpress-form',data.kind);
		}
	}
	function finish() { drag = null; marker = ''; }
	function accept(event: DragEvent, key: string) {
		event.preventDefault();
		event.stopPropagation();
		if (event.dataTransfer) event.dataTransfer.dropEffect = drag?.kind === 'palette' ? 'copy' : 'move';
		marker = key;
	}
	function afterCenter(event: DragEvent, horizontal: boolean) {
		const rect = (event.currentTarget as HTMLElement).getBoundingClientRect();
		return horizontal ? event.clientX > rect.left + rect.width/2 : event.clientY > rect.top + rect.height/2;
	}
	function sideBySide(event: DragEvent, line: FieldRow[]) {
		const tile = event.currentTarget as HTMLElement;
		return line.length > 1 && !!tile.parentElement && tile.parentElement.clientWidth > tile.clientWidth + 8;
	}
	function fieldTarget(event: DragEvent, stepId: string, target: FieldRow | null, horizontal = false) {
		if (!drag || drag.kind === 'step') return;
		const after = target && afterCenter(event,horizontal);
		accept(event,target ? 'field-' + target.uid + (after ? '-after' : '-before') : 'end-' + stepId);
		if (event.type !== 'drop') return;
		const siblings = inStep(stepId);
		const index = target ? siblings.findIndex(item => item.uid === target.uid) : -1;
		const before = target ? siblings[index + Number(after)]?.uid ?? null : null;
		if (drag.kind === 'palette') add(drag.type,stepId,before);
		else if (drag.uid !== target?.uid) move(drag.uid,stepId,before);
		finish();
	}
	// A free cell accepts a field beside its neighbor at the available width.
	function openColumn(line: FieldRow[]) {
		const used = line.reduce((n,row) => n + (row.field.width === 'third' ? 4 : row.field.width === 'half' ? 6 : 12),0);
		if (used === 6) return 'half';
		if (used === 4 || used === 8) return 'third';
	}
	function columnTarget(event: DragEvent, stepId: string, tail: FieldRow, before: number | null, width: 'half' | 'third') {
		if (!drag || drag.kind === 'step') return;
		accept(event,'column-' + tail.uid);
		if (event.type !== 'drop') return;
		if (drag.kind === 'palette') add(drag.type,stepId,before,width);
		else {
			const uid = drag.uid;
			const row = rows.find(item => item.uid === uid);
			if (row && row.uid !== tail.uid) {
				row.field.width = width;
				row.field.new_row = undefined;
				move(uid,stepId,before);
			}
		}
		finish();
	}
	function groupTarget(event: DragEvent, stepId: string) {
		if (drag?.kind !== 'step') { fieldTarget(event,stepId,null); return; }
		const after = afterCenter(event,false);
		accept(event,'step-' + stepId + (after ? '-after' : '-before'));
		if (event.type === 'drop') { reorderStep(drag.id,stepId,after); finish(); }
	}
	export async function focusIssue(key: string) {
		const field = /^fields\.(\d+)\.(\w+)/.exec(key);
		const step = /^steps\.(\d+)\.(\w+)/.exec(key);
		let target = '';
		if (field && rows[Number(field[1])]) {
			const row = rows[Number(field[1])];
			selected = row.uid;
			target = field[2] + '-' + row.uid;
		} else if (step && steps?.[Number(step[1])]) {
			activeStep = editingStep = steps[Number(step[1])].id;
			target = 'step-' + (step[2] === 'description' ? 'description' : 'title') + '-' + activeStep;
		}
		await tick();
		if (target) document.getElementById(target)?.focus();
	}
</script>

<section class="@container/form-grid min-w-0 rounded-lg border border-border bg-card">
	<header class="flex flex-wrap items-center justify-between gap-2 border-b border-border px-4 py-2.5">
		<h2 class="text-[13px] font-semibold">Fields</h2>
		<div class="flex gap-1.5"><Button variant="ghost" size="sm" disabled={(steps?.length ?? 0) >= 12} onclick={addStep}><Icon name="pages" /> Add step</Button>
		<Button variant="outline" size="sm" disabled={!canAdd} onclick={() => add('text')}><Icon name="plus" /> Add field</Button></div>
	</header>
	<div class="border-b border-border bg-muted/20 px-4 py-3">
		<div class="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs font-medium text-muted-foreground">
			<span>Drag or click to add a field</span>
			{#if groups.length > 1}
				<div class="flex items-center gap-1.5"><span>Add to</span><Select label="Add fields to step" value={currentStep}
					items={groups.map((step,i) => ({value:step.id,label:step.title || 'Step ' + (i+1)}))} onValueChange={value => activeStep = value} /></div>
			{/if}
		</div>
		<div class="grid grid-cols-2 gap-1.5 @sm/form-grid:grid-cols-3 @lg/form-grid:grid-cols-5">
			{#each fieldTypes as type}
				<button type="button" class="flex min-w-0 cursor-grab items-center gap-1.5 rounded-md border border-border bg-card px-2.5 py-1.5 text-left text-xs hover:border-foreground/30 hover:bg-muted disabled:opacity-50 active:cursor-grabbing" disabled={!canAdd}
					draggable={canAdd} data-palette={type.value} aria-label={'Add ' + type.label + ' field'} onclick={() => add(type.value)}
					ondragstart={e => start(e,{kind:'palette',type:type.value})} ondragend={finish}><span class="field-icon size-3.5 text-muted-foreground" style:--icon={'url("' + type.icon + '")'} aria-hidden="true"></span>{type.label}</button>
			{/each}
		</div>
	</div>
	<div class="space-y-3 p-3">
	{#each groups as group, groupIndex (group.id)}
		{@const siblings = inStep(group.id)}
		{@const lines = formRows(siblings,row => row.field)}
		<div role="group" aria-label={group.title || (group.id ? 'Untitled step' : 'Form canvas')} data-step={group.id}
			class={['min-w-0 rounded-md',group.id && 'border border-border',marker === 'step-' + group.id + '-before' && 'step-before',marker === 'step-' + group.id + '-after' && 'step-after']}
			ondragover={e => groupTarget(e,group.id)} ondrop={e => groupTarget(e,group.id)}>
			{#if group.id}
			<header class="flex flex-wrap items-center gap-1.5 border-b border-border bg-muted/25 px-2 py-1.5">
				<button type="button" class="grip" draggable="true" aria-label={'Drag step ' + (groupIndex+1)} title="Drag to reorder step" ondragstart={e => start(e,{kind:'step',id:group.id})} ondragend={finish}><span class="field-icon size-3.5" style:--icon={'url("' + gripIcon + '")'} aria-hidden="true"></span></button>
				<button type="button" class="mr-auto min-w-0 truncate rounded px-1 text-left text-[13px] font-medium hover:underline" aria-expanded={editingStep === group.id}
					onclick={() => { activeStep = group.id; editingStep = editingStep === group.id ? null : group.id; }}>{group.title || 'Untitled step'}</button>
				<Button size="icon" variant="ghost" class="size-7" title="Move step up" aria-label={'Move step ' + (groupIndex+1) + ' up'} disabled={groupIndex === 0} onclick={() => reorderStep(group.id,groups[groupIndex-1].id,false)}><Icon name="navArrowDown" class="size-3 rotate-180"/></Button>
				<Button size="icon" variant="ghost" class="size-7" title="Move step down" aria-label={'Move step ' + (groupIndex+1) + ' down'} disabled={groupIndex === groups.length - 1} onclick={() => reorderStep(group.id,groups[groupIndex+1].id,true)}><Icon name="navArrowDown" class="size-3"/></Button>
				<Button size="icon" variant="ghost" class="size-7" title="Remove step" aria-label={'Remove step ' + (groupIndex+1)} onclick={() => removing = group.id}><Icon name="trash" class="size-3.5"/></Button>
			</header>
			{#if removing === group.id}
				<div class="space-y-2 border-b border-border p-3 text-xs"><p>Remove this step? {groups.length === 1 ? 'Its fields will stay on a single page.' : 'Its fields will move to ' + ((groups[groupIndex + 1] || groups[groupIndex - 1]).title || 'the adjacent step') + '.'}</p>
					<Button size="sm" variant="outline" onclick={() => removeStep(group.id)}>Confirm remove step</Button>
					<Button size="sm" variant="ghost" onclick={() => removing = null}>Cancel</Button>
				</div>
			{/if}
			{#if editingStep === group.id}
				<div class="grid gap-3 border-b border-border p-3 sm:grid-cols-2">
					<div class="space-y-1.5"><Label for={'step-title-' + group.id}>Step title</Label><Input id={'step-title-' + group.id} value={group.title} maxlength={120} oninput={e => { if (steps) steps[groupIndex].title = e.currentTarget.value; }} /></div>
					<div class="space-y-1.5"><Label for={'step-description-' + group.id}>Step description</Label><Textarea id={'step-description-' + group.id} rows={1} value={group.description ?? ''} maxlength={500} oninput={e => { if (steps) steps[groupIndex].description = e.currentTarget.value; }} /></div>
				</div>
			{/if}
			{/if}
			<div class={['space-y-2',group.id && 'p-2.5']}>
				{#each lines as line}
					{@const width = openColumn(line)}
					<div class="grid grid-cols-1 gap-2 @md/form-grid:grid-cols-12" data-field-line>
						{#each line as row (row.uid)}
							{@const type = fieldTypes.find(type => type.value === row.field.type)!}
							<button type="button" draggable="true" data-field-tile={row.field.key} data-field-uid={row.uid} aria-expanded={selected === row.uid} aria-label={'Edit ' + (row.field.label || 'untitled field')}
								class={['tile group flex min-w-0 cursor-grab items-center gap-2 rounded-md border bg-card p-2.5 text-left hover:bg-muted/30 active:cursor-grabbing',fieldColumnClass(row.field.width),selected === row.uid ? 'border-foreground/55' : 'border-border',
								marker === 'field-' + row.uid + '-before' && 'drop-before', marker === 'field-' + row.uid + '-after' && 'drop-after', line.length > 1 && 'columns']}
								onclick={() => { activeStep=group.id; selected = selected === row.uid ? null : row.uid; }}
								ondragstart={e => start(e,{kind:'field',uid:row.uid})} ondragend={finish}
								ondragover={e => fieldTarget(e,group.id,row,sideBySide(e,line))}
								ondrop={e => fieldTarget(e,group.id,row,sideBySide(e,line))}>
								<span class="field-icon size-3.5 text-muted-foreground" style:--icon={'url("' + gripIcon + '")'} aria-hidden="true"></span>
								<span class="min-w-0"><span class="block truncate text-[13px] font-medium">{row.field.label || 'Untitled field'}{#if row.field.required}<span class="text-muted-foreground"> *</span>{/if}</span><span class="block truncate text-xs text-muted-foreground">{type.label}</span></span>
							</button>
						{/each}
						{#if width}
							{@const tail = line[line.length - 1]}
							{@const next = siblings[siblings.findIndex(item => item.uid === tail.uid) + 1]?.uid ?? null}
							<button type="button" data-column-after={tail.field.key} disabled={!canAdd && !drag} aria-label={'Add field beside ' + (tail.field.label || 'untitled field')}
								class={['hidden items-center justify-center gap-1 rounded-md border border-dashed border-border px-2 py-1 text-xs text-muted-foreground hover:bg-muted/30 @md/form-grid:flex',fieldColumnClass(width),marker === 'column-' + tail.uid && 'border-primary bg-accent text-accent-foreground']}
								onclick={() => add('text',group.id,next,width)} ondragover={e => columnTarget(e,group.id,tail,next,width)} ondrop={e => columnTarget(e,group.id,tail,next,width)}>
								<Icon name="plus" class="size-3"/> {drag ? 'Drop beside' : 'Add beside'}
							</button>
						{/if}
					</div>
					{@const active = line.find(row => row.uid === selected)}
					{#if active}
						{@const index = rows.findIndex(row => row.uid === selected)}
						{@const within = siblings.findIndex(row => row.uid === selected)}
						<div class="space-y-2">
							<div class="flex flex-wrap items-center gap-1">
								<Button variant="ghost" size="sm" aria-label={'Move field ' + (index + 1) + ' up'} disabled={!within} onclick={() => shift(active,-1)}><Icon name="navArrowDown" class="rotate-180"/>Move up</Button>
								<Button variant="ghost" size="sm" aria-label={'Move field ' + (index + 1) + ' down'} disabled={within === siblings.length - 1} onclick={() => shift(active,1)}><Icon name="navArrowDown"/>Move down</Button>
								<Button variant="ghost" size="sm" aria-label={'Duplicate field ' + (index + 1)} disabled={!canAdd} onclick={() => duplicate(active)}><Icon name="copy"/>Duplicate</Button>
								<Button variant="ghost" size="sm" aria-label={'Remove field ' + (index + 1)} onclick={() => { rows=rows.filter(row => row.uid !== active.uid); selected=null; }}><Icon name="trash"/>Remove</Button>
							</div>
							<FieldProperties bind:row={rows[index]} {index} {steps} {invalid} onMove={step => move(active.uid,step,null)} />
						</div>
					{/if}
				{/each}
				<button type="button" aria-label={group.id ? 'Add field to ' + (group.title || 'untitled step') : 'Add a field to the canvas'}
					data-append={group.id} disabled={!canAdd && !drag}
					class={['w-full rounded-md border border-dashed border-border px-3 py-2 text-xs text-muted-foreground hover:bg-muted/30',!siblings.length && 'py-5',marker === 'end-' + group.id && 'border-primary bg-accent text-accent-foreground']}
					onclick={() => add('text',group.id)} ondragover={e => fieldTarget(e,group.id,null)} ondrop={e => fieldTarget(e,group.id,null)}>
					<Icon name="plus" class="mr-0.5 inline-block size-3 align-middle"/> {siblings.length === 0 || drag ? 'Drop a field here' : 'Add field here'}
				</button>
			</div>
		</div>
	{/each}
	</div>
	<span class="sr-only" aria-live="polite">{announcement}</span>
</section>

<style>
	.field-icon { display:inline-block; flex-shrink:0; background-color:currentColor; mask:var(--icon) center/contain no-repeat; }
	.grip { display: grid; place-items:center; width: 1.5rem; height:1.75rem; cursor: grab; color: var(--muted-foreground); }
	.grip:active { cursor: grabbing; }
	.tile { position:relative; }
	.drop-before::before,.drop-after::after { content:''; position:absolute; left:0; right:0; height:3px; border-radius:2px; background:var(--primary); }
	.drop-before::before { top:-3px; } .drop-after::after { bottom:-3px; }
	@container form-grid (min-width: 28rem) {
		.columns.drop-before::before,.columns.drop-after::after { width:3px; height:auto; top:0; bottom:0; }
		.columns.drop-before::before { left:-3px; right:auto; } .columns.drop-after::after { left:auto; right:-3px; }
	}
	.step-before { box-shadow:0 -3px 0 var(--primary); } .step-after { box-shadow:0 3px 0 var(--primary); }
</style>
