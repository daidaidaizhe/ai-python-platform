const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const state = {
  files: new Map(),
  dirty: false,
  busy: false,
  settings: null,
  startedAt: Date.now(),
  scanResults: [],
};

const loadingScreen = $("#loading-screen");
const loadingProgress = $("#loading-progress");
const loadingMessage = $("#loading-message");
const appShell = $("#app-shell");
const modelGate = $("#model-gate");
const codeEditor = $("#code-editor");
const lineNumbers = $("#line-numbers");
const promptInput = $("#prompt-input");
const sendButton = $("#send-button");
const runButton = $("#run-button");
const activityFeed = $("#activity-feed");
const runOutput = $("#run-output");
const runError = $("#run-error");
const runStatus = $("#run-status");

async function api(path, options = {}) {
  const config = { headers: {}, ...options };
  if (config.body && typeof config.body !== "string") {
    config.headers["Content-Type"] = "application/json";
    config.body = JSON.stringify(config.body);
  }
  const response = await fetch(path, config);
  let payload = {};
  try { payload = await response.json(); } catch (_) {}
  if (!response.ok) throw new Error(payload.error || `请求失败（${response.status}）`);
  return payload;
}

function toast(message) {
  const element = $("#toast");
  element.textContent = message;
  element.classList.add("is-visible");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => element.classList.remove("is-visible"), 3200);
}

function setLoading(progress, message) {
  loadingProgress.style.width = `${progress}%`;
  loadingMessage.textContent = message;
}

function formatSize(bytes) {
  if (!Number.isFinite(bytes)) return "";
  if (bytes >= 1024 ** 3) return `${(bytes / 1024 ** 3).toFixed(2)} GB`;
  return `${(bytes / 1024 ** 2).toFixed(0)} MB`;
}

function updateLineNumbers() {
  const count = Math.max(1, codeEditor.value.split("\n").length);
  lineNumbers.textContent = Array.from({ length: count }, (_, i) => i + 1).join("\n");
  $("#line-count").textContent = `${count} 行`;
}

function updateStep(activeName, completeBefore = true) {
  const order = ["goal", "code", "run", "observe"];
  const index = order.indexOf(activeName);
  $$(".step-list li").forEach((item) => {
    const itemIndex = order.indexOf(item.dataset.step);
    item.classList.toggle("active", itemIndex === index);
    item.classList.toggle("done", completeBefore && itemIndex < index);
  });
}

function setEditorContent(content) {
  codeEditor.value = content || "";
  updateLineNumbers();
  state.dirty = false;
  $("#save-state").textContent = content ? "课堂内自动保留" : "等待第一条指令";
  $("#file-state").textContent = content ? "已生成 · 可编辑" : "尚未生成";
}

function applyFiles(files) {
  if (!files || !files.length) return;
  files.forEach((file) => state.files.set(file.path, file.content || ""));
  const mainContent = state.files.get("main.py");
  if (mainContent !== undefined) {
    setEditorContent(mainContent);
  } else if (files[0]?.content !== undefined) {
    setEditorContent(files[0].content);
  }
}

function addMessage(role, title, text) {
  const article = document.createElement("article");
  article.className = `message-card ${role}`;
  const tag = document.createElement("span");
  tag.className = "message-tag";
  tag.textContent = title;
  const strong = document.createElement("strong");
  strong.textContent = role === "user" ? "你的要求" : title;
  const p = document.createElement("p");
  p.textContent = text;
  article.append(tag, strong, p);
  activityFeed.append(article);
  activityFeed.scrollTop = activityFeed.scrollHeight;
  return article;
}

