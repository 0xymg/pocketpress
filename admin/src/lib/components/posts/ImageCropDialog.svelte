<script lang="ts">
	import { onDestroy } from 'svelte';
	import { Dialog } from 'bits-ui';
	import { ApiError, uploadMedia } from '$lib/api';
	import { Button } from '$lib/components/ui/button/index.js';
	import { Input } from '$lib/components/ui/input/index.js';
	import { Label } from '$lib/components/ui/label/index.js';

	let { src, alt, onApply, onClose }: {
		src: string;
		alt: string;
		onApply: (url: string) => void;
		onClose: () => void;
	} = $props();

	type Point = { x: number; y: number };
	type Crop = Point & { width: number; height: number };
	const controls = [
		{ key: 'x', label: 'Left' }, { key: 'y', label: 'Top' },
		{ key: 'width', label: 'Width' }, { key: 'height', label: 'Height' }
	] as const;
	const id = $props.id();
	const upload = new AbortController();
	let image: HTMLImageElement;
	let stage: HTMLDivElement;
	let sourceWidth = $state(0);
	let sourceHeight = $state(0);
	let crop = $state<Crop>({ x: 0, y: 0, width: 0, height: 0 });
	let drag: { pointerId: number; start: Point; previous: Crop } | null = null;
	let loading = $state(true);
	let saving = $state(false);
	let error = $state('');
	const changed = $derived(crop.x !== 0 || crop.y !== 0 || crop.width !== sourceWidth || crop.height !== sourceHeight);

	onDestroy(() => upload.abort());

	function reset() {
		crop = { x: 0, y: 0, width: sourceWidth, height: sourceHeight };
	}

	function loaded() {
		sourceWidth = image.naturalWidth;
		sourceHeight = image.naturalHeight;
		if (!sourceWidth || !sourceHeight) {
			loadFailed();
			return;
		}
		loading = false;
		error = '';
		reset();
	}

	function loadFailed() {
		loading = false;
		error = 'This image could not be loaded for cropping. If it comes from another site, upload it to Media first.';
	}

	function clamp(value: number, min: number, max: number) {
		return Math.min(max, Math.max(min, Math.round(value)));
	}

	function setCrop(key: keyof Crop, input: HTMLInputElement) {
		if (!Number.isFinite(input.valueAsNumber)) {
			input.value = String(crop[key]);
			return;
		}
		const next = { ...crop, [key]: input.valueAsNumber };
		const x = clamp(next.x, 0, sourceWidth - 1);
		const y = clamp(next.y, 0, sourceHeight - 1);
		crop = { x, y, width: clamp(next.width, 1, sourceWidth - x), height: clamp(next.height, 1, sourceHeight - y) };
		input.value = String(crop[key]);
	}

	function pointAt(event: PointerEvent): Point {
		const bounds = stage.getBoundingClientRect();
		return {
			x: clamp((event.clientX - bounds.left) * sourceWidth / bounds.width, 0, sourceWidth),
			y: clamp((event.clientY - bounds.top) * sourceHeight / bounds.height, 0, sourceHeight)
		};
	}

	function startDrag(event: PointerEvent) {
		if (saving || !sourceWidth || !sourceHeight || drag || !event.isPrimary || event.button !== 0) return;
		event.preventDefault();
		stage.setPointerCapture?.(event.pointerId);
		drag = { pointerId: event.pointerId, start: pointAt(event), previous: crop };
	}

	function drawCrop(event: PointerEvent) {
		if (!drag || drag.pointerId !== event.pointerId) return;
		const end = pointAt(event);
		const x = Math.min(end.x, drag.start.x);
		const y = Math.min(end.y, drag.start.y);
		const width = Math.abs(end.x - drag.start.x);
		const height = Math.abs(end.y - drag.start.y);
		if (width && height) crop = { x, y, width, height };
	}

	function endDrag(event: PointerEvent) {
		if (!drag || drag.pointerId !== event.pointerId) return;
		drawCrop(event);
		drag = null;
	}

	function cancelDrag() {
		if (!drag) return;
		crop = drag.previous;
		drag = null;
	}

	async function applyCrop() {
		if (saving || loading || !sourceWidth || !changed) return;
		saving = true;
		error = '';
		try {
			const maxSide = 4096;
			const scale = Math.min(1, maxSide / Math.max(crop.width, crop.height));
			const canvas = document.createElement('canvas');
			canvas.width = Math.max(1, Math.round(crop.width * scale));
			canvas.height = Math.max(1, Math.round(crop.height * scale));
			const ctx = canvas.getContext('2d');
			if (!ctx) throw new Error('Cropping is unavailable in this browser.');
			ctx.drawImage(image, crop.x, crop.y, crop.width, crop.height, 0, 0, canvas.width, canvas.height);

			const pathname = new URL(src, location.href).pathname;
			const filename = (pathname.split('/').pop() || 'image').replace(/\.[^.]+$/, '').replace(/[^a-zA-Z0-9_-]/g, '-').slice(0, 80);
			const requestedType = /\.jpe?g$/i.test(pathname) ? 'image/jpeg' : /\.png$/i.test(pathname) ? 'image/png' : 'image/webp';
			const blob = await new Promise<Blob>((resolve, reject) => {
				canvas.toBlob((result) => result ? resolve(result) : reject(new Error('Could not create the cropped image.')), requestedType, 0.92);
			});
			if (upload.signal.aborted) return;
			const extension = blob.type === 'image/jpeg' ? 'jpg' : blob.type === 'image/webp' ? 'webp' : 'png';
			const file = new File([blob], `${filename || 'image'}-crop.${extension}`, { type: blob.type });
			const { media } = await uploadMedia(file, upload.signal);
			if (!upload.signal.aborted) onApply(media.url);
		} catch (err) {
			if (!upload.signal.aborted) {
				error = err instanceof ApiError ? (err.details?.file ?? err.message) :
					err instanceof Error && err.name !== 'SecurityError' ? err.message : 'Unable to crop this image. Try uploading the original to Media first.';
			}
		} finally {
			if (!upload.signal.aborted) saving = false;
		}
	}
