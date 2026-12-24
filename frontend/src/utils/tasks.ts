import type { RouteLocationRaw } from "vue-router";
import type { AnswerType, FormQuestionDTO, QuestionInput, TaskDTO } from "@/api/tasks";
import { i18n } from "@/i18n";

/** Automatic tasks have a title in the language of the UI. */
export function taskTitle(task: TaskDTO): string {
  const { t } = i18n.global;
  if (task.source === "survey") return `${t("tasks.source.survey")}: ${task.title.replace(/^Survey: /, "")}`;
  if (task.source === "quality_seal" && task.component) return t("tasks.sealTitle", { name: task.component.name });
  if (task.source === "roadmap" && task.component) return t("tasks.roadmapTitle", { name: task.component.name });
  return task.title;
}

/** Page where the task is done. */
export function taskLink(task: TaskDTO): RouteLocationRaw | null {
  if (task.source === "survey") return `/surveys/${task.source_ref}/answer`;
  return task.component ? `/inventory/${task.component.id}` : null;
}

export function questionLabel(q: Pick<FormQuestionDTO, "label" | "field_key"> & Partial<Pick<FormQuestionDTO, "attribute">>): string {
  const { t, te } = i18n.global;
  if (q.label) return q.label;
  if (te(`surveys.core.${q.field_key}`)) return t(`surveys.core.${q.field_key}`);
  return q.attribute?.label ?? t("surveys.missingField");
}

/** Yes and no are stored as true and false. */
export function answerText(text: string, q: { answer_type: AnswerType | ""; attribute?: { field_type: string } | null; field_key: string }): string {
  const { t, te } = i18n.global;
  if (q.answer_type === "yes_no" || q.attribute?.field_type === "checkbox") {
    if (text === "true") return t("surveys.yes");
    if (text === "false") return t("surveys.no");
  }
  if (q.field_key === "lifecycle_phase" && te(`lifecycle.${text}`)) return t(`lifecycle.${text}`);
  return text;
}

export function emptyQuestion(kind: QuestionInput["kind"], fieldKey = ""): QuestionInput {
  return { kind, field_key: fieldKey, label: "", answer_type: kind === "free" ? "yes_no" : "", options: [], required: false };
}
