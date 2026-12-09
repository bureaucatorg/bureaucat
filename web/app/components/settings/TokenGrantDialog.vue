<script setup lang="ts">
import { Check, ChevronsUpDown, Loader2, X, CalendarIcon } from "lucide-vue-next";
import { getLocalTimeZone, today } from "@internationalized/date";
import type { DateValue } from "reka-ui";
import { useDebounceFn } from "@vueuse/core";
import { PAT_CATEGORIES, emptyPATPermissions } from "~/composables/usePAT";
import type { PAToken, PATLevel, PATPermissions, PATProject, PATProjectAccess } from "~/composables/usePAT";

const props = defineProps<{
  token: PAToken | null;
  maxLifetimeDays: number | null;
}>();
const open = defineModel<boolean>("open", { required: true });
const emit = defineEmits<{ saved: [token: PAToken] }>();

const { createToken, updateToken, listGrantableProjects } = usePAT();

const isEdit = computed(() => props.token !== null);
const name = ref("");
const expiry = ref<string>("");
const customDate = ref<DateValue>();
const datePopoverOpen = ref(false);
const permissions = ref<PATPermissions>(emptyPATPermissions());
const projectAccess = ref<PATProjectAccess>("all");
const selectedProjects = ref<PATProject[]>([]);
const saving = ref(false);
const error = ref<string | null>(null);

const projectPickerOpen = ref(false);
const projectOptions = ref<PATProject[]>([]);
const projectSearch = ref("");

const expiryPresets = computed(() =>
  [7, 30, 60, 90, 365]
    .filter((d) => props.maxLifetimeDays === null || d <= props.maxLifetimeDays)
    .map((d) => ({ value: String(d), label: d === 365 ? "1 year" : `${d} days` })),
);
const minDate = today(getLocalTimeZone()).add({ days: 1 });
const maxDate = computed(() => (props.maxLifetimeDays === null ? undefined : today(getLocalTimeZone()).add({ days: props.maxLifetimeDays })));

const grantedCount = computed(() => Object.values(permissions.value).filter((l) => l !== "none").length);
const canSave = computed(() => {
  if (grantedCount.value === 0) return false;
  if (projectAccess.value === "selected" && selectedProjects.value.length === 0) return false;
  if (isEdit.value) return true;
  if (!name.value.trim() || !expiry.value) return false;
  return expiry.value !== "custom" || !!customDate.value;
});

watch(open, (isOpen) => {
  if (!isOpen) return;
  error.value = null;
  const t = props.token;
  name.value = t?.name ?? "";
  expiry.value = "";
  customDate.value = undefined;
  permissions.value = t ? { ...emptyPATPermissions(), ...t.permissions } : emptyPATPermissions();
  projectAccess.value = t?.project_access ?? "all";
  selectedProjects.value = t ? [...t.projects] : [];
  loadProjects("");
});

async function loadProjects(search: string) {
  const res = await listGrantableProjects(search);
  if (res.success && res.data) projectOptions.value = res.data.projects ?? [];
}
const searchProjects = useDebounceFn((q: string) => loadProjects(q), 250);
watch(projectSearch, (q) => searchProjects(q));

const pickerOptions = computed(() => {
  const seen = new Set(projectOptions.value.map((p) => p.id));
  return [...projectOptions.value, ...selectedProjects.value.filter((p) => !seen.has(p.id))];
});

function isSelected(id: string) {
  return selectedProjects.value.some((p) => p.id === id);
}

function toggleProject(project: PATProject) {
  selectedProjects.value = isSelected(project.id)
    ? selectedProjects.value.filter((p) => p.id !== project.id)
    : [...selectedProjects.value, project];
}

function setLevel(key: keyof PATPermissions, level: unknown) {
  if (level === "none" || level === "read" || level === "write") permissions.value[key] = level as PATLevel;
}

function applyPreset(level: PATLevel) {
  permissions.value = emptyPATPermissions(level);
}

function expiresAtValue(): string | null {
  if (expiry.value === "never") return null;
  if (expiry.value === "custom" && customDate.value) {
    const d = customDate.value;
    return new Date(d.year, d.month - 1, d.day, 23, 59, 0).toISOString();
  }
  const date = new Date();
  date.setDate(date.getDate() + Number(expiry.value));
  return date.toISOString();
}

