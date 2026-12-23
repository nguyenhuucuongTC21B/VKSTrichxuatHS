/* ============================================================
 * VKSTrichxuatHS — logic giao diện (Vanilla JS, không framework)
 * Gọi backend Go qua window.go.main.App.<method>()
 * Nhận sự kiện nền qua window.runtime.EventsOn(...)
 * (Dùng optional chaining để trang vẫn render được khi xem ngoài Wails.)
 *
 * Quy trình làm việc 4 bước (kế thừa nguyên tắc từ dự án viocr):
 *   1) Nguồn dữ liệu → 2) Mẫu & nội dung → 3) Kiểm tra & xuất → 4) Công cụ
 * Nguyên tắc khoa học áp dụng:
 *   - Mỗi bước có TIÊU CHÍ NGHIỆM THU đo được (ribbon + bảng kiểm Bước 3.1).
 *   - Mọi thay đổi đều ghi NHẬT KÝ — không thao tác im lặng.
 *   - Sản phẩm xuất ra được HẬU KIỂM (quét biến sót) bằng số liệu cụ thể.
 *   - File scan qua OCR đều được CHẤM chất lượng (tỉ lệ âm tiết ≥ 85%).
 *   - AI nhận diện chạy trên 2 NHÁNH nguồn: lớp văn bản hoặc nội dung OCR.
 * ============================================================ */
"use strict";

const App = (window.go && window.go.main.App) || {};
const rt = window.runtime || { EventsOn: () => {} };

/* ---------------- Trạng thái toàn cục ---------------- */
const state = {
  files: [],        // [{path, name, numPages, textLen, isScanned, err}]
  fields: [],       // [{name, key, description, required}]
  rows: [],         // kết quả trích xuất [{file, path, data, raw, err}]
  template: null,   // {path, name, vars:[{name,count,context}]}
  values: {},       // key -> nội dung đã soạn (preview editable)
  deleted: new Set(), // các biến người dùng đã xóa (loại khỏi file xuất)
  preview: null,    // cấu trúc trang mẫu từ GetTemplatePreview (xem trước Word)
  dataJSON: "",     // dữ liệu nguồn cho Bước 2
  aiSt: null,       // trạng thái AI engine lần cuối nhận được (sự kiện ai:status)
  log: [],          // nhật ký phiên [{t, text}] — mới nhất đầu
  exportInfo: null, // {path, leftovers:[], verifyOk, ms} hậu kiểm lần xuất gần nhất
  viocr: null,      // {found, path, version} trạng thái engine OCR viocr
  ocrMeta: {},      // path -> {pages, ms, ratio, textLen, docx} kết quả OCR đã chạy
  ocrRunning: false,
};

/* ---------------- Tiện ích DOM ---------------- */
const $ = (id) => document.getElementById(id);
const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const basename = (p) => String(p || "").split(/[\\/]/).pop();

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

/* ============================================================
 * NHẬT KÝ PHIÊN — nguyên tắc "mọi thay đổi đều ghi log, không
 * thao tác im lặng" (kế thừa bộ hiệu chỉnh có kiểm soát của viocr).
 * ============================================================ */
function logAction(text) {
  const d = new Date();
  const t = d.toLocaleTimeString("vi-VN", { hour12: false });
  state.log.unshift({ t, text });
  if (state.log.length > 200) state.log.length = 200;
  $("logCount").textContent = state.log.length;
}

function renderLogModal() {
  const rows = state.log.map((e) =>
    `<tr><td class="log-time">${esc(e.t)}</td><td>${esc(e.text)}</td></tr>`).join("");
  $("modalBody").innerHTML = state.log.length
    ? `<table class="log-table"><thead><tr><th style="width:90px">Thời gian</th><th>Hành động</th></tr></thead><tbody>${rows}</tbody></table>`
    : `<p class="hint">Phiên làm việc chưa có thao tác nào được ghi lại.</p>`;
}

/* ============================================================
 * RIBBON QUY TRÌNH — mỗi bước có tiêu chí nghiệm thu đo được.
 * Trạng thái: ok (đạt) / warn (cảnh báo) / none (chưa làm).
 * ============================================================ */
function setStep(i, cls, text) {
  const el = $("pstep" + i);
  el.textContent = text;
  el.closest(".pstep").classList.remove("ok", "warn");
  if (cls !== "none") el.closest(".pstep").classList.add(cls);
}

// File dùng được cho trích xuất = có lớp văn bản HOẶC đã OCR xong.
function usableFile(f) { return !f.isScanned || !!state.ocrMeta[f.path]; }

function pipeline() {
  /* Bước 1 — Nguồn dữ liệu: đạt khi có kết quả trích xuất */
  const usable = state.files.filter(usableFile).length;
  const s1cls = state.rows.length ? "ok" : (usable ? "warn" : (state.files.length ? "warn" : "none"));
  const ocrCnt = state.files.filter((f) => f.isScanned && state.ocrMeta[f.path]).length;
  const s1txt = state.rows.length
    ? `${state.rows.length} kết quả`
    : (usable ? `${usable} file${ocrCnt ? ` (${ocrCnt} đã OCR)` : ""}, chưa chạy` : "chưa chọn PDF");
  setStep(1, s1cls, s1txt);

  /* Bước 2 — Mẫu & nội dung: đạt khi mọi biến còn giữ đều có nội dung */
  const vars = state.template ? state.template.vars : [];
  const kept = vars.filter((v) => !state.deleted.has(v.name));
  const filled = kept.filter((v) => String(state.values[v.name] ?? "").trim()).length;
  const s2cls = !state.template ? "none" : (kept.length && filled === kept.length ? "ok" : "warn");
  const s2txt = !state.template
    ? "chưa import mẫu"
    : `${filled}/${kept.length} biến · ${state.deleted.size} đã xóa`;
  setStep(2, s2cls, s2txt);

  /* Bước 3 — Kiểm tra & xuất: đạt khi file xuất ra hậu kiểm 0 biến sót */
  const ex = state.exportInfo;
  const s3cls = !ex ? "none" : (!ex.verifyOk || ex.leftovers.length ? "warn" : "ok");
  const s3txt = !ex ? "chưa xuất" : (!ex.verifyOk ? "không hậu kiểm được" : (ex.leftovers.length ? `${ex.leftovers.length} biến sót` : "sạch ✓"));
  setStep(3, s3cls, s3txt);

  setStep(4, "none", "Browser Agent");
  renderPreflight();
}

/* ============================================================
 * BẢNG KIỂM TRƯỚC XUẤT (preflight, Bước 3.1) — 4 tiêu chí,
 * mỗi tiêu chí có bằng chứng cụ thể. Xuất chỉ bật khi mẫu có
 * sẵn và biến thiếu được người dùng XÁC NHẬN (không bỏ sót im lặng).
 * ============================================================ */