function addProcess() {
  const article = document.createElement("article");
  article.className = "process-card";
  article.innerHTML = `
    <span class="message-tag">LIVE PROCESS</span>
    <strong>正在把想法变成可运行的程序</strong>
    <ul class="process-steps">
      <li class="current" data-process="understand"><i></i>整理目标与当前文件</li>
      <li data-process="write"><i></i>生成 Python 修改</li>
      <li data-process="run"><i></i>启动独立 Python 进程</li>
      <li data-process="verify"><i></i>检查真实输出与错误</li>
    </ul>`;
  activityFeed.append(article);
  activityFeed.scrollTop = activityFeed.scrollHeight;
  return article;
}

function advanceProcess(card, name) {
  const order = ["understand", "write", "run", "verify"];
  const index = order.indexOf(name);
  $$("li", card).forEach((item) => {
    const itemIndex = order.indexOf(item.dataset.process);
    item.classList.toggle("done", itemIndex < index);
    item.classList.toggle("current", itemIndex === index);
  });
}

function showRun(run) {
  if (!run) {
    runStatus.textContent = "没有运行";
    runOutput.textContent = "模型没有请求运行程序。";
    runError.hidden = true;
    return;
  }
  runStatus.textContent = run.timedOut ? "运行超时" : run.exitCode === 0 ? `完成 · ${run.duration}` : `退出码 ${run.exitCode}`;
  runOutput.textContent = run.stdout || "（程序没有文字输出）";
  runError.hidden = !run.stderr;
  runError.textContent = run.stderr || "";
}

function showResult(result) {
  if (result.summary) addMessage("assistant", "AI 完成修改", result.summary);
  if (result.explanation) {
    const article = document.createElement("article");
    article.className = "message-card explanation-card";
    const tag = document.createElement("span");
    tag.className = "message-tag";
    tag.textContent = "READ THE CODE";
    const strong = document.createElement("strong");
    strong.textContent = "这次修改在做什么";
    const p = document.createElement("p");
    p.textContent = result.explanation;
    const chip = document.createElement("span");
    chip.className = "result-chip";
    chip.textContent = result.run && result.run.exitCode === 0 ? "已由真实运行验证" : "需要继续检查";
    article.append(tag, strong, p, chip);
    activityFeed.append(article);
  }
  showRun(result.run);
  activityFeed.scrollTop = activityFeed.scrollHeight;
}

async function submitPrompt(event) {
  event?.preventDefault();
  const message = promptInput.value.trim();
  if (!message || state.busy) return;

  state.busy = true;
  sendButton.disabled = true;
  promptInput.value = "";
  addMessage("user", "NATURAL LANGUAGE", message);
  const process = addProcess();
  advanceProcess(process, "understand");

  try {
    const response = await api("/api/chat", { method: "POST", body: { message } });
    advanceProcess(process, "verify");
    applyFiles(response.files);
    updateStep("observe");
    showResult(response.result);
  } catch (error) {
    advanceProcess(process, "verify");
    addMessage("assistant", "需要处理的问题", error.message);
    toast(error.message);
  } finally {
    state.busy = false;
    sendButton.disabled = false;
    promptInput.focus();
  }
}

async function saveEditor() {
  const content = codeEditor.value;
  await api("/api/file", { method: "PUT", body: { path: "main.py", content } });
  state.files.set("main.py", content);
  state.dirty = false;
  $("#save-state").textContent = "课堂内自动保留";
}

async function runProgram() {
  if (runButton.disabled) return;
  runButton.disabled = true;
  runStatus.textContent = "正在运行…";
  runError.hidden = true;
  try {
    await saveEditor();
    const response = await api("/api/run", { method: "POST", body: {} });
    showRun(response.run);
    updateStep("observe");
  } catch (error) {
    runStatus.textContent = "运行失败";
    runError.hidden = false;
    runError.textContent = error.message;
    toast(error.message);
  } finally {
    runButton.disabled = false;
  }
}

