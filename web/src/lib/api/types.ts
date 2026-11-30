import type { components } from './schema.js';

type Schemas = components['schemas'];

export type InboxSummary = Schemas['InboxSummary'];
export type MessageSummary = Schemas['MessageSummary'];
export type MessageDetail = Schemas['MessageDetail'];
export type Address = Schemas['Address'];
export type AttachmentInfo = Schemas['AttachmentInfo'];
export type Me = Schemas['Me'];
export type InboxMember = Schemas['InboxMember'];
export type User = Schemas['User'];
export type SMTPSettings = Schemas['SMTPSettings'];
export type InboxLimits = Schemas['InboxLimits'];
export type LimitOverride = Schemas['LimitOverride'];
export type LimitValues = Schemas['LimitValues'];
export type Token = Schemas['Token'];
export type CreatedToken = Schemas['CreatedToken'];
