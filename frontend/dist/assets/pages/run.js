(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  const MODES = [
    { key: "config", label: "跟随配置" },
    { key: "preview", label: "强制预演" },
    { key: "execute", label: "真实删除" },
  ];

  function modeRequest(mode) {
    if (mode === "preview") return { useOverride: true, dryRun: true };
    if (mode === "execute") return { useOverride: true, dryRun: false };
    return { useOverride: false, dryRun: true };
  }

  function dirRow(state, dir) {
    const status = state && state.directories ? state.directories[dir.name] : null;
    const statusText = status ? status.status : "idle";
    const labels = {
      idle: "待扫描",
      pending: "排队中",
      scanning: "扫描中",
      waiting: "稳定性等待",
      deleting: "处理中",
      done: "已完成",
      error: "出错",
    };
    const dots = {
      scanning: "dot--busy",
      waiting: "dot--busy",
      deleting: "dot--warn",
      done: "dot--ok",
      error: "dot--danger",
      pending: "dot--warn",
      idle: "dot--ok",
    };
    const used = status && status.bytes ? status.bytes : 0;
    const ratio = fmt.percent(used, dir.triggerBytes);
    const tone = used > dir.triggerBytes ? "is-danger" : ratio > 82 ? "is-warn" : "";
    return (
      '<div class="dir-status"><div class="dir-status__top">' +
      '<span class="dir-status__name"><span class="dot ' + (dots[statusText] || "dot--ok") + '"></span>' + fmt.esc(dir.name) + "</span>" +
      '<span class="dir-status__value">' + fmt.esc(labels[statusText] || statusText) + "</span></div>" +
      '<div class="meter"><div class="meter__fill ' + tone + '" style="width:' + ratio.toFixed(1) + '%"></div></div>' +
      '<div class="dir-status__top"><span class="dir-status__value">' + (used ? fmt.fmtBytes(used) : "—") +
      " / " + fmt.fmtBytes(dir.triggerBytes) + "</span><span class=\"dir-status__value\">" +
      (status && status.lastScan ? fmt.timeAgo(status.lastScan) : "未扫描") + "</span></div></div>"
    );
  }

  DC.pages.run = {
    title: "运行",
    subtitle: "预演与真实清理，实时观察每个目录的进度",
    actions: function () {
      return '<span class="pill pill--accent" id="run-pill">空闲</span>';
    },
    render: function (root, actions) {
      const snapshot = DC.state.snapshot;
      if (!snapshot) {
        root.innerHTML = '<div class="empty"><h3>正在加载配置…</h3></div>';
        return;
      }
      const state = DC.state.run.state;
      const running = state && state.running;
      const mode = DC.state.run.mode || "config";
      const dirs = snapshot.resolved || [];
      const segments = MODES.map(function (item) {
        return '<button class="' + (mode === item.key ? "is-active" : "") + '" data-mode="' + item.key + '">' + item.label + "</button>";
      }).join("");

      root.innerHTML =
        '<div class="run-grid"><div class="run-side">' +
        '<div class="card"><div class="run-side__block">' +
        '<span class="run-side__label">运行模式</span>' +
        '<div class="segmented" id="run-mode">' + segments + "</div>" +
        '<span class="input-hint" id="mode-hint"></span>' +
        "</div>" +
        '<div class="run-actions" style="margin-top:14px">' +
        '<button class="btn btn--primary" data-act="once">' + icon("play") + "扫描一次</button>" +
        '<button class="btn btn--secondary" data-act="start">连续运行</button>' +
        '<button class="btn btn--secondary" data-act="stop"' + (running ? "" : " disabled") + ">停止</button>" +
        "</div></div>" +
        '<div class="card" style="flex:1;min-height:0;overflow:auto"><div class="run-side__block">' +
        '<span class="run-side__label">目录状态</span>' +
        (dirs.length
          ? dirs.map(function (dir) {
              return dirRow(state, dir);
            }).join("")
          : '<div class="input-hint">还没有受管目录</div>') +
        "</div></div>" +
        '<div class="card"><div class="run-side__block"><span class="run-side__label">审计日志</span>' +
        '<span class="readonly" title="' + fmt.esc((state && state.auditLog) || "") + '">' +
        fmt.esc((state && state.auditLog) || "尚未开始") + "</span>" +
        '<button class="btn btn--ghost btn--sm" data-act="audit">查看审计记录</button></div></div>' +
        "</div>" +
        '<section class="card log-card"><div class="log-card__head"><span class="log-card__title">实时日志</span>' +
        '<div class="row"><button class="btn btn--secondary btn--sm ' + (DC.state.run.follow ? "is-on" : "") +
        '" data-act="follow">跟随</button>' +
        '<button class="btn btn--ghost btn--sm" data-act="clear">清空</button></div></div>' +
        '<div class="log" id="log">' + logHTML() + "</div></section></div>";

      const hint = root.querySelector("#mode-hint");
      hint.textContent =
        mode === "execute"
          ? "真实删除：超过触发容量会永久移除最旧的文件"
          : mode === "preview"
          ? "强制预演：忽略配置中的真实删除设置"
          : "按每个目录的 dry_run 设置执行";

      root.querySelectorAll("[data-mode]").forEach(function (button) {
        button.onclick = function () {
          if (running) {
            DC.ui.toast("请先停止当前运行", "error");
            return;
          }
          DC.state.run.mode = button.dataset.mode;
          DC.navigate("run", true);
        };
      });

      root.querySelector('[data-act="once"]').onclick = async function () {
        const request = Object.assign({ mode: "once", directories: [] }, modeRequest(mode));
        if (request.useOverride && request.dryRun === false) {
          const ok = await DC.actions.confirmDelete();
          if (!ok) return;
        }
        DC.actions.startRun(request);
      };
      root.querySelector('[data-act="start"]').onclick = async function () {
        const request = Object.assign({ mode: "continuous", directories: [] }, modeRequest(mode));
        if (request.useOverride && request.dryRun === false) {
          const ok = await DC.actions.confirmDelete();
          if (!ok) return;
        }
        DC.actions.startRun(request);
      };
      root.querySelector('[data-act="stop"]').onclick = function () {
        DC.actions.stopRun();
      };
      root.querySelector('[data-act="clear"]').onclick = function () {
        DC.state.run.logs = [];
        DC.navigate("run", true);
      };
      root.querySelector('[data-act="audit"]').onclick = function () {
        DC.navigate("audit");
      };
      const follow = root.querySelector('[data-act="follow"]');
      follow.classList.toggle("is-active", DC.state.run.follow);
      follow.onclick = function () {
        DC.state.run.follow = !DC.state.run.follow;
        follow.classList.toggle("is-active", DC.state.run.follow);
        if (DC.state.run.follow) scrollLog();
      };
      const pill = document.getElementById("run-pill");
      if (pill) {
        pill.textContent = running ? (state.mode === "continuous" ? "连续运行中" : "扫描中") : "空闲";
        pill.className = "pill " + (running ? "pill--success" : "pill--accent");
      }
      scrollLog();
    },
  };

  function logHTML() {
    const logs = DC.state.run.logs || [];
    if (!logs.length) {
      return '<div class="empty" style="padding:32px 12px">' + icon("list") + "<p>还没有事件。点击「扫描一次」开始。</p></div>";
    }
    return logs
      .map(function (item) {
        return (
          '<div class="log__line ' + (item.tone || "") + '"><span class="log__time">' + fmt.clock(item.time) +
          '</span><span class="log__text">' + fmt.esc(item.text) + "</span></div>"
        );
      })
      .join("");
  }

  function scrollLog() {
    const log = document.getElementById("log");
    if (log && DC.state.run.follow) log.scrollTop = log.scrollHeight;
  }

  DC.pages.run.logHTML = logHTML;
  DC.pages.run.scrollLog = scrollLog;
})();
