import { Events } from "@wailsio/runtime";
import { TimerService } from "../bindings/github.com/ratul-sardar/Pomodoro-desktop-app";

const RING_CIRCUMFERENCE = 2 * Math.PI * 156;

const MODE_INFO = {
    focus: {
        label: "Focus session",
        short: "Focus",
    },
    "short-break": {
        label: "Short break",
        short: "Short break",
    },
    "long-break": {
        label: "Long break",
        short: "Long break",
    },
};

const QUOTES = {
    focus: [
        "Protect this time. The rest can wait.",
        "One task. One timer. Full attention.",
        "Deep work is built one session at a time.",
        "The quieter the mind, the sharper the work.",
    ],
    "short-break": [
        "Stand up. Look away. Breathe.",
        "A short reset protects the next session.",
        "Let your attention wander for a minute.",
        "Loosen your shoulders. You are doing fine.",
    ],
    "long-break": [
        "Step away properly. You earned it.",
        "Rest is part of the work, not a pause from it.",
        "Refill before the next round.",
        "A clear head is the best tool you have.",
    ],
};

const DEFAULT_SETTINGS = {
    focusMinutes: 25,
    shortBreakMinutes: 5,
    longBreakMinutes: 15,
    longBreakInterval: 4,
    autoStartBreaks: false,
    autoStartFocus: false,
    soundEnabled: true,
    notificationsEnabled: true,
    theme: "dark",
};

const PLAY_ICON = '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="M8 5.6c0-.8.9-1.3 1.6-.9l9 6.4c.6.4.6 1.4 0 1.8l-9 6.4c-.7.4-1.6-.1-1.6-.9V5.6Z"/></svg>';
const PAUSE_ICON = '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><rect x="7" y="5" width="3.6" height="14" rx="1.2"/><rect x="13.4" y="5" width="3.6" height="14" rx="1.2"/></svg>';

const $ = (id) => document.getElementById(id);

const els = {
    root: document.documentElement,
    body: document.body,
    themeToggle: $("theme-toggle"),
    settingsToggle: $("settings-toggle"),
    modeTabs: Array.from(document.querySelectorAll(".mode-tab")),
    dial: $("dial"),
    dialProgress: $("dial-progress"),
    phaseLabel: $("phase-label"),
    timeDisplay: $("time-display"),
    sessionCaption: $("session-caption"),
    cycleDots: $("cycle-dots"),
    startButton: $("start-button"),
    startIcon: $("start-icon"),
    startLabel: $("start-label"),
    resetButton: $("reset-button"),
    resetRoundButton: $("session-reset"),
    skipButton: $("skip-button"),
    todaySessions: $("today-sessions"),
    todayLabel: $("today-label"),
    todayMinutes: $("today-minutes"),
    streakDays: $("streak-days"),
    totalSessions: $("total-sessions"),
    weekChart: $("week-chart"),
    weekTotal: $("week-total"),
    quoteText: $("quote-text"),
    dataPath: $("data-path"),
    toastStack: $("toast-stack"),
    settingsDrawer: $("settings-drawer"),
    settingsBackdrop: $("settings-backdrop"),
    settingsClose: $("settings-close"),
    settingsSave: $("settings-save"),
    settingsReset: $("settings-reset"),
    settingsClearHistory: $("settings-clear-history"),
    settingsDataPath: $("settings-data-path"),
    focusMinutes: $("focus-minutes"),
    shortBreakMinutes: $("short-break-minutes"),
    longBreakMinutes: $("long-break-minutes"),
    longBreakInterval: $("long-break-interval"),
    autoStartBreaks: $("auto-start-breaks"),
    autoStartFocus: $("auto-start-focus"),
    soundEnabled: $("sound-enabled"),
    notificationsEnabled: $("notifications-enabled"),
};

const numberFields = [
    ["focusMinutes", els.focusMinutes],
    ["shortBreakMinutes", els.shortBreakMinutes],
    ["longBreakMinutes", els.longBreakMinutes],
    ["longBreakInterval", els.longBreakInterval],
];

const toggleFields = [
    ["autoStartBreaks", els.autoStartBreaks],
    ["autoStartFocus", els.autoStartFocus],
    ["soundEnabled", els.soundEnabled],
    ["notificationsEnabled", els.notificationsEnabled],
];

let snapshot = null;
let stats = null;
let drawerOpen = false;
let settingsDirty = false;
let lastQuoteKey = "";
let lastTheme = "";
let themePreference = null;

