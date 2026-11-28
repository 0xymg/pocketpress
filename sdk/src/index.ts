import { PocketPressError } from "./errors.js";

export { PocketPress } from "./client.js";
export type { FetchLike, PocketPressOptions } from "./client.js";
export { PocketPressError } from "./errors.js";
export { verifyWebhookSignature } from "./webhook.js";
export type { VerifyWebhookOptions } from "./webhook.js";
export type {
  DataResponse, GetPostResult, HealthResponse, ImageTransformOptions, Meta,
  PocketPressErrorBody, PostListParams, PostListResponse, Seo, Translation,
} from "./types.js";

export interface Author {
  id: string;
  name: string;
}

export interface Term {
  id: string;
  name: string;
  slug: string;
}

export interface Category extends Term {
  description: string;
}

export type Tag = Term;

export interface CoverImage {
  url: string;
  width: number | null;
  height: number | null;
  alt: string;
}

export interface PostSEO {
  title: string | null;
  description: string | null;
  canonical_url: string | null;
  og_image_url: string | null;
  noindex?: boolean;
}

export type PublicCustomField = string | number | boolean | CoverImage | PublicCustomField[] | { [key: string]: PublicCustomField } | null;

export interface Post {
  id: string;
  title: string;
  slug: string;
  excerpt: string;
  content_html: string;
  custom_fields?: Record<string, PublicCustomField>;
  cover_image: CoverImage | null;
  author: Author;
  categories: Term[];
  tags: Tag[];
  featured: boolean;
  seo: PostSEO;
  published_at: string;
  updated_at: string;
}

export type Page = Post;
export type FormFieldType = 'text' | 'textarea' | 'email' | 'number' | 'select' | 'radio' | 'checkbox' | 'date' | 'url' | 'tel';
export type FormFieldWidth = 'full' | 'half' | 'third';
export type CaptchaProvider = 'turnstile' | 'hcaptcha';

export interface FormStep {
  id: string;
  title: string;
  description?: string;
}

export interface FormField {
  key: string;
  label: string;
  type: FormFieldType;
  required: boolean;
  options?: string[];
  step_id?: string;
  width?: FormFieldWidth;
  new_row?: boolean;
  placeholder?: string;
  help_text?: string;
  min?: number;
  max?: number;
  min_length?: number;
  max_length?: number;
}

export interface PublishedForm {
  name: string;
  slug: string;
  fields: FormField[];
  steps?: FormStep[];
  captcha_provider?: CaptchaProvider;
  captcha_site_key?: string;
  submit_label: string;
  success_message: string;
}

export type FormValues = Record<string, string | number | boolean | null>;

export interface FormSubmissionResult {
  submitted: true;
}

export type ContentCollection = 'posts' | 'pages';

export interface SlugRedirect {
  from_slug: string;
  to_slug: string;
  status: 301;
}

export interface Pagination {
  page: number;
  per_page: number;
  total_items: number;
  total_pages: number;
}

export interface PostList {
  data: Post[];
  meta: Pagination;
}

export type PostSort = 'published_at' | '-published_at' | 'title' | '-title';

export interface PostListOptions {
  page?: number;
  perPage?: number;
  category?: string;
  tag?: string;
  featured?: boolean;
  author?: string;
  search?: string;
  sort?: PostSort;
}

export type PageListOptions = Pick<PostListOptions, 'page' | 'perPage' | 'author' | 'search' | 'sort'>;
export interface PageList { data: Page[]; meta: Pagination }

export interface RequestOptions {
  signal?: AbortSignal;
}

export interface FormSubmissionOptions extends RequestOptions {
  /** Optional honeypot input. Leave empty for real submissions. */
  website?: string;
  /** Visitor response from the published form's CAPTCHA widget. */
  captchaToken?: string;
}

export interface PocketPressClientOptions {
  baseUrl: string;
  fetch?: typeof globalThis.fetch;
}

