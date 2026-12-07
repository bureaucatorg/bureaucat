export interface Release {
  version: string;
  date: string;
  url: string;
  changelog: string;
}

interface ReleasesResponse {
  enabled: boolean;
  current_version: string;
  update: Release | null;
  releases: Release[];
}

const DISMISSED_UPDATE_KEY = "bureaucat:dismissed-update";

export function useReleases() {
  const { getAuthHeader } = useAuth();

  const enabled = useState("releases:enabled", () => true);
  const currentVersion = useState("releases:current", () => "");
  const update = useState<Release | null>("releases:update", () => null);
  const releases = useState<Release[]>("releases:list", () => []);
  const loaded = useState("releases:loaded", () => false);
  const loading = useState("releases:loading", () => false);
  const error = useState("releases:error", () => false);
  const dismissedVersion = useState("releases:dismissed", () => "");

  const updatePending = computed(() => !!update.value && update.value.version !== dismissedVersion.value);

  async function load() {
    if (loading.value) return;
    loading.value = true;
    error.value = false;
    try {
      dismissedVersion.value = localStorage.getItem(DISMISSED_UPDATE_KEY) || "";
    } catch {}
    try {
      const res = await fetch("/api/v1/releases", {
        headers: { ...getAuthHeader() },
        credentials: "include",
      });
      if (!res.ok) throw new Error();
      const data: ReleasesResponse = await res.json();
      enabled.value = data.enabled !== false;
      currentVersion.value = data.current_version || "";
      update.value = data.update ?? null;
      releases.value = data.releases || [];
      loaded.value = true;
    } catch {
      error.value = true;
    } finally {
      loading.value = false;
    }
  }

  function dismissUpdate() {
    if (!update.value) return;
    dismissedVersion.value = update.value.version;
    try {
      localStorage.setItem(DISMISSED_UPDATE_KEY, update.value.version);
    } catch {}
  }

  return { enabled, currentVersion, update, releases, loaded, loading, error, updatePending, load, dismissUpdate };
}
