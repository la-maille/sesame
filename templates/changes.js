const invites = document.querySelector("#invites");
const bar = document.querySelector(".changes");
const review = bar.querySelector(".review");
const list = bar.querySelector("ul");
const message = bar.querySelector("[role=alert]");
const apply = bar.querySelector(".apply");
const pending = new Set();
let saving = false;

// Undoing a revoke or deletion restores any edits and IP changes it superseded.
function edits() {
  return [...pending].filter(button =>
    !button.matches(".ip-revoke, .edit") || !button.closest(".entry").dataset.plan
  );
}

function changesFor(form) {
  const fields = {};
  for (const input of form.querySelectorAll("input")) {
    const key = input.name.slice("edit-".length);
    const value = input.value.trim();
    if (key === "window" && Number(value) === Number(input.defaultValue)) continue;
    if (value !== input.defaultValue) fields[key] = value;
  }
  return fields;
}

function enableEditing() {
  for (const button of invites.querySelectorAll(".value")) button.disabled = false;
}

function showEditor(entry, field) {
  expand(false);
  const form = entry.querySelector(".editor");
  if (!form.classList.contains("editing")) {
    for (const input of form.querySelectorAll("input")) {
      input.dataset.before = input.checkValidity() ? input.value : input.defaultValue;
    }
  }
  form.classList.add("editing");
  const input = (field || form).querySelector("input");
  input.focus();
  if (input.type !== "datetime-local") input.select();
  form.scrollIntoView({block: "nearest"});
}

function resetEditor(entry) {
  const form = entry.querySelector(".editor");
  form.reset();
  for (const input of form.querySelectorAll("input")) input.setCustomValidity("");
  form.classList.remove("editing");
}

function hoursLabel(hours) {
  if (!hours) return "—";
  return hours + (Number(hours) === 1 ? " hour" : " hours");
}

function previewFields(entry, fields) {
  const form = entry.querySelector(".editor");
  const plan = entry.dataset.plan;
  const name = fields.name ?? form.elements["edit-name"].defaultValue;
  const date = fields.expires ?? form.elements["edit-expires"].defaultValue;
  const duration = entry.querySelector(".window");
  const newExpiry = fields.expires && form.elements["edit-expires"].validity.valid;
  const renew = entry.dataset.status === "expired" && !!newExpiry;
  const status = entry.querySelector(".row .status");
  status.classList.toggle("renew", renew);
  status.textContent = plan === "delete" ? "Will delete" : plan === "revoke" ? "Will revoke"
    : renew ? "Will renew" : entry.dataset.status;
  const labelName = name || form.elements["edit-name"].defaultValue;
  entry.querySelector(".more").setAttribute("aria-label", "Actions for " + labelName);
  entry.querySelector("summary").setAttribute("aria-label", "IP addresses for " + labelName);
  for (const button of entry.querySelectorAll(".ip-revoke")) {
    const card = button.closest(".ip");
    const closing = card.classList.contains("pending");
    button.setAttribute("aria-label", (closing ? "Undo revocation of " : "Revoke ") + card.querySelector("code").textContent + " for " + labelName);
  }
  for (const [cell, key, value] of [
    [entry.querySelector("strong"), "name", name],
    [entry.querySelector(".expires"), "expires", date.replace("T", " ")],
    [duration, "window", "window" in fields ? hoursLabel(fields.window) : duration.dataset.original]
  ]) {
    cell.classList.toggle("changed", key in fields);
    cell.lastChild.textContent = value || "—";
  }
  for (const end of entry.querySelectorAll(".ip-time time")) {
    end.dataset.original ??= end.dateTime;
    const capped = newExpiry && date < end.dataset.original && !end.closest(".ip.pending");
    end.classList.toggle("changed", !!capped);
    const until = capped ? date : end.dataset.original;
    if (end.dateTime === until) continue;
    end.dateTime = until;
    // Both dates use server wall time, independent of the browser's time zone.
    const [day, clock] = end.dateTime.split("T");
    end.textContent = new Date(day).toLocaleDateString("en-GB", {
      day: "numeric", month: "short", timeZone: "UTC"
    }) + " " + clock;
  }
}

