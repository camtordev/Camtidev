// Loading page of a Bunji session: polls the status of the session and reloads the page once the
// session is ready (CA-REP-01.2, CA-REP-05.1). Hand written; not part of the widget bundle.
(function () {
  "use strict";
  var me = document.currentScript;
  var statusURL = me.src.replace(/session\.js(\?.*)?$/, "session/status");
  var label = document.getElementById("bunji-status");
  function poll() {
    fetch(statusURL, { credentials: "same-origin", cache: "no-store" })
      .then(function (r) { return r.json(); })
      .then(function (s) {
        label.textContent = s.message;
        label.setAttribute("data-state", s.state);
        if (s.state === "ready") {
          window.location.reload();
          return;
        }
        if (s.state !== "failed") {
          setTimeout(poll, 1000);
        }
      })
      .catch(function () { setTimeout(poll, 2000); });
  }
  setTimeout(poll, 500);
})();
