import { useCallback, useEffect, useState, type FormEvent } from "react";

const API = "/api";

type SystemStatus = {
  api: string;
  database: string;
  orchestrator_enabled: boolean;
  execution_service: string;
  queue: string;
};
type Job = { id: string; kind: string; status: string; created_at: string };
type Idea = { id: string; topic: string; style?: string; status?: string };
type AnalyticsSnapshot = { id: string; captured_at: string; channel_views: number | null; subscribers: number | null; subscribers_hidden: boolean; video_count: number | null; recent_views: number | null; watch_hours: number | null; subscribers_gained: number | null; subscribers_lost: number | null; net_subscribers: number | null; recent_available: boolean; recent_reason?: string };
type VideoLearningHistory = {
  id: string; video_id: string; title?: string | null; reporting_start: string; reporting_end: string;
  views?: number | null; performance_score?: number | null; learning_status: "pending" | "running" | "failed" | "completed";
  learning_attempts: number; learning_last_attempt_at?: string | null; learning_last_error?: string | null;
};
type ChannelStrategy = { objective?: string; audience?: string; contentPillars?: string[]; cadencePerWeek?: number; videosPerRun?: number; defaultFormat?: string; defaultLength?: string; primaryKpi?: string; targetWindowDays?: number };
type Schedule = {
  id: string; channel_id: string; channel_name: string;
  interval_minutes: number; enabled: boolean; input: { topic?: string };
  next_run_at: string; last_run_at?: string; last_job_id?: string; last_error?: string;
};
type JobDetail = Job & {
  input?: Record<string, unknown>;
  engine_status?: string;
  stage?: string;
  progress?: number;
  title?: string;
  error?: string;
  engine_sync_error?: string;
  artifact_available?: boolean;
  artifact_url?: string;
};
type AutomationPolicy = {
  channel_id: string; enabled: boolean; auto_research: boolean; auto_generate: boolean;
  auto_publish: boolean; publish_privacy: "private" | "unlisted" | "public";
  max_daily_uploads: number; require_fact_check: boolean; allow_ai_generated_media: boolean; updated_at?: string;
};
type CadenceAdjustment = {
  id: string; schedule_id: string; previous_interval_minutes: number; new_interval_minutes: number;
  previous_median_score: number; current_median_score: number; sample_count: number;
  previous_reporting_start: string; previous_reporting_end: string;
  current_reporting_start: string; current_reporting_end: string; created_at: string;
};
type Channel = {
  id: string;
  name: string;
  youtube_channel_id: string;
  niche: string;
  language: string;
  timezone: string;
  status: "draft" | "active" | "paused" | "archived";
  engine_workspace_id?: string;
  engine_workspace_status: string;
};

function AnalyticsTrend({ title, snapshots, metric }: { title: string; snapshots: AnalyticsSnapshot[]; metric: "channel_views" | "subscribers" | "recent_views" }) {
  const points = snapshots.slice().reverse()
    .map((snapshot) => ({ date: snapshot.captured_at, value: snapshot[metric] }))
    .filter((point): point is { date: string; value: number } => point.value !== null);
  if (points.length < 2) {
    return <div className="analytics-chart"><strong>{title}</strong><div className="empty">Minimal 2 snapshot diperlukan untuk grafik tren.</div></div>;
  }
  const values = points.map((point) => point.value);
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min || 1;
  const coordinates = points.map((point, index) => {
    const x = 12 + (index / (points.length - 1)) * 576;
    const y = 112 - ((point.value - min) / range) * 96;
    return x + "," + y;
  }).join(" ");
  return <div className="analytics-chart">
    <strong>{title}</strong>
    <svg viewBox="0 0 600 128" role="img" aria-label={title + " berdasarkan riwayat snapshot"}>
      <line x1="12" y1="112" x2="588" y2="112" stroke="#344962" strokeWidth="1" />
      <polyline points={coordinates} fill="none" stroke="#68c9e9" strokeWidth="3" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
    <div className="chart-range"><span>{new Date(points[0].date).toLocaleDateString("id-ID")}</span><span>{new Date(points[points.length - 1].date).toLocaleDateString("id-ID")}</span></div>
  </div>;
}

function analyticsChange(current: number | null | undefined, previous: number | null | undefined) {
  if (current == null || previous == null) return null;
  return current - previous;
}