function preview(entry) {
  const plan = entry.dataset.plan;
  entry.querySelector(".more").hidden = !!plan;
  entry.querySelector(".row-undo").hidden = !plan;
  const form = entry.querySelector(".editor");
  if (plan) form.classList.remove("editing");
  for (const button of form.querySelectorAll(".value")) button.disabled = !!plan;

  let open = 0;
  for (const button of entry.querySelectorAll(".ip-revoke")) {
    const card = button.closest(".ip");
    const closing = !!plan || pending.has(button);
    if (!closing) open++;
    card.classList.toggle("pending", closing);
    card.querySelector(".status span").textContent = closing ? "Will close" : "Open";
    button.title = closing ? "Undo IP revocation" : "Revoke IP";
  }
  const count = entry.querySelector(".ips");
  count.firstChild.textContent = open;
  count.querySelector(".context").textContent = open === 1 ? " open IP" : " open IPs";
  previewFields(entry, plan ? {} : changesFor(form));
}

function syncEditor(form, scrollTarget) {
  const entry = form.closest(".entry");
  const fields = changesFor(form);
  const name = form.elements["edit-name"];
  const date = form.elements["edit-expires"];
  name.setCustomValidity(name.value.trim() ? "" : "Enter a name.");
  date.setCustomValidity(fields.expires && fields.expires <= date.dataset.now ? "Choose a future expiry." : "");
  const button = entry.querySelector(".edit");
  if (Object.keys(fields).length) pending.add(button);
  else pending.delete(button);
  previewFields(entry, fields);
  const firstChange = bar.hidden && pending.size;
  renderBar();
  if (firstChange && scrollTarget) scrollTarget.scrollIntoView({block: "nearest"});
}

invites.addEventListener("input", event => {
  const form = event.target.closest(".editor");
  if (!form) return;
  syncEditor(form, event.target);
});

// Leaving a row only changes its presentation. Apply is the sole save action.
function leaveRow(event) {
  const form = invites.querySelector(".editing");
  if (form && !form.contains(event.target)) form.classList.remove("editing");
}
document.addEventListener("keyup", event => {
  if (event.key === "Tab") leaveRow(event);
});
document.addEventListener("click", leaveRow, true);

invites.addEventListener("keydown", event => {
  const form = event.target.closest(".editing");
  if (!form || event.isComposing || !["Enter", "Escape"].includes(event.key)) return;
  event.preventDefault();
  if (event.key === "Enter" && !form.reportValidity()) return;
  if (event.key === "Escape" && event.target.matches("input")) {
    event.target.value = event.target.dataset.before ?? event.target.defaultValue;
    syncEditor(form, null);
  }
  form.classList.remove("editing");
  event.target.closest(".field").querySelector(".value").focus();
});

invites.addEventListener("submit", event => {
  if (event.target.matches(".editor")) event.preventDefault();
});

function warn(event) {
  event.preventDefault();
  event.returnValue = true;
}

function expand(show) {
  list.hidden = !show;
  review.setAttribute("aria-expanded", String(show));
}

function renderBar() {
  const changes = edits();
  message.textContent = "";
  list.replaceChildren();
  bar.hidden = !changes.length;
  if (bar.hidden) {
    expand(false);
    window.removeEventListener("beforeunload", warn);
    return;
  }
  window.addEventListener("beforeunload", warn);
  const label = changes.length === 1
    ? "1 pending change" : changes.length + " pending changes";
  const count = review.querySelector("span");
  if (count.textContent !== label) count.textContent = label;
  for (const button of changes) {
    const entry = button.closest(".entry");
    const name = entry.querySelector("strong").textContent;
    const card = button.closest(".ip");
    const item = document.createElement("li");
    if (button.matches(".edit")) {
      const form = entry.querySelector(".editor");
      const fields = changesFor(form);
      const parts = ["Edit " + form.elements["edit-name"].defaultValue];
      if ("name" in fields) parts.push("Rename to " + (fields.name || "—"));
      if ("expires" in fields) {
        const label = entry.querySelector(".renew") ? "Renew until " : "Expires ";
        parts.push(label + (fields.expires.replace("T", " ") || "—"));
      }
      if ("window" in fields) parts.push(hoursLabel(fields.window) + " from next tap");
      item.textContent = parts.join(" · ");
    } else {
      item.textContent = card ? "Revoke " + card.querySelector("code").textContent + " for " + name
        : entry.dataset.plan === "delete" ? "Delete invite for " + name
        : "Disable the link and close all IPs for " + name;
    }
    const undo = document.createElement("button");
    undo.textContent = "Undo";
    undo.setAttribute("aria-label", "Undo: " + item.textContent);
    undo.onclick = () => {
      toggle(button);
      if (!bar.hidden) review.focus();
      else entry.querySelector("summary").focus();
    };
    item.append(undo);
    list.append(item);
  }
}

