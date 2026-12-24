# SPEC-0027: Surveys & Tasks

- **Status:** Implemented (v0.21.0)
- **Related ADRs:** [ADR-0009](../adr/0009-shared-rows-and-email-outbox.md), [ADR-0002](../adr/0002-eam-arm-metamodel-and-versioning.md), [ADR-0007](../adr/0007-employees-outside-the-fact-sheet-model.md)
- **Related Specs:** [SPEC-0003](./0003-custom-attributes.md), [SPEC-0007](./0007-advanced-inventory-filters.md), [SPEC-0018](./0018-quality-seal-and-asset-ownership.md), [SPEC-0023](./0023-local-user-management.md), [SPEC-0024](./0024-teams-employees-and-org-chart.md), [SPEC-0025](./0025-roadmap-and-scenarios.md), [SPEC-0026](./0026-technology-risk.md)

---

## 1. Purpose & Scope

Architects depend on information that only the responsible people have. Today they ask by email and enter the answers themselves. This spec adds two connected functions:

- **Tasks:** one list per user with everything that needs their attention
- **Surveys:** targeted questions about Fact Sheets, answered by the responsible people and written back to the Fact Sheet

**Out of scope:** anonymous surveys, surveys for people without a user account, conditional questions and scoring, automatically recurring surveys, chat integration (Slack, Teams), comments and discussions, general project management.

### 1.1 Decisions

| Topic | Decision |
| :--- | :--- |
| Recipients | Users of PanoptiCore, determined from the Fact Sheet. No links that work without signing in |
| Answers | Questions refer to fields of the Fact Sheet where possible, so answers become data instead of text in a report |
| Permission | Contributors and higher write directly. Answers by viewers are proposals that someone accepts |
| Several responsible people | One answer per Fact Sheet is enough |
| Emails | At most one collected email per person and day |

### 1.2 Current State

1. The Quality Seal sends one reminder by email to the owner ([SPEC-0018](./0018-quality-seal-and-asset-ownership.md)). There is no list of open work in the UI.
2. The link in this email leads to `/components/{id}`. The UI has no such page, the Fact Sheet is at `/inventory/{id}`. This is corrected in step 1.
3. Fact Sheets have an owner (user), a responsible team and subscriptions (`Responsible`, `Accountable`, `Observer`).
4. Viewers can be owners, but cannot edit Fact Sheets or confirm Quality Seals.
5. Employees without a user account cannot sign in. Users and employees with the same email are the same person.

---

## 2. Tasks

### 2.1 Content

- **Fields:** title, description, assigned user, due date (optional), Fact Sheet (optional), status (`Open`, `Done`, `Cancelled`), source.

| Source | Created | Done |
| :--- | :--- | :--- |
| **Manual** | By a Contributor for any active user | By the assigned person or the creator |
| **Survey** | When a survey starts | When the answer is submitted |
| **Quality Seal** | When the reminder is due | When the seal is confirmed |
| **Roadmap** | When a lifecycle date is missed (SPEC-0025) | When phase or date is changed |
| **Technology risk** | Manually from the risk list (SPEC-0026) | Manually |

- Tasks from a source close automatically when their reason no longer exists, for example because someone else confirmed the seal. There is at most one open task per source, Fact Sheet and person.
- If the owner of a Fact Sheet changes, open Quality Seal and roadmap tasks move to the new owner.
- If a user is deactivated, their tasks are listed as *without assignee* for Architects.

### 2.2 Display

- **My tasks** (`/tasks`) with the filters *Open*, *Overdue*, *Done* and *Created by me*. The number of open tasks appears in the sidebar.
- The Fact Sheet shows its open tasks, and a button creates a new one.

---

## 3. Surveys

### 3.1 Create

A Contributor or higher creates a survey in four steps:

1. **Basics:** title, introduction, due date.
2. **Fact Sheets:** an inventory filter or a saved view. The list is fixed when the survey starts, up to 5,000 entries.
3. **Recipients:** one or more of owner, `Responsible`, `Accountable`, lead of the responsible team. The first available one counts, or all of them.
4. **Questions:** see section 3.2.

Before the start, a preview shows the form, the number of recipients and all Fact Sheets without a recipient. For these, the creator can name a person or leave them out. Existing surveys can be copied, for example for a yearly query.

### 3.2 Questions