export function createPocketPressClient({ baseUrl, fetch }: PocketPressClientOptions) {
  const base = new URL(baseUrl);
  if (!['http:', 'https:'].includes(base.protocol) || base.username || base.password || base.search || base.hash) {
    throw new TypeError('baseUrl must be an HTTP(S) URL without credentials, a query, or a fragment.');
  }
  base.pathname = `${base.pathname.replace(/\/+$/, '')}/api/v1/`;
  const request = fetch ?? ((input, init) => globalThis.fetch(input, init));

  async function get(path: string, options?: RequestOptions, query?: URLSearchParams) {
    const url = new URL(path, base);
    if (query) url.search = query.toString();
    const response = await request(url.toString(), {
      headers: { Accept: 'application/json' },
      signal: options?.signal ?? null,
    });
    return parseResponse(response);
  }

  async function parseResponse(response: Response) {
    let body: unknown;
    try {
      body = await response.json();
    } catch (error) {
      if (!(error instanceof SyntaxError)) throw error;
    }
    const payload = isObject(body) ? body : {};
    if (!response.ok) {
      const error = payload.error;
      if (isObject(error) && typeof error.code === 'string' && typeof error.message === 'string') {
        throw new PocketPressError(error.message, { status: response.status, code: error.code, details: error.details });
      }
      throw new PocketPressError(`PocketPress returned HTTP ${response.status}.`, { status: response.status, code: 'http_error' });
    }
    return { payload, status: response.status };
  }

  async function getOne<T>(path: string, options?: RequestOptions): Promise<T> {
    const { payload, status } = await get(path, options);
    if (!isObject(payload.data)) throw invalidResponse(status);
    return payload.data as T;
  }

  async function getTerms<T>(path: string, options?: RequestOptions): Promise<T[]> {
    const { payload, status } = await get(path, options);
    if (!Array.isArray(payload.data)) throw invalidResponse(status);
    return payload.data as T[];
  }

  async function listPosts(path: string, options: PostListOptions, requestOptions?: RequestOptions): Promise<PostList> {
    const query = new URLSearchParams();
    const filters = {
      page: options.page,
      per_page: options.perPage,
      category: options.category,
      tag: options.tag,
      featured: options.featured,
      author: options.author,
      search: options.search,
      sort: options.sort,
    };
    for (const [name, value] of Object.entries(filters)) {
      if (value !== undefined) query.set(name, String(value));
    }

    const { payload, status } = await get(path, requestOptions, query);
    if (!Array.isArray(payload.data) || !isPagination(payload.meta)) throw invalidResponse(status);
    return { data: payload.data as Post[], meta: payload.meta };
  }

  async function getForm(slug: string, options?: RequestOptions): Promise<PublishedForm> {
    const url = new URL(`forms/${slugSegment(slug)}`, base);
    const { payload, status } = await parseResponse(await request(url.toString(), {
      headers: { Accept: 'application/json' }, credentials: 'omit', signal: options?.signal ?? null,
    }));
    if (!isPublishedForm(payload.data)) throw invalidResponse(status);
    return payload.data;
  }

  async function submitForm(slug: string, values: FormValues, options?: FormSubmissionOptions): Promise<FormSubmissionResult> {
    const url = new URL(`forms/${slugSegment(slug)}/submissions`, base);
    const { payload, status } = await parseResponse(await request(url.toString(), {
      method: 'POST',
      headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
      credentials: 'omit',
      signal: options?.signal ?? null,
      body: JSON.stringify({ values, website: options?.website, captcha_token: options?.captchaToken }),
    }));
    if (!isObject(payload.data) || payload.data.submitted !== true) throw invalidResponse(status);
    return { submitted: true };
  }

  async function resolveRedirect(collection: ContentCollection, slug: string, options?: RequestOptions): Promise<SlugRedirect | null> {
    if (collection !== 'posts' && collection !== 'pages') throw new TypeError('Invalid PocketPress collection.');
    try {
      const { payload, status } = await get(`redirects/${collection}/${slugSegment(slug)}`, options);
      const data = payload.data;
      if (!isObject(data) || data.from_slug !== slug || typeof data.to_slug !== 'string' || !data.to_slug || data.status !== 301) {
        throw invalidResponse(status);
      }
      return { from_slug: slug, to_slug: data.to_slug, status: 301 };
    } catch (error) {
      if (error instanceof PocketPressError && error.status === 404 && error.code === 'redirect_not_found') return null;
      throw error;
    }
  }

  return {
    forms: { get: getForm, submit: submitForm },
    redirects: { resolve: resolveRedirect },
    posts: {
      list: (options: PostListOptions = {}, requestOptions?: RequestOptions) =>
        listPosts('posts', options, requestOptions),
      get: async (slug: string, options?: RequestOptions) => getOne<Post>(`posts/${slugSegment(slug)}`, options),
    },
    pages: {
      list: (options: PageListOptions = {}, requestOptions?: RequestOptions): Promise<PageList> =>
        listPosts('pages', options, requestOptions),
      get: async (slug: string, options?: RequestOptions) => getOne<Page>(`pages/${slugSegment(slug)}`, options),
    },
    categories: {
      list: (options?: RequestOptions) => getTerms<Category>('categories', options),
      get: async (slug: string, options?: RequestOptions) => getOne<Category>(`categories/${slugSegment(slug)}`, options),
      posts: async (slug: string, options: Omit<PostListOptions, 'category'> = {}, requestOptions?: RequestOptions) =>
        listPosts(`categories/${slugSegment(slug)}/posts`, options, requestOptions),
    },
    tags: {
      list: (options?: RequestOptions) => getTerms<Tag>('tags', options),
      get: async (slug: string, options?: RequestOptions) => getOne<Tag>(`tags/${slugSegment(slug)}`, options),
      posts: async (slug: string, options: Omit<PostListOptions, 'tag'> = {}, requestOptions?: RequestOptions) =>
        listPosts(`tags/${slugSegment(slug)}/posts`, options, requestOptions),
    },
  };
}