boot();

function boot() {
    initTheme();
    setupRing();
    bindUI();
    registerEvents();
    loadInitialState();
}

function registerEvents() {
    Events.On("pomodoro:snapshot", (event) => applySnapshot(eventData(event)));
    Events.On("pomodoro:stats", (event) => applyStats(eventData(event)));
    Events.On("pomodoro:complete", (event) => handleCompletion(eventData(event)));
}

async function loadInitialState() {
    try {
        const [initialSnapshot, initialStats] = await Promise.all([
            TimerService.GetSnapshot(),
            TimerService.GetStats(),
        ]);
        applySnapshot(initialSnapshot);
        applyStats(initialStats);
    } catch (error) {
        showToast("Could not reach the timer", formatError(error), "error");
    }
}

function eventData(event) {
    return event && Object.prototype.hasOwnProperty.call(event, "data") ? event.data : event;
}

/* ------------------------------------------------------------------ */
/* Snapshot rendering                                                  */
/* ------------------------------------------------------------------ */

function applySnapshot(next) {
    if (!next) {
        return;
    }

    snapshot = next;
    els.body.dataset.mode = next.mode;

    for (const tab of els.modeTabs) {
        const active = tab.dataset.mode === next.mode;
        tab.classList.toggle("is-active", active);
        tab.setAttribute("aria-selected", active ? "true" : "false");
    }

    const mode = MODE_INFO[next.mode] || MODE_INFO.focus;
    els.phaseLabel.textContent = mode.label;

    const time = formatTime(next.remainingSeconds);
    els.timeDisplay.textContent = time;
    els.timeDisplay.classList.toggle("is-long", next.remainingSeconds >= 100 * 60);

    els.sessionCaption.textContent = sessionCaption(next);
    renderCycleDots(next);

    const total = Math.max(1, next.totalSeconds);
    const remainingRatio = Math.min(1, Math.max(0, next.remainingSeconds / total));
    els.dialProgress.style.strokeDashoffset = String(RING_CIRCUMFERENCE * (1 - remainingRatio));

    const running = next.state === "running";
    const paused = next.state === "paused";
    els.startLabel.textContent = running ? "Pause" : paused ? "Resume" : "Start";
    els.startIcon.innerHTML = running ? PAUSE_ICON : PLAY_ICON;
    els.startButton.setAttribute("aria-label", running ? "Pause timer" : paused ? "Resume timer" : "Start timer");

    document.title = running
        ? `${time} · ${mode.short} — Pomodoro`
        : paused
            ? `Paused · ${time} — Pomodoro`
            : "Pomodoro";

    els.todaySessions.textContent = String(next.todayCompleted);
    els.todayLabel.textContent = next.todayCompleted === 1 ? "session completed" : "sessions completed";
    els.todayMinutes.textContent = String(next.todayFocusMinutes);
    updateDataPath(next.dataDirectory);
    updateQuote(next);
    applyPersistedTheme(next.settings.theme);

    if (!drawerOpen || !settingsDirty) {
        fillSettingsForm(next.settings);
    }
}

function sessionCaption(current) {
    const interval = Math.max(1, current.longBreakInterval);

    if (current.mode === "focus") {
        const session = Math.min(interval, current.cycleCount + 1);
        return current.state === "paused"
            ? `Session ${session} of ${interval} · paused`
            : `Session ${session} of ${interval}`;
    }

    if (current.mode === "long-break") {
        return current.state === "paused" ? "Long break · paused" : "Long break · recover";
    }

    const finished = Math.min(interval, current.cycleCount);
    return current.state === "paused"
        ? `Break after session ${finished} · paused`
        : `Break after session ${finished}`;
}

function renderCycleDots(current) {
    const interval = Math.max(1, current.longBreakInterval);
    const filled = Math.min(interval, Math.max(0, current.cycleCount));

    if (els.cycleDots.children.length !== interval) {
        els.cycleDots.replaceChildren();
        for (let index = 0; index < interval; index += 1) {
            const dot = document.createElement("span");
            dot.className = "cycle-dot";
            els.cycleDots.appendChild(dot);
        }
    }

    Array.from(els.cycleDots.children).forEach((dot, index) => {
        dot.classList.toggle("is-filled", index < filled);
    });

    els.cycleDots.setAttribute(
        "aria-label",
        `${filled} of ${interval} focus sessions completed in this round`,
    );
}

