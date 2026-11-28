import { fireEvent, render, screen, waitFor, within } from '@testing-library/svelte';
import { afterEach, describe, expect, it, vi } from 'vitest';
import LexicalEditor from './LexicalEditor.svelte';

/**
 * jsdom-level coverage. Lexical drives a contenteditable through the DOM APIs
 * jsdom provides, so mount, serialization, HTML export and the placeholder are
 * exercisable. The Payload-style UI (floating selection toolbar, "+" inserter,
 * "/" slash menu) is driven by a *live* RangeSelection and viewport geometry,
 * neither of which jsdom reproduces — so that surface is covered by the pure
 * model (editor-model.test.ts) and by the Playwright editor drive in
 * e2e/.tmp / the golden path, not here.
 */

const PARAGRAPH_JSON = JSON.stringify({
	root: {
		children: [
			{
				children: [
					{
						detail: 0,
						format: 0,
						mode: 'normal',
						style: '',
						text: 'Hello Lexical',
						type: 'text',
						version: 1
					}
				],
				direction: 'ltr',
				format: '',
				indent: 0,
				type: 'paragraph',
				version: 1
			}
		],
		direction: 'ltr',
		format: '',
		indent: 0,
		type: 'root',
		version: 1
	}
});

afterEach(() => {
	vi.restoreAllMocks();
});