function toggle(button) {
  const entry = button.closest(".entry");
  if (pending.has(button)) pending.delete(button);
  else pending.add(button);
  if (button.matches(".edit")) resetEditor(entry);
  else if (!button.matches(".ip-revoke")) {
    if (pending.has(button)) entry.dataset.plan = button.dataset.change.split(":")[0];
    else delete entry.dataset.plan;
  }
  preview(entry);
  renderBar();
}

// With scripting disabled, the original single-action confirmation forms still work.
invites.addEventListener("click", event => {
  const row = event.target.closest(".editor");
  if (row) {
    const field = event.target.closest(".field");
    if (field && !row.classList.contains("editing") && !row.closest("[data-plan]")) {
      showEditor(row.closest(".entry"), field);
    } else if (!field) {
      row.classList.remove("editing");
      row.closest(".entry").querySelector("summary").click();
    }
    return;
  }
  const target = event.target.closest("[data-change], .row-undo");
  if (!target) return;
  event.preventDefault();
  if (saving) return;
  const entry = target.closest(".entry");
  const button = target.matches(".row-undo")
    ? entry.querySelector('[data-change^="' + entry.dataset.plan + ':"]') : target;
  entry.querySelector(".actions:popover-open")?.hidePopover();
  if (button.matches(".edit")) {
    showEditor(entry);
    return;
  }
  toggle(button);
  if (!button.matches(".ip-revoke")) {
    entry.querySelector(entry.dataset.plan ? ".row-undo" : ".more").focus({preventScroll:true});
  }
});

review.onclick = () => expand(list.hidden);
bar.querySelector(".reset").onclick = () => {
  const entries = new Set([...pending].map(button => button.closest(".entry")));
  pending.clear();
  for (const entry of entries) {
    delete entry.dataset.plan;
    resetEditor(entry);
    preview(entry);
  }
  renderBar();
};

document.querySelector(".invite")?.addEventListener("submit", event => {
  if (!pending.size) return;
  event.preventDefault();
  message.textContent = "Apply or reset your changes before creating a link.";
  review.focus();
});

apply.onclick = async () => {
  if (saving || !pending.size) return;
  const body = new URLSearchParams();
  for (const button of edits()) {
    body.append("change", button.dataset.change);
    if (!button.matches(".edit")) continue;
    const entry = button.closest(".entry");
    const form = entry.querySelector(".editor");
    if (!form.checkValidity()) {
      showEditor(entry, form.querySelector(":invalid").closest(".field"));
      form.reportValidity();
      return;
    }
    const id = button.dataset.change.split(":")[1];
    for (const [key, value] of Object.entries(changesFor(form))) body.set(key + ":" + id, value);
  }
  saving = true;
  invites.inert = true;
  const restoreFocus = bar.contains(document.activeElement);
  const newID = document.querySelector("[data-new-id]")?.dataset.newId;
  const disableLink = newID && document.getElementById("invite-" + newID)?.dataset.plan;
  for (const button of bar.querySelectorAll("button")) button.disabled = true;
  apply.textContent = "Applying…";
  message.textContent = "";
  try {
    const response = await fetch("/changes", {method:"POST", body, redirect:"error"});
    if (!response.ok) {
      message.textContent = response.status === 422 ? await response.text() : response.status === 409
        ? "An invite or IP has changed. Nothing was applied. Reset and refresh the page."
        : "Changes couldn't be saved. Try again or reset.";
      return;
    }
    const html = await response.text();
    const expanded = [...invites.querySelectorAll("details[open]")].map(d => d.parentElement.id);
    invites.innerHTML = html;
    enableEditing();
    for (const id of expanded) document.getElementById(id)?.querySelector("details")?.setAttribute("open", "");
    pending.clear();
    renderBar();
    if (disableLink) location.replace("/");
    else if (newID) {
      const name = document.getElementById("invite-" + newID)?.querySelector("strong").textContent;
      if (name) document.querySelector(".result h2").textContent = "Link for " + name;
    }
    if (!disableLink && restoreFocus) {
      (invites.querySelector("summary")
        || document.querySelector(".invite input[name=name]")
        || document.querySelector(".result a"))?.focus();
    }
  } catch {
    message.textContent = "Couldn't confirm the changes. Check your connection and refresh to verify.";
  } finally {
    saving = false;
    invites.inert = false;
    apply.textContent = "Apply changes";
    for (const button of bar.querySelectorAll("button")) button.disabled = false;
  }
};
invites.classList.add("interactive");
enableEditing();
