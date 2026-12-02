(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  function usageOf(dir) {
    const measured = DC.state.usage[dir.name];
    if (typeof measured === "number") return measured;
    const summary = DC.state.summaries[dir.name];
    if (summary && summary.totalBytes) return summary.totalBytes;
    return null;
  }

  function statusOf(dir) {
    const runDir = DC.state.run.state && DC.state.run.state.directories ? DC.state.run.state.directories[dir.name] : null;
    if (!runDir) return { dot: "dot--ok", text: "待扫描", tone: "" };
    switch (runDir.status) {
      case "scanning":
        return { dot: "dot--busy", text: "扫描中", tone: "pill--accent" };
      case "waiting":
        return { dot: "dot--busy", text: "稳定性等待", tone: "pill--accent" };
      case "deleting":
        return { dot: "dot--warn", text: "处理中", tone: "pill--warn" };
      case "done":
        return { dot: "dot--ok", text: "已完成", tone: "pill--success" };
      case "error":
        return { dot: "dot--danger", text: "出错", tone: "pill--danger" };
      default:
        return { dot: "dot--ok", text: "待扫描", tone: "" };
    }
  }

  function dirCard(dir) {
    const used = usageOf(dir);
    const trigger = dir.triggerBytes || 0;
    const target = dir.targetBytes || 0;
    const ratio = used === null ? 0 : fmt.percent(used, trigger);
    const over = used !== null && used > trigger;
    const tone = over ? "is-danger" : ratio > 82 ? "is-warn" : "";
    const status = statusOf(dir);
    const reclaim = used !== null && over ? Math.max(0, used - target) : 0;
    const dotClass = over ? "dot--danger" : status.dot;
    return (
      '<article class="card dir-card" data-dir="' + fmt.esc(dir.name) + '">' +
      '<header class="dir-card__head"><div class="dir-card__name" style="min-width:0">' +
      '<span class="dot ' + dotClass + '"></span>' +
      "<div style=\"min-width:0\">" +
      "<h3>" + fmt.esc(dir.name) + "</h3>" +
      '<span class="dir-card__path" title="' + fmt.esc(dir.path) + '">' + fmt.esc(dir.path) + "</span>" +
      "</div></div>" +
      '<span class="pill ' + (dir.dryRun ? "" : "pill--danger") + '">' + (dir.dryRun ? "预演" : "真实删除") + "</span>" +
      "</header>" +
      '<div class="meter"><div class="meter__fill ' + tone + '" style="width:' + ratio.toFixed(1) + '%"></div>' +
      '<div class="meter__target" style="left:' + fmt.percent(target, trigger).toFixed(1) + '%"></div></div>' +
      '<div class="dir-card__meta"><span>已用 <b>' + (used === null ? "—" : fmt.fmtBytes(used)) + "</b> / 触发 " +
      fmt.fmtBytes(trigger) + "</span><span>目标 " + fmt.fmtBytes(target) + "</span></div>" +
      (reclaim > 0
        ? '<div class="dir-card__meta"><span class="pill pill--warn">超出触发线</span><span>预计可释放 <b>' + fmt.fmtBytes(reclaim) + "</b></span></div>"
        : "") +
      '<footer class="dir-card__foot">' +
      '<span class="input-hint">' + fmt.esc(status.text) + " · " + fmt.timeAgo(DC.state.lastScan[dir.name]) + "</span>" +
      '<div class="row"><button class="btn btn--ghost btn--sm" data-act="measure-dir" data-name="' + fmt.esc(dir.name) + '">测量</button>' +
      '<button class="btn btn--ghost btn--sm" data-act="scan-dir" data-name="' + fmt.esc(dir.name) + '">预演扫描</button></div>' +
      "</footer></article>"
    );
  }

  DC.pages.overview = {
    title: "概览",
    subtitle: "容量状况与最近一次扫描结果",
    actions: function () {
      return (
        '<button class="btn btn--secondary" data-act="measure">' + icon("gauge") + "重新测量</button>" +
        '<button class="btn btn--primary" data-act="scan-all">' + icon("play") + "全部预演扫描</button>"
      );
    },
    render: function (root, actions) {
      const snapshot = DC.state.snapshot;
      if (!snapshot) {
        root.innerHTML = '<div class="empty"><h3>正在加载配置…</h3></div>';
        return;
      }
      const dirs = snapshot.resolved || [];
      let total = 0;
      let reclaim = 0;
      let overCount = 0;
      dirs.forEach(function (dir) {
        const used = usageOf(dir);
        if (used !== null) total += used;
        if (used !== null && used > dir.triggerBytes) {
          overCount += 1;
          reclaim += Math.max(0, used - dir.targetBytes);
        }
      });

      const warnings = (snapshot.warnings || [])
        .map(function (text) {
          return "<li>" + fmt.esc(text) + "</li>";
        })
        .join("");

      const cards = dirs.length
        ? '<div class="dir-grid">' + dirs.map(dirCard).join("") + "</div>"
        : '<div class="empty">' + icon("folder") + "<h3>还没有受管目录</h3><p>在「目录」页添加第一个目录，并设置触发容量与目标容量。</p></div>";

      root.innerHTML =
        (snapshot.parseError
          ? '<div class="banner banner--danger">' + icon("warning") + "<div><b>配置文件无法解析</b><div>" + fmt.esc(snapshot.parseError) + "</div></div></div>"
          : "") +
        (warnings ? '<div class="banner banner--warn">' + icon("warning") + "<div>需要注意<div><ul>" + warnings + "</ul></div></div></div>" : "") +
        '<div class="stat-grid">' +
        '<div class="stat"><span class="stat__label">已扫描占用</span>' +
        (total
          ? '<span class="stat__value">' + fmt.fmtBytes(total) + "</span>"
          : '<span class="stat__value stat__value--text">尚未测量</span>') +
        '<span class="stat__hint">' + dirs.length + " 个受管目录</span></div>" +
        '<div class="stat"><span class="stat__label">预计可释放</span><span class="stat__value">' + (reclaim ? fmt.fmtBytes(reclaim) : "0 B") + '</span><span class="stat__hint">' + (overCount ? overCount + " 个目录超出触发线" : "全部低于触发线") + "</span></div>" +
        '<div class="stat"><span class="stat__label">运行模式</span><span class="stat__value" style="font-size:19px">' + (snapshot.defaults.dryRun ? "预演" : "真实删除") + '</span><span class="stat__hint">扫描周期 ' + fmt.fmtDur(snapshot.defaults.scanIntervalMs) + "</span></div>" +
        "</div>" +
        '<div class="section-title">受管目录</div>' +
        cards;

      const runMeasure = async function (names, button) {
        if (button) button.disabled = true;
        try {
          const result = await DC.api.measure(names);
          Object.keys(result || {}).forEach(function (name) {
            DC.state.usage[name] = result[name].bytes;
            DC.state.lastScan[name] = new Date().toISOString();
          });
          DC.navigate("overview", true);
        } catch (error) {
          DC.ui.toast(String(error), "error");
          if (button) button.disabled = false;
        }
      };
      actions.querySelector('[data-act="measure"]').onclick = function (event) {
        runMeasure(null, event.currentTarget);
      };
      root.querySelectorAll('[data-act="measure-dir"]').forEach(function (button) {
        button.onclick = function () {
          runMeasure([button.dataset.name], button);
        };
      });
      actions.querySelector('[data-act="scan-all"]').onclick = function () {
        DC.actions.startRun({ mode: "once", useOverride: true, dryRun: true, directories: [] });
      };
      root.querySelectorAll('[data-act="scan-dir"]').forEach(function (button) {
        button.onclick = function () {
          DC.actions.startRun({ mode: "once", useOverride: true, dryRun: true, directories: [button.dataset.name] });
        };
      });
    },
  };
})();