| Type | Answer |
| :--- | :--- |
| **Field** | An attribute, description, lifecycle phase, owner or responsible team. The current value is shown and can be confirmed or changed |
| **Free question** | Yes/no, selection, number, date or text. The answer stays in the survey and does not change the Fact Sheet |

- Field questions use the input elements and validation of the Fact Sheet. Only fields that all selected types have are offered, others with a note for which types they appear.
- Questions can be mandatory. *I don't know* is always possible with a reason, so that nobody enters guesses.
- Questions cannot be changed after the start.

### 3.3 Answer

- One person with several Fact Sheets sees a single list with progress. For up to ten questions, a table allows quick answers for many Fact Sheets.
- Drafts are saved automatically per person and Fact Sheet.
- **Forward:** The recipient can pass a Fact Sheet to another active user, with an optional note. The creator sees this.
- When one responsible person has submitted, the task of the others closes. A second answer sent at the same time is rejected with a hint who answered.
- Submitted answers can be corrected until the survey ends.

### 3.4 Transfer to the Fact Sheet

- **Contributor and higher:** Changed values are saved immediately as a new version with the change reason *Survey: title*.
- **Viewer:** Changed values are proposals. The creator of the survey or an Architect accepts or rejects them individually or together. Permission to answer applies only to the assigned Fact Sheets and questions.
- If the value was changed in the Fact Sheet after the survey started, the form shows the current value. If it changes between opening and submitting, the person must confirm again.
- A confirmed value without a change creates no version. The answer records who confirmed it and when.
- If a user may confirm the Quality Seal, the form offers this in the same step. It is never confirmed implicitly.

### 3.5 Evaluate

- Progress by status, domain, team and person, open and overdue entries, *I don't know* answers and pending proposals.
- Results per question as table and simple chart, CSV export with protection against formulas.
- The creator can extend the due date, remind everybody with open entries and end the survey early.
- After the due date, the survey remains open until the creator ends it. Open tasks then close as *Cancelled*.

---

## 4. Emails

- Users receive a daily summary with new, soon due and overdue tasks, only if there is something new or due. The Quality Seal reminder becomes part of it.
- Reminders are sent three days before the due date, on the due date and then weekly, at most three times after the due date.
- *Remind now* by the creator is possible once per day and survey.
- Users can switch off the summary in the menu behind their initials. Tasks remain visible in the UI.
- Emails contain titles and links, but no answers or attribute values. Language is the last language used in the UI, with English as default.
- Failed deliveries are repeated and visible to admins. Without SMTP, PanoptiCore works with tasks in the UI only, and the survey dialog points this out.

---

## 5. Roles

| Action | Viewer | Contributor | Architect | Admin |
| :--- | :---: | :---: | :---: | :---: |
| See and complete own tasks, answer assigned surveys | ✓ | ✓ | ✓ | ✓ |
| Create tasks and surveys, evaluate own surveys | – | ✓ | ✓ | ✓ |
| Accept proposals of own surveys | – | ✓ | ✓ | ✓ |
| See and manage all surveys and tasks without assignee | – | – | ✓ | ✓ |
| Delete surveys including answers | – | – | – | ✓ |

- Answers are visible to the person who answered, the creator, Architects and Admins. Recipients are told this in the form.
- Progress per person serves to follow up open entries. It is not shown as a ranking or KPI.

---

## 6. Data Model

| Table | Columns |
| :--- | :--- |
| `tasks` | `id`, `title`, `description`, `assignee_user_id`, `created_by`, `component_id`, `due_on`, `status`, `source`, `source_ref`, `version`, timestamps |
| `surveys` | `id`, `title`, `introduction`, `status` (`Draft`, `Running`, `Closed`), `due_on`, `filter`, `recipient_rule`, `created_by`, `version`, timestamps |
| `survey_questions` | `id`, `survey_id`, `position`, `kind`, `field_key`, `label`, `options`, `required` |
| `survey_items` | `id`, `survey_id`, `component_id`, `status`, `answered_by`, `answered_at` |
| `survey_assignees` | `item_id`, `user_id`, `forwarded_by` |
| `survey_answers` | `item_id`, `question_id`, `value`, `previous_value`, `unknown_reason`, `state` (`Confirmed`, `Applied`, `Proposed`, `Accepted`, `Rejected`) |
| `survey_drafts` | `item_id`, `user_id`, `values`, `updated_at` |
| `notification_settings` | `user_id`, `digest_enabled`, `locale` |
| `email_outbox` | `id`, `user_id`, `kind`, `dedupe_key`, `subject`, `body`, `attempts`, `sent_at`, `last_error` |