function formatDay(d: DateValue | undefined) {
  if (!d) return "";
  return `${String(d.day).padStart(2, "0")}-${String(d.month).padStart(2, "0")}-${d.year}`;
}

async function handleSave() {
  if (!canSave.value) return;
  saving.value = true;
  error.value = null;
  const grant = {
    permissions: permissions.value,
    project_access: projectAccess.value,
    project_ids: projectAccess.value === "selected" ? selectedProjects.value.map((p) => p.id) : [],
  };
  const res = props.token
    ? await updateToken(props.token.id, grant)
    : await createToken(name.value.trim(), expiresAtValue(), grant);
  saving.value = false;
  if (res.success && res.data) {
    emit("saved", res.data);
    open.value = false;
  } else {
    error.value = res.error || "Failed to save token";
  }
}
</script>

<template>
  <Dialog v-model:open="open">
    <DialogContent class="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{{ isEdit ? `Edit "${token?.name}"` : "Create a new token" }}</DialogTitle>
        <DialogDescription>
          A token can never do more than your own role allows in a project.
        </DialogDescription>
      </DialogHeader>

      <form class="space-y-6" @submit.prevent="handleSave">
        <div v-if="!isEdit" class="grid gap-4 sm:grid-cols-2">
          <div class="space-y-2">
            <Label for="token-name">Name</Label>
            <Input id="token-name" v-model="name" placeholder="e.g. CI/CD pipeline" :maxlength="100" />
          </div>
          <div class="space-y-2">
            <Label for="token-expiry">Expiration</Label>
            <Select v-model="expiry">
              <SelectTrigger id="token-expiry" class="w-full">
                <SelectValue placeholder="Choose an expiration" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem v-for="p in expiryPresets" :key="p.value" :value="p.value">{{ p.label }}</SelectItem>
                <SelectItem value="custom">Custom date</SelectItem>
                <SelectItem v-if="maxLifetimeDays === null" value="never">No expiration</SelectItem>
              </SelectContent>
            </Select>
            <Popover v-if="expiry === 'custom'" v-model:open="datePopoverOpen">
              <PopoverTrigger as-child>
                <Button variant="outline" class="w-full justify-start font-normal" :class="!customDate && 'text-muted-foreground'">
                  <CalendarIcon class="mr-2 size-4" />
                  {{ customDate ? `End of ${formatDay(customDate)}` : "Pick a date" }}
                </Button>
              </PopoverTrigger>
              <PopoverContent class="w-auto p-0" align="start">
                <Calendar
                  :model-value="customDate"
                  :min-value="minDate"
                  :max-value="maxDate"
                  @update:model-value="(d: DateValue | undefined) => { customDate = d; datePopoverOpen = false }"
                />
              </PopoverContent>
            </Popover>
            <p v-if="maxLifetimeDays !== null" class="text-xs text-muted-foreground">
              Your administrator limits tokens to {{ maxLifetimeDays }} days.
            </p>
          </div>
        </div>
        <p v-else class="text-sm text-muted-foreground">
          Name and expiration are fixed. Changes to permissions and projects apply to the next request.
        </p>

        <div class="space-y-3">
          <Label>Project access</Label>
          <RadioGroup v-model="projectAccess" class="gap-3">
            <label class="flex cursor-pointer items-start gap-3 rounded-md border p-3 has-[[data-state=checked]]:border-primary">
              <RadioGroupItem value="all" class="mt-0.5" />
              <span>
                <span class="block text-sm font-medium">All projects</span>
                <span class="block text-xs text-muted-foreground">Every project you belong to, including ones you join later.</span>
              </span>
            </label>
            <label class="flex cursor-pointer items-start gap-3 rounded-md border p-3 has-[[data-state=checked]]:border-primary">
              <RadioGroupItem value="selected" class="mt-0.5" />
              <span>
                <span class="block text-sm font-medium">Only selected projects</span>
                <span class="block text-xs text-muted-foreground">Search, notifications and other lists are filtered to these too.</span>
              </span>
            </label>
          </RadioGroup>

          <div v-if="projectAccess === 'selected'" class="space-y-2">
            <Popover v-model:open="projectPickerOpen">
              <PopoverTrigger as-child>
                <Button variant="outline" role="combobox" class="w-full justify-between font-normal">
                  <span class="text-muted-foreground">
                    {{ selectedProjects.length ? `${selectedProjects.length} selected` : "Select projects" }}
                  </span>
                  <ChevronsUpDown class="size-4 opacity-50" />
                </Button>
              </PopoverTrigger>
              <PopoverContent class="w-[var(--reka-popover-trigger-width)] p-0" align="start">
                <Command>
                  <CommandInput v-model="projectSearch" placeholder="Search projects..." />
                  <CommandList>
                    <CommandEmpty>No projects found.</CommandEmpty>
                    <CommandGroup>
                      <CommandItem
                        v-for="p in pickerOptions"
                        :key="p.id"
                        :value="`${p.project_key} ${p.name}`"
                        @select="toggleProject(p)"
                      >
                        <Check class="mr-2 size-4" :class="isSelected(p.id) ? 'opacity-100' : 'opacity-0'" />
                        <span class="font-mono text-xs text-muted-foreground">{{ p.project_key }}</span>
                        <span class="truncate">{{ p.name }}</span>
                      </CommandItem>
                    </CommandGroup>
                  </CommandList>
                </Command>
              </PopoverContent>
            </Popover>
            <div v-if="selectedProjects.length" class="flex flex-wrap gap-1.5">
              <Badge v-for="p in selectedProjects" :key="p.id" variant="secondary" class="gap-1 pr-1">
                <span class="font-mono">{{ p.project_key }}</span>
                <button type="button" class="rounded-sm hover:text-foreground" :aria-label="`Remove ${p.project_key}`" @click="toggleProject(p)">
                  <X class="size-3" />
                </button>
              </Badge>
            </div>
          </div>
        </div>

        <div class="space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <Label>Permissions</Label>
            <div class="flex gap-1">
              <Button type="button" variant="ghost" size="sm" @click="applyPreset('read')">All read</Button>
              <Button type="button" variant="ghost" size="sm" @click="applyPreset('write')">All read &amp; write</Button>
              <Button type="button" variant="ghost" size="sm" @click="applyPreset('none')">Clear</Button>
            </div>
          </div>
          <div class="divide-y rounded-md border">
            <div
              v-for="cat in PAT_CATEGORIES"
              :key="cat.key"
              class="flex flex-col gap-2 p-3 sm:flex-row sm:items-center sm:justify-between"
            >
              <div class="min-w-0">
                <p class="text-sm font-medium">{{ cat.label }}</p>
                <p class="text-xs text-muted-foreground">{{ cat.description }}</p>
              </div>
              <ToggleGroup
                type="single"
                variant="outline"
                size="sm"
                class="shrink-0"
                :model-value="permissions[cat.key]"
                @update:model-value="(v) => setLevel(cat.key, v)"
              >
                <ToggleGroupItem value="none" :aria-label="`${cat.label}: no access`">None</ToggleGroupItem>
                <ToggleGroupItem value="read" :aria-label="`${cat.label}: read`">Read</ToggleGroupItem>
                <ToggleGroupItem value="write" :aria-label="`${cat.label}: read and write`">Read &amp; write</ToggleGroupItem>
              </ToggleGroup>
            </div>
          </div>
          <p class="text-xs text-muted-foreground">
            Creating tasks usually also needs Project settings: Read, to look up states, labels and templates.
          </p>
        </div>

        <div v-if="error" role="alert" class="rounded-md bg-destructive/10 p-3 text-sm text-destructive">{{ error }}</div>

        <DialogFooter>
          <Button type="button" variant="outline" :disabled="saving" @click="open = false">Cancel</Button>
          <Button type="submit" :disabled="saving || !canSave">
            <Loader2 v-if="saving" class="mr-2 size-4 animate-spin" />
            {{ isEdit ? "Save changes" : "Create token" }}
          </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>
