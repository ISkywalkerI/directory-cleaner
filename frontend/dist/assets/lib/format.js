(function () {
  const DC = (window.DC = window.DC || {});
  DC.pages = DC.pages || {};
  const KB = 1024;
  const MB = KB * 1024;
  const GB = MB * 1024;
  const TB = GB * 1024;

  function esc(value) {
    return String(value === undefined || value === null ? "" : value)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function trim(value) {
    return String(value).replace(/\.0+$/, "").replace(/(\.\d)0$/, "$1");
  }

  function fmtBytes(bytes) {
    const n = Number(bytes) || 0;
    if (n <= 0) return "0 B";
    const units = [
      [TB, "TB"],
      [GB, "GB"],
      [MB, "MB"],
      [KB, "KB"],
    ];
    for (const [size, name] of units) {
      if (n >= size) {
        const value = n / size;
        return trim(value >= 10 ? value.toFixed(1) : value.toFixed(2)) + " " + name;
      }
    }
    return Math.round(n) + " B";
  }

  function fmtBytesCompact(bytes) {
    return fmtBytes(bytes).replace(" ", "");
  }

  function fmtDur(ms) {
    const value = Number(ms) || 0;
    if (value <= 0) return "0 秒";
    if (value < 1000) return Math.round(value) + " 毫秒";
    const seconds = value / 1000;
    if (seconds < 60) return trim(seconds.toFixed(1)) + " 秒";
    const minutes = seconds / 60;
    if (minutes < 60) return trim(minutes.toFixed(minutes < 10 ? 1 : 0)) + " 分钟";
    const hours = Math.floor(minutes / 60);
    const rest = Math.round(minutes % 60);
    if (hours < 24) return rest ? hours + " 小时 " + rest + " 分" : hours + " 小时";
    const days = Math.floor(hours / 24);
    const restHours = hours % 24;
    return restHours ? days + " 天 " + restHours + " 小时" : days + " 天";
  }

  function durInput(ms) {
    const value = Number(ms) || 0;
    if (value === 0) return "0s";
    if (value % 3600000 === 0) return value / 3600000 + "h";
    if (value % 60000 === 0) return value / 60000 + "m";
    if (value % 1000 === 0) return value / 1000 + "s";
    return value + "ms";
  }

  // splitDuration turns a millisecond value into a number/unit pair that the
  // duration picker can display. Unit is one of s, m, h.
  function splitDuration(ms) {
    const value = Math.max(0, Number(ms) || 0);
    if (value > 0 && value % 3600000 === 0) return { amount: String(value / 3600000), unit: "h" };
    if (value > 0 && value % 60000 === 0) return { amount: String(value / 60000), unit: "m" };
    return { amount: String(Number((value / 1000).toFixed(3))), unit: "s" };
  }

  // splitBytes turns a byte count into a number/unit pair for the capacity
  // picker. Unit is one of MB, GB, TB.
  function splitBytes(bytes) {
    const value = Math.max(0, Number(bytes) || 0);
    if (value >= TB) return { amount: compactNumber(value / TB), unit: "TB" };
    if (value >= GB) return { amount: compactNumber(value / GB), unit: "GB" };
    return { amount: compactNumber(value / MB), unit: "MB" };
  }

  function compactNumber(number) {
    return String(Number(Number(number).toFixed(3)));
  }

  function parseBytes(text) {
    const raw = String(text || "").trim().toUpperCase();
    if (!raw) return null;
    const match = raw.match(/^([0-9]+(?:\.[0-9]+)?)\s*(TB|GB|MB|KB|B)?$/);
    if (!match) return null;
    const factor = { TB, GB, MB, KB, B: 1 }[match[2] || "B"];
    return Math.round(parseFloat(match[1]) * factor);
  }

  function parseDurationMS(text) {
    const raw = String(text || "").trim();
    if (!raw) return null;
    if (raw === "0") return 0;
    const pattern = /([0-9]+(?:\.[0-9]+)?)(ns|us|µs|ms|s|m|h)/g;
    const factors = { ns: 1e-6, us: 1e-3, "µs": 1e-3, ms: 1, s: 1000, m: 60000, h: 3600000 };
    let total = 0;
    let consumed = 0;
    let match;
    while ((match = pattern.exec(raw))) {
      total += parseFloat(match[1]) * factors[match[2]];
      consumed += match[0].length;
    }
    if (consumed !== raw.length) return null;
    return Math.round(total);
  }

  function timeAgo(iso) {
    if (!iso) return "尚未扫描";
    const then = new Date(iso).getTime();
    if (!then) return "尚未扫描";
    const diff = Date.now() - then;
    if (diff < 0) return "刚刚";
    if (diff < 60000) return "刚刚";
    if (diff < 3600000) return Math.floor(diff / 60000) + " 分钟前";
    if (diff < 86400000) return Math.floor(diff / 3600000) + " 小时前";
    return Math.floor(diff / 86400000) + " 天前";
  }

  function clock(iso) {
    const date = iso ? new Date(iso) : new Date();
    if (Number.isNaN(date.getTime())) return "--:--:--";
    return date.toLocaleTimeString("zh-CN", { hour12: false });
  }

  function dateTime(iso) {
    if (!iso) return "—";
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return "—";
    return date.toLocaleString("zh-CN", { hour12: false });
  }

  function percent(used, trigger) {
    if (!trigger || trigger <= 0) return 0;
    return Math.max(0, Math.min(100, (used / trigger) * 100));
  }

  function firstFailure(list) {
    if (!list || !list.length) return "";
    return list[0];
  }

  DC.fmt = {
    esc,
    fmtBytes,
    fmtBytesCompact,
    fmtDur,
    durInput,
    splitDuration,
    splitBytes,
    parseBytes,
    parseDurationMS,
    timeAgo,
    clock,
    dateTime,
    percent,
    firstFailure,
  };
})();
