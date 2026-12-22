/* ============================================================
 * VKSTrichxuatHS — logic giao diện (Vanilla JS, không framework)
 * Gọi backend Go qua window.go.main.App.<method>()
 * Nhận sự kiện nền qua window.runtime.EventsOn(...)
 * (Dùng optional chaining để trang vẫn render được khi xem ngoài Wails.)
 * ============================================================ */
"use strict";

const App = (window.go && window.go.main && window.go.main.App) || {};
const rt = window.runtime || { EventsOn: () => {} };

/* ---------------- Trạng thái toàn cục ---------------- */
const state = {
  files: [],        // [{path, name, numPages, textLen, isScanned, err}]
  fields: [],       // [{name, key, description, required}]
  rows: [],         // kết quả trích xuất [{file, path, data, raw, err}]
  template: null,   // {path, name, vars:[{name,count,context}]}
  values: {},       // key -> nội dung đã soạn (preview editable)
  dataJSON: "",     // dữ liệu nguồn cho Tab 2
};

/* ---------------- Tiện ích DOM ---------------- */
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

function toast(level, message) {
  const box = document.createElement("div");
  box.className = "toast toast-" + (level || "info");
  box.textContent = message;
  $("toasts").appendChild(box);
  setTimeout(() => box.remove(), 6000);
}

function setProgress(wrapId, barId, textId, percent, text) {
  const wrap = $(wrapId);
  if (percent === null) { wrap.hidden = true; return; }
  wrap.hidden = false;
  $(barId).style.width = Math.max(0, Math.min(100, percent)) + "%";
  $(textId).textContent = text || "";
}

/* ---------------- Sự kiện từ backend ---------------- */
rt.EventsOn("toast", (d) => toast(d.level, d.message));

rt.EventsOn("ai:status", (st) => {
  const chip = $("aiStatusChip");
  const text = $("aiStatusText");
  chip.classList.remove("chip-ok", "chip-err");
  if (st.loading) { text.textContent = "Đang nạp model…"; }
  else if (st.loaded) {
    chip.classList.add("chip-ok");
    text.textContent = "AI sẵn sàng";
  } else {
    chip.classList.add("chip-err");
    text.textContent = st.message || st.libsMessage || "Model chưa nạp";
  }
  const parts = [];
  if (st.loaded) {
    parts.push(`ctx ${st.nCtx} · ${st.nThreads} luồng · GPU layers ${st.gpuLayers}`);
    parts.push(st.modelPath.split(/[\\/]/).pop());
  } else if (st.modelFound) {
    parts.push("model: " + st.modelPath.split(/[\\/]/).pop() + " (chưa nạp)");
  }
  if (!st.libsEmbedded && st.libsMessage) parts.push("DLL: " + st.libsMessage);
  $("aiMeta").textContent = parts.join("  ·  ");
});

rt.EventsOn("select:progress", (d) => {
  setProgress("selectProgressWrap", "selectBar", "selectProgressText",
    (d.index / d.total) * 100, `Đã đọc ${d.index}/${d.total}: ${d.file}`);
  if (d.index === d.total) setTimeout(() => setProgress("selectProgressWrap", "selectBar", "selectProgressText", null), 900);
});

rt.EventsOn("extract:progress", (d) => {
  setProgress("extractProgressWrap", "extractBar", "extractProgressText",
    (d.index / d.total) * 100, `File ${d.index}/${d.total}: ${d.file}`);
  if (d.err) toast("warn", `${d.file}: ${d.err}`);
});

rt.EventsOn("extract:done", (d) => {
  state.rows = d.rows || [];
  setProgress("extractProgressWrap", "extractBar", "extractProgressText", null);
  renderResults();
  toast("ok", `Trích xuất xong ${state.rows.length} file`);
});

rt.EventsOn("docgen:progress", (d) => {
  setProgress("docgenProgressWrap", "docgenBar", "docgenProgressText",
    (d.done / Math.max(1, d.total)) * 100, `Biến ${d.done}/${d.total}: {{${d.name}}}`);
});

rt.EventsOn("docgen:done", (d) => {
  setProgress("docgenProgressWrap", "docgenBar", "docgenProgressText", null);
  $("btnGenerateDoc").disabled = false;
  if (d.err) { toast("err", d.err); return; }
  state.values = d.values || {};
  renderPreview();
  toast("ok", "AI đã soạn xong nội dung cho mẫu văn bản");
});