function renderPreflight() {
  const box = $("preflightList");
  if (!box) return;
  const vars = state.template ? state.template.vars : [];
  const kept = vars.filter((v) => !state.deleted.has(v.name));
  const missing = kept.filter((v) => !String(state.values[v.name] ?? "").trim());
  const items = [];
  const ic = { ok: "✓", warn: "!", bad: "✕" };

  /* 1 — Nguồn dữ liệu */
  const scanCnt = state.files.filter((f) => f.isScanned && !state.ocrMeta[f.path]).length;
  const usableCnt = state.files.filter(usableFile).length;
  if (state.rows.length) {
    const okCnt = state.rows.filter((r) => !r.err).length;
    items.push(["ok", "Nguồn dữ liệu", `${state.rows.length} kết quả trích xuất, ${okCnt} không lỗi.`]);
  } else if (usableCnt) {
    items.push(scanCnt ? ["warn", "Nguồn dữ liệu", `${usableCnt} file dùng được, ${scanCnt} file scan chưa OCR — có thể chạy trích xuất phần dùng được trước.`]
                       : ["warn", "Nguồn dữ liệu", `${usableCnt} file đã chọn nhưng chưa chạy trích xuất.`]);
  } else {
    items.push(["warn", "Nguồn dữ liệu", "Chưa chọn PDF — soạn thảo vẫn hoạt động với dữ liệu nhập tay ở Bước 2.2."]);
  }

  /* 2 — Mẫu .docx */
  if (state.template) {
    items.push(["ok", "Mẫu .docx", `${state.template.name} — ${vars.length} biến, giữ ${kept.length}, đã xóa ${state.deleted.size}.`]);
  } else {
    items.push(["bad", "Mẫu .docx", "Chưa import mẫu ở Bước 2.1 — không thể xuất file Word."]);
  }

  /* 3 — Nội dung biến */
  if (!state.template) {
    items.push(["bad", "Nội dung biến", "Chưa có mẫu nên chưa soạn nội dung."]);
  } else if (!missing.length) {
    items.push(["ok", "Nội dung biến", `Đủ ${kept.length}/${kept.length} biến có nội dung (AI hoặc nhập tay).`]);
  } else {
    items.push(["warn", "Nội dung biến", `${missing.length}/${kept.length} biến chưa có nội dung — danh sách bên dưới.`]);
  }

  /* 4 — AI engine */
  const ai = state.aiSt;
  if (ai && ai.loaded) items.push(["ok", "AI engine", "Model đã nạp — có thể chạy soạn thảo và Browser Agent."]);
  else if (ai && ai.loading) items.push(["warn", "AI engine", "Đang nạp model trong nền — chờ chip trạng thái chuyển xanh."]);
  else items.push(["warn", "AI engine", "Model chưa nạp — AI soạn thảo chưa chạy được; xuất bằng giá trị đã nhập tay vẫn hoạt động."]);

  box.innerHTML = items.map(([cls, title, detail]) =>
    `<div class="chk ${cls}"><span class="ic">${ic[cls]}</span><span><b>${esc(title)}:</b> ${esc(detail)}</span></div>`).join("");

  /* Danh sách biến thiếu + xác nhận xuất bản nháp */
  $("missingWrap").hidden = !missing.length;
  $("missingVars").innerHTML = missing.map((v) =>
    `<span class="chip-var"><span class="chip-name">{{${esc(v.name)}}}</span><span class="chip-count">× ${v.count}</span></span>`).join("");

  const canExport = !!state.template && (!missing.length || $("confirmMissing").checked);
  $("btnExportDocx").disabled = !canExport;
}

function renderExportReport() {
  const el = $("exportReport");
  const ex = state.exportInfo;
  $("btnReverify").hidden = !ex || !ex.verifyOk;
  if (!ex) { el.hidden = true; return; }
  el.hidden = false;
  if (!ex.verifyOk) {
    el.className = "stats-line";
    el.innerHTML = "⚠ Không hậu kiểm được file vừa xuất — hãy kiểm tra thủ công trong Word.";
    return;
  }
  if (ex.leftovers.length) {
    el.className = "stats-line stats-warn";
    el.innerHTML = `⚠ <b>${ex.leftovers.length} biến còn sót</b> trong ${esc(basename(ex.path))}: ` +
      ex.leftovers.map((k) => `<code>{{${esc(k)}}}</code>`).join(" ") +
      " — hãy điền nội dung ở Bước 2.3 (hoặc xóa biến ở Bước 2.1) rồi xuất lại.";
  } else {
    el.className = "stats-line stats-ok";
    el.innerHTML = `✓ <b>Hậu kiểm đạt:</b> ${esc(basename(ex.path))} — 0 biến giữ chỗ còn sót (xong sau ${(ex.ms / 1000).toFixed(1)}s).`;
  }
}

/* ---------------- Sự kiện từ backend ---------------- */
rt.EventsOn("toast", (d) => toast(d.level, d.message));

rt.EventsOn("ai:status", (st) => {
  state.aiSt = st;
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
  pipeline();
});

rt.EventsOn("select:progress", (d) => {
  setProgress("selectProgressWrap", "selectBar", "selectProgressText",
    (d.index / d.total) * 100, `Đã đọc ${d.index}/${d.total}: ${d.file}`);
  if (d.index === d.total) setTimeout(() => setProgress("selectProgressWrap", "selectBar", "selectProgressText", null), 900);
});

let extractT0 = 0;
rt.EventsOn("extract:progress", (d) => {
  setProgress("extractProgressWrap", "extractBar", "extractProgressText",
    (d.index / d.total) * 100, `File ${d.index}/${d.total}: ${d.file}`);
  if (d.err) toast("warn", `${d.file}: ${d.err}`);
});

rt.EventsOn("extract:done", (d) => {
  state.rows = d.rows || [];
  setProgress("extractProgressWrap", "extractBar", "extractProgressText", null);
  renderResults();
  const errs = state.rows.filter((r) => r.err).length;
  const secs = ((Date.now() - extractT0) / 1000).toFixed(1);
  const st = $("extractStats");
  st.hidden = false;
  st.innerHTML = `📊 <b>Đo được:</b> ${state.rows.length} file · ${errs} lỗi · thời gian ${secs}s ` +
    `(trung bình ${(secs / Math.max(1, state.rows.length)).toFixed(1)}s/file). Sẵn sàng xuất Excel hoặc gửi sang Bước 2.`;
  logAction(`Trích xuất xong: ${state.rows.length} file (${errs} lỗi) trong ${secs}s`);
  toast("ok", `Trích xuất xong ${state.rows.length} file`);
  pipeline();
});

