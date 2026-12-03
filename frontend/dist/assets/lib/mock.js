(function () {
  const DC = (window.DC = window.DC || {});
  if (window.go && window.go.main && window.go.main.App) return;

  const GB = 1024 * 1024 * 1024;
  const MB = 1024 * 1024;

  const dirs = [
    { name: "rundata", path: "C:\\3Dshape\\app\\rundata", trigger: 100 * GB, target: 80 * GB, used: 118.4 * GB, dry: true },
    { name: "Directory Cleaner logs", path: "E:\\BaoSight\\Project\\directory-cleaner\\logs", trigger: 200 * MB, target: 80 * MB, used: 96 * MB, dry: true },
    { name: "rendercache", path: "D:\\render\\cache", trigger: 40 * GB, target: 24 * GB, used: 21.6 * GB, dry: false },
  ];

  const now = Date.now();
  const auditRows = [];
  const actions = ["scan", "delete", "summary"];
  for (let index = 0; index < 42; index++) {
    const dir = dirs[index % dirs.length];
    const action = actions[index % 3];
    const time = new Date(now - index * 72000).toISOString();
    const payload = {
      time,
      directory: dir.name,
      path: dir.path,
      dry_run: dir.dry,
      action,
      before_bytes: Math.round(dir.used),
    };
    if (action === "delete") {
      payload.file = { path: dir.path + "\\part-" + (1000 + index) + ".bin", size: Math.round(48 * MB), mod_time: time };
      payload.reason = dir.dry ? "dry_run" : undefined;
    }
    if (action === "summary") {
      payload.current_bytes = Math.round(dir.used);
      payload.planned_files = 3;
      payload.planned_bytes = Math.round(12.4 * GB);
      payload.deleted_files = dir.dry ? 0 : 3;
      payload.deleted_bytes = dir.dry ? 0 : Math.round(12.4 * GB);
    }
    auditRows.push({
      time,
      directory: dir.name,
      action,
      dryRun: dir.dry,
      raw: JSON.stringify(payload),
      source: "C:\\...\\dir-cleaner-20261202-093500.jsonl",
      line: index + 1,
    });
  }

  const listeners = [];
  let running = false;
  let mode = "";
  let seq = 0;
  const dirStates = {};
  dirs.forEach(function (dir) {
    dirStates[dir.name] = {
      name: dir.name,
      path: dir.path,
      status: "idle",
      files: 0,
      bytes: Math.round(dir.used),
      triggerBytes: dir.trigger,
      targetBytes: dir.target,
      dryRun: dir.dry,
      lastScan: new Date(now - 1000 * 60 * 14).toISOString(),
      lastSummary: null,
    };
  });

  function emit(event) {
    event.seq = ++seq;
    event.time = event.time || new Date().toISOString();
    listeners.forEach(function (handler) {
      handler(event);
    });
  }

  function state() {
    const copy = { running: running, mode: mode, dryRun: true, runId: running ? "mock-run" : "", startedAt: new Date(now).toISOString(), auditLog: "logs/dir-cleaner-mock.jsonl", directories: {}, order: [] };
    dirs.forEach(function (dir) {
      copy.directories[dir.name] = Object.assign({}, dirStates[dir.name]);
      copy.order.push(dir.name);
    });
    return copy;
  }

  function delay(value, ms) {
    return new Promise(function (resolve) {
      setTimeout(function () {
        resolve(value);
      }, ms || 120);
    });
  }

  const config = {
    version: 1,
    defaults: {
      scanInterval: "1h",
      stableFor: "10s",
      minAge: "24h",
      maxWorkers: 4,
      dryRun: true,
      auditLogDir: "logs",
      auditLogMaxBytes: 10 * MB,
    },
    directories: dirs.map(function (dir) {
      return {
        name: dir.name,
        path: dir.path,
        triggerBytes: dir.trigger,
        targetBytes: dir.target,
        scanInterval: dir.name === "Directory Cleaner logs" ? "30s" : "",
        stableFor: "",
        minAge: "",
        maxWorkers: 0,
        dryRun: dir.dry === true ? null : dir.dry,
      };
    }),
  };

  const raw = [
    "# Directory Cleaner configuration",
    "version: 1",
    "defaults:",
    "  scan_interval: 1h",
    "  stable_for: 10s",
    "  min_age: 24h",
    "  max_workers: 4",
    "  dry_run: true",
    "  audit_log_dir: logs",
    "  audit_log_max_bytes: 10MB",
    "directories:",
    "  - name: rundata",
    "    path: C:\\\\3Dshape\\\\app\\\\rundata",
    "    trigger_bytes: 100GB",
    "    target_bytes: 80GB",
  ].join("\n");

  const snapshot = {
    path: "C:\\Program Files\\Directory Cleaner\\directory-cleaner.yaml",
    raw: raw,
    exists: true,
    config: config,
    defaults: {
      scanIntervalMs: 3600000,
      stableForMs: 10000,
      minAgeMs: 86400000,
      maxWorkers: 4,
      dryRun: true,
      auditLogDir: "logs",
      auditLogMaxBytes: 10 * MB,
    },
    resolved: dirs.map(function (dir) {
      return {
        name: dir.name,
        path: dir.path,
        triggerBytes: dir.trigger,
        targetBytes: dir.target,
        scanIntervalMs: dir.name === "Directory Cleaner logs" ? 30000 : 3600000,
        stableForMs: 10000,
        minAgeMs: 86400000,
        maxWorkers: 4,
        dryRun: dir.dry,
        exists: true,
      };
    }),
    warnings: [],
  };

  const service = {
    supported: true,
    installed: true,
    status: "SERVICE_NAME: directory-cleaner\n        STATE              : 4  RUNNING",
    name: "directory-cleaner",
    executable: "C:\\Program Files\\Directory Cleaner\\dircleaner-cli.exe",
    config: snapshot.path,
    root: "C:\\Program Files\\Directory Cleaner",
    user: "",
    group: "",
    writePaths: [],
    elevated: false,
    helper: "C:\\Program Files\\Directory Cleaner\\dircleaner-cli.exe",
  };

  function filterAudit(query) {
    const needle = (query.needle || "").toLowerCase();
    const rows = auditRows.filter(function (row) {
      if (query.directory && row.directory !== query.directory) return false;
      if (query.action && row.action !== query.action) return false;
      if (needle && !(row.directory + " " + row.action + " " + row.raw).toLowerCase().includes(needle)) return false;
      return true;
    });
    const offset = query.offset || 0;
    const limit = query.limit || 500;
    return {
      rows: rows.slice(offset, offset + limit),
      total: rows.length,
      directories: dirs.map(function (dir) {
        return dir.name;
      }),
      actions: ["delete", "scan", "summary"],
      errors: [],
    };
  }

  DC.mock = {
    subscribe: function (handler) {
      listeners.push(handler);
      return function () {
        const index = listeners.indexOf(handler);
        if (index >= 0) listeners.splice(index, 1);
      };
    },
    bootstrap: function () {
      return delay({
        configPath: snapshot.path,
        configExists: true,
        version: "1.0.0",
        commit: "preview",
        built: "2026-12-02",
        platform: "windows/amd64",
        os: "windows",
        appDir: "C:\\Program Files\\Directory Cleaner",
        clipPath: "",
        cliPath: "C:\\Program Files\\Directory Cleaner\\dircleaner-cli.exe",
        elevated: false,
        serviceSupported: true,
        serviceName: "directory-cleaner",
        theme: "system",
      });
    },
    loadConfig: function () {
      return delay(snapshot);
    },
    saveConfig: function (request) {
      (request.edits || []).forEach(function (edit) {
        const parts = edit.path.split(".");
        if (parts[0] === "defaults") {
          config.defaults[toCamel(parts[1])] = edit.value;
        }
      });
      return delay({ path: snapshot.path, raw: snapshot.raw, exists: true, config: config, defaults: snapshot.defaults, resolved: snapshot.resolved, warnings: snapshot.warnings, restarted: false });
    },
    reloadConfig: function () {
      return delay(snapshot);
    },
    openConfig: function () {
      return delay(snapshot);
    },
    createConfig: function () {
      return delay(snapshot);
    },
    pickDirectory: function () {
      return delay("D:\\example\\path");
    },
    pickConfigFile: function () {
      return delay(snapshot.path);
    },
    openConfigFolder: function () {
      DC.ui.toast("预览模式：不会打开资源管理器");
      return delay(null);
    },
    openAuditFolder: function () {
      DC.ui.toast("预览模式：不会打开资源管理器");
      return delay(null);
    },
    resolvedPaths: function () {
      return delay({});
    },
    runState: function () {
      return delay(state());
    },
    startRun: function (request) {
      running = true;
      mode = request.mode;
      dirs.forEach(function (dir) {
        dirStates[dir.name].status = "scanning";
      });
      emit({ kind: "run_started", dryRun: true, files: dirs.length, message: mode });
      let step = 0;
      const timer = setInterval(function () {
        step++;
        const dir = dirs[step % dirs.length];
        emit({ kind: "scan_started", directory: dir.name, path: dir.path, dryRun: dir.dry, triggerBytes: dir.trigger, targetBytes: dir.target });
        emit({ kind: "scan_finished", directory: dir.name, dryRun: dir.dry, files: 120 + step, totalBytes: Math.round(dir.used), triggerBytes: dir.trigger, targetBytes: dir.target, plannedFiles: 3, plannedBytes: Math.round(8 * GB), deletedFiles: 0, deletedBytes: 0, skippedFiles: 1, remainBytes: Math.round(dir.used), durationMs: 1400 });
        if (step >= 3) {
          clearInterval(timer);
          running = false;
          emit({ kind: "run_finished", durationMs: 4200 });
        }
      }, 900);
      return delay(state());
    },
    stopRun: function () {
      running = false;
      emit({ kind: "run_finished", durationMs: 1000 });
      return delay(state());
    },
    scanOnce: function (request) {
      const dir = request.directories && request.directories.length ? request.directories[0] : dirs[0].name;
      emit({ kind: "scan_started", directory: dir, path: dirs[0].path, dryRun: true });
      emit({ kind: "scan_finished", directory: dir, dryRun: true, files: 210, totalBytes: Math.round(dirs[0].used), triggerBytes: dirs[0].trigger, targetBytes: dirs[0].target, plannedFiles: 4, plannedBytes: Math.round(14 * GB), remainBytes: Math.round(dirs[0].used), durationMs: 1600 });
      return delay([]);
    },
    measure: function (names) {
      const result = {};
      dirs.forEach(function (dir) {
        if (!names || !names.length || names.includes(dir.name)) {
          result[dir.name] = { path: dir.path, files: 1200, bytes: Math.round(dir.used) };
        }
      });
      return delay(result);
    },
    recentEvents: function () {
      return delay([]);
    },
    queryAudit: function (query) {
      return delay(filterAudit(query || {}));
    },
    auditDir: function () {
      return delay("logs");
    },
    serviceInfo: function () {
      return delay(service);
    },
    serviceStatus: function () {
      return delay(service.status);
    },
    serviceAction: function (action) {
      DC.ui.toast("预览模式：服务动作 " + action + " 已模拟");
      return delay(service);
    },
    isElevated: function () {
      return delay(false);
    },
    setTheme: function () {},
    completeWindowSetup: function () {},
    saveUIState: function () {},
    minimise: function () {},
    toggleMaximise: function () {},
    close: function () {},
    isMaximised: function () {
      return false;
    },
  };

  function toCamel(value) {
    return String(value).replace(/_([a-z])/g, function (_, letter) {
      return letter.toUpperCase();
    });
  }
})();
