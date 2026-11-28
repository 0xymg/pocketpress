import { $createParagraphNode, $getRoot, createEditor, type ParagraphNode } from 'lexical';
import { $generateHtmlFromNodes, $generateNodesFromDOM } from '@lexical/html';
import { POST_NODES } from './post-nodes';

// The template is inert. The API has already sanitized this HTML, and the
// converted HTML still goes through the server's post sanitizer on save.
export function convertImportedHTML(html: string): { content_json: string; content_html: string } {
	const template = document.createElement('template');
	template.innerHTML = html;
	// Lexical's text conversion needs a parent element for top-level text.
	const container = template.content.ownerDocument.createElement('div');
	container.append(template.content);
	const editor = createEditor({
		namespace: 'pocketpress-export-import',
		nodes: POST_NODES,
		onError(error) { throw error; }
	});
	editor.update(() => {
		const root = $getRoot();
		let paragraph: ParagraphNode | undefined;
		for (const node of $generateNodesFromDOM(editor, container)) {
			if (!node.isInline()) {
				root.append(node);
				paragraph = undefined;
				continue;
			}
			if (!paragraph) {
				paragraph = $createParagraphNode();
				root.append(paragraph);
			}
			paragraph.append(node);
		}
		if (root.isEmpty()) throw new Error('No editable content was found in this post.');
	}, { discrete: true });
	const state = editor.getEditorState();
	return {
		content_json: JSON.stringify(state.toJSON()),
		content_html: state.read(() => $generateHtmlFromNodes(editor, null))
	};
}
