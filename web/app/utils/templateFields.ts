import type { EditableTemplateField, SharedFieldDefinition } from "~/types";
import { choicesOf, hasChoices } from "~/utils/templateConditions";

export function blankField(uid: string): EditableTemplateField {
  return {
    uid,
    key: "",
    sharedFieldId: null,
    label: "",
    type: "text",
    description: "",
    required: true,
    optionsText: "",
    users: [],
    multiple: false,
    min: "",
    max: "",
    showIf: null,
  };
}

export function editableField(d: SharedFieldDefinition, uid: string): EditableTemplateField {
  return {
    ...blankField(uid),
    label: d.label,
    type: d.type,
    description: d.description ?? "",
    required: d.required,
    optionsText: d.type === "select" ? (d.options ?? []).join("\n") : "",
    users: d.type === "user" ? [...(d.options ?? [])] : [],
    multiple: !!d.multiple,
    min: d.min != null ? String(d.min) : "",
    max: d.max != null ? String(d.max) : "",
  };
}

function toNumber(v: string | number) {
  const s = String(v).trim();
  return s === "" || !Number.isFinite(Number(s)) ? undefined : Number(s);
}

export function fieldDefinition(f: EditableTemplateField): SharedFieldDefinition {
  return {
    label: f.label.trim(),
    type: f.type,
    description: f.description.trim() || undefined,
    required: f.required,
    options: hasChoices(f.type) ? choicesOf(f) : undefined,
    multiple: hasChoices(f.type) ? f.multiple : undefined,
    min: f.type === "number" ? toNumber(f.min) : undefined,
    max: f.type === "number" ? toNumber(f.max) : undefined,
  };
}

export const FIELD_TYPE_LABELS: Record<EditableTemplateField["type"], string> = {
  text: "Short text",
  textarea: "Long text",
  number: "Number",
  select: "Select",
  user: "Users",
};

export function fieldSummary(d: SharedFieldDefinition): string {
  const parts = [FIELD_TYPE_LABELS[d.type]];
  const n = d.options?.length ?? 0;
  if (d.type === "select") parts.push(`${n} option${n === 1 ? "" : "s"}`);
  if (d.type === "user") parts.push(`${n} user${n === 1 ? "" : "s"}`);
  if (d.multiple) parts.push("multiple");
  parts.push(d.required ? "required" : "optional");
  return parts.join(" · ");
}