function updateQuote(current) {
    const quotes = QUOTES[current.mode] || QUOTES.focus;
    const key = `${current.mode}:${current.cycleCount}:${current.state === "paused" ? "paused" : "active"}`;
    if (key === lastQuoteKey) {
        return;
    }
    lastQuoteKey = key;
    els.quoteText.textContent = current.state === "paused"
        ? "Paused. The clock can wait for you."
        : quotes[Math.abs(current.cycleCount) % quotes.length];
}

function applyStats(next) {
    if (!next) {
        return;
    }
    stats = next;

    els.todaySessions.textContent = String(next.todayCompleted);
    els.todayLabel.textContent = next.todayCompleted === 1 ? "session completed" : "sessions completed";
    els.todayMinutes.textContent = String(next.todayFocusMinutes);
    els.streakDays.textContent = String(next.currentStreak);
    els.totalSessions.textContent = String(next.totalCompleted);

    renderWeekChart(next.last7Days || []);
}

function renderWeekChart(days) {
    els.weekChart.replaceChildren();

    const totalSessions = days.reduce((sum, day) => sum + day.focusSessions, 0);
    els.weekChart.classList.toggle("is-empty", totalSessions === 0);

    if (!days.length) {
        els.weekTotal.textContent = "0 sessions";
        return;
    }

    const maxSessions = Math.max(1, ...days.map((day) => day.focusSessions));
    els.weekTotal.textContent = `${totalSessions} session${totalSessions === 1 ? "" : "s"}`;

    const todayKey = localDateKey(new Date());
    let summary = "Focus sessions over the last seven days: ";

    for (const day of days) {
        const isToday = day.date === todayKey;
        const dayDate = new Date(`${day.date}T12:00:00`);
        const weekday = dayDate.toLocaleDateString(undefined, { weekday: "short" }).slice(0, 3);
        const label = isToday ? "Today" : weekday;
        const percent = day.focusSessions > 0
            ? Math.max(12, Math.round((day.focusSessions / maxSessions) * 100))
            : 6;

        const column = document.createElement("div");
        column.className = "bar-column";
        if (isToday) column.classList.add("is-today");
        if (day.focusSessions === 0) column.classList.add("is-empty");
        column.title = `${label}: ${day.focusSessions} session${day.focusSessions === 1 ? "" : "s"}, ${day.focusMinutes} focus minute${day.focusMinutes === 1 ? "" : "s"}`;

        const value = document.createElement("span");
        value.className = "bar-value";
        value.textContent = day.focusSessions > 0 ? String(day.focusSessions) : "";

        const track = document.createElement("div");
        track.className = "bar-track";

        const fill = document.createElement("div");
        fill.className = "bar-fill";
        fill.style.height = `${percent}%`;
        track.appendChild(fill);

        const dayLabel = document.createElement("span");
        dayLabel.className = "bar-label";
        dayLabel.textContent = label;

        column.append(value, track, dayLabel);
        els.weekChart.appendChild(column);

        summary += `${label} ${day.focusSessions}; `;
    }

    els.weekChart.setAttribute("aria-label", summary.trim());
}

function updateDataPath(directory) {
    if (!directory) {
        return;
    }
    els.dataPath.textContent = directory;
    els.dataPath.title = directory;
    els.settingsDataPath.textContent = directory;
}

/* ------------------------------------------------------------------ */
/* Timer actions                                                       */
/* ------------------------------------------------------------------ */

async function toggleTimer() {
    if (!snapshot) return;
    await runAction(snapshot.state === "running" ? TimerService.Pause : TimerService.Start);
}

async function resetTimer() {
    await runAction(TimerService.Reset);
}

async function resetSession() {
    if (await runAction(TimerService.ResetSession)) {
        showToast("New round", "Back to session 1 with a fresh focus timer.", "info");
    }
}

async function skipTimer() {
    await runAction(TimerService.Skip);
}

async function setMode(mode) {
    if (!MODE_INFO[mode]) return;
    await runAction(TimerService.SetMode, mode);
}

async function runAction(action, ...args) {
    try {
        const next = await action(...args);
        applySnapshot(next);
        return true;
    } catch (error) {
        showToast("Timer error", formatError(error), "error");
        return false;
    }
}

