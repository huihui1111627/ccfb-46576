// Reconciliation UI: vanilla JS, no build step, no external dependencies.
const $ = (sel) => document.querySelector(sel);
const api = async (path) => (await fetch(path)).json();
const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) =>
  ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));
const causeLabel = {
  DAY_COUNT: "天数惯例", EOM_POLICY: "月末规则", HOLIDAY_ADJ: "节假日顺延",
  ADJUSTED_ACCRUAL: "顺延计入计息", ROUNDING: "舍入",
};
const causeTags = (causes) =>
  (causes || []).map((c) => `<span class="tag ${c}">${esc(causeLabel[c] || c)}</span>`).join(" ") ||
  '<span class="small">—</span>';
const deltaClass = (v) =>
  parseFloat(v) > 0 ? "delta-pos" : parseFloat(v) < 0 ? "delta-neg" : "delta-zero";

// ---- tabs ------------------------------------------------------------------
document.querySelectorAll(".tab").forEach((btn) =>
  btn.addEventListener("click", () => {
    document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
    document.querySelectorAll(".view").forEach((v) => v.classList.remove("active"));
    btn.classList.add("active");
    $("#" + btn.dataset.tab).classList.add("active");
  })
);

// ---- dashboard -------------------------------------------------------------
async function loadDashboard() {
  const [summary, causes] = await Promise.all([api("/api/summary"), api("/api/causes")]);
  const diffPct = (100 * summary.diffInstruments / summary.totalInstruments).toFixed(2);
  $("#kpiRow").innerHTML = [
    kpi("仿真总笔数", summary.totalInstruments, ""),
    kpi("存在差异笔数", summary.diffInstruments, "bad", diffPct + "%"),
    kpi("对照组笔数", summary.controlTotal, "", "差异 " + summary.controlDiff),
    kpi("对照组差异", summary.controlDiff, summary.controlDiff === 0 ? "good" : "bad"),
    kpi("仅统一 ACT/365F 后差异", summary.act365UniformDayCount.diffInstruments, "warn"),
    kpi("完整标准口径后差异", summary.act365FullStandard.diffInstruments,
        summary.act365FullStandard.diffInstruments === 0 ? "good" : "bad"),
  ].join("");

  const max = Math.max(...causes.map((c) => c.instruments), 1);
  $("#causeBars").innerHTML = causes.map((c) => `
    <div class="bar-row">
      <div>${esc(causeLabel[c.cause] || c.cause)} <span class="small">${esc(c.cause)}</span></div>
      <div class="bar-track"><div class="bar-fill" style="width:${(100 * c.instruments / max).toFixed(1)}%"></div></div>
      <div class="bar-val mono">${c.instruments}</div>
    </div>`).join("");

  $("#causeTable tbody").innerHTML = causes.map((c) => `
    <tr><td>${causeTags([c.cause])}</td><td class="mono">${c.instruments}</td>
    <td class="mono">${c.periodHits}</td><td class="mono">${c.absAmount}</td>
    <td class="mono ${deltaClass(c.signedAmount)}">${c.signedAmount}</td></tr>`).join("");

  $("#counterfactual").innerHTML = `
    <p>${esc(summary.act365UniformDayCount.label)}：差异笔数
      <b class="mono">${summary.act365UniformDayCount.diffInstruments}</b>
      （原始 ${summary.diffInstruments}），残余绝对差额
      <b class="mono">${summary.act365UniformDayCount.totalAbsDelta}</b> 元</p>
    <p>${esc(summary.act365FullStandard.label)}：差异笔数
      <b class="mono">${summary.act365FullStandard.diffInstruments}</b>，残余绝对差额
      <b class="mono">${summary.act365FullStandard.totalAbsDelta}</b> 元</p>
    <p class="small">推荐标准口径：${cfgLine(summary.standardConfig)}</p>`;

  $("#groundTruth").innerHTML = (summary.groundTruthErrors || []).length === 0
    ? '<p class="kpi good" style="display:inline-block;padding:10px 16px">✓ 全部归因与造数时登记的真实口径一致，零误报；对照组零差异。</p>'
    : summary.groundTruthErrors.slice(0, 20).map((e) => `<p class="tag fail">${esc(e)}</p>`).join("");
}