async function endSession() {
  if (!confirm("结束当前课堂会清除代码、对话和运行结果。确定继续吗？")) return;
  try {
    await api("/api/session/reset", { method: "POST", body: {} });
    state.files.clear();
    activityFeed.innerHTML = "";
    const note = document.createElement("article");
    note.className = "intro-note";
    note.innerHTML = `<span class="note-pin"></span><strong>新的课堂已经开始</strong><p>当前工作区是空白状态。请用自然语言描述你想制作的 Python 作品。</p>`;
    activityFeed.append(note);
    setEditorContent("");
    showRun(null);
    updateStep("goal", false);
    toast("旧课堂内容已清除");
  } catch (error) {
    toast(error.message);
  }
}

function renderScanResults() {
  const container = $("#scan-results");
  container.innerHTML = "";
  if (!state.scanResults.length) {
    container.innerHTML = `<p class="muted">这个文件夹中没有找到 GGUF 模型。</p>`;
    return;
  }
  state.scanResults.forEach((model, index) => {
    const row = document.createElement("div");
    row.className = "scan-item";
    const info = document.createElement("span");
    info.innerHTML = `<strong></strong><small></small>`;
    $("strong", info).textContent = model.name;
    $("small", info).textContent = `${formatSize(model.size)} · ${model.path}`;
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "添加";
    button.addEventListener("click", () => registerModel(model, button));
    row.append(info, button);
    container.append(row);
  });
}

function renderRegisteredModels() {
  const container = $("#registered-models");
  const models = state.settings?.models || [];
  container.innerHTML = "";
  if (!models.length) {
    container.innerHTML = `<p class="muted">尚未登记模型文件。</p>`;
    return;
  }
  models.forEach((model) => {
    const row = document.createElement("div");
    row.className = "model-item";
    const info = document.createElement("span");
    info.innerHTML = `<strong></strong><small></small>`;
    $("strong", info).textContent = `${model.name}${model.id === state.settings.defaultModelID ? " · 默认" : ""}`;
    $("small", info).textContent = model.path;
    const actions = document.createElement("span");
    const defaultButton = document.createElement("button");
    defaultButton.type = "button";
    defaultButton.textContent = "设为默认";
    defaultButton.addEventListener("click", () => setDefaultModel(model.id));
    const removeButton = document.createElement("button");
    removeButton.type = "button";
    removeButton.textContent = "移除";
    removeButton.addEventListener("click", () => removeModel(model.id));
    actions.append(defaultButton, removeButton);
    row.append(info, actions);
    container.append(row);
  });
}

async function registerModel(model, button) {
  button.disabled = true;
  try {
    const response = await api("/api/models/register", { method: "POST", body: model });
    state.settings = response.settings;
    renderRegisteredModels();
    if (!modelGate.hidden) populateGate(state.settings);
    $("#teacher-message").classList.remove("is-error");
    $("#teacher-message").textContent = "已加入学生首屏。关闭教师设置后，点击该模型的“加载此模型”。";
  } catch (error) {
    toast(error.message);
    button.disabled = false;
  }
}

async function setDefaultModel(id) {
  try {
    const response = await api("/api/models/default", { method: "POST", body: { id } });
    state.settings = response.settings;
    renderRegisteredModels();
    if (!modelGate.hidden) populateGate(state.settings);
    toast("默认模型路径已设置");
  } catch (error) { toast(error.message); }
}

async function removeModel(id) {
  if (!confirm("只从平台移除登记，不会删除磁盘上的模型文件。继续吗？")) return;
  try {
    const response = await api("/api/models/remove", { method: "POST", body: { id } });
    state.settings = response.settings;
    renderRegisteredModels();
    if (!modelGate.hidden) populateGate(state.settings);
  } catch (error) { toast(error.message); }
}

function fillTeacherForm() {
  const settings = state.settings;
  $("#provider-select").value = settings.provider || "mock";
  $("#endpoint-input").value = settings.endpoint || "";
  $("#remote-model-input").value = settings.remoteModel || "";
  $("#context-input").value = settings.contextSize || 4096;
  $("#threads-input").value = settings.threads || 0;
  $("#compatible-fields").hidden = $("#provider-select").value !== "compatible";
  $("#scan-results").innerHTML = `<p class="muted">输入模型所在文件夹并搜索。</p>`;
  renderRegisteredModels();
}

