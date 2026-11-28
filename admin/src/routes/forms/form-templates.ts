import type { FormDefinition } from '$lib/public-forms';

export interface FormTemplate {
	label: string;
	summary: string;
	definition: FormDefinition;
}

export const formTemplates: FormTemplate[] = [
	{
		label: 'Contact',
		summary: 'A name, a reply address and a message.',
		definition: {
			name: 'Contact us', slug: 'contact-us', submit_label: 'Send message', success_message: 'Thanks for getting in touch.',
			fields: [
				{ key: 'name', type: 'text', label: 'Your name', required: true, width: 'half' },
				{ key: 'email', type: 'email', label: 'Email address', required: true, width: 'half' },
				{ key: 'message', type: 'textarea', label: 'How can we help?', required: true }
			]
		}
	},
	{
		label: 'Waitlist',
		summary: 'Collect early interest in a product launch.',
		definition: {
			name: 'Join the waitlist', slug: 'waitlist', submit_label: 'Join waitlist', success_message: 'You’re on the list.',
			fields: [
				{ key: 'email', type: 'email', label: 'Email address', required: true },
				{ key: 'role', type: 'select', label: 'Your role', required: false, options: ['Engineering', 'Marketing', 'Design', 'Other'] }
			]
		}
	},
	{
		label: 'Demo request',
		summary: 'Contact details first, then the team’s needs.',
		definition: {
			name: 'Request a demo', slug: 'request-a-demo', submit_label: 'Request demo', success_message: 'Thanks. We received your demo request.',
			steps: [{ id: 'contact', title: 'Contact details' }, { id: 'team', title: 'About your team' }],
			fields: [
				{ key: 'first_name', label: 'First name', type: 'text', required: true, step_id: 'contact', width: 'half' },
				{ key: 'last_name', label: 'Last name', type: 'text', required: true, step_id: 'contact', width: 'half' },
				{ key: 'email', label: 'Work email', type: 'email', required: true, step_id: 'contact' },
				{ key: 'company', label: 'Company', type: 'text', required: true, step_id: 'team' },
				{ key: 'team_size', label: 'Team size', type: 'radio', required: true, options: ['1–10', '11–50', '51+'], step_id: 'team' },
				{ key: 'goals', label: 'What would you like to see?', type: 'textarea', required: false, step_id: 'team' }
			]
		}
	},
	{
		label: 'Feedback',
		summary: 'Ask for a rating and a follow-up comment.',
		definition: {
			name: 'Product feedback', slug: 'product-feedback', submit_label: 'Send feedback', success_message: 'Thanks for your feedback.',
			steps: [{ id: 'rating', title: 'Your experience' }, { id: 'comment', title: 'Tell us more' }],
			fields: [
				{ key: 'rating', label: 'How was your experience?', type: 'radio', required: true, step_id: 'rating', options: ['Good', 'Okay', 'Poor'] },
				{ key: 'comment', label: 'What could we improve?', type: 'textarea', required: false, step_id: 'comment' },
				{ key: 'email', label: 'Email address', help_text: 'Add your email if you’d like a reply.', type: 'email', required: false, step_id: 'comment' }
			]
		}
	}
];