function kpi(label, value, cls = "", sub = "") {
  return `<div class="kpi ${cls}"><div class="l">${esc(label)}</div>
    <div class="v mono">${value}</div><div class="l">${esc(sub)}</div></div>`;
}
const cfgLine = (c) =>
  `${c.dayCount} / ${c.eom} / ${c.payBDC} / 顺延计入计息=${c.adjustAccrual} / ${c.rounding}`;

// ---- products --------------------------------------------------------------
async function loadProducts() {
  const products = await api("/api/products");
  $("#productTable tbody").innerHTML = products.map((p) => {
    const valid = (p.missingCauses.length + p.spuriousCauses.length) === 0;
    return `<tr>
      <td class="mono">${esc(p.productId)}</td><td>${esc(p.productName)}</td>
      <td class="mono">${p.count}</td><td class="mono">${p.diffCount}</td>
      <td class="mono">${p.totalAbsDiff}</td>
      <td>${p.control ? '<span class="tag ctrl">对照组</span>' : causeTags(p.trueCauses)}</td>
      <td><pre class="cfg">${cfgLine(p.configA)}</pre></td>
      <td><pre class="cfg">${cfgLine(p.configB)}</pre></td>
      <td><pre class="cfg">${cfgLine(p.recommendation)}</pre></td>
      <td>${valid ? '<span class="tag ctrl">✓ 归因一致</span>' :
        '<span class="tag fail">漏:' + esc(p.missingCauses) + ' 误:' + esc(p.spuriousCauses) + "</span>" +
        (p.missingCauses.includes("ROUNDING")
          ? '<div class="small">半偶/半入仅在恰好半分点产生差异，随机本金下可能零触发；引擎内置穷举测试保证该归因链路正确</div>'
          : "")}</td>
    </tr>`;
  }).join("");
}

// ---- instruments -----------------------------------------------------------
async function loadInstruments() {
  const products = await api("/api/products");
  const sel = $("#productFilter");
  if (sel.options.length === 1) {
    products.forEach((p) => sel.add(new Option(`${p.productId} ${p.productName}`, p.productId)));
  }
  const params = new URLSearchParams();
  if (sel.value) params.set("product", sel.value);
  if ($("#diffOnly").checked) params.set("diffOnly", "1");
  const rows = await api("/api/instruments?" + params.toString());
  $("#instrTable tbody").innerHTML = rows.map((r) => `
    <tr>
      <td class="mono">${esc(r.id)}</td><td>${esc(r.productId)}</td><td>${esc(r.kind)}</td>
      <td class="mono">${esc(r.valueDate)}</td><td class="mono">${esc(r.maturity)}</td>
      <td class="mono">${r.frequency}</td><td class="mono">${r.principal}</td>
      <td class="mono">${(r.rateBps / 100).toFixed(2)}%</td>
      <td class="mono">${r.totalA}</td><td class="mono">${r.totalB}</td>
      <td class="mono ${deltaClass(r.delta)}">${r.delta}</td>
      <td>${causeTags(r.causes)}</td>
      <td><a data-id="${esc(r.id)}" class="open-detail">日历↗</a></td>
    </tr>`).join("");
  document.querySelectorAll(".open-detail").forEach((a) =>
    a.addEventListener("click", () => {
      $("#instrIdInput").value = a.dataset.id;
      document.querySelector('.tab[data-tab="detail"]').click();
      loadDetail();
    })
  );
}
$("#reloadInstr").addEventListener("click", loadInstruments);
$("#productFilter").addEventListener("change", loadInstruments);
$("#diffOnly").addEventListener("change", loadInstruments);

// ---- single-instrument detail ---------------------------------------------
$("#loadDetail").addEventListener("click", loadDetail);
$("#instrIdInput").addEventListener("keydown", (e) => e.key === "Enter" && loadDetail());

