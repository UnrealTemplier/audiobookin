import { Events } from "/wails/runtime.js";
import { Service } from "./bindings/audiobook-prep/index.js";

const DEFAULT_SETTINGS = Object.freeze({
    compressEnabled: true,
    bitrateKbps: 64,
    mono: true,
    normalize: true,
    gainEnabled: true,
    gainDB: 0,
    speedEnabled: false,
    speed: 1.25,
    splitEnabled: true,
    splitMinutes: 20,
    numberPrefix: true,
});

const SPEED_PRESETS = new Set(["0.85", "0.9", "1.1", "1.25", "1.5"]);
const SPLIT_PRESETS = new Set(["5", "10", "15", "20", "30"]);

const state = {
    settings: { ...DEFAULT_SETTINGS },
    input: null,
    processing: false,
    choosing: false,
    completed: false,
    outputDir: "",
    saveTimer: null,
    preview: null,
    previewPending: false,
    previewPendingRequest: 0,
    previewRequest: 0,
    previewVariant: "original",
    previewSwitch: 0,
};

function byId(id) {
    return document.getElementById(id);
}

function clamp(value, minimum, maximum) {
    return Math.min(maximum, Math.max(minimum, value));
}

function formatTime(seconds) {
    const value = Number.isFinite(seconds) && seconds > 0 ? Math.floor(seconds) : 0;
    const hours = Math.floor(value / 3600);
    const minutes = Math.floor((value % 3600) / 60);
    const remainingSeconds = value % 60;
    return [hours, minutes, remainingSeconds]
        .map((part) => String(part).padStart(2, "0"))
        .join(":");
}

function formatGain(value) {
    const number = Number(value) || 0;
    return `${number > 0 ? "+" : ""}${number} дБ`;
}

function errorText(error) {
    if (typeof error === "string" && error.trim()) {
        return error;
    }
    if (error && typeof error.message === "string" && error.message) {
        return error.message;
    }
    if (error && typeof error.error === "string" && error.error) {
        return error.error;
    }
    return "Неизвестная ошибка";
}

function showMessage(text, isError = false) {
    const message = byId("message");
    message.textContent = text || "";
    message.classList.toggle("is-error", isError);
    message.setAttribute("role", isError ? "alert" : "status");
}

function eventData(event) {
    let data = event && typeof event === "object" && "data" in event ? event.data : event;
    if (typeof data === "string") {
        try {
            data = JSON.parse(data);
        } catch {
            return null;
        }
    }
    return data && typeof data === "object" ? data : null;
}

function updateGainLabel() {
    const value = Number(byId("gain-db").value) || 0;
    byId("gain-value").textContent = formatGain(value);
    byId("gain-db").setAttribute("aria-valuetext", formatGain(value));
}

function updateSettingRows() {
    const rows = [
        ["compress-row", "compress-enabled", "compress-controls"],
        ["normalize-row", "normalize-enabled", "normalize-controls"],
        ["gain-row", "gain-enabled", "gain-controls"],
        ["speed-row", "speed-enabled", "speed-controls"],
        ["split-row", "split-enabled", "split-controls"],
        ["number-row", "number-prefix", "number-controls"],
    ];
    for (const [rowId, toggleId, controlsId] of rows) {
        const toggle = byId(toggleId);
        const enabled = toggle.checked;
        byId(rowId).classList.toggle("is-disabled", !enabled);
        toggle.disabled = state.processing;
        byId(controlsId).querySelectorAll("input, select, button").forEach((control) => {
            control.disabled = state.processing || !enabled;
        });
    }
}

function updatePreviewVariantButtons() {
    for (const [id, variant] of [["preview-original", "original"], ["preview-processed", "processed"]]) {
        const button = byId(id);
        const active = state.previewVariant === variant;
        button.classList.toggle("is-active", active);
        button.setAttribute("aria-pressed", String(active));
    }
}

function updateActionState() {
    byId("select-file").disabled = state.processing || state.choosing;
    byId("select-folder").disabled = state.processing || state.choosing;
    byId("make-button").disabled = state.processing || state.choosing || !state.input;
    byId("preview-position").disabled = state.processing || !state.input;
    byId("preview-button").disabled = state.processing || state.choosing || !state.input || state.previewPending;
    byId("preview-original").disabled = state.processing || !state.preview;
    byId("preview-processed").disabled = state.processing || !state.preview;
    byId("cancel-button").hidden = !state.processing;
    byId("cancel-button").disabled = !state.processing;
    byId("open-output-button").hidden = !state.completed;
    byId("open-output-button").disabled = !state.outputDir;
    updatePreviewVariantButtons();
}

