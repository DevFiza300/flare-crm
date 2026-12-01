(() => {
  const feed = document.getElementById("live-feed");
  if (!feed) return;

  const org = feed.dataset.org;
  const es = new EventSource(`/app/${org}/events`);

  const add = (ev) => {
    const row = document.createElement("div");
    const sev = ev.severity === "critical" ? "critical" : ev.severity === "warn" ? "warn" : "";
    row.className = `live-item ${sev}`;
    const when = ev.at ? new Date(ev.at).toLocaleTimeString() : "";
    row.innerHTML = `<span class="dot"></span><div><strong>${escapeHtml(ev.title || ev.type)}</strong>
      <div class="muted">${escapeHtml(ev.detail || "")} · ${when}</div></div>`;
    feed.prepend(row);
    while (feed.children.length > 40) feed.removeChild(feed.lastChild);
  };

  es.onmessage = (msg) => {
    try {
      const ev = JSON.parse(msg.data);
      if (feed.querySelector(".muted") && feed.children.length === 1) feed.innerHTML = "";
      add(ev);
    } catch (_) {}
  };
  es.onerror = () => {
    /* browser auto-reconnects */
  };

  function escapeHtml(s) {
    return String(s)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }
})();
