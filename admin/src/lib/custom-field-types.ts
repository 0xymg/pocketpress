const catalogue = [
	{ label: 'Basic', types: { text: 'Text', long_text: 'Text Area', number: 'Number', range: 'Range', email: 'Email', url: 'URL', password: 'Password' } },
	{ label: 'Content', types: { media: 'Image', file: 'File', wysiwyg: 'WYSIWYG Editor', oembed: 'oEmbed', gallery: 'Gallery' } },
	{ label: 'Choice', types: { select: 'Select', checkbox: 'Checkbox', radio: 'Radio Button', button_group: 'Button Group', boolean: 'True / False' } },
	{ label: 'Relational', types: { link: 'Link', post_object: 'Post Object', page_link: 'Page Link', relationship: 'Relationship', taxonomy: 'Taxonomy', user: 'User' } },
	{ label: 'Pickers', types: { google_map: 'Google Map', date_picker: 'Date Picker', date_time_picker: 'Date Time Picker', time_picker: 'Time Picker', color_picker: 'Color Picker', icon_picker: 'Icon Picker' } },
	{ label: 'Layout', types: { message: 'Message', accordion: 'Accordion', tab: 'Tab', group: 'Group', repeater: 'Repeater', flexible_content: 'Flexible Content', clone: 'Clone' } }
] as const;

type Keys<T> = T extends unknown ? keyof T : never;
export type CustomFieldType = Keys<(typeof catalogue)[number]['types']>;
export const customFieldTypes = catalogue.flatMap(({label, types}) =>
	Object.entries(types).map(([value, name]) => ({value: value as CustomFieldType, label: name, group: label})));
export const editorOnlyTypes: CustomFieldType[] = ['tab', 'accordion', 'message'];
export const choiceTypes: CustomFieldType[] = ['select', 'checkbox', 'radio', 'button_group'];
export const nestedTypes: CustomFieldType[] = ['group', 'repeater', 'clone', 'flexible_content'];
export const referenceTypes: CustomFieldType[] = ['page_link', 'post_object', 'relationship', 'taxonomy', 'user'];
export const nativeInputTypes: Partial<Record<CustomFieldType, string>> = {
	number: 'number', email: 'email', url: 'url', file: 'url', oembed: 'url', password: 'password',
	date_picker: 'date', date_time_picker: 'datetime-local', time_picker: 'time'
};
