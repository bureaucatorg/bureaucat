const festiveEnabled = ref(false);
const festiveLoaded = ref(false);

function inFestiveSeason(d = new Date()): boolean {
  const month = d.getMonth();
  const day = d.getDate();
  return (month === 11 && day >= 15) || (month === 0 && day === 1);
}

const festiveActive = computed(() => festiveEnabled.value && inFestiveSeason());

export function useFestive() {
  const { getAuthHeader } = useAuth();

  async function fetchFestive(): Promise<void> {
    if (festiveLoaded.value) return;
    try {
      const response = await fetch("/api/v1/settings/festive_theme");
      if (response.ok) festiveEnabled.value = (await response.json()).enabled;
    } catch {
    } finally {
      festiveLoaded.value = true;
    }
  }

  async function updateFestive(enabled: boolean): Promise<{ success: boolean; error?: string }> {
    try {
      const response = await fetch("/api/v1/admin/settings/festive_theme", {
        method: "PUT",
        headers: { "Content-Type": "application/json", ...getAuthHeader() },
        credentials: "include",
        body: JSON.stringify({ enabled }),
      });
      const data = await response.json();
      if (!response.ok) return { success: false, error: data.message || "Failed to update festive theme" };
      festiveEnabled.value = data.enabled;
      return { success: true };
    } catch {
      return { success: false, error: "Network error" };
    }
  }

  return { festiveEnabled: readonly(festiveEnabled), festiveActive, festiveLoaded, fetchFestive, updateFestive };
}
