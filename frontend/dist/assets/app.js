(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  const NAV = [
    { group: "总览", items: [{ page: "overview", label: "概览", icon: "gauge" }] },
    {
      group: "配置",
      items: [
        { page: "directories", label: "目录", icon: "folder" },
        { page: "general", label: "常规", icon: "sliders" },
      ],
    },
    {
      group: "运行",
      items: [
        { page: "run", label: "运行", icon: "play" },
        { page: "audit", label: "审计", icon: "list" },
      ],
    },
    {
      group: "系统",
      items: [
        { page: "service", label: "服务", icon: "layers" },
        { page: "about", label: "关于", icon: "info" },
      ],
    },
  ];

  const draftMap = new Map();
  DC.draft = {
    map: draftMap,
    has: function (key) {
      return draftMap.has(key);
    },
    get: function (key) {
      return draftMap.get(key);
    },
    set: function (key, value) {
      draftMap.set(key, value);
    },
    delete: function (key) {
      draftMap.delete(key);
    },
    clear: function () {
      draftMap.clear();
    },
    get size() {
      return draftMap.size;
    },
  };

  DC.state = {
    boot: null,
    snapshot: null,
    page: "overview",
    theme: "system",
    selectedDir: null,
    search: "",
    usage: {},
    summaries: {},
    lastScan: {},
    run: { state: null, mode: "config", logs: [], follow: true, lastSeq: 0, timer: null },
    audit: { rows: [], total: 0, dirs: [], actions: [], selected: null, loaded: false },
    service: null,
  };

  DC.applySnapshot = function (snapshot) {
    if (!snapshot) return;
    DC.state.snapshot = snapshot;
    if (!DC.state.selectedDir && snapshot.resolved && snapshot.resolved.length) {
      DC.state.selectedDir = snapshot.resolved[0].name;
    }
    if (DC.state.selectedDir) {
      const exists = (snapshot.resolved || []).some(function (dir) {
        return dir.name === DC.state.selectedDir;
      });
      if (!exists) DC.state.selectedDir = snapshot.resolved && snapshot.resolved.length ? snapshot.resolved[0].name : null;
    }
  };

  DC.markDirty = function () {
    const bar = document.getElementById("savebar");
    if (!bar) return;
    bar.hidden = DC.draft.size === 0;
    const text = bar.querySelector(".savebar__text");
    if (text) text.textContent = DC.draft.size ? "有 " + DC.draft.size + " 项未保存的修改" : "";
  };

  DC.validateField = function (input) {
    const kind = input.dataset.kind || "text";
    const value = input.value.trim();
    let error = "";
    if (value !== "") {
      if (kind === "duration") {
        const ms = fmt.parseDurationMS(value);
        if (ms === null) error = "格式无效，例如 30s、5m、1h30m";
        else if (ms < 0) error = "不能为负数";
      } else if (kind === "bytes") {
        if (fmt.parseBytes(value) === null) error = "格式无效，例如 100MB、1.5GB";
      } else if (kind === "int") {
        if (!/^\d+$/.test(value) || Number(value) < 1) error = "必须是 ≥ 1 的整数";
      }
    }
    input.classList.toggle("is-invalid", Boolean(error));
    input.title = error;
    const hint = document.querySelector('[data-hint="' + input.dataset.path + '"]');
    if (hint) {
      hint.textContent = error
        ? error
        : kind === "bytes"
        ? "当前 " + (value ? fmt.fmtBytes(fmt.parseBytes(value) || 0) : "未填写")
        : hint.textContent;
      hint.style.color = error ? "var(--danger)" : "";
    }
    return !error;
  };

  DC.invalidCount = function () {
    return document.querySelectorAll("#page-body .input.is-invalid").length;
  };

  /** Save pending drafts plus optional extra operations. */
  DC.actions = {
    save: async function (extra) {
      const options = extra || {};
      if (DC.invalidCount() > 0) {
        DC.ui.toast("请先修正标红的字段", "error");
        throw new Error("invalid fields");
      }
      const plain = [];
      const renames = [];
      DC.draft.map.forEach(function (value, path) {
        const edit = { path: path, value: value };
        if (/\.name$/.test(path)) renames.push(edit);
        else plain.push(edit);
      });
      const edits = plain.concat(renames).concat(options.edits || []);
      const snapshot = DC.state.snapshot;
      const result = await DC.api.saveConfig({
        path: (snapshot && snapshot.path) || "",
        edits: edits,
        add: options.add || [],
        remove: options.remove || [],
      });
      DC.draft.clear();
      DC.applySnapshot(result);
      DC.markDirty();
      let message = "配置已保存";
      if (result.restarted) message += "，连续运行已重启";
      DC.ui.toast(message, "success");
      if (DC.state.page === "directories" || DC.state.page === "general") {
        DC.navigate(DC.state.page, true);
      }
      return result;
    },
    startRun: async function (request) {
      try {
        if (DC.draft.size) {
          const ok = await DC.ui.confirm({
            title: "有未保存的修改",
            body: "<p>运行会使用已保存的配置文件。是否先保存？</p>",
            confirmText: "保存并运行",
          });
          if (ok) await DC.actions.save({});
        }
        DC.state.run.state = await DC.api.startRun(request);
        DC.navigate("run", true);
      } catch (error) {
        if (String(error).indexOf("invalid fields") >= 0) return;
        DC.ui.toast(String(error), "error");
      }
    },
    stopRun: async function () {
      try {
        DC.state.run.state = await DC.api.stopRun(15000);
        DC.navigate("run", true);
      } catch (error) {
        DC.ui.toast(String(error), "error");
      }
    },
    confirmDelete: async function () {
      const dirs = (DC.state.snapshot && DC.state.snapshot.resolved) || [];
      const list = dirs
        .map(function (dir) {
          return "<li><strong>" + fmt.esc(dir.name) + "</strong> · " + fmt.esc(dir.path) + "</li>";
        })
        .join("");
      return DC.ui.confirm({
        title: "确认真实删除？",
        body:
          "<p>运行时会永久删除这些目录中最旧的合格文件，<strong>没有回收站，无法恢复</strong>。</p>" +
          "<ul style=\"padding-left:18px;margin:8px 0 0\">" +
          list +
          "</ul>",
        confirmText: "开始真实删除",
        danger: true,
      });
    },
  };

  function shellHTML() {
    const nav = NAV.map(function (group) {
      return (
        '<div class="nav__group">' + group.group + "</div>" +
        group.items
          .map(function (item) {
            return (
              '<button class="nav-item" data-page="' + item.page + '">' + icon(item.icon) +
              "<span>" + item.label + "</span></button>"
            );
          })
          .join("")
      );
    }).join("");

    return (
      '<div class="titlebar"><div class="titlebar__spacer"></div>' +
      '<div class="titlebar__title">Directory Cleaner</div>' +
      '<div class="window-controls">' +
      '<button data-win="min" aria-label="最小化">' + icon("minus") + "</button>" +
      '<button data-win="max" aria-label="最大化">' + icon("square") + "</button>" +
      '<button class="is-close" data-win="close" aria-label="关闭">' + icon("x") + "</button>" +
      "</div></div>" +
      '<div class="app"><aside class="sidebar">' +
      '<div class="brand"><div class="brand__icon">' +
      '<svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round">' +
      '<rect x="3.5" y="6" width="17" height="12" rx="3"/><path d="M3.5 13h17"/><circle cx="7" cy="15.5" r=".9"/>' +
      '<circle cx="10" cy="15.5" r=".9"/><path d="M15 9.5l1.2 3.3L19.5 14l-3.3 1.2L15 18.5"/></svg></div>' +
      '<div><div class="brand__name">Directory Cleaner</div><div class="brand__sub">容量守护</div></div></div>' +
      '<nav class="nav">' + nav + "</nav>" +
      '<div class="sidebar__footer">' +
      '<div class="segmented segmented--compact" id="theme-switch">' +
      '<button data-theme="system">自动</button><button data-theme="light">浅色</button><button data-theme="dark">深色</button>' +
      "</div>" +
      '<div class="sidebar__meta"><span id="version-label">—</span><span id="mode-label"></span></div>' +
      "</div></aside>" +
      '<main class="content"><header class="page-head">' +
      '<div class="page-head__text"><h1 id="page-title">—</h1><p id="page-subtitle"></p></div>' +
      '<div class="page-actions" id="page-actions"></div></header>' +
      '<div class="page-body" id="page-body"></div>' +
      '<div class="savebar" id="savebar" hidden><span class="savebar__text"></span>' +
      '<div class="savebar__actions"><button class="btn btn--secondary" data-act="revert">还原</button>' +
      '<button class="btn btn--primary" data-act="save">保存</button></div></div>' +
      "</main></div>" +
      // boot() replaces body.innerHTML, so the toast and modal hosts must be
      // part of the shell instead of relying on the static index.html markup.
      '<div id="toasts" class="toasts"></div><div id="modal-root"></div>'
    );
  }

  function applyTheme(theme) {
    DC.state.theme = theme;
    document.documentElement.dataset.theme = theme;
    document.querySelectorAll("#theme-switch [data-theme]").forEach(function (button) {
      button.classList.toggle("is-active", button.dataset.theme === theme);
    });
    DC.api.setTheme(theme);
    try {
      localStorage.setItem("dc.theme", theme);
    } catch (error) {
      /* ignore */
    }
  }

  function bindShell() {
    document.querySelectorAll(".nav-item").forEach(function (item) {
      item.onclick = function () {
        DC.navigate(item.dataset.page);
      };
    });
    document.querySelectorAll("#theme-switch [data-theme]").forEach(function (button) {
      button.onclick = function () {
        applyTheme(button.dataset.theme);
      };
    });

    const controls = document.querySelector(".window-controls");
    document.querySelectorAll("[data-win]").forEach(function (button) {
      button.onclick = function () {
        const action = button.dataset.win;
        if (action === "min") DC.api.minimise();
        else if (action === "max") DC.api.toggleMaximise();
        else DC.api.close();
      };
    });
    const titlebar = document.querySelector(".titlebar");
    titlebar.addEventListener("dblclick", function (event) {
      if (event.target.closest(".window-controls")) return;
      DC.api.toggleMaximise();
    });

    document.getElementById("savebar").querySelector('[data-act="save"]').onclick = function () {
      DC.actions.save({}).catch(function (error) {
        if (String(error).indexOf("invalid fields") < 0) DC.ui.toast(String(error), "error");
      });
    };
    document.getElementById("savebar").querySelector('[data-act="revert"]').onclick = function () {
      DC.draft.clear();
      DC.markDirty();
      DC.navigate(DC.state.page, true);
    };

    bindDraftInputs();
    document.addEventListener("keydown", function (event) {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === "s") {
        event.preventDefault();
        if (DC.draft.size) {
          DC.actions.save({}).catch(function (error) {
            if (String(error).indexOf("invalid fields") < 0) DC.ui.toast(String(error), "error");
          });
        }
      }
    });
  }

  function bindDraftInputs() {
    const body = document.getElementById("page-body");

    // Duration rows are a number input plus a unit picker; the pair is stored
    // as a single Go duration string such as "10s" or "1h".
    const applyDuration = function (group) {
      const path = group.dataset.durationPath;
      const amountInput = group.querySelector("[data-duration-amount]");
      const unit = group.querySelector("[data-duration-unit]").value;
      const amount = amountInput.value.trim();
      const min = Number(group.dataset.durationMin) || 0;
      const factor = unit === "h" ? 3600000 : unit === "m" ? 60000 : 1000;
      let error = "";
      let value = "";
      if (amount !== "") {
        if (!/^\d+(?:\.\d+)?$/.test(amount)) {
          error = "请输入数字";
        } else if (Number(amount) * factor < min) {
          error = min > 1 ? "必须大于 0" : "不能为负数";
        } else {
          value = amount + unit;
        }
      }
      amountInput.classList.toggle("is-invalid", Boolean(error));
      amountInput.title = error;
      if (value === "" || error) DC.draft.delete(path);
      else DC.draft.set(path, value);
      const hint = group.querySelector("[data-duration-hint]");
      if (hint) {
        if (error) hint.textContent = error;
        else if (value === "") hint.textContent = "继承默认 · " + fmt.fmtDur(Number(group.dataset.durationInherited) || 0);
        else hint.textContent = "= " + fmt.fmtDur(fmt.parseDurationMS(value));
      }
      DC.markDirty();
    };

    // Capacity rows use the same number + unit pattern with MB/GB/TB and are
    // stored as the human readable form the YAML already uses ("100GB").
    const applySize = function (group) {
      const path = group.dataset.sizePath;
      const amountInput = group.querySelector("[data-size-amount]");
      const unit = group.querySelector("[data-size-unit]").value;
      const amount = amountInput.value.trim();
      const min = Number(group.dataset.sizeMin) || 0;
      const factor = unit === "TB" ? 1099511627776 : unit === "GB" ? 1073741824 : 1048576;
      let error = "";
      let value = "";
      if (amount !== "") {
        if (!/^\d+(?:\.\d+)?$/.test(amount)) {
          error = "请输入数字";
        } else if (Number(amount) * factor < min) {
          error = min > 1 ? "必须大于 0" : "不能为负数";
        } else {
          value = amount + unit;
        }
      }
      amountInput.classList.toggle("is-invalid", Boolean(error));
      amountInput.title = error;
      if (value === "" || error) DC.draft.delete(path);
      else DC.draft.set(path, value);
      const hint = group.querySelector("[data-size-hint]");
      if (hint) {
        const suffix = group.dataset.sizeSuffix || "";
        if (error) hint.textContent = error;
        else if (value === "") hint.textContent = "未填写" + suffix;
        else hint.textContent = "当前 " + fmt.fmtBytes(fmt.parseBytes(value)) + suffix;
      }
      DC.markDirty();
    };

    body.addEventListener("input", function (event) {
      const durationGroup = event.target.closest("[data-duration-path]");
      if (durationGroup) {
        applyDuration(durationGroup);
        return;
      }
      const sizeGroup = event.target.closest("[data-size-path]");
      if (sizeGroup) {
        applySize(sizeGroup);
        return;
      }
      const input = event.target.closest("[data-path]");
      if (!input) return;
      DC.validateField(input);
      DC.draft.set(input.dataset.path, input.value.trim());
      DC.markDirty();
    });
    body.addEventListener("change", function (event) {
      const durationGroup = event.target.closest("[data-duration-path]");
      if (durationGroup) applyDuration(durationGroup);
      const sizeGroup = event.target.closest("[data-size-path]");
      if (sizeGroup) applySize(sizeGroup);
    });
    body.addEventListener("click", function (event) {
      const toggle = event.target.closest("[data-toggle]");
      if (toggle) {
        const path = toggle.dataset.toggle;
        const turningOn = toggle.dataset.state !== "on";
        toggle.dataset.state = turningOn ? "on" : "off";
        toggle.classList.toggle("is-on", turningOn);
        toggle.classList.toggle("switch--warn", !turningOn);
        toggle.setAttribute("aria-checked", turningOn ? "true" : "false");
        DC.draft.set(path, turningOn ? "true" : "false");
        DC.markDirty();
        return;
      }
      const clear = event.target.closest("[data-clear]");
      if (clear) {
        DC.draft.set(clear.dataset.clear, "");
        DC.markDirty();
        DC.navigate(DC.state.page, true);
      }
    });
  }

  DC.navigate = function (page, soft) {
    const target = DC.pages[page] ? page : "overview";
    DC.state.page = target;
    document.querySelectorAll(".nav-item").forEach(function (item) {
      item.classList.toggle("is-active", item.dataset.page === target);
    });
    document.title = "Directory Cleaner";
    const pageObject = DC.pages[target];
    document.getElementById("page-title").textContent = pageObject.title;
    document.getElementById("page-subtitle").textContent = pageObject.subtitle || "";
    const actions = document.getElementById("page-actions");
    actions.innerHTML = typeof pageObject.actions === "function" ? pageObject.actions() : "";
    const body = document.getElementById("page-body");
    body.className = "page-body";
    body.innerHTML = "";
    try {
      pageObject.render(body, actions);
    } catch (error) {
      body.innerHTML = '<div class="banner banner--danger">' + icon("warning") + "<div>" + fmt.esc(String(error)) + "</div></div>";
    }
    document.getElementById("mode-label").textContent = "";
    const pill = document.getElementById("run-pill");
    if (pill && DC.state.run.state && DC.state.run.state.running) pill.textContent = "运行中";
    if (!soft) body.scrollTop = 0;
  };

  function describe(event) {
    const size = event.bytes ? fmt.fmtBytes(event.bytes) : "";
    switch (event.kind) {
      case "run_started":
        return { text: "开始运行（" + (event.message === "once" ? "单次" : "连续") + " · " + (event.dryRun ? "预演" : "真实删除") + "）", tone: "is-muted" };
      case "scan_started":
        return { text: "扫描 " + event.directory + "  →  " + event.path, tone: "is-muted" };
      case "waiting_stability":
        return { text: "等待 " + fmt.fmtDur(event.durationMs) + " 观察 " + event.files + " 个候选文件", tone: "is-muted" };
      case "file_planned":
        return { text: "计划删除 " + event.path + "  (" + size + ")", tone: "is-planned" };
      case "file_deleted":
        return { text: "已删除 " + event.path + "  (" + size + ")", tone: "is-delete" };
      case "file_skipped":
        return { text: "跳过 " + event.path + "  (" + (event.reason || "原因未知") + ")", tone: "is-warn" };
      case "scan_finished": {
        const mode = event.dryRun ? "预演" : "真实删除";
        return {
          text:
            event.directory + "：" + fmt.fmtBytes(event.totalBytes) + " / 触发 " + fmt.fmtBytes(event.triggerBytes) +
            " · 计划 " + (event.plannedFiles || 0) + " 个 " + fmt.fmtBytes(event.plannedBytes || 0) +
            " · 删除 " + (event.deletedFiles || 0) + " 个 · " + mode + " · 用时 " + fmt.fmtDur(event.durationMs),
          tone: "is-muted",
        };
      }
      case "usage_progress":
        return { text: "测量 " + event.directory + "：" + fmt.fmtBytes(event.bytes) + "（" + event.files + " 个文件）", tone: "is-muted" };
      case "run_finished":
        return { text: "运行结束 · 用时 " + fmt.fmtDur(event.durationMs), tone: "is-muted" };
      case "error":
        return { text: "错误 " + (event.directory || "") + "：" + (event.error || ""), tone: "is-error" };
      default:
        return null;
    }
  }

  function pushLog(event) {
    const described = describe(event);
    if (!described) return;
    DC.state.run.logs.push({ time: event.time, text: described.text, tone: described.tone });
    if (DC.state.run.logs.length > 2000) DC.state.run.logs.splice(0, DC.state.run.logs.length - 2000);
  }

  function handleEvent(event) {
    if (!event || !event.kind) return;
    if (event.seq && event.seq <= DC.state.run.lastSeq) return;
    DC.state.run.lastSeq = event.seq || DC.state.run.lastSeq;

    pushLog(event);

    const state = DC.state.run.state || { directories: {}, running: false };
    if (!state.directories) state.directories = {};
    const dirState = event.directory ? state.directories[event.directory] : null;
    if (dirState) {
      if (event.kind === "scan_started") {
        dirState.status = "scanning";
        dirState.bytes = 0;
      }
      if (event.kind === "collect_progress") {
        dirState.status = "scanning";
        dirState.files = event.files;
        dirState.bytes = event.bytes;
      }
      if (event.kind === "waiting_stability") dirState.status = "waiting";
      if (event.kind === "file_planned" || event.kind === "file_deleted") dirState.status = "deleting";
      if (event.kind === "scan_finished") {
        dirState.status = "done";
        dirState.bytes = event.totalBytes;
        dirState.lastScan = event.time;
        dirState.lastSummary = {
          totalBytes: event.totalBytes,
          plannedFiles: event.plannedFiles,
          plannedBytes: event.plannedBytes,
          deletedFiles: event.deletedFiles,
        };
        DC.state.usage[event.directory] = event.totalBytes;
        DC.state.summaries[event.directory] = dirState.lastSummary;
        DC.state.lastScan[event.directory] = event.time;
      }
      if (event.kind === "file_skipped") dirState.lastError = event.reason;
    }
    if (event.kind === "run_started") state.running = true;
    if (event.kind === "run_finished") {
      state.running = false;
      state.mode = "";
      DC.api.runState().then(function (fresh) {
        DC.state.run.state = fresh;
        if (DC.state.page === "run") DC.navigate("run", true);
      });
    }
    DC.state.run.state = state;

    if (DC.state.page === "run" || DC.state.page === "overview") {
      clearTimeout(DC.state.run.timer);
      DC.state.run.timer = setTimeout(function () {
        DC.navigate(DC.state.page, true);
      }, 350);
    }
  }

  async function prefetchSummaries() {
    try {
      const page = await DC.api.queryAudit({ limit: 800, offset: 0 });
      const seen = {};
      (page.rows || []).forEach(function (row) {
        if ((row.action !== "summary" && row.action !== "scan") || seen[row.directory]) return;
        seen[row.directory] = true;
        try {
          const payload = JSON.parse(row.raw);
          const bytes = payload.current_bytes || payload.before_bytes || 0;
          DC.state.summaries[row.directory] = {
            totalBytes: bytes,
            plannedFiles: payload.planned_files || 0,
            plannedBytes: payload.planned_bytes || 0,
            deletedFiles: payload.deleted_files || 0,
          };
          DC.state.usage[row.directory] = bytes;
          DC.state.lastScan[row.directory] = row.time;
        } catch (error) {
          /* ignore malformed rows */
        }
      });
      if (DC.state.page === "overview") DC.navigate("overview", true);
    } catch (error) {
      /* audit log may not exist yet */
    }
  }

  function saveGeometry() {
    try {
      localStorage.setItem(
        "dc.geometry",
        JSON.stringify({ width: window.innerWidth, height: window.innerHeight })
      );
    } catch (error) {
      /* ignore */
    }
  }

  async function boot() {
    document.body.innerHTML = shellHTML();
    const boot = await DC.api.bootstrap();
    DC.state.boot = boot;
    DC.state.theme = boot.theme || "system";
    const storedTheme = (function () {
      try {
        return localStorage.getItem("dc.theme");
      } catch (error) {
        return null;
      }
    })();
    applyTheme(storedTheme || DC.state.theme);

    if (boot.os === "darwin") {
      document.body.classList.add("is-mac");
      const controls = document.querySelector(".window-controls");
      if (controls) controls.remove();
      const spacer = document.querySelector(".titlebar__spacer");
      if (spacer) spacer.remove();
    } else {
      document.body.classList.add("is-windows");
    }

    const version = boot.version || "dev";
    document.getElementById("version-label").textContent = version === "dev" ? "dev" : "v" + version;

    try {
      const geometry = JSON.parse(localStorage.getItem("dc.geometry") || "null");
      if (geometry) DC.api.completeWindowSetup({ width: geometry.width, height: geometry.height, maximised: false });
    } catch (error) {
      /* ignore */
    }

    bindShell();

    DC.applySnapshot(await DC.api.loadConfig());
    DC.state.run.state = await DC.api.runState();
    DC.api.onEvent(handleEvent);

    DC.navigate(DC.pages[window.__DC_PAGE__] ? window.__DC_PAGE__ : "overview");
    prefetchSummaries();

    window.addEventListener("resize", function () {
      clearTimeout(window.__dcResize);
      window.__dcResize = setTimeout(saveGeometry, 400);
    });
  }

  window.addEventListener("DOMContentLoaded", function () {
    boot().catch(function (error) {
      document.body.innerHTML =
        '<div style="padding:40px;font-family:system-ui;color:#f5f5f7;background:#1c1c1e;height:100%">' +
        "<h2>界面启动失败</h2><pre>" + fmt.esc(String(error && error.stack ? error.stack : error)) + "</pre></div>";
    });
  });
})();
