import { describe, expect, it } from 'vitest';
import { createEditor } from 'lexical';
import { convertImportedHTML } from './import-html';
import { POST_NODES } from './post-nodes';

describe('export HTML conversion', () => {
	it('preserves supported rich text, links and image references in editable Lexical JSON', () => {
		const result = convertImportedHTML('<h2>Launch</h2><p>Hello <strong>world</strong> and <a href="/about">about</a>.</p><ul><li>One</li><li>Two</li></ul><blockquote>Quote</blockquote><img src="https://blog.example/photo.png" alt="Cover"><hr>');
		const json = JSON.parse(result.content_json);
		expect(json.root.children.map((node: { type: string }) => node.type)).toEqual(['heading', 'paragraph', 'list', 'quote', 'image', 'horizontalrule']);
		expect(result.content_html).toContain('https://blog.example/photo.png');
		expect(result.content_html).toContain('href="/about"');
		expect(result.content_html).toMatch(/<(b|strong)[ >]/);
		const editor = createEditor({ nodes: POST_NODES, onError(error) { throw error; } });
		expect(editor.parseEditorState(result.content_json).toJSON()).toEqual(json);
	});

	it('wraps standalone inline text and keeps unresolved relative image URLs as references', () => {
		const result = convertImportedHTML('Text <em>hello</em><img src="images/p.png" alt="Photo">');
		expect(result.content_html).toContain('src="images/p.png"');
		expect(result.content_html).toContain('<p>');
		expect(JSON.parse(result.content_json).root.children[0].type).toBe('paragraph');
	});
});

describe('published form embeds', () => {
	it('round-trips a standalone shortcode through the editor JSON and portable HTML', () => {
		const shortcode = '[form slug="demo-talebi"]';
		const result = convertImportedHTML('<p>Before</p><p><span>' + shortcode + '</span></p><p>After</p>');
		const json = JSON.parse(result.content_json);
		expect(json.root.children[1]).toEqual({ type: 'form-embed', version: 1, slug: 'demo-talebi', name: 'demo-talebi' });
		expect(result.content_html).toContain('<p>' + shortcode + '</p>');
		const editor = createEditor({ nodes: POST_NODES, onError(error) { throw error; } });
		expect(editor.parseEditorState(result.content_json).toJSON()).toEqual(json);
	});
	it('leaves shortcode examples inside links, code or surrounding text alone', () => {
		const example = '[form slug="demo"]';
		const result = convertImportedHTML('<p><a href="/help">' + example + '</a></p><p><code>' + example + '</code></p><p>Example ' + example + '</p>');
		expect(result.content_json).not.toContain('"form-embed"');
	});
});
