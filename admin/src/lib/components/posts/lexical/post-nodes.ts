import { HeadingNode, QuoteNode } from '@lexical/rich-text';
import { ListNode, ListItemNode } from '@lexical/list';
import { LinkNode } from '@lexical/link';
import { CodeNode, CodeHighlightNode } from '@lexical/code';
import { ImageNode } from './image-node';
import { HorizontalRuleNode } from './hr-node';
import { FormNode } from './form-node';

export const POST_NODES = [
	HeadingNode, QuoteNode, ListNode, ListItemNode, LinkNode,
	CodeNode, CodeHighlightNode, ImageNode, HorizontalRuleNode, FormNode
];
