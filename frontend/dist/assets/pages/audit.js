(function () {
  const DC = (window.DC = window.DC || {});
  const fmt = DC.fmt;
  const icon = DC.ui.icon;

  function queryState() {
    if (!DC.state.audit.query) {
      DC.state.audit.query = { needle: "", directory: "", action: "", from: "", to: "", limit: 500, offset: 0 };
    }
    return DC.state.audit.query;
  }

  function toISO(value) {
    if (!value) return null;
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? null : date.toISOString();
  }

  async function load(reset) {
    const query = queryState();
    if (reset) query.offset = 0;
    const page = await DC.api.queryAudit({
      needle: query.needle,
      directory: query.directory,
      action: query.action,
      from: toISO(query.from),
      to: toISO(query.to),
      limit: query.limit,
      offset: query.offset,
    });
    if (reset) DC.state.audit.rows = [];
    DC.state.audit.rows = DC.state.audit.rows.concat(page.rows || []);
    DC.state.audit.total = page.total || 0;
    DC.state.audit.dirs = page.directories || [];
    DC.state.audit.actions = page.actions || [];
    DC.state.audit.selected = DC.state.audit.selected || (page.rows && page.rows[0]) || null;
  }

  function detailHTML(row) {
    if (!row) {
      return '<div class="audit-empty">选择左侧任意一条记录查看完整事件</div>';
    }
    let pretty = row.raw;
    try {
      pretty = JSON.stringify(JSON.parse(row.raw), null, 2);
    } catch (error) {
      /* keep raw */
    }
    return (
      '<div class="audit-detail__head"><span>' + fmt.esc(row.action) + " · " + fmt.esc(row.directory) +
      '</span><button class="btn btn--ghost btn--sm" data-act="copy">' + icon("copy") + "复制</button></div>" +
      '<div class="audit-detail__sub">' + fmt.esc((row.source || "").split(/[\\\\/]/).pop() + ":" + row.line) + "</div>" +
      '<pre class="json">' + DC.ui.highlightJSON(pretty) + "</pre>"
    );
  }

  DC.pages.audit = {
    title: "审计",
    subtitle: "每个扫描、计划与删除动作都有 JSONL 记录",
    actions: function () {
      return (
        '<button class="btn btn--secondary" data-act="folder">' + icon("folder") + "日志目录</button>" +
        '<button class="btn btn--secondary" data-act="refresh">' + icon("refresh") + "刷新</button>"
      );
    },
    render: function (root, actions) {
      const query = queryState();
      const audit = DC.state.audit;
      root.classList.add("is-flush");
      root.innerHTML =
        '<div class="audit-layout"><div class="audit-main"><div class="audit-filters">' +
        '<input class="input" id="q-needle" placeholder="搜索路径 / 目录 / 动作" value="' + fmt.esc(query.needle) + '" style="width:220px">' +
        '<select class="input" id="q-dir" style="width:140px"><option value="">全部目录</option>' +
        (audit.dirs || [])
          .map(function (name) {
            return '<option value="' + fmt.esc(name) + '"' + (query.directory === name ? " selected" : "") + ">" + fmt.esc(name) + "</option>";
          })
          .join("") +
        "</select>" +
        '<select class="input" id="q-action" style="width:120px"><option value="">全部动作</option>' +
        (audit.actions || [])
          .map(function (name) {
            return '<option value="' + fmt.esc(name) + '"' + (query.action === name ? " selected" : "") + ">" + fmt.esc(name) + "</option>";
          })
          .join("") +
        "</select>" +
        '<input class="input" type="datetime-local" id="q-from" value="' + fmt.esc(query.from) + '" style="width:190px">' +
        '<input class="input" type="datetime-local" id="q-to" value="' + fmt.esc(query.to) + '" style="width:190px">' +
        '<span class="spacer"></span><span class="input-hint">' + (audit.total || 0) + " 条</span>" +
        "</div>" +
        '<div class="table-wrap" id="audit-table">' + tableHTML(audit) + "</div></div>" +
        '<aside class="audit-detail" id="audit-detail">' + detailHTML(audit.selected) + "</aside></div>";

      actions.querySelector('[data-act="refresh"]').onclick = function () {
        refresh(root);
      };
      actions.querySelector('[data-act="folder"]').onclick = function () {
        DC.api.openAuditFolder().catch(function (error) {
          DC.ui.toast(String(error), "error");
        });
      };

      let timer = null;
      function schedule(reset) {
        clearTimeout(timer);
        timer = setTimeout(function () {
          refresh(root);
        }, 220);
      }
      root.querySelector("#q-needle").addEventListener("input", function (event) {
        query.needle = event.target.value;
        schedule();
      });
      ["q-dir", "q-action", "q-from", "q-to"].forEach(function (id) {
        const element = root.querySelector("#" + id);
        element.addEventListener("change", function () {
          query.directory = root.querySelector("#q-dir").value;
          query.action = root.querySelector("#q-action").value;
          query.from = root.querySelector("#q-from").value;
          query.to = root.querySelector("#q-to").value;
          schedule();
        });
      });

      bindTable(root);
      if (!DC.state.audit.loaded) {
        DC.state.audit.loaded = true;
        refresh(root);
      }
    },
  };

  function tableHTML(audit) {
    if (!audit.rows || !audit.rows.length) {
      return '<div class="audit-empty">' + icon("list") + "<div>没有匹配的审计记录</div></div>";
    }
    const rows = audit.rows
      .map(function (row, index) {
        const active = audit.selected && audit.selected.source === row.source && audit.selected.line === row.line;
        let size = "";
        try {
          const payload = JSON.parse(row.raw);
          if (payload.file) size = fmt.fmtBytes(payload.file.size);
          else if (payload.planned_bytes) size = fmt.fmtBytes(payload.planned_bytes);
          else if (payload.current_bytes) size = fmt.fmtBytes(payload.current_bytes);
        } catch (error) {
          /* ignore */
        }
        return (
          '<tr data-index="' + index + '" class="' + (active ? "is-active" : "") + '">' +
          '<td class="mono">' + fmt.clock(row.time) + "</td>" +
          "<td>" + fmt.esc(row.directory) + "</td>" +
          '<td><span class="pill ' + (row.action === "delete" ? "pill--warn" : row.action === "summary" ? "pill--accent" : "") + '">' + fmt.esc(row.action) + "</span></td>" +
          "<td>" + (row.dryRun ? "预演" : "真实") + "</td>" +
          '<td class="num mono">' + size + "</td></tr>"
        );
      })
      .join("");
    return (
      '<table class="data"><thead><tr><th style="width:120px">时间</th><th>目录</th><th style="width:110px">动作</th><th style="width:80px">模式</th><th style="width:100px;text-align:right">容量</th></tr></thead><tbody>' +
      rows +
      "</tbody></table>"
    );
  }

  function bindTable(root) {
    root.querySelectorAll("#audit-table tbody tr").forEach(function (tr) {
      tr.onclick = function () {
        const index = Number(tr.dataset.index);
        DC.state.audit.selected = DC.state.audit.rows[index];
        tr.parentElement.querySelectorAll("tr").forEach(function (node) {
          node.classList.toggle("is-active", node === tr);
        });
        const detail = root.querySelector("#audit-detail");
        detail.innerHTML = detailHTML(DC.state.audit.selected);
        bindDetail(detail);
      };
    });
    bindDetail(root.querySelector("#audit-detail"));
  }

  function bindDetail(detail) {
    if (!detail) return;
    const copy = detail.querySelector('[data-act="copy"]');
    if (copy) {
      copy.onclick = function () {
        const text = DC.state.audit.selected ? DC.state.audit.selected.raw : "";
        if (!text) return;
        if (navigator.clipboard && navigator.clipboard.writeText) {
          navigator.clipboard.writeText(text).then(function () {
            DC.ui.toast("已复制", "success");
          });
        } else if (window.runtime && window.runtime.ClipboardSetText) {
          window.runtime.ClipboardSetText(text);
          DC.ui.toast("已复制", "success");
        }
      };
    }
  }

  async function refresh(root) {
    try {
      await load(true);
      const table = root.querySelector("#audit-table");
      if (table) {
        table.innerHTML = tableHTML(DC.state.audit);
        bindTable(root);
      }
      const detail = root.querySelector("#audit-detail");
      if (detail) {
        detail.innerHTML = detailHTML(DC.state.audit.selected);
        bindDetail(detail);
      }
      const count = root.querySelector(".audit-filters .input-hint");
      if (count) count.textContent = (DC.state.audit.total || 0) + " 条";
    } catch (error) {
      DC.ui.toast(String(error), "error");
    }
  }
})();
