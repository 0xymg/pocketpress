<script lang="ts">
	import type { PostRevision } from '$lib/api';

	let { label, snapshot }: {
		label: string;
		snapshot: Pick<PostRevision, 'title' | 'excerpt' | 'content_html'>;
	} = $props();

	function previewDocument(html: string): string {
		const template = document.createElement('template');
		template.innerHTML = html;
		for (const link of template.content.querySelectorAll('a[href]')) link.removeAttribute('href');
		return `<!doctype html><meta charset="utf-8"><meta name="referrer" content="no-referrer">
			<meta http-equiv="Content-Security-Policy" content="default-src 'none'; img-src ${location.origin}/api/files/; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
			<style>body{margin:12px;color:#292929;font:14px/1.55 system-ui,sans-serif;overflow-wrap:anywhere}img{max-width:100%;height:auto}pre{white-space:pre-wrap}a{text-decoration:underline}</style>${template.innerHTML}`;
	}
</script>

<section aria-label={label} class="min-w-0 space-y-3 rounded-lg border border-stone-200 p-3">
	<h3 class="text-[13px] font-semibold text-stone-900">{label}</h3>
	<dl class="space-y-2.5 text-[13px]">
		<div>
			<dt class="text-xs text-stone-600">Title</dt>
			<dd class="mt-0.5 font-medium break-words">{snapshot.title || 'Untitled'}</dd>
		</div>
		<div>
			<dt class="text-xs text-stone-600">Excerpt</dt>
			<dd class="mt-0.5 break-words whitespace-pre-wrap">{snapshot.excerpt || '—'}</dd>
		</div>
	</dl>
	{#if snapshot.content_html.trim()}
		<iframe
			title={`${label} body`}
			sandbox=""
			referrerpolicy="no-referrer"
			srcdoc={previewDocument(snapshot.content_html)}
			class="block h-56 w-full rounded-md border border-stone-200 bg-white"
		></iframe>
	{:else}
		<p class="rounded-md border border-stone-200 p-3 text-xs text-stone-500">No body content.</p>
	{/if}
</section>
