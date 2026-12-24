import { type AdvancedFilterDTO, type AttributeDefinitionDTO, request } from "@/api/client";
import type { TechAssetDTO } from "@/api/technology";

/** Tasks and surveys (SPEC-0027). */
export interface PersonDTO {
  id: string;
  name: string;
  inactive?: boolean;
}

export type TaskStatus = "Open" | "Done" | "Cancelled";

export interface TaskDTO {
  id: string;
  title: string;
  description: string;
  due_on: string;
  status: TaskStatus;
  source: "manual" | "survey" | "quality_seal" | "roadmap";
  source_ref: string;
  version: number;
  assignee: PersonDTO | null;
  creator: PersonDTO | null;
  component: TechAssetDTO | null;
  overdue: boolean;
}

export interface TaskInput {
  title?: string;
  description?: string;
  assignee_user_id?: string;
  component_id?: string;
  due_on?: string;
  status?: TaskStatus;
  version?: number;
}

export interface NotificationsDTO {
  digest_enabled: boolean;
  locale: string;
  mail_enabled: boolean;
}

export interface UndeliveredDTO {
  id: string;
  user: PersonDTO | null;
  kind: string;
  attempts: number;
  given_up: boolean;
  last_error: string;
  created_at: string;
}

export interface EmailsDTO {
  mail_enabled: boolean;
  items: UndeliveredDTO[];
}

export type AnswerType = "yes_no" | "choice" | "number" | "date" | "text";
export type RecipientSource = "owner" | "responsible" | "accountable" | "team_lead";

export interface QuestionInput {
  kind: "field" | "free";
  field_key: string;
  label: string;
  answer_type: AnswerType | "";
  options: string[];
  required: boolean;
}

export interface QuestionDTO extends QuestionInput {
  id: string;
}

export interface FormQuestionDTO extends QuestionDTO {
  attribute: AttributeDefinitionDTO | null;
  missing: boolean;
}

export interface ProgressDTO {
  total: number;
  answered: number;
  open: number;
  cancelled: number;
}

export interface RecipientRuleDTO {
  sources: RecipientSource[] | null;
  all: boolean;
  manual: Record<string, string> | null;
}

export interface SurveyDTO {
  id: string;
  title: string;
  introduction: string;
  status: "Draft" | "Running" | "Closed";
  due_on: string;
  filter: { query: string; filter: AdvancedFilterDTO };
  recipient_rule: RecipientRuleDTO;
  reminded_on: string;
  version: number;
  questions: QuestionDTO[];
  creator: PersonDTO | null;
  progress: ProgressDTO;
}

export interface SurveyInput {
  title?: string;
  introduction?: string;
  due_on?: string;
  filter?: SurveyDTO["filter"];
  recipient_rule?: RecipientRuleDTO;
  questions?: QuestionInput[];
  version?: number;
}

export interface SurveyFieldDTO {
  key: string;
  label: string;
  types: string[];
}

export interface SurveyPreviewDTO {
  fact_sheets: number;
  recipients: number;
  without_recipient: TechAssetDTO[];
  fields: SurveyFieldDTO[];
  mail_enabled: boolean;
}

export interface ResponseDTO {
  value: unknown;
  unknown_reason: string;
  seen?: unknown;
}

export interface FormItemDTO {
  id: string;
  component: TechAssetDTO;
  status: "Open" | "Answered" | "Cancelled";
  /** Values of the Fact Sheet; a question without entry does not apply. */
  current: Record<string, unknown>;
  current_text: Record<string, string>;
  answers: Record<string, ResponseDTO>;
  draft: Record<string, ResponseDTO>;
  answered_by: PersonDTO | null;
  answered_by_me: boolean;
  forwarded_by: PersonDTO | null;
  note: string;
  can_confirm_seal: boolean;
}

export interface SurveyFormDTO {
  id: string;
  title: string;
  introduction: string;
  due_on: string;
  status: SurveyDTO["status"];
  creator: PersonDTO | null;
  questions: FormQuestionDTO[];
  items: FormItemDTO[];
  total: number;
  open: number;
}

export interface GroupDTO extends ProgressDTO {
  id: string;
  name: string;
}

export interface QuestionResultDTO extends FormQuestionDTO {
  answered: number;
  unknown: number;
  values: { text: string; count: number }[];
  more: number;
}

export interface EntryDTO {
  id: string;
  component: TechAssetDTO;
  status: FormItemDTO["status"];
  assignees: (PersonDTO & { forwarded_by: PersonDTO | null; note: string })[];
  answered_by: PersonDTO | null;
  answered_at: string;
  answers: Record<string, { text: string; previous: string; unknown_reason: string; state: string }>;
}