</script>

<Dialog.Root open={true} onOpenChange={(open) => { if (!open && !saving) onClose(); }}>
	<Dialog.Portal>
		<Dialog.Overlay class="fixed inset-0 z-50 bg-[var(--theme-overlay)]" />
		<Dialog.Content class="fixed top-1/2 left-1/2 z-60 flex max-h-[calc(100dvh-2rem)] w-[calc(100%-2rem)] max-w-3xl -translate-x-1/2 -translate-y-1/2 flex-col overflow-hidden rounded-xl border border-stone-200 bg-card shadow-xl">
			<header class="shrink-0 border-b border-stone-200 px-5 py-3">
				<Dialog.Title class="text-base font-semibold">Crop image</Dialog.Title>
				<Dialog.Description class="mt-1 text-[13px] text-stone-600">Drag over the image to select an area, or enter the crop in pixels.</Dialog.Description>
			</header>
			<div class="min-h-0 space-y-3 overflow-y-auto p-4">
				<div class="flex min-h-24 items-center justify-center rounded-md bg-stone-50 p-2">
					{#if loading}<p role="status" class="py-4 text-sm text-stone-500">Loading image…</p>{/if}
					<div bind:this={stage} role="presentation" class="relative max-w-full touch-none overflow-hidden select-none" class:cursor-crosshair={!!sourceWidth && !saving}
						onpointerdown={startDrag} onpointermove={drawCrop} onpointerup={endDrag}
						onpointercancel={cancelDrag} onlostpointercapture={cancelDrag}>
						<img bind:this={image} {src} {alt} crossorigin="anonymous" draggable="false" class="pointer-events-none block h-auto max-h-[52dvh] w-auto max-w-full"
							class:hidden={loading || !sourceWidth} onload={loaded} onerror={loadFailed} />
						{#if sourceWidth}
							<div aria-hidden="true" class="pointer-events-none absolute border-2 border-white [box-shadow:0_0_0_9999px_rgba(0,0,0,0.54),inset_0_0_0_1px_rgba(0,0,0,0.45)]"
								style:left={crop.x * 100 / sourceWidth + '%'} style:top={crop.y * 100 / sourceHeight + '%'}
								style:width={crop.width * 100 / sourceWidth + '%'} style:height={crop.height * 100 / sourceHeight + '%'}></div>
						{/if}
					</div>
				</div>
				{#if sourceWidth}
					<div class="grid grid-cols-2 gap-3 sm:grid-cols-4">
						{#each controls as control (control.key)}
							<div class="space-y-1.5">
								<Label for={id + '-' + control.key}>{control.label} (px)</Label>
								<Input id={id + '-' + control.key} type="number" min={control.key === 'x' || control.key === 'y' ? 0 : 1}
									value={crop[control.key]} disabled={saving} onchange={(event) => setCrop(control.key, event.currentTarget)}
									class="shadow-none focus-visible:ring-0" />
							</div>
						{/each}
					</div>
				{/if}
				{#if error}<p role="alert" class="text-sm text-destructive">{error}</p>{/if}
			</div>
			<footer class="flex shrink-0 flex-wrap items-center justify-between gap-2 border-t border-stone-200 px-4 py-3">
				<Button variant="ghost" onclick={reset} disabled={!sourceWidth || !changed || saving}>Reset crop</Button>
				<div class="ml-auto flex items-center gap-2">
					<Button variant="outline" disabled={saving} onclick={onClose}>Cancel</Button>
					<Button variant="primary" disabled={!sourceWidth || !changed || saving} onclick={applyCrop}>{saving ? 'Applying…' : 'Apply crop'}</Button>
				</div>
			</footer>
		</Dialog.Content>
	</Dialog.Portal>
</Dialog.Root>
