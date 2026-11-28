import { DecoratorNode, type DOMConversionMap, type DOMExportOutput, type NodeKey, type SerializedLexicalNode } from 'lexical';

export interface EmbeddedForm {
	slug: string;
	name: string;
}

type SerializedFormNode = SerializedLexicalNode & EmbeddedForm;
const shortcode = /^\[form[ \t]+slug="([a-z0-9]+(?:-[a-z0-9]+)*)"[ \t]*\]$/;

export class FormNode extends DecoratorNode<null> {
	__slug: string;
	__name: string;

	constructor(form: EmbeddedForm, key?: NodeKey) {
		super(key);
		this.__slug = form.slug;
		this.__name = form.name;
	}

	static getType() { return 'form-embed'; }

	static clone(node: FormNode) {
		return new FormNode({ slug: node.__slug, name: node.__name }, node.__key);
	}

	static importJSON(data: SerializedFormNode) {
		return new FormNode({ slug: data.slug, name: data.name });
	}

	exportJSON(): SerializedFormNode {
		return { type: 'form-embed', version: 1, slug: this.__slug, name: this.__name };
	}

	static importDOM(): DOMConversionMap {
		return {
			p: (element) => {
				if (Array.from(element.querySelectorAll('*')).some(child => child.tagName !== 'SPAN')) return null;
				const slug = shortcode.exec(element.textContent?.trim() ?? '')?.[1];
				if (!slug || slug.length > 100) return null;
				return { conversion: () => ({ node: new FormNode({ slug, name: slug }), after: () => [] }), priority: 2 };
			}
		};
	}

	getTextContent() { return `[form slug="${this.__slug}"]`; }

	createDOM(): HTMLElement {
		const card = document.createElement('div');
		card.className = 'pp-embedded-form my-3 grid gap-1 rounded-md border border-border bg-muted/40 px-4 py-3';
		card.contentEditable = 'false';
		const label = document.createElement('strong');
		label.textContent = this.__name;
		const caption = document.createElement('span');
		caption.className = 'text-xs text-muted-foreground';
		caption.textContent = 'Form · /f/' + this.__slug;
		card.append(label, caption);
		return card;
	}

	updateDOM(previous: FormNode) {
		return previous.__slug !== this.__slug || previous.__name !== this.__name;
	}

	exportDOM(): DOMExportOutput {
		const element = document.createElement('p');
		element.textContent = this.getTextContent();
		return { element };
	}

	decorate() { return null; }
	isInline() { return false; }
}
