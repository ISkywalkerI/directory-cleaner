(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  function valueOf(key, fallback) {
    return DC.draft.has(key) ? DC.draft.get(key) : fallback === undefined ? "" : fallback;
  }

  function row(label, hint, control, stacked) {
    return (
      '<div class="form-row"><div class="form-row__label">' + fmt.esc(label) +
      (hint ? "<small>" + fmt.esc(hint) + "</small>" : "") +
      '</div><div class="form-row__control' + (stacked ? " is-stacked" : "") + '">' + control + "</div></div>"
    );
  }

  DC.pages.general = {
    title: "常规",
    subtitle: "所有目录共享的默认值与审计日志设置",
    actions: function () {
      return (
        '<button class="btn btn--secondary" data-act="open-folder">' + icon("folder") + "打开所在目录</button>" +
        '<button class="btn btn--secondary" data-act="reload">' + icon("refresh") + "重新读取</button>"
      );
    },
    render: function (root, actions) {
      const snapshot = DC.state.snapshot;
      if (!snapshot) {
        root.innerHTML = '<div class="empty"><h3>正在加载配置…</h3></div>';
        return;
      }
      const raw = (snapshot.config && snapshot.config.defaults) || {};
      const defaults = snapshot.defaults;
      const dryRun = raw.dryRun === null || raw.dryRun === undefined ? defaults.dryRun : raw.dryRun;
      const dryValue = valueOf("defaults.dry_run", dryRun ? "true" : "false") === "true";

      root.innerHTML =
        (snapshot.parseError
          ? '<div class="banner banner--danger">' + icon("warning") + "<div><b>配置无法解析</b><div>" + fmt.esc(snapshot.parseError) + "</div></div></div>"
          : "") +
        '<div class="section-title">配置文件</div>' +
        '<div class="form-group">' +
        row("路径", "GUI 启动时位于程序目录", '<span class="readonly" title="' + fmt.esc(snapshot.path) + '">' + fmt.esc(snapshot.path) + "</span>") +
        row("格式版本", "当前仅支持 version 1", '<span class="readonly">' + (snapshot.config.version || 1) + "</span>") +
        row(
          "审计日志目录",
          "相对路径以程序工作目录为基准",
          '<input class="input input--mono" data-path="defaults.audit_log_dir" data-kind="text" value="' +
            fmt.esc(valueOf("defaults.audit_log_dir", raw.auditLogDir || defaults.auditLogDir)) +
            '" spellcheck="false"><button class="btn btn--secondary btn--sm" data-act="browse-audit">选择…</button>'
        ) +
        row(
          "单个日志上限",
          "0 表示不轮转",
          '<input class="input input--narrow" data-path="defaults.audit_log_max_bytes" data-kind="bytes" value="' +
            fmt.esc(valueOf("defaults.audit_log_max_bytes", fmt.fmtBytesCompact(defaults.auditLogMaxBytes))) +
            '"><span class="input-hint">默认 10MB</span>'
        ) +
        "</div>" +
        '<div class="section-title">清理默认值</div>' +
        '<div class="form-group">' +
        row(
          "扫描周期",
          "连续运行时的扫描间隔",
          '<input class="input input--narrow" data-path="defaults.scan_interval" data-kind="duration" value="' +
            fmt.esc(valueOf("defaults.scan_interval", raw.scanInterval || fmt.durInput(defaults.scanIntervalMs))) +
            '"><span class="chips"><button class="chip" data-fill="defaults.scan_interval" data-value="30s">30s</button>' +
            '<button class="chip" data-fill="defaults.scan_interval" data-value="5m">5m</button>' +
            '<button class="chip" data-fill="defaults.scan_interval" data-value="1h">1h</button></span>'
        ) +
        row(
          "稳定性观察",
          "删除前统一等待并复核大小与时间",
          '<input class="input input--narrow" data-path="defaults.stable_for" data-kind="duration" value="' +
            fmt.esc(valueOf("defaults.stable_for", raw.stableFor || fmt.durInput(defaults.stableForMs))) +
            '"><span class="chips"><button class="chip" data-fill="defaults.stable_for" data-value="0s">0s</button>' +
            '<button class="chip" data-fill="defaults.stable_for" data-value="2m">2m</button></span>'
        ) +
        row(
          "文件最小年龄",
          "最后修改时间需早于该值才会被清理",
          '<input class="input input--narrow" data-path="defaults.min_age" data-kind="duration" value="' +
            fmt.esc(valueOf("defaults.min_age", raw.minAge || fmt.durInput(defaults.minAgeMs))) +
            '"><span class="chips"><button class="chip" data-fill="defaults.min_age" data-value="10m">10m</button>' +
            '<button class="chip" data-fill="defaults.min_age" data-value="1h">1h</button></span>'
        ) +
        row(
          "并发检查数",
          "只控制稳定性检查并发，不影响删除并发",
          '<input class="input input--narrow" data-path="defaults.max_workers" data-kind="int" value="' +
            fmt.esc(valueOf("defaults.max_workers", String(raw.maxWorkers || defaults.maxWorkers))) +
            '"><span class="input-hint">至少 1</span>'
        ) +
        row(
          "删除模式",
          "预演只写审计日志，不删除文件",
          '<div class="switch-row"><button type="button" role="switch" class="switch ' +
            (dryValue ? "is-on" : "switch--warn") +
            '" data-toggle="defaults.dry_run" data-state="' + (dryValue ? "on" : "off") + '"></button>' +
            '<span class="input-hint">' + (dryValue ? "预演（推荐）" : "真实删除：会永久移除文件") + "</span></div>"
        ) +
        "</div>" +
        (dryValue
          ? ""
          : '<div class="banner banner--danger">' + icon("warning") +
            "<div><b>当前为真实删除模式。</b>超过触发容量时程序将直接删除最旧的文件，没有回收站，无法恢复。</div></div>") +
        '<div class="section-title">诊断</div>' +
        '<div class="form-group">' +
        row("工作目录", "相对路径以此目录解析", '<span class="readonly">' + fmt.esc((DC.state.boot && DC.state.boot.appDir) || "—") + "</span>") +
        row("无界面程序", "服务与命令行使用该程序", '<span class="readonly">' + fmt.esc((DC.state.boot && DC.state.boot.cliPath) || "—") + "</span>") +
        row("版本", fmt.esc((DC.state.boot && DC.state.boot.platform) || ""), '<span class="readonly">' + fmt.esc((DC.state.boot && DC.state.boot.version) || "") + " · " + fmt.esc((DC.state.boot && DC.state.boot.commit) || "") + "</span>") +
        "</div>";

      actions.querySelector('[data-act="open-folder"]').onclick = function () {
        DC.api.openConfigFolder().catch(function (error) {
          DC.ui.toast(String(error), "error");
        });
      };
      actions.querySelector('[data-act="reload"]').onclick = async function () {
        if (DC.draft.size) {
          const ok = await DC.ui.confirm({
            title: "放弃未保存的修改？",
            body: "<p>重新读取会丢弃当前所有未保存的改动。</p>",
            confirmText: "重新读取",
            danger: true,
          });
          if (!ok) return;
        }
        try {
          DC.applySnapshot(await DC.api.reloadConfig());
          DC.ui.toast("已重新读取配置文件", "success");
          DC.navigate("general", true);
        } catch (error) {
          DC.ui.toast(String(error), "error");
        }
      };
      const auditBrowse = root.querySelector('[data-act="browse-audit"]');
      if (auditBrowse) {
        auditBrowse.onclick = async function () {
          const picked = await DC.api.pickDirectory(valueOf("defaults.audit_log_dir", raw.auditLogDir || ""));
          if (!picked) return;
          const input = root.querySelector('[data-path="defaults.audit_log_dir"]');
          input.value = picked;
          DC.draft.set("defaults.audit_log_dir", picked);
          DC.markDirty();
        };
      }
      root.querySelectorAll("[data-fill]").forEach(function (chip) {
        chip.onclick = function () {
          const input = root.querySelector('[data-path="' + chip.dataset.fill + '"]');
          input.value = chip.dataset.value;
          DC.draft.set(chip.dataset.fill, chip.dataset.value);
          DC.validateField(input);
          DC.markDirty();
        };
      });
    },
  };
})();