async function openTeacherSettings() {
  try {
    const response = await api("/api/settings");
    state.settings = response.settings;
    fillTeacherForm();
    $("#teacher-message").textContent = "";
    $("#teacher-dialog").showModal();
  } catch (error) { toast(error.message); }
}

async function scanModels() {
  let folder = $("#scan-folder").value.trim();
  folder = folder.replace(/^"(.*)"$/, "$1");
  $("#teacher-message").classList.remove("is-error");
  if (!folder) {
    const message = "请先填写教师提前下载模型所在的完整文件夹路径，例如 D:\\AI-Models";
    $("#teacher-message").textContent = message;
    $("#teacher-message").classList.add("is-error");
    const result = $("#scan-results");
    result.innerHTML = "";
    const error = document.createElement("p");
    error.className = "scan-error";
    error.textContent = message;
    result.append(error);
    $("#scan-folder").focus();
    return;
  }
  const button = $("#scan-button");
  button.disabled = true;
  button.textContent = "搜索中…";
  $("#teacher-message").textContent = "正在搜索模型文件，请稍候…";
  $("#scan-results").innerHTML = `<p class="muted">正在扫描所选文件夹及其子文件夹…</p>`;
  try {
    const response = await api("/api/models/scan", { method: "POST", body: { folder } });
    state.scanResults = response.models || [];
    renderScanResults();
    $("#teacher-message").textContent = state.scanResults.length
      ? `找到 ${state.scanResults.length} 个本地模型，请点击“添加”登记路径。`
      : "搜索完成，但这个文件夹及其子文件夹中没有 GGUF 模型。";
  } catch (error) {
    $("#teacher-message").textContent = error.message;
    $("#teacher-message").classList.add("is-error");
    const result = $("#scan-results");
    result.innerHTML = "";
    const message = document.createElement("p");
    message.className = "scan-error";
    message.textContent = error.message;
    result.append(message);
  } finally {
    button.disabled = false;
    button.textContent = "搜索模型";
  }
}

async function saveTeacherSettings(event) {
  event.preventDefault();
  const button = $("#save-teacher");
  button.disabled = true;
  $("#teacher-message").textContent = "正在保存模型接口预设…";
  try {
    const response = await api("/api/settings", {
      method: "PUT",
      body: {
        provider: $("#provider-select").value,
        endpoint: $("#endpoint-input").value.trim(),
        remoteModel: $("#remote-model-input").value.trim(),
        contextSize: Number($("#context-input").value) || 4096,
        threads: Number($("#threads-input").value) || 0,
        models: state.settings.models || [],
        defaultModelID: state.settings.defaultModelID || "",
      },
    });
    state.settings = response.settings;
    applyModel(response.model);
    if (!modelGate.hidden) populateGate(response.settings);
    $("#teacher-dialog").close();
    toast("模型预设已保存；学生仍需在模型选择页加载");
  } catch (error) {
    $("#teacher-message").textContent = error.message;
  } finally {
    button.disabled = false;
  }
}

function applyModel(model) {
  const pill = $("#model-pill");
  pill.classList.toggle("is-error", model.status === "error");
  $("#model-name").textContent = model.status === "needs_selection"
    ? "等待选择模型"
    : model.name || "模型未就绪";
}

function renderHistory(history) {
  if (!history || !history.length) return;
  history.forEach((turn) => {
    addMessage("user", "NATURAL LANGUAGE", turn.goal);
    showResult(turn.result);
  });
}