function formatMetric(value: number | null | undefined) {
  return value == null ? "—" : new Intl.NumberFormat("id-ID", { maximumFractionDigits: 1 }).format(value);
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${API}${path}`, {
    ...init,
    headers: { "Content-Type": "application/json", ...(sessionStorage.getItem("api_token") ? { Authorization: "Bearer " + sessionStorage.getItem("api_token") } : {}), ...init?.headers },
  });
  const data = await response.json();
  if (!response.ok) throw new Error(data.error ?? "Permintaan gagal");
  return data as T;
}

export default function App() {
  const [apiToken, setApiToken] = useState(() => sessionStorage.getItem("api_token") ?? "");
  const [tokenInput, setTokenInput] = useState("");
  const [status, setStatus] = useState<SystemStatus | null>(null);
  const [jobs, setJobs] = useState<Job[]>([]);
  const [jobDetail, setJobDetail] = useState<JobDetail | null>(null);
  const [jobContent, setJobContent] = useState<Record<string, any> | null>(null);
  const [channels, setChannels] = useState<Channel[]>([]);
  const [schedules, setSchedules] = useState<Schedule[]>([]);
  const [analyticsChannelID, setAnalyticsChannelID] = useState("");
  const [analyticsData, setAnalyticsData] = useState<Record<string, unknown> | null>(null);
  const [videoAnalyticsData, setVideoAnalyticsData] = useState<Record<string, unknown> | null>(null);
  const [analyticsHistory, setAnalyticsHistory] = useState<AnalyticsSnapshot[]>([]);
  const [videoLearningHistory, setVideoLearningHistory] = useState<VideoLearningHistory[]>([]);
  const [ideas, setIdeas] = useState<Idea[]>([]);
  const [ideaChannelID, setIdeaChannelID] = useState("");
  const [ideaTopic, setIdeaTopic] = useState("");
  const [ideaStyle, setIdeaStyle] = useState("explainer");
  const [ideaLength, setIdeaLength] = useState("short");
  const [editingIdeaID, setEditingIdeaID] = useState("");
  const [editingIdeaTopic, setEditingIdeaTopic] = useState("");
  const [strategyForm, setStrategyForm] = useState({ objective: "", audience: "", contentPillars: "", cadencePerWeek: "1", videosPerRun: "1", defaultFormat: "explainer", defaultLength: "short", primaryKpi: "views", targetWindowDays: "28" });
  const [strategyLoaded, setStrategyLoaded] = useState(false);
  const [scheduleChannelID, setScheduleChannelID] = useState("");
  const [scheduleTopic, setScheduleTopic] = useState("");
  const [scheduleHours, setScheduleHours] = useState("2");
  const [policyChannelID, setPolicyChannelID] = useState("");
  const [automationPolicy, setAutomationPolicy] = useState<AutomationPolicy | null>(null);
  const [cadenceHistory, setCadenceHistory] = useState<CadenceAdjustment[]>([]);
  const [channelName, setChannelName] = useState("");
  const [channelId, setChannelId] = useState("");
  const [channelNiche, setChannelNiche] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [kind, setKind] = useState("production");
  const [topic, setTopic] = useState("");
  const [selectedChannelID, setSelectedChannelID] = useState("");

  const refresh = useCallback(async () => {
    try {
      const [system, recentJobs, registeredChannels, registeredSchedules] = await Promise.all([
        request<SystemStatus>("/v1/system/status"),
        request<Job[]>("/v1/jobs"),
        request<Channel[]>("/v1/channels"),
        request<Schedule[]>("/v1/schedules"),
      ]);
      setStatus(system);
      setJobs(recentJobs);
      setChannels(registeredChannels);
      setSchedules(registeredSchedules);
      setIdeaChannelID((current) => current && registeredChannels.some((channel) => channel.id === current && channel.engine_workspace_status === "ready" && channel.status !== "archived")
        ? current
        : (registeredChannels.find((channel) => channel.engine_workspace_status === "ready" && channel.status !== "archived")?.id ?? ""));
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "API tidak dapat dihubungi");
    }
  }, []);

  useEffect(() => {
    if (!apiToken) return;
    void refresh();
    const timer = window.setInterval(() => void refresh(), 10000);
    return () => window.clearInterval(timer);
  }, [refresh, apiToken]);

  useEffect(() => {
    if (!apiToken || !ideaChannelID) {
      setIdeas([]);
      return;
    }
    let active = true;
    request<Idea[]>("/v1/channels/" + ideaChannelID + "/ideas")
      .then((items) => { if (active) setIdeas(items); })
      .catch((error) => { if (active) setNotice(error instanceof Error ? error.message : "Gagal memuat ide channel"); });
    return () => { active = false; };
  }, [apiToken, ideaChannelID]);

  useEffect(() => {
    if (!apiToken || !policyChannelID) { setAutomationPolicy(null); return; }
    let active = true;
    request<AutomationPolicy>("/v1/channels/" + policyChannelID + "/automation-policy")
      .then((policy) => { if (active) setAutomationPolicy(policy); })
      .catch((error) => { if (active) setNotice(error instanceof Error ? error.message : "Gagal memuat automation policy"); });
    return () => { active = false; };
  }, [apiToken, policyChannelID]);

  useEffect(() => {
    if (!apiToken || !policyChannelID) { setCadenceHistory([]); return; }
    let active = true;
    request<CadenceAdjustment[]>("/v1/channels/" + policyChannelID + "/automation/cadence/history?limit=10")
      .then((items) => { if (active) setCadenceHistory(items); })
      .catch((error) => { if (active) setNotice(error instanceof Error ? error.message : "Gagal memuat riwayat adaptive cadence"); });
    return () => { active = false; };
  }, [apiToken, policyChannelID]);

  async function saveAutomationPolicy(event: FormEvent) {
    event.preventDefault();
    if (!automationPolicy || !policyChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      const saved = await request<AutomationPolicy>("/v1/channels/" + policyChannelID + "/automation-policy", {
        method: "PUT", body: JSON.stringify({
          enabled: automationPolicy.enabled, auto_research: automationPolicy.auto_research,
          auto_generate: automationPolicy.auto_generate, auto_publish: automationPolicy.auto_publish,
          publish_privacy: automationPolicy.publish_privacy, max_daily_uploads: automationPolicy.max_daily_uploads,
          require_fact_check: automationPolicy.require_fact_check,
          allow_ai_generated_media: automationPolicy.allow_ai_generated_media
        })
      });
      setAutomationPolicy(saved);
      setNotice("Automation policy channel berhasil disimpan.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal menyimpan automation policy");
    } finally { setBusy(false); }
  }

  function submitToken(event: FormEvent) {
    event.preventDefault();
    const token = tokenInput.trim();
    if (!token) return;
    sessionStorage.setItem("api_token", token);
    setApiToken(token);
    setTokenInput("");
  }

  function logout() {
    sessionStorage.removeItem("api_token");
    setApiToken("");
    setStatus(null);
    setJobs([]);
    setChannels([]);
    setSchedules([]);
    setIdeas([]);
    setAnalyticsData(null);
    setVideoAnalyticsData(null);
    setAnalyticsHistory([]);
    setVideoLearningHistory([]);
  }

  async function loadJob(jobId: string) {
    setBusy(true);
    setNotice("");
    try {
      const detail = await request<JobDetail>("/v1/jobs/" + jobId);
      setJobDetail(detail);
      setJobContent(null);
      if (detail.status === "succeeded" && detail.input?.production_id) {
        try {
          const content = await request<Record<string, any>>("/v1/jobs/" + jobId + "/content");
          setJobContent(content);
        } catch {
          setJobContent(null);
        }
      }
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mengambil detail job");
    } finally {
      setBusy(false);
    }
  }

  async function loadJobContent(jobId: string) {
    setBusy(true);
    try {
      const content = await request<Record<string, any>>("/v1/jobs/" + jobId + "/content");
      setJobContent(content);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal memuat konten untuk review");
    } finally {
      setBusy(false);
    }
  }

  async function approveSelectedJob() {
    if (!jobDetail) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/jobs/" + jobDetail.id + "/approve", {
        method: "POST",
        body: JSON.stringify({ notes: "Human approval from platform dashboard" }),
      });
      const updated = await request<JobDetail>("/v1/jobs/" + jobDetail.id);
      setJobDetail(updated);
      setNotice("Konten disetujui. Upload tetap memerlukan tindakan terpisah.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Approval gagal");
    } finally {
      setBusy(false);
    }
  }

  async function publishSelectedJob() {
    if (!jobDetail) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/jobs/" + jobDetail.id + "/publish", {
        method: "POST",
        body: JSON.stringify({}),
      });
      const updated = await request<JobDetail>("/v1/jobs/" + jobDetail.id);
      setJobDetail(updated);
      await refresh();
      setNotice("Video berhasil dikirim ke YouTube dengan privacy PRIVATE.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Upload YouTube gagal");
    } finally {
      setBusy(false);
    }
  }

  async function downloadArtifact() {
    if (!jobDetail?.artifact_url) return;
    setBusy(true);
    try {
      const token = sessionStorage.getItem("api_token") ?? "";
      const response = await fetch(jobDetail.artifact_url, {
        headers: { Authorization: "Bearer " + token },
      });
      if (!response.ok) throw new Error("Video belum tersedia atau unduhan gagal");
      const blob = await response.blob();
      const url = window.URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = url;
      anchor.download = "youtube-short-" + jobDetail.id + ".mp4";
      anchor.click();
      window.URL.revokeObjectURL(url);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mengunduh video");
    } finally {
      setBusy(false);
    }
  }

  async function toggleOrchestrator() {
    if (!status) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/orchestrator", {
        method: "PUT",
        body: JSON.stringify({ enabled: !status.orchestrator_enabled }),
      });
      await refresh();
      setNotice("Status Master Orchestrator berhasil diperbarui.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mengubah status");
    } finally {
      setBusy(false);
    }
  }

  async function loadChannelStrategy() {
    if (!ideaChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      const strategy = await request<ChannelStrategy>("/v1/channels/" + ideaChannelID + "/strategy");
      setStrategyForm({
        objective: strategy.objective || "",
        audience: strategy.audience || "",
        contentPillars: (strategy.contentPillars || []).join("\n"),
        cadencePerWeek: String(strategy.cadencePerWeek || (strategy as any).cadence_per_week || 1),
        videosPerRun: String(strategy.videosPerRun || (strategy as any).videos_per_run || 1),
        defaultFormat: strategy.defaultFormat || (strategy as any).default_format || "explainer",
        defaultLength: strategy.defaultLength || (strategy as any).default_length || "short",
        primaryKpi: strategy.primaryKpi || (strategy as any).primary_kpi || "views",
        targetWindowDays: String(strategy.targetWindowDays || (strategy as any).target_window_days || 28),
      });
      setStrategyLoaded(true);
      setNotice("Strategi channel berhasil dimuat.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal memuat strategi channel");
    } finally {
      setBusy(false);
    }
  }

  async function saveChannelStrategy(event: FormEvent) {
    event.preventDefault();
    if (!ideaChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/channels/" + ideaChannelID + "/strategy", {
        method: "PUT",
        body: JSON.stringify({
          ...strategyForm,
          contentPillars: strategyForm.contentPillars.split("\n").map((item) => item.trim()).filter(Boolean),
          cadencePerWeek: Number(strategyForm.cadencePerWeek),
          videosPerRun: Number(strategyForm.videosPerRun),
          targetWindowDays: Number(strategyForm.targetWindowDays),
          status: "draft",
        }),
      });
      setStrategyLoaded(true);
      setNotice("Strategi disimpan sebagai draft. Operator otomatis belum dijalankan.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal menyimpan strategi channel");
    } finally {
      setBusy(false);
    }
  }
  async function submitIdea(event: FormEvent) {
    event.preventDefault();
    if (!ideaChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/channels/" + ideaChannelID + "/ideas", {
        method: "POST",
        body: JSON.stringify({ topic: ideaTopic.trim(), style: ideaStyle }),
      });
      setIdeaTopic("");
      setIdeas(await request<Idea[]>("/v1/channels/" + ideaChannelID + "/ideas"));
      setNotice("Ide konten disimpan pada workspace channel.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal menyimpan ide");
    } finally {
      setBusy(false);
    }
  }

  async function saveIdeaEdit(idea: Idea) {
    const topic = editingIdeaTopic.trim();
    if (!topic || topic.length > 200) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/channels/" + ideaChannelID + "/ideas/" + idea.id, {
        method: "PATCH",
        body: JSON.stringify({ topic }),
      });
      setIdeas(await request<Idea[]>("/v1/channels/" + ideaChannelID + "/ideas"));
      setEditingIdeaID("");
      setEditingIdeaTopic("");
      setNotice("Ide berhasil diperbarui.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal memperbarui ide");
    } finally {
      setBusy(false);
    }
  }
  async function generateIdea(idea: Idea) {
    if (!ideaChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/channels/" + ideaChannelID + "/ideas/" + idea.id + "/generate", {
        method: "POST",
        body: JSON.stringify({ length: ideaLength }),
      });
      await refresh();
      setIdeas(await request<Idea[]>("/v1/channels/" + ideaChannelID + "/ideas"));
      setNotice("Ide dikirim ke pipeline produksi. Pantau job pada daftar pekerjaan.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal memulai produksi dari ide");
    } finally {
      setBusy(false);
    }
  }

  async function loadChannelAnalytics(forceRefresh = false) {
    if (!analyticsChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      const query = forceRefresh ? "?refresh=1" : "";
      const data = await request<Record<string, unknown>>("/v1/channels/" + analyticsChannelID + "/analytics" + query);
      const history = await request<AnalyticsSnapshot[]>("/v1/channels/" + analyticsChannelID + "/analytics/history?limit=30");
      setAnalyticsData(data);
      setAnalyticsHistory(history);
      setNotice(forceRefresh ? "Analytics channel berhasil diperbarui dari engine." : "Analytics channel berhasil dimuat.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mengambil analytics channel");
    } finally {
      setBusy(false);
    }
  }

  async function loadVideoAnalytics() {
    if (!analyticsChannelID) return;
    setBusy(true);
    setNotice("");
    try {
      const data = await request<Record<string, unknown>>("/v1/channels/" + analyticsChannelID + "/analytics/videos");
      const history = await request<VideoLearningHistory[]>("/v1/channels/" + analyticsChannelID + "/analytics/videos/history?limit=30");
      setVideoAnalyticsData(data);
      setVideoLearningHistory(history);
      setNotice("Performa video dan status autonomous learning berhasil dimuat.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mengambil performa video");
    } finally {
      setBusy(false);
    }
  }

  async function submitChannel(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setNotice("");
    try {
      await request<Channel>("/v1/channels", {
        method: "POST",
        body: JSON.stringify({
          name: channelName,
          youtube_channel_id: channelId,
          niche: channelNiche,
          language: "id",
          timezone: "Asia/Jakarta",
          status: "draft",
        }),
      });
      setChannelName("");
      setChannelId("");
      setChannelNiche("");
      await refresh();
      setNotice("Channel berhasil didaftarkan sebagai draft.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mendaftarkan channel");
    } finally {
      setBusy(false);
    }
  }

  async function connectYouTube(channel: Channel) {
    setBusy(true);
    setNotice("");
    try {
      const result = await request<{ authorization_url: string }>("/v1/channels/" + channel.id + "/oauth/start", { method: "POST" });
      window.location.assign(result.authorization_url);
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal memulai OAuth YouTube");
      setBusy(false);
    }
  }

  async function provisionChannel(channel: Channel) {
    setBusy(true);
    setNotice("");
    try {
      await request<Channel>("/v1/channels/" + channel.id + "/provision", { method: "POST" });
      await refresh();
      setNotice("Workspace engine berhasil disiapkan untuk " + channel.name + ".");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal menyiapkan workspace engine");
    } finally {
      setBusy(false);
    }
  }

  async function changeChannelStatus(channel: Channel) {
    const nextStatus = channel.status === "active" ? "paused" : "active";
    setBusy(true);
    setNotice("");
    try {
      await request<Channel>("/v1/channels/" + channel.id, {
        method: "PUT",
        body: JSON.stringify({ ...channel, status: nextStatus }),
      });
      await refresh();
      setNotice("Status channel diubah menjadi " + nextStatus + ".");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal mengubah status channel");
    } finally {
      setBusy(false);
    }
  }

  async function submitSchedule(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setNotice("");
    try {
      await request<Schedule>("/v1/schedules", {
        method: "POST",
        body: JSON.stringify({
          channel_id: scheduleChannelID,
          interval_minutes: Number(scheduleHours) * 60,
          enabled: true,
          input: { topic: scheduleTopic.trim() },
        }),
      });
      setScheduleTopic("");
      await refresh();
      setNotice("Jadwal produksi tersimpan. Worker hanya menjalankan jadwal saat Master Orchestrator ON.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal membuat jadwal");
    } finally {
      setBusy(false);
    }
  }

  async function toggleSchedule(schedule: Schedule) {
    setBusy(true);
    setNotice("");
    try {
      await request<Schedule>("/v1/schedules/" + schedule.id, {
        method: "PUT",
        body: JSON.stringify({
          interval_minutes: schedule.interval_minutes,
          enabled: !schedule.enabled,
          input: schedule.input,
        }),
      });
      await refresh();
      setNotice("Status jadwal diperbarui.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal memperbarui jadwal");
    } finally {
      setBusy(false);
    }
  }

  async function deleteSchedule(schedule: Schedule) {
    if (!window.confirm("Hapus jadwal " + schedule.channel_name + "?")) return;
    setBusy(true);
    setNotice("");
    try {
      await request<void>("/v1/schedules/" + schedule.id, { method: "DELETE" });
      await refresh();
      setNotice("Jadwal dihapus.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal menghapus jadwal");
    } finally {
      setBusy(false);
    }
  }

  async function submitJob(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setNotice("");
    try {
      await request("/v1/jobs", {
        method: "POST",
        body: JSON.stringify({ kind, channel_id: kind === "production" ? selectedChannelID : undefined, input: { topic } }),
      });
      setTopic("");
      await refresh();
      setNotice("Job produksi Shorts dikirim ke workspace channel.");
    } catch (error) {
      setNotice(error instanceof Error ? error.message : "Gagal membuat job");
    } finally {
      setBusy(false);
    }
  }

  const jobChannelID = String(jobDetail?.input?.channel_id ?? "");
  const jobChannel = channels.find((channel) => channel.id === jobChannelID);
  const platformApproved = jobDetail?.input?.platform_approved === true;
  const alreadyPublished = jobDetail?.input?.published === true;
  const publishState = String(jobDetail?.input?.publish_state ?? "");

  const latestAnalytics = analyticsHistory[0];
  const previousAnalytics = analyticsHistory[1];
  const analyticsMetrics = latestAnalytics ? [
    { label: "Total views", value: formatMetric(latestAnalytics.channel_views), change: analyticsChange(latestAnalytics.channel_views, previousAnalytics?.channel_views) },
    { label: "Subscribers", value: latestAnalytics.subscribers_hidden ? "Hidden" : formatMetric(latestAnalytics.subscribers), change: latestAnalytics.subscribers_hidden ? null : analyticsChange(latestAnalytics.subscribers, previousAnalytics?.subscribers) },
    { label: "Video count", value: formatMetric(latestAnalytics.video_count), change: analyticsChange(latestAnalytics.video_count, previousAnalytics?.video_count) },
    { label: "Views 28 hari", value: latestAnalytics.recent_available ? formatMetric(latestAnalytics.recent_views) : "N/A", change: latestAnalytics.recent_available ? analyticsChange(latestAnalytics.recent_views, previousAnalytics?.recent_views) : null },
  ] : [];
  const renderMetricChange = (change: number | null) => change == null ? "Belum ada pembanding" : (change > 0 ? "+" : "") + formatMetric(change) + " vs snapshot sebelumnya";

  return (
    <main className="shell">
      <header className="topbar">
        <div className="brand-mark">YS</div>
        <div><strong>YouTube Short Agents</strong><span>AI content operations platform</span></div>
        {apiToken && <button className="refresh" onClick={logout}>Keluar</button>}
        <div className="stage">TAHAP 3 · INTEGRATION</div>
      </header>

      <section className="intro">
        <p className="eyebrow">CONTROL CENTER</p>
        <h1>Studio produksi konten<br /><em>berbasis orchestrator.</em></h1>
        <p className="muted">Kelola fondasi sistem, kontrol Master Orchestrator, dan pantau antrean pekerjaan dari satu dashboard.</p>
      </section>

      {!apiToken ? (
        <section className="grid lower">
          <article className="panel">
            <p className="eyebrow">SECURE SESSION</p><h2>Autentikasi Control API</h2>
            <p className="muted">Masukkan API_AUTH_TOKEN dari file .env. Token hanya disimpan selama sesi tab browser.</p>
            <form onSubmit={submitToken}>
              <label>API bearer token
                <input type="password" autoComplete="current-password" value={tokenInput} onChange={(e) => setTokenInput(e.target.value)} placeholder="Masukkan token API" required />
              </label>
              <button className="primary" type="submit" disabled={!tokenInput.trim()}>Hubungkan</button>
            </form>
          </article>
        </section>
      ) : <>
      <section className="grid">
        <article className="panel orchestrator-panel">
          <div className="panel-heading"><div><p className="eyebrow">MASTER CONTROL</p><h2>Orchestrator</h2></div>
            <span className={status?.orchestrator_enabled ? "pill online" : "pill offline"}>{status?.orchestrator_enabled ? "AKTIF" : "NONAKTIF"}</span>
          </div>
          <p className="muted">Saklar global untuk dispatch produksi, jadwal, resume, dan upload YouTube baru. Saat OFF, tindakan baru diblokir.</p>
          <button className={status?.orchestrator_enabled ? "toggle active" : "toggle"} onClick={toggleOrchestrator} disabled={!status || busy}>
            {status?.orchestrator_enabled ? "Matikan Orchestrator" : "Aktifkan Orchestrator"}
          </button>
          <small className="hint">Semua dispatch melalui Go Control Plane; scheduler internal engine tetap dikunci.</small>
        </article>

        <article className="panel">
          <p className="eyebrow">SYSTEM HEALTH</p><h2>Status layanan</h2>
          <div className="health-row"><span>Go Control API</span><b className={status?.api === "ok" ? "good" : "bad"}>{status?.api ?? "Memeriksa…"}</b></div>
          <div className="health-row"><span>PostgreSQL</span><b className={status?.database === "ok" ? "good" : "bad"}>{status?.database ?? "Memeriksa…"}</b></div>
          <div className="health-row"><span>Python runtime</span><b className="neutral">{status?.execution_service ?? "Memeriksa…"}</b></div>
          <div className="health-row"><span>Redis queue</span><b className="neutral">{status?.queue ?? "Memeriksa…"}</b></div>
        </article>
      </section>

      <section className="grid lower">
        <article className="panel">
          <p className="eyebrow">MANUAL DISPATCH</p><h2>Ajukan pekerjaan</h2>
          <p className="muted">Satu job produksi menjalankan pipeline konten melalui engine channel: strategy, script, thumbnail, SEO, dan rendering.</p>
          <form onSubmit={submitJob}>
            <label>Jenis pekerjaan
              <select value={kind} onChange={(e) => setKind(e.target.value)}>
                <option value="production">Pipeline produksi Shorts end-to-end</option>
              </select>
            </label>
            <label>Topik / konteks
              <input value={topic} onChange={(e) => setTopic(e.target.value)} placeholder="Contoh: fakta sains luar angkasa" required />
            </label>
            {kind === "production" && <label>Channel produksi
              <select value={selectedChannelID} onChange={(e) => setSelectedChannelID(e.target.value)} required>
                <option value="">Pilih channel aktif</option>
                {channels.filter((channel) => channel.status === "active" && channel.engine_workspace_status === "ready").map((channel) => <option key={channel.id} value={channel.id}>{channel.name}</option>)}
              </select>
              <small className="hint">Hanya channel aktif dengan workspace engine siap yang dapat dipilih.</small>
            </label>}
            <button className="primary" type="submit" disabled={busy || !status?.orchestrator_enabled || (kind === "production" && !channels.some((channel) => channel.id === selectedChannelID && channel.status === "active" && channel.engine_workspace_status === "ready"))}>Kirim job</button>
            {!status?.orchestrator_enabled && <small className="hint">Aktifkan Master Orchestrator terlebih dahulu.</small>}
          </form>
        </article>

        <article className="panel jobs-panel">
          <div className="panel-heading"><div><p className="eyebrow">JOB HISTORY</p><h2>Pekerjaan terbaru</h2></div><button className="refresh" onClick={() => void refresh()}>Muat ulang</button></div>
          {jobs.length === 0 ? <div className="empty">Belum ada job yang tercatat.</div> :
            <div className="job-list">{jobs.map((job) => <div className="job" key={job.id}>
              <div><strong>{job.kind}</strong><small>{new Date(job.created_at).toLocaleString("id-ID")}</small></div>
              <div><span className="pill queued">{job.status}</span><button className="refresh" onClick={() => void loadJob(job.id)} disabled={busy}>Detail</button></div>
            </div>)}</div>}
          {jobDetail && <div className="detail-panel">
            <div className="panel-heading"><strong>Detail job</strong><button className="refresh" onClick={() => setJobDetail(null)}>Tutup</button></div>
            <small>{jobDetail.id}</small>
            <p className="muted">{jobDetail.title || jobDetail.kind} · {jobDetail.engine_status || jobDetail.status}</p>
            {jobDetail.stage && <div className="health-row"><span>Stage</span><b>{jobDetail.stage}</b></div>}
            {typeof jobDetail.progress === "number" && <><div className="health-row"><span>Progress</span><b>{jobDetail.progress}%</b></div><progress max="100" value={jobDetail.progress} /></>}
            {jobDetail.error && <p className="notice">{jobDetail.error}</p>}
            {jobDetail.engine_sync_error && <p className="hint">{jobDetail.engine_sync_error}</p>}
            {jobDetail.artifact_available && <button className="primary" onClick={() => void downloadArtifact()} disabled={busy}>Unduh MP4</button>}
            {jobDetail.status === "succeeded" && Boolean(jobDetail.input?.production_id) && <button className="refresh" onClick={() => void loadJobContent(jobDetail.id)} disabled={busy}>Muat konten untuk review</button>}
            {jobContent && <div className="review-panel">
              <div className="health-row"><span>Review engine</span><b>{jobContent.review_status || "needs_review"}</b></div>
              <h3>{jobContent.editorData?.title || jobContent.strategy?.topic || jobDetail.title || "Konten produksi"}</h3>
              {jobContent.editorData?.description && <p className="muted">{jobContent.editorData.description}</p>}
              <details>
                <summary>Lihat naskah dan metadata konten</summary>
                <pre className="review-json">{JSON.stringify({ editorData: jobContent.editorData, qualityChecks: jobContent.qualityChecks, assets: jobContent.assets }, null, 2)}</pre>
              </details>
            </div>}
            {jobDetail.status === "succeeded" && Boolean(jobDetail.input?.production_id) && !platformApproved && <button className="primary" onClick={() => void approveSelectedJob()} disabled={busy}>Setujui konten</button>}
            {platformApproved && !alreadyPublished && publishState !== "publishing" && publishState !== "reconciliation_required" && <button className="primary" onClick={() => void publishSelectedJob()} disabled={busy || !jobChannel || jobChannel.status !== "active" || !jobChannel.youtube_channel_id || !status?.orchestrator_enabled}>Upload ke YouTube (PRIVATE)</button>}
            {publishState === "publishing" && <p className="notice">Upload sedang diproses. Jangan kirim permintaan upload ulang.</p>}
            {publishState === "reconciliation_required" && <p className="notice">Status upload tidak pasti. Periksa YouTube Studio secara manual sebelum tindakan lanjutan; retry diblokir untuk mencegah video duplikat.</p>}
            {platformApproved && !alreadyPublished && publishState !== "publishing" && publishState !== "reconciliation_required" && (!jobChannel || jobChannel.status !== "active" || !jobChannel.youtube_channel_id) && <small className="hint">Aktifkan channel dan hubungkan akun YouTube sebelum upload.</small>}
            {alreadyPublished && <div className="health-row"><span>Upload</span><b className="good">PUBLISHED · PRIVATE</b></div>}
          </div>}
        </article>
      </section>

      <section className="grid lower">
        <article className="panel">
      <section className="grid lower">
        <article className="panel">
          <p className="eyebrow">CONTENT IDEAS</p><h2>Bank ide channel</h2>
          <p className="muted">Ide tersimpan di workspace channel masing-masing. Produksi dari ide tetap melewati gerbang Master Orchestrator.</p>
          <form onSubmit={submitIdea}>
            <label>Channel
              <select value={ideaChannelID} onChange={(e) => { setIdeaChannelID(e.target.value); setStrategyLoaded(false); }} required>
                <option value="">Pilih workspace channel</option>
                {channels.filter((channel) => channel.engine_workspace_status === "ready" && channel.status !== "archived").map((channel) => <option key={channel.id} value={channel.id}>{channel.name}</option>)}
              </select>
            </label>
            <label>Ide / topik konten
              <input value={ideaTopic} onChange={(e) => setIdeaTopic(e.target.value)} maxLength={200} placeholder="Contoh: Mengapa laut terlihat biru?" required />
            </label>
            <label>Gaya konten
              <select value={ideaStyle} onChange={(e) => setIdeaStyle(e.target.value)}>
                <option value="explainer">Explainer</option><option value="tutorial">Tutorial</option><option value="list">List</option><option value="review">Review</option><option value="story">Story</option>
              </select>
            </label>            <label>Panjang video
              <select value={ideaLength} onChange={(e) => setIdeaLength(e.target.value)}>
                <option value="short">Shorts · 1–3 menit</option>
              </select>
            </label>
            <button className="primary" type="submit" disabled={busy || !ideaChannelID || !ideaTopic.trim()}>Simpan ide</button>
          </form>
        </article>
        <article className="panel">
          <div className="panel-heading"><div><p className="eyebrow">IDEA BACKLOG</p><h2>Ide tersimpan</h2></div><span className="pill queued">{ideas.length} ide</span></div>
          {ideas.length === 0 ? <div className="empty">Belum ada ide pada workspace ini.</div> :
            <div className="job-list">{ideas.map((idea) => <div className="job" key={idea.id}>
              <div className="idea-entry">
                {editingIdeaID === idea.id ? <>
                  <input value={editingIdeaTopic} maxLength={200} onChange={(e) => setEditingIdeaTopic(e.target.value)} aria-label="Edit topik ide" />
                  <button className="refresh" onClick={() => void saveIdeaEdit(idea)} disabled={busy || !editingIdeaTopic.trim()}>Simpan</button>
                  <button className="refresh" onClick={() => setEditingIdeaID("")} disabled={busy}>Batal</button>
                </> : <>
                  <strong>{idea.topic}</strong><small>{idea.style || "Gaya belum diatur"} · {idea.status || "idea"}</small>
                  <button className="refresh" onClick={() => { setEditingIdeaID(idea.id); setEditingIdeaTopic(idea.topic); }} disabled={busy}>Edit topik</button>
                </>}
              </div>
              <button className="refresh" onClick={() => void generateIdea(idea)} disabled={busy || !status?.orchestrator_enabled || !channels.some((channel) => channel.id === ideaChannelID && channel.status === "active" && channel.engine_workspace_status === "ready")}>Buat video</button>
            </div>)}</div>}
          {!status?.orchestrator_enabled && <small className="hint">Master Orchestrator OFF: ide dapat dilihat, tetapi produksi diblokir.</small>}
        </article>
      </section>

      <section className="grid lower">
        <article className="panel">
          <p className="eyebrow">CHANNEL STRATEGY</p><h2>Strategi channel</h2>
          <p className="muted">Atur tujuan, audiens, pilar konten, dan target. Disimpan sebagai draft; tidak menyalakan autonomous operator.</p>
          <div className="row-actions"><button className="refresh" onClick={() => void loadChannelStrategy()} disabled={busy || !ideaChannelID}>Muat strategi channel terpilih</button></div>
          <form onSubmit={saveChannelStrategy}>
            <label>Objective
              <textarea rows={2} value={strategyForm.objective} onChange={(e) => setStrategyForm({ ...strategyForm, objective: e.target.value })} maxLength={1000} required />
            </label>
            <label>Target audience
              <input value={strategyForm.audience} onChange={(e) => setStrategyForm({ ...strategyForm, audience: e.target.value })} maxLength={500} required />
            </label>
            <label>Content pillars (satu per baris)
              <textarea rows={3} value={strategyForm.contentPillars} onChange={(e) => setStrategyForm({ ...strategyForm, contentPillars: e.target.value })} placeholder={"Edukasi sains\nFakta unik\nEksperimen"} required />
            </label>
            <label>Format default
              <select value={strategyForm.defaultFormat} onChange={(e) => setStrategyForm({ ...strategyForm, defaultFormat: e.target.value })}><option value="explainer">Explainer</option><option value="tutorial">Tutorial</option><option value="list">List</option><option value="review">Review</option><option value="story">Story</option></select>
            </label>
            <label>Default length
              <select value={strategyForm.defaultLength} onChange={(e) => setStrategyForm({ ...strategyForm, defaultLength: e.target.value })}><option value="short">Shorts · 1–3 menit</option></select>
            </label>
            <label>Primary KPI
              <select value={strategyForm.primaryKpi} onChange={(e) => setStrategyForm({ ...strategyForm, primaryKpi: e.target.value })}><option value="views">Views</option><option value="watch_hours">Watch hours</option><option value="subscribers">Subscribers</option><option value="engagement">Engagement</option><option value="revenue">Revenue</option></select>
            </label>
            <div className="grid"><label>Videos per week<input type="number" min="1" max="7" value={strategyForm.cadencePerWeek} onChange={(e) => setStrategyForm({ ...strategyForm, cadencePerWeek: e.target.value })} /></label><label>Videos per run<input type="number" min="1" max="5" value={strategyForm.videosPerRun} onChange={(e) => setStrategyForm({ ...strategyForm, videosPerRun: e.target.value })} /></label></div>
            <label>Target window (days)<input type="number" min="7" max="365" value={strategyForm.targetWindowDays} onChange={(e) => setStrategyForm({ ...strategyForm, targetWindowDays: e.target.value })} /></label>
            <button className="primary" type="submit" disabled={busy || !ideaChannelID || !strategyLoaded || !strategyForm.objective.trim() || !strategyForm.audience.trim()}>Simpan strategi sebagai draft</button>
          </form>
          {strategyLoaded && <small className="hint">Strategi termuat untuk channel yang sedang dipilih pada Bank Ide.</small>}
        </article>
      </section>
          <p className="eyebrow">AUTOMATION SCHEDULE</p><h2>Jadwalkan produksi</h2>
          <p className="muted">Buat produksi berulang. Jika auto-research aktif pada channel, topik akan dipilih otomatis; jika tidak, isi topik. Interval minimum 2 jam.</p>
          <form onSubmit={submitSchedule}>
            <label>Channel
              <select value={scheduleChannelID} onChange={(e) => setScheduleChannelID(e.target.value)} required>
                <option value="">Pilih channel</option>
                {channels.filter((channel) => channel.status === "active" && channel.engine_workspace_status === "ready").map((channel) => <option key={channel.id} value={channel.id}>{channel.name}</option>)}
              </select>
            </label>
            <label>Topik produksi
              <input value={scheduleTopic} onChange={(e) => setScheduleTopic(e.target.value)} placeholder="Kosongkan untuk auto-research dan pemilihan topik AI" />
            </label>
            <label>Interval (jam)
              <input type="number" min="2" max="720" step="1" value={scheduleHours} onChange={(e) => setScheduleHours(e.target.value)} required />
            </label>
            <button className="primary" type="submit" disabled={busy || !status?.orchestrator_enabled || !scheduleChannelID || Number(scheduleHours) < 2 || Number(scheduleHours) > 720}>Simpan jadwal aktif</button>
            {!status?.orchestrator_enabled && <small className="hint">Master Orchestrator OFF: jadwal tidak akan dieksekusi.</small>}
          </form>
        </article>
        <article className="panel">
          <div className="panel-heading"><div><p className="eyebrow">SCHEDULE CONTROL</p><h2>Jadwal channel</h2></div><span className="pill queued">{schedules.length} jadwal</span></div>
          {schedules.length === 0 ? <div className="empty">Belum ada jadwal produksi.</div> :
            <div className="job-list">{schedules.map((schedule) => <div className="job" key={schedule.id}>
              <div><strong>{schedule.channel_name}</strong><small>{schedule.input.topic || "Topik belum tersedia"} · setiap {Math.floor(schedule.interval_minutes / 60)} jam</small><small>Berikutnya: {new Date(schedule.next_run_at).toLocaleString("id-ID")}</small>{schedule.last_run_at && <small>Terakhir: {new Date(schedule.last_run_at).toLocaleString("id-ID")}</small>}{schedule.last_error && <small className="bad">{schedule.last_error}</small>}</div>
              <div><span className={schedule.enabled ? "pill online" : "pill offline"}>{schedule.enabled ? "AKTIF" : "PAUSE"}</span><button className="refresh" onClick={() => void toggleSchedule(schedule)} disabled={busy}>{schedule.enabled ? "Pause" : "Aktifkan"}</button><button className="refresh" onClick={() => void deleteSchedule(schedule)} disabled={busy}>Hapus</button></div>
            </div>)}</div>}
          <small className="hint">Jadwal berjalan hanya ketika Master Orchestrator ON, channel aktif, dan workspace engine siap.</small>
        </article>
      </section>

      <section className="grid lower">
        <article className="panel">
          <p className="eyebrow">AUTONOMOUS OPERATIONS</p><h2>Automation policy per channel</h2>
          <p className="muted">Aktifkan siklus otomatis. Publikasi default private; fact-check tetap menjadi quality gate.</p>
          <label>Channel
            <select value={policyChannelID} onChange={(e) => setPolicyChannelID(e.target.value)}>
              <option value="">Pilih channel</option>
              {channels.map((channel) => <option key={channel.id} value={channel.id}>{channel.name}</option>)}
            </select>
          </label>
          {automationPolicy && <form onSubmit={saveAutomationPolicy}>
            <label className="check"><input type="checkbox" checked={automationPolicy.enabled} onChange={(e) => setAutomationPolicy({ ...automationPolicy, enabled: e.target.checked })} /> Aktifkan autonomous workflow</label>
            <label className="check"><input type="checkbox" checked={automationPolicy.auto_research} onChange={(e) => setAutomationPolicy({ ...automationPolicy, auto_research: e.target.checked })} /> Research otomatis</label>
            <label className="check"><input type="checkbox" checked={automationPolicy.auto_generate} onChange={(e) => setAutomationPolicy({ ...automationPolicy, auto_generate: e.target.checked })} /> Produksi otomatis</label>
            <label className="check"><input type="checkbox" checked={automationPolicy.auto_publish} onChange={(e) => setAutomationPolicy({ ...automationPolicy, auto_publish: e.target.checked })} /> Publishing otomatis</label>
            <label>Privasi publikasi
              <select value={automationPolicy.publish_privacy} onChange={(e) => setAutomationPolicy({ ...automationPolicy, publish_privacy: e.target.value as AutomationPolicy["publish_privacy"] })}>
                <option value="private">Private</option><option value="unlisted">Unlisted</option><option value="public">Public</option>
              </select>
            </label>
            <label>Batas upload per hari
              <input type="number" min="1" max="20" value={automationPolicy.max_daily_uploads} onChange={(e) => setAutomationPolicy({ ...automationPolicy, max_daily_uploads: Number(e.target.value) })} />
            </label>
            <label className="check"><input type="checkbox" checked={automationPolicy.require_fact_check} onChange={(e) => setAutomationPolicy({ ...automationPolicy, require_fact_check: e.target.checked })} /> Wajib fact-check sebelum publish</label>
            <label className="check"><input type="checkbox" checked={automationPolicy.allow_ai_generated_media} onChange={(e) => setAutomationPolicy({ ...automationPolicy, allow_ai_generated_media: e.target.checked })} /> Izinkan aset AI-generated jika provider dan model tercatat (persetujuan terms dilakukan saat konfigurasi)</label>
            <button className="primary" type="submit" disabled={busy}>Simpan automation policy</button>
          </form>}
          {policyChannelID && <div className="analytics-chart">
            <strong>Adaptive production cadence</strong>
            <p className="muted">Interval jadwal dapat berubah otomatis +/-30 menit berdasarkan median performance score dari minimal 3 video yang sama pada dua reporting window setara. Batas interval 2 jam–30 hari; Master OFF menghentikan penyesuaian.</p>
            <p className="muted">Autonomous strategy learning aktif bersama auto_generate: hanya rekomendasi high-confidence dengan minimal 4 video per grup pembanding yang dipakai pada future plans. Rekomendasi tanpa bukti cukup tetap pending.</p>
            {cadenceHistory.length === 0
              ? <div className="empty">Belum ada penyesuaian. Sistem menunggu dua reporting window dengan minimal 3 video yang cocok.</div>
              : <div className="job-list">{cadenceHistory.slice(0, 5).map((item) => <div className="job" key={item.id}>
                  <div><strong>{item.previous_interval_minutes} → {item.new_interval_minutes} menit</strong><small>{item.previous_reporting_start}–{item.previous_reporting_end} dibanding {item.current_reporting_start}–{item.current_reporting_end}</small></div>
                  <span className="neutral">{item.sample_count} video · median {item.previous_median_score.toFixed(1)} → {item.current_median_score.toFixed(1)}</span>
                </div>)}</div>}
          </div>}
          {!policyChannelID && <div className="empty">Pilih channel untuk mengatur otomatisasi.</div>}
        </article>
      </section>

      <section className="grid lower">
        <article className="panel">
          <p className="eyebrow">CHANNEL REGISTRY</p><h2>Daftarkan channel</h2>
          <p className="muted">Simpan identitas, niche, workspace terisolasi, dan koneksi YouTube per channel.</p>
          <form onSubmit={submitChannel}>
            <label>Nama channel
              <input value={channelName} onChange={(e) => setChannelName(e.target.value)} placeholder="Contoh: Sains Singkat" required />
            </label>
            <label>YouTube Channel ID <span className="hint">(opsional)</span>
              <input value={channelId} onChange={(e) => setChannelId(e.target.value)} placeholder="UC..." />
            </label>
            <label>Niche
              <input value={channelNiche} onChange={(e) => setChannelNiche(e.target.value)} placeholder="Contoh: edukasi sains" />
            </label>
            <button className="primary" type="submit" disabled={busy || !channelName.trim()}>Simpan channel</button>
          </form>
        </article>
        <article className="panel">
          <div className="panel-heading"><div><p className="eyebrow">CHANNEL PORTFOLIO</p><h2>Channel terdaftar</h2></div><span className="pill queued">{channels.length} channel</span></div>
          {channels.length === 0 ? <div className="empty">Belum ada channel terdaftar.</div> :
            <div className="job-list">{channels.map((channel) => <div className="job" key={channel.id}>
              <div><strong>{channel.name}</strong><small>{channel.niche || "Niche belum diatur"} · {channel.timezone}</small><small>{channel.youtube_channel_id ? "YouTube terhubung · " + channel.youtube_channel_id : "YouTube belum dikoneksikan"}</small><small>Engine workspace: {channel.engine_workspace_status}</small></div>
              <div><span className="pill queued">{channel.status}</span>{channel.engine_workspace_status !== "ready" && <button className="refresh" onClick={() => void provisionChannel(channel)} disabled={busy}>Siapkan engine</button>}{channel.engine_workspace_status === "ready" && !channel.youtube_channel_id && <button className="refresh" onClick={() => void connectYouTube(channel)} disabled={busy}>Connect YouTube</button>}{channel.status !== "archived" && <button className="refresh" onClick={() => void changeChannelStatus(channel)} disabled={busy}>{channel.status === "active" ? "Pause" : "Aktifkan"}</button>}</div>
            </div>)}</div>}
        </article>
      </section>

      <section className="grid lower">
        <article className="panel">
          <p className="eyebrow">CHANNEL ANALYTICS</p><h2>Performa YouTube</h2>
          <p className="muted">Ambil data analytics langsung melalui workspace channel yang terhubung. Permintaan refresh dapat memicu pengambilan data terbaru dari YouTube.</p>
          <label>Channel
            <select value={analyticsChannelID} onChange={(e) => { setAnalyticsChannelID(e.target.value); setAnalyticsData(null); setVideoAnalyticsData(null); setAnalyticsHistory([]); setVideoLearningHistory([]); }}>
              <option value="">Pilih channel terhubung</option>
              {channels.filter((channel) => Boolean(channel.youtube_channel_id) && channel.engine_workspace_status === "ready").map((channel) => <option key={channel.id} value={channel.id}>{channel.name}</option>)}
            </select>
          </label>
          <div className="row-actions">
            <button className="refresh" onClick={() => void loadChannelAnalytics(false)} disabled={busy || !analyticsChannelID}>Muat data</button>
            <button className="primary" onClick={() => void loadChannelAnalytics(true)} disabled={busy || !analyticsChannelID}>Refresh dari YouTube</button>
            <button className="refresh" onClick={() => void loadVideoAnalytics()} disabled={busy || !analyticsChannelID}>Muat performa video</button>
          </div>
        </article>
        <article className="panel">
          <div className="panel-heading"><div><p className="eyebrow">ANALYTICS SNAPSHOT</p><h2>Data channel</h2></div></div>
          {!analyticsData ? <div className="empty">Pilih channel lalu muat analytics.</div> :
            <pre className="review-json">{JSON.stringify(analyticsData, null, 2)}</pre>}
          <div className="panel-heading"><div><p className="eyebrow">VIDEO PERFORMANCE</p><h2>Performa konten</h2></div></div>
          {!videoAnalyticsData ? <div className="empty">Muat performa video untuk melihat top performers dan insight dari workspace channel.</div> :
            <pre className="review-json">{JSON.stringify(videoAnalyticsData, null, 2)}</pre>}
          <div className="panel-heading"><div><p className="eyebrow">AUTONOMOUS LEARNING</p><h2>Status analisis per video</h2></div><span className="pill queued">{videoLearningHistory.length} video</span></div>
          {videoLearningHistory.length === 0 ? <div className="empty">Belum ada snapshot learning. Collector akan memproses video nyata yang tersedia dari YouTube Analytics.</div> :
            <div className="job-list">{videoLearningHistory.map((video) => <div className="job" key={video.id}>
              <div>
                <strong>{video.title || video.video_id}</strong>
                <small>{video.reporting_start} – {video.reporting_end} · Views: {video.views ?? "—"} · Score: {video.performance_score == null ? "—" : video.performance_score.toFixed(1)}</small>
                <small>Learning: {video.learning_status} · Attempts: {video.learning_attempts}{video.learning_last_attempt_at ? " · " + new Date(video.learning_last_attempt_at).toLocaleString() : ""}</small>
                {video.learning_last_error && <small className="error-text">{video.learning_last_error}</small>}
              </div>
              <span className={"pill " + (video.learning_status === "completed" ? "success" : video.learning_status === "failed" ? "danger" : "queued")}>{video.learning_status}</span>
            </div>)}</div>}
          {latestAnalytics && <>
            <div className="analytics-kpis">{analyticsMetrics.map((metric) => <div className="analytics-kpi" key={metric.label}>
              <span>{metric.label}</span><strong>{metric.value}</strong><small>{renderMetricChange(metric.change)}</small>
            </div>)}</div>
            <div className="analytics-trends">
              <AnalyticsTrend title="Tren total views" snapshots={analyticsHistory} metric="channel_views" />
              {!latestAnalytics.subscribers_hidden && <AnalyticsTrend title="Tren subscribers" snapshots={analyticsHistory} metric="subscribers" />}
              {latestAnalytics.recent_available && <AnalyticsTrend title="Tren views 28 hari" snapshots={analyticsHistory} metric="recent_views" />}
            </div>
          </>}
          <div className="panel-heading"><div><p className="eyebrow">SNAPSHOT HISTORY</p><h2>Riwayat 30 pengambilan</h2></div><span className="pill queued">{analyticsHistory.length} snapshot</span></div>
          {analyticsHistory.length === 0 ? <div className="empty">Belum ada snapshot tersimpan.</div> :
            <div className="job-list">{analyticsHistory.map((snapshot) => <div className="job" key={snapshot.id}>
              <div><strong>{new Date(snapshot.captured_at).toLocaleString()}</strong><small>Views: {snapshot.channel_views ?? "—"} · Subscribers: {snapshot.subscribers_hidden ? "hidden" : snapshot.subscribers ?? "—"} · Videos: {snapshot.video_count ?? "—"}</small><small>Recent 28d: {snapshot.recent_available ? (snapshot.recent_views ?? 0) + " views · " + (snapshot.watch_hours ?? 0) + " watch hours · net " + (snapshot.net_subscribers ?? 0) + " subscribers" : snapshot.recent_reason || "Analytics API unavailable"}</small></div>
            </div>)}</div>}
          <small className="hint">Data bergantung pada izin YouTube Analytics API dan ketersediaan data pada channel.</small>
        </article>
      </section>



      </>}
      {notice && <div className="notice" role="status">{notice}</div>}
      <footer><span>YOUTUBE SHORT AGENTS</span><span>Fondasi platform · Belum untuk produksi publik</span></footer>
    </main>
  );
}
