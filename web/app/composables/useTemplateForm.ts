import type { Ref } from "vue";
import type {
  ProjectLabel,
  ProjectMember,
  TaskTemplate,
  TemplateField,
  TemplateFieldValue,
} from "~/types";
import { mdToHtml } from "~/utils/markdown";
import { hasChoices, visibleTemplateFields } from "~/utils/templateConditions";

interface TemplateTargetForm {
  title: string;
  description: string;
  priority: number;
  estimate: string | number;
  labels: string[];
  assignees: string[];
}

export function fieldError(field: TemplateField, value: TemplateFieldValue): string | null {
  const empty =
    value === undefined ||
    value === null ||
    (typeof value === "string" && value.trim() === "") ||
    (Array.isArray(value) && value.length === 0);
  if (empty) return field.required ? "Required" : null;
  if (field.type === "number") {
    const n = Number(value);
    if (!Number.isFinite(n)) return "Must be a number";
    if (field.min != null && n < field.min) return `Must be at least ${field.min}`;
    if (field.max != null && n > field.max) return `Must be at most ${field.max}`;
  }
  return null;
}

export function cleanValue(field: TemplateField, value: TemplateFieldValue) {
  if (value === undefined || value === null) return undefined;
  if (Array.isArray(value)) return value.length ? value : undefined;
  if (field.type === "number") {
    if (typeof value === "string" && value.trim() === "") return undefined;
    return Number(value);
  }
  const s = String(value).trim();
  return s ? s : undefined;
}

type AppliedValues = Pick<
  TemplateTargetForm,
  "title" | "description" | "priority" | "estimate" | "labels" | "assignees"
>;

function isBlankHtml(html: string): boolean {
  return html.replace(/<[^>]*>/g, "").replace(/&nbsp;/g, " ").trim() === "";
}

function swapDefaults(current: string[], prev: string[], next: string[]): string[] {
  const prevSet = new Set(prev);
  const kept = current.filter((id) => !prevSet.has(id));
  return [...new Set([...kept, ...next])];
}

function carryFieldValues(
  values: Record<string, TemplateFieldValue>,
  fields: TemplateField[]
): Record<string, TemplateFieldValue> {
  const out: Record<string, TemplateFieldValue> = {};
  for (const f of fields) {
    const v = values[f.key];
    if (v === undefined) continue;
    if (!hasChoices(f.type)) {
      if (!Array.isArray(v)) out[f.key] = v;
      continue;
    }
    const picked = (Array.isArray(v) ? v : [String(v)]).filter((o) => f.options?.includes(o));
    if (!picked.length) continue;
    out[f.key] = f.multiple ? picked : picked[0];
  }
  return out;
}

export function useTemplateForm(opts: {
  selectedTemplateId: Ref<string>;
  templates: Ref<TaskTemplate[]>;
  labels: Ref<ProjectLabel[]>;
  members: Ref<ProjectMember[]>;
  form: Ref<TemplateTargetForm>;
}) {
  const fieldValues = ref<Record<string, TemplateFieldValue>>({});
  const fieldErrors = ref<Record<string, string>>({});

  const selectedTemplate = computed(
    () => opts.templates.value.find((t) => t.id === opts.selectedTemplateId.value) ?? null
  );
  // Users who left the project or were deactivated are no longer offered.
  const allFields = computed<TemplateField[]>(() => {
    const active = new Set(opts.members.value.filter((m) => !m.deactivated).map((m) => m.user_id));
    return (selectedTemplate.value?.fields ?? []).map((f) =>
      f.type === "user" ? { ...f, options: f.options?.filter((id) => active.has(id)) } : f
    );
  });
  // Answers of hidden fields are kept so toggling back restores them, but never sent.
  const templateFields = computed(() =>
    visibleTemplateFields(allFields.value, fieldValues.value)
  );
  const hasFields = computed(() => !!selectedTemplate.value?.fields.length);

  const baseline: AppliedValues = {
    title: "",
    description: "",
    priority: opts.form.value.priority,
    estimate: opts.form.value.estimate,
    labels: [],
    assignees: [],
  };
  let applied: AppliedValues = { ...baseline };

  function templateValues(tmpl: TaskTemplate | undefined): AppliedValues {
    if (!tmpl) return { ...baseline };
    const labelIds = new Set(opts.labels.value.map((l) => l.id));
    const memberIds = new Set(opts.members.value.map((m) => m.user_id));
    return {
      title: tmpl.title,
      // Structured templates show their description as guidance, so the editor only holds extra details.
      description: tmpl.fields.length ? "" : mdToHtml(tmpl.description),
      priority: tmpl.default_priority ?? baseline.priority,
      estimate: tmpl.default_estimate ?? baseline.estimate,
      labels: tmpl.default_labels.filter((id) => labelIds.has(id)),
      assignees: tmpl.default_assignees.filter((id) => memberIds.has(id)),
    };
  }

  // Only values still matching what the previous template filled in are replaced; user edits stay.
  watch(opts.selectedTemplateId, (id) => {
    const tmpl = opts.templates.value.find((t) => t.id === id);
    const next = templateValues(tmpl);
    const form = opts.form.value;
    if (!form.title.trim() || form.title === applied.title) form.title = next.title;
    if (isBlankHtml(form.description) || form.description === applied.description) {
      form.description = next.description;
    }
    if (form.priority === applied.priority) form.priority = next.priority;
    if (form.estimate === applied.estimate) form.estimate = next.estimate;
    form.labels = swapDefaults(form.labels, applied.labels, next.labels);
    form.assignees = swapDefaults(form.assignees, applied.assignees, next.assignees);
    applied = next;

    fieldValues.value = carryFieldValues(fieldValues.value, allFields.value);
    fieldErrors.value = {};
  });

  watch(
    fieldValues,
    (vals) => {
      for (const key of Object.keys(fieldErrors.value)) {
        const field = templateFields.value.find((f) => f.key === key);
        if (!field || !fieldError(field, vals[key])) delete fieldErrors.value[key];
      }
    },
    { deep: true }
  );

  function validate(): boolean {
    const errors: Record<string, string> = {};
    for (const f of templateFields.value) {
      const err = fieldError(f, fieldValues.value[f.key]);
      if (err) errors[f.key] = err;
    }
    fieldErrors.value = errors;
    return Object.keys(errors).length === 0;
  }

  // Labels and assignees are always sent with a template so clearing a default sticks.
  function payload() {
    const tmpl = selectedTemplate.value;
    if (!tmpl) return {};
    const fields: Record<string, string | number | string[]> = {};
    for (const f of templateFields.value) {
      const v = cleanValue(f, fieldValues.value[f.key]);
      if (v !== undefined) fields[f.key] = v;
    }
    return {
      template_id: tmpl.id,
      fields: tmpl.fields.length ? fields : undefined,
      labels: opts.form.value.labels,
      assignees: opts.form.value.assignees,
    };
  }

  return {
    selectedTemplate,
    templateFields,
    hasFields,
    fieldValues,
    fieldErrors,
    validate,
    payload,
  };
}
