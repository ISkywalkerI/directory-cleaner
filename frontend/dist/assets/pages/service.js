(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  function statePill(info) {
    if (!info) return '<span class="pill">未知</span>';
    if (!info.supported) return '<span class="pill pill--warn">当前平台不支持</span>';
    if (!info.installed) return '<span class="pill">未安装</span>';
    const running = /running/i.test(info.status || "");
    return running ? '<span class="pill pill--success">运行中</span>' : '<span class="pill pill--warn">已安装 · 未运行</span>';
  }

  async function refresh(render) {
    try {
      DC.state.service = await DC.api.serviceInfo();
    } catch (error) {
      DC.state.service = { error: String(error) };
    }
    render();
  }

  DC.pages.service = {
    title: "服务",
    subtitle: "注册为开机自启的后台服务（Windows 使用 NSSM，Ubuntu 使用 systemd）",
    actions: function () {
      return '<button class="btn btn--secondary" data-act="reload">' + icon("refresh") + "刷新状态</button>";
    },
    render: function (root, actions) {
      const info = DC.state.service || {};
      const supported = info.supported !== false;
      const broken = Boolean(info.error);
      const statusCard = broken
        ? '<div class="card"><div class="service-head"><div class="service-head__icon" style="background:var(--danger-soft);color:var(--danger)">' +
          icon("warning") + "</div><div class=\"grow\"><div class=\"row\" style=\"gap:8px\">" +
          '<h2 style="margin:0;font-size:16px;font-weight:650">无法管理服务</h2><span class="pill pill--danger">需要修复</span></div>' +
          '<div class="input-hint" style="margin-top:4px">' + fmt.esc(info.error) + "</div></div>" +
          '<button class="btn btn--secondary" data-act="recheck">重新检测</button></div></div>'
        : '<div class="card"><div class="service-head">' +
          '<div class="service-head__icon">' + icon("layers") + "</div>" +
          '<div class="grow"><div class="row" style="gap:8px"><h2 style="margin:0;font-size:16px;font-weight:650">' +
          fmt.esc(info.name || "directory-cleaner") + "</h2>" + statePill(info) + "</div>" +
          '<div class="input-hint" style="margin-top:3px">以无界面模式常驻运行，按配置周期扫描</div></div>' +
          '<div class="row">' +
          '<button class="btn btn--primary" data-act="install"' + (info.installed ? " disabled" : "") + ">安装</button>" +
          '<button class="btn btn--secondary" data-act="start"' + (info.installed ? "" : " disabled") + ">启动</button>" +
          '<button class="btn btn--secondary" data-act="stop"' + (info.installed ? "" : " disabled") + ">停止</button>" +
          '<button class="btn btn--secondary" data-act="restart"' + (info.installed ? "" : " disabled") + ">重启</button>" +
          "</div></div>" +
          (info.status
            ? '<pre class="json" style="max-height:132px;margin:14px 0 0;background:var(--bg-inset);border-radius:8px;padding:10px 12px">' +
              fmt.esc(info.status) + "</pre>"
            : "") +
          "</div>";

      root.innerHTML =
        (!info.elevated && supported && !broken
          ? '<div class="banner banner--info">' + icon("shield") +
            "<div>服务操作需要管理员权限，执行时会弹出系统授权窗口（UAC / polkit）。</div></div>"
          : "") +
        (!supported
          ? '<div class="banner banner--warn">' + icon("warning") + "<div>当前平台没有服务管理器，请使用命令行或系统自带的任务调度。</div></div>"
          : "") +
        (info.legacyInstalled
          ? '<div class="banner banner--warn">' + icon("warning") +
            '<div class="grow"><div><b>检测到旧服务 ' + fmt.esc(info.legacyName || "DirectoryCleaner") +
            "</b>，它指向已改名的旧程序文件。</div>" +
            '<div class="input-hint" style="margin-top:2px">建议先卸载旧服务，再按新名称 directory-cleaner 安装。</div></div>' +
            '<button class="btn btn--secondary btn--sm" data-act="legacy-remove">卸载旧服务</button></div>'
          : "") +
        statusCard +
        '<div class="section-title">程序信息</div>' +
        '<div class="card"><dl class="kv">' +
        "<dt>无界面程序</dt><dd title=\"" + fmt.esc(info.executable || "") + "\">" + fmt.esc(info.executable || "—") + "</dd>" +
        "<dt>配置文件</dt><dd title=\"" + fmt.esc(info.config || "") + "\">" + fmt.esc(info.config || "—") + "</dd>" +
        "<dt>工作目录</dt><dd title=\"" + fmt.esc(info.root || "") + "\">" + fmt.esc(info.root || "—") + "</dd>" +
        "<dt>提权助手</dt><dd title=\"" + fmt.esc(info.helper || "") + "\">" + fmt.esc(info.helper || "—") + "</dd>" +
        (info.user ? "<dt>运行用户</dt><dd>" + fmt.esc(info.user) + ":" + fmt.esc(info.group || "") + "</dd>" : "") +
        (info.writePaths && info.writePaths.length ? "<dt>可写路径</dt><dd title=\"" + fmt.esc(info.writePaths.join("\n")) + "\">" + fmt.esc(info.writePaths.join(" · ")) + "</dd>" : "") +
        "<dt>当前权限</dt><dd>" + (info.elevated ? "管理员" : "普通用户") + "</dd>" +
        "</dl></div>" +
        '<div class="section-title">危险操作</div>' +
        '<div class="danger-zone"><div class="row--between row"><div><div style="font-weight:600;font-size:12.5px">卸载服务</div>' +
        '<div class="input-hint">停止并移除服务注册，配置文件与审计日志保持不变。</div></div>' +
        '<button class="btn btn--danger" data-act="uninstall"' + (info.installed ? "" : " disabled") + ">卸载</button></div></div>";

      actions.querySelector('[data-act="reload"]').onclick = function () {
        refresh(function () {
          DC.navigate("service", true);
        });
      };
      const recheck = root.querySelector('[data-act="recheck"]');
      const legacyRemove = root.querySelector('[data-act="legacy-remove"]');
      if (legacyRemove) {
        legacyRemove.onclick = async function () {
          const legacyName = info.legacyName || "DirectoryCleaner";
          const ok = await DC.ui.confirm({
            title: "卸载旧服务 " + legacyName + "？",
            body: "<p>会停止并移除这个旧名字的服务注册，配置与审计日志不受影响。之后可按新名称重新安装。</p>",
            confirmText: "卸载旧服务",
            danger: true,
          });
          if (!ok) return;
          try {
            DC.state.service = await DC.api.serviceAction("uninstall", legacyName);
            DC.ui.toast("旧服务已卸载", "success");
          } catch (error) {
            DC.ui.toast(String(error), "error");
          }
          DC.navigate("service", true);
        };
      }
      if (recheck) {
        recheck.onclick = function () {
          DC.state.service = null;
          refresh(function () {
            DC.navigate("service", true);
          });
        };
      }

      function bind(action, label, danger) {
        const button = root.querySelector('[data-act="' + action + '"]');
        if (!button) return;
        button.onclick = async function () {
          if (danger) {
            const ok = await DC.ui.confirm({
              title: label + "服务？",
              body: "<p>这会修改系统服务注册，可能需要管理员授权。</p>",
              confirmText: label,
              danger: true,
            });
            if (!ok) return;
          }
          button.disabled = true;
          try {
            DC.state.service = await DC.api.serviceAction(action, info.name || "");
            DC.ui.toast(label + "成功", "success");
          } catch (error) {
            DC.ui.toast(String(error), "error");
          }
          DC.navigate("service", true);
        };
      }
      bind("install", "安装", true);
      bind("start", "启动", false);
      bind("stop", "停止", false);
      bind("restart", "重启", false);
      bind("uninstall", "卸载", true);

      if (!DC.state.service || !DC.state.service.status) {
        refresh(function () {
          DC.navigate("service", true);
        });
      }
    },
  };
})();
