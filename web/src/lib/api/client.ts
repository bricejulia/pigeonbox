import createClient from 'openapi-fetch';
import type { paths } from './schema.js';

/** Typed client for the pigeonbox API, generated from the OpenAPI spec (`bun run gen:api`). */
export const api = createClient<paths>({ baseUrl: '' });