let docgenT0 = 0;
rt.EventsOn("docgen:progress", (d) => {
  setProgress("docgenProgressWrap", "docgenBar", "docgenProgressText",
    (d.done / Math.max(1, d.total)) * 100, `Biến ${d.done}/${d.total}: {{${d.name}}}`);
});

rt.EventsOn("docgen:done", (d) => {
  setProgress("docgenProgressWrap", "docgenBar", "docgenProgressText", null);
  $("btnGenerateDoc").disabled = false;
  if (d.err) { toast("err", d.err); logAction("AI soạn thảo LỖI: " + d.err); return; }
  state.values = d.values || {};
  renderPreview();
  renderWordPreview();
  const vars = state.template ? state.template.vars.filter((v) => !state.deleted.has(v.name)) : [];
  const filled = vars.filter((v) => String(state.values[v.name] ?? "").trim()).length;
  const secs = ((Date.now() - docgenT0) / 1000).toFixed(1);
  const st = $("docgenStats");
  st.hidden = false;
  st.innerHTML = `📊 <b>Đo được:</b> AI soạn ${Object.keys(state.values).length} biến (${filled}/${vars.length} biến còn giữ có nội dung) · thời gian ${secs}s · trung bình ${(secs / Math.max(1, vars.length)).toFixed(1)}s/biến.`;
  logAction(`AI soạn xong ${Object.keys(state.values).length} biến trong ${secs}s`);
  toast("ok", "AI đã soạn xong nội dung cho mẫu văn bản");
  pipeline();
});

rt.EventsOn("browser:step", (st) => browserLogStep(st));
rt.EventsOn("browser:done", (d) => {
  $("btnBrowserStart").disabled = false;
  $("btnBrowserStop").disabled = true;
  browserLogAppend(d.ok ? "" : (d.err || ""), "step-err", true);
  if (d.ok) browserLogAppend("— PHIÊN KẾT THÚC —", "step-n", true);
  logAction("Browser Agent kết thúc phiên");
});

/* ============================================================
 * OCR FILE SCAN QUA VIOCR (Bước 1.1) — ảnh trang → viocr.exe →
 * văn bản; chất lượng chấm bằng tỉ lệ âm tiết hợp lệ (≥85% đạt,
 * ngưỡng phân loại trang của viocr). Tích chọn "Xuất Word sau OCR"
 * → viocr tự viết <tên file>-ocr.docx cạnh file PDF (cờ --docx);
 * nút 📄 Word ở từng file xuất lại từ nội dung OCR đã có.
 * ============================================================ */
async function refreshViocr() {
  try {
    const st = await App.ViocrStatus();
    renderViocrStatus(st);
  } catch (e) {
    renderViocrStatus(null);
  }
}

function renderViocrStatus(st) {
  state.viocr = st || null;
  const el = $("viocrStatus");
  if (st && st.found) {
    el.textContent = `✓ sẵn sàng${st.version ? " — " + st.version : ""} · ${st.path ? basename(st.path) : ""}`;
    el.className = "ocr-status ocr-ok";
  } else {
    el.textContent = "chưa tìm thấy — đặt viocr.exe cạnh VKSTrichxuatHS.exe hoặc nhấn Chọn";
    el.className = "ocr-status ocr-bad";
  }
  updateOcrButtons();
}

function updateOcrButtons() {
  const scans = state.files.filter((f) => f.isScanned && !state.ocrMeta[f.path]);
  const ocrCnt = state.files.filter((f) => state.ocrMeta[f.path]).length;
  $("ocrBar").hidden = !state.files.some((f) => f.isScanned);
  $("btnOcrAll").disabled = state.ocrRunning || !state.viocr || !state.viocr.found || !scans.length;
  $("btnOcrAll").textContent = state.ocrRunning ? "⏳ Đang OCR…" : `OCR ${scans.length} file scan`;
  // Gộp Word hồ sơ: cần ≥ 2 file đã OCR (v1.1.4).
  const mergeBtn = $("btnMergeWord");
  mergeBtn.disabled = state.ocrRunning || ocrCnt < 2;
  mergeBtn.title = ocrCnt < 2
    ? "Cần ít nhất 2 file đã OCR để gộp thành 1 hồ sơ Word"
    : `Gộp nội dung OCR của ${ocrCnt} file thành 1 hồ sơ Word`;
}

async function startOcr(paths) {
  if (state.ocrRunning) { toast("warn", "Đang OCR file khác — chờ hoàn tất"); return; }
  if (!state.viocr || !state.viocr.found) { toast("err", "Chưa có viocr.exe — hãy đặt cạnh VKSTrichxuatHS.exe hoặc nhấn 'Chọn viocr.exe…'"); return; }
  state.ocrRunning = true;
  updateOcrButtons();
  setProgress("ocrProgressWrap", "ocrBarFill", "ocrProgressText", 0, "Chuẩn bị trích ảnh trang…");
  try {
    await App.OcrScanned(paths, $("ocrWord").checked);
  } catch (e) {
    toast("err", String(e));
    state.ocrRunning = false;
    updateOcrButtons();
    setProgress("ocrProgressWrap", "ocrBarFill", "ocrProgressText", null);
  }
}

rt.EventsOn("ocr:progress", (d) => {
  // {file, page, pages, fileIndex, fileTotal, phase} — phase: extract|ocr|cache
  const pct = ((d.fileIndex + (d.page - 0.5) / Math.max(1, d.pages)) / Math.max(1, d.fileTotal)) * 100;
  const txt = d.phase === "extract" ? `Trích ảnh trang ${d.page}/${d.pages}: ${basename(d.file)}`
    : d.phase === "cache" ? `Đã dùng kết quả OCR trong cache: ${basename(d.file)}`
    : `OCR trang ${d.page}/${d.pages}: ${basename(d.file)}`;
  setProgress("ocrProgressWrap", "ocrBarFill", "ocrProgressText", pct, txt);
});

