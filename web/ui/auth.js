"use strict";

document.querySelectorAll(".eye").forEach((eye) => {
  const pw = eye.parentElement.querySelector("input");
  eye.addEventListener("click", () => {
    const show = pw.type === "password";
    pw.type = show ? "text" : "password";
    eye.setAttribute("aria-pressed", show);
    eye.setAttribute("aria-label", show ? "Ẩn mật khẩu" : "Hiện mật khẩu");
    pw.focus();
  });
});

// Setup: the two tabs.
document.querySelectorAll('[role="tab"]').forEach((tab) => {
  tab.addEventListener("click", () => {
    document.querySelectorAll('[role="tab"]').forEach((t) => {
      const on = t === tab;
      t.setAttribute("aria-selected", on);
      document.getElementById(t.getAttribute("aria-controls")).hidden = !on;
    });
  });
});

// A member node: find the control and log in there.
const status = document.getElementById("remote-status");
if (status) {
  const urls = JSON.parse(status.dataset.urls || "[]");
  const next = status.dataset.next || "/";
  const go = (base) => {
    location.href = base.replace(/\/$/, "") + "/login?to=" + encodeURIComponent(location.origin) + "&next=" + encodeURIComponent(next);
  };
  SyncemPaths.measure(urls.map((url) => ({ url })), "").then((live) => {
    if (live.length) {
      go(live[0].url);
      return;
    }
    status.textContent = urls.length
      ? "Chưa kết nối được tới máy điều khiển. Thử một trong các địa chỉ sau:"
      : "Máy này chưa nhận được thông tin từ máy điều khiển. Đợi vài giây rồi tải lại trang nhé.";
    const list = document.getElementById("remote-routes");
    for (const u of urls) {
      const li = document.createElement("li");
      const a = document.createElement("a");
      a.href = u.replace(/\/$/, "") + "/login?to=" + encodeURIComponent(location.origin) + "&next=" + encodeURIComponent(next);
      a.textContent = u;
      li.append(a);
      list.append(li);
    }
    list.hidden = !urls.length;
  });
}