export type PocketPressClient = ReturnType<typeof createPocketPressClient>;

function isObject(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function isFormField(value: unknown): value is FormField {
  if (!isObject(value) || typeof value.key !== 'string' || typeof value.label !== 'string' || typeof value.required !== 'boolean') return false;
  if (value.width !== undefined && !['full', 'half', 'third'].some((width) => width === value.width)) return false;
  if (value.new_row !== undefined && typeof value.new_row !== 'boolean') return false;
  if (!['step_id', 'placeholder', 'help_text'].every((key) => value[key] === undefined || typeof value[key] === 'string')) return false;
  if (!['min', 'max', 'min_length', 'max_length'].every((key) => value[key] === undefined || Number.isFinite(value[key]))) return false;
  if (value.type === 'select' || value.type === 'radio') return Array.isArray(value.options) && value.options.every((option) => typeof option === 'string');
  return ['text', 'textarea', 'email', 'number', 'checkbox', 'date', 'url', 'tel'].some((type) => value.type === type);
}

function isFormStep(value: unknown): value is FormStep {
  return isObject(value) && typeof value.id === 'string' && typeof value.title === 'string' &&
    (value.description === undefined || typeof value.description === 'string');
}

function isPublishedForm(value: unknown): value is PublishedForm {
  if (!isObject(value) || typeof value.name !== 'string' || typeof value.slug !== 'string' ||
      typeof value.submit_label !== 'string' || typeof value.success_message !== 'string' ||
      !Array.isArray(value.fields) || !value.fields.every(isFormField)) return false;
  if (value.steps !== undefined && !(Array.isArray(value.steps) && value.steps.every(isFormStep))) return false;
  if (value.captcha_provider === undefined) return value.captcha_site_key === undefined;
  return (value.captcha_provider === 'turnstile' || value.captcha_provider === 'hcaptcha') &&
    typeof value.captcha_site_key === 'string' && value.captcha_site_key.length > 0;
}

function isPagination(value: unknown): value is Pagination {
  return isObject(value) && typeof value.page === 'number' && typeof value.per_page === 'number' &&
    typeof value.total_items === 'number' && typeof value.total_pages === 'number';
}

function slugSegment(slug: string): string {
  if (slug === '' || slug === '.' || slug === '..') throw new TypeError('Invalid PocketPress slug.');
  return encodeURIComponent(slug);
}

function invalidResponse(status: number): PocketPressError {
  return new PocketPressError('PocketPress returned an invalid response.', { status, code: 'invalid_response' });
}