rt.EventsOn("browser:step", (st) => browserLogStep(st));
rt.EventsOn("browser:done", (d) => {
  $("btnBrowserStart").disabled = false;
  $("btnBrowserStop").disabled = true;
  browserLogAppend(d.ok ? "" : (d.err || ""), "step-err", true);
  if (d.ok) browserLogAppend("— PHIÊN KẾT THÚC —", "step-n", true);
});

/* ---------------- Tab switching ---------------- */
document.querySelectorAll(".tab").forEach((btn) => {
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".tab-panel").forEach((p) => p.classList.remove("active"));
    btn.classList.add("active");
    $(btn.dataset.tab).classList.add("active");
  });
});

/* ============================================================
 * TAB 1 — PDF + trường dữ liệu + trích xuất
 * ============================================================ */

/* ---- Chọn file PDF ---- */
$("btnSelectPdfs").addEventListener("click", async () => {
  try {
    const metas = await App.SelectPdfs();
    if (!metas || !metas.length) return;
    state.files = metas;
    renderFileList();
  } catch (e) { toast("err", String(e)); }
});

function renderFileList() {
  const box = $("pdfList");
  box.innerHTML = "";
  state.files.forEach((f) => {
    const div = document.createElement("div");
    div.className = "file-item";
    const badge = f.isScanned
      ? `<span class="badge badge-scan">ẢNH SCAN — cần OCR</span>`
      : `<span class="badge badge-ok">OK</span>`;
    const err = f.err && !f.isScanned ? ` <span class="badge badge-scan">lỗi</span>` : "";
    div.innerHTML = `<span class="name" title="${esc(f.path)}">${esc(f.name)}</span>
      <span class="info">${f.numPages} trang · ${f.textLen} ký tự</span> ${badge}${err}`;
    box.appendChild(div);
  });
}

/* ---- Auto-detect schema ---- */
$("btnAutoDetect").addEventListener("click", async () => {
  const sample = state.files[0];
  if (!sample) { toast("warn", "Hãy chọn ít nhất 1 file PDF làm mẫu"); return; }
  if (sample.isScanned) { toast("err", "File mẫu là PDF ảnh scan, không có văn bản để phân tích"); return; }
  $("btnAutoDetect").disabled = true;
  toast("info", "AI đang phân tích file mẫu để đề xuất bộ trường…");
  try {
    const fields = await App.AutoDetectSchema(sample.path);
    if (fields && fields.length) {
      state.fields = fields;
      renderFieldRows();
      toast("ok", `AI đề xuất ${fields.length} trường — hãy rà soát và chỉnh sửa`);
    }
  } catch (e) { toast("err", String(e)); }
  $("btnAutoDetect").disabled = false;
});

/* ---- Bảng trường: thêm/sửa/xóa ---- */
$("btnAddField").addEventListener("click", () => {
  state.fields.push({ name: "", key: "", description: "", required: false });
  renderFieldRows();
});

$("btnSaveSchema").addEventListener("click", async () => {
  collectFieldRows();
  if (!state.fields.length) { toast("warn", "Chưa có trường nào để lưu"); return; }
  try { await App.SaveSchemaTemplate(state.fields); } catch (e) { toast("err", String(e)); }
});

$("btnLoadSchema").addEventListener("click", async () => {
  try {
    const fields = await App.LoadSchemaTemplate();
    if (fields && fields.length) {
      state.fields = fields;
      renderFieldRows();
      toast("ok", `Đã nạp ${fields.length} trường từ mẫu cấu hình`);
    }
  } catch (e) { toast("err", String(e)); }
});

function renderFieldRows() {
  const tb = $("fieldRows");
  tb.innerHTML = "";
  state.fields.forEach((f, i) => {
    const tr = document.createElement("tr");
    tr.innerHTML = `
      <td><input type="text" data-i="${i}" data-f="name" value="${esc(f.name)}" placeholder="Tên hiển thị"></td>
      <td><input type="text" data-i="${i}" data-f="key" value="${esc(f.key)}" placeholder="ten_bien"></td>
      <td><textarea data-i="${i}" data-f="description" rows="1" placeholder="Mô tả / quy tắc nhận diện">${esc(f.description)}</textarea></td>
      <td style="text-align:center"><input type="checkbox" data-i="${i}" data-f="required" ${f.required ? "checked" : ""}></td>
      <td><button class="btn btn-danger btn-sm" data-del="${i}" title="Xóa trường">✕</button></td>`;
    tb.appendChild(tr);
  });
  tb.querySelectorAll("input,textarea").forEach((el) => {
    el.addEventListener("change", () => {
      const i = +el.dataset.i, f = el.dataset.f;
      if (f === "required") state.fields[i][f] = el.checked;
      else state.fields[i][f] = el.value;
      if (f === "name" && !state.fields[i].key && el.value) {
        state.fields[i].key = el.value.normalize("NFD").replace(/[\u0300-\u036f]/g, "")
          .replace(/đ/g, "d").replace(/Đ/g, "D")
          .toLowerCase().replace(/[^a-z0-9]+/g, "_").replace(/^_+|_+$/g, "");
        renderFieldRows();
      }
    });
  });
  tb.querySelectorAll("[data-del]").forEach((el) => {
    el.addEventListener("click", () => {
      state.fields.splice(+el.dataset.del, 1);
      renderFieldRows();
    });
  });
}