describe('LexicalEditor', () => {
	it('mounts and reports an initial serialization, with the formatting toolbar closed by default', async () => {
		const onReady = vi.fn();
		render(LexicalEditor, { props: { onReady } });

		await waitFor(() => expect(onReady).toHaveBeenCalled());

		const [json, html] = onReady.mock.calls[0];
		expect(typeof json).toBe('string');
		expect(json).toContain('"root"');
		expect(typeof html).toBe('string');

		// The editing surface exists and is an accessible textbox…
		expect(screen.getByRole('textbox', { name: 'Content' })).toBeInTheDocument();
		// …and there is no always-on fixed formatting toolbar (Payload shows a
		// floating one only on selection).
		expect(screen.queryByRole('toolbar', { name: 'Formatting' })).not.toBeInTheDocument();
	});

	it('opens the toolbar, formats the current block and remembers its visibility across mounts', async () => {
		const editor = render(LexicalEditor, { props: { initialJson: PARAGRAPH_JSON } });
		await fireEvent.click(screen.getByRole('button', { name: 'Show toolbar' }));
		const toolbar = screen.getByRole('toolbar', { name: 'Formatting' });
		const blockType = within(toolbar).getByRole('button', { name: 'Block type' });
		await fireEvent.keyDown(blockType, { key: 'ArrowDown' });
		const heading = await screen.findByRole('option', { name: 'Heading 2' });
		await fireEvent.pointerUp(heading, { pointerType: 'mouse' });
		expect(await within(screen.getByRole('textbox')).findByRole('heading', { level: 2 })).toHaveTextContent('Hello Lexical');
		await fireEvent.click(within(toolbar).getByRole('button', { name: 'Bulleted list' }));
		expect(await within(screen.getByRole('textbox')).findByRole('listitem')).toHaveTextContent('Hello Lexical');
		await fireEvent.click(within(toolbar).getByRole('button', { name: 'Insert divider' }));
		expect(await within(screen.getByRole('textbox')).findByRole('separator')).toBeInTheDocument();

		editor.unmount();
		render(LexicalEditor);
		expect(screen.getByRole('toolbar', { name: 'Formatting' })).toBeInTheDocument();
		await fireEvent.click(screen.getByRole('button', { name: 'Hide toolbar' }));
		expect(screen.queryByRole('toolbar', { name: 'Formatting' })).not.toBeInTheDocument();
	});

	it('loads content from JSON and round-trips it to HTML', async () => {
		const onReady = vi.fn();
		render(LexicalEditor, { props: { initialJson: PARAGRAPH_JSON, onReady } });

		await waitFor(() => expect(onReady).toHaveBeenCalled());

		const [, html] = onReady.mock.calls[0];
		expect(html).toContain('Hello Lexical');
		expect(screen.getByRole('textbox')).toHaveTextContent('Hello Lexical');
	});

	it('inserts media from the header without requiring an existing selection', async () => {
		const onInsertImage = vi.fn().mockResolvedValue({ src: '/api/files/demo/image.png', alt: 'Sample' });
		const onChange = vi.fn();
		render(LexicalEditor, { props: { onInsertImage, onChange } });
		await fireEvent.click(screen.getByRole('button', { name: 'Add Media' }));
		await waitFor(() => expect(screen.getByRole('img', { name: 'Sample' })).toBeInTheDocument());
		expect(onInsertImage).toHaveBeenCalledOnce();
		await waitFor(() => expect(onChange.mock.lastCall?.[1]).toContain('/api/files/demo/image.png'));
	});

	it('filters published forms in the picker and embeds the live name and slug', async () => {
		const forms = [
			{ id: 'hidden', draft: { name: 'Staff questionnaire', slug: 'staff' }, published: null },
			{ id: 'lead', draft: { name: 'Autumn campaign', slug: 'autumn' }, published: { name: 'Request a demo', slug: 'sales-lead' } },
			{ id: 'feedback', draft: { name: 'Feedback', slug: 'feedback' }, published: { name: 'Feedback', slug: 'feedback' } }
		];
		const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => Response.json({ forms }));
		const onChange = vi.fn();
		render(LexicalEditor, { props: { initialJson: PARAGRAPH_JSON, onChange } });
		const add = screen.getByRole('button', { name: 'Add form' });
		await fireEvent.click(add);
		let picker = within(await screen.findByRole('dialog', { name: 'Insert form' }));
		expect(await picker.findByRole('button', { name: /Request a demo/ })).toBeInTheDocument();
		expect(picker.queryByText('Staff questionnaire')).not.toBeInTheDocument();
		expect(picker.queryByText('Autumn campaign')).not.toBeInTheDocument();
		await fireEvent.click(picker.getByRole('button', { name: 'Cancel' }));
		const content = screen.getByRole('textbox', { name: 'Content' });
		expect(content).toHaveTextContent('Hello Lexical');
		expect(within(content).queryByText('Request a demo')).not.toBeInTheDocument();

		await fireEvent.click(add);
		picker = within(await screen.findByRole('dialog', { name: 'Insert form' }));
		const search = await picker.findByRole('searchbox', { name: 'Search forms' });
		await fireEvent.input(search, { target: { value: 'autumn' } });
		expect(picker.getByText('No matching forms.')).toBeInTheDocument();
		await fireEvent.input(search, { target: { value: ' SALES-LEAD ' } });
		expect(picker.queryByRole('button', { name: /Feedback/ })).not.toBeInTheDocument();
		await fireEvent.click(picker.getByRole('button', { name: /Request a demo/ }));
		expect(screen.queryByRole('dialog', { name: 'Insert form' })).not.toBeInTheDocument();
		expect(await within(content).findByText('Form · /f/sales-lead')).toBeInTheDocument();
		await waitFor(() => expect(onChange.mock.lastCall?.[1]).toContain('<p>[form slug="sales-lead"]</p>'));
		const [json, html] = onChange.mock.lastCall!;
		const nodes = JSON.parse(json).root.children as { type: string }[];
		const index = nodes.findIndex(node => node.type === 'form-embed');
		expect(nodes[index]).toEqual({ type: 'form-embed', version: 1, name: 'Request a demo', slug: 'sales-lead' });
		expect(nodes[index + 1].type).toBe('paragraph');
		expect(html).toContain('Hello Lexical');
		expect(fetch).toHaveBeenCalledWith('/api/admin/v1/forms', expect.objectContaining({ credentials: 'same-origin' }));
	});

	it('falls back to an empty editor for invalid JSON and shows the placeholder hint', async () => {
		const onReady = vi.fn();
		render(LexicalEditor, { props: { initialJson: '{not valid json', onReady } });

		await waitFor(() => expect(onReady).toHaveBeenCalled());
		expect(screen.getByText(/Start typing/)).toBeInTheDocument();
		// The placeholder advertises the slash-command affordance.
		expect(screen.getByText('/')).toBeInTheDocument();
	});

	it('resizes and aligns a standalone image and restores both from the document', async () => {
		const initial = JSON.parse(PARAGRAPH_JSON);
		initial.root.children = [{ type: 'image', version: 1, src: '/sample.png', altText: 'Sample' }];
		const onChange = vi.fn();
		const editor = render(LexicalEditor, { props: { initialJson: JSON.stringify(initial), onChange } });
		const image = screen.getByAltText('Sample');
		expect(screen.queryByText(/Start typing/)).not.toBeInTheDocument();
		await fireEvent.click(image);
		const settings = within(screen.getByRole('group', { name: 'Image settings' }));
		await fireEvent.change(settings.getByRole('spinbutton', { name: 'Image width in pixels' }), { target: { value: '320' } });
		await fireEvent.click(settings.getByRole('button', { name: 'Align center' }));
		expect(image).toHaveAttribute('width', '320');
		expect(image.closest('[data-pp-image]')).toHaveAttribute('data-alignment', 'center');

		await waitFor(() => expect(onChange.mock.lastCall?.[1]).toContain('margin-left: auto'));
		const [json, html] = onChange.mock.lastCall!;
		expect(JSON.parse(json).root.children[0]).toMatchObject({ width: 320, alignment: 'center' });
		expect(html).toContain('width="320"');
		editor.unmount();

		render(LexicalEditor, { props: { initialJson: json } });
		const restored = screen.getByAltText('Sample');
		expect(restored).toHaveAttribute('width', '320');
		expect(restored.closest('[data-pp-image]')).toHaveAttribute('data-alignment', 'center');
		await fireEvent.keyDown(screen.getByRole('button', { name: 'Edit image: Sample' }), { key: 'Enter' });
		await fireEvent.click(screen.getByRole('button', { name: 'Reset' }));
		expect(restored).not.toHaveAttribute('width');
		expect(restored.closest('[data-pp-image]')).toHaveAttribute('data-alignment', 'center');
	});

	it('updates the selected image description in both the editor document and exported HTML', async () => {
		const initial = JSON.parse(PARAGRAPH_JSON);
		initial.root.children = [{ type: 'image', version: 1, src: '/map.png', altText: '' }];
		const onChange = vi.fn();
		render(LexicalEditor, { props: { initialJson: JSON.stringify(initial), onChange } });
		await fireEvent.click(screen.getByRole('button', { name: 'Edit image' }));
		await fireEvent.change(screen.getByRole('textbox', { name: 'Alt text' }), { target: { value: 'Campus map' } });
		expect(screen.getByAltText('Campus map')).toBeInTheDocument();
		await waitFor(() => expect(onChange.mock.lastCall?.[1]).toContain('alt="Campus map"'));
		expect(JSON.parse(onChange.mock.lastCall![0]).root.children[0].altText).toBe('Campus map');
	});

	it.each([
		['top-left', -40, -20, 280],
		['top-right', -40, 20, 200],
		['bottom-left', 0, 20, 280],
		['bottom-right', 300, 150, 500]
	] as const)('drags the %s image corner and saves only the final width', async (corner, x, y, width) => {
		const initial = JSON.parse(PARAGRAPH_JSON);
		initial.root.children = [{ type: 'image', version: 1, src: '/sample.png', altText: 'Sample', width: 240, alignment: 'right' }];
		const onChange = vi.fn();
		const editor = render(LexicalEditor, { props: { initialJson: JSON.stringify(initial), onChange } });
		const image = screen.getByAltText('Sample');
		const block = screen.getByRole('button', { name: 'Edit image: Sample' });
		vi.spyOn(image, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 240, 120));
		vi.spyOn(block, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 500, 120));
		await fireEvent.click(image);
		const handles = block.querySelectorAll('[data-resize-corner]');
		expect(handles).toHaveLength(4);
		const handle = block.querySelector('[data-resize-corner="' + corner + '"]')!;
		const pointer = { pointerId: 1, isPrimary: true, button: 0 };
		await fireEvent.pointerDown(handle, { ...pointer, clientX: 300, clientY: 300 });
		await fireEvent.pointerMove(window, { ...pointer, clientX: 300 + x, clientY: 300 + y });
		expect(image.style.width).toBe(width + 'px');
		expect(image).toHaveAttribute('width', '240');
		await fireEvent.pointerUp(window, { ...pointer, clientX: 300 + x, clientY: 300 + y });
		expect(image.style.width).toBe('');
		expect(image).toHaveAttribute('width', String(width));
		expect(block).toHaveAttribute('data-alignment', 'right');
		editor.component.flushChanges();
		expect(onChange.mock.lastCall?.[1]).toContain('width="' + width + '"');
		expect(onChange.mock.lastCall?.[1]).not.toContain('data-resize-corner');
	});

	it('uploads a cropped copy and retains the image alignment, display width and alt text', async () => {
		const initial = JSON.parse(PARAGRAPH_JSON);
		initial.root.children = [{
			type: 'image', version: 1, src: '/api/files/sample/image.png', altText: 'Sample',
			width: 240, height: 120, alignment: 'center'
		}];
		const cropURL = '/api/files/cropped/image-crop.png';
		const fetchMock = vi.spyOn(globalThis, 'fetch').mockResolvedValueOnce(Response.json({ media: { url: cropURL } }, { status: 201 }));
		const drawImage = vi.fn();
		vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue({ drawImage } as unknown as CanvasRenderingContext2D);
		vi.spyOn(HTMLCanvasElement.prototype, 'toBlob').mockImplementation((callback) => callback(new Blob(['fixture'], { type: 'image/png' })));
		const onChange = vi.fn();
		const editor = render(LexicalEditor, { props: { initialJson: JSON.stringify(initial), onChange } });
		const image = screen.getByAltText('Sample');
		await fireEvent.click(image);
		await fireEvent.click(screen.getByRole('button', { name: 'Crop' }));
		const dialog = within(await screen.findByRole('dialog', { name: 'Crop image' }));
		const preview = dialog.getByAltText<HTMLImageElement>('Sample');
		vi.spyOn(preview, 'naturalWidth', 'get').mockReturnValue(640);
		vi.spyOn(preview, 'naturalHeight', 'get').mockReturnValue(320);
		await fireEvent.load(preview);
		await fireEvent.change(dialog.getByRole('spinbutton', { name: 'Left (px)' }), { target: { value: '128' } });
		await fireEvent.change(dialog.getByRole('spinbutton', { name: 'Width (px)' }), { target: { value: '240' } });
		await fireEvent.click(dialog.getByRole('button', { name: 'Apply crop' }));

		await waitFor(() => expect(image).toHaveAttribute('src', cropURL));
		expect(drawImage).toHaveBeenCalledWith(preview, 128, 0, 240, 320, 0, 0, 240, 320);
		const uploadedFile = (fetchMock.mock.lastCall?.[1]?.body as FormData).get('file') as File;
		expect(uploadedFile.name).toBe('image-crop.png');
		editor.component.flushChanges();
		const [json, html] = onChange.mock.lastCall!;
		expect(JSON.parse(json).root.children[0]).toMatchObject({ src: cropURL, alignment: 'center', width: 240, altText: 'Sample' });
		expect(html).toContain(cropURL);
	});

	it('exposes the editing surface via the given accessible name', async () => {
		const onReady = vi.fn();
		render(LexicalEditor, { props: { ariaLabel: 'Body', onReady } });
		await waitFor(() => expect(onReady).toHaveBeenCalled());
		expect(screen.getByRole('textbox', { name: 'Body' })).toBeInTheDocument();
	});
});