async function loadDetail() {
  const id = $("#instrIdInput").value.trim();
  if (!id) return;
  const status = $("#detailStatus");
  status.textContent = "加载中…";
  try {
    const [d, cal] = await Promise.all([
      api("/api/instrument/" + encodeURIComponent(id)),
      api("/api/instrument/" + encodeURIComponent(id) + "/calendar"),
    ]);
    status.textContent = d.referenceOK ? "✓ 与按日参考算法完全一致" : "✗ 参考算法不一致";
    status.style.color = d.referenceOK ? "var(--ok)" : "var(--bad)";
    renderDetail(d);
    renderCalendar(cal);
  } catch (e) {
    status.textContent = "未找到该 ID";
    status.style.color = "var(--bad)";
  }
}

function renderDetail(d) {
  const i = d.instrument;
  $("#detailMeta").innerHTML = `
    <p><b>${esc(i.id)}</b> · ${esc(d.product.productName)} (${esc(i.productId)}) · ${esc(i.kind)}
       · 起息 ${esc(i.valueDate)} → 到期 ${esc(i.maturity)} · 频率 ${i.frequency} 个月
       · 本金 <span class="mono">${i.principal}</span> 元 · 利率 ${(i.rateBps / 100).toFixed(2)}%</p>
    <div style="display:grid;grid-template-columns:1fr 1fr;gap:12px">
      <div><b style="color:var(--a)">A 资金系统</b><pre class="cfg">${cfgLine(d.configA)}</pre></div>
      <div><b style="color:var(--b)">B 核心账务</b><pre class="cfg">${cfgLine(d.configB)}</pre></div>
    </div>
    <p>利息合计 A=<span class="mono">${esc(i.totalA)}</span> B=<span class="mono">${esc(i.totalB)}</span>
       差额 <span class="mono ${deltaClass(i.delta)}">${esc(i.delta)}</span> 元；
       差异来源：${causeTags(d.diff.causesPresent)}</p>`;

  const n = Math.max(d.periodsA.length, d.periodsB.length);
  let html = "";
  for (let k = 0; k < n; k++) {
    const a = d.periodsA[k] || {}, b = d.periodsB[k] || {}, pd = d.diff.periods[k] || {};
    const stage = pd.stageDeltas ? Object.entries(pd.stageDeltas)
      .filter(([, v]) => parseFloat(v) !== 0)
      .map(([c, v]) => `${causeLabel[c] || c}:<span class="mono ${deltaClass(v)}">${v}</span>`).join(" ") : "";
    html += `<tr>
      <td>${(a.index || b.index)}</td>
      <td class="mono">${esc(a.accrualStart)} → ${esc(a.accrualEnd)}</td>
      <td class="mono">${esc(b.accrualStart)} → ${esc(b.accrualEnd)}</td>
      <td class="mono">${esc(a.payDate)}</td><td class="mono">${esc(b.payDate)}</td>
      <td class="mono">${a.dayCount ?? ""}</td><td class="mono">${b.dayCount ?? ""}</td>
      <td class="mono">${esc(a.bookedInterest)}</td><td class="mono">${esc(b.bookedInterest)}</td>
      <td class="mono ${deltaClass(pd.totalDelta)}">${esc(pd.totalDelta)}</td>
      <td style="white-space:normal">${stage || '<span class="small">—</span>'}</td></tr>`;
  }
  $("#periodTable tbody").innerHTML = html;
}

function renderCalendar(cal) {
  $("#calendarGrid").innerHTML = cal.days.map((d) => {
    const cls = ["cal-cell"];
    if (d.holiday) cls.push("hol");
    if (!d.businessDay && !d.holiday) cls.push("wknd");
    if (d.side === "BOTH") cls.push("bound-both");
    if (d.side === "A") cls.push("bound-a");
    if (d.side === "B") cls.push("bound-b");
    return `<div class="${cls.join(" ")}">
      <div class="d">${esc(d.date.slice(5))}</div><div class="w">${esc(d.weekday.slice(0, 3))}</div>
      <div class="wt">
        <span class="wa" title="${esc(cal.convA)}">A:${esc(d.weightA || "·")}</span>
        <span class="wb" title="${esc(cal.convB)}">B:${esc(d.weightB || "·")}</span>
      </div></div>`;
  }).join("");
}

// ---- boot ------------------------------------------------------------------
loadDashboard();
loadProducts();
loadInstruments();