function collectFieldRows() {
  $("fieldRows").querySelectorAll("input,textarea").forEach((el) => {
    const i = +el.dataset.i, f = el.dataset.f;
    if (!state.fields[i]) return;
    if (f === "required") state.fields[i][f] = el.checked;
    else state.fields[i][f] = el.value;
  });
}

/* ---- Chạy trích xuất ---- */
$("btnRunExtract").addEventListener("click", () => {
  collectFieldRows();
  const note = $("extractNote").value.trim();
  const files = state.files.filter((f) => !f.isScanned).map((f) => f.path);
  if (!files.length) { toast("warn", "Không có file PDF hợp lệ nào (file scan bị loại)"); return; }
  if (!state.fields.length) { toast("warn", "Hãy định nghĩa ít nhất 1 trường dữ liệu"); return; }
  $("btnRunExtract").disabled = true;
  setProgress("extractProgressWrap", "extractBar", "extractProgressText", 0, "Bắt đầu…");
  App.RunExtraction(files, state.fields, note);
});

/* ---- Bảng kết quả ---- */
function renderResults() {
  $("btnRunExtract").disabled = false;
  const wrap = $("resultWrap");
  const table = $("resultTable");
  if (!state.rows.length) { wrap.hidden = true; return; }
  wrap.hidden = false;

  const head = ["#", "File", ...state.fields.map((f) => f.name || f.key), "Ghi chú"];
  let html = "<thead><tr>" + head.map((h) => `<th>${esc(h)}</th>`).join("") + "</tr></thead><tbody>";
  state.rows.forEach((row, i) => {
    html += `<tr><td>${i + 1}</td><td title="${esc(row.path)}">${esc(row.file)}</td>`;
    state.fields.forEach((f) => { html += `<td>${esc(row.data[f.key] ?? "")}</td>`; });
    html += `<td>${esc(row.err)}</td></tr>`;
  });
  html += "</tbody>";
  table.innerHTML = html;
}

/* ---- Xuất Excel ---- */
$("btnExportExcel").addEventListener("click", async () => {
  collectFieldRows();
  try {
    const p = await App.ExportExcel(state.fields, state.rows);
    if (p) toast("ok", "Đã lưu: " + p);
  } catch (e) { toast("err", String(e)); }
});

/* ---- Gửi sang Tab 2 ---- */
$("btnSendToTab2").addEventListener("click", () => {
  if (!state.rows.length) { toast("warn", "Chưa có kết quả để gửi"); return; }
  const merged = {};
  state.rows.forEach((row, i) => {
    Object.entries(row.data || {}).forEach(([k, v]) => {
      if (v) { merged[k] = state.rows.length === 1 ? v : `${v}`; }
    });
    if (state.rows.length > 1) merged["file_" + (i + 1)] = row.file;
  });
  state.dataJSON = JSON.stringify(merged, null, 2);
  $("dataJSON").value = state.dataJSON;
  document.querySelector('[data-tab="tab2"]').click();
  toast("ok", "Đã chuyển dữ liệu sang Tab 2");
});

/* ============================================================
 * TAB 2 — Mẫu .docx + AI soạn thảo
 * ============================================================ */

$("btnImportTemplate").addEventListener("click", async () => {
  try {
    const info = await App.ImportDocxTemplate();
    if (!info) return;
    state.template = info;
    state.values = {};
    $("templateInfo").innerHTML = `<b>${esc(info.name)}</b> — phát hiện <b>${info.vars.length}</b> biến giữ chỗ.`;
    const chips = $("templateVars");
    chips.innerHTML = info.vars.map((v) =>
      `<span class="chip-var" title="${esc(v.context)}">{{${esc(v.name)}}} × ${v.count}</span>`).join("");
    renderPreview();
    toast("ok", `Đã quét ${info.vars.length} biến trong mẫu`);
  } catch (e) { toast("err", String(e)); }
});

