(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  DC.pages.about = {
    title: "关于",
    subtitle: "版本、构建信息与命令行用法",
    actions: function () {
      return "";
    },
    render: function (root) {
      const boot = DC.state.boot || {};
      const snapshot = DC.state.snapshot || {};
      root.innerHTML =
        '<div class="card"><div class="about"><div class="about__icon">' +
        '<svg viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">' +
        '<rect x="3.5" y="6" width="17" height="12" rx="3"/><path d="M3.5 13h17"/><circle cx="7" cy="15.5" r=".9"/><circle cx="10" cy="15.5" r=".9"/>' +
        '<path d="M15 9.5l1.2 3.3L19.5 14l-3.3 1.2L15 18.5"/>' +
        "</svg></div>" +
        "<div><h2 style=\"margin:0;font-size:18px;font-weight:700;letter-spacing:-0.01em\">Directory Cleaner</h2>" +
        '<div class="input-hint" style="margin-top:4px">按容量红线自动清理旧文件的跨平台工具</div>' +
        '<div class="row" style="margin-top:10px;gap:6px"><span class="pill pill--accent">' + fmt.esc(boot.version || "dev") + "</span>" +
        '<span class="pill">' + fmt.esc(boot.platform || "") + "</span>" +
        '<span class="pill">' + fmt.esc(boot.commit || "") + "</span></div></div></div></div>" +
        '<div class="section-title">构建信息</div>' +
        '<div class="card"><dl class="kv">' +
        "<dt>桌面程序</dt><dd>" + fmt.esc(boot.appDir || "—") + "</dd>" +
        "<dt>无界面程序</dt><dd>" + fmt.esc(boot.cliPath || "—") + "</dd>" +
        "<dt>配置文件</dt><dd>" + fmt.esc(snapshot.path || boot.configPath || "—") + "</dd>" +
        "<dt>构建时间</dt><dd>" + fmt.esc(boot.built || "—") + "</dd>" +
        "</dl></div>" +
        '<div class="section-title">命令行</div>' +
        '<div class="card"><p class="input-hint" style="margin:0 0 10px">同一个程序在带参数启动时不会打开窗口，可直接用于计划任务与服务器：</p>' +
        '<pre class="json" style="background:var(--bg-inset);border-radius:8px;padding:12px">' +
        fmt.esc(
          "dircleaner-cli -config directory-cleaner.yaml -once -dry-run\n" +
            "dircleaner-cli -config directory-cleaner.yaml            # 连续运行\n" +
            "dircleaner-gui -config directory-cleaner.yaml -once   # 桌面程序的无窗模式"
        ) +
        "</pre></div>" +
        '<div class="section-title">安全说明</div>' +
        '<div class="card"><p class="input-hint" style="margin:0;line-height:1.7">' +
        "默认 dry_run 为预演：只记录计划删除的文件，不改动磁盘。真实删除按文件最后修改时间从旧到新进行，" +
        "不跟随符号链接，删除前会复核大小与时间，被占用或无权限的文件会被跳过并记录失败原因。" +
        "</p></div>";
    },
  };
})();