rt.EventsOn("ocr:done", (d) => {
  // {file, path, ok, pages, ms, ratio, textLen, docx, cached, err}
  state.ocrRunning = false;
  setProgress("ocrProgressWrap", "ocrBarFill", "ocrProgressText", null);
  const f = state.files.find((x) => x.path === d.path);
  if (d.ok) {
    state.ocrMeta[d.path] = { pages: d.pages, ms: d.ms, ratio: d.ratio, textLen: d.textLen, docx: d.docx || "", cached: !!d.cached };
    if (f) { f.numPages = d.pages; f.textLen = d.textLen; }
    const pct = Math.round((d.ratio || 0) * 100);
    const secs = ((d.ms || 0) / 1000).toFixed(1);
    const wordTxt = d.docx ? ` · Word: ${basename(d.docx)}` : "";
    if (d.cached) {
      // Cache hit (v1.1.4): file giống hệt đã OCR ở phiên trước — không OCR lại.
      toast("ok", `${basename(d.file)}: dùng kết quả OCR đã lưu trong cache (${d.pages} trang · chất lượng ${pct}%) — không OCR lại${wordTxt}`);
      logAction(`OCR cache hit ${basename(d.file)}: ${d.pages} trang · ${pct}% · 0s (không OCR lại)${wordTxt}`);
    } else if ((d.ratio || 0) >= 0.85) {
      toast("ok", `OCR xong ${basename(d.file)}: ${d.pages} trang · ${secs}s · chất lượng ${pct}% (đạt ≥85%)${wordTxt}`);
      logAction(`OCR xong ${basename(d.file)}: ${d.pages} trang · ${secs}s · âm tiết hợp lệ ${pct}%${wordTxt}`);
    } else {
      toast("warn", `OCR xong ${basename(d.file)} nhưng chất lượng THẤP: ${pct}% < 85% — bản scan có thể mờ/nghiêng, cân nhắc scan lại${wordTxt}`);
      logAction(`OCR xong ${basename(d.file)} (chất lượng thấp ${pct}%): ${d.pages} trang · ${secs}s${wordTxt}`);
    }
  } else {
    toast("err", `OCR lỗi ${basename(d.file)}: ${d.err}`);
    logAction(`OCR LỖI ${basename(d.file)}: ${d.err}`);
  }
  renderFileList();
  updateOcrButtons();
  pipeline();
});

$("btnOcrAll").addEventListener("click", () => {
  const paths = state.files.filter((f) => f.isScanned && !state.ocrMeta[f.path]).map((f) => f.path);
  if (!paths.length) { toast("warn", "Không còn file scan nào cần OCR"); return; }
  startOcr(paths);
});

// Gộp Word hồ sơ (v1.1.4): gộp nội dung OCR của các file đã OCR thành 1
// file Word — mỗi file là 1 phần có tiêu đề "Phần n — tên file".
$("btnMergeWord").addEventListener("click", async () => {
  const paths = state.files.filter((f) => state.ocrMeta[f.path]).map((f) => f.path);
  if (paths.length < 2) { toast("warn", "Cần ít nhất 2 file đã OCR để gộp"); return; }
  $("btnMergeWord").disabled = true;
  try {
    const p = await App.MergeOcrWord(paths);
    if (p) {
      toast("ok", "Đã gộp " + paths.length + " file OCR thành 1 hồ sơ Word: " + basename(p));
      logAction("Gộp Word hồ sơ từ " + paths.length + " file OCR: " + basename(p));
      try { await App.OpenPath(p); } catch (e) { /* mở file lỗi — đã lưu */ }
    }
  } catch (e) { toast("err", String(e)); }
  updateOcrButtons();
});

$("btnPickViocr").addEventListener("click", async () => {
  try {
    const st = await App.SelectViocrExe();
    if (st && st.path) logAction("Cấu hình viocr: " + st.path);
    renderViocrStatus(st);
    if (st && st.found) toast("ok", "Đã nhận engine OCR viocr" + (st.version ? " " + st.version : ""));
  } catch (e) { toast("err", String(e)); }
});

// Xuất (và mở) file Word từ nội dung OCR đã có của 1 file — không OCR lại.
async function exportOcrWord(path) {
  try {
    const p = await App.ExportOcrWord(path);
    if (p) {
      state.ocrMeta[path].docx = p;
      toast("ok", "Đã xuất Word: " + basename(p));
      logAction("Xuất Word từ nội dung OCR: " + basename(p));
      renderFileList();
      try { await App.OpenPath(p); } catch (e) { /* mở file lỗi — đã lưu, người dùng tự mở */ }
    }
  } catch (e) { toast("err", String(e)); }
}

/* ============================================================
 * Chuyển tab (tab button + ribbon + phím tắt dùng chung)
 * ============================================================ */
function switchTab(name) {
  document.querySelectorAll(".tab").forEach((b) => b.classList.toggle("active", b.dataset.tab === name));
  document.querySelectorAll(".tab-panel").forEach((p) => p.classList.toggle("active", p.id === name));
  document.querySelectorAll(".pstep").forEach((s) => s.classList.toggle("cur", s.dataset.tab === name));
  if (name === "tab3") renderPreflight();
  fitWordPage(); // khung giấy vừa được hiện lại — cần đo lại kích thước
}

document.querySelectorAll(".tab").forEach((btn) => {
  btn.addEventListener("click", () => switchTab(btn.dataset.tab));
});
document.querySelectorAll(".pstep").forEach((btn) => {
  btn.addEventListener("click", () => switchTab(btn.dataset.tab));
});

/* Phím tắt: F1 hướng dẫn, Ctrl+1..4 chuyển tab, Esc đóng modal */
document.addEventListener("keydown", (e) => {
  if (e.key === "F1") { e.preventDefault(); openModal("guide"); return; }
  if (e.key === "Escape" && !$("modalWrap").hidden) { closeModal(); return; }
  if (e.ctrlKey && ["1", "2", "3", "4"].includes(e.key)) {
    e.preventDefault();
    switchTab("tab" + e.key);
  }
});

/* ============================================================
 * MODAL CHUNG — Hướng dẫn / Nhật ký
 * ============================================================ */