function populateGate(settings) {
  $("#gate-endpoint").value = settings.endpoint || "";
  $("#gate-remote-model").value = settings.remoteModel || "";
  $("#gate-context").value = settings.contextSize || 4096;
  $("#gate-threads").value = settings.threads || 0;
  const container = $("#gate-registered-models");
  const models = settings.models || [];
  container.innerHTML = "";
  if (!models.length) {
    container.innerHTML = "<p>尚未登记模型文件。</p>";
    const hint = document.createElement("p");
    hint.textContent = "请先打开“教师模型库”，搜索并点击“添加”。";
    container.append(hint);
    return;
  }
  models.forEach((registered) => {
    const row = document.createElement("div");
    row.className = "gate-file";
    const badge = document.createElement("b");
    badge.textContent = "GGUF";
    const name = document.createElement("span");
    name.textContent = `${registered.name} · ${formatSize(registered.size)}`;
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "加载此模型";
    button.addEventListener("click", () => {
      loadGateModel({
        provider: "llama_cpp",
        registeredModelID: registered.id,
        contextSize: Number($("#gate-context").value) || 4096,
        threads: Number($("#gate-threads").value) || 0,
      });
    });
    row.append(badge, name, button);
    container.append(row);
  });
}

function setGateStatus(message, mode = "") {
  const line = $("#gate-status");
  line.classList.toggle("is-loading", mode === "loading");
  line.classList.toggle("is-error", mode === "error");
  $("p", line).textContent = message;
}

function showModelGate(settings) {
  populateGate(settings || state.settings || {});
  appShell.classList.remove("is-ready");
  appShell.setAttribute("aria-hidden", "true");
  modelGate.hidden = false;
  setGateStatus("选择一种模型配置后才能进入创作台");
}

function showWorkspace() {
  modelGate.hidden = true;
  appShell.classList.add("is-ready");
  appShell.setAttribute("aria-hidden", "false");
  setTimeout(() => promptInput.focus(), 80);
}

async function loadGateModel(config) {
  const buttons = [$("#load-compatible-model"), ...$$(".gate-file button")];
  buttons.forEach((button) => { button.disabled = true; });
  setGateStatus("正在连接并加载模型，请稍候……", "loading");
  try {
    const response = await api("/api/model/load", { method: "POST", body: config });
    state.settings = response.settings || state.settings;
    applyModel(response.model);
    setGateStatus("模型加载成功，正在进入创作台");
    showWorkspace();
    toast(`${response.model.name} 已加载`);
  } catch (error) {
    applyModel({ status: "error", name: "模型加载失败" });
    setGateStatus(error.message, "error");
  } finally {
    buttons.forEach((button) => { button.disabled = false; });
  }
}

async function bootstrap() {
  setLoading(18, "检查课堂配置和教师模型库…");
  try {
    const data = await api("/api/bootstrap");
    setLoading(55, "创建新的课堂工作区…");
    applyModel(data.model);
    state.startedAt = Date.parse(data.session.startedAt) || Date.now();
    state.settings = data.settings;
    applyFiles(data.files || []);
    renderHistory(data.history || []);
    if (data.files?.length) updateStep("observe");
    if (data.model.status === "loading") {
      setLoading(72, `正在加载 ${data.model.name || "内置大模型"}，首次启动需要一些时间…`);
      waitForAutoLoadedModel();
      return;
    }
    setLoading(100, data.model.status === "ready" ? "模型已就绪" : "模型尚未就绪");
    setTimeout(() => {
      loadingScreen.classList.add("is-done");
      if (data.model.status === "ready") {
        showWorkspace();
      } else {
        showModelGate(data.settings);
        if (data.model.status === "error") {
          setGateStatus(data.model.message || "内置模型加载失败", "error");
        }
      }
    }, 420);
  } catch (error) {
    loadingMessage.textContent = error.message;
    loadingProgress.style.width = "100%";
    loadingProgress.style.background = "#ee6536";
  }
}