function applySettings(settings) {
    const source = settings && typeof settings === "object" ? settings : {};
    const merged = { ...DEFAULT_SETTINGS, ...source };
    state.settings = { ...merged };

    byId("compress-enabled").checked = Boolean(merged.compressEnabled);
    const bitrate = String(merged.bitrateKbps);
    byId("bitrate").value = ["32", "48", "64", "96", "128"].includes(bitrate) ? bitrate : "64";
    const mono = Boolean(merged.mono);
    byId("mono").checked = mono;
    byId("stereo").checked = !mono;
    byId("normalize-enabled").checked = Boolean(merged.normalize);
    byId("gain-enabled").checked = Boolean(merged.gainEnabled);
    const gain = clamp(Number(merged.gainDB) || 0, -12, 12);
    byId("gain-db").value = String(gain);

    const speed = Number(merged.speed);
    const speedText = Number.isFinite(speed) && speed >= 0.5 && speed <= 2 ? String(speed) : "1.25";
    const speedPreset = SPEED_PRESETS.has(speedText) ? speedText : "custom";
    byId("speed-enabled").checked = Boolean(merged.speedEnabled);
    byId("speed-preset").value = speedPreset;
    byId("speed-custom").value = speedPreset === "custom" ? speedText : "";

    const split = Number(merged.splitMinutes);
    const splitText = Number.isInteger(split) && split >= 1 && split <= 180 ? String(split) : "20";
    const splitPreset = SPLIT_PRESETS.has(splitText) ? splitText : "custom";
    byId("split-enabled").checked = Boolean(merged.splitEnabled);
    byId("split-preset").value = splitPreset;
    byId("split-custom").value = splitPreset === "custom" ? splitText : "";

    byId("number-prefix").checked = Boolean(merged.numberPrefix);
    updateGainLabel();
    updateSettingRows();
}

function parseSpeed(rawValue) {
    const raw = String(rawValue).trim();
    if (!raw) {
        throw new Error("Укажите скорость речи.");
    }
    const normalized = raw.replace(",", ".");
    if (!/^(?:\d+(?:\.\d*)?|\.\d+)$/.test(normalized)) {
        throw new Error("Скорость должна быть числом от 0,5 до 2,0. Можно использовать точку или запятую.");
    }
    const value = Number(normalized);
    if (!Number.isFinite(value) || value < 0.5 || value > 2) {
        throw new Error("Скорость должна находиться в диапазоне от 0,5 до 2,0.");
    }
    return value;
}

function parseSplitMinutes(rawValue) {
    const raw = String(rawValue).trim();
    if (!raw) {
        throw new Error("Укажите длительность части.");
    }
    if (!/^\d+$/.test(raw)) {
        throw new Error("Длительность части должна быть целым числом от 1 до 180 минут.");
    }
    const value = Number(raw);
    if (!Number.isSafeInteger(value) || value < 1 || value > 180) {
        throw new Error("Длительность части должна находиться в диапазоне от 1 до 180 минут.");
    }
    return value;
}

function collectSettings() {
    const speedEnabled = byId("speed-enabled").checked;
    const speedPreset = byId("speed-preset").value;
    const speed = speedPreset === "custom"
        ? speedEnabled ? parseSpeed(byId("speed-custom").value) : DEFAULT_SETTINGS.speed
        : Number(speedPreset);
    const splitEnabled = byId("split-enabled").checked;
    const splitPreset = byId("split-preset").value;
    const splitMinutes = splitPreset === "custom"
        ? splitEnabled ? parseSplitMinutes(byId("split-custom").value) : DEFAULT_SETTINGS.splitMinutes
        : Number(splitPreset);
    return {
        compressEnabled: byId("compress-enabled").checked,
        bitrateKbps: Number(byId("bitrate").value),
        mono: byId("mono").checked,
        normalize: byId("normalize-enabled").checked,
        gainEnabled: byId("gain-enabled").checked,
        gainDB: Number(byId("gain-db").value),
        speedEnabled,
        speed,
        splitEnabled,
        splitMinutes,
        numberPrefix: byId("number-prefix").checked,
    };
}

