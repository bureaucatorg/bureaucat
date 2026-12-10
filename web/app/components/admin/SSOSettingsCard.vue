<script setup lang="ts">
import { Check, Copy, KeyRound, Loader2, Plus, Trash2 } from "lucide-vue-next";
import { toast } from "vue-sonner";
import type { SSOProviderConfig, SSOSettings } from "~/composables/useSettings";
import { SSO_PRESETS, type SSOPreset } from "~/utils/ssoPresets";

interface ProviderForm extends SSOProviderConfig {
  key: number;
  isNew: boolean;
  slugTouched: boolean;
  accountTouched: boolean;
  domainsText: string;
  preset?: SSOPreset;
}

const { fetchSSOSettings, updateSSOSettings } = useSettings();

const providers = ref<ProviderForm[]>([]);
const loaded = ref(false);
const saving = ref(false);
const copiedKey = ref<number | null>(null);
const presetOpen = ref(false);
let nextKey = 0;

function toForm(p: SSOProviderConfig, preset?: SSOPreset): ProviderForm {
  const isNew = !!preset;
  return {
    ...p,
    allowed_domains: p.allowed_domains ?? [],
    key: nextKey++,
    isNew,
    slugTouched: !isNew,
    accountTouched: !isNew,
    domainsText: (p.allowed_domains ?? []).join(", "),
    preset,
  };
}

function apply(data: SSOSettings) {
  providers.value = (data.providers ?? []).map((p) => toForm(p));
}

onMounted(async () => {
  const res = await fetchSSOSettings();
  if (res.success && res.data) apply(res.data);
  else toast.error(res.error || "Failed to load SSO settings");
  loaded.value = true;
});

function slugify(name: string): string {
  return name.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "").slice(0, 32);
}

function onNameInput(p: ProviderForm) {
  if (p.isNew && !p.slugTouched) p.slug = slugify(p.name);
}

function uniqueSlug(base: string): string {
  if (!base) return "";
  const taken = new Set(providers.value.map((p) => p.slug));
  let slug = base;
  for (let i = 2; taken.has(slug); i++) slug = `${base}-${i}`;
  return slug;
}

function addProvider(preset: SSOPreset) {
  presetOpen.value = false;
  const slug = uniqueSlug(preset.slug);
  const form = toForm(
    {
      slug,
      name: preset.id === "custom" ? "" : preset.name,
      enabled: true,
      issuer_url: preset.issuer,
      client_id: "",
      client_secret: "",
      redirect_uri: "",
      allowed_domains: [],
      account_url: preset.accountURL?.(preset.issuer) ?? "",
    },
    preset
  );
  form.slugTouched = slug !== "";
  providers.value.push(form);
}

function onIssuerInput(p: ProviderForm) {
  if (p.preset?.accountURL && !p.accountTouched) p.account_url = p.preset.accountURL(p.issuer_url.trim());
}

function removeProvider(p: ProviderForm) {
  if (
    !p.isNew &&
    !confirm(`Remove ${p.name || p.slug}? After saving, its users can no longer sign in through it. Re-adding it with the same ID "${p.slug}" restores their link.`)
  ) {
    return;
  }
  providers.value = providers.value.filter((x) => x.key !== p.key);
}

function redirectURI(slug: string): string {
  const origin = import.meta.client ? window.location.origin : "";
  return `${origin}/api/v1/auth/sso/${slug || "<id>"}/callback`;
}

async function copyRedirect(p: ProviderForm) {
  try {
    await navigator.clipboard.writeText(redirectURI(p.slug));
    copiedKey.value = p.key;
    setTimeout(() => {
      if (copiedKey.value === p.key) copiedKey.value = null;
    }, 2000);
  } catch {
    toast.error("Failed to copy");
  }
}

async function handleSave() {
  saving.value = true;
  const payload: SSOSettings = {
    providers: providers.value.map((p) => ({
      slug: p.slug.trim(),
      name: p.name,
      enabled: p.enabled,
      issuer_url: p.issuer_url,
      client_id: p.client_id,
      client_secret: p.client_secret,
      redirect_uri: p.redirect_uri,
      allowed_domains: p.domainsText.split(/[\s,]+/).filter(Boolean),
      account_url: p.account_url,
    })),
  };
  const res = await updateSSOSettings(payload);
  saving.value = false;
  if (res.success && res.data) {
    apply(res.data);
    toast.success("SSO settings saved");
  } else {
    toast.error(res.error || "Failed to save SSO settings");
  }
}
</script>