function handleCompletion(event) {
    if (!event) return;

    const nextMode = MODE_INFO[event.nextMode] || MODE_INFO.focus;
    let title;
    let body;
    let tone;

    if (event.completedFocus) {
        title = "Focus complete";
        body = event.autoStarted
            ? `${nextMode.short} is running now. Let your attention soften.`
            : `Nice work. ${nextMode.short} is ready when you are.`;
        tone = "focus";
    } else {
        title = "Break complete";
        body = event.autoStarted
            ? "The next focus session has started. Back to one thing."
            : "Ready for another focused session?";
        tone = "break";
    }

    showToast(title, body, tone);
    pulseDial();
}

function pulseDial() {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
        return;
    }
    els.dial.classList.remove("is-celebrating");
    void els.dial.offsetWidth;
    els.dial.classList.add("is-celebrating");
    window.setTimeout(() => els.dial.classList.remove("is-celebrating"), 1050);
}

/* ------------------------------------------------------------------ */
/* Settings                                                            */
/* ------------------------------------------------------------------ */

function fillSettingsForm(settings) {
    if (!settings) return;
    for (const [key, input] of numberFields) {
        input.value = String(settings[key]);
    }
    for (const [key, input] of toggleFields) {
        input.checked = Boolean(settings[key]);
    }
}

function readSettingsForm() {
    const settings = { ...DEFAULT_SETTINGS };
    for (const [key, input] of numberFields) {
        settings[key] = clampNumber(Number.parseInt(input.value, 10), Number(input.min), Number(input.max), DEFAULT_SETTINGS[key]);
    }
    for (const [key, input] of toggleFields) {
        settings[key] = input.checked;
    }
    settings.theme = currentTheme();
    return settings;
}

function markSettingsDirty() {
    settingsDirty = true;
}

let resetHistoryArmed = false;
let resetHistoryTimer = 0;

function disarmResetHistory() {
    resetHistoryArmed = false;
    window.clearTimeout(resetHistoryTimer);
    els.settingsClearHistory.textContent = "Reset history";
    els.settingsClearHistory.classList.remove("is-armed");
}

function requestResetHistory() {
    if (!resetHistoryArmed) {
        resetHistoryArmed = true;
        els.settingsClearHistory.textContent = "Confirm reset";
        els.settingsClearHistory.classList.add("is-armed");
        resetHistoryTimer = window.setTimeout(disarmResetHistory, 6000);
        showToast(
            "Reset all history?",
            "Click again to erase every session, stat, and backup. This cannot be undone.",
            "error",
        );
        return;
    }

    disarmResetHistory();
    performResetHistory();
}

async function performResetHistory() {
    try {
        const next = await TimerService.ResetHistory();
        applySnapshot(next);
        applyStats(await TimerService.GetStats());
        showToast("History reset", "Session history and backups were cleared. Settings were kept.", "success");
    } catch (error) {
        showToast("Could not reset history", formatError(error), "error");
    }
}

async function saveSettings() {
    const settings = readSettingsForm();
    try {
        const next = await TimerService.UpdateSettings(settings);
        settingsDirty = false;
        applySnapshot(next);
        closeSettings();
        showToast("Settings saved", "Your Pomodoro preferences are up to date.", "success");
    } catch (error) {
        showToast("Could not save settings", formatError(error), "error");
    }
}

function openSettings() {
    if (!snapshot) return;
    settingsDirty = false;
    disarmResetHistory();
    fillSettingsForm(snapshot.settings);

    els.settingsBackdrop.hidden = false;
    els.settingsDrawer.hidden = false;
    document.body.classList.add("is-drawer-open");

    requestAnimationFrame(() => {
        els.settingsBackdrop.classList.add("is-open");
        els.settingsDrawer.classList.add("is-open");
    });

    drawerOpen = true;
    window.setTimeout(() => els.settingsDrawer.focus(), 80);
}

function closeSettings() {
    if (!drawerOpen) return;
    drawerOpen = false;
    disarmResetHistory();

    els.settingsDrawer.classList.remove("is-open");
    els.settingsBackdrop.classList.remove("is-open");
    document.body.classList.remove("is-drawer-open");

    window.setTimeout(() => {
        if (!drawerOpen) {
            els.settingsDrawer.hidden = true;
            els.settingsBackdrop.hidden = true;
        }
    }, 340);

    els.settingsToggle.focus();
}