const GUIDE_HTML = `
<p><b>VKSTrichxuatHS</b> soạn thảo văn bản theo <b>quy trình 4 bước</b> có tiêu chí nghiệm thu — mỗi bước phải đạt tiêu chí đo được mới chuyển bước, mọi thay đổi đều ghi vào Nhật ký.</p>
<h3>Quy trình</h3>
<ul>
  <li><b>Bước 1 — Nguồn dữ liệu:</b> chọn PDF → định nghĩa bộ trường (AI đề xuất trên 2 nhánh nguồn: lớp văn bản hoặc nội dung OCR) → chạy trích xuất → xuất Excel. File <b>ảnh scan</b> được OCR offline bằng viocr (kèm chấm chất lượng âm tiết ≥ 85% và xuất Word).</li>
  <li><b>Bước 2 — Mẫu &amp; nội dung:</b> import mẫu .docx chứa <code>{{ten_bien}}</code> → gửi dữ liệu từ Bước 1 → AI soạn nội dung từng biến, sửa tay trực tiếp.</li>
  <li><b>Bước 3 — Kiểm tra &amp; xuất:</b> bảng kiểm 4 tiêu chí (nguồn / mẫu / nội dung / AI) → xem trước trang giấy → xuất Word. Sau khi xuất, phần mềm <b>quét lại file</b> và báo số biến còn sót — không bỏ sót im lặng.</li>
  <li><b>Bước 4 — Browser Agent (công cụ phụ):</b> tự động hoá thao tác trên Chrome/Edge bằng AI, phục vụ cập nhật dữ liệu lên cổng thông tin.</li>
</ul>
<h3>OCR file scan bằng viocr</h3>
<ul>
  <li>Engine OCR là <b>viocr</b> (cùng tác giả, offline 100%): đặt <code>viocr.exe</code> cạnh <code>VKSTrichxuatHS.exe</code> — phần mềm tự tìm; không thấy thì nhấn "Chọn viocr.exe…".</li>
  <li>Phần mềm tự trích ảnh từng trang scan trong PDF rồi đưa cho viocr nhận dạng (PP-OCRv5 + VietOCR, hỗ trợ seq2seq/transformer).</li>
  <li>Kết quả được <b>chấm chất lượng</b> bằng tỉ lệ âm tiết tiếng Việt hợp lệ trên từ điển 18.778 âm tiết: <b>≥ 85% đạt</b> (ngưỡng phân loại trang của viocr); thấp hơn sẽ cảnh báo để bạn scan lại.</li>
  <li><b>Xuất Word sau OCR:</b> tích chọn "📄 Xuất Word sau OCR" (mặc định bật) — file <code>ten-file-ocr.docx</code> chứa toàn bộ nội dung nhận dạng xuất ra cạnh file PDF ngay sau khi OCR xong. Nút <b>📄 Word</b> ở từng file cho xuất lại (từ nội dung OCR đã có, không OCR lần nữa) và mở file.</li>
  <li><b>Cache OCR theo hash (mới ở 1.1.4):</b> kết quả OCR được lưu theo "vân tay" SHA-256 của file PDF — phiên làm việc sau, file giống hệt sẽ dùng lại kết quả có sẵn, <b>không OCR lại</b> (nhanh gần như tức thì). Cache tự vô hiệu khi bạn nâng cấp phần mềm hoặc engine viocr (OCR lại để có chất lượng mới).</li>
  <li><b>Gộp Word hồ sơ (mới ở 1.1.4):</b> nút "📚 Gộp Word hồ sơ" gộp nội dung OCR của mọi file đã OCR thành <b>một tài liệu</b> — mỗi file là một phần với tiêu đề in đậm "Phần n — tên file", ngắt trang giữa các phần.</li>
  <li>Sau OCR, file scan dùng được như PDF thường: AI nhận diện bộ trường, chạy trích xuất, xuất Excel, gửi sang Bước 2.</li>
</ul>
<h3>AI nhận diện trên 2 nhánh nguồn</h3>
<ul>
  <li><b>Nhánh ① — PDF có lớp văn bản:</b> AI trích chữ trực tiếp từ PDF born-digital (như thường lệ).</li>
  <li><b>Nhánh ② — PDF scan đã OCR:</b> AI dùng nội dung nhận dạng của viocr; chọn file mẫu bằng dropdown ở Bước 1.2 (file nguồn OCR có nhãn "nguồn OCR ✓").</li>
  <li>Cả 2 nhánh cho cùng luồng: bộ trường → chạy lọc hàng loạt → xuất Excel / gửi Bước 2. Với nguồn OCR nên rà soát kết quả kỹ hơn (chất lượng phụ thuộc bản scan).</li>
</ul>
<h3>Nguyên tắc làm việc</h3>
<ul>
  <li><b>Không thao tác im lặng:</b> xóa/khôi phục biến, AI soạn, OCR, xuất file… đều được ghi log (nút 🕘 ở thanh tab, tối đa 200 dòng gần nhất).</li>
  <li><b>Biến thiếu nội dung phải được xác nhận:</b> danh sách đỏ ở Bước 3.1; muốn xuất bản nháp thì phải tick "Tôi đã xem xét…" — phần mềm không tự bỏ qua.</li>
  <li><b>Đo bằng số:</b> thời gian, số file lỗi, số biến đã soạn, số biến sót sau xuất, chất lượng OCR % đều hiển thị ngay trong giao diện.</li>
  <li><b>100% cục bộ:</b> model AI và OCR chạy trên máy, dữ liệu hồ sơ không rời khỏi máy.</li>
</ul>
<h3>Phím tắt</h3>
<ul>
  <li><span class="kbd">Ctrl</span>+<span class="kbd">1..4</span> — chuyển nhanh giữa các bước.</li>
  <li><span class="kbd">F1</span> — mở hướng dẫn này · <span class="kbd">Esc</span> — đóng cửa sổ.</li>
</ul>
<h3>Lưu ý kỹ thuật</h3>
<ul>
  <li>Model GGUF đặt cạnh file exe (nút "Chọn model…" để nạp file khác).</li>
  <li>Nhật ký đầy đủ của engine ghi tại <code>%AppData%\\VKSTrichxuatHS\\app.log</code>.</li>
</ul>`;

function openModal(kind) {
  if (kind === "guide") {
    $("modalTitle").textContent = "Hướng dẫn quy trình làm việc";
    $("modalBody").innerHTML = GUIDE_HTML;
    $("modalBody").className = "guide";
  } else {
    $("modalTitle").textContent = "Nhật ký phiên làm việc";
    $("modalBody").className = "";
    renderLogModal();
  }
  $("modalWrap").hidden = false;
}
function closeModal() { $("modalWrap").hidden = true; }

$("btnGuide").addEventListener("click", () => openModal("guide"));
$("btnLog").addEventListener("click", () => openModal("log"));
$("modalClose").addEventListener("click", closeModal);
$("modalOk").addEventListener("click", closeModal);
$("modalWrap").addEventListener("click", (e) => { if (e.target === $("modalWrap")) closeModal(); });

/* ============================================================
 * Bước 1 — PDF + trường dữ liệu + OCR + trích xuất
 * ============================================================ */

/* ---- Chọn file PDF ---- */
$("btnSelectPdfs").addEventListener("click", async () => {
  try {
    const metas = await App.SelectPdfs();
    if (!metas || !metas.length) return;
    state.files = metas;
    renderFileList();
    logAction(`Chọn ${metas.length} file PDF`);
    refreshViocr();
    pipeline();
  } catch (e) { toast("err", String(e)); }
});

