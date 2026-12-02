(function () {
  const DC = (window.DC = window.DC || {});
  const app = window.go && window.go.main && window.go.main.App;

  DC.isDesktop = Boolean(app);

  const methods = [
    "Bootstrap",
    "LoadConfig",
    "SaveConfig",
    "ReloadConfig",
    "OpenConfig",
    "CreateConfig",
    "PickDirectory",
    "PickConfigFile",
    "OpenConfigFolder",
    "OpenAuditFolder",
    "ResolvedPaths",
    "RunState",
    "StartRun",
    "StopRun",
    "ScanOnce",
    "Measure",
    "RecentEvents",
    "QueryAudit",
    "AuditDir",
    "ServiceInfo",
    "ServiceStatus",
    "ServiceAction",
    "IsElevated",
    "SetTheme",
    "CompleteWindowSetup",
    "SaveUIState",
    "Minimise",
    "ToggleMaximise",
    "Close",
    "IsMaximised",
  ];

  function camel(name) {
    return name.charAt(0).toLowerCase() + name.slice(1);
  }

  const api = {};
  methods.forEach(function (name) {
    const key = camel(name);
    if (app) {
      api[key] = function () {
        return app[name].apply(app, arguments);
      };
    } else {
      api[key] = function () {
        const mock = DC.mock || {};
        if (typeof mock[key] === "function") {
          return Promise.resolve(mock[key].apply(mock, arguments));
        }
        return Promise.resolve(null);
      };
    }
  });

  api.onEvent = function (handler) {
    if (app && window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn("engine:event", handler);
      return function () {
        if (window.runtime.EventsOff) window.runtime.EventsOff("engine:event");
      };
    }
    if (DC.mock) return DC.mock.subscribe(handler);
    return function () {};
  };

  api.onWindowMaximise = function (handler) {
    if (window.runtime && window.runtime.EventsOn) {
      window.runtime.EventsOn("window:maximised", handler);
    }
  };

  DC.api = api;
})();
