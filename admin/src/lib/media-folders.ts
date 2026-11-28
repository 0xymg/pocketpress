import { adminFetch, type Media } from '$lib/api';

export const mediaDragType = 'application/x-pocketpress-media-id';

export interface MediaFolder {
	id: string;
	name: string;
	parent_id: string;
}

export function listMediaFolders(): Promise<{ folders: MediaFolder[] }> {
	return adminFetch('/media-folders');
}

export function createMediaFolder(name: string, parent_id: string): Promise<{ folder: MediaFolder }> {
	return adminFetch('/media-folders', { method: 'POST', body: JSON.stringify({ name, parent_id }) });
}

export function updateMediaFolder(id: string, update: { name?: string; parent_id?: string }): Promise<{ folder: MediaFolder }> {
	return adminFetch(`/media-folders/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify(update) });
}

export function deleteMediaFolder(id: string): Promise<void> {
	return adminFetch(`/media-folders/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export function moveMedia(id: string, folder_id: string): Promise<{ media: Media }> {
	return adminFetch(`/media/${encodeURIComponent(id)}/folder`, { method: 'PUT', body: JSON.stringify({ folder_id }) });
}

export function folderPath(byId: Map<string, MediaFolder>, id: string): MediaFolder[] {
	const path: MediaFolder[] = [];
	for (let folder = byId.get(id); folder; folder = byId.get(folder.parent_id)) {
		path.push(folder);
	}
	return path.reverse();
}

export function folderDestinations(folders: MediaFolder[], exclude = '') {
	const byId = new Map(folders.map(folder => [folder.id, folder]));
	const entries = folders.flatMap(folder => {
		const path = folderPath(byId, folder.id);
		if (path.some(parent => parent.id === exclude)) return [];
		return [{ value: folder.id, label: path.map(parent => parent.name).join(' / ') }];
	});
	entries.sort((a, b) => a.label.localeCompare(b.label));
	return [{ value: 'root', label: 'Media library' }, ...entries];
}

export const allMedia = '@all';
export const unfiledMedia = '@unfiled';

export function isMediaCollection(location: string) {
	return location === allMedia || location === unfiledMedia;
}

export function mediaFolderFilter(location: string, search: string) {
	if (location === allMedia || (!location && search.trim())) return undefined;
	return location === unfiledMedia ? '' : location;
}

interface FolderDrop {
	id: string;
	dragged: Media | null;
	move: (id: string) => void;
	upload: (files: FileList, id: string) => void;
}

/** The same destination is available in the navigation tree, Details and Thumbnails. */
export function folderDrop(node: HTMLElement, options: FolderDrop) {
	let depth = 0;
	function accepts(transfer: DataTransfer | null) {
		return transfer && (transfer.types.includes('Files') ||
			(options.dragged && (options.dragged.folder_id || '') !== options.id && transfer.types.includes(mediaDragType)));
	}
	function dragover(event: DragEvent) {
		if (!accepts(event.dataTransfer)) return;
		event.preventDefault();
		event.stopPropagation();
		event.dataTransfer!.dropEffect = options.dragged ? 'move' : 'copy';
	}
	function enter(event: DragEvent) {
		if (!accepts(event.dataTransfer)) return;
		dragover(event);
		depth++;
		node.dataset.dropTarget = 'true';
	}
	function leave() {
		depth = Math.max(0, depth - 1);
		if (!depth) delete node.dataset.dropTarget;
	}
	function drop(event: DragEvent) {
		const transfer = event.dataTransfer;
		depth = 0;
		delete node.dataset.dropTarget;
		if (!accepts(transfer) || !transfer) return;
		event.preventDefault();
		event.stopPropagation();
		if (options.dragged && transfer.getData(mediaDragType) === options.dragged.id) options.move(options.id);
		else if (transfer.files.length) options.upload(transfer.files, options.id);
	}
	function clear() {
		depth = 0;
		delete node.dataset.dropTarget;
	}
	node.addEventListener('dragenter', enter);
	node.addEventListener('dragover', dragover);
	node.addEventListener('dragleave', leave);
	node.addEventListener('drop', drop);
	return {
		update(next: FolderDrop) {
			if (options.dragged && !next.dragged) clear();
			options = next;
		},
		destroy() {
			node.removeEventListener('dragenter', enter);
			node.removeEventListener('dragover', dragover);
			node.removeEventListener('dragleave', leave);
			node.removeEventListener('drop', drop);
		}
	};
}
