(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  function valueOf(key, fallback) {
    if (DC.draft.has(key)) return DC.draft.get(key);
    return fallback === undefined ? "" : fallback;
  }

  function bytesValue(number) {
    if (!number) return "";
    return fmt.fmtBytesCompact(number);
  }

  function row(label, hint, control, options) {
    const stacked = options && options.stacked;
    return (
      '<div class="form-row"><div class="form-row__label">' + fmt.esc(label) +
      (hint ? "<small>" + fmt.esc(hint) + "</small>" : "") +
      '</div><div class="form-row__control' + (stacked ? " is-stacked" : "") + '">' + control + "</div></div>"
    );
  }

  function textField(path, value, options) {
    const opts = options || {};
    return (
      '<input class="input ' + (opts.mono ? "input--mono " : "") + (opts.narrow ? "input--narrow" : "") +
      '" data-path="' + fmt.esc(path) + '" data-kind="' + fmt.esc(opts.kind || "text") +
      '" value="' + fmt.esc(value) + '" placeholder="' + fmt.esc(opts.placeholder || "") + '" spellcheck="false">'
    );
  }

  function inferitableField(path, value, resolvedHint, kind, extra) {
    const control =
      textField(path, value, { kind: kind, placeholder: resolvedHint }) +
      (extra || "") +
      (value !== ""
        ? '<button class="inherit-btn" data-clear="' + fmt.esc(path) + '">恢复继承</button>'
        : "");
    return control;
  }

  function switchControl(path, effective, explicit) {
    const on = explicit === null || explicit === undefined ? effective : explicit;
    const label = explicit === null || explicit === undefined
      ? "继承默认（" + (effective ? "预演" : "真实删除") + "）"
      : explicit
      ? "预演：只记录，不删除"
      : "真实删除：会永久移除文件";
    return (
      '<div class="switch-row"><button type="button" role="switch" aria-checked="' + (on ? "true" : "false") +
      '" class="switch ' + (on ? "is-on " : "") + (explicit === false ? "switch--warn" : "") +
      '" data-toggle="' + fmt.esc(path) + '" data-state="' + (on ? "on" : "off") + '"></button>' +
      '<span class="input-hint">' + label + "</span>" +
      (explicit === null || explicit === undefined
        ? ""
        : '<button class="inherit-btn" data-clear="' + fmt.esc(path) + '">恢复继承</button>') +
      "</div>"
    );
  }

  function selectedIndex(dirs) {
    let index = dirs.findIndex(function (dir) {
      return dir.name === DC.state.selectedDir;
    });
    if (index < 0 && dirs.length) index = 0;
    return index;
  }

  DC.pages.directories = {
    title: "目录",
    subtitle: "逐个目录设置容量红线与清理规则",
    actions: function () {
      return (
        '<button class="btn btn--secondary" data-act="choose-config">' + icon("folder") + "配置文件</button>" +
        '<button class="btn btn--primary" data-act="add">' + icon("plus") + "添加目录</button>"
      );
    },
    render: function (root, actions) {
      const snapshot = DC.state.snapshot;
      if (!snapshot) {
        root.innerHTML = '<div class="empty"><h3>正在加载配置…</h3></div>';
        return;
      }
      const dirs = snapshot.resolved || [];
      const keyword = (DC.state.search || "").toLowerCase();
      const visible = dirs.filter(function (dir) {
        return !keyword || dir.name.toLowerCase().includes(keyword) || dir.path.toLowerCase().includes(keyword);
      });
      const index = selectedIndex(dirs);
      const current = index >= 0 ? dirs[index] : null;

      const list = visible
        .map(function (dir) {
          const active = current && dir.name === current.name;
          return (
            '<button class="list-item ' + (active ? "is-active" : "") + '" data-select="' + fmt.esc(dir.name) + '">' +
            '<span class="list-item__name"><span class="dot ' + (dir.dryRun ? "dot--ok" : "dot--danger") + '"></span>' +
            fmt.esc(dir.name) + (dir.exists ? "" : ' <span class="pill pill--warn">路径不存在</span>') + "</span>" +
            '<span class="list-item__path">' + fmt.esc(dir.path) + "</span></button>"
          );
        })
        .join("");

      root.classList.add("is-flush");
      root.innerHTML =
        '<div class="split"><div class="split__side"><div class="split__search">' +
        '<input class="input" id="dir-search" placeholder="搜索目录或路径" value="' + fmt.esc(DC.state.search || "") + '">' +
        '</div><div class="split__list">' +
        (list || '<div class="empty" style="padding:24px 12px"><p>没有匹配的目录</p></div>') +
        "</div></div><div class=\"split__main\">" +
        (current ? detail(current, snapshot) : emptyState()) +
        "</div></div>";

      const search = root.querySelector("#dir-search");
      search.addEventListener("input", function () {
        DC.state.search = search.value;
        const position = search.selectionStart;
        DC.navigate("directories", true);
        const next = document.querySelector("#dir-search");
        if (next) {
          next.focus();
          next.setSelectionRange(position, position);
        }
      });
      root.querySelectorAll("[data-select]").forEach(function (button) {
        button.onclick = function () {
          DC.state.selectedDir = button.dataset.select;
          DC.navigate("directories", true);
        };
      });

      actions.querySelector('[data-act="add"]').onclick = addDirectory;
      actions.querySelector('[data-act="choose-config"]').onclick = async function () {
        const path = await DC.api.pickConfigFile();
        if (!path) return;
        try {
          DC.applySnapshot(await DC.api.openConfig(path));
          DC.ui.toast("已切换配置文件", "success");
          DC.navigate("directories", true);
        } catch (error) {
          DC.ui.toast(String(error), "error");
        }
      };

      bindDetail(root, current, snapshot);
    },
  };

  function emptyState() {
    return (
      '<div class="empty">' + icon("folder") + "<h3>还没有目录</h3><p>点击右上角「添加目录」，选择要监控的文件夹并设置容量红线。</p></div>"
    );
  }

  function detail(dir, snapshot) {
    const defaults = snapshot.defaults;
    const raw = snapshot.config && snapshot.config.directories ? snapshot.config.directories : [];
    const rawDir =
      raw.find(function (item) {
        return item.name === dir.name;
      }) || {};
    const base = "directories[" + dir.name + "]";

    const trigger = valueOf(base + ".trigger_bytes", bytesValue(dir.triggerBytes));
    const target = valueOf(base + ".target_bytes", bytesValue(dir.targetBytes));
    const scanInterval = valueOf(base + ".scan_interval", rawDir.scanInterval || "");
    const stableFor = valueOf(base + ".stable_for", rawDir.stableFor || "");
    const minAge = valueOf(base + ".min_age", rawDir.minAge || "");
    const workers = valueOf(base + ".max_workers", rawDir.maxWorkers ? String(rawDir.maxWorkers) : "");
    const explicitDry = rawDir.dryRun;

    return (
      '<div class="detail-head"><div style="min-width:0">' +
      '<div class="row" style="gap:8px"><h2>' + fmt.esc(dir.name) + "</h2>" +
      '<span class="pill ' + (dir.dryRun ? "" : "pill--danger") + '">' + (dir.dryRun ? "预演" : "真实删除") + "</span>" +
      (dir.exists ? "" : '<span class="pill pill--warn">路径不存在</span>') + "</div>" +
      '<p title="' + fmt.esc(dir.path) + '">' + fmt.esc(dir.path) + "</p></div>" +
      '<div class="row"><button class="btn btn--secondary btn--sm" data-act="rename">重命名</button>' +
      '<button class="btn btn--danger btn--sm" data-act="remove">' + icon("trash") + "移除</button></div></div>" +
      '<div class="detail-body">' +
      '<div class="form-group"><div class="form-group__title">标识</div>' +
      row("名称", "用于审计日志，不能重复", '<span class="readonly">' + fmt.esc(dir.name) + "</span>") +
      row(
        "路径",
        "递归扫描该目录，不跟随符号链接",
        textField(base + ".path", valueOf(base + ".path", rawDir.path || dir.path), { mono: true }) +
          '<button class="btn btn--secondary btn--sm" data-act="browse">选择…</button>'
      ) +
      "</div>" +
      '<div class="form-group"><div class="form-group__title">容量</div>' +
      row(
        "触发容量",
        "超过该值才开始清理",
        textField(base + ".trigger_bytes", trigger, { kind: "bytes", placeholder: "100GB" }) +
          '<span class="input-hint" data-hint="' + fmt.esc(base + ".trigger_bytes") + '">当前 ' +
          (fmt.parseBytes(trigger) ? fmt.fmtBytes(fmt.parseBytes(trigger)) : "未填写") + "</span>",
        { stacked: true }
      ) +
      row(
        "目标容量",
        "清理到该值以下即停止",
        textField(base + ".target_bytes", target, { kind: "bytes", placeholder: "80GB" }) +
          '<span class="input-hint" data-hint="' + fmt.esc(base + ".target_bytes") + '">当前 ' +
          (fmt.parseBytes(target) ? fmt.fmtBytes(fmt.parseBytes(target)) : "未填写") + "，必须小于触发容量</span>",
        { stacked: true }
      ) +
      "</div>" +
      '<div class="form-group"><div class="form-group__title">清理规则（留空表示继承）</div>' +
      row("扫描周期", "连续运行时的间隔", inferitableField(base + ".scan_interval", scanInterval, "继承 · " + fmt.durInput(defaults.scanIntervalMs), "duration")) +
      row("稳定性观察", "删除前统一等待并复核", inferitableField(base + ".stable_for", stableFor, "继承 · " + fmt.durInput(defaults.stableForMs), "duration")) +
      row("文件最小年龄", "最后修改时间需早于该值", inferitableField(base + ".min_age", minAge, "继承 · " + fmt.durInput(defaults.minAgeMs), "duration")) +
      row(
        "并发检查数",
        "只影响检查，不影响删除并发",
        textField(base + ".max_workers", workers, { kind: "int", narrow: true, placeholder: "继承 · " + defaults.maxWorkers }) +
          (workers !== "" ? '<button class="inherit-btn" data-clear="' + fmt.esc(base + ".max_workers") + '">恢复继承</button>' : "")
      ) +
      row("删除模式", "默认预演，确认后再关闭", switchControl(base + ".dry_run", dir.dryRun, explicitDry === null || explicitDry === undefined ? undefined : explicitDry)) +
      "</div>" +
      (dir.exists
        ? ""
        : '<div class="banner banner--warn">' + icon("warning") + "<div>该路径当前不可访问，扫描会记录失败但不会删除任何文件。</div></div>") +
      "</div>"
    );
  }

  function bindDetail(root, dir, snapshot) {
    if (!dir) return;
    const base = "directories[" + dir.name + "]";
    const browse = root.querySelector('[data-act="browse"]');
    if (browse) {
      browse.onclick = async function () {
        const picked = await DC.api.pickDirectory(dir.path);
        if (!picked) return;
        const input = root.querySelector('[data-path="' + base + '.path"]');
        input.value = picked;
        DC.draft.set(base + ".path", picked);
        DC.markDirty();
      };
    }
    const remove = root.querySelector('[data-act="remove"]');
    if (remove) {
      remove.onclick = async function () {
        const ok = await DC.ui.confirm({
          title: "移除目录 " + dir.name + "？",
          body: "<p>只会从配置中移除该条目，<strong>不会删除磁盘上的任何文件</strong>。保存后立即生效。</p>",
          confirmText: "移除",
          danger: true,
        });
        if (!ok) return;
        try {
          await DC.actions.save({ remove: [dir.name] });
          DC.state.selectedDir = null;
          DC.ui.toast("已移除目录 " + dir.name, "success");
        } catch (error) {
          DC.ui.toast(String(error), "error");
        }
      };
    }
    const rename = root.querySelector('[data-act="rename"]');
    if (rename) {
      rename.onclick = async function () {
        const values = await DC.ui.form({
          title: "重命名目录",
          body: "<p>名称用于审计日志区分目录，必须唯一。</p>",
          fields: [{ key: "name", label: "名称", value: dir.name, placeholder: "例如 rundata" }],
          confirmText: "重命名",
        });
        if (!values || !values.name || values.name === dir.name) return;
        try {
          await DC.actions.save({ edits: [{ path: base + ".name", value: values.name }] });
          DC.state.selectedDir = values.name;
          DC.ui.toast("已重命名为 " + values.name, "success");
        } catch (error) {
          DC.ui.toast(String(error), "error");
        }
      };
    }
  }

  async function addDirectory() {
    const values = await DC.ui.form({
      title: "添加目录",
      body: "<p>容量支持 KB / MB / GB / TB，例如 <code>100GB</code>。默认继承全局的清理规则。</p>",
      fields: [
        { key: "name", label: "名称", placeholder: "例如 rundata" },
        { key: "path", label: "路径", placeholder: "C:\\3Dshape\\app\\rundata", mono: true },
        { key: "trigger", label: "触发容量", value: "100GB" },
        { key: "target", label: "目标容量", value: "80GB" },
      ],
      confirmText: "添加",
    });
    if (!values) return;
    const trigger = fmt.parseBytes(values.trigger);
    const target = fmt.parseBytes(values.target);
    if (!values.name) {
      DC.ui.toast("请填写名称", "error");
      return;
    }
    if (!values.path) {
      DC.ui.toast("请填写路径", "error");
      return;
    }
    if (trigger === null || target === null || trigger <= target) {
      DC.ui.toast("需要满足：触发容量 > 目标容量 ≥ 0", "error");
      return;
    }
    try {
      await DC.actions.save({
        add: [{ name: values.name, path: values.path, triggerBytes: trigger, targetBytes: target }],
      });
      DC.state.selectedDir = values.name;
      DC.ui.toast("已添加目录 " + values.name, "success");
      DC.navigate("directories", true);
    } catch (error) {
      DC.ui.toast(String(error), "error");
    }
  }
})();
