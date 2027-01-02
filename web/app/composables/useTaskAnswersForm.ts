import type { Ref } from "vue";
import type { Task, TemplateFieldValue } from "~/types";
import { cleanValue, fieldError } from "~/composables/useTemplateForm";
import { visibleTemplateFields } from "~/utils/templateConditions";

export function useTaskAnswersForm(task: Ref<Task | null>) {
  const values = ref<Record<string, TemplateFieldValue>>({});
  const errors = ref<Record<string, string>>({});
  let initial: Record<string, TemplateFieldValue> = {};

  const fields = computed(() =>
    visibleTemplateFields(task.value?.template?.fields ?? [], values.value)
  );

  function start() {
    initial = { ...task.value?.template?.values };
    values.value = { ...initial };
    errors.value = {};
  }

  // Hidden fields are left out; the server drops their answers.
  function changes() {
    const out: Record<string, string | number | string[] | null> = {};
    for (const f of fields.value) {
      const next = cleanValue(f, values.value[f.key]);
      if (JSON.stringify(next) !== JSON.stringify(cleanValue(f, initial[f.key]))) out[f.key] = next ?? null;
    }
    return Object.keys(out).length ? out : undefined;
  }

  function validate(): boolean {
    const found: Record<string, string> = {};
    for (const f of fields.value) {
      const err = fieldError(f, values.value[f.key]);
      if (err) found[f.key] = err;
    }
    errors.value = found;
    return !Object.keys(found).length;
  }

  watch(values, () => {
    if (Object.keys(errors.value).length) validate();
  });

  return { fields, values, errors, start, changes, validate };
}
