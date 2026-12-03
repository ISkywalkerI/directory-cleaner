(function () {
  const DC = (window.DC = window.DC || {});
  const esc = DC.fmt.esc;

  const paths = {
    gauge: '<path d="M4 18a8 8 0 1 1 16 0"/><path d="M12 18l4.4-5.6"/><circle cx="12" cy="18" r="1.4"/>',
    folder:
      '<path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2h7.5A2.5 2.5 0 0 1 21 9.5v7A2.5 2.5 0 0 1 18.5 19h-13A2.5 2.5 0 0 1 3 16.5z"/>',
    sliders: '<path d="M4 7h9M17 7h3M4 17h4M12 17h8"/><circle cx="15" cy="7" r="2"/><circle cx="10" cy="17" r="2"/>',
    play: '<path d="M8.5 5.8v12.4l10-6.2z"/>',
    list: '<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r="1.2"/><circle cx="4.5" cy="12" r="1.2"/><circle cx="4.5" cy="18" r="1.2"/>',
    gear: '<circle cx="12" cy="12" r="3.2"/><path d="M12 3.5v2M12 18.5v2M4.6 7.8l1.7 1M17.7 15.2l1.7 1M4.6 16.2l1.7-1M17.7 8.8l1.7-1"/>',
    info: '<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5.5M12 7.8v.6"/>',
    plus: '<path d="M12 5v14M5 12h14"/>',
    trash:
      '<path d="M4.5 7h15M9 7V5.5A1.5 1.5 0 0 1 10.5 4h3A1.5 1.5 0 0 1 15 5.5V7M6.5 7l.8 11.2A2 2 0 0 0 9.3 20h5.4a2 2 0 0 0 2-1.8L17.5 7"/>',
    refresh: '<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.8 5.6v4.2h-4.2"/>',
    warning: '<path d="M12 4.5l8 14H4z"/><path d="M12 10v4M12 16.6v.4"/>',
    check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
    x: '<path d="M6 6l12 12M18 6L6 18"/>',
    minus: '<path d="M5 12h14"/>',
    square: '<rect x="6" y="6" width="12" height="12" rx="1.5"/>',
    power: '<path d="M12 4v7"/><path d="M7.5 7a6.5 6.5 0 1 0 9 0"/>',
    copy: '<rect x="9" y="9" width="10" height="10" rx="2"/><path d="M6 15H5.5A1.5 1.5 0 0 1 4 13.5v-8A1.5 1.5 0 0 1 5.5 4h8A1.5 1.5 0 0 1 15 5.5V6"/>',
    external: '<path d="M14 4h6v6M20 4l-8 8"/><path d="M18 14v4.5A1.5 1.5 0 0 1 16.5 20h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10"/>',
    shield: '<path d="M12 3.5l7 2.7v5.3c0 4.2-2.9 7.6-7 9-4.1-1.4-7-4.8-7-9V6.2z"/>',
    search: '<circle cx="11" cy="11" r="6"/><path d="M15.5 15.5L20 20"/>',
    drive: '<rect x="3.5" y="6" width="17" height="12" rx="2.5"/><path d="M3.5 13h17"/><circle cx="7" cy="15.4" r=".9"/><circle cx="10" cy="15.4" r=".9"/>',
    clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.8V12l3 2"/>',
    layers: '<path d="M12 3.8l8 4.2-8 4.2-8-4.2z"/><path d="M4 12.4l8 4.2 8-4.2"/><path d="M4 16.6l8 4.2 8-4.2"/>',
    sparkle: '<path d="M12 4l1.6 4.6L18 10l-4.4 1.4L12 16l-1.6-4.6L6 10l4.4-1.4z"/>',
  };

  function icon(name, extra) {
    const body = paths[name] || paths.info;
    return (
      '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" ' +
      'stroke-linecap="round" stroke-linejoin="round" ' +
      (extra || "") +
      ">" +
      body +
      "</svg>"
    );
  }

  function durationField(options) {
    const path = options.path;
    const hasValue = options.value !== "" && options.value !== null && options.value !== undefined;
    const parsed = hasValue ? DC.fmt.parseDurationMS(options.value) : null;
    const inherited = Number(options.inheritedMs) || 0;
    const parts = DC.fmt.splitDuration(parsed === null ? inherited : parsed);
    const amount = parsed === null ? "" : parts.amount;
    const hint = parsed === null ? "继承默认 · " + DC.fmt.fmtDur(inherited) : "= " + DC.fmt.fmtDur(parsed);
    return (
      '<span class="duration" data-duration-path="' + esc(path) + '" data-duration-min="' + (options.min || 0) +
      '" data-duration-inherited="' + inherited + '">' +
      '<input class="input duration__amount" data-duration-amount type="text" inputmode="decimal" spellcheck="false" ' +
      'aria-label="数值" value="' + esc(amount) + '" placeholder="' + esc(parsed === null ? parts.amount : "") + '">' +
      '<select class="duration__unit" data-duration-unit aria-label="单位">' +
      '<option value="s"' + (parts.unit === "s" ? " selected" : "") + ">秒</option>" +
      '<option value="m"' + (parts.unit === "m" ? " selected" : "") + ">分钟</option>" +
      '<option value="h"' + (parts.unit === "h" ? " selected" : "") + ">小时</option>" +
      "</select>" +
      '<span class="input-hint" data-duration-hint>' + esc(hint) + "</span>" +
      "</span>"
    );
  }

  function sizeUnitOptions(selected) {
    return ["MB", "GB", "TB"]
      .map(function (unit) {
        return '<option value="' + unit + '"' + (unit === selected ? " selected" : "") + ">" + unit + "</option>";
      })
      .join("");
  }

  function sizeField(options) {
    const parsed =
      options.value === "" || options.value === null || options.value === undefined
        ? null
        : DC.fmt.parseBytes(options.value);
    const parts = DC.fmt.splitBytes(parsed === null ? 0 : parsed);
    const amount = parsed === null ? "" : parts.amount;
    const suffix = options.hint || "";
    const hint = (parsed === null ? "未填写" : "当前 " + DC.fmt.fmtBytes(parsed)) + suffix;
    return (
      '<span class="size" data-size-path="' + esc(options.path) + '" data-size-min="' + (options.min || 0) +
      '" data-size-suffix="' + esc(suffix) + '">' +
      '<input class="input size__amount" data-size-amount type="text" inputmode="decimal" spellcheck="false" ' +
      'aria-label="数值" value="' + esc(amount) + '" placeholder="' + esc(parsed === null ? parts.amount : "") + '">' +
      '<select class="size__unit" data-size-unit aria-label="单位">' + sizeUnitOptions(parts.unit) + "</select>" +
      '<span class="input-hint" data-size-hint>' + esc(hint) + "</span>" +
      "</span>"
    );
  }

  function toast(message, kind, duration) {
    const root = document.getElementById("toasts");
    if (!root) return;
    const node = document.createElement("div");
    node.className = "toast" + (kind ? " toast--" + kind : "");
    node.innerHTML =
      (kind === "error" ? icon("warning") : kind === "success" ? icon("check") : "") +
      "<span>" +
      esc(message) +
      "</span>";
    root.appendChild(node);
    setTimeout(function () {
      node.style.transition = "opacity 200ms ease, transform 200ms ease";
      node.style.opacity = "0";
      node.style.transform = "translateY(6px)";
      setTimeout(function () {
        node.remove();
      }, 220);
    }, duration || 2800);
  }

  function closeModal() {
    const root = document.getElementById("modal-root");
    if (root) root.innerHTML = "";
  }

  function shell(inner) {
    const root = document.getElementById("modal-root");
    root.innerHTML = '<div class="modal-backdrop">' + inner + "</div>";
    const backdrop = root.firstElementChild;
    backdrop.addEventListener("mousedown", function (event) {
      if (event.target === backdrop) closeModal();
    });
    return backdrop.querySelector(".modal");
  }

  function confirmDialog(options) {
    return new Promise(function (resolve) {
      const dialog = shell(
        '<div class="modal" role="dialog" aria-modal="true">' +
          '<div class="modal__head">' +
          (options.danger ? '<div class="modal__icon">' + icon("warning") + "</div>" : "") +
          "<h2>" +
          esc(options.title) +
          "</h2></div>" +
          '<div class="modal__body">' +
          (options.body || "") +
          "</div>" +
          '<div class="modal__foot">' +
          '<button class="btn btn--secondary" data-act="cancel">' +
          esc(options.cancelText || "取消") +
          "</button>" +
          '<button class="btn ' +
          (options.danger ? "btn--solid-danger" : "btn--primary") +
          '" data-act="ok">' +
          esc(options.confirmText || "确定") +
          "</button></div></div>"
      );
      dialog.querySelector('[data-act="cancel"]').onclick = function () {
        closeModal();
        resolve(false);
      };
      dialog.querySelector('[data-act="ok"]').onclick = function () {
        closeModal();
        resolve(true);
      };
      dialog.querySelector('[data-act="ok"]').focus();
    });
  }

  function formDialog(options) {
    return new Promise(function (resolve) {
      const fields = options.fields || [];
      const body = fields
        .map(function (field) {
          const size = field.size ? DC.fmt.splitBytes(DC.fmt.parseBytes(field.value || "") || 0) : null;
          const value = size ? size.amount : field.value || "";
          const input =
            '<input class="input ' +
            (field.mono ? "input--mono" : "") +
            '" id="f-' +
            esc(field.key) +
            '" data-key="' +
            esc(field.key) +
            '"' +
            (field.size ? ' data-size="1"' : "") +
            ' value="' +
            esc(value) +
            '" placeholder="' +
            esc(field.size ? "" : field.placeholder || "") +
            '">';
          let control = input;
          if (field.browse) {
            control =
              '<div class="row">' + input +
              '<button type="button" class="btn btn--secondary btn--sm" data-browse="' +
              esc(field.key) + '">浏览…</button></div>';
          } else if (field.size) {
            control =
              '<div class="row">' + input +
              '<select class="size__unit" data-size-unit-for="' + esc(field.key) + '" aria-label="单位">' +
              sizeUnitOptions(size.unit) + "</select></div>";
          }
          return (
            '<div class="modal__field"><label for="f-' +
            esc(field.key) +
            '">' +
            esc(field.label) +
            "</label>" +
            control +
            (field.hint ? '<span class="input-hint">' + esc(field.hint) + "</span>" : "") +
            "</div>"
          );
        })
        .join("");
      const dialog = shell(
        '<div class="modal" role="dialog" aria-modal="true">' +
          '<div class="modal__head"><h2>' +
          esc(options.title) +
          "</h2></div>" +
          '<div class="modal__body">' +
          (options.body || "") +
          body +
          "</div>" +
          '<div class="modal__foot">' +
          '<button class="btn btn--secondary" data-act="cancel">取消</button>' +
          '<button class="btn btn--primary" data-act="ok">' +
          esc(options.confirmText || "确认") +
          "</button></div></div>"
      );
      const submit = function () {
        const values = {};
        dialog.querySelectorAll("input[data-key]").forEach(function (input) {
          let value = input.value.trim();
          if (input.dataset.size) {
            const unit = dialog.querySelector('[data-size-unit-for="' + input.dataset.key + '"]');
            if (unit && value !== "") value += unit.value;
          }
          values[input.dataset.key] = value;
        });
        closeModal();
        resolve(values);
      };
      dialog.querySelector('[data-act="cancel"]').onclick = function () {
        closeModal();
        resolve(null);
      };
      dialog.querySelector('[data-act="ok"]').onclick = submit;
      dialog.querySelectorAll("[data-browse]").forEach(function (button) {
        button.onclick = async function () {
          const input = dialog.querySelector('input[data-key="' + button.dataset.browse + '"]');
          if (!input) return;
          try {
            const picked = await DC.api.pickDirectory(input.value.trim());
            if (picked) {
              input.value = picked;
              input.focus();
            }
          } catch (error) {
            DC.ui.toast(String(error), "error");
          }
        };
      });
      dialog.querySelectorAll("input").forEach(function (input) {
        input.addEventListener("keydown", function (event) {
          if (event.key === "Enter") submit();
        });
      });
      const first = dialog.querySelector("input");
      if (first) first.focus();
    });
  }

  function highlightJSON(text) {
    return esc(text)
      .replace(/&quot;([^&]*?)&quot;(\s*:)/g, '<span class="k">&quot;$1&quot;</span>$2')
      .replace(/:\s*&quot;([^&]*?)&quot;/g, ': <span class="s">&quot;$1&quot;</span>')
      .replace(/:\s*(-?\d+(?:\.\d+)?)/g, ': <span class="n">$1</span>')
      .replace(/:\s*(true|false|null)/g, ': <span class="b">$1</span>');
  }

  document.addEventListener("keydown", function (event) {
    if (event.key === "Escape") closeModal();
  });

  DC.ui = {
    icon: icon,
    duration: durationField,
    size: sizeField,
    toast: toast,
    confirm: confirmDialog,
    form: formDialog,
    highlightJSON: highlightJSON,
    closeModal: closeModal,
  };
})();