function trapDrawerFocus(event) {
    if (event.key !== "Tab" || !drawerOpen) return;

    const focusable = Array.from(
        els.settingsDrawer.querySelectorAll('button, input, select, textarea, a[href], [tabindex]:not([tabindex="-1"])'),
    ).filter((element) => !element.disabled && element.offsetParent !== null);

    if (!focusable.length) return;

    const first = focusable[0];
    const last = focusable[focusable.length - 1];

    if (event.shiftKey && (document.activeElement === first || document.activeElement === els.settingsDrawer)) {
        event.preventDefault();
        last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
    }
}

/* ------------------------------------------------------------------ */
/* Theme                                                               */
/* ------------------------------------------------------------------ */

function initTheme() {
    const theme = els.root.dataset.theme === "light" ? "light" : "dark";
    applyTheme(theme);
}

function currentTheme() {
    return els.root.dataset.theme === "light" ? "light" : "dark";
}

function toggleTheme() {
    const next = currentTheme() === "light" ? "dark" : "light";
    themePreference = next;
    applyTheme(next);
    persistTheme(next);
}

function applyPersistedTheme(theme) {
    if (theme !== "light" && theme !== "dark") {
        return;
    }
    if (themePreference === null) {
        themePreference = theme;
        applyTheme(theme);
        return;
    }
    // While a theme change is being saved, ignore stale snapshots that still
    // carry the previous value.
    if (theme === themePreference && theme !== currentTheme()) {
        applyTheme(theme);
    }
}

async function persistTheme(theme) {
    if (!snapshot) {
        return;
    }
    try {
        await TimerService.UpdateSettings({ ...snapshot.settings, theme });
    } catch (error) {
        showToast("Could not save theme", formatError(error), "error");
    }
}

function applyTheme(theme) {
    if (theme === lastTheme) return;
    lastTheme = theme;
    els.root.dataset.theme = theme;

    try {
        localStorage.setItem("pomodoro.theme", theme);
    } catch (_) {
        // Persisting the theme is best-effort.
    }

    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) {
        meta.setAttribute("content", theme === "light" ? "#f4efe6" : "#0d0e12");
    }

    const label = theme === "light" ? "Switch to dark theme" : "Switch to light theme";
    els.themeToggle.setAttribute("aria-label", label);
    els.themeToggle.title = label;
}

/* ------------------------------------------------------------------ */
/* Toasts                                                              */
/* ------------------------------------------------------------------ */

function showToast(title, message, tone = "info") {
    const toast = document.createElement("article");
    toast.className = "toast";
    toast.dataset.tone = tone;

    const icon = document.createElement("span");
    icon.className = "toast-icon";
    icon.innerHTML = toastIcon(tone);

    const copy = document.createElement("div");
    copy.className = "toast-copy";
    const heading = document.createElement("strong");
    heading.textContent = title;
    const body = document.createElement("p");
    body.textContent = message;
    copy.append(heading, body);

    const close = document.createElement("button");
    close.type = "button";
    close.className = "toast-close";
    close.setAttribute("aria-label", "Dismiss notification");
    close.textContent = "×";

    toast.append(icon, copy, close);
    els.toastStack.appendChild(toast);

    while (els.toastStack.children.length > 3) {
        els.toastStack.firstElementChild?.remove();
    }

    requestAnimationFrame(() => toast.classList.add("is-visible"));

    let dismissed = false;
    const dismiss = () => {
        if (dismissed) return;
        dismissed = true;
        toast.classList.remove("is-visible");
        toast.classList.add("is-leaving");
        window.setTimeout(() => toast.remove(), 320);
    };

    close.addEventListener("click", dismiss);
    window.setTimeout(dismiss, 5200);
}

function toastIcon(tone) {
    if (tone === "error") {
        return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M12 7.5v5.5"/><circle cx="12" cy="17" r="0.9" fill="currentColor" stroke="none"/></svg>';
    }
    if (tone === "success") {
        return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12.5 4.2 4.2L19 7"/></svg>';
    }
    if (tone === "break") {
        return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M7 4.5h10M7 19.5h10M8.5 4.5v3c0 1.7 3.5 3.2 3.5 4.5s-3.5 2.8-3.5 4.5v3M15.5 4.5v3c0 1.7-3.5 3.2-3.5 4.5s3.5 2.8 3.5 4.5v3"/></svg>';
    }
    if (tone === "focus") {
        return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3.5v3M12 17.5v3M3.5 12h3M17.5 12h3M6 6l2.1 2.1M15.9 15.9 18 18M18 6l-2.1 2.1M8.1 15.9 6 18"/><circle cx="12" cy="12" r="3.2"/></svg>';
    }
    return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round"><circle cx="12" cy="12" r="8.5"/><path d="M12 10.5V17"/><circle cx="12" cy="7.8" r="0.8" fill="currentColor" stroke="none"/></svg>';
}

