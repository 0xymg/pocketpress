import {
	DecoratorNode,
	type DOMConversionMap,
	type DOMConversionOutput,
	type DOMExportOutput,
	type EditorConfig,
	type LexicalNode,
	type NodeKey,
	type SerializedLexicalNode,
	type Spread
} from 'lexical';

export type ImageAlignment = 'left' | 'center' | 'right';

function normalizeAlignment(value: unknown): ImageAlignment | undefined {
	return value === 'left' || value === 'center' || value === 'right' ? value : undefined;
}

export interface ImagePayload {
	src: string;
	alt?: string;
	width?: number;
	height?: number;
	alignment?: ImageAlignment;
}

export type SerializedImageNode = Spread<
	{
		src: string;
		altText: string;
		width?: number;
		height?: number;
		alignment?: ImageAlignment;
	},
	SerializedLexicalNode
>;

export class ImageNode extends DecoratorNode<null> {
	__src: string;
	__alt: string;
	__width?: number;
	__height?: number;
	__alignment?: ImageAlignment;

	static getType(): string {
		return 'image';
	}

	static clone(node: ImageNode): ImageNode {
		return new ImageNode(
			{
				src: node.__src, alt: node.__alt, width: node.__width, height: node.__height,
				alignment: node.__alignment
			},
			node.__key
		);
	}

	constructor(payload: ImagePayload, key?: NodeKey) {
		super(key);
		this.__src = payload.src;
		this.__alt = payload.alt ?? '';
		this.__width = payload.width;
		this.__height = payload.height;
		this.__alignment = normalizeAlignment(payload.alignment);
	}

	static importJSON(serialized: SerializedImageNode): ImageNode {
		return new ImageNode({
			src: serialized.src,
			alt: serialized.altText,
			width: serialized.width,
			height: serialized.height,
			alignment: serialized.alignment
		});
	}

	exportJSON(): SerializedImageNode {
		return {
			type: 'image',
			version: 1,
			src: this.__src,
			altText: this.__alt,
			...(this.__width ? { width: this.__width } : {}),
			...(this.__height ? { height: this.__height } : {}),
			...(this.__alignment ? { alignment: this.__alignment } : {})
		};
	}

	static importDOM(): DOMConversionMap | null {
		return {
			img: () => ({ conversion: convertImageElement, priority: 0 })
		};
	}

	createDOM(_config: EditorConfig): HTMLElement {
		const wrapper = document.createElement('span');
		wrapper.className = 'pp-editor-image';
		wrapper.dataset.ppImage = '';
		wrapper.tabIndex = 0;
		wrapper.setAttribute('role', 'button');
		const frame = document.createElement('span');
		frame.className = 'pp-editor-image-frame';
		const image = document.createElement('img');
		image.draggable = false;
		frame.append(image);
		for (const corner of ['top-left', 'top-right', 'bottom-left', 'bottom-right']) {
			const handle = document.createElement('span');
			handle.className = 'pp-image-resize-handle';
			handle.dataset.resizeCorner = corner;
			handle.setAttribute('aria-hidden', 'true');
			frame.append(handle);
		}
		wrapper.append(frame);
		this.syncDOM(wrapper);
		return wrapper;
	}

	updateDOM(_prevNode: ImageNode, wrapper: HTMLElement): boolean {
		this.syncDOM(wrapper);
		return false;
	}

	private syncDOM(wrapper: HTMLElement) {
		wrapper.dataset.alignment = this.__alignment ?? 'left';
		wrapper.setAttribute('aria-label', this.__alt ? `Edit image: ${this.__alt}` : 'Edit image');
		const image = wrapper.querySelector('img');
		if (image) this.syncImage(image);
	}

	private syncImage(img: HTMLImageElement) {
		img.setAttribute('src', this.__src);
		img.setAttribute('alt', this.__alt);
		for (const [attr, value] of [['width', this.__width], ['height', this.__height]] as const) {
			if (value) img.setAttribute(attr, String(value));
			else img.removeAttribute(attr);
		}
	}

	getLayout(): { width?: number; alignment: ImageAlignment } {
		const node = this.getLatest();
		return { width: node.__width, alignment: node.__alignment ?? 'left' };
	}

	getAltText(): string {
		return this.getLatest().__alt;
	}

	setAltText(value: string): void {
		this.getWritable().__alt = value;
	}

	setWidth(width: number | undefined): void {
		const node = this.getWritable();
		node.__width = width;
		node.__height = undefined;
	}

	setAlignment(alignment: ImageAlignment): void {
		this.getWritable().__alignment = alignment;
	}

	getSource(): string {
		return this.getLatest().__src;
	}

	replaceSource(src: string): void {
		const node = this.getWritable();
		node.__src = src;
		node.__height = undefined;
	}

	exportDOM(): DOMExportOutput {
		const element = document.createElement('img');
		this.syncImage(element);
		if (this.__alignment) {
			element.style.display = 'block';
			element.style.marginLeft = this.__alignment === 'left' ? '0' : 'auto';
			element.style.marginRight = this.__alignment === 'right' ? '0' : 'auto';
		}
		if (this.__alignment || this.__width) {
			element.style.maxWidth = '100%';
			element.style.height = 'auto';
		}
		return { element };
	}

	decorate(): null {
		return null;
	}

	isInline(): boolean {
		return false;
	}
}

function convertImageElement(el: HTMLElement): DOMConversionOutput | null {
	if (!(el instanceof HTMLImageElement)) return null;
	const src = el.getAttribute('src');
	if (!src) return null;
	const dimension = (name: string) => {
		const value = Number(el.getAttribute(name));
		return Number.isSafeInteger(value) && value > 0 ? value : undefined;
	};
	const { marginLeft, marginRight } = el.style;
	const alignment = marginLeft === 'auto'
		? (marginRight === 'auto' ? 'center' : 'right')
		: (marginRight === 'auto' ? 'left' : undefined);
	return {
		node: new ImageNode({ src, alt: el.alt, width: dimension('width'), height: dimension('height'), alignment })
	};
}

export function $createImageNode(payload: ImagePayload): ImageNode {
	return new ImageNode(payload);
}

export function $isImageNode(node: LexicalNode | null | undefined): node is ImageNode {
	return node instanceof ImageNode;
}