<template>
  <AdminSection
    title="Single sign-on"
    description="Let users sign in through any OpenID Connect identity provider, such as Google, Zitadel, Authentik, Keycloak or Okta."
  >
    <div v-if="providers.length" class="divide-y rounded-md border">
      <div v-for="p in providers" :key="p.key" class="space-y-4 p-3 sm:p-4">
        <div class="flex items-center justify-between gap-4">
          <div class="min-w-0">
            <p class="truncate text-sm font-medium">{{ p.name || "New provider" }}</p>
            <p v-if="p.slug" class="truncate font-mono text-xs text-muted-foreground">{{ p.slug }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-2">
            <Switch
              :aria-label="`Enable ${p.name || 'provider'}`"
              :checked="p.enabled"
              :disabled="saving"
              @update:checked="p.enabled = $event"
            />
            <Button
              variant="ghost"
              size="icon"
              class="size-8"
              :aria-label="`Remove ${p.name || 'provider'}`"
              :disabled="saving"
              @click="removeProvider(p)"
            >
              <Trash2 class="size-4" />
            </Button>
          </div>
        </div>

        <div v-if="p.enabled || p.isNew" class="space-y-4">
          <div class="grid gap-4 sm:grid-cols-2">
            <div class="space-y-1.5">
              <Label :for="`sso-name-${p.key}`">Display name</Label>
              <Input
                :id="`sso-name-${p.key}`"
                v-model="p.name"
                placeholder="Company SSO"
                maxlength="50"
                :disabled="saving"
                @input="onNameInput(p)"
              />
            </div>
            <div class="space-y-1.5">
              <Label :for="`sso-slug-${p.key}`">ID</Label>
              <Input
                :id="`sso-slug-${p.key}`"
                v-model="p.slug"
                placeholder="company-sso"
                maxlength="32"
                class="font-mono"
                :readonly="!p.isNew"
                :class="{ 'bg-muted': !p.isNew }"
                :disabled="saving"
                @input="p.slugTouched = true"
              />
              <p class="text-xs text-muted-foreground">
                {{ p.isNew ? "Lowercase letters, digits and dashes. Can't be changed after saving." : "Can't be changed. Remove and re-add the provider to use a new ID." }}
              </p>
            </div>
          </div>
          <div class="space-y-1.5">
            <Label :for="`sso-issuer-${p.key}`">Issuer URL</Label>
            <Input
              :id="`sso-issuer-${p.key}`"
              v-model="p.issuer_url"
              :placeholder="p.preset?.issuerPlaceholder ?? 'https://auth.example.com'"
              :disabled="saving"
              @input="onIssuerInput(p)"
            />
            <p class="text-xs text-muted-foreground">
              <template v-if="p.isNew && p.preset">{{ p.preset.hint }} </template>Must match the issuer your provider publishes, trailing slash included.
            </p>
          </div>
          <div class="grid gap-4 sm:grid-cols-2">
            <div class="space-y-1.5">
              <Label :for="`sso-client-id-${p.key}`">Client ID</Label>
              <Input :id="`sso-client-id-${p.key}`" v-model="p.client_id" placeholder="Enter client ID" :disabled="saving" />
            </div>
            <div class="space-y-1.5">
              <Label :for="`sso-client-secret-${p.key}`">Client secret</Label>
              <Input
                :id="`sso-client-secret-${p.key}`"
                v-model="p.client_secret"
                type="password"
                placeholder="Enter client secret"
                autocomplete="off"
                :disabled="saving"
              />
            </div>
          </div>
          <div class="space-y-1.5">
            <Label :for="`sso-domains-${p.key}`">Allowed email domains</Label>
            <Input
              :id="`sso-domains-${p.key}`"
              v-model="p.domainsText"
              placeholder="example.com, example.org"
              :disabled="saving"
            />
            <p class="text-xs text-muted-foreground">
              Only these domains can sign in with {{ p.name || "this provider" }}, including existing users. Leave empty to allow all.
            </p>
          </div>
          <div class="space-y-1.5">
            <Label :for="`sso-account-${p.key}`">Account URL <span class="font-normal text-muted-foreground">(optional)</span></Label>
            <Input
              :id="`sso-account-${p.key}`"
              v-model="p.account_url"
              placeholder="https://auth.example.com/account"
              :disabled="saving"
              @input="p.accountTouched = true"
            />
            <p class="text-xs text-muted-foreground">
              Where users manage their profile. Linked from the dashboard tip about profile pictures.
            </p>
          </div>
          <div class="space-y-1.5">
            <Label :for="`sso-redirect-${p.key}`">Redirect URI</Label>
            <div class="flex items-center gap-2">
              <Input
                :id="`sso-redirect-${p.key}`"
                :model-value="redirectURI(p.slug)"
                readonly
                class="bg-muted font-mono text-xs"
              />
              <Button
                variant="outline"
                size="icon"
                aria-label="Copy redirect URI"
                :disabled="!p.slug"
                @click="copyRedirect(p)"
              >
                <Check v-if="copiedKey === p.key" class="size-4 text-emerald-500" />
                <Copy v-else class="size-4" />
              </Button>
            </div>
            <p class="text-xs text-muted-foreground">
              Add this URI to the application's allowed redirect URIs in your provider.
            </p>
          </div>
        </div>
      </div>
    </div>
    <p v-else-if="loaded" class="text-sm text-muted-foreground">No identity providers yet.</p>

    <Popover v-model:open="presetOpen">
      <PopoverTrigger as-child>
        <Button variant="outline" size="sm" :disabled="!loaded || saving">
          <Plus class="size-3.5" />
          Add provider
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" class="w-64 p-0">
        <Command>
          <CommandInput placeholder="Search providers..." />
          <CommandList>
            <CommandEmpty>No preset found.</CommandEmpty>
            <CommandGroup>
              <CommandItem v-for="preset in SSO_PRESETS" :key="preset.id" :value="preset.name" @select="addProvider(preset)">
                <KeyRound class="size-4 text-muted-foreground" />
                {{ preset.name }}
              </CommandItem>
            </CommandGroup>
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>

    <template #hint>Saves all providers.</template>
    <template #footer>
      <Button size="sm" :disabled="!loaded || saving" @click="handleSave">
        <Loader2 v-if="saving" class="size-3.5 animate-spin" />
        Save
      </Button>
    </template>
  </AdminSection>
</template>
