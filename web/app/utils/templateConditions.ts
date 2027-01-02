import type {
  ConditionOp,
  EditableTemplateField,
  MemberOption,
  TemplateField,
  TemplateFieldType,
  TemplateFieldValue,
} from "~/types";

export const CONDITION_OPS: Record<TemplateFieldType, { value: ConditionOp; label: string }[]> = {
  text: [
    { value: "is", label: "is" },
    { value: "is_not", label: "is not" },
    { value: "contains", label: "contains" },
    { value: "not_contains", label: "does not contain" },
    { value: "filled", label: "is filled in" },
    { value: "empty", label: "is empty" },
  ],
  textarea: [
    { value: "contains", label: "contains" },
    { value: "not_contains", label: "does not contain" },
    { value: "is", label: "is" },
    { value: "is_not", label: "is not" },
    { value: "filled", label: "is filled in" },
    { value: "empty", label: "is empty" },
  ],
  number: [
    { value: "is", label: "=" },
    { value: "is_not", label: "≠" },
    { value: "gt", label: ">" },
    { value: "gte", label: "≥" },
    { value: "lt", label: "<" },
    { value: "lte", label: "≤" },
    { value: "filled", label: "is filled in" },
    { value: "empty", label: "is empty" },
  ],
  select: [
    { value: "is", label: "is any of" },
    { value: "is_not", label: "is none of" },
    { value: "filled", label: "is filled in" },
    { value: "empty", label: "is empty" },
  ],
  user: [
    { value: "is", label: "is any of" },
    { value: "is_not", label: "is none of" },
    { value: "filled", label: "is filled in" },
    { value: "empty", label: "is empty" },
  ],
};

export function hasChoices(type: TemplateFieldType): boolean {
  return type === "select" || type === "user";
}

export function choicesOf(field: EditableTemplateField): string[] {
  return field.type === "user" ? field.users : parseOptions(field.optionsText);
}

// Shared fields list workspace members, so they are left as they are.
export function dropFormerMembers(
  fields: EditableTemplateField[],
  members: MemberOption[]
): EditableTemplateField[] {
  const ids = new Set(members.map((m) => m.user_id));
  return fields.map((f) =>
    f.type === "user" && !f.sharedFieldId ? { ...f, users: f.users.filter((id) => ids.has(id)) } : f
  );
}

export function opNeedsValue(op: ConditionOp): boolean {
  return op !== "filled" && op !== "empty";
}

export function parseOptions(text: string): string[] {
  return [...new Set(text.split("\n").map((o) => o.trim()).filter(Boolean))];
}

function answerOf(field: TemplateField, value: TemplateFieldValue): string[] {
  if (value === undefined || value === null) return [];
  if (Array.isArray(value)) return value;
  let s = String(value).trim();
  if (!s) return [];
  if (field.type === "number") return Number.isFinite(Number(s)) ? [String(Number(s))] : [];
  if (field.type === "text") s = s.replace(/\s+/g, " ");
  return [s];
}

function matches(source: TemplateField, answer: string[], op: ConditionOp, values: string[]): boolean {
  if (op === "empty") return answer.length === 0;
  if (answer.length === 0) return false;
  if (op === "filled") return true;
  if (values.length === 0) return false;

  if (hasChoices(source.type)) {
    return answer.some((a) => values.includes(a)) === (op === "is");
  }
  if (source.type === "number") {
    const got = Number(answer[0]);
    const want = Number(values[0]);
    switch (op) {
      case "is": return got === want;
      case "is_not": return got !== want;
      case "gt": return got > want;
      case "gte": return got >= want;
      case "lt": return got < want;
      case "lte": return got <= want;
      default: return false;
    }
  }
  const got = answer[0]!.toLowerCase();
  const want = values[0]!.toLowerCase();
  switch (op) {
    case "is": return got === want;
    case "is_not": return got !== want;
    case "contains": return got.includes(want);
    case "not_contains": return !got.includes(want);
    default: return false;
  }
}

// Mirrors FieldCondition.matches in internal/handlers/template_conditions.go.
export function visibleTemplateFields(
  fields: TemplateField[],
  values: Record<string, TemplateFieldValue>
): TemplateField[] {
  const visible = new Map<string, TemplateField>();
  for (const f of fields) {
    if (f.show_if) {
      const source = visible.get(f.show_if.field);
      if (!source) continue;
      if (!matches(source, answerOf(source, values[source.key]), f.show_if.op, f.show_if.values ?? [])) continue;
    }
    visible.set(f.key, f);
  }
  return [...visible.values()];
}

export function conditionProblem(
  fields: EditableTemplateField[],
  index: number
): { text: string; broken: boolean } | null {
  const cond = fields[index]?.showIf;
  if (!cond) return null;
  const at = fields.findIndex((f) => f.uid === cond.field);
  const source = fields[at];
  if (!source) return { text: "The field this depends on was removed. Pick another one.", broken: true };
  if (at >= index) {
    return { text: `Move this below "${source.label || `Field ${at + 1}`}", or pick another field.`, broken: true };
  }
  if (!CONDITION_OPS[source.type].some((o) => o.value === cond.op)) {
    return { text: "The other field's type changed. Pick a new condition.", broken: true };
  }
  if (!opNeedsValue(cond.op)) return null;
  if (hasChoices(source.type)) {
    const options = choicesOf(source);
    if (cond.values.some((v) => options.includes(v))) return null;
    return { text: source.type === "user" ? "Pick at least one user." : "Pick at least one option.", broken: false };
  }
  const value = String(cond.value).trim();
  if (!value) return { text: "Enter a value to compare with.", broken: false };
  if (source.type === "number" && !Number.isFinite(Number(value))) return { text: "Enter a number.", broken: false };
  return null;
}