function renderFileList() {
  const box = $("pdfList");
  box.innerHTML = "";
  state.files.forEach((f) => {
    const ocr = state.ocrMeta[f.path];
    let badge, extra = "";
    if (ocr) {
      badge = `<span class="badge badge-ok">OCR ✓ ${Math.round((ocr.ratio || 0) * 100)}%</span>`;
      extra = ` (sau OCR: ${ocr.textLen} ký tự · ${(ocr.ms / 1000).toFixed(1)}s${ocr.docx ? " · Word ✓" : ""})`;
    } else if (f.isScanned) {
      badge = `<span class="badge badge-scan">ẢNH SCAN — cần OCR</span>`;
    } else {
      badge = f.err ? ` <span class="badge badge-scan">lỗi</span>` : `<span class="badge badge-ok">OK</span>`;
    }
    const div = document.createElement("div");
    div.className = "file-item";
    const ocrBtn = (f.isScanned && !ocr)
      ? `<button class="btn btn-sm btn-ocr" data-ocr="${esc(f.path)}" title="Trích ảnh từng trang + OCR offline bằng viocr" ${state.ocrRunning ? "disabled" : ""}>🔍 OCR</button>`
      : "";
    const wordBtn = ocr
      ? `<button class="btn btn-sm" data-word="${esc(f.path)}" title="Xuất lại file Word từ nội dung OCR đã có (không OCR lần nữa) rồi mở file">📄 Word</button>`
      : "";
    div.innerHTML = `<span class="name" title="${esc(f.path)}">${esc(f.name)}</span>
      <span class="info">${f.numPages} trang · ${f.textLen} ký tự${extra}</span> ${badge}${ocrBtn}${wordBtn}`;
    box.appendChild(div);
  });
  box.querySelectorAll("[data-ocr]").forEach((el) => {
    el.addEventListener("click", () => startOcr([el.dataset.ocr]));
  });
  box.querySelectorAll("[data-word]").forEach((el) => {
    el.addEventListener("click", () => exportOcrWord(el.dataset.word));
  });
  updateOcrButtons();
  populateDetectSamples();
}

/* ---- Dropdown chọn file mẫu cho AI nhận diện (2 nhánh nguồn) ---- */
function populateDetectSamples() {
  const sel = $("detectSample");
  const usable = state.files.filter(usableFile);
  const cur = sel.value;
  sel.innerHTML = usable.length
    ? usable.map((f, i) => {
        const ocr = state.ocrMeta[f.path];
        const tag = f.isScanned
          ? (ocr ? ` · nguồn OCR ✓ (${Math.round((ocr.ratio || 0) * 100)}%)` : " · scan")
          : " · lớp văn bản";
        return `<option value="${esc(f.path)}">${i + 1}. ${esc(f.name)}${tag}</option>`;
      }).join("")
    : `<option value="">— chưa có file dùng được (chọn PDF ở Bước 1.1) —</option>`;
  if (cur && usable.some((f) => f.path === cur)) sel.value = cur;
}