$("btnGenerateDoc").addEventListener("click", () => {
  if (!state.template) { toast("warn", "Hãy import mẫu .docx trước"); return; }
  const note = $("composeNote").value.trim();
  const dataJSON = $("dataJSON").value.trim();
  $("btnGenerateDoc").disabled = true;
  setProgress("docgenProgressWrap", "docgenBar", "docgenProgressText", 0, "Chuẩn bị…");
  App.GenerateDocContent(state.template.path, dataJSON, note, state.values);
});

function renderPreview() {
  const wrap = $("previewWrap");
  const list = $("previewList");
  if (!state.template) return;
  const vars = state.template.vars;
  if (!vars.length) return;

  wrap.className = "hint";
  wrap.textContent = "Sửa trực tiếp nội dung từng biến — định dạng font/khung/bảng của mẫu sẽ được giữ nguyên khi xuất.";
  list.innerHTML = "";
  vars.forEach((v) => {
    const item = document.createElement("div");
    item.className = "preview-item";
    const val = state.values[v.name] || "";
    item.innerHTML = `
      <label><span>{{${esc(v.name)}}} <small>× ${v.count}</small></span><small>${esc(v.context.slice(0, 70))}…</small></label>
      <textarea data-key="${esc(v.name)}" rows="3">${esc(val)}</textarea>`;
    list.appendChild(item);
  });
  list.querySelectorAll("textarea").forEach((ta) => {
    ta.addEventListener("change", () => { state.values[ta.dataset.key] = ta.value; });
  });
}

$("btnExportDocx").addEventListener("click", async () => {
  if (!state.template) { toast("warn", "Chưa chọn mẫu .docx"); return; }
  $("previewList").querySelectorAll("textarea").forEach((ta) => {
    state.values[ta.dataset.key] = ta.value;
  });
  if (!Object.keys(state.values).length) { toast("warn", "Chưa có nội dung để xuất"); return; }
  $("btnExportDocx").disabled = true;
  try {
    const p = await App.ExportDocx(state.template.path, state.values);
    if (p) toast("ok", "Đã xuất file Word: " + p);
  } catch (e) { toast("err", String(e)); }
  $("btnExportDocx").disabled = false;
});

/* ============================================================
 * TAB 3 — Browser Agent
 * ============================================================ */

$("btnBrowserStart").addEventListener("click", () => {
  const url = $("browserUrl").value.trim();
  const goal = $("browserGoal").value.trim();
  $("browserLog").innerHTML = "";
  browserLogAppend(`MỤC TIÊU: ${goal}\nURL: ${url}`, "step-dom", true);
  if (App.BrowserStart(url, goal)) {
    $("btnBrowserStart").disabled = true;
    $("btnBrowserStop").disabled = false;
  }
});

$("btnBrowserStop").addEventListener("click", () => App.BrowserStop());

function browserLogStep(st) {
  const el = $("browserLog");
  const div = document.createElement("div");
  div.className = "step";
  let html = `<div><span class="step-n">BƯỚC ${st.n}</span>`;
  if (st.title) html += ` · <b>${esc(st.title)}</b>`;
  html += ` · ${st.elements} phần tử DOM</div>`;
  if (st.dom) {
    html += `<div class="step-dom" title="DOM rút gọn đã gửi cho AI">${esc(st.dom.slice(0, 220))}…</div>`;
  }
  if (st.err) {
    html += `<div class="step-err">LỖI: ${esc(st.err)}</div>`;
  } else {
    html += `<div>LỆNH: <span class="step-action">${esc(JSON.stringify(st.action))}</span></div>`;
    html += `<div>KẾT QUẢ: <span class="step-result">${esc(st.result)}</span></div>`;
  }
  div.innerHTML = html;
  el.appendChild(div);
  el.scrollTop = el.scrollHeight;
}

function browserLogAppend(text, cls, prependBreak) {
  if (!text) return;
  const el = $("browserLog");
  const div = document.createElement("div");
  div.className = "step";
  div.innerHTML = `<span class="${cls}">${esc(text)}</span>`;
  el.appendChild(div);
  el.scrollTop = el.scrollHeight;
}

/* ---------------- Khởi động ---------------- */
(async () => {
  try {
    const info = await App.GetAppInfo();
    $("appVersion").textContent = "v" + info.version;
  } catch (e) { /* bỏ qua */ }
  // Trạng thái model sẽ được cập nhật qua sự kiện ai:status từ backend
})();