async function waitForAutoLoadedModel() {
  try {
    while (true) {
      await new Promise((resolve) => setTimeout(resolve, 900));
      const data = await api("/api/bootstrap");
      applyModel(data.model);
      if (data.model.status === "ready") {
        setLoading(100, "本地模型已就绪，正在进入创作台");
        setTimeout(() => {
          loadingScreen.classList.add("is-done");
          showWorkspace();
        }, 260);
        return;
      }
      if (data.model.status === "error") {
        loadingScreen.classList.add("is-done");
        showModelGate(state.settings);
        setGateStatus(data.model.message || "内置模型加载失败", "error");
        return;
      }
      setLoading(Math.min(92, 72 + Math.random() * 12), "正在加载内置模型，请稍候…");
    }
  } catch (error) {
    loadingScreen.classList.add("is-done");
    showModelGate(state.settings);
    setGateStatus(error.message, "error");
  }
}

function updateClock() {
  const seconds = Math.max(0, Math.floor((Date.now() - state.startedAt) / 1000));
  const minutes = String(Math.floor(seconds / 60)).padStart(2, "0");
  const remainder = String(seconds % 60).padStart(2, "0");
  $("#session-clock").textContent = `${minutes}:${remainder}`;
}

$("#prompt-form").addEventListener("submit", submitPrompt);
promptInput.addEventListener("keydown", (event) => {
  if ((event.ctrlKey || event.metaKey) && event.key === "Enter") submitPrompt(event);
});
codeEditor.addEventListener("input", () => {
  updateLineNumbers();
  state.dirty = true;
  $("#save-state").textContent = "有未保存修改";
});
codeEditor.addEventListener("keydown", (event) => {
  if (event.key === "Tab") {
    event.preventDefault();
    const start = codeEditor.selectionStart;
    codeEditor.setRangeText("    ", start, codeEditor.selectionEnd, "end");
    codeEditor.dispatchEvent(new Event("input"));
  }
  if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "s") {
    event.preventDefault();
    saveEditor().catch((error) => toast(error.message));
  }
});
runButton.addEventListener("click", runProgram);
$("#end-session").addEventListener("click", endSession);
$("#open-teacher").addEventListener("click", openTeacherSettings);
$("#gate-open-teacher").addEventListener("click", openTeacherSettings);
$("#gate-library-settings").addEventListener("click", openTeacherSettings);
$("#gate-model-form").addEventListener("submit", (event) => {
  event.preventDefault();
  const endpoint = $("#gate-endpoint");
  const remoteModel = $("#gate-remote-model");
  if (!endpoint.value.trim() || !remoteModel.value.trim()) {
    const message = !endpoint.value.trim()
      ? "这里需要填写外部服务地址。若要使用教师登记的 GGUF，请点击右侧“加载此模型”。"
      : "请填写外部服务里显示的模型 ID；若要使用教师登记的 GGUF，请点击右侧“加载此模型”。";
    setGateStatus(message, "error");
    (!endpoint.value.trim() ? endpoint : remoteModel).focus();
    return;
  }
  loadGateModel({
    provider: "compatible",
    endpoint: endpoint.value.trim(),
    remoteModel: remoteModel.value.trim(),
    contextSize: Number($("#gate-context").value) || 4096,
    threads: Number($("#gate-threads").value) || 0,
  });
});
$("#switch-model").addEventListener("click", async () => {
  try {
    const response = await api("/api/model/unload", { method: "POST", body: {} });
    applyModel(response.model);
    showModelGate(state.settings);
  } catch (error) { toast(error.message); }
});
$("#close-teacher").addEventListener("click", () => $("#teacher-dialog").close());
$("#cancel-teacher").addEventListener("click", () => $("#teacher-dialog").close());
$("#provider-select").addEventListener("change", (event) => {
  $("#compatible-fields").hidden = event.target.value !== "compatible";
});
$("#scan-button").addEventListener("click", scanModels);
$("#teacher-form").addEventListener("submit", saveTeacherSettings);
$("#clear-log").addEventListener("click", () => {
  activityFeed.innerHTML = "";
  toast("本次屏幕消息已清空，项目代码仍保留");
});

updateLineNumbers();
updateClock();
setInterval(updateClock, 1000);
bootstrap();