async function saveSettings() {
    let settings;
    try {
        settings = collectSettings();
    } catch (error) {
        showMessage(errorText(error), true);
        return null;
    }
    try {
        await Service.SaveSettings(settings);
        state.settings = settings;
        return settings;
    } catch (error) {
        showMessage(errorText(error), true);
        return null;
    }
}

function scheduleSave() {
    if (state.saveTimer !== null) {
        clearTimeout(state.saveTimer);
    }
    state.saveTimer = setTimeout(() => {
        state.saveTimer = null;
        void saveSettings();
    }, 300);
}

function revokePreviewUrls() {
    if (!state.preview) {
        return;
    }
    for (const url of [state.preview.originalUrl, state.preview.processedUrl]) {
        if (url) {
            URL.revokeObjectURL(url);
        }
    }
}

function resetPlayer() {
    const player = byId("preview-player");
    player.pause();
    player.removeAttribute("src");
    player.load();
    player.hidden = true;
}

function clearPreview() {
    state.previewRequest += 1;
    state.previewSwitch += 1;
    revokePreviewUrls();
    state.preview = null;
    resetPlayer();
    updateActionState();
}

function base64ToBlobUrl(base64) {
    const binary = atob(base64);
    const bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index += 1) {
        bytes[index] = binary.charCodeAt(index);
    }
    return URL.createObjectURL(new Blob([bytes], { type: "audio/mpeg" }));
}

function updatePreviewPositionLabel() {
    const duration = state.input ? Number(state.input.durationSeconds) || 0 : 0;
    const position = Number(byId("preview-position").value) || 0;
    byId("preview-current").textContent = formatTime(position);
    byId("preview-duration").textContent = formatTime(duration);
}

function setInputInfo(info) {
    if (!info || !info.inputPath) {
        return;
    }
    if (!Number.isFinite(Number(info.fileCount)) || Number(info.fileCount) < 1) {
        showMessage("В выбранном пути не найдено поддерживаемых аудиофайлов.", true);
        return;
    }
    state.input = info;
    state.completed = false;
    state.outputDir = info.outputDir || "";
    byId("input-info").hidden = false;
    byId("input-name").textContent = info.isDir
        ? "Выбранная папка"
        : info.firstFileName || "Выбранный файл";
    const details = [];
    if (info.isDir) {
        details.push(`Файлов: ${info.fileCount}`);
    }
    if (Number(info.durationSeconds) > 0) {
        details.push(`Длительность первого файла: ${formatTime(Number(info.durationSeconds))}`);
    }
    byId("input-details").textContent = details.join("; ") || "Материалы готовы к обработке";
    byId("input-path").textContent = info.inputPath;
    const duration = Math.max(0, Number(info.durationSeconds) || 0);
    byId("preview-position").max = String(duration);
    byId("preview-position").value = String(duration * 0.25);
    updatePreviewPositionLabel();
    clearPreview();
    showMessage("Материал выбран. Можно настроить обработку.");
    updateActionState();
}

async function chooseInput(kind) {
    if (state.processing || state.choosing) {
        return;
    }
    state.choosing = true;
    updateActionState();
    try {
        const info = kind === "folder" ? await Service.SelectFolder() : await Service.SelectFile();
        if (info && info.inputPath) {
            setInputInfo(info);
        }
    } catch (error) {
        showMessage(errorText(error), true);
    } finally {
        state.choosing = false;
        updateActionState();
    }
}