export interface ProposalDTO {
  item_id: string;
  question_id: string;
  component: TechAssetDTO;
  person: PersonDTO | null;
  question: string;
  field_key: string;
  current: string;
  text: string;
}

export interface SurveyResultsDTO {
  survey: SurveyDTO;
  overdue: boolean;
  domains: GroupDTO[];
  teams: GroupDTO[];
  people: GroupDTO[];
  questions: QuestionResultDTO[];
  proposals: ProposalDTO[];
  entries: EntryDTO[];
  total: number;
}

interface Page<T> {
  items: T[];
  total: number;
}

const json = (body: unknown) => JSON.stringify(body);
const survey = (id: string) => `/api/v1/surveys/${encodeURIComponent(id)}`;
const item = (id: string) => `/api/v1/survey-items/${encodeURIComponent(id)}`;
const query = (params: Record<string, string | number>) => {
  const out = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) if (value !== "") out.set(key, String(value));
  return out.toString();
};

export const tasksApi = {
  list: (token: string, params: { scope?: string; status?: string; component?: string; limit?: number; offset?: number }) =>
    request<Page<TaskDTO>>(`/api/v1/tasks?${query(params as Record<string, string | number>)}`, { token }),
  create: (token: string, input: TaskInput) => request<TaskDTO>("/api/v1/tasks", { method: "POST", token, body: json(input) }),
  update: (token: string, id: string, input: TaskInput) =>
    request<TaskDTO>(`/api/v1/tasks/${encodeURIComponent(id)}`, { method: "PATCH", token, body: json(input) }),
  notifications: (token: string) => request<NotificationsDTO>("/api/v1/me/notifications", { token }),
  saveNotifications: (token: string, input: { digest_enabled?: boolean; locale?: string }) =>
    request<NotificationsDTO>("/api/v1/me/notifications", { method: "PUT", token, body: json(input) }),
  emails: (token: string) => request<EmailsDTO>("/api/v1/admin/emails", { token }),
  retryEmails: (token: string) => request<EmailsDTO>("/api/v1/admin/emails/retry", { method: "POST", token }),
};

export const surveysApi = {
  list: (token: string, offset = 0) => request<Page<SurveyDTO>>(`/api/v1/surveys?${query({ limit: 50, offset })}`, { token }),
  get: (token: string, id: string) => request<SurveyDTO>(survey(id), { token }),
  create: (token: string, input: SurveyInput) => request<SurveyDTO>("/api/v1/surveys", { method: "POST", token, body: json(input) }),
  update: (token: string, id: string, input: SurveyInput) => request<SurveyDTO>(survey(id), { method: "PATCH", token, body: json(input) }),
  remove: (token: string, id: string) => request<void>(survey(id), { method: "DELETE", token }),
  preview: (token: string, id: string) => request<SurveyPreviewDTO>(`${survey(id)}/preview`, { method: "POST", token }),
  start: (token: string, id: string, version: number) =>
    request<SurveyDTO>(`${survey(id)}/start`, { method: "POST", token, headers: { "If-Match": String(version) } }),
  remind: (token: string, id: string) => request<SurveyDTO>(`${survey(id)}/remind`, { method: "POST", token }),
  close: (token: string, id: string) => request<SurveyDTO>(`${survey(id)}/close`, { method: "POST", token }),
  results: (token: string, id: string, params: { status?: string; limit?: number; offset?: number } = {}) =>
    request<SurveyResultsDTO>(`${survey(id)}/results?${query({ limit: 50, ...params })}`, { token }),
  async csv(token: string, id: string): Promise<string> {
    const res = await fetch(`${survey(id)}/results.csv`, { headers: { Authorization: `Bearer ${token}` } });
    if (!res.ok) throw new Error(res.statusText);
    // `text()` drops the byte order mark that spreadsheets need.
    return `\uFEFF${await res.text()}`;
  },
  decide: (token: string, id: string, items: { item_id: string; question_id: string }[], accept: boolean) =>
    request<void>(`${survey(id)}/proposals`, { method: "POST", token, body: json({ items, accept }) }),
  form: (token: string, id: string, offset = 0) =>
    request<SurveyFormDTO>(`/api/v1/survey-items?${query({ survey: id, limit: 50, offset })}`, { token }),
  saveDraft: (token: string, id: string, values: Record<string, ResponseDTO>) =>
    request<void>(`${item(id)}/draft`, { method: "PUT", token, body: json({ values }) }),
  submit: (token: string, id: string, answers: Record<string, ResponseDTO>, confirmSeal: boolean) =>
    request<void>(`${item(id)}/submit`, { method: "POST", token, body: json({ answers, confirm_seal: confirmSeal }) }),
  forward: (token: string, id: string, userId: string, note: string) =>
    request<void>(`${item(id)}/forward`, { method: "POST", token, body: json({ user_id: userId, note }) }),
};