/* ------------------------------------------------------------------ */
/* Wiring                                                              */
/* ------------------------------------------------------------------ */

function bindUI() {
    els.themeToggle.addEventListener("click", toggleTheme);
    els.settingsToggle.addEventListener("click", openSettings);
    els.settingsClose.addEventListener("click", closeSettings);
    els.settingsBackdrop.addEventListener("click", closeSettings);
    els.settingsSave.addEventListener("click", saveSettings);
    els.settingsReset.addEventListener("click", () => {
        fillSettingsForm(DEFAULT_SETTINGS);
        markSettingsDirty();
        showToast("Defaults restored", "Review the values, then save your changes.", "info");
    });
    els.settingsClearHistory.addEventListener("click", requestResetHistory);

    els.startButton.addEventListener("click", toggleTimer);
    els.resetButton.addEventListener("click", resetTimer);
    els.resetRoundButton.addEventListener("click", resetSession);
    els.skipButton.addEventListener("click", skipTimer);

    for (const tab of els.modeTabs) {
        tab.addEventListener("click", () => setMode(tab.dataset.mode));
    }

    for (const button of document.querySelectorAll("[data-step]")) {
        button.addEventListener("click", () => {
            const input = $(button.dataset.target);
            if (!input) return;
            const step = Number(button.dataset.step);
            const min = Number(input.min);
            const max = Number(input.max);
            const fallback = Number(input.value) || min;
            input.value = String(clampNumber(fallback + step, min, max, fallback));
            markSettingsDirty();
        });
    }

    for (const [, input] of numberFields) {
        input.addEventListener("input", markSettingsDirty);
        input.addEventListener("change", () => {
            input.value = String(clampNumber(
                Number.parseInt(input.value, 10),
                Number(input.min),
                Number(input.max),
                Number(input.value) || Number(input.min),
            ));
            markSettingsDirty();
        });
    }

    for (const [, input] of toggleFields) {
        input.addEventListener("change", markSettingsDirty);
    }

    els.settingsDrawer.addEventListener("keydown", trapDrawerFocus);

    document.addEventListener("keydown", handleKeyboard);
}

function handleKeyboard(event) {
    const target = event.target instanceof Element ? event.target : null;

    if (drawerOpen) {
        if (event.key === "Escape") {
            event.preventDefault();
            closeSettings();
        }
        return;
    }

    if (target && target.closest("input, textarea, select, [contenteditable='true']")) {
        return;
    }

    if (event.code === "Space") {
        if (target && target.closest("button, a")) {
            return;
        }
        event.preventDefault();
        toggleTimer();
        return;
    }

    if (event.key === "Escape") {
        return;
    }

    if (target && target.closest("button, a")) {
        return;
    }

    const key = event.key.toLowerCase();
    if (key === "r" && event.shiftKey) {
        event.preventDefault();
        resetSession();
    } else if (key === "r") {
        event.preventDefault();
        resetTimer();
    } else if (key === "n") {
        event.preventDefault();
        skipTimer();
    } else if (event.key === "1") {
        setMode("focus");
    } else if (event.key === "2") {
        setMode("short-break");
    } else if (event.key === "3") {
        setMode("long-break");
    }
}

/* ------------------------------------------------------------------ */
/* Helpers                                                             */
/* ------------------------------------------------------------------ */

function setupRing() {
    els.dialProgress.style.strokeDasharray = String(RING_CIRCUMFERENCE);
    els.dialProgress.style.strokeDashoffset = "0";
}

function formatTime(seconds) {
    const total = Math.max(0, Math.ceil(Number(seconds) || 0));
    const minutes = Math.floor(total / 60);
    const remainder = total % 60;
    return `${String(minutes).padStart(2, "0")}:${String(remainder).padStart(2, "0")}`;
}

function localDateKey(date) {
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, "0");
    const day = String(date.getDate()).padStart(2, "0");
    return `${year}-${month}-${day}`;
}

function clampNumber(value, min, max, fallback) {
    const number = Number.isFinite(value) ? value : fallback;
    return Math.min(max, Math.max(min, number));
}

function formatError(error) {
    if (!error) return "An unknown error occurred.";
    if (typeof error === "string") return error;
    if (typeof error.message === "string") return error.message;
    return String(error);
}