async function generatePreview() {
    if (!state.input || state.processing || state.previewPending) {
        return;
    }
    let settings;
    try {
        settings = collectSettings();
    } catch (error) {
        showMessage(errorText(error), true);
        return;
    }

    const request = ++state.previewRequest;
    state.previewSwitch += 1;
    state.previewPending = true;
    state.previewPendingRequest = request;
    revokePreviewUrls();
    state.preview = null;
    resetPlayer();
    updateActionState();
    showMessage("Создаю отрывок…");

    try {
        const result = await Service.GeneratePreview(
            { inputPath: state.input.inputPath, ...settings },
            Number(byId("preview-position").value) || 0,
        );
        if (request !== state.previewRequest) {
            return;
        }
        if (!result || !result.originalBase64 || !result.processedBase64) {
            throw new Error("Сервер вернул пустой отрывок. Попробуйте ещё раз.");
        }
        let originalUrl = "";
        let processedUrl = "";
        try {
            originalUrl = base64ToBlobUrl(result.originalBase64);
            processedUrl = base64ToBlobUrl(result.processedBase64);
        } catch (error) {
            if (originalUrl) {
                URL.revokeObjectURL(originalUrl);
            }
            throw new Error("Не удалось подготовить аудиофрагмент для воспроизведения.");
        }
        const effectiveSpeed = Number(result.effectiveSpeed) > 0 ? Number(result.effectiveSpeed) : 1;
        state.preview = { originalUrl, processedUrl, effectiveSpeed };
        state.previewVariant = "original";
        const player = byId("preview-player");
        player.src = originalUrl;
        player.hidden = false;
        player.load();
        if (Number.isFinite(Number(result.actualPosition))) {
            byId("preview-position").value = String(Math.max(0, Number(result.actualPosition)));
            updatePreviewPositionLabel();
        }
        showMessage("Отрывок готов. Выберите «Как было» или «Как станет».");
    } catch (error) {
        if (request === state.previewRequest) {
            showMessage(errorText(error), true);
        }
    } finally {
        if (state.previewPendingRequest === request) {
            state.previewPending = false;
            state.previewPendingRequest = 0;
            updateActionState();
        }
    }
}

function switchPreviewVariant(variant) {
    if (!state.preview || state.previewPending || variant === state.previewVariant) {
        return;
    }
    const player = byId("preview-player");
    const wasPlaying = !player.paused && !player.ended;
    const oldTime = Number.isFinite(player.currentTime) ? player.currentTime : 0;
    const speed = state.preview.effectiveSpeed || 1;
    const nextTime = variant === "processed" ? oldTime / speed : oldTime * speed;
    const switchId = ++state.previewSwitch;
    state.previewVariant = variant;
    updateActionState();

    const ready = () => {
        if (switchId !== state.previewSwitch) {
            return;
        }
        const duration = Number.isFinite(player.duration) ? player.duration : 15;
        try {
            player.currentTime = clamp(nextTime, 0, Math.max(0, duration));
        } catch {
            return;
        }
        if (wasPlaying) {
            const playResult = player.play();
            if (playResult && typeof playResult.catch === "function") {
                playResult.catch(() => {});
            }
        }
    };
    player.addEventListener("loadedmetadata", ready, { once: true });
    player.src = variant === "processed" ? state.preview.processedUrl : state.preview.originalUrl;
    player.load();
}

function handleProgress(event) {
    const data = eventData(event);
    if (!data) {
        return;
    }
    const percent = clamp(Number(data.percent) || 0, 0, 100);
    byId("progress-area").hidden = false;
    byId("progress-bar").value = percent;
    byId("progress-percent").textContent = `${Math.round(percent)}%`;
    byId("progress-stage").textContent = data.stage || "Обработка выполняется…";
    if (data.outputDir) {
        state.outputDir = data.outputDir;
    }

    if (data.error) {
        state.processing = false;
        state.completed = false;
        showMessage(data.error, true);
    } else if (data.done) {
        state.processing = false;
        state.completed = true;
        state.outputDir = data.outputDir || state.outputDir || (state.input && state.input.outputDir) || "";
        byId("progress-bar").value = 100;
        byId("progress-percent").textContent = "100%";
        byId("progress-stage").textContent = data.stage || "Готово";
        showMessage("Обработка завершена. Можно открыть папку с результатом.");
    }
    updateSettingRows();
    updateActionState();
}

async function startProcessing() {
    if (state.processing || !state.input) {
        return;
    }
    let settings;
    try {
        settings = collectSettings();
    } catch (error) {
        showMessage(errorText(error), true);
        return;
    }
    const inputPath = state.input.inputPath;
    state.processing = true;
    state.completed = false;
    state.outputDir = "";
    byId("progress-area").hidden = false;
    byId("progress-bar").value = 0;
    byId("progress-percent").textContent = "0%";
    byId("progress-stage").textContent = "Запускаю обработку…";
    showMessage("");
    updateSettingRows();
    updateActionState();

    try {
        await Service.SaveSettings(settings);
        state.settings = settings;
        await Service.StartProcessing({ inputPath, ...settings });
    } catch (error) {
        state.processing = false;
        showMessage(errorText(error), true);
        updateSettingRows();
        updateActionState();
    }
}