- A partial unique index allows one open task per `source`, `source_ref` and assignee.
- `email_outbox` with a unique `dedupe_key` prevents duplicate emails after a restart and with several instances. Sent emails are deleted after 30 days.
- Questions refer to attribute keys. If an attribute is deleted, its question is skipped and the evaluation shows this.
- If a Fact Sheet is deleted, its entry is cancelled.
- The migration is idempotent. `PostgresStore` and `MemoryStore` get the same methods.

---

## 7. API

| Endpoint | Role | Purpose |
| :--- | :--- | :--- |
| `GET /api/v1/tasks?scope=mine\|created\|unassigned&status=&component=` | Viewer+ | List, visible entries according to role |
| `POST /api/v1/tasks`, `PATCH /api/v1/tasks/{id}` | Contributor+ / assigned person | Create, edit, complete |
| `GET`, `POST /api/v1/surveys`, `GET`, `PATCH /api/v1/surveys/{id}` | Contributor+ | Manage |
| `POST /api/v1/surveys/{id}/preview`, `…/start`, `…/remind`, `…/close` | Contributor+ | Procedure |
| `DELETE /api/v1/surveys/{id}` | Admin | Delete with answers |
| `GET /api/v1/surveys/{id}/results`, `…/results.csv` | Creator, Architect+ | Evaluation |
| `POST /api/v1/surveys/{id}/proposals` | Creator, Architect+ | Accept or reject proposals |
| `GET /api/v1/survey-items?mine=true`, `PUT …/{id}/draft`, `POST …/{id}/submit`, `POST …/{id}/forward` | Assigned person | Answer |
| `GET`, `PUT /api/v1/me/notifications` | Viewer+ | Email settings |

- `submit` writes answers and Fact Sheet in one transaction. If validation fails, nothing is saved.
- MCP gets the read tool `list_my_tasks`. Survey answers are not available through MCP, because they can contain personal statements.

---

## 8. UI

- **Tasks** (`/tasks`) in the sidebar group *Workspace* with the tabs *My tasks* and *Surveys* (Contributor+).
- The survey editor is a page with four steps and saves drafts. The answer form is usable on narrow screens and with the keyboard.
- Quality Seal task, email and Fact Sheet lead to the same place.
- All texts in DE and EN. Titles and questions written by users are not translated.

---

## 9. Implementation Steps

1. Correct the link in the Quality Seal email, `/inventory/{id}`, with a test.
2. ADR: outbox for emails. Migration, domain model, both stores.
3. Tasks with sources *Manual* and *Quality Seal*, API and UI.
4. Daily summary, settings, conversion of the Quality Seal reminder.
5. Surveys: editor, preview, start, recipients.
6. Answer form, drafts, forwarding, transfer and proposals.
7. Evaluation, reminders, CSV export.
8. User, admin and operator guide, changelog.

Steps 1 to 4 can be released on their own.

---

## 10. Acceptance Criteria

- The link in every email opens the right Fact Sheet or task, after signing in if necessary.
- An owner with 20 Fact Sheets in one survey receives one email and one list, not 20.
- If two responsible people submit at the same time, exactly one answer is saved.
- An answer by a Contributor creates one version of the Fact Sheet with the survey as reason. A confirmed value creates none.
- A Viewer can answer an assigned survey, but cannot change the Fact Sheet without acceptance and cannot answer entries of others.
- Confirming a Quality Seal closes the related task, regardless of where it is confirmed.
- After a restart and with two running instances, no email is sent twice.
- Without SMTP, all functions except emails work.
- Starting a survey with 5,000 Fact Sheets takes less than ten seconds.
- Role tests cover all new endpoints, including access to entries of other users. Unit, integration and frontend checks pass.

---

## 11. Deviations in the Implementation

- A survey creates one task per person, not per Fact Sheet. The task leads to the list of all entries.
- Additional endpoints: `GET /admin/emails` and `POST /admin/emails/retry`.
- `survey_assignees` also stores the note of a forwarded entry, `surveys` the day of the last reminder.