/* ---- Auto-detect schema: AI nhận diện trên nhánh nguồn đã chọn ---- */
$("btnAutoDetect").addEventListener("click", async () => {
  const samplePath = $("detectSample").value || (state.files.find(usableFile) || {}).path || "";
  const sample = state.files.find((f) => f.path === samplePath);
  if (!samplePath || !sample) { toast("warn", "Hãy chọn ít nhất 1 file PDF dùng được (có lớp văn bản hoặc đã OCR)"); return; }
  if (sample.isScanned) {
    toast("info", "File mẫu dùng NỘI DUNG OCR — nên rà soát kỹ kết quả nhận diện (chất lượng phụ thuộc bản scan)");
  }
  $("btnAutoDetect").disabled = true;
  toast("info", "AI đang phân tích file mẫu để đề xuất bộ trường…");
  try {
    const fields = await App.AutoDetectSchema(samplePath);
    if (fields && fields.length) {
      state.fields = fields;
      renderFieldRows();
      logAction(`AI đề xuất ${fields.length} trường từ ${basename(samplePath)}${sample.isScanned ? " (nguồn OCR)" : " (lớp văn bản)"}`);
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
  try {
    const p = await App.SaveSchemaTemplate(state.fields);
    if (p) logAction(`Lưu bộ mẫu ${state.fields.length} trường: ${basename(p)}`);
  } catch (e) { toast("err", String(e)); }
});

$("btnLoadSchema").addEventListener("click", async () => {
  try {
    const fields = await App.LoadSchemaTemplate();
    if (fields && fields.length) {
      state.fields = fields;
      renderFieldRows();
      logAction(`Nạp ${fields.length} trường từ mẫu cấu hình`);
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

/* ---- Chạy trích xuất (file dùng được = có text hoặc đã OCR) ---- */
$("btnRunExtract").addEventListener("click", () => {
  collectFieldRows();
  const note = $("extractNote").value.trim();
  const files = state.files.filter(usableFile).map((f) => f.path);
  const blocked = state.files.length - files.length;
  if (!files.length) { toast("warn", "Không có file dùng được nào — file scan hãy OCR trước"); return; }
  if (!state.fields.length) { toast("warn", "Hãy định nghĩa ít nhất 1 trường dữ liệu"); return; }
  if (blocked) toast("info", `Bỏ qua ${blocked} file scan chưa OCR`);
  $("btnRunExtract").disabled = true;
  extractT0 = Date.now();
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
    if (p) { toast("ok", "Đã lưu: " + p); logAction("Xuất Excel: " + basename(p)); }
  } catch (e) { toast("err", String(e)); }
});

/* ---- Gửi sang Bước 2 ---- */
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
  switchTab("tab2");
  toast("ok", "Đã chuyển dữ liệu sang Bước 2");
});

/* ============================================================
 * Bước 2 — Mẫu .docx + AI soạn thảo + chỉnh từng biến
 * ============================================================ */

/* ---- Chuẩn hoá tên biến (khớp normalize.Key phía Go) ---- */
function normKey(s) {
  return (s || "").trim().toLowerCase().normalize("NFD").replace(/[\u0300-\u036f]/g, "")
    .replace(/đ/g, "d")
    .replace(/[ \t\-\/.]+/g, "_").replace(/_+/g, "_").replace(/^_+|_+$/g, "");
}

/* ---- Import mẫu: quét biến + đọc cấu trúc trang cho xem trước Word ---- */
$("btnImportTemplate").addEventListener("click", async () => {
  try {
    const info = await App.ImportDocxTemplate();
    if (!info) return;
    state.template = info;
    state.values = {};
    state.deleted = new Set();
    state.exportInfo = null;
    renderChips();
    renderPreview();
    renderExportReport();
    try {
      state.preview = await App.GetTemplatePreview(info.path);
    } catch (e) {
      state.preview = null;
      toast("warn", "Không đọc được cấu trúc trang để xem trước Word: " + e);
    }
    setWordPaneVisible(true);
    renderWordPreview();
    logAction(`Import mẫu ${info.name} — phát hiện ${info.vars.length} biến`);
    toast("ok", `Đã quét ${info.vars.length} biến trong mẫu`);
    pipeline();
  } catch (e) { toast("err", String(e)); }
});

/* ---- Danh sách biến dạng chip, kèm nút xóa ✕ / khôi phục ↩ ---- */
function renderChips() {
  const vars = state.template ? state.template.vars : [];
  const kept = vars.filter((v) => !state.deleted.has(v.name));
  const del = vars.filter((v) => state.deleted.has(v.name));

  const box = $("templateVars");
  box.innerHTML = kept.map((v) =>
    `<span class="chip-var" title="${esc(v.context)}">` +
      `<span class="chip-name">{{${esc(v.name)}}}</span><span class="chip-count">× ${v.count}</span>` +
      `<button class="chip-del" data-del="${esc(v.name)}" title="Xóa biến này — sẽ bị loại khỏi file Word xuất ra">✕</button>` +
    `</span>`).join("");

  const delBox = $("deletedVars");
  delBox.innerHTML = del.map((v) =>
    `<span class="chip-var" title="${esc(v.context)}">` +
      `<span class="chip-name">{{${esc(v.name)}}}</span><span class="chip-count">× ${v.count}</span>` +
      `<button class="chip-restore" data-restore="${esc(v.name)}" title="Khôi phục biến này">↩</button>` +
    `</span>`).join("");
  $("deletedVarsWrap").hidden = del.length === 0;

  box.querySelectorAll("[data-del]").forEach((el) => {
    el.addEventListener("click", () => {
      state.deleted.add(el.dataset.del);
      logAction(`Xóa biến {{${el.dataset.del}}} khỏi văn bản xuất`);
      refreshTab2();
      toast("info", `Đã xóa {{${el.dataset.del}}} khỏi văn bản`);
    });
  });
  delBox.querySelectorAll("[data-restore]").forEach((el) => {
    el.addEventListener("click", () => {
      state.deleted.delete(el.dataset.restore);
      logAction(`Khôi phục biến {{${el.dataset.restore}}}`);
      refreshTab2();
    });
  });

  if (state.template) {
    $("templateInfo").innerHTML =
      `<b>${esc(state.template.name)}</b> — phát hiện <b>${vars.length}</b> biến giữ chỗ, đang giữ <b>${kept.length}</b>` +
      (del.length ? `, đã xóa <b>${del.length}</b>` : "") + `.`;
  }
}

$("btnRestoreAll").addEventListener("click", () => {
  const n = state.deleted.size;
  state.deleted.clear();
  logAction(`Khôi phục tất cả ${n} biến đã xóa`);
  refreshTab2();
});

function refreshTab2() {
  renderChips();
  renderPreview();
  renderWordPreview();
  pipeline();
}

/* ---- AI soạn nội dung cho các biến còn giữ (bỏ qua biến đã xóa) ---- */
$("btnGenerateDoc").addEventListener("click", () => {
  if (!state.template) { toast("warn", "Hãy import mẫu .docx trước"); return; }
  const note = $("composeNote").value.trim();
  const dataJSON = $("dataJSON").value.trim();
  const existing = {};
  Object.entries(state.values).forEach(([k, v]) => {
    if (!state.deleted.has(k) && String(v || "").trim()) existing[k] = v;
  });
  $("btnGenerateDoc").disabled = true;
  docgenT0 = Date.now();
  setProgress("docgenProgressWrap", "docgenBar", "docgenProgressText", 0, "Chuẩn bị…");
  App.GenerateDocContent(state.template.path, dataJSON, note, existing, [...state.deleted]);
});

/* ---- Đồng bộ giá trị từ ô nhập tay vào state trước khi xuất ---- */
function syncValuesFromInputs() {
  $("previewList").querySelectorAll("textarea").forEach((ta) => {
    state.values[ta.dataset.key] = ta.value;
  });
}

/* ---- Danh sách ô chỉnh sửa từng biến (bỏ qua biến đã xóa) ---- */
let wpTimer = 0;
function wordPreviewSoon() {
  clearTimeout(wpTimer);
  wpTimer = setTimeout(renderWordPreview, 160);
}

function renderPreview() {
  const wrap = $("previewWrap");
  const list = $("previewList");
  if (!state.template) return;
  const vars = (state.template.vars || []).filter((v) => !state.deleted.has(v.name));
  if (!vars.length && !state.deleted.size) return;

  wrap.className = "hint";
  wrap.textContent = "Sửa trực tiếp nội dung từng biến — định dạng font/khung/bảng của mẫu sẽ được giữ nguyên khi xuất. Kiểm tra tổng thể ở Bước 3 trước khi xuất.";
  list.innerHTML = "";
  vars.forEach((v) => {
    const item = document.createElement("div");
    item.className = "preview-item";
    const val = state.values[v.name] || "";
    item.innerHTML = `
      <label><span>{{${esc(v.name)}}} <small>× ${v.count}</small></span><small>${esc(v.context.slice(0, 70))}…</small></label>
      <textarea data-key="${esc(v.name)}" rows="3" placeholder="Để trống — biến này sẽ được liệt kê ở bảng kiểm Bước 3.1">${esc(val)}</textarea>`;
    list.appendChild(item);
  });
  list.querySelectorAll("textarea").forEach((ta) => {
    ta.addEventListener("input", () => {
      state.values[ta.dataset.key] = ta.value;
      wordPreviewSoon();
    });
  });
}

/* ============================================================
 * Bước 3 — XEM TRƯỚC WORD: vẽ trang giấy A4 từ cấu trúc mẫu
 * (backend GetTemplatePreview) + giá trị biến hiện tại.
 * ============================================================ */

function substitute(text) {
  let out = esc(text);
  out = out.replace(/\{\{\s*([^{}]+?)\s*\}\}/g, (m, raw) => {
    const key = normKey(raw);
    if (state.deleted.has(key)) return ""; // biến đã xóa -> không hiện trong văn bản
    const v = String(state.values[key] ?? "").trim();
    if (v) return `<span class="pv-fill">${esc(v).replace(/\n/g, "<br>")}</span>`;
    return `<span class="pv-missing">{{${esc(raw)}}}</span>`;
  });
  return out.replace(/\n/g, "<br>").replace(/\t/g, "&nbsp;&nbsp;&nbsp;&nbsp;");
}

function paraHTML(p) {
  const size = p.size > 0 ? p.size + "pt" : "13pt";
  const font = p.font || "Times New Roman";
  const align = p.align === "justify" ? "justify" : (p.align || "left");
  const style = `text-align:${align};font-family:'${esc(font)}','Times New Roman',serif;font-size:${size};` +
    (p.bold ? "font-weight:700;" : "") + (p.italic ? "font-style:italic;" : "") +
    (p.indent ? `text-indent:${p.indent}cm;` : "");
  return `<p class="wp-p" style="${style}">${substitute(p.text) || "&nbsp;"}</p>`;
}

function cellHTML(cell) {
  return (cell.paras || []).map((p) => paraHTML(p)).join("") || "&nbsp;";
}

function tableHTML(rows) {
  let h = '<table class="wp-t"><tbody>';
  rows.forEach((row, ri) => {
    h += "<tr>";
    (row || []).forEach((cell, ci) => {
      if (cell.vMerge === "continue") return; // ô gộp dọc do phía trên chiếm chỗ
      const span = cell.span > 1 ? ` colspan="${cell.span}"` : "";
      let rs = "";
      if (cell.vMerge === "restart") {
        let n = 1;
        for (let k = ri + 1; k < rows.length && rows[k][ci] && rows[k][ci].vMerge === "continue"; k++) n++;
        if (n > 1) rs = ` rowspan="${n}"`;
      }
      h += `<td${span}${rs}>${cellHTML(cell)}</td>`;
    });
    h += "</tr>";
  });
  return h + "</tbody></table>";
}

function renderWordPreview() {
  const page = $("wordPage");
  const pv = state.preview;
  if (!pv || !pv.blocks || !pv.blocks.length) {
    page.innerHTML = state.template
      ? '<div class="empty">Không đọc được cấu trúc trang của mẫu này — xem trước Word không khả dụng, xuất file vẫn hoạt động bình thường.</div>'
      : '<div class="empty">Chưa có mẫu .docx — hãy import mẫu ở Bước 2.1 để xem trước trang giấy.</div>';
    page.style.width = "";
    page.style.padding = "";
    page.style.zoom = "";
    $("wordMeta").textContent = "";
    return;
  }
  let html = "";
  pv.blocks.forEach((b) => {
    if (b.type === "table" && b.rows && b.rows.length) html += tableHTML(b.rows);
    else if (b.para) html += paraHTML(b.para);
  });
  page.innerHTML = html || '<div class="empty">Mẫu không có khối nội dung nào.</div>';
  page.style.width = pv.pageW + "cm";
  page.style.padding = `${pv.marginT}cm ${pv.marginR}cm ${pv.marginB}cm ${pv.marginL}cm`;
  $("wordMeta").textContent = `${pv.pageW}×${pv.pageH}cm · ${pv.blocks.length} khối · ${pv.numPH} thẻ`;
  fitWordPage();
}

// Thu nhỏ trang A4 cho vừa khung xem trước (zoom giữ đúng bố cục trang giấy).
function fitWordPage() {
  const page = $("wordPage");
  const scroll = document.querySelector(".word-scroll");
  if (!page || !scroll || !page.style.width) return;
  const natural = parseFloat(page.style.width) * 96 / 2.54; // cm -> px @96dpi
  const avail = Math.max(200, scroll.clientWidth - 26);
  const s = Math.min(1, avail / natural);
  page.style.zoom = s < 0.999 ? s.toFixed(4) : "";
}
window.addEventListener("resize", () => fitWordPage());

function setWordPaneVisible(show) {
  $("wordPreviewPane").hidden = !show;
  $("btnToggleWord").textContent = show ? "🙈 Ẩn xem trước Word" : "👁 Xem trước Word";
  if (show) fitWordPage();
}

$("btnToggleWord").addEventListener("click", () => {
  setWordPaneVisible($("wordPreviewPane").hidden);
});

/* ---- Bước 3.1: nút kiểm tra lại + xác nhận bản nháp ---- */
$("btnRunPreflight").addEventListener("click", () => { pipeline(); });
$("confirmMissing").addEventListener("change", () => renderPreflight());

/* ---- Bước 3.2: xuất file Word + hậu kiểm tự động ---- */
$("btnExportDocx").addEventListener("click", async () => {
  if (!state.template) { toast("warn", "Chưa chọn mẫu .docx"); return; }
  syncValuesFromInputs();
  const vals = {};
  Object.entries(state.values).forEach(([k, v]) => {
    if (!state.deleted.has(k)) vals[k] = v;
  });
  if (!Object.keys(vals).length && !state.deleted.size) {
    toast("warn", "Chưa có nội dung để xuất"); return;
  }
  $("btnExportDocx").disabled = true;
  const t0 = Date.now();
  try {
    const p = await App.ExportDocx(state.template.path, vals, [...state.deleted]);
    if (p) {
      let leftovers = null;
      try { leftovers = (await App.VerifyDocxOutput(p)) || []; } catch (e) { leftovers = null; }
      state.exportInfo = { path: p, leftovers: leftovers || [], verifyOk: leftovers !== null, ms: Date.now() - t0 };
      renderExportReport();
      const n = state.exportInfo.leftovers.length;
      logAction(`Xuất Word: ${basename(p)} — hậu kiểm ${state.exportInfo.verifyOk ? (n ? `${n} biến sót` : "0 biến sót ✓") : "không thực hiện được"}`);
      if (state.exportInfo.verifyOk && n) {
        toast("warn", `File đã xuất còn ${n} biến giữ chỗ — xem "Hậu kiểm sản phẩm" ở Bước 3.2`);
      } else {
        toast("ok", "Đã xuất file Word: " + basename(p));
      }
    }
  } catch (e) { toast("err", String(e)); }
  $("btnExportDocx").disabled = false;
  pipeline();
});

/* ---- Quét lại file đã xuất (nút hậu kiểm thủ công) ---- */
$("btnReverify").addEventListener("click", async () => {
  const ex = state.exportInfo;
  if (!ex) return;
  try {
    const left = (await App.VerifyDocxOutput(ex.path)) || [];
    state.exportInfo = { path: ex.path, leftovers: left, verifyOk: true, ms: ex.ms };
    renderExportReport();
    logAction(`Quét lại ${basename(ex.path)} — ${left.length} biến sót`);
    pipeline();
  } catch (e) { toast("err", String(e)); }
});

/* ============================================================
 * Bước 4 — Browser Agent (công cụ phụ)
 * ============================================================ */

$("btnBrowserStart").addEventListener("click", () => {
  const url = $("browserUrl").value.trim();
  const goal = $("browserGoal").value.trim();
  $("browserLog").innerHTML = "";
  browserLogAppend(`MỤC TIÊU: ${goal}\nURL: ${url}`, "step-dom", true);
  if (App.BrowserStart(url, goal)) {
    $("btnBrowserStart").disabled = true;
    $("btnBrowserStop").disabled = false;
    logAction("Browser Agent bắt đầu phiên");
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
  logAction("Mở phiên làm việc mới");
  refreshViocr(); // phát hiện viocr.exe cạnh exe (OCR engine)
  populateDetectSamples(); // dropdown file mẫu AI (rỗng lúc đầu)
  pipeline();     // vẽ ribbon + bảng kiểm lần đầu
  // Trạng thái model sẽ được cập nhật qua sự kiện ai:status từ backend
})();