async function cancelProcessing() {
    try {
        await Service.CancelProcessing();
        byId("progress-stage").textContent = "Отменяю обработку…";
    } catch (error) {
        showMessage(errorText(error), true);
    }
}

async function openOutputFolder() {
    if (!state.outputDir) {
        showMessage("Папка с результатом ещё не определена.", true);
        return;
    }
    try {
        await Service.OpenOutputFolder(state.outputDir);
    } catch (error) {
        showMessage(errorText(error), true);
    }
}

function handleSettingInput(event) {
    const target = event.target;
    if (target === byId("speed-custom")) {
        byId("speed-preset").value = "custom";
    }
    if (target === byId("split-custom")) {
        byId("split-preset").value = "custom";
    }
    if (target === byId("gain-db")) {
        updateGainLabel();
    }
    updateSettingRows();
    clearPreview();
    scheduleSave();
}

function handleSettingChange(event) {
    if (event.target === byId("speed-custom")) {
        byId("speed-preset").value = "custom";
    }
    if (event.target === byId("split-custom")) {
        byId("split-preset").value = "custom";
    }
    updateSettingRows();
    clearPreview();
    scheduleSave();
}

function bindControls() {
    byId("select-file").addEventListener("click", () => void chooseInput("file"));
    byId("select-folder").addEventListener("click", () => void chooseInput("folder"));
    byId("make-button").addEventListener("click", () => void startProcessing());
    byId("cancel-button").addEventListener("click", () => void cancelProcessing());
    byId("open-output-button").addEventListener("click", () => void openOutputFolder());
    byId("preview-button").addEventListener("click", () => void generatePreview());
    byId("preview-original").addEventListener("click", () => switchPreviewVariant("original"));
    byId("preview-processed").addEventListener("click", () => switchPreviewVariant("processed"));
    byId("gain-reset").addEventListener("click", () => {
        byId("gain-db").value = "0";
        updateGainLabel();
        clearPreview();
        scheduleSave();
    });

    document.querySelectorAll(".setting-row input[type='checkbox'], .setting-row input[type='radio'], .setting-row select")
        .forEach((control) => control.addEventListener("change", handleSettingChange));
    for (const id of ["gain-db", "speed-custom", "split-custom"]) {
        byId(id).addEventListener("input", handleSettingInput);
    }
    byId("preview-position").addEventListener("input", () => {
        updatePreviewPositionLabel();
        clearPreview();
    });

    const dropZone = byId("drop-zone");
    for (const eventName of ["dragenter", "dragover"]) {
        dropZone.addEventListener(eventName, (event) => {
            event.preventDefault();
            dropZone.classList.add("is-dragover");
        });
    }
    dropZone.addEventListener("dragleave", () => dropZone.classList.remove("is-dragover"));
    dropZone.addEventListener("drop", (event) => {
        event.preventDefault();
        dropZone.classList.remove("is-dragover");
        if (!state.processing && !state.choosing) {
            showMessage("Проверяю выбранный материал…");
        }
    });
    document.addEventListener("dragover", (event) => event.preventDefault());
    document.addEventListener("drop", (event) => event.preventDefault());
}

function bindBackendEvents() {
    Events.On("input:selected", (event) => {
        const info = eventData(event);
        if (info) {
            setInputInfo(info);
        }
    });
    Events.On("input:error", (event) => {
        const data = eventData(event);
        showMessage(data && data.error ? data.error : "Не удалось прочитать выбранный материал.", true);
    });
    Events.On("processing:progress", handleProgress);
}

async function initialize() {
    bindControls();
    bindBackendEvents();
    applySettings(DEFAULT_SETTINGS);
    updateActionState();
    try {
        const settings = await Service.LoadSettings();
        applySettings(settings);
    } catch (error) {
        applySettings(DEFAULT_SETTINGS);
        showMessage(`Не удалось загрузить сохранённые настройки: ${errorText(error)}`, true);
    }
    updateActionState();
}

void initialize();
